package gui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YuanZhe-99/MyGo-UI/chrome"
	L "github.com/YuanZhe-99/Nextcloud-MyGo/locales"
)

// titleRoom follows the native traffic lights on macOS, including full screen.
func titleRoom() ui.TitleBar {
	if chrome.OwnWindowButtons {
		return ui.TitleBar{}
	}
	return ui.Current().TitleBar().Get()
}

// railWidth gives the traffic lights four points of room over a folded sidebar.
func railWidth(tb ui.TitleBar) float32 { return max(railW, tb.Left+4) }

// paneTop aligns the header with the native caption within the pane's margin.
func paneTop(tb ui.TitleBar) float32 { return chrome.PaneTop(tb, paneMargin, paneHeaderH) }

// paneHeadMetrics centers the header controls relative to the pane's top.
func paneHeadMetrics(tb ui.TitleBar) (height, topPad, bottomPad float32) {
	if tb.Bottom > 0 {
		tb.Bottom -= paneTop(tb)
	}
	return chrome.TitleBarMetrics(tb, paneHeaderH, paneButton)
}

// windowButtons keeps our caption glyphs and spacing. The shared controls use
// native Snap hit testing and Window.Close, which goes through App.handleClose.
func (a *App) windowButtons(key string, onScrim bool) {
	if !chrome.OwnWindowButtons {
		return
	}
	covered := follow(a, func() bool { return !onScrim && (a.settings.open || a.addr.open || a.rename.open) })
	ui.Row().Key(key+"-buttons").AccessHidden(covered).Style(s.When(covered, s.Opacity(0)), s.Align(s.Center), s.NoShrink(true)).Children(func() {
		chrome.WindowButtons(key, a.window, onScrim,
			chrome.Caption[string]{Minimize: L.WindowMinimize(), Maximize: L.WindowMaximize(), Restore: L.WindowRestore(), Close: L.WindowClose()},
			chrome.Caption[*ui.SVG]{Minimize: winMin, Maximize: winMax, Restore: winRest, Close: winClose})
	})
}

// scrimWindowButtons keeps the caption above a sheet or dialog, following the
// visible header even when a reconnect changes screens behind the sheet.
func (a *App) scrimWindowButtons(key string, open *ui.Signal[bool]) {
	chrome.ScrimWindowButtons(key, open, a.captionPosition, a.windowButtons)
}

// captionPosition follows the visible header when the navigation layout changes.
func (a *App) captionPosition() (top, right float32) {
	a.rev.Get()
	if !a.paneIsTitleBar() {
		return (topBarH - winButtonH) / 2, paneMargin
	}
	// The pane's one-point border sits inside its margin.
	return paneMargin + 1 + (paneHeaderH-winButtonH)/2, paneMargin + 1 + 8
}
