package gui

import (
	"fmt"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"github.com/Hemantabhusal/mesh_code/client/internal/chat"
)

// contactHoldButton is a normal contact button that also reports long-press
// (and, on desktop, right-click) gestures so per-contact actions can be hung
// off the username itself instead of extra buttons.
type contactHoldButton struct {
	*widget.Button
	onLongPress func(fyne.Position)
}

func newContactHoldButton(
	label string,
	icon fyne.Resource,
	onTap func(),
	onLongPress func(fyne.Position),
) *contactHoldButton {
	button := widget.NewButtonWithIcon(label, icon, onTap)
	button.Alignment = widget.ButtonAlignLeading
	return &contactHoldButton{Button: button, onLongPress: onLongPress}
}

// TappedSecondary is Fyne's long-tap/right-click gesture: holding the
// username on touch screens (or right-clicking on desktop) opens actions.
func (b *contactHoldButton) TappedSecondary(event *fyne.PointEvent) {
	if b.onLongPress != nil {
		b.onLongPress(event.AbsolutePosition)
	}
}

var _ fyne.SecondaryTappable = (*contactHoldButton)(nil)

// showContactActions opens the hold menu for one conversation row.
func (w *Window) showContactActions(contact chat.Contact, position fyne.Position) {
	menu := fyne.NewMenu(
		"",
		fyne.NewMenuItem("Delete messages", func() { w.confirmDeleteMessages(contact) }),
		fyne.NewMenuItem("Delete user", func() { w.confirmDeleteUser(contact) }),
	)
	popup := widget.NewPopUpMenu(menu, w.window.Canvas())
	popup.ShowAtPosition(position)
}

func (w *Window) confirmDeleteMessages(contact chat.Contact) {
	dialog.NewConfirm(
		"Delete messages",
		fmt.Sprintf(
			"Delete all messages with %s stored on this device?\n\nThis removes both the messages you sent and the ones you received, here only. It cannot delete copies on the other person's device or packets still held by a node.",
			contact.Name,
		),
		func(confirmed bool) {
			if !confirmed {
				return
			}
			removed, err := w.service.DeleteMessages(contact.Card.UserHash)
			if err != nil {
				w.showError(err)
				return
			}
			w.status.SetText(fmt.Sprintf("Deleted %d messages with %s from this device.", removed, contact.Name))
			if w.selected >= 0 && w.selected < len(w.contacts) &&
				w.contacts[w.selected].Card.UserHash == contact.Card.UserHash {
				w.refreshConversation()
			}
		},
		w.window,
	).Show()
}

func (w *Window) confirmDeleteUser(contact chat.Contact) {
	dialog.NewConfirm(
		"Delete user",
		fmt.Sprintf(
			"Delete %s from this device?\n\nThis removes the contact and every local message with them. It does not delete their account or profile on their own device. You can add them again later with Nearby or QR.",
			contact.Name,
		),
		func(confirmed bool) {
			if !confirmed {
				return
			}
			if err := w.service.DeleteContact(contact.Card.UserHash); err != nil {
				w.showError(err)
				return
			}
			contacts, err := w.service.Contacts()
			if err != nil {
				w.showError(err)
				return
			}
			wasSelected := w.selected >= 0 && w.selected < len(w.contacts) &&
				w.contacts[w.selected].Card.UserHash == contact.Card.UserHash
			w.contacts = contacts
			if wasSelected {
				w.selected = -1
				w.conversationName.SetText("No conversation selected")
				w.composer.Disable()
				w.sendButton.Disable()
			}
			w.refreshContactList()
			if wasSelected {
				w.refreshConversation()
			}
			w.status.SetText(fmt.Sprintf("%s was deleted from this device.", contact.Name))
		},
		w.window,
	).Show()
}
