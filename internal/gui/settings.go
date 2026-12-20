package gui

import (
	"context"
	"fmt"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YuanZhe-99/MyGo-UI/forms"
	"github.com/YuanZhe-99/Nextcloud-MyGo/internal/syncd"
	"github.com/YuanZhe-99/Nextcloud-MyGo/internal/version"
	L "github.com/YuanZhe-99/Nextcloud-MyGo/locales"
)

type settingsPage int

// Settings' pages, in the order of its list.
const (
	spGeneral settingsPage = iota
	spNotifications
	spSync
	spNetwork
	spAbout
	spDiagnostics
)

// settingsState is the Settings sheet while open; query is what its
// search field holds.
type settingsState struct {
	open  bool
	page  settingsPage
	query *ui.Signal[string]
}

// settingDef is one setting as search finds it.
type settingDef struct {
	page    settingsPage
	words   func() string
	macOnly bool
}

// settingsIndex is every setting's words, for search.
var settingsIndex = []settingDef{
	{page: spGeneral, words: func() string { return L.Language() + " " + L.LanguageHint() }},
	{page: spGeneral, words: func() string { return L.Appearance() + " " + L.ThemeDark() + " " + L.ThemeLight() }},
	{page: spGeneral, words: func() string { return L.NavigationRow() + " " + L.NavigationHint() }},
	{page: spGeneral, words: func() string {
		return platformText(L.TrayIconRow, L.MenuBarIconRow) + " " + platformText(L.TrayIconHint, L.MenuBarIconHint) + " " +
			platformText(L.TrayIconAuto, L.TrayIconAutoMac) + " " + L.TrayIconWhite() + " " + L.TrayIconColor()
	}},
	{page: spGeneral, words: func() string {
		return L.TrayBadgeRow() + " " + L.TrayBadgeHint() + " " + L.TrayBadgeColor() + " " + L.TrayBadgeFollow()
	}},
	{page: spGeneral, words: func() string { return L.OpenAtSignIn() + " " + platformText(L.OpenAtSignInHint, L.OpenAtSignInHintMac) }},
	{page: spGeneral, words: func() string { return L.StartInTray() + " " + L.StartInTrayHint() }},
	{page: spGeneral, words: func() string { return L.CloseButton() + " " + L.CloseButtonHint() }},
	{page: spGeneral, words: func() string { return L.HideDock() + " " + L.HideDockHint() }, macOnly: true},
	{page: spGeneral, words: func() string { return L.AddAnotherAccount() }},
	{page: spNotifications, words: func() string {
		return L.NotifyDecisions() + " " + L.NotifySignIn() + " " + L.NotifyConflicts() + " " + L.NotifyUpdates()
	}},
	{page: spSync, words: func() string { return L.PauseEverything() + " " + L.DeletionProtection() }},
	{page: spNetwork, words: func() string { return L.NetworkSettingsRow() + " " + L.NetworkSettingsHint() }},
	{page: spAbout, words: func() string {
		return L.SectionUpdates() + " " + L.CheckDaily() + " " + L.AutoInstall() + " " + L.LicenseRow() + " " + L.ActionSourceCode()
	}},
	{page: spDiagnostics, words: func() string {
		return strings.Join([]string{L.SyncServiceRow(), L.SupportBundle(), L.ActionRetryStartup(), L.ActionReconnect(), L.ActionRestartService()}, " ")
	}},
}

// pageName is a Settings page's title.
func (pg settingsPage) name() string {
	switch pg {
	case spNotifications:
		return L.PageNotifications()
	case spSync:
		return L.PageSync()
	case spNetwork:
		return L.PageNetwork()
	case spAbout:
		return L.PageAbout()
	case spDiagnostics:
		return L.PageDiagnostics()
	}
	return L.PageGeneral()
}

// matches tells which pages hold a setting with every word of query.
func matches(query string) map[settingsPage]bool {
	hits := forms.Search(settingsIndex, query, func(d settingDef) (string, string) {
		return d.page.name(), d.words()
	})
	out := map[settingsPage]bool{}
	for _, d := range hits {
		if !d.macOnly || runtime.GOOS == "darwin" {
			out[d.page] = true
		}
	}
	return out
}

// settingsSheet is Settings over the dimmed window: search and the pages
// on the left, the page on the right (design/Settings.html).
func (a *App) settingsSheet() {
	p := pal()
	show(a, func() bool { return a.settings.open }, func(shown bool) {
		if !shown {
			return
		}
		open := ui.NewSignal(true)
		forms.SettingsSheet(open, a.act(func() { a.settings.open = false }), func(backdrop, panel ui.Element) {
			backdrop.Style(s.Background(p.scrim), s.Padding(sheetTop, sheetX, sheetBottom, sheetX))
			panel.Style(s.Width(s.Fill), s.Height(s.Fill), s.Radius(radiusDlg), s.Background(p.pane),
				s.Shadow(sheetShadow), s.Overflow(s.Clip)).Label(L.SettingsTitle()).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Height(52), s.NoShrink(true), s.Padding(0, 12, 0, 20), s.BorderWidth(0, 0, 1, 0), s.BorderColor(p.border)).Children(func() {
					ui.Text(L.SettingsTitle()).Style(s.FontSize(fontSection), s.FontWeight(s.Bold), s.Grow(1)).Level(1)
					iconButton("set-close", icClose, L.WindowClose(), false).OnClick(func() { open.Set(false) })
				})
				ui.Row().Style(s.Grow(1), s.Width(s.Fill), s.Align(s.Stretch), s.MinHeight(0)).Children(func() {
					a.settingsNav()
					ui.ScrollView().Key("set-page").Style(s.Grow(1), s.MinWidth(0), s.Padding(26, 32, 32, 32), s.Align(s.Center)).Children(func() {
						ui.Column().Style(s.Width(s.Fill), s.MaxWidth(720), s.Gap(18)).Children(func() {
							a.region(func() any { return a.settings.page }, a.settingsPageView)
						})
					})
				})
			})
		})
		a.scrimWindowButtons("set-win", open)
	})
}

// settingsNav is search and the list of pages, or the pages search found.
// The field stays outside the list, so typing never makes it again.
func (a *App) settingsNav() {
	p := pal()
	ui.Column().Style(s.Width(240), s.NoShrink(true), s.Padding(14, 12), s.Gap(2), s.BorderWidth(0, 1, 0, 0), s.BorderColor(p.border)).Children(func() {
		ui.SearchField(a.settings.query).Placeholder(L.SearchSettings()).Key("set-search").Style(s.Margin(0, 0, 6, 0))
		a.region(func() any {
			return fmt.Sprint(a.settings.page, a.settings.query.Get(), a.upd.available != nil)
		}, func() {
			query := a.settings.query.Peek()
			found := matches(query)
			item := func(pg settingsPage, icon *ui.SVG, dotted bool) {
				if query != "" && !found[pg] {
					return
				}
				on := a.settings.page == pg
				look := s.Hover(s.Background(p.hover))
				fg := p.muted
				if on {
					look, fg = s.Of(s.Background(p.subtle), s.Checked(s.Background(p.subtle), s.TextColor(p.text))), p.text
				}
				ui.ButtonBase().Key("set-nav-"+itoa(int(pg))).Label(pg.name()).Selected(on).Style(s.Height(32), s.Padding(0, 10), s.Radius(radiusCtl), look).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center)).Children(func() {
						ui.Icon(icon).Style(s.Width(16), s.Height(16), s.TextColor(fg))
						t := ui.Text(pg.name()).Style(s.Grow(1), s.TextColor(fg))
						if on {
							t.Style(s.FontWeight(s.Bold))
						}
						if dotted {
							dot(p.accent, false)
						}
					})
				}).OnClick(a.act(func() {
					a.settings.page = pg
					if pg == spDiagnostics {
						a.loadDiagnostics()
					}
				}))
			}
			group := func(name string) {
				if query == "" {
					muted(name, fontSmall).Style(s.FontWeight(s.Bold), s.Padding(14, 10, 6, 10))
				}
			}
			if query != "" && len(found) == 0 {
				muted(L.NoSettingsFound(), 13).Style(s.Padding(6, 10))
			}
			group(L.GroupPreferences())
			item(spGeneral, icGear, false)
			item(spNotifications, icBell, false)
			group(platformText(L.GroupThisPC, L.ThisMac))
			item(spSync, icDrive, false)
			item(spNetwork, icGlobe, false)
			item(spDiagnostics, icLog, false)
			group("Nextcloud MyGo")
			item(spAbout, icInfo, a.upd.available != nil)
		})
	})
}

// settingsPageView is the page chosen: a title and a sentence, then its
// sections of rows.
func (a *App) settingsPageView() {
	head := func(about string) {
		ui.Column().Style(s.Gap(4), s.Width(s.Fill)).Children(func() {
			ui.Text(a.settings.page.name()).Style(s.FontSize(fontTitle), s.FontWeight(s.Bold)).Level(2)
			muted(about, fontBody)
		})
	}
	switch a.settings.page {
	case spNotifications:
		head(platformText(L.NotificationsAbout, L.NotificationsAboutMac))
		a.notificationsPage()
	case spSync:
		head(L.SyncAbout())
		a.syncSettingsPage()
	case spNetwork:
		head(L.NetworkSettingsAbout())
		section("", func(r *rows) {
			r.row("set-net", icGlobe, L.NetworkSettingsRow(), L.NetworkSettingsHint(), func() {
				button("set-net-open", L.ActionOpenNetwork(), nil).OnClick(a.act(func() {
					a.settings.open, a.page = false, pageNetwork
					if _, ok := a.snap.Account(a.account); !ok && len(a.snap.Accounts) > 0 {
						a.account = a.snap.Accounts[0].ID
					}
				}))
			})
		})
	case spAbout:
		head(L.AboutAbout())
		a.aboutPage()
	case spDiagnostics:
		head(L.DiagnosticsAbout())
		a.diagnosticsPage()
	default:
		head(L.GeneralAbout())
		a.generalPage()
	}
}

// rows builds a section's rounded list of rows.
type rows struct {
	n int
}

// row is an icon tile, a title over one sentence, and its control.
func (r *rows) row(key string, icon *ui.SVG, title, hint string, control func()) {
	p := pal()
	look := s.Of()
	if r.n > 0 {
		look = s.Of(s.BorderWidth(1, 0, 0, 0), s.BorderColor(p.border))
	}
	r.n++
	ui.Row().Key(key).Style(s.Width(s.Fill), s.Gap(14), s.Padding(12, 16), s.MinHeight(56), s.Align(s.Center), look).Children(func() {
		tile(icon, 28, p.tileBg, p.text)
		ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
			ui.Text(title).Style(s.FontWeight(s.Bold))
			if hint != "" {
				muted(hint, fontSmall).Style(s.Wrap(true))
			}
		})
		ui.Row().Style(s.Gap(8), s.NoShrink(true)).Children(control)
	})
}

// section is a muted title over a rounded list of rows.
func section(title string, build func(r *rows)) {
	p := pal()
	ui.Column().Style(s.Gap(8), s.Width(s.Fill)).Children(func() {
		if title != "" {
			muted(title, 12.5).Style(s.FontWeight(s.Bold), s.Padding(0, 4))
		}
		ui.Column().Style(s.Width(s.Fill), s.Background(p.pane), s.BorderWidth(1), s.BorderColor(p.border), s.Radius(radiusCard), s.Overflow(s.Clip)).Children(func() {
			build(&rows{})
		})
	})
}

func (a *App) generalPage() {
	section(L.SectionLanguageLook(), func(r *rows) {
		r.row("set-lang", icLanguage, L.Language(), L.LanguageHint(), func() { a.languageSelect("set-lang-sel") })
		r.row("set-theme", icContrast, L.Appearance(), platformText(L.AppearanceHint, L.AppearanceHintMac), func() {
			themes := []string{"system", "light", "dark"}
			cur := 0
			for i, t := range themes {
				if t == a.prefs.Theme {
					cur = i
				}
			}
			sel := ui.NewSignal(cur)
			ui.Segmented(sel, L.ThemeSystem(), L.ThemeLight(), L.ThemeDark()).Key("set-theme-seg").Label(L.Appearance()).OnChange(a.act(func() {
				a.setTheme(themes[sel.Peek()])
			}))
		})
		r.row("set-nav", icLayout, L.NavigationRow(), L.NavigationHint(), func() {
			cur := 0
			if a.prefs.NavLayout == navTabs {
				cur = 1
			}
			sel := ui.NewSignal(cur)
			ui.Segmented(sel, L.NavSidebar(), L.NavTopTabs()).Key("set-nav-seg").Label(L.NavigationRow()).OnChange(a.act(func() {
				pr := a.prefs
				pr.NavLayout = navSidebar
				if sel.Peek() == 1 {
					pr.NavLayout = navTabs
				}
				a.setPrefs(pr)
			}))
		})
		r.row("set-tray-icon", icTray, platformText(L.TrayIconRow, L.MenuBarIconRow), platformText(L.TrayIconHint, L.MenuBarIconHint), func() {
			modes := []string{TrayIconAuto, TrayIconWhite, TrayIconColor}
			cur := 0
			for i, m := range modes {
				if m == normalizeTrayIcon(a.prefs.TrayIcon) {
					cur = i
				}
			}
			sel := ui.NewSignal(cur)
			ui.Segmented(sel, platformText(L.TrayIconAuto, L.TrayIconAutoMac), L.TrayIconWhite(), L.TrayIconColor()).
				Key("set-tray-icon-seg").Label(platformText(L.TrayIconRow, L.MenuBarIconRow)).OnChange(a.act(func() {
				pr := a.prefs
				pr.TrayIcon = modes[sel.Peek()]
				a.setPrefs(pr)
			}))
		})
		r.row("set-tray-badge", icCheckRound, L.TrayBadgeRow(), L.TrayBadgeHint(), func() {
			modes := []string{TrayBadgeColor, TrayBadgeFollow}
			cur := 0
			if normalizeTrayBadge(a.prefs.TrayBadge) == TrayBadgeFollow {
				cur = 1
			}
			sel := ui.NewSignal(cur)
			ui.Segmented(sel, L.TrayBadgeColor(), L.TrayBadgeFollow()).
				Key("set-tray-badge-seg").Label(L.TrayBadgeRow()).OnChange(a.act(func() {
				pr := a.prefs
				pr.TrayBadge = modes[sel.Peek()]
				a.setPrefs(pr)
			}))
		})
	})
	section(L.SectionStartClose(), func(r *rows) {
		r.row("set-login", icPower, L.OpenAtSignIn(), platformText(L.OpenAtSignInHint, L.OpenAtSignInHintMac), func() {
			// The switch starts from Windows' Run entry, and goes back to it
			// when it could not be changed, saying so.
			on := ui.NewSignal(a.openAtLogin())
			ui.Switch(on, "").Key("set-login-sw").Label(L.OpenAtSignIn()).OnChange(a.act(func() {
				if a.window == nil {
					return
				}
				if err := mygo.App.SetOpenAtLogin(on.Peek()); err != nil {
					on.Set(a.openAtLogin())
					a.setToast(L.ToastFailed())
				}
			}))
		})
		r.row("set-tray", icTray, L.StartInTray(), L.StartInTrayHint(), func() {
			a.prefSwitch("set-tray-sw", L.StartInTray(), func(p *Prefs) *bool { return &p.StartInTray })
		})
		r.row("set-close", icWinX, L.CloseButton(), L.CloseButtonHint(), func() {
			opts := []string{L.CloseKeepsTray(), L.CloseCloses()}
			cur := opts[0]
			if a.prefs.CloseQuits {
				cur = opts[1]
			}
			sel := ui.NewSignal(cur)
			ui.Select(sel, opts).Key("set-close-sel").Label(L.CloseButton()).Style(s.MinWidth(200)).OnChange(a.act(func() {
				pr := a.prefs
				pr.CloseQuits = sel.Peek() == opts[1]
				a.setPrefs(pr)
			}))
		})
		if runtime.GOOS == "darwin" {
			show(a, func() bool { return !a.prefs.CloseQuits }, func(shown bool) {
				if !shown {
					return
				}
				// Always separated by a hairline below the Close button row.
				hr := rows{n: 1}
				hr.row("set-dock", icDock, L.HideDock(), L.HideDockHint(), func() {
					a.prefSwitch("set-dock-sw", L.HideDock(), func(p *Prefs) *bool { return &p.HideDock })
				})
			})
		}
	})
	show(a, a.canAddAccount, func(can bool) {
		section(L.SectionSetup(), func(r *rows) {
			hint := L.AddAnotherAccountHint()
			if !can {
				hint = L.OneAccountOnly()
			}
			r.row("set-add", icPlus, L.AddAnotherAccount(), hint, func() {
				button("set-add-btn", L.ActionAddAccountShort(), nil).Disabled(follow(a, func() bool { return !can || !a.snap.Daemon.Connected || a.setupShown() })).OnClick(a.act(func() {
					a.settings.open = false
					a.startSetup()
				}))
			})
		})
	})
}

// prefSwitch is a switch of one setting: it edits a copy of the settings,
// then saves it whole.
func (a *App) prefSwitch(key, label string, field func(*Prefs) *bool) {
	pr := a.prefs
	on := ui.NewSignal(*field(&pr))
	ui.Switch(on, "").Key(key).Label(label).OnChange(a.act(func() {
		pr := a.prefs
		*field(&pr) = on.Peek()
		a.setPrefs(pr)
	}))
}

// openAtLogin reads whether Windows starts the app at sign-in; tests have
// no app to ask.
func (a *App) openAtLogin() bool {
	if a.window == nil {
		return false
	}
	return mygo.App.OpenAtLogin()
}

func (a *App) notificationsPage() {
	section(L.SectionNotify(), func(r *rows) {
		toggle := func(key string, icon *ui.SVG, title, hint string, field func(*Prefs) *bool) {
			r.row(key, icon, title, hint, func() { a.prefSwitch(key+"-sw", title, field) })
		}
		toggle("n-dec", icTrash, L.NotifyDecisions(), L.NotifyDecisionsHint(), func(p *Prefs) *bool { return &p.NotifyDecisions })
		toggle("n-sign", icLock, L.NotifySignIn(), L.NotifySignInHint(), func(p *Prefs) *bool { return &p.NotifySignIn })
		toggle("n-conf", icFiles, L.NotifyConflicts(), L.NotifyConflictsHint(), func(p *Prefs) *bool { return &p.NotifyConflicts })
		toggle("n-upd", icDownload, L.NotifyUpdates(), L.NotifyUpdatesHint(), func(p *Prefs) *bool { return &p.NotifyUpdates })
	})
}

func (a *App) syncSettingsPage() {
	p := pal()
	section(L.SectionSyncAll(), func(r *rows) {
		r.row("set-pause", icPause, L.PauseEverything(), L.PauseEverythingHint(), func() {
			// Pause all also changes from the tray: the switch follows SyncD.
			show(a, func() bool { return a.snap.Daemon.AllPaused }, func(paused bool) {
				on := ui.NewSignal(paused)
				ui.Switch(on, "").Key("set-pause-sw").Label(L.PauseEverything()).Disabled(follow(a, func() bool { return !a.snap.Daemon.Connected || a.busy["all"] })).OnChange(a.act(func() {
					cmd := a.client.ResumeAll
					if on.Peek() {
						cmd = a.client.PauseAll
					}
					a.do("all", cmd, nil)
				}))
			})
		})
		r.row("set-protect", icShield, L.DeletionProtection(), L.DeletionProtectionHint(), func() {
			pill(L.AlwaysOn(), p.tint, p.accentText)
		})
	})
}

// updateLook is what the About page's updates part shows.
type updateLook struct {
	enabled, checking, installing bool
	available                     string
	postponed, deletion           bool
	hint                          string
}

func (a *App) aboutPage() {
	p := pal()
	ui.Column().Style(s.Gap(8), s.MaxWidth(720), s.Width(s.Fill)).Children(func() {
		muted(L.SectionUpdates(), 13).Style(s.FontWeight(600))
		show(a, func() updateLook {
			u := a.upd
			l := updateLook{enabled: updatesEnabled(), checking: u.checking, installing: u.installing, postponed: u.postponed, deletion: u.deletion}
			if u.available != nil {
				l.available = u.available.Version
			}
			l.hint = L.NotChecked()
			if !a.prefs.CheckedAt.IsZero() {
				l.hint = L.LastChecked(ago(a.prefs.CheckedAt, time.Now()))
				if u.available == nil {
					l.hint = L.UpToDateApp() + " " + l.hint
				}
			}
			return l
		}, func(l updateLook) {
			switch {
			case !l.enabled:
				ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Padding(12, 16), s.Radius(radiusCard), s.Background(p.subtle)).Children(func() {
					ui.Icon(icInfo).Style(s.FontSize(16), s.TextColor(p.muted))
					muted(L.UpdatesOff(), 13).Style(s.Wrap(true))
				})
			case l.available != "":
				ui.Row().Style(s.Width(s.Fill), s.Gap(14), s.Padding(14, 16), s.Radius(radiusCard), s.BorderWidth(1), s.BorderColor(p.tintBorder), s.Background(p.tint.Alpha(0.35))).Children(func() {
					tile(icDownload, 32, p.accent, p.onAccent)
					ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
						ui.Text(L.UpdateAvailable(l.available)).Style(s.FontWeight(600))
						muted(L.UpdateAvailableHint(), 13).Style(s.Wrap(true))
						if l.postponed {
							ui.Text(waitWords(l.deletion)).Style(s.FontSize(13), s.TextColor(p.warn), s.Wrap(true))
						}
					})
					if l.postponed && l.deletion {
						button("upd-review", L.ActionReview(), nil).OnClick(a.act(func() { a.settings.open, a.page = false, pageActivity }))
					}
					label := L.ActionInstallRestart()
					if l.installing {
						label = L.Installing()
					}
					primary("upd-install", label, nil).Disabled(l.installing).OnClick(a.act(a.installUpdate))
				})
			}
			section("", func(r *rows) {
				r.row("upd-daily", icRefresh, L.CheckDaily(), l.hint, func() {
					button("upd-check", L.ActionCheckNow(), nil).Disabled(!l.enabled || l.checking).OnClick(a.act(a.checkUpdate))
					on := ui.NewSignal(a.prefs.CheckUpdates)
					ui.Switch(on, "").Key("upd-daily-sw").Label(L.CheckDaily()).Disabled(!l.enabled).OnChange(a.act(func() {
						pr := a.prefs
						pr.CheckUpdates = on.Peek()
						a.setPrefs(pr)
					}))
				})
				r.row("upd-auto", icClock, L.AutoInstall(), L.AutoInstallHint(), func() {
					modes := []string{"never", "idle", "daily"}
					opts := []string{L.AutoNever(), L.AutoIdle(), L.AutoDaily()}
					cur := opts[0]
					for i, m := range modes {
						if m == a.prefs.AutoInstall {
							cur = opts[i]
						}
					}
					sel := ui.NewSignal(cur)
					ui.Select(sel, opts).Key("upd-auto-sel").Label(L.AutoInstall()).Style(s.MinWidth(210)).
						Disabled(follow(a, func() bool { return !a.prefs.CheckUpdates || !updatesEnabled() })).OnChange(a.act(func() {
						for i, o := range opts {
							if o == sel.Peek() {
								pr := a.prefs
								pr.AutoInstall = modes[i]
								a.setPrefs(pr)
							}
						}
					}))
				})
			})
		})
	})
	type about struct{ version, state string }
	show(a, func() about {
		d := a.snap.Daemon
		state := L.SyncdNotConnected()
		switch {
		case d.Demo:
			state = L.SyncdSample()
		case d.Connected:
			state = L.SyncdRunning(strconv.Itoa(d.Protocol) + "." + strconv.Itoa(d.ProtocolMinor))
		case a.connection.State == syncd.ConnectionWithoutState:
			state = L.SyncdWithoutState()
		}
		return about{d.Version, state}
	}, func(ab about) {
		section("Nextcloud MyGo", func(r *rows) {
			r.row("ab-version", icInfo, L.VersionRow(version.Version), L.VersionHint(platformName(), ab.version, ab.state), func() {
				link("ab-source", L.ActionSourceCode()).OnClick(func() { a.async(func() { _ = mygo.Shell.OpenExternal(sourceURL) }) })
			})
			r.row("ab-license", icScale, L.LicenseRow(), L.LicenseHint(), func() {
				button("ab-licenses", L.ActionLicenses(), nil).OnClick(func() {
					a.async(func() { _ = mygo.Shell.OpenExternal(sourceURL + "/blob/main/THIRD_PARTY_NOTICES.md") })
				})
			})
		})
	})
}

// sourceURL is where the source code lives.
const sourceURL = "https://github.com/YuanZhe-99/Nextcloud-MyGo"

// platformName is the OS and architecture this build runs on.
func platformName() string {
	osName := map[string]string{"windows": "Windows", "darwin": "macOS", "linux": "Linux"}[runtime.GOOS]
	arch := map[string]string{"arm64": "ARM64", "amd64": "x64"}[runtime.GOARCH]
	return strings.TrimSpace(osName + " " + arch)
}

// diagState is the Diagnostics page's last reading of SyncD and the last
// support bundle made.
type diagState struct {
	reading *syncd.RuntimeDiagnostics
	failed  string
	bundle  string
}

// diagnosticsReady includes an authenticated diagnostic startup. Cached daemon
// fields alone never mean the service is still available for requests.
func (a *App) diagnosticsReady() bool {
	return a.snap.Daemon.Connected || a.connection.State == syncd.ConnectionWithoutState
}

// refreshOpenDiagnostics reloads a visible report when its connection changes.
func (a *App) refreshOpenDiagnostics() {
	if a.settings.open && a.settings.page == spDiagnostics {
		a.loadDiagnostics()
	}
}

// loadDiagnostics reads sanitized counters off the main thread. If the service
// changed during the request, discard that response and fetch one fresh reading
// after App.do releases its busy key.
func (a *App) loadDiagnostics() {
	if !a.diagnosticsReady() {
		return
	}
	generation := a.connectionGen
	var reading syncd.RuntimeDiagnostics
	a.do("diag", func() error {
		ctx, cancel := context.WithTimeout(a.ctx, 10*time.Second)
		defer cancel()
		var err error
		reading, err = a.client.Diagnostics(ctx)
		return err
	}, func(err error) {
		if generation != a.connectionGen {
			a.refreshOpenDiagnostics()
			return
		}
		a.diag.reading, a.diag.failed = nil, ""
		if err != nil {
			a.diag.failed = errText(err)
			return
		}
		a.diag.reading = &reading
	})
}

// diagnosticsPage is SyncD's own state as it reports it, and the support
// bundle it makes. Diagnostics may show codes, IDs, epochs and paths; the
// rest of the interface never does.
func (a *App) diagnosticsPage() {
	p := pal()
	show(a, a.serviceMessage, func(m serviceMessage) {
		if m.title == "" {
			return
		}
		var actions func()
		if m.action != "" {
			actions = func() { a.retryButton("dg-retry", m.action) }
		}
		notice(true, icCloudOff, p.warnBg, p.warnBorder, p.warn, m.title, m.hint, actions)
	})
	section(L.SectionDiagnostics(), func(r *rows) {
		r.row("dg-syncd", icMonitor, L.SyncServiceRow(), L.SyncServiceHint(), func() {
			button("dg-refresh", L.ActionRefresh(), icRefresh).Disabled(follow(a, func() bool { return !a.diagnosticsReady() || a.busy["diag"] })).OnClick(a.act(a.loadDiagnostics))
		})
		r.row("dg-bundle", icArchive, L.SupportBundle(), L.SupportBundleHint(), func() {
			button("dg-export", L.ActionExport(), nil).Disabled(follow(a, func() bool {
				return a.busy["export"] || a.snap.Daemon.Demo || !a.diagnosticsReady()
			})).OnClick(a.act(func() { a.do("export", a.exportBundle, nil) }))
		})
	})
	a.region(func() any { return a.diag.bundle }, func() {
		bundle := a.diag.bundle
		if bundle == "" {
			return
		}
		ui.Row().Style(s.MaxWidth(720), s.Width(s.Fill), s.Gap(10), s.Padding(12, 16), s.Radius(radiusCard), s.Background(p.subtle)).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Text(L.BundleSaved()).Style(s.FontSize(13), s.FontWeight(600))
				muted(bundle, fontSmall).Style(s.Wrap(true))
			})
			button("dg-bundle-open", L.ActionOpenFolder(), nil).OnClick(func() { a.openPath(filepath.Dir(bundle)) })
			button("dg-bundle-copy", L.ActionCopyPath(), nil).OnClick(a.act(func() {
				a.copyText(bundle)
				a.setToast(L.ToastCopied())
			}))
		})
	})
	a.region(func() any { return a.diag.failed }, func() {
		if a.diag.failed != "" {
			ui.Text(a.diag.failed).Style(s.FontSize(13), s.TextColor(p.danger), s.Wrap(true), s.MaxWidth(720))
		}
	})
	grid := func(rows [][2]string) {
		ui.Box().Style(s.Columns(s.Tracks(s.Fixed(170), s.Fr(1))), s.GapY(6), s.GapX(12), s.MaxWidth(720), s.Width(s.Fill), s.Padding(12, 16),
			s.Radius(radiusCard), s.BorderWidth(1), s.BorderColor(p.border)).Children(func() {
			for _, r := range rows {
				muted(r[0], 13)
				ui.Text(r[1]).Style(s.FontSize(13), s.Wrap(true)).Selectable()
			}
		})
	}
	// What this start of SyncD migrated from and its self-check (1.9), and
	// why the last connection ended: for support, never shown elsewhere.
	a.region(func() any { return fmt.Sprint(connectionRows(a.snap.Daemon.StartupReport, a.client)) }, func() {
		if rows := connectionRows(a.snap.Daemon.StartupReport, a.client); len(rows) > 0 {
			grid(rows)
		}
	})
	a.region(func() any { return a.diag.reading }, func() {
		d := a.diag.reading
		if d == nil {
			return
		}
		grid([][2]string{
			{L.DiagVersion(), d.Version + " · " + d.Protocol},
			{L.DiagStartup(), string(d.StartupState) + " · " + strconv.FormatBool(d.StateAvailable) + " " + d.ReasonCode},
			{L.DiagNetwork(), d.NetworkGeneration},
			{L.DiagPaused(), strconv.FormatBool(d.AllPaused)},
		})
		for _, f := range d.Folders {
			grid([][2]string{
				{L.DiagFolder(), f.FolderID},
				{L.DiagState(), f.State + " " + f.ReasonCode + " " + strings.Join(f.Blockers, ",")},
				{L.DiagEpoch(), f.Epoch},
				{L.DiagTransfers(), L.DiagTransfersValue(u(f.ActiveUploads), u(f.ActiveDownloads), u(f.ActiveRequests))},
				{L.DiagUncertain(), u(f.UncertainWrites) + " · " + u(f.RetainedReplies)},
				{L.DiagTotals(), L.DiagTotalsValue(u(f.Requests), u(f.TransportFailures), size(int64(f.UploadBytes)), size(int64(f.DownloadBytes)))},
			})
		}
	})
}

// connectionRows are Diagnostics' rows for SyncD's start report and, for
// the pipe client, why its last connection ended; none for what is not
// known.
func connectionRows(r syncd.StartupReport, client syncd.Client) [][2]string {
	var rows [][2]string
	if r.Schema > 0 || r.SelfCheck != "" {
		from := r.PreviousVersion
		if from == "" {
			from = "—"
		}
		rows = append(rows,
			[2]string{L.DiagUpgrade(), L.DiagUpgradeValue(from, strconv.Itoa(r.PreviousSchema), strconv.Itoa(r.Schema))},
			[2]string{L.DiagSelfCheck(), strings.TrimSpace(r.SelfCheck + " " + strings.Join(r.ReasonCodes, ","))})
	}
	if d, ok := client.(interface{ Disconnect() string }); ok && d.Disconnect() != "" {
		rows = append(rows, [2]string{L.DiagDisconnect(), d.Disconnect()})
	}
	return rows
}

// u is a counter as text.
func u(n uint64) string { return strconv.FormatUint(n, 10) }

// exportBundle asks SyncD for a sanitized support bundle and keeps its
// path for the page; nothing is uploaded.
func (a *App) exportBundle() error {
	path, err := a.client.ExportDiagnostics()
	if err != nil {
		return err
	}
	a.later(func() { a.diag.bundle = path })
	return nil
}
