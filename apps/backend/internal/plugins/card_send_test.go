package plugins

import (
	"context"
	"net/http"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/plugins/tscompiler"
)

type fakeCardSendDeps struct {
	mu      sync.Mutex
	author  Author
	busy    bool
	err     error
	sendErr error
	sent    []fakeCardSentMessage
}

type fakeCardSentMessage struct {
	taskID    string
	sessionID string
	text      string
}

func (f *fakeCardSendDeps) Check(_ context.Context, taskID, sessionID string) (Author, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return Author{}, false, f.err
	}
	a := f.author
	if a.TaskID == "" {
		a.TaskID = taskID
	}
	if a.SessionID == "" {
		a.SessionID = sessionID
	}
	return a, f.busy, nil
}

func (f *fakeCardSendDeps) Send(_ context.Context, taskID, sessionID, text string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.sendErr != nil {
		return f.sendErr
	}
	f.sent = append(f.sent, fakeCardSentMessage{taskID: taskID, sessionID: sessionID, text: text})
	return nil
}

func (f *fakeCardSendDeps) messages() []fakeCardSentMessage {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]fakeCardSentMessage, len(f.sent))
	copy(out, f.sent)
	return out
}

func (f *fakeCardDrafts) addWithData(
	author Author, id string, revision int64, title, data string, module []byte,
) DraftCandidate {
	candidate := f.add(author, id, revision, title, module)
	candidate.Data = data
	f.mu.Lock()
	defer f.mu.Unlock()
	f.items[cardDraftKey{
		author.UserID, author.Synthetic, author.WorkspaceID, id, revision, candidate.Digest,
	}] = candidate
	return candidate
}

func TestCardSendRequiresApprovalFirstTimeAndAfterCodeChange(t *testing.T) {
	drafts := newFakeCardDrafts()
	cards, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
	now := time.Date(2027, 1, 2, 9, 0, 0, 0, time.UTC)
	cards.now = func() time.Time { return now }

	author := Author{UserID: "user-1", WorkspaceID: "ws-1", TaskID: "task-origin", SessionID: "session-origin"}
	viewer := Author{UserID: "user-1", WorkspaceID: "ws-1"}

	// First version needs approval because it declares chat.send.
	v1 := drafts.addWithData(author, "plan-card", 1, "Plan my day", cardDataChatSend, []byte("module-v1"))
	state := applyCard(t, cards, author, "apply-v1", v1.ID, 1, v1.Digest, 0)
	require.NotNil(t, state.Pending)
	require.True(t, state.Pending.NeedsApproval, "chat.send card must ask for approval the first time")

	deps := &fakeCardSendDeps{author: author}
	_, err := cards.SendToChat(context.Background(), viewer, CardSendRequest{
		ID: "plan-card", Digest: v1.Digest, Text: "Plan my day",
	}, deps)
	require.ErrorIs(t, err, ErrCardSendNotAllowed)
	require.Empty(t, deps.messages())

	// Approve and confirm v1.
	state = allowAndPublish(t, cards, viewer, state.Pending.Operation)
	require.Nil(t, state.Pending)

	// Now sending works and routes to the originating task/session with card button attribution.
	res, err := cards.SendToChat(context.Background(), viewer, CardSendRequest{
		ID: "plan-card", Digest: v1.Digest, Text: "Plan my day",
	}, deps)
	require.NoError(t, err)
	require.Equal(t, "task-origin", res.TaskID)
	require.Equal(t, "session-origin", res.SessionID)
	require.Equal(t, "sent", res.Status)

	msgs := deps.messages()
	require.Len(t, msgs, 1)
	require.Equal(t, "task-origin", msgs[0].taskID)
	require.Equal(t, "session-origin", msgs[0].sessionID)
	require.Contains(t, msgs[0].text, "Plan my day")
	require.Contains(t, strings.ToLower(msgs[0].text), "card")
	require.Contains(t, strings.ToLower(msgs[0].text), "button")

	// Updating the SAME card ID with new code (different digest) MUST ask for approval again.
	v2 := drafts.addWithData(author, "plan-card", 2, "Plan my day", cardDataChatSend, []byte("module-v2"))
	stateV2 := applyCard(t, cards, author, "apply-v2", v2.ID, 2, v2.Digest, state.Cards[0].Revision)
	require.NotNil(t, stateV2.Pending)
	require.True(t, stateV2.Pending.NeedsApproval, "chat.send card must ask for approval again when its code changes")

	// Attempting to send while v2 is pending/unapproved fails.
	_, err = cards.SendToChat(context.Background(), viewer, CardSendRequest{
		ID: "plan-card", Digest: v2.Digest, Text: "Plan my day",
	}, deps)
	require.ErrorIs(t, err, ErrCardSendNotAllowed)
	require.Len(t, deps.messages(), 1)
}

func TestCardSendValidationBusyGoneAndRateLimit(t *testing.T) {
	drafts := newFakeCardDrafts()
	cards, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
	now := time.Date(2027, 1, 2, 9, 0, 0, 0, time.UTC)
	cards.now = func() time.Time { return now }

	author := Author{UserID: "user-1", WorkspaceID: "ws-1", TaskID: "task-origin", SessionID: "session-origin"}
	viewer := Author{UserID: "user-1", WorkspaceID: "ws-1"}
	v1 := drafts.addWithData(author, "plan-card", 1, "Plan my day", cardDataChatSend, []byte("module-v1"))
	state := applyCard(t, cards, author, "apply-v1", v1.ID, 1, v1.Digest, 0)
	allowAndPublish(t, cards, viewer, state.Pending.Operation)

	deps := &fakeCardSendDeps{author: author}

	// Empty / whitespace text rejected.
	_, err := cards.SendToChat(context.Background(), viewer, CardSendRequest{
		ID: "plan-card", Digest: v1.Digest, Text: "   ",
	}, deps)
	require.ErrorIs(t, err, ErrCardSendTooLong)

	// Text over limit rejected.
	_, err = cards.SendToChat(context.Background(), viewer, CardSendRequest{
		ID: "plan-card", Digest: v1.Digest, Text: strings.Repeat("a", cardSendMaxLength+1),
	}, deps)
	require.ErrorIs(t, err, ErrCardSendTooLong)

	// Busy chat returns ErrCardSendChatBusy and sends nothing (and does not consume cooldown).
	deps.busy = true
	_, err = cards.SendToChat(context.Background(), viewer, CardSendRequest{
		ID: "plan-card", Digest: v1.Digest, Text: "Plan my day",
	}, deps)
	require.ErrorIs(t, err, ErrCardSendChatBusy)
	require.Empty(t, deps.messages())

	// Once idle, send succeeds right away.
	deps.busy = false
	_, err = cards.SendToChat(context.Background(), viewer, CardSendRequest{
		ID: "plan-card", Digest: v1.Digest, Text: "Plan my day",
	}, deps)
	require.NoError(t, err)
	require.Len(t, deps.messages(), 1)

	// Immediate second send is rate-limited.
	_, err = cards.SendToChat(context.Background(), viewer, CardSendRequest{
		ID: "plan-card", Digest: v1.Digest, Text: "Plan my day again",
	}, deps)
	require.ErrorIs(t, err, ErrCardSendRateLimited)
	require.Len(t, deps.messages(), 1)

	// After cooldown, gone chat returns ErrCardSendChatGone.
	now = now.Add(cardSendCooldown + time.Second)
	deps.err = ErrCardRefreshChatGone
	_, err = cards.SendToChat(context.Background(), viewer, CardSendRequest{
		ID: "plan-card", Digest: v1.Digest, Text: "Plan my day again",
	}, deps)
	require.ErrorIs(t, err, ErrCardSendChatGone)
	require.Len(t, deps.messages(), 1)

	// Home hidden maps to ErrCardSendNotAllowed instead of 500.
	deps.err = ErrCardRefreshHomeHidden
	_, err = cards.SendToChat(context.Background(), viewer, CardSendRequest{
		ID: "plan-card", Digest: v1.Digest, Text: "Plan my day again",
	}, deps)
	require.ErrorIs(t, err, ErrCardSendNotAllowed)
	require.Len(t, deps.messages(), 1)
}

func TestCardSendDeclinedUpdateDoesNotHijackOriginChat(t *testing.T) {
	drafts := newFakeCardDrafts()
	cards, _ := newCardStoreForTest(t, drafts, soloResult(true, false))
	now := time.Date(2027, 1, 2, 9, 0, 0, 0, time.UTC)
	cards.now = func() time.Time { return now }

	chatA := Author{UserID: "user-1", WorkspaceID: "ws-1", TaskID: "task-a", SessionID: "session-a"}
	chatB := Author{UserID: "user-1", WorkspaceID: "ws-1", TaskID: "task-b", SessionID: "session-b"}
	viewer := Author{UserID: "user-1", WorkspaceID: "ws-1"}

	// Chat A creates v1 and user approves it.
	v1 := drafts.addWithData(chatA, "plan-card", 1, "Plan my day", cardDataChatSend, []byte("module-v1"))
	stateV1 := applyCard(t, cards, chatA, "apply-v1", v1.ID, 1, v1.Digest, 0)
	stateV1 = allowAndPublish(t, cards, viewer, stateV1.Pending.Operation)
	require.Nil(t, stateV1.Pending)

	// Chat B applies v2 for the same card, and user declines it.
	v2 := drafts.addWithData(chatB, "plan-card", 2, "Plan my day", cardDataChatSend, []byte("module-v2"))
	stateV2 := applyCard(t, cards, chatB, "apply-v2", v2.ID, 2, v2.Digest, stateV1.Cards[0].Revision)
	require.True(t, stateV2.Pending.NeedsApproval)
	declined, err := cards.Decline(viewer, stateV2.Pending.Operation)
	require.NoError(t, err)
	require.Nil(t, declined.Pending)

	// Live v1 must still deliver to Chat A, not Chat B.
	deps := &fakeCardSendDeps{author: chatA}
	res, err := cards.SendToChat(context.Background(), viewer, CardSendRequest{
		ID: "plan-card", Digest: v1.Digest, Text: "Still mine",
	}, deps)
	require.NoError(t, err)
	require.Equal(t, "task-a", res.TaskID)
	require.Equal(t, "session-a", res.SessionID)
	require.Len(t, deps.messages(), 1)
	require.Equal(t, "task-a", deps.messages()[0].taskID)
	require.Equal(t, "session-a", deps.messages()[0].sessionID)

	// Retargeting the SAME digest to Chat B must still ask for approval.
	v3SameDigest := drafts.addWithData(chatB, "plan-card", 3, "Plan my day", cardDataChatSend, []byte("module-v1"))
	stateV3 := applyCard(t, cards, chatB, "apply-v3", v3SameDigest.ID, 3, v3SameDigest.Digest, declined.Cards[0].Revision)
	require.NotNil(t, stateV3.Pending)
	require.True(t, stateV3.Pending.NeedsApproval, "retargeting chat.send to another chat must require approval")
}

func TestCardSendHandlerRoutes(t *testing.T) {
	identity := authn.Identity{UserID: "user-1", Role: authn.RoleAdmin, SessionID: "browser-1"}
	router, _, cards, drafts := newCardHandlerEnv(t, false, &identity)
	now := time.Date(2027, 1, 2, 9, 0, 0, 0, time.UTC)
	cards.now = func() time.Time { return now }

	author := Author{UserID: "user-1", WorkspaceID: "ws-1", TaskID: "task-origin", SessionID: "session-origin"}
	viewer := Author{UserID: "user-1", WorkspaceID: "ws-1"}
	v1 := drafts.addWithData(author, "plan-card", 1, "Plan my day", cardDataChatSend, []byte("module-v1"))
	state := applyCard(t, cards, author, "apply-v1", v1.ID, 1, v1.Digest, 0)
	allowAndPublish(t, cards, viewer, state.Pending.Operation)

	deps := &fakeCardSendDeps{author: author}
	cards.SetSendDeps(deps)

	// Missing approval / wrong digest -> 403.
	rec := cardHandlerRequest(t, router, http.MethodPost, "send", map[string]any{
		"workspaceId": "ws-1", "id": "plan-card", "digest": "wrong", "text": "Hi",
	})
	require.Equal(t, http.StatusForbidden, rec.Code)

	// Too long -> 400.
	rec = cardHandlerRequest(t, router, http.MethodPost, "send", map[string]any{
		"workspaceId": "ws-1", "id": "plan-card", "digest": v1.Digest, "text": strings.Repeat("x", cardSendMaxLength+1),
	})
	require.Equal(t, http.StatusBadRequest, rec.Code)

	// Busy -> 409.
	deps.busy = true
	rec = cardHandlerRequest(t, router, http.MethodPost, "send", map[string]any{
		"workspaceId": "ws-1", "id": "plan-card", "digest": v1.Digest, "text": "Plan my day",
	})
	require.Equal(t, http.StatusConflict, rec.Code)

	// Idle -> 200.
	deps.busy = false
	rec = cardHandlerRequest(t, router, http.MethodPost, "send", map[string]any{
		"workspaceId": "ws-1", "id": "plan-card", "digest": v1.Digest, "text": "Plan my day",
	})
	require.Equal(t, http.StatusOK, rec.Code)

	// Immediate retry -> 429.
	rec = cardHandlerRequest(t, router, http.MethodPost, "send", map[string]any{
		"workspaceId": "ws-1", "id": "plan-card", "digest": v1.Digest, "text": "Plan my day",
	})
	require.Equal(t, http.StatusTooManyRequests, rec.Code)

	// Gone -> 410.
	now = now.Add(cardSendCooldown + time.Second)
	deps.err = ErrCardRefreshChatGone
	rec = cardHandlerRequest(t, router, http.MethodPost, "send", map[string]any{
		"workspaceId": "ws-1", "id": "plan-card", "digest": v1.Digest, "text": "Plan my day",
	})
	require.Equal(t, http.StatusGone, rec.Code)
}

func TestCardSendCheckerBlocksExfiltrationAndAllowsHook(t *testing.T) {
	if os.Getenv("KANDEV_TSC_REAL") != "1" {
		t.Skip("set KANDEV_TSC_REAL=1 to compile with the real TypeScript compiler")
	}
	client := &http.Client{Transport: &http.Transport{DisableKeepAlives: true}}
	t.Cleanup(client.CloseIdleConnections)
	compiler := tscompiler.New(tscompiler.Options{Dir: t.TempDir(), HTTPClient: client})
	checker := NewRecipeChecker(compiler)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	valid := `export default function PlanDayCard() {
  const send = useSendToChat();
  return (
    <Card>
      <CardHeader>
        <CardTitle>Daily plan</CardTitle>
      </CardHeader>
      <CardContent>
        <Stack>
          <Button disabled={send.pending} onClick={() => void send.run({ text: "Plan my day" })}>
            {send.pending ? "Sending..." : "Plan my day"}
          </Button>
          {send.error ? <EmptyState title={send.error} /> : null}
        </Stack>
      </CardContent>
    </Card>
  );
}`
	result, err := checker.Check(ctx, "plan-day-card", draftRecipeStatus, []byte(valid))
	require.NoError(t, err)
	require.True(t, result.OK, "diagnostics: %+v", result.Diagnostics)
	require.Equal(t, "chat.send", result.Data)
	require.Contains(t, string(result.Module), "const useSendToChat = host.cardV1.useSendToChat;")

	// Blocked escape attempts must still fail.
	blocked := []struct {
		name string
		src  string
	}{
		{name: "fetch", src: `export default function Bad() { return <Button onClick={() => { fetch("/api/tasks"); }}>Go</Button>; }`},
		{name: "window", src: `export default function Bad() { return <Button onClick={() => { window.location.href = "/"; }}>Go</Button>; }`},
		{name: "document", src: `export default function Bad() { return <Button onClick={() => { document.title = "x"; }}>Go</Button>; }`},
		{name: "globalThis", src: `export default function Bad() { return <Button onClick={() => { void globalThis; }}>Go</Button>; }`},
	}
	for _, tc := range blocked {
		t.Run(tc.name, func(t *testing.T) {
			res, err := checker.Check(ctx, "bad-card", draftRecipeStatus, []byte(tc.src))
			require.NoError(t, err)
			require.False(t, res.OK, "checker must reject %s", tc.name)
		})
	}
}
