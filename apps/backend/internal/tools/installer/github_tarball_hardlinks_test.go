package installer

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

type hardLinkTarEntry struct {
	name     string
	typeflag byte
	linkname string
	content  string
}

type tarballResponse struct {
	status  int
	archive []byte
}

func tarGzWithEntries(t *testing.T, entries ...hardLinkTarEntry) []byte {
	t.Helper()
	var buf bytes.Buffer
	gzWriter := gzip.NewWriter(&buf)
	tarWriter := tar.NewWriter(gzWriter)
	for _, entry := range entries {
		typeflag := entry.typeflag
		if typeflag == 0 {
			typeflag = tar.TypeReg
		}
		header := &tar.Header{Name: entry.name, Typeflag: typeflag, Mode: 0o755, Linkname: entry.linkname}
		if typeflag == tar.TypeReg {
			header.Size = int64(len(entry.content))
		}
		if err := tarWriter.WriteHeader(header); err != nil {
			t.Fatalf("write tar header for %s: %v", entry.name, err)
		}
		if typeflag == tar.TypeReg {
			if _, err := tarWriter.Write([]byte(entry.content)); err != nil {
				t.Fatalf("write tar content for %s: %v", entry.name, err)
			}
		}
	}
	if err := tarWriter.Close(); err != nil {
		t.Fatalf("close tar writer: %v", err)
	}
	if err := gzWriter.Close(); err != nil {
		t.Fatalf("close gzip writer: %v", err)
	}
	return buf.Bytes()
}

func stubTarballResponses(t *testing.T, responses ...tarballResponse) func() int {
	t.Helper()
	requestCount := 0
	swapDownloadClient(t, &http.Client{Transport: roundTripFunc(func(_ *http.Request) (*http.Response, error) {
		index := requestCount
		requestCount++
		response := tarballResponse{status: http.StatusInternalServerError}
		if index < len(responses) {
			response = responses[index]
		}
		return &http.Response{
			StatusCode: response.status,
			Body:       io.NopCloser(bytes.NewReader(response.archive)),
			Header:     make(http.Header),
		}, nil
	})})
	return func() int { return requestCount }
}

func hardLinkTestStrategy(installDir string) (*GithubTarballStrategy, string) {
	target := runtime.GOOS + "-" + runtime.GOARCH
	return NewGithubTarballStrategy(installDir, "tool", GithubTarballConfig{
		Owner:        "owner",
		Repo:         "repo",
		Version:      "1.0.0",
		AssetPattern: "tool-{version}-{os}-{arch}.tar.gz",
		BinaryPath:   "tool-{version}-{os}-{arch}/bin/tool",
		Targets: map[string]string{
			runtime.GOOS + "/" + runtime.GOARCH: target,
		},
	}, testLogger()), "tool-1.0.0-" + target + "/bin/tool"
}

func assertHardLink(t *testing.T, source, alias, content string) {
	t.Helper()
	data, err := os.ReadFile(alias)
	if err != nil {
		t.Fatalf("read hard link %s: %v", alias, err)
	}
	if string(data) != content {
		t.Fatalf("hard link content = %q, want %q", data, content)
	}
	sourceInfo, err := os.Stat(source)
	if err != nil {
		t.Fatalf("stat hard link source: %v", err)
	}
	aliasInfo, err := os.Stat(alias)
	if err != nil {
		t.Fatalf("stat hard link alias: %v", err)
	}
	if !os.SameFile(sourceInfo, aliasInfo) {
		t.Fatalf("%s is not a hard link to %s", alias, source)
	}
}

func TestExtractTarGz_HardLink(t *testing.T) {
	release := "code-server-4.96.4-linux-arm64"
	sourceName := release + "/lib/node_modules/argon2/build/Release/argon2.node"
	aliasName := release + "/lib/node_modules/argon2/lib/binding/napi-v3/argon2.node"
	archive := tarGzWithEntries(t,
		hardLinkTarEntry{name: sourceName, content: "native binding"},
		hardLinkTarEntry{name: aliasName, typeflag: tar.TypeLink, linkname: sourceName},
	)
	destDir := t.TempDir()
	if _, err := os.Stat(filepath.Join(destDir, filepath.Dir(aliasName))); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("hard link parents should start absent, stat error = %v", err)
	}

	for pass := 0; pass < 2; pass++ {
		if err := extractTarGz(bytes.NewReader(archive), destDir); err != nil {
			t.Fatalf("extractTarGz pass %d: %v", pass+1, err)
		}
		assertHardLink(t, filepath.Join(destDir, sourceName), filepath.Join(destDir, aliasName), "native binding")
	}
}

func TestExtractTarGz_HardLinkReplacement(t *testing.T) {
	sourceName := "release/lib/source"
	aliasName := "release/lib/alias"
	archive := tarGzWithEntries(t,
		hardLinkTarEntry{name: sourceName, content: "original source"},
		hardLinkTarEntry{name: aliasName, typeflag: tar.TypeLink, linkname: sourceName},
		hardLinkTarEntry{name: aliasName, content: "replacement alias"},
	)
	destDir := t.TempDir()

	for pass := 0; pass < 2; pass++ {
		if err := extractTarGz(bytes.NewReader(archive), destDir); err != nil {
			t.Fatalf("extractTarGz pass %d: %v", pass+1, err)
		}
		for path, expected := range map[string]string{
			sourceName: "original source",
			aliasName:  "replacement alias",
		} {
			data, err := os.ReadFile(filepath.Join(destDir, path))
			if err != nil {
				t.Fatalf("read %s after pass %d: %v", path, pass+1, err)
			}
			if string(data) != expected {
				t.Fatalf("%s after pass %d = %q, want %q", path, pass+1, data, expected)
			}
		}
		sourceInfo, err := os.Stat(filepath.Join(destDir, sourceName))
		if err != nil {
			t.Fatalf("stat source after pass %d: %v", pass+1, err)
		}
		aliasInfo, err := os.Stat(filepath.Join(destDir, aliasName))
		if err != nil {
			t.Fatalf("stat alias after pass %d: %v", pass+1, err)
		}
		if os.SameFile(sourceInfo, aliasInfo) {
			t.Fatalf("replacement alias shares the source inode after pass %d", pass+1)
		}
	}
}

func TestExtractTarGz_RegularFileRefusesDirectory(t *testing.T) {
	targetName := "release/lib/target"
	archive := tarGzWithEntries(t,
		hardLinkTarEntry{name: targetName, typeflag: tar.TypeDir},
		hardLinkTarEntry{name: targetName, content: "file"},
	)
	destDir := t.TempDir()
	if err := extractTarGz(bytes.NewReader(archive), destDir); err == nil {
		t.Fatal("extractTarGz replaced a directory with a regular file")
	} else if !strings.Contains(err.Error(), "cannot replace directory with file") {
		t.Fatalf("extractTarGz error = %q, want directory refusal", err)
	}
	info, err := os.Stat(filepath.Join(destDir, targetName))
	if err != nil {
		t.Fatalf("stat directory after refusal: %v", err)
	}
	if !info.IsDir() {
		t.Fatal("directory was replaced after refusal")
	}
}

func TestGithubTarballStrategyInstallRejectsInvalidHardLink(t *testing.T) {
	type invalidFixture struct {
		name               string
		source             string
		entries            []hardLinkTarEntry
		seedSource         bool
		expectedErrorParts []string
	}
	for _, fixture := range []invalidFixture{
		{name: "absolute source", source: "absolute"},
		{name: "escaping source", source: "../outside-sentinel"},
		{name: "self reference", source: "self"},
		{name: "missing source", source: "release/lib/missing"},
		{name: "stale source", source: "release/lib/stale", seedSource: true},
		{name: "directory source", source: "release/lib/source", entries: []hardLinkTarEntry{{name: "release/lib/source", typeflag: tar.TypeDir}}},
		{
			name:   "symlink source",
			source: "release/lib/source",
			entries: []hardLinkTarEntry{
				{name: "release/lib", typeflag: tar.TypeDir},
				{name: "release/lib/source", typeflag: tar.TypeSymlink, linkname: "release/bin/tool"},
			},
			expectedErrorParts: []string{"hard link", "hard link source was not an earlier regular archive entry"},
		},
		{name: "replaced regular source", source: "release/lib/source", entries: []hardLinkTarEntry{{name: "release/lib/source", content: "regular"}, {name: "release/lib/source", typeflag: tar.TypeSymlink, linkname: "release/bin/tool"}}},
		{
			name:   "source under symlinked parent",
			source: "release/lib/alias-dir/source",
			entries: []hardLinkTarEntry{
				{name: "release/lib", typeflag: tar.TypeDir},
				{name: "release/lib/alias-dir", typeflag: tar.TypeSymlink, linkname: "."},
				{name: "release/lib/alias-dir/source", content: "regular"},
			},
			expectedErrorParts: []string{"invalid hard link source", "symlinked parent directory: release/lib/alias-dir"},
		},
		{name: "destination under symlinked parent", source: "release/lib/source", entries: []hardLinkTarEntry{{name: "release/lib/source", content: "regular"}, {name: "release/lib/binding", typeflag: tar.TypeSymlink, linkname: "."}}},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			parent := t.TempDir()
			installDir := filepath.Join(parent, "install")
			strategy, binaryName := hardLinkTestStrategy(installDir)
			aliasName := "release/lib/binding/napi-v3/argon2.node"
			sourceName := fixture.source
			sentinel := filepath.Join(parent, "outside-sentinel")
			if err := os.WriteFile(sentinel, []byte("safe"), 0o600); err != nil {
				t.Fatal(err)
			}
			if sourceName == "absolute" {
				sourceName = sentinel
			}
			if sourceName == "self" {
				sourceName = aliasName
			}
			if fixture.seedSource {
				stalePath := filepath.Join(installDir, filepath.FromSlash(sourceName))
				if err := os.MkdirAll(filepath.Dir(stalePath), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(stalePath, []byte("stale"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			badEntries := []hardLinkTarEntry{{name: binaryName, content: "binary"}}
			badEntries = append(badEntries, fixture.entries...)
			badEntries = append(badEntries, hardLinkTarEntry{name: aliasName, typeflag: tar.TypeLink, linkname: sourceName})
			validArchive := validHardLinkArchive(t, binaryName, aliasName)
			requests := stubTarballResponses(t,
				tarballResponse{status: http.StatusOK, archive: tarGzWithEntries(t, badEntries...)},
				tarballResponse{status: http.StatusOK, archive: validArchive},
			)

			if _, err := strategy.Install(t.Context()); err == nil {
				t.Fatal("Install() accepted an invalid hard link")
			} else {
				for _, expected := range fixture.expectedErrorParts {
					if !strings.Contains(err.Error(), expected) {
						t.Fatalf("Install() error %q does not contain %q", err, expected)
					}
				}
			}
			if requests() != 1 {
				t.Fatalf("request count after invalid link = %d, want 1", requests())
			}
			for _, path := range []string{filepath.Join(installDir, aliasName), filepath.Join(installDir, binaryName) + ".install-complete-v2"} {
				if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
					t.Fatalf("invalid link left %s present, lstat error = %v", path, err)
				}
			}
			if data, err := os.ReadFile(sentinel); err != nil || string(data) != "safe" {
				t.Fatalf("outside sentinel changed: data=%q err=%v", data, err)
			}

			if _, err := strategy.Install(t.Context()); err != nil {
				t.Fatalf("Install() valid retry: %v", err)
			}
			assertHardLink(t, filepath.Join(installDir, "release/lib/valid-source"), filepath.Join(installDir, aliasName), "valid binding")
			if requests() != 2 {
				t.Fatalf("request count after retry = %d, want 2", requests())
			}
		})
	}
}

func validHardLinkArchive(t *testing.T, binaryName, aliasName string) []byte {
	t.Helper()
	return tarGzWithEntries(t,
		hardLinkTarEntry{name: binaryName, content: "complete binary"},
		hardLinkTarEntry{name: "release/lib", typeflag: tar.TypeDir},
		hardLinkTarEntry{name: "release/lib/binding", typeflag: tar.TypeDir},
		hardLinkTarEntry{name: "release/lib/binding/napi-v3", typeflag: tar.TypeDir},
		hardLinkTarEntry{name: "release/lib/alias-dir", typeflag: tar.TypeDir},
		hardLinkTarEntry{name: "release/lib/valid-source", content: "valid binding"},
		hardLinkTarEntry{name: aliasName, typeflag: tar.TypeLink, linkname: "release/lib/valid-source"},
	)
}

func TestGithubTarballStrategyInstallRepairsLegacyMarker(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	installDir := t.TempDir()
	strategy, binaryName := hardLinkTestStrategy(installDir)
	resolverName := filepath.Base(binaryName)
	binaryPath := filepath.Join(installDir, binaryName)
	if err := os.MkdirAll(filepath.Dir(binaryPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(binaryPath, []byte("legacy binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	legacyMarker := binaryPath + ".install-complete"
	if err := os.WriteFile(legacyMarker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	aliasName := "release/lib/binding/napi-v3/argon2.node"
	archive := validHardLinkArchive(t, binaryName, aliasName)
	requests := stubTarballResponses(t,
		tarballResponse{status: http.StatusServiceUnavailable},
		tarballResponse{status: http.StatusOK, archive: archive},
	)

	if _, err := ResolveBinary(t.Context(), resolverName, nil, strategy, testLogger()); err == nil {
		t.Fatal("ResolveBinary() reused the legacy completion marker")
	}
	for _, path := range []string{legacyMarker, binaryPath + ".install-complete-v2"} {
		if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("failed refresh left marker %s present, lstat error = %v", path, err)
		}
	}
	resolvedPath, err := ResolveBinary(t.Context(), resolverName, nil, strategy, testLogger())
	if err != nil {
		t.Fatalf("ResolveBinary() repair retry: %v", err)
	}
	if resolvedPath != binaryPath {
		t.Fatalf("ResolveBinary() returned %q, want %q", resolvedPath, binaryPath)
	}
	assertHardLink(t, filepath.Join(installDir, "release/lib/valid-source"), filepath.Join(installDir, aliasName), "valid binding")
	if _, err := os.Stat(binaryPath + ".install-complete-v2"); err != nil {
		t.Fatalf("current completion marker missing after repair: %v", err)
	}
	reusedPath, err := ResolveBinary(t.Context(), resolverName, nil, strategy, testLogger())
	if err != nil {
		t.Fatalf("ResolveBinary() offline reuse: %v", err)
	}
	if reusedPath != resolvedPath {
		t.Fatalf("ResolveBinary() offline reuse returned %q, want %q", reusedPath, resolvedPath)
	}
	if requests() != 2 {
		t.Fatalf("download requests = %d, want 2 after repair and offline reuse", requests())
	}
}
