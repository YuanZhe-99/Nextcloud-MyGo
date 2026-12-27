package gui

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"

	"github.com/YuanZhe-99/Nextcloud-MyGo/internal/syncd"
	L "github.com/YuanZhe-99/Nextcloud-MyGo/locales"
)

func decodePNG(t *testing.T, data []byte) *image.NRGBA {
	t.Helper()
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("decode tray PNG: %v", err)
	}
	b := img.Bounds()
	out := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			out.SetNRGBA(x-b.Min.X, y-b.Min.Y, color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA))
		}
	}
	return out
}

func countSolidPixels(img *image.NRGBA) int {
	n := 0
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if img.NRGBAAt(x, y).A == 255 {
				n++
			}
		}
	}
	return n
}

func hasPixelMatching(img *image.NRGBA, pred func(color.NRGBA) bool) bool {
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := img.NRGBAAt(x, y)
			if c.A >= 200 && pred(c) {
				return true
			}
		}
	}
	return false
}

func isGreenPixel(c color.NRGBA) bool { return int(c.G) > int(c.R)+40 && int(c.G) > int(c.B)+40 }
func isAmberPixel(c color.NRGBA) bool { return int(c.R) > 180 && int(c.G) > 90 && int(c.B) < 60 }
func isBluePixel(c color.NRGBA) bool  { return int(c.B) > int(c.R)+40 && int(c.B) > 140 }

// TestTrayIconMatrix checks all 6 (logo color × badge color) combinations
// across light/dark bars, macOS/Windows canvases, all sync states, syncing
// spinner rotation, solid stroke opacity and INV-15 (unknown/offline/finished
// never show green).
func TestTrayIconMatrix(t *testing.T) {
	styles := []string{TrayIconAuto, TrayIconWhite, TrayIconColor}
	badges := []string{TrayBadgeColor, TrayBadgeFollow}
	for _, wide := range []bool{false, true} {
		wantW, wantH := 64, 64
		if wide {
			wantW, wantH = 80, 64
		}
		for _, dark := range []bool{false, true} {
			for _, style := range styles {
				for _, badge := range badges {
					spec := trayIconSpec{style: style, badge: badge, dark: dark, wide: wide}
					set := buildTrayIconSet(spec)
					wantTemplate := style == TrayIconAuto && badge == TrayBadgeFollow
					if set.template != wantTemplate {
						t.Fatalf("%+v: template = %v, want %v", spec, set.template, wantTemplate)
					}

					// Every static state decodes to the expected dimensions and
					// renders crisp solid strokes (regression guard against the
					// washed-out placeholder tent falloff).
					okImg := decodePNG(t, set.image(overallUpToDate, 0))
					if okImg.Bounds().Dx() != wantW || okImg.Bounds().Dy() != wantH {
						t.Fatalf("%+v: size = %v, want %dx%d", spec, okImg.Bounds(), wantW, wantH)
					}
					if solid := countSolidPixels(okImg); solid < 400 {
						t.Fatalf("%+v: only %d fully opaque pixels; strokes are too faint", spec, solid)
					}

					// Distinct states produce distinct PNGs.
					sync0 := set.image(overallSyncing, 0)
					warnPNG := set.image(overallNeedsYou, 0)
					pausedPNG := set.image(overallPaused, 0)
					offlinePNG := set.image(overallOffline, 0)
					unknownPNG := set.image(overallUnknown, 0)
					finishedPNG := set.image(overallFinished, 0)
					if !bytes.Equal(offlinePNG, unknownPNG) {
						t.Fatalf("%+v: offline and unknown icons differ", spec)
					}
					unique := [][]byte{set.image(overallUpToDate, 0), sync0, warnPNG, pausedPNG, offlinePNG, finishedPNG}
					for i := range unique {
						for j := i + 1; j < len(unique); j++ {
							if bytes.Equal(unique[i], unique[j]) {
								t.Fatalf("%+v: state images %d and %d are identical", spec, i, j)
							}
						}
					}

					// Every syncing animation frame differs from every other frame.
					for i := range traySyncFrames {
						for j := i + 1; j < traySyncFrames; j++ {
							if bytes.Equal(set.image(overallSyncing, i), set.image(overallSyncing, j)) {
								t.Fatalf("%+v: sync frames %d and %d are identical", spec, i, j)
							}
						}
					}

					// INV-15: unknown, offline and non-fullSync finished never show green.
					for name, data := range map[string][]byte{"offline": offlinePNG, "unknown": unknownPNG, "finished": finishedPNG} {
						if hasPixelMatching(decodePNG(t, data), isGreenPixel) {
							t.Fatalf("%+v: %s icon shows green pixels", spec, name)
						}
					}

					// Badge color mode assertions.
					warnImg := decodePNG(t, warnPNG)
					syncImg := decodePNG(t, sync0)
					if badge == TrayBadgeColor {
						if !hasPixelMatching(okImg, isGreenPixel) {
							t.Fatalf("%+v: colored OK badge has no green pixels", spec)
						}
						if !hasPixelMatching(warnImg, isAmberPixel) {
							t.Fatalf("%+v: colored warning badge has no amber pixels", spec)
						}
						if !hasPixelMatching(syncImg, isBluePixel) {
							t.Fatalf("%+v: colored syncing badge has no blue pixels", spec)
						}
					} else {
						if hasPixelMatching(okImg, isGreenPixel) || hasPixelMatching(warnImg, isAmberPixel) {
							t.Fatalf("%+v: follow-icon mode still painted colored status pixels", spec)
						}
						// Pure white and template monochrome keep exact RGB across all opaque pixels.
						if style == TrayIconWhite || style == TrayIconAuto {
							wantRGB := uint8(0)
							if style == TrayIconWhite {
								wantRGB = 255
							}
							b := okImg.Bounds()
							for y := b.Min.Y; y < b.Max.Y; y++ {
								for x := b.Min.X; x < b.Max.X; x++ {
									c := okImg.NRGBAAt(x, y)
									if c.A > 0 && (c.R != wantRGB || c.G != wantRGB || c.B != wantRGB) {
										t.Fatalf("%+v: pixel (%d,%d) = %+v, want monochrome RGB %d", spec, x, y, c, wantRGB)
									}
								}
							}
						}
					}
				}
			}
		}
	}

	// Independence check: changing logo color does not strip colored badge;
	// changing badge color does not alter logo ring pixels on the left side.
	whiteColoredSet := buildTrayIconSet(trayIconSpec{style: TrayIconWhite, badge: TrayBadgeColor, dark: true, wide: true})
	whiteFollowSet := buildTrayIconSet(trayIconSpec{style: TrayIconWhite, badge: TrayBadgeFollow, dark: true, wide: true})
	blueColoredSet := buildTrayIconSet(trayIconSpec{style: TrayIconColor, badge: TrayBadgeColor, dark: true, wide: true})
	whiteColored := decodePNG(t, whiteColoredSet.image(overallUpToDate, 0))
	whiteFollow := decodePNG(t, whiteFollowSet.image(overallUpToDate, 0))
	blueColored := decodePNG(t, blueColoredSet.image(overallUpToDate, 0))
	for y := 8; y < 40; y++ {
		for x := 2; x < 30; x++ {
			if whiteColored.NRGBAAt(x, y) != whiteFollow.NRGBAAt(x, y) {
				t.Fatalf("changing badge color altered logo pixel (%d,%d): %+v vs %+v", x, y, whiteColored.NRGBAAt(x, y), whiteFollow.NRGBAAt(x, y))
			}
		}
	}
	if !hasPixelMatching(blueColored, isBluePixel) || !hasPixelMatching(blueColored, isGreenPixel) {
		t.Fatal("colored logo + colored badge must keep both Nextcloud blue and status green")
	}

	if outPath := os.Getenv("TRAY_PREVIEW_PNG"); outPath != "" {
		writeTrayPreviewSheet(t, outPath)
	}
}

// TestDockAndTrayPrefsPersistence checks defaults, normalization of legacy
// gui.json files, macOS Dock hide/show lifecycle hooks and persistence.
func TestDockAndTrayPrefsPersistence(t *testing.T) {
	dir := t.TempDir()
	// Legacy gui.json without the new fields falls back to safe defaults.
	if err := os.WriteFile(filepath.Join(dir, "gui.json"), []byte(`{"theme":"dark"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	p := loadPrefs(dir)
	if !p.HideDock || p.TrayIcon != TrayIconAuto || p.TrayBadge != TrayBadgeColor {
		t.Fatalf("legacy prefs upgrade = %+v, want HideDock=true TrayIcon=auto TrayBadge=color", p)
	}

	// Unknown stored values normalize cleanly.
	b, _ := json.Marshal(map[string]any{"hideDockOnClose": false, "trayIcon": "bogus", "trayBadge": "bogus"})
	if err := os.WriteFile(filepath.Join(dir, "gui.json"), b, 0o600); err != nil {
		t.Fatal(err)
	}
	p = loadPrefs(dir)
	if p.HideDock || p.TrayIcon != TrayIconAuto || p.TrayBadge != TrayBadgeColor {
		t.Fatalf("normalized prefs = %+v", p)
	}

	if !hidesDockFor("darwin", defaultPrefs()) {
		t.Fatal("macOS should hide Dock by default")
	}
	if hidesDockFor("windows", defaultPrefs()) {
		t.Fatal("Windows must not report hiding Dock")
	}
	off := defaultPrefs()
	off.HideDock = false
	if hidesDockFor("darwin", off) {
		t.Fatal("macOS should keep Dock when HideDock is false")
	}

	// Verify handleClosed calls setDock(false) on macOS when HideDock is true,
	// and skips it when HideDock is false or quitting.
	a := New(syncd.NewMock(true, nil), dir)
	var calls []bool
	a.setDock = func(v bool) { calls = append(calls, v) }
	pr := defaultPrefs()
	a.setPrefs(pr)
	a.handleClosed(nil)
	if runtime.GOOS == "darwin" {
		if len(calls) != 1 || calls[0] {
			t.Fatalf("handleClosed Dock calls = %v, want [false]", calls)
		}
	} else if len(calls) != 0 {
		t.Fatalf("non-macOS handleClosed Dock calls = %v, want []", calls)
	}
	calls = nil
	pr.HideDock = false
	a.setPrefs(pr)
	a.handleClosed(nil)
	if len(calls) != 0 {
		t.Fatalf("HideDock=false still called setDock: %v", calls)
	}
	calls = nil
	pr.HideDock = true
	a.setPrefs(pr)
	a.quitting = true
	a.handleClosed(nil)
	if len(calls) != 0 {
		t.Fatalf("quitting still called setDock: %v", calls)
	}
}

// TestGeneralTrayAndDockSettings renders Settings -> General in both languages,
// updates the tray icon and status indicator controls, and verifies search hits.
func TestGeneralTrayAndDockSettings(t *testing.T) {
	dir := t.TempDir()
	a := New(syncd.NewMock(true, nil), dir)
	a.later = func(fn func()) {
		fn()
		a.changed()
	}
	a.async = func(fn func()) { fn() }
	a.openSettings(spGeneral)
	tt := ui.NewTester(a.view, 1200, 900)
	tt.Frame()

	for _, want := range []string{
		platformText(L.TrayIconRow, L.MenuBarIconRow),
		L.TrayBadgeRow(),
	} {
		if !tt.HasText(want) {
			t.Fatalf("General settings missing %q", want)
		}
	}
	if runtime.GOOS == "darwin" && !tt.HasText(L.HideDock()) {
		t.Fatalf("macOS General settings missing %q", L.HideDock())
	}

	chooseSecond := func(label, option string) {
		t.Helper()
		if _, ok := tt.AccessByRole(ui.RolePopUpButton, label); ok {
			clickRole(t, tt, ui.RolePopUpButton, label)
			tt.Key(0, ui.KeyHome)
			tt.Key(0, ui.KeyDown)
			tt.Key(0, ui.KeyEnter)
		} else if err := tt.Click(option); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	chooseSecond(platformText(L.TrayIconRow, L.MenuBarIconRow), L.TrayIconWhite())
	chooseSecond(L.TrayBadgeRow(), L.TrayBadgeFollow())
	if a.Prefs().TrayIcon != TrayIconWhite || a.Prefs().TrayBadge != TrayBadgeFollow {
		t.Fatalf("prefs after clicks = %+v", a.Prefs())
	}
	if saved := loadPrefs(dir); saved.TrayIcon != TrayIconWhite || saved.TrayBadge != TrayBadgeFollow {
		t.Fatalf("persisted prefs = %+v", saved)
	}

	if runtime.GOOS == "darwin" {
		clickRole(t, tt, ui.RoleSwitch, L.HideDock())
		tt.Frame()
		if a.Prefs().HideDock || loadPrefs(dir).HideDock {
			t.Fatal("HideDock switch did not persist false")
		}
	}

	// Search identifies exact destinations across all locales.
	matches := func(query, key string) bool {
		return slices.ContainsFunc(settingsMatches(query, false), func(d settingDef) bool { return d.page == spGeneral && d.key == key })
	}
	defer i18n.SetLocaleFunc(nil)
	for _, lang := range preferenceLanguages() {
		i18n.SetLocaleFunc(func() string { return lang })
		if !matches(L.TrayBadgeRow(), "set-tray-badge") {
			t.Fatalf("%s: search %q did not match General", lang, L.TrayBadgeRow())
		}
		if !matches(platformText(L.TrayIconRow, L.MenuBarIconRow), "set-tray-icon") {
			t.Fatalf("%s: search tray icon did not match General", lang)
		}
		if runtime.GOOS == "darwin" && !matches(L.HideDock(), "set-dock") {
			t.Fatalf("%s: search %q did not match General", lang, L.HideDock())
		}
		i18n.SetLocaleFunc(nil)
	}
}

// writeTrayPreviewSheet exports a visual inspection sheet of all 6 combinations
// × all states on realistic dark and light menu-bar backgrounds.
func writeTrayPreviewSheet(t *testing.T, outPath string) {
	t.Helper()
	type rowSpec struct {
		style string
		badge string
		dark  bool
	}
	rows := []rowSpec{
		{TrayIconAuto, TrayBadgeColor, true},
		{TrayIconAuto, TrayBadgeFollow, true},
		{TrayIconWhite, TrayBadgeColor, true},
		{TrayIconWhite, TrayBadgeFollow, true},
		{TrayIconColor, TrayBadgeColor, true},
		{TrayIconColor, TrayBadgeFollow, true},
		{TrayIconAuto, TrayBadgeColor, false},
		{TrayIconAuto, TrayBadgeFollow, false},
		{TrayIconColor, TrayBadgeColor, false},
		{TrayIconColor, TrayBadgeFollow, false},
	}
	states := []struct {
		o     overall
		frame int
	}{
		{overallUpToDate, 0},
		{overallSyncing, 0},
		{overallSyncing, 2},
		{overallSyncing, 4},
		{overallNeedsYou, 0},
		{overallPaused, 0},
		{overallOffline, 0},
		{overallFinished, 0},
	}
	const cellW, cellH, pad = 96, 80, 12
	sheet := image.NewNRGBA(image.Rect(0, 0, len(states)*cellW+pad*2, len(rows)*cellH+pad*2))
	for rIdx, r := range rows {
		bg := color.NRGBA{0x2b, 0x3b, 0x4c, 0xff} // dark translucent macOS menu bar tone
		if !r.dark {
			bg = color.NRGBA{0xe6, 0xec, 0xf2, 0xff} // light macOS menu bar tone
		}
		y0 := pad + rIdx*cellH
		for y := y0; y < y0+cellH-4; y++ {
			for x := pad; x < sheet.Bounds().Max.X-pad; x++ {
				sheet.SetNRGBA(x, y, bg)
			}
		}
		set := buildTrayIconSet(trayIconSpec{style: r.style, badge: r.badge, dark: r.dark, wide: true})
		for cIdx, st := range states {
			icon := decodePNG(t, set.image(st.o, st.frame))
			// Simulate macOS NSImage template tinting (white on dark bar, black on light bar).
			if set.template {
				tint := color.NRGBA{0x00, 0x00, 0x00, 0xff}
				if r.dark {
					tint = color.NRGBA{0xff, 0xff, 0xff, 0xff}
				}
				b := icon.Bounds()
				for y := b.Min.Y; y < b.Max.Y; y++ {
					for x := b.Min.X; x < b.Max.X; x++ {
						a := icon.NRGBAAt(x, y).A
						if a > 0 {
							icon.SetNRGBA(x, y, color.NRGBA{tint.R, tint.G, tint.B, a})
						}
					}
				}
			}
			ox := pad + cIdx*cellW + (cellW-icon.Bounds().Dx())/2
			oy := y0 + (cellH-4-icon.Bounds().Dy())/2
			for y := 0; y < icon.Bounds().Dy(); y++ {
				for x := 0; x < icon.Bounds().Dx(); x++ {
					blendOver(sheet, ox+x, oy+y, icon.NRGBAAt(x, y))
				}
			}
		}
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(outPath)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, sheet); err != nil {
		t.Fatal(err)
	}
}
