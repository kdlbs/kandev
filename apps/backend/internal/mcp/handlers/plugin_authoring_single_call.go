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
	pluginHomeCardWaitingNext      = "Saved, but no open Kandev window has shown it yet. Ask the user to open Home; if it is not there, call check again."
	pluginHomeCardLiveNext         = "The card is live on Home and ready to use."
	pluginHomeCardListNext         = "To add a card call create_home_card_kandev. To change one call check_home_card_kandev with its id and complete source."
	pluginHomeCardDeclinedNext     = "The user chose Not now. Tell them; do not try again unless they ask."
	pluginHomeCardExpiredNext      = "The card was not confirmed in time. Ask the user to open Home; if it is not there, call check again."
	pluginHomeCardRemovedNext      = "This card was removed from Home. Tell the user; only restore it if they ask."
	pluginHomeCardRemovedCheckNext = "This card was removed. Use undo to bring it back, or create a new one if the user asks."
	pluginHomeCardDraftOnlyNext    = "Saved as a draft, not on Home. Publish it only when the user asks."
	pluginHomeCardPreviousVersion  = "The change is not on Home. The previous version is still on Home. Fix the issues and call check again."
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

func (h *Handlers) homeCardCheckBase(author plugins.Author, id string) (uint64, bool, error) {
	if h.pluginCards == nil {
		return 0, false, nil
	}
	state, err := h.pluginCards.State(author)
	if err != nil {
		return 0, false, err
	}
	cards := append(append([]plugins.CardView{}, state.Cards...), state.Leftovers...)
	for _, card := range cards {
		if card.ID == id && (card.Removed || card.Last != nil && card.Last.Status == plugins.CardStatusRemoved) {
			return card.Revision, true, nil
		}
	}
	for _, card := range cards {
		if card.ID == id {
			return card.Revision, false, nil
		}
	}
	return 0, false, nil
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
	ctx context.Context, msg *ws.Message, author plugins.Author, requestID, cardID string,
	created, result any, checkErr error, draftOnly bool,
) (*ws.Message, error) {
	combined := pluginHomeCardResultMap(created, result)
	delete(combined, "baseSelection")
	delete(combined, "autoApply")
	if checkErr != nil {
		return h.homeCardError(msg, combined, checkErr, h.homeCardCheckFailureNext(author, cardID))
	}
	checked, ok := pluginDraftCheckValue(result)
	if !ok {
		return h.homeCardError(msg, combined, errors.New("draft check returned an invalid result"), pluginHomeCardFixAndCheck)
	}
	if !checked.OK {
		return h.homeCardResult(msg, combined, pluginHomeCardNotOnHome, h.homeCardCheckFailureNext(author, cardID))
	}
	if draftOnly {
		return h.homeCardResult(msg, combined, pluginHomeCardNotOnHome,
			pluginHomeCardDraftOnlyNext)
	}
	if h.pluginCards == nil {
		return h.homeCardError(msg, combined, errors.New("home card publishing is unavailable"), pluginHomeCardFixAndCheck)
	}
	current, err := h.pluginCards.State(author)
	if err != nil {
		return h.homeCardError(msg, combined, err, pluginHomeCardFixAndCheck)
	}
	if pluginCardWasRemoved(current, checked.ID) {
		return h.homeCardResult(msg, combined, pluginHomeCardNotOnHome, pluginHomeCardRemovedCheckNext)
	}
	currentState, currentNext, currentDone := pluginHomeCardPublicationState(current, checked.ID, checked.Revision, checked.Digest)
	if currentState != pluginHomeCardNotOnHome {
		if !currentDone {
			currentState, currentNext = h.waitForHomeCard(ctx, author, checked, current)
		}
		return h.homeCardResult(msg, combined, currentState, currentNext)
	}
	state, err := h.applyCheckedHomeCard(ctx, author, requestID, checked)
	if err != nil {
		return h.homeCardError(msg, combined, err, pluginHomeCardFailureNext(err))
	}
	status, next := h.waitForHomeCard(ctx, author, checked, state)
	return h.homeCardResult(msg, combined, status, next)
}

func pluginCardWasRemoved(state plugins.CardState, id string) bool {
	for _, cards := range [][]plugins.CardView{state.Cards, state.Leftovers} {
		for _, card := range cards {
			if card.ID == id && (card.Removed || card.Last != nil && card.Last.Status == plugins.CardStatusRemoved) {
				return true
			}
		}
	}
	return false
}

func (h *Handlers) homeCardCheckFailureNext(author plugins.Author, id string) string {
	if h.pluginCards == nil || id == "" {
		return pluginHomeCardFixAndCheck
	}
	state, err := h.pluginCards.State(author)
	if err != nil {
		return pluginHomeCardFixAndCheck
	}
	if pluginCardHasLiveVersion(state, id) {
		return pluginHomeCardPreviousVersion
	}
	return pluginHomeCardFixAndCheck
}

func pluginCardHasLiveVersion(state plugins.CardState, id string) bool {
	for _, cards := range [][]plugins.CardView{state.Cards, state.Leftovers} {
		for _, card := range cards {
			if card.ID == id && card.Card != nil {
				return true
			}
		}
	}
	return state.Card != nil && state.Card.DraftID == id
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

func (h *Handlers) applyCheckedHomeCard(
	ctx context.Context, author plugins.Author, requestID string, checked plugins.DraftCheckResult,
) (plugins.CardState, error) {
	return h.pluginCards.Apply(ctx, author, plugins.CardApplyRequest{
		RequestID: requestID + ":apply", ID: checked.ID, Draft: checked.Revision,
		Digest: checked.Digest, BaseSelection: checked.BaseSelection, AutoApply: checked.AutoApply,
	})
}

func (h *Handlers) waitForHomeCard(
	ctx context.Context, author plugins.Author, checked plugins.DraftCheckResult, initial plugins.CardState,
) (string, string) {
	return h.waitForHomeCardWithTimeout(ctx, author, checked, initial, pluginHomeCardWait, pluginHomeCardPoll)
}

func (h *Handlers) waitForHomeCardWithTimeout(
	ctx context.Context, author plugins.Author, checked plugins.DraftCheckResult, initial plugins.CardState,
	wait, poll time.Duration,
) (string, string) {
	state, next, done := pluginHomeCardPublicationState(initial, checked.ID, checked.Revision, checked.Digest)
	if done {
		return state, next
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()
	ticker := time.NewTicker(poll)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return pluginHomeCardWaitingForWindow, pluginHomeCardWaitingNext
		case <-timer.C:
			current, err := h.pluginCards.State(author)
			if err != nil {
				return pluginHomeCardWaitingForWindow, pluginHomeCardWaitingNext
			}
			state, next, done = pluginHomeCardPublicationState(current, checked.ID, checked.Revision, checked.Digest)
			if done {
				return state, next
			}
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
		if state, next, handled := pluginHomeCardOutcomeState(view); handled {
			return state, next, true
		}
	}
	return pluginHomeCardNotOnHome, pluginHomeCardFixAndCheck, true
}

func pluginCardVersionMatches(card plugins.CardVersion, id string, draft int64, digest string) bool {
	return card.DraftID == id && card.DraftRevision == draft && card.Digest == digest
}

func pluginHomeCardListCardState(card plugins.CardView) (string, string) {
	if card.Pending != nil {
		if card.Pending.NeedsApproval {
			return pluginHomeCardNeedsAllow, pluginHomeCardNeedsAllowNext
		}
		return pluginHomeCardWaitingForWindow, pluginHomeCardWaitingNext
	}
	if state, next, handled := pluginHomeCardOutcomeState(card); handled {
		return state, next
	}
	if card.Removed && card.CanUndo {
		return pluginHomeCardNotOnHome, "Use undo_home_card_kandev to restore the removed card."
	}
	if card.Card != nil {
		return pluginHomeCardLive, ""
	}
	return pluginHomeCardNotOnHome, ""
}

func pluginHomeCardOutcomeState(card plugins.CardView) (string, string, bool) {
	if card.Last == nil {
		return "", "", false
	}
	switch card.Last.Status {
	case plugins.CardStatusDeclined:
		return pluginHomeCardNotOnHome, pluginHomeCardDeclinedNext, true
	case plugins.CardStatusFailed:
		return pluginHomeCardNotOnHome, pluginHomeCardFailedNext(card.Last.Reason, card.Card != nil), true
	case plugins.CardStatusExpired:
		return pluginHomeCardNotOnHome, pluginHomeCardExpiredNext, true
	case plugins.CardStatusRemoved:
		if !card.CanUndo {
			return pluginHomeCardNotOnHome, pluginHomeCardRemovedCheckNext, true
		}
		return "", "", false
	default:
		return "", "", false
	}
}

func pluginHomeCardFailedNext(reason string, previousLive bool) string {
	reason = strings.TrimSpace(reason)
	next := "The card failed."
	if reason != "" {
		next = "The card failed: " + reason + "."
	}
	if previousLive {
		next += " The previous version is still on Home."
	}
	return next + " Fix it and call check again."
}
