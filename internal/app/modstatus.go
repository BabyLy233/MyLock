package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The tones a chip is drawn in: the four the health stamps already use, and
// warning for something to notice that is not a failure.
const (
	toneMuted   = "muted"
	toneAccent  = "accent"
	toneDanger  = "danger"
	toneSuccess = "success"
	toneWarning = "warning"
)

// chipColor is the color a tone is drawn in, for its text and for the tint of
// its background.
func chipColor(t *ui.Theme, tone string) style.Color {
	if tone == toneWarning {
		return t.Warning
	}
	return healthToneColor(t, tone)
}

// chipLabel is a chip's text without the full stop a sentence ends with: a
// pill reads as a label, and the stop the sentence sources carry -- the launch
// and restore notices, an error from the disk -- looks like a stray mark inside
// it. Longer statements keep their punctuation in the tooltip.
func chipLabel(text string) string {
	return strings.TrimRight(text, "。．. ")
}

// chip is a small rounded label: one line of small text on a faint tint of its
// tone, as the status bar and the cards use for states that a glance should
// catch without a sentence. The text is ellipsized rather than wrapped, so a
// row of chips stays one line whatever it says. detail, when it says more than
// the label, becomes the tooltip -- on the label as well as on the chip, so it
// is read whether the pointer rests on the text or on the padding around it,
// and assistive technology reads it with the name.
func chip(text, tone, detail string) ui.Element {
	c := ui.Current()
	t := ui.Untrack(c.Theme)
	text = chipLabel(text)
	color := chipColor(t, tone)
	described := detail != "" && detail != text
	e := ui.Row().Style(style.Padding(4, 10), style.Radius(999), style.Background(color.Mix(t.Surface, 0.88)), style.Align(style.Center)).
		Children(func() {
			label := ui.Text(text).Style(style.FontSize(11), style.FontWeight(style.Bold), style.TextColor(color), style.MaxLines(1), style.Ellipsis("…"))
			if described {
				label.Tooltip(detail)
			}
		})
	if described {
		e = e.Tooltip(detail)
	}
	return e
}

// statusChip is one label in the mods page's status bar.
type statusChip struct {
	text string
	tone string
	// detail is the full statement a short label stands for, shown on hover.
	detail string
	// action, when set, is what clicking the chip does. Only the update count
	// has one: it is a way into the mods behind the number.
	action func()
}

// statusBarHeight is the room the mods page's status bar keeps, whatever it
// says: the bar is a fixed line of the page, so a warning coming and going
// does not move the list under it.
const statusBarHeight = 52

// modsStatusChips is what the status bar says, in the order the page rates it:
// what is wrong first, then the game being in the way, then work in flight,
// then what there is to do, then what just happened, then the switch being off
// on purpose, and finally the plain count. The first of those that applies is
// the one chip beside the summary; the summary itself is always there, so the
// bar never goes blank.
func (a *app) modsStatusChips(s state, mods modsState, profiles profileState, ups updatesState, updates int) []statusChip {
	c := ui.Current()
	enabled := enabledCount(mods.list)
	var primary *statusChip
	set := func(text, tone, detail string) {
		if primary == nil {
			primary = &statusChip{text: text, tone: tone, detail: detail}
		}
	}

	switch {
	case s.launchErr != "":
		set(s.launchErr, toneDanger, "点「启动游戏」重试，或到设置里检查游戏目录。")
	case s.modsToggleErr != "":
		set(s.modsToggleErr, toneDanger, "「启用模组」没有切换成功，开关保持原样。")
	case s.restoreErr != "":
		set(s.restoreErr, toneDanger, "上次游戏结束后没能把模组路径写回去。")
	case s.blocked != "":
		set(s.blocked, toneDanger, "")
	case profiles.err != "":
		set(profiles.err, toneDanger, "配置档列表没能读到或写入。")
	case mods.err != "":
		set(mods.err, toneDanger, "当前配置档的模组清单没能读到。")
	// Enabled mods the game is not set up to load are the one thing the list
	// cannot show by itself, and the one thing a game update causes without
	// any other sign. With mods switched off globally the missing paths are
	// the user's choice, which the switch's own chip says instead.
	case enabled > 0 && !s.gameInfo.ModPaths && !s.vanillaPending && !s.modsDisabled:
		set(fmt.Sprintf("游戏没有在加载模组目录，这 %d 个已启用的模组不会生效", enabled), toneDanger,
			"到设置里点一下「应用模组路径」。")
	case ups.checkErr != "":
		set("检查更新失败："+ups.checkErr, toneDanger, "")
	}

	switch {
	case primary != nil:
	case s.gameRunning:
		set("游戏正在运行，先退出游戏再装卸模组。", toneWarning, "游戏关掉后这些操作就会恢复。")
	case s.launching:
		set("正在启动…", toneMuted, "")
	case s.modsSwitching:
		set("正在更新游戏配置…", toneMuted, "")
	case mods.reading:
		set("正在写入模组…", toneMuted, "")
	case ups.checking:
		set("正在检查更新…", toneMuted, "")
	case a.transfers.activeOfKind(transferUpdate) > 0:
		set(fmt.Sprintf("正在更新 %d 个模组…", a.transfers.activeOfKind(transferUpdate)), toneMuted,
			"进度可以在左侧「下载」里看。")
	case updates > 0:
		set(fmt.Sprintf("有 %d 个模组可以更新。", updates), toneAccent,
			"只看需要更新的模组（再点一次关闭）。")
		// The chip is the count the user reads before going to look for the
		// mods behind it; clicking it is what shows them.
		primary.action = a.toggleModsUpdatable
	case s.launched != "":
		set(s.launched, toneSuccess, "")
	case s.restored != "":
		set(s.restored, toneSuccess, "")
	case s.modsDisabled:
		set("模组已停用，游戏不会加载模组", toneWarning, "把「启用模组」打开后，游戏才会加载它们。")
	case !ups.checkedAt.IsZero():
		set("所有模组都是最新的。", toneMuted, "")
	}

	chips := make([]statusChip, 0, 2)
	if primary != nil {
		chips = append(chips, *primary)
	}
	// The summary stands beside whatever the bar is reporting while there is
	// room for two: at a narrow window the state worth reading is the one that
	// keeps its room, and the count is what a glance can live without.
	width := ui.Untrack(func() float32 { return c.Size().Get().Width })
	if primary == nil || width >= 900 {
		chips = append(chips, statusChip{
			text: fmt.Sprintf("%d 个模组 · %d 个已启用", len(mods.list), enabled),
			tone: toneMuted,
		})
	}
	return chips
}

// statusBar draws that line: the switch and the launch button on the left,
// where the page's main action belongs, and the chips on the right. It is the
// same height with or without a chip to report, which is what keeps the list
// from moving under the pointer every time a warning appears.
func (a *app) statusBar(s state, chips []statusChip) {
	c := ui.Current()
	t := ui.Untrack(c.Theme)
	ui.Row().Style(style.Width(style.Fill), style.Height(statusBarHeight), style.Padding(8, 12), style.Gap(10), style.Align(style.Center), style.Radius(14), style.Background(style.Palette.
		Surface), style.BorderWidth(1), style.BorderColor(style.Palette.
		Border), style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 2, Spread: 0, Color: shadowColor(t)})).
		Children(func() {
			if s.install != nil {
				a.launchControls(s)
			}
			ui.Spacer()
			for _, item := range chips {
				label := chip(item.text, item.tone, item.detail)
				if item.action != nil {
					// A pointer over it is what says the count can be clicked: a
					// chip looks like a label otherwise.
					label.OnClick(item.action).Style(style.Cursor(style.CursorPointer))
				}
			}
		})
}
