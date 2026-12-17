package gui

import (
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

func TestRestoreAppearanceUsesSavedMode(t *testing.T) {
	application := test.NewApp()
	defer application.Quit()
	application.Preferences().SetString(appearancePreferenceKey, string(appearanceDark))

	mode := restoreAppearance(application)
	if mode != appearanceDark {
		t.Fatalf("restoreAppearance() = %q, want %q", mode, appearanceDark)
	}
	assertThemeColorMatchesVariant(t, application, theme.VariantDark)
}

func TestWindowToggleAppearanceSwitchesAndPersistsMode(t *testing.T) {
	application := test.NewApp()
	defer application.Quit()
	applyAppearance(application, appearanceLight, false)
	view := &Window{
		application:      application,
		appearance:       appearanceLight,
		appearanceButton: widget.NewButton("", nil),
	}

	view.toggleAppearance()
	if view.appearance != appearanceDark {
		t.Fatalf("appearance = %q, want %q", view.appearance, appearanceDark)
	}
	if got := application.Preferences().String(appearancePreferenceKey); got != string(appearanceDark) {
		t.Fatalf("saved appearance = %q, want %q", got, appearanceDark)
	}
	if view.appearanceButton.Text != "" {
		t.Fatalf("button text = %q, want icon-only button", view.appearanceButton.Text)
	}
	assertThemeColorMatchesVariant(t, application, theme.VariantDark)

	view.toggleAppearance()
	if view.appearance != appearanceLight || view.appearanceButton.Text != "" {
		t.Fatalf("second toggle = %q / button text %q", view.appearance, view.appearanceButton.Text)
	}
	assertThemeColorMatchesVariant(t, application, theme.VariantLight)
}

func TestComputeMobileScaleBoost(t *testing.T) {
	if got := computeMobileScaleBoost(360); got != 1.0 {
		t.Fatalf("boost(360) = %v, want 1.0 for normal 3x phone", got)
	}
	if got := computeMobileScaleBoost(400); got != 1.0 {
		t.Fatalf("boost(400) = %v, want 1.0", got)
	}
	if got := computeMobileScaleBoost(540); got < 1.25 || got > 1.35 {
		t.Fatalf("boost(540) = %v, want ~1.32 boost for Fyne 2.0x Android DPI cliff", got)
	}
}

func assertThemeColorMatchesVariant(
	t *testing.T,
	application fyne.App,
	want fyne.ThemeVariant,
) {
	t.Helper()
	got := application.Settings().Theme().Color(theme.ColorNameBackground, theme.VariantLight)
	expected, ok := premiumColor(theme.ColorNameBackground, want == theme.VariantDark)
	if !ok {
		t.Fatalf("no premium background defined for variant %v", want)
	}
	if got != expected {
		t.Fatalf("background color = %v, want premium %v", got, expected)
	}
	primary, ok := premiumColor(theme.ColorNamePrimary, want == theme.VariantDark)
	if !ok || application.Settings().Theme().Color(theme.ColorNamePrimary, theme.VariantLight) != primary {
		t.Fatalf("primary accent does not match premium palette for %v", want)
	}
	disabled, ok := premiumColor(theme.ColorNameDisabled, want == theme.VariantDark)
	if !ok || application.Settings().Theme().Color(theme.ColorNameDisabled, theme.VariantLight) != disabled {
		t.Fatalf("disabled/secondary color does not match premium palette for %v", want)
	}
	if disabled == theme.DefaultTheme().Color(theme.ColorNameDisabled, want) {
		t.Fatalf("disabled color for %v falls back to the near-invisible default", want)
	}
}
