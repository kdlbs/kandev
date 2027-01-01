package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/kandev/kandev/internal/plugins"
	ws "github.com/kandev/kandev/pkg/websocket"
)

const (
	pluginHomeCardLive             = "live"
	pluginHomeCardNeedsAllow       = "needs_allow"
	pluginHomeCardWaitingForWindow = "waiting_for_window"
	pluginHomeCardNotOnHome        = "not_on_home"
	pluginHomeCardFixAndCheck      = "Not on Home yet. Fix this and call check again."
	pluginHomeCardNeedsAllowNext   = "Press Allow on Home to make the card live."
	pluginHomeCardWaitingNext      = "The card is saved and will appear on Home when Kandev is open."
	pluginHomeCardLiveNext         = "The card is live on Home and ready to use."
	pluginHomeCardCreateNext       = "Create a Home card with create_home_card_kandev."
	pluginHomeCardWait             = 5 * time.Second
	pluginHomeCardPoll             = 100 * time.Millisecond
)

func pluginDraftCreateValue(result any) (plugins.DraftCreateResult, bool) {
	switch value := result.(type) {
	case plugins.DraftCreateResult:
		return value, true
	case *plugins.DraftCreateResult:
		if value != nil {
			return *value, true
		}
	}
	return plugins.DraftCreateResult{}, false
}

func pluginDraftCheckValue(result any) (plugins.DraftCheckResult, bool) {
	switch value := result.(type) {
	case plugins.DraftCheckResult:
		return value, true
	case *plugins.DraftCheckResult:
		if value != nil {
			return *value, true
		}
	}
	return plugins.DraftCheckResult{}, false
}

func pluginHomeCardResultMap(results ...any) map[string]any {
	combined := map[string]any{}
	for _, result := range results {
		if result == nil {
			continue
		}
		encoded, err := json.Marshal(result)
		if err != nil {
			continue
		}
		var fields map[string]any
		if json.Unmarshal(encoded, &fields) != nil {
			continue
		}
		for key, value := range fields {
			combined[key] = value
		}
	}
	return combined
}

func (h *Handlers) homeCardResult(msg *ws.Message, result any, state, next string) (*ws.Message, error) {
	fields := pluginHomeCardResultMap(result)
	fields["state"], fields["next"] = state, next
	return ws.NewResponse(msg.ID, msg.Action, fields)
}

func (h *Handlers) homeCardError(msg *ws.Message, result any, operationErr error, next string) (*ws.Message, error) {
	if operationErr == nil {
		operationErr = errors.New("home card operation did not complete")
	}
	fields := pluginHomeCardResultMap(result)
	fields["state"], fields["next"], fields["message"] = pluginHomeCardNotOnHome, next, operationErr.Error()
	return ws.NewResponse(msg.ID, msg.Action, fields)
}

func (h *Handlers) finishHomeCardCheck(
	ctx context.Context, msg *ws.Message, author plugins.Author, requestID string,
	created, result any, checkErr error, draftOnly bool, baseSelection uint64, hasBase bool,
) (*ws.Message, error) {
	combined := pluginHomeCardResultMap(created, result)
	if checkErr != nil {
		return h.homeCardError(msg, combined, checkErr, pluginHomeCardFixAndCheck)
	}
	checked, ok := pluginDraftCheckValue(result)
	if !ok {
		return h.homeCardError(msg, combined, errors.New("draft check returned an invalid result"), pluginHomeCardFixAndCheck)
	}
	if !checked.OK {
		return h.homeCardResult(msg, combined, pluginHomeCardNotOnHome, pluginHomeCardFixAndCheck)
	}
	if draftOnly {
		return h.homeCardResult(msg, combined, pluginHomeCardNotOnHome,
			"Draft checked. Call apply_home_card_kandev to put it on Home.")
	}
	if h.pluginCards == nil || !hasBase {
		return h.homeCardError(msg, combined, errors.New("home card publishing is unavailable"), pluginHomeCardFixAndCheck)
	}
	current, err := h.pluginCards.State(author)
	if err != nil {
		return h.homeCardError(msg, combined, err, pluginHomeCardFixAndCheck)
	}
	currentState, currentNext, currentDone := pluginHomeCardPublicationState(current, checked.ID, checked.Revision, checked.Digest)
	if currentState != pluginHomeCardNotOnHome {
		if !currentDone {
			currentState, currentNext = h.waitForHomeCard(ctx, author, checked, current)
		}
		return h.homeCardResult(msg, combined, currentState, currentNext)
	}
	state, err := h.applyCheckedHomeCard(ctx, author, requestID, checked, baseSelection)
	if err != nil {
		return h.homeCardError(msg, combined, err, pluginHomeCardFailureNext(err))
	}
	status, next := h.waitForHomeCard(ctx, author, checked, state)
	return h.homeCardResult(msg, combined, status, next)
}

func pluginHomeCardFailureNext(err error) string {
	message := err.Error()
	switch {
	case strings.Contains(message, "Home already has 6 cards"):
		return message
	case strings.Contains(message, "card has changed"):
		return "The live card changed. Read it again and call check again."
	default:
		return pluginHomeCardFixAndCheck
	}
}

func (h *Handlers) homeCardBaseSelection(author plugins.Author, id string) (uint64, bool, error) {
	if h.pluginCards == nil {
		return 0, false, nil
	}
	state, err := h.pluginCards.State(author)
	if err != nil {
		return 0, false, err
	}
	return pluginCardBaseSelection(state, id), true, nil
}

func (h *Handlers) applyCheckedHomeCard(
	ctx context.Context, author plugins.Author, requestID string, checked plugins.DraftCheckResult, baseSelection uint64,
) (plugins.CardState, error) {
	return h.pluginCards.Apply(ctx, author, plugins.CardApplyRequest{
		RequestID: requestID + ":apply", ID: checked.ID, Draft: checked.Revision,
		Digest: checked.Digest, BaseSelection: baseSelection,
	})
}

func pluginCardBaseSelection(state plugins.CardState, id string) uint64 {
	for _, cards := range [][]plugins.CardView{state.Cards, state.Leftovers} {
		for _, card := range cards {
			if card.ID == id {
				return card.Revision
			}
		}
	}
	return 0
}

func (h *Handlers) waitForHomeCard(
	ctx context.Context, author plugins.Author, checked plugins.DraftCheckResult, initial plugins.CardState,
) (string, string) {
	state, next, done := pluginHomeCardPublicationState(initial, checked.ID, checked.Revision, checked.Digest)
	if done {
		return state, next
	}
	timer := time.NewTimer(pluginHomeCardWait)
	defer timer.Stop()
	ticker := time.NewTicker(pluginHomeCardPoll)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return pluginHomeCardWaitingForWindow, pluginHomeCardWaitingNext
		case <-timer.C:
			return pluginHomeCardWaitingForWindow, pluginHomeCardWaitingNext
		case <-ticker.C:
			current, err := h.pluginCards.State(author)
			if err != nil {
				return pluginHomeCardNotOnHome, pluginHomeCardFixAndCheck
			}
			state, next, done = pluginHomeCardPublicationState(current, checked.ID, checked.Revision, checked.Digest)
			if done {
				return state, next
			}
		}
	}
}

func pluginHomeCardPublicationState(
	state plugins.CardState, id string, draft int64, digest string,
) (string, string, bool) {
	for _, view := range append(append([]plugins.CardView{}, state.Cards...), state.Leftovers...) {
		if view.ID != id {
			continue
		}
		if view.Pending != nil && pluginCardVersionMatches(view.Pending.Target, id, draft, digest) {
			if view.Pending.NeedsApproval {
				return pluginHomeCardNeedsAllow, pluginHomeCardNeedsAllowNext, true
			}
			return pluginHomeCardWaitingForWindow, pluginHomeCardWaitingNext, false
		}
		if view.Card != nil && pluginCardVersionMatches(*view.Card, id, draft, digest) {
			return pluginHomeCardLive, pluginHomeCardLiveNext, true
		}
		if view.Last != nil && (view.Last.Status == plugins.CardStatusFailed || view.Last.Status == "declined" || view.Last.Status == "expired") {
			return pluginHomeCardNotOnHome, pluginHomeCardFixAndCheck, true
		}
	}
	return pluginHomeCardNotOnHome, pluginHomeCardFixAndCheck, true
}

func pluginCardVersionMatches(card plugins.CardVersion, id string, draft int64, digest string) bool {
	return card.DraftID == id && card.DraftRevision == draft && card.Digest == digest
}

func pluginHomeCardListState(state plugins.CardState) (string, string) {
	if state.Pending != nil {
		if state.Pending.NeedsApproval {
			return pluginHomeCardNeedsAllow, pluginHomeCardNeedsAllowNext
		}
		return pluginHomeCardWaitingForWindow, pluginHomeCardWaitingNext
	}
	if state.Card != nil {
		return pluginHomeCardLive, pluginHomeCardLiveNext
	}
	for _, card := range append(append([]plugins.CardView{}, state.Cards...), state.Leftovers...) {
		if card.Pending != nil {
			if card.Pending.NeedsApproval {
				return pluginHomeCardNeedsAllow, pluginHomeCardNeedsAllowNext
			}
			return pluginHomeCardWaitingForWindow, pluginHomeCardWaitingNext
		}
		if card.Card != nil {
			return pluginHomeCardLive, "The card is live on Home and ready to use."
		}
		if card.Removed && card.CanUndo {
			return pluginHomeCardNotOnHome, "Use undo_home_card_kandev to restore the removed card."
		}
		if card.Last != nil && (card.Last.Status == plugins.CardStatusFailed || card.Last.Status == "declined" || card.Last.Status == "expired") {
			return pluginHomeCardNotOnHome, pluginHomeCardFixAndCheck
		}
	}
	return pluginHomeCardNotOnHome, pluginHomeCardCreateNext
}
