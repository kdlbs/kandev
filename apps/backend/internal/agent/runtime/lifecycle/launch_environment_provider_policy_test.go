package lifecycle

import (
	"context"
	"testing"

	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/agent/remoteauth"
	runtimeenv "github.com/kandev/kandev/internal/agent/runtime/environment"
	"github.com/kandev/kandev/internal/executors/authmode"
	"github.com/kandev/kandev/internal/task/models"
)

const providerPolicyTestKey = "ANTHROPIC_API_KEY"

func providerLiteralDefinitions(executorValue, agentValue string) []runtimeenv.Definition {
	return []runtimeenv.Definition{
		{Key: providerPolicyTestKey, Literal: executorValue, Origin: runtimeenv.OriginExecutorProfile},
		{Key: providerPolicyTestKey, Literal: agentValue, Origin: runtimeenv.OriginAgentProfile},
	}
}

// A managed remote launch delivers the agent-profile provider literal, so the
// reset-needed check must track that value and ignore the shadowed executor one.
func TestLaunchRecordTracksTheProviderValueAManagedRemoteLaunchUses(t *testing.T) {
	agent := agents.NewClaudeACP()
	if !remoteauth.IsProviderEnvKey(agent, providerPolicyTestKey) {
		t.Fatalf("%s is not a provider key of %s", providerPolicyTestKey, agent.ID())
	}
	launch := &LaunchRequest{
		SessionID: "session-1", TaskEnvironmentID: "environment-1",
		AgentAuthMode:          authmode.Managed,
		ExecutorType:           string(models.ExecutorTypeSSH),
		EnvironmentDefinitions: providerLiteralDefinitions("executor-value", "agent-value"),
	}
	policy := launchProviderPolicy(launch, agent)
	if policy == nil || policy.Mode != runtimeenv.ProviderPolicyAgentLiteralsFirst {
		t.Fatalf("policy = %+v, want %s", policy, runtimeenv.ProviderPolicyAgentLiteralsFirst)
	}

	ctx := context.Background()
	const executionID = "execution-1"
	m := &Manager{launchEnvironmentStore: &memoryLaunchEnvironmentStore{
		records: map[string][]byte{}, currentExecutionIDs: map[string]string{launch.SessionID: executionID},
	}}
	execution := &AgentExecution{ID: executionID, SessionID: launch.SessionID, TaskEnvironmentID: launch.TaskEnvironmentID}
	m.persistLaunchEnvironmentRecord(ctx, execution, m.newLaunchEnvironmentRecord(ctx, executionID, launch, nil, policy))
	record, err := m.readLaunchEnvironmentRecord(ctx, launch.SessionID)
	if err != nil || record == nil {
		t.Fatalf("read record: %v, %v", record, err)
	}

	if changes := runtimeenv.DiffLaunchRecord(*record, providerLiteralDefinitions("executor-value", "agent-value"), nil); len(changes) != 0 {
		t.Fatalf("unchanged definitions reported %+v", changes)
	}
	if changes := runtimeenv.DiffLaunchRecord(*record, providerLiteralDefinitions("executor-value", "new-agent-value"), nil); len(changes) != 1 || changes[0].Change != runtimeenv.KeyChanged {
		t.Fatalf("agent-profile value change reported %+v, want one changed key", changes)
	}
	if changes := runtimeenv.DiffLaunchRecord(*record, providerLiteralDefinitions("new-executor-value", "agent-value"), nil); len(changes) != 0 {
		t.Fatalf("shadowed executor-profile value change reported %+v", changes)
	}
}

func TestLaunchProviderPolicyMatchesLaunchModes(t *testing.T) {
	agent := agents.NewClaudeACP()
	tests := []struct {
		name string
		req  *LaunchRequest
		want string
	}{
		{"local managed", &LaunchRequest{AgentAuthMode: authmode.Managed, ExecutorType: string(models.ExecutorTypeLocal)}, ""},
		{"executor owned", &LaunchRequest{AgentAuthMode: authmode.Executor, ExecutorType: string(models.ExecutorTypeSSH)}, runtimeenv.ProviderPolicyExecutorOwned},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := ""
			if policy := launchProviderPolicy(tc.req, agent); policy != nil {
				got = policy.Mode
			}
			if got != tc.want {
				t.Fatalf("mode = %q, want %q", got, tc.want)
			}
		})
	}

	// An executor-owned launch drops non-repository provider definitions, as
	// filterExecutorModeProviderDefinitions does.
	policy := launchProviderPolicy(tests[1].req, agent)
	definitions := append(providerLiteralDefinitions("executor-value", "agent-value"),
		runtimeenv.Definition{Key: providerPolicyTestKey, SecretID: "s1", Origin: runtimeenv.OriginRepositoryPrefix + "repo-1"})
	got := policy.Apply(definitions)
	want := filterExecutorModeProviderDefinitions(definitions, agent)
	if len(got) != len(want) || len(got) != 1 || !runtimeenv.IsRepositoryOrigin(got[0].Origin) {
		t.Fatalf("policy kept %+v, launch filter kept %+v", got, want)
	}
}
