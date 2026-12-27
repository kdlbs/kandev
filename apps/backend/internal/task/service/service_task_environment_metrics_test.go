package service

import (
	"testing"

	"github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/task/models"
)

// TestRemoteMetricsIdentity protects AC-PLATFORM-REMOTE-METRICS-001.3 from
// exposing machine details for a replaced, foreign, or host execution.
func TestRemoteMetricsIdentity(t *testing.T) {
	session := &models.TaskSession{ID: "session-1", TaskID: "task-1", AgentExecutionID: "execution-1"}
	running := &models.ExecutorRunning{
		ID: "runtime-1", SessionID: "session-1", TaskID: "task-1",
		AgentExecutionID: "execution-1", Runtime: agentruntime.RuntimeSprites,
	}
	tests := []struct {
		name    string
		session *models.TaskSession
		running *models.ExecutorRunning
		want    bool
	}{
		{name: "current remote execution", session: session, running: running, want: true},
		{name: "SSH execution", session: session, running: withRuntime(running, agentruntime.RuntimeSSH), want: true},
		{name: "foreign task", session: session, running: withTaskID(running, "task-2")},
		{name: "foreign session", session: session, running: withSessionID(running, "session-2")},
		{name: "replaced execution", session: session, running: withExecutionID(running, "execution-2")},
		{name: "host runtime", session: session, running: withRuntime(running, agentruntime.RuntimeStandalone)},
		{name: "missing session execution", session: &models.TaskSession{ID: session.ID, TaskID: session.TaskID}, running: running},
		{name: "missing runtime row", session: session},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := isCurrentRemoteMetricsIdentity(test.session, test.running); got != test.want {
				t.Fatalf("isCurrentRemoteMetricsIdentity() = %v, want %v", got, test.want)
			}
		})
	}
}

func withRuntime(running *models.ExecutorRunning, runtime agentruntime.Runtime) *models.ExecutorRunning {
	copy := *running
	copy.Runtime = runtime
	return &copy
}

func withTaskID(running *models.ExecutorRunning, taskID string) *models.ExecutorRunning {
	copy := *running
	copy.TaskID = taskID
	return &copy
}

func withSessionID(running *models.ExecutorRunning, sessionID string) *models.ExecutorRunning {
	copy := *running
	copy.SessionID = sessionID
	return &copy
}

func withExecutionID(running *models.ExecutorRunning, executionID string) *models.ExecutorRunning {
	copy := *running
	copy.AgentExecutionID = executionID
	return &copy
}
