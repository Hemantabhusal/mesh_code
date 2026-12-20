package gui

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"
)

const appearancePreferenceKey = "appearance.theme"

type appearanceMode string

const (
	appearanceLight appearanceMode = "light"
	appearanceDark  appearanceMode = "dark"
)

// palette holds our semantic surface, bubble, and signal colors so every
// custom widget (dot matrix, signal pill, contact cards, chat bubbles) stays
// visually coherent in both Studio Paper (light) and Obsidian Dot (dark) modes.
type uiPalette struct {
	canvasBg        color.NRGBA
	surfaceBg       color.NRGBA
	surfaceElevated color.NRGBA
	surfaceSelected color.NRGBA
	border          color.NRGBA
	borderAccent    color.NRGBA
	dotColor        color.NRGBA
	textPrimary     color.NRGBA
	textSecondary   color.NRGBA
	accent          color.NRGBA
	accentSoft      color.NRGBA
	outBubbleBg     color.NRGBA
	outBubbleBorder color.NRGBA
	outBubbleText   color.NRGBA
	outBubbleMeta   color.NRGBA
	inBubbleBg      color.NRGBA
	inBubbleBorder  color.NRGBA
	inBubbleText    color.NRGBA
	inBubbleMeta    color.NRGBA
	online          color.NRGBA
	onlineSoft      color.NRGBA
	offline         color.NRGBA
	offlineSoft     color.NRGBA
	warning         color.NRGBA
	danger          color.NRGBA
}

func paletteFor(dark bool) uiPalette {
	if dark {
		return uiPalette{
			canvasBg:        color.NRGBA{R: 10, G: 13, B: 18, A: 255},
			surfaceBg:       color.NRGBA{R: 16, G: 21, B: 29, A: 255},
			surfaceElevated: color.NRGBA{R: 22, G: 29, B: 40, A: 255},
			surfaceSelected: color.NRGBA{R: 17, G: 44, B: 46, A: 255},
			border:          color.NRGBA{R: 36, G: 46, B: 62, A: 255},
			borderAccent:    color.NRGBA{R: 45, G: 212, B: 191, A: 140},
			dotColor:        color.NRGBA{R: 148, G: 163, B: 184, A: 40},
			textPrimary:     color.NRGBA{R: 243, G: 246, B: 250, A: 255},
			textSecondary:   color.NRGBA{R: 142, G: 156, B: 174, A: 255},
			accent:          color.NRGBA{R: 15, G: 157, B: 142, A: 255},
			accentSoft:      color.NRGBA{R: 19, G: 56, B: 58, A: 255},
			outBubbleBg:     color.NRGBA{R: 15, G: 82, B: 78, A: 255},
			outBubbleBorder: color.NRGBA{R: 45, G: 212, B: 191, A: 90},
			outBubbleText:   color.NRGBA{R: 242, G: 253, B: 251, A: 255},
			outBubbleMeta:   color.NRGBA{R: 167, G: 235, B: 226, A: 255},
			inBubbleBg:      color.NRGBA{R: 22, G: 29, B: 40, A: 255},
			inBubbleBorder:  color.NRGBA{R: 42, G: 54, B: 72, A: 255},
			inBubbleText:    color.NRGBA{R: 240, G: 244, B: 249, A: 255},
			inBubbleMeta:    color.NRGBA{R: 142, G: 156, B: 174, A: 255},
			online:          color.NRGBA{R: 52, G: 211, B: 153, A: 255},
			onlineSoft:      color.NRGBA{R: 16, G: 54, B: 43, A: 255},
			offline:         color.NRGBA{R: 248, G: 113, B: 113, A: 255},
			offlineSoft:     color.NRGBA{R: 44, G: 25, B: 30, A: 255},
			warning:         color.NRGBA{R: 251, G: 191, B: 36, A: 255},
			danger:          color.NRGBA{R: 248, G: 113, B: 113, A: 255},
		}
	}
	return uiPalette{
		canvasBg:        color.NRGBA{R: 245, G: 247, B: 250, A: 255},
		surfaceBg:       color.NRGBA{R: 255, G: 255, B: 255, A: 255},
		surfaceElevated: color.NRGBA{R: 255, G: 255, B: 255, A: 255},
		surfaceSelected: color.NRGBA{R: 228, G: 248, B: 245, A: 255},
		border:          color.NRGBA{R: 224, G: 230, B: 238, A: 255},
		borderAccent:    color.NRGBA{R: 13, G: 148, B: 136, A: 140},
		dotColor:        color.NRGBA{R: 15, G: 23, B: 42, A: 26},
		textPrimary:     color.NRGBA{R: 15, G: 23, B: 42, A: 255},
		textSecondary:   color.NRGBA{R: 100, G: 116, B: 139, A: 255},
		accent:          color.NRGBA{R: 13, G: 148, B: 136, A: 255},
		accentSoft:      color.NRGBA{R: 220, G: 247, B: 243, A: 255},
		outBubbleBg:     color.NRGBA{R: 15, G: 118, B: 110, A: 255},
		outBubbleBorder: color.NRGBA{R: 13, G: 148, B: 136, A: 255},
		outBubbleText:   color.NRGBA{R: 255, G: 255, B: 255, A: 255},
		outBubbleMeta:   color.NRGBA{R: 204, G: 243, B: 238, A: 255},
		inBubbleBg:      color.NRGBA{R: 255, G: 255, B: 255, A: 255},
		inBubbleBorder:  color.NRGBA{R: 222, G: 228, B: 237, A: 255},
		inBubbleText:    color.NRGBA{R: 15, G: 23, B: 42, A: 255},
		inBubbleMeta:    color.NRGBA{R: 100, G: 116, B: 139, A: 255},
		online:          color.NRGBA{R: 5, G: 150, B: 105, A: 255},
		onlineSoft:      color.NRGBA{R: 220, G: 250, B: 239, A: 255},
		offline:         color.NRGBA{R: 220, G: 38, B: 38, A: 255},
		offlineSoft:     color.NRGBA{R: 254, G: 242, B: 242, A: 255},
		warning:         color.NRGBA{R: 180, G: 83, B: 9, A: 255},
		danger:          color.NRGBA{R: 220, G: 38, B: 38, A: 255},
	}
}

// fixedVariantTheme keeps the standard Fyne theme while overriding its color
// palette and balanced cross-DPI spacing for both Studio Paper (light) and
// Obsidian Dot (dark) modes. On Android devices where Fyne's coarse DPI step
// drops below native scaling (e.g. 375 dpi snapping to 2.0x instead of 2.34x),
// scale compensates smoothly without affecting desktop or normal 3.0x phones.
type fixedVariantTheme struct {
	fyne.Theme
	variant fyne.ThemeVariant
	scale   float32
}

func currentUIScale() float32 {
	if application := fyne.CurrentApp(); application != nil {
		if t, ok := application.Settings().Theme().(*fixedVariantTheme); ok && t.scale > 0 {
			return t.scale
		}
	}
	return 1.0
}

// computeMobileScaleBoost compensates for Fyne's coarse Android DPI bucket
// (which snaps 270..404 dpi down to 2.0x, making 1080p phones look ~540dp wide
// and zoomed out compared to native Android apps like WhatsApp). Normal ~360dp
// phones keep 1.0; wider portrait canvases smoothly boost up to 1.32x.
func computeMobileScaleBoost(portraitWidth float32) float32 {
	if portraitWidth <= 410 {
		return 1.0
	}
	boost := portraitWidth / 400.0
	if boost > 1.32 {
		boost = 1.32
	}
	return boost
}

func premiumColor(name fyne.ThemeColorName, dark bool) (color.Color, bool) {
	p := paletteFor(dark)
	if dark {
		switch name {
		case theme.ColorNameBackground:
			return p.canvasBg, true
		case theme.ColorNameForeground:
			return p.textPrimary, true
		case theme.ColorNamePlaceHolder:
			return p.textSecondary, true
		case theme.ColorNameDisabled:
			return p.textSecondary, true
		case theme.ColorNamePrimary, theme.ColorNameFocus, theme.ColorNameHyperlink:
			return p.accent, true
		case theme.ColorNameSelection:
			return p.outBubbleBg, true
		case theme.ColorNameButton:
			return p.surfaceElevated, true
		case theme.ColorNameDisabledButton:
			return p.surfaceBg, true
		case theme.ColorNameInputBackground:
			return p.surfaceBg, true
		case theme.ColorNameInputBorder:
			return p.border, true
		case theme.ColorNameSeparator:
			return p.border, true
		case theme.ColorNameOverlayBackground, theme.ColorNameMenuBackground:
			return p.surfaceElevated, true
		case theme.ColorNameSuccess:
			return p.online, true
		case theme.ColorNameWarning:
			return p.warning, true
		case theme.ColorNameError:
			return p.danger, true
		}
		return nil, false
	}
	switch name {
	case theme.ColorNameBackground:
		return p.canvasBg, true
	case theme.ColorNameForeground:
		return p.textPrimary, true
	case theme.ColorNamePlaceHolder:
		return p.textSecondary, true
	case theme.ColorNameDisabled:
		return p.textSecondary, true
	case theme.ColorNamePrimary, theme.ColorNameFocus, theme.ColorNameHyperlink:
		return p.accent, true
	case theme.ColorNameSelection:
		return p.surfaceSelected, true
	case theme.ColorNameButton:
		return p.surfaceBg, true
	case theme.ColorNameDisabledButton:
		return color.NRGBA{R: 235, G: 239, B: 245, A: 255}, true
	case theme.ColorNameInputBackground:
		return p.surfaceBg, true
	case theme.ColorNameInputBorder:
		return p.border, true
	case theme.ColorNameSeparator:
		return p.border, true
	case theme.ColorNameOverlayBackground, theme.ColorNameMenuBackground:
		return p.surfaceBg, true
	case theme.ColorNameSuccess:
		return p.online, true
	case theme.ColorNameWarning:
		return p.warning, true
	case theme.ColorNameError:
		return p.danger, true
	}
	return nil, false
}

func (t *fixedVariantTheme) Color(
	name fyne.ThemeColorName,
	_ fyne.ThemeVariant,
) color.Color {
	if premium, ok := premiumColor(name, t.variant == theme.VariantDark); ok {
		return premium
	}
	return t.Theme.Color(name, t.variant)
}

// Size provides a compact, balanced scale that stays consistent across 100%
// Linux and 125–150% Windows laptop displays as well as high-DPI phones.
func (t *fixedVariantTheme) Size(name fyne.ThemeSizeName) float32 {
	s := t.scale
	if s <= 0 {
		s = 1.0
	}
	switch name {
	case theme.SizeNamePadding:
		return 5 * s
	case theme.SizeNameInnerPadding:
		return 8 * s
	case theme.SizeNameLineSpacing:
		return 4 * s
	case theme.SizeNameText:
		return 13.5 * s
	case theme.SizeNameSubHeadingText:
		return 15.5 * s
	case theme.SizeNameHeadingText:
		return 19 * s
	case theme.SizeNameCaptionText:
		return 11 * s
	case theme.SizeNameInlineIcon:
		return 20 * s
	case theme.SizeNameInputRadius:
		return 12 * s
	case theme.SizeNameSelectionRadius:
		return 12 * s
	case theme.SizeNameScrollBar:
		return 4
	case theme.SizeNameScrollBarSmall:
		return 2
	case theme.SizeNameScrollBarRadius:
		return 2
	case theme.SizeNameSeparatorThickness:
		return 1
	default:
		return t.Theme.Size(name)
	}
}

func restoreAppearance(application fyne.App) appearanceMode {
	if application == nil {
		return appearanceLight
	}
	saved := appearanceMode(application.Preferences().String(appearancePreferenceKey))
	if saved == appearanceLight || saved == appearanceDark {
		applyAppearance(application, saved, false)
		return saved
	}
	mode := appearanceLight
	if application.Settings().ThemeVariant() == theme.VariantDark {
		mode = appearanceDark
	}
	applyAppearance(application, mode, false)
	return mode
}

func applyAppearance(application fyne.App, mode appearanceMode, persist bool) {
	applyAppearanceWithScale(application, mode, currentUIScale(), persist)
}

func applyAppearanceWithScale(application fyne.App, mode appearanceMode, scale float32, persist bool) {
	if application == nil {
		return
	}
	if scale <= 0 {
		scale = 1.0
	}
	variant := theme.VariantLight
	if mode == appearanceDark {
		variant = theme.VariantDark
	}
	application.Settings().SetTheme(&fixedVariantTheme{
		Theme:   theme.DefaultTheme(),
		variant: variant,
		scale:   scale,
	})
	if persist {
		application.Preferences().SetString(appearancePreferenceKey, string(mode))
	}
}

func (w *Window) isDark() bool {
	return w != nil && w.appearance == appearanceDark
}

func (w *Window) applyMobileScaleBoost(canvasSize fyne.Size) {
	if !w.isMobile || w.application == nil || canvasSize.Width <= 0 || canvasSize.Height <= 0 {
		return
	}
	portraitW := canvasSize.Width
	if canvasSize.Height < portraitW {
		portraitW = canvasSize.Height
	}
	boost := computeMobileScaleBoost(portraitW)
	diff := boost - w.uiScale
	if diff < 0 {
		diff = -diff
	}
	if diff < 0.03 {
		return
	}
	w.uiScale = boost
	applyAppearanceWithScale(w.application, w.appearance, boost, false)
	w.refreshCustomThemeWidgets()
}

func (w *Window) refreshCustomThemeWidgets() {
	dark := w.isDark()
	if w.dotBackdrop != nil {
		w.dotBackdrop.SetDark(dark)
	}
	if w.contactsBackdrop != nil {
		w.contactsBackdrop.SetDark(dark)
	}
	if w.sidebarBg != nil {
		w.sidebarBg.FillColor = paletteFor(dark).surfaceBg
		w.sidebarBg.Refresh()
	}
	if w.signalPill != nil {
		w.signalPill.SetDark(dark)
	}
	if w.chatSignalPill != nil {
		w.chatSignalPill.SetDark(dark)
	}
	if w.brandDot != nil {
		w.brandDot.SetColor(paletteFor(dark).accent)
	}
	if w.sendButton != nil {
		w.sendButton.SetDark(dark)
	}
	if w.contactList != nil {
		w.refreshContactList()
	}
	if w.conversation != nil {
		w.refreshConversation()
	}
}

func (w *Window) toggleAppearance() {
	next := appearanceDark
	if w.appearance == appearanceDark {
		next = appearanceLight
	}
	scale := w.uiScale
	if scale <= 0 {
		scale = 1.0
	}
	applyAppearanceWithScale(w.application, next, scale, true)
	w.appearance = next
	if w.appearanceButton != nil {
		w.appearanceButton.SetIcon(themeToggleIcon(next == appearanceDark))
	}
	w.refreshCustomThemeWidgets()
}
