package plugins

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	cardSendMaxLength = 2000
	cardSendCooldown  = 10 * time.Second
	cardSendBodyLimit = 16 << 10
	cardSendSource    = "card-send"
)

var (
	// ErrCardSendNotAllowed means the card is not live, does not declare chat.send,
	// or the viewer has not approved the current code digest.
	ErrCardSendNotAllowed = errors.New("card send is not allowed")
	// ErrCardSendChatGone means the chat that made the card is no longer available.
	ErrCardSendChatGone = errors.New("card send chat is gone")
	// ErrCardSendChatBusy means the chat that made the card is already working or waiting for input.
	ErrCardSendChatBusy = errors.New("card send chat is busy")
	// ErrCardSendRateLimited means the card sent a message too recently.
	ErrCardSendRateLimited = errors.New("card send rate limited")
	// ErrCardSendTooLong means the message text is empty or exceeds cardSendMaxLength characters.
	ErrCardSendTooLong = errors.New("card send text is invalid length")
	// ErrCardSendUnavailable means card sending is not configured on this server.
	ErrCardSendUnavailable = errors.New("card send is unavailable")
)

// CardSendDeps checks and delivers a user-clicked message from a Home card to
// the chat that made the card.
type CardSendDeps interface {
	Check(ctx context.Context, taskID, sessionID string) (author Author, busy bool, err error)
	Send(ctx context.Context, taskID, sessionID, text string) error
}

// CardSendRequest asks the host to send a message from a card button.
type CardSendRequest struct {
	ID     string
	Digest string
	Text   string
}

// CardSendResult reports where the message was delivered.
type CardSendResult struct {
	TaskID    string `json:"taskId"`
	SessionID string `json:"sessionId"`
	Status    string `json:"status"`
}

// SetSendDeps wires the chat checker and sender used by POST /chat-card/v1/send.
func (s *CardStore) SetSendDeps(deps CardSendDeps) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sendDeps = deps
}

func formatCardSendPrompt(title, cardID, text string) string {
	label := strings.TrimSpace(title)
	if label == "" {
		label = "Home card"
	}
	return fmt.Sprintf("Sent from Home card %q (id %s) button:\n%s", label, cardID, text)
}

func (s *CardStore) cardSendKey(viewer Author, cardID string) string {
	owner := cardOwnerOf(viewer)
	return owner.UserID + "\x00" + owner.WorkspaceID + "\x00" + cardID
}

// SendToChat validates approval, rate limit, length, and originating chat state,
// then delivers a single clearly attributed message to the chat that made the card.
//
//nolint:cyclop,funlen // Validates approval, rate limit, origin chat state, and delivery in one guarded flow.
func (s *CardStore) SendToChat(
	ctx context.Context, viewer Author, req CardSendRequest, depsOverride ...CardSendDeps,
) (CardSendResult, error) {
	text := strings.TrimSpace(req.Text)
	if text == "" || utf8.RuneCountInString(text) > cardSendMaxLength {
		return CardSendResult{}, ErrCardSendTooLong
	}

	s.mu.Lock()
	deps := s.sendDeps
	if len(depsOverride) > 0 && depsOverride[0] != nil {
		deps = depsOverride[0]
	}
	if deps == nil {
		s.mu.Unlock()
		return CardSendResult{}, ErrCardSendUnavailable
	}
	record, err := s.load(viewer)
	if err != nil {
		s.mu.Unlock()
		return CardSendResult{}, err
	}
	idx := record.findEntryByID(req.ID)
	if idx < 0 {
		s.mu.Unlock()
		return CardSendResult{}, ErrCardSendNotAllowed
	}
	record.selectEntry(idx)
	if record.Current == nil || record.Pending != nil ||
		record.Current.Digest == "" || record.Current.Digest != req.Digest ||
		!cardAbilitiesContain(record.Current.Data, cardDataChatSend) ||
		!record.allows(*record.Current) {
		s.mu.Unlock()
		return CardSendResult{}, ErrCardSendNotAllowed
	}
	taskID := record.Current.OriginTaskID
	sessionID := record.Current.OriginSessionID
	title := record.Current.Title
	if taskID == "" || sessionID == "" {
		s.mu.Unlock()
		return CardSendResult{}, ErrCardSendChatGone
	}

	if err := s.requireSolo(ctx); err != nil {
		s.mu.Unlock()
		return CardSendResult{}, err
	}

	key := s.cardSendKey(viewer, req.ID)
	if s.sendInFlight == nil {
		s.sendInFlight = make(map[string]struct{})
	}
	if s.lastSentAt == nil {
		s.lastSentAt = make(map[string]time.Time)
	}
	if _, busy := s.sendInFlight[key]; busy {
		s.mu.Unlock()
		return CardSendResult{}, ErrCardSendChatBusy
	}
	now := s.now()
	if last, ok := s.lastSentAt[key]; ok && now.Sub(last) < cardSendCooldown {
		s.mu.Unlock()
		return CardSendResult{}, ErrCardSendRateLimited
	}
	s.sendInFlight[key] = struct{}{}
	s.mu.Unlock()

	defer func() {
		s.mu.Lock()
		delete(s.sendInFlight, key)
		s.mu.Unlock()
	}()

	author, busy, err := deps.Check(ctx, taskID, sessionID)
	if err != nil {
		if errors.Is(err, ErrCardRefreshHomeHidden) {
			return CardSendResult{}, ErrCardSendNotAllowed
		}
		if errors.Is(err, ErrCardRefreshChatGone) || errors.Is(err, ErrCardRefreshAccessDenied) {
			return CardSendResult{}, ErrCardSendChatGone
		}
		return CardSendResult{}, err
	}
	if cardOwnerOf(author) != cardOwnerOf(viewer) || author.TaskID != taskID || author.SessionID != sessionID {
		return CardSendResult{}, ErrCardSendChatGone
	}
	if busy {
		return CardSendResult{}, ErrCardSendChatBusy
	}

	prompt := formatCardSendPrompt(title, req.ID, text)
	if err := deps.Send(ctx, taskID, sessionID, prompt); err != nil {
		return CardSendResult{}, err
	}

	s.mu.Lock()
	s.lastSentAt[key] = s.now()
	s.mu.Unlock()
	return CardSendResult{TaskID: taskID, SessionID: sessionID, Status: "sent"}, nil
}
