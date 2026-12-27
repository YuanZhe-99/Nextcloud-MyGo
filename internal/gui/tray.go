package gui

import (
	"context"
	"fmt"
	"runtime"
	"strconv"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	sharedtray "github.com/YuanZhe-99/MyGo-UI/tray"
	"github.com/YuanZhe-99/Nextcloud-MyGo/internal/syncd"
	L "github.com/YuanZhe-99/Nextcloud-MyGo/locales"
)

// traySpinInterval steps the syncing status indicator through traySyncFrames
// frames (one clockwise revolution per second).
const traySpinInterval = 125 * time.Millisecond

// Tray is the status icon: a click opens the flyout (design/Tray.html),
// a right click the menu. Both act through the same calls as the window.
type Tray struct {
	app        *App
	tray       *mygo.Tray
	flyout     *mygo.Window
	router     *sharedtray.ClickRouter
	menu       *mygo.Menu
	icons      trayIconSet
	state      overall
	frame      int
	hasIcon    bool
	last       string
	spinCancel context.CancelFunc
	offLocale  func()
}

// traySpec returns the tray icon specification for the app's current
// preferences and the bar appearance dark.
func (a *App) traySpec(dark bool) trayIconSpec {
	return trayIconSpec{
		style: normalizeTrayIcon(a.prefs.TrayIcon),
		badge: normalizeTrayBadge(a.prefs.TrayBadge),
		dark:  dark,
		wide:  runtime.GOOS == "darwin",
	}
}

// NewTray makes the status icon (main thread); nil when the desktop has
// no tray, and closing the window then quits.
func (a *App) NewTray() *Tray {
	o := overallOf(a.snap)
	initSet := buildTrayIconSet(a.traySpec(false))
	t, err := mygo.NewTray(mygo.TrayOptions{
		Icon:           initSet.image(o, 0),
		IconIsTemplate: initSet.template,
		ToolTip:        "Nextcloud MyGo",
	})
	if err != nil {
		return nil
	}
	tr := &Tray{app: a, tray: t, icons: initSet}
	tr.router = sharedtray.NewClickRouter(tr.openFlyout, a.hideFlyout, a.Focus, func() bool {
		return tr.flyout != nil && tr.flyout.IsVisible()
	})
	t.OnClick(tr.router.Click)
	t.OnRightClick(tr.openMenu)
	t.OnAppearanceChange(func() { tr.refresh() })
	tr.offLocale = mygo.App.OnLocaleChanged(func(string) { tr.refresh() })
	a.tray = tr
	tr.refresh()
	return tr
}

// refresh updates the icon for the bar's appearance, tray preferences and sync
// state, starts or stops the syncing spinner animation, and rebuilds the menu
// when the state or the language changed (main thread). The flyout follows
// App.rev by itself.
func (t *Tray) refresh() {
	if t == nil || t.tray == nil {
		return
	}
	a := t.app
	spec := a.traySpec(t.tray.Dark())
	rebuilt := false
	if !t.hasIcon || spec != t.icons.spec {
		t.icons = buildTrayIconSet(spec)
		rebuilt = true
	}
	o := overallOf(a.snap)
	if o == overallSyncing {
		t.startSpin()
	} else {
		t.stopSpin()
		t.frame = 0
	}
	if !t.hasIcon || rebuilt || o != t.state {
		t.state = o
		t.hasIcon = true
		_ = t.tray.SetIcon(t.icons.image(o, t.frame), t.icons.template)
	}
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
	t.menu = mygo.NewMenu([]*mygo.MenuItem{
		{Label: o.word(), Disabled: true},
		mygo.Separator(),
		{Label: L.TrayOpen(), Click: func(*mygo.MenuItem, *mygo.Window) { a.Focus() }},
		{Label: pauseLabel, Disabled: !live, Click: func(*mygo.MenuItem, *mygo.Window) { a.togglePause() }},
		{Label: L.ActionCheckNow(), Disabled: !live || a.snap.Daemon.AllPaused, Click: func(*mygo.MenuItem, *mygo.Window) { a.checkAll() }},
		mygo.Separator(),
		{Label: L.NavSettings(), Click: func(*mygo.MenuItem, *mygo.Window) { a.openSettings(spGeneral); a.changed(); a.Focus() }},
		{Label: L.TrayCloseWindow(), Click: func(*mygo.MenuItem, *mygo.Window) { a.QuitWindow() }},
		{Label: L.TrayQuitStop(), Click: func(*mygo.MenuItem, *mygo.Window) { a.QuitAndStop() }},
	})
}

// openMenu attaches the native menu for this click only. A permanently
// attached menu can take the primary click away from the status flyout.
func (t *Tray) openMenu() {
	t.router.RightClick()
	t.refresh()
	t.tray.SetMenu(t.menu)
	defer t.tray.SetMenu(nil)
	t.tray.PopUpMenu()
}

// startSpin begins advancing the syncing badge frame while syncing is active.
func (t *Tray) startSpin() {
	if t == nil || t.spinCancel != nil {
		return
	}
	ctx, cancel := context.WithCancel(t.app.ctx)
	t.spinCancel = cancel
	go func() {
		ticker := time.NewTicker(traySpinInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				mygo.RunOnMain(func() { t.tickSpin(ctx) })
			}
		}
	}()
}

// tickSpin advances the tray spinner by one frame on the main thread without
// waking window views.
func (t *Tray) tickSpin(ctx context.Context) {
	if t == nil || t.tray == nil || ctx.Err() != nil || t.state != overallSyncing {
		return
	}
	t.frame = (t.frame + 1) % traySyncFrames
	_ = t.tray.SetIcon(t.icons.image(t.state, t.frame), t.icons.template)
}

// stopSpin stops any active syncing spinner timer.
func (t *Tray) stopSpin() {
	if t == nil || t.spinCancel == nil {
		return
	}
	t.spinCancel()
	t.spinCancel = nil
}

// stop ends tray background timers during shutdown.
func (t *Tray) stop() {
	if t != nil {
		t.router.Cancel()
		t.stopSpin()
		if t.offLocale != nil {
			t.offLocale()
			t.offLocale = nil
		}
	}
}

// openFlyout opens the status panel after the single-click delay.
func (t *Tray) openFlyout() {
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
		ui.ScrollView().Key("fly-folders").Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Padding(4, 8)).Children(func() {
			a.region(func() any {
				var ids []string
				for _, d := range a.snap.Decisions {
					if d.Kind == syncd.DecisionBulkDeletions {
						f, _ := a.snap.Folder(d.FolderID)
						ids = append(ids, d.ID, folderScope(a.snap, f), strconv.Itoa(d.Count))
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
						flyoutNotice("fly-d-"+d.ID, icShieldWarn, p.warnBg, p.warn, folderScope(sn, f), L.FolderDeletions(d.Count)).OnClick(a.act(func() {
							a.hideFlyout()
							a.openReview(d.FolderID)
							a.Focus()
						}))
					}
					for _, acc := range sn.Accounts {
						if needsSignIn(sn, acc) {
							flyoutNotice("fly-s-"+acc.ID, icKey, s.Color{}, p.muted, L.AttnSignInTitle(accountName(acc)), L.SidebarSignIn()).OnClick(a.act(func() {
								a.hideFlyout()
								a.page, a.account = pageFolders, acc.ID
								a.Focus()
							}))
						}
					}
				})
			})

			muted(L.TrayFolders(), fontSmall).Style(s.FontWeight(s.Bold), s.Padding(6, 8, 2, 8))
			a.each(func() []string { return folderIDs(a.snap) }, func(id string) {
				show(a, func() flyFolder {
					f, _ := a.snap.Folder(id)
					word, col, hollow := folderWord(f, a.snap, p)
					if !a.snap.Daemon.Connected {
						return flyFolder{f.Name, word, col, hollow, false}
					}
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
		ui.Column().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(8), s.Padding(8, 16, 12, 16)).Children(func() {
			button("fly-open", L.TrayOpen(), icTray).Style(s.Width(s.Fill)).OnClick(func() {
				a.hideFlyout()
				a.Focus()
			})
			ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Wrap(true)).Children(func() {
				show(a, func() bool { return a.snap.Daemon.AllPaused }, func(paused bool) {
					label, icon := L.ActionPause(), icPause
					if paused {
						label, icon = L.ActionResume(), icPlay
					}
					button("fly-pause", label, icon).Style(s.Grow(1)).Disabled(follow(a, func() bool { return !a.snap.Daemon.Connected || a.busy["all"] })).OnClick(a.act(a.togglePause))
				})
				button("fly-check", L.ActionCheckNow(), icRefresh).Style(s.Grow(1)).Disabled(follow(a, func() bool { return !a.snap.Daemon.Connected || a.snap.Daemon.AllPaused || a.busy["check"] })).OnClick(a.act(a.checkAll))
			})
		})
		ui.Column().Style(s.Width(s.Fill), s.NoShrink(true), s.Padding(6, 8, 8, 8), s.BorderWidth(1, 0, 0, 0), s.BorderColor(p.border)).Children(func() {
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
	return ui.ButtonBase().Key(key).Label(title+" · "+body).Tooltip(title+" · "+body).Style(s.Width(s.Fill), s.Padding(8), s.Radius(radiusCtl), look).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center)).Children(func() {
			tile(icon, 28, tileBg, tone)
			ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Text(title).Style(s.FontSize(13), s.FontWeight(s.Bold), s.Wrap(true))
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
