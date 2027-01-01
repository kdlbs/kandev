package backendapp

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	storagepkg "github.com/kandev/kandev/internal/system/storage"
	"github.com/kandev/kandev/internal/system/storage/gocache"
)

func TestStorageSettingsCapabilitiesOfferDetectedGoCacheOnlyForNewSetup(t *testing.T) {
	home := t.TempDir()
	candidate := filepath.Join(t.TempDir(), "go-build")
	if err := os.Mkdir(candidate, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GOCACHE", candidate)
	t.Setenv("GOENV", "off")
	settings, _ := newStorageMaintenanceStores(t)
	provider := gocache.New(gocache.Config{
		HomeDir: home, TrashDir: filepath.Join(home, "trash"), Settings: settings,
	})
	overview := &storageOverview{settings: settings, goCache: provider, homeDir: home}
	current := storagepkg.DefaultSettings()

	capabilities := overview.SettingsCapabilities(context.Background(), current)
	if capabilities.DetectedGoCachePath != candidate {
		t.Fatalf("detected_go_cache_path = %q, want %q", capabilities.DetectedGoCachePath, candidate)
	}

	current.GoCache.Enabled = true
	capabilities = overview.SettingsCapabilities(context.Background(), current)
	if capabilities.DetectedGoCachePath != "" {
		t.Fatalf("enabled management still offered %q", capabilities.DetectedGoCachePath)
	}

	current = storagepkg.DefaultSettings()
	current.GoCache.AdoptedPath = filepath.Join(home, "already-adopted")
	capabilities = overview.SettingsCapabilities(context.Background(), current)
	if capabilities.DetectedGoCachePath != "" {
		t.Fatalf("already adopted settings still offered %q", capabilities.DetectedGoCachePath)
	}
}
