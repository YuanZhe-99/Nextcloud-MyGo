package gui

import (
	"math"
	"runtime"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YuanZhe-99/MyGo-UI/tour"
	"github.com/YuanZhe-99/Nextcloud-MyGo/internal/syncd"
	L "github.com/YuanZhe-99/Nextcloud-MyGo/locales"
)

// The first run's illustrations (doc/en-us/gui.md, "First-run setup"),
// show this computer seen from the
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

// Project the two supported computers once. The marks stay with the host.
var (
	artPlatform = runtime.GOOS
	artPC       = tour.ComputerModel("windows", windowsLogo)
	artMac      = tour.ComputerModel("darwin", appleLogo)
)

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
	size := ui.Current().Size()
	ui.Box().Key("setup-art").Style(style.Width(func() float32 { return min(380, size.Get().Width*.34) }), style.NoShrink(true), style.Height(style.Fill)).DragWindow().Children(func() {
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
		off = tour.Phase(d.p, d.now, artFlowTime, d.st.still) * period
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
	m := artPC
	if artPlatform == "darwin" {
		m = artMac
	}
	m.Draw(d.p, x, y)
	led := m.Indicator()
	d.p.FillPath((&ui.Path{}).Circle(x+led[0], y+led[1], 2.4), artLED)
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
			ph := tour.Phase(d.p, d.now, 3*time.Second, d.st.still) + float32(i)*0.5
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
