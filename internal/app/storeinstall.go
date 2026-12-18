package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/BabyLy233/mylock/internal/addons"
	"github.com/BabyLy233/mylock/internal/archive"
	"github.com/BabyLy233/mylock/internal/download"
	"github.com/BabyLy233/mylock/internal/game"
	"github.com/BabyLy233/mylock/internal/gb"
	"github.com/BabyLy233/mylock/internal/heroes"
)

// detail is one mod's own page: what it is, what its author wrote about it, and
// what can be installed from it.
func (s *store) detail(c *ui.Context, state shown) {
	t := c.Theme()
	mod := state.mod
	// A page opened from a share link is named by the link's number until its
	// own reply brings the name, and stays named that way if the reply fails.
	name := mod.Name
	if name == "" {
		name = fmt.Sprintf("GameBanana #%d", mod.ID)
	}

	// The page scrolls. What an author wrote runs to whatever length they
	// wrote, and the files below it are as many as they published, so the whole
	// of it does not fit a window and is not meant to.
	ui.Scroll(c).FillWidth().Grow(1).Children(func() {
		ui.Column(c).FillWidth().Gap(14).Children(func() {
			ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
				back := ui.Button(c, "").Label("返回").OnClick(s.back)
				back.Children(func() { actionIcon(c, iconBack, "返回") })
				ui.Column(c).Grow(1).Gap(2).Children(func() {
					ui.Text(c, name).FontSize(22).Bold().MaxLines(1).Ellipsis("…")
					ui.Text(c, describe(mod, state.profile)).FontSize(12).TextColor(t.TextMuted)
				})
			})

			s.gallery(c, state.profile.Images)
			s.writeUpSection(c, state)

			// The page on the site is where the changelog, the comments and the
			// rest of what a mod has are read. The address the API gave with
			// the page is the one to use; the one built from the number is what
			// there is before it arrives.
			//
			// The share link is that same address, copied where another user of
			// the app can paste it into the search box and be brought here.
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
				external := ui.Button(c, "").OnClick(func() {
					c.OpenURL(cmp.Or(state.profile.URL, mod.Page()))
				})
				external.Children(func() { actionIcon(c, iconExternal, "在浏览器打开原帖") })
				copyLink := ui.Button(c, "").
					Label("复制 " + name + " 的分享链接").
					OnClick(func() {
						c.WriteClipboard(mod.Page())
						s.copiedShare = mod.Slug()
						s.app.invalidate()
					})
				copyLink.Children(func() { actionIcon(c, iconCopy, "复制分享链接") })
				if s.copiedShare == mod.Slug() {
					ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
						ui.Icon(c, iconCheck()).Size(13, 13).TextColor(t.Success)
						ui.Text(c, "已复制，粘贴到搜索框即可打开").
							FontSize(12).TextColor(t.Success)
					})
				}
			})

			task, hasTask := s.app.transfers.latestFor(mod.Slug())
			switch {
			case hasTask:
				s.transferPanel(c, task)
			case state.installErr != "":
				ui.Row(c).FillWidth().Padding(8, 10).Gap(8).AlignItems(ui.Center).
					Background(t.Danger.Mix(t.Surface, 0.9)).Radius(10).Children(func() {
					ui.Icon(c, iconAlert()).Size(14, 14).TextColor(t.Danger)
					ui.Text(c, state.installErr).FontSize(12).TextColor(t.Danger)
				})
			case state.installed != "":
				ui.Row(c).FillWidth().Padding(8, 10).Gap(8).AlignItems(ui.Center).
					Background(t.Success.Mix(t.Surface, 0.9)).Radius(10).Children(func() {
					ui.Icon(c, iconCheck()).Size(14, 14).TextColor(t.Success)
					ui.Text(c, state.installed).FontSize(12).TextColor(t.Success)
				})
			}

			s.files(c, mod, state, hasTask && task.Active)
		})
	})

	s.pictureViewer(c, state)
}

// pictureViewer shows the screenshot the user opened, over the page, while one
// is open.
func (s *store) pictureViewer(c *ui.Context, state shown) {
	images := state.profile.Images
	if !s.viewer.open || s.viewer.index < 0 || s.viewer.index >= len(images) {
		return
	}
	// The viewer is dismissed from inside itself -- by Escape, by a click on
	// what is behind it, or by its own button -- so what it was told is read
	// back rather than written to the store as it goes.
	open := true
	ui.Modal(c, &open, func() {
		s.viewerPanel(c, images)
	})
	if !open {
		s.closePicture()
	}
}

// shotPicture is the room one picture of the row is shown in, which is also
// what it is fetched for.
var shotPicture = box{W: 240, H: 150}

// gallery shows the pictures the author posted, in their own order, in a row
// that scrolls sideways: an author posts as many as they like, and a page
// cannot be as wide as all of them.
func (s *store) gallery(c *ui.Context, images []gb.Image) {
	if len(images) == 0 {
		return
	}
	t := c.Theme()
	// Named, because a row of pictures has no text of its own for assistive
	// technology to read. Spaced, because pictures butted together read as one
	// wide one rather than as several.
	ui.ScrollHorizontal(c).Label("截图").FillWidth().Height(float32(shotPicture.H)).Gap(12).Children(func() {
		for i, image := range images {
			// Each picture is numbered for the same reason, and because a
			// picture the author posted has no name of its own in the reply.
			shot := ui.Row(c).Width(float32(shotPicture.W)).Height(float32(shotPicture.H)).
				Background(t.Background).Border(1, t.Border).Radius(10).Clip().
				Label(fmt.Sprintf("第 %d 张截图", i+1)).
				OnClick(func() { s.openPicture(i) })
			if shot.Hovered() {
				shot.Border(1, t.Accent).Shadow(0, 6, 16, 0, shadowColor(t))
			}
			shot.Transition(quickTransition)
			shot.Children(func() {
				// A picture that has not arrived yet is a quiet tile: the
				// frame is drawn without it, and the window is redrawn when it
				// comes.
				if bitmap := s.app.thumbnails.get(image.Thumb, shotPicture, s.app.invalidate); bitmap != nil {
					ui.Image(c, bitmap).Fit(ui.Cover).Fill()
				} else {
					ui.Box(c).Fill().Center().Children(func() {
						ui.Icon(c, iconMonitor()).Size(20, 20).TextColor(t.Border)
					})
				}
			})
		}
	})
}

// writeUpSection shows what the author wrote, which the API gives as HTML and
// which is turned into text when it arrives.
//
// It is drawn as text rather than in the rich text view: that view is a box of
// its own with a height it is given and a scrollbar inside it, and this page is
// one scrollbar over everything the author posted. A write-up of any length is
// then as tall as it reads, with the pictures above it and the files below.
func (s *store) writeUpSection(c *ui.Context, state shown) {
	if state.writeUp == "" {
		return
	}
	t := c.Theme()
	panel(c, t).FillWidth().Padding(16).Gap(8).Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, iconFiles()).Size(14, 14).TextColor(t.TextMuted)
			ui.Text(c, "作者说明").FontSize(13).Bold()
		})
		ui.Text(c, state.writeUp).Selectable()
	})
}

// files offers what can be installed, or says why there is nothing to offer.
// active says a transfer for this mod is already running, which its own panel
// above the files is showing.
func (s *store) files(c *ui.Context, mod gb.Submission, state shown, active bool) {
	t := c.Theme()
	switch {
	case state.profileBusy:
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Spinner(c)
			ui.Text(c, "正在读取模组…").FontSize(12).TextColor(t.TextMuted)
		})
	case state.profileErr != "":
		compactEmpty(c, iconAlert, "读不到这个模组的文件", state.profileErr)
	case len(state.profile.Files) == 0:
		compactEmpty(c, iconFiles, "这个模组还没有可以下载的文件。", "")
	default:
		// Most mods carry several files -- the variants an author published, or
		// a base file and its extras -- and each is a separate archive. They are
		// offered together and installed as one mod, so a mod made of several
		// downloads does not have to be installed one file at a time.
		offered := offeredFiles(state.profile.Files)
		panel(c, t).FillWidth().Padding(16).Gap(10).Children(func() {
			ui.Text(c, "选择要安装的文件").FontSize(15).Bold()
			if len(offered) > 1 {
				ui.Text(c, "作者提供了多个文件，可以选中其中几个一起安装。").
					FontSize(12).TextColor(t.TextMuted)
			}
			if state.gameRunning {
				ui.Row(c).FillWidth().Padding(8, 10).Gap(8).AlignItems(ui.Center).
					Background(t.Warning.Mix(t.Surface, 0.9)).Radius(10).Children(func() {
					ui.Icon(c, iconAlert()).Size(14, 14).TextColor(t.Warning)
					ui.Text(c, "游戏正在运行，先退出游戏再安装模组。").
						FontSize(12).TextColor(t.Warning)
				})
			}
			busy := active || state.gameRunning
			for _, file := range offered {
				s.fileRow(c, file, state.picked[file.ID], busy)
			}
			picked := pickedFiles(offered, state.picked)
			ui.Row(c).FillWidth().Children(func() {
				label := installLabel(len(picked))
				install := ui.PrimaryButton(c, "").Label(label).
					Disabled(busy || len(picked) == 0).
					OnClick(func() { s.install(mod, picked) })
				install.Children(func() { actionIcon(c, iconDownload, label) })
			})
		})
	}
}

// fileRow is one downloadable file, with whether it is one of those to install.
func (s *store) fileRow(c *ui.Context, file gb.File, picked, busy bool) {
	t := c.Theme()
	row := ui.Row(c).FillWidth().Padding(10, 12).Gap(10).AlignItems(ui.Center).
		Background(t.Background).Border(1, t.Border).Radius(10)
	switch {
	case picked:
		row.Background(accentSoft(t)).Border(1, t.Accent)
	case row.Hovered() && !busy:
		row.Background(t.SurfaceHover)
	}
	row.Transition(quickTransition)
	row.Children(func() {
		ui.Column(c).FillWidth().Gap(2).Children(func() {
			// The box is read back on the next frame rather than written here,
			// which is how the rest of the store's controls work.
			chosen := picked
			ui.Checkbox(c, &chosen, file.Name).Disabled(busy).OnChange(func() {
				s.pick(file.ID, chosen)
			})
			ui.Text(c, describeFile(file)).FontSize(12).TextColor(t.TextMuted).MaxLines(1).Ellipsis("…")
		})
	})
}

// pickedFiles returns the downloads that are picked, in the order the page
// offers them rather than in the order they were clicked, so that the files of
// one install are named the same way every time.
func pickedFiles(files []gb.File, picked map[int]bool) []gb.File {
	var chosen []gb.File
	for _, file := range files {
		if picked[file.ID] {
			chosen = append(chosen, file)
		}
	}
	return chosen
}

// installLabel is what the button under the files says. One file is installed
// by the plain word; several say how many, so that a selection of more than one
// variant is not a surprise.
func installLabel(n int) string {
	if n > 1 {
		return fmt.Sprintf("安装选中的 %d 个文件", n)
	}
	return "安装"
}

// pick records whether one of the mod's downloads is to be installed.
func (s *store) pick(id int, picked bool) {
	s.mu.Lock()
	if s.picked == nil {
		s.picked = make(map[int]bool)
	}
	if picked {
		s.picked[id] = true
	} else {
		delete(s.picked, id)
	}
	s.mu.Unlock()
	s.app.invalidate()
}

// transferPanel is what this mod's download is doing, while it is doing it.
// The controls are here as well as in the download window, because this is
// where the user started it.
func (s *store) transferPanel(c *ui.Context, view transferView) {
	t := c.Theme()
	ui.Column(c).FillWidth().Padding(14).Gap(8).
		Background(t.Surface).Border(1, t.Border).Radius(14).
		Shadow(0, 1, 2, 0, shadowColor(t)).Children(func() {
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Size(28, 28).Radius(8).Background(accentSoft(t)).Center().
				Children(func() {
					ui.Icon(c, iconDownload()).Size(14, 14).TextColor(t.Accent)
				})
			ui.Text(c, view.Label).Bold().Grow(1).MaxLines(1).Ellipsis("…")
			chip(c, view.StatusText, transferTone(view), "")
			if view.CanPause {
				if view.Status == transferPaused {
					ui.Button(c, "继续").
						Label("继续下载 " + view.Label).
						OnClick(func() { s.app.transferAction(view.ID, (*transfer).Resume) })
				} else {
					ui.Button(c, "暂停").
						Label("暂停下载 " + view.Label).
						OnClick(func() { s.app.transferAction(view.ID, (*transfer).Pause) })
				}
			}
			if view.Active {
				ui.Button(c, "取消").
					Label("取消 " + view.Label).
					OnClick(func() { s.app.transferAction(view.ID, (*transfer).Cancel) })
			}
		})

		// A bar of unknown length until the server says how big the file is,
		// which some file servers do not.
		ui.Progress(c, progressValue(view.Done, view.Total)).WidthPercent(100).Height(6)
		if line := transferLine(view); line != "" {
			ui.Text(c, line).FontSize(12).TextColor(t.TextMuted)
		}
		if len(view.Files) > 1 && view.Current >= 0 && view.Current < len(view.Files) {
			ui.Text(c, fmt.Sprintf("第 %d/%d 个文件：%s",
				view.Current+1, len(view.Files), view.Files[view.Current].Name)).
				FontSize(12).TextColor(t.TextMuted).MaxLines(1).Ellipsis("…")
		}
		if view.Err != "" {
			ui.Text(c, view.Err).FontSize(12).TextColor(t.Danger)
		}
	})
}

// describe says what a mod is, in the terms the catalogue gives. What the
// listing carried comes first, and the download count, which only the mod's own
// page has, is counted with the likes it belongs beside.
func describe(mod gb.Submission, profile gb.Profile) string {
	var parts []string
	if mod.Author != "" {
		parts = append(parts, "作者 "+mod.Author)
	}
	if mod.Category != "" {
		category := mod.Category
		if mod.Subcategory != "" {
			category += " / " + mod.Subcategory
		}
		parts = append(parts, category)
	}
	if mod.Version != "" {
		parts = append(parts, "版本 "+mod.Version)
	}
	if mod.Likes > 0 {
		parts = append(parts, fmt.Sprintf("赞 %d", mod.Likes))
	}
	if profile.Downloads > 0 {
		parts = append(parts, fmt.Sprintf("下载 %s", thousands(profile.Downloads)))
	}
	if !mod.Updated.IsZero() {
		parts = append(parts, "更新于 "+mod.Updated.Format("2006-01-02"))
	}
	return strings.Join(parts, " · ")
}

// thousands writes a count with a comma every three digits, which is how the
// site writes one and how a count of hundreds of thousands is read.
func thousands(n int) string {
	digits := strconv.Itoa(n)
	var b strings.Builder
	for i, d := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(d)
	}
	return b.String()
}

// describeFile says what a file is: how big it is, what the author noted about
// it, and whether the API's own virus scan had anything to say.
func describeFile(file gb.File) string {
	var parts []string
	if file.Archived {
		parts = append(parts, "旧版本")
	}
	if file.Size > 0 {
		parts = append(parts, humanSize(file.Size))
	}
	if file.Description != "" {
		parts = append(parts, file.Description)
	}
	if file.Scan != "" && !strings.EqualFold(file.Scan, "clean") {
		parts = append(parts, "扫描结果 "+file.Scan)
	}
	return strings.Join(parts, " · ")
}

// humanSize writes a size the way a person reads one.
func humanSize(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	value, exp := float64(n), 0
	for value >= unit && exp < 4 {
		value /= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", value, "KMGT"[exp-1])
}

// install downloads a mod's chosen files and puts the mod into the game.
//
// The steps are the ones a mod goes through to be playable: fetch each archive,
// unpack it, find the VPKs in it, put them in the profile as one mod, turn it
// on, and tell the game to search where they landed. Several downloads are one
// mod on disk: their VPKs are named together, so two variants that both ship a
// pak01_dir.vpk do not overwrite each other.
//
// Each step can fail, and each failure is reported rather than left as a mod
// that is installed and does nothing. It reads and writes the disk and the
// network, so it runs off the main thread.
func (s *store) install(mod gb.Submission, files []gb.File) {
	a := s.app
	a.mu.Lock()
	install, running := a.install, a.gameRunning
	a.mu.Unlock()
	if install == nil {
		s.failed(mod.Slug(), "先到设置里指定游戏目录，再安装模组。")
		return
	}
	if running {
		s.failed(mod.Slug(), "游戏正在运行，先退出游戏再安装模组。")
		return
	}

	if len(files) == 0 {
		return
	}

	// A hero can wear one skin. If this mod is one and the hero is already
	// wearing another, the user answers first; the question is a setting, and
	// allowing several at once is another.
	hero := storeHero(mod, a.listedHero)
	if hero != "" {
		a.mu.Lock()
		allow, skip := a.allowMultipleSkins, a.skipSkinConflictWarning
		a.mu.Unlock()
		if !allow && !skip {
			if wearers := s.wearersOf(hero, mod.Slug()); len(wearers) > 0 {
				s.conflict = &skinConflict{
					mod:     mod,
					files:   files,
					hero:    hero,
					wearers: wearers,
				}
				a.invalidate()
				return
			}
		}
	}
	s.beginInstall(mod, files, hero, false)
}

// skinConflict is an install waiting for the user to say what to do about the
// skin the hero is already wearing.
type skinConflict struct {
	mod   gb.Submission
	files []gb.File
	hero  string
	// wearers are the names of the enabled skins the hero has.
	wearers []string
}

// storeHero is the hero a catalogue submission is for, empty when it is not a
// skin or the catalogue does not say whose. It is the same decision the skins
// page makes from the library, taken from the submission before it is one.
// known is heroes.Resolve's: what the catalogue is known to list as heroes.
func storeHero(mod gb.Submission, known func(string) bool) string {
	if !heroes.IsSkinCategory(mod.Category) {
		return ""
	}
	return heroes.Resolve("", mod.Category, mod.Subcategory, mod.Name, known)
}

// wearersOf names the enabled skins a hero has, other than keep. It reads the
// profile the app last read, which is the one an install goes into.
func (s *store) wearersOf(hero, keep string) []string {
	a := s.app
	a.mu.Lock()
	mods := slices.Clone(a.mods)
	infos := maps.Clone(a.library)
	a.mu.Unlock()

	var names []string
	for _, mod := range mods {
		if !mod.Enabled || mod.ID == keep {
			continue
		}
		info := infos[mod.ID]
		if !isSkinMod(mod.ID, info) || a.heroFor(mod.ID, info) != hero {
			continue
		}
		name := info.Name
		if name == "" {
			name = mod.ID
		}
		names = append(names, name)
	}
	return names
}

// conflictDialog is the question an install asks when the hero already wears
// a skin: exchange them, keep both, or stop.
func (s *store) conflictDialog(c *ui.Context) {
	if s.conflict == nil {
		return
	}
	conflict := s.conflict
	open := true
	message := fmt.Sprintf("这个角色正穿着 %s。",
		strings.Join(conflict.wearers, "、"))
	switch ui.AlertDialog(c, &open, conflict.hero+" 已经有皮肤", message,
		"取消", "两者都留", "交换") {
	case 0, ui.AlertDismissed:
		s.conflict = nil
	case 1:
		s.conflict = nil
		s.beginInstall(conflict.mod, conflict.files, conflict.hero, false)
	case 2:
		s.conflict = nil
		s.beginInstall(conflict.mod, conflict.files, conflict.hero, true)
	}
}

// beginInstall starts the install that was asked for, after any question about
// the hero's skin has been answered. swap takes the hero's other skins off
// before the new one goes on.
func (s *store) beginInstall(mod gb.Submission, files []gb.File, hero string, swap bool) {
	a := s.app
	a.mu.Lock()
	install, folder, running := a.install, a.profileFolder, a.gameRunning
	a.mu.Unlock()
	if install == nil {
		s.failed(mod.Slug(), "先到设置里指定游戏目录，再安装模组。")
		return
	}
	if running {
		s.failed(mod.Slug(), "游戏正在运行，先退出游戏再安装模组。")
		return
	}

	// One install of a mod at a time: the same mod being fetched twice would
	// write the same files twice. Other mods are free to start while this one
	// runs; only the last step, writing the profile, is serialized.
	if s.app.transfers.activeFor(mod.Slug()) {
		return
	}
	s.mu.Lock()
	delete(s.installErr, mod.Slug())
	delete(s.installed, mod.Slug())
	s.mu.Unlock()

	task := a.transfers.start(transferInstall, "安装 "+mod.Name, mod.Slug(), files)
	a.invalidate()

	go func() {
		err := s.fetch(a, task, install, profileFor(install, folder), mod, files, hero, swap)
		task.finish(err)

		s.mu.Lock()
		switch {
		case errors.Is(err, errTransferCanceled):
			// The transfer says it was canceled; the page need not repeat it.
		case err != nil:
			s.installErr[mod.Slug()] = err.Error()
		default:
			s.installed[mod.Slug()] = mod.Name + " 已安装并启用。"
		}
		s.mu.Unlock()
		a.invalidate()
	}()
}

// disableWearers takes a hero's other skins off before a swap installs the new
// one. It reads the profile again rather than trusting what was on screen: the
// download takes time, and the user can switch a skin in the meantime.
func (s *store) disableWearers(profile addons.Profile, keep, hero string) error {
	mods, err := profile.Read()
	if err != nil {
		return err
	}
	s.app.mu.Lock()
	infos := maps.Clone(s.app.library)
	s.app.mu.Unlock()

	for _, mod := range mods {
		if !mod.Enabled || mod.ID == keep {
			continue
		}
		info := infos[mod.ID]
		if !isSkinMod(mod.ID, info) || s.app.heroFor(mod.ID, info) != hero {
			continue
		}
		if err := profile.SetEnabled(mod.ID, false); err != nil {
			return err
		}
	}
	return nil
}

// fetch is the install itself, from the download to the game being told where
// the mods are. The transfer reports what it is fetching and waits while it is
// paused; the last step, writing the profile, is serialized with every other
// install and update that is finishing at the same time.
func (s *store) fetch(a *app, task *transfer, install *game.Install, profile addons.Profile, mod gb.Submission, downloads []gb.File, hero string, swap bool) error {
	// Everything the download and the unpacking write goes in a directory of
	// its own, which is thrown away whatever happens: an archive is a stranger's
	// and nothing it holds outlives the install.
	work, err := os.MkdirTemp("", "mylock-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)

	var done int64
	archives := make([]addons.Archive, 0, len(downloads))
	for i, file := range downloads {
		// A pause that landed between files holds here, before the next one is
		// started, rather than being swallowed by the unpacking.
		if err := task.waitReady(); err != nil {
			return err
		}
		// Each download is written and unpacked in a directory of its own: two
		// of them can carry the same archive name.
		dir := filepath.Join(work, "archive", fmt.Sprint(i))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		// The name the archive is written under is the one the API gave it,
		// which is what says which format it is in.
		archivePath := filepath.Join(dir, filepath.Base(file.Name))
		base := done
		task.beginFile(i)
		err = task.fetch(a.downloads, download.Request{
			URL:  a.downloadURL(context.Background(), mod.Kind, file),
			Dest: archivePath,
			Size: file.Size,
			MD5:  file.MD5,
		}, func(p download.Progress) { task.report(i, base, p) })
		if err != nil {
			return fmt.Errorf("下载 %s 失败：%w", file.Name, err)
		}
		if written, statErr := os.Stat(archivePath); statErr == nil {
			task.fileWritten(i, written.Size())
			done = base + written.Size()
		}

		// The file arrived before the pause did; the pause still holds here.
		if err := task.waitReady(); err != nil {
			return err
		}
		task.setPhase("解压中")
		unpacked := filepath.Join(work, "unpacked", fmt.Sprint(i))
		if err := archive.Extract(archivePath, unpacked); err != nil {
			return fmt.Errorf("解压 %s 失败：%w", file.Name, err)
		}
		archives = append(archives, addons.Archive{Name: file.Name, Dir: unpacked})
	}

	files, err := addons.FindArchives(archives)
	if err != nil {
		return err
	}
	if len(files) == 0 {
		return fmt.Errorf("下载的文件里没有 VPK 文件，可能不是 Deadlock 的模组。")
	}

	return s.commitInstall(a, task, install, profile, mod, downloads, files, hero, swap)
}

// commitInstall is the last step of an install: the files are in place, and
// the profile's manifest and the game's configuration follow. It is the only
// part of an install that touches files two installs share, so it runs one at a
// time.
func (s *store) commitInstall(a *app, task *transfer, install *game.Install, profile addons.Profile, mod gb.Submission, downloads []gb.File, files []addons.File, hero string, swap bool) error {
	// A pause asked for while the archive was unpacking holds here, before
	// anything is written into the profile.
	if err := task.waitReady(); err != nil {
		return err
	}
	task.setPhase("安装中")
	a.profileWriteMu.Lock()
	defer a.profileWriteMu.Unlock()

	// Canceled while the last file was unpacking: nothing has been written into
	// the profile yet, so stopping here leaves the game as it was.
	if task.ctx.Err() != nil {
		return errTransferCanceled
	}

	// Checked again here, after the download: the game can have been started
	// while the archive was being fetched, and this is the point where files
	// it holds are moved.
	if a.isGameRunning() {
		return fmt.Errorf("游戏正在运行，先退出游戏再安装模组。")
	}

	// The user chose to exchange the hero's skins, and the download has taken
	// long enough that the profile may have changed: the wearers are read back
	// here rather than taken from what the question showed.
	if swap && hero != "" {
		if err := s.disableWearers(profile, mod.Slug(), hero); err != nil {
			return fmt.Errorf("停用旧的皮肤失败：%w", err)
		}
	}

	if err := profile.Install(mod.Slug(), files); err != nil {
		return err
	}
	// The manifest keeps only the id; the name and picture the store showed
	// are remembered here so the mods page can show them too. Written after
	// the files are in place, so a failure to enable it still leaves a mod
	// that can be named. Every file it was installed from is recorded, so the
	// update check knows the whole mod rather than one part of it.
	fileIDs := make([]int, len(downloads))
	for i, file := range downloads {
		fileIDs[i] = file.ID
	}
	a.rememberMod(mod, fileIDs...)
	// A mod that is installed and not turned on does nothing, which reads as
	// the app having failed. Installing one from the store is asking for it to
	// be used.
	if err := profile.SetEnabled(mod.Slug(), true); err != nil {
		return err
	}

	// The game is told where the mods are, and the list is read back rather
	// than assumed: what the mods page shows is then what is on disk. A switch
	// can land while the download runs, which moves neither the files just
	// written nor the game's configuration: the game and the list belong to
	// the profile in use now, and the install is found when the user switches
	// back.
	a.mu.Lock()
	active := a.profileFolder
	a.mu.Unlock()
	inUse := profileFor(install, active)
	a.refreshOverlay(install, inUse)
	info, infoErr := a.patchGameInfo(install, inUse)
	mods, readErr := inUse.Read()

	var forgot bool
	a.publish(func() {
		a.mu.Lock()
		a.mods, a.modsErr = mods, ""
		if readErr != nil {
			a.modsErr = readErr.Error()
		}
		// A mod that was just installed has nothing to compare against yet,
		// and the next check should ask about it.
		delete(a.updates, mod.Slug())
		a.checkedAt = time.Time{}
		if infoErr == nil {
			a.gameInfo, a.gameInfoErr = info, ""
			// The install wrote the mod paths, so it is no longer a launch
			// without mods the app is waiting on.
			forgot = a.clearVanillaSession()
		} else {
			a.gameInfoErr = infoErr.Error()
		}
		a.mu.Unlock()
		if forgot {
			a.rememberSession()
		}
	})
	return nil
}

// failed reports why an install could not be started.
func (s *store) failed(slug, message string) {
	s.mu.Lock()
	s.installErr[slug] = message
	delete(s.installed, slug)
	s.mu.Unlock()
	s.app.invalidate()
}
