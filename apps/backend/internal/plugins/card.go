package plugins

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

// CardStore owns every chat card journal.
type CardStore struct {
	mu      sync.Mutex
	dir     string
	drafts  cardDrafts
	solo    SoloCheck
	changed func()
	now     func() time.Time
	// epoch changes on every start, so a restart abandons pending changes.
	epoch string
	// hooks injects save-step failures in tests; production stores keep it nil.
	hooks *cardStoreHooks
}

type cardDrafts interface {
	Candidate(author Author, id string, revision int64, digest string) (DraftCandidate, error)
}

// SoloCheck reports whether this install has exactly one human. accounts is
// more than one only when a second person has joined.
type SoloCheck func(ctx context.Context) (solo bool, joined bool, err error)

// CardApplyRequest asks to make one checked draft revision live.
type CardApplyRequest struct {
	RequestID     string
	ID            string
	Draft         int64
	Digest        string
	BaseSelection uint64
}

// CardRollbackRequest asks to undo the latest change or restore a removed card.
type CardRollbackRequest struct {
	RequestID     string
	ID            string
	BaseSelection uint64
}

// CardRemoveRequest asks to take one card off Home. Undo can bring it back once.
type CardRemoveRequest struct {
	RequestID     string
	ID            string
	BaseSelection uint64
}

// CardState is what the author and their agent can see.
type CardState struct {
	Revision uint64       `json:"revision"`
	Card     *CardVersion `json:"card,omitempty"`
	CanUndo  bool         `json:"canUndo"`
	// Pending is the change waiting for the author's browser.
	Pending *CardPendingState `json:"pending,omitempty"`
	Last    *CardOutcome      `json:"last,omitempty"`
}

// CardPendingState describes a change without its claim handle.
type CardPendingState struct {
	Operation string      `json:"operation"`
	Kind      string      `json:"kind"`
	Target    CardVersion `json:"target"`
	Claimed   bool        `json:"claimed"`
	// NeedsApproval means only the person can move this change on.
	NeedsApproval bool   `json:"needsApproval,omitempty"`
	Note          string `json:"note,omitempty"`
}

// CardClaim is returned to the one browser that takes a pending change.
type CardClaim struct {
	Operation string      `json:"operation"`
	Handle    string      `json:"handle"`
	Target    CardVersion `json:"target"`
}

var cardFailureReasons = map[string]bool{"load": true, "start": true, "render": true}

func (r *cardRecord) state() CardState {
	state := CardState{Revision: r.Revision, Card: r.Current, CanUndo: r.CanUndo, Last: r.Last}
	if p := r.Pending; p != nil {
		state.Pending = &CardPendingState{
			Operation: p.Operation, Kind: p.Kind, Target: p.Target, Claimed: p.Handle != "",
		}
		if r.awaitsApproval() {
			state.Pending.NeedsApproval, state.Pending.Note = true, cardApprovalNote
		}
	}
	return state
}

func cardBusy(r *cardRecord, reason string) error {
	return &DraftConflictError{Reason: reason, CurrentRevision: int64(r.Revision)}
}

func (s *CardStore) notify() {
	if s.changed != nil {
		s.changed()
	}
}

// requireSolo refuses activation once anyone else has joined, permanently.
func (s *CardStore) requireSolo(ctx context.Context) error {
	marker := filepath.Join(s.dir, cardSharedMarker)
	refused := authoringDenied("cards can only go live while you are the only person on this install")
	if _, err := os.Lstat(marker); !os.IsNotExist(err) {
		return refused
	}
	if s.solo == nil {
		return refused
	}
	solo, joined, err := s.solo(ctx)
	if joined {
		if ensureDraftDir(s.dir) == nil {
			_ = writeDraftFile(marker, []byte("a second person joined\n"))
		}
		return refused
	}
	if err != nil || !solo {
		return refused
	}
	return nil
}

// Apply records a pending change for a checked draft. It never changes what is
// live; the author's browser does that with Confirm.
func (s *CardStore) Apply(ctx context.Context, author Author, req CardApplyRequest) (CardState, error) {
	if err := validateDraftAuthor(author); err != nil {
		return CardState{}, err
	}
	if strings.TrimSpace(req.RequestID) == "" {
		return CardState{}, draftValidation("requestId is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	record, err := s.load(author)
	if err != nil {
		return CardState{}, err
	}
	hash := draftPayloadHash(CardKindApply, req.ID, strconv.FormatInt(req.Draft, 10), req.Digest,
		strconv.FormatUint(req.BaseSelection, 10))
	if done, err := record.replayed(req.RequestID, hash); done || err != nil {
		return record.state(), err
	}
	if err := s.requireSolo(ctx); err != nil {
		return CardState{}, err
	}
	if record.Revision != req.BaseSelection {
		return CardState{}, cardBusy(record, "the card has changed; list and retry")
	}
	candidate, err := s.drafts.Candidate(author, req.ID, req.Draft, req.Digest)
	if err != nil {
		return CardState{}, err
	}
	target := CardVersion{
		DraftID: candidate.ID, DraftRevision: candidate.Revision, Title: candidate.Title, Digest: candidate.Digest,
		Data: candidate.Data,
	}
	if err := s.queueApply(record, target); err != nil {
		return CardState{}, err
	}
	if err := s.pinModule(record.Owner, target.Digest, candidate.Module); err != nil {
		return CardState{}, err
	}
	if author.SessionID != "" {
		record.sequence++
		record.changed = record.sequence
		record.session = author.SessionID
	}
	record.remember(req.RequestID, hash)
	if err := s.save(record); err != nil {
		return CardState{}, err
	}
	s.notify()
	return record.state(), nil
}

// queueApply makes target the pending change. Repeating the change already
// waiting keeps its operation. A change still waiting for approval gives way to
// a newer one.
func (s *CardStore) queueApply(record *cardRecord, target CardVersion) error {
	if record.awaitsApproval() && record.Pending.Target != target {
		record.Pending = nil
	}
	switch {
	case record.Current != nil && *record.Current == target:
		return cardBusy(record, "this version is already live")
	case record.Pending != nil && (record.Pending.Kind != CardKindApply || record.Pending.Target != target):
		return cardBusy(record, "another change is waiting; wait for it to finish")
	case record.Pending == nil:
		record.Pending = s.newPending(CardKindApply, target, record.Revision)
		if record.awaitsApproval() {
			record.Pending.Expires = s.now().Add(cardApprovalTTL)
		}
		record.Last = &CardOutcome{Operation: record.Pending.Operation, Kind: CardKindApply, Status: CardStatusPending}
	}
	return nil
}

// pinModule keeps the checked bytes beside the card, independent of the draft.
func (s *CardStore) pinModule(owner draftOwner, digest string, module []byte) error {
	if ensureDraftDir(s.dir) != nil || ensureDraftDir(s.cardDir(owner)) != nil {
		return errCardStorage
	}
	if err := s.writeCardModule(owner, digest, module); err != nil {
		return err
	}
	return s.syncModuleDir(owner)
}

func (s *CardStore) newPending(kind string, target CardVersion, base uint64) *cardPending {
	return &cardPending{
		Operation: uuid.NewString(), Kind: kind, Target: target, Base: base,
		Epoch: s.epoch, Expires: s.now().Add(cardPendingTTL),
	}
}

// rollbackTarget reports whether the request names a live card or a removed
// card that Undo can bring back.
func rollbackTarget(record *cardRecord, id string) bool {
	if record.Current != nil {
		return id == "" || record.Current.DraftID == id
	}
	if record.Previous == nil || !record.CanUndo {
		return false
	}
	return id == "" || record.Previous.DraftID == id
}

// Rollback undoes the latest change once. A first card is removed at once;
// restoring a previous or removed version waits for the browser like an apply.
func (s *CardStore) Rollback(author Author, req CardRollbackRequest) (CardState, error) {
	if err := validateDraftAuthor(author); err != nil {
		return CardState{}, err
	}
	if strings.TrimSpace(req.RequestID) == "" {
		return CardState{}, draftValidation("requestId is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	record, err := s.load(author)
	if err != nil {
		return CardState{}, err
	}
	hash := draftPayloadHash(CardKindRollback, req.ID, strconv.FormatUint(req.BaseSelection, 10))
	if done, err := record.replayed(req.RequestID, hash); done || err != nil {
		return record.state(), err
	}
	if !rollbackTarget(record, req.ID) {
		return CardState{}, ErrDraftNotFound
	}
	if record.Revision != req.BaseSelection {
		return CardState{}, cardBusy(record, "the card has changed; list and retry")
	}
	if record.Pending != nil {
		return CardState{}, cardBusy(record, "another change is waiting; wait for it to finish")
	}
	if !record.CanUndo {
		return CardState{}, cardBusy(record, "there is nothing to undo")
	}
	if record.Previous == nil {
		record.Current, record.CanUndo = nil, false
		record.Revision++
		record.Last = &CardOutcome{Operation: uuid.NewString(), Kind: CardKindRollback, Status: CardStatusRemoved}
	} else {
		record.Pending = s.newPending(CardKindRollback, *record.Previous, record.Revision)
		record.Last = &CardOutcome{Operation: record.Pending.Operation, Kind: CardKindRollback, Status: CardStatusPending}
	}
	if author.SessionID != "" {
		record.sequence++
		record.changed = record.sequence
		record.session = author.SessionID
	}
	record.remember(req.RequestID, hash)
	if err := s.save(record); err != nil {
		return CardState{}, err
	}
	s.notify()
	return record.state(), nil
}

type cardRemoveTarget struct {
	live        bool
	dropApprove bool
	draftID     string
}

// cardRemoveTarget finds the live or waiting card that Remove names.
func findCardRemoveTarget(record *cardRecord, id string) (cardRemoveTarget, bool) {
	if record.Current != nil {
		if id != "" && record.Current.DraftID != id {
			return cardRemoveTarget{}, false
		}
		return cardRemoveTarget{live: true, draftID: record.Current.DraftID}, true
	}
	p := record.Pending
	if p == nil {
		return cardRemoveTarget{}, false
	}
	if p.Kind == CardKindApply {
		if id != "" && p.Target.DraftID != id {
			return cardRemoveTarget{}, false
		}
		return cardRemoveTarget{dropApprove: true, draftID: p.Target.DraftID}, true
	}
	if p.Kind == CardKindRollback && record.Previous != nil {
		if id != "" && record.Previous.DraftID != id && p.Target.DraftID != id {
			return cardRemoveTarget{}, false
		}
		return cardRemoveTarget{draftID: record.Previous.DraftID}, true
	}
	return cardRemoveTarget{}, false
}

func dropCardApprovals(approvals []cardApproval, draftID string) []cardApproval {
	if draftID == "" {
		return approvals
	}
	kept := approvals[:0]
	for _, approval := range approvals {
		if approval.DraftID != draftID {
			kept = append(kept, approval)
		}
	}
	return kept
}

// Remove takes a card off Home at once, including after a second person joins.
// A live card moves to Previous; a never-live card is deleted. Pending changes
// and browser claims for it are dropped.
func (s *CardStore) Remove(author Author, req CardRemoveRequest) (CardState, error) {
	if err := validateDraftAuthor(author); err != nil {
		return CardState{}, err
	}
	if strings.TrimSpace(req.RequestID) == "" {
		return CardState{}, draftValidation("requestId is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	record, err := s.load(author)
	if err != nil {
		return CardState{}, err
	}
	hash := draftPayloadHash(CardKindRemove, req.ID, strconv.FormatUint(req.BaseSelection, 10))
	if done, err := record.replayed(req.RequestID, hash); done || err != nil {
		return record.state(), err
	}
	target, ok := findCardRemoveTarget(record, req.ID)
	if !ok {
		return CardState{}, ErrDraftNotFound
	}
	if record.Revision != req.BaseSelection {
		return CardState{}, cardBusy(record, "the card has changed; list and retry")
	}
	if target.live {
		record.Previous, record.CanUndo = record.Current, true
	} else {
		record.CanUndo = record.Previous != nil
		if target.dropApprove {
			record.Approvals = dropCardApprovals(record.Approvals, target.draftID)
		}
	}
	record.Current, record.Pending = nil, nil
	record.Revision++
	record.Last = &CardOutcome{
		Operation: uuid.NewString(), Kind: CardKindRemove, Status: CardStatusRemoved,
	}
	if author.SessionID != "" {
		record.sequence++
		record.changed = record.sequence
		record.session = author.SessionID
	}
	record.remember(req.RequestID, hash)
	if err := s.save(record); err != nil {
		return CardState{}, err
	}
	s.notify()
	return record.state(), nil
}

// State returns the viewer's own card.
func (s *CardStore) State(viewer Author) (CardState, error) {
	if err := validateDraftAuthor(viewer); err != nil {
		return CardState{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	record, err := s.load(viewer)
	if err != nil {
		return CardState{}, err
	}
	return record.state(), nil
}
