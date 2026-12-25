package pluginsdk

import (
	"context"
	"testing"

	hcplugin "github.com/hashicorp/go-plugin"
	pluginv1 "github.com/kdlbs/kandev/pluginsdk/proto/kandev/plugin/v1"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestSubscriptionSourceRPCContract(t *testing.T) {
	pluginMethods := serviceMethods(pluginv1.Plugin_ServiceDesc)
	require.Contains(t, pluginMethods, "DescribeSubscriptionTarget")

	hostMethods := serviceMethods(pluginv1.Host_ServiceDesc)
	for _, name := range []string{
		"ReportSubscriptionOccurrenceExact",
		"ListSubscriptionTargetsExact",
	} {
		method := "/" + pluginv1.Host_ServiceDesc.ServiceName + "/" + name
		require.Contains(t, hostMethods, name)
		require.Contains(t, hostCallCallerExempt, method)
		require.False(t, hostOperationNeedsCaller(method))
	}
}

func serviceMethods(service grpc.ServiceDesc) map[string]struct{} {
	methods := make(map[string]struct{}, len(service.Methods))
	for _, method := range service.Methods {
		methods[method.MethodName] = struct{}{}
	}
	return methods
}

type subscriptionSourceTestPlugin struct{ UnimplementedPlugin }

func (*subscriptionSourceTestPlugin) DescribeSubscriptionTarget(_ context.Context, request *SubscriptionTargetRequest) (*SubscriptionTargetResponse, error) {
	return &SubscriptionTargetResponse{
		Status: "active", Reason: "accepted", TargetKey: string(request.Ref), Label: "prod/api",
		Url: "https://deployments.example.test/42", CurrentState: "healthy",
		Current:       []*SubscriptionOccurrence{{Event: "succeeded", OccurrenceKey: "deploy-42", Summary: "Ready"}},
		TerminalEvent: "decommissioned",
	}, nil
}

func TestSubscriptionSourcePluginTransport(t *testing.T) {
	client, server := hcplugin.TestPluginGRPCConn(t, false, map[string]hcplugin.Plugin{
		PluginMapKey: &GRPCPlugin{Impl: &subscriptionSourceTestPlugin{}},
	})
	t.Cleanup(func() { require.NoError(t, client.Close()) })
	t.Cleanup(server.Stop)

	raw, err := client.Dispense(PluginMapKey)
	require.NoError(t, err)
	remote := raw.(*RemotePlugin)
	response, err := remote.DescribeSubscriptionTarget(context.Background(), &SubscriptionTargetRequest{
		WorkspaceId: "workspace-1", SourceKey: "deploy", Ref: []byte(`{"env":"prod"}`), Purpose: "subscribe",
	})
	require.NoError(t, err)
	require.Equal(t, "active", response.GetStatus())
	require.Equal(t, "accepted", response.GetReason())
	require.Equal(t, `{"env":"prod"}`, response.GetTargetKey())
	require.Equal(t, "prod/api", response.GetLabel())
	require.Equal(t, "https://deployments.example.test/42", response.GetUrl())
	require.Equal(t, "healthy", response.GetCurrentState())
	require.Equal(t, []*SubscriptionOccurrence{{Event: "succeeded", OccurrenceKey: "deploy-42", Summary: "Ready"}}, response.GetCurrent())
	require.Equal(t, "decommissioned", response.GetTerminalEvent())
}

func TestSubscriptionSourcePluginOptionalAndNilRequest(t *testing.T) {
	unsupported := &grpcPluginServer{impl: &UnimplementedPlugin{}}
	_, err := unsupported.DescribeSubscriptionTarget(context.Background(), nil)
	require.Equal(t, codes.Unimplemented, status.Code(err))

	supported := &grpcPluginServer{impl: &subscriptionSourceTestPlugin{}}
	_, err = supported.DescribeSubscriptionTarget(context.Background(), nil)
	require.Equal(t, codes.InvalidArgument, status.Code(err))
}

type subscriptionSourceReporterFake struct {
	report SubscriptionOccurrenceReport
	query  SubscriptionTargetQuery
}

func (f *subscriptionSourceReporterFake) Report(_ context.Context, input SubscriptionOccurrenceReport) (*CommandResult, error) {
	f.report = input
	return &CommandResult{Status: CommandApplied, Reason: "recorded"}, nil
}

func (f *subscriptionSourceReporterFake) ListTargets(_ context.Context, query SubscriptionTargetQuery) (SubscriptionTargetPage, error) {
	f.query = query
	return SubscriptionTargetPage{
		Targets: []SubscriptionTargetEntry{{
			TargetKey: "deploy:42", Ref: []byte(`{"env":"prod","service":"api"}`), Events: []string{"failed", "succeeded"},
		}},
		NextCursor: "next-page",
	}, nil
}

type subscriptionSourcesTestHost struct {
	*recordingHost
	reporter SubscriptionSourceReporter
}

func (h *subscriptionSourcesTestHost) SubscriptionSources() SubscriptionSourceReporter {
	return h.reporter
}

func TestHostSubscriptionSourcesRoundTrip(t *testing.T) {
	_, ok := HostSubscriptionSources(&recordingHost{})
	require.False(t, ok)

	fake := &subscriptionSourceReporterFake{}
	host := dialHostOverBufconn(t, &subscriptionSourcesTestHost{
		recordingHost: &recordingHost{},
		reporter:      fake,
	})
	reporter, ok := HostSubscriptionSources(host)
	require.True(t, ok)

	input := SubscriptionOccurrenceReport{
		RequestID: "req-1", WorkspaceID: "workspace-1", IdempotencyKey: "idem-1",
		ApprovalRevision: 7, ManifestDigest: "digest", SourceKey: "deploy",
		TargetKey: "deploy:42", Event: "succeeded", OccurrenceKey: "deploy-42", Summary: "Ready",
	}
	result, err := reporter.Report(context.Background(), input)
	require.NoError(t, err)
	require.Equal(t, &CommandResult{Status: CommandApplied, Reason: "recorded"}, result)
	require.Equal(t, input, fake.report)

	query := SubscriptionTargetQuery{
		RequestID: "req-2", WorkspaceID: "workspace-1", ApprovalRevision: 7,
		ManifestDigest: "digest", SourceKey: "deploy", Cursor: "before", Limit: 30,
	}
	page, err := reporter.ListTargets(context.Background(), query)
	require.NoError(t, err)
	require.Equal(t, query, fake.query)
	require.Equal(t, SubscriptionTargetPage{
		Targets: []SubscriptionTargetEntry{{
			TargetKey: "deploy:42", Ref: []byte(`{"env":"prod","service":"api"}`), Events: []string{"failed", "succeeded"},
		}},
		NextCursor: "next-page",
	}, page)

	for _, limit := range []int{-1, MaxSubscriptionTargetPageSize + 1} {
		_, err = reporter.ListTargets(context.Background(), SubscriptionTargetQuery{Limit: limit})
		require.Equal(t, codes.InvalidArgument, status.Code(err))
	}
}
