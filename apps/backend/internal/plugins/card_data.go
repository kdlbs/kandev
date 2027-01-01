package plugins

import (
	"bytes"
	"encoding/json"
	"regexp"
	"strings"
)

const (
	cardSavedMaxKeys          = 32
	cardSavedMaxBytes         = 32 << 10
	cardSavedDataBodyLimit    = cardSavedMaxBytes + (4 << 10)
	cardSavedKeyPatternString = "^[A-Za-z0-9._-]{1,64}$"
)

var cardSavedKeyPattern = regexp.MustCompile(cardSavedKeyPatternString)

// CardDataRequest stores one JSON value on a live Home card.
type CardDataRequest struct {
	ID           string
	Key          string
	Value        json.RawMessage
	BaseRevision uint64
	Digest       string
}

// CardDataValue pairs a saved JSON value with its per-key revision.
type CardDataValue struct {
	Value    json.RawMessage `json:"value"`
	Revision uint64          `json:"revision"`
}

// CardDataResult is the live card source and saved values visible to its author.
type CardDataResult struct {
	ID     string                   `json:"id"`
	Title  string                   `json:"title"`
	Values map[string]CardDataValue `json:"values"`
	Source string                   `json:"source"`
}

// CardDataChange carries one value and the revision on which it is based.
type CardDataChange struct {
	Key      string
	Revision uint64
	Value    json.RawMessage
}

// CardDataChangeRequest applies a chat batch or its one-level inverse.
type CardDataChangeRequest struct {
	ID      string
	Changes []CardDataChange
	Undo    bool
}

type cardDataPrevious struct {
	Exists bool            `json:"exists,omitempty"`
	Value  json.RawMessage `json:"value,omitempty"`
}

type cardDataUndo struct {
	Previous map[string]cardDataPrevious `json:"previous"`
	Produced map[string]uint64           `json:"produced"`
	Digest   string                      `json:"digest"`
}

func (r *cardRecord) prefersDataUndo(sessionID string) bool {
	return sessionID != "" && r.session == sessionID && r.LastChatChange == cardChatChangeData
}

// CardDataConflictError reports current values when an all-or-nothing write is stale.
type CardDataConflictError struct {
	Values  map[string]CardDataValue `json:"values"`
	Message string                   `json:"message"`
}

func (e *CardDataConflictError) Error() string { return e.Message }
func (e *CardDataConflictError) Unwrap() error { return ErrDraftConflict }

// CardDataUndoPreferredError directs card rollback to the data undo operation.
type CardDataUndoPreferredError struct{ ID string }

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

func cloneCardDataUndo(undo *cardDataUndo) *cardDataUndo {
	if undo == nil {
		return nil
	}
	copy := &cardDataUndo{Digest: undo.Digest, Previous: make(map[string]cardDataPrevious, len(undo.Previous)), Produced: cloneSavedRevisions(undo.Produced)}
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

// ReadData returns the live version's source and values for one card.
func (s *CardStore) ReadData(viewer Author, id string) (CardDataResult, error) {
	if err := validateDraftAuthor(viewer); err != nil {
		return CardDataResult{}, err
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
	if source == "" {
		if drafts, ok := s.drafts.(interface {
			Source(Author, string, int64) (string, error)
		}); ok {
			source, err = drafts.Source(viewer, id, entry.Current.DraftRevision)
			if err != nil {
				return CardDataResult{}, err
			}
		}
	}
	return CardDataResult{ID: id, Title: entry.Current.Title, Values: values, Source: source}, nil
}

// ChangeData applies an atomic chat edit or its one-level inverse.
func (s *CardStore) ChangeData(author Author, req CardDataChangeRequest) (CardDataResult, error) {
	if err := validateDraftAuthor(author); err != nil {
		return CardDataResult{}, err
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
	record.selectEntry(idx)
	if record.Saved == nil {
		record.Saved = make(map[string]json.RawMessage)
	}
	if record.SavedRevisions == nil {
		record.SavedRevisions = make(map[string]uint64)
	}
	changedKeys, err := updateCardData(record, req)
	if err != nil {
		return CardDataResult{}, err
	}
	if author.SessionID != "" {
		record.sequence++
		record.changed = record.sequence
		record.session = author.SessionID
		record.LastChatChange = cardChatChangeData
	}
	if err := s.save(record); err != nil {
		return CardDataResult{}, err
	}
	s.notify()
	return CardDataResult{ID: req.ID, Title: record.Current.Title, Values: cardDataValues(record, changedKeys), Source: record.Current.Source}, nil
}

func updateCardData(record *cardRecord, req CardDataChangeRequest) ([]string, error) {
	if req.Undo {
		return undoCardData(record)
	}
	return applyCardDataChanges(record, req.Changes)
}

func undoCardData(record *cardRecord) ([]string, error) {
	undo := record.DataUndo
	if undo == nil || record.Current == nil || undo.Digest != record.Current.Digest {
		return nil, &DraftConflictError{Reason: "there is no current Home card data change to undo", CurrentRevision: int64(record.Revision)}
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
		return nil, &CardDataConflictError{Values: cardDataValues(record, conflicts), Message: "saved data changed for " + joinCardDataKeys(conflicts) + "; read again and redo the undo"}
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
	record.LastChatChange = ""
	return keys, nil
}

func applyCardDataChanges(record *cardRecord, changes []CardDataChange) ([]string, error) {
	keys, err := validateCardDataChanges(record, changes)
	if err != nil {
		return nil, err
	}
	for _, change := range changes {
		if record.SavedRevisions[change.Key] != change.Revision {
			return nil, &CardDataConflictError{Values: cardDataValues(record, keys), Message: "saved data changed; read again and redo the change"}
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
	record.DataUndo = &cardDataUndo{Previous: previous, Produced: produced, Digest: record.Current.Digest}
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
		if existing, ok := record.Saved[change.Key]; ok && valueJSONType(existing) != valueJSONType(change.Value) {
			return nil, draftValidation("saved data type for %q cannot change", change.Key)
		}
	}
	return keys, nil
}

func joinCardDataKeys(keys []string) string {
	return strings.Join(keys, ", ")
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
func (s *CardStore) SaveData(viewer Author, req CardDataRequest) (CardState, error) {
	if err := validateDraftAuthor(viewer); err != nil {
		return CardState{}, err
	}
	if req.ID == "" || !cardSavedKeyPattern.MatchString(req.Key) {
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
	if err := storeCardData(record, req, value, remove); err != nil {
		return CardState{}, err
	}
	if err := s.save(record); err != nil {
		return CardState{}, err
	}
	s.notify()
	return record.state(), nil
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
	if req.Digest != "" && record.Current.Digest != req.Digest {
		return &CardDataConflictError{Values: cardDataValues(record, []string{req.Key}), Message: "the live card changed; read again and redo the change"}
	}
	if record.SavedRevisions[req.Key] != req.BaseRevision {
		return &CardDataConflictError{Values: cardDataValues(record, []string{req.Key}), Message: "saved data changed; read again and redo the change"}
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
