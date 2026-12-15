package gui

import (
	"context"
	"encoding/hex"
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"github.com/Hemantabhusal/mesh_code/client/internal/chat"
	"github.com/Hemantabhusal/mesh_code/client/internal/contact"
	"github.com/Hemantabhusal/mesh_code/client/internal/history"
	"github.com/Hemantabhusal/mesh_code/client/internal/nodeapi"
	"github.com/Hemantabhusal/mesh_code/client/internal/security"
)

type fakeNodeConnector struct {
	mu            sync.Mutex
	status        nodeapi.Status
	statusError   error
	registerError error
	registered    bool
	registeredID  string
	statusCalls   int
	registerCalls int
	statusStarted chan struct{}
	statusRelease chan struct{}
}

type fakeDirectMessenger struct {
	mu          sync.Mutex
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
	syncStarted chan struct{}
	syncRelease chan struct{}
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
	f.mu.Lock()
	f.syncCalls++
	f.syncNode = localNode
	f.mu.Unlock()
	if f.syncStarted != nil {
		select {
		case f.syncStarted <- struct{}{}:
		default:
		}
	}
	if f.syncRelease != nil {
		<-f.syncRelease
	}
	return f.syncResult, f.syncError
}

func (f *fakeDirectMessenger) syncSnapshot() (int, uint16) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.syncCalls, f.syncNode
}

func (f *fakeNodeConnector) Status(ctx context.Context) (nodeapi.Status, error) {
	f.mu.Lock()
	f.statusCalls++
	status := f.status
	statusError := f.statusError
	release := f.statusRelease
	f.mu.Unlock()
	if f.statusStarted != nil {
		select {
		case f.statusStarted <- struct{}{}:
		default:
		}
	}
	if release != nil {
		select {
		case <-release:
		case <-ctx.Done():
			return nodeapi.Status{}, ctx.Err()
		}
	}
	return status, statusError
}

func (f *fakeNodeConnector) Register(
	_ context.Context,
	_ [8]byte,
	sessionID string,
) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.registered = true
	f.registeredID = sessionID
	f.registerCalls++
	return f.registerError
}

func (f *fakeNodeConnector) setStatus(status nodeapi.Status, statusError error) {
	f.mu.Lock()
	f.status = status
	f.statusError = statusError
	f.mu.Unlock()
}

func (f *fakeNodeConnector) callSnapshot() (int, int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.statusCalls, f.registerCalls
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
	want := "client-a1\nID " + hex.EncodeToString(userHash[:4])
	if view.identityStatus == nil || view.identityStatus.Text != want {
		t.Fatalf("identity status = %#v, want %q", view.identityStatus, want)
	}
	if view.checkButton == nil || view.checkButton.Text != "Sync now" || view.checkButton.Icon == nil {
		t.Fatalf("sync fallback button = %#v, want labeled button with icon", view.checkButton)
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
	if calls, _ := direct.syncSnapshot(); calls != 0 {
		t.Fatal("message sync ran without a registered node")
	}
	view.connectedNodeID = 4
	view.checkMessages()
	waitForGUI(t, func() bool {
		calls, _ := direct.syncSnapshot()
		return calls == 1
	})
	waitForGUI(t, func() bool { return strings.Contains(view.status.Text, "2 received") })
	_, syncNode := direct.syncSnapshot()
	if syncNode != 4 || !strings.Contains(view.status.Text, "1 duplicate") ||
		!strings.Contains(view.status.Text, "1 rejected") ||
		!strings.Contains(view.status.Text, "2 acknowledgements sent") ||
		!strings.Contains(view.status.Text, "1 delivery confirmed") {
		t.Fatalf("sync node/status = %d, %q", syncNode, view.status.Text)
	}
}

func TestWindowAutomaticallySyncsWhenConnected(t *testing.T) {
	view, _, cleanup := newWindowWithContact(t)
	defer cleanup()
	direct := &fakeDirectMessenger{syncStarted: make(chan struct{}, 1)}
	view.direct = direct
	view.connectedNodeID = 4

	view.startAutomaticSync(10 * time.Millisecond)
	defer view.StopAutomaticSync()

	select {
	case <-direct.syncStarted:
	case <-time.After(time.Second):
		t.Fatal("automatic message sync did not start")
	}
	waitForGUI(t, func() bool {
		calls, node := direct.syncSnapshot()
		return calls == 1 && node == 4 && !view.syncInProgress
	})
}

func TestWindowAutomaticSyncReconnectsAfterOfflineStart(t *testing.T) {
	view, _, cleanup := newWindowWithContact(t)
	defer cleanup()
	node := &fakeNodeConnector{statusError: errors.New("node unavailable")}
	direct := &fakeDirectMessenger{syncStarted: make(chan struct{}, 1)}
	view.node = node
	view.direct = direct

	view.startAutomaticSync(10 * time.Millisecond)
	defer view.StopAutomaticSync()

	waitForGUI(t, func() bool {
		statusCalls, _ := node.callSnapshot()
		return statusCalls == 1 && strings.Contains(view.status.Text, "node unavailable")
	})
	time.Sleep(50 * time.Millisecond)
	if statusCalls, _ := node.callSnapshot(); statusCalls != 1 {
		t.Fatalf("connection calls during failure backoff = %d, want 1", statusCalls)
	}

	node.setStatus(nodeapi.Status{
		APIVersion: nodeapi.APIVersion,
		NodeID:     4,
		RadioReady: true,
	}, nil)
	fyne.DoAndWait(func() {
		view.automaticSyncRetryAfter = time.Time{}
	})
	select {
	case <-direct.syncStarted:
	case <-time.After(time.Second):
		t.Fatal("message sync did not start after automatic reconnection")
	}
	waitForGUI(t, func() bool {
		_, registerCalls := node.callSnapshot()
		return view.connectedNodeID == 4 && registerCalls == 1
	})
}

func TestWindowAutomaticNodeConnectionDoesNotOverlap(t *testing.T) {
	view, _, cleanup := newWindowWithContact(t)
	defer cleanup()
	release := make(chan struct{})
	node := &fakeNodeConnector{
		status: nodeapi.Status{
			APIVersion: nodeapi.APIVersion,
			NodeID:     4,
			RadioReady: true,
		},
		statusStarted: make(chan struct{}, 2),
		statusRelease: release,
	}
	view.node = node

	view.startAutomaticSync(10 * time.Millisecond)
	defer view.StopAutomaticSync()
	select {
	case <-node.statusStarted:
	case <-time.After(time.Second):
		t.Fatal("automatic node connection did not start")
	}
	time.Sleep(50 * time.Millisecond)
	statusCalls, _ := node.callSnapshot()
	if statusCalls != 1 {
		t.Fatalf("overlapping node connection calls = %d, want 1", statusCalls)
	}
	close(release)
}

func TestWindowAutomaticSyncDoesNotOverlap(t *testing.T) {
	view, _, cleanup := newWindowWithContact(t)
	defer cleanup()
	direct := &fakeDirectMessenger{
		syncStarted: make(chan struct{}, 2),
		syncRelease: make(chan struct{}),
	}
	view.direct = direct
	view.connectedNodeID = 4

	view.startAutomaticSync(10 * time.Millisecond)
	defer view.StopAutomaticSync()
	select {
	case <-direct.syncStarted:
	case <-time.After(time.Second):
		t.Fatal("first automatic sync did not start")
	}
	select {
	case <-direct.syncStarted:
		t.Fatal("automatic sync overlapped an in-progress sync")
	case <-time.After(50 * time.Millisecond):
	}
	close(direct.syncRelease)
}

func TestWindowAutomaticEmptySyncPreservesStatus(t *testing.T) {
	view, _, cleanup := newWindowWithContact(t)
	defer cleanup()
	direct := &fakeDirectMessenger{syncStarted: make(chan struct{}, 1)}
	view.direct = direct
	view.connectedNodeID = 4
	view.status.SetText("Stored durably on node.")

	view.startAutomaticSync(10 * time.Millisecond)
	defer view.StopAutomaticSync()
	select {
	case <-direct.syncStarted:
	case <-time.After(time.Second):
		t.Fatal("automatic message sync did not start")
	}
	waitForGUI(t, func() bool { return !view.syncInProgress })
	view.StopAutomaticSync()
	if view.status.Text != "Stored durably on node." {
		t.Fatalf("status = %q, want silent empty automatic sync", view.status.Text)
	}
}

func TestWindowAutomaticSyncBacksOffAfterFailure(t *testing.T) {
	view, _, cleanup := newWindowWithContact(t)
	defer cleanup()
	direct := &fakeDirectMessenger{
		syncError:   errors.New("node unavailable"),
		syncStarted: make(chan struct{}, 2),
	}
	view.direct = direct
	view.connectedNodeID = 4

	view.startAutomaticSync(10 * time.Millisecond)
	defer view.StopAutomaticSync()
	select {
	case <-direct.syncStarted:
	case <-time.After(time.Second):
		t.Fatal("first automatic sync did not start")
	}
	waitForGUI(t, func() bool {
		return strings.Contains(view.status.Text, "node unavailable") && !view.syncInProgress
	})
	select {
	case <-direct.syncStarted:
		t.Fatal("automatic sync retried immediately after failure")
	case <-time.After(50 * time.Millisecond):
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

func TestMessageBubbleUsesRoundedThemeBackground(t *testing.T) {
	application := test.NewApp()
	defer application.Quit()
	bubble := messageBubble(history.Message{
		Body:      "P2-AZ-01",
		State:     history.StateReceived,
		Direction: history.DirectionIncoming,
	})
	background := findRoundedRectangle(bubble)
	if background == nil || background.FillColor == nil || background.CornerRadius < 8 {
		t.Fatalf("message bubble background = %#v, want rounded theme background", background)
	}
	state := findLabel(bubble, "Received")
	if state == nil || state.Importance == widget.LowImportance {
		t.Fatalf("message state label = %#v, want readable normal-contrast text", state)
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

func TestMessageBubbleShowsStateAndTime(t *testing.T) {
	application := test.NewApp()
	defer application.Quit()
	bubble := messageBubble(history.Message{
		Body:      "P4-A-Z1-01",
		State:     history.StateDelivered,
		Direction: history.DirectionOutgoing,
		CreatedAt: time.Date(2026, time.July, 23, 14, 5, 0, 0, time.Local),
	})
	if label := findLabel(bubble, "Delivered · 14:05"); label == nil {
		t.Fatal("message bubble does not show compact state and time metadata")
	}
}

func TestWindowMobileNavigationSwitchesBetweenContactsAndChat(t *testing.T) {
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
	if err := historyStore.SetContactName(peerCard.UserHash, "Phone Peer"); err != nil {
		t.Fatalf("SetContactName(peer) error = %v", err)
	}

	application := test.NewApp()
	defer application.Quit()
	view, err := newWindowWithDeviceMode(
		application.NewWindow("Mesh"),
		localIdentity,
		service,
		directory,
		nil,
		"",
		nil,
		true,
	)
	if err != nil {
		t.Fatalf("newWindowWithDeviceMode(mobile) error = %v", err)
	}
	if view.showingChat {
		t.Fatal("mobile window started on chat screen instead of contacts screen")
	}
	if view.mobileRoot == nil || len(view.mobileRoot.Objects) != 1 || view.mobileRoot.Objects[0] != view.contactsPane {
		t.Fatal("mobile root is not displaying contacts pane initially")
	}

	view.selectContact(0)
	if !view.showingChat || view.mobileRoot.Objects[0] != view.chatPane {
		t.Fatal("selecting a contact in mobile mode did not switch to chat pane")
	}

	view.showMobileContacts()
	if view.showingChat || view.mobileRoot.Objects[0] != view.contactsPane {
		t.Fatal("showMobileContacts() did not return to contacts pane")
	}
}

func TestWindowApplyNodeSettingsPersistsPreferencesAndReconnects(t *testing.T) {
	view, _, cleanup := newWindowWithContact(t)
	defer cleanup()

	var appliedURL string
	var appliedPeer uint16
	newNode := &fakeNodeConnector{status: nodeapi.Status{
		APIVersion: nodeapi.APIVersion,
		NodeID:     1,
		RadioReady: true,
	}}
	newDirect := &fakeDirectMessenger{}

	view.ConfigureNodeSettings(DefaultNodeURL, 0, func(nodeURL string, peerNodeID uint16) (NodeConnector, DirectMessenger, error) {
		appliedURL = nodeURL
		appliedPeer = peerNodeID
		return newNode, newDirect, nil
	})

	if err := view.applyNodeSettings("not-a-url", "4"); err == nil {
		t.Fatal("applyNodeSettings() accepted an invalid URL")
	}
	if err := view.applyNodeSettings("http://192.168.4.1", "99999"); err == nil {
		t.Fatal("applyNodeSettings() accepted an out-of-range peer node ID")
	}

	if err := view.applyNodeSettings("http://192.168.4.5/", "4"); err != nil {
		t.Fatalf("applyNodeSettings() error = %v", err)
	}
	if appliedURL != "http://192.168.4.5" || appliedPeer != 4 {
		t.Fatalf("applied settings = (%q, %d), want (http://192.168.4.5, 4)", appliedURL, appliedPeer)
	}
	if view.application.Preferences().String(NodeURLPreferenceKey) != "http://192.168.4.5" {
		t.Fatalf("saved URL preference = %q", view.application.Preferences().String(NodeURLPreferenceKey))
	}
	if view.application.Preferences().Int(PeerNodeIDPreferenceKey) != 4 {
		t.Fatalf("saved peer preference = %d", view.application.Preferences().Int(PeerNodeIDPreferenceKey))
	}
	waitForGUI(t, func() bool { return view.connectedNodeID == 1 && !view.syncInProgress })
}

func findRoundedRectangle(object fyne.CanvasObject) *canvas.Rectangle {
	if rectangle, ok := object.(*canvas.Rectangle); ok && rectangle.CornerRadius > 0 {
		return rectangle
	}
	canvasContainer, ok := object.(*fyne.Container)
	if !ok {
		return nil
	}
	for _, child := range canvasContainer.Objects {
		if rectangle := findRoundedRectangle(child); rectangle != nil {
			return rectangle
		}
	}
	return nil
}

func findLabel(object fyne.CanvasObject, text string) *widget.Label {
	if label, ok := object.(*widget.Label); ok && label.Text == text {
		return label
	}
	canvasContainer, ok := object.(*fyne.Container)
	if !ok {
		return nil
	}
	for _, child := range canvasContainer.Objects {
		if label := findLabel(child, text); label != nil {
			return label
		}
	}
	return nil
}
