package antigravityruntime

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestResolveAntigravityBundle(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixture uses POSIX executable bits")
	}
	t.Run("manual complete install", func(t *testing.T) {
		dir := t.TempDir()
		server := filepath.Join(dir, "agy_acp_server.par")
		harness := filepath.Join(dir, "localharness_external")
		writeExecutable(t, server, "server")
		writeExecutable(t, harness, "harness")
		bundle, err := Resolve(context.Background(), ResolveOptions{
			GOOS:    "linux",
			GOARCH:  "amd64",
			HomeDir: t.TempDir(),
			LookPath: func(string) (string, error) {
				return server, nil
			},
		})
		if err != nil {
			t.Fatalf("Resolve: %v", err)
		}
		if bundle.Managed || bundle.ServerPath != server || bundle.HarnessPath != harness {
			t.Fatalf("bundle = %+v", bundle)
		}
	})

	t.Run("invalid managed destination fails closed", func(t *testing.T) {
		home := t.TempDir()
		artifact, err := ArtifactFor("linux", "amd64")
		if err != nil {
			t.Fatal(err)
		}
		dest := ManagedDestination(home, artifact)
		if err := os.MkdirAll(dest, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dest, ManifestName), []byte("{bad"), 0o644); err != nil {
			t.Fatal(err)
		}
		_, err = Resolve(context.Background(), ResolveOptions{
			GOOS: "linux", GOARCH: "amd64", HomeDir: home,
			LookPath: func(string) (string, error) { return "", errors.New("must not fall back") },
		})
		if !errors.Is(err, ErrInvalidManagedBundle) {
			t.Fatalf("error = %v, want ErrInvalidManagedBundle", err)
		}
	})

	t.Run("invalid harness override is actionable", func(t *testing.T) {
		dir := t.TempDir()
		server := filepath.Join(dir, "agy_acp_server.par")
		writeExecutable(t, server, "server")
		_, err := Resolve(context.Background(), ResolveOptions{
			GOOS: "linux", GOARCH: "amd64", HomeDir: t.TempDir(),
			Env:      map[string]string{"ANTIGRAVITY_HARNESS_PATH": filepath.Join(dir, "missing")},
			LookPath: func(string) (string, error) { return server, nil },
		})
		if !errors.Is(err, ErrInvalidHarnessOverride) {
			t.Fatalf("error = %v, want ErrInvalidHarnessOverride", err)
		}
	})

	t.Run("no runtime is unavailable", func(t *testing.T) {
		_, err := Resolve(context.Background(), ResolveOptions{
			GOOS: "linux", GOARCH: "amd64", HomeDir: t.TempDir(),
			LookPath: func(string) (string, error) { return "", errors.New("missing") },
		})
		if !errors.Is(err, ErrUnavailable) {
			t.Fatalf("error = %v, want ErrUnavailable", err)
		}
	})
}

func writeExecutable(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestManifestJSON(t *testing.T) {
	raw, err := json.Marshal(Manifest{Version: Version})
	if err != nil || len(raw) == 0 {
		t.Fatalf("marshal manifest: %v", err)
	}
}
