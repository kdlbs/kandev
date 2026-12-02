//go:build linux

package sandbox

import (
	"context"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/common/processidentity"
	"github.com/stretchr/testify/require"
)

func TestUnixApprovalChannelAuthenticatesTheSupervisor(t *testing.T) {
	identity, err := processidentity.Capture(os.Getpid())
	require.NoError(t, err)
	for _, tc := range []struct {
		name    string
		pid     int
		birth   string
		allowed bool
	}{
		{name: "owned supervisor", pid: identity.PID, birth: identity.BirthToken, allowed: true},
		{name: "different PID", pid: identity.PID + 1, birth: identity.BirthToken},
		{name: "different birth", pid: identity.PID, birth: "replaced-supervisor"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			owner := &AttemptOwner{SupervisorPID: tc.pid, SupervisorBirth: tc.birth, ChildPID: identity.PID + 2, ChildBirth: "child-birth", ProviderSessionID: "provider-session", AgentctlIdentity: "runtime"}
			policy := policyFixture(t)
			service, attempt, _ := approvalPolicyFixtureWithOwner(t, sqlitePolicyDB(t), policy, policy, owner)
			channels := NewApprovalChannels(service, func(context.Context, *Attempt, []byte) (ApprovalOperation, error) {
				return ApprovalOperation{}, ErrAuthority
			}, func(context.Context, *Attempt) error { return nil })
			t.Cleanup(func() { require.NoError(t, channels.Close()) })
			path := filepath.Join(t.TempDir(), "approval.sock")
			channel, err := channels.OpenUnix(t.Context(), "org", attempt.ID, path, ApprovalReplies{Allow: `{}`, Deny: `{}`, Timeout: `{}`})
			require.NoError(t, err)
			socket, err := os.Lstat(path)
			require.NoError(t, err)
			require.Equal(t, os.ModeSocket|0600, socket.Mode())
			endpoint, err := url.Parse(channel.URL())
			require.NoError(t, err)
			require.Equal(t, "unix", endpoint.Scheme)
			require.Equal(t, path, endpoint.Path)
			transport := &http.Transport{
				DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
					return (&net.Dialer{}).DialContext(ctx, "unix", path)
				},
			}
			t.Cleanup(transport.CloseIdleConnections)
			response, err := (&http.Client{Transport: transport, Timeout: 3 * time.Second}).Get("http://localhost/")
			if tc.allowed {
				require.NoError(t, err)
				require.NoError(t, response.Body.Close())
				require.Equal(t, http.StatusMethodNotAllowed, response.StatusCode)
			} else {
				require.Error(t, err)
				require.Nil(t, response, "an unowned peer must be refused before HTTP handling")
			}
			require.NoError(t, channel.Close())
			_, err = os.Lstat(path)
			require.ErrorIs(t, err, os.ErrNotExist)
		})
	}
}
