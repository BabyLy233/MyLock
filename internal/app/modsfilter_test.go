package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/BabyLy233/mylock/internal/config"
	"github.com/BabyLy233/mylock/internal/game"
	"github.com/BabyLy233/mylock/internal/gb"
)

// updatableApp is a mods page of three mods: one with an update, one without,
// and one that has an update but is switched off.
func updatableApp(t *testing.T) (*app, ui.Tester) {
	t.Helper()
	a, install, profile, _ := profileApp(t)
	for _, id := range []string{"1", "2", "3"} {
		addMod(t, profile, id, id+".vpk")
	}
	if err := profile.SetEnabled("1", true); err != nil {
		t.Fatal(err)
	}
	newer := installedAt.Add(48 * time.Hour)
	a.library = map[string]config.ModInfo{
		"1": {Name: "Yamato Cyber", Category: "Skins", Subcategory: "Yamato", Installed: installedAt, FileIDs: []int{11}},
		"2": {Name: "Quiet Mod", Category: "Gameplay", Installed: installedAt, FileIDs: []int{21}},
		"3": {Name: "Third Skin", Category: "Skins", Subcategory: "Yamato", Installed: installedAt, FileIDs: []int{31}},
	}
	a.updates = map[string]gb.UpdateSnapshot{
		"1": {Files: []gb.File{{ID: 11, Name: "one.zip", Added: newer}}},
		"3": {Files: []gb.File{{ID: 31, Name: "three.zip", Added: newer}}},
	}
	// The game is set up to load mods, so the status bar shows the count of
	// updates rather than a warning about detached paths.
	a.gameInfo = game.GameInfo{ModPaths: true}
	a.readMods(t, profile)
	return a, show(t, a, install, profile)
}

// 只看可更新 leaves only the mods the last check found an update for, in both
// layouts, and turning it off brings the rest back.
func TestOnlyUpdatableShowsTheModsWithUpdates(t *testing.T) {
	a, tt := updatableApp(t)

	if err := tt.Click("只看需要更新的模组"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.state().modsUpdatableOnly {
		t.Fatal("the checkbox did not turn the filter on")
	}
	for _, want := range []string{"Yamato Cyber", "Third Skin"} {
		if !tt.HasText(want) {
			t.Errorf("the filter hides %q, which has an update: %q", want, tt.Texts())
		}
	}
	if tt.HasText("Quiet Mod") {
		t.Errorf("the filter shows a mod with no update: %q", tt.Texts())
	}

	// The grid draws the same filtered list.
	a.modsLayout = modsLayoutGrid
	tt.Frame()
	if !tt.HasText("Yamato Cyber") || tt.HasText("Quiet Mod") {
		t.Errorf("the grid does not follow the filter: %q", tt.Texts())
	}

	a.modsLayout = ""
	if err := tt.Click("只看需要更新的模组"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("Quiet Mod") {
		t.Errorf("turning the filter off did not bring the rest back: %q", tt.Texts())
	}
}

// The three filters narrow together: an update on a mod the search does not
// match stays hidden, and so does one that is switched off.
func TestUpdatableFilterStacksWithTheOthers(t *testing.T) {
	a, tt := updatableApp(t)

	if err := tt.Click("只看需要更新的模组"); err != nil {
		t.Fatal(err)
	}
	a.modsQuery = "cyber"
	tt.Frame()
	if !tt.HasText("Yamato Cyber") || tt.HasText("Third Skin") || tt.HasText("Quiet Mod") {
		t.Fatalf("the search did not narrow the update filter: %q", tt.Texts())
	}

	// Only an enabled mod is left to find, which Yamato Cyber is.
	if err := tt.Click("只看已启用模组"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("Yamato Cyber") {
		t.Errorf("the enabled filter hid the only mod left: %q", tt.Texts())
	}
	if got := len(a.selectedMods()); got != 0 {
		t.Errorf("filtering changed the selection: %d mods selected", got)
	}

	// Updates there are, but the search hides all of them: the page says the
	// search is why, not that nothing needs updating.
	a.modsQuery = "nothing matches this"
	tt.Frame()
	if !tt.HasText("没有符合条件的模组") {
		t.Errorf("a search that hides known updates is reported as no updates: %q", tt.Texts())
	}
	if tt.HasText("没有需要更新的模组。") {
		t.Errorf("the page claims there are no updates while there are: %q", tt.Texts())
	}
}

// An empty update filter says which of the two things it means: that there is
// nothing to update, or that nothing has been checked yet.
func TestUpdatableFilterSaysWhyItIsEmpty(t *testing.T) {
	a, tt := updatableApp(t)
	a.updates = nil
	if err := tt.Click("只看需要更新的模组"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()

	if !tt.HasText("还没有检查过更新，先到「更多 → 检查更新」查一次。") {
		t.Errorf("an unchecked page does not say to check: %q", tt.Texts())
	}

	a.mu.Lock()
	a.checkedAt = time.Now()
	a.mu.Unlock()
	tt.Frame()
	if !tt.HasText("没有需要更新的模组。") {
		t.Errorf("a checked page without updates does not say so: %q", tt.Texts())
	}
	if tt.HasText("还没有检查过更新") {
		t.Errorf("a checked page still says it has not checked: %q", tt.Texts())
	}
}

// The status bar's count is the way into those mods: clicking it turns the
// filter on, and clicking it again turns it off.
func TestTheUpdateCountChipTogglesTheFilter(t *testing.T) {
	a, tt := updatableApp(t)
	tt.Frame()

	const count = "有 2 个模组可以更新"
	if !tt.HasText(count) {
		t.Fatalf("the bar does not count the updates: %q", tt.Texts())
	}
	if err := tt.Click(count); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.state().modsUpdatableOnly {
		t.Fatal("clicking the count did not turn the filter on")
	}
	if tt.HasText("Quiet Mod") {
		t.Errorf("the count's click did not hide the mods without updates: %q", tt.Texts())
	}

	if err := tt.Click(count); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.state().modsUpdatableOnly {
		t.Error("clicking the count again did not turn the filter off")
	}
}

// Starting the app clears the backup directories an interrupted update left in
// the profile, without anyone having to ask.
func TestStartupClearsLeftoverReplaceDirectories(t *testing.T) {
	a := newApp()
	path := settingsPath(t, a)
	install, profile := fakeGame(t)
	if err := (config.Config{GamePath: install.GamePath}).Save(path); err != nil {
		t.Fatal(err)
	}
	stale := filepath.Join(profile.Dir, ".replace-leftover")
	if err := os.MkdirAll(stale, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stale, "0"), []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	past := time.Now().Add(-3 * time.Hour)
	if err := os.Chtimes(stale, past, past); err != nil {
		t.Fatal(err)
	}
	// A backup young enough to belong to an update still running stays.
	fresh := filepath.Join(profile.Dir, ".replace-busy")
	if err := os.MkdirAll(fresh, 0o755); err != nil {
		t.Fatal(err)
	}

	startApp(t, a)
	waitForLook(t, a)
	waitFor(t, "the leftover to be cleared", func() bool {
		_, err := os.Stat(stale)
		return os.IsNotExist(err)
	})

	if _, err := os.Stat(fresh); err != nil {
		t.Errorf("the prune took a backup that could still be in use: %v", err)
	}
}
