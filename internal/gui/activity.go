package gui

import (
	"fmt"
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

// activityPage is the deletion review, what else needs the user, and the
// recent history (design/Activity.html).
func (a *App) activityPage() {
	pageHeader(L.NavActivity(), func() {
		show(a, func() int { return waitingCount(a.snap) }, func(waiting int) {
			ui.Segmented(a.filter, L.FilterAll(), L.FilterAttention(waiting), L.FilterFiles(), L.FilterNetwork()).Key("act-filter")
		})
	})
	pageBody("act-body", func() {
		// The reviews take a column of their own while the filter shows them.
		type layout struct{ reviews bool }
		ui.DynamicOn(func() layout {
			a.rev.Get()
			f := a.filter.Get()
			return layout{len(reviews(a.snap)) > 0 && (f == filterAll || f == filterAttention)}
		}, func(l layout) {
			tracks := s.Columns(s.Tracks(s.Fr(1)))
			if l.reviews {
				tracks = s.Columns(s.Tracks(s.Fr(1.5), s.Fr(1)))
			}
			ui.Box().Style(tracks, s.Gap(20), s.Width(s.Fill), s.Align(s.Start)).Children(func() {
				if l.reviews {
					ui.Column().Style(s.Gap(16), s.MinWidth(0)).Children(func() {
						a.each(func() []string {
							var ids []string
							for _, d := range reviews(a.snap) {
								ids = append(ids, d.ID)
							}
							return ids
						}, a.reviewCard)
					})
				}
				ui.Column().Style(s.Gap(0), s.MinWidth(0)).Children(func() {
					a.attentionSection()
					a.happeningNow()
					a.recentList()
				})
			})
		})
	})
}

// attentionSection is what else needs the user beside the reviews, or
// that nothing does, while the filter shows it.
func (a *App) attentionSection() {
	ui.DynamicOn(func() any {
		a.rev.Get()
		f := a.filter.Get()
		if f != filterAll && f != filterAttention {
			return nil
		}
		return []any{a.attentionKey(), stateKnown(a.snap)}
	}, func(k any) {
		if k == nil {
			return
		}
		sn := a.snap
		others := waitingCount(sn) - len(reviews(sn))
		switch {
		case others > 0:
			ui.Box().Style(s.Margin(0, 0, 8, 0)).Children(func() { sectionTitle(L.AlsoNeedsAttention()) })
			ui.Column().Style(s.Gap(10), s.Margin(0, 0, 18, 0)).Children(func() { a.attentionItems("act") })
		case len(reviews(sn)) == 0 && stateKnown(sn):
			muted(L.NothingNeedsYou(), fontBody).Style(s.Margin(0, 0, 18, 0))
		}
	})
}

// review is what a deletion review's card shows.
type review struct {
	d                  syncd.Decision
	folder, path, host string
	busy               bool
}

// reviewCard is a deletion proposal: how many files, which way each
// deletion would go, what it covers when SyncD names it, and the answers:
// Decide later, the safe one, first; allowing asks a second time
// (PLAN.md §11.3, §17 item 6).
func (a *App) reviewCard(id string) {
	a.region(func() any {
		sn := a.snap
		for _, d := range sn.Decisions {
			if d.ID == id {
				f, _ := sn.Folder(d.FolderID)
				acc, _ := sn.Account(d.AccountID)
				return fmt.Sprint(review{d: d, folder: f.Name, path: f.LocalPath, host: acc.Server, busy: a.busy["d-"+id] || !sn.Daemon.Connected})
			}
		}
		return ""
	}, func() {
		for _, d := range a.snap.Decisions {
			if d.ID == id {
				f, _ := a.snap.Folder(d.FolderID)
				acc, _ := a.snap.Account(d.AccountID)
				a.reviewView(review{d: d, folder: f.Name, path: f.LocalPath, host: acc.Server, busy: a.busy["d-"+id] || !a.snap.Daemon.Connected})
			}
		}
	})
}

// reviewView shows a review.
func (a *App) reviewView(r review) {
	p := pal()
	d := r.d
	ui.Column().Key("review-"+d.ID).Style(s.BorderWidth(1), s.BorderColor(p.warnBorder), s.Radius(radiusDlg), s.Overflow(s.Clip), s.MinWidth(0)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(18, 20, 14, 20), s.Gap(6), s.Background(p.warnBg)).Children(func() {
			ui.Text(L.ProtectionLabel(r.folder)).Style(s.FontSize(fontSmall), s.FontWeight(600), s.TextColor(p.warn))
			ui.Text(L.ReviewTitle(d.Count)).Style(s.FontSize(20), s.FontWeight(600)).Level(2)
			muted(L.ReviewBody(r.folder), 13).Style(s.Wrap(true))
		})
		// One row per direction: which side lost the files, and where the
		// deletion would be carried.
		direction := func(key string, from, to *ui.SVG, fromName, toName, count string) {
			ui.Row().Key(key).Style(s.Width(s.Fill), s.Gap(14), s.Padding(16, 20), s.BorderWidth(0, 0, 1, 0), s.BorderColor(p.warnBorder)).Children(func() {
				side := func(icon *ui.SVG, label string) {
					ui.Column().Style(s.Width(130), s.NoShrink(true), s.Align(s.Center), s.Gap(4)).Children(func() {
						ui.Icon(icon).Style(s.FontSize(28))
						muted(label, fontSmall).Style(s.Ellipsis("…"), s.MaxLines(1))
					})
				}
				side(from, fromName)
				ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Gap(4)).Children(func() {
					ui.Text(count).Style(s.FontSize(fontSmall), s.FontWeight(600), s.TextColor(p.warn), s.TextAlign(s.Center), s.Wrap(true))
					ui.Row().Style(s.Width(s.Fill)).Children(func() {
						ui.Box().Style(s.Grow(1), s.Height(2), ui.GradientFill(ui.Stripes{Color: p.warn, Width: 6, Gap: 5}))
						ui.Icon(icChevron).Style(s.FontSize(16), s.TextColor(p.warn), s.Rotate(-90))
					})
				})
				side(to, toName)
			})
		}
		if d.RemoteDeletes > 0 {
			direction("rv-remote", icMonitor, icCloud, L.ThisPC(), r.host, L.ReviewWouldDeleteServer(d.RemoteDeletes))
		}
		if d.LocalDeletes > 0 {
			direction("rv-local", icCloud, icMonitor, r.host, L.ThisPC(), L.ReviewWouldDeletePC(d.LocalDeletes))
		}
		ui.Column().Style(s.Width(s.Fill), s.Padding(12, 20), s.Gap(4)).Children(func() {
			if len(d.Groups) > 0 {
				muted(L.ReviewWhat(), fontSmall).Style(s.FontWeight(600), s.Margin(0, 0, 6, 0))
			}
			for i, g := range d.Groups {
				rule := s.Of()
				if i < len(d.Groups)-1 {
					rule = s.Of(s.BorderWidth(0, 0, 1, 0), s.BorderColor(p.hover))
				}
				ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Padding(9, 0), rule).Children(func() {
					// SyncD names a group by a representative path and counts its
					// files; a size only when it sends one (1.9 does not).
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
					ui.Icon(icon).Style(s.FontSize(16))
					ui.Text(name).Style(s.Grow(1), s.MinWidth(0), s.Ellipsis("…"), s.MaxLines(1))
					if what != "" {
						muted(what, 13).Style(s.NoShrink(true))
					}
				})
			}
			muted(L.ReviewKeep(), 13).Style(s.Wrap(true))
			if !d.Expires.IsZero() {
				muted(L.ReviewExpires(d.Expires.Local().Format("15:04")), fontSmall).Style(s.Wrap(true))
			}
		})
		ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Padding(14, 20), s.Background(p.subtle), s.BorderWidth(1, 0, 0, 0), s.BorderColor(p.hover)).Children(func() {
			primary("rv-later-"+d.ID, L.ActionDecideLater(), nil).Disabled(r.busy).OnClick(a.act(func() {
				a.answer(d, syncd.ActionLater, "")
				a.page = pageOverview
			}))
			button("rv-open-"+d.ID, L.ActionOpenFolder(), nil).OnClick(func() { a.openPath(r.path) })
			ui.Spacer()
			ui.ButtonBase().Key("rv-delete-"+d.ID).Label(L.ActionAllowDeletions(d.Count)).Disabled(r.busy).
				Style(s.Height(32), s.Padding(0, 14), s.Radius(radiusCtl), s.BorderWidth(1), s.BorderColor(p.dangerBorder), s.Background(p.pane)).
				Children(func() { ui.Text(L.ActionAllowDeletions(d.Count)).Style(s.FontWeight(600), s.TextColor(p.danger)) }).
				OnClick(a.act(func() {
					a.ask(L.ConfirmDeleteTitle(d.Count), L.ConfirmDeleteBody(r.folder), L.ConfirmDelete(), func() {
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
	icon              *ui.SVG
	title, detail, at string
	wrap              bool
}

// recentRows is the recent history the filter shows, at most 30 entries.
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
		r := recentRow{icon: icUp, detail: f.Name, at: clock(e.At, now)}
		switch e.Kind {
		case syncd.ActUploaded:
			r.title = L.ActUploaded(e.Name)
			if e.Name == "" {
				r.title = L.ActUploadedN(e.Count)
			}
		case syncd.ActDownloaded:
			r.icon, r.title = icDown, L.ActDownloaded(e.Name)
			if e.Name == "" {
				r.title = L.ActDownloadedN(e.Count)
			}
		case syncd.ActDeleted:
			r.icon, r.title, r.detail = icTrash, L.ActDeleted(e.Name), L.ActDeletedDetail(f.Name)
			if e.Name == "" {
				r.title = L.ActDeletedN(e.Count)
			}
		case syncd.ActDeletedLocal:
			r.icon, r.title, r.detail = icTrash, L.ActDeletedLocalN(e.Count), L.ActDeletedLocalDetail(f.Name)
		case syncd.ActRenamedRemote:
			r.icon, r.title, r.detail = icFile, L.ActRenamedRemoteN(e.Count), L.ActRenamedRemoteDetail(f.Name)
		case syncd.ActRenamedLocal:
			r.icon, r.title, r.detail = icFile, L.ActRenamedLocalN(e.Count), L.ActRenamedLocalDetail(f.Name)
		case syncd.ActSwitched:
			r.icon, r.title, r.detail = icGlobe, L.ActSwitched(e.Name), ""
		case syncd.ActSwitchFailed:
			// The reason is the point of the entry; it is never cut off.
			r.icon, r.title, r.detail, r.wrap = icWarn, switchFailed(sn, e), "", true
		}
		rows = append(rows, r)
	}
	return rows
}

// recentList is the recent history, filtered, unless the filter shows
// only what needs the user.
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
		ui.Box().Style(s.Margin(0, 0, 4, 0)).Children(func() { sectionTitle(L.Recent()) })
		rows := a.recentRows(a.filter.Peek())
		if len(rows) == 0 {
			if r.known {
				muted(L.NothingYet(), 13)
			}
			return
		}
		for i, e := range rows {
			rule := s.Of()
			if i < len(rows)-1 {
				rule = s.Of(s.BorderWidth(0, 0, 1, 0), s.BorderColor(p.hover))
			}
			ui.Row().Key(i).Style(s.Width(s.Fill), s.Gap(12), s.Padding(10, 0), s.Align(s.Start), rule).Children(func() {
				ui.Icon(e.icon).Style(s.FontSize(16), s.TextColor(p.muted))
				ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
					if e.wrap {
						ui.Text(e.title).Style(s.FontSize(13), s.Wrap(true))
					} else {
						ui.Text(e.title).Style(s.FontSize(13), s.Ellipsis("…"), s.MaxLines(1))
					}
					if e.detail != "" {
						muted(e.detail, fontSmall)
					}
				})
				muted(e.at, fontSmall)
			})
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
		ui.Box().Style(s.Margin(0, 0, 8, 0)).Children(func() { sectionTitle(L.HappeningNow()) })
		ui.Column().Style(s.Width(s.Fill), s.Gap(8), s.Margin(0, 0, 18, 0)).Children(func() {
			for _, f := range live {
				card().Key("act-live-"+f.id).Style(s.Width(s.Fill), s.Padding(12, 14), s.Gap(6)).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center)).Children(func() {
						if f.active {
							ui.Spinner().Label(f.word).Style(s.FontSize(14), s.TextColor(f.col))
						} else {
							dot(f.col, f.hollow)
						}
						ui.Text(f.name).Style(s.FontWeight(600), s.Grow(1), s.MinWidth(0), s.Ellipsis("…"), s.MaxLines(1))
						ui.Text(f.word).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(f.col), s.NoShrink(true))
					})
					if f.detail != "" {
						muted(f.detail, fontSmall).Style(s.Wrap(true))
					}
					if f.active {
						ui.ProgressBar(-1).Style(s.Width(s.Fill), s.Height(3))
					}
				})
			}
		})
	})
}

// liveFolders are the folders happeningNow shows.
func (a *App) liveFolders() []liveFolder {
	sn := a.snap
	var live []liveFolder
	for _, f := range sn.Folders {
		if folderActive(f) || (f.Queued && f.State == syncd.FolderUpToDate) {
			word, col, hollow := folderWord(f, sn, pal())
			live = append(live, liveFolder{id: f.ID, name: f.Name, word: word, detail: folderDetail(f, sn), col: col, hollow: hollow, active: folderActive(f)})
		}
	}
	return live
}
