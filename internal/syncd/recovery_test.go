package syncd

import (
	"context"
	"errors"
	"io"
	"net"
	"os"
	"os/exec"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

// TestLocalFailuresINV11 distinguishes absence from refusal without leaking OS messages.
func TestLocalFailuresINV11(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want ConnectionState
	}{
		{os.ErrNotExist, ConnectionNotRunning},
		{os.ErrPermission, ConnectionPermission},
		{ErrRefused, ConnectionRefused},
		{ErrBusy, ConnectionBusy},
		{context.DeadlineExceeded, ConnectionFailed},
		{&daemonLaunchError{os.ErrNotExist}, ConnectionMissing},
		{&daemonLaunchError{os.ErrPermission}, ConnectionPermission},
		{&daemonLaunchError{errExited}, ConnectionExited},
		{&daemonLaunchError{errors.New("private detail")}, ConnectionFailed},
	} {
		pathErr := &os.PathError{Op: "open", Path: "private path", Err: tc.err}
		if got := connectionState(pathErr); got != tc.want || strings.Contains(dialCause(pathErr), "private") {
			t.Errorf("%s classified as %s with %q", tc.want, got, dialCause(pathErr))
		}
	}
}

// TestLaunchBudgetINV11 drives the real reconnect loop on a simulated clock.
// An access denial must never spawn another service. Explicit retry bypasses
// the launch delay, and a stopped client stays stopped until update recovery.
func TestLaunchBudgetINV11(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		dialErr := error(os.ErrPermission)
		launches := 0
		r := &Remote{ctx: ctx, cancel: cancel, retry: make(chan struct{}, 1)}
		r.dial = func(context.Context) (io.ReadWriteCloser, error) { return nil, dialErr }
		r.launch = func() (*exec.Cmd, error) {
			launches++
			return nil, os.ErrNotExist
		}
		go r.run()
		defer r.Close()
		time.Sleep(10 * time.Second)
		synctest.Wait()
		if launches != 0 || r.ConnectionStatus().State != ConnectionPermission {
			t.Fatal("access denial launched a service or lost its cause")
		}
		dialErr = os.ErrNotExist
		if err := r.RetryConnection(); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if launches != 1 || r.ConnectionStatus().State != ConnectionMissing {
			t.Fatal("retry did not wake the loop immediately")
		}
		time.Sleep(1800 * time.Millisecond)
		synctest.Wait()
		if launches != 1 || r.ConnectionStatus().State != ConnectionMissing {
			t.Fatal("a probe bypassed backoff or masked the missing executable")
		}
		if err := r.RetryConnection(); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if launches != 2 {
			t.Fatal("retry left the prior backoff in place")
		}
		r.stopped.Store(true)
		time.Sleep(time.Minute)
		synctest.Wait()
		if launches != 2 || r.ConnectionStatus().Retryable {
			t.Fatal("automatic launch after shutdown")
		}
		r.StartAgain()
		synctest.Wait()
		if launches != 3 || r.ConnectionStatus().State != ConnectionMissing {
			t.Fatal("update recovery did not relaunch")
		}
	})
}

// TestDiagnosticRetryBoundaryINV11 protects a live session from a delayed
// retry, including a startup backoff that can become healthy on its own.
func TestDiagnosticRetryBoundaryINV11(t *testing.T) {
	for _, tc := range []struct {
		name    string
		state   StartupState
		desktop bool
	}{
		{"automatic recovery", StartupBackoff, true},
		{"stopped", StartupStopped, true},
		{"healthy", StartupNormal, true},
		{"installer diagnostic", StartupDiagnostic, false},
		{"installer database", StartupDatabaseUnavailable, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			state := tc.state
			r := startTestClient(t, tc.desktop, func(c net.Conn, _ int) {
				p := projection{Boot: "boot", Seq: "1", Revision: "0", Snapshot: Snapshot{Daemon: Daemon{StartupState: state, StateAvailable: state == StartupNormal}}}
				if !bootstrapTestPeer(t, c, p) {
					return
				}
				if _, err := readFrame(c); !errors.Is(err, io.EOF) {
					t.Errorf("unexpected RPC during retry: %v", err)
				}
			})
			awaitTestSnapshot(t, r, func(s Snapshot) bool { return s.Daemon.StartupState == state })
			if r.ConnectionStatus().Retryable || r.RetryConnection() != nil {
				t.Fatal("retry attempted to control a protected session")
			}
		})
	}
}

// TestRejectedShutdownINV11 checks that a rejected update stop preserves supervision.
func TestRejectedShutdownINV11(t *testing.T) {
	r := startTestClient(t, true, func(c net.Conn, _ int) {
		p := projection{Boot: "live", Seq: "1", Revision: "3", Snapshot: Snapshot{Daemon: Daemon{StartupState: StartupNormal, StateAvailable: true}}}
		if !bootstrapTestPeer(t, c, p) {
			return
		}
		req, ok := readTestRequest(t, c, "daemon.shutdown")
		if !ok {
			return
		}
		failure := map[string]any{"code": -32000, "data": map[string]string{"reasonCode": "REVISION_CONFLICT"}}
		if err := writeFrame(c, map[string]any{"jsonrpc": "2.0", "id": req.ID, "error": failure}); err != nil {
			t.Error(err)
		}
		if _, err := readFrame(c); !errors.Is(err, io.EOF) {
			t.Errorf("unexpected second operation: %v", err)
		}
	})
	awaitTestSnapshot(t, r, func(s Snapshot) bool { return s.Daemon.Connected })
	if err := r.Shutdown(); !errors.Is(err, ErrStale) {
		t.Fatal("expected a rejected stop", err)
	}
	if got := r.ConnectionStatus(); got.State != ConnectionConnected || got.Retryable {
		t.Fatalf("rejected stop left a healthy session disabled: %+v", got)
	}
}

// TestRetryStaysOnDiagnosticBootINV11 races a second click with a lost reply.
// The new boot must be left running and its state must be bootstrapped afresh.
func TestRetryStaysOnDiagnosticBootINV11(t *testing.T) {
	seen := make(chan struct{})
	loseReply := make(chan struct{})
	r := startTestClient(t, true, func(c net.Conn, attempt int) {
		if attempt == 0 {
			p := projection{Boot: "diagnostic", Seq: "9", Revision: "0", Snapshot: Snapshot{Daemon: Daemon{StartupState: StartupDiagnostic}}}
			if !bootstrapTestPeer(t, c, p) {
				return
			}
			if _, ok := readTestRequest(t, c, "daemon.shutdown"); !ok {
				return
			}
			close(seen)
			select {
			case <-loseReply:
			case <-t.Context().Done():
			}
			return
		}
		p := projection{Boot: "recovered", Seq: "1", Revision: "4", Snapshot: Snapshot{Daemon: Daemon{StateAvailable: true, StartupState: StartupNormal, AllPaused: true}}}
		if bootstrapTestPeer(t, c, p) {
			if _, err := readFrame(c); !errors.Is(err, io.EOF) {
				t.Errorf("late shutdown on new boot: %v", err)
			}
		}
	})
	awaitTestSnapshot(t, r, func(s Snapshot) bool { return s.Daemon.StartupState == StartupDiagnostic })
	if !r.ConnectionStatus().Retryable {
		t.Fatal("diagnostic restart unavailable")
	}
	result := make(chan error, 1)
	go func() { result <- r.RetryConnection() }()
	select {
	case <-seen:
	case <-r.ctx.Done():
		t.Fatal("diagnostic stop missing")
	}
	if r.ConnectionStatus().Retryable || r.RetryConnection() != nil {
		t.Fatal("duplicate restart admitted")
	}
	close(loseReply)
	if err := <-result; !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatal("lost reply was not reported", err)
	}
	awaitTestSnapshot(t, r, func(s Snapshot) bool { return s.Daemon.Connected && s.Daemon.AllPaused })
	if r.RetryConnection() != nil || r.ConnectionStatus().State != ConnectionConnected {
		t.Fatal("late click affected a new boot")
	}
}
