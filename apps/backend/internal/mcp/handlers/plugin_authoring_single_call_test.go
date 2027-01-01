package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/plugins"
	ws "github.com/kandev/kandev/pkg/websocket"
)

type singleCallDrafts struct {
	createReq  plugins.DraftCreateRequest
	checkReq   plugins.DraftCheckRequest
	checkCalls int
	create     plugins.DraftCreateResult
	check      plugins.DraftCheckResult
	checkErr   error
}

func (d *singleCallDrafts) CreateDraft(_ context.Context, _ plugins.Author, req plugins.DraftCreateRequest) (any, error) {
	d.createReq = req
	return d.create, nil
}

func (d *singleCallDrafts) CheckDraft(_ context.Context, _ plugins.Author, req plugins.DraftCheckRequest) (any, error) {
	d.checkCalls++
	d.checkReq = req
	return d.check, d.checkErr
}

func (*singleCallDrafts) ListDrafts(context.Context, plugins.Author, plugins.DraftListRequest) (any, error) {
	return plugins.DraftListResult{}, nil
}

type singleCallCards struct {
	states     []plugins.CardState
	applyReq   plugins.CardApplyRequest
	applyCalls int
	apply      plugins.CardState
	applyErr   error
}

func (c *singleCallCards) Apply(_ context.Context, _ plugins.Author, req plugins.CardApplyRequest) (plugins.CardState, error) {
	c.applyCalls++
	c.applyReq = req
	return c.apply, c.applyErr
}

func (*singleCallCards) Rollback(plugins.Author, plugins.CardRollbackRequest) (plugins.CardState, error) {
	return plugins.CardState{}, nil
}

func (*singleCallCards) Remove(plugins.Author, plugins.CardRemoveRequest) (plugins.CardState, error) {
	return plugins.CardState{}, nil
}

func (*singleCallCards) Page(plugins.Author, plugins.CardPageRequest) (plugins.CardState, error) {
	return plugins.CardState{}, nil
}

func (*singleCallCards) SetRefresh(plugins.Author, plugins.CardRefreshRequest) (plugins.CardState, error) {
	return plugins.CardState{}, nil
}

func (*singleCallCards) ReadData(plugins.Author, string) (plugins.CardDataResult, error) {
	return plugins.CardDataResult{}, nil
}

func (*singleCallCards) ChangeData(plugins.Author, plugins.CardDataChangeRequest) (plugins.CardDataResult, error) {
	return plugins.CardDataResult{}, nil
}

func (c *singleCallCards) State(plugins.Author) (plugins.CardState, error) {
	if len(c.states) == 0 {
		return plugins.CardState{}, nil
	}
	state := c.states[0]
	c.states = c.states[1:]
	return state, nil
}

func TestCreateHomeCardChecksAndAppliesInOneCall(t *testing.T) {
	const id = "chat-0123456789abcdef"
	source := "export default function MyView() { return <div>Ready</div>; }"
	drafts := &singleCallDrafts{
		create: plugins.DraftCreateResult{ID: id, Revision: 1, Title: "My view", Recipe: "todo", Source: source},
		check:  plugins.DraftCheckResult{ID: id, Revision: 2, OK: true, Digest: "checked-digest", AutoApply: true},
	}
	pending := plugins.CardState{Cards: []plugins.CardView{{
		ID: id, Revision: 7,
		Pending: &plugins.CardPendingState{
			Operation: "apply-op", Kind: plugins.CardKindApply,
			Target:        plugins.CardVersion{DraftID: id, DraftRevision: 2, Digest: "checked-digest"},
			NeedsApproval: true,
		},
	}}}
	cards := &singleCallCards{apply: pending}
	_, dispatcher := newPluginAuthoringHandlersWithCardsForTest(t, authorHandlerAuthorizer(), drafts, cards)
	response, err := dispatcher.Dispatch(canvasExecutionContext(), makeWSMessage(t, ws.ActionMCPCreatePlugin, map[string]any{
		"requestId": "create-1", "title": "My view", "recipe": "todo", "source": source,
	}))
	require.NoError(t, err)
	require.Equal(t, ws.MessageTypeResponse, response.Type)
	require.Equal(t, &source, drafts.createReq.Source)
	require.Equal(t, plugins.DraftCheckRequest{
		RequestID: "create-1:check", ID: id, BaseDraft: 1, Title: "My view", Source: source,
	}, drafts.checkReq)
	require.Equal(t, plugins.CardApplyRequest{
		RequestID: "create-1:apply", ID: id, Draft: 2, Digest: "checked-digest", BaseSelection: 0, AutoApply: true,
	}, cards.applyReq)
	require.Equal(t, uint64(0), drafts.checkReq.BaseSelection)

	var result struct {
		State string `json:"state"`
		Next  string `json:"next"`
	}
	require.NoError(t, json.Unmarshal(response.Payload, &result))
	require.Equal(t, "needs_allow", result.State)
	require.Equal(t, "Press Allow on Home to make the card live.", result.Next)
}

func TestCreateHomeCardRetryDoesNotApplyTheSameVersionAgain(t *testing.T) {
	const id = "chat-0123456789abcdef"
	source := "export default function MyView() { return <div>Ready</div>; }"
	target := plugins.CardVersion{DraftID: id, DraftRevision: 2, Digest: "checked-digest"}
	pending := plugins.CardState{Cards: []plugins.CardView{{
		ID: id, Revision: 7,
		Pending: &plugins.CardPendingState{Target: target, NeedsApproval: true},
	}}}
	drafts := &singleCallDrafts{
		create: plugins.DraftCreateResult{ID: id, Revision: 1, Title: "My view", Recipe: "todo", Source: source},
		check:  plugins.DraftCheckResult{ID: id, Revision: 2, OK: true, Digest: target.Digest},
	}
	cards := &singleCallCards{
		states: []plugins.CardState{
			{Cards: []plugins.CardView{{ID: id, Revision: 6}}},
			pending,
			pending,
		},
		apply: pending,
	}
	_, dispatcher := newPluginAuthoringHandlersWithCardsForTest(t, authorHandlerAuthorizer(), drafts, cards)
	makeRequest := func() *ws.Message {
		return makeWSMessage(t, ws.ActionMCPCreatePlugin, map[string]any{
			"requestId": "create-retry", "title": "My view", "recipe": "todo", "source": source,
		})
	}

	first, err := dispatcher.Dispatch(canvasExecutionContext(), makeRequest())
	require.NoError(t, err)
	second, err := dispatcher.Dispatch(canvasExecutionContext(), makeRequest())
	require.NoError(t, err)
	require.Equal(t, ws.MessageTypeResponse, first.Type)
	require.Equal(t, ws.MessageTypeResponse, second.Type)
	require.Equal(t, 1, cards.applyCalls)
	var result struct {
		State string `json:"state"`
	}
	require.NoError(t, json.Unmarshal(second.Payload, &result))
	require.Equal(t, "needs_allow", result.State)
}

func TestCreateHomeCardDraftOnlyKeepsDraftOffHome(t *testing.T) {
	drafts := &singleCallDrafts{
		create: plugins.DraftCreateResult{ID: "chat-0123456789abcdef", Revision: 1, Source: "starter"},
	}
	cards := &singleCallCards{}
	_, dispatcher := newPluginAuthoringHandlersWithCardsForTest(t, authorHandlerAuthorizer(), drafts, cards)
	response, err := dispatcher.Dispatch(canvasExecutionContext(), makeWSMessage(t, ws.ActionMCPCreatePlugin, map[string]any{
		"requestId": "draft-1", "title": "My list", "recipe": "todo", "draftOnly": true,
	}))
	require.NoError(t, err)
	var result struct {
		State string `json:"state"`
		Next  string `json:"next"`
	}
	require.NoError(t, json.Unmarshal(response.Payload, &result))
	require.Equal(t, "not_on_home", result.State)
	require.Equal(t, pluginHomeCardDraftOnlyNext, result.Next)
	require.Empty(t, drafts.checkReq.ID)
	require.Empty(t, cards.applyReq.ID)
}

func TestCheckHomeCardAppliesCleanRevisionUnlessDraftOnly(t *testing.T) {
	const id = "chat-0123456789abcdef"
	for _, draftOnly := range []bool{false, true} {
		t.Run(map[bool]string{false: "auto applies", true: "draft only"}[draftOnly], func(t *testing.T) {
			drafts := &singleCallDrafts{check: plugins.DraftCheckResult{
				ID: id, Revision: 3, BaseSelection: map[bool]uint64{false: 8, true: 0}[draftOnly],
				DraftOnly: draftOnly, AutoApply: !draftOnly, OK: true, Digest: "checked-digest",
			}}
			live := plugins.CardState{Cards: []plugins.CardView{{
				ID: id, Revision: 8,
				Card: &plugins.CardVersion{DraftID: id, DraftRevision: 3, Digest: "checked-digest"},
			}}}
			cards := &singleCallCards{states: []plugins.CardState{{Cards: []plugins.CardView{{ID: id, Revision: 8}}}}, apply: live}
			_, dispatcher := newPluginAuthoringHandlersWithCardsForTest(t, authorHandlerAuthorizer(), drafts, cards)
			payload := map[string]any{
				"requestId": "check-one", "id": id, "baseDraft": 2, "title": "My view",
				"source": "complete source", "draftOnly": draftOnly,
			}
			response, err := dispatcher.Dispatch(canvasExecutionContext(), makeWSMessage(t, ws.ActionMCPCheckPlugin, payload))
			require.NoError(t, err)
			require.Equal(t, draftOnly, drafts.checkReq.DraftOnly)
			if draftOnly {
				require.Zero(t, drafts.checkReq.BaseSelection)
				require.Empty(t, cards.applyReq.ID)
				var result struct {
					Next string `json:"next"`
				}
				require.NoError(t, json.Unmarshal(response.Payload, &result))
				require.Equal(t, pluginHomeCardDraftOnlyNext, result.Next)
				return
			}
			require.Equal(t, plugins.CardApplyRequest{
				RequestID: "check-one:apply", ID: id, Draft: 3, Digest: "checked-digest", BaseSelection: 8,
				AutoApply: true,
			}, cards.applyReq)
			require.Equal(t, uint64(8), drafts.checkReq.BaseSelection)
			var result struct {
				State string `json:"state"`
			}
			require.NoError(t, json.Unmarshal(response.Payload, &result))
			require.Equal(t, "live", result.State)
			var fields map[string]json.RawMessage
			require.NoError(t, json.Unmarshal(response.Payload, &fields))
			require.NotContains(t, fields, "baseSelection")
			require.NotContains(t, fields, "autoApply")
		})
	}
}

func TestCheckHomeCardDoesNotAcceptCallerBaseSelection(t *testing.T) {
	drafts := &singleCallDrafts{}
	_, dispatcher := newPluginAuthoringHandlersWithCardsForTest(t, authorHandlerAuthorizer(), drafts, &singleCallCards{})
	response, err := dispatcher.Dispatch(canvasExecutionContext(), makeWSMessage(t, ws.ActionMCPCheckPlugin, map[string]any{
		"requestId": "check-extra-base", "id": "chat-0123456789abcdef", "baseDraft": 1,
		"title": "My view", "source": "complete source", "baseSelection": 8,
	}))
	require.NoError(t, err)
	var result ws.ErrorPayload
	require.NoError(t, json.Unmarshal(response.Payload, &result))
	require.Equal(t, ws.ErrorCodeBadRequest, result.Code)
	require.Contains(t, result.Message, "unexpected field")
	require.Empty(t, drafts.checkReq.ID)
}

func TestCheckHomeCardRefusesAChangedLiveBase(t *testing.T) {
	const id = "chat-0123456789abcdef"
	drafts := &singleCallDrafts{check: plugins.DraftCheckResult{ID: id, Revision: 3, BaseSelection: 8, OK: true, Digest: "checked-digest", AutoApply: true}}
	cards := &singleCallCards{
		states: []plugins.CardState{
			{Cards: []plugins.CardView{{ID: id, Revision: 8}}},
			{Cards: []plugins.CardView{{ID: id, Revision: 8}}},
		},
		applyErr: &plugins.DraftConflictError{Reason: "the card has changed; list and retry", CurrentRevision: 9},
	}
	_, dispatcher := newPluginAuthoringHandlersWithCardsForTest(t, authorHandlerAuthorizer(), drafts, cards)
	response, err := dispatcher.Dispatch(canvasExecutionContext(), makeWSMessage(t, ws.ActionMCPCheckPlugin, map[string]any{
		"requestId": "check-stale", "id": id, "baseDraft": 2, "title": "My view", "source": "complete source",
	}))
	require.NoError(t, err)
	require.Equal(t, uint64(8), cards.applyReq.BaseSelection)
	var result struct {
		State   string `json:"state"`
		Next    string `json:"next"`
		Message string `json:"message"`
	}
	require.NoError(t, json.Unmarshal(response.Payload, &result))
	require.Equal(t, "not_on_home", result.State)
	require.Equal(t, "The live card changed. Read it again and call check again.", result.Next)
	require.Equal(t, "the card has changed; list and retry", result.Message)
}

func TestCheckHomeCardRefusesRemovedCard(t *testing.T) {
	const id = "chat-0123456789abcdef"
	drafts := &singleCallDrafts{}
	cards := &singleCallCards{
		states: []plugins.CardState{{Cards: []plugins.CardView{{ID: id, Revision: 9, Removed: true, Last: &plugins.CardOutcome{Status: plugins.CardStatusRemoved}}}}},
	}
	_, dispatcher := newPluginAuthoringHandlersWithCardsForTest(t, authorHandlerAuthorizer(), drafts, cards)
	response, err := dispatcher.Dispatch(canvasExecutionContext(), makeWSMessage(t, ws.ActionMCPCheckPlugin, map[string]any{
		"requestId": "check-removed", "id": id, "baseDraft": 2, "title": "My view", "source": "complete source",
	}))
	require.NoError(t, err)
	require.Zero(t, cards.applyCalls)
	require.Zero(t, drafts.checkCalls)
	var result struct {
		State string `json:"state"`
		Next  string `json:"next"`
	}
	require.NoError(t, json.Unmarshal(response.Payload, &result))
	require.Equal(t, "not_on_home", result.State)
	require.Equal(t, pluginHomeCardRemovedCheckNext, result.Next)
}

func TestCheckHomeCardRemovalDuringCheckIsNotApplied(t *testing.T) {
	const id = "chat-0123456789abcdef"
	drafts := &singleCallDrafts{check: plugins.DraftCheckResult{
		ID: id, Revision: 3, BaseSelection: 8, OK: true, Digest: "checked-digest", AutoApply: true,
	}}
	cards := &singleCallCards{states: []plugins.CardState{
		{Cards: []plugins.CardView{{ID: id, Revision: 8, Card: &plugins.CardVersion{DraftID: id, DraftRevision: 2}}}},
		{Cards: []plugins.CardView{{ID: id, Revision: 9, Removed: true, Last: &plugins.CardOutcome{Status: plugins.CardStatusRemoved}}}},
	}}
	_, dispatcher := newPluginAuthoringHandlersWithCardsForTest(t, authorHandlerAuthorizer(), drafts, cards)
	response, err := dispatcher.Dispatch(canvasExecutionContext(), makeWSMessage(t, ws.ActionMCPCheckPlugin, map[string]any{
		"requestId": "remove-during-check", "id": id, "baseDraft": 2, "title": "My view", "source": "complete source",
	}))
	require.NoError(t, err)
	require.Equal(t, 8, int(drafts.checkReq.BaseSelection))
	require.Zero(t, cards.applyCalls)
	var result struct {
		State string `json:"state"`
		Next  string `json:"next"`
	}
	require.NoError(t, json.Unmarshal(response.Payload, &result))
	require.Equal(t, "not_on_home", result.State)
	require.Equal(t, pluginHomeCardRemovedCheckNext, result.Next)
}

func TestCheckHomeCardFailureOnLiveCardExplainsPreviousVersion(t *testing.T) {
	const id = "chat-0123456789abcdef"
	oldVersion := &plugins.CardVersion{DraftID: id, DraftRevision: 1, Digest: "old-digest"}
	for _, tc := range []struct {
		name     string
		check    plugins.DraftCheckResult
		checkErr error
	}{
		{
			name: "diagnostics",
			check: plugins.DraftCheckResult{ID: id, Revision: 2, OK: false, Diagnostics: []plugins.CheckDiagnostic{{
				Code: "bad-jsx", Message: "unknown element", Line: 4, Column: 3,
			}}},
		},
		{name: "checker error", checkErr: errors.New("compiler unavailable")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			drafts := &singleCallDrafts{check: tc.check, checkErr: tc.checkErr}
			cards := &singleCallCards{states: []plugins.CardState{
				{Cards: []plugins.CardView{{ID: id, Revision: 8, Card: oldVersion}}},
				{Cards: []plugins.CardView{{ID: id, Revision: 8, Card: oldVersion}}},
			}}
			_, dispatcher := newPluginAuthoringHandlersWithCardsForTest(t, authorHandlerAuthorizer(), drafts, cards)
			response, err := dispatcher.Dispatch(canvasExecutionContext(), makeWSMessage(t, ws.ActionMCPCheckPlugin, map[string]any{
				"requestId": "check-live-failure", "id": id, "baseDraft": 1, "title": "My view", "source": "broken source",
			}))
			require.NoError(t, err)
			var result struct {
				State string `json:"state"`
				Next  string `json:"next"`
			}
			require.NoError(t, json.Unmarshal(response.Payload, &result))
			require.Equal(t, "not_on_home", result.State)
			require.Equal(t, "The change is not on Home. The previous version is still on Home. Fix the issues and call check again.", result.Next)
			require.Empty(t, cards.applyReq.ID)
		})
	}
}

func TestCreateHomeCardEmptySourceHasOwnError(t *testing.T) {
	drafts := &singleCallDrafts{}
	_, dispatcher := newPluginAuthoringHandlersForTest(t, authorHandlerAuthorizer(), drafts)
	response, err := dispatcher.Dispatch(canvasExecutionContext(), makeWSMessage(t, ws.ActionMCPCreatePlugin, map[string]any{
		"requestId": "empty-source", "title": "My view", "recipe": "todo", "source": "  ",
	}))
	require.NoError(t, err)
	var result struct {
		State   string `json:"state"`
		Next    string `json:"next"`
		Message string `json:"message"`
	}
	require.NoError(t, json.Unmarshal(response.Payload, &result))
	require.Equal(t, "not_on_home", result.State)
	require.Equal(t, "source must not be empty", result.Message)
	require.Equal(t, "Provide non-empty source or omit source to use the starter.", result.Next)
	require.Empty(t, drafts.createReq.Recipe)
}

func TestHomeCardPublicationStates(t *testing.T) {
	const id = "chat-0123456789abcdef"
	target := plugins.CardVersion{DraftID: id, DraftRevision: 3, Digest: "checked-digest"}
	cases := []struct {
		name     string
		state    plugins.CardState
		want     string
		wantNext string
		done     bool
	}{
		{
			name: "needs allow",
			state: plugins.CardState{Cards: []plugins.CardView{{ID: id, Pending: &plugins.CardPendingState{
				Target: target, NeedsApproval: true,
			}}}},
			want: "needs_allow", wantNext: "Press Allow on Home to make the card live.", done: true,
		},
		{
			name: "waiting",
			state: plugins.CardState{Cards: []plugins.CardView{{ID: id, Pending: &plugins.CardPendingState{
				Target: target,
			}}}},
			want: "waiting_for_window", wantNext: "Saved, but no open Kandev window has shown it yet. Ask the user to open Home; if it is not there, call check again.", done: false,
		},
		{
			name:  "live",
			state: plugins.CardState{Cards: []plugins.CardView{{ID: id, Card: &target}}},
			want:  "live", wantNext: "The card is live on Home and ready to use.", done: true,
		},
		{
			name: "failed with previous version",
			state: plugins.CardState{Cards: []plugins.CardView{{ID: id, Card: &plugins.CardVersion{DraftID: id, DraftRevision: 2}, Last: &plugins.CardOutcome{
				Status: plugins.CardStatusFailed, Reason: "compiler rejected TaskRow",
			}}}},
			want: "not_on_home", wantNext: "The card failed: compiler rejected TaskRow. The previous version is still on Home. Fix it and call check again.", done: true,
		},
		{
			name:  "declined",
			state: plugins.CardState{Cards: []plugins.CardView{{ID: id, Last: &plugins.CardOutcome{Status: plugins.CardStatusDeclined}}}},
			want:  "not_on_home", wantNext: "The user chose Not now. Tell them; do not try again unless they ask.", done: true,
		},
		{
			name:  "expired",
			state: plugins.CardState{Cards: []plugins.CardView{{ID: id, Last: &plugins.CardOutcome{Status: plugins.CardStatusExpired}}}},
			want:  "not_on_home", wantNext: "The card was not confirmed in time. Ask the user to open Home; if it is not there, call check again.", done: true,
		},
		{
			name:  "removed never-live card",
			state: plugins.CardState{Leftovers: []plugins.CardView{{ID: id, Removed: true, Last: &plugins.CardOutcome{Status: plugins.CardStatusRemoved}}}},
			want:  "not_on_home", wantNext: pluginHomeCardRemovedCheckNext, done: true,
		},
		{name: "not on home", state: plugins.CardState{}, want: "not_on_home", wantNext: "Not on Home yet. Fix this and call check again.", done: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, next, done := pluginHomeCardPublicationState(tc.state, id, target.DraftRevision, target.Digest)
			require.Equal(t, tc.want, got)
			require.Equal(t, tc.wantNext, next)
			require.Equal(t, tc.done, done)
		})
	}
}

func TestHomeCardWaitReadsFinalStateAtTimeout(t *testing.T) {
	const id = "chat-0123456789abcdef"
	target := plugins.CardVersion{DraftID: id, DraftRevision: 3, Digest: "checked-digest"}
	checked := plugins.DraftCheckResult{ID: id, Revision: target.DraftRevision, Digest: target.Digest}
	initial := plugins.CardState{Cards: []plugins.CardView{{ID: id, Pending: &plugins.CardPendingState{Target: target}}}}
	for _, tc := range []struct {
		name  string
		state plugins.CardState
		want  string
		next  string
	}{
		{
			name:  "confirmed after last poll",
			state: plugins.CardState{Cards: []plugins.CardView{{ID: id, Card: &target}}},
			want:  pluginHomeCardLive, next: pluginHomeCardLiveNext,
		},
		{
			name:  "expired at timeout",
			state: plugins.CardState{Cards: []plugins.CardView{{ID: id, Last: &plugins.CardOutcome{Status: plugins.CardStatusExpired}}}},
			want:  pluginHomeCardNotOnHome, next: pluginHomeCardExpiredNext,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cards := &singleCallCards{states: []plugins.CardState{tc.state}}
			h, _ := newPluginAuthoringHandlersWithCardsForTest(t, authorHandlerAuthorizer(), &singleCallDrafts{}, cards)
			got, next := h.waitForHomeCardWithTimeout(context.Background(), plugins.Author{UserID: "user-a", WorkspaceID: "ws-1"},
				checked, initial, time.Millisecond, time.Hour)
			require.Equal(t, tc.want, got)
			require.Equal(t, tc.next, next)
		})
	}
}

func TestCheckHomeCardKeepsLocatedErrorsAndDoesNotApply(t *testing.T) {
	const id = "chat-0123456789abcdef"
	drafts := &singleCallDrafts{
		check: plugins.DraftCheckResult{ID: id, Revision: 2, OK: false, Diagnostics: []plugins.CheckDiagnostic{{
			Code: "bad-jsx", Message: "unknown element", Line: 4, Column: 3,
		}}},
	}
	cards := &singleCallCards{}
	_, dispatcher := newPluginAuthoringHandlersWithCardsForTest(t, authorHandlerAuthorizer(), drafts, cards)
	response, err := dispatcher.Dispatch(canvasExecutionContext(), makeWSMessage(t, ws.ActionMCPCheckPlugin, map[string]any{
		"requestId": "check-1", "id": id, "baseDraft": 1, "title": "My list", "source": "bad source",
	}))
	require.NoError(t, err)
	var result struct {
		State       string                    `json:"state"`
		Next        string                    `json:"next"`
		Diagnostics []plugins.CheckDiagnostic `json:"diagnostics"`
	}
	require.NoError(t, json.Unmarshal(response.Payload, &result))
	require.Equal(t, "not_on_home", result.State)
	require.Equal(t, "Not on Home yet. Fix this and call check again.", result.Next)
	require.Equal(t, drafts.check.Diagnostics, result.Diagnostics)
	require.Empty(t, cards.applyReq.ID)
}
