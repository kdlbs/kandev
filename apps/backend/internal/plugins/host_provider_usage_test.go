package plugins

import (
	"testing"
	"time"

	"github.com/kdlbs/kandev/pluginsdk"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func TestProviderUsageReplacementAndExpiry(t *testing.T) {
	svc := &Service{providerUsageEnabled: true, processTokens: map[string]string{"one": "one", "two": "two"}}
	one := &pluginHost{service: svc, pluginID: "one", processToken: "one", usageProviders: []string{"codex"}}
	two := &pluginHost{service: svc, pluginID: "two", processToken: "two", usageProviders: []string{"codex"}}
	now := time.Now()
	report := func(provider string, fetched time.Time) *pluginsdk.ProviderUsageSnapshot {
		return &pluginsdk.ProviderUsageSnapshot{Providers: []*pluginsdk.ProviderUsageObservation{
			{ProviderId: provider, AccountKey: "default", AvailabilityState: "available",
				FetchedAt: timestamppb.New(fetched), ExpiresAt: timestamppb.New(fetched.Add(time.Hour))},
		}}
	}

	require.NoError(t, one.ReportProviderUsage(t.Context(), report("codex", now.Add(-time.Minute))))
	require.NoError(t, two.ReportProviderUsage(t.Context(), report("codex", now)))
	rows := svc.ProviderUsage("codex", now)
	require.Len(t, rows, 1)
	require.True(t, rows[0].FetchedAt.AsTime().Equal(now))
	require.True(t, rows[0].ExpiresAt.AsTime().Equal(now.Add(maxProviderUsageAge)))

	err := two.ReportProviderUsage(t.Context(), report("claude", now))
	require.Equal(t, codes.PermissionDenied, status.Code(err))
	require.Len(t, svc.ProviderUsage("codex", now), 1)

	for _, future := range []time.Time{now.Add(time.Minute), now.Add(20 * time.Minute)} {
		err := two.ReportProviderUsage(t.Context(), report("codex", future))
		require.Equal(t, codes.InvalidArgument, status.Code(err))
		rows := svc.ProviderUsage("codex", now)
		require.Len(t, rows, 1)
		require.True(t, rows[0].FetchedAt.AsTime().Equal(now))
	}

	svc.clearProcessToken("two")
	require.Equal(t, codes.FailedPrecondition, status.Code(two.ReportProviderUsage(t.Context(), report("codex", now))))
	rows = svc.ProviderUsage("codex", now)
	require.Len(t, rows, 1)
	require.True(t, rows[0].FetchedAt.AsTime().Equal(now.Add(-time.Minute)))
	require.Empty(t, svc.ProviderUsage("codex", now.Add(maxProviderUsageAge)))

	require.NoError(t, one.ReportProviderUsage(t.Context(), &pluginsdk.ProviderUsageSnapshot{}))
	require.Empty(t, svc.ProviderUsage("codex", now))
}

func TestProviderUsageDisabled(t *testing.T) {
	host := &pluginHost{service: &Service{}}
	require.Equal(t, codes.Unimplemented, status.Code(host.ReportProviderUsage(t.Context(), &pluginsdk.ProviderUsageSnapshot{})))
}
