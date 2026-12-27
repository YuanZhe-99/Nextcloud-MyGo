package gui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"

	"github.com/YuanZhe-99/MyGo-UI/chrome"
	"github.com/YuanZhe-99/MyGo-UI/uitest"
	"github.com/YuanZhe-99/Nextcloud-MyGo/internal/syncd"
	L "github.com/YuanZhe-99/Nextcloud-MyGo/locales"
)

// recoveryClient can change transport status without changing the server's lists.
type recoveryClient struct {
	*liveClient
	status            syncd.ConnectionStatus
	work              []func()
	retries, readings int
	err               error
}

// ConnectionStatus returns the test's last local transport observation.
func (c *recoveryClient) ConnectionStatus() syncd.ConnectionStatus { return c.status }

// RetryConnection records a manual attempt without inventing a successful bootstrap.
func (c *recoveryClient) RetryConnection() error {
	c.retries++
	return c.err
}

// Diagnostics numbers the replies so a late result is distinguishable from a fresh one.
func (c *recoveryClient) Diagnostics(context.Context) (syncd.RuntimeDiagnostics, error) {
	c.readings++
	return syncd.RuntimeDiagnostics{Version: fmt.Sprintf("reading-%d", c.readings), StartupState: c.s.Daemon.StartupState}, nil
}

// report publishes a status change and its snapshot through the normal subscription.
func (c *recoveryClient) report(state syncd.ConnectionState, retryable bool, snap syncd.Snapshot) {
	c.status = syncd.ConnectionStatus{State: state, Retryable: retryable}
	c.publish(func(s *syncd.Snapshot) { *s = snap })
}

// recoveryApp queues background work so tests can interact before a command returns.
func recoveryApp(t *testing.T) (*App, *recoveryClient) {
	t.Helper()
	c := &recoveryClient{liveClient: &liveClient{Mock: syncd.NewMock(false, nil)}}
	a := inlineApp(t, c, "")
	a.async = func(fn func()) { c.work = append(c.work, fn) }
	return a, c
}

// TestConnectionActions checks the action available for each bootstrap outcome
// and changes of Retryable alone (INV-11, INV-15).
func TestConnectionActions(t *testing.T) {
	a, c := recoveryApp(t)
	tt := ui.NewTester(a.view, 960, 640)
	defer tt.Close()
	for _, tc := range []struct {
		state         syncd.ConnectionState
		startup       syncd.StartupState
		title, action string
	}{
		{syncd.ConnectionStarting, "", L.DaemonDisconnected(), ""},
		{syncd.ConnectionNotRunning, "", L.ServiceNotRunning(), L.ActionRetryStartup()},
		{syncd.ConnectionPermission, "", L.ServicePermission(), L.ActionRetryStartup()},
		{syncd.ConnectionMissing, "", L.ServiceMissing(), L.ActionRetryStartup()},
		{syncd.ConnectionFailed, "", L.ServiceFailed(), L.ActionRetryStartup()},
		{syncd.ConnectionBusy, "", L.ServiceBusy(), L.ActionReconnect()},
		{syncd.ConnectionRefused, "", L.ServiceRefused(), L.ActionReconnect()},
		{syncd.ConnectionExited, "", L.ServiceExited(), L.ActionRetryStartup()},
		{syncd.ConnectionStopped, "", L.ServiceStopped(), ""},
		{syncd.ConnectionWithoutState, syncd.StartupDiagnostic, L.StateUnavailableTitle(), L.ActionRestartService()},
		{syncd.ConnectionWithoutState, syncd.StartupDatabaseUnavailable, L.StateUnavailableTitle(), L.ActionRestartService()},
		{syncd.ConnectionWithoutState, syncd.StartupBackoff, L.StateUnavailableTitle(), ""},
		{syncd.ConnectionWithoutState, syncd.StartupStopped, L.StateUnavailableTitle(), ""},
	} {
		for _, allowed := range []bool{true, false} {
			canRetry := allowed && tc.action != ""
			c.report(tc.state, canRetry, syncd.Snapshot{Daemon: syncd.Daemon{StartupState: tc.startup}})
			tt.Frame()
			if !tt.HasText(tc.title) || tt.HasText(L.SetupWelcomeTitle()) || tt.HasText(L.StateUpToDate()) {
				t.Fatalf("%s/%s: missing status or premature setup or healthy state", tc.state, tc.startup)
			}
			for _, label := range []string{L.ActionRetryStartup(), L.ActionReconnect(), L.ActionRestartService()} {
				b, ok := tt.AccessByRole(ui.RoleButton, label)
				if (ok && !b.Disabled) != (canRetry && label == tc.action) {
					t.Fatalf("%s/%s, retryable %v: wrong availability for %q", tc.state, tc.startup, canRetry, label)
				}
			}
		}
	}
	uitest.AssertReactive(t, tt)
}

// TestReconnectWithCachedLists checks the old lists stay visibly stale, and
// that Home and Diagnostics share one background retry (INV-11, INV-15).
func TestReconnectWithCachedLists(t *testing.T) {
	a, c := recoveryApp(t)
	s := realSnapshot()
	s.Daemon.Capabilities["fullSync"] = true
	c.report(syncd.ConnectionConnected, false, s)
	tt := ui.NewTester(a.view, 960, 640)
	defer tt.Close()
	tt.Frame()
	s.Daemon.Connected = false
	c.report(syncd.ConnectionBusy, true, s)
	tt.Frame()
	if !tt.HasText(s.Folders[0].Name) || !tt.HasText(L.DisconnectedBanner()) || tt.HasText(L.FolderUpToDate()) {
		t.Fatal("lost a cached folder or presented it as current")
	}
	if b, ok := tt.AccessByRole(ui.RoleButton, L.ActionCheckNow()); !ok || !b.Disabled {
		t.Fatal("a disconnected folder can be checked")
	}
	clickRole(t, tt, ui.RoleButton, L.ActionReconnect())
	tt.Frame()
	clickRole(t, tt, ui.RoleButton, L.PageDiagnostics())
	tt.Frame()
	if b, ok := tt.AccessByRole(ui.RoleButton, L.ActionReconnect()); !ok || !b.Disabled {
		t.Fatal("Diagnostics did not inherit the pending retry")
	}
	clickRole(t, tt, ui.RoleButton, L.ActionReconnect())
	if c.retries != 0 || len(c.work) != 1 {
		t.Fatalf("retry blocked or duplicated: %d calls and %d queued", c.retries, len(c.work))
	}
	c.err = errors.New(`launch C:\private\profile\service.exe failed`)
	c.work[0]()
	tt.Frame()
	if c.retries != 1 || !tt.HasText(L.ServiceRetryFailed()) || strings.Contains(strings.Join(tt.Texts(), " "), "private") {
		t.Fatal("a failed retry leaked its error or did not explain the failure")
	}
	c.report(syncd.ConnectionConnected, false, realSnapshot())
	if len(c.work) != 2 {
		t.Fatal("the open Diagnostics page did not request a fresh reading")
	}
	c.work[1]()
	tt.Frame()
	if !tt.HasText("reading-1") || tt.HasText(L.ActionReconnect()) || tt.HasText(L.ServiceRetryFailed()) || tt.HasText(L.DisconnectedBanner()) {
		t.Fatal("status or counters did not follow recovery")
	}
	uitest.AssertReactive(t, tt)
}

// TestCachedActivity checks that losing SyncD never reads as a new probe,
// a sign-in confirmation, or a transfer still in progress (INV-15).
func TestCachedActivity(t *testing.T) {
	a, c := recoveryApp(t)
	s := realSnapshot()
	s.Folders[0].Hydrating = true
	s.Networks[0].RequestedEndpointID = s.Endpoints[1].ID
	c.report(syncd.ConnectionConnected, false, s)
	a.page = pageActivity
	tt := ui.NewTester(a.view, 1200, 780)
	defer tt.Close()
	tt.Frame()
	if !tt.HasText(L.HappeningNow()) {
		t.Fatal("a live transfer is missing")
	}
	s.Daemon.Connected = false
	c.report(syncd.ConnectionFailed, true, s)
	for _, pg := range []page{pageActivity, pageOverview, pageFolders, pageNetwork} {
		a.page = pg
		a.changed()
		tt.Frame()
		if !tt.HasText(L.DisconnectedBanner()) || !tt.HasText(L.ActionReconnect()) {
			t.Errorf("page %d has no way to recover", pg)
		}
		for _, live := range []string{L.HappeningNow(), L.SignedIn(), L.EndpointSwitchingTo(), L.Unreachable(), L.NoAddressInUse()} {
			if tt.HasText(live) {
				t.Errorf("page %d reports %q on a lost pipe", pg, live)
			}
		}
	}
	uitest.AssertReactive(t, tt)
}

// TestDiagnosticRestart ignores an old reading even when the new connection
// becomes healthy while its Diagnostics request is still outstanding (B08).
func TestDiagnosticRestart(t *testing.T) {
	a, c := recoveryApp(t)
	c.report(syncd.ConnectionWithoutState, true, syncd.Snapshot{Daemon: syncd.Daemon{StartupState: syncd.StartupDiagnostic}})
	tt := ui.NewTester(a.view, 960, 640)
	defer tt.Close()
	tt.Frame()
	clickRole(t, tt, ui.RoleButton, L.PageDiagnostics())
	tt.Frame()
	clickRole(t, tt, ui.RoleButton, L.ActionRestartService())
	tt.Frame()
	if b, ok := tt.AccessByRole(ui.RoleButton, L.ActionRestartService()); !ok || !b.Disabled {
		t.Fatal("a second restart was offered while the first was pending")
	}
	clickRole(t, tt, ui.RoleButton, L.ActionRestartService())
	if len(c.work) != 2 || c.retries != 0 {
		t.Fatal("diagnostic reading and restart must run off the UI thread")
	}
	c.work[1]()
	if c.retries != 1 {
		t.Fatal("restart did not go through RetryConnection")
	}
	c.report(syncd.ConnectionStarting, false, c.s)
	c.report(syncd.ConnectionConnected, false, realSnapshot())
	c.work[0]()
	tt.Frame()
	if tt.HasText("reading-1") || len(c.work) != 3 {
		t.Fatal("a late reading from the previous session replaced or suppressed the new one")
	}
	c.work[2]()
	c.report(syncd.ConnectionConnected, false, realSnapshot())
	tt.Frame()
	if !tt.HasText("reading-2") || len(c.work) != 3 || tt.HasText(L.ActionRestartService()) {
		t.Fatal("recovery should refresh once and remove the restart action")
	}
	uitest.AssertReactive(t, tt)
}

// TestRetryAfterStatusChange prevents an old click from restarting a different
// service or overriding a stop while the worker was queued (INV-11).
func TestRetryAfterStatusChange(t *testing.T) {
	a, c := recoveryApp(t)
	c.report(syncd.ConnectionNotRunning, true, syncd.Snapshot{})
	tt := ui.NewTester(a.view, 960, 640)
	defer tt.Close()
	tt.Frame()
	clickRole(t, tt, ui.RoleButton, L.ActionRetryStartup())
	c.report(syncd.ConnectionWithoutState, true, syncd.Snapshot{Daemon: syncd.Daemon{StartupState: syncd.StartupDiagnostic}})
	c.work[0]()
	tt.Frame()
	clickRole(t, tt, ui.RoleButton, L.ActionRestartService())
	c.report(syncd.ConnectionStopped, false, c.s)
	c.work[1]()
	tt.Frame()
	if c.retries != 0 || tt.HasText(L.ActionRestartService()) {
		t.Fatal("a queued retry acted on a later session")
	}
	uitest.AssertReactive(t, tt)
}

// TestSetupChoicesAfterRestart keeps the user's draft while SyncD cannot
// provide lists, including a remote folder that is off by default (INV-15).
func TestSetupChoicesAfterRestart(t *testing.T) {
	a, c := recoveryApp(t)
	s := realSnapshot()
	s.Daemon.Capabilities["fullSync"] = true
	c.report(syncd.ConnectionConnected, false, s)
	a.startAddFolders(s.Accounts[0].ID)
	c.work[0]()
	tt := ui.NewTester(a.view, 960, 640)
	defer tt.Close()
	tt.Frame()
	clickRole(t, tt, ui.RoleCheckBox, "Photos")
	clickRole(t, tt, ui.RoleCheckBox, "Work")
	c.report(syncd.ConnectionWithoutState, true, syncd.Snapshot{Daemon: syncd.Daemon{StartupState: syncd.StartupDatabaseUnavailable}})
	tt.Frame()
	if tt.HasText(L.ActionStartSyncing()) || !tt.HasText(L.StartupDatabase()) {
		t.Fatal("setup still offers to start syncing with no state")
	}
	shoot(t, tt, "recovery-folders-restart")
	clickRole(t, tt, ui.RoleButton, L.ActionRestartService())
	c.work[1]()
	c.report(syncd.ConnectionConnected, false, s)
	tt.Frame()
	for name, selected := range map[string]bool{"Photos": false, "Work": true} {
		if b, ok := tt.AccessByRole(ui.RoleCheckBox, name); !ok || b.Checked != selected {
			t.Fatalf("lost the selection for %s after a restart", name)
		}
	}
	uitest.AssertReactive(t, tt)
}

// TestDisconnectDuringDialog requires a new confirmation after a disconnect
// and keeps typed address information while SyncD commands are unavailable (INV-11).
func TestDisconnectDuringDialog(t *testing.T) {
	a, c := recoveryApp(t)
	s := realSnapshot()
	s.Daemon.ProtocolMinor = 12
	c.report(syncd.ConnectionConnected, false, s)
	a.page = pageNetwork
	a.openRename(s.Endpoints[0])
	tt := ui.NewTester(a.view, 1200, 780)
	defer tt.Close()
	tt.Frame()
	tt.Type("Local")
	draft, _ := tt.AccessByRole(ui.RoleTextField, L.FieldName())
	if !strings.Contains(draft.Value, "Local") {
		t.Fatal("rename did not receive keyboard input")
	}
	s.Daemon.Connected = false
	c.report(syncd.ConnectionBusy, true, s)
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	if b, ok := tt.AccessByRole(ui.RoleButton, L.ActionSave()); !ok || !b.Disabled || len(c.work) != 0 {
		t.Error("a disconnected rename could be submitted")
	}
	s.Daemon.Connected = true
	c.report(syncd.ConnectionConnected, false, s)
	tt.Frame()
	if field, ok := tt.AccessByRole(ui.RoleTextField, L.FieldName()); !ok || field.Value != draft.Value {
		t.Fatal("lost the rename draft")
	}
	tt.Key(0, ui.KeyEscape)
	a.act(a.openAddAddress)()
	a.addr.url.Set("https://other.example.invalid")
	tt.Frame()
	tt.ClickAt(ui.Point{X: 12, Y: 180})
	tt.Frame()
	if field, ok := tt.AccessByRole(ui.RoleTextField, L.FieldAddress()); !ok || field.Value != "https://other.example.invalid" {
		t.Fatal("a backdrop click discarded the typed address")
	}
	shoot(t, tt, "recovery-address-dialog")
	s.Daemon.Connected = false
	c.report(syncd.ConnectionBusy, true, s)
	tt.Frame()
	if b, ok := tt.AccessByRole(ui.RoleButton, L.ActionCheckAddress()); !ok || !b.Disabled {
		t.Error("a disconnected address could be staged")
	}
	tt.Key(0, ui.KeyEscape)
	s.Daemon.Connected = true
	c.report(syncd.ConnectionConnected, false, s)
	a.ask(L.ConfirmRemoveAddressTitle(s.Endpoints[1].Name), L.ConfirmRemoveAddressBody(), L.ActionRemove(), func() { t.Error("used a stale confirmation") })
	a.changed()
	tt.Frame()
	if !tt.HasText(L.ActionRemove()) {
		t.Fatal("the confirmation did not open")
	}
	s.Daemon.Connected = false
	c.report(syncd.ConnectionBusy, true, s)
	tt.Frame()
	if tt.HasText(L.ActionRemove()) {
		t.Error("a stale confirmation survived a disconnect")
	}
	uitest.AssertReactive(t, tt)
}

// TestAddressReviewAfterReconnect keeps the draft, but requires a fresh check
// and approval even if an earlier check finishes after recovery (INV-03, INV-14).
func TestAddressReviewAfterReconnect(t *testing.T) {
	a, c := recoveryApp(t)
	s := realSnapshot()
	c.report(syncd.ConnectionConnected, false, s)
	a.page = pageNetwork
	a.openAddAddress()
	const url = "https://other.example.invalid"
	a.addr.url.Set(url)
	tt := ui.NewTester(a.view, 1200, 960)
	defer tt.Close()
	tt.Frame()
	check := func() {
		t.Helper()
		clickRole(t, tt, ui.RoleButton, L.ActionCheckAddress())
		c.work[len(c.work)-1]()
		tt.Frame()
		clickRole(t, tt, ui.RoleCheckBox, L.ApproveCheck(accountName(s.Accounts[0])))
		tt.Frame()
		if b, ok := tt.AccessByRole(ui.RoleButton, L.ActionApproveVerify()); !ok || b.Disabled {
			t.Fatal("a checked address cannot be approved")
		}
	}
	check()
	// INV-03: returning to edit preserves the address and revokes consent.
	clickRole(t, tt, ui.RoleButton, L.AddressEditing())
	tt.Frame()
	if input, ok := tt.AccessByRole(ui.RoleTextField, L.FieldAddress()); !ok || input.Value != url {
		t.Fatal("editing lost the staged address")
	}
	clickRole(t, tt, ui.RoleButton, L.ActionCheckAddress())
	c.work[len(c.work)-1]()
	tt.Frame()
	if b, ok := tt.AccessByRole(ui.RoleButton, L.ActionApproveVerify()); !ok || !b.Disabled {
		t.Fatal("a second check reused earlier consent")
	}
	for _, delayed := range []bool{false, true} {
		if delayed {
			clickRole(t, tt, ui.RoleButton, L.ActionCheckAddress())
		}
		s.Daemon.Connected = false
		c.report(syncd.ConnectionBusy, true, s)
		tt.Frame()
		if b, ok := tt.AccessByRole(ui.RoleButton, L.ActionApproveVerify()); ok && !b.Disabled {
			t.Fatal("approval is enabled while disconnected")
		}
		s.Daemon.Connected = true
		c.report(syncd.ConnectionConnected, false, s)
		if delayed {
			c.work[len(c.work)-1]()
		}
		tt.Frame()
		if field, ok := tt.AccessByRole(ui.RoleTextField, L.FieldAddress()); !ok || field.Value != url || !tt.HasText(L.ActionCheckAddress()) || tt.HasText(L.ActionApproveVerify()) {
			t.Fatalf("reconnect lost the draft or reused a previous check (delayed %v)", delayed)
		}
	}
	check()
	uitest.AssertReactive(t, tt)
}

// TestConnectionViews keeps a typed server address through a failed local
// connection, then follows the live bootstrap in all four languages (INV-11).
func TestConnectionViews(t *testing.T) {
	for _, lang := range preferenceLanguages() {
		for _, size := range []ui.Size{{Width: 960, Height: 640}, {Width: 1280, Height: 800}} {
			name := fmt.Sprintf("recovery-%s-%.0f", lang, size.Width)
			t.Run(name, func(t *testing.T) {
				i18n.SetLocaleFunc(func() string { return lang })
				defer i18n.SetLocaleFunc(nil)
				a, c := recoveryApp(t)
				a.prefs.NavLayout = navTabs
				c.report(syncd.ConnectionPermission, true, syncd.Snapshot{})
				tt := ui.NewTester(a.view, size.Width, size.Height)
				defer tt.Close()
				tt.SetLocale(lang)
				tt.SetDark(size.Width > 960)
				tt.Frame()
				if err := tt.Click(L.ActionRetryStartup()); err != nil {
					t.Fatal(err)
				}
				if len(c.work) != 1 || c.retries != 0 {
					t.Fatal("startup retry ran inline or was not queued")
				}
				c.work[0]()
				tt.Frame()
				shoot(t, tt, name+"-status")
				maxButton, visible := tt.Find(L.WindowMaximize())
				if chrome.OwnWindowButtons && (!visible || tt.MaximizeButton() != maxButton) {
					t.Fatal("status pane has no maximize hit target with top tabs selected")
				}
				clickRole(t, tt, ui.RoleButton, L.PageDiagnostics())
				tt.Frame()
				if rect, ok := tt.Find(L.WindowMaximize()); chrome.OwnWindowButtons && (!ok || rect != maxButton || tt.MaximizeButton() != rect) {
					t.Fatal("the caption moved when Diagnostics opened")
				}
				for _, label := range []string{L.ActionRefresh(), L.ActionExport()} {
					if b, ok := tt.AccessByRole(ui.RoleButton, label); !ok || !b.Disabled {
						t.Fatalf("disconnected diagnostics allows %q", label)
					}
				}
				shoot(t, tt, name+"-diagnostics")
				for _, action := range []string{L.ActionRetryStartup(), L.ActionReconnect(), L.ActionRestartService()} {
					a.settings.query.Set(action)
					tt.Frame()
					// Match the navigation controls. A page name can also occur in the service's permission hint.
					_, found := tt.AccessByRole(ui.RoleButton, L.SyncServiceRow())
					_, general := tt.AccessByRole(ui.RoleButton, L.PageGeneral())
					if !found || general || !tt.HasExactText(L.PageDiagnostics()) || tt.HasExactText(L.NoSettingsFound()) {
						t.Fatalf("settings search did not find Diagnostics for %q", action)
					}
				}
				a.settings.query.Set("")
				tt.Key(0, ui.KeyEscape)
				first := c.Mock.Snapshot()
				c.report(syncd.ConnectionConnected, false, first)
				tt.Frame()
				const server = "cloud.example.invalid"
				tt.Type(server)
				first.Daemon.Connected = false
				c.report(syncd.ConnectionRefused, true, first)
				tt.Frame()
				if !tt.Focused(L.ServerAddressLabel()) || !tt.HasText(L.ServiceRefused()) {
					t.Fatal("disconnect replaced the focused field or lost its guidance")
				}
				tt.Key(0, ui.KeyEnter)
				if len(c.work) != 1 {
					t.Fatal("Enter submitted a sign-in while disconnected")
				}
				if b, ok := tt.AccessByRole(ui.RoleButton, L.ActionContinue()); !ok || !b.Disabled {
					t.Fatal("sign-in enabled without a connection")
				}
				shoot(t, tt, name+"-setup")
				if err := tt.Click(L.ActionReconnect()); err != nil {
					t.Fatal(err)
				}
				if len(c.work) != 2 {
					t.Fatal("setup did not queue a retry")
				}
				c.work[1]()
				c.report(syncd.ConnectionWithoutState, true, syncd.Snapshot{Daemon: syncd.Daemon{StartupState: syncd.StartupDiagnostic}})
				tt.Frame()
				if field, ok := tt.AccessByRole(ui.RoleTextField, L.ServerAddressLabel()); !ok || field.Value != server || !tt.HasText(L.ActionRestartService()) {
					t.Fatal("a diagnostic bootstrap discarded the pending setup")
				}
				shoot(t, tt, name+"-setup-restart")
				first.Daemon.Connected = true
				c.report(syncd.ConnectionConnected, false, first)
				tt.Frame()
				if b, ok := tt.AccessByRole(ui.RoleButton, L.ActionContinue()); !ok || b.Disabled || a.setup.server.Peek() != server || tt.HasText(L.ActionReconnect()) {
					t.Fatal("setup did not recover with the typed address")
				}
				c.report(syncd.ConnectionConnected, false, realSnapshot())
				tt.Frame()
				stale := realSnapshot()
				stale.Daemon.Connected = false
				c.report(syncd.ConnectionPermission, true, stale)
				tt.Frame()
				if !tt.HasText(L.DisconnectedBanner()) || !tt.HasText(L.ServicePermission()) {
					t.Fatal("the lost connection has no guidance above the cached lists")
				}
				shoot(t, tt, name+"-banner")
				for _, nav := range []chrome.Layout{chrome.TopTabs, chrome.Sidebar, chrome.Rail} {
					switch nav {
					case chrome.Sidebar:
						a.prefs.NavLayout = navSidebar
						a.changed()
					case chrome.Rail:
						clickRole(t, tt, ui.RoleButton, L.SidebarHide())
					}
					tt.Frame()
					if nav == chrome.Rail {
						if _, ok := tt.AccessByRole(ui.RoleButton, L.SidebarShow()); !ok || !tt.HasText(L.ActionReconnect()) {
							t.Fatal("folding the sidebar lost the rail or the recovery action")
						}
					}
					if nav != chrome.TopTabs {
						shoot(t, tt, name+"-"+string(nav))
					}
					caption := tt.MaximizeButton()
					clickRole(t, tt, ui.RoleButton, L.PageDiagnostics())
					tt.Frame()
					if rect, ok := tt.Find(L.WindowMaximize()); chrome.OwnWindowButtons && (!ok || rect != caption || tt.MaximizeButton() != rect) {
						t.Fatalf("%q caption moved under the sheet, before %v, after %v, hit target %v", nav, caption, rect, tt.MaximizeButton())
					}
					if chrome.OwnWindowButtons {
						for _, label := range []string{L.WindowMinimize(), L.WindowMaximize(), L.WindowClose(), L.CloseSettings()} {
							count := 0
							for _, node := range tt.AccessAll() {
								if node.Role == ui.RoleButton && node.Name == label {
									count++
								}
							}
							if count != 1 {
								t.Fatalf("%q: expected one accessible %q button, got %d", nav, label, count)
							}
						}
					}
					tt.Key(0, ui.KeyEscape)
					tt.Frame()
					if chrome.OwnWindowButtons && tt.MaximizeButton() != caption {
						t.Fatalf("%q: Escape lost the native maximize target (INV-11)", nav)
					}
				}
				uitest.AssertReactive(t, tt)
			})
		}
	}
}
