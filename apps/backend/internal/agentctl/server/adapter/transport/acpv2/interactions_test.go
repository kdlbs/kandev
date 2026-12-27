package acpv2

import (
	"context"
	"encoding/json"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agentctl/types"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/stretchr/testify/require"
)

func TestWirePermissionRepliesStayWithTheirRequest(t *testing.T) {
	fixture := newWireFixture(t)
	invocations := make(chan *types.PermissionRequest, 2)
	fixture.adapter.SetPermissionHandler(func(ctx context.Context, req *types.PermissionRequest) (*types.PermissionResponse, error) {
		invocations <- req
		if req.Title == "obsolete" {
			<-ctx.Done()
			return nil, ctx.Err()
		}
		return &types.PermissionResponse{OptionID: "approve"}, nil
	})
	fixture.initialize()
	fixture.newSession(fixtureSession)
	done, prompt := fixture.prompt()
	fixture.reply(prompt, map[string]any{"messageId": "user-message"})
	requestPermission := func(id, session, title string) {
		fixture.send(map[string]any{"id": id, "method": "session/request_permission", "params": map[string]any{
			"sessionId": session, "title": title,
			"options": []map[string]any{{"optionId": "approve", "name": "Approve", "kind": "allow_once"}},
		}})
	}
	requestPermission("wrong-id", "wrong-session", "wrong session")
	rejected := fixture.read("")
	require.JSONEq(t, `"wrong-id"`, string(rejected.ID))
	require.JSONEq(t, `{"outcome":{"outcome":"cancelled"}}`, string(rejected.Result))
	requestPermission("old-id", fixtureSession, "obsolete")
	select {
	case request := <-invocations:
		require.Equal(t, "obsolete", request.Title)
	case <-fixture.ctx.Done():
		t.Fatal("permission handler did not receive request")
	}
	fixture.send(map[string]any{"method": "$/cancel_request", "params": map[string]any{"requestId": "old-id"}})
	requestPermission("new-id", fixtureSession, "current")
	for {
		reply := fixture.read("")
		if string(reply.ID) == `"new-id"` {
			require.JSONEq(t, `{"outcome":{"outcome":"selected","optionId":"approve"}}`, string(reply.Result))
			break
		}
		require.JSONEq(t, `"old-id"`, string(reply.ID))
		require.JSONEq(t, `{"outcome":{"outcome":"cancelled"}}`, string(reply.Result))
	}
	fixture.state("running", "")
	fixture.state("idle", "end_turn")
	fixture.event(streams.EventTypeComplete)
	require.NoError(t, fixture.wait(done))
}

func TestWireElicitationReturnsTheOfferedFormValue(t *testing.T) {
	fixture := newWireFixture(t)
	fixture.adapter.SetUserInputRequestHandler(func(_ context.Context, req *types.UserInputRequest) (*types.UserInputResponse, error) {
		if req.ThreadID != fixtureSession || req.ItemID == "" || !req.ScopedCancellation || len(req.Questions) != 1 {
			t.Errorf("unexpected normalized questions: %+v", req)
		}
		if !req.TurnOwned {
			t.Errorf("foreground prompt form was not marked turn-owned: %+v", req)
		}
		return &types.UserInputResponse{Answers: map[string]types.UserInputAnswer{
			"choice": {OptionIDs: []string{"yes"}},
		}}, nil
	})
	fixture.initialize()
	fixture.newSession(fixtureSession)
	done, prompt := fixture.prompt()
	fixture.reply(prompt, map[string]any{"messageId": "user-message"})
	fixture.send(map[string]any{"id": "form-id", "method": "elicitation/create", "params": map[string]any{
		"sessionId": fixtureSession, "mode": "form", "message": "Continue?",
		"requestedSchema": json.RawMessage(`{"type":"object","properties":{"choice":{"type":"string","enum":["yes","no"]}}}`),
	}})
	reply := fixture.read("")
	require.JSONEq(t, `"form-id"`, string(reply.ID))
	require.JSONEq(t, `{"action":"accept","content":{"choice":"yes"}}`, string(reply.Result))
	fixture.state("running", "")
	fixture.state("idle", "end_turn")
	fixture.event(streams.EventTypeComplete)
	require.NoError(t, fixture.wait(done))
}

// @covers AC-AGENTS-ACP-V2-002.2
func TestWireWakePermission(t *testing.T) {
	fixture := newWireFixture(t)
	invocations := make(chan *types.PermissionRequest, 4)
	fixture.adapter.SetPermissionHandler(func(_ context.Context, req *types.PermissionRequest) (*types.PermissionResponse, error) {
		invocations <- req
		if req.Title == "blocked" {
			return &types.PermissionResponse{OptionID: "reject"}, nil
		}
		return &types.PermissionResponse{OptionID: "allow"}, nil
	})
	fixture.initialize()
	fixture.newSession(fixtureSession)

	// Complete the ordinary prompt first. The wake-up request below arrives
	// after its prompt turn has settled.
	done, prompt := fixture.prompt()
	fixture.reply(prompt, map[string]any{"messageId": "parent-user-message"})
	fixture.state("running", "")
	fixture.state("idle", "end_turn")
	fixture.event(streams.EventTypeComplete)
	require.NoError(t, fixture.wait(done))

	requestPermission := func(id, title string) {
		fixture.send(map[string]any{"id": id, "method": "session/request_permission", "params": map[string]any{
			"sessionId": fixtureSession, "title": title,
			"options": []map[string]any{
				{"optionId": "allow", "name": "Allow", "kind": "allow_once"},
				{"optionId": "reject", "name": "Reject", "kind": "reject_once"},
			},
		}})
	}
	awaitInvocation := func(title string) *types.PermissionRequest {
		select {
		case request := <-invocations:
			require.Equal(t, title, request.Title)
			require.Equal(t, fixtureSession, request.SessionID)
			return request
		case <-time.After(2 * time.Second):
			t.Fatalf("permission handler was not invoked for wake-up request %q", title)
			return nil
		}
	}

	// A wake-up may open directly in requires_action and request permission
	// before its tool row exists.
	fixture.state("requires_action", "")
	requestPermission("wake-before-tool", "read")
	awaitInvocation("read")
	reply := fixture.read("")
	require.JSONEq(t, `"wake-before-tool"`, string(reply.ID))
	require.JSONEq(t, `{"outcome":{"outcome":"selected","optionId":"allow"}}`, string(reply.Result))

	// The tool row can arrive later, followed by another request on the same
	// live cycle.
	fixture.update(fixtureSession, map[string]any{
		"sessionUpdate": "tool_call_update", "toolCallId": "read-tool",
		"title": "Read log", "status": "in_progress",
	})
	fixture.event(streams.EventTypeToolCall)
	requestPermission("wake-after-tool", "blocked")
	awaitInvocation("blocked")
	reply = fixture.read("")
	require.JSONEq(t, `"wake-after-tool"`, string(reply.ID))
	require.JSONEq(t, `{"outcome":{"outcome":"selected","optionId":"reject"}}`, string(reply.Result))

	fixture.state("idle", "end_turn")
	requireSyntheticNotificationComplete(t, fixture)
	require.Len(t, invocations, 0)

	// Ordinary foreground prompts keep their existing routing after the wake-up
	// cycle settles.
	done, prompt = fixture.prompt()
	fixture.reply(prompt, map[string]any{"messageId": "next-user-message"})
	fixture.state("running", "")
	fixture.state("idle", "end_turn")
	fixture.event(streams.EventTypeComplete)
	require.NoError(t, fixture.wait(done))
}

func awaitPermissionInvocation(t *testing.T, ch <-chan *types.PermissionRequest, wantTitle string) *types.PermissionRequest {
	t.Helper()
	select {
	case request := <-ch:
		require.Equal(t, wantTitle, request.Title)
		return request
	case <-time.After(2 * time.Second):
		t.Fatalf("permission handler was not invoked for %q", wantTitle)
		return nil
	}
}

func awaitElicitationInvocation(t *testing.T, ch <-chan *types.UserInputRequest, wantPrompt string) *types.UserInputRequest {
	t.Helper()
	select {
	case request := <-ch:
		require.NotEmpty(t, request.Questions)
		require.Equal(t, wantPrompt, request.Questions[0].Prompt)
		return request
	case <-time.After(2 * time.Second):
		t.Fatalf("elicitation handler was not invoked for %q", wantPrompt)
		return nil
	}
}

func readRequestReply(t *testing.T, fixture *wireFixture, wantID string) peerFrame {
	t.Helper()
	reply := fixture.read("")
	require.JSONEq(t, fmt.Sprintf("%q", wantID), string(reply.ID))
	return reply
}

func permissionFrame(id, session, title, toolCallID string) map[string]any {
	subject := map[string]any{"type": "tool_call", "toolCall": map[string]any{"toolCallId": toolCallID, "name": "Bash"}}
	return map[string]any{"id": id, "method": "session/request_permission", "params": map[string]any{
		"sessionId": session, "title": title, "subject": subject,
		"options": []map[string]any{
			{"optionId": "allow", "name": "Allow", "kind": "allow_once"},
			{"optionId": "reject", "name": "Reject", "kind": "reject_once"},
		},
	}}
}

func elicitationFrame(id, session, message string, schema json.RawMessage) map[string]any {
	return map[string]any{"id": id, "method": "elicitation/create", "params": map[string]any{
		"sessionId": session, "mode": "form", "message": message, "requestedSchema": schema,
	}}
}

func choiceSchema() json.RawMessage {
	return json.RawMessage(`{"type":"object","properties":{"choice":{"type":"string","enum":["yes","no"]}}}`)
}

// @covers AC-AGENTS-ACP-V2-002.2
func TestWireWakeElicitation(t *testing.T) {
	fixture := newWireFixture(t)
	fixture.adapter.cfg.PermissionTimeout = 25 * time.Millisecond
	invocations := make(chan *types.UserInputRequest, 4)
	releaseChoose := make(chan struct{})
	fixture.adapter.SetUserInputRequestHandler(func(ctx context.Context, req *types.UserInputRequest) (*types.UserInputResponse, error) {
		invocations <- req
		if req.TurnOwned {
			t.Errorf("agent-started form was unexpectedly marked turn-owned: %+v", req)
		}
		switch req.Questions[0].Prompt {
		case "Choose?":
			<-releaseChoose
			return &types.UserInputResponse{Answers: map[string]types.UserInputAnswer{
				"choice": {OptionIDs: []string{"yes"}},
			}}, nil
		case "Withdraw?":
			<-ctx.Done()
			return nil, ctx.Err()
		default:
			return &types.UserInputResponse{Rejected: true}, nil
		}
	})
	fixture.initialize()
	fixture.newSession(fixtureSession)
	fixture.state("requires_action", "")

	fixture.send(elicitationFrame("form-1", fixtureSession, "Choose?", choiceSchema()))
	first := awaitElicitationInvocation(t, invocations, "Choose?")
	require.Equal(t, fixtureSession, first.ThreadID)
	require.NotEmpty(t, first.ItemID)
	require.True(t, first.ScopedCancellation)
	require.Len(t, first.Questions, 1)

	// Forms have no permission deadline. Answer after the short permission
	// timeout has elapsed.
	select {
	case <-time.After(60 * time.Millisecond):
	case <-fixture.ctx.Done():
		t.Fatal("fixture context expired")
	}
	close(releaseChoose)
	reply := readRequestReply(t, fixture, "form-1")
	require.JSONEq(t, `{"action":"accept","content":{"choice":"yes"}}`, string(reply.Result))

	fixture.send(elicitationFrame("form-2", fixtureSession, "Withdraw?", choiceSchema()))
	awaitElicitationInvocation(t, invocations, "Withdraw?")
	fixture.send(map[string]any{"method": "$/cancel_request", "params": map[string]any{"requestId": "form-2"}})
	reply = readRequestReply(t, fixture, "form-2")
	require.JSONEq(t, `{"action":"cancel"}`, string(reply.Result))

	invalidSchema := json.RawMessage(`{"type":"object","properties":{"choice":{"type":"number"}}}`)
	fixture.send(elicitationFrame("form-3", fixtureSession, "Invalid?", invalidSchema))
	reply = readRequestReply(t, fixture, "form-3")
	require.JSONEq(t, `{"action":"decline"}`, string(reply.Result))
	select {
	case unexpected := <-invocations:
		t.Fatalf("unsupported form reached handler: %+v", unexpected)
	default:
	}

	fixture.state("idle", "end_turn")
	requireSyntheticNotificationComplete(t, fixture)
	fixture.state("idle", "end_turn")
	requireNoAdapterEvent(t, fixture, 100*time.Millisecond)
}

// @covers AC-AGENTS-ACP-V2-002.2
func TestInteractionCancellationReasonPreservesValues(t *testing.T) {
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	expired, expire := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer expire()
	background := context.Background()
	for _, tc := range []struct {
		name                    string
		request, owner, handler context.Context
		want                    string
	}{
		{name: "scope cancelled", request: background, owner: cancelled, handler: background, want: "scope_cancelled"},
		{name: "request withdrawn", request: cancelled, owner: background, handler: background, want: "request_withdrawn"},
		{name: "permission timeout", request: background, owner: background, handler: expired, want: "permission_timeout"},
		{name: "handler cancelled", request: background, owner: background, handler: cancelled, want: "handler_cancelled"},
		{name: "default cancelled", request: background, owner: background, handler: background, want: "cancelled"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, interactionCancellationReason(tc.request, tc.owner, tc.handler))
		})
	}
}

func TestWireWakeFailedOriginFormRecoversWithoutUnownedTurnActivity(t *testing.T) {
	fixture := newWireFixture(t)
	invocations := make(chan *types.UserInputRequest, 2)
	fixture.adapter.SetUserInputRequestHandler(func(_ context.Context, req *types.UserInputRequest) (*types.UserInputResponse, error) {
		invocations <- req
		return nil, fmt.Errorf("delivery origin unavailable")
	})
	fixture.initialize()
	fixture.newSession(fixtureSession)
	fixture.state("requires_action", "")

	fixture.send(elicitationFrame("form-failed-origin", fixtureSession, "Choose?", choiceSchema()))
	request := awaitElicitationInvocation(t, invocations, "Choose?")
	require.False(t, request.TurnOwned)
	require.True(t, request.ScopedCancellation)
	reply := readRequestReply(t, fixture, "form-failed-origin")
	require.JSONEq(t, `{"action":"cancel"}`, string(reply.Result))
	requireNoAdapterEvent(t, fixture, 80*time.Millisecond)

	// The sole form failed before publishing any Kandev turn. Its idle
	// boundary still settles once without inventing output.
	fixture.state("idle", "end_turn")
	requireSyntheticNotificationComplete(t, fixture)
	fixture.state("idle", "end_turn")
	requireNoAdapterEvent(t, fixture, 80*time.Millisecond)

	// A queued successor runs normally after the failed wake cycle.
	done, prompt := fixture.prompt()
	fixture.reply(prompt, map[string]any{"messageId": "successor-user-message"})
	fixture.state("running", "")
	fixture.chunk(fixtureSession, "successor-answer", "successor output")
	chunk := fixture.event(streams.EventTypeMessageChunk)
	require.Equal(t, "successor output", chunk.Text)
	require.EqualValues(t, 27, chunk.PromptGeneration)
	fixture.state("idle", "end_turn")
	complete := fixture.event(streams.EventTypeComplete)
	require.EqualValues(t, 27, complete.PromptGeneration)
	require.NoError(t, fixture.wait(done))
}

// @covers AC-AGENTS-ACP-V2-002.2
func TestWireWakeIsolation(t *testing.T) {
	t.Run("withdraw sibling and keep ordinary send queued", func(t *testing.T) {
		fixture := newWireFixture(t)
		invocations := make(chan *types.PermissionRequest, 4)
		releaseSecond := make(chan struct{})
		fixture.adapter.SetPermissionHandler(func(ctx context.Context, req *types.PermissionRequest) (*types.PermissionResponse, error) {
			invocations <- req
			switch req.Title {
			case "first":
				<-ctx.Done()
				return nil, ctx.Err()
			case "second":
				<-releaseSecond
				return &types.PermissionResponse{OptionID: "allow"}, nil
			default:
				return &types.PermissionResponse{OptionID: "reject"}, nil
			}
		})
		fixture.initialize()
		fixture.newSession(fixtureSession)
		fixture.state("running", "")

		fixture.send(permissionFrame("first-id", fixtureSession, "first", "tool-1"))
		awaitPermissionInvocation(t, invocations, "first")
		fixture.send(permissionFrame("second-id", fixtureSession, "second", "tool-2"))
		awaitPermissionInvocation(t, invocations, "second")

		fixture.send(map[string]any{"method": "$/cancel_request", "params": map[string]any{"requestId": "first-id"}})
		reply := readRequestReply(t, fixture, "first-id")
		require.JSONEq(t, `{"outcome":{"outcome":"cancelled"}}`, string(reply.Result))

		// A normal follow-up must stay queued while the sibling request remains
		// live; admission returns a distinct deferral without sending
		// session/prompt.
		promptErr := fixture.adapter.Prompt(fixture.ctx, "queued follow-up", nil, 28)
		require.ErrorIs(t, promptErr, streams.ErrPromptAdmissionDeferred)

		close(releaseSecond)
		reply = readRequestReply(t, fixture, "second-id")
		require.JSONEq(t, `{"outcome":{"outcome":"selected","optionId":"allow"}}`, string(reply.Result))
		require.Empty(t, invocations)

		fixture.state("idle", "end_turn")
		requireSyntheticNotificationComplete(t, fixture)
		requireNoAdapterEvent(t, fixture, 100*time.Millisecond)
	})

	t.Run("explicit interrupt isolates late answers and successor reuse", func(t *testing.T) {
		fixture := newWireFixture(t)
		var calls atomic.Int32
		invocations := make(chan string, 4)
		releaseOld := make(chan struct{})
		oldReturned := make(chan struct{})
		fixture.adapter.SetPermissionHandler(func(_ context.Context, req *types.PermissionRequest) (*types.PermissionResponse, error) {
			n := calls.Add(1)
			invocations <- fmt.Sprintf("%s:%d", req.Title, n)
			if n == 1 {
				<-releaseOld
				close(oldReturned)
				return &types.PermissionResponse{OptionID: "allow"}, nil
			}
			return &types.PermissionResponse{OptionID: "reject"}, nil
		})
		fixture.initialize()
		fixture.newSession(fixtureSession)
		fixture.state("requires_action", "")
		fixture.send(permissionFrame("same-id", fixtureSession, "read", "same-tool"))
		require.Equal(t, "read:1", <-invocations)

		cancelled := asyncCall(func() error { return fixture.adapter.Cancel(fixture.ctx) })
		var notification, reply peerFrame
		for range 2 {
			var frame peerFrame
			require.NoError(t, fixture.decoder.Decode(&frame))
			switch frame.Method {
			case "session/cancel":
				require.Empty(t, notification.Method, "duplicate cancel notification")
				notification = frame
			case "":
				require.JSONEq(t, `"same-id"`, string(frame.ID))
				require.JSONEq(t, `{"outcome":{"outcome":"cancelled"}}`, string(frame.Result))
				require.Empty(t, reply.ID, "duplicate permission reply")
				reply = frame
			default:
				require.FailNow(t, "unexpected frame", "frame=%+v", frame)
			}
		}
		require.NotEmpty(t, notification.Method)
		require.Empty(t, notification.ID)
		require.Equal(t, fixtureSession, notification.Params["sessionId"])
		require.NotEmpty(t, reply.ID)
		require.NoError(t, fixture.wait(cancelled))

		// New callbacks from the interrupted cycle are rejected until idle.
		fixture.send(permissionFrame("blocked-id", fixtureSession, "blocked", "same-tool"))
		reply = readRequestReply(t, fixture, "blocked-id")
		require.JSONEq(t, `{"outcome":{"outcome":"cancelled"}}`, string(reply.Result))
		require.Equal(t, int32(1), calls.Load())

		// Releasing the old handler after interruption cannot produce a reply.
		close(releaseOld)
		<-oldReturned

		fixture.state("idle", "end_turn")
		requireSyntheticNotificationComplete(t, fixture)

		// A later cycle reusing the same request, session, and tool IDs gets a
		// fresh decision rather than the released old approval.
		fixture.state("running", "")
		fixture.send(permissionFrame("same-id", fixtureSession, "read", "same-tool"))
		require.Equal(t, "read:2", <-invocations)
		reply = readRequestReply(t, fixture, "same-id")
		require.JSONEq(t, `{"outcome":{"outcome":"selected","optionId":"reject"}}`, string(reply.Result))
		require.Equal(t, int32(2), calls.Load())
		fixture.state("idle", "end_turn")
		requireSyntheticNotificationComplete(t, fixture)
	})

	t.Run("requests replay background and foreign IDs cannot own a cycle", func(t *testing.T) {
		fixture := newWireFixture(t)
		var calls atomic.Int32
		invocations := make(chan *types.PermissionRequest, 4)
		fixture.adapter.SetPermissionHandler(func(_ context.Context, req *types.PermissionRequest) (*types.PermissionResponse, error) {
			calls.Add(1)
			invocations <- req
			return &types.PermissionResponse{OptionID: "allow"}, nil
		})
		fixture.initialize()
		fixture.newSession(fixtureSession)

		// Requests, terminal output, and child events before a fresh live root
		// state cannot establish ownership.
		fixture.send(permissionFrame("no-owner-id", fixtureSession, "no owner", "tool-0"))
		reply := readRequestReply(t, fixture, "no-owner-id")
		require.JSONEq(t, `{"outcome":{"outcome":"cancelled"}}`, string(reply.Result))
		addBackgroundTerminal(fixture, "terminal-before")
		addBackgroundChild(fixture, "child-before", "child-launch-before")
		fixture.send(permissionFrame("still-no-owner", fixtureSession, "still no owner", "tool-1"))
		reply = readRequestReply(t, fixture, "still-no-owner")
		require.JSONEq(t, `{"outcome":{"outcome":"cancelled"}}`, string(reply.Result))

		fixture.state("running", "")
		fixture.send(permissionFrame("foreign-id", "foreign-session", "foreign", "tool-2"))
		reply = readRequestReply(t, fixture, "foreign-id")
		require.JSONEq(t, `{"outcome":{"outcome":"cancelled"}}`, string(reply.Result))

		fixture.update(fixtureSession, map[string]any{
			"sessionUpdate": "tool_call_update", "toolCallId": "child-launch",
			"title": "Spawn child", "status": "completed",
			"content": []any{map[string]any{"type": "session", "sessionId": "child-known"}},
		})
		fixture.event(streams.EventTypeToolCall)
		fixture.send(permissionFrame("child-id", "child-known", "child request", "tool-3"))
		request := awaitPermissionInvocation(t, invocations, "child request")
		require.Equal(t, fixtureSession, request.SessionID)
		reply = readRequestReply(t, fixture, "child-id")
		require.JSONEq(t, `{"outcome":{"outcome":"selected","optionId":"allow"}}`, string(reply.Result))
		require.Equal(t, int32(1), calls.Load())

		fixture.state("idle", "end_turn")
		requireSyntheticNotificationComplete(t, fixture)
		requireNoAdapterEvent(t, fixture, 100*time.Millisecond)
	})

	t.Run("successful reset retires the old cycle", func(t *testing.T) {
		fixture := newWireFixture(t)
		invocations := make(chan *types.PermissionRequest, 4)
		releaseOld := make(chan struct{})
		oldReturned := make(chan struct{})
		fixture.adapter.SetPermissionHandler(func(_ context.Context, req *types.PermissionRequest) (*types.PermissionResponse, error) {
			invocations <- req
			<-releaseOld
			close(oldReturned)
			return &types.PermissionResponse{OptionID: "allow"}, nil
		})
		fixture.initialize()
		fixture.newSession(fixtureSession)
		fixture.state("running", "")
		fixture.send(permissionFrame("before-reset", fixtureSession, "before reset", "tool-1"))
		awaitPermissionInvocation(t, invocations, "before reset")

		reset := asyncCall(func() error {
			_, err := fixture.adapter.ResetSession(fixture.ctx, nil)
			return err
		})
		request := fixture.read("session/new")
		fixture.reply(request, map[string]any{"sessionId": "native-session-2"})
		var pendingReply *peerFrame
		for {
			var frame peerFrame
			require.NoError(t, fixture.decoder.Decode(&frame))
			if frame.Method == "session/close" {
				fixture.reply(frame, map[string]any{})
				break
			}
			require.Empty(t, frame.Method, "unexpected request while resetting: %+v", frame)
			require.JSONEq(t, `"before-reset"`, string(frame.ID))
			pendingReply = &frame
		}
		require.NoError(t, fixture.wait(reset))
		if pendingReply == nil {
			pendingReply = new(peerFrame)
			require.NoError(t, fixture.decoder.Decode(pendingReply))
		}
		require.JSONEq(t, `"before-reset"`, string(pendingReply.ID))
		require.JSONEq(t, `{"outcome":{"outcome":"cancelled"}}`, string(pendingReply.Result))

		close(releaseOld)
		<-oldReturned
		fixture.send(permissionFrame("old-session", fixtureSession, "old session", "tool-2"))
		reply := readRequestReply(t, fixture, "old-session")
		require.JSONEq(t, `{"outcome":{"outcome":"cancelled"}}`, string(reply.Result))
		fixture.send(permissionFrame("new-without-cycle", "native-session-2", "new without cycle", "tool-3"))
		reply = readRequestReply(t, fixture, "new-without-cycle")
		require.JSONEq(t, `{"outcome":{"outcome":"cancelled"}}`, string(reply.Result))
		require.Empty(t, invocations)
	})

	t.Run("close and connection loss retire the cycle", func(t *testing.T) {
		for _, connectionLoss := range []bool{false, true} {
			name := map[bool]string{false: "close", true: "connection-loss"}[connectionLoss]
			t.Run(name, func(t *testing.T) {
				fixture := newWireFixture(t)
				invocations := make(chan *types.PermissionRequest, 4)
				cancelledHandler := make(chan struct{}, 2)
				releaseOld := make(chan struct{})
				fixture.adapter.SetPermissionHandler(func(ctx context.Context, req *types.PermissionRequest) (*types.PermissionResponse, error) {
					invocations <- req
					if connectionLoss {
						<-ctx.Done()
						cancelledHandler <- struct{}{}
						return nil, ctx.Err()
					}
					<-releaseOld
					return &types.PermissionResponse{OptionID: "allow"}, nil
				})
				fixture.initialize()
				fixture.newSession(fixtureSession)
				fixture.state("running", "")
				fixture.send(permissionFrame("pending", fixtureSession, "pending", "tool-1"))
				awaitPermissionInvocation(t, invocations, "pending")
				if connectionLoss {
					require.NoError(t, fixture.peer.Close())
					select {
					case <-cancelledHandler:
					case <-time.After(2 * time.Second):
						t.Fatal("connection loss did not cancel the pending interaction")
					}
					return
				}
				require.NoError(t, fixture.adapter.Close())
				reply := readRequestReply(t, fixture, "pending")
				require.JSONEq(t, `{"outcome":{"outcome":"cancelled"}}`, string(reply.Result))
				close(releaseOld)
			})
		}
	})
}

// @covers AC-AGENTS-ACP-V2-002.2
func TestWireWakeTimeout(t *testing.T) {
	fixture := newWireFixture(t)
	fixture.adapter.cfg.PermissionTimeout = 40 * time.Millisecond
	permissionInvocations := make(chan *types.PermissionRequest, 2)
	formInvocations := make(chan *types.UserInputRequest, 2)
	releasePermission := make(chan struct{})
	permissionReturned := make(chan struct{})
	answerForm := make(chan struct{})
	fixture.adapter.SetPermissionHandler(func(_ context.Context, req *types.PermissionRequest) (*types.PermissionResponse, error) {
		permissionInvocations <- req
		<-releasePermission
		close(permissionReturned)
		return &types.PermissionResponse{OptionID: "allow"}, nil
	})
	fixture.adapter.SetUserInputRequestHandler(func(_ context.Context, req *types.UserInputRequest) (*types.UserInputResponse, error) {
		formInvocations <- req
		<-answerForm
		return &types.UserInputResponse{Answers: map[string]types.UserInputAnswer{
			"choice": {OptionIDs: []string{"yes"}},
		}}, nil
	})
	fixture.initialize()
	fixture.newSession(fixtureSession)
	fixture.state("running", "")

	fixture.send(permissionFrame("permission-timeout", fixtureSession, "timed", "tool-1"))
	awaitPermissionInvocation(t, permissionInvocations, "timed")
	fixture.send(elicitationFrame("form-timeout", fixtureSession, "Continue?", choiceSchema()))
	awaitElicitationInvocation(t, formInvocations, "Continue?")

	reply := readRequestReply(t, fixture, "permission-timeout")
	require.JSONEq(t, `{"outcome":{"outcome":"cancelled"}}`, string(reply.Result))
	requireNoAdapterEvent(t, fixture, 100*time.Millisecond)

	// A late handler approval is ignored, and the form remains answerable.
	close(releasePermission)
	<-permissionReturned
	close(answerForm)
	reply = readRequestReply(t, fixture, "form-timeout")
	require.JSONEq(t, `{"action":"accept","content":{"choice":"yes"}}`, string(reply.Result))

	fixture.state("idle", "end_turn")
	requireSyntheticNotificationComplete(t, fixture)
	fixture.state("idle", "end_turn")
	requireNoAdapterEvent(t, fixture, 100*time.Millisecond)
}
