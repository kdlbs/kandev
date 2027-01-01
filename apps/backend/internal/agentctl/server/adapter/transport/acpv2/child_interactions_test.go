package acpv2

import (
	"context"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agentctl/types"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/stretchr/testify/require"
)

const (
	permissionAllowed   = `{"outcome":{"outcome":"selected","optionId":"allow"}}`
	permissionCancelled = `{"outcome":{"outcome":"cancelled"}}`
)

// childPermissionFixture starts a foreground turn that launched "child" in the
// background. A request titled "hold" waits until release is closed.
type childPermissionFixture struct {
	*wireFixture
	invocations chan *types.PermissionRequest
	release     chan struct{}
	done        <-chan error
}

func newChildPermissionFixture(t *testing.T) *childPermissionFixture {
	t.Helper()
	f := &childPermissionFixture{
		wireFixture: newWireFixture(t),
		invocations: make(chan *types.PermissionRequest, 8),
		release:     make(chan struct{}),
	}
	f.adapter.SetPermissionHandler(func(ctx context.Context, req *types.PermissionRequest) (*types.PermissionResponse, error) {
		f.invocations <- req
		if req.Title == "hold" {
			select {
			case <-f.release:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		return &types.PermissionResponse{OptionID: "allow"}, nil
	})
	f.initialize()
	f.newSession(fixtureSession)
	done, prompt := f.prompt()
	f.done = done
	f.reply(prompt, map[string]any{"messageId": "user-message"})
	f.rootState("running", "", "child")
	addBackgroundChild(f.wireFixture, "child", "child-launch")
	return f
}

func (f *childPermissionFixture) rootState(state, reason string, children ...string) {
	f.t.Helper()
	background := make([]any, 0, len(children))
	for _, child := range children {
		background = append(background, map[string]any{"type": "subagent", "sessionId": child})
	}
	update := map[string]any{"sessionUpdate": "state_update", "state": state, "background": background}
	if reason != "" {
		update["stopReason"] = reason
	}
	f.update(fixtureSession, update)
}

func (f *childPermissionFixture) endForeground(children ...string) {
	f.t.Helper()
	f.rootState("idle", "end_turn", children...)
	f.event(streams.EventTypeComplete)
	require.NoError(f.t, f.wait(f.done))
}

func (f *childPermissionFixture) requireReply(session, id, want string) {
	f.t.Helper()
	f.send(permissionFrame(id, session, id, "tool-"+id))
	require.JSONEq(f.t, want, string(readRequestReply(f.t, f.wireFixture, id).Result))
}

// @covers AC-AGENTS-ACP-V2-002.7
func TestWireBackgroundChildPermissions(t *testing.T) {
	t.Run("idle root reaches the handler without opening a turn", func(t *testing.T) {
		f := newChildPermissionFixture(t)
		f.endForeground("child")
		f.requireReply("child", "read", permissionAllowed)
		request := awaitPermissionInvocation(t, f.invocations, "read")
		require.True(t, request.Background)
		require.Equal(t, entityID(fixtureSession, "child-launch"), request.ParentToolCallID)
		require.Equal(t, fixtureSession, request.SessionID)

		// Nothing foreground happened, so a bare idle settles nothing.
		f.rootState("idle", "end_turn", "child")
		requireNoAdapterEvent(t, f.wireFixture, 80*time.Millisecond)
	})

	t.Run("pending request survives the foreground turn and the next prompt", func(t *testing.T) {
		f := newChildPermissionFixture(t)
		f.send(permissionFrame("held", "child", "hold", "tool-1"))
		awaitPermissionInvocation(t, f.invocations, "hold")
		f.endForeground("child")

		done, prompt := f.prompt()
		f.reply(prompt, map[string]any{"messageId": "next-user-message"})
		f.rootState("running", "", "child")
		close(f.release)
		require.JSONEq(t, permissionAllowed, string(readRequestReply(t, f.wireFixture, "held").Result))
		f.rootState("idle", "end_turn", "child")
		f.event(streams.EventTypeComplete)
		require.NoError(t, f.wait(done))
	})

	t.Run("nested subagent uses its listed ancestor", func(t *testing.T) {
		f := newChildPermissionFixture(t)
		f.update("child", map[string]any{
			"sessionUpdate": "subagent_update", "sessionId": "grandchild", "title": "Search",
			"state": map[string]any{"state": "running"},
		})
		f.event(streams.EventTypeToolCall)
		f.endForeground("child")
		f.requireReply("grandchild", "nested", permissionAllowed)
		f.requireReply("stranger", "foreign", permissionCancelled)
	})

	t.Run("finished subagent withdraws its pending request", func(t *testing.T) {
		f := newChildPermissionFixture(t)
		f.endForeground("child")
		f.send(permissionFrame("held", "child", "hold", "tool-1"))
		awaitPermissionInvocation(t, f.invocations, "hold")
		f.rootState("idle", "")
		require.JSONEq(t, permissionCancelled, string(readRequestReply(t, f.wireFixture, "held").Result))
		f.requireReply("child", "late", permissionCancelled)
		require.Empty(t, f.invocations)
	})

	t.Run("a root state without a list certifies no subagent", func(t *testing.T) {
		f := newChildPermissionFixture(t)
		f.endForeground("child")
		f.state("idle", "")
		f.requireReply("child", "unlisted", permissionCancelled)
	})

	t.Run("stop blocks running subagents until the next prompt", func(t *testing.T) {
		f := newChildPermissionFixture(t)
		f.endForeground("child")
		f.send(permissionFrame("held", "child", "hold", "tool-1"))
		awaitPermissionInvocation(t, f.invocations, "hold")
		require.NoError(t, f.adapter.Cancel(f.ctx))
		require.JSONEq(t, permissionCancelled, string(readRequestReply(t, f.wireFixture, "held").Result))

		// Later states keep listing the subagent. They do not lift the block.
		f.rootState("idle", "", "child")
		f.requireReply("child", "stopped", permissionCancelled)
		f.rootState("running", "", "child")
		f.requireReply("child", "stopped-in-wake", permissionCancelled)
		f.rootState("idle", "end_turn", "child")
		require.Empty(t, f.invocations)

		_, prompt := f.prompt()
		f.reply(prompt, map[string]any{"messageId": "next-user-message"})
		f.rootState("running", "", "child")
		f.requireReply("child", "resumed", permissionAllowed)
	})

	t.Run("stop outlasts a subagent leaving and rejoining the list", func(t *testing.T) {
		f := newChildPermissionFixture(t)
		f.endForeground("child")
		f.adapter.BlockBackgroundRequests()
		f.rootState("idle", "")
		f.rootState("idle", "", "child")
		f.requireReply("child", "relisted", permissionCancelled)

		f.rootState("idle", "")
		f.requireReply("child", "gone", permissionCancelled)
		_, prompt := f.prompt()
		f.reply(prompt, map[string]any{"messageId": "next-user-message"})
		f.rootState("running", "", "child")
		f.requireReply("child", "after-prompt", permissionAllowed)
	})

	t.Run("finished subagent withdraws its request during session replacement", func(t *testing.T) {
		f := newChildPermissionFixture(t)
		f.endForeground("child")
		f.send(permissionFrame("held", "child", "hold", "tool-1"))
		awaitPermissionInvocation(t, f.invocations, "hold")
		reset := asyncCall(func() error {
			_, err := f.adapter.ResetSession(f.ctx, nil)
			return err
		})
		created := f.read("session/new")
		f.rootState("idle", "")
		require.JSONEq(t, permissionCancelled, string(readRequestReply(t, f.wireFixture, "held").Result))

		f.reply(created, map[string]any{"sessionId": "replacement"})
		f.reply(f.read("session/close"), map[string]any{})
		require.NoError(t, f.wait(reset))
	})

	t.Run("close withdraws a pending request", func(t *testing.T) {
		f := newChildPermissionFixture(t)
		f.endForeground("child")
		f.send(permissionFrame("held", "child", "hold", "tool-1"))
		awaitPermissionInvocation(t, f.invocations, "hold")
		require.NoError(t, f.adapter.Close())
		require.JSONEq(t, permissionCancelled, string(readRequestReply(t, f.wireFixture, "held").Result))
	})
}

// @covers AC-AGENTS-ACP-V2-002.7
func TestWireBackgroundChildFormSettlesOnNextIdle(t *testing.T) {
	f := newChildPermissionFixture(t)
	f.adapter.SetUserInputRequestHandler(func(_ context.Context, req *types.UserInputRequest) (*types.UserInputResponse, error) {
		if req.TurnOwned {
			t.Error("form from a background subagent was marked turn-owned while the root was idle")
		}
		return &types.UserInputResponse{Answers: map[string]types.UserInputAnswer{
			"choice": {OptionIDs: []string{"yes"}},
		}}, nil
	})
	f.endForeground("child")
	f.send(elicitationFrame("form", "child", "Continue?", choiceSchema()))
	reply := readRequestReply(t, f.wireFixture, "form")
	require.JSONEq(t, `{"action":"accept","content":{"choice":"yes"}}`, string(reply.Result))

	// The form opened a turn. The wake after the subagent ends closes it once.
	f.rootState("idle", "")
	f.rootState("running", "")
	f.rootState("idle", "end_turn")
	requireSyntheticNotificationComplete(t, f.wireFixture)
	requireNoAdapterEvent(t, f.wireFixture, 80*time.Millisecond)
}
