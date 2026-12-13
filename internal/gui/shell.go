package gui

import (
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YuanZhe-99/Nextcloud-MyGo/internal/syncd"
	L "github.com/YuanZhe-99/Nextcloud-MyGo/locales"
)

// screen is what the main window shows.
type screen int

const (
	screenMain screen = iota
	screenSetup
	screenStatus
)

// screen is first-run setup, the status pane while SyncD's state is not
// known, or the navigation and the pane.
func (a *App) screen() screen {
	switch {
	case a.setupShown():
		return screenSetup
	case !stateKnown(a.snap) && len(a.snap.Accounts) == 0:
		return screenStatus
	}
	return screenMain
}

// navShape is how the navigation is laid out.
type navShape struct {
	layout string
	rail   bool
}

// view is the main window (doc/en-us/gui.md, "Window"), as Kyokai and
// EasyTier MyGo are: no system title bar; on the window's material the
// navigation — the sidebar, its rail, or top tabs — and one rounded pane
// whose header is the window's title bar. First-run setup and the status
// pane take the window alone. Settings, dialogs and the toast go above.
// It runs once; its regions follow App's state.
func (a *App) view() {
	c := ui.Current()
	p := pal()
	c.Root().Style(s.Background(func() s.Color {
		if c.Vibrancy().Get() {
			return s.Transparent
		}
		return p.base
	}), s.TextColor(p.text), s.FontSize(fontBody))
	a.region(func() any { return a.screen() }, func() {
		switch a.screen() {
		case screenSetup:
			a.setupView()
		case screenStatus:
			a.lonePane(func() {
				a.paneHeader(paneHead{lead: func() { mark(18) }, title: "Nextcloud MyGo"})
				a.statusView()
			})
		default:
			show(a, func() navShape { return navShape{a.prefs.NavLayout, a.prefs.SidebarRail} }, func(n navShape) {
				if n.layout == navTabs {
					ui.Column().Key("shell-top").Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch)).Children(func() {
						a.topBar()
						ui.Column().Key("main").Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Padding(0, paneMargin, paneMargin, paneMargin)).Children(a.pane)
					})
					return
				}
				ui.Row().Key("shell").Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch)).Children(func() {
					if n.rail {
						a.rail()
					} else {
						a.sidebar()
					}
					ui.Column().Key("main").Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Padding(paneMargin, paneMargin, paneMargin, 0),
						s.PaddingTop(func() float32 { return paneTop(titleRoom()) })).Children(a.pane)
				})
			})
		}
	})
	a.toastView()
	a.settingsSheet()
	a.addrDialog()
	a.renameDialog()
	a.confirmDialog()
}

// lonePane is the pane alone on the window's material, as setup and the
// status pane show it; on macOS a strip as wide as the rail keeps the
// traffic lights off it.
func (a *App) lonePane(body func()) {
	p := pal()
	ui.Row().Key("lone").Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch)).Children(func() {
		ui.Show(func() bool { return titleRoom().Left > 0 }, func() {
			ui.Box().Style(s.Width(func() float32 { return railWidth(titleRoom()) }), s.NoShrink(true), s.Height(s.Fill)).DragWindow()
		})
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Padding(paneMargin), s.PaddingTop(func() float32 { return paneTop(titleRoom()) })).Children(func() {
			ui.Column().Key("pane").Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Radius(paneRadius), s.Overflow(s.Clip),
				s.Background(p.pane), s.BorderWidth(1), s.BorderColor(p.border), s.Shadow(paneShadow)).Children(body)
		})
	})
}

// pane is the rounded box beside the navigation, showing the page chosen:
// its header (the window's title bar), the notices about SyncD, and the
// page's body.
func (a *App) pane() {
	p := pal()
	ui.Column().Key("pane").Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Radius(paneRadius), s.Overflow(s.Clip),
		s.Background(p.pane), s.BorderWidth(1), s.BorderColor(p.border), s.Shadow(paneShadow)).Children(func() {
		// An account's pane is made again for another account.
		type shown struct {
			pg      page
			account string
		}
		ui.DynamicOn(func() shown {
			a.rev.Get()
			sh := shown{pg: a.page}
			if a.page == pageFolders || a.page == pageNetwork {
				sh.account = a.account
			}
			return sh
		}, func(sh shown) {
			switch sh.pg {
			case pageFolders, pageNetwork:
				a.accountPane()
			case pageActivity:
				a.activityPage()
			default:
				a.overviewPage()
			}
		})
	})
}

// paneHead is what the pane's header shows: what leads (the page's icon
// or the account's avatar), its title and one line beside it, a status
// pill, and the page's actions before the window buttons.
type paneHead struct {
	lead       func()
	title, sub string
	badge      func()
	actions    func()
}

// paneIsTitleBar tells whether the pane's header is the window's title
// bar: beside the sidebar or its rail, not under the top tabs.
func (a *App) paneIsTitleBar() bool { return a.prefs.NavLayout != navTabs }

// paneHeader is the pane's header, 44 points: what leads, the title and
// its line drag the window, as does the empty room after them (a double
// click maximizes it); then the actions and, while the header is the
// window's title bar on Windows and Linux, the window buttons.
// Notes: beside the sidebar its controls share the macOS traffic lights'
// centre line (paneHeadMetrics); under the top tabs they are centred.
func (a *App) paneHeader(h paneHead) {
	p := pal()
	room := func() ui.TitleBar {
		if !a.paneIsTitleBar() {
			return ui.TitleBar{}
		}
		return titleRoom()
	}
	ui.Row().Key("pane-head").Style(
		s.Height(func() float32 { hh, _, _ := paneHeadMetrics(room()); return hh }),
		s.NoShrink(true), s.Width(s.Fill),
		s.Padding(func() s.Edges {
			_, top, bottom := paneHeadMetrics(room())
			return s.Edges{Top: top, Right: 8, Bottom: bottom, Left: 16}
		}),
		s.Gap(10), s.Align(s.Center),
	).DragWindow().Children(func() {
		ui.Row().Style(s.Gap(10), s.MinWidth(0), s.Align(s.Center), s.Shrink(1)).DragWindow().Children(func() {
			if h.lead != nil {
				h.lead()
			}
			if h.title != "" {
				ui.Text(h.title).Style(s.FontWeight(s.Bold), s.SingleLine(true), s.MaxWidth(paneTitleMax), s.NoShrink(true), s.Ellipsis("…")).Level(1)
			}
			if h.sub != "" {
				ui.Text(h.sub).Style(s.FontSize(fontSmall), s.TextColor(p.muted), s.SingleLine(true), s.MinWidth(0), s.Shrink(1), s.Ellipsis("…"))
			}
		})
		if h.badge != nil {
			h.badge()
		}
		ui.Box().Key("pane-drag").Style(s.Grow(1), s.Height(s.Fill), s.MinWidth(16)).DragWindow()
		if h.actions != nil {
			ui.Row().Key("pane-actions").Style(s.Gap(8), s.Align(s.Center), s.NoShrink(true)).Children(h.actions)
		}
		if a.paneIsTitleBar() {
			a.windowButtons("win", false)
		}
	})
}

// headIcon leads a page's header with its icon.
func headIcon(icon *ui.SVG) func() {
	return func() { ui.Icon(icon).Style(s.Width(navIcon), s.Height(navIcon), s.TextColor(pal().text)) }
}

// sidebar lists what the pane can show (doc/en-us/gui.md, "Sidebar"):
// Hide the sidebar and + at the top, after the traffic lights on macOS and
// on their centre line; Home with the mark; Accounts and how many, a row
// per account; and at the foot Activity with what waits, the appearance,
// Settings, and the overall state.
func (a *App) sidebar() {
	ui.Column().Key("sidebar").Style(s.Width(sidebarW), s.NoShrink(true), s.Height(s.Fill), s.Padding(10, 12, 8, 12), s.Gap(2),
		s.PaddingTop(func() float32 {
			if titleRoom().Bottom > 0 {
				return 0
			}
			return 10
		})).Children(func() {
		ui.Row().Key("sb-top").Style(
			s.Height(func() float32 { h, _, _ := titleBarMetrics(titleRoom(), sbTopH, paneButton); return h }),
			s.NoShrink(true), s.Gap(4), s.Align(s.Center),
			s.Padding(func() s.Edges {
				tb := titleRoom()
				_, top, bottom := titleBarMetrics(tb, sbTopH, paneButton)
				left := float32(2)
				if tb.Left > 0 {
					left = max(tb.Left+8-12, 0)
				}
				return s.Edges{Top: top, Bottom: bottom, Left: left}
			}),
		).DragWindow().Children(func() {
			iconButton("sb-hide", icSidebar, L.SidebarHide(), false).OnClick(a.act(func() { a.setRail(true) }))
			a.addButton("sb-add")
			ui.Box().Style(s.Grow(1), s.Height(s.Fill)).DragWindow()
		})
		a.region(func() any { return a.page == pageOverview }, func() {
			a.homeRow()
		})
		a.region(func() any { return len(a.snap.Accounts) }, func() {
			p := pal()
			if len(a.snap.Accounts) == 0 {
				return
			}
			ui.Row().Style(s.Padding(14, 12, 6, 12)).Children(func() {
				ui.Text(L.SidebarAccounts()).Style(s.FontSize(fontSmall), s.FontWeight(s.Bold), s.TextColor(p.muted), s.Grow(1))
				muted(strconv.Itoa(len(a.snap.Accounts)), fontSmall)
			})
		})
		ui.ScrollView().Key("sb-list").Style(s.Grow(1), s.Width(s.Fill), s.Gap(2)).Children(func() {
			a.each(func() []string { return accountIDs(a.snap) }, func(id string) {
				show(a, func() accountRow { return a.accountRowOf(id) }, func(r accountRow) { a.sidebarAccount(r) })
			})
		})
		ui.Row().Key("sb-foot").Style(s.NoShrink(true), s.Gap(2), s.Align(s.Center), s.Padding(8, 0, 0, 0)).Children(func() {
			a.footButtons("sb")
			ui.Box().Style(s.Grow(1))
			a.statusChip("sb-status")
		})
	})
}

// homeRow is Home's row at the sidebar's top, with the mark.
func (a *App) homeRow() {
	p := pal()
	on := a.page == pageOverview
	look := s.Hover(s.Background(p.hover))
	if on {
		look = s.Of(s.Background(p.pane), s.Shadow(paneShadow), s.Checked(s.Background(p.pane), s.TextColor(p.text)))
	}
	ui.ButtonBase().Key("sb-home").Label(L.NavHome()).Selected(on).Style(s.Height(40), s.Width(s.Fill), s.Radius(10), s.Padding(0, 10), s.Margin(2, 0, 0, 0), look).Children(func() {
		ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
			mark(20)
			t := ui.Text(L.NavHome())
			if on {
				t.Style(s.FontWeight(s.Bold))
			}
		})
	}).OnClick(a.act(func() { a.page = pageOverview }))
}

// accountRow is what an account's row in the navigation shows.
type accountRow struct {
	id, title, name, sub string
	initial              string
	col                  s.Color
	hollow, warn, active bool
}

// accountIDs are the accounts' IDs in SyncD's order.
func accountIDs(sn syncd.Snapshot) []string {
	ids := make([]string, len(sn.Accounts))
	for i, acc := range sn.Accounts {
		ids[i] = acc.ID
	}
	return ids
}

// accountRowOf is an account's row: its server (with the user where two
// accounts share a server), the state's dot, and the state in words with
// the address it uses.
func (a *App) accountRowOf(id string) accountRow {
	p := pal()
	sn := a.snap
	acc, _ := sn.Account(id)
	r := accountRow{id: id, title: acc.Server, name: accountName(acc), initial: initialOf(acc), active: (a.page == pageFolders || a.page == pageNetwork) && a.account == id}
	for _, o := range sn.Accounts {
		if o.ID != id && o.Server == acc.Server {
			r.title = r.name
		}
	}
	o := overallFor(sn, id)
	r.col = o.color(p)
	r.sub = o.word()
	switch {
	case o == overallUnknown:
	case needsSignIn(sn, acc):
		r.sub, r.warn = L.SidebarSignIn(), true
	default:
		if e, _, ok := activeEndpoint(sn, id); ok && sn.Daemon.Connected {
			r.sub += " · " + e.Name
		}
		r.warn = o == overallNeedsYou
	}
	return r
}

// initialOf is an account's initial for its avatar.
func initialOf(acc syncd.Account) string {
	name := acc.DisplayName
	if name == "" {
		name = acc.User
	}
	for _, r := range name {
		return string(r)
	}
	return "?"
}

// sidebarAccount is an account's row: its avatar with the state's dot,
// its server, and its state in words. The account shown stands out.
func (a *App) sidebarAccount(r accountRow) {
	p := pal()
	look := s.Hover(s.Background(p.hover))
	if r.active {
		look = s.Of(s.Background(p.pane), s.Shadow(paneShadow), s.Checked(s.Background(p.pane), s.TextColor(p.text)))
	}
	ui.ButtonBase().Key("sb-acc-"+r.id).Label(r.name).Tooltip(r.name).Selected(r.active).Style(s.Height(sbRowH), s.Width(s.Fill), s.Radius(10), s.Padding(0, 10), look).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center)).Children(func() {
			accountAvatar(r, 28, r.active)
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
				t := ui.Text(r.title).Style(s.SingleLine(true), s.Ellipsis("…"))
				if r.active {
					t.Style(s.FontWeight(s.Bold))
				}
				sub := ui.Text(r.sub).Style(s.FontSize(fontSmall), s.TextColor(p.muted), s.SingleLine(true), s.Ellipsis("…"))
				if r.warn {
					sub.Style(s.TextColor(p.warn))
				}
			})
		})
	}).OnClick(a.act(func() { a.openAccount(r.id) }))
}

// accountAvatar is an account's initial in a circle, the state's dot on its
// corner ringed in what it sits on (the pane while it is shown).
func accountAvatar(r accountRow, size float32, onPane bool) {
	p := pal()
	ring := p.base
	if onPane {
		ring = p.pane
	}
	bg, fg := p.tint, p.accentText
	if r.warn {
		bg, fg = p.warnBg, p.warn
	}
	ui.Box().Style(s.Width(size), s.Height(size), s.NoShrink(true), s.Radius(size/2), s.Background(bg), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		ui.Text(r.initial).Style(s.FontSize(size*0.45), s.FontWeight(s.Bold), s.TextColor(fg))
		look := s.Background(r.col)
		if r.hollow {
			look = s.Of(s.Background(ring), s.BorderColor(r.col))
		}
		ui.Box().Style(s.Position(s.Absolute), s.Right(-2), s.Bottom(-2), s.Width(10), s.Height(10), s.Radius(5), s.BorderWidth(2), s.BorderColor(ring), look)
	})
}

// openAccount shows an account's pane at its folders, or keeps the tab
// shown when it is already an account's.
func (a *App) openAccount(id string) {
	a.account = id
	if a.page != pageFolders && a.page != pageNetwork {
		a.page = pageFolders
	}
}

// addButton is + : a menu to add an account (where SyncD supports one
// more) or a folder to the account shown, else the first.
func (a *App) addButton(key string) {
	iconButton(key, icPlus, L.AddMenu(), false).PopoverMenuButton(func(m *ui.Menu) {
		can := a.canAddAccount()
		item := m.Item(L.ActionAddAccount()).Disabled(!can)
		if !can {
			item.Tooltip(L.OneAccountOnly())
		}
		item.OnClick(a.act(a.startSetup))
		id := a.account
		if id == "" && len(a.snap.Accounts) > 0 {
			id = a.snap.Accounts[0].ID
		}
		acc, ok := a.snap.Account(id)
		m.Item(L.ActionAddFolder()).Disabled(!ok || !a.snap.Daemon.Connected || needsSignIn(a.snap, acc)).OnClick(a.act(func() { a.startAddFolders(id) }))
	})
}

// footButtons are the navigation's Activity (with how many wait), the
// appearance and Settings.
func (a *App) footButtons(key string) {
	show(a, func() [2]int {
		on := 0
		if a.page == pageActivity {
			on = 1
		}
		return [2]int{waitingCount(a.snap), on}
	}, func(k [2]int) {
		p := pal()
		ui.Box().Children(func() {
			iconButton(key+"-activity", icClock, L.NavActivity(), k[1] == 1).OnClick(a.act(func() { a.page = pageActivity }))
			if k[0] > 0 {
				ui.Box().Style(s.Position(s.Absolute), s.Top(-3), s.Right(-4), s.MinWidth(16), s.Height(16), s.Padding(0, 4), s.Radius(8), s.Background(s.Palette.Warning),
					s.BorderWidth(2), s.BorderColor(p.base), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Text(itoa(k[0])).Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(p.onWarn))
				})
			}
		})
	})
	show(a, func() string { return a.prefs.Theme }, func(theme string) {
		icon, next := icContrast, "light"
		switch theme {
		case "light":
			icon, next = icSun, "dark"
		case "dark":
			icon, next = icMoon, "system"
		}
		iconButton(key+"-theme", icon, L.Appearance(), false).OnClick(a.act(func() { a.setTheme(next) }))
	})
	iconButton(key+"-settings", icGear, L.NavSettings(), false).OnClick(a.act(func() { a.openSettings(spGeneral) }))
}

// setTheme keeps and applies an appearance: "system", "light" or "dark".
func (a *App) setTheme(theme string) {
	pr := a.prefs
	pr.Theme = theme
	a.setPrefs(pr)
	ApplyTheme(theme)
}

// statusChip is the overall state as a dot and a word, which opens Home.
func (a *App) statusChip(key string) {
	show(a, func() overall { return overallOf(a.snap) }, func(o overall) {
		p := pal()
		ui.ButtonBase().Key(key).Label(o.word()).Style(s.Height(28), s.Padding(0, 8), s.Radius(6), s.Hover(s.Background(p.hover)), s.NoShrink(true)).Children(func() {
			ui.Row().Style(s.Gap(7), s.Align(s.Center)).Children(func() {
				dot(o.color(p), false)
				ui.Text(o.word()).Style(s.FontSize(fontSmall), s.TextColor(p.muted), s.NoWrap(true))
			})
		}).OnClick(a.act(func() { a.page = pageOverview }))
	})
}

// setRail folds the sidebar to its icons, or unfolds it, and keeps it.
func (a *App) setRail(on bool) {
	pr := a.prefs
	pr.SidebarRail = on
	a.setPrefs(pr)
}

// rail is the sidebar folded to its icons: show the sidebar and +, Home,
// an avatar per account (its name and state in the tooltip), then
// Activity, the appearance, Settings and the overall state's dot. On macOS
// it is as wide as the traffic lights' room and its first control starts
// just under them.
func (a *App) rail() {
	p := pal()
	ui.Column().Key("rail").Style(s.Width(func() float32 { return railWidth(titleRoom()) }), s.NoShrink(true), s.Height(s.Fill), s.Padding(10, 0), s.Gap(6), s.Align(s.Center),
		s.PaddingTop(func() float32 {
			if tb := titleRoom(); tb.Bottom > 0 {
				return tb.Bottom + 6
			}
			return 10
		})).DragWindow().Children(func() {
		iconButton("rail-show", icSidebar, L.SidebarShow(), false).OnClick(a.act(func() { a.setRail(false) }))
		a.addButton("rail-add")
		ui.Box().Style(s.Width(24), s.Height(1), s.NoShrink(true), s.Margin(4, 0), s.Background(p.border))
		a.region(func() any { return a.page == pageOverview }, func() {
			on := a.page == pageOverview
			look := s.Hover(s.Background(p.hover))
			if on {
				look = s.Of(s.Background(p.pane), s.Shadow(paneShadow), s.Checked(s.Background(p.pane), s.TextColor(p.text)))
			}
			ui.ButtonBase().Key("rail-home").Label(L.NavHome()).Tooltip(L.NavHome()).Selected(on).Style(s.Width(36), s.Height(36), s.Radius(10), s.Align(s.Center), s.Justify(s.Center), look).
				Children(func() { mark(20) }).OnClick(a.act(func() { a.page = pageOverview }))
		})
		ui.ScrollView().Key("rail-list").Style(s.Grow(1), s.Gap(6), s.Align(s.Center)).Children(func() {
			a.each(func() []string { return accountIDs(a.snap) }, func(id string) {
				show(a, func() accountRow { return a.accountRowOf(id) }, func(r accountRow) {
					look := s.Hover(s.Background(p.hover))
					if r.active {
						look = s.Of(s.Background(p.pane), s.Shadow(paneShadow), s.Checked(s.Background(p.pane), s.TextColor(p.text)))
					}
					tip := r.name + " — " + r.sub
					ui.ButtonBase().Key("rail-acc-"+id).Label(r.name).Tooltip(tip).Selected(r.active).Style(s.Width(36), s.Height(36), s.Radius(10), s.Align(s.Center), s.Justify(s.Center), look).
						Children(func() { accountAvatar(r, 28, r.active) }).OnClick(a.act(func() { a.openAccount(id) }))
				})
			})
		})
		a.footButtons("rail")
		show(a, func() overall { return overallOf(a.snap) }, func(o overall) {
			ui.ButtonBase().Key("rail-status").Label(o.word()).Tooltip(o.word()).Style(s.Width(36), s.Height(36), s.Radius(10), s.Align(s.Center), s.Justify(s.Center), s.Hover(s.Background(p.hover))).
				Children(func() { dot(o.color(p), false) }).OnClick(a.act(func() { a.page = pageOverview }))
		})
	})
}

// topBar is the navigation as a bar across the window's top (Settings ›
// General › Navigation): +, Home and a tab per account, then Activity, the
// appearance, Settings, the overall state and, on Windows and Linux, the
// window's buttons. On macOS it starts after the traffic lights. The bar
// and its empty room move the window.
func (a *App) topBar() {
	p := pal()
	ui.Row().Key("topbar").Style(
		s.Height(func() float32 { h, _, _ := titleBarMetrics(titleRoom(), topBarH, 30); return h }),
		s.Width(s.Fill), s.NoShrink(true), s.Gap(4), s.Align(s.Center),
		s.Padding(func() s.Edges {
			tb := titleRoom()
			_, top, bottom := titleBarMetrics(tb, topBarH, 30)
			left := float32(10)
			if tb.Left > 0 {
				left = tb.Left + 8
			}
			return s.Edges{Top: top, Bottom: bottom, Left: left, Right: paneMargin}
		}),
	).DragWindow().Children(func() {
		a.addButton("tab-add")
		pillLook := func(on bool) s.Attr {
			if on {
				return s.Of(s.Background(p.pane), s.BorderColor(p.border), s.Shadow(paneShadow), s.Checked(s.Background(p.pane), s.TextColor(p.text)))
			}
			return s.Hover(s.Background(p.hover))
		}
		ui.ScrollView().Key("tab-strip").Style(s.Overflow(s.ScrollX), s.Shrink(1), s.MinWidth(0), s.Height(s.Fill)).Children(func() {
			ui.Row().Key("tab-list").Style(s.Height(s.Fill), s.Align(s.Center), s.Gap(4)).Children(func() {
				a.region(func() any { return a.page == pageOverview }, func() {
					on := a.page == pageOverview
					ui.ButtonBase().Key("tab-home").Label(L.NavHome()).Selected(on).Style(s.Height(30), s.Padding(0, 10), s.Radius(radiusCtl), s.BorderWidth(1), s.BorderColor(s.Transparent), pillLook(on)).Children(func() {
						ui.Row().Style(s.Gap(7), s.Align(s.Center)).Children(func() {
							mark(16)
							t := ui.Text(L.NavHome()).Style(s.FontSize(13))
							if on {
								t.Style(s.FontWeight(s.Bold))
							}
						})
					}).OnClick(a.act(func() { a.page = pageOverview }))
				})
				a.each(func() []string { return accountIDs(a.snap) }, func(id string) {
					show(a, func() accountRow { return a.accountRowOf(id) }, func(r accountRow) {
						ui.ButtonBase().Key("tab-acc-"+id).Label(r.name).Tooltip(r.sub).Selected(r.active).Style(s.Height(30), s.Padding(0, 10), s.Radius(radiusCtl), s.BorderWidth(1), s.BorderColor(s.Transparent), pillLook(r.active)).Children(func() {
							ui.Row().Style(s.Gap(7), s.Align(s.Center)).Children(func() {
								accountAvatar(r, 18, r.active)
								t := ui.Text(r.title).Style(s.FontSize(13), s.SingleLine(true), s.MaxWidth(180), s.Ellipsis("…"))
								if r.active {
									t.Style(s.FontWeight(s.Bold))
								} else {
									t.Style(s.TextColor(p.muted))
								}
							})
						}).OnClick(a.act(func() { a.openAccount(id) }))
					})
				})
			})
		})
		ui.Box().Style(s.Grow(1), s.MinWidth(24), s.Height(s.Fill)).DragWindow()
		a.footButtons("tab")
		a.statusChip("tab-status")
		a.windowButtons("win-top", false)
	})
}

// banner is the notice a page shows under its header: sample data, or
// SyncD not connected.
type banner int

const (
	bannerNone banner = iota
	bannerDemo
	bannerDisconnected
)

// banner is the notice the pane shows under its header.
func (a *App) banner() banner {
	switch {
	case a.snap.Daemon.Demo:
		return bannerDemo
	case !a.snap.Daemon.Connected:
		return bannerDisconnected
	}
	return bannerNone
}

// banners are the notices about SyncD under the pane's header: the last
// known lists are never shown as current (PLAN.md §13.6).
func (a *App) banners() {
	p := pal()
	a.region(func() any { return a.banner() }, func() {
		switch a.banner() {
		case bannerDemo:
			ui.Row().Style(s.Width(s.Fill), s.Padding(0, 24, 8, 24), s.NoShrink(true)).Children(func() {
				notice(false, icInfo, p.subtle, p.border, p.muted, L.DemoBanner(), "", nil)
			})
		case bannerDisconnected:
			ui.Row().Style(s.Width(s.Fill), s.Padding(0, 24, 8, 24), s.NoShrink(true)).Role(ui.RoleStatus).Children(func() {
				notice(false, icCloudOff, p.warnBg, p.warnBorder, p.warn, L.DisconnectedBanner(), "", nil)
			})
		}
	})
}

// statusView stands for the pages while SyncD's state is not known: still
// connecting, or running without its state (a recovery start). Nothing is
// shown as empty or healthy meanwhile (INV-15).
func (a *App) statusView() {
	p := pal()
	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Padding(32)).Children(func() {
		ui.Column().Style(s.MaxWidth(520), s.Gap(14), s.Padding(24), s.Radius(radiusCard), s.Background(p.subtle), s.BorderWidth(1), s.BorderColor(p.border)).Role(ui.RoleStatus).Children(func() {
			a.region(func() any { return a.snap.Daemon.StartupState }, func() {
				d := a.snap.Daemon
				if d.StartupState == "" {
					ui.Row().Style(s.Gap(12)).Children(func() {
						ui.Spinner().Style(s.Width(20), s.Height(20))
						ui.Text(L.DaemonDisconnected()).Style(s.FontSize(fontSection), s.FontWeight(s.Bold))
					})
					muted(L.DaemonConnectingHint(), 13).Style(s.Wrap(true))
					return
				}
				ui.Row().Style(s.Gap(12)).Children(func() {
					roundTile(icWarn, 36, p.warnBg, p.warn, s.Color{})
					ui.Text(L.StateUnavailableTitle()).Style(s.FontSize(fontSection), s.FontWeight(s.Bold), s.Grow(1), s.MinWidth(0))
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

// pageBody is a page's scrolling content under its header and notices, no
// wider than 1120 points.
func pageBody(key string, fn func()) {
	ui.ScrollView().Key(key).Style(s.Grow(1), s.Width(s.Fill), s.Padding(4, 24, 28, 24), s.Align(s.Center)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.MaxWidth(1120), s.Gap(16)).Children(fn)
	})
}

// toastView is a passing message at the window's foot: a card with
// rounded corners and a shadow, above Settings and dialogs.
func (a *App) toastView() {
	p := pal()
	a.region(func() any { return a.toast }, func() {
		if a.toast == "" {
			return
		}
		ui.Overlay(func() {
			ui.Box().Style(s.Attach(s.AnchorBottom, s.AnchorBottom), s.Bottom(20), s.MaxWidth(520), s.Padding(10, 16), s.Radius(10), s.Background(p.pane),
				s.BorderWidth(1), s.BorderColor(p.border), s.Shadow(s.BoxShadow{Y: 8, Blur: 28, Color: s.RGBA(0, 0, 0, 0.18)})).Role(ui.RoleStatus).Children(func() {
				ui.Text(a.toast).Style(s.Wrap(true))
			})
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
