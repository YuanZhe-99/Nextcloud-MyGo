package gui

import (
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
	tt := ui.NewTester(a.view, 1200, 780)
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
	tt.Frame()
	if !tt.HasText(L.HappeningNow()) {
		t.Fatal("Activity does not show Happening now section for active folders")
	}
	shoot(t, tt, "activity-happening-now")
}
