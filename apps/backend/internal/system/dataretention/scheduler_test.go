package dataretention

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAdoptedSchedulerSkipsLegacyWork(t *testing.T) {
	s, d := testService(t, Options{})
	raw := `{"version":1,"policy":{"cleanup_snapshots":{"enabled":true,"age":{"days":7}},"message_metadata":{"enabled":false,"age":{"days":14}},"revision":1},"supported":true,"preparation":{"state":"running","choice":"backup"},"approved_revision":0,"first_mutation":false,"progress":{"schema_version":0,"started":false}}`
	storeRaw(t, d, raw)
	s.SetAdoptionProbe(func(context.Context) bool { return true })
	id, err := s.tick(context.Background())
	require.NoError(t, err)
	require.Empty(t, id)
	require.Equal(t, raw, storedRaw(t, d))
	require.NoError(t, s.reconcile(context.Background()))
	require.Equal(t, raw, storedRaw(t, d))
}
