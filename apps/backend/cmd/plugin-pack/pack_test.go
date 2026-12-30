// Command plugin-pack tests. Exercises Pack() (the packaging core) against
// real temp-dir package layouts, verifying both the raw tar contents (for
// -platform-only filtering) and that pkgtar.Install accepts the produced
// archive end to end.
package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/kandev/kandev/internal/plugins/pkgtar"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// writeTestPackageDir builds a plugin package source directory (not yet
// packed) under t.TempDir(), with a manifest.yaml declaring runtime
// executables for the current host platform plus two extra platforms, a
// dummy binary for each, and a ui/bundle.js. Returns the dir.
func writeTestPackageDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()

	hostKey := runtime.GOOS + "-" + runtime.GOARCH
	manifestYAML := fmt.Sprintf(`
id: "kandev-plugin-pack-test"
api_version: 1
version: "1.0.0"
display_name: "Pack Test Plugin"
description: "fixture for plugin-pack tests"
author: "kandev"

runtime:
  type: binary
  executables:
    %s: "server/plugin-%s"
    linux-arm64: "server/plugin-linux-arm64"
    windows-amd64: "server/plugin-windows-amd64.exe"

capabilities:
  state: true
`, hostKey, hostKey)

	require.NoError(t, os.WriteFile(filepath.Join(dir, "manifest.yaml"), []byte(manifestYAML), 0o644))

	require.NoError(t, os.MkdirAll(filepath.Join(dir, "server"), 0o755))
	for _, name := range []string{
		"plugin-" + hostKey,
		"plugin-linux-arm64",
		"plugin-windows-amd64.exe",
	} {
		require.NoError(t, os.WriteFile(filepath.Join(dir, "server", name), []byte("#!/bin/sh\necho fake-binary\n"), 0o755))
	}

	require.NoError(t, os.MkdirAll(filepath.Join(dir, "ui"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "ui", "bundle.js"), []byte("console.log('hi');"), 0o644))

	return dir
}

// tarEntryNames decompresses and lists every regular-file entry name in a
// tar.gz archive.
func tarEntryNames(t *testing.T, data []byte) []string {
	t.Helper()
	gz, err := gzip.NewReader(bytes.NewReader(data))
	require.NoError(t, err)
	defer func() { _ = gz.Close() }()

	tr := tar.NewReader(gz)
	var names []string
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		require.NoError(t, err)
		if hdr.Typeflag == tar.TypeReg {
			names = append(names, hdr.Name)
		}
	}
	return names
}

func TestPack_ProducesInstallableTarball(t *testing.T) {
	dir := writeTestPackageDir(t)

	var buf bytes.Buffer
	require.NoError(t, Pack(dir, &buf, PackOptions{}))

	names := tarEntryNames(t, buf.Bytes())
	require.Contains(t, names, "manifest.yaml")
	require.Contains(t, names, "server/plugin-"+runtime.GOOS+"-"+runtime.GOARCH)
	require.Contains(t, names, "server/plugin-linux-arm64")
	require.Contains(t, names, "server/plugin-windows-amd64.exe")
	require.Contains(t, names, "ui/bundle.js")
	require.Contains(t, names, "checksums.txt")

	destRoot := t.TempDir()
	result, err := pkgtar.Install(&buf, destRoot)
	require.NoError(t, err)
	require.Equal(t, "kandev-plugin-pack-test", result.Manifest.ID)
	require.Equal(t, "1.0.0", result.Version)
}

// @covers AC-PLUGINS-PACKAGE-INTEGRITY-001.1
func TestPack_ChecksumsSignatureNamedFileAsOrdinaryPackageContent(t *testing.T) {
	dir := writeTestPackageDir(t)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "checksums.txt.sig"), []byte("package data"), 0o644))

	var buf bytes.Buffer
	require.NoError(t, Pack(dir, &buf, PackOptions{}))
	require.Contains(t, tarEntryNames(t, buf.Bytes()), "checksums.txt.sig")
	_, err := pkgtar.Verify(bytes.NewReader(buf.Bytes()))
	require.NoError(t, err)
}

func TestPack_PlatformOnly_IncludesOnlyHostBinary(t *testing.T) {
	dir := writeTestPackageDir(t)

	var buf bytes.Buffer
	require.NoError(t, Pack(dir, &buf, PackOptions{PlatformOnly: true}))

	names := tarEntryNames(t, buf.Bytes())
	require.Contains(t, names, "server/plugin-"+runtime.GOOS+"-"+runtime.GOARCH)
	require.NotContains(t, names, "server/plugin-linux-arm64")
	require.NotContains(t, names, "server/plugin-windows-amd64.exe")
	require.Contains(t, names, "manifest.yaml")
	require.Contains(t, names, "ui/bundle.js")

	// The filtered package must still install cleanly on the host platform.
	destRoot := t.TempDir()
	result, err := pkgtar.Install(&buf, destRoot)
	require.NoError(t, err)
	require.Equal(t, "kandev-plugin-pack-test", result.Manifest.ID)
}

func TestPack_PlatformOnly_KeepsOnlyExactPlatformWhenPathsAreShared(t *testing.T) {
	dir := t.TempDir()
	manifestYAML := `
id: "kandev-plugin-pack-test"
api_version: 1
version: "1.0.0"
display_name: "Pack Test Plugin"
runtime:
  type: binary
  executables:
    linux-amd64: "server/plugin"
    darwin-amd64: "server/plugin"
capabilities:
  state: true
`
	require.NoError(t, os.WriteFile(filepath.Join(dir, "manifest.yaml"), []byte(manifestYAML), 0o644))
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "server"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "server", "plugin"), []byte("binary"), 0o755))

	var buf bytes.Buffer
	require.NoError(t, Pack(dir, &buf, PackOptions{
		PlatformOnly: true,
		GOOS:         "linux",
		GOARCH:       "amd64",
	}))

	result, err := pkgtar.Verify(bytes.NewReader(buf.Bytes()))
	require.NoError(t, err)
	require.Equal(t, map[string]string{
		"linux-amd64": "server/plugin",
	}, result.Manifest.Runtime.Executables)
}

func TestPack_MissingManifest_Errors(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "ui.js"), []byte("x"), 0o644))

	var buf bytes.Buffer
	err := Pack(dir, &buf, PackOptions{})
	require.Error(t, err)
	require.Contains(t, err.Error(), "manifest.yaml")
}

func TestPackToFile_WritesTarballToDisk(t *testing.T) {
	dir := writeTestPackageDir(t)
	out := filepath.Join(t.TempDir(), "nested", "out.tar.gz")

	require.NoError(t, packToFile(dir, out, false))

	data, err := os.ReadFile(out)
	require.NoError(t, err)
	names := tarEntryNames(t, data)
	require.Contains(t, names, "manifest.yaml")
	require.NoError(t, os.Remove(filepath.Join(dir, manifestFileName)))
	require.Error(t, packToFile(dir, out, false))
	after, err := os.ReadFile(out)
	require.NoError(t, err)
	require.Equal(t, data, after)
}

// @covers AC-PLUGINS-UI-ONLY-001.1
func TestUIOnlyArchive(t *testing.T) {
	dir := t.TempDir()
	data := []byte(`package_kind: ui-only
api_version: 2
id: outline
version: 1.0.0
display_name: Outline
min_kandev_version: 9.0.0
ui:
  bundle: /ui/index.js
`)
	js := []byte("export function activate(host){host.registerPage({id:'outline'})}")
	require.NoError(t, os.Mkdir(filepath.Join(dir, "ui"), 0755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, manifestFileName), data, 0644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "ui/index.js"), js, 0644))
	policy := pkgtar.UIOnlyPolicy{Floor: "9.0.0"}
	require.Error(t, Pack(dir, io.Discard, PackOptions{}))
	var first []byte
	for _, platform := range []bool{false, true} {
		t.Run(fmt.Sprintf("platform=%t", platform), func(t *testing.T) {
			var buf bytes.Buffer
			require.NoError(t, packWithPolicy(dir, &buf, PackOptions{PlatformOnly: platform}, policy))
			if !platform {
				first = buf.Bytes()
			} else {
				require.Equal(t, first, buf.Bytes())
			}
			require.ElementsMatch(t, []string{manifestFileName, "ui/index.js", checksumsFileName}, tarEntryNames(t, buf.Bytes()))
			result, err := policy.Extract(bytes.NewReader(buf.Bytes()), filepath.Join(t.TempDir(), "payload"), "9.0.0")
			require.NoError(t, err)
			sums := fmt.Sprintf("%x  manifest.yaml\n%x  ui/index.js\n", sha256.Sum256(data), sha256.Sum256(js))
			for name, want := range map[string][]byte{manifestFileName: data, "ui/index.js": js, checksumsFileName: []byte(sums)} {
				got, err := os.ReadFile(filepath.Join(result.InstallPath, name))
				require.NoError(t, err)
				require.Equal(t, want, got)
				t.Logf("%s sha256=%x", name, sha256.Sum256(got))
			}
		})
	}
	for _, name := range []string{"server/plugin-other", checksumsFileName} {
		t.Run(name, func(t *testing.T) {
			file := filepath.Join(dir, name)
			require.NoError(t, os.MkdirAll(filepath.Dir(file), 0755))
			require.NoError(t, os.WriteFile(file, js, 0644))
			for _, platform := range []bool{false, true} {
				var out bytes.Buffer
				require.Error(t, packWithPolicy(dir, &out, PackOptions{PlatformOnly: platform}, policy))
				require.Zero(t, out.Len())
			}
			require.NoError(t, os.Remove(file))
			if filepath.Dir(name) != "." {
				require.NoError(t, os.Remove(filepath.Dir(file)))
			}
		})
	}
}

// @covers AC-PLUGINS-UI-ONLY-001.1
func TestUIOnlySourceLinks(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(dir, "ui"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, manifestFileName), []byte(`package_kind: ui-only
api_version: 2
id: outline
version: 1.0.0
display_name: Outline
min_kandev_version: 9.0.0
ui:
  bundle: /ui/index.js
`), 0o644))
	outside := filepath.Join(t.TempDir(), "other.js")
	require.NoError(t, os.WriteFile(outside, []byte("export default {}"), 0o644))
	for name, link := range map[string]func(string, string) error{"hard": os.Link, "symbolic": os.Symlink} {
		t.Run(name, func(t *testing.T) {
			entry := filepath.Join(dir, "ui/index.js")
			if err := link(outside, entry); err != nil {
				t.Skipf("link unavailable: %v", err)
			}
			t.Cleanup(func() { require.NoError(t, os.Remove(entry)) })
			require.Error(t, packWithPolicy(dir, io.Discard, PackOptions{}, pkgtar.UIOnlyPolicy{Floor: "9.0.0"}))
		})
	}
}

func TestPackToFileLegacyLink(t *testing.T) {
	for _, platform := range []bool{false, true} {
		t.Run(fmt.Sprint(platform), func(t *testing.T) {
			dir := writeTestPackageDir(t)
			name := filepath.Join(dir, manifestFileName)
			shared := filepath.Join(dir, "shared.yaml")
			require.NoError(t, os.Rename(name, shared))
			if err := os.Symlink("shared.yaml", name); err != nil {
				t.Skip(err)
			}
			out := filepath.Join(t.TempDir(), "out.tar.gz")
			require.NoError(t, os.WriteFile(out, []byte("existing"), 0600))
			require.NoError(t, packToFile(dir, out, platform))
			valid, err := os.ReadFile(out)
			require.NoError(t, err)
			require.Contains(t, tarEntryNames(t, valid), manifestFileName)
			require.NoError(t, os.Remove(name))
			require.NoError(t, os.Symlink(shared, name))
			require.NoError(t, packToFile(dir, out, platform))
			require.Error(t, packToFile(dir, shared, platform))
			require.NoError(t, os.Remove(name))
			outside := filepath.Join(t.TempDir(), "outside.yaml")
			require.NoError(t, os.Rename(shared, outside))
			require.NoError(t, os.Symlink(outside, name))
			require.Error(t, packToFile(dir, out, platform))
			after, err := os.ReadFile(out)
			require.NoError(t, err)
			require.Equal(t, valid, after)
			entries, err := os.ReadDir(filepath.Dir(out))
			require.NoError(t, err)
			require.Len(t, entries, 1)
		})
	}
}

func TestPackToFileRepeated(t *testing.T) {
	for _, platform := range []bool{false, true} {
		t.Run(fmt.Sprint(platform), func(t *testing.T) {
			dir := writeTestPackageDir(t)
			sentinel := filepath.Join(dir, "removed.txt")
			require.NoError(t, os.WriteFile(sentinel, []byte("removed content"), 0600))
			out := filepath.Join(dir, "nested", "old.tar.gz")
			require.NoError(t, packToFile(dir, out, platform))
			require.NoError(t, os.Remove(sentinel))
			require.NoError(t, os.Chmod(out, 0640))
			require.NoError(t, packToFile(dir, dir+"/nested/../nested/./old.tar.gz", platform))
			info, err := os.Stat(out)
			require.NoError(t, err)
			if runtime.GOOS != "windows" {
				require.Equal(t, os.FileMode(0640), info.Mode().Perm())
			}
			data, err := os.ReadFile(out)
			require.NoError(t, err)
			names := tarEntryNames(t, data)
			require.NotContains(t, names, "nested/old.tar.gz")
			require.NotContains(t, names, "removed.txt")
			require.Contains(t, names, "ui/bundle.js")
			_, err = pkgtar.Verify(bytes.NewReader(data))
			require.NoError(t, err)
			for _, src := range []string{manifestFileName, "server/plugin-" + runtime.GOOS + "-" + runtime.GOARCH} {
				path := filepath.Join(dir, src)
				before, err := os.ReadFile(path)
				require.NoError(t, err)
				require.Error(t, packToFile(dir, path, platform))
				after, err := os.ReadFile(path)
				require.NoError(t, err)
				require.Equal(t, before, after)
			}
		})
	}
}

func TestPackToFilePreservesRequiredSources(t *testing.T) {
	for _, platform := range []bool{false, true} {
		t.Run(fmt.Sprint(platform), func(t *testing.T) {
			dir := writeTestPackageDir(t)
			sub := filepath.Join(dir, "sub")
			require.NoError(t, os.Mkdir(sub, 0700))
			name := filepath.Join(dir, manifestFileName)
			raw, err := os.ReadFile(name)
			require.NoError(t, err)
			raw = append(raw, []byte("\nui:\n  bundle: /ui/bundle.js\n  styles: [/ui/styles.css]\n")...)
			require.NoError(t, os.WriteFile(name, raw, 0600))
			css := filepath.Join(dir, "ui", "styles.css")
			require.NoError(t, os.WriteFile(css, []byte("body {}"), 0600))
			assert.Error(t, packToFile(dir, css, platform))
			after, err := os.ReadFile(css)
			require.NoError(t, err)
			assert.Equal(t, "body {}", string(after))
			shortcut := filepath.Join(t.TempDir(), "shortcut")
			if err := os.Symlink(sub, shortcut); err != nil {
				t.Skip(err)
			}
			equivalent := shortcut + string(filepath.Separator) + ".." + string(filepath.Separator) + manifestFileName
			assert.Error(t, packToFile(dir, equivalent, platform))
			after, err = os.ReadFile(name)
			require.NoError(t, err)
			require.Equal(t, raw, after)
		})
	}
}

func TestPackToFileOutputCase(t *testing.T) {
	for _, platform := range []bool{false, true} {
		t.Run(fmt.Sprint(platform), func(t *testing.T) {
			dir := writeTestPackageDir(t)
			initial := filepath.Join(dir, "archive.tar.gz")
			require.NoError(t, packToFile(dir, initial, platform))
			variant := filepath.Join(dir, "ARCHIVE.TAR.GZ")
			_, statErr := os.Stat(variant)
			caseInsensitive := statErr == nil
			require.NoError(t, packToFile(dir, variant, platform))
			data, err := os.ReadFile(variant)
			require.NoError(t, err)
			names := tarEntryNames(t, data)
			if caseInsensitive {
				require.NotContains(t, names, "archive.tar.gz")
			} else {
				require.Contains(t, names, "archive.tar.gz")
			}
			require.NotContains(t, names, "ARCHIVE.TAR.GZ")
			_, err = pkgtar.Verify(bytes.NewReader(data))
			require.NoError(t, err)
		})
	}
}
