package testprofile

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Remove deletes a test profile directory after its daemon was stopped, retrying for up to 30 s.
// Inputs: exe is the daemon executable the test ran.
// Side effects: removes dir; a file that stays locked fails the test only when a process running exe
// holds it (a daemon nobody stopped, for example one a client started on its own); any other holder,
// such as a scanner on a hosted runner (seen past 30 s), is logged and the profile is left behind.
func Remove(t testing.TB, dir, exe string) {
	t.Helper()
	var err error
	for deadline := time.Now().Add(30 * time.Second); ; time.Sleep(250 * time.Millisecond) {
		if err = removeTree(dir); err == nil {
			return
		}
		if time.Now().After(deadline) {
			break
		}
	}
	var pathErr *os.PathError
	if !errors.As(err, &pathErr) {
		t.Error(err)
		return
	}
	held, herr := holders(pathErr.Path)
	if herr != nil {
		t.Logf("profile left behind: %v (holders unknown: %v)", err, herr)
		return
	}
	for _, h := range held {
		if strings.EqualFold(filepath.Clean(h.path), filepath.Clean(exe)) {
			t.Errorf("%v: still held by a running daemon %s (%s)", err, h.path, h.status)
			return
		}
	}
	t.Logf("profile left behind: %v (held by %+v)", err, held)
}

// removeTree deletes a directory tree bottom-up by path, without following
// links.
// Notes: not os.RemoveAll, which opens each directory relative to its parent
// with OBJ_DONT_REPARSE; on a Windows 11 build that open fails with ELOOP
// ("too many levels of symbolic links") for a folder below AppData\Local, where
// the profiles are (as setup's removeTree, packaging.md).
func removeTree(dir string) error {
	var paths []string
	err := filepath.WalkDir(dir, func(path string, _ fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		paths = append(paths, path)
		return nil
	})
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, path := range slices.Backward(paths) {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}

var (
	rstrtmgr            = windows.NewLazySystemDLL("rstrtmgr.dll")
	rmStartSession      = rstrtmgr.NewProc("RmStartSession")
	rmRegisterResources = rstrtmgr.NewProc("RmRegisterResources")
	rmGetList           = rstrtmgr.NewProc("RmGetList")
	rmEndSession        = rstrtmgr.NewProc("RmEndSession")
)

// rmProcessInfo is RM_PROCESS_INFO.
type rmProcessInfo struct {
	PID              uint32
	StartTime        windows.Filetime
	AppName          [256]uint16
	ServiceShortName [64]uint16
	AppType          uint32
	AppStatus        uint32
	TSSessionID      uint32
	Restartable      int32
}

// holder identifies one process that the Restart Manager reports holding a locked file.
type holder struct {
	pid    uint32
	path   string
	status string
}

// holders lists the processes that have file open, by image path where it can be read, through the
// Restart Manager.
func holders(file string) ([]holder, error) {
	var session uint32
	key := make([]uint16, 33) // CCH_RM_SESSION_KEY + 1
	r, _, _ := rmStartSession.Call(uintptr(unsafe.Pointer(&session)), 0, uintptr(unsafe.Pointer(&key[0])))
	runtime.KeepAlive(key)
	if r != 0 {
		return nil, windows.Errno(r)
	}
	defer rmEndSession.Call(uintptr(session))
	name, err := windows.UTF16PtrFromString(file)
	if err != nil {
		return nil, err
	}
	r, _, _ = rmRegisterResources.Call(uintptr(session), 1, uintptr(unsafe.Pointer(&name)), 0, 0, 0, 0)
	runtime.KeepAlive(name)
	if r != 0 {
		return nil, windows.Errno(r)
	}
	infos := make([]rmProcessInfo, 16)
	for {
		var needed, reasons uint32
		n := uint32(len(infos))
		r, _, _ := rmGetList.Call(uintptr(session), uintptr(unsafe.Pointer(&needed)), uintptr(unsafe.Pointer(&n)),
			uintptr(unsafe.Pointer(&infos[0])), uintptr(unsafe.Pointer(&reasons)))
		runtime.KeepAlive(infos)
		if windows.Errno(r) == windows.ERROR_MORE_DATA {
			infos = make([]rmProcessInfo, needed+4)
			continue
		}
		if r != 0 {
			return nil, windows.Errno(r)
		}
		var out []holder
		for _, p := range infos[:n] {
			out = append(out, describeHolder(p))
		}
		return out, nil
	}
}

// describeHolder returns the process's executable path and live/exited status for diagnostics.
func describeHolder(p rmProcessInfo) holder {
	const stillActive = 259
	h := holder{
		pid:    p.PID,
		path:   windows.UTF16ToString(p.AppName[:]),
		status: fmt.Sprintf("pid %d", p.PID),
	}
	proc, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, p.PID)
	if err != nil {
		return h
	}
	defer windows.CloseHandle(proc)
	buf := make([]uint16, windows.MAX_LONG_PATH)
	size := uint32(len(buf))
	if windows.QueryFullProcessImageName(proc, 0, &buf[0], &size) == nil {
		h.path = windows.UTF16ToString(buf[:size])
	}
	var code uint32
	if windows.GetExitCodeProcess(proc, &code) == nil {
		if code == stillActive {
			h.status = fmt.Sprintf("pid %d, active", p.PID)
		} else {
			h.status = fmt.Sprintf("pid %d, exited %#x", p.PID, code)
		}
	}
	return h
}
