package pluginsdk

import (
	"context"

	pluginv1 "github.com/kdlbs/kandev/pluginsdk/proto/kandev/plugin/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const MaxSubscriptionTargetPageSize = 100

// SubscriptionSource is an optional plugin extension for describing its own
// watchable targets. Plugins without it remain compatible and report no sources.
type SubscriptionSource interface {
	DescribeSubscriptionTarget(context.Context, *SubscriptionTargetRequest) (*SubscriptionTargetResponse, error)
}

type SubscriptionTargetRequest = pluginv1.SubscriptionTargetRequest
type SubscriptionTargetResponse = pluginv1.SubscriptionTargetResponse
type SubscriptionOccurrence = pluginv1.SubscriptionOccurrence

func (r *RemotePlugin) DescribeSubscriptionTarget(ctx context.Context, req *SubscriptionTargetRequest) (*SubscriptionTargetResponse, error) {
	return r.client.DescribeSubscriptionTarget(ctx, req)
}

func (s *grpcPluginServer) DescribeSubscriptionTarget(ctx context.Context, req *SubscriptionTargetRequest) (*SubscriptionTargetResponse, error) {
	ctx = withPluginCallReference(ctx)
	source, ok := s.impl.(SubscriptionSource)
	if !ok {
		return nil, status.Error(codes.Unimplemented, "subscription sources are not supported")
	}
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request required")
	}
	result, err := source.DescribeSubscriptionTarget(ctx, req)
	if err == nil && result == nil {
		return nil, status.Error(codes.Internal, "empty subscription target response")
	}
	return result, err
}

// SubscriptionOccurrenceReport is one plugin-originated event report.
type SubscriptionOccurrenceReport struct {
	RequestID        string
	WorkspaceID      string
	IdempotencyKey   string
	ApprovalRevision uint64
	ManifestDigest   string
	SourceKey        string
	TargetKey        string
	Event            string
	OccurrenceKey    string
	Summary          string
}

// SubscriptionTargetQuery requests one bounded page of the plugin's active
// subscription targets in a workspace.
type SubscriptionTargetQuery struct {
	RequestID        string
	WorkspaceID      string
	ApprovalRevision uint64
	ManifestDigest   string
	SourceKey        string
	Cursor           string
	Limit            int
}

type SubscriptionTargetEntry struct {
	TargetKey string
	Ref       []byte
	Events    []string
}

type SubscriptionTargetPage struct {
	Targets    []SubscriptionTargetEntry
	NextCursor string
}

// SubscriptionSourceReporter is the optional Host surface used by a plugin
// to report occurrences and enumerate its active targets.
type SubscriptionSourceReporter interface {
	Report(context.Context, SubscriptionOccurrenceReport) (*CommandResult, error)
	ListTargets(context.Context, SubscriptionTargetQuery) (SubscriptionTargetPage, error)
}

type SubscriptionSourcesHost interface {
	SubscriptionSources() SubscriptionSourceReporter
}

// HostSubscriptionSources returns false when an in-process Host has not wired
// the optional subscription-source reporter.
func HostSubscriptionSources(host Host) (SubscriptionSourceReporter, bool) {
	provider, ok := host.(SubscriptionSourcesHost)
	if !ok {
		return nil, false
	}
	reporter := provider.SubscriptionSources()
	return reporter, reporter != nil
}

type grpcSubscriptionSourceReporter struct {
	client pluginv1.HostClient
}

func (h *grpcHostClient) SubscriptionSources() SubscriptionSourceReporter {
	return grpcSubscriptionSourceReporter{client: h.client}
}

func (r grpcSubscriptionSourceReporter) Report(ctx context.Context, input SubscriptionOccurrenceReport) (*CommandResult, error) {
	response, err := r.client.ReportSubscriptionOccurrenceExact(ctx, &pluginv1.ReportSubscriptionOccurrenceExactRequest{
		RequestId: input.RequestID, WorkspaceId: input.WorkspaceID, IdempotencyKey: input.IdempotencyKey,
		ApprovalRevision: input.ApprovalRevision, ManifestDigest: input.ManifestDigest,
		SourceKey: input.SourceKey, TargetKey: input.TargetKey, Event: input.Event,
		OccurrenceKey: input.OccurrenceKey, Summary: input.Summary,
	})
	if err != nil {
		return nil, err
	}
	return commandResultFromProto(response.GetResult()), nil
}

func (r grpcSubscriptionSourceReporter) ListTargets(ctx context.Context, query SubscriptionTargetQuery) (SubscriptionTargetPage, error) {
	if query.Limit < 0 || query.Limit > MaxSubscriptionTargetPageSize {
		return SubscriptionTargetPage{}, status.Error(codes.InvalidArgument, "subscription target page limit must be between 1 and 100, or zero for the default")
	}
	response, err := r.client.ListSubscriptionTargetsExact(ctx, &pluginv1.ListSubscriptionTargetsExactRequest{
		RequestId: query.RequestID, WorkspaceId: query.WorkspaceID, ApprovalRevision: query.ApprovalRevision,
		ManifestDigest: query.ManifestDigest, SourceKey: query.SourceKey, Cursor: query.Cursor,
		Limit: int32(query.Limit),
	})
	if err != nil {
		return SubscriptionTargetPage{}, err
	}
	page := SubscriptionTargetPage{NextCursor: response.GetNextCursor(), Targets: make([]SubscriptionTargetEntry, len(response.GetTargets()))}
	for index, target := range response.GetTargets() {
		page.Targets[index] = SubscriptionTargetEntry{
			TargetKey: target.GetTargetKey(),
			Ref:       append([]byte(nil), target.GetRef()...),
			Events:    append([]string(nil), target.GetEvents()...),
		}
	}
	return page, nil
}

func (s *grpcHostServer) ReportSubscriptionOccurrenceExact(ctx context.Context, request *pluginv1.ReportSubscriptionOccurrenceExactRequest) (*pluginv1.ReportSubscriptionOccurrenceExactResponse, error) {
	reporter, ok := HostSubscriptionSources(s.impl)
	if !ok {
		return nil, status.Error(codes.Unimplemented, "subscription sources are not supported")
	}
	result, err := reporter.Report(ctx, SubscriptionOccurrenceReport{
		RequestID: request.GetRequestId(), WorkspaceID: request.GetWorkspaceId(),
		IdempotencyKey: request.GetIdempotencyKey(), ApprovalRevision: request.GetApprovalRevision(),
		ManifestDigest: request.GetManifestDigest(), SourceKey: request.GetSourceKey(),
		TargetKey: request.GetTargetKey(), Event: request.GetEvent(),
		OccurrenceKey: request.GetOccurrenceKey(), Summary: request.GetSummary(),
	})
	if err != nil {
		return nil, err
	}
	return &pluginv1.ReportSubscriptionOccurrenceExactResponse{Result: commandResultToProto(result)}, nil
}

func (s *grpcHostServer) ListSubscriptionTargetsExact(ctx context.Context, request *pluginv1.ListSubscriptionTargetsExactRequest) (*pluginv1.ListSubscriptionTargetsExactResponse, error) {
	reporter, ok := HostSubscriptionSources(s.impl)
	if !ok {
		return nil, status.Error(codes.Unimplemented, "subscription sources are not supported")
	}
	page, err := reporter.ListTargets(ctx, SubscriptionTargetQuery{
		RequestID: request.GetRequestId(), WorkspaceID: request.GetWorkspaceId(),
		ApprovalRevision: request.GetApprovalRevision(), ManifestDigest: request.GetManifestDigest(),
		SourceKey: request.GetSourceKey(), Cursor: request.GetCursor(), Limit: int(request.GetLimit()),
	})
	if err != nil {
		return nil, err
	}
	response := &pluginv1.ListSubscriptionTargetsExactResponse{NextCursor: page.NextCursor, Targets: make([]*pluginv1.SubscriptionTargetEntry, len(page.Targets))}
	for index, target := range page.Targets {
		response.Targets[index] = &pluginv1.SubscriptionTargetEntry{
			TargetKey: target.TargetKey, Ref: append([]byte(nil), target.Ref...), Events: append([]string(nil), target.Events...),
		}
	}
	return response, nil
}

var _ SubscriptionSource = (*RemotePlugin)(nil)
var _ SubscriptionSourcesHost = (*grpcHostClient)(nil)
var _ SubscriptionSourceReporter = grpcSubscriptionSourceReporter{}
var _ pluginv1.PluginServer = (*grpcPluginServer)(nil)
var _ pluginv1.HostServer = (*grpcHostServer)(nil)
