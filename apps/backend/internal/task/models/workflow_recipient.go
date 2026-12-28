package models

import "context"

// WorkflowRecipient selects the active conversation for workflow lifecycle
// actions when the user has focused an auxiliary conversation. The triggering
// session still owns completion checks and attribution.
func WorkflowRecipient(ctx context.Context, task *Task, sourceStepID string, sessions []*TaskSession, store any) (*TaskSession, error) {
	var fallback *TaskSession
	candidates := make(map[string]*TaskSession)
	for _, s := range sessions {
		if s == nil || s.TaskID != task.ID || s.IsAdHoc() || IsCompletionFollowUpSession(s.Metadata) {
			continue
		}
		if !IsTaskLookupActiveSessionState(s.State) {
			continue
		}
		candidates[s.ID] = s
		if preferredWorkflowSession(s, fallback) {
			fallback = s
		}
	}
	if route, ok := LoadWorkflowSessionRoute(task.Metadata); ok && route.Phase == "committed" && (route.DestinationStepID == task.WorkflowStepID || route.DestinationStepID == sourceStepID) {
		if session := candidates[route.DestinationID]; session != nil && (route.AgentProfileID == "" || route.AgentProfileID == session.AgentProfileID) {
			return session, nil
		}
	}
	reader, ok := store.(interface {
		GetWorkflowSessionBinding(context.Context, string, string) (*WorkflowSessionBinding, error)
	})
	if ok && sourceStepID != "" {
		binding, err := reader.GetWorkflowSessionBinding(ctx, task.ID, "step:"+sourceStepID)
		if err != nil {
			return nil, err
		}
		if binding != nil && binding.TaskID == task.ID && binding.WorkflowID == task.WorkflowID {
			if s := candidates[binding.SessionID]; s != nil && s.AgentProfileID == binding.AgentProfileID {
				return s, nil
			}
		}
	}
	return fallback, nil
}

func preferredWorkflowSession(candidate, current *TaskSession) bool {
	if current == nil || candidate.IsPrimary != current.IsPrimary {
		return current == nil || candidate.IsPrimary
	}
	if candidate.StartedAt.Equal(current.StartedAt) {
		return candidate.ID > current.ID
	}
	return candidate.StartedAt.After(current.StartedAt)
}
