package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/BabyLy233/mylock/internal/config"
	"github.com/BabyLy233/mylock/internal/gb"
)

// updateFilesApp is a mods page with one installed mod of several files, and
// the update dialog open for it. The snapshot is what the check would have
// brought: the page's date and the files it offers.
func updateFilesApp(t *testing.T, info config.ModInfo, snapshot gb.UpdateSnapshot) (*app, ui.Tester) {
	t.Helper()
	a := newApp()
	install, profile := fakeGame(t)
	addMod(t, profile, "42", "skin.vpk")
	mods, err := profile.Read()
	if err != nil {
		t.Fatal(err)
	}
	a.install, a.mods = install, mods
	a.library = map[string]config.ModInfo{"42": info}
	a.updates = map[string]gb.UpdateSnapshot{"42": snapshot}
	a.openUpdateFiles("42", offeredFiles(snapshot.Files), info)
	tt := ui.NewTester(a.view, 1280, 800)
	tt.Frame()
	if !tt.HasText("选择更新文件") {
		t.Fatalf("the update dialog did not open: %q", tt.Texts())
	}
	return a, *tt
}

// When the author replaced the file the mod was installed from, the dialog
// says so and starts with the newest file, as a fresh install would.
func TestUpdateDialogSaysTheInstalledFilesWereReplaced(t *testing.T) {
	a, tt := updateFilesApp(t,
		config.ModInfo{Name: "Yamato skin", Installed: installedAt, FileIDs: []int{5}},
		gb.UpdateSnapshot{Files: []gb.File{
			{ID: 8, Name: "variant.zip", Added: installedAt.Add(48 * time.Hour)},
			{ID: 9, Name: "extra.zip", Added: installedAt.Add(72 * time.Hour)},
		}})

	if !tt.HasText("作者已替换你安装的文件，默认选中最新版本。") {
		t.Errorf("the dialog does not say the files were replaced: %q", tt.Texts())
	}
	if tt.HasText("本机安装于："+installedAt.Format("2006-01-02")) == false {
		t.Errorf("the dialog lost the install date with the replaced files: %q", tt.Texts())
	}
	picked := a.updateFilesState().picked
	if len(picked) != 1 || !picked[9] {
		t.Errorf("the dialog starts with %v, want only the newest file 9", picked)
	}
}

// An author who archived the installed file leaves the list without it: the
// block is then the only place the file is named, with a badge saying why.
func TestDialogNamesAnArchivedInstalledFile(t *testing.T) {
	_, tt := updateFilesApp(t,
		config.ModInfo{Name: "Yamato skin", Installed: installedAt, FileIDs: []int{9}},
		gb.UpdateSnapshot{Files: []gb.File{
			{ID: 8, Name: "variant.zip", Added: installedAt.Add(48 * time.Hour)},
			{ID: 9, Name: "yamato_old.zip", Added: installedAt.Add(time.Hour), Archived: true},
		}})

	if !tt.HasText("yamato_old.zip") {
		t.Fatalf("the installed archived file is not named: %q", tt.Texts())
	}
	if !tt.HasText("已归档") {
		t.Errorf("the archived file is not marked as archived: %q", tt.Texts())
	}
	// The list cannot offer it, so the archive is said once, by the badge.
	if got := countText(tt.Texts(), "已安装"); got != 0 {
		t.Errorf("已安装 is marked %d times for a file the list does not offer", got)
	}
}

// A recorded file the page no longer lists at all is named by its id: knowing
// it is gone is the answer the user came for.
func TestDialogNamesAnInstalledFileThePageNoLongerLists(t *testing.T) {
	_, tt := updateFilesApp(t,
		config.ModInfo{Name: "Yamato skin", Installed: installedAt, FileIDs: []int{99}},
		gb.UpdateSnapshot{Files: []gb.File{
			{ID: 7, Name: "base.zip", Added: installedAt.Add(time.Hour)},
			{ID: 8, Name: "variant.zip", Added: installedAt.Add(48 * time.Hour)},
		}})

	if !tt.HasText("该文件已从作者页面移除（#99）") {
		t.Errorf("the dialog does not name the removed file: %q", tt.Texts())
	}
}

// countText is how many of a view's texts are exactly s.
func countText(texts []string, s string) int {
	n := 0
	for _, text := range texts {
		if text == s {
			n++
		}
	}
	return n
}
