// Command plugin-pack packages a plugin source directory into the kandev
// plugin tar.gz format described in docs/plans/plugins/GRPC-CONTRACT.md §6:
// manifest.yaml plus any server/ui/assets files, with a generated
// checksums.txt covering everything else. It is a thin CLI wrapper around
// pkgtar/pkgtartest.WritePackage, reused by both apps/backend's
// `make e2e-plugin-package` target and (via `go run`, replace directive)
// external plugin repos such as kandev-plugin-hello.
//
// Usage:
//
//	plugin-pack -dir <plugin-package-dir> -out <file.tar.gz> [-platform-only]
package main

import (
	"bytes"
	"crypto/rand"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/kandev/kandev/internal/plugins/manifest"
	"github.com/kandev/kandev/internal/plugins/pkgtar"
	"github.com/kandev/kandev/internal/plugins/pkgtar/pkgtartest"
	"gopkg.in/yaml.v3"
)

const (
	manifestFileName  = "manifest.yaml"
	checksumsFileName = "checksums.txt"
	serverDirPrefix   = "server/"
)

// PackOptions configures Pack.
type PackOptions struct {
	// PlatformOnly restricts included server/ executables to a single
	// platform (GOOS/GOARCH below), producing a smaller package — useful
	// for test fixtures that only ever run on the host that built them.
	PlatformOnly bool
	// GOOS/GOARCH override the platform used for PlatformOnly filtering.
	// Empty means runtime.GOOS/runtime.GOARCH (the normal case; overridable
	// for tests).
	GOOS   string
	GOARCH string
	output string // source-relative destination, if inside the package
}

// Pack reads every file under dir (which must contain manifest.yaml) and
// writes a kandev plugin tar.gz package to w, preserving relative paths and
// generating checksums.txt. When opts.PlatformOnly is set, server/
// executables for platforms other than the resolved GOOS/GOARCH are
// excluded.
func Pack(dir string, w io.Writer, opts PackOptions) error {
	return packWithPolicy(dir, w, opts, pkgtar.UIOnlyPolicy{})
}

func packWithPolicy(dir string, w io.Writer, opts PackOptions, policy pkgtar.UIOnlyPolicy) error {
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return err
	}
	root, err := os.OpenRoot(resolved)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	data, portable, err := readSource(root, manifestFileName, pkgtar.MaxManifestSize)
	if err != nil {
		return err
	}
	m, err := manifest.Parse(data)
	if err != nil {
		return err
	}
	if opts.output != "" && sourceMember(root, m, opts.output) {
		return fmt.Errorf("plugin-pack: output conflicts with package member %s", opts.output)
	}
	if m.PackageKind == manifest.UIOnlyKind {
		if !portable {
			return fmt.Errorf("plugin-pack: invalid UI-only manifest source")
		}
		return packUIOnly(root, w, data, m, policy, opts.output)
	}
	files, err := collectPackageFiles(root, resolved, opts, m, data)
	if err != nil {
		return err
	}
	if _, ok := files[manifestFileName]; !ok {
		return fmt.Errorf("plugin-pack: %s not found under %s", manifestFileName, dir)
	}
	if err := verifyThemePackage(m, files); err != nil {
		return err
	}
	if err := pkgtartest.WritePackage(w, files); err != nil {
		return fmt.Errorf("plugin-pack: writing package: %w", err)
	}
	return nil
}

type packageSource struct {
	name string
	info os.FileInfo
}

// resolvePackageSource follows name through any symbolic links and requires
// the final target to stay inside the resolved package root. Callers verify
// that the target is a regular file.
func resolvePackageSource(root *os.Root, name string) (packageSource, error) {
	rootPath, err := filepath.Abs(root.Name())
	if err != nil {
		return packageSource{}, err
	}
	resolvedRoot, err := filepath.EvalSymlinks(rootPath)
	if err != nil {
		return packageSource{}, err
	}
	requested := filepath.Join(rootPath, filepath.FromSlash(name))
	resolved, err := filepath.EvalSymlinks(requested)
	if err != nil {
		return packageSource{}, fmt.Errorf("plugin-pack: %s: resolving link: %w", name, err)
	}
	relative, err := filepath.Rel(resolvedRoot, resolved)
	if err != nil || !filepath.IsLocal(relative) {
		return packageSource{}, fmt.Errorf("plugin-pack: %s: link points outside the package", name)
	}
	target, err := os.Stat(resolved)
	if err != nil {
		return packageSource{}, err
	}
	return packageSource{name: relative, info: target}, nil
}

func readSource(root *os.Root, name string, limit int64) ([]byte, bool, error) {
	source, err := resolvePackageSource(root, name)
	if err != nil {
		return nil, false, err
	}
	info := source.info
	if !info.Mode().IsRegular() || info.Size() > limit {
		return nil, false, fmt.Errorf("plugin-pack: invalid source %s", name)
	}
	f, err := root.Open(source.name)
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = f.Close() }()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(info, opened) {
		return nil, false, fmt.Errorf("plugin-pack: source changed %s", name)
	}
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, false, err
	}
	if int64(len(data)) > limit {
		return nil, false, fmt.Errorf("plugin-pack: oversized %s", name)
	}
	return data, opened.Mode()&0111 == 0 && singleLink(f, opened), nil
}

func manifestTarget(root *os.Root, name string) (string, error) {
	source, err := resolvePackageSource(root, name)
	if err != nil {
		return "", err
	}
	return filepath.ToSlash(source.name), nil
}

func packUIOnly(root *os.Root, w io.Writer, data []byte, m *manifest.Manifest, policy pkgtar.UIOnlyPolicy, output string) error {
	if err := m.ValidateUIOnly(policy.Floor); err != nil {
		return err
	}
	entry := strings.TrimPrefix(m.UI.Bundle, "/")
	files := map[string][]byte{manifestFileName: data}
	err := fs.WalkDir(root.FS(), ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (name == "." || name == "ui") {
			return nil
		}
		if name == output {
			return nil
		}
		if name != manifestFileName && name != entry {
			return fmt.Errorf("plugin-pack: unexpected UI-only source %q", name)
		}
		if name == manifestFileName {
			return nil
		}
		data, portable, err := readSource(root, name, pkgtar.MaxPackageBytes-int64(len(data)))
		if err != nil {
			return err
		}
		if !portable {
			return fmt.Errorf("plugin-pack: invalid UI-only source %q", name)
		}
		files[name] = data
		return nil
	})
	if err != nil {
		return err
	}
	var buf bytes.Buffer
	if err := pkgtartest.WritePackage(&buf, files); err != nil {
		return err
	}
	if _, err := policy.Verify(bytes.NewReader(buf.Bytes())); err != nil {
		return err
	}
	_, err = buf.WriteTo(w)
	return err
}

// collectPackageFiles walks dir and reads every regular file into a
// package-relative-path -> contents map, optionally filtering out
// non-host-platform server/ executables (see hostExecutable).
func collectPackageFiles(root *os.Root, dir string, opts PackOptions, m *manifest.Manifest, raw []byte) (map[string][]byte, error) {
	collector := &packageCollector{
		root:  root,
		dir:   dir,
		opts:  opts,
		raw:   raw,
		m:     m,
		files: make(map[string][]byte),
	}
	if opts.PlatformOnly {
		platformKey, execPath, err := hostExecutable(m, opts)
		if err != nil {
			return nil, err
		}
		collector.hostPlatformKey = platformKey
		collector.hostExecPath = execPath
	}
	manifestSource, err := resolvePackageSource(root, manifestFileName)
	if err != nil {
		return nil, err
	}
	collector.manifestSource = manifestSource
	if err := filepath.WalkDir(dir, collector.visit); err != nil {
		return nil, err
	}
	return collector.files, nil
}

type packageCollector struct {
	root            *os.Root
	dir             string
	opts            PackOptions
	raw             []byte
	m               *manifest.Manifest
	files           map[string][]byte
	manifestSource  packageSource
	hostPlatformKey string
	hostExecPath    string
}

func (c *packageCollector) visit(path string, d fs.DirEntry, err error) error {
	if err != nil {
		return err
	}
	if d.IsDir() {
		return nil
	}
	rel, err := filepath.Rel(c.dir, path)
	if err != nil {
		return fmt.Errorf("plugin-pack: relative path for %s: %w", path, err)
	}
	rel = filepath.ToSlash(rel)
	if rel == c.opts.output {
		return nil
	}
	if rel == checksumsFileName {
		return fmt.Errorf("plugin-pack: %s must not be pre-supplied in %s; it is generated", rel, c.dir)
	}
	if c.opts.PlatformOnly && isServerExecutable(rel) && rel != c.hostExecPath {
		return nil
	}
	if rel == manifestFileName {
		return c.addManifest(rel)
	}
	return c.addFile(rel)
}

func (c *packageCollector) addManifest(rel string) error {
	data := c.raw
	if c.opts.PlatformOnly {
		filtered, err := filterManifestExecutables(c.m, c.hostPlatformKey, c.hostExecPath)
		if err != nil {
			return err
		}
		data = filtered
	}
	c.files[rel] = data
	return nil
}

func (c *packageCollector) addFile(rel string) error {
	source, err := resolvePackageSource(c.root, rel)
	if err != nil {
		return err
	}
	if source.info.IsDir() {
		if isManifestParent(source.name, c.manifestSource.name) {
			return nil
		}
		return fmt.Errorf("plugin-pack: %s: link target is not a regular file", rel)
	}
	if !source.info.Mode().IsRegular() {
		return fmt.Errorf("plugin-pack: %s: link target is not a regular file", rel)
	}
	data, err := c.root.ReadFile(source.name)
	if err != nil {
		return fmt.Errorf("plugin-pack: reading %s: %w", rel, err)
	}
	c.files[rel] = data
	return nil
}

func isManifestParent(dir, manifest string) bool {
	if dir == "." {
		return manifest != "."
	}
	return strings.HasPrefix(manifest, dir+string(filepath.Separator))
}

// filterManifestExecutables keeps the manifest consistent with the binaries
// retained by -platform-only. pkgtar validates every declared executable, so
// removing files without removing their declarations would make the package
// invalid even though the host executable is present.
func filterManifestExecutables(m *manifest.Manifest, hostPlatformKey, hostExecPath string) ([]byte, error) {
	m.Runtime.Executables = map[string]string{
		hostPlatformKey: hostExecPath,
	}
	filtered, err := yaml.Marshal(m)
	if err != nil {
		return nil, fmt.Errorf("plugin-pack: filtering %s: %w", manifestFileName, err)
	}
	return filtered, nil
}

// hostExecutable resolves the platform key and
// runtime.executables path for opts.GOOS/opts.GOARCH (defaulting to
// runtime.GOOS/runtime.GOARCH).
func hostExecutable(m *manifest.Manifest, opts PackOptions) (string, string, error) {
	goos := opts.GOOS
	if goos == "" {
		goos = runtime.GOOS
	}
	goarch := opts.GOARCH
	if goarch == "" {
		goarch = runtime.GOARCH
	}

	platformKey := goos + "-" + goarch
	execPath, ok := m.ExecutableFor(goos, goarch)
	if !ok {
		return "", "", fmt.Errorf("plugin-pack: manifest declares no runtime.executables entry for %s", platformKey)
	}
	return platformKey, execPath, nil
}

// isServerExecutable reports whether rel is a package-relative path under
// server/ (the directory pkgtartest/pkgtar treat as holding runtime
// executables).
func isServerExecutable(rel string) bool {
	return strings.HasPrefix(rel, serverDirPrefix)
}

func resolveOutput(out string) (string, error) {
	// Split preserves the path to the parent for symlink resolution.
	parent, base := filepath.Split(out)
	if base == "" || base == "." || base == ".." {
		return "", fmt.Errorf("plugin-pack: invalid output %s", out)
	}
	if parent == "" {
		parent = "."
	}
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return "", fmt.Errorf("plugin-pack: creating output dir: %w", err)
	}
	parent, err := filepath.EvalSymlinks(parent)
	if err != nil {
		return "", err
	}
	return filepath.Abs(filepath.Join(parent, base))
}

func outputMember(dir, out string) (string, error) {
	source, err := os.Stat(dir)
	if err != nil {
		return "", err
	}
	for parent := filepath.Dir(out); ; parent = filepath.Dir(parent) {
		info, err := os.Stat(parent)
		if err != nil {
			return "", err
		}
		if os.SameFile(source, info) {
			rel, err := filepath.Rel(parent, out)
			if err != nil {
				return "", err
			}
			return existingMemberSpelling(dir, rel)
		}
		if filepath.Dir(parent) == parent {
			return "", nil
		}
	}
}

// The walk uses names stored in the directory. Resolve aliases by file
// identity so distinct files on case-sensitive storage stay in the archive.
func existingMemberSpelling(dir, rel string) (string, error) {
	parts := strings.Split(rel, string(filepath.Separator))
	for i, part := range parts {
		actual, err := existingChildSpelling(dir, part)
		if err != nil {
			return "", err
		}
		parts[i] = actual
		dir = filepath.Join(dir, actual)
	}
	return strings.Join(parts, "/"), nil
}

func existingChildSpelling(parent, name string) (string, error) {
	info, err := os.Lstat(filepath.Join(parent, name))
	if os.IsNotExist(err) {
		return name, nil
	}
	if err != nil {
		return "", err
	}
	entries, err := os.ReadDir(parent)
	if err != nil {
		return "", err
	}
	spelling := name
	for _, entry := range entries {
		if entry.Name() == name {
			return name, nil
		}
		if strings.EqualFold(entry.Name(), name) {
			if other, statErr := entry.Info(); statErr == nil && os.SameFile(info, other) {
				spelling = entry.Name()
			}
		}
	}
	return spelling, nil
}

func sourceMember(root *os.Root, m *manifest.Manifest, output string) bool {
	names := append([]string{manifestFileName, checksumsFileName, m.Icon, m.UI.Bundle}, m.UI.Styles...)
	for _, exe := range m.Runtime.Executables {
		names = append(names, exe)
	}
	for _, app := range m.UI.WebApps {
		names = append(names, app.Entry)
	}
	for _, theme := range m.Themes {
		names = append(names, theme.Path)
	}
	dest, _ := root.Stat(output)
	for _, name := range names {
		if name == "" {
			continue
		}
		name = filepath.ToSlash(filepath.Clean(strings.TrimPrefix(name, "/")))
		if name == output {
			return true
		}
		if dest != nil {
			if name == manifestFileName {
				if target, err := manifestTarget(root, name); err == nil {
					name = target
				}
			}
			if info, err := root.Stat(name); err == nil && os.SameFile(info, dest) {
				return true
			}
		}
	}
	return false
}

// packToFile packs dir into a fresh file at out (creating parent
// directories as needed), overwriting any existing file.
func packToFile(dir, out string, platformOnly bool) error {
	out, err := resolveOutput(out)
	if err != nil {
		return err
	}
	dir, err = filepath.EvalSymlinks(dir)
	if err != nil {
		return err
	}
	output, err := outputMember(dir, out)
	if err != nil {
		return err
	}
	var archive bytes.Buffer
	if err := Pack(dir, &archive, PackOptions{PlatformOnly: platformOnly, output: output}); err != nil {
		return err
	}
	var prior os.FileInfo
	if info, err := os.Lstat(out); err == nil {
		if !info.Mode().IsRegular() {
			return fmt.Errorf("plugin-pack: invalid output %s", out)
		}
		prior = info
	} else if !os.IsNotExist(err) {
		return err
	}
	temp := filepath.Join(filepath.Dir(out), ".plugin-pack-"+rand.Text())
	f, err := os.OpenFile(temp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0666)
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(f.Name()) }()
	if _, err = archive.WriteTo(f); err == nil && prior != nil {
		err = f.Chmod(prior.Mode().Perm())
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), out)
}

func verifyThemePackage(m *manifest.Manifest, files map[string][]byte) error {
	if !m.IsThemeDistribution() {
		return nil
	}
	var archive bytes.Buffer
	if err := pkgtartest.WritePackage(&archive, files); err != nil {
		return err
	}
	_, err := pkgtar.Verify(&archive)
	return err
}
