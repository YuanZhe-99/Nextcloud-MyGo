package gui

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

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
	step   int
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
	return a.setup.active || (stateKnown(a.snap) && len(a.snap.Accounts) == 0)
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
	server *ui.Signal[string]
	step   int
}

// setupView is setup in the main window: the steps beside the step shown
// (design/SetupWelcome.html … SetupFinish.html).
func (a *App) setupView() {
	p := pal()
	ui.Row().Style(s.Grow(1), s.Width(s.Fill), s.Align(s.Stretch)).Children(func() {
		a.region(func() any {
			st := a.setup
			acc, _ := a.snap.Account(st.accountID)
			return fmt.Sprint(st.step, acc, a.prefs.Language)
		}, a.setupSide)
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Background(p.pane), s.Padding(48, 56, 32, 56), s.Gap(20)).Children(func() {
			show(a, func() setupPhase { return setupPhase{a.setup.server, a.setup.step} }, func(ph setupPhase) {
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
}

// setupSide is the list of steps, the language while on the first, and
// the account once signed in.
func (a *App) setupSide() {
	st := a.setup
	ui.Column().Style(s.Width(300), s.NoShrink(true), s.Padding(32, 28), s.Gap(28)).Children(func() {
		mark(64)
		ui.Column().Style(s.Gap(14)).Label(L.SetupStepServer()).Children(func() {
			for i, name := range []string{L.SetupStepServer(), L.SetupStepSignIn(), L.SetupStepFolders(), L.SetupStepStart()} {
				setupStep(i+1, st.step, name)
			}
		})
		ui.Spacer()
		if st.step == stepServer {
			ui.Column().Style(s.Gap(6)).Children(func() {
				muted(L.LanguageLabel(), fontSmall)
				a.languageSelect("setup-lang")
			})
		}
		if st.step >= stepFolders {
			if acc, ok := a.snap.Account(st.accountID); ok {
				ui.Row().Style(s.Gap(10)).Children(func() {
					avatar(acc, 32)
					ui.Column().Children(func() {
						ui.Text(L.SignedInAs(acc.DisplayName)).Style(s.FontSize(13), s.FontWeight(600))
						muted(accountName(acc), fontSmall)
					})
				})
			}
		}
	})
}

// setupStep is a step in the list: done, current or to come.
func setupStep(n, current int, name string) {
	p := pal()
	ui.Row().Style(s.Gap(12)).Children(func() {
		switch {
		case n < current:
			ui.Box().Style(s.Width(24), s.Height(24), s.Radius(12), s.Background(p.success), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Icon(icCheck).Style(s.FontSize(12), s.TextColor(p.pane))
			})
			ui.Text(name).Style(s.FontWeight(600), s.TextColor(p.success))
		case n == current:
			ui.Box().Style(s.Width(24), s.Height(24), s.Radius(12), s.Background(p.accent), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Text(itoa(n)).Style(s.FontSize(fontSmall), s.TextColor(p.onAccent))
			})
			ui.Text(name).Style(s.FontWeight(600))
		default:
			ui.Box().Style(s.Width(24), s.Height(24), s.Radius(12), s.BorderWidth(1.5), s.BorderColor(p.muted), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Text(itoa(n)).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
			})
			muted(name, fontBody)
		}
	})
}

// setupTitle is a step's heading and sentence.
func setupTitle(title, body string) {
	ui.Text(title).Style(s.FontSize(28), s.FontWeight(600)).Level(1)
	muted(body, fontBody).Style(s.Wrap(true), s.MaxWidth(520), s.LineHeight(1.5))
}

// setupFoot is the step's Back and Continue; nextOff is followed.
func (a *App) setupFoot(back func(), next string, nextOff func() bool, onNext func()) {
	ui.Spacer()
	ui.Row().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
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
		switch {
		case !a.snap.Daemon.Connected:
			muted(L.DaemonDisconnected(), fontBody).Style(s.Wrap(true))
		case !a.snap.Daemon.Capabilities["login"]:
			muted(L.LoginUnavailable(), fontBody).Style(s.Wrap(true))
		case !a.canAddAccount():
			muted(L.OneAccountOnly(), fontBody).Style(s.Wrap(true))
		}
	})
	ui.Column().Style(s.Gap(6), s.MaxWidth(480), s.Margin(8, 0, 0, 0)).Children(func() {
		ui.Text(L.ServerAddressLabel()).Style(s.FontSize(13), s.FontWeight(600))
		ui.TextInput(st.server).Placeholder("cloud.example.com").OnSubmit(a.act(a.beginLogin)).Key("setup-server").Label(L.ServerAddressLabel()).AutoFocus().
			Error(follow(a, func() string { return a.setup.failed }))
		muted(L.ServerAddressHint(), fontSmall).Style(s.Wrap(true))
	})
	ui.Row().Style(s.Gap(10), s.MaxWidth(480), s.Padding(12, 14), s.Radius(radiusCard), s.Background(p.subtle)).Children(func() {
		ui.Icon(icLock).Style(s.FontSize(18), s.TextColor(p.muted))
		muted(L.SignInNote(), 13).Style(s.Wrap(true), s.Grow(1), s.MinWidth(0))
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
		if err != nil {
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
	ui.Row().Style(s.Gap(24), s.Padding(24), s.MaxWidth(500), s.Radius(radiusDlg), s.BorderWidth(1), s.BorderColor(p.border)).Children(func() {
		ui.Column().Style(s.Width(96), s.Align(s.Center), s.Gap(6)).Children(func() {
			ui.Icon(icBrowser).Style(s.FontSize(40))
			muted(L.Browser(), fontSmall)
		})
		ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Spinner().Style(s.Width(20), s.Height(20))
			muted(L.WaitingBrowser(), 13).Style(s.TextAlign(s.Center)).Role(ui.RoleStatus)
		})
		ui.Column().Style(s.Width(96), s.Align(s.Center), s.Gap(6)).Children(func() {
			mark(40)
			muted("Nextcloud MyGo", fontSmall)
		})
	})
	ui.Row().Style(s.Gap(16)).Children(func() {
		link("setup-again", L.OpenBrowserAgain()).OnClick(func() { a.openBrowser(a.setup.login.LoginURL) })
		link("setup-copy", L.CopySignInLink()).OnClick(a.act(func() {
			a.copyText(a.setup.login.LoginURL)
			a.setToast(L.LinkCopied())
		}))
	})
	muted(L.SignInFoot(), fontSmall).Style(s.Wrap(true), s.MaxWidth(500))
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
		ui.Text(follow(a, func() string { return a.setup.base })).Style(s.FontSize(13), s.FontWeight(600))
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
		card().Style(s.Width(s.Fill), s.Overflow(s.Clip)).Children(func() {
			for i, r := range st.remote {
				name := strings.TrimPrefix(r.Path, "/")
				look := s.Of()
				if i < len(st.remote)-1 {
					look = s.Of(look, s.BorderWidth(0, 0, 1, 0), s.BorderColor(p.hover))
				}
				if r.Encrypted {
					look = s.Of(look, s.Background(p.subtle))
				}
				ui.Row().Key("rf-"+r.Path).Style(s.Width(s.Fill), s.Gap(12), s.Padding(12, 14), look).Children(func() {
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
		switchRow("setup-login", icPower, L.StartAtSignIn(), L.StartAtSignInHint(), st.atLogin, true)
		switchRow("setup-notify", icBell, L.NotifyMe(), L.NotifyMeHint(), st.notify, false)
	})
	ui.Row().Style(s.Width(s.Fill), s.Gap(14), s.Padding(14, 16), s.Radius(radiusCard), s.Background(p.subtle)).Children(func() {
		ui.Icon(icHouse).Style(s.FontSize(22), s.TextColor(p.muted))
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

// languages are the interface's languages as Settings names them, and
// their tags; the first follows Windows.
var languageTags = []string{"", "en", "zh-Hans"}

// languageSelect chooses the interface's language; empty follows Windows.
func (a *App) languageSelect(key string) {
	names := []string{L.FollowWindows(), "English", "简体中文"}
	cur := names[0]
	for i, t := range languageTags {
		if t == a.prefs.Language {
			cur = names[i]
		}
	}
	sel := ui.NewSignal(cur)
	ui.Select(sel, names).Key(key).Label(L.Language()).Style(s.MinWidth(180)).OnChange(a.act(func() {
		for i, n := range names {
			if n == sel.Peek() {
				pr := a.prefs
				pr.Language = languageTags[i]
				a.setPrefs(pr)
				mygo.App.SetLocale(languageTags[i])
			}
		}
	}))
}
