package main

import (
	"bytes"
	"debug/macho"
	"encoding/binary"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/YuanZhe-99/Nextcloud-MyGo/internal/release"
)

// Mach-O load command IDs parsed directly from LoadBytes so weak/reexport
// libraries, LC_RPATH entries and LC_BUILD_VERSION minos are all inspected.
const (
	lcLoadDylib       uint32 = 0x0000000c
	lcLoadWeakDylib   uint32 = 0x80000018
	lcRpath           uint32 = 0x8000001c
	lcReexportDylib   uint32 = 0x8000001f
	lcLoadUpwardDylib uint32 = 0x80000023
	lcBuildVersion    uint32 = 0x00000032
	lcVersionMinMacOS uint32 = 0x00000024
)

// machoImage holds what the macOS architecture and closure checker needs from
// one Mach-O binary.
type machoImage struct {
	Fat      bool
	FatArchs []string
	CPU      macho.Cpu
	Imports  []string
	Rpaths   []string
	MinOS    [3]int
	HasMinOS bool
}

// describeMachO names the architecture of a single-slice Mach-O image.
func describeMachO(img machoImage) string {
	if img.Fat {
		return "universal (" + strings.Join(img.FatArchs, ", ") + ")"
	}
	switch img.CPU {
	case macho.CpuArm64:
		return "ARM64"
	case macho.CpuAmd64:
		return "x64"
	case macho.Cpu386:
		return "x86"
	default:
		return img.CPU.String()
	}
}

// inspectMachO reads a file's Mach-O architecture, imported dylibs, rpaths and
// macOS deployment target.
// Returns: isMachO=false with nil error for non-Mach-O files; an error for a
// Mach-O header that cannot be decoded.
func inspectMachO(name string) (img machoImage, isMachO bool, err error) {
	f, err := os.Open(name)
	if err != nil {
		return img, false, err
	}
	defer f.Close()
	var magicBytes [4]byte
	if _, err := io.ReadFull(f, magicBytes[:]); err != nil {
		return img, false, nil
	}
	be := binary.BigEndian.Uint32(magicBytes[:])
	le := binary.LittleEndian.Uint32(magicBytes[:])
	switch {
	case be == macho.MagicFat || le == macho.MagicFat || be == 0xcafebabf || le == 0xcafebabf:
		ff, ferr := macho.NewFatFile(f)
		if ferr != nil {
			// Java .class files share 0xCAFEBABE; ignore non-Mach-O fat headers.
			return img, false, nil
		}
		defer ff.Close()
		img.Fat = true
		for _, a := range ff.Arches {
			img.FatArchs = append(img.FatArchs, describeMachO(machoImage{CPU: a.Cpu}))
		}
		return img, true, nil
	case be == macho.Magic32 || le == macho.Magic32 || be == macho.Magic64 || le == macho.Magic64:
		mf, merr := macho.NewFile(f)
		if merr != nil {
			return img, true, fmt.Errorf("%s: %w", name, merr)
		}
		defer mf.Close()
		img.CPU = mf.Cpu
		bo := mf.ByteOrder
		for _, lc := range mf.Loads {
			raw := lc.Raw()
			if len(raw) < 8 {
				continue
			}
			cmd := bo.Uint32(raw[0:4])
			switch cmd {
			case lcLoadDylib, lcLoadWeakDylib, lcReexportDylib, lcLoadUpwardDylib:
				if s := loadString(raw, bo); s != "" {
					img.Imports = append(img.Imports, s)
				}
			case lcRpath:
				if s := loadString(raw, bo); s != "" {
					img.Rpaths = append(img.Rpaths, s)
				}
			case lcBuildVersion:
				if len(raw) >= 16 && bo.Uint32(raw[8:12]) == 1 { // PLATFORM_MACOS
					img.MinOS, img.HasMinOS = decodeMacVersion(bo.Uint32(raw[12:16])), true
				}
			case lcVersionMinMacOS:
				if len(raw) >= 12 {
					img.MinOS, img.HasMinOS = decodeMacVersion(bo.Uint32(raw[8:12])), true
				}
			}
		}
		return img, true, nil
	default:
		return img, false, nil
	}
}

// loadString extracts the NUL-terminated string referenced by a Mach-O lc_str
// offset at byte 8 of a load command.
func loadString(raw []byte, bo binary.ByteOrder) string {
	if len(raw) < 12 {
		return ""
	}
	off := int(bo.Uint32(raw[8:12]))
	if off < 0 || off >= len(raw) {
		return ""
	}
	s := raw[off:]
	if i := bytes.IndexByte(s, 0); i >= 0 {
		s = s[:i]
	}
	return string(s)
}

// decodeMacVersion unpacks Mach-O's XXXX.YY.ZZ 32-bit version word.
func decodeMacVersion(v uint32) [3]int {
	return [3]int{int(v >> 16), int((v >> 8) & 0xff), int(v & 0xff)}
}

// versionGreater reports whether a is strictly newer than b.
func versionGreater(a, b [3]int) bool {
	for i := range 3 {
		if a[i] != b[i] {
			return a[i] > b[i]
		}
	}
	return false
}

// parseMinOS parses "14.4" or "14.4.1" into a 3-part version tuple.
func parseMinOS(s string) ([3]int, bool) {
	var v [3]int
	parts := strings.Split(strings.TrimSpace(s), ".")
	if len(parts) < 2 || len(parts) > 3 {
		return v, false
	}
	for i, p := range parts {
		if _, err := fmt.Sscan(p, &v[i]); err != nil {
			return v, false
		}
	}
	return v, true
}

// plistString extracts one <key>name</key><string>value</string> entry from an
// XML Info.plist.
func plistString(data []byte, key string) string {
	re := regexp.MustCompile(`<key>` + regexp.QuoteMeta(key) + `</key>\s*<string>([^<]*)</string>`)
	m := re.FindSubmatch(data)
	if len(m) != 2 {
		return ""
	}
	return strings.TrimSpace(string(m[1]))
}

// systemDylib reports whether a Mach-O install name comes from macOS itself.
func systemDylib(imp string) bool {
	return strings.HasPrefix(imp, "/System/Library/") || strings.HasPrefix(imp, "/usr/lib/")
}

// checkMacOS inspects a macOS .app bundle or Mach-O binary.
// Returns: the number of Mach-O binaries inspected and one problem line per
// violation: non-native or universal binaries, unresolved or non-system dylib
// dependencies, host/build-tree LC_RPATH entries, deployment target above
// LSMinimumSystemVersion, broken/escaping symlinks, or missing bundle/license
// metadata.
func checkMacOS(root, arch string) (int, []string, error) {
	st, err := os.Stat(root)
	if err != nil {
		return 0, nil, err
	}
	isBundle := st.IsDir() && (strings.HasSuffix(root, ".app") || fileExists(filepath.Join(root, "Contents", "Info.plist")))
	base := root
	if !st.IsDir() {
		base = filepath.Dir(root)
	}
	execDir := base
	if isBundle {
		execDir = filepath.Join(root, "Contents", "MacOS")
	}

	var problems []string
	var maxMinOS [3]int
	hasMaxMinOS := false
	if isBundle {
		for _, rel := range []string{
			"Contents/Info.plist",
			"Contents/Resources/AppIcon.icns",
			"Contents/Resources/manifest.json",
			"Contents/Resources/qt.conf",
			"Contents/Resources/sync-exclude.lst",
			"Contents/MacOS/Nextcloud-MyGo",
			"Contents/MacOS/nextcloud-mygo-syncd",
		} {
			if !fileExists(filepath.Join(root, filepath.FromSlash(rel))) {
				problems = append(problems, fmt.Sprintf("bundle missing %s", rel))
			}
		}
		if err := requireNotices(filepath.Join(root, "Contents", "Resources")); err != nil {
			problems = append(problems, err.Error())
		}
		if m, err := release.ReadMacManifest(root); err != nil {
			problems = append(problems, err.Error())
		} else if m.Arch != arch {
			problems = append(problems, fmt.Sprintf("Contents/Resources/manifest.json arch is %s, want %s", m.Arch, arch))
		}
		if plistData, err := os.ReadFile(filepath.Join(root, "Contents", "Info.plist")); err == nil {
			if minStr := plistString(plistData, "LSMinimumSystemVersion"); minStr != "" {
				maxMinOS, hasMaxMinOS = parseMinOS(minStr)
			}
		}
	}

	type entry struct {
		path string
		rel  string
		img  machoImage
	}
	var machos []entry
	var execRpaths []string
	walk := func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type()&os.ModeSymlink != 0 {
			if isBundle {
				target, rerr := os.Readlink(p)
				if rerr != nil {
					problems = append(problems, fmt.Sprintf("%s: unreadable symlink: %v", p, rerr))
					return nil
				}
				rel, _ := filepath.Rel(root, p)
				if strings.HasPrefix(target, "/") {
					problems = append(problems, fmt.Sprintf("%s: absolute symlink target %q", filepath.ToSlash(rel), target))
					return nil
				}
				resolved := filepath.Clean(filepath.Join(filepath.Dir(p), filepath.FromSlash(target)))
				rrel, rerr := filepath.Rel(root, resolved)
				if rerr != nil || rrel == ".." || strings.HasPrefix(rrel, ".."+string(filepath.Separator)) {
					problems = append(problems, fmt.Sprintf("%s: symlink %q escapes bundle", filepath.ToSlash(rel), target))
					return nil
				}
				if _, serr := os.Stat(p); serr != nil {
					problems = append(problems, fmt.Sprintf("%s: broken symlink -> %q", filepath.ToSlash(rel), target))
				}
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		img, ok, err := inspectMachO(p)
		if err != nil {
			return err
		}
		if !ok {
			if isBundle {
				rel, _ := filepath.Rel(base, p)
				if path.Dir(filepath.ToSlash(rel)) == "Contents/MacOS" {
					problems = append(problems, fmt.Sprintf("%s is not a Mach-O executable (data files belong in Contents/Resources)", filepath.ToSlash(rel)))
				}
			}
			return nil
		}
		rel, _ := filepath.Rel(base, p)
		rel = filepath.ToSlash(rel)
		machos = append(machos, entry{path: p, rel: rel, img: img})
		if isBundle && path.Dir(rel) == "Contents/MacOS" {
			execRpaths = append(execRpaths, img.Rpaths...)
		}
		return nil
	}
	if st.IsDir() {
		err = filepath.WalkDir(root, walk)
	} else {
		err = walk(root, fs.FileInfoToDirEntry(st), nil)
	}
	if err != nil {
		return 0, nil, err
	}

	resolveToken := func(tok, loaderDir string) (string, bool) {
		switch {
		case strings.HasPrefix(tok, "@loader_path/"):
			return filepath.Clean(filepath.Join(loaderDir, filepath.FromSlash(strings.TrimPrefix(tok, "@loader_path/")))), true
		case tok == "@loader_path":
			return filepath.Clean(loaderDir), true
		case strings.HasPrefix(tok, "@executable_path/"):
			return filepath.Clean(filepath.Join(execDir, filepath.FromSlash(strings.TrimPrefix(tok, "@executable_path/")))), true
		case tok == "@executable_path":
			return filepath.Clean(execDir), true
		default:
			return "", false
		}
	}
	insideBase := func(p string) bool {
		rel, err := filepath.Rel(base, p)
		return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
	}

	for _, e := range machos {
		got := describeMachO(e.img)
		if got != arch {
			problems = append(problems, fmt.Sprintf("%s is %s, not %s", e.rel, got, arch))
			continue
		}
		if hasMaxMinOS && e.img.HasMinOS && versionGreater(e.img.MinOS, maxMinOS) {
			problems = append(problems, fmt.Sprintf("%s requires macOS %d.%d, above LSMinimumSystemVersion %d.%d",
				e.rel, e.img.MinOS[0], e.img.MinOS[1], maxMinOS[0], maxMinOS[1]))
		}
		loaderDir := filepath.Dir(e.path)
		for _, rp := range e.img.Rpaths {
			resolved, ok := resolveToken(rp, loaderDir)
			if !ok || !insideBase(resolved) {
				problems = append(problems, fmt.Sprintf("%s has non-bundle LC_RPATH %q", e.rel, rp))
			}
		}
		rpaths := append(append([]string(nil), e.img.Rpaths...), execRpaths...)
		for _, imp := range e.img.Imports {
			if systemDylib(imp) {
				continue
			}
			resolved := false
			switch {
			case strings.HasPrefix(imp, "@loader_path/"), strings.HasPrefix(imp, "@executable_path/"):
				if target, ok := resolveToken(imp, loaderDir); ok && insideBase(target) && fileExists(target) {
					resolved = true
				}
			case strings.HasPrefix(imp, "@rpath/"):
				suffix := filepath.FromSlash(strings.TrimPrefix(imp, "@rpath/"))
				for _, rp := range rpaths {
					rpDir, ok := resolveToken(rp, loaderDir)
					if !ok {
						continue
					}
					cand := filepath.Clean(filepath.Join(rpDir, suffix))
					if insideBase(cand) && fileExists(cand) {
						resolved = true
						break
					}
				}
			}
			if !resolved {
				problems = append(problems, fmt.Sprintf("%s links %s, which neither the bundle nor macOS provides", e.rel, imp))
			}
		}
	}
	return len(machos), problems, nil
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}
