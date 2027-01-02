//revive:disable:file-length-limit // Card state transitions, rollback, and persistence share one lock boundary.
package plugins

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

const (
	cardMaxLive          = 6
	cardMaxPages         = 20
	cardMaxRemoved       = 6
	cardMaxLeftovers     = 3
	cardLimitMessage     = "Home already has 6 cards, the most it can hold. Ask the person which one to remove, or change an existing card with its id."
	cardPageLimitMessage = "This workspace already has 20 cards and pages, the most it can hold. Ask the person which one to remove."
	cardChatChangeCard   = "card"
	cardChatChangeData   = "saved-data"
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
	// refreshReadErrors prevents repeated logs when one owner's refresh file is unreadable.
	refreshReadErrors map[string]struct{}
	sendDeps          CardSendDeps
	sendInFlight      map[string]struct{}
	lastSentAt        map[string]time.Time
	runtimeErrorTimes map[string][]time.Time
}

type cardDrafts interface {
	Candidate(author Author, id string, revision int64, digest string) (DraftCandidate, error)
}

// SoloCheck reports whether this install has exactly one human. accounts is
// more than one only when a second person has joined.
type SoloCheck func(ctx context.Context) (solo bool, joined bool, err error)

// CardRollbackRequest asks to undo the latest change or restore a removed card.
type CardRollbackRequest struct {
	RequestID                  string
	ID                         string
	BaseSelection              uint64
	RequireRemovalConfirmation bool
	RemoveFirst                bool
}

// CardUndoWouldRemoveError reports that agent-initiated Undo would remove the
// first live card. The MCP handler can ask the author to confirm via Remove.
type CardUndoWouldRemoveError struct {
	Title string
}

func (e *CardUndoWouldRemoveError) Error() string {
	return "undo would remove the first Home card"
}

// CardRemoveRequest asks to take one card off Home. Undo can bring it back.
type CardRemoveRequest struct {
	RequestID     string
	ID            string
	BaseSelection uint64
}

// CardPageRequest asks to give one card its own page, or remove its page.
type CardPageRequest struct {
	RequestID     string
	ID            string
	BaseSelection uint64
	Page          bool
}

// CardView is one card entry in the viewer's state.
type CardView struct {
	ID             string                     `json:"id"`
	Title          string                     `json:"title,omitempty"`
	Revision       uint64                     `json:"revision"`
	Card           *CardVersion               `json:"card,omitempty"`
	CanUndo        bool                       `json:"canUndo"`
	Pending        *CardPendingState          `json:"pending,omitempty"`
	Last           *CardOutcome               `json:"last,omitempty"`
	Removed        bool                       `json:"removed,omitempty"`
	Page           bool                       `json:"page,omitempty"`
	HomeHidden     bool                       `json:"homeHidden,omitempty"`
	Session        string                     `json:"session,omitempty"`
	Changed        uint64                     `json:"changed,omitempty"`
	Saved          map[string]json.RawMessage `json:"saved,omitempty"`
	SavedRevisions map[string]uint64          `json:"savedRevisions,omitempty"`
	Refresh        *CardRefreshView           `json:"refresh,omitempty"`
	// RuntimeErrors are sanitized browser errors for the current live digest, shown only to the agent list(id).
	RuntimeErrors []CardRuntimeError `json:"-"`
}

// CardRefreshView is the safe browser view of a saved-data schedule.
type CardRefreshView struct {
	EveryMinutes int        `json:"everyMinutes,omitempty"`
	DailyAt      string     `json:"dailyAt,omitempty"`
	Timezone     string     `json:"timezone,omitempty"`
	NextAt       time.Time  `json:"nextAt"`
	UpdatedAt    *time.Time `json:"updatedAt,omitempty"`
	Running      bool       `json:"running"`
	Paused       bool       `json:"paused"`
	PauseReason  string     `json:"pauseReason,omitempty"`
	Error        string     `json:"error,omitempty"`
}

// CardState is what the author and their agent can see. Top-level fields keep
// the single-card compatibility view; Cards is the ordered list.
type CardState struct {
	Revision uint64       `json:"revision"`
	Card     *CardVersion `json:"card,omitempty"`
	CanUndo  bool         `json:"canUndo"`
	// Pending is the change waiting for the author's browser.
	Pending *CardPendingState `json:"pending,omitempty"`
	Last    *CardOutcome      `json:"last,omitempty"`
	Cards   []CardView        `json:"cards"`
	// Leftovers are never-live outcomes (declined, failed, expired or removed) shown only to the agent list.
	Leftovers []CardView `json:"-"`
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

func entryID(entry cardEntry) string {
	if entry.Current != nil {
		return entry.Current.DraftID
	}
	if entry.ID != "" {
		return entry.ID
	}
	if entry.Previous != nil {
		return entry.Previous.DraftID
	}
	if entry.Pending != nil {
		return entry.Pending.Target.DraftID
	}
	return ""
}

func entryRemoved(entry cardEntry) bool {
	return entry.Current == nil && entry.Previous != nil && entry.CanUndo
}

func entryRemovedTombstone(entry cardEntry) bool {
	return entryEmpty(entry) && entry.Last != nil && entry.Last.Status == CardStatusRemoved
}

func entryListable(entry cardEntry) bool {
	return entry.Current != nil || entry.Previous != nil || entry.Pending != nil
}

func entryEmpty(entry cardEntry) bool {
	return entry.Current == nil && entry.Previous == nil && entry.Pending == nil
}

func entryLeftover(entry cardEntry) bool {
	if !entryEmpty(entry) || entry.ID == "" {
		return false
	}
	return leftoverStatus(entry.Last) || entryRemovedTombstone(entry)
}

func leftoverStatus(last *CardOutcome) bool {
	if last == nil {
		return false
	}
	switch last.Status {
	case CardStatusDeclined, CardStatusFailed, CardStatusExpired:
		return true
	default:
		return false
	}
}

func liveOrWaiting(entry cardEntry) bool {
	return entry.Current != nil || (entry.Pending != nil && entry.Pending.Kind == CardKindApply)
}

func homeLiveOrWaiting(entry cardEntry) bool {
	return liveOrWaiting(entry) && (!entry.HomeHidden || !entry.Page)
}

func countLiveOrWaiting(entries []cardEntry) int {
	count := 0
	for _, entry := range entries {
		if liveOrWaiting(entry) {
			count++
		}
	}
	return count
}

func countHomeLiveOrWaiting(entries []cardEntry) int {
	count := 0
	for _, entry := range entries {
		if homeLiveOrWaiting(entry) {
			count++
		}
	}
	return count
}

func entryTitle(entry cardEntry) string {
	if entry.Current != nil {
		return entry.Current.Title
	}
	if entry.Previous != nil {
		return entry.Previous.Title
	}
	if entry.Pending != nil {
		return entry.Pending.Target.Title
	}
	if entry.Last != nil {
		return entry.Last.Title
	}
	return ""
}

func (r *cardRecord) entryView(entry cardEntry) CardView {
	view := CardView{
		ID: entryID(entry), Title: entryTitle(entry), Revision: entry.Revision, Card: entry.Current,
		CanUndo: entry.CanUndo, Last: entry.Last, Removed: entryRemoved(entry) || entryRemovedTombstone(entry),
		Page: entry.Page, HomeHidden: entry.HomeHidden && entry.Page, Session: entry.Session, Changed: entry.Changed, Saved: cloneCardSaved(entry.Saved),
		SavedRevisions: cloneSavedRevisions(entry.SavedRevisions),
	}
	if schedule, ok := r.refreshes[view.ID]; ok {
		view.Refresh = cardRefreshView(schedule)
	}
	if entry.Current != nil && len(entry.RuntimeErrors) > 0 {
		for _, runtimeErr := range entry.RuntimeErrors {
			if runtimeErr.Digest == entry.Current.Digest {
				view.RuntimeErrors = append(view.RuntimeErrors, runtimeErr)
			}
		}
	}
	if p := entry.Pending; p != nil {
		pending := &CardPendingState{
			Operation: p.Operation, Kind: p.Kind, Target: p.Target, Claimed: p.Handle != "",
		}
		if !r.allows(p.Target) {
			pending.NeedsApproval, pending.Note = true, cardApprovalNote
		}
		view.Pending = pending
	}
	view.Last = cardOutcomeView(view.Last)
	return view
}

func cardOutcomeView(outcome *CardOutcome) *CardOutcome {
	if outcome == nil {
		return nil
	}
	view := *outcome
	view.ID, view.Title = "", ""
	view.ResultAt = nil
	return &view
}

func (r *cardRecord) state() CardState {
	r.ensureEntries()
	r.flushSelected()
	enforceLeftoverLimit(r)
	state := CardState{Cards: []CardView{}}
	for _, entry := range r.entries {
		if entryListable(entry) {
			state.Cards = append(state.Cards, r.entryView(entry))
		} else if entryLeftover(entry) {
			state.Leftovers = append(state.Leftovers, r.entryView(entry))
		}
	}
	top := r.topEntryIndex()
	if top >= 0 {
		view := r.entryView(r.entries[top])
		state.Revision, state.Card, state.CanUndo = view.Revision, view.Card, view.CanUndo
		state.Pending, state.Last = view.Pending, view.Last
	}
	return state
}

func cardBusy(r *cardRecord, reason string) error {
	return &DraftConflictError{Reason: reason, CurrentRevision: int64(r.Revision)}
}

func cardBusyEntry(entry cardEntry, reason string) error {
	return &DraftConflictError{Reason: reason, CurrentRevision: int64(entry.Revision)}
}

func cardLimitError() error {
	return &DraftConflictError{Reason: cardLimitMessage}
}

func cardPageLimitError() error {
	return &DraftConflictError{Reason: cardPageLimitMessage}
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

func (r *cardRecord) findEntryByID(id string) int {
	if id == "" {
		return -1
	}
	for i, entry := range r.entries {
		if entryID(entry) == id {
			return i
		}
		if entry.Current != nil && entry.Current.DraftID == id {
			return i
		}
		if entry.Current == nil && entry.Previous != nil && entry.Previous.DraftID == id {
			return i
		}
	}
	return -1
}

func findEntryByOperation(record *cardRecord, operation string) int {
	if operation == "" {
		return -1
	}
	for i, entry := range record.entries {
		if entry.Pending != nil && entry.Pending.Operation == operation {
			return i
		}
	}
	return -1
}

func (r *cardRecord) dropEntry(i int) {
	if i < 0 || i >= len(r.entries) {
		return
	}
	r.entries = append(r.entries[:i], r.entries[i+1:]...)
	if r.selected == i {
		r.selected = -1
	} else if r.selected > i {
		r.selected--
	}
}

func dropEntryApprovals(r *cardRecord, entry cardEntry) {
	ids := map[string]bool{}
	if entry.Current != nil {
		ids[entry.Current.DraftID] = true
	}
	if entry.Previous != nil {
		ids[entry.Previous.DraftID] = true
	}
	for i := range entry.History {
		ids[entry.History[i].DraftID] = true
	}
	if entry.Pending != nil {
		ids[entry.Pending.Target.DraftID] = true
	}
	if entry.ID != "" {
		ids[entry.ID] = true
	}
	if entry.Last != nil && entry.Last.ID != "" {
		ids[entry.Last.ID] = true
	}
	for id := range ids {
		r.Approvals = dropCardApprovals(r.Approvals, id)
	}
}

func pruneCardApprovals(r *cardRecord) {
	ids := map[string]bool{}
	for _, entry := range r.entries {
		if entry.Current != nil {
			ids[entry.Current.DraftID] = true
		}
		if entry.Previous != nil {
			ids[entry.Previous.DraftID] = true
		}
		for i := range entry.History {
			ids[entry.History[i].DraftID] = true
		}
		if entry.Pending != nil {
			ids[entry.Pending.Target.DraftID] = true
		}
		if entryEmpty(entry) && entry.ID != "" {
			ids[entry.ID] = true
		}
	}
	if len(r.Approvals) == 0 {
		return
	}
	kept := r.Approvals[:0]
	for _, approval := range r.Approvals {
		if ids[approval.DraftID] {
			kept = append(kept, approval)
		}
	}
	r.Approvals = kept
}

func enforceRemovedLimit(r *cardRecord) {
	for {
		count, oldest := 0, -1
		for i, entry := range r.entries {
			if entryRemoved(entry) {
				count++
				if oldest < 0 {
					oldest = i
				}
			}
		}
		if count <= cardMaxRemoved || oldest < 0 {
			return
		}
		dropEntryApprovals(r, r.entries[oldest])
		r.dropEntry(oldest)
	}
}

func enforceLeftoverLimit(r *cardRecord) {
	for {
		count, oldest := 0, -1
		var oldestAt time.Time
		for i, entry := range r.entries {
			if entryLeftover(entry) {
				count++
				resultAt := time.Time{}
				if entry.Last != nil && entry.Last.ResultAt != nil {
					resultAt = *entry.Last.ResultAt
				}
				if oldest < 0 || resultAt.Before(oldestAt) {
					oldest = i
					oldestAt = resultAt
				}
			}
		}
		if count <= cardMaxLeftovers || oldest < 0 {
			return
		}
		dropEntryApprovals(r, r.entries[oldest])
		r.dropEntry(oldest)
	}
}

func dropEmptyIfMultiple(r *cardRecord) {
	if len(r.entries) <= 1 || r.selected < 0 || r.selected >= len(r.entries) {
		return
	}
	entry := r.entries[r.selected]
	if entry.Current != nil || entry.Previous != nil || entry.Pending != nil {
		return
	}
	r.dropEntry(r.selected)
}

// Apply records a pending change for a checked draft. It never changes what is
// live; the author's browser does that with Confirm.
//
//nolint:cyclop,funlen // Applies one validated pending change under the card store lock with replay checks.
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
		strconv.FormatUint(req.BaseSelection, 10), strconv.FormatBool(req.AutoApply))
	if done, err := record.replayed(req.RequestID, hash); done || err != nil {
		return record.state(), err
	}
	if err := s.requireSolo(ctx); err != nil {
		return CardState{}, err
	}
	idx, reuseDifferentCard, appendEntry, err := cardApplySelection(record, req)
	if err != nil {
		return CardState{}, err
	}
	candidate, err := s.drafts.Candidate(author, req.ID, req.Draft, req.Digest)
	if err != nil {
		return CardState{}, err
	}
	if candidate.AutoApply && !req.AutoApply {
		if idx >= 0 && record.entries[idx].Last != nil &&
			record.entries[idx].Last.ID == req.ID && record.entries[idx].Last.Status == CardStatusDeclined {
			return CardState{}, draftValidation("The user chose Not now.")
		}
		return record.state(), nil
	}
	if req.AutoApply && !candidate.AutoApply {
		return CardState{}, draftValidation("draftOnly checks must be applied explicitly")
	}
	if appendEntry {
		record.entries = append(record.entries, cardEntry{ID: req.ID})
		idx = len(record.entries) - 1
	}
	if reuseDifferentCard {
		record.entries[idx].ID = req.ID
		record.entries[idx].History = nil
		record.entries[idx].Saved = nil
		record.entries[idx].SavedRevisions = nil
		record.entries[idx].DataUndo = nil
		record.entries[idx].DataReceipts = nil
		record.entries[idx].LastChatChange = ""
		record.entries[idx].RuntimeErrors = nil
	}
	record.selectEntry(idx)
	target := CardVersion{
		DraftID: candidate.ID, DraftRevision: candidate.Revision, Title: candidate.Title, Digest: candidate.Digest,
		OriginTaskID: author.TaskID, OriginSessionID: author.SessionID,
		Data: candidate.Data, Source: candidate.Source,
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
		record.LastChatChange = cardChatChangeCard
	} else if record.LastChatChange == cardChatChangeData {
		record.LastChatChange = ""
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

func rollbackTargetEntry(entry cardEntry, id string) bool {
	if entry.Current != nil {
		return id == "" || entry.Current.DraftID == id
	}
	if entry.Previous == nil || !entry.CanUndo {
		return false
	}
	return id == "" || entry.Previous.DraftID == id
}

func (r *cardRecord) findRollbackEntry(id string) int {
	for i, entry := range r.entries {
		if rollbackTargetEntry(entry, id) {
			return i
		}
	}
	return -1
}

// Rollback steps back one version through up to 5 previous versions.
// Agent-initiated rollback can ask for confirmation before removing the first
// card; browser Undo keeps its existing immediate removal behavior.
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
	if req.RequireRemovalConfirmation {
		hash = draftPayloadHash(CardKindRollback, req.ID, strconv.FormatUint(req.BaseSelection, 10), "confirm-removal")
	} else if req.RemoveFirst {
		hash = draftPayloadHash(CardKindRollback, req.ID, strconv.FormatUint(req.BaseSelection, 10), "remove-first")
	}
	if done, err := record.replayed(req.RequestID, hash); done || err != nil {
		return record.state(), err
	}
	idx, entry, err := record.rollbackTarget(req)
	if err != nil {
		return CardState{}, err
	}
	record.selectEntry(idx)
	if record.prefersDataUndo(author.SessionID) {
		return CardState{}, &CardDataUndoPreferredError{
			ID: entryID(entry), Selection: entry.Revision, Changed: entry.Changed, Digest: currentCardDigest(entry),
		}
	}
	if err := s.applyCardRollback(record, author, req, entry); err != nil {
		return CardState{}, err
	}
	record.remember(req.RequestID, hash)
	if err := s.save(record); err != nil {
		return CardState{}, err
	}
	s.notify()
	return record.state(), nil
}

//nolint:cyclop // Rollback enforces page-undo, live-limit, and selection invariants together.
func (s *CardStore) applyCardRollback(record *cardRecord, author Author, req CardRollbackRequest, entry cardEntry) error {
	if record.PageUndo != nil {
		record.Page, record.CanUndo = record.PageUndo.Page, record.PageUndo.CanUndo
		record.PageUndo = nil
		record.Revision++
		if author.SessionID != "" {
			record.sequence++
			record.changed = record.sequence
			record.session = author.SessionID
			record.LastChatChange = cardChatChangeCard
			record.DataUndo = nil
		}
		return nil
	}
	if req.RequireRemovalConfirmation && record.Previous == nil {
		return &CardUndoWouldRemoveError{Title: entryTitle(entry)}
	}
	if entry.Current == nil && entry.Previous != nil {
		if countLiveOrWaiting(record.entries) >= cardMaxPages {
			return cardPageLimitError()
		}
		if (!entry.HomeHidden || !entry.Page) && countHomeLiveOrWaiting(record.entries) >= cardMaxLive {
			return cardLimitError()
		}
	}
	if record.Previous == nil {
		if req.RemoveFirst && record.Current != nil {
			title := entryTitle(entry)
			id := entryID(entry)
			record.History = pushCardHistory(record.Previous, record.History, *record.Current)
			syncCardPrevious(&record.Previous, record.History)
			record.Current, record.Pending = nil, nil
			record.CanUndo = true
			record.DataUndo = nil
			record.RuntimeErrors = nil
			record.Revision++
			record.Last = &CardOutcome{
				Operation: uuid.NewString(), Kind: CardKindRemove, Status: CardStatusRemoved,
				ID: id, Title: title,
			}
			record.flushSelected()
			enforceRemovedLimit(record)
		} else {
			record.Approvals = dropCardApprovals(record.Approvals, entryID(entry))
			record.Current, record.CanUndo = nil, false
			record.DataUndo = nil
			record.Revision++
			record.Last = &CardOutcome{
				Operation: uuid.NewString(), Kind: CardKindRollback, Status: CardStatusRemoved,
				ID: entryID(entry), Title: entryTitle(entry),
			}
			record.flushSelected()
			dropEmptyIfMultiple(record)
		}
	} else {
		record.Pending = s.newPending(CardKindRollback, *record.Previous, record.Revision)
		record.Last = &CardOutcome{Operation: record.Pending.Operation, Kind: CardKindRollback, Status: CardStatusPending}
	}
	if author.SessionID != "" {
		record.sequence++
		record.changed = record.sequence
		record.session = author.SessionID
		record.LastChatChange = cardChatChangeCard
		record.DataUndo = nil
	} else if req.RemoveFirst && record.LastChatChange == cardChatChangeData {
		record.LastChatChange = ""
	}
	return nil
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

func (r *cardRecord) findRemoveEntry(id string) int {
	for i, entry := range r.entries {
		if id != "" && entryID(entry) != id {
			continue
		}
		if entry.Current != nil || entry.Pending != nil {
			return i
		}
	}
	return -1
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
	target, err := record.removeTarget(req)
	if err != nil {
		return CardState{}, err
	}
	title := entryTitle(entryFromRecord(record))
	record.PageUndo = nil
	if target.live {
		record.History = pushCardHistory(record.Previous, record.History, *record.Current)
		syncCardPrevious(&record.Previous, record.History)
		record.CanUndo = true
	} else {
		record.History = cardHistoryOf(record.Previous, record.History)
		syncCardPrevious(&record.Previous, record.History)
		record.CanUndo = record.Previous != nil
		if target.dropApprove {
			record.Approvals = dropCardApprovals(record.Approvals, target.draftID)
		}
	}
	record.Current, record.Pending = nil, nil
	record.DataUndo = nil
	record.RuntimeErrors = nil
	record.Revision++
	record.Last = &CardOutcome{
		Operation: uuid.NewString(), Kind: CardKindRemove, Status: CardStatusRemoved,
		ID: target.draftID, Title: title,
	}
	if author.SessionID != "" {
		record.sequence++
		record.changed = record.sequence
		record.session = author.SessionID
		record.LastChatChange = cardChatChangeCard
		record.DataUndo = nil
	} else if record.LastChatChange == cardChatChangeData {
		record.LastChatChange = ""
	}
	record.flushSelected()
	enforceRemovedLimit(record)
	record.remember(req.RequestID, hash)
	if err := s.save(record); err != nil {
		return CardState{}, err
	}
	s.notify()
	return record.state(), nil
}

// State returns the viewer's own cards.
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
