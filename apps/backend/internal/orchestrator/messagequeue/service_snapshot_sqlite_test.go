package messagequeue

import (
	"context"
	"database/sql"
	"path/filepath"
	"sort"
	"sync"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/common/logger"
	internaldb "github.com/kdlbs/kandev/apps/backend/internal/db"
)

func newFileSQLiteQueueRepository(t *testing.T, name string) (*sqliteRepository, *sqlx.DB, *sqlx.DB) {
	t.Helper()
	path := filepath.Join(t.TempDir(), name+".db")
	writerRaw, err := internaldb.OpenSQLite(path)
	require.NoError(t, err)
	readerRaw, err := internaldb.OpenSQLiteReader(path)
	require.NoError(t, err)
	writer := sqlx.NewDb(writerRaw, "sqlite3")
	reader := sqlx.NewDb(readerRaw, "sqlite3")
	t.Cleanup(func() {
		_ = reader.Close()
		_ = writer.Close()
	})
	repo, err := NewSQLiteRepository(writer, reader)
	require.NoError(t, err)
	sqliteRepo, ok := repo.(*sqliteRepository)
	require.True(t, ok)
	return sqliteRepo, writer, reader
}

// @covers AC-UI-MESSAGE-QUEUE-AUTO-MERGE-OVERRIDE-001.5
// @covers AC-UI-MESSAGE-QUEUE-AUTO-MERGE-OVERRIDE-001.19
func TestSQLiteSnapshotDoesNotBlockOnHeldWriter(t *testing.T) {
	repo, writer, reader := newFileSQLiteQueueRepository(t, "held-writer")
	ctx := context.Background()
	identity := QueueSessionIdentity{
		TaskID: "task-held", SessionID: "session-held", SessionIncarnationID: "incarnation-held",
	}
	seedQueueSessionIdentity(t, repo, identity)
	require.NoError(t, repo.InsertForSession(ctx, identity, &QueuedMessage{
		ID: "held-entry", TaskID: identity.TaskID, SessionID: identity.SessionID, Content: "queued",
	}, DefaultMaxPerSession))
	require.NoError(t, repo.SetAutoRunForSession(ctx, identity, false))
	_, err := writer.Exec(writer.Rebind(`
		UPDATE queue_session_state SET status_generation = 41 WHERE session_id = ?
	`), identity.SessionID)
	require.NoError(t, err)

	held, err := writer.BeginTxx(ctx, nil)
	require.NoError(t, err)
	defer func() { _ = held.Rollback() }()
	_, err = held.ExecContext(ctx, writer.Rebind(`
		UPDATE tasks SET updated_at = CURRENT_TIMESTAMP WHERE id = ?
	`), identity.TaskID)
	require.NoError(t, err)

	snapshotCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	snapshot, err := repo.Snapshot(snapshotCtx, identity)
	require.NoError(t, err)
	require.Len(t, snapshot.Entries, 1)
	require.False(t, snapshot.AutoRun)
	require.Equal(t, int64(42), snapshot.StatusGeneration)

	var persisted int64
	require.NoError(t, reader.GetContext(ctx, &persisted, reader.Rebind(`
		SELECT status_generation FROM queue_session_state WHERE session_id = ?
	`), identity.SessionID))
	require.Equal(t, int64(41), persisted, "SQLite snapshot must not write status_generation")
}

func TestSQLiteSnapshotPreservesLegacyUnboundAutoRun(t *testing.T) {
	repo, _, _ := newFileSQLiteQueueRepository(t, "legacy-unbound")
	ctx := context.Background()
	identity := QueueSessionIdentity{
		TaskID: "task-legacy", SessionID: "session-legacy", SessionIncarnationID: "incarnation-current",
	}
	seedQueueSessionIdentity(t, repo, identity)
	seedQueueSnapshotStateRow(t, repo, identity, "", false, nil, 0, 5)

	snapshot, err := repo.Snapshot(ctx, identity)
	require.NoError(t, err)
	require.False(t, snapshot.AutoRun, "an empty legacy incarnation must keep its stored Auto-run policy")
	require.Nil(t, snapshot.AutoMergeOverride)
	require.Equal(t, int64(6), snapshot.StatusGeneration)
	requireQueueSnapshotStateRow(t, repo, identity.SessionID, "", false, nil, 5)
}

func TestSQLiteSnapshotUsesDefaultsForPriorIncarnation(t *testing.T) {
	repo, _, _ := newFileSQLiteQueueRepository(t, "prior-incarnation")
	ctx := context.Background()
	identity := QueueSessionIdentity{
		TaskID: "task-prior", SessionID: "session-prior", SessionIncarnationID: "incarnation-current",
	}
	seedQueueSessionIdentity(t, repo, identity)
	enabled := true
	seedQueueSnapshotStateRow(t, repo, identity, "incarnation-old", false, &enabled, 7, 41)

	snapshot, err := repo.Snapshot(ctx, identity)
	require.NoError(t, err)
	require.True(t, snapshot.AutoRun, "a prior incarnation must use the default Auto-run policy")
	require.Nil(t, snapshot.AutoMergeOverride, "a prior incarnation must not leak its override")
	require.Equal(t, int64(42), snapshot.StatusGeneration)
	requireQueueSnapshotStateRow(t, repo, identity.SessionID, "incarnation-old", false, &enabled, 41)
}

func seedQueueSnapshotStateRow(
	t *testing.T,
	repo *sqliteRepository,
	identity QueueSessionIdentity,
	incarnationID string,
	autoRun bool,
	override *bool,
	revision, generation int64,
) {
	t.Helper()
	autoRunValue := 0
	if autoRun {
		autoRunValue = 1
	}
	var overrideValue any
	if override != nil {
		overrideValue = 0
		if *override {
			overrideValue = 1
		}
	}
	_, err := repo.db.Exec(repo.db.Rebind(`
		INSERT INTO queue_session_state (
			session_id, session_incarnation_id, auto_run,
			auto_merge_override, auto_merge_revision, status_generation
		) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(session_id) DO UPDATE SET
			session_incarnation_id = excluded.session_incarnation_id,
			auto_run = excluded.auto_run,
			auto_merge_override = excluded.auto_merge_override,
			auto_merge_revision = excluded.auto_merge_revision,
			status_generation = excluded.status_generation
	`), identity.SessionID, incarnationID, autoRunValue, overrideValue, revision, generation)
	require.NoError(t, err)
}

func requireQueueSnapshotStateRow(
	t *testing.T,
	repo *sqliteRepository,
	sessionID, wantIncarnation string,
	wantAutoRun bool,
	wantOverride *bool,
	wantGeneration int64,
) {
	t.Helper()
	var (
		incarnationID string
		autoRun       int
		override      sql.NullInt64
		generation    int64
	)
	require.NoError(t, repo.db.QueryRow(repo.db.Rebind(`
		SELECT session_incarnation_id, auto_run, auto_merge_override, status_generation
		  FROM queue_session_state WHERE session_id = ?
	`), sessionID).Scan(&incarnationID, &autoRun, &override, &generation))
	require.Equal(t, wantIncarnation, incarnationID, "snapshot must not bind the incarnation")
	require.Equal(t, wantAutoRun, autoRun != 0)
	if wantOverride == nil {
		require.False(t, override.Valid)
	} else {
		require.True(t, override.Valid)
		require.Equal(t, *wantOverride, override.Int64 != 0)
	}
	require.Equal(t, wantGeneration, generation, "snapshot must not advance the persisted generation")
}

func TestSQLiteSnapshotSharedHandleStoreConformance(t *testing.T) {
	path := filepath.Join(t.TempDir(), "shared-handle.db")
	raw, err := internaldb.OpenSQLite(path)
	require.NoError(t, err)
	db := sqlx.NewDb(raw, "sqlite3")
	t.Cleanup(func() { _ = db.Close() })
	repo, err := NewSQLiteRepository(db, db)
	require.NoError(t, err)
	sqliteRepo, ok := repo.(*sqliteRepository)
	require.True(t, ok)
	identity := QueueSessionIdentity{
		TaskID: "task-shared", SessionID: "session-shared", SessionIncarnationID: "incarnation-shared",
	}
	seedQueueSessionIdentity(t, sqliteRepo, identity)
	require.NoError(t, sqliteRepo.InsertForSession(context.Background(), identity, &QueuedMessage{
		ID: "shared-entry", TaskID: identity.TaskID, SessionID: identity.SessionID, Content: "queued",
	}, DefaultMaxPerSession))

	first, err := sqliteRepo.Snapshot(context.Background(), identity)
	require.NoError(t, err)
	second, err := sqliteRepo.Snapshot(context.Background(), identity)
	require.NoError(t, err)
	require.Equal(t, first.StatusGeneration+1, second.StatusGeneration)

	var persisted int64
	require.NoError(t, db.Get(&persisted, `
		SELECT status_generation FROM queue_session_state WHERE session_id = ?
	`, identity.SessionID))
	require.Zero(t, persisted, "shared-handle snapshot must not write status_generation")
}

func TestSQLiteSnapshotEvictsGenerationOnPurge(t *testing.T) {
	repo := newTestSQLiteRepo(t).(*sqliteRepository)
	ctx := context.Background()

	sessionIdentity := QueueSessionIdentity{
		TaskID: "task-purge-session", SessionID: "session-purge-session",
		SessionIncarnationID: "incarnation-purge-session",
	}
	seedQueueSessionIdentity(t, repo, sessionIdentity)
	_, err := repo.Snapshot(ctx, sessionIdentity)
	require.NoError(t, err)
	requireStatusGenerationEntry(t, repo, sessionIdentity.SessionID)

	_, err = repo.PurgeSession(ctx, sessionIdentity.SessionID)
	require.NoError(t, err)
	requireNoStatusGenerationEntry(t, repo, sessionIdentity.SessionID)

	taskIdentity := QueueSessionIdentity{
		TaskID: "task-purge-task", SessionID: "session-purge-task",
		SessionIncarnationID: "incarnation-purge-task",
	}
	seedQueueSessionIdentity(t, repo, taskIdentity)
	_, err = repo.Snapshot(ctx, taskIdentity)
	require.NoError(t, err)
	requireStatusGenerationEntry(t, repo, taskIdentity.SessionID)

	_, err = repo.PurgeTask(ctx, taskIdentity.TaskID)
	require.NoError(t, err)
	requireNoStatusGenerationEntry(t, repo, taskIdentity.SessionID)
}

// @covers AC-UI-MESSAGE-QUEUE-AUTO-MERGE-OVERRIDE-001.15
func TestSQLiteSnapshotConcurrentServicesGenerateStrictlyIncreasingValues(t *testing.T) {
	repo := newTestSQLiteRepo(t)
	services := []*Service{
		NewService(repo, 7, logger.Default()),
		NewService(repo, 7, logger.Default()),
	}
	identity := QueueSessionIdentity{
		TaskID: "task-concurrent", SessionID: "session-concurrent",
		SessionIncarnationID: "incarnation-concurrent",
	}
	seedQueueSessionIdentity(t, repo, identity)

	const snapshotCount = 12
	generations := make([]int64, snapshotCount)
	errs := make([]error, snapshotCount)
	start := make(chan struct{})
	var group sync.WaitGroup
	for index := 0; index < snapshotCount; index++ {
		group.Add(1)
		go func(index int) {
			defer group.Done()
			<-start
			status, err := services[index%len(services)].Snapshot(context.Background(), identity)
			errs[index] = err
			if status != nil {
				generations[index] = status.StatusGeneration
			}
		}(index)
	}
	close(start)
	group.Wait()

	for _, err := range errs {
		require.NoError(t, err)
	}
	sort.Slice(generations, func(i, j int) bool { return generations[i] < generations[j] })
	for index, generation := range generations {
		require.Equal(t, int64(index+1), generation)
	}
}

func requireStatusGenerationEntry(t *testing.T, repo *sqliteRepository, sessionID string) {
	t.Helper()
	repo.statusGenerationsMu.Lock()
	defer repo.statusGenerationsMu.Unlock()
	_, present := repo.statusGenerations[sessionID]
	require.True(t, present, "status generation for %s was not tracked", sessionID)
}

func requireNoStatusGenerationEntry(t *testing.T, repo *sqliteRepository, sessionID string) {
	t.Helper()
	repo.statusGenerationsMu.Lock()
	defer repo.statusGenerationsMu.Unlock()
	_, present := repo.statusGenerations[sessionID]
	require.False(t, present, "status generation for %s survived purge", sessionID)
}
