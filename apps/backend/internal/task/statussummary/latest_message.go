package statussummary

import (
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/kandev/kandev/internal/common/securityutil"
	"github.com/kandev/kandev/internal/sysprompt"
	"github.com/kandev/kandev/internal/task/models"
)

const (
	// MaxLatestMessagePreviewRunes keeps the preview to the two lines a task
	// card shows, plus what a tooltip adds.
	MaxLatestMessagePreviewRunes = 160
	// MaxLatestMessagePreviewBytes is the same limit for four-byte runes.
	MaxLatestMessagePreviewBytes = MaxLatestMessagePreviewRunes * utf8.UTFMax

	// LatestMessageSourceBytes is the most message text a preview is made from.
	// A reader may load no more than this prefix.
	LatestMessageSourceBytes = 8192
	// latestMessagePreviewSourceBytes is smaller than the redacted prefix, so a
	// credential that the prefix cuts in half never reaches the preview.
	latestMessagePreviewSourceBytes = LatestMessageSourceBytes / 2

	latestMessageEllipsis = "…"
	// latestMessageWordSlack is how far back a cut may move to end on a word.
	latestMessageWordSlack = 20
)

// LatestMessageSummary is a short plain-text preview of the newest text an
// agent addressed to the user. It is never the message itself: Markdown, code
// blocks, and credential-shaped values are removed and the length is bounded.
type LatestMessageSummary struct {
	SessionID string    `json:"session_id"`
	MessageID string    `json:"message_id"`
	CreatedAt time.Time `json:"created_at"`
	Preview   string    `json:"preview"`
	updatedAt time.Time
}

func (m LatestMessageSummary) rank() UnreadRank { return NewUnreadRank(m.MessageID, m.CreatedAt) }

// SessionLatestMessages holds the messages of one session a preview can come
// from. A zero value means there is none.
type SessionLatestMessages struct {
	Newest LatestMessageSummary
	// Question is the newest question. An agent often introduces a question
	// with a sentence that is stored right after it, so the newest message
	// alone would hide what the session waits for.
	Question LatestMessageSummary
}

// Observe folds one message of the given stored type into the session. The
// order of the calls does not matter, and a repeated message replaces itself.
func (s SessionLatestMessages) Observe(message LatestMessageSummary, messageType string) SessionLatestMessages {
	s.Newest = newerLatestMessage(s.Newest, message)
	if models.MessageType(messageType) == models.MessageTypeClarificationRequest {
		s.Question = newerLatestMessage(s.Question, message)
	}
	return s
}

func newerLatestMessage(current, next LatestMessageSummary) LatestMessageSummary {
	if current.MessageID == "" || next.rank().After(current.rank()) {
		return next
	}
	if current.MessageID == next.MessageID && !next.updatedAt.Before(current.updatedAt) {
		return next
	}
	return current
}

func (s SessionLatestMessages) holds(messageID string) bool {
	return messageID != "" && (s.Newest.MessageID == messageID || s.Question.MessageID == messageID)
}

// shown returns the message that stands for the session in its pending state.
func (s SessionLatestMessages) shown(pendingAction string) LatestMessageSummary {
	if pendingAction == pendingClarification && s.Question.MessageID != "" {
		return s.Question
	}
	return s.Newest
}

// LatestMessageCandidateTypes returns the stored message types that can supply
// a preview, including the empty type that is read as a message.
func LatestMessageCandidateTypes() []models.MessageType {
	return []models.MessageType{
		"", models.MessageTypeMessage, models.MessageTypeContent, models.MessageTypeClarificationRequest,
	}
}

// LatestMessageFromSource builds the preview of one stored or published
// message, or returns nil when the message is not something the agent said to
// the user: tool activity, thinking, status rows, subagent output, prompts, and
// messages without readable text. A question counts, because it is what a
// waiting task is waiting for. Only the first question of a bundle does.
func LatestMessageFromSource(
	sessionID, messageID, authorType, messageType, content string,
	metadata map[string]interface{},
	createdAt time.Time,
) *LatestMessageSummary {
	return LatestMessageFromSourceWithUpdatedAt(
		sessionID, messageID, authorType, messageType, content, metadata, createdAt, createdAt)
}

// LatestMessageFromSourceWithUpdatedAt includes the message edit time so a
// delayed update cannot replace newer text for the same message.
func LatestMessageFromSourceWithUpdatedAt(
	sessionID, messageID, authorType, messageType, content string,
	metadata map[string]interface{},
	createdAt, updatedAt time.Time,
) *LatestMessageSummary {
	if sessionID == "" || messageID == "" || createdAt.IsZero() ||
		!isLatestMessageCandidate(authorType, messageType, content, metadata) {
		return nil
	}
	if updatedAt.IsZero() {
		updatedAt = createdAt
	}
	preview := latestMessagePreview(content)
	if preview == "" {
		return nil
	}
	return &LatestMessageSummary{
		SessionID: sessionID,
		MessageID: messageID,
		CreatedAt: NewUnreadRank(messageID, createdAt).CreatedAt,
		Preview:   preview,
		updatedAt: NewUnreadRank(messageID, updatedAt).CreatedAt,
	}
}

func isLatestMessageCandidate(authorType, messageType, content string, metadata map[string]interface{}) bool {
	if authorType != messageTypeAgent {
		return false
	}
	switch models.MessageType(messageType) {
	case "", models.MessageTypeMessage, models.MessageTypeContent:
		return IsUnreadQualifyingMessage(authorType, messageType, content, metadata)
	case models.MessageTypeClarificationRequest:
		index, _ := intValue(metadata["question_index"])
		return index == 0 && stringField(metadata, "parent_tool_call_id") == ""
	default:
		return false
	}
}

// SelectLatestMessage picks the message a task shows from its sessions. A
// session that waits for input goes first, and one that waits for an answer
// shows its question, so the text belongs to the state the task reports.
// Otherwise the newest message wins.
func SelectLatestMessage(
	bySession map[string]SessionLatestMessages,
	pendingBySession map[string]string,
) *LatestMessageSummary {
	var selected *LatestMessageSummary
	selectedWaits := false
	for sessionID, messages := range bySession {
		message := messages.shown(pendingBySession[sessionID])
		if message.MessageID == "" {
			continue
		}
		waits := pendingBySession[sessionID] != ""
		if selected != nil {
			if selectedWaits && !waits {
				continue
			}
			if selectedWaits == waits && !message.rank().After(selected.rank()) {
				continue
			}
		}
		candidate := message
		selected, selectedWaits = &candidate, waits
	}
	return selected
}

// EqualLatestMessage compares two optional previews by value.
func EqualLatestMessage(left, right *LatestMessageSummary) bool {
	if left == nil || right == nil {
		return left == right
	}
	return left.SessionID == right.SessionID && left.MessageID == right.MessageID &&
		left.CreatedAt.Equal(right.CreatedAt) && left.Preview == right.Preview
}

func cloneLatestMessage(message *LatestMessageSummary) *LatestMessageSummary {
	if message == nil {
		return nil
	}
	copy := *message
	return &copy
}

var (
	latestCommentPattern        = regexp.MustCompile(`(?s)<!--.*?(?:-->|$)`)
	latestFencePattern          = regexp.MustCompile("^(?:```+|~~~+)")
	latestRulePattern           = regexp.MustCompile(`^(?:(?:\*[ \t]*){3,}|(?:-[ \t]*){3,}|(?:_[ \t]*){3,}|=+)$`)
	latestTableRulePattern      = regexp.MustCompile(`^\|?[ \t]*:?-+:?[ \t]*(?:\|[ \t]*:?-+:?[ \t]*)*\|?$`)
	latestHeadingPattern        = regexp.MustCompile(`^#{1,6}[ \t]+(.*?)[ \t]*#*$`)
	latestBulletPattern         = regexp.MustCompile(`^[-*+][ \t]+(?:\[[ xX]\][ \t]+)?`)
	latestImagePattern          = regexp.MustCompile(`!\[([^\]\n]*)\]\([^)\n]*\)`)
	latestLinkPattern           = regexp.MustCompile(`\[([^\]\n]+)\]\([^)\n]*\)`)
	latestHTMLTagPattern        = regexp.MustCompile(`</?[a-zA-Z][a-zA-Z0-9-]*(?:[ \t][^<>\n]*)?/?>`)
	latestStarPattern           = regexp.MustCompile(`(^|[\s(\["'])\*([^\s*](?:[^*\n]*[^\s*])?)\*`)
	latestUnderscorePattern     = regexp.MustCompile(`(^|[\s(\["'])_([^\s_](?:[^_\n]*[^\s_])?)_($|[\s.,;:!?)\]"'])`)
	latestRedactedTokenPattern  = regexp.MustCompile(`(?:sk-|ghp_|github_pat_|kandev_pat_|kandev_agent_)\*{3}`)
	latestTruncatedTokenPattern = regexp.MustCompile(`(?i)(?:sk-|ghp_|github_pat_|kandev_pat_|kandev_agent_)[a-z0-9_-]*$`)
)

var latestMarkRemover = strings.NewReplacer("**", "", "__", "")

// latestMessagePreview turns message text into one bounded line of plain text.
func latestMessagePreview(content string) string {
	content = latestMessageSourcePrefix(content)
	source := sysprompt.StripSystemContent(strings.ToValidUTF8(content, ""))
	// An opening tag that survives has lost its end to the source limit.
	source, _, _ = strings.Cut(source, sysprompt.TagStart)
	source = truncateString(maskLatestMessageCredentials(source), latestMessagePreviewSourceBytes)
	source = latestCommentPattern.ReplaceAllString(source, " ")
	return boundLatestMessage(joinLatestMessageLines(strings.Split(source, "\n")))
}

// latestMessageSourcePrefix drops the last token when the source limit cuts
// through it. It keeps other unbroken text and drops an unbroken credential
// prefix. Hidden system content can expose a partial token after removal, so
// sanitizing only the clipped prefix is not enough.
func latestMessageSourcePrefix(content string) string {
	if len(content) <= LatestMessageSourceBytes {
		return content
	}
	content = content[:LatestMessageSourceBytes]
	last, _ := utf8.DecodeLastRuneInString(content)
	if unicode.IsSpace(last) && last != utf8.RuneError {
		return content
	}
	boundary := strings.LastIndexFunc(content, unicode.IsSpace)
	if boundary < 0 {
		if latestTruncatedTokenPattern.MatchString(content) {
			return ""
		}
		return content
	}
	return content[:boundary]
}

// maskLatestMessageCredentials masks values that look like credentials, also
// when Markdown marks or invisible characters stand inside them or their name.
// Text without such a value keeps its characters, because joiners belong to
// emoji and to some scripts. Backticks stay for the fence detection, so a line
// is masked again once its inline marks are gone.
func maskLatestMessageCredentials(text string) string {
	plain := strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, latestMarkRemover.Replace(text))
	masked := securityutil.SanitizeCredentialsUnbounded(plain)
	masked = latestRedactedTokenPattern.ReplaceAllString(masked, "***")
	if masked != plain || plain == text {
		return masked
	}
	masked = securityutil.SanitizeCredentialsUnbounded(text)
	return latestRedactedTokenPattern.ReplaceAllString(masked, "***")
}

// joinLatestMessageLines reads the prose lines, up to what a preview can show.
// Code blocks are left out unless the message has nothing else to show.
func joinLatestMessageLines(lines []string) string {
	var prose, code []string
	inFence := false
	length := 0
	for _, line := range lines {
		if length > MaxLatestMessagePreviewRunes {
			break
		}
		line = strings.TrimSpace(line)
		if latestFencePattern.MatchString(line) {
			inFence = !inFence
			continue
		}
		if line == "" {
			continue
		}
		if inFence {
			code = append(code, line)
			continue
		}
		if text := collapseLatestMessageSpace(latestMessageLine(line)); text != "" {
			prose = append(prose, text)
			length += utf8.RuneCountInString(text)
		}
	}
	if len(prose) == 0 {
		prose = code
	}
	text := collapseLatestMessageSpace(strings.Join(prose, " "))
	return strings.TrimSuffix(strings.TrimPrefix(text, "• "), ":")
}

// latestMessageLine removes the block marks of one Markdown line.
func latestMessageLine(line string) string {
	for strings.HasPrefix(line, ">") {
		line = strings.TrimSpace(strings.TrimPrefix(line, ">"))
	}
	if latestRulePattern.MatchString(line) || latestTableRulePattern.MatchString(line) {
		return ""
	}
	if heading := latestHeadingPattern.FindStringSubmatch(line); heading != nil {
		text := strings.TrimSpace(cleanLatestMessageInline(heading[1]))
		if last, _ := utf8.DecodeLastRuneInString(text); text != "" && !unicode.IsPunct(last) {
			text += ":"
		}
		return text
	}
	if mark := latestBulletPattern.FindString(line); mark != "" {
		text := strings.TrimSpace(cleanLatestMessageInline(line[len(mark):]))
		if text == "" {
			return ""
		}
		return "• " + text
	}
	if strings.HasPrefix(line, "|") {
		line = strings.Trim(line, "| \t")
	}
	return cleanLatestMessageInline(line)
}

// cleanLatestMessageInline removes inline marks and masks the credentials they
// kept apart. Text inside backticks is kept as written, because names and paths
// often contain mark characters.
func cleanLatestMessageInline(line string) string {
	parts := strings.Split(line, "`")
	for index, part := range parts {
		if index%2 == 1 && index < len(parts)-1 {
			continue
		}
		part = latestImagePattern.ReplaceAllString(part, "$1")
		part = latestLinkPattern.ReplaceAllString(part, "$1")
		part = latestHTMLTagPattern.ReplaceAllString(part, " ")
		part = strings.ReplaceAll(part, "**", "")
		part = strings.ReplaceAll(part, "~~", "")
		part = latestStarPattern.ReplaceAllString(part, "$1$2")
		parts[index] = latestUnderscorePattern.ReplaceAllString(part, "$1$2$3")
	}
	return maskLatestMessageCredentials(strings.Join(parts, ""))
}

// collapseLatestMessageSpace joins whitespace and drops characters that could
// change how the surrounding card is displayed: control characters and
// bidirectional overrides.
func collapseLatestMessageSpace(text string) string {
	text = strings.Map(func(r rune) rune {
		switch {
		case unicode.IsSpace(r) || unicode.IsControl(r):
			return ' '
		case unicode.Is(unicode.Bidi_Control, r) || r == utf8.RuneError:
			return -1
		default:
			return r
		}
	}, text)
	return strings.Join(strings.Fields(text), " ")
}

// boundLatestMessage cuts at the rune limit, on a word when one ends nearby.
func boundLatestMessage(text string) string {
	runes := []rune(text)
	if len(runes) <= MaxLatestMessagePreviewRunes {
		return text
	}
	limit := MaxLatestMessagePreviewRunes - utf8.RuneCountInString(latestMessageEllipsis)
	cut := limit
	for index := limit; index > limit-latestMessageWordSlack; index-- {
		if runes[index] == ' ' {
			cut = index
			break
		}
	}
	return strings.TrimRight(string(runes[:cut]), " ") + latestMessageEllipsis
}

func validateLatestMessage(message *LatestMessageSummary) error {
	if message == nil {
		return nil
	}
	if message.SessionID == "" || message.MessageID == "" || message.Preview == "" || message.CreatedAt.IsZero() {
		return errIncompleteLatestMessage
	}
	if err := validateUTF8Bytes("latest message session id", message.SessionID, maxSessionIDBytes); err != nil {
		return err
	}
	if err := validateUTF8Bytes("latest message id", message.MessageID, maxSessionIDBytes); err != nil {
		return err
	}
	return validateUTF8Bytes("latest message preview", message.Preview, MaxLatestMessagePreviewBytes)
}
