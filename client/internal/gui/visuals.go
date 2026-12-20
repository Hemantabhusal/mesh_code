package gui

import (
	"fmt"
	"image"
	"image/color"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/mobile"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/Hemantabhusal/mesh_code/client/internal/chat"
	"github.com/Hemantabhusal/mesh_code/client/internal/history"
)

// Pure filled-geometry SVGs (no stroke attributes) so Fyne's oksvg renderer
// and theme.NewThemedResource colorize every icon crisply at all DPIs.
var (
	svgSun        = theme.NewThemedResource(fyne.NewStaticResource("sun.svg", []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><circle cx="12" cy="12" r="4.5" fill="#000000"/><rect x="11" y="1.5" width="2" height="3.2" rx="1" fill="#000000"/><rect x="11" y="19.3" width="2" height="3.2" rx="1" fill="#000000"/><rect x="1.5" y="11" width="3.2" height="2" rx="1" fill="#000000"/><rect x="19.3" y="11" width="3.2" height="2" rx="1" fill="#000000"/><path d="M5.28 3.87l2.26 2.26-1.41 1.41-2.26-2.26 1.41-1.41zm12.59 12.59l2.26 2.26-1.41 1.41-2.26-2.26 1.41-1.41zm2.26-11.18l-2.26 2.26-1.41-1.41 2.26-2.26 1.41 1.41zM7.54 17.87l-2.26 2.26-1.41-1.41 2.26-2.26 1.41 1.41z" fill="#000000"/></svg>`)))
	svgMoon       = theme.NewThemedResource(fyne.NewStaticResource("moon.svg", []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path d="M12 3c-4.97 0-9 4.03-9 9s4.03 9 9 9 9-4.03 9-9c0-.46-.04-.92-.1-1.36-.98 1.37-2.58 2.26-4.4 2.26-2.98 0-5.4-2.42-5.4-5.4 0-1.81.89-3.42 2.26-4.4-.44-.06-.9-.1-1.36-.1z" fill="#000000"/></svg>`)))
	svgRadar      = fyne.NewStaticResource("radar.svg", []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><circle cx="12" cy="12" r="2.2" fill="#ffffff"/><path d="M8.46 8.46a5 5 0 0 0 0 7.08l1.42-1.42a3 3 0 0 1 0-4.24L8.46 8.46zm7.08 0l-1.42 1.42a3 3 0 0 1 0 4.24l1.42 1.42a5 5 0 0 0 0-7.08zM5.64 5.64a9 9 0 0 0 0 12.72l1.41-1.41a7 7 0 0 1 0-9.9L5.64 5.64zm12.72 0l-1.41 1.41a7 7 0 0 1 0 9.9l1.41 1.41a9 9 0 0 0 0-12.72z" fill="#ffffff"/></svg>`))
	svgQR         = theme.NewThemedResource(fyne.NewStaticResource("qr.svg", []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path d="M3 3h7v7H3V3zm2 2v3h3V5H5zm9-2h7v7h-7V3zm2 2v3h3V5h-3zM3 14h7v7H3v-7zm2 2v3h3v-3H5zm9-2h3v3h-3v-3zm5 0h2v5h-2v-5zm-5 5h5v2h-5v-2zm3-2h2v2h-2v-2z" fill="#000000"/></svg>`)))
	svgSendWhite  = fyne.NewStaticResource("send_white.svg", []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path d="M3.4 20.4l17.45-7.48a1 1 0 0 0 0-1.84L3.4 3.6a.993.993 0 0 0-1.39.91L2 9.12c0 .5.37.93.87.99L17 12 2.87 13.88c-.5.07-.87.5-.87 1l.01 4.61c0 .71.73 1.2 1.39.91z" fill="#ffffff"/></svg>`))
	svgSendMuted  = theme.NewThemedResource(fyne.NewStaticResource("send_muted.svg", []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path d="M3.4 20.4l17.45-7.48a1 1 0 0 0 0-1.84L3.4 3.6a.993.993 0 0 0-1.39.91L2 9.12c0 .5.37.93.87.99L17 12 2.87 13.88c-.5.07-.87.5-.87 1l.01 4.61c0 .71.73 1.2 1.39.91z" fill="#000000"/></svg>`)))
	svgRadioEmpty = theme.NewThemedResource(fyne.NewStaticResource("radio_empty.svg", []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><circle cx="12" cy="12" r="2.2" fill="#000000"/><path d="M8.46 8.46a5 5 0 0 0 0 7.08l1.42-1.42a3 3 0 0 1 0-4.24L8.46 8.46zm7.08 0l-1.42 1.42a3 3 0 0 1 0 4.24l1.42 1.42a5 5 0 0 0 0-7.08zM5.64 5.64a9 9 0 0 0 0 12.72l1.41-1.41a7 7 0 0 1 0-9.9L5.64 5.64zm12.72 0l-1.41 1.41a7 7 0 0 1 0 9.9l1.41 1.41a9 9 0 0 0 0-12.72z" fill="#000000"/></svg>`)))
	svgTrash      = theme.NewThemedResource(fyne.NewStaticResource("trash.svg", []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path d="M6 19c0 1.1.9 2 2 2h8c1.1 0 2-.9 2-2V7H6v12zM19 4h-3.5l-1-1h-5l-1 1H5v2h14V4z" fill="#000000"/></svg>`)))
	svgTrashRed   = fyne.NewStaticResource("trash_red.svg", []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path d="M6 19c0 1.1.9 2 2 2h8c1.1 0 2-.9 2-2V7H6v12zM19 4h-3.5l-1-1h-5l-1 1H5v2h14V4z" fill="#EF4444"/></svg>`))
	svgUserDelRed = fyne.NewStaticResource("user_del_red.svg", []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><circle cx="9" cy="8" r="4" fill="#EF4444"/><path d="M9 14c-2.67 0-8 1.34-8 4v2h16v-2c0-2.66-5.33-4-8-4zm6-4v2h8v-2h-8z" fill="#EF4444"/></svg>`))
)

func themeToggleIcon(dark bool) fyne.Resource {
	if dark {
		return svgSun
	}
	return svgMoon
}

// fixedDot is a properly sized circular indicator (canvas.Circle has MinSize
// 1x1 and collapses inside boxes; fixedDot guarantees exact diameter).
type fixedDot struct {
	widget.BaseWidget
	diameter float32
	fill     color.Color
}

func newFixedDot(diameter float32, fill color.Color) *fixedDot {
	d := &fixedDot{diameter: diameter, fill: fill}
	d.ExtendBaseWidget(d)
	return d
}

func (d *fixedDot) SetColor(fill color.Color) {
	d.fill = fill
	d.Refresh()
}

func (d *fixedDot) CreateRenderer() fyne.WidgetRenderer {
	circle := canvas.NewCircle(d.fill)
	return &fixedDotRenderer{dot: d, circle: circle}
}

type fixedDotRenderer struct {
	dot    *fixedDot
	circle *canvas.Circle
}

func (r *fixedDotRenderer) Layout(size fyne.Size) {
	dia := r.dot.diameter * currentUIScale()
	x := (size.Width - dia) / 2
	y := (size.Height - dia) / 2
	r.circle.Move(fyne.NewPos(x, y))
	r.circle.Resize(fyne.NewSize(dia, dia))
}

func (r *fixedDotRenderer) MinSize() fyne.Size {
	dia := r.dot.diameter * currentUIScale()
	return fyne.NewSize(dia, dia)
}

func (r *fixedDotRenderer) Refresh() {
	r.circle.FillColor = r.dot.fill
	r.circle.Refresh()
}

func (r *fixedDotRenderer) Objects() []fyne.CanvasObject {
	return []fyne.CanvasObject{r.circle}
}

func (r *fixedDotRenderer) Destroy() {}

// dotMatrixBackground renders a subtle, razor-sharp studio dot-matrix canvas
// behind the chat thread in both light and dark modes.
type dotMatrixBackground struct {
	widget.BaseWidget
	mu     sync.Mutex
	dark   bool
	cached *image.NRGBA
	cacheW int
	cacheH int
	cacheD bool
}

func newDotMatrixBackground(dark bool) *dotMatrixBackground {
	bg := &dotMatrixBackground{dark: dark}
	bg.ExtendBaseWidget(bg)
	return bg
}

func (b *dotMatrixBackground) SetDark(dark bool) {
	b.mu.Lock()
	b.dark = dark
	b.cached = nil
	b.mu.Unlock()
	b.Refresh()
}

func (b *dotMatrixBackground) renderImage(w, h int) image.Image {
	if w <= 0 || h <= 0 {
		return image.NewNRGBA(image.Rect(0, 0, 1, 1))
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.cached != nil && b.cacheW == w && b.cacheH == h && b.cacheD == b.dark {
		return b.cached
	}
	p := paletteFor(b.dark)
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	bg := p.canvasBg
	dot := blendNRGBA(bg, p.dotColor)

	// Fill background quickly by copying one scanline.
	row := make([]byte, w*4)
	for x := 0; x < w; x++ {
		i := x * 4
		row[i] = bg.R
		row[i+1] = bg.G
		row[i+2] = bg.B
		row[i+3] = bg.A
	}
	for y := 0; y < h; y++ {
		copy(img.Pix[y*img.Stride:y*img.Stride+w*4], row)
	}

	// Draw crisp 2x2 precision dots on a balanced grid scaled gently with pixel size.
	step := 22
	if w > 900 || h > 1600 {
		step = 32
	}
	dotSize := 2
	if step >= 32 {
		dotSize = 3
	}
	for y := step / 2; y < h; y += step {
		for x := step / 2; x < w; x += step {
			for dy := 0; dy < dotSize && y+dy < h; dy++ {
				for dx := 0; dx < dotSize && x+dx < w; dx++ {
					off := (y+dy)*img.Stride + (x+dx)*4
					img.Pix[off] = dot.R
					img.Pix[off+1] = dot.G
					img.Pix[off+2] = dot.B
					img.Pix[off+3] = 255
				}
			}
		}
	}
	b.cached = img
	b.cacheW = w
	b.cacheH = h
	b.cacheD = b.dark
	return img
}

func blendNRGBA(bg, fg color.NRGBA) color.NRGBA {
	a := uint32(fg.A)
	inv := 255 - a
	return color.NRGBA{
		R: uint8((uint32(fg.R)*a + uint32(bg.R)*inv) / 255),
		G: uint8((uint32(fg.G)*a + uint32(bg.G)*inv) / 255),
		B: uint8((uint32(fg.B)*a + uint32(bg.B)*inv) / 255),
		A: 255,
	}
}

func (b *dotMatrixBackground) CreateRenderer() fyne.WidgetRenderer {
	raster := canvas.NewRaster(b.renderImage)
	return &dotMatrixRenderer{raster: raster}
}

type dotMatrixRenderer struct {
	raster *canvas.Raster
}

func (r *dotMatrixRenderer) Layout(size fyne.Size) {
	r.raster.Resize(size)
}

func (r *dotMatrixRenderer) MinSize() fyne.Size {
	return fyne.NewSize(1, 1)
}

func (r *dotMatrixRenderer) Refresh() {
	r.raster.Refresh()
}

func (r *dotMatrixRenderer) Objects() []fyne.CanvasObject {
	return []fyne.CanvasObject{r.raster}
}

func (r *dotMatrixRenderer) Destroy() {}

// signalBadge is a tappable LoRa radio status pill showing a live dot, 4 rising
// signal bars, and concise node state (e.g. "Node 2 · LoRa" or "Offline · Tap").
type signalBadge struct {
	widget.BaseWidget
	dark       bool
	compact    bool
	connected  bool
	connecting bool
	nodeID     uint16
	onTap      func()
}

func newSignalBadge(dark, compact bool, onTap func()) *signalBadge {
	s := &signalBadge{dark: dark, compact: compact, onTap: onTap}
	s.ExtendBaseWidget(s)
	return s
}

func (s *signalBadge) SetDark(dark bool) {
	s.dark = dark
	s.Refresh()
}

func (s *signalBadge) SetState(connected, connecting bool, nodeID uint16) {
	s.connected = connected
	s.connecting = connecting
	s.nodeID = nodeID
	s.Refresh()
}

func (s *signalBadge) Tapped(*fyne.PointEvent) {
	if s.onTap != nil {
		s.onTap()
	}
}

func (s *signalBadge) CreateRenderer() fyne.WidgetRenderer {
	bg := canvas.NewRectangle(color.Transparent)
	bg.CornerRadius = 15
	bg.StrokeWidth = 1
	dot := canvas.NewCircle(color.Transparent)
	bars := [4]*canvas.Rectangle{}
	for i := range bars {
		bar := canvas.NewRectangle(color.Transparent)
		bar.CornerRadius = 1.5
		bars[i] = bar
	}
	label := canvas.NewText("", color.Transparent)
	label.TextSize = 11.5
	label.TextStyle = fyne.TextStyle{Bold: true}
	r := &signalBadgeRenderer{
		badge: s,
		bg:    bg,
		dot:   dot,
		bars:  bars,
		label: label,
	}
	r.syncVisuals()
	return r
}

type signalBadgeRenderer struct {
	badge *signalBadge
	bg    *canvas.Rectangle
	dot   *canvas.Circle
	bars  [4]*canvas.Rectangle
	label *canvas.Text
}

func (r *signalBadgeRenderer) labelText() string {
	switch {
	case r.badge.connecting:
		return "Connecting…"
	case r.badge.connected && r.badge.nodeID > 0:
		if r.badge.compact {
			return fmt.Sprintf("Node %d", r.badge.nodeID)
		}
		return fmt.Sprintf("Node %d · LoRa", r.badge.nodeID)
	default:
		if r.badge.compact {
			return "Offline"
		}
		return "Offline · Tap"
	}
}

func (r *signalBadgeRenderer) syncVisuals() {
	s := currentUIScale()
	p := paletteFor(r.badge.dark)
	r.bg.CornerRadius = 15 * s
	r.label.TextSize = 11.5 * s
	r.label.Text = r.labelText()
	switch {
	case r.badge.connecting:
		r.bg.FillColor = p.surfaceElevated
		r.bg.StrokeColor = p.border
		r.dot.FillColor = p.warning
		r.label.Color = p.textPrimary
		for i, bar := range r.bars {
			if i < 2 {
				bar.FillColor = p.warning
			} else {
				bar.FillColor = p.border
			}
		}
	case r.badge.connected:
		r.bg.FillColor = p.onlineSoft
		r.bg.StrokeColor = p.borderAccent
		r.dot.FillColor = p.online
		r.label.Color = p.online
		for _, bar := range r.bars {
			bar.FillColor = p.online
		}
	default:
		r.bg.FillColor = p.surfaceElevated
		r.bg.StrokeColor = p.border
		r.dot.FillColor = p.offline
		r.label.Color = p.textSecondary
		for _, bar := range r.bars {
			bar.FillColor = p.border
		}
	}
}

func (r *signalBadgeRenderer) Layout(size fyne.Size) {
	s := currentUIScale()
	r.bg.Move(fyne.NewPos(0, 0))
	r.bg.Resize(size)

	centerY := size.Height / 2
	x := 10 * s

	dotDia := 7 * s
	r.dot.Move(fyne.NewPos(x, centerY-dotDia/2))
	r.dot.Resize(fyne.NewSize(dotDia, dotDia))
	x += 13 * s

	barHeights := [4]float32{4 * s, 7 * s, 10 * s, 13 * s}
	baseY := centerY + 6.5*s
	for i, bar := range r.bars {
		h := barHeights[i]
		bar.Move(fyne.NewPos(x, baseY-h))
		bar.Resize(fyne.NewSize(2.5*s, h))
		x += 4.5 * s
	}
	x += 4 * s

	textSize := r.label.MinSize()
	r.label.Move(fyne.NewPos(x, centerY-textSize.Height/2))
	r.label.Resize(textSize)
}

func (r *signalBadgeRenderer) MinSize() fyne.Size {
	s := currentUIScale()
	r.label.TextSize = 11.5 * s
	r.label.Text = r.labelText()
	textSize := r.label.MinSize()
	return fyne.NewSize((10+7+6+18+4+11)*s+textSize.Width, 30*s)
}

func (r *signalBadgeRenderer) Refresh() {
	r.syncVisuals()
	r.bg.Refresh()
	r.dot.Refresh()
	for _, bar := range r.bars {
		bar.Refresh()
	}
	r.label.Refresh()
}

func (r *signalBadgeRenderer) Objects() []fyne.CanvasObject {
	return []fyne.CanvasObject{r.bg, r.dot, r.bars[0], r.bars[1], r.bars[2], r.bars[3], r.label}
}

func (r *signalBadgeRenderer) Destroy() {}

// contactCard is a full-width elevated conversation card with circular initial
// avatar, bold name, last-message preview, node indicator, and hold/right-click.
const contactHoldDelay = 420 * time.Millisecond

type contactCard struct {
	widget.BaseWidget
	contact     chat.Contact
	preview     string
	timestamp   string
	selected    bool
	dark        bool
	scroll      *container.Scroll
	onTap       func()
	onLongPress func(anchorTop, anchorBottom float32)

	holdMu    sync.Mutex
	holdTimer *time.Timer
	holdFired bool
}

func newContactCard(
	c chat.Contact,
	preview string,
	timestamp string,
	selected bool,
	dark bool,
	onTap func(),
	onLongPress func(anchorTop, anchorBottom float32),
) *contactCard {
	card := &contactCard{
		contact:     c,
		preview:     preview,
		timestamp:   timestamp,
		selected:    selected,
		dark:        dark,
		onTap:       onTap,
		onLongPress: onLongPress,
	}
	card.ExtendBaseWidget(card)
	return card
}

func (c *contactCard) cancelHoldTimer() {
	c.holdMu.Lock()
	if c.holdTimer != nil {
		c.holdTimer.Stop()
		c.holdTimer = nil
	}
	c.holdMu.Unlock()
}

func (c *contactCard) TouchDown(event *mobile.TouchEvent) {
	c.cancelHoldTimer()
	var anchorTop, anchorBottom float32
	if event != nil {
		anchorTop = event.AbsolutePosition.Y - event.Position.Y
		anchorBottom = anchorTop + c.Size().Height
	}
	c.holdMu.Lock()
	c.holdFired = false
	var timer *time.Timer
	timer = time.AfterFunc(contactHoldDelay, func() {
		c.holdMu.Lock()
		if c.holdTimer != timer {
			c.holdMu.Unlock()
			return
		}
		c.holdTimer = nil
		c.holdFired = true
		c.holdMu.Unlock()
		if c.onLongPress != nil {
			fyne.Do(func() {
				c.onLongPress(anchorTop, anchorBottom)
			})
		}
	})
	c.holdTimer = timer
	c.holdMu.Unlock()
}

func (c *contactCard) TouchUp(*mobile.TouchEvent) {
	c.cancelHoldTimer()
}

func (c *contactCard) TouchCancel(*mobile.TouchEvent) {
	c.cancelHoldTimer()
}

func (c *contactCard) Dragged(e *fyne.DragEvent) {
	c.cancelHoldTimer()
	if c.scroll != nil {
		if d, ok := any(c.scroll).(fyne.Draggable); ok {
			d.Dragged(e)
		}
	}
}

func (c *contactCard) DragEnd() {
	c.cancelHoldTimer()
	if c.scroll != nil {
		if d, ok := any(c.scroll).(fyne.Draggable); ok {
			d.DragEnd()
		}
	}
}

func (c *contactCard) Tapped(*fyne.PointEvent) {
	c.holdMu.Lock()
	fired := c.holdFired
	c.holdFired = false
	c.holdMu.Unlock()
	if fired {
		return
	}
	if c.onTap != nil {
		c.onTap()
	}
}

func (c *contactCard) TappedSecondary(event *fyne.PointEvent) {
	c.holdMu.Lock()
	fired := c.holdFired
	c.holdFired = false
	c.holdMu.Unlock()
	if fired {
		return
	}
	if c.onLongPress != nil {
		var anchorTop, anchorBottom float32
		if event != nil {
			anchorTop = event.AbsolutePosition.Y - event.Position.Y
			anchorBottom = anchorTop + c.Size().Height
		}
		c.onLongPress(anchorTop, anchorBottom)
	}
}

var (
	_ fyne.SecondaryTappable = (*contactCard)(nil)
	_ mobile.Touchable       = (*contactCard)(nil)
	_ fyne.Draggable         = (*contactCard)(nil)
)

func contactInitial(name string) string {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return "?"
	}
	r, _ := utf8.DecodeRuneInString(trimmed)
	return string(unicode.ToUpper(r))
}

func (c *contactCard) CreateRenderer() fyne.WidgetRenderer {
	bg := canvas.NewRectangle(color.Transparent)
	bg.CornerRadius = 14
	bg.StrokeWidth = 1

	avatarBg := canvas.NewCircle(color.Transparent)
	avatarInitial := canvas.NewText(contactInitial(c.contact.Name), color.Transparent)
	avatarInitial.TextSize = 15
	avatarInitial.TextStyle = fyne.TextStyle{Bold: true}
	avatarInitial.Alignment = fyne.TextAlignCenter

	nameText := canvas.NewText(c.contact.Name, color.Transparent)
	nameText.TextSize = 14
	nameText.TextStyle = fyne.TextStyle{Bold: true}

	previewText := canvas.NewText("", color.Transparent)
	previewText.TextSize = 12

	timeText := canvas.NewText(c.timestamp, color.Transparent)
	timeText.TextSize = 11
	timeText.Alignment = fyne.TextAlignTrailing

	chevron := canvas.NewText("›", color.Transparent)
	chevron.TextSize = 16
	chevron.Alignment = fyne.TextAlignTrailing

	r := &contactCardRenderer{
		card:          c,
		bg:            bg,
		avatarBg:      avatarBg,
		avatarInitial: avatarInitial,
		nameText:      nameText,
		previewText:   previewText,
		timeText:      timeText,
		chevron:       chevron,
	}
	r.syncVisuals()
	return r
}

type contactCardRenderer struct {
	card          *contactCard
	bg            *canvas.Rectangle
	avatarBg      *canvas.Circle
	avatarInitial *canvas.Text
	nameText      *canvas.Text
	previewText   *canvas.Text
	timeText      *canvas.Text
	chevron       *canvas.Text
}

func (r *contactCardRenderer) subtitle() string {
	preview := strings.TrimSpace(r.card.preview)
	preview = strings.ReplaceAll(preview, "\n", " ")
	if preview == "" {
		if r.card.contact.NodeID > 0 {
			return fmt.Sprintf("Node %d · Tap to chat", r.card.contact.NodeID)
		}
		return "Tap to start chatting"
	}
	runes := []rune(preview)
	if len(runes) > 30 {
		preview = string(runes[:29]) + "…"
	}
	if r.card.contact.NodeID > 0 {
		return fmt.Sprintf("N%d · %s", r.card.contact.NodeID, preview)
	}
	return preview
}

func (r *contactCardRenderer) syncVisuals() {
	s := currentUIScale()
	p := paletteFor(r.card.dark)
	r.bg.CornerRadius = 14 * s
	r.avatarInitial.TextSize = 15 * s
	r.nameText.TextSize = 14 * s
	r.previewText.TextSize = 12 * s
	r.timeText.TextSize = 11 * s
	r.chevron.TextSize = 16 * s
	if r.card.selected {
		r.bg.FillColor = p.surfaceSelected
		r.bg.StrokeColor = p.borderAccent
	} else {
		r.bg.FillColor = p.surfaceElevated
		r.bg.StrokeColor = p.border
	}
	r.avatarBg.FillColor = p.accentSoft
	r.avatarInitial.Color = p.accent
	r.avatarInitial.Text = contactInitial(r.card.contact.Name)
	r.nameText.Text = r.card.contact.Name
	r.nameText.Color = p.textPrimary
	r.previewText.Text = r.subtitle()
	r.previewText.Color = p.textSecondary
	r.timeText.Text = r.card.timestamp
	r.timeText.Color = p.textSecondary
	r.chevron.Color = p.textSecondary
}

func (r *contactCardRenderer) Layout(size fyne.Size) {
	s := currentUIScale()
	r.bg.Move(fyne.NewPos(0, 0))
	r.bg.Resize(size)

	avatarDia := 38 * s
	avatarX := 12 * s
	avatarY := (size.Height - avatarDia) / 2
	r.avatarBg.Move(fyne.NewPos(avatarX, avatarY))
	r.avatarBg.Resize(fyne.NewSize(avatarDia, avatarDia))

	initSize := r.avatarInitial.MinSize()
	r.avatarInitial.Move(fyne.NewPos(
		avatarX+(avatarDia-initSize.Width)/2,
		avatarY+(avatarDia-initSize.Height)/2,
	))
	r.avatarInitial.Resize(initSize)

	rightPad := 12 * s
	chevSize := r.chevron.MinSize()
	chevX := size.Width - rightPad - chevSize.Width
	r.chevron.Move(fyne.NewPos(chevX, (size.Height-chevSize.Height)/2))
	r.chevron.Resize(chevSize)

	timeSize := r.timeText.MinSize()
	timeX := chevX - 6*s - timeSize.Width
	if r.card.timestamp != "" {
		r.timeText.Move(fyne.NewPos(timeX, 12*s))
		r.timeText.Resize(timeSize)
	}

	textX := avatarX + avatarDia + 12*s
	textWidth := chevX - textX - 8*s
	if textWidth < 40 {
		textWidth = 40
	}
	nameSize := r.nameText.MinSize()
	prevSize := r.previewText.MinSize()
	totalTextH := nameSize.Height + 3*s + prevSize.Height
	topY := (size.Height - totalTextH) / 2

	r.nameText.Move(fyne.NewPos(textX, topY))
	r.nameText.Resize(fyne.NewSize(textWidth, nameSize.Height))
	r.previewText.Move(fyne.NewPos(textX, topY+nameSize.Height+3*s))
	r.previewText.Resize(fyne.NewSize(textWidth, prevSize.Height))
}

func (r *contactCardRenderer) MinSize() fyne.Size {
	s := currentUIScale()
	return fyne.NewSize(180*s, 62*s)
}

func (r *contactCardRenderer) Refresh() {
	r.syncVisuals()
	r.bg.Refresh()
	r.avatarBg.Refresh()
	r.avatarInitial.Refresh()
	r.nameText.Refresh()
	r.previewText.Refresh()
	r.timeText.Refresh()
	r.chevron.Refresh()
}

func (r *contactCardRenderer) Objects() []fyne.CanvasObject {
	return []fyne.CanvasObject{
		r.bg, r.avatarBg, r.avatarInitial,
		r.nameText, r.previewText, r.timeText, r.chevron,
	}
}

func (r *contactCardRenderer) Destroy() {}

// touchSendButton is a high-contrast accent send button that implements
// mobile.Touchable so tapping Send while the Android soft keyboard is open
// triggers immediately on TouchDown — before Fyne's mobile canvas unfocuses
// the Entry and collapses the keyboard (which otherwise shifts the button out
// from under the user's finger before TouchUp).
type touchSendButton struct {
	widget.BaseWidget
	mu        sync.Mutex
	dark      bool
	compact   bool
	disabled  bool
	lastFired time.Time
	onSend    func()
}

func newTouchSendButton(dark, compact bool, onSend func()) *touchSendButton {
	b := &touchSendButton{dark: dark, compact: compact, onSend: onSend}
	b.ExtendBaseWidget(b)
	return b
}

func (b *touchSendButton) SetDark(dark bool) {
	b.dark = dark
	b.Refresh()
}

func (b *touchSendButton) Enable() {
	b.mu.Lock()
	b.disabled = false
	b.mu.Unlock()
	b.Refresh()
}

func (b *touchSendButton) Disable() {
	b.mu.Lock()
	b.disabled = true
	b.mu.Unlock()
	b.Refresh()
}

func (b *touchSendButton) Disabled() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.disabled
}

func (b *touchSendButton) fire() {
	b.mu.Lock()
	if b.disabled || time.Since(b.lastFired) < 350*time.Millisecond {
		b.mu.Unlock()
		return
	}
	b.lastFired = time.Now()
	cb := b.onSend
	b.mu.Unlock()
	if cb != nil {
		cb()
	}
}

func (b *touchSendButton) Tapped(*fyne.PointEvent) {
	b.fire()
}

func (b *touchSendButton) TouchDown(*mobile.TouchEvent) {
	b.fire()
}

func (b *touchSendButton) TouchUp(*mobile.TouchEvent)     {}
func (b *touchSendButton) TouchCancel(*mobile.TouchEvent) {}

var (
	_ fyne.Tappable    = (*touchSendButton)(nil)
	_ fyne.Disableable = (*touchSendButton)(nil)
	_ mobile.Touchable = (*touchSendButton)(nil)
)

func (b *touchSendButton) CreateRenderer() fyne.WidgetRenderer {
	bg := canvas.NewRectangle(color.Transparent)
	bg.CornerRadius = 12
	icon := canvas.NewImageFromResource(svgSendWhite)
	icon.FillMode = canvas.ImageFillContain
	label := canvas.NewText("Send", color.White)
	label.TextSize = 13
	label.TextStyle = fyne.TextStyle{Bold: true}
	r := &touchSendRenderer{btn: b, bg: bg, icon: icon, label: label}
	r.syncVisuals()
	return r
}

type touchSendRenderer struct {
	btn   *touchSendButton
	bg    *canvas.Rectangle
	icon  *canvas.Image
	label *canvas.Text
}

func (r *touchSendRenderer) syncVisuals() {
	p := paletteFor(r.btn.dark)
	if r.btn.Disabled() {
		r.bg.FillColor = p.border
		r.icon.Resource = svgSendMuted
		r.label.Color = p.textSecondary
	} else {
		r.bg.FillColor = p.accent
		r.icon.Resource = svgSendWhite
		r.label.Color = color.White
	}
	if r.btn.compact {
		r.label.Hide()
	} else {
		r.label.Show()
	}
}

func (r *touchSendRenderer) Layout(size fyne.Size) {
	s := currentUIScale()
	r.bg.CornerRadius = 12 * s
	r.label.TextSize = 13 * s
	r.bg.Move(fyne.NewPos(0, 0))
	r.bg.Resize(size)
	iconDia := 18 * s
	if r.btn.compact {
		r.icon.Move(fyne.NewPos((size.Width-iconDia)/2, (size.Height-iconDia)/2))
		r.icon.Resize(fyne.NewSize(iconDia, iconDia))
		return
	}
	labelSize := r.label.MinSize()
	totalW := iconDia + 6*s + labelSize.Width
	startX := (size.Width - totalW) / 2
	r.icon.Move(fyne.NewPos(startX, (size.Height-iconDia)/2))
	r.icon.Resize(fyne.NewSize(iconDia, iconDia))
	r.label.Move(fyne.NewPos(startX+iconDia+6*s, (size.Height-labelSize.Height)/2))
	r.label.Resize(labelSize)
}

func (r *touchSendRenderer) MinSize() fyne.Size {
	s := currentUIScale()
	if r.btn.compact {
		return fyne.NewSize(46*s, 38*s)
	}
	return fyne.NewSize(86*s, 38*s)
}

func (r *touchSendRenderer) Refresh() {
	r.syncVisuals()
	r.bg.Refresh()
	r.icon.Refresh()
	r.label.Refresh()
}

func (r *touchSendRenderer) Objects() []fyne.CanvasObject {
	return []fyne.CanvasObject{r.bg, r.icon, r.label}
}

func (r *touchSendRenderer) Destroy() {}

// tightBubbleLayout renders a compact, modern chat bubble without Fyne's
// excessive nested VBox/Label padding, measuring the unwrapped body width so
// single-line words never break awkwardly mid-word.
type tightBubbleLayout struct {
	bodyText string
	padX     float32
	padY     float32
	gap      float32
	minWidth float32
	maxWidth float32
}

func (l *tightBubbleLayout) MinSize(objects []fyne.CanvasObject) fyne.Size {
	if len(objects) < 2 {
		return fyne.NewSize(l.minWidth, 36)
	}
	bodySize := objects[0].MinSize()
	metaSize := objects[1].MinSize()
	// Measure unwrapped body width so words like "prompt>>>laptop" stay on one
	// line up to maxWidth instead of wrapping to metaSize.Width.
	naturalBodyW := bodySize.Width
	if l.bodyText != "" {
		textSize := theme.Size(theme.SizeNameText)
		innerPad := theme.Size(theme.SizeNameInnerPadding)
		for _, line := range strings.Split(l.bodyText, "\n") {
			measured := fyne.MeasureText(line, textSize, fyne.TextStyle{}).Width + innerPad*2 + 4
			if measured > naturalBodyW {
				naturalBodyW = measured
			}
		}
	}
	contentW := naturalBodyW
	if metaSize.Width > contentW {
		contentW = metaSize.Width
	}
	w := contentW + l.padX*2
	if w < l.minWidth {
		w = l.minWidth
	}
	if l.maxWidth > 0 && w > l.maxWidth {
		w = l.maxWidth
	}
	innerW := w - l.padX*2
	if lbl, ok := objects[0].(*widget.Label); ok {
		lbl.Resize(fyne.NewSize(innerW, bodySize.Height))
		bodySize = lbl.MinSize()
	}
	h := l.padY + bodySize.Height + l.gap + metaSize.Height + l.padY
	if h < 42 {
		h = 42
	}
	return fyne.NewSize(w, h)
}

func (l *tightBubbleLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	if len(objects) < 2 {
		return
	}
	innerW := size.Width - l.padX*2
	if innerW < 1 {
		innerW = 1
	}
	metaSize := objects[1].MinSize()
	bodyH := size.Height - l.padY*2 - l.gap - metaSize.Height
	if bodyH < 1 {
		bodyH = objects[0].MinSize().Height
	}
	objects[0].Move(fyne.NewPos(l.padX, l.padY))
	objects[0].Resize(fyne.NewSize(innerW, bodyH))
	objects[1].Move(fyne.NewPos(l.padX, size.Height-l.padY-metaSize.Height))
	objects[1].Resize(fyne.NewSize(innerW, metaSize.Height))
}

func compactMessageMeta(msg history.Message) string {
	state := shortStateLabel(msg.State)
	if msg.CreatedAt.IsZero() {
		return state
	}
	return fmt.Sprintf("%s · %s", state, msg.CreatedAt.Local().Format("15:04"))
}

func shortStateLabel(state history.State) string {
	switch state {
	case history.StateSubmitting:
		return "Sending…"
	case history.StateQueuedOnNode:
		return "Queued ✓"
	case history.StateTransmitting:
		return "Sending ✓"
	case history.StateWaitingAck:
		return "Sent ✓"
	case history.StateDelivered:
		return "Delivered"
	case history.StateReceived:
		return "Received"
	case history.StateFailed:
		return "Not sent"
	case history.StateExpired:
		return "Expired"
	default:
		return formatState(state)
	}
}

// buildDateChip renders a subtle floating date pill over the dotted canvas.
func buildDateChip(dayText string, dark bool) fyne.CanvasObject {
	s := currentUIScale()
	p := paletteFor(dark)
	bg := canvas.NewRectangle(p.surfaceElevated)
	bg.CornerRadius = 11 * s
	bg.StrokeColor = p.border
	bg.StrokeWidth = 1

	txt := canvas.NewText(dayText, p.textSecondary)
	txt.TextSize = 10.5 * s
	txt.TextStyle = fyne.TextStyle{Bold: true}
	txt.Alignment = fyne.TextAlignCenter

	return container.New(&centeredChipLayout{padX: 12 * s, padY: 4 * s}, bg, txt)
}

type centeredChipLayout struct {
	padX, padY float32
}

func (l *centeredChipLayout) MinSize(objects []fyne.CanvasObject) fyne.Size {
	if len(objects) < 2 {
		return fyne.NewSize(60, 22)
	}
	ts := objects[1].MinSize()
	return fyne.NewSize(ts.Width+l.padX*2, ts.Height+l.padY*2)
}

func (l *centeredChipLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	if len(objects) < 2 {
		return
	}
	chipSize := l.MinSize(objects)
	x := (size.Width - chipSize.Width) / 2
	y := (size.Height - chipSize.Height) / 2
	objects[0].Move(fyne.NewPos(x, y))
	objects[0].Resize(chipSize)
	ts := objects[1].MinSize()
	objects[1].Move(fyne.NewPos(x+l.padX, y+l.padY))
	objects[1].Resize(ts)
}

// buildEmptyConversationState renders a calm LoRa-branded empty state over the
// dotted canvas when a conversation has no messages yet.
func buildEmptyConversationState(contactName string, dark bool) fyne.CanvasObject {
	s := currentUIScale()
	p := paletteFor(dark)
	icon := canvas.NewImageFromResource(svgRadioEmpty)
	icon.FillMode = canvas.ImageFillContain
	icon.SetMinSize(fyne.NewSize(34*s, 34*s))

	title := canvas.NewText("Encrypted LoRa Channel", p.textPrimary)
	title.TextSize = 14 * s
	title.TextStyle = fyne.TextStyle{Bold: true}
	title.Alignment = fyne.TextAlignCenter

	sub := "Send a message to " + contactName + " — end-to-end encrypted"
	if strings.TrimSpace(contactName) == "" {
		sub = "Select a conversation or tap Nearby to add someone"
	}
	subtitle := canvas.NewText(sub, p.textSecondary)
	subtitle.TextSize = 11.5 * s
	subtitle.Alignment = fyne.TextAlignCenter

	cardBg := canvas.NewRectangle(p.surfaceElevated)
	cardBg.CornerRadius = 16 * s
	cardBg.StrokeColor = p.border
	cardBg.StrokeWidth = 1

	return container.New(&emptyStateLayout{}, cardBg, icon, title, subtitle)
}

type emptyStateLayout struct{}

func (l *emptyStateLayout) MinSize(objects []fyne.CanvasObject) fyne.Size {
	return fyne.NewSize(240, 150)
}

func (l *emptyStateLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	if len(objects) < 4 {
		return
	}
	iconSize := fyne.NewSize(34, 34)
	tSize := objects[2].MinSize()
	sSize := objects[3].MinSize()
	cardW := sSize.Width + 32
	if tSize.Width+32 > cardW {
		cardW = tSize.Width + 32
	}
	if cardW > size.Width-24 {
		cardW = size.Width - 24
	}
	if cardW < 210 {
		cardW = 210
	}
	cardH := float32(18) + iconSize.Height + 10 + tSize.Height + 6 + sSize.Height + 18
	cardX := (size.Width - cardW) / 2
	cardY := float32(40)

	objects[0].Move(fyne.NewPos(cardX, cardY))
	objects[0].Resize(fyne.NewSize(cardW, cardH))

	y := cardY + 18
	objects[1].Move(fyne.NewPos(cardX+(cardW-iconSize.Width)/2, y))
	objects[1].Resize(iconSize)
	y += iconSize.Height + 10
	objects[2].Move(fyne.NewPos(cardX+(cardW-tSize.Width)/2, y))
	objects[2].Resize(tSize)
	y += tSize.Height + 6
	objects[3].Move(fyne.NewPos(cardX+(cardW-sSize.Width)/2, y))
	objects[3].Resize(sSize)
}

// buildChatBubble creates a crisp, proportional message bubble with clean dark
// and light styling and zero scrollbar clipping.
func buildChatBubble(msg history.Message, maxWidth float32, dark bool) fyne.CanvasObject {
	return buildHoldableChatBubble(msg, maxWidth, dark, nil)
}

// buildHoldableChatBubble creates a chat bubble that ignores normal single taps
// and only triggers onSecondaryTap on desktop right-click (on mobile, long-press
// is handled instantaneously by keyboardSafeScrollShield so keyboard-open scrolling
// and hold-to-delete work together seamlessly).
func buildHoldableChatBubble(msg history.Message, maxWidth float32, dark bool, onSecondaryTap func(anchorTop, anchorBottom float32)) fyne.CanvasObject {
	p := paletteFor(dark)
	isOutgoing := msg.Direction == history.DirectionOutgoing

	bgColor := p.inBubbleBg
	strokeColor := p.inBubbleBorder
	if isOutgoing {
		bgColor = p.outBubbleBg
		strokeColor = p.outBubbleBorder
	}

	s := currentUIScale()
	background := canvas.NewRectangle(bgColor)
	background.CornerRadius = 16 * s
	background.StrokeColor = strokeColor
	background.StrokeWidth = 1

	body := widget.NewLabel(msg.Body)
	body.Wrapping = fyne.TextWrapWord

	meta := widget.NewLabel(compactMessageMeta(msg))
	if isOutgoing {
		meta.Alignment = fyne.TextAlignTrailing
	}

	if isOutgoing && !dark {
		background.FillColor = color.NRGBA{R: 214, G: 244, B: 238, A: 255}
		background.StrokeColor = color.NRGBA{R: 153, G: 222, B: 210, A: 255}
	}

	bubbleInner := container.New(
		&tightBubbleLayout{
			bodyText: msg.Body,
			padX:     8 * s,
			padY:     2 * s,
			gap:      -6 * s,
			minWidth: 112 * s,
			maxWidth: maxWidth * s,
		},
		body,
		meta,
	)
	bubble := fyne.CanvasObject(container.New(&stackLayout{}, background, bubbleInner))
	if onSecondaryTap != nil {
		bubble = newSecondaryTapBubble(bubble, onSecondaryTap)
	}
	return container.New(&bubbleRowLayout{alignRight: isOutgoing, marginX: 10 * s}, bubble)
}

type secondaryTapBubble struct {
	widget.BaseWidget
	content        fyne.CanvasObject
	onSecondaryTap func(anchorTop, anchorBottom float32)
}

func newSecondaryTapBubble(content fyne.CanvasObject, onSecondaryTap func(anchorTop, anchorBottom float32)) *secondaryTapBubble {
	b := &secondaryTapBubble{content: content, onSecondaryTap: onSecondaryTap}
	b.ExtendBaseWidget(b)
	return b
}

func (b *secondaryTapBubble) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(b.content)
}

func (b *secondaryTapBubble) TappedSecondary(ev *fyne.PointEvent) {
	if b.onSecondaryTap != nil {
		var anchorTop, anchorBottom float32
		if ev != nil {
			anchorTop = ev.AbsolutePosition.Y - ev.Position.Y
			anchorBottom = anchorTop + b.Size().Height
		}
		b.onSecondaryTap(anchorTop, anchorBottom)
	}
}

var _ fyne.SecondaryTappable = (*secondaryTapBubble)(nil)

type stackLayout struct{}

func (l *stackLayout) MinSize(objects []fyne.CanvasObject) fyne.Size {
	var min fyne.Size
	for _, o := range objects {
		s := o.MinSize()
		if s.Width > min.Width {
			min.Width = s.Width
		}
		if s.Height > min.Height {
			min.Height = s.Height
		}
	}
	return min
}

func (l *stackLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	for _, o := range objects {
		o.Move(fyne.NewPos(0, 0))
		o.Resize(size)
	}
}

type bubbleRowLayout struct {
	alignRight bool
	marginX    float32
}

func (l *bubbleRowLayout) MinSize(objects []fyne.CanvasObject) fyne.Size {
	if len(objects) == 0 {
		return fyne.NewSize(0, 0)
	}
	s := objects[0].MinSize()
	return fyne.NewSize(s.Width+l.marginX*2, s.Height+4)
}

func (l *bubbleRowLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	if len(objects) == 0 {
		return
	}
	child := objects[0]
	cs := child.MinSize()
	maxW := size.Width - l.marginX*2 - 16
	if maxW > 80 && cs.Width > maxW {
		cs.Width = maxW
		child.Resize(cs)
		cs = child.MinSize()
	}
	x := l.marginX
	if l.alignRight {
		x = size.Width - l.marginX - cs.Width
		if x < l.marginX {
			x = l.marginX
		}
	}
	child.Move(fyne.NewPos(x, 2))
	child.Resize(cs)
}

// buildQRShowcaseCard wraps the scannable QR image inside a soft, rounded
// studio card with a pill identity badge instead of a raw boxy square.
func buildQRShowcaseCard(qrImage *canvas.Image, shortID string, dark bool) fyne.CanvasObject {
	s := currentUIScale()
	p := paletteFor(dark)

	qrFrameBg := canvas.NewRectangle(color.White)
	qrFrameBg.CornerRadius = 22 * s
	qrFrameBg.StrokeColor = p.border
	qrFrameBg.StrokeWidth = 1.5

	qrImage.FillMode = canvas.ImageFillContain
	qrImage.SetMinSize(fyne.NewSize(196*s, 196*s))

	qrCard := container.New(
		&centeredInsetLayout{pad: 16 * s},
		qrFrameBg,
		qrImage,
	)

	idBg := canvas.NewRectangle(p.accentSoft)
	idBg.CornerRadius = 14 * s
	idBg.StrokeColor = p.borderAccent
	idBg.StrokeWidth = 1

	idTxt := canvas.NewText("ID "+shortID, p.accent)
	idTxt.TextSize = 12 * s
	idTxt.TextStyle = fyne.TextStyle{Bold: true, Monospace: true}
	idTxt.Alignment = fyne.TextAlignCenter
	idPill := container.New(&centeredChipLayout{padX: 14 * s, padY: 6 * s}, idBg, idTxt)

	hint := canvas.NewText("Scan or save to share your public key", p.textSecondary)
	hint.TextSize = 11.5 * s
	hint.Alignment = fyne.TextAlignCenter

	return container.NewVBox(
		container.NewCenter(qrCard),
		container.NewPadded(idPill),
		container.NewCenter(hint),
	)
}

type centeredInsetLayout struct {
	pad float32
}

func (l *centeredInsetLayout) MinSize(objects []fyne.CanvasObject) fyne.Size {
	if len(objects) < 2 {
		return fyne.NewSize(0, 0)
	}
	cs := objects[1].MinSize()
	return fyne.NewSize(cs.Width+l.pad*2, cs.Height+l.pad*2)
}

func (l *centeredInsetLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	if len(objects) < 2 {
		return
	}
	objects[0].Move(fyne.NewPos(0, 0))
	objects[0].Resize(size)
	objects[1].Move(fyne.NewPos(l.pad, l.pad))
	objects[1].Resize(fyne.NewSize(size.Width-l.pad*2, size.Height-l.pad*2))
}

// formatSpacedCode turns a 6-digit verification code like "482917" into
// "482  917" for effortless visual comparison.
func formatSpacedCode(code string) string {
	trimmed := strings.TrimSpace(code)
	if len(trimmed) == 6 {
		return trimmed[:3] + "  " + trimmed[3:]
	}
	return trimmed
}

// buildPairingCodeCard displays the 6-digit SAS code inside a bold, centered
// rounded pill card that never overflows on mobile screens.
func buildPairingCodeCard(code string, dark bool) fyne.CanvasObject {
	s := currentUIScale()
	p := paletteFor(dark)
	bg := canvas.NewRectangle(p.accentSoft)
	bg.CornerRadius = 16 * s
	bg.StrokeColor = p.borderAccent
	bg.StrokeWidth = 1.5

	txt := canvas.NewText(formatSpacedCode(code), p.accent)
	txt.TextSize = 24 * s
	txt.TextStyle = fyne.TextStyle{Bold: true, Monospace: true}
	txt.Alignment = fyne.TextAlignCenter

	return container.New(&centeredChipLayout{padX: 22 * s, padY: 12 * s}, bg, txt)
}

// buildNearbyPeerCard wraps one discovered Nearby Wi-Fi user inside a clean,
// compact rounded card with a vertically centered Connect button (never
// stretched to full card height).
func buildNearbyPeerCard(name, shortID string, action *widget.Button, dark bool) fyne.CanvasObject {
	s := currentUIScale()
	p := paletteFor(dark)
	bg := canvas.NewRectangle(p.surfaceElevated)
	bg.CornerRadius = 14 * s
	bg.StrokeColor = p.border
	bg.StrokeWidth = 1

	nameText := canvas.NewText(name, p.textPrimary)
	nameText.TextSize = 14 * s
	nameText.TextStyle = fyne.TextStyle{Bold: true}

	idText := canvas.NewText("ID "+shortID, p.textSecondary)
	idText.TextSize = 11.5 * s

	info := container.NewVBox(nameText, idText)
	row := container.NewBorder(nil, nil, container.NewCenter(info), container.NewCenter(action))
	return container.New(&centeredInsetLayout{pad: 10 * s}, bg, row)
}

// mobileScaleLayout wraps the mobile root so on the first real canvas layout
// we detect Fyne's coarse Android DPI bucket and smoothly boost UI sizes if
// the phone was snapped down to a zoomed-out 2.0x scale.
type mobileScaleLayout struct {
	onSize func(fyne.Size)
}

func (l *mobileScaleLayout) MinSize(objects []fyne.CanvasObject) fyne.Size {
	if len(objects) == 0 {
		return fyne.NewSize(0, 0)
	}
	return objects[0].MinSize()
}

func (l *mobileScaleLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	if l.onSize != nil && size.Width > 0 && size.Height > 0 {
		l.onSize(size)
	}
	for _, o := range objects {
		o.Move(fyne.NewPos(0, 0))
		o.Resize(size)
	}
}

// resizeAwareStack acts like container.NewStack and notifies onHeightShrink
// when its height shrinks (e.g. Android soft keyboard opening) so the chat
// keeps the latest messages visible above the keyboard.
type resizeAwareStack struct {
	lastHeight     float32
	onHeightShrink func(oldHeight, newHeight float32)
}

func (l *resizeAwareStack) MinSize(objects []fyne.CanvasObject) fyne.Size {
	var min fyne.Size
	for _, o := range objects {
		s := o.MinSize()
		if s.Width > min.Width {
			min.Width = s.Width
		}
		if s.Height > min.Height {
			min.Height = s.Height
		}
	}
	return min
}

func (l *resizeAwareStack) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	prev := l.lastHeight
	l.lastHeight = size.Height
	for _, o := range objects {
		o.Move(fyne.NewPos(0, 0))
		o.Resize(size)
	}
	if prev > 0 && size.Height > 0 && prev-size.Height > 40 && l.onHeightShrink != nil {
		l.onHeightShrink(prev, size.Height)
	}
}

var (
	_ mobile.Touchable    = (*keyboardSafeScrollShield)(nil)
	_ mobile.Keyboardable = (*keyboardSafeScrollShield)(nil)
	_ fyne.Focusable      = (*keyboardSafeScrollShield)(nil)
)

// keyboardSafeScrollShield sits directly under the chat container.Scroll on
// mobile so dragging/scrolling the conversation does NOT dismiss the Android
// soft keyboard.
//
// How it works with official upstream Fyne:
//  1. On TouchDown, Fyne's mobile canvas looks for Touchable/Focusable objects.
//     Because container.Scroll and chat bubbles are neither, it finds this
//     shield and invokes TouchDown BEFORE checking whether to call Unfocus().
//  2. If the message composer is focused, TouchDown temporarily moves focus to
//     this shield (keeping the same KeyboardType so the soft keyboard stays up),
//     causing canvas.tapDown to see co == c.Focused() and skip c.Unfocus().
//  3. As soon as the finger drags, Fyne switches to container.Scroll (Draggable)
//     and calls TouchCancel here, which immediately returns focus to composer
//     so typing continues uninterrupted while scrolling.
//  4. If the user simply taps the chat without dragging, TouchUp dismisses the
//     keyboard cleanly.
// backAwareEntry wraps widget.Entry so Android hardware/gesture Back events
// delivered while the composer holds focus still trigger one-step in-app back
// navigation instead of being silently dropped.
type backAwareEntry struct {
	widget.Entry
	onBack func()
}

func newBackAwareEntry(onBack func()) *backAwareEntry {
	e := &backAwareEntry{onBack: onBack}
	e.ExtendBaseWidget(e)
	return e
}

func (e *backAwareEntry) TypedKey(ev *fyne.KeyEvent) {
	if ev != nil && ev.Name == mobile.KeyBack {
		if e.onBack != nil {
			e.onBack()
		}
		return
	}
	e.Entry.TypedKey(ev)
}

type keyboardSafeScrollShield struct {
	widget.BaseWidget
	win                fyne.Window
	composer           fyne.Focusable
	keyboard           mobile.Keyboardable
	onBack             func()
	onHold             func(localPos, absPos fyne.Position)
	wasComposerFocused bool
	dragged            bool

	holdMu    sync.Mutex
	holdTimer *time.Timer
}

func newKeyboardSafeScrollShield(
	win fyne.Window,
	composer fyne.Focusable,
	onBack func(),
	onHold func(localPos, absPos fyne.Position),
) *keyboardSafeScrollShield {
	kb, _ := composer.(mobile.Keyboardable)
	s := &keyboardSafeScrollShield{
		win:      win,
		composer: composer,
		keyboard: kb,
		onBack:   onBack,
		onHold:   onHold,
	}
	s.ExtendBaseWidget(s)
	return s
}

func (s *keyboardSafeScrollShield) cancelHoldTimer() {
	s.holdMu.Lock()
	if s.holdTimer != nil {
		s.holdTimer.Stop()
		s.holdTimer = nil
	}
	s.holdMu.Unlock()
}

func (s *keyboardSafeScrollShield) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(canvas.NewRectangle(color.Transparent))
}

func (s *keyboardSafeScrollShield) TouchDown(ev *mobile.TouchEvent) {
	s.cancelHoldTimer()
	s.wasComposerFocused = false
	s.dragged = false
	if s.win != nil && s.composer != nil {
		if c := s.win.Canvas(); c != nil {
			focused := c.Focused()
			if focused == s.composer || focused == s {
				s.wasComposerFocused = true
				if focused != s {
					c.Focus(s)
				}
			}
		}
	}
	if s.onHold != nil && ev != nil {
		localPos := ev.Position
		absPos := ev.AbsolutePosition
		s.holdMu.Lock()
		var timer *time.Timer
		timer = time.AfterFunc(contactHoldDelay, func() {
			s.holdMu.Lock()
			if s.holdTimer != timer {
				s.holdMu.Unlock()
				return
			}
			s.holdTimer = nil
			s.holdMu.Unlock()
			fyne.Do(func() {
				s.onHold(localPos, absPos)
			})
		})
		s.holdTimer = timer
		s.holdMu.Unlock()
	}
}

func (s *keyboardSafeScrollShield) TouchCancel(_ *mobile.TouchEvent) {
	s.cancelHoldTimer()
	s.dragged = true
	if s.wasComposerFocused && s.win != nil && s.composer != nil {
		if c := s.win.Canvas(); c != nil {
			c.Focus(s.composer)
		}
	}
}

func (s *keyboardSafeScrollShield) TouchUp(_ *mobile.TouchEvent) {
	s.cancelHoldTimer()
	wasFocused := s.wasComposerFocused
	wasDragged := s.dragged
	s.wasComposerFocused = false
	s.dragged = false
	if wasFocused && !wasDragged && s.win != nil {
		if c := s.win.Canvas(); c != nil && c.Focused() == s {
			c.Unfocus()
		}
	}
}

func (s *keyboardSafeScrollShield) FocusGained() {}
func (s *keyboardSafeScrollShield) FocusLost()   {}

func (s *keyboardSafeScrollShield) TypedRune(r rune) {
	if s.composer != nil {
		s.composer.TypedRune(r)
	}
}

func (s *keyboardSafeScrollShield) TypedKey(ev *fyne.KeyEvent) {
	if ev != nil && ev.Name == mobile.KeyBack {
		if s.onBack != nil {
			s.onBack()
		}
		return
	}
	if s.composer != nil {
		s.composer.TypedKey(ev)
	}
}

func (s *keyboardSafeScrollShield) Keyboard() mobile.KeyboardType {
	if s.keyboard != nil {
		return s.keyboard.Keyboard()
	}
	return mobile.DefaultKeyboard
}
