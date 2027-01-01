---
id: "03-plugin-recovery-diagnostics"
title: "Report failed plugin recovery attempts"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-PLUGIN-004
  - REQ-EXECUTORS-PLUGIN-005
  - REQ-PLATFORM-DURABLE-RESTART-RECONCILIATION-001
acceptance_criteria:
  - AC-EXECUTORS-PLUGIN-004.1
  - AC-EXECUTORS-PLUGIN-005.4
  - AC-PLATFORM-DURABLE-RESTART-RECONCILIATION-001.6
  - AC-PLATFORM-DURABLE-RESTART-RECONCILIATION-001.7
  - AC-PLATFORM-DURABLE-RESTART-RECONCILIATION-001.8
  - AC-PLATFORM-DURABLE-RESTART-RECONCILIATION-001.9
system_design:
  - ../../specs/executors/system-design/remote-executor-plugins.md
  - ../../specs/platform/system-design/durable-restart-reconciliation.md
---

# Task 03. Report failed plugin recovery attempts

## Summary

Describe the latest failed attempt for a guarded plugin session and give
operators a warning with the session ID and stage. A successful retry still
settles or attaches the exact recorded owner before admitting new work.

## In scope

- In `attachRemoteRecovery`, assert the backend as `*PluginRemoteExecutor`
  and call `recoverPluginExecutor` for the one recorded owner. Use the same
  dependency checks as the batch path. `PluginRemoteExecutor.RecoverInstances`
  in `executor_plugin.go` calls the same routine per record for startup and
  cleanup. Tag an unavailable recorded installation at its profile lookup
  while preserving its broader error classification.
- Store the latest failed stage on the existing pending entry under
  `remoteRecoveryMu`. Check that the entry still owns the session. Warn for
  the first failure and when its stage changes.
- Derive the optional reason in the current guard refusal from that stage.
  Keep the retryable response available to Launch, Resume, and the peer
  `message_task` queue fallback. Translate the two messages in every locale
  and update the public executor guide.

| Stage | Record when the current entry remains guarded |
| --- | --- |
| `owner_check` | Owner snapshot, eligibility, or inventory refresh fails. |
| `runtime_admission` | Execution policy refuses the retry or the backend is unavailable. |
| `provider_unavailable` | The recorded plugin installation is unavailable. |
| `attach` | The provider attach fails or returns no usable result. |
| `proof_or_registration` | The attached owner's proof, registration, or settlement fails. |
| `pending_stop` | The stop attempt returns an error. |

An in-flight stop or a canceled attempt before contact carries no new
failure. When an owner is superseded, its fenced result leaves the successor
entry alone.

## Out of scope

- Plugin activation supervision, retry cadence changes, and new endpoints.
- Manual release, removal of old durable error history, and ownership overrides.

## Acceptance

- An unavailable recorded provider and a later failed proof for the same
  owner produce distinct retryable refusal reasons. Each warning includes
  the session, execution, and safe stage. Consecutive failures at one stage
  produce one warning for the pending owner.
- An authenticated success or an existing eligible settlement clears its
  pending entry, stage, and guard. A later entry warns on its first failure
  even at the same stage. A stale result cannot mark the new owner. Startup
  rebuilds pending work from live inventory.
- Desktop and phone show the matching message after Resume and leave retry
  available. Reload retrieves current state. The previous request's refusal
  stays out of stored session error history and the queue is preserved.

## ASCII UI preview

UI-01 shows the existing status region after a refused Resume. It appears
above the Resume action in both chat layouts. The messages wrap on phones.
See the [full preview](plan.md#ascii-ui-preview).

```text
  The last recovery attempt failed.
  Kandev will retry.
  [Resume]
```

This view covers `AC-PLATFORM-DURABLE-RESTART-RECONCILIATION-001.9`.

## Verification

If the worktree lacks web dependencies, run
`pnpm --dir apps install --frozen-lockfile` before the web checks.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -p 2 ./internal/agent/runtime/lifecycle ./internal/task/service ./internal/backendapp ./internal/orchestrator ./internal/orchestrator/executor ./internal/orchestrator/handlers ./internal/mcp/handlers -run '^(TestPluginRemoteRecoveryRefusalReportsLatestFailure|TestPluginRemoteRecoveryRetryUsesAdvancedCheckpointRevision|TestPluginExecutorRestartRecovery|TestHousekeepingStoppedPluginHandleIsNotPendingAgentRecovery|TestExecutorProviderProfileForRecovery_ReportsUnavailableInstallation|TestWrapSessionRecoveryGuardError.*|TestSessionRecoveryGuardConflictResponse.*|TestSessionRecoveryGuardError.*|TestTransitionLaunchFailureRetryableRecoveryGuardPreservesSessionState|TestRecoverSession_RetryableRecoveryGuardPreservesState|TestPeerMessage_RecoveryGuard.*)$' -count=1)
(cd apps/backend && go test -trimpath -tags fts5 -race -p 2 ./internal/agent/runtime/lifecycle -run '^TestPluginRemoteRecoveryRefusalReportsLatestFailure$' -count=1)
pnpm --dir apps/web test lib/services/session-recovery-service.test.ts hooks/domains/session/use-session-recovery-actions-guard.test.ts
pnpm --dir apps/web run i18n:check
pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/session/session-error-recovery-ui.spec.ts -- --grep 'one composer recovery owner: startup guard'
pnpm --dir apps/web e2e:run --host --shards 1 --project mobile-chrome tests/session/mobile-session-error-recovery-ui.spec.ts -- --grep 'one composer recovery owner: startup guard'
node --test scripts/validate-public-docs.test.mjs
node scripts/validate-public-docs.mjs
```

Add `TestPluginRemoteRecoveryRefusalReportsLatestFailure` and
`TestExecutorProviderProfileForRecovery_ReportsUnavailableInstallation`.
Extend the existing startup guard browser case with both reasons. Assert a
single localized status and an enabled Resume. Check phone wrapping and
transient error dismissal on reload.

| Lifecycle case | Assertion | Evidence |
| --- | --- | --- |
| Restart | Live plugin inventory enters deferred retry. Stable stopped inventory stays available for Resume | New recovery refusal test and the existing stopped plugin startup case |
| Repeated failures and recovery | Repeat a failed stage, change stages, clear after proof, then warn on the first failure for a later entry | New recovery refusal test with the existing recorded-owner fixture |
| Stale result | A replaced pending owner rejects the previous attempt's diagnostic and release | New recovery refusal test with a successor entry |
| Early refusal | A denied execution policy reports the admission stage before provider contact | New recovery refusal test with policy denied |
| Entry paths and queue | Typed retryable conflict preserves Resume state and peer queue behavior | Adapter, handler, Resume, and peer-message tests |
| Phone and desktop | Both reasons appear through the existing recovery control | Startup guard case in each session error recovery spec |

## Files likely touched

- `apps/backend/internal/agent/runtime/lifecycle/{executor_plugin,executor_plugin_recovery,remote_recovery}.go`
- `apps/backend/internal/agent/runtime/lifecycle/{manager_launch,manager_workspace_admission}.go` for the existing guard admission checks
- `apps/backend/internal/agent/runtime/lifecycle/plugin_remote_recovery_diagnostics_test.go`
- `apps/backend/internal/task/models/executor_provider.go`
- `apps/backend/internal/task/service/executor_provider_profiles.go` and provider recovery tests
- `apps/backend/internal/orchestrator/session_recovery_guard_error_test.go` for safe guard text
- `apps/backend/internal/agentruntime/recovery_guard_error.go`
- `apps/backend/internal/backendapp/adapters.go` and `session_recovery_guard_wrap_test.go`
- `apps/backend/internal/orchestrator/handlers/handlers_test.go`
- `apps/web/lib/services/session-recovery-service.ts` and its guard tests
- `apps/web/src/locales/*/task.json`
- `apps/web/e2e/helpers/session-error-recovery-ui.ts`
- `docs/public/executors.md`

## Dependencies

None.

## Risks

An absent attach result can mean a provider failed to return evidence. The
diagnostic must preserve the owner's existing guard. Older clients receive
the existing kind and can display their current message.

## Parallelism

`sequential`

## Inputs

- [Admission during remote recovery](../../specs/platform/system-design/durable-restart-reconciliation.md#admission-during-remote-recovery)
- [Plugin recovery and cleanup](../../specs/executors/system-design/remote-executor-plugins.md#recovery-and-cleanup)
- [Public executor guide](../../public/executors.md#plugin-managed-remote-executors)

## Results

Implemented. The periodic plugin retry reports the latest failed stage, warns
once per stage change, and maps the two retryable refusal reasons through the
WebSocket payload and plain error text. Diagnostics stay scoped to plugin
owners. An unresolved no-instance result records the attach stage instead of
leaving a stale reason. A typed installation-unavailable cause distinguishes a
deactivated plugin from an active provider with an ownership or credential
failure. The recovery diagnostic test covers provider, unknown/no-instance,
attach, proof, admission, stale-result, replacement-owner, scoped-runtime, and
the two reason messages.
