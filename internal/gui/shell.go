package gui

import (
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YuanZhe-99/Nextcloud-MyGo/internal/syncd"
	L "github.com/YuanZhe-99/Nextcloud-MyGo/locales"
)

// screen is what the main window shows under its title bar.
type screen int

const (
	screenMain screen = iota
	screenSetup
	screenStatus
)

// screen is first-run setup, the status card while SyncD's state is not
// known, or the sidebar and the pages.
func (a *App) screen() screen {
	switch {
	case a.setupShown():
		return screenSetup
	case !stateKnown(a.snap) && len(a.snap.Accounts) == 0:
		return screenStatus
	}
	return screenMain
}

// view is the main window: the title bar over first-run setup, or over
// the sidebar and the pane of the page chosen; Settings, dialogs and the
// toast above them. It runs once; its regions follow App's state.
func (a *App) view() {
	applyTheme()
	p := pal()
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(p.base), s.TextColor(p.text), s.FontSize(fontBody)).Children(func() {
		a.titleBar()
		a.region(func() any { return a.screen() }, func() {
			switch a.screen() {
			case screenSetup:
				a.setupView()
			case screenStatus:
				a.statusView()
			default:
				ui.Row().Style(s.Grow(1), s.Width(s.Fill), s.Align(s.Stretch), s.Padding(0, 8, 8, 0)).Children(func() {
					a.sidebar()
					a.pane()
				})
			}
		})
		a.toastView()
	})
	a.settingsSheet()
	a.addrDialog()
	a.renameDialog()
	a.confirmDialog()
}

// titleBar is the window's top: the mark and name, a handle that moves
// the window, and Windows' caption buttons drawn by the view.
func (a *App) titleBar() {
	p := pal()
	size := ui.Current().Size()
	ui.Row().Style(s.Height(titleBarH), s.NoShrink(true), s.Width(s.Fill), s.PaddingStart(16), s.Gap(10)).DragWindow().Children(func() {
		mark(20)
		muted("Nextcloud MyGo", fontSmall)
		ui.Spacer()
		caption := func(key string, glyph *ui.SVG, label string, close bool) ui.Element {
			hover, glyphHover := s.Background(p.hover), s.Of()
			if close {
				hover, glyphHover = s.Background(s.Hex("#C42B1C")), s.GroupHover(s.TextColor(s.Hex("#FFFFFF")))
			}
			return ui.ButtonBase().Key(key).Label(label).Tooltip(label).Group().Style(s.Width(46), s.Height(titleBarH), s.Align(s.Center), s.Justify(s.Center), s.Hover(hover)).Children(func() {
				ui.Icon(glyph).Style(s.FontSize(10), s.TextColor(p.text), glyphHover)
			})
		}
		caption("win-min", winMin, L.WindowMinimize(), false).OnClick(func() {
			if a.window != nil {
				a.window.Minimize()
			}
		})
		// The glyph follows the window's size, which maximizing changes.
		maximized := func() bool { size.Get(); return a.window != nil && a.window.IsMaximized() }
		ui.DynamicOn(maximized, func(max bool) {
			glyph, label := winMax, L.WindowMaximize()
			if max {
				glyph, label = winRest, L.WindowRestore()
			}
			caption("win-max", glyph, label, false).MaximizeButton().OnClick(func() {
				switch {
				case a.window == nil:
				case a.window.IsMaximized():
					a.window.Unmaximize()
				default:
					a.window.Maximize()
				}
			})
		})
		caption("win-close", winClose, L.WindowClose(), true).OnClick(func() {
			if a.window != nil {
				a.window.Close()
			}
		})
	})
}

// sidebarKey is what the sidebar shows.
type sidebarKey struct {
	page                 page
	account              string
	accounts, signIn     string
	waiting              int
	overall              overall
	active, activeDetail string
}

// sidebar is the accounts, the pages, Settings and the sync state.
func (a *App) sidebar() {
	a.region(func() any {
		sn := a.snap
		k := sidebarKey{page: a.page, account: a.account, waiting: waitingCount(sn), overall: overallOf(sn)}
		for _, acc := range sn.Accounts {
			k.accounts += acc.ID + "\x00" + acc.DisplayName + "\x00" + acc.User + "\x00" + acc.Server + "\x01"
			if needsSignIn(sn, acc) {
				k.signIn += acc.ID + "\x01"
			}
		}
		k.active, k.activeDetail = a.sidebarStatus()
		return k
	}, a.sidebarView)
}

// sidebarStatus is the line under the overall state: the folder syncing
// and its speed, or the address the chosen account uses.
func (a *App) sidebarStatus() (string, string) {
	sn := a.snap
	if overallOf(sn) == overallSyncing {
		for _, f := range sn.Folders {
			if folderActive(f) {
				sub := f.Name
				if f.BytesPerSecond > 0 {
					sub += " · " + size(f.BytesPerSecond) + "/s"
				}
				return "folder", sub
			}
		}
		return "", ""
	}
	if len(sn.Accounts) > 0 && sn.Daemon.Connected {
		// The account the Network page shows: the first unless chosen.
		if e, _, ok := activeEndpoint(sn, a.account); ok {
			return "address", L.SidebarThrough(e.Name)
		}
	}
	return "", ""
}

// sidebarView is the sidebar as App's state is now.
func (a *App) sidebarView() {
	p := pal()
	sn := a.snap
	ui.Column().Style(s.Width(sidebarW), s.NoShrink(true), s.Padding(4, 12, 12, 12), s.Gap(2)).Label(L.NavOverview()).Children(func() {
		if len(sn.Accounts) > 0 {
			a.sidebarAccounts()
		}
		a.navItem(pageOverview, icHome, L.NavOverview(), 0)
		a.navItem(pageFolders, icFolder, L.NavFolders(), 0)
		a.navItem(pageNetwork, icGlobe, L.NavNetwork(), 0)
		a.navItem(pageActivity, icPulse, L.NavActivity(), waitingCount(sn))
		ui.Spacer()
		sbRow("sb-settings", icGear, L.NavSettings(), false, 0).OnClick(a.act(func() { a.openSettings(spGeneral) }))
		o := overallOf(sn)
		_, sub := a.sidebarStatus()
		ui.ButtonBase().Key("sb-status").Label(o.word()).Style(s.Padding(10), s.Margin(6, 0, 0, 0), s.Radius(radiusCtl), s.BorderColor(p.border), s.BorderWidth(1, 0, 0, 0)).Children(func() {
			ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
				if o == overallSyncing {
					ui.Spinner().Label(o.word()).Style(s.FontSize(12), s.TextColor(o.color(p)))
				} else {
					dot(o.color(p), false)
				}
				ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
					ui.Text(o.word()).Style(s.FontSize(13), s.FontWeight(600))
					if sub != "" {
						muted(sub, fontSmall).Style(s.Ellipsis("…"), s.MaxLines(1))
					}
				})
			})
		}).OnClick(a.act(func() { a.page = pageNetwork }))
	})
}

// sidebarShown is how many accounts the sidebar lists before it counts
// the rest.
const sidebarShown = 4

// sidebarAccounts lists the accounts, each opening Accounts & folders: its
// name and server, or that it needs signing in again.
func (a *App) sidebarAccounts() {
	p := pal()
	sn := a.snap
	list := sn.Accounts
	if len(list) > sidebarShown {
		list = list[:sidebarShown-1]
	}
	ui.Column().Style(s.Width(s.Fill), s.Padding(4), s.Margin(0, 0, 12, 0), s.Gap(2), s.Radius(radiusCard), s.Background(p.pane.Alpha(0.55))).Children(func() {
		for _, acc := range list {
			ui.ButtonBase().Key("sb-acc-"+acc.ID).Label(accountName(acc)).Style(s.Width(s.Fill), s.Padding(6), s.Radius(radiusCtl), s.Hover(s.Background(p.pane.Alpha(0.8)))).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
					avatar(acc, 28)
					ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
						ui.Text(acc.DisplayName).Style(s.FontSize(13), s.FontWeight(600), s.Ellipsis("…"), s.MaxLines(1))
						if needsSignIn(sn, acc) {
							ui.Text(L.SidebarSignIn()).Style(s.FontSize(fontSmall), s.TextColor(p.warn), s.Ellipsis("…"), s.MaxLines(1))
						} else {
							muted(acc.Server, fontSmall).Style(s.Ellipsis("…"), s.MaxLines(1))
						}
					})
				})
			}).OnClick(a.act(func() { a.page, a.account = pageFolders, acc.ID }))
		}
		if more := len(sn.Accounts) - len(list); more > 0 {
			link("sb-acc-more", L.SidebarMoreAccounts(more)).Style(s.Margin(2, 6)).OnClick(a.act(func() { a.page = pageFolders }))
		}
	})
}

// navItem is a page's row in the sidebar, with a count of what waits.
func (a *App) navItem(pg page, icon *ui.SVG, label string, count int) {
	sbRow("nav-"+label, icon, label, a.page == pg, count).OnClick(a.act(func() { a.page = pg }))
}

// sbRow is a row of the sidebar; selected shows the accent's bar.
func sbRow(key string, icon *ui.SVG, label string, selected bool, count int) ui.Element {
	p := pal()
	look := s.Hover(s.Background(p.pane.Alpha(0.5)))
	if selected {
		look = s.Background(p.pane.Alpha(0.9))
	}
	return ui.ButtonBase().Key(key).Label(label).Style(s.Height(36), s.Padding(0, 10), s.Radius(radiusCtl), look).Children(func() {
		if selected {
			ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Top(10), s.Width(3), s.Height(16), s.Radius(2), s.Background(p.accent))
		}
		ui.Row().Style(s.Gap(12), s.Width(s.Fill)).Children(func() {
			ui.Icon(icon).Style(s.FontSize(18))
			t := ui.Text(label).Style(s.Grow(1))
			if selected {
				t.Style(s.FontWeight(600))
			}
			if count > 0 {
				ui.Box().Style(s.MinWidth(20), s.Height(20), s.Padding(0, 6), s.Radius(10), s.Background(p.warn), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Text(itoa(count)).Style(s.FontSize(fontSmall), s.FontWeight(600), s.TextColor(p.onWarn))
				})
			}
		})
	})
}

// avatar is an account's initial in a circle.
func avatar(acc syncd.Account, size float32) {
	p := pal()
	name := acc.DisplayName
	if name == "" {
		name = acc.User
	}
	initial := "?"
	for _, r := range name {
		initial = string(r)
		break
	}
	ui.Box().Style(s.Width(size), s.Height(size), s.NoShrink(true), s.Radius(size/2), s.Background(p.tint), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		ui.Text(initial).Style(s.FontWeight(600), s.TextColor(p.accentText))
	})
}

// banner is the line above a page: sample data, or SyncD not connected.
type banner int

const (
	bannerNone banner = iota
	bannerDemo
	bannerDisconnected
)

// banner is the line the pane shows above its page.
func (a *App) banner() banner {
	switch {
	case a.snap.Daemon.Demo:
		return bannerDemo
	case !a.snap.Daemon.Connected:
		return bannerDisconnected
	}
	return bannerNone
}

// pane is the page chosen, on the rounded pane beside the sidebar.
func (a *App) pane() {
	p := pal()
	ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Background(p.pane), s.BorderWidth(1), s.BorderColor(p.border), s.Radius(radiusCard),
		s.Shadow(s.BoxShadow{Y: 2, Blur: 8, Color: s.RGBA(20, 30, 45, 0.06)}), s.Overflow(s.Clip)).Children(func() {
		a.region(func() any { return a.banner() }, func() {
			switch a.banner() {
			case bannerDemo:
				ui.Row().Style(s.Width(s.Fill), s.Padding(6, 28), s.Gap(8), s.Background(p.subtle), s.BorderColor(p.border), s.BorderWidth(0, 0, 1, 0)).Children(func() {
					ui.Icon(icInfo).Style(s.FontSize(14), s.TextColor(p.muted))
					muted(L.DemoBanner(), fontSmall)
				})
			case bannerDisconnected:
				// The last known lists, never as current (PLAN.md §13.6).
				ui.Row().Style(s.Width(s.Fill), s.Padding(6, 28), s.Gap(8), s.Background(p.warnBg), s.BorderColor(p.warnBorder), s.BorderWidth(0, 0, 1, 0)).Role(ui.RoleStatus).Children(func() {
					ui.Icon(icWarn).Style(s.FontSize(14), s.TextColor(p.warn))
					ui.Text(L.DisconnectedBanner()).Style(s.FontSize(fontSmall), s.Grow(1), s.MinWidth(0))
				})
			}
		})
		ui.DynamicOn(func() page { a.rev.Get(); return a.page }, func(pg page) {
			switch pg {
			case pageFolders:
				a.foldersPage()
			case pageNetwork:
				a.networkPage()
			case pageActivity:
				a.activityPage()
			default:
				a.overviewPage()
			}
		})
	})
}

// statusView stands for the pages while SyncD's state is not known: still
// connecting, or running without its state (a recovery start). Nothing is
// shown as empty or healthy meanwhile (INV-15).
func (a *App) statusView() {
	p := pal()
	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Padding(32)).Children(func() {
		ui.Column().Style(s.MaxWidth(520), s.Gap(14), s.Padding(28), s.Radius(radiusDlg), s.Background(p.pane), s.BorderWidth(1), s.BorderColor(p.border)).Role(ui.RoleStatus).Children(func() {
			a.region(func() any { return a.snap.Daemon.StartupState }, func() {
				d := a.snap.Daemon
				if d.StartupState == "" {
					ui.Row().Style(s.Gap(12)).Children(func() {
						ui.Spinner().Style(s.Width(20), s.Height(20))
						ui.Text(L.DaemonDisconnected()).Style(s.FontSize(fontSection), s.FontWeight(600))
					})
					muted(L.DaemonConnectingHint(), 13).Style(s.Wrap(true))
					return
				}
				ui.Row().Style(s.Gap(12)).Children(func() {
					ui.Icon(icWarn).Style(s.FontSize(22), s.TextColor(p.warn))
					ui.Text(L.StateUnavailableTitle()).Style(s.FontSize(fontSection), s.FontWeight(600), s.Grow(1), s.MinWidth(0))
				})
				muted(startupWord(d.StartupState), 13).Style(s.Wrap(true))
				muted(L.StateUnavailableBody(), 13).Style(s.Wrap(true))
			})
			ui.Row().Style(s.Gap(10)).Children(func() {
				button("st-diag", L.PageDiagnostics(), icLog).OnClick(a.act(func() { a.openSettings(spDiagnostics) }))
				button("st-settings", L.NavSettings(), icGear).OnClick(a.act(func() { a.openSettings(spGeneral) }))
			})
		})
	})
}

// pageHeader is a page's title and the controls at its end.
func pageHeader(title string, actions func()) {
	ui.Row().Style(s.Width(s.Fill), s.Padding(20, 28, 12, 28), s.Gap(12), s.NoShrink(true)).Children(func() {
		ui.Text(title).Style(s.FontSize(fontTitle), s.FontWeight(600), s.Grow(1)).Level(1)
		if actions != nil {
			actions()
		}
	})
}

// pageBody is a page's scrolling content under its header.
func pageBody(key string, fn func()) {
	ui.ScrollView().Key(key).Style(s.Grow(1), s.Width(s.Fill), s.Padding(4, 28, 24, 28), s.Gap(20)).Children(fn)
}

// toastView is the short message at the window's foot.
func (a *App) toastView() {
	p := pal()
	a.region(func() any { return a.toast }, func() {
		if a.toast == "" {
			return
		}
		ui.Box().Style(s.Attach(s.AnchorBottom, s.AnchorBottom), s.Bottom(24), s.Padding(10, 16), s.Radius(radiusCard), s.Background(p.text)).Role(ui.RoleStatus).Children(func() {
			ui.Text(a.toast).Style(s.TextColor(p.pane))
		})
	})
}

// openSettings opens the Settings sheet at a page.
func (a *App) openSettings(pg settingsPage) {
	a.settings.open, a.settings.page = true, pg
	a.settings.query.Set("")
	if pg == spDiagnostics {
		a.loadDiagnostics()
	}
}

// itoa is a count for a badge: more than 99 shows as 99+.
func itoa(n int) string {
	if n > 99 {
		return "99+"
	}
	return strconv.Itoa(n)
}
