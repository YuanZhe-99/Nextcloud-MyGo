package gui

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"strconv"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YuanZhe-99/Nextcloud-MyGo/internal/syncd"
	L "github.com/YuanZhe-99/Nextcloud-MyGo/locales"
)

// Tray is the status icon: a click opens the flyout (design/Tray.html),
// a right click the menu. Both act through the same calls as the window.
type Tray struct {
	app    *App
	tray   *mygo.Tray
	flyout *mygo.Window
	light  bool
	last   string
}

// NewTray makes the status icon (main thread); nil when the desktop has
// no tray, and closing the window then quits.
func (a *App) NewTray() *Tray {
	light := lightTaskbar()
	t, err := mygo.NewTray(mygo.TrayOptions{Icon: trayGlyph(light), IconIsTemplate: true, ToolTip: "Nextcloud MyGo"})
	if err != nil {
		return nil
	}
	tr := &Tray{app: a, tray: t, light: light}
	t.OnClick(tr.toggleFlyout)
	a.tray = tr
	tr.refresh()
	return tr
}

// refresh swaps the glyph for the taskbar's appearance and rebuilds the
// menu when the state or the language changed (main thread). The flyout
// follows App.rev by itself.
func (t *Tray) refresh() {
	if t == nil {
		return
	}
	if light := lightTaskbar(); light != t.light {
		t.light = light
		_ = t.tray.SetIcon(trayGlyph(light), true)
	}
	a := t.app
	o := overallOf(a.snap)
	pauseLabel := L.ActionPauseSync()
	if a.snap.Daemon.AllPaused {
		pauseLabel = L.ActionResumeSync()
	}
	live := a.snap.Daemon.Connected
	key := o.word() + pauseLabel + L.TrayOpen() + strconv.FormatBool(live)
	if key == t.last {
		return
	}
	t.last = key
	t.tray.SetToolTip("Nextcloud MyGo: " + o.word())
	t.tray.SetMenu(mygo.NewMenu([]*mygo.MenuItem{
		{Label: o.word(), Disabled: true},
		mygo.Separator(),
		{Label: L.TrayOpen(), Click: func(*mygo.MenuItem, *mygo.Window) { a.Focus() }},
		{Label: pauseLabel, Disabled: !live, Click: func(*mygo.MenuItem, *mygo.Window) { a.togglePause() }},
		{Label: L.ActionCheckNow(), Disabled: !live, Click: func(*mygo.MenuItem, *mygo.Window) { a.checkAll() }},
		mygo.Separator(),
		{Label: L.TrayCloseWindow(), Click: func(*mygo.MenuItem, *mygo.Window) { a.QuitWindow() }},
		{Label: L.TrayQuitStop(), Click: func(*mygo.MenuItem, *mygo.Window) { a.QuitAndStop() }},
	}))
}

// toggleFlyout opens the flyout by the icon, or closes it.
func (t *Tray) toggleFlyout() {
	if t.flyout != nil && t.flyout.IsVisible() {
		t.flyout.Hide()
		return
	}
	if t.flyout == nil {
		t.flyout = mygo.NewFlyout(mygo.FlyoutOptions{Tray: t.tray, Width: 380, Height: 560, Content: ui.View(t.app.flyoutView)})
	}
	t.flyout.Show()
	t.flyout.Focus()
}

// togglePause pauses every folder, or resumes them.
func (a *App) togglePause() {
	cmd := a.client.PauseAll
	if a.snap.Daemon.AllPaused {
		cmd = a.client.ResumeAll
	}
	a.do("all", cmd, nil)
}

// hideFlyout hides the tray's flyout, where there is one.
func (a *App) hideFlyout() {
	if a.tray != nil && a.tray.flyout != nil {
		a.tray.flyout.Hide()
	}
}

// flyHead is the flyout's state line.
type flyHead struct {
	o   overall
	sub string
}

// flyFolder is a folder's line in the flyout.
type flyFolder struct {
	name, word     string
	col            s.Color
	hollow, active bool
}

// flyoutView is the tray's panel (design/Tray.html), the menu bar's
// popover on macOS: the state, what needs the user, the folders, the
// actions the window has, and Settings, Close window only and Quit and stop
// syncing.
func (a *App) flyoutView() {
	p := pal()
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(p.pane), s.TextColor(p.text), s.FontSize(fontBody)).Children(func() {
		show(a, func() flyHead {
			sn := a.snap
			o := overallOf(sn)
			sub := o.word()
			if len(sn.Accounts) > 0 && sn.Daemon.Connected {
				if e, _, ok := activeEndpoint(sn, sn.Accounts[0].ID); ok {
					sub += " · " + L.SidebarThrough(e.Name)
				}
			}
			return flyHead{o, sub}
		}, func(h flyHead) {
			ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Padding(14, 16, 10, 16), s.Align(s.Center)).Children(func() {
				mark(28)
				ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
					ui.Text("Nextcloud MyGo").Style(s.FontWeight(s.Bold))
					muted(h.sub, fontSmall).Style(s.Ellipsis("…"), s.MaxLines(1))
				})
				statusPill(h.o.word(), h.o.color(p))
			})
		})
		a.region(func() any {
			var ids []string
			for _, d := range a.snap.Decisions {
				if d.Kind == syncd.DecisionBulkDeletions {
					f, _ := a.snap.Folder(d.FolderID)
					ids = append(ids, d.ID, f.Name, itoa(d.Count))
				}
			}
			for _, acc := range a.snap.Accounts {
				if needsSignIn(a.snap, acc) {
					ids = append(ids, acc.ID, accountName(acc))
				}
			}
			return fmt.Sprint(ids)
		}, func() {
			sn := a.snap
			ui.Column().Style(s.Width(s.Fill), s.Padding(0, 8), s.Gap(2)).Children(func() {
				for _, d := range sn.Decisions {
					if d.Kind != syncd.DecisionBulkDeletions {
						continue
					}
					f, _ := sn.Folder(d.FolderID)
					flyoutNotice("fly-d-"+d.ID, icShieldWarn, p.warnBg, p.warn, L.FolderNeedsReview()+": "+f.Name, L.FolderDeletions(d.Count)).OnClick(a.act(func() {
						a.hideFlyout()
						a.page = pageActivity
						a.Focus()
					}))
				}
				for _, acc := range sn.Accounts {
					if needsSignIn(sn, acc) {
						flyoutNotice("fly-s-"+acc.ID, icKey, s.Color{}, p.muted, L.AttnSignInTitle(""), accountName(acc)).OnClick(a.act(func() {
							a.hideFlyout()
							a.page, a.account = pageFolders, acc.ID
							a.Focus()
						}))
					}
				}
			})
		})
		ui.ScrollView().Key("fly-folders").Style(s.Grow(1), s.Width(s.Fill), s.Padding(4, 8)).Children(func() {
			muted(L.TrayFolders(), fontSmall).Style(s.FontWeight(s.Bold), s.Padding(6, 8, 2, 8))
			a.each(func() []string { return folderIDs(a.snap) }, func(id string) {
				show(a, func() flyFolder {
					f, _ := a.snap.Folder(id)
					word, col, hollow := folderWord(f, a.snap, p)
					switch {
					case f.State == syncd.FolderSyncing && f.Phase == syncd.PhaseUploading:
						word = L.TrayUploading()
						if f.BytesPerSecond > 0 {
							word += " · " + size(f.BytesPerSecond) + "/s"
						}
					case f.State == syncd.FolderSyncing && f.Phase == syncd.PhaseDownloading:
						word = L.TrayDownloading()
						if f.BytesPerSecond > 0 {
							word += " · " + size(f.BytesPerSecond) + "/s"
						}
					case f.State == syncd.FolderNeedsReview:
						word = L.TrayWaitingForYou()
					}
					return flyFolder{f.Name, word, col, hollow, folderActive(f)}
				}, func(l flyFolder) {
					ui.Row().Key("fly-f-"+id).Style(s.Width(s.Fill), s.Gap(10), s.Padding(7, 8), s.Radius(radiusCtl), s.Align(s.Center)).Children(func() {
						ui.Icon(icFolder).Style(s.Width(16), s.Height(16), s.TextColor(p.muted))
						ui.Text(l.name).Style(s.FontSize(13), s.Grow(1), s.MinWidth(0), s.Ellipsis("…"), s.MaxLines(1))
						if l.active {
							ui.Spinner().Style(s.Width(10), s.Height(10), s.TextColor(l.col)).Label(l.word)
						} else {
							dot(l.col, l.hollow)
						}
						ui.Text(l.word).Style(s.FontSize(fontSmall), s.TextColor(l.col), s.NoShrink(true))
					})
				})
			})
		})
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Padding(8, 16, 12, 16)).Children(func() {
			button("fly-open", L.TrayOpen(), icTray).Style(s.Grow(1)).OnClick(func() {
				a.hideFlyout()
				a.Focus()
			})
			show(a, func() bool { return a.snap.Daemon.AllPaused }, func(paused bool) {
				label, icon := L.ActionPause(), icPause
				if paused {
					label, icon = L.ActionResume(), icPlay
				}
				button("fly-pause", label, icon).Style(s.Grow(1)).Disabled(follow(a, func() bool { return !a.snap.Daemon.Connected || a.busy["all"] })).OnClick(a.act(a.togglePause))
			})
			button("fly-check", L.ActionCheckNow(), icRefresh).Style(s.Grow(1)).Disabled(follow(a, func() bool { return !a.snap.Daemon.Connected || a.snap.Daemon.AllPaused })).OnClick(a.act(a.checkAll))
		})
		ui.Column().Style(s.Width(s.Fill), s.Padding(6, 8, 8, 8), s.BorderWidth(1, 0, 0, 0), s.BorderColor(p.border)).Children(func() {
			flatButton("fly-settings", icGear, L.NavSettings(), p.text).OnClick(a.act(func() {
				a.hideFlyout()
				a.openSettings(spGeneral)
				a.Focus()
			}))
			flatButton("fly-close", icWinX, L.TrayCloseWindow(), p.text).OnClick(a.QuitWindow)
			flatButton("fly-quit", icPower, L.TrayQuitStop(), p.danger).OnClick(a.QuitAndStop)
		})
	})
}

// flyoutNotice is a row of the flyout for something that needs the user,
// on bg when set.
func flyoutNotice(key string, icon *ui.SVG, bg, tone s.Color, title, body string) ui.Element {
	p := pal()
	look := s.Hover(s.Background(p.hover))
	tileBg := p.tileBg
	if bg.IsSet() {
		look, tileBg = s.Background(bg), bg
	}
	return ui.ButtonBase().Key(key).Label(title).Style(s.Width(s.Fill), s.Padding(8), s.Radius(radiusCtl), look).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center)).Children(func() {
			tile(icon, 28, tileBg, tone)
			ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Text(title).Style(s.FontSize(13), s.FontWeight(s.Bold), s.Ellipsis("…"), s.MaxLines(1))
				muted(body, fontSmall).Style(s.Ellipsis("…"), s.MaxLines(1))
			})
			ui.Icon(icRight).Style(s.Width(14), s.Height(14), s.TextColor(p.muted))
		})
	})
}

// flatButton is a menu-like row of the flyout: an icon and words in fg.
func flatButton(key string, icon *ui.SVG, label string, fg s.Color) ui.Element {
	p := pal()
	return ui.ButtonBase().Key(key).Label(label).Style(s.Width(s.Fill), s.Height(32), s.Padding(0, 8), s.Radius(radiusCtl), s.Hover(s.Background(p.hover))).Children(func() {
		ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
			ui.Icon(icon).Style(s.Width(16), s.Height(16), s.TextColor(fg))
			ui.Text(label).Style(s.FontSize(13), s.TextColor(fg))
		})
	})
}

// trayGlyph is the tray icon: the mark's three rings, white for a dark
// taskbar or black for a light one, 32 pixels square. A placeholder until
// the Nextcloud icon comes from the upstream release.
func trayGlyph(light bool) []byte {
	const n = 32
	img := image.NewNRGBA(image.Rect(0, 0, n, n))
	ink := color.NRGBA{255, 255, 255, 255}
	if light {
		ink = color.NRGBA{0, 0, 0, 255}
	}
	rings := []struct{ x, r float64 }{{5.5, 3.6}, {16, 6}, {26.5, 3.6}}
	for y := range n {
		for x := range n {
			cov := 0.0
			for _, rg := range rings {
				d := math.Hypot(float64(x)+0.5-rg.x, float64(y)+0.5-16) - rg.r
				cov = math.Max(cov, math.Max(0, 1-math.Abs(d)/1.6))
			}
			if cov > 0 {
				c := ink
				c.A = uint8(cov * 255)
				img.SetNRGBA(x, y, c)
			}
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}
