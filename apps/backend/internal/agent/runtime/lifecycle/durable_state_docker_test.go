package lifecycle

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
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

func TestDockerDurableEntrypointBlocksAgentctlOnDurableFailure(t *testing.T) {
	root := t.TempDir()
	started := filepath.Join(root, "agentctl-started")
	agentctl := filepath.Join(root, "agentctl")
	if err := os.WriteFile(agentctl, []byte("#!/bin/sh\nprintf started >"+shellQuote(started)+"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	entrypoint := buildContainerEntrypoint(ContainerConfig{AgentctlExecutable: agentctl})
	cmd := exec.Command(entrypoint[0], entrypoint[1], entrypoint[2])
	cmd.Env = []string{
		"PATH=" + os.Getenv("PATH"),
		"KANDEV_DURABLE_STATE_REQUIRED=1",
		"KANDEV_DURABLE_STATE_SCRIPT=exit 7",
	}
	output, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("durable state failure unexpectedly started agentctl: %s", output)
	}
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) || exitErr.ExitCode() != 7 {
		t.Fatalf("durable state result = %v, output=%s; want exit 7", err, output)
	}
	if _, err := os.Stat(started); !os.IsNotExist(err) {
		t.Fatalf("agentctl started after durable state failure: %v", err)
	}
}

func TestDockerStatePrepareScriptMergesRetainedConfig(t *testing.T) {
	dir := t.TempDir() + "/codex"
	req := &ExecutorCreateRequest{
		SessionID:   "session-config-merge",
		AgentConfig: agents.NewCodexACP(),
		StateLayout: string(models.TaskSessionStateLayoutDurableStateV1),
		Metadata: map[string]interface{}{
			MetadataKeyAgentStateDir: dir,
		},
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	existing := "model = \"gpt-5\"\ncli_auth_credentials_store = \"file\"\n[profiles.work]\nmodel = \"gpt-5-mini\"\n"
	if err := os.WriteFile(dir+"/config.toml", []byte(existing), 0o600); err != nil {
		t.Fatal(err)
	}
	script := dockerStatePrepareScript(req)
	if out, err := exec.Command("sh", "-c", script).CombinedOutput(); err != nil {
		t.Fatalf("prepare script: %v (%s)", err, out)
	}
	merged, err := os.ReadFile(dir + "/config.toml")
	if err != nil {
		t.Fatal(err)
	}
	text := string(merged)
	if !strings.Contains(text, "cli_auth_credentials_store = \"ephemeral\"") ||
		!strings.Contains(text, "model = \"gpt-5\"") ||
		!strings.Contains(text, "[profiles.work]") {
		t.Fatalf("merged config = %s", text)
	}
	if strings.Index(text, "cli_auth_credentials_store") > strings.Index(text, "[profiles.work]") {
		t.Fatalf("credential store was written inside a table: %s", text)
	}
}
