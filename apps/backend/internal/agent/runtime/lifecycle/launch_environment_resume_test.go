package lifecycle

import (
	"context"
	"testing"

	"github.com/kandev/kandev/internal/task/models"
)

// resumeLaunch registers execution-2 as the session's current execution and
// runs the launch-record step of a resume from execution-1.
func resumeLaunch(t *testing.T, m *Manager, req TaskEnvironmentConflictRequest, provisioned bool) {
	t.Helper()
	ctx := context.Background()
	const executionID = "execution-2"
	m.launchEnvironmentStore.(*memoryLaunchEnvironmentStore).currentExecutionIDs["session-1"] = executionID
	m.runningWriter.(*launchFreshnessRunningReader).running.AgentExecutionID = executionID
	definitions, err := m.taskEnvironmentDefinitions(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	launch := &LaunchRequest{
		SessionID: "session-1", TaskEnvironmentID: req.TaskEnvironmentID, EnvironmentDefinitions: definitions,
		PreviousExecutionID: "execution-1", ACPSessionID: "native-session", TaskEnvironmentProvisioned: provisioned,
	}
	execution := &AgentExecution{ID: executionID, SessionID: launch.SessionID, TaskEnvironmentID: req.TaskEnvironmentID}
	m.persistLaunchEnvironmentRecord(ctx, execution, m.newLaunchEnvironmentRecord(ctx, executionID, launch, nil, nil))
}

func TestResumeIntoProvisionedEnvironmentCapturesCurrentBaseline(t *testing.T) {
	m, reader, _, req := launchRecordManager(t)
	recordLaunch(t, m, req)
	original := reader.repositories["repo-web"].SecretBindings

	reader.repositories["repo-web"].SecretBindings = []models.RepositorySecretBinding{{Key: "API_URL", SecretID: "s1"}}
	resumeLaunch(t, m, req, true)
	if keys := pendingKeys(t, m, req); len(keys) != 0 {
		t.Fatalf("pending after reprovisioning = %v, want current", keys)
	}

	reader.repositories["repo-web"].SecretBindings = original
	if keys := pendingKeys(t, m, req); keys["API_URL"] == "" {
		t.Fatalf("pending after reverting the binding = %v, want API_URL against the reprovisioned baseline", keys)
	}
}

func TestResumeIntoKeptEnvironmentRecordsNoBaseline(t *testing.T) {
	m, reader, _, req := launchRecordManager(t)
	recordLaunch(t, m, req)

	reader.repositories["repo-web"].SecretBindings = []models.RepositorySecretBinding{{Key: "API_URL", SecretID: "s1"}}
	resumeLaunch(t, m, req, false)
	changes, recorded, err := m.TaskEnvironmentPending(context.Background(), "session-1", req)
	if err != nil || recorded || len(changes) != 0 {
		t.Fatalf("resume into a kept environment: changes=%v recorded=%v err=%v, want untracked", changes, recorded, err)
	}
}
