package service

import (
	"encoding/json"
	"slices"
	"strings"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/statussummary"
)

func timelineField(m *models.Message, path ...string) any {
	var current any = m.Metadata
	for _, name := range path {
		obj, _ := current.(map[string]any)
		current = obj[name]
	}
	return current
}

func timelineText(m *models.Message, path ...string) string {
	v, _ := timelineField(m, path...).(string)
	return v
}

const (
	timelineStatusPending   = "pending"
	timelineStatusCancelled = "cancelled"
	timelineStatusComplete  = "complete"
)

func timelineCall(m *models.Message) string { return timelineText(m, "tool_call_id") }

func timelineToolRow(m *models.Message) bool {
	switch m.Type {
	case models.MessageTypeToolCall, models.MessageTypeToolRead, models.MessageTypeToolExecute,
		models.MessageTypeToolSearch, models.MessageTypeToolEdit:
		return true
	}
	return false
}

func timelineInteraction(m *models.Message) bool {
	return m.Type == models.MessageTypePermissionRequest || m.Type == models.MessageTypeClarificationRequest
}

func timelineActivity(m *models.Message) bool {
	if !timelineToolRow(m) && m.Type != models.MessageTypeThinking {
		return false
	}
	switch timelineText(m, "normalized", "kind") {
	case "subagent_task", "context_compaction":
		return false
	}
	background := timelineField(m, "normalized", "shell_exec", "background")
	if background == true || background == float64(1) ||
		timelineField(m, "normalized", "generic", "output", "monitor") != nil {
		return false
	}
	if m.Type != models.MessageTypeToolCall {
		return true
	}
	for _, name := range []string{timelineText(m, "normalized", "generic", "name"), timelineText(m, "title"), m.Content} {
		if strings.Contains(name, "show_rich_output") {
			return false
		}
	}
	return true
}

func buildTimelineIndex(messages []*models.Message) *timelineIndex {
	idx := &timelineIndex{children: map[string][]*models.Message{}, parent: map[string]string{}, protected: map[string]bool{}, facts: map[string]*models.Message{}}
	idx.nextUser = make(map[string]string)
	idx.linkChildren(messages, idx.scanOwners(messages))
	for _, m := range idx.visible(messages) {
		idx.appendRow(m)
	}
	return idx
}

// scanOwners records adjacent prompts and protected calls, and returns the
// subagent messages by the tool call that can own children.
func (idx *timelineIndex) scanOwners(messages []*models.Message) map[string]*models.Message {
	parents := map[string]*models.Message{}
	for i, m := range messages {
		if i > 0 && m.AuthorType == models.MessageAuthorUser && messages[i-1].AuthorType == models.MessageAuthorUser {
			idx.nextUser[messages[i-1].ID] = m.ID
		}
		call := timelineCall(m)
		if call == "" {
			continue
		}
		if timelineText(m, "normalized", "kind") == "subagent_task" {
			parents[call] = m
		}
		if m.Type == models.MessageTypePermissionRequest {
			idx.protected[call] = true
		}
	}
	return parents
}

func (idx *timelineIndex) linkChildren(messages []*models.Message, parents map[string]*models.Message) {
	for _, m := range messages {
		p := parents[timelineText(m, "parent_tool_call_id")]
		if p == nil || p.TurnID != m.TurnID || timelineInteraction(m) {
			continue
		}
		owner := p.ID
		for idx.parent[owner] != "" {
			owner = idx.parent[owner]
		}
		if owner == m.ID {
			continue
		}
		idx.children[p.ID] = append(idx.children[p.ID], m)
		idx.parent[m.ID] = p.ID
	}
}

func (idx *timelineIndex) appendRow(m *models.Message) {
	entry := timelineEntry{source: m}
	if timelineActivity(m) {
		if len(idx.rows) > 0 {
			last := &idx.rows[len(idx.rows)-1]
			if last.members != nil && m.TurnID != "" && last.source.TurnID == m.TurnID {
				last.members = append(last.members, m)
				return
			}
		}
		if m.Type != models.MessageTypeThinking {
			entry.members = []*models.Message{m}
		}
	}
	idx.rows = append(idx.rows, entry)
}

func timelineSnapshotKey(m *models.Message) string {
	switch {
	case m.Type == models.MessageTypeTodo && m.TurnID != "":
		return "todo:" + m.TurnID
	case m.Type == models.MessageTypeAgentPlan && strings.HasPrefix(timelineCall(m), "agent-plan:"):
		return timelineCall(m)
	case m.Type == models.MessageTypeScriptExecution && m.Metadata["script_type"] == "agent_boot" && m.Metadata["is_resuming"] == true:
		return "resume"
	}
	return ""
}

func (idx *timelineIndex) remember(m *models.Message) {
	if m.Metadata["retrying"] == true {
		idx.facts["retrying"] = m
	}
	if m.AuthorType == models.MessageAuthorAgent && (m.Type == models.MessageTypeMessage || m.Type == models.MessageTypeContent) {
		idx.facts["latest_response"] = m
	}
	if m.AuthorType == models.MessageAuthorUser {
		if idx.facts["initial_prompt"] == nil {
			idx.facts["initial_prompt"] = m
		}
		idx.facts["latest_prompt"] = m
	}
	if m.Type == models.MessageTypeStatus || m.AuthorType == models.MessageAuthorUser {
		idx.facts["last_status_or_user"] = m
	}
	if m.Type == models.MessageTypeTodo {
		idx.facts["todo"] = m
	}
	if m.Type == models.MessageTypeScriptExecution {
		switch m.Metadata["script_type"] {
		case timelineSetupScript:
			idx.facts["setup"] = m
			idx.facts["setup:"+m.ID] = m
		case "agent_boot":
			idx.facts["boot"] = m
		}
	}
	if m.Metadata["recovery_actions"] == true {
		idx.facts["recovery"] = m
	}
}

func timelinePending(m *models.Message) bool {
	if m.Metadata["permission_presentation"] == "automatic" || m.Metadata["permission_presentation"] == "unavailable" {
		return false
	}
	switch timelineText(m, "status") {
	case "", timelineStatusPending:
		return true
	}
	return false
}

// timelineTurnOutput reports whether a row counts as visible agent output.
func timelineTurnOutput(m *models.Message) bool {
	if m.AuthorType != models.MessageAuthorAgent || m.TurnID == "" {
		return false
	}
	switch m.Type {
	case models.MessageTypeTodo, models.MessageTypeAgentPlan:
		return true
	case models.MessageTypeMessage, models.MessageTypeContent, "":
		return strings.TrimSpace(m.Content) != ""
	}
	return timelineToolRow(m) || timelineInteraction(m)
}

// timelinePlanGrowth reports whether m extends the preceding unkeyed plan snapshot.
func timelinePlanGrowth(rows []*models.Message, m *models.Message) bool {
	if len(rows) == 0 || m.Type != models.MessageTypeAgentPlan || m.TurnID == "" || timelineSnapshotKey(m) != "" {
		return false
	}
	prev := rows[len(rows)-1]
	return prev.Type == m.Type && prev.TurnID == m.TurnID && timelineSnapshotKey(prev) == "" &&
		prev.Content != m.Content && strings.HasPrefix(m.Content, prev.Content)
}

func (idx *timelineIndex) visible(messages []*models.Message) []*models.Message {
	latest := map[string]string{}
	output := map[string]bool{}
	for _, m := range messages {
		idx.remember(m)
		if key := timelineSnapshotKey(m); key != "" {
			latest[key] = m.ID
		}
		if timelineTurnOutput(m) {
			output[m.TurnID] = true
		}
	}
	visible := statussummary.UnreadCandidateMessageTypes()
	stamps := map[string]bool{}
	var rows []*models.Message
	for _, m := range messages {
		if idx.parent[m.ID] != "" || timelineHidden(m, latest, output, stamps) {
			continue
		}
		if timelineInteraction(m) {
			if timelinePending(m) {
				idx.pending = append(idx.pending, m)
			}
			if m.Type == models.MessageTypePermissionRequest || timelinePending(m) {
				continue
			}
		} else if !slices.Contains(visible, string(m.Type)) {
			continue
		}
		if timelinePlanGrowth(rows, m) {
			rows[len(rows)-1] = m
			continue
		}
		rows = append(rows, m)
	}
	return rows
}

func timelineHidden(m *models.Message, latest map[string]string, output, stamps map[string]bool) bool {
	if m.Type == models.MessageTypeStatus && (m.Content == "Session resumed" || m.Content == "New session started") {
		return true
	}
	if m.Type == models.MessageTypeScriptExecution && m.Metadata["script_type"] == timelineSetupScript {
		return true
	}
	if m.Metadata["empty_turn"] == true && output[m.TurnID] {
		return true
	}
	if timelineText(m, "git_operation_error_dismissed_at") != "" {
		return true
	}
	if key := timelineSnapshotKey(m); key != "" && latest[key] != m.ID {
		return true
	}
	if m.Metadata["recovery_actions"] == true {
		for _, key := range []string{"recovery_stamp", "error_stamp", "failure_stamp"} {
			if stamp := timelineText(m, key); stamp != "" {
				seen := stamps[stamp]
				stamps[stamp] = true
				return seen
			}
		}
	}
	return false
}

type executionPair struct{ execution, terminal []*models.Message }

func timelineExecution(m *models.Message) (string, bool) {
	if m.Type != models.MessageTypeToolExecute || m.TurnID == "" || !timelineActivity(m) {
		return "", false
	}
	id := timelineCall(m)
	var session string
	dec := json.NewDecoder(strings.NewReader(id))
	if dec.Decode(&session) != nil || session == "" {
		return "", false
	}
	prefix := id[:dec.InputOffset()]
	native, ok := strings.CutPrefix(id[len(prefix):], ":")
	if !ok {
		return "", false
	}
	exec, terminal := strings.CutPrefix(native, "terminal:")
	if !strings.HasPrefix(exec, "exec-") || exec == "exec-" {
		return "", false
	}
	return prefix + ":" + exec, terminal
}

func timelineOperations(rows []*models.Message) [][]*models.Message {
	pairs := map[string]*executionPair{}
	for _, m := range rows {
		key, terminal := timelineExecution(m)
		if key == "" {
			continue
		}
		p := pairs[key]
		if p == nil {
			p = &executionPair{}
			pairs[key] = p
		}
		if terminal {
			p.terminal = append(p.terminal, m)
		} else {
			p.execution = append(p.execution, m)
		}
	}
	mates := map[string]*models.Message{}
	for _, p := range pairs {
		if len(p.execution) != 1 || len(p.terminal) != 1 {
			continue
		}
		a, b := p.execution[0], p.terminal[0]
		cmd := timelineText(a, "normalized", "shell_exec", "command")
		if cmd != "" && cmd == timelineText(b, "normalized", "shell_exec", "command") && a.TurnID == b.TurnID &&
			timelineText(a, "parent_tool_call_id") == timelineText(b, "parent_tool_call_id") {
			mates[a.ID] = b
			mates[b.ID] = a
		}
	}
	seen := map[string]bool{}
	ops := make([][]*models.Message, 0, len(rows))
	for _, m := range rows {
		if seen[m.ID] {
			continue
		}
		op := []*models.Message{m}
		if mate := mates[m.ID]; mate != nil {
			op = append(op, mate)
			seen[mate.ID] = true
		}
		ops = append(ops, op)
	}
	return ops
}

func (idx *timelineIndex) summary(rows []*models.Message) *TimelineSummary {
	last := rows[len(rows)-1]
	s := &TimelineSummary{Epoch: timelineEpoch(rows), Revision: timelineRevision(rows), LastID: last.ID, FoldEligible: true}
	// Members can finish out of order, so the latest update bounds the run.
	finished := rows[0].UpdatedAt
	for _, m := range rows {
		if m.UpdatedAt.After(finished) {
			finished = m.UpdatedAt
		}
	}
	s.DurationMS = max(0, finished.Sub(rows[0].CreatedAt).Milliseconds())
	for _, op := range timelineOperations(rows) {
		if op[0].Type == models.MessageTypeThinking {
			continue
		}
		s.Count++
		if timelineToolRow(op[0]) {
			s.ToolCount++
		}
		running := false
		for _, m := range op {
			running = idx.addMember(s, m) || running
		}
		if running || !s.Running {
			s.LatestAction = string(op[0].Type)
		}
		s.Running = s.Running || running
	}
	s.FoldEligible = s.FoldEligible && s.Count > 0 && !s.Running && !s.Failed && !s.Cancelled
	return s
}

// addMember folds one record's outcome into the summary and reports whether it is running.
func (idx *timelineIndex) addMember(s *TimelineSummary, m *models.Message) bool {
	if m.RequestsInput || idx.protected[timelineCall(m)] || !timelineActivity(m) {
		s.FoldEligible = false
	}
	switch timelineText(m, "status") {
	case "running", timelineStatusPending, "in_progress":
		return true
	case "error", "failed":
		s.Failed = true
	case timelineStatusCancelled:
		s.Cancelled = true
	case timelineStatusComplete, "completed", "success":
		if code, ok := timelineField(m, "normalized", "shell_exec", "output", "exit_code").(float64); ok && code != 0 {
			s.Failed = true
		}
	default:
		s.FoldEligible = false
	}
	return false
}
