package shared

import (
	"regexp"
	"strings"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

var codexStartupModelWarningPattern = regexp.MustCompile(
	"^This session was recorded with model `([^`]+)` but is resuming with `([^`]+)`\\. " +
		"Consider switching back to `([^`]+)` as it may affect Codex performance\\.$",
)

func CodexStartupModelNoticeEvidence(
	severity, title, description string,
) (streams.SessionNoticeStartupModel, bool) {
	if severity != streams.SessionNoticeWarning || strings.TrimSpace(description) != "" {
		return streams.SessionNoticeStartupModel{}, false
	}
	match := codexStartupModelWarningPattern.FindStringSubmatch(strings.TrimSpace(title))
	if len(match) != 4 || match[1] != match[3] {
		return streams.SessionNoticeStartupModel{}, false
	}
	evidence := streams.SessionNoticeStartupModel{
		RecordedModel: match[1],
		StartingModel: match[2],
	}
	if !streams.ValidSessionNoticeStartupModel(evidence) {
		return streams.SessionNoticeStartupModel{}, false
	}
	return evidence, true
}
