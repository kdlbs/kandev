package plugins

import (
	"strconv"
	"strings"
)

const (
	CardDirectionUp   = "up"
	CardDirectionDown = "down"
)

// CardReorderRequest asks to move one visible Home card up or down by one slot.
type CardReorderRequest struct {
	RequestID string
	ID        string
	Direction string
}

// CardHomeHiddenRequest asks to hide a page card from Home, or show it on Home again.
type CardHomeHiddenRequest struct {
	RequestID     string
	ID            string
	BaseSelection uint64
	HomeHidden    bool
}

func homeReorderable(entry cardEntry) bool {
	return homeLiveOrWaiting(entry)
}

func findSwapIndex(entries []cardEntry, idx int, direction string) int {
	if direction == CardDirectionUp {
		for i := idx - 1; i >= 0; i-- {
			if homeReorderable(entries[i]) {
				return i
			}
		}
		return -1
	}
	for i := idx + 1; i < len(entries); i++ {
		if homeReorderable(entries[i]) {
			return i
		}
	}
	return -1
}

// Reorder moves one visible Home card up or down by one position in cards.json.
func (s *CardStore) Reorder(author Author, req CardReorderRequest) (CardState, error) {
	if err := validateDraftAuthor(author); err != nil {
		return CardState{}, err
	}
	if strings.TrimSpace(req.RequestID) == "" {
		return CardState{}, draftValidation("requestId is required")
	}
	if strings.TrimSpace(req.ID) == "" {
		return CardState{}, draftValidation("card id is required")
	}
	if req.Direction != CardDirectionUp && req.Direction != CardDirectionDown {
		return CardState{}, draftValidation("direction must be up or down")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	record, err := s.load(author)
	if err != nil {
		return CardState{}, err
	}
	hash := draftPayloadHash("reorder", req.ID, req.Direction)
	if done, err := record.replayed(req.RequestID, hash); done || err != nil {
		return record.state(), err
	}
	idx := record.findEntryByID(req.ID)
	if idx < 0 {
		return CardState{}, ErrDraftNotFound
	}
	if !homeReorderable(record.entries[idx]) {
		return CardState{}, cardBusyEntry(record.entries[idx], "only a visible Home card can be reordered")
	}
	swapIdx := findSwapIndex(record.entries, idx, req.Direction)
	if swapIdx < 0 {
		return record.state(), nil
	}
	record.flushSelected()
	record.entries[idx], record.entries[swapIdx] = record.entries[swapIdx], record.entries[idx]
	record.selected = -1
	record.remember(req.RequestID, hash)
	if err := s.save(record); err != nil {
		return CardState{}, err
	}
	s.notify()
	return record.state(), nil
}

// SetHomeHidden hides a page card from Home or returns it to Home.
// Only cards with a sidebar page may be hidden from Home.
//
//nolint:cyclop // Validates page ownership, live limits, and idempotency before toggling Home visibility.
func (s *CardStore) SetHomeHidden(author Author, req CardHomeHiddenRequest) (CardState, error) {
	if err := validateDraftAuthor(author); err != nil {
		return CardState{}, err
	}
	if strings.TrimSpace(req.RequestID) == "" {
		return CardState{}, draftValidation("requestId is required")
	}
	if strings.TrimSpace(req.ID) == "" {
		return CardState{}, draftValidation("card id is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	record, err := s.load(author)
	if err != nil {
		return CardState{}, err
	}
	hash := draftPayloadHash("home-hidden", req.ID, strconv.FormatUint(req.BaseSelection, 10), strconv.FormatBool(req.HomeHidden))
	if done, err := record.replayed(req.RequestID, hash); done || err != nil {
		return record.state(), err
	}
	idx := record.findEntryByID(req.ID)
	if idx < 0 {
		return CardState{}, ErrDraftNotFound
	}
	entry := record.entries[idx]
	if entry.Revision != req.BaseSelection {
		return CardState{}, cardBusyEntry(entry, "the card has changed; list and retry")
	}
	if entryRemoved(entry) {
		return CardState{}, cardBusyEntry(entry, "this card is removed; undo it first")
	}
	if !entry.Page {
		return CardState{}, cardBusyEntry(entry, "only a card with a page can be hidden from Home")
	}
	if entry.HomeHidden == req.HomeHidden {
		return record.state(), nil
	}
	if !req.HomeHidden && countHomeLiveOrWaiting(record.entries) >= cardMaxLive {
		return CardState{}, cardLimitError()
	}
	record.selectEntry(idx)
	record.HomeHidden = req.HomeHidden
	record.Revision++
	if record.Pending != nil {
		record.Pending.Base = record.Revision
	}
	record.remember(req.RequestID, hash)
	if err := s.save(record); err != nil {
		return CardState{}, err
	}
	s.notify()
	return record.state(), nil
}
