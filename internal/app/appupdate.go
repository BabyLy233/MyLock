package app

import (
	"runtime"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// updaterHooks is what the settings page uses of the update plugin. The
// plugin's package panics when it was not registered, which is the case in
// tests and for a window that was never started through Run, so the page
// reaches it through this value: a zero one means no updater, and the page
// says why the app cannot update itself rather than failing.
type updaterHooks struct {
	// Ready is whether this build can replace itself. It is probed once,
	// before the window opens: Enabled writes and removes a probe file in the
	// install directory, which is not work for every frame the settings page
	// is built.
	Ready                 bool
	Check                 func()
	AutomaticChecks       func() bool
	SetAutomaticChecks    func(bool)
	AutomaticDownloads    func() bool
	SetAutomaticDownloads func(bool)
	LastCheck             func() time.Time
	OnChange              func(func()) (off func())
}

// canUpdate reports whether this build can replace itself.
func (h updaterHooks) canUpdate() bool { return h.Ready }

// appUpdateSection is the settings page's "应用更新": whether the build can
// update itself, the preferences the update window keeps, when it last
// checked, and a way to ask now.
func (a *app) appUpdateSection() {
	c := ui.Current()
	t := ui.Untrack(c.Theme)
	h := a.appUpdates
	panel(t).Style(s.Width(s.Fill), s.Padding(16), s.Gap(10)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Icon(iconRefresh()).Style(s.Width(15), s.Height(15), s.TextColor(s.Palette.TextMuted))
			ui.Text("应用更新").Style(s.FontSize(15), s.FontWeight(s.Bold))
		})
		if !h.canUpdate() {
			ui.Text("这个版本不能自行更新。").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			ui.Text(updateUnavailableReason()).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			return
		}
		if h.AutomaticChecks != nil {
			checks := ui.NewSignal(h.AutomaticChecks())
			ui.Checkbox(checks, "自动检查更新").OnChange(func() {
				if h.SetAutomaticChecks != nil {
					h.SetAutomaticChecks(checks.Peek())
					a.invalidate()
				}
			})
		}
		if h.AutomaticDownloads != nil {
			downloads := ui.NewSignal(h.AutomaticDownloads())
			ui.Checkbox(downloads, "自动下载更新").OnChange(func() {
				if h.SetAutomaticDownloads != nil {
					h.SetAutomaticDownloads(downloads.Peek())
					a.invalidate()
				}
			})
		}
		if h.LastCheck != nil {
			if last := h.LastCheck(); last.IsZero() {
				ui.Text("还没有检查过更新。").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			} else {
				ui.Text("上次检查："+last.Local().Format("2006-01-02 15:04")).
					Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			}
		}
		ui.Row().Children(func() {
			check := ui.Button("").OnClick(func() {
				if h.Check != nil {
					h.Check()
				}
			})
			check.Children(func() { actionIcon(iconRefresh, "检查更新") })
		})
		ui.Text("更新包带签名，下载后会先校验再替换，重启应用后生效。").
			Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	})
}

// updateUnavailableReason says why this copy cannot update itself, in the
// terms of the platform it runs on: where an update may write is the part
// that differs, and a development build has no update source at all.
func updateUnavailableReason() string {
	if mygo.IsDev() {
		return "开发构建不含更新源，只有用 mygo build 打出的正式安装包才能更新。"
	}
	switch runtime.GOOS {
	case "linux":
		return "Linux 上只有 install.sh 或解压到用户可写目录的安装能自更新；" +
			".deb 由包管理器更新，AppImage 需要重新下载。"
	case "windows":
		return "Windows 上只有安装到用户目录（%LOCALAPPDATA%\\Programs）的版本能自更新；" +
			"放在 Program Files 等无写权限位置的版本请手动下载新版本。"
	default:
		return "请用安装这个版本时的同一种方式更新。"
	}
}
