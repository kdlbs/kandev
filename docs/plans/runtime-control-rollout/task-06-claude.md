---
id: "06-claude"
specification_version: 1
title: "Withdraw Claude concurrent input experiments"
status: in_progress
wave: 6
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-PLATFORM-ROLLOUT-006
acceptance_criteria:
  - AC-PLATFORM-ROLLOUT-006.1
  - AC-PLATFORM-ROLLOUT-006.2
system_design:
  - ../../specs/platform/system-design/runtime-control-rollout.md
---

# Withdraw Claude concurrent input experiments

## Summary

Withdraw both Claude delivery experiments. Preserve the current disabled behavior and unrelated background-work, queue, cancellation and protocol contracts.

## Scope and exclusions

Apply both Claude key and environment retirements from the manifest. Remove experimental admission, dedicated forwarding, branches and flag-only tests after tracing callers. Audit steer.go, turn_activity.go, activity serialization, agentctl gates and negotiated promptQueueing. Retain shared queue drains, job accounting, Stop ownership, prompt generation, transport negotiation and independently used mechanisms. Keep parked_projection_no_flag_test.go and its web counterpart as independence guards. Remove enable-only metadata assertions. Replace steer-only test cases with ordinary queue regressions. If a file becomes obsolete declare it deleted in the scenario manifest. Preserve mock fixtures used by other tests.

At implementation deprecate mid-turn-steering.md, replace background-work-liveness AC .6–.8 and legacy exceptions, reconcile explicit-turn-steering.md and agentctl/ADAPTERS.md, and record the ADR changes listed in the plan. Document supports_steering in docs/public/websocket-api.md with unchanged optional false semantics. No new wire version, native steering work or change to other providers.

### Existing chat specs

Remove all obsolete env setup and feature discovery expectations. Keep stale keys only in isolated upgrade tests.

- mid-turn-steering.spec.ts removes immediate, folded and deferred steer cases. Keep ordinary queueing with and without advertisement and FIFO behind earlier input.
- mid-turn-attachment.spec.ts verifies one queued attachment delivered once after completion.
- busy-signal.spec.ts and mobile-busy-signal.spec.ts retain held-open and reload cases. Replace immediate handoff expectations with queued input while running, then a promptable settled session with detached work.
- cancel-turn-availability.spec.ts and mobile-cancel-turn-availability.spec.ts use a running turn with queued input. Verify direct cancel and background accounting without steering.
- quick-chat-cancel-palette.spec.ts and mobile-quick-chat-cancel-palette.spec.ts preserve Quick Chat cancel and underlying task isolation without concurrent dispatch.
- mobile-oversized-user-message.spec.ts drops only the force-off setup and retains queue preview, size, download and touch assertions.

## Acceptance

- AC-PLATFORM-ROLLOUT-006.1 No concurrent send. FIFO once on normal completion, no lost attachments or stale drain after Stop. Settled input works with detached jobs
- AC-PLATFORM-ROLLOUT-006.2 No old cards or boot keys. Old writes rejected. Steering false or omitted, counts and inspection correct. No change to other session

## ASCII UI preview

### UI-06 — Withdraw Claude concurrent input experiments

AC-PLATFORM-ROLLOUT-006.1 and AC-PLATFORM-ROLLOUT-006.2. Desktop and phone use one scrolling column. Preserve wrapping, keyboard focus and touch actions. Removed cards have no placeholder. Labels illustrate the required state order.

```text
Task or Quick Chat > Running   [Cancel]
Queued (1) > Message + attachment
Settled > Send     Background jobs > Inspect
```

[Combined preview](plan.md#ascii-ui-preview)

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/profiles/profiles.yaml",
    "apps/backend/internal/profiles/profiles_test.go",
    "apps/backend/internal/common/config/config.go",
    "apps/backend/internal/common/config/catalog.go",
    "apps/backend/internal/common/config/catalog_test.go",
    "apps/backend/internal/common/config/config_test.go",
    "apps/backend/internal/runtimeflags/registry.go",
    "apps/backend/internal/runtimeflags/registry_test.go",
    "apps/backend/internal/runtimeflags/config_test.go",
    "apps/backend/internal/backendapp/orchestrator.go",
    "apps/backend/internal/orchestrator/service.go",
    "apps/web/lib/state/slices/features/types.ts",
    "apps/web/lib/state/slices/features/features-contract.test.ts",
    "apps/backend/internal/orchestrator/turn_activity.go",
    "apps/backend/internal/orchestrator/steer_test.go",
    "apps/backend/internal/orchestrator/parked_projection_no_flag_test.go",
    "apps/backend/internal/orchestrator/event_handlers_streaming.go",
    "apps/backend/internal/task/dto/dto.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/prompt_queueing_test.go",
    "apps/backend/internal/agent/runtime/agentctl/prompt_wire_test.go",
    "apps/web/lib/ui/parked-projection-no-flag.test.ts",
    "apps/web/e2e/tests/chat/mid-turn-steering.spec.ts",
    "apps/web/e2e/tests/chat/mid-turn-attachment.spec.ts",
    "apps/web/e2e/tests/chat/busy-signal.spec.ts",
    "apps/web/e2e/tests/chat/cancel-turn-availability.spec.ts",
    "apps/web/e2e/tests/chat/quick-chat-cancel-palette.spec.ts",
    "apps/web/e2e/tests/chat/mobile-busy-signal.spec.ts",
    "apps/web/e2e/tests/chat/mobile-cancel-turn-availability.spec.ts",
    "apps/web/e2e/tests/chat/mobile-quick-chat-cancel-palette.spec.ts",
    "apps/web/e2e/tests/chat/mobile-oversized-user-message.spec.ts"
  ],
  "deleted": [
    "apps/backend/internal/orchestrator/steer.go"
  ],
  "scenarios": [
    {
      "id": "queue-only",
      "ac": [
        "AC-PLATFORM-ROLLOUT-006.1"
      ],
      "owner": "06-claude",
      "setup": "Running Claude ACP mock, promptQueueing true then false, foreground yield with live work",
      "action": "Submit text and attachment, force direct concurrent request, reload, finish normally. Repeat with Stop and cancellation",
      "expected": "No concurrent send. FIFO once on normal completion, no lost attachments or stale drain after Stop. Settled input works with detached jobs",
      "check": "Convert steer_test.go to TestRunningClaudeQueuesInput. Correlate transport calls and message IDs with mid-turn, busy and cancel suites.",
      "surfaces": [
        "desktop/running",
        "desktop/queued",
        "desktop/settled",
        "phone/running",
        "phone/queued",
        "phone/settled"
      ]
    },
    {
      "id": "retired-claude",
      "ac": [
        "AC-PLATFORM-ROLLOUT-006.2"
      ],
      "owner": "06-claude",
      "setup": "Upgrade with both former settings true in database and environment. Include a second non-Claude session",
      "action": "Restart, inspect feature and session responses, attempt stale writes, reconnect during background work and exercise Quick Chat cancel",
      "expected": "No old cards or boot keys. Old writes rejected. Steering false or omitted, counts and inspection correct. No change to other session",
      "check": "Extend registry and DTO tests, parked projection tests, Quick Chat and mobile oversized cases. Record WS and HTTP fields plus desktop and phone screenshots.",
      "surfaces": [
        "desktop/settings",
        "desktop/reconnect",
        "desktop/cancel",
        "phone/settings",
        "phone/reconnect",
        "phone/cancel"
      ]
    }
  ]
}
```

## Verification

An experimental handler might own a shared completion gate. Force completion during attachment preparation, then Stop, reconnect and reload. Require no lost successor, duplicate or concurrent provider prompt. Run from root after manifest setup. Use the existing registry collision and completeness tests and check all three profiles, former true and false overrides, direct API writes and desktop and phone discovery. Record before and after results, scenario captures and release notes in Results. Update the scenario inputs for any new fixtures before recording evidence.

```bash
set -e
(cd apps/backend && go test -trimpath ./internal/runtimeflags ./internal/common/config ./internal/profiles)
(cd apps/backend && go test -trimpath ./internal/orchestrator ./internal/task/dto ./internal/agent/runtime/lifecycle ./internal/agentctl/server/adapter/transport/acp -run 'Steer|RunningClaude|Queue|Parked|Background|Foreground|Cancel')
(cd apps && pnpm --filter @kandev/web test -- lib/state/slices/features/features-contract.test.ts lib/ui/parked-projection-no-flag.test.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/chat/mid-turn-steering.spec.ts tests/chat/mid-turn-attachment.spec.ts tests/chat/busy-signal.spec.ts tests/chat/cancel-turn-availability.spec.ts tests/chat/quick-chat-cancel-palette.spec.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --project mobile-chrome tests/chat/mobile-busy-signal.spec.ts tests/chat/mobile-cancel-turn-availability.spec.ts tests/chat/mobile-quick-chat-cancel-palette.spec.ts tests/chat/mobile-oversized-user-message.spec.ts)
git diff --check
```

## Files likely touched

See scenario inputs and the [upgrade notes](plan.md#upgrade-notes-for-orders-02-05-and-06). Update affected localizations and public guides.

## Dependencies

None within this package. Serialize shared registry and profile edits.

## Risks

An experimental handler might own a shared completion gate. Force completion during attachment preparation, then Stop, reconnect and reload. Require no lost successor, duplicate or concurrent provider prompt.

## Parallelism

sequential

## Inputs

[Requirements](../../specs/platform/requirements/runtime-control-rollout.md) and [design](../../specs/platform/system-design/runtime-control-rollout.md).

## Resume

```json
{
  "progress": "Completed withdrawal of the Claude concurrent-input experiments and flag identities, converted queue/steer tests to the real admission path, and updated specs/ADRs/guides. Linked browser specs now pass locally; release evidence is still open.",
  "files": "Retired Claude flags and forwarding paths, real queue admission/cancel/drain regressions, updated lifecycle/ACP/DTO tests, specs/ADRs/guides and rewritten desktop/phone chat specs recorded in Scenarios inputs; orchestrator/steer.go is declared deleted.",
  "evidence": "Focused Go and web checks passed. Rebased onto origin/main 4efa800ddc; local browser runs on 2026-12-30, repeated after the rebase: mid-turn queueing, attachment, busy, cancel and Quick Chat specs passed in chromium, and busy, cancel, Quick Chat and oversized-message specs passed in mobile-chrome. No surface captures, production-profile pilot or version 1 receipt is recorded, and these runs do not prove every scenario variant.",
  "remaining": "Production-profile pilot with both former settings saved and set in the environment; a reviewed capture for every surface; version 1 receipts.",
  "next": "Run the disposable production-profile pilot, map each scenario surface to a reviewed capture, retain proof files in an allowed location, then write version 1 Results receipts.",
  "code_complete": true
}
```

## Results

Retired both `features.claudeBackgroundPromptHandoff` / `KANDEV_FEATURES_CLAUDE_BACKGROUND_PROMPT_HANDOFF` and `features.claudeMidTurnSteering` / `KANDEV_FEATURES_CLAUDE_MID_TURN_STEERING` with append-only retired identities. Removed the experimental admission hooks, `SteerTask` API, lifecycle/executor/agentctl steer forwarding, `SteerablePrompter`/`PromptSteer` adapter surface and ACP prompt-gate handoff; the agentctl prompt route is serialized through ordinary `Prompt` and legacy `steer` wire input is ignored. `promptQueueing` negotiation remains for capability reporting only. Running input queues FIFO, drains once on completion, and settled sessions with detached work stay promptable; background accounting, cancellation, durable submissions, prompt generation and generation fencing remain.

Converted steer-only tests into ordinary queue/fixture regressions (`orchestrator/steer_test.go`, `prompt_queueing_test.go`, `prompt_wire_test.go`, updated lifecycle/ACP/DTO tests) and rewrote the specified desktop and phone E2E specs to remove retired flag setup and verify queueing, cancellation, reload and detached-work behavior without steering. Updated ADRs, deprecation status on `mid-turn-steering.md`, background-work-liveness requirements/design, explicit-turn-steering boundaries, `agentctl/ADAPTERS.md` and public guides.

Focused checks passed: profiles/runtimeflags/config/settings/runtime/dynamic/routing/task-dto Go tests, orchestrator/executor/task-handler/backendapp targeted tests, lifecycle/ACP/agentctl/API package suites, web typecheck/lint/i18n, spec and public docs validation, `git diff --check`. The linked browser specs passed locally on 2026-12-30. The disposable-installation pilot is still required before release credit.
