package plugins

import "strings"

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

func homeReorderable(entry cardEntry) bool {
	return liveOrWaiting(entry)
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
