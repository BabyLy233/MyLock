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

// At its narrowest a grid card must hold switch, 更新, 商店 and 更多 inside its
// own edges and inside the window: the grid shares the window's width among as
// many columns as fit the minimum, so a too-narrow minimum spills the last
// button at every window size, maximized included.
func TestAGridCardAtItsNarrowestHoldsAllFourActions(t *testing.T) {
	for _, width := range []int{800, 1280, 1920, 2560} {
		tt := gridCardApp(t, width, true)

		name := findRect(t, &tt, "Yamato Cyber")
		cardLeft := name.X
		for _, label := range []string{
			"启用 599927", "更新 599927",
			"在商店中查看 Yamato Cyber", "更多操作 Yamato Cyber",
		} {
			r := findRect(t, &tt, label)
			if r.X < 0 || r.X+r.W > float32(width) || r.Y+r.H > 900 {
				t.Errorf("w=%d: %q at %.1f..%.1f is outside the window", width, label, r.X, r.X+r.W)
			}
			if r.X+r.W-cardLeft > modCardMinWidth-10 {
				t.Errorf("w=%d: %q ends %.1f from the card's left edge, past its %d minimum width minus padding",
					width, label, r.X+r.W-cardLeft, modCardMinWidth)
			}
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
