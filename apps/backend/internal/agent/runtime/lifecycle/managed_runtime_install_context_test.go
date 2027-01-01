package lifecycle

import (
	"context"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agent/managedruntime"
	runtimeenv "github.com/kandev/kandev/internal/agent/runtime/environment"
	agentctltypes "github.com/kandev/kandev/internal/agentctl/types"
	"github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/auth/authn"
)

func TestManagedRuntimeInstallerEnvironmentDigest(t *testing.T) {
	definitions := []runtimeenv.Definition{
		{Key: "KANDEV_TASK_ID", Literal: "task-a", Origin: runtimeenv.OriginManagedRuntime},
		{Key: "KANDEV_SESSION_ID", Literal: "session-a", Origin: runtimeenv.OriginManagedRuntime},
		{Key: "PROFILE_VAR", Literal: "baseline", Origin: runtimeenv.OriginAgentProfile},
		{Key: "NPM_TOKEN", Literal: "credential-a", Origin: runtimeenv.OriginManagedCredentials},
		{Key: "EXECUTOR_VAR", Literal: "executor", Origin: runtimeenv.OriginExecutorProfile},
	}
	resolved := map[string]string{
		"KANDEV_TASK_ID": "task-a", "KANDEV_SESSION_ID": "session-a",
		"PROFILE_VAR": "baseline", "NPM_TOKEN": "credential-a", "EXECUTOR_VAR": "executor",
	}
	digest := managedRuntimeInstallerEnvironmentDigest(definitions, resolved, nil)
	if digest == "" {
		t.Fatal("installer environment digest is empty")
	}
	generatedChanged := make([]runtimeenv.Definition, len(definitions))
	copy(generatedChanged, definitions)
	generatedResolved := make(map[string]string, len(resolved))
	for key, value := range resolved {
		generatedResolved[key] = value
	}
	generatedResolved["KANDEV_TASK_ID"] = "task-b"
	generatedResolved["KANDEV_SESSION_ID"] = "session-b"
	generatedChanged[0] = runtimeenv.Definition{Key: "KANDEV_TASK_ID", Literal: "task-b", Origin: runtimeenv.OriginManagedRuntime}
	generatedChanged[1] = runtimeenv.Definition{Key: "KANDEV_SESSION_ID", Literal: "session-b", Origin: runtimeenv.OriginManagedRuntime}
	if changed := managedRuntimeInstallerEnvironmentDigest(generatedChanged, generatedResolved, nil); changed != digest {
		t.Fatal("generated task identity changed the installer installation context")
	}
	for name, mutate := range map[string]func(map[string]string){
		"profile":     func(values map[string]string) { values["PROFILE_VAR"] = "changed" },
		"credentials": func(values map[string]string) { values["NPM_TOKEN"] = "credential-b" },
		"executor":    func(values map[string]string) { values["EXECUTOR_VAR"] = "changed" },
	} {
		t.Run(name, func(t *testing.T) {
			changed := make(map[string]string, len(resolved))
			for key, value := range resolved {
				changed[key] = value
			}
			mutate(changed)
			if managedRuntimeInstallerEnvironmentDigest(definitions, changed, nil) == digest {
				t.Fatalf("changed %s input reused the installer installation context", name)
			}
		})
	}
	if digest := managedRuntimeInstallerEnvironmentDigest(nil, nil, nil); digest == "" {
		t.Fatal("a known empty installer environment must still produce a stable digest")
	} else if again := managedRuntimeInstallerEnvironmentDigest(nil, nil, nil); again != digest {
		t.Fatalf("empty installer environment digest changed: %q != %q", digest, again)
	}
}

func TestManagedRuntimeInstallContextRequiresProvenance(t *testing.T) {
	if context := managedRuntimeInstallContext(nil); context != nil {
		t.Fatalf("nil execution context = %#v, want nil", context)
	}
	if context := managedRuntimeInstallContext(&AgentExecution{}); context != nil {
		t.Fatalf("execution without provenance context = %#v, want nil", context)
	}
	execution := &AgentExecution{
		RuntimeName:                      agentruntime.RuntimeStandalone,
		ManagedRuntimeInstallerEnvDigest: managedruntime.InstallerEnvironmentDigest(map[string]string{"PROFILE": "baseline"}),
		ManagedRuntimeOwnerUserID:        "owner-a",
	}
	context := managedRuntimeInstallContext(execution)
	if context == nil || context.InstallerEnvDigest != execution.ManagedRuntimeInstallerEnvDigest ||
		context.OwnerScope != managedruntime.RepairOwnerScopeTask(execution.ManagedRuntimeOwnerUserID) || !context.Valid() {
		t.Fatalf("installer context = %#v, want the task scope and exact digest", context)
	}
}

func TestManagedRuntimeInstallContextRequiresSupportedRuntime(t *testing.T) {
	digest := managedruntime.InstallerEnvironmentDigest(map[string]string{"PROFILE": "baseline"})
	for _, testCase := range []struct {
		name      string
		runtime   agentruntime.Runtime
		supported bool
	}{
		{name: "standalone", runtime: agentruntime.RuntimeStandalone, supported: true},
		{name: "docker", runtime: agentruntime.RuntimeDocker, supported: true},
		{name: "ssh", runtime: agentruntime.RuntimeSSH, supported: true},
		{name: "sprites", runtime: agentruntime.RuntimeSprites},
		{name: "kubernetes", runtime: agentruntime.RuntimeKubernetes},
		{name: "remote docker", runtime: agentruntime.RuntimeRemoteDocker},
		{name: "plugin", runtime: agentruntime.RuntimePluginRemote},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			execution := &AgentExecution{
				RuntimeName:                      testCase.runtime,
				ManagedRuntimeInstallerEnvDigest: digest,
				ManagedRuntimeOwnerUserID:        "owner-a",
			}
			got := managedRuntimeInstallContext(execution)
			if (got != nil) != testCase.supported {
				t.Fatalf("managed runtime install context = %#v, want present=%t", got, testCase.supported)
			}
		})
	}
}

func TestManagedRuntimePreparationRemainingBudget(t *testing.T) {
	preparation := agentctltypes.ManagedRuntimePreparationDirective{PackageSpec: "managed-acp@1.2.3"}
	deadlineCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	bounded, err := managedRuntimePreparationWithRemainingBudget(deadlineCtx, preparation)
	if err != nil {
		t.Fatalf("bounded preparation: %v", err)
	}
	if bounded.RemainingBudgetSeconds < 28 || bounded.RemainingBudgetSeconds > 30 {
		t.Fatalf("remaining budget = %d, want the caller's deadline", bounded.RemainingBudgetSeconds)
	}
	if preparation.RemainingBudgetSeconds != 0 {
		t.Fatal("budget calculation mutated the caller's directive")
	}
	expiredCtx, expiredCancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer expiredCancel()
	if _, err := managedRuntimePreparationWithRemainingBudget(expiredCtx, preparation); err == nil {
		t.Fatal("accepted an expired recovery deadline")
	}
	unbounded, err := managedRuntimePreparationWithRemainingBudget(context.Background(), preparation)
	if err != nil || unbounded.RemainingBudgetSeconds != 0 {
		t.Fatalf("unbounded preparation = (%#v, %v), want no explicit budget", unbounded, err)
	}
}

func TestManagedRuntimeWorkspaceOwnerResolution(t *testing.T) {
	manager := &Manager{}
	info := &WorkspaceInfo{OwnerUserID: "workspace-owner"}
	if got := manager.managedRuntimeWorkspaceOwnerUserID(context.Background(), info); got != "workspace-owner" {
		t.Fatalf("workspace owner = %q, want the recorded owner", got)
	}
	identity := authn.WithIdentity(context.Background(), authn.Identity{UserID: "actor-a"})
	if got := manager.managedRuntimeWorkspaceOwnerUserID(identity, info); got != "actor-a" {
		t.Fatalf("actor owner = %q, want the authenticated actor", got)
	}
	if got := manager.managedRuntimeWorkspaceOwnerUserID(context.Background(), &WorkspaceInfo{}); got != "" {
		t.Fatalf("missing owner = %q, want empty", got)
	}
	manager.SetManagedRuntimeSingleUserOwner(func() (string, bool) { return "system", true })
	if got := manager.managedRuntimeWorkspaceOwnerUserID(context.Background(), &WorkspaceInfo{}); got != "system" {
		t.Fatalf("disabled-mode fallback = %q, want system", got)
	}
	manager.SetManagedRuntimeSingleUserOwner(func() (string, bool) { return "system", false })
	if got := manager.managedRuntimeWorkspaceOwnerUserID(context.Background(), &WorkspaceInfo{}); got != "" {
		t.Fatalf("enabled-mode fallback = %q, want empty", got)
	}
	synthetic := authn.WithIdentity(context.Background(), authn.Identity{UserID: "system", Synthetic: true})
	if got := manager.managedRuntimeWorkspaceOwnerUserID(synthetic, &WorkspaceInfo{OwnerUserID: "workspace-owner"}); got != "workspace-owner" {
		t.Fatalf("synthetic actor with owned workspace = %q, want the workspace owner", got)
	}
}

// @covers AC-AGENTS-MANAGED-RUNTIME-RECOVERY-007.18
func TestManagedRuntimeBackgroundOwnerReuse(t *testing.T) {
	manager := &Manager{}
	manager.SetManagedRuntimeSingleUserOwner(func() (string, bool) { return "system", true })
	background := manager.managedRuntimeWorkspaceOwnerUserID(context.Background(), &WorkspaceInfo{})
	interactive := manager.managedRuntimeWorkspaceOwnerUserID(
		authn.WithIdentity(context.Background(), authn.Identity{UserID: "system", Synthetic: true}),
		&WorkspaceInfo{},
	)
	if background != interactive || background != "system" {
		t.Fatalf("background/interactive owners = (%q, %q), want the same single-user owner", background, interactive)
	}
	if managedruntime.RepairOwnerScopeTask(background) != managedruntime.RepairOwnerScopeTask(interactive) {
		t.Fatal("interactive and background disabled-mode launches used different task scopes")
	}
	workspaceOwned := manager.managedRuntimeWorkspaceOwnerUserID(context.Background(), &WorkspaceInfo{OwnerUserID: "workspace-owner"})
	if workspaceOwned != "workspace-owner" {
		t.Fatalf("owned workspace background owner = %q, want workspace owner", workspaceOwned)
	}
	syntheticOwned := manager.managedRuntimeWorkspaceOwnerUserID(
		authn.WithIdentity(context.Background(), authn.Identity{UserID: "system", Synthetic: true}),
		&WorkspaceInfo{OwnerUserID: "workspace-owner"},
	)
	if syntheticOwned != workspaceOwned {
		t.Fatalf("synthetic owned-workspace owner = %q, want %q", syntheticOwned, workspaceOwned)
	}
}

func TestManagedRuntimeInstallerEnvironmentDigestIncludesRequestOverrides(t *testing.T) {
	base := managedRuntimeInstallerEnvironmentDigest(nil, nil, nil)
	override := managedRuntimeInstallerEnvironmentDigest(nil, nil, map[string]string{
		"NPM_CONFIG_REGISTRY": "https://registry.example.test/",
	})
	if base == override {
		t.Fatal("request installer override did not change the installation identity")
	}
	generated := managedRuntimeInstallerEnvironmentDigest(nil, nil, map[string]string{
		"KANDEV_TASK_ID":    "task-a",
		"KANDEV_SESSION_ID": "session-a",
	})
	if generated != base {
		t.Fatal("generated launch identifiers changed the installation identity")
	}
}
