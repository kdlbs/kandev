package backendapp

import (
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/lifecycle"
	"github.com/kdlbs/kandev/apps/backend/internal/clarification"
	"github.com/kdlbs/kandev/apps/backend/internal/common/config"
	"github.com/kdlbs/kandev/apps/backend/internal/db"
	"github.com/kdlbs/kandev/apps/backend/internal/events/bus"
	gateways "github.com/kdlbs/kandev/apps/backend/internal/gateway/websocket"
	"github.com/kdlbs/kandev/apps/backend/internal/startup"
	"github.com/kdlbs/kandev/apps/backend/internal/system/sessioncapacity"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	ws "github.com/kdlbs/kandev/apps/backend/pkg/websocket"
	"github.com/stretchr/testify/require"
)

func TestInboxToggleControlsUnansweredMCPAndDuplicateMerge(t *testing.T) {
	t.Run("off", func(t *testing.T) { checkUnansweredInboxWiring(t, false) })
	t.Run("on", func(t *testing.T) { checkUnansweredInboxWiring(t, true) })
}

func checkUnansweredInboxWiring(t *testing.T, enabled bool) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	harness := newBootStateTestHarness(t)
	log := newTestLogger()
	ctx := startup.WithReporter(t.Context(), startup.New(log))
	cfg := &config.Config{HomeDir: t.TempDir(), Features: config.FeaturesConfig{NeedsYouInbox: enabled}}
	eventBus := bus.NewMemoryEventBus(log)
	lifecycleMgr := lifecycle.NewManager(nil, eventBus, nil, nil, nil, nil, lifecycle.ExecutorFallbackDeny, cfg.HomeDir, log)
	registerMCPStopTestCleanup(t, "lifecycle manager", lifecycleMgr.Stop)

	orchestratorSvc, creator, err := provideOrchestrator(
		ctx, cfg, log, db.NewPool(harness.db, harness.db), eventBus,
		harness.taskRepo, harness.taskSvc, nil, nil, harness.userSvc, lifecycleMgr,
		nil, harness.workflowSvc, nil, nil, nil, nil, nil, nil, sessioncapacity.Environment{}, nil,
	)
	require.NoError(t, err)

	require.NoError(t, harness.taskRepo.CreateWorkspace(ctx, &models.Workspace{ID: "ws-inbox", Name: "Inbox"}))
	askedAt := time.Now().UTC().Add(-time.Hour)
	oldPendingID := seedInboxAnswerableBundle(t, harness.taskRepo, 1, "ws-inbox", askedAt)
	activePendingID := seedInboxAnswerableBundle(t, harness.taskRepo, 2, "ws-inbox", askedAt)
	supersedingTurn := &models.Turn{
		ID: "superseding-turn", TaskSessionID: "session-inbox-1", TaskID: "task-inbox-1",
		StartedAt: askedAt.Add(time.Minute),
	}
	require.NoError(t, harness.taskRepo.CreateTurn(ctx, supersedingTurn))

	gateway := gateways.NewGateway(log)
	store := clarification.NewStore(time.Minute)
	resolver := clarification.NewResolver(store, harness.taskRepo, creator, harness.taskSvc, nil, eventBus, nil, log)
	registerMCPAndDebugRoutes(routeParams{
		ctx: ctx, router: gin.New(), gateway: gateway, log: log, features: cfg.Features,
		lifecycleMgr: lifecycleMgr, taskSvc: harness.taskSvc, taskRepo: harness.taskRepo,
		orchestratorSvc: orchestratorSvc, msgCreator: creator, eventBus: eventBus,
		services: &Services{Workflow: harness.workflowSvc},
		addCleanup: func(cleanup func() error) {
			registerMCPStopTestCleanup(t, "MCP composition service", cleanup)
		},
	}, nil, store, nil, resolver, nil, nil)

	request, err := ws.NewRequest("pending-questions", ws.ActionMCPListPendingQuestions, map[string]any{
		"include_unanswered": true, "workspace_id": "ws-inbox",
	})
	require.NoError(t, err)
	response, err := gateway.Dispatcher.Dispatch(ctx, request)
	require.NoError(t, err)
	require.Equal(t, ws.MessageTypeResponse, response.Type, "payload=%s", response.Payload)
	var listed struct {
		Bundles []struct {
			PendingID string `json:"pending_id"`
			State     string `json:"state"`
		} `json:"bundles"`
	}
	require.NoError(t, response.ParsePayload(&listed))

	_, err = creator.CreateClarificationRequestMessages(ctx, "task-inbox-1", "session-inbox-1",
		"replacement", []clarification.Question{{ID: "q1", Prompt: "prompt"}}, "")
	require.NoError(t, err)
	old, err := harness.taskRepo.FindMessagesByPendingID(ctx, oldPendingID)
	require.NoError(t, err)
	require.Len(t, old, 1)
	if enabled {
		require.Len(t, listed.Bundles, 2)
		require.Equal(t, oldPendingID, listed.Bundles[0].PendingID)
		require.Equal(t, "unanswered", listed.Bundles[0].State)
		require.Equal(t, "replacement", old[0].Metadata[models.ClarificationMetaMergedInto])
	} else {
		require.Len(t, listed.Bundles, 1)
		require.Equal(t, activePendingID, listed.Bundles[0].PendingID)
		require.NotContains(t, string(response.Payload), `"state"`)
		require.NotContains(t, old[0].Metadata, models.ClarificationMetaMergedInto)
	}
}
