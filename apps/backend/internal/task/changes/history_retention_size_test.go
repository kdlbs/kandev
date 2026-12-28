package changes

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/kandev/kandev/internal/task/models"
)

// @covers AC-SYSTEM-PAGE-DATABASE-CLEANUP-003.3
func TestRetentionContentBytesCoversDeltaExpandedObjects(t *testing.T) {
	ctx := context.Background()
	repo := newBackupTestRepo(t, 0)
	// Hash-derived lines resist compression, so the expanded blob stays large in
	// the pack and the size check below is meaningful.
	var content strings.Builder
	for i := 0; i < 40000; i++ {
		sum := sha256.Sum256([]byte(strconv.Itoa(i)))
		fmt.Fprintf(&content, "line %d %s\n", i, hex.EncodeToString(sum[:]))
	}
	writeTurnArchiveFile(t, repo.dir, "big.txt", content.String())
	repo.commit(t)
	// The retained revision holds the first version of big.txt.
	retained := repo.turn(t, "marker.txt")
	// Later revisions are not retained, so git can store the retained blob as a
	// delta against an object the backup does not carry.
	for i := 0; i < 20; i++ {
		fmt.Fprintf(&content, "later edit %d\n", i)
		writeTurnArchiveFile(t, repo.dir, "big.txt", content.String())
		repo.commit(t)
	}
	runGitTest(t, repo.dir, "repack", "-adf", "--depth=50", "--window=50")

	store := NewGitHistoryStore(t.TempDir(), nil)
	service := NewHistoryService(&fakeHistoryRepository{preserved: []*models.TurnRepositoryChangeSet{retained}}, store, nil)
	estimate, err := service.RetentionContentBytes(ctx)
	if err != nil {
		t.Fatal(err)
	}

	objects := strings.Fields(runGitTest(t, repo.dir, "rev-list", "--objects", "--no-object-names",
		retained.StartTreeOID, retained.EndTreeOID))
	objects = append(objects, retained.StartCommitOID, retained.EndCommitOID)
	pack := runGitWithInput(t, repo.dir, strings.Join(objects, "\n")+"\n", "pack-objects", "--stdout", "-q")
	if len(pack) < 1<<20 {
		t.Fatalf("scenario did not expand the retained blob: pack is %d bytes", len(pack))
	}
	if int64(len(pack)) > estimate {
		t.Fatalf("estimate %d bytes is below the %d-byte pack the backup writes", estimate, len(pack))
	}
}
