package gui

import (
	"context"
	"errors"
	"fmt"
	"image/color"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/driver/mobile"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/Hemantabhusal/mesh_code/client/internal/chat"
	"github.com/Hemantabhusal/mesh_code/client/internal/contact"
	"github.com/Hemantabhusal/mesh_code/client/internal/discovery"
	"github.com/Hemantabhusal/mesh_code/client/internal/history"
	"github.com/Hemantabhusal/mesh_code/client/internal/metrics"
	"github.com/Hemantabhusal/mesh_code/client/internal/nodeapi"
	"github.com/Hemantabhusal/mesh_code/client/internal/security"
)

const (
	nodeConnectionTimeout           = 4 * time.Second
	messageBubbleMaxWidth           = 420
	mobileMessageBubbleMaxWidth     = 265
	maxQRImageBytes                 = 16 << 20
)

type NodeConnector interface {
	Status(context.Context) (nodeapi.Status, error)
	Register(context.Context, [8]byte, string) error
}

type DirectMessenger interface {
	Send(context.Context, uint16, chat.Contact, string) (history.Message, error)
	Sync(context.Context, uint16) (chat.SyncResult, error)
}

type presenceAnnouncer interface {
	AnnouncePresence(context.Context, uint16) error
}

type messageRowEntry struct {
	row fyne.CanvasObject
	msg history.Message
}

type Window struct {
	window                   fyne.Window
	application              fyne.App
	isMobile                 bool
	uiScale                  float32
	appearance               appearanceMode
	appearanceButton         *widget.Button
	settingsButton           *widget.Button
	backButton               *widget.Button
	mobileRoot               *fyne.Container
	contactsPane             fyne.CanvasObject
	chatPane                 fyne.CanvasObject
	showingChat              bool
	dotBackdrop              *dotMatrixBackground
	contactsBackdrop         *dotMatrixBackground
	sidebarBg                *canvas.Rectangle
	brandDot                 *fixedDot
	signalPill               *signalBadge
	chatSignalPill           *signalBadge
	nodeURL                  string
	peerNodeID               uint16
	ownNodeID                uint16
	applyNodeConfig          NodeConfigApplier
	identity                 *security.Identity
	service                  *chat.Service
	metrics                  *metrics.Logger
	node                     NodeConnector
	nodeSessionID            string
	direct                   DirectMessenger
	connectedNodeID          uint16
	sendInProgress           bool
	syncInProgress           bool
	nodeConnectionInProgress bool
	profileDirectory         string
	contacts                 []chat.Contact
	selected                 int
	identityStatus           *widget.Label
	contactList              *fyne.Container
	contactsScroll           *container.Scroll
	conversation             *fyne.Container
	conversationView         *container.Scroll
	messageRows              []messageRowEntry
	scrollShield             *keyboardSafeScrollShield
	conversationName         *widget.Label
	composer                 *backAwareEntry
	composerCounter          *widget.Label
	sendButton               *touchSendButton
	status                   *widget.Label
	connectionDot            *canvas.Circle
	connectionStatus         *widget.Label
	checkButton              *widget.Button
	nearbyButton             *widget.Button
	nearbyActive             bool
	nearbyCancel             context.CancelFunc
	nearbyNonce              [16]byte
	nearbySession            *discovery.LANSession
	nearbyPeers              map[string]discovery.LANPeer
	nearbyDialog             dialog.Dialog
	nearbyPeerList           *fyne.Container
	nearbyPeerStatus         *widget.Label
	nearbyRequestInProgress  bool
	nearbyRequestInstance    string
	nearbyGeneration         int
	automaticSyncCancel      context.CancelFunc
	automaticSyncWake        chan struct{}
	automaticSyncBurst       time.Duration
	automaticSyncBoostUntil  atomic.Int64
	automaticSyncRetryAfter  time.Time
	automaticSyncStatus      string
}

func NewWindow(
	window fyne.Window,
	identity *security.Identity,
	service *chat.Service,
	profileDirectory string,
	node NodeConnector,
	nodeSessionID string,
	direct DirectMessenger,
) (*Window, error) {
	return newWindowWithDeviceMode(
		window,
		identity,
		service,
		profileDirectory,
		node,
		nodeSessionID,
		direct,
		fyne.CurrentDevice().IsMobile(),
	)
}

func newWindowWithDeviceMode(
	window fyne.Window,
	identity *security.Identity,
	service *chat.Service,
	profileDirectory string,
	node NodeConnector,
	nodeSessionID string,
	direct DirectMessenger,
	isMobile bool,
) (*Window, error) {
	application := fyne.CurrentApp()
	appearance := restoreAppearance(application)
	dark := appearance == appearanceDark
	var savedOwnNodeID uint16
	if application != nil {
		if saved := application.Preferences().Int(OwnNodeIDPreferenceKey); saved > 0 && saved < int(^uint16(0)) {
			savedOwnNodeID = uint16(saved)
		}
	}
	contacts, err := service.Contacts()
	if err != nil {
		return nil, err
	}
	userHash := identity.UserHash()
	profileName := filepath.Base(filepath.Clean(profileDirectory))
	identityText := fmt.Sprintf("%s\nID %x", profileName, userHash[:4])
	if profileName == "profile" {
		identityText = fmt.Sprintf("ID %x", userHash[:4])
	}
	identityStatus := widget.NewLabel(identityText)
	window.SetTitle(fmt.Sprintf("Mesh — %s — %x", profileName, userHash))

	p := paletteFor(dark)
	view := &Window{
		window:           window,
		application:      application,
		isMobile:         isMobile,
		uiScale:          1.0,
		appearance:       appearance,
		dotBackdrop:      newDotMatrixBackground(dark),
		contactsBackdrop: newDotMatrixBackground(dark),
		sidebarBg:        canvas.NewRectangle(p.surfaceBg),
		brandDot:         newFixedDot(9, p.accent),
		nodeURL:          DefaultNodeURL,
		ownNodeID:        savedOwnNodeID,
		identity:         identity,
		service:          service,
		metrics:          metrics.NewLogger(profileDirectory),
		node:             node,
		nodeSessionID:    nodeSessionID,
		direct:           direct,
		profileDirectory: profileDirectory,
		contacts:         contacts,
		selected:         -1,
		identityStatus:   identityStatus,
		contactList:      container.NewVBox(),
		conversation:     container.NewVBox(),
		conversationName: widget.NewLabelWithStyle("No conversation selected", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		status:           widget.NewLabel(""),
		connectionDot:    canvas.NewCircle(p.offline),
		connectionStatus: widget.NewLabel("Node offline"),
	}
	view.identityStatus.Importance = widget.LowImportance
	view.status.Importance = widget.LowImportance
	view.status.Wrapping = fyne.TextWrapWord
	view.status.Hide()

	view.signalPill = newSignalBadge(dark, false, view.checkMessages)
	view.chatSignalPill = newSignalBadge(dark, true, view.checkMessages)

	view.conversationView = container.NewVScroll(view.conversation)
	view.composer = newBackAwareEntry(view.handleBackNavigation)
	view.composer.SetPlaceHolder("Message over LoRa…")
	view.composer.Disable()
	view.composer.OnSubmitted = func(string) { view.sendCurrent() }
	view.composer.OnChanged = func(string) { view.refreshComposerState() }
	view.composerCounter = widget.NewLabel(fmt.Sprintf("0/%d bytes", history.MaxMessageBytes))
	view.composerCounter.Importance = widget.LowImportance
	view.sendButton = newTouchSendButton(dark, isMobile, view.sendCurrent)
	view.sendButton.Disable()

	view.checkButton = widget.NewButtonWithIcon("Sync now", theme.ViewRefreshIcon(), view.checkMessages)
	if isMobile {
		view.checkButton.SetText("")
	}
	if node == nil {
		view.checkButton.Disable()
	}

	view.nearbyPeers = make(map[string]discovery.LANPeer)
	view.nearbyButton = widget.NewButtonWithIcon("Nearby", svgRadar, view.toggleNearby)
	view.nearbyButton.Importance = widget.HighImportance
	view.appearanceButton = widget.NewButtonWithIcon("", themeToggleIcon(dark), view.toggleAppearance)
	view.settingsButton = widget.NewButtonWithIcon("", theme.SettingsIcon(), view.openNodeSettings)
	view.backButton = widget.NewButtonWithIcon("", theme.NavigateBackIcon(), view.showMobileContacts)

	window.SetContent(view.content())
	if window.Canvas() != nil {
		window.Canvas().SetOnTypedKey(func(ev *fyne.KeyEvent) {
			if ev != nil && ev.Name == mobile.KeyBack {
				view.handleBackNavigation()
			}
		})
	}
	if !isMobile {
		window.Resize(fyne.NewSize(960, 640))
	}
	view.refreshContactList()
	if !isMobile && len(view.contacts) > 0 {
		view.selectContact(0)
	} else {
		view.refreshConversation()
	}
	view.startNodeConnection(false)
	if application != nil && application.Lifecycle() != nil {
		application.Lifecycle().SetOnEnteredForeground(func() {
			fyne.Do(func() {
				view.automaticSyncRetryAfter = time.Time{}
				if view.connectedNodeID == 0 {
					view.startNodeConnection(true)
				} else {
					view.announcePresenceAsync(view.connectedNodeID)
					view.boostAutomaticSync()
					view.startMessageSync(false)
				}
			})
		})
	}
	return view, nil
}

// setStatus records status text and displays the compact notice bar only when
// visible is true and text is non-empty, preventing background offline retries
// from flashing technical banners or shifting the layout.
func (w *Window) setStatus(text string, visible bool) {
	if w.status == nil {
		return
	}
	w.status.SetText(text)
	if visible && strings.TrimSpace(text) != "" {
		w.status.Show()
	} else {
		w.status.Hide()
	}
}

func (w *Window) content() fyne.CanvasObject {
	showQR := widget.NewButtonWithIcon("My QR", svgQR, w.showOwnQR)
	tools := container.NewGridWithColumns(2, showQR, w.nearbyButton)

	brandTitle := widget.NewLabelWithStyle("MESH", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	brand := container.NewHBox(w.brandDot, brandTitle)
	contactsTitle := widget.NewLabelWithStyle("CONVERSATIONS", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	contactsTitle.Importance = widget.LowImportance

	chatLayers := []fyne.CanvasObject{w.dotBackdrop}
	if w.isMobile {
		w.scrollShield = newKeyboardSafeScrollShield(w.window, w.composer, w.handleBackNavigation, w.handleChatHold)
		chatLayers = append(chatLayers, w.scrollShield)
	}
	chatLayers = append(chatLayers, w.conversationView)
	chatCanvas := container.New(&resizeAwareStack{
		onHeightShrink: func(oldH, newH float32) {
			if w.conversationView == nil || w.conversation == nil {
				return
			}
			// If the user was near the bottom before the soft keyboard opened,
			// keep the latest messages scrolled right above the keyboard.
			if conversationNearBottom(
				float64(w.conversationView.Offset.Y),
				float64(w.conversation.Size().Height),
				float64(oldH),
			) {
				go fyne.Do(func() {
					if w.conversationView != nil {
						w.conversationView.ScrollToBottom()
					}
				})
			}
		},
	}, chatLayers...)
	composerRow := container.NewBorder(nil, nil, nil, w.sendButton, w.composer)
	counterRow := container.NewBorder(nil, nil, nil, w.composerCounter)
	composerBox := container.NewPadded(container.NewVBox(w.status, composerRow, counterRow))

	if w.isMobile {
		// Unified sleek Contacts screen (no double-stacked header).
		topRow := container.NewBorder(
			nil, nil,
			brand,
			container.NewHBox(w.signalPill, w.appearanceButton),
		)
		idStrip := container.NewBorder(nil, nil, w.identityStatus, nil)
		contactsHeader := container.NewVBox(
			topRow,
			idStrip,
			tools,
			widget.NewSeparator(),
			contactsTitle,
		)
		w.contactsScroll = container.NewVScroll(w.contactList)
		w.contactsPane = container.NewStack(
			w.contactsBackdrop,
			container.NewPadded(
				container.NewBorder(contactsHeader, nil, nil, nil, w.contactsScroll),
			),
		)

		// Dedicated full-screen Chat pane over the precision dotted canvas.
		chatHeader := container.NewBorder(
			nil, nil,
			container.NewHBox(w.backButton, w.conversationName),
			w.chatSignalPill,
		)
		chatBottom := container.NewVBox(
			widget.NewSeparator(),
			composerBox,
		)
		w.chatPane = container.NewBorder(
			container.NewVBox(container.NewPadded(chatHeader), widget.NewSeparator()),
			chatBottom,
			nil,
			nil,
			chatCanvas,
		)

		w.mobileRoot = container.NewStack(w.contactsPane)
		w.showingChat = false
		return container.New(&mobileScaleLayout{
			onSize: func(size fyne.Size) {
				go fyne.Do(func() { w.applyMobileScaleBoost(size) })
			},
		}, w.mobileRoot)
	}

	// Desktop (Laptop): balanced 2-pane studio layout with consistent cross-DPI sizing.
	sidebarTop := container.NewBorder(nil, nil, brand, w.appearanceButton)
	holdHint := widget.NewLabel("Right-click a contact for options")
	holdHint.Importance = widget.LowImportance
	leftHeader := container.NewVBox(
		sidebarTop,
		w.identityStatus,
		tools,
		widget.NewSeparator(),
		contactsTitle,
		holdHint,
	)
	leftScroll := container.NewVScroll(w.contactList)
	leftPanel := container.NewBorder(leftHeader, nil, nil, nil, leftScroll)

	leftMin := canvas.NewRectangle(color.Transparent)
	leftMin.SetMinSize(fyne.NewSize(250, 0))
	left := container.NewStack(w.sidebarBg, leftMin, container.NewPadded(leftPanel))

	rightHeader := container.NewBorder(
		nil, nil,
		w.conversationName,
		container.NewHBox(w.signalPill, w.checkButton),
	)
	rightBottom := container.NewVBox(
		widget.NewSeparator(),
		composerBox,
	)
	right := container.NewBorder(
		container.NewVBox(container.NewPadded(rightHeader), widget.NewSeparator()),
		rightBottom,
		nil,
		nil,
		chatCanvas,
	)

	split := container.NewHSplit(left, right)
	split.Offset = 0.28
	return split
}

func (w *Window) updateSignalWidgets(connected, connecting bool, nodeID uint16) {
	if w.signalPill != nil {
		w.signalPill.SetState(connected, connecting, nodeID)
	}
	if w.chatSignalPill != nil {
		w.chatSignalPill.SetState(connected, connecting, nodeID)
	}
}

func (w *Window) markNodeOffline() {
	wasConnected := w.connectedNodeID
	w.connectedNodeID = 0
	if wasConnected != 0 && w.metrics != nil {
		_ = w.metrics.Record(metrics.Entry{
			Event:  "node_disconnected",
			NodeID: wasConnected,
		})
	}
	p := paletteFor(w.isDark())
	if w.connectionDot != nil {
		w.connectionDot.FillColor = p.offline
		w.connectionDot.Refresh()
	}
	if w.connectionStatus != nil {
		w.connectionStatus.SetText("Node offline")
	}
	w.updateSignalWidgets(false, false, 0)
	if w.checkButton != nil {
		if w.node != nil && !w.nodeConnectionInProgress && !w.syncInProgress {
			w.checkButton.Enable()
		} else {
			w.checkButton.Disable()
		}
	}
}

func (w *Window) announcePresenceAsync(localNode uint16) {
	announcer, ok := w.direct.(presenceAnnouncer)
	if !ok || localNode == 0 {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), nodeConnectionTimeout)
		defer cancel()
		_ = announcer.AnnouncePresence(ctx, localNode)
	}()
}

func (w *Window) startNodeConnection(syncAfterConnect bool) {
	if w.node == nil || w.nodeConnectionInProgress {
		return
	}
	w.nodeConnectionInProgress = true
	w.updateSignalWidgets(false, true, 0)
	if w.checkButton != nil {
		w.checkButton.Disable()
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), nodeConnectionTimeout)
		defer cancel()
		status, err := connectNode(ctx, w.node, w.identity, w.nodeSessionID)
		fyne.Do(func() {
			w.nodeConnectionInProgress = false
			if err != nil {
				w.automaticSyncRetryAfter = time.Now().Add(automaticSyncFailureBackoff)
				w.automaticSyncStatus = "Node: " + friendlyNodeError(err)
				w.markNodeOffline()
				if !w.nearbyActive {
					// Keep the screen calm: record status quietly while the
					// Signal Pill shows "Offline · Tap" instead of a loud banner.
					w.setStatus(w.automaticSyncStatus, false)
				}
				return
			}
			w.automaticSyncRetryAfter = time.Time{}
			if w.automaticSyncStatus != "" && w.status.Text == w.automaticSyncStatus {
				w.setStatus("", false)
			}
			w.automaticSyncStatus = ""
			p := paletteFor(w.isDark())
			w.connectionDot.FillColor = p.online
			w.connectionDot.Refresh()
			w.connectionStatus.SetText(fmt.Sprintf("Node %d connected", status.NodeID))
			w.connectedNodeID = status.NodeID
			w.ownNodeID = status.NodeID
			if w.metrics != nil {
				_ = w.metrics.Record(metrics.Entry{
					Event:         "node_connected",
					NodeID:        status.NodeID,
					HasSignal:     status.HaveLastRx,
					RSSIDbm:       status.LastRxRSSIDbm,
					SNRDb:         status.LastRxSNRDb,
					TxDurationMs:  status.LastTxDurationMs,
					TxPackets:     status.TxPackets,
					RxPackets:     status.RxPackets,
					RxCRCErrors:   status.RxCRCErrors,
					CADBusyEvents: status.CADBusyEvents,
					Detail:        fmt.Sprintf("fw=%s q=%d inbox=%d", status.FirmwareVersion, status.PersistentQueueDepth, status.PersistentInboxDepth),
				})
			}
			w.updateSignalWidgets(true, false, status.NodeID)
			if w.application != nil {
				w.application.Preferences().SetInt(OwnNodeIDPreferenceKey, int(status.NodeID))
			}
			if (w.direct != nil || w.node != nil) && !w.syncInProgress {
				w.checkButton.Enable()
			}
			w.announcePresenceAsync(status.NodeID)
			if syncAfterConnect {
				w.startMessageSync(false)
			}
		})
	}()
}

func connectNode(
	ctx context.Context,
	node NodeConnector,
	identity *security.Identity,
	sessionID string,
) (nodeapi.Status, error) {
	if node == nil || identity == nil {
		return nodeapi.Status{}, fmt.Errorf("node connector and identity are required")
	}
	status, err := node.Status(ctx)
	if err != nil {
		return nodeapi.Status{}, err
	}
	if !status.RadioReady {
		return nodeapi.Status{}, fmt.Errorf("node %d radio is unavailable", status.NodeID)
	}
	if err := node.Register(ctx, [8]byte(identity.UserHash()), sessionID); err != nil {
		return nodeapi.Status{}, err
	}
	return status, nil
}

func (w *Window) refreshContactList() {
	w.contactList.RemoveAll()
	if len(w.contacts) == 0 {
		empty := widget.NewLabel("No conversations yet.\nTap Nearby on shared Wi-Fi to add someone.")
		empty.Wrapping = fyne.TextWrapWord
		empty.Importance = widget.LowImportance
		w.contactList.Add(container.NewPadded(empty))
		w.contactList.Refresh()
		return
	}
	dark := w.isDark()
	for contactIndex, savedContact := range w.contacts {
		index := contactIndex
		peer := savedContact
		preview, ts := w.contactPreview(peer.Card.UserHash)
		selected := !w.isMobile && index == w.selected
		card := newContactCard(
			peer,
			preview,
			ts,
			selected,
			dark,
			func() { w.selectContact(index) },
			func(anchorTop, anchorBottom float32) { w.showContactActions(peer, anchorTop, anchorBottom) },
		)
		card.scroll = w.contactsScroll
		w.contactList.Add(card)
	}
	w.contactList.Refresh()
}

func (w *Window) contactPreview(peerHash string) (string, string) {
	if w.service == nil {
		return "", ""
	}
	messages, err := w.service.Messages(peerHash)
	if err != nil || len(messages) == 0 {
		return "", ""
	}
	last := messages[len(messages)-1]
	ts := ""
	if !last.CreatedAt.IsZero() {
		ts = last.CreatedAt.Local().Format("15:04")
	}
	prefix := ""
	if last.Direction == history.DirectionOutgoing {
		prefix = "You: "
	}
	return prefix + last.Body, ts
}

// refreshComposerState updates the live byte counter and enables Send only
// when a non-empty message fits the LoRa limit.
func (w *Window) refreshComposerState() {
	if w.composer == nil {
		return
	}
	byteCount := len([]byte(w.composer.Text))
	if w.composerCounter != nil {
		w.composerCounter.SetText(fmt.Sprintf("%d/%d bytes", byteCount, history.MaxMessageBytes))
	}
	if w.sendButton == nil {
		return
	}
	if w.selected >= 0 && !w.sendInProgress && byteCount > 0 && byteCount <= history.MaxMessageBytes {
		w.sendButton.Enable()
	} else {
		w.sendButton.Disable()
	}
}

func (w *Window) focusComposer() {
	if w.isMobile || w.window == nil || w.composer == nil || w.composer.Disabled() {
		return
	}
	w.window.Canvas().Focus(w.composer)
}

func directNotConfiguredText() string {
	return "No peer node set. Relaunch with MESH_DIRECT_PEER_NODE_ID set to the other node's ID (1 or 4)."
}

func (w *Window) selectContact(index int) {
	if index < 0 || index >= len(w.contacts) {
		return
	}
	w.selected = index
	w.conversationName.SetText(w.contacts[index].Name)
	if !w.sendInProgress {
		w.composer.Enable()
	}
	w.refreshComposerState()
	w.setStatus("", false)
	w.refreshContactList()
	if w.isMobile {
		w.showMobileChat()
	}
	w.refreshConversationStick()
	w.focusComposer()
}

func (w *Window) showMobileChat() {
	if !w.isMobile || w.mobileRoot == nil || w.chatPane == nil {
		return
	}
	w.showingChat = true
	w.mobileRoot.Objects = []fyne.CanvasObject{w.chatPane}
	w.mobileRoot.Refresh()
}

func (w *Window) showMobileContacts() {
	if !w.isMobile || w.mobileRoot == nil || w.contactsPane == nil {
		return
	}
	if w.window != nil && w.window.Canvas() != nil {
		w.window.Canvas().Unfocus()
	}
	w.showingChat = false
	w.refreshContactList()
	w.mobileRoot.Objects = []fyne.CanvasObject{w.contactsPane}
	w.mobileRoot.Refresh()
}

// handleBackNavigation implements Android one-step back behavior:
// 1. If a sheet or dialog overlay is open, dismiss it first.
// 2. If inside a mobile conversation, return to the conversations list.
// 3. Otherwise (on the root screen), delegate to the OS to leave the app.
func (w *Window) handleBackNavigation() {
	if w.window != nil && w.window.Canvas() != nil {
		if top := w.window.Canvas().Overlays().Top(); top != nil {
			if w.nearbyDialog != nil {
				w.nearbyDialog.Hide()
			} else {
				w.window.Canvas().Overlays().Remove(top)
			}
			return
		}
	}
	if w.isMobile && w.showingChat {
		w.showMobileContacts()
		return
	}
	if w.application != nil {
		if drv, ok := w.application.Driver().(mobile.Driver); ok {
			drv.GoBack()
		}
	}
}

func (w *Window) sendCurrent() {
	if w.selected < 0 || w.selected >= len(w.contacts) {
		w.setStatus("Select a contact before sending.", true)
		return
	}
	if w.sendInProgress {
		return
	}
	if w.direct == nil {
		w.setStatus(directNotConfiguredText(), true)
		return
	}
	if w.connectedNodeID == 0 {
		w.setStatus("Connect to a MeshNode Wi-Fi before sending.", true)
		if w.node != nil {
			w.startNodeConnection(true)
		}
		return
	}

	peer := w.contacts[w.selected]
	body := w.composer.Text
	if strings.TrimSpace(body) == "" {
		return
	}
	if len([]byte(body)) > history.MaxMessageBytes {
		w.setStatus(fmt.Sprintf(
			"Your message is %d bytes — the LoRa limit is %d bytes. Shorten it and try again.",
			len([]byte(body)), history.MaxMessageBytes), true)
		w.refreshComposerState()
		return
	}
	sourceNode := w.connectedNodeID
	w.sendInProgress = true
	w.sendButton.Disable()
	// On mobile, never disable the Entry during send — disabling tears down
	// focus and makes the Android soft keyboard bounce closed and reopen.
	if !w.isMobile {
		w.composer.Disable()
	}
	w.setStatus("Sending…", true)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), nodeConnectionTimeout)
		defer cancel()
		message, err := w.direct.Send(ctx, sourceNode, peer, body)
		fyne.Do(func() {
			w.sendInProgress = false
			if !w.isMobile && w.selected >= 0 && w.selected < len(w.contacts) {
				w.composer.Enable()
			}
			if message.ID != "" || err == nil {
				w.composer.SetText("")
			}
			w.refreshComposerState()
			w.refreshConversationStick()
			w.refreshContactList()
			if err != nil {
				w.setStatus("Send failed. "+friendlyNodeError(err), true)
				if errors.Is(err, chat.ErrPeerNodeUnknown) {
					w.announcePresenceAsync(sourceNode)
				} else if isNodeDisconnectError(err) {
					w.markNodeOffline()
					w.automaticSyncRetryAfter = time.Time{}
					if w.node != nil {
						w.startNodeConnection(true)
					}
				}
				w.focusComposer()
				return
			}
			w.setStatus("Stored durably on node.", false)
			w.boostAutomaticSync()
			w.focusComposer()
		})
	}()
}

func isNodeDisconnectError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, nodeapi.ErrNotRegistered) {
		return true
	}
	var apiErr *nodeapi.Error
	if errors.As(err, &apiErr) {
		return apiErr.StatusCode == http.StatusUnauthorized
	}
	lower := strings.ToLower(err.Error())
	return strings.Contains(lower, "context deadline exceeded") ||
		strings.Contains(lower, "client.timeout") ||
		strings.Contains(lower, "connection refused") ||
		strings.Contains(lower, "no route to host") ||
		strings.Contains(lower, "network is unreachable") ||
		strings.Contains(lower, "unauthorized") ||
		strings.Contains(lower, "contact node:")
}

func (w *Window) checkMessages() {
	if w.connectedNodeID == 0 && w.node != nil {
		w.automaticSyncRetryAfter = time.Time{}
		w.automaticSyncStatus = ""
		w.setStatus("Connecting…", true)
		w.startNodeConnection(true)
		return
	}
	w.startMessageSync(true)
}

func (w *Window) startMessageSync(manual bool) {
	if w.syncInProgress {
		return
	}
	if w.direct == nil {
		if manual {
			w.setStatus(directNotConfiguredText(), true)
		}
		return
	}
	if w.connectedNodeID == 0 {
		if manual {
			w.setStatus("Connect to a node before checking messages.", true)
		}
		return
	}

	localNode := w.connectedNodeID
	w.syncInProgress = true
	w.checkButton.Disable()
	if manual {
		w.automaticSyncStatus = ""
		w.setStatus("Syncing…", true)
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), nodeConnectionTimeout)
		defer cancel()
		result, err := w.direct.Sync(ctx, localNode)
		fyne.Do(func() {
			w.syncInProgress = false
			if w.connectedNodeID != 0 && w.direct != nil {
				w.checkButton.Enable()
			}
			if err != nil {
				w.markNodeOffline()
				if manual {
					w.setStatus("Check messages failed. "+friendlyNodeError(err), true)
					return
				}
				w.automaticSyncRetryAfter = time.Now().Add(automaticSyncFailureBackoff)
				w.automaticSyncStatus = "Automatic sync paused. " + friendlyNodeError(err)
				if !w.nearbyActive {
					// Stay calm on background retries; Signal Pill shows Offline.
					w.setStatus(w.automaticSyncStatus, false)
				}
				return
			}
			if result.Received > 0 || result.DeliveriesConfirmed > 0 || result.AcknowledgementsSent > 0 {
				w.boostAutomaticSync()
			}
			if result.Received > 0 || result.DeliveriesConfirmed > 0 || result.OutboxUpdated > 0 {
				w.refreshConversation()
			}
			if result.Received > 0 || result.DeliveriesConfirmed > 0 || result.LocatorsLearned > 0 {
				w.refreshContactsFromStore()
				w.refreshContactList()
			}
			w.automaticSyncRetryAfter = time.Time{}
			if w.automaticSyncStatus != "" && w.status.Text == w.automaticSyncStatus {
				w.setStatus("", false)
			}
			w.automaticSyncStatus = ""
			if manual || syncResultHasActivity(result) {
				if manual && !syncResultHasActivity(result) {
					w.setStatus("Up to date.", true)
				} else {
					w.setStatus(formatSyncResult(result), manual)
				}
			} else if result.LocatorsLearned > 0 && strings.Contains(w.status.Text, "Finding contact's node") {
				w.setStatus("Contact's node found. Ready to send.", true)
			}
		})
	}()
}

// refreshContactsFromStore reloads the in-memory contact slice (including any
// newly learned peer node locators) without altering scroll position, focus,
// or mobile navigation state.
func (w *Window) refreshContactsFromStore() {
	if w.service == nil {
		return
	}
	var selectedHash string
	if w.selected >= 0 && w.selected < len(w.contacts) {
		selectedHash = w.contacts[w.selected].Card.UserHash
	}
	contacts, err := w.service.Contacts()
	if err != nil {
		return
	}
	w.contacts = contacts
	w.selected = -1
	if selectedHash != "" {
		for index, saved := range contacts {
			if saved.Card.UserHash == selectedHash {
				w.selected = index
				break
			}
		}
	}
}

func syncResultHasActivity(result chat.SyncResult) bool {
	return result.Received != 0 || result.Duplicates != 0 || result.Rejected != 0 ||
		result.AcknowledgementsSent != 0 || result.DeliveriesConfirmed != 0
}

func formatSyncResult(result chat.SyncResult) string {
	return fmt.Sprintf(
		"Checked messages: %d received, %d duplicate, %d rejected, "+
			"%d acknowledgements sent, %d delivery confirmed.",
		result.Received,
		result.Duplicates,
		result.Rejected,
		result.AcknowledgementsSent,
		result.DeliveriesConfirmed,
	)
}

func conversationNearBottom(offsetY, contentHeight, viewportHeight float64) bool {
	if viewportHeight <= 0 || contentHeight <= viewportHeight {
		return true
	}
	return contentHeight-viewportHeight-offsetY <= 80
}

func (w *Window) refreshConversation() {
	w.refreshConversationMode(false)
}

func (w *Window) refreshConversationStick() {
	w.refreshConversationMode(true)
}

func (w *Window) refreshConversationMode(stickToBottom bool) {
	wasNearBottom := true
	var previousOffset fyne.Position
	if w.conversationView != nil {
		previousOffset = w.conversationView.Offset
		wasNearBottom = conversationNearBottom(
			float64(previousOffset.Y),
			float64(w.conversation.Size().Height),
			float64(w.conversationView.Size().Height),
		)
	}
	w.conversation.RemoveAll()
	w.messageRows = nil
	dark := w.isDark()
	if w.selected < 0 || w.selected >= len(w.contacts) {
		w.conversation.Add(buildEmptyConversationState("", dark))
		w.conversation.Refresh()
		return
	}
	messages, err := w.service.Messages(w.contacts[w.selected].Card.UserHash)
	if err != nil {
		w.setStatus(friendlyNodeError(err), true)
		return
	}
	if len(messages) == 0 {
		w.conversation.Add(buildEmptyConversationState(w.contacts[w.selected].Name, dark))
		w.conversation.Refresh()
		return
	}
	maxWidth := float32(messageBubbleMaxWidth)
	if w.isMobile {
		maxWidth = mobileMessageBubbleMaxWidth
	}
	currentDay := ""
	for _, msg := range messages {
		msgCopy := msg
		day := msg.CreatedAt.Local().Format("2006-01-02")
		if day != currentDay {
			currentDay = day
			w.conversation.Add(buildDateChip(msg.CreatedAt.Local().Format("Mon · Jan 2"), dark))
		}
		var onSecondary func(anchorTop, anchorBottom float32)
		if !w.isMobile {
			onSecondary = func(anchorTop, anchorBottom float32) {
				w.showMessageActions(msgCopy, anchorTop, anchorBottom)
			}
		}
		row := buildHoldableChatBubble(msgCopy, maxWidth, dark, onSecondary)
		w.messageRows = append(w.messageRows, messageRowEntry{row: row, msg: msgCopy})
		w.conversation.Add(row)
	}
	w.conversation.Refresh()
	if w.conversationView == nil {
		return
	}
	if stickToBottom || wasNearBottom {
		w.conversationView.Refresh()
		w.conversationView.ScrollToBottom()
		// On mobile, switching to chatPane lays out the scroll container on the
		// next frame, so re-scroll once layout completes.
		if w.isMobile {
			time.AfterFunc(60*time.Millisecond, func() {
				fyne.Do(func() {
					if w.conversationView != nil {
						w.conversationView.ScrollToBottom()
					}
				})
			})
		}
	} else {
		w.conversationView.ScrollToOffset(previousOffset)
	}
}

func messageBubble(msg history.Message) fyne.CanvasObject {
	return buildChatBubble(msg, messageBubbleMaxWidth, false)
}

// handleChatHold maps a mobile long-press inside chatCanvas to the message
// bubble under the user's finger and opens the compact delete pill anchored
// cleanly to that exact message's vertical bounds.
func (w *Window) handleChatHold(localPos, absPos fyne.Position) {
	if w.conversationView == nil || len(w.messageRows) == 0 {
		return
	}
	shieldTopY := absPos.Y - localPos.Y
	contentY := localPos.Y + w.conversationView.Offset.Y
	for _, entry := range w.messageRows {
		pos := entry.row.Position()
		sz := entry.row.Size()
		if contentY >= pos.Y && contentY <= pos.Y+sz.Height {
			rowTop := shieldTopY + pos.Y - w.conversationView.Offset.Y
			rowBottom := rowTop + sz.Height
			w.showMessageActions(entry.msg, rowTop, rowBottom)
			return
		}
	}
}

func formatMessageMeta(message history.Message) string {
	state := formatState(message.State)
	if message.CreatedAt.IsZero() {
		return state
	}
	return fmt.Sprintf("%s · %s", state, message.CreatedAt.Local().Format("15:04"))
}

func formatState(state history.State) string {
	switch state {
	case history.StateSubmitting:
		return "Submitting"
	case history.StateQueuedOnNode:
		return "Queued on node (durable)"
	case history.StateTransmitting:
		return "Transmitting / retrying"
	case history.StateWaitingAck:
		return "Waiting for delivery acknowledgement"
	case history.StateDelivered:
		return "Delivered"
	case history.StateReceived:
		return "Received"
	case history.StateFailed:
		return "Failed"
	case history.StateExpired:
		return "Expired"
	default:
		return string(state)
	}
}

func (w *Window) reloadContacts(selectedHash string) error {
	contacts, err := w.service.Contacts()
	if err != nil {
		return err
	}
	w.contacts = contacts
	w.refreshContactList()
	for index, savedContact := range contacts {
		if savedContact.Card.UserHash == selectedHash {
			w.selectContact(index)
			break
		}
	}
	return nil
}

func (w *Window) showOwnQR() {
	userHash := w.identity.UserHash()
	fileName := fmt.Sprintf("mesh-contact-%x.png", userHash)
	path := filepath.Join(w.profileDirectory, fileName)
	if err := contact.WriteQRImage(path, contact.NewCard(w.identity)); err != nil {
		w.showError(err)
		return
	}
	qrImage := canvas.NewImageFromFile(path)
	content := container.NewPadded(buildQRShowcaseCard(qrImage, fmt.Sprintf("%x", userHash[:4]), w.isDark()))
	qrDialog := dialog.NewCustomConfirm(
		"My Identity QR",
		"Save PNG",
		"Close",
		content,
		func(save bool) {
			if save {
				w.saveQR(path, fileName)
			}
		},
		w.window,
	)
	s := currentUIScale()
	dialogSize := fyne.NewSize(340*s, 390*s)
	if w.isMobile {
		dialogSize = fyne.NewSize(316*s, 375*s)
	}
	qrDialog.Resize(dialogSize)
	qrDialog.Show()
}

func (w *Window) saveQR(sourcePath, fileName string) {
	save := dialog.NewFileSave(func(writer fyne.URIWriteCloser, err error) {
		if err != nil {
			w.showError(err)
			return
		}
		if writer == nil {
			return
		}
		encoded, readErr := os.ReadFile(sourcePath)
		if readErr == nil {
			_, readErr = writer.Write(encoded)
		}
		closeErr := writer.Close()
		if readErr != nil {
			w.showError(readErr)
			return
		}
		if closeErr != nil {
			w.showError(closeErr)
			return
		}
		w.setStatus("Contact QR saved.", true)
	}, w.window)
	save.SetFileName(fileName)
	save.SetFilter(storage.NewExtensionFileFilter([]string{".png"}))
	save.Show()
}

func (w *Window) showError(err error) {
	friendly := friendlyNodeError(err)
	w.setStatus(friendly, true)
	dialog.ShowError(errors.New(friendly), w.window)
}
