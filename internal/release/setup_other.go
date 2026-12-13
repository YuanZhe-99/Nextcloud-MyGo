//go:build !windows && !darwin

package release

import (
	"errors"
	"os/exec"
)

// StartSetup reports that in-app updates are unsupported on this operating system.
func StartSetup(setup, log string) (*exec.Cmd, error) {
	return nil, errors.New("in-app updates are supported on Windows and macOS only")
}

// ApplyMacUpdate is only implemented on macOS.
func ApplyMacUpdate(targetApp, stagedApp string, waitPID int, launch bool) error {
	return errors.New("macOS bundle updates run on macOS only")
}
