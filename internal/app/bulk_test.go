package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/BabyLy233/mylock/internal/addons"
	"github.com/BabyLy233/mylock/internal/config"
)

// bulkApp is a mods page with three plain mods, the first two enabled.
func bulkApp(t *testing.T) (*app, *testUI, addons.Profile) {
	t.Helper()
	a, install, profile, _ := profileApp(t)
	addMod(t, profile, "111", "a.vpk")
	addMod(t, profile, "222", "b.vpk")
	addMod(t, profile, "333", "c.vpk")
	for _, id := range []string{"111", "222"} {
		if err := profile.SetEnabled(id, true); err != nil {
			t.Fatal(err)
		}
	}
	a.readMods(t, profile)
	return a, show(t, a, install, profile), profile
}

// 全部停用 asks first, naming how many, and confirming turns every enabled
// mod off in the same batch path as the selection's 停用.
func TestDisableAllAsksAndTurnsOffEveryEnabledMod(t *testing.T) {
	a, tt, profile := bulkApp(t)

	if err := tt.Click("全部停用模组"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("将停用 2 个模组？") {
		t.Fatalf("the confirmation does not name the count: %q", tt.Texts())
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !enabled(a, "111") || !enabled(a, "222") {
		t.Fatalf("canceling turned mods off anyway: %+v", a.installed().list)
	}

	if err := tt.Click("全部停用模组"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("全部停用"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "disable all to finish", func() bool { return !a.installed().reading })

	if enabled(a, "111") || enabled(a, "222") || enabled(a, "333") {
		t.Errorf("not every enabled mod is off: %+v", a.installed().list)
	}
	mods, err := profile.Read()
	if err != nil {
		t.Fatal(err)
	}
	for _, mod := range mods {
		if mod.Enabled {
			t.Errorf("mod %s reads enabled from disk after 全部停用", mod.ID)
		}
	}
	if tt.HasText("全部停用") {
		// The page button is gone once nothing is on; the dialog is closed.
		tt.Frame()
		if tt.HasText("将停用") {
			t.Errorf("the confirmation is still open: %q", tt.Texts())
		}
	}
}

// In selection mode a click anywhere on the row toggles its check, and
// leaving the mode clears the checks.
func TestSelectionModeTogglesByClickingTheRow(t *testing.T) {
	a, tt, _ := bulkApp(t)
	tt.Frame()

	if err := tt.Click("选择模组"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.modsSelecting {
		t.Fatal("the 选择 button did not enter selection mode")
	}
	r, ok := tt.Find("111")
	if !ok {
		t.Fatalf("mod 111 is not shown: %q", tt.Texts())
	}
	tt.ClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	tt.Frame()
	if !a.modSelected("111") {
		t.Errorf("clicking the row body did not check the mod")
	}
	tt.ClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	tt.Frame()
	if a.modSelected("111") {
		t.Errorf("clicking the row body again did not uncheck the mod")
	}
	// While selecting, the mod's own switch is stood down: clicking it
	// toggles the check, not the mod.
	sw, ok := tt.Find("启用 111")
	if !ok {
		t.Fatalf("the switch is not shown: %q", tt.Texts())
	}
	tt.ClickAt(ui.Point{X: sw.X + sw.W/2, Y: sw.Y + sw.H/2})
	tt.Frame()
	if a.installed().err != "" {
		t.Errorf("clicking the stood-down switch reported %q", a.installed().err)
	}
	if enabled(a, "111") != true {
		t.Errorf("the stood-down switch flipped the mod: %+v", a.installed().list)
	}
	if !a.modSelected("111") {
		t.Errorf("clicking the stood-down switch did not toggle the check")
	}

	if err := tt.Click("取消选择"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.modsSelecting {
		t.Error("取消 did not leave selection mode")
	}
	if a.modSelected("111") {
		t.Error("leaving selection mode kept the checks")
	}
}

// The search and 只看已启用 stack, matching name, author and hero locally;
// filtering never unchecks a mod it merely hides.
func TestSearchAndEnabledOnlyFilterTogether(t *testing.T) {
	a, install, profile, _ := profileApp(t)
	addMod(t, profile, "1", "a.vpk")
	addMod(t, profile, "2", "b.vpk")
	addMod(t, profile, "3", "c.vpk")
	if err := profile.SetEnabled("1", true); err != nil {
		t.Fatal(err)
	}
	a.library = map[string]config.ModInfo{
		"1": {Name: "Yamato Cyber", Author: "Alice", Category: "Skins", Subcategory: "Yamato"},
		"2": {Name: "Yamato Voice", Author: "Bob", Category: "Audio"},
		"3": {Name: "Other Skin", Author: "Carol", Category: "Skins", Subcategory: "Vindicta"},
	}
	a.readMods(t, profile)
	tt := show(t, a, install, profile)

	a.setModSelected("2", true)
	a.modsQuery = "alice"
	a.modsEnabledOnly = true
	a.invalidate()
	tt.Frame()

	if !tt.HasText("Yamato Cyber") {
		t.Errorf("the enabled mod matching the author is hidden: %q", tt.Texts())
	}
	if tt.HasText("Yamato Voice") || tt.HasText("Other Skin") {
		t.Errorf("a filtered-out mod is still shown: %q", tt.Texts())
	}
	if !a.modSelected("2") {
		t.Error("filtering dropped the hidden mod's check")
	}

	// With the enabled filter off, the name still matches on its own.
	a.modsEnabledOnly = false
	a.modsQuery = "yamato"
	a.invalidate()
	tt.Frame()
	if !tt.HasText("Yamato Cyber") || !tt.HasText("Yamato Voice") {
		t.Errorf("name matching stopped working: %q", tt.Texts())
	}
	if tt.HasText("Other Skin") {
		t.Errorf("an unrelated mod matched the hero search: %q", tt.Texts())
	}
}

// A batch after filtering touches exactly the selected mods -- a hidden
// unselected mod is left alone.
func TestBatchAfterFilteringTouchesOnlyTheSelected(t *testing.T) {
	a, tt, _ := bulkApp(t)
	a.setModSelected("111", true)
	a.setModSelected("222", true)
	a.modsQuery = "333"
	a.invalidate()
	tt.Frame()
	if !tt.HasText("已选 2 个") {
		t.Fatalf("the batch bar lost the hidden selection: %q", tt.Texts())
	}

	if err := tt.Click("停用所选模组"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the batch switch to finish", func() bool { return !a.installed().reading })

	if enabled(a, "111") || enabled(a, "222") {
		t.Errorf("a selected mod stayed on: %+v", a.installed().list)
	}
	if enabled(a, "333") {
		t.Error("the hidden unselected mod was touched")
	}
}

// bulkSkinApp is a mods page with two Yamato skins and a third mod, the third
// not a skin at all. The skins start disabled unless on enables one.
func bulkSkinApp(t *testing.T, on int) (*app, *testUI, addons.Profile) {
	t.Helper()
	a, install, profile, _ := profileApp(t)
	addMod(t, profile, "1", "a.vpk")
	addMod(t, profile, "2", "b.vpk")
	addMod(t, profile, "3", "c.vpk")
	a.library = map[string]config.ModInfo{
		"1": {Name: "First", Category: "Skins", Subcategory: "Yamato"},
		"2": {Name: "Second", Category: "Skins", Subcategory: "Yamato"},
		"3": {Name: "Other", Category: "Audio"},
	}
	if on == 1 {
		if err := profile.SetEnabled("1", true); err != nil {
			t.Fatal(err)
		}
	}
	a.readMods(t, profile)
	return a, show(t, a, install, profile), profile
}

// Enabling a skin whose hero is already wearing one is turned away whole: the
// dialog lists the conflict, and neither files nor manifest move.
func TestBulkEnableConflictingWithAnEnabledSkinIsTurnedAway(t *testing.T) {
	a, tt, profile := bulkSkinApp(t, 1)
	manifest, err := os.ReadFile(profile.ManifestPath())
	if err != nil {
		t.Fatal(err)
	}

	if err := tt.Click("选择 Second"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("启用所选模组"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the refused batch to finish", func() bool {
		a.mu.Lock()
		defer a.mu.Unlock()
		return !a.reading && a.bulkConflict != ""
	})
	tt.Frame()

	if !tt.HasText("皮肤冲突，批量启用没有执行") {
		t.Errorf("no conflict dialog was shown: %q", tt.Texts())
	}
	for _, want := range []string{"Yamato", "First", "Second"} {
		if !tt.HasText(want) {
			t.Errorf("the conflict does not name %q: %q", want, tt.Texts())
		}
	}
	if !enabled(a, "1") || enabled(a, "2") {
		t.Errorf("the enabled skin was swapped out whoever asked: %+v", a.installed().list)
	}
	after, err := os.ReadFile(profile.ManifestPath())
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(manifest) {
		t.Errorf("the manifest changed although the batch was turned away:\nbefore %s\nafter %s", manifest, after)
	}
	if _, err := os.Stat(filepath.Join(profile.Dir, "2_b.vpk")); err != nil {
		t.Errorf("the refused skin's file moved: %v", err)
	}
	// The selection survives the refusal, so the user can uncheck and retry.
	if !a.modSelected("2") {
		t.Error("the selection was dropped when the batch was turned away")
	}
}

// Two of the same hero's skins in one selection conflict with each other even
// when neither is on yet.
func TestBulkEnableOfTwoSkinsOfOneHeroIsTurnedAway(t *testing.T) {
	a, tt, _ := bulkSkinApp(t, 0)

	if err := tt.Click("选择 First"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("选择 Second"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("启用所选模组"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the refused batch to finish", func() bool {
		a.mu.Lock()
		defer a.mu.Unlock()
		return !a.reading && a.bulkConflict != ""
	})

	if enabled(a, "1") || enabled(a, "2") {
		t.Errorf("the conflicting batch enabled something: %+v", a.installed().list)
	}
}

// With several skins per hero allowed, the same selection goes through.
func TestBulkEnableOfTwoSkinsOfOneHeroWhenAllowed(t *testing.T) {
	a, tt, _ := bulkSkinApp(t, 0)
	a.allowMultipleSkins = true

	if err := tt.Click("选择 First"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("选择 Second"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("启用所选模组"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the batch enable to finish", func() bool { return !a.installed().reading })
	tt.Frame()

	if !enabled(a, "1") || !enabled(a, "2") {
		t.Errorf("allowing several skins did not let both on: %+v", a.installed().list)
	}
	if tt.HasText("皮肤冲突，批量启用没有执行") {
		t.Errorf("a conflict was reported although several skins are allowed: %q", tt.Texts())
	}
}

// While the global switch is off, a batch still changes the manifest and the
// files; it just must not write the mod paths back.
func TestBulkSwitchWhileModsAreOffDoesNotWriteThePaths(t *testing.T) {
	a, install, profile, _ := profileApp(t)
	addMod(t, profile, "111", "a.vpk")
	addMod(t, profile, "222", "b.vpk")
	if err := profile.SetEnabled("111", true); err != nil {
		t.Fatal(err)
	}
	a.readMods(t, profile)

	a.setModsEnabled(false)
	waitToggle(t, a)

	a.setEnabledMany([]string{"111", "222"}, false)
	waitFor(t, "the batch switch to finish", func() bool { return !a.installed().reading })

	if enabled(a, "111") || enabled(a, "222") {
		t.Errorf("the batch did not switch the mods while mods are off: %+v", a.installed().list)
	}
	info, err := install.ReadGameInfo()
	if err != nil {
		t.Fatal(err)
	}
	if info.ModPaths {
		t.Errorf("the batch wrote the mod paths back while switched off: %+v", info)
	}
}

// A batch asked for while the game runs is refused where it would happen,
// files untouched, whatever the page offered.
func TestBulkSwitchIsRefusedWhileTheGameRuns(t *testing.T) {
	a, _, profile, _ := profileApp(t)
	addMod(t, profile, "111", "a.vpk")
	a.readMods(t, profile)
	a.running = func() bool { return true }
	a.observeGame(true)

	a.setEnabledMany([]string{"111"}, true)
	waitFor(t, "the refused batch", func() bool {
		return !a.installed().reading && a.state().blocked != ""
	})

	if enabled(a, "111") {
		t.Errorf("the mod was enabled while the game was running: %+v", a.installed().list)
	}
	if _, err := os.Stat(filepath.Join(profile.Dir, "111_a.vpk")); err != nil {
		t.Errorf("the mod's files were taken while the game was running: %v", err)
	}
	if !strings.Contains(a.state().blocked, "游戏正在运行") {
		t.Errorf("the refusal does not say why: %q", a.state().blocked)
	}
}

// Ticking a mod's own checkbox starts selection mode, so the rest of the rows
// and cards can then be clicked to select them without going through the
// toolbar's 选择 button.
func TestCheckingAModStartsSelectionMode(t *testing.T) {
	a, tt, _ := bulkApp(t)
	tt.Frame()

	if err := tt.Click("选择 111"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.modsSelecting {
		t.Fatal("checking a mod did not enter selection mode")
	}
	if !a.modSelected("111") {
		t.Fatal("the clicked checkbox is not checked")
	}

	r, ok := tt.Find("222")
	if !ok {
		t.Fatalf("mod 222 is not shown: %q", tt.Texts())
	}
	tt.ClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	tt.Frame()
	if !a.modSelected("222") {
		t.Error("clicking the row body after ticking a checkbox did not check it")
	}
}
