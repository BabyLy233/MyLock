package app

import (
	"os"
	"testing"

	"github.com/BabyLy233/mylock/internal/config"
	"github.com/BabyLy233/mylock/internal/game"
)

// The game holds the files a mod is made of, so the page offers no switch
// while it runs. The switch is checked again where the files would move: one
// that was already asked for cannot be undone by the game having started.
func TestTheModsPageStopsSwitchingWhileTheGameRuns(t *testing.T) {
	a := newApp()
	install, profile := fakeGame(t)
	addMod(t, profile, "snd-42", "voice.vpk")
	a.running = func() bool { return true }
	tt := show(t, a, install, profile)

	a.observeGame(true)
	tt.Frame()
	if !tt.HasText("游戏正在运行，先退出游戏再装卸模组。") {
		t.Errorf("the page does not say why the mods are left alone: %q", tt.Texts())
	}

	a.setEnabled("snd-42", true)
	waitFor(t, "the refused switch", func() bool {
		return !a.installed().reading && a.state().blocked != ""
	})

	mods, err := profile.Read()
	if err != nil {
		t.Fatal(err)
	}
	if len(mods) != 1 || mods[0].Enabled {
		t.Errorf("the mod was switched while the game was running: %+v", mods)
	}
}

// Starting the game writes the game's configuration, so it is not offered
// while the game is already running either.
func TestLaunchingIsRefusedWhileTheGameRuns(t *testing.T) {
	a := newApp()
	install, profile := fakeGame(t)
	root, record := fakeSteam(t, `printf '%s' "$@" > RECORD`)
	install.SteamRoot = root
	a.running = func() bool { return true }
	tt := show(t, a, install, profile)
	a.observeGame(true)
	tt.Frame()

	a.launch()
	waitFor(t, "the refused launch", func() bool { return !a.state().launching })
	tt.Frame()

	if !tt.HasText("游戏正在运行，先退出游戏再启动。") {
		t.Errorf("the page does not say why the game was not started: %q", tt.Texts())
	}
	if _, err := os.Stat(record); err == nil {
		t.Error("Steam was asked to start the game while it was already running")
	}
}

// The launch notice belongs to the session it started. Once the game has run
// and closed, the page stops saying it was handed to Steam.
func TestTheLaunchNoticeGoesAwayWhenTheGameCloses(t *testing.T) {
	a := newApp()
	install, profile := fakeGame(t)
	a.launched = "游戏已交给 Steam 启动。"
	tt := show(t, a, install, profile)
	if !tt.HasText("游戏已交给 Steam 启动。") {
		t.Fatalf("the notice is not up to begin with: %q", tt.Texts())
	}

	a.observeGame(true)
	a.observeGame(false)
	tt.Frame()

	if tt.HasText("游戏已交给 Steam 启动") {
		t.Errorf("the page still says the game was handed to Steam after it closed: %q", tt.Texts())
	}
	if got := a.state().launched; got != "" {
		t.Errorf("the app still holds the launch notice %q", got)
	}
}

// leftoverVanilla puts the app in the state an older build left behind when it
// was closed mid-session: a launch without mods is being followed, and its
// game has not been seen yet. The game itself is vanilla, as that launch left
// it.
func leftoverVanilla(t *testing.T, a *app, install *game.Install) {
	t.Helper()
	if _, err := install.PatchGameInfoVanilla(); err != nil {
		t.Fatal(err)
	}
	a.mu.Lock()
	a.vanillaPending, a.vanillaSeen = true, false
	a.mu.Unlock()
}

// A one-shot vanilla session written by an older build is still followed
// once, on the terms it was written: mods come back when its game has been
// seen and has gone.
func TestAStartedVanillaSessionPutsTheModsBackWhenItEnds(t *testing.T) {
	a, install, tt := launchable(t)
	a.running = func() bool { return false }
	leftoverVanilla(t, a, install)

	// The game comes up, and the mods stay off for as long as it runs.
	a.observeGame(true)
	tt.Frame()
	if info, err := install.ReadGameInfo(); err != nil || info.ModPaths {
		t.Errorf("the mods were put back while the vanilla game was running: %+v, %v", info, err)
	}

	// It closes, and they are put back without the user having to ask.
	a.observeGame(false)
	tt.Frame()
	info, err := install.ReadGameInfo()
	if err != nil {
		t.Fatal(err)
	}
	if !info.ModPaths || !info.Markers {
		t.Errorf("the mods were not put back after the vanilla session: %+v, %v", info, err)
	}
	if !tt.HasText("游戏已关闭，已恢复加载模组。") {
		t.Errorf("the page does not say the mods are back: %q", tt.Texts())
	}
	if tt.HasText("游戏没有在加载模组目录") {
		t.Errorf("the page still warns about the mods not loading: %q", tt.Texts())
	}
}

// Closing the app in the middle of a vanilla session does not lose track of it:
// the next run puts the mods back once the game is gone.
func TestAVanillaSessionIsRememberedAcrossARestart(t *testing.T) {
	a, install, _ := launchable(t)
	path := settingsPath(t, a)
	a.running = func() bool { return false }
	leftoverVanilla(t, a, install)
	a.observeGame(true)

	// The session in flight has been written down by the apps own plumbing,
	// which is what a restart reads; write it the same way the save path did
	// before the switch existed.
	cfg := config.Config{GamePath: install.GamePath, VanillaPending: true, VanillaSeen: true}
	if err := cfg.Save(path); err != nil {
		t.Fatal(err)
	}

	// The app is closed and started again after the game has closed.
	b := newApp()
	b.configPath = path
	b.running = func() bool { return false }
	b.start(cfg, nil)
	waitForLook(t, b)
	b.observeGame(false)

	info, err := install.ReadGameInfo()
	if err != nil {
		t.Fatal(err)
	}
	if !info.ModPaths {
		t.Error("a vanilla session that ended while the app was closed was not put back")
	}
}

// A launch Steam has taken may still be about to start its game, so finding
// nothing running does not put the mods back: doing that would load them in
// the very launch that asked for none.
func TestAVanillaLaunchWaitsForItsGame(t *testing.T) {
	a, install, _ := launchable(t)
	a.running = func() bool { return false }
	leftoverVanilla(t, a, install)

	a.observeGame(false)
	if info, err := install.ReadGameInfo(); err != nil || info.ModPaths {
		t.Fatalf("the mods were put back before the vanilla launch's game ran: %+v, %v", info, err)
	}

	a.observeGame(true)
	a.observeGame(false)
	if info, err := install.ReadGameInfo(); err != nil || !info.ModPaths {
		t.Errorf("the mods were not put back after the session ended: %+v, %v", info, err)
	}
}
