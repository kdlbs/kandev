package lifecycle

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/task/models"
)

func TestRemoteContinuitySpritesGuardedResume(t *testing.T) {
	ctx := WithResumeAttemptID(context.Background(), "explicit")
	record := &models.ExecutorRunning{TaskID: "task", SessionID: "session", AgentExecutionID: "old", Runtime: agentruntime.RuntimeSprites}
	owner := &RemoteRecoverySnapshot{SessionState: models.TaskSessionStateWaitingForInput, TaskEnvironmentID: "env"}
	req := &LaunchRequest{RecoveryAction: spriteResumeAction, TaskID: "task", SessionID: "session", TaskEnvironmentID: "env", PreviousExecutionID: "old", ACPSessionID: "native", StartAgent: true}
	require.True(t, idleSpriteResumeMatches(ctx, req, record, owner))
	require.False(t, idleSpriteResumeMatches(context.Background(), req, record, owner))
	focused := *req
	focused.RecoveryAction = ""
	require.True(t, idleSpriteResumeMatches(WithSpriteFocusExecution(ctx, "old"), &focused, record, owner))
	require.False(t, idleSpriteResumeMatches(WithSpriteFocusExecution(ctx, "other"), &focused, record, owner))
	require.False(t, idleSpriteResumeMatches(WithSpriteFocusExecution(context.Background(), "old"), &focused, record, owner))
	for name, change := range map[string]func(*LaunchRequest){
		"automatic":           func(r *LaunchRequest) { r.RecoveryAction = "" },
		"another execution":   func(r *LaunchRequest) { r.PreviousExecutionID = "different" },
		"another environment": func(r *LaunchRequest) { r.TaskEnvironmentID = "different" },
		"replay":              func(r *LaunchRequest) { r.TaskDescription = "prompt" },
		"fresh":               func(r *LaunchRequest) { r.ReplaceNativeConversation = true },
		"pending":             func(r *LaunchRequest) { r.InitialDeliverySubmissionID = "queued" },
		"no native":           func(r *LaunchRequest) { r.ACPSessionID = "" },
	} {
		r := *req
		change(&r)
		require.False(t, idleSpriteResumeMatches(ctx, &r, record, owner), name)
	}
	owner.RecoverableDeliveryPending = true
	require.False(t, idleSpriteResumeMatches(ctx, req, record, owner))
	owner.RecoverableDeliveryPending = false
	owner.SessionState = models.TaskSessionStateRunning
	require.False(t, idleSpriteResumeMatches(ctx, req, record, owner))
}

func TestRemoteContinuitySpritesGuardedOwnerTransition(t *testing.T) {
	record := &models.ExecutorRunning{TaskID: "task", SessionID: "session", AgentExecutionID: "old", Runtime: agentruntime.RuntimeSprites}
	before := &RemoteRecoverySnapshot{TaskID: "task", SessionID: "session", AgentExecutionID: "old", Runtime: string(agentruntime.RuntimeSprites), SessionState: models.TaskSessionStateWaitingForInput, TaskEnvironmentID: "env"}
	current := *before
	current.SessionState = models.TaskSessionStateStarting
	require.True(t, sameStartingSpriteOwner(before, &current, record))
	require.Equal(t, models.TaskSessionStateWaitingForInput, before.SessionState)
	current.RouteGeneration++
	require.False(t, sameStartingSpriteOwner(before, &current, record))
	current.RouteGeneration--
	current.RecoverableDeliveryPending = true
	require.False(t, sameStartingSpriteOwner(before, &current, record))
	current.RecoverableDeliveryPending = false
	before.SessionState = models.TaskSessionStateRunning
	require.False(t, sameStartingSpriteOwner(before, &current, record))
}

func TestConfirmIdleControllerLossResolvesLegacyBackendAndRejectsMismatches(t *testing.T) {
	for _, test := range []struct {
		name             string
		savedBackend     string
		requestBackend   string
		providerBackend  string
		wantBackendReads int32
		wantCommandProbe int32
	}{
		{
			name:             "legacy owner resolves matching provider backend",
			providerBackend:  string(spriteBackendV1),
			wantBackendReads: 1,
			wantCommandProbe: 1,
		},
		{
			name:             "saved backend resolves when request omits optional binding",
			savedBackend:     string(spriteBackendV1),
			providerBackend:  string(spriteBackendV1),
			wantBackendReads: 1,
			wantCommandProbe: 1,
		},
		{
			name:             "request backend resolves when legacy record omits binding",
			requestBackend:   string(spriteBackendV1),
			providerBackend:  string(spriteBackendV1),
			wantBackendReads: 1,
			wantCommandProbe: 1,
		},
		{
			name:             "saved and request bindings disagree",
			savedBackend:     string(spriteBackendV1),
			requestBackend:   string(spriteBackendV2),
			providerBackend:  string(spriteBackendV1),
			wantBackendReads: 0,
			wantCommandProbe: 0,
		},
		{
			name:             "provider backend differs from saved binding",
			savedBackend:     string(spriteBackendV1),
			requestBackend:   string(spriteBackendV1),
			providerBackend:  string(spriteBackendV2),
			wantBackendReads: 1,
			wantCommandProbe: 0,
		},
		{
			name:             "provider backend differs from request-only binding",
			requestBackend:   string(spriteBackendV2),
			providerBackend:  string(spriteBackendV1),
			wantBackendReads: 1,
			wantCommandProbe: 0,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			var backendReads atomic.Int32
			var commandProbes atomic.Int32
			var authorized atomic.Bool
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				if req.Method == http.MethodGet && req.URL.Path == "/v1/sprites/review-sprite" {
					backendReads.Add(1)
					authorized.Store(req.Header.Get("Authorization") == "Bearer fixture-token")
					w.Header().Set("Content-Type", "application/json")
					_, _ = w.Write([]byte(`{"name":"review-sprite","backend":"` + test.providerBackend + `"}`))
					return
				}
				commandProbes.Add(1)
				http.Error(w, "denied", http.StatusForbidden)
			}))
			defer server.Close()

			metadata := func(backend string) map[string]interface{} {
				values := map[string]interface{}{
					"env_secret_id_SPRITES_API_TOKEN": "review",
					MetadataKeySpriteName:             "review-sprite",
					MetadataKeyDurableJournalOwnerID:  "journal-owner",
					MetadataKeyDurableJournalPath:     "/workspace/journal",
				}
				if backend != "" {
					values[MetadataKeySpriteBackend] = backend
				}
				return values
			}
			runtime := newTestSpritesExecutor(&mockSecretStore{store: map[string]string{"review": "fixture-token"}})
			runtime.spriteAPIBaseURL = server.URL
			runtime.agentctlPort = 9999
			runtime.tokens["execution"] = "fixture-token"
			record := &models.ExecutorRunning{
				TaskID: "task", SessionID: "session", AgentExecutionID: "execution",
				Runtime: agentruntime.RuntimeSprites, Metadata: metadata(test.savedBackend),
			}
			request := &LaunchRequest{Metadata: metadata(test.requestBackend)}

			require.False(t, runtime.confirmIdleControllerLoss(context.Background(), record, request))
			require.Equal(t, test.wantBackendReads, backendReads.Load())
			require.Equal(t, test.wantCommandProbe, commandProbes.Load())
			if test.wantBackendReads > 0 {
				require.True(t, authorized.Load(), "backend resolution must use the saved authenticated token")
			}
		})
	}
}
