//go:build darwin

package release

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"github.com/YuanZhe-99/Nextcloud-MyGo/internal/version"
)

// StartSetup hands a verified macOS .app update over to its detached updater
// helper once SyncD has been stopped at the update safe point.
// Inputs: setup is the staged Nextcloud MyGo.app directory; log is the helper
// log file path.
// Returns: the started detached helper process; callers exit immediately on
// macOS so the helper can swap the running .app bundle and relaunch it.
// Side effects: checks write permission beside the running .app bundle and
// starts the staged binary with -apply-update in a new session.
func StartSetup(setup, log string) (*exec.Cmd, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	targetApp := MacAppBundle(exe)
	if targetApp == "" {
		return nil, errors.New("this copy does not run from a Nextcloud MyGo.app bundle")
	}
	if _, err := validateMacUpdate(targetApp, setup); err != nil {
		return nil, err
	}
	f, err := os.Create(log)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	helper := filepath.Join(setup, "Contents", "MacOS", "Nextcloud-MyGo")
	c := exec.Command(helper,
		"-apply-update",
		"-target", targetApp,
		"-staged", setup,
		"-pid", strconv.Itoa(os.Getpid()),
	)
	c.Stdout, c.Stderr = f, f
	c.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := c.Start(); err != nil {
		return nil, err
	}
	return c, nil
}

// validateMacUpdate checks that stagedApp is a valid macOS upgrade for
// targetApp (same architecture, newer version, Control schema not older) and
// that targetApp's parent directory is writable.
func validateMacUpdate(targetApp, stagedApp string) (Manifest, error) {
	cur, err := ReadMacManifest(targetApp)
	if err != nil {
		return Manifest{}, fmt.Errorf("installed bundle: %w", err)
	}
	next, err := ReadMacManifest(stagedApp)
	if err != nil {
		return Manifest{}, fmt.Errorf("staged bundle: %w", err)
	}
	if next.Arch != cur.Arch {
		return Manifest{}, fmt.Errorf("update is for %s, installed bundle is %s", next.Arch, cur.Arch)
	}
	if !version.Older(cur.Version, next.Version) {
		return Manifest{}, fmt.Errorf("update %s is not newer than installed %s", next.Version, cur.Version)
	}
	if next.SyncD.ControlSchema < cur.SyncD.ControlSchema {
		return Manifest{}, fmt.Errorf("update Control schema %d is older than installed %d", next.SyncD.ControlSchema, cur.SyncD.ControlSchema)
	}
	probe, err := os.CreateTemp(filepath.Dir(targetApp), ".nextcloud-mygo-update-*")
	if err != nil {
		return Manifest{}, fmt.Errorf("cannot write to %s: %w", filepath.Dir(targetApp), err)
	}
	probePath := probe.Name()
	probe.Close()
	os.Remove(probePath)
	return next, nil
}

// ApplyMacUpdate waits for waitPID to exit, atomically replaces targetApp with
// stagedApp (rolling back on error), cleans up temporary bundles and optionally
// launches the updated app.
// Inputs: targetApp is the installed .app bundle; stagedApp is the verified
// replacement bundle; waitPID is the previous UI process ID (0 skips waiting);
// launch restarts the updated app when true.
// Side effects: swaps targetApp on disk, removes backup and staged copies, and
// starts the updated application when launch is true.
func ApplyMacUpdate(targetApp, stagedApp string, waitPID int, launch bool) error {
	if waitPID > 0 {
		deadline := time.Now().Add(30 * time.Second)
		for time.Now().Before(deadline) {
			if err := syscall.Kill(waitPID, 0); errors.Is(err, syscall.ESRCH) {
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
		if err := syscall.Kill(waitPID, 0); !errors.Is(err, syscall.ESRCH) {
			return fmt.Errorf("previous interface process %d did not exit", waitPID)
		}
	}
	if _, err := validateMacUpdate(targetApp, stagedApp); err != nil {
		return err
	}
	parent := filepath.Dir(targetApp)
	base := filepath.Base(targetApp)
	incoming := filepath.Join(parent, "."+base+".new")
	backup := filepath.Join(parent, "."+base+".old")
	os.RemoveAll(incoming)
	os.RemoveAll(backup)

	moved := false
	if err := os.Rename(stagedApp, incoming); err == nil {
		moved = true
	} else {
		if copyErr := copyTree(stagedApp, incoming); copyErr != nil {
			os.RemoveAll(incoming)
			return fmt.Errorf("staging replacement bundle: %w", copyErr)
		}
	}
	if err := os.Rename(targetApp, backup); err != nil {
		if moved {
			_ = os.Rename(incoming, stagedApp)
		} else {
			os.RemoveAll(incoming)
		}
		return fmt.Errorf("moving previous bundle aside: %w", err)
	}
	if err := os.Rename(incoming, targetApp); err != nil {
		_ = os.Rename(backup, targetApp)
		if moved {
			_ = os.Rename(incoming, stagedApp)
		} else {
			os.RemoveAll(incoming)
		}
		return fmt.Errorf("activating replacement bundle: %w", err)
	}
	os.RemoveAll(backup)
	if !moved {
		os.RemoveAll(stagedApp)
	}
	if !launch {
		return nil
	}
	if os.Getenv("NEXTCLOUD_MYGO_PROFILE") != "" {
		c := exec.Command(filepath.Join(targetApp, "Contents", "MacOS", "Nextcloud-MyGo"))
		c.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
		return c.Start()
	}
	return exec.Command("/usr/bin/open", "-n", targetApp).Start()
}

// copyTree copies src to dst preserving directories, regular file permissions
// and symlinks.
func copyTree(src, dst string) error {
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		target := dst
		if rel != "." {
			target = filepath.Join(dst, rel)
		}
		fi, err := os.Lstat(p)
		if err != nil {
			return err
		}
		if fi.IsDir() {
			return os.MkdirAll(target, fi.Mode().Perm())
		}
		if fi.Mode()&os.ModeSymlink != 0 {
			link, err := os.Readlink(p)
			if err != nil {
				return err
			}
			return os.Symlink(link, target)
		}
		in, err := os.Open(p)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, fi.Mode().Perm())
		if err != nil {
			return err
		}
		_, err = io.Copy(out, in)
		if cerr := out.Close(); err == nil {
			err = cerr
		}
		return err
	})
}
