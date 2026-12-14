package messagequeue

import (
	"context"
	"sync"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/common/logger"
	"github.com/stretchr/testify/require"
)

func TestExternalQueueReceipt_SurvivesRestart(t *testing.T) {
	repo := newTestSQLiteRepo(t)
	sqliteRepo := repo.(*sqliteRepository)
	identity := QueueSessionIdentity{
		TaskID: "external-task", SessionID: "external-session", SessionIncarnationID: "external-incarnation",
	}
	seedQueueSessionIdentity(t, repo, identity)
	service := NewService(repo, 10, logger.Default())
	ctx := context.Background()
	metadata := map[string]interface{}{"external_delivery_mode": "queued"}

	accepted, replay, err := service.QueueMessageWithMetadataForSessionWithClientQueueID(
		ctx, identity, ExternalQueueAdmissionIDPrefix+"one", "follow up", "", "user-1", false, nil, metadata, nil,
	)
	require.NoError(t, err)
	require.False(t, replay)
	require.Equal(t, ExternalQueueAdmissionIDPrefix+"one", accepted.ID)

	removed, err := repo.DeleteByIDForSession(ctx, identity, accepted.ID)
	require.NoError(t, err)
	require.Len(t, removed.Removed, 1)

	restarted, err := NewSQLiteRepository(sqliteRepo.db, sqliteRepo.ro)
	require.NoError(t, err)
	restartedService := NewService(restarted, 10, logger.Default())
	receipt, err := restartedService.LookupQueueAdmissionReceipt(ctx, identity, ExternalQueueAdmissionIDPrefix+"one")
	require.NoError(t, err)
	require.NotNil(t, receipt)
	require.Equal(t, accepted.ID, receipt.AcceptedQueueID)
	require.Equal(t, identity.TaskID, receipt.TaskID)
	require.Equal(t, identity.SessionID, receipt.SessionID)
	require.Equal(t, identity.SessionIncarnationID, receipt.SessionIncarnationID)
}

func TestExternalQueueReceipt_ConcurrentReplay(t *testing.T) {
	repository := NewMemoryRepository()
	identity := QueueSessionIdentity{
		TaskID: "external-task", SessionID: "external-session", SessionIncarnationID: "memory:external-session",
	}
	seedQueueSessionIdentity(t, repository, identity)
	service := NewService(repository, 10, logger.Default())
	ctx := context.Background()
	const workers = 8
	var wait sync.WaitGroup
	results := make([]*QueuedMessage, workers)
	replays := make([]bool, workers)
	errs := make([]error, workers)
	for index := 0; index < workers; index++ {
		wait.Add(1)
		go func(index int) {
			defer wait.Done()
			results[index], replays[index], errs[index] = service.QueueMessageWithMetadataForSessionWithClientQueueID(
				ctx, identity, ExternalQueueAdmissionIDPrefix+"concurrent", "one message", "", "user-1",
				false, nil, nil, nil,
			)
		}(index)
	}
	wait.Wait()
	fresh := 0
	for index := 0; index < workers; index++ {
		require.NoError(t, errs[index])
		require.NotNil(t, results[index])
		require.Equal(t, ExternalQueueAdmissionIDPrefix+"concurrent", results[index].ID)
		if !replays[index] {
			fresh++
		}
	}
	require.Equal(t, 1, fresh, "exactly one concurrent request may create the admission")
	entries, err := repository.ListBySession(ctx, identity.SessionID)
	require.NoError(t, err)
	require.Len(t, entries, 1)
}

func TestExternalQueueReceipt_StatePredicateAfterReplayResolution(t *testing.T) {
	repo := newTestSQLiteRepo(t)
	identity := QueueSessionIdentity{
		TaskID: "external-task", SessionID: "external-session", SessionIncarnationID: "external-incarnation",
	}
	seedQueueSessionIdentity(t, repo, identity)
	sqliteRepo := repo.(*sqliteRepository)
	_, err := sqliteRepo.db.Exec(`ALTER TABLE task_sessions ADD COLUMN state TEXT NOT NULL DEFAULT ''`)
	require.NoError(t, err)
	_, err = sqliteRepo.db.Exec(sqliteRepo.db.Rebind(`
		UPDATE task_sessions SET state = ? WHERE id = ?
	`), "WAITING_FOR_INPUT", identity.SessionID)
	require.NoError(t, err)
	service := NewService(repo, 10, logger.Default())
	ctx := context.Background()
	allowed := []string{"WAITING_FOR_INPUT"}

	accepted, replay, err := service.QueueMessageWithMetadataForSessionWithClientQueueIDInStates(
		ctx, identity, ExternalQueueAdmissionIDPrefix+"state-gate", "first", "", "user-1",
		false, nil, nil, nil, allowed,
	)
	require.NoError(t, err)
	require.False(t, replay)

	_, err = sqliteRepo.db.Exec(sqliteRepo.db.Rebind(`
		UPDATE task_sessions SET state = ? WHERE id = ?
	`), "COMPLETED", identity.SessionID)
	require.NoError(t, err)

	replayed, replay, err := service.QueueMessageWithMetadataForSessionWithClientQueueIDInStates(
		ctx, identity, ExternalQueueAdmissionIDPrefix+"state-gate", "first", "", "user-1",
		false, nil, nil, nil, allowed,
	)
	require.NoError(t, err)
	require.True(t, replay)
	require.Equal(t, accepted.ID, replayed.ID)

	_, _, err = service.QueueMessageWithMetadataForSessionWithClientQueueIDInStates(
		ctx, identity, ExternalQueueAdmissionIDPrefix+"state-gate-new", "second", "", "user-1",
		false, nil, nil, nil, allowed,
	)
	require.ErrorIs(t, err, ErrSessionStateNotAdmissible)
}

func TestExternalQueueReceipt_StatusLookupIsReadOnly(t *testing.T) {
	repo := newTestSQLiteRepo(t)
	identity := QueueSessionIdentity{
		TaskID: "external-task", SessionID: "external-session", SessionIncarnationID: "external-incarnation",
	}
	seedQueueSessionIdentity(t, repo, identity)
	service := NewService(repo, 10, logger.Default())
	ctx := context.Background()
	accepted, _, err := service.QueueMessageWithMetadataForSessionWithClientQueueID(
		ctx, identity, ExternalQueueAdmissionIDPrefix+"read-only", "prompt", "", "user-1", false, nil, nil, nil,
	)
	require.NoError(t, err)
	sqliteRepo := repo.(*sqliteRepository)
	_, err = sqliteRepo.db.Exec(sqliteRepo.db.Rebind(`DELETE FROM queue_session_locks WHERE session_id = ?`), identity.SessionID)
	require.NoError(t, err)

	receipt, err := service.LookupQueueAdmissionReceipt(ctx, identity, ExternalQueueAdmissionIDPrefix+"read-only")
	require.NoError(t, err)
	require.NotNil(t, receipt)
	require.Equal(t, accepted.ID, receipt.AcceptedQueueID)

	var locks int
	require.NoError(t, sqliteRepo.ro.GetContext(ctx, &locks,
		sqliteRepo.ro.Rebind(`SELECT COUNT(*) FROM queue_session_locks WHERE session_id = ?`), identity.SessionID))
	require.Zero(t, locks, "status lookup must not create a queue lock row")
	var entries int
	require.NoError(t, sqliteRepo.ro.GetContext(ctx, &entries,
		sqliteRepo.ro.Rebind(`SELECT COUNT(*) FROM queued_messages WHERE session_id = ?`), identity.SessionID))
	require.Equal(t, 1, entries)
}

func TestExternalQueueReceipt_MissingLookupDoesNotBindIdentity(t *testing.T) {
	repository := NewMemoryRepository()
	service := NewService(repository, 10, logger.Default())
	ctx := context.Background()
	lookupIdentity := QueueSessionIdentity{
		TaskID: "task-a", SessionID: "shared-session", SessionIncarnationID: "memory:shared-session",
	}
	missing, err := service.LookupQueueAdmissionReceipt(ctx, lookupIdentity, ExternalQueueAdmissionIDPrefix+"missing")
	require.NoError(t, err)
	require.Nil(t, missing)

	admitIdentity := QueueSessionIdentity{
		TaskID: "task-b", SessionID: "shared-session", SessionIncarnationID: "memory:shared-session",
	}
	_, _, err = service.QueueMessageWithMetadataForSessionWithClientQueueID(
		ctx, admitIdentity, ExternalQueueAdmissionIDPrefix+"after-lookup", "prompt", "", "user-1", false, nil, nil, nil,
	)
	require.NoError(t, err, "a read-only missing lookup must not reserve the session identity")
}

func TestExternalQueueReceipt_ScopesOwnerAndIncarnation(t *testing.T) {
	repo := newTestSQLiteRepo(t)
	identity := QueueSessionIdentity{
		TaskID: "external-task", SessionID: "external-session", SessionIncarnationID: "external-incarnation",
	}
	seedQueueSessionIdentity(t, repo, identity)
	service := NewService(repo, 10, logger.Default())
	ctx := context.Background()

	_, _, err := service.QueueMessageWithMetadataForSessionWithClientQueueID(
		ctx, identity, ExternalQueueAdmissionIDPrefix+"one", "first", "", "user-1", false, nil, nil, nil,
	)
	require.NoError(t, err)

	missing, err := service.LookupQueueAdmissionReceipt(ctx, identity, ExternalQueueAdmissionIDPrefix+"missing")
	require.NoError(t, err)
	require.Nil(t, missing)

	replaced := identity
	replaced.SessionIncarnationID = "external-incarnation-v2"
	_, err = service.LookupQueueAdmissionReceipt(ctx, replaced, ExternalQueueAdmissionIDPrefix+"one")
	require.ErrorIs(t, err, ErrSessionIdentityMismatch)

	otherTask := identity
	otherTask.TaskID = "other-task"
	_, err = service.LookupQueueAdmissionReceipt(ctx, otherTask, ExternalQueueAdmissionIDPrefix+"one")
	require.Error(t, err, "a receipt must not be readable through a different task identity")
}
