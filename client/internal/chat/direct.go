package chat

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"

	"github.com/Hemantabhusal/mesh_code/client/internal/contact"
	"github.com/Hemantabhusal/mesh_code/client/internal/history"
	"github.com/Hemantabhusal/mesh_code/client/internal/message"
	"github.com/Hemantabhusal/mesh_code/client/internal/protocol"
	"github.com/Hemantabhusal/mesh_code/client/internal/security"
)

const maximumSyncBatches = 8

// PacketNode is the opaque local packet boundary implemented by nodeapi.Client.
type PacketNode interface {
	Send(context.Context, []byte) error
	Pull(context.Context) ([][]byte, error)
}

type SyncResult struct {
	Received   int
	Duplicates int
	Rejected   int
}

// DirectService owns endpoint packet construction and decryption. Firmware
// remains unaware of plaintext, contact public keys, and client private keys.
type DirectService struct {
	identity *security.Identity
	contacts contact.Store
	history  *history.Store
	node     PacketNode
	peerNode uint16
}

func NewDirectService(
	identity *security.Identity,
	contacts contact.Store,
	historyStore *history.Store,
	node PacketNode,
	peerNode uint16,
) *DirectService {
	return &DirectService{
		identity: identity,
		contacts: contacts,
		history:  historyStore,
		node:     node,
		peerNode: peerNode,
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

	outgoing, err := s.history.AddOutgoing(peer.Card.UserHash, body)
	if err != nil {
		return history.Message{}, err
	}
	encoded, err := s.sealOutgoing(
		sourceNode,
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
	return outgoing, nil
}

// Sync drains bounded pull batches and processes each packet independently.
func (s *DirectService) Sync(ctx context.Context, localNode uint16) (SyncResult, error) {
	if err := s.validateEndpoint(localNode); err != nil {
		return SyncResult{}, err
	}

	var result SyncResult
	for batch := 0; batch < maximumSyncBatches; batch++ {
		packets, err := s.node.Pull(ctx)
		if err != nil {
			return result, fmt.Errorf("pull encrypted packets: %w", err)
		}
		if len(packets) == 0 {
			return result, nil
		}
		for _, encoded := range packets {
			inserted, rejected, err := s.openIncoming(localNode, encoded)
			if err != nil {
				return result, err
			}
			if rejected {
				result.Rejected++
			} else if inserted {
				result.Received++
			} else {
				result.Duplicates++
			}
		}
	}
	return result, fmt.Errorf("node returned more than %d non-empty pull batches", maximumSyncBatches)
}

func (s *DirectService) sealOutgoing(
	sourceNode uint16,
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
		DestinationNode: s.peerNode,
		NextHopNode:     s.peerNode,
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

func (s *DirectService) openIncoming(
	localNode uint16,
	encoded []byte,
) (inserted bool, rejected bool, err error) {
	packet, err := protocol.UnmarshalPacket(encoded)
	if err != nil || !s.validIncomingHeader(localNode, packet.Header) {
		return false, true, nil
	}
	card, err := s.findContact(packet.Header.SenderHash)
	if err != nil {
		return false, false, err
	}
	if card == nil {
		return false, true, nil
	}
	publicKey, err := card.PublicKeyBytes()
	if err != nil {
		return false, true, nil
	}
	cryptoContext, err := packet.Header.EncryptionContext()
	if err != nil {
		return false, true, nil
	}
	associatedData, err := packet.Header.AssociatedData(len(packet.Payload))
	if err != nil {
		return false, true, nil
	}
	plaintext, err := security.Open(
		s.identity,
		publicKey,
		cryptoContext,
		associatedData,
		packet.Payload,
	)
	if err != nil {
		return false, true, nil
	}
	envelope, err := message.DecodeText(plaintext)
	if err != nil {
		return false, true, nil
	}

	messageID := hex.EncodeToString(packet.Header.MessageID[:])
	senderHash := hex.EncodeToString(packet.Header.SenderHash[:])
	_, inserted, err = s.history.AddIncoming(
		senderHash,
		messageID,
		envelope.Body,
		envelope.SentAt,
	)
	if err != nil {
		return false, false, fmt.Errorf("store incoming message: %w", err)
	}
	return inserted, false, nil
}

func (s *DirectService) validIncomingHeader(localNode uint16, header protocol.Header) bool {
	if header.Type != protocol.PacketTypeData || header.Flags != 0 || header.TTL != 1 ||
		header.SourceNode != s.peerNode || header.DestinationNode != localNode ||
		header.NextHopNode != localNode {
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
	if s.peerNode == 0 || s.peerNode == ^uint16(0) || s.peerNode == localNode {
		return fmt.Errorf("direct peer node ID must identify another node")
	}
	return nil
}
