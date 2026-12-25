package app

// The app's own palettes are modern cool neutrals with a single blue accent.
// They build on Mygo's themes so every built-in widget keeps its behavior while
// taking the app's look.

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func lightTheme() *ui.Theme {
	t := ui.LightTheme()
	t.Background = s.Hex("#f5f6f8")
	t.Surface = s.Hex("#ffffff")
	t.SurfaceHover = s.Hex("#f0f2f6")
	t.SurfacePressed = s.Hex("#e6eaf0")
	t.Border = s.Hex("#e2e5eb")
	t.Text = s.Hex("#111827")
	t.TextMuted = s.Hex("#667085")
	t.Accent = s.Hex("#2563eb")
	t.AccentHover = s.Hex("#1d4ed8")
	t.AccentPressed = s.Hex("#1e40af")
	t.AccentText = s.Hex("#ffffff")
	t.Danger = s.Hex("#dc2626")
	t.Warning = s.Hex("#d97706")
	t.Success = s.Hex("#16a34a")
	t.Selection = s.RGBA(37, 99, 235, 0.22)
	t.Focus = s.RGBA(37, 99, 235, 0.55)
	t.Scrollbar = s.RGBA(15, 23, 42, 0.24)
	t.Radius = 8
	return t
}

func darkTheme() *ui.Theme {
	t := ui.DarkTheme()
	t.Background = s.Hex("#0b0f16")
	t.Surface = s.Hex("#131a24")
	t.SurfaceHover = s.Hex("#1b2431")
	t.SurfacePressed = s.Hex("#243041")
	t.Border = s.Hex("#273143")
	t.Text = s.Hex("#f3f5f9")
	t.TextMuted = s.Hex("#95a1b5")
	t.Accent = s.Hex("#4f8cff")
	t.AccentHover = s.Hex("#6ba0ff")
	t.AccentPressed = s.Hex("#2f6fe0")
	t.AccentText = s.Hex("#ffffff")
	t.Danger = s.Hex("#f87171")
	t.Warning = s.Hex("#fbbf24")
	t.Success = s.Hex("#4ade80")
	t.Selection = s.RGBA(79, 140, 255, 0.35)
	t.Focus = s.RGBA(107, 160, 255, 0.65)
	t.Scrollbar = s.RGBA(255, 255, 255, 0.28)
	t.Radius = 8
	return t
}

// shadowColor is the color of the app's resting and raised shadows: dark and
// soft in the light theme, deeper in the dark theme where surfaces separate
// with a lighter border as well.
func shadowColor(t *ui.Theme) s.Color {
	if t.Dark {
		return s.RGBA(0, 0, 0, 0.38)
	}
	return s.RGBA(15, 23, 42, 0.07)
}

// accentSoft is the faint accent tint used behind selected items, icons and
// status pills.
func accentSoft(t *ui.Theme) s.Color {
	return t.Accent.Mix(t.Surface, 0.88)
}

// modalShadowColor is the deeper shadow of panels floating over the window.
func modalShadowColor(t *ui.Theme) s.Color {
	if t.Dark {
		return s.RGBA(0, 0, 0, 0.55)
	}
	return s.RGBA(15, 23, 42, 0.18)
}

var (
	appLightTheme = lightTheme()
	appDarkTheme  = darkTheme()
)
