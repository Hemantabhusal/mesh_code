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
// light/dark color variant.
type fixedVariantTheme struct {
	fyne.Theme
	variant fyne.ThemeVariant
}

func (t *fixedVariantTheme) Color(
	name fyne.ThemeColorName,
	_ fyne.ThemeVariant,
) color.Color {
	return t.Theme.Color(name, t.variant)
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
