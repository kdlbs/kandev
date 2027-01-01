package process

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/kandev/kandev/internal/agentctl/server/config"
	storageworkspaces "github.com/kandev/kandev/internal/system/storage/workspaces"
)

func newRichOutputTestManager(t *testing.T, workDir string) *Manager {
	t.Helper()
	mgr := NewManager(&config.InstanceConfig{WorkDir: workDir}, newTestLogger(t))
	t.Cleanup(func() {
		if mgr.workspaceTracker != nil {
			mgr.workspaceTracker.Stop()
		}
		for _, tracker := range mgr.repoTrackers {
			tracker.Stop()
		}
	})
	return mgr
}

func writeRichOutputTestFile(t *testing.T, root, relative string) {
	t.Helper()
	fullPath := filepath.Join(root, relative)
	if err := os.MkdirAll(filepath.Dir(fullPath), 0o755); err != nil {
		t.Fatalf("create parent for %s: %v", relative, err)
	}
	if err := os.WriteFile(fullPath, []byte("rich output"), 0o644); err != nil {
		t.Fatalf("write %s: %v", relative, err)
	}
}

func TestRichOutputFileStatusSingleRepository(t *testing.T) {
	repoDir, cleanup := setupTestRepo(t)
	t.Cleanup(cleanup)
	writeRichOutputTestFile(t, repoDir, "reports/build.json")
	if err := os.MkdirAll(filepath.Join(repoDir, "reports", "folder"), 0o755); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "outside.txt")
	if err := os.WriteFile(outside, []byte("outside"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(repoDir, "escape.txt")); err != nil {
		t.Fatal(err)
	}

	mgr := newRichOutputTestManager(t, repoDir)
	tests := []struct {
		name       string
		repo       string
		path       string
		wantExists bool
		wantKnown  bool
	}{
		{name: "existing file", path: "reports/build.json", wantExists: true, wantKnown: true},
		{name: "missing file", path: "reports/missing.json", wantExists: false, wantKnown: true},
		{name: "unknown repo", repo: "not-a-repo", path: "reports/build.json", wantExists: false, wantKnown: true},
		{name: "readable subdirectory as repo", repo: "reports", path: "build.json", wantExists: true, wantKnown: true},
		{name: "directory is unreadable", path: "reports/folder", wantExists: false, wantKnown: false},
		{name: "symlink outside workspace", path: "escape.txt", wantExists: false, wantKnown: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			exists, known := mgr.RichOutputFileStatus(tt.repo, tt.path)
			if exists != tt.wantExists || known != tt.wantKnown {
				t.Fatalf("RichOutputFileStatus(%q, %q) = (%v, %v), want (%v, %v)",
					tt.repo, tt.path, exists, known, tt.wantExists, tt.wantKnown)
			}
		})
	}
	if len(mgr.RepoSubpaths()) != 0 {
		t.Fatalf("single-repository workspace repo subpaths = %v, want empty", mgr.RepoSubpaths())
	}
}

func TestRichOutputFileStatusSeveralRepositories(t *testing.T) {
	taskRoot := t.TempDir()
	for _, name := range []string{"kandev", "other-repo"} {
		repoDir, cleanup := setupTestRepo(t)
		t.Cleanup(cleanup)
		if err := os.Rename(repoDir, filepath.Join(taskRoot, name)); err != nil {
			t.Fatalf("place %s: %v", name, err)
		}
	}
	writeRichOutputTestFile(t, taskRoot, filepath.Join("kandev", "reports", "build.json"))
	if err := os.MkdirAll(filepath.Join(taskRoot, "kandev", "reports", "folder"), 0o755); err != nil {
		t.Fatal(err)
	}

	mgr := newRichOutputTestManager(t, taskRoot)
	tests := []struct {
		name       string
		repo       string
		path       string
		wantExists bool
		wantKnown  bool
	}{
		{name: "file in selected repo", repo: "kandev", path: "reports/build.json", wantExists: true, wantKnown: true},
		{name: "missing file in selected repo", repo: "kandev", path: "reports/missing.json", wantExists: false, wantKnown: true},
		{name: "file missing from other repo", repo: "other-repo", path: "reports/build.json", wantExists: false, wantKnown: true},
		{name: "path without repo", path: "reports/build.json", wantExists: false, wantKnown: true},
		{name: "unknown repository", repo: "unknown", path: "reports/build.json", wantExists: false, wantKnown: true},
		{name: "equivalent repository spelling", repo: "./kandev", path: "reports/build.json", wantExists: true, wantKnown: true},
		{name: "directory is unreadable", repo: "kandev", path: "reports/folder", wantExists: false, wantKnown: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			exists, known := mgr.RichOutputFileStatus(tt.repo, tt.path)
			if exists != tt.wantExists || known != tt.wantKnown {
				t.Fatalf("RichOutputFileStatus(%q, %q) = (%v, %v), want (%v, %v)",
					tt.repo, tt.path, exists, known, tt.wantExists, tt.wantKnown)
			}
		})
	}
}

func TestRichOutputFileStatusListedRepositoryGoneIsUnknown(t *testing.T) {
	taskRoot := t.TempDir()
	for _, name := range []string{"kandev", "other-repo"} {
		repoDir, cleanup := setupTestRepo(t)
		t.Cleanup(cleanup)
		if err := os.Rename(repoDir, filepath.Join(taskRoot, name)); err != nil {
			t.Fatalf("place %s: %v", name, err)
		}
	}
	mgr := newRichOutputTestManager(t, taskRoot)
	mgr.RepoSubpaths()
	if err := os.RemoveAll(filepath.Join(taskRoot, "kandev")); err != nil {
		t.Fatal(err)
	}

	for _, repo := range []string{"kandev", "./kandev", " kandev/ "} {
		if exists, known := mgr.RichOutputFileStatus(repo, "reports/build.json"); exists {
			t.Fatalf("RichOutputFileStatus(%q) reported an existing file (known=%v)", repo, known)
		} else if repo != "kandev" {
			_, plain := mgr.RichOutputFileStatus("kandev", "reports/build.json")
			if known != plain {
				t.Fatalf("RichOutputFileStatus(%q) known=%v, plain spelling known=%v", repo, known, plain)
			}
		}
	}
}

func TestRichOutputFileStatusReadsTaskArtifactsForSingleRepository(t *testing.T) {
	taskRoot := t.TempDir()
	repo := filepath.Join(taskRoot, "repo")
	if err := os.Mkdir(repo, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := storageworkspaces.WriteOwnershipMarker(taskRoot, storageworkspaces.OwnershipMarker{
		TaskID: "task", TaskDirName: filepath.Base(taskRoot), LayoutVersion: storageworkspaces.LayoutVersionSemantic,
	}); err != nil {
		t.Fatal(err)
	}
	artifacts := filepath.Join(taskRoot, storageworkspaces.TaskArtifactsDirName)
	if err := os.Mkdir(artifacts, 0o700); err != nil {
		t.Fatal(err)
	}
	writeRichOutputTestFile(t, artifacts, "preview.png")
	mgr := newRichOutputTestManager(t, repo)
	if exists, known := mgr.RichOutputFileStatus("", ".kandev-artifacts/preview.png"); !exists || !known {
		t.Fatalf("artifact status = (%v, %v), want (true, true)", exists, known)
	}
	if !mgr.TaskArtifactsAvailable() {
		t.Fatal("task artifacts directory should be available")
	}
}
