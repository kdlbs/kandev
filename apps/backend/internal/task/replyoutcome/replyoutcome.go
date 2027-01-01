// Package replyoutcome owns the durable classification of a completed agent
// turn: whether the user should see a neutral empty-turn row, a confirmed
// content-filter warning, or nothing. The same predicate and receipt
// validation are shared by the task service and the completion transaction so
// the live event and persisted metadata cannot disagree.
package replyoutcome

import (
	"strings"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/task/models"
)

const (
	// MetadataKey stores the durable outcome on a turn's metadata JSON.
	MetadataKey = models.TurnMetaKeyReplyOutcome

	// Empty means an ordinary successful turn produced no visible output.
	Empty = "empty"
	// ContentFiltered means a provider explicitly reported a content filter.
	ContentFiltered = "content_filtered"
	// None suppresses both empty variants, including historical fallback.
	None = "none"
)

// Valid reports whether value is a recognized persisted outcome.
func Valid(value string) bool {
	switch value {
	case Empty, ContentFiltered, None:
		return true
	default:
		return false
	}
}

// Read returns the persisted outcome from turn metadata, or an empty string
// when absent or malformed. Historical turns without an outcome must not gain
// an inferred row.
func Read(metadata map[string]interface{}) string {
	if metadata == nil {
		return ""
	}
	value, _ := metadata[MetadataKey].(string)
	if !Valid(value) {
		return ""
	}
	return value
}

// Resolve maps normalized transport evidence to a durable outcome. An outcome
// requires an initiating prompt and no visible output. A validated
// configuration receipt takes precedence over the generic notice. Everything
// else — cancellation, failure, cleanup, lifecycle-only completion and
// exclusions — is None.
func Resolve(
	disposition streams.ReplyDisposition,
	hasPrompt bool,
	hadOutput bool,
	hasReceipt bool,
) string {
	if !hasPrompt || hadOutput || hasReceipt {
		return None
	}
	switch disposition {
	case streams.ReplyDispositionCompleted:
		return Empty
	case streams.ReplyDispositionContentFiltered:
		return ContentFiltered
	default:
		return None
	}
}

// HadAgentOutput mirrors the task service's output allowlist: agent-authored
// tool calls, native plans/todos, permission and clarification prompts, and
// non-empty text. Lifecycle notices, logs, progress and thinking never count.
func HadAgentOutput(msgs []*models.Message, turnID string) bool {
	for _, m := range msgs {
		if m == nil || m.TurnID != turnID || m.AuthorType != models.MessageAuthorAgent {
			continue
		}
		switch m.Type {
		case models.MessageTypeToolCall, models.MessageTypeToolEdit, models.MessageTypeToolRead,
			models.MessageTypeToolSearch,
			models.MessageTypeToolExecute, models.MessageTypeAgentPlan, models.MessageTypeTodo,
			models.MessageTypePermissionRequest, models.MessageTypeClarificationRequest:
			return true
		case models.MessageTypeMessage, models.MessageTypeContent, "":
			if strings.TrimSpace(m.Content) != "" {
				return true
			}
		}
	}
	return false
}

// UserMessage returns the turn's initiating user message, if any.
func UserMessage(msgs []*models.Message, turnID string) *models.Message {
	for _, message := range msgs {
		if message != nil && message.TurnID == turnID && message.AuthorType == models.MessageAuthorUser {
			return message
		}
	}
	return nil
}

// IsConfigurationCommandMessage validates that an ephemeral configuration
// receipt belongs to the turn's initiating user command.
func IsConfigurationCommandMessage(
	message *models.Message,
	result *streams.ConfigurationCommandResult,
) bool {
	if message == nil || result == nil || message.AuthorType != models.MessageAuthorUser ||
		strings.TrimSpace(result.ConfigID) == "" || strings.TrimSpace(result.Requested) == "" {
		return false
	}
	parts := strings.Fields(strings.TrimSpace(message.Content))
	if len(parts) == 0 || len(parts[0]) < 2 || !strings.HasPrefix(parts[0], "/") {
		return false
	}
	if strings.EqualFold(strings.TrimPrefix(parts[0], "/"), "model") {
		return strings.TrimSpace(result.ConfigID) != ""
	}
	return true
}
