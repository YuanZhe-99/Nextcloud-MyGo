package gui

import (
	"context"
	"fmt"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/YuanZhe-99/MyGo-UI/chrome"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/i18n"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YuanZhe-99/MyGo-UI/forms"
	"github.com/YuanZhe-99/Nextcloud-MyGo/internal/syncd"
	"github.com/YuanZhe-99/Nextcloud-MyGo/internal/version"
	L "github.com/YuanZhe-99/Nextcloud-MyGo/locales"
)

type settingsPage int

// Stable identities for settings destinations, independent of the visible group order.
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
	open        bool
	searchFocus bool
	page        settingsPage
	query       *ui.Signal[string]
	target      *ui.Signal[settingTarget]
	returning   string
}

// settingTarget identifies a row across locale changes and repeated search selections.
type settingTarget struct {
	key    string
	serial uint64
}

// settingDef indexes visible rows and their localized choices, including older names.
type settingDef struct {
	page              settingsPage
	key, title, words string
}

// settingsIndex uses the active platform's labels and the saved close behavior.
func settingsIndex(closeQuits bool) []settingDef {
	var all []settingDef
	add := func(page settingsPage, key, title string, more ...string) {
		all = append(all, settingDef{page, key, title, page.name() + " " + strings.Join(more, " ")})
	}
	languages := []string{L.LanguageHint(), L.PrefSystemLanguage(), L.FollowWindows(), L.FollowMac()}
	for _, tag := range preferenceLanguages() {
		languages = append(languages, i18n.Autonym(tag))
	}
	add(spGeneral, "set-lang", L.Language(), languages...)
	add(spGeneral, "set-theme", L.Appearance(), L.AppearanceHint(), L.ThemeDark(), L.ThemeLight(), L.ThemeSystem(), "theme")
	add(spGeneral, "set-nav", L.NavigationRow(), L.NavigationHint(), L.NavSidebar(), L.NavTopTabs(), "navigation top bar")
	add(spGeneral, "set-tray-icon", platformText(L.TrayIconRow, L.MenuBarIconRow), platformText(L.TrayIconHint, L.MenuBarIconHint), platformText(L.TrayIconAuto, L.TrayIconAutoMac), L.TrayIconWhite(), L.TrayIconColor())
	add(spGeneral, "set-tray-badge", L.TrayBadgeRow(), L.TrayBadgeHint(), L.TrayBadgeColor(), L.TrayBadgeFollow())
	add(spGeneral, "set-login", L.OpenAtSignIn(), platformText(L.OpenAtSignInHint, L.OpenAtSignInHintMac), "sign-in startup")
	add(spGeneral, "set-tray", platformText(L.StartInTray, L.StartInMenu), platformText(L.StartInTrayHint, L.StartInMenuHint), L.StartInTray())
	add(spGeneral, "set-close", L.CloseButton(), platformText(L.CloseButtonHint, L.CloseHintMac), platformText(L.CloseKeepsTray, L.CloseKeepsMac), L.CloseCloses(), L.WindowClose(), L.TrayQuitStop())
	if runtime.GOOS == "darwin" && !closeQuits {
		add(spGeneral, "set-dock", L.HideDock(), L.HideDockHint())
	}
	add(spGeneral, "set-add", L.AddAnotherAccount(), L.AddAnotherAccountHint(), L.SectionSetup())
	add(spNotifications, "n-dec", L.NotifyDecisions(), L.NotifyDecisionsHint())
	add(spNotifications, "n-sign", L.NotifySignIn(), L.NotifySignInHint())
	add(spNotifications, "n-conf", L.NotifyConflicts(), L.NotifyConflictsHint())
	add(spNotifications, "n-upd", L.NotifyUpdates(), L.NotifyUpdatesHint())
	add(spSync, "set-pause", L.PauseEverything(), L.PauseEverythingHint(), L.ActionResumeSync())
	add(spSync, "set-protect", L.DeletionProtection(), L.DeletionProtectionHint())
	add(spNetwork, "set-net", L.NetworkSettingsRow(), L.NetworkSettingsHint(), L.ActionOpenNetwork(), L.PolicyFixed(), L.PolicyAuto())
	add(spAbout, "upd-daily", L.CheckDaily(), L.SectionUpdates(), L.ActionCheckNow())
	add(spAbout, "upd-auto", L.AutoInstall(), L.AutoInstallHint(), L.AutoNever(), L.AutoIdle(), L.AutoDaily())
	add(spAbout, "ab-version", L.VersionRow(version.Version), L.ActionSourceCode(), "Nextcloud MyGo")
	add(spAbout, "ab-license", L.LicenseRow(), L.ActionLicenses(), L.LicenseHint())
	add(spDiagnostics, "dg-syncd", L.SyncServiceRow(), L.SyncServiceHint(), L.ActionRetryStartup(), L.ActionReconnect(), L.ActionRestartService(), "SyncD")
	add(spDiagnostics, "dg-bundle", L.SupportBundle(), L.ActionExport(), L.SupportBundleHint())
	return all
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

// settingsMatches ranks titles above keywords while retaining each row's stable target.
func settingsMatches(query string, closeQuits bool) []settingDef {
	return forms.Search(settingsIndex(closeQuits), query, func(d settingDef) (string, string) { return d.title, d.words })
}

// settingsSheet keeps search mounted independently of the results and preserves outside clicks.
func (a *App) settingsSheet() {
	show(a, func() bool { return a.settings.open }, func(open bool) {
		if !open {
			return
		}
		forms.Preferences(forms.Panel{
			Title: L.SettingsTitle(), CloseLabel: L.CloseSettings(), CloseIcon: prefClose, MenuIcon: icSidebar,
			Caption: func() { chrome.PanelButtons("set-win", a.captionPosition, a.windowButtons) },
			Dismiss: a.act(func() { a.settings.open = false }),
			Search: func() {
				input := ui.SearchField(a.settings.query).Placeholder(L.SearchSettings()).Label(L.SearchSettings()).Key("set-search").Style(s.Width(s.Fill), s.Height(34))
				if a.settings.searchFocus {
					input.AutoFocus()
				}
			},
			Navigation: a.settingsNav,
			Page: func() {
				show(a, func() settingsPage { return a.settings.page }, func(pg settingsPage) {
					forms.PageColumn("set-page-"+itoa(int(pg)), 720, a.settingsPageView)
				})
			},
		})
	})
}

// settingsNav groups normal destinations and search results by their page and scope.
func (a *App) settingsNav(done func()) {
	a.region(func() any {
		return struct {
			Query         string
			Update, Close bool
		}{strings.TrimSpace(a.settings.query.Get()), a.upd.available != nil, a.prefs.CloseQuits}
	}, func() {
		query := strings.TrimSpace(a.settings.query.Peek())
		var results []settingDef
		if query != "" {
			results = settingsMatches(query, a.prefs.CloseQuits)
			if len(results) == 0 {
				muted(L.NoSettingsFound(), 13).Style(s.Padding(6, 10), s.Wrap(true))
				return
			}
		}
		item := func(pg settingsPage, key, title string, icon *ui.SVG) {
			id := "set-nav-" + itoa(int(pg))
			if key != "" {
				id = "result-" + key
			}
			selected := func() bool {
				a.rev.Get()
				return a.settings.page == pg && (key == "" || a.settings.target.Get().key == key)
			}
			click := a.act(func() {
				a.settings.page = pg
				a.settings.target.Update(func(old settingTarget) settingTarget { return settingTarget{key, old.serial + 1} })
				if pg == spDiagnostics {
					a.loadDiagnostics()
				}
				done()
			})
			if pg == spAbout && key == "" && a.upd.available != nil {
				ui.Box().Style(s.Width(s.Fill)).Children(func() {
					forms.NavItem(id, title, icon, selected, click)
					ui.Box().Style(s.Position(s.Absolute), s.Right(10), s.Top(13), s.Size(6), s.Radius(3), s.Background(pal().accent))
				})
				return
			}
			forms.NavItem(id, title, icon, selected, click)
		}
		group := ""
		for _, entry := range []struct {
			scope string
			pg    settingsPage
			icon  *ui.SVG
		}{
			{L.GroupPreferences(), spGeneral, prefGeneral}, {L.GroupPreferences(), spNotifications, icBell},
			{platformText(L.GroupThisPC, L.ThisMac), spSync, icDrive}, {platformText(L.GroupThisPC, L.ThisMac), spNetwork, icGlobe},
			{"Nextcloud MyGo", spDiagnostics, icLog}, {"Nextcloud MyGo", spAbout, icInfo},
		} {
			if query == "" {
				if group != entry.scope {
					group = entry.scope
					forms.NavGroup(group)
				}
				item(entry.pg, "", entry.pg.name(), entry.icon)
				continue
			}
			for _, hit := range results {
				if hit.page != entry.pg {
					continue
				}
				path := entry.scope + " › " + entry.pg.name()
				if group != path {
					group = path
					forms.NavGroup(path)
				}
				item(entry.pg, hit.key, hit.title, entry.icon)
			}
		}
	})
}

// settingsPageView is the page chosen: a title and a sentence, then its
// sections of rows.
func (a *App) settingsPageView() {
	head := func(about string) { forms.PageHeading(a.settings.page.name(), about) }
	switch a.settings.page {
	case spNotifications:
		head(platformText(L.NotificationsAbout, L.NotificationsAboutMac))
		a.notificationsPage()
	case spSync:
		head(L.SyncAbout())
		a.syncSettingsPage()
	case spNetwork:
		head(L.NetworkSettingsAbout())
		show(a, func() string { acc, _ := a.networkAccount(); return acc.ID + accountName(acc) }, func(string) {
			acc, ok := a.networkAccount()
			a.section("net", "", func(r *forms.Rows) {
				hint := L.NetworkSettingsHint()
				if ok {
					hint = accountName(acc) + "\n" + hint
				}
				r.Row("set-net", icGlobe, L.NetworkSettingsRow(), hint, func() {
					button("set-net-open", L.ActionOpenNetwork(), nil).Disabled(!ok || a.setupShown()).OnClick(a.act(func() {
						a.settings.open, a.page, a.account = false, pageNetwork, acc.ID
						a.settings.returning = acc.ID
					}))
				})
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

// networkAccount names the exact destination before leaving Settings.
func (a *App) networkAccount() (syncd.Account, bool) {
	if acc, ok := a.snap.Account(a.account); ok {
		return acc, true
	}
	if len(a.snap.Accounts) > 0 {
		return a.snap.Accounts[0], true
	}
	return syncd.Account{}, false
}

// section binds localized row titles to stable search identifiers in this page.
func (a *App) section(key, title string, build func(*forms.Rows)) {
	keys := map[string]string{}
	for _, d := range settingsIndex(false) {
		if d.page == a.settings.page {
			keys[d.title] = d.key
		}
	}
	rows := forms.Rows{Dividers: true, Focus: func(el ui.Element, name string, tint bool) {
		if id := keys[name]; id != "" && tint {
			forms.BindFocus(el, a.settings.target, func(v settingTarget) bool { return v.key == id }, true)
		}
	}}
	if title == "" {
		ui.Box().Style(s.Height(12))
		rows.List(key, build)
		return
	}
	rows.Section(key, title, nil, build)
}

// generalPage groups appearance choices, startup actions and account setup.
func (a *App) generalPage() {
	a.section("appearance", L.SectionLanguageLook(), func(r *forms.Rows) {
		r.Field("set-lang", prefLanguage, L.Language(), L.LanguageHint(), func() { a.languageSelect("set-lang-sel") })
		choice := func(key string, icon *ui.SVG, title, hint, current string, values, labels []string, apply func(string)) {
			r.Field(key, icon, title, hint, func() {
				selected := ui.NewSignal(max(0, slices.Index(values, current)))
				forms.Choices(key+"-seg", title, selected, labels, func(i int) { apply(values[i]); a.changed() })
			})
		}
		choice("set-theme", prefSystem, L.Appearance(), "", a.prefs.Theme, []string{"system", "light", "dark"}, []string{L.ThemeSystem(), L.ThemeLight(), L.ThemeDark()}, a.setTheme)
		choice("set-nav", prefLayout, L.NavigationRow(), "", a.prefs.NavLayout, []string{navSidebar, navTabs}, []string{L.NavSidebar(), L.NavTopTabs()}, func(v string) { pr := a.prefs; pr.NavLayout = v; a.setPrefs(pr) })
		choice("set-tray-icon", icTray, platformText(L.TrayIconRow, L.MenuBarIconRow), platformText(L.TrayIconHint, L.MenuBarIconHint), normalizeTrayIcon(a.prefs.TrayIcon), []string{TrayIconAuto, TrayIconWhite, TrayIconColor}, []string{platformText(L.TrayIconAuto, L.TrayIconAutoMac), L.TrayIconWhite(), L.TrayIconColor()}, func(v string) { pr := a.prefs; pr.TrayIcon = v; a.setPrefs(pr) })
		choice("set-tray-badge", icCheckRound, L.TrayBadgeRow(), L.TrayBadgeHint(), normalizeTrayBadge(a.prefs.TrayBadge), []string{TrayBadgeColor, TrayBadgeFollow}, []string{L.TrayBadgeColor(), L.TrayBadgeFollow()}, func(v string) { pr := a.prefs; pr.TrayBadge = v; a.setPrefs(pr) })
	})
	a.section("startup", L.SectionStartClose(), func(r *forms.Rows) {
		r.Row("set-login", icPower, L.OpenAtSignIn(), platformText(L.OpenAtSignInHint, L.OpenAtSignInHintMac), func() {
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
		r.Row("set-tray", icTray, platformText(L.StartInTray, L.StartInMenu), platformText(L.StartInTrayHint, L.StartInMenuHint), func() {
			a.prefSwitch("set-tray-sw", platformText(L.StartInTray, L.StartInMenu), func(p *Prefs) *bool { return &p.StartInTray })
		})
		r.Field("set-close", prefClose, L.CloseButton(), platformText(L.CloseButtonHint, L.CloseHintMac), func() {
			opts := []string{platformText(L.CloseKeepsTray, L.CloseKeepsMac), L.CloseCloses()}
			cur := opts[0]
			if a.prefs.CloseQuits {
				cur = opts[1]
			}
			sel := ui.NewSignal(cur)
			ui.Select(sel, opts).Key("set-close-sel").Label(L.CloseButton()).Style(s.Width(s.Fill)).OnChange(a.act(func() {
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
				hr := forms.Rows{Dividers: true, Focus: r.Focus}
				hr.Row("set-dock", icDock, L.HideDock(), L.HideDockHint(), func() {
					a.prefSwitch("set-dock-sw", L.HideDock(), func(p *Prefs) *bool { return &p.HideDock })
				})
			})
		}
	})
	show(a, a.canAddAccount, func(can bool) {
		a.section("setup", L.SectionSetup(), func(r *forms.Rows) {
			hint := L.AddAnotherAccountHint()
			if !can {
				hint = L.OneAccountOnly()
			}
			r.Row("set-add", icPlus, L.AddAnotherAccount(), hint, func() {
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

// notificationsPage controls which events are allowed to show system notices.
func (a *App) notificationsPage() {
	a.section("notify", L.SectionNotify(), func(r *forms.Rows) {
		toggle := func(key string, icon *ui.SVG, title, hint string, field func(*Prefs) *bool) {
			r.Row(key, icon, title, hint, func() { a.prefSwitch(key+"-sw", title, field) })
		}
		toggle("n-dec", icTrash, L.NotifyDecisions(), L.NotifyDecisionsHint(), func(p *Prefs) *bool { return &p.NotifyDecisions })
		toggle("n-sign", icLock, L.NotifySignIn(), L.NotifySignInHint(), func(p *Prefs) *bool { return &p.NotifySignIn })
		toggle("n-conf", icFiles, L.NotifyConflicts(), L.NotifyConflictsHint(), func(p *Prefs) *bool { return &p.NotifyConflicts })
		toggle("n-upd", icDownload, L.NotifyUpdates(), L.NotifyUpdatesHint(), func(p *Prefs) *bool { return &p.NotifyUpdates })
	})
}

// syncSettingsPage reflects the global pause reported by SyncD, independently of folder pauses.
func (a *App) syncSettingsPage() {
	p := pal()
	a.section("sync", L.SectionSyncAll(), func(r *forms.Rows) {
		r.Row("set-pause", icPause, L.PauseEverything(), L.PauseEverythingHint(), func() {
			// Pause all also changes from the tray: the switch follows SyncD.
			show(a, func() bool { return a.snap.Daemon.AllPaused }, func(paused bool) {
				on := ui.NewSignal(paused)
				ui.Switch(on, "").Key("set-pause-sw").Label(L.PauseEverything()).Disabled(follow(a, func() bool { return !a.snap.Daemon.Connected || a.busy["all"] })).OnChange(a.act(func() {
					cmd := a.client.ResumeAll
					if on.Peek() {
						cmd = a.client.PauseAll
					}
					on.Set(paused)
					a.do("all", cmd, nil)
				}))
			})
		})
		r.Row("set-protect", icShield, L.DeletionProtection(), L.DeletionProtectionHint(), func() {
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

// aboutPage presents the paired update controls, version and licenses.
func (a *App) aboutPage() {
	p := pal()
	ui.Column().Style(s.MarginTop(16), s.Gap(8), s.MaxWidth(720), s.Width(s.Fill)).Children(func() {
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
				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(14), s.Padding(14, 16), s.Radius(radiusCard), s.BorderWidth(1), s.BorderColor(p.tintBorder), s.Background(p.tint.Alpha(0.35))).Children(func() {
					tile(icDownload, 32, p.accent, p.onAccent)
					ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
						ui.Text(L.UpdateAvailable(l.available)).Style(s.FontWeight(600))
						muted(L.UpdateAvailableHint(), 13).Style(s.Wrap(true))
						if l.postponed {
							ui.Text(waitWords(l.deletion)).Style(s.FontSize(13), s.TextColor(p.warn), s.Wrap(true))
						}
					})
					if l.postponed && l.deletion {
						button("upd-review", L.ActionReview(), nil).OnClick(a.act(func() { a.settings.open = false; a.openReview("") }))
					}
					label := L.ActionInstallRestart()
					if l.installing {
						label = L.Installing()
					}
					primary("upd-install", label, nil).Disabled(l.installing).OnClick(a.act(a.installUpdate))
				})
			}
			a.section("updates", "", func(r *forms.Rows) {
				r.Row("upd-daily", icRefresh, L.CheckDaily(), l.hint, func() {
					check := L.ActionCheckNow()
					if l.checking {
						check = L.ActionChecking()
					}
					button("upd-check", check, nil).Disabled(!l.enabled || l.checking).OnClick(a.act(a.checkUpdate))
					on := ui.NewSignal(a.prefs.CheckUpdates)
					ui.Switch(on, "").Key("upd-daily-sw").Label(L.CheckDaily()).Disabled(!l.enabled).OnChange(a.act(func() {
						pr := a.prefs
						pr.CheckUpdates = on.Peek()
						a.setPrefs(pr)
					}))
				})
				r.Field("upd-auto", icClock, L.AutoInstall(), L.AutoInstallHint(), func() {
					modes := []string{"never", "idle", "daily"}
					opts := []string{L.AutoNever(), L.AutoIdle(), L.AutoDaily()}
					cur := opts[0]
					for i, m := range modes {
						if m == a.prefs.AutoInstall {
							cur = opts[i]
						}
					}
					sel := ui.NewSignal(cur)
					ui.Select(sel, opts).Key("upd-auto-sel").Label(L.AutoInstall()).Style(s.Width(s.Fill)).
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
		a.section("about", "Nextcloud MyGo", func(r *forms.Rows) {
			r.Row("ab-version", icInfo, L.VersionRow(version.Version), L.VersionHint(platformName(), ab.version, ab.state), func() {
				link("ab-source", L.ActionSourceCode()).OnClick(func() { a.async(func() { _ = mygo.Shell.OpenExternal(sourceURL) }) })
			})
			r.Row("ab-license", icScale, L.LicenseRow(), L.LicenseHint(), func() {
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
	a.section("diagnostics", L.SectionDiagnostics(), func(r *forms.Rows) {
		r.Row("dg-syncd", icMonitor, L.SyncServiceRow(), L.SyncServiceHint(), func() {
			button("dg-refresh", L.ActionRefresh(), icRefresh).Disabled(follow(a, func() bool { return !a.diagnosticsReady() || a.busy["diag"] })).OnClick(a.act(a.loadDiagnostics))
		})
		r.Row("dg-bundle", icArchive, L.SupportBundle(), L.SupportBundleHint(), func() {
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
		ui.Row().Style(s.MaxWidth(720), s.Width(s.Fill), s.Wrap(true), s.Gap(10), s.Padding(12, 16), s.Radius(radiusCard), s.Background(p.subtle)).Children(func() {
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
