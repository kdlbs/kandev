package lifecycle

import (
	"strings"
	"testing"

	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/task/models"
)

func TestDurableDockerKeepsProviderKeysOutOfContainerConfigEnv(t *testing.T) {
	cm := &ContainerManager{logger: logger.Default()}
	env, err := cm.buildEnvVars(ContainerConfig{
		AgentConfig: agents.NewCodexACP(),
		TaskID:      "task-canary",
		InstanceID:  "instance-canary",
		StateLayout: string(models.TaskSessionStateLayoutDurableStateV1),
		Credentials: map[string]string{"OPENAI_API_KEY": "sk-canary", "GH_TOKEN": "gh-canary"},
	})
	if err != nil {
		t.Fatalf("buildEnvVars: %v", err)
	}
	for _, entry := range env {
		if strings.HasPrefix(entry, "OPENAI_API_KEY=") {
			t.Fatalf("provider key leaked into container config env: %s", entry)
		}
	}
	foundGit := false
	for _, entry := range env {
		if strings.HasPrefix(entry, "GH_TOKEN=gh-canary") {
			foundGit = true
		}
	}
	if !foundGit {
		t.Fatal("non-provider credential was dropped from the container env")
	}
}

func TestDockerDurableEntrypointBlocksOnPrepareFailure(t *testing.T) {
	entrypoint := buildContainerEntrypoint(ContainerConfig{})
	script := strings.Join(entrypoint, " ")
	if !strings.Contains(script, "KANDEV_DURABLE_STATE_REQUIRED") ||
		!strings.Contains(script, `exit "$prep_rc"`) {
		t.Fatalf("durable prepare failure is not fatal: %s", script)
	}
}

func TestDockerStatePrepareScriptMergesRetainedConfig(t *testing.T) {
	req := &ExecutorCreateRequest{
		SessionID:   "session-config-merge",
		AgentConfig: agents.NewCodexACP(),
		StateLayout: string(models.TaskSessionStateLayoutDurableStateV1),
		Metadata: map[string]interface{}{
			MetadataKeyAgentStateDir: "/var/lib/kandev/sessions/hash/codex",
		},
	}
	script := dockerStatePrepareScript(req)
	for _, want := range []string{"if [ -f", "grep -vE", "cli_auth_credentials_store", "chmod 600"} {
		if !strings.Contains(script, want) {
			t.Fatalf("prepare script missing %q:\n%s", want, script)
		}
	}
}
