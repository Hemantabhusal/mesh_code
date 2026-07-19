package chat

import (
	"path/filepath"
	"testing"

	"github.com/Hemantabhusal/mesh_code/client/internal/contact"
	"github.com/Hemantabhusal/mesh_code/client/internal/history"
	"github.com/Hemantabhusal/mesh_code/client/internal/security"
)

func TestImportContactMakesNamedConversationAvailable(t *testing.T) {
	directory := t.TempDir()
	historyStore, err := history.Open(directory)
	if err != nil {
		t.Fatalf("history.Open() error = %v", err)
	}
	defer historyStore.Close()
	service := NewService(contact.NewStore(directory), historyStore)

	identity, err := security.GenerateIdentity()
	if err != nil {
		t.Fatalf("GenerateIdentity() error = %v", err)
	}
	imagePath := filepath.Join(t.TempDir(), "contact.png")
	if err := contact.WriteQRImage(imagePath, contact.NewCard(identity)); err != nil {
		t.Fatalf("WriteQRImage() error = %v", err)
	}

	imported, err := service.ImportContact(imagePath, "Sachin")
	if err != nil {
		t.Fatalf("ImportContact() error = %v", err)
	}
	if imported.Name != "Sachin" {
		t.Fatalf("imported name = %q, want Sachin", imported.Name)
	}
	contacts, err := service.Contacts()
	if err != nil {
		t.Fatalf("Contacts() error = %v", err)
	}
	if len(contacts) != 1 || contacts[0].Card.UserHash != imported.Card.UserHash {
		t.Fatalf("contacts = %#v, want imported contact", contacts)
	}
}

func TestImportContactRejectsBlankNameWithoutSavingContact(t *testing.T) {
	directory := t.TempDir()
	historyStore, err := history.Open(directory)
	if err != nil {
		t.Fatalf("history.Open() error = %v", err)
	}
	defer historyStore.Close()
	service := NewService(contact.NewStore(directory), historyStore)

	identity, err := security.GenerateIdentity()
	if err != nil {
		t.Fatalf("GenerateIdentity() error = %v", err)
	}
	imagePath := filepath.Join(t.TempDir(), "contact.png")
	if err := contact.WriteQRImage(imagePath, contact.NewCard(identity)); err != nil {
		t.Fatalf("WriteQRImage() error = %v", err)
	}

	if _, err := service.ImportContact(imagePath, "   "); err == nil {
		t.Fatal("ImportContact() accepted a blank contact name")
	}
	contacts, err := service.Contacts()
	if err != nil {
		t.Fatalf("Contacts() error = %v", err)
	}
	if len(contacts) != 0 {
		t.Fatalf("contact count = %d, want 0 after rejected import", len(contacts))
	}
}

func TestSendStoresMessageWaitingForNode(t *testing.T) {
	directory := t.TempDir()
	historyStore, err := history.Open(directory)
	if err != nil {
		t.Fatalf("history.Open() error = %v", err)
	}
	defer historyStore.Close()
	service := NewService(contact.NewStore(directory), historyStore)

	message, err := service.Send("0011223344556677", "Meet at the main gate")
	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	if message.State != history.StateWaitingForNode {
		t.Fatalf("message state = %q, want %q", message.State, history.StateWaitingForNode)
	}
	messages, err := service.Messages("0011223344556677")
	if err != nil {
		t.Fatalf("Messages() error = %v", err)
	}
	if len(messages) != 1 || messages[0].Body != message.Body {
		t.Fatalf("messages = %#v, want sent message", messages)
	}
}
