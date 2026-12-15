package chat

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"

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

func TestImportContactFromReaderMakesNamedConversationAvailable(t *testing.T) {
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
	encoded, err := os.ReadFile(imagePath)
	if err != nil {
		t.Fatalf("os.ReadFile() error = %v", err)
	}

	imported, err := service.ImportContactFromReader(bytes.NewReader(encoded), "Mobile Peer")
	if err != nil {
		t.Fatalf("ImportContactFromReader() error = %v", err)
	}
	if imported.Name != "Mobile Peer" {
		t.Fatalf("imported name = %q, want Mobile Peer", imported.Name)
	}
	contacts, err := service.Contacts()
	if err != nil {
		t.Fatalf("Contacts() error = %v", err)
	}
	if len(contacts) != 1 || contacts[0].Card.UserHash != imported.Card.UserHash {
		t.Fatalf("contacts = %#v, want imported contact", contacts)
	}
}

func TestAddContactCardMakesNamedConversationAvailable(t *testing.T) {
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
	// This is the path Nearby pairing uses after a decoded exchange: a card,
	// never a QR image file.
	added, err := service.AddContactCard(contact.NewCard(identity), "Nearby Peer")
	if err != nil {
		t.Fatalf("AddContactCard() error = %v", err)
	}
	if added.Name != "Nearby Peer" {
		t.Fatalf("added name = %q, want Nearby Peer", added.Name)
	}
	contacts, err := service.Contacts()
	if err != nil {
		t.Fatalf("Contacts() error = %v", err)
	}
	if len(contacts) != 1 || contacts[0].Name != "Nearby Peer" ||
		contacts[0].Card.UserHash != added.Card.UserHash {
		t.Fatalf("contacts = %#v, want nearby peer", contacts)
	}
	if _, err := service.AddContactCard(contact.NewCard(identity), "   "); err == nil {
		t.Fatal("AddContactCard() accepted a blank name")
	}
}

func TestContactNodeLocatorRoundTrip(t *testing.T) {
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
	card := contact.NewCard(identity)
	if _, err := service.AddContactCard(card, "Locator Peer"); err != nil {
		t.Fatalf("AddContactCard() error = %v", err)
	}
	contacts, err := service.Contacts()
	if err != nil {
		t.Fatalf("Contacts() error = %v", err)
	}
	if len(contacts) != 1 || contacts[0].NodeID != 0 {
		t.Fatalf("contacts before locator = %#v, want NodeID 0", contacts)
	}
	if err := service.SetContactNode(card.UserHash, 4); err != nil {
		t.Fatalf("SetContactNode() error = %v", err)
	}
	contacts, err = service.Contacts()
	if err != nil {
		t.Fatalf("Contacts() error = %v", err)
	}
	if len(contacts) != 1 || contacts[0].NodeID != 4 {
		t.Fatalf("contacts after locator = %#v, want NodeID 4", contacts)
	}
	if err := service.SetContactNode(card.UserHash, 0); err == nil {
		t.Fatal("SetContactNode() accepted node 0")
	}
	// Deleting messages keeps the locator; deleting the user removes it.
	if _, err := service.DeleteMessages(card.UserHash); err != nil {
		t.Fatalf("DeleteMessages() error = %v", err)
	}
	if nodeID, err := historyStore.ContactNode(card.UserHash); err != nil || nodeID != 4 {
		t.Fatalf("ContactNode after DeleteMessages = %d, %v; want 4", nodeID, err)
	}
	if err := service.DeleteContact(card.UserHash); err != nil {
		t.Fatalf("DeleteContact() error = %v", err)
	}
	if nodeID, err := historyStore.ContactNode(card.UserHash); err != nil || nodeID != 0 {
		t.Fatalf("ContactNode after DeleteContact = %d, %v; want 0", nodeID, err)
	}
}

func TestDeleteMessagesAndDeleteContactAffectOnlyLocalData(t *testing.T) {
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
	card := contact.NewCard(identity)
	if _, err := service.AddContactCard(card, "To Delete"); err != nil {
		t.Fatalf("AddContactCard() error = %v", err)
	}
	if _, err := historyStore.AddOutgoing(card.UserHash, "ours"); err != nil {
		t.Fatalf("AddOutgoing() error = %v", err)
	}
	if _, _, err := historyStore.AddIncoming(
		card.UserHash, "0123456789abcdeffedcba9876543210", "theirs", time.Now(),
	); err != nil {
		t.Fatalf("AddIncoming() error = %v", err)
	}

	// Deleting messages keeps the contact, removes both directions locally.
	removed, err := service.DeleteMessages(card.UserHash)
	if err != nil {
		t.Fatalf("DeleteMessages() error = %v", err)
	}
	if removed != 2 {
		t.Fatalf("DeleteMessages() removed = %d, want 2", removed)
	}
	contacts, err := service.Contacts()
	if err != nil {
		t.Fatalf("Contacts() error = %v", err)
	}
	if len(contacts) != 1 || contacts[0].Name != "To Delete" {
		t.Fatalf("contacts after DeleteMessages = %#v, want the contact kept", contacts)
	}
	messages, err := service.Messages(card.UserHash)
	if err != nil {
		t.Fatalf("Messages() error = %v", err)
	}
	if len(messages) != 0 {
		t.Fatalf("messages after DeleteMessages = %d, want 0", len(messages))
	}

	// Deleting the user removes card, alias, and any remaining messages.
	if _, err := historyStore.AddOutgoing(card.UserHash, "again"); err != nil {
		t.Fatalf("AddOutgoing() error = %v", err)
	}
	if err := service.DeleteContact(card.UserHash); err != nil {
		t.Fatalf("DeleteContact() error = %v", err)
	}
	contacts, err = service.Contacts()
	if err != nil {
		t.Fatalf("Contacts() error = %v", err)
	}
	if len(contacts) != 0 {
		t.Fatalf("contacts after DeleteContact = %#v, want none", contacts)
	}
	messages, err = service.Messages(card.UserHash)
	if err != nil {
		t.Fatalf("Messages() error = %v", err)
	}
	if len(messages) != 0 {
		t.Fatalf("messages after DeleteContact = %d, want 0", len(messages))
	}
	// Re-adding the same user afterwards works (fresh local alias/messages).
	if _, err := service.AddContactCard(card, "Back Again"); err != nil {
		t.Fatalf("re-AddContactCard() error = %v", err)
	}
}
