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
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/mobile"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/theme"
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
	syncStarted    chan struct{}
	syncRelease    chan struct{}
	announceCalls  int
	announceNode   uint16
}

func (f *fakeDirectMessenger) AnnouncePresence(_ context.Context, localNode uint16) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.announceCalls++
	f.announceNode = localNode
	return nil
}

func (f *fakeDirectMessenger) announceSnapshot() (int, uint16) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.announceCalls, f.announceNode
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
	if view.status.Text != "No peer node set. Relaunch with MESH_DIRECT_PEER_NODE_ID set to the other node's ID (1 or 4)." {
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
	if view.composer.Text != "" {
		t.Fatal("successful send did not clear the composer")
	}
	// Empty composer keeps Send disabled; focus returns to the composer so
	// the next message can be typed immediately.
	if !view.sendButton.Disabled() {
		t.Fatal("send button should be disabled for an empty composer")
	}
	if view.window.Canvas().Focused() != fyne.Focusable(view.composer) {
		t.Fatal("composer did not regain focus after send")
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
	if view.status.Text != "Send failed. node unavailable" {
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

func TestNearbyStartsWiFiSearchWithoutNodeConnection(t *testing.T) {
	directory := t.TempDir()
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
	view, err := NewWindow(
		application.NewWindow("Mesh"), identity,
		chat.NewService(contact.NewStore(directory), historyStore),
		directory, nil, "", nil)
	if err != nil {
		t.Fatalf("NewWindow() error = %v", err)
	}
	if view.nearbyButton == nil || view.nearbyButton.Text != "Nearby" {
		t.Fatalf("nearby button = %#v, want Nearby toggle", view.nearbyButton)
	}
	// Wi-Fi Nearby must not require a MeshNode connection: the laptops only
	// need a shared Wi-Fi LAN. In environments without any multicast-capable
	// interface the toggle reports a failure instead of activating.
	view.toggleNearby()
	if view.nearbyActive {
		if view.nearbyButton.Text != "Stop Nearby" {
			t.Fatalf("nearby button = %q, want Stop Nearby while active", view.nearbyButton.Text)
		}
		view.StopNearby()
		if view.nearbyActive || view.nearbyButton.Text != "Nearby" {
			t.Fatal("StopNearby did not reset nearby state")
		}
	} else if !strings.Contains(view.status.Text, "Nearby Wi-Fi failed") {
		t.Fatalf("status = %q, want an active search or a Wi-Fi failure message", view.status.Text)
	}
}

func TestContactHoldButtonReportsSecondaryTapPosition(t *testing.T) {
	var tapped bool
	var longPosition fyne.Position
	button := newContactHoldButton("Sachin", theme.AccountIcon(), func() {
		tapped = true
	}, func(position fyne.Position) {
		longPosition = position
	})
	var _ fyne.SecondaryTappable = button
	button.TappedSecondary(&fyne.PointEvent{AbsolutePosition: fyne.NewPos(12, 34)})
	if longPosition.X != 12 || longPosition.Y != 34 {
		t.Fatalf("long-press position = %#v, want (12, 34)", longPosition)
	}
	if tapped {
		t.Fatal("secondary tap also fired the normal tap action")
	}
}

func TestComposerByteCounterBlocksOverLimit(t *testing.T) {
	view, _, cleanup := newWindowWithContact(t)
	defer cleanup()
	direct := &fakeDirectMessenger{sendStarted: make(chan struct{}, 1)}
	view.direct = direct
	view.connectedNodeID = 1
	view.selectContact(0)

	view.composer.SetText("hello")
	if view.composerCounter.Text != "5/100 bytes" {
		t.Fatalf("counter = %q, want 5/100 bytes", view.composerCounter.Text)
	}
	if view.sendButton.Disabled() {
		t.Fatal("send button disabled for a valid message")
	}

	view.composer.SetText(strings.Repeat("a", 101))
	// SetText may not fire OnChanged in test widgets; the counter/Guard must
	// still be correct after the explicit refresh sendCurrent performs.
	view.refreshComposerState()
	if view.composerCounter.Text != "101/100 bytes" {
		t.Fatalf("counter = %q, want 101/100 bytes", view.composerCounter.Text)
	}
	if !view.sendButton.Disabled() {
		t.Fatal("send button enabled for an over-limit message")
	}
	view.sendCurrent()
	if !strings.Contains(view.status.Text, "101 bytes") ||
		!strings.Contains(view.status.Text, "LoRa limit is 100 bytes") {
		t.Fatalf("status = %q, want a byte-limit explanation", view.status.Text)
	}
	select {
	case <-direct.sendStarted:
		t.Fatal("over-limit message was submitted to the direct messenger")
	case <-time.After(50 * time.Millisecond):
	}
	if view.composer.Text != strings.Repeat("a", 101) {
		t.Fatal("over-limit send did not preserve the composer text")
	}
}

func TestFriendlyNodeErrorHidesTechnicalDetails(t *testing.T) {
	raw := errors.New(`contact node: Get "http://192.168.4.1/v1/status": context deadline exceeded (Client.Timeout exceeded while awaiting headers)`)
	friendly := friendlyNodeError(raw)
	if strings.Contains(friendly, "192.168") || strings.Contains(friendly, "context") ||
		strings.Contains(friendly, "http") {
		t.Fatalf("friendly error leaks technical details: %q", friendly)
	}
	if !strings.Contains(friendly, "MeshNode Wi-Fi") {
		t.Fatalf("friendly error = %q, want actionable Wi-Fi guidance", friendly)
	}
	if got := friendlyNodeError(errors.New("dial tcp 192.168.4.1:80: connect: connection refused")); !strings.Contains(got, "No node answered") {
		t.Fatalf("connection-refused mapping = %q", got)
	}
	if got := friendlyNodeError(errors.New("node returned HTTP 503: registry_full")); !strings.Contains(got, "full") {
		t.Fatalf("registry-full mapping = %q", got)
	}
	if got := friendlyNodeError(errors.New("message exceeds 100 bytes")); got != "message exceeds 100 bytes" {
		t.Fatalf("short local errors should pass through, got %q", got)
	}
}

func TestConversationNearBottomThreshold(t *testing.T) {
	if !conversationNearBottom(0, 300, 500) {
		t.Fatal("content shorter than viewport should count as near bottom")
	}
	if !conversationNearBottom(920, 2000, 1000) {
		t.Fatal("within 80px of the bottom should stick")
	}
	if conversationNearBottom(500, 2000, 1000) {
		t.Fatal("reading older messages should not be treated as near bottom")
	}
}

func TestFriendlyNearbyStartErrorIsPlain(t *testing.T) {
	for _, raw := range []string{
		"advertise Wi-Fi pairing: no suitable IPv4 interface",
		"bind: permission denied",
		"multicast join failed",
	} {
		got := friendlyNearbyStartError(errors.New(raw))
		if strings.Contains(got, "permission denied") || strings.Contains(got, "multicast") {
			t.Fatalf("friendly start error leaks technical detail %q: %q", raw, got)
		}
		if !strings.Contains(got, "Wi-Fi") {
			t.Fatalf("friendly start error = %q, want Wi-Fi guidance", got)
		}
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
	width := bubble.MinSize().Width
	if width < 110 || width > 260 {
		t.Fatalf(
			"short message bubble width = %.1f, want compact proportional width between 110 and 260",
			width,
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

func TestAutomaticSyncErrorDoesNotOverwriteStatusWhileNearbyActive(t *testing.T) {
	view, _, cleanup := newWindowWithContact(t)
	defer cleanup()

	node := &fakeNodeConnector{statusError: errors.New("node unavailable")}
	view.node = node
	view.nearbyActive = true
	view.status.SetText("Request sent to Peer. Waiting for them to accept…")

	view.startNodeConnection(false)
	waitForGUI(t, func() bool {
		calls, _ := node.callSnapshot()
		return calls == 1 && !view.nodeConnectionInProgress
	})

	if view.status.Text != "Request sent to Peer. Waiting for them to accept…" {
		t.Fatalf("status = %q, want Nearby status preserved while Nearby is active", view.status.Text)
	}
}

func TestWindowReconnectsToNewNodeAfterSyncFailure(t *testing.T) {
	view, _, cleanup := newWindowWithContact(t)
	defer cleanup()
	node := &fakeNodeConnector{
		status: nodeapi.Status{
			APIVersion: nodeapi.APIVersion,
			NodeID:     3,
			RadioReady: true,
		},
	}
	direct := &fakeDirectMessenger{
		syncError: errors.New("node returned HTTP 401: unauthorized"),
	}
	view.node = node
	view.direct = direct
	view.connectedNodeID = 2

	// Sync fails (simulating switching Wi-Fi from MeshNode-2 to MeshNode-3).
	view.startMessageSync(false)
	waitForGUI(t, func() bool { return !view.syncInProgress && view.connectedNodeID == 0 })
	if view.checkButton.Disabled() {
		t.Fatal("Sync now button was disabled after disconnect, blocking manual reconnect")
	}

	// Clearing sync error and tapping Sync now immediately reconnects to Node 3,
	// announces presence over LoRa, and syncs against Node 3.
	direct.mu.Lock()
	direct.syncError = nil
	direct.mu.Unlock()

	view.checkMessages()
	waitForGUI(t, func() bool {
		calls, announceNode := direct.announceSnapshot()
		_, syncNode := direct.syncSnapshot()
		return view.connectedNodeID == 3 && calls == 1 && announceNode == 3 && syncNode == 3
	})
}

func TestWindowRefreshesContactLocatorAfterSync(t *testing.T) {
	view, service, cleanup := newWindowWithContact(t)
	defer cleanup()
	view.selectContact(0)
	peerHash := view.contacts[0].Card.UserHash
	if view.contacts[0].NodeID != 0 {
		t.Fatalf("initial contact NodeID = %d, want 0", view.contacts[0].NodeID)
	}
	if err := service.SetContactNode(peerHash, 3); err != nil {
		t.Fatalf("SetContactNode() error = %v", err)
	}
	direct := &fakeDirectMessenger{
		syncResult: chat.SyncResult{LocatorsLearned: 1},
	}
	view.direct = direct
	view.connectedNodeID = 2
	view.status.SetText("Send failed. Finding contact's node over LoRa…")

	view.startMessageSync(false)
	waitForGUI(t, func() bool {
		return !view.syncInProgress && view.contacts[0].NodeID == 3
	})
	if view.selected != 0 {
		t.Fatalf("selected index = %d, want 0 preserved", view.selected)
	}
	if view.status.Text != "Contact's node found. Ready to send." {
		t.Fatalf("status = %q, want ready-to-send status", view.status.Text)
	}
}

func TestFriendlyNodeErrorMapsUnknownPeerNode(t *testing.T) {
	got := friendlyNodeError(chat.ErrPeerNodeUnknown)
	if !strings.Contains(got, "LoRa") || !strings.Contains(got, "MeshNode") {
		t.Fatalf("friendlyNodeError(ErrPeerNodeUnknown) = %q, want actionable LoRa discovery guidance", got)
	}
}

func TestTouchSendButtonFiresOnceOnTouchDownAndDeduplicatesTap(t *testing.T) {
	application := test.NewApp()
	defer application.Quit()
	fires := 0
	btn := newTouchSendButton(true, true, func() { fires++ })

	// Mobile touch-down fires immediately (before Android keyboard collapses),
	// and the trailing Tapped event is deduplicated.
	btn.TouchDown(&mobile.TouchEvent{})
	btn.Tapped(&fyne.PointEvent{})
	if fires != 1 {
		t.Fatalf("fires = %d, want 1", fires)
	}

	// Disabled button never fires.
	btn.Disable()
	btn.lastFired = time.Time{}
	btn.TouchDown(&mobile.TouchEvent{})
	btn.Tapped(&fyne.PointEvent{})
	if fires != 1 {
		t.Fatalf("disabled button fired: fires = %d", fires)
	}
}

func TestSignalBadgeShowsNodeStateAndTaps(t *testing.T) {
	application := test.NewApp()
	defer application.Quit()
	tapped := false
	badge := newSignalBadge(true, false, func() { tapped = true })
	badge.SetState(true, false, 2)
	badge.Tapped(&fyne.PointEvent{})
	if !tapped {
		t.Fatal("tapping signalBadge did not invoke callback")
	}
	if badge.MinSize().Width < 80 || badge.MinSize().Height < 28 {
		t.Fatalf("signalBadge MinSize = %v, want visible pill size", badge.MinSize())
	}
}

func TestContactCardReportsTapAndLongPress(t *testing.T) {
	application := test.NewApp()
	defer application.Quit()
	var tapped bool
	var holdTop float32
	card := newContactCard(
		chat.Contact{Name: "Biswash", NodeID: 3},
		"hello there",
		"19:55",
		false,
		true,
		func() { tapped = true },
		func(top, _ float32) { holdTop = top },
	)
	card.Tapped(&fyne.PointEvent{})
	card.TappedSecondary(&fyne.PointEvent{AbsolutePosition: fyne.NewPos(20, 40), Position: fyne.NewPos(5, 10)})
	if !tapped || holdTop != 30 {
		t.Fatalf("contactCard tapped=%v holdTop=%v", tapped, holdTop)
	}
}

func TestDotMatrixBackgroundRendersInBothThemes(t *testing.T) {
	bg := newDotMatrixBackground(false)
	lightImg := bg.renderImage(64, 64)
	bg.SetDark(true)
	darkImg := bg.renderImage(64, 64)
	if lightImg.At(0, 0) == darkImg.At(0, 0) {
		t.Fatal("dotMatrixBackground did not change color between light and dark themes")
	}
}

func TestValidatePairingContactName(t *testing.T) {
	if _, msg := validatePairingContactName(""); msg == "" {
		t.Fatal("empty name should fail validation")
	}
	if _, msg := validatePairingContactName("   \t  "); msg == "" {
		t.Fatal("whitespace-only name should fail validation")
	}
	if got, msg := validatePairingContactName(" A "); msg != "" || got != "A" {
		t.Fatalf("single non-space char got=(%q, %q), want (\"A\", \"\")", got, msg)
	}
	if _, msg := validatePairingContactName(strings.Repeat("x", 65)); msg == "" {
		t.Fatal("over-64-char name should fail validation")
	}
}

func TestKeyboardSafeScrollShieldPreservesFocusDuringScroll(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	win := app.NewWindow("test")
	composer := widget.NewEntry()
	shield := newKeyboardSafeScrollShield(win, composer, nil, nil)
	win.SetContent(container.NewVBox(shield, composer))

	// Case 1: Dragging while composer is focused keeps focus on shield during
	// TouchDown (preventing Fyne's mobile canvas from calling Unfocus) and
	// restores composer focus as soon as drag cancels touch.
	win.Canvas().Focus(composer)
	shield.TouchDown(&mobile.TouchEvent{})
	if win.Canvas().Focused() != shield {
		t.Fatalf("focused after TouchDown = %T, want scroll shield", win.Canvas().Focused())
	}
	shield.TouchCancel(&mobile.TouchEvent{})
	if win.Canvas().Focused() != composer {
		t.Fatalf("focused after TouchCancel = %T, want composer", win.Canvas().Focused())
	}

	// Case 2: Short tap without drag dismisses keyboard (unfocuses).
	shield.TouchDown(&mobile.TouchEvent{})
	shield.TouchUp(&mobile.TouchEvent{})
	if win.Canvas().Focused() != nil {
		t.Fatalf("focused after short tap = %T, want nil", win.Canvas().Focused())
	}

	// Case 3: Touching chat when keyboard is already closed leaves focus nil.
	shield.TouchDown(&mobile.TouchEvent{})
	if win.Canvas().Focused() != nil {
		t.Fatalf("focused when composer was unfocused = %T, want nil", win.Canvas().Focused())
	}
}

func TestHandleBackNavigationStepsBackCleanly(t *testing.T) {
	view, _, cleanup := newWindowWithContact(t)
	defer cleanup()

	view.isMobile = true
	view.contactsPane = container.NewStack(widget.NewLabel("contacts"))
	view.chatPane = container.NewStack(widget.NewLabel("chat"))
	view.mobileRoot = container.NewStack(view.contactsPane)
	view.showMobileChat()

	// Opening an action sheet adds an overlay; first back closes the overlay only.
	view.showContactActions(view.contacts[0], 100, 160)
	if view.window.Canvas().Overlays().Top() == nil {
		t.Fatal("expected action sheet overlay to be shown")
	}
	view.handleBackNavigation()
	if view.window.Canvas().Overlays().Top() != nil {
		t.Fatal("first back should dismiss action sheet overlay")
	}
	if !view.showingChat {
		t.Fatal("first back should stay inside chat after dismissing overlay")
	}

	// Second back from chat returns one step to conversations list.
	view.handleBackNavigation()
	if view.showingChat {
		t.Fatal("second back should return to mobile contacts list")
	}
}

func TestContactCardLongPressFiresWhileStillHeld(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	var mu sync.Mutex
	held := false
	tapped := false
	card := newContactCard(
		chat.Contact{Name: "Rajiv"},
		"hi",
		"16:22",
		false,
		true,
		func() {
			mu.Lock()
			tapped = true
			mu.Unlock()
		},
		func(float32, float32) {
			mu.Lock()
			held = true
			mu.Unlock()
		},
	)
	card.TouchDown(&mobile.TouchEvent{PointEvent: fyne.PointEvent{AbsolutePosition: fyne.NewPos(50, 80)}})
	waitForGUI(t, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return held
	})
	// Releasing after hold must NOT trigger a tap or duplicate long press.
	card.TouchUp(&mobile.TouchEvent{})
	card.Tapped(&fyne.PointEvent{})
	mu.Lock()
	gotTapped := tapped
	mu.Unlock()
	if gotTapped {
		t.Fatal("Tapped() should not open chat after long-press already fired")
	}
}

func TestAdaptivePollingBoostsAndRelaxes(t *testing.T) {
	view, _, cleanup := newWindowWithContact(t)
	defer cleanup()

	direct := &fakeDirectMessenger{syncStarted: make(chan struct{}, 16)}
	view.direct = direct
	view.connectedNodeID = 2

	// Long idle interval (5s) so nothing fires naturally until we boost.
	view.startAutomaticSyncWithRates(5*time.Second, 15*time.Millisecond, 75*time.Millisecond)
	defer view.StopAutomaticSync()

	// Boosting wakes the idle sleep immediately and runs multiple fast syncs.
	view.boostAutomaticSync()
	waitForGUI(t, func() bool {
		calls, _ := direct.syncSnapshot()
		return calls >= 2
	})

	// After the burst window expires, next interval relaxes back to idle (5s).
	time.Sleep(100 * time.Millisecond)
	if got := view.nextAutomaticSyncInterval(time.Now(), 5*time.Second, 15*time.Millisecond); got != 5*time.Second {
		t.Fatalf("nextAutomaticSyncInterval after burst = %v, want 5s idle", got)
	}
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
