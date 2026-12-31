package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"go.uber.org/zap"

	"github.com/containerd/errdefs"

	"github.com/kandev/kandev/internal/agent/executor"
	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agentctl/tracing"
	agentctltypes "github.com/kandev/kandev/internal/agentctl/types"
	agentruntime "github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/startup"
	"github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

var errRecoveredTaskEnvironmentAbsent = errors.New("task environment identity: durable store answered with no value")
var errRecoveredAgentIdentityAbsent = errors.New("recovered agent identity is authoritatively absent")
var errSharedLocalDockerContainer = errors.New("local Docker container is shared by another tracked execution")

const (
	containerStateCreated = "created"
	containerStateExited  = "exited"
	containerStateRunning = "running"
)

type recoveryOutcomeSummary struct {
	candidateCount                 int
	candidateCountKnown            bool
	retrackedCount                 int
	notRetrackedNoMatchingInstance int
	notRetrackedResourceAbsent     int
	notRetrackedEnumerationFailed  int
	notRetrackedDeadline           int
	notRetrackedCanceled           int
	notRetrackedTaskID             int
	notRetrackedEnvironment        int
	notRetrackedAgent              int
	notRetrackedTurnStatus         int
	notRetrackedDuplicate          int
	notRetrackedAgentStopped       int
}

func (s recoveryOutcomeSummary) notRetrackedCount() int {
	// retrackedCount should never exceed candidateCount; clamp to 0 defensively.
	if !s.candidateCountKnown || s.candidateCount <= s.retrackedCount {
		return 0
	}
	return s.candidateCount - s.retrackedCount
}

func (s recoveryOutcomeSummary) knownNotRetrackedCount() int {
	return s.notRetrackedNoMatchingInstance + s.notRetrackedResourceAbsent + s.notRetrackedEnumerationFailed +
		s.notRetrackedDeadline + s.notRetrackedCanceled + s.notRetrackedTaskID +
		s.notRetrackedEnvironment + s.notRetrackedAgent + s.notRetrackedTurnStatus +
		s.notRetrackedDuplicate + s.notRetrackedAgentStopped
}

func (s recoveryOutcomeSummary) unknownNotRetrackedCount() int {
	unknown := s.notRetrackedCount() - s.knownNotRetrackedCount()
	if unknown < 0 {
		return 0
	}
	return unknown
}

func (s recoveryOutcomeSummary) logFields() []zap.Field {
	return []zap.Field{
		zap.Int("candidate_count", s.candidateCount),
		zap.Bool("candidate_count_known", s.candidateCountKnown),
		zap.Int("retracked_count", s.retrackedCount),
		zap.Int("not_retracked_count", s.notRetrackedCount()),
		zap.Int("not_retracked_no_matching_instance", s.notRetrackedNoMatchingInstance),
		zap.Int("not_retracked_recorded_resource_absent", s.notRetrackedResourceAbsent),
		zap.Int("not_retracked_enumeration_failed", s.notRetrackedEnumerationFailed),
		zap.Int("not_retracked_deadline", s.notRetrackedDeadline),
		zap.Int("not_retracked_canceled", s.notRetrackedCanceled),
		zap.Int("not_retracked_task_identity", s.notRetrackedTaskID),
		zap.Int("not_retracked_task_environment", s.notRetrackedEnvironment),
		zap.Int("not_retracked_agent_identity", s.notRetrackedAgent),
		zap.Int("not_retracked_turn_status", s.notRetrackedTurnStatus),
		zap.Int("not_retracked_duplicate_execution", s.notRetrackedDuplicate),
		zap.Int("not_retracked_agent_stopped", s.notRetrackedAgentStopped),
		zap.Int("not_retracked_unknown", s.unknownNotRetrackedCount()),
	}
}

// The startup policy belongs to one call, without mutating manager-wide configuration.
type deferredStartupRecoveryKey struct{}

// StartDeferredRemoteRecovery adopts local survivors before admitting new local
// instances. Remote attachment stays behind readiness and its exact owner guard.
func (m *Manager) StartDeferredRemoteRecovery(ctx context.Context) error {
	if err := m.PrepareStartupRecovery(ctx); err != nil {
		return err
	}
	return m.Start(context.WithValue(ctx, deferredStartupRecoveryKey{}, true))
}

// Start starts the lifecycle manager with its call-scoped startup policy.
func (m *Manager) Start(ctx context.Context) error {
	deferRemote, _ := ctx.Value(deferredStartupRecoveryKey{}).(bool)
	if m.executorRegistry == nil {
		m.logger.Warn("no runtime registry configured")
		return nil
	}

	runtimeNames := m.executorRegistry.List()
	m.logger.Info("starting lifecycle manager", zap.Int("runtimes", len(runtimeNames)))

	m.checkStartupRuntimeHealth(ctx, deferRemote)

	// AC-EXECUTORS-SURVIVAL-003.1: start this pass's re-tracked-session set
	// empty so a stale entry from an earlier Start() call (tests, or a
	// hypothetical re-Start) never leaks into this pass's outcome.
	m.resetRetrackedSessions()

	// Read every runtime-owned startup recovery record before contacting any
	// endpoint. Remote credentials are hydrated only on clones used for one
	// recovery attempt.
	startup.BeginStep(ctx, startup.StepSessionsRecovery)
	standaloneRecords, listErr := m.ListLiveStandaloneExecutorsRunning(ctx)
	pluginRecords, pluginListErr := m.ListLivePluginExecutorsRunning(ctx)
	remoteRecords, remoteListErr := m.ListLiveRemoteExecutorsRunning(ctx)
	if listErr == nil && pluginListErr != nil {
		listErr = pluginListErr
	}
	if remoteListErr != nil {
		m.logger.Warn("remote execution recovery inventory could not be read; remote owners remain untouched",
			zap.Error(remoteListErr))
	}
	records := append([]*models.ExecutorRunning(nil), standaloneRecords...)
	remoteRecordsForRecovery := make([]*models.ExecutorRunning, 0, len(remoteRecords)+len(pluginRecords))
	if listErr == nil && !deferRemote {
		remoteRecordsForRecovery = m.initialRemoteRecoveryRecords(ctx, pluginRecords, remoteRecords)
		records = append(records, remoteRecordsForRecovery...)
	}

	inventoryKnown := listErr == nil && remoteListErr == nil
	recoveryOutcome := recoveryOutcomeSummary{candidateCountKnown: inventoryKnown}
	m.runRecoveryErr = errors.Join(listErr, remoteListErr)
	if listErr != nil {
		// A failed read leaves the record set unknown, which is not the same
		// thing as empty. AC-EXECUTORS-SURVIVAL-002.6 stops a live instance
		// because it is known to have no record; passing an unknown set on as
		// an empty one would make every live instance look record-less and
		// send all of them down that orphan-stop path, so a transient database
		// error during startup would kill every agent that just survived the
		// restart. Recover nothing instead, on the same terms
		// AC-EXECUTORS-SURVIVAL-002.12 sets for the mirror failure -- the
		// adopted server that cannot be enumerated: report no recovered
		// instances, stop no instance, and leave every record to the existing
		// stale-execution repair path.
		m.logger.Error("skipping recovery: live executor recovery inventory could not be read, so no runtime can be correlated to a session",
			zap.Error(listErr))
		records = nil
		// The corpus is unknown, not zero: a failed read is not the same as
		// an empty inventory, so this activation is locked opaque (never
		// promoted to counted) rather than reporting SetTotal(0), which
		// would claim a known-empty corpus.
		startup.Degrade(ctx, startup.StepSessionsRecovery)
	}

	// Take a recovery guard for every named session except a confirmed
	// passthrough one, BEFORE any control server is contacted, so a
	// concurrent launch request cannot race re-tracking
	// (AC-EXECUTORS-SURVIVAL-002.8, AC-EXECUTORS-SURVIVAL-005.3). No lookup
	// configured is treated the same as a failed read: every session is
	// guarded rather than excluded.
	passthroughLookup := m.passthroughLookup
	if passthroughLookup == nil {
		passthroughLookup = func(context.Context, string) (bool, bool) { return false, false }
	}
	guardInventory := append([]*models.ExecutorRunning(nil), records...)
	guardInventory = append(guardInventory, remoteRecords...)
	guardedSessions := SessionsToGuard(ctx, sessionIDsFromExecutorRunning(guardInventory), passthroughLookup)
	guardedSet := make(map[string]struct{}, len(guardedSessions))
	for _, sessionID := range guardedSessions {
		guardedSet[sessionID] = struct{}{}
	}
	for _, remoteRecord := range remoteRecords {
		if remoteRecord != nil && remoteRecord.SessionID != "" {
			if _, exists := guardedSet[remoteRecord.SessionID]; !exists {
				guardedSessions = append(guardedSessions, remoteRecord.SessionID)
				guardedSet[remoteRecord.SessionID] = struct{}{}
			}
		}
	}
	for _, sessionID := range guardedSessions {
		m.recoveryGuard.AcquireOrObserve(sessionID)
	}

	// AC-EXECUTORS-SURVIVAL-005.3: the same classification also decides what
	// re-tracking may reach. A confirmed-passthrough session owns a real
	// agentctl instance that does outlive this backend, so without this the
	// enumeration would correlate it to its record and re-track a session
	// whose PTY agent died with the backend -- reporting it as having
	// survived, which the AC forbids. Only standalone records reach here
	// (ListLiveStandaloneExecutorsRunning), and StandaloneExecutor is the
	// only backend that reads them, so this narrows nothing else.
	standaloneRecords = recoverableRecords(standaloneRecords, guardedSessions)
	records = append(append([]*models.ExecutorRunning(nil), standaloneRecords...), remoteRecordsForRecovery...)
	progress := newRecoveryProgressLedger(records)
	if inventoryKnown {
		recoveryOutcome.candidateCount = len(records)
		startup.SetTotal(ctx, startup.StepSessionsRecovery, int64(len(records)))
	} else {
		startup.Degrade(ctx, startup.StepSessionsRecovery)
	}

	// AC-EXECUTORS-SURVIVAL-003.7: bound this pass's
	// adoption+enumeration+reconstruction work with a single deadline, clocked
	// from this launch's first control-server contact (or, absent one, from
	// right now). recoveryCtx now covers not just RecoverAll (the producer)
	// but every per-instance reconstruction step in the consumer loop below,
	// per design 02's "Startup" steps 4-7 sharing one deadline. A backend
	// implementation that honors ctx.Deadline() (see
	// StandaloneExecutor.RecoverInstances) may still let work already in
	// flight at the deadline finish in the background rather than aborting
	// it -- cancelling recoveryCtx once this pass is over only stops the
	// deadline timer itself from leaking, it never reaches that background
	// work, which deliberately runs against context.Background() instead.
	recoveryCtx, cancelRecovery := context.WithDeadline(ctx, m.recoveryDeadlineDeadline())
	var recovered []*ExecutorInstance
	var detailedOutcomes map[string]RecoveryCandidateOutcome
	var recoveryErr error
	if listErr == nil {
		recovered, detailedOutcomes, recoveryErr = m.executorRegistry.recoverDetailed(recoveryCtx, records, deferRemote)
		if recoveryErr != nil {
			m.runRecoveryErr = recoveryErr
			m.logger.Warn("failed to recover executions from some runtimes", zap.Error(recoveryErr))
		}
	}

	const recoveryOutcomeRetracked = "retracked"

	recordOutcomes := make(map[string]string)
	for _, rec := range records {
		if rec == nil || rec.SessionID == "" {
			continue
		}
		if outcome, ok := detailedOutcomes[rec.SessionID]; ok {
			recordOutcomes[rec.SessionID] = string(outcome)
		} else {
			recordOutcomes[rec.SessionID] = string(RecoveryOutcomeUnknown)
		}
	}

	setCandidateOutcome := func(sessionID, outcome string) {
		if recordOutcomes[sessionID] != recoveryOutcomeRetracked {
			recordOutcomes[sessionID] = outcome
		}
	}

	recoveredSessions := make(map[string]struct{}, len(recovered))
	for _, instance := range recovered {
		if instance != nil && instance.SessionID != "" {
			recoveredSessions[instance.SessionID] = struct{}{}
		}
	}
	var stopWG sync.WaitGroup
	if len(recovered) > 0 {
		for _, ri := range recovered {
			if ri != nil {
				if pending := m.pendingRemoteRecoveryForSession(ri.SessionID); pending != nil {
					if !m.beginRemoteRecovery(pending) {
						m.discardRemoteRecoveryInstance(ri)
						continue
					}
					err := m.processRecoveredRemoteInstance(recoveryCtx, pending, ri)
					m.finishRemoteRecoveryAttempt(pending)
					if err != nil {
						m.logger.Debug("remote recovery candidate remains guarded after startup attach",
							zap.String("session_id", ri.SessionID), zap.Error(err))
						if _, tracked := m.executionStore.Get(ri.InstanceID); !tracked {
							m.discardRemoteRecoveryInstance(ri)
						}
					} else {
						recordOutcomes[ri.SessionID] = recoveryOutcomeRetracked
						progress.advance(ctx, ri.SessionID)
					}
					continue
				}
				if isRemoteRecoveryRuntime(ri.RuntimeName) {
					m.discardRemoteRecoveryInstance(ri)
					progress.advance(ctx, ri.SessionID)
					continue
				}
			}
			if recoveryCtx.Err() != nil {
				// AC-EXECUTORS-SURVIVAL-003.7: the deadline elapsed before this
				// record could be reconstructed -- treat it as not re-tracked
				// and stop it (against context.Background(), matching every
				// other recovery-time stop: an elapsed deadline must not abort
				// a stop already dispatched).
				m.logger.Warn("recovery deadline elapsed before this record could be reconstructed; treating as not re-tracked",
					zap.String("instance_id", ri.InstanceID),
					zap.String("session_id", ri.SessionID))
				if errors.Is(recoveryCtx.Err(), context.DeadlineExceeded) {
					setCandidateOutcome(ri.SessionID, "deadline")
				} else if errors.Is(recoveryCtx.Err(), context.Canceled) {
					setCandidateOutcome(ri.SessionID, "canceled")
				}
				m.dispatchUnreconstructableStop(&stopWG, ri)
				// The deadline cut reconstruction short: the candidate has no
				// conclusive outcome yet, so it must remain incomplete.
				continue
			}
			originalWorkspacePath := getMetadataString(ri.Metadata, MetadataKeyOriginalWorkspacePath)
			if originalWorkspacePath == "" {
				originalWorkspacePath = ri.WorkspacePath
			}
			execution := &AgentExecution{
				ID:        ri.InstanceID,
				TaskID:    ri.TaskID,
				SessionID: ri.SessionID,
				// AC-EXECUTORS-SURVIVAL-002.14: agent profile identity's
				// declared source is the recovery-inventory record's
				// execution-profile column, carried onto ri by
				// buildRecoveredInstances -- never the adopted instance.
				AgentProfileID:        ri.AgentProfileID,
				ExecutorType:          getMetadataString(ri.Metadata, MetadataKeyExecutorType),
				ContainerID:           ri.ContainerID,
				ContainerIP:           ri.ContainerIP,
				WorkspacePath:         ri.WorkspacePath,
				OriginalWorkspacePath: originalWorkspacePath,
				RuntimeName:           ri.RuntimeName,
				McpProfile:            restoreMcpProfileContext(ri.Metadata),
				Status:                v1.AgentStatusRunning,
				StartedAt:             time.Now(),
				metadata:              ri.Metadata,
				agentctl:              ri.Client,
				standaloneInstanceID:  ri.StandaloneInstanceID,
				standalonePort:        ri.StandalonePort,
				promptDoneCh:          make(chan PromptCompletionSignal, 1),
				// AC-EXECUTORS-SURVIVAL-002.14: run identity is re-derived from
				// the runtime environment, which is itself read back from the
				// adopted instance rather than the database (both deliberately
				// memory-only, per design 03's "runtime environment" /
				// "run identity" rows).
				RunID: ri.Env["KANDEV_RUN_ID"],
				// AC-EXECUTORS-SURVIVAL-002.14: workspace source roots are read
				// back from the adopted instance, never pushed -- agentctl owns
				// this allowlist and a rebind may have changed it since launch.
				WorkspaceSourceRoots: ri.WorkspaceSourceRoots,
				// Native collection state comes from the subscribed instance,
				// not the current launch request. Peer support alone does not
				// prove an older retained peer subscribed.
				CopilotNativeSessionEvents: ri.CopilotNativeSessionEvents,
			}
			// AC-EXECUTORS-SURVIVAL-002.14: provider session identity comes
			// from the adopted instance, which holds the live provider session
			// -- never from a durable/database value, which could be stale
			// relative to what the instance actually resumed.
			execution.setACPSessionID(ri.ProviderSessionID)
			execution.restoreIdleActivity(ri.Metadata)
			// AC-EXECUTORS-SURVIVAL-002.14's declared source for task
			// identity is the recovery-inventory record alone, never the
			// adopted instance (buildRecoveredInstances no longer falls
			// back to the instance's self-reported task ID). An empty
			// value here means the record itself is authoritatively
			// missing it: refuse to re-track, per AC-EXECUTORS-SURVIVAL-002.4,
			// rather than trusting the instance's own claim about which
			// task it belongs to.
			if execution.TaskID == "" {
				m.logger.Error("refusing to re-track recovered execution: task identity was not present in the recovery-inventory record",
					zap.String("instance_id", execution.ID),
					zap.String("session_id", execution.SessionID))
				setCandidateOutcome(ri.SessionID, "task_identity")
				m.dispatchUnreconstructableStop(&stopWG, ri)
				progress.resolveAfterStop(ri.SessionID)
				continue
			}
			// A recovered instance is resuming a live provider session (its
			// native conversation ID comes straight from the adopted instance), so
			// ACP session setup is already complete -- unlike a fresh launch,
			// there is no InitializeAndPrompt call on this path to mark it.
			// Leaving this false blocks SetSessionMode/SetSessionModel/
			// SetSessionConfigOption ("ACP session is not ready") on every
			// re-tracked execution until its next full relaunch.
			execution.setSessionInitialized(true)
			execution.setRuntimeEnvironment(ri.Env)
			if err := m.hydrateRecoveredTaskEnvironmentID(recoveryCtx, execution); err != nil {
				m.logger.Error("refusing to re-track recovered execution: task environment identity could not be reconstructed",
					zap.String("instance_id", execution.ID),
					zap.String("session_id", execution.SessionID),
					zap.Error(err))
				setCandidateOutcome(ri.SessionID, "environment")
				m.dispatchUnreconstructableStop(&stopWG, ri)
				if errors.Is(err, errRecoveredTaskEnvironmentAbsent) {
					progress.resolveAfterStop(ri.SessionID)
				}
				continue
			}
			// AC-EXECUTORS-SURVIVAL-002.14: Office profile identity is a new key
			// in the same persisted metadata this record already carries, not a
			// new source -- an empty value here is a legitimate non-Office
			// launch, not a missing reconstruction.
			execution.OfficeAgentProfileID = getMetadataString(ri.Metadata, MetadataKeyOfficeAgentProfileID)
			// AC-EXECUTORS-SURVIVAL-002.14: agent identity, agent and
			// continuation commands and their arguments, and the history
			// setting are re-derived from the restored agent profile and the
			// agent-type registry, never read from the instance. When the
			// re-derivation cannot answer (AC-EXECUTORS-SURVIVAL-002.4: the
			// declared source answered and the value is not present -- an
			// unresolvable profile or an agent type no longer in the
			// registry), this instance is authoritatively missing a required
			// value: refuse to re-track it and leave it to the stop path
			// AC-EXECUTORS-SURVIVAL-002.6 defines, rather than tracking a
			// session the backend cannot safely operate.
			if err := m.reDeriveRecoveredAgentIdentity(recoveryCtx, execution); err != nil {
				m.logger.Error("refusing to re-track recovered execution: agent identity could not be reconstructed",
					zap.String("instance_id", execution.ID),
					zap.String("session_id", execution.SessionID),
					zap.String("agent_profile_id", execution.AgentProfileID),
					zap.Error(err))
				setCandidateOutcome(ri.SessionID, "agent_identity")
				m.dispatchUnreconstructableStop(&stopWG, ri)
				if errors.Is(err, errRecoveredAgentIdentityAbsent) {
					progress.resolveAfterStop(ri.SessionID)
				}
				continue
			}
			// Durable adoption must establish the authenticated owner, SQL
			// generation, exact projected cursor, and quiet prompt submission
			// before any stream or prompt admission can observe this execution.
			// A failed evidence read uses the same guarded stop path as every
			// other unreconstructable recovery outcome.
			if err := m.restoreBuiltinExecution(recoveryCtx, execution); err != nil {
				m.logger.Error("refusing to re-track recovered execution: built-in MCP binding could not be verified",
					zap.String("instance_id", execution.ID), zap.String("session_id", execution.SessionID), zap.Error(err))
				setCandidateOutcome(ri.SessionID, "builtin_mcp")
				m.dispatchUnreconstructableStop(&stopWG, ri)
				// Only the outer recovery error confirms a persisted refusal.
				if _, blocked := err.(*BuiltinMCPRecoveryError); blocked {
					progress.resolveAfterStop(ri.SessionID)
				}
				continue
			}
			if err := m.restoreRecoveredDelivery(recoveryCtx, execution, ri); err != nil {
				m.logger.Error("refusing to re-track recovered execution: durable delivery identity could not be reconstructed",
					zap.String("instance_id", execution.ID),
					zap.String("session_id", execution.SessionID),
					zap.Error(err))
				setCandidateOutcome(ri.SessionID, "turn_status")
				m.dispatchUnreconstructableStop(&stopWG, ri)
				if recoveredDeliveryFailureIsConclusive(err) {
					progress.resolveAfterStop(ri.SessionID)
				}
				continue
			}
			if err := m.restoreRecoveredSessionSettingsSource(recoveryCtx, execution); err != nil {
				m.logger.Error("refusing to re-track recovered execution: settings source could not be reserved",
					zap.String("instance_id", execution.ID),
					zap.String("session_id", execution.SessionID),
					zap.Error(err))
				setCandidateOutcome(ri.SessionID, "settings_source")
				m.dispatchUnreconstructableStop(&stopWG, ri)
				continue
			}
			var turnOutcome *agentctl.TurnOutcome
			turnOutcomeResult := recoveredTurnOutcomeNone
			durableExecutionAdded := false
			if execution.DeliveryMode == DurableDeliveryV1 {
				// Add the recovered execution before replay so terminal events can
				// claim the reconstructed prompt generation through the normal
				// lifecycle store. The durable branch publishes a running state
				// before replay so a replayed terminal can safely publish Ready.
				if err := m.executionStore.Add(execution); err != nil {
					m.logger.Error("skipping durable recovered execution before replay",
						zap.String("execution_id", execution.ID),
						zap.String("session_id", execution.SessionID),
						zap.Error(err))
					setCandidateOutcome(ri.SessionID, "duplicate")
					m.dispatchUnreconstructableStop(&stopWG, ri)
					progress.resolveAfterStop(ri.SessionID)
					continue
				}
				durableExecutionAdded = true
				m.ensureWakeupHoldLoaded(execution)
				m.setRuntimeInterest(execution.SessionID, true)
				if durableRecoveryHasPendingWork(execution) {
					m.publishRecoveredExecutionRunning(recoveryCtx, execution)
				}
				if err := m.streamManager.ReplayRecoveredDelivery(recoveryCtx, execution); err != nil {
					m.logger.Error("refusing to re-track recovered execution: durable delivery replay could not be reconciled",
						zap.String("instance_id", execution.ID),
						zap.String("session_id", execution.SessionID),
						zap.Error(err))
					m.releaseStartupModelNotices(execution)
					m.executionStore.Remove(execution.ID)
					m.setRuntimeInterest(execution.SessionID, false)
					m.dispatchUnreconstructableStop(&stopWG, ri)
					continue
				}
			} else {
				// AC-EXECUTORS-SURVIVAL-004.2/004.5: retrieve this instance's
				// retained turn status before this session's state is published.
				// A read failure (retries exhausted) must not publish the session
				// as running -- it is authoritatively unknown, not running -- so
				// it takes the same not-re-tracked stop path as an
				// unreconstructable agent identity above.
				turnOutcome, turnOutcomeResult = m.retrieveRecoveredTurnOutcome(recoveryCtx, ri)
				if turnOutcomeResult == recoveredTurnOutcomeReadFailed {
					m.logger.Error("refusing to re-track recovered execution: turn status could not be retrieved",
						zap.String("instance_id", execution.ID),
						zap.String("session_id", execution.SessionID))
					setCandidateOutcome(ri.SessionID, "turn_status")
					m.dispatchUnreconstructableStop(&stopWG, ri)
					continue
				}
			}
			// Create trace span for the recovered session
			_, recoverySpan := tracing.TraceSessionRecovered(
				context.Background(), execution.TaskID, execution.SessionID, execution.ID,
			)
			execution.SetSessionSpan(recoverySpan)
			if ri.Client != nil {
				ri.Client.SetTraceContext(execution.SessionTraceContext())
			}

			// Create short-lived init span so recovery-phase operations are visible
			_, initSpan := tracing.TraceSessionInit(
				execution.SessionTraceContext(), execution.TaskID, execution.SessionID, execution.ID,
			)

			if !durableExecutionAdded {
				if err := m.executionStore.Add(execution); err != nil {
					// Should not happen at startup — duplicate sessions in the recovery
					// list signal a DB consistency issue, not a normal race. Log loudly
					// and skip; the first one to land wins.
					m.logger.Error("skipping duplicate execution during recovery",
						zap.String("execution_id", execution.ID),
						zap.String("session_id", execution.SessionID),
						zap.Error(err))
					setCandidateOutcome(ri.SessionID, "duplicate")
					if ri.Client != nil {
						ri.Client.Close()
					}
					execution.EndSessionSpan()
					initSpan.End()
					progress.advance(ctx, execution.SessionID)
					continue
				}
				m.ensureWakeupHoldLoaded(execution)
			}
			recordOutcomes[ri.SessionID] = recoveryOutcomeRetracked
			m.setRuntimeInterest(execution.SessionID, true)
			// AC-EXECUTORS-SURVIVAL-003.1: this execution is durably in the
			// store as of the Add above, so its session is re-tracked from
			// this point on regardless of which branch below applies the
			// retained turn outcome or publishes running.
			m.markSessionRetracked(execution.SessionID)

			// Reconcile the persistence row to match the recovered in-memory ID.
			// If executors_running.agent_execution_id had drifted (e.g. from a
			// prior bug or manual edit), the recovered runtime instance is the
			// truth — overwrite the row to match. No-op if already in sync.
			m.persistExecutorRunning(recoveryCtx, execution)

			// Re-seed the base-branch map before reconnecting. A surviving
			// agentctl instance never passes through waitForAgentctlReady, so
			// without this its trackers keep whatever map they had — or none,
			// if it was created by a path that could not supply one — and
			// their diff stats stay pinned to an integration-branch fallback.
			if client, releaseClient := execution.AcquireAgentCtlClient(); client != nil {
				m.pushTaskBaseBranches(recoveryCtx, execution.TaskID, execution.ID, client)
				m.pushTaskComparisonTargets(recoveryCtx, execution.TaskID, execution.ID, client)
				releaseClient()
			}

			// AC-EXECUTORS-SURVIVAL-004.2: apply the retained outcome, or
			// publish running when nothing was retained, before streams
			// reconnect below -- reconnecting is what would eventually
			// deliver the same terminal event live (AC-EXECUTORS-SURVIVAL-
			// 004.3/004.4), so this ordering makes the recovery-time
			// application the one that wins in the common case.
			switch {
			case execution.DeliveryMode == DurableDeliveryV1:
				// The durable branch published running before its bounded replay.
				// Replay callbacks have already applied any terminal outcome.
				if !durableRecoveryHasPendingWork(execution) && execution.Status != v1.AgentStatusReady {
					m.publishRecoveredExecutionReady(recoveryCtx, execution)
				}
			case turnOutcomeResult == recoveredTurnOutcomeApplied:
				m.applyRecoveredTurnOutcome(recoveryCtx, execution, ri, turnOutcome)
			default:
				m.publishRecoveredExecutionRunning(recoveryCtx, execution)
			}

			// AC-EXECUTORS-SURVIVAL-003.7/002.8: release this session's guard
			// now that its outcome has actually been published, rather than
			// waiting for every session in this pass to finish (design 02
			// step 7's "releasing each session's guard as its outcome is
			// published"). ReleaseAllExceptRetained below still covers any
			// session a later layer marked retained-unstoppable or
			// stop-in-flight, and any session this loop never reached.
			m.recoveryGuard.Release(execution.SessionID)

			// Reconnect to workspace streams (shell, git, file changes) in background
			// This is needed so shell.input, git status, etc. work after backend restart
			go m.streamManager.ReconnectAll(execution)

			initSpan.End()
			progress.advance(ctx, execution.SessionID)
		}
		m.logger.Info("recovered executions", zap.Int("count", len(recovered)))
	}
	for _, record := range records {
		if record == nil {
			continue
		}
		outcome := detailedOutcomes[record.SessionID]
		if !remoteRecoveryOutcomeProvesAbsence(record.Runtime, outcome) ||
			!remoteRecoveryOutcomeProvesStopped(record.Runtime, outcome) {
			continue
		}
		if _, returned := recoveredSessions[record.SessionID]; returned || ctx.Err() != nil {
			continue
		}
		pending := m.pendingRemoteRecoveryForSession(record.SessionID)
		if !m.beginRemoteRecovery(pending) {
			continue
		}
		absenceCtx, cancelAbsence := m.remoteAttemptContext(ctx)
		settled, err := m.settleRemoteRecoveryAbsence(absenceCtx, pending, record, true, outcome)
		if err != nil {
			m.logger.Debug("confirmed remote absence remains guarded until settlement succeeds",
				zap.String("session_id", record.SessionID), zap.Error(err))
		} else if settled {
			progress.advance(ctx, record.SessionID)
		}
		cancelAbsence()
		m.finishRemoteRecoveryAttempt(pending)
	}
	// A standalone backend's own successful enumeration proves no matching
	// instance for its omitted candidates. Remote backends settle that proof
	// through the guarded disposition above; without a detailed backend the
	// omission stays unknown and the candidate remains incomplete.
	for _, record := range records {
		if record == nil || detailedOutcomes[record.SessionID] != RecoveryOutcomeNoMatchingInstance ||
			remoteRecoveryNoMatchProvesStopped(record.Runtime) || ctx.Err() != nil {
			continue
		}
		if _, returned := recoveredSessions[record.SessionID]; returned {
			continue
		}
		progress.advance(ctx, record.SessionID)
	}
	cancelRecovery()

	// AC-EXECUTORS-SURVIVAL-002.11: every dispatchUnreconstructableStop call
	// above ran on its own goroutine so one record's bounded-retry stop
	// latency never starves another record's reconstruction of this pass's
	// shared deadline budget. Wait for all of them to resolve (each one
	// settles its own session's guard via RetainAsUnstoppable or Release
	// before returning) so Start remains synchronous overall and
	// ReleaseAllExceptRetained below never races a still-resolving stop.
	stopWG.Wait()
	if resolved := progress.settleStops(); resolved > 0 {
		startup.Advance(ctx, startup.StepSessionsRecovery, int64(resolved))
	}
	startup.EndStep(ctx, startup.StepSessionsRecovery)

	for _, rec := range records {
		if rec == nil {
			continue
		}
		switch recordOutcomes[rec.SessionID] {
		case recoveryOutcomeRetracked:
			recoveryOutcome.retrackedCount++
		case string(RecoveryOutcomeNoMatchingInstance):
			recoveryOutcome.notRetrackedNoMatchingInstance++
		case string(RecoveryOutcomeRecordedResourceAbsent):
			recoveryOutcome.notRetrackedResourceAbsent++
		case string(RecoveryOutcomeEnumerationFailed):
			recoveryOutcome.notRetrackedEnumerationFailed++
		case "deadline":
			recoveryOutcome.notRetrackedDeadline++
		case "canceled":
			recoveryOutcome.notRetrackedCanceled++
		case "task_identity":
			recoveryOutcome.notRetrackedTaskID++
		case "environment":
			recoveryOutcome.notRetrackedEnvironment++
		case "agent_identity":
			recoveryOutcome.notRetrackedAgent++
		case "turn_status":
			recoveryOutcome.notRetrackedTurnStatus++
		case "duplicate":
			recoveryOutcome.notRetrackedDuplicate++
		case string(RecoveryOutcomeAgentStopped):
			recoveryOutcome.notRetrackedAgentStopped++
		}
	}

	// Recovery is synchronous above: by this point every guarded session's
	// outcome (re-tracked or not) is already decided, so every guard still
	// held for this pass is released now. Most were already released
	// individually inside the loop as each session's outcome was published;
	// this covers a session whose record was skipped by the deadline check,
	// a duplicate-execution anomaly, or anything a later layer marks
	// retained-unstoppable or stop-in-flight (AC-EXECUTORS-SURVIVAL-002.16,
	// AC-EXECUTORS-SURVIVAL-003.7), which ReleaseAllExceptRetained leaves held.
	m.recoveryGuard.ReleaseAllExceptRetained()
	m.logger.Info("startup session recovery summary", recoveryOutcome.logFields()...)

	// AC-EXECUTORS-SURVIVAL-003.6: this pass's recovery work (adoption,
	// enumeration, and every recovered instance's reconstruction above) is
	// synchronous and now complete, so a caller outside a reconciliation
	// pass may safely enumerate live standalone instances from this point on.
	m.recoveryComplete.Store(true)

	// Start remote status polling loop for runtimes exposing remote status.
	remoteStatusCtx, cancelRemoteStatus := context.WithCancel(ctx)
	stopRemoteStatus := func() bool { return false }
	if m.stopContext != nil {
		stopRemoteStatus = context.AfterFunc(m.stopContext, cancelRemoteStatus)
	}
	startup.AfterReady(ctx, func() {
		m.wg.Add(1)
		go func() {
			defer cancelRemoteStatus()
			defer stopRemoteStatus()
			if deferRemote {
				m.pollRemoteStatuses(remoteStatusCtx)
			}
			m.remoteStatusLoop(remoteStatusCtx)
		}()
		m.logger.Info("remote status loop started")
		m.wg.Add(1)
		go m.dispatchedPromptStallLoop(m.stopContext)
	})
	// Set up callbacks for passthrough mode (using standalone runtime)
	if standaloneRT, err := m.executorRegistry.GetBackend(executor.NameStandalone); err == nil {
		if interactiveRunner := standaloneRT.GetInteractiveRunner(); interactiveRunner != nil {
			// Turn complete callback
			interactiveRunner.SetTurnCompleteCallback(func(sessionID, processID string) {
				m.handlePassthroughTurnComplete(sessionID, processID)
			})

			// Output callback for standalone passthrough (no WorkspaceTracker)
			interactiveRunner.SetOutputCallback(func(output *agentctltypes.ProcessOutput) {
				m.handlePassthroughOutput(output)
			})

			// Status callback for standalone passthrough (no WorkspaceTracker)
			interactiveRunner.SetStatusCallback(func(status *agentctltypes.ProcessStatusUpdate) {
				m.handlePassthroughStatus(status)
			})

			m.logger.Info("passthrough callbacks configured")
		}
	}

	return nil
}

// hydrateRecoveredTaskEnvironmentID fills in a recovered execution's
// task-environment identity (AC-EXECUTORS-SURVIVAL-002.14): the declared
// source is the durable store, via the session's own task-environment
// reference, not the adopted instance -- ExecutorInstance carries no such
// field at all. Task-environment identity is one of AC-EXECUTORS-SURVIVAL-002.3's
// required reconstructed values, so unlike an earlier version of this method
// (which logged and ignored both failure shapes below), neither is silently
// swallowed: a lookup failure is reported to the caller as an
// AC-EXECUTORS-SURVIVAL-002.13 failed read, and a durable store that answers
// successfully with no value at all is the AC-EXECUTORS-SURVIVAL-002.4
// authoritatively-absent case. A nil provider is a capability this
// deployment never wired at all -- every production backend wires one via
// SetWorkspaceInfoProvider, only bare-bones test doubles don't -- so it is
// treated like any other absent optional recovery capability: skip, not
// refuse.
func (m *Manager) hydrateRecoveredTaskEnvironmentID(ctx context.Context, execution *AgentExecution) error {
	if m.workspaceInfoProvider == nil {
		return nil
	}
	info, err := m.workspaceInfoProvider.GetWorkspaceInfoForSession(ctx, execution.TaskID, execution.SessionID)
	if err != nil {
		return fmt.Errorf("task environment identity read failed: %w", err)
	}
	if info == nil || info.TaskEnvironmentID == "" {
		return errRecoveredTaskEnvironmentAbsent
	}
	execution.TaskEnvironmentID = info.TaskEnvironmentID
	execution.recoveredWorkspaceID = info.WorkspaceID
	if info.NativeWorkspaceSelected {
		execution.WorkspacePath = info.WorkspacePath
		if execution.OriginalWorkspacePath == "" {
			execution.OriginalWorkspacePath = info.WorkspacePath
		}
	} else {
		m.restoreMissingWorkspacePath(ctx, execution, info)
	}
	return nil
}

// restoreMissingWorkspacePath covers sessions without a git worktree: their
// inventory record has no worktree path, only the durable environment does.
func (m *Manager) restoreMissingWorkspacePath(ctx context.Context, execution *AgentExecution, info *WorkspaceInfo) {
	if execution.WorkspacePath != "" {
		return
	}
	if info.DetachedLocalWorkspacePath != "" {
		execution.WorkspacePath = info.DetachedLocalWorkspacePath
	} else {
		m.resolveWorkspaceInfoPath(ctx, info)
		if info.WorkspacePath != "" {
			execution.WorkspacePath = info.WorkspacePath
		} else if execution.OriginalWorkspacePath != "" {
			execution.WorkspacePath = execution.OriginalWorkspacePath
		}
	}
	if execution.OriginalWorkspacePath == "" {
		execution.OriginalWorkspacePath = execution.WorkspacePath
	}
}

// reDeriveRecoveredAgentIdentity derives child commands from the authorized
// profile and registry. A retained wrapper comes from protected process state.
func (m *Manager) reDeriveRecoveredAgentIdentity(ctx context.Context, execution *AgentExecution) error {
	agentConfig, err := m.getAgentConfigForExecution(execution)
	if err != nil {
		return fmt.Errorf("agent identity: %w", err)
	}
	execution.AgentID = agentConfig.ID()
	if rt := agentConfig.Runtime(); rt != nil {
		execution.historyEnabled = rt.SessionConfig.HistoryContextInjection ||
			rt.SessionConfig.NewSessionOnWorkspaceRebind
	}
	commands, err := m.buildFreshAgentCommand(ctx, execution, agentConfig)
	if err != nil {
		return fmt.Errorf("agent and continuation commands: %w", err)
	}
	execution.AgentCommand = commands.initial
	execution.ContinueCommand = commands.continue_
	execution.AgentArgs = commands.args
	execution.ContinueArgs = commands.continueArgs
	execution.OpenCodeRuntime = commands.openCodeRuntime
	execution.LaunchWrapper, err = recoveredLaunchWrapper(ctx, execution, commands.wrapper)
	if err != nil {
		return err
	}
	return nil
}

// recoveryStopper is the optional capability satisfied by *StandaloneExecutor
// that stops a recovered instance within the bounded per-attempt timeout and
// retry count AC-EXECUTORS-SURVIVAL-002.15 requires for every recovery-time
// stop -- the same budget stopWithRetry already applies to the
// AC-EXECUTORS-SURVIVAL-002.6/002.10 loser/orphan stop paths in
// StandaloneExecutor.RecoverInstances. A backend that doesn't implement it
// falls back to a single StopInstance call: AC-EXECUTORS-SURVIVAL-002.15's
// retry contract covers the WORKTREE and LOCAL executor types only, both
// standalone-runtime.
type recoveryStopper interface {
	stopWithRetry(ctx context.Context, instanceID string) error
}

// dispatchUnreconstructableStop starts stopUnreconstructableRecoveredInstance
// on its own goroutine and registers it on wg, so one record's bounded-retry
// stop latency cannot block the caller's loop from reconstructing every
// other record within the same AC-EXECUTORS-SURVIVAL-003.7 shared deadline
// (AC-EXECUTORS-SURVIVAL-002.11: "no such instance's outcome shall depend on
// another's"). MarkStopInFlight runs synchronously first, before the loop
// can reach ReleaseAllExceptRetained, so this session's guard survives the
// bulk release until stopUnreconstructableRecoveredInstance resolves it
// (Release on success, RetainAsUnstoppable on failure).
func (m *Manager) dispatchUnreconstructableStop(wg *sync.WaitGroup, ri *ExecutorInstance) {
	m.recoveryGuard.MarkStopInFlight(ri.SessionID)
	wg.Add(1)
	go func() {
		defer wg.Done()
		m.stopUnreconstructableRecoveredInstance(context.Background(), ri)
	}()
}

// stopUnreconstructableRecoveredInstance implements the
// AC-EXECUTORS-SURVIVAL-002.4 refusal path's "leave the instance to the stop
// path defined by AC-EXECUTORS-SURVIVAL-002.6" for an instance whose agent
// identity could not be re-derived: it was never added to the execution
// store, so RemoveExecution's teardown does not apply -- stop the live
// instance directly through its owning runtime backend. Run against
// context.Background(), matching every sibling AC-002.6/002.10 recovery stop
// (executor_standalone.go's dispatchRecoveryStops): an elapsed recovery
// deadline (AC-EXECUTORS-SURVIVAL-003.7) must not abort a stop already in
// flight. Every return path resolves this session's recovery guard
// (AC-EXECUTORS-SURVIVAL-002.16): a live instance this call could not stop
// (no backend for its runtime, or the stop itself failed) retains the guard
// for the rest of this backend's lifetime rather than letting it fall
// through to a bulk release that would let a fresh launch race the still-live
// instance; the instance is left to the existing stale-execution repair path
// like any other recovery-time stop failure that isn't part of the joint
// winner/loser accounting.
func (m *Manager) stopUnreconstructableRecoveredInstance(ctx context.Context, ri *ExecutorInstance) {
	backend, err := m.executorRegistry.GetBackend(ri.RuntimeName)
	if err != nil {
		m.logger.Warn("cannot stop unreconstructable recovered instance: no backend for its runtime",
			zap.String("instance_id", ri.InstanceID),
			zap.String("session_id", ri.SessionID),
			zap.String("runtime", string(ri.RuntimeName)),
			zap.Error(err))
		m.recoveryGuard.RetainAsUnstoppable(ri.SessionID)
		return
	}
	if stopper, ok := backend.(recoveryStopper); ok {
		if err := stopper.stopWithRetry(context.Background(), ri.StandaloneInstanceID); err != nil {
			m.logger.Warn("failed to stop unreconstructable recovered instance after exhausting retries",
				zap.String("instance_id", ri.InstanceID),
				zap.String("session_id", ri.SessionID),
				zap.Error(err))
			m.recoveryGuard.RetainAsUnstoppable(ri.SessionID)
			return
		}
		m.recoveryGuard.Release(ri.SessionID)
		return
	}
	if err := m.stopWorkspaceRuntime(ctx, backend, ri, true); err != nil {
		m.logger.Warn("failed to stop unreconstructable recovered instance",
			zap.String("instance_id", ri.InstanceID),
			zap.String("session_id", ri.SessionID),
			zap.Error(err))
		m.recoveryGuard.RetainAsUnstoppable(ri.SessionID)
		return
	}
	m.recoveryGuard.Release(ri.SessionID)
}

// defaultRecoveryDeadline is the AC-EXECUTORS-SURVIVAL-003.7 fallback used
// when no recovery deadline was configured (recoveryDeadline left zero).
const defaultRecoveryDeadline = 30 * time.Second

// recoveryDeadlineDeadline resolves the wall-clock instant this startup
// pass's recovery work must stop admitting new work by, per
// AC-EXECUTORS-SURVIVAL-003.7.
func (m *Manager) recoveryDeadlineDeadline() time.Time {
	start := m.recoveryDeadlineStart
	if start.IsZero() {
		start = time.Now()
	}
	period := m.recoveryDeadline
	if period <= 0 {
		period = defaultRecoveryDeadline
	}
	return start.Add(period)
}

// sessionIDsFromExecutorRunning extracts the distinct, non-empty session
// identities named by a set of recovery-inventory records.
func sessionIDsFromExecutorRunning(records []*models.ExecutorRunning) []string {
	sessionIDs := make([]string, 0, len(records))
	for _, rec := range records {
		if rec != nil && rec.SessionID != "" {
			sessionIDs = append(sessionIDs, rec.SessionID)
		}
	}
	return sessionIDs
}

// GetRecoveredExecutions returns a snapshot of all currently tracked executions
// This can be used by the orchestrator to sync with the database
func (m *Manager) GetRecoveredExecutions() []RecoveredExecution {
	executions := m.executionStore.List()
	result := make([]RecoveredExecution, 0, len(executions))
	for _, exec := range executions {
		result = append(result, RecoveredExecution{
			ExecutionID:        exec.ID,
			TaskID:             exec.TaskID,
			SessionID:          exec.SessionID,
			ContainerID:        exec.ContainerID,
			AgentProfileID:     exec.officeProfileID(),
			ExecutionProfileID: exec.AgentProfileID,
		})
	}
	return result
}

// IsShuttingDown reports whether graceful shutdown has begun. Set by
// StopAllAgents before it starts tearing down executions so concurrent
// handlers (e.g. passthrough exit auto-restart, agentctl HTTP calls) can
// skip or downgrade work that would otherwise race the teardown.
func (m *Manager) IsShuttingDown() bool {
	return m.shuttingDown.Load()
}

// managerStopped reports whether this manager's stop channel is closed. A
// direct Stop closes it without setting the graceful-shutdown flag.
func (m *Manager) managerStopped() bool {
	select {
	case <-m.stopCh:
		return true
	default:
		return false
	}
}

// closeStopCh closes the manager shutdown channel at most once.
func (m *Manager) closeStopCh() {
	m.turnChangeRetryMu.Lock()
	defer m.turnChangeRetryMu.Unlock()
	m.stopOnce.Do(func() {
		close(m.stopCh)
		if m.cancelStop != nil {
			m.cancelStop()
		}
	})
}

// Stop stops the lifecycle manager and releases resources held by executors.
func (m *Manager) Stop() error {
	m.logger.Info("stopping lifecycle manager")

	m.closeStopCh()
	m.runtimeAvailabilityMu.Lock()
	runtimeAvailabilitySubscription := m.runtimeAvailabilitySubscription
	m.runtimeAvailabilitySubscription = nil
	m.runtimeAvailabilityMu.Unlock()
	if runtimeAvailabilitySubscription != nil {
		if err := runtimeAvailabilitySubscription.Unsubscribe(); err != nil {
			m.logger.Warn("failed to unsubscribe from local runtime availability", zap.Error(err))
		}
	}
	if m.streamManager != nil {
		m.streamManager.Wait()
	}
	m.wg.Wait()

	// Close executor backends that hold resources (e.g., Docker SDK client).
	if m.executorRegistry != nil {
		m.executorRegistry.CloseAll()
	}

	return nil
}

// StopReasonBackendShutdown identifies the graceful backend-shutdown path.
// Executors may preserve resumable remote state for this reason only; user
// stops and rollback cleanup deliberately retain their destructive semantics.
const StopReasonBackendShutdown = "backend shutdown"

// StopAllAgents attempts a graceful shutdown of all active agents concurrently.
func (m *Manager) StopAllAgents(ctx context.Context) error {
	m.shuttingDown.Store(true)

	executions := m.executionStore.List()
	if len(executions) == 0 {
		return nil
	}

	var wg sync.WaitGroup
	errCh := make(chan error, len(executions))

	for _, exec := range executions {
		wg.Add(1)
		go func(e *AgentExecution) {
			defer wg.Done()
			if err := m.StopAgentWithReason(ctx, e.ID, StopReasonBackendShutdown, false); err != nil {
				errCh <- err
				m.logger.Warn("failed to stop agent during shutdown",
					zap.String("execution_id", e.ID),
					zap.Error(err))
			}
		}(exec)
	}

	wg.Wait()
	close(errCh)

	var errs []error
	for err := range errCh {
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

const stopReasonStaleExecutionCleanup = "stale execution cleanup"
const stopReasonTerminalRuntimeReclaim = "terminal runtime reclaim"
const dockerContainerAbsenceProbeTimeout = 5 * time.Second

// CleanupStaleExecutionBySessionID cleans up a stale execution: stops the runtime
// instance, closes the client connection, and removes it from tracking.
//
// A "stale" execution is one where the agent process has stopped externally (crashed, killed,
// or terminated outside of our control) but the execution is still tracked in memory.
//
// When to use this:
//   - After detecting the agentctl HTTP server is unreachable
//   - When the agent container no longer exists (Docker runtime)
//   - After server restart when recovering persisted state
//   - When IsAgentRunningForSession returns false but execution exists
//
// This method performs cleanup:
//  1. Stops the runtime instance (workspace tracker, shell, etc.) via the executor backend
//  2. Closes the agentctl HTTP client connection
//  3. Removes the execution from the in-memory tracking store
//
// What this does NOT do:
//   - Clean up worktrees or containers (caller's responsibility)
//   - Update database session state (caller's responsibility)
//
// Safe to call even if the process is already stopped — StopInstance is idempotent.
//
// Returns nil if no execution exists for the session (idempotent).
func (m *Manager) CleanupStaleExecutionBySessionID(ctx context.Context, sessionID string) error {
	execution, exists := m.executionStore.GetBySessionID(sessionID)
	if !exists {
		return nil // No execution to clean up
	}
	return m.cleanupStaleExecution(ctx, execution)
}

// WithTerminalResumeCleanup authorizes reconciliation of an ambiguous stop
// only on the stale workspace path of a terminal Resume.
func WithTerminalResumeCleanup(ctx context.Context) context.Context {
	return context.WithValue(ctx, terminalResumeCleanupKey{}, true)
}

type terminalResumeCleanupKey struct{}

// CleanupStaleExecutionBySessionIDIfCurrent cleans up only the execution that
// the caller observed. The operation shares the session-keyed singleflight
// used by launch paths, so a successor launch either wins before cleanup or
// runs after the stale execution has been removed. The persisted timestamp
// check closes the remaining same-ID workspace-promotion window.
func (m *Manager) CleanupStaleExecutionBySessionIDIfCurrent(
	ctx context.Context,
	sessionID, expectedExecutionID string,
	expectedUpdatedAt time.Time,
) error {
	_, err := m.CleanupStaleExecutionBySessionIDIfCurrentResult(
		ctx, sessionID, expectedExecutionID, expectedUpdatedAt,
	)
	return err
}

// CleanupStaleExecutionBySessionIDIfCurrentResult reports whether this exact
// stale execution was actually cleaned up. An untracked or rotated execution,
// a changed persisted row, or an active remote-recovery owner returns false
// without releasing anything.
func (m *Manager) CleanupStaleExecutionBySessionIDIfCurrentResult(
	ctx context.Context,
	sessionID, expectedExecutionID string,
	expectedUpdatedAt time.Time,
) (bool, error) {
	if sessionID == "" || expectedExecutionID == "" {
		return false, nil
	}
	value, err := m.doSerializedExecution(ctx, sessionID, func(sharedCtx context.Context) (interface{}, error) {
		if m.HasPendingRemoteRecovery(sessionID, expectedExecutionID) {
			return false, nil
		}
		execution, exists := m.executionStore.GetBySessionID(sessionID)
		if !exists || execution == nil || execution.ID != expectedExecutionID {
			return false, nil
		}
		if reader, ok := m.runningWriter.(executorRunningReader); ok && !expectedUpdatedAt.IsZero() {
			current, readErr := reader.GetExecutorRunningBySessionID(sharedCtx, sessionID)
			if readErr != nil || current == nil || current.AgentExecutionID != expectedExecutionID ||
				!current.UpdatedAt.Equal(expectedUpdatedAt) {
				return false, nil
			}
		}
		if err := m.cleanupStaleExecution(sharedCtx, execution); err != nil {
			return false, err
		}
		return true, nil
	})
	if err != nil {
		return false, err
	}
	cleaned, _ := value.(bool)
	return cleaned, nil
}

// CleanupLiveExecutionIfCurrent reports whether the exact tracked standalone
// instance was actually passed through successful lifecycle cleanup.
func (m *Manager) CleanupLiveExecutionIfCurrent(ctx context.Context, sessionID, executionID string, updatedAt time.Time) (bool, error) {
	if sessionID == "" || executionID == "" || updatedAt.IsZero() {
		return false, nil
	}
	reader, canRead := m.runningWriter.(executorRunningReader)
	writer, canRepair := m.runningWriter.(executorRunningCASWriter)
	if !canRead || !canRepair || m.executorRegistry == nil {
		return false, nil
	}
	// Keep the caller's admission fence until any admitted stop finishes.
	value, err := m.doSerializedExecution(context.WithoutCancel(ctx), sessionID, func(sharedCtx context.Context) (interface{}, error) {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		sharedCtx, cancel := context.WithTimeout(sharedCtx, 30*time.Second)
		defer cancel()
		confirmed, cleanupErr := m.cleanupLiveExecutionLocked(sharedCtx, reader, writer, sessionID, executionID, updatedAt)
		return confirmed, cleanupErr
	})
	if err != nil {
		return false, err
	}
	confirmed, ok := value.(bool)
	return ok && confirmed, nil
}

// ConfirmTerminalRuntimeUnavailable uses the authenticated control plane to
// confirm that this exact standalone owner is stopping, stopped, or absent.
// Callers use it only for terminal sessions when the per-instance data plane
// is no longer available.
func (m *Manager) ConfirmTerminalRuntimeUnavailable(ctx context.Context, expected *models.ExecutorRunning) bool {
	execution, ok := m.terminalExecutionForUnavailableConfirmation(ctx, expected)
	if !ok {
		return false
	}
	unavailable, err := m.confirmStandaloneInstanceUnavailable(ctx, execution)
	return err == nil && unavailable && ctx.Err() == nil
}

func (m *Manager) terminalExecutionForUnavailableConfirmation(ctx context.Context, expected *models.ExecutorRunning) (*AgentExecution, bool) {
	if !terminalRuntimeRowCanBeConfirmed(ctx, expected) {
		return nil, false
	}
	reader, ok := m.runningWriter.(executorRunningReader)
	if !ok {
		return nil, false
	}
	current, err := reader.GetExecutorRunningBySessionID(ctx, expected.SessionID)
	if err != nil || !sameTerminalRuntimeRow(current, expected) {
		return nil, false
	}
	execution, exists := m.executionStore.GetBySessionID(expected.SessionID)
	if !exists || !m.canReclaimLiveExecution(execution, expected.AgentExecutionID) || !sameTerminalRuntimeOwner(execution, expected) {
		return nil, false
	}
	if m.recoveryGuard != nil && m.recoveryGuard.CheckLaunchAllowed(expected.SessionID) != nil {
		return nil, false
	}
	return execution, true
}

func (m *Manager) confirmStandaloneInstanceUnavailable(ctx context.Context, execution *AgentExecution) (bool, error) {
	lease, control, err := m.acquireStandaloneControlForExecution(ctx, execution)
	if err != nil || lease == nil || control == nil {
		return false, err
	}
	defer lease.Close()
	info, err := control.GetInstanceExact(lease.Context(), execution.standaloneInstanceID)
	if errors.Is(err, agentctl.ErrInstanceNotFound) {
		return lease.CheckCurrent() == nil, nil
	}
	if err != nil {
		return false, err
	}
	if !terminalControlInstanceMatchesExecution(info, execution) {
		return false, nil
	}
	if info.Status != standaloneOwnerStatusStopping && info.Status != standaloneOwnerStatusStopped {
		return false, nil
	}
	return lease.CheckCurrent() == nil, nil
}

func (m *Manager) acquireStandaloneControlForExecution(ctx context.Context, execution *AgentExecution) (*agentctl.RuntimeLease, *agentctl.ControlClient, error) {
	if ctx.Err() != nil || execution == nil || execution.SessionID == "" || execution.TaskID == "" || execution.runtimeEpoch == 0 || execution.standaloneInstanceID == "" {
		return nil, nil, nil
	}
	m.runtimeAvailabilityMu.Lock()
	owner := m.runtimeOwner
	m.runtimeAvailabilityMu.Unlock()
	if owner == nil {
		return nil, nil, nil
	}
	lease, err := owner.Acquire(ctx)
	if err != nil {
		return nil, nil, err
	}
	if lease.Epoch() != execution.runtimeEpoch {
		lease.Close()
		return nil, nil, nil
	}
	control := lease.NewControlClient(m.logger)
	if control == nil {
		lease.Close()
		return nil, nil, nil
	}
	return lease, control, nil
}

func terminalRuntimeRowCanBeConfirmed(ctx context.Context, expected *models.ExecutorRunning) bool {
	return ctx.Err() == nil && expected != nil && expected.SessionID != "" && expected.TaskID != "" &&
		expected.AgentExecutionID != "" && !expected.UpdatedAt.IsZero() && expected.Runtime == agentruntime.RuntimeStandalone
}

func sameTerminalRuntimeRow(current, expected *models.ExecutorRunning) bool {
	return current != nil && current.AgentExecutionID == expected.AgentExecutionID &&
		current.UpdatedAt.Equal(expected.UpdatedAt) && current.Runtime == agentruntime.RuntimeStandalone
}

func sameTerminalRuntimeOwner(execution *AgentExecution, expected *models.ExecutorRunning) bool {
	return execution != nil && execution.TaskID == expected.TaskID && execution.SessionID == expected.SessionID
}

func terminalControlInstanceMatchesExecution(info *agentctl.InstanceInfo, execution *AgentExecution) bool {
	return info != nil && info.ID == execution.standaloneInstanceID &&
		info.SessionID == execution.SessionID && info.TaskID == execution.TaskID
}

func (m *Manager) cleanupLiveExecutionLocked(ctx context.Context, reader executorRunningReader, writer executorRunningCASWriter, sessionID, executionID string, updatedAt time.Time) (bool, error) {
	execution, exists := m.executionStore.GetBySessionID(sessionID)
	if !exists || !m.canReclaimLiveExecution(execution, executionID) {
		return false, nil
	}
	if m.recoveryGuard != nil && m.recoveryGuard.CheckLaunchAllowed(sessionID) != nil {
		return false, nil
	}
	current, err := reader.GetExecutorRunningBySessionID(ctx, sessionID)
	if err != nil || current == nil || current.AgentExecutionID != executionID || !current.UpdatedAt.Equal(updatedAt) {
		return false, err
	}
	// Deleting the standalone instance also stops the workspace processes it
	// hosts (dev servers, scripts and shell commands). Leave the owner live
	// while any of them may still be running; a later reconcile retries.
	if m.liveExecutionHasWorkspaceProcesses(ctx, execution) {
		return false, nil
	}
	repair := func(ctx context.Context) error {
		return writer.RepairExecutorRunningDeadIfCurrent(ctx, sessionID, executionID, updatedAt)
	}
	if err := m.cleanupTrackedExecution(ctx, execution, repair, stopReasonTerminalRuntimeReclaim); err != nil {
		return false, err
	}
	return true, nil
}

func (m *Manager) canReclaimLiveExecution(execution *AgentExecution, executionID string) bool {
	// Passthrough stop is best effort. Keep the owner while a separate
	// interactive process may still be running.
	return execution != nil && execution.ID == executionID && execution.RuntimeName == executor.NameStandalone &&
		execution.standaloneInstanceID != "" && execution.PassthroughProcessID == "" && !m.isRetiredLocalExecution(execution)
}

// liveExecutionHasWorkspaceProcesses reports whether the execution's agentctl
// instance hosts a process that has not reached a terminal status. An
// unavailable client or an unreadable process list counts as active work.
func (m *Manager) liveExecutionHasWorkspaceProcesses(ctx context.Context, execution *AgentExecution) bool {
	client, releaseClient := execution.AcquireAgentCtlClient()
	defer releaseClient()
	if client == nil {
		unavailable, err := m.confirmStandaloneInstanceUnavailable(ctx, execution)
		return err != nil || !unavailable
	}
	processes, err := client.ListProcesses(ctx, "")
	if err != nil {
		unavailable, controlErr := m.confirmStandaloneInstanceUnavailable(ctx, execution)
		if controlErr == nil && unavailable {
			return false
		}
		m.logger.Debug("cannot read workspace processes; keeping live terminal runtime",
			zap.String("session_id", execution.SessionID),
			zap.String("execution_id", execution.ID),
			zap.Error(errors.Join(err, controlErr)))
		return true
	}
	for i := range processes {
		if !isTerminalProcessStatus(processes[i].Status) {
			return true
		}
	}
	return false
}

func (m *Manager) cleanupStaleExecution(ctx context.Context, execution *AgentExecution) error {
	return m.cleanupStaleExecutionWithCheckpoint(ctx, execution, nil)
}

func (m *Manager) cleanupStaleExecutionWithCheckpoint(
	ctx context.Context, execution *AgentExecution, checkpoint func(context.Context) error,
) error {
	return m.cleanupTrackedExecution(ctx, execution, checkpoint, stopReasonStaleExecutionCleanup)
}

func (m *Manager) cleanupTrackedExecution(
	ctx context.Context, execution *AgentExecution, checkpoint func(context.Context) error, reason string,
) error {
	if execution == nil {
		return nil
	}
	execution.remoteInstanceLifecycleMu.Lock()
	defer execution.remoteInstanceLifecycleMu.Unlock()
	sessionID := execution.SessionID
	retired := m.isRetiredLocalExecution(execution)
	if retired && !retiredExecutionProcessTerminated(execution) {
		return fmt.Errorf("stale runtime owner termination is unproven: %w", agentctl.ErrRuntimeStopUnconfirmed)
	}

	m.logger.Info("cleaning up stale agent execution",
		zap.String("session_id", sessionID),
		zap.String("execution_id", execution.ID))

	// Release remote project-file claims before stopping the helper, which may
	// make its endpoint unavailable.
	client, releaseClient := execution.AcquireAgentCtlClient()
	cleanupErr := m.cleanupProjectMCPFiles(ctx, execution, client)
	releaseClient()
	containerAbsent := false
	if cleanupErr != nil {
		// A disconnected helper alone does not establish container loss. Only a
		// stale Local Docker execution whose exact container the configured
		// daemon reports absent may continue without the provider stop.
		if reason != stopReasonStaleExecutionCleanup || !m.dockerContainerConfirmedAbsent(ctx, execution) {
			return fmt.Errorf("release stale project MCP files %s: %w", execution.ID, cleanupErr)
		}
		containerAbsent = true
	}

	// Stop the runtime instance (workspace tracker, shell, etc.) to prevent leaked
	// goroutines. Without this, the old agentctl instance keeps running when a new
	// execution is created for the same session, causing git polling on deleted worktrees.
	// This is idempotent — returns success if the instance is already gone.
	if !retired && !containerAbsent {
		if reason == stopReasonStaleExecutionCleanup && m.dockerContainerSharedByOtherExecution(execution) {
			return fmt.Errorf("stop stale runtime %s: %w", execution.ID, errSharedLocalDockerContainer)
		}
		if err := m.stopAgentViaBackend(ctx, execution.ID, execution, reason, false, false); err != nil {
			return fmt.Errorf("stop stale runtime %s: %w", execution.ID, err)
		}
	}
	if reason == stopReasonStaleExecutionCleanup && ctx.Value(terminalResumeCleanupKey{}) == true {
		if err := ctx.Err(); err != nil {
			return err
		}
		if current, ok := m.executionStore.GetBySessionID(sessionID); !ok || current != execution {
			return agentctl.ErrRuntimeStopUnconfirmed
		}
	}
	if checkpoint != nil {
		if err := checkpoint(ctx); err != nil {
			return fmt.Errorf("checkpoint stopped runtime %s: %w", execution.ID, err)
		}
	}

	// End session trace span only after the runtime has stopped. A failed stop
	// remains retryable and should keep the execution's lifecycle intact.
	execution.EndSessionSpan()

	m.closeStaleAgentctlClient(execution)

	// Remove from execution store
	m.RemoveExecution(execution.ID)

	// Delete the persistence row in lockstep with store removal so we never
	// leave a phantom executors_running row pointing at a non-existent
	// execution. Best-effort; "not found" is expected and silently swallowed.
	if !retired && reason != stopReasonTerminalRuntimeReclaim {
		m.deleteExecutorRunning(ctx, sessionID, execution.ID)
	}

	return nil
}

// dockerContainerConfirmedAbsent reports whether the configured Local Docker
// daemon confirms that this exact execution's container no longer exists. A
// client, transport, or daemon failure is uncertainty, never absence.
func (m *Manager) dockerContainerConfirmedAbsent(ctx context.Context, execution *AgentExecution) bool {
	if execution == nil || execution.RuntimeName != executor.NameDocker ||
		!isCanonicalDockerContainerID(execution.ContainerID) || m.executorRegistry == nil {
		return false
	}
	backend, err := m.executorRegistry.GetBackend(executor.NameDocker)
	if err != nil {
		return false
	}
	docker, ok := backend.(*DockerExecutor)
	if !ok {
		return false
	}
	client, _, err := docker.ensureClient()
	if err != nil {
		return false
	}
	inspectCtx, cancel := context.WithTimeout(ctx, dockerContainerAbsenceProbeTimeout)
	defer cancel()
	_, err = client.GetContainerInfo(inspectCtx, execution.ContainerID)
	return err != nil && errdefs.IsNotFound(err)
}

// dockerContainerSharedByOtherExecution reports whether another tracked Local
// Docker execution still owns the same container. Stopping it would terminate
// that execution's agentctl process and any active turn.
func (m *Manager) dockerContainerSharedByOtherExecution(execution *AgentExecution) bool {
	if execution == nil || execution.RuntimeName != executor.NameDocker || execution.ContainerID == "" {
		return false
	}
	for _, other := range m.executionStore.List() {
		if other == nil || other.ID == execution.ID {
			continue
		}
		if other.RuntimeName == executor.NameDocker && other.ContainerID == execution.ContainerID {
			return true
		}
	}
	return false
}

// isCanonicalDockerContainerID accepts only a full 64-character lowercase hex
// Docker ID. Names and abbreviated IDs can resolve ambiguously and cannot prove
// that the exact tracked container is absent.
func isCanonicalDockerContainerID(id string) bool {
	if len(id) != 64 {
		return false
	}
	for i := 0; i < len(id); i++ {
		character := id[i]
		if (character < '0' || character > '9') && (character < 'a' || character > 'f') {
			return false
		}
	}
	return true
}

func (m *Manager) closeStaleAgentctlClient(execution *AgentExecution) {
	execution.agentctlLifecycleMu.Lock()
	defer execution.agentctlLifecycleMu.Unlock()
	if client := execution.currentAgentCtlClient(); client != nil {
		client.Close()
	}
	execution.detachAgentctlClient()
}

// RemoveExecution removes an execution from tracking.
//
// ⚠️  WARNING: This is a potentially dangerous operation that should only be called when:
//  1. The agent process has been fully stopped (via StopAgent)
//  2. All cleanup operations have completed (worktree cleanup, container removal)
//  3. The execution is in a terminal state (Completed, Failed, or Cancelled)
//
// This method:
//   - Removes the execution from the in-memory store
//   - Makes the sessionID available for new executions
//   - Does NOT stop the agent process (call StopAgent first)
//   - Does NOT close the agentctl client (use the execution lifecycle lock first)
//   - Does NOT clean up resources (worktrees, containers, etc.)
//
// After calling this, the executionID and sessionID can no longer be used to query
// or control the execution. Any references to this execution will become invalid.
//
// Typical usage: Called by cleanup loops or after successful StopAgent completion.
// For stale/dead executions, use CleanupStaleExecutionBySessionID instead.
func (m *Manager) RemoveExecution(executionID string) {
	if m.streamManager != nil {
		m.streamManager.cancelDeliveryReconciliation(executionID)
	}
	m.releaseActivity(executionActivityKey(executionID))
	if execution, ok := m.executionStore.Get(executionID); ok {
		m.releaseExecutionScheduledTurn(execution, fmt.Errorf("execution %q stopped: %w", executionID, ErrExecutionNotFound))
		m.retireRuntimeStorageObservation(execution, nil)
		m.closeStreamCoalescer(execution)
		m.cleanupPassthroughMCPConfig(execution)
		m.setRuntimeInterest(execution.SessionID, false)
		m.releaseStartupModelNotices(execution)
	}
	m.executionStore.Remove(executionID)
	m.logger.Debug("removed execution from tracking",
		zap.String("execution_id", executionID))
}
