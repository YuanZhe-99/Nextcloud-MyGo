package gui

import (
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YuanZhe-99/Nextcloud-MyGo/internal/syncd"
	L "github.com/YuanZhe-99/Nextcloud-MyGo/locales"
)

// accountHead is what an account pane's header shows.
type accountHead struct {
	acc            syncd.Account
	o              overall
	signIn, live   bool
	renewing, busy string
	accounts       int
}

// accountPane is an account (design/Account.html, AccountNetwork.html):
// its header with its state and actions, what of it needs the user, its
// figures, then its folders or its addresses, the pane's two tabs.
func (a *App) accountPane() {
	id := a.account
	a.region(func() any {
		sn := a.snap
		acc, _ := sn.Account(id)
		h := accountHead{acc: acc, o: overallFor(sn, id), signIn: needsSignIn(sn, acc), live: sn.Daemon.Connected, accounts: len(sn.Accounts),
			busy: a.busyKey("login-"+id, "login-cancel-"+id, "acc-rm-"+id)}
		if l, ok := a.renewing[id]; ok {
			h.renewing = l.ID + "\x00" + l.LoginURL
		}
		return h
	}, func() { a.accountHeader(id) })
	a.banners()
	pageBody("acc-body", func() {
		show(a, func() bool { return a.page == pageNetwork && a.settings.returning == id }, func(back bool) {
			if back {
				link("net-back", L.BackToSettings()).OnClick(a.act(func() { a.settings.page = spNetwork; a.settings.open = true; a.settings.returning = "" }))
			}
		})
		a.region(a.attentionKey, func() {
			sn := a.snap
			acc, _ := sn.Account(id)
			if needsSignIn(sn, acc) {
				state, _ := authWords(acc)
				notice(false, icKey, pal().subtle, pal().border, pal().muted, L.AttnSignInTitle(accountName(acc)), state, nil)
			}
			if slices.ContainsFunc(accountsFull(sn), func(acc syncd.Account) bool { return acc.ID == id }) {
				notice(false, icCloudUp, pal().warnBg, pal().warnBorder, pal().warn, L.AttnQuotaTitle(accountName(acc)), L.AttnQuotaBody(), nil)
			}
			var names []string
			var first string
			for _, d := range sn.Decisions {
				if d.AccountID != id {
					continue
				}
				f, _ := sn.Folder(d.FolderID)
				names = append(names, f.Name)
				if first == "" && d.Kind == syncd.DecisionBulkDeletions {
					first = f.ID
				}
			}
			if len(names) > 0 {
				notice(false, icShieldWarn, pal().warnBg, pal().warnBorder, pal().warn, L.FilterAttention(len(names)), strings.Join(names, " · "), func() { button("acc-review", L.ActionReview(), nil).OnClick(a.act(func() { a.openReview(first) })) })
			}
		})
		details := ui.NewSignal(false)
		button("acc-details", L.AccountDetails(), icInfo).Style(s.AlignSelf(s.Start)).Selected(details.Get).OnClick(func() { details.Set(!details.Peek()) })
		ui.Show(details.Get, func() { show(a, func() accountTiles { return a.accountTilesOf(id) }, accountTilesView) })
		a.accountTabs(id)
		ui.DynamicOn(func() page { a.rev.Get(); return a.page }, func(pg page) {
			if pg == pageNetwork {
				a.networkTab(id)
				return
			}
			a.foldersTab(id)
		})
	})
}

// accountHeader is an account's avatar, server and user, its state, and
// its buttons: Add a folder (or Sign in in browser while it must sign in
// again) and a menu to sign in again or remove it.
func (a *App) accountHeader(id string) {
	p := pal()
	sn := a.snap
	acc, _ := sn.Account(id)
	signIn := needsSignIn(sn, acc)
	live := sn.Daemon.Connected
	o := overallFor(sn, id)
	r := a.accountRowOf(id)
	sub := acc.DisplayName
	if sub != "" {
		sub += " · "
	}
	sub += accountName(acc)
	a.paneHeader(paneHead{
		lead:  func() { accountAvatar(r, 22, true) },
		title: r.title, sub: sub,
		badge: func() { statusPill(o.word(), o.color(p)) },
		actions: func() {
			if signIn {
				a.signInButtons("acc", id)
			} else {
				button("acc-add-"+id, L.ActionAddFolder(), icPlus).Disabled(!live).OnClick(a.act(func() { a.startAddFolders(id) }))
			}
			_, renewing := a.renewing[id]
			signingIn, removing := a.busy["login-"+id], a.busy["acc-rm-"+id]
			button("acc-more-"+id, "", icMore).Label(L.ActionMore()).Tooltip(L.ActionMore()).PopoverMenuButton(func(m *ui.Menu) {
				m.Item(L.MenuSignInAgain()).Disabled(!live || renewing || signingIn).OnClick(a.act(func() { a.reauthenticate(id) }))
				m.Separator()
				m.Item(L.MenuRemoveAccount()).Danger().Disabled(!live || removing).OnClick(a.act(func() {
					a.ask(L.ConfirmRemoveAccountTitle(accountName(acc)), L.ConfirmRemoveAccountBody(), L.ConfirmRemoveAccount(), func() {
						a.removeAccount(id)
					})
				}))
			})
		},
	})
}

// accountTiles are an account's figures: the address it uses, its folders,
// the last full check, and its sign-in.
type accountTiles struct {
	address, addressSub   string
	addressOK             bool
	folders               int
	foldersSub            string
	checked, signIn, keep string
	signedIn, live        bool
}

// accountTilesOf is an account's figures from the snapshot.
func (a *App) accountTilesOf(id string) accountTiles {
	sn := a.snap
	acc, _ := sn.Account(id)
	t := accountTiles{address: L.NoAddressInUse(), checked: "–", live: sn.Daemon.Connected}
	if e, n, ok := activeEndpoint(sn, id); ok && sn.Daemon.Connected {
		t.address, t.addressOK = e.Name, e.Reachable && e.Verified == syncd.VerifyVerified && !e.Blocked
		t.addressSub = L.PolicyFixed()
		if n.Policy == syncd.PolicyAuto {
			t.addressSub = L.PolicyAuto()
		}
		if e.LatencyMs > 0 {
			t.addressSub += " · " + L.LatencyMs(strconv.Itoa(e.LatencyMs))
		}
	}
	onDemand := 0
	for _, f := range sn.Folders {
		if f.AccountID == id {
			t.folders++
			if f.Mode == syncd.FolderOnDemand {
				onDemand++
			}
		}
	}
	switch full := t.folders - onDemand; {
	case onDemand > 0 && full > 0:
		t.foldersSub = L.CountOnDemand(onDemand) + " · " + L.CountFullFiles(full)
	case onDemand > 0:
		t.foldersSub = L.CountOnDemand(onDemand)
	case full > 0:
		t.foldersSub = L.CountFullFiles(full)
	}
	if !t.live {
		t.address, t.signIn = L.StateUnknown(), L.StateUnknown()
		return t
	}
	if stateKnown(sn) && !sn.Daemon.CheckedAt.IsZero() {
		t.checked = ago(sn.Daemon.CheckedAt, time.Now())
	}
	t.signIn, t.signedIn, t.keep = L.SignedIn(), !needsSignIn(sn, acc), credentialStore()
	if !t.signedIn {
		t.signIn, _ = authWords(acc)
	}
	return t
}

// accountTilesView shows an account's figures as four tiles.
func accountTilesView(t accountTiles) {
	p := pal()
	ui.Box().Style(s.Columns(s.Repeat(4, s.Fr(1))), s.Gap(12), s.Width(s.Fill)).Children(func() {
		tileCard := func(label string, value func(), sub string) {
			card().Style(s.Padding(13, 16), s.Gap(2)).Children(func() {
				muted(label, fontSmall)
				ui.Row().Style(s.Gap(8), s.Align(s.Center), s.MinWidth(0)).Children(value)
				if sub != "" {
					muted(sub, fontSmall).Style(s.Ellipsis("…"), s.MaxLines(1))
				}
			})
		}
		tileCard(L.TileAddress(), func() {
			if t.addressOK {
				dot(p.success, false)
			}
			ui.Text(t.address).Style(s.FontSize(fontSection), s.FontWeight(s.Bold), s.Ellipsis("…"), s.MaxLines(1))
		}, t.addressSub)
		tileCard(L.FoldersTitle(), func() {
			ui.Text(strconv.Itoa(t.folders)).Style(s.FontSize(fontSection), s.FontWeight(s.Bold), s.FontFeatures("tnum"))
		}, t.foldersSub)
		tileCard(L.TileChecked(), func() {
			ui.Text(t.checked).Style(s.FontSize(fontSection), s.FontWeight(s.Bold), s.Ellipsis("…"), s.MaxLines(1))
		}, "")
		tileCard(L.TileSignIn(), func() {
			if t.signedIn {
				ui.Icon(icCheckRound).Style(s.Width(16), s.Height(16), s.TextColor(p.success))
			} else if t.live {
				ui.Icon(icKey).Style(s.Width(16), s.Height(16), s.TextColor(p.warn))
			}
			ui.Text(t.signIn).Style(s.FontSize(fontSection), s.FontWeight(s.Bold), s.Ellipsis("…"), s.MaxLines(1))
		}, t.keep)
	})
}

// accountTabs chooses the account pane's tab: its folders or its
// addresses; on the Network tab the choice of address follows.
func (a *App) accountTabs(id string) {
	type tabs struct {
		pg                    page
		folders, addresses    int
		auto, live, busy      bool
		policy                syncd.Policy
		hasAccount, autoShown bool
	}
	show(a, func() tabs {
		sn := a.snap
		n, _ := sn.Network(id)
		t := tabs{pg: a.page, auto: sn.Daemon.Capabilities["endpointAutoSwitch"], live: sn.Daemon.Connected, busy: a.busy["policy"], policy: n.Policy}
		_, t.hasAccount = sn.Account(id)
		for _, f := range sn.Folders {
			if f.AccountID == id {
				t.folders++
			}
		}
		for _, e := range sn.Endpoints {
			if e.AccountID == id {
				t.addresses++
			}
		}
		// Automatic choice is offered only when SyncD supports it; an
		// account already on it can still leave it (never presented as
		// supported otherwise).
		t.autoShown = t.auto || n.Policy == syncd.PolicyAuto
		return t
	}, func(t tabs) {
		ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Wrap(true), s.Align(s.Center), s.Margin(4, 0, 0, 0)).Children(func() {
			cur := 0
			if t.pg == pageNetwork {
				cur = 1
			}
			sel := ui.NewSignal(cur)
			ui.Segmented(sel, L.TabFolders(t.folders), L.TabNetwork(t.addresses)).Key("acc-tab").Label(L.TabsLabel()).OnChange(a.act(func() {
				a.page = pageFolders
				if sel.Peek() == 1 {
					a.page = pageNetwork
				}
			}))
			ui.Spacer()
			if t.pg != pageNetwork {
				return
			}
			if t.autoShown {
				muted(L.NetworkHowChosen(), fontSmall)
				mode := 0
				if t.policy != syncd.PolicyAuto {
					mode = 1
				}
				msel := ui.NewSignal(mode)
				ui.Segmented(msel, L.NetworkModeAuto(), L.NetworkModeFixed()).Key("net-mode").Label(L.NetworkHowChosen()).Disabled(!t.live || t.busy || !t.hasAccount).
					OnChange(a.act(func() {
						m := msel.Peek()
						if m != 1 && !t.auto {
							return
						}
						pol, fixed := syncd.PolicyAuto, ""
						if m == 1 {
							n, _ := a.snap.Network(id)
							pol, fixed = syncd.PolicyFixed, n.ActiveID
							if fixed == "" {
								fixed = mainEndpoint(a.snap, id)
							}
						}
						a.requestPolicy(id, pol, fixed)
					}))
			}
			primary("net-add", L.ActionAddAddress(), icPlus).Disabled(!t.hasAccount || !t.live).OnClick(a.act(a.openAddAddress))
		})
	})
}

// foldersTab is an account's folders as rows, and what removing does.
func (a *App) foldersTab(id string) {
	p := pal()
	show(a, func() bool {
		return stateKnown(a.snap) && !slices.ContainsFunc(a.snap.Folders, func(f syncd.Folder) bool { return f.AccountID == id })
	}, func(none bool) {
		if none {
			card().Style(s.Padding(14, 16), s.Width(s.Fill)).Children(func() { muted(L.NoFolders(), 13) })
		}
	})
	listBox().Key("acc-folders").Children(func() {
		a.each(func() []string {
			var ids []string
			for _, f := range a.snap.Folders {
				if f.AccountID == id {
					ids = append(ids, f.ID)
				}
			}
			return ids
		}, a.folderRow)
	})
	ui.Row().Style(s.Gap(8), s.Padding(0, 4)).Children(func() {
		ui.Icon(icInfo).Style(s.Width(14), s.Height(14), s.TextColor(p.muted))
		muted(L.RemoveNote(), fontSmall).Style(s.Wrap(true))
	})
}

// removeAccount removes the account with its folders, as its question
// said: SyncD stops their syncing itself, waiting for a running cycle, and
// every file stays on both sides (protocol 1.9).
func (a *App) removeAccount(accountID string) {
	a.do("acc-rm-"+accountID, func() error { return a.client.RemoveAccount(accountID) }, nil)
}

// canAddAccount tells whether another account may be added: always the
// first, a further one only where SyncD supports several (multiAccount).
func (a *App) canAddAccount() bool {
	return len(a.snap.Accounts) == 0 || a.snap.Daemon.Capabilities["multiAccount"]
}

// credentialStore says where this system keeps an account's app password:
// SyncD's alone, never shown or read here.
func credentialStore() string {
	if runtime.GOOS == "darwin" {
		return L.CredentialStoreMac()
	}
	return L.CredentialStoreWindows()
}

// folderLine is what a folder's row shows beyond the folder itself.
type folderLine struct {
	f                                       syncd.Folder
	first, live, paused, busy               bool
	modeShown, onDemandOK, closable, hollow bool
	minor                                   int
	note, word, detail                      string
	col                                     s.Color
}

// folderRow is a folder: its name and how its files stay on this PC, where
// it syncs, its state as a chip, and its buttons.
func (a *App) folderRow(id string) {
	p := pal()
	show(a, func() folderLine {
		sn := a.snap
		f, _ := sn.Folder(id)
		l := folderLine{f: f, live: sn.Daemon.Connected, paused: sn.Daemon.AllPaused, busy: a.busy["f-"+id] || !sn.Daemon.Connected,
			modeShown: modeShown(sn, f), onDemandOK: sn.Daemon.Capabilities["virtualFiles"], minor: sn.Daemon.ProtocolMinor}
		l.first = slices.IndexFunc(sn.Folders, func(o syncd.Folder) bool { return o.AccountID == f.AccountID }) == slices.IndexFunc(sn.Folders, func(o syncd.Folder) bool { return o.ID == id })
		l.note, l.closable = conversionLine(f, a.prefs.ConversionNotesClosed)
		l.word, l.col, l.hollow = folderWord(f, sn, p)
		l.detail = folderDetail(f, sn)
		return l
	}, func(l folderLine) {
		f := l.f
		tileBg, tileFg := p.tileBg, p.muted
		switch {
		case f.State == syncd.FolderNeedsReview:
			tileBg, tileFg = p.warnBg, p.warn
		case l.live && folderActive(f):
			tileBg, tileFg = p.tint, p.accentText
		case l.col == p.success:
			tileBg, tileFg = p.successBg, p.success
		}
		ui.Row().Key("fr-"+id).Style(s.Width(s.Fill), s.Padding(12, 16), s.Gap(12), s.Wrap(true), s.Align(s.Center), listRule(l.first)).Children(func() {
			roundTile(icFolder, 36, tileBg, tileFg, s.Color{})
			ui.Column().Style(s.Grow(1), s.Basis(220), s.MinWidth(0), s.Gap(2)).Children(func() {
				ui.Row().Style(s.Gap(8), s.Wrap(true), s.Align(s.Center)).Children(func() {
					ui.Text(f.Name).Tooltip(f.Name).Style(s.FontWeight(s.Bold), s.Ellipsis("…"), s.MaxLines(1))
					if l.modeShown {
						pill(modeWord(f), p.tileBg, p.muted)
					}
				})
				muted(f.LocalPath+"  ⇄  "+f.RemotePath, fontSmall).Tooltip(f.LocalPath+"  ⇄  "+f.RemotePath).Style(s.Ellipsis("…"), s.MaxLines(1))
				if l.note != "" {
					ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Margin(4, 0, 0, 0)).Children(func() {
						ui.Icon(icInfo).Style(s.Width(13), s.Height(13), s.TextColor(p.accentText))
						ui.Text(l.note).Style(s.FontSize(fontSmall), s.Wrap(true), s.Grow(1), s.MinWidth(0))
						if l.closable {
							link("fr-note-close-"+f.ID, L.ActionDismiss()).OnClick(a.act(func() { a.closeConversionNote(f.ID) }))
						}
					})
				}
			})
			stateChip(l.word, l.detail, l.col, l.hollow, l.live && folderActive(f))
			ui.Row().Style(s.Gap(8), s.NoShrink(true), s.Align(s.Center), s.MarginLeft(s.AutoMargin)).Children(func() { a.folderButtons(l) })
		})
	})
}

// folderButtons are a folder row's Open, its one action (Review, Resume or
// Pause) and its menu: Check now, how its files stay on this PC, and Stop
// syncing.
func (a *App) folderButtons(l folderLine) {
	f, busy := l.f, l.busy
	iconButton("fr-open-"+f.ID, icFolderOpen, L.ActionOpen(), false).OnClick(func() { a.openPath(f.LocalPath) })
	switch {
	case f.State == syncd.FolderNeedsReview:
		primary("fr-review-"+f.ID, L.ActionReview(), nil).OnClick(a.act(func() { a.openReview(f.ID) }))
	case f.UserPaused:
		iconButton("fr-resume-"+f.ID, icPlay, L.ActionResume(), false).Disabled(busy).OnClick(a.act(func() {
			a.do("f-"+f.ID, func() error { return a.client.ResumeFolder(f.ID) }, nil)
		}))
	case f.State != syncd.FolderWaitingSignIn:
		iconButton("fr-pause-"+f.ID, icPause, L.ActionPause(), false).Disabled(busy).OnClick(a.act(func() {
			a.do("f-"+f.ID, func() error { return a.client.PauseFolder(f.ID) }, nil)
		}))
	}
	iconButton("fr-more-"+f.ID, icMore, L.ActionMore(), false).PopoverMenuButton(func(m *ui.Menu) {
		canCheck := !f.UserPaused && !l.paused && f.State != syncd.FolderNeedsReview && f.State != syncd.FolderWaitingSignIn
		m.Item(L.ActionCheckNow()).Disabled(busy || !canCheck).OnClick(a.act(func() {
			a.do("f-"+f.ID, func() error { return a.client.SyncNow(f.ID) }, nil)
		}))
		a.availabilityItems(m, l)
		m.Separator()
		m.Item(L.MenuStopFolder(f.Name)).Danger().Disabled(busy).OnClick(a.act(func() {
			a.ask(L.ConfirmStopFolderTitle(folderScope(a.snap, f)), L.ConfirmStopFolderBody(), L.ConfirmStopFolder(), func() {
				a.do("f-"+f.ID, func() error { return a.client.RemoveFolder(f.ID) }, nil)
			})
		}))
	})
}

// closeConversionNote keeps a converted folder's note closed in gui.json,
// forgetting folders no longer in SyncD's list.
func (a *App) closeConversionNote(folderID string) {
	pr := a.prefs
	closed := []string{folderID}
	for _, id := range pr.ConversionNotesClosed {
		if _, ok := a.snap.Folder(id); ok && id != folderID {
			closed = append(closed, id)
		}
	}
	pr.ConversionNotesClosed = closed
	a.setPrefs(pr)
}

// availabilityItems are a folder menu's choices of how its files stay on
// this PC (protocol 1.12): for an on-demand folder, always here, on demand
// or freed (asked first); for a full-file folder where on-demand files
// exist, switching to them in place (asked first). Nothing from an earlier
// SyncD, which cannot do it.
func (a *App) availabilityItems(m *ui.Menu, l folderLine) {
	f := l.f
	if l.minor < 12 {
		return
	}
	set := func(v syncd.Availability) {
		a.do("f-"+f.ID, func() error { return a.client.SetAvailability(f.ID, v) }, nil)
	}
	switch {
	case f.Mode == syncd.FolderOnDemand:
		m.Separator()
		for _, o := range []struct {
			v          syncd.Availability
			word, hint string
		}{
			{syncd.AvailabilityAlwaysLocal, L.AvailAlwaysLocal(), L.AvailAlwaysLocalHint()},
			{syncd.AvailabilityOnDemand, L.ModeOnDemand(), L.AvailOnDemandHint()},
			{syncd.AvailabilityOnlineOnly, L.AvailOnlineOnly(), L.AvailOnlineOnlyHint()},
		} {
			m.Item(o.word).Subtitle(o.hint).Radio(f.Availability == o.v).Disabled(l.busy).OnClick(a.act(func() {
				switch {
				case f.Availability == o.v:
				case o.v == syncd.AvailabilityOnlineOnly:
					a.ask(L.ConfirmFreeUpTitle(folderScope(a.snap, f)), L.ConfirmFreeUpBody(), L.AvailOnlineOnly(), func() { set(o.v) })
				default:
					set(o.v)
				}
			}))
		}
	case l.onDemandOK && f.Conversion != syncd.ConversionPending:
		m.Separator()
		m.Item(L.MenuUseOnDemand()).Subtitle(L.AvailOnDemandHint()).Disabled(l.busy).OnClick(a.act(func() {
			a.ask(L.ConfirmUseOnDemandTitle(folderScope(a.snap, f)), L.ConfirmUseOnDemandBody(), L.MenuUseOnDemand(), func() { set(syncd.AvailabilityOnDemand) })
		}))
	}
}

// confirmState is a question waiting for the user's answer.
type confirmState struct {
	open                 *ui.Signal[bool]
	title, body, confirm string
	then                 func()
}

// ask shows a question with a button that does then, and Cancel.
func (a *App) ask(title, body, confirm string, then func()) {
	a.confirm.title, a.confirm.body, a.confirm.confirm, a.confirm.then = title, body, confirm, then
	a.confirm.open.Set(true)
}

// confirmDialog is the question ask shows: Cancel first, then the button
// that does it.
func (a *App) confirmDialog() {
	type question struct{ title, body, confirm string }
	show(a, func() question { return question{a.confirm.title, a.confirm.body, a.confirm.confirm} }, func(q question) {
		if q.confirm == "" {
			return
		}
		ui.AlertDialog(a.confirm.open, q.title, q.body,
			ui.AlertButton{Label: L.ActionCancel()},
			ui.AlertButton{Label: q.confirm, Destructive: true, OnClick: a.act(func() {
				if then := a.confirm.then; then != nil {
					a.confirm.then = nil
					then()
				}
			})})
	})
}
