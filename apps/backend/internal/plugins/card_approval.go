package plugins

import (
	"context"
	"slices"
	"time"
)

// Consent for card data. A card may read the viewer's selected chat status by
// default. Any other data kind needs the author to allow it in their browser,
// once per card (draft), data kind and workspace; the journal is already per
// person and workspace. Until then no byte of such a version is served and no
// data of that kind is readable. Only the browser routes record consent.

const (
	cardDataTasks = "tasks"

	// cardApprovalTTL is how long a change waits for the author's answer.
	cardApprovalTTL = 24 * time.Hour

	CardStatusDeclined = "declined"

	cardApprovalNote = "The person must click Allow on Home before this card goes live. " +
		"Tell them, and do not apply again while it is pending."
)

type cardApproval struct {
	DraftID string `json:"id"`
	Data    string `json:"data"`
}

// allows reports whether version may run and read its data.
func (r *cardRecord) allows(version CardVersion) bool {
	return version.Data == "" ||
		slices.Contains(r.Approvals, cardApproval{DraftID: version.DraftID, Data: version.Data})
}

func (r *cardRecord) awaitsApproval() bool {
	return r.Pending != nil && !r.allows(r.Pending.Target)
}

func cardNeedsApproval(record *cardRecord) error {
	return cardBusy(record, "this change needs the person's approval")
}

// Allow records consent for the change waiting for it and lets a browser
// claim it. Repeating it for the same change changes nothing.
func (s *CardStore) Allow(ctx context.Context, viewer Author, operation string) (CardState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	record, err := s.load(viewer)
	if err != nil {
		return CardState{}, err
	}
	p := record.Pending
	if p == nil || p.Operation != operation {
		return CardState{}, cardBusy(record, "this change is not available")
	}
	if !record.awaitsApproval() {
		return record.state(), nil
	}
	if err := s.requireSolo(ctx); err != nil {
		return CardState{}, s.refuse(record, err)
	}
	record.Approvals = append(record.Approvals, cardApproval{DraftID: p.Target.DraftID, Data: p.Target.Data})
	p.Expires = s.now().Add(cardPendingTTL)
	if err := s.save(record); err != nil {
		return CardState{}, err
	}
	s.notify()
	return record.state(), nil
}

// Decline drops a change that waits for consent and keeps what is live.
func (s *CardStore) Decline(viewer Author, operation string) (CardState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	record, err := s.load(viewer)
	if err != nil {
		return CardState{}, err
	}
	if last := record.Last; record.Pending == nil && last != nil && last.Operation == operation &&
		last.Status == CardStatusDeclined {
		return record.state(), nil
	}
	if !record.awaitsApproval() || record.Pending.Operation != operation {
		return CardState{}, cardBusy(record, "this change is not available")
	}
	record.Last = &CardOutcome{Operation: operation, Kind: record.Pending.Kind, Status: CardStatusDeclined}
	record.Pending = nil
	if err := s.save(record); err != nil {
		return CardState{}, err
	}
	s.notify()
	return record.state(), nil
}

// Reads reports whether id is the viewer's live card, or the one their browser
// is trying, its checked recipe declares data and the viewer allowed it.
func (s *CardStore) Reads(viewer Author, id, data string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	record, err := s.load(viewer)
	if err != nil || id == "" || data == "" {
		return false
	}
	may := func(version CardVersion) bool {
		return version.DraftID == id && version.Data == data && record.allows(version)
	}
	if record.Current != nil && may(*record.Current) {
		return true
	}
	return record.Pending != nil && record.Pending.Handle != "" && may(record.Pending.Target)
}
