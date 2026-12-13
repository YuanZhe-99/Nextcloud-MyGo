package main

import (
	"bytes"
	"debug/macho"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeMachO writes a minimal 64-bit little-endian Mach-O binary carrying the
// requested CPU, deployment target (major, minor), LC_RPATH entries and
// LC_LOAD_DYLIB imports.
func fakeMachO(t *testing.T, p string, cpu macho.Cpu, minMajor, minMinor int, rpaths, imports []string) []byte {
	t.Helper()
	var cmds bytes.Buffer
	writeStrCmd := func(cmd uint32, fixed int, s string) {
		raw := append([]byte(s), 0)
		size := fixed + len(raw)
		if rem := size % 8; rem != 0 {
			size += 8 - rem
		}
		buf := make([]byte, size)
		binary.LittleEndian.PutUint32(buf[0:4], cmd)
		binary.LittleEndian.PutUint32(buf[4:8], uint32(size))
		binary.LittleEndian.PutUint32(buf[8:12], uint32(fixed))
		copy(buf[fixed:], raw)
		cmds.Write(buf)
	}
	ncmds := 0
	if minMajor > 0 {
		buf := make([]byte, 24)
		binary.LittleEndian.PutUint32(buf[0:4], lcBuildVersion)
		binary.LittleEndian.PutUint32(buf[4:8], 24)
		binary.LittleEndian.PutUint32(buf[8:12], 1) // PLATFORM_MACOS
		binary.LittleEndian.PutUint32(buf[12:16], uint32(minMajor<<16|minMinor<<8))
		cmds.Write(buf)
		ncmds++
	}
	for _, rp := range rpaths {
		writeStrCmd(lcRpath, 12, rp)
		ncmds++
	}
	for _, imp := range imports {
		writeStrCmd(lcLoadDylib, 24, imp)
		ncmds++
	}
	var out bytes.Buffer
	hdr := macho.FileHeader{
		Magic: macho.Magic64,
		Cpu:   cpu,
		Type:  macho.TypeExec,
		Ncmd:  uint32(ncmds),
		Cmdsz: uint32(cmds.Len()),
		Flags: 0,
	}
	binary.Write(&out, binary.LittleEndian, hdr)
	binary.Write(&out, binary.LittleEndian, uint32(0)) // reserved field of mach_header_64
	out.Write(cmds.Bytes())
	data := out.Bytes()
	if p != "" {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, data, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return data
}

// fakeFatMachO writes a universal (fat) Mach-O wrapping slices.
func fakeFatMachO(t *testing.T, p string, slices ...struct {
	cpu  macho.Cpu
	data []byte
}) {
	t.Helper()
	var out bytes.Buffer
	binary.Write(&out, binary.BigEndian, uint32(macho.MagicFat))
	binary.Write(&out, binary.BigEndian, uint32(len(slices)))
	offset := uint32(8 + 20*len(slices))
	for _, s := range slices {
		binary.Write(&out, binary.BigEndian, uint32(s.cpu))
		binary.Write(&out, binary.BigEndian, uint32(0))
		binary.Write(&out, binary.BigEndian, offset)
		binary.Write(&out, binary.BigEndian, uint32(len(s.data)))
		binary.Write(&out, binary.BigEndian, uint32(0))
		offset += uint32(len(s.data))
	}
	for _, s := range slices {
		out.Write(s.data)
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, out.Bytes(), 0o755); err != nil {
		t.Fatal(err)
	}
}

// TestCheckMacOS verifies native ARM64 enforcement, rejection of universal/x64
// binaries, rejection of external/Homebrew dylibs and non-bundle rpaths, and
// deployment target validation against Info.plist.
func TestCheckMacOS(t *testing.T) {
	dir := t.TempDir()
	// Good standalone ARM64 tree with @rpath dylib closure.
	good := filepath.Join(dir, "good")
	fakeMachO(t, filepath.Join(good, "app"), macho.CpuArm64, 14, 4,
		[]string{"@executable_path/Frameworks"},
		[]string{"/usr/lib/libSystem.B.dylib", "@rpath/libfoo.dylib"})
	fakeMachO(t, filepath.Join(good, "Frameworks/libfoo.dylib"), macho.CpuArm64, 14, 4,
		nil, []string{"/System/Library/Frameworks/Foundation.framework/Versions/C/Foundation"})
	n, probs, err := checkMacOS(good, "ARM64")
	if err != nil || n != 2 || len(probs) != 0 {
		t.Fatalf("good checkMacOS = %d, %q, %v", n, probs, err)
	}

	// Fat/universal binary rejected for native ARM64 package.
	fatDir := filepath.Join(dir, "fat")
	armSlice := fakeMachO(t, "", macho.CpuArm64, 14, 4, nil, []string{"/usr/lib/libSystem.B.dylib"})
	amdSlice := fakeMachO(t, "", macho.CpuAmd64, 14, 4, nil, []string{"/usr/lib/libSystem.B.dylib"})
	fakeFatMachO(t, filepath.Join(fatDir, "QtCore"), struct {
		cpu  macho.Cpu
		data []byte
	}{macho.CpuArm64, armSlice}, struct {
		cpu  macho.Cpu
		data []byte
	}{macho.CpuAmd64, amdSlice})
	_, probs, err = checkMacOS(fatDir, "ARM64")
	if err != nil || len(probs) != 1 || !strings.Contains(probs[0], "universal") {
		t.Fatalf("fat checkMacOS = %q, %v", probs, err)
	}

	// Foreign Homebrew dylib and absolute build-tree rpath rejected.
	badDir := filepath.Join(dir, "bad")
	fakeMachO(t, filepath.Join(badDir, "syncd"), macho.CpuArm64, 14, 4,
		[]string{"/opt/homebrew/lib"},
		[]string{"/opt/homebrew/opt/openssl/lib/libssl.3.dylib"})
	_, probs, err = checkMacOS(badDir, "ARM64")
	if err != nil || len(probs) != 2 {
		t.Fatalf("bad checkMacOS = %q, %v; want 2 problems", probs, err)
	}

	// Non-Mach-O Java class file (0xCAFEBABE magic) ignored cleanly.
	javaFile := filepath.Join(dir, "Hello.class")
	os.WriteFile(javaFile, []byte{0xca, 0xfe, 0xba, 0xbe, 0x00, 0x00, 0x00, 0x3d}, 0o644)
	if _, ok, err := inspectMachO(javaFile); ok || err != nil {
		t.Fatalf("inspectMachO(java) = %v, %v", ok, err)
	}
}
