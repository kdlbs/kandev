package service

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

const TimelineProjection = "timeline_v1"

const timelineGroupPrefix = "turn-group-"

const timelineSetupScript = "setup"

var (
	ErrTimelineChanged = errors.New("timeline membership changed")
	ErrTimelineRequest = errors.New("invalid timeline request")
)

type TimelineRequest struct {
	SummaryOnly                      bool
	SessionID, Before, After, Around string
	GroupID, ParentID, Epoch         string
	Limit                            int
}

type TimelineSummary struct {
	Count        int    `json:"count"`
	ToolCount    int    `json:"tool_count"`
	Running      bool   `json:"running"`
	Failed       bool   `json:"failed"`
	Cancelled    bool   `json:"cancelled"`
	FoldEligible bool   `json:"fold_eligible"`
	LatestAction string `json:"latest_action"`
	LastID       string `json:"last_id"`
	Epoch        string `json:"epoch"`
	Revision     string `json:"revision"`
	DurationMS   int64  `json:"duration_ms,omitempty"`
	// ReadCursor is the persisted read cursor when this group contains it.
	ReadCursor string `json:"read_cursor,omitempty"`
}

type TimelineRow struct {
	NextUserID string      `json:"next_user_id,omitempty"`
	ID         string      `json:"id"`
	Type       string      `json:"type"`
	TurnID     string      `json:"turn_id"`
	Message    *v1.Message `json:"message,omitempty"`
	*TimelineSummary
	Children *TimelineSummary `json:"children,omitempty"`
}

type TimelineCoverage struct {
	First         string `json:"first"`
	Last          string `json:"last"`
	StartComplete bool   `json:"start_complete"`
	EndComplete   bool   `json:"end_complete"`
	Contiguous    bool   `json:"contiguous"`
}

type TimelineWindow struct {
	Projection   string                      `json:"projection"`
	Rows         []TimelineRow               `json:"rows"`
	Before       string                      `json:"before,omitempty"`
	After        string                      `json:"after,omitempty"`
	HasMore      bool                        `json:"has_more"`
	Epoch        string                      `json:"epoch,omitempty"`
	Revision     string                      `json:"revision,omitempty"`
	Path         []string                    `json:"path,omitempty"`
	Coverage     map[string]TimelineCoverage `json:"timeline_coverage,omitempty"`
	ActiveTurnID string                      `json:"active_turn_id,omitempty"`
	Turns        []*models.Turn              `json:"-"`
	Pending      []*v1.Message               `json:"pending_actions"`
	Context      map[string]*v1.Message      `json:"context"`
}

type timelineEntry struct {
	source  *models.Message
	members []*models.Message
}

func (e timelineEntry) key() string {
	if e.members != nil {
		return timelineGroupPrefix + e.source.ID
	}
	return e.source.ID
}

type timelineIndex struct {
	readCursor string
	nextUser   map[string]string
	rows       []timelineEntry
	children   map[string][]*models.Message
	parent     map[string]string
	protected  map[string]bool
	pending    []*models.Message
	facts      map[string]*models.Message
}

func (req TimelineRequest) conflictingCursors() bool {
	return req.Before != "" && req.After != "" || req.Around != "" && (req.Before != "" || req.After != "")
}

func normalizeTimelineRequest(req *TimelineRequest) error {
	if req.Limit < 0 || req.conflictingCursors() {
		return ErrTimelineRequest
	}
	if req.Limit == 0 {
		req.Limit = 20
	}
	req.Limit = min(req.Limit, 50)
	if !req.member() && (req.After != "" || req.Epoch != "") {
		return ErrTimelineRequest
	}
	if req.SummaryOnly && (req.GroupID == "" || req.Before != "" || req.After != "" || req.Around != "") {
		return ErrTimelineRequest
	}
	return nil
}

func (req TimelineRequest) member() bool { return req.GroupID != "" || req.ParentID != "" }

// timelineSelection builds the window from the newest chunks the reader has scanned.
type timelineSelection struct {
	req        TimelineRequest
	readCursor string
	keepTail   bool
	result     *TimelineWindow
	tail       *timelineTail
}

// holdsAll reports that older chunks cannot add members to the requested owner:
// a visible row already precedes the group, or the subagent's parent is scanned.
func (idx *timelineIndex) holdsAll(req TimelineRequest) bool {
	if req.GroupID != "" {
		return slices.IndexFunc(idx.rows, func(e timelineEntry) bool { return e.key() == req.GroupID }) > 0
	}
	return req.ParentID != "" && len(idx.children[req.ParentID]) > 0
}

// pick returns nil rows to ask for an older chunk.
func (sel *timelineSelection) pick(newestFirst []*models.Message, more bool) ([]*models.Message, error) {
	rows := slices.Clone(newestFirst)
	slices.Reverse(rows)
	index := buildTimelineIndex(rows)
	index.readCursor = sel.readCursor
	req := sel.req
	if more && !req.member() && len(index.rows) < req.Limit {
		return nil, nil
	}
	window, selected, err := index.window(req, more)
	if more && !index.holdsAll(req) && (err != nil || len(selected) < req.Limit || len(index.rows) == 0 ||
		selected[0].TurnID == rows[0].TurnID || req.member() && index.parent[rows[0].ID] != "") {
		return nil, nil
	}
	sel.result = window
	if sel.keepTail && err == nil {
		sel.tail = index.tail()
	}
	return selected, err
}

// requireTimelineAnchors rejects a cursor or owner outside the session before
// the scan would otherwise walk the whole history looking for it.
func (s *Service) requireTimelineAnchors(ctx context.Context, req TimelineRequest) error {
	group := strings.TrimPrefix(req.GroupID, timelineGroupPrefix)
	for _, id := range []string{req.Before, req.After, req.Around, req.ParentID, group} {
		if id == "" {
			continue
		}
		message, err := s.messages.GetMessage(ctx, id)
		if errors.Is(err, sql.ErrNoRows) || err == nil && message.TaskSessionID != req.SessionID {
			return repoerrors.ErrTaskNotFound
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) ReadTimeline(ctx context.Context, req TimelineRequest) (*TimelineWindow, error) {
	if err := s.AuthorizeSessionAccess(ctx, req.SessionID); err != nil {
		return nil, err
	}
	if err := normalizeTimelineRequest(&req); err != nil {
		return nil, err
	}
	if req.SummaryOnly {
		if summary, ok, err := s.timelineHeader(ctx, req.SessionID, req.GroupID); err != nil {
			return nil, err
		} else if ok {
			return summaryWindow(req.GroupID, summary), nil
		}
	}
	if err := s.requireTimelineAnchors(ctx, req); err != nil {
		return nil, err
	}
	sub, revision, err := s.timelineSeed(ctx, req)
	if err != nil {
		return nil, err
	}
	sel := &timelineSelection{req: req, keepTail: sub != nil}
	if !req.member() && s.sessions != nil {
		session, err := s.sessions.GetTaskSession(ctx, req.SessionID)
		if err != nil {
			return nil, err
		}
		if session != nil {
			sel.readCursor = session.LastReadMessageID
		}
	}
	if err := s.scanTimeline(ctx, sel); err != nil {
		return nil, err
	}
	if sel.tail != nil && sel.result.ActiveTurnID == sel.tail.turnID {
		sub.install(revision, sel.tail)
	}
	return sel.result, nil
}

func (s *Service) scanTimeline(ctx context.Context, sel *timelineSelection) error {
	reader, ok := s.messages.(repository.TimelineReader)
	if !ok {
		return s.scanWholeTimeline(ctx, sel)
	}
	window, err := reader.ReadTimelineSource(ctx, sel.req.SessionID, !sel.req.member(), sel.pick)
	if err != nil {
		return err
	}
	sel.result.Turns = window.Turns
	sel.result.ActiveTurnID = window.ActiveTurnID()
	return s.populateTimeline(ctx, sel.req, sel.result, window.Messages)
}

// scanWholeTimeline serves repositories without a snapshot reader while history fits one page.
func (s *Service) scanWholeTimeline(ctx context.Context, sel *timelineSelection) error {
	window, err := s.ListMessagesWithTurnWindow(ctx, ListMessagesRequest{TaskSessionID: sel.req.SessionID, Limit: MaxMessagesPageSize, Sort: "desc", IncludeTurns: true})
	if err != nil {
		return err
	}
	if window.HasMore {
		return errors.New("timeline snapshot reader required")
	}
	if _, err = sel.pick(window.Messages, false); err != nil {
		return err
	}
	sel.result.Turns = window.Turns
	sel.result.ActiveTurnID = window.ActiveTurnID()
	return nil
}

func (s *Service) populateTimeline(ctx context.Context, req TimelineRequest, out *TimelineWindow, messages []*models.Message) error {
	if err := s.projectRunningNotices(ctx, messages); err != nil {
		return err
	}
	full := make(map[string]*models.Message, len(messages))
	for _, m := range messages {
		full[m.ID] = m
	}
	for i, row := range out.Rows {
		if row.Message == nil {
			continue
		}
		m := full[row.ID]
		if m == nil {
			return errors.New("missing projected message")
		}
		out.Rows[i].Message = m.ToAPI()
	}
	if req.GroupID != "" || req.ParentID != "" {
		return nil
	}
	fillTimelineFacts(out.Context, messages)
	sessionID := req.SessionID
	pending, err := s.messages.ListPendingInteractions(ctx, models.PendingInteractionFilter{SessionIDs: []string{sessionID}})
	if err != nil {
		return err
	}
	out.Pending = make([]*v1.Message, 0, len(pending))
	for _, m := range pending {
		out.Pending = append(out.Pending, m.ToAPI())
	}
	initial := out.Context["initial_prompt"]
	if out.HasMore && (initial == nil || initial.PromptIndex != 1) {
		rows, _, err := s.messages.ListMessagesPaginated(ctx, sessionID, models.ListMessagesOptions{AuthorType: "user", Limit: 1, Sort: "asc"})
		if err != nil {
			return err
		}
		delete(out.Context, "initial_prompt")
		if len(rows) > 0 {
			out.Context["initial_prompt"] = rows[0].ToAPI()
		}
	}
	return nil
}

// fillTimelineFacts adds facts that precede the scanned window. Every setup
// script keeps its own entry, since a multi-repository task runs several.
func fillTimelineFacts(facts map[string]*v1.Message, messages []*models.Message) {
	for _, m := range messages {
		switch {
		case m.Type == models.MessageTypeTodo && facts["todo"] == nil:
			facts["todo"] = m.ToAPI()
		case m.Type == models.MessageTypeScriptExecution && m.Metadata["script_type"] == timelineSetupScript:
			facts["setup:"+m.ID] = m.ToAPI()
		}
	}
}

func (idx *timelineIndex) window(req TimelineRequest, more bool) (*TimelineWindow, []*models.Message, error) {
	out := &TimelineWindow{Projection: TimelineProjection, Rows: []TimelineRow{}, Pending: []*v1.Message{}, Context: map[string]*v1.Message{}}
	if req.GroupID != "" || req.ParentID != "" {
		return idx.memberWindow(req, out)
	}
	end := len(idx.rows)
	if req.Before != "" {
		end = slices.IndexFunc(idx.rows, func(e timelineEntry) bool { return e.source.ID == req.Before })
		if end < 0 {
			return nil, nil, repoerrors.ErrTaskNotFound
		}
	}
	if req.Around != "" {
		target, path := idx.locate(req.Around)
		if target < 0 {
			return nil, nil, repoerrors.ErrTaskNotFound
		}
		out.Path = path
		end = min(end, target+1+req.Limit/2)
	}
	start := max(0, end-req.Limit)
	out.HasMore = start > 0 || more
	out.Coverage = map[string]TimelineCoverage{}
	selected := make([]*models.Message, 0, end-start)
	for i := start; i < end; i++ {
		entry := idx.rows[i]
		msg := entry.source
		if i == start {
			out.Before = msg.ID
		}
		if entry.members != nil {
			summary := idx.summary(entry.members)
			if slices.ContainsFunc(entry.members, func(m *models.Message) bool { return m.ID == idx.readCursor }) {
				summary.ReadCursor = idx.readCursor
			}
			out.Rows = append(out.Rows, TimelineRow{ID: entry.key(), Type: "activity_group", TurnID: msg.TurnID, TimelineSummary: summary})
		} else {
			out.Rows = append(out.Rows, idx.messageRow(msg))
		}
		selected = append(selected, msg)
		if msg.TurnID != "" {
			idx.cover(out, i, more)
		}
	}
	for _, m := range idx.pending {
		out.Pending = append(out.Pending, m.ToAPI())
	}
	for key, m := range idx.facts {
		out.Context[key] = m.ToAPI()
	}
	return out, selected, nil
}

func (idx *timelineIndex) cover(out *TimelineWindow, i int, more bool) {
	entry := idx.rows[i]
	turn := entry.source.TurnID
	c := out.Coverage[turn]
	prevSame := i > 0 && idx.rows[i-1].source.TurnID == turn
	if c.First == "" {
		c.First = entry.key()
		c.Contiguous = true
		c.StartComplete = !prevSame && (i > 0 || !more)
	} else if !prevSame {
		c.Contiguous = false
	}
	c.Last = entry.key()
	c.EndComplete = i+1 == len(idx.rows) || idx.rows[i+1].source.TurnID != turn
	out.Coverage[turn] = c
}

func (idx *timelineIndex) messageRow(msg *models.Message) TimelineRow {
	row := TimelineRow{ID: msg.ID, Type: "message", TurnID: msg.TurnID, Message: msg.ToAPI(), NextUserID: idx.nextUser[msg.ID]}
	if children := idx.children[msg.ID]; len(children) > 0 {
		row.Children = idx.summary(children)
	}
	return row
}

func (idx *timelineIndex) locate(id string) (int, []string) {
	path := []string{id}
	for idx.parent[id] != "" {
		id = idx.parent[id]
		path = append(path, id)
	}
	slices.Reverse(path)
	for i, e := range idx.rows {
		if e.members == nil && e.source.ID == id {
			return i, path
		}
		if slices.ContainsFunc(e.members, func(m *models.Message) bool { return m.ID == id }) {
			return i, append([]string{e.key()}, path...)
		}
	}
	return -1, nil
}

func timelineEpoch(rows []*models.Message) string {
	h := sha256.New()
	for _, m := range rows {
		_, _ = fmt.Fprintf(h, "%d:%s", len(m.ID), m.ID)
	}
	return strconv.Itoa(len(rows)) + "-" + hex.EncodeToString(h.Sum(nil))
}

func checkTimelineEpoch(rows []*models.Message, epoch string) error {
	if epoch == "" {
		return ErrTimelineRequest
	}
	n, _, ok := strings.Cut(epoch, "-")
	count, err := strconv.Atoi(n)
	if !ok || err != nil || count <= 0 {
		return ErrTimelineRequest
	}
	if count > len(rows) || timelineEpoch(rows[:count]) != epoch {
		return ErrTimelineChanged
	}
	return nil
}

func (idx *timelineIndex) membersOf(req TimelineRequest) []*models.Message {
	if req.GroupID != "" {
		for _, e := range idx.rows {
			if e.key() == req.GroupID {
				return e.members
			}
		}
	}
	return idx.children[req.ParentID]
}

// memberBounds returns the half-open operation range the cursor selects.
func memberBounds(ops [][]*models.Message, req TimelineRequest) (int, int, error) {
	left, right := 0, len(ops)
	cursor := req.Before + req.After + req.Around
	if cursor != "" {
		pos := slices.IndexFunc(ops, func(op []*models.Message) bool {
			return slices.ContainsFunc(op, func(m *models.Message) bool { return m.ID == cursor })
		})
		if pos < 0 {
			return 0, 0, repoerrors.ErrTaskNotFound
		}
		switch {
		case req.Before != "":
			right = pos
		case req.After != "":
			left = pos + 1
			right = min(right, left+req.Limit)
		default:
			right = min(right, pos+1+req.Limit/2)
		}
	}
	return max(left, right-req.Limit), right, nil
}

func (idx *timelineIndex) memberWindow(req TimelineRequest, out *TimelineWindow) (*TimelineWindow, []*models.Message, error) {
	members := idx.membersOf(req)
	if len(members) == 0 {
		return nil, nil, repoerrors.ErrTaskNotFound
	}
	if req.SummaryOnly {
		return summaryWindow(req.GroupID, idx.summary(members)), members[:1], nil
	}
	if err := checkTimelineEpoch(members, req.Epoch); err != nil {
		return nil, nil, err
	}
	ops := timelineOperations(members)
	left, right, err := memberBounds(ops, req)
	if err != nil {
		return nil, nil, err
	}
	out.HasMore = left > 0
	out.Epoch = timelineEpoch(members)
	out.Revision = timelineRevision(members)
	var selected []*models.Message
	for _, op := range ops[left:right] {
		for _, msg := range op {
			selected = append(selected, msg)
			out.Rows = append(out.Rows, idx.messageRow(msg))
		}
	}
	if left < right {
		if left > 0 {
			out.Before = ops[left][0].ID
		}
		if right < len(ops) {
			out.After = ops[right-1][0].ID
		}
	}
	return out, selected, nil
}

func timelineRevision(rows []*models.Message) string {
	var latest time.Time
	for _, m := range rows {
		if m.UpdatedAt.After(latest) {
			latest = m.UpdatedAt
		}
	}
	return latest.UTC().Format(time.RFC3339Nano)
}
