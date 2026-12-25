package app

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"

	"github.com/BabyLy233/mylock/internal/gb"
)

var (
	// kinds are the three listings the catalogue keeps Deadlock's mods in, with
	// what the tabs call them. They are listed apart rather than together
	// because the API numbers them apart: a mod and a sound pack can both be 42.
	kinds      = []gb.Kind{gb.Mod, gb.Sound, gb.Wip}
	kindLabels = []string{"模组", "音效", "制作中"}

	// orders are how a listing can be sorted, with what the tabs call them.
	orders      = []gb.Order{gb.Updated, gb.Liked, gb.Downloaded}
	orderLabels = []string{"最近更新", "最多点赞", "最多下载"}
)

// store is the mod store: GameBanana's catalogue of Deadlock mods, which is
// where every mod the app installs comes from.
//
// The controls are bound to directly, and only the main thread touches them.
// Everything a request brings back is guarded by mu, because requests run on
// goroutines of their own.
type store struct {
	app *app

	// query, kind, order and page are what the controls ask for. Only the main
	// thread touches them, and load reads them before it hands the request to a
	// goroutine.
	query string
	kind  int
	order int
	page  int
	// category and hero are what the filters ask for, by the names a person
	// reads: the id the API wants is looked up in the tree that was read for
	// the kind. An empty category is the whole listing, and an empty hero is
	// every section under the chosen category.
	category string
	hero     string
	// started reports whether the catalogue has been read at all, which happens
	// the first time the page is shown rather than at startup: a user who never
	// opens the store never asks the API for anything.
	started bool
	mu      sync.Mutex
	// seq counts the requests made, so that a reply can be told apart from the
	// one the page is waiting for.
	seq     int
	loading bool
	err     string
	// raw is the page as the API sent it, and items the part of it the filters
	// let through. The adult filter is applied to raw again when it changes,
	// so that hiding something does not need another request.
	raw    []gb.Submission
	filter pageFilter
	items  []gb.Submission
	total  int
	more   bool
	// hideNSFW is whether the submissions the catalogue marks for adults are
	// left out. The app opens showing them, which is what the site's own
	// listings do.
	hideNSFW   bool
	hiddenNSFW int
	// chosen is the item the detail panel is showing, -1 for none.
	chosen int
	// shared is the submission a share link, or the skins page, opened. It is
	// shown instead of one of items, because the listing may not hold it: the
	// link names a mod of its own, and the listing behind it is read for the
	// link's kind.
	// Only the main thread touches it.
	shared gb.Submission
	// copiedShare is the slug of the mod whose share link was just copied, so
	// that its page can say so. Only the main thread touches it.
	copiedShare string

	// categories is the tree of the kind being shown, and subcategories the
	// sections under the chosen root. Both are read from the API, so both can
	// be on their way or have failed.
	categories        []gb.Category
	categoriesBusy    bool
	categoriesErr     string
	categoriesSeq     int
	subcategories     []gb.Category
	subcategoriesBusy bool
	subcategoriesErr  string
	subcategoriesSeq  int
	// subsCache keeps a root's sections once read, so that going back to a
	// category does not ask again.
	subsCache map[int][]gb.Category

	// The chosen mod's own page -- what its author wrote, its pictures and its
	// files -- which is read when it is opened.
	profile     gb.Profile
	profileBusy bool
	profileErr  string
	// writeUp is that page's write-up, as text: the API gives it as HTML, and
	// turning it into something to read is work of its own, so a reply does it
	// once rather than every frame.
	writeUp string
	// picked is the downloads of the chosen mod the user means to install, by
	// file id. An author often publishes several -- variants of a skin, a base
	// file and its extras -- and they are installed together as one mod.
	picked map[int]bool

	// conflict is the install held back for the user's answer about a hero
	// that already wears a skin, nil when there is nothing to ask. Only the
	// main thread touches it.
	conflict *skinConflict
	// pendingHeroSearch reports that the listing is being narrowed to a hero
	// opened from the skins page: the category tree and its sections have to
	// be read before the request can be made with the section's id.
	pendingHeroSearch bool

	// viewer is the screenshot the user opened out of the row of them, if any.
	viewer viewer

	// installErr and installed are what the last install started from here left
	// for a mod, by slug. One mod's outcome is not another's: some mods can be
	// installing while others are already done.
	installErr map[string]string
	installed  map[string]string
}

func newStore(a *app) *store {
	return &store{
		app:        a,
		chosen:     -1,
		page:       1,
		subsCache:  make(map[int][]gb.Category),
		installErr: make(map[string]string),
		installed:  make(map[string]string),
	}
}

// pageFilter is what narrowed the page that is up. A listing is narrowed by
// the server itself, which is what keeps its count and its pages right; a
// search is narrowed here, because the search endpoint accepts a filter and
// then ignores it.
type pageFilter struct {
	// search reports that the page came from the search rather than a listing.
	search bool
	// category and hero are the names the filters chose, empty for every one.
	category string
	hero     string
}

// The option that stands for "no filter" in the two selection controls. It is
// a word rather than an empty string because a control shows what it was
// given, and an empty option reads as a broken one.
const (
	allCategories    = "全部分类"
	allSubcategories = "全部"
)

// shown is what the view reads about the last requests, taken in one lock.
type shown struct {
	loading bool
	err     string
	items   []gb.Submission
	total   int
	more    bool
	chosen  int
	// mod is the submission whose page is open, from the listing or from a
	// share link, and opened says one is. The zero submission is no page.
	mod    gb.Submission
	opened bool

	profile     gb.Profile
	profileBusy bool
	profileErr  string
	writeUp     string
	picked      map[int]bool

	installErr string
	installed  string
	// gameRunning is whether Deadlock is running, in which case nothing may be
	// installed into the files it holds.
	gameRunning bool

	// The filters: what is chosen, what the adult filter took out of the page,
	// and the category tree the selections are offered from.
	category          string
	hero              string
	hideNSFW          bool
	hiddenNSFW        int
	categories        []gb.Category
	categoriesBusy    bool
	categoriesErr     string
	subcategories     []gb.Category
	subcategoriesBusy bool
	subcategoriesErr  string
}

// view is the store: a search box over the catalogue, the catalogue itself, and
// what the user has opened out of it.
func (s *store) view() {
	c := ui.Current()
	if !s.started {
		s.started = true
		s.load()
		// The tree is read when the page is opened rather than when a filter
		// is first reached for, so that the controls are ready by then.
		s.loadCategories()
	}
	state := s.shown()
	t := ui.Untrack(c.Theme)
	s.conflictDialog()

	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(24, 24, 18, 24), style.Gap(14), style.Justify(style.Start)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Gap(12), style.Align(style.Center)).Children(func() {
			ui.Column().Style(style.Gap(2)).Children(func() {
				ui.Text("模组商店").Style(style.FontSize(24), style.FontWeight(style.Bold))
				ui.Text("浏览 GameBanana 上 Deadlock 的模组、音效与制作中作品。").
					Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
			})
			ui.Spacer()
			ui.TextInput(bindValue(s.app, &s.query, true)).
				Placeholder("搜索模组，或粘贴分享链接…").
				OnSubmit(s.applySearch).Style(style.Width(300))

			search := ui.Button("").Label("搜索").OnClick(s.applySearch)
			search.Children(func() { actionIcon(iconSearch, "搜索") })
		})

		// The filters live in one panel so the listing keeps a single calm
		// band above it rather than a scatter of controls on the page.
		ui.Column().Style(style.Width(style.Fill), style.Padding(12), style.Gap(10), style.Background(style.Palette.
			Surface), style.BorderWidth(1), style.BorderColor(style.Palette.
			Border), style.Radius(14), style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 2, Spread: 0, Color: shadowColor(t)})).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Gap(16), style.Align(style.Center), style.Wrap(true)).Children(func() {
				kind := ui.NewSignal(s.kind)
				ui.Tabs(kind, kindLabels...).OnChange(func() {
					// The three kinds have category trees of their own, so what
					// was chosen for one means nothing for another.
					s.kind = kind.Peek()
					s.category, s.hero = "", ""
					s.pendingHeroSearch = false
					s.resetCategories()
					s.loadCategories()
					s.search()
				})
				order := ui.NewSignal(s.order)
				ui.Tabs(order, orderLabels...).OnChange(func() {
					s.order = order.Peek()
					s.search()
				})
			})
			s.filterRow(state)
		})

		if state.opened {
			s.detail(state)
			return
		}
		s.list(state)
	})
}

// filterRow is what narrows the listing: the category tree, the sections under
// the chosen category, and the adult filter.
func (s *store) filterRow(state shown) {
	ui.Column().Style(style.Width(style.Fill), style.Gap(6)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Gap(16), style.Align(style.End), style.Wrap(true)).Children(func() {
			s.categorySelect(state)
			s.subcategorySelect(state)
			ui.Column().Style(style.Gap(4)).Children(func() {
				hide := ui.NewSignal(state.hideNSFW)
				ui.Checkbox(hide, "隐藏 NSFW").OnChange(func() {
					s.setHideNSFW(hide.Peek())
				})
			})
			if state.hiddenNSFW > 0 {
				ui.Textf("本页隐藏了 %d 个", state.hiddenNSFW).
					Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
			}
		})
		// A tree that could not be read leaves the listing usable and says so
		// here, rather than taking the whole page down with it.
		if state.categoriesErr != "" {
			ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
				ui.Text("读不到分类："+state.categoriesErr).
					Style(style.FontSize(12), style.TextColor(style.Palette.Danger))
				ui.Button("重试").OnClick(s.loadCategories)
			})
		}
		if state.subcategoriesErr != "" {
			ui.Text("读不到子分类："+state.subcategoriesErr).
				Style(style.FontSize(12), style.TextColor(style.Palette.Danger))
		}
	})
}

// categorySelect offers the roots of the chosen kind. It is left out until they
// have been read, which is a moment after the store opens.
func (s *store) categorySelect(state shown) {
	switch {
	case state.categoriesBusy && len(state.categories) == 0:
		ui.Text("正在读取分类…").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
		return
	case len(state.categories) == 0:
		return
	}

	options := make([]string, 0, len(state.categories)+1)
	options = append(options, allCategories)
	for _, category := range state.categories {
		options = append(options, category.Name)
	}

	ui.Text("分类").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
	chosen := state.category
	if chosen == "" {
		chosen = allCategories
	}
	chosenSig := ui.NewSignal(chosen)
	ui.Select(chosenSig, options).Label("分类").OnChange(func() {
		value := chosenSig.Peek()
		if value == allCategories {
			value = ""
		}
		s.chooseCategory(value)
	})
}

// subcategorySelect offers the sections under the chosen root. Under Skins
// these are the heroes; under HUD or Model Replacement they are the parts of
// the game the mod changes. It is only there when the root has sections.
func (s *store) subcategorySelect(state shown) {
	if state.category == "" {
		return
	}

	if state.subcategoriesBusy && len(state.subcategories) == 0 {
		ui.Text("正在读取子分类…").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
		return
	}
	if len(state.subcategories) == 0 {
		return
	}

	options := make([]string, 0, len(state.subcategories)+1)
	options = append(options, allSubcategories)
	for _, subcategory := range state.subcategories {
		options = append(options, subcategory.Name)
	}

	ui.Text("子分类").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
	chosen := state.hero
	if chosen == "" {
		chosen = allSubcategories
	}
	chosenSig := ui.NewSignal(chosen)
	ui.Select(chosenSig, options).Label("子分类").OnChange(func() {
		value := chosenSig.Peek()
		if value == allSubcategories {
			value = ""
		}
		s.chooseHero(value)
	})
}

// chooseCategory narrows the listing to one root category, and forgets the
// section chosen under the one before: a hero of the old tree is not a section
// of the new one.
func (s *store) chooseCategory(name string) {
	s.category, s.hero = name, ""
	s.pendingHeroSearch = false
	s.loadSubcategories(name)
	s.search()
}

// chooseHero narrows the listing to one section of the chosen category. The API
// takes a section's id on its own, without the root beside it.
func (s *store) chooseHero(name string) {
	s.hero = name
	s.pendingHeroSearch = false
	s.search()
}

// openHero is the skins page's way into the store: the Skins listing narrowed
// to one hero. The section's id is what the listing is asked for, and it is
// only known once the tree has been read, so the search waits for it.
func (s *store) openHero(hero string) {
	s.started = true
	s.kind = slices.Index(kinds, gb.Mod)
	s.category, s.hero = "Skins", hero
	s.query, s.page = "", 1
	s.pendingHeroSearch = true
	s.back()
	s.resetCategories()
	s.loadCategories()
}

// applySearch is the search the user asked for. A share link pasted into the
// box opens the mod it names rather than being searched for, which is what
// sharing one is for. It gives up the hero the skins page opened the store for:
// the controls' choice is the newer one.
func (s *store) applySearch() {
	s.pendingHeroSearch = false
	if kind, id, ok := parseShare(s.query, kinds[s.kind]); ok {
		s.openSubmission(kind, id)
		return
	}
	s.search()
}

// openSubmission shows the mod a share link, or the skins page, names, whether
// or not the listing that is up holds it. The tab moves to the submission's
// kind and the listing behind the page is read again for that kind, so that
// 返回 leaves the user where the mod lives rather than in the tab they came
// from.
func (s *store) openSubmission(kind gb.Kind, id int) {
	s.started = true
	if index := slices.Index(kinds, kind); index >= 0 {
		s.kind = index
	}
	s.query = ""
	s.page = 1
	s.category, s.hero = "", ""
	s.pendingHeroSearch = false
	s.closePicture()

	// What the mod was installed from, if it was installed from here: opening
	// it shows the same files the store would have shown it with.
	s.app.mu.Lock()
	installed := slices.Clone(s.app.library[gb.Submission{Kind: kind, ID: id}.Slug()].FileIDs)
	s.app.mu.Unlock()

	s.mu.Lock()
	// A listing asked for before the jump is not this one: it is for another
	// kind, or for the words the search box held then.
	s.seq++
	s.loading = false
	s.err = ""
	s.raw, s.items, s.total, s.more = nil, nil, 0, false
	s.chosen = -1
	// The page is drawn from the name and number the link carries while its
	// own reply is on its way.
	s.shared = gb.Submission{Kind: kind, ID: id}
	s.profile, s.profileErr, s.writeUp = gb.Profile{}, "", ""
	s.picked = nil
	s.profileBusy = true
	s.copiedShare = ""
	s.mu.Unlock()
	s.app.invalidate()

	s.resetCategories()
	s.loadCategories()
	s.load()

	go func() {
		profile, err := s.app.catalogue.Profile(context.Background(), kind, id)
		var message string
		if err != nil {
			message = err.Error()
		}
		writeUp := richtext.ParseHTML(profile.Text).PlainText()
		s.app.publish(func() {
			s.mu.Lock()
			defer s.mu.Unlock()
			// Another mod was opened, or the page was left, while this was in
			// flight.
			if s.shared.ID != id || s.shared.Kind != kind {
				return
			}
			s.profileBusy = false
			s.profile, s.profileErr = profile, message
			s.writeUp = writeUp
			if err != nil {
				return
			}
			shared := profile.Submission
			if shared.ID == 0 {
				shared.ID = id
			}
			if shared.Kind == "" {
				shared.Kind = kind
			}
			s.shared = shared
			s.picked = defaultPicked(profile.Files, installed)
		})
	}()
}

// setHideNSFW leaves the adult-marked submissions out, or puts them back. The
// page the API sent is kept, so this is a redraw rather than a request.
func (s *store) setHideNSFW(hide bool) {
	s.mu.Lock()
	if s.hideNSFW == hide {
		s.mu.Unlock()
		return
	}
	s.hideNSFW = hide
	s.filterLocked()
	// What was open was an item of the list that just changed. A page opened
	// from outside the listing is not one of the list's, and stays as it is.
	if s.chosen >= 0 {
		s.chosen = -1
		s.profile, s.profileErr, s.writeUp = gb.Profile{}, "", ""
	}
	s.mu.Unlock()
	s.closePicture()
	s.app.invalidate()
}

// loadCategories reads the roots of the kind being shown.
func (s *store) loadCategories() {
	kind := kinds[s.kind]
	s.mu.Lock()
	s.categoriesSeq++
	seq := s.categoriesSeq
	s.categoriesBusy = true
	s.categoriesErr = ""
	s.mu.Unlock()
	s.app.invalidate()

	go func() {
		categories, err := s.app.catalogue.Categories(context.Background(), kind, 0)
		var message string
		if err != nil {
			message = err.Error()
		}
		var follow string
		s.app.publish(func() {
			s.mu.Lock()
			// A reply for a kind the tabs have left is not this page's.
			if seq != s.categoriesSeq {
				s.mu.Unlock()
				return
			}
			s.categoriesBusy = false
			s.categoriesErr = message
			if err == nil {
				s.categories = categories
				// The skins page opened the store for a hero, and the
				// sections under its category are what give that hero an id.
				if s.pendingHeroSearch {
					follow = s.category
				}
			}
			s.mu.Unlock()
			if follow != "" {
				s.loadSubcategories(follow)
			}
		})
	}()
}

// resetCategories forgets the tree of the kind that was shown. What is in
// flight for it is dropped when it lands.
func (s *store) resetCategories() {
	s.mu.Lock()
	s.categories, s.categoriesErr, s.categoriesBusy = nil, "", false
	s.categoriesSeq++
	s.subcategories, s.subcategoriesErr, s.subcategoriesBusy = nil, "", false
	s.subcategoriesSeq++
	s.mu.Unlock()
}

// loadSubcategories reads the sections under the named root, from the cache
// when it has them. A root without sections, and no root at all, clear what
// was there.
func (s *store) loadSubcategories(rootName string) {
	kind := kinds[s.kind]

	s.mu.Lock()
	s.subcategoriesSeq++
	seq := s.subcategoriesSeq
	s.subcategories, s.subcategoriesErr = nil, ""
	s.subcategoriesBusy = false

	if rootName == "" {
		follow := s.pendingHeroSearch
		s.pendingHeroSearch = false
		s.mu.Unlock()
		if follow {
			s.search()
		}
		return
	}
	root, children := 0, 0
	for _, category := range s.categories {
		if category.Name == rootName {
			root, children = category.ID, category.Children
			break
		}
	}
	if root == 0 || children == 0 {
		follow := s.pendingHeroSearch
		s.pendingHeroSearch = false
		s.mu.Unlock()
		if follow {
			s.search()
		}
		return
	}
	if cached, ok := s.subsCache[root]; ok {
		s.subcategories = cached
		follow := s.pendingHeroSearch
		s.pendingHeroSearch = false
		s.mu.Unlock()
		if follow {
			s.search()
		}
		return
	}
	s.subcategoriesBusy = true
	s.mu.Unlock()
	s.app.invalidate()

	go func() {
		subcategories, err := s.app.catalogue.Categories(context.Background(), kind, root)
		var message string
		if err != nil {
			message = err.Error()
		}
		var follow bool
		s.app.publish(func() {
			s.mu.Lock()
			// Another category was chosen while this was on its way.
			if seq != s.subcategoriesSeq {
				s.mu.Unlock()
				return
			}
			s.subcategoriesBusy = false
			s.subcategoriesErr = message
			if err == nil {
				s.subsCache[root] = subcategories
				s.subcategories = subcategories
			}
			// The listing the skins page asked for can now be narrowed by the
			// section's id, whether or not the read worked: an unfiltered Skins
			// page is still a better answer than none.
			follow = s.pendingHeroSearch
			s.pendingHeroSearch = false
			s.mu.Unlock()
			if follow {
				s.search()
			}
		})
	}()
}

// filterCategoryID is the id the listing is narrowed by, zero for the whole
// listing. A chosen section is more specific than its root, and the API takes
// it on its own.
func (s *store) filterCategoryID(category, hero string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	if hero != "" {
		for _, subcategory := range s.subcategories {
			if subcategory.Name == hero {
				return subcategory.ID
			}
		}
	}
	for _, root := range s.categories {
		if root.Name == category {
			return root.ID
		}
	}
	return 0
}

// filterLocked puts the part of the page the filters let through into items.
// The adult filter and a search's category are applied here; a listing's
// category was applied by the server.
func (s *store) filterLocked() {
	items := make([]gb.Submission, 0, len(s.raw))
	hidden := 0
	for _, submission := range s.raw {
		if s.hideNSFW && submission.NSFW {
			hidden++
			continue
		}
		if s.filter.search && !matchesFilter(submission, s.filter) {
			continue
		}
		items = append(items, submission)
	}
	s.items, s.hiddenNSFW = items, hidden
}

// matchesFilter reports whether a search result is filed under the chosen
// category. A section's name is only meaningful beside its root, so both have
// to match.
func matchesFilter(submission gb.Submission, filter pageFilter) bool {
	switch {
	case filter.hero != "":
		return submission.Category == filter.category && submission.Subcategory == filter.hero
	case filter.category != "":
		return submission.Category == filter.category
	default:
		return true
	}
}

// list shows the catalogue, or why it could not be read.
func (s *store) list(state shown) {
	c := ui.Current()
	t := ui.Untrack(c.Theme)
	switch {
	case state.loading && len(state.items) == 0:
		ui.Column().Style(style.Width(style.Fill), style.Gap(10)).Children(func() {
			ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
				ui.Spinner()
				ui.Text("正在读取商店…").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
			})
			ui.Row().Style(style.Width(style.Fill), style.Gap(12)).Children(func() {
				for range 4 {
					ui.Column().Style(style.Grow(1), style.Height(float32(cardPicture.H)+70), style.Background(style.Palette.
						Surface), style.BorderWidth(1), style.BorderColor(style.Palette.
						Border), style.Radius(14))
				}
			})
		})
		return
	case state.err != "" && len(state.items) == 0:
		emptyState(iconAlert, "读不到模组商店", state.err, func() {
			ui.Button("重试").OnClick(s.load)
		})
		return
	case len(state.items) == 0:
		emptyState(iconStore, "没有找到模组。",
			"换个分类、搜索词，或者之后再试试。", nil)
		return
	}

	// A failure beside a listing that is still up is worth showing: what is
	// below is the listing from before.
	if state.err != "" {
		ui.Row().Style(style.Width(style.Fill), style.Padding(8, 10), style.Gap(8), style.Align(style.Center), style.Background(t.Danger.Mix(t.Surface, 0.9)), style.Radius(10)).Children(func() {
			ui.Icon(iconAlert()).Style(style.Width(14), style.Height(14), style.TextColor(style.Palette.Danger))
			ui.Text(state.err).Style(style.FontSize(12), style.TextColor(style.Palette.Danger))
			ui.Spacer()
			ui.Button("重试").OnClick(s.load)
		})
	}

	ui.GridView(state.items, func(mod gb.Submission) string { return mod.Slug() },
		func(mod gb.Submission, _ ui.ListRow) { s.card(mod) }).
		CellSize(storeCellWidth, storeCellHeight).Style(style.Grow(1))

	s.pager(state)
}

// cardPicture is the room a card's picture is shown in, which is also what it
// is fetched for. The grid's cells are at least as wide as this, and a picture
// fetched for the smallest of them is no worse for the wider ones, which scale
// it down.
var cardPicture = box{W: 200, H: 133}

// The store grid's cells: as wide as a picture, and tall enough for it, the name
// and the line under it.
const (
	storeCellWidth  = 208
	storeCellHeight = 244
)

// card is one mod in the grid: its picture, its name, and enough about it to
// tell it from the ones beside it. Clicking it opens it.
func (s *store) card(mod gb.Submission) {
	c := ui.Current()
	t := ui.Untrack(c.Theme)
	ui.Column().Style(
		style.Width(style.Fill), style.Height(style.Fill), style.Overflow(style.Clip),
		style.Background(style.Palette.Surface), style.BorderWidth(1),
		style.BorderColor(style.Palette.Border), style.Radius(14),
		style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 2, Spread: 0, Color: shadowColor(t)}),
		style.Hover(
			style.Background(style.Palette.SurfaceHover),
			style.BorderColor(t.Accent.Mix(t.Surface, 0.55)),
			style.Shadow(style.BoxShadow{X: 0, Y: 10, Blur: 24, Spread: 0, Color: shadowColor(t)}),
			style.Y(-2),
		),
		cardTransition,
	).OnClick(func() { s.openMod(mod) }).Children(func() {
		ui.Row().Style(style.Width(style.Percent(100)), style.Height(float32(cardPicture.H)), style.Background(style.Palette.
			Background), style.Overflow(style.Clip), style.Justify(style.Center), style.Align(style.Center)).
			Children(func() {
				// A picture that has not arrived yet is a quiet placeholder
				// tile: the card is drawn without it, and the window is redrawn
				// when it comes.
				if bitmap := s.app.thumbnails.get(s.app.cardPicture(mod.ThumbLarge, mod.Thumb, cardPicture), cardPicture, s.app.invalidate); bitmap != nil {
					ui.Image(bitmap).Fit(ui.Cover).
						ObjectPosition(cardObjectPosition.X, cardObjectPosition.Y).Style(style.Width(style.Fill), style.Height(style.Fill))

				} else if mod.Thumb == "" {
					ui.Icon(iconStore()).Style(style.Width(24), style.Height(24), style.TextColor(style.Palette.Border))
				}
				if mod.NSFW {
					ui.Box().Style(style.Position(style.Absolute), style.Top(8), style.Right(8)).Children(func() {
						chip("NSFW", toneDanger, "成人内容标记")
					})
				}
			})
		ui.Column().Style(style.Width(style.Fill), style.Grow(1), style.Padding(10), style.Gap(3)).Children(func() {
			ui.Text(mod.Name).Style(style.FontWeight(style.Bold), style.FontSize(14), style.MaxLines(1), style.Ellipsis("…"))
			ui.Text(summaryMeta(mod)).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.MaxLines(1), style.Ellipsis("…"))
			ui.Spacer()
			ui.Row().Style(style.Width(style.Fill), style.Gap(6), style.Align(style.Center)).Children(func() {
				if mod.Likes > 0 {
					chip(fmt.Sprintf("赞 %d", mod.Likes), toneMuted, "")
				}
				if mod.Category != "" {
					category := mod.Category
					if mod.Subcategory != "" {
						category += " / " + mod.Subcategory
					}
					ui.Text(category).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.MaxLines(1), style.Ellipsis("…"))
				}
			})
		})
	})
}

// summaryMeta is the quiet line under a card's name: who made it.
func summaryMeta(mod gb.Submission) string {
	if mod.Author != "" {
		return mod.Author
	}
	return "未知作者"
}

// pager moves through the listing. The API's own count is shown rather than
// paged by: it counts what the filters matched, not what it will hand over.
func (s *store) pager(state shown) {
	ui.Row().Style(style.Width(style.Fill), style.Gap(10), style.Align(style.Center), style.Justify(style.Center), style.Padding(0, 0, 4, 0)).Children(func() {
		prev := ui.Button("").
			Label("上一页").
			Disabled(s.page <= 1 || state.loading).
			OnClick(func() { s.goTo(s.page - 1) })
		prev.Children(func() {
			ui.Icon(iconBack()).Style(style.Width(14), style.Height(14), style.TextColor(style.Palette.TextMuted))
			ui.Text("上一页").Style(style.SingleLine(true))
		})
		chip(fmt.Sprintf("第 %d 页", s.page), toneMuted, "")
		next := ui.Button("").
			Label("下一页").
			Disabled(!state.more || state.loading).
			OnClick(func() { s.goTo(s.page + 1) })
		next.Children(func() {
			ui.Text("下一页").Style(style.SingleLine(true))
		})
		if state.total > 0 {
			ui.Textf("共约 %d 个", state.total).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
		}
		if state.loading {
			ui.Spinner()
		}
	})
}

// search runs the listing again from the first page, which is what changing
// what is being looked for means.
func (s *store) search() {
	s.page = 1
	s.back()
	s.load()
}

// goTo moves to another page of the same listing.
func (s *store) goTo(page int) {
	if page < 1 {
		return
	}
	s.page = page
	s.back()
	s.load()
}

// load reads the page the controls ask for. It is a request, so it runs off the
// main thread.
func (s *store) load() {
	s.mu.Lock()
	if s.loading {
		s.mu.Unlock()
		return
	}
	s.loading = true
	s.seq++
	seq := s.seq
	s.mu.Unlock()
	s.app.invalidate()

	query := strings.TrimSpace(s.query)
	kind, order, page := kinds[s.kind], orders[s.order], s.page
	// What the page is narrowed by is settled here, on the main thread: the
	// controls can change while the request is on its way, and the reply has
	// to be filtered by what it was asked for.
	category, hero := s.category, s.hero
	filter := pageFilter{search: query != "", category: category, hero: hero}
	// The search endpoint ignores this, so only a listing is given it.
	categoryID := s.filterCategoryID(category, hero)

	go func() {
		var result gb.Page
		var err error
		if query == "" {
			result, err = s.app.catalogue.BrowseFiltered(context.Background(), kind, page, order, gb.Filter{Category: categoryID})
		} else {
			result, err = s.app.catalogue.Search(context.Background(), kind, query, page)
		}

		var message string
		if err != nil {
			message = err.Error()
		}
		s.app.publish(func() {
			s.mu.Lock()
			defer s.mu.Unlock()
			// A reply is kept only if it is the one the page is waiting for.
			// Paging quickly leaves earlier requests in flight, and an older
			// page landing last would put itself up under the newer one's
			// number.
			if seq != s.seq {
				return
			}
			s.loading = false
			s.err = message
			if err != nil {
				return
			}
			s.filter = filter
			s.raw, s.total, s.more = result.Items, result.Total, result.More
			s.filterLocked()
			s.chosen = -1
		})
	}()
}

// open shows a mod's own page: what its author wrote about it, its pictures, and
// what can be downloaded for it.
func (s *store) openMod(mod gb.Submission) {
	mods := s.shown().items
	item := -1
	for i, candidate := range mods {
		if candidate.Kind == mod.Kind && candidate.ID == mod.ID {
			item = i
			break
		}
	}
	if item < 0 {
		return
	}

	// What the mod was installed from, if it was installed from here: opening a
	// mod that is already installed shows the same files it has.
	s.app.mu.Lock()
	installed := slices.Clone(s.app.library[mod.Slug()].FileIDs)
	s.app.mu.Unlock()

	s.mu.Lock()
	s.chosen = item
	s.shared = gb.Submission{}
	s.copiedShare = ""
	// The mod that was open before is not this one: nothing of it is left to be
	// drawn while this one's page is on its way.
	s.profile, s.profileErr, s.writeUp = gb.Profile{}, "", ""
	s.picked = nil
	s.profileBusy = true
	s.mu.Unlock()
	s.app.invalidate()

	go func() {
		profile, err := s.app.catalogue.Profile(context.Background(), mod.Kind, mod.ID)
		var message string
		if err != nil {
			message = err.Error()
		}
		// The write-up is HTML, and turning it into something to read is work of
		// its own, so it is done here rather than in every frame that shows it.
		writeUp := richtext.ParseHTML(profile.Text).PlainText()
		s.app.publish(func() {
			s.mu.Lock()
			defer s.mu.Unlock()
			// The user may have gone back, or opened another mod, while this
			// was in flight.
			if s.chosen < 0 || s.chosen >= len(s.items) || s.items[s.chosen].ID != mod.ID {
				return
			}
			s.profileBusy = false
			s.profile, s.profileErr = profile, message
			s.writeUp = writeUp
			s.picked = defaultPicked(profile.Files, installed)
		})
	}()
}

// defaultPicked is what a mod's page starts with selected: the files it was
// installed from, so a second install keeps the variants the user chose, or the
// newest current one when there is no such record. Variants of one mod replace
// each other, so every one of them being selected would be a mod that fights
// itself; the user picks any others they want by hand.
func defaultPicked(files []gb.File, installed []int) map[int]bool {
	picked := make(map[int]bool, len(installed))
	for _, file := range files {
		if !file.Archived && slices.Contains(installed, file.ID) {
			picked[file.ID] = true
		}
	}
	if len(picked) > 0 {
		return picked
	}
	if file, ok := newestOffered(files); ok {
		picked[file.ID] = true
	}
	return picked
}

// back returns to the catalogue.
func (s *store) back() {
	s.mu.Lock()
	s.chosen = -1
	s.shared = gb.Submission{}
	s.copiedShare = ""
	s.profile, s.profileErr, s.writeUp = gb.Profile{}, "", ""
	s.picked = nil
	s.mu.Unlock()
	// A picture of the mod that was open is not a picture of anything once the
	// mod is not.
	s.closePicture()
	s.app.invalidate()
}

// shown reads what the last requests brought back, in one lock.
func (s *store) shown() shown {
	// Read before this store's lock, because the app's is never taken while
	// that one is held.
	s.app.mu.Lock()
	running := s.app.gameRunning
	s.app.mu.Unlock()

	s.mu.Lock()
	defer s.mu.Unlock()
	var mod gb.Submission
	switch {
	case s.shared.ID != 0:
		mod = s.shared
	case s.chosen >= 0 && s.chosen < len(s.items):
		mod = s.items[s.chosen]
	}
	opened := mod.ID != 0
	slug := ""
	if opened {
		slug = mod.Slug()
	}
	return shown{
		loading:     s.loading,
		err:         s.err,
		items:       s.items,
		total:       s.total,
		more:        s.more,
		chosen:      s.chosen,
		mod:         mod,
		opened:      opened,
		profile:     s.profile,
		profileBusy: s.profileBusy,
		profileErr:  s.profileErr,
		writeUp:     s.writeUp,
		picked:      maps.Clone(s.picked),
		installErr:  s.installErr[slug],
		installed:   s.installed[slug],
		gameRunning: running,

		category:          s.category,
		hero:              s.hero,
		hideNSFW:          s.hideNSFW,
		hiddenNSFW:        s.hiddenNSFW,
		categories:        s.categories,
		categoriesBusy:    s.categoriesBusy,
		categoriesErr:     s.categoriesErr,
		subcategories:     s.subcategories,
		subcategoriesBusy: s.subcategoriesBusy,
		subcategoriesErr:  s.subcategoriesErr,
	}
}
