package backendapp

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const sso06OldHostRevision = "d953df1c5c7d92940f7844a9e22d1cce6dfeb60f"

const sso06OldHostProbeSource = `package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"

	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/plugins"
	"github.com/kandev/kandev/internal/plugins/store"
)

const expectedBytes = int64(30950541)
const expectedSHA = "6f5b27262014c6d271dbec9eb4f67501ead2ea362424acc4e9bdefaa7cda84b1"

func main() {
	version := os.Getenv("OIDC_OLD_HOST_VERSION")
	if version != "v0.109.0" {
		fail("old host version = %q, want v0.109.0", version)
	}
	archivePath := os.Getenv("OIDC_ARCHIVE")
	if archivePath == "" {
		fail("OIDC_ARCHIVE is required")
	}
	archive, err := os.ReadFile(archivePath)
	if err != nil {
		fail("read archive: %v", err)
	}
	if int64(len(archive)) != expectedBytes {
		fail("archive length = %d, want %d", len(archive), expectedBytes)
	}
	digest := sha256.Sum256(archive)
	if hex.EncodeToString(digest[:]) != expectedSHA {
		fail("archive digest does not match the reviewed pin")
	}
	log, err := logger.NewLogger(logger.LoggingConfig{Level: "error", Format: "json"})
	if err != nil {
		fail("create logger: %v", err)
	}
	pluginsDir, err := os.MkdirTemp("", "oidc-old-host-")
	if err != nil {
		fail("create plugin directory: %v", err)
	}
	defer os.RemoveAll(pluginsDir)
	service := plugins.NewService(store.NewFSStore(pluginsDir), plugins.NewRegistry(), nil, log)
	if err := service.SetPluginsDir(pluginsDir); err != nil {
		fail("set plugin directory: %v", err)
	}
	service.SetKandevVersion(version)
	if service.KandevVersion() != version {
		fail("old host did not retain its build version stamp")
	}
	_, err = service.Install(context.Background(), bytes.NewReader(archive))
	if err == nil || !strings.Contains(err.Error(), "0.110.0") {
		fail("old host install error = %v, want the 0.110.0 minimum-version refusal", err)
	}
	if _, getErr := service.Get("kandev-plugin-oidc"); getErr == nil {
		fail("old host retained an OIDC registration after refusal")
	}
	installPath := filepath.Join(pluginsDir, "kandev-plugin-oidc", "0.1.0")
	if _, statErr := os.Stat(installPath); !os.IsNotExist(statErr) {
		fail("old host left extracted package files at %q: %v", installPath, statErr)
	}
	if providers := service.SSOProviders(); len(providers) != 0 {
		fail("old host exposed %d OIDC provider(s) after refusal", len(providers))
	}
	serviceType := reflect.TypeOf(service)
	for _, method := range []string{"StartSSOV2", "FinishSSOV2", "SSOV2PackageDigest"} {
		if _, ok := serviceType.MethodByName(method); ok {
			fail("old host unexpectedly exposes v2 method %s", method)
		}
	}
	fmt.Printf("host_version=%s min_kandev_version=0.110.0 registration=absent v2_methods=absent\n", version)
}

func fail(format string, args ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
	os.Exit(1)
}
`

func verifySSOOIDC06OldHostFloor(t *testing.T, archive []byte) error {
	t.Helper()
	if int64(len(archive)) != sso06PinnedArchiveBytes {
		return fmt.Errorf("verified archive length = %d, want %d", len(archive), sso06PinnedArchiveBytes)
	}
	root, err := sso06RepositoryRoot(t)
	if err != nil {
		return err
	}
	sourceDir, err := os.MkdirTemp("", "oidc-old-host-source-")
	if err != nil {
		return fmt.Errorf("create old host source directory: %w", err)
	}
	t.Cleanup(func() {
		if cleanupErr := os.RemoveAll(sourceDir); cleanupErr != nil {
			t.Errorf("remove old host source directory: %v", cleanupErr)
		}
	})
	if err := extractSSO06OldHostSource(root, sourceDir); err != nil {
		return err
	}
	return runSSO06OldHostProbe(t, sourceDir)
}

func sso06RepositoryRoot(t *testing.T) (string, error) {
	t.Helper()
	workingDir, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("get current directory: %w", err)
	}
	command := exec.Command("git", "-C", workingDir, "rev-parse", "--show-toplevel")
	output, err := command.Output()
	if err != nil {
		return "", fmt.Errorf("locate checkout for pinned old host: %w", err)
	}
	return strings.TrimSpace(string(output)), nil
}

func extractSSO06OldHostSource(root, sourceDir string) error {
	archive := exec.Command("git", "-C", root, "archive", "--format=tar", sso06OldHostRevision, "apps/backend", "pluginsdk")
	archiveOutput, err := archive.StdoutPipe()
	if err != nil {
		return fmt.Errorf("open old host source archive: %w", err)
	}
	extractor := exec.Command("tar", "-xf", "-", "-C", sourceDir)
	extractor.Stdin = archiveOutput
	var extractOutput bytes.Buffer
	extractor.Stdout = &extractOutput
	extractor.Stderr = &extractOutput
	if err := extractor.Start(); err != nil {
		return fmt.Errorf("start old host source extraction: %w", err)
	}
	if err := archive.Start(); err != nil {
		_ = extractor.Process.Kill()
		_ = extractor.Wait()
		return fmt.Errorf("start pinned old host source archive: %w", err)
	}
	archiveErr := archive.Wait()
	extractErr := extractor.Wait()
	if archiveErr != nil {
		return fmt.Errorf("archive pinned old host source: %w", archiveErr)
	}
	if extractErr != nil {
		return fmt.Errorf("extract pinned old host source: %w: %s", extractErr, bytes.TrimSpace(extractOutput.Bytes()))
	}
	return nil
}

func runSSO06OldHostProbe(t *testing.T, sourceDir string) error {
	t.Helper()
	backendDir := filepath.Join(sourceDir, "apps/backend")
	probeDir := filepath.Join(backendDir, "cmd/oidc-old-host-check")
	if err := os.MkdirAll(probeDir, 0o700); err != nil {
		return fmt.Errorf("create old host probe command: %w", err)
	}
	probePath := filepath.Join(probeDir, "main.go")
	if err := os.WriteFile(probePath, []byte(sso06OldHostProbeSource), 0o600); err != nil {
		return fmt.Errorf("write old host probe command: %w", err)
	}
	version, err := buildSSO06OldHostBinary(t, backendDir)
	if err != nil {
		return err
	}
	command := exec.Command("go", "run", "-trimpath", "-tags", "fts5", "./cmd/oidc-old-host-check")
	command.Dir = backendDir
	command.Env = sso06OldHostEnvironment(version)
	output, err := command.CombinedOutput()
	if err != nil {
		return fmt.Errorf("old host package refusal probe failed: %w: %s", err, bytes.TrimSpace(output))
	}
	t.Log(strings.TrimSpace(string(output)))
	return nil
}

func buildSSO06OldHostBinary(t *testing.T, backendDir string) (string, error) {
	t.Helper()
	binaryPath := filepath.Join(filepath.Dir(backendDir), "oidc-old-host")
	command := exec.Command("go", "build", "-trimpath", "-tags", "fts5", "-ldflags",
		"-X main.Version=v0.109.0 -X main.Commit="+sso06OldHostRevision+" -X main.BuildTime=oidc-order-06", "-o", binaryPath, "./cmd/kandev")
	command.Dir = backendDir
	command.Env = sso06OldHostEnvironment("")
	output, err := command.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("build pinned v0.109.0 host: %w: %s", err, bytes.TrimSpace(output))
	}
	versionOutput, err := exec.Command(binaryPath, "--version").CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("read pinned old host version: %w: %s", err, bytes.TrimSpace(versionOutput))
	}
	version := strings.TrimSpace(string(versionOutput))
	if version != "v0.109.0" {
		return "", fmt.Errorf("pinned old host reports version %q, want v0.109.0", version)
	}
	t.Logf("old host binary revision=%s version=%s", sso06OldHostRevision, version)
	return version, nil
}

func sso06OldHostEnvironment(version string) []string {
	environment := append([]string(nil), os.Environ()...)
	environment = append(environment, "GOWORK=off", "GOPROXY=off", "GOSUMDB=off", "GOFLAGS=-trimpath", "GOMAXPROCS=1")
	if version != "" {
		environment = append(environment, "OIDC_OLD_HOST_VERSION="+version)
	}
	if archive := strings.TrimSpace(os.Getenv("OIDC_ARCHIVE")); archive != "" {
		environment = append(environment, "OIDC_ARCHIVE="+archive)
	}
	return environment
}
