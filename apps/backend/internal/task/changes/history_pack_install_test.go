package changes

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// @covers AC-SYSTEM-PAGE-DATABASE-CLEANUP-003.4
func TestInstallPackReinstallsPackMissingBesideIndex(t *testing.T) {
	ctx := context.Background()
	repo := newBackupTestRepo(t, 0)
	head := strings.TrimSpace(runGitTest(t, repo.dir, "rev-parse", "HEAD"))
	objects := strings.Fields(runGitTest(t, repo.dir, "rev-list", "--objects", "--no-object-names", head))
	pack := runGitWithInput(t, repo.dir, strings.Join(objects, "\n")+"\n", "pack-objects", "--stdout", "-q")
	source := filepath.Join(t.TempDir(), "source.pack")
	if err := os.WriteFile(source, pack, 0o600); err != nil {
		t.Fatal(err)
	}
	digest, err := sha256File(source)
	if err != nil {
		t.Fatal(err)
	}
	historyPack := HistoryBackupPack{File: filepath.Base(source), SHA256: digest, Bytes: int64(len(pack))}
	bare := t.TempDir()
	runGitTest(t, bare, "init", "-q", "--bare")
	store := NewGitHistoryStore(t.TempDir(), nil)
	if err := store.installPack(ctx, bare, source, historyPack); err != nil {
		t.Fatal(err)
	}
	// Losing only the pack leaves an index that git ignores, so the objects
	// are unreadable even though the index file still exists.
	if err := os.Remove(filepath.Join(bare, "objects", "pack", "pack-"+digest+".pack")); err != nil {
		t.Fatal(err)
	}
	if err := store.installPack(ctx, bare, source, historyPack); err != nil {
		t.Fatal(err)
	}
	runGitTest(t, bare, "cat-file", "-e", head)
}
