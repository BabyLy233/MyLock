package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/BabyLy233/mylock/internal/about"
	"github.com/BabyLy233/mylock/internal/addons"
	"github.com/BabyLy233/mylock/internal/config"
	"github.com/BabyLy233/mylock/internal/game"
	"github.com/BabyLy233/mylock/internal/imagecache"
)

// The view runs without a window in tests, which click as a user would.

// waitFor polls until cond holds, which it must: the lookups read the disk on
// a goroutine of their own, and the click that starts one only takes effect in
// a frame after it.
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for {
		if cond() {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// waitForLook waits for the running lookup to finish, and reports what it left.
func waitForLook(t *testing.T, a *app) state {
	t.Helper()
	waitFor(t, "the lookup to finish", func() bool { return !a.state().looking })
	return a.state()
}

// deadlockDir makes a directory Validate accepts as a Deadlock installation.
func deadlockDir(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "Deadlock")
	if err := os.MkdirAll(filepath.Join(dir, "game", "citadel"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "game", "citadel", "gameinfo.gi"), []byte("// gameinfo\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

// settingsPath points the app at a settings file of its own, so a test never
// reads or writes the one the user runs with.
func settingsPath(t *testing.T, a *app) string {
	t.Helper()
	a.configPath = filepath.Join(t.TempDir(), "config.json")
	return a.configPath
}

// scrollSettingsTo scrolls the settings page until text is inside the window.
// The page scrolls, and a test clicks as a user would, so a section below the
// fold has to be brought up first.
func scrollSettingsTo(t *testing.T, tt *ui.Tester, text string) {
	t.Helper()
	for range 10 {
		tt.Frame()
		if r, ok := tt.Find(text); ok && r.Y >= 0 && r.Y+r.H <= 800 {
			return
		}
		tt.Scroll(640, 400, 0, 200)
	}
	t.Fatalf("%q could not be scrolled into view", text)
}

// startApp starts the app the way main does: the settings are read, the
// appearance they name is recorded, and the game is looked for. Telling Mygo
// about the appearance is left out, as it is a call that needs the app to be
// running.
func startApp(t *testing.T, a *app) {
	t.Helper()
	cfg, err := config.Load(a.configPath)
	a.theme = themeSource(cfg.Theme)
	a.start(cfg, err)
}

func TestShellShowsTheSidebar(t *testing.T) {
	a := newApp()
	tt := ui.NewTester(a.view, 1280, 800)

	for _, want := range []string{"模组管理", "设置"} {
		if !tt.HasText(want) {
			t.Errorf("the sidebar does not list %q: %q", want, tt.Texts())
		}
	}
	if !tt.HasText("还没有找到游戏目录，先到设置里指定。") {
		t.Errorf("the mods page does not show its empty state: %q", tt.Texts())
	}
}

// Choosing a page in the sidebar pushes it, and the router shows it.
func TestSidebarNavigates(t *testing.T) {
	a := newApp()
	tt := ui.NewTester(a.view, 1280, 800)

	if err := tt.Click("设置"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := a.router.Path(); got != "/settings" {
		t.Fatalf("the router is at %q after clicking 设置, want /settings", got)
	}
	if !tt.HasText("游戏目录") {
		t.Errorf("the settings page did not show: %q", tt.Texts())
	}
}

// gameInfoFile is gameinfo.gi as the game ships it: the section the app has to
// write the mod directories into, among the rest of the file.
const gameInfoFile = `"GameInfo"
{
	game		"Citadel"
	FileSystem
	{
		SearchPaths
		{
			Game		citadel
			Mod		core
			Write		core
		}
	}
}
`

// fakeGame makes a Deadlock installation with an empty profile, and returns
// both, so a test can put mods in it.
func fakeGame(t *testing.T) (*game.Install, addons.Profile) {
	t.Helper()
	gamePath := filepath.Join(t.TempDir(), "Deadlock")
	addonsDir := filepath.Join(gamePath, "game", "citadel", "addons")
	if err := os.MkdirAll(addonsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(gamePath, "game", "citadel", "gameinfo.gi"), []byte(gameInfoFile), 0o644); err != nil {
		t.Fatal(err)
	}
	return &game.Install{GamePath: gamePath}, addons.Open(addonsDir)
}

// addMod writes a disabled mod of one file into a profile, as an install would
// have left it.
func addMod(t *testing.T, p addons.Profile, id, original string) {
	t.Helper()
	m, err := addons.Load(p.ManifestPath())
	if err != nil {
		t.Fatal(err)
	}
	m.Mods[id] = addons.Entry{
		Shard:            addons.FirstShard,
		DisabledVpks:     []string{id + "_" + original},
		OriginalVpkNames: []string{original},
	}
	if err := m.Save(p.ManifestPath()); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(p.Dir, id+"_"+original), []byte("vpk"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// chooseMenu clicks the popover button named button and chooses the item from
// the menu it opens, as a user does with the mods page's 视图 and 更多 menus.
func chooseMenu(t *testing.T, tt *ui.Tester, button string, item ...string) {
	t.Helper()
	if err := tt.Click(button); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.ChooseMenuItem(item...); err != nil {
		t.Fatalf("%s > %v: %v", button, item, err)
	}
	tt.Frame()
}

// show points the app at an installation and has it read the profile, which is
// what finding the game does before the window shows anything.
func show(t *testing.T, a *app, install *game.Install, p addons.Profile) ui.Tester {
	t.Helper()
	mods, err := p.Read()
	if err != nil {
		t.Fatal(err)
	}
	a.install, a.mods = install, mods
	return *ui.NewTester(a.view, 1280, 800)
}

func TestModsPageWithoutAGameDirectory(t *testing.T) {
	a := newApp()
	tt := ui.NewTester(a.view, 1280, 800)

	if !tt.HasText("还没有找到游戏目录") {
		t.Errorf("the mods page does not say there is no game directory: %q", tt.Texts())
	}
}

func TestModsPageWithNothingInstalled(t *testing.T) {
	a := newApp()
	install, profile := fakeGame(t)
	tt := show(t, a, install, profile)

	if !tt.HasText("这个目录里还没有模组。") {
		t.Errorf("the mods page does not show its empty state: %q", tt.Texts())
	}
}

// The page names the directory the game loads mods from, so the user can check
// it against what they see on disk.
func TestModsPageListsTheModsAndTheirDirectory(t *testing.T) {
	a := newApp()
	install, profile := fakeGame(t)
	addMod(t, profile, "snd-42", "voice.vpk")
	addMod(t, profile, "skin-pack", "skin.vpk")
	tt := show(t, a, install, profile)

	for _, want := range []string{"snd-42", "skin-pack", install.AddonsDir(), "1 个文件 · 已停用"} {
		if !tt.HasText(want) {
			t.Errorf("the mods page does not show %q: %q", want, tt.Texts())
		}
	}
}

// An enabled mod is shown with the number the game loads it at, which is what
// the user needs to reason about two mods touching one file.
func TestModsPageShowsTheLoadOrderOfEnabledMods(t *testing.T) {
	a := newApp()
	install, profile := fakeGame(t)
	addMod(t, profile, "snd-42", "voice.vpk")
	if err := profile.SetEnabled("snd-42", true); err != nil {
		t.Fatal(err)
	}
	tt := show(t, a, install, profile)

	if !tt.HasText("pak01") {
		t.Errorf("the mods page does not show where the mod loads: %q", tt.Texts())
	}
}

// A mod the manifest claims but the disk does not have is called out, because
// nothing else would tell the user why the game ignores it.
func TestModsPageReportsAModMissingItsFiles(t *testing.T) {
	a := newApp()
	install, profile := fakeGame(t)
	addMod(t, profile, "snd-42", "voice.vpk")
	if err := os.Remove(filepath.Join(profile.Dir, "snd-42_voice.vpk")); err != nil {
		t.Fatal(err)
	}
	tt := show(t, a, install, profile)

	if !tt.HasText("缺少 1 个文件") {
		t.Errorf("the mods page does not report the missing file: %q", tt.Texts())
	}
}

func TestModsPageShowsWhyTheProfileCouldNotBeRead(t *testing.T) {
	a := newApp()
	install, _ := fakeGame(t)
	a.install = install
	a.modsErr = "reading the manifest: permission denied"
	tt := ui.NewTester(a.view, 1280, 800)

	if !tt.HasText("permission denied") {
		t.Errorf("the mods page does not show the error: %q", tt.Texts())
	}
}

// Flipping a switch moves the mod's files, and the list then shows what is on
// disk rather than what was asked for.
func TestTheSwitchEnablesAMod(t *testing.T) {
	a := newApp()
	install, profile := fakeGame(t)
	addMod(t, profile, "snd-42", "voice.vpk")
	a.install = install
	mods, err := profile.Read()
	if err != nil {
		t.Fatal(err)
	}
	a.mods = mods

	a.setEnabled("snd-42", true)
	waitFor(t, "the switch to finish", func() bool { return !a.installed().reading })

	if _, err := os.Stat(filepath.Join(profile.Dir, "pak01_dir.vpk")); err != nil {
		t.Errorf("the file was not enabled: %v", err)
	}
	got := a.installed().list
	if len(got) != 1 || !got[0].Enabled {
		t.Fatalf("the list shows %+v, want the mod enabled", got)
	}
	if got[0].Pak != 1 {
		t.Errorf("the mod loads at pak%02d, want pak01", got[0].Pak)
	}
}

// Clicking a switch is what the user does, so the whole path is exercised:
// the widget, the rename, and the list coming back.
func TestClickingASwitchEnablesAMod(t *testing.T) {
	a := newApp()
	install, profile := fakeGame(t)
	addMod(t, profile, "snd-42", "voice.vpk")
	tt := show(t, a, install, profile)

	if err := tt.Click("启用 snd-42"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the switch to finish", func() bool { return !a.installed().reading })

	if _, err := os.Stat(filepath.Join(profile.Dir, "pak01_dir.vpk")); err != nil {
		t.Errorf("clicking the switch did not enable the mod: %v", err)
	}
	if got := a.installed().list; len(got) != 1 || !got[0].Enabled {
		t.Errorf("the list shows %+v, want the mod enabled", got)
	}
}

// Enabled mods the game is not set up to load are the one thing the list cannot
// show by itself, and the one thing a game update causes without any other
// sign.
func TestModsPageWarnsWhenTheGameIsNotSetUp(t *testing.T) {
	a := newApp()
	install, profile := fakeGame(t)
	addMod(t, profile, "snd-42", "voice.vpk")
	if err := profile.SetEnabled("snd-42", true); err != nil {
		t.Fatal(err)
	}
	tt := show(t, a, install, profile)

	if !tt.HasText("不会生效") {
		t.Errorf("the mods page does not warn that the game will not load them: %q", tt.Texts())
	}
}

func TestModsPageSaysNothingWhenTheGameIsSetUp(t *testing.T) {
	a := newApp()
	install, profile := fakeGame(t)
	addMod(t, profile, "snd-42", "voice.vpk")
	if err := profile.SetEnabled("snd-42", true); err != nil {
		t.Fatal(err)
	}
	a.install = install
	a.gameInfo = game.GameInfo{ModPaths: true}
	mods, err := profile.Read()
	if err != nil {
		t.Fatal(err)
	}
	a.mods = mods
	tt := ui.NewTester(a.view, 1280, 800)

	if tt.HasText("不会生效") {
		t.Errorf("the mods page warns about a game that is set up: %q", tt.Texts())
	}
}

func TestSettingsShowsTheGameConfiguration(t *testing.T) {
	a := newApp()
	install, profile := fakeGame(t)
	a.install = install
	a.router.Push("/settings")
	tt := ui.NewTester(a.view, 1280, 800)

	if !tt.HasText("还没应用") {
		t.Errorf("the settings page does not say the game is not set up: %q", tt.Texts())
	}

	_ = profile
	a.gameInfo = game.GameInfo{ModPaths: true, Markers: true, Path: install.GameInfoPath()}
	tt.Frame()
	if !tt.HasText("已应用") {
		t.Errorf("the settings page does not say the game is set up: %q", tt.Texts())
	}
	if !tt.HasText(install.GameInfoPath()) {
		t.Errorf("the settings page does not name the file: %q", tt.Texts())
	}
}

// Applying is what the user does after a game update has taken the mod
// directories back out of the game's configuration.
func TestApplyingWritesTheSearchPaths(t *testing.T) {
	a := newApp()
	install, _ := fakeGame(t)
	a.install = install
	a.router.Push("/settings")
	tt := ui.NewTester(a.view, 1280, 800)

	if err := tt.Click("应用模组路径"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the patch to finish", func() bool { return !a.state().patching })

	data, err := os.ReadFile(install.GameInfoPath())
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"// Deadlock Mod Manager - Start",
		"// Deadlock Mod Manager - End",
		"Game                citadel/addons",
	} {
		if !strings.Contains(string(data), want) {
			t.Errorf("gameinfo.gi does not hold %q:\n%s", want, data)
		}
	}
	if !a.state().gameInfo.ModPaths {
		t.Error("the app does not report the game as set up")
	}
}

// A mod enabled into a shard the game was not searching would sit there doing
// nothing, so the game's configuration follows every change.
func TestEnablingAModUpdatesTheGameConfiguration(t *testing.T) {
	a := newApp()
	install, profile := fakeGame(t)
	addMod(t, profile, "snd-42", "voice.vpk")
	tt := show(t, a, install, profile)

	if err := tt.Click("启用 snd-42"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the switch to finish", func() bool { return !a.installed().reading })

	data, err := os.ReadFile(install.GameInfoPath())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "Game                citadel/addons") {
		t.Errorf("enabling a mod left the game not searching its directory:\n%s", data)
	}
	if !a.state().gameInfo.ModPaths {
		t.Error("the app does not report the game as set up")
	}
}

// A switch that cannot move the files reports why, and leaves the list showing
// the disk rather than the state the user asked for.
func TestTheSwitchReportsWhyItCouldNotMoveTheFiles(t *testing.T) {
	a := newApp()
	install, profile := fakeGame(t)
	addMod(t, profile, "snd-42", "voice.vpk")
	// Take the file away, so the rename has nothing to move.
	if err := os.Remove(filepath.Join(profile.Dir, "snd-42_voice.vpk")); err != nil {
		t.Fatal(err)
	}
	a.install = install
	mods, err := profile.Read()
	if err != nil {
		t.Fatal(err)
	}
	a.mods = mods

	a.setEnabled("snd-42", true)
	waitFor(t, "the switch to finish", func() bool { return !a.installed().reading })

	if a.installed().err == "" {
		t.Error("a switch that moved nothing reported no error")
	}
	if got := a.installed().list; len(got) != 1 || got[0].Enabled {
		t.Errorf("the list shows %+v, want the mod still disabled", got)
	}
}

// Deleting is irreversible, so the row's button asks first; canceling leaves
// the mod and its files exactly where they were.
func TestDeletingAModAsksFirstAndRemovesIt(t *testing.T) {
	a := newApp()
	install, profile := fakeGame(t)
	addMod(t, profile, "snd-42", "voice.vpk")
	tt := show(t, a, install, profile)

	if err := tt.Click("删除 snd-42"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("删除“snd-42”？") {
		t.Errorf("clicking 删除 did not ask first: %q", tt.Texts())
	}

	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := a.installed().list; len(got) != 1 {
		t.Errorf("canceling took the mod away: %+v", got)
	}
	if _, err := os.Stat(filepath.Join(profile.Dir, "snd-42_voice.vpk")); err != nil {
		t.Errorf("canceling took the mod's files away: %v", err)
	}

	if err := tt.Click("删除 snd-42"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("确认删除"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the mod to be deleted", func() bool { return !a.installed().reading })

	if got := a.installed().list; len(got) != 0 {
		t.Errorf("the deleted mod is still listed: %+v", got)
	}
	if _, err := os.Stat(filepath.Join(profile.Dir, "snd-42_voice.vpk")); err == nil {
		t.Error("the deleted mod's files are still on disk")
	}
	tt.Frame()
	if !tt.HasText("这个目录里还没有模组。") {
		t.Errorf("the page does not show the empty state after the deletion: %q", tt.Texts())
	}
}

// A deletion is a change to the profile like any other, so the game's
// configuration follows it: a shard that is left empty need not be searched.
func TestDeletingAnEnabledModUpdatesTheGameConfiguration(t *testing.T) {
	a := newApp()
	install, profile := fakeGame(t)
	addMod(t, profile, "snd-42", "voice.vpk")
	if err := profile.SetEnabled("snd-42", true); err != nil {
		t.Fatal(err)
	}
	tt := show(t, a, install, profile)

	if err := tt.Click("删除 snd-42"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("确认删除"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the mod to be deleted", func() bool { return !a.installed().reading })

	data, err := os.ReadFile(install.GameInfoPath())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "Game                citadel/addons") {
		t.Errorf("deleting a mod left the game not searching its directory:\n%s", data)
	}
	if !a.state().gameInfo.ModPaths {
		t.Error("the app does not report the game as set up")
	}
}

// The game holds a mod's files while it runs, so a deletion that was already
// asked for is refused where it would happen.
func TestDeletingAModIsRefusedWhileTheGameRuns(t *testing.T) {
	a := newApp()
	install, profile := fakeGame(t)
	addMod(t, profile, "snd-42", "voice.vpk")
	a.install = install
	mods, err := profile.Read()
	if err != nil {
		t.Fatal(err)
	}
	a.mods = mods
	a.running = func() bool { return true }
	a.observeGame(true)
	tt := show(t, a, install, profile)

	// The page does not offer it either: a disabled button takes no click.
	if err := tt.Click("删除 snd-42"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if tt.HasText("删除“snd-42”？") {
		t.Errorf("the page offered to delete a mod while the game was running: %q", tt.Texts())
	}

	a.removeMod("snd-42")
	waitFor(t, "the refused deletion", func() bool {
		return !a.installed().reading && a.state().blocked != ""
	})

	if got := a.installed().list; len(got) != 1 {
		t.Errorf("the mod was deleted while the game was running: %+v", got)
	}
	if _, err := os.Stat(filepath.Join(profile.Dir, "snd-42_voice.vpk")); err != nil {
		t.Errorf("the mod's files were taken while the game was running: %v", err)
	}
}

func TestSettingsShowsTheInstall(t *testing.T) {
	a := newApp()
	a.install = &game.Install{
		GamePath:    "/games/Deadlock",
		SteamRoot:   "/steam",
		LibraryPath: "/mnt/games/SteamLibrary",
		BuildID:     "20260101",
	}
	a.router.Push("/settings")
	tt := ui.NewTester(a.view, 1280, 800)

	for _, want := range []string{"/games/Deadlock", "/mnt/games/SteamLibrary", "/steam", "20260101", "自动检测"} {
		if !tt.HasText(want) {
			t.Errorf("the settings page does not show %q: %q", want, tt.Texts())
		}
	}
}

// A directory the user pinned is named as such, and the Steam fields, which
// were never read, are left out.
func TestSettingsNamesAPinnedDirectory(t *testing.T) {
	a := newApp()
	a.pinned = "/games/Deadlock"
	a.install = &game.Install{GamePath: "/games/Deadlock"}
	a.router.Push("/settings")
	tt := ui.NewTester(a.view, 1280, 800)

	if !tt.HasText("手动指定") {
		t.Errorf("the settings page does not say the directory was pinned: %q", tt.Texts())
	}
	if tt.HasText("自动检测") {
		t.Errorf("the settings page calls a pinned directory detected: %q", tt.Texts())
	}
}

func TestSettingsShowsTheLookingState(t *testing.T) {
	a := newApp()
	a.looking = true
	a.router.Push("/settings")
	tt := ui.NewTester(a.view, 1280, 800)

	if !tt.HasText("正在查找…") {
		t.Errorf("the settings page does not say it is looking: %q", tt.Texts())
	}
}

func TestSettingsShowsTheError(t *testing.T) {
	a := newApp()
	a.lookErr = "no Steam installation: not found"
	a.router.Push("/settings")
	tt := ui.NewTester(a.view, 1280, 800)

	if !tt.HasText("no Steam installation") {
		t.Errorf("the settings page does not show the error: %q", tt.Texts())
	}
}

// A directory that is not a Deadlock installation is refused, and does not
// become the one the app uses.
func TestUsePathRejectsADirectoryThatIsNotDeadlock(t *testing.T) {
	a := newApp()
	settingsPath(t, a)
	a.pathInput = t.TempDir()
	a.router.Push("/settings")
	tt := ui.NewTester(a.view, 1280, 800)

	if err := tt.Click("使用此目录"); err != nil {
		t.Fatal(err)
	}
	s := waitForLook(t, a)
	if s.lookErr == "" {
		t.Error("the settings page accepted a directory that is not a Deadlock installation")
	}
	if s.pinned != "" || s.install != nil {
		t.Errorf("the app took a directory it refused: pinned=%q install=%+v", s.pinned, s.install)
	}
}

// A directory the user picks is used, and remembered for the next run.
func TestUsePathAcceptsADeadlockDirectory(t *testing.T) {
	a := newApp()
	path := settingsPath(t, a)
	gamePath := deadlockDir(t)
	a.pathInput = gamePath
	a.router.Push("/settings")
	tt := ui.NewTester(a.view, 1280, 800)

	if err := tt.Click("使用此目录"); err != nil {
		t.Fatal(err)
	}
	s := waitForLook(t, a)
	if s.lookErr != "" {
		t.Fatalf("the settings page refused a Deadlock directory: %s", s.lookErr)
	}
	if s.install == nil || s.install.GamePath != gamePath {
		t.Fatalf("install = %+v, want the game at %q", s.install, gamePath)
	}
	if s.pinned != gamePath {
		t.Errorf("pinned = %q, want %q", s.pinned, gamePath)
	}

	saved, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if saved.GamePath != gamePath {
		t.Errorf("the saved settings hold %q, want %q", saved.GamePath, gamePath)
	}
}

// The field is the only place a directory comes from, so an empty one is a
// mistake to point out rather than a request to detect the game.
func TestUsePathRefusesAnEmptyField(t *testing.T) {
	a := newApp()
	settingsPath(t, a)
	a.pathInput = "   "
	a.router.Push("/settings")
	tt := ui.NewTester(a.view, 1280, 800)

	if err := tt.Click("使用此目录"); err != nil {
		t.Fatal(err)
	}
	if s := a.state(); s.lookErr == "" {
		t.Error("an empty directory was accepted")
	}
	if s := a.state(); s.looking {
		t.Error("an empty directory started a lookup")
	}
}

// 重新检测 is the way back from a pinned directory to detection.
func TestDetectDropsThePinnedDirectory(t *testing.T) {
	a := newApp()
	path := settingsPath(t, a)
	gamePath := deadlockDir(t)
	a.pinned = gamePath
	a.pathInput = gamePath
	a.install = &game.Install{GamePath: gamePath}
	a.router.Push("/settings")
	tt := ui.NewTester(a.view, 1280, 800)

	if err := tt.Click("重新检测"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the pinned directory to be dropped", func() bool { return a.state().pinned == "" })
	waitForLook(t, a)

	saved, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if saved.GamePath != "" {
		t.Errorf("the saved settings still hold %q after 重新检测", saved.GamePath)
	}
}

// The directory the user chose last time is the one the app starts with.
func TestStartUsesTheSavedDirectory(t *testing.T) {
	a := newApp()
	path := settingsPath(t, a)
	gamePath := deadlockDir(t)
	if err := (config.Config{GamePath: gamePath}).Save(path); err != nil {
		t.Fatal(err)
	}

	startApp(t, a)
	s := waitForLook(t, a)
	if s.lookErr != "" {
		t.Fatalf("starting with a saved directory failed: %s", s.lookErr)
	}
	if s.install == nil || s.install.GamePath != gamePath {
		t.Fatalf("install = %+v, want the game at %q", s.install, gamePath)
	}
	if a.pathInput != gamePath {
		t.Errorf("the field holds %q, want the saved %q", a.pathInput, gamePath)
	}
}

// A settings file that cannot be read is reported rather than passed over: the
// directory the user chose last time is not in effect.
func TestStartReportsSettingsItCannotRead(t *testing.T) {
	a := newApp()
	path := settingsPath(t, a)
	if err := os.WriteFile(path, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}

	startApp(t, a)
	s := waitForLook(t, a)
	if s.lookErr == "" {
		t.Error("starting with an unreadable settings file said nothing")
	}
}

// The settings page offers the appearances, so that the choice is the user's
// rather than the desktop's.
func TestTheSettingsPageOffersTheAppearances(t *testing.T) {
	a := newApp()
	a.router.Push("/settings")
	tt := ui.NewTester(a.view, 1280, 800)

	for _, label := range themeLabels {
		if !tt.HasText(label) {
			t.Errorf("the settings page does not offer %q: %q", label, tt.Texts())
		}
	}
}

// The settings page shows what the pictures take on disk, so that a cache the
// user did not ask for is at least one they can see.
func TestSettingsShowsThePictureCache(t *testing.T) {
	a := newApp()
	cache, err := imagecache.Open(t.TempDir(), imagecache.DefaultBudget)
	if err != nil {
		t.Fatal(err)
	}
	if err := cache.Put("https://images.gamebanana.com/a.jpg", []byte("picture")); err != nil {
		t.Fatal(err)
	}
	a.useImageCache(cache)
	a.router.Push("/settings")
	tt := ui.NewTester(a.view, 1280, 800)

	if !tt.HasText("图片缓存") {
		t.Errorf("the settings page does not show the picture cache: %q", tt.Texts())
	}
	if !tt.HasText("共 1 张") {
		t.Errorf("the settings page does not say what the cache holds: %q", tt.Texts())
	}
}

// The settings page says which build is running, which is what a bug report
// needs to name it.
func TestSettingsShowsTheBuild(t *testing.T) {
	a := newApp()
	old := about.Version
	t.Cleanup(func() { about.Version = old })
	about.Version = "9.9.9"
	a.router.Push("/settings")
	tt := ui.NewTester(a.view, 1280, 800)

	for _, want := range []string{"关于", "版本", "9.9.9", "提交", about.Commit()} {
		if !tt.HasText(want) {
			t.Errorf("the settings page does not show %q: %q", want, tt.Texts())
		}
	}
}

// Clearing the cache from the settings page empties it.
func TestClearingThePictureCacheEmptiesIt(t *testing.T) {
	a := newApp()
	cache, err := imagecache.Open(t.TempDir(), imagecache.DefaultBudget)
	if err != nil {
		t.Fatal(err)
	}
	address := "https://images.gamebanana.com/a.jpg"
	if err := cache.Put(address, []byte("picture")); err != nil {
		t.Fatal(err)
	}
	a.useImageCache(cache)
	a.router.Push("/settings")
	tt := ui.NewTester(a.view, 1280, 800)

	scrollSettingsTo(t, tt, "清除缓存")
	if err := tt.Click("清除缓存"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	waitFor(t, "the picture cache to be cleared", func() bool {
		bytes, pictures := cache.Stats()
		return bytes == 0 && pictures == 0 && !a.state().cacheBusy
	})
	if _, ok := cache.Get(address); ok {
		t.Error("the picture survived the clearing")
	}
}

// Choosing an appearance puts the app in it and remembers it, and the rest of
// the settings file is left as it was: they are fields of one file, and writing
// the appearance must not drop the directory.
func TestChoosingAnAppearanceRemembersIt(t *testing.T) {
	a := newApp()
	path := settingsPath(t, a)
	a.pinned = "/games/Deadlock"
	a.router.Push("/settings")
	tt := ui.NewTester(a.view, 1280, 800)

	if err := tt.Click("深色"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()

	if got := a.state().theme; got != mygo.ThemeDark {
		t.Errorf("the app is in %q, want %q", got, mygo.ThemeDark)
	}
	saved, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if saved.Theme != string(mygo.ThemeDark) {
		t.Errorf("the settings file holds theme %q, want %q", saved.Theme, mygo.ThemeDark)
	}
	if saved.GamePath != "/games/Deadlock" {
		t.Errorf("choosing an appearance left the game directory as %q", saved.GamePath)
	}
}

// The appearance the settings name is the one the app opens in.
func TestStartUsesTheSavedAppearance(t *testing.T) {
	a := newApp()
	path := settingsPath(t, a)
	if err := (config.Config{Theme: string(mygo.ThemeDark)}).Save(path); err != nil {
		t.Fatal(err)
	}

	startApp(t, a)
	waitForLook(t, a)

	if got := a.state().theme; got != mygo.ThemeDark {
		t.Errorf("the app opened in %q, want %q", got, mygo.ThemeDark)
	}
}

// The appearance the app is in is drawn into the frame rather than left to the
// desktop: on Linux what Mygo hands the frame is the desktop's own appearance,
// so an explicit light or dark would be ignored there. 「跟随系统」is the
// exception and is the desktop's to decide, so it follows the desktop.
func TestTheFrameIsDrawnInTheChosenAppearance(t *testing.T) {
	// Built under a desktop of the other appearance, so that a choice which did
	// not reach the frame would show.
	background := func(t *testing.T, source mygo.ThemeSource, desktopDark bool) ui.Color {
		t.Helper()
		a := newApp()
		a.theme = source
		var drawn *ui.Theme
		tt := ui.NewTester(func(c *ui.Context) {
			a.view(c)
			drawn = c.Theme()
		}, 1280, 800)
		tt.SetDark(desktopDark)
		tt.Frame()
		if drawn == nil {
			t.Fatal("the view was not drawn")
		}
		return drawn.Background
	}
	desktops := []struct {
		dark bool
		name string
	}{{false, "light"}, {true, "dark"}}

	for _, tt := range []struct {
		source mygo.ThemeSource
		want   ui.Color
	}{
		{mygo.ThemeLight, ui.LightTheme().Background},
		{mygo.ThemeDark, ui.DarkTheme().Background},
	} {
		for _, desktop := range desktops {
			if got := background(t, tt.source, desktop.dark); got != tt.want {
				t.Errorf("in %q under a %s desktop the frame is drawn on %v, want %v",
					tt.source, desktop.name, got, tt.want)
			}
		}
	}

	for _, desktop := range desktops {
		want := ui.LightTheme().Background
		if desktop.dark {
			want = ui.DarkTheme().Background
		}
		if got := background(t, mygo.ThemeSystem, desktop.dark); got != want {
			t.Errorf("「跟随系统」under a %s desktop draws %v, want the desktop's own %v",
				desktop.name, got, want)
		}
	}
}

// What a saved appearance means. A value that is not one of the three follows
// the system rather than failing: the file can be edited by hand, and a version
// that spelled one differently should not leave the app unable to start.
func TestThemeSource(t *testing.T) {
	for _, tt := range []struct {
		saved string
		want  mygo.ThemeSource
	}{
		{"", mygo.ThemeSystem},
		{"system", mygo.ThemeSystem},
		{"light", mygo.ThemeLight},
		{"dark", mygo.ThemeDark},
		{"Dark", mygo.ThemeSystem},
		{"auto", mygo.ThemeSystem},
		{"深色", mygo.ThemeSystem},
	} {
		t.Run(tt.saved, func(t *testing.T) {
			if got := themeSource(tt.saved); got != tt.want {
				t.Errorf("themeSource(%q) = %q, want %q", tt.saved, got, tt.want)
			}
		})
	}
}
