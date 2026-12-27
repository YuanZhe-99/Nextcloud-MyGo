package gui

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YuanZhe-99/MyGo-UI/forms"
	"github.com/YuanZhe-99/Nextcloud-MyGo/internal/syncd"
	L "github.com/YuanZhe-99/Nextcloud-MyGo/locales"
)

// networkTab is an account's addresses with their two trust steps, and
// beside each other why the one in use was chosen and the recent switches
// (design/AccountNetwork.html). The choice of address and Add an address
// sit on the tabs' row (accountTabs).
func (a *App) networkTab(id string) {
	p := pal()
	show(a, func() bool { return !a.snap.Daemon.Capabilities["endpointAutoSwitch"] && a.snap.Daemon.Connected }, func(note bool) {
		if note {
			notice(false, icInfo, p.subtle, p.border, p.muted, L.AutoUnavailable(), "", nil)
		}
	})
	show(a, func() string {
		e, n, ok := activeEndpoint(a.snap, id)
		if !ok || !a.snap.Daemon.Connected {
			return ""
		}
		line := e.Name + " · " + e.URL
		if at, reason := lastSwitch(a.snap, n); !at.IsZero() {
			line += "\n" + L.SwitchedAgo(ago(at, time.Now()), reasonSentence(reason))
		}
		return line
	}, func(line string) {
		if line != "" {
			notice(false, icGlobe, p.subtle, p.border, p.muted, L.TileAddress(), line, nil)
		}
	})
	listBox().Key("net-list").Children(func() {
		a.each(func() []string {
			var ids []string
			for _, e := range sortedEndpoints(a.snap, id) {
				ids = append(ids, e.ID)
			}
			return ids
		}, a.endpointCard)
	})
	ui.Box().Style(s.Columns(s.Tracks(s.Fr(1), s.Fr(1))), s.Gap(12), s.Width(s.Fill), s.Align(s.Start)).Children(func() {
		a.whyCard()
		a.switchList()
	})
}

// mainEndpoint is the ID of an account's main address, or "".
func mainEndpoint(sn syncd.Snapshot, accountID string) string {
	for _, e := range sn.Endpoints {
		if e.AccountID == accountID && e.Main {
			return e.ID
		}
	}
	return ""
}

// requestPolicy asks SyncD for a policy; accepted is not done: the
// address changes at a safe point, shown as pending meanwhile.
func (a *App) requestPolicy(accountID string, pol syncd.Policy, fixed string) {
	a.do("policy", func() error {
		_, err := a.client.RequestPolicy(accountID, pol, fixed)
		return err
	}, nil)
}

// requestSwitch asks SyncD to switch to endpointID at the next safe point
// without changing an automatic policy to fixed.
func (a *App) requestSwitch(e syncd.Endpoint) {
	a.setToast(L.ToastSwitchRequested(e.Name))
	a.do("policy", func() error {
		_, err := a.client.RequestSwitch(e.AccountID, e.ID)
		return err
	}, nil)
}

// verifyEndpoint asks SyncD to verify an address again now (TLS, server
// identity and every folder's root); SyncD also retries approved
// addresses itself, so nothing here repeats it. The outcome shows in the
// snapshot: a failed answer to this request is said only while the
// snapshot does not already show the address verified, so an old
// receipt never contradicts a newer state.
func (a *App) verifyEndpoint(e syncd.Endpoint) {
	a.setToast(L.ToastVerifyingAddress(e.Name))
	a.do("ep-"+e.ID, func() error { return a.client.VerifyEndpoint(e.ID) }, func(err error) {
		now, ok := a.snap.Endpoint(e.ID)
		switch {
		case err == nil, ok && now.Verified == syncd.VerifyVerified && !now.Blocked:
			a.setToast(L.ToastAddressVerified(e.Name))
		default:
			a.setToast(errText(err))
		}
	})
}

// sortedEndpoints puts the address in use first, then the main one, then
// the others, and those blocked for their security last.
func sortedEndpoints(sn syncd.Snapshot, accountID string) []syncd.Endpoint {
	var out []syncd.Endpoint
	for _, e := range sn.Endpoints {
		if e.AccountID == accountID {
			out = append(out, e)
		}
	}
	rank := func(e syncd.Endpoint) int {
		switch {
		case e.InUse:
			return 0
		case quarantined(e):
			return 3
		case e.Main:
			return 1
		}
		return 2
	}
	slices.SortStableFunc(out, func(x, y syncd.Endpoint) int { return cmp.Compare(rank(x), rank(y)) })
	return out
}

// endpointLine is what an address's card shows.
type endpointLine struct {
	e                                          syncd.Endpoint
	policy                                     syncd.Policy
	fixed, requested                           string
	live, fastest, busy, busyPolicy, canRename bool
}

// endpointCard is an address: its name, where it leads, its URL, the two
// trust steps, why it is blocked, and how fast it answers. A security
// block is a hard one no score overrides (INV-04); an address waiting for
// verification or a sign-in only says so, and SyncD checks it again
// itself.
func (a *App) endpointCard(id string) {
	show(a, func() endpointLine {
		sn := a.snap
		e, _ := sn.Endpoint(id)
		n, _ := sn.Network(e.AccountID)
		return endpointLine{e: e, policy: n.Policy, fixed: n.FixedEndpointID, requested: n.RequestedEndpointID, live: sn.Daemon.Connected,
			fastest: fastest(sn, e), busy: a.busy["ep-"+id], busyPolicy: a.busy["policy"], canRename: sn.Daemon.ProtocolMinor >= 12 && e.Approved}
	}, a.endpointView)
}

// endpointView shows an address's card.
func (a *App) endpointView(l endpointLine) {
	p := pal()
	e, live := l.e, l.live
	failed := quarantined(e)
	blocked := blockedWords(e)
	if failed && blocked == "" {
		blocked = L.TrustBlocked()
	}
	usable := e.Verified == syncd.VerifyVerified && e.Reachable && !e.Blocked && live
	pending := l.requested == e.ID
	first := slices.IndexFunc(sortedEndpoints(a.snap, e.AccountID), func(o syncd.Endpoint) bool { return o.ID == e.ID }) == 0
	bg, tileBg, tileFg, dotCol := p.pane, p.tileBg, p.muted, s.Color{}
	switch {
	case failed:
		bg, tileBg, tileFg = p.dangerBg, p.dangerBg, p.danger
	case e.InUse && usable:
		tileBg, tileFg, dotCol = p.successBg, p.success, p.success
	}
	icon := kindIcon(e.Kind)
	if failed {
		icon = icShieldWarn
	}
	ui.Row().Key("ep-"+e.ID).Style(s.Width(s.Fill), s.Gap(12), s.Wrap(true), s.Padding(12, 16), s.Background(bg), s.Align(s.Center), listRule(first)).Children(func() {
		roundTile(icon, 36, tileBg, tileFg, dotCol)
		ui.Column().Style(s.Grow(1), s.Basis(240), s.MinWidth(0), s.Gap(3)).Children(func() {
			ui.Row().Style(s.Gap(8), s.Wrap(true), s.Align(s.Center)).Children(func() {
				ui.Text(e.Name).Style(s.FontWeight(s.Bold))
				switch {
				case e.InUse && live:
					pill(L.EndpointInUse(), p.tint, p.accentText)
				case pending && live:
					pill(L.EndpointSwitchingTo(), p.tint, p.accentText)
				}
				if e.Main {
					pill(L.EndpointMain(), p.tileBg, p.muted)
				}
			})
			where := e.URL
			if k := kindWord(e.Kind); k != e.Name {
				where = k + " · " + e.URL
			}
			muted(where, fontSmall).Tooltip(e.URL).Style(s.Wrap(true))
			if failed {
				ui.Text(blocked).Style(s.FontSize(fontSmall), s.FontWeight(600), s.TextColor(p.danger), s.Wrap(true))
				return
			}
			ui.Row().Style(s.Gap(14), s.Wrap(true)).Children(func() {
				verified := p.success
				if !live {
					verified = p.muted
				}
				if e.Approved {
					trustStep(icCheck, L.TrustApproved(), verified)
				}
				switch {
				case e.Verified == syncd.VerifyVerified:
					trustStep(icCheck, L.TrustVerified(), verified)
				case signInRefused(e):
					trustStep(icLock, L.TrustSignIn(), p.warn)
				default:
					trustStep(icClock, L.TrustPending(), p.warn)
				}
			})
			if blocked != "" {
				muted(blocked, fontSmall).Style(s.Wrap(true))
			}
		})
		ui.Row().Style(s.Gap(8), s.Wrap(true), s.MaxWidth(s.Fill), s.MarginLeft(s.AutoMargin), s.Align(s.Center)).Children(func() {
			// How it answers: the probe's round trip once one succeeded.
			answers := func() {
				if !live {
					stateChip(L.StateUnknown(), "", p.muted, true, false)
					return
				}
				if !usable && blocked != "" {
					return // its row says why already
				}
				if !e.Reachable {
					stateChip(L.Unreachable(), "", p.muted, true, false)
					return
				}
				word := L.LatencyReachable()
				if e.LatencyMs > 0 && l.fastest {
					word = L.LatencyFastest()
				}
				detail := ""
				if e.LatencyMs > 0 {
					detail = L.LatencyMs(strconv.Itoa(e.LatencyMs))
				}
				tone := p.muted
				if usable {
					tone = p.success
				}
				stateChip(word, detail, tone, false, false)
			}
			verify := a.act(func() { a.verifyEndpoint(e) })
			switch {
			case failed:
				button("ep-verify-"+e.ID, L.ActionVerifyAgain(), nil).Disabled(l.busy || !live).OnClick(verify)
			case e.Verified != syncd.VerifyVerified:
				button("ep-verify-"+e.ID, L.ActionVerifyNow(), nil).Disabled(l.busy || !live).OnClick(verify)
			case l.policy != syncd.PolicyAuto && !e.InUse && usable && !pending:
				answers()
				button("ep-use-"+e.ID, L.ActionUseThis(), nil).Disabled(l.busyPolicy || l.requested != "").OnClick(a.act(func() {
					a.requestPolicy(e.AccountID, syncd.PolicyFixed, e.ID)
				}))
			default:
				answers()
			}
			// Every address card exposes actions in its overflow menu: switch,
			// always-use, verify again, open/copy URL, rename, and remove.
			button("ep-more-"+e.ID, "", icMore).Label(L.ActionMore()).Tooltip(L.ActionMore()).Style(s.Background(s.Transparent), s.BorderWidth(0)).PopoverMenuButton(func(m *ui.Menu) {
				switching := !usable || pending || l.busyPolicy || l.requested != "" || !live
				if !e.InUse {
					m.Item(L.MenuSwitchAddress()).Disabled(switching).OnClick(a.act(func() {
						if l.policy == syncd.PolicyAuto {
							a.requestSwitch(e)
						} else {
							a.requestPolicy(e.AccountID, syncd.PolicyFixed, e.ID)
						}
					}))
				}
				if l.policy == syncd.PolicyAuto || l.fixed != e.ID {
					m.Item(L.MenuAlwaysUseAddress()).Disabled(switching).OnClick(a.act(func() {
						a.requestPolicy(e.AccountID, syncd.PolicyFixed, e.ID)
					}))
				}
				m.Item(L.MenuVerifyAgain()).Disabled(l.busy || !live).OnClick(verify)
				m.Separator()
				m.Item(L.MenuOpenInBrowser()).OnClick(func() { a.openBrowser(e.URL) })
				m.Item(L.MenuCopyAddress()).OnClick(a.act(func() {
					a.copyText(e.URL)
					a.setToast(L.ToastAddressCopied())
				}))
				if l.canRename {
					m.Item(L.MenuRenameAddress()).Disabled(l.busy || !live).OnClick(a.act(func() { a.openRename(e) }))
				}
				if !e.Main {
					m.Separator()
					removeItem := m.Item(L.MenuRemoveAddress()).Danger().Disabled(l.busy || !live || e.InUse || pending)
					if e.InUse || pending {
						removeItem.Tooltip(L.RemoveInUseTip())
					}
					removeItem.OnClick(a.act(func() {
						acc, _ := a.snap.Account(e.AccountID)
						a.ask(L.ConfirmRemoveAddressTitle(e.Name), accountName(acc)+"\n"+e.URL+"\n"+L.ConfirmRemoveAddressBody(), L.ActionRemove(), func() {
							a.do("ep-"+e.ID, func() error { return a.client.RemoveEndpoint(e.ID) }, nil)
						})
					}))
				}
			})
		})
	})
}

// fastest tells whether e answers fastest of its account's reachable,
// trusted addresses whose answer time is known.
func fastest(sn syncd.Snapshot, e syncd.Endpoint) bool {
	for _, o := range sn.Endpoints {
		if o.AccountID == e.AccountID && o.Reachable && !o.Blocked && o.Verified == syncd.VerifyVerified && o.LatencyMs > 0 && o.LatencyMs < e.LatencyMs {
			return false
		}
	}
	return true
}

// trustStep is one of an address's trust steps.
func trustStep(icon *ui.SVG, word string, col s.Color) {
	ui.Row().Style(s.Gap(4)).Children(func() {
		ui.Icon(icon).Style(s.FontSize(12), s.TextColor(col))
		ui.Text(word).Style(s.FontSize(fontSmall), s.FontWeight(600), s.TextColor(col))
	})
}

// whyLine is one of the reasons for the address in use, in words.
type whyLine struct {
	words string
	quiet bool
}

// why is what the card of why the address in use was chosen shows.
type why struct {
	shown, switching bool
	name             string
	lines            string
}

// whyLines are SyncD's reasons for the address in use, in words, or what
// the snapshot itself shows (the address verified, chosen by the user),
// never a guess.
func (a *App) whyLines() []whyLine {
	sn := a.snap
	n, _ := sn.Network(a.account)
	e, ok := sn.Endpoint(n.ActiveID)
	if !ok {
		return nil
	}
	reasons := n.Why
	if len(reasons) == 0 {
		if e.Verified == syncd.VerifyVerified {
			reasons = append(reasons, syncd.ReasonVerified)
		}
		if n.Policy == syncd.PolicyFixed && !e.Main {
			reasons = append(reasons, syncd.ReasonUserChoice)
		}
	}
	var out []whyLine
	for _, r := range reasons {
		if words := whyWords(sn, e, n, r); words != "" {
			out = append(out, whyLine{words, r == syncd.ReasonUnreachable || r == syncd.ReasonPostponed})
		}
	}
	return out
}

// whyCard explains the service's reported reasons for choosing the active address.
func (a *App) whyCard() {
	p := pal()
	show(a, func() why {
		sn := a.snap
		n, _ := sn.Network(a.account)
		e, ok := sn.Endpoint(n.ActiveID)
		if !ok || !sn.Daemon.Connected {
			return why{}
		}
		w := why{shown: true, switching: n.Switching || n.RequestedEndpointID != "", name: e.Name, lines: fmt.Sprint(a.whyLines())}
		return w
	}, func(w why) {
		if !w.shown {
			return
		}
		card().Style(s.Gap(10), s.Padding(16)).Children(func() {
			ui.Text(L.WhyTitle(w.name)).Style(s.FontWeight(s.Bold)).Level(2)
			if w.switching {
				ui.Text(L.Switching()).Style(s.FontSize(13), s.TextColor(p.accentText), s.Wrap(true))
			}
			for _, r := range a.whyLines() {
				icon, col := icShieldOK, p.success
				if r.quiet {
					icon, col = icInfo, p.muted
				}
				ui.Row().Style(s.Gap(10), s.Align(s.Start)).Children(func() {
					ui.Icon(icon).Style(s.Width(16), s.Height(16), s.TextColor(col))
					ui.Text(r.words).Style(s.Wrap(true), s.Grow(1), s.MinWidth(0))
				})
			}
			ui.Box().Style(s.Width(s.Fill), s.Padding(9, 12), s.Radius(radiusCtl), s.Background(p.tileBg)).Children(func() {
				muted(L.WhyNote(), 13).Style(s.Wrap(true))
			})
		})
	})
}

// whyWords is one of SyncD's reasons for the address in use, in words, or
// "" for one with nothing to add. SyncD sends no speedup factor (1.9): a
// faster address says its answer time beside the main one's when both
// are known.
func whyWords(sn syncd.Snapshot, e syncd.Endpoint, n syncd.Network, r syncd.Reason) string {
	switch r {
	case syncd.ReasonVerified:
		if e.Main {
			return L.WhyMain()
		}
		return L.WhyVerified()
	case syncd.ReasonFaster:
		if n.Speedup >= 2 {
			return L.WhyFaster(n.Speedup)
		}
		if m, ok := sn.Endpoint(mainEndpoint(sn, e.AccountID)); ok && !e.Main && e.LatencyMs > 0 && m.LatencyMs > e.LatencyMs {
			return L.WhyFasterMs(strconv.Itoa(e.LatencyMs), strconv.Itoa(m.LatencyMs))
		}
		return L.WhyFasterPlain()
	case syncd.ReasonStable:
		return L.WhyStable()
	case syncd.ReasonUserChoice:
		return L.WhyUser()
	case syncd.ReasonJoinedNetwork:
		return L.WhyJoined()
	case syncd.ReasonUnreachable:
		return L.WhyUnreachable()
	case syncd.ReasonPostponed:
		if n.Switching || n.RequestedEndpointID != "" {
			return "" // the pending switch says it already
		}
		return L.WhyPostponed()
	}
	return ""
}

// switchEntry is one entry of the recent switches, in words.
type switchEntry struct {
	at          time.Time
	title, body string
}

// switchEntries is the account's recent switches, with the switches it asked
// for that did not happen (switchFailed activity), newest first.
func switchEntries(sn syncd.Snapshot, accountID string) []switchEntry {
	name := func(id string) string {
		e, _ := sn.Endpoint(id)
		return e.Name
	}
	var list []switchEntry
	for _, sw := range sn.Switches {
		if sw.AccountID != accountID {
			continue
		}
		r := switchEntry{at: sw.At, title: name(sw.FromID) + " → " + name(sw.ToID)}
		switch sw.Reason {
		case syncd.ReasonJoinedNetwork:
			r.body = L.SwitchJoined()
		case syncd.ReasonUnreachable:
			r.body = L.SwitchUnreachable()
		case syncd.ReasonUserChoice:
			r.body = L.SwitchUser()
		case syncd.ReasonFaster:
			r.body = L.SwitchFaster()
		case syncd.ReasonPostponed:
			r.title, r.body = L.SwitchPostponedTitle(int(sw.Postponed/time.Minute)), L.SwitchPostponedBody()
		}
		list = append(list, r)
	}
	for _, e := range sn.Activity {
		if e.Kind == syncd.ActSwitchFailed && e.AccountID == accountID {
			list = append(list, switchEntry{at: e.At, title: switchFailed(sn, e)})
		}
	}
	slices.SortStableFunc(list, func(x, y switchEntry) int { return y.at.Compare(x.at) })
	return list
}

// switchLine is one entry of the recent switches as shown.
type switchLine struct{ at, title, body string }

// switchRows is the account's recent switches as shown, times on the local
// clock.
func (a *App) switchRows() []switchLine {
	now := time.Now()
	var rows []switchLine
	for _, sw := range switchEntries(a.snap, a.account) {
		rows = append(rows, switchLine{clock(sw.at, now), sw.title, sw.body})
	}
	return rows
}

// switchList is the account's recent switches, newest first.
func (a *App) switchList() {
	card().Style(s.Gap(10), s.Padding(16)).Children(func() {
		ui.Text(L.RecentSwitches()).Style(s.FontWeight(s.Bold)).Level(2)
		a.region(func() any { return fmt.Sprint(a.switchRows(), stateKnown(a.snap)) }, func() {
			rows := a.switchRows()
			if len(rows) == 0 {
				if stateKnown(a.snap) {
					muted(L.NoSwitches(), 13)
				}
				return
			}
			listBox().Children(func() {
				for i, sw := range rows {
					ui.Row().Style(s.Width(s.Fill), s.Gap(12), s.Padding(10, 14), s.Align(s.Start), listRule(i == 0)).Children(func() {
						muted(sw.at, fontSmall).Style(s.Width(72), s.NoShrink(true), s.FontFeatures("tnum"))
						ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
							ui.Text(sw.title).Style(s.FontSize(13), s.FontWeight(s.Bold), s.Wrap(true))
							if sw.body != "" {
								muted(sw.body, fontSmall).Style(s.Wrap(true))
							}
						})
					})
				}
			})
		})
	})
}

// addrForm is the Add an address dialog: whether it is open, the address
// typed, then what the address showed before any credential went to it.
// The fields typed in are signals the dialog's inputs edit.
type addrForm struct {
	open      bool
	accountID string
	name, url *ui.Signal[string]
	// kind is where the address leads, an index of addrKinds; it never
	// affects trust.
	kind *ui.Signal[int]
	// failed says why the address could not be looked at, or "".
	failed string
	staged *syncd.Staging
	agree  *ui.Signal[bool]
}

// newAddrForm is the Add an address dialog, closed and empty.
func newAddrForm() addrForm {
	return addrForm{name: ui.NewSignal(""), url: ui.NewSignal(""), kind: ui.NewSignal(0), agree: ui.NewSignal(false)}
}

// openAddAddress opens Add an address, empty, for the account the page
// shows.
func (a *App) openAddAddress() {
	a.addr = newAddrForm()
	a.addr.open, a.addr.accountID = true, a.account
}

// addrKinds are the kinds Add an address offers, in its order.
var addrKinds = []syncd.EndpointKind{syncd.KindInternet, syncd.KindHome, syncd.KindVPN}

// addrStep is what the Add an address dialog shows besides what is typed.
type addrStep struct {
	open            bool
	account, failed string
	staged          syncd.Staging
	isStaged        bool
}

// addrDialog adds an address in two trust steps: the user approves the
// origin after seeing its certificate, then SyncD verifies it is the same
// server (design/AddAddress.html; PLAN.md §7.3).
func (a *App) addrDialog() {
	show(a, func() addrStep {
		f := a.addr
		k := addrStep{open: f.open, account: f.accountID, failed: f.failed}
		if f.staged != nil {
			k.staged, k.isStaged = *f.staged, true
		}
		return k
	}, func(k addrStep) {
		if !k.open {
			return
		}
		f := a.addr
		acc, _ := a.snap.Account(k.account)
		open := ui.NewSignal(true)
		ui.Watch(open.Get, func(v, _ bool) {
			if !v {
				a.addr = newAddrForm()
				a.changed()
			}
		})
		sub := L.AddAddressSubtitle(accountName(acc))
		if k.isStaged {
			sub += "\n" + f.url.Peek()
		}
		formDialog(a, "addr", open, 580, L.AddAddressTitle(), sub, func() {
			step := 1
			if k.isStaged {
				step = 2
			}
			stepper(step, L.StepAddress(), L.StepApprove(), L.StepVerify())
			if !k.isStaged {
				ui.Row().Style(s.Gap(12), s.Width(s.Fill), s.Wrap(true)).Children(func() {
					ui.Column().Style(s.Grow(1), s.Basis(150), s.MinWidth(0), s.Gap(6)).Children(func() {
						ui.Text(L.FieldName()).Style(s.FontSize(13), s.FontWeight(600))
						ui.TextInput(f.name).Placeholder(L.FieldNamePlaceholder()).ReadOnly(follow(a, func() bool { return a.busy["stage"] })).Key("addr-name").Label(L.FieldName())
					})
					ui.Column().Style(s.Grow(2), s.Basis(230), s.MinWidth(0), s.Gap(6)).Children(func() {
						ui.Text(L.FieldAddress()).Style(s.FontSize(13), s.FontWeight(600))
						in := ui.TextInput(f.url).Placeholder("https://cloud.vpn.example").ReadOnly(follow(a, func() bool { return a.busy["stage"] })).Key("addr-url").Label(L.FieldAddress()).AutoFocus()
						if k.failed != "" {
							in.Error(k.failed)
						}
					})
				})
				ui.Column().Style(s.Gap(6)).Children(func() {
					ui.Text(L.FieldKind()).Style(s.FontSize(13), s.FontWeight(600))
					ui.Segmented(f.kind, kindWord(addrKinds[0]), kindWord(addrKinds[1]), kindWord(addrKinds[2])).Key("addr-kind").Label(L.FieldKind()).Disabled(follow(a, func() bool { return a.busy["stage"] })).Style(s.AlignSelf(s.Start))
				})
				muted(L.AddressChecking(), fontSmall).Style(s.Wrap(true))
			} else {
				a.approveSection(k.staged, acc)
				if k.staged.SecureTLS {
					muted(L.VerifyBody(), 13).Style(s.Wrap(true))
				}
			}
		}, func() {
			ui.Row().Style(s.Gap(10), s.Wrap(true), s.Justify(s.End), s.Width(s.Fill)).Children(func() {
				if k.isStaged {
					button("addr-edit", L.AddressEditing(), nil).Disabled(follow(a, func() bool { return a.busy["approve"] })).OnClick(a.act(func() { a.addr.staged = nil; a.addr.agree.Set(false) }))
				}
				button("addr-cancel", L.ActionCancel(), nil).Disabled(follow(a, func() bool { return a.busy["approve"] })).OnClick(func() { open.Set(false) })
				if !k.isStaged {
					show(a, func() bool { return a.busy["stage"] }, func(busy bool) {
						label := L.ActionCheckAddress()
						if busy {
							label = L.AddressBusy()
						}
						primary("addr-check", label, nil).Disabled(follow(a, func() bool {
							return !a.snap.Daemon.Connected || a.busy["stage"] || strings.TrimSpace(f.url.Get()) == ""
						})).OnClick(a.act(a.stageAddress))
					})
					return
				}
				id := k.staged.ID
				show(a, func() bool { return a.busy["approve"] }, func(busy bool) {
					label := L.ActionApproveVerify()
					if busy {
						label = L.ApprovalBusy()
					}
					primary("addr-approve", label, nil).Disabled(follow(a, func() bool {
						return !a.snap.Daemon.Connected || !f.agree.Get() || !k.staged.SecureTLS || a.busy["approve"]
					})).OnClick(a.act(func() {
						a.do("approve", func() error { _, err := a.client.ApproveEndpoint(id); return err }, func(err error) {
							if a.addr.url != f.url || a.addr.staged == nil || a.addr.staged.ID != id {
								return
							}
							if err != nil {
								a.setToast(errText(err))
								return
							}
							a.addr = newAddrForm()
							a.setToast(L.AddressAdded())
						})
					}))
				})
			})
		})
	})
}

// renameForm is the Rename dialog: whether it is open, the address, and
// its new name and kind (an index of addrKinds), signals its inputs edit;
// neither affects trust.
type renameForm struct {
	open bool
	id   string
	name *ui.Signal[string]
	kind *ui.Signal[int]
}

// newRenameForm is the Rename dialog, closed.
func newRenameForm() renameForm {
	return renameForm{name: ui.NewSignal(""), kind: ui.NewSignal(0)}
}

// openRename opens Rename for an address, with its name and kind.
func (a *App) openRename(e syncd.Endpoint) {
	a.rename = newRenameForm()
	a.rename.open, a.rename.id = true, e.ID
	a.rename.name.Set(e.Name)
	a.rename.kind.Set(max(slices.Index(addrKinds, e.Kind), 0))
}

// renameDialog renames an address and says how it is reached
// (endpoints.rename, protocol 1.12), the main address too.
func (a *App) renameDialog() {
	type renaming struct {
		open bool
		id   string
	}
	show(a, func() renaming { return renaming{a.rename.open, a.rename.id} }, func(r renaming) {
		if !r.open {
			return
		}
		f := a.rename
		open := ui.NewSignal(true)
		ui.Watch(open.Get, func(v, _ bool) {
			if !v {
				a.rename = newRenameForm()
				a.changed()
			}
		})
		e, _ := a.snap.Endpoint(r.id)
		formDialog(a, "rename", open, 460, L.RenameAddressTitle(), e.URL, func() {
			ui.Column().Style(s.Gap(6)).Children(func() {
				ui.Text(L.FieldName()).Style(s.FontSize(13), s.FontWeight(600))
				ui.TextInput(f.name).Placeholder(L.FieldNamePlaceholder()).OnSubmit(a.act(a.saveRename)).Key("rename-name").Label(L.FieldName()).AutoFocus()
			})
			ui.Column().Style(s.Gap(6)).Children(func() {
				ui.Text(L.FieldKind()).Style(s.FontSize(13), s.FontWeight(600))
				ui.Segmented(f.kind, kindWord(addrKinds[0]), kindWord(addrKinds[1]), kindWord(addrKinds[2])).Key("rename-kind").Label(L.FieldKind()).Style(s.AlignSelf(s.Start))
			})
			muted(L.RenameAddressNote(), fontSmall).Style(s.Wrap(true))
		}, func() {
			ui.Row().Style(s.Gap(10), s.Justify(s.End), s.Width(s.Fill)).Children(func() {
				button("rename-cancel", L.ActionCancel(), nil).OnClick(func() { open.Set(false) })
				primary("rename-save", L.ActionSave(), nil).Disabled(follow(a, func() bool {
					return !a.snap.Daemon.Connected || strings.TrimSpace(f.name.Get()) == "" || a.busy["ep-"+r.id]
				})).OnClick(a.act(a.saveRename))
			})
		})
	})
}

// formDialog gives the shared modal our heading, spacing and caption controls.
// Escape and × dismiss it. A click on the backdrop keeps the draft.
func formDialog(a *App, key string, open *ui.Signal[bool], width float32, title, sub string, body, footer func()) {
	p := pal()
	locked := func() bool { return key == "addr" && a.busy["approve"] }
	dismiss := func() {
		if !locked() {
			open.Set(false)
		}
	}
	forms.FormDialog(open, dismiss, func(back, panel ui.Element) {
		back.Key(key+"-back").Style(s.Background(p.scrim), s.Padding(52, 24, 24, 24))
		panel.Key(key).Label(title).Style(s.Width(width), s.MaxWidth(s.Fill), s.MaxHeight(s.Fill), s.MinHeight(0), s.Radius(radiusDlg), s.Background(p.pane), s.Shadow(sheetShadow),
			s.Padding(18, 22, 20, 22), s.Gap(16))
		ui.Row().Style(s.Width(s.Fill), s.Gap(12), s.Align(s.Start)).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				ui.Text(title).Style(s.FontSize(18), s.FontWeight(s.Bold)).Level(1)
				if sub != "" {
					muted(sub, 13).Style(s.Wrap(true))
				}
			})
			iconButton(key+"-close", prefClose, L.ActionDismiss(), false).Disabled(follow(a, locked)).OnClick(dismiss)
		})
		ui.ScrollView().Style(s.Width(s.Fill), s.MinHeight(0), s.Shrink(1), s.Gap(14), s.Padding(4)).Children(body)
		ui.Column().Style(s.Width(s.Fill), s.NoShrink(true), s.BorderWidth(1, 0, 0, 0), s.BorderColor(p.border), s.Padding(12, 0, 0, 0)).Children(footer)
	})
	a.scrimWindowButtons(key+"-win", open)
}

// saveRename sends the Rename dialog's name and kind and closes it once
// SyncD took them.
func (a *App) saveRename() {
	f := a.rename
	name := strings.TrimSpace(f.name.Peek())
	if name == "" || !a.snap.Daemon.Connected {
		return
	}
	kind := addrKinds[f.kind.Peek()]
	a.do("ep-"+f.id, func() error { return a.client.RenameEndpoint(f.id, name, kind) }, func(err error) {
		if a.rename.name != f.name {
			return
		}
		if err != nil {
			a.setToast(errText(err))
			return
		}
		a.rename = newRenameForm()
	})
}

// stageAddress asks SyncD to look at the address typed, sending no
// credential (endpoints.stage).
func (a *App) stageAddress() {
	f := a.addr
	generation := a.connectionGen
	name, url, kind := f.name.Peek(), f.url.Peek(), addrKinds[f.kind.Peek()]
	if name == "" {
		name = hostOf(url)
	}
	a.do("stage", func() error {
		st, err := a.client.StageEndpoint(f.accountID, name, url, kind)
		a.later(func() {
			if generation != a.connectionGen || a.addr.url != f.url || f.url.Peek() != url {
				return // The session, dialog or origin changed during the check.
			}
			if err != nil {
				a.addr.failed = L.AddressInvalid()
				if t := reasonText(syncd.ReasonOf(err)); t != "" {
					a.addr.failed = t
				}
				return
			}
			a.addr.failed, a.addr.staged = "", &st
			a.addr.name.Set(name)
		})
		return nil
	}, nil)
}

// approveSection is step 2: the certificate and server seen, and the
// user's explicit permission to send the sign-in there.
func (a *App) approveSection(st syncd.Staging, acc syncd.Account) {
	p := pal()
	ui.Column().Style(s.Gap(10), s.Padding(16), s.Radius(radiusCard), s.BorderWidth(1), s.BorderColor(p.border)).Children(func() {
		ui.Text(L.ApproveTitle()).Style(s.FontSize(fontSection), s.FontWeight(600))
		if !st.SecureTLS {
			ui.Text(L.ApproveInsecure()).Style(s.FontSize(13), s.TextColor(p.danger), s.Wrap(true))
		} else {
			muted(L.ApproveBody(), 13).Style(s.Wrap(true))
		}
		ui.Box().Style(s.Columns(s.Tracks(s.Fixed(130), s.Fr(1))), s.GapY(6), s.Padding(10, 12), s.Radius(radiusCtl), s.Background(p.subtle)).Children(func() {
			conn, connCol := L.CertSecure(), p.success
			if !st.SecureTLS {
				conn, connCol = L.CertInsecure(), p.danger
			}
			server := L.ServerSameVersion()
			if !st.SameVersion {
				server = L.ServerOtherVersion()
			}
			muted(L.CertConnection(), 13)
			ui.Text(conn).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(connCol))
			muted(L.CertFor(), 13)
			ui.Text(st.CertSubject).Style(s.FontSize(13))
			muted(L.CertIssuer(), 13)
			ui.Text(st.CertIssuer).Style(s.FontSize(13))
			muted(L.ServerSays(), 13)
			ui.Text(server).Style(s.FontSize(13))
		})
		if st.SecureTLS {
			ui.Checkbox(a.addr.agree, L.ApproveCheck(accountName(acc))).Key("addr-agree").Disabled(follow(a, func() bool { return a.busy["approve"] }))
		}
	})
}

// stepper shows numbered steps, those before current done.
func stepper(current int, steps ...string) {
	p := pal()
	ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		for i, label := range steps {
			n := i + 1
			if i > 0 {
				ui.Box().Style(s.Grow(1), s.Height(1), s.Background(p.border))
			}
			ui.Row().Style(s.Gap(8), s.NoShrink(true)).Children(func() {
				switch {
				case n < current:
					ui.Box().Style(s.Width(22), s.Height(22), s.Radius(11), s.Background(p.success), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						ui.Icon(icCheck).Style(s.FontSize(12), s.TextColor(p.pane))
					})
					ui.Text(label).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(p.success))
				case n == current:
					ui.Box().Style(s.Width(22), s.Height(22), s.Radius(11), s.Background(p.accent), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						ui.Text(strconv.Itoa(n)).Style(s.FontSize(fontSmall), s.TextColor(p.onAccent))
					})
					ui.Text(label).Style(s.FontSize(13), s.FontWeight(600))
				default:
					ui.Box().Style(s.Width(22), s.Height(22), s.Radius(11), s.BorderWidth(1.5), s.BorderColor(p.muted), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						ui.Text(strconv.Itoa(n)).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
					})
					muted(label, 13)
				}
			})
		}
	})
}
