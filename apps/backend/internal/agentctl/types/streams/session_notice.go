package streams

import (
	"strings"
	"unicode/utf8"
)

const (
	EventTypeSessionNotice      = "session_notice"
	SessionNoticeCopilotAgent   = "copilot-acp"
	SessionNoticeSkillBudget    = "skill_budget"
	SessionNoticeManagedPlugins = "managed_plugins"
	SessionNoticeWarning        = "warning"
	SessionNoticeError          = "error"
	SessionNoticeInfo           = "info"
	SessionNoticeMaxTextBytes   = 4 << 10
)

// SessionNotice is user-facing advisory data from an authenticated session
// adapter. AgentType and Condition are assigned by the adapter.
type SessionNotice struct {
	AgentType   string `json:"agent_type" db:"agent_type"`
	Condition   string `json:"condition,omitempty" db:"condition"`
	Severity    string `json:"severity" db:"severity"`
	Title       string `json:"title,omitempty" db:"title"`
	Description string `json:"description,omitempty" db:"description"`
}

func IsSessionNoticeEvent(eventType string) bool {
	switch eventType {
	case EventTypeSessionNotice, EventTypeCopilotSkillBudgetWarning, EventTypeCopilotManagedPluginsWarning:
		return true
	default:
		return false
	}
}

// NormalizeSessionNotice validates the presentation and condition without
// trusting provider extension fields as notice identity.
func NormalizeSessionNotice(notice SessionNotice) (SessionNotice, bool) {
	if !validSessionNoticeText(notice.AgentType, 128) || strings.TrimSpace(notice.AgentType) == "" ||
		!validSessionNoticeText(notice.Title, SessionNoticeMaxTextBytes) ||
		!validSessionNoticeText(notice.Description, SessionNoticeMaxTextBytes) {
		return SessionNotice{}, false
	}
	notice.Title = strings.TrimSpace(notice.Title)
	notice.Description = strings.TrimSpace(notice.Description)
	switch notice.Severity {
	case SessionNoticeWarning, SessionNoticeError:
	default:
		notice.Severity = SessionNoticeInfo
	}
	if notice.Condition == "" {
		return notice, notice.Title != ""
	}
	if notice.AgentType != SessionNoticeCopilotAgent {
		return SessionNotice{}, false
	}
	notice.Severity = SessionNoticeWarning
	notice.Title = ""
	switch notice.Condition {
	case SessionNoticeSkillBudget:
		return notice, notice.Description != ""
	case SessionNoticeManagedPlugins:
		notice.Description = ""
		return notice, true
	default:
		return SessionNotice{}, false
	}
}

func validSessionNoticeText(text string, limit int) bool {
	return len(text) <= limit && utf8.ValidString(text) && !strings.ContainsRune(text, '\x00')
}
