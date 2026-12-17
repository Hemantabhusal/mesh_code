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
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/Hemantabhusal/mesh_code/client/internal/chat"
	"github.com/Hemantabhusal/mesh_code/client/internal/contact"
	"github.com/Hemantabhusal/mesh_code/client/internal/discovery"
	"github.com/Hemantabhusal/mesh_code/client/internal/history"
	"github.com/Hemantabhusal/mesh_code/client/internal/nodeapi"
	"github.com/Hemantabhusal/mesh_code/client/internal/security"
)

const (
	nodeConnectionTimeout           = 4 * time.Second
	messageBubbleMinimumWidth       = 280
	mobileMessageBubbleMinimumWidth = 180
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

type Window struct {
	window                   fyne.Window
	application              fyne.App
	isMobile                 bool
	appearance               appearanceMode
	appearanceButton         *widget.Button
	settingsButton           *widget.Button
	backButton               *widget.Button
	mobileRoot               *fyne.Container
	contactsPane             fyne.CanvasObject
	chatPane                 fyne.CanvasObject
	showingChat              bool
	nodeURL                  string
	peerNodeID               uint16
	ownNodeID                uint16
	applyNodeConfig          NodeConfigApplier
	identity                 *security.Identity
	service                  *chat.Service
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
	conversation             *fyne.Container
	conversationView         *container.Scroll
	conversationName         *widget.Label
	composer                 *widget.Entry
	composerCounter          *widget.Label
	sendButton               *widget.Button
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
		// Mobile app-storage directory is literally named "profile"; an ID-only line is cleaner.
		identityText = fmt.Sprintf("ID %x", userHash[:4])
	}
	identityStatus := widget.NewLabel(identityText)
	window.SetTitle(fmt.Sprintf("Mesh — %s — %x", profileName, userHash))

	view := &Window{
		window:           window,
		application:      application,
		isMobile:         isMobile,
		appearance:       appearance,
		nodeURL:          DefaultNodeURL,
		ownNodeID:        savedOwnNodeID,
		identity:         identity,
		service:          service,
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
		composer:         widget.NewEntry(),
		status:           widget.NewLabel(""),
		connectionDot:    canvas.NewCircle(color.NRGBA{R: 170, G: 74, B: 74, A: 255}),
		connectionStatus: widget.NewLabel("Node offline"),
	}
	view.identityStatus.Importance = widget.LowImportance
	view.conversationView = container.NewVScroll(view.conversation)
	view.composer.SetPlaceHolder("Message")
	view.composer.Disable()
	view.composer.OnSubmitted = func(string) { view.sendCurrent() }
	view.composer.OnChanged = func(string) { view.refreshComposerState() }
	view.composerCounter = widget.NewLabel(fmt.Sprintf("0/%d bytes", history.MaxMessageBytes))
	view.composerCounter.Importance = widget.LowImportance
	view.sendButton = widget.NewButtonWithIcon("Send", theme.MailSendIcon(), view.sendCurrent)
	view.sendButton.Importance = widget.HighImportance
	view.sendButton.Disable()
	view.checkButton = widget.NewButtonWithIcon("Sync now", theme.ViewRefreshIcon(), view.checkMessages)
	if isMobile {
		view.checkButton.SetText("")
	}
	view.checkButton.Disable()
	view.nearbyPeers = make(map[string]discovery.LANPeer)
	view.nearbyButton = widget.NewButtonWithIcon("Nearby", theme.SearchIcon(), view.toggleNearby)
	view.nearbyButton.Importance = widget.HighImportance
	view.appearanceButton = widget.NewButtonWithIcon("", theme.ColorPaletteIcon(), view.toggleAppearance)
	view.settingsButton = widget.NewButtonWithIcon("", theme.SettingsIcon(), view.openNodeSettings)
	view.backButton = widget.NewButtonWithIcon("Back", theme.NavigateBackIcon(), view.showMobileContacts)

	window.SetContent(view.content())
	if !isMobile {
		window.Resize(fyne.NewSize(1080, 720))
	}
	view.refreshContactList()
	if !isMobile && len(view.contacts) > 0 {
		view.selectContact(0)
	}
	view.startNodeConnection(false)
	return view, nil
}

func (w *Window) content() fyne.CanvasObject {
	showQR := widget.NewButtonWithIcon("My QR", theme.AccountIcon(), w.showOwnQR)
	tools := container.NewGridWithColumns(2, showQR, w.nearbyButton)

	accentDot := canvas.NewCircle(theme.Color(theme.ColorNamePrimary))
	accentDot.Resize(fyne.NewSize(9, 9))
	brand := container.NewHBox(accentDot, widget.NewLabelWithStyle("Mesh", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}))
	tagline := widget.NewLabel("Offline LoRa messenger")
	tagline.Importance = widget.LowImportance
	contactsTitle := widget.NewLabelWithStyle("CONVERSATIONS", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	contactsTitle.Importance = widget.LowImportance
	// No settings gear in the header on any platform: the node URL defaults
	// to the Heltec AP address (env vars override on desktop) and peer
	// locators are learned automatically. The palette button stays.
	holdHint := widget.NewLabel("Hold a name for more options")
	holdHint.Importance = widget.LowImportance
	identityRow := container.NewBorder(nil, nil, nil, w.appearanceButton, w.identityStatus)
	headerItems := []fyne.CanvasObject{brand}
	if !w.isMobile {
		headerItems = append(headerItems, tagline)
	}
	headerItems = append(headerItems,
		identityRow,
		tools,
		widget.NewSeparator(),
		contactsTitle,
	)
	if !w.isMobile {
		headerItems = append(headerItems, holdHint)
	}
	leftHeader := container.NewVBox(headerItems...)
	leftScroll := container.NewVScroll(w.contactList)
	leftPanel := container.NewBorder(leftHeader, nil, nil, nil, leftScroll)

	w.connectionDot.Resize(fyne.NewSize(10, 10))
	w.status.Wrapping = fyne.TextWrapWord
	composerRow := container.NewBorder(nil, nil, nil, w.sendButton, w.composer)
	counterRow := container.NewBorder(nil, nil, nil, w.composerCounter, widget.NewLabel(""))

	if w.isMobile {
		connectionRow := container.NewBorder(
			nil,
			nil,
			nil,
			w.checkButton,
			container.NewHBox(w.connectionDot, w.connectionStatus),
		)
		topBar := container.NewVBox(
			container.NewPadded(container.NewVBox(connectionRow, w.status)),
			widget.NewSeparator(),
		)
		w.contactsPane = container.NewPadded(leftPanel)

		chatHeader := container.NewBorder(nil, nil, w.backButton, nil, w.conversationName)
		chatBottom := container.NewVBox(widget.NewSeparator(), composerRow, counterRow)
		w.chatPane = container.NewBorder(
			container.NewPadded(chatHeader),
			container.NewPadded(chatBottom),
			nil,
			nil,
			w.conversationView,
		)

		w.mobileRoot = container.NewStack(w.contactsPane)
		w.showingChat = false
		return container.NewBorder(topBar, nil, nil, nil, w.mobileRoot)
	}

	leftSize := canvas.NewRectangle(color.Transparent)
	leftSize.SetMinSize(fyne.NewSize(280, 0))
	left := container.NewStack(leftSize, container.NewPadded(leftPanel))

	connectionStatus := container.NewHBox(w.connectionDot, w.connectionStatus, w.checkButton)
	header := container.NewBorder(nil, nil, nil, connectionStatus, w.conversationName)
	bottom := container.NewVBox(widget.NewSeparator(), w.status, composerRow, counterRow)
	right := container.NewBorder(container.NewPadded(header), container.NewPadded(bottom), nil, nil, w.conversationView)

	split := container.NewHSplit(left, right)
	split.Offset = 0.29
	return split
}

func (w *Window) markNodeOffline() {
	w.connectedNodeID = 0
	if w.connectionDot != nil {
		w.connectionDot.FillColor = color.NRGBA{R: 170, G: 74, B: 74, A: 255}
		w.connectionDot.Refresh()
	}
	if w.connectionStatus != nil {
		w.connectionStatus.SetText("Node offline")
	}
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
					w.status.SetText(w.automaticSyncStatus)
				}
				return
			}
			w.automaticSyncRetryAfter = time.Time{}
			if w.automaticSyncStatus != "" && w.status.Text == w.automaticSyncStatus {
				w.status.SetText("")
			}
			w.automaticSyncStatus = ""
			w.connectionDot.FillColor = color.NRGBA{R: 48, G: 143, B: 82, A: 255}
			w.connectionDot.Refresh()
			w.connectionStatus.SetText(fmt.Sprintf("Node %d connected", status.NodeID))
			w.connectedNodeID = status.NodeID
			w.ownNodeID = status.NodeID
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
	// The UI becomes connected only after both node readiness and registration succeed.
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
		empty := widget.NewLabel("No contacts")
		empty.Importance = widget.LowImportance
		w.contactList.Add(empty)
		w.contactList.Refresh()
		return
	}
	for contactIndex, savedContact := range w.contacts {
		index := contactIndex
		contact := savedContact
		button := newContactHoldButton(savedContact.Name, theme.AccountIcon(), func() {
			w.selectContact(index)
		}, func(position fyne.Position) {
			w.showContactActions(contact, position)
		})
		w.contactList.Add(button)
	}
	w.contactList.Refresh()
}

// refreshComposerState updates the live byte counter and enables Send only
// when a non-empty message fits the LoRa limit. It never warns about length;
// over-limit input simply cannot be sent.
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
	if w.window == nil || w.composer == nil || w.composer.Disabled() {
		return
	}
	w.window.Canvas().Focus(w.composer)
}

// directNotConfiguredText explains the missing peer-node launch setting in
// user terms instead of the internal "direct messenger" wording.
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
	w.status.SetText("")
	w.refreshConversationStick()
	w.focusComposer()
	if w.isMobile {
		w.showMobileChat()
	}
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
	w.showingChat = false
	w.mobileRoot.Objects = []fyne.CanvasObject{w.contactsPane}
	w.mobileRoot.Refresh()
}

func (w *Window) sendCurrent() {
	if w.selected < 0 || w.selected >= len(w.contacts) {
		w.status.SetText("Select a contact before sending.")
		return
	}
	if w.sendInProgress {
		return
	}
	if w.direct == nil {
		w.status.SetText(directNotConfiguredText())
		return
	}
	if w.connectedNodeID == 0 {
		w.status.SetText("Connect to a node before sending.")
		return
	}

	peer := w.contacts[w.selected]
	body := w.composer.Text
	if len([]byte(body)) > history.MaxMessageBytes {
		w.status.SetText(fmt.Sprintf(
			"Your message is %d bytes — the LoRa limit is %d bytes. Shorten it and try again.",
			len([]byte(body)), history.MaxMessageBytes))
		w.refreshComposerState()
		return
	}
	sourceNode := w.connectedNodeID
	w.sendInProgress = true
	w.sendButton.Disable()
	w.composer.Disable()
	w.status.SetText("Encrypting and submitting message...")
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), nodeConnectionTimeout)
		defer cancel()
		message, err := w.direct.Send(ctx, sourceNode, peer, body)
		fyne.Do(func() {
			w.sendInProgress = false
			if w.selected >= 0 && w.selected < len(w.contacts) {
				w.composer.Enable()
			}
			if message.ID != "" || err == nil {
				w.composer.SetText("")
			}
			w.refreshComposerState()
			w.refreshConversationStick()
			if err != nil {
				w.status.SetText("Send failed. " + friendlyNodeError(err))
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
			w.status.SetText("Stored durably on node.")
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
		w.status.SetText("Connecting to node...")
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
			w.status.SetText(directNotConfiguredText())
		}
		return
	}
	if w.connectedNodeID == 0 {
		if manual {
			w.status.SetText("Connect to a node before checking messages.")
		}
		return
	}

	localNode := w.connectedNodeID
	w.syncInProgress = true
	w.checkButton.Disable()
	if manual {
		w.automaticSyncStatus = ""
		w.status.SetText("Checking encrypted messages...")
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
			w.refreshConversation()
			if err != nil {
				// Any sync failure means our session or Wi-Fi AP may have
				// changed (e.g. switched MeshNodes or node rebooted). Reset
				// connectedNodeID so the next retry or Sync now re-runs
				// /v1/status + /v1/register.
				w.markNodeOffline()
				if manual {
					w.status.SetText("Check messages failed. " + friendlyNodeError(err))
					return
				}
				w.automaticSyncRetryAfter = time.Now().Add(automaticSyncFailureBackoff)
				w.automaticSyncStatus = "Automatic sync paused. " + friendlyNodeError(err)
				if !w.nearbyActive {
					w.status.SetText(w.automaticSyncStatus)
				}
				return
			}
			if result.Received > 0 || result.DeliveriesConfirmed > 0 || result.LocatorsLearned > 0 {
				w.refreshContactsFromStore()
			}
			w.automaticSyncRetryAfter = time.Time{}
			if w.automaticSyncStatus != "" && w.status.Text == w.automaticSyncStatus {
				w.status.SetText("")
			}
			w.automaticSyncStatus = ""
			if manual || syncResultHasActivity(result) {
				w.status.SetText(formatSyncResult(result))
			} else if result.LocatorsLearned > 0 && strings.Contains(w.status.Text, "Finding contact's node") {
				w.status.SetText("Contact's node found. Ready to send.")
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

// refreshConversationMode rebuilds the message list. Unless sticking to the
// bottom was requested (opening a conversation, or just sending), the current
// scroll position is preserved so background sync never yanks the view while
// the user is reading older messages.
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
	if w.selected < 0 || w.selected >= len(w.contacts) {
		w.conversation.Refresh()
		return
	}
	messages, err := w.service.Messages(w.contacts[w.selected].Card.UserHash)
	if err != nil {
		w.status.SetText(err.Error())
		return
	}
	minWidth := float32(messageBubbleMinimumWidth)
	if w.isMobile {
		minWidth = mobileMessageBubbleMinimumWidth
	}
	currentDay := ""
	for _, message := range messages {
		day := message.CreatedAt.Local().Format("2006-01-02")
		if day != currentDay {
			currentDay = day
			dayLabel := widget.NewLabelWithStyle(
				message.CreatedAt.Local().Format("Mon Jan 2, 2006"),
				fyne.TextAlignCenter, fyne.TextStyle{Bold: true})
			dayLabel.Importance = widget.LowImportance
			w.conversation.Add(dayLabel)
		}
		w.conversation.Add(messageBubbleWithMinWidth(message, minWidth))
	}
	w.conversation.Refresh()
	if w.conversationView == nil {
		return
	}
	if stickToBottom || wasNearBottom {
		w.conversationView.ScrollToBottom()
	} else {
		w.conversationView.ScrollToOffset(previousOffset)
	}
}

func messageBubble(message history.Message) fyne.CanvasObject {
	return messageBubbleWithMinWidth(message, messageBubbleMinimumWidth)
}

func messageBubbleWithMinWidth(message history.Message, minWidth float32) fyne.CanvasObject {
	body := widget.NewLabel(message.Body)
	body.Wrapping = fyne.TextWrapWord
	state := widget.NewLabel(formatMessageMeta(message))

	backgroundColor := theme.Color(theme.ColorNameButton)
	strokeColor := theme.Color(theme.ColorNameSeparator)
	if message.Direction == history.DirectionOutgoing {
		backgroundColor = theme.Color(theme.ColorNameSelection)
		strokeColor = backgroundColor
	}
	background := canvas.NewRectangle(backgroundColor)
	background.CornerRadius = 18
	background.StrokeColor = strokeColor
	background.StrokeWidth = 1
	background.SetMinSize(fyne.NewSize(minWidth, 0))
	bubble := container.NewStack(
		background,
		container.NewPadded(container.NewVBox(body, state)),
	)
	if message.Direction == history.DirectionOutgoing {
		return container.NewHBox(layout.NewSpacer(), bubble)
	}
	return container.NewHBox(bubble, layout.NewSpacer())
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
	qrImage.FillMode = canvas.ImageFillContain
	qrImage.SetMinSize(fyne.NewSize(250, 250))
	caption := widget.NewLabel(fmt.Sprintf("Scan to add me · ID %x", userHash[:4]))
	caption.Importance = widget.LowImportance
	content := container.NewVBox(qrImage, caption)
	qrDialog := dialog.NewCustomConfirm(
		"My Contact QR",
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
	qrDialog.Resize(fyne.NewSize(320, 350))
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
		w.status.SetText("Contact QR saved.")
	}, w.window)
	save.SetFileName(fileName)
	save.SetFilter(storage.NewExtensionFileFilter([]string{".png"}))
	save.Show()
}

func (w *Window) showError(err error) {
	w.status.SetText(err.Error())
	dialog.ShowError(err, w.window)
}
