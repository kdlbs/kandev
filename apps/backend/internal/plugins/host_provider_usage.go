package plugins

import (
	"context"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/kdlbs/kandev/pluginsdk"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// Bound observations to three default plugin refresh intervals.
const maxProviderUsageAge = 15 * time.Minute

func (h *pluginHost) ReportProviderUsage(_ context.Context, snapshot *pluginsdk.ProviderUsageSnapshot) error {
	if h.service == nil || !h.service.providerUsageEnabled {
		return status.Error(codes.Unimplemented, "provider usage reporting is disabled")
	}
	if len(h.usageProviders) == 0 {
		return permissionDenied("provider_usage")
	}
	s := h.service
	s.processTokensMu.Lock()
	defer s.processTokensMu.Unlock()
	if h.processToken == "" || s.processTokens[h.pluginID] != h.processToken {
		return status.Error(codes.FailedPrecondition, "plugin process is inactive")
	}
	return s.replaceProviderUsageLocked(h.pluginID, h.usageProviders, snapshot, time.Now())
}

func (s *Service) replaceProviderUsageLocked(pluginID string, allowed []string, snapshot *pluginsdk.ProviderUsageSnapshot, now time.Time) error {
	type account struct{ provider, key string }
	seen := make(map[account]bool)
	replacement := make([]*pluginsdk.ProviderUsageObservation, 0, len(snapshot.GetProviders()))
	for _, row := range snapshot.GetProviders() {
		if !slices.Contains(allowed, row.GetProviderId()) {
			return permissionDenied("provider_usage provider")
		}
		key := account{row.GetProviderId(), row.GetAccountKey()}
		if seen[key] || !validProviderObservation(row) || row.FetchedAt.AsTime().After(now) {
			return status.Error(codes.InvalidArgument, "invalid provider usage observation")
		}
		seen[key] = true
		row = proto.CloneOf(row)
		maxExpiry := now.Add(maxProviderUsageAge)
		if fetchedExpiry := row.FetchedAt.AsTime().Add(maxProviderUsageAge); fetchedExpiry.Before(maxExpiry) {
			maxExpiry = fetchedExpiry
		}
		if row.ExpiresAt.AsTime().After(maxExpiry) {
			row.ExpiresAt = timestamppb.New(maxExpiry)
		}
		if !row.ExpiresAt.AsTime().After(row.FetchedAt.AsTime()) {
			return status.Error(codes.InvalidArgument, "invalid provider usage expiry")
		}
		if row.ExpiresAt.AsTime().After(now) {
			replacement = append(replacement, row)
		}
	}
	if len(replacement) == 0 {
		delete(s.providerUsage, pluginID)
		return nil
	}
	if s.providerUsage == nil {
		s.providerUsage = make(map[string][]*pluginsdk.ProviderUsageObservation)
	}
	s.providerUsage[pluginID] = replacement
	return nil
}

func validProviderObservation(row *pluginsdk.ProviderUsageObservation) bool {
	if row == nil || strings.TrimSpace(row.AccountKey) == "" || !row.FetchedAt.IsValid() ||
		!row.ExpiresAt.IsValid() || !row.ExpiresAt.AsTime().After(row.FetchedAt.AsTime()) {
		return false
	}
	switch row.AvailabilityState {
	case "available", "quota_exhausted", "unavailable", "unknown", "telemetry_stale":
	default:
		return false
	}
	windows := make(map[string]bool)
	for _, window := range row.Windows {
		if !validProviderUsageWindow(window) || windows[window.WindowId] {
			return false
		}
		windows[window.WindowId] = true
	}
	return true
}

func validProviderUsageWindow(window *pluginsdk.ProviderUsageWindow) bool {
	if window == nil || strings.TrimSpace(window.WindowId) == "" || window.Utilization == nil {
		return false
	}
	if !validUsageNumber(window.GetUtilization()) || window.GetUtilization() > 1 ||
		!validUsageNumber(window.GetUsed()) || !validUsageNumber(window.GetLimit()) {
		return false
	}
	return window.ResetsAt == nil || window.ResetsAt.IsValid()
}

func validUsageNumber(value float64) bool {
	return value >= 0 && !math.IsInf(value, 0)
}

// ProviderUsage returns the latest unexpired observation for each account.
func (s *Service) ProviderUsage(providerID string, now time.Time) []*pluginsdk.ProviderUsageObservation {
	s.processTokensMu.Lock()
	defer s.processTokensMu.Unlock()
	type observation struct {
		plugin string
		row    *pluginsdk.ProviderUsageObservation
	}
	accounts := make(map[string]observation)
	for plugin, rows := range s.providerUsage {
		for _, row := range rows {
			if row.ProviderId != providerID || !row.ExpiresAt.AsTime().After(now) {
				continue
			}
			current, found := accounts[row.AccountKey]
			fetched := row.FetchedAt.AsTime()
			if !found || fetched.After(current.row.FetchedAt.AsTime()) ||
				(fetched.Equal(current.row.FetchedAt.AsTime()) && plugin < current.plugin) {
				accounts[row.AccountKey] = observation{plugin: plugin, row: row}
			}
		}
	}
	result := make([]*pluginsdk.ProviderUsageObservation, 0, len(accounts))
	for _, observed := range accounts {
		result = append(result, proto.CloneOf(observed.row))
	}
	return result
}
