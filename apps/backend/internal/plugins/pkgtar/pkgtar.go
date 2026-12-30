// Package pkgtar implements the kandev plugin package format described in
// docs/plans/plugins/GRPC-CONTRACT.md §6: a tar.gz archive containing
// manifest.yaml, a set of per-platform server/ executables, an optional
// ui/ bundle, and a checksums.txt covering every other file. Inspect reads
// only the manifest (no disk writes); Install verifies and atomically
// extracts a package into a per-plugin, per-version directory; Remove
// deletes an installed plugin's directory tree.
package pkgtar

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"github.com/kandev/kandev/internal/plugins/manifest"
)

// pluginIDPattern mirrors the manifest id rule: a single clean path segment
// of lowercase alphanumerics, dots, underscores, and hyphens. Used as an
// inline barrier before any id is joined into a filesystem path.
var pluginIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)

const (
	manifestFileName  = "manifest.yaml"
	checksumsFileName = "checksums.txt"

	// MaxPackageBytes bounds compressed uploads and expanded UI-only and registry packages.
	MaxPackageBytes = 200 << 20
	// MaxManifestSize caps how much of manifest.yaml Inspect will read into
	// memory before giving up.
	MaxManifestSize = 1 << 20 // 1 MiB
)

// maxPackageFileSize caps any single file's size during Install, and
// maxPackageTotalSize caps the sum of all files' ACTUAL (decompressed)
// bytes copied during Install — see readArchiveLimited. Declared as vars (not
// consts), purely so this package's own
// tests can override them to exercise the cap logic against small fixtures.
var (
	maxPackageFileSize  int64 = MaxPackageBytes // 200 MiB
	maxPackageTotalSize int64 = 256 << 20       // 256 MiB across all platforms
)

// Sentinel errors returned (wrapped) by Install. Use errors.Is to check for
// a specific failure category.
var (
	ErrPackageTooLarge = errors.New("pkgtar: package too large")
	// ErrManifestInvalid means manifest.yaml is missing, fails to parse,
	// fails manifest.Validate(), or is not a runtime-managed manifest
	// (manifest.IsManaged() == false).
	ErrManifestInvalid = errors.New("pkgtar: manifest invalid")
	// ErrMissingChecksums means the package has no checksums.txt entry.
	ErrMissingChecksums = errors.New("pkgtar: missing checksums.txt")
	// ErrUnlistedFile means the package contains a file that checksums.txt
	// does not list.
	ErrUnlistedFile = errors.New("pkgtar: file not listed in checksums.txt")
	// ErrChecksumMismatch means a file's sha256 does not match the value
	// recorded in checksums.txt.
	ErrChecksumMismatch = errors.New("pkgtar: checksum mismatch")
	// ErrPathTraversal means an archive entry's path escapes the package
	// root (absolute path, "..", or a symlink/hardlink entry).
	ErrPathTraversal = errors.New("pkgtar: unsafe archive path")
	// ErrPlatformNotSupported means the manifest does not declare an
	// executable for the current host's runtime.GOOS-runtime.GOARCH.
	ErrPlatformNotSupported = errors.New("pkgtar: host platform not supported by package")
	// ErrVersionExists means destRoot/<id>/<version> already exists.
	ErrVersionExists = errors.New("pkgtar: version already installed")
)

// InstallResult describes the outcome of a successful Install.
type InstallResult struct {
	// Manifest is the parsed, validated manifest.yaml of the installed
	// package.
	Manifest *manifest.Manifest
	// InstallPath is the absolute path the package was extracted to:
	// destRoot/<id>/<version>.
	InstallPath string
	// Version is Manifest.Version, duplicated here for convenience.
	Version string
}

// VerifyResult describes a package that passed the archive, checksum, and
// manifest safety gates without being installed.
type VerifyResult struct {
	Manifest *manifest.Manifest
}

// Inspect streams r (a kandev plugin tar.gz package), extracts only
// manifest.yaml into memory (capped at MaxManifestSize), and parses +
// validates it. It performs no checksum verification and writes nothing to
// disk; it exists to preview a package's declared capabilities before
// installing it.
func Inspect(r io.Reader) (*manifest.Manifest, error) {
	return UIOnlyPolicy{}.inspect(r)
}

func (p UIOnlyPolicy) inspect(r io.Reader) (*manifest.Manifest, error) {
	tr, closeReader, err := openTarGz(r, maxPackageTotalSize)
	if err != nil {
		return nil, err
	}
	defer closeReader()

	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil, fmt.Errorf("pkgtar: %s not found in package", manifestFileName)
		}
		if err != nil {
			return nil, fmt.Errorf("pkgtar: reading tar entry: %w", err)
		}
		if hdr.Typeflag != tar.TypeReg {
			continue
		}
		name, err := cleanArchivePath(hdr.Name)
		if err != nil || name != manifestFileName {
			continue
		}
		return p.parseManifestEntry(tr, hdr.Size)
	}
}

// parseManifestEntry reads a manifest.yaml tar entry (capped at
// MaxManifestSize) and parses + validates it.
func (p UIOnlyPolicy) parseManifestEntry(tr *tar.Reader, size int64) (*manifest.Manifest, error) {
	if size > MaxManifestSize {
		return nil, fmt.Errorf("pkgtar: %s exceeds max size of %d bytes", manifestFileName, MaxManifestSize)
	}
	data, err := readCapped(tr, MaxManifestSize)
	if err != nil {
		return nil, fmt.Errorf("pkgtar: reading %s: %w", manifestFileName, err)
	}
	m, err := manifest.Parse(data)
	if err != nil {
		return nil, fmt.Errorf("pkgtar: parsing %s: %w", manifestFileName, err)
	}
	if err := p.validate(m); err != nil {
		return nil, fmt.Errorf("pkgtar: invalid %s: %w", manifestFileName, err)
	}
	return m, nil
}

// Install verifies and atomically extracts a kandev plugin package (tar.gz,
// read fully from r) into destRoot/<id>/<version>/, per
// docs/plans/plugins/GRPC-CONTRACT.md §6:
//
//  1. Read the whole archive (size-capped, path-traversal-rejected).
//  2. Require checksums.txt covering every other file; verify every hash
//     and reject unlisted files.
//  3. Parse + validate manifest.yaml; require it to be runtime-managed.
//  4. Require an executable declared for the current host platform.
//  5. Extract to a temp dir under destRoot/<id>/, chmod declared
//     executables to 0755, then atomically rename into place. Fails with
//     ErrVersionExists if destRoot/<id>/<version> already exists.
func Install(r io.Reader, destRoot string) (*InstallResult, error) {
	files, verified, err := (UIOnlyPolicy{}).verifyArchive(r, false, maxPackageTotalSize)
	if err != nil {
		return nil, err
	}

	m, execPath, err := validateInstallManifest(files, verified.Manifest)
	if err != nil {
		return nil, err
	}

	versionDir, err := extractPackage(destRoot, m, files, execPath)
	if err != nil {
		return nil, err
	}

	return &InstallResult{
		Manifest:    m,
		InstallPath: versionDir,
		Version:     m.Version,
	}, nil
}

// Verify applies the same bounded archive, checksum, and managed-manifest
// validation used by Install. It does not select a host
// executable, extract files, or write to disk, so central registry automation
// can validate multi-platform packages safely.
func Verify(r io.Reader) (*VerifyResult, error) {
	return UIOnlyPolicy{}.Verify(r)
}

func (p UIOnlyPolicy) Verify(r io.Reader) (*VerifyResult, error) {
	_, result, err := p.verifyArchive(r, true, maxPackageTotalSize)
	return result, err
}

// VerifyForRegistry keeps shared catalog entries installable on Kandev 0.111.0.
func VerifyForRegistry(r io.Reader) (*VerifyResult, error) {
	return UIOnlyPolicy{}.VerifyForRegistry(r)
}

// VerifyForRegistry applies the catalog limit and the supplied package policy.
func (p UIOnlyPolicy) VerifyForRegistry(r io.Reader) (*VerifyResult, error) {
	_, result, err := p.verifyArchive(r, true, MaxPackageBytes)
	return result, err
}

func (p UIOnlyPolicy) verifyArchive(r io.Reader, requireAllExecutables bool, totalLimit int64) (map[string][]byte, *VerifyResult, error) {
	files, m, err := p.readProfileArchive(r, totalLimit)
	if err != nil {
		return nil, nil, err
	}
	if err := verifyPackageIntegrity(files, m.PackageKind == manifest.UIOnlyKind); err != nil {
		return nil, nil, err
	}
	if m.PackageKind != manifest.UIOnlyKind {
		if err := validatePackageFiles(m, files, requireAllExecutables); err != nil {
			return nil, nil, err
		}
	}
	return files, &VerifyResult{Manifest: m}, nil
}

// verifyPackageIntegrity requires checksums.txt and verifies every other
// package file against its SHA-256 entries.
func verifyPackageIntegrity(files map[string][]byte, strict bool) error {
	checksumsData, ok := files[checksumsFileName]
	if !ok {
		return ErrMissingChecksums
	}
	checks, err := parseChecksums(checksumsData, strict)
	if err != nil {
		return err
	}
	if err := verifyChecksums(files, checks); err != nil {
		return err
	}
	return nil
}

func validatePackageFiles(m *manifest.Manifest, files map[string][]byte, requireAllExecutables bool) error {
	if m.IsThemeDistribution() {
		return validateThemeFiles(m, files)
	}
	if !m.IsManaged() {
		return fmt.Errorf("%w: manifest is not runtime-managed (runtime.type must be \"binary\")", ErrManifestInvalid)
	}
	if requireAllExecutables {
		missing := make([]string, 0, len(m.Runtime.Executables))
		for _, execPath := range m.Runtime.Executables {
			if _, ok := files[execPath]; !ok {
				missing = append(missing, execPath)
			}
		}
		if len(missing) > 0 {
			return fmt.Errorf("%w: declared executables not found in package: %s", ErrManifestInvalid, strings.Join(missing, ", "))
		}
	}
	return nil
}

func validateInstallManifest(files map[string][]byte, m *manifest.Manifest) (*manifest.Manifest, string, error) {
	if m.IsThemeDistribution() {
		return m, "", nil
	}
	execPath, ok := m.ExecutableFor(runtime.GOOS, runtime.GOARCH)
	if !ok {
		return nil, "", fmt.Errorf("%w: %s-%s", ErrPlatformNotSupported, runtime.GOOS, runtime.GOARCH)
	}
	if _, ok := files[execPath]; !ok {
		return nil, "", fmt.Errorf("%w: declared executable %q not found in package", ErrManifestInvalid, execPath)
	}
	return m, execPath, nil
}

// extractPackage writes files into a temp dir under destRoot/<id>/, chmods
// every declared runtime executable to 0755, and atomically renames the
// temp dir to destRoot/<id>/<version>. It fails with ErrVersionExists if
// that directory already exists, and cleans up the temp dir on any error.
func extractPackage(destRoot string, m *manifest.Manifest, files map[string][]byte, hostExecPath string) (string, error) {
	pluginDir, err := securejoin(destRoot, m.ID)
	if err != nil {
		return "", err
	}
	versionDir, err := securejoin(pluginDir, m.Version)
	if err != nil {
		return "", err
	}

	if _, err := os.Stat(versionDir); err == nil {
		return "", fmt.Errorf("%w: %s", ErrVersionExists, versionDir)
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("pkgtar: checking install path: %w", err)
	}

	if err := os.MkdirAll(pluginDir, 0o755); err != nil {
		return "", fmt.Errorf("pkgtar: creating plugin dir: %w", err)
	}
	tmpDir, err := os.MkdirTemp(pluginDir, ".tmp-*")
	if err != nil {
		return "", fmt.Errorf("pkgtar: creating temp dir: %w", err)
	}
	succeeded := false
	defer func() {
		if !succeeded {
			_ = os.RemoveAll(tmpDir)
		}
	}()

	_ = hostExecPath // the whole executables set is chmodded, not just the host one
	execSet := executablePaths(m)
	if err := writePackageFiles(tmpDir, files, execSet); err != nil {
		return "", err
	}

	if err := os.Rename(tmpDir, versionDir); err != nil {
		return "", fmt.Errorf("pkgtar: finalizing install: %w", err)
	}
	succeeded = true
	return versionDir, nil
}

// writePackageFiles writes every entry in files under root, creating
// parent directories as needed, and chmods entries listed in execSet to
// 0755. Every entry name is archive-controlled, so each destination path
// is re-validated with securejoin at this write sink even though
// cleanArchivePath already rejected unsafe names when the archive was
// read (defense in depth: this is the actual filesystem write).
func writePackageFiles(root string, files map[string][]byte, execSet map[string]bool) error {
	for name, data := range files {
		dest, err := securejoin(root, filepath.FromSlash(name))
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			return fmt.Errorf("pkgtar: creating dir for %s: %w", name, err)
		}
		mode := os.FileMode(0o644)
		if execSet[name] {
			mode = 0o755
		}
		if err := os.WriteFile(dest, data, mode); err != nil {
			return fmt.Errorf("pkgtar: writing %s: %w", name, err)
		}
	}
	return nil
}

// securejoin joins root and rel (a path derived from archive-controlled
// input: an archive entry name or a manifest-declared executable path)
// and verifies the result stays within root. It is the sink-level guard
// against path traversal / "zip slip": callers upstream (cleanArchivePath,
// manifest.Validate) already reject unsafe names, but this re-checks
// containment right before the filesystem operation that uses the path.
func securejoin(root, rel string) (string, error) {
	if filepath.IsAbs(rel) {
		return "", fmt.Errorf("%w: absolute path %q", ErrPathTraversal, rel)
	}
	dst := filepath.Join(root, rel)
	cleanRoot := filepath.Clean(root)
	relToRoot, err := filepath.Rel(cleanRoot, filepath.Clean(dst))
	if err != nil {
		return "", fmt.Errorf("%w: %s", ErrPathTraversal, rel)
	}
	if relToRoot == ".." || strings.HasPrefix(relToRoot, ".."+string(os.PathSeparator)) || filepath.IsAbs(relToRoot) {
		return "", fmt.Errorf("%w: %s", ErrPathTraversal, rel)
	}
	return dst, nil
}

// executablePaths returns the set of package-relative paths declared by
// any of the manifest's runtime.executables entries (not just the host
// platform's), so a multi-platform package has every included executable
// chmodded regardless of which one the host will run.
func executablePaths(m *manifest.Manifest) map[string]bool {
	set := make(map[string]bool, len(m.Runtime.Executables))
	for _, p := range m.Runtime.Executables {
		set[p] = true
	}
	return set
}

// Remove deletes destRoot/<id>/ entirely: every installed version plus the
// plugin's data directory.
func Remove(destRoot, id string) error {
	if !pluginIDPattern.MatchString(id) {
		return fmt.Errorf("pkgtar: invalid plugin id %q", id)
	}
	dir, err := securejoin(destRoot, id)
	if err != nil {
		return err
	}
	if err := os.RemoveAll(dir); err != nil {
		return fmt.Errorf("pkgtar: removing %s: %w", dir, err)
	}
	return nil
}

// readArchiveLimited fully decompresses and un-tars r into a name->contents map,
// enforcing per-file and total size caps and rejecting any entry that is
// not a plain file at a clean, package-relative path (no symlinks,
// hardlinks, absolute paths, or "..").
//
// Both caps are enforced against bytes ACTUALLY copied out of the
// decompressed stream, not the archive-declared hdr.Size: hdr.Size comes
// from the (attacker-controlled) tar header, and a gzip stream can be
// crafted to decompress to far more data than a small compressed payload
// suggests. Every entry's read is independently bounded by
// io.LimitReader inside readCapped regardless of what hdr.Size claims, and
// the running `total` is accumulated from len(data) — the real byte count
// — after that bounded read, so a mismatched/lied Size cannot smuggle more
// decompressed data past either cap.
func readArchiveLimited(r io.Reader, fileLimit, totalLimit int64, fileCount int) (map[string][]byte, error) {
	tr, closeReader, err := openTarGz(r, totalLimit)
	if err != nil {
		return nil, err
	}
	defer closeReader()

	files := make(map[string][]byte)
	var total int64
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("pkgtar: reading tar entry: %w", err)
		}

		switch hdr.Typeflag {
		case tar.TypeDir:
			continue
		case tar.TypeReg:
			// handled below
		default:
			return nil, fmt.Errorf("%w: entry %q has unsupported type (symlinks/hardlinks/devices are not allowed)", ErrPathTraversal, hdr.Name)
		}

		if fileCount > 0 && len(files) >= fileCount {
			return nil, fmt.Errorf("pkgtar: too many files")
		}
		name, err := cleanArchivePath(hdr.Name)
		if err != nil {
			return nil, err
		}
		if hdr.Size > fileLimit {
			// Fast pre-check: reject an implausible declared size before
			// even attempting the (still independently bounded) read.
			return nil, fmt.Errorf("%w: file %s exceeds max size of %d bytes", ErrPackageTooLarge, name, fileLimit)
		}
		if hdr.Size > totalLimit-total {
			return nil, fmt.Errorf("%w: package exceeds max total size of %d bytes", ErrPackageTooLarge, totalLimit)
		}
		data, err := readCapped(tr, fileLimit)
		if err != nil {
			return nil, fmt.Errorf("pkgtar: reading %s: %w", name, err)
		}
		total += int64(len(data))
		if total > totalLimit {
			return nil, fmt.Errorf("%w: package exceeds max total size of %d bytes", ErrPackageTooLarge, totalLimit)
		}
		if _, exists := files[name]; exists {
			return nil, fmt.Errorf("pkgtar: duplicate entry %q", name)
		}
		files[name] = data
	}
	return files, nil
}

// openTarGz wraps r in a gzip reader and a tar reader, returning a closer
// that releases the gzip reader.
func openTarGz(r io.Reader, totalLimit int64) (*tar.Reader, func(), error) {
	gz, err := gzip.NewReader(r)
	if err != nil {
		return nil, nil, fmt.Errorf("pkgtar: invalid gzip stream: %w", err)
	}
	// Bound skipped payloads and tar metadata as well as extracted files.
	// The extra MiB accommodates headers and block padding beyond file contents.
	budget := totalLimit + (1 << 20)
	stream := &archiveStream{LimitedReader: io.LimitedReader{R: gz, N: budget}, budget: budget}
	return tar.NewReader(stream), func() { _ = gz.Close() }, nil
}

// Inspect may skip entire executables before it finds the manifest. Report
// exhaustion of the stream budget separately from a truncated download.
type archiveStream struct {
	io.LimitedReader
	budget int64
}

func (s *archiveStream) Read(p []byte) (int, error) {
	if s.N == 0 && len(p) > 0 {
		var probe [1]byte
		if n, err := s.R.Read(probe[:]); n == 0 {
			return 0, err
		}
		return 0, fmt.Errorf("%w: archive exceeds max total size including metadata of %d bytes", ErrPackageTooLarge, s.budget)
	}
	return s.LimitedReader.Read(p)
}

// readCapped reads at most maxSize+1 bytes from r and errors if that many
// were available, i.e. the entry exceeds maxSize bytes.
func readCapped(r io.Reader, maxSize int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, maxSize+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxSize {
		return nil, fmt.Errorf("entry exceeds max size of %d bytes", maxSize)
	}
	return data, nil
}

// cleanArchivePath cleans and validates a tar entry name: it must not be
// empty, absolute, contain a backslash, or escape the package root via
// "..". Backslashes are rejected outright rather than treated as a path
// separator: path.Clean/path.IsAbs only understand "/", so an entry like
// "server/..\\..\\escape.exe" would pass through unchanged (no leading ".."
// segment under "/"-only splitting) and could then be reinterpreted as an
// actual traversal by filepath.Join/filepath.Clean on a host where "\\" is
// a separator (Windows) — securejoin (the write-sink guard) runs
// filepath.Join too, so the same risk applies there.
func cleanArchivePath(name string) (string, error) {
	if name == "" {
		return "", fmt.Errorf("%w: empty entry name", ErrPathTraversal)
	}
	if strings.ContainsRune(name, '\\') {
		return "", fmt.Errorf("%w: backslash in entry name %q", ErrPathTraversal, name)
	}
	if path.IsAbs(name) {
		return "", fmt.Errorf("%w: absolute path %q", ErrPathTraversal, name)
	}
	cleaned := path.Clean(name)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") || path.IsAbs(cleaned) {
		return "", fmt.Errorf("%w: %q", ErrPathTraversal, name)
	}
	return cleaned, nil
}

// parseChecksums parses "sha256  path" lines (sha256sum-style: hex digest,
// whitespace, path) into a map of clean path -> lowercase hex digest.
func parseChecksums(data []byte, strict bool) (map[string]string, error) {
	checks := make(map[string]string)
	scanner := bufio.NewScanner(bytes.NewReader(data))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) != 2 {
			return nil, fmt.Errorf("pkgtar: malformed %s line: %q", checksumsFileName, line)
		}
		name, err := cleanArchivePath(fields[1])
		if err != nil {
			return nil, err
		}
		if _, exists := checks[name]; strict && (exists || name != fields[1] || name == checksumsFileName) {
			return nil, fmt.Errorf("pkgtar: invalid checksum entry %q", fields[1])
		}
		checks[name] = strings.ToLower(fields[0])
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("pkgtar: reading %s: %w", checksumsFileName, err)
	}
	return checks, nil
}

// verifyChecksums checks that every file other than checksums.txt is listed
// in checks with a matching sha256 and that checksums.txt doesn't reference
// a file that isn't in the archive.
func verifyChecksums(files map[string][]byte, checks map[string]string) error {
	for name, data := range files {
		if name == checksumsFileName {
			continue
		}
		want, ok := checks[name]
		if !ok {
			return fmt.Errorf("%w: %s", ErrUnlistedFile, name)
		}
		sum := sha256.Sum256(data)
		got := hex.EncodeToString(sum[:])
		if got != want {
			return fmt.Errorf("%w: %s", ErrChecksumMismatch, name)
		}
	}
	for name := range checks {
		if _, ok := files[name]; !ok {
			return fmt.Errorf("pkgtar: %s references missing file %s", checksumsFileName, name)
		}
	}
	return nil
}
