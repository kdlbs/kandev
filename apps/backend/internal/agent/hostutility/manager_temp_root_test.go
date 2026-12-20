package hostutility

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	agentregistry "github.com/kandev/kandev/internal/agent/registry"
	"github.com/kandev/kandev/internal/system/storage"
	"github.com/kandev/kandev/internal/system/storage/tempartifacts"
)

func TestHostUtilityTempRoot(t *testing.T) {
	alias, realRoot := hostUtilityTempRootAlias(t)
	t.Run("default alias", func(t *testing.T) {
		assertHostUtilityTempRootCycle(t, alias, realRoot)
	})
	t.Run("default real root", func(t *testing.T) {
		assertHostUtilityTempRootCycle(t, realRoot, realRoot)
	})
	t.Run("configured alias remains strict", func(t *testing.T) {
		t.Setenv("TMPDIR", realRoot)
		store := newHostUtilityTempArtifactStore()
		registry := tempartifacts.NewRegistry(tempartifacts.Config{Store: store, TempRoot: alias})
		if _, err := registry.Create(context.Background(), storage.TemporaryArtifactKindHostUtility, nil); err == nil {
			t.Fatal("configured symlink root was accepted")
		}
		if len(store.artifacts) != 0 {
			t.Fatalf("artifacts after rejected root = %d, want none", len(store.artifacts))
		}
	})
	t.Run("redirected child remains untouched", func(t *testing.T) {
		assertHostUtilityRedirectRejected(t, realRoot)
	})
	t.Run("swapped marker remains untouched", func(t *testing.T) {
		assertHostUtilityMarkerSwapRejected(t, realRoot)
	})
}

func hostUtilityTempRootAlias(t *testing.T) (string, string) {
	t.Helper()
	if runtime.GOOS == "darwin" {
		if info, err := os.Lstat("/tmp"); err == nil && info.Mode()&os.ModeSymlink != 0 {
			realRoot, err := filepath.EvalSymlinks("/tmp")
			if err != nil {
				t.Fatalf("resolve /tmp: %v", err)
			}
			return "/tmp", realRoot
		}
	}
	realRoot := t.TempDir()
	alias := filepath.Join(t.TempDir(), "tmp-alias")
	if err := os.Symlink(realRoot, alias); err != nil {
		t.Fatalf("create temp root alias: %v", err)
	}
	return alias, realRoot
}

func assertHostUtilityTempRootCycle(t *testing.T, root, realRoot string) {
	t.Helper()
	t.Setenv("TMPDIR", root)
	store := newHostUtilityTempArtifactStore()
	registry := tempartifacts.NewRegistry(tempartifacts.Config{Store: store})
	manager := newHostUtilityTempRootManager(t, registry)
	if err := manager.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	parent := manager.parentTmpDir
	if filepath.Dir(parent) != realRoot {
		t.Fatalf("host utility parent = %q, want direct child of %q", parent, realRoot)
	}
	manager.Stop(context.Background())
	if _, err := os.Lstat(parent); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("owned parent after Stop: err=%v, want not exist", err)
	}
	artifact, ok := store.artifactForPath(parent)
	if !ok || artifact.State != storage.TemporaryArtifactStateDeleted {
		t.Fatalf("artifact after Stop = %#v, registered=%v; want deleted", artifact, ok)
	}
}

func assertHostUtilityRedirectRejected(t *testing.T, realRoot string) {
	t.Helper()
	t.Setenv("TMPDIR", realRoot)
	manager, store := newStartedHostUtilityTempRootManager(t)
	parent := manager.parentTmpDir
	outside := t.TempDir()
	sentinel := filepath.Join(outside, "keep.txt")
	if err := os.WriteFile(sentinel, []byte("owned elsewhere"), 0o600); err != nil {
		t.Fatalf("write sentinel: %v", err)
	}
	moved := parent + "-moved"
	if err := os.Rename(parent, moved); err != nil {
		t.Fatalf("move registered parent: %v", err)
	}
	if err := os.Symlink(outside, parent); err != nil {
		t.Fatalf("redirect registered parent: %v", err)
	}
	manager.Stop(context.Background())
	if _, err := os.Stat(sentinel); err != nil {
		t.Fatalf("redirect target changed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(moved, tempartifacts.MarkerName)); err != nil {
		t.Fatalf("moved owned directory was removed: %v", err)
	}
	if artifact, ok := store.artifactForPath(parent); !ok || artifact.State != storage.TemporaryArtifactStateActive {
		t.Fatalf("redirected artifact = %#v, registered=%v; want active", artifact, ok)
	}
	_ = os.Remove(parent)
	_ = os.RemoveAll(moved)
}

func assertHostUtilityMarkerSwapRejected(t *testing.T, realRoot string) {
	t.Helper()
	t.Setenv("TMPDIR", realRoot)
	manager, store := newStartedHostUtilityTempRootManager(t)
	parent := manager.parentTmpDir
	sentinel := filepath.Join(parent, "keep.txt")
	if err := os.WriteFile(sentinel, []byte("owned directory"), 0o600); err != nil {
		t.Fatalf("write sentinel: %v", err)
	}
	swapped, err := json.Marshal(map[string]string{"id": "other", "kind": "host_utility", "token": "changed"})
	if err != nil {
		t.Fatalf("encode swapped marker: %v", err)
	}
	if err := os.WriteFile(filepath.Join(parent, tempartifacts.MarkerName), swapped, 0o600); err != nil {
		t.Fatalf("swap marker: %v", err)
	}
	manager.Stop(context.Background())
	if _, err := os.Stat(sentinel); err != nil {
		t.Fatalf("owned directory was removed after marker swap: %v", err)
	}
	if artifact, ok := store.artifactForPath(parent); !ok || artifact.State != storage.TemporaryArtifactStateActive {
		t.Fatalf("swapped artifact = %#v, registered=%v; want active", artifact, ok)
	}
	_ = os.RemoveAll(parent)
}

func newStartedHostUtilityTempRootManager(t *testing.T) (*Manager, *hostUtilityTempArtifactStore) {
	t.Helper()
	store := newHostUtilityTempArtifactStore()
	registry := tempartifacts.NewRegistry(tempartifacts.Config{Store: store})
	manager := newHostUtilityTempRootManager(t, registry)
	if err := manager.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	return manager, store
}

func newHostUtilityTempRootManager(t *testing.T, artifacts *tempartifacts.Registry) *Manager {
	t.Helper()
	log := newTestLogger(t)
	manager := NewManager(agentregistry.NewRegistry(log), "", 0, nil, log)
	manager.SetTemporaryArtifactRegistry(artifacts)
	return manager
}

type hostUtilityTempArtifactStore struct {
	artifacts map[string]storage.TemporaryArtifact
}

func newHostUtilityTempArtifactStore() *hostUtilityTempArtifactStore {
	return &hostUtilityTempArtifactStore{artifacts: make(map[string]storage.TemporaryArtifact)}
}

func (s *hostUtilityTempArtifactStore) CreateTemporaryArtifact(_ context.Context, artifact *storage.TemporaryArtifact) error {
	s.artifacts[artifact.ID] = *artifact
	return nil
}

func (s *hostUtilityTempArtifactStore) GetTemporaryArtifact(_ context.Context, id string) (storage.TemporaryArtifact, error) {
	artifact, ok := s.artifacts[id]
	if !ok {
		return storage.TemporaryArtifact{}, storage.ErrNotFound
	}
	return artifact, nil
}

func (s *hostUtilityTempArtifactStore) ListTemporaryArtifacts(context.Context) ([]storage.TemporaryArtifact, error) {
	artifacts := make([]storage.TemporaryArtifact, 0, len(s.artifacts))
	for _, artifact := range s.artifacts {
		artifacts = append(artifacts, artifact)
	}
	return artifacts, nil
}

func (s *hostUtilityTempArtifactStore) HeartbeatTemporaryArtifact(_ context.Context, id string, at time.Time) error {
	artifact, ok := s.artifacts[id]
	if !ok {
		return storage.ErrNotFound
	}
	artifact.LastHeartbeatAt = &at
	s.artifacts[id] = artifact
	return nil
}

func (s *hostUtilityTempArtifactStore) TransitionTemporaryArtifact(
	_ context.Context,
	id string,
	next storage.TemporaryArtifactState,
	lastError string,
	at time.Time,
) error {
	artifact, ok := s.artifacts[id]
	if !ok {
		return storage.ErrNotFound
	}
	artifact.State = next
	artifact.LastError = lastError
	at = at.UTC()
	switch next {
	case storage.TemporaryArtifactStateClosed:
		artifact.ClosedAt = &at
	case storage.TemporaryArtifactStateDeleted:
		artifact.DeletedAt = &at
	}
	s.artifacts[id] = artifact
	return nil
}

func (s *hostUtilityTempArtifactStore) artifactForPath(path string) (storage.TemporaryArtifact, bool) {
	for _, artifact := range s.artifacts {
		if artifact.Path == path {
			return artifact, true
		}
	}
	return storage.TemporaryArtifact{}, false
}
