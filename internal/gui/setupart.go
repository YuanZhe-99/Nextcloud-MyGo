package gui

import (
	"math"
	"runtime"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YuanZhe-99/Nextcloud-MyGo/internal/syncd"
	L "github.com/YuanZhe-99/Nextcloud-MyGo/locales"
)

// The first run's illustrations (doc/en-us/gui.md, "First-run setup"),
// drawn as EasyTier MyGo's tour draws its own: this computer seen from the
// front left above — a Windows Dev Kit, a Mac mini — with the system's mark
// lying square on its top, the server above it, and what the step is about
// between them. Each is drawn in an artW×artH space and scaled to fit.
const (
	artW        float32 = 320
	artH        float32 = 560
	artDash     float32 = 3 // a flow's dash
	artDashGap  float32 = 7 // and the gap after it
	artFlowW    float32 = 2 // a flow's width
	artFlowTime         = 900 * time.Millisecond
)

// The computers are real objects and keep their finish in both
// appearances.
var (
	artLED   = style.Hex("#34D399")
	artWhite = style.Hex("#FFFFFF")
)

// artPlatform is the system whose computer the illustrations show; tests
// set it to draw each one.
var artPlatform = runtime.GOOS

// appleLogo is Apple's mark from Simple Icons (icons/apple.svg, CC0 1.0),
// a trademark of Apple, shown only on this Mac's drawing.
var appleLogo = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path fill="currentColor" d="M12.152 6.896c-.948 0-2.415-1.078-3.96-1.04-2.04.027-3.91 1.183-4.961 3.014-2.117 3.675-.546 9.103 1.519 12.09 1.013 1.454 2.208 3.09 3.792 3.039 1.52-.065 2.09-.987 3.935-.987 1.831 0 2.35.987 3.96.948 1.637-.026 2.676-1.48 3.676-2.948 1.156-1.688 1.636-3.325 1.662-3.415-.039-.013-3.182-1.221-3.22-4.857-.026-3.04 2.48-4.494 2.597-4.559-1.429-2.09-3.623-2.324-4.39-2.376-2-.156-3.675 1.09-4.61 1.09zM15.53 3.83c.843-1.012 1.4-2.427 1.245-3.83-1.207.052-2.662.805-3.532 1.818-.78.896-1.454 2.338-1.273 3.714 1.338.104 2.715-.688 3.559-1.701"/></svg>`))

// windowsLogo is the four panes of Windows' mark, a trademark of
// Microsoft, shown only on this PC's drawing.
var windowsLogo = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 4875 4875"><path fill="currentColor" d="M0 0h2311v2310H0zm2564 0h2311v2310H2564zM0 2564h2311v2311H0zm2564 0h2311v2311H2564"/></svg>`))

// artState is what a setup illustration shows.
type artState struct {
	step   int    // the setup step
	server string // the server's name, under its tile
	still  bool   // Reduce Motion: nothing moves by itself
}

// artColors are an illustration's theme colors.
type artColors struct {
	text, muted, card, edge, flow, good style.Color
}

// artPainter draws in the illustration's space.
type artPainter struct {
	p   *ui.Painter
	col artColors
	now time.Time
	st  artState
}

// setupArt is the step's illustration beside the setup pane, on the
// window's material.
func (a *App) setupArt() {
	ui.Box().Key("setup-art").Style(style.Width(380), style.NoShrink(true), style.Height(style.Fill)).DragWindow().Children(func() {
		show(a, func() artState {
			server := hostOf(a.setup.server.Peek())
			if acc, ok := a.snap.Account(a.setup.accountID); ok {
				server = acc.Server
			}
			return artState{step: a.setup.step, server: server}
		}, func(st artState) {
			art := ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0))
			art.Draw(func(p *ui.Painter, r ui.Rect) {
				s := st
				s.still = p.ReduceMotion()
				drawSetupArt(p, ui.Rect{X: r.X + 24, Y: r.Y + 24, W: r.W - 48, H: r.H - 48}, s)
			})
		})
	})
}

// drawSetupArt draws the illustration of s into r, centred and scaled to
// fit. Side effects: asks for the next frame while something moves.
func drawSetupArt(p *ui.Painter, r ui.Rect, s artState) {
	th := p.Theme()
	col := artColors{
		text: th.Resolve(style.Palette.Text), muted: th.Resolve(style.Palette.TextMuted), card: th.Resolve(style.Palette.Background),
		edge: th.Resolve(style.Palette.Border), flow: th.Resolve(style.Palette.Accent), good: th.Resolve(style.Palette.Success),
	}
	scale := min(r.W/artW, r.H/artH)
	ox, oy := r.X+(r.W-artW*scale)/2, r.Y+(r.H-artH*scale)/2
	if !s.still {
		p.AnimationFrame()
	}
	d := artPainter{p: p, col: col, now: p.Now(), st: s}
	p.Transform(ui.Scaling(scale, scale).Then(ui.Translation(ox, oy)), func() {
		d.scene()
	})
}

// phase is how far a loop of period has come, from 0 to 1 (0 when still).
func (d artPainter) phase(period time.Duration) float32 {
	if d.st.still {
		return 0
	}
	return float32(d.now.UnixMilli()%period.Milliseconds()) / float32(period.Milliseconds())
}

// text draws s centred on x with its top at y.
func (d artPainter) text(x, y float32, s string, size float32, weight int, c style.Color) {
	if c.A == 0 || s == "" {
		return
	}
	l := d.p.ShapeText(s, style.Of(style.FontSize(size), style.FontWeight(style.Weight(weight))), 0)
	d.p.Text(l, x-l.Width/2, y, c)
}

// flow draws a dashed line from (x0, y0) to (x1, y1) whose dashes move
// toward its end, as data going that way; solid when it is done.
func (d artPainter) flow(x0, y0, x1, y1 float32, c style.Color, moving, solid bool) {
	if solid {
		d.p.Line(x0, y0, x1, y1, artFlowW, c)
		return
	}
	dx, dy := x1-x0, y1-y0
	n := float32(math.Hypot(float64(dx), float64(dy)))
	if n == 0 {
		return
	}
	period := artDash + artDashGap
	off := float32(0)
	if moving {
		off = d.phase(artFlowTime) * period
	}
	var path ui.Path
	for s := off - period; s < n; s += period {
		a, b := max(s, 0), min(s+artDash, n)
		if b <= a {
			continue
		}
		path.MoveTo(x0+dx*a/n, y0+dy*a/n).LineTo(x0+dx*b/n, y0+dy*b/n)
	}
	d.p.StrokePath(&path, artFlowW, c)
}

// chip draws a rounded label with an icon, centred on x, its middle at y.
func (d artPainter) chip(x, y float32, icon *ui.SVG, s string, ink style.Color) {
	l := d.p.ShapeText(s, style.Of(style.FontSize(fontSmall)), 0)
	cw := l.Width + 40
	x -= cw / 2
	r := ui.Rect{X: x, Y: y - 13, W: cw, H: 26}
	d.p.Fill(r, d.col.card, 13)
	d.p.Border(r, d.col.edge, 1, 13)
	d.p.Icon(icon, ui.Rect{X: x + 10, Y: y - 7, W: 14, H: 14}, ink)
	d.p.Text(l, x+30, y-l.Height/2, d.col.text)
}

// server draws the server: Nextcloud's mark on a tile, its name above.
func (d artPainter) server() {
	c := d.col
	d.text(160, 40, d.st.server, fontSmall, 400, c.muted)
	box := ui.Rect{X: 100, Y: 60, W: 120, H: 84}
	d.p.Fill(box, c.card, 18)
	d.p.Border(box, c.edge, 1, 18)
	d.p.Fill(ui.Rect{X: 136, Y: 86, W: 48, H: 32}, brand, 9)
	d.p.Icon(icMark, ui.Rect{X: 144, Y: 94, W: 32, H: 16}, artWhite)
}

// computer draws this computer with its top's centre at (x, y), its
// light on, and its name under it.
func (d artPainter) computer(x, y float32) {
	m := computerModel(artPlatform)
	m.draw(d.p, x, y)
	d.p.FillPath((&ui.Path{}).Circle(x+m.led[0], y+m.led[1], 2.4), artLED)
	d.text(x, 450, platformText(L.ThisPC, L.ThisMac), 13, 600, d.col.text)
}

// scene draws the step: the three ways to the same server at first; the
// browser where the user grants access; folders on their way; all of it
// in place at the end.
func (d artPainter) scene() {
	c := d.col
	cx, top := float32(160), float32(318) // the computer's top
	switch d.st.step {
	case stepSignIn:
		d.flow(cx, top-6, cx, 150, c.flow, true, false)
		win := ui.Rect{X: 70, Y: 196, W: 180, H: 112}
		d.p.Fill(win, c.card, 10)
		d.p.Border(win, c.edge, 1, 10)
		for i, dot := range []style.Color{style.Hex("#FF5F57"), style.Hex("#FEBC2E"), style.Hex("#28C840")} {
			d.p.FillPath((&ui.Path{}).Circle(84+float32(i)*12, 208, 3.5), dot)
		}
		d.p.Fill(ui.Rect{X: 100, Y: 226, W: 120, H: 8}, c.edge, 4)
		d.p.Fill(ui.Rect{X: 116, Y: 240, W: 88, H: 8}, c.edge, 4)
		btn := ui.Rect{X: 115, Y: 262, W: 90, H: 26}
		d.p.Fill(btn, c.flow, 7)
		l := d.p.ShapeText(L.ArtGrantAccess(), style.Of(style.FontSize(11), style.FontWeight(600)), 0)
		d.p.Text(l, btn.X+(btn.W-l.Width)/2, btn.Y+(btn.H-l.Height)/2, artWhite)
	case stepFolders:
		d.flow(cx, top-6, cx, 150, c.flow, true, false)
		for i := range 2 {
			ph := d.phase(3*time.Second) + float32(i)*0.5
			ph -= float32(math.Floor(float64(ph)))
			y := 160 + (top-180)*ph
			d.p.Fill(ui.Rect{X: cx - 18, Y: y - 14, W: 36, H: 28}, c.card, 8)
			d.p.Border(ui.Rect{X: cx - 18, Y: y - 14, W: 36, H: 28}, c.edge, 1, 8)
			d.p.Icon(icFolder, ui.Rect{X: cx - 8, Y: y - 8, W: 16, H: 16}, c.flow)
		}
	case stepStart:
		for _, x := range []float32{60, 160, 260} {
			d.flow(cx+(x-cx)*0.18, top-4, x+(cx-x)*0.38, 148, c.good, false, true)
		}
		badge := (&ui.Path{}).Circle(cx, 230, 26)
		d.p.FillPath(badge, c.good)
		check := (&ui.Path{}).MoveTo(cx-11, 230).LineTo(cx-3, 238).LineTo(cx+12, 222)
		d.p.StrokePath(check, 4, artWhite)
	default:
		ways := []struct {
			x    float32
			kind syncd.EndpointKind
			icon *ui.SVG
		}{{60, syncd.KindInternet, icGlobe}, {160, syncd.KindHome, icHome}, {260, syncd.KindVPN, icShield}}
		for _, w := range ways {
			d.flow(cx+(w.x-cx)*0.18, top-4, w.x+(cx-w.x)*0.38, 148, c.flow, true, false)
		}
		// The middle chip sits higher, clear of the computer's back edge.
		for i, w := range ways {
			d.chip(w.x, 264-float32(i%2)*36, w.icon, kindWord(w.kind), c.muted)
		}
	}
	d.server()
	d.computer(cx, top)
}

// boxModel is a rounded box seen from the front left, above, in a fixed
// view without perspective. Sizes are in the model's units; the front is
// at -z, the top at y = 0.
type boxModel struct {
	w, d, h, r float64
	zoom       float64
	top        [2]style.Color // the top, from its back to its front
	side       style.Color    // the sides, before the light falls on them
	edge       style.Color    // the top's rim
	logo       *ui.SVG        // the system's mark on the top
	logoColor  style.Color
	logoSize   float32
}

// The view of every computer: a point (x, y, z) shows at
// (viewX·(x, z), viewY·(x, z) − y), the right side rising and the front
// coming down toward the viewer.
var (
	viewX = [2]float64{0.906, -0.423}
	viewY = [2]float64{-0.211, -0.453}
)

// computerModel is the computer the illustrations show for a system: a
// Windows Dev Kit, or a Mac mini. The system's mark lies square on its
// top, its top edge toward the back.
func computerModel(goos string) projectedBox {
	m := boxModel{w: 150, d: 110, h: 12, r: 10,
		top: [2]style.Color{style.Hex("#6E6E72"), style.Hex("#3A3A3D")}, side: style.RGB(58, 58, 61), edge: style.RGBA(255, 255, 255, 0.18),
		logo: windowsLogo, logoColor: style.RGBA(18, 18, 20, 0.5), logoSize: 20}
	led := [2]float64{55, -6} // the light, on the front face: x and height
	if goos == "darwin" {
		m = boxModel{w: 110, d: 110, h: 34, r: 20,
			top: [2]style.Color{style.Hex("#FBFBFC"), style.Hex("#D2D2D6")}, side: style.RGB(230, 230, 234), edge: style.RGBA(0, 0, 0, 0.1),
			logo: appleLogo, logoColor: style.Hex("#1D1D1F"), logoSize: 30}
		led = [2]float64{38, -19}
	}
	m.zoom = 1.25
	pb := m.project()
	pb.led = pb.at(led[0], led[1], -m.d/2-0.3)
	return pb
}

// projectedBox is a boxModel as seen, in the illustration's units around
// the top's centre.
type projectedBox struct {
	m      boxModel
	top    [][2]float32
	bottom [][2]float32
	quads  [][4][2]float32
	stops  []ui.GradientStop
	led    [2]float32
	logoT  ui.Matrix
	at     func(x, y, z float64) [2]float32
}

// project sees m: the top's outline, the sides that face the viewer as
// quads with their shading as a gradient from left to right, and the
// transform that lays the logo on the top.
func (m boxModel) project() projectedBox {
	at := func(x, y, z float64) [2]float32 {
		return [2]float32{float32((viewX[0]*x + viewX[1]*z) * m.zoom), float32((viewY[0]*x + viewY[1]*z - y) * m.zoom)}
	}
	facing := func(nx, nz float64) bool { return viewY[0]*nx+viewY[1]*nz > 0 }
	// The outline, around four quarter circles.
	const n = 6
	hw, hd, r := m.w/2, m.d/2, m.r
	var ring [][2]float64
	for _, k := range [][3]float64{{hw - r, hd - r, 0}, {-(hw - r), hd - r, 90}, {-(hw - r), -(hd - r), 180}, {hw - r, -(hd - r), 270}} {
		for i := 0; i <= n; i++ {
			t := (k[2] + 90*float64(i)/n) * math.Pi / 180
			ring = append(ring, [2]float64{k[0] + r*math.Cos(t), k[1] + r*math.Sin(t)})
		}
	}
	pb := projectedBox{m: m, at: at}
	for _, q := range ring {
		pb.top = append(pb.top, at(q[0], 0, q[1]))
		pb.bottom = append(pb.bottom, at(q[0], -m.h, q[1]))
	}
	// The sides facing the viewer, lit from the front left.
	type lit struct {
		x float32
		c style.Color
	}
	var shades []lit
	lx, lz := -0.35, -0.94
	minX, maxX := float32(math.Inf(1)), float32(math.Inf(-1))
	for i := range ring {
		p, q := ring[i], ring[(i+1)%len(ring)]
		dx, dz := q[0]-p[0], q[1]-p[1]
		l := math.Hypot(dx, dz)
		if l < 0.01 {
			continue
		}
		nx, nz := dz/l, -dx/l
		if nx*(p[0]+q[0])+nz*(p[1]+q[1]) < 0 {
			nx, nz = -nx, -nz
		}
		if !facing(nx, nz) {
			continue
		}
		quad := [4][2]float32{at(p[0], 0, p[1]), at(q[0], 0, q[1]), at(q[0], -m.h, q[1]), at(p[0], -m.h, p[1])}
		pb.quads = append(pb.quads, quad)
		mid := (quad[0][0] + quad[1][0] + quad[2][0] + quad[3][0]) / 4
		k := float32(0.62 + 0.42*max(0, nx*lx+nz*lz))
		shades = append(shades, lit{mid, scaleColor(m.side, k)})
		for _, v := range quad {
			minX, maxX = min(minX, v[0]), max(maxX, v[0])
		}
	}
	for i := range shades {
		for j := i + 1; j < len(shades); j++ {
			if shades[j].x < shades[i].x {
				shades[i], shades[j] = shades[j], shades[i]
			}
		}
	}
	if span := maxX - minX; span > 0 {
		for _, s := range shades {
			pb.stops = append(pb.stops, ui.GradientStop{Color: s.c, At: (s.x - minX) / span})
		}
	}
	// The logo: the top's plane around its centre, as an affine transform
	// (scale, then slant, then turn); its top edge toward the back.
	o, ux, dv := at(0, 0, 0), at(10, 0, 0), at(0, 0, -10)
	sx, sy, skew, turn := affineParts(float64(ux[0]-o[0])/10, float64(ux[1]-o[1])/10, float64(dv[0]-o[0])/10, float64(dv[1]-o[1])/10)
	pb.logoT = ui.Scaling(float32(sx), float32(sy)).Then(ui.Skewing(float32(skew), 0)).Then(ui.Rotation(float32(turn)))
	return pb
}

// affineParts splits the linear map x' = a·x + c·y, y' = b·x + d·y into a
// scale (sx, sy), then a horizontal slant of skew degrees, then a clockwise
// turn of turn degrees, the transforms ui offers.
// Notes: the map must keep orientation (a·d − b·c > 0), as a top seen from
// above does.
func affineParts(a, b, c, d float64) (sx, sy, skew, turn float64) {
	sx, theta := math.Hypot(a, b), math.Atan2(b, a)
	slant := math.Cos(theta)*c + math.Sin(theta)*d
	sy = -math.Sin(theta)*c + math.Cos(theta)*d
	return sx, sy, math.Atan(slant/sy) * 180 / math.Pi, theta * 180 / math.Pi
}

// scaleColor darkens or lightens c by k.
func scaleColor(c style.Color, k float32) style.Color {
	f := func(v uint8) uint8 { return uint8(min(255, max(0, float32(v)*k+0.5))) }
	return style.RGBA(f(c.R), f(c.G), f(c.B), float32(c.A)/255)
}

// poly is a closed path through pts, moved by (x, y).
func poly(pts [][2]float32, x, y float32) *ui.Path {
	var p ui.Path
	for i, v := range pts {
		if i == 0 {
			p.MoveTo(x+v[0], y+v[1])
		} else {
			p.LineTo(x+v[0], y+v[1])
		}
	}
	return p.Close()
}

// draw paints the box with its top's centre at (x, y): its shadow, its
// sides, its top, and the logo on it.
func (pb projectedBox) draw(p *ui.Painter, x, y float32) {
	m := pb.m
	x0, x1, y1 := float32(math.Inf(1)), float32(math.Inf(-1)), float32(math.Inf(-1))
	for _, v := range pb.bottom {
		x0, x1, y1 = min(x0, v[0]), max(x1, v[0]), max(y1, v[1])
	}
	// A soft oval on the ground, two of them for a blur.
	cx, cy, rx := x+(x0+x1)/2, y+y1+3, (x1-x0)/2
	p.Transform(ui.Scaling(1, 0.13).Around(cx, cy), func() {
		p.FillPath((&ui.Path{}).Circle(cx, cy, rx*1.02), style.RGBA(0, 0, 0, 0.07))
		p.FillPath((&ui.Path{}).Circle(cx, cy, rx*0.82), style.RGBA(0, 0, 0, 0.08))
	})
	var sides ui.Path
	for _, q := range pb.quads {
		sides.MoveTo(x+q[0][0], y+q[0][1]).LineTo(x+q[1][0], y+q[1][1]).LineTo(x+q[2][0], y+q[2][1]).LineTo(x+q[3][0], y+q[3][1]).Close()
	}
	if len(pb.stops) > 0 {
		g := ui.LinearGradient{From: pb.stops[0].Color, To: pb.stops[len(pb.stops)-1].Color, Angle: 90, Stops: pb.stops}
		p.FillPathGradient(&sides, g)
		p.StrokePathGradient(&sides, 0.6, g)
	}
	top := poly(pb.top, x, y)
	p.FillPathGradient(top, ui.LinearGradient{From: m.top[0], To: m.top[1], Angle: 180})
	p.StrokePath(top, 1, m.edge)
	if m.logo != nil {
		s := m.logoSize
		p.Transform(pb.logoT.Around(x, y), func() {
			p.Icon(m.logo, ui.Rect{X: x - s/2, Y: y - s/2, W: s, H: s}, m.logoColor)
		})
	}
}
