package gui

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"

	"github.com/YuanZhe-99/Nextcloud-MyGo/internal/release"
	"github.com/YuanZhe-99/Nextcloud-MyGo/internal/syncd"
	"github.com/YuanZhe-99/Nextcloud-MyGo/internal/version"
	L "github.com/YuanZhe-99/Nextcloud-MyGo/locales"
)

// updateState is the app's own update (PLAN.md §16.2, §17.1).
type updateState struct {
	available  *release.Update
	checking   bool
	installing bool
	// failedFor is the version an automatic install failed for in this
	// run; it is not tried again until the next start.
	failedFor string
	// postponed: the last install waited for a safe point; deletion says
	// it waits for a deletion the user reviews (DECISION_PENDING) rather
	// than for sync to settle (QUIESCE_STALLED).
	postponed, deletion bool
}

// postponement tells whether PrepareUpdate's answer postpones the update
// (ErrBusy), and whether for a deletion waiting for the user
// (DECISION_PENDING) rather than for sync to settle (QUIESCE_STALLED).
func postponement(err error) (postponed, deletion bool) {
	return errors.Is(err, syncd.ErrBusy), syncd.ReasonOf(err) == "DECISION_PENDING"
}

// waitWords says why SyncD postponed an update: a deletion waits for the
// user, who can end it, or sync has not reached a safe point yet, which
// ends on its own.
func waitWords(deletion bool) string {
	if deletion {
		return L.UpdateWaitsDeletion()
	}
	return L.UpdateWaits()
}

// installRoot returns the install location the running interface runs from:
// on Windows, %LOCALAPPDATA%\Programs\Nextcloud-MyGo (parent of
// versions\<version> with install.json); on macOS, the enclosing
// Nextcloud MyGo.app bundle (with Contents/Resources/manifest.json); or ""
// when it does not run from an install.
var installRoot = sync.OnceValue(func() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	if runtime.GOOS == "darwin" {
		return release.MacAppBundle(exe)
	}
	versions := filepath.Dir(filepath.Dir(exe))
	root := filepath.Dir(versions)
	if !strings.EqualFold(filepath.Base(versions), "versions") {
		return ""
	}
	if _, err := os.Stat(filepath.Join(root, "install.json")); err != nil {
		return ""
	}
	return root
})

// updatesEnabled reports whether this build offers updates: a package built
// with the update signing key (release.UpdateFeed and UpdateKey), running
// from its install.
var updatesEnabled = sync.OnceValue(func() bool {
	return release.UpdateFeed != "" && release.UpdateKey != "" && installRoot() != ""
})

// packageArch is the package architecture of this build.
func packageArch() string {
	if runtime.GOARCH == "arm64" {
		return "ARM64"
	}
	return "x64"
}

// stagingDir is where updates are downloaded: next to the versions inside
// the Windows install folder (so uninstall removes it), or under the user's
// cache directory on macOS (outside the signed .app bundle).
func stagingDir(root string) string {
	if runtime.GOOS == "darwin" {
		if base, err := os.UserCacheDir(); err == nil && base != "" {
			name := "Nextcloud-MyGo"
			if p := os.Getenv("NEXTCLOUD_MYGO_PROFILE"); p != "" {
				name += "-" + p
			}
			return filepath.Join(base, name, "update")
		}
		return filepath.Join(os.TempDir(), "Nextcloud-MyGo-update")
	}
	return filepath.Join(root, "update")
}

// updateLoop checks once a day while Check for updates is on, and
// installs a found update when Install automatically says so. It runs
// only in builds that can update themselves (a signed release).
// Side effects: removes what an earlier update left in the staging folder.
func (a *App) updateLoop() {
	if !updatesEnabled() {
		return
	}
	os.RemoveAll(stagingDir(installRoot()))
	t := time.NewTicker(5 * time.Minute)
	defer t.Stop()
	for {
		a.later(func() {
			if a.prefs.CheckUpdates && time.Since(a.prefs.CheckedAt) > 24*time.Hour {
				a.checkUpdate()
			}
			a.autoInstall()
		})
		select {
		case <-a.ctx.Done():
			return
		case <-t.C:
		}
	}
}

// checkUpdate reads the update manifest of the latest release.
func (a *App) checkUpdate() {
	if a.upd.checking || !updatesEnabled() {
		return
	}
	a.upd.checking = true
	a.async(func() {
		ctx, cancel := context.WithTimeout(a.ctx, time.Minute)
		defer cancel()
		u, err := release.CheckUpdateFor(ctx, release.HTTPGet, release.UpdateFeed, runtime.GOOS, packageArch(), version.Version)
		a.later(func() {
			a.upd.checking = false
			if err != nil {
				return
			}
			pr := a.prefs
			pr.CheckedAt = time.Now()
			a.setPrefs(pr)
			if u != nil && a.upd.available == nil && a.prefs.NotifyUpdates {
				a.notify("update", L.UpdateAvailable(u.Version), L.UpdateAvailableHint())
			}
			a.upd.available = u
		})
	})
}

// autoDue tells whether an automatic install may start now: the mode
// chosen, the computer idle for 15 minutes or within the chosen hour.
func autoDue(mode string, idle time.Duration, now time.Time) bool {
	switch mode {
	case "idle":
		return idle >= 15*time.Minute
	case "daily":
		return now.Hour() == 3
	}
	return false
}

// autoInstall installs a found update without asking when it is due.
func (a *App) autoInstall() {
	u := a.upd.available
	if u == nil || a.upd.installing || a.upd.failedFor == u.Version || !autoDue(a.prefs.AutoInstall, idleTime(), time.Now()) {
		return
	}
	a.installUpdate()
}

// installUpdate downloads the update and checks its signature, then hands
// over to the update's installer (handOver), which closes this interface,
// switches to a new version directory and starts the new version (PLAN.md
// §16.2). SyncD refusing (a deletion waiting for the user, or files moving,
// a switch going on) postpones it and says which. Any failure keeps the
// installed version: nothing of it is touched before setup has the new one
// complete.
func (a *App) installUpdate() {
	u := a.upd.available
	root := installRoot()
	if u == nil || a.upd.installing || root == "" {
		return
	}
	a.upd.installing = true
	a.async(func() {
		dir := stagingDir(root)
		os.RemoveAll(dir)
		ctx, cancel := context.WithTimeout(a.ctx, 30*time.Minute)
		setup, err := u.DownloadFor(ctx, release.HTTPGet, release.UpdateKey, runtime.GOOS, packageArch(), version.Version, dir)
		cancel()
		if err == nil {
			err = handOver(a.client, u.Version, time.Second, func() error {
				c, err := release.StartSetup(setup, filepath.Join(dir, "setup.log"))
				if err != nil {
					return err
				}
				if runtime.GOOS == "darwin" {
					// The detached macOS helper waits for this interface to exit
					// before atomically swapping the .app bundle and relaunching it.
					return errSetupDone
				}
				// Setup closes this interface on its way; it returns while
				// the interface still runs only when it refused early.
				if err = c.Wait(); err == nil {
					err = errSetupDone
				}
				return err
			})
		}
		a.later(func() {
			a.upd.installing = false
			a.upd.postponed, a.upd.deletion = postponement(err)
			switch {
			case a.upd.postponed:
				// Not at a safe point: postponed, tried again later.
				a.setToast(waitWords(a.upd.deletion))
				return
			case errors.Is(err, errSetupDone):
				// Installed without closing this interface; the new one runs.
				a.quitting = true
				mygo.App.Quit()
			case err != nil:
				a.upd.failedFor = u.Version
				a.setToast(L.UpdateFailed())
			}
		})
	})
}

// errSetupDone: setup finished while this interface still ran.
var errSetupDone = errors.New("setup finished")

// errNotStopped: SyncD was asked to stop for the update and still runs.
var errNotStopped = errors.New("SyncD did not stop for the update")

// handOver brings SyncD to the update safe point, stops it, then runs
// setup (run).
// Inputs: tick is how often SyncD's connection is looked at while it stops;
// it gets 30 s.
// Returns: PrepareUpdate's refusal (the update is postponed), a stop that
// failed, or run's result.
// Side effects: restores supervision if the update cannot confirm the stop
// or setup refuses. A successful setup takes over the next launch.
// Notes: SyncD holds at the safe point until it is shut down and refuses a
// second prepare meanwhile, so setup, which prepares a SyncD it finds
// running, must find none: before 0.1.3 it waited out its limit against the
// hold this interface had taken and every in-app update failed.
func handOver(c syncd.Client, version string, tick time.Duration, run func() error) error {
	if err := c.PrepareUpdate(version); err != nil {
		return err
	}
	if err := c.Shutdown(); err != nil {
		// A lost reply can leave the update's launch hold set even after
		// SyncD has exited. A busy client may have a separate stop in flight.
		if !errors.Is(err, syncd.ErrBusy) {
			c.StartAgain()
		}
		return err
	}
	for deadline := time.Now().Add(30 * time.Second); c.Snapshot().Daemon.Connected; time.Sleep(tick) {
		if !time.Now().Before(deadline) {
			c.StartAgain()
			return errNotStopped
		}
	}
	err := run()
	if !errors.Is(err, errSetupDone) {
		c.StartAgain()
	}
	return err
}
