package models

// PersistedResumeToken returns the provider conversation identity that
// survives executors_running cleanup. The dynamic route projection is checked
// first; the generic ACP metadata mirror is the fallback for ordinary sessions.
func (s *TaskSession) PersistedResumeToken() string {
	if s == nil {
		return ""
	}
	if s.DownstreamACPSessionID != "" {
		return s.DownstreamACPSessionID
	}
	switch value := s.Metadata["acp"].(type) {
	case map[string]interface{}:
		token, _ := value["session_id"].(string)
		return token
	case map[string]string:
		return value["session_id"]
	default:
		return ""
	}
}

// EffectiveExecutionProfileID returns the profile a resume launches: the routed
// profile when one was recorded, otherwise the selected agent profile.
func (s *TaskSession) EffectiveExecutionProfileID() string {
	if s.ExecutionProfileID != "" {
		return s.ExecutionProfileID
	}
	return s.AgentProfileID
}

// ResumeTokenFor returns the native conversation handle the execution recorded
// for a profile. Another profile cannot continue that conversation.
func (running *ExecutorRunning) ResumeTokenFor(profileID string) string {
	if running == nil || profileID == "" ||
		(running.ExecutionProfileID != "" && running.ExecutionProfileID != profileID) {
		return ""
	}
	return running.ResumeToken
}
