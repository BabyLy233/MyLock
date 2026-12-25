package app

import (
	"math"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/BabyLy233/mylock/internal/gb"
)

// viewer is a screenshot the user opened to look at closely: which of the
// submission's pictures it is, and how far in and how far along it is drawn.
type viewer struct {
	open    bool
	index   int
	zoom    float32
	scrollX float32
	scrollY float32
	// room is the room the picture is drawn in, used to keep the middle in
	// place while zooming.
	room box
}

const (
	zoomWhole     = 1
	zoomMost      = 8
	zoomStep      = 1.5
	zoomPerScroll = 0.004

	viewerMargin  = 96
	viewerPadding = 16
	viewerHeader  = 44
	viewerGap     = 12
)

// openPicture shows the submission's indexth picture, whole.
func (s *store) openPicture(index int) {
	s.viewer.open = true
	s.viewer.index = index
	s.viewer.zoom = zoomWhole
	s.viewer.scrollX, s.viewer.scrollY = 0, 0
	s.app.invalidate()
}

// closePicture puts the picture away.
func (s *store) closePicture() {
	s.viewer.open = false
	s.viewer.index = 0
	s.viewer.zoom = zoomWhole
	s.viewer.scrollX, s.viewer.scrollY = 0, 0
	s.app.invalidate()
}

// stepPicture moves d pictures along the submission's own, wrapping.
func (s *store) stepPicture(d int) {
	n := len(s.shown().profile.Images)
	if n == 0 {
		return
	}
	s.viewer.index = ((s.viewer.index+d)%n + n) % n
	s.viewer.zoom = zoomWhole
	s.viewer.scrollX, s.viewer.scrollY = 0, 0
	s.app.invalidate()
}

// zoomBy draws the picture factor times as large, keeping its middle in place.
func (s *store) zoomBy(factor float32) {
	before := s.viewer.zoom
	after := min(max(before*factor, zoomWhole), zoomMost)
	if after == before {
		return
	}
	s.viewer.zoom = after
	half := float32(s.viewer.room.W) / 2
	s.viewer.scrollX = (s.viewer.scrollX+half)*(after/before) - half
	half = float32(s.viewer.room.H) / 2
	s.viewer.scrollY = (s.viewer.scrollY+half)*(after/before) - half
	s.app.invalidate()
}

// viewerPanel is the picture the user opened, over the page it was opened from.
func (s *store) viewerPanel(images []gb.Image, panel ui.Element) {
	c := ui.Current()
	t := ui.Untrack(c.Theme)
	size := ui.Untrack(func() ui.Size { return c.Size().Get() })
	w, h := size.Width, size.Height

	ui.Shortcut(0, ui.KeyLeft, func() { s.stepPicture(-1) })
	ui.Shortcut(0, ui.KeyRight, func() { s.stepPicture(1) })

	panel.Style(
		style.Width(w-viewerMargin), style.Height(h-viewerMargin),
		style.Padding(viewerPadding), style.Background(style.Palette.Surface),
		style.BorderWidth(1), style.BorderColor(style.Palette.Border),
		style.Radius(16),
		style.Shadow(style.BoxShadow{X: 0, Y: 18, Blur: 48, Spread: 0, Color: modalShadowColor(t)}),
		style.Gap(viewerGap),
	)
	panel.Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Height(viewerHeader), style.Justify(style.SpaceBetween), style.Align(style.Center)).Children(func() {
			ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
				ui.Icon(iconMonitor()).Style(style.Width(15), style.Height(15), style.TextColor(style.Palette.TextMuted))
				ui.Textf("第 %d / 共 %d 张", s.viewer.index+1, len(images)).
					Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted))
			})
			ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
				zoomOut := ui.Button("").Label("缩小").
					Disabled(s.viewer.zoom <= zoomWhole).
					OnClick(func() { s.zoomBy(1 / zoomStep) })
				zoomOut.Children(func() { actionIcon(iconMinus, "缩小") })
				zoomIn := ui.Button("").Label("放大").
					Disabled(s.viewer.zoom >= zoomMost).
					OnClick(func() { s.zoomBy(zoomStep) })
				zoomIn.Children(func() { actionIcon(iconPlus, "放大") })
				prev := ui.Button("").Label("上一张").
					Disabled(len(images) < 2).
					OnClick(func() { s.stepPicture(-1) })
				prev.Children(func() { actionIcon(iconBack, "上一张") })
				next := ui.Button("").Label("下一张").
					Disabled(len(images) < 2).
					OnClick(func() { s.stepPicture(1) })
				next.Children(func() {
					ui.Icon(iconBack()).Style(style.Width(15), style.Height(15), style.Rotate(180))
					ui.Text("下一张").Style(style.SingleLine(true))
				})
				ui.Button("关闭").OnClick(s.closePicture)
			})
		})
		s.viewerPicture(images[s.viewer.index])
	})
}

// viewerPicture draws the picture in a room zoom times the shown one, moved by
// the pointer.
func (s *store) viewerPicture(image gb.Image) {
	c := ui.Current()
	size := ui.Untrack(func() ui.Size { return c.Size().Get() })
	w, h := size.Width, size.Height
	s.viewer.room = box{
		W: int(w - viewerMargin - 2*viewerPadding),
		H: int(h - viewerMargin - 2*viewerPadding - viewerHeader - viewerGap),
	}
	room := s.viewer.room
	bitmap := s.app.thumbnails.get(image.URL, box{}, s.app.invalidate)

	frame := ui.Row().Key("viewer picture").Label("大图").
		Style(style.Width(style.Fill), style.Grow(1), style.Background(style.Palette.Background),
			style.BorderWidth(1), style.BorderColor(style.Palette.Border),
			style.Radius(12), style.Overflow(style.Clip)).
		OnScroll(func(ev ui.ScrollEvent) bool {
			if ev.DY == 0 {
				return false
			}
			s.zoomBy(float32(math.Exp(-float64(ev.DY) * zoomPerScroll)))
			return true
		})

	frame.Children(func() {
		if bitmap == nil {
			ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.Justify(style.Center), style.Align(style.Center)).
				Label("正在读取大图").
				Children(func() { ui.Spinner() })
			return
		}
		drag := ui.NewSignal(ui.Point{X: -s.viewer.scrollX, Y: -s.viewer.scrollY})
		ui.Watch(drag.Get, func(p, _ ui.Point) {
			s.viewer.scrollX, s.viewer.scrollY = -p.X, -p.Y
		})
		ui.Row().
			Style(style.Width(float32(room.W)*s.viewer.zoom), style.Height(float32(room.H)*s.viewer.zoom)).
			Draggable(drag, ui.DraggableOptions{}).
			Children(func() {
				ui.Image(bitmap).Fit(ui.Contain).Style(style.Width(style.Fill), style.Height(style.Fill)).Label("整张截图")
			})
	})
}
