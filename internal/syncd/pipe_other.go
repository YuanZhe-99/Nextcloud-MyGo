//go:build !windows && !darwin

package syncd

import (
	"context"
	"io"
	"os/exec"
)

// dialPipe refuses platforms whose authenticated local transport is not implemented.
func dialPipe(context.Context, string, string) (io.ReadWriteCloser, error) { return nil, ErrRefused }

// startDaemon refuses unsupported native process transports.
func startDaemon(string, string) (*exec.Cmd, error) { return nil, ErrRefused }
