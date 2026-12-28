package models

import "context"

// WorkflowRecipient selects the active conversation for workflow lifecycle
// actions when the user has focused an auxiliary conversation. The triggering
// session still owns completion checks and attribution.
func WorkflowRecipient(ctx context.Context, task *Task, sourceStepID string, sessions []*TaskSession, store any) (*TaskSession, error) {
	candidates, fallback := workflowRecipientCandidates(task.ID, sessions)
	if session := committedWorkflowRecipient(task, sourceStepID, candidates); session != nil {
		return session, nil
	}
	if session, err := boundWorkflowRecipient(ctx, task, sourceStepID, candidates, store); err != nil || session != nil {
		return session, err
	}
	return fallback, nil
}

func workflowRecipientCandidates(taskID string, sessions []*TaskSession) (map[string]*TaskSession, *TaskSession) {
	candidates := make(map[string]*TaskSession)
	var fallback *TaskSession
	for _, s := range sessions {
		if !eligibleWorkflowRecipient(taskID, s) {
			continue
		}
		candidates[s.ID] = s
		if preferredWorkflowSession(s, fallback) {
			fallback = s
		}
	}
	return candidates, fallback
}

func eligibleWorkflowRecipient(taskID string, session *TaskSession) bool {
	return session != nil && session.TaskID == taskID && !session.IsAdHoc() &&
		!IsCompletionFollowUpSession(session.Metadata) && IsTaskLookupActiveSessionState(session.State)
}

func committedWorkflowRecipient(task *Task, sourceStepID string, candidates map[string]*TaskSession) *TaskSession {
	route, ok := LoadWorkflowSessionRoute(task.Metadata)
	if !ok || route.Phase != "committed" ||
		(route.DestinationStepID != task.WorkflowStepID && route.DestinationStepID != sourceStepID) {
		return nil
	}
	session := candidates[route.DestinationID]
	if session == nil || (route.AgentProfileID != "" && route.AgentProfileID != session.AgentProfileID) {
		return nil
	}
	return session
}

func boundWorkflowRecipient(
	ctx context.Context,
	task *Task,
	sourceStepID string,
	candidates map[string]*TaskSession,
	store any,
) (*TaskSession, error) {
	reader, ok := store.(interface {
		GetWorkflowSessionBinding(context.Context, string, string) (*WorkflowSessionBinding, error)
	})
	if !ok || sourceStepID == "" {
		return nil, nil
	}
	binding, err := reader.GetWorkflowSessionBinding(ctx, task.ID, "step:"+sourceStepID)
	if err != nil {
		return nil, err
	}
	if binding == nil || binding.TaskID != task.ID || binding.WorkflowID != task.WorkflowID {
		return nil, nil
	}
	session := candidates[binding.SessionID]
	if session == nil || session.AgentProfileID != binding.AgentProfileID {
		return nil, nil
	}
	return session, nil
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
