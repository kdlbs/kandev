package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"strings"

	brokerllm "github.com/kandev/kandev/internal/agent/llmproxy"
	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"

	"github.com/kandev/kandev/internal/agent/copilotplugins"
	"github.com/kandev/kandev/internal/agent/runtime/routingerr"
	agentctltypes "github.com/kandev/kandev/internal/agentctl/types"
	"github.com/kandev/kandev/internal/common/opencode"
	"github.com/kandev/kandev/internal/task/models"
)

// StopReasonAgentBootstrapFailed lets the lifecycle manager reclaim a fresh
// failed launch while preserving an already-retained Kubernetes runtime.
const StopReasonAgentBootstrapFailed = "agent bootstrap failed"

// BootstrapFailure carries safe, operation-boundary evidence for a failure
// before the agent becomes ready. Cause remains available to backend logging
// and errors.Is/errors.As callers; user-facing projections must use Code and
// Detail instead of Error().
type BootstrapFailure struct {
	Operation        string
	Code             string
	Reason           string
	Detail           string
	RequestedModel   string
	EffectiveModel   string
	AttemptedModel   string
	RequestedSetting string
	EffectiveSetting string
	SettingConfigID  string
	SettingSource    string
	RequestedMode    string
	EffectiveMode    string
	RuntimeVersion   string
	PromptNotSent    *bool
	ExitCode         *int
	SessionFailure   *agentctltypes.SessionOperationFailure
	// Class names the failing boundary when Code is unknown. Only the
	// BootstrapClass* values below are projected.
	Class string
	Cause error
}

// Bounded classes for bootstrap failures whose cause code stays unknown. They
// name the failing boundary and never carry error text, so durable records can
// tell unclassified failures apart without widening the cause-code contract.
const (
	BootstrapClassAgentctlStartRejected              = models.AgentErrorCauseReasonAgentctlStartRejected
	BootstrapClassAgentctlUnreachable                = models.AgentErrorCauseReasonAgentctlUnreachable
	BootstrapClassPassthroughCLIUnavailable          = models.AgentErrorCauseReasonPassthroughCLIUnavailable
	BootstrapClassRemoteInitialPromptUncertain       = models.AgentErrorCauseReasonRemoteInitialPromptUncertain
	BootstrapClassUnclassified                       = models.AgentErrorCauseReasonUnclassified
	BootstrapClassSpriteControllerSizeMismatch       = models.AgentErrorCauseReasonSpriteControllerSizeMismatch
	BootstrapClassSpriteControllerDigestMismatch     = models.AgentErrorCauseReasonSpriteControllerDigestMismatch
	BootstrapClassSpriteControllerProbeFailed        = models.AgentErrorCauseReasonSpriteControllerProbeFailed
	BootstrapClassSpriteControllerCleanupFailed      = models.AgentErrorCauseReasonSpriteControllerCleanupFailed
	BootstrapClassSpriteControllerTransportFailed    = models.AgentErrorCauseReasonSpriteControllerTransportFailed
	BootstrapClassSpriteControllerUnknown            = models.AgentErrorCauseReasonSpriteControllerUnknown
	BootstrapClassOpenCodeCredentialInspectionFailed = models.AgentErrorCauseReasonOpenCodeCredentialInspectionFailed
	BootstrapClassOpenCodeCredentialStoreUnresolved  = models.AgentErrorCauseReasonOpenCodeCredentialStoreUnresolved
)

// SafeClass returns the bounded class for an unknown cause code and an empty
// string for every allowlisted code.
func (e *BootstrapFailure) SafeClass() string {
	if e == nil || e.safeCode() != models.AgentErrorCauseCodeUnknown {
		return ""
	}
	switch e.Class {
	case "":
		return ClassifyUnknownBootstrapError(e.Cause)
	case BootstrapClassAgentctlStartRejected,
		BootstrapClassAgentctlUnreachable,
		BootstrapClassPassthroughCLIUnavailable,
		BootstrapClassRemoteInitialPromptUncertain,
		BootstrapClassSpriteControllerSizeMismatch,
		BootstrapClassSpriteControllerDigestMismatch,
		BootstrapClassSpriteControllerProbeFailed,
		BootstrapClassSpriteControllerCleanupFailed,
		BootstrapClassSpriteControllerTransportFailed,
		BootstrapClassSpriteControllerUnknown,
		BootstrapClassOpenCodeCredentialInspectionFailed,
		BootstrapClassOpenCodeCredentialStoreUnresolved:
		return e.Class
	default:
		return BootstrapClassUnclassified
	}
}

// ClassifyUnknownBootstrapError maps an error without an allowlisted cause
// code to a bounded class from its typed boundary.
func ClassifyUnknownBootstrapError(err error) string {
	if code, ok := opencode.CredentialErrorCodeOf(err); ok {
		if code == opencode.CredentialErrorCodeStorePathUnresolved {
			return BootstrapClassOpenCodeCredentialStoreUnresolved
		}
		return BootstrapClassOpenCodeCredentialInspectionFailed
	}
	if errors.Is(err, agentctl.ErrPassthroughCLIUnavailable) {
		return BootstrapClassPassthroughCLIUnavailable
	}
	if errors.Is(err, errRemoteInitialPromptUncertain) {
		return BootstrapClassRemoteInitialPromptUncertain
	}
	var rejected *agentctl.StartRejectedError
	if errors.As(err, &rejected) {
		return BootstrapClassAgentctlStartRejected
	}
	var transportErr *agentctl.AgentctlTransportError
	if errors.As(err, &transportErr) {
		return BootstrapClassAgentctlUnreachable
	}
	return BootstrapClassUnclassified
}

// unknownBootstrapDetail saves only bounded facts from a start rejection.
func unknownBootstrapDetail(err error) string {
	if code, ok := opencode.CredentialErrorCodeOf(err); ok {
		if code == opencode.CredentialErrorCodeStorePathUnresolved {
			return "The OpenCode credential store path could not be resolved on the remote sandbox. Check the destination HOME and XDG environment, then retry setup."
		}
		return "OpenCode credentials could not be inspected on the remote sandbox. Verify the destination OpenCode installation, then retry setup."
	}
	var rejected *agentctl.StartRejectedError
	if errors.As(err, &rejected) && rejected != nil {
		detail := fmt.Sprintf("agentctl rejected the start request (HTTP %d).", rejected.StatusCode)
		// Runtime failures can wrap private provider strings. Only fixed
		// request-handling reasons are safe to include in durable detail.
		switch rejected.AgentctlError {
		case "invalid start request", "authenticated control is required for managed runtime preparation":
			detail += " " + rejected.AgentctlError
		}
		return detail
	}
	return bootstrapFailureDetail(models.AgentErrorCauseCodeUnknown)
}

func (e *BootstrapFailure) Error() string {
	if e == nil {
		return "agent bootstrap failed"
	}
	if e.Cause != nil {
		return e.Cause.Error()
	}
	if e.Detail != "" {
		return e.Detail
	}
	return "agent bootstrap failed"
}

func (e *BootstrapFailure) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Cause
}

func (e *BootstrapFailure) safeCode() string {
	if e == nil || !isKnownBootstrapCauseCode(e.Code) {
		return models.AgentErrorCauseCodeUnknown
	}
	return e.Code
}

// SafeCode returns the allowlisted operation-boundary reason for user-facing
// recovery projections. It never exposes the wrapped provider or transport
// error.
func (e *BootstrapFailure) SafeCode() string {
	return e.safeCode()
}

func (e *BootstrapFailure) safeDetail() string {
	if e == nil {
		return ""
	}
	if e.safeCode() == models.AgentErrorCauseCodePluginPreparationFailed {
		return models.AgentErrorCausePluginPreparationDetail
	}
	if e.safeCode() == models.AgentErrorCauseCodeProcessExited {
		return models.AgentErrorCauseProcessExitedDetail
	}
	if e.Detail == "" || isSelectionBootstrapCause(e.safeCode()) || e.safeCode() == models.AgentErrorCauseCodeRuntimeCleanupFailed {
		return bootstrapFailureDetail(e.safeCode())
	}
	return routingerr.Sanitize(e.Detail)
}

// SafeDetail returns the operation-boundary detail. Callers must use this
// field instead of Error when building durable or user-facing records.
func (e *BootstrapFailure) SafeDetail() string {
	return e.safeDetail()
}

// SafeAgentErrorCause returns the bounded structured projection used by
// persistence and transport. Selector values are rejected when the routing
// sanitizer changes them; arbitrary provider errors remain only in Cause.
func (e *BootstrapFailure) SafeAgentErrorCause(operation string) (models.AgentErrorCause, bool) {
	if e == nil {
		return models.AgentErrorCause{}, false
	}
	if operation == "" {
		operation = e.Operation
	}
	reason := e.Reason
	if e.safeCode() == models.AgentErrorCauseCodeUnknown {
		if class := e.SafeClass(); class != "" {
			reason = class
		}
	}
	cause := models.AgentErrorCause{
		Operation:        operation,
		Code:             e.SafeCode(),
		Detail:           e.SafeDetail(),
		Reason:           reason,
		RequestedModel:   safeBootstrapSelector(e.RequestedModel),
		EffectiveModel:   safeBootstrapSelector(e.EffectiveModel),
		AttemptedModel:   safeBootstrapSelector(e.AttemptedModel),
		RequestedSetting: safeBootstrapSelector(e.RequestedSetting),
		EffectiveSetting: safeBootstrapSelector(e.EffectiveSetting),
		SettingConfigID:  safeBootstrapSelector(e.SettingConfigID),
		SettingSource:    e.SettingSource,
		RequestedMode:    safeBootstrapSelector(e.RequestedMode),
		EffectiveMode:    safeBootstrapSelector(e.EffectiveMode),
		RuntimeVersion:   e.RuntimeVersion,
	}
	if e.PromptNotSent != nil {
		value := *e.PromptNotSent
		cause.PromptNotSent = &value
	}
	if e.ExitCode != nil {
		value := *e.ExitCode
		cause.ExitCode = &value
	}
	normalized := models.NormalizeAgentErrorCauses([]models.AgentErrorCause{cause})
	if len(normalized) == 0 {
		return models.AgentErrorCause{}, false
	}
	return normalized[0], true
}

func safeBootstrapSelector(value string) string {
	if len(value) > 256 || strings.TrimSpace(value) != value {
		return ""
	}
	if routingerr.SanitizeFullUnbounded(value) != value {
		return ""
	}
	return value
}

func isSelectionBootstrapCause(code string) bool {
	switch code {
	case models.AgentErrorCauseCodeModelUnavailable,
		models.AgentErrorCauseCodeModelSelectionFailed,
		models.AgentErrorCauseCodePermissionModeFailed,
		models.AgentErrorCauseCodePermissionModeUnconfirmed,
		models.AgentErrorCauseCodePermissionModeMismatch,
		models.AgentErrorCauseCodeThinkingLevelFailed, models.AgentErrorCauseCodeThinkingLevelUnavailable,
		models.AgentErrorCauseCodeThinkingLevelMismatch, models.AgentErrorCauseCodeThinkingLevelUnconfirmed:
		return true
	default:
		return false
	}
}

func isKnownBootstrapCauseCode(code string) bool {
	switch code {
	case models.AgentErrorCauseCodeAuthenticationRequired,
		models.AgentErrorCauseCodePermissionDenied,
		models.AgentErrorCauseCodeDestinationInvalid,
		models.AgentErrorCauseCodeSourceBranchMissing,
		models.AgentErrorCauseCodeTransportUnavailable,
		models.AgentErrorCauseCodeRuntimeCleanupFailed,
		models.AgentErrorCauseCodeTimeout,
		models.AgentErrorCauseCodeModelUnavailable,
		models.AgentErrorCauseCodeModelSelectionFailed,
		models.AgentErrorCauseCodePermissionModeFailed,
		models.AgentErrorCauseCodePermissionModeUnconfirmed,
		models.AgentErrorCauseCodePermissionModeMismatch,
		models.AgentErrorCauseCodeThinkingLevelFailed, models.AgentErrorCauseCodeThinkingLevelUnavailable,
		models.AgentErrorCauseCodeThinkingLevelMismatch, models.AgentErrorCauseCodeThinkingLevelUnconfirmed,
		models.AgentErrorCauseCodePluginPreparationFailed,
		models.AgentErrorCauseCodeProcessExited,
		models.AgentErrorCauseCodeUnknown:
		return true
	case models.AgentErrorCauseCodeNativeStateMissing, models.AgentErrorCauseCodeNativeResumeUnsupported:
		return true
	default:
		return false
	}
}

func bootstrapOperation(execution *AgentExecution) string {
	if execution != nil && execution.isResumedSession {
		return models.AgentErrorCauseOperationResume
	}
	return models.AgentErrorCauseOperationStart
}

func bootstrapFailureFor(execution *AgentExecution, err error) *BootstrapFailure {
	if err == nil {
		return nil
	}
	var existing *BootstrapFailure
	if errors.As(err, &existing) {
		if existing != nil && existing.Operation == "" {
			copy := *existing
			copy.Operation = bootstrapOperation(execution)
			return &copy
		}
		return existing
	}
	var pluginErr *copilotplugins.Error
	if execution != nil && execution.AgentID == copilotplugins.ProviderID && errors.As(err, &pluginErr) && pluginErr != nil {
		runtimeVersion := ""
		versionCaptured := false
		var preparationFailure *copilotPluginPreparationFailure
		if errors.As(err, &preparationFailure) && preparationFailure != nil {
			runtimeVersion = preparationFailure.RuntimeVersion
			versionCaptured = true
		}
		failure := &BootstrapFailure{
			Operation:      bootstrapOperation(execution),
			Code:           models.AgentErrorCauseCodePluginPreparationFailed,
			Reason:         string(pluginErr.Reason),
			Detail:         models.AgentErrorCausePluginPreparationDetail,
			RuntimeVersion: runtimeVersion,
			Cause:          err,
		}
		cause, ok := failure.SafeAgentErrorCause(failure.Operation)
		if ok && cause.Reason == string(pluginErr.Reason) &&
			(!versionCaptured || cause.RuntimeVersion == runtimeVersion) {
			return failure
		}
	}
	code := models.AgentErrorCauseCodeUnknown
	if native := nativeRestoreBootstrapFailure(execution, err); native != nil {
		return native
	}
	if errors.Is(err, brokerllm.ErrAuthRequired) {
		return &BootstrapFailure{
			Operation: bootstrapOperation(execution),
			Code:      models.AgentErrorCauseCodeAuthenticationRequired,
			Detail:    bootstrapFailureDetail(models.AgentErrorCauseCodeAuthenticationRequired),
			Cause:     err,
		}
	}
	if errors.Is(err, agentctl.ErrPassthroughCLIUnavailable) {
		return &BootstrapFailure{Operation: bootstrapOperation(execution), Code: code, Class: ClassifyUnknownBootstrapError(err), Detail: agentctl.ErrPassthroughCLIUnavailable.Error(), Cause: err}
	}
	if errors.Is(err, errRemoteInitialPromptUncertain) {
		return &BootstrapFailure{Operation: bootstrapOperation(execution), Code: code, Class: ClassifyUnknownBootstrapError(err), Detail: errRemoteInitialPromptUncertain.Error(), Cause: err}
	}
	if errors.Is(err, errLeftoverAgentStopFailed) {
		return &BootstrapFailure{Operation: bootstrapOperation(execution), Code: code, Class: BootstrapClassUnclassified, Detail: errLeftoverAgentStopFailed.Error(), Cause: err}
	}
	if errors.Is(err, agentctl.ErrPassthroughUnsupported) {
		return &BootstrapFailure{Operation: bootstrapOperation(execution), Code: models.AgentErrorCauseCodeTransportUnavailable, Detail: agentctl.ErrPassthroughUnsupported.Error(), Cause: err}
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return &BootstrapFailure{
			Operation: bootstrapOperation(execution),
			Code:      models.AgentErrorCauseCodeTimeout,
			Detail:    bootstrapFailureDetail(models.AgentErrorCauseCodeTimeout),
			Cause:     err,
		}
	}
	if failure := startupProcessBootstrapFailure(execution, err); failure != nil {
		return failure
	}
	var sessionFailureProvider interface {
		SessionOperationFailure() agentctltypes.SessionOperationFailure
	}
	if errors.As(err, &sessionFailureProvider) {
		projected := sessionFailureProvider.SessionOperationFailure()
		if safe := agentctltypes.NormalizeSessionOperationFailure(&projected); safe != nil {
			return &BootstrapFailure{
				Operation:      bootstrapOperation(execution),
				Code:           models.AgentErrorCauseCodeAuthenticationRequired,
				Detail:         bootstrapFailureDetail(models.AgentErrorCauseCodeAuthenticationRequired),
				SessionFailure: safe,
				Cause:          err,
			}
		}
	}
	return &BootstrapFailure{
		Operation: bootstrapOperation(execution),
		Code:      code,
		Class:     ClassifyUnknownBootstrapError(err),
		Detail:    unknownBootstrapDetail(err),
		Cause:     err,
	}
}

func nativeRestoreBootstrapFailure(execution *AgentExecution, err error) *BootstrapFailure {
	if errors.Is(err, errRemoteInitialPromptUncertain) {
		return nil
	}
	var restore *RestoreRequiredError
	if !errors.As(err, &restore) || (restore.RecoveryReason() != string(RestoreReasonNativeStateMissing) && restore.RecoveryReason() != string(RestoreReasonNativeResumeUnsupported)) {
		return nil
	}
	notSent := true
	return &BootstrapFailure{Operation: bootstrapOperation(execution), Code: restore.RecoveryReason(),
		Detail: bootstrapFailureDetail(restore.RecoveryReason()), PromptNotSent: &notSent, Cause: err}
}

func bootstrapFailureDetail(code string) string {
	switch code {
	case models.AgentErrorCauseCodeNativeStateMissing:
		return "The native conversation could not be loaded. Its retained history is preserved."
	case models.AgentErrorCauseCodeNativeResumeUnsupported:
		return "The provider cannot resume this native conversation. Its retained history is preserved."
	case models.AgentErrorCauseCodeAuthenticationRequired:
		return "Agent authentication is required."
	case models.AgentErrorCauseCodePermissionDenied:
		return "The required contribution access was denied."
	case models.AgentErrorCauseCodeDestinationInvalid:
		return "The contribution destination is not valid."
	case models.AgentErrorCauseCodeSourceBranchMissing:
		return "The contribution source branch is not available."
	case models.AgentErrorCauseCodeRuntimeCleanupFailed:
		return "The previous runtime could not be stopped. Check executor connectivity, then retry Resume."
	case models.AgentErrorCauseCodeTransportUnavailable:
		return "The contribution service could not be reached."
	case models.AgentErrorCauseCodeTimeout:
		return "The bootstrap operation timed out."
	case models.AgentErrorCauseCodeModelUnavailable:
		return "The requested model is unavailable."
	case models.AgentErrorCauseCodeModelSelectionFailed:
		return "The requested model could not be selected."
	case models.AgentErrorCauseCodeThinkingLevelUnavailable:
		return "The requested thinking level is unavailable for the selected model."
	case models.AgentErrorCauseCodeThinkingLevelFailed:
		return "The requested thinking level could not be applied."
	case models.AgentErrorCauseCodeThinkingLevelMismatch:
		return "The applied thinking level did not match the request."
	case models.AgentErrorCauseCodeThinkingLevelUnconfirmed:
		return "The requested thinking level was not confirmed."
	case models.AgentErrorCauseCodePermissionModeFailed:
		return "The requested permission mode could not be applied."
	case models.AgentErrorCauseCodePermissionModeUnconfirmed:
		return "The requested permission mode was not confirmed."
	case models.AgentErrorCauseCodePermissionModeMismatch:
		return "The applied permission mode did not match the request."
	case models.AgentErrorCauseCodePluginPreparationFailed:
		return models.AgentErrorCausePluginPreparationDetail
	case models.AgentErrorCauseCodeProcessExited:
		return models.AgentErrorCauseProcessExitedDetail
	default:
		return "The bootstrap operation could not be completed."
	}
}

func wrapBootstrapFailure(execution *AgentExecution, err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, ErrSessionTerminal) {
		return err
	}
	failure := bootstrapFailureFor(execution, err)
	if failure == nil {
		return err
	}
	return failure
}
