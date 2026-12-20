package gui

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"testing/synctest"
	"time"

	"github.com/YuanZhe-99/Nextcloud-MyGo/internal/syncd"
)

// stoppingClient records the update calls and is disconnected once stopped;
// prepare is PrepareUpdate's answer.
type stoppingClient struct {
	*syncd.Mock
	calls   []string
	stopped bool
	prepare error
	stopErr error
	linger  bool
}

// PrepareUpdate records the safe point and returns the configured response.
func (c *stoppingClient) PrepareUpdate(string) error {
	c.calls = append(c.calls, "prepare")
	return c.prepare
}

// Shutdown models a delayed exit independently of the stop response.
func (c *stoppingClient) Shutdown() error {
	c.calls = append(c.calls, "shutdown")
	c.stopped = !c.linger
	return c.stopErr
}

// StartAgain records release of the update's launch hold.
func (c *stoppingClient) StartAgain() { c.calls = append(c.calls, "start") }

// Snapshot reports whether the simulated transport is still connected.
func (c *stoppingClient) Snapshot() syncd.Snapshot {
	return syncd.Snapshot{Daemon: syncd.Daemon{Connected: !c.stopped}}
}

// TestAbortedUpdateINV11 keeps background sync supervised when setup never
// starts after the client requested a stop solely for an in-app update.
func TestAbortedUpdateINV11(t *testing.T) {
	for _, tc := range []struct {
		name    string
		stopErr error
		want    error
		resume  bool
	}{
		{"reply lost", context.DeadlineExceeded, context.DeadlineExceeded, true},
		{"still connected", nil, errNotStopped, true},
		{"another stop in progress", syncd.ErrBusy, syncd.ErrBusy, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				cl := &stoppingClient{stopErr: tc.stopErr, linger: tc.stopErr == nil}
				err := handOver(cl, "1.0.0", time.Second, func() error {
					t.Fatal("setup ran before shutdown was confirmed")
					return nil
				})
				want := []string{"prepare", "shutdown"}
				if tc.resume {
					want = append(want, "start")
				}
				if !errors.Is(err, tc.want) || !reflect.DeepEqual(cl.calls, want) {
					t.Fatalf("aborted update: calls %v, error %v", cl.calls, err)
				}
			})
		})
	}
}

// TestHandOverStopsSyncDFirst: setup runs only once SyncD, held at the
// update safe point, has stopped (setup would otherwise wait out its limit
// against that hold and fail); a postponed update starts nothing, and a
// setup that refused has SyncD started again.
func TestHandOverStopsSyncDFirst(t *testing.T) {
	refused := errors.New("refused")
	for _, c := range []struct {
		name    string
		prepare error
		setup   error
		want    []string
		err     error
	}{
		{"installed", nil, errSetupDone, []string{"prepare", "shutdown", "setup"}, errSetupDone},
		{"setup refused", nil, refused, []string{"prepare", "shutdown", "setup", "start"}, refused},
		{"postponed", syncd.ErrBusy, nil, []string{"prepare"}, syncd.ErrBusy},
	} {
		t.Run(c.name, func(t *testing.T) {
			cl := &stoppingClient{Mock: syncd.NewMock(false, nil), prepare: c.prepare}
			err := handOver(cl, "0.1.3", time.Millisecond, func() error {
				if !cl.stopped {
					t.Error("setup started while SyncD still ran")
				}
				cl.calls = append(cl.calls, "setup")
				return c.setup
			})
			if !errors.Is(err, c.err) {
				t.Fatalf("handOver = %v, want %v", err, c.err)
			}
			if !reflect.DeepEqual(cl.calls, c.want) {
				t.Fatalf("calls %v, want %v", cl.calls, c.want)
			}
		})
	}
}
