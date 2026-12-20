package syncd

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// isolatedProfile returns the data directory of a disposable native test profile.
func isolatedProfile(profile string) string {
	hash := sha256.Sum256([]byte(profile))
	return filepath.Join(os.Getenv("LOCALAPPDATA"), "Nextcloud-MyGo", "syncd", fmt.Sprintf("%x", hash[:12]))
}

// TestRealProfilePermissionINV11 denies file creation in just the disposable
// profile. The daemon must report why it exited and be usable after repair.
func TestRealProfilePermissionINV11(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	profile, exe, _ := realDaemon(t, ctx, "ipc-profile-access")
	dir := isolatedProfile(profile)
	if err := os.MkdirAll(filepath.Dir(dir), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	u, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	setAccess := func(denial string) {
		t.Helper()
		sd, err := windows.SecurityDescriptorFromString("D:P" + denial + "(A;;FA;;;" + u.User.Sid.String() + ")")
		if err != nil {
			t.Fatal(err)
		}
		acl, _, err := sd.DACL()
		if err != nil {
			t.Fatal(err)
		}
		if err := windows.SetNamedSecurityInfo(dir, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, acl, nil); err != nil {
			t.Fatal(err)
		}
	}
	setAccess("(D;;0x2;;;WD)")
	if err := os.WriteFile(filepath.Join(dir, "probe"), nil, 0600); !errors.Is(err, os.ErrPermission) {
		t.Fatalf("expected denied file creation, got %v", err)
	}
	r := NewRemote(ctx, profile, exe)
	defer r.Close()
	awaitTestSnapshot(t, r, func(Snapshot) bool { return r.ConnectionStatus().State != ConnectionStarting })
	if got := r.ConnectionStatus(); got.State != ConnectionPermission || !got.Retryable {
		t.Fatalf("a denied profile lock reported %+v (%s)", got, r.Disconnect())
	}
	setAccess("")
	if err := r.RetryConnection(); err != nil {
		t.Fatal(err)
	}
	awaitConnected(t, r, func(s Snapshot) bool { return s.Daemon.StartupState == StartupNormal })
	if err := r.Shutdown(); err != nil {
		t.Fatal(err)
	}
}

// TestRealProfileBusyINV11 distinguishes an active writer from an ACL rejection.
func TestRealProfileBusyINV11(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 25*time.Second)
	defer cancel()
	profile, exe, start := realDaemon(t, ctx, "ipc-busy")
	owner := start()
	r := ConnectRemote(ctx, profile, exe)
	defer r.Close()
	awaitConnected(t, r, func(s Snapshot) bool { return s.Daemon.StartupState == StartupNormal })
	if exit, ok := errors.AsType[*exec.ExitError](start().Wait()); !ok || exit.ExitCode() != 4 {
		t.Fatalf("second writer failed to report contention: %v", exit)
	}
	if err := r.PauseAll(); err != nil {
		t.Fatal(err)
	}
	awaitConnected(t, r, func(s Snapshot) bool { return s.Daemon.AllPaused })
	if err := r.Shutdown(); err != nil {
		t.Fatal(err)
	}
	if err := owner.Wait(); err != nil {
		t.Fatal(err)
	}
}

// TestRealStateRecoveryINV11 blocks SQLite for one boot. A manual diagnostic
// restart must recover the existing durable pause without clearing the profile.
func TestRealStateRecoveryINV11(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 40*time.Second)
	defer cancel()
	profile, exe, start := realDaemon(t, ctx, "ipc-state-repair")
	first := start()
	client := ConnectRemote(ctx, profile, exe)
	defer client.Close()
	awaitConnected(t, client, func(Snapshot) bool { return true })
	if err := client.PauseAll(); err != nil {
		t.Fatal(err)
	}
	if err := client.Shutdown(); err != nil {
		t.Fatal(err)
	}
	client.Close()
	if err := first.Wait(); err != nil {
		t.Fatal(err)
	}
	path, err := windows.UTF16PtrFromString(filepath.Join(isolatedProfile(profile), "control.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	h, err := windows.CreateFile(path, windows.GENERIC_READ, 0, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if h != windows.InvalidHandle {
			windows.CloseHandle(h)
		}
	}()
	r := NewRemote(ctx, profile, exe)
	defer r.Close()
	defer func() {
		if r.Snapshot().Daemon.Connected || r.ConnectionStatus().State == ConnectionWithoutState {
			_ = r.Shutdown()
		}
	}()
	awaitTestSnapshot(t, r, func(s Snapshot) bool { return s.Daemon.StartupState == StartupDatabaseUnavailable })
	assertUnknownSnapshot(t, r.Snapshot(), StartupDatabaseUnavailable)
	if !r.ConnectionStatus().Retryable {
		t.Fatal("diagnostic start offered no recovery")
	}
	if err := windows.CloseHandle(h); err != nil {
		t.Fatal(err)
	}
	h = windows.InvalidHandle
	if err := r.RetryConnection(); err != nil {
		t.Fatal(err)
	}
	awaitConnected(t, r, func(s Snapshot) bool { return s.Daemon.AllPaused && s.Daemon.StartupState == StartupNormal })
	if r.Disconnect() != "" || r.ConnectionStatus().State != ConnectionConnected {
		t.Fatal("successful recovery retained an error")
	}
}

// TestServiceLaunchReasonINV11 checks that a later pipe probe cannot hide a failed launch.
func TestServiceLaunchReasonINV11(t *testing.T) {
	for _, tc := range []struct {
		name string
		want ConnectionState
	}{
		{"missing", ConnectionMissing},
		{"denied", ConnectionPermission},
	} {
		t.Run(tc.name, func(t *testing.T) {
			exe := filepath.Join(t.TempDir(), "syncd.exe")
			if tc.name == "denied" {
				if err := os.Mkdir(exe, 0700); err != nil {
					t.Fatal(err)
				}
			}
			ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
			defer cancel()
			r := NewRemote(ctx, "launch-"+operationKey(), exe)
			defer r.Close()
			awaitTestSnapshot(t, r, func(Snapshot) bool { return r.ConnectionStatus().State != ConnectionStarting })
			// Span two automatic probes during the initial two-second launch delay.
			select {
			case <-time.After(550 * time.Millisecond):
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
			if got := r.ConnectionStatus(); got.State != tc.want || !got.Retryable {
				t.Fatalf("lost %s during backoff: %+v (%s)", tc.want, got, r.Disconnect())
			}
		})
	}
}

// TestRealDeniedPipeRecoveryINV11 uses a private, inaccessible pipe then releases the name.
// Side effects: starts only the paired daemon in a unique, disposable profile.
func TestRealDeniedPipeRecoveryINV11(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	profile, exe, _ := realDaemon(t, ctx, "ipc-denied")
	name, err := pipeName(profile)
	if err != nil {
		t.Fatal(err)
	}
	path, err := windows.UTF16PtrFromString(name)
	if err != nil {
		t.Fatal(err)
	}
	sd, err := windows.SecurityDescriptorFromString("D:P")
	if err != nil {
		t.Fatal(err)
	}
	sa := &windows.SecurityAttributes{Length: uint32(unsafe.Sizeof(windows.SecurityAttributes{})), SecurityDescriptor: sd}
	h, err := windows.CreateNamedPipe(path, windows.PIPE_ACCESS_DUPLEX|windows.FILE_FLAG_FIRST_PIPE_INSTANCE, windows.PIPE_TYPE_BYTE|windows.PIPE_REJECT_REMOTE_CLIENTS, 1, 4096, 4096, 0, sa)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if h != windows.InvalidHandle {
			windows.CloseHandle(h)
		}
	}()
	if c, err := dialPipe(ctx, profile, exe); !errors.Is(err, os.ErrPermission) {
		if c != nil {
			c.Close()
		}
		t.Fatalf("expected a real access denial, got %v", err)
	}
	r := NewRemote(ctx, profile, exe)
	defer r.Close()
	awaitTestSnapshot(t, r, func(Snapshot) bool { return r.ConnectionStatus().State == ConnectionPermission })
	if r.Disconnect() != "dial: permission" || r.Snapshot().Daemon.Connected {
		t.Fatalf("unsafe or misleading connection status: %q", r.Disconnect())
	}
	if err := windows.CloseHandle(h); err != nil {
		t.Fatal(err)
	}
	h = windows.InvalidHandle
	if err := r.RetryConnection(); err != nil {
		t.Fatal(err)
	}
	awaitConnected(t, r, func(s Snapshot) bool { return s.Daemon.StartupState == StartupNormal })
	defer func() {
		if r.Snapshot().Daemon.Connected {
			_ = r.Shutdown()
		}
	}()
	if err := r.RetryConnection(); err != nil || r.ConnectionStatus().State != ConnectionConnected {
		t.Fatalf("a late retry disturbed the healthy connection: %v, %+v", err, r.ConnectionStatus())
	}
	if err := r.Shutdown(); err != nil {
		t.Fatal(err)
	}
	awaitTestSnapshot(t, r, func(s Snapshot) bool { return !s.Daemon.Connected })
	if got := r.ConnectionStatus(); got.State != ConnectionStopped || got.Retryable {
		t.Fatalf("explicit stop lost: %+v", got)
	}
	if err := r.RetryConnection(); err != nil || r.ConnectionStatus().State != ConnectionStopped {
		t.Fatalf("late click reversed a stop: %v", err)
	}
	// The update handler alone can release its hold after setup was cancelled.
	r.StartAgain()
	awaitConnected(t, r, func(s Snapshot) bool { return s.Daemon.StartupState == StartupNormal })
	if err := r.Shutdown(); err != nil {
		t.Fatal(err)
	}
	awaitTestSnapshot(t, r, func(s Snapshot) bool { return !s.Daemon.Connected })
}
