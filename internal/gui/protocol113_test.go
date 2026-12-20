package gui

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/YuanZhe-99/Nextcloud-MyGo/internal/syncd"
	L "github.com/YuanZhe-99/Nextcloud-MyGo/locales"
)

// TestQuarantinedEndpointReverify proves a blocked/quarantined address offers
// an inline Verify again button that triggers VerifyEndpoint (protocol 1.13).
func TestQuarantinedEndpointReverify(t *testing.T) {
	a, m := testApp(t, true)
	a.page = pageNetwork
	tt := ui.NewTester(a.view, 1200, 1100)
	tt.Frame()
	if !tt.HasText(L.ActionVerifyAgain()) {
		t.Fatal("quarantined address does not show inline Verify again button")
	}
	shoot(t, tt, "network-reverify-centered")
	if err := tt.Click(L.ActionVerifyAgain()); err != nil {
		t.Fatalf("click Verify again: %v", err)
	}
	tt.Frame()
	var nas syncd.Endpoint
	for _, e := range m.Snapshot().Endpoints {
		if e.ID == "e-nas" {
			nas = e
			break
		}
	}
	if nas.Verified == syncd.VerifyFailed {
		t.Fatal("Verify again did not trigger re-verification on quarantined address")
	}
}

// TestSyncDynamicsProjection verifies live rate, transferred bytes, queued,
// hydrating, and lastSync rendering across Overview and Activity (protocol 1.13).
func TestSyncDynamicsProjection(t *testing.T) {
	a, _ := testApp(t, true)
	now := time.Now()
	s := a.snap
	s.Daemon.CheckedAt = now.Add(-2 * time.Minute)
	for i := range s.Folders {
		switch s.Folders[i].ID {
		case "f-projects":
			s.Folders[i].State = syncd.FolderSyncing
			s.Folders[i].Phase = syncd.PhaseUploading
			s.Folders[i].FilesDone = 4
			s.Folders[i].TransferredBytes = 24_500_000
			s.Folders[i].BytesPerSecond = 4_200_000
		case "f-docs":
			s.Folders[i].ReasonCode = ""
			s.Folders[i].State = syncd.FolderUpToDate
			s.Folders[i].Queued = true
		case "f-photos":
			s.Folders[i].State = syncd.FolderUpToDate
			s.Folders[i].Hydrating = true
		}
	}
	a.snap = s

	if got := rateDetail(s.Folders[1]); !strings.Contains(got, "MB/s") || !strings.Contains(got, "24.5 MB") {
		t.Fatalf("unexpected rateDetail: %q", got)
	}

	a.page = pageOverview
	tt := ui.NewTester(a.view, 1200, 780)
	tt.Frame()
	if !tt.HasText("4.2 MB/s") {
		t.Fatal("Overview does not show live transfer rate")
	}
	if !tt.HasText(L.FolderQueued()) {
		t.Fatal("Overview does not show queued folder state")
	}
	if !tt.HasText(L.FolderHydrating()) {
		t.Fatal("Overview does not show hydrating folder state")
	}
	shoot(t, tt, "overview-sync-dynamics")

	a.page = pageActivity
	a.changed()
	tt.Frame()
	if !tt.HasText(L.HappeningNow()) {
		t.Fatal("Activity does not show Happening now section for active folders")
	}
	shoot(t, tt, "activity-happening-now")
}

// liveClient is a snapshot that changes as SyncD's would, told to the
// interface through Subscribe; it counts VerifyEndpoint calls, and its
// verify runs the given step instead.
type liveClient struct {
	*syncd.Mock
	s        syncd.Snapshot
	subs     []func()
	verifies int
	verify   func(id string) error
}

// Snapshot isolates the address list just like Remote. A verification worker
// can change an endpoint while the UI still displays the previous snapshot.
func (c *liveClient) Snapshot() syncd.Snapshot {
	s := c.s
	s.Endpoints = slices.Clone(s.Endpoints)
	return s
}

func (c *liveClient) Subscribe(fn func()) func() {
	c.subs = append(c.subs, fn)
	return func() {}
}

func (c *liveClient) VerifyEndpoint(id string) error {
	c.verifies++
	if c.verify != nil {
		return c.verify(id)
	}
	return nil
}

// publish replaces the snapshot and tells the subscribers, as an event or
// a bootstrap after a reconnect does.
func (c *liveClient) publish(edit func(*syncd.Snapshot)) {
	edit(&c.s)
	for _, fn := range c.subs {
		fn()
	}
}

// liveApp is the interface over a liveClient, on its Network page.
func liveApp(t *testing.T, s syncd.Snapshot) (*App, *liveClient) {
	t.Helper()
	c := &liveClient{Mock: syncd.NewMock(false, nil), s: s}
	a := inlineApp(t, c, "")
	a.page = pageNetwork
	return a, c
}

// setEndpoint edits one address of a snapshot.
func setEndpoint(s *syncd.Snapshot, id string, edit func(*syncd.Endpoint)) {
	for i := range s.Endpoints {
		if s.Endpoints[i].ID == id {
			edit(&s.Endpoints[i])
		}
	}
}

// verifiedNow is an address SyncD has just verified.
func verifiedNow(e *syncd.Endpoint) {
	e.Verified, e.Blocked, e.BlockedReason, e.Reachable = syncd.VerifyVerified, false, "", true
}

// TestAutomaticVerificationShown: an address SyncD verifies by itself
// (B09/B10) turns from waiting to verified on its card as the snapshot
// says so, through an event or after a reconnect, and the interface never
// asks SyncD to verify it (no polling of endpoints.verify). INV-04: while
// it waits it is not offered for use; INV-15: while SyncD is away the
// card does not read as usable.
func TestAutomaticVerificationShown(t *testing.T) {
	for _, reconnect := range []bool{false, true} {
		a, c := liveApp(t, realSnapshot())
		tt := ui.NewTester(a.view, 1200, 780)
		tt.Frame()
		if !tt.HasText(L.TrustPending()) || !tt.HasText(L.ActionVerifyNow()) {
			t.Fatal("an address waiting for verification does not say so, or offers no Verify")
		}
		if reconnect {
			c.publish(func(s *syncd.Snapshot) {
				s.Daemon.Connected = false
				for i := range s.Endpoints {
					s.Endpoints[i].Reachable, s.Endpoints[i].InUse = false, false
				}
			})
			tt.Frame()
			if !tt.HasText(L.TrustPending()) {
				t.Fatal("a disconnect forgot that the address waits")
			}
			c.publish(func(s *syncd.Snapshot) {
				*s = realSnapshot()
				setEndpoint(s, "ep-alt", verifiedNow)
			})
		} else {
			c.publish(func(s *syncd.Snapshot) { setEndpoint(s, "ep-alt", verifiedNow) })
		}
		tt.Frame()
		if tt.HasText(L.TrustPending()) || tt.HasText(L.ActionVerifyNow()) {
			t.Fatalf("reconnect %v: the verified address still reads as waiting", reconnect)
		}
		if !tt.HasText(L.ActionUseThis()) {
			t.Fatalf("reconnect %v: the verified address is not offered for use", reconnect)
		}
		for range 3 {
			tt.Frame()
		}
		if c.verifies != 0 {
			t.Fatalf("reconnect %v: the interface asked SyncD to verify %d times", reconnect, c.verifies)
		}
	}
}

// TestStaleVerifyReceipt: a manual Verify whose operation ends in failure
// after SyncD's own verification already succeeded does not say it
// failed, nor change what the card shows: the snapshot is newer than the
// receipt.
func TestStaleVerifyReceipt(t *testing.T) {
	a, c := liveApp(t, realSnapshot())
	previous := a.snap
	c.verify = func(string) error {
		c.publish(func(s *syncd.Snapshot) { setEndpoint(s, "ep-alt", verifiedNow) })
		return syncd.ErrRefused
	}
	// Work runs off the main thread and comes back to it, as in the app, so
	// the toasts can be watched as they come.
	main := make(chan func(), 16)
	a.async = func(fn func()) { go fn() }
	a.later = func(fn func()) { main <- fn }
	tt := ui.NewTester(a.view, 1200, 780)
	tt.Frame()
	if err := tt.Click(L.ActionVerifyNow()); err != nil {
		t.Fatal(err)
	}
	want, failure := L.ToastAddressVerified("Alternate"), errText(syncd.ErrRefused)
	for a.toast != want {
		select {
		case fn := <-main:
			fn()
			a.changed()
			if a.toast == failure {
				t.Fatalf("the old failure was shown over the newer state: %q", a.toast)
			}
		case <-time.After(3 * time.Second):
			t.Fatalf("Verify ended without a word; the toast is %q", a.toast)
		}
	}
	tt.Frame()
	if c.verifies != 1 {
		t.Fatalf("Verify asked SyncD %d times", c.verifies)
	}
	if e, _ := previous.Endpoint("ep-alt"); e.Verified != syncd.VerifyPending {
		t.Fatal("the worker mutated the previous snapshot while the UI was displaying it")
	}
	if tt.HasText(L.TrustPending()) || !tt.HasText(L.ActionUseThis()) {
		t.Fatal("the card does not show the verified address")
	}
}

// TestTrustStatesDistinct: waiting for verification, a refused sign-in and
// a security quarantine read as three different states; only the
// quarantine is a hard block shown as one (INV-04), and a refused sign-in
// is not one.
func TestTrustStatesDistinct(t *testing.T) {
	s := realSnapshot()
	s.Endpoints = append(s.Endpoints,
		syncd.Endpoint{ID: "ep-auth", AccountID: "acc", Name: "Office", Kind: syncd.KindInternet, URL: "https://office.example.invalid", Approved: true, Verified: syncd.VerifyFailed, Blocked: true, BlockedReason: "AUTH_REQUIRED"},
		syncd.Endpoint{ID: "ep-tls", AccountID: "acc", Name: "Lab", Kind: syncd.KindInternet, URL: "https://lab.example.invalid", Approved: true, Verified: syncd.VerifyFailed, Blocked: true, BlockedReason: "TLS_ERROR"})
	for _, e := range s.Endpoints {
		if got := quarantined(e); got != (e.ID == "ep-tls") {
			t.Errorf("%s: quarantined %v", e.ID, got)
		}
		if got := signInRefused(e); got != (e.ID == "ep-auth") {
			t.Errorf("%s: sign-in refused %v", e.ID, got)
		}
	}
	a, c := liveApp(t, s)
	tt := ui.NewTester(a.view, 1200, 900)
	tt.Frame()
	for _, want := range []string{L.TrustPending(), L.TrustSignIn(), L.BlockedSignIn(), L.BlockedTLS(), L.ActionVerifyAgain()} {
		if !tt.HasText(want) {
			t.Errorf("the Network page does not show %q", want)
		}
	}
	shoot(t, tt, "network-trust-states")
	if c.verifies != 0 {
		t.Fatalf("showing the states asked SyncD to verify %d times", c.verifies)
	}
}
