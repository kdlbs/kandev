package orchestrator

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/task/models"
)

const (
	commandRestart = "restart"
	commandRetry   = "retry"
	commandRetire  = "retire"
	commandUnknown = "unknown"
)

type commandStore interface {
	workflowTaskStepEntryReader
	CommandWaitSessions(context.Context) ([]string, error)
	CommandWaitRuns(context.Context, string) ([]models.BackgroundRun, error)
	UpdateCommandFact(context.Context, models.BackgroundRun, models.CommandFact) (bool, error)
}

type commandSession struct {
	taskID   atomic.Value
	failures int
	pending  string
	mu       sync.Mutex
	timer    *time.Timer
}

// CommandActivitySnapshot reads all four fields at one parked revision.
func (s *Service) CommandActivitySnapshot(id string) (bool, uint64, bool, *models.CommandWait) {
	s.parkedMu.Lock()
	defer s.parkedMu.Unlock()
	st := s.parkedStates[id]
	if st == nil {
		return false, 0, false, nil
	}
	return st.parked, st.revision, st.process, st.command
}

func commandSummary(facts []models.CommandFact, now int64) *models.CommandWait {
	p := &models.CommandWait{}
	lost := false
	var earliest int64
	for _, f := range facts {
		switch f.Phase {
		case streams.CommandWaitLive:
			p.Active++
			p.LiveWorkIDs = append(p.LiveWorkIDs, f.WorkID)
			if p.Started == 0 || p.Started > f.Started {
				p.Started = f.Started
			}
		case streams.CommandWaitLost:
			lost = true
			p.UnconfirmedWorkIDs = append(p.UnconfirmedWorkIDs, f.WorkID)
			p.LastConfirmed = max(p.LastConfirmed, f.LastConfirmed)
		case streams.CommandWaitExited, streams.CommandWaitCancelled:
			p.FinishedWorkIDs = append(p.FinishedWorkIDs, f.WorkID)
			switch streams.RunState(f.Outcome) {
			case streams.RunStateCompleted:
				p.Completed++
			case streams.RunStateFailed:
				p.Failed++
			default:
				p.Interrupted++
			}
		default:
			continue
		}
		if earliest == 0 || f.Started < earliest {
			earliest = f.Started
		}
		p.Observed = max(p.Observed, f.Observed)
		p.Deadline = max(p.Deadline, f.Deadline)
	}
	if p.Active == 0 {
		p.Started = earliest
	}
	return commandSummaryPhase(p, lost, now)
}

func commandSummaryPhase(p *models.CommandWait, lost bool, now int64) *models.CommandWait {
	switch {
	case p.Active > 0:
		p.Phase = streams.CommandWaitLive
		p.Deadline = 0
	case lost:
		p.Phase = streams.CommandWaitLost
		if now >= p.Deadline {
			p.Phase = commandUnknown
		}
	case p.Completed+p.Failed+p.Interrupted > 0:
		p.Phase = "awaiting"
		if now >= p.Deadline {
			p.Phase = "inspect"
		}
	default:
		return nil
	}
	return p
}

func (s *Service) restoreCommandWaits(ctx context.Context) {
	store, ok := s.repo.(commandStore)
	if !ok {
		return
	}
	ids, err := store.CommandWaitSessions(ctx)
	if err != nil {
		s.logger.Warn("command wait recovery failed", zap.Error(err))
		return
	}
	for _, id := range ids {
		s.refreshCommands(ctx, id, commandRestart)
	}
}

func (s *Service) refreshCommands(ctx context.Context, id, reason string) {
	_, ok := s.repo.(commandStore)
	if !ok || id == "" {
		return
	}
	for {
		slot, exists := s.commandSessions.Load(id)
		if !exists {
			if reason != commandRestart && reason != "event" {
				return
			}
			slot, _ = s.commandSessions.LoadOrStore(id, &commandSession{})
		}
		c := slot.(*commandSession)
		c.mu.Lock()
		if current, _ := s.commandSessions.Load(id); current != c {
			c.mu.Unlock()
			continue
		}
		defer c.mu.Unlock()
		if c.timer != nil {
			c.timer.Stop()
			c.timer = nil
		}
		if shouldReplaceCommandReason(c.pending, reason) {
			c.pending = reason
		}
		readCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if !s.refreshCommandSession(readCtx, id, c) {
			c.failures = min(c.failures+1, 5)
			c.timer = time.AfterFunc(time.Second<<(c.failures-1), func() { s.refreshCommands(context.Background(), id, commandRetry) })
		}
		return
	}
}

// Preserve a failed ownership change across timer or publication retries.
func shouldReplaceCommandReason(pending, next string) bool {
	if next == commandRetry {
		return false
	}
	switch pending {
	case commandRetire:
		return false
	case streams.CommandWaitManual:
		return next == commandRetire
	case commandRestart, streams.CommandWaitLost:
		return next == commandRetire || next == streams.CommandWaitManual
	default:
		return true
	}
}

func (s *Service) refreshCommandSession(ctx context.Context, id string, c *commandSession) bool {
	session, err := s.repo.GetTaskSession(ctx, id)
	if errors.Is(err, models.ErrTaskSessionNotFound) || (session == nil && err == nil) {
		s.commandSessions.CompareAndDelete(id, c)
		return true
	}
	if err != nil || session == nil {
		return false
	}
	c.taskID.Store(session.TaskID)
	reason := c.pending
	now := time.Now().UnixMilli()
	idle, err := s.canProjectCommandWait(ctx, session, reason)
	if err != nil {
		return false
	}
	facts, ok := readCommandFacts(ctx, s.repo.(commandStore), session, reason, idle, now)
	if !ok {
		return false
	}
	c.pending = ""
	c.failures = 0
	var next *models.CommandWait
	if idle {
		next = commandSummary(facts, now)
	}
	if next != nil && next.Deadline > now {
		c.timer = time.AfterFunc(time.Until(time.UnixMilli(next.Deadline)), func() { s.refreshCommands(context.Background(), id, "expiry") })
	}
	s.projectCommands(ctx, session, next)
	if len(facts) == 0 {
		s.commandSessions.CompareAndDelete(id, c)
	}
	return true
}

func (s *Service) canProjectCommandWait(ctx context.Context, session *models.TaskSession, reason string) (bool, error) {
	if session.State != models.TaskSessionStateWaitingForInput || sessionHasWakeupHold(session) {
		return false, nil
	}
	switch reason {
	case "leave", streams.CommandWaitManual, commandRetire:
		return false, nil
	}
	messages, err := s.repo.FindActiveClarificationMessagesBySessionID(ctx, session.ID)
	if err != nil || len(messages) > 0 {
		return false, err
	}
	permissions, err := s.pendingPermissionsForProjection(ctx, session.ID)
	if err != nil {
		return false, err
	}
	return !slices.ContainsFunc(permissions, func(p streams.PendingAgentPermission) bool { return !p.Background }), nil
}

func readCommandFacts(ctx context.Context, store commandStore, session *models.TaskSession, reason string, idle bool, now int64) ([]models.CommandFact, bool) {
	runs, err := store.CommandWaitRuns(ctx, session.ID)
	if err != nil {
		return nil, false
	}
	_, step, entry, err := store.GetTaskWorkflowStepEntry(ctx, session.TaskID)
	if err != nil {
		return nil, false
	}
	var facts []models.CommandFact
	for _, run := range runs {
		f, ok := run.CommandFact()
		if !ok || f.Phase == streams.CommandWaitRetired || f.Phase == streams.CommandWaitConsumed {
			continue
		}
		old := f
		f = reconcileCommandFact(f, commandEntry{step: step, id: entry}, reason, idle, isTerminalSessionState(session.State), now)
		if old != f {
			saved, err := store.UpdateCommandFact(ctx, run, f)
			if err != nil || !saved {
				return nil, false
			}
		}
		if f.Phase != streams.CommandWaitRetired {
			facts = append(facts, f)
		}
	}
	return facts, true
}

type commandEntry struct {
	step string
	id   int64
}

func reconcileCommandFact(f models.CommandFact, entry commandEntry, reason string, idle, terminal bool, now int64) models.CommandFact {
	if f.Outcome == "" {
		f.Step, f.Entry = entry.step, entry.id
	}
	if terminal || reason == commandRetire || f.Step != entry.step || f.Entry != entry.id {
		f.Phase = streams.CommandWaitRetired
		return f
	}
	if reason == streams.CommandWaitManual {
		f.Phase = streams.CommandWaitRetired
		if f.Outcome == "" {
			f.Phase = streams.CommandWaitManual
			f.Observed = max(now, f.Observed)
		}
		f.Deadline = 0
		return f
	}
	return reconcileCommandDeadline(f, reason, idle, now)
}

func reconcileCommandDeadline(f models.CommandFact, reason string, idle bool, now int64) models.CommandFact {
	switch {
	case f.Phase == streams.CommandWaitManual:
	case (reason == commandRestart || reason == streams.CommandWaitLost) && f.Phase == streams.CommandWaitLive:
		f.Phase = streams.CommandWaitLost
		f.Deadline = now + 60000
	case f.Phase == streams.CommandWaitCancelled && f.Deadline == 0:
		f.Deadline = now
	case (idle || f.Phase == streams.CommandWaitLost) && f.Phase != streams.CommandWaitLive && f.Deadline == 0:
		f.Deadline = now + 60000
	}
	return f
}

func (s *Service) projectCommands(ctx context.Context, session *models.TaskSession, next *models.CommandWait) {
	attested := s.ObservedDetachedLaunch(session.ID)
	s.parkedMu.Lock()
	st := s.parkedStateLocked(session.ID)
	if st.command == next || commandWaitEqual(next, st.command) {
		s.parkedMu.Unlock()
		return
	}
	st.command = next
	st.evidenceVersion++
	parked, revision, changed := recomputeParkedLocked(st, attested, "", false, session.State)
	if !changed {
		st.revision++
		revision = st.revision
	}
	t := parkedProjectionTransition{parked: parked, revision: revision, process: st.process}
	t.taskParked, t.taskRevision, t.taskChanged = s.recomputeTaskParkedLocked(session.TaskID, session.ID, parked)
	s.parkedMu.Unlock()
	s.publishParkedTransition(ctx, session.TaskID, session.ID, t)
	if t.taskChanged {
		s.publishTaskParkedTransition(ctx, session.TaskID, t.taskParked, t.taskRevision)
	}
}

func (s *Service) stopCommandTimer(id string) {
	if slot, ok := s.commandSessions.LoadAndDelete(id); ok {
		c := slot.(*commandSession)
		c.mu.Lock()
		if c.timer != nil {
			c.timer.Stop()
		}
		c.mu.Unlock()
	}
}

func commandWaitEqual(a, b *models.CommandWait) bool {
	if a == nil || b == nil {
		return a == b
	}
	return reflect.DeepEqual(a, b)
}
