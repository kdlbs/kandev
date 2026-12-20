package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunDeployAcceptsSkipDescription(t *testing.T) {
	t.Setenv("SPRITES_API_TOKEN", "")
	t.Setenv("GH_TOKEN", "")
	t.Setenv("GITHUB_REPOSITORY", "owner/repo")

	oldStderr := os.Stderr
	readPipe, writePipe, err := os.Pipe()
	if err != nil {
		t.Fatalf("create stderr pipe: %v", err)
	}
	os.Stderr = writePipe
	t.Cleanup(func() {
		os.Stderr = oldStderr
		_ = readPipe.Close()
		_ = writePipe.Close()
	})

	code := runDeploy(context.Background(), []string{
		"--pr", "123",
		"--repo", "owner/repo",
		"--skip-description",
	})
	if err := writePipe.Close(); err != nil {
		t.Fatalf("close stderr pipe: %v", err)
	}
	output, err := io.ReadAll(readPipe)
	if err != nil {
		t.Fatalf("read stderr: %v", err)
	}

	if code != 2 {
		t.Fatalf("runDeploy exit code = %d, want missing token validation (2)", code)
	}
	if strings.Contains(string(output), "flag provided but not defined") {
		t.Fatalf("skip-description was rejected as an unknown flag: %s", output)
	}
	if !strings.Contains(string(output), "SPRITES_API_TOKEN is required") {
		t.Fatalf("runDeploy output = %q, want missing token validation", output)
	}
}
func TestRunDeployRejectsMissingExplicitArtifactBeforeCredentials(t *testing.T) {
	t.Setenv("SPRITES_API_TOKEN", "")
	t.Setenv("GH_TOKEN", "")

	artifact := filepath.Join(t.TempDir(), "missing.tar.gz")
	stderr, restoreStderr := capturePreviewStderr(t)

	code := runDeploy(context.Background(), []string{
		"--pr", "3456",
		"--repo", "kdlbs/kandev",
		"--artifact", artifact,
		"--skip-description",
	})
	restoreStderr()

	if code != 2 {
		t.Fatalf("runDeploy() = %d, want 2", code)
	}
	if !strings.Contains(stderr.String(), "prebuilt artifact") {
		t.Fatalf("stderr = %q, want a prebuilt artifact error", stderr.String())
	}
}

func TestDeployArtifactsDoesNotBuildExistingArtifact(t *testing.T) {
	artifact := filepath.Join(t.TempDir(), "preview.tar.gz")
	if err := os.WriteFile(artifact, []byte("bundle"), 0o600); err != nil {
		t.Fatal(err)
	}

	built := false
	deployed := false
	got, err := deployArtifactsWithHooks(
		context.Background(), artifact, "test-token", "kandev-pr-3456", 3000, true, false,
		func(context.Context, string, string, bool, bool) error {
			built = true
			return nil
		},
		func(_ context.Context, tarPath, _, _ string, _ int) (string, error) {
			deployed = true
			if tarPath != artifact {
				t.Fatalf("deployed artifact = %q, want %q", tarPath, artifact)
			}
			return "https://preview.example", nil
		},
	)
	if err != nil {
		t.Fatalf("deployArtifactsWithHooks() error = %v", err)
	}
	if got != "https://preview.example" {
		t.Fatalf("deployArtifactsWithHooks() = %q, want preview URL", got)
	}
	if built {
		t.Fatal("deployArtifactsWithHooks() built an existing artifact")
	}
	if !deployed {
		t.Fatal("deployArtifactsWithHooks() did not deploy the existing artifact")
	}
}

func TestDeployArtifactsBuildsWhenArtifactIsNotProvided(t *testing.T) {
	artifact := filepath.Join(t.TempDir(), "preview.tar.gz")

	built := false
	got, err := deployArtifactsWithHooks(
		context.Background(), artifact, "test-token", "kandev-pr-3456", 3000, true, true,
		func(_ context.Context, _, tarPath string, _, _ bool) error {
			built = true
			return os.WriteFile(tarPath, []byte("bundle"), 0o600)
		},
		func(_ context.Context, tarPath, _, _ string, _ int) (string, error) {
			if tarPath != artifact {
				t.Fatalf("deployed artifact = %q, want %q", tarPath, artifact)
			}
			return "https://preview.example", nil
		},
	)
	if err != nil {
		t.Fatalf("deployArtifactsWithHooks() error = %v", err)
	}
	if got != "https://preview.example" {
		t.Fatalf("deployArtifactsWithHooks() = %q, want preview URL", got)
	}
	if !built {
		t.Fatal("deployArtifactsWithHooks() did not build the missing artifact")
	}
}

func TestDeployArtifactsRejectsMissingArtifactWhenBuildDisabled(t *testing.T) {
	artifact := filepath.Join(t.TempDir(), "preview.tar.gz")
	built := false
	deployed := false

	_, err := deployArtifactsWithHooks(
		context.Background(), artifact, "test-token", "kandev-pr-3456", 3000, true, false,
		func(context.Context, string, string, bool, bool) error {
			built = true
			return nil
		},
		func(context.Context, string, string, string, int) (string, error) {
			deployed = true
			return "", nil
		},
	)
	if err == nil || !strings.Contains(err.Error(), "prebuilt artifact") {
		t.Fatalf("deployArtifactsWithHooks() error = %v, want missing prebuilt artifact error", err)
	}
	if built {
		t.Fatal("deployArtifactsWithHooks() built an artifact when build was disabled")
	}
	if deployed {
		t.Fatal("deployArtifactsWithHooks() deployed a missing artifact")
	}
}

func TestPreviewSpriteDeploymentCleanupWarningKeepsReadyURL(t *testing.T) {
	const previewURL = "https://preview.example"
	cleanupErr := errors.New("control plane unavailable")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var warning bytes.Buffer
	var cleanupCtxErr error
	got, err := finishPreviewDeploymentCleanup(ctx, previewURL, nil, func(cleanupCtx context.Context) error {
		cleanupCtxErr = cleanupCtx.Err()
		if _, ok := cleanupCtx.Deadline(); !ok {
			t.Error("cleanup context has no deadline")
		}
		return cleanupErr
	}, &warning)
	if err != nil {
		t.Fatalf("finishPreviewDeploymentCleanup() error = %v, want warning only", err)
	}
	if cleanupCtxErr != nil {
		t.Fatalf("cleanup context err = %v, want independent context", cleanupCtxErr)
	}
	if got != previewURL {
		t.Fatalf("finishPreviewDeploymentCleanup() URL = %q, want %q", got, previewURL)
	}
	if !strings.Contains(warning.String(), "warning: clean staged preview bundle: control plane unavailable") {
		t.Fatalf("cleanup warning = %q, want cleanup failure warning", warning.String())
	}
}

func TestPreviewSpriteDeploymentCleanupFailureJoinsDeploymentError(t *testing.T) {
	deployErr := errors.New("extract bundle: permission denied")
	cleanupErr := errors.New("control plane unavailable")
	var warning bytes.Buffer
	got, err := finishPreviewDeploymentCleanup(context.Background(), "", deployErr, func(context.Context) error {
		return cleanupErr
	}, &warning)
	if got != "" {
		t.Fatalf("finishPreviewDeploymentCleanup() URL = %q, want empty on deployment failure", got)
	}
	if !errors.Is(err, deployErr) || !errors.Is(err, cleanupErr) {
		t.Fatalf("finishPreviewDeploymentCleanup() error = %v, want deployment and cleanup errors", err)
	}
	if warning.Len() != 0 {
		t.Fatalf("cleanup warning = %q, want no warning when deployment failed", warning.String())
	}
}

func TestCompletePreviewDeploymentWithholdsURLOnReadinessFailure(t *testing.T) {
	readyErr := errors.New("entry module: status 403")
	got, err := completePreviewDeployment(context.Background(), "https://preview.example", func(context.Context, string) error {
		return readyErr
	})
	if !errors.Is(err, readyErr) {
		t.Fatalf("completePreviewDeployment() error = %v, want readiness failure", err)
	}
	if got != "" {
		t.Fatalf("completePreviewDeployment() URL = %q, want empty on failure", got)
	}
}

func TestCompletePreviewDeploymentReturnsURLOnReadinessSuccess(t *testing.T) {
	const previewURL = "https://preview.example"
	checked := ""
	got, err := completePreviewDeployment(context.Background(), previewURL, func(_ context.Context, url string) error {
		checked = url
		return nil
	})
	if err != nil {
		t.Fatalf("completePreviewDeployment() error = %v", err)
	}
	if got != previewURL {
		t.Fatalf("completePreviewDeployment() URL = %q, want %q", got, previewURL)
	}
	if checked != previewURL {
		t.Fatalf("readiness checked %q, want %q", checked, previewURL)
	}
}

func capturePreviewStderr(t *testing.T) (*bytes.Buffer, func()) {
	t.Helper()

	oldStderr := os.Stderr
	readEnd, writeEnd, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe() error = %v", err)
	}
	os.Stderr = writeEnd

	var output bytes.Buffer
	copyDone := make(chan struct{})
	go func() {
		_, _ = io.Copy(&output, readEnd)
		close(copyDone)
	}()

	restore := func() {
		_ = writeEnd.Close()
		<-copyDone
		_ = readEnd.Close()
		os.Stderr = oldStderr
	}
	t.Cleanup(restore)

	return &output, restore
}
