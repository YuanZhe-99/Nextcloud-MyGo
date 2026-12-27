package main

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"

	L "github.com/YuanZhe-99/Nextcloud-MyGo/locales"
)

// TestElevationChecks covers the guards against an elevated app (0.1.2's
// setup had no manifest, so Windows elevated it and the app it started): a
// process reads as elevated exactly as its token says, one that is gone
// does not, and a process without an elevated token is never refused as
// elevated itself.
func TestElevationChecks(t *testing.T) {
	self := windows.GetCurrentProcessToken().IsElevated()
	if runsElevated(process{pid: uint32(os.Getpid())}) != self {
		t.Fatal("this process's elevation was misread")
	}
	if runsElevated(process{pid: 0xfffffffc}) || elevatedApp([]process{{pid: 0xfffffffc}}) {
		t.Fatal("a process that is gone was taken as elevated")
	}
	if elevatedApp([]process{{pid: uint32(os.Getpid())}}) {
		t.Fatal("a process at setup's own level was refused")
	}
	if !self && elevatedByUAC() {
		t.Fatal("a process without an elevated token was refused as elevated")
	}
}

// TestSyncRoots reads this user's real sync root registrations (read-only):
// every one listed is a Nextcloud-MyGo root of this user's SID, never the
// official client's.
func TestSyncRoots(t *testing.T) {
	sid, err := userSID()
	if err != nil || !strings.HasPrefix(sid, "S-1-") {
		t.Fatalf("userSID = %q, %v", sid, err)
	}
	roots, err := syncRoots(sid)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range roots {
		if !strings.HasPrefix(r.id, "Nextcloud-MyGo!"+sid+"!") || r.account == "" {
			t.Errorf("listed %+v", r)
		}
	}
	t.Logf("%d Nextcloud-MyGo sync root(s) registered for this user", len(roots))
}

// TestRemoveAllUnderAppData checks that -remove-user-data removes a non-empty
// settings folder directly under %APPDATA% (packaging.md, uninstall). Go's
// os.RemoveAll failed there on a Windows 11 build with "openfdat ...: too many
// levels of symbolic links", so the uninstall kept the settings and exited 1.
func TestRemoveAllUnderAppData(t *testing.T) {
	config, err := os.UserConfigDir()
	if err != nil {
		t.Skip(err)
	}
	suffix := make([]byte, 6)
	rand.Read(suffix)
	dir := filepath.Join(config, "Nextcloud-MyGo-removetest-"+hex.EncodeToString(suffix))
	t.Cleanup(func() { removeTree(dir) })
	for _, f := range []string{"gui.json", filepath.Join("nested", "window-state.json")} {
		p := filepath.Join(dir, f)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("{}"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := removeAll(dir); err != nil {
		t.Fatalf("removeAll: %v", err)
	}
	if _, err := os.Lstat(dir); !os.IsNotExist(err) {
		t.Fatalf("folder still there: %v", err)
	}
	if err := removeAll(dir); err != nil {
		t.Fatalf("removing a missing folder: %v", err)
	}
}

// TestSetupLocale covers regional and script variants and the standalone fallback.
func TestSetupLocale(t *testing.T) {
	for _, tc := range []struct {
		preferred []string
		want      string
	}{
		{[]string{"zh-SG"}, "zh-Hans"}, {[]string{"zh-HK"}, "zh-Hant"}, {[]string{"zh-MO"}, "zh-Hant"}, {[]string{"zh-Hans-TW"}, "zh-Hans"}, {[]string{"fr-FR", "ja-JP"}, "ja"}, {nil, "en"}, {[]string{"fr"}, "en"},
	} {
		if got := setupLocale(tc.preferred); got != tc.want {
			t.Errorf("%v matched %s, want %s", tc.preferred, got, tc.want)
		}
	}
}

// TestSetupRecovery keeps INV-13 deletion holds distinct from a busy sync or a generic failure.
func TestSetupRecovery(t *testing.T) {
	for _, lang := range []string{"en", "zh-Hans", "zh-Hant", "ja"} {
		m := L.In(lang)
		if setupFailure(m, taskInstall, fmt.Errorf("%w", errDeletionPending)) != m.InstallerReview() || setupFailure(m, taskInstall, errNotQuiet) != m.InstallerBusy() {
			t.Errorf("%s: lost update refusal", lang)
		}
		if strings.Contains(setupFailure(m, taskInstall, fmt.Errorf("private-detail")), "private-detail") {
			t.Error("diagnostic data reached setup")
		}
	}
}
