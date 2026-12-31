package plugins

import (
	"bytes"
	"encoding/json"
	"regexp"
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
	ID    string
	Key   string
	Value json.RawMessage
}

func cloneCardSaved(saved map[string]json.RawMessage) map[string]json.RawMessage {
	copy := make(map[string]json.RawMessage, len(saved))
	for key, value := range saved {
		copy[key] = append(json.RawMessage(nil), value...)
	}
	return copy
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
	idx := record.findEntryByID(req.ID)
	if idx < 0 {
		return CardState{}, ErrDraftNotFound
	}
	record.selectEntry(idx)
	if record.Current == nil || record.Current.DraftID != req.ID {
		return CardState{}, ErrDraftNotFound
	}
	saved := cloneCardSaved(record.Saved)
	if remove {
		delete(saved, req.Key)
	} else {
		saved[req.Key] = value
	}
	if err := validateCardSaved(saved); err != nil {
		return CardState{}, err
	}
	record.Saved = saved
	if err := s.save(record); err != nil {
		return CardState{}, err
	}
	s.notify()
	return record.state(), nil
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
