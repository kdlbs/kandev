package kubernetes

import (
	"context"
	"net"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// remoteWritesForeverExecutor plays a remote command that keeps producing
// output. Like client-go's stdout copier, it keeps draining after a write
// error and returns only when its context ends.
type remoteWritesForeverExecutor struct {
	exited chan struct{}
}

func (e remoteWritesForeverExecutor) Exec(ctx context.Context, request ExecRequest) error {
	defer close(e.exited)
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}
		_, _ = request.Stdout.Write([]byte("tick"))
		time.Sleep(time.Millisecond)
	}
}

func TestExecPortForwarderEndsStreamWhenClientStopsReading(t *testing.T) {
	executor := remoteWritesForeverExecutor{exited: make(chan struct{})}
	forwarder := &ExecPortForwarder{Executor: executor, BridgePath: "/opt/kandev/agentctl"}
	session, err := forwarder.Forward(context.Background(), execForwardRequest(8765))
	require.NoError(t, err)
	defer func() { _ = session.Close() }()

	conn, err := net.Dial("tcp", net.JoinHostPort(loopbackAddress, strconv.Itoa(int(session.LocalPort()))))
	require.NoError(t, err)
	require.NoError(t, conn.Close())

	select {
	case <-executor.exited:
	case <-time.After(5 * time.Second):
		t.Fatal("exec stream kept running after the client disconnected")
	}
}
