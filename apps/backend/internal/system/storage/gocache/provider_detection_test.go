package gocache

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/kandev/kandev/internal/system/storage"
)

func TestDefaultGoCachePathUsesGoEnvironmentPrecedence(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("APPDATA", filepath.Join(home, "config"))
	t.Setenv("LOCALAPPDATA", filepath.Join(home, "cache"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, "cache"))
	configDir, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	cacheDir, err := os.UserCacheDir()
	if err != nil {
		t.Fatal(err)
	}

	userEnv := filepath.Join(configDir, "go", "env")
	customEnv := filepath.Join(home, "custom-go-env")
	if err := os.MkdirAll(filepath.Dir(userEnv), 0o700); err != nil {
		t.Fatal(err)
	}
	processPath := filepath.Join(home, "process-cache")
	userPath := filepath.Join(home, "user-cache")
	customPath := filepath.Join(home, "custom-cache")

	tests := []struct {
		name           string
		process        string
		goenv          string
		defaultContent string
		customContent  string
		want           string
		wantExists     bool
		unreadable     bool
	}{
		{
			name: "process environment wins", process: processPath,
			defaultContent: "GOCACHE=" + userPath + "\n", want: processPath, wantExists: true,
		},
		{
			name: "explicit Go environment file", goenv: customEnv,
			defaultContent: "GOCACHE=" + userPath + "\n",
			customContent:  "# ignored\nGOOS=linux\nGOCACHE=" + customPath + "\n",
			want:           customPath, wantExists: true,
		},
		{
			name: "default Go environment file", defaultContent: "# comment\nGOCACHE=" + userPath + "\n",
			want: userPath, wantExists: true,
		},
		{
			name: "GOENV off skips user file", goenv: "off", defaultContent: "GOCACHE=" + userPath + "\n",
			want: filepath.Join(cacheDir, "go-build"), wantExists: true,
		},
		{
			name: "empty default file uses system cache", defaultContent: "\n# no cache setting\n",
			want: filepath.Join(cacheDir, "go-build"), wantExists: true,
		},
		{
			name: "empty configured cache uses system cache", defaultContent: "GOCACHE=\n",
			want: filepath.Join(cacheDir, "go-build"), wantExists: true,
		},
		{name: "process off suppresses fallback", process: "off"},
		{name: "process relative suppresses fallback", process: "relative-cache"},
		{name: "user off suppresses fallback", goenv: customEnv, customContent: "GOCACHE=off\n"},
		{name: "user relative suppresses fallback", goenv: customEnv, customContent: "GOCACHE=relative-cache\n"},
		{name: "unreadable user file suppresses fallback", goenv: customEnv, unreadable: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv("GOCACHE", test.process)
			t.Setenv("GOENV", test.goenv)
			if err := os.WriteFile(userEnv, []byte(test.defaultContent), 0o600); err != nil {
				t.Fatal(err)
			}
			if test.goenv == customEnv {
				writeGoCacheTestEnv(t, customEnv, test.customContent, test.unreadable)
			}
			got, ok := defaultGoCachePath()
			if ok != test.wantExists || got != test.want {
				t.Fatalf("defaultGoCachePath() = (%q, %t), want (%q, %t)", got, ok, test.want, test.wantExists)
			}
		})
	}
}

func TestReadGoCacheFromUserEnvPreservesConfiguredWhitespace(t *testing.T) {
	path := filepath.Join(t.TempDir(), "go.env")
	if err := os.WriteFile(path, []byte("GOCACHE=/tmp/go-cache \n"), 0o600); err != nil {
		t.Fatal(err)
	}

	got, found, err := readGoCacheFromUserEnv(path)
	if err != nil || !found || got != "/tmp/go-cache " {
		t.Fatalf("readGoCacheFromUserEnv() = (%q, %t, %v), want (%q, true, nil)", got, found, err, "/tmp/go-cache ")
	}
}

func writeGoCacheTestEnv(t *testing.T, path, content string, unreadable bool) {
	t.Helper()
	if !unreadable {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		return
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
}

func TestDetectedCacheOffersOnlySafeNewSetup(t *testing.T) {
	tests := []struct {
		name string
		edit func(*testing.T, string, string, string, *storage.StorageMaintenanceSettings) (string, string)
		want bool
	}{
		{name: "safe existing cache", want: true},
		{
			name: "management already enabled",
			edit: func(_ *testing.T, _, candidate, trash string, settings *storage.StorageMaintenanceSettings) (string, string) {
				settings.GoCache.Enabled = true
				return candidate, trash
			},
		},
		{
			name: "cache path already adopted",
			edit: func(_ *testing.T, _, candidate, trash string, settings *storage.StorageMaintenanceSettings) (string, string) {
				settings.GoCache.AdoptedPath = filepath.Join(filepath.Dir(candidate), "already-adopted")
				return candidate, trash
			},
		},
		{
			name: "candidate missing",
			edit: func(_ *testing.T, _, candidate, trash string, _ *storage.StorageMaintenanceSettings) (string, string) {
				return filepath.Join(filepath.Dir(candidate), "missing"), trash
			},
		},
		{
			name: "candidate is a file",
			edit: func(t *testing.T, _, candidate, trash string, _ *storage.StorageMaintenanceSettings) (string, string) {
				path := filepath.Join(filepath.Dir(candidate), "file")
				if err := os.WriteFile(path, nil, 0o600); err != nil {
					t.Fatal(err)
				}
				return path, trash
			},
		},
		{
			name: "candidate is a symlink",
			edit: func(t *testing.T, _, candidate, trash string, _ *storage.StorageMaintenanceSettings) (string, string) {
				path := filepath.Join(filepath.Dir(candidate), "link")
				if err := os.Symlink(candidate, path); err != nil {
					t.Fatal(err)
				}
				return path, trash
			},
		},
		{
			name: "candidate is filesystem root",
			edit: func(_ *testing.T, _, _ string, trash string, _ *storage.StorageMaintenanceSettings) (string, string) {
				return string(filepath.Separator), trash
			},
		},
		{
			name: "candidate overlaps trash",
			edit: func(_ *testing.T, _, candidate, _ string, _ *storage.StorageMaintenanceSettings) (string, string) {
				return candidate, filepath.Dir(candidate)
			},
		},
		{
			name: "Kandev cache already has ownership marker",
			edit: func(t *testing.T, home, candidate, trash string, _ *storage.StorageMaintenanceSettings) (string, string) {
				kandevCache := filepath.Join(home, "kandev", "cache", "go-build")
				if err := os.MkdirAll(kandevCache, 0o700); err != nil {
					t.Fatal(err)
				}
				if err := writeMarker(kandevCache); err != nil {
					t.Fatal(err)
				}
				return candidate, trash
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			home := t.TempDir()
			candidateRoot := t.TempDir()
			candidate := filepath.Join(candidateRoot, "go-build")
			if err := os.Mkdir(candidate, 0o700); err != nil {
				t.Fatal(err)
			}
			t.Setenv("GOCACHE", candidate)
			t.Setenv("GOENV", "off")
			settings := storage.DefaultSettings()
			trash := filepath.Join(home, "trash")
			path := candidate
			if test.edit != nil {
				path, trash = test.edit(t, home, candidate, trash, &settings)
			}
			t.Setenv("GOCACHE", path)
			provider := New(Config{HomeDir: filepath.Join(home, "kandev"), TrashDir: trash})
			got, ok := provider.DetectedCache(settings)
			if ok != test.want {
				t.Fatalf("DetectedCache() available = %t, want %t (path %q)", ok, test.want, got)
			}
			if ok && got != path {
				t.Fatalf("DetectedCache() path = %q, want %q", got, path)
			}
		})
	}
}

func TestDetectedCacheDoesNotCreateKandevCache(t *testing.T) {
	home := t.TempDir()
	candidate := filepath.Join(t.TempDir(), "go-build")
	if err := os.Mkdir(candidate, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GOCACHE", candidate)
	t.Setenv("GOENV", "off")
	settings := storage.DefaultSettings()
	provider := New(Config{HomeDir: filepath.Join(home, "kandev"), TrashDir: filepath.Join(home, "trash")})
	if _, ok := provider.DetectedCache(settings); !ok {
		t.Fatal("DetectedCache did not offer the safe existing cache")
	}
	if _, err := os.Lstat(filepath.Join(home, "kandev", "cache", "go-build")); !os.IsNotExist(err) {
		t.Fatalf("detection changed the Kandev cache directory: %v", err)
	}
}
