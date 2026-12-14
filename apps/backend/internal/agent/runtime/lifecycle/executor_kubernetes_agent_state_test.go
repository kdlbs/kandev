package lifecycle

import (
	"context"
	"encoding/json"
	"io/fs"
	"os"
	"path"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/agents"
	kubeexecutor "github.com/kdlbs/kandev/apps/backend/internal/agent/kubernetes"
	agentctl "github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/agentctl"
	"github.com/kdlbs/kandev/apps/backend/internal/common/acpprovider"
	"github.com/kdlbs/kandev/apps/backend/internal/common/launchwrapper"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func durableStateRequest(layout kubeexecutor.StorageLayout) *ExecutorCreateRequest {
	return &ExecutorCreateRequest{
		SessionID: "session-durable",
		TaskID:    "task-durable",
		Env:       map[string]string{"OPENAI_API_KEY": "sk-test"},
		Metadata: map[string]interface{}{
			metadataKubernetesTaskOwned:               true,
			MetadataKeyKubernetesStorageLayout:        string(layout),
			MetadataKeyKubernetesWorkspaceMode:        string(kubeexecutor.WorkspaceModeManagedPVC),
			MetadataKeyKubernetesRuntimeWorkspaceMode: string(kubeexecutor.WorkspaceModeManagedPVC),
		},
		AgentConfig: agents.NewCodexACP(),
	}
}

func TestKubernetesSessionEnvironmentAddsQualifiedDurableState(t *testing.T) {
	req := durableStateRequest(kubeexecutor.StorageLayoutSplitV1)
	env := kubernetesSessionEnvironment(req)
	want := path.Join(kubernetesDurableStateSessionsRoot, kubernetesSessionIDHash(req.SessionID), "codex")
	require.Equal(t, want, env["CODEX_HOME"])
	require.NotEqual(t, env["HOME"], env["CODEX_HOME"])
}

func TestKubernetesSessionEnvironmentQualifiesGatewayDelivery(t *testing.T) {
	req := durableStateRequest(kubeexecutor.StorageLayoutSplitV1)
	req.Env = map[string]string{}
	req.ProviderGatewayAuth = &acpprovider.GatewayAuth{MethodID: "gateway", Meta: map[string]any{"gateway": map[string]any{}}}
	env := kubernetesSessionEnvironment(req)
	require.NotEmpty(t, env["CODEX_HOME"])
}

func TestKubernetesSessionEnvironmentClassifiesActiveFileCredential(t *testing.T) {
	tests := []struct {
		name        string
		credentials string
		wantDurable bool
	}{
		{
			name:        "active Codex auth file disables durable state",
			credentials: `["agent:codex-acp:files:0"]`,
		},
		{
			name:        "empty selection keeps durable state",
			credentials: `[]`,
			wantDurable: true,
		},
		{
			name:        "sibling agent file copy keeps durable state",
			credentials: `["agent:claude-acp:files:0"]`,
			wantDurable: true,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			req := durableStateRequest(kubeexecutor.StorageLayoutSplitV1)
			req.Metadata["remote_credentials"] = test.credentials
			env := kubernetesSessionEnvironment(req)
			if test.wantDurable {
				require.NotEmpty(t, env["CODEX_HOME"])
			} else {
				require.Empty(t, env["CODEX_HOME"])
			}
		})
	}
}

func TestKubernetesSessionEnvironmentGatesDurableStateOnEffectiveRuntime(t *testing.T) {
	tests := map[string]func(*ExecutorCreateRequest){
		"managed bridge below minimum floor": func(req *ExecutorCreateRequest) {
			req.ManagedRuntimeVersion = "2.12.0"
		},
		"external Codex binary": func(req *ExecutorCreateRequest) {
			req.Env["CODEX_PATH"] = "/opt/custom/codex"
		},
		"template external Codex binary": func(req *ExecutorCreateRequest) {
			req.Metadata[MetadataKeyKubernetesPodTemplateYAML] = codexPodTemplateWithEnv("CODEX_PATH", "/opt/custom/codex")
		},
		"passthrough launch": func(req *ExecutorCreateRequest) {
			req.IsPassthrough = true
		},
		"non-ACP protocol": func(req *ExecutorCreateRequest) {
			req.Protocol = "rest"
		},
		"wrapped external Codex binary": func(req *ExecutorCreateRequest) {
			req.LaunchWrapper = launchwrapper.Profile([]string{"env", "CODEX_PATH=/opt/custom/codex"})
		},
		"wrapped Codex home": func(req *ExecutorCreateRequest) {
			req.LaunchWrapper = launchwrapper.Profile([]string{"env", "CODEX_HOME=/tmp/other"})
		},
	}
	for name, mutate := range tests {
		t.Run(name, func(t *testing.T) {
			req := durableStateRequest(kubeexecutor.StorageLayoutSplitV1)
			mutate(req)
			require.Empty(t, kubernetesSessionEnvironment(req)["CODEX_HOME"])
		})
	}
	for _, version := range []string{"2.12.1", "2.12.2", "2.13.0", "3.0.0"} {
		req := durableStateRequest(kubeexecutor.StorageLayoutSplitV1)
		req.ManagedRuntimeVersion = version
		req.LaunchWrapper = launchwrapper.Profile([]string{"sandbox-wrapper"})
		require.NotEmpty(t, kubernetesSessionEnvironment(req)["CODEX_HOME"], version)
	}
}

func TestKubernetesSessionStateStaysPinnedAcrossCredentialChange(t *testing.T) {
	req := durableStateRequest(kubeexecutor.StorageLayoutSplitV1)
	plan, durable, err := kubernetesResolveSessionAgentState(req)
	require.NoError(t, err)
	require.True(t, durable)
	req.Metadata[MetadataKeyKubernetesAgentStatePolicy] = string(agents.StatePolicyDurableStateRoot)
	req.Metadata[MetadataKeyKubernetesAgentStateHome] = plan.Dir

	req.Metadata["remote_credentials"] = `["agent:codex-acp:files:0"]`
	_, durable, err = kubernetesResolveSessionAgentState(req)
	require.ErrorContains(t, err, "incompatible with the current credentials")
	require.False(t, durable)
}

func TestKubernetesLegacyResumeKeepsEphemeralHome(t *testing.T) {
	req := durableStateRequest(kubeexecutor.StorageLayoutSplitV1)
	req.PreviousExecutionID = "legacy-execution"
	_, durable, err := kubernetesResolveSessionAgentState(req)
	require.NoError(t, err)
	require.False(t, durable)
}

func TestKubernetesSessionStateKeepsRecordedEphemeralHome(t *testing.T) {
	req := durableStateRequest(kubeexecutor.StorageLayoutSplitV1)
	req.Metadata[MetadataKeyKubernetesAgentStatePolicy] = string(agents.StatePolicyEphemeralHomeOnly)
	req.Metadata[MetadataKeyKubernetesAgentStateHome] = ""
	_, durable, err := kubernetesResolveSessionAgentState(req)
	require.NoError(t, err)
	require.False(t, durable)
	require.Empty(t, kubernetesSessionEnvironment(req)["CODEX_HOME"])
}

func TestKubernetesSessionStateKeepsRecordedDurableHome(t *testing.T) {
	req := durableStateRequest(kubeexecutor.StorageLayoutSplitV1)
	plan, durable, err := kubernetesResolveSessionAgentState(req)
	require.NoError(t, err)
	require.True(t, durable)
	req.Metadata[MetadataKeyKubernetesAgentStatePolicy] = string(agents.StatePolicyDurableStateRoot)
	req.Metadata[MetadataKeyKubernetesAgentStateHome] = plan.Dir
	reloaded, durable, err := kubernetesResolveSessionAgentState(req)
	require.NoError(t, err)
	require.True(t, durable)
	require.Equal(t, plan.Dir, reloaded.Dir)
	require.Equal(t, plan.Dir, kubernetesSessionEnvironment(req)["CODEX_HOME"])
}

func TestKubernetesAgentStateMetadataPersistsAcrossResume(t *testing.T) {
	filtered := FilterPersistentMetadata(map[string]interface{}{
		MetadataKeyKubernetesAgentStatePolicy: string(agents.StatePolicyDurableStateRoot),
		MetadataKeyKubernetesAgentStateHome:   "/var/lib/kandev/sessions/hash/codex",
	})
	require.Equal(t, string(agents.StatePolicyDurableStateRoot), filtered[MetadataKeyKubernetesAgentStatePolicy])
	require.Equal(t, "/var/lib/kandev/sessions/hash/codex", filtered[MetadataKeyKubernetesAgentStateHome])
}

func TestKubernetesInvalidCommandPrefixCannotQualifyWrapper(t *testing.T) {
	mgr := &Manager{logger: newTestLogger()}
	wrapper := mgr.profileLaunchWrapper(
		&AgentProfileInfo{CommandPrefix: `greywall "unterminated`}, "codex-acp",
	)
	require.True(t, wrapper.IsZero())
	// The launch path rejects the same invalid prefix during command
	// construction; TestManager_LaunchBuildExecutionFailureRollsBackCreatedInstance
	// verifies the created instance is torn down and no agentctl starts.
}

func TestKubernetesOpaqueWrapperScriptStaysEphemeral(t *testing.T) {
	req := durableStateRequest(kubeexecutor.StorageLayoutSplitV1)
	req.LaunchWrapper = launchwrapper.Profile([]string{"sh", "-c", "exec env CODEX_PATH=${CODEX_BIN} npx codex-acp"})
	require.Empty(t, kubernetesSessionEnvironment(req)["CODEX_HOME"])
}

func TestKubernetesSessionEnvironmentRespectsTemplateCodexHome(t *testing.T) {
	template := codexPodTemplateWithEnv("CODEX_HOME", "/opt/custom/codex-home")
	tests := map[string]func(*ExecutorCreateRequest){
		"fresh launch template": func(req *ExecutorCreateRequest) {
			req.Metadata[MetadataKeyKubernetesPodTemplateYAML] = template
		},
		"recorded replacement template": func(req *ExecutorCreateRequest) {
			profile := kubeexecutor.ProfileConfig{
				Platform:        kubeexecutor.PlatformLinuxAMD64,
				MainContainer:   "kandev-agent",
				PodTemplateYAML: template,
				Workspace: kubeexecutor.WorkspaceConfig{
					Mode: kubeexecutor.WorkspaceModeManagedPVC, Size: "1Gi",
					AccessModes: []string{"ReadWriteOnce"},
				},
			}
			raw, err := json.Marshal(profile)
			require.NoError(t, err)
			req.Metadata[MetadataKeyKubernetesProfileSnapshot] = string(raw)
		},
	}
	for name, mutate := range tests {
		t.Run(name, func(t *testing.T) {
			req := durableStateRequest(kubeexecutor.StorageLayoutSplitV1)
			mutate(req)
			require.Empty(t, kubernetesSessionEnvironment(req)["CODEX_HOME"])
		})
	}
}

func TestKubernetesSessionEnvironmentTreatsGeneratedCodexHomeAsDefault(t *testing.T) {
	req := durableStateRequest(kubeexecutor.StorageLayoutSplitV1)
	req.Env = kubernetesSessionEnvironment(req)
	plan, ok := kubernetesResolveAgentState(req)
	require.True(t, ok)
	require.Equal(t, plan.Dir, req.Env["CODEX_HOME"])
	require.Equal(t, plan.Dir, kubernetesSessionEnvironment(req)["CODEX_HOME"],
		"replacement resolution must keep the same durable home")
}

func codexPodTemplateWithEnv(name, value string) string {
	return `apiVersion: v1
kind: PodTemplate
template:
  spec:
    containers:
      - name: kandev-agent
        image: example.test/agent:latest
        env:
          - name: ` + name + `
            value: ` + value + `
`
}

func TestKubernetesSessionEnvironmentKeepsLegacyAndOverridesEphemeral(t *testing.T) {
	for name, mutate := range map[string]func(*ExecutorCreateRequest){
		"legacy layout": func(req *ExecutorCreateRequest) {
			req.Metadata[MetadataKeyKubernetesStorageLayout] = ""
		},
		"operator override": func(req *ExecutorCreateRequest) {
			req.Env["CODEX_HOME"] = "/custom/codex"
		},
		"no credential delivery": func(req *ExecutorCreateRequest) {
			req.Env = map[string]string{}
		},
		"unqualified agent": func(req *ExecutorCreateRequest) {
			req.AgentConfig = agents.NewClaudeACP()
		},
	} {
		t.Run(name, func(t *testing.T) {
			req := durableStateRequest(kubeexecutor.StorageLayoutSplitV1)
			mutate(req)
			env := kubernetesSessionEnvironment(req)
			if name == "operator override" {
				require.Equal(t, "/custom/codex", env["CODEX_HOME"])
				return
			}
			require.Empty(t, env["CODEX_HOME"])
		})
	}
}

func TestKubernetesDurableJournalPathUsesStatePlane(t *testing.T) {
	req := durableStateRequest(kubeexecutor.StorageLayoutSplitV1)
	req.DurableJournalOwnerID = "owner-1"
	create := &agentctl.CreateInstanceRequest{}
	applyKubernetesDurableJournalPath(create, req)
	require.Equal(t,
		"/var/lib/kandev/agentctl-journals/owner-1/delivery.bbolt",
		create.DurableJournalPath,
	)
	require.NotContains(t, create.DurableJournalPath, "\\")

	req.Metadata[MetadataKeyKubernetesStorageLayout] = ""
	create.DurableJournalPath = ""
	applyKubernetesDurableJournalPath(create, req)
	require.Equal(t,
		"/workspace/.kandev/agentctl-journals/owner-1/delivery.bbolt",
		create.DurableJournalPath,
	)
	require.NotContains(t, create.DurableJournalPath, "\\")
}

func TestKubernetesTaskStorageLayoutPinsNewManagedClaims(t *testing.T) {
	req := durableStateRequest(kubeexecutor.StorageLayoutSplitV1)
	record := &models.KubernetesEnvironment{}
	layout, err := kubernetesTaskStorageLayout(req, record)
	require.NoError(t, err)
	require.Equal(t, kubeexecutor.StorageLayoutSplitV1, layout)

	req.Metadata[MetadataKeyKubernetesWorkspaceMode] = string(kubeexecutor.WorkspaceModeExistingClaim)
	record = &models.KubernetesEnvironment{}
	layout, err = kubernetesTaskStorageLayout(req, record)
	require.NoError(t, err)
	require.Equal(t, kubeexecutor.StorageLayoutLegacy, layout)

	record = &models.KubernetesEnvironment{Metadata: map[string]interface{}{MetadataKeyKubernetesPodUID: "legacy"}}
	layout, err = kubernetesTaskStorageLayout(req, record)
	require.NoError(t, err)
	require.Equal(t, kubeexecutor.StorageLayoutLegacy, layout)

	record = &models.KubernetesEnvironment{StorageLayout: "split-v1"}
	layout, err = kubernetesTaskStorageLayout(req, record)
	require.NoError(t, err)
	require.Equal(t, kubeexecutor.StorageLayoutSplitV1, layout)
}

func TestKubernetesRecordedWorkspaceRejectsSplitOnExistingClaim(t *testing.T) {
	err := validateKubernetesRecordedWorkspace(kubernetesRecordedState{
		workspaceMode: kubeexecutor.WorkspaceModeExistingClaim,
		storageLayout: kubeexecutor.StorageLayoutSplitV1,
	})
	require.Error(t, err)
}

type memoryAgentStateFiles map[string][]byte

func (m memoryAgentStateFiles) ReadFile(_ context.Context, path string) ([]byte, error) {
	data, ok := m[path]
	if !ok {
		return nil, fs.ErrNotExist
	}
	return append([]byte(nil), data...), nil
}

func (m memoryAgentStateFiles) WriteFile(_ context.Context, path string, data []byte, _ os.FileMode) error {
	m[path] = append([]byte(nil), data...)
	return nil
}

func TestKubernetesTaskPodReplacementKeepsSplitV1Layout(t *testing.T) {
	f := newTaskPodFixture(t)
	original := f.launch(t, 1)
	require.Equal(t, string(kubeexecutor.StorageLayoutSplitV1),
		getMetadataString(original.Metadata, MetadataKeyKubernetesStorageLayout))
	require.Len(t, f.resources.createdPods, 1)

	f.restartBackend(t)
	f.control.reboot()
	f.resources.mu.Lock()
	f.resources.pod = nil
	f.resources.nextPodUID = "replacement-uid"
	f.resources.mu.Unlock()

	req := taskPodRequest(1)
	req.InstanceID = "replacement-execution"
	req.PreviousExecutionID = original.InstanceID
	req.Metadata = cloneKubernetesMetadata(original.Metadata)
	req.Metadata[MetadataKeyKubernetesAuthMode] = "in_cluster"
	req.Metadata[MetadataKeyKubernetesConfigNamespace] = "kandev-agents"
	req.Metadata[MetadataKeyKubernetesRequestTimeoutSeconds] = "30"
	resumed, err := f.runtime.CreateInstance(context.Background(), req)
	require.NoError(t, err)
	require.Equal(t, "replacement-uid", resumed.Metadata[MetadataKeyKubernetesPodUID])
	require.Len(t, f.resources.createdPods, 2)

	replacement := f.resources.createdPods[1]
	require.Equal(t, string(kubeexecutor.StorageLayoutSplitV1),
		getMetadataString(resumed.Metadata, MetadataKeyKubernetesStorageLayout))
	requireVolumeMount(t, replacement.Spec.Containers[0].VolumeMounts,
		kubeexecutor.WorkspaceVolumeName, kubeexecutor.WorkspaceMountPath, kubeexecutor.WorkspaceContentSubPath)
	requireVolumeMount(t, replacement.Spec.Containers[0].VolumeMounts,
		kubeexecutor.WorkspaceVolumeName, kubeexecutor.StateMountPath, kubeexecutor.StateContentSubPath)
	require.Empty(t, replacement.Spec.InitContainers)
}

func requireVolumeMount(t *testing.T, mounts []corev1.VolumeMount, name, mountPath, subPath string) {
	t.Helper()
	for _, mount := range mounts {
		if mount.Name == name && mount.MountPath == mountPath && mount.SubPath == subPath {
			return
		}
	}
	t.Fatalf("missing mount %s at %s (subPath %q) in %#v", name, mountPath, subPath, mounts)
}

func TestKubernetesRetainedPodAttachmentInstallsCodexEphemeralConfig(t *testing.T) {
	tests := []struct {
		name       string
		hostConfig []byte
		bundleIDs  string
		wantModel  string
		wantErr    string
	}{
		{
			name:       "portable bundle and overlay",
			hostConfig: []byte(`model = "gpt-5"` + "\n"),
			bundleIDs:  `["codex.config"]`,
			wantModel:  "gpt-5",
		},
		{
			name:      "missing portable bundle still installs overlay",
			bundleIDs: `[]`,
		},
		{
			name:       "malformed portable bundle fails attachment",
			hostConfig: []byte(`model = [`),
			bundleIDs:  `["codex.config"]`,
			wantErr:    "parse Codex config.toml",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			require.NoError(t, os.MkdirAll(path.Join(home, ".codex"), 0o700))
			if test.hostConfig != nil {
				require.NoError(t, os.WriteFile(path.Join(home, ".codex", "config.toml"), test.hostConfig, 0o600))
			}

			req := durableStateRequest(kubeexecutor.StorageLayoutSplitV1)
			req.Metadata[MetadataKeyAgentConfigBundles] = test.bundleIDs
			req.Metadata[MetadataKeyKubernetesMainContainer] = "kandev-agent"
			req.Env = kubernetesSessionEnvironment(req)
			files := &kubernetesFilePodExecutor{files: map[string][]byte{}, readErrs: map[string]error{}}
			runtime := &kubernetesRuntimeClient{
				streams: kubeexecutor.NewStreamOperations(files, &recordingKubernetesForwarder{}),
			}
			pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "pod", Namespace: "ns"}}
			err := (&KubernetesExecutor{}).prepareSharedKubernetesAgentConfig(
				context.Background(), runtime, req, pod, "kandev-agent",
			)
			if test.wantErr != "" {
				require.ErrorContains(t, err, test.wantErr)
				return
			}
			require.NoError(t, err)
			plan, ok := kubernetesResolveAgentState(req)
			require.True(t, ok)
			config := string(files.files[path.Join(plan.Dir, "config.toml")])
			require.Contains(t, config, "cli_auth_credentials_store")
			require.Contains(t, config, "ephemeral")
			if test.wantModel != "" {
				require.Contains(t, config, test.wantModel)
			}
		})
	}
}

func TestKubernetesSecondCodexSessionOnExistingPodInstallsStateConfig(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	files := &kubernetesFilePodExecutor{files: map[string][]byte{}, readErrs: map[string]error{}}
	f := newTaskPodFixture(t)
	f.execs.execFunc = files.Exec

	first := codexTaskPodRequest(1)
	firstInstance, err := f.runtime.CreateInstance(context.Background(), first)
	require.NoError(t, err)
	require.NotEmpty(t, firstInstance.SessionID)
	_, err = f.database.Exec(`UPDATE task_environments SET status = 'ready' WHERE id = 'environment-1'`)
	require.NoError(t, err)

	second := codexTaskPodRequest(2)
	secondInstance, err := f.runtime.CreateInstance(context.Background(), second)
	require.NoError(t, err)
	require.NotEmpty(t, secondInstance.SessionID)
	require.Len(t, f.resources.createdPods, 1, "the second session must reuse the task Pod")
	require.Contains(t, f.control.active, secondInstance.InstanceID)

	stateDir := path.Join(kubernetesDurableStateSessionsRoot, kubernetesSessionIDHash(second.SessionID), "codex")
	config := string(files.files[path.Join(stateDir, "config.toml")])
	require.Contains(t, config, "cli_auth_credentials_store")
	require.Contains(t, config, "ephemeral")
}

func TestKubernetesSecondCodexSessionRejectsMalformedPortableConfig(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	files := &kubernetesFilePodExecutor{files: map[string][]byte{}, readErrs: map[string]error{}}
	f := newTaskPodFixture(t)
	f.execs.execFunc = files.Exec

	first := codexTaskPodRequest(1)
	_, err := f.runtime.CreateInstance(context.Background(), first)
	require.NoError(t, err)
	_, err = f.database.Exec(`UPDATE task_environments SET status = 'ready' WHERE id = 'environment-1'`)
	require.NoError(t, err)

	require.NoError(t, os.MkdirAll(path.Join(home, ".codex"), 0o700))
	require.NoError(t, os.WriteFile(path.Join(home, ".codex", "config.toml"), []byte("model = ["), 0o600))
	second := codexTaskPodRequest(2)
	second.Metadata[MetadataKeyAgentConfigBundles] = `["codex.config"]`
	_, err = f.runtime.CreateInstance(context.Background(), second)
	require.ErrorContains(t, err, "parse Codex config.toml")
	require.NotContains(t, f.control.active, second.InstanceID)
	require.Len(t, f.resources.createdPods, 1)
}

func codexTaskPodRequest(number int) *ExecutorCreateRequest {
	req := taskPodRequest(number)
	req.AgentConfig = agents.NewCodexACP()
	req.Env["OPENAI_API_KEY"] = "sk-test"
	req.Metadata[MetadataKeyAgentConfigBundles] = `[]`
	return req
}

func TestKubernetesAgentStateConfigMergesPortableAndRetainedConfig(t *testing.T) {
	req := durableStateRequest(kubeexecutor.StorageLayoutSplitV1)
	home := kubernetesSessionHome(req)
	plan, ok := kubernetesResolveAgentState(req)
	require.True(t, ok)
	files := memoryAgentStateFiles{
		path.Join(home, ".codex", "config.toml"): []byte("model = \"gpt-5\"\n"),
	}
	executor := &KubernetesExecutor{}
	require.NoError(t, executor.materializeKubernetesAgentStateConfig(context.Background(), files, req, home))
	merged := string(files[path.Join(plan.Dir, "config.toml")])
	require.Contains(t, merged, "gpt-5")
	require.Contains(t, merged, "cli_auth_credentials_store")
	require.Contains(t, merged, "ephemeral")

	files[path.Join(home, ".codex", "config.toml")] = []byte("model = \"host-updated\"\n")
	req.Env = kubernetesSessionEnvironment(req)
	require.NoError(t, executor.materializeKubernetesAgentStateConfig(context.Background(), files, req, home))
	retained := string(files[path.Join(plan.Dir, "config.toml")])
	require.Contains(t, retained, "gpt-5", "replacement must preserve the retained durable config")
	require.NotContains(t, retained, "host-updated")
}
