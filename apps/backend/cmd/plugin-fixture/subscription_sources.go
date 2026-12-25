package main

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/kdlbs/kandev/pluginsdk"
)

const (
	fixtureSubscriptionSourceKey        = "deploy"
	fixtureSubscriptionReportWebhookKey = "subscription-report"
)

type fixtureDeploymentReference struct {
	Env     string `json:"env"`
	Service string `json:"service"`
}

type fixtureSubscriptionReportRequest struct {
	RequestID      string `json:"request_id"`
	IdempotencyKey string `json:"idempotency_key"`
	WorkspaceID    string `json:"workspace_id"`
	TargetKey      string `json:"target_key"`
	Event          string `json:"event"`
	OccurrenceKey  string `json:"occurrence_key"`
	Summary        string `json:"summary"`
}

func (*fixturePlugin) DescribeSubscriptionTarget(_ context.Context, request *pluginsdk.SubscriptionTargetRequest) (*pluginsdk.SubscriptionTargetResponse, error) {
	if request == nil || request.SourceKey != fixtureSubscriptionSourceKey {
		return &pluginsdk.SubscriptionTargetResponse{Status: "not_found"}, nil
	}
	var reference fixtureDeploymentReference
	if err := json.Unmarshal(request.Ref, &reference); err != nil ||
		(reference.Env != "staging" && reference.Env != "prod") ||
		strings.TrimSpace(reference.Service) == "" {
		return &pluginsdk.SubscriptionTargetResponse{Status: "invalid", Reason: "reference requires a supported environment and service"}, nil
	}
	label := reference.Env + "/" + reference.Service
	return &pluginsdk.SubscriptionTargetResponse{
		Status: "active", TargetKey: label, Label: label, CurrentState: "running",
	}, nil
}

func (p *fixturePlugin) reportSubscriptionOccurrence(ctx context.Context, request *pluginsdk.WebhookRequest) (*pluginsdk.WebhookResponse, error) {
	var report fixtureSubscriptionReportRequest
	if err := json.Unmarshal(request.Body, &report); err != nil ||
		report.RequestID == "" || report.IdempotencyKey == "" ||
		report.WorkspaceID == "" || report.TargetKey == "" ||
		report.Event == "" || report.OccurrenceKey == "" {
		return &pluginsdk.WebhookResponse{Status: 400, Body: []byte("invalid subscription report")}, nil
	}

	host := p.Host()
	if host == nil {
		return &pluginsdk.WebhookResponse{Status: 503, Body: []byte("subscription reporting unavailable")}, nil
	}
	exact, ok := host.(pluginsdk.ExactHost)
	if !ok {
		return &pluginsdk.WebhookResponse{Status: 503, Body: []byte("subscription reporting unavailable")}, nil
	}
	capability, err := exact.GetCapabilityContext(ctx, report.WorkspaceID)
	if err != nil || capability == nil {
		return &pluginsdk.WebhookResponse{Status: 503, Body: []byte("subscription reporting unavailable")}, nil
	}
	reporter, ok := pluginsdk.HostSubscriptionSources(host)
	if !ok {
		return &pluginsdk.WebhookResponse{Status: 503, Body: []byte("subscription reporting unavailable")}, nil
	}
	result, err := reporter.Report(ctx, pluginsdk.SubscriptionOccurrenceReport{
		RequestID: report.RequestID, WorkspaceID: report.WorkspaceID,
		IdempotencyKey: report.IdempotencyKey, ApprovalRevision: capability.ApprovalRevision,
		ManifestDigest: capability.ManifestDigest, SourceKey: fixtureSubscriptionSourceKey,
		TargetKey: report.TargetKey, Event: report.Event,
		OccurrenceKey: report.OccurrenceKey, Summary: report.Summary,
	})
	if err != nil || result == nil {
		return &pluginsdk.WebhookResponse{Status: 503, Body: []byte("subscription reporting unavailable")}, nil
	}
	return &pluginsdk.WebhookResponse{Status: 200, Body: []byte(result.Status)}, nil
}
