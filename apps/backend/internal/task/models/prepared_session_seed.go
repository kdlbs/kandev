package models

// PreparedSessionSeed carries the initial prompt state that must be committed
// with a newly prepared session. Callers build and validate it before the
// session insert; reused sessions keep their existing metadata.
type PreparedSessionSeed struct {
	AdHoc                   bool
	InitialPromptPreview    *InitialPromptPreview
	InitialPromptSubmission *InitialPromptSubmission
	WorkflowReplacement     bool
}

// Validate rejects malformed preview or submission state before any session
// row is written.
func (seed *PreparedSessionSeed) Validate() error {
	if seed == nil {
		return nil
	}
	if preview := seed.InitialPromptPreview; preview != nil &&
		(len(preview.Content) > MaxInitialPromptSubmissionBytes || len(preview.Attachments) > MaxMessageAttachmentCount) {
		return ErrInvalidInitialPromptSubmission
	}
	if seed.InitialPromptSubmission == nil {
		return nil
	}
	return seed.InitialPromptSubmission.Validate()
}

// Empty reports whether the seed carries no initial session state.
func (seed *PreparedSessionSeed) Empty() bool {
	return seed == nil || (seed.InitialPromptPreview == nil &&
		seed.InitialPromptSubmission == nil && !seed.AdHoc && !seed.WorkflowReplacement)
}

// ApplyToMetadata writes the seed values into a session metadata map. It
// returns the map so callers can use it when metadata was nil.
func (seed *PreparedSessionSeed) ApplyToMetadata(metadata map[string]interface{}) map[string]interface{} {
	if seed.Empty() {
		return metadata
	}
	if metadata == nil {
		metadata = make(map[string]interface{})
	}
	if seed.InitialPromptPreview != nil {
		metadata[SessionMetaKeyInitialPromptPreview] = seed.InitialPromptPreview
	}
	if seed.InitialPromptSubmission != nil {
		metadata[SessionMetaKeyInitialPromptSubmission] = seed.InitialPromptSubmission
	}
	if seed.AdHoc {
		metadata[SessionMetaKeyAdHoc] = true
	}
	if seed.WorkflowReplacement {
		metadata[SessionMetaKeyWorkflowReplacement] = true
	}
	return metadata
}

// IsAdHoc reports creation purpose independently of focus and agent profile.
func (s *TaskSession) IsAdHoc() bool {
	return s != nil && s.Metadata[SessionMetaKeyAdHoc] == true
}

// HasWorkflowSession reports whether the task has ever had a non-auxiliary session.
func HasWorkflowSession(sessions []*TaskSession) bool {
	for _, session := range sessions {
		if session != nil && !session.IsAdHoc() {
			return true
		}
	}
	return false
}
