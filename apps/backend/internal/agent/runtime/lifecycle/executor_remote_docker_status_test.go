package lifecycle

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func remoteDockerStatusExecutor(t *testing.T, code int, body string) *RemoteDockerExecutor {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/containers/container-1/json") {
			w.WriteHeader(code)
			_, _ = w.Write([]byte(body))
			return
		}
		_, _ = w.Write([]byte(`{"ApiVersion":"1.41","Arch":"amd64"}`))
	}))
	t.Cleanup(server.Close)
	return newRemoteDockerTestExecutor(t, server)
}

func TestRemoteDockerGetRemoteStatusReportsContainerState(t *testing.T) {
	instance := &ExecutorInstance{InstanceID: "instance-1", ContainerID: "container-1"}
	for _, tc := range []struct {
		name, body, wantState, wantName string
		code                            int
		wantErr                         bool
	}{
		{name: "running", code: 200, body: `{"Id":"container-1","Name":"/kandev-agent-1","State":{"Status":"running"}}`, wantState: "running", wantName: "kandev-agent-1"},
		{name: "exited", code: 200, body: `{"Id":"container-1","Name":"/kandev-agent-1","State":{"Status":"exited"}}`, wantState: "exited", wantName: "kandev-agent-1"},
		{name: "removed", code: 404, body: `{"message":"No such container"}`, wantState: "missing"},
		{name: "daemon error", code: 500, body: `{"message":"broken"}`, wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			status, err := remoteDockerStatusExecutor(t, tc.code, tc.body).GetRemoteStatus(context.Background(), instance)
			if tc.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.wantState, status.State)
			require.Equal(t, tc.wantName, status.RemoteName)
			require.Empty(t, status.ErrorMessage)
			require.False(t, status.LastCheckedAt.IsZero())
		})
	}
}

func TestRemoteDockerGetRemoteStatusWithoutConnection(t *testing.T) {
	exec := NewRemoteDockerExecutor(dialerTestLogger(t))
	instance := &ExecutorInstance{InstanceID: "instance-1", ContainerID: "container-1"}

	status, err := exec.GetRemoteStatus(context.Background(), instance)
	require.NoError(t, err)
	require.Nil(t, status, "an instance this backend never attached to has no known state")

	exec.targets["instance-1"] = map[string]interface{}{MetadataKeySSHHost: "build-box"}
	status, err = exec.GetRemoteStatus(context.Background(), instance)
	require.NoError(t, err)
	require.Equal(t, "disconnected", status.State)
	require.NotEmpty(t, status.ErrorMessage)
}
