package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"hash"
	"strconv"
	"sync"
	"time"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/statussummary"
)

// Only classification facts survive a read. Never retain tool bodies in this cache.
type timelineContribution struct {
	id, kind                            string
	at                                  time.Time
	running, failed, cancelled, blocked bool
}

type timelineTail struct {
	key, turnID                         string
	positions                           map[string]int
	facts                               []timelineContribution
	running, failed, cancelled, blocked int
	lastRunning                         int
	digest                              hash.Hash
	revision                            time.Time
}

type timelineSubscription struct {
	mu       sync.Mutex
	revision int64
	tail     *timelineTail
}

func (s *Service) SetTimelineSubscribed(id string, subscribed bool) {
	if subscribed {
		s.timelineSubscriptions.LoadOrStore(id, &timelineSubscription{})
	} else {
		s.timelineSubscriptions.Delete(id)
	}
}

func (s *Service) timelineSeed(ctx context.Context, req TimelineRequest) (*timelineSubscription, int64, error) {
	v, ok := s.timelineSubscriptions.Load(req.SessionID)
	if !ok || req.Before != "" || req.After != "" || req.Around != "" || req.GroupID != "" || req.ParentID != "" {
		return nil, 0, nil
	}
	state, err := s.ReadConversationRevision(ctx, req.SessionID)
	return v.(*timelineSubscription), state.Revision, err
}

func (sub *timelineSubscription) install(revision int64, tail *timelineTail) {
	sub.mu.Lock()
	defer sub.mu.Unlock()
	if revision >= sub.revision {
		sub.revision = revision
		sub.tail = tail
	}
}

func (idx *timelineIndex) tail() *timelineTail {
	if len(idx.rows) == 0 {
		return nil
	}
	e := idx.rows[len(idx.rows)-1]
	if len(e.members) == 0 {
		return nil
	}
	t := &timelineTail{key: e.key(), turnID: e.source.TurnID, positions: make(map[string]int), lastRunning: -1, digest: sha256.New()}
	for _, m := range e.members {
		if idx.protected[timelineCall(m)] || !t.upsert(m) {
			return nil
		}
	}
	return t
}

func (t *timelineTail) count(f timelineContribution, delta int) {
	if f.running {
		t.running += delta
	}
	if f.failed {
		t.failed += delta
	}
	if f.cancelled {
		t.cancelled += delta
	}
	if f.blocked {
		t.blocked += delta
	}
}

// slot withdraws an existing member's facts, or appends a new tail member.
// Out-of-order or re-identified records need a full read.
func (t *timelineTail) slot(m *models.Message) (int, bool) {
	if pos, exists := t.positions[m.ID]; exists {
		old := t.facts[pos]
		if !old.at.Equal(m.CreatedAt) || old.kind != string(m.Type) {
			return 0, false
		}
		t.count(old, -1)
		return pos, true
	}
	pos := len(t.facts)
	if pos > 0 {
		prev := t.facts[pos-1]
		if !statussummary.NewUnreadRank(m.ID, m.CreatedAt).After(statussummary.NewUnreadRank(prev.id, prev.at)) {
			return 0, false
		}
	}
	t.positions[m.ID] = pos
	t.facts = append(t.facts, timelineContribution{})
	_, _ = fmt.Fprintf(t.digest, "%d:%s", len(m.ID), m.ID)
	return pos, true
}

func (t *timelineTail) upsert(m *models.Message) bool {
	if m.TurnID != t.turnID || !timelineToolRow(m) || !timelineActivity(m) || timelineText(m, "parent_tool_call_id") != "" {
		return false
	}
	if pair, _ := timelineExecution(m); pair != "" {
		return false
	}
	pos, ok := t.slot(m)
	if !ok {
		return false
	}
	summary := (&timelineIndex{}).summary([]*models.Message{m})
	f := timelineContribution{id: m.ID, kind: string(m.Type), at: m.CreatedAt, running: summary.Running, failed: summary.Failed, cancelled: summary.Cancelled, blocked: !summary.FoldEligible}
	t.count(f, 1)
	t.facts[pos] = f
	if f.running {
		t.lastRunning = max(t.lastRunning, pos)
	}
	for t.lastRunning >= 0 && !t.facts[t.lastRunning].running {
		t.lastRunning--
	}
	if m.UpdatedAt.After(t.revision) {
		t.revision = m.UpdatedAt
	}
	return true
}

func (s *Service) advanceTimeline(receipt *models.ConversationMutationReceipt) {
	if receipt == nil {
		return
	}
	value, ok := s.timelineSubscriptions.Load(receipt.SessionID)
	if !ok {
		return
	}
	sub := value.(*timelineSubscription)
	sub.mu.Lock()
	defer sub.mu.Unlock()
	if sub.tail == nil || receipt.Revision <= sub.revision {
		return
	}
	if !receipt.Complete || receipt.BaseRevision != sub.revision {
		sub.tail = nil
		return
	}
	for _, op := range receipt.Operations {
		if op.Kind != models.ConversationMutationUpsert || op.Message == nil || op.Message.TaskSessionID != receipt.SessionID || !sub.tail.upsert(op.Message) {
			sub.tail = nil
			return
		}
	}
	sub.revision = receipt.Revision
}

func (s *Service) timelineHeader(ctx context.Context, sessionID, key string) (*TimelineSummary, bool, error) {
	value, ok := s.timelineSubscriptions.Load(sessionID)
	if !ok {
		return nil, false, nil
	}
	current, err := s.ReadConversationRevision(ctx, sessionID)
	if err != nil || !current.Exists {
		return nil, false, err
	}
	sub := value.(*timelineSubscription)
	sub.mu.Lock()
	defer sub.mu.Unlock()
	t := sub.tail
	if t == nil || t.key != key || sub.revision != current.Revision {
		return nil, false, nil
	}
	last := t.facts[len(t.facts)-1]
	action := last.kind
	if t.lastRunning >= 0 {
		action = t.facts[t.lastRunning].kind
	}
	return &TimelineSummary{
		Count: len(t.facts), ToolCount: len(t.facts), Running: t.running > 0, Cancelled: t.cancelled > 0, Failed: t.failed > 0,
		FoldEligible: t.blocked == 0, LatestAction: action, LastID: last.id,
		Epoch:    strconv.Itoa(len(t.facts)) + "-" + hex.EncodeToString(t.digest.Sum(nil)),
		Revision: t.revision.UTC().Format(time.RFC3339Nano), DurationMS: max(0, t.revision.Sub(t.facts[0].at).Milliseconds()),
	}, true, nil
}

func summaryWindow(key string, summary *TimelineSummary) *TimelineWindow {
	return &TimelineWindow{Projection: TimelineProjection, Rows: []TimelineRow{{ID: key, Type: "activity_group", TimelineSummary: summary}}}
}
