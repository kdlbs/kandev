package plugins

import (
	"context"

	"github.com/google/uuid"
)

// Claim gives one browser the pending change. A second claim is refused until
// the trial ends.
func (s *CardStore) Claim(ctx context.Context, viewer Author, session, operation string) (CardClaim, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	record, err := s.load(viewer)
	if err != nil {
		return CardClaim{}, err
	}
	p := record.Pending
	if p == nil || p.Operation != operation || p.Handle != "" || p.Base != record.Revision {
		return CardClaim{}, cardBusy(record, "this change is not available")
	}
	if record.awaitsApproval() {
		return CardClaim{}, cardNeedsApproval(record)
	}
	if p.Kind == CardKindApply {
		if err := s.requireSolo(ctx); err != nil {
			return CardClaim{}, s.refuse(record, err)
		}
	}
	p.Handle, p.Session, p.Expires = uuid.NewString(), session, s.now().Add(cardTrialTTL)
	if err := s.save(record); err != nil {
		return CardClaim{}, err
	}
	return CardClaim{Operation: p.Operation, Handle: p.Handle, Target: p.Target}, nil
}

// refuse drops a change that may no longer go live, so no browser retries it.
// What is already live stays.
func (s *CardStore) refuse(record *cardRecord, cause error) error {
	p := record.Pending
	record.Last = &CardOutcome{Operation: p.Operation, Kind: p.Kind, Status: CardStatusFailed, Reason: "refused"}
	record.Pending = nil
	if err := s.save(record); err != nil {
		return err
	}
	s.notify()
	return cause
}

// trial returns the record only for the browser holding the claim.
func (s *CardStore) trial(viewer Author, session, operation, handle string) (*cardRecord, error) {
	record, err := s.load(viewer)
	if err != nil {
		return nil, err
	}
	p := record.Pending
	if p == nil || handle == "" || p.Operation != operation || p.Handle != handle || p.Session != session ||
		p.Base != record.Revision {
		return nil, cardBusy(record, "this change is not available")
	}
	return record, nil
}

// Entry returns the candidate bytes exactly once per claim.
func (s *CardStore) Entry(viewer Author, session, operation, handle string) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	record, err := s.trial(viewer, session, operation, handle)
	if err != nil {
		return nil, err
	}
	if record.awaitsApproval() {
		return nil, cardNeedsApproval(record)
	}
	if record.Pending.Read {
		return nil, cardBusy(record, "this change is not available")
	}
	module, err := s.verifiedModule(record.Owner, record.Pending.Target.Digest)
	if err != nil {
		return nil, err
	}
	record.Pending.Read = true
	if err := s.save(record); err != nil {
		return nil, err
	}
	return module, nil
}

// Confirm promotes the change after the claiming browser started it.
func (s *CardStore) Confirm(ctx context.Context, viewer Author, session, operation, handle string) (CardState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	record, err := s.load(viewer)
	if err != nil {
		return CardState{}, err
	}
	// A repeated confirm after a lost reply reports the committed result.
	if done := record.Last; record.Pending == nil && done != nil && done.Operation == operation &&
		(done.Status == CardStatusApplied || done.Status == CardStatusRestored) {
		return record.state(), nil
	}
	record, err = s.trial(viewer, session, operation, handle)
	if err != nil {
		return CardState{}, err
	}
	p := record.Pending
	if record.awaitsApproval() {
		return CardState{}, cardNeedsApproval(record)
	}
	if !p.Read {
		return CardState{}, cardBusy(record, "this change is not available")
	}
	if p.Kind == CardKindApply {
		if err := s.requireSolo(ctx); err != nil {
			return CardState{}, s.refuse(record, err)
		}
	}
	if _, err := s.verifiedModule(record.Owner, p.Target.Digest); err != nil {
		return CardState{}, err
	}
	target := p.Target
	outcome := &CardOutcome{Operation: operation, Kind: p.Kind, Status: CardStatusApplied}
	if p.Kind == CardKindApply {
		record.Previous, record.CanUndo = record.Current, true
	} else {
		record.Previous, record.CanUndo, outcome.Status = nil, false, CardStatusRestored
	}
	record.Current, record.Pending, record.Last = &target, nil, outcome
	record.Revision++
	if err := s.save(record); err != nil {
		return CardState{}, err
	}
	s.notify()
	return record.state(), nil
}

// Fail discards the candidate and keeps what is live.
func (s *CardStore) Fail(viewer Author, session, operation, handle, reason string) (CardState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	record, err := s.trial(viewer, session, operation, handle)
	if err != nil {
		return CardState{}, err
	}
	if !cardFailureReasons[reason] {
		reason = "load"
	}
	record.Last = &CardOutcome{Operation: operation, Kind: record.Pending.Kind, Status: CardStatusFailed, Reason: reason}
	record.Pending = nil
	if err := s.save(record); err != nil {
		return CardState{}, err
	}
	s.notify()
	return record.state(), nil
}

// Module returns the live card's bytes to its owner.
func (s *CardStore) Module(viewer Author, digest string) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	record, err := s.load(viewer)
	if err != nil {
		return nil, err
	}
	if record.Current == nil || record.Current.Digest != digest || !record.allows(*record.Current) {
		return nil, ErrDraftNotFound
	}
	return s.verifiedModule(record.Owner, digest)
}

// Serves reports whether id is the viewer's live card, or the one their browser
// is trying, so that it may read the viewer's selected chat status.
func (s *CardStore) Serves(viewer Author, id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	record, err := s.load(viewer)
	if err != nil || id == "" {
		return false
	}
	if record.Current != nil && record.Current.DraftID == id {
		return true
	}
	return record.Pending != nil && record.Pending.Handle != "" && record.Pending.Target.DraftID == id
}
