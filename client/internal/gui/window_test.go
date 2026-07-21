package gui

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"fyne.io/fyne/v2/test"

	"github.com/Hemantabhusal/mesh_code/client/internal/chat"
	"github.com/Hemantabhusal/mesh_code/client/internal/contact"
	"github.com/Hemantabhusal/mesh_code/client/internal/history"
	"github.com/Hemantabhusal/mesh_code/client/internal/nodeapi"
	"github.com/Hemantabhusal/mesh_code/client/internal/security"
)

type fakeNodeConnector struct {
	status        nodeapi.Status
	statusError   error
	registerError error
	registered    bool
	registeredID  string
}

func (f *fakeNodeConnector) Status(context.Context) (nodeapi.Status, error) {
	return f.status, f.statusError
}

func (f *fakeNodeConnector) Register(
	_ context.Context,
	_ [8]byte,
	sessionID string,
) error {
	f.registered = true
	f.registeredID = sessionID
	return f.registerError
}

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
	view, err := NewWindow(fyneWindow, localIdentity, service, directory, nil, "")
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
	view, err := NewWindow(application.NewWindow("Mesh"), identity, service, directory, nil, "")
	if err != nil {
		t.Fatalf("NewWindow() error = %v", err)
	}
	view.composer.SetText("message")
	view.sendCurrent()

	if view.status.Text != "Select a contact before sending." {
		t.Fatalf("status = %q", view.status.Text)
	}
}

func TestConnectNodeRequiresReadyStatusAndRegistration(t *testing.T) {
	identity, err := security.GenerateIdentity()
	if err != nil {
		t.Fatalf("GenerateIdentity() error = %v", err)
	}
	node := &fakeNodeConnector{status: nodeapi.Status{
		APIVersion:      1,
		FirmwareVersion: "0.4.0-dev",
		NodeID:          2,
		RadioReady:      true,
	}}

	status, err := connectNode(context.Background(), node, identity, "desktop-session")
	if err != nil {
		t.Fatalf("connectNode() error = %v", err)
	}
	if status.NodeID != 2 || !node.registered || node.registeredID != "desktop-session" {
		t.Fatalf("status = %#v, node = %#v", status, node)
	}

	node.status.RadioReady = false
	node.registered = false
	if _, err := connectNode(context.Background(), node, identity, "desktop-session"); err == nil {
		t.Fatal("connectNode() accepted a node with an unavailable radio")
	}
	if node.registered {
		t.Fatal("connectNode() registered after radio readiness failed")
	}

	node.status.RadioReady = true
	node.registerError = errors.New("registration rejected")
	if _, err := connectNode(context.Background(), node, identity, "desktop-session"); err == nil {
		t.Fatal("connectNode() ignored registration failure")
	}
}
