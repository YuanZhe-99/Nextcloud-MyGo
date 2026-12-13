package gui

import (
	"runtime"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	L "github.com/YuanZhe-99/Nextcloud-MyGo/locales"
)

// ownWindowButtons tells whether the view draws the window's buttons
// (windowButtons): on Windows, where the system's would sit on the window's
// corner rather than on the pane, and on Linux, where the desktop's would
// cover the pane's own controls. macOS keeps its traffic lights.
var ownWindowButtons = runtime.GOOS == "windows" || runtime.GOOS == "linux"

// titleBarOptions hides the system title bar: the navigation and the pane
// take its place (doc/en-us/gui.md, "Window"), as in Kyokai and EasyTier
// MyGo. On macOS TitleBarHiddenInset gives the window an empty unified
// toolbar, so AppKit puts the traffic lights at the system's inset and
// rounds the window to match; the view lines its controls up with them
// (titleBarMetrics). On Windows and Linux the view draws minimize,
// maximize and close itself. The window keeps its resizing edges, shadow
// and corners, and its material shows around the pane.
// Inputs: o, the window's other options. Returns: o with those set.
func titleBarOptions(o mygo.WindowOptions) mygo.WindowOptions {
	o.TitleBarStyle = mygo.TitleBarHiddenInset
	o.HideWindowButtons = ownWindowButtons
	o.Vibrancy = windowMaterial()
	return o
}

// windowMaterial is the material behind the navigation and around the
// pane: Mica on Windows 11, the sidebar's on macOS, none on Linux (the view
// then paints the palette's base itself).
func windowMaterial() mygo.Vibrancy {
	switch runtime.GOOS {
	case "windows":
		return mygo.VibrancyMica
	case "darwin":
		return mygo.VibrancySidebar
	}
	return mygo.VibrancyNone
}

// titleRoom is the room the system's window buttons take over the view:
// the traffic lights' on macOS, none in full screen and none on Windows
// and Linux, where the view draws its own.
// Notes: read inside a binding or a dynamic scope, which then follows it.
func titleRoom() ui.TitleBar {
	if ownWindowButtons {
		return ui.TitleBar{}
	}
	return ui.Current().TitleBar().Get()
}

// titleBarMetrics sizes a bar whose controls share the traffic lights' row.
// Inputs: tb, the title bar's room measured from the bar's top; baseH, the
// bar's own height; controlH, the height of its controls.
// Returns: the bar's height and its top and bottom padding, which centre
// controlH-high controls on the lights' centre line.
// Notes: the centre line is tb.Bottom − 7. tb.Height is never used: on
// macOS 26 and 27 a hidden-inset title bar reports the toolbar's safe area
// in it too (EasyTier MyGo's finding). Without traffic lights the controls
// are centred in baseH.
func titleBarMetrics(tb ui.TitleBar, baseH, controlH float32) (height, topPad, bottomPad float32) {
	if tb.Bottom <= 0 {
		pad := max((baseH-controlH)/2, 0)
		return baseH, pad, pad
	}
	centre := tb.Bottom - trafficLightDia/2
	topPad = max(centre-controlH/2, 4)
	height = max(baseH, topPad+controlH+4)
	return height, topPad, height - topPad - controlH
}

// railWidth is the width of the sidebar folded to its icons: railW, or on
// macOS the traffic lights' room and 4 points more, so the lights sit over
// the rail.
func railWidth(tb ui.TitleBar) float32 {
	if tb.Left > 0 {
		return max(railW, tb.Left+4)
	}
	return railW
}

// paneTop is the room above the pane when its header shares the traffic
// lights' row: paneMargin, or on macOS less, so that the header's centre
// meets the lights' centre line.
func paneTop(tb ui.TitleBar) float32 {
	if tb.Bottom <= 0 {
		return paneMargin
	}
	return min(max(tb.Bottom-trafficLightDia/2-paneHeaderH/2, 0), paneMargin)
}

// paneHeadMetrics sizes the pane's header (titleBarMetrics) when it shares
// the traffic lights' row, its top paneTop under the window's.
func paneHeadMetrics(tb ui.TitleBar) (height, topPad, bottomPad float32) {
	if tb.Bottom > 0 {
		tb.Bottom -= paneTop(tb)
	}
	return titleBarMetrics(tb, paneHeaderH, paneButton)
}

// windowButtons are the window's minimize, maximize or restore, and close
// on Windows and Linux (ownWindowButtons), after a separator at the end of
// the pane's header or of the top tab bar. Over a sheet or a dialog they
// stay in place, light on the dimming (onScrim; scrimWindowButtons).
// Maximize brings Windows 11's snap layouts; close is the window's own
// close, which handleClose decides. The window is nil in the view tests.
func (a *App) windowButtons(key string, onScrim bool) {
	if !ownWindowButtons {
		return
	}
	p := pal()
	win := a.window
	maximized := ui.NewSignal(win != nil && win.IsMaximized())
	if win != nil {
		ui.Watch(ui.Current().Size().Get, func(_, _ ui.Size) {
			if m := win.IsMaximized(); maximized.Peek() != m {
				maximized.Set(m)
			}
		})
	}
	button := func(name string, glyph *ui.SVG, label string, onClick func()) ui.Element {
		fg, hover, hoverFg := p.text, p.hover, p.text
		if onScrim {
			fg, hover, hoverFg = s.Hex("#F4F4F5"), s.RGBA(255, 255, 255, 0.14), s.Hex("#F4F4F5")
		}
		if name == "close" {
			hover, hoverFg = s.Hex("#C42B1C"), s.Hex("#FFFFFF")
		}
		return ui.ButtonBase().Key(key+"-"+name).Group().Label(label).Tooltip(label).
			Style(s.Width(winButtonW), s.Height(winButtonH), s.Radius(6), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true), s.Hover(s.Background(hover))).
			Children(func() {
				ui.Icon(glyph).Style(s.Width(winGlyph), s.Height(winGlyph), s.TextColor(fg), s.GroupHover(s.TextColor(hoverFg)))
			}).OnClick(onClick)
	}
	if !onScrim {
		ui.Box().Style(s.Width(1), s.Height(18), s.NoShrink(true), s.Margin(0, 6), s.Background(p.border))
	}
	toggle := func() {
		switch {
		case win == nil:
		case win.IsMaximized():
			win.Unmaximize()
			maximized.Set(false)
		default:
			win.Maximize()
			maximized.Set(true)
		}
	}
	// Their own row keeps the same spacing in the header, the tab bar and
	// over the dimming, so the light copy covers the buttons exactly.
	ui.Row().Key(key+"-buttons").Style(s.Gap(winButtonGap), s.Align(s.Center), s.NoShrink(true)).Children(func() {
		button("min", winMin, L.WindowMinimize(), func() {
			if win != nil {
				win.Minimize()
			}
		})
		ui.Show(maximized, func() {
			button("max", winRest, L.WindowRestore(), toggle).MaximizeButton()
		}, func() {
			button("max", winMax, L.WindowMaximize(), toggle).MaximizeButton()
		})
		button("close", winClose, L.WindowClose(), func() {
			if win != nil {
				win.Close()
			}
		})
	})
}

// scrimWindowButtons keeps the window's buttons where they are while a
// sheet or a dialog dims the window: drawn over it, light, in the place of
// those of the pane's header or the top tab bar.
func (a *App) scrimWindowButtons(key string) {
	if !ownWindowButtons {
		return
	}
	ui.Overlay(func() {
		ui.Row().Key(key).Style(s.Position(s.Absolute), s.Top(a.winButtonsTop()), s.Right(a.winButtonsRight())).Children(func() {
			a.windowButtons(key, true)
		})
	})
}

// winButtonsTop is the top of the window's buttons: centred in the pane's
// header, or in the top tab bar.
func (a *App) winButtonsTop() float32 {
	if a.prefs.NavLayout == navTabs {
		return (topBarH - winButtonH) / 2
	}
	return paneMargin + (paneHeaderH-winButtonH)/2
}

// winButtonsRight is the window buttons' distance from the window's right
// edge: the pane's margin, its border and the header's padding, or the top
// tab bar's padding.
func (a *App) winButtonsRight() float32 {
	if a.prefs.NavLayout == navTabs {
		return paneMargin
	}
	return paneMargin + 1 + 8
}
