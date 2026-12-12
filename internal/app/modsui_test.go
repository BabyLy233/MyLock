package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/BabyLy233/mylock/internal/config"
	"github.com/BabyLy233/mylock/internal/gb"
)

// What is wrong outranks what there is to do: with both an error and an update
// waiting, the bar names the error, on a single line.
func TestTheStatusBarRanksAnErrorAboveAnUpdate(t *testing.T) {
	a := newApp()
	install, profile := fakeGame(t)
	addMod(t, profile, "599927", "yamato.vpk")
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
	tt := ui.NewTester(a.view, 1280, 800)
	tt.Frame()

	if !tt.HasText("有 1 个模组可以更新") {
		t.Fatalf("the bar does not report the update: %q", tt.Texts())
	}
	a.mu.Lock()
	a.launchErr = "Steam 没有回应"
	a.mu.Unlock()
	tt.Frame()

	if !tt.HasText("Steam 没有回应") {
		t.Errorf("the bar does not report the error: %q", tt.Texts())
	}
	if tt.HasText("有 1 个模组可以更新") {
		t.Errorf("the update is reported beside an error: %q", tt.Texts())
	}
}
