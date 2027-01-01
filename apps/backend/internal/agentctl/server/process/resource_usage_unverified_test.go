package process

import (
	"testing"

	"github.com/kandev/kandev/internal/agentctl/server/process/probe"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/stretchr/testify/require"
)

func TestReadResourceTreeWithoutVerifiedIdentity(t *testing.T) {
	for status, want := range map[Status]error{
		StatusStarting: probe.ErrResourceAgentNotRunning,
		StatusRunning:  probe.ErrResourceCountersUnavailable,
	} {
		manager := &Manager{}
		manager.SetStatusForTest(status)
		_, err := manager.ReadResourceTree(streams.ResourceCountersRequest{})
		require.ErrorIs(t, err, want, "status %s", status)
	}

	// A manager that never recorded a status reports no running agent.
	_, err := (&Manager{}).ReadResourceTree(streams.ResourceCountersRequest{})
	require.ErrorIs(t, err, probe.ErrResourceAgentNotRunning)
}
