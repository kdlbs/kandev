package executor

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/task/models"
)

func TestGetExecutionBySessionDoesNotTreatStoppedRuntimeAsStarting(t *testing.T) {
	repo := newMockRepository()
	setupLiveResumeTestFixture(repo)
	repo.sessions["sess-1"].State = models.TaskSessionStateRunning
	repo.sessions["sess-1"].UpdatedAt = time.Now().UTC()
	repo.executorsRunning["sess-1"].Status = models.ExecutorRunningStatusStopped

	exec := newTestExecutor(t, &mockAgentManager{}, repo)
	if execution, ok := exec.GetExecutionBySession("sess-1"); ok || execution != nil {
		t.Fatalf("GetExecutionBySession() = (%#v, %v), want no execution for stopped runtime", execution, ok)
	}
}

// TestResolveExecutorConfig_PropagatesSSHShell pins the contract that the
// shell selection saved on an SSH executor profile lands in launch metadata
// under MetadataKeySSHShell. Without this, sshShellFromMetadata returns
// empty and WrapLoginShell silently falls back to bash — so a user who
// installed npx under zsh+nvm sees a misleading "npx not found" preflight
// error while the readiness probe (which takes shell straight from the
// request body) reports the agent as available.
func TestResolveExecutorConfig_PropagatesSSHShell(t *testing.T) {
	repo := newMockRepository()
	exec := newTestExecutor(t, &mockAgentManager{}, repo)

	repo.executors["exec-ssh-1"] = &models.Executor{
		ID:   "exec-ssh-1",
		Type: models.ExecutorTypeSSH,
		Config: map[string]string{
			"ssh_host": "example.com",
		},
	}
	repo.executorProfiles["prof-1"] = &models.ExecutorProfile{
		ID:         "prof-1",
		ExecutorID: "exec-ssh-1",
		Config: map[string]string{
			"ssh_shell": "zsh",
		},
	}

	cfg := exec.resolveExecutorConfig(context.Background(), "exec-ssh-1", "ws-1", map[string]interface{}{
		"executor_profile_id": "prof-1",
	})

	got, _ := cfg.Metadata[lifecycle.MetadataKeySSHShell].(string)
	if got != "zsh" {
		t.Fatalf("metadata[%q] = %q, want %q", lifecycle.MetadataKeySSHShell, got, "zsh")
	}
}

func TestApplyProfileOmitsRuntimeCredentialReferences(t *testing.T) {
	repo := newMockRepository()
	repo.executorProfiles["profile-1"] = &models.ExecutorProfile{EnvVars: []models.ProfileEnvVar{
		{Key: "AGENTCTL_AUTH_TOKEN", SecretID: "profile-auth"},
		{Key: "AGENTCTL_BOOTSTRAP_NONCE", SecretID: "profile-bootstrap"},
		{Key: "CONTAINER_AGENTCTL_CONTROL_TOKEN", SecretID: "profile-control"},
		{Key: "ORDINARY_TOKEN", SecretID: "ordinary-secret"},
	}}
	e := newTestExecutor(t, &mockAgentManager{}, repo)
	metadata := map[string]interface{}{}
	cfg := executorConfig{}
	if err := e.applyProfile(t.Context(), "profile-1", &cfg, metadata); err != nil {
		t.Fatal(err)
	}
	if metadata["env_secret_id_ORDINARY_TOKEN"] != "ordinary-secret" {
		t.Fatal("ordinary profile credential was not projected")
	}
	for _, key := range []string{
		lifecycle.MetadataKeyAuthTokenSecret, lifecycle.MetadataKeyBootstrapNonceSecret, lifecycle.MetadataKeyContainerControlAuthSecret,
	} {
		if _, exists := metadata[key]; exists {
			t.Fatalf("profile projected reserved runtime credential %q", key)
		}
	}
}

type executorConfigWorkspaceRepository struct {
	*mockRepository
	workspace    *models.Workspace
	workspaceErr error
}

func executorTestStringPointer(value string) *string {
	return &value
}

func (r *executorConfigWorkspaceRepository) GetWorkspace(context.Context, string) (*models.Workspace, error) {
	return r.workspace, r.workspaceErr
}

func TestResolveExecutorConfigUsesImplicitLocalOnlyWithoutSelection(t *testing.T) {
	tests := []struct {
		name         string
		executorID   string
		metadata     map[string]interface{}
		workspace    *models.Workspace
		workspaceErr error
		wantType     string
		wantID       string
		wantImplicit bool
	}{
		{name: "no selection stays implicit", wantImplicit: true},
		{name: "explicit unresolved executor stays unknown", executorID: "missing-executor", wantID: "missing-executor"},
		{name: "unresolved profile stays unknown", metadata: map[string]interface{}{"executor_profile_id": "missing-profile"}},
		{name: "metadata executor identity stays unknown", metadata: map[string]interface{}{"executor_id": "missing-executor"}},
		{
			name:      "unresolved workspace default stays unknown",
			workspace: &models.Workspace{DefaultExecutorID: executorTestStringPointer("missing-default")},
			wantID:    "missing-default",
		},
		{name: "workspace default read error stays unknown", workspaceErr: errors.New("workspace read failed")},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			repo := &executorConfigWorkspaceRepository{
				mockRepository: newMockRepository(),
				workspace:      test.workspace,
				workspaceErr:   test.workspaceErr,
			}
			exec := newTestExecutor(t, &mockAgentManager{}, repo)
			cfg := exec.resolveExecutorConfig(context.Background(), test.executorID, "workspace-config", test.metadata)
			if cfg.ExecutorType != test.wantType || cfg.ExecutorID != test.wantID || cfg.ImplicitSelection != test.wantImplicit {
				t.Fatalf("resolved executor = type %q ID %q implicit %v; want type %q ID %q implicit %v", cfg.ExecutorType, cfg.ExecutorID, cfg.ImplicitSelection, test.wantType, test.wantID, test.wantImplicit)
			}
		})
	}
}

// TestResolveExecutorConfig_AuthoritativeSSHKeys_ClobberTaskMetadata pins
// the security contract from B1 of the thermo-nuclear review: a task that
// supplies ssh_workdir_root or ssh_shell in its metadata MUST be
// overridden by the profile's value — including when the profile has no
// value set (empty wins). Without this, a task can redirect every remote
// command on launch to a host path or login shell of its choosing.
func TestResolveExecutorConfig_AuthoritativeSSHKeys_ClobberTaskMetadata(t *testing.T) {
	cases := []struct {
		name         string
		key          string
		profileValue string
		taskValue    string
		wantMetadata string // empty means the key should be present with ""
	}{
		{
			name:         "profile_wins_when_set",
			key:          lifecycle.MetadataKeySSHWorkdirRoot,
			profileValue: "/srv/kandev",
			taskValue:    "/etc",
			wantMetadata: "/srv/kandev",
		},
		{
			name:         "empty_profile_clobbers_task",
			key:          lifecycle.MetadataKeySSHWorkdirRoot,
			profileValue: "",
			taskValue:    "/etc",
			wantMetadata: "",
		},
		{
			name:         "shell_profile_wins_when_set",
			key:          lifecycle.MetadataKeySSHShell,
			profileValue: "zsh",
			taskValue:    "bash --norc",
			wantMetadata: "zsh",
		},
		{
			name:         "empty_shell_profile_clobbers_task",
			key:          lifecycle.MetadataKeySSHShell,
			profileValue: "",
			taskValue:    "bash --norc",
			wantMetadata: "",
		},
		{
			name:         "userns_profile_wins_when_set",
			key:          lifecycle.MetadataKeyAllowUserNamespaces,
			profileValue: "true",
			taskValue:    "false",
			wantMetadata: "true",
		},
		{
			name:         "empty_userns_profile_clobbers_task",
			key:          lifecycle.MetadataKeyAllowUserNamespaces,
			profileValue: "",
			taskValue:    "true",
			wantMetadata: "",
		},
		{
			name:         "empty_devcontainer_profile_clobbers_task",
			key:          lifecycle.MetadataKeyDevcontainer,
			profileValue: "",
			taskValue:    "true",
			wantMetadata: "",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := newMockRepository()
			exec := newTestExecutor(t, &mockAgentManager{}, repo)
			repo.executors["exec-ssh-1"] = &models.Executor{ID: "exec-ssh-1", Type: models.ExecutorTypeSSH}
			repo.executorProfiles["prof-1"] = &models.ExecutorProfile{
				ID:         "prof-1",
				ExecutorID: "exec-ssh-1",
				Config:     map[string]string{tc.key: tc.profileValue},
			}

			cfg := exec.resolveExecutorConfig(context.Background(), "exec-ssh-1", "ws-1", map[string]interface{}{
				"executor_profile_id": "prof-1",
				tc.key:                tc.taskValue,
			})

			got, _ := cfg.Metadata[tc.key].(string)
			if got != tc.wantMetadata {
				t.Fatalf("metadata[%q] = %q, want %q (profile=%q task=%q)",
					tc.key, got, tc.wantMetadata, tc.profileValue, tc.taskValue)
			}
		})
	}
}

// TestResolveExecutorConfig_PassthroughKeys_DontClobberTaskMetadata pins
// the inverse: ordinary passthrough keys (git_user_name etc.) keep their
// historical "only set if non-empty" semantics. A task-supplied value
// survives when the profile leaves the key blank. This is intentional
// for non-security-sensitive keys; flag explicitly if it ever needs to
// change.
func TestResolveExecutorConfig_PassthroughKeys_DontClobberTaskMetadata(t *testing.T) {
	repo := newMockRepository()
	exec := newTestExecutor(t, &mockAgentManager{}, repo)
	repo.executors["exec-ssh-1"] = &models.Executor{ID: "exec-ssh-1", Type: models.ExecutorTypeSSH}
	repo.executorProfiles["prof-1"] = &models.ExecutorProfile{
		ID:         "prof-1",
		ExecutorID: "exec-ssh-1",
		Config:     map[string]string{}, // profile has no git_user_name
	}

	cfg := exec.resolveExecutorConfig(context.Background(), "exec-ssh-1", "ws-1", map[string]interface{}{
		"executor_profile_id": "prof-1",
		"git_user_name":       "Task Author",
	})

	if got, _ := cfg.Metadata["git_user_name"].(string); got != "Task Author" {
		t.Fatalf("metadata[git_user_name] = %q, want task value to survive empty profile", got)
	}
}

// TestResolveExecutorConfig_AuthoritativeKeysClearedWithoutProfile pins
// AC-6 for the launch paths that attach no executor profile. The
// authoritative-key projection only runs inside applyProfile, so before
// this test a task whose metadata carried allow_user_namespaces="true"
// kept it whenever no profile was selected, the profile ID was stale, or
// the profile lookup failed — and DockerExecutor.buildContainerLaunchConfig
// reads that key verbatim, launching a relaxed container from purely
// task-supplied metadata. Task metadata is caller-writable through
// POST/PATCH /api/v1/tasks (task_http_handlers.go:924, :1576) and
// task.create/task.update over WS, none of which filter keys.
func TestResolveExecutorConfig_AuthoritativeKeysClearedWithoutProfile(t *testing.T) {
	cases := []struct {
		name      string
		profileID string
	}{
		{name: "no_profile_selected", profileID: ""},
		{name: "profile_id_does_not_resolve", profileID: "prof-missing"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			for _, key := range []string{
				lifecycle.MetadataKeyAllowUserNamespaces,
				lifecycle.MetadataKeyDevcontainer,
				lifecycle.MetadataKeyDevcontainerRebuild,
				lifecycle.MetadataKeySSHWorkdirRoot,
				lifecycle.MetadataKeySSHShell,
			} {
				t.Run(key, func(t *testing.T) {
					repo := newMockRepository()
					exec := newTestExecutor(t, &mockAgentManager{}, repo)
					repo.executors["exec-docker-1"] = &models.Executor{
						ID:   "exec-docker-1",
						Type: models.ExecutorTypeLocalDocker,
					}

					metadata := map[string]interface{}{key: "true"}
					if tc.profileID != "" {
						metadata["executor_profile_id"] = tc.profileID
					}
					cfg := exec.resolveExecutorConfig(context.Background(), "exec-docker-1", "ws-1", metadata)

					if got, _ := cfg.Metadata[key].(string); got != "" {
						t.Fatalf("metadata[%q] = %q, want it cleared when no profile supplies it", key, got)
					}
				})
			}
		})
	}
}

func TestResolveExecutorConfig_KubernetesProfileConfigClobbersTaskMetadata(t *testing.T) {
	repo := newMockRepository()
	exec := newTestExecutor(t, &mockAgentManager{}, repo)
	repo.executors["exec-k8s"] = &models.Executor{ID: "exec-k8s", Type: models.ExecutorTypeKubernetes}
	profileConfig := map[string]string{
		lifecycle.MetadataKeyKubernetesProfilePlatform:       "linux/arm64",
		lifecycle.MetadataKeyKubernetesProfileMainContainer:  "trusted-agent",
		lifecycle.MetadataKeyKubernetesPodTemplateYAML:       "trusted pod template",
		lifecycle.MetadataKeyKubernetesWorkspaceMode:         "existing_claim",
		lifecycle.MetadataKeyKubernetesWorkspaceSize:         "",
		lifecycle.MetadataKeyKubernetesWorkspaceStorageClass: "",
		lifecycle.MetadataKeyKubernetesWorkspaceAccessModes:  "",
		lifecycle.MetadataKeyKubernetesWorkspaceClaimName:    "trusted-claim",
	}
	repo.executorProfiles["profile-k8s"] = &models.ExecutorProfile{
		ID: "profile-k8s", ExecutorID: "exec-k8s", Config: profileConfig,
	}
	metadata := map[string]interface{}{"executor_profile_id": "profile-k8s"}
	for key := range profileConfig {
		metadata[key] = "hostile-task-override"
	}
	cfg := exec.resolveExecutorConfig(context.Background(), "exec-k8s", "ws-1", metadata)
	got := make(map[string]string, len(profileConfig))
	for key := range profileConfig {
		got[key], _ = cfg.Metadata[key].(string)
	}
	if !reflect.DeepEqual(got, profileConfig) {
		t.Fatalf("Kubernetes launch metadata = %#v, want authoritative profile config %#v", got, profileConfig)
	}
}

func TestResolveExecutorConfig_KubernetesProfileKeysDoNotClobberNonKubernetesMetadata(t *testing.T) {
	repo := newMockRepository()
	exec := newTestExecutor(t, &mockAgentManager{}, repo)
	repo.executors["exec-docker"] = &models.Executor{ID: "exec-docker", Type: models.ExecutorTypeLocalDocker}
	profileConfig := map[string]string{
		lifecycle.MetadataKeyKubernetesProfilePlatform:       "linux/arm64",
		lifecycle.MetadataKeyKubernetesProfileMainContainer:  "profile-agent",
		lifecycle.MetadataKeyKubernetesPodTemplateYAML:       "profile pod template",
		lifecycle.MetadataKeyKubernetesWorkspaceMode:         "empty_dir",
		lifecycle.MetadataKeyKubernetesWorkspaceSize:         "",
		lifecycle.MetadataKeyKubernetesWorkspaceStorageClass: "",
		lifecycle.MetadataKeyKubernetesWorkspaceAccessModes:  "",
		lifecycle.MetadataKeyKubernetesWorkspaceClaimName:    "",
	}
	repo.executorProfiles["profile-docker"] = &models.ExecutorProfile{
		ID: "profile-docker", ExecutorID: "exec-docker", Config: profileConfig,
	}
	want := map[string]string{
		lifecycle.MetadataKeyKubernetesProfilePlatform:       "task-platform",
		lifecycle.MetadataKeyKubernetesProfileMainContainer:  "task-container",
		lifecycle.MetadataKeyKubernetesPodTemplateYAML:       "task pod template",
		lifecycle.MetadataKeyKubernetesWorkspaceMode:         "task-mode",
		lifecycle.MetadataKeyKubernetesWorkspaceSize:         "task-size",
		lifecycle.MetadataKeyKubernetesWorkspaceStorageClass: "task-storage-class",
		lifecycle.MetadataKeyKubernetesWorkspaceAccessModes:  "task-access-modes",
		lifecycle.MetadataKeyKubernetesWorkspaceClaimName:    "task-claim",
	}
	metadata := map[string]interface{}{"executor_profile_id": "profile-docker"}
	for key, value := range want {
		metadata[key] = value
	}
	cfg := exec.resolveExecutorConfig(context.Background(), "exec-docker", "ws-1", metadata)
	got := make(map[string]string, len(want))
	for key := range want {
		got[key], _ = cfg.Metadata[key].(string)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("non-Kubernetes launch metadata = %#v, want task metadata unchanged %#v", got, want)
	}
}

// TestResolveExecutorConfigUsesProfileParentWhenWorkspaceDefaultMissing proves
// a selected profile's parent executor is resolved before a deleted workspace
// default turns a profile-only launch into an unresolved selection.
func TestResolveExecutorConfigUsesProfileParentWhenWorkspaceDefaultMissing(t *testing.T) {
	repo := &executorConfigWorkspaceRepository{
		mockRepository: newMockRepository(),
		workspace: &models.Workspace{
			DefaultExecutorID: executorTestStringPointer("deleted-default"),
		},
	}
	repo.executorProfiles["profile-profile"] = &models.ExecutorProfile{
		ID: "profile-profile", ExecutorID: "executor-docker", Name: "Docker profile",
	}
	repo.executors["executor-docker"] = &models.Executor{
		ID: "executor-docker", Type: models.ExecutorTypeLocalDocker,
	}
	exec := newTestExecutor(t, &mockAgentManager{}, repo)

	cfg := exec.resolveExecutorConfig(context.Background(), "", "workspace-config", map[string]interface{}{
		"executor_profile_id": "profile-profile",
	})
	if cfg.ResolutionErr != nil {
		t.Fatalf("resolveExecutorConfig error = %v", cfg.ResolutionErr)
	}
	if cfg.ExecutorID != "executor-docker" {
		t.Fatalf("executor ID = %q, want executor-docker", cfg.ExecutorID)
	}
	if cfg.ExecutorType != string(models.ExecutorTypeLocalDocker) {
		t.Fatalf("executor type = %q, want local_docker", cfg.ExecutorType)
	}
}

// TestResolveExecutorConfigRefusesDeletedProfileWithoutSelection proves a
// deleted profile with no workspace default is an unresolved concrete
// selection, not the unspecified standalone fallback.
func TestResolveExecutorConfigRefusesDeletedProfileWithoutSelection(t *testing.T) {
	repo := &executorConfigWorkspaceRepository{mockRepository: newMockRepository()}
	exec := newTestExecutor(t, &mockAgentManager{}, repo)

	cfg := exec.resolveExecutorConfig(context.Background(), "", "workspace-config", map[string]interface{}{
		"executor_profile_id": "deleted-profile",
	})
	if cfg.ResolutionErr == nil {
		t.Fatal("resolveExecutorConfig error = nil, want unresolved deleted profile")
	}
	if cfg.ImplicitSelection {
		t.Fatal("deleted profile must not become an implicit selection")
	}
	if err := exec.admitConcreteExecutorRuntime(cfg); !errors.Is(err, ErrExecutorRuntimeSelectionUnresolved) {
		t.Fatalf("admission error = %v, want unresolved selection", err)
	}
}

// TestResolveExecutorConfigAcceptsLegacyStandaloneTypeAliases proves legacy
// Office/task preferences that store a standalone type in the executor-ID field
// resolve without a saved executor row, while arbitrary IDs stay unresolved.
func TestResolveExecutorConfigAcceptsLegacyStandaloneTypeAliases(t *testing.T) {
	exec := newTestExecutor(t, &mockAgentManager{}, newMockRepository())
	for _, selection := range []models.ExecutorType{
		models.ExecutorTypeLocal, models.ExecutorType("local_pc"),
		models.ExecutorTypeWorktree, models.ExecutorTypeMockRemote,
	} {
		cfg := exec.resolveExecutorConfig(context.Background(), string(selection), "workspace-config", nil)
		if cfg.ResolutionErr != nil {
			t.Fatalf("%s resolution error = %v", selection, cfg.ResolutionErr)
		}
		if cfg.ExecutorType != string(selection) || cfg.ExecutorID != "" {
			t.Fatalf("%s resolved type=%q id=%q, want type alias with no concrete row",
				selection, cfg.ExecutorType, cfg.ExecutorID)
		}
	}
	cfg := exec.resolveExecutorConfig(context.Background(), "missing-executor", "workspace-config", nil)
	if cfg.ResolutionErr == nil {
		t.Fatal("arbitrary missing executor must stay unresolved")
	}
}
