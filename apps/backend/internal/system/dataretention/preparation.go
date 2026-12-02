package dataretention

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jmoiron/sqlx"
)

// stepPreparation carries out the administrator's recorded backup-or-skip
// choice and only reaches stateReady, which approves the saved revision, once
// the choice is satisfied. A pending choice arms no deletion.
func (s *Service) stepPreparation(lifecycleCtx, ctx context.Context, expectedRevision int64) error {
	started := false
	r, err := s.change(ctx, func(r *record, tx *sqlx.Tx) error {
		if r.Policy.Revision != expectedRevision || r.Preparation.State != statePending {
			return nil
		}
		r.Preparation.State = stateRunning
		if err := s.startOperation(ctx, tx, r, choiceBackup, r.Policy, r.Policy.enabledTargets(), s.opts.Now()); err != nil {
			return err
		}
		started = true
		return nil
	})
	if err != nil {
		return err
	}
	if !started {
		return nil
	}
	s.claimActive(r.Operation.ID, r.Policy.Revision)
	if s.opts.Report != nil {
		s.opts.Report(ctx, r.Operation)
	}
	var receipt string
	if r.Preparation.Choice == choiceBackup {
		receipt, err = s.createBackup(ctx)
	}
	finishCtx := ctx
	var cancel context.CancelFunc
	if err == nil && lifecycleCtx.Err() != nil {
		finishCtx, cancel = context.WithTimeout(context.WithoutCancel(lifecycleCtx), preparationPersistTimeout)
		defer cancel()
	}
	terminal, finishErr := s.finishPreparation(finishCtx, r, receipt, err)
	if terminal != nil && s.opts.Report != nil {
		s.opts.Report(ctx, terminal)
	}
	return finishErr
}

const preparationPersistTimeout = 10 * time.Second

// claimActive registers the just-committed backup identity with the worker. The
// operation is durable before this runs, so a cancel of the same revision finds
// it through the handoff recheck.
func (s *Service) claimActive(id string, revision int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.activeCancel != nil {
		s.activeID = id
		s.activeRevision = revision
	}
}

func (s *Service) createBackup(ctx context.Context) (string, error) {
	if s.opts.CreateBackup == nil {
		return "", errors.New("backup_unavailable")
	}
	receipt, err := s.opts.CreateBackup(ctx)
	if err != nil {
		return "", err
	}
	if receipt == "" {
		return "", errors.New("backup_unavailable")
	}
	return receipt, nil
}

func (s *Service) finishPreparation(ctx context.Context, prepared record, receipt string, backupErr error) (*Operation, error) {
	code, detail := "", ""
	if backupErr != nil {
		code = "backup_failed"
		detail = limitPreparationDetail(backupErr.Error())
	}
	failed := false
	var terminal *Operation
	_, err := s.change(ctx, func(r *record, tx *sqlx.Tx) error {
		if r.Policy.Revision != prepared.Policy.Revision || r.Preparation.State != stateRunning ||
			currentID(r) != prepared.Operation.ID {
			return nil
		}
		if backupErr != nil {
			r.Preparation.State = stateFailed
			r.Preparation.Error = code
			r.PreparationDetail = detail
			finishOperation(r, stateFailed, code, s.opts.Now())
			completed := *r.Operation
			terminal = &completed
			failed = true
			return nil
		}
		r.Preparation.State = stateReady
		r.Preparation.Error = ""
		r.PreparationDetail = ""
		r.Receipt = receipt
		r.ApprovedRevision = r.Policy.Revision
		finishOperation(r, stateSucceeded, "", s.opts.Now())
		completed := *r.Operation
		terminal = &completed
		return s.startCleanup(ctx, tx, r)
	})
	if err != nil {
		return nil, err
	}
	if backupErr != nil {
		// Only a failure this call recorded is logged: a superseded or cancelled
		// preparation recorded nothing, and a cancellation is not a backup failure.
		if failed && !errors.Is(backupErr, context.Canceled) {
			s.logFailure(ctx, "archived data retention preparation failed", backupErr)
		}
		return terminal, errors.New(code)
	}
	return terminal, nil
}

// preparationDetailLimit bounds the raw failure text before JSON encoding.
const preparationDetailLimit = 1024

// limitPreparationDetail normalizes invalid UTF-8 and cuts on a rune boundary.
// JSON escaping can make the stored representation longer than the raw limit.
func limitPreparationDetail(message string) string {
	message = strings.ToValidUTF8(message, "�")
	if len(message) <= preparationDetailLimit {
		return message
	}
	cut := preparationDetailLimit
	for cut > 0 && !utf8.RuneStart(message[cut]) {
		cut--
	}
	return message[:cut]
}

// recoverPreparation fails a preparation whose worker is gone. Ticks are
// serialized, so a record still marked running when a tick observes it has no
// backup worker. An unbacked approval is never left standing, so a restart
// cannot arm a deletion silently.
func (s *Service) recoverPreparation(ctx context.Context, observed record) error {
	_, err := s.change(ctx, func(r *record, _ *sqlx.Tx) error {
		if r.Policy.Revision != observed.Policy.Revision || r.Preparation.State != stateRunning {
			return nil
		}
		if currentID(&observed) == currentID(r) {
			s.failPreparation(r)
		}
		return nil
	})
	return err
}

// failPreparation leaves the saved switches as the administrator chose them but
// unarmed; saving again requires a new backup-or-skip choice.
func (s *Service) failPreparation(r *record) {
	clearApproval(r)
	r.Preparation.State = stateFailed
	r.Preparation.Error = "backup_interrupted"
	finishOperation(r, stateFailed, "backup_interrupted", s.opts.Now())
}
