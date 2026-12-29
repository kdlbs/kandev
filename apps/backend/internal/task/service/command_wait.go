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
		return !(known && f.Phase == "live" && obs.State == streams.RunStateUnknown)
	}
	if run == nil || obs.SourceAgentID != "opencode-acp" || obs.Kind != streams.WorkloadKindShell || obs.RunID != obs.WorkID || obs.CommandGeneration == 0 || obs.SourceCallID == "" {
		return false
	}
	if obs.CommandWait == "reset" {
		if !known || f.Generation != obs.CommandGeneration || f.Call != obs.SourceCallID || f.Phase == "consumed" || f.Phase == "retired" {
			return false
		}
		f.Phase = "retired"
		run.PreviousCommandWait = previous.CommandWaitJSON
		run.CommandWaitJSON = f.Encode()
		return true
	}
	if obs.StartedAt == nil {
		return false
	}
	if !known {
		if obs.CommandWait == "confirmed" {
			return false
		}
		if previous != nil && previous.CommandWaitJSON != nil {
			return false
		}
		reader, ok := s.backgroundWork.(commandEntryReader)
		if !ok {
			return false
		}
		_, step, entry, err := reader.GetTaskWorkflowStepEntry(ctx, work.TaskID)
		if err != nil {
			return false
		}
		f = models.CommandFact{Version: 1, Call: obs.SourceCallID, Turn: work.OriginTurnID, Step: step, Entry: entry, Generation: obs.CommandGeneration, Started: obs.StartedAt.UnixMilli()}
	}
	if f.Turn != "" && obs.OriginTurnID != "" && f.Turn != obs.OriginTurnID {
		return false
	}
	if f.Generation != obs.CommandGeneration || f.Call != obs.SourceCallID || f.Started != obs.StartedAt.UnixMilli() {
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

// Only a new idle snapshot may supersede a manual takeover. Subscription
// renewals prove coverage of a known snapshot, not a new foreground boundary.
func applyCommandObservation(f *models.CommandFact, obs streams.WorkloadRunObservation, now int64) bool {
	if f.Phase == "retired" || f.Phase == "manual" {
		if f.Outcome != "" {
			return false
		}
		switch {
		case obs.State.IsTerminal():
			f.Outcome = string(obs.State)
			f.Phase = "retired"
			return true
		case obs.CommandWait == "lost":
			return true
		case f.Phase != "manual" || obs.CommandWait != "live" || obs.CommandConfirmed <= f.Observed:
			return false
		}
	}
	if obs.CommandWait == "confirmed" {
		if f.Phase != "lost" && f.Phase != "live" {
			return false
		}
		obs.CommandWait = "live"
	}
	return advanceCommandFact(f, obs, now)
}

func advanceCommandFact(f *models.CommandFact, obs streams.WorkloadRunObservation, now int64) bool {
	if obs.CommandWait == "live" && obs.CommandConfirmed > 0 {
		if obs.CommandConfirmed <= f.Observed {
			return false
		}
		now = obs.CommandConfirmed
	} else if f.Phase == obs.CommandWait || f.Phase == "consumed" || f.Phase == "cancelled" {
		return false
	}
	switch obs.CommandWait {
	case "live", "lost":
		if f.Outcome != "" {
			return false
		}
		f.Deadline = 0
	case "exited", "consumed", "cancelled":
		if !obs.State.IsTerminal() || (f.Outcome != "" && f.Outcome != string(obs.State)) {
			return false
		}
		if f.Outcome == "" {
			f.Deadline = 0
		}
		f.Outcome = string(obs.State)
	default:
		return false
	}
	f.Phase = obs.CommandWait
	f.Observed = now
	return true
}
