package process

import (
	"context"
	"errors"
	"maps"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

type publicationRequest struct {
	ctx   context.Context
	event streams.AgentEvent
	done  chan publicationResult
}
type publicationResult struct {
	cursor postedMessageCursor
	err    error
}

var errRichOutputSubmissionUnavailable = errors.New("rich output submission no longer available")

func (m *Manager) RichOutputEnabled() bool {
	return m.cfg != nil && m.cfg.RichOutputPublication && m.cfg.DurableJournalPath != ""
}

func (m *Manager) RichOutputBinding() (uint64, string, error) {
	m.deliveryPromptMu.Lock()
	defer m.deliveryPromptMu.Unlock()
	// Self-started turns belong to the authenticated execution's session.
	// An epoch fences calls that span a prompt or terminal during CSV resolution.
	if len(m.deliveryPromptByGeneration) == 0 && m.RichOutputEnabled() && m.cfg.SessionID != "" {
		return m.publicationEpoch, "", nil
	}
	if len(m.deliveryPromptByGeneration) == 1 {
		for generation, submission := range m.deliveryPromptByGeneration {
			if generation != 0 && submission != "" {
				return generation, submission, nil
			}
		}
	}
	return 0, "", errors.New("rich output requires a unique active submission")
}

func (m *Manager) PublishRichOutput(ctx context.Context, generation uint64, submission string, card *streams.RichOutput) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	id := "rich-output-" + uuid.NewString()
	event := streams.AgentEvent{
		Type: streams.EventTypeMessageChunk, Text: "Rich output",
		CanonicalMessageID: id, CanonicalMessageBaseID: id, ProtocolMessageID: id,
		RichOutput: card, SessionID: m.cfg.SessionID,
		PromptGeneration: generation, DeliverySubmissionID: submission,
	}
	cursor, err := m.queuePublication(ctx, event)
	if err != nil {
		return "", err
	}
	if !m.waitForDeliveryAck(ctx, cursor, time.Now().Add(20*time.Second)) {
		return "", errors.New("rich output projection pending, check history before retrying")
	}
	return id, nil
}

func (m *Manager) queuePublication(ctx context.Context, event streams.AgentEvent) (postedMessageCursor, error) {
	req := publicationRequest{ctx, event, make(chan publicationResult, 1)}
	select {
	case m.publications <- req:
	case <-ctx.Done():
		return postedMessageCursor{}, ctx.Err()
	}
	select {
	case r := <-req.done:
		return r.cursor, r.err
	case <-ctx.Done():
		return postedMessageCursor{}, ctx.Err()
	}
}

// Only forwardUpdates calls commitPublication. Earlier adapter updates have
// committed, and the next update cannot consume a sequence until this returns.
func (m *Manager) commitPublication(req publicationRequest, failed bool) (committed bool) {
	var result publicationResult
	defer func() { req.done <- result }()
	generation, submission, err := m.RichOutputBinding()
	e := req.event
	if failed || err != nil || generation != e.PromptGeneration || submission != e.DeliverySubmissionID || !m.RichOutputEnabled() || !m.deliveryJournalAvailable() {
		result.err = errRichOutputSubmissionUnavailable
		return
	}
	if result.err = req.ctx.Err(); result.err != nil {
		return
	}
	if submission == "" {
		// Let canonical projection find or create the session's continuation turn.
		e.PromptGeneration = 0
	}
	persisted, err := m.persistDeliveryEventContext(req.ctx, e)
	if err != nil || persisted.DeliverySequence == 0 {
		result.err = errors.New("rich output was not confirmed, check chat history")
		return
	}
	result.cursor = postedMessageCursor{persisted.DeliveryStreamID, persisted.DeliverySequence}
	m.signalDeliveryWakeup()
	return true
}

func rejectPendingPublication(request **publicationRequest, remaining *int) {
	if request == nil || remaining == nil {
		return
	}
	if *request != nil {
		(*request).done <- publicationResult{err: errRichOutputSubmissionUnavailable}
		*request = nil
	}
	*remaining = 0
}

const genericToolCategoryOther = "other"

func (m *Manager) prepareProviderEvent(event *streams.AgentEvent) {
	event.RichOutput = nil
	if !m.RichOutputEnabled() || (event.Type != streams.EventTypeToolCall && event.Type != streams.EventTypeToolUpdate) {
		return
	}
	name := event.ToolName
	if p := event.NormalizedPayload; p != nil && p.IsMCPTool() && p.Generic() != nil {
		name = p.Generic().Name
	}
	if event.NormalizedPayload != nil && event.NormalizedPayload.Generic() == nil {
		return
	}
	// Some transports expose only a generic category. The title may suppress
	// a legacy presentation here, but can never authorize publication.
	if !isRichOutputEchoEvent(name, event.ToolTitle, event.NormalizedPayload) {
		return
	}
	if event.NormalizedPayload == nil || event.NormalizedPayload.Generic() == nil {
		event.NormalizedPayload = streams.NewGeneric(name, nil)
	} else {
		event.NormalizedPayload = event.NormalizedPayload.Snapshot()
	}
	event.NormalizedPayload.Generic().PublicationEcho = true
}

func isRichOutputEchoEvent(name, title string, payload *streams.NormalizedPayload) bool {
	if isRichOutputEcho(name) {
		return true
	}
	if name != "" && name != genericToolCategoryOther {
		return false
	}
	if isRichOutputEcho(title) {
		return true
	}
	return payload != nil && payload.Generic() != nil && isRichOutputMCPInput(payload.Generic().Input)
}

func isRichOutputMCPInput(input any) bool {
	fields, ok := input.(map[string]any)
	if !ok {
		return false
	}
	if raw, ok := fields["raw_input"]; ok {
		return isRichOutputMCPInput(raw)
	}
	tool, _ := fields["toolName"].(string)
	if provider, _ := fields["providerIdentifier"].(string); provider == "kandev" {
		return tool == "show_rich_output_kandev"
	}
	server, _ := fields["server"].(string)
	tool, _ = fields["tool"].(string)
	return server == "kandev-rich-output" && tool == "show_rich_output_kandev"
}

func isRichOutputEcho(name string) bool {
	const tool = "show_rich_output_kandev"
	name = strings.TrimSpace(name)
	if name == tool {
		return true
	}
	for _, server := range []string{"kandev-rich-output", "kandev"} {
		for _, prefix := range []string{"mcp__" + server + "__", "mcp." + server + ".", server + "/", server + ": ", server + "-"} {
			if name == prefix+tool {
				return true
			}
		}
	}
	return false
}

// Text before a publication is immutable. A cumulative snapshot can replace
// only its suffix after that boundary. Track character counts, never text.
type publicationSegments struct {
	submission, segment string
	lengths             map[string]int
	frozen              map[string]int
}

func (s *publicationSegments) bind(submission string) {
	if s.submission != submission || s.lengths == nil {
		*s = publicationSegments{submission: submission, lengths: make(map[string]int)}
	}
}

func (s *publicationSegments) split(e streams.AgentEvent) {
	s.bind(e.DeliverySubmissionID)
	s.segment = e.CanonicalMessageID
	previous := s.frozen
	s.frozen = maps.Clone(s.lengths)
	// A shortened snapshot never moves an earlier card's boundary back.
	for id, length := range previous {
		s.frozen[id] = max(s.frozen[id], length)
	}
}

func (s *publicationSegments) apply(e *streams.AgentEvent) {
	if isTerminalDeliveryEvent(*e) && s.submission == e.DeliverySubmissionID {
		*s = publicationSegments{}
		return
	}
	id := e.ProtocolMessageID
	if e.Type != streams.EventTypeMessageChunk || e.ParentToolCallID != "" || e.Role == "user" || id == "" {
		return
	}
	s.bind(e.DeliverySubmissionID)
	if e.ReplaceMessageContent {
		providerLength := utf8.RuneCountInString(e.Text)
		e.Text = trimProviderPrefix(e.Text, s.frozen[id])
		s.lengths[id] = providerLength
	} else {
		providerLength := utf8.RuneCountInString(e.Text)
		if boundary := s.frozen[id]; boundary > s.lengths[id] {
			e.Text = trimProviderPrefix(e.Text, boundary-s.lengths[id])
		}
		s.lengths[id] += providerLength
	}
	if s.segment != "" {
		e.ProtocolMessageID = s.segment + "/" + id
		e.CanonicalMessageID, e.CanonicalMessageBaseID = "", ""
	}
}

func trimProviderPrefix(text string, runes int) string {
	for ; runes > 0 && text != ""; runes-- {
		_, size := utf8.DecodeRuneInString(text)
		text = text[size:]
	}
	return text
}
