package gui

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
)

// traySyncFrames is the number of rotation steps in one revolution of the
// syncing status spinner.
const traySyncFrames = 8

// trayBadgeKind classifies the status indicator drawn on the tray icon.
type trayBadgeKind int

const (
	trayBadgeNone trayBadgeKind = iota
	trayBadgeOK
	trayBadgeSync
	trayBadgeWarn
	trayBadgePaused
	trayBadgeOffline
)

// trayBadgeFor maps the aggregate sync state to a tray status badge.
// Notes: enforces INV-15 — unknown and offline states never map to trayBadgeOK,
// and overallFinished (without fullSync capability) never shows a green check.
func trayBadgeFor(o overall) trayBadgeKind {
	switch o {
	case overallUpToDate:
		return trayBadgeOK
	case overallSyncing:
		return trayBadgeSync
	case overallNeedsYou:
		return trayBadgeWarn
	case overallPaused, overallLimited:
		return trayBadgePaused
	case overallOffline, overallUnknown:
		return trayBadgeOffline
	default:
		return trayBadgeNone
	}
}

// trayIconSpec identifies the inputs that determine a rendered tray icon set.
type trayIconSpec struct {
	style string // TrayIconAuto, TrayIconWhite, or TrayIconColor
	badge string // TrayBadgeColor or TrayBadgeFollow
	dark  bool   // whether the desktop menu bar / taskbar under the icon is dark
	wide  bool   // true on macOS (80x64 -> 22.5x18 pt), false on Windows/Linux (64x64 square)
}

// trayIconSet caches pre-rendered PNG icons for one trayIconSpec so sync
// spinner ticks swap frames without re-rendering or allocating.
type trayIconSet struct {
	spec     trayIconSpec
	template bool
	ok       []byte
	warn     []byte
	paused   []byte
	offline  []byte
	none     []byte
	sync     [traySyncFrames][]byte
}

// image returns the PNG bytes for overall state o and animation frame index.
func (s *trayIconSet) image(o overall, frame int) []byte {
	switch trayBadgeFor(o) {
	case trayBadgeOK:
		return s.ok
	case trayBadgeSync:
		return s.sync[((frame%traySyncFrames)+traySyncFrames)%traySyncFrames]
	case trayBadgeWarn:
		return s.warn
	case trayBadgePaused:
		return s.paused
	case trayBadgeOffline:
		return s.offline
	default:
		return s.none
	}
}

// trayPalette holds the resolved RGBA colors and template flag for a trayIconSpec.
type trayPalette struct {
	template   bool
	followMode bool
	logo       color.NRGBA
	okFill     color.NRGBA
	syncFill   color.NRGBA
	warnFill   color.NRGBA
	mutedFill  color.NRGBA
	badgeGlyph color.NRGBA
}

// resolveTrayPalette computes the exact logo ink, badge colors and host
// template flag from spec.
// Notes: template mode is enabled only when both the logo follows the bar and
// the badge follows the logo; macOS NSImage template mode ignores RGB channels
// and would strip colored badges.
func resolveTrayPalette(spec trayIconSpec) trayPalette {
	style := normalizeTrayIcon(spec.style)
	badge := normalizeTrayBadge(spec.badge)
	follow := badge == TrayBadgeFollow
	template := style == TrayIconAuto && follow

	var logo color.NRGBA
	switch {
	case template:
		// Pure black RGB with solid alpha: macOS tints by alpha; Windows MyGo
		// whitens template icons automatically on dark taskbars.
		logo = color.NRGBA{0x00, 0x00, 0x00, 0xff}
	case style == TrayIconWhite:
		logo = color.NRGBA{0xff, 0xff, 0xff, 0xff}
	case style == TrayIconColor:
		if spec.dark {
			logo = color.NRGBA{0x2a, 0xa3, 0xeb, 0xff}
		} else {
			logo = color.NRGBA{0x00, 0x82, 0xc9, 0xff}
		}
	default: // TrayIconAuto with colored badges
		if spec.dark {
			logo = color.NRGBA{0xff, 0xff, 0xff, 0xff}
		} else {
			logo = color.NRGBA{0x00, 0x00, 0x00, 0xff}
		}
	}

	p := trayPalette{
		template:   template,
		followMode: follow,
		logo:       logo,
		badgeGlyph: color.NRGBA{0xff, 0xff, 0xff, 0xff},
	}
	if spec.dark {
		p.okFill = color.NRGBA{0x22, 0xc5, 0x5e, 0xff}
		p.syncFill = color.NRGBA{0x0e, 0xa5, 0xe9, 0xff}
		p.warnFill = color.NRGBA{0xf5, 0x9e, 0x0b, 0xff}
		p.mutedFill = color.NRGBA{0x71, 0x71, 0x7a, 0xff}
	} else {
		p.okFill = color.NRGBA{0x16, 0xa3, 0x4a, 0xff}
		p.syncFill = color.NRGBA{0x00, 0x82, 0xc9, 0xff}
		p.warnFill = color.NRGBA{0xd9, 0x77, 0x06, 0xff}
		p.mutedFill = color.NRGBA{0x6b, 0x72, 0x80, 0xff}
	}
	return p
}

// buildTrayIconSet renders all static status icons and syncing spinner frames
// for spec.
func buildTrayIconSet(spec trayIconSpec) trayIconSet {
	spec.style = normalizeTrayIcon(spec.style)
	spec.badge = normalizeTrayBadge(spec.badge)
	pal := resolveTrayPalette(spec)
	set := trayIconSet{
		spec:     spec,
		template: pal.template,
		ok:       encodeTrayPNG(renderTrayIcon(spec, pal, trayBadgeOK, 0)),
		warn:     encodeTrayPNG(renderTrayIcon(spec, pal, trayBadgeWarn, 0)),
		paused:   encodeTrayPNG(renderTrayIcon(spec, pal, trayBadgePaused, 0)),
		offline:  encodeTrayPNG(renderTrayIcon(spec, pal, trayBadgeOffline, 0)),
		none:     encodeTrayPNG(renderTrayIcon(spec, pal, trayBadgeNone, 0)),
	}
	for i := range traySyncFrames {
		set.sync[i] = encodeTrayPNG(renderTrayIcon(spec, pal, trayBadgeSync, i))
	}
	return set
}

// renderTrayIcon draws the high-DPI Nextcloud three-ring logo (proportions from
// upstream theme/white/nextcloud/state-ok.svg with solid full-alpha strokes)
// and an optional status badge with an antialiased cutout halo.
func renderTrayIcon(spec trayIconSpec, pal trayPalette, kind trayBadgeKind, frame int) *image.NRGBA {
	w, h := 64, 64
	logoCX, logoCY, logoScale := 32.0, 23.0, 3.75
	bx, by, br, halo := 47.5, 47.5, 14.5, 3.5
	if spec.wide {
		w, h = 80, 64
		logoCX, logoCY, logoScale = 40.0, 25.0, 4.6
		bx, by, br, halo = 63.0, 47.0, 15.0, 4.0
	}

	logoAlpha := 1.0
	switch kind {
	case trayBadgePaused:
		logoAlpha = 0.70
	case trayBadgeOffline:
		logoAlpha = 0.55
	}

	img := image.NewNRGBA(image.Rect(0, 0, w, h))

	// 1. Official Nextcloud three-ring geometry (16-unit width: side centers at
	// ±5.6315, outer radii 2.3685 / 3.645, uniform solid stroke 1.43).
	sideOff := 5.6315 * logoScale
	rSmallOut := 2.3685 * logoScale
	rSmallIn := 0.94 * logoScale
	rBigOut := 3.645 * logoScale
	rBigIn := 2.215 * logoScale

	for y := range h {
		py := float64(y) + 0.5
		for x := range w {
			px := float64(x) + 0.5
			dOut := min(
				sdCircle(px, py, logoCX-sideOff, logoCY, rSmallOut),
				sdCircle(px, py, logoCX, logoCY, rBigOut),
				sdCircle(px, py, logoCX+sideOff, logoCY, rSmallOut),
			)
			dHole := min(
				sdCircle(px, py, logoCX-sideOff, logoCY, rSmallIn),
				sdCircle(px, py, logoCX, logoCY, rBigIn),
				sdCircle(px, py, logoCX+sideOff, logoCY, rSmallIn),
			)
			cov := sdCoverage(max(dOut, -dHole)) * logoAlpha
			if cov > 0 {
				c := pal.logo
				c.A = uint8(math.Round(cov * 255))
				img.SetNRGBA(x, y, c)
			}
		}
	}

	if kind == trayBadgeNone {
		return img
	}

	// 2. Draw status badge with a clean transparent cutout separating it from
	// the logo rings.
	switch kind {
	case trayBadgeOK:
		drawCircleBadge(img, bx, by, br, halo, pal.followMode, pal.logo, pal.okFill, pal.badgeGlyph, func(px, py float64) float64 {
			// Crisp checkmark inside the circle.
			s := br / 14.5
			stroke := 2.25 * s
			d1 := sdSegment(px, py, bx-5.4*s, by+0.4*s, bx-1.7*s, by+4.3*s, stroke)
			d2 := sdSegment(px, py, bx-1.7*s, by+4.3*s, bx+5.9*s, by-4.1*s, stroke)
			return min(d1, d2)
		})
	case trayBadgeSync:
		angle := -math.Pi/2 + float64(frame)*(2*math.Pi/traySyncFrames)
		drawSyncBadge(img, bx, by, br, halo, angle, pal)
	case trayBadgeWarn:
		drawWarningBadge(img, bx, by+1.0, br*1.08, halo, pal)
	case trayBadgePaused:
		drawCircleBadge(img, bx, by, br, halo, pal.followMode, pal.logo, pal.mutedFill, pal.badgeGlyph, func(px, py float64) float64 {
			s := br / 14.5
			barHalf := 1.95 * s
			off := 3.4 * s
			halfH := 4.4 * s
			d1 := sdSegment(px, py, bx-off, by-halfH, bx-off, by+halfH, barHalf)
			d2 := sdSegment(px, py, bx+off, by-halfH, bx+off, by+halfH, barHalf)
			return min(d1, d2)
		})
	case trayBadgeOffline:
		drawCircleBadge(img, bx, by, br, halo, pal.followMode, pal.logo, pal.mutedFill, pal.badgeGlyph, func(px, py float64) float64 {
			s := br / 14.5
			stroke := 2.1 * s
			arm := 4.5 * s
			d1 := sdSegment(px, py, bx-arm, by-arm, bx+arm, by+arm, stroke)
			d2 := sdSegment(px, py, bx-arm, by+arm, bx+arm, by-arm, stroke)
			return min(d1, d2)
		})
	}
	return img
}

// drawCircleBadge punches a circular halo out of img, then paints a circular
// badge whose inner glyph (defined by glyphSDF) is either white (colored mode)
// or punched transparent out of logoInk (follow-main-icon mode).
func drawCircleBadge(img *image.NRGBA, bx, by, br, halo float64, follow bool, logoInk, fill, glyphColor color.NRGBA, glyphSDF func(px, py float64) float64) {
	b := img.Bounds()
	x0 := max(b.Min.X, int(math.Floor(bx-br-halo-2)))
	x1 := min(b.Max.X, int(math.Ceil(bx+br+halo+2)))
	y0 := max(b.Min.Y, int(math.Floor(by-br-halo-2)))
	y1 := min(b.Max.Y, int(math.Ceil(by+br+halo+2)))
	for y := y0; y < y1; y++ {
		py := float64(y) + 0.5
		for x := x0; x < x1; x++ {
			px := float64(x) + 0.5
			dCircle := sdCircle(px, py, bx, by, br)
			cut := sdCoverage(dCircle - halo)
			if cut > 0 {
				punchAlpha(img, x, y, cut)
			}
			circleCov := sdCoverage(dCircle)
			if circleCov <= 0 {
				continue
			}
			glyphCov := sdCoverage(glyphSDF(px, py))
			if follow {
				c := logoInk
				c.A = uint8(math.Round(circleCov * (1 - glyphCov) * 255))
				blendOver(img, x, y, c)
				continue
			}
			bg := fill
			bg.A = uint8(math.Round(circleCov * 255))
			blendOver(img, x, y, bg)
			if glyphCov > 0 {
				fg := glyphColor
				fg.A = uint8(math.Round(min(circleCov, glyphCov) * 255))
				blendOver(img, x, y, fg)
			}
		}
	}
}

// drawSyncBadge draws the rotating sync indicator: a solid blue circle with a
// rotating white arc in colored mode, or a clean circular spinner ring with a
// subtle track and full-opacity rotating arc in follow-main-icon mode.
func drawSyncBadge(img *image.NRGBA, bx, by, br, halo, angle float64, pal trayPalette) {
	b := img.Bounds()
	x0 := max(b.Min.X, int(math.Floor(bx-br-halo-2)))
	x1 := min(b.Max.X, int(math.Ceil(bx+br+halo+2)))
	y0 := max(b.Min.Y, int(math.Floor(by-br-halo-2)))
	y1 := min(b.Max.Y, int(math.Ceil(by+br+halo+2)))
	const sweep = 240.0 * math.Pi / 180.0
	s := br / 14.5
	for y := y0; y < y1; y++ {
		py := float64(y) + 0.5
		for x := x0; x < x1; x++ {
			px := float64(x) + 0.5
			dOuter := sdCircle(px, py, bx, by, br)
			cut := sdCoverage(dOuter - halo)
			if cut > 0 {
				punchAlpha(img, x, y, cut)
			}
			if pal.followMode {
				// Ring spinner matching upstream theme/white/nextcloud/state-sync.svg:
				// faint full track + bold rotating arc in the main icon's color.
				ringR := br - 2.6*s
				halfW := 2.45 * s
				trackCov := sdCoverage(math.Abs(math.Hypot(px-bx, py-by)-ringR) - halfW)
				arcCov := sdCoverage(sdArc(px, py, bx, by, ringR, halfW, angle, sweep))
				alpha := max(trackCov*0.32, arcCov)
				if alpha > 0 {
					c := pal.logo
					c.A = uint8(math.Round(alpha * 255))
					blendOver(img, x, y, c)
				}
				continue
			}
			circleCov := sdCoverage(dOuter)
			if circleCov <= 0 {
				continue
			}
			bg := pal.syncFill
			bg.A = uint8(math.Round(circleCov * 255))
			blendOver(img, x, y, bg)
			ringR := 7.6 * s
			halfW := 2.15 * s
			trackCov := sdCoverage(math.Abs(math.Hypot(px-bx, py-by)-ringR) - halfW)
			arcCov := sdCoverage(sdArc(px, py, bx, by, ringR, halfW, angle, sweep))
			alpha := min(circleCov, max(trackCov*0.30, arcCov))
			if alpha > 0 {
				fg := pal.badgeGlyph
				fg.A = uint8(math.Round(alpha * 255))
				blendOver(img, x, y, fg)
			}
		}
	}
}

// drawWarningBadge draws an upward-pointing rounded warning triangle with an
// exclamation mark inside and a triangle-shaped transparent cutout halo.
func drawWarningBadge(img *image.NRGBA, bx, by, radius, halo float64, pal trayPalette) {
	b := img.Bounds()
	pad := radius + halo + 4
	x0 := max(b.Min.X, int(math.Floor(bx-pad)))
	x1 := min(b.Max.X, int(math.Ceil(bx+pad)))
	y0 := max(b.Min.Y, int(math.Floor(by-pad)))
	y1 := min(b.Max.Y, int(math.Ceil(by+pad)))

	s := radius / 15.5
	cornerR := 2.8 * s
	innerR := radius - cornerR
	for y := y0; y < y1; y++ {
		py := float64(y) + 0.5
		for x := x0; x < x1; x++ {
			px := float64(x) + 0.5
			dTri := sdEquilateralTriangle(px-bx, by+2.4*s-py, innerR) - cornerR
			cut := sdCoverage(dTri - halo)
			if cut > 0 {
				punchAlpha(img, x, y, cut)
			}
			triCov := sdCoverage(dTri)
			if triCov <= 0 {
				continue
			}
			// Exclamation mark centered optically inside the triangle.
			dBar := sdSegment(px, py, bx, by-5.6*s, bx, by+1.4*s, 1.85*s)
			dDot := sdCircle(px, py, bx, by+6.1*s, 1.95*s)
			glyphCov := sdCoverage(min(dBar, dDot))
			if pal.followMode {
				c := pal.logo
				c.A = uint8(math.Round(triCov * (1 - glyphCov) * 255))
				blendOver(img, x, y, c)
				continue
			}
			bg := pal.warnFill
			bg.A = uint8(math.Round(triCov * 255))
			blendOver(img, x, y, bg)
			if glyphCov > 0 {
				fg := pal.badgeGlyph
				fg.A = uint8(math.Round(min(triCov, glyphCov) * 255))
				blendOver(img, x, y, fg)
			}
		}
	}
}

// sdCoverage converts a signed distance (negative inside) to [0, 1] pixel
// coverage with 1 px analytical anti-aliasing.
func sdCoverage(d float64) float64 {
	if d <= -0.5 {
		return 1
	}
	if d >= 0.5 {
		return 0
	}
	return 0.5 - d
}

// sdCircle is the signed distance to a circle centered at (cx, cy) with radius r.
func sdCircle(px, py, cx, cy, r float64) float64 {
	return math.Hypot(px-cx, py-cy) - r
}

// sdSegment is the signed distance to a capsule (line segment AB with rounded
// end caps of radius r).
func sdSegment(px, py, ax, ay, bx, by, r float64) float64 {
	pax, pay := px-ax, py-ay
	bax, bay := bx-ax, by-ay
	denom := bax*bax + bay*bay
	h := 0.0
	if denom > 0 {
		h = min(max((pax*bax+pay*bay)/denom, 0), 1)
	}
	return math.Hypot(pax-bax*h, pay-bay*h) - r
}

// sdArc is the signed distance to a circular arc centered at (cx, cy) of radius
// r and stroke half-width halfW, spanning [start, start+sweep] clockwise in
// screen coordinates.
func sdArc(px, py, cx, cy, r, halfW, start, sweep float64) float64 {
	dx, dy := px-cx, py-cy
	rel := math.Mod(math.Atan2(dy, dx)-start, 2*math.Pi)
	if rel < 0 {
		rel += 2 * math.Pi
	}
	if rel <= sweep {
		return math.Abs(math.Hypot(dx, dy)-r) - halfW
	}
	ax, ay := cx+r*math.Cos(start), cy+r*math.Sin(start)
	bx, by := cx+r*math.Cos(start+sweep), cy+r*math.Sin(start+sweep)
	return min(math.Hypot(px-ax, py-ay), math.Hypot(px-bx, py-by)) - halfW
}

// sdEquilateralTriangle is the exact signed distance to an equilateral triangle
// centered at the origin with circumradius-scaled half-base r, pointing +Y.
func sdEquilateralTriangle(px, py, r float64) float64 {
	const k = 1.7320508075688772 // sqrt(3)
	px = math.Abs(px) - r
	py = py + r/k
	if px+k*py > 0 {
		px, py = (px-k*py)/2, (-k*px-py)/2
	}
	px -= min(max(px, -2*r), 0)
	dist := math.Hypot(px, py)
	if py < 0 {
		return dist
	}
	return -dist
}

// punchAlpha attenuates the existing pixel alpha by (1 - cut).
func punchAlpha(img *image.NRGBA, x, y int, cut float64) {
	c := img.NRGBAAt(x, y)
	if c.A == 0 {
		return
	}
	c.A = uint8(math.Round(float64(c.A) * (1 - cut)))
	img.SetNRGBA(x, y, c)
}

// blendOver composites non-premultiplied src over the pixel at (x, y).
func blendOver(img *image.NRGBA, x, y int, src color.NRGBA) {
	if src.A == 0 {
		return
	}
	if src.A == 255 {
		img.SetNRGBA(x, y, src)
		return
	}
	dst := img.NRGBAAt(x, y)
	sa := float64(src.A) / 255.0
	da := float64(dst.A) / 255.0
	oa := sa + da*(1-sa)
	if oa <= 0 {
		img.SetNRGBA(x, y, color.NRGBA{})
		return
	}
	r := (float64(src.R)*sa + float64(dst.R)*da*(1-sa)) / oa
	g := (float64(src.G)*sa + float64(dst.G)*da*(1-sa)) / oa
	b := (float64(src.B)*sa + float64(dst.B)*da*(1-sa)) / oa
	img.SetNRGBA(x, y, color.NRGBA{
		R: uint8(math.Round(r)),
		G: uint8(math.Round(g)),
		B: uint8(math.Round(b)),
		A: uint8(math.Round(oa * 255)),
	})
}

func encodeTrayPNG(img image.Image) []byte {
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}
