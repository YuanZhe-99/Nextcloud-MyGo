//go:build darwin

package gui

import (
	"sync"
	"time"

	"github.com/ebitengine/purego"
)

var (
	idleOnce   sync.Once
	idleErr    error
	cgIdleSecs func(stateID int32, eventType uint32) float64
)

// idleTime returns how long the user has left keyboard and pointer idle on
// macOS using CoreGraphics without requiring cgo.
func idleTime() time.Duration {
	idleOnce.Do(func() {
		lib, err := purego.Dlopen("/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics", purego.RTLD_LAZY)
		if err != nil {
			idleErr = err
			return
		}
		purego.RegisterLibFunc(&cgIdleSecs, lib, "CGEventSourceSecondsSinceLastEventType")
	})
	if idleErr != nil || cgIdleSecs == nil {
		return 0
	}
	// kCGEventSourceStateCombinedSessionState = 0, kCGAnyInputEventType = ^uint32(0).
	secs := cgIdleSecs(0, ^uint32(0))
	if secs <= 0 {
		return 0
	}
	return time.Duration(secs * float64(time.Second))
}

// lightTaskbar: macOS tints template menu bar glyphs itself.
func lightTaskbar() bool { return false }
