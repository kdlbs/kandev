//go:build runtimeperf

package plugins

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/plugins/pkgtar/pkgtartest"
	"github.com/kandev/kandev/internal/plugins/store"
)

// BenchmarkPluginInstallFromURLDiscovery compares download paths using the
// existing extractor. It does not replace the paired foreground protocol.
func BenchmarkPluginInstallFromURLDiscovery(b *testing.B) {
	for _, size := range []int{2048, 1 << 20} {
		b.Run(fmt.Sprintf("%d-bytes", size), func(b *testing.B) {
			packageBytes := benchmarkPluginPackage(b, size)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write(packageBytes)
			}))
			defer server.Close()
			parentDir := b.TempDir()
			log, err := logger.NewLogger(logger.LoggingConfig{Level: "error", Format: "console"})
			if err != nil {
				b.Fatal(err)
			}
			ctx := context.Background()
			for _, staged := range []bool{false, true} {
				name := "buffered"
				if staged {
					name = "staged-download-only"
				}
				b.Run(name, func(b *testing.B) {
					b.ReportAllocs()
					b.ResetTimer()
					for i := 0; i < b.N; i++ {
						b.StopTimer()
						dir, err := os.MkdirTemp(parentDir, "install-*")
						if err != nil {
							b.Fatal(err)
						}
						svc := NewService(store.NewFSStore(dir), NewRegistry(), nil, log)
						svc.SetPluginsDir(dir)
						svc.SetRuntime(newFakeRuntime())
						b.StartTimer()
						var record *store.Record
						if staged {
							record, err = benchmarkStagedDownload(ctx, svc, server.URL, dir)
						} else {
							record, err = svc.InstallFromURL(ctx, server.URL)
						}
						if err != nil || record == nil || record.Status != StatusActive {
							b.Fatalf("install failed: record=%v error=%v", record, err)
						}
						b.StopTimer()
						if _, err := os.Stat(filepath.Join(record.InstallPath, "server", "plugin")); err != nil {
							b.Fatal(err)
						}
						if err := svc.Uninstall(ctx, record.ID); err != nil {
							b.Fatal(err)
						}
						if err := svc.Close(); err != nil {
							b.Fatal(err)
						}
						if err := os.RemoveAll(dir); err != nil {
							b.Fatal(err)
						}
						b.StartTimer()
					}
				})
			}
		})
	}
}

// benchmarkStagedDownload isolates download staging; extraction still uses the
// existing in-memory implementation and therefore is not the complete trial.
func benchmarkStagedDownload(ctx context.Context, svc *Service, url, dir string) (*store.Record, error) {
	reqCtx, cancel := context.WithTimeout(ctx, downloadTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := svc.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("download status %d", resp.StatusCode)
	}
	file, err := os.CreateTemp(dir, ".perf-download-*")
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close(); _ = os.Remove(file.Name()) }()
	n, err := io.Copy(file, io.LimitReader(resp.Body, maxDownloadSize+1))
	if err != nil {
		return nil, err
	}
	if n > maxDownloadSize {
		return nil, fmt.Errorf("download exceeds size limit")
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	return svc.Install(ctx, file)
}

func benchmarkPluginPackage(b testing.TB, size int) []byte {
	b.Helper()
	data := make([]byte, size)
	_, _ = rand.New(rand.NewSource(42)).Read(data)
	manifest := fmt.Sprintf("id: kandev-plugin-perf\napi_version: 1\nversion: 1.0.0\ndisplay_name: Perf\nruntime:\n  type: binary\n  executables:\n    %s-%s: server/plugin\n", runtime.GOOS, runtime.GOARCH)
	var archive bytes.Buffer
	if err := pkgtartest.WritePackage(&archive, map[string][]byte{
		"manifest.yaml": []byte(manifest), "server/plugin": data,
	}); err != nil {
		b.Fatal(err)
	}
	return archive.Bytes()
}

// TestPluginDownloadStagingDiscovery is an opt-in paired probe. It does not
// implement or validate the planned streaming extractor.
func TestPluginDownloadStagingDiscovery(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Minute)
	defer cancel()
	for _, size := range []int{2048, 1 << 20} {
		t.Run(fmt.Sprintf("%d-bytes", size), func(t *testing.T) {
			data := benchmarkPluginPackage(t, size)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write(data)
			}))
			defer server.Close()
			root := t.TempDir()
			log, err := logger.NewLogger(logger.LoggingConfig{Level: "error", Format: "console"})
			if err != nil {
				t.Fatal(err)
			}
			var deltas []float64
			for pair := 0; pair < 5; pair++ {
				var elapsed [2]time.Duration
				for step := 0; step < 2; step++ {
					variant := step
					if pair%2 == 1 {
						variant = 1 - step
					}
					installCtx, cancelInstall := context.WithTimeout(ctx, 30*time.Second)
					for install := 0; install < 3; install++ {
						elapsed[variant] += measurePluginDiscoveryInstall(t, installCtx, root, server.URL, log, variant == 1)
					}
					cancelInstall()
				}
				deltas = append(deltas, float64(elapsed[1])/float64(elapsed[0])-1)
			}
			sort.Float64s(deltas)
			t.Logf("download staging-only paired change: median %.2f%%, range %.2f%% to %.2f%% (5 pairs, no acceptance verdict)", 100*deltas[2], 100*deltas[0], 100*deltas[4])
		})
	}
}

func measurePluginDiscoveryInstall(t *testing.T, ctx context.Context, parent, url string, log *logger.Logger, staged bool) time.Duration {
	t.Helper()
	dir, err := os.MkdirTemp(parent, "install-*")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.RemoveAll(dir) }()
	svc := NewService(store.NewFSStore(dir), NewRegistry(), nil, log)
	svc.SetPluginsDir(dir)
	svc.SetRuntime(newFakeRuntime())
	defer func() { _ = svc.Close() }()
	started := time.Now()
	var record *store.Record
	if staged {
		record, err = benchmarkStagedDownload(ctx, svc, url, dir)
	} else {
		record, err = svc.InstallFromURL(ctx, url)
	}
	elapsed := time.Since(started)
	if err != nil || record == nil || record.Status != StatusActive {
		t.Fatalf("install failed: record=%v error=%v", record, err)
	}
	if _, err := os.Stat(filepath.Join(record.InstallPath, "server", "plugin")); err != nil {
		t.Fatal(err)
	}
	if err := svc.Uninstall(ctx, record.ID); err != nil {
		t.Fatal(err)
	}
	return elapsed
}
