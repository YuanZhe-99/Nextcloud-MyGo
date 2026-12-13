package release

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/YuanZhe-99/Nextcloud-MyGo/internal/version"
)

// The update channel of a signed release, set by tools/package.ps1 or
// tools/package-macos.sh with -ldflags -X only when the package is built with
// the update signing key (MYGO_UPDATER_PRIVATE_KEY): UpdateFeed is the
// directory the manifests are read from (ending in "/") and UpdateKey the
// public key of mygo.json's updates.publicKey. A build without them offers no
// updates.
var (
	UpdateFeed string
	UpdateKey  string
)

// Limits of what an update check downloads, as MyGo's updater has them.
const (
	maxUpdateManifest = 1 << 20
	maxUpdateArchive  = 1 << 30
)

// Entries of an update archive: what it says it is, and the Windows installer
// or macOS application bundle.
const (
	updateInfoName  = "update.json"
	updateSetupName = "setup.exe"
	updateAppName   = "Nextcloud MyGo.app"
)

var plainVersion = regexp.MustCompile(`^\d+\.\d+\.\d+$`)

// Update is a newer package offered by the update feed: the manifest
// update-<goos>-<goarch>.json in MyGo's update format (`mygo build`'s
// update.Manifest), whose archive holds this product's Windows per-user
// installer or macOS application bundle.
// Notes: the manifest itself is not signed; the archive is (Ed25519 over its
// SHA-256, keys from `mygo keygen`), and Download trusts only what the signed
// archive's update.json states about product, OS, version and architecture.
type Update struct {
	Version   string `json:"version"`
	Notes     string `json:"notes,omitempty"`
	Date      string `json:"date,omitempty"`
	URL       string `json:"url"`
	Size      int64  `json:"size"`
	Signature string `json:"signature"`

	// manifest is where the manifest was read, which a relative URL
	// resolves against.
	manifest *url.URL
}

// updateInfo is the update.json inside a signed archive.
type updateInfo struct {
	Product string `json:"product"`
	OS      string `json:"os,omitempty"` // "" means "windows"
	Version string `json:"version"`
	Arch    string `json:"arch"`
}

// Getter opens a URL of the update feed.
type Getter func(ctx context.Context, rawURL string) (io.ReadCloser, error)

// normalizeOS maps "" to "windows" and validates supported update targets.
func normalizeOS(goos string) string {
	if goos == "" {
		return "windows"
	}
	return goos
}

// UpdateManifestNameFor returns the feed's manifest for goos ("windows" or
// "darwin") and arch ("ARM64" or "x64"), named as MyGo names its targets:
// update-windows-arm64.json, update-darwin-arm64.json.
func UpdateManifestNameFor(goos, arch string) string {
	goos = normalizeOS(goos)
	if goos != "windows" && goos != "darwin" {
		return ""
	}
	goarch := map[string]string{"ARM64": "arm64", "x64": "amd64"}[arch]
	if goarch == "" {
		return ""
	}
	return "update-" + goos + "-" + goarch + ".json"
}

// UpdateManifestName returns the Windows feed manifest of an architecture
// ("ARM64" or "x64"), named as MyGo names its targets: update-windows-arm64.json.
func UpdateManifestName(arch string) string {
	return UpdateManifestNameFor("windows", arch)
}

// UpdateArchiveNameFor returns the signed archive name for goos, version and arch.
func UpdateArchiveNameFor(goos, version, arch string) string {
	if normalizeOS(goos) == "darwin" {
		return "Nextcloud-MyGo-" + version + "-macos-" + strings.ToLower(arch) + "-update.zip"
	}
	return "Nextcloud-MyGo-" + version + "-" + strings.ToLower(arch) + "-update.zip"
}

// UpdateArchiveName returns the signed Windows archive of a version and architecture.
func UpdateArchiveName(version, arch string) string {
	return UpdateArchiveNameFor("windows", version, arch)
}

// HTTPGet fetches rawURL for the update feed.
// Notes: only HTTPS, or plain HTTP to a loopback address (local tests), as
// MyGo's updater allows; a redirect may not leave HTTPS. TLS is verified as
// always.
func HTTPGet(ctx context.Context, rawURL string) (io.ReadCloser, error) {
	if err := allowedURL(rawURL); err != nil {
		return nil, err
	}
	c := &http.Client{CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 10 {
			return errors.New("too many redirects")
		}
		return allowedURL(req.URL.String())
	}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("GET %s: %s", rawURL, resp.Status)
	}
	return resp.Body, nil
}

// allowedURL accepts https URLs and http ones to a loopback host.
func allowedURL(rawURL string) error {
	u, err := url.Parse(rawURL)
	if err != nil {
		return err
	}
	if u.Scheme == "https" {
		return nil
	}
	if ip := net.ParseIP(u.Hostname()); u.Scheme == "http" && (u.Hostname() == "localhost" || ip != nil && ip.IsLoopback()) {
		return nil
	}
	return fmt.Errorf("update URL %s is not HTTPS", rawURL)
}

// CheckUpdateFor reads the feed's manifest for goos and arch and returns it
// when it offers a version newer than current, or nil.
// Inputs: feed is a directory URL ending in "/"; get fetches it (HTTPGet).
func CheckUpdateFor(ctx context.Context, get Getter, feed, goos, arch, current string) (*Update, error) {
	manifestName := UpdateManifestNameFor(goos, arch)
	if manifestName == "" {
		return nil, fmt.Errorf("unsupported update target %s/%s", goos, arch)
	}
	base, err := url.Parse(feed)
	if err != nil {
		return nil, err
	}
	m := base.JoinPath(manifestName)
	body, err := get(ctx, m.String())
	if err != nil {
		return nil, err
	}
	defer body.Close()
	var u Update
	if err := json.NewDecoder(io.LimitReader(body, maxUpdateManifest)).Decode(&u); err != nil {
		return nil, fmt.Errorf("update manifest: %w", err)
	}
	if !plainVersion.MatchString(u.Version) || u.URL == "" || u.Signature == "" {
		return nil, errors.New("update manifest is incomplete")
	}
	if !version.Older(current, u.Version) {
		return nil, nil
	}
	u.manifest = m
	return &u, nil
}

// CheckUpdate reads the Windows feed manifest for arch and returns it when it
// offers a version newer than current, or nil.
func CheckUpdate(ctx context.Context, get Getter, feed, arch, current string) (*Update, error) {
	return CheckUpdateFor(ctx, get, feed, "windows", arch, current)
}

// DownloadFor fetches the update's archive into dir, checks its size and its
// signature against key, and returns the Windows installer or extracted macOS
// .app bundle it carries.
// Inputs: key is the base64 Ed25519 public key (UpdateKey); goos, arch and
// current describe the running package.
// Returns: the path of the extracted installer (Windows) or .app bundle (macOS)
// inside dir.
// Side effects: writes the archive (removed again) and the extracted payload in
// dir; removes partial output on any error.
// Notes: refuses an archive signed with another key or changed after signing,
// and one whose signed update.json names another product, another OS, another
// version than the manifest, another architecture or a version not newer than
// current, so that a changed manifest cannot offer an older signed package
// (PLAN.md §16.2).
func (u *Update) DownloadFor(ctx context.Context, get Getter, key, goos, arch, current, dir string) (string, error) {
	goos = normalizeOS(goos)
	if UpdateManifestNameFor(goos, arch) == "" {
		return "", fmt.Errorf("unsupported update target %s/%s", goos, arch)
	}
	pub, err := base64.StdEncoding.DecodeString(strings.TrimSpace(key))
	if err != nil || len(pub) != ed25519.PublicKeySize {
		return "", errors.New("invalid update public key")
	}
	sig, err := base64.StdEncoding.DecodeString(u.Signature)
	if err != nil {
		return "", errors.New("invalid update signature")
	}
	if u.Size <= 0 || u.Size > maxUpdateArchive {
		return "", fmt.Errorf("invalid update size %d", u.Size)
	}
	src, err := url.Parse(u.URL)
	if err != nil {
		return "", err
	}
	if u.manifest != nil {
		src = u.manifest.ResolveReference(src)
	}
	body, err := get(ctx, src.String())
	if err != nil {
		return "", err
	}
	defer body.Close()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	archive := filepath.Join(dir, UpdateArchiveNameFor(goos, u.Version, arch))
	defer os.Remove(archive)
	f, err := os.Create(archive)
	if err != nil {
		return "", err
	}
	sum := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, sum), io.LimitReader(body, u.Size+1))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return "", fmt.Errorf("downloading the update: %w", err)
	}
	if n != u.Size {
		return "", fmt.Errorf("downloaded %d bytes of the update, want %d", n, u.Size)
	}
	if !ed25519.Verify(pub, sum.Sum(nil), sig) {
		return "", errors.New("the update is not signed with this app's key")
	}

	z, err := zip.OpenReader(archive)
	if err != nil {
		return "", err
	}
	defer z.Close()
	var info updateInfo
	if err := readZipJSON(&z.Reader, updateInfoName, &info); err != nil {
		return "", err
	}
	infoOS := normalizeOS(info.OS)
	switch {
	case info.Product != "Nextcloud-MyGo":
		return "", fmt.Errorf("the update is for %q", info.Product)
	case infoOS != goos:
		return "", fmt.Errorf("the update is for %s, this is %s", infoOS, goos)
	case info.Version != u.Version:
		return "", fmt.Errorf("the signed update is version %s, the manifest says %s", info.Version, u.Version)
	case info.Arch != arch:
		return "", fmt.Errorf("the update is for %s, this is %s", info.Arch, arch)
	case !version.Older(current, info.Version):
		return "", fmt.Errorf("the update %s is not newer than %s", info.Version, current)
	}
	if goos == "darwin" {
		return extractMacApp(&z.Reader, dir, info.Version, arch)
	}
	in, err := z.Open(updateSetupName)
	if err != nil {
		return "", err
	}
	defer in.Close()
	setup := filepath.Join(dir, "Nextcloud-MyGo-"+info.Version+"-"+strings.ToLower(arch)+"-setup.exe")
	out, err := os.Create(setup)
	if err != nil {
		return "", err
	}
	_, err = io.Copy(out, in)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(setup)
		return "", err
	}
	return setup, nil
}

// Download fetches a Windows update archive into dir, checks its signature and
// returns the installer path it carries.
func (u *Update) Download(ctx context.Context, get Getter, key, arch, current, dir string) (string, error) {
	return u.DownloadFor(ctx, get, key, "windows", arch, current, dir)
}

// extractMacApp unpacks a signed macOS .app update archive into dir while
// preserving symlinks and executable permissions, rejecting any path or symlink
// that escapes the bundle root.
func extractMacApp(z *zip.Reader, dir, wantVersion, wantArch string) (string, error) {
	destRoot := filepath.Join(dir, updateAppName)
	os.RemoveAll(destRoot)
	cleanup := func(err error) (string, error) {
		os.RemoveAll(destRoot)
		return "", err
	}
	prefix := updateAppName + "/"
	found := false
	for _, f := range z.File {
		if f.Name == updateInfoName {
			continue
		}
		if strings.Contains(f.Name, `\`) {
			return cleanup(fmt.Errorf("update archive: unsafe path %q", f.Name))
		}
		trimmed := strings.TrimSuffix(f.Name, "/")
		if trimmed != updateAppName && !strings.HasPrefix(f.Name, prefix) {
			return cleanup(fmt.Errorf("update archive: unexpected entry %q", f.Name))
		}
		clean := path.Clean(trimmed)
		if !Local(clean) || (clean != updateAppName && !strings.HasPrefix(clean, prefix)) {
			return cleanup(fmt.Errorf("update archive: unsafe path %q", f.Name))
		}
		found = true
		dst := filepath.Join(dir, filepath.FromSlash(clean))
		mode := f.Mode()
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(dst, 0o755); err != nil {
				return cleanup(err)
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return cleanup(err)
		}
		if mode&os.ModeSymlink != 0 {
			rc, err := f.Open()
			if err != nil {
				return cleanup(err)
			}
			targetBytes, err := io.ReadAll(io.LimitReader(rc, 4096))
			rc.Close()
			if err != nil {
				return cleanup(err)
			}
			target := string(targetBytes)
			if err := validateBundleSymlink(destRoot, dst, target); err != nil {
				return cleanup(err)
			}
			if err := os.Symlink(target, dst); err != nil {
				return cleanup(err)
			}
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return cleanup(err)
		}
		perm := mode.Perm()
		if perm == 0 {
			perm = 0o644
		}
		out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, perm)
		if err != nil {
			rc.Close()
			return cleanup(err)
		}
		_, err = io.Copy(out, rc)
		rc.Close()
		if cerr := out.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return cleanup(err)
		}
	}
	if !found {
		return cleanup(errors.New("update archive: missing Nextcloud MyGo.app"))
	}
	m, err := ReadMacManifest(destRoot)
	if err != nil {
		return cleanup(err)
	}
	if m.Version != wantVersion || m.Arch != wantArch {
		return cleanup(fmt.Errorf("update bundle manifest says %s %s, want %s %s", m.Version, m.Arch, wantVersion, wantArch))
	}
	for _, rel := range []string{m.UI.Executable, m.SyncD.Executable} {
		if !Local(rel) {
			return cleanup(fmt.Errorf("update bundle: unsafe executable path %q", rel))
		}
		if st, err := os.Stat(filepath.Join(destRoot, filepath.FromSlash(rel))); err != nil || st.IsDir() {
			return cleanup(fmt.Errorf("update bundle missing %s", rel))
		}
	}
	return destRoot, nil
}

// validateBundleSymlink ensures a symlink inside root stays within root.
func validateBundleSymlink(root, linkPath, target string) error {
	if target == "" || strings.HasPrefix(target, "/") || strings.Contains(target, `\`) {
		return fmt.Errorf("update archive: unsafe symlink target %q", target)
	}
	resolved := filepath.Clean(filepath.Join(filepath.Dir(linkPath), filepath.FromSlash(target)))
	rel, err := filepath.Rel(root, resolved)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return fmt.Errorf("update archive: symlink %q escapes bundle root", target)
	}
	return nil
}

// readZipJSON decodes one small JSON entry of an archive.
func readZipJSON(z *zip.Reader, name string, v any) error {
	f, err := z.Open(name)
	if err != nil {
		return fmt.Errorf("update archive: %w", err)
	}
	defer f.Close()
	return json.NewDecoder(io.LimitReader(f, maxUpdateManifest)).Decode(v)
}

// SignUpdateFor writes the signed update of one package into dir: the archive
// UpdateArchiveNameFor and its manifest UpdateManifestNameFor, which names the
// archive relative to itself.
// Inputs: key is the private key of `mygo keygen`; goos is "windows" or
// "darwin"; source is the Windows setup executable or macOS .app bundle;
// version and arch are the package's.
// Side effects: writes the two files; the key is only used to sign.
func SignUpdateFor(key ed25519.PrivateKey, goos, source, version, arch, dir string) error {
	goos = normalizeOS(goos)
	manifestName := UpdateManifestNameFor(goos, arch)
	if !plainVersion.MatchString(version) || manifestName == "" {
		return fmt.Errorf("cannot sign version %q for %s/%s", version, goos, arch)
	}
	infoObj := updateInfo{Product: "Nextcloud-MyGo", Version: version, Arch: arch}
	if goos != "windows" {
		infoObj.OS = goos
	}
	info, _ := json.Marshal(infoObj)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	name := UpdateArchiveNameFor(goos, version, arch)
	finalPath := filepath.Join(dir, name)
	tmpPath := finalPath + ".tmp"
	f, err := os.Create(tmpPath)
	if err != nil {
		return err
	}
	cleanup := func(err error) error {
		f.Close()
		os.Remove(tmpPath)
		return err
	}
	sum := sha256.New()
	var size int64
	cw := &countWriter{w: io.MultiWriter(f, sum), n: &size}
	zw := zip.NewWriter(cw)
	now := time.Now()
	w, err := zw.CreateHeader(&zip.FileHeader{Name: updateInfoName, Method: zip.Store, Modified: now})
	if err != nil {
		return cleanup(err)
	}
	if _, err := io.Copy(w, bytes.NewReader(info)); err != nil {
		return cleanup(err)
	}
	if goos == "darwin" {
		if err := addMacAppToZip(zw, source, version, arch); err != nil {
			return cleanup(err)
		}
	} else {
		in, err := os.Open(source)
		if err != nil {
			return cleanup(err)
		}
		w, err := zw.CreateHeader(&zip.FileHeader{Name: updateSetupName, Method: zip.Store, Modified: now})
		if err != nil {
			in.Close()
			return cleanup(err)
		}
		_, err = io.Copy(w, in)
		in.Close()
		if err != nil {
			return cleanup(err)
		}
	}
	if err := zw.Close(); err != nil {
		return cleanup(err)
	}
	if err := f.Close(); err != nil {
		os.Remove(tmpPath)
		return err
	}
	if err := os.Rename(tmpPath, finalPath); err != nil {
		os.Remove(tmpPath)
		return err
	}
	m, _ := json.MarshalIndent(Update{
		Version:   version,
		Notes:     "Nextcloud MyGo " + version,
		Date:      time.Now().UTC().Format(time.RFC3339),
		URL:       url.PathEscape(name),
		Size:      size,
		Signature: base64.StdEncoding.EncodeToString(ed25519.Sign(key, sum.Sum(nil))),
	}, "", "  ")
	return os.WriteFile(filepath.Join(dir, manifestName), append(m, '\n'), 0o644)
}

// SignUpdate writes the signed Windows update of one installer into dir.
func SignUpdate(key ed25519.PrivateKey, setup, version, arch, dir string) error {
	return SignUpdateFor(key, "windows", setup, version, arch, dir)
}

// addMacAppToZip archives a macOS .app bundle under Nextcloud MyGo.app/,
// preserving directory structure, file permissions and internal symlinks.
func addMacAppToZip(zw *zip.Writer, appPath, wantVersion, wantArch string) error {
	m, err := ReadMacManifest(appPath)
	if err != nil {
		return err
	}
	if m.Version != wantVersion || m.Arch != wantArch {
		return fmt.Errorf("%s manifest says %s %s, want %s %s", appPath, m.Version, m.Arch, wantVersion, wantArch)
	}
	return filepath.WalkDir(appPath, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(appPath, p)
		if err != nil {
			return err
		}
		zipPath := updateAppName
		if rel != "." {
			zipPath = updateAppName + "/" + filepath.ToSlash(rel)
		}
		fi, err := os.Lstat(p)
		if err != nil {
			return err
		}
		hdr, err := zip.FileInfoHeader(fi)
		if err != nil {
			return err
		}
		hdr.Name = zipPath
		if fi.IsDir() {
			hdr.Name += "/"
			hdr.Method = zip.Store
			_, err := zw.CreateHeader(hdr)
			return err
		}
		if fi.Mode()&os.ModeSymlink != 0 {
			target, err := os.Readlink(p)
			if err != nil {
				return err
			}
			if err := validateBundleSymlink(appPath, p, target); err != nil {
				return err
			}
			hdr.Method = zip.Store
			hdr.SetMode(fi.Mode())
			w, err := zw.CreateHeader(hdr)
			if err != nil {
				return err
			}
			_, err = io.WriteString(w, target)
			return err
		}
		hdr.Method = zip.Deflate
		hdr.SetMode(fi.Mode())
		w, err := zw.CreateHeader(hdr)
		if err != nil {
			return err
		}
		in, err := os.Open(p)
		if err != nil {
			return err
		}
		defer in.Close()
		_, err = io.Copy(w, in)
		return err
	})
}

type countWriter struct {
	w io.Writer
	n *int64
}

func (c *countWriter) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	*c.n += int64(n)
	return n, err
}
