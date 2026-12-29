package acp

import (
	"encoding/base64"
	"strings"

	"github.com/coder/acp-go-sdk"
	"github.com/kandev/kandev/internal/agentctl/acpcompat"
	"github.com/kandev/kandev/internal/common/acpprovider"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

// clientCapabilitiesForAgent builds the ACP client capabilities for one agent.
// The meta map is agent-scoped because cursor-agent reads it to choose a model
// picker mode (see acpcompat.ClientCapabilityMeta); every other agent sees the
// capabilities kandev has always sent.
//
// copilotNative adds the opt-in native session-event subscription. It is only
// set for a Copilot launch whose durable consumer and agentctl peer support the
// native transport; every other provider keeps the standard capability set.
// sessionNotices adds the provider warning event to the native subscription.
//
// gateway advertises clientCapabilities.auth._meta.gateway=true, which is what
// makes a gateway-capable agent (codex-acp >= 1.7) offer its OpenAI-compatible
// gateway auth method. Only advertised when this launch actually carries a
// provider gateway to authenticate against.
func clientCapabilitiesForAgent(
	agentID string,
	gateway bool,
	copilotNative bool,
	sessionNotices bool,
	archivedRestore ...bool,
) acp.ClientCapabilities {
	meta := acpcompat.ClientCapabilityMeta(agentID, map[string]any{"terminal_output": true})
	if agentID == cursorAgentID {
		meta["subagents"] = map[string]any{}
	}
	if copilotNative && agentID == copilotAgentID {
		events := []string{
			copilotNativeTypeCompactionStart,
			copilotNativeTypeCompactionComplete,
			copilotNativeTypeUsage,
			copilotNativeTypeSystemNotification,
		}
		if sessionNotices {
			events = append(events, copilotNativeTypeWarning)
		}
		meta[copilotCapabilityMetaKey] = map[string]any{
			"events": events,
		}
	}
	caps := acp.ClientCapabilities{
		Meta: meta,
		Session: &acp.ClientSessionCapabilities{
			Compaction: &acp.CompactionCapabilities{},
		},
	}
	if sessionNotices {
		caps.Session.Notices = &acp.NoticeCapabilities{}
	}
	if gateway {
		caps.Auth = acp.AuthCapabilities{Meta: acpprovider.ClientAuthMeta()}
	}
	if agentID == codexAgentID && len(archivedRestore) > 0 && archivedRestore[0] {
		if caps.Meta == nil {
			caps.Meta = make(map[string]any)
		}
		caps.Meta["jetbrains"] = map[string]any{"air": map[string]any{"version": 1, "capabilities": []string{"sessionIndex"}}}
	}
	return caps
}

// derefStr safely dereferences a pointer to a string or named string type,
// returning empty string if nil.
func derefStr[T ~string](s *T) string {
	if s != nil {
		return string(*s)
	}
	return ""
}

// buildResourceBlock constructs an ACP ResourceBlock from a MessageAttachment.
// Text-based MIME types use TextResourceContents; everything else uses BlobResourceContents.
func buildResourceBlock(att v1.MessageAttachment) acp.ContentBlock {
	uri := att.Name // Use filename as URI if no explicit URI
	if uri == "" {
		uri = "attachment"
	}
	if isTextMimeType(att.MimeType) {
		text := att.Data
		if decoded, err := base64.StdEncoding.DecodeString(att.Data); err == nil {
			text = string(decoded)
		}
		return acp.ResourceBlock(acp.EmbeddedResourceResource{
			TextResourceContents: &acp.TextResourceContents{
				Uri:      uri,
				Text:     text,
				MimeType: acp.Ptr(att.MimeType),
			},
		})
	}
	return acp.ResourceBlock(acp.EmbeddedResourceResource{
		BlobResourceContents: &acp.BlobResourceContents{
			Uri:      uri,
			Blob:     att.Data,
			MimeType: acp.Ptr(att.MimeType),
		},
	})
}

// isTextMimeType returns true for MIME types that represent text content.
func isTextMimeType(mimeType string) bool {
	if strings.HasPrefix(mimeType, "text/") {
		return true
	}
	switch mimeType {
	case "application/json", "application/xml", "application/javascript",
		"application/typescript", "application/x-yaml", "application/toml",
		"application/x-sh", "application/sql":
		return true
	}
	return false
}
