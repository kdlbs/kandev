package acp

import (
	"bufio"
	"encoding/json"
	"os"
	"strings"
	"testing"

	acpsdk "github.com/coder/acp-go-sdk"
	"github.com/kandev/kandev/internal/agentctl/acpcompat"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/stretchr/testify/require"
)

func replayAntigravityFixture(t *testing.T, a *Adapter) []AgentEvent {
	t.Helper()
	file, err := os.Open("testdata/antigravity-subagents.jsonl")
	require.NoError(t, err)
	defer func() { _ = file.Close() }()
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var frame struct {
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
		}
		require.NoError(t, json.Unmarshal([]byte(line), &frame))
		require.Equal(t, "session/update", frame.Method)
		var note acpsdk.SessionNotification
		require.NoError(t, json.Unmarshal(frame.Params, &note))
		a.handleACPUpdate(note, 0)
	}
	require.NoError(t, scanner.Err())
	return drainEvents(a)
}

func TestAntigravitySubagentReplay(t *testing.T) {
	a := newTestAdapterForAgent(acpcompat.AntigravityAgentID)
	t.Cleanup(func() { _ = a.Close() })
	a.mu.Lock()
	a.sessionID = "session-1"
	a.nativeGeneration = 1
	a.mu.Unlock()

	events := replayAntigravityFixture(t, a)
	cards := map[string]AgentEvent{}
	for _, event := range events {
		if event.NormalizedPayload != nil && event.NormalizedPayload.SubagentTask() != nil {
			cards[event.ToolCallID] = event
		}
	}
	require.Len(t, cards, 2)
	for _, tc := range []struct {
		callID, role string
	}{
		{"call-1", "File One Reader"},
		{"call-2", "File Two Reader"},
	} {
		card, ok := cards[tc.callID]
		require.True(t, ok, "missing Antigravity card %s", tc.callID)
		task := card.NormalizedPayload.SubagentTask()
		require.Equal(t, "antigravity", task.Provider)
		require.Equal(t, tc.role, task.Name)
		require.Equal(t, tc.role, task.Description)
		require.Equal(t, "research", task.SubagentType)
		require.Equal(t, "Read the assigned file.", task.Prompt)
		require.True(t, task.IsAsync)
		require.Equal(t, subagentAsyncLaunchedStatus, task.Status)
		require.Empty(t, task.ResultText)
		require.Equal(t, toolStatusComplete, card.ToolStatus)
		require.Equal(t, "session-1", card.SessionID)
	}

	for _, event := range events {
		require.Equal(t, "session-1", event.SessionID)
		require.Nil(t, event.BackgroundWork)
		if event.NormalizedPayload != nil && event.NormalizedPayload.SubagentTask() != nil {
			require.Nil(t, event.NormalizedPayload.BackgroundWork())
		}
	}
	var rootTexts int
	for _, event := range events {
		if event.Type == streams.EventTypeMessageChunk && event.Text == "Sanitized text." {
			rootTexts++
		}
	}
	require.Equal(t, 1, rootTexts)
}
