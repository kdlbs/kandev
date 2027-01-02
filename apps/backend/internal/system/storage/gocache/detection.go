package gocache

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/kandev/kandev/internal/system/storage"
)

func defaultGoCachePath() (string, bool) {
	if configured := os.Getenv("GOCACHE"); configured != "" {
		return configuredGoCachePath(configured)
	}
	userPath, skipUserEnv, explicitPath, err := goEnvPath()
	if err != nil {
		return "", false
	}
	if !skipUserEnv {
		value, found, err := readGoCacheFromUserEnv(userPath)
		if err != nil && (explicitPath || !errors.Is(err, os.ErrNotExist)) {
			return "", false
		}
		if found && value != "" {
			return configuredGoCachePath(value)
		}
	}
	cacheDir, err := os.UserCacheDir()
	if err != nil || !filepath.IsAbs(cacheDir) {
		return "", false
	}
	return filepath.Join(cacheDir, "go-build"), true
}

func configuredGoCachePath(path string) (string, bool) {
	if path == "off" || !filepath.IsAbs(path) {
		return "", false
	}
	return filepath.Clean(path), true
}

func goEnvPath() (string, bool, bool, error) {
	if configured := os.Getenv("GOENV"); configured == "off" {
		return "", true, false, nil
	} else if configured != "" {
		return configured, false, true, nil
	}
	configDir, err := os.UserConfigDir()
	if err != nil {
		return "", false, false, err
	}
	if !filepath.IsAbs(configDir) {
		return "", false, false, errors.New("go user config directory is not absolute")
	}
	return filepath.Join(configDir, "go", "env"), false, false, nil
}

func readGoCacheFromUserEnv(path string) (string, bool, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return "", false, err
	}
	var value string
	found := false
	for _, line := range strings.Split(string(content), "\n") {
		trimmedLine := strings.TrimSpace(line)
		if trimmedLine == "" || strings.HasPrefix(trimmedLine, "#") {
			continue
		}
		key, configured, ok := strings.Cut(line, "=")
		if ok && strings.TrimSpace(key) == "GOCACHE" {
			value = configured
			found = true
		}
	}
	return value, found, nil
}

// DetectedCache offers Go's current cache only for a new unmanaged setup.
func (p *Provider) DetectedCache(settings storage.StorageMaintenanceSettings) (string, bool) {
	if settings.GoCache.Enabled || settings.GoCache.AdoptedPath != "" {
		return "", false
	}
	managedPath, _, err := p.cachePath(settings)
	if err != nil || hasValidMarker(managedPath) {
		return "", false
	}
	path, ok := defaultGoCachePath()
	if !ok || path == filepath.VolumeName(path)+string(filepath.Separator) {
		return "", false
	}
	info, err := os.Lstat(path)
	if err != nil || info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return "", false
	}
	trashRoot := filepath.Clean(p.config.TrashDir)
	if !filepath.IsAbs(trashRoot) || pathsOverlap(path, trashRoot) {
		return "", false
	}
	if err := p.validateCacheAndTrash(path); err != nil {
		return "", false
	}
	return path, true
}
