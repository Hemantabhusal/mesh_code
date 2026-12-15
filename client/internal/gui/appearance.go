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

// fixedVariantTheme keeps the standard Fyne theme while overriding only its
// light/dark color variant, plus a restrained premium palette: deep
// charcoal surfaces with a single teal accent in dark mode, and soft
// off-white surfaces with a deep-teal accent in light mode. Everything else
// (fonts, padding, icons) stays the platform default.
type fixedVariantTheme struct {
	fyne.Theme
	variant fyne.ThemeVariant
}

func premiumColor(name fyne.ThemeColorName, dark bool) (color.Color, bool) {
	if dark {
		switch name {
		case theme.ColorNameBackground:
			return color.NRGBA{R: 11, G: 15, B: 20, A: 255}, true
		case theme.ColorNameForeground:
			return color.NRGBA{R: 244, G: 246, B: 249, A: 255}, true
		case theme.ColorNamePlaceHolder:
			return color.NRGBA{R: 132, G: 148, B: 167, A: 255}, true
		case theme.ColorNameDisabled:
			// Secondary text (also used for disabled controls) must stay
			// readable on the charcoal background — the Fyne default is
			// near-black and effectively hides low-importance labels.
			return color.NRGBA{R: 138, G: 151, B: 165, A: 255}, true
		case theme.ColorNamePrimary, theme.ColorNameFocus, theme.ColorNameHyperlink:
			return color.NRGBA{R: 45, G: 212, B: 191, A: 255}, true
		case theme.ColorNameSelection:
			return color.NRGBA{R: 15, G: 61, B: 58, A: 255}, true
		case theme.ColorNameButton:
			return color.NRGBA{R: 21, G: 28, B: 38, A: 255}, true
		case theme.ColorNameDisabledButton:
			return color.NRGBA{R: 26, G: 34, B: 46, A: 255}, true
		case theme.ColorNameInputBackground:
			return color.NRGBA{R: 18, G: 25, B: 34, A: 255}, true
		case theme.ColorNameInputBorder:
			return color.NRGBA{R: 38, G: 50, B: 66, A: 255}, true
		case theme.ColorNameSeparator:
			return color.NRGBA{R: 31, G: 41, B: 55, A: 255}, true
		case theme.ColorNameOverlayBackground:
			return color.NRGBA{R: 19, G: 26, B: 36, A: 255}, true
		case theme.ColorNameMenuBackground:
			return color.NRGBA{R: 19, G: 26, B: 36, A: 255}, true
		case theme.ColorNameSuccess:
			return color.NRGBA{R: 52, G: 211, B: 153, A: 255}, true
		case theme.ColorNameWarning:
			return color.NRGBA{R: 251, G: 191, B: 36, A: 255}, true
		case theme.ColorNameError:
			return color.NRGBA{R: 248, G: 113, B: 113, A: 255}, true
		}
		return nil, false
	}
	switch name {
	case theme.ColorNameBackground:
		return color.NRGBA{R: 246, G: 247, B: 249, A: 255}, true
	case theme.ColorNameForeground:
		return color.NRGBA{R: 16, G: 24, B: 40, A: 255}, true
	case theme.ColorNamePlaceHolder:
		return color.NRGBA{R: 102, G: 112, B: 133, A: 255}, true
	case theme.ColorNameDisabled:
		// Secondary text must remain readable on the off-white background;
		// the Fyne default light disabled colour is almost white.
		return color.NRGBA{R: 91, G: 107, B: 127, A: 255}, true
	case theme.ColorNamePrimary, theme.ColorNameFocus, theme.ColorNameHyperlink:
		return color.NRGBA{R: 15, G: 118, B: 110, A: 255}, true
	case theme.ColorNameSelection:
		return color.NRGBA{R: 217, G: 245, B: 240, A: 255}, true
	case theme.ColorNameButton:
		return color.NRGBA{R: 255, G: 255, B: 255, A: 255}, true
	case theme.ColorNameDisabledButton:
		return color.NRGBA{R: 234, G: 236, B: 240, A: 255}, true
	case theme.ColorNameInputBackground:
		return color.NRGBA{R: 255, G: 255, B: 255, A: 255}, true
	case theme.ColorNameInputBorder:
		return color.NRGBA{R: 208, G: 213, B: 221, A: 255}, true
	case theme.ColorNameSeparator:
		return color.NRGBA{R: 228, G: 231, B: 236, A: 255}, true
	case theme.ColorNameOverlayBackground:
		return color.NRGBA{R: 255, G: 255, B: 255, A: 255}, true
	case theme.ColorNameMenuBackground:
		return color.NRGBA{R: 255, G: 255, B: 255, A: 255}, true
	case theme.ColorNameSuccess:
		return color.NRGBA{R: 6, G: 118, B: 71, A: 255}, true
	case theme.ColorNameWarning:
		return color.NRGBA{R: 181, G: 71, B: 8, A: 255}, true
	case theme.ColorNameError:
		return color.NRGBA{R: 217, G: 45, B: 32, A: 255}, true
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

// Size gives the whole app a slightly airier, more deliberate rhythm than
// the Fyne defaults without touching fonts or widget behaviour.
func (t *fixedVariantTheme) Size(name fyne.ThemeSizeName) float32 {
	switch name {
	case theme.SizeNamePadding:
		return 6
	case theme.SizeNameInnerPadding:
		return 10
	case theme.SizeNameLineSpacing:
		return 6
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
	if application.Settings().ThemeVariant() == theme.VariantDark {
		return appearanceDark
	}
	return appearanceLight
}

func applyAppearance(application fyne.App, mode appearanceMode, persist bool) {
	if application == nil {
		return
	}
	variant := theme.VariantLight
	if mode == appearanceDark {
		variant = theme.VariantDark
	}
	application.Settings().SetTheme(&fixedVariantTheme{
		Theme:   theme.DefaultTheme(),
		variant: variant,
	})
	if persist {
		application.Preferences().SetString(appearancePreferenceKey, string(mode))
	}
}

func (w *Window) toggleAppearance() {
	next := appearanceDark
	if w.appearance == appearanceDark {
		next = appearanceLight
	}
	applyAppearance(w.application, next, true)
	w.appearance = next
	// Message bubbles use canvas colors resolved at creation time.
	if w.conversation != nil {
		w.refreshConversation()
	}
}
