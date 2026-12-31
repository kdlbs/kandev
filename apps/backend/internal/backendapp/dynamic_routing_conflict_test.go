package backendapp

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agent/runtime"
	dynamicruntime "github.com/kandev/kandev/internal/agent/runtime/dynamic"
	"github.com/kandev/kandev/internal/agent/runtime/routingpolicy"
	settings "github.com/kandev/kandev/internal/agent/settings/models"
	settingsstore "github.com/kandev/kandev/internal/agent/settings/store"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/orchestrator"
	"github.com/kandev/kandev/internal/task/models"
	taskrepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	taskservice "github.com/kandev/kandev/internal/task/service"
	"github.com/stretchr/testify/require"
)

func TestDynamicRouteActionCandidateSwitchConflictRequiresRecovery(t *testing.T) {
	for _, scenario := range []string{"revision_conflict", "cancellation", "successful_launch"} {
		t.Run(scenario, func(t *testing.T) {
			ctx := context.Background()
			_, profiles, repo := openTasklessDynamicRepo(t)
			seedDynamicRouteActionConflictFixture(t, profiles, repo)
			resolver := newDynamicRouteActionConflictResolver(t, profiles, repo)

			launcherCalls := 0
			launcher := func(launchCtx context.Context, sessionID string) error {
				launcherCalls++
				if scenario == "successful_launch" {
					persisted, err := repo.GetTaskSession(launchCtx, sessionID)
					require.NoError(t, err)
					effective, _ := models.LoadEffectiveSessionRuntimeConfig(persisted)
					require.Equal(t, "plan", effective.Mode,
						"the successor profile mode must win before launch: metadata=%#v effective=%+v",
						persisted.Metadata, effective)
					require.Equal(t, "model-a", effective.Model, "the explicit model override survives the switch")
					require.Equal(t, "high", effective.ConfigOptions["effort"], "explicit ACP options survive the switch")
				}
				return nil
			}
			log := logger.Default()
			taskSvc := taskservice.NewService(taskservice.Repos{Tasks: repo, Sessions: repo}, nil, log, taskservice.RepositoryDiscoveryConfig{})
			eventBus := bus.NewMemoryEventBus(log)
			orchestratorSvc := orchestrator.NewService(
				orchestrator.DefaultServiceConfig(), eventBus, nil,
				&taskRepositoryAdapter{repo: repo, svc: taskSvc}, repo, nil, nil, nil, log,
			)
			t.Cleanup(func() { _ = orchestratorSvc.Stop() })
			orchestratorSvc.SetProfileExecutionResolver(resolver)
			persister := func(
				ctx context.Context,
				session *models.TaskSession,
				previousProfileID string,
				expectedState models.TaskSessionState,
				expectedUpdatedAt time.Time,
			) (bool, error) {
				require.Equal(t, "concrete-profile", previousProfileID, "the persister must receive the prior concrete profile")
				route, err := repo.LoadRouteState(ctx, session.ID)
				require.NoError(t, err)
				require.NotNil(t, route)
				require.Equal(t, int64(2), route.Generation, "the resolver must claim the successor before the session write")
				require.Equal(t, "candidate-b", route.ExecutionProfileID)
				var held int
				require.NoError(t, repo.DB().QueryRow(`SELECT COUNT(*) FROM task_runtime_creations WHERE session_id = ?`, session.ID).Scan(&held))
				require.Equal(t, 1, held, "a claimed route must hold its task until the session records it")

				switch scenario {
				case "revision_conflict":
					require.NoError(t, repo.SetSessionMetadataKey(
						ctx, session.ID, models.SessionMetaKeyRuntimeConfig, map[string]interface{}{"model": "old-model"},
					))
				case "cancellation":
					latest, err := repo.GetTaskSession(ctx, session.ID)
					require.NoError(t, err)
					latest.State = models.TaskSessionStateCancelled
					require.NoError(t, repo.UpdateTaskSession(ctx, latest))
				}
				return orchestratorSvc.PersistDynamicCandidateSwitch(
					ctx, session, previousProfileID, expectedState, expectedUpdatedAt,
				)
			}

			handler := dynamicRouteActionHandler(repo, profiles, resolver, persister, launcher)
			result, err := handler(ctx, orchestrator.RouteActionRequest{
				SessionID: "session-conflict", Action: orchestrator.RouteActionTryNext, ExpectedGeneration: 1,
			})

			if scenario == "successful_launch" {
				require.NoError(t, err)
				require.NotNil(t, result)
				require.Equal(t, 1, launcherCalls)
				require.Equal(t, "candidate-b", result.ExecutionProfileID)
				persisted, getErr := repo.GetTaskSession(ctx, "session-conflict")
				require.NoError(t, getErr)
				require.Equal(t, "candidate-b", persisted.ExecutionProfileID)
				require.Equal(t, int64(2), persisted.RouteGeneration)
				return
			}

			var conflict *orchestrator.RouteActionConflictError
			require.ErrorAs(t, err, &conflict)
			require.Nil(t, result)
			require.Equal(t, "action_required", conflict.Result.State)
			require.Equal(t, int64(2), conflict.Result.RouteGeneration)
			require.Equal(t, "candidate-b", conflict.Result.ExecutionProfileID)
			require.Zero(t, launcherCalls, "a session projection conflict must not launch the successor")

			persisted, getErr := repo.GetTaskSession(ctx, "session-conflict")
			require.NoError(t, getErr)
			if scenario == "revision_conflict" {
				require.Equal(t, map[string]interface{}{"model": "old-model"}, persisted.Metadata[models.SessionMetaKeyRuntimeConfig])
				require.Equal(t, models.TaskSessionStateWaitingForInput, persisted.State)
			} else {
				require.Equal(t, models.TaskSessionStateCancelled, persisted.State)
			}
		})
	}
}

func TestDynamicRouteActionStopsAndRetriesCandidateLessRoute(t *testing.T) {
	ctx := context.Background()
	_, profiles, repo := openTasklessDynamicRepo(t)
	seedDynamicRouteActionConflictFixture(t, profiles, repo)
	session, err := repo.GetTaskSession(ctx, "session-conflict")
	require.NoError(t, err)
	session.ExecutionProfileID = ""
	session.RouteState = "waiting"
	session.RouteGeneration = 1
	require.NoError(t, repo.UpdateTaskSession(ctx, session))
	require.NoError(t, repo.SaveRouteState(ctx, dynamicruntime.RouteState{
		SessionID: "session-conflict", LogicalProfileID: "profile-dynamic", Generation: 1,
		ProfileVersion: 2, Status: "waiting", UpdatedAt: time.Now().UTC(),
	}))
	resolver := newDynamicRouteActionConflictResolver(t, profiles, repo)
	handler := dynamicRouteActionHandler(repo, profiles, resolver, nil)

	stopped, err := handler(ctx, orchestrator.RouteActionRequest{
		SessionID: "session-conflict", Action: orchestrator.RouteActionStop, ExpectedGeneration: 1,
	})
	require.NoError(t, err)
	require.NotNil(t, stopped)
	require.Empty(t, stopped.ExecutionProfileID)
	require.Equal(t, "action_required", stopped.State)

	retried, err := handler(ctx, orchestrator.RouteActionRequest{
		SessionID: "session-conflict", Action: orchestrator.RouteActionRetry, ExpectedGeneration: 1,
	})
	require.NoError(t, err)
	require.NotNil(t, retried)
	require.NotEmpty(t, retried.ExecutionProfileID)
	require.Equal(t, int64(2), retried.RouteGeneration)
}

func seedDynamicRouteActionConflictFixture(
	t *testing.T,
	profiles settingsstore.Repository,
	repo *taskrepo.Repository,
) {
	t.Helper()
	ctx := context.Background()
	require.NoError(t, profiles.CreateAgentProfile(ctx, &settings.AgentProfile{
		ID: "candidate-b", AgentID: "next-agent", Name: "Second", Enabled: true,
	}))
	dynamicProfiles := profiles.(settingsstore.DynamicProfileRepository)
	policyJSON, err := json.Marshal(routingpolicy.DefaultDocument())
	require.NoError(t, err)
	require.NoError(t, dynamicProfiles.UpdateDynamicAgentProfile(
		ctx,
		&settings.DynamicAgentProfile{ProfileID: "profile-dynamic"},
		1,
		[]settings.DynamicAgentRoute{
			{DynamicProfileID: "profile-dynamic", ExecutionProfileID: "concrete-profile", Enabled: true, RulesJSON: string(policyJSON)},
			{DynamicProfileID: "profile-dynamic", ExecutionProfileID: "candidate-b", Enabled: true, Position: 1},
		},
	))
	require.NoError(t, repo.CreateWorkspace(ctx, &models.Workspace{ID: "workspace-conflict", Name: "Workspace"}))
	require.NoError(t, repo.CreateWorkflow(ctx, &models.Workflow{
		ID: "workflow-conflict", WorkspaceID: "workspace-conflict", Name: "Workflow",
	}))
	require.NoError(t, repo.CreateTask(ctx, &models.Task{
		ID: "task-conflict", WorkspaceID: "workspace-conflict", WorkflowID: "workflow-conflict", Title: "Task", Priority: "medium",
	}))
	now := time.Now().UTC()
	require.NoError(t, repo.CreateTaskSession(ctx, &models.TaskSession{
		ID: "session-conflict", TaskID: "task-conflict", State: models.TaskSessionStateWaitingForInput,
		AgentProfileID: "profile-dynamic", ExecutionProfileID: "concrete-profile", RouteGeneration: 1,
		AgentProfileSnapshot: map[string]interface{}{"mode": "plan"},
		Metadata: map[string]interface{}{
			models.SessionMetaKeySessionMode: "build",
			models.SessionMetaKeyRuntimeConfigOverrides: models.SessionRuntimeConfig{
				Mode: "build", Model: "model-a", ConfigOptions: map[string]string{"effort": "high"},
			},
		},
		StartedAt: now, UpdatedAt: now,
	}))
	require.NoError(t, repo.SaveRouteState(ctx, dynamicruntime.RouteState{
		SessionID: "session-conflict", LogicalProfileID: "profile-dynamic", ExecutionProfileID: "concrete-profile",
		Generation: 1, ProfileVersion: 2, Status: "active", UpdatedAt: now,
	}))
}

func newDynamicRouteActionConflictResolver(
	t *testing.T,
	profiles settingsstore.Repository,
	repo *taskrepo.Repository,
) *runtime.ProfileExecutionResolver {
	t.Helper()
	engine := dynamicruntime.NewEngine(dynamicruntime.WithPersistence(repo), dynamicruntime.WithStateLoader(repo))
	return runtime.NewProfileExecutionResolver(profiles, engine, true)
}

// A route action of a task that stays must not depend on its reservation.
func TestDynamicRouteActionContinuesWithoutAReservation(t *testing.T) {
	_, profiles, repo := openTasklessDynamicRepo(t)
	seedDynamicRouteActionConflictFixture(t, profiles, repo)
	var sessionID string
	require.NoError(t, repo.DB().QueryRow(`SELECT id FROM task_sessions LIMIT 1`).Scan(&sessionID))
	_, err := repo.DB().Exec(`CREATE TRIGGER refuse BEFORE INSERT ON task_runtime_creations BEGIN SELECT RAISE(ABORT, 'reservation unavailable'); END`)
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(context.Background())
	held, release, err := holdDynamicRouteActionTask(ctx, repo, sessionID)
	require.NoError(t, err)
	require.NoError(t, held.Err())
	release()
	cancel()
	_, _, err = holdDynamicRouteActionTask(ctx, repo, sessionID)
	require.Error(t, err)
}
