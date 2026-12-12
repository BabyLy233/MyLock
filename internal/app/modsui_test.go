package app

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/BabyLy233/mylock/internal/config"
	"github.com/BabyLy233/mylock/internal/gb"
	"github.com/BabyLy233/mylock/internal/modcompat"
	"github.com/BabyLy233/mylock/internal/modhealth"
)

// statusApp is a mods page with one plain mod and nothing wrong with it.
func statusApp(t *testing.T) (*app, ui.Tester) {
	t.Helper()
	a, install, profile, _ := profileApp(t)
	addMod(t, profile, "111", "a.vpk")
	a.readMods(t, profile)
	return a, show(t, a, install, profile)
}

// The status bar is one fixed line: the same chips, and the same first row
// under them, whatever it is reporting. It is what keeps the list from moving
// under the pointer when a warning comes or goes.
func TestTheStatusBarIsOneFixedLine(t *testing.T) {
	a, tt := statusApp(t)
	tt.Frame()

	summary := "1 个模组 · 0 个已启用"
	measure := func() (ui.Rect, ui.Rect) {
		t.Helper()
		bar, ok := tt.Find(summary)
		if !ok {
			t.Fatalf("the status bar shows no summary: %q", tt.Texts())
		}
		row := findRect(t, &tt, "111")
		return bar, row
	}
	bar, row := measure()

	// The game running.
	a.observeGame(true)
	tt.Frame()
	bar2, row2 := measure()
	if bar2.Y != bar.Y || bar2.H != bar.H {
		t.Errorf("the bar moved to y=%.0f h=%.0f with the game running, from y=%.0f h=%.0f",
			bar2.Y, bar2.H, bar.Y, bar.H)
	}
	if row2.Y != row.Y {
		t.Errorf("the list moved to y=%.0f with the game running, from %.0f", row2.Y, row.Y)
	}
	if !tt.HasText("游戏正在运行") {
		t.Errorf("the bar does not say the game is running: %q", tt.Texts())
	}
	a.observeGame(false)
	tt.Frame()

	// A launch that failed.
	a.mu.Lock()
	a.launchErr = "无法启动游戏"
	a.mu.Unlock()
	tt.Frame()
	bar3, row3 := measure()
	if bar3.Y != bar.Y || bar3.H != bar.H {
		t.Errorf("the bar moved to y=%.0f h=%.0f with an error, from y=%.0f h=%.0f",
			bar3.Y, bar3.H, bar.Y, bar.H)
	}
	if row3.Y != row.Y {
		t.Errorf("the list moved to y=%.0f with an error, from %.0f", row3.Y, row.Y)
	}
	if !tt.HasText("无法启动游戏") {
		t.Errorf("the bar does not name the failure: %q", tt.Texts())
	}
}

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

// The title bar's dropdown switches profiles: the one under it is the one the
// page is about afterwards.
func TestTheProfileMenuSwitchesProfiles(t *testing.T) {
	a, install, def, _ := profileApp(t)
	folder := "profile_1_abcd_测试服"
	makeNamedProfile(t, install, folder, "test-mod")
	a.profiles = []config.Profile{{Folder: folder, Name: "测试服"}}
	tt := show(t, a, install, def)

	if !tt.HasText("配置档：默认配置") {
		t.Fatalf("the page does not name the profile in use: %q", tt.Texts())
	}
	chooseMenu(t, &tt, "切换配置档", "测试服")
	waitForProfileOp(t, a)
	tt.Frame()

	if got := a.profileStateNow().folder; got != folder {
		t.Errorf("the profile is %q after choosing 测试服, want %q", got, folder)
	}
	if !tt.HasText("配置档：测试服") {
		t.Errorf("the page still names the old profile: %q", tt.Texts())
	}
	if got := a.installed().list; len(got) != 1 || got[0].ID != "test-mod" {
		t.Errorf("the page lists %+v, want the chosen profile's mod", got)
	}
}

// The two menus hold the rarer actions, with their conditions kept: the view
// menu picks the layout and the order, and the more menu opens what the page
// used to leave in the header.
func TestThePageMenusHoldTheRarerActions(t *testing.T) {
	a, install, profile, _ := profileApp(t)
	addMod(t, profile, "111", "a.vpk")
	opened := ""
	a.openDir = func(dir string) error {
		opened = dir
		return nil
	}
	a.readMods(t, profile)
	tt := show(t, a, install, profile)

	if err := tt.Click("视图设置"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for _, want := range []string{"列表", "网格", "按名称", "按安装时间"} {
		if !containsString(tt.Menu(), want) {
			t.Errorf("the view menu has no %q: %v", want, tt.Menu())
		}
	}
	tt.CloseMenu()
	tt.Frame()

	if err := tt.Click("更多模组操作"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for _, want := range []string{"兼容性", "检查更新", "配置档管理", "打开模组目录"} {
		if !containsString(tt.Menu(), want) {
			t.Errorf("the more menu has no %q: %v", want, tt.Menu())
		}
	}
	if err := tt.ChooseMenuItem("打开模组目录"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if opened != install.AddonsDir() {
		t.Errorf("打开模组目录 opened %q, want %q", opened, install.AddonsDir())
	}

	chooseMenu(t, &tt, "更多模组操作", "配置档管理")
	if !tt.HasText("新建配置档") {
		t.Errorf("配置档管理 did not open the manager: %q", tt.Texts())
	}
}

func containsString(list []string, want string) bool {
	for _, item := range list {
		if item == want {
			return true
		}
	}
	return false
}

// The footer names the directory the mods live in and counts them, and the
// count says what the filter is hiding when it hides something.
func TestTheFooterNamesTheDirectoryAndTheCount(t *testing.T) {
	a, install, profile, _ := profileApp(t)
	addMod(t, profile, "111", "a.vpk")
	addMod(t, profile, "222", "b.vpk")
	a.readMods(t, profile)
	tt := show(t, a, install, profile)

	if !tt.HasText(install.AddonsDir()) {
		t.Errorf("the footer does not name the directory: %q", tt.Texts())
	}
	if !tt.HasText("共 2 个模组") {
		t.Errorf("the footer does not count the mods: %q", tt.Texts())
	}

	a.modsQuery = "111"
	tt.Frame()
	if !tt.HasText("显示 1 / 共 2 个模组") {
		t.Errorf("the footer does not count what the filter shows: %q", tt.Texts())
	}
}

// A card states what the check found in a word or two, and keeps the sentence
// it stands for -- the categories a problem is in, what was not checked -- in
// its tooltip, so shortening it loses nothing.
func TestACardBadgeKeepsTheWholeSentence(t *testing.T) {
	a, install, profile, _ := profileApp(t)
	addMod(t, profile, "42", "yamato.vpk")
	a.modsLayout = modsLayoutGrid
	a.health.report = modhealth.Report{Mods: []modhealth.Health{{
		ModID:    "42",
		Status:   modhealth.StatusFixable,
		Checks:   modcompat.SupportedChecks,
		Symptoms: []modhealth.Symptom{modhealth.SymptomCameraAim},
	}}}
	mods, err := profile.Read()
	if err != nil {
		t.Fatal(err)
	}
	a.install, a.mods = install, mods
	tt := ui.NewTester(a.view, 1280, 800)
	tt.Frame()

	if !tt.HasText("可修复") {
		t.Fatalf("the card does not badge the finding: %q", tt.Texts())
	}
	if tt.HasText("可修复：相机/瞄准") {
		t.Errorf("the card still spells the finding out: %q", tt.Texts())
	}
	info, ok := tt.Access("可修复")
	if !ok {
		t.Fatalf("the badge is not readable: %q", tt.Texts())
	}
	if !strings.Contains(info.Description, "相机/瞄准") {
		t.Errorf("the badge's tooltip is %q, want the full finding", info.Description)
	}
}

// The list layout badges its rows the same way, at the row's right edge, and
// keeps the whole finding in the badge's tooltip.
func TestAListRowBadgesItsHealth(t *testing.T) {
	a, install, profile, _ := profileApp(t)
	addMod(t, profile, "42", "yamato.vpk")
	a.health.report = modhealth.Report{Mods: []modhealth.Health{{
		ModID:    "42",
		Status:   modhealth.StatusNeedsUpdate,
		Checks:   modcompat.SupportedChecks,
		Symptoms: []modhealth.Symptom{modhealth.SymptomCrashRisk},
	}}}
	mods, err := profile.Read()
	if err != nil {
		t.Fatal(err)
	}
	a.install, a.mods = install, mods
	tt := ui.NewTester(a.view, 1280, 800)
	tt.Frame()

	if !tt.HasText("需要更新") {
		t.Fatalf("the row does not badge the finding: %q", tt.Texts())
	}
	if tt.HasText("需要更新：崩溃风险") {
		t.Errorf("the row still spells the finding out: %q", tt.Texts())
	}
	badge := findRect(t, tt, "需要更新")
	row := findRect(t, tt, "42")
	if badge.X <= row.X {
		t.Errorf("the badge is at x=%.0f, not at the row's right edge past the text (x=%.0f)", badge.X, row.X)
	}
	info, ok := tt.Access("需要更新")
	if !ok || !strings.Contains(info.Description, "崩溃风险") {
		t.Errorf("the badge's tooltip is %q, want the full finding", info.Description)
	}
}

// The short badge of every status is the status alone, with the categories and
// the checks left out kept for the tooltip.
func TestHealthStampLabels(t *testing.T) {
	for _, tt := range []struct {
		health modhealth.Health
		want   string
	}{
		{modhealth.Health{Status: modhealth.StatusWorks}, "兼容性正常"},
		{modhealth.Health{Status: modhealth.StatusFixable, Symptoms: []modhealth.Symptom{modhealth.SymptomCameraAim}}, "可修复"},
		{modhealth.Health{Status: modhealth.StatusPartlyFixable, Symptoms: []modhealth.Symptom{modhealth.SymptomModel}}, "部分可修复"},
		{modhealth.Health{Status: modhealth.StatusFixed, Symptoms: []modhealth.Symptom{modhealth.SymptomCameraAim}}, "已修复"},
		{modhealth.Health{Status: modhealth.StatusOriginalFiles}, "使用原文件"},
		{modhealth.Health{Status: modhealth.StatusNeedsUpdate, Symptoms: []modhealth.Symptom{modhealth.SymptomCrashRisk}}, "需要更新"},
		{modhealth.Health{Status: modhealth.StatusNotCovered}, "未完全检查"},
	} {
		if got, _ := healthStampLabel(tt.health); got != tt.want {
			t.Errorf("healthStampLabel(%v) = %q, want %q", tt.health.Status, got, tt.want)
		}
	}
}

// A chip reads as a label: whatever full stop the sentence it came from ended
// with is left out, and a statement's own punctuation is not eaten.
func TestChipLabelsDropTheEndingStop(t *testing.T) {
	for _, tt := range []struct{ in, want string }{
		{"有 3 个模组可以更新。", "有 3 个模组可以更新"},
		{"所有模组都是最新的。", "所有模组都是最新的"},
		{"游戏已交给 Steam 启动.", "游戏已交给 Steam 启动"},
		{"正在启动…", "正在启动…"},
		{"有 3 个模组可以更新", "有 3 个模组可以更新"},
	} {
		if got := chipLabel(tt.in); got != tt.want {
			t.Errorf("chipLabel(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}
