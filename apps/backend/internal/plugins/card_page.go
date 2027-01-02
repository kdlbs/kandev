package plugins

import (
	"strconv"
	"strings"
)

func validateCardPageEntry(entry cardEntry, req CardPageRequest) error {
	if entry.Revision != req.BaseSelection {
		return cardBusyEntry(entry, "the card has changed; list and retry")
	}
	if entryRemoved(entry) {
		return cardBusyEntry(entry, "this card is removed; undo it first")
	}
	if req.Page && entryEmpty(entry) {
		return cardBusyEntry(entry, "a page can only be set on a live card")
	}
	return nil
}

// Page gives one card its own page or removes its page at once. Undo reverses
// the last page change before an earlier Undo.
//
//nolint:cyclop // Enforces page-limit, undo, and replay rules inside one store lock.
func (s *CardStore) Page(author Author, req CardPageRequest) (CardState, error) {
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
	hash := draftPayloadHash("page", req.ID, strconv.FormatUint(req.BaseSelection, 10), strconv.FormatBool(req.Page))
	if done, err := record.replayed(req.RequestID, hash); done || err != nil {
		return record.state(), err
	}
	idx := record.findEntryByID(req.ID)
	if idx < 0 {
		return CardState{}, ErrDraftNotFound
	}
	entry := record.entries[idx]
	if err := validateCardPageEntry(entry, req); err != nil {
		return CardState{}, err
	}
	if entry.Page == req.Page {
		return record.state(), nil
	}
	if !req.Page && entry.HomeHidden && countHomeLiveOrWaiting(record.entries) >= cardMaxLive {
		return CardState{}, cardLimitError()
	}
	record.selectEntry(idx)
	record.Page = req.Page
	if !req.Page {
		record.HomeHidden = false
	}
	if record.Current != nil {
		record.PageUndo = &cardPageUndo{Page: entry.Page, CanUndo: entry.CanUndo}
		record.CanUndo = true
	} else {
		record.PageUndo = nil
	}
	record.Revision++
	if record.Pending != nil {
		record.Pending.Base = record.Revision
	}
	if author.SessionID != "" {
		record.sequence++
		record.changed = record.sequence
		record.session = author.SessionID
		record.LastChatChange = cardChatChangeCard
	}
	record.remember(req.RequestID, hash)
	if err := s.save(record); err != nil {
		return CardState{}, err
	}
	s.notify()
	return record.state(), nil
}
