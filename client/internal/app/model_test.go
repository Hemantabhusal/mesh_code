package app

import (
	"strings"
	"testing"

	"github.com/Hemantabhusal/mesh_code/client/internal/contact"
	"github.com/Hemantabhusal/mesh_code/client/internal/message"
	"github.com/Hemantabhusal/mesh_code/client/internal/security"
)

func TestNewModelShowsStableClientIdentity(t *testing.T) {
	hash := security.UserHash{0x00, 0x11, 0x22, 0x33, 0x44, 0x55, 0x66, 0x77}
	model := NewModel(hash, nil)

	view := model.View().Content
	if !strings.Contains(view, "0011223344556677") {
		t.Fatalf("view does not contain client identity: %q", view)
	}
	if !strings.Contains(view, "Node not connected") {
		t.Fatalf("view does not show disconnected node state: %q", view)
	}
}

func TestQueueCurrentMessage(t *testing.T) {
	model := NewModel(security.UserHash{1}, nil)
	model.recipientInput.SetValue("0011223344556677")
	model.messageInput.SetValue("Meet at the west gate")

	model.queueCurrent()

	if len(model.queue) != 1 {
		t.Fatalf("queue length = %d, want 1", len(model.queue))
	}
	if model.queue[0].Message.State != message.StatePending {
		t.Fatalf("queued state = %s, want pending", model.queue[0].Message.State)
	}
	if model.queue[0].Recipient != (security.UserHash{0x00, 0x11, 0x22, 0x33, 0x44, 0x55, 0x66, 0x77}) {
		t.Fatalf("recipient hash = %x", model.queue[0].Recipient)
	}
	if model.messageInput.Value() != "" {
		t.Fatal("message input was not cleared after queueing")
	}
}

func TestQueueRejectsInvalidRecipientHash(t *testing.T) {
	model := NewModel(security.UserHash{1}, nil)
	model.recipientInput.SetValue("not-a-user-hash")
	model.messageInput.SetValue("message")

	model.queueCurrent()

	if len(model.queue) != 0 {
		t.Fatalf("queue length = %d, want 0", len(model.queue))
	}
	if model.status == "" {
		t.Fatal("invalid recipient did not produce a status message")
	}
}

func TestQueueRejectsBlankMessage(t *testing.T) {
	model := NewModel(security.UserHash{1}, nil)
	model.recipientInput.SetValue("0011223344556677")
	model.messageInput.SetValue("   ")

	model.queueCurrent()

	if len(model.queue) != 0 {
		t.Fatalf("queue length = %d, want 0", len(model.queue))
	}
}

func TestQueueUsesSavedContactNumber(t *testing.T) {
	contactIdentity, err := security.GenerateIdentity()
	if err != nil {
		t.Fatalf("GenerateIdentity() error = %v", err)
	}
	card := contact.NewCard(contactIdentity)
	model := NewModel(security.UserHash{1}, []contact.Card{card})
	model.recipientInput.SetValue("1")
	model.messageInput.SetValue("Contact selected from QR import")

	model.queueCurrent()

	if len(model.queue) != 1 {
		t.Fatalf("queue length = %d, want 1", len(model.queue))
	}
	if model.queue[0].Recipient != contactIdentity.UserHash() {
		t.Fatalf("recipient hash = %x, want %x", model.queue[0].Recipient, contactIdentity.UserHash())
	}
	if !strings.Contains(model.View().Content, "Saved Contacts (1)") {
		t.Fatal("view does not show the saved contact list")
	}
}
