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
