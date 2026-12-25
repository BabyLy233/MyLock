package app

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// quickTransition animates color changes of hovered controls.
var quickTransition = ui.Animate(&ui.Transition{
	Colors:    true,
	Animation: ui.Animation{Duration: 120 * time.Millisecond, Ease: ui.EaseOut},
})

// cardTransition lifts and tints an interactive card on hover.
var cardTransition = ui.Animate(&ui.Transition{
	Colors:    true,
	Shadow:    true,
	Animation: ui.Animation{Duration: 160 * time.Millisecond, Ease: ui.EaseOut},
})

// panel returns a raised surface column.
func panel(t *ui.Theme) ui.Element {
	return ui.Column().Style(
		s.Background(t.Surface),
		s.BorderWidth(1),
		s.BorderColor(t.Border),
		s.Radius(14),
		s.Shadow(s.BoxShadow{X: 0, Y: 1, Blur: 2, Spread: 0, Color: shadowColor(t)}),
	)
}

// iconButton is a square icon-only button with an accessible name and tooltip.
func iconButton(icon func() *ui.SVG, label, tip string, onClick func()) ui.Element {
	b := ui.ButtonBase().Style(
		s.Width(30), s.Height(30), s.Radius(8),
		s.Align(s.Center), s.Justify(s.Center),
		s.Background(s.Transparent),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
		quickTransition,
	).Label(label)
	if tip != "" {
		b = b.Tooltip(tip)
	}
	b = b.OnClick(onClick)
	b.Children(func() {
		ui.Icon(icon()).Style(
			s.Width(16), s.Height(16),
			s.TextColor(s.Palette.TextMuted),
			s.GroupHover(s.TextColor(s.Palette.Text)),
		)
	})
	return b
}

// dangerIconButton is iconButton for a destructive action.
func dangerIconButton(icon func() *ui.SVG, label, tip string, onClick func()) ui.Element {
	c := ui.Current()
	t := ui.Untrack(c.Theme)
	b := ui.ButtonBase().Style(
		s.Width(30), s.Height(30), s.Radius(8),
		s.Align(s.Center), s.Justify(s.Center),
		s.Background(s.Transparent),
		s.Hover(s.Background(t.Danger.Mix(t.Surface, 0.88))),
		quickTransition,
	).Label(label)
	if tip != "" {
		b = b.Tooltip(tip)
	}
	b = b.OnClick(onClick)
	b.Children(func() {
		ui.Icon(icon()).Style(
			s.Width(16), s.Height(16),
			s.TextColor(s.Palette.TextMuted),
			s.GroupHover(s.TextColor(s.Palette.Danger)),
		)
	})
	return b
}

// actionIcon puts an icon before a button's label.
func actionIcon(icon func() *ui.SVG, label string) {
	ui.Icon(icon()).Style(s.Width(15), s.Height(15))
	ui.Text(label).Style(s.SingleLine(true))
}

// emptyState fills the room with a centered notice and optional action.
func emptyState(icon func() *ui.SVG, title, detail string, action func()) {
	c := ui.Current()
	t := ui.Untrack(c.Theme)
	ui.Column().Style(
		s.Width(s.Fill), s.Grow(1), s.Align(s.Center), s.Justify(s.Center),
		s.Gap(8), s.Padding(24),
	).Children(func() {
		if icon != nil {
			ui.Box().Style(
				s.Width(44), s.Height(44), s.Radius(12),
				s.Background(accentSoft(t)), s.Align(s.Center), s.Justify(s.Center),
			).Children(func() {
				ui.Icon(icon()).Style(s.Width(21), s.Height(21), s.TextColor(s.Palette.Accent))
			})
		}
		ui.Text(title).Style(s.FontSize(14), s.FontWeight(s.Bold), s.TextAlign(s.Center))
		if detail != "" {
			ui.Text(detail).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.TextAlign(s.Center), s.MaxWidth(520))
		}
		if action != nil {
			action()
		}
	})
}

// compactEmpty is the inline, left-aligned form of emptyState.
func compactEmpty(icon func() *ui.SVG, title, detail string) {
	c := ui.Current()
	t := ui.Untrack(c.Theme)
	ui.Row().Style(
		s.Width(s.Fill), s.Padding(14), s.Gap(10), s.Align(s.Center),
		s.Background(s.Palette.Background), s.BorderWidth(1),
		s.BorderColor(s.Palette.Border), s.Radius(12),
	).Children(func() {
		if icon != nil {
			ui.Box().Style(
				s.Width(32), s.Height(32), s.Radius(9),
				s.Background(accentSoft(t)), s.Align(s.Center),
				s.Justify(s.Center), s.NoShrink(true),
			).Children(func() {
				ui.Icon(icon()).Style(s.Width(16), s.Height(16), s.TextColor(s.Palette.Accent))
			})
		}
		ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
			ui.Text(title).Style(s.FontSize(13), s.FontWeight(s.Bold))
			if detail != "" {
				ui.Text(detail).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			}
		})
	})
}

// sectionPanel wraps a settings section in the shared raised panel.
func sectionPanel(title, description string, body func()) {
	c := ui.Current()
	t := ui.Untrack(c.Theme)
	panel(t).Style(s.Width(s.Fill), s.Padding(18), s.Gap(10)).Children(func() {
		ui.Text(title).Style(s.FontSize(15), s.FontWeight(s.Bold))
		if description != "" {
			ui.Text(description).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		}
		body()
	})
}

func dividerLine() {
	ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border))
}
