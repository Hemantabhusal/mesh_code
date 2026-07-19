package gui

import (
	"path/filepath"
	"testing"

	"fyne.io/fyne/v2/test"

	"github.com/Hemantabhusal/mesh_code/client/internal/chat"
	"github.com/Hemantabhusal/mesh_code/client/internal/contact"
	"github.com/Hemantabhusal/mesh_code/client/internal/history"
	"github.com/Hemantabhusal/mesh_code/client/internal/security"
)

func TestWindowSendsMessageToSelectedContact(t *testing.T) {
	directory := t.TempDir()
	historyStore, err := history.Open(directory)
	if err != nil {
		t.Fatalf("history.Open() error = %v", err)
	}
	defer historyStore.Close()
	contactStore := contact.NewStore(directory)
	service := chat.NewService(contactStore, historyStore)

	localIdentity, err := security.GenerateIdentity()
	if err != nil {
		t.Fatalf("GenerateIdentity(local) error = %v", err)
	}
	peerIdentity, err := security.GenerateIdentity()
	if err != nil {
		t.Fatalf("GenerateIdentity(peer) error = %v", err)
	}
	imagePath := filepath.Join(t.TempDir(), "peer.png")
	if err := contact.WriteQRImage(imagePath, contact.NewCard(peerIdentity)); err != nil {
		t.Fatalf("WriteQRImage() error = %v", err)
	}
	if _, err := service.ImportContact(imagePath, "Sachin"); err != nil {
		t.Fatalf("ImportContact() error = %v", err)
	}

	application := test.NewApp()
	defer application.Quit()
	fyneWindow := application.NewWindow("Mesh")
	view, err := NewWindow(fyneWindow, localIdentity, service, directory)
	if err != nil {
		t.Fatalf("NewWindow() error = %v", err)
	}
	if len(view.contacts) != 1 {
		t.Fatalf("contact count = %d, want 1", len(view.contacts))
	}

	view.selectContact(0)
	view.composer.SetText("Meet at the main gate")
	view.sendCurrent()

	messages, err := service.Messages(view.contacts[0].Card.UserHash)
	if err != nil {
		t.Fatalf("Messages() error = %v", err)
	}
	if len(messages) != 1 || messages[0].State != history.StateWaitingForNode {
		t.Fatalf("messages = %#v, want one waiting message", messages)
	}
	if view.composer.Text != "" {
		t.Fatalf("composer text = %q, want empty", view.composer.Text)
	}
}

func TestWindowRequiresContactBeforeSending(t *testing.T) {
	directory := t.TempDir()
	historyStore, err := history.Open(directory)
	if err != nil {
		t.Fatalf("history.Open() error = %v", err)
	}
	defer historyStore.Close()
	service := chat.NewService(contact.NewStore(directory), historyStore)
	identity, err := security.GenerateIdentity()
	if err != nil {
		t.Fatalf("GenerateIdentity() error = %v", err)
	}

	application := test.NewApp()
	defer application.Quit()
	view, err := NewWindow(application.NewWindow("Mesh"), identity, service, directory)
	if err != nil {
		t.Fatalf("NewWindow() error = %v", err)
	}
	view.composer.SetText("message")
	view.sendCurrent()

	if view.status.Text != "Select a contact before sending." {
		t.Fatalf("status = %q", view.status.Text)
	}
}
