package orchestrator

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	"github.com/kandev/kandev/internal/testutil"
)

func TestWorkflowDedup(t *testing.T) {
	t.Run("dedup-1/duplicate_provider_and_peer_events_dispatch_peer_correction_once", func(t *testing.T) {
		ctx := context.Background()
		fixture, wait, service, update := workflowWaitEventFixture(t)
		service.installWorkflowWaitInputObserver(service.messageQueue)
		identity := messagequeue.QueueSessionIdentity{
			TaskID: wait.TaskID, SessionID: wait.SessionID, SessionIncarnationID: wait.SessionIncarnationID,
		}
		var group sync.WaitGroup
		start := make(chan struct{})
		group.Add(2)
		go func() {
			defer group.Done()
			<-start
			service.handleWorkflowWaitPRUpdate(ctx, update)
		}()
		go func() {
			defer group.Done()
			<-start
			_, _, err := service.messageQueue.QueueMessageWithMetadataForSessionWithClientQueueID(
				ctx, identity, "dedup-correction-queue", "steer correction", "", "user", false, nil,
				map[string]interface{}{"sender_task_id": wait.TaskID}, nil,
			)
			require.NoError(t, err)
		}()
		close(start)
		group.Wait()

		entries, err := service.messageQueue.ListEntries(ctx, wait.SessionID)
		require.NoError(t, err)
		require.Len(t, entries, 1, "correction and wait wake must not both dispatch")
		require.Contains(t, entries[0].Content, "steer correction")
		stored, err := fixture.repo.GetWorkflowWait(ctx, wait.TaskID, wait.WaitID)
		require.NoError(t, err)
		require.Equal(t, models.WorkflowWaitStateCancelled, stored.State)

		// Replaying the same client queue identity returns the receipt once.
		_, replayed, err := service.messageQueue.QueueMessageWithMetadataForSessionWithClientQueueID(
			ctx, identity, "dedup-correction-queue", "steer correction", "", "user", false, nil,
			map[string]interface{}{"sender_task_id": wait.TaskID}, nil,
		)
		require.NoError(t, err)
		require.True(t, replayed)
		entries, err = service.messageQueue.ListEntries(ctx, wait.SessionID)
		require.NoError(t, err)
		require.Len(t, entries, 1)
		receipt, err := service.messageQueue.LookupQueueAdmissionReceipt(ctx, identity, "dedup-correction-queue")
		require.NoError(t, err)
		require.NotNil(t, receipt)
		require.Equal(t, entries[0].ID, receipt.AcceptedQueueID)
	})

	t.Run("dedup-1/outstanding_finding_and_distinct_instructions_survive_revision", func(t *testing.T) {
		ctx := context.Background()
		fixture := newProfileSwitchFixture(t, models.WorkflowProfileSessionStartPolicyReuse, models.WorkflowProfileSessionEndPolicyPark)
		candidate := launchReviewOffer(t, fixture, true)
		require.NotNil(t, candidate)
		store, ok := fixture.svc.repo.(workflowReviewStore)
		require.True(t, ok)
		task, err := fixture.repo.GetTask(ctx, "t1")
		require.NoError(t, err)

		// Two distinct human instructions and one reviewer finding stay distinct.
		for _, item := range []struct{ id, text string }{
			{"dedup-instruction-1", "keep the API unchanged"},
			{"dedup-instruction-2", "add the missing regression test"},
		} {
			require.NoError(t, fixture.repo.CreateMessage(ctx, &models.Message{
				ID: item.id, TaskID: task.ID, TaskSessionID: fixture.current.ID, TurnID: "turn-review-offer",
				AuthorType: models.MessageAuthorUser, Content: item.text,
				CreatedAt: time.Now().UTC().Truncate(time.Microsecond), UpdatedAt: time.Now().UTC().Truncate(time.Microsecond),
			}))
		}
		finding, err := fixture.repo.RecordWorkflowReviewMessage(ctx, candidate.CandidateRef, candidate.RequestID,
			"session-review", &models.WorkflowReviewMessage{
				Version: 1, Kind: models.WorkflowReviewKindCorrection,
				RequestID: candidate.RequestID, CandidateRef: candidate.CandidateRef,
			})
		require.NoError(t, err)

		// Revision B carries the unresolved finding and leaves prior human
		// instructions intact. The old candidate can no longer authorize work.
		changedInput := &models.WorkflowCompletionEvaluation{CandidateHeadSHA: "head-b", CandidateBaseSHA: "base-a"}
		require.NoError(t, fixture.svc.reconcileWorkflowReviewInputChange(ctx, task, changedInput, ""))
		gen2, err := store.GetLatestWorkflowReviewCandidate(ctx, task.ID)
		require.NoError(t, err)
		require.NotNil(t, gen2)
		require.Equal(t, candidate.LineageID, gen2.LineageID)
		require.Equal(t, int64(2), gen2.Generation)
		open, err := fixture.repo.ListOpenWorkflowReviewFindings(ctx, task.ID, gen2.LineageID)
		require.NoError(t, err)
		require.Len(t, open, 1)
		require.Equal(t, finding.FindingID, open[0].FindingID)
		messages, err := fixture.repo.ListMessages(ctx, fixture.current.ID)
		require.NoError(t, err)
		require.GreaterOrEqual(t, len(messages), 2)
		texts := map[string]bool{}
		for _, message := range messages {
			texts[message.ID] = true
		}
		require.True(t, texts["dedup-instruction-1"])
		require.True(t, texts["dedup-instruction-2"])

		// Late green success for the old candidate is rejected as stale.
		_, err = fixture.repo.RecordWorkflowReviewMessage(ctx, candidate.CandidateRef, candidate.RequestID,
			"session-review", &models.WorkflowReviewMessage{
				Version: 1, Kind: models.WorkflowReviewKindVerdict,
				RequestID: candidate.RequestID, CandidateRef: candidate.CandidateRef,
				Disposition:       models.WorkflowReviewDispositionPass,
				RelatedFindingIDs: []string{finding.FindingID},
			})
		require.ErrorIs(t, err, models.ErrWorkflowReviewStale)
		openAfter, err := fixture.repo.ListOpenWorkflowReviewFindings(ctx, task.ID, candidate.LineageID)
		require.NoError(t, err)
		require.Len(t, openAfter, 1, "a stale acknowledgement never closes the finding")
	})
	t.Run("dedup-1/postgres_two_connections_restart_and_replay", func(t *testing.T) {
		ctx := context.Background()
		dsn := testutil.PostgresDSNFromEnv(t)
		schema := "kandev_test_dedup_" + strings.ReplaceAll(uuid.NewString(), "-", "")
		setup, err := sqlx.Open("pgx", dsn)
		require.NoError(t, err)
		_, err = setup.Exec("CREATE SCHEMA " + schema)
		require.NoError(t, err)
		t.Cleanup(func() {
			_, _ = setup.Exec("DROP SCHEMA IF EXISTS " + schema + " CASCADE")
			_ = setup.Close()
		})
		open := func() *sqlx.DB {
			db, openErr := sqlx.Open("pgx", dsn)
			require.NoError(t, openErr)
			db.SetMaxOpenConns(1)
			db.SetMaxIdleConns(1)
			t.Cleanup(func() { _ = db.Close() })
			_, execErr := db.Exec("SET search_path TO " + schema)
			require.NoError(t, execErr)
			return db
		}
		dbA, dbB := open(), open()
		repoA, err := sqliterepo.NewWithDB(dbA, dbA, nil)
		require.NoError(t, err)
		now := time.Now().UTC().Truncate(time.Microsecond)
		require.NoError(t, repoA.CreateWorkspace(ctx, &models.Workspace{ID: "ws-dedup", Name: "Dedup", CreatedAt: now, UpdatedAt: now}))
		require.NoError(t, repoA.CreateWorkflow(ctx, &models.Workflow{ID: "wf-dedup", WorkspaceID: "ws-dedup", Name: "Dedup", CreatedAt: now, UpdatedAt: now}))
		require.NoError(t, repoA.CreateTask(ctx, &models.Task{
			ID: "task-dedup", WorkspaceID: "ws-dedup", WorkflowID: "wf-dedup",
			WorkflowStepID: "step-implement", Title: "Dedup", CreatedAt: now, UpdatedAt: now,
		}))
		require.NoError(t, repoA.CreateTaskSession(ctx, &models.TaskSession{
			ID: "session-implementer", TaskID: "task-dedup", State: models.TaskSessionStateWaitingForInput,
			StartedAt: now, UpdatedAt: now,
		}))
		candidate, inserted, err := repoA.CreateWorkflowReviewCandidate(ctx, &models.WorkflowReviewCandidate{
			TaskID: "task-dedup", WorkspaceID: "ws-dedup", WorkflowID: "wf-dedup",
			SourceStepID: "step-implement", DestinationStepID: "step-review",
			SourceSessionID: "session-implementer", ReviewerSessionID: "session-reviewer",
			LineageID: "lineage-dedup", SourceSignalID: "signal-dedup",
			ReviewState: models.WorkflowReviewStateRequested, InputDigest: "digest-a",
		})
		require.NoError(t, err)
		require.True(t, inserted)
		repoB, err := sqliterepo.NewWithDB(dbB, dbB, nil)
		require.NoError(t, err)
		finding, err := repoA.RecordWorkflowReviewMessage(ctx, candidate.CandidateRef, candidate.RequestID,
			"session-reviewer", &models.WorkflowReviewMessage{
				Version: 1, Kind: models.WorkflowReviewKindCorrection,
				RequestID: candidate.RequestID, CandidateRef: candidate.CandidateRef,
			})
		require.NoError(t, err)

		// Two connections race duplicate verdict replays; one commits and the
		// other observes the committed approval instead of minting a second move.
		var group sync.WaitGroup
		start := make(chan struct{})
		results := make([]error, 2)
		group.Add(2)
		for index, repo := range []*sqliterepo.Repository{repoA, repoB} {
			go func(index int, repo *sqliterepo.Repository) {
				defer group.Done()
				<-start
				_, results[index] = repo.RecordWorkflowReviewMessage(ctx, candidate.CandidateRef, candidate.RequestID,
					"session-reviewer", &models.WorkflowReviewMessage{
						Version: 1, Kind: models.WorkflowReviewKindVerdict,
						RequestID: candidate.RequestID, CandidateRef: candidate.CandidateRef,
						Disposition:       models.WorkflowReviewDispositionPass,
						RelatedFindingIDs: []string{finding.FindingID},
					})
			}(index, repo)
		}
		close(start)
		group.Wait()
		for _, result := range results {
			require.NoError(t, result)
		}

		// Queue admission receipt survives two connections, schema replay and restart.
		session, err := repoA.GetTaskSession(ctx, "session-implementer")
		require.NoError(t, err)
		identity := messagequeue.QueueSessionIdentity{
			TaskID: "task-dedup", SessionID: session.ID, SessionIncarnationID: session.QueueIncarnationID,
		}
		if identity.SessionIncarnationID == "" {
			require.NoError(t, dbA.QueryRowContext(ctx,
				`UPDATE task_sessions SET queue_incarnation_id = ? WHERE id = ? RETURNING queue_incarnation_id`,
				"incarnation-dedup", session.ID).Scan(&identity.SessionIncarnationID))
		}
		queueRepoA, err := messagequeue.NewSQLiteRepository(dbA, dbA)
		require.NoError(t, err)
		queueRepoB, err := messagequeue.NewSQLiteRepository(dbB, dbB)
		require.NoError(t, err)
		serviceA := messagequeue.NewService(queueRepoA, 10, testLogger())
		serviceB := messagequeue.NewService(queueRepoB, 10, testLogger())
		var admitGroup sync.WaitGroup
		admitStart := make(chan struct{})
		admitResults := make([]*messagequeue.QueuedMessage, 2)
		admitReplays := make([]bool, 2)
		admitErrs := make([]error, 2)
		admitGroup.Add(2)
		for index, service := range []*messagequeue.Service{serviceA, serviceB} {
			go func(index int, service *messagequeue.Service) {
				defer admitGroup.Done()
				<-admitStart
				admitResults[index], admitReplays[index], admitErrs[index] = service.QueueMessageWithMetadataForSessionWithClientQueueID(
					ctx, identity, "dedup-pg-queue", "one correction", "", "user", false, nil,
					map[string]interface{}{"sender_task_id": "task-dedup"}, nil,
				)
			}(index, service)
		}
		close(admitStart)
		admitGroup.Wait()
		fresh := 0
		for index := range admitResults {
			require.NoError(t, admitErrs[index])
			require.NotNil(t, admitResults[index])
			require.Equal(t, "dedup-pg-queue", admitResults[index].ID)
			if !admitReplays[index] {
				fresh++
			}
		}
		require.Equal(t, 1, fresh, "one durable admission across two connections")
		restartedRepo, err := sqliterepo.NewWithDB(dbA, dbA, nil)
		require.NoError(t, err)
		stored, err := restartedRepo.GetWorkflowReviewCandidate(ctx, candidate.CandidateRef)
		require.NoError(t, err)
		require.Equal(t, models.WorkflowReviewStateApproved, stored.ReviewState)
		restartedQueue, err := messagequeue.NewSQLiteRepository(dbA, dbA)
		require.NoError(t, err)
		restartedService := messagequeue.NewService(restartedQueue, 10, testLogger())
		entries, err := restartedService.ListEntries(ctx, identity.SessionID)
		require.NoError(t, err)
		require.Len(t, entries, 1)
		receipt, err := restartedService.LookupQueueAdmissionReceipt(ctx, identity, "dedup-pg-queue")
		require.NoError(t, err)
		require.NotNil(t, receipt)
		require.Equal(t, "dedup-pg-queue", receipt.AcceptedQueueID)
	})
}
