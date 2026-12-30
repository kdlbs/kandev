package lifecycle

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

// @covers AC-TASKS-STEP-AUTHORITY-001.2
func TestSetWorkflowInvocationIDAfterReadoptionLoadOnly(t *testing.T) {
	mgr := newTestManager(t)
	mgr.profileResolver = &restartProfileResolver{profile: &AgentProfileInfo{
		ProfileID: "profile-1", AgentName: "auggie",
	}}
	mgr.SetMCPSelectionStateRepository(newSessionMCPStateFake())
	var reads atomic.Int32
	mock := newRestartMockAgentctlServer(t, false, false, func(w http.ResponseWriter, _ *http.Request) {
		reads.Add(1)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"instance_id": "execution-1", "session_id": "session-1", "native_session_id": "acp-session-1",
			"agent_status": "running", "supports_session_resume": false, "supports_session_load": true,
		})
	})
	mock.supportsSessionLoad = true
	mock.workflowEndpointConnected = true
	client := createTestClient(t, mock.server.URL)
	t.Cleanup(client.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	require.NoError(t, client.StreamUpdates(ctx, func(agentctl.AgentEvent) {}, nil, nil))

	execution := newSessionMCPExecution(client)
	execution.AgentCommand = "auggie"
	execution.AgentArgs = []string{"--model", "test"}
	execution.setSessionInitialized(true)
	require.NoError(t, mgr.executionStore.Add(execution))

	require.NoError(t, mgr.SetWorkflowInvocationID(ctx, execution.ID, "turn-load-only"))
	require.Equal(t, "acp-session-1", execution.ACPSessionID())
	require.Equal(t, "turn-load-only", execution.workflowInvocationAttachedID())
	require.Equal(t, []string{"agent-stop", "configure", "start"}, mock.getHTTPActions())
	loads := mock.getSessionLoadRequests()
	require.Len(t, loads, 1)
	require.Equal(t, "acp-session-1", loads[0].SessionID)
	require.Equal(t, "turn-load-only", loads[0].WorkflowInvocationID)
	require.True(t, loads[0].RequireWorkflowEndpointConnected)
	wsActions := mock.getWSActions()
	probeIndex := slices.Index(wsActions, "agent.replacement.probe")
	loadIndex := slices.Index(wsActions, "agent.session.load")
	require.NotEqual(t, -1, probeIndex, "load-only replacement must check earlier-turn work")
	require.NotEqual(t, -1, loadIndex)
	require.Less(t, probeIndex, loadIndex)
	require.EqualValues(t, 1, reads.Load())
	require.Greater(t, slices.Index(wsActions, "agent.initialize"), probeIndex)
	require.Zero(t, countWSSessionNew(wsActions))
}

func TestSetWorkflowInvocationIDAfterReadoptionResume(t *testing.T) {
	var reads atomic.Int32
	mock := newRestartMockAgentctlServer(t, false, false, func(w http.ResponseWriter, _ *http.Request) {
		reads.Add(1)
		_, _ = w.Write([]byte(`{"instance_id":"execution-1","session_id":"session-1","native_session_id":"acp-session-1","agent_status":"running","supports_session_resume":true,"supports_session_load":false}`))
	})
	mgr, execution, ctx := readyReadoptedExecution(t, mock, "auggie")
	for _, turn := range []string{"resume-first", "resume-second"} {
		require.NoError(t, mgr.SetWorkflowInvocationID(ctx, execution.ID, turn))
		require.Equal(t, turn, execution.workflowInvocationAttachedID())
		require.Equal(t, "acp-session-1", execution.ACPSessionID())
	}
	require.EqualValues(t, 1, reads.Load())
	require.Empty(t, mock.getHTTPActions())
	require.Equal(t, []string{"agent.session.resume", "agent.session.resume"}, mock.getWSActions())
}

func TestSetWorkflowInvocationIDUnknownCapabilities(t *testing.T) {
	const declined = `{"instance_id":"execution-1","session_id":"session-1","native_session_id":"acp-session-1","agent_status":"running","supports_session_resume":false,"supports_session_load":false}`
	for _, tc := range []struct {
		name, initial, agent string
		reason               string
		initialized          bool
	}{
		{name: "both absent", initial: strings.Split(declined, `,"supports_session_resume"`)[0] + "}"},
		{name: "resume absent", initial: strings.Replace(declined, `"supports_session_resume":false,`, "", 1)},
		{name: "load absent", initial: strings.Replace(declined, `,"supports_session_load":false`, "", 1)},
		{name: "native mismatch", initial: strings.Replace(declined, "acp-session-1", "unknown", 1)},
		{name: "owner mismatch", initial: strings.Replace(declined, `"session_id":"session-1"`, `"session_id":"other"`, 1)},
		{name: "instance mismatch", initial: strings.Replace(declined, "execution-1", "other", 1)},
		{name: "generation mismatch", initial: strings.Replace(declined, `"agent_status"`, `"incarnation_id":"incarnation-1","harness_generation":2,"agent_status"`, 1)},
		{name: "stopped", initial: strings.Replace(declined, "running", "stopped", 1)},
		{name: "HTTP failure"},
		{name: "timeout"},
		{name: "known decline", initial: declined, reason: models.WorkflowEndpointReasonUnsupported},
		{name: "load cannot replace Codex resume", initial: strings.Replace(declined, `"supports_session_load":false`, `"supports_session_load":true`, 1), agent: "codex-acp", reason: models.WorkflowEndpointReasonUnsupported},
		{name: "load without native restore", initial: strings.Replace(declined, `"supports_session_load":false`, `"supports_session_load":true`, 1), agent: "droid-acp", reason: models.WorkflowEndpointReasonUnsupported},
		{name: "initialized decline", initialized: true, reason: models.WorkflowEndpointReasonUnsupported},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var reads atomic.Int32
			mock := newRestartMockAgentctlServer(t, false, false, func(w http.ResponseWriter, r *http.Request) {
				response := strings.Replace(declined, `"supports_session_resume":false`, `"supports_session_resume":true`, 1)
				if reads.Add(1) == 1 {
					if tc.name == "timeout" {
						<-r.Context().Done()
						return
					}
					response = tc.initial
				}
				if tc.name == "generation mismatch" && reads.Load() > 1 {
					response = strings.Replace(response, `"agent_status"`, `"incarnation_id":"incarnation-1","harness_generation":1,"agent_status"`, 1)
				}

				if response == "" {
					w.WriteHeader(http.StatusServiceUnavailable)
					return
				}
				_, _ = w.Write([]byte(response))
			})
			agent := tc.agent
			if agent == "" {
				agent = "auggie"
			}
			mgr, execution, ctx := readyReadoptedExecution(t, mock, agent)
			if tc.name == "generation mismatch" {
				execution.DeliveryIncarnationID = "incarnation-1"
				execution.DeliveryHarnessGeneration = 1
			}

			if tc.initialized {
				_, err := execution.currentAgentCtlClient().Initialize(ctx, "kandev", "1")
				require.NoError(t, err)
			}
			reason := tc.reason
			if reason == "" {
				reason = models.WorkflowEndpointReasonUnverified
			}
			requireUnattachedReason(t, mgr.SetWorkflowInvocationID(ctx, execution.ID, "first"), reason)
			retryErr := mgr.SetWorkflowInvocationID(ctx, execution.ID, "retry")
			wantReads := 1
			if reason == models.WorkflowEndpointReasonUnverified {
				require.NoError(t, retryErr)
				require.Equal(t, "retry", execution.workflowInvocationAttachedID())
				wantReads = 2
			} else {
				requireUnattachedReason(t, retryErr, models.WorkflowEndpointReasonUnsupported)
				if tc.initialized {
					wantReads = 0
				}
			}
			require.EqualValues(t, wantReads, reads.Load())
			require.Empty(t, mock.getHTTPActions())
			require.NotContains(t, mock.getWSActions(), "agent.replacement.probe")
		})
	}
}

func requireUnattachedReason(t *testing.T, err error, reason string) {
	t.Helper()
	var unattached *WorkflowEndpointUnattachedError
	require.ErrorAs(t, err, &unattached)
	require.Equal(t, reason, unattached.Reason)
}

func readyReadoptedExecution(t *testing.T, mock *restartMockAgentctlServer, agentName string) (*Manager, *AgentExecution, context.Context) {
	t.Helper()
	mgr := newTestManager(t)
	mgr.profileResolver = &restartProfileResolver{profile: &AgentProfileInfo{ProfileID: "profile-1", AgentName: agentName}}
	mgr.SetMCPSelectionStateRepository(newSessionMCPStateFake())
	client := createTestClient(t, mock.server.URL)
	t.Cleanup(client.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	t.Cleanup(cancel)
	require.NoError(t, client.StreamUpdates(ctx, func(agentctl.AgentEvent) {}, nil, nil))
	execution := newSessionMCPExecution(client)
	execution.setSessionInitialized(true)
	require.NoError(t, mgr.executionStore.Add(execution))
	return mgr, execution, ctx
}
