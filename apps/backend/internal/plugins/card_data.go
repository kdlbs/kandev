package plugins

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"regexp"
	"strconv"
	"strings"
)

const (
	cardSavedMaxKeys          = 32
	cardSavedMaxBytes         = 256 << 10
	cardSavedDataBodyLimit    = cardSavedMaxBytes + (4 << 10)
	cardSavedKeyPatternString = "^[A-Za-z0-9._-]{1,64}$"
	// Retain a lost-reply receipt through a full run of 32 later saved writes.
	cardSavedReceiptLimit = 64
)

var cardSavedKeyPattern = regexp.MustCompile(cardSavedKeyPatternString)

// CardDataRequest stores one JSON value on a live Home card.
type CardDataRequest struct {
	ID           string
	Key          string
	Value        json.RawMessage
	BaseRevision uint64
	Selection    uint64
	Changed      uint64
	Digest       string
	RequestID    string
}

// CardDataValue pairs a saved JSON value with its per-key revision.
type CardDataValue struct {
	Value    json.RawMessage `json:"value"`
	Revision uint64          `json:"revision"`
}

// CardDataResult is the live card source and saved values visible to its author.
type CardDataResult struct {
	ID        string                   `json:"id"`
	Title     string                   `json:"title"`
	Values    map[string]CardDataValue `json:"values"`
	Source    string                   `json:"source"`
	Selection uint64                   `json:"selection"`
	Changed   uint64                   `json:"changed"`
	Digest    string                   `json:"digest"`
}

// CardDataChange carries one value and the revision on which it is based.
type CardDataChange struct {
	Key      string
	Revision uint64
	Value    json.RawMessage
}

// CardDataChangeRequest applies a chat batch or its one-level inverse.
type CardDataChangeRequest struct {
	ID            string
	Changes       []CardDataChange
	Undo          bool
	ScopeProvided bool
	Selection     uint64
	Changed       uint64
	Digest        string
}

type cardDataPrevious struct {
	Exists bool            `json:"exists,omitempty"`
	Value  json.RawMessage `json:"value,omitempty"`
}

type cardDataUndo struct {
	Previous   map[string]cardDataPrevious `json:"previous"`
	Produced   map[string]uint64           `json:"produced"`
	Digest     string                      `json:"digest"`
	Session    string                      `json:"session,omitempty"`
	Selection  uint64                      `json:"selection,omitempty"`
	Changed    uint64                      `json:"changed,omitempty"`
	ScopeKnown bool                        `json:"scopeKnown,omitempty"`
}

type cardDataReceipt struct {
	Hash     string `json:"hash"`
	Key      string `json:"key"`
	Revision uint64 `json:"revision"`
	Sequence uint64 `json:"sequence"`
}

// prefersDataUndo points a chat's "undo that" at its data change. The Undo button
// on a card has no chat and always undoes the card change.
func (r *cardRecord) prefersDataUndo(sessionID string) bool {
	return sessionID != "" && r.LastChatChange == cardChatChangeData
}

// CardDataConflictError reports current values when an all-or-nothing write is stale.
type CardDataConflictError struct {
	Values    map[string]CardDataValue `json:"values"`
	Selection uint64                   `json:"selection"`
	Changed   uint64                   `json:"changed"`
	Digest    string                   `json:"digest"`
	Message   string                   `json:"message"`
}

func (e *CardDataConflictError) Error() string { return e.Message }
func (e *CardDataConflictError) Unwrap() error { return ErrDraftConflict }

// CardDataUndoPreferredError directs card rollback to the data undo operation.
type CardDataUndoPreferredError struct {
	ID        string
	Selection uint64
	Changed   uint64
	Digest    string
}

func (*CardDataUndoPreferredError) Error() string {
	return "use change_home_card_data_kandev with undo:true"
}

func cloneCardSaved(saved map[string]json.RawMessage) map[string]json.RawMessage {
	copy := make(map[string]json.RawMessage, len(saved))
	for key, value := range saved {
		copy[key] = append(json.RawMessage(nil), value...)
	}
	return copy
}

func cloneSavedRevisions(revisions map[string]uint64) map[string]uint64 {
	if len(revisions) == 0 {
		return nil
	}
	copy := make(map[string]uint64, len(revisions))
	for key, revision := range revisions {
		copy[key] = revision
	}
	return copy
}

func cloneCardDataReceipts(receipts map[string]cardDataReceipt) map[string]cardDataReceipt {
	if len(receipts) == 0 {
		return nil
	}
	copy := make(map[string]cardDataReceipt, len(receipts))
	for requestID, receipt := range receipts {
		copy[requestID] = receipt
	}
	return copy
}

func cloneCardDataUndo(undo *cardDataUndo) *cardDataUndo {
	if undo == nil {
		return nil
	}
	copy := &cardDataUndo{
		Digest: undo.Digest, Session: undo.Session, Selection: undo.Selection, Changed: undo.Changed,
		ScopeKnown: undo.ScopeKnown, Previous: make(map[string]cardDataPrevious, len(undo.Previous)),
		Produced: cloneSavedRevisions(undo.Produced),
	}
	for key, previous := range undo.Previous {
		previous.Value = append(json.RawMessage(nil), previous.Value...)
		copy.Previous[key] = previous
	}
	return copy
}

func valueJSONType(value json.RawMessage) byte {
	trimmed := bytes.TrimSpace(value)
	if len(trimmed) == 0 {
		return 0
	}
	switch trimmed[0] {
	case '[':
		return '['
	case '{':
		return '{'
	case '"':
		return 's'
	case 't', 'f':
		return 'b'
	case 'n':
		return 'z'
	default:
		return 'n'
	}
}

func cardDataValues(record *cardRecord, keys []string) map[string]CardDataValue {
	values := make(map[string]CardDataValue, len(keys))
	for _, key := range keys {
		values[key] = CardDataValue{Value: append(json.RawMessage(nil), record.Saved[key]...), Revision: record.SavedRevisions[key]}
	}
	return values
}

func cardDataValuesForEntry(entry cardEntry, keys []string) map[string]CardDataValue {
	values := make(map[string]CardDataValue, len(keys))
	for _, key := range keys {
		value := append(json.RawMessage(nil), entry.Saved[key]...)
		if len(value) == 0 {
			value = json.RawMessage("null")
		}
		values[key] = CardDataValue{Value: value, Revision: entry.SavedRevisions[key]}
	}
	return values
}

func changedCardDataKeys(req CardDataChangeRequest) []string {
	keys := make([]string, 0, len(req.Changes))
	for _, change := range req.Changes {
		keys = append(keys, change.Key)
	}
	return keys
}

// ReadData returns the live version's source and values for one card.
//
//nolint:cyclop // ReadData enforces author, session, live-entry, and source resolution checks together.
func (s *CardStore) ReadData(viewer Author, id string) (CardDataResult, error) {
	if err := validateDraftAuthor(viewer); err != nil {
		return CardDataResult{}, err
	}
	if viewer.SessionID == "" {
		return CardDataResult{}, authoringDenied("saved data reads require a bound chat")
	}
	if id == "" {
		return CardDataResult{}, draftValidation("card id is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	record, err := s.load(viewer)
	if err != nil {
		return CardDataResult{}, err
	}
	idx := record.findEntryByID(id)
	if idx < 0 {
		return CardDataResult{}, ErrDraftNotFound
	}
	entry := record.entries[idx]
	if entry.Current == nil || entry.Current.DraftID != id {
		return CardDataResult{}, ErrDraftNotFound
	}
	values := make(map[string]CardDataValue, len(entry.Saved))
	for key, value := range entry.Saved {
		values[key] = CardDataValue{Value: append(json.RawMessage(nil), value...), Revision: entry.SavedRevisions[key]}
	}
	for key, revision := range entry.SavedRevisions {
		if _, present := values[key]; !present {
			values[key] = CardDataValue{Value: json.RawMessage("null"), Revision: revision}
		}
	}
	source := entry.Current.Source
	if source == "" { //nolint:nestif // Falls back from draft source to verified module bytes while preserving draft error.
		var sourceErr error
		if drafts, ok := s.drafts.(interface {
			Source(Author, string, int64) (string, error)
		}); ok {
			source, sourceErr = drafts.Source(viewer, id, entry.Current.DraftRevision)
			if sourceErr != nil && !errors.Is(sourceErr, ErrDraftNotFound) {
				return CardDataResult{}, sourceErr
			}
		}
		if source == "" {
			module, moduleErr := s.verifiedModule(cardOwnerOf(viewer), entry.Current.Digest)
			if moduleErr != nil {
				if sourceErr != nil {
					return CardDataResult{}, sourceErr
				}
				return CardDataResult{}, moduleErr
			}
			source = string(module)
		}
	}
	return cardDataResult(id, entry, values, source), nil
}

// ChangeData applies an atomic chat edit or its one-level inverse.
//
//nolint:cyclop // ChangeData validates scope, applies atomic edits or undo, and persists in one lock.
func (s *CardStore) ChangeData(author Author, req CardDataChangeRequest) (CardDataResult, error) {
	if err := validateDraftAuthor(author); err != nil {
		return CardDataResult{}, err
	}
	if author.SessionID == "" {
		return CardDataResult{}, authoringDenied("saved data changes require a bound chat")
	}
	if req.ID == "" {
		return CardDataResult{}, draftValidation("card id is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	record, err := s.load(author)
	if err != nil {
		return CardDataResult{}, err
	}
	idx := record.findEntryByID(req.ID)
	if idx < 0 {
		return CardDataResult{}, ErrDraftNotFound
	}
	entry := record.entries[idx]
	if entry.Current == nil || entry.Current.DraftID != req.ID {
		return CardDataResult{}, ErrDraftNotFound
	}
	if !req.Undo || req.ScopeProvided {
		if conflict := cardDataScopeConflict(entry, req.Selection, req.Changed, req.Digest); conflict != nil {
			conflict.Values = cardDataValuesForEntry(entry, changedCardDataKeys(req))
			return CardDataResult{}, conflict
		}
	}
	record.selectEntry(idx)
	if record.Saved == nil {
		record.Saved = make(map[string]json.RawMessage)
	}
	if record.SavedRevisions == nil {
		record.SavedRevisions = make(map[string]uint64)
	}
	changedKeys, err := updateCardData(record, req, author.SessionID)
	if err != nil {
		return CardDataResult{}, err
	}
	if author.SessionID != "" {
		record.session = author.SessionID
		record.LastChatChange = cardChatChangeData
		if !req.Undo && record.DataUndo != nil {
			record.DataUndo.Session = author.SessionID
		}
	}
	if err := s.save(record); err != nil {
		return CardDataResult{}, err
	}
	if err := s.markRefreshUpdated(record, req.ID, s.now()); err != nil {
		slog.Error("card data saved but refresh update marker could not be saved", "card_id", req.ID, "error", err)
	}
	s.notify()
	return cardDataResult(req.ID, *selectedCardEntry(record), cardDataValues(record, changedKeys), record.Current.Source), nil
}

func cardDataResult(id string, entry cardEntry, values map[string]CardDataValue, source string) CardDataResult {
	result := CardDataResult{ID: id, Values: values, Source: source, Selection: entry.Revision, Changed: entry.Changed}
	if entry.Current != nil {
		result.Title = entry.Current.Title
		result.Digest = entry.Current.Digest
	}
	return result
}

func cardDataScopeConflict(entry cardEntry, selection, changed uint64, digest string) *CardDataConflictError {
	if entry.Current == nil || entry.Pending != nil || entry.Revision != selection || entry.Changed != changed || digest == "" || entry.Current.Digest != digest {
		message := "the live card changed; read again and redo the change"
		if entry.Pending != nil {
			message = "a card change is waiting; read again after it finishes"
		}
		return &CardDataConflictError{
			Values: map[string]CardDataValue{}, Selection: entry.Revision, Changed: entry.Changed,
			Digest: currentCardDigest(entry), Message: message,
		}
	}
	return nil
}

func currentCardDigest(entry cardEntry) string {
	if entry.Current == nil {
		return ""
	}
	return entry.Current.Digest
}

func updateCardData(record *cardRecord, req CardDataChangeRequest, sessionID string) ([]string, error) {
	if req.Undo {
		return undoCardData(record, sessionID, req.ScopeProvided)
	}
	return applyCardDataChanges(record, req.Changes)
}

//nolint:cyclop // Undo verifies digest, scope, selection, and key conflicts before restoring values.
func undoCardData(record *cardRecord, sessionID string, scopeProvided bool) ([]string, error) {
	undo := record.DataUndo
	if undo == nil || record.Current == nil || undo.Digest != record.Current.Digest {
		return nil, &DraftConflictError{Reason: "there is no current Home card data change to undo", CurrentRevision: int64(record.Revision)}
	}
	if undo.ScopeKnown && !scopeProvided {
		if undo.Selection != record.Revision || undo.Changed != record.changed {
			return nil, &DraftConflictError{Reason: "the card changed after the saved data change; read again before undo", CurrentRevision: int64(record.Revision)}
		}
	} else if !scopeProvided {
		return nil, &DraftConflictError{Reason: "read the card data before undoing this older saved change", CurrentRevision: int64(record.Revision)}
	}
	if undo.Session == "" || undo.Session != sessionID {
		return nil, &DraftConflictError{Reason: "the latest saved data change belongs to another chat; read the card data again", CurrentRevision: int64(record.Revision)}
	}
	keys := make([]string, 0, len(undo.Produced))
	conflicts := make([]string, 0)
	for key, revision := range undo.Produced {
		keys = append(keys, key)
		if record.SavedRevisions[key] != revision {
			conflicts = append(conflicts, key)
		}
	}
	if len(conflicts) > 0 {
		return nil, cardDataConflict(record, conflicts, "saved data changed for "+joinCardDataKeys(conflicts)+"; read again and redo the undo")
	}
	for _, key := range keys {
		previous := undo.Previous[key]
		if previous.Exists {
			record.Saved[key] = append(json.RawMessage(nil), previous.Value...)
		} else {
			delete(record.Saved, key)
		}
		record.SavedRevisions[key]++
	}
	if err := validateCardSaved(record.Saved); err != nil {
		return nil, err
	}
	record.DataUndo = nil
	return keys, nil
}

func applyCardDataChanges(record *cardRecord, changes []CardDataChange) ([]string, error) {
	keys, err := validateCardDataChanges(record, changes)
	if err != nil {
		return nil, err
	}
	for _, change := range changes {
		if record.SavedRevisions[change.Key] != change.Revision {
			return nil, cardDataConflict(record, keys, "saved data changed; read again and redo the change")
		}
	}
	for _, change := range changes {
		if existing, ok := record.Saved[change.Key]; ok && valueJSONType(existing) != valueJSONType(change.Value) {
			return nil, draftValidation("saved data type for %q cannot change", change.Key)
		}
	}
	previous := make(map[string]cardDataPrevious, len(changes))
	produced := make(map[string]uint64, len(changes))
	for _, change := range changes {
		old, exists := record.Saved[change.Key]
		previous[change.Key] = cardDataPrevious{Exists: exists, Value: append(json.RawMessage(nil), old...)}
		value, _, _ := compactCardValue(change.Value)
		record.Saved[change.Key] = value
		record.SavedRevisions[change.Key]++
		produced[change.Key] = record.SavedRevisions[change.Key]
	}
	if err := validateCardSaved(record.Saved); err != nil {
		return nil, err
	}
	record.DataUndo = &cardDataUndo{
		Previous: previous, Produced: produced, Digest: record.Current.Digest, Session: record.session,
		Selection: record.Revision, Changed: record.changed, ScopeKnown: true,
	}
	return keys, nil
}

func validateCardDataChanges(record *cardRecord, changes []CardDataChange) ([]string, error) {
	if len(changes) < 1 || len(changes) > 8 {
		return nil, draftValidation("change must include 1 to 8 keys")
	}
	seen := make(map[string]bool, len(changes))
	keys := make([]string, 0, len(changes))
	for _, change := range changes {
		if !cardSavedKeyPattern.MatchString(change.Key) || seen[change.Key] {
			return nil, draftValidation("change keys must be valid and unique")
		}
		seen[change.Key] = true
		keys = append(keys, change.Key)
		_, remove, err := compactCardValue(change.Value)
		if err != nil {
			return nil, err
		}
		if remove {
			return nil, draftValidation("saved data values must be arrays, objects, strings, numbers, or booleans")
		}
	}
	return keys, nil
}

func joinCardDataKeys(keys []string) string {
	return strings.Join(keys, ", ")
}

func cardDataConflict(record *cardRecord, keys []string, message string) *CardDataConflictError {
	entry := selectedCardEntry(record)
	if entry == nil {
		return &CardDataConflictError{Values: map[string]CardDataValue{}, Message: message}
	}
	return &CardDataConflictError{
		Values: cardDataValuesForEntry(*entry, keys), Selection: entry.Revision, Changed: entry.Changed,
		Digest: currentCardDigest(*entry), Message: message,
	}
}

func selectedCardEntry(record *cardRecord) *cardEntry {
	if record.selected < 0 || record.selected >= len(record.entries) {
		return nil
	}
	return &record.entries[record.selected]
}

func compactCardValue(value json.RawMessage) (json.RawMessage, bool, error) {
	if len(value) == 0 || !json.Valid(value) {
		return nil, false, draftValidation("value must be valid JSON")
	}
	if bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
		return nil, true, nil
	}
	var compact bytes.Buffer
	if err := json.Compact(&compact, value); err != nil {
		return nil, false, draftValidation("value must be valid JSON")
	}
	return append(json.RawMessage(nil), compact.Bytes()...), false, nil
}

// SaveData writes one key on a live card without changing its journal revision.
//
//nolint:cyclop // SaveData validates payload, checks pending conflicts, and persists atomically.
func (s *CardStore) SaveData(viewer Author, req CardDataRequest) (CardState, error) {
	if err := validateDraftAuthor(viewer); err != nil {
		return CardState{}, err
	}
	if req.ID == "" || !cardSavedKeyPattern.MatchString(req.Key) || req.RequestID == "" {
		return CardState{}, draftValidation("card id and a valid data key are required")
	}
	value, remove, err := compactCardValue(req.Value)
	if err != nil {
		return CardState{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	record, err := s.load(viewer)
	if err != nil {
		return CardState{}, err
	}
	idx := record.findEntryByID(req.ID)
	if idx < 0 {
		return CardState{}, ErrDraftNotFound
	}
	record.selectEntry(idx)
	entry := selectedCardEntry(record)
	if entry == nil || entry.Current == nil || entry.Current.DraftID != req.ID {
		return CardState{}, ErrDraftNotFound
	}
	if conflict := cardDataScopeConflict(*entry, req.Selection, req.Changed, req.Digest); conflict != nil {
		conflict.Values = cardDataValuesForEntry(*entry, []string{req.Key})
		return CardState{}, conflict
	}
	requestHash := cardDataWriteHash(req, value, remove)
	if receipt, ok := record.DataReceipts[req.RequestID]; ok {
		if receipt.Hash != requestHash {
			return CardState{}, cardDataConflict(record, []string{req.Key}, "saved data request id was reused; read again and redo the change")
		}
		return record.state(), nil
	}
	if err := storeCardData(record, req, value, remove); err != nil {
		return CardState{}, err
	}
	if record.DataReceipts == nil {
		record.DataReceipts = make(map[string]cardDataReceipt)
	}
	var receiptSequence uint64
	for _, receipt := range record.DataReceipts {
		if receipt.Sequence > receiptSequence {
			receiptSequence = receipt.Sequence
		}
	}
	receiptSequence++
	record.DataReceipts[req.RequestID] = cardDataReceipt{
		Hash: requestHash, Key: req.Key, Revision: record.SavedRevisions[req.Key], Sequence: receiptSequence,
	}
	for len(record.DataReceipts) > cardSavedReceiptLimit {
		oldest := ""
		var oldestSequence uint64
		for requestID := range record.DataReceipts {
			receipt := record.DataReceipts[requestID]
			if oldest == "" || receipt.Sequence < oldestSequence {
				oldest = requestID
				oldestSequence = receipt.Sequence
			}
		}
		delete(record.DataReceipts, oldest)
	}
	if err := s.save(record); err != nil {
		return CardState{}, err
	}
	s.notify()
	return record.state(), nil
}

func cardDataWriteHash(req CardDataRequest, value json.RawMessage, remove bool) string {
	removeString := "keep"
	if remove {
		removeString = "remove"
	}
	return draftPayloadHash(
		"saved-data", req.ID, req.Key, string(value), removeString,
		strconv.FormatUint(req.BaseRevision, 10), strconv.FormatUint(req.Selection, 10),
		strconv.FormatUint(req.Changed, 10), req.Digest,
	)
}

func storeCardData(record *cardRecord, req CardDataRequest, value json.RawMessage, remove bool) error {
	idx := record.findEntryByID(req.ID)
	if idx < 0 {
		return ErrDraftNotFound
	}
	record.selectEntry(idx)
	if record.Current == nil || record.Current.DraftID != req.ID {
		return ErrDraftNotFound
	}
	entry := *selectedCardEntry(record)
	if conflict := cardDataScopeConflict(entry, req.Selection, req.Changed, req.Digest); conflict != nil {
		conflict.Values = cardDataValuesForEntry(entry, []string{req.Key})
		return conflict
	}
	if record.SavedRevisions[req.Key] != req.BaseRevision {
		return cardDataConflict(record, []string{req.Key}, "saved data changed; read again and redo the change")
	}
	saved := cloneCardSaved(record.Saved)
	if saved == nil {
		saved = make(map[string]json.RawMessage)
	}
	if existing, ok := saved[req.Key]; ok && !remove && valueJSONType(existing) != valueJSONType(value) {
		return draftValidation("saved data type for %q cannot change", req.Key)
	}
	if remove {
		delete(saved, req.Key)
	} else {
		saved[req.Key] = value
	}
	if err := validateCardSaved(saved); err != nil {
		return err
	}
	record.Saved = saved
	if record.SavedRevisions == nil {
		record.SavedRevisions = make(map[string]uint64)
	}
	record.SavedRevisions[req.Key]++
	return nil
}

func validateCardSaved(saved map[string]json.RawMessage) error {
	if len(saved) > cardSavedMaxKeys {
		return draftValidation("a card can save at most %d keys", cardSavedMaxKeys)
	}
	total := 0
	for key, value := range saved {
		if !cardSavedKeyPattern.MatchString(key) || !json.Valid(value) {
			return draftValidation("saved card data is invalid")
		}
		total += len(value)
		if total > cardSavedMaxBytes {
			return draftValidation("a card can save at most %d bytes", cardSavedMaxBytes)
		}
	}
	return nil
}
