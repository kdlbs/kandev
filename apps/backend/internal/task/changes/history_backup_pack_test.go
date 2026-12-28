package changes

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/kandev/kandev/internal/common/turnchanges"
	"github.com/kandev/kandev/internal/task/models"
)

// backupTestRepo is one source repository whose turns are preserved in place.
type backupTestRepo struct {
	dir, id, checkout string
}

func newBackupTestRepo(t *testing.T, sharedBytes int) backupTestRepo {
	t.Helper()
	repo := backupTestRepo{dir: t.TempDir(), id: uuid.NewString(), checkout: uuid.NewString()}
	runGitTest(t, repo.dir, "init", "-q")
	runGitTest(t, repo.dir, "config", "user.email", "turn@example.invalid")
	runGitTest(t, repo.dir, "config", "user.name", "Turn Test")
	if sharedBytes > 0 {
		content := make([]byte, sharedBytes)
		if _, err := rand.Read(content); err != nil {
			t.Fatal(err)
		}
		writeTurnArchiveFile(t, repo.dir, "shared.bin", string(content))
	}
	writeTurnArchiveFile(t, repo.dir, "app.txt", "base\n")
	repo.commit(t)
	return repo
}

func (r backupTestRepo) commit(t *testing.T) (string, string) {
	t.Helper()
	runGitTest(t, r.dir, "add", ".")
	runGitTest(t, r.dir, "commit", "-qm", "turn")
	commit := strings.TrimSpace(runGitTest(t, r.dir, "rev-parse", "HEAD"))
	tree := strings.TrimSpace(runGitTest(t, r.dir, "rev-parse", "HEAD^{tree}"))
	return commit, tree
}

// turn commits one new file and returns the retained row for that interval.
func (r backupTestRepo) turn(t *testing.T, name string) *models.TurnRepositoryChangeSet {
	t.Helper()
	startCommit := strings.TrimSpace(runGitTest(t, r.dir, "rev-parse", "HEAD"))
	startTree := strings.TrimSpace(runGitTest(t, r.dir, "rev-parse", "HEAD^{tree}"))
	writeTurnArchiveFile(t, r.dir, name, name+" content\n")
	endCommit, endTree := r.commit(t)
	return &models.TurnRepositoryChangeSet{
		ID: uuid.NewString(), TurnChangeSetID: uuid.NewString(), CheckoutID: r.checkout,
		RepositoryID: r.id, HashAlgorithm: "sha1", SourceGitDir: filepath.Join(r.dir, ".git"),
		StartCommitOID: startCommit, StartTreeOID: startTree, EndCommitOID: endCommit, EndTreeOID: endTree,
		ContentSource: models.TurnChangeSourceGitCommon, PreservationState: models.TurnChangePreservationReady,
	}
}

func (r backupTestRepo) removeObject(t *testing.T, oid string) {
	t.Helper()
	if err := os.Remove(filepath.Join(r.dir, ".git", "objects", oid[:2], oid[2:])); err != nil {
		t.Fatal(err)
	}
}

type backupFixture struct {
	service  *HistoryService
	store    *GitHistoryStore
	snapshot string
	digest   string
}

func newBackupFixture(t *testing.T, rows ...*models.TurnRepositoryChangeSet) backupFixture {
	t.Helper()
	store := NewGitHistoryStore(t.TempDir(), nil)
	service := NewHistoryService(&fakeHistoryRepository{preserved: rows}, store, nil)
	snapshot := filepath.Join(t.TempDir(), "manual-test.db")
	writeHistoryBackupSnapshot(t, snapshot, rows...)
	digest, err := sha256File(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	return backupFixture{service: service, store: store, snapshot: snapshot, digest: digest}
}

func (f backupFixture) manifest(t *testing.T) HistoryBackupManifest {
	t.Helper()
	manifest, err := readHistoryBackupManifest(historyBackupDir(f.snapshot))
	if err != nil {
		t.Fatal(err)
	}
	return manifest
}

func (f backupFixture) writeManifest(t *testing.T, manifest HistoryBackupManifest) {
	t.Helper()
	manifest.InventoryDigest = historyInventoryDigest(manifest)
	encoded, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(historyBackupDir(f.snapshot), "manifest.json"), encoded, 0o600); err != nil {
		t.Fatal(err)
	}
}

func (f backupFixture) requireRestored(t *testing.T, row *models.TurnRepositoryChangeSet, path string) {
	t.Helper()
	receipt := ArchiveReceipt{
		SourceID:       f.store.sourceKey(row.RepositoryID, row.CheckoutID),
		StartRef:       historyRef(row.TurnChangeSetID, row.CheckoutID, "start"),
		EndRef:         historyRef(row.TurnChangeSetID, row.CheckoutID, "end"),
		StartCommitOID: row.StartCommitOID, EndCommitOID: row.EndCommitOID,
	}
	if err := f.store.VerifyRefs(context.Background(), receipt); err != nil {
		t.Fatalf("restored refs: %v", err)
	}
	patch, err := f.store.ReadPatch(context.Background(), receipt,
		turnchanges.CheckpointArchive{StartTreeOID: row.StartTreeOID, EndTreeOID: row.EndTreeOID},
		HistoricalFile{PathBytes: []byte(path)}, false)
	if err != nil || !strings.Contains(string(patch), "+"+path+" content") {
		t.Fatalf("historical patch after restore = %q, %v", patch, err)
	}
}

// @covers AC-SYSTEM-PAGE-DATABASE-CLEANUP-003.4
func TestHistoryBackupSharesOnePackPerRepository(t *testing.T) {
	ctx := context.Background()
	const sharedBytes = maxHistoryArchivePackBytes + 4<<20
	large := newBackupTestRepo(t, sharedBytes)
	small := newBackupTestRepo(t, 0)
	rows := []*models.TurnRepositoryChangeSet{
		large.turn(t, "one.txt"), large.turn(t, "two.txt"), large.turn(t, "three.txt"), small.turn(t, "other.txt"),
	}
	fixture := newBackupFixture(t, rows...)

	unavailable, err := fixture.service.PublishRetentionBackup(ctx, fixture.snapshot, fixture.digest)
	if err != nil || unavailable != 0 {
		t.Fatalf("publish retention backup: unavailable=%d err=%v", unavailable, err)
	}
	manifest := fixture.manifest(t)
	var total int64
	for _, pack := range manifest.Packs {
		total += pack.Bytes
	}
	if len(manifest.Packs) != 2 || len(manifest.Sources) != 4 || total > sharedBytes+2<<20 {
		t.Fatalf("packs=%d turns=%d bytes=%d", len(manifest.Packs), len(manifest.Sources), total)
	}
	if err := fixture.service.VerifyRetentionBackup(ctx, fixture.snapshot, fixture.digest); err != nil {
		t.Fatalf("verify retention backup: %v", err)
	}
	for _, repo := range []backupTestRepo{large, small} {
		if err := os.RemoveAll(repo.dir); err != nil {
			t.Fatal(err)
		}
	}
	if err := fixture.service.RestoreRetentionBackup(ctx, fixture.snapshot); err != nil {
		t.Fatalf("restore retention backup: %v", err)
	}
	for index, path := range []string{"one.txt", "two.txt", "three.txt", "other.txt"} {
		fixture.requireRestored(t, rows[index], path)
	}
}

// @covers AC-SYSTEM-PAGE-DATABASE-CLEANUP-003.4
func TestHistoryBackupReportsMissingContent(t *testing.T) {
	ctx := context.Background()
	gone, partial, intact := newBackupTestRepo(t, 0), newBackupTestRepo(t, 0), newBackupTestRepo(t, 0)
	goneRow := gone.turn(t, "gone.txt")
	gone.removeObject(t, goneRow.EndCommitOID)
	// An intact turn sharing the damaged repository must still be packed.
	sharedRow := partial.turn(t, "later.txt")
	partialRow := partial.turn(t, "partial.txt")
	partial.removeObject(t, strings.TrimSpace(runGitTest(t, partial.dir, "rev-parse", "HEAD:partial.txt")))
	intactRow := intact.turn(t, "intact.txt")
	fixture := newBackupFixture(t, goneRow, partialRow, sharedRow, intactRow)

	unavailable, err := fixture.service.PublishRetentionBackup(ctx, fixture.snapshot, fixture.digest)
	if err != nil || unavailable != 2 {
		t.Fatalf("publish retention backup: unavailable=%d err=%v", unavailable, err)
	}
	if err := fixture.service.VerifyRetentionBackup(ctx, fixture.snapshot, fixture.digest); err != nil {
		t.Fatalf("verify retention backup: %v", err)
	}
	manifest := fixture.manifest(t)
	if len(manifest.Sources) != 2 || len(manifest.Unavailable) != 2 {
		t.Fatalf("turns=%d unavailable=%d", len(manifest.Sources), len(manifest.Unavailable))
	}
	manifest.Unavailable = nil
	fixture.writeManifest(t, manifest)
	if err := fixture.service.VerifyRetentionBackup(ctx, fixture.snapshot, fixture.digest); err == nil {
		t.Fatal("manifest that omits unavailable turns was accepted")
	}
}

// @covers AC-SYSTEM-PAGE-DATABASE-CLEANUP-003.4
func TestHistoryBackupRejectsUnreadableRepository(t *testing.T) {
	ctx := context.Background()
	repo := newBackupTestRepo(t, 0)
	row := repo.turn(t, "lost.txt")
	row.SourceGitDir = filepath.Join(t.TempDir(), "missing.git")
	fixture := newBackupFixture(t, row)

	if err := fixture.service.CheckRetentionSources(ctx); err == nil {
		t.Fatal("unreadable repository passed the early check")
	}
	if _, err := fixture.service.PublishRetentionBackup(ctx, fixture.snapshot, fixture.digest); err == nil {
		t.Fatal("unreadable repository was published as missing content")
	}
	if _, err := os.Stat(historyBackupDir(fixture.snapshot)); !os.IsNotExist(err) {
		t.Fatalf("failed publication left a sidecar: %v", err)
	}
}

// @covers AC-SYSTEM-PAGE-DATABASE-CLEANUP-003.4
func TestHistoryBackupRestoresVersionTwo(t *testing.T) {
	ctx := context.Background()
	archive, _, startTree, endTree := buildTurnArchiveFixture(t)
	row := &models.TurnRepositoryChangeSet{
		ID: uuid.NewString(), TurnChangeSetID: archive.ChangeSetID, CheckoutID: archive.CheckoutID,
		RepositoryID: "repo-v2", HashAlgorithm: "sha1", SourceGitDir: "/gone",
		StartCommitOID: archive.StartCommitOID, StartTreeOID: startTree,
		EndCommitOID: archive.EndCommitOID, EndTreeOID: endTree,
		ContentSource: models.TurnChangeSourceGitCommon, PreservationState: models.TurnChangePreservationReady,
	}
	fixture := newBackupFixture(t, row)
	digest := sha256Hex(archive.Pack)
	if err := os.MkdirAll(historyBackupDir(fixture.snapshot), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(historyBackupDir(fixture.snapshot), digest+".pack"), archive.Pack, 0o600); err != nil {
		t.Fatal(err)
	}
	fixture.writeManifest(t, HistoryBackupManifest{
		Version: 2, DatabaseSHA256: fixture.digest, Complete: true,
		Sources: []HistoryBackupSource{{
			PackFile: digest + ".pack", PackSHA256: digest, ReceiptDigest: historyReceiptDigest(row),
			ObjectCount: archive.ObjectCount, Bytes: int64(len(archive.Pack)),
			ChangeSetID: row.TurnChangeSetID, CheckoutID: row.CheckoutID, RepositoryID: row.RepositoryID,
			ContentSource: string(row.ContentSource), HashAlgorithm: "sha1",
			StartCommitOID: row.StartCommitOID, StartTreeOID: startTree,
			EndCommitOID: row.EndCommitOID, EndTreeOID: endTree, Objects: archive.Objects,
		}},
	})

	if err := fixture.service.RestoreRetentionBackup(ctx, fixture.snapshot); err != nil {
		t.Fatalf("restore version 2 backup: %v", err)
	}
	receipt := ArchiveReceipt{
		SourceID: "repo-v2", StartCommitOID: row.StartCommitOID, EndCommitOID: row.EndCommitOID,
		StartRef: historyRef(row.TurnChangeSetID, row.CheckoutID, "start"),
		EndRef:   historyRef(row.TurnChangeSetID, row.CheckoutID, "end"),
	}
	if err := fixture.store.VerifyRefs(ctx, receipt); err != nil {
		t.Fatalf("restored refs: %v", err)
	}
}

// @covers AC-SYSTEM-PAGE-DATABASE-CLEANUP-003.4
func TestHistoryBackupSharesAPackBetweenIdenticalRepositories(t *testing.T) {
	ctx := context.Background()
	first := newBackupTestRepo(t, 0)
	row := first.turn(t, "same.txt")
	second := backupTestRepo{dir: t.TempDir(), id: uuid.NewString(), checkout: uuid.NewString()}
	if err := os.CopyFS(second.dir, os.DirFS(first.dir)); err != nil {
		t.Fatal(err)
	}
	twin := *row
	twin.ID, twin.TurnChangeSetID = uuid.NewString(), uuid.NewString()
	twin.RepositoryID, twin.CheckoutID = second.id, second.checkout
	twin.SourceGitDir = filepath.Join(second.dir, ".git")
	fixture := newBackupFixture(t, row, &twin)

	if _, err := fixture.service.PublishRetentionBackup(ctx, fixture.snapshot, fixture.digest); err != nil {
		t.Fatalf("publish retention backup: %v", err)
	}
	if manifest := fixture.manifest(t); len(manifest.Packs) != 1 || len(manifest.Sources) != 2 {
		t.Fatalf("packs=%d turns=%d", len(manifest.Packs), len(manifest.Sources))
	}
	if err := fixture.service.VerifyRetentionBackup(ctx, fixture.snapshot, fixture.digest); err != nil {
		t.Fatalf("verify retention backup: %v", err)
	}
	for _, repo := range []backupTestRepo{first, second} {
		if err := os.RemoveAll(repo.dir); err != nil {
			t.Fatal(err)
		}
	}
	if err := fixture.service.RestoreRetentionBackup(ctx, fixture.snapshot); err != nil {
		t.Fatalf("restore retention backup: %v", err)
	}
	fixture.requireRestored(t, row, "same.txt")
	fixture.requireRestored(t, &twin, "same.txt")
}

// @covers AC-SYSTEM-PAGE-DATABASE-CLEANUP-003.3
func TestRetentionContentBytesSkipsArchivesAlreadyOnDisk(t *testing.T) {
	ctx := context.Background()
	archived, common := newBackupTestRepo(t, 1<<20), newBackupTestRepo(t, 0)
	archiveRow := archived.turn(t, "archived.txt")
	commonRow := common.turn(t, "common.txt")
	store := NewGitHistoryStore(t.TempDir(), nil)
	sourceID := store.sourceKey(archiveRow.RepositoryID, archiveRow.CheckoutID)
	runGitTest(t, archived.dir, "clone", "-q", "--bare", archived.dir, store.repositoryPath(sourceID))
	receipt, err := json.Marshal(ArchiveReceipt{
		SourceID: sourceID, HashAlgorithm: "sha1",
		StartCommitOID: archiveRow.StartCommitOID, EndCommitOID: archiveRow.EndCommitOID,
	})
	if err != nil {
		t.Fatal(err)
	}
	archiveRow.ContentSource = models.TurnChangeSourceGitArchive
	archiveRow.PreservationReceipt = string(receipt)

	measure := func(rows ...*models.TurnRepositoryChangeSet) int64 {
		service := NewHistoryService(&fakeHistoryRepository{preserved: rows}, store, nil)
		size, err := service.RetentionContentBytes(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return size
	}
	if size := measure(archiveRow); size != 0 {
		t.Fatalf("archive-only content counted twice: %d bytes", size)
	}
	commonOnly := measure(commonRow)
	if mixed := measure(archiveRow, commonRow); commonOnly == 0 || mixed != commonOnly {
		t.Fatalf("mixed=%d common=%d", mixed, commonOnly)
	}
}
