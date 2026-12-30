---
id: "05-startup-retry"
specification_version: 1
title: "Retry slow session startups automatically"
status: done
wave: 5
depends_on: ["01-cursor-status","02-quiet-ack","03-resume","04-workspace-stop"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-BACKLOG-RESUME-002
acceptance_criteria:
  - AC-PLATFORM-BACKLOG-RESUME-002.1
  - AC-PLATFORM-BACKLOG-RESUME-002.2
  - AC-PLATFORM-BACKLOG-RESUME-002.3
  - AC-PLATFORM-BACKLOG-RESUME-002.4
  - AC-PLATFORM-BACKLOG-RESUME-002.5
  - AC-PLATFORM-BACKLOG-RESUME-002.6
  - AC-PLATFORM-BACKLOG-RESUME-002.7
  - AC-PLATFORM-BACKLOG-RESUME-002.8
system_design:
  - ../../specs/platform/system-design/delivery-backlog-resume.md
  - ../../specs/agents/system-design/agent-resume-runtime-recovery.md
---

# Task 05: Retry slow session startups automatically

## Summary

Let a user opening a saved conversation wait through temporary contention
or cancel. Keep one backend recovery round across desktop and phone.

## In scope

Follow the [round design](../../specs/platform/system-design/delivery-backlog-resume.md#automatic-startup-retry).
Start with the pre-commit bootstrap and pre-STARTING cleanup failures.
Route synchronous and asynchronous results through the same guarded decision.
Reuse the service clock, cancellation registry and notice presentation.
Keep the prompt and recorded-launch retry workers separate. Carry round
identity through admission, persistence, status snapshots, events and Cancel.
Handle interrupted markers before boot recovery. Extend the persisted failure
guard only for deliberate reentry after transient exhaustion.

Implement design A in the real composer. Coordinate both launch-error
hosts and the chat input visibility guard. Preserve existing specialized
surfaces and action handlers. Reuse shared controls and theme tokens. Use i18next
for all copy, translate all supported locales and regenerate derived locales.

## Out of scope

No fresh journal, prompt replay, new conversation, provider failover, boot
retry, browser retry loop or changes to background task launch policy.

## Acceptance

- Allow three attempts total within 180 seconds including 5s and 15s backoff.
  Cap each at 90s and honor shorter limits. Preserve the original stop deadline.
- One active generation owns STARTING. Show no intermediate failure or
  notification. Persist one terminal cause or enable sending.
- Keep one status row inside the editor border. Draft text, selection and
  focus survive. Disable submission until ready and never auto-send.
- Verify every UI-01 state on both layouts and preserve special-case actions.
- Recheck permissions and previous owner before each launch. Call only
  `session/load` with the pinned ID. Count zero prompts and zero `session/new`.
- End stale work on cancellation, supersession, archive and service shutdown.
  Joining views and boot cannot reset the budget.

## ASCII UI preview

**UI-01. Design A, Slim bar, desktop and phone**
(AC-PLATFORM-BACKLOG-RESUME-001.4 and AC-PLATFORM-BACKLOG-RESUME-002.2, .5 through .8).

Show one of the following rows at the top of the same composer. The
timeout example assumes a retained native identity. Brackets indicate
controls or icons. The editor below stays mounted in every state.

```text
Resuming
[spinner] Resuming session

Trying again
[spinner] Still resuming, this is taking longer than usual   Try 2 of 3   [Cancel]

Failed
[amber warning] Couldn't resume the session                       [Resume] […]
                Startup took too long. Your conversation is safe.

Details open (below the failed row on request)
Step    Connecting to the agent
Cause   Startup timed out
Tries   3 of 3

Needs you
[key] Sign in to continue                                        [Sign in] […]
      The agent's login has expired.

Phone, cancelled
+--------------------------------------+
| [!] Couldn't resume the session      |
|     You cancelled the resume.        |
|                       [Resume] […]   |
|--------------------------------------|
| My editable draft                    |
|                      [Send disabled] |
+--------------------------------------+

Restored
+--------------------------------------+
| My editable draft                    |
|                               [Send] |
+--------------------------------------+
```

The **…** menu offers eligible actions with their descriptions.

- **Start fresh session** — Same workspace, without the earlier conversation
- **Open workspace read-only** — Look at the files without the agent
- **Technical details** toggles the inline disclosure.

On phones wrap failure and sign-in text above the primary action and menu.
Keep Cancel inline and targets at least 44 px square, around 36 px faces
sized to their labels, without horizontal scrolling. Keep Send disabled until ready. Preserve the editable draft
and focus throughout. Nothing sends automatically. Follow the
[Slim bar design](../../specs/platform/system-design/delivery-backlog-resume.md#slim-bar)
for safe copy, special cases and keyboard behavior.

[Combined preview](plan.md#ascii-ui-preview)

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agentctl/journal/recovery.go",
    "apps/backend/internal/agentctl/journal/journal_operation.go",
    "apps/backend/internal/agentctl/journal/journal_recovery_scheduled_test.go",
    "apps/backend/internal/agentctl/server/process/manager.go",
    "apps/backend/internal/agentctl/server/api/durable_delivery.go",
    "apps/backend/internal/agentctl/server/api/durable_delivery_stream_test.go",
    "apps/backend/internal/agent/runtime/agentctl/client_delivery.go",
    "apps/backend/internal/agent/runtime/agentctl/client_delivery_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/durable_delivery_ack.go",
    "apps/backend/internal/agent/runtime/lifecycle/durable_delivery_ack_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/durable_delivery_ack_replacement_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/delivery_journal_releaser.go",
    "apps/backend/internal/agent/runtime/lifecycle/delivery_journal_releaser_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/durable_delivery_stream.go",
    "apps/backend/internal/agentctl/journal/journal.go",
    "apps/backend/internal/agent/runtime/lifecycle/session.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_interaction.go",
    "apps/backend/internal/agent/runtime/lifecycle/streams.go",
    "apps/backend/internal/agent/runtime/lifecycle/delivery_stream_preflight.go",
    "apps/backend/internal/agent/runtime/lifecycle/delivery_stream_preflight_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/delivery_startup_stream_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/bootstrap_failure.go",
    "apps/backend/internal/agent/runtime/lifecycle/agent_delivery_retention.go",
    "apps/backend/internal/agent/runtime/agentctl/agent.go",
    "apps/backend/internal/agent/runtime/agentctl/client.go",
    "apps/backend/internal/common/constants/timeouts.go",
    "apps/backend/internal/orchestrator/executor/launch_failure.go",
    "apps/backend/internal/orchestrator/event_handlers_agent.go",
    "apps/web/components/task/chat/session-bootstrap-cause-labels.ts",
    "apps/web/components/task/chat/session-recovery-card.tsx",
    "apps/web/src/locales/en/task.json",
    "apps/web/e2e/helpers/native-resume-notice.ts",
    "apps/web/e2e/helpers/interrupted-prompt-recovery.ts",
    "apps/web/e2e/fixtures/test-base.ts",
    "apps/web/e2e/helpers/delivery-recovery-controls.ts",
    "apps/web/e2e/tests/session/durable-stream-recovery.spec.ts",
    "apps/web/e2e/tests/session/mobile-durable-stream-recovery.spec.ts",
    "apps/backend/internal/agent/runtime/lifecycle/managed_runtime_event_generation.go",
    "apps/backend/internal/agent/runtime/lifecycle/delivery_stream_bootstrap_replay_test.go",
    "apps/backend/internal/agentctl/journal/journal_test.go",
    "apps/backend/internal/agentctl/journal/journal_shutdown_test.go",
    "apps/backend/internal/agentctl/journal/disk_capacity_test.go",
    "apps/backend/internal/agentctl/journal/close_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_standalone.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_standalone_reconnect.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_docker_reconnect_owner.go",
    "apps/backend/internal/agent/runtime/lifecycle/agent_process_group.go",
    "apps/backend/internal/agent/runtime/lifecycle/native_resume_delivery.go",
    "apps/backend/internal/agent/runtime/lifecycle/native_resume_proof.go",
    "apps/backend/internal/agent/runtime/lifecycle/native_resume_projection_wait.go",
    "apps/backend/internal/agent/runtime/lifecycle/native_resume_projection_wait_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/native_resume_proof_status_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/native_resume_delivery_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/durable_adoption.go",
    "apps/backend/internal/agent/runtime/lifecycle/durable_adoption_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/scheduled_turn_recovery.go",
    "apps/backend/internal/agent/runtime/lifecycle/delivery_record_evidence.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_interaction_copilot_async.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_workspace_rebind.go",
    "apps/backend/internal/agent/runtime/lifecycle/live_adoption.go",
    "apps/backend/internal/agent/runtime/lifecycle/cursor_mcp_recovery.go",
    "apps/backend/internal/agent/runtime/lifecycle/streams_events.go",
    "apps/backend/internal/orchestrator/session_native_delivery_recovery.go",
    "apps/backend/internal/agent/runtime/agentctl/control.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_lifecycle.go",
    "apps/backend/internal/agent/runtime/lifecycle/workspace_retention.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_standalone_test.go",
    "apps/backend/internal/agentctl/server/api/control_server.go",
    "apps/backend/internal/agentctl/server/instance/instance.go",
    "apps/backend/internal/agentctl/server/instance/manager.go",
    "apps/backend/internal/agentctl/server/instance/manager_shutdown_test.go",
    "apps/backend/internal/agentctl/server/process/provider_stop.go",
    "apps/backend/internal/agentctl/server/process/delivery_batch.go",
    "apps/backend/internal/agentctl/server/process/managed_runtime_test.go",
    "apps/backend/internal/orchestrator/executor/executor_resume.go",
    "apps/backend/internal/orchestrator/executor/executor_resume_cleanup.go",
    "apps/backend/internal/orchestrator/executor/executor_resume_cleanup_failure_test.go",
    "apps/backend/internal/agentctl/journal/stream_rollover.go",
    "apps/backend/internal/agentctl/journal/successor_stream.go",
    "apps/backend/internal/agentctl/journal/journal_operation_test.go",
    "apps/backend/internal/agentctl/journal/successor_stream_test.go",
    "docs/agent-observability.md",
    "apps/backend/internal/orchestrator/session_launch.go",
    "apps/backend/internal/orchestrator/resume_attempt.go",
    "apps/backend/internal/orchestrator/event_handlers_streaming.go",
    "apps/backend/internal/orchestrator/launch_retry.go",
    "apps/backend/internal/orchestrator/launch_retry_test.go",
    "apps/backend/internal/orchestrator/task_operations_resume_cancellation_test.go",
    "apps/backend/internal/orchestrator/transient_retry_clock.go",
    "apps/backend/internal/orchestrator/executor/executor_execute.go",
    "apps/backend/internal/orchestrator/service.go",
    "apps/web/lib/services/session-recovery-service.ts",
    "apps/web/hooks/domains/session/use-session-resumption.ts",
    "apps/web/hooks/domains/session/use-session-resumption.navigation.test.ts",
    "apps/web/hooks/domains/session/use-session-resumption-manual-recovery.test.ts",
    "apps/web/hooks/domains/session/use-session-resumption-operations.ts",
    "apps/web/components/task/chat/session-bootstrap-recovery-card.tsx",
    "apps/web/components/task/chat/session-bootstrap-recovery-card.test.tsx",
    "apps/web/components/task/chat/session-bootstrap-recovery-content.tsx",
    "apps/web/src/locales/fr/task.json",
    "apps/web/src/locales/pt-pt/task.json",
    "apps/web/src/locales/ja/task.json",
    "apps/web/src/locales/ko/task.json",
    "apps/web/src/locales/zh-cn/task.json",
    "apps/web/src/locales/zh-tw/task.json",
    "apps/web/src/locales/zh-hk/task.json",
    "apps/web/src/locales/pseudo/task.json",
    "apps/web/components/task/simple/components/task-chat-launch-error.tsx",
    "apps/web/components/task/task-page-feedback.tsx",
    "apps/web/components/task/chat/chat-input-container.tsx",
    "apps/web/components/task/chat/chat-input-area.tsx",
    "apps/web/components/task/chat/chat-input-container.test.tsx",
    "apps/web/components/task/chat/chat-input-draft-ownership.test.tsx",
    "apps/web/components/task/chat/session-bootstrap-recovery-model.ts",
    "apps/web/components/task/chat/session-recovery-card.test.tsx",
    "apps/web/e2e/tests/task/launch-failure-recovery.spec.ts",
    "apps/web/e2e/tests/task/mobile-launch-failure-recovery.spec.ts"
  ],
  "scenarios": [
    {
      "id": "round-budget",
      "ac": [
        "AC-PLATFORM-BACKLOG-RESUME-002.1",
        "AC-PLATFORM-BACKLOG-RESUME-002.2"
      ],
      "owner": "05-startup-retry",
      "setup": "Use a controlled clock and typed dial expiry. Repeat with all attempts slow.",
      "action": "Succeed on try two, exhaust three fast failures, then expire during cleanup or backoff.",
      "expected": "Wait 5s then 15s when time permits. No intermediate FAILED or notifications. One terminal outcome by 180s.",
      "check": "TestStartupRetryBudget",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "round-disposition",
      "ac": [
        "AC-PLATFORM-BACKLOG-RESUME-002.1",
        "AC-PLATFORM-BACKLOG-RESUME-002.2"
      ],
      "owner": "05-startup-retry",
      "setup": "Inject synchronous cleanup, async native load and bootstrap failures.",
      "action": "Exercise typed deadlines, agentctl timeouts, SQLite busy and locked, auth, missing ID, unsupported load, corrupt journal, conflict and timeout-like text.",
      "expected": "Only allowed transient causes retry. Permanent failures surface once immediately. Neither legacy worker relaunches.",
      "check": "TestStartupRetryDisposition",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "round-ownership",
      "ac": [
        "AC-PLATFORM-BACKLOG-RESUME-002.3",
        "AC-PLATFORM-BACKLOG-RESUME-002.5"
      ],
      "owner": "05-startup-retry",
      "setup": "Race two opens and duplicate requests. Hold a late ready callback.",
      "action": "Cancel during backoff and during load. Repeat with Stop, archive, manual Resume and newer attempts.",
      "expected": "One owner per session. Old timers, stale cancel and late callbacks cannot affect the successor. Preserve queued messages.",
      "check": "TestStartupRetryOwnership",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "round-restart",
      "ac": [
        "AC-PLATFORM-BACKLOG-RESUME-002.3",
        "AC-PLATFORM-BACKLOG-RESUME-002.5"
      ],
      "owner": "05-startup-retry",
      "setup": "Persist a round in backoff and separately mid-launch with a surviving owner.",
      "action": "Restart the service, reconnect a view, then deliberately reopen.",
      "expected": "Boot and reconnect schedule nothing. Retain recovery and ownership checks. Only a new authorized intent can proceed.",
      "check": "TestStartupRetryRestart",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "round-admission",
      "ac": [
        "AC-PLATFORM-BACKLOG-RESUME-002.3",
        "AC-PLATFORM-BACKLOG-RESUME-002.4"
      ],
      "owner": "05-startup-retry",
      "setup": "Vary auto-start prevention, capacity, archive, Office, parking and automation rules.",
      "action": "Change eligibility or native identity between attempts and race a stale open.",
      "expected": "Refuse unauthorized work before launch. No prompt, new session or profile switch.",
      "check": "TestStartupRetryAdmission",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "round-stop",
      "ac": [
        "AC-PLATFORM-BACKLOG-RESUME-002.1",
        "AC-PLATFORM-BACKLOG-RESUME-002.4"
      ],
      "owner": "05-startup-retry",
      "setup": "A pinned workspace stop exceeds the first try.",
      "action": "Confirm absence between tries. Repeat with stopping, unreachable and changed owners.",
      "expected": "One DELETE. Load the original ID once only after confirmation. Otherwise retain inventory and cleanup feedback.",
      "check": "TestStartupRetryStop",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "desktop-startup-round",
      "ac": [
        "AC-PLATFORM-BACKLOG-RESUME-002.1",
        "AC-PLATFORM-BACKLOG-RESUME-002.2",
        "AC-PLATFORM-BACKLOG-RESUME-002.3",
        "AC-PLATFORM-BACKLOG-RESUME-002.4",
        "AC-PLATFORM-BACKLOG-RESUME-002.5",
        "AC-PLATFORM-BACKLOG-RESUME-002.6",
        "AC-PLATFORM-BACKLOG-RESUME-002.7",
        "AC-PLATFORM-BACKLOG-RESUME-002.8"
      ],
      "owner": "05-startup-retry",
      "setup": "Open a saved conversation in two views with gated transient faults.",
      "action": "Type through initial resume, backoff and retry. Exercise exhaustion, menu, inline details, cancellation, reload, deliberate reopen, immediate sign-in and success.",
      "expected": "One current state across views. Draft and focus survive. No submission including Enter. Correct cause, actions and ordinal. Send becomes available only when ready. No overflow.",
      "check": "Shared native resume helper in durable-stream-recovery.spec.ts",
      "surfaces": [
        "desktop/resuming",
        "desktop/retrying",
        "desktop/exhausted",
        "desktop/menu",
        "desktop/details",
        "desktop/cancelled",
        "desktop/sign-in",
        "desktop/restored"
      ],
      "cadence": "integrated"
    },
    {
      "id": "phone-startup-round",
      "ac": [
        "AC-PLATFORM-BACKLOG-RESUME-002.1",
        "AC-PLATFORM-BACKLOG-RESUME-002.2",
        "AC-PLATFORM-BACKLOG-RESUME-002.3",
        "AC-PLATFORM-BACKLOG-RESUME-002.4",
        "AC-PLATFORM-BACKLOG-RESUME-002.5",
        "AC-PLATFORM-BACKLOG-RESUME-002.6",
        "AC-PLATFORM-BACKLOG-RESUME-002.7",
        "AC-PLATFORM-BACKLOG-RESUME-002.8"
      ],
      "owner": "05-startup-retry",
      "setup": "Open a saved conversation in two views with gated transient faults.",
      "action": "Type through initial resume, backoff and retry. Exercise exhaustion, menu, inline details, cancellation, reload, deliberate reopen, immediate sign-in and success.",
      "expected": "One current state across views. Draft and focus survive. No submission including Enter. Correct cause, actions and ordinal. Send becomes available only when ready. No overflow.",
      "check": "Shared native resume helper in mobile-durable-stream-recovery.spec.ts",
      "surfaces": [
        "phone/resuming",
        "phone/retrying",
        "phone/exhausted",
        "phone/menu",
        "phone/details",
        "phone/cancelled",
        "phone/sign-in",
        "phone/restored"
      ],
      "cadence": "integrated"
    }
  ]
}
```

## Verification

Drive the service with a fake clock and the actual executor callbacks.
Record task and session transitions, notification counts, stop identity,
mock ACP calls and queue contents independently. Race cancellation against
timer wake and late completion. Test disconnection beyond the RPC timeout.
Check reload versus navigation in the hook tests. In both browser projects
use controlled faults and a test clock, inspect keyboard and touch access,
safe areas, long translations and focus. Capture all UI-01 states on
both projects. Verify no first-try actions, inline Cancel on retry, wrapping,
44 px targets, polite status, keyboard menu and focus return. Check tries
after early expiry, neutral cancellation and absent safety copy when identity
is unverified. Type a distinct draft during each phase and check the same
editor, selection, text and zero dispatches through readiness.

Audit assertions tied to the old card across component tests and Playwright.
Migrate only eligible resume cases. Keep explicit regression checks for all
seven [specialized cases](../../specs/platform/system-design/delivery-backlog-resume.md#specialized-recovery)
including unavailable actions. Run any additional affected suites by path. Recheck affected earlier scenarios.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -v -run '^(TestStartupRetry.*|TestManualResumeReturnsPermanentStartupFailure)$' ./internal/orchestrator)
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run hooks/domains/session/use-session-resumption.navigation.test.ts hooks/domains/session/use-session-resumption-manual-recovery.test.ts components/task/chat/session-bootstrap-recovery-card.test.tsx components/task/chat/session-recovery-card.test.tsx components/task/chat/chat-input-container.test.tsx components/task/chat/chat-input-draft-ownership.test.tsx)
(cd apps/web && pnpm i18n:check)
(cd apps/web && pnpm e2e:run --project chromium tests/session/durable-stream-recovery.spec.ts tests/task/launch-failure-recovery.spec.ts -- --retries=0)
(cd apps/web && pnpm e2e:run --project mobile-chrome tests/session/mobile-durable-stream-recovery.spec.ts tests/task/mobile-launch-failure-recovery.spec.ts -- --retries=0)
git diff --check
```

## Files likely touched

- `apps/web/components/task/simple/components/task-chat-launch-error.tsx`
- `apps/web/components/task/task-page-feedback.tsx`
- `apps/web/components/task/chat/chat-input-container.tsx`
- `apps/web/components/task/chat/chat-input-area.tsx`
- `apps/web/components/task/chat/chat-input-container.test.tsx`
- `apps/web/components/task/chat/chat-input-draft-ownership.test.tsx`
- `apps/web/components/task/chat/session-bootstrap-recovery-model.ts`
- `apps/web/components/task/chat/session-recovery-card.test.tsx`
- `apps/web/e2e/tests/task/launch-failure-recovery.spec.ts`
- `apps/web/e2e/tests/task/mobile-launch-failure-recovery.spec.ts`

- `apps/backend/internal/orchestrator/session_launch.go`
- `apps/backend/internal/orchestrator/resume_attempt.go`
- `apps/backend/internal/orchestrator/event_handlers_agent.go`
- `apps/backend/internal/orchestrator/event_handlers_streaming.go`
- `apps/backend/internal/orchestrator/launch_retry.go`
- `apps/backend/internal/orchestrator/launch_retry_test.go`
- `apps/backend/internal/orchestrator/task_operations_resume_cancellation_test.go`
- `apps/backend/internal/orchestrator/transient_retry_clock.go`
- `apps/backend/internal/orchestrator/executor/executor_execute.go`
- `apps/backend/internal/orchestrator/executor/executor_resume.go`
- `apps/backend/internal/orchestrator/executor/launch_failure.go`
- `apps/backend/internal/orchestrator/service.go`
- `apps/web/lib/services/session-recovery-service.ts`
- `apps/web/hooks/domains/session/use-session-resumption.ts`
- `apps/web/hooks/domains/session/use-session-resumption.navigation.test.ts`
- `apps/web/hooks/domains/session/use-session-resumption-manual-recovery.test.ts`
- `apps/web/hooks/domains/session/use-session-resumption-operations.ts`
- `apps/web/components/task/chat/session-bootstrap-recovery-card.tsx`
- `apps/web/components/task/chat/session-bootstrap-recovery-card.test.tsx`
- `apps/web/components/task/chat/session-bootstrap-recovery-content.tsx`
- `apps/web/src/locales/*/task.json`
- `apps/web/e2e/helpers/native-resume-notice.ts`
- `apps/web/e2e/tests/session/{mobile-,}durable-stream-recovery.spec.ts`

## Dependencies

01-cursor-status, 02-quiet-ack, 03-resume and 04-workspace-stop.
Design A is selected. Reuse the cause and action checks from 03.

## Risks

A stale timer or post-failure worker could start a second owner. Count
attempts at the launch boundary even when UI state looks correct.

## Parallelism

`sequential`

## Inputs

[Requirements](../../specs/platform/requirements/delivery-backlog-resume.md),
[design](../../specs/platform/system-design/delivery-backlog-resume.md)
and [Agents recovery](../../specs/agents/requirements/session-recovery-failures.md).

## Results

Focused Go checks passed for typed retry disposition, retry success on the second attempt with a persisted marker, the three-minute bound and stale Cancel rejection. Type checking and 88 focused frontend tests passed. The locale catalogs passed the i18n checks. The Slim bar browser scenario
passed in Chromium and mobile Chrome. The first mobile run lost its menu
before item selection. The rerun passed with a non-modal menu and touch
controls. Browser coverage injects status transitions to check presentation
and draft behavior. The Go tests exercise the retry round separately.

Review found that the second try was always refused as already running when the
real executor was used. `startup_recovery_round_ownership_test.go` now covers
relaunch, queued work, Stop, superseded attempts, explicit recovery, restart
and exhaustion through the real executor.

The phone menu failure recurred in 3 of 8 runs. The tap that opened the sheet
also selected Start fresh session under the finger. The menu now opens on the
completed tap, and the phone scenario passed 20 consecutive runs.

Recovery after Stop or container exit checks the retained execution before
relaunch. A failed round preserves the primary session. A join verifies the
saved conversation before and after the readiness wait. Cancellation or
deadline expiry after a join leaves the live agent attached and able to
deliver replies.

On `31c8f2f96b49`, the focused Go race checks passed in the orchestrator and
executor packages. All ten managed browser cases passed with one shard and
retries disabled. Five desktop and three phone cases covered wake holds,
primary removal, read-only recovery and inspection contention. Docker and
remote Docker each passed their retained-session recovery case.
