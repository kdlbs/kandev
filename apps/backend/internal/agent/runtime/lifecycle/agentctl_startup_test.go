package lifecycle

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agent/agents"
	commonconfig "github.com/kandev/kandev/internal/common/config"
	commonmemory "github.com/kandev/kandev/internal/common/taskmemory"
	"github.com/kandev/kandev/internal/task/models"
)

func testAgentctlStartupConfig() commonconfig.AgentctlStartupConfig {
	return commonconfig.AgentctlStartupConfig{
		Configured:                true,
		IdleTimeout:               2 * time.Hour,
		IdleReaperInterval:        3 * time.Minute,
		NotificationQueueCapacity: 4096,
		OTLPEndpoint:              "http://collector:4318",
	}
}

func TestAgentctlStartupConfigDisablesSurvivalOutsideHostExecutors(t *testing.T) {
	for _, executorType := range []models.ExecutorType{
		models.ExecutorTypeLocalDocker,
		models.ExecutorTypeRemoteDocker,
		models.ExecutorTypeSprites,
		models.ExecutorTypeSSH,
		models.ExecutorTypeKubernetes,
		models.ExecutorTypeMockRemote,
	} {
		startup := testAgentctlStartupConfig()
		startup.AgentSurvivalEnabled = true
		got := agentctlStartupConfigForExecutor(startup, string(executorType), false)
		if got.AgentSurvivalEnabled {
			t.Fatalf("executor %q retained host survival reaper", executorType)
		}
	}

	for _, executorType := range []string{string(models.ExecutorTypeLocal), string(models.ExecutorTypeWorktree), legacyExecutorTypeLocalPC} {
		startup := testAgentctlStartupConfig()
		startup.AgentSurvivalEnabled = true
		got := agentctlStartupConfigForExecutor(startup, executorType, false)
		if !got.AgentSurvivalEnabled {
			t.Fatalf("host executor %q lost survival reaper", executorType)
		}
	}
}

func TestAgentctlStartupTaskMemoryByExecutor(t *testing.T) {
	localConfigs := []commonmemory.Config{
		{},
		{Mode: commonmemory.ModeAutomatic},
		{Mode: commonmemory.ModeCustom, LimitBytes: 6 * commonmemory.GiB},
	}
	localExecutors := []string{
		string(models.ExecutorTypeLocal),
		string(models.ExecutorTypeWorktree),
		legacyExecutorTypeLocalPC,
	}
	for _, executorType := range localExecutors {
		for _, local := range localConfigs {
			for _, remote := range []bool{false, true} {
				startup := testAgentctlStartupConfig()
				startup.TaskMemory = local
				got := agentctlStartupConfigForExecutor(startup, executorType, remote)
				if !reflect.DeepEqual(got.TaskMemory, local) {
					t.Fatalf("local executor %q local=%+v remote=%t got %+v",
						executorType, local, remote, got.TaskMemory)
				}
			}
		}
	}

	remoteExecutors := []string{
		string(models.ExecutorTypeSSH),
		string(models.ExecutorTypeLocalDocker),
		string(models.ExecutorTypeRemoteDocker),
		string(models.ExecutorTypeKubernetes),
		string(models.ExecutorTypeSprites),
		string(models.ExecutorTypeMockRemote),
		string(models.ExecutorTypePluginRemote),
	}
	for _, executorType := range remoteExecutors {
		for _, local := range localConfigs {
			startup := testAgentctlStartupConfig()
			startup.TaskMemory = local
			off := agentctlStartupConfigForExecutor(startup, executorType, false)
			if off.TaskMemory.Enabled() {
				t.Fatalf("remote executor %q remote=off got %+v", executorType, off.TaskMemory)
			}
			on := agentctlStartupConfigForExecutor(startup, executorType, true)
			want := commonmemory.Config{Mode: commonmemory.ModeAutomatic}
			if !reflect.DeepEqual(on.TaskMemory, want) {
				t.Fatalf("remote executor %q remote=on got %+v, want %+v",
					executorType, on.TaskMemory, want)
			}
		}
	}

	base := testAgentctlStartupConfig()
	base.TaskMemory = commonmemory.Config{Mode: commonmemory.ModeAutomatic}
	running := agentctlStartupConfigForExecutor(base, string(models.ExecutorTypeSSH), true)
	later := agentctlStartupConfigForExecutor(base, string(models.ExecutorTypeSSH), false)
	if running.TaskMemory.Mode != commonmemory.ModeAutomatic {
		t.Fatalf("running SSH contract changed: %+v", running.TaskMemory)
	}
	if later.TaskMemory.Enabled() {
		t.Fatalf("new SSH contract after remote off = %+v", later.TaskMemory)
	}
}

func TestAgentctlStartupContractReachesContainerSpriteAndSSHEnvironments(t *testing.T) {
	startup := testAgentctlStartupConfig()
	startup.TaskMemory = commonmemory.Config{Mode: commonmemory.ModeAutomatic}
	encoded, err := commonconfig.EncodeAgentctlStartupConfig(startup)
	if err != nil {
		t.Fatalf("EncodeAgentctlStartupConfig: %v", err)
	}

	containerEnv, err := (&ContainerManager{}).buildEnvVars(ContainerConfig{
		AgentConfig:           agents.NewMockAgent(),
		AgentctlStartupConfig: startup,
	})
	if err != nil {
		t.Fatalf("buildEnvVars: %v", err)
	}
	if !containsEnvValue(containerEnv, commonconfig.InternalAgentctlStartupConfigEnv, encoded) {
		t.Fatalf("container environment did not carry the resolved contract: %v", containerEnv)
	}
	if got := countEnvKey(containerEnv, commonconfig.InternalAgentctlStartupConfigEnv); got != 1 {
		t.Fatalf("container environment contains %d startup contracts, want exactly one: %v", got, containerEnv)
	}

	spriteEnv := (&SpritesExecutor{}).buildSpriteEnv(map[string]string{
		commonconfig.InternalAgentctlStartupConfigEnv: "host-value",
	}, startup)
	if !containsEnvValue(spriteEnv, commonconfig.InternalAgentctlStartupConfigEnv, encoded) {
		t.Fatalf("sprite environment did not override the host contract: %v", spriteEnv)
	}

	sshEnv := sshAgentctlLaunchEnv(map[string]string{
		commonconfig.InternalAgentctlStartupConfigEnv: "host-value",
	}, "nonce", startup)
	if sshEnv[commonconfig.InternalAgentctlStartupConfigEnv] != encoded {
		t.Fatalf("SSH environment contract = %q, want %q", sshEnv[commonconfig.InternalAgentctlStartupConfigEnv], encoded)
	}
}

func TestAgentctlStartupContractRejectsInvalidLaunchValues(t *testing.T) {
	startup := testAgentctlStartupConfig()
	startup.NotificationQueueCapacity = 1
	if err := validateAgentctlStartupConfig(startup); err == nil {
		t.Fatal("validateAgentctlStartupConfig accepted an invalid queue capacity")
	}
}

func containsEnvValue(env []string, key, want string) bool {
	prefix := key + "="
	for _, entry := range env {
		if strings.HasPrefix(entry, prefix) && strings.TrimPrefix(entry, prefix) == want {
			return true
		}
	}
	return false
}

func countEnvKey(env []string, key string) int {
	prefix := key + "="
	count := 0
	for _, entry := range env {
		if strings.HasPrefix(entry, prefix) {
			count++
		}
	}
	return count
}
