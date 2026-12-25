package app

import (
	"errors"
	"fmt"
	"log"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/BabyLy233/mylock/internal/addons"
	"github.com/BabyLy233/mylock/internal/game"
	"github.com/BabyLy233/mylock/internal/overlay"
)

// launchControls are the global mods switch and the one launch button, which
// the mods page's status bar shows on its left.
//
// The switch is the state, in gameinfo.gi as much as in the settings file:
// off means the game loads no mods, from this button, from Steam, or after a
// restart, until it is turned back on. The button only respects the switch;
// there is no second, one-session way to start without mods any more. What
// each of them is doing, and what it came to, is the status bar's chips rather
// than a line under them.
func (a *app) launchControls(s state) {
	mods := a.installed()
	// Nothing is started or switched while the mods are being switched or the
	// game's configuration is being written: both of those write that
	// configuration too, and two writers at once would leave whichever
	// finished last to say what the game loads.
	busy := s.launching || mods.reading || s.patching || s.gameRunning

	enabled := !s.modsDisabled
	launchTip := fmt.Sprintf("加载这 %d 个已启用的模组。", enabledCount(mods.list))
	if s.modsDisabled {
		launchTip = "以原版方式启动：不加载任何模组（「启用模组」开着时才会加载）。"
	}

	modsOn := ui.NewSignal(enabled)
	ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
		// Switch first and its caption after it, as the settings page's
		// switches do: the caption is plain text beside the control.
		ui.Switch(modsOn, "").
			Label("启用模组").
			Tooltip("开：游戏加载模组。关：游戏不加载任何模组，从 Steam 启动也一样，直到再打开。").
			Disabled(busy || s.modsSwitching).
			OnChange(func() { a.setModsEnabled(modsOn.Peek()) })
		ui.Text("启用模组").Style(style.FontSize(13))
		// The one thing the page is for, drawn as the primary action so it
		// reads as such beside the switch.
		launch := ui.PrimaryButton("").
			Label("启动游戏").
			Tooltip(launchTip).
			Disabled(busy).
			OnClick(func() { a.launch() })
		launch.Children(func() {
			actionIcon(iconPlay, "启动游戏")
		})
		if s.launching || s.modsSwitching {
			ui.Spinner()
		}
	})
}

// setModsEnabled turns the global switch. The write to gameinfo.gi is what
// changes the state: the field (and the settings file) only follow a write
// that landed, so a failure leaves the switch where it was and says why here,
// in the launch row's error line.
//
// Turning off ends any one-shot vanilla session left over from before the
// switch existed, so the game is not put back to loading mods when it exits;
// turning on writes the current profile's paths back, rebuilding the
// compatibility package the way the settings page's button does on its way.
func (a *app) setModsEnabled(on bool) {
	a.mu.Lock()
	install, folder := a.install, a.profileFolder
	busy := install == nil || a.launching || a.patching || a.reading || a.modsSwitching || a.gameRunning
	already := on == !a.modsDisabled
	if !busy && !already {
		a.modsSwitching = true
		a.modsToggleErr = ""
	}
	a.mu.Unlock()
	if busy || already {
		return
	}
	a.invalidate()

	go func() {
		// Asked again here rather than trusting the last look: the game can
		// start between the click and the write, and it is the one thing that
		// must not have its configuration changed underneath it.
		var info game.GameInfo
		var err error
		if a.isGameRunning() {
			err = errors.New("游戏正在运行，先退出游戏再切换模组。")
		} else if on {
			profile := profileFor(install, folder)
			a.profileWriteMu.Lock()
			a.refreshOverlay(install, profile)
			info, err = a.writeModPaths(install, profile)
			a.profileWriteMu.Unlock()
		} else {
			a.gameinfoMu.Lock()
			if _, vanillaErr := install.PatchGameInfoVanilla(); vanillaErr != nil {
				err = vanillaErr
			} else {
				info, err = install.ReadGameInfo()
			}
			a.gameinfoMu.Unlock()
			a.bumpHealth()
		}

		var message string
		if err != nil {
			message = err.Error()
		}
		a.publish(func() {
			a.mu.Lock()
			a.modsSwitching = false
			if err != nil {
				// Rolled back by not moving: modsDisabled still says what
				// gameinfo.gi holds, and the switch snaps back next frame.
				a.modsToggleErr = message
				a.mu.Unlock()
				return
			}
			a.modsDisabled = !on
			a.gameInfo, a.gameInfoErr = info, ""
			a.blocked = ""
			// Either direction supersedes a leftover one-shot session:
			// off, because the game must stay vanilla; on, because the
			// paths are written now.
			a.clearVanillaSession()
			a.mu.Unlock()
			a.rememberSession()
		})
	}()
}

// launch starts the game the way the switch says. It writes the game's
// configuration and runs Steam's launcher, both of which are the disk's and
// another process's, so it runs off the main thread.
func (a *app) launch() {
	a.mu.Lock()
	install, folder := a.install, a.profileFolder
	vanilla := a.modsDisabled
	// One launch at a time, and none while the mods are being switched: two
	// writers of the game's configuration would leave whichever finished last
	// to say what the game loads.
	busy := install == nil || a.launching || a.reading || a.patching || a.modsSwitching
	if !busy {
		a.launching = true
		a.launchErr, a.launched = "", ""
	}
	a.mu.Unlock()
	if busy {
		return
	}
	a.invalidate()

	go func() {
		var info game.GameInfo
		err := error(nil)
		// The launch writes the game's configuration too, and the running game
		// is the one thing that must not have it changed underneath it. Asked
		// again here rather than trusting the last look, which is up to a poll
		// old.
		if a.isGameRunning() {
			err = errors.New("游戏正在运行，先退出游戏再启动。")
		} else {
			info, err = a.prepareLaunch(install, profileFor(install, folder), vanilla)
			if err == nil {
				err = a.launchGame(install)
			}
		}

		var message string
		if err != nil {
			message = err.Error()
		}
		// Steam is what starts the game, so all there is to say about a request
		// it took is that it took it: whether the game then runs is Steam's to
		// say, and it says it in its own window.
		said := "游戏已交给 Steam 启动。"
		if vanilla {
			said = "游戏已交给 Steam 启动，这次不加载模组。"
		}

		a.publish(func() {
			a.mu.Lock()
			a.launching = false
			a.launchErr = message
			if err != nil {
				a.mu.Unlock()
				return
			}
			// What the launch left the configuration in is what the mods page
			// reads, so it is taken from the file rather than assumed: a launch
			// without mods is the one thing that turns them off.
			a.gameInfo, a.gameInfoErr = info, ""
			a.launched = said
			a.blocked = ""
			a.restored, a.restoreErr = "", ""
			// A launch follows the switch, so it starts no one-shot session
			// to restore from afterwards — and it cancels a leftover one
			// from before the switch existed, whose game this launch is
			// not. One loaded at startup is still followed by observeGame
			// until the first launch or switch supersedes it.
			a.vanillaPending, a.vanillaSeen = false, false
			a.healthEpoch++
			a.mu.Unlock()
			// Written down as well, so that closing the app before the game
			// does not lose track of the session.
			a.rememberSession()
		})
	}()
}

// prepareLaunch writes the game's configuration for a launch, and reports what
// state that left it in. The write is one at a time with the switches and the
// settings page's button, which write the same file.
func (a *app) prepareLaunch(install *game.Install, profile addons.Profile, vanilla bool) (game.GameInfo, error) {
	// A launch with mods rebuilds the compatibility package from the files as
	// they are now, under the same lock a manifest change takes. A rebuild that
	// fails leaves the old package removed, so the game falls back to the mod
	// files instead of mounting a fix for inputs that are no longer there.
	if !vanilla {
		a.profileWriteMu.Lock()
		prompt, rebuildErr := a.rebuildOverlayLocked(install, profile)
		a.profileWriteMu.Unlock()
		a.publishReview(prompt, rebuildErr)
		if rebuildErr != nil {
			log.Printf("rebuilding the compatibility overlay before launch: %v", rebuildErr)
			if err := overlay.Remove(overlayVPKPath(install, profile)); err != nil {
				log.Printf("removing the compatibility overlay: %v", err)
			}
		}
		// A launch with mods writes what the settings page's button writes, and
		// reports the state it left behind in the same way. Through the
		// guarded patch: a launch only gets here with the switch on, and the
		// guard is what keeps a race from writing the paths back.
		return a.patchGameInfo(install, profile)
	}
	a.gameinfoMu.Lock()
	defer a.gameinfoMu.Unlock()
	if _, err := install.PatchGameInfoVanilla(); err != nil {
		return game.GameInfo{}, err
	}
	return install.ReadGameInfo()
}
