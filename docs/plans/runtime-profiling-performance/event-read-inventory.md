# Turn-event session read inventory (draft)

This mechanical inventory lists direct field accesses after each read. A blank field list may pass the full session to another function; indirect uses, error paths, timing and replacement suitability require manual review before changing any caller. Line numbers are from the current working tree.

## Reviewed starting points

- `persistNativeCodexTurnID` reads `AgentProfileSnapshot["agent_name"]` and drops the update when the session read fails. Its subsequent turn/session identity checks must stay intact.
- `backgroundCompletionActivityValue` reads `State`; a missing or failed session read returns the generating value, while a non-running session returns null. A narrower read must preserve that failure fallback.
- `writeTaskReviewState` and `writeTaskReviewStateOnCancel` inspect `State` immediately before sibling checks. Their existing completed-session read error path falls through to the remaining checks; do not silently change its behavior while optimizing.
- `loadCompleteEventSession` supplies one full session to several completion handlers, so direct field matching alone cannot justify a partial replacement. Trace each downstream use and guard first.
- `createTurn` reads `TaskID`, `ExecutionProfileID`, `RouteGeneration`, `Metadata` and `AgentProfileSnapshot` through its runtime-configuration helpers. Preserve workspace-source locking and reserved launch identity checks.
- `validateQueuedPassthroughDelivery` checks queue identity before loading the session, then requires its task ID, queue incarnation and state. A read error is returned, a missing or mismatched session is superseded, and a pending clarification blocks delivery. Any projection must preserve that order and error behavior.
- `handleAgentCompletedLocked` passes the loaded session into parked-profile-switch handling before checking terminal state and execution ownership; its error path schedules cleanup and returns. Its downstream uses must be traced before selecting a projection.
- `shouldDropSessionFailure` reads the current state, but missing or failed reads have different cleanup behavior according to `dropWhenUnavailable`; it also checks live execution ownership after the terminal-state test. A replacement must retain those branches.
- `handleAgentStoppedLocked` reads state after execution checks and retires prompt ownership before that read. A failed read falls through to completion and cancellation; successful reads can suppress the transition for failed, starting, cancelled, waiting or idle sessions. Preserve these distinctions and the existing concurrency guards.
- `updateTaskSessionStateWithHook` may receive a preloaded full session; otherwise a read failure returns no change. It forwards the loaded value into state persistence and returns it to its caller, so direct `State` accesses are not sufficient evidence for a projection. `transitionTaskSessionState` likewise forwards the session to conditional and launch-failure persistence while holding launch ownership guards; its read error and nil result are distinct errors.
- `storedBootstrapFailureTurnID` reads `Metadata` and compares the saved error stamp, then consults the active turn and execution/attempt identity. Missing sessions and superseded ownership have different outcomes. `recordBootstrapFailureTurnID` repeatedly reads `Metadata`, `State` and `UpdatedAt`, clones the session and uses a guarded snapshot update; a narrow read cannot replace the forwarded full object without revisiting that contract.
- `persistStrictTaskSessionStateDispatch` uses a full reload only on its fallback update path and checks both `State` and `UpdatedAt`; it returns the refreshed session to downstream callers. The conditional-update path also reloads after a rejected compare-and-set. Preserve those returned values and the exact timing of the guards.

## event_handlers_streaming.go

- L447 `func (s *Service) persistNativeCodexTurnID(ctx context.Context, payload *lifecycle.AgentStreamEventP`: `session`; AgentProfileSnapshot.
- L522 `func (s *Service) backgroundCompletionActivityValue(ctx context.Context, sessionID string) interface`: `session`; State.
- L2212 `func (s *Service) updateTaskSessionStateWithHook(`: `session`; State.
- L2347 `func (s *Service) refreshTaskSessionOr(`: `refreshed`; no direct fields; inspect forwarded value.
- L2404 `func (s *Service) transitionTaskSessionState(`: `session`; State.
- L2548 `func (s *Service) rollbackResumeFailureAdmitted(`: `current`; Metadata, State.
- L2694 `func (s *Service) transitionBootstrapFailure(`: `refreshed`; no direct fields; inspect forwarded value.
- L2844 `func (s *Service) storedBootstrapFailureTurnID(`: `session`; Metadata.
- L2892 `func (s *Service) recordBootstrapFailureTurnID(`: `session`; Metadata, State, UpdatedAt.
- L3002 `func (s *Service) persistStrictTaskSessionStateDispatch(`: `refreshed`; State, UpdatedAt.
- L3039 `func (s *Service) persistConditionalTaskSessionState(`: `refreshed`; no direct fields; inspect forwarded value.
- L3075 `func (s *Service) persistLaunchFailureTaskSessionState(`: `refreshed`; no direct fields; inspect forwarded value.
- L3102 `func (s *Service) cancelActiveTaskSessionState(`: `refreshed`; no direct fields; inspect forwarded value.
- L3694 `func (s *Service) setSessionStartingWithOptions(`: `current`; State.
- L3711 `func (s *Service) setSessionStartingWithOptions(`: `refreshed`; UpdatedAt.
- L3794 `func (s *Service) persistFullTaskSessionIfCurrent(`: `latest`; State.
- L3860 `func (s *Service) setSessionWaitingForInputWithHook(`: `session`; State.
- L4009 `func (s *Service) writeTaskReviewState(ctx context.Context, taskID, completedSessionID string) {`: `session`; State.
- L4111 `func (s *Service) readValidCeilingDeferredLaunch(`: `session`; State, TaskID.
- L4192 `func (s *Service) writeTaskReviewStateOnCancel(ctx context.Context, taskID, sessionID string) {`: `session`; State.
- L4294 `func (s *Service) setSessionRunningForExecution(ctx context.Context, taskID, sessionID, executionID `: `session`; State.
- L4403 `func (s *Service) reconcileTaskStateForRuntimeLocked(`: `session`; Metadata, State.
- L4449 `func (s *Service) loadCompleteEventSession(ctx context.Context, payload *lifecycle.AgentStreamEventP`: `session`; no direct fields; inspect forwarded value.
- L4985 `func (s *Service) teardownOfficeTurn(`: `current`; State.
- L5016 `func (s *Service) officeSessionRelaunchedSince(`: `current`; AgentExecutionID, State.
- L5542 `func (s *Service) mergedACPSessionInfo(`: `session`; Metadata.
- L5760 `func (s *Service) handleSessionModelsEvent(ctx context.Context, payload *lifecycle.AgentStreamEventP`: `session`; no direct fields; inspect forwarded value.
- L5781 `func (s *Service) handleSessionModelsEvent(ctx context.Context, payload *lifecycle.AgentStreamEventP`: `session`; no direct fields; inspect forwarded value.
- L5869 `func (s *Service) sessionSettingsProjectionPolicy(`: `session`; Metadata.
- L5911 `func sessionSettingsEventIsStale(`: `session`; AgentExecutionID, ExecutionProfileID, Metadata.
- L6103 `func (s *Service) claimModelSelectionWarningWithState(`: `session`; State.
- L6255 `func (s *Service) originalSessionConfigurationAfterRace(`: `fresh`; Metadata.
- L6275 `func (s *Service) handleSessionMCPAttachmentEvent(ctx context.Context, payload *lifecycle.AgentStrea`: `session`; Metadata.
- L6415 `func (s *Service) loadSessionACPConfigBaseline(ctx context.Context, sessionID string) map[string]str`: `session`; Metadata.
- L6438 `func (s *Service) persistSessionModel(ctx context.Context, sessionID, model string) {`: `session`; no direct fields; inspect forwarded value.
- L6478 `func (s *Service) persistSessionModelAndRuntimeConfigWithSettlementAndAttempt(`: `session`; no direct fields; inspect forwarded value.
- L6508 `func (s *Service) persistProviderRestoredSessionModelsSnapshot(`: `session`; no direct fields; inspect forwarded value.
- L6529 `func (s *Service) persistProviderRestoredSessionModeSnapshot(`: `session`; Metadata.
- L6562 `func (s *Service) persistSessionModeSnapshot(ctx context.Context, sessionID string, identity session`: `session`; Metadata.
- L6664 `func (s *Service) persistSessionRuntimeConfig(ctx context.Context, sessionID, model, mode string, op`: `session`; no direct fields; inspect forwarded value.

## event_handlers_agent.go

- L110 `func (s *Service) handleAgentRunningWithGuard(ctx context.Context, data watcher.AgentEventData) {`: `session`; State.
- L174 `func (s *Service) queueStatusSnapshot(`: `session`; ID, TaskID.
- L585 `func (s *Service) handleAgentBootReady(ctx context.Context, data watcher.AgentEventData) {`: `session`; AgentExecutionID, ErrorMessage, State.
- L636 `func (s *Service) handleAgentBootReady(ctx context.Context, data watcher.AgentEventData) {`: `session`; ErrorMessage, State.
- L945 `func (s *Service) handleAgentReady(ctx context.Context, data watcher.AgentEventData) {`: `session`; Metadata, State.
- L1113 `func (s *Service) handleAgentReady(ctx context.Context, data watcher.AgentEventData) {`: `session`; Metadata, State.
- L1617 `func (s *Service) queuedMessageHasDispatchInput(ctx context.Context, queuedMsg *messagequeue.QueuedM`: `session`; Metadata.
- L1651 `func (s *Service) prepareQueuedCIAutoFixOutcomeProtocol(`: `session`; no direct fields; inspect forwarded value.
- L1966 `func (s *Service) validateQueuedPassthroughDelivery(`: `session`; QueueIncarnationID, State, TaskID.
- L2232 `func (s *Service) executeQueuedMessageWithReservation(`: `recipient`; IsAdHoc.
- L2527 `func (s *Service) applyQueuedTurnStartAfterClaim(`: `session`; ID.
- L3326 `func (s *Service) handleAgentCompletedLocked(ctx context.Context, data watcher.AgentEventData, guard`: `session`; AgentExecutionID, State, TaskID.
- L3806 `func (s *Service) handleAgentFailed(ctx context.Context, data watcher.AgentEventData) bool {`: `session`; TaskID.
- L3880 `func (s *Service) handleAgentFailedLocked(ctx context.Context, data watcher.AgentEventData) (func(co`: `session`; no direct fields; inspect forwarded value.
- L3962 `func (s *Service) shouldDropSessionFailure(`: `session`; State.
- L4400 `func (s *Service) handleRecoverableFailure(ctx context.Context, data watcher.AgentEventData) {`: `_`; no direct fields; inspect forwarded value.
- L4466 `func (s *Service) settleRecoverableFailureLocked(ctx context.Context, data watcher.AgentEventData, s`: `session`; Metadata.
- L4598 `func (s *Service) reconcileStepCompletionAfterFailure(ctx context.Context, data watcher.AgentEventDa`: `session`; Metadata.
- L4765 `func (s *Service) handleLaunchFailed(`: `session`; AgentExecutionID, Metadata.
- L5000 `func (s *Service) reloadRecoveryResolutionMetadata(`: `latest`; Metadata.
- L5242 `func recoveryWorkspaceRestorable(`: `session`; TaskEnvironmentID, TaskID.
- L5397 `func (s *Service) isOfficeSession(ctx context.Context, sessionID string) bool {`: `session`; TaskID.
- L5575 `func (s *Service) handleDynamicAgentStartupFailure(`: `session`; no direct fields; inspect forwarded value.
- L5867 `func (s *Service) handleAgentStoppedLocked(ctx context.Context, data watcher.AgentEventData) {`: `session`; State.

## service_turns.go

- L78 `func (s *Service) createTurn(`: `session`; ExecutionProfileID, RouteGeneration, TaskID.
- L1066 `func (s *Service) GetWorkspaceInfoForSession(ctx context.Context, taskID, sessionID string) (*lifecy`: `session`; AgentProfileID, AgentProfileSnapshot, ExecutionProfileID, ExecutorID, ExecutorProfileID, Metadata, RepositorySnapshot, TaskEnvironmentID, TaskID, Worktrees.
