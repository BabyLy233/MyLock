package app

import (
	"strings"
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

// A card's update badge carries the date the version was published, and it
// stays inside the card: the year is left out while it is the current one.
func TestTheGridCardBadgeCarriesTheDate(t *testing.T) {
	a := newApp()
	install, profile := fakeGame(t)
	addMod(t, profile, "42", "skin.vpk")
	when := time.Now().Add(-24 * time.Hour)
	a.library = map[string]config.ModInfo{
		"42": {Name: "Yamato skin", Installed: installedAt, FileIDs: []int{7}},
	}
	a.updates = map[string]gb.UpdateSnapshot{
		"42": {Files: []gb.File{{ID: 7, Name: "skin.zip", Added: when}}},
	}
	a.modsLayout = modsLayoutGrid
	mods, err := profile.Read()
	if err != nil {
		t.Fatal(err)
	}
	a.install, a.mods = install, mods
	tt := ui.NewTester(a.view, 1280, 800)
	tt.Frame()

	badge := "可更新 · " + when.Format("01-02")
	if !tt.HasText(badge) {
		t.Fatalf("the card does not date the update: %q", tt.Texts())
	}
	if tt.HasText("可更新 · " + when.Format("2006-01-02")) {
		t.Errorf("the badge spells the year out in the current year: %q", tt.Texts())
	}
	rect := findRect(t, tt, badge)
	if rect.W > modCardMinWidth-20 {
		t.Errorf("the badge is %.0f wide, wider than the card's %d inner width", rect.W, modCardMinWidth-20)
	}
	name := findRect(t, tt, "Yamato skin")
	if rect.X < name.X || rect.X+rect.W > name.X+modCardMinWidth-20 {
		t.Errorf("the badge at x=%.0f..%.0f runs past the card's text column", rect.X, rect.X+rect.W)
	}
}

// The dialog says when the author last changed the mod and when this machine
// installed it, which is what says whether the installed copy is old.
func TestUpdateDialogShowsBothDates(t *testing.T) {
	_, tt := updateFilesApp(t,
		config.ModInfo{Name: "Yamato skin", Installed: installedAt, FileIDs: []int{7}},
		gb.UpdateSnapshot{
			Updated: installedAt.Add(9 * 24 * time.Hour),
			Files: []gb.File{
				{ID: 7, Name: "base.zip", Added: installedAt.Add(time.Hour)},
				{ID: 8, Name: "variant.zip", Added: installedAt.Add(48 * time.Hour)},
			},
		})

	for _, want := range []string{
		"作者最近更新：" + installedAt.Add(9*24*time.Hour).Format("2006-01-02"),
		"本机安装于：" + installedAt.Format("2006-01-02"),
	} {
		if !tt.HasText(want) {
			t.Errorf("the dialog does not show %q: %q", want, tt.Texts())
		}
	}
}

// Every file carries what the page says about it -- when it was uploaded, how
// many times it was taken -- and the one installed here is marked.
func TestUpdateDialogDescribesEachFile(t *testing.T) {
	_, tt := updateFilesApp(t,
		config.ModInfo{Name: "Yamato skin", Installed: installedAt, FileIDs: []int{7}},
		gb.UpdateSnapshot{Files: []gb.File{
			{ID: 7, Name: "base.zip", Added: installedAt.Add(time.Hour), Size: 1024, Downloads: 1234},
			{ID: 8, Name: "variant.zip", Added: installedAt.Add(48 * time.Hour), Size: 2048, Downloads: 5},
		}})

	for _, want := range []string{
		"上传于 " + installedAt.Add(time.Hour).Format("2006-01-02"),
		"1.0 KB",
		"1,234 次下载",
		"上传于 " + installedAt.Add(48*time.Hour).Format("2006-01-02"),
		"2.0 KB",
		"5 次下载",
	} {
		if !tt.HasText(want) {
			t.Errorf("the dialog does not show %q: %q", want, tt.Texts())
		}
	}
	if !tt.HasText("已安装") {
		t.Errorf("the installed file is not marked: %q", tt.Texts())
	}
	if got := countText(tt.Texts(), "已安装"); got != 1 {
		t.Errorf("已安装 is marked %d times, want only the one file installed", got)
	}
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

// The dialog's line for a file is the page's facts in the order a reader wants
// them, and the store page's own line is left alone.
func TestUpdateFileLine(t *testing.T) {
	day := installedAt
	file := gb.File{
		ID: 7, Name: "base.zip", Added: day, Size: 1024, Downloads: 12,
		Description: "高分辨率", Scan: "suspicious", Archived: true,
	}
	got := updateFileLine(file)
	for _, want := range []string{"上传于 2026-03-01", "1.0 KB", "12 次下载", "高分辨率", "扫描结果 suspicious", "旧版本"} {
		if !strings.Contains(got, want) {
			t.Errorf("updateFileLine = %q, want it to hold %q", got, want)
		}
	}
	// A clean scan is not worth a line of its own, as in the store.
	clean := gb.File{ID: 8, Name: "b.zip", Scan: "clean"}
	if strings.Contains(updateFileLine(clean), "扫描") {
		t.Errorf("updateFileLine of a clean file = %q, want no scan note", updateFileLine(clean))
	}
	// describeFile is the store's, and keeps its own wording.
	if store := describeFile(file); store != "旧版本 · 1.0 KB · 高分辨率 · 扫描结果 suspicious" {
		t.Errorf("describeFile = %q, the store's line changed", store)
	}
}

// When the installed file is still on offer, the block at the top names it and
// the list marks the same file, so the two agree on what this machine has.
func TestDialogNamesTheInstalledFileThatIsStillOffered(t *testing.T) {
	_, tt := updateFilesApp(t,
		config.ModInfo{Name: "Yamato skin", Installed: installedAt, FileIDs: []int{7}},
		gb.UpdateSnapshot{Files: []gb.File{
			{ID: 7, Name: "base.zip", Added: installedAt.Add(time.Hour), Size: 1024},
			{ID: 8, Name: "variant.zip", Added: installedAt.Add(48 * time.Hour)},
		}})

	if !tt.HasText("你当前安装的文件") {
		t.Fatalf("the dialog has no block for what is installed: %q", tt.Texts())
	}
	// Once in the block, once as the check box's label in the list.
	if got := countText(tt.Texts(), "base.zip"); got != 2 {
		t.Errorf("base.zip is named %d times, want the block and the list: %q", got, tt.Texts())
	}
	if !tt.HasText("已安装") {
		t.Errorf("the list does not mark the installed file: %q", tt.Texts())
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

// A mod with no recorded files says so rather than leaving the block blank.
func TestDialogSaysWhenNoInstalledFileIsRecorded(t *testing.T) {
	_, tt := updateFilesApp(t,
		config.ModInfo{Name: "Yamato skin", Installed: installedAt},
		gb.UpdateSnapshot{Files: []gb.File{
			{ID: 7, Name: "base.zip", Added: installedAt.Add(time.Hour)},
			{ID: 8, Name: "variant.zip", Added: installedAt.Add(48 * time.Hour)},
		}})

	if !tt.HasText("没有记录来源文件（可能是手动安装或旧版本安装）。") {
		t.Errorf("the dialog says nothing about an unrecorded install: %q", tt.Texts())
	}
}

// A mod installed from several files names every one of them, in the order
// they were recorded.
func TestDialogNamesEveryInstalledFile(t *testing.T) {
	_, tt := updateFilesApp(t,
		config.ModInfo{Name: "Yamato skin", Installed: installedAt, FileIDs: []int{9, 10}},
		gb.UpdateSnapshot{Files: []gb.File{
			{ID: 8, Name: "variant.zip", Added: installedAt.Add(48 * time.Hour)},
			{ID: 9, Name: "base.zip", Added: installedAt.Add(time.Hour), Archived: true},
			{ID: 10, Name: "effects.zip", Added: installedAt.Add(2 * time.Hour), Archived: true},
		}})

	for _, want := range []string{"base.zip", "effects.zip"} {
		if !tt.HasText(want) {
			t.Errorf("the dialog does not name the installed %q: %q", want, tt.Texts())
		}
	}
	if got := countText(tt.Texts(), "已归档"); got != 2 {
		t.Errorf("已归档 is marked %d times, want both installed files", got)
	}
}

// The block's own line leaves the archive mark to the badge beside the name,
// while the list's line keeps it.
func TestInstalledFileLineLeavesTheArchiveToTheBadge(t *testing.T) {
	file := gb.File{ID: 9, Name: "old.zip", Added: installedAt, Size: 1024, Archived: true}
	if got := installedFileLine(file); strings.Contains(got, "旧版本") {
		t.Errorf("installedFileLine = %q, want no archive note", got)
	}
	if got := updateFileLine(file); !strings.Contains(got, "旧版本") {
		t.Errorf("updateFileLine = %q, want the archive note", got)
	}
	if got := installedFileLine(file); !strings.Contains(got, "上传于 2026-03-01") {
		t.Errorf("installedFileLine = %q, want the upload date kept", got)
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
