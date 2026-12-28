//go:build linux

package persistence

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kandev/kandev/internal/common/config"
)

func TestProvidePoolCloseReleasesComparisonSourceHandle(t *testing.T) {
	dir := t.TempDir()
	dataDir := filepath.Join(dir, "data")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		t.Fatalf("mkdir data dir: %v", err)
	}
	dbPath := filepath.Join(dataDir, "kandev.db")
	seedV0DB(t, dbPath)

	cfg := &config.Config{HomeDir: dir}
	cfg.Database.Path = dbPath
	log, _ := backupReuseTestLogger(t)
	pool, cleanup, err := Provide(cfg, log, "v1")
	if err != nil {
		t.Fatalf("Provide: %v", err)
	}
	t.Cleanup(func() { _ = cleanup() })

	if got := openFileDescriptorCountForPath(t, dbPath); got == 0 {
		t.Fatal("Provide left no open database descriptors to close")
	}
	if err := pool.Close(); err != nil {
		t.Fatalf("close pool directly: %v", err)
	}
	if got := openFileDescriptorCountForPath(t, dbPath); got != 0 {
		t.Fatalf("open database descriptors after direct pool.Close() = %d, want 0", got)
	}
}

func openFileDescriptorCountForPath(t *testing.T, path string) int {
	t.Helper()
	entries, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		t.Fatalf("read process file descriptors: %v", err)
	}
	wantPath, err := filepath.Abs(path)
	if err != nil {
		t.Fatalf("resolve database path: %v", err)
	}
	count := 0
	for _, entry := range entries {
		target, err := os.Readlink(filepath.Join("/proc/self/fd", entry.Name()))
		if err != nil {
			continue
		}
		if strings.TrimSuffix(target, " (deleted)") == wantPath {
			count++
		}
	}
	return count
}
