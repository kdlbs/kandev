package pluginsdk

import (
	"context"

	pluginv1 "github.com/kdlbs/kandev/pluginsdk/proto/kandev/plugin/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// ProviderUsageSnapshot replaces a plugin's entire set of observations.
type ProviderUsageSnapshot = pluginv1.ProviderUsageSnapshot
type ProviderUsageObservation = pluginv1.ProviderUsageObservation
type ProviderUsageWindow = pluginv1.ProviderUsageWindow

// ProviderUsageHost is the optional provider usage reporting extension.
type ProviderUsageHost interface {
	ReportProviderUsage(context.Context, *ProviderUsageSnapshot) error
}

func (h *grpcHostClient) ReportProviderUsage(ctx context.Context, snapshot *ProviderUsageSnapshot) error {
	_, err := h.client.ReportProviderUsage(ctx, snapshot)
	return err
}

func (s *grpcHostServer) ReportProviderUsage(ctx context.Context, snapshot *pluginv1.ProviderUsageSnapshot) (*pluginv1.ReportProviderUsageResponse, error) {
	reporter, ok := s.impl.(ProviderUsageHost)
	if !ok {
		return nil, status.Error(codes.Unimplemented, "provider usage reporting is unavailable")
	}
	if err := reporter.ReportProviderUsage(ctx, snapshot); err != nil {
		return nil, err
	}
	return &pluginv1.ReportProviderUsageResponse{}, nil
}
