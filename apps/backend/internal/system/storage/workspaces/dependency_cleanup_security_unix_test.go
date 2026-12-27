//go:build !windows

package workspaces

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// @covers AC-TASKS-DIRTY-WORKTREE-ARCHIVE-004.7
func TestRemoveDependencyDirectoryDoesNotFollowWorkspaceReplacement(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "workspace")
	external := filepath.Join(parent, "external")
	if err := os.MkdirAll(filepath.Join(root, "node_modules"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(external, "node_modules"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "node_modules", "owned.txt"), []byte("owned"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(external, "node_modules", "external.txt"), []byte("external"), 0o600); err != nil {
		t.Fatal(err)
	}

	originalRoot := root + ".original"
	err := removeDependencyDirectoryWithHook(
		context.Background(), root, filepath.Join(root, "node_modules"),
		func() {
			if err := os.Rename(root, originalRoot); err != nil {
				t.Fatalf("rename workspace: %v", err)
			}
			if err := os.Symlink(external, root); err != nil {
				t.Fatalf("replace workspace with symlink: %v", err)
			}
		},
	)
	if err != nil {
		t.Fatalf("removeDependencyDirectory: %v", err)
	}
	if _, err := os.Stat(filepath.Join(external, "node_modules", "external.txt")); err != nil {
		t.Fatalf("external payload changed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(originalRoot, "node_modules")); !os.IsNotExist(err) {
		t.Fatalf("original dependency directory still exists: %v", err)
	}
}

func TestRemoveQuarantinedTreeRejectsReplacementSymlink(t *testing.T) {
	for _, replaced := range []string{"home", filepath.Join("home", "trash", "tasks")} {
		t.Run(replaced, func(t *testing.T) {
			base := resolvedTempDir(t)
			anchor := filepath.Join(base, "home")
			trashRoot := filepath.Join(anchor, "trash", "tasks")
			target := filepath.Join(trashRoot, "entry")
			if err := os.MkdirAll(target, 0o755); err != nil {
				t.Fatal(err)
			}
			replacedPath := filepath.Join(base, replaced)
			relative, err := filepath.Rel(replacedPath, target)
			if err != nil {
				t.Fatal(err)
			}
			outside := filepath.Join(base, "outside")
			outsideEntry := filepath.Join(outside, relative)
			if err := os.MkdirAll(outsideEntry, 0o755); err != nil {
				t.Fatal(err)
			}
			marker := filepath.Join(outsideEntry, "marker.txt")
			if err := os.WriteFile(marker, []byte("outside"), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(replacedPath, replacedPath+".original"); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(outside, replacedPath); err != nil {
				t.Fatal(err)
			}

			if err := removeQuarantinedTree(context.Background(), anchor, trashRoot, target); err == nil {
				t.Error("quarantine removal accepted a replacement symlink")
			}
			contents, err := os.ReadFile(marker)
			if err != nil || string(contents) != "outside" {
				t.Fatalf("outside marker = %q, err = %v", contents, err)
			}
		})
	}
}
