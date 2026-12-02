package lifecycle

import (
	"context"
	"sort"

	"go.uber.org/zap"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agent/usage"
)

// SetProviderUsageLimitsEnabled is installed before the manager starts. OFF
// keeps the original configure and prompt paths without credential reads.
func (m *Manager) SetProviderUsageLimitsEnabled(enabled bool) {
	m.providerUsageLimits = enabled
	m.sessionManager.providerUsageLimits = enabled
}

// withExecutionUsagePolicy attaches the usage policy to the configure request
// only while the feature is on. OFF keeps the original configure payload.
func (m *Manager) withExecutionUsagePolicy(ctx context.Context, execution *AgentExecution) context.Context {
	if !m.providerUsageLimits {
		return ctx
	}
	return agentctl.WithExecutionUsagePolicy(ctx, &usage.ExecutionUsagePolicy{ProfileID: execution.AgentProfileID, AgentID: execution.AgentID, ExecutorType: execution.ExecutorType})
}

// inferenceUsagePolicy is nil while the feature is off, so profile utility
// prompts keep the legacy request and never inspect credentials.
func (m *Manager) inferenceUsagePolicy(profileID, agentID string, execution *AgentExecution) *usage.ExecutionUsagePolicy {
	if !m.providerUsageLimits {
		return nil
	}
	return &usage.ExecutionUsagePolicy{ProfileID: profileID, AgentID: agentID, ExecutorType: execution.ExecutorType}
}

// ReadProfileExecutionUsage observes existing native actors only. Session
// access is checked before borrowing a client; reads never prepare/start one.
func (m *Manager) ReadProfileExecutionUsage(ctx context.Context, profileID string) ([]usage.ProfileExecutionUsage, error) {
	return m.readExecutionUsage(ctx, func(execution *AgentExecution) bool { return execution.AgentProfileID == profileID })
}

// Office keeps its stable identity while the running concrete profile changes.
// This observes those original actors, never a profile's host-default account.
func (m *Manager) ReadOfficeProfileExecutionUsage(ctx context.Context, profileID string) ([]usage.ProfileExecutionUsage, error) {
	return m.readExecutionUsage(ctx, func(execution *AgentExecution) bool {
		if execution.OfficeAgentProfileID != "" {
			return execution.OfficeAgentProfileID == profileID
		}
		return execution.AgentProfileID == profileID
	})
}

func (m *Manager) readExecutionUsage(ctx context.Context, match func(*AgentExecution) bool) ([]usage.ProfileExecutionUsage, error) {
	result := make([]usage.ProfileExecutionUsage, 0)
	if !m.providerUsageLimits {
		return result, nil
	}
	for _, execution := range m.ListExecutions() {
		if !match(execution) {
			continue
		}
		if m.sessionAccessCheck != nil && execution.SessionID != "" {
			if err := m.sessionAccessCheck(ctx, execution.SessionID); err != nil {
				continue
			}
		}
		model := ""
		if state := execution.GetModelState(); state != nil {
			model = state.CurrentModelID
		}
		report := &usage.ExecutionUsageReport{Reason: "execution_unavailable", Model: model}
		client, release := execution.AcquireAgentCtlClient()
		if client != nil {
			if observed, err := client.ReadExecutionUsage(ctx, model); err == nil {
				report = observed
			}
		}
		release()
		result = append(result, usage.ProfileExecutionUsage{ExecutionID: execution.ID, SessionID: execution.SessionID, Report: report})
	}
	sort.Slice(result, func(i, j int) bool { return result[i].ExecutionID < result[j].ExecutionID })
	return result, nil
}

// checkExecutionUsage refuses a prompt only on a measured exhausted window of
// the execution's own account. A missing client or a failed read is unknown
// usage and passes, so the feature never blocks a prompt it cannot measure.
func (sm *SessionManager) checkExecutionUsage(ctx context.Context, execution *AgentExecution) error {
	if !sm.providerUsageLimits {
		return nil
	}
	client, release := execution.AcquireAgentCtlClient()
	defer release()
	if client == nil {
		return nil
	}
	model := ""
	if state := execution.GetModelState(); state != nil {
		model = state.CurrentModelID
	}
	report, err := client.ReadExecutionUsage(ctx, model)
	if err != nil {
		sm.logger.Debug("execution usage read failed; admitting prompt", zap.String("execution_id", execution.ID), zap.Error(err))
		return nil
	}
	return agentctl.ExecutionUsageAdmissionError(report)
}
