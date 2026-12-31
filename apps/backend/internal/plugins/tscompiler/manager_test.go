package tscompiler

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha512"
	"encoding/base64"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type archiveFile struct {
	name     string
	typeflag byte
	body     string
	linkname string
}

func requireShell(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("fixture compiler is a POSIX shell script")
	}
}

func buildArchive(t *testing.T, files ...archiveFile) []byte {
	t.Helper()
	var compressed bytes.Buffer
	gz := gzip.NewWriter(&compressed)
	tw := tar.NewWriter(gz)
	for _, file := range files {
		typeflag := file.typeflag
		if typeflag == 0 {
			typeflag = tar.TypeReg
		}
		header := &tar.Header{
			Name: file.name, Typeflag: typeflag, Mode: 0o755,
			Size: int64(len(file.body)), Linkname: file.linkname,
			ModTime: time.Unix(0, 0),
		}
		if typeflag != tar.TypeReg {
			header.Size = 0
		}
		if err := tw.WriteHeader(header); err != nil {
			t.Fatalf("write header %q: %v", file.name, err)
		}
		if typeflag == tar.TypeReg {
			if _, err := tw.Write([]byte(file.body)); err != nil {
				t.Fatalf("write body %q: %v", file.name, err)
			}
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatalf("close tar: %v", err)
	}
	if err := gz.Close(); err != nil {
		t.Fatalf("close gzip: %v", err)
	}
	return compressed.Bytes()
}

func shellCompiler(body string) string {
	return "#!/bin/sh\n/bin/mkdir -p out\n" + body
}

func okCompiler() string {
	return shellCompiler("printf '%s\\n' 'export default 1;' > out/view.js\n")
}

func testPlatform() string {
	return runtime.GOOS + "/" + runtime.GOARCH
}

func archiveIntegrity(archive []byte) string {
	sum := sha512.Sum512(archive)
	return "sha512-" + base64.StdEncoding.EncodeToString(sum[:])
}

func newTestManager(t *testing.T, registryURL string, archive []byte, configure func(*Options)) (*Manager, string) {
	t.Helper()
	dir := t.TempDir()
	options := Options{
		Dir:         dir,
		RegistryURL: registryURL,
		Integrity:   map[string]string{testPlatform(): archiveIntegrity(archive)},
		RunTimeout:  5 * time.Second,
		MemoryLimit: 256 << 20,
	}
	if configure != nil {
		configure(&options)
	}
	return New(options), dir
}

func newArchiveServer(t *testing.T, archive []byte, requests *atomic.Int32) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, ".tgz") || !strings.Contains(r.URL.Path, "/@typescript/typescript-") {
			http.NotFound(w, r)
			return
		}
		if requests != nil {
			requests.Add(1)
		}
		_, _ = w.Write(archive)
	}))
	t.Cleanup(server.Close)
	return server
}

func TestManagerInstallsOnceAndReusesOffline(t *testing.T) {
	requireShell(t)
	archive := buildArchive(t, archiveFile{name: "package/lib/tsc", body: okCompiler()})
	var requests atomic.Int32
	server := newArchiveServer(t, archive, &requests)
	manager, _ := newTestManager(t, server.URL, archive, nil)

	binary, err := manager.Ensure(context.Background())
	if err != nil {
		t.Fatalf("Ensure: %v", err)
	}
	if !isRegularFile(binary) {
		t.Fatalf("compiler %q is not a regular file", binary)
	}
	if got := requests.Load(); got != 1 {
		t.Fatalf("downloads = %d, want 1", got)
	}
	server.Close()

	reused, err := manager.Ensure(context.Background())
	if err != nil {
		t.Fatalf("Ensure offline: %v", err)
	}
	if reused != binary {
		t.Fatalf("Ensure offline = %q, want %q", reused, binary)
	}

	result, err := manager.Compile(context.Background(), map[string][]byte{"view.tsx": []byte("export default function V() {}")})
	if err != nil {
		t.Fatalf("Compile offline: %v", err)
	}
	if !result.OK || string(result.Output["view.js"]) != "export default 1;\n" {
		t.Fatalf("Compile offline = %+v", result)
	}
	if got := requests.Load(); got != 1 {
		t.Fatalf("downloads after reuse = %d, want 1", got)
	}
}

func TestManagerConcurrentEnsureSharesOneDownload(t *testing.T) {
	requireShell(t)
	archive := buildArchive(t, archiveFile{name: "package/lib/tsc", body: okCompiler()})
	var requests atomic.Int32
	entered := make(chan struct{})
	release := make(chan struct{})
	var releaseOnce sync.Once
	releaseDownload := func() { releaseOnce.Do(func() { close(release) }) }
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if requests.Add(1) == 1 {
			close(entered)
		}
		<-release
		_, _ = w.Write(archive)
	}))
	t.Cleanup(server.Close)
	t.Cleanup(releaseDownload)
	manager, _ := newTestManager(t, server.URL, archive, nil)

	const workers = 6
	var wg sync.WaitGroup
	results := make([]string, workers)
	errs := make([]error, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			results[i], errs[i] = manager.Ensure(context.Background())
		}(i)
	}
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("download did not start")
	}
	time.Sleep(50 * time.Millisecond)
	releaseDownload()
	wg.Wait()
	if got := requests.Load(); got != 1 {
		t.Fatalf("downloads = %d, want 1", got)
	}
	for i := 0; i < workers; i++ {
		if errs[i] != nil {
			t.Fatalf("worker %d: %v", i, errs[i])
		}
		if results[i] == "" || results[i] != results[0] {
			t.Fatalf("worker %d binary = %q, want %q", i, results[i], results[0])
		}
	}
}

func TestManagerRejectsWrongIntegrityWithoutInstalling(t *testing.T) {
	requireShell(t)
	archive := buildArchive(t, archiveFile{name: "package/lib/tsc", body: okCompiler()})
	var requests atomic.Int32
	server := newArchiveServer(t, archive, &requests)
	manager, dir := newTestManager(t, server.URL, archive, func(options *Options) {
		options.Integrity = map[string]string{testPlatform(): archiveIntegrity([]byte("other archive"))}
	})

	if _, err := manager.Ensure(context.Background()); !errors.Is(err, ErrIntegrity) {
		t.Fatalf("Ensure error = %v, want ErrIntegrity", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("install dir has leftovers: %v", entries)
	}
	if got := requests.Load(); got != 1 {
		t.Fatalf("requests = %d, want 1", got)
	}
}

func TestManagerRetriesUnavailableDownload(t *testing.T) {
	requireShell(t)
	archive := buildArchive(t, archiveFile{name: "package/lib/tsc", body: okCompiler()})
	var up atomic.Bool
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if !up.Load() {
			hijacker, ok := w.(http.Hijacker)
			if !ok {
				t.Fatal("response writer cannot hijack")
			}
			conn, _, err := hijacker.Hijack()
			if err != nil {
				t.Fatalf("hijack: %v", err)
			}
			_ = conn.Close()
			return
		}
		_, _ = w.Write(archive)
	}))
	t.Cleanup(server.Close)
	manager, _ := newTestManager(t, server.URL, archive, nil)

	if _, err := manager.Ensure(context.Background()); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("offline Ensure error = %v, want ErrUnavailable", err)
	}
	up.Store(true)
	binary, err := manager.Ensure(context.Background())
	if err != nil {
		t.Fatalf("Ensure after retry: %v", err)
	}
	if !isRegularFile(binary) {
		t.Fatalf("binary %q not installed", binary)
	}
	if got := requests.Load(); got != 2 {
		t.Fatalf("requests = %d, want 2", got)
	}
}

func TestManagerRejectsUnsupportedPlatform(t *testing.T) {
	manager := New(Options{Dir: t.TempDir(), Platform: "plan9/mips"})
	if _, err := manager.Ensure(context.Background()); !errors.Is(err, ErrUnsupportedPlatform) {
		t.Fatalf("Ensure error = %v, want ErrUnsupportedPlatform", err)
	}
}

func TestManagerRejectsUnsafeArchiveEntries(t *testing.T) {
	requireShell(t)
	parent := t.TempDir()
	escape := filepath.Join(parent, "escape.txt")
	cases := map[string]archiveFile{
		"parent traversal": {name: "package/../escape.txt", body: "x"},
		"absolute path":    {name: escape, body: "x"},
		"outside package":  {name: "other/lib/tsc", body: okCompiler()},
		"symlink":          {name: "package/lib/tsc", typeflag: tar.TypeSymlink, linkname: escape},
		"hardlink":         {name: "package/lib/tsc", typeflag: tar.TypeLink, linkname: "package/other"},
	}
	for name, entry := range cases {
		t.Run(name, func(t *testing.T) {
			archive := buildArchive(t, archiveFile{name: "package/index.js", body: "x"}, entry)
			server := newArchiveServer(t, archive, nil)
			dir := filepath.Join(parent, "data", strings.ReplaceAll(name, " ", "-"), "plugins")
			if err := os.MkdirAll(dir, 0o700); err != nil {
				t.Fatalf("MkdirAll: %v", err)
			}
			manager := New(Options{
				Dir: dir, RegistryURL: server.URL,
				Integrity:  map[string]string{testPlatform(): archiveIntegrity(archive)},
				RunTimeout: 5 * time.Second,
			})
			if _, err := manager.Ensure(context.Background()); !errors.Is(err, ErrUnavailable) {
				t.Fatalf("Ensure error = %v, want ErrUnavailable", err)
			}
			entries, err := os.ReadDir(dir)
			if err != nil {
				t.Fatalf("ReadDir: %v", err)
			}
			if len(entries) != 0 {
				t.Fatalf("data dir has leftovers: %v", entries)
			}
			if _, err := os.Stat(escape); !os.IsNotExist(err) {
				t.Fatalf("escape file exists: %v", err)
			}
		})
	}
}

func TestManagerCanceledWaiterDoesNotFailOthers(t *testing.T) {
	requireShell(t)
	archive := buildArchive(t, archiveFile{name: "package/lib/tsc", body: okCompiler()})
	entered := make(chan struct{})
	release := make(chan struct{})
	var releaseOnce sync.Once
	releaseDownload := func() { releaseOnce.Do(func() { close(release) }) }
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if requests.Add(1) == 1 {
			close(entered)
		}
		<-release
		_, _ = w.Write(archive)
	}))
	t.Cleanup(server.Close)
	t.Cleanup(releaseDownload)
	manager, _ := newTestManager(t, server.URL, archive, nil)

	canceledCtx, cancel := context.WithCancel(context.Background())
	canceledDone := make(chan error, 1)
	go func() {
		_, err := manager.Ensure(canceledCtx)
		canceledDone <- err
	}()
	<-entered
	otherDone := make(chan error, 1)
	go func() {
		_, err := manager.Ensure(context.Background())
		otherDone <- err
	}()
	time.Sleep(50 * time.Millisecond)
	cancel()
	if err := <-canceledDone; !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled Ensure error = %v, want context.Canceled", err)
	}
	releaseDownload()
	if err := <-otherDone; err != nil {
		t.Fatalf("other Ensure: %v", err)
	}
	if got := requests.Load(); got != 1 {
		t.Fatalf("requests = %d, want 1", got)
	}
}

func TestManagerCompilerEnvironmentExcludesHostSecrets(t *testing.T) {
	requireShell(t)
	const secret = "kandev-test-secret-value"
	t.Setenv("KANDEV_TEST_SECRET", secret)
	archive := buildArchive(t, archiveFile{
		name: "package/lib/tsc",
		body: shellCompiler("export -p > out/view.js\n"),
	})
	server := newArchiveServer(t, archive, nil)
	manager, _ := newTestManager(t, server.URL, archive, nil)

	result, err := manager.Compile(context.Background(), map[string][]byte{"view.tsx": []byte("export default function V() {}")})
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	if !result.OK {
		t.Fatalf("Compile not ok: %q", result.Log)
	}
	env := string(result.Output["view.js"])
	if strings.Contains(env, "KANDEV_TEST_SECRET") || strings.Contains(env, secret) {
		t.Fatalf("compiler environment leaked host secret:\n%s", env)
	}
	if !strings.Contains(env, "GOMEMLIMIT=") || !strings.Contains(env, "HOME=") {
		t.Fatalf("compiler environment missing expected entries:\n%s", env)
	}
}

func TestManagerCompilerTimeout(t *testing.T) {
	requireShell(t)
	archive := buildArchive(t, archiveFile{
		name: "package/lib/tsc",
		body: shellCompiler("while :; do :; done\n"),
	})
	server := newArchiveServer(t, archive, nil)
	manager, _ := newTestManager(t, server.URL, archive, func(options *Options) {
		options.RunTimeout = 100 * time.Millisecond
	})
	start := time.Now()
	_, err := manager.Compile(context.Background(), map[string][]byte{"view.tsx": []byte("export default function V() {}")})
	if !errors.Is(err, ErrTimeout) {
		t.Fatalf("Compile error = %v, want ErrTimeout", err)
	}
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Fatalf("timeout took %s", elapsed)
	}
}

func TestManagerCompilerResourceLimits(t *testing.T) {
	requireShell(t)
	t.Run("input too large", func(t *testing.T) {
		manager := New(Options{Dir: t.TempDir()})
		large := bytes.Repeat([]byte("a"), maxInputBytes+1)
		if _, err := manager.Compile(context.Background(), map[string][]byte{"view.tsx": large}); !errors.Is(err, ErrResourceLimit) {
			t.Fatalf("Compile error = %v, want ErrResourceLimit", err)
		}
	})
	t.Run("output too large", func(t *testing.T) {
		script := shellCompiler("chunk=$(printf '%1024s' x)\ni=0\nwhile [ \"$i\" -lt 300 ]; do\n  printf '%s' \"$chunk\"\n  i=$((i+1))\ndone > out/view.js\n")
		archive := buildArchive(t, archiveFile{name: "package/lib/tsc", body: script})
		server := newArchiveServer(t, archive, nil)
		manager, _ := newTestManager(t, server.URL, archive, nil)
		if _, err := manager.Compile(context.Background(), map[string][]byte{"view.tsx": []byte("export default function V() {}")}); !errors.Is(err, ErrResourceLimit) {
			t.Fatalf("Compile error = %v, want ErrResourceLimit", err)
		}
	})
}

func TestManagerCompilerDiscardsOutputOnFailure(t *testing.T) {
	requireShell(t)
	script := shellCompiler("printf 'view.tsx(1,2): error TS2322: bad\\n'\nprintf '%s' 'stale' > out/view.js\nexit 1\n")
	archive := buildArchive(t, archiveFile{name: "package/lib/tsc", body: script})
	server := newArchiveServer(t, archive, nil)
	manager, _ := newTestManager(t, server.URL, archive, nil)

	result, err := manager.Compile(context.Background(), map[string][]byte{"view.tsx": []byte("export default function V() {}")})
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	if result.OK {
		t.Fatal("Compile OK = true, want false")
	}
	if len(result.Output) != 0 {
		t.Fatalf("Compile output = %v, want none", result.Output)
	}
	if !strings.Contains(result.Log, "TS2322") {
		t.Fatalf("Compile log = %q, want TS2322", result.Log)
	}
}
