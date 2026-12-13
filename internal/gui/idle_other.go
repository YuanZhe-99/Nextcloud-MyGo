//go:build !windows && !darwin

package gui

import "time"

// idleTime is unknown off Windows: never idle, so "When idle" never
// installs there.
func idleTime() time.Duration { return 0 }
