package app

import (
	"time"

	"github.com/BabyLy233/mylock/internal/addons"
	"github.com/BabyLy233/mylock/internal/game"
)

// gamePoll is how often the process list is looked at. The game takes far
// longer than this to start or close, and a look is one pass over the process
// list, so the window follows it closely enough to keep its controls off.
const gamePoll = 2 * time.Second

// isGameRunning reports whether Deadlock is running right now. It is asked
// again where files are about to move rather than trusting the last look,
// because the game can start in the interval between the two.
func (a *app) isGameRunning() bool {
	if a.running == nil {
		return false
	}
	return a.running()
}

// watchGame follows the game for as long as the app runs. It is the only
// reader of the process list, so what the window shows and what a launch is
// followed by come from the same series of looks.
func (a *app) watchGame() {
	for range time.Tick(gamePoll) {
		a.observeGame(a.isGameRunning())
	}
}

// observeGame takes one look at whether the game is running and does what a
// change in that calls for: the mods page stops offering to switch anything
// while it runs, and a session started without mods puts them back when it
// ends.
func (a *app) observeGame(running bool) {
	a.mu.Lock()
	wasRunning := a.gameRunning
	a.gameRunning = running
	// A global switch-off ends any one-shot session: turning mods off clears
	// the pending session where it happens, and this keeps a stale one from
	// being followed if it somehow survives.
	if a.modsDisabled {
		a.vanillaPending, a.vanillaSeen = false, false
	}
	newlySeen := running && a.vanillaPending && !a.vanillaSeen
	if newlySeen {
		a.vanillaSeen = true
	}
	// Putting the mods back waits until the vanilla session's game has been
	// seen. A launch Steam has taken but not started yet is still coming, and
	// restoring the mods before it would load them in that launch. Once it has
	// been seen, the game being gone is the session ending -- including one
	// that ended while the app was closed.
	restore := a.vanillaPending && a.vanillaSeen && !running && !a.modsDisabled
	install, folder := a.install, a.profileFolder
	if restore {
		// Forgotten before the write rather than after it, so that a look
		// landing while that write is in flight cannot start a second one.
		a.vanillaPending, a.vanillaSeen = false, false
	}
	if !running {
		a.blocked = ""
	}
	// A game that has closed may have updated itself; the next frame checks
	// again rather than trusting a verdict from before it ran.
	if wasRunning && !running {
		a.healthEpoch++
		// The launch notice is about the session it started. Once that session
		// has been seen and has closed, the page saying the game was handed to
		// Steam would be about a launch that is over.
		a.launched = ""
	}
	a.mu.Unlock()

	switch {
	case newlySeen:
		// Written down so that a restart knows the game was really running.
		a.rememberSession()
	case restore && install == nil:
		// Nothing to restore without an installation, but the session is over
		// and no longer worth remembering.
		a.rememberSession()
	case restore:
		a.restoreMods(install, profileFor(install, folder))
		a.rememberSession()
	}

	if wasRunning != running {
		a.invalidate()
	}
}

// restoreMods puts the current profile's search paths back into the game's
// configuration after a session without mods has ended, so that the next
// launch, from the app or from Steam, loads them again.
func (a *app) restoreMods(install *game.Install, profile addons.Profile) {
	// Turning mods off globally is not a session to restore from: the game
	// stays vanilla until the user turns them back on. observeGame already
	// keeps a disabled app from getting here; this is the same guard at the
	// write itself.
	a.mu.Lock()
	disabled := a.modsDisabled
	a.mu.Unlock()
	if disabled {
		return
	}
	// The game may have updated while it ran, so the package is rebuilt from
	// the files as they are now before the paths are put back.
	a.profileWriteMu.Lock()
	a.refreshOverlay(install, profile)
	info, err := a.patchGameInfo(install, profile)
	a.profileWriteMu.Unlock()

	a.publish(func() {
		a.mu.Lock()
		defer a.mu.Unlock()
		if err != nil {
			a.restoreErr = "游戏已关闭，但没能恢复加载模组：" + err.Error()
			a.restored = ""
			return
		}
		a.gameInfo, a.gameInfoErr = info, ""
		a.restoreErr = ""
		a.restored = "游戏已关闭，已恢复加载模组。"
	})
}
