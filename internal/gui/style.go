package gui

import (
	"runtime"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// palette is the design's colours (design/README.md, "Tokens"): MyGo's own
// light and dark themes, which follow the desktop's accent, as Kyokai and
// EasyTier MyGo use them. Views take it from pal, never from literals of
// their own.
type palette struct {
	base, pane, border, subtle, hover, tileBg, text, muted s.Color
	// accent fills primary buttons with onAccent on it; accentText is the
	// accent as words and links; tint is the accent's pale background.
	accent, onAccent, accentText, tint, tintBorder s.Color
	success, successBg                             s.Color
	warn, warnBg, warnBorder, onWarn               s.Color
	danger, dangerBg, dangerBorder                 s.Color
	scrim                                          s.Color
}

// shownPal is the palette. Theme tokens and LightDark pairs show as the
// window's appearance paints them, so nothing is made again when the
// appearance or the desktop's accent changes. A status colour as words is
// darker in the light appearance and lighter in the dark one than MyGo's,
// so that it reads at WCAG AA on the pane, the surface and its own tint.
var shownPal = palette{
	base: s.LightDark(s.Palette.Surface, s.Hex("#111113")), pane: s.Palette.Background, border: s.Palette.Border,
	subtle: s.Palette.Surface, hover: s.Palette.SurfaceHover, tileBg: s.LightDark(s.RGBA(9, 9, 11, 0.045), s.RGBA(255, 255, 255, 0.06)),
	text: s.Palette.Text, muted: s.Palette.TextMuted,
	accent: s.Palette.Accent, onAccent: s.Palette.AccentText, accentText: s.Palette.Accent,
	tint: s.Palette.Accent.Alpha(0.12), tintBorder: s.Palette.Accent.Alpha(0.35),
	success: s.LightDark(s.Hex("#15803D"), s.Hex("#4ADE80")), successBg: s.Palette.Success.Alpha(0.12),
	warn: s.LightDark(s.Hex("#B45309"), s.Hex("#FBBF24")), warnBg: s.Palette.Warning.Alpha(0.10), warnBorder: s.Palette.Warning.Alpha(0.38),
	onWarn: s.Hex("#FFFFFF"),
	danger: s.LightDark(s.Hex("#B91C1C"), s.Hex("#F87171")), dangerBg: s.Palette.Danger.Alpha(0.09), dangerBorder: s.Palette.Danger.Alpha(0.35),
	scrim: s.RGBA(0, 0, 0, 0.40),
}

// pal is the palette, each colour following the window's appearance.
func pal() *palette { return &shownPal }

// Sizes from the design (design/README.md): type, radii, and the window's
// navigation and pane, as in Kyokai and EasyTier MyGo.
const (
	fontSmall   = 12
	fontBody    = 14
	fontSection = 16
	fontTitle   = 22
	radiusCtl   = 8
	radiusCard  = 12
	radiusDlg   = 14

	sidebarW     float32 = 248 // the sidebar beside the pane
	railW        float32 = 56  // the sidebar folded to its icons
	sbTopH       float32 = 40  // the sidebar's top row: hide the sidebar and +
	sbRowH       float32 = 46  // an account's row in the sidebar
	paneMargin   float32 = 8   // around the pane, from the window's edges and the navigation
	paneHeaderH  float32 = 44  // the pane's header, which is the window's title bar
	paneButton   float32 = 28  // an icon button of the header or the navigation
	paneTitleMax float32 = 280 // the header's title, at most
	navIcon      float32 = 16  // the navigation's and the header's icons
	topBarH      float32 = 40  // the top tab bar, at least
	winButtonW   float32 = 40  // a window button the view draws on Windows and Linux
	winButtonH   float32 = 30
	winButtonGap float32 = 4
	winGlyph     float32 = 10
	sheetX       float32 = 64 // the Settings sheet from the window's sides
	sheetTop     float32 = 48 // from its top
	sheetBottom  float32 = 32 // and from its bottom

	// trafficLightDia: the macOS traffic lights are 14 points across, their
	// centre line 7 points above ui.TitleBar.Bottom.
	trafficLightDia float32 = 14
)

// paneRadius rounds the pane: 4 points on Windows and Linux, where a
// corner meeting the window's must not bulge past Windows 11's 8, and 14
// on macOS, whose window corners are larger (as Kyokai).
var paneRadius = paneCorner(runtime.GOOS)

// paneCorner is paneRadius for a system.
func paneCorner(goos string) float32 {
	if goos == "darwin" {
		return 14
	}
	return 4
}

// The pane's and the sheet's shadows over the window.
var (
	paneShadow  = s.BoxShadow{Y: 1, Blur: 4, Color: s.RGBA(16, 24, 40, 0.08)}
	sheetShadow = s.BoxShadow{Y: 20, Blur: 60, Color: s.RGBA(0, 0, 0, 0.3)}
)

// Icons: Lucide line drawings (ISC) on a 24-point grid, drawn in the text
// colour, as in EasyTier MyGo.
func svg(body string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">` + body + `</svg>`))
}

const shieldPath = `<path d="M20 13c0 5-3.5 7.5-7.66 8.95a1 1 0 0 1-.67-.01C7.5 20.5 4 18 4 13V6a1 1 0 0 1 1-1c2 0 4.5-1.2 6.24-2.72a1.17 1.17 0 0 1 1.52 0C14.51 3.81 17 5 19 5a1 1 0 0 1 1 1z"/>`

var (
	icHome       = svg(`<path d="M15 21v-8a1 1 0 0 0-1-1h-4a1 1 0 0 0-1 1v8"/><path d="M3 10a2 2 0 0 1 .709-1.528l7-5.999a2 2 0 0 1 2.582 0l7 5.999A2 2 0 0 1 21 10v9a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/>`)
	icFolder     = svg(`<path d="M20 20a2 2 0 0 0 2-2V8a2 2 0 0 0-2-2h-7.9a2 2 0 0 1-1.69-.9L9.6 3.9A2 2 0 0 0 7.93 3H4a2 2 0 0 0-2 2v13a2 2 0 0 0 2 2Z"/>`)
	icFolderOpen = svg(`<path d="m6 14 1.5-2.9A2 2 0 0 1 9.24 10H20a2 2 0 0 1 1.94 2.5l-1.54 6a2 2 0 0 1-1.95 1.5H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h3.9a2 2 0 0 1 1.69.9l.81 1.2a2 2 0 0 0 1.67.9H18a2 2 0 0 1 2 2v2"/>`)
	icGlobe      = svg(`<circle cx="12" cy="12" r="10"/><path d="M12 2a14.5 14.5 0 0 0 0 20 14.5 14.5 0 0 0 0-20"/><path d="M2 12h20"/>`)
	icGear       = svg(`<path d="M12.22 2h-.44a2 2 0 0 0-2 2v.18a2 2 0 0 1-1 1.73l-.43.25a2 2 0 0 1-2 0l-.15-.08a2 2 0 0 0-2.73.73l-.22.38a2 2 0 0 0 .73 2.73l.15.1a2 2 0 0 1 1 1.72v.51a2 2 0 0 1-1 1.74l-.15.09a2 2 0 0 0-.73 2.73l.22.38a2 2 0 0 0 2.73.73l.15-.08a2 2 0 0 1 2 0l.43.25a2 2 0 0 1 1 1.73V20a2 2 0 0 0 2 2h.44a2 2 0 0 0 2-2v-.18a2 2 0 0 1 1-1.73l.43-.25a2 2 0 0 1 2 0l.15.08a2 2 0 0 0 2.73-.73l.22-.39a2 2 0 0 0-.73-2.73l-.15-.08a2 2 0 0 1-1-1.74v-.5a2 2 0 0 1 1-1.74l.15-.09a2 2 0 0 0 .73-2.73l-.22-.38a2 2 0 0 0-2.73-.73l-.15.08a2 2 0 0 1-2 0l-.43-.25a2 2 0 0 1-1-1.73V4a2 2 0 0 0-2-2z"/><circle cx="12" cy="12" r="3"/>`)
	icPause      = svg(`<rect x="14" y="4" width="4" height="16" rx="1"/><rect x="6" y="4" width="4" height="16" rx="1"/>`)
	icPlay       = svg(`<polygon points="6 3 20 12 6 21 6 3"/>`)
	icRefresh    = svg(`<path d="M3 12a9 9 0 0 1 9-9 9.75 9.75 0 0 1 6.74 2.74L21 8"/><path d="M21 3v5h-5"/><path d="M21 12a9 9 0 0 1-9 9 9.75 9.75 0 0 1-6.74-2.74L3 16"/><path d="M8 16H3v5"/>`)
	icPlus       = svg(`<path d="M5 12h14"/><path d="M12 5v14"/>`)
	icCloud      = svg(`<path d="M17.5 19H9a7 7 0 1 1 6.71-9h1.79a4.5 4.5 0 1 1 0 9Z"/>`)
	icCloudUp    = svg(`<path d="M12 13v8"/><path d="M4 14.9A7 7 0 1 1 15.71 8h1.79a4.5 4.5 0 0 1 2.5 8.24"/><path d="m8 17 4-4 4 4"/>`)
	icCloudOff   = svg(`<path d="m2 2 20 20"/><path d="M5.782 5.782A7 7 0 0 0 9 19h8.5a4.5 4.5 0 0 0 1.307-.193"/><path d="M21.532 16.5A4.5 4.5 0 0 0 17.5 10h-1.79A7.008 7.008 0 0 0 10 5.07"/>`)
	icCheck      = svg(`<path d="M20 6 9 17l-5-5"/>`)
	icCheckRound = svg(`<circle cx="12" cy="12" r="10"/><path d="m9 12 2 2 4-4"/>`)
	icShield     = svg(shieldPath)
	icShieldOK   = svg(shieldPath + `<path d="m9 12 2 2 4-4"/>`)
	icShieldWarn = svg(shieldPath + `<path d="M12 8v4"/><path d="M12 16h.01"/>`)
	icBlock      = svg(`<circle cx="12" cy="12" r="10"/><path d="m4.9 4.9 14.2 14.2"/>`)
	icClock      = svg(`<circle cx="12" cy="12" r="10"/><path d="M12 6v6l4 2"/>`)
	icWarn       = svg(`<path d="m21.73 18-8-14a2 2 0 0 0-3.48 0l-8 14A2 2 0 0 0 4 21h16a2 2 0 0 0 1.73-3"/><path d="M12 9v4"/><path d="M12 17h.01"/>`)
	icLock       = svg(`<rect width="18" height="11" x="3" y="11" rx="2" ry="2"/><path d="M7 11V7a5 5 0 0 1 10 0v4"/>`)
	icKey        = svg(`<path d="M2.586 17.414A2 2 0 0 0 2 18.828V21a1 1 0 0 0 1 1h3a1 1 0 0 0 1-1v-1a1 1 0 0 1 1-1h1a1 1 0 0 0 1-1v-1a1 1 0 0 1 1-1h.172a2 2 0 0 0 1.414-.586l.814-.814a6.5 6.5 0 1 0-4-4z"/><circle cx="16.5" cy="7.5" r=".5" fill="currentColor"/>`)
	icFile       = svg(`<path d="M15 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V7Z"/><path d="M14 2v4a2 2 0 0 0 2 2h4"/>`)
	icFiles      = svg(`<path d="M20 7h-3a2 2 0 0 1-2-2V2"/><path d="M9 18a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h7l4 4v10a2 2 0 0 1-2 2Z"/><path d="M3 7.6v12.8A1.6 1.6 0 0 0 4.6 22h9.8"/>`)
	icUp         = svg(`<path d="m5 12 7-7 7 7"/><path d="M12 19V5"/>`)
	icDown       = svg(`<path d="M12 5v14"/><path d="m19 12-7 7-7-7"/>`)
	icSwitch     = svg(`<path d="m16 3 4 4-4 4"/><path d="M20 7H4"/><path d="m8 21-4-4 4-4"/><path d="M4 17h16"/>`)
	icPencil     = svg(`<path d="M21.174 6.812a1 1 0 0 0-3.986-3.987L3.842 16.174a2 2 0 0 0-.5.83l-1.321 4.352a.5.5 0 0 0 .623.622l4.353-1.32a2 2 0 0 0 .83-.497z"/>`)
	icTrash      = svg(`<path d="M3 6h18"/><path d="M19 6v14c0 1-1 2-2 2H7c-1 0-2-1-2-2V6"/><path d="M8 6V4c0-1 1-2 2-2h4c1 0 2 1 2 2v2"/>`)
	icPower      = svg(`<path d="M12 2v10"/><path d="M18.4 6.6a9 9 0 1 1-12.77.04"/>`)
	icTray       = svg(`<rect x="2" y="4" width="20" height="16" rx="2"/><path d="M10 4v4"/><path d="M2 8h20"/><path d="M6 4v4"/>`)
	icWinX       = svg(`<path d="M18 6 6 18"/><path d="m6 6 12 12"/>`)
	icBell       = svg(`<path d="M10.268 21a2 2 0 0 0 3.464 0"/><path d="M3.262 15.326A1 1 0 0 0 4 17h16a1 1 0 0 0 .74-1.673C19.41 13.956 18 12.499 18 8A6 6 0 0 0 6 8c0 4.499-1.411 5.956-2.738 7.326"/>`)
	icDownload   = svg(`<path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><path d="m7 10 5 5 5-5"/><path d="M12 15V3"/>`)
	icScale      = svg(`<path d="m16 16 3-8 3 8c-.87.65-1.92 1-3 1s-2.13-.35-3-1Z"/><path d="m2 16 3-8 3 8c-.87.65-1.92 1-3 1s-2.13-.35-3-1Z"/><path d="M7 21h10"/><path d="M12 3v18"/><path d="M3 7h2c2 0 5-1 7-2 2 1 5 2 7 2h2"/>`)
	icSearch     = svg(`<circle cx="11" cy="11" r="8"/><path d="m21 21-4.3-4.3"/>`)
	icMore       = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="currentColor"><circle cx="5" cy="12" r="1.75"/><circle cx="12" cy="12" r="1.75"/><circle cx="19" cy="12" r="1.75"/></svg>`))
	icClose      = svg(`<path d="M18 6 6 18"/><path d="m6 6 12 12"/>`)
	icChevron    = svg(`<path d="m6 9 6 6 6-6"/>`)
	icRight      = svg(`<path d="m9 18 6-6-6-6"/>`)
	icArrowRight = svg(`<path d="M5 12h14"/><path d="m12 5 7 7-7 7"/>`)
	icMonitor    = svg(`<rect width="20" height="14" x="2" y="3" rx="2"/><path d="M8 21h8"/><path d="M12 17v4"/>`)
	icExternal   = svg(`<path d="M15 3h6v6"/><path d="M10 14 21 3"/><path d="M18 13v6a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h6"/>`)
	icLanguage   = svg(`<path d="m5 8 6 6"/><path d="m4 14 6-6 2-3"/><path d="M2 5h12"/><path d="M7 2h1"/><path d="m22 22-5-10-5 10"/><path d="M14 18h6"/>`)
	icContrast   = svg(`<circle cx="12" cy="12" r="9"/><path d="M12 3a9 9 0 0 1 0 18z" fill="currentColor"/>`)
	icSun        = svg(`<circle cx="12" cy="12" r="4"/><path d="M12 2v2"/><path d="M12 20v2"/><path d="m4.93 4.93 1.41 1.41"/><path d="m17.66 17.66 1.41 1.41"/><path d="M2 12h2"/><path d="M20 12h2"/><path d="m6.34 17.66-1.41 1.41"/><path d="m19.07 4.93-1.41 1.41"/>`)
	icMoon       = svg(`<path d="M12 3a6 6 0 0 0 9 9 9 9 0 1 1-9-9Z"/>`)
	icLayout     = svg(`<rect width="18" height="18" x="3" y="3" rx="2"/><path d="M3 9h18"/>`)
	icDock       = svg(`<rect width="18" height="18" x="3" y="3" rx="2"/><path d="M3 15h18"/>`)
	icSidebar    = svg(`<rect width="18" height="18" x="3" y="3" rx="2"/><path d="M9 3v18"/>`)
	icInfo       = svg(`<circle cx="12" cy="12" r="10"/><path d="M12 16v-4"/><path d="M12 8h.01"/>`)
	icLog        = svg(`<path d="M15 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V7Z"/><path d="M14 2v4a2 2 0 0 0 2 2h4"/><path d="M10 9H8"/><path d="M16 13H8"/><path d="M16 17H8"/>`)
	icArchive    = svg(`<rect width="20" height="5" x="2" y="3" rx="1"/><path d="M4 8v11a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8"/><path d="M10 12h4"/>`)
	icDrive      = svg(`<path d="M22 12H2"/><path d="M5.45 5.11 2 12v6a2 2 0 0 0 2 2h16a2 2 0 0 0 2-2v-6l-3.45-6.89A2 2 0 0 0 16.76 4H7.24a2 2 0 0 0-1.79 1.11z"/><path d="M6 16h.01"/><path d="M10 16h.01"/>`)
	icWifi       = svg(`<path d="M12 20h.01"/><path d="M2 8.82a15 15 0 0 1 20 0"/><path d="M5 12.859a10 10 0 0 1 14 0"/><path d="M8.5 16.429a5 5 0 0 1 7 0"/>`)
	icUser       = svg(`<path d="M19 21v-2a4 4 0 0 0-4-4H9a4 4 0 0 0-4 4v2"/><circle cx="12" cy="7" r="4"/>`)
	icCode       = svg(`<path d="m16 18 6-6-6-6"/><path d="m8 6-6 6 6 6"/>`)
	icCopy       = svg(`<rect width="14" height="14" x="8" y="8" rx="2"/><path d="M4 16c-1.1 0-2-.9-2-2V4c0-1.1.9-2 2-2h10c1.1 0 2 .9 2 2"/>`)

	// The mark: a placeholder for the Nextcloud icon (design/README.md),
	// three rings drawn in white on Nextcloud's blue.
	icMark = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 16" fill="none" stroke="currentColor" stroke-width="3"><circle cx="5" cy="8" r="3.5"/><circle cx="16" cy="8" r="5.5"/><circle cx="27" cy="8" r="3.5"/></svg>`))

	// Windows 11's caption glyphs, 10 points with lines of one.
	winMin   = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><path d="M0 5.5h10" stroke="currentColor"/></svg>`))
	winMax   = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><rect x="0.5" y="0.5" width="9" height="9" rx="1.5" fill="none" stroke="currentColor"/></svg>`))
	winRest  = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10" fill="none" stroke="currentColor"><rect x="0.5" y="2.5" width="7" height="7" rx="1.2"/><path d="M2.5 2.5V1.8A1.3 1.3 0 0 1 3.8 0.5h4.4a1.3 1.3 0 0 1 1.3 1.3v4.4a1.3 1.3 0 0 1-1.3 1.3H7.5"/></svg>`))
	winClose = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><path d="M0.5 0.5l9 9M9.5 0.5l-9 9" stroke="currentColor"/></svg>`))
)

// brand is Nextcloud's blue, which only the mark uses.
var brand = s.Hex("#0082C9")

// mark is the app's mark on Nextcloud's blue, size points square.
func mark(size float32) {
	tile(icMark, size, brand, s.Hex("#FFFFFF"), 0.72)
}

// tile is an icon on a square tile, as Settings' rows start; the icon is
// scale of the tile.
func tile(icon *ui.SVG, size float32, bg, fg s.Color, scale ...float32) {
	k := float32(0.57)
	if len(scale) > 0 {
		k = scale[0]
	}
	ui.Box().Style(s.Width(size), s.Height(size), s.NoShrink(true), s.Radius(size*0.28), s.Background(bg), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		ui.Icon(icon).Style(s.Width(size*k), s.Height(size*k), s.TextColor(fg))
	})
}

// roundTile is an icon on a round face, as a folder's or an address's row
// starts (EasyTier MyGo's avatars); a dot on its corner when col is set.
func roundTile(icon *ui.SVG, size float32, bg, fg s.Color, dotCol s.Color) {
	p := pal()
	ui.Box().Style(s.Width(size), s.Height(size), s.NoShrink(true), s.Radius(size/2), s.Background(bg), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		ui.Icon(icon).Style(s.Width(size/2), s.Height(size/2), s.TextColor(fg))
		if dotCol.IsSet() {
			ui.Box().Style(s.Position(s.Absolute), s.Right(-2), s.Bottom(-2), s.Width(10), s.Height(10), s.Radius(5), s.Background(dotCol), s.BorderWidth(2), s.BorderColor(p.pane))
		}
	})
}

// dot is a status dot; hollow for a state that waits on something
// outside the app (signing in).
func dot(col s.Color, hollow bool) {
	look := s.Background(col)
	if hollow {
		look = s.Of(s.BorderWidth(2), s.BorderColor(col))
	}
	ui.Box().Style(s.Width(8), s.Height(8), s.NoShrink(true), s.Radius(4), look)
}

// pill is a short label in a capsule.
func pill(text string, bg, fg s.Color) {
	ui.Box().Style(s.Padding(1, 8), s.Radius(999), s.Background(bg), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		ui.Text(text).Style(s.FontSize(fontSmall), s.FontWeight(600), s.TextColor(fg), s.NoWrap(true))
	})
}

// statusPill is a state as the pane's header shows it: a dot and the word
// in its colour, on the colour's tint (EasyTier MyGo's status badge).
func statusPill(word string, col s.Color) {
	ui.Row().Style(s.Height(24), s.Padding(0, 10), s.Gap(6), s.Radius(999), s.Align(s.Center), s.NoShrink(true), s.Background(col.Alpha(0.12))).Role(ui.RoleStatus).Children(func() {
		ui.Box().Style(s.Width(8), s.Height(8), s.Radius(4), s.Background(col))
		ui.Text(word).Style(s.FontSize(fontSmall), s.FontWeight(s.Bold), s.TextColor(col), s.NoWrap(true))
	})
}

// stateChip is a state at a row's end: a capsule with a light (or the
// loading indicator while it moves) and a neutral word over a detail, as
// EasyTier MyGo's path chip.
func stateChip(word, detail string, col s.Color, hollow, active bool) {
	p := pal()
	ui.Row().Style(s.Padding(4, 12, 4, 10), s.Gap(8), s.Radius(999), s.BorderWidth(1), s.BorderColor(p.border), s.Background(p.pane), s.MinWidth(132), s.NoShrink(true), s.Align(s.Center)).Children(func() {
		if active {
			ui.Spinner().Label(word).Style(s.Width(11), s.Height(11), s.TextColor(col))
		} else {
			dot(col, hollow)
		}
		ui.Column().Style(s.MinWidth(0)).Children(func() {
			ui.Text(word).Style(s.FontSize(fontSmall), s.TextColor(p.muted), s.NoWrap(true))
			if detail != "" {
				ui.Text(detail).Style(s.FontSize(fontSmall), s.FontWeight(s.Bold), s.TextColor(col), s.NoWrap(true), s.FontFeatures("tnum"))
			}
		})
	})
}

// buttonShape sizes a button: an icon alone is a 32-point square, so the
// icon sits optically centred; a label gets its padding.
func buttonShape(label string, icon *ui.SVG) s.Attr {
	if label == "" && icon != nil {
		return s.Of(s.Width(32), s.Height(32), s.NoShrink(true))
	}
	return s.Of(s.Height(32), s.Padding(0, 14), s.NoShrink(true))
}

// buttonFace is what a button shows: its icon alone, or the icon and the
// label in fg.
func buttonFace(label string, icon *ui.SVG, fg s.Color, weight s.Weight) {
	if label == "" && icon != nil {
		ui.Icon(icon).Style(s.Width(16), s.Height(16), s.TextColor(fg))
		return
	}
	ui.Row().Style(s.Gap(7), s.Align(s.Center)).Children(func() {
		if icon != nil {
			ui.Icon(icon).Style(s.Width(15), s.Height(15), s.TextColor(fg))
		}
		ui.Text(label).Style(s.FontWeight(weight), s.TextColor(fg), s.NoWrap(true))
	})
}

// button is the design's secondary button: the surface with a border.
// Returns: the button; OnClick acts on a click.
func button(key, label string, icon *ui.SVG) ui.Element {
	p := pal()
	return ui.ButtonBase().Key(key).Label(label).Style(buttonShape(label, icon), s.Radius(radiusCtl), s.BorderWidth(1), s.BorderColor(p.border),
		s.Background(p.subtle), s.Hover(s.Background(p.hover)), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		buttonFace(label, icon, p.text, s.Regular)
	})
}

// primary is the design's primary button, filled with the accent.
func primary(key, label string, icon *ui.SVG) ui.Element {
	p := pal()
	return filled(key, label, icon, p.accent, p.onAccent)
}

// filled is a button filled with bg, its label in fg (the accent's
// primary). A disabled one is dimmed by MyGo.
func filled(key, label string, icon *ui.SVG, bg, fg s.Color) ui.Element {
	return ui.ButtonBase().Key(key).Label(label).Style(buttonShape(label, icon), s.Radius(radiusCtl), s.Background(bg),
		s.Hover(s.Opacity(0.9)), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		buttonFace(label, icon, fg, s.Semibold)
	})
}

// dangerButton is a button whose words and border are in the danger
// colour, for what cannot be undone.
func dangerButton(key, label string, icon *ui.SVG) ui.Element {
	p := pal()
	return ui.ButtonBase().Key(key).Label(label).Style(buttonShape(label, icon), s.Radius(radiusCtl), s.BorderWidth(1), s.BorderColor(p.dangerBorder),
		s.Background(p.pane), s.Hover(s.Background(p.dangerBg)), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		buttonFace(label, icon, p.danger, s.Semibold)
	})
}

// iconButton is a borderless icon button of the navigation or a row, named
// for assistive technology by its tooltip; active marks what it leads to
// while that shows.
func iconButton(key string, icon *ui.SVG, label string, active bool) ui.Element {
	p := pal()
	look := s.Hover(s.Background(p.hover))
	fg := p.muted
	if active {
		look, fg = s.Background(p.hover), p.text
	}
	return ui.ButtonBase().Key(key).Label(label).Tooltip(label).Group().
		Style(s.Width(paneButton), s.Height(paneButton), s.Radius(6), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true), look).
		Children(func() {
			ui.Icon(icon).Style(s.Width(navIcon), s.Height(navIcon), s.TextColor(fg), s.GroupHover(s.TextColor(p.text)))
		})
}

// link is words in the accent that act as a button.
func link(key, label string) ui.Element {
	return ui.ButtonBase().Key(key).Label(label).Group().Children(func() {
		ui.Text(label).Style(s.FontSize(13), s.TextColor(pal().accentText), s.GroupHover(s.Underline(true)))
	})
}

// card is a panel on the surface colour, with a border.
func card() ui.Element {
	p := pal()
	return ui.Column().Style(s.Background(p.subtle), s.BorderWidth(1), s.BorderColor(p.border), s.Radius(radiusCard), s.MinWidth(0))
}

// cardRow is a card whose content runs across.
func cardRow() ui.Element {
	p := pal()
	return ui.Row().Style(s.Background(p.subtle), s.BorderWidth(1), s.BorderColor(p.border), s.Radius(radiusCard), s.MinWidth(0))
}

// listBox is a rounded list of rows on the pane, separated by hairlines
// (listRule).
func listBox() ui.Element {
	p := pal()
	return ui.Column().Style(s.Width(s.Fill), s.Background(p.pane), s.BorderWidth(1), s.BorderColor(p.border), s.Radius(radiusCard), s.Overflow(s.Clip))
}

// listRule is the hairline above a row of a list that is not its first.
func listRule(first bool) s.Attr {
	if first {
		return s.Of()
	}
	return s.Of(s.BorderWidth(1, 0, 0, 0), s.BorderColor(pal().border))
}

// sectionTitle is a section's heading on a page, with a count beside it
// when count is not empty.
func sectionTitle(text string, count ...string) {
	ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
		ui.Text(text).Style(s.FontSize(fontSection), s.FontWeight(s.Bold)).Level(2)
		for _, c := range count {
			muted(c, 13).Style(s.FontWeight(600))
		}
	})
}

// muted is secondary text.
func muted(text string, size float32) ui.Element {
	return ui.Text(text).Style(s.FontSize(size), s.TextColor(pal().muted))
}
