package cleanup

import (
	"context"
	"time"
)

// DetailPackingPaused reports whether running cleanup work or an unexpired,
// unconsumed estimate must pause background detail packing.
func (s *Service) DetailPackingPaused(ctx context.Context) (bool, error) {
	if s == nil || !s.supported() {
		return false, nil
	}
	r, err := readRecord(ctx, s.pool.Reader())
	if err != nil {
		return false, err
	}
	if operationRunning(r.Operation) || runRunning(r.ActiveRun) {
		return true, nil
	}
	return openCleanupEstimate(r.Operation, s.now()), nil
}

func openCleanupEstimate(op *Operation, now time.Time) bool {
	if op == nil || op.Kind != operationKindAnalysis || op.ConsumedBy != "" {
		return false
	}
	if op.State != stateSucceeded && op.State != "partial" {
		return false
	}
	return op.ExpiresAt == nil || now.Before(*op.ExpiresAt)
}

func applyActiveRunStatus(status *Status, run *Run, admin bool) bool {
	if run == nil {
		return false
	}
	if !admin {
		status.Active = &OperationView{State: run.State, Phase: run.Phase}
		status.Phase = run.Phase
		return true
	}
	runCopy := *run
	view := runView(&runCopy)
	view.Stale = run.Generation != status.Generation
	status.Run = &view
	status.OperationID = run.ID
	active := OperationView{
		ID: run.ID, Kind: "cleanup",
		State: run.State, Phase: run.Phase,
		StartedAt: run.StartedAt, UpdatedAt: run.UpdatedAt,
		FinishedAt: run.FinishedAt, Error: run.Error,
	}
	status.Active = &active
	status.Phase = run.Phase
	return true
}

func setAdminRunView(status *Status, run *Run) {
	runCopy := *run
	view := runView(&runCopy)
	view.Stale = run.Generation != status.Generation
	status.Run = &view
}

func applyOperationStatus(status *Status, op *Operation, admin bool, now time.Time) {
	stale := op.Generation != status.Generation || !isCurrentToolPayloadRuleSet(op.Selection.RuleSetVersion)
	expired := op.ExpiresAt != nil && !now.Before(*op.ExpiresAt)
	if op.State != stateRunning {
		expired = expired && op.Kind == operationKindAnalysis
	}
	if op.State == stateRunning {
		applyRunningOperation(status, op, admin)
		status.Phase = op.Phase
		return
	}
	view := buildOperationView(op, admin, stale, expired)
	status.Last = &view
	setOperationStatusDetails(status, op, admin, stale, expired)
	status.Phase = op.Phase
	if stale || expired {
		status.Phase = "stale"
	}
}

func applyRunningOperation(status *Status, op *Operation, admin bool) {
	stale := op.Generation != status.Generation || !isCurrentToolPayloadRuleSet(op.Selection.RuleSetVersion)
	view := buildOperationView(op, admin, stale, false)
	status.Active = &view
	if admin {
		status.OperationID = op.ID
		if op.Kind == operationKindAnalysis {
			status.PreviewID = op.ID
			status.PreviewExpiresAt = op.ExpiresAt
		}
	}
}

func setOperationStatusDetails(status *Status, op *Operation, admin, stale, expired bool) {
	if !admin {
		return
	}
	status.OperationID = op.ID
	if op.Kind != operationKindAnalysis {
		return
	}
	status.PreviewID = op.ID
	status.PreviewExpiresAt = op.ExpiresAt
	status.ManifestDigest = op.ManifestDigest
	status.PreviewExpired = expired
	status.PreviewStale = stale
}
