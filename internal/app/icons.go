package app

import (
	"sync"

	"github.com/egoist/mygo/ui"

	"github.com/BabyLy233/mylock/resources"
)

// projectURL is the project's page, which the sidebar's mark opens.
const projectURL = "https://github.com/BabyLy233/MyLock"

// githubMark is the mark on the GitHub button. It is parsed once, as the view
// asks for it on every frame.
var githubMark = sync.OnceValue(func() *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16"><path d="M8 0C3.58 0 0 3.58 0 8c0 3.54 2.29 6.53 5.47 7.59.4.07.55-.17.55-.38 0-.19-.01-.82-.01-1.49-2.01.37-2.53-.49-2.69-.94-.09-.23-.48-.94-.82-1.13-.28-.15-.68-.52-.01-.53.63-.01 1.08.58 1.23.82.72 1.21 1.87.87 2.33.66.07-.52.28-.87.51-1.07-1.78-.2-3.64-.89-3.64-3.95 0-.87.31-1.59.82-2.15-.08-.2-.36-1.02.08-2.12 0 0 .67-.21 2.2.82.64-.18 1.32-.27 2-.27.68 0 1.36.09 2 .27 1.53-1.04 2.2-.82 2.2-.82.44 1.1.16 1.92.08 2.12.51.56.82 1.27.82 2.15 0 3.07-1.87 3.75-3.65 3.95.29.25.54.73.54 1.48 0 1.07-.01 1.93-.01 2.2 0 .21.15.46.55.38A8.012 8.012 0 0 0 16 8c0-4.42-3.58-8-8-8Z"/></svg>`))
})

// iconSVG wraps icon body paths in the shared outline grid: 24 units, round
// caps, and the text color through currentColor.
func iconSVG(body string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">` + body + `</svg>`))
}

// onceIcon parses one icon the first time it is asked for, like githubMark.
func onceIcon(body string) func() *ui.SVG {
	return sync.OnceValue(func() *ui.SVG { return iconSVG(body) })
}

// appIcon decodes the project's app icon once, at the size the sidebar brand
// shows it (with headroom for high-density displays).
var appIcon = sync.OnceValue(func() *ui.Bitmap {
	bitmap, err := ui.DecodeBitmapScaled(resources.Icon, 160)
	if err != nil {
		return nil
	}
	return bitmap
})

var (
	// brandMark is the eight-spoke wheel of the website's mark.
	brandMark = onceIcon(`<circle cx="12" cy="12" r="10.4" stroke-width="1.4"/><circle cx="12" cy="12" r="8.7" stroke-width="1"/><circle cx="12" cy="12" r="2.8" stroke-width="1.4"/><path d="M12 1.6v7.5M12 14.9v7.5M1.6 12h7.5M14.9 12h7.5M4.65 4.65l5.35 5.35M14 14l5.35 5.35M19.35 4.65 14 10M10 14l-5.35 5.35" stroke-width="1.4"/><circle cx="12" cy="12" r="1.1" fill="currentColor" stroke="none"/>`)

	iconMods     = onceIcon(`<path d="M12 3 3 7.5 12 12l9-4.5L12 3Z"/><path d="m3 12 9 4.5 9-4.5"/><path d="m3 16.5 9 4.5 9-4.5"/>`)
	iconStore    = onceIcon(`<path d="M5 8h14l1.2 12H3.8L5 8Z"/><path d="M9 8V6a3 3 0 0 1 6 0v2"/>`)
	iconSkins    = onceIcon(`<path d="M8.5 4 4 7l2 3.2 2-1V20h8V9.2l2 1L20 7l-4.5-3a3.5 3.5 0 0 1-7 0Z"/>`)
	iconSettings = onceIcon(`<path d="M4 6h9M17 6h3M4 12h3M11 12h9M4 18h11M19 18h1"/><circle cx="15" cy="6" r="2"/><circle cx="9" cy="12" r="2"/><circle cx="17" cy="18" r="2"/>`)

	iconDownload = onceIcon(`<path d="M12 3v12"/><path d="m7 10 5 5 5-5"/><path d="M5 21h14"/>`)
	iconPause    = onceIcon(`<path d="M9 5v14M15 5v14"/>`)
	iconPlay     = onceIcon(`<path d="M8 5v14l11-7L8 5Z" fill="currentColor" stroke="none"/>`)
	iconClose    = onceIcon(`<path d="M6 6l12 12M18 6 6 18"/>`)
	iconTrash    = onceIcon(`<path d="M4 7h16"/><path d="M10 11v6M14 11v6"/><path d="m6 7 1 13h10l1-13"/><path d="M9 7V4h6v3"/>`)
	iconRefresh  = onceIcon(`<path d="M20 11a8 8 0 0 0-14.6-4.4L4 8"/><path d="M4 4v4h4"/><path d="M4 13a8 8 0 0 0 14.6 4.4L20 16"/><path d="M20 20v-4h-4"/>`)
	iconFiles    = onceIcon(`<path d="M14 3H6a1 1 0 0 0-1 1v16a1 1 0 0 0 1 1h12a1 1 0 0 0 1-1V8l-5-5Z"/><path d="M14 3v5h5"/><path d="M9 13h6M9 17h6"/>`)
	iconUser     = onceIcon(`<circle cx="12" cy="8" r="4"/><path d="M4 21a8 8 0 0 1 16 0"/>`)
	iconMore     = onceIcon(`<circle cx="5" cy="12" r="1.3" fill="currentColor" stroke="none"/><circle cx="12" cy="12" r="1.3" fill="currentColor" stroke="none"/><circle cx="19" cy="12" r="1.3" fill="currentColor" stroke="none"/>`)
	iconFolder   = onceIcon(`<path d="M3 7a1 1 0 0 1 1-1h5l2 2h9a1 1 0 0 1 1 1v10a1 1 0 0 1-1 1H4a1 1 0 0 1-1-1V7Z"/>`)
	iconSearch   = onceIcon(`<circle cx="11" cy="11" r="7"/><path d="m16.5 16.5 4.5 4.5"/>`)
	iconCheck    = onceIcon(`<path d="m5 12.5 4.5 4.5L19 7"/>`)
	iconAlert    = onceIcon(`<path d="M12 3 2.5 20h19L12 3Z"/><path d="M12 9v5"/><path d="M12 17h.01"/>`)
	iconInfo     = onceIcon(`<circle cx="12" cy="12" r="9"/><path d="M12 11v6"/><path d="M12 7h.01"/>`)
	iconCopy     = onceIcon(`<rect x="8" y="8" width="12" height="12" rx="2"/><path d="M16 8V5a1 1 0 0 0-1-1H5a1 1 0 0 0-1 1v10a1 1 0 0 0 1 1h3"/>`)
	iconChevron  = onceIcon(`<path d="m6 9 6 6 6-6"/>`)
	iconBack     = onceIcon(`<path d="m15 6-6 6 6 6"/>`)
	iconExternal = onceIcon(`<path d="M14 4h6v6"/><path d="M20 4 11 13"/><path d="M18 13v6a1 1 0 0 1-1 1H5a1 1 0 0 1-1-1V7a1 1 0 0 1 1-1h6"/>`)
	iconGlobe    = onceIcon(`<circle cx="12" cy="12" r="9"/><path d="M3 12h18"/><path d="M12 3a14 14 0 0 1 0 18 14 14 0 0 1 0-18Z"/>`)
	iconDatabase = onceIcon(`<ellipse cx="12" cy="5.5" rx="8" ry="3"/><path d="M4 5.5v6c0 1.7 3.6 3 8 3s8-1.3 8-3v-6"/><path d="M4 11.5v7c0 1.7 3.6 3 8 3s8-1.3 8-3v-7"/>`)
	iconShield   = onceIcon(`<path d="M12 3 4.5 6v6c0 4.5 3.1 7.7 7.5 9 4.4-1.3 7.5-4.5 7.5-9V6L12 3Z"/><path d="m9 12 2 2 4-4"/>`)
	iconMonitor  = onceIcon(`<rect x="3" y="4" width="18" height="12" rx="2"/><path d="M8 20h8M12 16v4"/>`)
	iconSparkles = onceIcon(`<path d="M12 3l1.9 5.1L19 10l-5.1 1.9L12 17l-1.9-5.1L5 10l5.1-1.9L12 3Z"/><path d="M19 15.5l.8 2.2 2.2.8-2.2.8-.8 2.2-.8-2.2-2.2-.8 2.2-.8.8-2.2Z"/>`)
	iconArrowUp  = onceIcon(`<path d="M12 19V5"/><path d="m6 11 6-6 6 6"/>`)
	iconChecks   = onceIcon(`<path d="m5 12.5 4.5 4.5L19 7"/>`)
	iconPlus     = onceIcon(`<path d="M12 5v14M5 12h14"/>`)
	iconMinus    = onceIcon(`<path d="M5 12h14"/>`)
)
