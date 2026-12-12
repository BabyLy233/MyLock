package app

import (
	"os"
	"testing"

	"github.com/BabyLy233/mylock/internal/addons"
	"github.com/BabyLy233/mylock/internal/config"
	"github.com/BabyLy233/mylock/internal/game"
)

// modsOnSetup is a game set up to load one enabled mod, with the app pointed
// at it and its settings in a file of the test's own.
func modsOnSetup(t *testing.T) (*app, *game.Install, addons.Profile) {
	t.Helper()
	a := newApp()
	settingsPath(t, a)
	install, profile := fakeGame(t)
	addMod(t, profile, "snd-42", "voice.vpk")
	if err := profile.SetEnabled("snd-42", true); err != nil {
		t.Fatal(err)
	}
	info, err := patchGameInfo(install, profile)
	if err != nil {
		t.Fatal(err)
	}
	a.gameInfo = info
	a.running = func() bool { return false }
	return a, install, profile
}

// waitToggle waits for a switch write started with setModsEnabled to land.
func waitToggle(t *testing.T, a *app) {
	t.Helper()
	waitFor(t, "the mods switch to finish", func() bool { return !a.state().modsSwitching })
}

func TestTurningModsOffStaysOffWhenTheGameExits(t *testing.T) {
	a, install, profile := modsOnSetup(t)
	tt := show(t, a, install, profile)

	a.setModsEnabled(false)
	waitToggle(t, a)
	tt.Frame()

	if !a.state().modsDisabled {
		t.Fatalf("the switch is not off after turning it off: %+v", a.state())
	}
	info, err := install.ReadGameInfo()
	if err != nil {
		t.Fatal(err)
	}
	if info.ModPaths || info.Markers {
		t.Errorf("the game is still told to load mods: %+v", info)
	}
	if !tt.HasText("模组已停用") {
		t.Errorf("the page does not say the mods are off on purpose: %q", tt.Texts())
	}
	if tt.HasText("游戏没有在加载模组目录") {
		t.Errorf("switching mods off is reported as mods detached: %q", tt.Texts())
	}

	// What is remembered is the switch, not a session to restore from.
	cfg, err := config.Load(a.configPath)
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.ModsDisabled || cfg.VanillaPending || cfg.VanillaSeen {
		t.Errorf("the settings do not hold a plain switch-off: %+v", cfg)
	}

	// A game run and exit does not put the mods back: that is the point of
	// the switch, unlike the old one-session vanilla launch.
	a.observeGame(true)
	a.observeGame(false)
	tt.Frame()
	if info, err := install.ReadGameInfo(); err != nil || info.ModPaths {
		t.Errorf("the mods came back after the game exited while switched off: %+v, %v", info, err)
	}
	if tt.HasText("已恢复加载模组") {
		t.Errorf("the page says the mods were restored while switched off: %q", tt.Texts())
	}
}

func TestTurningModsBackOnWritesThePathsAgain(t *testing.T) {
	a, install, profile := modsOnSetup(t)
	tt := show(t, a, install, profile)

	a.setModsEnabled(false)
	waitToggle(t, a)
	a.setModsEnabled(true)
	waitToggle(t, a)
	tt.Frame()

	if a.state().modsDisabled {
		t.Errorf("the switch is still off after turning it on")
	}
	info, err := install.ReadGameInfo()
	if err != nil {
		t.Fatal(err)
	}
	if !info.ModPaths {
		t.Errorf("the game is not told to load mods after switching on: %+v", info)
	}
	cfg, err := config.Load(a.configPath)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ModsDisabled {
		t.Errorf("the settings still hold the switch off: %+v", cfg)
	}
	if tt.HasText("模组已停用") {
		t.Errorf("the page still says the mods are off: %q", tt.Texts())
	}
}

// While the switch is off, switching a single mod still moves its files and
// updates the manifest — it just must not write the mod directories back.
func TestSwitchingAModWhileModsAreOffDoesNotWriteThePaths(t *testing.T) {
	a, install, profile := modsOnSetup(t)
	tt := show(t, a, install, profile)

	a.setModsEnabled(false)
	waitToggle(t, a)

	a.setEnabled("snd-42", false)
	waitFor(t, "the mod to be switched off", func() bool { return !a.installed().reading })
	a.setEnabled("snd-42", true)
	waitFor(t, "the mod to be switched on", func() bool { return !a.installed().reading })
	tt.Frame()

	mods, err := profile.Read()
	if err != nil {
		t.Fatal(err)
	}
	if len(mods) != 1 || !mods[0].Enabled {
		t.Fatalf("the mod itself was not switched while mods are off: %+v", mods)
	}
	info, err := install.ReadGameInfo()
	if err != nil {
		t.Fatal(err)
	}
	if info.ModPaths {
		t.Errorf("switching a mod wrote the mod paths back while switched off: %+v", info)
	}
	if !a.state().modsDisabled {
		t.Error("switching a mod turned the global switch on")
	}
}

// A write that fails leaves the switch where it was, with the reason on the
// page: a switch showing on while the game loads no mods (or the reverse)
// would be a lie the user acts on.
func TestTurningModsOffRollsBackWhenTheWriteFails(t *testing.T) {
	a, install, profile := modsOnSetup(t)
	tt := show(t, a, install, profile)
	if err := os.Remove(install.GameInfoPath()); err != nil {
		t.Fatal(err)
	}

	a.setModsEnabled(false)
	waitToggle(t, a)
	tt.Frame()

	if a.state().modsDisabled {
		t.Error("the switch moved even though gameinfo.gi could not be written")
	}
	if a.state().modsToggleErr == "" {
		t.Errorf("the failed switch says nothing: %+v", a.state())
	}
	if !tt.HasText(chipLabel(a.state().modsToggleErr)) {
		t.Errorf("the page does not show why the switch did not move: %q", tt.Texts())
	}
	cfg, err := config.Load(a.configPath)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ModsDisabled {
		t.Errorf("the settings hold a switch-off the game never took: %+v", cfg)
	}
}

// A settings file with the switch off and a leftover one-shot session from
// before the switch existed: the session is dropped, not restored once.
func TestAStoredSwitchOffIgnoresALeftOverVanillaSession(t *testing.T) {
	_, install, _ := modsOnSetup(t)
	if _, err := install.PatchGameInfoVanilla(); err != nil {
		t.Fatal(err)
	}
	path := settingsPath(t, newApp())
	cfg := config.Config{
		GamePath:       install.GamePath,
		ModsDisabled:   true,
		VanillaPending: true,
		VanillaSeen:    true,
	}
	if err := cfg.Save(path); err != nil {
		t.Fatal(err)
	}

	b := newApp()
	b.configPath = path
	b.running = func() bool { return false }
	b.start(cfg, nil)
	waitForLook(t, b)

	s := b.state()
	if !s.modsDisabled {
		t.Errorf("the stored switch-off was not picked up: %+v", s)
	}
	b.mu.Lock()
	seen := b.vanillaSeen
	b.mu.Unlock()
	if s.vanillaPending || seen {
		t.Errorf("the leftover one-shot session survived the switch-off: pending=%v seen=%v", s.vanillaPending, seen)
	}

	b.observeGame(true)
	b.observeGame(false)
	if info, err := install.ReadGameInfo(); err != nil || info.ModPaths {
		t.Errorf("the mods were restored from a leftover session while switched off: %+v, %v", info, err)
	}
}

// The launch row's switch is wired to the same write: clicking it is turning
// mods off.
func TestClickingTheGlobalSwitchTurnsModsOff(t *testing.T) {
	a, install, profile := modsOnSetup(t)
	tt := show(t, a, install, profile)
	tt.Frame()

	if err := tt.Click("启用模组"); err != nil {
		t.Fatal(err)
	}
	waitToggle(t, a)
	tt.Frame()

	if !a.state().modsDisabled {
		t.Errorf("clicking the switch did not turn mods off: %+v", a.state())
	}
	if info, err := install.ReadGameInfo(); err != nil || info.ModPaths {
		t.Errorf("the game still loads mods after the switch click: %+v, %v", info, err)
	}
}
