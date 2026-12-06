package lifecycle

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"slices"

	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/agent/remoteauth"
	"github.com/kandev/kandev/internal/agent/usage"
	"github.com/kandev/kandev/internal/executors/authmode"
	"github.com/kandev/kandev/internal/task/models"
)

type usageExecutorReader interface {
	GetExecutor(context.Context, string) (*models.Executor, error)
}

// UsesDefaultHostAuth establishes whether the selected launch uses the host's
// default login files. Missing executor or credential-selection evidence leaves
// admission to the regular failure circuit.
func (m *Manager) UsesDefaultHostAuth(ctx context.Context, sessionID string, agent agents.Agent, home string, overrideKeys []string) bool {
	repo := m.executorProfileReader
	executors, ok := repo.(usageExecutorReader)
	if !ok {
		return false
	}
	session, err := repo.GetTaskSession(ctx, sessionID)
	if err != nil || session == nil {
		return false
	}
	task, err := repo.GetTask(ctx, session.TaskID)
	if err != nil || task == nil || getMetadataString(task.Metadata, models.MetaKeyAutomationRunID) != "" {
		return false
	}
	id, cfg := usageExecutorSelection(ctx, repo, session)
	if id == "" || !usageAuthConfiguration(cfg, task.Metadata) {
		return false
	}
	if !m.usageHasDefaultEnvironment(ctx, agent, task, sessionID, home, overrideKeys) {
		return false
	}
	kind := models.ExecutorType(id)
	if executor, err := executors.GetExecutor(ctx, id); err == nil && executor != nil && executor.DeletedAt == nil {
		kind = executor.Type
	}
	return usesHostAuthFiles(kind, agent, home, cfg)
}

// A missing ID signals that no default executor selection was established.
func usageExecutorSelection(ctx context.Context, repo ExecutorProfileReader, session *models.TaskSession) (string, *ExecutorCreateRequest) {
	id := session.ExecutorID
	cfg := &ExecutorCreateRequest{Metadata: make(map[string]interface{})}
	if session.ExecutorProfileID == "" {
		return id, cfg
	}
	profile, err := repo.GetExecutorProfile(ctx, session.ExecutorProfileID)
	if err != nil || profile == nil || len(profile.EnvVars) != 0 || profile.PrepareScript != "" {
		return "", nil
	}
	if id != "" && id != profile.ExecutorID {
		return "", nil
	}
	cfg.ExecutorProfileResolved = true
	cfg.ExecutorProfileConfig = profile.Config
	for key, value := range profile.Config {
		cfg.Metadata[key] = value
	}
	return profile.ExecutorID, cfg
}

func usageAuthConfiguration(req *ExecutorCreateRequest, metadata map[string]interface{}) bool {
	cfg := req.Metadata
	for _, key := range []string{"remote_credentials", "remote_auth_secrets", "remote_auth_target_home", "agent_config_bundles"} {
		if getMetadataString(cfg, key) == "" {
			cfg[key] = getMetadataString(metadata, key)
		}
	}
	return getMetadataString(cfg, "remote_auth_secrets") == "" &&
		getMetadataString(cfg, "remote_auth_target_home") == "" &&
		getMetadataString(cfg, "agent_config_bundles") == ""
}

func (m *Manager) usageHasDefaultEnvironment(ctx context.Context, agent agents.Agent, task *models.Task, sessionID, home string, keys []string) bool {
	keys, ok := m.usageCredentialOverrideKeys(ctx, agent, keys)
	if !ok {
		return false
	}
	definitions, err := m.repositoryEnvironmentDefinitions(ctx, task.ID, task.WorkspaceID)
	if err != nil {
		return false
	}
	for _, definition := range definitions {
		if slices.Contains(keys, definition.Key) || definition.Key == "HOME" || definition.Key == "USERPROFILE" {
			return false
		}
	}
	for _, key := range keys {
		if _, found := os.LookupEnv(key); found || key == "" {
			return false
		}
	}
	if execution, ok := m.GetExecutionBySessionID(sessionID); ok && execution != nil {
		if !usageExecutionHasDefaultEnvironment(execution, keys) {
			return false
		}
	}
	return filepath.IsAbs(home)
}

func usageExecutionHasDefaultEnvironment(execution *AgentExecution, keys []string) bool {
	if execution.AgentAuthMode == authmode.Executor || !execution.LaunchWrapper.IsZero() {
		return false
	}
	for key := range execution.RuntimeEnvironment() {
		if slices.Contains(keys, key) {
			return false
		}
	}
	return true
}

// Managed environment credentials take precedence over copied login files.
func (m *Manager) usageCredentialOverrideKeys(ctx context.Context, agent agents.Agent, keys []string) ([]string, bool) {
	keys = append(slices.Clone(keys), "XDG_CONFIG_HOME", "XDG_DATA_HOME", "OPENCODE_CONFIG",
		"OPENCODE_CONFIG_CONTENT", "OPENCODE_AUTH_CONTENT", "OPENCODE_API_KEY", "OPENCODE_GO_API_KEY",
		"OPENROUTER_API_KEY", "LLM_GATEWAY_API_KEY", "LLMGATEWAY_API_KEY")
	if auth := agent.RemoteAuth(); auth != nil {
		for _, method := range auth.Methods {
			if method.EnvVar != "" {
				keys = append(keys, method.EnvVar)
			}
		}
	}
	rt := agent.Runtime()
	if rt == nil {
		return keys, true
	}
	keys = append(keys, rt.RequiredEnv...)
	if m.credsMgr == nil {
		return keys, true
	}
	for _, key := range rt.RequiredEnv {
		value, err := m.credsMgr.GetCredentialValue(ctx, key)
		if err != nil || value != "" {
			return nil, false
		}
	}
	return keys, true
}

func usesHostAuthFiles(kind models.ExecutorType, agent agents.Agent, home string, req *ExecutorCreateRequest) bool {
	if models.IsRemoteExecutorType(kind) && !usageUsesManagedAuth(kind, req) {
		return false
	}
	switch kind {
	case models.ExecutorTypeLocal, models.ExecutorTypeLocalPC, models.ExecutorTypeWorktree:
		if agent.ID() == claudeACPAgentID {
			// Native executors share the host login. The remote descriptor
			// advertises explicit tokens and has no Claude file-copy method.
			return agent.BillingType() == usage.BillingTypeSubscription
		}
	}
	auth := agent.RemoteAuth()
	if auth == nil {
		return false
	}
	switch kind {
	case models.ExecutorTypeLocal, models.ExecutorTypeLocalPC, models.ExecutorTypeWorktree, models.ExecutorTypeLocalDocker, models.ExecutorTypeRemoteDocker:
		return hasUsageCredentialFiles(home, authMethodsForHost(auth.Methods, runtime.GOOS))
	case models.ExecutorTypeSSH, models.ExecutorTypeSprites, models.ExecutorTypeKubernetes:
		if kind == models.ExecutorTypeKubernetes {
			template, main := kubernetesPinnedPodTemplate(req.Metadata)
			if template == nil {
				return false
			}
			for _, container := range template.Template.Spec.Containers {
				if container.Name == main && (len(container.Env) > 0 || len(container.EnvFrom) > 0) {
					return false
				}
			}
		}
		catalog := remoteauth.BuildCatalogForHost([]agents.Agent{agent}, runtime.GOOS, home)
		methods, err := kubernetesSelectedCredentialMethods(req, catalog)
		return err == nil && hasUsageCredentialFiles(home, methods)
	}
	return false
}

func usageUsesManagedAuth(kind models.ExecutorType, req *ExecutorCreateRequest) bool {
	if req == nil {
		return false
	}
	config := req.ExecutorProfileConfig
	if !req.ExecutorProfileResolved {
		var err error
		config, err = recoveryAuthConfig(req.Metadata)
		if err != nil {
			return false
		}
	}
	mode, err := authmode.Resolve(authmode.Input{ExecutorType: string(kind), Config: config})
	return err == nil && mode == authmode.Managed
}

func hasUsageCredentialFiles(home string, methods []remoteauth.Method) bool {
	for _, method := range methods {
		for _, file := range method.SourceFiles {
			if info, err := os.Stat(filepath.Join(home, file)); err == nil && info.Mode().IsRegular() && info.Size() > 0 {
				return true
			}
		}
	}
	return false
}
