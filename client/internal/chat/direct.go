package chat

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/Hemantabhusal/mesh_code/client/internal/contact"
	"github.com/Hemantabhusal/mesh_code/client/internal/discovery"
	"github.com/Hemantabhusal/mesh_code/client/internal/history"
	"github.com/Hemantabhusal/mesh_code/client/internal/message"
	"github.com/Hemantabhusal/mesh_code/client/internal/metrics"
	"github.com/Hemantabhusal/mesh_code/client/internal/nodeapi"
	"github.com/Hemantabhusal/mesh_code/client/internal/protocol"
	"github.com/Hemantabhusal/mesh_code/client/internal/security"
)

const (
	maximumSyncBatches     = 8
	maxTrackedAnnounceKeys = 64
)

// ErrPeerNodeUnknown reports that neither the contact's learned locator nor a
// fallback peer node ID identifies another node to transmit to.
var ErrPeerNodeUnknown = errors.New("peer node unknown for this contact")

// LocatorNode is an optional extension of PacketNode (implemented by
// *nodeapi.Client) that uses the firmware's ephemeral RAM-only discovery
// window to learn which MeshNode hosts a saved contact without manual node IDs.
type LocatorNode interface {
	EnableDiscovery(context.Context) error
	DiscoveryPeers(context.Context) (nodeapi.DiscoverySnapshot, error)
	SubmitDiscoveryAnnounce(context.Context, []byte) error
	SubmitDiscoveryAccept(context.Context, []byte) error
}

// PacketNode is the opaque local packet boundary implemented by nodeapi.Client.
type PacketNode interface {
	Send(context.Context, []byte) error
	Pull(context.Context) ([][]byte, error)
	Outbox(context.Context) ([]nodeapi.OutboxStatus, error)
	AcknowledgePulled(context.Context, protocol.Header) error
	ConfirmDelivery(context.Context, protocol.MessageID) error
	AcknowledgeOutbox(context.Context, protocol.MessageID) error
}

type SyncResult struct {
	Received             int
	Duplicates           int
	Rejected             int
	AcknowledgementsSent int
	DeliveriesConfirmed  int
	OutboxUpdated        int
	LocatorsLearned      int
}

// StatusNode is an optional extension of PacketNode (implemented by
// *nodeapi.Client) used to capture live radio RSSI/SNR and packet counters for
// background telemetry logs without adding extra LoRa traffic.
type StatusNode interface {
	Status(context.Context) (nodeapi.Status, error)
}

// DirectService owns endpoint packet construction and decryption. Firmware
// remains unaware of plaintext, contact public keys, and client private keys.
type DirectService struct {
	identity *security.Identity
	contacts contact.Store
	history  *history.Store
	node     PacketNode
	metrics  *metrics.Logger
	// peerNode is only a configured fallback locator. The normal path is
	// the per-contact NodeID learned at pairing / from incoming packets /
	// from ephemeral LoRa presence announcements.
	peerNode uint16

	locatorMu        sync.Mutex
	repliedAnnounces map[string]struct{}
}

// SetMetricsLogger enables automatic metadata-only CSV logging for report/slide
// analysis. Passing nil disables telemetry logging.
func (s *DirectService) SetMetricsLogger(logger *metrics.Logger) {
	if s != nil {
		s.metrics = logger
	}
}

func NewDirectService(
	identity *security.Identity,
	contacts contact.Store,
	historyStore *history.Store,
	node PacketNode,
	peerNode uint16,
) *DirectService {
	return &DirectService{
		identity:         identity,
		contacts:         contacts,
		history:          historyStore,
		node:             node,
		peerNode:         peerNode,
		repliedAnnounces: make(map[string]struct{}),
	}
}

// Send persists plaintext locally before submitting one authenticated packet.
func (s *DirectService) Send(
	ctx context.Context,
	sourceNode uint16,
	peer Contact,
	body string,
) (history.Message, error) {
	if err := s.validateEndpoint(sourceNode); err != nil {
		return history.Message{}, err
	}
	recipientHash, err := peer.Card.Hash()
	if err != nil {
		return history.Message{}, fmt.Errorf("read recipient identity: %w", err)
	}
	recipientPublicKey, err := peer.Card.PublicKeyBytes()
	if err != nil {
		return history.Message{}, fmt.Errorf("read recipient public key: %w", err)
	}
	destinationNode, err := s.resolvePeerNode(peer, sourceNode)
	if err != nil {
		return history.Message{}, err
	}

	outgoing, err := s.history.AddOutgoing(peer.Card.UserHash, body)
	if err != nil {
		return history.Message{}, err
	}
	encoded, err := s.sealOutgoing(
		sourceNode,
		destinationNode,
		recipientHash,
		recipientPublicKey,
		outgoing,
	)
	if err != nil {
		return outgoing, err
	}
	if err := s.node.Send(ctx, encoded); err != nil {
		if updateErr := s.history.UpdateOutgoingState(
			outgoing.ID,
			history.StateSubmitting,
			history.StateFailed,
		); updateErr != nil {
			return outgoing, fmt.Errorf("submit encrypted packet: %v; mark failed: %w", err, updateErr)
		}
		outgoing.State = history.StateFailed
		s.recordMetric(ctx, metrics.Entry{
			Event:          "msg_send_failed",
			NodeID:         sourceNode,
			PeerNodeID:     destinationNode,
			PeerHash:       peer.Card.UserHash,
			MessageID:      outgoing.ID,
			PlaintextBytes: len([]byte(body)),
			PacketBytes:    len(encoded),
			Detail:         err.Error(),
		}, false)
		return outgoing, fmt.Errorf("submit encrypted packet: %w", err)
	}
	if err := s.history.UpdateOutgoingState(
		outgoing.ID,
		history.StateSubmitting,
		history.StateQueuedOnNode,
	); err != nil {
		return outgoing, err
	}
	outgoing.State = history.StateQueuedOnNode
	s.recordMetric(ctx, metrics.Entry{
		Event:          "msg_sent",
		NodeID:         sourceNode,
		PeerNodeID:     destinationNode,
		PeerHash:       peer.Card.UserHash,
		MessageID:      outgoing.ID,
		PlaintextBytes: len([]byte(body)),
		PacketBytes:    len(encoded),
	}, false)
	return outgoing, nil
}

// Sync drains bounded pull batches and processes each packet independently.
func (s *DirectService) Sync(ctx context.Context, localNode uint16) (SyncResult, error) {
	if err := s.validateEndpoint(localNode); err != nil {
		return SyncResult{}, err
	}
	if err := ctx.Err(); err != nil {
		return SyncResult{}, err
	}

	var result SyncResult
	outboxUpdated, err := s.reconcileOutbox(ctx, localNode)
	if err != nil {
		return result, err
	}
	result.OutboxUpdated = outboxUpdated
	for batch := 0; batch < maximumSyncBatches; batch++ {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		packets, err := s.node.Pull(ctx)
		if err != nil {
			return result, fmt.Errorf("pull encrypted packets: %w", err)
		}
		if len(packets) == 0 {
			result.LocatorsLearned = s.syncLocators(ctx, localNode)
			return result, nil
		}
		for _, encoded := range packets {
			if err := ctx.Err(); err != nil {
				return result, err
			}
			processed, err := s.processIncoming(ctx, localNode, encoded)
			if err != nil {
				return result, err
			}
			if processed.rejected {
				result.Rejected++
			} else if processed.deliveryConfirmed {
				result.DeliveriesConfirmed++
			} else if processed.inserted {
				result.Received++
			} else {
				result.Duplicates++
			}
			if processed.acknowledgementSent {
				result.AcknowledgementsSent++
			}
		}
	}
	return result, fmt.Errorf("node returned more than %d non-empty pull batches", maximumSyncBatches)
}

func (s *DirectService) reconcileOutbox(ctx context.Context, localNode uint16) (int, error) {
	statuses, err := s.node.Outbox(ctx)
	if err != nil {
		return 0, fmt.Errorf("synchronize node outbox: %w", err)
	}
	updatedCount := 0
	for _, status := range statuses {
		if err := ctx.Err(); err != nil {
			return updatedCount, err
		}
		next, ok := historyState(status.State)
		if !ok {
			return updatedCount, fmt.Errorf("synchronize node outbox: unsupported transport state %q", status.State)
		}
		changed, err := s.history.ReconcileOutgoingState(status.MessageID, next)
		if err != nil {
			return updatedCount, fmt.Errorf("synchronize outgoing message %s: %w", status.MessageID, err)
		}
		if changed {
			updatedCount++
		}
		if status.State == nodeapi.TransportExpired {
			if changed {
				entry := metrics.Entry{
					Event:     "msg_expired",
					NodeID:    localNode,
					MessageID: status.MessageID,
				}
				if sentAt, ok, tsErr := s.history.MessageCreatedAt(status.MessageID); tsErr == nil && ok {
					entry.HasLatency = true
					entry.LatencyMs = time.Since(sentAt).Milliseconds()
				}
				s.recordMetric(ctx, entry, true)
			}
			encodedID, err := hex.DecodeString(status.MessageID)
			if err != nil || len(encodedID) != len(protocol.MessageID{}) {
				return updatedCount, fmt.Errorf("synchronize expired message: invalid message ID")
			}
			var messageID protocol.MessageID
			copy(messageID[:], encodedID)
			if err := s.node.AcknowledgeOutbox(ctx, messageID); err != nil {
				return updatedCount, fmt.Errorf("acknowledge expired message %s: %w", status.MessageID, err)
			}
		}
	}
	return updatedCount, nil
}

func historyState(state nodeapi.TransportState) (history.State, bool) {
	switch state {
	case nodeapi.TransportQueued:
		return history.StateQueuedOnNode, true
	case nodeapi.TransportTransmitting:
		return history.StateTransmitting, true
	case nodeapi.TransportWaitingAck:
		return history.StateWaitingAck, true
	case nodeapi.TransportExpired:
		return history.StateExpired, true
	default:
		return "", false
	}
}

func (s *DirectService) resolvePeerNode(peer Contact, sourceNode uint16) (uint16, error) {
	storedNode, err := s.history.ContactNode(peer.Card.UserHash)
	if err != nil {
		return 0, fmt.Errorf("read stored peer node: %w", err)
	}
	for _, candidate := range []uint16{peer.NodeID, storedNode, s.peerNode} {
		if candidate >= 1 && candidate != ^uint16(0) && candidate != sourceNode {
			return candidate, nil
		}
	}
	return 0, ErrPeerNodeUnknown
}

// AnnouncePresence broadcasts one ephemeral, RAM-only CONTACT_ANNOUNCE over
// LoRa via the local node so already-saved contacts attached to other nodes
// can learn our current node ID automatically without manual configuration.
func (s *DirectService) AnnouncePresence(ctx context.Context, localNode uint16) error {
	if err := s.validateEndpoint(localNode); err != nil {
		return err
	}
	locator, ok := s.node.(LocatorNode)
	if !ok {
		return nil
	}
	nonce, err := discovery.NewNonce()
	if err != nil {
		return err
	}
	packet, err := discovery.BuildAnnounce(localNode, s.identity, "", nonce)
	if err != nil {
		return err
	}
	return locator.SubmitDiscoveryAnnounce(ctx, packet)
}

// syncLocators polls the local node's RAM discovery table (local Wi-Fi only;
// zero LoRa traffic unless replying once to a known contact's announce) and
// updates stored node locators for already-saved contacts whose public key and
// user hash match exactly.
func (s *DirectService) syncLocators(ctx context.Context, localNode uint16) int {
	locator, ok := s.node.(LocatorNode)
	if !ok || ctx.Err() != nil {
		return 0
	}
	cards, err := s.contacts.List()
	if err != nil || len(cards) == 0 {
		return 0
	}
	contactsByHash := make(map[string]contact.Card, len(cards))
	for _, card := range cards {
		contactsByHash[card.UserHash] = card
	}

	snapshot, err := locator.DiscoveryPeers(ctx)
	if err != nil {
		return 0
	}

	learned := 0
	for _, peer := range snapshot.Peers {
		if peer.SourceNode == 0 || peer.SourceNode == protocol.BroadcastNodeID || peer.SourceNode == localNode {
			continue
		}
		card, known := contactsByHash[peer.UserHash]
		if !known {
			continue
		}
		// Firmware /v1/discovery encodes public_key as 64 lowercase hex chars,
		// while contact.Card stores base64url; compare raw 32-byte keys.
		peerPubKey, err := hex.DecodeString(peer.PublicKey)
		if err != nil {
			continue
		}
		cardPubKey, err := card.PublicKeyBytes()
		if err != nil || !bytes.Equal(cardPubKey, peerPubKey) {
			continue
		}
		currentNode, err := s.history.ContactNode(card.UserHash)
		if err != nil {
			continue
		}
		if currentNode != peer.SourceNode {
			if err := s.history.SetContactNode(card.UserHash, peer.SourceNode); err == nil {
				learned++
				s.recordMetric(ctx, metrics.Entry{
					Event:      "locator_learned",
					NodeID:     localNode,
					PeerNodeID: peer.SourceNode,
					PeerHash:   card.UserHash,
					HasSignal:  peer.RSSIDbmX10 != 0,
					RSSIDbm:    float64(peer.RSSIDbmX10) / 10.0,
					Detail:     "lora_discovery",
				}, false)
			}
		}
		if peer.Kind == "announce" && snapshot.PairingActive && s.markAnnounceReplied(localNode, peer) {
			recipientHash, err := card.Hash()
			if err != nil {
				continue
			}
			nonce, err := discovery.NewNonce()
			if err != nil {
				continue
			}
			acceptPacket, err := discovery.BuildAccept(
				localNode,
				peer.SourceNode,
				s.identity,
				protocol.UserHash(recipientHash),
				"",
				nonce,
			)
			if err != nil {
				continue
			}
			_ = locator.SubmitDiscoveryAccept(ctx, acceptPacket)
		}
	}

	// Keep the local node's RAM listen window open while we have saved contacts
	// so peers connecting later can announce their node ID and be heard without
	// generating any periodic LoRa beacons.
	if !snapshot.PairingActive {
		_ = locator.EnableDiscovery(ctx)
	}
	return learned
}

func (s *DirectService) markAnnounceReplied(localNode uint16, peer nodeapi.DiscoveryPeer) bool {
	key := fmt.Sprintf("%d:%d:%s:%s", localNode, peer.SourceNode, peer.UserHash, peer.Nonce)
	s.locatorMu.Lock()
	defer s.locatorMu.Unlock()
	if s.repliedAnnounces == nil {
		s.repliedAnnounces = make(map[string]struct{})
	}
	if _, exists := s.repliedAnnounces[key]; exists {
		return false
	}
	if len(s.repliedAnnounces) >= maxTrackedAnnounceKeys {
		clear(s.repliedAnnounces)
	}
	s.repliedAnnounces[key] = struct{}{}
	return true
}

func (s *DirectService) sealOutgoing(
	sourceNode uint16,
	destinationNode uint16,
	recipientHash security.UserHash,
	recipientPublicKey []byte,
	outgoing history.Message,
) ([]byte, error) {
	inner, err := message.EncodeText(outgoing.CreatedAt, outgoing.Body)
	if err != nil {
		return nil, fmt.Errorf("encode message plaintext: %w", err)
	}
	messageIDBytes, err := hex.DecodeString(outgoing.ID)
	if err != nil || len(messageIDBytes) != len(protocol.MessageID{}) {
		return nil, fmt.Errorf("outgoing history returned an invalid message ID")
	}

	var messageID protocol.MessageID
	copy(messageID[:], messageIDBytes)
	senderHash := s.identity.UserHash()
	header := protocol.Header{
		Version:         protocol.Version2,
		Type:            protocol.PacketTypeData,
		TTL:             1,
		SourceNode:      sourceNode,
		DestinationNode: destinationNode,
		NextHopNode:     destinationNode,
		MessageID:       messageID,
		SenderHash:      protocol.SenderHash(senderHash),
		RecipientHash:   protocol.RecipientHash(recipientHash),
	}
	sealedLength := len(inner) + security.SealedOverhead
	cryptoContext, err := header.EncryptionContext()
	if err != nil {
		return nil, err
	}
	associatedData, err := header.AssociatedData(sealedLength)
	if err != nil {
		return nil, err
	}
	sealed, err := security.Seal(
		s.identity,
		recipientPublicKey,
		cryptoContext,
		associatedData,
		inner,
	)
	if err != nil {
		return nil, err
	}
	return (protocol.Packet{Header: header, Payload: sealed}).MarshalBinary()
}

type incomingResult struct {
	inserted            bool
	rejected            bool
	acknowledgementSent bool
	deliveryConfirmed   bool
}

func (s *DirectService) processIncoming(
	ctx context.Context,
	localNode uint16,
	encoded []byte,
) (incomingResult, error) {
	packet, err := protocol.UnmarshalPacket(encoded)
	if err != nil || !s.validIncomingHeader(localNode, packet.Header) {
		return incomingResult{rejected: true}, nil
	}
	card, err := s.findContact(packet.Header.SenderHash)
	if err != nil {
		return incomingResult{}, err
	}
	if card == nil {
		return incomingResult{rejected: true}, nil
	}
	publicKey, err := card.PublicKeyBytes()
	if err != nil {
		return incomingResult{rejected: true}, nil
	}
	cryptoContext, err := packet.Header.EncryptionContext()
	if err != nil {
		return incomingResult{rejected: true}, nil
	}
	associatedData, err := packet.Header.AssociatedData(len(packet.Payload))
	if err != nil {
		return incomingResult{rejected: true}, nil
	}
	plaintext, err := security.Open(
		s.identity,
		publicKey,
		cryptoContext,
		associatedData,
		packet.Payload,
	)
	if err != nil {
		return incomingResult{rejected: true}, nil
	}
	// The sender authenticated with a known contact key and source_node is
	// bound by HPKE associated data, so it is safe to learn/update the
	// peer's current hosting node from this packet.
	previousNode, _ := s.history.ContactNode(card.UserHash)
	if err := s.history.SetContactNode(card.UserHash, packet.Header.SourceNode); err != nil {
		return incomingResult{}, fmt.Errorf("learn peer node: %w", err)
	}
	if previousNode != packet.Header.SourceNode {
		s.recordMetric(ctx, metrics.Entry{
			Event:      "locator_learned",
			NodeID:     localNode,
			PeerNodeID: packet.Header.SourceNode,
			PeerHash:   card.UserHash,
			Detail:     "packet_header",
		}, false)
	}

	switch packet.Header.Type {
	case protocol.PacketTypeData:
		return s.processData(ctx, localNode, packet, *card, plaintext, len(encoded))
	case protocol.PacketTypeDeliveryAck:
		return s.processDeliveryAck(ctx, localNode, packet, *card, plaintext)
	default:
		return incomingResult{rejected: true}, nil
	}
}

func (s *DirectService) processData(
	ctx context.Context,
	localNode uint16,
	packet protocol.Packet,
	card contact.Card,
	plaintext []byte,
	packetBytes int,
) (incomingResult, error) {
	envelope, err := message.DecodeText(plaintext)
	if err != nil {
		return incomingResult{rejected: true}, nil
	}
	messageID := hex.EncodeToString(packet.Header.MessageID[:])
	senderHash := hex.EncodeToString(packet.Header.SenderHash[:])
	_, inserted, err := s.history.AddIncoming(
		senderHash,
		messageID,
		envelope.Body,
		envelope.SentAt,
	)
	if err != nil {
		return incomingResult{}, fmt.Errorf("store incoming message: %w", err)
	}
	acknowledgement, err := s.sealDeliveryAck(localNode, packet.Header.SourceNode, card, packet.Header.MessageID)
	if err != nil {
		return incomingResult{}, fmt.Errorf("create delivery acknowledgement: %w", err)
	}
	if err := s.node.Send(ctx, acknowledgement); err != nil {
		return incomingResult{}, fmt.Errorf("submit delivery acknowledgement: %w", err)
	}
	if err := s.node.AcknowledgePulled(ctx, packet.Header); err != nil {
		return incomingResult{}, fmt.Errorf("remove acknowledged inbox message: %w", err)
	}
	if inserted {
		s.recordMetric(ctx, metrics.Entry{
			Event:          "msg_received",
			NodeID:         localNode,
			PeerNodeID:     packet.Header.SourceNode,
			PeerHash:       senderHash,
			MessageID:      messageID,
			PlaintextBytes: len([]byte(envelope.Body)),
			PacketBytes:    packetBytes,
		}, true)
	}
	return incomingResult{inserted: inserted, acknowledgementSent: true}, nil
}

func (s *DirectService) processDeliveryAck(
	ctx context.Context,
	localNode uint16,
	packet protocol.Packet,
	card contact.Card,
	plaintext []byte,
) (incomingResult, error) {
	envelope, err := message.DecodeDeliveryAck(plaintext)
	if err != nil || envelope.MessageID != packet.Header.MessageID {
		return incomingResult{rejected: true}, nil
	}
	messageID := hex.EncodeToString(envelope.MessageID[:])
	found, err := s.history.OutgoingBelongsTo(messageID, card.UserHash)
	if err != nil {
		return incomingResult{}, err
	}
	if !found {
		return incomingResult{rejected: true}, nil
	}
	changed, err := s.history.ReconcileOutgoingState(messageID, history.StateDelivered)
	if err != nil {
		return incomingResult{}, fmt.Errorf("mark outgoing message delivered: %w", err)
	}
	if err := s.node.ConfirmDelivery(ctx, envelope.MessageID); err != nil &&
		!nodeapi.IsMessageNotFound(err) {
		return incomingResult{}, fmt.Errorf("confirm node delivery cleanup: %w", err)
	}
	if err := s.node.AcknowledgePulled(ctx, packet.Header); err != nil {
		return incomingResult{}, fmt.Errorf("remove delivery acknowledgement: %w", err)
	}
	if changed {
		entry := metrics.Entry{
			Event:      "msg_delivered",
			NodeID:     localNode,
			PeerNodeID: packet.Header.SourceNode,
			PeerHash:   card.UserHash,
			MessageID:  messageID,
		}
		if sentAt, ok, tsErr := s.history.MessageCreatedAt(messageID); tsErr == nil && ok {
			entry.HasLatency = true
			entry.LatencyMs = time.Since(sentAt).Milliseconds()
		}
		s.recordMetric(ctx, entry, true)
	}
	return incomingResult{deliveryConfirmed: true}, nil
}

func (s *DirectService) recordMetric(ctx context.Context, entry metrics.Entry, includeNodeRadio bool) {
	if s == nil || s.metrics == nil {
		return
	}
	if includeNodeRadio {
		if statusNode, ok := s.node.(StatusNode); ok {
			if status, err := statusNode.Status(ctx); err == nil {
				if status.HaveLastRx {
					entry.HasSignal = true
					entry.RSSIDbm = status.LastRxRSSIDbm
					entry.SNRDb = status.LastRxSNRDb
				}
				entry.TxDurationMs = status.LastTxDurationMs
				entry.TxPackets = status.TxPackets
				entry.RxPackets = status.RxPackets
				entry.RxCRCErrors = status.RxCRCErrors
				entry.CADBusyEvents = status.CADBusyEvents
			}
		}
	}
	_ = s.metrics.Record(entry)
}

func (s *DirectService) sealDeliveryAck(
	localNode uint16,
	destinationNode uint16,
	card contact.Card,
	messageID protocol.MessageID,
) ([]byte, error) {
	recipientHash, err := card.Hash()
	if err != nil {
		return nil, err
	}
	recipientPublicKey, err := card.PublicKeyBytes()
	if err != nil {
		return nil, err
	}
	inner, err := message.EncodeDeliveryAck(time.Now().UTC().Truncate(time.Millisecond), messageID)
	if err != nil {
		return nil, err
	}
	senderHash := s.identity.UserHash()
	header := protocol.Header{
		Version:         protocol.Version2,
		Type:            protocol.PacketTypeDeliveryAck,
		TTL:             1,
		SourceNode:      localNode,
		DestinationNode: destinationNode,
		NextHopNode:     destinationNode,
		MessageID:       messageID,
		SenderHash:      protocol.SenderHash(senderHash),
		RecipientHash:   protocol.RecipientHash(recipientHash),
	}
	sealedLength := len(inner) + security.SealedOverhead
	cryptoContext, err := header.EncryptionContext()
	if err != nil {
		return nil, err
	}
	associatedData, err := header.AssociatedData(sealedLength)
	if err != nil {
		return nil, err
	}
	sealed, err := security.Seal(
		s.identity,
		recipientPublicKey,
		cryptoContext,
		associatedData,
		inner,
	)
	if err != nil {
		return nil, err
	}
	return (protocol.Packet{Header: header, Payload: sealed}).MarshalBinary()
}

func (s *DirectService) validIncomingHeader(localNode uint16, header protocol.Header) bool {
	if (header.Type != protocol.PacketTypeData && header.Type != protocol.PacketTypeDeliveryAck) ||
		header.Flags != 0 || header.TTL != 1 ||
		header.SourceNode == 0 || header.SourceNode == ^uint16(0) ||
		header.SourceNode == localNode ||
		header.DestinationNode != localNode || header.NextHopNode != localNode {
		return false
	}
	userHash := s.identity.UserHash()
	return header.RecipientHash == protocol.RecipientHash(userHash)
}

func (s *DirectService) findContact(sender protocol.SenderHash) (*contact.Card, error) {
	cards, err := s.contacts.List()
	if err != nil {
		return nil, fmt.Errorf("load trusted contacts: %w", err)
	}
	for _, card := range cards {
		hash, err := card.Hash()
		if err != nil {
			return nil, err
		}
		if protocol.SenderHash(hash) == sender {
			matched := card
			return &matched, nil
		}
	}
	return nil, nil
}

func (s *DirectService) validateEndpoint(localNode uint16) error {
	if s == nil || s.identity == nil || s.history == nil || s.node == nil {
		return errors.New("direct message service is incomplete")
	}
	if localNode == 0 || localNode == ^uint16(0) {
		return fmt.Errorf("local node ID must be 1..65534")
	}
	// The configured peer node is only a fallback locator; 0 means "learn
	// per-contact at pairing / from incoming packets" and is valid here.
	if s.peerNode != 0 && (s.peerNode == ^uint16(0) || s.peerNode == localNode) {
		return fmt.Errorf("direct peer node ID must identify another node")
	}
	return nil
}
