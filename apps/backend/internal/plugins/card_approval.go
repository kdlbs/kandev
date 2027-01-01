package plugins

import (
	"context"
	"strings"
	"time"
)

// Consent for card data. A card may read the viewer's selected chat status by
// default. Any other data kind needs the author to allow it in their browser,
// once per card (draft), data kind and workspace; the journal is already per
// person and workspace. Until then no byte of such a version is served and no
// data of that kind is readable. Only the browser routes record consent.

const (
	// cardApprovalTTL is how long a change waits for the author's answer.
	cardApprovalTTL = 24 * time.Hour

	CardStatusDeclined = "declined"

	cardApprovalNote = "The person must click Allow on Home before this card goes live. " +
		"Tell them, and do not apply again while it is pending."
)

type cardApproval struct {
	DraftID         string `json:"id"`
	Data            string `json:"data"`
	Digest          string `json:"digest,omitempty"`
	OriginTaskID    string `json:"originTaskId,omitempty"`
	OriginSessionID string `json:"originSessionId,omitempty"`
}

// allows reports whether version may run and read its data.
func (r *cardRecord) allows(version CardVersion) bool {
	for _, ability := range strings.Fields(version.Data) {
		if !r.approvedVersion(version, ability) {
			return false
		}
	}
	return true
}

func (r *cardRecord) approvedVersion(version CardVersion, ability string) bool {
	for _, approval := range r.Approvals {
		if approval.DraftID != version.DraftID || !cardAbilitiesContain(approval.Data, ability) {
			continue
		}
		// Sending messages to an agent requires re-approval whenever the card code or target chat changes.
		if ability == cardDataChatSend && (approval.Digest != version.Digest ||
			approval.OriginTaskID != version.OriginTaskID ||
			approval.OriginSessionID != version.OriginSessionID) {
			continue
		}
		return true
	}
	return false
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
	if record.findPendingByOperation(operation) < 0 {
		return CardState{}, cardBusy(record, "this change is not available")
	}
	p := record.Pending
	if !record.awaitsApproval() {
		return record.state(), nil
	}
	if err := s.requireSolo(ctx); err != nil {
		return CardState{}, s.refuse(record, err)
	}
	for _, ability := range strings.Fields(p.Target.Data) {
		if !record.approvedVersion(p.Target, ability) {
			approval := cardApproval{DraftID: p.Target.DraftID, Data: ability}
			if ability == cardDataChatSend {
				approval.Digest = p.Target.Digest
				approval.OriginTaskID = p.Target.OriginTaskID
				approval.OriginSessionID = p.Target.OriginSessionID
			}
			record.Approvals = append(record.Approvals, approval)
		}
	}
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
	for _, entry := range record.entries {
		if entry.Pending == nil && entry.Last != nil && entry.Last.Operation == operation &&
			entry.Last.Status == CardStatusDeclined {
			return record.state(), nil
		}
	}
	if record.findPendingByOperation(operation) < 0 || !record.awaitsApproval() {
		return CardState{}, cardBusy(record, "this change is not available")
	}
	record.Last = &CardOutcome{
		Operation: operation, Kind: record.Pending.Kind, Status: CardStatusDeclined,
		ID: record.Pending.Target.DraftID, Title: record.Pending.Target.Title,
		ResultAt: cardResultAt(s.now()),
	}
	record.Pending = nil
	if err := s.save(record); err != nil {
		return CardState{}, err
	}
	s.notify()
	return record.state(), nil
}

// Reads reports whether id is one of the viewer's live cards, or the one their
// browser is trying, its checked recipe declares data and the viewer allowed it.
func (s *CardStore) Reads(viewer Author, id, data string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	record, err := s.load(viewer)
	if err != nil || id == "" || data == "" {
		return false
	}
	may := func(version CardVersion) bool {
		return version.DraftID == id && cardAbilitiesContain(version.Data, data) && record.allows(version)
	}
	for _, entry := range record.entries {
		if entry.Current != nil && may(*entry.Current) {
			return true
		}
		if entry.Pending != nil && entry.Pending.Handle != "" && may(entry.Pending.Target) {
			return true
		}
	}
	return false
}
