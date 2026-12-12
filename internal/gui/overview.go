package gui

import (
	"fmt"
	"slices"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YuanZhe-99/Nextcloud-MyGo/internal/syncd"
	L "github.com/YuanZhe-99/Nextcloud-MyGo/locales"
)

// overviewPage is the sync state, the address in use, what needs the
// user, and the folders (design/Main.html).
func (a *App) overviewPage() {
	type header struct{ paused, live, busyAll, busyCheck bool }
	pageHeader(L.NavOverview(), func() {
		show(a, func() header {
			d := a.snap.Daemon
			return header{d.AllPaused, d.Connected, a.busy["all"], a.busy["check"]}
		}, func(h header) {
			if h.paused {
				button("ov-resume", L.ActionResumeSync(), icPlay).Disabled(!h.live || h.busyAll).OnClick(a.act(func() { a.do("all", a.client.ResumeAll, nil) }))
			} else {
				button("ov-pause", L.ActionPauseSync(), icPause).Disabled(!h.live || h.busyAll).OnClick(a.act(func() { a.do("all", a.client.PauseAll, nil) }))
			}
			checkLabel := L.ActionCheckNow()
			if h.busyCheck {
				checkLabel = L.ActionChecking()
			}
			primary("ov-check", checkLabel, icRefresh).Disabled(!h.live || h.paused || h.busyCheck).OnClick(a.act(a.checkAll))
		})
	})
	pageBody("ov-body", func() {
		ui.Box().Style(s.Columns(s.Tracks(s.Fr(1.4), s.Fr(1))), s.Gap(16), s.Width(s.Fill)).Children(func() {
			show(a, a.heroModel, heroCard)
			a.throughCard()
		})
		a.attentionList()
		a.folderCards()
	})
}

// checkAll asks every folder that can sync to check now (folders.syncNow);
// paused and waiting folders are left as they are.
func (a *App) checkAll() {
	ids := []string{}
	for _, f := range a.snap.Folders {
		if f.State == syncd.FolderUpToDate || f.State == syncd.FolderOffline || f.State == syncd.FolderError {
			ids = append(ids, f.ID)
		}
	}
	a.do("check", func() error {
		for _, id := range ids {
			if err := a.client.SyncNow(id); err != nil {
				return err
			}
		}
		return nil
	}, nil)
}

// hero is what the hero card shows.
type hero struct {
	title, detail, checked string
	icon                   *ui.SVG
	iconBg, iconFg         s.Color
	active                 bool
}

// heroModel is what sync does now, with the phase rather than an invented
// total (PLAN.md §17 item 9).
func (a *App) heroModel() hero {
	p := pal()
	sn := a.snap
	o := overallOf(sn)
	var h hero
	var moving, hydrating *syncd.Folder
	for i := range sn.Folders {
		if sn.Folders[i].State == syncd.FolderSyncing && moving == nil {
			moving = &sn.Folders[i]
		} else if sn.Folders[i].Hydrating && hydrating == nil {
			hydrating = &sn.Folders[i]
		}
	}
	switch {
	case o == overallUnknown:
		h.title, h.detail = L.OverviewUnknown(), L.DetailUnknown()
		moving, hydrating = nil, nil
	case o == overallPaused:
		h.title, h.detail = L.OverviewPaused(), L.DetailAllPaused()
	case moving != nil:
		h.title = L.OverviewSyncing()
		switch moving.Phase {
		case syncd.PhaseUploading:
			h.detail = L.DetailUploading(moving.Name, moving.FilesDone)
		case syncd.PhaseDownloading:
			h.detail = L.DetailDownloading(moving.Name, moving.FilesDone)
		default:
			h.detail = L.DetailChecking(moving.Name)
		}
		if rate := rateDetail(*moving); rate != "" {
			h.detail += " · " + rate
		}
	case hydrating != nil:
		h.title = L.OverviewSyncing()
		h.detail = L.DetailHydrating(hydrating.Name)
	case o == overallNeedsYou:
		h.title, h.detail = L.OverviewNeedsYou(), L.DetailWaiting()
	case o == overallOffline:
		h.title, h.detail = L.StateOffline(), L.DetailOffline()
	case o == overallFinished:
		h.title, h.detail = L.StateFinished(), L.DetailFinished()
	default:
		h.title, h.detail = L.OverviewUpToDate(), L.DetailAllUpToDate()
	}
	h.active = moving != nil || hydrating != nil
	h.icon, h.iconBg, h.iconFg = icCloudUp, p.tint, p.accentText
	// The icon follows the title: what moves wins over what waits.
	switch {
	case o == overallUnknown || o == overallOffline:
		h.icon, h.iconBg, h.iconFg = icCloud, p.hover, p.muted
	case o == overallPaused:
		h.icon, h.iconBg, h.iconFg = icPause, p.hover, p.muted
	case h.active:
	case o == overallNeedsYou:
		h.icon, h.iconBg, h.iconFg = icWarn, p.warnBg, p.warn
	case o == overallFinished:
		h.icon, h.iconBg, h.iconFg = icCheck, p.hover, p.muted
	default:
		h.icon = icCheck
	}
	if o != overallUnknown && !sn.Daemon.CheckedAt.IsZero() {
		h.checked = L.DetailLastCheck(ago(sn.Daemon.CheckedAt, time.Now()))
	}
	return h
}

// heroCard shows the hero.
func heroCard(h hero) {
	card().Style(s.Padding(20)).Children(func() {
		ui.Row().Style(s.Gap(16), s.Align(s.Start)).Children(func() {
			ui.Box().Style(s.Width(44), s.Height(44), s.NoShrink(true), s.Radius(22), s.Background(h.iconBg), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				if h.active {
					ui.Spinner().Label(h.title).Style(s.FontSize(22), s.TextColor(h.iconFg))
				} else {
					ui.Icon(h.icon).Style(s.FontSize(22), s.TextColor(h.iconFg))
				}
			})
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(6)).Children(func() {
				ui.Text(h.title).Style(s.FontSize(20), s.FontWeight(600))
				muted(h.detail, fontBody).Style(s.Wrap(true))
				if h.active {
					// Activity of unknown length: no total exists yet.
					ui.ProgressBar(-1).Style(s.Width(s.Fill), s.Height(4), s.Margin(6, 0, 0, 0))
				}
				if h.checked != "" {
					muted(h.checked, fontSmall)
				}
			})
		})
	})
}

// through is what the card of the address in use shows.
type through struct {
	shown, ok, auto, several, verified bool
	account, name, host, why           string
	kind                               syncd.EndpointKind
}

// throughCard is the address the chosen account (the first unless the
// user picked one) uses and why.
func (a *App) throughCard() {
	p := pal()
	show(a, func() through {
		sn := a.snap
		if len(sn.Accounts) == 0 {
			return through{}
		}
		acc, _ := sn.Account(a.account)
		e, n, ok := activeEndpoint(sn, acc.ID)
		t := through{shown: true, ok: ok && sn.Daemon.Connected, auto: n.Policy == syncd.PolicyAuto, several: len(sn.Accounts) > 1,
			account: accountName(acc), name: e.Name, host: hostOf(e.URL), kind: e.Kind, verified: e.Verified == syncd.VerifyVerified}
		t.why = L.OnlyAddress()
		if at, reason := lastSwitch(sn, n); !at.IsZero() {
			t.why = L.SwitchedAgo(ago(at, time.Now()), reasonSentence(reason))
		}
		if n.Switching || n.RequestedEndpointID != "" {
			t.why = L.Switching()
		}
		return t
	}, func(t through) {
		if !t.shown {
			return
		}
		ui.ButtonBase().Key("ov-through").Label(L.ConnectedThrough()).Style(s.BorderWidth(1), s.BorderColor(p.border), s.Radius(radiusCard), s.Padding(20), s.Hover(s.Background(p.subtle))).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
				ui.Row().Style(s.Gap(8)).Children(func() {
					muted(L.ConnectedThrough(), fontSmall).Style(s.FontWeight(600))
					word := L.PolicyAuto()
					if !t.auto {
						word = L.PolicyFixed()
					}
					pill(word, p.tint, p.accentText)
					if t.several {
						muted(t.account, fontSmall).Style(s.Ellipsis("…"), s.MaxLines(1), s.Grow(1), s.MinWidth(0))
					}
				})
				if !t.ok {
					muted(L.NoAddressInUse(), fontBody).Style(s.Wrap(true))
					return
				}
				ui.Row().Style(s.Gap(10)).Children(func() {
					ui.Icon(kindIcon(t.kind)).Style(s.FontSize(20), s.TextColor(p.success))
					ui.Text(t.name).Style(s.FontSize(18), s.FontWeight(600))
				})
				if t.verified {
					muted(L.VerifiedAs(t.host), 13)
				}
				ui.Box().Style(s.Width(s.Fill), s.Padding(8, 10), s.Radius(radiusCtl), s.Background(p.subtle)).Children(func() {
					ui.Text(t.why).Style(s.FontSize(13), s.Wrap(true))
				})
			})
		}).OnClick(a.act(func() { a.page = pageNetwork }))
	})
}

// waitingCount is how many items need the user: deletion reviews,
// conflicts, accounts to sign in again and accounts whose server storage
// is full.
func waitingCount(sn syncd.Snapshot) int {
	n := len(sn.Decisions) + len(accountsFull(sn))
	for _, acc := range sn.Accounts {
		if needsSignIn(sn, acc) {
			n++
		}
	}
	return n
}

// attentionList is every decision and account to sign in again, each with
// the one button that deals with it.
func (a *App) attentionList() {
	a.region(a.attentionKey, func() {
		if waitingCount(a.snap) == 0 {
			return
		}
		ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
			sectionTitle(L.NeedsAttention())
			a.attentionItems("ov")
		})
	})
}

// attentionKey is what the cards of what needs the user show.
func (a *App) attentionKey() any {
	sn := a.snap
	var renewing []string
	for id := range a.renewing {
		renewing = append(renewing, id)
	}
	slices.Sort(renewing)
	var signIn []string
	for _, acc := range sn.Accounts {
		if needsSignIn(sn, acc) {
			_, body := authWords(acc)
			signIn = append(signIn, accountName(acc)+"\x00"+body)
		}
	}
	return fmt.Sprint(sn.Decisions, signIn, accountsFull(sn), renewing, sn.Daemon.Connected, a.busyKey("d-", "login-"),
		folderPaths(sn))
}

// folderPaths are the folders' names and local paths, which the cards of
// what needs the user name and open.
func folderPaths(sn syncd.Snapshot) []string {
	var out []string
	for _, f := range sn.Folders {
		out = append(out, f.ID+"\x00"+f.Name+"\x00"+f.LocalPath)
	}
	return out
}

// attentionItems are the cards of what needs the user, shared by
// Overview and Activity.
func (a *App) attentionItems(key string) {
	p := pal()
	sn := a.snap
	for _, d := range sn.Decisions {
		f, _ := sn.Folder(d.FolderID)
		switch d.Kind {
		case syncd.DecisionBulkDeletions:
			if key == "act" {
				continue // Activity shows it in full
			}
			notice(false, icWarn, p.warnBg, p.warnBorder, p.warn, L.ReviewTitle(d.Count), L.AttnDeletionsBody(f.Name), func() {
				filled(key+"-review-"+d.ID, L.ActionReview(), nil, p.warn, p.onWarn).OnClick(a.act(func() { a.page = pageActivity }))
			})
		case syncd.DecisionConflict:
			notice(key == "act", icFiles, p.subtle, p.border, p.accentText, L.AttnConflictTitle(d.File), L.AttnConflictBody(d.Copy, f.Name), func() {
				button(key+"-show-"+d.ID, L.ActionShowInFolder(), nil).OnClick(func() { a.openPath(f.LocalPath) })
				button(key+"-resolve-"+d.ID, L.ActionMarkResolved(), nil).Disabled(a.busy["d-"+d.ID]).OnClick(a.act(func() {
					a.do("d-"+d.ID, func() error { return a.client.ResolveDecision(d.ID, d.Digest, syncd.ActionResolved) }, nil)
				}))
			})
		}
	}
	for _, acc := range sn.Accounts {
		if !needsSignIn(sn, acc) {
			continue
		}
		_, body := authWords(acc)
		notice(key == "act", icLock, p.subtle, p.border, p.muted, L.AttnSignInTitle(accountName(acc)), body, func() {
			a.signInButtons(key, acc.ID)
		})
	}
	// A full server: the cycles finish, but nothing new is uploaded until
	// the user frees space there; no button can do that for them.
	for _, acc := range accountsFull(sn) {
		notice(key == "act", icCloudUp, p.warnBg, p.warnBorder, p.warn, L.AttnQuotaTitle(accountName(acc)), L.AttnQuotaBody(), func() {})
	}
}

// signInButtons are an account's Sign in in browser, or, while its
// browser sign-in is under way, Open the browser again and Cancel.
// Notes: its region's key holds a.renewing, the busy "login-" commands and
// whether SyncD is connected.
func (a *App) signInButtons(key, accountID string) {
	if l, ok := a.renewing[accountID]; ok {
		button(key+"-again-"+accountID, L.OpenBrowserAgain(), nil).OnClick(func() { a.openBrowser(l.LoginURL) })
		button(key+"-cancel-"+accountID, L.ActionCancel(), nil).Disabled(a.busy["login-cancel-"+accountID]).OnClick(a.act(func() {
			a.do("login-cancel-"+accountID, func() error { return a.client.CancelLogin(l.ID) }, nil)
		}))
		return
	}
	primary(key+"-signin-"+accountID, L.ActionSignInBrowser(), nil).Disabled(a.busy["login-"+accountID] || !a.snap.Daemon.Connected).OnClick(a.act(func() {
		a.reauthenticate(accountID)
	}))
}

// notice is a card of something that needs the user: an icon, a title and
// a sentence, and its buttons at the end, or under the words when stacked
// (a narrow column).
func notice(stacked bool, icon *ui.SVG, bg, border, tone s.Color, title, body string, actions func()) {
	ui.Row().Style(s.Width(s.Fill), s.Gap(14), s.Padding(14, 16), s.Radius(radiusCard), s.Background(bg), s.BorderWidth(1), s.BorderColor(border), s.Align(s.Start)).Children(func() {
		ui.Icon(icon).Style(s.FontSize(20), s.TextColor(tone))
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Text(title).Style(s.FontWeight(600), s.Wrap(true))
			muted(body, 13).Style(s.Wrap(true))
			if stacked {
				ui.Row().Style(s.Gap(8), s.Wrap(true), s.Margin(8, 0, 0, 0)).Children(actions)
			}
		})
		if !stacked {
			ui.Row().Style(s.Gap(8), s.NoShrink(true), s.AlignSelf(s.Center)).Children(actions)
		}
	})
}

// reauthenticate signs an account in again through the browser, keeping
// its identity (accounts.reauthenticate), and waits for the browser step.
func (a *App) reauthenticate(accountID string) {
	key := "login-" + accountID
	a.do(key, func() error {
		l, err := a.client.Reauthenticate(accountID)
		if err != nil {
			return err
		}
		a.later(func() {
			a.renewing[accountID] = l
			a.openBrowser(l.LoginURL)
		})
		_, err = a.client.WaitLogin(a.ctx, l.ID)
		a.later(func() { delete(a.renewing, accountID) })
		return err
	}, func(err error) {
		switch {
		case err == nil:
			a.setToast(L.SignedInAgain())
		case syncd.ReasonOf(err) == "LOGIN_CANCELLED":
		default:
			a.setToast(L.SignInFailed() + " " + errText(err))
		}
	})
}

// folderTile is what a folder's tile on Overview shows.
type folderTile struct {
	name, account, word, detail string
	col                         s.Color
	hollow, active, review      bool
}

// folderCards are the folders, four to a row.
func (a *App) folderCards() {
	p := pal()
	ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
		ui.Row().Style(s.Width(s.Fill)).Children(func() {
			sectionTitle(L.FoldersTitle())
			ui.Spacer()
			link("ov-manage", L.ActionManageFolders()).OnClick(a.act(func() { a.page = pageFolders }))
		})
		show(a, func() int {
			if len(a.snap.Folders) > 0 {
				return 2
			}
			if stateKnown(a.snap) {
				return 1
			}
			return 0
		}, func(n int) {
			if n == 1 {
				muted(L.NoFolders(), fontBody)
			}
		})
		ui.Box().Style(s.Columns(s.Repeat(4, s.Fr(1))), s.Gap(12), s.Width(s.Fill)).Children(func() {
			a.each(func() []string { return folderIDs(a.snap) }, func(id string) {
				show(a, func() folderTile {
					sn := a.snap
					f, _ := sn.Folder(id)
					acc, _ := sn.Account(f.AccountID)
					word, col, hollow := folderWord(f, sn, p)
					t := folderTile{name: f.Name, account: accountName(acc), word: word, col: col, hollow: hollow, active: folderActive(f), review: f.State == syncd.FolderNeedsReview}
					if detail := folderDetail(f, sn); detail != "" && (t.active || f.Queued || f.State == syncd.FolderUpToDate) {
						// Live phase/bytes/rate, queued note, or last sync time.
						t.detail = detail
					}
					return t
				}, func(t folderTile) {
					border, bg := p.border, p.pane
					if t.review {
						border, bg = p.warnBorder, p.warnBg
					}
					ui.Column().Key("ov-f-"+id).Style(s.BorderWidth(1), s.BorderColor(border), s.Background(bg), s.Radius(radiusCard), s.Padding(14), s.Gap(6), s.MinWidth(0)).Children(func() {
						ui.Row().Style(s.Gap(8)).Children(func() {
							ui.Icon(icFolder).Style(s.FontSize(16))
							ui.Text(t.name).Style(s.FontWeight(600), s.Ellipsis("…"), s.MaxLines(1))
						})
						muted(t.account, fontSmall).Style(s.Ellipsis("…"), s.MaxLines(1))
						ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
							if t.active {
								ui.Spinner().Label(t.word).Style(s.FontSize(12), s.TextColor(t.col))
							} else {
								dot(t.col, t.hollow)
							}
							ui.Text(t.word).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(t.col), s.Ellipsis("…"), s.MaxLines(1))
						})
						if t.detail != "" {
							muted(t.detail, fontSmall).Style(s.Ellipsis("…"), s.MaxLines(1))
						}
						if t.active {
							ui.ProgressBar(-1).Style(s.Width(s.Fill), s.Height(3), s.Margin(2, 0, 0, 0))
						}
					})
				})
			})
		})
	})
}

// folderIDs are the folders' IDs in SyncD's order.
func folderIDs(sn syncd.Snapshot) []string {
	ids := make([]string, len(sn.Folders))
	for i, f := range sn.Folders {
		ids[i] = f.ID
	}
	return ids
}
