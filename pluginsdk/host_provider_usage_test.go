package pluginsdk

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

type providerUsageRecordingHost struct {
	recordingHost
	observations chan *ProviderUsageSnapshot
}

func (h *providerUsageRecordingHost) ReportProviderUsage(_ context.Context, report *ProviderUsageSnapshot) error {
	h.observations <- report
	return nil
}

func TestHostReportProviderUsage(t *testing.T) {
	impl := &providerUsageRecordingHost{observations: make(chan *ProviderUsageSnapshot, 1)}
	host := dialHostOverBufconn(t, impl).(ProviderUsageHost)
	zero := 0.0
	report := &ProviderUsageSnapshot{Providers: []*ProviderUsageObservation{{
		ProviderId: "codex", AccountKey: "default", AvailabilityState: "available",
		Windows: []*ProviderUsageWindow{{WindowId: "weekly", Used: &zero, Utilization: &zero}},
	}}}
	require.NoError(t, host.ReportProviderUsage(t.Context(), report))
	require.True(t, proto.Equal(report, <-impl.observations))
	require.NoError(t, host.ReportProviderUsage(t.Context(), &ProviderUsageSnapshot{}))
	require.Empty(t, (<-impl.observations).Providers)

	unsupported := dialHostOverBufconn(t, &recordingHost{}).(ProviderUsageHost)
	require.Equal(t, codes.Unimplemented, status.Code(unsupported.ReportProviderUsage(t.Context(), report)))
}
