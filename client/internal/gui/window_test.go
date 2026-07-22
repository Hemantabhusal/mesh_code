package gui

import (
	"context"
	"encoding/hex"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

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

type fakeDirectMessenger struct {
	sendStarted chan struct{}
	sendRelease chan struct{}
	sendResult  history.Message
	sendError   error
	sendSource  uint16
	sendPeer    chat.Contact
	sendBody    string
	syncResult  chat.SyncResult
	syncError   error
	syncCalls   int
	syncNode    uint16
}

func (f *fakeDirectMessenger) Send(
	_ context.Context,
	sourceNode uint16,
	peer chat.Contact,
	body string,
) (history.Message, error) {
	f.sendSource = sourceNode
	f.sendPeer = peer
	f.sendBody = body
	if f.sendStarted != nil {
		close(f.sendStarted)
	}
	if f.sendRelease != nil {
		<-f.sendRelease
	}
	return f.sendResult, f.sendError
}

func (f *fakeDirectMessenger) Sync(
	_ context.Context,
	localNode uint16,
) (chat.SyncResult, error) {
	f.syncCalls++
	f.syncNode = localNode
	return f.syncResult, f.syncError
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

func TestWindowShowsCurrentProfileAndIdentity(t *testing.T) {
	directory := filepath.Join(t.TempDir(), "client-a1")
	historyStore, err := history.Open(directory)
	if err != nil {
		t.Fatalf("history.Open() error = %v", err)
	}
	defer historyStore.Close()
	identity, err := security.GenerateIdentity()
	if err != nil {
		t.Fatalf("GenerateIdentity() error = %v", err)
	}

	application := test.NewApp()
	defer application.Quit()
	fyneWindow := application.NewWindow("Mesh")
	view, err := NewWindow(
		fyneWindow,
		identity,
		chat.NewService(contact.NewStore(directory), historyStore),
		directory,
		nil,
		"",
		nil,
	)
	if err != nil {
		t.Fatalf("NewWindow() error = %v", err)
	}
	userHash := identity.UserHash()
	want := "Profile: client-a1\nIdentity: " + hex.EncodeToString(userHash[:])
	if view.identityStatus == nil || view.identityStatus.Text != want {
		t.Fatalf("identity status = %#v, want %q", view.identityStatus, want)
	}
	titledWindow, ok := fyneWindow.(interface{ Title() string })
	if !ok {
		t.Fatal("test window does not expose its title")
	}
	wantTitle := "Mesh — client-a1 — " + hex.EncodeToString(userHash[:])
	if titledWindow.Title() != wantTitle {
		t.Fatalf("window title = %q, want %q", titledWindow.Title(), wantTitle)
	}
}

func TestWindowRequiresDirectConfigurationBeforeSending(t *testing.T) {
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
	peerCard := contact.NewCard(peerIdentity)
	if err := contactStore.Save(peerCard); err != nil {
		t.Fatalf("Save(peer) error = %v", err)
	}
	if err := historyStore.SetContactName(peerCard.UserHash, "Sachin"); err != nil {
		t.Fatalf("SetContactName(peer) error = %v", err)
	}

	application := test.NewApp()
	defer application.Quit()
	fyneWindow := application.NewWindow("Mesh")
	view, err := NewWindow(fyneWindow, localIdentity, service, directory, nil, "", nil)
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
	if len(messages) != 0 {
		t.Fatalf("messages = %#v, want none without direct configuration", messages)
	}
	if view.status.Text != "Direct peer node is not configured." {
		t.Fatalf("status = %q", view.status.Text)
	}
	if view.composer.Text != "Meet at the main gate" {
		t.Fatalf("composer text = %q, want preserved input", view.composer.Text)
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
	view, err := NewWindow(application.NewWindow("Mesh"), identity, service, directory, nil, "", nil)
	if err != nil {
		t.Fatalf("NewWindow() error = %v", err)
	}
	view.composer.SetText("message")
	view.sendCurrent()

	if view.status.Text != "Select a contact before sending." {
		t.Fatalf("status = %q", view.status.Text)
	}
}

func TestWindowSendsDirectMessageAsynchronously(t *testing.T) {
	view, service, cleanup := newWindowWithContact(t)
	defer cleanup()
	direct := &fakeDirectMessenger{
		sendStarted: make(chan struct{}),
		sendRelease: make(chan struct{}),
		sendResult:  history.Message{State: history.StateQueuedOnNode},
	}
	view.direct = direct
	view.connectedNodeID = 1
	view.selectContact(0)
	view.composer.SetText("encrypted hello")

	view.sendCurrent()
	select {
	case <-direct.sendStarted:
	case <-time.After(time.Second):
		t.Fatal("direct send did not start asynchronously")
	}
	if !view.sendButton.Disabled() {
		t.Fatal("send button remained enabled during send")
	}
	close(direct.sendRelease)
	waitForGUI(t, func() bool { return view.status.Text == "Stored durably on node." })

	if direct.sendSource != 1 || direct.sendPeer.Card.UserHash != view.contacts[0].Card.UserHash ||
		direct.sendBody != "encrypted hello" {
		t.Fatalf("direct send = node %d, peer %#v, body %q", direct.sendSource, direct.sendPeer, direct.sendBody)
	}
	if view.composer.Text != "" || view.sendButton.Disabled() {
		t.Fatal("successful send did not restore the composer")
	}
	_ = service
}

func TestWindowReportsFailedDirectSend(t *testing.T) {
	view, _, cleanup := newWindowWithContact(t)
	defer cleanup()
	direct := &fakeDirectMessenger{
		sendResult: history.Message{ID: "saved", State: history.StateFailed},
		sendError:  errors.New("node unavailable"),
	}
	view.direct = direct
	view.connectedNodeID = 1
	view.selectContact(0)
	view.composer.SetText("save before submit")

	view.sendCurrent()
	waitForGUI(t, func() bool { return strings.Contains(view.status.Text, "node unavailable") })
	if view.status.Text != "Send failed: node unavailable" {
		t.Fatalf("status = %q, want send failure and error", view.status.Text)
	}
}

func TestWindowChecksMessagesOnlyWhenConnected(t *testing.T) {
	view, _, cleanup := newWindowWithContact(t)
	defer cleanup()
	direct := &fakeDirectMessenger{syncResult: chat.SyncResult{
		Received: 2, Duplicates: 1, Rejected: 1,
		AcknowledgementsSent: 2, DeliveriesConfirmed: 1,
	}}
	view.direct = direct

	view.checkMessages()
	if direct.syncCalls != 0 {
		t.Fatal("message sync ran without a registered node")
	}
	view.connectedNodeID = 4
	view.checkMessages()
	waitForGUI(t, func() bool { return direct.syncCalls == 1 })
	waitForGUI(t, func() bool { return strings.Contains(view.status.Text, "2 received") })
	if direct.syncNode != 4 || !strings.Contains(view.status.Text, "1 duplicate") ||
		!strings.Contains(view.status.Text, "1 rejected") ||
		!strings.Contains(view.status.Text, "2 acknowledgements sent") ||
		!strings.Contains(view.status.Text, "1 delivery confirmed") {
		t.Fatalf("sync node/status = %d, %q", direct.syncNode, view.status.Text)
	}
}

func TestFormatStateUsesPhase3TransportLabels(t *testing.T) {
	tests := map[history.State]string{
		history.StateSubmitting:   "Submitting",
		history.StateQueuedOnNode: "Queued on node (durable)",
		history.StateTransmitting: "Transmitting / retrying",
		history.StateWaitingAck:   "Waiting for delivery acknowledgement",
		history.StateDelivered:    "Delivered",
		history.StateExpired:      "Expired",
	}
	for state, want := range tests {
		if got := formatState(state); got != want {
			t.Errorf("formatState(%q) = %q, want %q", state, got, want)
		}
	}
}

func newWindowWithContact(t *testing.T) (*Window, *chat.Service, func()) {
	t.Helper()
	directory := t.TempDir()
	historyStore, err := history.Open(directory)
	if err != nil {
		t.Fatalf("history.Open() error = %v", err)
	}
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
	peerCard := contact.NewCard(peerIdentity)
	if err := contactStore.Save(peerCard); err != nil {
		t.Fatalf("Save(peer) error = %v", err)
	}
	if err := historyStore.SetContactName(peerCard.UserHash, "Peer"); err != nil {
		t.Fatalf("SetContactName(peer) error = %v", err)
	}

	application := test.NewApp()
	view, err := NewWindow(
		application.NewWindow("Mesh"), localIdentity, service, directory, nil, "", nil)
	if err != nil {
		application.Quit()
		historyStore.Close()
		t.Fatalf("NewWindow() error = %v", err)
	}
	return view, service, func() {
		application.Quit()
		_ = historyStore.Close()
	}
}

func waitForGUI(t *testing.T, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		fyne.DoAndWait(func() {})
		if condition() {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("timed out waiting for GUI update")
}

func TestConnectNodeRequiresReadyStatusAndRegistration(t *testing.T) {
	identity, err := security.GenerateIdentity()
	if err != nil {
		t.Fatalf("GenerateIdentity() error = %v", err)
	}
	node := &fakeNodeConnector{status: nodeapi.Status{
		APIVersion:      nodeapi.APIVersion,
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

func TestMessageBubbleUsesThemeAwareCard(t *testing.T) {
	application := test.NewApp()
	defer application.Quit()
	bubble := messageBubble(history.Message{
		Body:      "P2-AZ-01",
		State:     history.StateReceived,
		Direction: history.DirectionIncoming,
	})
	if !containsCard(bubble) {
		t.Fatal("message bubble does not contain a theme-aware widget.Card")
	}
}

func TestMessageBubbleHasUsefulMinimumWidth(t *testing.T) {
	application := test.NewApp()
	defer application.Quit()
	bubble := messageBubble(history.Message{
		Body:      "P2-AZ-01",
		State:     history.StateReceived,
		Direction: history.DirectionIncoming,
	})
	if bubble.MinSize().Width < 280 {
		t.Fatalf(
			"message bubble minimum width = %.1f, want at least 280",
			bubble.MinSize().Width,
		)
	}
}

func containsCard(object fyne.CanvasObject) bool {
	if _, ok := object.(*widget.Card); ok {
		return true
	}
	container, ok := object.(*fyne.Container)
	if !ok {
		return false
	}
	for _, child := range container.Objects {
		if containsCard(child) {
			return true
		}
	}
	return false
}
