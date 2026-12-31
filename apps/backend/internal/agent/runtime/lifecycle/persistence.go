package lifecycle

import (
	"context"
	"errors"
	mcpprofile "github.com/kandev/kandev/internal/mcp/profile"
	"net/url"
	"strconv"
	"strings"
	"time"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

// ExecutorRunningWriter is the narrow persistence interface the lifecycle manager
// uses to keep the executors_running table in lockstep with the in-memory
// ExecutionStore. It is the *only* component allowed to write
// executors_running.agent_execution_id / container_id / runtime / status —
// orchestrator-side flows that need to update the row use the narrow setters
// (UpdateResumeToken with CAS) which can't clobber lifecycle-owned columns.
//
// This split is the structural fix for the agent-execution-id divergence bug:
// previously the orchestrator persisted execution_id in three tables via full-row
// UPDATEs, racing with the in-memory store and producing phantom IDs. After this
// refactor, executors_running is the single source of truth and the lifecycle
// manager owns its lifecycle.
type ExecutorRunningWriter interface {
	// UpsertExecutorRunning inserts or updates the row. Idle-suspension provenance
	// changes only through its compare-and-set methods, not lifecycle snapshots.
	UpsertExecutorRunning(ctx context.Context, running *models.ExecutorRunning) error

	// DeleteExecutorRunningBySessionID removes the row when an execution is
	// torn down. Idempotent: no-op if no row exists.
	DeleteExecutorRunningBySessionID(ctx context.Context, sessionID string) error

	// RepairExecutorRunningDead repairs a row in place (status=stopped, local_pid
	// cleared, last_seen re-stamped) while preserving resume_token/worktree. Used
	// instead of deletion when a stale-cleanup would otherwise destroy a resumable
	// row (#1597 resume-safety invariant). Idempotent-friendly: returns
	// ErrExecutorRunningNotFound if no row exists.
	RepairExecutorRunningDead(ctx context.Context, sessionID string) error
}

type idleSuspensionInventory interface {
	GetExecutorRunningBySessionID(context.Context, string) (*models.ExecutorRunning, error)
	ClaimExecutorRunningIdleSuspension(context.Context, string, string, time.Time, string, time.Time) (bool, error)
	ValidateExecutorRunningIdleSuspensionPolicy(context.Context, string, string, string, time.Time) (bool, error)
	CompareAndSetExecutorRunningIdleSuspension(context.Context, string, string, time.Time, string, string) error
}

// SetExecutorRunningWriter wires the writer used to persist row state in
// lockstep with executionStore.Add / Remove. Must be called during DI before
// any Launch / createExecution can run, otherwise the in-memory store will
// drift from the DB and the divergence bug returns.
//
// Optional only for tests that don't exercise the persistence path.
func (m *Manager) SetExecutorRunningWriter(w ExecutorRunningWriter) {
	m.runningWriter = w
	m.wireKubernetesEnvironmentStore()
}

// buildRunningFromExecution maps an in-memory execution into the persistence
// shape. Used at every executionStore.Add success site so the DB row is always
// derived from the same source of truth as the store.
//
// Carries forward resume_token / last_message_uuid / metadata from any
// pre-existing row (a previous run's resume state) so the lifecycle write
// doesn't clobber data the orchestrator's narrow CAS update wrote earlier.
func buildRunningFromExecution(execution *AgentExecution, prior *models.ExecutorRunning) *models.ExecutorRunning {
	agentctlURL := execution.AgentctlURL()
	agentctlPort := agentctlPortFromExecution(execution, agentctlURL)
	pid := agentctlPIDFromExecution(execution)
	var lastSeenAt *time.Time
	if agentctlURL != "" || agentctlPort > 0 || pid > 0 {
		now := time.Now().UTC()
		lastSeenAt = &now
	}

	metadata := execution.MetadataSnapshot()
	activityAt, _, _ := execution.promptActivitySnapshot()
	if metadata == nil {
		metadata = make(map[string]interface{})
	}
	if execution.DeliveryStreamID != "" {
		metadata[MetadataKeyDeliveryStreamID] = execution.DeliveryStreamID
	}
	if execution.DeliveryIncarnationID != "" {
		metadata[MetadataKeyDeliveryIncarnationID] = execution.DeliveryIncarnationID
	}
	if execution.DeliveryHarnessGeneration != 0 {
		metadata[MetadataKeyDeliveryHarnessGeneration] = execution.DeliveryHarnessGeneration
	}
	delete(metadata, idleActivityMetadataKey)
	if !activityAt.IsZero() {
		metadata[idleActivityMetadataKey] = map[string]interface{}{
			"execution_id": execution.ID,
			"activity_at":  activityAt.UTC().Format(time.RFC3339Nano),
		}
	}
	if execution.OfficeAgentProfileID != "" {
		if metadata == nil {
			metadata = make(map[string]interface{})
		}
		metadata[MetadataKeyOfficeAgentProfileID] = execution.OfficeAgentProfileID
	}
	if execution.OriginalWorkspacePath != "" {
		if metadata == nil {
			metadata = make(map[string]interface{})
		}
		metadata[MetadataKeyOriginalWorkspacePath] = execution.OriginalWorkspacePath
	}
	running := &models.ExecutorRunning{
		ID:                 executionInventorySessionID(execution),
		SessionID:          executionInventorySessionID(execution),
		TaskID:             execution.TaskID,
		ExecutorID:         strings.TrimSpace(getMetadataString(metadata, "executor_id")),
		ExecutionProfileID: execution.AgentProfileID,
		Runtime:            execution.RuntimeName,
		Status:             executorRunningStatusFromExecution(execution),
		Resumable:          true,
		AgentExecutionID:   execution.ID,
		// The writer refuses to register an execution whose task has moved.
		ExpectedWorkspaceID: execution.WorkspaceID,
		ContainerID:         execution.ContainerID,
		AgentctlURL:         agentctlURL,
		AgentctlPort:        agentctlPort,
		PID:                 pid,
		WorktreeID:          getMetadataString(metadata, MetadataKeyWorktreeID),
		WorktreePath:        getMetadataString(metadata, "worktree_path"),
		WorktreeBranch:      getMetadataString(metadata, MetadataKeyWorktreeBranch),
		Metadata:            FilterPersistentMetadata(metadata),
		LastSeenAt:          lastSeenAt,
	}
	if execution.TaskEnvironmentID != "" {
		if running.Metadata == nil {
			running.Metadata = make(map[string]interface{})
		}
		running.Metadata[MetadataKeyTaskEnvironmentID] = execution.TaskEnvironmentID
	}
	if officeProfileID := strings.TrimSpace(execution.OfficeAgentProfileID); officeProfileID != "" {
		if running.Metadata == nil {
			running.Metadata = make(map[string]interface{})
		}
		running.Metadata[MetadataKeyOfficeAgentProfileID] = officeProfileID
	}
	if execution.Owner.Kind == ExecutionOwnerRun {
		if running.Metadata == nil {
			running.Metadata = make(map[string]interface{})
		}
		running.Metadata[runExecutionOwnerMetadataKey] = execution.Owner
		running.Resumable = false
		running.WorktreePath = execution.WorkspacePath
	}
	if prior != nil {
		running.IdleSuspensionState = prior.IdleSuspensionState
		if strings.TrimSpace(prior.ExecutorID) != "" {
			running.ExecutorID = prior.ExecutorID
		}
		if prior.ExecutionProfileID == execution.AgentProfileID {
			running.ResumeToken = prior.ResumeToken
			running.LastMessageUUID = prior.LastMessageUUID
		}
		// Preserve metadata keys the orchestrator owns (context_window, prepare_result, etc.)
		// by merging prior metadata under our own keys. FilterPersistentMetadata above stripped
		// transient lifecycle-only keys; the prior row's metadata has the orchestrator-owned
		// keys we want to carry forward.
		if running.Metadata == nil {
			running.Metadata = make(map[string]interface{})
		}
		for k, v := range prior.Metadata {
			if mcpprofile.IsProviderMCPMetadataKey(k) || k == metadataKeyPassthroughMCPClaims || k == idleActivityMetadataKey || k == mcpprofile.BuiltinBindingMetadataKey ||
				k == MetadataKeySSHLaunchReceipt || IsRuntimeSecretMetadataKey(k) {
				// Current execution metadata owns claim state. Copying an absent
				// claim or clock from a prior row would undo its removal. The SSH
				// launch receipt is the same shape of fact: a replacement launch
				// that cleared it must never inherit the predecessor's proof.
				continue
			}
			if _, ok := running.Metadata[k]; !ok {
				running.Metadata[k] = v
			}
		}
	}
	return running
}

func agentctlPortFromExecution(execution *AgentExecution, agentctlURL string) int {
	if execution == nil {
		return 0
	}
	if execution.standalonePort > 0 {
		return execution.standalonePort
	}
	if port := execution.metadataInt(MetadataKeySSHLocalForwardPort); port > 0 {
		return port
	}
	if port := execution.metadataInt(MetadataKeyLocalPort); port > 0 {
		return port
	}
	if agentctlURL == "" {
		return 0
	}
	parsed, err := url.Parse(agentctlURL)
	if err != nil {
		return 0
	}
	port, err := strconv.Atoi(parsed.Port())
	if err != nil {
		return 0
	}
	return port
}

// resolveLocalPID returns the host-local liveness handle for an execution's
// executors_running row. For local/standalone runtimes this is the standalone
// agentctl control-server PID Kandev spawned on this host; for every other
// runtime it is 0. SSH/remote processes live on another host (tracked via the
// remote-host PID column) and docker processes live in a container, so this
// never returns a pid for a non-local runtime — a local-process liveness check
// can therefore never run against a remote row (#1597 runtime-aware liveness).
func (m *Manager) resolveLocalPID(execution *AgentExecution) int {
	if execution == nil {
		return 0
	}
	if execution.RuntimeName == agentruntime.RuntimeStandalone {
		if execution.standaloneHostPID > 0 {
			return execution.standaloneHostPID
		}
		return int(m.standaloneHostPID.Load())
	}
	return 0
}

func agentctlPIDFromExecution(execution *AgentExecution) int {
	if execution == nil {
		return 0
	}
	return execution.metadataInt(MetadataKeySSHRemoteAgentctlPID)
}

func metadataInt(metadata map[string]interface{}, key string) int {
	if metadata == nil {
		return 0
	}
	switch v := metadata[key].(type) {
	case int:
		return v
	case int64:
		return int(v)
	case float64:
		return int(v)
	case string:
		n, err := strconv.Atoi(v)
		if err != nil {
			return 0
		}
		return n
	default:
		return 0
	}
}

// isTerminalExecutorRunningStatus reports whether a row status (as produced by
// executorRunningStatusFromExecution) marks the execution as finished — the
// states in which the row must not carry a live local liveness handle.
func isTerminalExecutorRunningStatus(status string) bool {
	switch status {
	case models.ExecutorRunningStatusFailed,
		models.ExecutorRunningStatusStopped,
		models.ExecutorRunningStatusComplete:
		return true
	default:
		return false
	}
}

func executorRunningStatusFromExecution(execution *AgentExecution) string {
	if execution == nil {
		return models.ExecutorRunningStatusStarting
	}
	switch execution.Status {
	case v1.AgentStatusRunning:
		return models.ExecutorRunningStatusRunning
	case v1.AgentStatusReady:
		return models.ExecutorRunningStatusReady
	case v1.AgentStatusFailed:
		return models.ExecutorRunningStatusFailed
	case v1.AgentStatusStopped:
		return models.ExecutorRunningStatusStopped
	case v1.AgentStatusCompleted:
		return models.ExecutorRunningStatusComplete
	default:
		return models.ExecutorRunningStatusStarting
	}
}

// persistExecutorRunning writes the executors_running row for an execution that
// was just successfully Add'd to the in-memory store. Called from createExecution
// and Launch immediately after a successful Add so the DB row is created in
// lockstep with the in-memory entry.
//
// Carries forward resume_token / metadata from any prior row so an in-flight
// resume token written by a previous execution's storeResumeToken handler is
// not lost. The lifecycle manager owns agent_execution_id / container_id /
// runtime / status; the orchestrator owns resume_token / last_message_uuid /
// metadata.context_window via narrow CAS updates.
//
// Status-only persistence is best-effort: the in-memory store is still the
// runtime authority and a later transition can re-upsert its durable mirror.
// New-runtime registration calls persistExecutorRunningResult directly and
// fails closed because task cleanup relies on this row for race inventory.
func (m *Manager) persistExecutorRunning(ctx context.Context, execution *AgentExecution) {
	_ = m.persistExecutorRunningResult(ctx, execution)
}

// buildRunningForPersistence reads a tracked execution while the execution
// store's read lock is held. Status transitions use that store lock, so taking
// the same lock here prevents persistence from racing with an asynchronous
// readiness failure. Callers that are persisting an execution before it is
// tracked still use the mapper directly.
func (m *Manager) buildRunningForPersistence(
	execution *AgentExecution,
	prior *models.ExecutorRunning,
) *models.ExecutorRunning {
	if execution == nil || m.executionStore == nil {
		return buildRunningFromExecution(execution, prior)
	}

	var running *models.ExecutorRunning
	if err := m.executionStore.WithRLock(execution.ID, func(tracked *AgentExecution) {
		running = buildRunningFromExecution(tracked, prior)
	}); err == nil {
		return running
	}
	return buildRunningFromExecution(execution, prior)
}

func (m *Manager) persistExecutorRunningResult(ctx context.Context, execution *AgentExecution) error {
	if m.runningWriter == nil {
		// Permitted in tests that don't exercise persistence; logged so a
		// missed wire-up in production stands out.
		m.logger.Debug("no executor-running writer configured; skipping row persistence",
			zap.String("execution_id", execution.ID),
			zap.String("session_id", execution.SessionID))
		return nil
	}

	// Best-effort read of any pre-existing row so we carry forward the orchestrator-
	// owned columns. A prior row exists when: (a) backend is restarting and a
	// recovered execution is being persisted, or (b) a session is being re-launched
	// after a fresh-fallback cleanup that did NOT delete the row.
	//
	// The upsert overwrites resume_token / last_message_uuid with excluded values,
	// so those are safe to write only when we know their current values — i.e. when
	// the prior read succeeded or positively confirmed no row exists. If the read
	// itself FAILS (transient DB error, not "not found"), we must NOT proceed: a
	// blind upsert would blank a live resume_token, costing the session its resume
	// ability (#1597 resume-safety invariant). Skipping is fail-safe — the row keeps
	// its current columns and the next transition (or reconciliation) re-persists.
	var prior *models.ExecutorRunning
	if reader, ok := m.runningWriter.(executorRunningReader); ok {
		existing, err := reader.GetExecutorRunningBySessionID(ctx, executionInventorySessionID(execution))
		switch {
		case err == nil:
			prior = existing
		case errors.Is(err, models.ErrExecutorRunningNotFound):
			// No prior row — first insert; nothing to carry forward.
		default:
			m.logger.Warn("skipping executors_running upsert: prior-row read failed, refusing to risk clobbering resume_token",
				zap.String("execution_id", execution.ID),
				zap.String("session_id", execution.SessionID),
				zap.Error(err))
			return err
		}
	}
	if execution.AgentProfileID == "" && prior != nil {
		execution.AgentProfileID = prior.ExecutionProfileID
	}

	running := m.buildRunningForPersistence(execution, prior)
	// Attach the host-local liveness handle for local/standalone rows. Kept out
	// of buildRunningFromExecution (a pure mapper) because the PID lives on the
	// manager, wired from the agentctl launcher at DI. resolveLocalPID returns 0
	// for non-local runtimes, so a local-process check can never target a remote
	// (SSH/docker) row. A terminal row carries no handle: for standalone the
	// resolved PID is the shared agentctl control server, which outlives the
	// session, and a completed/failed/stopped row must not claim a live process
	// (#1597 truthful executor rows) — matching RepairExecutorRunningDead.
	if !isTerminalExecutorRunningStatus(running.Status) {
		running.LocalPID = m.resolveLocalPID(execution)
	}
	// last_seen_at reflects an actual liveness observation: every hooked
	// transition re-stamps it. buildRunningFromExecution already stamps when a
	// live endpoint is known; also stamp when we only have a local handle so a
	// local row is never left with a NULL last_seen_at once populated.
	if running.LastSeenAt == nil && running.LocalPID > 0 {
		now := time.Now().UTC()
		running.LastSeenAt = &now
	}
	if err := m.runningWriter.UpsertExecutorRunning(ctx, running); err != nil {
		m.logger.Error("failed to persist executors_running row in lockstep with store",
			zap.String("execution_id", execution.ID),
			zap.String("session_id", execution.SessionID),
			zap.Error(err))
		return err
	}
	return nil
}

// deleteExecutorRunning tears down the persistence row when an execution is
// cleaned up (CleanupStaleExecutionBySessionID). Called after executionStore.Remove
// so the in-memory and persistent state are gone in the same operation.
//
// Resume-safety invariant (#1597 resume-safety invariant): a row that still holds
// a resume_token, or still claims a running execution, is REPAIRED in place
// (status=stopped, local_pid cleared) rather than deleted. This keeps a
// non-terminal session visible while a stale runtime is being replaced and
// preserves resumable conversations if a subsequent relaunch fails. On the
// happy path the relaunch UPSERTs a fresh row over the repaired one, so
// repairing costs nothing. Rows that are already stopped and have no token are
// deleted as before.
//
// This remains a narrower rule than models.RowMustBePreserved because the
// lifecycle tier does not own task-session state. The running status is the
// local signal that a non-terminal session may still need the row; the
// orchestrator applies the full task-state invariant during reconciliation.
//
// Best-effort: a failure here is logged but doesn't propagate.
func (m *Manager) deleteExecutorRunning(ctx context.Context, sessionID string, expectedExecutionIDs ...string) {
	if m.runningWriter == nil {
		return
	}
	expectedExecutionID := ""
	if len(expectedExecutionIDs) > 0 {
		expectedExecutionID = expectedExecutionIDs[0]
	}

	if m.skipExecutorRunningCleanup(ctx, sessionID, expectedExecutionID) {
		return
	}

	deleteErr := m.deleteExecutorRunningRow(ctx, sessionID, expectedExecutionID)
	if deleteErr != nil {
		// "not found" is expected for sessions that were never launched; everything
		// else is a real I/O failure (write timeout, locked DB) and should surface.
		if errors.Is(deleteErr, models.ErrExecutorRunningNotFound) {
			m.logger.Debug("delete executors_running on cleanup: row not found",
				zap.String("session_id", sessionID))
		} else {
			m.logger.Warn("delete executors_running on cleanup",
				zap.String("session_id", sessionID),
				zap.Error(deleteErr))
		}
	}
}

// skipExecutorRunningCleanup inspects the row before deletion. It returns true
// when cleanup must stop because the row is rotated, resumable, missing, or
// unreadable. A writer without a reader keeps the historical best-effort path.
func (m *Manager) skipExecutorRunningCleanup(ctx context.Context, sessionID, expectedExecutionID string) bool {
	reader, ok := m.runningWriter.(executorRunningReader)
	if !ok {
		m.logger.Warn("delete executors_running on cleanup: writer does not support reading; resume-safety check skipped",
			zap.String("session_id", sessionID))
		return false
	}
	existing, err := reader.GetExecutorRunningBySessionID(ctx, sessionID)
	if expectedExecutionID != "" && existing != nil && existing.AgentExecutionID != expectedExecutionID {
		m.logger.Info("skipping executors_running cleanup for rotated execution",
			zap.String("session_id", sessionID),
			zap.String("expected_execution_id", expectedExecutionID),
			zap.String("current_execution_id", existing.AgentExecutionID))
		return true
	}
	if err == nil && existing != nil &&
		(existing.ResumeToken != "" || existing.Status == models.ExecutorRunningStatusRunning) {
		return m.repairExecutorRunningAfterCleanup(ctx, sessionID, expectedExecutionID, existing.UpdatedAt)
	}
	if errors.Is(err, models.ErrExecutorRunningNotFound) {
		m.logger.Debug("delete executors_running on cleanup: row not found",
			zap.String("session_id", sessionID))
		return true
	}
	if err != nil {
		m.logger.Warn("skipping executors_running delete: prior-row read failed, refusing to risk deleting a resumable row",
			zap.String("session_id", sessionID),
			zap.Error(err))
		return true
	}
	return false
}

func (m *Manager) repairExecutorRunningAfterCleanup(
	ctx context.Context,
	sessionID, expectedExecutionID string,
	expectedUpdatedAt time.Time,
) bool {
	var repairErr error
	if casWriter, ok := m.runningWriter.(executorRunningCASWriter); ok && expectedExecutionID != "" {
		repairErr = casWriter.RepairExecutorRunningDeadIfCurrent(
			ctx, sessionID, expectedExecutionID, expectedUpdatedAt,
		)
	} else {
		repairErr = m.runningWriter.RepairExecutorRunningDead(ctx, sessionID)
	}
	if repairErr == nil || errors.Is(repairErr, models.ErrExecutorRunningNotFound) {
		m.logger.Info("repaired resumable executors_running row instead of deleting (resume-safety invariant)",
			zap.String("session_id", sessionID))
		return true
	}
	if errors.Is(repairErr, models.ErrExecutionRotated) {
		m.logger.Info("skipping executors_running repair for rotated execution",
			zap.String("session_id", sessionID),
			zap.String("expected_execution_id", expectedExecutionID))
		return true
	}
	m.logger.Warn("failed to repair resumable executors_running row on cleanup; leaving row intact",
		zap.String("session_id", sessionID),
		zap.Error(repairErr))
	return true
}

func (m *Manager) deleteExecutorRunningRow(ctx context.Context, sessionID, expectedExecutionID string) error {
	casWriter, hasCAS := m.runningWriter.(executorRunningCASWriter)
	if !hasCAS || expectedExecutionID == "" {
		return m.runningWriter.DeleteExecutorRunningBySessionID(ctx, sessionID)
	}
	var expectedUpdatedAt time.Time
	if reader, ok := m.runningWriter.(executorRunningReader); ok {
		if current, readErr := reader.GetExecutorRunningBySessionID(ctx, sessionID); readErr == nil && current != nil {
			expectedUpdatedAt = current.UpdatedAt
		}
	}
	return casWriter.DeleteExecutorRunningIfCurrent(ctx, sessionID, expectedExecutionID, expectedUpdatedAt)
}

// executorRunningReader is the optional read-side of the writer used to fetch
// a prior row before re-upserting. Implementing it lets the writer carry forward
// orchestrator-owned columns; not implementing it just means we always write
// fresh state (acceptable for first-time inserts).
type executorRunningReader interface {
	GetExecutorRunningBySessionID(ctx context.Context, sessionID string) (*models.ExecutorRunning, error)
}

// executorRunningLister is the optional read-side used to enumerate the
// startup recovery inventory: every live (non-terminal) executors_running row
// on the standalone control server (worktree/local executors). A writer that
// doesn't implement it has no recovery candidates to offer.
type executorRunningLister interface {
	ListExecutorsRunningLiveStandalone(ctx context.Context) ([]*models.ExecutorRunning, error)
}

type pluginExecutorRunningLister interface {
	ListExecutorsRunningPluginRemote(ctx context.Context) ([]*models.ExecutorRunning, error)
}

type executorRunningInventoryLister interface {
	ListExecutorsRunning(ctx context.Context) ([]*models.ExecutorRunning, error)
}

// ListLiveStandaloneExecutorsRunning returns the startup recovery inventory:
// every live standalone executors_running row, read at startup step 3 before
// any control-server contact, so the recovery guard can be taken against it
// (discovery H). Best-effort: a writer that doesn't support listing yields no
// candidates rather than an error, matching this file's other optional
// capabilities.
func (m *Manager) ListLiveStandaloneExecutorsRunning(ctx context.Context) ([]*models.ExecutorRunning, error) {
	lister, ok := m.runningWriter.(executorRunningLister)
	if !ok {
		return nil, nil
	}
	return lister.ListExecutorsRunningLiveStandalone(ctx)
}

// ListLivePluginExecutorsRunning includes stopped inventory so callers can
// distinguish a retained environment from an empty session record.
func (m *Manager) ListLivePluginExecutorsRunning(ctx context.Context) ([]*models.ExecutorRunning, error) {
	lister, ok := m.runningWriter.(pluginExecutorRunningLister)
	if !ok {
		return nil, nil
	}
	return lister.ListExecutorsRunningPluginRemote(ctx)
}

// ListLiveRemoteExecutorsRunning returns supported remote runtime rows from a
// single persisted inventory snapshot. Plugin rows keep their separate
// lister because it intentionally includes terminal rows for plugin cleanup.
// A stopped row is included only when an active pending delivery recovery and
// intact owner bindings identify it as a previously misclassified live owner.
func (m *Manager) ListLiveRemoteExecutorsRunning(ctx context.Context) ([]*models.ExecutorRunning, error) {
	lister, ok := m.runningWriter.(executorRunningInventoryLister)
	if !ok {
		return nil, nil
	}
	rows, err := lister.ListExecutorsRunning(ctx)
	if err != nil {
		return nil, err
	}
	remote := make([]*models.ExecutorRunning, 0, len(rows))
	for _, row := range rows {
		if row == nil || remoteRecoveryOwnerUnsupported(row) || !isRemoteRecoveryRuntime(row.Runtime) || row.Runtime == agentruntime.RuntimePluginRemote ||
			row.SessionID == "" || row.AgentExecutionID == "" {
			continue
		}
		if isTerminalExecutorRunningStatus(row.Status) {
			if row.Status != models.ExecutorRunningStatusStopped || !m.stoppedRemoteOwnerInspectable(ctx, row) {
				continue
			}
		}
		remote = append(remote, cloneRemoteRecoveryRecord(row))
	}
	return remote, nil
}

type executorRunningCASWriter interface {
	RepairExecutorRunningDeadIfCurrent(
		ctx context.Context,
		sessionID, expectedExecutionID string,
		expectedUpdatedAt time.Time,
	) error
	DeleteExecutorRunningIfCurrent(
		ctx context.Context,
		sessionID, expectedExecutionID string,
		expectedUpdatedAt time.Time,
	) error
}

type executorRunningOwnerCASWriter interface {
	RepairExecutorRunningDeadIfOwnerCurrent(
		ctx context.Context,
		sessionID, expectedExecutionID string,
		expectedUpdatedAt time.Time,
		owner models.RemoteRecoveryOwnerLockIDs,
		validateOwner func(context.Context) error,
	) error
}

type stoppedRemoteExecutionOwnerCASWriter interface {
	SettleStoppedRemoteExecutionIfOwnerCurrent(
		ctx context.Context,
		sessionID, expectedExecutionID string,
		expectedUpdatedAt time.Time,
		expectedSessionState models.TaskSessionState,
		interruptedTurnID string,
		terminalOutcome models.DeliverySubmissionState,
		workflowOutcome *models.AgentDeliveryEffect,
		owner models.RemoteRecoveryOwnerLockIDs,
		validateOwner func(context.Context) error,
	) (bool, time.Time, error)
}

type activeSessionTurnReader interface {
	GetActiveTurnBySessionID(ctx context.Context, sessionID string) (*models.Turn, error)
}

type executorRunningOwnerAbsentWriter interface {
	ConfirmExecutorRunningAbsentIfOwnerCurrent(
		ctx context.Context,
		sessionID string,
		owner models.RemoteRecoveryOwnerLockIDs,
		validateOwner func(context.Context) error,
	) error
}
