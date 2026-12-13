package release

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// makeFakeMacApp creates a minimal valid Nextcloud MyGo.app bundle for testing
// symlink-preserving zip signing, extraction, and atomic bundle replacement.
func makeFakeMacApp(t *testing.T, root, ver, arch string, schema int) string {
	t.Helper()
	app := filepath.Join(root, updateAppName)
	macos := filepath.Join(app, "Contents", "MacOS")
	res := filepath.Join(app, "Contents", "Resources")
	fwVer := filepath.Join(app, "Contents", "Frameworks", "QtCore.framework", "Versions", "A")
	for _, d := range []string{macos, res, fwVer} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(macos, "Nextcloud-MyGo"), []byte("ui-"+ver), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(macos, "nextcloud-mygo-syncd"), []byte("syncd-"+ver), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(fwVer, "QtCore"), []byte("qtcore-"+ver), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("A", filepath.Join(app, "Contents", "Frameworks", "QtCore.framework", "Versions", "Current")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("Versions/Current/QtCore", filepath.Join(app, "Contents", "Frameworks", "QtCore.framework", "QtCore")); err != nil {
		t.Fatal(err)
	}
	m := Manifest{
		Product:   "Nextcloud-MyGo",
		OS:        "darwin",
		Version:   ver,
		Arch:      arch,
		TestBuild: true,
		UI:        Half{Executable: "Contents/MacOS/Nextcloud-MyGo", Protocol: Protocol{Major: 1, Minor: 13}},
		SyncD:     Half{Executable: "Contents/MacOS/nextcloud-mygo-syncd", Protocol: Protocol{Major: 1, Minor: 13}, ControlSchema: schema},
	}
	b, _ := json.MarshalIndent(m, "", "  ")
	if err := os.WriteFile(filepath.Join(res, ManifestName), b, 0o644); err != nil {
		t.Fatal(err)
	}
	return app
}

// TestMacUpdateRoundtrip covers signing, verifying, extracting with preserved
// framework symlinks and executable permissions, and OS mismatch refusal.
func TestMacUpdateRoundtrip(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink creation requires Unix or Developer Mode")
	}
	key, pub := newKey(t)
	srcApp := makeFakeMacApp(t, t.TempDir(), "0.2.1", "ARM64", 13)
	feedDir := t.TempDir()
	if err := SignUpdateFor(key, "darwin", srcApp, "0.2.1", "ARM64", feedDir); err != nil {
		t.Fatalf("SignUpdateFor: %v", err)
	}
	if _, err := os.Stat(filepath.Join(feedDir, "update-darwin-arm64.json")); err != nil {
		t.Fatalf("missing macOS manifest: %v", err)
	}
	if _, err := os.Stat(filepath.Join(feedDir, "Nextcloud-MyGo-0.2.1-macos-arm64-update.zip")); err != nil {
		t.Fatalf("missing macOS archive: %v", err)
	}

	srv := httptest.NewServer(http.FileServer(http.Dir(feedDir)))
	defer srv.Close()
	ctx := context.Background()

	u, err := CheckUpdateFor(ctx, HTTPGet, srv.URL+"/", "darwin", "ARM64", "0.2.0")
	if err != nil || u == nil {
		t.Fatalf("CheckUpdateFor = %v, %v", u, err)
	}

	stage := t.TempDir()
	app, err := u.DownloadFor(ctx, HTTPGet, pub, "darwin", "ARM64", "0.2.0", stage)
	if err != nil {
		t.Fatalf("DownloadFor: %v", err)
	}
	if filepath.Base(app) != updateAppName {
		t.Fatalf("extracted bundle = %q", app)
	}
	// Executable bit preserved.
	fi, err := os.Stat(filepath.Join(app, "Contents", "MacOS", "Nextcloud-MyGo"))
	if err != nil || fi.Mode().Perm()&0o111 == 0 {
		t.Fatalf("executable mode lost: %v, %v", fi, err)
	}
	// Framework symlinks preserved.
	linkTarget, err := os.Readlink(filepath.Join(app, "Contents", "Frameworks", "QtCore.framework", "Versions", "Current"))
	if err != nil || linkTarget != "A" {
		t.Fatalf("framework symlink = %q, %v; want A", linkTarget, err)
	}
	if data, err := os.ReadFile(filepath.Join(app, "Contents", "Frameworks", "QtCore.framework", "QtCore")); err != nil || string(data) != "qtcore-0.2.1" {
		t.Fatalf("resolved framework target = %q, %v", data, err)
	}

	// Wrong OS refused even when signed by the same key.
	winFeed := t.TempDir()
	winManifest, _ := os.ReadFile(filepath.Join(feedDir, "update-darwin-arm64.json"))
	os.WriteFile(filepath.Join(winFeed, "update-windows-arm64.json"), winManifest, 0o644)
	macZip, _ := os.ReadFile(filepath.Join(feedDir, "Nextcloud-MyGo-0.2.1-macos-arm64-update.zip"))
	os.WriteFile(filepath.Join(winFeed, "Nextcloud-MyGo-0.2.1-macos-arm64-update.zip"), macZip, 0o644)
	winSrv := httptest.NewServer(http.FileServer(http.Dir(winFeed)))
	defer winSrv.Close()
	uWin, err := CheckUpdateFor(ctx, HTTPGet, winSrv.URL+"/", "windows", "ARM64", "0.2.0")
	if err != nil || uWin == nil {
		t.Fatalf("CheckUpdateFor windows = %v, %v", uWin, err)
	}
	badStage := t.TempDir()
	if _, err := uWin.DownloadFor(ctx, HTTPGet, pub, "windows", "ARM64", "0.2.0", badStage); err == nil || !strings.Contains(err.Error(), "for darwin, this is windows") {
		t.Fatalf("wrong OS error = %v", err)
	}
	if entries, _ := os.ReadDir(badStage); len(entries) != 0 {
		t.Fatalf("refused download left %v", entries)
	}
}

// TestMacUpdateRefusesEscapingSymlink verifies that even a signed archive
// containing a symlink escaping Nextcloud MyGo.app is rejected cleanly.
func TestMacUpdateRefusesEscapingSymlink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink extraction tested on Unix")
	}
	key, pub := newKey(t)
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	info, _ := json.Marshal(updateInfo{Product: "Nextcloud-MyGo", OS: "darwin", Version: "0.2.1", Arch: "ARM64"})
	w, _ := zw.CreateHeader(&zip.FileHeader{Name: updateInfoName, Method: zip.Store})
	w.Write(info)
	hdr := &zip.FileHeader{Name: updateAppName + "/Contents/escape", Method: zip.Store}
	hdr.SetMode(os.ModeSymlink | 0o777)
	w, _ = zw.CreateHeader(hdr)
	w.Write([]byte("../../../etc/passwd"))
	zw.Close()

	feedDir := t.TempDir()
	archive := UpdateArchiveNameFor("darwin", "0.2.1", "ARM64")
	os.WriteFile(filepath.Join(feedDir, archive), buf.Bytes(), 0o644)
	sum := sha256.Sum256(buf.Bytes())
	m, _ := json.Marshal(Update{
		Version:   "0.2.1",
		URL:       archive,
		Size:      int64(buf.Len()),
		Signature: base64.StdEncoding.EncodeToString(ed25519.Sign(key, sum[:])),
	})
	os.WriteFile(filepath.Join(feedDir, UpdateManifestNameFor("darwin", "ARM64")), m, 0o644)

	srv := httptest.NewServer(http.FileServer(http.Dir(feedDir)))
	defer srv.Close()
	ctx := context.Background()
	u, err := CheckUpdateFor(ctx, HTTPGet, srv.URL+"/", "darwin", "ARM64", "0.2.0")
	if err != nil || u == nil {
		t.Fatalf("CheckUpdateFor = %v, %v", u, err)
	}
	stage := t.TempDir()
	if _, err := u.DownloadFor(ctx, HTTPGet, pub, "darwin", "ARM64", "0.2.0", stage); err == nil || !strings.Contains(err.Error(), "escapes bundle root") {
		t.Fatalf("escaping symlink error = %v", err)
	}
	if entries, _ := os.ReadDir(stage); len(entries) != 0 {
		t.Fatalf("escaping symlink left %v", entries)
	}
}

// TestApplyMacUpdate tests atomic macOS .app replacement, downgrade refusal
// and Control schema downgrade refusal.
func TestApplyMacUpdate(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("macOS bundle replacement runs on darwin")
	}
	installDir := t.TempDir()
	target := makeFakeMacApp(t, installDir, "0.2.0", "ARM64", 13)
	if got := MacAppBundle(filepath.Join(target, "Contents", "MacOS", "Nextcloud-MyGo")); got != target {
		t.Fatalf("MacAppBundle = %q, want %q", got, target)
	}

	// Refuse same/older version.
	older := makeFakeMacApp(t, t.TempDir(), "0.2.0", "ARM64", 13)
	if err := ApplyMacUpdate(target, older, 0, false); err == nil || !strings.Contains(err.Error(), "not newer") {
		t.Fatalf("downgrade error = %v", err)
	}

	// Refuse Control schema downgrade.
	olderSchema := makeFakeMacApp(t, t.TempDir(), "0.2.1", "ARM64", 12)
	if err := ApplyMacUpdate(target, olderSchema, 0, false); err == nil || !strings.Contains(err.Error(), "Control schema") {
		t.Fatalf("schema downgrade error = %v", err)
	}

	// Valid upgrade swaps cleanly and preserves framework symlinks.
	newer := makeFakeMacApp(t, t.TempDir(), "0.2.1", "ARM64", 13)
	if err := ApplyMacUpdate(target, newer, 0, false); err != nil {
		t.Fatalf("ApplyMacUpdate: %v", err)
	}
	m, err := ReadMacManifest(target)
	if err != nil || m.Version != "0.2.1" {
		t.Fatalf("updated manifest = %+v, %v", m, err)
	}
	if data, err := os.ReadFile(filepath.Join(target, "Contents", "Frameworks", "QtCore.framework", "QtCore")); err != nil || string(data) != "qtcore-0.2.1" {
		t.Fatalf("updated framework = %q, %v", data, err)
	}
}
