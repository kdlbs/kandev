package pkgtar

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDigestTreeTracksLoadedBytes(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "server"), 0o755); err != nil {
		t.Fatal(err)
	}
	first := filepath.Join(root, "server", "plugin")
	if err := os.WriteFile(first, []byte("first-bytes"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "manifest.yaml"), []byte("id: fixture\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	before, err := DigestTree(root)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(before, "sha256:") || len(before) != len("sha256:")+64 {
		t.Fatalf("DigestTree() = %q, want sha256 hex", before)
	}
	again, err := DigestTree(root)
	if err != nil || again != before {
		t.Fatalf("DigestTree() repeat = %q, %v; want %q", again, err, before)
	}
	if err := os.WriteFile(first, []byte("replacement-bytes"), 0o755); err != nil {
		t.Fatal(err)
	}
	changed, err := DigestTree(root)
	if err != nil {
		t.Fatal(err)
	}
	if changed == before {
		t.Fatal("DigestTree() did not change after replacing loaded bytes")
	}
	moved := filepath.Join(root, "server", "renamed-plugin")
	if err := os.Rename(first, moved); err != nil {
		t.Fatal(err)
	}
	renamed, err := DigestTree(root)
	if err != nil {
		t.Fatal(err)
	}
	if renamed == changed {
		t.Fatal("DigestTree() did not change after moving bytes to a different package path")
	}
	if err := os.Symlink(moved, filepath.Join(root, "server", "link")); err != nil {
		t.Fatal(err)
	}
	if _, err := DigestTree(root); err == nil {
		t.Fatal("DigestTree() accepted a symlink entry")
	}
	if _, err := DigestTree(""); err == nil {
		t.Fatal("DigestTree() accepted an empty path")
	}
}
