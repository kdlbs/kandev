package backendapp

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/plugins"
	"github.com/kandev/kandev/internal/plugins/pkgtar"
	pluginruntime "github.com/kandev/kandev/internal/plugins/runtime"
	pluginstore "github.com/kandev/kandev/internal/plugins/store"
)

const sso06MaximumArchiveBytes = 50 * 1024 * 1024
const sso06PinnedArchiveBytes int64 = 30_950_541
const sso06PinnedArchiveSHA256 = "6f5b27262014c6d271dbec9eb4f67501ead2ea362424acc4e9bdefaa7cda84b1"
const sso06PinnedPackageTreeDigest = "sha256:b0cd6f053486344ac7f346bfbe36416ae931a06d5855e7a99948679009480e64"

func installVerifiedArchiveBuffer(
	input io.Reader, expectedLength int64, expectedSHA256 string, install func(io.Reader) error,
) error {
	if input == nil || install == nil || expectedLength <= 0 || expectedLength > sso06MaximumArchiveBytes {
		return errors.New("OIDC archive verification requires a bounded input and installer")
	}
	buffer, err := io.ReadAll(io.LimitReader(input, expectedLength+1))
	if err != nil {
		return fmt.Errorf("read OIDC archive: %w", err)
	}
	if int64(len(buffer)) != expectedLength {
		return errors.New("OIDC archive length does not match the reviewed pin")
	}
	digest := sha256.Sum256(buffer)
	if hex.EncodeToString(digest[:]) != expectedSHA256 {
		return errors.New("OIDC archive digest does not match the reviewed pin")
	}
	return install(bytes.NewReader(buffer))
}

func TestSSOOIDC06(t *testing.T) {
	if os.Getenv("KANDEV_SSO_OIDC_INTEGRATION") != "1" {
		t.Skip("only run by the explicit OIDC archive integration job")
	}
	archivePath := os.Getenv("OIDC_ARCHIVE")
	if archivePath == "" {
		t.Fatal("OIDC_ARCHIVE must name the verified producer package tar")
	}
	archive, err := os.ReadFile(archivePath)
	if err != nil {
		t.Fatalf("read verified OIDC archive: %v", err)
	}
	if int64(len(archive)) != sso06PinnedArchiveBytes {
		t.Fatalf("OIDC archive length = %d, want %d", len(archive), sso06PinnedArchiveBytes)
	}
	digest := sha256.Sum256(archive)
	if hex.EncodeToString(digest[:]) != sso06PinnedArchiveSHA256 {
		t.Fatal("OIDC archive does not match the reviewed compressed archive pin")
	}
	t.Run("handoff", func(t *testing.T) {
		t.Run("exact", func(t *testing.T) {
			pluginDir := t.TempDir()
			service := plugins.NewService(pluginstore.NewFSStore(pluginDir), plugins.NewRegistry(), nil, newTestLogger())
			if err := service.SetPluginsDir(pluginDir); err != nil {
				t.Fatalf("plugin directory: %v", err)
			}
			manager := pluginruntime.NewManager(pluginDir, nil, newTestLogger(), pluginruntime.WithPingInterval(time.Hour))
			service.SetRuntime(manager)
			t.Cleanup(func() {
				_ = service.Close()
				manager.StopAll()
			})
			installs := 0
			installer := func(reader io.Reader) error {
				installs++
				delivered, err := io.ReadAll(reader)
				if err != nil {
					return err
				}
				if !bytes.Equal(delivered, archive) {
					return errors.New("installer received bytes different from the verified buffer")
				}
				_, err = service.Install(t.Context(), bytes.NewReader(delivered))
				return err
			}
			if err := installVerifiedArchiveBuffer(bytes.NewReader(archive), sso06PinnedArchiveBytes, sso06PinnedArchiveSHA256, installer); err != nil {
				t.Fatalf("install exact verified buffer: %v", err)
			}
			if installs != 1 {
				t.Fatalf("exact archive installer calls = %d, want one", installs)
			}
			installed, err := service.Get(sso06PluginID)
			if err != nil || installed.Version != "0.1.0" {
				t.Fatalf("installed exact archive = %+v err=%v", installed, err)
			}
			if installed.InstallPath == "" {
				t.Fatal("installed OIDC package path is empty")
			}
			relativePath, err := filepath.Rel(pluginDir, installed.InstallPath)
			if err != nil || relativePath == ".." || strings.HasPrefix(relativePath, ".."+string(filepath.Separator)) {
				t.Fatalf("installed OIDC path %q escaped plugin root %q: %v", installed.InstallPath, pluginDir, err)
			}
			installedDigest, err := pkgtar.DigestTree(installed.InstallPath)
			if err != nil || installedDigest != sso06PinnedPackageTreeDigest {
				t.Fatalf("installed OIDC package tree = %q err=%v, want %q", installedDigest, err, sso06PinnedPackageTreeDigest)
			}
			loaded, ok := manager.LoadedIdentity(sso06PluginID)
			if !ok || loaded.Generation == 0 || loaded.PackageDigest != sso06PinnedPackageTreeDigest {
				t.Fatalf("loaded OIDC identity = %+v available=%v", loaded, ok)
			}
			liveDigest, err := service.SSOV2PackageDigest(sso06PluginID)
			if err != nil || liveDigest != sso06PinnedPackageTreeDigest {
				t.Fatalf("live OIDC package digest = %q err=%v", liveDigest, err)
			}
			if err := service.Disable(sso06PluginID); err != nil {
				t.Fatalf("disable OIDC package before restart: %v", err)
			}
			if _, ok := manager.LoadedIdentity(sso06PluginID); ok {
				t.Fatal("disabled OIDC package retained a loaded identity")
			}
			if err := service.Enable(sso06PluginID); err != nil {
				t.Fatalf("restart OIDC package: %v", err)
			}
			restarted, ok := manager.LoadedIdentity(sso06PluginID)
			if !ok || restarted.Generation <= loaded.Generation || restarted.PackageDigest != sso06PinnedPackageTreeDigest {
				t.Fatalf("restarted OIDC identity = %+v available=%v, first generation=%d", restarted, ok, loaded.Generation)
			}
			liveDigest, err = service.SSOV2PackageDigest(sso06PluginID)
			if err != nil || liveDigest != sso06PinnedPackageTreeDigest {
				t.Fatalf("restarted live OIDC package digest = %q err=%v", liveDigest, err)
			}
			installedAfterRestart, err := service.Get(sso06PluginID)
			if err != nil || installedAfterRestart.InstallPath != installed.InstallPath {
				t.Fatalf("OIDC install path after restart = %+v err=%v", installedAfterRestart, err)
			}
			installedDigest, err = pkgtar.DigestTree(installedAfterRestart.InstallPath)
			if err != nil || installedDigest != sso06PinnedPackageTreeDigest {
				t.Fatalf("restarted installed OIDC package tree = %q err=%v", installedDigest, err)
			}
		})

		invalid := []struct {
			name string
			data []byte
		}{
			{name: "truncated", data: archive[:len(archive)-1]},
			{name: "appended", data: append(append([]byte(nil), archive...), 0)},
			{name: "trailer-changed", data: append(append([]byte(nil), archive[:len(archive)-1]...), archive[len(archive)-1]^1)},
		}
		for _, testCase := range invalid {
			t.Run(testCase.name, func(t *testing.T) {
				installs := 0
				installer := func(io.Reader) error {
					installs++
					return nil
				}
				if err := installVerifiedArchiveBuffer(bytes.NewReader(testCase.data), sso06PinnedArchiveBytes, sso06PinnedArchiveSHA256, installer); err == nil {
					t.Fatal("mutated archive accepted")
				}
				if installs != 0 {
					t.Fatalf("invalid archive reached installer: calls=%d, want zero", installs)
				}
			})
		}
	})
	t.Run("stamped", func(t *testing.T) { testSSOOIDC06Stamped(t, archive) })
	t.Run("unstamped", func(t *testing.T) { testSSOOIDC06Unstamped(t, archive) })
	t.Run("inactive", func(t *testing.T) { testSSOOIDC06Inactive(t, archive) })
	t.Run("settings", func(t *testing.T) { testSSOOIDC06Settings(t, archive) })
}
