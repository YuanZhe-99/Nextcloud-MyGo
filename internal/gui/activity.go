package gui

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YuanZhe-99/Nextcloud-MyGo/internal/syncd"
	L "github.com/YuanZhe-99/Nextcloud-MyGo/locales"
)

// The Activity page's filters.
const (
	filterAll = iota
	filterAttention
	filterFiles
	filterNetwork
)

// reviews are every deletion review, one per folder that waits: several
// accounts can each have one.
func reviews(sn syncd.Snapshot) []syncd.Decision {
	var out []syncd.Decision
	for _, d := range sn.Decisions {
		if d.Kind == syncd.DecisionBulkDeletions {
			out = append(out, d)
		}
	}
	return out
}

// openReview reveals the requested folder even after a history-only filter was used.
func (a *App) openReview(folderID string) {
	a.filter.Set(filterAttention)
	a.reviewFolder = folderID
	a.page = pageActivity
}

// folderScope distinguishes folders with the same name on different accounts.
func folderScope(sn syncd.Snapshot, f syncd.Folder) string {
	if acc, ok := sn.Account(f.AccountID); ok {
		return accountName(acc) + " · " + f.Name
	}
	return f.Name
}

// activityPage is the deletion reviews, what else needs the user, what
// moves now, and the recent history by day (design/Activity.html).
func (a *App) activityPage() {
	a.region(func() any { return waitingCount(a.snap) }, func() {
		waiting := waitingCount(a.snap)
		a.paneHeader(paneHead{
			lead: headIcon(icClock), title: L.NavActivity(), sub: L.ActivitySub(),
			actions: func() {
				ui.Segmented(a.filter, L.FilterAll(), L.FilterAttention(waiting), L.FilterFiles(), L.FilterNetwork()).Key("act-filter").Label(L.NavActivity())
			},
		})
	})
	a.banners()
	pageBody("act-body", func() {
		a.region(func() any {
			f := a.filter.Get()
			return fmt.Sprint(f == filterAll || f == filterAttention, waitingCount(a.snap), stateKnown(a.snap))
		}, func() {
			f := a.filter.Peek()
			if f != filterAll && f != filterAttention {
				return
			}
			sn := a.snap
			switch n := waitingCount(sn); {
			case n > 0:
				sectionTitle(L.NeedsAttention(), strconv.Itoa(n))
			case stateKnown(sn):
				muted(L.NothingNeedsYou(), fontBody)
			}
		})
		ui.Column().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
			a.each(func() []string {
				f := a.filter.Get()
				if f != filterAll && f != filterAttention {
					return nil
				}
				var ids []string
				for _, d := range reviews(a.snap) {
					if d.FolderID == a.reviewFolder {
						ids = append([]string{d.ID}, ids...)
					} else {
						ids = append(ids, d.ID)
					}
				}
				return ids
			}, a.reviewCard)
		})
		a.attentionSection()
		a.happeningNow()
		a.recentList()
	})
}

// attentionSection is what else needs the user beside the reviews, while
// the filter shows it.
func (a *App) attentionSection() {
	ui.DynamicOn(func() any {
		a.rev.Get()
		f := a.filter.Get()
		if f != filterAll && f != filterAttention {
			return nil
		}
		return a.attentionKey()
	}, func(k any) {
		if k == nil || waitingCount(a.snap) == len(reviews(a.snap)) {
			return
		}
		ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() { a.attentionItems("act") })
	})
}

// review is what a deletion review's card shows.
type review struct {
	d            syncd.Decision
	folder, path string
	busy         bool
}

// reviewCard is a deletion proposal: how many files, which way each
// deletion would go, what it covers when SyncD names it, and the answers:
// Decide later, the safe one, first; allowing asks a second time
// (PLAN.md §11.3, §17 item 6).
func (a *App) reviewCard(id string) {
	model := func() (review, bool) {
		sn := a.snap
		for _, d := range sn.Decisions {
			if d.ID == id {
				f, _ := sn.Folder(d.FolderID)

				return review{d: d, folder: folderScope(sn, f), path: f.LocalPath, busy: a.busy["d-"+id] || !sn.Daemon.Connected}, true
			}
		}
		return review{}, false
	}
	a.region(func() any {
		r, _ := model()
		return fmt.Sprint(r)
	}, func() {
		if r, ok := model(); ok {
			a.reviewView(r)
		}
	})
}

// reviewView shows a review: the proposal, the counts by direction, what
// would be deleted as a list, and the answers.
func (a *App) reviewView(r review) {
	p := pal()
	d := r.d
	ui.Column().Key("review-"+d.ID).Style(s.Width(s.Fill), s.Background(p.pane), s.BorderWidth(1), s.BorderColor(p.warnBorder), s.Radius(radiusCard), s.Padding(16), s.Gap(10), s.MinWidth(0)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(14), s.Align(s.Start)).Children(func() {
			roundTile(icShieldWarn, 36, p.warnBg, p.warn, s.Color{})
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				ui.Text(L.ProtectionLabel(r.folder)).Style(s.FontSize(fontSmall), s.FontWeight(s.Bold), s.TextColor(p.warn), s.Wrap(true))
				ui.Text(L.ReviewTitle(d.Count)).Style(s.FontSize(fontSection), s.FontWeight(s.Bold)).Level(2)
				muted(L.ReviewBody(r.folder), 13).Style(s.Wrap(true))
			})
		})
		if !d.Expires.IsZero() {
			muted(L.ReviewExpires(d.Expires.Local().Format("15:04")), fontSmall).Style(s.Wrap(true))
		}
		// Keep the same account, folder and directional counts in the final confirmation.
		var directions []string
		direction := func(key string, icon *ui.SVG, detail string) {
			directions = append(directions, detail)
			ui.Row().Key(key).Style(s.Width(s.Fill), s.Gap(10), s.Padding(8, 12), s.Align(s.Center), s.Radius(radiusCtl), s.Background(p.warnBg)).Children(func() {
				ui.Icon(icon).Style(s.Size(16), s.NoShrink(true), s.TextColor(p.warn))
				ui.Text(detail).Style(s.Grow(1), s.MinWidth(0), s.Wrap(true), s.FontWeight(600), s.TextColor(p.warn))
			})
		}
		if d.RemoteDeletes > 0 {
			direction("rv-remote", icCloud, L.ReviewWouldDeleteServer(d.RemoteDeletes))
		}
		if d.LocalDeletes > 0 {
			direction("rv-local", icMonitor, L.ReviewWouldDeletePC(d.LocalDeletes))
		}
		if len(d.Groups) > 0 {
			ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
				muted(L.ReviewWhat(), fontSmall).Style(s.FontWeight(s.Bold))
				ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(160)).Children(func() {
					listBox().Children(func() {
						for i, g := range d.Groups {
							ui.Row().Style(s.Width(s.Fill), s.Gap(12), s.Padding(10, 14), s.Align(s.Center), listRule(i == 0)).Children(func() {
								// SyncD names a group by a representative path and counts
								// its files; a size only when it sends one (1.9 does not).
								icon, name, what := icFolder, g.Name, L.ReviewFiles(g.Files)
								if g.Bytes > 0 {
									what = L.ReviewGroup(g.Files, size(g.Bytes))
								}
								if g.Loose {
									icon, name, what = icFile, L.ReviewLoose(g.Files, g.Name), ""
									if g.Bytes > 0 {
										what = size(g.Bytes)
									}
								}
								tile(icon, 28, p.tileBg, p.muted)
								ui.Text(name).Style(s.Grow(1), s.MinWidth(0), s.Wrap(true))
								if what != "" {
									muted(what, fontSmall).Style(s.NoShrink(true), s.FontFeatures("tnum"))
								}
							})
						}
					})
				})
			})
		}
		muted(L.ReviewKeep(), 13).Style(s.Wrap(true))
		ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Wrap(true), s.Align(s.Center)).Children(func() {
			primary("rv-later-"+d.ID, L.ActionDecideLater(), nil).Disabled(r.busy).OnClick(a.act(func() {
				a.answer(d, syncd.ActionLater, "")
				a.page = pageOverview
			}))
			button("rv-open-"+d.ID, L.ActionOpenFolder(), icFolderOpen).OnClick(func() { a.openPath(r.path) })
		})
		ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center), s.Wrap(true), s.Justify(s.End), s.BorderWidth(1, 0, 0, 0), s.BorderColor(p.border), s.Padding(10, 0, 0, 0)).Children(func() {
			muted(L.AllowAsksAgain(), fontSmall)
			dangerButton("rv-delete-"+d.ID, L.ActionAllowDeletions(d.Count), icTrash).Disabled(r.busy).OnClick(a.act(func() {
				a.ask(L.ConfirmDeleteTitle(d.Count), L.ConfirmDeleteBody(r.folder)+"\n"+strings.Join(directions, "\n"), L.ConfirmDelete(), func() {
					a.answer(d, syncd.ActionApproveDeletion, L.ToastAllowed())
				})
			}))
		})
	})
}

// answer resolves a decision once, bound to the proposal shown (its
// digest), and says what happened; accepted is not propagated: the
// folder's state shows the outcome.
func (a *App) answer(d syncd.Decision, act syncd.Action, done string) {
	a.do("d-"+d.ID, func() error { return a.client.ResolveDecision(d.ID, d.Digest, act) }, func(err error) {
		if err != nil {
			a.setToast(errText(err))
			return
		}
		if done != "" {
			a.setToast(done)
		}
	})
}

// recentRow is one entry of the recent history, in words.
type recentRow struct {
	icon                   *ui.SVG
	tone                   int // 0 neutral, 1 accent, 2 success, 3 warning
	title, detail, day, at string
	wrap                   bool
}

// recentRows is the recent history the filter shows, at most 30 entries,
// each with its day (Today, Yesterday or a date) and its time, on the local
// clock: SyncD reports times in UTC.
func (a *App) recentRows(filter int) []recentRow {
	sn := a.snap
	now := time.Now()
	var rows []recentRow
	for _, e := range sn.Activity {
		isNet := e.Kind == syncd.ActSwitched || e.Kind == syncd.ActSwitchFailed
		if (filter == filterFiles && isNet) || (filter == filterNetwork && !isNet) {
			continue
		}
		if len(rows) == 30 {
			break
		}
		f, _ := sn.Folder(e.FolderID)
		r := recentRow{icon: icUp, tone: 1, detail: f.Name, day: dayName(e.At, now), at: e.At.In(now.Location()).Format("15:04")}
		switch e.Kind {
		case syncd.ActUploaded:
			r.title = L.ActUploaded(e.Name)
			if e.Name == "" {
				r.title = L.ActUploadedN(e.Count)
			}
		case syncd.ActDownloaded:
			r.icon, r.tone, r.title = icDown, 2, L.ActDownloaded(e.Name)
			if e.Name == "" {
				r.title = L.ActDownloadedN(e.Count)
			}
		case syncd.ActDeleted:
			r.icon, r.tone, r.title, r.detail = icTrash, 0, L.ActDeleted(e.Name), L.ActDeletedDetail(f.Name)
			if e.Name == "" {
				r.title = L.ActDeletedN(e.Count)
			}
		case syncd.ActDeletedLocal:
			r.icon, r.tone, r.title, r.detail = icTrash, 0, L.ActDeletedLocalN(e.Count), L.ActDeletedLocalDetail(f.Name)
		case syncd.ActRenamedRemote:
			r.icon, r.tone, r.title, r.detail = icPencil, 0, L.ActRenamedRemoteN(e.Count), L.ActRenamedRemoteDetail(f.Name)
		case syncd.ActRenamedLocal:
			r.icon, r.tone, r.title, r.detail = icPencil, 0, L.ActRenamedLocalN(e.Count), L.ActRenamedLocalDetail(f.Name)
		case syncd.ActSwitched:
			r.icon, r.tone, r.title, r.detail = icSwitch, 0, L.ActSwitched(e.Name), ""
		case syncd.ActSwitchFailed:
			// The reason is the point of the entry; it is never cut off.
			r.icon, r.tone, r.title, r.detail, r.wrap = icWarn, 3, switchFailed(sn, e), "", true
		}
		rows = append(rows, r)
	}
	return rows
}

// dayName is the day a list's entries group under: Today, Yesterday, or
// the date, on now's clock.
func dayName(t, now time.Time) string {
	if c := clock(t, now); len(c) == 5 && c[2] == ':' {
		return L.Today()
	} else {
		return c
	}
}

// recentList is the recent history, filtered, by day, unless the filter
// shows only what needs the user.
func (a *App) recentList() {
	p := pal()
	type recent struct {
		shown, known bool
		rows         string
	}
	ui.DynamicOn(func() recent {
		a.rev.Get()
		f := a.filter.Get()
		return recent{shown: f != filterAttention, known: stateKnown(a.snap), rows: fmt.Sprint(a.recentRows(f))}
	}, func(r recent) {
		if !r.shown {
			return
		}
		rows := a.recentRows(a.filter.Peek())
		if len(rows) == 0 {
			if r.known {
				sectionTitle(L.Recent())
				muted(L.NothingYet(), 13)
			}
			return
		}
		for start := 0; start < len(rows); {
			end := start + 1
			for end < len(rows) && rows[end].day == rows[start].day {
				end++
			}
			day := rows[start:end]
			ui.Text(day[0].day).Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(p.muted), s.Margin(6, 4, -6, 4))
			listBox().Key("act-day-" + strconv.Itoa(start)).Children(func() {
				for i, e := range day {
					ui.Row().Style(s.Width(s.Fill), s.Gap(12), s.Padding(10, 16), s.Align(s.Center), listRule(i == 0)).Children(func() {
						muted(e.at, fontSmall).Style(s.Width(44), s.NoShrink(true), s.FontFeatures("tnum"))
						bg, fg := p.tileBg, p.muted
						switch e.tone {
						case 1:
							bg, fg = p.tint, p.accentText
						case 2:
							bg, fg = p.successBg, p.success
						case 3:
							bg, fg = p.warnBg, p.warn
						}
						tile(e.icon, 28, bg, fg)
						if e.wrap {
							ui.Text(e.title).Style(s.Wrap(true), s.Grow(1), s.MinWidth(0))
						} else {
							ui.Text(e.title).Style(s.Ellipsis("…"), s.MaxLines(1), s.Grow(1), s.MinWidth(0))
						}
						if e.detail != "" {
							pill(e.detail, p.tileBg, p.muted)
						}
					})
				}
			})
			start = end
		}
	})
}

// liveFolder is a folder syncing, hydrating or queued now, in words.
type liveFolder struct {
	id, name, word, detail string
	col                    s.Color
	hollow, active         bool
}

// happeningNow shows folders that are actively syncing, hydrating on demand,
// or queued right now, above the completed recent history.
func (a *App) happeningNow() {
	ui.DynamicOn(func() string {
		a.rev.Get()
		f := a.filter.Get()
		if f != filterAll && f != filterFiles {
			return ""
		}
		return fmt.Sprint(a.liveFolders())
	}, func(k string) {
		live := a.liveFolders()
		if k == "" || len(live) == 0 {
			return
		}
		p := pal()
		sectionTitle(L.HappeningNow())
		listBox().Children(func() {
			for i, f := range live {
				ui.Row().Key("act-live-"+f.id).Style(s.Width(s.Fill), s.Gap(12), s.Padding(12, 16), s.Align(s.Center), listRule(i == 0)).Children(func() {
					roundTile(icFolder, 36, p.tint, p.accentText, s.Color{})
					ui.Text(f.name).Style(s.FontWeight(s.Bold), s.Grow(1), s.MinWidth(0), s.Ellipsis("…"), s.MaxLines(1))
					stateChip(f.word, f.detail, f.col, f.hollow, f.active)
				})
			}
		})
	})
}

// liveFolders are the folders happeningNow shows.
func (a *App) liveFolders() []liveFolder {
	sn := a.snap
	if !sn.Daemon.Connected {
		return nil
	}
	var live []liveFolder
	for _, f := range sn.Folders {
		if folderActive(f) || (f.Queued && f.State == syncd.FolderUpToDate) {
			word, col, hollow := folderWord(f, sn, pal())
			live = append(live, liveFolder{id: f.ID, name: f.Name, word: word, detail: folderDetail(f, sn), col: col, hollow: hollow, active: folderActive(f)})
		}
	}
	return live
}
