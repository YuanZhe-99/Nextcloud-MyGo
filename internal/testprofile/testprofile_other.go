//go:build !windows

package testprofile

import (
	"os"
	"testing"
	"time"
)

// Remove deletes a disposable SyncD test profile directory after its daemon
// exits, retrying briefly while files settle.
func Remove(t testing.TB, dir, _ string) {
	t.Helper()
	var err error
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(100 * time.Millisecond) {
		if err = os.RemoveAll(dir); err == nil {
			return
		}
		if time.Now().After(deadline) {
			t.Errorf("remove test profile %s: %v", dir, err)
			return
		}
	}
}
