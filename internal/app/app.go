// Package app builds MyLock's window: the state it shows, the pages that show
// it, and the work behind them. The interface is Go, drawn by Mygo on the GPU,
// with no web page and no webview.
//
// The package owns every page the window can reach -- the installed mods, the
// store, the settings -- and the background work they start: catalogue
// requests, downloads, the update check and the game's process list. The
// domain packages under internal/ do the work itself; this one puts it on
// screen and keeps it on the main thread.
package app

import (
	"cmp"
	"errors"
	"fmt"
	"log"
	"maps"
	"os"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
	"github.com/egoist/mygo/plugins/updater/native"
	"github.com/egoist/mygo/ui"

	"github.com/BabyLy233/mylock/internal/about"
	"github.com/BabyLy233/mylock/internal/addons"
	"github.com/BabyLy233/mylock/internal/config"
	"github.com/BabyLy233/mylock/internal/download"
	"github.com/BabyLy233/mylock/internal/game"
	"github.com/BabyLy233/mylock/internal/gb"
	"github.com/BabyLy233/mylock/internal/heroart"
	"github.com/BabyLy233/mylock/internal/imagecache"
	"github.com/BabyLy233/mylock/internal/modhealth"
	"github.com/BabyLy233/mylock/internal/proxy"
	"github.com/BabyLy233/mylock/internal/source2"
	portoverlay "github.com/BabyLy233/mylock/third_party/deadlock-mod-manager/port/overlay"
)

// app is the state the window shows. The view builds the interface from it on
// the main thread, whenever the window needs a frame.
type app struct {
	router *ui.Router
	win    *mygo.Window

	// configPath is the settings file, empty when the platform has no config
	// directory, in which case the app runs but remembers nothing.
	configPath string

	// pathInput is the text of the settings page's field. The view binds it
	// directly, so that an edit is not lost to the rebuilds of one event. Only
	// the main thread touches it; a goroutine is handed its value instead.
	pathInput string

	// list keeps the mod list's place and its keyboard focus across the
	// rebuilds that a switch being flipped causes.
	list ui.ListState
	// modsGrid does the same for the grid layout, which has a place of its
	// own, so that switching between the two does not lose either.
	modsGrid ui.GridState
	// deleteAsk is the mod the confirmation dialog is open for, empty when it
	// is closed. Only the main thread touches it.
	deleteAsk string
	// modsSelected is the set of mods the user has checked on the mods page
	// for a batch switch, keyed by mod id. It lives here rather than in the
	// view so that a rebuild -- and switching between the list and the grid --
	// keeps it. Guarded by mu like the rest of the published state, because a
	// batch result publishes a fresh list that stale ids are pruned against.
	modsSelected map[string]bool
	// bulkConflict is why the last batch enable was turned away: the same-hero
	// skins it would have left enabled at once, spelled out for the dialog.
	// Empty when nothing is waiting. Guarded by mu, because the batch runs on
	// a goroutine and publishes it back.
	bulkConflict string
	// modsSelecting is whether the mods page is in selection mode: while it
	// is, a mod's own controls stand down and clicking anywhere on its row or
	// card toggles its checkbox instead. Only the main thread touches it.
	modsSelecting bool
	// modsQuery is the mods page's local search text, and modsQueryHandle is
	// its focus binding, so Ctrl+A and Escape can tell a keystroke meant for
	// the search box from one meant for the page. Both are main-thread only;
	// the query is not remembered between runs.
	modsQuery       string
	modsQueryHandle ui.Handle
	// disableAllAsk is whether the confirmation for turning every enabled mod
	// off is open. Only the main thread touches it.
	disableAllAsk bool
	// heroAsk is the mod whose hero the assignment dialog is open for, empty
	// when it is closed, and heroChoice is the option the dialog shows as
	// chosen. Only the main thread touches them.
	heroAsk    string
	heroChoice string
	heroOpen   bool
	// filesAsk is the mod whose installed-file dialog is open, empty when it is
	// closed. files is what the profile says the mod has, filesPicked which of
	// them the user has checked, and filesBusy, filesApplying and filesErr the
	// state of reading or applying them. Only the main thread touches them.
	filesAsk      string
	files         []addons.InstalledFile
	filesPicked   map[string]bool
	filesBusy     bool
	filesApplying bool
	filesErr      string
	// updateAsk is the mod whose update-file dialog is open, empty when it is
	// closed. updateOffered is what the last check found the author offering,
	// updatePicked which of them the user has checked, and updateErr why the
	// choice could not be taken. Guarded by mu like the file dialog's state,
	// because a test reads it from another goroutine.
	updateAsk     string
	updateOffered []gb.File
	updatePicked  map[int]bool
	updateErr     string
	// skins is the skins page's state.
	skins *skinsPage
	// profilesOpen is whether the profile manager is open, newProfileOpen the
	// dialog for a new one, and profileDeleteAsk the folder whose deletion is
	// being confirmed. Only the main thread touches them.
	profilesOpen     bool
	newProfileOpen   bool
	profileDeleteAsk string
	newProfileName   string
	newProfileDesc   string

	// catalogue reads GameBanana, which is where the store's mods come from.
	catalogue *gb.Client
	// heroArt reads the game's asset API for the portraits the skins page shows
	// beside each hero.
	heroArt *heroart.Client
	// downloads fetches a mod's archive, checking it against what the API says
	// it should be.
	downloads *download.Client
	// thumbnails holds the store's pictures, which are fetched and decoded off
	// the main thread.
	thumbnails *images
	// imageCache is where those pictures are kept between runs, under the
	// platform's cache directory. It is nil when there is no such directory.
	imageCache *imagecache.Cache
	// store is the mod store page's state.
	store *store
	// transfers are the installs and updates in flight, with the window that
	// shows every file of them.
	transfers *transferManager

	// mu guards what the lookups publish for the view to read, and the
	// appearance, which a save reads from a goroutine.
	mu sync.Mutex
	// settingsMu keeps one write of the settings file at a time: a launch and
	// a path change can both save, and the file is replaced whole.
	settingsMu sync.Mutex
	// profilesMu does the same for the profiles file, which a scan, a switch
	// and a deletion can all write.
	profilesMu sync.Mutex
	// libraryMu keeps one write of the library file at a time: an install and
	// a lookup can both add to it.
	libraryMu sync.Mutex
	// gameinfoMu keeps one read of the profile and write of the game's
	// configuration together: a switch and a session's mods being put back can
	// both do it, and the paths the later write puts down must be the profile
	// as it is then.
	gameinfoMu sync.Mutex
	// profileWriteMu keeps one change to a profile's files and manifest at a
	// time. Installs and updates run together now, so two of them finishing at
	// once must not write the same .dmm.json; a switch, a deletion and an
	// install are serialized by it as well.
	profileWriteMu sync.Mutex
	theme          mygo.ThemeSource
	// modsLayout is how the mods page shows the installed mods: "list" or
	// "grid". It is kept in config.json beside the appearance.
	modsLayout string
	// modsSort is the order the mods page shows the installed mods in: "name"
	// or "installed". It is kept in config.json beside the layout.
	modsSort string
	// modsEnabledOnly narrows the mods page to the mods the game is loading.
	// It is kept in config.json beside the layout; a file without the field
	// reads back as showing everything, which is the first run's state.
	modsEnabledOnly bool
	// modsUpdatableOnly narrows the mods page to the mods the last update check
	// found a new version for. It is deliberately not saved: before the first
	// check nothing is known to be updatable, so a remembered filter would make
	// the page open empty until a check ran, which reads as having lost the
	// mods. Guarded by mu with the rest of what the view reads.
	modsUpdatableOnly bool
	// fileservers is the GameBanana download servers last read, with the ones
	// that are up first. fileserversBusy and fileserversErr are the state of
	// the read, and fileserversTried says one has been started, so that the
	// settings page does not ask again on every frame.
	fileservers      []gb.Fileserver
	fileserversBusy  bool
	fileserversErr   string
	fileserversTried bool
	// fileserverPreference is which server downloads use: "default", "auto",
	// or a server's id. fileserverLatency is the last round trip measured to
	// each server, by id, and probingFileservers is set while that is running.
	fileserverPreference string
	fileserverLatency    map[string]int64
	probingFileservers   bool
	// proxyConfig is the saved proxy every network request goes through. The
	// proxy* fields below it are the settings page's draft, which is saved as
	// one; only the main thread touches those.
	proxyConfig   proxy.Config
	proxyEnabled  bool
	proxyProtocol string
	proxyHost     string
	proxyPort     string
	proxyAuth     bool
	proxyUsername string
	proxyPassword string
	proxyNoProxy  string
	proxyTesting  bool
	proxyNotice   string
	proxyErr      string
	looking       bool
	browsing      bool
	reading       bool
	patching      bool
	pinned        string
	install       *game.Install
	lookErr       string
	mods          []addons.Mod
	modsErr       string
	// profiles are the named profiles beside the default one, and
	// profileFolder is the one in use, empty for the default profile.
	// profilePresent is which folders the last scan found on disk, so a
	// profile whose folder has gone is shown as missing rather than dropped.
	profiles       []config.Profile
	profileFolder  string
	profilePresent map[string]bool
	profilesErr    string
	// library is what the app knows about installed mods by their id, which
	// the manifest does not carry: their name, author and picture.
	// libraryBusy is the ids being looked up, so that a lookup on its way is
	// not started again on the next read.
	library     map[string]config.ModInfo
	libraryBusy map[string]bool

	// The update check: what the catalogue last said about the installed mods,
	// when it was last asked, and what that request left behind. updates is
	// keyed by mod id, the way the manifest and the library are. autoChecked
	// says the one check the mods page makes by itself has been made.
	updates     map[string]gb.UpdateSnapshot
	checkedAt   time.Time
	autoChecked bool
	checking    bool
	checkErr    string

	gameInfo    game.GameInfo
	gameInfoErr string
	// health is the compatibility check's state: the last report, the check in
	// flight and the compatibility write it may be running. healthEpoch is
	// bumped by anything that changes the inputs, and a check started under an
	// older epoch is not published.
	health      healthRuntime
	healthEpoch uint64
	// gameIndex caches the game's VPK index between checks, keyed by citadel
	// directory, so a second check does not rescan every archive.
	gameIndexMu   sync.Mutex
	gameIndexPath string
	gameIndex     *source2.GameIndex
	// The launch in flight, if there is one: why it could not be started, and
	// what came of the last one that was.
	launching bool
	launchErr string
	launched  string

	// running is how the app asks whether Deadlock is running. It is a field
	// so that a test can answer instead of the process list.
	running func() bool
	// launchGame hands the game's address to Steam. It is a field so that a
	// test can see the launch instead of starting Steam.
	launchGame func(*game.Install) error
	// openDir shows a directory in the file manager. It is a field so that a
	// test can see which one was asked for instead of a file manager opening.
	openDir func(dir string) error
	// gameRunning is whether the last look at the process list found the game,
	// which is what the window is drawn from.
	gameRunning bool
	// vanillaPending and vanillaSeen belong to a launch without mods: the game
	// was last asked to start without them, and whether that launch's process
	// has been seen. Once it has been seen and then goes away, the game is put
	// back to loading the mods.
	vanillaPending bool
	vanillaSeen    bool
	// modsDisabled is the global switch in the launch row: while it is set the
	// game is told to load none of this profile's mods, and no mod switch,
	// install, update or profile change writes the mod directories back. It is
	// the reverse of the persisted flag's default (see config.ModsDisabled),
	// so a fresh app has mods on.
	modsDisabled bool
	// modsSwitching is set while that switch's write to gameinfo.gi is in
	// flight, and modsToggleErr is why the last one did not take. A failed
	// write leaves modsDisabled where it was.
	modsSwitching bool
	modsToggleErr string
	// blocked is why the last switching or installing was not done, which is
	// what a game that started in the meantime leaves behind. restored and
	// restoreErr are what putting the mods back after a vanilla session came to.
	blocked    string
	restored   string
	restoreErr string
	// cacheBusy is set while the picture cache is being cleared, and cacheErr
	// is why that failed.
	cacheBusy bool
	cacheErr  string
	// allowMultipleSkins is whether one hero may wear several skins at once,
	// and skipSkinConflictWarning whether installing a skin does not ask about
	// one already enabled. Both are settings, kept in config.json.
	allowMultipleSkins      bool
	skipSkinConflictWarning bool
	// appUpdates is the update plugin's surface, set before the window opens.
	// A zero value means this build has no updater, as in tests.
	appUpdates updaterHooks
	// heroNames is the heroes the catalogue's Skins tree lists, with
	// heroNamesBusy and heroNamesErr the state of that read. heroNamesTried
	// says it has been asked at least once, so the window does not ask on
	// every frame; a failed read falls back to the hardcoded roster.
	heroNames      []string
	heroNamesBusy  bool
	heroNamesErr   string
	heroNamesTried bool
	// heroArts maps a hero's canonical name to the address of its portrait,
	// read from the game's asset API. heroArtsBusy and heroArtsTried are the
	// state of that read. It is decoration: a hero the assets do not know, or
	// a read that failed, leaves the name's initials where the portrait would
	// be.
	heroArts      map[string]string
	heroArtsBusy  bool
	heroArtsTried bool
}

// state is what the view reads about the game directory, taken in one lock.
type state struct {
	// looking is set while a lookup runs.
	looking bool
	// browsing is set while the system's directory picker is open.
	browsing bool
	// pinned is the directory the user chose, empty when the app detects the
	// game through Steam instead.
	pinned string
	// install is the installation in use, nil until a lookup succeeds.
	install *game.Install
	// lookErr is why the last lookup did not produce one, empty when it did.
	lookErr string
	// gameInfo is the state of the game's configuration, which says whether
	// the game is set up to load mods at all.
	gameInfo game.GameInfo
	// gameInfoErr is why that could not be read or written.
	gameInfoErr string
	// patching is set while the game's configuration is being written.
	patching bool
	// launching is set while the game is being started, and the other two are
	// why it could not be and what came of it.
	launching bool
	launchErr string
	launched  string
	// gameRunning is whether the last look at the process list found the game,
	// which is when the mods must be left alone.
	gameRunning bool
	// vanillaPending reports that the last launch was made without mods, so
	// the paths missing from the game's configuration are on purpose.
	vanillaPending bool
	// modsDisabled is the global switch: the game loads no mods at all while
	// it is set, and the missing mod paths are on purpose, as they are for a
	// vanillaPending session. modsSwitching and modsToggleErr are that
	// switch's write in flight, and why the last one did not take.
	modsDisabled  bool
	modsSwitching bool
	modsToggleErr string
	// blocked is why the last switching or installing was not done, and
	// restored and restoreErr are what putting the mods back after a vanilla
	// session came to.
	blocked    string
	restored   string
	restoreErr string
	// cacheBusy is set while the picture cache is being cleared, and cacheErr
	// is why that failed.
	cacheBusy bool
	cacheErr  string
	// theme is the appearance in effect, which the settings page shows as the
	// chosen segment.
	theme mygo.ThemeSource
	// modsLayout is how the mods page shows the installed mods, "list" or
	// "grid", which its segmented control shows as the chosen segment.
	modsLayout string
	// modsSort is the order the mods page shows the installed mods in,
	// "name" or "installed", which its segmented control shows as the chosen
	// segment.
	modsSort string
	// modsEnabledOnly narrows the mods page to enabled mods.
	modsEnabledOnly bool
	// modsUpdatableOnly narrows the mods page to the mods with an update.
	modsUpdatableOnly bool
	// modsSelecting is whether the mods page is in selection mode.
	modsSelecting bool
	// fileservers are the download servers last read, the preference downloads
	// use, the last latency measured to each server, and whether a read or a
	// measurement is running.
	fileservers          []gb.Fileserver
	fileserversBusy      bool
	fileserversErr       string
	fileserverPreference string
	fileserverLatency    map[string]int64
	probingFileservers   bool
	// allowMultipleSkins is whether one hero may wear several skins at once,
	// and skipSkinConflictWarning whether installing one asks about a skin the
	// hero is already wearing.
	allowMultipleSkins      bool
	skipSkinConflictWarning bool
}

// themeSources are the appearances the settings page offers, in the order it
// offers them, and themeLabels names them.
var (
	themeSources = []mygo.ThemeSource{mygo.ThemeSystem, mygo.ThemeLight, mygo.ThemeDark}
	themeLabels  = []string{"跟随系统", "浅色", "深色"}
)

// The ways the mods page can show the installed mods. The list gives each mod
// a row of text and the actions beside it; the grid shows their pictures, which
// puts more of them in view at once.
const (
	modsLayoutList = "list"
	modsLayoutGrid = "grid"
)

// modsLayouts are those ways in the order the page's segmented control offers
// them, and modsLayoutLabels names them.
var (
	modsLayouts      = []string{modsLayoutList, modsLayoutGrid}
	modsLayoutLabels = []string{"列表", "网格"}
)

// modsLayoutIndex reads a saved layout into the segment chosen. A value the
// page does not know -- a file edited by hand, or one left by a version that
// spelled it differently -- shows the list, which is what a first run gets.
func modsLayoutIndex(saved string) int {
	return max(slices.Index(modsLayouts, saved), 0)
}

// The orders the mods page can show the installed mods in. The name is the
// default because it depends on nothing but the mod's title: turning a mod on
// or off cannot move it, so a click that was aimed at one row cannot land on
// another. The install time is for finding what was added last.
const (
	modsSortName      = "name"
	modsSortInstalled = "installed"
)

// modsSorts are those orders in the order the page's segmented control offers
// them, and modsSortLabels names them.
var (
	modsSorts      = []string{modsSortName, modsSortInstalled}
	modsSortLabels = []string{"按名称", "按安装时间"}
)

// modsSortIndex reads a saved order into the segment chosen. A value the page
// does not know -- a file edited by hand, or one left by a version that
// spelled it differently -- shows the name, which is what a first run gets.
func modsSortIndex(saved string) int {
	return max(slices.Index(modsSorts, saved), 0)
}

// sortedMods returns the mods in the order the page shows them. Neither order
// looks at whether a mod is enabled or where it falls in the game's load
// order, which is what kept a flip of a switch from moving the row it was on.
func sortedMods(mods []addons.Mod, infos map[string]config.ModInfo, mode string) []addons.Mod {
	list := slices.Clone(mods)
	slices.SortStableFunc(list, func(a, b addons.Mod) int {
		if mode == modsSortInstalled && !a.Modified.Equal(b.Modified) {
			// Newest first. A mod with no files on disk has no install time,
			// so it goes last rather than first.
			switch {
			case a.Modified.IsZero():
				return 1
			case b.Modified.IsZero():
				return -1
			}
			return b.Modified.Compare(a.Modified)
		}
		an, bn := strings.ToLower(modName(a.ID, infos[a.ID])), strings.ToLower(modName(b.ID, infos[b.ID]))
		// Two mods of one name keep a fixed order, and so do the reads that
		// follow a switch.
		return cmp.Or(cmp.Compare(an, bn), cmp.Compare(a.ID, b.ID))
	})
	return list
}

// modName is the name the page shows a mod by: what the library calls it, or
// its id when the library does not know it.
func modName(id string, info config.ModInfo) string {
	if info.Name != "" {
		return info.Name
	}
	return id
}

// themeSource reads the appearance to run in out of what was saved. A value
// that is not one of them -- a file edited by hand, or one left by a version
// that spelled it differently -- follows the system rather than failing.
func themeSource(saved string) mygo.ThemeSource {
	if source := mygo.ThemeSource(saved); slices.Contains(themeSources, source) {
		return source
	}
	return mygo.ThemeSystem
}

// modsState is what the view reads about the mods of the profile, taken in one
// lock.
type modsState struct {
	// list holds the mods in the profile's own order, the enabled ones in the
	// order the game loads them. The page sorts it for display rather than
	// showing this order, so that a switch cannot move the row it is on.
	list []addons.Mod
	// err is why the profile could not be read, empty when it could.
	err string
	// reading is set while a read or a switch being flipped is in flight.
	reading bool
}

func newApp() *app {
	a := &app{
		router:     ui.NewRouter("/mods"),
		catalogue:  gb.New(),
		heroArt:    heroart.New(),
		downloads:  download.New(),
		thumbnails: newImages(),
		running:    game.Running,
		launchGame: func(install *game.Install) error { return install.Launch() },
		openDir:    mygo.Shell.OpenPath,
	}
	a.store = newStore(a)
	a.skins = newSkinsPage(a)
	a.transfers = newTransferManager(a)
	// The proxy editor starts out with the values a first run shows. start
	// replaces them with what the settings file holds.
	a.proxyProtocol = proxy.HTTP
	a.proxyHost = defaultProxyHost
	a.proxyPort = "8080"
	return a
}

func (a *app) view(c *ui.Context) {
	a.paint(c)
	ui.Row(c).Fill().AlignItems(ui.Stretch).Children(func() {
		a.sidebar(c)
		// What a download is doing stays in the sidebar rather than above the
		// page: it outlasts the page it was started from, and the sidebar is
		// where the user looks for it. The window it opens carries the rest.
		ui.Column(c).Grow(1).Children(func() {
			a.router.View(c, func(r *ui.Route) {
				switch {
				case r.Match("/mods"):
					r.Title("模组管理")
					a.modsPage(c)
				case r.Match("/store"):
					r.Title("模组商店")
					a.store.view(c)
				case r.Match("/skins"):
					r.Title("角色皮肤")
					a.skins.view(c)
				case r.Match("/settings"):
					r.Title("设置")
					a.settingsPage(c)
				default:
					ui.Text(c, "没有这个页面").Padding(24)
				}
			})
		})
	})
}

// sidebarWidth is the room the navigation column keeps.
const sidebarWidth = 224

// sidebar lists the pages, with the build and a link to its source below
// them. The column is what puts the footer at the bottom: the sidebar itself
// scrolls when the pages do not fit.
//
// The brand row and the section labels give the column a top-to-bottom
// hierarchy instead of four bare words: the mark, the product name, grouped
// destinations with icons, then the download panel and the build footer.
func (a *app) sidebar(c *ui.Context) {
	t := c.Theme()
	page := a.router.Path()
	ui.Column(c).Width(sidebarWidth).Shrink(0).Background(t.Surface).
		BorderWidth(0, 1, 0, 0).BorderColor(t.Border).Children(func() {
		ui.Row(c).FillWidth().Padding(14, 14, 10, 14).Gap(10).AlignItems(ui.Center).
			Children(func() {
				ui.Box(c).Size(36, 36).Center().Children(func() {
					if bitmap := appIcon(); bitmap != nil {
						ui.Image(c, bitmap).Size(36, 36).Fit(ui.Contain)
					} else {
						ui.Icon(c, brandMark()).Size(20, 20).TextColor(t.Accent)
					}
				})
				ui.Column(c).Grow(1).Gap(0).Children(func() {
					ui.Text(c, "MyLock").FontSize(15).Bold()
					ui.Text(c, "Deadlock 模组管理").FontSize(11).TextColor(t.TextMuted)
				})
			})
		ui.Sidebar(c, &page, func() {
			ui.SidebarSection(c, "资源", nil, func() {
				ui.SidebarItem(c, "/mods", iconMods(), "模组管理")
				ui.SidebarItem(c, "/store", iconStore(), "模组商店")
				ui.SidebarItem(c, "/skins", iconSkins(), "角色皮肤")
			})
			ui.SidebarSection(c, "应用", nil, func() {
				ui.SidebarItem(c, "/settings", iconSettings(), "设置")
			})
		}).FillWidth().Grow(1).OnChange(func() {
			a.router.Push(page)
		})
		a.transfersPanel(c)
		a.sidebarFooter(c)
	})
}

// sidebarFooter says which build is running and opens its repository. The
// version is the one the build carries, and the hash is what a bug report
// needs to name the exact commit.
func (a *app) sidebarFooter(c *ui.Context) {
	t := c.Theme()
	version := about.Version
	if version == "" {
		version = "dev"
	}
	ui.Column(c).FillWidth().Shrink(0).Children(func() {
		dividerLine(c)
		ui.Row(c).FillWidth().Padding(12, 14).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).Gap(1).Children(func() {
				ui.Text(c, "MyLock "+version).FontSize(12).Bold().MaxLines(1).Ellipsis("…")
				ui.Text(c, about.Commit()).FontSize(11).TextColor(t.TextMuted).
					MaxLines(1).Ellipsis("…")
			})
			a.githubButton(c)
		})
	})
}

// githubButton opens the project's page, drawn as its mark rather than as a
// word so that it stays out of the way of the build it sits beside.
func (a *app) githubButton(c *ui.Context) {
	const label = "在 GitHub 上打开 MyLock"
	iconButton(c, githubMark, label, label, func() { c.OpenURL(projectURL) })
}

// modsPage lists the mods installed in the game in an order of the page's own
// -- by name unless the user chose the install time -- with a switch on each to
// turn it on or off. The order deliberately does not follow the game's load
// order, which moves a mod the moment its switch is flipped.
func (a *app) modsPage(c *ui.Context) {
	// Asking here rather than only when the button is pressed is what keeps the
	// list current: the check stands for its time, so the several rebuilds of
	// one frame and the redraws after it ask at most once in a while.
	a.maybeCheckUpdates()
	a.maybeCheckHealth()
	s := a.state()
	mods := a.installed()
	profiles := a.profileStateNow()
	infos := a.modInfos()
	health := a.healthState()
	// The page orders the mods itself rather than showing the game's load
	// order: an order that changes with a switch is one a click can land in
	// the wrong row of.
	list := sortedMods(mods.list, infos, s.modsSort)
	ups := a.updateState()
	updates := updateCount(mods.list, infos, ups.snapshots)
	active := a.transfers.activeByMod()
	// The filter narrows only what is shown. The health and update checks
	// above already read the whole profile, and the selection keeps ids the
	// filter hides, so neither is disturbed by searching. "Updatable" is the
	// same verdict the badges are drawn from, so the two cannot disagree.
	filtered := a.filterMods(list, infos, func(mod addons.Mod, info config.ModInfo) bool {
		return a.modWorkFor(mod, info, ups.snapshots, active).hasUpdate
	})

	a.deleteDialog(c)
	a.bulkConflictDialog(c)
	a.disableAllDialog(c)
	// Ctrl+A checks everything showing and Escape leaves selection mode. The
	// search box keeps both keys while it has the focus, so typing in it is
	// never mistaken for a page shortcut.
	searchFocused := a.modsQueryHandle.Focused(c)
	c.OnWindowShortcut(ui.Cmd, ui.KeyA, func() {
		if !searchFocused {
			a.selectAllVisible(filtered)
		}
	})
	c.OnWindowShortcut(0, ui.KeyEscape, func() {
		if !searchFocused && a.modsSelecting {
			a.exitSelectionMode()
		}
	})
	a.profilesDialog(c)
	a.newProfileDialog(c)
	a.profileDeleteDialog(c)
	a.heroDialog(c)
	a.filesDialog(c)
	a.updateFilesDialog(c)
	a.compatibilityDialog(c)

	ui.Column(c).Fill().Padding(24, 24, 18, 24).Gap(14).Children(func() {
		// The title row holds the page's name and the profile it is about,
		// which is the one setting that changes what everything below shows.
		ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "模组管理").FontSize(24).Bold()
			ui.Spacer(c)
			a.modsProfileMenu(c, profiles)
		})
		// The fixed status bar: the main action on the left, and one line of
		// chips on the right that says how things stand. Everything the page
		// used to say in loose lines under the buttons -- what failed, what is
		// running, what can be updated -- is one of those chips.
		a.statusBar(c, s, a.modsStatusChips(c, s, mods, profiles, ups, updates))
		// The tools that narrow or bulk-act on the list stay out here, where
		// they are one click away; the rarer view and maintenance switches are
		// in the two menus at its end.
		a.modsToolsRow(c, s, mods, ups)
		// The list takes the rest of the page and scrolls itself; the batch bar
		// for a selection floats over its bottom rather than pushing it down.
		ui.Box(c).Grow(1).Children(func() {
			a.modsContent(c, s, mods, filtered, infos, health, ups, active, updates)
			a.modsBatchBar(c, s, mods)
		})
		a.modsFooter(c, s, profiles, mods, filtered)
	})
}

// modsProfileMenu is the title bar's profile dropdown: the profile in use, and
// under it every profile the app knows, the current one ticked. Choosing one
// switches to it, which is what the manager's dialog does with more ceremony.
func (a *app) modsProfileMenu(c *ui.Context, profiles profileState) {
	label := "配置档：" + profileDisplayName(profiles.folder, profiles.profiles)
	ui.PopoverMenuButton(c, label, func(m *ui.Menu) {
		if m.Item(defaultProfileName).Radio(profiles.folder == "").Chosen() {
			a.switchProfile("")
		}
		for _, profile := range profiles.profiles {
			name := profile.Name
			if name == "" {
				name = profileNameFromFolder(profile.Folder)
			}
			if m.Item(name).Radio(profile.Folder == profiles.folder).Chosen() {
				a.switchProfile(profile.Folder)
			}
		}
	}).Label("切换配置档").
		Tooltip("切换游戏加载的配置档。").
		Disabled(profiles.busy)
}

// modsToolsRow is the line of tools above the mods: the local filter, the way
// into selection mode, 全部停用, and at its end the two menus that hold the
// rest. It is always there, so the controls do not move as the page changes
// state; what cannot be used is disabled instead of hidden.
func (a *app) modsToolsRow(c *ui.Context, s state, mods modsState, ups updatesState) {
	noInstall := s.install == nil || s.looking
	// Wrapping rather than squeezing: at a narrow window the menus this row
	// ends with move to a second line instead of being pushed past the edge.
	ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Wrap().Children(func() {
		// The search field takes what the buttons do not need: at a narrow
		// window it gives width up rather than pushing the menus off the row,
		// which is what a fixed width did.
		ui.TextInput(c, &a.modsQuery).
			Grow(1).MaxWidth(280).MinWidth(120).
			Placeholder("搜索模组（名称 / 作者 / 角色）…").
			Label("搜索模组").
			Bind(&a.modsQueryHandle)
		onlyEnabled := s.modsEnabledOnly
		ui.Checkbox(c, &onlyEnabled, "只看已启用").
			Label("只看已启用模组").
			Shrink(0).
			OnChange(func() { a.setModsEnabledOnly(onlyEnabled) })
		// The answer to "which of these do I actually have to click": the
		// count in the status bar says how many there are, this shows them.
		onlyUpdatable := s.modsUpdatableOnly
		ui.Checkbox(c, &onlyUpdatable, "只看可更新").
			Label("只看需要更新的模组").
			Shrink(0).
			OnChange(func() { a.setModsUpdatableOnly(onlyUpdatable) })
		selectLabel := "选择"
		if a.modsSelecting {
			selectLabel = "退出选择"
		}
		selectButton := ui.Button(c, "").
			Label("选择模组").
			Tooltip("进入选择模式：点卡片任意位置即可勾选，Ctrl+A 全选当前显示，Esc 退出。").
			Shrink(0).
			Disabled(noInstall || len(mods.list) == 0).
			OnClick(func() {
				if a.modsSelecting {
					a.exitSelectionMode()
				} else {
					a.modsSelecting = true
				}
			})
		selectButton.Children(func() { actionIcon(c, iconCheck, selectLabel) })
		// Turning everything off is the one bulk action that needs no
		// selection, and the one a game update makes people want. There is no
		// 全部启用 to match it: it would light several of one hero's skins.
		enabled := enabledCount(mods.list)
		disableAll := ui.Button(c, "").
			Label("全部停用模组").
			Tooltip(fmt.Sprintf("停用全部 %d 个已启用的模组。", enabled)).
			Shrink(0).
			Disabled(enabled == 0 || mods.reading || s.gameRunning || noInstall).
			OnClick(func() { a.disableAllAsk = true })
		disableAll.Children(func() { actionIcon(c, iconClose, "全部停用") })
		ui.Spacer(c)
		a.modsViewMenu(c, s)
		a.modsMoreMenu(c, s, mods, ups)
	})
}

// modsViewMenu holds how the mods are shown: the layout and the order.
func (a *app) modsViewMenu(c *ui.Context, s state) {
	current := modsLayoutIndex(s.modsLayout)
	ui.PopoverMenuButton(c, "视图", func(m *ui.Menu) {
		for i, layout := range modsLayouts {
			if m.Item(modsLayoutLabels[i]).Radio(i == current).Chosen() {
				a.setModsLayout(layout)
			}
		}
		m.Separator()
		order := modsSortIndex(s.modsSort)
		for i, mode := range modsSorts {
			if m.Item(modsSortLabels[i]).Radio(i == order).Chosen() {
				a.setModsSort(mode)
			}
		}
	}).Label("视图设置").
		Tooltip("切换列表或网格，按名称或安装时间排序。")
}

// modsMoreMenu holds the maintenance actions that are not part of the page's
// everyday work: the compatibility check, the update check, the profile
// manager and the way to the directory on disk.
func (a *app) modsMoreMenu(c *ui.Context, s state, mods modsState, ups updatesState) {
	noInstall := s.install == nil || s.looking
	ui.PopoverMenuButton(c, "更多", func(m *ui.Menu) {
		if m.Item("兼容性").
			Tooltip("检查模组与当前游戏是否兼容，并修复相机等问题。").
			Disabled(noInstall).Chosen() {
			a.openCompatibility()
		}
		if m.Item("检查更新").
			Disabled(noInstall || len(mods.list) == 0 ||
				ups.checking || a.transfers.activeOfKind(transferUpdate) > 0).Chosen() {
			a.checkUpdates(true)
		}
		if m.Item("配置档管理").Disabled(noInstall).Chosen() {
			a.openProfiles()
		}
		m.Separator()
		if m.Item("打开模组目录").Disabled(s.install == nil).Chosen() {
			a.openModsDir()
		}
	}).Label("更多模组操作").
		Tooltip("兼容性检查、检查更新、配置档管理和打开模组目录。")
}

// modsContent is what sits under the tools: a message while there is nothing
// to list, or the mods themselves in the layout chosen. It draws into the box
// the caller gives it, which takes the page's remaining height, so the list
// scrolls inside rather than the page.
func (a *app) modsContent(c *ui.Context, s state, mods modsState, filtered []addons.Mod,
	infos map[string]config.ModInfo, health healthView, ups updatesState,
	active map[string]transferView, updates int) {
	switch {
	case s.install == nil:
		emptyState(c, iconSettings, "还没有找到游戏目录",
			"先到设置里指定包含 game/citadel 的目录，再回来管理模组。", func() {
				ui.PrimaryButton(c, "前往设置").OnClick(func() { a.router.Push("/settings") })
			})
		return
	case s.looking:
		ui.Row(c).Grow(1).Center().Gap(8).Children(func() {
			ui.Spinner(c)
			ui.Text(c, "正在读取模组…").TextColor(c.Theme().TextMuted)
		})
		return
	case mods.err != "":
		// The status bar says what went wrong; here is only that the list has
		// nothing to show until it is read again.
		compactEmpty(c, iconAlert, "读不到这个配置档的模组清单。", mods.err)
		return
	case len(mods.list) == 0:
		emptyState(c, iconMods, "这个目录里还没有模组。",
			"去模组商店挑一个模组装进来，或者打开目录看看里面有什么。", func() {
				a.openModsDirButton(c)
			})
		return
	}
	// A filter that hides everything says so rather than leaving a blank page:
	// the mods are still there, and the checks still ran on them.
	if len(filtered) == 0 {
		switch {
		// "Nothing to update" means two different things, and the difference
		// is what the user needs next: a check that found nothing to update is
		// the end of the matter, while a page that has not checked yet does not
		// know. Saying the first when it is the second would be a lie -- and so
		// would saying either when the updates are there and only the search
		// hides them.
		case s.modsUpdatableOnly && updates == 0 && !ups.checking && ups.checkedAt.IsZero():
			emptyState(c, iconRefresh, "还没有检查过更新",
				"先到「更多 → 检查更新」查一次，看看有没有模组发布了新版本。", nil)
		case s.modsUpdatableOnly && updates == 0:
			emptyState(c, iconCheck, "没有需要更新的模组。",
				"关掉「只看可更新」就能看到全部已安装的模组。", nil)
		default:
			emptyState(c, iconSearch, "没有符合条件的模组",
				"换个搜索词，或者关掉上面的筛选试试。", nil)
		}
		return
	}
	// Both layouts show the same mods and leave the same actions on each one.
	// The list puts a row's worth of text beside the actions; the grid trades
	// that width for pictures, which is what shows more mods at once.
	if s.modsLayout == modsLayoutGrid {
		// The grid is keyed by mod id as well, so a mod changing place keeps
		// its cell instead of becoming whatever moved into it.
		a.modsGrid.Key = func(i int) any { return filtered[i].ID }
		ui.GridView(c, &a.modsGrid, len(filtered), modCardMinWidth, modCardHeight,
			func(i int) {
				mod := filtered[i]
				info := infos[mod.ID]
				work := a.modWorkFor(mod, info, ups.snapshots, active)
				healthEntry, hasHealth := health.byID[mod.ID]
				a.modCard(c, mod, info, work, healthEntry, hasHealth, mods.reading || s.gameRunning || work.busy)
			}).Grow(1)
		return
	}
	// The list is keyed by mod id rather than by row number, so that a mod
	// that changes place -- because the order was switched, or because the
	// library learned its name -- takes its focus and its place in the scroll
	// with it instead of handing them to whatever moved up.
	ui.List(c, &a.list, len(filtered)).
		ItemKey(func(i int) any { return filtered[i].ID }).
		Fill().
		Gap(8).
		Rows(func(r ui.ListRow) {
			mod := filtered[r.Index]
			info := infos[mod.ID]
			work := a.modWorkFor(mod, info, ups.snapshots, active)
			healthEntry, hasHealth := health.byID[mod.ID]
			a.modRow(c, r, mod, info, work, healthEntry, hasHealth,
				mods.reading || s.gameRunning || work.busy)
		})
}

// modsBatchBar floats over the bottom of the list while a selection is being
// made, and also while selection mode is on with nothing checked yet, so the
// way out of the mode is always in view. It is attached rather than laid out,
// which is what keeps the list from moving when it comes and goes.
func (a *app) modsBatchBar(c *ui.Context, s state, mods modsState) {
	selected := a.selectedMods()
	if len(selected) == 0 && !a.modsSelecting {
		return
	}
	t := c.Theme()
	busy := mods.reading || s.gameRunning || s.install == nil || s.looking
	ui.Row(c).Gap(10).AlignItems(ui.Center).Padding(8, 14).Radius(16).
		Background(t.Surface).Border(1, t.Border).
		Shadow(0, 8, 24, 0, shadowColor(t)).
		Attach(ui.AnchorBottom, ui.AnchorBottom).Bottom(16).
		Key("mods-batch-bar").
		Transition(ui.ElementTransition{
			Duration:     140 * time.Millisecond,
			Ease:         ui.EaseOut,
			ExitDuration: 90 * time.Millisecond,
			ExitEase:     ui.EaseIn,
			Enter:        &ui.Motion{Y: 8},
			Exit:         &ui.Motion{Y: 8},
		}).
		Children(func() {
			ui.Box(c).Size(8, 8).Radius(4).Background(t.Accent)
			ui.Text(c, fmt.Sprintf("已选 %d 个", len(selected))).
				FontSize(12).Bold()
			enableLabel, disableLabel := "启用所选", "停用所选"
			if a.modsSelecting {
				enableLabel, disableLabel = "启用", "停用"
			}
			enable := ui.Button(c, "").
				Label("启用所选模组").
				Disabled(busy || len(selected) == 0).
				OnClick(func() { a.setEnabledMany(selected, true) })
			enable.Children(func() { actionIcon(c, iconCheck, enableLabel) })
			disable := ui.Button(c, "").
				Label("停用所选模组").
				Disabled(busy || len(selected) == 0).
				OnClick(func() { a.setEnabledMany(selected, false) })
			disable.Children(func() { actionIcon(c, iconClose, disableLabel) })
			if a.modsSelecting {
				ui.Button(c, "取消").
					Label("取消选择").
					OnClick(a.exitSelectionMode)
			}
		})
}

// modsFooter is the page's last line: the directory the mods live in, with the
// way to open it, and how many mods there are. It is static information, which
// is why it sits at the bottom rather than where the mods themselves are.
func (a *app) modsFooter(c *ui.Context, s state, profiles profileState, mods modsState, filtered []addons.Mod) {
	t := c.Theme()
	dividerLine(c)
	ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
		if s.install != nil {
			ui.Icon(c, iconFolder()).Size(13, 13).TextColor(t.TextMuted)
			ui.Text(c, profileFor(s.install, profiles.folder).Dir).
				FontSize(11).Selectable().TextColor(t.TextMuted).
				MaxLines(1).Ellipsis("…")
			a.openModsDirButton(c)
		}
		ui.Spacer(c)
		count := fmt.Sprintf("共 %d 个模组", len(mods.list))
		if len(filtered) != len(mods.list) {
			count = fmt.Sprintf("显示 %d / 共 %d 个模组", len(filtered), len(mods.list))
		}
		ui.Text(c, count).FontSize(11).TextColor(t.TextMuted)
	})
}

// openModsDirButton is the way from the page to the directory it is about, in
// the file manager. It is drawn beside the directory the page names, and in
// the empty state, where seeing the directory is the one thing left to do.
func (a *app) openModsDirButton(c *ui.Context) {
	open := ui.Button(c, "").
		Label("打开模组目录").
		Tooltip("在文件管理器中打开当前配置档的模组目录。").
		OnClick(a.openModsDir)
	open.Children(func() { actionIcon(c, iconFolder, "打开目录") })
}

// modWork is what one installed mod's card says about the work around it: the
// update the last check found, the transfer working on it, and why the last
// update failed. Both layouts read it the same way, so they cannot disagree.
type modWork struct {
	update    availableUpdate
	hasUpdate bool
	// busy reports that a transfer owns this mod, which is why its actions are
	// held back even when the switch would otherwise be usable.
	busy      bool
	updating  bool
	paused    bool
	updateErr string
}

// modWorkFor reads a mod's update and transfer state out of the snapshots the
// page already took.
func (a *app) modWorkFor(mod addons.Mod, info config.ModInfo,
	snapshots map[string]gb.UpdateSnapshot, active map[string]transferView) modWork {
	var work modWork
	work.update, work.hasUpdate = updateFor(snapshots[mod.ID], info, mod)
	task, busy := active[mod.ID]
	work.busy = busy
	// A store install of a mod that is already installed is on this page too;
	// it is busy, but it is not the update line's.
	work.updating = busy && task.Kind == transferUpdate
	work.paused = task.Status == transferPaused
	// A failed update is the one thing the sidebar cannot show any more,
	// since it is no longer downloading: it stays on the mod's own card until
	// the transfer is cleared from the window.
	if latest, ok := a.transfers.latestFor(mod.ID); ok &&
		latest.Kind == transferUpdate && latest.Status == transferFailed {
		work.updateErr = latest.Err
	}
	return work
}

// modPicture is the room an installed mod's thumbnail is shown in, which is
// also what it is fetched for.
var modPicture = box{W: 160, H: 90}

// cardPictureAddress is the picture a card asks for: the card-sized one when
// the library has it, the one derived from the small address otherwise, and the
// small one when neither is there. Both are the same picture at two sizes, so a
// fallback is a softer one and never a missing one.
func cardPictureAddress(large, small string) string {
	if large != "" {
		return large
	}
	if derived := largePictureAddress(small); derived != "" {
		return derived
	}
	return small
}

// largePictureAddress derives the card-sized address from the small one.
//
// The site publishes the two sizes of one picture as 220-<digits>_<hash>.<ext>
// and 530-<digits>_<hash>.<ext>, side by side in one directory: the leading
// segment is the size and everything after it names the file. That is the whole
// of what is derived -- the same directory and the same name after the size --
// and only for a file name of exactly that shape. Anything else returns "",
// because guessing at an address is how a card ends up asking for something the
// site never published. A mod installed before the library recorded the larger
// picture is the case this exists for: its small address is all there is, and
// the larger picture is one prefix away.
func largePictureAddress(small string) string {
	if small == "" {
		return ""
	}
	slash := strings.LastIndex(small, "/")
	dir, name := small[:slash+1], small[slash+1:]
	rest, ok := strings.CutPrefix(name, "220-")
	if !ok {
		return ""
	}
	digits := 0
	for digits < len(rest) && rest[digits] >= '0' && rest[digits] <= '9' {
		digits++
	}
	if digits == 0 || digits >= len(rest) || rest[digits] != '_' || digits+1 == len(rest) {
		return ""
	}
	return dir + "530-" + rest
}

// cardPicture is what a card draws: the card-sized picture, or the small one
// once the card-sized one is known not to be there. A picture still on its way
// is not a missing one, so the fallback is asked for only after the larger one
// has failed -- not on every frame while it loads.
func (a *app) cardPicture(large, small string, at box) string {
	address := cardPictureAddress(large, small)
	if address != "" && address != small && a.thumbnails.failedAt(address, at) {
		return small
	}
	return address
}

// cardObjectPosition is where a card's picture is cropped from: the site
// publishes screenshots at 5:4, and a card is wider than that, so Cover takes
// the top and the bottom off. Ten percent down keeps a hero's head and a
// title, leaving the crop at the bottom where it costs least.
var cardObjectPosition = struct{ X, Y float32 }{0.5, 0.1}

// listUpdateSlot is the room a list row keeps for its update button, taken by
// a row with nothing to update as well, so the controls after it -- and the
// health badge before them -- stand in the same place on every row.
const listUpdateSlot = 60

// modRow is one mod, as a card: its picture, what it is called, and what it is
// made of, with the switch and the way to delete it on the right. The name and
// picture come from the library; a mod the library does not know yet shows its
// id and no picture. A mod the last check found an update for offers the way to
// install it here.
func (a *app) modRow(c *ui.Context, r ui.ListRow, mod addons.Mod, info config.ModInfo,
	work modWork, health modhealth.Health, hasHealth bool, reading bool) {
	t := c.Theme()
	// A local copy, because the switch binds to a value the view rebuilds every
	// pass. OnChange runs once the bound switch has written the new state into
	// it, which is why the value is read there and not here.
	enabled := mod.Enabled
	name := modName(mod.ID, info)
	// In selection mode the row itself is the checkbox's hot area: its own
	// controls stand down (disabled, and ignoring input so a click reaches
	// the row's toggle instead of dying on a disabled button), and one rule
	// holds everywhere -- a click anywhere on the row toggles the check.
	selecting := a.modsSelecting
	controlsOff := reading || selecting

	row := ui.Row(c).Fill().Padding(10, 12).Gap(12).AlignItems(ui.Center).
		Background(t.Surface).Border(1, t.Border).Radius(12).
		OnClick(func() {
			if selecting && !reading {
				a.toggleModSelected(mod.ID)
			}
		})
	switch {
	case selecting && a.modSelected(mod.ID):
		row.Background(accentSoft(t)).Border(1, t.Accent)
	case row.Hovered() && !reading && !selecting:
		row.Background(t.SurfaceHover).Border(1, t.Accent.Mix(t.Surface, 0.55)).
			Shadow(0, 4, 12, 0, shadowColor(t))
	}
	row.Transition(cardTransition)
	row.Children(func() {
		a.modSelectCheckbox(c, mod, info, reading)
		// A picture that has not arrived yet is a quiet placeholder tile: the
		// card is drawn without the picture, and the window is redrawn when it
		// comes.
		ui.Row(c).Width(float32(modPicture.W)).Height(float32(modPicture.H)).
			Shrink(0).Background(t.Background).Border(1, t.Border).Radius(8).Clip().
			Justify(ui.Center).AlignItems(ui.Center).Children(func() {
			if bitmap := a.thumbnails.get(a.cardPicture(info.ThumbLarge, info.Thumb, modPicture), modPicture, a.invalidate); bitmap != nil {
				ui.Image(c, bitmap).Fit(ui.Cover).Fill().
					ObjectPosition(cardObjectPosition.X, 0.15)
			} else if info.Thumb == "" {
				ui.Icon(c, iconMods()).Size(22, 22).TextColor(t.Border)
			}
		})
		// Growing rather than filling: Fill is the parent's whole width, which
		// a long name would push the actions past, while Grow is the room left
		// once they are placed, and the text ellipsizes inside it.
		ui.Column(c).Grow(1).MinWidth(120).Gap(3).Children(func() {
			ui.Text(c, name).Bold().FontSize(15).MaxLines(1).Ellipsis("…")
			// The id stays on the card: it is what the manifest and the
			// site's address are keyed by, and what an unnamed mod is.
			ui.Text(c, modMeta(mod.ID, info)).FontSize(12).TextColor(t.TextMuted).
				MaxLines(1).Ellipsis("…")
			ui.Text(c, "角色："+heroLabel(a.heroFor(mod.ID, info))+" · "+modSummary(mod)).
				FontSize(12).TextColor(t.TextMuted).MaxLines(1).Ellipsis("…")
			if work.hasUpdate {
				color := t.Accent
				if work.updating {
					color = t.TextMuted
				}
				ui.Text(c, updateLine(work.update, work.updating, work.paused)).
					FontSize(12).TextColor(color)
			}
			if work.updateErr != "" {
				ui.Text(c, "更新失败："+work.updateErr).FontSize(12).TextColor(t.Danger).
					MaxLines(2).Ellipsis("…")
			}
			if len(mod.Missing) > 0 {
				ui.Text(c, fmt.Sprintf("缺少 %d 个文件，游戏可能读不到它", len(mod.Missing))).
					FontSize(12).TextColor(t.Danger)
			}
		})
		// The health badges sit before the controls: a phrase there would push
		// the actions into wrapping.
		if hasHealth {
			a.healthStamp(c, health)
		}
		// Wrapping rather than shrinking to nothing: at a narrow window the
		// text column can give up its width, but this cluster's controls cannot,
		// so they take a second line under it instead of running past the row's
		// right edge.
		ui.Row(c).Gap(4).AlignItems(ui.Center).Wrap().IgnoreInput(selecting).Children(func() {
			// The update button keeps its place whether or not there is an
			// update: a row that loses it would shift every control beside it,
			// and a column of rows that do not line up reads as untidy rather
			// than as a table.
			slot := ui.Box(c).Width(listUpdateSlot).Shrink(0).Center()
			if !work.hasUpdate {
				slot.Invisible().AccessHidden(true)
			}
			slot.Children(func() {
				if work.hasUpdate {
					ui.PrimaryButton(c, "更新").
						Label("更新 " + mod.ID).
						Disabled(controlsOff || work.updating).
						OnClick(func() { a.updateMod(mod.ID) })
				}
			})
			// A mod can ship several files and the game need not load them
			// all: this is where one variant is turned off without turning the
			// whole mod off.
			iconButton(c, iconFiles, "选择 "+mod.ID+" 的文件", "文件选择",
				func() { a.openFiles(mod.ID) }).Disabled(controlsOff)
			iconButton(c, iconUser, "指定 "+mod.ID+" 的角色", "角色分类",
				func() { a.openHeroDialog(mod.ID) }).Disabled(controlsOff)
			a.storeButton(c, mod, info, name)
			ui.Switch(c, &enabled).
				// The switch shows no text of its own, so it is named for
				// assistive technology rather than left as an unnamed
				// control.
				Label("启用 " + mod.ID).
				Disabled(controlsOff).
				OnChange(func() {
					a.setEnabled(mod.ID, enabled)
				})
			// The id is in the label as well as the name, because the icon
			// reads as nothing and the dialog has to say which mod it takes.
			dangerIconButton(c, iconTrash, "删除 "+mod.ID, "删除",
				func() { a.deleteAsk = mod.ID }).Disabled(controlsOff)
		})
	})
}

// storeButton opens an installed mod's own page in the store, where its
// write-up, pictures and files are. A mod whose manifest id is not one the
// catalogue understands may still have a page the library knows; a mod with
// neither has no page to open.
func (a *app) storeButton(c *ui.Context, mod addons.Mod, info config.ModInfo, name string) {
	kind, id, ok := submissionOf(mod, info)
	if !ok {
		return
	}
	iconButton(c, iconStore, "在商店中查看 "+name, "在商店中查看",
		func() { a.openInStore(kind, id) })
}

// The grid layout's cells: the narrowest a card may be, and the room each row
// takes. Cards share the width the window leaves, so a wider window fits more
// of them rather than making each one wider; the height leaves room for the
// picture, five lines of text and the actions under them.
//
// The width is set by the card's action row at its widest: switch, 更新,
// 商店 and 更多. Measured with the test renderer they take 238 DIPs on Windows
// and 256 on Linux, whose fonts are wider, plus the card's 10px padding each
// side -- 276 for the wider platform, hence 288 with headroom. (The selection
// checkbox sits on the cover's corner, outside this row, so it costs the row
// nothing.) Below the wider figure the last button spills past the card's
// right edge at every window size, maximized included, because widening the
// window adds columns instead of widening cards.
const (
	modCardMinWidth = 288
	modCardHeight   = 320
)

// modCardPicture is the room a grid card's picture is shown in, which is also
// what it is fetched for. It is 3:2 -- near the 5:4 the site publishes, so the
// crop takes less of the picture than a shorter box did -- and a card draws it
// from the top rather than from the middle.
var modCardPicture = box{W: 240, H: 160}

// modCard is one mod in the grid: its picture, the same summary the list shows,
// and the actions that fit under it. The actions beyond the switch, the update
// and the way into the store are in 更多, so that a card stays a summary at the
// width the grid gives it.
func (a *app) modCard(c *ui.Context, mod addons.Mod, info config.ModInfo,
	work modWork, health modhealth.Health, hasHealth bool, reading bool) {
	t := c.Theme()
	enabled := mod.Enabled
	name := modName(mod.ID, info)
	// The same selection rule as the list row: in selection mode the whole
	// card toggles its check, and its own controls stand down.
	selecting := a.modsSelecting
	controlsOff := reading || selecting

	card := ui.Column(c).Fill().Padding(10).Gap(5).
		Background(t.Surface).Border(1, t.Border).Radius(14).
		OnClick(func() {
			if selecting && !reading {
				a.toggleModSelected(mod.ID)
			}
		})
	hovered := card.Hovered() && !reading && !selecting
	switch {
	case selecting && a.modSelected(mod.ID):
		card.Background(accentSoft(t)).Border(1, t.Accent)
	case hovered:
		card.Background(t.SurfaceHover).Border(1, t.Accent.Mix(t.Surface, 0.55)).
			Shadow(0, 10, 24, 0, shadowColor(t))
	default:
		card.Shadow(0, 1, 2, 0, shadowColor(t))
	}
	card.Transition(cardTransition)
	if hovered {
		card.AnimatePose(ui.Pose{Y: -2}, ui.Snappy)
	} else {
		card.AnimatePose(ui.Pose{}, ui.Snappy)
	}
	card.Children(func() {
		ui.Row(c).WidthPercent(100).Height(float32(modCardPicture.H)).
			Background(t.Background).Radius(10).Clip().
			Justify(ui.Center).AlignItems(ui.Center).Children(func() {
			if bitmap := a.thumbnails.get(a.cardPicture(info.ThumbLarge, info.Thumb, modCardPicture), modCardPicture, a.invalidate); bitmap != nil {
				ui.Image(c, bitmap).Fit(ui.Cover).Fill().
					ObjectPosition(cardObjectPosition.X, cardObjectPosition.Y)
			} else if info.Thumb == "" {
				ui.Icon(c, iconMods()).Size(24, 24).TextColor(t.Border)
			}
			// The checkbox lives on the cover's top-right corner, inside the
			// picture's clipped box, so the action row below keeps its width
			// for the switch and buttons. It is always there -- small, and
			// clear of the thumbnail's subject in practice -- rather than
			// appearing on hover and moving the target it asks to be hit.
			ui.Box(c).Absolute().Top(4).Right(4).Padding(2).Radius(7).
				Background(t.Surface).Children(func() {
				a.modSelectCheckbox(c, mod, info, reading)
			})
		})
		ui.Text(c, name).Bold().FontSize(15).MaxLines(1).Ellipsis("…")
		ui.Text(c, modMeta(mod.ID, info)).FontSize(12).TextColor(t.TextMuted).
			MaxLines(1).Ellipsis("…")
		// The hero, the files and where the game loads them are one line:
		// a card is a summary, and each of them on its own was a line the
		// card had no room to spare.
		ui.Text(c, modHeroSummary(a.heroFor(mod.ID, info), mod)).FontSize(12).
			TextColor(t.TextMuted).MaxLines(1).Ellipsis("…")
		// State as badges rather than sentences: the full wording -- what a
		// check could not cover, which categories a problem is in -- is in
		// the badge's tooltip.
		ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
			if hasHealth {
				a.healthStamp(c, health)
			}
			if len(mod.Missing) > 0 {
				chip(c, fmt.Sprintf("缺 %d 个文件", len(mod.Missing)), toneDanger,
					"这些文件不在配置档目录里，游戏可能读不到它。")
			}
			switch {
			case work.updateErr != "":
				chip(c, "更新失败", toneDanger, work.updateErr)
			case work.updating:
				chip(c, "更新中", toneMuted, updateLine(work.update, work.updating, work.paused))
			case work.hasUpdate:
				// The date is on the badge rather than only in its tooltip:
				// "there is a new version" without "how new" is the thing
				// that leaves the user guessing.
				chip(c, updateBadgeText(work), toneAccent, updateLine(work.update, false, work.paused))
			}
		})
		ui.Spacer(c)
		ui.Row(c).FillWidth().Gap(4).AlignItems(ui.Center).IgnoreInput(selecting).Children(func() {
			ui.Switch(c, &enabled).
				Label("启用 " + mod.ID).
				Disabled(controlsOff).
				OnChange(func() { a.setEnabled(mod.ID, enabled) })
			if work.hasUpdate {
				ui.PrimaryButton(c, "更新").
					Label("更新 " + mod.ID).
					Disabled(controlsOff || work.updating).
					OnClick(func() { a.updateMod(mod.ID) })
			}
			a.storeButton(c, mod, info, name)
			ui.PopoverMenuButton(c, "更多", func(m *ui.Menu) {
				if m.Item("文件选择").Chosen() {
					a.openFiles(mod.ID)
				}
				if m.Item("角色分类").Chosen() {
					a.openHeroDialog(mod.ID)
				}
				if m.Item("删除").Danger().Chosen() {
					a.deleteAsk = mod.ID
				}
			}).Label("更多操作 " + name).Disabled(controlsOff)
		})
	})
}

// deleteDialog asks before a mod is deleted, which takes its files with it and
// cannot be undone. It is drawn only while a row has asked for it.
func (a *app) deleteDialog(c *ui.Context) {
	if a.deleteAsk == "" {
		return
	}
	id := a.deleteAsk
	open := true
	switch ui.AlertDialog(c, &open, "删除“"+id+"”？",
		"这个模组的文件会从模组目录里删掉，不能撤销。", "取消", "确认删除") {
	case 0, ui.AlertDismissed:
		a.deleteAsk = ""
	case 1:
		a.deleteAsk = ""
		a.removeMod(id)
	}
}

// enabledCount is how many of the mods the game is meant to be loading.
func enabledCount(mods []addons.Mod) int {
	n := 0
	for _, mod := range mods {
		if mod.Enabled {
			n++
		}
	}
	return n
}

// modSummary says what a mod is made of, in the terms the game loads it in.
func modSummary(mod addons.Mod) string {
	files := fmt.Sprintf("%d 个文件", len(mod.Vpks))
	switch {
	case !mod.Enabled:
		return files + " · 已停用"
	case mod.Pak > 0:
		return fmt.Sprintf("%s · pak%02d · 分片 %d", files, mod.Pak, mod.Shard)
	default:
		return fmt.Sprintf("%s · 分片 %d", files, mod.Shard)
	}
}

// modHeroSummary is the card's one line about the mod: whose it is, how many
// files it ships and where the game loads it -- the three things the row layout
// spends three lines on.
func modHeroSummary(hero string, mod addons.Mod) string {
	parts := []string{"角色：" + heroLabel(hero), fmt.Sprintf("%d 个文件", len(mod.Vpks))}
	if mod.Enabled && mod.Pak > 0 {
		parts = append(parts, fmt.Sprintf("pak%02d", mod.Pak))
	}
	parts = append(parts, fmt.Sprintf("分片 %d", mod.Shard))
	return strings.Join(parts, " · ")
}

// selectedMods returns the ids the user has checked on the mods page, in the
// order the profile lists them, so a batch does not follow the order the
// checkboxes happened to be clicked in. Ids the profile no longer holds are
// pruned on the way: a manifest re-read can take a checked mod away.
func (a *app) selectedMods() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	ids := make([]string, 0, len(a.modsSelected))
	for _, mod := range a.mods {
		if a.modsSelected[mod.ID] {
			ids = append(ids, mod.ID)
		}
	}
	// A selected id that is not in the profile at all (deleted, or a profile
	// switch) must not linger and count toward the next batch.
	if len(ids) != len(a.modsSelected) {
		a.modsSelected = make(map[string]bool, len(ids))
		for _, id := range ids {
			a.modsSelected[id] = true
		}
	}
	return ids
}

// modSelected reports whether a mod is checked for a batch switch.
func (a *app) modSelected(id string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.modsSelected[id]
}

// modSelectCheckbox is the unchecked box beside a mod's switch. It carries no
// visible text -- the row already names the mod -- so it is labeled for
// assistive technology with the mod's name instead.
func (a *app) modSelectCheckbox(c *ui.Context, mod addons.Mod, info config.ModInfo, disabled bool) {
	picked := a.modSelected(mod.ID)
	ui.Checkbox(c, &picked, "").
		Label("选择 " + modName(mod.ID, info)).
		Disabled(disabled).
		OnChange(func() { a.setModSelected(mod.ID, picked) })
}

// toggleModSelected flips one mod's checkbox, as a click anywhere on its row
// or card does while selection mode is on.
func (a *app) toggleModSelected(id string) {
	a.setModSelected(id, !a.modSelected(id))
}

// selectAllVisible checks every mod the current filter leaves showing, and
// leaves any already-checked but filtered-out mod checked: filtering narrows
// what is seen, never what was chosen. Ctrl+A outside selection mode enters
// it first, so the shortcut does the same thing in both states.
func (a *app) selectAllVisible(visible []addons.Mod) {
	if !a.modsSelecting {
		a.modsSelecting = true
	}
	a.mu.Lock()
	if a.modsSelected == nil {
		a.modsSelected = make(map[string]bool)
	}
	for _, mod := range visible {
		a.modsSelected[mod.ID] = true
	}
	a.mu.Unlock()
}

// exitSelectionMode leaves selection mode and clears the selection with it:
// the checks were for the batch bar in front of the user, and keeping them
// checked in the background would surprise the next batch. Main thread only.
func (a *app) exitSelectionMode() {
	a.modsSelecting = false
	a.mu.Lock()
	a.modsSelected = nil
	a.mu.Unlock()
}

// filterMods narrows an ordered list to what the search text and the two
// switches leave showing. The search is a plain local substring over the name,
// author and hero -- the same words the row already shows -- and it never
// reaches the network. updatable is the update check's own verdict for a mod,
// passed in so this cannot disagree with the badges. Nothing else reads this
// list: the health and update checks work on the whole profile, and a hidden
// mod stays selected.
func (a *app) filterMods(list []addons.Mod, infos map[string]config.ModInfo,
	updatable func(addons.Mod, config.ModInfo) bool) []addons.Mod {
	query := strings.ToLower(strings.TrimSpace(a.modsQuery))
	enabledOnly := a.modsEnabledOnly
	updatableOnly := a.modsUpdatableOnly
	if query == "" && !enabledOnly && !updatableOnly {
		return list
	}
	out := make([]addons.Mod, 0, len(list))
	for _, mod := range list {
		if enabledOnly && !mod.Enabled {
			continue
		}
		info := infos[mod.ID]
		if updatableOnly && !updatable(mod, info) {
			continue
		}
		if query != "" {
			haystack := strings.ToLower(modName(mod.ID, info) + " " + info.Author + " " + a.heroFor(mod.ID, info))
			if !strings.Contains(haystack, query) {
				continue
			}
		}
		out = append(out, mod)
	}
	return out
}

// setModsUpdatableOnly records the update-only filter. It lives in memory for
// this run only: see the field's comment for why it is not written down.
func (a *app) setModsUpdatableOnly(on bool) {
	a.mu.Lock()
	if a.modsUpdatableOnly == on {
		a.mu.Unlock()
		return
	}
	a.modsUpdatableOnly = on
	a.mu.Unlock()
	a.invalidate()
}

// toggleModsUpdatable flips the update-only filter, which the status bar's
// "there are updates" chip does when it is clicked.
func (a *app) toggleModsUpdatable() {
	a.mu.Lock()
	on := a.modsUpdatableOnly
	a.mu.Unlock()
	a.setModsUpdatableOnly(!on)
}

// setModsEnabledOnly records the enabled-only filter and remembers it for the
// next run, like the layout beside it. Main thread only.
func (a *app) setModsEnabledOnly(on bool) {
	a.mu.Lock()
	if a.modsEnabledOnly == on {
		a.mu.Unlock()
		return
	}
	a.modsEnabledOnly = on
	pinned := a.pinned
	a.mu.Unlock()
	a.invalidate()
	go func() {
		if err := a.saveSettings(pinned); err != nil {
			log.Printf("saving the mods filter: %v", err)
		}
	}()
}

// disableAllDialog asks before every enabled mod goes off at once. Confirming
// runs the same batch path as the selection's 停用, over every id the profile
// currently holds enabled; there is deliberately no 全部启用 counterpart,
// which would switch several of one hero's skins on together.
func (a *app) disableAllDialog(c *ui.Context) {
	if !a.disableAllAsk {
		return
	}
	ids := enabledModIDs(a.installed().list)
	open := true
	switch ui.AlertDialog(c, &open, fmt.Sprintf("将停用 %d 个模组？", len(ids)),
		"全部已启用的模组会停用，文件保留，随时可以再启用。", "取消", "全部停用") {
	case 0, ui.AlertDismissed:
		a.disableAllAsk = false
	case 1:
		a.disableAllAsk = false
		a.setEnabledMany(ids, false)
	}
}

// enabledModIDs lists the ids the game is loading, in profile order.
func enabledModIDs(mods []addons.Mod) []string {
	ids := make([]string, 0, len(mods))
	for _, mod := range mods {
		if mod.Enabled {
			ids = append(ids, mod.ID)
		}
	}
	return ids
}

// setModSelected records one checkbox. Checking a mod also enters selection
// mode, so that once the user has started picking mods with the checkboxes,
// clicking the rest of a row or card toggles it as well; the mode itself ends
// only by 取消选择 / Esc / the 取消 button. It runs on the main thread, where
// the view built it, but the map is mu-guarded so the batch goroutine's prune
// and the view's snapshot read the same map without racing.
func (a *app) setModSelected(id string, on bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.modsSelected == nil {
		a.modsSelected = make(map[string]bool)
	}
	if on {
		a.modsSelected[id] = true
		a.modsSelecting = true
	} else {
		delete(a.modsSelected, id)
	}
}

// pruneModSelection drops checked ids the given list no longer holds. The
// caller holds mu, as every publish of a fresh list does.
func (a *app) pruneModSelection(mods []addons.Mod) {
	if len(a.modsSelected) == 0 {
		return
	}
	present := make(map[string]bool, len(mods))
	for _, mod := range mods {
		present[mod.ID] = true
	}
	for id := range a.modsSelected {
		if !present[id] {
			delete(a.modsSelected, id)
		}
	}
}

// bulkConflictFor reports why enabling the selected ids would leave a hero
// wearing more than one skin, or "" when it would not. It is the batch
// counterpart of the skins page's one-skin rule, and it is computed from the
// profile as it stands: the selected skins together with the ones already
// enabled. A skin that is generic (no hero) never conflicts. The caller must
// have decided that several skins per hero are disallowed -- that check stays
// with allowMultipleSkinsNow at the call site, so this stays pure.
func (a *app) bulkConflictFor(ids []string, infos map[string]config.ModInfo) string {
	if len(ids) == 0 {
		return ""
	}
	want := make(map[string]bool, len(ids))
	for _, id := range ids {
		want[id] = true
	}
	a.mu.Lock()
	current := slices.Clone(a.mods)
	a.mu.Unlock()

	// The skins that would be on afterwards, by hero.
	byHero := make(map[string][]string)
	add := func(id string) {
		info := infos[id]
		if !isSkinMod(id, info) {
			return
		}
		hero := a.heroFor(id, info)
		if hero == "" {
			return
		}
		byHero[hero] = append(byHero[hero], modName(id, info))
	}
	// Already enabled and not part of this batch's enabling: they stay on.
	// A selected one counts once, through want below.
	for _, mod := range current {
		if mod.Enabled && !want[mod.ID] {
			add(mod.ID)
		}
	}
	for _, id := range ids {
		add(id)
	}

	heroes := make([]string, 0, len(byHero))
	for hero, names := range byHero {
		if len(names) > 1 {
			heroes = append(heroes, hero)
		}
	}
	if len(heroes) == 0 {
		return ""
	}
	slices.Sort(heroes)
	var b strings.Builder
	b.WriteString("将启用的皮肤会和同一角色已启用的皮肤冲突，没有改动任何模组：")
	for _, hero := range heroes {
		names := byHero[hero]
		fmt.Fprintf(&b, "\n· %s：%s", hero, strings.Join(names, "、"))
	}
	return b.String()
}

// bulkConflictDialog lists the same-hero conflicts that turned a batch enable
// away. Canceling keeps the selection, so the user can uncheck and try again;
// nothing was changed, and nothing is swapped automatically.
func (a *app) bulkConflictDialog(c *ui.Context) {
	a.mu.Lock()
	message := a.bulkConflict
	a.mu.Unlock()
	if message == "" {
		return
	}
	open := true
	switch ui.AlertDialog(c, &open, "皮肤冲突，批量启用没有执行", message, "知道了") {
	case 0, ui.AlertDismissed:
		a.mu.Lock()
		a.bulkConflict = ""
		a.mu.Unlock()
	}
}

// installed reads what the last read of the profile found.
func (a *app) installed() modsState {
	a.mu.Lock()
	defer a.mu.Unlock()
	return modsState{list: a.mods, err: a.modsErr, reading: a.reading}
}

// setEnabled turns a mod on or off. It moves files, so it runs off the main
// thread, and it reads the profile back afterwards rather than assuming the
// change took: the list then shows what is on disk.
func (a *app) setEnabled(id string, on bool) {
	a.mu.Lock()
	// One switch at a time: two of them moving files at once would race over
	// the same manifest. Nothing to switch without a game directory either.
	install, folder := a.install, a.profileFolder
	busy := install == nil || a.reading
	if !busy {
		a.reading = true
	}
	a.mu.Unlock()
	if busy {
		return
	}
	a.invalidate()

	go func() {
		// Checked here rather than trusting the last look at the process list:
		// the game can start in the interval between the two, and it holds the
		// files this is about to move.
		if a.isGameRunning() {
			a.publish(func() {
				a.mu.Lock()
				a.reading = false
				a.blocked = "游戏正在运行，先退出游戏再装卸模组。"
				a.mu.Unlock()
			})
			return
		}

		// The same one-writer rule an install's last step follows: a switch and
		// an install finishing together both write the manifest.
		a.profileWriteMu.Lock()
		profile := profileFor(install, folder)
		switchErr := profile.SetEnabled(id, on)
		// Read back whatever the profile holds now, whether the switch worked
		// or not: after a failure the list should show the disk, not the state
		// the user asked for.
		mods, readErr := profile.Read()

		// A mod enabled into a shard the game was not searching would sit there
		// doing nothing, so the game's configuration follows every change.
		info, infoErr := game.GameInfo{}, error(nil)
		if switchErr == nil {
			a.refreshOverlay(install, profile)
			info, infoErr = a.patchGameInfo(install, profile)
		}
		a.profileWriteMu.Unlock()

		var message string
		if err := errors.Join(switchErr, readErr); err != nil {
			message = err.Error()
		}
		var infoMessage string
		if infoErr != nil {
			infoMessage = infoErr.Error()
		}
		var forgot bool
		a.publish(func() {
			a.mu.Lock()
			a.reading = false
			a.blocked = ""
			a.mods, a.modsErr = mods, message
			a.pruneModSelection(mods)
			if switchErr == nil {
				a.gameInfo, a.gameInfoErr = info, infoMessage
				// This wrote the mod paths, so it is no longer a launch
				// without mods the app is waiting on.
				forgot = a.clearVanillaSession()
			}
			a.mu.Unlock()
			if forgot {
				a.rememberSession()
			}
		})
	}()
}

// setEnabledMany turns every id on or off in one pass under profileWriteMu:
// enable a game update's casualties can be every mod on the page, and flipping
// them one switch at a time would rewrite the manifest and gameinfo.gi per mod.
// Which mods go is entirely the user's selection -- no health verdict is
// consulted. Turning several on is checked first: while one hero may wear only
// one skin, a selection that would leave two of his enabled is turned away
// whole and listed, rather than swapping any skin out on its own. One mod
// failing does not stop the rest; the reasons are collected and shown.
func (a *app) setEnabledMany(ids []string, on bool) {
	if len(ids) == 0 {
		return
	}
	a.mu.Lock()
	install, folder := a.install, a.profileFolder
	allowMultiple := a.allowMultipleSkins
	infos := maps.Clone(a.library)
	busy := install == nil || a.reading
	if !busy {
		a.reading = true
	}
	a.mu.Unlock()
	if busy {
		return
	}
	a.invalidate()

	go func() {
		if a.isGameRunning() {
			a.publish(func() {
				a.mu.Lock()
				a.reading = false
				a.blocked = "游戏正在运行，先退出游戏再装卸模组。"
				a.mu.Unlock()
			})
			return
		}

		a.profileWriteMu.Lock()
		profile := profileFor(install, folder)

		if on && !allowMultiple {
			if conflict := a.bulkConflictFor(ids, infos); conflict != "" {
				mods, readErr := profile.Read()
				a.profileWriteMu.Unlock()
				var message string
				if readErr != nil {
					message = readErr.Error()
				}
				a.publish(func() {
					a.mu.Lock()
					a.reading = false
					a.blocked = ""
					a.mods, a.modsErr = mods, message
					a.pruneModSelection(mods)
					a.bulkConflict = conflict
					a.mu.Unlock()
				})
				return
			}
		}

		var errs []error
		for _, id := range ids {
			if err := profile.SetEnabled(id, on); err != nil {
				errs = append(errs, fmt.Errorf("%s：%w", id, err))
			}
		}
		mods, readErr := profile.Read()

		info, infoErr := game.GameInfo{}, error(nil)
		if len(errs) == 0 && readErr == nil {
			a.refreshOverlay(install, profile)
			info, infoErr = a.patchGameInfo(install, profile)
		}
		a.profileWriteMu.Unlock()

		var message string
		if len(errs) > 0 {
			parts := make([]string, 0, len(errs))
			for _, err := range errs {
				parts = append(parts, err.Error())
			}
			message = strings.Join(parts, "；")
		}
		if readErr != nil {
			if message != "" {
				message += "；"
			}
			message += readErr.Error()
		}
		var infoMessage string
		if infoErr != nil {
			infoMessage = infoErr.Error()
		}
		var forgot bool
		patchOK := len(errs) == 0 && readErr == nil
		a.publish(func() {
			a.mu.Lock()
			a.reading = false
			a.blocked = ""
			a.mods, a.modsErr = mods, message
			a.pruneModSelection(mods)
			if patchOK {
				a.gameInfo, a.gameInfoErr = info, infoMessage
				forgot = a.clearVanillaSession()
			}
			a.mu.Unlock()
			if forgot {
				a.rememberSession()
			}
		})
	}()
}

// removeMod deletes a mod's files and its manifest entry, which is the way
// back from installing one by mistake. It cannot be undone, so the view asks
// before it gets here. Like a switch, it runs off the main thread and reads the
// profile back afterwards.
func (a *app) removeMod(id string) {
	a.mu.Lock()
	// The same one-operation-at-a-time rule as a switch: both write the
	// manifest and move files.
	install, folder := a.install, a.profileFolder
	busy := install == nil || a.reading
	if !busy {
		a.reading = true
	}
	a.mu.Unlock()
	if busy {
		return
	}
	a.invalidate()

	go func() {
		// The game can start between the last look at the process list and
		// this, and it holds the files that are about to go.
		if a.isGameRunning() {
			a.publish(func() {
				a.mu.Lock()
				a.reading = false
				a.blocked = "游戏正在运行，先退出游戏再装卸模组。"
				a.mu.Unlock()
			})
			return
		}

		a.profileWriteMu.Lock()
		profile := profileFor(install, folder)
		removeErr := profile.Remove(id)
		// The list shows the disk after this either way: a deletion that
		// failed partway still leaves the manifest and the files to report.
		mods, readErr := profile.Read()

		// Deleting a mod can leave a shard with nothing in it, and a shard the
		// game is still searching is harmless but untidy. The configuration
		// follows every change, as it does a switch.
		info, infoErr := game.GameInfo{}, error(nil)
		if removeErr == nil {
			a.refreshOverlay(install, profile)
			info, infoErr = a.patchGameInfo(install, profile)
		}
		a.profileWriteMu.Unlock()

		var message string
		if err := errors.Join(removeErr, readErr); err != nil {
			message = err.Error()
		}
		var infoMessage string
		if infoErr != nil {
			infoMessage = infoErr.Error()
		}
		var forgot bool
		a.publish(func() {
			a.mu.Lock()
			a.reading = false
			a.blocked = ""
			a.mods, a.modsErr = mods, message
			// The mod is not there to be updated any more, whatever the last
			// check said about it.
			delete(a.updates, id)
			if removeErr == nil {
				a.gameInfo, a.gameInfoErr = info, infoMessage
				// This wrote the mod paths, so it is no longer a launch
				// without mods the app is waiting on.
				forgot = a.clearVanillaSession()
			}
			a.mu.Unlock()
			if forgot {
				a.rememberSession()
			}
		})
	}()
}

// applyGameInfo writes the mod directories into the game's configuration, which
// is what the user does after a game update has taken them out again.
func (a *app) applyGameInfo() {
	a.mu.Lock()
	install, folder := a.install, a.profileFolder
	// The switch guards this too, though its button is disabled while mods
	// are off: an application in flight when the switch goes off must not
	// write the paths back afterwards.
	busy := install == nil || a.patching || a.reading || a.modsDisabled || a.modsSwitching
	if !busy {
		a.patching = true
	}
	a.mu.Unlock()
	if busy {
		return
	}
	a.invalidate()

	go func() {
		if a.isGameRunning() {
			a.publish(func() {
				a.mu.Lock()
				a.patching = false
				a.blocked = "游戏正在运行，先退出游戏再应用模组路径。"
				a.mu.Unlock()
			})
			return
		}

		profile := profileFor(install, folder)
		a.profileWriteMu.Lock()
		a.refreshOverlay(install, profile)
		info, err := a.patchGameInfo(install, profile)
		a.profileWriteMu.Unlock()
		var message string
		if err != nil {
			message = err.Error()
		}
		var forgot bool
		a.publish(func() {
			a.mu.Lock()
			a.patching = false
			a.blocked = ""
			a.gameInfo, a.gameInfoErr = info, message
			if err == nil {
				// This wrote the mod paths, so it is no longer a launch
				// without mods the app is waiting on.
				forgot = a.clearVanillaSession()
			}
			a.mu.Unlock()
			if forgot {
				a.rememberSession()
			}
		})
	}()
}

// patchGameInfo tells the game to search the directories the profile's mods
// are in, and reports what state that left the configuration in. It reads and
// writes the game's own files, so it runs off the main thread, and the read of
// the profile and the write of the file are kept together: two of them at once
// could leave the file naming a set of paths that misses a mod switched on in
// between.
//
// While mods are switched off globally this writes nothing: every caller is
// something that changes a mod (a switch, an install, an update, a profile
// change, a repair), and none of them may put the mod directories back behind
// the switch's back. The change itself has already been made to the manifest
// and the files, so the caller carries on and reports the configuration as it
// stands, which is the game's own.
func (a *app) patchGameInfo(install *game.Install, profile addons.Profile) (game.GameInfo, error) {
	a.mu.Lock()
	disabled := a.modsDisabled
	a.mu.Unlock()
	if disabled {
		info, err := install.ReadGameInfo()
		// The files changed all the same, so the health check's verdicts are
		// stale either way.
		a.bumpHealth()
		return info, err
	}
	return a.writeModPaths(install, profile)
}

// writeModPaths is patchGameInfo without the global switch's guard, for the
// one caller that is turning the switch on: at that moment the switch still
// reads off, and this write is what turns it on.
func (a *app) writeModPaths(install *game.Install, profile addons.Profile) (game.GameInfo, error) {
	a.gameinfoMu.Lock()
	info, err := patchGameInfo(install, profile)
	a.gameinfoMu.Unlock()
	// Every caller changes something the health check looked at, or writes the
	// paths its fixes are mounted through.
	a.bumpHealth()
	return info, err
}

// patchGameInfo is the write itself, without the lock this app's callers take.
func patchGameInfo(install *game.Install, profile addons.Profile) (game.GameInfo, error) {
	paths, err := profile.SearchPaths()
	if err != nil {
		return game.GameInfo{}, err
	}
	// The compatibility package wins over the mods it was built from, so its
	// directory is searched first. A package that is not there is not named:
	// the same call after a failed rebuild leaves the game on the mod files.
	if vpkPath := overlayVPKPath(install, profile); fileExists(vpkPath) {
		overlayPath := portoverlay.SearchPath(profileFolderPtr(profile.Folder))
		paths = append([]string{overlayPath}, paths...)
	}
	if _, err := install.PatchGameInfo(paths); err != nil {
		return game.GameInfo{}, err
	}
	return install.ReadGameInfo()
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

func (a *app) settingsPage(c *ui.Context) {
	s := a.state()
	t := c.Theme()
	width, _ := c.Size()
	// The page scrolls: the server list alone can be twenty rows, and the
	// sections below it must stay reachable in a short window. On a wide
	// window the sections sit in two columns, which keeps the whole of them
	// above the fold; a narrower window stacks them in one column. The column
	// is bounded so an ultrawide window does not stretch every control across
	// the page.
	ui.Scroll(c).FillWidth().Grow(1).Children(func() {
		ui.Row(c).FillWidth().Justify(ui.Center).Padding(24, 24, 28, 24).Children(func() {
			ui.Column(c).FillWidth().MaxWidth(1060).Gap(14).Children(func() {
				ui.Column(c).Gap(2).Padding(0, 0, 2, 0).Children(func() {
					ui.Text(c, "设置").FontSize(24).Bold()
					ui.Text(c, "管理游戏目录、外观、下载、更新与兼容性。").
						FontSize(12).TextColor(t.TextMuted)
				})
				if width >= 1040 {
					ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(14).Children(func() {
						ui.Column(c).Grow(1).Gap(14).Children(func() {
							a.gameInfoSection(c, s)
							a.installSection(c, s)
							a.pathSection(c, s)
							a.themeSection(c, s)
							a.proxySection(c)
						})
						ui.Column(c).Grow(1).Gap(14).Children(func() {
							a.fileserverSection(c, s)
							a.skinsSection(c, s)
							a.appUpdateSection(c)
							a.cacheSection(c, s)
							a.healthSection(c, s)
							a.aboutSection(c)
						})
					})
					return
				}
				a.gameInfoSection(c, s)
				a.installSection(c, s)
				a.pathSection(c, s)
				a.themeSection(c, s)
				a.fileserverSection(c, s)
				a.proxySection(c)
				a.cacheSection(c, s)
				a.skinsSection(c, s)
				a.appUpdateSection(c)
				a.healthSection(c, s)
				a.aboutSection(c)
			})
		})
	})
}

// gameInfoSection shows whether the game is set up to load mods, which is a
// thing the game itself quietly undoes: an update replaces gameinfo.gi, and the
// mods stop loading with nothing on screen to say why.
func (a *app) gameInfoSection(c *ui.Context, s state) {
	t := c.Theme()
	panel(c, t).FillWidth().Padding(16).Gap(10).Children(func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, iconShield()).Size(15, 15).TextColor(t.Accent)
			ui.Text(c, "游戏配置").FontSize(15).Bold()
		})
		switch {
		case s.install == nil:
			ui.Text(c, "先指定游戏目录。").FontSize(12).TextColor(t.TextMuted)
		case s.patching:
			ui.Text(c, "正在应用…").FontSize(12).TextColor(t.TextMuted)
		case s.modsDisabled:
			ui.Text(c, "模组已停用，游戏不会加载模组目录。在「模组管理」页打开「启用模组」即可恢复。").
				FontSize(12).TextColor(t.Warning)
			field(c, "gameinfo.gi", s.gameInfo.Path)
		case s.gameInfo.ModPaths:
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, iconCheck()).Size(13, 13).TextColor(t.Success)
				ui.Text(c, "已应用，游戏会加载模组目录。").FontSize(12).TextColor(t.Success)
			})
			field(c, "gameinfo.gi", s.gameInfo.Path)
		case s.vanillaPending:
			ui.Text(c, "这次启动不加载模组，退出游戏后会自动恢复。").
				FontSize(12).TextColor(t.TextMuted)
		default:
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, iconAlert()).Size(13, 13).TextColor(t.Danger)
				ui.Text(c, "还没应用。游戏不会去读模组目录，除非 gameinfo.gi 里写上它们。").
					FontSize(12).TextColor(t.Danger)
			})
		}
		// Shown beside a state that is otherwise fine: a write that failed is
		// worth saying even when the file was left in the right shape.
		if s.gameInfoErr != "" && !s.patching {
			ui.Text(c, s.gameInfoErr).FontSize(12).TextColor(t.Danger)
		}
		if s.blocked != "" {
			ui.Text(c, s.blocked).FontSize(12).TextColor(t.Danger)
		}
		if s.install != nil {
			// In a row so the button takes its own width, as the ones below do.
			ui.Row(c).Children(func() {
				// Disabled while mods are switched off: applying would write
				// the mod paths back while the switch still says off, which is
				// the contradiction the section above spells out. Turning mods
				// on in the launch row is what applies them.
				apply := ui.PrimaryButton(c, "").
					Label("应用模组路径").
					Disabled(s.patching || s.looking || s.gameRunning || s.modsDisabled).
					OnClick(a.applyGameInfo)
				apply.Children(func() { actionIcon(c, iconRefresh, "应用模组路径") })
			})
		}
	})
}

// installSection shows where the game is, and whether the app found it itself
// or was pointed at it.
func (a *app) installSection(c *ui.Context, s state) {
	t := c.Theme()
	panel(c, t).FillWidth().Padding(16).Gap(10).Children(func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, iconFolder()).Size(15, 15).TextColor(t.TextMuted)
			ui.Text(c, "游戏目录").FontSize(15).Bold()
		})
		switch {
		case s.looking:
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Spinner(c)
				ui.Text(c, "正在查找…").FontSize(12).TextColor(t.TextMuted)
			})
		case s.install != nil:
			field(c, "游戏", s.install.GamePath)
			if s.pinned != "" {
				field(c, "来源", "手动指定")
			} else {
				field(c, "Steam 库", s.install.LibraryPath)
				field(c, "Steam", s.install.SteamRoot)
				field(c, "来源", "自动检测")
			}
			if s.install.BuildID != "" {
				field(c, "构建号", s.install.BuildID)
			}
		default:
			ui.Text(c, "尚未查找").FontSize(12).TextColor(t.TextMuted)
		}
		// Shown beside a successful lookup too: a settings file that could not
		// be written is worth saying even when the game was found.
		if s.lookErr != "" && !s.looking {
			ui.Text(c, s.lookErr).FontSize(12).TextColor(t.Danger)
		}
	})
}

// pathSection lets the user point the app at the game themselves, which is the
// way out when detection finds nothing.
func (a *app) pathSection(c *ui.Context, s state) {
	t := c.Theme()
	panel(c, t).FillWidth().Padding(16).Gap(10).Children(func() {
		ui.Text(c, "手动指定目录").FontSize(15).Bold()
		ui.Text(c, "选到游戏自己的那一层，就是包含 game/citadel 的目录。").
			FontSize(12).TextColor(t.TextMuted)
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.TextInput(c, &a.pathInput).
				Fill().
				Placeholder("包含 game/citadel 的目录").
				OnSubmit(a.usePath)
			ui.Button(c, "选择目录").Disabled(s.browsing).OnClick(func() {
				a.browse(a.pathInput)
			})
		})
		ui.Row(c).Gap(8).Children(func() {
			use := ui.Button(c, "").Disabled(s.looking).OnClick(a.usePath)
			use.Children(func() { actionIcon(c, iconCheck, "使用此目录") })
			detect := ui.Button(c, "").Disabled(s.looking).OnClick(a.detect)
			detect.Children(func() { actionIcon(c, iconRefresh, "重新检测") })
		})
	})
}

// themeSection lets the user pick the appearance, or leave it to the desktop,
// which is what a first run does.
func (a *app) themeSection(c *ui.Context, s state) {
	t := c.Theme()
	panel(c, t).FillWidth().Padding(16).Gap(10).Children(func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, iconMonitor()).Size(15, 15).TextColor(t.TextMuted)
			ui.Text(c, "外观").FontSize(15).Bold()
		})
		// In a row so the control takes its own width rather than the card's.
		ui.Row(c).Children(func() {
			// A local copy, which the control writes the chosen index into
			// before its notice runs: what was chosen is what the control left
			// here, not what the app held when the frame was built.
			chosen := max(slices.Index(themeSources, s.theme), 0)
			ui.Segmented(c, &chosen, themeLabels...).OnChange(func() {
				a.setTheme(themeSources[chosen])
			})
		})
		ui.Text(c, "「跟随系统」随桌面的浅色 / 深色切换。").FontSize(12).TextColor(t.TextMuted)
	})
}

// field shows a label above a value the user can select and copy.
func field(c *ui.Context, label, value string) {
	if value == "" {
		return
	}
	ui.Column(c).Gap(2).Children(func() {
		ui.Text(c, label).FontSize(11).TextColor(c.Theme().TextMuted)
		ui.Text(c, value).FontSize(13).Selectable()
	})
}

// cacheSection shows what the pictures take on disk, and lets the user take it
// back. The cache is bounded, so this is a number that stops growing; the
// button is there for a user who wants it gone now.
func (a *app) cacheSection(c *ui.Context, s state) {
	if a.imageCache == nil {
		return
	}
	t := c.Theme()
	bytes, pictures := a.imageCache.Stats()
	panel(c, t).FillWidth().Padding(16).Gap(10).Children(func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, iconDatabase()).Size(15, 15).TextColor(t.TextMuted)
			ui.Text(c, "图片缓存").FontSize(15).Bold()
		})
		ui.Text(c, fmt.Sprintf("已用 %s，共 %s 张，上限 %s",
			formatBytes(bytes), thousands(pictures), formatBytes(a.imageCache.Budget()))).
			FontSize(13)
		ui.Text(c, "看过的图片会留在磁盘上，下次打开不再下载；超过上限时，最久没看的会被删掉。").
			FontSize(12).TextColor(t.TextMuted)
		if s.cacheErr != "" {
			ui.Text(c, s.cacheErr).FontSize(12).TextColor(t.Danger)
		}
		ui.Row(c).Children(func() {
			clear := ui.Button(c, "").
				Disabled(s.cacheBusy).
				OnClick(a.clearImageCache)
			clear.Children(func() { actionIcon(c, iconTrash, "清除缓存") })
		})
	})
}

// aboutSection shows which build is running: the version, and the commit it
// came from, which is what a bug report needs to name it.
func (a *app) aboutSection(c *ui.Context) {
	t := c.Theme()
	panel(c, t).FillWidth().Padding(16).Gap(10).Children(func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, iconInfo()).Size(15, 15).TextColor(t.TextMuted)
			ui.Text(c, "关于").FontSize(15).Bold()
		})
		field(c, "版本", about.Version)
		field(c, "提交", about.Commit())
	})
}

// formatBytes says how much disk something takes, in the units a person reads.
func formatBytes(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MiB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f KiB", float64(n)/(1<<10))
	default:
		return fmt.Sprintf("%d B", n)
	}
}

// useImageCache gives the pictures a cache on disk. It is called before the
// window opens, so that nothing is fetched while the two disagree about where
// a picture is kept.
func (a *app) useImageCache(cache *imagecache.Cache) {
	a.imageCache = cache
	a.thumbnails.disk = cache
}

// clearImageCache empties the picture cache. It deletes files, so it runs off
// the main thread, and the page shows the new size once it is done.
func (a *app) clearImageCache() {
	cache := a.imageCache
	if cache == nil {
		return
	}
	a.mu.Lock()
	busy := a.cacheBusy
	if !busy {
		a.cacheBusy = true
		a.cacheErr = ""
	}
	a.mu.Unlock()
	if busy {
		return
	}
	a.invalidate()

	go func() {
		err := cache.Clear()
		var message string
		if err != nil {
			message = err.Error()
		}
		a.publish(func() {
			a.mu.Lock()
			a.cacheBusy = false
			a.cacheErr = message
			a.mu.Unlock()
		})
		a.invalidate()
	}()
}

// state reads what the last lookup found, in the order the settings page shows
// it.
func (a *app) state() state {
	a.mu.Lock()
	defer a.mu.Unlock()
	return state{
		looking:                 a.looking,
		browsing:                a.browsing,
		pinned:                  a.pinned,
		install:                 a.install,
		lookErr:                 a.lookErr,
		gameInfo:                a.gameInfo,
		gameInfoErr:             a.gameInfoErr,
		patching:                a.patching,
		launching:               a.launching,
		launchErr:               a.launchErr,
		launched:                a.launched,
		gameRunning:             a.gameRunning,
		vanillaPending:          a.vanillaPending,
		modsDisabled:            a.modsDisabled,
		modsSwitching:           a.modsSwitching,
		modsToggleErr:           a.modsToggleErr,
		blocked:                 a.blocked,
		restored:                a.restored,
		restoreErr:              a.restoreErr,
		cacheBusy:               a.cacheBusy,
		cacheErr:                a.cacheErr,
		theme:                   a.theme,
		modsLayout:              a.modsLayout,
		modsSort:                a.modsSort,
		modsEnabledOnly:         a.modsEnabledOnly,
		modsUpdatableOnly:       a.modsUpdatableOnly,
		modsSelecting:           a.modsSelecting,
		fileservers:             slices.Clone(a.fileservers),
		fileserversBusy:         a.fileserversBusy,
		fileserversErr:          a.fileserversErr,
		fileserverPreference:    a.fileserverPreference,
		fileserverLatency:       maps.Clone(a.fileserverLatency),
		probingFileservers:      a.probingFileservers,
		allowMultipleSkins:      a.allowMultipleSkins,
		skipSkinConflictWarning: a.skipSkinConflictWarning,
	}
}

// start looks for the game the way the settings say to. They are read before
// the app runs rather than here, because the appearance has to be known before
// the first frame is drawn.
func (a *app) start(cfg config.Config, cfgErr error) {
	// A session the app was following when it last ended is picked up again,
	// whether its game is still running or has closed in the meantime. With
	// mods switched off globally there is no session to follow: the switch
	// is the state, and a leftover one-shot session from before it existed is
	// dropped rather than restored once.
	a.modsDisabled = cfg.ModsDisabled
	if a.modsDisabled {
		a.vanillaPending, a.vanillaSeen = false, false
	} else {
		a.vanillaPending, a.vanillaSeen = cfg.VanillaPending, cfg.VanillaSeen
	}
	a.profileFolder = cfg.ProfileFolder
	a.allowMultipleSkins = cfg.AllowMultipleSkins
	a.skipSkinConflictWarning = cfg.SkipSkinConflictWarning
	a.modsLayout = cfg.ModsLayout
	a.modsSort = cfg.ModsSort
	a.modsEnabledOnly = cfg.ModsEnabledOnly
	a.fileserverPreference = fileserverPreference(cfg.FileserverPreference)
	a.fileserverLatency = cfg.FileserverLatencyMs
	if a.fileserverLatency == nil {
		a.fileserverLatency = map[string]int64{}
	}
	// The proxy is in effect before the first request this run makes. A
	// setting that cannot be used is kept as it is and shown on the settings
	// page; the environment's proxy is used until it is fixed.
	a.proxyConfig = cfg.Proxy.Normalized()
	a.resetProxyDraft()
	if err := a.useProxy(a.proxyConfig); err != nil {
		a.proxyErr = "代理没有生效：" + err.Error()
	}
	// The named profiles are read before the lookup starts, so that the first
	// frame already names the profile in use.
	if path := config.ProfilesPath(a.configPath); path != "" {
		book, err := config.LoadProfiles(path)
		a.profiles = book.Profiles
		if err != nil {
			a.profilesErr = err.Error()
		}
	}
	// What is known about the installed mods is read before the lookup, so the
	// first frame already shows their names rather than their ids.
	if path := config.LibraryPath(a.configPath); path != "" {
		library, err := config.LoadLibrary(path)
		a.library = library.Mods
		if err != nil {
			log.Printf("reading the mod library: %v", err)
		}
	}
	a.initHealth()
	if cfgErr != nil {
		// The directory the user chose last time is not in effect, so the app
		// detects the game instead, and says why.
		a.look("", false, cfgErr)
		return
	}
	if cfg.GamePath != "" {
		a.pathInput = cfg.GamePath
	}
	// The settings already hold this, so there is nothing to write back.
	a.look(cfg.GamePath, false, nil)
}

// usePath takes the directory the user typed, and makes it the one the app
// uses. An empty field is refused here rather than treated as a request to
// detect the game, which is what 重新检测 is for.
func (a *app) usePath() {
	path := strings.TrimSpace(a.pathInput)
	if path == "" {
		a.fail("先填一个目录，或者用「选择目录」选一个。")
		return
	}
	a.look(path, true, nil)
}

// detect looks for the game through Steam again, and drops the directory the
// user pinned: this is the way back to automatic detection.
func (a *app) detect() {
	a.mu.Lock()
	// Dropped from the moment it is asked for, so the window stops naming a
	// directory the app is no longer using while the lookup runs.
	a.pinned, a.install = "", nil
	a.mu.Unlock()
	a.look("", true, nil)
}

// browse shows the system's directory picker and uses what the user chose. The
// dialog blocks until it is dismissed, so it runs off the main thread. from is
// where the picker opens, which the caller reads on the main thread.
func (a *app) browse(from string) {
	a.mu.Lock()
	if a.browsing {
		a.mu.Unlock()
		return
	}
	a.browsing = true
	a.mu.Unlock()
	a.invalidate()

	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:      a.win,
			Title:       "选择 Deadlock 目录",
			Message:     "选到游戏自己的那一层，就是包含 game/citadel 的目录。",
			DefaultPath: from,
			Directory:   true,
		})
		a.publish(func() {
			a.mu.Lock()
			a.browsing = false
			a.mu.Unlock()
			switch {
			case err != nil:
				a.fail(err.Error())
			case len(paths) > 0:
				a.pathInput = paths[0]
				a.usePath()
			}
			// Otherwise the user canceled, and nothing changes.
		})
	}()
}

// look finds the installation to use: the one at pinned, or the one detection
// finds when pinned is empty. remember writes pinned to the settings file as
// the directory to use from now on. warn is reported beside the result, for a
// failure that does not stop the lookup.
//
// A lookup that finds nothing changes only what the window says, never what
// the app uses, so a mistyped directory is not the one the app starts with
// next time. An empty pinned is the exception: it is written either way,
// because dropping a pinned directory is what 重新检测 asks for.
//
// It reads and writes the disk, so it runs off the main thread, and the window
// shows itself as busy until it is done.
func (a *app) look(pinned string, remember bool, warn error) {
	a.mu.Lock()
	a.looking, a.lookErr = true, ""
	// The profile is fixed here rather than read again after the lookup: a
	// switch that lands in between must not make this read the mods of one
	// profile and publish them as the other's.
	folder := a.profileFolder
	a.mu.Unlock()
	a.invalidate()

	go func() {
		install, lookErr := game.Resolve(pinned)

		var saveErr error
		if remember && (lookErr == nil || pinned == "") {
			saveErr = a.saveSettings(pinned)
		}

		// The mods are read in the same pass as the game directory is found,
		// so that a change of directory shows its mods in one step rather than
		// leaving the list of the old one up.
		var mods []addons.Mod
		var modsErr string
		var info game.GameInfo
		var infoErr string
		var profiles []config.Profile
		var present map[string]bool
		var profilesErr string
		scanned := false
		if lookErr == nil {
			// An update that could not clear its backup, in this run or before
			// a crash, leaves a directory the game never reads. This is the
			// first quiet moment after the profile is known.
			a.pruneReplaced(profileFor(install, folder))
			var readErr error
			mods, readErr = profileFor(install, folder).Read()
			if readErr != nil {
				modsErr = readErr.Error()
			}
			if info, readErr = install.ReadGameInfo(); readErr != nil {
				infoErr = readErr.Error()
			}
			if list, found, changed, err := a.scanProfiles(install); err != nil {
				profilesErr = err.Error()
			} else {
				profiles, present, scanned = list, found, true
				if changed {
					if err := a.saveProfiles(profiles); err != nil {
						profilesErr = err.Error()
					}
				}
			}
		}
		if lookErr == nil {
			// Mods installed by the Tauri build or by hand have no entry yet;
			// their names and pictures are looked up in the background, and
			// the list shows their ids until that arrives.
			a.fillModInfo(mods)
		}

		// errors.Join keeps the ones that are not nil, and returns nil when
		// they all are.
		var message string
		if err := errors.Join(warn, saveErr, lookErr); err != nil {
			message = err.Error()
		}

		a.publish(func() {
			a.mu.Lock()
			defer a.mu.Unlock()
			a.looking = false
			a.lookErr = message
			// A switch that landed while the lookup ran has already put its
			// own mods and profile in place, and is newer than this read.
			if a.profileFolder == folder {
				a.mods, a.modsErr = mods, modsErr
				// A different directory or profile can hold another set of
				// mods, so the last check no longer stands for what is shown,
				// and the new set gets the page's own check again.
				a.checkedAt = time.Time{}
				a.autoChecked = false
				a.healthEpoch++
			}
			a.gameInfo, a.gameInfoErr = info, infoErr
			if lookErr != nil {
				return
			}
			if scanned {
				a.profiles, a.profilePresent = profiles, present
				a.profilesErr = profilesErr
			} else if profilesErr != "" {
				a.profilesErr = profilesErr
			}
			a.pinned, a.install = pinned, install
		})
	}()
}

// saveSettings remembers the directory to use from now on, "" to detect the
// game through Steam, the profile in use and the appearance. It writes a file,
// so it runs off the main thread; the values are read here, in one lock,
// because the settings page and a switch can change them while this runs.
func (a *app) saveSettings(pinned string) error {
	a.mu.Lock()
	folder := a.profileFolder
	a.mu.Unlock()
	return a.saveSettingsFor(pinned, folder)
}

// saveSettingsFor is saveSettings for a profile that may not be the one in
// a.profileFolder yet, which is what a switch writes: the file has to name the
// new profile before the window does, or a frame in between would save the old
// one over it.
func (a *app) saveSettingsFor(pinned, folder string) error {
	if a.configPath == "" {
		return nil
	}
	a.settingsMu.Lock()
	defer a.settingsMu.Unlock()

	a.mu.Lock()
	cfg := config.Config{
		GamePath:                pinned,
		ProfileFolder:           folder,
		Theme:                   string(a.theme),
		ModsLayout:              a.modsLayout,
		ModsSort:                a.modsSort,
		ModsEnabledOnly:         a.modsEnabledOnly,
		FileserverPreference:    a.fileserverPreference,
		FileserverLatencyMs:     maps.Clone(a.fileserverLatency),
		VanillaPending:          a.vanillaPending,
		VanillaSeen:             a.vanillaSeen,
		ModsDisabled:            a.modsDisabled,
		AllowMultipleSkins:      a.allowMultipleSkins,
		SkipSkinConflictWarning: a.skipSkinConflictWarning,
		Proxy:                   a.proxyConfig,
	}
	a.mu.Unlock()
	return cfg.Save(a.configPath)
}

// rememberSession writes what the app is waiting on into the settings file, so
// that a restart in the middle of a session still puts the mods back when it
// ends. A failure is logged rather than shown: the run in progress already
// knows what it is waiting for, and only the next one would lose it.
func (a *app) rememberSession() {
	a.mu.Lock()
	pinned := a.pinned
	a.mu.Unlock()
	if err := a.saveSettings(pinned); err != nil {
		log.Printf("remembering the game session: %v", err)
	}
}

// clearVanillaSession forgets a launch without mods, which something else has
// just superseded: a mod was switched, the paths were applied, or a newer
// launch was made. It reports whether there was one to forget, and must be
// called with mu held.
func (a *app) clearVanillaSession() bool {
	if !a.vanillaPending && !a.vanillaSeen {
		return false
	}
	a.vanillaPending, a.vanillaSeen = false, false
	return true
}

// appearance is the appearance in effect.
func (a *app) appearance() mygo.ThemeSource {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.theme
}

// paint decides the appearance of the frame.
//
// The frame is drawn in the app's own palettes (theme.go) rather than Mygo's
// stock ones. 「跟随系统」reads the appearance the frame was built with, which
// follows the desktop, and picks the matching palette; the two explicit ones
// pick theirs regardless of the desktop. Doing this here rather than leaving
// the built-in theme in place is what keeps the first frame and every system
// switch in the app's colors on all platforms.
func (a *app) paint(c *ui.Context) {
	dark := c.Theme().Dark
	switch a.appearance() {
	case mygo.ThemeLight:
		dark = false
	case mygo.ThemeDark:
		dark = true
	}
	if dark {
		c.SetTheme(darkTheme())
	} else {
		c.SetTheme(lightTheme())
	}
}

// applyTheme makes a running app use source, and records it for the settings
// page to show. It is the main thread's, and writes nothing.
//
// Telling Mygo is left until there is a window, because the call it makes needs
// a running event loop to take it, and there is none before the app is up or in
// a test. The appearance the app opens in is set in main, before it runs.
func (a *app) applyTheme(source mygo.ThemeSource) {
	a.mu.Lock()
	a.theme = source
	a.mu.Unlock()

	if a.win == nil {
		return
	}
	if tellsModule() {
		mygo.Theme.SetSource(source)
	}
	a.invalidate()
}

// tellsModule says whether Mygo is told the appearance as well as the frame
// being drawn in it. On Windows that is what draws the window the desktop puts
// around the content in the chosen appearance, so the frame and its title bar
// agree. Linux is left out, and the cost is the window's own
// background: it keeps the desktop's appearance rather than the chosen one,
// which shows in the band around the content while the window is resized.
//
// What leaving it out buys is 「跟随系统」. Handing Linux a source writes
// gtk-application-prefer-dark-theme, and for anything but an explicit light or
// dark the backend reads that property back before it reaches the desktop
// portal. The GTK 3 this backend uses has no portal support of its own -- the
// property is the application's -- so nothing ever clears what was written:
// 「跟随系统」on a dark desktop would answer dark for the rest of the session,
// however the desktop changed. Left alone the property is false, the portal
// answers, and the desktop is followed, which is what 「跟随系统」wants.
//
// mygo 0.6.0 answers an explicit light or dark with the source it was given,
// before reading the property, so that half would work now; it is the other half
// that keeps Linux out.
//
// Handing a source over is also how the desktop's notice about the appearance
// comes back, and the desktop sends it whether or not the value differs, so an
// app that answered one with a source would answer its own answer for as long
// as it ran. Nothing here answers it: the notice is Mygo's to act on, and it
// redraws by itself.
func tellsModule() bool { return runtime.GOOS != "linux" }

// setTheme is applyTheme for an appearance the user chose, which is also
// remembered. It is the main thread's, called by the control that chose it.
func (a *app) setTheme(source mygo.ThemeSource) {
	a.applyTheme(source)

	a.mu.Lock()
	pinned := a.pinned
	a.mu.Unlock()
	if err := a.saveSettings(pinned); err != nil {
		a.fail(err.Error())
	}
}

// setModsLayout records how the mods page shows the installed mods, which is
// remembered for the next run. It writes the settings file, so the save runs
// off the main thread, as the download route's does.
func (a *app) setModsLayout(layout string) {
	a.mu.Lock()
	if a.modsLayout == layout {
		a.mu.Unlock()
		return
	}
	a.modsLayout = layout
	pinned := a.pinned
	a.mu.Unlock()
	a.invalidate()

	go func() {
		if err := a.saveSettings(pinned); err != nil {
			log.Printf("saving the mods layout: %v", err)
		}
	}()
}

// setModsSort records the order the mods page shows the installed mods in,
// which is remembered for the next run. It writes the settings file, so the
// save runs off the main thread, as the layout's does.
func (a *app) setModsSort(mode string) {
	a.mu.Lock()
	if a.modsSort == mode {
		a.mu.Unlock()
		return
	}
	a.modsSort = mode
	pinned := a.pinned
	a.mu.Unlock()
	a.invalidate()

	go func() {
		if err := a.saveSettings(pinned); err != nil {
			log.Printf("saving the mods sort: %v", err)
		}
	}()
}

// pruneReplaced clears the backup directories a failed or interrupted update
// left in a profile. It is only ever called from a goroutine that is already
// off the main thread, and a failure is logged rather than shown: leftover
// files are worth nothing, but they are not worth interrupting the user for.
func (a *app) pruneReplaced(profile addons.Profile) {
	if err := profile.PruneReplaced(); err != nil {
		log.Printf("cleaning up replaced files in %s: %v", profile.Dir, err)
	}
}

// fail shows a message in place of the game directory.
func (a *app) fail(message string) {
	a.mu.Lock()
	a.lookErr = message
	a.mu.Unlock()
	a.invalidate()
}

// publish applies fn where the view can see it: on the main thread once the
// window exists, and right away before that, which is how tests run.
func (a *app) publish(fn func()) {
	if a.win == nil {
		fn()
		return
	}
	a.win.Update(fn)
}

// invalidate asks for a redraw, which is safe from any goroutine. Before the
// window exists there is nothing to redraw. The transfers window is redrawn
// too: a download's progress belongs to both.
func (a *app) invalidate() {
	if a.win != nil {
		a.win.Invalidate()
	}
	if win := a.transfers.window(); win != nil && !win.IsDestroyed() {
		win.Invalidate()
	}
}

// Run starts the app and blocks until its window closes. It is what the
// command's main calls; everything below the window -- settings, picture
// cache, appearance, the game's process list -- is set up here, before the
// first frame is drawn.
func Run() {
	// The version comes from the build, which mygo build takes from mygo.json.
	// The user agent and the about section show the same one.
	if version := mygo.App.Version(); version != "" {
		about.Version = version
	}
	// The update window is Mygo's, drawn native like the rest of the app: it
	// checks in the background, shows the release notes, and installs the
	// signed update. The settings page reads the same preferences through the
	// hooks below.
	mygo.Use(native.Plugin)
	a := newApp()
	a.appUpdates = updaterHooks{
		Ready:                 mygo.Updater.Enabled(),
		Check:                 updater.CheckForUpdates,
		AutomaticChecks:       updater.AutomaticChecks,
		SetAutomaticChecks:    updater.SetAutomaticChecks,
		AutomaticDownloads:    updater.AutomaticDownloads,
		SetAutomaticDownloads: updater.SetAutomaticDownloads,
		LastCheck:             updater.LastCheck,
		OnChange:              updater.OnChange,
	}
	// The checkboxes and the last-check time are the plugin's state: redraw
	// when it changes, whether the user changed it in the window or a check
	// finished.
	if a.appUpdates.OnChange != nil {
		a.appUpdates.OnChange(a.invalidate)
	}
	var cfg config.Config
	var cfgErr error
	if path, err := config.Path(); err != nil {
		log.Printf("settings will not be kept: %v", err)
	} else {
		// The settings of a build from before the rename are carried over once,
		// so that the game directory it found is still known.
		if err := config.Adopt(path); err != nil {
			log.Printf("settings from before the rename were not carried over: %v", err)
		}
		a.configPath = path
		cfg, cfgErr = config.Load(path)
	}
	// Pictures are kept between runs under the platform's cache directory,
	// where the system and the user treat them as disposable. A machine with no
	// such directory runs with the memory cache alone.
	if dir, err := imagecache.Path(); err != nil {
		log.Printf("pictures will not be kept between runs: %v", err)
	} else if cache, err := imagecache.Open(dir, imagecache.DefaultBudget); err != nil {
		log.Printf("pictures will not be kept between runs: %v", err)
	} else {
		a.useImageCache(cache)
	}
	// The appearance has to be known before the app runs, so the first frame is
	// drawn in it rather than in the system's and then changing: paint reads what
	// was chosen, and Run applies what the module was told beforehand.
	a.theme = themeSource(cfg.Theme)
	if tellsModule() {
		mygo.Theme.SetSource(a.theme)
	}

	mygo.App.WhenReady(func() {
		a.win = mygo.NewWindow(mygo.WindowOptions{
			Title:     "MyLock",
			Width:     1280,
			Height:    800,
			MinWidth:  880,
			MinHeight: 560,
			// Opens where the user left it last time.
			StateKey: "main",
			// The window shows the interface Mygo draws, not a web page.
			Content: ui.View(a.view),
		})
		a.start(cfg, cfgErr)
		// The game's process list is followed from here on: it decides
		// whether the mods can be moved, and when a session without them has
		// ended.
		go a.watchGame()
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
