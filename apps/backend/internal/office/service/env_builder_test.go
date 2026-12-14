package service_test

import (
	"testing"

	runsmodels "github.com/kdlbs/kandev/apps/backend/internal/runs/models"

	"github.com/kdlbs/kandev/apps/backend/internal/office/models"
	"github.com/kdlbs/kandev/apps/backend/internal/office/service"
)

func TestBuildEnvVars_AllFieldsPopulated(t *testing.T) {
	svc := newTestService(t, service.ServiceOptions{APIBaseURL: "http://localhost:8080/api/v1"})
	si := service.NewSchedulerIntegration(svc, 0)

	agent := &models.AgentInstance{
		ID:          "agent-1",
		Name:        "CEO",
		WorkspaceID: "ws-1",
	}
	run := &runsmodels.Run{
		ID:      "wake-1",
		Reason:  "task_assigned",
		Payload: `{"task_id":"t-42","comment_id":"c-99"}`,
	}

	env := service.BuildEnvVarsForTest(si, run, agent, "jwt-token", "ws-1")

	expected := map[string]string{
		"KANDEV_API_URL":         "http://localhost:8080/api/v1",
		"KANDEV_API_KEY":         "jwt-token",
		"KANDEV_RUN_TOKEN":       "jwt-token",
		"KANDEV_AGENT_ID":        "agent-1",
		"KANDEV_AGENT_NAME":      "CEO",
		"KANDEV_WORKSPACE_ID":    "ws-1",
		"KANDEV_RUN_ID":          "wake-1",
		"KANDEV_WAKE_REASON":     "task_assigned",
		"KANDEV_TASK_ID":         "t-42",
		"KANDEV_WAKE_COMMENT_ID": "c-99",
	}

	for k, want := range expected {
		got, ok := env[k]
		if !ok {
			t.Errorf("missing env var %s", k)
			continue
		}
		if got != want {
			t.Errorf("env[%s] = %q, want %q", k, got, want)
		}
	}

	if len(env) != len(expected) {
		t.Errorf("env has %d entries, want %d", len(env), len(expected))
	}
}

func TestBuildEnvVars_NoOptionalFields(t *testing.T) {
	svc := newTestService(t, service.ServiceOptions{APIBaseURL: "http://localhost:8080/api/v1"})
	si := service.NewSchedulerIntegration(svc, 0)

	agent := &models.AgentInstance{
		ID:          "agent-2",
		Name:        "Worker",
		WorkspaceID: "ws-1",
	}
	run := &runsmodels.Run{
		ID:      "wake-2",
		Reason:  "heartbeat",
		Payload: `{}`,
	}

	env := service.BuildEnvVarsForTest(si, run, agent, "jwt-2", "ws-1")

	if _, ok := env["KANDEV_TASK_ID"]; ok {
		t.Error("KANDEV_TASK_ID should not be set for empty payload")
	}
	if _, ok := env["KANDEV_WAKE_COMMENT_ID"]; ok {
		t.Error("KANDEV_WAKE_COMMENT_ID should not be set for empty payload")
	}

	// Core vars must still be present.
	for _, key := range []string{
		"KANDEV_API_URL", "KANDEV_API_KEY", "KANDEV_AGENT_ID",
		"KANDEV_RUN_TOKEN", "KANDEV_AGENT_NAME", "KANDEV_WORKSPACE_ID",
		"KANDEV_RUN_ID", "KANDEV_WAKE_REASON",
	} {
		if _, ok := env[key]; !ok {
			t.Errorf("missing required env var %s", key)
		}
	}
}

func TestBuildEnvVars_TaskIDExtractedFromPayload(t *testing.T) {
	svc := newTestService(t)
	si := service.NewSchedulerIntegration(svc, 0)

	agent := &models.AgentInstance{ID: "a1", Name: "W"}
	run := &runsmodels.Run{
		ID:      "w1",
		Reason:  "task_comment",
		Payload: `{"task_id":"task-xyz"}`,
	}

	env := service.BuildEnvVarsForTest(si, run, agent, "", "")
	if env["KANDEV_TASK_ID"] != "task-xyz" {
		t.Errorf("KANDEV_TASK_ID = %q, want %q", env["KANDEV_TASK_ID"], "task-xyz")
	}
}

func TestBuildEnvVars_KandevCLI(t *testing.T) {
	svc := newTestService(t)
	svc.SetAgentctlBinaryPath("/usr/local/bin/agentctl")
	si := service.NewSchedulerIntegration(svc, 0)

	agent := &models.AgentInstance{ID: "a1", Name: "W"}
	run := &runsmodels.Run{
		ID:      "w1",
		Reason:  "task_assigned",
		Payload: `{}`,
	}

	env := service.BuildEnvVarsForTest(si, run, agent, "jwt", "ws-1")
	if env["KANDEV_CLI"] != "/usr/local/bin/agentctl" {
		t.Errorf("KANDEV_CLI = %q, want %q", env["KANDEV_CLI"], "/usr/local/bin/agentctl")
	}
}

func TestBuildEnvVars_KandevCLI_NotSetWhenEmpty(t *testing.T) {
	svc := newTestService(t)
	// Do not set agentctl binary path
	si := service.NewSchedulerIntegration(svc, 0)

	agent := &models.AgentInstance{ID: "a1", Name: "W"}
	run := &runsmodels.Run{
		ID:      "w1",
		Reason:  "task_assigned",
		Payload: `{}`,
	}

	env := service.BuildEnvVarsForTest(si, run, agent, "jwt", "ws-1")
	if _, ok := env["KANDEV_CLI"]; ok {
		t.Error("KANDEV_CLI should not be set when agentctlBinaryPath is empty")
	}
}
