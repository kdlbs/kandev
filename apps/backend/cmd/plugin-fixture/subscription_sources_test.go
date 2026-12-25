package main

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/kdlbs/kandev/pluginsdk"
	"github.com/stretchr/testify/require"
)

func TestFixtureSubscriptionSourceDescribesTargets(t *testing.T) {
	source, ok := any(&fixturePlugin{}).(pluginsdk.SubscriptionSource)
	require.True(t, ok)

	response, err := source.DescribeSubscriptionTarget(context.Background(), &pluginsdk.SubscriptionTargetRequest{
		WorkspaceId: "workspace-1", SourceKey: "deploy",
		Ref: []byte(`{"env":"prod","service":"api"}`), Purpose: "subscribe",
	})
	require.NoError(t, err)
	require.Equal(t, "active", response.GetStatus())
	require.Equal(t, "prod/api", response.GetTargetKey())
	require.Equal(t, "prod/api", response.GetLabel())
	require.Equal(t, "running", response.GetCurrentState())
}

func TestFixtureSubscriptionReportWebhookUsesHost(t *testing.T) {
	host := &fixtureHost{
		capability: &pluginsdk.CapabilityContext{
			WorkspaceID: "workspace-1", ApprovalRevision: 12, ManifestDigest: "approved-manifest",
		},
	}
	reporter := &fixtureSubscriptionReporter{}
	host.subscriptionSources = reporter
	plugin := &fixturePlugin{dataDir: t.TempDir()}
	plugin.SetHost(host)

	body, err := json.Marshal(map[string]string{
		"request_id": "request-1", "idempotency_key": "idempotency-1",
		"workspace_id": "workspace-1", "target_key": "prod/api",
		"event": "succeeded", "occurrence_key": "deployment-42", "summary": "Ready",
	})
	require.NoError(t, err)
	response, err := plugin.HandleWebhook(context.Background(), &pluginsdk.WebhookRequest{
		WebhookKey: "subscription-report", Method: "POST", Body: body,
	})
	require.NoError(t, err)
	require.EqualValues(t, 200, response.Status)
	require.Equal(t, pluginsdk.SubscriptionOccurrenceReport{
		RequestID: "request-1", WorkspaceID: "workspace-1", IdempotencyKey: "idempotency-1",
		ApprovalRevision: 12, ManifestDigest: "approved-manifest", SourceKey: "deploy",
		TargetKey: "prod/api", Event: "succeeded", OccurrenceKey: "deployment-42", Summary: "Ready",
	}, reporter.report)
}

type fixtureSubscriptionReporter struct {
	report pluginsdk.SubscriptionOccurrenceReport
}

func (r *fixtureSubscriptionReporter) Report(_ context.Context, report pluginsdk.SubscriptionOccurrenceReport) (*pluginsdk.CommandResult, error) {
	r.report = report
	return &pluginsdk.CommandResult{Status: pluginsdk.CommandApplied}, nil
}

func (*fixtureSubscriptionReporter) ListTargets(context.Context, pluginsdk.SubscriptionTargetQuery) (pluginsdk.SubscriptionTargetPage, error) {
	return pluginsdk.SubscriptionTargetPage{}, nil
}
