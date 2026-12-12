package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/BabyLy233/mylock/internal/config"
	"github.com/BabyLy233/mylock/internal/gb"
)

// gridCardApp is a mods page with one mod that has every action a grid card
// can offer: an update, a store page, and the switch between them.
func gridCardApp(t *testing.T, width int, grid bool) ui.Tester {
	t.Helper()
	a := newApp()
	install, profile := fakeGame(t)
	addMod(t, profile, "599927", "yamato.vpk")
	if grid {
		a.modsLayout = modsLayoutGrid
	}
	a.library = map[string]config.ModInfo{
		"599927": {Name: "Yamato Cyber", Category: "Skins", Subcategory: "Yamato"},
	}
	a.updates = map[string]gb.UpdateSnapshot{
		"599927": {
			Updated: time.Now().Add(24 * time.Hour),
			Files:   []gb.File{{ID: 1, Name: "yamato.zip", Added: time.Now().Add(24 * time.Hour)}},
		},
	}
	mods, err := profile.Read()
	if err != nil {
		t.Fatal(err)
	}
	a.install, a.mods = install, mods
	tt := ui.NewTester(a.view, width, 900)
	tt.Frame()
	tt.Frame()
	return *tt
}

func findRect(t *testing.T, tt *ui.Tester, label string) ui.Rect {
	t.Helper()
	r, ok := tt.Find(label)
	if !ok {
		t.Fatalf("%q is not shown: %q", label, tt.Texts())
	}
	if r.W <= 0 || r.H <= 0 {
		t.Fatalf("%q has no visible size: %+v", label, r)
	}
	return r
}

// At its narrowest a grid card must hold switch, 更新, 商店 and 更多 on one
// line inside its own edges: the grid shares the window's width among as many
// columns as fit the minimum, so a too-narrow minimum spills the last button
// at every window size, maximized included.
func TestAGridCardAtItsNarrowestHoldsAllFourActions(t *testing.T) {
	for _, width := range []int{800, 1280, 1920, 2560} {
		tt := gridCardApp(t, width, true)

		name := findRect(t, &tt, "Yamato Cyber")
		// The card's text starts at its left padding; the picture row above
		// the name spans the card's inner width.
		cardLeft := name.X
		actions := []struct {
			label string
			rect  ui.Rect
		}{
			{"启用 599927", findRect(t, &tt, "启用 599927")},
			{"更新 599927", findRect(t, &tt, "更新 599927")},
			{"在商店中查看 Yamato Cyber", findRect(t, &tt, "在商店中查看 Yamato Cyber")},
			{"更多操作 Yamato Cyber", findRect(t, &tt, "更多操作 Yamato Cyber")},
		}
		// All four on one line: their vertical centers line up (the switch
		// is shorter than the buttons, so the row centers it).
		center := func(r ui.Rect) float32 { return r.Y + r.H/2 }
		cy := center(actions[0].rect)
		for _, act := range actions[1:] {
			if center(act.rect) != cy {
				t.Errorf("w=%d: %q is centered at y=%.1f, the others at y=%.1f: it wrapped",
					width, act.label, center(act.rect), cy)
			}
		}
		// Inside the card: the switch starts at the card's left padding,
		// where the name starts, and 更多 must end at least that same
		// padding before the card's right edge. The card is at least
		// modCardMinWidth wide (the grid shares the window among as many
		// columns as fit that minimum), and the name never runs past the
		// card's inner width, so 更多 ending within minWidth-10 of the
		// card's left edge is inside the card at every window size.
		first := actions[0].rect
		last := actions[len(actions)-1].rect
		if first.X != cardLeft {
			t.Errorf("w=%d: the switch starts at %.1f, the card's text at %.1f", width, first.X, cardLeft)
		}
		if over := last.X + last.W - cardLeft; over > modCardMinWidth-10 {
			t.Errorf("w=%d: 更多 ends %.1f from the card's left edge, past its %d minimum width minus padding: it spills",
				width, over, modCardMinWidth)
		}
		// However wide the platform's font draws them, the four together plus
		// the card's padding have to fit inside the narrowest card the grid
		// will make: that is the property, not one platform's pixel count.
		// The floor is the narrower measurement, which says nothing was
		// squeezed onto two lines or collapsed.
		if inner := last.X + last.W - first.X; inner+20 > modCardMinWidth {
			t.Errorf("w=%d: the four actions take %.1f DIPs, past what a %d wide card holds",
				width, inner, modCardMinWidth)
		} else if inner < 238 {
			t.Errorf("w=%d: the four actions take only %.1f DIPs, squeezed below their measured width", width, inner)
		}
		checkbox := findRect(t, &tt, "选择 Yamato Cyber")
		if checkbox.Y >= first.Y {
			t.Errorf("w=%d: the checkbox (y=%.1f) is not on the cover above the actions (y=%.1f)", width, checkbox.Y, first.Y)
		}
		// It sits over the cover, right-aligned, and above the name: the
		// action row owns the card's full width again.
		if checkbox.Y >= name.Y {
			t.Errorf("w=%d: the checkbox (y=%.1f) is below the name (y=%.1f), not on the cover", width, checkbox.Y, name.Y)
		}
		if checkbox.X < cardLeft || checkbox.X+checkbox.W > float32(width) {
			t.Errorf("w=%d: the checkbox at x=%.1f..%.1f is outside the card's %.1f..%d span",
				width, checkbox.X, checkbox.X+checkbox.W, cardLeft, width)
		}
		// The card's whole content stands inside its fixed height: the action
		// row is the last thing on it, and it ends where the card does.
		if grew := last.Y + last.H - name.Y; grew > modCardHeight {
			t.Errorf("w=%d: the card's content runs %.1f past its top, its height is %d",
				width, grew, modCardHeight)
		}
		// The cover is the height the picture is fetched for: the name starts
		// one gap below it, and the checkbox sits four into it from the top.
		// Layout rounds to whole pixels, and a platform's text metrics shift
		// the line boxes a little, so the sum is allowed a few pixels.
		if cover := name.Y - checkbox.Y + 4; cover < float32(modCardPicture.H)-6 || cover > float32(modCardPicture.H)+6 {
			t.Errorf("w=%d: the cover is %.0f tall, want the %d the picture is fetched for",
				width, cover, modCardPicture.H)
		}
	}
}

// The list layout's action cluster wraps at a narrow window instead of
// running past the row: every control keeps a real size inside the window.
func TestAListRowsActionsStayInsideANarrowWindow(t *testing.T) {
	for _, width := range []int{700, 900, 1280} {
		tt := gridCardApp(t, width, false)

		for _, label := range []string{
			"选择 Yamato Cyber", "启用 599927", "更新 599927", "选择 599927 的文件",
			"指定 599927 的角色", "在商店中查看 Yamato Cyber", "删除 599927",
		} {
			r := findRect(t, &tt, label)
			if r.X+r.W > float32(width) {
				t.Errorf("w=%d: %q ends at %.1f, past the window", width, label, r.X+r.W)
			}
		}
	}
}
