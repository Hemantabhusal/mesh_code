package history

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestStorePersistsContactNameAndOutgoingMessage(t *testing.T) {
	directory := t.TempDir()
	store, err := Open(directory)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	if err := store.SetContactName("0011223344556677", "Sachin"); err != nil {
		t.Fatalf("SetContactName() error = %v", err)
	}
	want, err := store.AddOutgoing("0011223344556677", "Are you nearby?")
	if err != nil {
		t.Fatalf("AddOutgoing() error = %v", err)
	}
	if want.State != StateSubmitting {
		t.Fatalf("message state = %q, want %q", want.State, StateSubmitting)
	}
	if err := store.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	reopened, err := Open(directory)
	if err != nil {
		t.Fatalf("second Open() error = %v", err)
	}
	defer reopened.Close()
	name, err := reopened.ContactName("0011223344556677")
	if err != nil {
		t.Fatalf("ContactName() error = %v", err)
	}
	if name != "Sachin" {
		t.Fatalf("contact name = %q, want Sachin", name)
	}
	messages, err := reopened.Messages("0011223344556677")
	if err != nil {
		t.Fatalf("Messages() error = %v", err)
	}
	if len(messages) != 1 {
		t.Fatalf("message count = %d, want 1", len(messages))
	}
	if messages[0].ID != want.ID || messages[0].Body != want.Body || messages[0].Direction != DirectionOutgoing {
		t.Fatalf("stored message = %#v, want %#v", messages[0], want)
	}

	info, err := os.Stat(filepath.Join(directory, databaseFileName))
	if err != nil {
		t.Fatalf("Stat(database) error = %v", err)
	}
	if mode := info.Mode().Perm(); mode != 0o600 {
		t.Fatalf("database mode = %o, want 600", mode)
	}
}

func TestAddOutgoingRejectsInvalidMessage(t *testing.T) {
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer store.Close()

	tests := []struct {
		name string
		peer string
		body string
	}{
		{name: "blank body", peer: "0011223344556677", body: "   "},
		{name: "invalid peer", peer: "not-a-hash", body: "hello"},
		{name: "oversized body", peer: "0011223344556677", body: strings.Repeat("x", MaxMessageBytes+1)},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := store.AddOutgoing(test.peer, test.body); err == nil {
				t.Fatal("AddOutgoing() accepted invalid input")
			}
		})
	}
}

func TestContactNameUsesShortHashWhenNoAliasExists(t *testing.T) {
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer store.Close()

	name, err := store.ContactName("0011223344556677")
	if err != nil {
		t.Fatalf("ContactName() error = %v", err)
	}
	if name != "Contact 44556677" {
		t.Fatalf("fallback name = %q, want %q", name, "Contact 44556677")
	}
}

func TestUpdateOutgoingStateRequiresExpectedState(t *testing.T) {
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer store.Close()

	message, err := store.AddOutgoing("0011223344556677", "hello")
	if err != nil {
		t.Fatalf("AddOutgoing() error = %v", err)
	}
	if err := store.UpdateOutgoingState(
		message.ID,
		StateSubmitting,
		StateQueuedOnNode,
	); err != nil {
		t.Fatalf("UpdateOutgoingState() error = %v", err)
	}
	if err := store.UpdateOutgoingState(
		message.ID,
		StateSubmitting,
		StateQueuedOnNode,
	); err == nil {
		t.Fatal("UpdateOutgoingState() accepted a stale expected state")
	}

	messages, err := store.Messages(message.PeerHash)
	if err != nil {
		t.Fatalf("Messages() error = %v", err)
	}
	if len(messages) != 1 || messages[0].State != StateQueuedOnNode {
		t.Fatalf("messages = %#v, want one queued message", messages)
	}
}

func TestOutgoingPhase3StateTransitions(t *testing.T) {
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer store.Close()

	message, err := store.AddOutgoing("0011223344556677", "hello")
	if err != nil {
		t.Fatalf("AddOutgoing() error = %v", err)
	}
	if message.State != StateSubmitting {
		t.Fatalf("initial state = %q, want %q", message.State, StateSubmitting)
	}

	states := []State{
		StateQueuedOnNode,
		StateTransmitting,
		StateWaitingAck,
		StateDelivered,
	}
	current := StateSubmitting
	for _, next := range states {
		if err := store.UpdateOutgoingState(message.ID, current, next); err != nil {
			t.Fatalf("transition %q -> %q: %v", current, next, err)
		}
		current = next
	}

	messages, err := store.Messages(message.PeerHash)
	if err != nil {
		t.Fatalf("Messages() error = %v", err)
	}
	if len(messages) != 1 || messages[0].State != StateDelivered {
		t.Fatalf("messages = %#v, want one delivered message", messages)
	}
}

func TestOutgoingStateRejectsInvalidTransition(t *testing.T) {
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer store.Close()

	message, err := store.AddOutgoing("0011223344556677", "hello")
	if err != nil {
		t.Fatalf("AddOutgoing() error = %v", err)
	}
	if err := store.UpdateOutgoingState(message.ID, StateSubmitting, StateDelivered); err == nil {
		t.Fatal("UpdateOutgoingState() accepted submitting -> delivered")
	}
	if err := store.UpdateOutgoingState(message.ID, StateSubmitting, StateExpired); err != nil {
		t.Fatalf("UpdateOutgoingState() rejected submitting -> expired: %v", err)
	}
}

func TestReconcileOutgoingStateRecoversAfterClientDisconnect(t *testing.T) {
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer store.Close()

	message, err := store.AddOutgoing("0011223344556677", "hello")
	if err != nil {
		t.Fatalf("AddOutgoing() error = %v", err)
	}
	updated, err := store.ReconcileOutgoingState(message.ID, StateWaitingAck)
	if err != nil || !updated {
		t.Fatalf("ReconcileOutgoingState() = %v, %v; want true, nil", updated, err)
	}
	updated, err = store.ReconcileOutgoingState(message.ID, StateWaitingAck)
	if err != nil || updated {
		t.Fatalf("idempotent reconcile = %v, %v; want false, nil", updated, err)
	}
	updated, err = store.ReconcileOutgoingState(strings.Repeat("f", 32), StateExpired)
	if err != nil || updated {
		t.Fatalf("missing reconcile = %v, %v; want false, nil", updated, err)
	}
}

func TestOutgoingBelongsToMatchesMessageDirectionAndPeer(t *testing.T) {
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer store.Close()

	message, err := store.AddOutgoing("0011223344556677", "hello")
	if err != nil {
		t.Fatalf("AddOutgoing() error = %v", err)
	}
	found, err := store.OutgoingBelongsTo(message.ID, message.PeerHash)
	if err != nil || !found {
		t.Fatalf("OutgoingBelongsTo() = %v, %v; want true, nil", found, err)
	}
	found, err = store.OutgoingBelongsTo(message.ID, "8899aabbccddeeff")
	if err != nil || found {
		t.Fatalf("wrong-peer OutgoingBelongsTo() = %v, %v; want false, nil", found, err)
	}
	found, err = store.OutgoingBelongsTo(strings.Repeat("f", 32), message.PeerHash)
	if err != nil || found {
		t.Fatalf("missing OutgoingBelongsTo() = %v, %v; want false, nil", found, err)
	}
}

func TestAddIncomingRejectsReplayBySenderAndMessageID(t *testing.T) {
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer store.Close()

	const senderHash = "0011223344556677"
	const otherSender = "8899aabbccddeeff"
	const messageID = "000102030405060708090a0b0c0d0e0f"
	sentAt := time.UnixMilli(10).UTC()

	first, inserted, err := store.AddIncoming(senderHash, messageID, "hello", sentAt)
	if err != nil {
		t.Fatalf("first AddIncoming() error = %v", err)
	}
	if !inserted || first.Direction != DirectionIncoming || first.State != StateReceived {
		t.Fatalf("first incoming = %#v, inserted = %v", first, inserted)
	}
	if first.PeerHash != senderHash || first.Body != "hello" || !first.CreatedAt.Equal(sentAt) {
		t.Fatalf("first incoming fields = %#v", first)
	}

	_, inserted, err = store.AddIncoming(senderHash, messageID, "replay", sentAt)
	if err != nil {
		t.Fatalf("duplicate AddIncoming() error = %v", err)
	}
	if inserted {
		t.Fatal("AddIncoming() inserted a replay")
	}

	_, inserted, err = store.AddIncoming(otherSender, messageID, "same ID, other sender", sentAt)
	if err != nil || !inserted {
		t.Fatalf("other sender inserted = %v, error = %v", inserted, err)
	}

	messages, err := store.Messages(senderHash)
	if err != nil {
		t.Fatalf("Messages() error = %v", err)
	}
	if len(messages) != 1 || messages[0].Body != "hello" {
		t.Fatalf("sender messages = %#v, want original only", messages)
	}
}

func TestAddIncomingRejectsInvalidInput(t *testing.T) {
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer store.Close()

	tests := []struct {
		name      string
		peerHash  string
		messageID string
		body      string
		sentAt    time.Time
	}{
		{name: "invalid peer", peerHash: "bad", messageID: strings.Repeat("0", 32), body: "hello", sentAt: time.UnixMilli(1)},
		{name: "invalid message ID", peerHash: "0011223344556677", messageID: "bad", body: "hello", sentAt: time.UnixMilli(1)},
		{name: "blank body", peerHash: "0011223344556677", messageID: strings.Repeat("0", 32), body: " ", sentAt: time.UnixMilli(1)},
		{name: "oversized body", peerHash: "0011223344556677", messageID: strings.Repeat("0", 32), body: strings.Repeat("x", MaxMessageBytes+1), sentAt: time.UnixMilli(1)},
		{name: "negative timestamp", peerHash: "0011223344556677", messageID: strings.Repeat("0", 32), body: "hello", sentAt: time.UnixMilli(-1)},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, _, err := store.AddIncoming(
				test.peerHash,
				test.messageID,
				test.body,
				test.sentAt,
			); err == nil {
				t.Fatal("AddIncoming() accepted invalid input")
			}
		})
	}
}

func TestDeleteMessageRemovesOnlyTargetRow(t *testing.T) {
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer store.Close()

	peerHash := "0011223344556677"
	outMsg, err := store.AddOutgoing(peerHash, "keep outgoing")
	if err != nil {
		t.Fatalf("AddOutgoing() error = %v", err)
	}
	inMsg, inserted, err := store.AddIncoming(peerHash, strings.Repeat("a", 32), "delete me", time.UnixMilli(5000))
	if err != nil || !inserted {
		t.Fatalf("AddIncoming() = (%v, %v), want inserted", inserted, err)
	}

	removed, err := store.DeleteMessage(inMsg.ID)
	if err != nil || !removed {
		t.Fatalf("DeleteMessage() = (%v, %v), want (true, nil)", removed, err)
	}
	removedAgain, err := store.DeleteMessage(inMsg.ID)
	if err != nil || removedAgain {
		t.Fatalf("second DeleteMessage() = (%v, %v), want (false, nil)", removedAgain, err)
	}
	remaining, err := store.Messages(peerHash)
	if err != nil {
		t.Fatalf("Messages() error = %v", err)
	}
	if len(remaining) != 1 || remaining[0].ID != outMsg.ID {
		t.Fatalf("remaining messages = %#v, want only %s", remaining, outMsg.ID)
	}
}
