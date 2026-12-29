package service

import (
	"context"
	"time"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/task/models"
)

type commandEntryReader interface {
	GetTaskWorkflowStepEntry(context.Context, string) (string, string, int64, error)
}

// Persist lifecycle changes in the same compare-and-swap as the workload.
// Historical updates still settle a retired run without reopening its advice.
func (s *Service) recordCommandFact(ctx context.Context, obs streams.WorkloadRunObservation, work *models.BackgroundWorkload, run, previous *models.BackgroundRun) bool {
	f, known := previous.CommandFact()
	if obs.CommandWait == "" {
		// Legacy prompt cleanup knows only that the foreground ended.
		return !known || f.Phase != streams.CommandWaitLive || obs.State != streams.RunStateUnknown
	}
	if run == nil || !ownedCommandObservation(obs) {
		return false
	}
	if obs.CommandWait == "reset" {
		if !known || !canResetCommand(f, obs) {
			return false
		}
		f.Phase = streams.CommandWaitRetired
		run.PreviousCommandWait = previous.CommandWaitJSON
		run.CommandWaitJSON = f.Encode()
		return true
	}
	if obs.StartedAt == nil {
		return false
	}
	if !known {
		var ok bool
		f, ok = s.newCommandFact(ctx, obs, work, previous)
		if !ok {
			return false
		}
	}
	if !matchesCommandObservation(f, obs) {
		return false
	}

	if !applyCommandObservation(&f, obs, time.Now().UnixMilli()) {
		return false
	}
	if previous != nil {
		run.PreviousCommandWait = previous.CommandWaitJSON
	}
	run.CommandWaitJSON = f.Encode()
	return true
}

func canResetCommand(f models.CommandFact, obs streams.WorkloadRunObservation) bool {
	return f.Generation == obs.CommandGeneration && f.Call == obs.SourceCallID &&
		f.Phase != streams.CommandWaitConsumed && f.Phase != streams.CommandWaitRetired
}

func ownedCommandObservation(obs streams.WorkloadRunObservation) bool {
	return obs.SourceAgentID == "opencode-acp" && obs.Kind == streams.WorkloadKindShell && obs.RunID == obs.WorkID && obs.CommandGeneration != 0 && obs.SourceCallID != ""
}

func matchesCommandObservation(f models.CommandFact, obs streams.WorkloadRunObservation) bool {
	if f.Turn != "" && obs.OriginTurnID != "" && f.Turn != obs.OriginTurnID {
		return false
	}
	return f.Generation == obs.CommandGeneration && f.Call == obs.SourceCallID && f.Started == obs.StartedAt.UnixMilli()
}

func (s *Service) newCommandFact(ctx context.Context, obs streams.WorkloadRunObservation, work *models.BackgroundWorkload, previous *models.BackgroundRun) (models.CommandFact, bool) {
	if obs.CommandWait == streams.CommandWaitConfirmed || (previous != nil && previous.CommandWaitJSON != nil) {
		return models.CommandFact{}, false
	}
	reader, ok := s.backgroundWork.(commandEntryReader)
	if !ok {
		return models.CommandFact{}, false
	}
	_, step, entry, err := reader.GetTaskWorkflowStepEntry(ctx, work.TaskID)
	if err != nil {
		return models.CommandFact{}, false
	}
	return models.CommandFact{Version: 1, Call: obs.SourceCallID, Turn: work.OriginTurnID, Step: step, Entry: entry, Generation: obs.CommandGeneration, Started: obs.StartedAt.UnixMilli()}, true
}

// Only a new idle snapshot may supersede a manual takeover. Subscription
// renewals prove coverage of a known snapshot, not a new foreground boundary.
func applyCommandObservation(f *models.CommandFact, obs streams.WorkloadRunObservation, now int64) bool {
	if f.Phase == streams.CommandWaitRetired || f.Phase == streams.CommandWaitManual {
		if f.Outcome != "" {
			return false
		}
		switch {
		case obs.State.IsTerminal():
			f.Outcome = string(obs.State)
			f.Phase = streams.CommandWaitRetired
			return true
		case obs.CommandWait == streams.CommandWaitLost:
			return true
		case f.Phase != streams.CommandWaitManual || obs.CommandWait != streams.CommandWaitLive || obs.CommandConfirmed <= f.Observed:
			return false
		}
	}
	if obs.CommandWait == streams.CommandWaitConfirmed {
		if f.Phase != streams.CommandWaitLost && f.Phase != streams.CommandWaitLive {
			return false
		}
		obs.CommandWait = streams.CommandWaitLive
	}
	return advanceCommandFact(f, obs, now)
}

func advanceCommandFact(f *models.CommandFact, obs streams.WorkloadRunObservation, now int64) bool {
	if obs.CommandWait == streams.CommandWaitLive && obs.CommandConfirmed > 0 {
		if obs.CommandConfirmed <= f.Observed {
			return false
		}
		now = obs.CommandConfirmed
	} else if f.Phase == obs.CommandWait || f.Phase == streams.CommandWaitConsumed || f.Phase == streams.CommandWaitCancelled {
		return false
	}
	if !applyCommandWaitTransition(f, obs.CommandWait, obs.State) {
		return false
	}
	if obs.CommandWait == streams.CommandWaitLive {
		f.LastConfirmed = now
	}
	f.Phase = obs.CommandWait
	f.Observed = now
	return true
}

func applyCommandWaitTransition(f *models.CommandFact, wait string, state streams.RunState) bool {
	switch wait {
	case streams.CommandWaitLive, streams.CommandWaitLost:
		if f.Outcome != "" {
			return false
		}
		f.Deadline = 0
	case streams.CommandWaitExited, streams.CommandWaitConsumed, streams.CommandWaitCancelled:
		if !state.IsTerminal() || (f.Outcome != "" && f.Outcome != string(state)) {
			return false
		}
		if f.Outcome == "" {
			f.Deadline = 0
		}
		f.Outcome = string(state)
	default:
		return false
	}
	return true
}
