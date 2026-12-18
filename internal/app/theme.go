package app

import "github.com/egoist/mygo/ui"

// The app's own palettes are modern cool neutrals with a single blue accent.
// They build on Mygo's themes so every built-in widget (buttons, inputs,
// switches, progress bars, focus rings, scrollbars) keeps its behavior while
// taking the app's look.
//
// Keeping the surfaces neutral and the accent rare is what makes the hierarchy
// read: page background < surface < raised surface, with accent only on the one
// action that matters and on the selected item.

func lightTheme() *ui.Theme {
	t := ui.LightTheme()
	t.Background = ui.Hex("#f5f6f8")
	t.Surface = ui.Hex("#ffffff")
	t.SurfaceHover = ui.Hex("#f0f2f6")
	t.SurfacePressed = ui.Hex("#e6eaf0")
	t.Border = ui.Hex("#e2e5eb")
	t.Text = ui.Hex("#111827")
	t.TextMuted = ui.Hex("#667085")
	t.Accent = ui.Hex("#2563eb")
	t.AccentHover = ui.Hex("#1d4ed8")
	t.AccentPressed = ui.Hex("#1e40af")
	t.AccentText = ui.Hex("#ffffff")
	t.Danger = ui.Hex("#dc2626")
	t.Warning = ui.Hex("#d97706")
	t.Success = ui.Hex("#16a34a")
	t.Selection = ui.RGBA(37, 99, 235, 0.22)
	t.Focus = ui.RGBA(37, 99, 235, 0.55)
	t.Scrollbar = ui.RGBA(15, 23, 42, 0.24)
	t.Radius = 8
	return t
}

func darkTheme() *ui.Theme {
	t := ui.DarkTheme()
	t.Background = ui.Hex("#0b0f16")
	t.Surface = ui.Hex("#131a24")
	t.SurfaceHover = ui.Hex("#1b2431")
	t.SurfacePressed = ui.Hex("#243041")
	t.Border = ui.Hex("#273143")
	t.Text = ui.Hex("#f3f5f9")
	t.TextMuted = ui.Hex("#95a1b5")
	t.Accent = ui.Hex("#4f8cff")
	t.AccentHover = ui.Hex("#6ba0ff")
	t.AccentPressed = ui.Hex("#2f6fe0")
	t.AccentText = ui.Hex("#ffffff")
	t.Danger = ui.Hex("#f87171")
	t.Warning = ui.Hex("#fbbf24")
	t.Success = ui.Hex("#4ade80")
	t.Selection = ui.RGBA(79, 140, 255, 0.35)
	t.Focus = ui.RGBA(107, 160, 255, 0.65)
	t.Scrollbar = ui.RGBA(255, 255, 255, 0.28)
	t.Radius = 8
	return t
}

// shadowColor is the color of the app's resting and raised shadows: dark and
// soft in the light theme, deeper in the dark theme where surfaces separate
// with a lighter border as well.
func shadowColor(t *ui.Theme) ui.Color {
	if t.Dark {
		return ui.RGBA(0, 0, 0, 0.38)
	}
	return ui.RGBA(15, 23, 42, 0.07)
}

// accentSoft is the faint accent tint used behind selected items, icons and
// status pills.
func accentSoft(t *ui.Theme) ui.Color {
	return t.Accent.Mix(t.Surface, 0.88)
}

// modalShadowColor is the deeper shadow of panels floating over the window.
func modalShadowColor(t *ui.Theme) ui.Color {
	if t.Dark {
		return ui.RGBA(0, 0, 0, 0.55)
	}
	return ui.RGBA(15, 23, 42, 0.18)
}
