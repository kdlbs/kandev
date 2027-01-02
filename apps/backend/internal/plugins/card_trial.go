package plugins

import (
	"context"

	"github.com/google/uuid"
)

// findPendingByOperation selects the card whose pending change has operation.
func (r *cardRecord) findPendingByOperation(operation string) int {
	idx := findEntryByOperation(r, operation)
	if idx >= 0 {
		r.selectEntry(idx)
	}
	return idx
}

// Claim gives one browser the pending change. A second claim is refused until
// the trial ends.
func (s *CardStore) Claim(ctx context.Context, viewer Author, session, operation string) (CardClaim, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	record, err := s.load(viewer)
	if err != nil {
		return CardClaim{}, err
	}
	if record.findPendingByOperation(operation) < 0 {
		return CardClaim{}, cardBusy(record, "this change is not available")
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
	record.Last = &CardOutcome{
		Operation: p.Operation, Kind: p.Kind, Status: CardStatusFailed, Reason: "refused",
		ID: p.Target.DraftID, Title: p.Target.Title,
		ResultAt: cardResultAt(s.now()),
	}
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
	idx := record.findPendingByOperation(operation)
	if idx < 0 {
		return nil, cardBusy(record, "this change is not available")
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

func (r *cardRecord) committedOperation(operation string) bool {
	for _, entry := range r.entries {
		if entry.Pending == nil && entry.Last != nil && entry.Last.Operation == operation &&
			(entry.Last.Status == CardStatusApplied || entry.Last.Status == CardStatusRestored) {
			return true
		}
	}
	return false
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
	if record.committedOperation(operation) {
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
	if record.Current == nil || record.Current.Digest != target.Digest {
		record.DataUndo = nil
		record.RuntimeErrors = nil
	}
	outcome := &CardOutcome{Operation: operation, Kind: p.Kind, Status: CardStatusApplied}
	if p.Kind == CardKindApply {
		if record.Current != nil {
			record.History = pushCardHistory(record.Previous, record.History, *record.Current)
			syncCardPrevious(&record.Previous, record.History)
		} else {
			record.History = nil
			record.Previous = nil
		}
		record.CanUndo = true
	} else {
		record.History = popCardHistory(record.Previous, record.History)
		syncCardPrevious(&record.Previous, record.History)
		record.CanUndo = len(record.History) > 0 || record.Previous != nil
		outcome.Status = CardStatusRestored
	}
	record.Current, record.Pending, record.Last = &target, nil, outcome
	record.PageUndo = nil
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
	record.Last = &CardOutcome{
		Operation: operation, Kind: record.Pending.Kind, Status: CardStatusFailed,
		Reason: reason, ID: record.Pending.Target.DraftID, Title: record.Pending.Target.Title,
		ResultAt: cardResultAt(s.now()),
	}
	record.Pending = nil
	if err := s.save(record); err != nil {
		return CardState{}, err
	}
	s.notify()
	return record.state(), nil
}

// Module returns a live card's bytes to its owner.
func (s *CardStore) Module(viewer Author, digest string) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	record, err := s.load(viewer)
	if err != nil {
		return nil, err
	}
	for _, entry := range record.entries {
		if entry.Current != nil && entry.Current.Digest == digest && record.allows(*entry.Current) {
			return s.verifiedModule(record.Owner, digest)
		}
	}
	return nil, ErrDraftNotFound
}

// Serves reports whether id is one of the viewer's live cards, or one their
// browser is trying, so that it may read the viewer's selected chat status.
func (s *CardStore) Serves(viewer Author, id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	record, err := s.load(viewer)
	if err != nil || id == "" {
		return false
	}
	for _, entry := range record.entries {
		if entry.Current != nil && entry.Current.DraftID == id {
			return true
		}
		if entry.Pending != nil && entry.Pending.Handle != "" && entry.Pending.Target.DraftID == id {
			return true
		}
	}
	return false
}
