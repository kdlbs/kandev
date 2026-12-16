package plugins

import (
	"sync/atomic"
	"testing"

	"github.com/kdlbs/kandev/pluginsdk"
	"github.com/stretchr/testify/require"
)

func testSSOV2Approval(t *testing.T) {
	for _, phase := range []string{"start", "finish"} {
		for _, scenario := range []string{"unwired", "withdrawn", "stale revision", "revision changed during RPC"} {
			t.Run(phase+"/"+scenario, func(t *testing.T) {
				plugin := &ssoV2TestPlugin{}
				h := newSSOV2Harness(t, plugin)
				bridge := &countingAuthBridge{}
				h.svc.SetAuthLoginBridge(bridge)
				wantCalls := 0
				switch scenario {
				case "unwired":
					h.svc.currentSSOV2Binding = nil
				case "withdrawn":
					h.svc.currentSSOV2Binding = func() (SSOV2Binding, bool) { return h.binding, false }
				case "stale revision":
					h.binding.Revision++
				case "revision changed during RPC":
					changeSSOV2ApprovalDuringRPC(h, plugin)
					wantCalls = 1
				}
				if phase == "start" {
					location, err := h.svc.StartSSOV2(t.Context(), h.attempt)
					require.ErrorIs(t, err, ErrSSOV2BindingRejected)
					require.Empty(t, location)
				} else {
					identity, err := h.svc.FinishSSOV2(t.Context(), h.attempt, "q4")
					require.ErrorIs(t, err, ErrSSOV2BindingRejected)
					require.Equal(t, SSOV2Identity{}, identity)
				}
				start, finish, webhook := plugin.counts()
				require.Equal(t, wantCalls, start+finish)
				require.Zero(t, webhook)
				require.Zero(t, bridge.calls)
			})
		}
	}
}

// Advance the host revision inside the handler, after dispatch and before
// returning an otherwise valid response from the same plugin process.
func changeSSOV2ApprovalDuringRPC(h *ssoV2Harness, plugin *ssoV2TestPlugin) {
	var revision atomic.Uint64
	revision.Store(h.binding.Revision)
	h.svc.currentSSOV2Binding = func() (SSOV2Binding, bool) {
		current := h.binding
		current.Revision = revision.Load()
		return current, true
	}
	plugin.startFn = func(req *pluginsdk.AuthV2StartRequest) *pluginsdk.AuthV2StartResponse {
		revision.Add(1)
		return ssoV2ValidStartResponse(req)
	}
	plugin.finishFn = func(req *pluginsdk.AuthV2FinishRequest) *pluginsdk.AuthV2FinishResponse {
		revision.Add(1)
		return ssoV2ValidFinishResponse(req)
	}
}
