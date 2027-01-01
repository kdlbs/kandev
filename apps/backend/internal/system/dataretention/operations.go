package dataretention

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
)

type HTTPService interface {
	Get(context.Context) (Status, error)
	Save(context.Context, Update) (Status, error)
	Analyze(context.Context, Policy) (string, error)
	Run(context.Context, int64) (string, error)
	Cancel(context.Context, string) (Status, error)
	CancelPreparation(context.Context, int64) (Status, error)
	Adopted(context.Context) bool
}

const cleanupSettingsPath = "/settings/system/data-storage?tab=database#system-database-cleanup"

// Analyze starts a read-only estimate of every target with the draft windows,
// whether or not the target is enabled, so the effect is visible before a
// target is turned on. Nothing is saved.
func (s *Service) Analyze(ctx context.Context, draft Policy) (string, error) {
	if s.adopted(ctx) {
		return "", errCleanupPolicyAdopted
	}
	if err := draft.validate(); err != nil {
		return "", err
	}
	r, err := s.change(ctx, func(r *record, tx *sqlx.Tx) error {
		// A pending or running preparation owns the operation slot too, so an
		// analysis must be refused rather than overwriting its identity.
		if operationBusy(r) {
			return errors.New("busy")
		}
		return s.startOperation(ctx, tx, r, kindAnalysis, draft, draft.allTargets(), s.opts.Now())
	})
	if err != nil {
		return "", err
	}
	s.notify()
	return r.Operation.ID, nil
}

// Run starts a cleanup pass of the enabled targets against the saved, approved
// policy revision.
func (s *Service) Run(ctx context.Context, revision int64) (string, error) {
	if s.adopted(ctx) {
		return "", errCleanupPolicyAdopted
	}
	r, err := s.change(ctx, func(r *record, tx *sqlx.Tx) error {
		if r.Policy.Revision != revision {
			return errors.New("conflict")
		}
		if !approved(r) {
			return errors.New("preparation_required")
		}
		if operationBusy(r) {
			return errors.New("busy")
		}
		if err := s.startCleanup(ctx, tx, r); err != nil {
			return err
		}
		// The pass reschedules when it ends, so the pending slot is released here.
		r.NextDueAt = nil
		return nil
	})
	if err != nil {
		return "", err
	}
	s.notify()
	return r.Operation.ID, nil
}

// Cancel stops the named operation at its next batch boundary. Cancelling a
// backup clears the preparation so a late backup cannot arm cleanup.
func (s *Service) Cancel(ctx context.Context, id string) (Status, error) {
	if s.adopted(ctx) {
		return Status{}, errCleanupPolicyAdopted
	}
	observed, err := s.interruptValidated(ctx, func(r *record) error {
		return validateCancellation(r, id)
	})
	if err != nil {
		return Status{}, err
	}
	r, err := s.change(ctx, func(r *record, tx *sqlx.Tx) error {
		if r.Policy.Revision != observed.Policy.Revision {
			return errors.New("conflict")
		}
		if err := validateCancellation(r, id); err != nil {
			return err
		}
		now := s.opts.Now()
		finishOperation(r, stateCancelled, "", now)
		if r.Operation.Kind == choiceBackup {
			clearApproval(r)
			r.Preparation = Preparation{State: stateNone}
			return nil
		}
		scheduleNextPass(r, now)
		return nil
	})
	if err != nil {
		return Status{}, err
	}
	s.mu.Lock()
	if s.activeCancel != nil && s.activeID == id && s.activeRevision == observed.Policy.Revision {
		s.activeCancel()
	}
	s.mu.Unlock()
	s.notify()
	return r.Status, nil
}

// CancelPreparation stops a pending or running backup choice. The saved target
// switches remain in place, but the revision stays unarmed until a new choice
// completes successfully.
func (s *Service) CancelPreparation(ctx context.Context, revision int64) (Status, error) {
	if s.adopted(ctx) {
		return Status{}, errCleanupPolicyAdopted
	}
	observed, err := s.interruptValidated(ctx, func(r *record) error {
		return validatePreparationCancellation(r, revision)
	})
	if err != nil {
		return Status{}, err
	}
	r, err := s.change(ctx, func(r *record, _ *sqlx.Tx) error {
		if r.Policy.Revision != observed.Policy.Revision {
			return errors.New("conflict")
		}
		if err := validatePreparationCancellation(r, revision); err != nil {
			return err
		}
		if r.Operation != nil && r.Operation.Kind == choiceBackup && r.Operation.State == stateRunning {
			finishOperation(r, stateCancelled, "", s.opts.Now())
		}
		clearApproval(r)
		r.Preparation = Preparation{State: stateNone}
		return nil
	})
	if err != nil {
		return Status{}, err
	}
	s.notify()
	return r.Status, nil
}

func validatePreparationCancellation(r *record, revision int64) error {
	if r.Policy.Revision != revision {
		return errors.New("conflict")
	}
	switch r.Preparation.State {
	case statePending:
		return nil
	case stateRunning:
		if r.Operation != nil && r.Operation.Kind == choiceBackup && r.Operation.State == stateRunning {
			return nil
		}
	}
	return errors.New("conflict")
}

func validateCancellation(r *record, id string) error {
	if r.Operation == nil || r.Operation.ID != id {
		return errors.New("not_found")
	}
	if r.Operation.State != stateRunning {
		return errors.New("conflict")
	}
	return nil
}

func (s *Service) startCleanup(ctx context.Context, q queryerContextWithRebind, r *record) error {
	return s.startOperation(ctx, q, r, kindCleanup, r.Policy, r.Policy.enabledTargets(), s.opts.Now())
}

// startOperation captures the schema version and every target's upper cursor
// before any row is touched, so a migration or a concurrent insert mid-pass ends
// the pass instead of widening or skipping its window.
func (s *Service) startOperation(ctx context.Context, q queryerContextWithRebind, r *record, kind string, policy Policy, targets []string, now time.Time) error {
	var schemaVersion int
	if err := scanGet(ctx, q, &schemaVersion, `PRAGMA schema_version`); err != nil {
		return err
	}
	op := &Operation{
		ID:             uuid.NewString(),
		Kind:           kind,
		State:          stateRunning,
		Targets:        targets,
		Results:        map[string]*TargetResult{},
		Cutoffs:        policy.cutoffs(now),
		StartedAt:      now,
		PolicyRevision: r.Policy.Revision,
	}
	p := progress{SchemaVersion: schemaVersion, Revision: r.Policy.Revision, Started: true}
	if kind != choiceBackup {
		for _, target := range targets {
			op.result(target)
			if err := captureUpper(ctx, q, &p, target); err != nil {
				return err
			}
		}
		p.Phase = nextPhase(targets, "")
	}
	r.Operation = op
	r.Progress = p
	return nil
}
