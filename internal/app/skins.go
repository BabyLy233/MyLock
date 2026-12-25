package app

import (
	"context"
	"fmt"
	"log"
	"maps"
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/BabyLy233/mylock/internal/addons"
	"github.com/BabyLy233/mylock/internal/config"
	"github.com/BabyLy233/mylock/internal/game"
	"github.com/BabyLy233/mylock/internal/gb"
	"github.com/BabyLy233/mylock/internal/heroes"
)

const (
	// genericHeroLabel is how the window names a mod that no hero owns. The
	// page keeps it as a row of its own, which is where a skin the catalogue
	// filed under a kind rather than a hero ends up.
	genericHeroLabel = "通用/其他"
	// heroAutoLabel is the assignment dialog's way back to letting the app
	// decide, which is not a hero of its own.
	heroAutoLabel = "自动"
)

// skinsPage is the 角色皮肤 page: a hero list on the left, and the skins that
// hero owns on the right. Only the main thread touches it.
type skinsPage struct {
	app *app
	// query narrows the hero list, selected is the hero whose skins are shown.
	query    string
	selected string
	// deleteAsk is the mod whose deletion is being confirmed, empty when the
	// dialog is closed.
	deleteAsk string
}

func newSkinsPage(a *app) *skinsPage {
	return &skinsPage{app: a}
}

// skinEntry is one installed mod of a hero.
type skinEntry struct {
	mod  addons.Mod
	info config.ModInfo
	// hero is what the mod belongs to, empty for 「通用/其他」.
	hero string
	// name is what the card calls it: the library's name, or its id.
	name string
}

// heroRow is one line of the hero list.
type heroRow struct {
	// hero is the hero's name, empty for 「通用/其他」.
	hero string
	// label is what the row shows.
	label string
	// skins are the hero's installed skins, enabled ones first.
	skins []skinEntry
	// active are the enabled skins, and conflict reports that there is more
	// than one while several at once are not allowed.
	active   []skinEntry
	conflict bool
}

// view draws the page.
func (s *skinsPage) view() {
	c := ui.Current()
	a := s.app
	t := ui.Untrack(c.Theme)
	// Read as soon as the page opens, so that the hero list is the catalogue's
	// rather than the built-in roster by the time it is looked at. The portraits
	// come from the game's asset API, and a read that fails leaves the initials
	// the avatars already show.
	a.loadHeroNames(false)
	a.loadHeroArts(false)

	s.deleteDialog()

	mods := a.installed()
	infos := a.modInfos()
	catalog := a.heroNamesState()
	arts := a.heroArtsState()
	rows := heroRowsFor(catalog.names, s.skinEntries(mods.list, infos), a.allowMultipleSkinsNow())
	rows = filterHeroRows(rows, s.query)

	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(24, 24, 18, 24), style.Gap(14)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Gap(12), style.Align(style.Center)).Children(func() {
			ui.Column().Style(style.Gap(2)).Children(func() {
				ui.Text("角色皮肤").Style(style.FontSize(24), style.FontWeight(style.Bold))
				ui.Text("按角色查看已安装的皮肤，一键穿上或脱下。").
					Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
			})
			ui.Spacer()
			ui.TextInput(bindValue(a, &s.query, true)).
				Placeholder("搜索角色…").Style(style.Width(260))

		})
		if catalog.err != "" {
			ui.Row().Style(style.Width(style.Fill), style.Padding(8, 10), style.Gap(8), style.Align(style.Center), style.Background(t.Danger.Mix(t.Surface, 0.9)), style.Radius(10)).Children(func() {
				ui.Icon(iconAlert()).Style(style.Width(14), style.Height(14), style.TextColor(style.Palette.Danger))
				ui.Text("读不到角色列表，用的是内置名单："+catalog.err).
					Style(style.FontSize(12), style.TextColor(style.Palette.Danger), style.Grow(1))
				ui.Button("重试").OnClick(func() {
					a.loadHeroNames(true)
					a.loadHeroArts(true)
				})
			})
		}
		switch {
		case a.state().install == nil:
			emptyState(iconSettings, "还没有找到游戏目录",
				"先到设置里指定包含 game/citadel 的目录，再回来管理角色皮肤。", func() {
					ui.PrimaryButton("前往设置").OnClick(func() {
						a.router.Push("/settings")
						a.invalidate()
					})
				})
			return
		case mods.reading && len(mods.list) == 0:
			ui.Row().Style(style.Grow(1), style.Align(style.Center), style.Justify(style.Center), style.Gap(8)).Children(func() {
				ui.Spinner()
				ui.Text("正在读取模组…").Style(style.TextColor(style.Palette.TextMuted))
			})
			return
		case mods.err != "":
			compactEmpty(iconAlert, "读不到这个配置档的模组清单。", mods.err)
			return
		}
		if len(rows) == 0 {
			emptyState(iconSearch, "没有匹配的角色。",
				"换个关键词，或者清空搜索框看看全部角色。", nil)
			return
		}
		// The selection is kept by name, so a hero whose row moves stays
		// chosen. A selection the search hid falls back to the first row.
		if !slices.ContainsFunc(rows, func(row heroRow) bool { return row.hero == s.selected }) {
			s.selected = rows[0].hero
		}

		ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.Grow(1), style.Gap(18), style.Align(style.Stretch)).Children(func() {
			s.heroList(rows, arts)
			s.heroSkins(rows, mods.reading)
		})
	})
}

// heroList is the left column: every hero the catalogue lists, the ones with
// skins first, and a search box over them. Each row shows the hero's portrait
// when the assets have one, and its initials when they do not.
func (s *skinsPage) heroList(rows []heroRow, arts map[string]string) {
	c := ui.Current()
	t := ui.Untrack(c.Theme)
	panel(t).Style(style.Width(268), style.NoShrink(true), style.Padding(8)).Children(func() {
		ui.ScrollView().Style(style.Width(style.Fill), style.Grow(1), style.Gap(2)).Children(func() {
			for _, row := range rows {
				row := row
				selected := row.hero == s.selected
				itemStyle := []style.Attr{
					style.Width(style.Fill), style.Padding(8, 10), style.Gap(10),
					style.Align(style.Center), style.Radius(10),
					style.Background(style.Transparent),
					style.Hover(style.Background(style.Palette.SurfaceHover)),
					quickTransition,
				}
				if selected {
					itemStyle = append(itemStyle, style.Background(accentSoft(t)))
				}
				ui.Row().Style(itemStyle...).OnClick(func() {
					s.selected = row.hero
					s.app.invalidate()
				}).Children(func() {
					portrait := s.app.thumbnails.get(
						heroPortrait(arts, row.hero), heroPicture, s.app.invalidate)
					avatar := ui.Avatar(row.label, portrait).Style(style.NoShrink(true))
					if len(row.skins) == 0 {
						// The same cue the Tauri app gives: a hero with no
						// skins is dimmed, so the ones with skins stand out.
						avatar.Style(style.Opacity(0.5))
					}
					ui.Column().Style(style.Grow(1), style.Gap(1)).Children(func() {
						color := style.Palette.Text
						if selected {
							color = style.Palette.Accent
						}
						ui.Text(row.label).Style(style.FontWeight(style.Bold), style.FontSize(13), style.TextColor(color), style.MaxLines(1), style.Ellipsis("…"))
						ui.Text(rowStatus(row)).Style(style.FontSize(11), style.TextColor(rowTextColor(t, row)), style.MaxLines(2), style.Ellipsis("…"))
					})
					if len(row.skins) > 0 {
						chip(fmt.Sprintf("%d", len(row.skins)), toneMuted,
							fmt.Sprintf("已安装 %d 套皮肤", len(row.skins)))
					}
				})
			}
		})
	})
}

// rowStatus is the line under a hero's name: what it is wearing, or why it is
// marked.
func rowStatus(row heroRow) string {
	switch {
	case len(row.skins) == 0:
		return "没有皮肤"
	case row.conflict:
		return "冲突：多套皮肤同时启用"
	case len(row.active) == 0:
		return "默认"
	default:
		names := make([]string, len(row.active))
		for i, entry := range row.active {
			names[i] = entry.name
		}
		return strings.Join(names, "、")
	}
}

// rowTextColor is the color the status line is drawn in: a conflict is the one
// thing a user has to act on.
func rowTextColor(t *ui.Theme, row heroRow) style.Color {
	if row.conflict {
		return t.Danger
	}
	return t.TextMuted
}

// heroSkins is the right side: what the chosen hero owns, and the way to the
// store for more.
func (s *skinsPage) heroSkins(rows []heroRow, reading bool) {
	c := ui.Current()
	t := ui.Untrack(c.Theme)
	var chosen heroRow
	for _, candidate := range rows {
		if candidate.hero == s.selected {
			chosen = candidate
			break
		}
	}

	ui.Column().Style(style.Grow(1), style.Gap(12)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Gap(10), style.Align(style.Center)).Children(func() {
			ui.Text(chosen.label).Style(style.FontSize(20), style.FontWeight(style.Bold))
			chip(fmt.Sprintf("%d 个皮肤", len(chosen.skins)), toneMuted, "")
			ui.Spacer()
			if chosen.hero != "" {
				browse := ui.Button("").Label("浏览更多皮肤").
					OnClick(func() { s.browse(chosen.hero) })
				browse.Children(func() { actionIcon(iconStore, "浏览更多皮肤") })
			}
		})
		if chosen.conflict {
			ui.Row().Style(style.Width(style.Fill), style.Padding(8, 10), style.Gap(8), style.Align(style.Center), style.Background(t.Danger.Mix(t.Surface, 0.9)), style.Radius(10)).Children(func() {
				ui.Icon(iconAlert()).Style(style.Width(14), style.Height(14), style.TextColor(style.Palette.Danger))
				ui.Text("这个角色同时启用了多套皮肤。关掉它们，或者到设置里允许同穿多套。").
					Style(style.FontSize(12), style.TextColor(style.Palette.Danger))
			})
		}
		if s.app.state().gameRunning {
			ui.Row().Style(style.Width(style.Fill), style.Padding(8, 10), style.Gap(8), style.Align(style.Center), style.Background(t.Warning.Mix(t.Surface, 0.9)), style.Radius(10)).Children(func() {
				ui.Icon(iconAlert()).Style(style.Width(14), style.Height(14), style.TextColor(style.Palette.Warning))
				ui.Text("游戏正在运行，先退出游戏再换皮肤。").
					Style(style.FontSize(12), style.TextColor(style.Palette.Warning))
			})
		}
		if len(chosen.skins) == 0 {
			compactEmpty(iconSkins, "这个角色还没有安装皮肤。", "在商店里搜索这个角色的皮肤，安装后会出现在这里。")
			return
		}
		ui.GridView(chosen.skins, func(entry skinEntry) string { return entry.mod.ID },
			func(entry skinEntry, _ ui.ListRow) {
				s.skinCard(chosen, entry, reading)
			}).CellSize(skinCellWidth, skinCellHeight).Style(style.Grow(1))
	})
}

// skinPicture is the room a skin card's picture is shown in, which is also what
// it is fetched for. It is 3:2, the shape the site's 5:4 screenshots crop to
// least, and like a card it draws them from the top.
var skinPicture = box{W: 200, H: 133}

// The skins grid's cells: as wide as a picture, and tall enough for it, the
// name, the state and the row of buttons under them.
const (
	skinCellWidth  = 200
	skinCellHeight = 254
)

// heroPicture is the room a hero's portrait is fetched for: the circle an
// avatar draws it in, a little wider than the avatar itself so that the edges
// stay sharp.
var heroPicture = box{W: 36, H: 36}

// skinCard is one skin: its picture, its state, and what can be done to it.
func (s *skinsPage) skinCard(row heroRow, entry skinEntry, reading bool) {
	c := ui.Current()
	t := ui.Untrack(c.Theme)
	disabled := reading || s.app.state().gameRunning
	cardStyle := []style.Attr{
		style.Width(style.Fill), style.Height(style.Fill), style.Overflow(style.Clip),
		style.Background(style.Palette.Surface), style.BorderWidth(1),
		style.BorderColor(style.Palette.Border), style.Radius(14),
		style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 2, Spread: 0, Color: shadowColor(t)}),
		style.Hover(
			style.BorderColor(t.Accent.Mix(t.Surface, 0.55)),
			style.Shadow(style.BoxShadow{X: 0, Y: 8, Blur: 20, Spread: 0, Color: shadowColor(t)}),
			style.Y(-2),
		),
		cardTransition,
	}
	ui.Column().Style(cardStyle...).Children(func() {
		ui.Row().Style(style.Width(style.Percent(100)), style.Height(float32(skinPicture.H)), style.Background(style.Palette.
			Background), style.Overflow(style.Clip), style.Justify(style.Center), style.Align(style.Center)).
			Children(func() {
				if bitmap := s.app.thumbnails.get(s.app.cardPicture(entry.info.ThumbLarge, entry.info.Thumb, skinPicture), skinPicture, s.app.invalidate); bitmap != nil {
					ui.Image(bitmap).Fit(ui.Cover).
						ObjectPosition(cardObjectPosition.X, cardObjectPosition.Y).Style(style.Width(style.Fill), style.Height(style.Fill))

				} else if entry.info.Thumb == "" {
					ui.Icon(iconSkins()).Style(style.Width(24), style.Height(24), style.TextColor(style.Palette.Border))
				}
				if entry.mod.Enabled {
					ui.Box().Style(style.Position(style.Absolute), style.Top(8), style.Left(8)).Children(func() {
						chip("穿着中", toneSuccess, "这个角色正在使用这套皮肤。")
					})
				}
				ui.Box().Style(style.Position(style.Absolute), style.Top(6), style.Right(6)).Children(func() {
					del := ui.ButtonBase().Style(
						style.Width(28), style.Height(28), style.Radius(8),
						style.Align(style.Center), style.Justify(style.Center),
						style.Background(style.Palette.Surface),
						style.Hover(style.Background(t.Danger.Mix(t.Surface, 0.9))),
						quickTransition,
					).
						Label("删除 " + entry.mod.ID).
						Tooltip("删除").
						Disabled(disabled).
						OnClick(func() {
							s.deleteAsk = entry.mod.ID
							s.app.invalidate()
						})
					del.Children(func() {
						ui.Icon(iconTrash()).Style(
							style.Width(14), style.Height(14),
							style.TextColor(style.Palette.TextMuted),
							style.GroupHover(style.TextColor(style.Palette.Danger)),
						)
					})
				})
			})
		ui.Column().Style(style.Width(style.Fill), style.Grow(1), style.Padding(10), style.Gap(4)).Children(func() {
			ui.Text(entry.name).Style(style.FontSize(14), style.FontWeight(style.Bold), style.MaxLines(1), style.Ellipsis("…"))
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
				state, tone := "未启用", toneMuted
				if entry.mod.Enabled {
					state, tone = "已启用", toneSuccess
				}
				chip(state, tone, "")
				ui.Spacer()
			})
			ui.Spacer()
			ui.Row().Style(style.Width(style.Fill), style.Gap(4), style.Align(style.Center)).Children(func() {
				action := "穿上"
				if entry.mod.Enabled {
					action = "脱下"
				}
				wear := ui.Button("").
					Label(action + " " + entry.name).
					Disabled(disabled).
					OnClick(func() { s.app.wearSkin(row.hero, entry.mod.ID, !entry.mod.Enabled) })
				wear.Children(func() { actionIcon(iconCheck, action) })
				if kind, id, ok := submissionOf(entry.mod, entry.info); ok {
					original := ui.Button("").
						Label("在商店中打开 " + entry.name + " 的原帖").
						Disabled(disabled).
						OnClick(func() { s.app.openInStore(kind, id) })
					original.Children(func() { actionIcon(iconStore, "原帖") })
				}
			})
		})
	})
}

// deleteDialog asks before a skin's files go.
func (s *skinsPage) deleteDialog() {
	if s.deleteAsk == "" {
		return
	}
	id := s.deleteAsk
	info := s.app.modInfo(id)
	name := info.Name
	if name == "" {
		name = id
	}
	open := ui.NewSignal(true)
	ui.Watch(open.Get, func(v, _ bool) {
		if !v && s.deleteAsk != "" {
			s.deleteAsk = ""
			s.app.invalidate()
		}
	})
	ui.AlertDialog(open, "删除“"+name+"”？",
		"这个模组的文件会从模组目录里删掉，不能撤销。",
		ui.AlertButton{Label: "取消"},
		ui.AlertButton{Label: "确认删除", Destructive: true, OnClick: func() {
			s.deleteAsk = ""
			s.app.removeMod(id)
		}},
	)
}

// browse opens the store narrowed to this hero's skins. The category tree and
// its sections are read there, so the filter is applied once they arrive.
func (s *skinsPage) browse(hero string) {
	s.app.store.openHero(hero)
	s.app.router.Push("/store")
	s.app.invalidate()
}

// skinEntries turns the profile's mods into the skins the page groups. A mod
// the library says is not a skin stays on the mods page: the skins page is for
// skins, and an extra (a voice pack, a HUD part) is not one.
func (s *skinsPage) skinEntries(mods []addons.Mod, infos map[string]config.ModInfo) []skinEntry {
	entries := make([]skinEntry, 0, len(mods))
	for _, mod := range mods {
		info := infos[mod.ID]
		if !isSkinMod(mod.ID, info) {
			continue
		}
		name := info.Name
		if name == "" {
			name = mod.ID
		}
		entries = append(entries, skinEntry{
			mod:  mod,
			info: info,
			hero: s.app.heroFor(mod.ID, info),
			name: name,
		})
	}
	return entries
}

// isSkinMod reports whether a mod belongs on the skins page. A mod with no
// metadata could be anything; the ids the catalogue prefixes are the one thing
// that says it is not a skin.
func isSkinMod(id string, info config.ModInfo) bool {
	switch {
	case info.HeroOverride != "":
		return true
	case heroes.IsSkinCategory(info.Category):
		return true
	case info.Category != "":
		return false
	}
	kind, _, ok := submissionRef(id)
	return !ok || kind != gb.Sound
}

// heroFor is the hero a mod belongs to, from what the library knows and what
// the user decided.
func (a *app) heroFor(id string, info config.ModInfo) string {
	title := info.Name
	if title == "" {
		title = id
	}
	return heroes.Resolve(info.HeroOverride, info.Category, info.Subcategory, title, a.listedHero)
}

// listedHero reports whether name is one of the heroes the catalogue lists. The
// built-in roster stands in until the Skins tree has been read, so a hero that
// is newer than this build is recognized once the listing lands.
func (a *app) listedHero(name string) bool {
	if heroes.IsHero(name) {
		return true
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return slices.Contains(a.heroNames, name)
}

// heroRowsFor groups the skins by hero. The catalogue's order is kept, heroes
// with skins come first, and a hero the catalogue does not list but a mod was
// assigned to still gets a row. 「通用/其他」 is last, and only there when
// something is in it.
func heroRowsFor(catalog []string, entries []skinEntry, allowMultiple bool) []heroRow {
	known := make(map[string]bool, len(catalog))
	byHero := make(map[string][]skinEntry)
	var extra []string
	for _, name := range catalog {
		known[name] = true
	}
	for _, entry := range entries {
		byHero[entry.hero] = append(byHero[entry.hero], entry)
		if entry.hero != "" && !known[entry.hero] && !slices.Contains(extra, entry.hero) {
			extra = append(extra, entry.hero)
		}
	}

	rows := make([]heroRow, 0, len(catalog)+len(extra)+1)
	add := func(hero, label string) {
		skins := byHero[hero]
		row := heroRow{hero: hero, label: label, skins: skins}
		for _, entry := range skins {
			if entry.mod.Enabled {
				row.active = append(row.active, entry)
			}
		}
		row.conflict = len(row.active) > 1 && !allowMultiple
		rows = append(rows, row)
	}
	for _, name := range catalog {
		add(name, name)
	}
	slices.Sort(extra)
	for _, name := range extra {
		add(name, name)
	}
	if len(byHero[""]) > 0 {
		add("", genericHeroLabel)
	}

	// Heroes with skins first, everything else in the order above. The sort is
	// stable, so the catalogue's order survives inside each group.
	slices.SortStableFunc(rows, func(a, b heroRow) int {
		switch {
		case len(a.skins) > 0 && len(b.skins) == 0:
			return -1
		case len(a.skins) == 0 && len(b.skins) > 0:
			return 1
		default:
			return 0
		}
	})
	return rows
}

// filterHeroRows narrows the list to what the search matches.
func filterHeroRows(rows []heroRow, query string) []heroRow {
	query = strings.TrimSpace(strings.ToLower(query))
	if query == "" {
		return rows
	}
	visible := make([]heroRow, 0, len(rows))
	for _, row := range rows {
		if strings.Contains(strings.ToLower(row.label), query) {
			visible = append(visible, row)
		}
	}
	return visible
}

// heroNamesState is what the window reads about the catalogue's hero list.
type heroNamesState struct {
	names []string
	busy  bool
	err   string
}

// heroNamesState takes the list in one lock.
func (a *app) heroNamesState() heroNamesState {
	a.mu.Lock()
	defer a.mu.Unlock()
	names := a.heroNames
	if names == nil {
		// The roster is what there is before the catalogue answers, so the
		// page and the assignment dialog are usable offline.
		names = heroes.Names
	}
	return heroNamesState{names: names, busy: a.heroNamesBusy, err: a.heroNamesErr}
}

// loadHeroNames reads the Skins tree's sections, which are the heroes the
// catalogue lists. force asks again after a failed read. The request runs off
// the main thread; until it lands, the built-in roster is shown.
func (a *app) loadHeroNames(force bool) {
	a.mu.Lock()
	if a.heroNamesBusy || (a.heroNamesTried && !force) {
		a.mu.Unlock()
		return
	}
	a.heroNamesBusy, a.heroNamesTried = true, true
	a.mu.Unlock()
	a.invalidate()

	go func() {
		names, err := a.fetchHeroNames()
		var message string
		if err != nil {
			message = err.Error()
		}
		a.publish(func() {
			a.mu.Lock()
			a.heroNamesBusy = false
			a.heroNamesErr = message
			// A failed read leaves the roster in place, so the page still
			// works; the next ask is the retry button's.
			if err == nil {
				a.heroNames = names
			}
			a.mu.Unlock()
			a.invalidate()
		})
	}()
}

// fetchHeroNames reads the sections under Skins, in the API's order.
func (a *app) fetchHeroNames() ([]string, error) {
	ctx := context.Background()
	roots, err := a.catalogue.Categories(ctx, gb.Mod, 0)
	if err != nil {
		return nil, err
	}
	id := 0
	for _, root := range roots {
		if root.Name == heroes.SkinsCategory {
			id = root.ID
			break
		}
	}
	if id == 0 {
		return nil, fmt.Errorf("商店分类里没有 %s", heroes.SkinsCategory)
	}
	sections, err := a.catalogue.Categories(ctx, gb.Mod, id)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(sections))
	for _, section := range sections {
		if section.Name != "" {
			names = append(names, section.Name)
		}
	}
	if len(names) == 0 {
		return nil, fmt.Errorf("%s 下没有角色", heroes.SkinsCategory)
	}
	return names, nil
}

// heroArtsState returns the portraits the asset API was read for, in one lock.
// It is nil until the read lands.
func (a *app) heroArtsState() map[string]string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return maps.Clone(a.heroArts)
}

// loadHeroArts reads the portraits of the heroes from the game's asset API.
// force asks again after a failed read. The request runs off the main thread,
// and nothing is shown while it is on its way or if it fails: a portrait is
// decoration, and the avatar's initials stand in for it.
func (a *app) loadHeroArts(force bool) {
	a.mu.Lock()
	if a.heroArtsBusy || (a.heroArtsTried && !force) {
		a.mu.Unlock()
		return
	}
	a.heroArtsBusy, a.heroArtsTried = true, true
	a.mu.Unlock()
	a.invalidate()

	go func() {
		found, err := a.heroArt.Heroes(context.Background())
		var arts map[string]string
		if err == nil {
			// Keyed by the roster's spelling, because that is what a row's hero
			// is, whatever the asset API calls it.
			arts = make(map[string]string, len(found))
			for _, art := range found {
				if art.Icon == "" {
					continue
				}
				name := art.Name
				if canonical, ok := heroes.Normalize(name); ok {
					name = canonical
				}
				arts[name] = art.Icon
			}
		}
		a.publish(func() {
			a.mu.Lock()
			a.heroArtsBusy = false
			// A failed read leaves the portraits the page already has; the
			// next ask is the retry button's.
			if err == nil {
				a.heroArts = arts
			}
			a.mu.Unlock()
			a.invalidate()
		})
	}()
}

// heroPortrait is the address of a hero's portrait in arts, empty when the
// assets do not have one. A row's name may be a catalogue spelling of a hero
// the roster knows by another, so the canonical name is tried first.
func heroPortrait(arts map[string]string, hero string) string {
	if hero == "" {
		return ""
	}
	if canonical, ok := heroes.Normalize(hero); ok {
		if address := arts[canonical]; address != "" {
			return address
		}
	}
	return arts[hero]
}

// heroLabel is how the window names a hero, including the one row that is not
// a hero.
func heroLabel(hero string) string {
	if hero == "" {
		return genericHeroLabel
	}
	return hero
}

// openHeroDialog opens the assignment dialog for a mod, with the choice it has
// now, and asks the catalogue for the roster the dialog offers.
func (a *app) openHeroDialog(id string) {
	a.heroAsk = id
	a.heroOpen = true
	a.heroChoice = heroAutoLabel
	if override := a.modInfo(id).HeroOverride; override != "" {
		a.heroChoice = override
		if hero, ok := heroes.Normalize(override); ok {
			a.heroChoice = hero
		} else if override == heroes.Generic {
			a.heroChoice = genericHeroLabel
		}
	}
	a.loadHeroNames(false)
	a.invalidate()
}

// heroDialog assigns a mod to a hero by hand, which is the way a mod the
// catalogue filed nowhere gets a row on the skins page.
func (a *app) heroDialog() {
	if !a.heroOpen || a.heroAsk == "" {
		return
	}

	names := a.heroNamesState()
	id := a.heroAsk
	info := a.modInfo(id)
	name := info.Name
	if name == "" {
		name = id
	}

	options := make([]string, 0, len(names.names)+2)
	options = append(options, heroAutoLabel)
	options = append(options, names.names...)
	options = append(options, genericHeroLabel)
	// An override the roster does not know -- one written by hand, or by a
	// catalogue this version has not read -- stays selectable rather than
	// silently turning into 自动.
	if !slices.Contains(options, a.heroChoice) {
		options = append(options, a.heroChoice)
	}

	open := ui.NewSignal(true)
	ui.Watch(open.Get, func(v, _ bool) {
		if !v {
			a.heroOpen = false
			a.heroAsk = ""
			a.invalidate()
		}
	})
	ui.Dialog(open, func(panel ui.Element) {
		panel.Style(style.Width(440), style.Padding(20), style.Gap(12), style.Radius(16))
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			ui.Icon(iconUser()).Style(style.Width(17), style.Height(17), style.TextColor(style.Palette.Accent))
			ui.Text("指定角色").Style(style.FontSize(18), style.FontWeight(style.Bold))
		})
		ui.Text(name+"（#"+id+"）").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
		switch {
		case names.busy:
			ui.Text("正在读取角色列表…").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
		case names.err != "":
			ui.Text("读不到角色列表，用的是内置名单："+names.err).
				Style(style.FontSize(12), style.TextColor(style.Palette.Danger))
		}
		chosen := ui.NewSignal(a.heroChoice)
		ui.Select(chosen, options).Label("角色").OnChange(func() {
			a.heroChoice = chosen.Peek()
		})
		ui.Text("「自动」按分类和名字判断；「通用/其他」表示它不属于任何角色。").
			Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
		ui.Row().Style(style.Gap(8), style.Justify(style.End)).Children(func() {
			ui.Button("取消").OnClick(func() {
				a.heroOpen = false
				a.heroAsk = ""
				a.invalidate()
			})
			ui.PrimaryButton("保存").OnClick(func() {
				value := a.heroChoice
				switch value {
				case heroAutoLabel:
					value = ""
				case genericHeroLabel:
					value = heroes.Generic
				default:
					if hero, ok := heroes.Normalize(value); ok {
						value = hero
					}
				}
				a.heroOpen = false
				a.heroAsk = ""
				a.setHeroOverride(id, value)
			})
		})
	})
}

// skinsSection holds what the app does about a hero and its skins. Both are
// the user's calls: the exclusive behavior is the default, but an old
// installation that already has several skins enabled keeps them either way.
func (a *app) skinsSection(s state) {
	c := ui.Current()
	t := ui.Untrack(c.Theme)
	panel(t).Style(style.Width(style.Fill), style.Padding(16), style.Gap(10)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Align(style.Center)).Children(func() {
			ui.Icon(iconSkins()).Style(style.Width(15), style.Height(15), style.TextColor(style.Palette.TextMuted))
			ui.Text("角色皮肤").Style(style.FontSize(15), style.FontWeight(style.Bold))
		})
		allow := ui.NewSignal(s.allowMultipleSkins)
		ui.Checkbox(allow, "允许同一角色同时启用多套皮肤").OnChange(func() {
			a.setAllowMultipleSkins(allow.Peek())
		})
		warn := ui.NewSignal(!s.skipSkinConflictWarning)
		ui.Checkbox(warn, "安装时提醒角色冲突").OnChange(func() {
			a.setSkipSkinConflictWarning(!warn.Peek())
		})
		ui.Text("关掉「允许多套」时，一个角色穿上一套皮肤会先脱下其它的；"+
			"已经同时启用的多套只在角色页标出来，不会自动改动。").
			Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
	})
}

// setAllowMultipleSkins records whether one hero may wear several skins. The
// page's behavior follows on the next frame; what is already enabled is left
// as it is.
func (a *app) setAllowMultipleSkins(allow bool) {
	a.mu.Lock()
	a.allowMultipleSkins = allow
	pinned := a.pinned
	a.mu.Unlock()
	if err := a.saveSettings(pinned); err != nil {
		a.fail(err.Error())
	}
	a.invalidate()
}

// setSkipSkinConflictWarning records whether an install asks before replacing
// a hero's skin.
func (a *app) setSkipSkinConflictWarning(skip bool) {
	a.mu.Lock()
	a.skipSkinConflictWarning = skip
	pinned := a.pinned
	a.mu.Unlock()
	if err := a.saveSettings(pinned); err != nil {
		a.fail(err.Error())
	}
	a.invalidate()
}

// allowMultipleSkinsNow reads whether one hero may wear several skins.
func (a *app) allowMultipleSkinsNow() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.allowMultipleSkins
}

// setHeroOverride records the hero the user assigned to a mod, and writes the
// library so it survives a restart. An empty value returns it to automatic.
func (a *app) setHeroOverride(id, value string) {
	a.mu.Lock()
	info, known := a.library[id]
	if value == "" && !known {
		a.mu.Unlock()
		return
	}
	info.HeroOverride = value
	if a.library == nil {
		a.library = make(map[string]config.ModInfo)
	}
	a.library[id] = info
	mods := maps.Clone(a.library)
	a.mu.Unlock()

	if err := a.saveLibrary(mods); err != nil {
		log.Printf("remembering how %s was assigned: %v", id, err)
	}
	a.invalidate()
}

// wearSkin puts a hero's skin on or off. Turning one on while several at once
// are not allowed takes the hero's other skins off first, one file move at a
// time; turning the skin that is on off returns the hero to its default look.
// The files move, so it runs off the main thread, and the page shows the disk
// after it rather than what was asked for.
func (a *app) wearSkin(hero, id string, on bool) {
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
		// Checked here rather than trusting the last look at the process list:
		// the game can start in the interval, and it holds the files.
		if a.isGameRunning() {
			a.publish(func() {
				a.mu.Lock()
				a.reading = false
				a.blocked = "游戏正在运行，先退出游戏再换皮肤。"
				a.mu.Unlock()
			})
			return
		}

		profile := profileFor(install, folder)
		var errs []error
		mods, readErr := profile.Read()
		if readErr != nil {
			errs = append(errs, readErr)
		}

		// Taking the others off first is what makes a hero wear one skin: a
		// swap that fails stops rather than leaving two on.
		stopped := readErr != nil
		if on && !allowMultiple && !stopped {
			for _, mod := range mods {
				if !mod.Enabled || mod.ID == id {
					continue
				}
				if a.heroFor(mod.ID, infos[mod.ID]) != hero {
					continue
				}
				if err := profile.SetEnabled(mod.ID, false); err != nil {
					errs = append(errs, err)
					stopped = true
					break
				}
			}
		}
		if !stopped {
			if err := profile.SetEnabled(id, on); err != nil {
				errs = append(errs, err)
			}
		}

		after, afterErr := profile.Read()
		if afterErr != nil {
			errs = append(errs, afterErr)
		}
		// The game's configuration follows every change, as it does for a
		// switch on the mods page, but only when nothing failed.
		info, infoErr := game.GameInfo{}, error(nil)
		if len(errs) == 0 {
			a.profileWriteMu.Lock()
			a.refreshOverlay(install, profile)
			info, infoErr = a.patchGameInfo(install, profile)
			a.profileWriteMu.Unlock()
		}

		var message string
		if len(errs) > 0 {
			message = errs[0].Error()
			for _, err := range errs[1:] {
				message += "；" + err.Error()
			}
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
			a.mods, a.modsErr = after, message
			if len(errs) == 0 {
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
