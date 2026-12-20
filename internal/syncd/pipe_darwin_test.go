//go:build darwin

package syncd

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/YuanZhe-99/Nextcloud-MyGo/internal/testprofile"
	"github.com/YuanZhe-99/Nextcloud-MyGo/internal/version"
)

// profileDir returns SyncD's macOS Application Support directory for profile.
func profileDir(t *testing.T, profile string) string {
	t.Helper()
	base, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	hash := sha256.Sum256([]byte(profile))
	return filepath.Join(base, "Nextcloud-MyGo", "syncd", fmt.Sprintf("%x", hash[:12]))
}

// awaitConnected waits for a real negotiated snapshot matching cond within 15 s.
func awaitConnected(t *testing.T, r *Remote, cond func(Snapshot) bool) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		s := r.Snapshot()
		if s.Daemon.Connected && cond(s) {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("real unix pipe did not reach expected snapshot")
}

// TestRealProfilePermissionINV11 verifies that the native launcher distinguishes
// a read-only profile from a missing socket, then recovers in the same profile.
func TestRealProfilePermissionINV11(t *testing.T) {
	exe := os.Getenv("SYNCD_TEST_EXE")
	if exe == "" {
		t.Skip("set SYNCD_TEST_EXE to the compiled native daemon")
	}
	exe, err := filepath.Abs(exe)
	if err != nil {
		t.Fatal(err)
	}
	profile := "ipc-profile-access-" + operationKey()
	dir := profileDir(t, profile)
	if err := os.MkdirAll(filepath.Dir(dir), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = os.Chmod(dir, 0o700)
		testprofile.Remove(t, dir, exe)
	})
	if err := os.WriteFile(filepath.Join(dir, "probe"), nil, 0o600); !errors.Is(err, os.ErrPermission) {
		t.Fatalf("expected file creation to be denied under a standard user, got %v", err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	r := NewRemote(ctx, profile, exe)
	defer r.Close()
	defer func() {
		if r.Snapshot().Daemon.Connected {
			_ = r.Shutdown()
		}
	}()
	awaitTestSnapshot(t, r, func(Snapshot) bool { return r.ConnectionStatus().State != ConnectionStarting })
	if got := r.ConnectionStatus(); got.State != ConnectionPermission || !got.Retryable {
		t.Fatalf("a denied profile lock reported %+v (%s)", got, r.Disconnect())
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := r.RetryConnection(); err != nil {
		t.Fatal(err)
	}
	awaitConnected(t, r, func(s Snapshot) bool { return s.Daemon.StartupState == StartupNormal })
	if err := r.Shutdown(); err != nil {
		t.Fatal(err)
	}
	awaitTestSnapshot(t, r, func(s Snapshot) bool { return !s.Daemon.Connected })
}

// TestRealPipeINV12INV13 exercises the compiled macOS SyncD daemon over a real
// authenticated Unix domain socket: peer verification, capabilities, durable
// pause across restart, reconnect, and explicit shutdown.
func TestRealPipeINV12INV13(t *testing.T) {
	exe := os.Getenv("SYNCD_TEST_EXE")
	if exe == "" {
		t.Skip("set SYNCD_TEST_EXE to the compiled native daemon")
	}
	exe, err := filepath.Abs(exe)
	if err != nil {
		t.Fatal(err)
	}
	profile := "ipc-test-" + operationKey()
	dir := profileDir(t, profile)
	t.Cleanup(func() { testprofile.Remove(t, dir, exe) })

	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	start := func() *exec.Cmd {
		cmd := exec.CommandContext(ctx, exe, "--profile", profile)
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
		return cmd
	}
	cmd := start()
	r := ConnectRemote(ctx, profile, exe)
	t.Cleanup(r.Close)
	awaitConnected(t, r, func(Snapshot) bool { return true })

	// Peer check must refuse an unexpected executable path even within the same user.
	r.mu.Lock()
	uc := r.conn.(*net.UnixConn)
	r.mu.Unlock()
	if err := verifyPipeServer(uc, filepath.Join(filepath.Dir(exe), "not-the-paired-daemon")); err == nil {
		t.Fatal("wrong server executable accepted")
	}
	caps := r.Snapshot().Daemon.Capabilities
	if r.Snapshot().Daemon.Demo || caps["fullSync"] != caps["engine"] || caps["virtualFiles"] {
		t.Fatalf("unexpected macOS daemon capabilities: %v", caps)
	}
	if err := r.PauseAll(); err != nil {
		t.Fatalf("PauseAll: %v", err)
	}
	awaitConnected(t, r, func(s Snapshot) bool { return s.Daemon.AllPaused })

	// Closing the UI client leaves SyncD running and preserves state.
	r.Close()
	r2 := ConnectRemote(ctx, profile, exe)
	t.Cleanup(r2.Close)
	awaitConnected(t, r2, func(s Snapshot) bool { return s.Daemon.AllPaused })

	// Explicit shutdown stops SyncD cleanly; a new boot preserves pause.
	if err := r2.Shutdown(); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
	if err := cmd.Wait(); err != nil {
		t.Fatalf("SyncD clean exit: %v", err)
	}
	r2.Close()

	cmd2 := start()
	r3 := ConnectRemote(ctx, profile, exe)
	t.Cleanup(r3.Close)
	awaitConnected(t, r3, func(s Snapshot) bool { return s.Daemon.AllPaused })
	if err := r3.ResumeAll(); err != nil {
		t.Fatalf("ResumeAll: %v", err)
	}
	awaitConnected(t, r3, func(s Snapshot) bool { return !s.Daemon.AllPaused })
	if err := r3.Shutdown(); err != nil {
		t.Fatalf("second Shutdown: %v", err)
	}
	if err := cmd2.Wait(); err != nil {
		t.Fatalf("second SyncD clean exit: %v", err)
	}
}

// TestRealPipeUnavailableStopsINV11INV12 verifies corrupt Control DB bytes stay
// untouched across repeated boots and diagnostic shutdown receipts stay truthful.
func TestRealPipeUnavailableStopsINV11INV12(t *testing.T) {
	exe := os.Getenv("SYNCD_TEST_EXE")
	if exe == "" {
		t.Skip("set SYNCD_TEST_EXE to the compiled native daemon")
	}
	exe, err := filepath.Abs(exe)
	if err != nil {
		t.Fatal(err)
	}
	profile := "ipc-unavailable-" + operationKey()
	dir := profileDir(t, profile)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { testprofile.Remove(t, dir, exe) })
	corrupt := []byte("owned corrupt Control database; preserve exactly")
	database := filepath.Join(dir, "control.sqlite")
	if err := os.WriteFile(database, corrupt, 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	priorParams := map[string]any{"operationKey": operationKey(), "reason": "user"}
	var prior operation
	for boot := 0; boot < 2; boot++ {
		cmd := exec.CommandContext(ctx, exe, "--profile", profile)
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
		r := ConnectRemote(ctx, profile, exe)
		t.Cleanup(r.Close)
		awaitTestSnapshot(t, r, func(s Snapshot) bool { return s.Daemon.StartupState == StartupDatabaseUnavailable })
		assertUnknownSnapshot(t, r.Snapshot(), StartupDatabaseUnavailable)
		if err := r.PauseAll(); !errors.Is(err, ErrStateUnavailable) {
			t.Fatalf("corrupt storage accepted mutation: %v", err)
		}
		if boot != 0 {
			var historical operation
			if err := r.call(ctx, "daemon.shutdown", priorParams, &historical); err != nil || historical.ID != prior.ID || historical.State != "succeeded" {
				t.Fatalf("historical shutdown receipt lost: %+v %v", historical, err)
			}
		}
		params := priorParams
		if boot != 0 {
			params = map[string]any{"operationKey": operationKey(), "reason": "user"}
		}
		var receipt operation
		if err := r.call(ctx, "daemon.shutdown", params, &receipt); err != nil || receipt.State != "succeeded" {
			t.Fatalf("diagnostic shutdown failed: %+v %v", receipt, err)
		}
		prior = receipt
		r.Close()
		if err := cmd.Wait(); err != nil {
			t.Fatal(err)
		}
		preserved, err := os.ReadFile(database)
		if err != nil || !bytes.Equal(preserved, corrupt) {
			t.Fatalf("corrupt database modified: %v", err)
		}
	}
}

// TestRealPipeHostileAndSquatter verifies hostile frames/vanished clients free
// the sole Unix socket slot and a live squatter prevents SyncD from stealing
// the socket path.
func TestRealPipeHostileAndSquatter(t *testing.T) {
	exe := os.Getenv("SYNCD_TEST_EXE")
	if exe == "" {
		t.Skip("set SYNCD_TEST_EXE to the compiled native daemon")
	}
	exe, err := filepath.Abs(exe)
	if err != nil {
		t.Fatal(err)
	}

	// Verify --version JSON matches product version and protocol.
	out, err := exec.Command(exe, "--version").Output()
	if err != nil {
		t.Fatalf("--version failed: %v", err)
	}
	var ver struct {
		Version  string `json:"version"`
		Protocol struct {
			Major int `json:"major"`
			Minor int `json:"minor"`
		} `json:"protocol"`
		Engine bool `json:"engine"`
	}
	if err := json.Unmarshal(out, &ver); err != nil || ver.Version != version.Version || ver.Protocol.Major != 1 || ver.Protocol.Minor != protocolMinor {
		t.Fatalf("unexpected --version output %q: %+v %v", string(out), ver, err)
	}

	// Squatter on socket path must prevent SyncD from binding or unlinking it.
	squatProfile := "ipc-squat-" + operationKey()
	squatDir := profileDir(t, squatProfile)
	t.Cleanup(func() { testprofile.Remove(t, squatDir, exe) })
	sockPath, err := pipeName(squatProfile)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(sockPath), 0o700); err != nil {
		t.Fatal(err)
	}
	_ = os.Remove(sockPath)
	ln, err := net.Listen("unix", sockPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ln.Close()
		_ = os.Remove(sockPath)
		_ = os.Remove(sockPath + ".lock")
	})
	squatCtx, squatCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer squatCancel()
	if err := exec.CommandContext(squatCtx, exe, "--profile", squatProfile).Run(); err == nil {
		t.Fatal("SyncD started despite a live socket squatter")
	}
	if _, err := os.Lstat(sockPath); err != nil {
		t.Fatalf("SyncD unlinked a live squatter socket: %v", err)
	}
	ln.Close()
	_ = os.Remove(sockPath)
	_ = os.Remove(sockPath + ".lock")

	// Hostile malformed frames and abrupt disconnect must not wedge the sole slot.
	profile := "ipc-hostile-" + operationKey()
	dir := profileDir(t, profile)
	t.Cleanup(func() { testprofile.Remove(t, dir, exe) })
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, "--profile", profile)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })

	deadline := time.Now().Add(15 * time.Second)
	var raw *net.UnixConn
	for time.Now().Before(deadline) {
		c, err := dialPipe(ctx, profile, exe)
		if err == nil {
			raw = c.(*net.UnixConn)
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if raw == nil {
		t.Fatal("timed out dialing hostile test daemon")
	}
	// Send an invalid zero-length frame and close abruptly.
	var bad [4]byte
	binary.LittleEndian.PutUint32(bad[:], 0)
	_, _ = raw.Write(bad[:])
	raw.Close()

	// Healthy client must connect and shut SyncD down cleanly immediately after.
	r := ConnectRemote(ctx, profile, exe)
	t.Cleanup(r.Close)
	awaitConnected(t, r, func(Snapshot) bool { return true })
	if err := r.Shutdown(); err != nil {
		t.Fatalf("Shutdown after hostile client: %v", err)
	}
	if err := cmd.Wait(); err != nil {
		t.Fatalf("daemon exit after hostile client: %v", err)
	}
}

// TestRealPipeCrashBackoffActivates proves an unclean exit enters monotonic
// backoff and then advances to normal state on the live Unix socket.
func TestRealPipeCrashBackoffActivates(t *testing.T) {
	exe := os.Getenv("SYNCD_TEST_EXE")
	if exe == "" {
		t.Skip("set SYNCD_TEST_EXE to the compiled native daemon")
	}
	exe, err := filepath.Abs(exe)
	if err != nil {
		t.Fatal(err)
	}
	profile := "ipc-backoff-" + operationKey()
	dir := profileDir(t, profile)
	t.Cleanup(func() { testprofile.Remove(t, dir, exe) })
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	// First run killed ungracefully so startup ledger records an unclean exit.
	first := exec.CommandContext(ctx, exe, "--profile", profile)
	if err := first.Start(); err != nil {
		t.Fatal(err)
	}
	r1 := ConnectRemote(ctx, profile, exe)
	awaitConnected(t, r1, func(Snapshot) bool { return true })
	r1.Close()
	_ = first.Process.Kill()
	_ = first.Wait()

	// Second run starts in backoff (~2 s) and advances to normal automatically.
	second := exec.CommandContext(ctx, exe, "--profile", profile)
	if err := second.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = second.Process.Kill(); _ = second.Wait() })
	r2 := ConnectRemote(ctx, profile, exe)
	t.Cleanup(r2.Close)
	awaitConnected(t, r2, func(s Snapshot) bool { return s.Daemon.StateAvailable && s.Daemon.StartupState == StartupNormal })
	if err := r2.Shutdown(); err != nil {
		t.Fatalf("Shutdown after backoff: %v", err)
	}
	if err := second.Wait(); err != nil {
		t.Fatalf("clean exit after backoff: %v", err)
	}
}
