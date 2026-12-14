package plugins

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/kdlbs/kandev/apps/backend/internal/plugins/state"
	"github.com/kdlbs/kandev/pluginsdk"
)

type SourceIssueErrorKind string

var (
	errSourceIssueSessionNotOnTask = errors.New("plugin source issue session is not on the task")
	errSourceIssueSessionLookup    = errors.New("plugin source issue session lookup is unavailable")
)

const (
	sourceWritebackStateSending   = "sending"
	sourceWritebackStateUncertain = "uncertain"
	sourceWritebackReasonUnknown  = "provider_outcome_unknown"

	sourceIssueOperationComment    = "comment"
	sourceIssueOperationTransition = "transition"
	sourceIssueOperationWorklog    = "worklog"
)

const (
	SourceIssueErrorNotFound           SourceIssueErrorKind = "not_found"
	SourceIssueErrorStale              SourceIssueErrorKind = "stale"
	SourceIssueErrorUnsupported        SourceIssueErrorKind = "unsupported"
	SourceIssueErrorMissingCredentials SourceIssueErrorKind = "missing_credentials"
	SourceIssueErrorDenied             SourceIssueErrorKind = "denied"
	SourceIssueErrorRateLimited        SourceIssueErrorKind = "rate_limited"
	SourceIssueErrorUnavailable        SourceIssueErrorKind = "unavailable"
	SourceIssueErrorUncertain          SourceIssueErrorKind = sourceWritebackStateUncertain
)

// SourceIssueError describes whether a provider operation was rejected,
// unavailable, or may have taken effect.
type SourceIssueError struct {
	Kind  SourceIssueErrorKind
	Cause error
}

func (e *SourceIssueError) Error() string {
	if e == nil {
		return "source issue error"
	}
	if e.Cause == nil {
		return string(e.Kind)
	}
	return fmt.Sprintf("source issue %s: %v", e.Kind, e.Cause)
}

func (e *SourceIssueError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Cause
}

type SourceIssueController interface {
	GetCapabilities(context.Context, string, string) (*pluginsdk.SourceIssueCapabilities, error)
	ApplyWriteback(context.Context, SourceIssueWritebackInput, func() error) (string, error)
	ValidateSourceIssueLink(context.Context, SourceIssueLinkInput) error
	ValidateSourceIssueWritebackReservation(context.Context, SourceIssueWritebackInput) error
}

// SourceIssueLinkInput is the Host-verified association a plugin asks to
// create. The owner installation is supplied by the authenticated Host call,
// never by the request payload.
type SourceIssueLinkInput struct {
	WorkspaceID                 string
	TaskID                      string
	Provider                    string
	SourceID                    string
	SourceURL                   string
	ExpectedTaskResourceVersion string
}

type SourceIssueWritebackInput struct {
	OperationID string
	WorkspaceID string
	TaskID      string
	Provider    string
	SourceID    string
	// ExpectedInstallationID and ExpectedGeneration are set for plugin-owned
	// providers. The reservation rechecks them against the stored link and
	// active dispatch generation. ExpectedSourceIdentifier fences native link
	// identity.
	ExpectedInstallationID        string
	ExpectedGeneration            string
	ExpectedSourceIdentifier      string
	Operation                     string
	ExpectedTaskResourceVersion   string
	ExpectedSourceResourceVersion string
	Body                          string
	TargetID                      string
	SessionID                     string
	DurationSeconds               int32
	StartedAt                     string
	Comment                       string
}

type exactSourceIssueWritebackManager struct{ host *pluginHost }

func (h *pluginHost) SourceIssueWriteback() pluginsdk.ExactSourceIssueWritebackManager {
	return exactSourceIssueWritebackManager{host: h}
}

func (m exactSourceIssueWritebackManager) GetCapabilities(
	ctx context.Context,
	query pluginsdk.SourceIssueCapabilitiesQuery,
) (*pluginsdk.CommandResult, *pluginsdk.SourceIssueCapabilities, *pluginsdk.HostReadReceipt, error) {
	if !isBoundedApprovalIdentifier(query.TaskID) {
		return &pluginsdk.CommandResult{Status: pluginsdk.CommandInvalid, Reason: "invalid_request"}, nil, nil, nil
	}
	identity, unlock, err := m.host.exactReadAdmission(ctx, query.RequestID, query.WorkspaceID,
		exactReadSourceIssueCapabilities, "host.v2.read:source_issues", query.TaskID)
	if err != nil {
		return nil, nil, nil, err
	}
	// Release the approval lock before any provider call; the receipt identity
	// already carries the admitted revision.
	unlock()
	if m.host.sourceIssueController == nil {
		return &pluginsdk.CommandResult{Status: pluginsdk.CommandUnsupported, Reason: "source_issue_controller_unavailable"}, nil, nil, nil
	}
	item, readErr := m.host.sourceIssueController.GetCapabilities(ctx, query.WorkspaceID, query.TaskID)
	if item != nil && (item.TaskID != query.TaskID || item.WorkspaceID != query.WorkspaceID || item.ResourceVersion == "") {
		return &pluginsdk.CommandResult{Status: pluginsdk.CommandUnavailable, Reason: "invalid_source_issue_observation"}, nil, nil, nil
	}
	receipt := singleReadReceipt(identity, query.RequestID)
	if readErr != nil {
		status, reason := sourceIssueErrorResult(readErr)
		return &pluginsdk.CommandResult{Status: status, Reason: reason}, item, &receipt, nil
	}
	if item == nil {
		return &pluginsdk.CommandResult{Status: pluginsdk.CommandNotFound, Reason: "source_issue_not_found"}, nil, &receipt, nil
	}
	return &pluginsdk.CommandResult{Status: pluginsdk.CommandApplied}, item, &receipt, nil
}

func (m exactSourceIssueWritebackManager) Comment(
	ctx context.Context,
	command pluginsdk.SourceIssueWritebackCommand,
) (*pluginsdk.CommandResult, *pluginsdk.SourceIssueWritebackReceipt, error) {
	if strings.TrimSpace(command.Body) == "" || len(command.Body) > 32768 || strings.ContainsRune(command.Body, '\x00') {
		return &pluginsdk.CommandResult{Status: pluginsdk.CommandInvalid, Reason: "invalid_comment"}, nil, nil
	}
	return m.host.applySourceIssueWriteback(ctx, command, sourceIssueOperationComment)
}

func (m exactSourceIssueWritebackManager) Transition(
	ctx context.Context,
	command pluginsdk.SourceIssueWritebackCommand,
) (*pluginsdk.CommandResult, *pluginsdk.SourceIssueWritebackReceipt, error) {
	if !isBoundedApprovalIdentifier(command.TargetID) {
		return &pluginsdk.CommandResult{Status: pluginsdk.CommandInvalid, Reason: "invalid_transition"}, nil, nil
	}
	return m.host.applySourceIssueWriteback(ctx, command, sourceIssueOperationTransition)
}

func (h *pluginHost) applySourceIssueWriteback(
	ctx context.Context,
	command pluginsdk.SourceIssueWritebackCommand,
	operation string,
) (*pluginsdk.CommandResult, *pluginsdk.SourceIssueWritebackReceipt, error) {
	return h.applySourceIssueWritebackValidated(ctx, command, operation, nil)
}

// applySourceIssueWritebackValidated admits the caller before running an
// optional effect validator. The validator runs for new sends only; completed
// replays return their durable result without re-reading task/session data.
func (h *pluginHost) applySourceIssueWritebackValidated(
	ctx context.Context,
	command pluginsdk.SourceIssueWritebackCommand,
	operation string,
	validate func(context.Context, pluginsdk.SourceIssueWritebackCommand) error,
) (*pluginsdk.CommandResult, *pluginsdk.SourceIssueWritebackReceipt, error) {
	authorization, result := h.authorizeSourceWriteback(command, operation)
	if result != nil {
		return result, nil, nil
	}
	admission, result, receipt := authorization.admit(ctx, command, operation)
	authorization.unlock()
	if result != nil {
		return result, receipt, nil
	}
	admission.validate = validate
	return h.executeSourceWriteback(ctx, admission)
}

type sourceWritebackAuthorization struct {
	store          *state.CommandStore
	installationID string
	manifestDigest string
	controller     SourceIssueController
	unlock         func()
}

func (h *pluginHost) authorizeSourceWriteback(command pluginsdk.SourceIssueWritebackCommand, operation string) (*sourceWritebackAuthorization, *pluginsdk.CommandResult) {
	if !validSourceIssueWritebackCommand(command) {
		return nil, &pluginsdk.CommandResult{Status: pluginsdk.CommandInvalid, Reason: "invalid_request"}
	}
	if h.service == nil || h.installationID == "" {
		return nil, &pluginsdk.CommandResult{Status: pluginsdk.CommandUnavailable, Reason: "authorization_unavailable"}
	}
	h.service.approvalEffectMu.Lock()
	unlock := h.service.approvalEffectMu.Unlock
	installed := h.service.installedRecordByInstallationID(h.installationID)
	if installed == nil || (h.pluginID != "" && installed.ID != h.pluginID) {
		unlock()
		return nil, &pluginsdk.CommandResult{Status: pluginsdk.CommandDenied, Reason: string(ApprovalDenyForeignInstallation)}
	}
	manifestDigest := ManifestCapabilityDigest(installed.Manifest)
	if command.ManifestDigest != manifestDigest {
		unlock()
		return nil, &pluginsdk.CommandResult{Status: pluginsdk.CommandDenied, Reason: string(ApprovalDenyUnavailableCapability)}
	}
	method := sourceIssueMethod(operation)
	capability := sourceIssueCapability(operation)
	decision := h.service.authorizePluginCapability(h.installationID, command.WorkspaceID, capability,
		command.ApprovalRevision, CanonicalApprovalDigest("capability-context", command.WorkspaceID, method),
		CanonicalApprovalDigest("host-method", method))
	if !decision.Allowed {
		unlock()
		return nil, &pluginsdk.CommandResult{Status: pluginsdk.CommandDenied, Reason: string(decision.Reason)}
	}
	if h.sourceIssueController == nil {
		unlock()
		return nil, &pluginsdk.CommandResult{Status: pluginsdk.CommandUnsupported, Reason: "source_issue_controller_unavailable"}
	}
	store := h.commandStore
	if store == nil {
		store = h.service.exactCommandStoreDep()
	}
	if store == nil {
		unlock()
		return nil, &pluginsdk.CommandResult{Status: pluginsdk.CommandUnavailable, Reason: "command_store_unavailable"}
	}
	return &sourceWritebackAuthorization{store: store, installationID: h.installationID,
		manifestDigest: manifestDigest, controller: h.sourceIssueController, unlock: unlock}, nil
}

func (a *sourceWritebackAuthorization) admit(ctx context.Context, command pluginsdk.SourceIssueWritebackCommand, operation string) (*sourceWritebackAdmission, *pluginsdk.CommandResult, *pluginsdk.SourceIssueWritebackReceipt) {
	digest, err := sourceIssueWritebackDigest(operation, command)
	if err != nil {
		return nil, &pluginsdk.CommandResult{Status: pluginsdk.CommandInvalid, Reason: "invalid_request"}, nil
	}
	method := sourceIssueMethod(operation)
	record, _, err := a.store.Admit(ctx, state.CommandIntent{
		InstallationID: a.installationID, WorkspaceID: command.WorkspaceID, RequestID: command.RequestID,
		IdempotencyKey: command.IdempotencyKey, Method: method, CapabilityID: sourceIssueCapability(operation),
		PayloadDigest: digest, TargetID: command.TaskID,
		ExpectedResourceVersion: command.ExpectedTaskResourceVersion + "/" + command.ExpectedSourceResourceVersion,
		ApprovalRevision:        command.ApprovalRevision, ManifestDigest: a.manifestDigest,
	})
	if errors.Is(err, state.ErrCommandPayloadConflict) {
		return nil, &pluginsdk.CommandResult{Status: pluginsdk.CommandConflict, Reason: "idempotency_payload_mismatch"}, nil
	}
	if err != nil {
		return nil, &pluginsdk.CommandResult{Status: pluginsdk.CommandUnavailable, Reason: "command_admission_unavailable"}, nil
	}
	if record.Receipt.State == exactReceiptStateCompleted {
		result, receipt := replaySourceWriteback(record), storedSourceWritebackReceipt(ctx, a.store, record.Intent.OperationID)
		markSourceWritebackReplay(result, receipt)
		return nil, result, receipt
	}
	return &sourceWritebackAdmission{store: a.store, record: record, command: command, operation: operation,
		payloadDigest: digest, installationID: a.installationID, controller: a.controller}, nil, nil
}

type sourceWritebackAdmission struct {
	store          *state.CommandStore
	record         state.CommandRecord
	command        pluginsdk.SourceIssueWritebackCommand
	operation      string
	payloadDigest  string
	installationID string
	controller     SourceIssueController
	validate       func(context.Context, pluginsdk.SourceIssueWritebackCommand) error
}

func (h *pluginHost) executeSourceWriteback(ctx context.Context, admission *sourceWritebackAdmission) (*pluginsdk.CommandResult, *pluginsdk.SourceIssueWritebackReceipt, error) {
	if h.service != nil {
		for {
			leader, wait, release := h.service.acquireSourceWritebackSend(admission.record.Intent.OperationID)
			if leader {
				defer release()
				break
			}
			if result, receipt, handled := h.waitForSourceWritebackSend(ctx, admission, wait); handled {
				return result, receipt, nil
			}
		}
	}
	commandRecord := admission.record
	if result, receipt, handled := resumeSourceWritebackReceipt(ctx, admission); handled {
		return result, receipt, nil
	}
	// Validation runs under the per-operation live-send lock after replay
	// resolution. A transient lookup failure leaves the admitted command open
	// for retry instead of turning it into a durable denial.
	if result, handled := h.validateSourceWritebackAdmission(ctx, admission); handled {
		return result, nil, nil
	}
	capabilities, readErr := admission.controller.GetCapabilities(ctx, admission.command.WorkspaceID, admission.command.TaskID)
	if capabilities == nil {
		status, reason := sourceIssueErrorResult(readErr)
		if readErr == nil {
			status, reason = pluginsdk.CommandNotFound, "source_issue_not_found"
		}
		return completeSourceWritebackCommand(ctx, admission, status, reason, admission.command.TaskID)
	}
	if !validSourceIssueCapabilities(capabilities, admission.command) {
		return completeSourceWritebackCommand(ctx, admission, pluginsdk.CommandUnavailable,
			"invalid_source_issue_observation", admission.command.TaskID)
	}
	sourceRecord, _, err := admission.store.PrepareSourceWriteback(ctx, state.SourceWritebackIntent{
		OperationID: commandRecord.Intent.OperationID, InstallationID: admission.installationID,
		WorkspaceID: admission.command.WorkspaceID, TaskID: admission.command.TaskID,
		Provider: capabilities.Provider, SourceID: capabilities.SourceID, Operation: admission.operation,
		ExpectedSourceVersion: admission.command.ExpectedSourceResourceVersion, PayloadDigest: admission.payloadDigest,
	})
	if err != nil {
		return completeSourceWritebackCommand(ctx, admission, pluginsdk.CommandUnavailable,
			"source_writeback_receipt_unavailable", capabilities.SourceID)
	}
	if sourceRecord.State == exactReceiptStateCompleted || sourceRecord.State == sourceWritebackStateUncertain {
		return completeSourceWritebackReplay(ctx, admission.store, commandRecord, sourceRecord)
	}
	if sourceRecord.State == sourceWritebackStateSending {
		return h.finishSourceWritebackKnown(ctx, admission, pluginsdk.CommandUncertain, sourceWritebackReasonUnknown, "")
	}
	if readErr != nil {
		status, reason := sourceIssueErrorResult(readErr)
		return h.finishSourceWritebackKnown(ctx, admission, status, reason, "")
	}
	if capabilities.TaskResourceVersion != admission.command.ExpectedTaskResourceVersion ||
		capabilities.ResourceVersion != admission.command.ExpectedSourceResourceVersion {
		return h.finishSourceWritebackKnown(ctx, admission, pluginsdk.CommandConflict, "source_version_changed", "")
	}
	return h.sendSourceWriteback(ctx, admission, capabilities)
}

func resumeSourceWritebackReceipt(ctx context.Context, admission *sourceWritebackAdmission) (*pluginsdk.CommandResult, *pluginsdk.SourceIssueWritebackReceipt, bool) {
	receipt, err := admission.store.GetSourceWriteback(ctx, admission.record.Intent.OperationID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil, false
	}
	if err != nil {
		return &pluginsdk.CommandResult{Status: pluginsdk.CommandUnavailable, Reason: "source_writeback_receipt_unavailable"}, nil, true
	}
	switch receipt.State {
	case exactReceiptStateCompleted:
		result, storedReceipt, _ := completeSourceWriteback(ctx, admission.store, admission.record, receipt)
		markSourceWritebackReplay(result, storedReceipt)
		return result, storedReceipt, true
	case sourceWritebackStateUncertain:
		result, storedReceipt, _ := completeSourceWriteback(ctx, admission.store, admission.record, receipt)
		return result, storedReceipt, true
	case sourceWritebackStateSending:
		uncertain, finishErr := admission.store.FinishSourceWriteback(ctx, receipt.OperationID,
			string(pluginsdk.CommandUncertain), sourceWritebackReasonUnknown, "")
		if finishErr != nil {
			return &pluginsdk.CommandResult{Status: pluginsdk.CommandUnavailable, Reason: "source_writeback_receipt_unavailable"},
				sourceWritebackReceiptFromState(receipt), true
		}
		result, storedReceipt, _ := completeSourceWriteback(ctx, admission.store, admission.record, uncertain)
		return result, storedReceipt, true
	default:
		return nil, nil, false
	}
}

func validSourceIssueCapabilities(value *pluginsdk.SourceIssueCapabilities, command pluginsdk.SourceIssueWritebackCommand) bool {
	return value != nil && value.WorkspaceID == command.WorkspaceID && value.TaskID == command.TaskID &&
		value.Provider != "" && value.SourceID != "" && value.ResourceVersion != ""
}

func (h *pluginHost) sendSourceWriteback(ctx context.Context, admission *sourceWritebackAdmission, capabilities *pluginsdk.SourceIssueCapabilities) (*pluginsdk.CommandResult, *pluginsdk.SourceIssueWritebackReceipt, error) {
	command := admission.command
	input := SourceIssueWritebackInput{
		OperationID: admission.record.Intent.OperationID,
		WorkspaceID: command.WorkspaceID, TaskID: command.TaskID, Provider: capabilities.Provider,
		SourceID: capabilities.SourceID, ExpectedInstallationID: capabilities.InstallationID,
		ExpectedGeneration: capabilities.Generation, ExpectedSourceIdentifier: capabilities.Identifier,
		Operation:                     admission.operation,
		ExpectedTaskResourceVersion:   command.ExpectedTaskResourceVersion,
		ExpectedSourceResourceVersion: command.ExpectedSourceResourceVersion,
		Body:                          command.Body, TargetID: command.TargetID,
		SessionID: command.SessionID, DurationSeconds: command.DurationSeconds,
		StartedAt: command.StartedAt, Comment: command.Comment,
	}
	started := false
	providerReceiptID, writeErr := admission.controller.ApplyWriteback(ctx, input, func() error {
		if err := h.reserveSourceWriteback(ctx, admission, input); err != nil {
			return err
		}
		started = true
		return nil
	})
	status, reason := sourceWritebackOutcome(writeErr, started)
	finished, err := admission.store.FinishSourceWriteback(ctx, admission.record.Intent.OperationID,
		string(status), reason, providerReceiptID)
	if err != nil {
		return &pluginsdk.CommandResult{Status: pluginsdk.CommandUnavailable, Reason: "source_writeback_receipt_unavailable"}, nil, nil
	}
	return completeSourceWriteback(ctx, admission.store, admission.record, finished)
}

// authorizeSourceWritebackCallerLocked rechecks the caller's current approval
// and manifest binding. The caller holds approvalEffectMu.
func (h *pluginHost) authorizeSourceWritebackCallerLocked(admission *sourceWritebackAdmission) error {
	method := sourceIssueMethod(admission.operation)
	capability := sourceIssueCapability(admission.operation)
	installed := h.service.installedRecordByInstallationID(h.installationID)
	if installed == nil || ManifestCapabilityDigest(installed.Manifest) != admission.command.ManifestDigest {
		return &SourceIssueError{Kind: SourceIssueErrorDenied}
	}
	decision := h.service.authorizePluginCapability(h.installationID, admission.command.WorkspaceID, capability,
		admission.command.ApprovalRevision,
		CanonicalApprovalDigest("capability-context", admission.command.WorkspaceID, method),
		CanonicalApprovalDigest("host-method", method))
	if !decision.Allowed {
		return &SourceIssueError{Kind: SourceIssueErrorDenied}
	}
	return nil
}

// authorizeSourceWritebackOwnerLocked checks the plugin provider's active
// installation, declared provider, generation, and current grant. The caller
// holds approvalEffectMu.
func (h *pluginHost) authorizeSourceWritebackOwnerLocked(input SourceIssueWritebackInput) error {
	owner := h.service.installedRecordByInstallationID(input.ExpectedInstallationID)
	if owner == nil || owner.Status != StatusActive || !manifestDeclaresSourceIssueProvider(owner.Manifest, input.Provider) {
		return &SourceIssueError{Kind: SourceIssueErrorUnavailable, Cause: ErrSourceIssueProviderUnavailable}
	}
	if activeOwner, found := h.service.registry.activeSourceIssueProviderOwner(input.Provider, ""); !found || activeOwner != owner.ID {
		return &SourceIssueError{Kind: SourceIssueErrorUnavailable, Cause: ErrSourceIssueProviderUnavailable}
	}
	if h.service.sourceIssueProviderGeneration(owner) != input.ExpectedGeneration {
		return &SourceIssueError{Kind: SourceIssueErrorStale, Cause: errors.New("provider generation changed")}
	}
	return h.service.authorizeSourceIssueOwnerLocked(owner, input.WorkspaceID, "host.v2.write:source_issues")
}

// reserveSourceWriteback revalidates the caller and provider-owner grants, the
// observed task version and link binding, and the durable send reservation in
// one short approval critical section. Network I/O runs after the lock is
// released.
func (h *pluginHost) reserveSourceWriteback(ctx context.Context, admission *sourceWritebackAdmission, input SourceIssueWritebackInput) error {
	if h.service == nil {
		return h.startSourceWritebackReservation(ctx, admission)
	}
	h.service.approvalEffectMu.Lock()
	defer h.service.approvalEffectMu.Unlock()
	if err := h.authorizeSourceWritebackCallerLocked(admission); err != nil {
		return err
	}
	if input.ExpectedInstallationID != "" {
		if err := h.authorizeSourceWritebackOwnerLocked(input); err != nil {
			return err
		}
	}
	if admission.controller != nil {
		if err := admission.controller.ValidateSourceIssueWritebackReservation(ctx, input); err != nil {
			return err
		}
	}
	return h.startSourceWritebackReservation(ctx, admission)
}

func (h *pluginHost) startSourceWritebackReservation(ctx context.Context, admission *sourceWritebackAdmission) error {
	_, didStart, err := admission.store.StartSourceWritebackForTask(ctx,
		admission.record.Intent.OperationID, admission.command.WorkspaceID, admission.command.TaskID,
		admission.command.ExpectedTaskResourceVersion)
	switch {
	case errors.Is(err, state.ErrSourceWritebackTaskStale):
		return &SourceIssueError{Kind: SourceIssueErrorStale, Cause: err}
	case errors.Is(err, state.ErrSourceWritebackTaskNotFound):
		return &SourceIssueError{Kind: SourceIssueErrorNotFound, Cause: err}
	case err != nil:
		return &SourceIssueError{Kind: SourceIssueErrorUnavailable, Cause: err}
	case !didStart:
		return &SourceIssueError{Kind: SourceIssueErrorUncertain, Cause: errors.New("writeback send was already reserved")}
	default:
		return nil
	}
}

func (h *pluginHost) validateSourceWritebackAdmission(ctx context.Context, admission *sourceWritebackAdmission) (*pluginsdk.CommandResult, bool) {
	if admission.validate == nil {
		return nil, false
	}
	err := admission.validate(ctx, admission.command)
	if err == nil {
		return nil, false
	}
	if errors.Is(err, errSourceIssueSessionLookup) {
		return &pluginsdk.CommandResult{Status: pluginsdk.CommandUnavailable, Reason: "session_lookup_unavailable"}, true
	}
	status, reason := sourceIssueErrorResult(err)
	if errors.Is(err, errSourceIssueSessionNotOnTask) {
		status, reason = pluginsdk.CommandDenied, "session_not_on_task"
	}
	result, _, _ := completeSourceWritebackCommand(ctx, admission, status, reason, admission.command.TaskID)
	return result, true
}

func sourceWritebackOutcome(writeErr error, started bool) (pluginsdk.CommandStatus, string) {
	if writeErr == nil && started {
		return pluginsdk.CommandApplied, ""
	}
	if writeErr == nil {
		return pluginsdk.CommandUnavailable, "provider_write_not_started"
	}
	status, reason := sourceIssueErrorResult(writeErr)
	if started {
		var sourceErr *SourceIssueError
		if !errors.As(writeErr, &sourceErr) {
			return pluginsdk.CommandUncertain, sourceWritebackReasonUnknown
		}
	} else if status == pluginsdk.CommandUncertain {
		return pluginsdk.CommandUnavailable, "provider_write_not_started"
	}
	return status, reason
}

func (h *pluginHost) finishSourceWritebackKnown(ctx context.Context, admission *sourceWritebackAdmission, status pluginsdk.CommandStatus, reason, providerReceiptID string) (*pluginsdk.CommandResult, *pluginsdk.SourceIssueWritebackReceipt, error) {
	finished, err := admission.store.FinishSourceWriteback(ctx, admission.record.Intent.OperationID,
		string(status), reason, providerReceiptID)
	if err != nil {
		return &pluginsdk.CommandResult{Status: pluginsdk.CommandUnavailable, Reason: "source_writeback_receipt_unavailable"}, nil, nil
	}
	return completeSourceWriteback(ctx, admission.store, admission.record, finished)
}

func completeSourceWritebackCommand(ctx context.Context, admission *sourceWritebackAdmission, status pluginsdk.CommandStatus, reason, targetID string) (*pluginsdk.CommandResult, *pluginsdk.SourceIssueWritebackReceipt, error) {
	completed, err := admission.store.Complete(ctx, admission.record.Intent.OperationID, string(status), reason, targetID, "")
	if err != nil {
		return &pluginsdk.CommandResult{Status: pluginsdk.CommandUnavailable, Reason: "command_receipt_unavailable"}, nil, nil
	}
	return commandResultFromRecord(completed), nil, nil
}

// authorizeSourceWritebackReplay rechecks the caller's current approval before
// a durable result is returned. A revoked caller cannot read a replayed send.
func (h *pluginHost) authorizeSourceWritebackReplay(admission *sourceWritebackAdmission) *pluginsdk.CommandResult {
	if h.service == nil {
		return nil
	}
	method := sourceIssueMethod(admission.operation)
	capability := sourceIssueCapability(admission.operation)
	h.service.approvalEffectMu.Lock()
	defer h.service.approvalEffectMu.Unlock()
	installed := h.service.installedRecordByInstallationID(h.installationID)
	if installed == nil || ManifestCapabilityDigest(installed.Manifest) != admission.command.ManifestDigest {
		return &pluginsdk.CommandResult{Status: pluginsdk.CommandDenied, Reason: string(ApprovalDenyUnavailableCapability)}
	}
	decision := h.service.authorizePluginCapability(h.installationID, admission.command.WorkspaceID, capability,
		admission.command.ApprovalRevision,
		CanonicalApprovalDigest("capability-context", admission.command.WorkspaceID, method),
		CanonicalApprovalDigest("host-method", method))
	if !decision.Allowed {
		return &pluginsdk.CommandResult{Status: pluginsdk.CommandDenied, Reason: string(decision.Reason)}
	}
	return nil
}

func markSourceWritebackReplay(result *pluginsdk.CommandResult, receipt *pluginsdk.SourceIssueWritebackReceipt) {
	if result == nil || result.Status != pluginsdk.CommandApplied {
		return
	}
	result.Status = pluginsdk.CommandAlreadyApplied
	if result.Receipt != nil {
		result.Receipt.Status = pluginsdk.CommandAlreadyApplied
	}
	if receipt != nil && receipt.Status == pluginsdk.CommandApplied {
		receipt.Status = pluginsdk.CommandAlreadyApplied
	}
}

func replaySourceWriteback(record state.CommandRecord) *pluginsdk.CommandResult {
	result := commandResultFromRecord(record)
	if result.Status == pluginsdk.CommandApplied {
		result.Status = pluginsdk.CommandAlreadyApplied
		if result.Receipt != nil {
			result.Receipt.Status = pluginsdk.CommandAlreadyApplied
		}
	}
	return result
}

func storedSourceWritebackReceipt(ctx context.Context, store *state.CommandStore, operationID string) *pluginsdk.SourceIssueWritebackReceipt {
	stored, err := store.GetSourceWriteback(ctx, operationID)
	if err != nil {
		return nil
	}
	return sourceWritebackReceiptFromState(stored)
}

func sourceIssueMethod(operation string) string {
	switch operation {
	case sourceIssueOperationTransition:
		return exactSourceIssueTransitionMethod
	case sourceIssueOperationWorklog:
		return exactSourceIssueWorklogMethod
	default:
		return exactSourceIssueCommentMethod
	}
}

func sourceIssueCapability(operation string) string {
	if operation == sourceIssueOperationWorklog {
		return "host.v2.write:source_issue_worklogs"
	}
	return "host.v2.write:source_issues"
}

func validSourceIssueWritebackCommand(command pluginsdk.SourceIssueWritebackCommand) bool {
	if !isBoundedApprovalIdentifier(command.RequestID) || !isBoundedApprovalIdentifier(command.WorkspaceID) ||
		!isBoundedApprovalIdentifier(command.TaskID) || !isBoundedApprovalIdentifier(command.IdempotencyKey) ||
		!isBoundedApprovalIdentifier(command.ExpectedTaskResourceVersion) ||
		!isBoundedApprovalIdentifier(command.ExpectedSourceResourceVersion) || command.ApprovalRevision == 0 ||
		!isBoundedApprovalIdentifier(command.ManifestDigest) {
		return false
	}
	return true
}

func sourceIssueWritebackDigest(operation string, command pluginsdk.SourceIssueWritebackCommand) (string, error) {
	payload := struct {
		Operation                     string `json:"operation"`
		WorkspaceID                   string `json:"workspace_id"`
		TaskID                        string `json:"task_id"`
		ExpectedTaskResourceVersion   string `json:"expected_task_resource_version"`
		ExpectedSourceResourceVersion string `json:"expected_source_resource_version"`
		Body                          string `json:"body"`
		TargetID                      string `json:"target_id"`
		SessionID                     string `json:"session_id,omitempty"`
		DurationSeconds               int32  `json:"duration_seconds,omitempty"`
		StartedAt                     string `json:"started_at,omitempty"`
		Comment                       string `json:"comment,omitempty"`
	}{operation, command.WorkspaceID, command.TaskID, command.ExpectedTaskResourceVersion,
		command.ExpectedSourceResourceVersion, command.Body, command.TargetID,
		command.SessionID, command.DurationSeconds, command.StartedAt, command.Comment}
	encoded, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(encoded)
	return hex.EncodeToString(digest[:]), nil
}

func sourceIssueErrorResult(err error) (pluginsdk.CommandStatus, string) {
	if err == nil {
		return pluginsdk.CommandUnavailable, "source_issue_unavailable"
	}
	var sourceErr *SourceIssueError
	if !errors.As(err, &sourceErr) {
		return pluginsdk.CommandUncertain, sourceWritebackReasonUnknown
	}
	switch sourceErr.Kind {
	case SourceIssueErrorNotFound:
		return pluginsdk.CommandNotFound, "source_issue_not_found"
	case SourceIssueErrorStale:
		return pluginsdk.CommandConflict, "source_link_changed"
	case SourceIssueErrorUnsupported:
		return pluginsdk.CommandUnsupported, "source_operation_unsupported"
	case SourceIssueErrorMissingCredentials:
		return pluginsdk.CommandUnavailable, "missing_credentials"
	case SourceIssueErrorDenied:
		return pluginsdk.CommandDenied, "provider_denied"
	case SourceIssueErrorRateLimited:
		return pluginsdk.CommandRateLimited, "provider_rate_limited"
	case SourceIssueErrorUncertain:
		return pluginsdk.CommandUncertain, sourceWritebackReasonUnknown
	default:
		return pluginsdk.CommandUnavailable, "provider_unavailable"
	}
}

func sourceWritebackReceiptFromState(value state.SourceWritebackReceipt) *pluginsdk.SourceIssueWritebackReceipt {
	if value.OperationID == "" {
		return nil
	}
	return &pluginsdk.SourceIssueWritebackReceipt{
		ReceiptID: value.ReceiptID, OperationID: value.OperationID, InstallationID: value.InstallationID,
		WorkspaceID: value.WorkspaceID, TaskID: value.TaskID, Provider: value.Provider,
		SourceID: value.SourceID, Operation: value.Operation, State: value.State,
		Status: pluginsdk.CommandStatus(value.ResultStatus), Reason: value.Reason,
		ProviderReceiptID: value.ProviderReceiptID, ExpectedSourceVersion: value.ExpectedSourceVersion,
		CreatedAt: value.CreatedAt, UpdatedAt: value.UpdatedAt,
	}
}

func completeSourceWritebackReplay(
	ctx context.Context,
	store *state.CommandStore,
	commandRecord state.CommandRecord,
	sourceRecord state.SourceWritebackReceipt,
) (*pluginsdk.CommandResult, *pluginsdk.SourceIssueWritebackReceipt, error) {
	if sourceRecord.State == sourceWritebackStateSending {
		var err error
		sourceRecord, err = store.FinishSourceWriteback(ctx, commandRecord.Intent.OperationID,
			string(pluginsdk.CommandUncertain), sourceWritebackReasonUnknown, "")
		if err != nil {
			return &pluginsdk.CommandResult{Status: pluginsdk.CommandUnavailable, Reason: "source_writeback_receipt_unavailable"}, nil, nil
		}
	}
	result, receipt, err := completeSourceWriteback(ctx, store, commandRecord, sourceRecord)
	if sourceRecord.State == exactReceiptStateCompleted {
		markSourceWritebackReplay(result, receipt)
	}
	return result, receipt, err
}

func completeSourceWriteback(
	ctx context.Context,
	store *state.CommandStore,
	commandRecord state.CommandRecord,
	sourceRecord state.SourceWritebackReceipt,
) (*pluginsdk.CommandResult, *pluginsdk.SourceIssueWritebackReceipt, error) {
	completed, err := store.Complete(ctx, commandRecord.Intent.OperationID, sourceRecord.ResultStatus,
		sourceRecord.Reason, sourceRecord.SourceID, "")
	if err != nil {
		return &pluginsdk.CommandResult{Status: pluginsdk.CommandUnavailable, Reason: "command_receipt_unavailable"},
			sourceWritebackReceiptFromState(sourceRecord), nil
	}
	return commandResultFromRecord(completed), sourceWritebackReceiptFromState(sourceRecord), nil
}

// acquireSourceWritebackSend makes operationID's send exclusive. Waiters
// receive the channel closed when the leader exits and must then re-read the
// durable receipt before deciding whether to retry.
func (s *Service) acquireSourceWritebackSend(operationID string) (bool, <-chan struct{}, func()) {
	s.sourceWritebackSendsMu.Lock()
	defer s.sourceWritebackSendsMu.Unlock()
	if wait, found := s.sourceWritebackSends[operationID]; found {
		if hook := s.sourceWritebackWaitHook; hook != nil {
			hook()
		}
		return false, wait, nil
	}
	if s.sourceWritebackSends == nil {
		s.sourceWritebackSends = make(map[string]chan struct{})
	}
	wait := make(chan struct{})
	s.sourceWritebackSends[operationID] = wait
	return true, nil, func() {
		s.sourceWritebackSendsMu.Lock()
		delete(s.sourceWritebackSends, operationID)
		close(wait)
		s.sourceWritebackSendsMu.Unlock()
	}
}

// waitForSourceWritebackSend waits for a live winner and returns its durable
// result when the command already completed.
func (h *pluginHost) waitForSourceWritebackSend(ctx context.Context, admission *sourceWritebackAdmission, wait <-chan struct{}) (*pluginsdk.CommandResult, *pluginsdk.SourceIssueWritebackReceipt, bool) {
	select {
	case <-wait:
	case <-ctx.Done():
		return &pluginsdk.CommandResult{Status: pluginsdk.CommandUnavailable, Reason: "source_writeback_in_progress"}, nil, true
	}
	record, err := admission.store.Get(ctx, admission.record.Intent.OperationID)
	if err == nil && record.Receipt.State == exactReceiptStateCompleted {
		if denied := h.authorizeSourceWritebackReplay(admission); denied != nil {
			return denied, nil, true
		}
		result, receipt := replaySourceWriteback(record), storedSourceWritebackReceipt(ctx, admission.store, record.Intent.OperationID)
		markSourceWritebackReplay(result, receipt)
		return result, receipt, true
	}
	return nil, nil, false
}
