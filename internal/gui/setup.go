package gui

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/YuanZhe-99/MyGo-UI/forms"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YuanZhe-99/Nextcloud-MyGo/internal/syncd"
	L "github.com/YuanZhe-99/Nextcloud-MyGo/locales"
)

// The setup's steps.
const (
	stepServer = iota + 1
	stepSignIn
	stepFolders
	stepStart
)

// setupState is first-run setup, or adding an account or folders later:
// nothing syncs until Start syncing (PLAN.md §17.1). What the user types
// or switches is a signal its control edits; the rest is App's state.
type setupState struct {
	active bool
	// interrupted keeps a previously shown first run mounted if a new
	// bootstrap temporarily has no lists. It never starts setup by itself.
	interrupted bool
	step        int
	// addOnly: folders for an account that exists; setup ends after
	// step 3.
	addOnly   bool
	server    *ui.Signal[string]
	login     syncd.Login
	accountID string
	remote    []syncd.RemoteFolder
	// listed: the server's folders were listed once, and the design's
	// first choice was made then; later listings keep the user's.
	listed  bool
	chosen  map[string]bool
	base    string
	atLogin *ui.Signal[bool]
	notify  *ui.Signal[bool]
	failed  string
	// remoteErr says why the server's folders could not be listed, or "".
	remoteErr string
	// mode is how the chosen folders keep their files, an index of
	// folderModes whose zero value is on-demand files (protocol 1.11);
	// offered and sent only with the virtualFiles capability, and fixed
	// for each folder's life.
	mode *ui.Signal[int]
	// merge names the chosen folders that already hold files on this PC,
	// found when the step was last confirmed for the choice mergeFor; the
	// step then asks once more before going on.
	merge    []string
	mergeFor string
}

// newSetupState is setup at its first step, not yet shown unless SyncD
// reports no account: Start when I sign in to Windows and notifications
// on, the base folder Nextcloud in the user's home.
func newSetupState() setupState {
	home, _ := os.UserHomeDir()
	return setupState{step: stepServer, server: ui.NewSignal(""), atLogin: ui.NewSignal(true), notify: ui.NewSignal(true), mode: ui.NewSignal(0),
		base: filepath.Join(home, "Nextcloud"), chosen: map[string]bool{}}
}

// targets are the chosen folders with the local folder each one syncs
// into, in the server's order.
func (st *setupState) targets() [][2]string {
	var add [][2]string
	for _, r := range st.remote {
		if st.chosen[r.Path] && !r.Encrypted {
			add = append(add, [2]string{r.Path, filepath.Join(st.base, strings.TrimPrefix(r.Path, "/"))})
		}
	}
	return add
}

// choiceKey identifies the chosen local folders, so that a warning about
// their content is shown again after the choice changes.
func choiceKey(add [][2]string) string {
	var b strings.Builder
	for _, f := range add {
		b.WriteString(f[1])
		b.WriteByte(0)
	}
	return b.String()
}

// holdingFiles returns the names of the local folders in add that already
// exist and are not empty: syncing merges their files with the server's.
func holdingFiles(add [][2]string) []string {
	var names []string
	for _, f := range add {
		d, err := os.Open(f[1])
		if err != nil {
			continue
		}
		entries, _ := d.Readdirnames(1)
		d.Close()
		if len(entries) > 0 {
			names = append(names, filepath.Base(f[1]))
		}
	}
	return names
}

// folderModes are the modes setup offers, in its order.
var folderModes = []syncd.FolderMode{syncd.FolderOnDemand, syncd.FolderFull}

// setupShown tells whether the window shows setup instead of the pages:
// while it runs, and always while SyncD reports no account (an unknown
// list is not an empty one).
func (a *App) setupShown() bool {
	return a.setup.active || a.setup.interrupted || (stateKnown(a.snap) && len(a.snap.Accounts) == 0)
}

// startSetup begins setup at its first step.
func (a *App) startSetup() {
	a.setup = newSetupState()
	a.setup.active = true
}

// leaveSetup ends setup without adding anything.
func (a *App) leaveSetup() { a.setup = newSetupState() }

// startAddFolders opens setup at its folders step for an account.
func (a *App) startAddFolders(accountID string) {
	a.startSetup()
	a.setup.step, a.setup.addOnly, a.setup.accountID = stepFolders, true, accountID
	a.loadRemote(accountID)
}

// setupPhase is which setup and step the window shows.
type setupPhase struct {
	server  *ui.Signal[string]
	step    int
	waiting bool
}

// setupView is setup in the main window (design/SetupWelcome.html …
// SetupFinish.html). It places the step's
// illustration on the window's material, the traffic lights over it on
// macOS, and beside it a pane with the steps as dots, the language, the
// step, and Back and Continue.
func (a *App) setupView() {
	p := pal()
	ui.Row().Key("setup-shell").Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch)).Children(func() {
		ui.Show(func() bool { return ui.Current().Size().Get().Width >= 850 }, a.setupArt)
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Padding(paneMargin, paneMargin, paneMargin, 0), s.PaddingTop(func() float32 { return paneTop(titleRoom()) })).Children(func() {
			ui.Column().Key("pane").Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Radius(paneRadius), s.Overflow(s.Clip),
				s.Background(p.pane), s.BorderWidth(1), s.BorderColor(p.border), s.Shadow(paneShadow)).Children(func() {
				a.region(func() any { return fmt.Sprint(a.setup.step, a.prefs.Language) }, a.setupHead)
				stepBody := ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Padding(12, 32, 20, 32), s.Align(s.Center))
				size := stepBody.Size()
				stepBody.Children(func() {
					ui.Column().Style(s.MinHeight(func() float32 { return max(0, size.Get().Height-32) }), s.Width(s.Fill), s.MaxWidth(600), s.Gap(16)).Children(func() {
						show(a, func() setupPhase {
							return setupPhase{a.setup.server, a.setup.step, a.setup.step != stepServer && !a.snap.Daemon.Connected}
						}, func(ph setupPhase) {
							if ph.waiting {
								a.statusView()
								return
							}
							switch ph.step {
							case stepSignIn:
								a.setupSignIn()
							case stepFolders:
								a.setupFolders()
							case stepStart:
								a.setupStart()
							default:
								a.setupServer()
							}
						})
					})
				})
			})
		})
	})
}

// setupHead is the setup pane's header: the steps as dots (the current one
// long), the language, and on Windows and Linux the window's buttons. It
// moves the window.
func (a *App) setupHead() {
	p := pal()
	names := []string{L.SetupStepServer(), L.SetupStepSignIn(), L.SetupStepFolders(), L.SetupStepStart()}
	step := a.setup.step
	ui.Row().Key("setup-head").Style(
		s.Height(func() float32 { h, _, _ := paneHeadMetrics(titleRoom()); return h }), s.NoShrink(true), s.Width(s.Fill),
		s.Padding(func() s.Edges {
			_, top, bottom := paneHeadMetrics(titleRoom())
			return s.Edges{Top: top, Right: 8, Bottom: bottom, Left: 32}
		}), s.Gap(10), s.Align(s.Center),
	).DragWindow().Children(func() {
		ui.Row().Style(s.Gap(5), s.Align(s.Center)).Label(names[max(step, 1)-1]).Children(func() {
			for i := range names {
				n := i + 1
				w, col := float32(6), p.border
				switch {
				case n == step:
					w, col = 20, p.text
				case n < step:
					col = p.muted
				}
				ui.Box().Style(s.Width(w), s.Height(6), s.Radius(3), s.Background(col))
			}
		})
		ui.Box().Style(s.Grow(1), s.Height(s.Fill)).DragWindow()
		ui.Column().Style(s.Width(200), s.MinWidth(0)).Children(func() { a.languageSelect("setup-lang") })
		a.windowButtons("setup-win", false)
	})
}

// setupTitle is a step's heading and sentence.
func setupTitle(title, body string) {
	ui.Text(title).Style(s.FontSize(28), s.FontWeight(s.Bold), s.Wrap(true)).Level(1)
	muted(body, 15).Style(s.Wrap(true), s.LineHeight(1.45))
}

// setupFoot is the step's Back and Continue at the pane's foot; nextOff is
// followed.
func (a *App) setupFoot(back func(), next string, nextOff func() bool, onNext func()) {
	ui.Spacer()
	ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center)).Children(func() {
		if back != nil {
			button("setup-back", L.ActionBack(), nil).OnClick(a.act(back))
		}
		ui.Spacer()
		primary("setup-next", next, nil).Disabled(follow(a, nextOff)).OnClick(a.act(onNext))
	})
}

// setupServer gates sign-in on the negotiated backend capability.
func (a *App) setupServer() {
	p := pal()
	st := a.setup
	setupTitle(L.SetupWelcomeTitle(), L.SetupWelcomeBody())
	a.region(func() any {
		return fmt.Sprint(a.snap.Daemon.Connected, a.snap.Daemon.Capabilities["login"], a.canAddAccount())
	}, func() {
		if !a.snap.Daemon.Connected {
			return
		}
		switch {
		case !a.snap.Daemon.Capabilities["login"]:
			muted(L.LoginUnavailable(), fontBody).Style(s.Wrap(true))
		case !a.canAddAccount():
			muted(L.OneAccountOnly(), fontBody).Style(s.Wrap(true))
		}
	})
	ui.Column().Style(s.Gap(6), s.MaxWidth(480), s.Margin(8, 0, 0, 0)).Children(func() {
		ui.Text(L.ServerAddressLabel()).Style(s.FontSize(13), s.FontWeight(600))
		ui.TextInput(st.server).Placeholder("cloud.example.com").OnSubmit(a.act(a.beginLogin)).Key("setup-server").Label(L.ServerAddressLabel()).AutoFocus().ReadOnly(follow(a, func() bool { return a.busy["login"] })).
			Error(follow(a, func() string { return a.setup.failed }))
		muted(L.ServerAddressHint(), fontSmall).Style(s.Wrap(true))
	})
	// Change only the note. Rebuilding the server field would take the caret
	// from the person typing whenever the connection changes.
	show(a, a.serviceMessage, func(m serviceMessage) {
		if m.title != "" {
			notice(true, icCloudOff, p.warnBg, p.warnBorder, p.warn, m.title, m.hint, func() {
				a.retryButton("setup-connect", m.action)
				a.diagnosticsButton("setup-diag")
			})
			return
		}
		ui.Row().Style(s.Gap(10), s.MaxWidth(480), s.Padding(12, 14), s.Radius(radiusCard), s.Background(p.subtle)).Children(func() {
			ui.Icon(icLock).Style(s.FontSize(18), s.TextColor(p.muted))
			muted(L.SignInNote(), 13).Style(s.Wrap(true), s.Grow(1), s.MinWidth(0))
		})
	})
	show(a, func() bool { return len(a.snap.Accounts) > 0 }, func(canLeave bool) {
		var back func()
		if canLeave {
			back = a.leaveSetup
		}
		a.setupFoot(back, L.ActionContinue(), func() bool {
			return strings.TrimSpace(st.server.Get()) == "" || a.busy["login"] || !a.loginAvailable()
		}, a.beginLogin)
	})
}

// loginAvailable requires a live negotiated login capability, and for a
// further account SyncD's support of several.
func (a *App) loginAvailable() bool {
	return a.snap.Daemon.Connected && a.snap.Daemon.Capabilities["login"] && a.canAddAccount()
}

// beginLogin starts Login Flow v2 and waits for the browser step.
func (a *App) beginLogin() {
	server := strings.TrimSpace(a.setup.server.Peek())
	if server == "" || a.busy["login"] || !a.loginAvailable() {
		return
	}
	a.do("login", func() error {
		l, err := a.client.StartLogin(server)
		if err != nil {
			return err
		}
		a.later(func() {
			a.setup.active, a.setup.login, a.setup.step, a.setup.failed = true, l, stepSignIn, ""
			a.openBrowser(l.LoginURL)
		})
		id, err := a.client.WaitLogin(a.ctx, l.ID)
		a.later(func() {
			if a.setup.step != stepSignIn || a.setup.login.ID != l.ID {
				return // gone back meanwhile
			}
			switch {
			case errors.Is(err, syncd.ErrAccountExists):
				// Not a failure: this user on this server is already here.
				a.setup.step, a.setup.failed = stepServer, L.ReasonAccountExists()
				return
			case err != nil:
				a.setup.step, a.setup.failed = stepServer, L.SignInFailed()
				if t := reasonText(syncd.ReasonOf(err)); t != "" {
					a.setup.failed += " " + t
				}
				return
			}
			a.setup.accountID, a.setup.step = id, stepFolders
			a.loadRemote(id)
		})
		return nil
	}, func(err error) {
		if errors.Is(err, syncd.ErrDisconnected) || errors.Is(err, syncd.ErrStateUnavailable) {
			a.setup.failed = ""
		} else if err != nil {
			a.setup.failed = L.AddressInvalid()
			if t := reasonText(syncd.ReasonOf(err)); t != "" {
				a.setup.failed = t
			}
		}
	})
}

// setupSignIn waits for the browser sign-in.
func (a *App) setupSignIn() {
	p := pal()
	st := a.setup
	setupTitle(L.SetupSignInTitle(), L.SetupSignInBody(st.server.Peek()))
	cardRow().Style(s.Width(s.Fill), s.Gap(14), s.Wrap(true), s.Padding(18), s.Align(s.Center)).Children(func() {
		ui.Spinner().Style(s.Width(22), s.Height(22), s.TextColor(p.accent))
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Text(L.WaitingBrowser()).Style(s.FontWeight(s.Bold), s.Wrap(true)).Role(ui.RoleStatus)
			muted(L.Browser(), fontSmall)
		})
		button("setup-again", L.OpenBrowserAgain(), icExternal).OnClick(func() { a.openBrowser(a.setup.login.LoginURL) })
		button("setup-copy", "", icCopy).Label(L.CopySignInLink()).Tooltip(L.CopySignInLink()).OnClick(a.act(func() {
			a.copyText(a.setup.login.LoginURL)
			a.setToast(L.LinkCopied())
		}))
	})
	ui.Row().Style(s.Gap(8), s.Align(s.Start)).Children(func() {
		ui.Icon(icKey).Style(s.Width(14), s.Height(14), s.TextColor(p.muted), s.Margin(2, 0, 0, 0))
		muted(platformText(L.SignInFoot, L.SignInFootMac), fontSmall).Style(s.Wrap(true), s.Grow(1), s.MinWidth(0))
	})
	a.setupFoot(func() {
		id := a.setup.login.ID
		a.do("login-cancel", func() error { return a.client.CancelLogin(id) }, nil)
		a.setup.step = stepServer
	}, L.ActionContinue(), func() bool { return true }, func() {})
}

// loadRemote lists an account's folders for step 3, each time the step is
// shown and on Refresh, so a folder made on the server since appears.
// Side effects: the first listing chooses Documents and Photos where the
// server has them (design/SetupFolders.html); every listing drops a choice
// the server no longer offers. A failed listing keeps the folders listed
// before (offline is not empty) and says why.
func (a *App) loadRemote(accountID string) {
	a.setup.remoteErr = ""
	a.do("remote", func() error {
		list, err := a.client.RemoteFolders(accountID)
		a.later(func() {
			st := &a.setup
			if st.accountID != accountID {
				return // setup left or moved on meanwhile
			}
			if err != nil {
				st.remoteErr = errText(err)
				return
			}
			st.remote = list
			offered := map[string]bool{}
			for _, r := range list {
				offered[r.Path] = !r.Encrypted
				if !st.listed && offered[r.Path] && (r.Path == "/Documents" || r.Path == "/Photos") {
					st.chosen[r.Path] = true
				}
			}
			for p := range st.chosen {
				if !offered[p] {
					delete(st.chosen, p)
				}
			}
			st.listed = true
		})
		return nil // shown in the step itself
	}, nil)
}

// setupFolders lists the server's folders to choose from; while file sync
// is not a supported capability, it says so first.
func (a *App) setupFolders() {
	p := pal()
	st := &a.setup
	a.region(func() any { acc, _ := a.snap.Account(a.setup.accountID); return acc }, func() {
		acc, ok := a.snap.Account(a.setup.accountID)
		if !ok {
			return
		}
		ui.Row().Style(s.Width(s.Fill), s.Gap(12), s.Align(s.Center)).Children(func() {
			accountAvatar(accountRow{initial: initialOf(acc), col: p.success}, 36, true)
			ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Text(L.SignedInAs(acc.DisplayName)).Style(s.FontWeight(s.Bold))
				muted(accountName(acc), fontSmall)
			})
			statusPill(L.SignedIn(), p.success)
		})
	})
	setupTitle(L.SetupFoldersTitle(), L.SetupFoldersBody())
	show(a, func() bool { return !a.snap.Daemon.Capabilities["fullSync"] }, func(preview bool) {
		if !preview {
			return
		}
		// File sync is not a supported capability yet: it says so before
		// anything is chosen, and never as supported.
		ui.Row().Style(s.Gap(10), s.MaxWidth(620), s.Padding(12, 14), s.Radius(radiusCard), s.Background(p.warnBg), s.BorderWidth(1), s.BorderColor(p.warnBorder)).Children(func() {
			ui.Icon(icWarn).Style(s.FontSize(18), s.TextColor(p.warn))
			ui.Text(L.SyncPreview()).Style(s.FontSize(13), s.Wrap(true), s.Grow(1), s.MinWidth(0))
		})
	})
	show(a, func() string { return a.setup.remoteErr }, func(failed string) {
		if failed == "" {
			return
		}
		ui.Row().Style(s.Gap(10)).Children(func() {
			ui.Text(failed).Style(s.FontSize(13), s.TextColor(p.danger), s.Wrap(true), s.Grow(1), s.MinWidth(0))
			button("setup-retry", L.ActionTryAgain(), nil).Disabled(follow(a, func() bool { return a.busy["remote"] })).OnClick(a.act(func() { a.loadRemote(a.setup.accountID) }))
		})
	})
	ui.Row().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
		muted(L.InsideLabel(), 13)
		ui.Text(follow(a, func() string { return a.setup.base })).Style(s.FontSize(13), s.FontWeight(600), s.MinWidth(0), s.Wrap(true))
		button("setup-base", L.ActionChange(), nil).Style(s.Height(28)).OnClick(func() {
			base := a.setup.base
			a.async(func() {
				dirs, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Directory: true, CreateDirectories: true, DefaultPath: base})
				if err == nil && len(dirs) == 1 {
					a.later(func() { a.setup.base = dirs[0] })
				}
			})
		})
		ui.Spacer()
		button("setup-refresh", L.ActionRefresh(), icRefresh).Style(s.Height(28)).Disabled(follow(a, func() bool { return a.busy["remote"] })).
			OnClick(a.act(func() { a.loadRemote(a.setup.accountID) }))
	})
	// The list is made again only when the server's folders change: a
	// choice changes its row's words, not the list.
	a.region(func() any { return fmt.Sprint(a.setup.remote, a.setup.listed) }, func() {
		if len(st.remote) == 0 {
			if st.listed {
				muted(L.NoServerFolders(), 13).Style(s.Wrap(true), s.MaxWidth(620))
			}
			return
		}
		ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(236), s.Radius(radiusCard), s.BorderWidth(1), s.BorderColor(p.border)).Children(func() {
			for i, r := range st.remote {
				name := strings.TrimPrefix(r.Path, "/")
				look := s.Of()
				if i < len(st.remote)-1 {
					look = s.Of(look, s.BorderWidth(0, 0, 1, 0), s.BorderColor(p.hover))
				}
				if r.Encrypted {
					look = s.Of(look, s.Background(p.subtle))
				}
				ui.Row().Key("rf-"+r.Path).Style(s.Width(s.Fill), s.Gap(12), s.Wrap(true), s.Padding(12, 14), look).Children(func() {
					on := ui.NewSignal(st.chosen[r.Path])
					ui.Checkbox(on, name).Key("rf-cb-" + r.Path).Disabled(r.Encrypted).OnChange(a.act(func() { a.setup.chosen[r.Path] = on.Peek() }))
					ui.Spacer()
					ui.Text(follow(a, func() string {
						switch {
						case r.Encrypted:
							return L.EncryptedUnsupported()
						case a.setup.chosen[r.Path]:
							return "→ " + filepath.Join(filepath.Base(a.setup.base), name)
						}
						return L.NotSynced()
					})).Style(s.FontSize(13), s.TextColor(p.muted))
				})
			}
		})
	})
	show(a, func() bool { return a.snap.Daemon.Capabilities["virtualFiles"] }, func(offered bool) {
		if !offered {
			return
		}
		ui.Row().Style(s.Width(s.Fill), s.Gap(14), s.Align(s.Start)).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				ui.Text(L.ModeLabel()).Style(s.FontSize(13), s.FontWeight(600))
				ui.Text(func() string {
					if folderModes[st.mode.Get()] == syncd.FolderOnDemand {
						return L.ModeOnDemandHint()
					}
					return L.ModeFullHint()
				}).Style(s.FontSize(fontSmall), s.TextColor(p.muted), s.Wrap(true))
			})
			ui.Segmented(st.mode, L.ModeOnDemand(), L.ModeFull()).Key("setup-mode").Label(L.ModeLabel())
		})
	})
	type merging struct {
		names           string
		warned, addOnly bool
	}
	show(a, func() merging {
		st := a.setup
		add := st.targets()
		warned := len(st.merge) > 0 && st.mergeFor == choiceKey(add)
		return merging{names: strings.Join(st.merge, ", "), warned: warned, addOnly: st.addOnly}
	}, func(m merging) {
		if m.warned {
			ui.Row().Style(s.Gap(10), s.MaxWidth(620), s.Padding(12, 14), s.Radius(radiusCard), s.Background(p.warnBg), s.BorderWidth(1), s.BorderColor(p.warnBorder)).Role(ui.RoleStatus).Children(func() {
				ui.Icon(icWarn).Style(s.FontSize(18), s.TextColor(p.warn))
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
					ui.Text(L.MergeExistingTitle(m.names)).Style(s.FontSize(13), s.FontWeight(600), s.Wrap(true))
					ui.Text(L.MergeExistingBody()).Style(s.FontSize(13), s.Wrap(true))
				})
			})
		}
		// No way back to signing in: that is a new login from step 1.
		// Adding folders to an account that exists can be left.
		var back func()
		if m.addOnly {
			back = a.leaveSetup
		}
		next := L.ActionContinue()
		if m.addOnly {
			next = L.ActionStartSyncing()
		}
		if m.warned {
			next = L.ActionMergeContinue()
		}
		a.setupFoot(back, next, func() bool { return len(a.setup.targets()) == 0 }, a.foldersChosen)
	})
}

// foldersChosen goes on from the folders step: once more to say which
// chosen folders already hold files on this PC (merged with the
// server's), then to Start, or adds them for an account that exists.
func (a *App) foldersChosen() {
	st := &a.setup
	add := st.targets()
	if len(add) == 0 {
		return
	}
	if key := choiceKey(add); st.mergeFor != key {
		st.merge, st.mergeFor = holdingFiles(add), key
		if len(st.merge) > 0 {
			return
		}
	}
	if st.addOnly {
		a.finishSetup()
		return
	}
	st.step = stepStart
}

// setupStart is the last step: start at sign-in, notifications, another
// address, and Start syncing.
func (a *App) setupStart() {
	p := pal()
	st := a.setup
	acc, _ := a.snap.Account(st.accountID)
	n := 0
	for _, on := range st.chosen {
		if on {
			n++
		}
	}
	setupTitle(L.SetupStartTitle(), L.SetupStartBody(n, accountName(acc)))
	card().Style(s.Width(s.Fill), s.Overflow(s.Clip)).Children(func() {
		switchRow("setup-login", icPower, platformText(L.StartAtSignIn, L.StartAtSignInMac), platformText(L.StartAtSignInHint, L.StartInMenuHint), st.atLogin, true)
		switchRow("setup-notify", icBell, L.NotifyMe(), L.NotifyMeHint(), st.notify, false)
	})
	ui.Row().Style(s.Width(s.Fill), s.Gap(14), s.Padding(14, 16), s.Radius(radiusCard), s.Background(p.subtle)).Children(func() {
		roundTile(icSwitch, 36, p.tint, p.accentText, s.Color{})
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Text(L.OtherAddressTitle()).Style(s.FontWeight(600), s.Wrap(true))
			muted(L.OtherAddressBody(), 13).Style(s.Wrap(true))
		})
		button("setup-addr", L.ActionAddAddress(), nil).OnClick(a.act(func() {
			a.addr = newAddrForm()
			a.addr.open, a.addr.accountID = true, a.setup.accountID
		}))
	})
	a.setupFoot(func() {
		a.setup.step = stepFolders
		a.loadRemote(a.setup.accountID)
	}, L.ActionStartSyncing(), func() bool { return false }, a.finishSetup)
}

// switchRow is a row with an icon tile, a title and a sentence, and a
// switch of on.
// Returns: the switch, for its OnChange.
func switchRow(key string, icon *ui.SVG, title, hint string, on *ui.Signal[bool], rule bool) ui.Element {
	p := pal()
	look := s.Of()
	if rule {
		look = s.Of(s.BorderWidth(0, 0, 1, 0), s.BorderColor(p.hover))
	}
	var sw ui.Element
	ui.Row().Key(key).Style(s.Width(s.Fill), s.Gap(14), s.Padding(14, 16), look).Children(func() {
		tile(icon, 36, p.tint, p.accentText)
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Text(title).Style(s.FontWeight(600))
			muted(hint, 13).Style(s.Wrap(true))
		})
		sw = ui.Switch(on, "").Key(key + "-sw").Label(title)
	})
	return sw
}

// finishSetup adds the chosen folders and applies the choices; sync
// starts only now.
func (a *App) finishSetup() {
	st := a.setup
	add := st.targets()
	if !st.addOnly {
		pr := a.prefs
		notify := st.notify.Peek()
		pr.NotifyDecisions, pr.NotifySignIn, pr.NotifyConflicts = notify, notify, notify
		a.setPrefs(pr)
		if a.window != nil {
			if err := mygo.App.SetOpenAtLogin(st.atLogin.Peek()); err != nil {
				a.setToast(L.ToastFailed())
			}
		}
	}
	// A mode is sent only where SyncD offers on-demand files; without it
	// every folder keeps full files, SyncD's default.
	var mode []syncd.FolderMode
	if a.snap.Daemon.Capabilities["virtualFiles"] {
		mode = append(mode, folderModes[st.mode.Peek()])
	}
	a.leaveSetup()
	a.page = pageOverview
	a.do("add-folders", func() error {
		return addFolders(a.client, st.accountID, add, mode...)
	}, func(err error) {
		var fe folderError
		switch {
		case errors.As(err, &fe):
			a.setToast(L.AddFolderFailed(strings.Join(fe.names, ", ")) + " " + errText(fe.err))
		case err != nil:
			a.setToast(errText(err))
		}
	})
}

// addFolders adds every folder in add, each a remote path and its local
// folder, and goes on past one that fails.
// Returns: a folderError naming those that could not be added, with the
// first one's reason, or nil.
// Side effects: creates the local folder's parent (the base folder, at
// first) where it is missing; SyncD creates the folder itself (1.9) and
// needs its parent to exist.
func addFolders(client syncd.Client, account string, add [][2]string, mode ...syncd.FolderMode) error {
	var failed folderError
	for _, f := range add {
		err := os.MkdirAll(filepath.Dir(f[1]), 0o755)
		if err == nil {
			err = client.AddFolder(account, f[0], f[1], mode...)
		}
		if err != nil {
			if failed.err == nil {
				failed.err = err
			}
			failed.names = append(failed.names, filepath.Base(f[1]))
		}
	}
	if failed.err != nil {
		return failed
	}
	return nil
}

// folderError names the folders that could not be added, with the first
// one's reason.
type folderError struct {
	names []string
	err   error
}

func (e folderError) Error() string { return strings.Join(e.names, ", ") + ": " + e.err.Error() }
func (e folderError) Unwrap() error { return e.err }

// languageSelect stores a BCP 47 tag independently of the language resolved by the OS.
func (a *App) languageSelect(key string) {
	forms.LanguageSelect(key, L.Language(), L.PrefSystemLanguage(), preferenceLanguages(), follow(a, func() string { return a.prefs.Language }), func(tag string) {
		if tag == a.prefs.Language {
			return
		}
		pr := a.prefs
		pr.Language = tag
		mygo.App.SetLocale(tag)
		a.setPrefs(pr)
		a.changed()
	})
}
