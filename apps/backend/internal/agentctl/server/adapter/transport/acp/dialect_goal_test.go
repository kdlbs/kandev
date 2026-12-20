package acp

import (
	"context"
	"encoding/json"
	"testing"

	acpsdk "github.com/coder/acp-go-sdk"
	"github.com/stretchr/testify/require"
)

type goalTestAgent struct {
	sessionRequestCaptureAgent
	response acpsdk.InitializeResponse
}

func (f *goalTestAgent) Initialize(context.Context, acpsdk.InitializeRequest) (acpsdk.InitializeResponse, error) {
	return f.response, nil
}

func goalBridge(name string) *goalTestAgent {
	return &goalTestAgent{response: acpsdk.InitializeResponse{
		ProtocolVersion:   acpsdk.ProtocolVersionNumber,
		AgentInfo:         &acpsdk.Implementation{Name: name, Version: "0.109.0"},
		AgentCapabilities: acpsdk.AgentCapabilities{LoadSession: true},
		Meta: map[string]any{"jetbrains": map[string]any{"air": map[string]any{
			"version": 1, "goal": map[string]any{"version": 1, "controlMethod": "_session/goal", "actions": []string{"set", "clear"}},
		}}},
	}}
}

func goalEventMeta(t *testing.T, a *Adapter, wire string) map[string]any {
	t.Helper()
	var n acpsdk.SessionNotification
	require.NoError(t, json.Unmarshal([]byte(`{"sessionId":"s1","update":{"sessionUpdate":"session_info_update","_meta":`+wire+`}}`), &n))
	before, err := json.Marshal(n.Update.SessionInfoUpdate.Meta)
	require.NoError(t, err)
	e := a.convertNotification(n)
	require.NotNil(t, e)
	after, err := json.Marshal(n.Update.SessionInfoUpdate.Meta)
	require.NoError(t, err)
	require.Equal(t, before, after)
	return e.SessionMeta
}

func TestCodexGoalSnapshot(t *testing.T) {
	a := connectTestAgent(t, codexAgentID, goalBridge("@agentclientprotocol/codex-acp"))
	initializeTestAgent(t, a)
	meta := goalEventMeta(t, a, `{"titleTag":true,"jetbrains":{"sibling":1,"air":{"version":1,"other":"keep","goal":{"objective":"Ship","status":"active","createdAt":10,"updatedAt":20,"tokensUsed":42}}}}`)
	require.Equal(t, map[string]any{"objective": "Ship", "status": "active", "createdAt": float64(10), "updatedAt": float64(20), "tokensUsed": float64(42)}, meta["goal"])
	require.Equal(t, true, meta["titleTag"])
	require.Equal(t, map[string]any{"sibling": float64(1), "air": map[string]any{"version": float64(1), "other": "keep"}}, meta["jetbrains"])
	require.NotContains(t, goalEventMeta(t, a, `{"jetbrains":{"air":{"version":1,"other":true}}}`), "goal")
	cleared := goalEventMeta(t, a, `{"goal":{"status":"active"},"jetbrains":{"air":{"version":1,"goal":null}}}`)
	require.Contains(t, cleared, "goal")
	require.Nil(t, cleared["goal"])
}

func TestClaudeGoalSnapshot(t *testing.T) {
	a := connectTestAgent(t, claudeAgentID, goalBridge("@agentclientprotocol/claude-agent-acp"))
	initializeTestAgent(t, a)
	var previous float64
	for _, payload := range []string{
		`{"objective":"Ship","status":"active","controlMethod":"_session/goal"}`,
		`{"objective":"Ship","status":"active","iterations":2,"lastReason":"more","createdAt":10,"controlMethod":"_session/goal"}`,
		`{"objective":"Test","status":"active"}`, `null`, `{"objective":"Ship","status":"active","createdAt":10}`,
	} {
		meta := goalEventMeta(t, a, `{"jetbrains":{"air":{"version":1,"goal":`+payload+`}}}`)
		require.Contains(t, meta, "goal")
		if payload == "null" {
			require.Nil(t, meta["goal"])
			continue
		}
		goal, ok := nestedMap(meta, "goal")
		require.True(t, ok)
		require.NotContains(t, goal, "lastReason")
		stamp := goal["createdAt"].(float64)
		require.Greater(t, stamp, previous)
		require.Equal(t, stamp, goal["updatedAt"])
		previous = stamp
	}
}

func TestGoalRequiresNegotiatedBridge(t *testing.T) {
	const wire = `{"jetbrains":{"air":{"version":1,"goal":{"objective":"Ship","status":"active"}}}}`
	for _, tc := range []struct {
		name, id, bridge string
		invalid          bool
	}{
		{"custom", "custom-acp", "@agentclientprotocol/claude-agent-acp", false},
		{"wrong bridge", claudeAgentID, "@agentclientprotocol/codex-acp", false},
		{"malformed declaration", claudeAgentID, "@agentclientprotocol/claude-agent-acp", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake := goalBridge(tc.bridge)
			if tc.invalid {
				jb, _ := nestedMap(fake.response.Meta, "jetbrains")
				air, _ := nestedMap(jb, "air")
				goal, _ := nestedMap(air, "goal")
				goal["actions"] = []any{"set", false}
			}
			a := connectTestAgent(t, tc.id, fake)
			initializeTestAgent(t, a)
			require.NotContains(t, goalEventMeta(t, a, wire), "goal")
		})
	}
}

func TestGoalRejectsMalformedTime(t *testing.T) {
	a := connectTestAgent(t, claudeAgentID, goalBridge("@agentclientprotocol/claude-agent-acp"))
	initializeTestAgent(t, a)
	for _, field := range []string{`"createdAt":-1`, `"createdAt":null`, `"updatedAt":"now"`, `"updatedAt":10`} {
		meta := goalEventMeta(t, a, `{"jetbrains":{"air":{"version":1,"goal":{"objective":"Ship","status":"active",`+field+`}}}}`)
		require.Contains(t, meta, "goal")
		require.Nil(t, meta["goal"])
	}
}

// Air sends the initial Bash call without input and refines it before output.
func TestClaudeGoalHandshakePreservesShellUpdates(t *testing.T) {
	a := connectTestAgent(t, claudeAgentID, goalBridge("@agentclientprotocol/claude-agent-acp"))
	initializeTestAgent(t, a)
	var start acpsdk.SessionUpdateToolCall
	require.NoError(t, json.Unmarshal([]byte(`{"sessionUpdate":"tool_call","toolCallId":"bash","status":"pending","kind":"execute","title":"Terminal","_meta":{"claudeCode":{"toolName":"Bash","parentToolUseId":"parent"},"terminal_info":{"terminal_id":"bash"}}}`), &start))
	opened := a.convertToolCallUpdate("s1", &start)
	require.NotNil(t, opened)
	require.Equal(t, "parent", opened.ParentToolCallID)
	var refinement acpsdk.SessionToolCallUpdate
	require.NoError(t, json.Unmarshal([]byte(`{"sessionUpdate":"tool_call_update","toolCallId":"bash","title":"pwd","rawInput":{"command":"pwd"},"_meta":{"jetbrains":{"air":{"version":1,"commandTitle":"Current directory"}}}}`), &refinement))
	updated := a.convertToolCallResultUpdate("s1", &refinement)
	require.NotNil(t, updated)
	require.Equal(t, "pwd", updated.NormalizedPayload.ShellExec().Command)
	var result acpsdk.SessionToolCallUpdate
	require.NoError(t, json.Unmarshal([]byte(`{"sessionUpdate":"tool_call_update","toolCallId":"bash","status":"completed","_meta":{"terminal_output":{"data":"/tmp","terminal_id":"bash"},"terminal_exit":{"exit_code":0,"terminal_id":"bash"}}}`), &result))
	completed := a.convertToolCallResultUpdate("s1", &result)
	require.NotNil(t, completed)
	require.Equal(t, "/tmp", completed.NormalizedPayload.ShellExec().Output.Stdout)
}

func TestClaudeGoalMixedTimestamps(t *testing.T) {
	a := connectTestAgent(t, claudeAgentID, goalBridge("@agentclientprotocol/claude-agent-acp"))
	initializeTestAgent(t, a)
	send := func(payload string) map[string]any {
		return goalEventMeta(t, a, `{"jetbrains":{"air":{"version":1,"goal":`+payload+`}}}`)
	}
	initial := send(`{"objective":"Ship","status":"active","createdAt":10,"updatedAt":15}`)["goal"].(map[string]any)
	require.Equal(t, float64(10), initial["createdAt"])
	sparse := send(`{"objective":"Ship","status":"active"}`)["goal"].(map[string]any)
	const full = `{"objective":"Ship","status":"complete","createdAt":10,"updatedAt":20}`
	complete := send(full)["goal"].(map[string]any)
	require.Greater(t, complete["createdAt"].(float64), sparse["createdAt"].(float64))
	require.Equal(t, "complete", complete["status"])
	send("null")
	require.Equal(t, complete, send(full)["goal"], "a replay must keep its original order after clear")
	require.NotContains(t, send(`{"objective":"Ship","status":"active","createdAt":10,"updatedAt":19}`), "goal")
	active := send(`{"objective":"Verify","status":"active","createdAt":11,"updatedAt":12}`)["goal"].(map[string]any)
	require.Greater(t, active["createdAt"].(float64), complete["createdAt"].(float64))
}
