package app

import (
	"errors"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/BabyLy233/mylock/internal/download"
	"github.com/BabyLy233/mylock/internal/gb"
)

// A download that failed is something the user may have to act on, so it stays
// in the sidebar until it is cleared from the window rather than vanishing.
func TestAFailedDownloadStaysInTheSidebarUntilCleared(t *testing.T) {
	a := newApp()
	a.store.started = true
	task := a.transfers.start(transferInstall, "安装 Bikinidicta", "554012", nil)
	task.finish(errors.New("文件服务器没有响应"))

	a.router.Push("/mods")
	tt := ui.NewTester(a.view, 1280, 800)
	for _, want := range []string{"下载失败 · 1", "失败：文件服务器没有响应"} {
		if !tt.HasText(want) {
			t.Errorf("the sidebar does not show the failed download with %q: %q",
				want, tt.Texts())
		}
	}

	a.transfers.clearFinished()
	tt = ui.NewTester(a.view, 1280, 800)
	if tt.HasText("文件服务器没有响应") {
		t.Errorf("the sidebar still shows a failure that was cleared: %q", tt.Texts())
	}
}

// The window shows every file of a transfer, with its progress, and the
// controls pause, resume and cancel it.
func TestTransferWindowShowsEveryFileAndControls(t *testing.T) {
	a := newApp()
	task := a.transfers.start(transferInstall, "安装 Bikinidicta", "554012",
		[]gb.File{
			{ID: 1, Name: "part-one.zip", Size: 2 << 20},
			{ID: 2, Name: "part-two.zip", Size: 4 << 20},
		})
	task.beginFile(0)
	task.report(0, 0, download.Progress{Done: 1 << 20, Total: 2 << 20})

	tt := ui.NewTester(a.transfersWindow, 640, 620)
	for _, want := range []string{
		"下载管理", "安装 Bikinidicta",
		"part-one.zip", "part-two.zip",
		"50% · 1.0 MB / 2.0 MB",
		"等待中 · 4.0 MB",
		"暂停", "取消",
	} {
		if !tt.HasText(want) {
			t.Fatalf("the download window does not show %q: %q", want, tt.Texts())
		}
	}

	if err := tt.Click("暂停下载 安装 Bikinidicta"); err != nil {
		t.Fatalf("clicking 暂停: %v", err)
	}
	tt.Frame()
	if got := task.view().Status; got != transferPaused {
		t.Fatalf("the transfer is %v after 暂停, want paused", got)
	}
	if !tt.HasText("已暂停") || !tt.HasText("继续") {
		t.Errorf("the window does not show the paused transfer: %q", tt.Texts())
	}

	if err := tt.Click("继续下载 安装 Bikinidicta"); err != nil {
		t.Fatalf("clicking 继续: %v", err)
	}
	tt.Frame()
	if got := task.view().Status; got != transferRunning {
		t.Fatalf("the transfer is %v after 继续, want running", got)
	}

	if err := tt.Click("取消 安装 Bikinidicta"); err != nil {
		t.Fatalf("clicking 取消: %v", err)
	}
	tt.Frame()
	if got := task.view().Status; got != transferCanceled {
		t.Fatalf("the transfer is %v after 取消, want canceled", got)
	}
	if !tt.HasText("已取消") {
		t.Errorf("the window does not show the canceled transfer: %q", tt.Texts())
	}
}

// A download and an update are two transfers: starting one does not stop the
// other, which is what makes a second mod downloadable while the first is on
// its way.
func TestTwoModsTransferAtOnce(t *testing.T) {
	a := newApp()
	first := a.transfers.start(transferInstall, "安装 First", "1", nil)
	second := a.transfers.start(transferInstall, "安装 Second", "2", nil)
	t.Cleanup(first.Cancel)
	t.Cleanup(second.Cancel)

	if got := len(a.transfers.active()); got != 2 {
		t.Fatalf("there are %d transfers in flight, want 2", got)
	}
	if !a.transfers.activeFor("1") || !a.transfers.activeFor("2") {
		t.Errorf("both mods are not downloading: %v", a.transfers.activeByMod())
	}

	first.Pause()
	if got := second.view().Status; got != transferRunning {
		t.Errorf("pausing one transfer made another %v", got)
	}
	if !a.transfers.activeFor("2") {
		t.Error("pausing one transfer stopped another")
	}
}

// Trying a mod again replaces what the last attempt left, so the window shows
// one transfer for it rather than a failure beside the new one.
func TestANewTransferReplacesTheLastOneForTheMod(t *testing.T) {
	a := newApp()
	old := a.transfers.start(transferInstall, "安装 First", "1", nil)
	old.finish(errors.New("文件服务器没有响应"))

	fresh := a.transfers.start(transferInstall, "安装 First", "1", nil)
	t.Cleanup(fresh.Cancel)

	views := a.transfers.snapshot()
	if len(views) != 1 || views[0].ID != fresh.id {
		t.Fatalf("the window shows %+v, want only the new transfer", views)
	}
}
