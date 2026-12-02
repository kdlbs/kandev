package streams

import (
	"errors"
	"fmt"
	"strings"
)

// Posted messages are agent messages that post_message_kandev injects into
// the ordered agent output stream. The data keys are copied into message
// metadata by the delivery projection.
const (
	PostMessageToolName          = "post_message_kandev"
	AgentEventDataPostedVia      = "posted_via"
	AgentEventDataPostedOrdering = "posted_ordering"
	PostedViaPostMessageTool     = PostMessageToolName
	PostedOrderingConfirmed      = "confirmed"
	PostedOrderingUnconfirmed    = "unconfirmed"
)

// NewPostedMessageEvent builds the message event for one post. The same ID
// fills every message identity field so the stored row keeps that ID and
// never merges with streamed agent text.
func NewPostedMessageEvent(messageID, content, ordering string) AgentEvent {
	return AgentEvent{
		Type:                   EventTypeMessageChunk,
		Text:                   content,
		CanonicalMessageBaseID: messageID,
		CanonicalMessageID:     messageID,
		ProtocolMessageID:      messageID,
		Data: map[string]any{
			AgentEventDataPostedVia:      PostedViaPostMessageTool,
			AgentEventDataPostedOrdering: ordering,
		},
	}
}

// PostedMessageMetadata returns the route and ordering tags of a posted
// message event, or nil when the event data does not describe a post.
func PostedMessageMetadata(raw any) map[string]any {
	data, ok := raw.(map[string]any)
	if !ok || data[AgentEventDataPostedVia] != PostedViaPostMessageTool {
		return nil
	}
	ordering, _ := data[AgentEventDataPostedOrdering].(string)
	if ordering != PostedOrderingConfirmed {
		ordering = PostedOrderingUnconfirmed
	}
	return map[string]any{
		AgentEventDataPostedVia:      PostedViaPostMessageTool,
		AgentEventDataPostedOrdering: ordering,
	}
}

// MaxPostedMessageBytes bounds one post's UTF-8 content.
const MaxPostedMessageBytes = 32 * 1024

// ValidatePostedMessageContent rejects blank and oversized post content.
func ValidatePostedMessageContent(content string) error {
	if strings.TrimSpace(content) == "" {
		return errors.New("content must contain non-whitespace text")
	}
	if len(content) > MaxPostedMessageBytes {
		return fmt.Errorf("content is %d bytes; the limit is %d bytes", len(content), MaxPostedMessageBytes)
	}
	return nil
}
