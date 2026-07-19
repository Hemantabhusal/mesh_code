package gui

import (
	"fmt"
	"image/color"
	"os"
	"path/filepath"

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
	"github.com/Hemantabhusal/mesh_code/client/internal/security"
)

type Window struct {
	window           fyne.Window
	identity         *security.Identity
	service          *chat.Service
	profileDirectory string
	contacts         []chat.Contact
	selected         int
	contactList      *fyne.Container
	conversation     *fyne.Container
	conversationView *container.Scroll
	conversationName *widget.Label
	composer         *widget.Entry
	sendButton       *widget.Button
	status           *widget.Label
}

func NewWindow(
	window fyne.Window,
	identity *security.Identity,
	service *chat.Service,
	profileDirectory string,
) (*Window, error) {
	contacts, err := service.Contacts()
	if err != nil {
		return nil, err
	}

	view := &Window{
		window:           window,
		identity:         identity,
		service:          service,
		profileDirectory: profileDirectory,
		contacts:         contacts,
		selected:         -1,
		contactList:      container.NewVBox(),
		conversation:     container.NewVBox(),
		conversationName: widget.NewLabelWithStyle("No conversation selected", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		composer:         widget.NewEntry(),
		status:           widget.NewLabel(""),
	}
	view.conversationView = container.NewVScroll(view.conversation)
	view.composer.SetPlaceHolder("Message")
	view.composer.Disable()
	view.composer.OnSubmitted = func(string) { view.sendCurrent() }
	view.sendButton = widget.NewButtonWithIcon("Send", theme.MailSendIcon(), view.sendCurrent)
	view.sendButton.Disable()

	window.SetContent(view.content())
	window.Resize(fyne.NewSize(1040, 700))
	view.refreshContactList()
	if len(view.contacts) > 0 {
		view.selectContact(0)
	}
	return view, nil
}

func (w *Window) content() fyne.CanvasObject {
	addContact := widget.NewButtonWithIcon("Add Contact", theme.ContentAddIcon(), w.openContactImage)
	showQR := widget.NewButtonWithIcon("My QR", theme.AccountIcon(), w.showOwnQR)
	tools := container.NewGridWithColumns(2, addContact, showQR)

	brand := widget.NewLabelWithStyle("MESH", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	contactsTitle := widget.NewLabelWithStyle("Conversations", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	leftHeader := container.NewVBox(brand, tools, widget.NewSeparator(), contactsTitle)
	leftScroll := container.NewVScroll(w.contactList)
	leftPanel := container.NewBorder(leftHeader, nil, nil, nil, leftScroll)
	leftSize := canvas.NewRectangle(color.Transparent)
	leftSize.SetMinSize(fyne.NewSize(280, 0))
	left := container.NewStack(leftSize, container.NewPadded(leftPanel))

	connectionDot := canvas.NewCircle(color.NRGBA{R: 170, G: 74, B: 74, A: 255})
	connectionDot.Resize(fyne.NewSize(10, 10))
	connectionStatus := container.NewHBox(connectionDot, widget.NewLabel("Node offline"))
	header := container.NewBorder(nil, nil, nil, connectionStatus, w.conversationName)

	w.status.Wrapping = fyne.TextWrapWord
	composerRow := container.NewBorder(nil, nil, nil, w.sendButton, w.composer)
	bottom := container.NewVBox(widget.NewSeparator(), w.status, composerRow)
	right := container.NewBorder(container.NewPadded(header), container.NewPadded(bottom), nil, nil, w.conversationView)

	split := container.NewHSplit(left, right)
	split.Offset = 0.29
	return split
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
	w.composer.Enable()
	w.sendButton.Enable()
	w.status.SetText("")
	w.refreshConversation()
}

func (w *Window) sendCurrent() {
	if w.selected < 0 || w.selected >= len(w.contacts) {
		w.status.SetText("Select a contact before sending.")
		return
	}
	peerHash := w.contacts[w.selected].Card.UserHash
	if _, err := w.service.Send(peerHash, w.composer.Text); err != nil {
		w.status.SetText(err.Error())
		return
	}
	w.composer.SetText("")
	w.status.SetText("Saved locally. Waiting for node.")
	w.refreshConversation()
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
	for _, message := range messages {
		w.conversation.Add(messageBubble(message))
	}
	w.conversation.Refresh()
	w.conversationView.ScrollToBottom()
}

func messageBubble(message history.Message) fyne.CanvasObject {
	body := widget.NewLabel(message.Body)
	body.Wrapping = fyne.TextWrapWord
	state := widget.NewLabel(formatState(message.State))
	state.Importance = widget.LowImportance

	backgroundColor := color.NRGBA{R: 237, G: 240, B: 242, A: 255}
	if message.Direction == history.DirectionOutgoing {
		backgroundColor = color.NRGBA{R: 220, G: 239, B: 229, A: 255}
	}
	background := canvas.NewRectangle(backgroundColor)
	background.CornerRadius = 6
	bubble := container.NewStack(background, container.NewPadded(container.NewVBox(body, state)))
	if message.Direction == history.DirectionOutgoing {
		return container.NewHBox(layout.NewSpacer(), bubble)
	}
	return container.NewHBox(bubble, layout.NewSpacer())
}

func formatState(state history.State) string {
	switch state {
	case history.StateWaitingForNode:
		return "Waiting for node"
	case history.StateQueuedOnNode:
		return "Queued on node"
	case history.StateSent:
		return "Sent"
	case history.StateDelivered:
		return "Delivered"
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
		path := reader.URI().Path()
		if err := reader.Close(); err != nil {
			w.showError(err)
			return
		}
		w.requestContactName(path)
	}, w.window)
	picker.SetFilter(storage.NewExtensionFileFilter([]string{".png", ".jpg", ".jpeg"}))
	picker.Show()
}

func (w *Window) requestContactName(imagePath string) {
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
			imported, err := w.service.ImportContact(imagePath, name.Text)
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
	form.Resize(fyne.NewSize(420, 180))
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
	qrImage.SetMinSize(fyne.NewSize(340, 340))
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
