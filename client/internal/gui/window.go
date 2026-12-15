package gui

import (
	"bytes"
	"context"
	"fmt"
	"image/color"
	"io"
	"os"
	"path/filepath"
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
	sendButton               *widget.Button
	status                   *widget.Label
	connectionDot            *canvas.Circle
	connectionStatus         *widget.Label
	checkButton              *widget.Button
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
	contacts, err := service.Contacts()
	if err != nil {
		return nil, err
	}
	userHash := identity.UserHash()
	profileName := filepath.Base(filepath.Clean(profileDirectory))
	identityStatus := widget.NewLabel(fmt.Sprintf(
		"%s\nID %x",
		profileName,
		userHash[:4],
	))
	window.SetTitle(fmt.Sprintf("Mesh — %s — %x", profileName, userHash))

	view := &Window{
		window:           window,
		application:      application,
		isMobile:         isMobile,
		appearance:       appearance,
		nodeURL:          DefaultNodeURL,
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
	view.conversationView = container.NewVScroll(view.conversation)
	view.composer.SetPlaceHolder("Message")
	view.composer.Disable()
	view.composer.OnSubmitted = func(string) { view.sendCurrent() }
	view.sendButton = widget.NewButtonWithIcon("Send", theme.MailSendIcon(), view.sendCurrent)
	view.sendButton.Disable()
	view.checkButton = widget.NewButtonWithIcon("Sync now", theme.ViewRefreshIcon(), view.checkMessages)
	view.checkButton.Disable()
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
	addContact := widget.NewButtonWithIcon("Add Contact", theme.ContentAddIcon(), w.openContactImage)
	showQR := widget.NewButtonWithIcon("My QR", theme.AccountIcon(), w.showOwnQR)
	tools := container.NewGridWithColumns(2, addContact, showQR)

	brand := widget.NewLabelWithStyle("Mesh", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	tagline := widget.NewLabel("Offline LoRa messenger")
	tagline.Importance = widget.LowImportance
	contactsTitle := widget.NewLabelWithStyle("Conversations", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	topControls := container.NewHBox(w.settingsButton, w.appearanceButton)
	identityRow := container.NewBorder(nil, nil, nil, topControls, w.identityStatus)
	leftHeader := container.NewVBox(
		brand,
		tagline,
		identityRow,
		tools,
		widget.NewSeparator(),
		contactsTitle,
	)
	leftScroll := container.NewVScroll(w.contactList)
	leftPanel := container.NewBorder(leftHeader, nil, nil, nil, leftScroll)

	w.connectionDot.Resize(fyne.NewSize(10, 10))
	w.status.Wrapping = fyne.TextWrapWord
	composerRow := container.NewBorder(nil, nil, nil, w.sendButton, w.composer)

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
		chatBottom := container.NewVBox(widget.NewSeparator(), composerRow)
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
	bottom := container.NewVBox(widget.NewSeparator(), w.status, composerRow)
	right := container.NewBorder(container.NewPadded(header), container.NewPadded(bottom), nil, nil, w.conversationView)

	split := container.NewHSplit(left, right)
	split.Offset = 0.29
	return split
}

func (w *Window) startNodeConnection(syncAfterConnect bool) {
	if w.node == nil || w.nodeConnectionInProgress {
		return
	}
	w.nodeConnectionInProgress = true
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), nodeConnectionTimeout)
		defer cancel()
		status, err := connectNode(ctx, w.node, w.identity, w.nodeSessionID)
		fyne.Do(func() {
			w.nodeConnectionInProgress = false
			if err != nil {
				w.connectedNodeID = 0
				w.automaticSyncRetryAfter = time.Now().Add(automaticSyncFailureBackoff)
				w.automaticSyncStatus = "Node connection: " + err.Error()
				w.checkButton.Disable()
				w.connectionDot.FillColor = color.NRGBA{R: 170, G: 74, B: 74, A: 255}
				w.connectionDot.Refresh()
				w.connectionStatus.SetText("Node offline")
				w.status.SetText(w.automaticSyncStatus)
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
			if w.direct != nil && !w.syncInProgress {
				w.checkButton.Enable()
			}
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
		button := widget.NewButtonWithIcon(savedContact.Name, theme.AccountIcon(), func() {
			w.selectContact(index)
		})
		button.Alignment = widget.ButtonAlignLeading
		w.contactList.Add(button)
	}
	w.contactList.Refresh()
}

func (w *Window) selectContact(index int) {
	if index < 0 || index >= len(w.contacts) {
		return
	}
	w.selected = index
	w.conversationName.SetText(w.contacts[index].Name)
	if !w.sendInProgress {
		w.composer.Enable()
		w.sendButton.Enable()
	}
	w.status.SetText("")
	w.refreshConversation()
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
		w.status.SetText("Direct peer node is not configured.")
		return
	}
	if w.connectedNodeID == 0 {
		w.status.SetText("Connect to a node before sending.")
		return
	}

	peer := w.contacts[w.selected]
	body := w.composer.Text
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
				w.sendButton.Enable()
				w.composer.Enable()
			}
			if message.ID != "" || err == nil {
				w.composer.SetText("")
			}
			w.refreshConversation()
			if err != nil {
				w.status.SetText("Send failed: " + err.Error())
				return
			}
			w.status.SetText("Stored durably on node.")
		})
	}()
}

func (w *Window) checkMessages() {
	w.startMessageSync(true)
}

func (w *Window) startMessageSync(manual bool) {
	if w.syncInProgress {
		return
	}
	if w.direct == nil {
		if manual {
			w.status.SetText("Direct peer node is not configured.")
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
				if manual {
					w.status.SetText("Check messages failed: " + err.Error())
					return
				}
				w.automaticSyncRetryAfter = time.Now().Add(automaticSyncFailureBackoff)
				w.automaticSyncStatus = "Automatic sync paused: " + err.Error()
				w.status.SetText(w.automaticSyncStatus)
				return
			}
			w.automaticSyncRetryAfter = time.Time{}
			if w.automaticSyncStatus != "" && w.status.Text == w.automaticSyncStatus {
				w.status.SetText("")
			}
			w.automaticSyncStatus = ""
			if manual || syncResultHasActivity(result) {
				w.status.SetText(formatSyncResult(result))
			}
		})
	}()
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

func (w *Window) refreshConversation() {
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
	for _, message := range messages {
		w.conversation.Add(messageBubbleWithMinWidth(message, minWidth))
	}
	w.conversation.Refresh()
	w.conversationView.ScrollToBottom()
}

func messageBubble(message history.Message) fyne.CanvasObject {
	return messageBubbleWithMinWidth(message, messageBubbleMinimumWidth)
}

func messageBubbleWithMinWidth(message history.Message, minWidth float32) fyne.CanvasObject {
	body := widget.NewLabel(message.Body)
	body.Wrapping = fyne.TextWrapWord
	state := widget.NewLabel(formatMessageMeta(message))

	backgroundColor := theme.Color(theme.ColorNameInputBackground)
	if message.Direction == history.DirectionOutgoing {
		backgroundColor = theme.Color(theme.ColorNameSelection)
	}
	background := canvas.NewRectangle(backgroundColor)
	background.CornerRadius = 12
	background.StrokeColor = theme.Color(theme.ColorNameSeparator)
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

func (w *Window) openContactImage() {
	picker := dialog.NewFileOpen(func(reader fyne.URIReadCloser, err error) {
		if err != nil {
			w.showError(err)
			return
		}
		if reader == nil {
			return
		}
		imageData, readErr := io.ReadAll(io.LimitReader(reader, maxQRImageBytes+1))
		closeErr := reader.Close()
		if readErr != nil {
			w.showError(fmt.Errorf("read QR image: %w", readErr))
			return
		}
		if closeErr != nil {
			w.showError(closeErr)
			return
		}
		if len(imageData) == 0 {
			w.showError(fmt.Errorf("selected QR image is empty"))
			return
		}
		if len(imageData) > maxQRImageBytes {
			w.showError(fmt.Errorf("selected QR image exceeds %d MB", maxQRImageBytes/(1<<20)))
			return
		}
		w.requestContactName(imageData)
	}, w.window)
	picker.SetFilter(storage.NewExtensionFileFilter([]string{".png", ".jpg", ".jpeg"}))
	picker.Show()
}

func (w *Window) requestContactName(imageData []byte) {
	name := widget.NewEntry()
	name.SetPlaceHolder("Contact name")
	form := dialog.NewForm(
		"Add Contact",
		"Import",
		"Cancel",
		[]*widget.FormItem{widget.NewFormItem("Name", name)},
		func(confirmed bool) {
			if !confirmed {
				return
			}
			imported, err := w.service.ImportContactFromReader(bytes.NewReader(imageData), name.Text)
			if err != nil {
				w.showError(err)
				return
			}
			if err := w.reloadContacts(imported.Card.UserHash); err != nil {
				w.showError(err)
				return
			}
			w.status.SetText(fmt.Sprintf("%s was added.", imported.Name))
		},
		w.window,
	)
	if !w.isMobile {
		form.Resize(fyne.NewSize(420, 180))
	}
	form.Show()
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
	qrSize := float32(340)
	if w.isMobile {
		qrSize = 260
	}
	qrImage.SetMinSize(fyne.NewSize(qrSize, qrSize))
	dialog.NewCustomConfirm(
		"My Contact QR",
		"Save PNG",
		"Close",
		qrImage,
		func(save bool) {
			if save {
				w.saveQR(path, fileName)
			}
		},
		w.window,
	).Show()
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
