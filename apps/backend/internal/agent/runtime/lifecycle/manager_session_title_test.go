package lifecycle

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestAcquireAgentCtlClientContextGivesUpBehindAStop(t *testing.T) {
	execution := &AgentExecution{}
	execution.agentctlLifecycleMu.Lock()
	defer execution.agentctlLifecycleMu.Unlock()
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()

	_, release, err := execution.acquireAgentCtlClientContext(ctx)
	release()

	require.ErrorIs(t, err, context.DeadlineExceeded)
}
