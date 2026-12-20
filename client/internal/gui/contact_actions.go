package gui

import (
	"fmt"
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"github.com/Hemantabhusal/mesh_code/client/internal/chat"
	"github.com/Hemantabhusal/mesh_code/client/internal/history"
)

// contactHoldButton is kept for legacy tests that exercise long-press gestures
// directly on a button widget.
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

func (b *contactHoldButton) TappedSecondary(event *fyne.PointEvent) {
	if b.onLongPress != nil {
		b.onLongPress(event.AbsolutePosition)
	}
}

var _ fyne.SecondaryTappable = (*contactHoldButton)(nil)

type menuOption struct {
	label  string
	icon   fyne.Resource
	danger bool
	onTap  func()
}

// showContactActions opens a compact rounded floating menu anchored directly
// to the held conversation row (horizontally centered, consistent anywhere you
// touch that row).
func (w *Window) showContactActions(contact chat.Contact, anchorTop, anchorBottom float32) {
	w.showCompactMenu(anchorTop, anchorBottom, []menuOption{
		{
			label: "Delete messages",
			icon:  svgTrash,
			onTap: func() { w.confirmDeleteMessages(contact, anchorTop, anchorBottom) },
		},
		{
			label:  "Delete user",
			icon:   svgUserDelRed,
			danger: true,
			onTap:  func() { w.confirmDeleteUser(contact, anchorTop, anchorBottom) },
		},
	})
}

// showMessageActions opens a single compact floating "Delete for me" pill
// anchored directly to the held message bubble.
func (w *Window) showMessageActions(msg history.Message, anchorTop, anchorBottom float32) {
	if w.window != nil && w.window.Canvas() != nil {
		w.window.Canvas().Unfocus()
	}
	w.showCompactMenu(anchorTop, anchorBottom, []menuOption{
		{
			label:  "Delete for me",
			icon:   svgTrashRed,
			danger: true,
			onTap:  func() { w.deleteSingleMessage(msg) },
		},
	})
}

func (w *Window) deleteSingleMessage(msg history.Message) {
	if w.service == nil {
		return
	}
	if _, err := w.service.DeleteMessage(msg.ID); err != nil {
		w.setStatus(friendlyNodeError(err), true)
		return
	}
	w.refreshConversation()
	w.refreshContactList()
}

func (w *Window) confirmDeleteMessages(contact chat.Contact, anchorTop, anchorBottom float32) {
	w.showCompactMenu(anchorTop, anchorBottom, []menuOption{
		{
			label:  fmt.Sprintf("Clear %s's chat", contact.Name),
			icon:   svgTrashRed,
			danger: true,
			onTap: func() {
				removed, err := w.service.DeleteMessages(contact.Card.UserHash)
				if err != nil {
					w.setStatus(friendlyNodeError(err), true)
					return
				}
				w.setStatus(fmt.Sprintf("Deleted %d messages with %s from this device.", removed, contact.Name), false)
				if w.selected >= 0 && w.selected < len(w.contacts) &&
					w.contacts[w.selected].Card.UserHash == contact.Card.UserHash {
					w.refreshConversation()
				}
				w.refreshContactList()
			},
		},
	})
}

func (w *Window) confirmDeleteUser(contact chat.Contact, anchorTop, anchorBottom float32) {
	w.showCompactMenu(anchorTop, anchorBottom, []menuOption{
		{
			label:  fmt.Sprintf("Remove %s", contact.Name),
			icon:   svgUserDelRed,
			danger: true,
			onTap: func() {
				if err := w.service.DeleteContact(contact.Card.UserHash); err != nil {
					w.setStatus(friendlyNodeError(err), true)
					return
				}
				contacts, err := w.service.Contacts()
				if err != nil {
					w.setStatus(friendlyNodeError(err), true)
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
					if w.isMobile && w.showingChat {
						w.showMobileContacts()
					}
				}
				w.refreshContactList()
				if wasSelected {
					w.refreshConversation()
				}
				w.setStatus(fmt.Sprintf("%s was deleted from this device.", contact.Name), false)
			},
		},
	})
}

// showCompactMenu displays a tight, minimal rounded floating pill menu anchored
// cleanly to the held row/bubble's vertical bounds (horizontally centered).
func (w *Window) showCompactMenu(anchorTop, anchorBottom float32, options []menuOption) {
	if w.window == nil || w.window.Canvas() == nil || len(options) == 0 {
		return
	}
	c := w.window.Canvas()
	dark := w.isDark()

	var overlay *compactMenuOverlay
	dismiss := func() {
		if overlay != nil {
			c.Overlays().Remove(overlay)
		}
	}

	items := make([]fyne.CanvasObject, 0, len(options)*2)
	p := paletteFor(dark)
	for i, opt := range options {
		o := opt
		if i > 0 {
			sep := canvas.NewRectangle(p.border)
			sep.SetMinSize(fyne.NewSize(1, 1))
			items = append(items, sep)
		}
		items = append(items, newCompactMenuItem(o.label, o.icon, o.danger, dark, func() {
			dismiss()
			if o.onTap != nil {
				o.onTap()
			}
		}))
	}

	areaPos, _ := c.InteractiveArea()
	overlay = newCompactMenuOverlay(anchorTop-areaPos.Y, anchorBottom-areaPos.Y, items, dark, dismiss)
	c.Overlays().Add(overlay)
}

type compactMenuOverlay struct {
	widget.BaseWidget
	scrim        *menuTapLayer
	cardBg       *canvas.Rectangle
	cardTap      *menuTapLayer
	list         *fyne.Container
	anchorTop    float32
	anchorBottom float32
}

func newCompactMenuOverlay(
	anchorTop, anchorBottom float32,
	items []fyne.CanvasObject,
	dark bool,
	onDismiss func(),
) *compactMenuOverlay {
	s := currentUIScale()
	p := paletteFor(dark)

	scrimColor := color.NRGBA{R: 15, G: 23, B: 42, A: 45}
	if dark {
		scrimColor = color.NRGBA{R: 0, G: 0, B: 0, A: 85}
	}
	cardBg := canvas.NewRectangle(p.surfaceElevated)
	cardBg.CornerRadius = 14 * s
	cardBg.StrokeColor = p.border
	cardBg.StrokeWidth = 1

	o := &compactMenuOverlay{
		scrim:        newMenuTapLayer(scrimColor, onDismiss),
		cardBg:       cardBg,
		cardTap:      newMenuTapLayer(color.Transparent, nil),
		list:         container.New(&tightVBoxLayout{}, items...),
		anchorTop:    anchorTop,
		anchorBottom: anchorBottom,
	}
	o.ExtendBaseWidget(o)
	return o
}

func (o *compactMenuOverlay) CreateRenderer() fyne.WidgetRenderer {
	return &compactMenuRenderer{overlay: o}
}

type compactMenuRenderer struct {
	overlay *compactMenuOverlay
}

func (r *compactMenuRenderer) MinSize() fyne.Size {
	return fyne.NewSize(160, 44)
}

func (r *compactMenuRenderer) Layout(size fyne.Size) {
	s := currentUIScale()
	r.overlay.scrim.Move(fyne.NewPos(0, 0))
	r.overlay.scrim.Resize(size)

	pad := 4 * s
	listMin := r.overlay.list.MinSize()
	cardW := listMin.Width + pad*2
	minW := 168 * s
	maxW := size.Width - 28*s
	if cardW < minW {
		cardW = minW
	}
	if cardW > maxW && maxW > 120 {
		cardW = maxW
	}
	cardH := listMin.Height + pad*2

	// Always horizontally centered (consistent regardless of where across the
	// row/bubble the user touched) and vertically anchored right next to that
	// specific item (below it by default, or right above it if near the bottom).
	margin := 14 * s
	x := (size.Width - cardW) / 2
	if x < margin {
		x = margin
	}

	gap := 6 * s
	bottomLimit := size.Height - 108*s
	if bottomLimit < size.Height/2 {
		bottomLimit = size.Height - margin
	}
	var y float32
	if r.overlay.anchorTop == 0 && r.overlay.anchorBottom == 0 {
		y = (size.Height - cardH) / 2
	} else if r.overlay.anchorBottom+gap+cardH <= bottomLimit {
		y = r.overlay.anchorBottom + gap
	} else if r.overlay.anchorTop-gap-cardH >= margin {
		y = r.overlay.anchorTop - gap - cardH
	} else {
		y = (size.Height - cardH) / 2
	}
	if y < margin {
		y = margin
	}
	if y+cardH > size.Height-margin {
		y = size.Height - margin - cardH
	}

	r.overlay.cardBg.Move(fyne.NewPos(x, y))
	r.overlay.cardBg.Resize(fyne.NewSize(cardW, cardH))
	r.overlay.cardTap.Move(fyne.NewPos(x, y))
	r.overlay.cardTap.Resize(fyne.NewSize(cardW, cardH))
	r.overlay.list.Move(fyne.NewPos(x+pad, y+pad))
	r.overlay.list.Resize(fyne.NewSize(cardW-pad*2, listMin.Height))
}

func (r *compactMenuRenderer) Refresh() {
	r.overlay.cardBg.Refresh()
	r.overlay.list.Refresh()
}

func (r *compactMenuRenderer) Objects() []fyne.CanvasObject {
	return []fyne.CanvasObject{
		r.overlay.scrim,
		r.overlay.cardBg,
		r.overlay.cardTap,
		r.overlay.list,
	}
}

func (r *compactMenuRenderer) Destroy() {}

type tightVBoxLayout struct{}

func (l *tightVBoxLayout) MinSize(objects []fyne.CanvasObject) fyne.Size {
	var w, h float32
	for _, o := range objects {
		ms := o.MinSize()
		if ms.Width > w {
			w = ms.Width
		}
		h += ms.Height
	}
	return fyne.NewSize(w, h)
}

func (l *tightVBoxLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	y := float32(0)
	for _, o := range objects {
		h := o.MinSize().Height
		o.Move(fyne.NewPos(0, y))
		o.Resize(fyne.NewSize(size.Width, h))
		y += h
	}
}

type menuTapLayer struct {
	widget.BaseWidget
	bg    *canvas.Rectangle
	onTap func()
}

func newMenuTapLayer(fill color.Color, onTap func()) *menuTapLayer {
	l := &menuTapLayer{bg: canvas.NewRectangle(fill), onTap: onTap}
	l.ExtendBaseWidget(l)
	return l
}

func (l *menuTapLayer) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(l.bg)
}

func (l *menuTapLayer) Tapped(*fyne.PointEvent) {
	if l.onTap != nil {
		l.onTap()
	}
}

var _ fyne.Tappable = (*menuTapLayer)(nil)

type compactMenuItem struct {
	widget.BaseWidget
	label  string
	icon   fyne.Resource
	danger bool
	dark   bool
	onTap  func()
}

func newCompactMenuItem(label string, icon fyne.Resource, danger, dark bool, onTap func()) *compactMenuItem {
	item := &compactMenuItem{
		label:  label,
		icon:   icon,
		danger: danger,
		dark:   dark,
		onTap:  onTap,
	}
	item.ExtendBaseWidget(item)
	return item
}

func (i *compactMenuItem) Tapped(*fyne.PointEvent) {
	if i.onTap != nil {
		i.onTap()
	}
}

var _ fyne.Tappable = (*compactMenuItem)(nil)

func (i *compactMenuItem) CreateRenderer() fyne.WidgetRenderer {
	s := currentUIScale()
	p := paletteFor(i.dark)

	txtColor := p.textPrimary
	if i.danger {
		if i.dark {
			txtColor = color.NRGBA{R: 248, G: 113, B: 113, A: 255}
		} else {
			txtColor = color.NRGBA{R: 220, G: 38, B: 38, A: 255}
		}
	}

	var iconImg *canvas.Image
	if i.icon != nil {
		iconImg = canvas.NewImageFromResource(i.icon)
		iconImg.FillMode = canvas.ImageFillContain
	}

	txt := canvas.NewText(i.label, txtColor)
	txt.TextSize = 13.5 * s
	txt.TextStyle = fyne.TextStyle{Bold: true}

	return &compactMenuItemRenderer{item: i, icon: iconImg, txt: txt}
}

type compactMenuItemRenderer struct {
	item *compactMenuItem
	icon *canvas.Image
	txt  *canvas.Text
}

func (r *compactMenuItemRenderer) MinSize() fyne.Size {
	s := currentUIScale()
	iconW := float32(0)
	if r.icon != nil {
		iconW = 18*s + 10*s
	}
	tw := r.txt.MinSize().Width
	return fyne.NewSize(14*s+iconW+tw+14*s, 42*s)
}

func (r *compactMenuItemRenderer) Layout(size fyne.Size) {
	s := currentUIScale()
	x := 12 * s
	if r.icon != nil {
		isz := 18 * s
		r.icon.Move(fyne.NewPos(x, (size.Height-isz)/2))
		r.icon.Resize(fyne.NewSize(isz, isz))
		x += isz + 10*s
	}
	th := r.txt.MinSize().Height
	r.txt.Move(fyne.NewPos(x, (size.Height-th)/2))
	r.txt.Resize(fyne.NewSize(size.Width-x-10*s, th))
}

func (r *compactMenuItemRenderer) Refresh() {
	if r.icon != nil {
		r.icon.Refresh()
	}
	r.txt.Refresh()
}

func (r *compactMenuItemRenderer) Objects() []fyne.CanvasObject {
	if r.icon != nil {
		return []fyne.CanvasObject{r.icon, r.txt}
	}
	return []fyne.CanvasObject{r.txt}
}

func (r *compactMenuItemRenderer) Destroy() {}
