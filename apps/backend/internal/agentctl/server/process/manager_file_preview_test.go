package process

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/kandev/kandev/internal/agentctl/server/config"
	"github.com/kandev/kandev/internal/agentctl/types"
	"github.com/kandev/kandev/internal/common/logger"
	storageworkspaces "github.com/kandev/kandev/internal/system/storage/workspaces"
)

func TestFilePreviewManagerReadAndProtectedFiles(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"model.stl", "private.stl"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(name), 0600); err != nil {
			t.Fatal(err)
		}
	}
	m := NewManager(&config.InstanceConfig{WorkDir: dir}, logger.Default())
	t.Cleanup(func() { _ = m.StopForTeardown(t.Context()) })
	info, err := m.PrepareFilePreview(t.Context(), "model.stl", "")
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := m.CopyFilePreview(t.Context(), info.Token, &out); err != nil {
		t.Fatal(err)
	}
	if out.String() != "model.stl" {
		t.Fatal("wrong selected bytes")
	}
	tracker := m.GetWorkspaceTracker()
	tracker.SetRecoveryArtifactExclusions([]string{filepath.Join(dir, "private.stl")})
	if _, err := m.PrepareFilePreview(t.Context(), "private.stl", ""); err == nil {
		t.Fatal("protected file admitted")
	}
	info, err = m.PrepareFilePreview(t.Context(), "model.stl", "")
	if err != nil {
		t.Fatal(err)
	}
	tracker.SetRecoveryArtifactExclusions([]string{filepath.Join(dir, "model.stl"), filepath.Join(dir, "private.stl")})
	out.Reset()
	if err := m.CopyFilePreview(t.Context(), info.Token, &out); err == nil || out.Len() != 0 {
		t.Fatal("exclusions bypassed after preparation")
	}
}

func TestFilePreviewIgnoresMissingUnrelatedExclusions(t *testing.T) {
	dir := t.TempDir()
	model := filepath.Join(dir, "model.stl")
	if err := os.WriteFile(model, []byte("model"), 0600); err != nil {
		t.Fatal(err)
	}
	m := NewManager(&config.InstanceConfig{WorkDir: dir}, logger.Default())
	t.Cleanup(func() { _ = m.StopForTeardown(t.Context()) })
	m.GetWorkspaceTracker().SetRecoveryArtifactExclusions([]string{filepath.Join(dir, "deleted", "recovery.stl")})
	info, err := m.PrepareFilePreview(t.Context(), "model.stl", "")
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := m.CopyFilePreview(t.Context(), info.Token, &out); err != nil {
		t.Fatal(err)
	}
	if out.String() != "model" {
		t.Fatal("wrong selected bytes")
	}
}

func TestFilePreviewStillRejectsExcludedSymlinkTarget(t *testing.T) {
	dir := t.TempDir()
	private := filepath.Join(t.TempDir(), "private.stl")
	if err := os.WriteFile(private, []byte("private"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(private, filepath.Join(dir, "recovery.stl")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	m := NewManager(&config.InstanceConfig{WorkDir: dir}, logger.Default())
	t.Cleanup(func() { _ = m.StopForTeardown(t.Context()) })
	info, err := m.PrepareFilePreview(t.Context(), private, "")
	if err != nil {
		t.Fatal(err)
	}
	m.CancelFilePreview(info.Token)
	m.GetWorkspaceTracker().SetRecoveryArtifactExclusions([]string{
		filepath.Join(dir, "deleted.stl"),
		filepath.Join(dir, "recovery.stl"),
	})
	if _, err := m.PrepareFilePreview(t.Context(), private, ""); err == nil {
		t.Fatal("excluded symlink target admitted")
	}
}

func TestFilePreviewReadsMarkedTaskArtifacts(t *testing.T) {
	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	if err := os.Mkdir(repo, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := storageworkspaces.WriteOwnershipMarker(root, storageworkspaces.OwnershipMarker{
		TaskID: "task", TaskDirName: filepath.Base(root), LayoutVersion: storageworkspaces.LayoutVersionSemantic,
	}); err != nil {
		t.Fatal(err)
	}
	artifacts := filepath.Join(root, storageworkspaces.TaskArtifactsDirName)
	if err := os.Mkdir(artifacts, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(artifacts, "image.png"), []byte("artifact"), 0o600); err != nil {
		t.Fatal(err)
	}
	m := NewManager(&config.InstanceConfig{WorkDir: repo}, logger.Default())
	t.Cleanup(func() { _ = m.StopForTeardown(t.Context()) })
	info, err := m.PrepareFilePreview(t.Context(), ".kandev-artifacts/image.png", "")
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := m.CopyFilePreview(t.Context(), info.Token, &out); err != nil {
		t.Fatal(err)
	}
	if out.String() != "artifact" {
		t.Fatalf("preview = %q, want artifact", out.String())
	}
}

func TestFilePreviewPrefersWorkspaceFileWithArtifactPath(t *testing.T) {
	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	if err := os.Mkdir(repo, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := storageworkspaces.WriteOwnershipMarker(root, storageworkspaces.OwnershipMarker{
		TaskID: "task", TaskDirName: filepath.Base(root), LayoutVersion: storageworkspaces.LayoutVersionSemantic,
	}); err != nil {
		t.Fatal(err)
	}
	artifacts := filepath.Join(root, storageworkspaces.TaskArtifactsDirName)
	if err := os.Mkdir(artifacts, 0o700); err != nil {
		t.Fatal(err)
	}
	workspaceArtifactPath := filepath.Join(repo, storageworkspaces.TaskArtifactsDirName, "image.png")
	if err := os.MkdirAll(filepath.Dir(workspaceArtifactPath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(workspaceArtifactPath, []byte("workspace"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(artifacts, "image.png"), []byte("artifact"), 0o600); err != nil {
		t.Fatal(err)
	}
	m := NewManager(&config.InstanceConfig{WorkDir: repo}, logger.Default())
	t.Cleanup(func() { _ = m.StopForTeardown(t.Context()) })
	info, err := m.PrepareFilePreview(t.Context(), ".kandev-artifacts/image.png", "")
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := m.CopyFilePreview(t.Context(), info.Token, &out); err != nil {
		t.Fatal(err)
	}
	if out.String() != "workspace" {
		t.Fatalf("preview = %q, want workspace", out.String())
	}
}

func TestFilePreviewDoesNotFallBackWhenWorkspaceFileIsTooLarge(t *testing.T) {
	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	if err := os.Mkdir(repo, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := storageworkspaces.WriteOwnershipMarker(root, storageworkspaces.OwnershipMarker{
		TaskID: "task", TaskDirName: filepath.Base(root), LayoutVersion: storageworkspaces.LayoutVersionSemantic,
	}); err != nil {
		t.Fatal(err)
	}
	artifacts := filepath.Join(root, storageworkspaces.TaskArtifactsDirName)
	if err := os.Mkdir(artifacts, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(artifacts, "image.png"), []byte("artifact"), 0o600); err != nil {
		t.Fatal(err)
	}
	workspaceArtifactPath := filepath.Join(repo, storageworkspaces.TaskArtifactsDirName, "image.png")
	if err := os.MkdirAll(filepath.Dir(workspaceArtifactPath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(workspaceArtifactPath, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(workspaceArtifactPath, types.PreviewLimit("")+1); err != nil {
		t.Fatal(err)
	}

	m := NewManager(&config.InstanceConfig{WorkDir: repo}, logger.Default())
	t.Cleanup(func() { _ = m.StopForTeardown(t.Context()) })
	if _, err := m.PrepareFilePreview(t.Context(), ".kandev-artifacts/image.png", ""); !errors.Is(err, types.ErrFilePreviewLimit) {
		t.Fatalf("PrepareFilePreview error = %v, want file preview limit exceeded", err)
	}
}

func TestFilePreviewDoesNotFallBackThroughWorkspaceArtifactSymlink(t *testing.T) {
	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	if err := os.Mkdir(repo, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := storageworkspaces.WriteOwnershipMarker(root, storageworkspaces.OwnershipMarker{
		TaskID: "task", TaskDirName: filepath.Base(root), LayoutVersion: storageworkspaces.LayoutVersionSemantic,
	}); err != nil {
		t.Fatal(err)
	}
	artifacts := filepath.Join(root, storageworkspaces.TaskArtifactsDirName)
	if err := os.Mkdir(artifacts, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(artifacts, "image.png"), []byte("artifact"), 0o600); err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(repo, storageworkspaces.TaskArtifactsDirName)); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}

	m := NewManager(&config.InstanceConfig{WorkDir: repo}, logger.Default())
	t.Cleanup(func() { _ = m.StopForTeardown(t.Context()) })
	if _, err := m.PrepareFilePreview(t.Context(), ".kandev-artifacts/image.png", ""); !errors.Is(err, errFilePreviewUnavailable) {
		t.Fatalf("PrepareFilePreview error = %v, want unavailable", err)
	}
}
