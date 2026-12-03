package backendapp

import (
	"testing"
	"time"

	"github.com/kdlbs/kandev/pluginsdk"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func TestProviderUsageDeadline(t *testing.T) {
	provider, model := providerUsageCandidate("claude-acp", "sonnet")
	require.Equal(t, "claude", provider)
	require.Equal(t, "sonnet", model)

	now := time.Now()
	exhausted := 1.0
	expires := now.Add(time.Minute)
	window := &pluginsdk.ProviderUsageWindow{
		WindowId: "weekly", Utilization: &exhausted, Models: []string{"paid"},
		ResetsAt: timestamppb.New(now.Add(time.Hour)),
	}
	row := &pluginsdk.ProviderUsageObservation{
		AccountKey: "default", AvailabilityState: "available",
		ExpiresAt: timestamppb.New(expires), Windows: []*pluginsdk.ProviderUsageWindow{window},
	}
	rows := []*pluginsdk.ProviderUsageObservation{row}
	require.True(t, providerUsageDeadline(rows, "paid", now).Equal(expires))
	require.Zero(t, providerUsageDeadline(rows, "free", now))
	require.Zero(t, providerUsageDeadline(rows, "paid", expires))
	require.Zero(t, providerUsageDeadline(append(rows, &pluginsdk.ProviderUsageObservation{AccountKey: "configured"}), "paid", now))
	window.ResetsAt = timestamppb.New(now.Add(time.Second))
	require.True(t, providerUsageDeadline(rows, "paid", now).Equal(now.Add(time.Second)))
	row.AccountKey = "configured"
	require.Zero(t, providerUsageDeadline(rows, "paid", now))
}
