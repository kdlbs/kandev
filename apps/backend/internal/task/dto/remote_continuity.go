package dto

import (
	"context"
	"strings"
	"time"

	"github.com/kandev/kandev/internal/common/offlinebudget"
	"github.com/kandev/kandev/internal/task/models"
)

// Workspace lifetime values are independent from process liveness and output
// retention.
const (
	WorkspaceLifetimeResource         = "resource"
	WorkspaceLifetimePersistentVolume = "persistent_volume"
	WorkspaceLifetimeEphemeral        = "ephemeral"
	WorkspaceLifetimeUnknown          = "unknown"

	OutputRecoveryJournaled   = "journaled"
	OutputRecoveryLimited     = "limited"
	OutputRecoveryUnavailable = "unavailable"
	OutputRecoveryUnknown     = "unknown"

	OfflineCancellationSupported   = "supported"
	OfflineCancellationUnsupported = "unsupported"
	OfflineCancellationUnknown     = "unknown"

	RecoveryConnectionConnected    = "connected"
	RecoveryConnectionDisconnected = "disconnected"
	RecoveryConnectionPreparing    = "preparing"
	RecoveryConnectionReconnecting = "reconnecting"
	RecoveryConnectionCatchingUp   = "catching_up"
	RecoveryConnectionStopped      = "stopped"
	RecoveryConnectionUnknown      = "unknown"

	RecoveryHistoryVerified   = "verified"
	RecoveryHistoryIncomplete = "incomplete"
	RecoveryHistoryUnverified = "unverified"
	RecoveryHistoryUnknown    = "unknown"

	RecoveryTurnRunning   = "running"
	RecoveryTurnCompleted = "completed"
	RecoveryTurnPaused    = "paused"
	RecoveryTurnFailed    = "failed"
	RecoveryTurnStopped   = "stopped"
	RecoveryTurnUnknown   = "unknown"

	RecoveryActionNone       = "none"
	RecoveryActionResume     = "resume"
	RecoveryActionStartFresh = "start_fresh"
	RecoveryActionStorage    = "storage"
)

// RecoveryEstimateDTO is the preflight expectation derived from an authorized
// executor profile. It carries closed states and never exposes profile paths or
// provider storage roots.
type RecoveryEstimateDTO struct {
	WorkspaceLifetime    string `json:"workspace_lifetime"`
	OutputRecovery       string `json:"output_recovery"`
	OfflineBudgetMinutes *int   `json:"offline_budget_minutes,omitempty"`
	OfflineCancellation  string `json:"offline_cancellation"`
}

// RecoverySummaryDTO is the verified per-session recovery state. Generation is
// scoped to the backend owner and supersedes older revisions from another owner.
type RecoverySummaryDTO struct {
	TaskID               string     `json:"task_id"`
	SessionID            string     `json:"session_id"`
	LaunchAttemptID      string     `json:"launch_attempt_id,omitempty"`
	Generation           uint64     `json:"generation"`
	Revision             uint64     `json:"revision"`
	WorkspaceLifetime    string     `json:"workspace_lifetime"`
	OutputRecovery       string     `json:"output_recovery"`
	OfflineBudgetMinutes *int       `json:"offline_budget_minutes,omitempty"`
	OfflineCancellation  string     `json:"offline_cancellation"`
	Connection           string     `json:"connection"`
	LastConfirmedSyncAt  *time.Time `json:"last_confirmed_sync_at,omitempty"`
	HistoryIntegrity     string     `json:"history_integrity"`
	TurnDisposition      string     `json:"turn_disposition"`
	SafeAction           string     `json:"safe_action"`
	WorkspaceLost        bool       `json:"workspace_lost,omitempty"`
	SendBlocked          bool       `json:"send_blocked,omitempty"`
	// Optional foreground recovery progress. Older servers omit these
	// fields; absent values never grant a new action.
	Stage          string     `json:"stage,omitempty"`
	Reason         string     `json:"reason,omitempty"`
	LastProgressAt *time.Time `json:"last_progress_at,omitempty"`
	RecheckAllowed bool       `json:"recheck_allowed,omitempty"`
}

// Closed sanitized recovery stage and blocker reason values shared with the
// web parser. Raw provider messages never appear here.
const (
	RecoveryStageChecking  = "checking"
	RecoveryStageWaking    = "waking"
	RecoveryStageAttaching = "attaching"
	RecoveryStageVerifying = "verifying"
	RecoveryStageReplaying = "replaying"

	RecoveryReasonProviderAsleep        = "provider_asleep"
	RecoveryReasonProviderMissing       = "provider_missing"
	RecoveryReasonControllerUnavailable = "controller_unavailable"
	RecoveryReasonProviderTimeout       = "provider_timeout"
	RecoveryReasonProviderAuth          = "provider_auth"
	RecoveryReasonOwnerMismatch         = "owner_mismatch"
	RecoveryReasonMissingSubmission     = "missing_submission"
	RecoveryReasonReplayGap             = "replay_gap"
	RecoveryReasonProviderUnavailable   = "provider_unavailable"
	RecoveryReasonRecoveryBlocked       = "recovery_blocked"
)

func (s RecoverySummaryDTO) GetSessionID() string { return s.SessionID }

// RecoverySummaryProvider surfaces the current persisted recovery projection.
type RecoverySummaryProvider interface {
	RecoverySummary(ctx context.Context, sessionID string) *RecoverySummaryDTO
}

// EnrichRecoverySummary stamps the current session recovery projection onto a
// full session read. A missing provider leaves the field absent for older
// sources.
func EnrichRecoverySummary(ctx context.Context, session *TaskSessionDTO, provider RecoverySummaryProvider) {
	if session == nil || provider == nil {
		return
	}
	summary := provider.RecoverySummary(ctx, session.ID)
	if summary == nil || summary.SessionID != session.ID {
		return
	}
	session.RecoverySummary = summary
}

// EnrichRecoverySummarySummary is EnrichRecoverySummary for the lightweight
// session summary projection.
func EnrichRecoverySummarySummary(
	ctx context.Context,
	session *TaskSessionSummaryDTO,
	provider RecoverySummaryProvider,
) {
	if session == nil || provider == nil {
		return
	}
	summary := provider.RecoverySummary(ctx, session.ID)
	if summary == nil || summary.SessionID != session.ID {
		return
	}
	session.RecoverySummary = summary
}

// RecoveryEstimateFor derives the preflight guarantees for one selected
// profile. Unknown inputs remain unknown instead of becoming optimistic claims.
func RecoveryEstimateFor(profile *models.ExecutorProfile, executor *models.Executor) *RecoveryEstimateDTO {
	if profile == nil {
		return &RecoveryEstimateDTO{
			WorkspaceLifetime:   WorkspaceLifetimeUnknown,
			OutputRecovery:      OutputRecoveryUnknown,
			OfflineCancellation: OfflineCancellationUnknown,
		}
	}
	executorType := models.ExecutorType("")
	if executor != nil {
		executorType = executor.Type
	}
	workspaceLifetime := estimateWorkspaceLifetime(profile, executor, executorType)
	outputRecovery := estimateOutputRecovery(profile, executorType)
	return &RecoveryEstimateDTO{
		WorkspaceLifetime:    workspaceLifetime,
		OutputRecovery:       outputRecovery,
		OfflineBudgetMinutes: estimateOfflineBudget(profile.Config),
		OfflineCancellation:  cancellationForOutput(outputRecovery),
	}
}

func estimateWorkspaceLifetime(
	profile *models.ExecutorProfile,
	executor *models.Executor,
	executorType models.ExecutorType,
) string {
	switch executorType {
	case models.ExecutorTypeSprites:
		return WorkspaceLifetimeResource
	case models.ExecutorTypeSSH, models.ExecutorTypeLocal, models.ExecutorTypeLocalPC, models.ExecutorTypeWorktree:
		return WorkspaceLifetimePersistentVolume
	case models.ExecutorTypeLocalDocker, models.ExecutorTypeRemoteDocker:
		return WorkspaceLifetimeResource
	case models.ExecutorTypeKubernetes:
		return kubernetesWorkspaceLifetime(profile)
	case models.ExecutorTypePluginRemote:
		return pluginWorkspaceLifetime(executor)
	default:
		return WorkspaceLifetimeUnknown
	}
}

func kubernetesWorkspaceLifetime(profile *models.ExecutorProfile) string {
	switch strings.TrimSpace(kubernetesWorkspaceMode(profile.Config)) {
	case "managed_pvc", "existing_claim":
		return WorkspaceLifetimePersistentVolume
	case "empty_dir":
		return WorkspaceLifetimeEphemeral
	default:
		return WorkspaceLifetimeUnknown
	}
}

func pluginWorkspaceLifetime(executor *models.Executor) string {
	if executor == nil || executor.Provider == nil {
		return WorkspaceLifetimeUnknown
	}
	switch strings.ToLower(strings.TrimSpace(executor.Provider.Capabilities.Retention)) {
	case "persistent":
		return WorkspaceLifetimePersistentVolume
	case "ephemeral":
		return WorkspaceLifetimeEphemeral
	case "bounded":
		return WorkspaceLifetimeResource
	default:
		return WorkspaceLifetimeUnknown
	}
}

func estimateOutputRecovery(profile *models.ExecutorProfile, executorType models.ExecutorType) string {
	switch executorType {
	case models.ExecutorTypeSprites, models.ExecutorTypeSSH, models.ExecutorTypeRemoteDocker:
		return OutputRecoveryJournaled
	case models.ExecutorTypeKubernetes:
		switch strings.TrimSpace(kubernetesWorkspaceMode(profile.Config)) {
		case "managed_pvc", "existing_claim":
			return OutputRecoveryJournaled
		case "empty_dir":
			return OutputRecoveryLimited
		default:
			return OutputRecoveryUnknown
		}
	case models.ExecutorTypeLocal, models.ExecutorTypeLocalPC, models.ExecutorTypeWorktree, models.ExecutorTypeLocalDocker:
		return OutputRecoveryLimited
	case models.ExecutorTypePluginRemote:
		return OutputRecoveryLimited
	default:
		return OutputRecoveryUnknown
	}
}

func kubernetesWorkspaceMode(config map[string]string) string {
	if value, ok := config["workspace.mode"]; ok {
		return value
	}
	return config["workspace_mode"]
}

func estimateOfflineBudget(config map[string]string) *int {
	minutes, err := offlinebudget.Parse(config[offlinebudget.Key])
	if err != nil {
		return nil
	}
	return &minutes
}

func cancellationForOutput(outputRecovery string) string {
	switch outputRecovery {
	case OutputRecoveryJournaled:
		return OfflineCancellationSupported
	case OutputRecoveryLimited, OutputRecoveryUnavailable:
		return OfflineCancellationUnsupported
	default:
		return OfflineCancellationUnknown
	}
}
