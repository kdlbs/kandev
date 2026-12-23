package lifecycle

import (
	"context"
	"errors"

	"github.com/kandev/kandev/internal/secrets"
)

type orgRuntimeResolver interface {
	ResolveOrgValue(context.Context, secrets.WorkspaceSecretUse, string, string) (string, error)
}

type secretRuntimeContextKey struct{}
type secretRuntimeOperation struct {
	workspaceID string
	use         secrets.WorkspaceSecretUse
	resolve     func(context.Context, string, string, bool) (string, error)
}

// WithSecretRuntimeContext carries the admitted consuming operation separately
// from a profile's global storage scope. It supplies no storage authority.
func WithSecretRuntimeContext(ctx context.Context, workspaceID string, use secrets.WorkspaceSecretUse) context.Context {
	prior, _ := ctx.Value(secretRuntimeContextKey{}).(secretRuntimeOperation)
	prior.workspaceID, prior.use = workspaceID, use
	return context.WithValue(ctx, secretRuntimeContextKey{}, prior)
}

func (m *Manager) secretContext(ctx context.Context, workspaceID string, use secrets.WorkspaceSecretUse) context.Context {
	ctx = WithSecretRuntimeContext(ctx, workspaceID, use)
	operation, _ := ctx.Value(secretRuntimeContextKey{}).(secretRuntimeOperation)
	operation.resolve = m.resolveOrgSecret
	return context.WithValue(ctx, secretRuntimeContextKey{}, operation)
}

func (m *Manager) launchSecretContext(ctx context.Context, req *LaunchRequest) context.Context {
	return m.secretContext(ctx, req.WorkspaceID, secrets.WorkspaceSecretUse{
		TaskID: req.TaskID, SessionID: req.SessionID, AutomationRunID: automationRunIDForLaunch(req), ActorUserID: launchActorUserID(ctx),
	})
}

func (m *Manager) executionSecretContext(ctx context.Context, execution *AgentExecution) context.Context {
	runID, _ := execution.officeRunIDs()
	return m.secretContext(ctx, execution.WorkspaceID, secrets.WorkspaceSecretUse{TaskID: execution.TaskID, SessionID: execution.SessionID, AutomationRunID: automationRunIDForLaunch(&LaunchRequest{Metadata: execution.MetadataSnapshot(), CausingRunID: runID, Owner: execution.Owner}), ActorUserID: launchActorUserID(ctx)})
}

func (m *Manager) resolveOrgSecret(ctx context.Context, id, key string, validateOnly bool) (string, error) {
	operation, _ := ctx.Value(secretRuntimeContextKey{}).(secretRuntimeOperation)
	resolver, ok := m.secretRuntimeResolver.(orgRuntimeResolver)
	if !ok {
		return "", secrets.ErrOrgSecretNotPermitted
	}
	if operation.use.TaskID != "" && m.executorProfileReader != nil {
		task, err := m.executorProfileReader.GetTask(ctx, operation.use.TaskID)
		if err != nil {
			return "", err
		}
		if task == nil {
			return "", errors.New("task is unavailable")
		}
		operation.workspaceID = task.WorkspaceID
	}
	operation.use.EnvKey = key
	operation.use.ValidateOnly = validateOnly
	return resolver.ResolveOrgValue(ctx, operation.use, id, operation.workspaceID)
}

// ValidateOrgSecretReference verifies readable org credentials without returning
// executable values or recording a task exposure. handled is false for personal
// and Shared references, whose existing admission checks remain authoritative.
func (m *Manager) ValidateOrgSecretReference(ctx context.Context, id, workspaceID string) (handled bool, err error) {
	if !secrets.IsOrgSecretID(id) {
		return false, nil
	}
	ctx = m.secretContext(ctx, workspaceID, secrets.WorkspaceSecretUse{ActorUserID: launchActorUserID(ctx), ValidateOnly: true})
	_, err = m.resolveOrgSecret(ctx, id, "", true)
	return true, err
}
