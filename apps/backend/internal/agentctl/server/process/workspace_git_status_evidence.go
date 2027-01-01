package process

import "errors"

// gitStatusEvidence names the part of the repository evidence that moved
// during a capture. The set is closed and carries no repository content.
type gitStatusEvidence string

const (
	gitStatusEvidenceSuperseded  gitStatusEvidence = "superseded"
	gitStatusEvidenceIncomplete  gitStatusEvidence = "incomplete"
	gitStatusEvidenceEnvironment gitStatusEvidence = "environment"
	gitStatusEvidenceComparison  gitStatusEvidence = "comparison_target"
	gitStatusEvidenceWorkspace   gitStatusEvidence = "workspace_root"
	gitStatusEvidenceHead        gitStatusEvidence = "head"
	gitStatusEvidenceIndex       gitStatusEvidence = "index"
	gitStatusEvidenceRefs        gitStatusEvidence = "refs"
	gitStatusEvidenceFiles       gitStatusEvidence = "files"
)

// gitStatusEvidenceError is errGitStatusEvidenceChanged with the changed part.
type gitStatusEvidenceError struct{ evidence gitStatusEvidence }

func (e gitStatusEvidenceError) Error() string {
	return errGitStatusEvidenceChanged.Error() + ": " + string(e.evidence)
}

func (e gitStatusEvidenceError) Is(target error) bool {
	return target == errGitStatusEvidenceChanged
}

func gitStatusEvidenceChanged(evidence gitStatusEvidence) error {
	return gitStatusEvidenceError{evidence: evidence}
}

// GitStatusChangedEvidence returns the changed part that an evidence-change
// error names, or an empty string when the error names none.
func GitStatusChangedEvidence(err error) string {
	var changed gitStatusEvidenceError
	if errors.As(err, &changed) {
		return string(changed.evidence)
	}
	return ""
}
