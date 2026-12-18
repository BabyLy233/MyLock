package app

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// The motion shared by the app's own controls. Widgets animate their own
// states; these are for the panels, rows and cards built here.
var (
	// quickTransition animates the colors of a hovered icon button or chip.
	quickTransition = ui.ElementTransition{Colors: true, Duration: 120 * time.Millisecond}
	// cardTransition lifts and tints an interactive card on hover.
	cardTransition = ui.ElementTransition{Colors: true, Shadows: true, Duration: 160 * time.Millisecond}
)

// panel returns a column with the app's raised surface look: a surface fill,
// a hairline border and a soft resting shadow.
func panel(c *ui.Context, t *ui.Theme) ui.Element {
	return ui.Column(c).
		Background(t.Surface).Border(1, t.Border).Radius(14).
		Shadow(0, 1, 2, 0, shadowColor(t))
}

// iconButton is a square, borderless button whose only visible face is its
// icon. It keeps the accessible label and tooltip the text buttons it replaces
// carried, so a click and a screen reader can still name it; the hover and
// pressed states come from ButtonBase and the tint from the theme.
func iconButton(c *ui.Context, icon func() *ui.SVG, label, tip string, onClick func()) ui.Element {
	t := c.Theme()
	b := ui.ButtonBase(c).Size(30, 30).Radius(8).Center().
		Background(ui.Transparent).
		Label(label)
	if tip != "" {
		b = b.Tooltip(tip)
	}
	b = b.OnClick(onClick)
	hovered := b.Hovered()
	if hovered {
		b.Background(t.SurfaceHover)
	}
	b.Transition(quickTransition)
	b.Children(func() {
		color := t.TextMuted
		if hovered {
			color = t.Text
		}
		ui.Icon(c, icon()).Size(16, 16).TextColor(color)
	})
	return b
}

// dangerIconButton is iconButton for a destructive action: the icon and the
// hover tint turn red so that a click that cannot be undone reads as such
// before it is taken.
func dangerIconButton(c *ui.Context, icon func() *ui.SVG, label, tip string, onClick func()) ui.Element {
	t := c.Theme()
	b := ui.ButtonBase(c).Size(30, 30).Radius(8).Center().
		Background(ui.Transparent).
		Label(label)
	if tip != "" {
		b = b.Tooltip(tip)
	}
	b = b.OnClick(onClick)
	hovered := b.Hovered()
	if hovered {
		b.Background(t.Danger.Mix(t.Surface, 0.88))
	}
	b.Transition(quickTransition)
	b.Children(func() {
		color := t.TextMuted
		if hovered {
			color = t.Danger
		}
		ui.Icon(c, icon()).Size(16, 16).TextColor(color)
	})
	return b
}

// actionIcon puts an icon before a button's label, as ui.Button("") with its
// content built here. The callers that keep a text button add it through this
// so that icon and label are laid out with the button's own spacing.
func actionIcon(c *ui.Context, icon func() *ui.SVG, label string) {
	ui.Icon(c, icon()).Size(15, 15)
	ui.Text(c, label).SingleLine()
}

// emptyState fills the room it is given with a quiet centered notice: an icon
// in a soft accent tile, one sentence of what is missing, an optional detail
// line and an action. Every page uses it in place of a lone grey line, so the
// next step is always in sight.
func emptyState(c *ui.Context, icon func() *ui.SVG, title, detail string, action func()) {
	t := c.Theme()
	ui.Column(c).FillWidth().Grow(1).Center().AlignItems(ui.Center).Gap(8).Padding(24).
		Children(func() {
			if icon != nil {
				ui.Box(c).Size(44, 44).Radius(12).Background(accentSoft(t)).Center().
					Children(func() {
						ui.Icon(c, icon()).Size(21, 21).TextColor(t.Accent)
					})
			}
			ui.Text(c, title).FontSize(14).Bold().TextAlign(ui.Center)
			if detail != "" {
				ui.Text(c, detail).FontSize(12).TextColor(t.TextMuted).
					TextAlign(ui.Center).MaxWidth(520)
			}
			if action != nil {
				action()
			}
		})
}

// compactEmpty is the inline version of emptyState for a panel that sits among
// other content rather than taking a whole page: left aligned, no grow.
func compactEmpty(c *ui.Context, icon func() *ui.SVG, title, detail string) {
	t := c.Theme()
	ui.Row(c).FillWidth().Padding(14).Gap(10).AlignItems(ui.Center).
		Background(t.Background).Border(1, t.Border).Radius(12).
		Children(func() {
			if icon != nil {
				ui.Box(c).Size(32, 32).Radius(9).Background(accentSoft(t)).Center().Shrink(0).
					Children(func() {
						ui.Icon(c, icon()).Size(16, 16).TextColor(t.Accent)
					})
			}
			ui.Column(c).Grow(1).Gap(2).Children(func() {
				ui.Text(c, title).FontSize(13).Bold()
				if detail != "" {
					ui.Text(c, detail).FontSize(12).TextColor(t.TextMuted)
				}
			})
		})
}

// sectionPanel wraps a settings section in the shared raised panel with the
// same title/subtitle rhythm every page uses.
func sectionPanel(c *ui.Context, title, description string, body func()) {
	t := c.Theme()
	panel(c, t).FillWidth().Padding(18).Gap(10).Children(func() {
		ui.Text(c, title).FontSize(15).Bold()
		if description != "" {
			ui.Text(c, description).FontSize(12).TextColor(t.TextMuted)
		}
		body()
	})
}

// dividerLine is the hairline that separates blocks inside a panel.
func dividerLine(c *ui.Context) {
	t := c.Theme()
	ui.Box(c).FillWidth().Height(1).Background(t.Border)
}

// dialogPanel is the card every content-bearing Modal dialog sits in: a raised
// surface with generous padding, rounded corners and a modal shadow. The Modal
// itself only dims the window and centers what it is given; without this the
// content floats on the dimmed page.
func dialogPanel(c *ui.Context, width float32, fn func()) {
	t := c.Theme()
	ui.Column(c).Width(width).Padding(20).Gap(12).
		Background(t.Surface).Border(1, t.Border).Radius(16).
		Shadow(0, 18, 48, 0, modalShadowColor(t)).Children(fn)
}
