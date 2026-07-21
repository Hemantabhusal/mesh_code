package chat

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/Hemantabhusal/mesh_code/client/internal/contact"
	"github.com/Hemantabhusal/mesh_code/client/internal/history"
	"github.com/Hemantabhusal/mesh_code/client/internal/protocol"
	"github.com/Hemantabhusal/mesh_code/client/internal/security"
)

type fakePacketNode struct {
	sent        [][]byte
	pullBatches [][][]byte
	sendError   error
	pullError   error
	pullCalls   int
}

func (f *fakePacketNode) Send(_ context.Context, packet []byte) error {
	if f.sendError != nil {
		return f.sendError
	}
	f.sent = append(f.sent, append([]byte(nil), packet...))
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
	if result != (SyncResult{Received: 1}) {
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
	if result != (SyncResult{Duplicates: 1}) {
		t.Fatalf("replay Sync() result = %#v", result)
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
	if result != (SyncResult{Received: 1, Rejected: 1}) {
		t.Fatalf("Sync() result = %#v", result)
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

func TestDirectServiceKeepsOutgoingWaitingWhenNodeRejects(t *testing.T) {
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
	if outgoing.State != history.StateWaitingForNode {
		t.Fatalf("outgoing state = %q, want waiting", outgoing.State)
	}

	messages, loadErr := senderHistory.Messages(outgoing.PeerHash)
	if loadErr != nil {
		t.Fatalf("Messages() error = %v", loadErr)
	}
	if len(messages) != 1 || messages[0].State != history.StateWaitingForNode {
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

func packetLengths(packets [][]byte) []int {
	lengths := make([]int, len(packets))
	for index, packet := range packets {
		lengths[index] = len(packet)
	}
	return lengths
}
