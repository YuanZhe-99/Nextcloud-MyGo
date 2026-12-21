//go:build darwin

package syncd

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"syscall"

	"github.com/ebitengine/purego"
	"golang.org/x/sys/unix"
)

var (
	procOnce    sync.Once
	procErr     error
	procPidPath func(pid int32, buf *byte, bufSize uint32) int32
)

// pidExecutablePath resolves a running macOS process's executable path via
// libSystem's proc_pidpath without requiring cgo.
func pidExecutablePath(pid int) (string, error) {
	procOnce.Do(func() {
		lib, err := purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_LAZY)
		if err != nil {
			procErr = err
			return
		}
		purego.RegisterLibFunc(&procPidPath, lib, "proc_pidpath")
	})
	if procErr != nil {
		return "", procErr
	}
	buf := make([]byte, 4096)
	n := procPidPath(int32(pid), &buf[0], uint32(len(buf)))
	if n <= 0 {
		return "", ErrRefused
	}
	return string(buf[:n]), nil
}

// canonicalPath normalizes a macOS filesystem path, resolving symlinks such as
// /var -> /private/var before comparing paired executable paths.
func canonicalPath(p string) (string, error) {
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		return filepath.Clean(resolved), nil
	}
	return filepath.Clean(abs), nil
}

// pipeName returns the user-private Unix domain socket path for a profile,
// matching backend/pipe_darwin.cpp.
func pipeName(profile string) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	hash := sha256.Sum256([]byte(profile))
	path := filepath.Join(home, "Library", "Caches", "Nextcloud-MyGo", fmt.Sprintf("%x-v1.sock", hash[:8]))
	if len(path) >= 104 {
		return "", ErrRefused
	}
	return path, nil
}

// dialPipe connects to the profile's Unix domain socket and verifies the peer
// user and paired executable path before sending any RPC.
func dialPipe(ctx context.Context, profile, executable string) (io.ReadWriteCloser, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	path, err := pipeName(profile)
	if err != nil {
		return nil, err
	}
	dir := filepath.Dir(path)
	dirInfo, err := os.Lstat(dir)
	if err != nil {
		return nil, err
	}
	dirStat, ok := dirInfo.Sys().(*syscall.Stat_t)
	if !ok || !dirInfo.IsDir() || dirInfo.Mode()&os.ModeSymlink != 0 || dirStat.Uid != uint32(os.Geteuid()) {
		return nil, ErrRefused
	}
	sockInfo, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	sockStat, ok := sockInfo.Sys().(*syscall.Stat_t)
	if !ok || sockStat.Uid != uint32(os.Geteuid()) || sockInfo.Mode().Type() != os.ModeSocket {
		return nil, ErrRefused
	}
	var dialer net.Dialer
	conn, err := dialer.DialContext(ctx, "unix", path)
	if errors.Is(err, unix.ECONNREFUSED) {
		return nil, socketLaunchError(path)
	}
	if err != nil {
		return nil, err
	}
	uc, ok := conn.(*net.UnixConn)
	if !ok {
		conn.Close()
		return nil, ErrRefused
	}
	if err := verifyPipeServer(uc, executable); err != nil {
		uc.Close()
		return nil, err
	}
	return uc, nil
}

// socketLaunchError allows bounded relaunch after a listener disappears (INV-01/11).
// A full accept queue can also refuse a connection. Probe SyncD's exclusive
// lock without creating or removing files. Only SyncD may reclaim the path,
// after taking both locks and checking the listener again.
func socketLaunchError(path string) error {
	fd, err := unix.Open(path+".lock", unix.O_RDONLY|unix.O_CLOEXEC|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if err != nil {
		return err
	}
	defer unix.Close(fd)
	var st unix.Stat_t
	if err := unix.Fstat(fd, &st); err != nil {
		return err
	}
	if st.Mode&unix.S_IFMT != unix.S_IFREG || st.Uid != uint32(os.Geteuid()) {
		return ErrRefused
	}
	if err := unix.Flock(fd, unix.LOCK_SH|unix.LOCK_NB); err != nil {
		if errors.Is(err, unix.EWOULDBLOCK) {
			return ErrBusy
		}
		return err
	}
	return os.ErrNotExist
}

// verifyPipeServer checks that the Unix socket listener runs as the current
// user and matches the paired SyncD executable path.
func verifyPipeServer(conn *net.UnixConn, executable string) error {
	raw, err := conn.SyscallConn()
	if err != nil {
		return err
	}
	var (
		cred   *unix.Xucred
		pid    int
		ctlErr error
	)
	if err := raw.Control(func(fd uintptr) {
		cred, ctlErr = unix.GetsockoptXucred(int(fd), unix.SOL_LOCAL, unix.LOCAL_PEERCRED)
		if ctlErr != nil {
			return
		}
		pid, ctlErr = unix.GetsockoptInt(int(fd), unix.SOL_LOCAL, unix.LOCAL_PEERPID)
	}); err != nil {
		return err
	}
	if ctlErr != nil {
		return ctlErr
	}
	if cred.Uid != uint32(os.Geteuid()) || pid <= 0 {
		return ErrRefused
	}
	actual, err := pidExecutablePath(pid)
	if err != nil {
		return err
	}
	actualClean, err := canonicalPath(actual)
	if err != nil {
		return err
	}
	expectedClean, err := canonicalPath(executable)
	if err != nil {
		return err
	}
	if actualClean != expectedClean {
		return ErrRefused
	}
	return nil
}

// startDaemon launches only the paired SyncD executable in its own session so
// closing the UI never terminates background sync.
func startDaemon(profile, executable string) (*exec.Cmd, error) {
	if !filepath.IsAbs(executable) {
		return nil, ErrRefused
	}
	command := exec.Command(executable, "--profile", profile)
	command.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	return command, command.Start()
}
