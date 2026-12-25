package backendapp

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"testing"

	"github.com/kandev/kandev/internal/plugins"
	pluginstore "github.com/kandev/kandev/internal/plugins/store"
)

const sso06MaximumArchiveBytes = 50 * 1024 * 1024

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

func TestSSOOIDCArchiveInstallBuffer(t *testing.T) {
	archive := sso06Package(t).Bytes()
	digest := sha256.Sum256(archive)
	expectedSHA256 := hex.EncodeToString(digest[:])
	service := plugins.NewService(pluginstore.NewFSStore(t.TempDir()), plugins.NewRegistry(), nil, newTestLogger())
	if err := service.SetPluginsDir(t.TempDir()); err != nil {
		t.Fatalf("plugin directory: %v", err)
	}
	t.Cleanup(func() { _ = service.Close() })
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
	if err := installVerifiedArchiveBuffer(bytes.NewReader(archive), int64(len(archive)), expectedSHA256, installer); err != nil {
		t.Fatalf("install exact verified buffer: %v", err)
	}
	if installs != 1 {
		t.Fatalf("exact archive installer calls = %d, want one", installs)
	}
	installed, err := service.Get(sso06PluginID)
	if err != nil || installed.Version != "0.1.0" {
		t.Fatalf("installed exact archive = %+v err=%v", installed, err)
	}

	invalid := map[string][]byte{
		"truncated":       archive[:len(archive)-1],
		"appended":        append(append([]byte(nil), archive...), 0),
		"trailer-changed": append(append([]byte(nil), archive[:len(archive)-1]...), archive[len(archive)-1]^1),
	}
	for name, data := range invalid {
		t.Run(name, func(t *testing.T) {
			if err := installVerifiedArchiveBuffer(bytes.NewReader(data), int64(len(archive)), expectedSHA256, installer); err == nil {
				t.Fatal("mutated archive accepted")
			}
			if installs != 1 {
				t.Fatalf("invalid archive reached installer: calls=%d, want one total call", installs)
			}
		})
	}
}
