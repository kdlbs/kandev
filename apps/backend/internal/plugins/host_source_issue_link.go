package plugins

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strings"

	"github.com/kdlbs/kandev/apps/backend/internal/plugins/state"
	"github.com/kdlbs/kandev/pluginsdk"
)

type exactSourceIssueLinkManager struct{ host *pluginHost }

func (h *pluginHost) SourceIssueLinks() pluginsdk.ExactSourceIssueLinkManager {
	return exactSourceIssueLinkManager{host: h}
}

func (m exactSourceIssueLinkManager) Link(
	ctx context.Context,
	command pluginsdk.SourceIssueLinkCommand,
) (*pluginsdk.CommandResult, *pluginsdk.SourceIssueWritebackReceipt, error) {
	if err := validateSourceIssueLinkCommand(command); err != nil {
		return &pluginsdk.CommandResult{Status: pluginsdk.CommandInvalid, Reason: "invalid_request"}, nil, nil
	}
	if m.host.service == nil || m.host.installationID == "" {
		return &pluginsdk.CommandResult{Status: pluginsdk.CommandUnavailable, Reason: "authorization_unavailable"}, nil, nil
	}
	digest, err := sourceIssueLinkDigest(command)
	if err != nil {
		return &pluginsdk.CommandResult{Status: pluginsdk.CommandInvalid, Reason: "invalid_request"}, nil, nil
	}
	if hook := m.host.service.sourceIssueLinkLockHook; hook != nil {
		hook(command.RequestID)
	}
	// Keep authorization, the link insert, and command completion in one short
	// critical section. No network I/O happens here.
	m.host.service.approvalEffectMu.Lock()
	defer m.host.service.approvalEffectMu.Unlock()
	store, record, replayed, result := m.host.admitSourceIssueLinkLocked(ctx, command, digest)
	if result != nil {
		return result, nil, nil
	}
	if m.host.sourceIssueController == nil {
		return m.host.finishSourceIssueLink(ctx, store, record, pluginsdk.CommandUnsupported, "source_issue_controller_unavailable", replayed)
	}
	if err := m.host.sourceIssueController.ValidateSourceIssueLink(ctx, SourceIssueLinkInput{
		WorkspaceID: command.WorkspaceID, TaskID: command.TaskID, Provider: command.Provider,
		SourceID: command.SourceID, SourceURL: command.SourceURL,
		ExpectedTaskResourceVersion: command.ExpectedTaskResourceVersion,
	}); err != nil {
		status, reason := sourceIssueErrorResult(err)
		if status == pluginsdk.CommandUnavailable {
			return &pluginsdk.CommandResult{Status: status, Reason: reason}, nil, nil
		}
		return m.host.finishSourceIssueLink(ctx, store, record, status, reason, replayed)
	}
	_, insertedReplay, err := store.LinkTaskSourceIssue(ctx, state.SourceIssueLink{
		WorkspaceID: command.WorkspaceID, TaskID: command.TaskID, Provider: command.Provider,
		InstallationID: m.host.installationID, SourceID: command.SourceID, SourceURL: command.SourceURL,
	}, command.ExpectedTaskResourceVersion)
	switch {
	case errors.Is(err, state.ErrSourceIssueLinkConflict):
		return m.host.finishSourceIssueLink(ctx, store, record, pluginsdk.CommandConflict, "source_issue_link_conflict", replayed)
	case errors.Is(err, state.ErrSourceIssueLinkStale):
		return m.host.finishSourceIssueLink(ctx, store, record, pluginsdk.CommandConflict, "source_link_changed", replayed)
	case errors.Is(err, state.ErrSourceIssueLinkTaskNotFound):
		return m.host.finishSourceIssueLink(ctx, store, record, pluginsdk.CommandNotFound, "task_not_found", replayed)
	case err != nil:
		return &pluginsdk.CommandResult{Status: pluginsdk.CommandUnavailable, Reason: "source_issue_link_unavailable"}, nil, nil
	}
	return m.host.finishSourceIssueLink(ctx, store, record, pluginsdk.CommandApplied, "", insertedReplay)
}

// admitSourceIssueLinkLocked runs the installation, manifest, provider, and
// approval checks and records the command intent. The caller holds
// approvalEffectMu.
func (h *pluginHost) admitSourceIssueLinkLocked(
	ctx context.Context,
	command pluginsdk.SourceIssueLinkCommand,
	digest string,
) (*state.CommandStore, state.CommandRecord, bool, *pluginsdk.CommandResult) {
	installed := h.service.installedRecordByInstallationID(h.installationID)
	if installed == nil || (h.pluginID != "" && installed.ID != h.pluginID) {
		return nil, state.CommandRecord{}, false, &pluginsdk.CommandResult{Status: pluginsdk.CommandDenied, Reason: string(ApprovalDenyForeignInstallation)}
	}
	manifestDigest := ManifestCapabilityDigest(installed.Manifest)
	if command.ManifestDigest != manifestDigest || !manifestDeclaresSourceIssueProvider(installed.Manifest, command.Provider) {
		return nil, state.CommandRecord{}, false, &pluginsdk.CommandResult{Status: pluginsdk.CommandDenied, Reason: string(ApprovalDenyUnavailableCapability)}
	}
	if owner, found := h.service.registry.activeSourceIssueProviderOwner(command.Provider, h.pluginID); found {
		return nil, state.CommandRecord{}, false, &pluginsdk.CommandResult{Status: pluginsdk.CommandDenied, Reason: "source_issue_provider_owned_elsewhere:" + owner}
	}
	decision := h.service.authorizePluginCapability(h.installationID, command.WorkspaceID, "host.v2.write:source_issues",
		command.ApprovalRevision, CanonicalApprovalDigest("capability-context", command.WorkspaceID, exactSourceIssueLinkMethod),
		CanonicalApprovalDigest("host-method", exactSourceIssueLinkMethod))
	if !decision.Allowed {
		return nil, state.CommandRecord{}, false, &pluginsdk.CommandResult{Status: pluginsdk.CommandDenied, Reason: string(decision.Reason)}
	}
	store := h.commandStore
	if store == nil {
		store = h.service.exactCommandStoreDep()
	}
	if store == nil {
		return nil, state.CommandRecord{}, false, &pluginsdk.CommandResult{Status: pluginsdk.CommandUnavailable, Reason: exactReasonCommandStoreUnavailable}
	}
	record, replayed, err := store.Admit(ctx, state.CommandIntent{
		InstallationID: h.installationID, WorkspaceID: command.WorkspaceID, RequestID: command.RequestID,
		IdempotencyKey: command.IdempotencyKey, Method: exactSourceIssueLinkMethod,
		CapabilityID: "host.v2.write:source_issues", PayloadDigest: digest, TargetID: command.TaskID,
		ExpectedResourceVersion: command.ExpectedTaskResourceVersion,
		ApprovalRevision:        command.ApprovalRevision, ManifestDigest: manifestDigest,
	})
	if errors.Is(err, state.ErrCommandPayloadConflict) {
		return nil, state.CommandRecord{}, false, &pluginsdk.CommandResult{Status: pluginsdk.CommandConflict, Reason: "idempotency_payload_mismatch"}
	}
	if err != nil {
		return nil, state.CommandRecord{}, false, &pluginsdk.CommandResult{Status: pluginsdk.CommandUnavailable, Reason: "command_admission_unavailable"}
	}
	if replayed && record.Receipt.State == exactReceiptStateCompleted {
		return nil, state.CommandRecord{}, true, replaySourceIssueLink(record)
	}
	return store, record, replayed, nil
}

// finishSourceIssueLink stores one stable success status and derives the
// caller-facing replay status from the stored result.
func (h *pluginHost) finishSourceIssueLink(
	ctx context.Context,
	store *state.CommandStore,
	record state.CommandRecord,
	status pluginsdk.CommandStatus,
	reason string,
	callerReplay bool,
) (*pluginsdk.CommandResult, *pluginsdk.SourceIssueWritebackReceipt, error) {
	completed, err := store.Complete(ctx, record.Intent.OperationID, string(status), reason, record.Intent.TargetID, "")
	if errors.Is(err, state.ErrCommandCompletionConflict) {
		completed, err = store.Get(ctx, record.Intent.OperationID)
	}
	if err != nil {
		return &pluginsdk.CommandResult{Status: pluginsdk.CommandUnavailable, Reason: "command_receipt_unavailable"}, nil, nil
	}
	result := commandResultFromRecord(completed)
	if callerReplay && result.Status == pluginsdk.CommandApplied {
		result.Status = pluginsdk.CommandAlreadyApplied
		if result.Receipt != nil {
			result.Receipt.Status = pluginsdk.CommandAlreadyApplied
		}
	}
	return result, nil, nil
}

func replaySourceIssueLink(record state.CommandRecord) *pluginsdk.CommandResult {
	result := commandResultFromRecord(record)
	if result.Status == pluginsdk.CommandApplied {
		result.Status = pluginsdk.CommandAlreadyApplied
		if result.Receipt != nil {
			result.Receipt.Status = pluginsdk.CommandAlreadyApplied
		}
	}
	return result
}

func validateSourceIssueLinkCommand(command pluginsdk.SourceIssueLinkCommand) error {
	if !isBoundedApprovalIdentifier(command.RequestID) || !isBoundedApprovalIdentifier(command.WorkspaceID) ||
		!isBoundedApprovalIdentifier(command.TaskID) || !isBoundedApprovalIdentifier(command.IdempotencyKey) ||
		!isBoundedApprovalIdentifier(command.ExpectedTaskResourceVersion) ||
		!isBoundedApprovalIdentifier(command.SourceID) || command.ApprovalRevision == 0 ||
		!isBoundedApprovalIdentifier(command.ManifestDigest) {
		return errors.New("required source issue link identity is missing or invalid")
	}
	if !isSourceIssueProviderID(command.Provider) {
		return errors.New("source issue provider is invalid")
	}
	if !validSourceIssueURL(command.SourceURL) {
		return errors.New("source issue url must be an absolute http(s) URL without user info")
	}
	return nil
}

func isSourceIssueProviderID(value string) bool {
	if len(value) == 0 || len(value) > 64 {
		return false
	}
	for index, r := range value {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
		case index > 0 && (r == '.' || r == '_' || r == '-'):
		default:
			return false
		}
	}
	return true
}

func validSourceIssueURL(value string) bool {
	if len(value) == 0 || len(value) > 4096 || strings.TrimSpace(value) != value || strings.ContainsRune(value, '\x00') {
		return false
	}
	parsed, err := url.Parse(value)
	if err != nil || !parsed.IsAbs() || parsed.Host == "" || parsed.User != nil {
		return false
	}
	return parsed.Scheme == "http" || parsed.Scheme == "https"
}

func sourceIssueLinkDigest(command pluginsdk.SourceIssueLinkCommand) (string, error) {
	payload := struct {
		WorkspaceID                 string `json:"workspace_id"`
		TaskID                      string `json:"task_id"`
		ExpectedTaskResourceVersion string `json:"expected_task_resource_version"`
		Provider                    string `json:"provider"`
		SourceID                    string `json:"source_id"`
		SourceURL                   string `json:"source_url"`
	}{command.WorkspaceID, command.TaskID, command.ExpectedTaskResourceVersion, command.Provider, command.SourceID, command.SourceURL}
	encoded, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	return CanonicalApprovalDigest(string(encoded)), nil
}
