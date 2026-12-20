package chat

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/hex"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/Hemantabhusal/mesh_code/client/internal/contact"
	"github.com/Hemantabhusal/mesh_code/client/internal/history"
	"github.com/Hemantabhusal/mesh_code/client/internal/message"
	"github.com/Hemantabhusal/mesh_code/client/internal/metrics"
	"github.com/Hemantabhusal/mesh_code/client/internal/nodeapi"
	"github.com/Hemantabhusal/mesh_code/client/internal/protocol"
	"github.com/Hemantabhusal/mesh_code/client/internal/security"
)

type fakePacketNode struct {
	sent           [][]byte
	pullBatches    [][][]byte
	sendError      error
	pullError      error
	pullCalls      int
	outbox         []nodeapi.OutboxStatus
	acknowledged   []protocol.Header
	confirmed      []protocol.MessageID
	outboxAcked    []protocol.MessageID
	operations     []string
	ackError       error
	confirmError   error
	outboxAckError error
	outboxError    error
	sendHook       func()
}

func (f *fakePacketNode) Send(_ context.Context, packet []byte) error {
	if f.sendError != nil {
		return f.sendError
	}
	f.sent = append(f.sent, append([]byte(nil), packet...))
	f.operations = append(f.operations, "send")
	if f.sendHook != nil {
		f.sendHook()
	}
	return nil
}

func (f *fakePacketNode) Pull(context.Context) ([][]byte, error) {
	f.pullCalls++
	if f.pullError != nil {
		return nil, f.pullError
	}
	if len(f.pullBatches) == 0 {
		return nil, nil
	}
	packets := f.pullBatches[0]
	f.pullBatches = f.pullBatches[1:]
	return packets, nil
}

func (f *fakePacketNode) Outbox(context.Context) ([]nodeapi.OutboxStatus, error) {
	if f.outboxError != nil {
		return nil, f.outboxError
	}
	return append([]nodeapi.OutboxStatus(nil), f.outbox...), nil
}

func (f *fakePacketNode) AcknowledgePulled(_ context.Context, header protocol.Header) error {
	if f.ackError != nil {
		return f.ackError
	}
	f.acknowledged = append(f.acknowledged, header)
	f.operations = append(f.operations, "ack-pull")
	return nil
}

func (f *fakePacketNode) ConfirmDelivery(_ context.Context, messageID protocol.MessageID) error {
	f.operations = append(f.operations, "confirm")
	if f.confirmError != nil {
		return f.confirmError
	}
	f.confirmed = append(f.confirmed, messageID)
	return nil
}

func (f *fakePacketNode) AcknowledgeOutbox(_ context.Context, messageID protocol.MessageID) error {
	if f.outboxAckError != nil {
		return f.outboxAckError
	}
	f.outboxAcked = append(f.outboxAcked, messageID)
	f.operations = append(f.operations, "ack-outbox")
	return nil
}

func TestDirectServiceEncryptedRoundTripAndReplayRejection(t *testing.T) {
	sender, recipient, senderService, recipientService, senderHistory, recipientHistory, node := newDirectPair(t)
	defer senderHistory.Close()
	defer recipientHistory.Close()

	recipientCard := contact.NewCard(recipient)
	outgoing, err := senderService.Send(
		context.Background(),
		1,
		Contact{Card: recipientCard, Name: "Recipient"},
		"Meet at the gate",
	)
	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	if outgoing.State != history.StateQueuedOnNode {
		t.Fatalf("outgoing state = %q, want %q", outgoing.State, history.StateQueuedOnNode)
	}
	if len(node.sent) != 1 {
		t.Fatalf("sent packet count = %d, want 1", len(node.sent))
	}
	if bytes.Contains(node.sent[0], []byte("Meet at the gate")) {
		t.Fatal("encoded packet contains plaintext")
	}

	packet, err := protocol.UnmarshalPacket(node.sent[0])
	if err != nil {
		t.Fatalf("UnmarshalPacket() error = %v", err)
	}
	if packet.Header.SourceNode != 1 || packet.Header.DestinationNode != 4 ||
		packet.Header.NextHopNode != 4 || packet.Header.TTL != 1 ||
		packet.Header.Type != protocol.PacketTypeData {
		t.Fatalf("packet header = %#v", packet.Header)
	}
	if packet.Header.SenderHash != protocol.SenderHash(sender.UserHash()) ||
		packet.Header.RecipientHash != protocol.RecipientHash(recipient.UserHash()) {
		t.Fatalf("packet endpoint hashes = %#v", packet.Header)
	}

	node.pullBatches = [][][]byte{{node.sent[0]}, nil}
	result, err := recipientService.Sync(context.Background(), 4)
	if err != nil {
		t.Fatalf("Sync() error = %v", err)
	}
	if result != (SyncResult{Received: 1, AcknowledgementsSent: 1}) {
		t.Fatalf("Sync() result = %#v", result)
	}

	senderCard := contact.NewCard(sender)
	messages, err := recipientHistory.Messages(senderCard.UserHash)
	if err != nil {
		t.Fatalf("Messages() error = %v", err)
	}
	if len(messages) != 1 || messages[0].Body != "Meet at the gate" ||
		messages[0].State != history.StateReceived {
		t.Fatalf("incoming messages = %#v", messages)
	}

	node.pullBatches = [][][]byte{{node.sent[0]}, nil}
	result, err = recipientService.Sync(context.Background(), 4)
	if err != nil {
		t.Fatalf("replay Sync() error = %v", err)
	}
	if result != (SyncResult{Duplicates: 1, AcknowledgementsSent: 1}) {
		t.Fatalf("replay Sync() result = %#v", result)
	}
	if len(node.sent) != 3 {
		t.Fatalf("duplicate DATA did not resend DELIVERY_ACK: sent=%d", len(node.sent))
	}
}

func TestDirectServiceLearnsPeerNodeAndUsesContactLocator(t *testing.T) {
	sender, recipient, senderService, recipientService, senderHistory, recipientHistory, node := newDirectPair(t)
	defer senderHistory.Close()
	defer recipientHistory.Close()

	recipientCard := contact.NewCard(recipient)
	senderCard := contact.NewCard(sender)
	if _, err := senderService.Send(context.Background(), 1,
		Contact{Card: recipientCard, Name: "Recipient"}, "locator hello"); err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	dataPacket := append([]byte(nil), node.sent[0]...)
	node.pullBatches = [][][]byte{{dataPacket}, nil}
	if _, err := recipientService.Sync(context.Background(), 4); err != nil {
		t.Fatalf("recipient Sync() error = %v", err)
	}
	learned, err := recipientHistory.ContactNode(senderCard.UserHash)
	if err != nil {
		t.Fatalf("ContactNode(sender) error = %v", err)
	}
	if learned != 1 {
		t.Fatalf("recipient learned sender node = %d, want 1", learned)
	}

	ackPacket := append([]byte(nil), node.sent[1]...)
	node.pullBatches = [][][]byte{{ackPacket}, nil}
	if _, err := senderService.Sync(context.Background(), 1); err != nil {
		t.Fatalf("sender Sync() error = %v", err)
	}
	learned, err = senderHistory.ContactNode(recipientCard.UserHash)
	if err != nil {
		t.Fatalf("ContactNode(recipient) error = %v", err)
	}
	if learned != 4 {
		t.Fatalf("sender learned recipient node = %d, want 4", learned)
	}

	// Per-contact locator wins over the configured fallback peer node (4).
	if _, err := senderService.Send(context.Background(), 1,
		Contact{Card: recipientCard, Name: "Recipient", NodeID: 7}, "via locator"); err != nil {
		t.Fatalf("Send() with contact locator error = %v", err)
	}
	header, err := protocol.UnmarshalPacket(node.sent[len(node.sent)-1])
	if err != nil {
		t.Fatalf("UnmarshalPacket() error = %v", err)
	}
	if header.Header.DestinationNode != 7 || header.Header.NextHopNode != 7 {
		t.Fatalf("packet destination = %d/%d, want contact locator 7", header.Header.DestinationNode, header.Header.NextHopNode)
	}

	// With a zero fallback peer node, Send still resolves the learned node (4)
	// directly from SQLite even when the caller passes a stale Contact with NodeID=0.
	zeroFallback := NewDirectService(sender, contact.NewStore(t.TempDir()), senderHistory, node, 0)
	if _, err := zeroFallback.Send(context.Background(), 1,
		Contact{Card: recipientCard, Name: "Recipient"}, "from stored locator"); err != nil {
		t.Fatalf("Send() via stored SQLite locator error = %v", err)
	}
	header, err = protocol.UnmarshalPacket(node.sent[len(node.sent)-1])
	if err != nil {
		t.Fatalf("UnmarshalPacket() error = %v", err)
	}
	if header.Header.DestinationNode != 4 || header.Header.NextHopNode != 4 {
		t.Fatalf("packet destination = %d/%d, want stored locator 4", header.Header.DestinationNode, header.Header.NextHopNode)
	}

	// With neither a contact locator, a stored SQLite locator, nor a configured
	// fallback, Send fails before storing an outgoing message.
	unknownPeer, err := security.GenerateIdentity()
	if err != nil {
		t.Fatalf("GenerateIdentity(unknown) error = %v", err)
	}
	unknownCard := contact.NewCard(unknownPeer)
	if _, err := zeroFallback.Send(context.Background(), 1,
		Contact{Card: unknownCard, Name: "Unknown"}, "nowhere"); !errors.Is(err, ErrPeerNodeUnknown) {
		t.Fatalf("Send() without locator error = %v, want ErrPeerNodeUnknown", err)
	}
	unknownMessages, err := senderHistory.Messages(unknownCard.UserHash)
	if err != nil {
		t.Fatalf("Messages(unknown) error = %v", err)
	}
	if len(unknownMessages) != 0 {
		t.Fatalf("stored unknown messages = %d, want 0 (failed send stored nothing)", len(unknownMessages))
	}
}

func TestDirectServiceCreatesAndVerifiesAuthenticatedDeliveryAck(t *testing.T) {
	sender, recipient, senderService, recipientService, senderHistory, recipientHistory, node := newDirectPair(t)
	defer senderHistory.Close()
	defer recipientHistory.Close()

	outgoing, err := senderService.Send(
		context.Background(),
		1,
		Contact{Card: contact.NewCard(recipient), Name: "Recipient"},
		"durable hello",
	)
	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	dataPacket := append([]byte(nil), node.sent[0]...)
	node.operations = nil
	node.pullBatches = [][][]byte{{dataPacket}, nil}

	result, err := recipientService.Sync(context.Background(), 4)
	if err != nil {
		t.Fatalf("recipient Sync() error = %v", err)
	}
	if result != (SyncResult{Received: 1, AcknowledgementsSent: 1}) {
		t.Fatalf("recipient result = %#v", result)
	}
	if len(node.sent) != 2 || len(node.acknowledged) != 1 {
		t.Fatalf("sent=%d acknowledged=%d", len(node.sent), len(node.acknowledged))
	}
	if strings.Join(node.operations, ",") != "send,ack-pull" {
		t.Fatalf("recipient operations = %v", node.operations)
	}

	ackPacket, err := protocol.UnmarshalPacket(node.sent[1])
	if err != nil {
		t.Fatalf("decode DELIVERY_ACK: %v", err)
	}
	data, err := protocol.UnmarshalPacket(dataPacket)
	if err != nil {
		t.Fatalf("decode DATA: %v", err)
	}
	if ackPacket.Header.Type != protocol.PacketTypeDeliveryAck ||
		ackPacket.Header.MessageID != data.Header.MessageID ||
		ackPacket.Header.SourceNode != 4 || ackPacket.Header.DestinationNode != 1 {
		t.Fatalf("DELIVERY_ACK header = %#v", ackPacket.Header)
	}
	info, err := ackPacket.Header.EncryptionContext()
	if err != nil {
		t.Fatalf("ACK EncryptionContext() error = %v", err)
	}
	aad, err := ackPacket.Header.AssociatedData(len(ackPacket.Payload))
	if err != nil {
		t.Fatalf("ACK AssociatedData() error = %v", err)
	}
	plaintext, err := security.Open(
		sender,
		recipient.PublicKeyBytes(),
		info,
		aad,
		ackPacket.Payload,
	)
	if err != nil {
		t.Fatalf("open DELIVERY_ACK: %v", err)
	}
	ackEnvelope, err := message.DecodeDeliveryAck(plaintext)
	if err != nil || ackEnvelope.MessageID != data.Header.MessageID {
		t.Fatalf("delivery ACK envelope = %#v, %v", ackEnvelope, err)
	}

	node.operations = nil
	node.pullBatches = [][][]byte{{node.sent[1]}, nil}
	result, err = senderService.Sync(context.Background(), 1)
	if err != nil {
		t.Fatalf("sender Sync() error = %v", err)
	}
	if result != (SyncResult{DeliveriesConfirmed: 1}) {
		t.Fatalf("sender result = %#v", result)
	}
	if len(node.confirmed) != 1 || node.confirmed[0] != data.Header.MessageID {
		t.Fatalf("confirmed = %#v", node.confirmed)
	}
	if strings.Join(node.operations, ",") != "confirm,ack-pull" {
		t.Fatalf("sender operations = %v", node.operations)
	}
	messages, err := senderHistory.Messages(contact.NewCard(recipient).UserHash)
	if err != nil {
		t.Fatalf("Messages() error = %v", err)
	}
	if len(messages) != 1 || messages[0].ID != outgoing.ID ||
		messages[0].State != history.StateDelivered {
		t.Fatalf("sender messages = %#v", messages)
	}
}

func TestDirectServiceTreatsMissingOutboxDuringDeliveryCleanupAsSuccess(t *testing.T) {
	_, recipient, senderService, recipientService, senderHistory, recipientHistory, node := newDirectPair(t)
	defer senderHistory.Close()
	defer recipientHistory.Close()

	outgoing, err := senderService.Send(
		context.Background(),
		1,
		Contact{Card: contact.NewCard(recipient), Name: "Recipient"},
		"late acknowledgement",
	)
	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	dataPacket := append([]byte(nil), node.sent[0]...)
	node.pullBatches = [][][]byte{{dataPacket}, nil}
	if _, err := recipientService.Sync(context.Background(), 4); err != nil {
		t.Fatalf("recipient Sync() error = %v", err)
	}
	deliveryAck := append([]byte(nil), node.sent[1]...)

	if _, err := senderHistory.ReconcileOutgoingState(outgoing.ID, history.StateExpired); err != nil {
		t.Fatalf("mark message expired: %v", err)
	}
	node.operations = nil
	node.confirmError = &nodeapi.Error{StatusCode: 404, Status: "message_not_found"}
	node.pullBatches = [][][]byte{{deliveryAck}, nil}

	result, err := senderService.Sync(context.Background(), 1)
	if err != nil {
		t.Fatalf("sender Sync() error = %v", err)
	}
	if result != (SyncResult{DeliveriesConfirmed: 1}) {
		t.Fatalf("sender result = %#v", result)
	}
	if strings.Join(node.operations, ",") != "confirm,ack-pull" {
		t.Fatalf("sender operations = %v", node.operations)
	}
	messages, err := senderHistory.Messages(contact.NewCard(recipient).UserHash)
	if err != nil {
		t.Fatalf("Messages() error = %v", err)
	}
	if len(messages) != 1 || messages[0].State != history.StateDelivered {
		t.Fatalf("sender messages = %#v", messages)
	}
}

func TestDirectServiceDoesNotRemoveDataBeforeAckIsDurable(t *testing.T) {
	_, recipient, senderService, recipientService, senderHistory, recipientHistory, node := newDirectPair(t)
	defer senderHistory.Close()
	defer recipientHistory.Close()

	if _, err := senderService.Send(
		context.Background(),
		1,
		Contact{Card: contact.NewCard(recipient), Name: "Recipient"},
		"retry acknowledgement",
	); err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	dataPacket := append([]byte(nil), node.sent[0]...)
	node.operations = nil
	node.sendError = errors.New("durable ACK queue unavailable")
	node.pullBatches = [][][]byte{{dataPacket}}

	if _, err := recipientService.Sync(context.Background(), 4); err == nil {
		t.Fatal("Sync() succeeded despite DELIVERY_ACK submission failure")
	}
	if len(node.acknowledged) != 0 || len(node.operations) != 0 {
		t.Fatalf("mailbox removed before durable ACK: acknowledged=%d operations=%v", len(node.acknowledged), node.operations)
	}
}

func TestDirectServiceRejectsForgedDeliveryAck(t *testing.T) {
	_, recipient, senderService, recipientService, senderHistory, recipientHistory, node := newDirectPair(t)
	defer senderHistory.Close()
	defer recipientHistory.Close()

	outgoing, err := senderService.Send(
		context.Background(),
		1,
		Contact{Card: contact.NewCard(recipient), Name: "Recipient"},
		"do not forge",
	)
	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	data := append([]byte(nil), node.sent[0]...)
	node.pullBatches = [][][]byte{{data}, nil}
	if _, err := recipientService.Sync(context.Background(), 4); err != nil {
		t.Fatalf("recipient Sync() error = %v", err)
	}
	forged := append([]byte(nil), node.sent[1]...)
	forged[len(forged)-1] ^= 0xff
	node.confirmed = nil
	node.pullBatches = [][][]byte{{forged}, nil}

	result, err := senderService.Sync(context.Background(), 1)
	if err != nil {
		t.Fatalf("sender Sync() error = %v", err)
	}
	if result.Rejected != 1 || len(node.confirmed) != 0 {
		t.Fatalf("result=%#v confirmed=%v", result, node.confirmed)
	}
	messages, err := senderHistory.Messages(outgoing.PeerHash)
	if err != nil {
		t.Fatalf("Messages() error = %v", err)
	}
	if len(messages) != 1 || messages[0].State == history.StateDelivered {
		t.Fatalf("forged ACK changed history: %#v", messages)
	}
}

func TestDirectServiceReconcilesOutboxState(t *testing.T) {
	_, recipient, senderService, _, senderHistory, recipientHistory, node := newDirectPair(t)
	defer senderHistory.Close()
	defer recipientHistory.Close()

	outgoing, err := senderService.Send(
		context.Background(),
		1,
		Contact{Card: contact.NewCard(recipient), Name: "Recipient"},
		"status sync",
	)
	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	node.outbox = []nodeapi.OutboxStatus{{
		MessageID: outgoing.ID,
		State:     nodeapi.TransportWaitingAck,
	}}
	if _, err := senderService.Sync(context.Background(), 1); err != nil {
		t.Fatalf("Sync() error = %v", err)
	}
	messages, err := senderHistory.Messages(outgoing.PeerHash)
	if err != nil {
		t.Fatalf("Messages() error = %v", err)
	}
	if len(messages) != 1 || messages[0].State != history.StateWaitingAck {
		t.Fatalf("messages = %#v", messages)
	}
}

func TestDirectServicePersistsExpiredStateBeforeAcknowledgingOutbox(t *testing.T) {
	_, recipient, senderService, _, senderHistory, recipientHistory, node := newDirectPair(t)
	defer senderHistory.Close()
	defer recipientHistory.Close()

	outgoing, err := senderService.Send(
		context.Background(),
		1,
		Contact{Card: contact.NewCard(recipient), Name: "Recipient"},
		"expire safely",
	)
	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	node.outbox = []nodeapi.OutboxStatus{{
		MessageID: outgoing.ID,
		State:     nodeapi.TransportExpired,
	}}
	node.outboxAckError = errors.New("terminal acknowledgement unavailable")

	if _, err := senderService.Sync(context.Background(), 1); err == nil {
		t.Fatal("Sync() succeeded despite outbox acknowledgement failure")
	}
	messages, err := senderHistory.Messages(outgoing.PeerHash)
	if err != nil {
		t.Fatalf("Messages() error = %v", err)
	}
	if len(messages) != 1 || messages[0].State != history.StateExpired {
		t.Fatalf("messages = %#v, want locally persisted expired state", messages)
	}
	if len(node.outboxAcked) != 0 {
		t.Fatalf("failed acknowledgement recorded as successful: %v", node.outboxAcked)
	}

	node.outboxAckError = nil
	if _, err := senderService.Sync(context.Background(), 1); err != nil {
		t.Fatalf("retry Sync() error = %v", err)
	}
	if len(node.outboxAcked) != 1 || hex.EncodeToString(node.outboxAcked[0][:]) != outgoing.ID {
		t.Fatalf("outbox acknowledgements = %v", node.outboxAcked)
	}
}

func TestDirectServiceMaximumTextUses204BytePacket(t *testing.T) {
	_, recipient, senderService, _, senderHistory, recipientHistory, node := newDirectPair(t)
	defer senderHistory.Close()
	defer recipientHistory.Close()

	_, err := senderService.Send(
		context.Background(),
		1,
		Contact{Card: contact.NewCard(recipient), Name: "Recipient"},
		strings.Repeat("x", history.MaxMessageBytes),
	)
	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	if len(node.sent) != 1 || len(node.sent[0]) != 204 {
		t.Fatalf("sent packet lengths = %v, want [204]", packetLengths(node.sent))
	}
}

func TestDirectServiceProcessesValidPacketsAfterRejectedPacket(t *testing.T) {
	_, recipient, senderService, recipientService, senderHistory, recipientHistory, node := newDirectPair(t)
	defer senderHistory.Close()
	defer recipientHistory.Close()

	_, err := senderService.Send(
		context.Background(),
		1,
		Contact{Card: contact.NewCard(recipient), Name: "Recipient"},
		"authenticated message",
	)
	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	tampered := append([]byte(nil), node.sent[0]...)
	tampered[len(tampered)-1] ^= 0x01
	node.pullBatches = [][][]byte{{tampered, node.sent[0]}, nil}

	result, err := recipientService.Sync(context.Background(), 4)
	if err != nil {
		t.Fatalf("Sync() error = %v", err)
	}
	if result != (SyncResult{Received: 1, Rejected: 1, AcknowledgementsSent: 1}) {
		t.Fatalf("Sync() result = %#v", result)
	}
}

func TestDirectServiceStopsCurrentBatchAfterContextCancellation(t *testing.T) {
	_, recipient, senderService, recipientService, senderHistory, recipientHistory, node := newDirectPair(t)
	defer senderHistory.Close()
	defer recipientHistory.Close()

	if _, err := senderService.Send(
		context.Background(),
		1,
		Contact{Card: contact.NewCard(recipient), Name: "Recipient"},
		"cancel remaining sync work",
	); err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	dataPacket := append([]byte(nil), node.sent[0]...)
	node.pullBatches = [][][]byte{{dataPacket, dataPacket}}
	ctx, cancel := context.WithCancel(context.Background())
	node.sendHook = cancel

	result, err := recipientService.Sync(ctx, 4)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Sync() error = %v, want context.Canceled", err)
	}
	if result != (SyncResult{Received: 1, AcknowledgementsSent: 1}) {
		t.Fatalf("Sync() result = %#v", result)
	}
	if len(node.acknowledged) != 1 {
		t.Fatalf("acknowledged packets = %d, want 1", len(node.acknowledged))
	}
}

func TestDirectServiceRejectsPacketForWrongRecipient(t *testing.T) {
	sender, recipient, senderService, _, senderHistory, recipientHistory, node := newDirectPair(t)
	defer senderHistory.Close()
	defer recipientHistory.Close()

	_, err := senderService.Send(
		context.Background(),
		1,
		Contact{Card: contact.NewCard(recipient), Name: "Recipient"},
		"private message",
	)
	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}

	wrongRecipient, err := security.GenerateIdentity()
	if err != nil {
		t.Fatalf("GenerateIdentity() error = %v", err)
	}
	wrongDirectory := t.TempDir()
	wrongHistory, err := history.Open(wrongDirectory)
	if err != nil {
		t.Fatalf("history.Open() error = %v", err)
	}
	defer wrongHistory.Close()
	wrongContacts := contact.NewStore(wrongDirectory)
	if err := wrongContacts.Save(contact.NewCard(sender)); err != nil {
		t.Fatalf("Save(sender) error = %v", err)
	}
	wrongService := NewDirectService(wrongRecipient, wrongContacts, wrongHistory, node, 1)
	node.pullBatches = [][][]byte{{node.sent[0]}, nil}

	result, err := wrongService.Sync(context.Background(), 4)
	if err != nil {
		t.Fatalf("Sync() error = %v", err)
	}
	if result != (SyncResult{Rejected: 1}) {
		t.Fatalf("Sync() result = %#v", result)
	}
}

func TestDirectServiceMarksOutgoingFailedWhenNodeRejects(t *testing.T) {
	_, recipient, senderService, _, senderHistory, recipientHistory, node := newDirectPair(t)
	defer senderHistory.Close()
	defer recipientHistory.Close()
	node.sendError = errors.New("queue full")

	outgoing, err := senderService.Send(
		context.Background(),
		1,
		Contact{Card: contact.NewCard(recipient), Name: "Recipient"},
		"try later",
	)
	if err == nil {
		t.Fatal("Send() succeeded despite node rejection")
	}
	if outgoing.State != history.StateFailed {
		t.Fatalf("outgoing state = %q, want failed", outgoing.State)
	}

	messages, loadErr := senderHistory.Messages(outgoing.PeerHash)
	if loadErr != nil {
		t.Fatalf("Messages() error = %v", loadErr)
	}
	if len(messages) != 1 || messages[0].State != history.StateFailed {
		t.Fatalf("stored outgoing messages = %#v", messages)
	}
}

func TestDirectServiceBoundsNonEmptyPullBatches(t *testing.T) {
	_, _, _, recipientService, senderHistory, recipientHistory, node := newDirectPair(t)
	defer senderHistory.Close()
	defer recipientHistory.Close()

	node.pullBatches = make([][][]byte, maximumSyncBatches+1)
	for index := range node.pullBatches {
		node.pullBatches[index] = [][]byte{{0x01}}
	}
	if _, err := recipientService.Sync(context.Background(), 4); err == nil {
		t.Fatal("Sync() accepted too many non-empty batches")
	}
}

func newDirectPair(t *testing.T) (
	*security.Identity,
	*security.Identity,
	*DirectService,
	*DirectService,
	*history.Store,
	*history.Store,
	*fakePacketNode,
) {
	t.Helper()
	sender, err := security.GenerateIdentity()
	if err != nil {
		t.Fatalf("GenerateIdentity(sender) error = %v", err)
	}
	recipient, err := security.GenerateIdentity()
	if err != nil {
		t.Fatalf("GenerateIdentity(recipient) error = %v", err)
	}

	senderDirectory := t.TempDir()
	recipientDirectory := t.TempDir()
	senderHistory, err := history.Open(senderDirectory)
	if err != nil {
		t.Fatalf("history.Open(sender) error = %v", err)
	}
	recipientHistory, err := history.Open(recipientDirectory)
	if err != nil {
		senderHistory.Close()
		t.Fatalf("history.Open(recipient) error = %v", err)
	}
	senderContacts := contact.NewStore(senderDirectory)
	recipientContacts := contact.NewStore(recipientDirectory)
	if err := senderContacts.Save(contact.NewCard(recipient)); err != nil {
		t.Fatalf("Save(recipient) error = %v", err)
	}
	if err := recipientContacts.Save(contact.NewCard(sender)); err != nil {
		t.Fatalf("Save(sender) error = %v", err)
	}

	node := &fakePacketNode{}
	return sender,
		recipient,
		NewDirectService(sender, senderContacts, senderHistory, node, 4),
		NewDirectService(recipient, recipientContacts, recipientHistory, node, 1),
		senderHistory,
		recipientHistory,
		node
}

type fakeLocatorPacketNode struct {
	fakePacketNode
	snapshot      nodeapi.DiscoverySnapshot
	enableCalls   int
	announces     [][]byte
	accepts       [][]byte
	discoveryErr  error
}

func (f *fakeLocatorPacketNode) EnableDiscovery(context.Context) error {
	f.enableCalls++
	f.snapshot.PairingActive = true
	return nil
}

func (f *fakeLocatorPacketNode) DiscoveryPeers(context.Context) (nodeapi.DiscoverySnapshot, error) {
	if f.discoveryErr != nil {
		return nodeapi.DiscoverySnapshot{}, f.discoveryErr
	}
	return f.snapshot, nil
}

func (f *fakeLocatorPacketNode) SubmitDiscoveryAnnounce(_ context.Context, packet []byte) error {
	f.announces = append(f.announces, append([]byte(nil), packet...))
	f.snapshot.PairingActive = true
	return nil
}

func (f *fakeLocatorPacketNode) SubmitDiscoveryAccept(_ context.Context, packet []byte) error {
	f.accepts = append(f.accepts, append([]byte(nil), packet...))
	return nil
}

func TestDirectServiceLearnsPeerNodeViaLoRaPresenceDiscovery(t *testing.T) {
	alice, err := security.GenerateIdentity()
	if err != nil {
		t.Fatalf("GenerateIdentity(alice) error = %v", err)
	}
	bob, err := security.GenerateIdentity()
	if err != nil {
		t.Fatalf("GenerateIdentity(bob) error = %v", err)
	}
	stranger, err := security.GenerateIdentity()
	if err != nil {
		t.Fatalf("GenerateIdentity(stranger) error = %v", err)
	}

	dir := t.TempDir()
	historyStore, err := history.Open(dir)
	if err != nil {
		t.Fatalf("history.Open() error = %v", err)
	}
	defer historyStore.Close()
	contactStore := contact.NewStore(dir)
	bobCard := contact.NewCard(bob)
	if err := contactStore.Save(bobCard); err != nil {
		t.Fatalf("Save(bob) error = %v", err)
	}
	node := &fakeLocatorPacketNode{}
	service := NewDirectService(alice, contactStore, historyStore, node, 0)

	// AnnouncePresence queues one ephemeral CONTACT_ANNOUNCE from node 2.
	if err := service.AnnouncePresence(context.Background(), 2); err != nil {
		t.Fatalf("AnnouncePresence() error = %v", err)
	}
	if len(node.announces) != 1 {
		t.Fatalf("announces = %d, want 1", len(node.announces))
	}
	announcePacket, err := protocol.UnmarshalPacket(node.announces[0])
	if err != nil {
		t.Fatalf("UnmarshalPacket(announce) error = %v", err)
	}
	if announcePacket.Header.Type != protocol.PacketTypeContactAnnounce ||
		announcePacket.Header.SourceNode != 2 ||
		announcePacket.Header.DestinationNode != protocol.BroadcastNodeID {
		t.Fatalf("announce header = %#v", announcePacket.Header)
	}

	// Sync receives Bob's announce (node 3), a stranger's announce (node 4), and
	// a forged entry with Bob's hash but wrong public key (node 9).
	// Firmware /v1/discovery returns hex-encoded 32-byte public keys.
	strangerCard := contact.NewCard(stranger)
	bobPubHex := hex.EncodeToString(bob.PublicKeyBytes())
	strangerPubHex := hex.EncodeToString(stranger.PublicKeyBytes())
	node.snapshot = nodeapi.DiscoverySnapshot{
		PairingActive: true,
		Peers: []nodeapi.DiscoveryPeer{
			{
				Kind:       "announce",
				SourceNode: 4,
				UserHash:   strangerCard.UserHash,
				PublicKey:  strangerPubHex,
				Nonce:      "00112233445566778899aabbccddeeff",
			},
			{
				Kind:       "announce",
				SourceNode: 9,
				UserHash:   bobCard.UserHash,
				PublicKey:  strangerPubHex,
				Nonce:      "11112222333344445555666677778888",
			},
			{
				Kind:       "announce",
				SourceNode: 3,
				UserHash:   bobCard.UserHash,
				PublicKey:  bobPubHex,
				Nonce:      "ffeeddccbbaa99887766554433221100",
			},
		},
	}

	result, err := service.Sync(context.Background(), 2)
	if err != nil {
		t.Fatalf("Sync() error = %v", err)
	}
	if result.LocatorsLearned != 1 {
		t.Fatalf("LocatorsLearned = %d, want 1", result.LocatorsLearned)
	}
	learnedNode, err := historyStore.ContactNode(bobCard.UserHash)
	if err != nil {
		t.Fatalf("ContactNode(bob) error = %v", err)
	}
	if learnedNode != 3 {
		t.Fatalf("learned Bob node = %d, want 3", learnedNode)
	}
	if len(node.accepts) != 1 {
		t.Fatalf("unicast accepts sent = %d, want 1", len(node.accepts))
	}
	acceptPacket, err := protocol.UnmarshalPacket(node.accepts[0])
	if err != nil {
		t.Fatalf("UnmarshalPacket(accept) error = %v", err)
	}
	if acceptPacket.Header.Type != protocol.PacketTypeContactAccept ||
		acceptPacket.Header.SourceNode != 2 ||
		acceptPacket.Header.DestinationNode != 3 {
		t.Fatalf("accept header = %#v", acceptPacket.Header)
	}

	// Repeating Sync with the same announce does not spam additional accepts.
	result, err = service.Sync(context.Background(), 2)
	if err != nil {
		t.Fatalf("second Sync() error = %v", err)
	}
	if result.LocatorsLearned != 0 || len(node.accepts) != 1 {
		t.Fatalf("second Sync learned=%d accepts=%d, want 0 and 1", result.LocatorsLearned, len(node.accepts))
	}

	// Send now succeeds with zero fallback peerNode and stale Contact{NodeID: 0}.
	if _, err := service.Send(context.Background(), 2, Contact{Card: bobCard, Name: "Bob"}, "hi over lora"); err != nil {
		t.Fatalf("Send() after LoRa locator discovery error = %v", err)
	}
	sentHeader, err := protocol.UnmarshalPacket(node.sent[0])
	if err != nil {
		t.Fatalf("UnmarshalPacket(sent) error = %v", err)
	}
	if sentHeader.Header.DestinationNode != 3 {
		t.Fatalf("sent destination = %d, want 3", sentHeader.Header.DestinationNode)
	}

	// When the node's 2-minute window expires, Sync re-enables discovery listening.
	node.snapshot = nodeapi.DiscoverySnapshot{PairingActive: false}
	if _, err := service.Sync(context.Background(), 2); err != nil {
		t.Fatalf("third Sync() error = %v", err)
	}
	if node.enableCalls != 1 {
		t.Fatalf("EnableDiscovery calls = %d, want 1", node.enableCalls)
	}
}

type fakeStatusPacketNode struct {
	fakePacketNode
	status nodeapi.Status
}

func (f *fakeStatusPacketNode) Status(context.Context) (nodeapi.Status, error) {
	return f.status, nil
}

func TestDirectServiceLogsMetadataMetricsWithoutPlaintext(t *testing.T) {
	sender, err := security.GenerateIdentity()
	if err != nil {
		t.Fatalf("GenerateIdentity(sender) error = %v", err)
	}
	recipient, err := security.GenerateIdentity()
	if err != nil {
		t.Fatalf("GenerateIdentity(recipient) error = %v", err)
	}
	senderDir := t.TempDir()
	recipientDir := t.TempDir()
	senderHistory, err := history.Open(senderDir)
	if err != nil {
		t.Fatalf("history.Open(sender) error = %v", err)
	}
	defer senderHistory.Close()
	recipientHistory, err := history.Open(recipientDir)
	if err != nil {
		t.Fatalf("history.Open(recipient) error = %v", err)
	}
	defer recipientHistory.Close()
	senderContacts := contact.NewStore(senderDir)
	recipientContacts := contact.NewStore(recipientDir)
	if err := senderContacts.Save(contact.NewCard(recipient)); err != nil {
		t.Fatalf("Save(recipient) error = %v", err)
	}
	if err := recipientContacts.Save(contact.NewCard(sender)); err != nil {
		t.Fatalf("Save(sender) error = %v", err)
	}

	node := &fakeStatusPacketNode{
		status: nodeapi.Status{
			APIVersion:       nodeapi.APIVersion,
			FirmwareVersion:  "0.6.0-dev",
			NodeID:           2,
			RadioReady:       true,
			HaveLastRx:       true,
			LastRxRSSIDbm:    -54.5,
			LastRxSNRDb:      9.8,
			LastTxDurationMs: 210,
			TxPackets:        3,
			RxPackets:        2,
		},
	}
	senderLogger := metrics.NewLogger(senderDir)
	recipientLogger := metrics.NewLogger(recipientDir)
	senderService := NewDirectService(sender, senderContacts, senderHistory, node, 3)
	senderService.SetMetricsLogger(senderLogger)
	recipientService := NewDirectService(recipient, recipientContacts, recipientHistory, node, 2)
	recipientService.SetMetricsLogger(recipientLogger)

	secretBody := "TOP_SECRET_REPORT_PLAINTEXT"
	if _, err := senderService.Send(context.Background(), 2, Contact{Card: contact.NewCard(recipient), Name: "Recipient"}, secretBody); err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	dataPacket := append([]byte(nil), node.sent[0]...)
	node.pullBatches = [][][]byte{{dataPacket}, nil}
	if _, err := recipientService.Sync(context.Background(), 3); err != nil {
		t.Fatalf("recipient Sync() error = %v", err)
	}
	ackPacket := append([]byte(nil), node.sent[1]...)
	node.pullBatches = [][][]byte{{ackPacket}, nil}
	if _, err := senderService.Sync(context.Background(), 2); err != nil {
		t.Fatalf("sender Sync() error = %v", err)
	}

	rawCSV, err := os.ReadFile(senderLogger.Path())
	if err != nil {
		t.Fatalf("ReadFile(sender metrics.csv) error = %v", err)
	}
	if strings.Contains(string(rawCSV), secretBody) {
		t.Fatal("metrics.csv leaked message plaintext")
	}
	rows, err := csv.NewReader(bytes.NewReader(rawCSV)).ReadAll()
	if err != nil {
		t.Fatalf("ReadAll(sender metrics.csv) error = %v", err)
	}
	var sawSent, sawDelivered bool
	for _, row := range rows[1:] {
		if row[1] == "msg_sent" && row[6] != "" && row[7] != "" {
			sawSent = true
		}
		if row[1] == "msg_delivered" && row[8] != "" && row[9] == "-54.5" && row[10] == "9.8" {
			sawDelivered = true
		}
	}
	if !sawSent || !sawDelivered {
		t.Fatalf("expected msg_sent and msg_delivered with latency+RSSI/SNR, got rows=%v", rows)
	}
}

func packetLengths(packets [][]byte) []int {
	lengths := make([]int, len(packets))
	for index, packet := range packets {
		lengths[index] = len(packet)
	}
	return lengths
}
