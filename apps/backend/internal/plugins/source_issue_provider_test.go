package plugins

import (
	"context"
	"errors"
	"testing"

	hcplugin "github.com/hashicorp/go-plugin"
	"github.com/kdlbs/kandev/apps/backend/internal/plugins/manifest"
	"github.com/kdlbs/kandev/apps/backend/internal/plugins/store"
	"github.com/kdlbs/kandev/pluginsdk"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestSourceIssueProviderOwnership(t *testing.T) {
	svc, _, _ := newTestService(t)
	first := &store.Record{
		Manifest: manifest.Manifest{
			ID: "kandev-plugin-first", Capabilities: manifest.Capabilities{APIWrite: []string{"source_issues"}},
			SourceIssueProviders: []string{"acme"},
		},
		Status: StatusActive,
	}
	svc.registry.Add(first)

	candidate := &manifest.Manifest{
		ID: "kandev-plugin-second", Capabilities: manifest.Capabilities{APIWrite: []string{"source_issues"}},
		SourceIssueProviders: []string{"acme"},
	}
	if err := svc.ensureOwnershipAvailable(candidate); err == nil {
		t.Fatal("second active owner was accepted")
	}
	upgrade := *first
	upgrade.SourceIssueProviders = []string{"acme"}
	if err := svc.ensureOwnershipAvailable(&upgrade.Manifest); err != nil {
		t.Fatalf("in-place owner upgrade rejected: %v", err)
	}
	reserved := *candidate
	reserved.SourceIssueProviders = []string{"jira"}
	if err := svc.ensureOwnershipAvailable(&reserved); err == nil {
		t.Fatal("reserved native provider was accepted")
	}

	if err := svc.Disable(first.ID); err != nil {
		t.Fatalf("disable owner: %v", err)
	}
	if err := svc.ensureOwnershipAvailable(candidate); err != nil {
		t.Fatalf("disabled owner retained the provider: %v", err)
	}
}

func TestSourceIssueProviderOwnershipKeepsNativeProvidersReserved(t *testing.T) {
	svc, _, _ := newTestService(t)
	for _, provider := range []string{"jira", "linear"} {
		candidate := &manifest.Manifest{
			ID: "kandev-plugin-" + provider, Capabilities: manifest.Capabilities{APIWrite: []string{"source_issues"}},
			SourceIssueProviders: []string{provider},
		}
		if err := svc.ensureOwnershipAvailable(candidate); err == nil {
			t.Fatalf("reserved provider %q was accepted", provider)
		}
	}
}

func TestManifestCapabilityDigestBindsSourceIssueProviders(t *testing.T) {
	legacy, err := manifest.Parse([]byte(sourceIssueDigestManifest))
	if err != nil {
		t.Fatalf("parse legacy manifest: %v", err)
	}
	withProvider, err := manifest.Parse([]byte(sourceIssueDigestManifest + "source_issue_providers: [acme]\n"))
	if err != nil {
		t.Fatalf("parse provider manifest: %v", err)
	}
	if ManifestCapabilityDigest(*legacy) == ManifestCapabilityDigest(*withProvider) {
		t.Fatal("provider declaration did not bind the capability digest")
	}
	reordered, err := manifest.Parse([]byte(sourceIssueDigestManifest + "source_issue_providers: [tracker, acme]\n"))
	if err != nil {
		t.Fatalf("parse reordered manifest: %v", err)
	}
	ordered, err := manifest.Parse([]byte(sourceIssueDigestManifest + "source_issue_providers: [acme, tracker]\n"))
	if err != nil {
		t.Fatalf("parse ordered manifest: %v", err)
	}
	if ManifestCapabilityDigest(*reordered) != ManifestCapabilityDigest(*ordered) {
		t.Fatal("provider order changed the capability digest")
	}
}

const sourceIssueDigestManifest = `
id: "kandev-plugin-tracker"
api_version: 1
version: "1.0.0"
display_name: "Tracker"
description: "Tracker write-back"
author: "kandev"
categories: ["connector"]
base_url: "http://localhost:9100"
endpoints:
  health: "/health"
  events: "/events"
  webhooks: "/webhooks/{webhook_key}"
capabilities:
  api_write: ["source_issues"]
min_kandev_version: "0.106.0"
`

type sourceIssueProviderPluginStub struct {
	capabilitiesRequest *pluginsdk.SourceIssueProviderCapabilitiesRequest
	writebackRequest    *pluginsdk.SourceIssueProviderWritebackRequest
	omitRevision        bool
	omitReceipt         bool
}

func (*sourceIssueProviderPluginStub) OnEvent(context.Context, *pluginsdk.Event) error { return nil }

func (*sourceIssueProviderPluginStub) HandleWebhook(context.Context, *pluginsdk.WebhookRequest) (*pluginsdk.WebhookResponse, error) {
	return &pluginsdk.WebhookResponse{Status: 200}, nil
}

func (p *sourceIssueProviderPluginStub) GetSourceIssueProviderCapabilities(
	_ context.Context,
	request *pluginsdk.SourceIssueProviderCapabilitiesRequest,
) (*pluginsdk.SourceIssueProviderCapabilitiesResponse, error) {
	p.capabilitiesRequest = request
	revision := "revision-7"
	if p.omitRevision {
		revision = ""
	}
	return &pluginsdk.SourceIssueProviderCapabilitiesResponse{
		SourceId: request.GetSourceId(), Identifier: "ACME-7", Url: "https://tracker.example/ACME-7",
		Title: "Fix the widget", StatusId: "open", StatusName: "Open",
		Transitions: []*pluginsdk.SourceIssueProviderTransition{{TargetId: "done", TargetName: "Done"}},
		Operations:  []string{"worklog", "comment", "dangerous", "comment"},
		Revision:    revision,
	}, nil
}

func (p *sourceIssueProviderPluginStub) ApplySourceIssueProviderWriteback(
	_ context.Context,
	request *pluginsdk.SourceIssueProviderWritebackRequest,
) (*pluginsdk.SourceIssueProviderWritebackResponse, error) {
	p.writebackRequest = request
	if request.GetExpectedRevision() == "stale" {
		return nil, status.Error(codes.FailedPrecondition, "revision changed")
	}
	if p.omitReceipt {
		return &pluginsdk.SourceIssueProviderWritebackResponse{}, nil
	}
	return &pluginsdk.SourceIssueProviderWritebackResponse{ReceiptId: "provider-receipt-7"}, nil
}

func TestSourceIssueProviderDispatch(t *testing.T) {
	svc, _, fakeRuntime := newTestService(t)
	implementation := &sourceIssueProviderPluginStub{}
	client, _ := hcplugin.TestPluginGRPCConn(t, false, map[string]hcplugin.Plugin{
		pluginsdk.PluginMapKey: &pluginsdk.GRPCPlugin{Impl: implementation},
	})
	t.Cleanup(func() { _ = client.Close() })
	raw, err := client.Dispense(pluginsdk.PluginMapKey)
	if err != nil {
		t.Fatalf("dispense: %v", err)
	}
	fakeRuntime.setRemote(raw.(*pluginsdk.RemotePlugin))

	record := &store.Record{
		Manifest: manifest.Manifest{
			ID:                   "kandev-plugin-tracker",
			Capabilities:         manifest.Capabilities{APIRead: []string{"source_issues"}, APIWrite: []string{"source_issues"}},
			SourceIssueProviders: []string{"acme"},
		},
		Status: StatusActive, InstallationID: "installation-acme",
	}
	svc.registry.Add(record)
	fakeRuntime.running[record.ID] = true
	if _, err := svc.approvalGrant(record.InstallationID, "workspace-1", 1, ManifestCapabilityDigest(record.Manifest),
		[]string{"host.v2.read:source_issues", "host.v2.write:source_issues"}, "human", "grant", "audit-1"); err != nil {
		t.Fatalf("grant: %v", err)
	}

	binding := SourceIssueProviderBinding{
		WorkspaceID: "workspace-1", TaskID: "task-1", Provider: "acme",
		InstallationID: record.InstallationID, SourceID: "issue-7",
	}
	capabilities, err := svc.GetSourceIssueProviderCapabilities(context.Background(), binding)
	if err != nil {
		t.Fatalf("GetSourceIssueProviderCapabilities: %v", err)
	}
	if capabilities.Identifier != "ACME-7" || capabilities.Revision != "revision-7" ||
		len(capabilities.Operations) != 2 || capabilities.Operations[0] != "comment" || capabilities.Operations[1] != "worklog" {
		t.Fatalf("capabilities = %+v", capabilities)
	}
	if capabilities.Generation == "" {
		t.Fatal("capabilities did not bind the dispatch generation")
	}

	sent := false
	receiptID, err := svc.ApplySourceIssueProviderWriteback(context.Background(), binding, SourceIssueProviderWriteback{
		OperationID: "operation-1", Operation: "comment", ExpectedRevision: capabilities.Revision,
		ExpectedGeneration: capabilities.Generation, Body: "ready",
	}, func() error { sent = true; return nil })
	if err != nil || !sent || receiptID != "provider-receipt-7" {
		t.Fatalf("writeback receipt=%q sent=%v err=%v", receiptID, sent, err)
	}
	if request := implementation.writebackRequest; request == nil || request.GetOperationId() != "operation-1" {
		t.Fatalf("provider request = %+v", request)
	}

	if _, err := svc.ApplySourceIssueProviderWriteback(context.Background(), binding, SourceIssueProviderWriteback{
		OperationID: "operation-2", Operation: "comment", ExpectedRevision: "stale",
		ExpectedGeneration: capabilities.Generation, Body: "ready",
	}, func() error { return nil }); err == nil {
		t.Fatal("provider rejection was not surfaced")
	} else {
		var sourceErr *SourceIssueError
		if !errors.As(err, &sourceErr) || sourceErr.Kind != SourceIssueErrorStale {
			t.Fatalf("provider rejection = %v, want stale", err)
		}
	}
	if request := implementation.writebackRequest; request == nil || request.GetExpectedRevision() != "stale" {
		t.Fatalf("stale revision was not forwarded: %+v", request)
	}

	beforeReservationFailure := implementation.writebackRequest
	reservationErr := errors.New("reservation failed")
	if _, err := svc.ApplySourceIssueProviderWriteback(context.Background(), binding, SourceIssueProviderWriteback{
		OperationID: "operation-reservation", Operation: "comment", ExpectedRevision: capabilities.Revision,
		ExpectedGeneration: capabilities.Generation, Body: "ready",
	}, func() error { return reservationErr }); !errors.Is(err, reservationErr) {
		t.Fatalf("reservation failure = %v", err)
	}
	if implementation.writebackRequest != beforeReservationFailure {
		t.Fatal("reservation failure still reached the provider")
	}

	beforeMissingRevision := implementation.writebackRequest
	if _, err := svc.ApplySourceIssueProviderWriteback(context.Background(), binding, SourceIssueProviderWriteback{
		OperationID: "operation-3", Operation: "comment", ExpectedRevision: "",
		ExpectedGeneration: capabilities.Generation, Body: "ready",
	}, func() error { return nil }); err == nil {
		t.Fatal("missing revision was accepted")
	} else {
		var sourceErr *SourceIssueError
		if !errors.As(err, &sourceErr) || sourceErr.Kind != SourceIssueErrorStale {
			t.Fatalf("missing revision = %v, want stale", err)
		}
	}
	if implementation.writebackRequest != beforeMissingRevision {
		t.Fatal("missing revision reached the provider")
	}

	implementation.omitRevision = true
	if _, err := svc.GetSourceIssueProviderCapabilities(context.Background(), binding); err == nil {
		t.Fatal("capabilities without a revision were accepted")
	} else {
		var sourceErr *SourceIssueError
		if !errors.As(err, &sourceErr) || sourceErr.Kind != SourceIssueErrorStale {
			t.Fatalf("missing observation revision = %v, want stale", err)
		}
	}
	implementation.omitRevision = false

	implementation.omitReceipt = true
	if _, err := svc.ApplySourceIssueProviderWriteback(context.Background(), binding, SourceIssueProviderWriteback{
		OperationID: "operation-empty-receipt", Operation: "comment", ExpectedRevision: capabilities.Revision,
		ExpectedGeneration: capabilities.Generation, Body: "ready",
	}, func() error { return nil }); err == nil {
		t.Fatal("empty provider receipt was accepted")
	} else {
		var sourceErr *SourceIssueError
		if !errors.As(err, &sourceErr) || sourceErr.Kind != SourceIssueErrorUncertain {
			t.Fatalf("empty provider receipt = %v, want uncertain", err)
		}
	}
	implementation.omitReceipt = false

	if _, err := svc.GrantCapabilityApproval(record.InstallationID, "workspace-1", 2,
		ManifestCapabilityDigest(record.Manifest), []string{"host.v2.write:source_issues"},
		"human", "grant", "audit-read-denied"); err != nil {
		t.Fatalf("regrant write-only: %v", err)
	}
	beforeReadDenied := implementation.capabilitiesRequest
	if _, err := svc.GetSourceIssueProviderCapabilities(context.Background(), binding); err == nil {
		t.Fatal("capability read succeeded with only a write grant")
	} else {
		var sourceErr *SourceIssueError
		if !errors.As(err, &sourceErr) || sourceErr.Kind != SourceIssueErrorDenied {
			t.Fatalf("write-only read = %v, want denied", err)
		}
	}
	if implementation.capabilitiesRequest != beforeReadDenied {
		t.Fatal("write-only read reached the provider")
	}
}

func TestSourceIssueProviderRejectsInactiveOrReplacedOwner(t *testing.T) {
	svc, _, _ := newTestService(t)
	record := &store.Record{
		Manifest: manifest.Manifest{
			ID: "kandev-plugin-tracker",
			Capabilities: manifest.Capabilities{
				APIRead: []string{"source_issues"}, APIWrite: []string{"source_issues"},
			},
			SourceIssueProviders: []string{"acme"},
		},
		Status: StatusActive, InstallationID: "installation-old",
	}
	svc.registry.Add(record)
	binding := SourceIssueProviderBinding{
		WorkspaceID: "workspace-1", TaskID: "task-1", Provider: "acme",
		InstallationID: record.InstallationID, SourceID: "issue-7",
	}

	record.Status = StatusDisabled
	svc.registry.Add(record)
	if _, err := svc.GetSourceIssueProviderCapabilities(context.Background(), binding); !errors.Is(err, ErrSourceIssueProviderUnavailable) {
		t.Fatalf("disabled owner error = %v", err)
	}

	replacement := &store.Record{
		Manifest:       record.Manifest,
		Status:         StatusActive,
		InstallationID: "installation-new",
	}
	svc.registry.Add(replacement)
	svc.registry.Remove(record.ID)
	svc.registry.Add(replacement)
	if _, err := svc.GetSourceIssueProviderCapabilities(context.Background(), binding); !errors.Is(err, ErrSourceIssueProviderUnavailable) {
		t.Fatalf("replaced owner error = %v", err)
	}
}

func TestSourceIssueProviderWriteRejectsChangedGeneration(t *testing.T) {
	svc, _, fakeRuntime := newTestService(t)
	implementation := &sourceIssueProviderPluginStub{}
	client, _ := hcplugin.TestPluginGRPCConn(t, false, map[string]hcplugin.Plugin{
		pluginsdk.PluginMapKey: &pluginsdk.GRPCPlugin{Impl: implementation},
	})
	t.Cleanup(func() { _ = client.Close() })
	raw, err := client.Dispense(pluginsdk.PluginMapKey)
	if err != nil {
		t.Fatalf("dispense: %v", err)
	}
	fakeRuntime.setRemote(raw.(*pluginsdk.RemotePlugin))
	record := &store.Record{
		Manifest: manifest.Manifest{
			ID: "kandev-plugin-tracker",
			Capabilities: manifest.Capabilities{
				APIRead: []string{"source_issues"}, APIWrite: []string{"source_issues"},
			},
			SourceIssueProviders: []string{"acme"},
		},
		Status: StatusActive, InstallationID: "installation-acme",
	}
	svc.registry.Add(record)
	fakeRuntime.running[record.ID] = true
	if _, err := svc.approvalGrant(record.InstallationID, "workspace-1", 1, ManifestCapabilityDigest(record.Manifest),
		[]string{"host.v2.read:source_issues", "host.v2.write:source_issues"}, "human", "grant", "audit-generation"); err != nil {
		t.Fatalf("grant: %v", err)
	}
	binding := SourceIssueProviderBinding{
		WorkspaceID: "workspace-1", TaskID: "task-1", Provider: "acme",
		InstallationID: record.InstallationID, SourceID: "issue-7",
	}
	capabilities, err := svc.GetSourceIssueProviderCapabilities(context.Background(), binding)
	if err != nil {
		t.Fatalf("capabilities: %v", err)
	}
	if _, err := svc.ApplySourceIssueProviderWriteback(context.Background(), binding, SourceIssueProviderWriteback{
		OperationID: "operation-generation", Operation: "comment", ExpectedRevision: capabilities.Revision,
		ExpectedGeneration: "replaced-generation", Body: "ready",
	}, func() error { return nil }); err == nil {
		t.Fatal("changed generation was accepted")
	} else {
		var sourceErr *SourceIssueError
		if !errors.As(err, &sourceErr) || sourceErr.Kind != SourceIssueErrorStale {
			t.Fatalf("changed generation = %v, want stale", err)
		}
	}
	if implementation.writebackRequest != nil {
		t.Fatal("changed generation reached the provider")
	}
}

func TestSourceIssueProviderGenerationChangesOnProcessReplacement(t *testing.T) {
	svc, _, _ := newTestService(t)
	record := &store.Record{
		Manifest: manifest.Manifest{
			ID:                   "kandev-plugin-generation",
			Capabilities:         manifest.Capabilities{APIWrite: []string{"source_issues"}},
			SourceIssueProviders: []string{"acme"},
		},
		InstallationID: "installation-generation", Status: StatusActive,
	}
	svc.registry.Add(record)
	first := svc.sourceIssueProviderGeneration(record)
	_ = svc.hostForPlugin(record.ID)
	if sameProcess := svc.sourceIssueProviderGeneration(record); sameProcess != first {
		t.Fatalf("non-spawn Host build changed the generation: %q != %q", sameProcess, first)
	}
	_ = svc.hostForPluginForProcess(record.ID)
	if replaced := svc.sourceIssueProviderGeneration(record); replaced == first {
		t.Fatalf("process replacement did not change the generation: %q", first)
	}
}
