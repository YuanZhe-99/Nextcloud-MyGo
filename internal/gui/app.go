// Package gui is Nextcloud MyGo's interface: the main window, first-run
// setup, Settings and the tray (PLAN.md §17, §17.1; the screens are in
// design/). It holds no sync state of its own: SyncD owns accounts,
// folders, addresses and decisions, and the interface shows the snapshot
// it reports and sends it commands (internal/syncd).
//
// Every field of App is read and written on the main thread only: views
// run there, and work done elsewhere hands its result back through later.
// The views run once (MyGo 1.0): each part of the window is a region that
// MyGo makes again when what it shows changes, told by App.rev.
package gui

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"

	"github.com/YuanZhe-99/MyGo-UI/chrome"
	"github.com/YuanZhe-99/MyGo-UI/tray"
	"github.com/YuanZhe-99/Nextcloud-MyGo/internal/syncd"
	L "github.com/YuanZhe-99/Nextcloud-MyGo/locales"
)

type page int

// What the pane shows: Home, an account (a.account) with its folders or
// its addresses (the account's two tabs), or Activity.
const (
	pageOverview page = iota
	pageFolders
	pageNetwork
	pageActivity
)

// The navigation's layouts (Prefs.NavLayout): the sidebar beside the pane,
// or a bar of tabs over it.
const (
	navSidebar = ""
	navTabs    = "tabs"
)

// Tray icon styles (Prefs.TrayIcon) and status badge color modes (Prefs.TrayBadge).
const (
	TrayIconAuto  = "auto"
	TrayIconWhite = "white"
	TrayIconColor = "color"

	TrayBadgeColor  = "color"
	TrayBadgeFollow = "follow"
)

// App is the interface's state.
type App struct {
	client syncd.Client
	dir    string
	ctx    context.Context
	cancel context.CancelFunc
	// later runs a function on the main thread and redraws; async runs
	// work off it. Tests run both inline.
	later func(func())
	async func(func())
	// openURL opens a sign-in page in the system browser; tests record it.
	openURL func(string)
	// copyText writes text to the system clipboard; tests record it.
	copyText func(string)
	// setDock shows or hides the macOS Dock icon; tests record it.
	setDock func(bool)

	// rev counts the changes of App's state; regions and bindings follow it.
	rev   *ui.Signal[uint64]
	prefs Prefs
	snap  syncd.Snapshot
	// connection can change while the cached lists in snap stay the same.
	connection    syncd.ConnectionStatus
	connectionGen uint64 // Invalidates pending readings and address checks on a service change.
	unsubscribe   func()
	retryFailed   bool
	window        *mygo.Window
	tray          *Tray
	// quitting lets the window close instead of going into the tray.
	quitting bool

	reviewFolder string // Activity prioritizes the review opened from a folder or the tray.
	page         page
	account      string // the account the pane shows on its Folders and Network tabs
	// filter is the Activity page's filter; homeFilter Home's folders'.
	filter     *ui.Signal[int]
	homeFilter *ui.Signal[int]
	busy       map[string]bool
	toast      string
	toastAt    time.Time

	settings settingsState
	addr     addrForm
	rename   renameForm
	confirm  confirmState
	setup    setupState
	upd      updateState
	diag     diagState
	// renewing holds the browser sign-in under way for an account that
	// signs in again, by account ID.
	renewing map[string]syncd.Login
}

// Prefs are the interface's own settings (gui.json); everything about sync
// is SyncD's.
type Prefs struct {
	Theme    string `json:"theme"`    // "system", "light" or "dark"
	Language string `json:"language"` // "" follows the system
	// StartInTray: opened at sign-in, show only the tray icon.
	StartInTray bool `json:"startInTray"`
	// CloseQuits: the close button closes the window instead of keeping
	// it in the tray; sync goes on either way.
	CloseQuits bool `json:"closeQuits"`
	// HideDock hides the macOS Dock icon while no main window is open
	// (closing into the tray or starting hidden at login; minimizing keeps it).
	HideDock bool `json:"hideDockOnClose"`
	// TrayIcon chooses the Nextcloud logo color in the status bar / tray:
	// "auto" (follow wallpaper/bar, default), "white" or "color".
	TrayIcon string `json:"trayIcon"`
	// TrayBadge chooses the status indicator color in the status bar / tray:
	// "color" (semantic colors, default) or "follow" (match the main icon).
	TrayBadge string `json:"trayBadge"`
	// ToldTray: the first close into the tray said so.
	ToldTray bool `json:"toldTray"`
	// NavLayout is the navigation: the sidebar ("") or top tabs ("tabs").
	NavLayout string `json:"navLayout"`
	// SidebarRail folds the sidebar to a rail of icons; kept while top
	// tabs show.
	SidebarRail bool `json:"sidebarRail"`

	NotifyDecisions bool `json:"notifyDecisions"`
	NotifySignIn    bool `json:"notifySignIn"`
	NotifyConflicts bool `json:"notifyConflicts"`
	NotifyUpdates   bool `json:"notifyUpdates"`

	// CheckUpdates is off until the user turns it on. Its key is not the
	// "checkUpdates" that builds without an update channel saved switched
	// on by default, so that value never turns checks on.
	CheckUpdates bool      `json:"updateChecks"`
	AutoInstall  string    `json:"autoInstall"` // "never", "idle" or "daily"
	CheckedAt    time.Time `json:"checkedAt"`

	// ConversionNotesClosed are the folders, by ID, whose note that SyncD
	// switched them to on-demand files was closed (protocol 1.11).
	ConversionNotesClosed []string `json:"conversionNotesClosed"`
}

func defaultPrefs() Prefs {
	return Prefs{
		Theme: "system", StartInTray: true, HideDock: true,
		TrayIcon: TrayIconAuto, TrayBadge: TrayBadgeColor,
		NotifyDecisions: true, NotifySignIn: true, NotifyConflicts: true, NotifyUpdates: true,
		AutoInstall: "never",
	}
}

// normalizeTrayIcon maps stored or empty values to a supported tray logo style.
func normalizeTrayIcon(v string) string {
	switch v {
	case TrayIconWhite, TrayIconColor:
		return v
	default:
		return TrayIconAuto
	}
}

// normalizeTrayBadge maps stored or empty values to a supported status badge color mode.
func normalizeTrayBadge(v string) string {
	if v == TrayBadgeFollow {
		return TrayBadgeFollow
	}
	return TrayBadgeColor
}

// hidesDockFor reports whether the Dock icon hides when no main window is open
// on goos with preferences p.
func hidesDockFor(goos string, p Prefs) bool {
	return goos == "darwin" && p.HideDock
}

// HidesDock reports whether the macOS Dock icon hides when the main window is
// closed or not shown at login.
func (a *App) HidesDock() bool { return hidesDockFor(runtime.GOOS, a.prefs) }

// New makes the interface for a SyncD client; dir holds gui.json.
func New(client syncd.Client, dir string) *App {
	ctx, cancel := context.WithCancel(context.Background())
	a := &App{client: client, dir: dir, ctx: ctx, cancel: cancel, rev: ui.NewSignal(uint64(0)), filter: ui.NewSignal(0), homeFilter: ui.NewSignal(0),
		prefs: loadPrefs(dir), busy: map[string]bool{}, renewing: map[string]syncd.Login{}}
	a.settings.query = ui.NewSignal("")
	a.settings.target = ui.NewSignal(settingTarget{})
	a.confirm.open = ui.NewSignal(false)
	a.addr, a.rename = newAddrForm(), newRenameForm()
	a.setup = newSetupState()
	a.later = a.onMain
	a.async = func(fn func()) { go fn() }
	a.openURL = func(url string) { _ = mygo.Shell.OpenExternal(url) }
	a.copyText = func(text string) { mygo.Clipboard.WriteText(text) }
	a.setDock = func(visible bool) {
		if runtime.GOOS == "darwin" {
			tray.SetDockVisible(visible)
		}
	}
	a.snap, a.connection = client.Snapshot(), client.ConnectionStatus()
	return a
}

// loadPrefs reads gui.json over the defaults; a missing or broken file
// leaves the defaults.
func loadPrefs(dir string) Prefs {
	p := defaultPrefs()
	if b, err := os.ReadFile(filepath.Join(dir, "gui.json")); err == nil {
		_ = json.Unmarshal(b, &p)
	}
	if p.Language != "" && !slices.Contains(preferenceLanguages(), p.Language) {
		p.Language = i18n.Match([]string{p.Language}, preferenceLanguages())
	}
	p.TrayIcon = normalizeTrayIcon(p.TrayIcon)
	p.TrayBadge = normalizeTrayBadge(p.TrayBadge)
	return p
}

// setPrefs keeps p and writes gui.json (atomically: a crash leaves the old
// file), then updates the live tray icon when its appearance or language
// preferences changed.
func (a *App) setPrefs(p Prefs) {
	p.TrayIcon = normalizeTrayIcon(p.TrayIcon)
	p.TrayBadge = normalizeTrayBadge(p.TrayBadge)
	a.prefs = p
	if a.dir != "" {
		b, _ := json.MarshalIndent(p, "", "  ")
		tmp := filepath.Join(a.dir, "gui.json.tmp")
		if os.MkdirAll(a.dir, 0o700) == nil && os.WriteFile(tmp, b, 0o600) == nil {
			_ = os.Rename(tmp, filepath.Join(a.dir, "gui.json"))
		}
	}
	a.tray.refresh()
}

// Prefs returns the interface's settings (main thread).
func (a *App) Prefs() Prefs { return a.prefs }

// onMain runs fn on the main thread, then shows what it changed in the
// windows and the tray.
func (a *App) onMain(fn func()) {
	mygo.RunOnMain(func() {
		fn()
		a.changed()
		a.tray.refresh()
	})
}

// changed tells the views that App's state changed (main thread): each
// region whose key changed is made again, each binding runs again.
func (a *App) changed() { a.rev.Update(func(n uint64) uint64 { return n + 1 }) }

// act is a handler that runs fn, then shows what it changed.
func (a *App) act(fn func()) func() {
	return func() {
		fn()
		a.changed()
	}
}

// region makes fn's elements, and makes them again whenever the value key
// gives changes after a change of App's state. key returns what fn shows,
// as values: a region whose data did not change keeps its elements, so an
// open menu, the focus and what was typed stay.
// Notes: fn reads App's fields as they are and reads no signal; a value
// fn shows but key leaves out goes stale.
func (a *App) region(key func() any, fn func()) {
	ui.DynamicOn(func() any {
		a.rev.Get()
		return key()
	}, func(any) { fn() })
}

// show makes view with the model model gives, and makes it again when the
// model changes after a change of App's state. view shows only its model,
// so it never goes stale.
func show[K comparable](a *App, model func() K, view func(K)) {
	ui.DynamicOn(func() K {
		a.rev.Get()
		return model()
	}, view)
}

// each makes row for each ID ids gives after a change of App's state, in
// its order: rows of IDs that stay are kept and moved, so a row's own
// state (an open menu) stays while others come and go.
func (a *App) each(ids func() []string, row func(id string)) {
	ui.For(func() []string {
		a.rev.Get()
		return ids()
	}, func(id string) string { return id }, row)
}

// busyKey lists the commands under way whose keys start with one of
// prefixes, for a region's key.
func (a *App) busyKey(prefixes ...string) string {
	var out []string
	for k := range a.busy {
		for _, p := range prefixes {
			if strings.HasPrefix(k, p) {
				out = append(out, k)
				break
			}
		}
	}
	slices.Sort(out)
	return strings.Join(out, "\x00")
}

// follow is a binding of fn that runs again after each change of App's
// state, for a property that changes without making its region again (a
// button disabled while its command runs).
func follow[T any](a *App, fn func() T) func() T {
	return func() T {
		a.rev.Get()
		return fn()
	}
}

// Start follows SyncD's snapshot and local connection status and begins the update checks.
// Side effects: a subscription for the app's life; goroutines that end
// with Stop.
func (a *App) Start() {
	a.subscribe()
	go a.updateLoop()
	go a.clockLoop()
}

// subscribe follows the client's snapshots and status, including changes
// between New and the subscription. It runs independently of the app timers.
func (a *App) subscribe() {
	a.unsubscribe = a.client.Subscribe(func() {
		s, status := a.client.Snapshot(), a.client.ConnectionStatus()
		a.later(func() { a.setSnapshot(s, status) })
	})
	a.setSnapshot(a.client.Snapshot(), a.client.ConnectionStatus())
}

// clockLoop moves times shown relative to now ("Synced 2 minutes ago")
// every 30 s: the regions' models read the clock again, and only those
// whose words changed are made again.
func (a *App) clockLoop() {
	t := time.NewTicker(30 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-a.ctx.Done():
			return
		case <-t.C:
			a.later(func() {})
		}
	}
}

// Stop ends the client subscription, background work and tray animation.
func (a *App) Stop() {
	if a.unsubscribe != nil {
		a.unsubscribe()
		a.unsubscribe = nil
	}
	a.tray.stop()
	a.cancel()
}

// setSnapshot follows transport changes even when the service has no new lists.
// Side effects: preserves an open setup, invalidates old readings and notifies the user.
func (a *App) setSnapshot(s syncd.Snapshot, status syncd.ConnectionStatus) {
	old, wasReady := a.snap, a.diagnosticsReady()
	a.setup.interrupted = !stateKnown(s) && a.setupShown()
	if old.Daemon.Connected && !s.Daemon.Connected {
		// Review the current proposal again after recovery. An alert may
		// otherwise submit a removal or deletion from the previous session.
		a.confirm.then = nil
		a.confirm.open.Set(false)
		// A restart invalidates the staged address. Keep its editable fields
		// but require a fresh check before approving the origin (INV-14).
		a.addr.staged = nil
		a.addr.agree.Set(false)
	}
	if a.connection.State != status.State || s.Daemon.Connected {
		a.retryFailed = false
	}
	a.snap, a.connection = s, status
	if wasReady != a.diagnosticsReady() || old.Daemon.Connected != s.Daemon.Connected || old.Daemon.StartupState != s.Daemon.StartupState {
		a.connectionGen++
		a.diag.reading, a.diag.failed = nil, ""
		a.refreshOpenDiagnostics()
	}
	a.notifyNew(old, s)
	if _, ok := s.Account(a.account); !ok && len(s.Accounts) > 0 {
		a.account = s.Accounts[0].ID
	}
}

// notifyNew shows a Windows notification for each decision and sign-in
// that was not there before, as Notifications allows. Notifications name
// a folder or an account, never a path or a code.
func (a *App) notifyNew(old, s syncd.Snapshot) {
	if !stateKnown(old) || !stateKnown(s) {
		return // the first known snapshot: nothing is new
	}
	for _, d := range s.Decisions {
		if slices.ContainsFunc(old.Decisions, func(o syncd.Decision) bool { return o.ID == d.ID }) {
			continue
		}
		f, _ := s.Folder(d.FolderID)
		switch {
		case d.Kind == syncd.DecisionBulkDeletions && a.prefs.NotifyDecisions:
			a.notify(d.ID, L.ReviewTitle(d.Count), L.AttnDeletionsBody(folderScope(s, f)))
		case d.Kind == syncd.DecisionConflict && a.prefs.NotifyConflicts:
			a.notify(d.ID, L.AttnConflictTitle(d.File), L.AttnConflictBody(d.Copy, folderScope(s, f)))
		}
	}
	for _, acc := range s.Accounts {
		was, ok := old.Account(acc.ID)
		if a.prefs.NotifySignIn && needsSignIn(s, acc) && (!ok || !needsSignIn(old, was)) {
			_, body := authWords(acc)
			a.notify("signin-"+acc.ID, L.AttnSignInTitle(accountName(acc)), body)
		}
	}
}

// notify shows a Windows notification off the main thread.
func (a *App) notify(id, title, body string) {
	if a.window == nil && a.tray == nil {
		return // tests
	}
	a.async(func() { _ = mygo.NewNotification(mygo.NotificationOptions{ID: id, Title: title, Body: body}).Show() })
}

// do runs a SyncD command off the main thread, keeping key busy meanwhile,
// and shows a failure as a toast.
func (a *App) do(key string, cmd func() error, done func(error)) {
	if a.busy[key] {
		return
	}
	a.busy[key] = true
	a.changed()
	a.async(func() {
		err := cmd()
		a.later(func() {
			delete(a.busy, key)
			if done != nil {
				done(err)
				return
			}
			if err != nil {
				a.setToast(errText(err))
			}
		})
	})
}

// errText puts a SyncD error into words: its reason code when SyncD gave
// one, never the code itself.
func errText(err error) string {
	switch {
	case errors.Is(err, syncd.ErrRevocationUnconfirmed):
		return L.AccountRemovedRevocationUnconfirmed()
	case errors.Is(err, syncd.ErrCredentialCleanup):
		return L.CredentialCleanupUnconfirmed()
	}
	if t := reasonText(syncd.ReasonOf(err)); t != "" {
		return t
	}
	switch {
	case errors.Is(err, syncd.ErrStateUnavailable):
		return L.ReasonStateUnavailable()
	case errors.Is(err, syncd.ErrAccountExists):
		return L.ReasonAccountExists()
	case errors.Is(err, syncd.ErrStale), errors.Is(err, syncd.ErrNotFound):
		return L.ToastStale()
	case errors.Is(err, syncd.ErrBusy):
		// Without a reason: no connection to SyncD to send it on.
		return L.ToastNotConnected()
	case errors.Is(err, context.DeadlineExceeded):
		// Accepted is not done, and no answer is not a failure (INV-12).
		return L.ToastNoAnswer()
	case errors.Is(err, syncd.ErrRefused):
		return L.ToastRefused()
	}
	return L.ToastFailed()
}

// setToast shows a short message at the foot of the window for a few
// seconds.
func (a *App) setToast(msg string) {
	a.toast, a.toastAt = msg, time.Now()
	a.changed()
	at := a.toastAt
	a.async(func() {
		time.Sleep(4 * time.Second)
		a.later(func() {
			if a.toastAt == at {
				a.toast = ""
			}
		})
	})
}

// mainWindow returns the main window, made first when there is none: it
// exists only while shown. Closing it into the tray ends that window.
func (a *App) mainWindow() *mygo.Window {
	if a.window != nil {
		return a.window
	}
	w := mygo.NewWindow(chrome.WindowOptions(mygo.WindowOptions{
		Title: "Nextcloud MyGo", Width: 1280, Height: 800, MinWidth: 960, MinHeight: 640,
		StateKey: "main", Hidden: true,
		Content: ui.View(a.view),
	}))
	w.OnClose(a.handleClose)
	w.OnClosed(func() { a.handleClosed(w) })
	a.window = w
	return w
}

// Focus shows and raises the main window, restoring the macOS Dock icon first.
// Safe from any goroutine.
func (a *App) Focus() {
	mygo.RunOnMain(func() {
		a.setDock(true)
		w := a.mainWindow()
		w.Show()
		w.Focus()
	})
}

// handleClosed runs after w finishes closing: on macOS it hides the Dock icon
// when no main window remains open and HideDock is enabled.
func (a *App) handleClosed(w *mygo.Window) {
	if a.window == w {
		a.window = nil
	}
	if !a.quitting && a.window == nil && a.HidesDock() {
		a.setDock(false)
	}
}

// handleClose keeps sync going whatever the close button does: into the
// tray (the default, told the first time), or the window closes and the
// interface quits while SyncD goes on.
func (a *App) handleClose(e *mygo.CloseEvent) {
	if a.quitting {
		return
	}
	if a.prefs.CloseQuits || a.tray == nil {
		a.quitting = true
		mygo.App.Quit()
		return
	}
	a.window = nil
	if !a.prefs.ToldTray {
		p := a.prefs
		p.ToldTray = true
		a.setPrefs(p)
		a.notify("tray", "Nextcloud MyGo", platformText(L.FirstClose, L.FirstCloseMac))
	}
}

// QuitWindow closes the interface; SyncD keeps syncing.
func (a *App) QuitWindow() {
	a.quitting = true
	mygo.App.Quit()
}

// QuitAndStop requests an intentional stop before quitting (PLAN.md §17 item 10).
// The interface stays open and reports a failed request.
func (a *App) QuitAndStop() {
	a.do("shutdown", a.client.Shutdown, func(err error) {
		if err != nil {
			a.setToast(L.StopFailed())
			a.notify("shutdown", "Nextcloud MyGo", L.StopFailed())
			return
		}
		a.quitting = true
		mygo.App.Quit()
	})
}

// openPath opens a folder of this PC in Explorer.
func (a *App) openPath(path string) {
	a.async(func() {
		if err := mygo.Shell.OpenPath(path); err != nil {
			a.later(func() { a.setToast(L.ToastFailed()) })
		}
	})
}

// openBrowser opens a sign-in page; sample data opens nothing.
func (a *App) openBrowser(url string) {
	if a.snap.Daemon.Demo {
		return
	}
	open := a.openURL
	a.async(func() { open(url) })
}

// ApplyTheme sets the appearance: "system", "light" or "dark".
func ApplyTheme(theme string) {
	switch theme {
	case "light":
		mygo.Theme.SetSource(mygo.ThemeLight)
	case "dark":
		mygo.Theme.SetSource(mygo.ThemeDark)
	default:
		mygo.Theme.SetSource(mygo.ThemeSystem)
	}
}
