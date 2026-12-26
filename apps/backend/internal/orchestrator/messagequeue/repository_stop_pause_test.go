package messagequeue

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/kandev/kandev/internal/common/logger"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// @covers AC-UI-MESSAGE-QUEUE-AUTOMATION-CONTROLS-001.6
// @covers AC-UI-MESSAGE-QUEUE-AUTOMATION-CONTROLS-001.12
func TestRepositories_StopPauseStateTable(t *testing.T) {
	for _, factory := range autoRunRepositoryFactories {
		t.Run(factory.name, func(t *testing.T) {
			ctx := context.Background()
			repo := factory.new(t)
			const sessionID = "stop-pause-session"

			// Stop while ON with no pending row and requirePending=true stays ON.
			paused, err := repo.PauseAutoRunForStop(ctx, sessionID, true)
			require.NoError(t, err)
			assert.False(t, paused)
			on, err := repo.GetAutoRun(ctx, sessionID)
			require.NoError(t, err)
			assert.True(t, on)
			stopID, err := repo.GetAutoRunStopID(ctx, sessionID)
			require.NoError(t, err)
			assert.Empty(t, stopID)

			// Stop while ON with pending row turns OFF with a new Stop ID.
			require.NoError(t, repo.Insert(ctx, &QueuedMessage{
				SessionID: sessionID, TaskID: "task-1", Content: "parked", QueuedBy: QueuedByUser,
			}, 10))
			paused, err = repo.PauseAutoRunForStop(ctx, sessionID, true)
			require.NoError(t, err)
			assert.True(t, paused)
			on, err = repo.GetAutoRun(ctx, sessionID)
			require.NoError(t, err)
			assert.False(t, on)
			stop1, err := repo.GetAutoRunStopID(ctx, sessionID)
			require.NoError(t, err)
			require.NotEmpty(t, stop1)

			// A second Stop rotates the Stop ID even when already Stop-paused.
			paused, err = repo.PauseAutoRunForStop(ctx, sessionID, true)
			require.NoError(t, err)
			assert.False(t, paused)
			stop2, err := repo.GetAutoRunStopID(ctx, sessionID)
			require.NoError(t, err)
			require.NotEmpty(t, stop2)
			assert.NotEqual(t, stop1, stop2)

			// Stale Stop ID cannot resume the newer Stop.
			resumed, err := repo.ResumeAutoRunAfterStop(ctx, sessionID, stop1)
			require.NoError(t, err)
			assert.False(t, resumed)
			on, err = repo.GetAutoRun(ctx, sessionID)
			require.NoError(t, err)
			assert.False(t, on)

			// Matching Stop ID resumes to ON and clears the ID.
			resumed, err = repo.ResumeAutoRunAfterStop(ctx, sessionID, stop2)
			require.NoError(t, err)
			assert.True(t, resumed)
			on, err = repo.GetAutoRun(ctx, sessionID)
			require.NoError(t, err)
			assert.True(t, on)
			stopID, err = repo.GetAutoRunStopID(ctx, sessionID)
			require.NoError(t, err)
			assert.Empty(t, stopID)

			// Stop with requirePending=false pauses even with an empty queue.
			_, err = repo.DeleteAllBySession(ctx, sessionID)
			require.NoError(t, err)
			paused, err = repo.PauseAutoRunForStop(ctx, sessionID, false)
			require.NoError(t, err)
			assert.True(t, paused)
			stop3, err := repo.GetAutoRunStopID(ctx, sessionID)
			require.NoError(t, err)
			require.NotEmpty(t, stop3)

			// Switch OFF clears Stop ID, and a subsequent Stop keeps it empty.
			require.NoError(t, repo.SetAutoRun(ctx, sessionID, false))
			stopID, err = repo.GetAutoRunStopID(ctx, sessionID)
			require.NoError(t, err)
			assert.Empty(t, stopID)
			paused, err = repo.PauseAutoRunForStop(ctx, sessionID, false)
			require.NoError(t, err)
			assert.False(t, paused)
			stopID, err = repo.GetAutoRunStopID(ctx, sessionID)
			require.NoError(t, err)
			assert.Empty(t, stopID)
			resumed, err = repo.ResumeAutoRunAfterStop(ctx, sessionID, stop3)
			require.NoError(t, err)
			assert.False(t, resumed)
			on, err = repo.GetAutoRun(ctx, sessionID)
			require.NoError(t, err)
			assert.False(t, on)

			// Purge clears Stop ID and leaves Auto-run default ON.
			require.NoError(t, repo.SetAutoRun(ctx, sessionID, true))
			paused, err = repo.PauseAutoRunForStop(ctx, sessionID, false)
			require.NoError(t, err)
			assert.True(t, paused)
			_, err = repo.PurgeSession(ctx, sessionID)
			require.NoError(t, err)
			on, err = repo.GetAutoRun(ctx, sessionID)
			require.NoError(t, err)
			assert.True(t, on)
			stopID, err = repo.GetAutoRunStopID(ctx, sessionID)
			require.NoError(t, err)
			assert.Empty(t, stopID)
		})
	}
}

// @covers AC-UI-MESSAGE-QUEUE-AUTOMATION-CONTROLS-001.12
func TestRepositories_StopPauseTransferSemantics(t *testing.T) {
	cases := []struct {
		name        string
		srcMode     string // "on", "stop", "switch"
		dstMode     string // "on", "stop", "switch"
		wantAutoRun bool
		wantHasID   bool
		wantNewID   bool
	}{
		{name: "on+on", srcMode: "on", dstMode: "on", wantAutoRun: true, wantHasID: false},
		{name: "stop+on", srcMode: "stop", dstMode: "on", wantAutoRun: false, wantHasID: true, wantNewID: true},
		{name: "on+stop", srcMode: "on", dstMode: "stop", wantAutoRun: false, wantHasID: true, wantNewID: true},
		{name: "stop+stop", srcMode: "stop", dstMode: "stop", wantAutoRun: false, wantHasID: true, wantNewID: true},
		{name: "switch+stop", srcMode: "switch", dstMode: "stop", wantAutoRun: false, wantHasID: false},
		{name: "stop+switch", srcMode: "stop", dstMode: "switch", wantAutoRun: false, wantHasID: false},
	}
	for _, factory := range autoRunRepositoryFactories {
		for _, tc := range cases {
			t.Run(factory.name+"/"+tc.name, func(t *testing.T) {
				ctx := context.Background()
				repo := factory.new(t)
				var srcID, dstID string
				apply := func(sessionID, mode string) string {
					switch mode {
					case "stop":
						paused, err := repo.PauseAutoRunForStop(ctx, sessionID, false)
						require.NoError(t, err)
						require.True(t, paused)
						id, err := repo.GetAutoRunStopID(ctx, sessionID)
						require.NoError(t, err)
						return id
					case "switch":
						require.NoError(t, repo.SetAutoRun(ctx, sessionID, false))
					}
					return ""
				}
				srcID = apply("src", tc.srcMode)
				dstID = apply("dst", tc.dstMode)

				require.NoError(t, repo.TransferSession(ctx, "src", "dst"))

				on, err := repo.GetAutoRun(ctx, "dst")
				require.NoError(t, err)
				assert.Equal(t, tc.wantAutoRun, on)
				gotID, err := repo.GetAutoRunStopID(ctx, "dst")
				require.NoError(t, err)
				if tc.wantHasID {
					require.NotEmpty(t, gotID)
					if tc.wantNewID {
						assert.NotEqual(t, srcID, gotID)
						assert.NotEqual(t, dstID, gotID)
					}
				} else {
					assert.Empty(t, gotID)
				}
			})
		}
	}
}

// @covers AC-UI-MESSAGE-QUEUE-AUTOMATION-CONTROLS-001.11
// @covers AC-UI-MESSAGE-QUEUE-AUTOMATION-CONTROLS-001.12
func TestRepositories_StopPauseInsertAndReplayAtomicity(t *testing.T) {
	for _, factory := range autoRunRepositoryFactories {
		t.Run(factory.name, func(t *testing.T) {
			ctx := context.Background()
			repo := factory.new(t)
			const sessionID = "stop-insert-session"
			paused, err := repo.PauseAutoRunForStop(ctx, sessionID, false)
			require.NoError(t, err)
			require.True(t, paused)
			stopID, err := repo.GetAutoRunStopID(ctx, sessionID)
			require.NoError(t, err)
			require.NotEmpty(t, stopID)

			msg := &QueuedMessage{
				SessionID: sessionID, TaskID: "task-1", Content: "follow-up", QueuedBy: QueuedByUser,
				ResumeStopID: stopID,
			}
			encoded, err := json.Marshal(msg)
			require.NoError(t, err)
			assert.NotContains(t, string(encoded), stopID, "ResumeStopID must never be serialized")

			require.NoError(t, repo.Insert(ctx, msg, 10))
			on, err := repo.GetAutoRun(ctx, sessionID)
			require.NoError(t, err)
			assert.True(t, on)
			gotID, err := repo.GetAutoRunStopID(ctx, sessionID)
			require.NoError(t, err)
			assert.Empty(t, gotID)

			// A restart pause (PauseAutoRunIfPending) leaves Stop ID empty.
			paused, err = repo.PauseAutoRunIfPending(ctx, sessionID)
			require.NoError(t, err)
			assert.True(t, paused)
			gotID, err = repo.GetAutoRunStopID(ctx, sessionID)
			require.NoError(t, err)
			assert.Empty(t, gotID)
			resumed, err := repo.ResumeAutoRunAfterStop(ctx, sessionID, stopID)
			require.NoError(t, err)
			assert.False(t, resumed)
		})
	}
}

// @covers AC-UI-MESSAGE-QUEUE-AUTOMATION-CONTROLS-001.12
func TestSQLiteRepository_AdmitQueueMessageReplayAfterNewerStop(t *testing.T) {
	ctx := context.Background()
	repo := newTestSQLiteRepo(t)
	service := NewService(repo, DefaultMaxPerSession, logger.Default())
	identity := QueueSessionIdentity{TaskID: "task-1", SessionID: "s-replay", SessionIncarnationID: "inc-1"}

	require.NoError(t, repo.InsertForSession(ctx, identity, &QueuedMessage{
		SessionID: identity.SessionID, TaskID: identity.TaskID, Content: "A", QueuedBy: QueuedByUser,
	}, 10))
	paused, err := repo.PauseAutoRunForStopForSession(ctx, identity, true)
	require.NoError(t, err)
	require.True(t, paused)
	stop1, err := repo.GetAutoRunStopID(ctx, identity.SessionID)
	require.NoError(t, err)
	require.NotEmpty(t, stop1)

	// First admission resumes the queue.
	_, replayed, err := service.QueueMessageWithMetadataForSessionWithClientQueueID(
		WithResumeStopID(ctx, stop1), identity, "cid-1", "B", "", QueuedByUser, false, nil, nil, nil,
	)
	require.NoError(t, err)
	require.False(t, replayed)
	on, err := repo.GetAutoRun(ctx, identity.SessionID)
	require.NoError(t, err)
	assert.True(t, on)

	// Newer Stop pauses again.
	paused, err = repo.PauseAutoRunForStopForSession(ctx, identity, true)
	require.NoError(t, err)
	require.True(t, paused)
	stop2, err := repo.GetAutoRunStopID(ctx, identity.SessionID)
	require.NoError(t, err)
	require.NotEqual(t, stop1, stop2)

	// Replay with stop1 or stop2 inserts nothing and leaves Auto-run OFF.
	_, replayed, err = service.QueueMessageWithMetadataForSessionWithClientQueueID(
		WithResumeStopID(ctx, stop2), identity, "cid-1", "B", "", QueuedByUser, false, nil, nil, nil,
	)
	require.NoError(t, err)
	require.True(t, replayed)
	on, err = repo.GetAutoRun(ctx, identity.SessionID)
	require.NoError(t, err)
	assert.False(t, on)
	gotID, err := repo.GetAutoRunStopID(ctx, identity.SessionID)
	require.NoError(t, err)
	assert.Equal(t, stop2, gotID)
}
