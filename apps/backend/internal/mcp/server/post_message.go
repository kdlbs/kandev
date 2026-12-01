package mcp

import (
	"context"
	"fmt"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	mcpprofile "github.com/kandev/kandev/internal/mcp/profile"
)

const (
	postMessageToolName   = "post_message_kandev"
	postMessageContentArg = "content"
)

// PostedMessagePublisher writes verbatim agent Markdown into the calling
// session's ordered agent output stream and returns the stored message ID.
type PostedMessagePublisher interface {
	PublishPostedMessage(ctx context.Context, content string) (string, error)
	// SettlePostedMessages returns once posts the agent already issued are
	// committed and projected, or after a bounded wait.
	SettlePostedMessages(ctx context.Context)
	// PostedMessagesAvailable reports whether posts can be durably committed.
	PostedMessagesAvailable() bool
}

// WithPostedMessagePublisher supplies the runtime that publishes posts. The
// tool is registered only when a publisher is present.
func WithPostedMessagePublisher(publisher PostedMessagePublisher) ServerOption {
	return func(s *Server) {
		if publisher != nil {
			s.postedMessagePublisher = publisher
		}
	}
}

// questionToolCopy holds the ask_user_question_kandev description and the
// descriptions of its shared-context arguments.
type questionToolCopy struct {
	description string
	context     string
	paragraphs  string
}

const (
	questionToolLead       = `Ask the user 1-4 related questions; wait for all answers. Each needs a prompt and 2-6 labeled, described options. Use a stable id when response keys matter. Set allow_custom_text=false to require an offered option. Ask only when input is needed. Keep context to 1-3 short sentences or brief bullets, about 100 words or fewer. `
	questionToolTail       = `Returns answers by question ID with selected_option and selected_label for matches. Rejections include rejected=true and may include reject_reason.`
	questionContextLead    = "Optional single block of shared background. Aim for 1-3 short sentences or brief bullets (about 100 words or fewer). "
	questionParagraphsLead = "Optional shared background split into paragraphs. Aim for 1-3 short sentences or brief bullets (about 100 words or fewer). "
	questionContextTail    = "Preserved verbatim; use context_paragraphs for multiple paragraphs."
	questionParagraphsTail = "Preferred for multiline context; when non-empty, overrides context and is joined with blank lines."
	legacyContextPlacement = "Put full reports, logs, and repeated conversation outside the tool call, before it. "
	postedContextPlacement = "Send longer material first with post_message_kandev, not as prose before this call. "
)

var defaultQuestionToolCopy = questionToolCopy{
	description: questionToolLead + `Put full reports, logs, and repeated conversation outside this call, before it; keep questions and options self-contained. ` + questionToolTail,
	context:     questionContextLead + legacyContextPlacement + questionContextTail,
	paragraphs:  questionParagraphsLead + legacyContextPlacement + questionParagraphsTail,
}

var postedMessageQuestionToolCopy = questionToolCopy{
	description: questionToolLead + `Send anything longer that the user must read first with post_message_kandev and wait for its result, then call this tool with no prose in between; prose written just before this call may not reach the user. Keep questions and options self-contained. ` + questionToolTail,
	context:     questionContextLead + postedContextPlacement + questionContextTail,
	paragraphs:  questionParagraphsLead + postedContextPlacement + questionParagraphsTail,
}

const postMessageToolDescription = `Post Markdown to this session's chat as an agent message, verbatim. Use it only for text the user must read, such as the explanation behind a question. When a question follows, wait for this call's result, then call ask_user_question_kandev next with no prose in between. Do not use it for routine progress or status updates.`

func (s *Server) postMessageEnabled() bool {
	return s.postedMessagePublisher != nil && s.postedMessagePublisher.PostedMessagesAvailable() &&
		s.profile.HasCapability(mcpprofile.CapabilityUserQuestion) &&
		s.profile.HasCapability(mcpprofile.CapabilityPostMessage)
}

func (s *Server) questionToolCopy() questionToolCopy {
	if s.postMessageEnabled() {
		return postedMessageQuestionToolCopy
	}
	return defaultQuestionToolCopy
}

func (s *Server) registerPostMessageTool() {
	if !s.postMessageEnabled() {
		return
	}
	s.mcpServer.AddTool(
		mcp.NewTool(postMessageToolName,
			mcp.WithDescription(postMessageToolDescription),
			mcp.WithDestructiveHintAnnotation(false),
			mcp.WithIdempotentHintAnnotation(false),
			mcp.WithString(postMessageContentArg, mcp.Required(), mcp.Description("Markdown to post verbatim. At most 32 KiB.")),
			mcp.WithSchemaAdditionalProperties(false),
		),
		s.wrapSensitiveHandler(postMessageToolName, s.postMessageHandler()),
	)
}

func (s *Server) postMessageHandler() server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		for name := range req.GetArguments() {
			if name != postMessageContentArg {
				return mcp.NewToolResultError(fmt.Sprintf("unknown argument %q; post_message_kandev accepts only content", name)), nil
			}
		}
		messageID, err := s.postedMessagePublisher.PublishPostedMessage(ctx, req.GetString(postMessageContentArg, ""))
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		return mcp.NewToolResultStructuredOnly(map[string]any{"message_id": messageID}), nil
	}
}

// settlePostedMessages keeps a question behind any explanation the agent
// posted in the same tool-call batch.
func (s *Server) settlePostedMessages(ctx context.Context) {
	if s.postMessageEnabled() {
		s.postedMessagePublisher.SettlePostedMessages(ctx)
	}
}
