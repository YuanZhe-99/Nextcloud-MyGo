package gui

import (
	"fmt"
	"slices"
	"strconv"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YuanZhe-99/Nextcloud-MyGo/internal/syncd"
	L "github.com/YuanZhe-99/Nextcloud-MyGo/locales"
)

// homeHead is what Home's header shows.
type homeHead struct {
	accounts, folders                int
	o                                overall
	paused, live, busyAll, busyCheck bool
}

// overviewPage is Home (design/Home.html): what sync does now, the address
// each account uses, what needs the user, and every folder.
func (a *App) overviewPage() {
	a.region(func() any {
		d := a.snap.Daemon
		return homeHead{len(a.snap.Accounts), len(a.snap.Folders), overallOf(a.snap), d.AllPaused, d.Connected, a.busy["all"], a.busy["check"]}
	}, func() {
		p := pal()
		d := a.snap.Daemon
		o := overallOf(a.snap)
		h := homeHead{paused: d.AllPaused, live: d.Connected, busyAll: a.busy["all"], busyCheck: a.busy["check"]}
		a.paneHeader(paneHead{
			lead: headIcon(icHome), title: L.NavHome(), sub: L.CountAccounts(len(a.snap.Accounts)) + " · " + L.CountFolders(len(a.snap.Folders)),
			badge: func() { statusPill(o.word(), o.color(p)) },
			actions: func() {
				if h.paused {
					button("ov-resume", L.ActionResumeSync(), icPlay).Disabled(!h.live || h.busyAll).OnClick(a.act(func() { a.do("all", a.client.ResumeAll, nil) }))
				} else {
					button("ov-pause", L.ActionPauseSync(), icPause).Disabled(!h.live || h.busyAll).OnClick(a.act(func() { a.do("all", a.client.PauseAll, nil) }))
				}
				checkLabel := L.ActionCheckNow()
				if h.busyCheck {
					checkLabel = L.ActionChecking()
				}
				button("ov-check", checkLabel, icRefresh).Disabled(!h.live || h.paused || h.busyCheck).OnClick(a.act(a.checkAll))
			},
		})
	})
	a.banners()
	pageBody("ov-body", func() {
		ui.Box().Style(s.Columns(s.Tracks(s.Fr(1.15), s.Fr(1))), s.Gap(12), s.Width(s.Fill)).Children(func() {
			show(a, a.heroModel, heroCard)
			ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(8)).Children(func() {
				show(a, func() int { return waitingCount(a.snap) }, func(n int) {
					if n > 0 {
						button("ov-attention", L.FilterAttention(n), icShieldWarn).Style(s.Width(s.Fill)).OnClick(a.act(func() { a.openReview("") }))
					}
				})
				a.throughCard()
			})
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

// hero is what the Sync card shows.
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
		if sn.Daemon.Connected && stateKnown(sn) {
			h.detail = L.UnknownFolderDetail()
		}
		moving, hydrating = nil, nil
	case o == overallPaused:
		h.title, h.detail = L.OverviewPaused(), L.DetailAllPaused()
		moving, hydrating = nil, nil
	case o == overallLimited:
		h.title, h.detail = L.SyncLimited(), L.LimitedDetail()
	case o == overallEmpty:
		h.title, h.detail = L.NoSyncFolders(), L.NoFolders()
	case o == overallQueued:
		h.title, h.detail = L.FolderQueued(), L.FolderQueuedDetail()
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
	h.icon, h.iconBg, h.iconFg = icCheckRound, p.successBg, p.success
	// The icon follows the title: what moves wins over what waits.
	switch {
	case o == overallUnknown || o == overallOffline:
		h.icon, h.iconBg, h.iconFg = icCloudOff, p.tileBg, p.muted
	case o == overallPaused || o == overallLimited:
		h.icon, h.iconBg, h.iconFg = icPause, p.tileBg, p.muted
	case o == overallQueued || o == overallEmpty:
		h.icon, h.iconBg, h.iconFg = icFolder, p.tileBg, p.muted
	case h.active:
	case o == overallNeedsYou:
		h.icon, h.iconBg, h.iconFg = icWarn, p.warnBg, p.warn
	case o == overallFinished:
		h.icon, h.iconBg, h.iconFg = icCheck, p.tileBg, p.muted
	}
	if o != overallUnknown && !sn.Daemon.CheckedAt.IsZero() {
		h.checked = L.DetailLastCheck(ago(sn.Daemon.CheckedAt, time.Now()))
	}
	return h
}

// heroCard shows the hero: the card's title, what sync does in large type
// with the loading indicator while something moves, and when everything
// was last checked.
func heroCard(h hero) {
	card().Style(s.Padding(16), s.Gap(12)).Children(func() {
		ui.Text(L.CardSync()).Style(s.FontWeight(s.Bold))
		ui.Row().Style(s.Gap(12), s.Align(s.Start)).Children(func() {
			if h.active {
				ui.Spinner().Label(h.title).Style(s.Width(22), s.Height(22), s.Margin(4, 0, 0, 0), s.TextColor(pal().accent))
			} else {
				roundTile(h.icon, 36, h.iconBg, h.iconFg, s.Color{})
			}
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
				ui.Text(h.title).Style(s.FontSize(fontTitle), s.FontWeight(s.Bold))
				muted(h.detail, fontBody).Style(s.Wrap(true))
			})
		})
		if h.active {
			// Activity of unknown length: no total exists yet.
			ui.ProgressBar(-1).Style(s.Width(s.Fill), s.Height(4))
		}
		if h.checked != "" {
			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(pal().border))
			muted(h.checked, fontSmall)
		}
	})
}

// through is what the card of the addresses in use shows: the account
// shown (the first unless one was chosen), with the selected account identity.
type through struct {
	shown, ok, live, auto, verified bool
	accountID, account, name, host  string
	why, chip, chipDetail           string
	kind                            syncd.EndpointKind
}

// throughCard is the address the account shown uses and why. A click opens its addresses.
func (a *App) throughCard() {
	p := pal()
	show(a, func() through {
		sn := a.snap
		if len(sn.Accounts) == 0 {
			return through{}
		}
		acc, ok := sn.Account(a.account)
		if !ok {
			acc = sn.Accounts[0]
		}
		e, n, ok := activeEndpoint(sn, acc.ID)
		t := through{shown: true, ok: ok, live: sn.Daemon.Connected, auto: n.Policy == syncd.PolicyAuto, accountID: acc.ID, account: accountName(acc),
			name: e.Name, host: hostOf(e.URL), kind: e.Kind, verified: e.Verified == syncd.VerifyVerified}
		if slices.IndexFunc(sn.Endpoints, func(other syncd.Endpoint) bool { return other.AccountID == acc.ID && other.ID != e.ID }) < 0 {
			t.why = L.OnlyAddress()
		}
		if at, reason := lastSwitch(sn, n); !at.IsZero() {
			t.why = L.SwitchedAgo(ago(at, time.Now()), reasonSentence(reason))
		}
		if n.Switching || n.RequestedEndpointID != "" {
			t.why = L.Switching()
		}
		if e.LatencyMs > 0 && e.Reachable && !e.Blocked && t.verified {
			t.chip, t.chipDetail = L.LatencyReachable(), L.LatencyMs(strconv.Itoa(e.LatencyMs))
			if fastest(sn, e) {
				t.chip = L.LatencyFastest()
			}
		}
		return t
	}, func(t through) {
		if !t.shown {
			return
		}
		ui.ButtonBase().Key("ov-through").Label(L.ConnectedThrough()).Style(s.Background(p.subtle), s.BorderWidth(1), s.BorderColor(p.border), s.Radius(radiusCard), s.Padding(16),
			s.Hover(s.Background(p.hover)), s.MinWidth(0)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
				ui.Row().Style(s.Gap(8), s.Width(s.Fill)).Children(func() {
					ui.Text(L.ConnectedThrough()).Style(s.FontWeight(s.Bold), s.Grow(1))
					word := L.PolicyAuto()
					if !t.auto {
						word = L.PolicyFixed()
					}
					pill(word, p.tint, p.accentText)
				})
				muted(t.account, fontSmall).Style(s.Wrap(true))
				if !t.live {
					muted(L.StateUnknown(), fontBody)
				} else if !t.ok {
					muted(L.NoAddressInUse(), fontBody).Style(s.Wrap(true))
				} else {
					ui.Row().Style(s.Gap(12), s.Width(s.Fill), s.Align(s.Center)).Children(func() {
						roundTile(kindIcon(t.kind), 32, p.tileBg, p.muted, s.Color{})
						ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
							ui.Text(t.name).Tooltip(t.name).Style(s.FontSize(18), s.FontWeight(s.Bold), s.Ellipsis("…"), s.MaxLines(1))
							if t.verified {
								muted(L.VerifiedAs(t.host), fontSmall).Style(s.Ellipsis("…"), s.MaxLines(1))
							}
						})
						if t.chip != "" {
							stateChip(t.chip, t.chipDetail, p.success, false, false)
						}
					})
					if t.why != "" {
						muted(t.why, 13).Style(s.Wrap(true))
					}
				}
				ui.Row().Style(s.Gap(2), s.AlignSelf(s.End), s.Align(s.Center)).Children(func() {
					ui.Text(L.ActionAddresses()).Style(s.FontSize(fontSmall), s.TextColor(p.accentText))
					ui.Icon(icRight).Style(s.Width(14), s.Height(14), s.TextColor(p.accentText))
				})
			})
		}).OnClick(a.act(func() { a.account, a.page = t.accountID, pageNetwork }))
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
		n := waitingCount(a.snap)
		if n == 0 {
			return
		}
		ui.Column().Style(s.Width(s.Fill), s.Gap(8), s.Margin(8, 0, 0, 0)).Children(func() {
			sectionTitle(L.NeedsAttention(), strconv.Itoa(n))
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
		folderPaths(sn), sn.Accounts, a.account)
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

// attentionItems puts deletion holds before conflicts, sign-in and quota messages.
func (a *App) attentionItems(key string) {
	p := pal()
	sn := a.snap
	if key != "act" { // Activity already shows the full review cards.
		for _, d := range reviews(sn) {
			f, _ := sn.Folder(d.FolderID)
			notice(false, icShieldWarn, p.warnBg, p.warnBorder, p.warn, L.ReviewTitle(d.Count), L.AttnDeletionsBody(folderScope(sn, f)), func() {
				primary(key+"-review-"+d.ID, L.ActionReview(), nil).OnClick(a.act(func() { a.openReview(d.FolderID) }))
			})
		}
	}
	for _, d := range sn.Decisions {
		if d.Kind == syncd.DecisionConflict {
			f, _ := sn.Folder(d.FolderID)
			notice(false, icFiles, p.subtle, p.border, p.muted, L.AttnConflictTitle(d.File), L.AttnConflictBody(d.Copy, folderScope(sn, f)), func() {
				button(key+"-show-"+d.ID, L.ActionShowInFolder(), icFolderOpen).OnClick(func() { a.openPath(f.LocalPath) })
				button(key+"-resolve-"+d.ID, L.ActionMarkResolved(), nil).Disabled(!sn.Daemon.Connected || a.busy["d-"+d.ID]).OnClick(a.act(func() {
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
		notice(false, icKey, p.subtle, p.border, p.muted, L.AttnSignInTitle(accountName(acc)), body, func() {
			a.signInButtons(key, acc.ID)
		})
	}
	// A full server: the cycles finish, but nothing new is uploaded until
	// the user frees space there; no button can do that for them.
	for _, acc := range accountsFull(sn) {
		notice(false, icCloudUp, p.warnBg, p.warnBorder, p.warn, L.AttnQuotaTitle(accountName(acc)), L.AttnQuotaBody(), nil)
	}
}

// signInButtons are an account's Sign in in browser, or, while its
// browser sign-in is under way, Open the browser again and Cancel.
// Notes: its region's key holds a.renewing, the busy "login-" commands and
// whether SyncD is connected.
func (a *App) signInButtons(key, accountID string) {
	if l, ok := a.renewing[accountID]; ok {
		button(key+"-again-"+accountID, L.OpenBrowserAgain(), icExternal).OnClick(func() { a.openBrowser(l.LoginURL) })
		button(key+"-cancel-"+accountID, L.ActionCancel(), nil).Disabled(!a.snap.Daemon.Connected || a.busy["login-cancel-"+accountID]).OnClick(a.act(func() {
			a.do("login-cancel-"+accountID, func() error { return a.client.CancelLogin(l.ID) }, nil)
		}))
		return
	}
	button(key+"-signin-"+accountID, L.ActionSignInBrowser(), icExternal).Disabled(a.busy["login-"+accountID] || !a.snap.Daemon.Connected).OnClick(a.act(func() {
		a.reauthenticate(accountID)
	}))
}

// notice presents an issue with a round icon, title, explanation and buttons at the
// end, or under the words when stacked (a narrow column). bg and border
// tint it: the warning colour for what waits on the user, the surface for
// information.
func notice(stacked bool, icon *ui.SVG, bg, border, tone s.Color, title, body string, actions func()) {
	p := pal()
	round := bg
	if bg == p.subtle || bg == p.pane {
		round = p.tileBg
	}
	ui.Row().Style(s.Width(s.Fill), s.Gap(14), s.Padding(12, 14), s.Radius(radiusCard), s.Background(bg), s.BorderWidth(1), s.BorderColor(border), s.Wrap(true), s.Align(s.Center)).Children(func() {
		roundTile(icon, 36, round, tone, s.Color{})
		ui.Column().Style(s.Grow(1), s.Basis(220), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Text(title).Style(s.FontWeight(s.Bold), s.Wrap(true))
			if body != "" {
				muted(body, 13).Style(s.Wrap(true))
			}
			if stacked && actions != nil {
				ui.Row().Style(s.Gap(8), s.Wrap(true), s.Margin(8, 0, 0, 0)).Children(actions)
			}
		})
		if !stacked && actions != nil {
			ui.Row().Style(s.Gap(8), s.MaxWidth(s.Fill), s.Wrap(true), s.MarginLeft(s.AutoMargin)).Children(actions)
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

// The folder filter on Home.
const (
	homeAll = iota
	homeNeedsYou
)

// folderNeedsYou tells whether a folder waits on the user: a review, a
// sign-in, an error or a full server.
func folderNeedsYou(f syncd.Folder) bool {
	return f.State == syncd.FolderNeedsReview || f.State == syncd.FolderWaitingSignIn || f.State == syncd.FolderError || quotaFull(f)
}

// folderTile is what a folder's card on Home shows.
type folderTile struct {
	name, account, word, detail string
	speed, moved, done          string
	col                         s.Color
	hollow, active, review      bool
	paused, figures             bool
	path                        string
}

// folderCards lays out one to three cards per row, each showing
// the folder and its account, its state, three figures while it moves or
// rests, and its main action.
func (a *App) folderCards() {
	p := pal()
	ui.Column().Style(s.Width(s.Fill), s.Gap(10), s.Margin(8, 0, 0, 0)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
			show(a, func() int { return len(a.snap.Folders) }, func(n int) { sectionTitle(L.FoldersTitle(), strconv.Itoa(n)) })
			ui.Spacer()
			ui.Segmented(a.homeFilter, L.FilterAll(), L.FilterNeedsYou()).Key("ov-filter").Label(L.FoldersTitle())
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
		show(a, func() bool {
			return a.homeFilter.Get() == homeNeedsYou && stateKnown(a.snap) && len(a.snap.Folders) > 0 && !slices.ContainsFunc(a.snap.Folders, folderNeedsYou)
		}, func(empty bool) {
			if empty {
				muted(L.NoFolderIssues(), fontBody)
			}
		})
		grid := ui.Box().Style(s.Columns(s.Repeat(3, s.Fr(1))), s.Gap(12), s.Width(s.Fill))
		sz := grid.Size()
		grid.Style(s.When(func() bool { return sz.Get().Width < 780 }, s.Columns(s.Repeat(2, s.Fr(1)))), s.When(func() bool { return sz.Get().Width < 520 }, s.Columns(s.Repeat(1, s.Fr(1))))).Children(func() {
			a.each(func() []string {
				var ids []string
				needs := a.homeFilter.Get() == homeNeedsYou
				for _, f := range a.snap.Folders {
					if !needs || folderNeedsYou(f) {
						ids = append(ids, f.ID)
					}
				}
				return ids
			}, func(id string) {
				show(a, func() folderTile {
					sn := a.snap
					f, _ := sn.Folder(id)
					acc, _ := sn.Account(f.AccountID)
					word, col, hollow := folderWord(f, sn, p)
					t := folderTile{name: f.Name, account: accountName(acc), word: word, col: col, hollow: hollow, active: sn.Daemon.Connected && folderActive(f),
						review: f.State == syncd.FolderNeedsReview, paused: f.UserPaused, path: f.LocalPath}
					if modeShown(sn, f) {
						t.account += " · " + modeWord(f)
					}
					t.detail = folderDetail(f, sn)
					if t.active || sn.Daemon.Connected && f.State == syncd.FolderUpToDate {
						t.figures = true
						t.speed, t.moved, t.done = "–", "–", strconv.Itoa(f.FilesDone)
						if f.BytesPerSecond > 0 {
							t.speed = size(f.BytesPerSecond) + "/s"
						}
						if f.TransferredBytes > 0 {
							t.moved = size(f.TransferredBytes)
						}
					}
					return t
				}, func(t folderTile) { a.folderCard(id, t) })
			})
		})
	})
}

// folderCard is one folder's card on Home.
func (a *App) folderCard(id string, t folderTile) {
	p := pal()
	border, tileBg, tileFg := p.border, p.tileBg, p.muted
	switch {
	case t.review:
		border, tileBg, tileFg = p.warnBorder, p.warnBg, p.warn
	case t.active:
		tileBg, tileFg = p.tint, p.accentText
	case t.col == p.success:
		tileBg, tileFg = p.successBg, p.success
	}
	ui.Column().Key("ov-f-"+id).Style(s.Background(p.subtle), s.BorderWidth(1), s.BorderColor(border), s.Radius(radiusCard), s.Padding(16), s.Gap(10), s.MinWidth(0)).Children(func() {
		ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
			roundTile(icFolder, 36, tileBg, tileFg, s.Color{})
			ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Text(t.name).Tooltip(t.name).Style(s.FontWeight(s.Bold), s.Ellipsis("…"), s.MaxLines(1))
				muted(t.account, fontSmall).Tooltip(t.account).Style(s.Ellipsis("…"), s.MaxLines(1))
			})
		})
		ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
			if t.active {
				ui.Spinner().Label(t.word).Style(s.Width(11), s.Height(11), s.TextColor(t.col))
			} else {
				dot(t.col, t.hollow)
			}
			ui.Text(t.word).Style(s.FontSize(fontSmall), s.FontWeight(s.Bold), s.TextColor(t.col), s.NoShrink(true))
			if t.detail != "" && !t.active {
				muted("· "+t.detail, fontSmall).Style(s.Ellipsis("…"), s.MaxLines(1), s.MinWidth(0))
			}
		})
		if t.figures {
			ui.Box().Style(s.Columns(s.Repeat(3, s.Fr(1))), s.Gap(10), s.Width(s.Fill)).Children(func() {
				figure := func(label, value string, lit bool) {
					ui.Column().Style(s.MinWidth(0), s.Gap(2)).Children(func() {
						muted(label, fontSmall)
						ui.Text(value).Style(s.FontWeight(s.Bold), s.FontFeatures("tnum"), s.SingleLine(true), s.Ellipsis("…"))
						bar := p.tileBg
						if lit {
							bar = p.accent
						}
						ui.Box().Style(s.Width(s.Fill), s.Height(3), s.Radius(2), s.Background(bar))
					})
				}
				figure(L.FigureSpeed(), t.speed, t.active && t.speed != "–")
				figure(L.FigureMoved(), t.moved, t.active && t.moved != "–")
				figure(L.FigureFiles(), t.done, false)
			})
		}
		ui.Spacer()
		ui.Row().Style(s.Gap(8), s.Width(s.Fill)).Children(func() {
			switch {
			case t.review:
				primary("ov-f-review-"+id, L.ActionReview(), nil).Style(s.Grow(1)).OnClick(a.act(func() { a.openReview(id) }))
				button("ov-f-open-"+id, "", icFolderOpen).Label(L.ActionOpen()).Tooltip(L.ActionOpen()).OnClick(func() { a.openPath(t.path) })
			case t.paused:
				button("ov-f-resume-"+id, L.ActionResume(), icPlay).Style(s.Grow(1)).Disabled(follow(a, func() bool { return a.busy["f-"+id] || !a.snap.Daemon.Connected })).OnClick(a.act(func() {
					a.do("f-"+id, func() error { return a.client.ResumeFolder(id) }, nil)
				}))
				button("ov-f-open-"+id, "", icFolderOpen).Label(L.ActionOpen()).Tooltip(L.ActionOpen()).OnClick(func() { a.openPath(t.path) })
			default:
				button("ov-f-open-"+id, L.ActionOpen(), icFolderOpen).Style(s.Grow(1)).OnClick(func() { a.openPath(t.path) })
			}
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
