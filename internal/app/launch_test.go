package app

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/BabyLy233/mylock/internal/game"
)

// launchable is a game with one mod in it, set up to load it, and a Steam to
// hand it to. It is the state both launches are tried from.
func launchable(t *testing.T) (*app, *game.Install, ui.Tester) {
	t.Helper()
	a := newApp()
	install, profile := fakeGame(t)
	addMod(t, profile, "snd-42", "voice.vpk")
	if err := profile.SetEnabled("snd-42", true); err != nil {
		t.Fatal(err)
	}
	// The game as the app finds it: set up to load the mods, which is what the
	// page reads before either launch is tried.
	info, err := patchGameInfo(install, profile)
	if err != nil {
		t.Fatal(err)
	}
	a.gameInfo = info
	// Starting Steam is not what the launch tests are about, so the hand-over
	// is recorded rather than performed.
	a.launchGame = func(*game.Install) error { return nil }
	return a, install, show(t, a, install, profile)
}

// launch clicks the launch button and waits for what it started.
func launch(t *testing.T, a *app, tt ui.Tester, button string) {
	t.Helper()
	if err := tt.Click(button); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the launch to finish", func() bool { return !a.state().launching })
	tt.Frame()
}

// turnModsOff flips the global switch off and waits for its write.
func turnModsOff(t *testing.T, a *app) {
	t.Helper()
	a.setModsEnabled(false)
	waitFor(t, "the mods to be switched off", func() bool { return !a.state().modsSwitching })
}

// Starting the game with mods leaves the game told to load the directories the
// profile's mods are in, and hands it to Steam.
func TestLaunchingWithModsWritesTheModPaths(t *testing.T) {
	a, install, tt := launchable(t)

	launch(t, a, tt, "启动游戏")

	if !tt.HasText("游戏已交给 Steam 启动") {
		t.Errorf("the page does not say the game was handed over: %q", tt.Texts())
	}
	info, err := install.ReadGameInfo()
	if err != nil {
		t.Fatal(err)
	}
	if !info.ModPaths || !info.Markers {
		t.Errorf("the game is not set up to load mods: %+v", info)
	}
	if got := a.state().gameInfo; !got.ModPaths {
		t.Errorf("the app does not report the game as set up: %+v", got)
	}
}

// Starting with the switch off puts the game back the way it shipped before
// Steam is asked for anything, and leaves the switch off afterwards.
func TestLaunchingWithoutModsPutsTheGameBackToVanilla(t *testing.T) {
	a, install, tt := launchable(t)
	turnModsOff(t, a)

	launch(t, a, tt, "启动游戏")

	if !tt.HasText("这次不加载模组") {
		t.Errorf("the page does not say the mods were left out: %q", tt.Texts())
	}
	info, err := install.ReadGameInfo()
	if err != nil {
		t.Fatal(err)
	}
	if info.ModPaths {
		t.Error("the game is still told to search the mod directories")
	}
	data, err := os.ReadFile(install.GameInfoPath())
	if err != nil {
		t.Fatal(err)
	}
	for _, gone := range []string{"citadel/addons", "// Deadlock Mod Manager - Start"} {
		if strings.Contains(string(data), gone) {
			t.Errorf("gameinfo.gi still holds %q:\n%s", gone, data)
		}
	}
}

// What starting the game comes to is the installation being handed to Steam,
// which is the whole of what the app asks for.
func TestLaunchingHandsSteamTheGamesAddress(t *testing.T) {
	a, install, tt := launchable(t)
	var started *game.Install
	a.launchGame = func(got *game.Install) error {
		started = got
		return nil
	}

	launch(t, a, tt, "启动游戏")

	if started != install {
		t.Errorf("Steam was handed %+v, want the game at %q", started, install.GamePath)
	}
}

// A launch Steam could not be asked for says why, in the launcher's own words:
// nothing else knows what went wrong.
func TestTheLaunchSaysWhySteamCouldNotBeAsked(t *testing.T) {
	a, _, tt := launchable(t)
	a.launchGame = func(*game.Install) error { return errors.New("no handler for steam://") }

	launch(t, a, tt, "启动游戏")

	if !tt.HasText("no handler for steam://") {
		t.Errorf("the page does not say why the game did not start: %q", tt.Texts())
	}
	if tt.HasText("游戏已交给 Steam 启动") {
		t.Errorf("a launch that failed is reported as having worked: %q", tt.Texts())
	}
}

// A launch without mods writes the paths out of the game's configuration on
// purpose, which is not a game update having detached them: the page says the
// mods are left out, not that something is broken.
func TestLaunchingWithoutModsDoesNotWarnAboutDetachedMods(t *testing.T) {
	a, _, tt := launchable(t)
	if tt.HasText("游戏没有在加载模组目录") {
		t.Fatalf("the warning is up before the launch: %q", tt.Texts())
	}
	turnModsOff(t, a)
	tt.Frame()
	// Off on purpose is said as off, not as something having broken.
	if tt.HasText("游戏没有在加载模组目录") {
		t.Fatalf("switching mods off warns about detached mods: %q", tt.Texts())
	}

	launch(t, a, tt, "启动游戏")
	tt.Frame()

	if !tt.HasText("这次不加载模组") {
		t.Errorf("the page does not say the mods were left out: %q", tt.Texts())
	}
	if tt.HasText("游戏没有在加载模组目录") {
		t.Errorf("a launch without mods is reported as mods detached: %q", tt.Texts())
	}
}
