package gui

import (
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YuanZhe-99/Nextcloud-MyGo/internal/syncd"
	L "github.com/YuanZhe-99/Nextcloud-MyGo/locales"
)

// folderTracks are the columns of a folder's row: name, paths, state,
// buttons.
var folderTracks = s.Columns(s.Tracks(s.Fr(1.2), s.Fr(1.5), s.Fr(1.1), s.Fixed(210)))

// foldersPage is each account with its folders (design/Folders.html).
func (a *App) foldersPage() {
	pageHeader(L.NavFolders(), func() {
		show(a, a.canAddAccount, func(can bool) {
			b := button("fo-add-account", L.ActionAddAccount(), icPlus).Disabled(!can)
			if !can {
				b.Tooltip(L.OneAccountOnly())
			}
			b.OnClick(a.act(a.startSetup))
		})
	})
	pageBody("fo-body", func() {
		a.each(func() []string {
			ids := make([]string, len(a.snap.Accounts))
			for i, acc := range a.snap.Accounts {
				ids[i] = acc.ID
			}
			return ids
		}, a.accountSection)
		ui.Row().Style(s.Gap(8)).Children(func() {
			ui.Icon(icInfo).Style(s.FontSize(14), s.TextColor(pal().muted))
			muted(L.RemoveNote(), fontSmall)
		})
	})
}

// accountHead is what an account's header shows.
type accountHead struct {
	acc            syncd.Account
	approved       int
	signIn, live   bool
	renewing, busy string
}

// accountSection is an account's header and its folders' rows.
func (a *App) accountSection(id string) {
	p := pal()
	card().Key("acc-"+id).Style(s.Width(s.Fill), s.Overflow(s.Clip)).Children(func() {
		a.region(func() any {
			sn := a.snap
			acc, _ := sn.Account(id)
			h := accountHead{acc: acc, signIn: needsSignIn(sn, acc), live: sn.Daemon.Connected, busy: a.busyKey("login-"+id, "login-cancel-"+id, "acc-rm-"+id)}
			for _, e := range sn.Endpoints {
				if e.AccountID == id && e.Approved && e.Verified == syncd.VerifyVerified {
					h.approved++
				}
			}
			if l, ok := a.renewing[id]; ok {
				h.renewing = l.ID + "\x00" + l.LoginURL
			}
			return h
		}, func() { a.accountHeader(id) })
		ui.Box().Style(folderTracks, s.Width(s.Fill), s.Padding(8, 16), s.GapX(12), s.BorderWidth(0, 0, 1, 0), s.BorderColor(p.hover)).Children(func() {
			for _, h := range []string{L.ColFolder(), L.ColPaths(), L.ColStatus(), ""} {
				muted(h, fontSmall).Style(s.FontWeight(600))
			}
		})
		a.each(func() []string {
			var ids []string
			for _, f := range a.snap.Folders {
				if f.AccountID == id {
					ids = append(ids, f.ID)
				}
			}
			return ids
		}, a.folderRow)
		show(a, func() bool {
			return stateKnown(a.snap) && !slices.ContainsFunc(a.snap.Folders, func(f syncd.Folder) bool { return f.AccountID == id })
		}, func(none bool) {
			if none {
				ui.Box().Style(s.Padding(14, 16)).Children(func() { muted(L.NoFolders(), 13) })
			}
		})
	})
}

// accountHeader is an account's name, its sign-in, and its buttons.
func (a *App) accountHeader(id string) {
	p := pal()
	sn := a.snap
	acc, _ := sn.Account(id)
	approved := 0
	for _, e := range sn.Endpoints {
		if e.AccountID == id && e.Approved && e.Verified == syncd.VerifyVerified {
			approved++
		}
	}
	signIn := needsSignIn(sn, acc)
	live := sn.Daemon.Connected
	ui.Row().Style(s.Width(s.Fill), s.Gap(12), s.Padding(14, 16), s.Background(p.subtle), s.BorderWidth(0, 0, 1, 0), s.BorderColor(p.border)).Children(func() {
		avatar(acc, 36)
		ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
			ui.Text(accountName(acc)).Style(s.FontSize(fontSection), s.FontWeight(600)).Level(2)
			if !signIn {
				muted(L.AccountSignedIn(approved), fontSmall)
			} else {
				state, _ := authWords(acc)
				ui.Text(state).Style(s.FontSize(fontSmall), s.FontWeight(600), s.TextColor(p.warn), s.Wrap(true))
			}
		})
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

// folderLine is what a folder's row shows beyond the folder itself.
type folderLine struct {
	f                                       syncd.Folder
	first, live, paused, busy               bool
	modeShown, onDemandOK, closable, hollow bool
	minor                                   int
	note, word, detail                      string
	col                                     s.Color
}

// folderRow is a folder: where it syncs, its state, and its buttons.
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
		rule := s.Of()
		if !l.first {
			rule = s.Of(s.BorderWidth(1, 0, 0, 0), s.BorderColor(p.hover))
		}
		ui.Column().Key("fr-"+id).Style(s.Width(s.Fill), s.Padding(12, 16), s.Gap(8), rule).Children(func() {
			a.folderGrid(l)
			if l.note == "" {
				return
			}
			ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Icon(icInfo).Style(s.FontSize(14), s.TextColor(p.muted))
				muted(l.note, fontSmall).Style(s.Wrap(true), s.Grow(1), s.MinWidth(0))
				if !l.closable {
					return
				}
				ui.ButtonBase().Key("fr-note-close-"+f.ID).Label(L.ActionDismiss()).Tooltip(L.ActionDismiss()).
					Style(s.Width(28), s.Height(28), s.Radius(radiusCtl), s.Align(s.Center), s.Justify(s.Center), s.Hover(s.Background(p.hover))).
					Children(func() { ui.Icon(icClose).Style(s.FontSize(14)) }).
					OnClick(a.act(func() { a.closeConversionNote(f.ID) }))
			})
		})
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

// folderGrid is a folder row's columns: name and mode, paths, state, and
// buttons.
func (a *App) folderGrid(l folderLine) {
	p := pal()
	f := l.f
	word, col, hollow, detail := l.word, l.col, l.hollow, l.detail
	ui.Box().Style(folderTracks, s.Width(s.Fill), s.GapX(12), s.Align(s.Center)).Children(func() {
		ui.Column().Style(s.Gap(2), s.MinWidth(0)).Children(func() {
			ui.Text(f.Name).Style(s.FontWeight(600), s.Ellipsis("…"), s.MaxLines(1))
			if l.modeShown {
				muted(modeWord(f), fontSmall).Style(s.Ellipsis("…"), s.MaxLines(1))
			}
		})
		muted(f.LocalPath+"  ⇄  "+f.RemotePath, 13).Style(s.Ellipsis("…"), s.MaxLines(1))
		ui.Column().Style(s.Gap(2)).Children(func() {
			ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
				if folderActive(f) {
					ui.Spinner().Label(word).Style(s.FontSize(12), s.TextColor(col))
				} else {
					dot(col, hollow)
				}
				ui.Text(word).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(col))
			})
			if detail != "" {
				muted(detail, fontSmall).Style(s.Wrap(true))
			}
			if folderActive(f) {
				ui.ProgressBar(-1).Style(s.Width(s.Fill), s.Height(3), s.Margin(4, 0, 0, 0))
			}
		})
		ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
			busy := l.busy
			button("fr-open-"+f.ID, L.ActionOpen(), nil).OnClick(func() { a.openPath(f.LocalPath) })
			switch {
			case f.State == syncd.FolderNeedsReview:
				filled("fr-review-"+f.ID, L.ActionReview(), nil, p.warn, p.onWarn).OnClick(a.act(func() { a.page = pageActivity }))
			case f.UserPaused:
				button("fr-resume-"+f.ID, L.ActionResume(), nil).Disabled(busy).OnClick(a.act(func() {
					a.do("f-"+f.ID, func() error { return a.client.ResumeFolder(f.ID) }, nil)
				}))
			case f.State != syncd.FolderWaitingSignIn:
				button("fr-pause-"+f.ID, L.ActionPause(), nil).Disabled(busy).OnClick(a.act(func() {
					a.do("f-"+f.ID, func() error { return a.client.PauseFolder(f.ID) }, nil)
				}))
			}
			button("fr-more-"+f.ID, "", icMore).Label(L.ActionMore()).Tooltip(L.ActionMore()).PopoverMenuButton(func(m *ui.Menu) {
				canCheck := !f.UserPaused && !l.paused && f.State != syncd.FolderNeedsReview && f.State != syncd.FolderWaitingSignIn
				m.Item(L.ActionCheckNow()).Disabled(busy || !canCheck).OnClick(a.act(func() {
					a.do("f-"+f.ID, func() error { return a.client.SyncNow(f.ID) }, nil)
				}))
				a.availabilityItems(m, l)
				m.Separator()
				m.Item(L.MenuStopFolder(f.Name)).Danger().Disabled(busy).OnClick(a.act(func() {
					a.ask(L.ConfirmStopFolderTitle(f.Name), L.ConfirmStopFolderBody(), L.ConfirmStopFolder(), func() {
						a.do("f-"+f.ID, func() error { return a.client.RemoveFolder(f.ID) }, nil)
					})
				}))
			})
		})
	})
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
					a.ask(L.ConfirmFreeUpTitle(f.Name), L.ConfirmFreeUpBody(), L.AvailOnlineOnly(), func() { set(o.v) })
				default:
					set(o.v)
				}
			}))
		}
	case l.onDemandOK && f.Conversion != syncd.ConversionPending:
		m.Separator()
		m.Item(L.MenuUseOnDemand()).Subtitle(L.AvailOnDemandHint()).Disabled(l.busy).OnClick(a.act(func() {
			a.ask(L.ConfirmUseOnDemandTitle(f.Name), L.ConfirmUseOnDemandBody(), L.MenuUseOnDemand(), func() { set(syncd.AvailabilityOnDemand) })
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
			ui.AlertButton{Label: q.confirm, OnClick: a.act(func() {
				if then := a.confirm.then; then != nil {
					a.confirm.then = nil
					then()
				}
			})})
	})
}
