package pluginsdk

import (
	"context"

	pluginv1 "github.com/kdlbs/kandev/pluginsdk/proto/kandev/plugin/v1"
)

type SourceIssueTransition struct {
	TargetID   string
	TargetName string
}

type SourceIssueCapabilities struct {
	WorkspaceID         string
	TaskID              string
	TaskResourceVersion string
	Provider            string
	SourceID            string
	Identifier          string
	URL                 string
	Title               string
	StatusID            string
	StatusName          string
	Transitions         []SourceIssueTransition
	Operations          []string
	// Revision is the provider's opaque tracker revision token. The Host
	// passes it back to the provider before a conditional write.
	Revision string
	// Generation and InstallationID are Host-internal dispatch identity. They
	// are set only for plugin-owned providers and are not part of the Host RPC
	// item.
	Generation      string
	InstallationID  string
	ResourceVersion string
	ObservedAt      string
	Receipt         HostReadReceipt
}

type SourceIssueCapabilitiesQuery struct {
	RequestID   string
	WorkspaceID string
	TaskID      string
}

type SourceIssueWritebackCommand struct {
	RequestID                     string
	WorkspaceID                   string
	TaskID                        string
	IdempotencyKey                string
	ExpectedTaskResourceVersion   string
	ExpectedSourceResourceVersion string
	ApprovalRevision              uint64
	ManifestDigest                string
	Body                          string
	TargetID                      string
	// Worklog fields are populated only by LogSourceIssueWorkExact.
	SessionID       string
	DurationSeconds int32
	StartedAt       string
	Comment         string
}

type SourceIssueWritebackReceipt struct {
	ReceiptID             string
	OperationID           string
	InstallationID        string
	WorkspaceID           string
	TaskID                string
	Provider              string
	SourceID              string
	Operation             string
	State                 string
	Status                CommandStatus
	Reason                string
	ProviderReceiptID     string
	ExpectedSourceVersion string
	CreatedAt             string
	UpdatedAt             string
}

type ExactSourceIssueWritebackManager interface {
	GetCapabilities(ctx context.Context, query SourceIssueCapabilitiesQuery) (*CommandResult, *SourceIssueCapabilities, *HostReadReceipt, error)
	Comment(ctx context.Context, command SourceIssueWritebackCommand) (*CommandResult, *SourceIssueWritebackReceipt, error)
	Transition(ctx context.Context, command SourceIssueWritebackCommand) (*CommandResult, *SourceIssueWritebackReceipt, error)
}

type ExactSourceIssueWritebackHost interface {
	SourceIssueWriteback() ExactSourceIssueWritebackManager
}

func HostSourceIssueWriteback(host Host) (ExactSourceIssueWritebackManager, bool) {
	extended, ok := host.(ExactSourceIssueWritebackHost)
	if !ok || extended.SourceIssueWriteback() == nil {
		return nil, false
	}
	return extended.SourceIssueWriteback(), true
}

// SourceIssueLinkCommand establishes the first source-issue association for a
// task. External identity is Host-derived; the caller supplies only the
// provider and its opaque issue identity.
type SourceIssueLinkCommand struct {
	RequestID                   string
	WorkspaceID                 string
	TaskID                      string
	IdempotencyKey              string
	ExpectedTaskResourceVersion string
	Provider                    string
	SourceID                    string
	SourceURL                   string
	ApprovalRevision            uint64
	ManifestDigest              string
}

// ExactSourceIssueLinkManager is the optional link extension. Existing SDK
// consumers are unaffected because it is discovered separately.
type ExactSourceIssueLinkManager interface {
	Link(ctx context.Context, command SourceIssueLinkCommand) (*CommandResult, *SourceIssueWritebackReceipt, error)
}

type ExactSourceIssueLinkHost interface {
	SourceIssueLinks() ExactSourceIssueLinkManager
}

func HostSourceIssueLink(host Host) (ExactSourceIssueLinkManager, bool) {
	extended, ok := host.(ExactSourceIssueLinkHost)
	if !ok || extended.SourceIssueLinks() == nil {
		return nil, false
	}
	return extended.SourceIssueLinks(), true
}

// SourceIssueWorklogCommand books a session's work against the linked issue.
// StartedAt is RFC 3339; the Host normalizes it to UTC for the payload digest.
type SourceIssueWorklogCommand struct {
	RequestID                     string
	WorkspaceID                   string
	TaskID                        string
	SessionID                     string
	IdempotencyKey                string
	ExpectedTaskResourceVersion   string
	ExpectedSourceResourceVersion string
	DurationSeconds               int32
	StartedAt                     string
	Comment                       string
	ApprovalRevision              uint64
	ManifestDigest                string
}

// ExactSourceIssueWorklogManager is the optional worklog extension.
type ExactSourceIssueWorklogManager interface {
	Log(ctx context.Context, command SourceIssueWorklogCommand) (*CommandResult, *SourceIssueWritebackReceipt, error)
}

type ExactSourceIssueWorklogHost interface {
	SourceIssueWorklog() ExactSourceIssueWorklogManager
}

func HostSourceIssueWorklog(host Host) (ExactSourceIssueWorklogManager, bool) {
	extended, ok := host.(ExactSourceIssueWorklogHost)
	if !ok || extended.SourceIssueWorklog() == nil {
		return nil, false
	}
	return extended.SourceIssueWorklog(), true
}

type grpcExactSourceIssueLinkManager struct{ client pluginv1.HostClient }

func (m grpcExactSourceIssueLinkManager) Link(ctx context.Context, command SourceIssueLinkCommand) (*CommandResult, *SourceIssueWritebackReceipt, error) {
	response, err := m.client.LinkTaskSourceIssueExact(ctx, &pluginv1.LinkTaskSourceIssueExactRequest{
		RequestId: command.RequestID, WorkspaceId: command.WorkspaceID, TaskId: command.TaskID,
		IdempotencyKey: command.IdempotencyKey, ExpectedTaskResourceVersion: command.ExpectedTaskResourceVersion,
		Provider: command.Provider, SourceId: command.SourceID, SourceUrl: command.SourceURL,
		ApprovalRevision: command.ApprovalRevision, ManifestDigest: command.ManifestDigest,
	})
	if err != nil {
		return nil, nil, err
	}
	return commandResultFromProto(response.GetResult()), sourceIssueWritebackReceiptFromProto(response.GetReceipt()), nil
}

type grpcExactSourceIssueWorklogManager struct{ client pluginv1.HostClient }

func (m grpcExactSourceIssueWorklogManager) Log(ctx context.Context, command SourceIssueWorklogCommand) (*CommandResult, *SourceIssueWritebackReceipt, error) {
	response, err := m.client.LogSourceIssueWorkExact(ctx, &pluginv1.LogSourceIssueWorkExactRequest{
		RequestId: command.RequestID, WorkspaceId: command.WorkspaceID, TaskId: command.TaskID,
		SessionId: command.SessionID, IdempotencyKey: command.IdempotencyKey,
		ExpectedTaskResourceVersion:   command.ExpectedTaskResourceVersion,
		ExpectedSourceResourceVersion: command.ExpectedSourceResourceVersion,
		DurationSeconds:               command.DurationSeconds, StartedAt: command.StartedAt,
		Comment: command.Comment, ApprovalRevision: command.ApprovalRevision, ManifestDigest: command.ManifestDigest,
	})
	if err != nil {
		return nil, nil, err
	}
	return commandResultFromProto(response.GetResult()), sourceIssueWritebackReceiptFromProto(response.GetReceipt()), nil
}

type grpcExactSourceIssueWritebackManager struct{ client pluginv1.HostClient }

func (m grpcExactSourceIssueWritebackManager) GetCapabilities(ctx context.Context, query SourceIssueCapabilitiesQuery) (*CommandResult, *SourceIssueCapabilities, *HostReadReceipt, error) {
	response, err := m.client.GetSourceIssueCapabilitiesExact(ctx, &pluginv1.GetSourceIssueCapabilitiesExactRequest{
		RequestId: query.RequestID, WorkspaceId: query.WorkspaceID, TaskId: query.TaskID,
	})
	if err != nil {
		return nil, nil, nil, err
	}
	receipt := hostReadReceiptFromProto(response.GetReceipt())
	return commandResultFromProto(response.GetResult()), sourceIssueCapabilitiesFromProto(response.GetItem()), &receipt, nil
}

func (m grpcExactSourceIssueWritebackManager) Comment(ctx context.Context, command SourceIssueWritebackCommand) (*CommandResult, *SourceIssueWritebackReceipt, error) {
	response, err := m.client.CommentSourceIssueExact(ctx, &pluginv1.CommentSourceIssueExactRequest{
		RequestId: command.RequestID, WorkspaceId: command.WorkspaceID, TaskId: command.TaskID,
		IdempotencyKey: command.IdempotencyKey, ExpectedTaskResourceVersion: command.ExpectedTaskResourceVersion,
		ExpectedSourceResourceVersion: command.ExpectedSourceResourceVersion, Body: command.Body,
		ApprovalRevision: command.ApprovalRevision, ManifestDigest: command.ManifestDigest,
	})
	if err != nil {
		return nil, nil, err
	}
	return commandResultFromProto(response.GetResult()), sourceIssueWritebackReceiptFromProto(response.GetReceipt()), nil
}

func (m grpcExactSourceIssueWritebackManager) Transition(ctx context.Context, command SourceIssueWritebackCommand) (*CommandResult, *SourceIssueWritebackReceipt, error) {
	response, err := m.client.TransitionSourceIssueExact(ctx, &pluginv1.TransitionSourceIssueExactRequest{
		RequestId: command.RequestID, WorkspaceId: command.WorkspaceID, TaskId: command.TaskID,
		IdempotencyKey: command.IdempotencyKey, ExpectedTaskResourceVersion: command.ExpectedTaskResourceVersion,
		ExpectedSourceResourceVersion: command.ExpectedSourceResourceVersion, TargetId: command.TargetID,
		ApprovalRevision: command.ApprovalRevision, ManifestDigest: command.ManifestDigest,
	})
	if err != nil {
		return nil, nil, err
	}
	return commandResultFromProto(response.GetResult()), sourceIssueWritebackReceiptFromProto(response.GetReceipt()), nil
}

func sourceIssueCapabilitiesFromProto(value *pluginv1.ExactSourceIssueCapabilities) *SourceIssueCapabilities {
	if value == nil {
		return nil
	}
	result := &SourceIssueCapabilities{
		WorkspaceID: value.GetWorkspaceId(), TaskID: value.GetTaskId(), TaskResourceVersion: value.GetTaskResourceVersion(),
		Provider: value.GetProvider(), SourceID: value.GetSourceId(), Identifier: value.GetIdentifier(),
		URL: value.GetUrl(), Title: value.GetTitle(), StatusID: value.GetStatusId(), StatusName: value.GetStatusName(),
		Operations: append([]string(nil), value.GetOperations()...), Revision: value.GetRevision(),
		ResourceVersion: value.GetResourceVersion(), ObservedAt: value.GetObservedAt(),
	}
	for _, transition := range value.GetTransitions() {
		result.Transitions = append(result.Transitions, SourceIssueTransition{TargetID: transition.GetTargetId(), TargetName: transition.GetTargetName()})
	}
	return result
}

func sourceIssueCapabilitiesToProto(value *SourceIssueCapabilities) *pluginv1.ExactSourceIssueCapabilities {
	if value == nil {
		return nil
	}
	result := &pluginv1.ExactSourceIssueCapabilities{
		WorkspaceId: value.WorkspaceID, TaskId: value.TaskID, TaskResourceVersion: value.TaskResourceVersion,
		Provider: value.Provider, SourceId: value.SourceID, Identifier: value.Identifier,
		Url: value.URL, Title: value.Title, StatusId: value.StatusID, StatusName: value.StatusName,
		Operations: append([]string(nil), value.Operations...), Revision: value.Revision,
		ResourceVersion: value.ResourceVersion, ObservedAt: value.ObservedAt,
	}
	for _, transition := range value.Transitions {
		result.Transitions = append(result.Transitions, &pluginv1.SourceIssueTransition{TargetId: transition.TargetID, TargetName: transition.TargetName})
	}
	return result
}

func sourceIssueWritebackReceiptFromProto(value *pluginv1.SourceIssueWritebackReceipt) *SourceIssueWritebackReceipt {
	if value == nil {
		return nil
	}
	return &SourceIssueWritebackReceipt{
		ReceiptID: value.GetReceiptId(), OperationID: value.GetOperationId(), InstallationID: value.GetInstallationId(),
		WorkspaceID: value.GetWorkspaceId(), TaskID: value.GetTaskId(), Provider: value.GetProvider(),
		SourceID: value.GetSourceId(), Operation: value.GetOperation(), State: value.GetState(),
		Status: commandStatusFromProto(value.GetStatus()), Reason: value.GetReason(),
		ProviderReceiptID: value.GetProviderReceiptId(), ExpectedSourceVersion: value.GetExpectedSourceVersion(),
		CreatedAt: value.GetCreatedAt(), UpdatedAt: value.GetUpdatedAt(),
	}
}

func sourceIssueWritebackReceiptToProto(value *SourceIssueWritebackReceipt) *pluginv1.SourceIssueWritebackReceipt {
	if value == nil {
		return nil
	}
	return &pluginv1.SourceIssueWritebackReceipt{
		ReceiptId: value.ReceiptID, OperationId: value.OperationID, InstallationId: value.InstallationID,
		WorkspaceId: value.WorkspaceID, TaskId: value.TaskID, Provider: value.Provider, SourceId: value.SourceID,
		Operation: value.Operation, State: value.State, Status: commandStatusToProto(value.Status),
		Reason: value.Reason, ProviderReceiptId: value.ProviderReceiptID,
		ExpectedSourceVersion: value.ExpectedSourceVersion, CreatedAt: value.CreatedAt, UpdatedAt: value.UpdatedAt,
	}
}
