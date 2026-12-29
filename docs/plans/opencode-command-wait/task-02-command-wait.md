---
id: "02-command-wait"
specification_version: 1
title: "Project and recover command waits"
status: done
wave: 2
depends_on: ["01-shell-evidence"]
plan: plan.md
requirements:
  - REQ-DW-COMMAND-001
acceptance_criteria:
  - AC-DW-COMMAND-001.1
  - AC-DW-COMMAND-001.2
  - AC-DW-COMMAND-001.3
  - AC-DW-COMMAND-001.4
  - AC-DW-COMMAND-001.5
system_design:
  - ../../specs/disambiguate-waiting/system-design/command-wait.md
---

# Task 02: Project and recover command waits

## Summary

Ordered and replayed events converge across restart with no prompt, workflow move, repeated deadline or successor mutation.

## In scope

Persist scoped observations and deadlines on both databases, reconcile on
rebind, and publish the optional session reason with parked revisions.
Apply real input precedence, localize all locales, update public guidance,
and extend the mock agent and both existing browser journeys.

## Out of scope

General turn notification policy, command replay and new provider controls.

## Acceptance

1. Ordered and replayed events converge across restart with no prompt,
   workflow move, repeated deadline or successor mutation.
2. Users can inspect active, uncertain and terminal states on both layouts
   without losing real questions or seeing shell secrets.

## ASCII UI preview

UI-01, selected session above the composer, desktop popover and phone drawer.
AC-DW-COMMAND-001.2 through .5, verified by command-journey.

```text
Desktop popover and phone drawer
Active     [Waiting for command (2)]   Elapsed 12m   Last confirmed at 10:28
Mixed      [Waiting for command (1)]   Failed 1
Grace      [Waiting for OpenCode to resume]    Completed 1   Failed 1
Expired    [Check command results]             [Background history]
Lost       [Command status unconfirmed]        [Background history]
```

Rows illustrate alternate states. Keep the trigger fixed above input and
details scrollable inside the existing popover or drawer. Wrap the same
recovery text on phone. Questions replace the wait and retain their actions.
Clear on resume or stop. Reuse localized controls and focus return. Order
and accessible status are required, spacing and sample times illustrative.
See the [combined preview](plan.md#ascii-ui-preview).
## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/cmd/mock-agent/opencode_background_fixture.go",
    "apps/backend/internal/agent/agents/managed_npm_runtime_versions.json",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_tools.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/opencode_background.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/opencode_background_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/opencode_plugin_claims.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/opencode_plugin_claims_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/opencode_scheduled_ownership_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/tools.go",
    "apps/backend/internal/agentctl/server/opencodeplugin/assets/artifact.json",
    "apps/backend/internal/agentctl/server/opencodeplugin/assets/index.mjs",
    "apps/backend/internal/agentctl/server/opencodeplugin/command_wait.go",
    "apps/backend/internal/agentctl/server/opencodeplugin/host.go",
    "apps/backend/internal/agentctl/server/opencodeplugin/host_test.go",
    "apps/backend/internal/agentctl/server/opencodeplugin/protocol.go",
    "apps/backend/internal/agentctl/server/opencodeplugin/registry.go",
    "apps/backend/internal/agentctl/server/process/opencode_plugin_delivery.go",
    "apps/backend/internal/agentctl/server/process/opencode_plugin_delivery_test.go",
    "apps/backend/internal/agentctl/types/streams/background_work_contract.go",
    "apps/backend/internal/backendapp/e2e_command_wait.go",
    "apps/backend/internal/backendapp/e2e_reset.go",
    "apps/backend/internal/orchestrator/agent_permissions.go",
    "apps/backend/internal/orchestrator/command_wait.go",
    "apps/backend/internal/orchestrator/command_wait_test.go",
    "apps/backend/internal/orchestrator/event_handlers_background_work.go",
    "apps/backend/internal/orchestrator/event_handlers_clarification.go",
    "apps/backend/internal/orchestrator/event_handlers_clarification_pause.go",
    "apps/backend/internal/orchestrator/event_handlers_context_permission.go",
    "apps/backend/internal/orchestrator/event_handlers_streaming.go",
    "apps/backend/internal/orchestrator/event_handlers_workflow.go",
    "apps/backend/internal/orchestrator/idle_session_reaper.go",
    "apps/backend/internal/orchestrator/parked_projection.go",
    "apps/backend/internal/orchestrator/parked_projection_turn_finished_ordering_test.go",
    "apps/backend/internal/orchestrator/service.go",
    "apps/backend/internal/orchestrator/task_operations.go",
    "apps/backend/internal/task/dto/dto.go",
    "apps/backend/internal/task/dto/parked_projection.go",
    "apps/backend/internal/task/models/background_work.go",
    "apps/backend/internal/task/models/command_wait.go",
    "apps/backend/internal/task/repository/sqlite/background_work.go",
    "apps/backend/internal/task/repository/sqlite/background_work_evidence_test.go",
    "apps/backend/internal/task/repository/sqlite/command_wait.go",
    "apps/backend/internal/task/repository/sqlite/step_transitions.go",
    "apps/backend/internal/task/service/background_work.go",
    "apps/backend/internal/task/service/command_wait.go",
    "apps/backend/internal/task/service/command_wait_test.go",
    "apps/backend/internal/task/service/parked_projection.go",
    "apps/packages/opencode-plugin/README.md",
    "apps/packages/opencode-plugin/src/behaviors/automatic-control.ts",
    "apps/packages/opencode-plugin/src/behaviors/registry.ts",
    "apps/packages/opencode-plugin/src/behaviors/scheduled-turns.ts",
    "apps/packages/opencode-plugin/src/behaviors/shell-outcomes.ts",
    "apps/packages/opencode-plugin/src/behaviors/types.ts",
    "apps/packages/opencode-plugin/src/core/core.ts",
    "apps/packages/opencode-plugin/src/protocol.ts",
    "apps/packages/opencode-plugin/test/conformance.test.mjs",
    "apps/packages/opencode-plugin/test/helpers/command-wait.mjs",
    "apps/packages/opencode-plugin/test/shell-outcomes.test.mjs",
    "apps/web/components/task/chat/background-work/background-work-chip.tsx",
    "apps/web/components/task/chat/background-work/command-wait.tsx",
    "apps/web/components/task/chat/chat-status-bar.tsx",
    "apps/web/e2e/helpers/command-wait.ts",
    "apps/web/e2e/tests/task/mobile-opencode-background-work.spec.ts",
    "apps/web/e2e/tests/task/opencode-background-work.spec.ts",
    "apps/web/lib/state/slices/session/session-merge.ts",
    "apps/web/lib/state/slices/session/session-slice.upsert.test.ts",
    "apps/web/lib/types/http.ts",
    "apps/web/lib/types/session-events.ts",
    "apps/web/lib/ui/state-icons.tsx",
    "apps/web/lib/ws/handlers/session-activity.ts",
    "apps/web/src/locales/en/task.json",
    "apps/web/src/locales/fr/task.json",
    "apps/web/src/locales/ja/task.json",
    "apps/web/src/locales/ko/task.json",
    "apps/web/src/locales/pseudo/task.json",
    "apps/web/src/locales/pt-pt/task.json",
    "apps/web/src/locales/zh-cn/task.json",
    "apps/web/src/locales/zh-hk/task.json",
    "apps/web/src/locales/zh-tw/task.json",
    "docs/decisions/2026-12-29-opencode-command-waits.md",
    "docs/public/agents-and-profiles.md",
    "docs/specs/agents/requirements/opencode-kandev-plugin.md",
    "docs/specs/agents/system-design/background-work-opencode.md",
    "docs/specs/agents/system-design/opencode-kandev-plugin.md",
    "docs/specs/disambiguate-waiting/README.md"
  ],
  "scenarios": [
    {
      "id": "ordering",
      "ac": [
        "AC-DW-COMMAND-001.2",
        "AC-DW-COMMAND-001.3",
        "AC-DW-COMMAND-001.4",
        "AC-DW-COMMAND-001.5"
      ],
      "owner": "02-command-wait",
      "setup": "Fake clock, existing and fresh stores, two jobs and sibling session",
      "action": "Deliver success before turn end, delayed failure and cancellation twice. Restart services at 59s, race resume, manual send, question, stop and step replacement against expiry. Carry unfinished jobs across entries and verify early exits in the completion transaction. Replay stale claims.",
      "expected": "Read back one settlement per run and unchanged sibling. Advice only at 60s without resume or supersession. No added prompts, moves or input alerts. Real requests still alert.",
      "check": "Inspect TestCommandWaitLifecycle and TestCommandWaitRecovery database, timer, notification and dispatch assertions plus existing ordering regression.",
      "surfaces": [],
      "cadence": "early",
      "risk": "high"
    },
    {
      "id": "command-journey",
      "ac": [
        "AC-DW-COMMAND-001.1",
        "AC-DW-COMMAND-001.2",
        "AC-DW-COMMAND-001.3",
        "AC-DW-COMMAND-001.4",
        "AC-DW-COMMAND-001.5"
      ],
      "owner": "02-command-wait",
      "setup": "Script timeout, explicit shell, unsupported control and sentinel secret in desktop 1280x800 and phone 390x844 sessions",
      "action": "Open details, reload mid-build, disconnect, restore, finish, delay resume past grace, inspect History, then resume. Hold the first turn open in In Progress, publish live before completion, then check Review, manual send, fresh snapshot, question and stop.",
      "expected": "Correct active count and timing, uncertainty on loss, outcome then guidance, clear on takeover. No duplicate command or leaked sentinel in new UI. Genuine question remains actionable.",
      "check": "Inspect both Playwright runs, session API readback, prompt count and per-state captures. Review focus return, touch clearance, text wrapping, simplicity and visual quality.",
      "surfaces": [
        "desktop/active",
        "desktop/details",
        "desktop/unknown",
        "desktop/grace",
        "desktop/recovery",
        "desktop/question",
        "desktop/cleared",
        "desktop/unsupported",
        "phone/active",
        "phone/details",
        "phone/unknown",
        "phone/grace",
        "phone/recovery",
        "phone/question",
        "phone/cleared",
        "phone/unsupported"
      ],
      "cadence": "integrated",
      "risk": "standard"
    }
  ]
}
```

## Verification

Run the early scenario first. Set KANDEV_TEST_POSTGRES_DSN to an isolated test database and require both TestCommandWaitRecovery subtests to execute. The mock ACP binary supplies tool frames. Its E2E-only route injects plugin observations at the agent stream boundary. The packaged probe independently verifies native delivery. Retain private logs and sanitized assertions
for each scenario, including failing controls and actual executed test names.
Expand inputs to include all changed dependencies before collecting proof.

```bash
(cd apps/backend && go test -v -trimpath -tags fts5 -run 'TestCommandWait|TestHandleCompleteStreamEvent_TurnCompletedPrecedesParkedEvent' ./internal/orchestrator ./internal/task/repository/sqlite ./internal/task/service ./internal/task/dto)
(cd apps/web && pnpm exec vitest run lib/state/slices/session/session-slice.upsert.test.ts && pnpm run typecheck && pnpm run i18n:check)
scripts/run-quiet e2e --summary -- bash -c 'cd apps/web && pnpm e2e:run --host --project chromium e2e/tests/task/opencode-background-work.spec.ts'
scripts/run-quiet e2e --summary -- bash -c 'cd apps/web && pnpm e2e:run --host --project mobile-chrome e2e/tests/task/mobile-opencode-background-work.spec.ts'
```

## Files likely touched

See the scenario input list for source, fixture and test paths.

## Dependencies

01-shell-evidence provides qualified facts.

## Risks

A stale timer can solicit a second build after resume. Check persisted deadlines and actual prompt counts.

## Parallelism

Sequential.

## Inputs

[Command wait requirements](../../specs/disambiguate-waiting/requirements/command-wait.md)
and [design](../../specs/disambiguate-waiting/system-design/command-wait.md).

## Results

The initial Go checks exposed missing persistence and reducer support.
The ownership regression accepted a reused identity on another turn before
the turn check was added. The web regression exercised clearing the command
reason across parked revisions. TestCommandWaitRecovery ran against SQLite
and a local PostgreSQL database with KANDEV_TEST_POSTGRES_DSN set.

The first desktop journey left History selected across reload. A later
takeover check exposed the mock sending the successor's turn on a late
exit. The journey returns to chat before reload and the fixture now retains
the original turn. Both layouts exercise timeout and explicit jobs, loss,
reconfirmation, mixed outcomes, the full idle grace period, inspection,
exact consumption, manual continuation, stop and clarification precedence.
The mock sends ACP frames and the test route supplies plugin observations
at the stream boundary. Task 01 separately verifies the native plugin.
Existing turn-finished subscriptions remain independent of input attention.


The previous takeover run used a one-step workflow after the seeded
Review step exposed a failure. This masked the failure to carry an
unfinished shell through ordinary turn transitions. The latest run uses
the seeded workflow and supersedes that interpretation. Confirmations after
a manual takeover remain insufficient until a new idle snapshot arrives.
The reaper protects live work and bounds lost or awaiting work by the
original deadline. Storage failures retain the previous projection and
reschedule independently of the caller. The two database engines exclude
retired history from recovery.


The new unit regression initially lost idle-reaper protection on the first
entry change. Both databases now preserve an early exit's original deadline
through its verified turn move. The default browser workflow persists a
live timeout shell in In Progress before releasing the prompt, verifies
the wait in Review and exercises the manual round trip. A renewal alone
cannot reopen a manual wait. A fresh idle snapshot restores it.

The session summary omits shell identities. If there are more running
shells than active commands, subtract only the active count from the
additional jobs label and retain all running rows for inspection.

```json
[
  {
    "id": "ordering",
    "attempt": 1,
    "revision": "1344827998eebb0c8d4360f71a19260f4f443616 with workspace changes",
    "digest": "a8a31111d39aa7e9e462d01ba47b83a934ba1777311a3d9fa5ee2f126a30e863",
    "observed": "Both database upgrades and round trips ran. Restart, original turn ownership, terminal replay, deadlines, parked projection and session merge checks passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/6032/attempt2/red-back",
      "~/.cache/kdev-control/runs/6032/attempt2/fence-red",
      "~/.cache/kdev-control/runs/6032/attempt2/stable/backend-final",
      "~/.cache/kdev-control/runs/6032/attempt2/stable/web",
      "~/.cache/kdev-control/runs/6032/attempt2/red-web",
      "~/.cache/kdev-control/runs/6032/attempt2/stable/agent"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/6032/attempt2/red-back": "fd7661fc3e886be7854be95a9a58c85122c6a7a0e053ef78cf6b657b41efb787",
      "~/.cache/kdev-control/runs/6032/attempt2/fence-red": "a854d549545e032da6f655b9b9dc399ddd543f7b357e15d6c81c79359d05f932",
      "~/.cache/kdev-control/runs/6032/attempt2/stable/backend-final": "5cad933a64f7820384c6f5e7e3d6209ab38804acc11e0d17514aca63a8283221",
      "~/.cache/kdev-control/runs/6032/attempt2/stable/web": "8bb7d81e2377984129e945286047362fe53066a97e35c264c875569a590f8373",
      "~/.cache/kdev-control/runs/6032/attempt2/red-web": "d464d1f62cf3198d2809f19ec15d0d8ceb13976b60529fbcd5a8b1aa25c5289a",
      "~/.cache/kdev-control/runs/6032/attempt2/stable/agent": "40f8483fc005fad82acd130df79d4bce1c45658e3f07aa5dfe3270f60f912335"
    },
    "verdict": "pass"
  },
  {
    "id": "command-journey",
    "attempt": 1,
    "revision": "1344827998eebb0c8d4360f71a19260f4f443616 with workspace changes",
    "digest": "a8a31111d39aa7e9e462d01ba47b83a934ba1777311a3d9fa5ee2f126a30e863",
    "observed": "Five desktop and four phone checks passed. Both layouts retained the open details through loss and grace expiry. Inspection showed completed and failed jobs. Delivery cleared the reason across reload. The desktop database retained one user message and one turn on the same step across expiry.",
    "evidence": [
      "~/.cache/kdev-control/runs/6032/attempt2/stable/desktop.log",
      "~/.cache/kdev-control/runs/6032/attempt2/stable/phone.log",
      "~/.cache/kdev-control/runs/6032/attempt2/stable/desktop-raw",
      "~/.cache/kdev-control/runs/6032/attempt2/stable/phone-raw",
      "~/.cache/kdev-control/runs/6032/attempt2/stable/count-grace",
      "~/.cache/kdev-control/runs/6032/attempt2/stable/count-recovery",
      "~/.cache/kdev-control/runs/6032/attempt2/stable/types-final",
      "~/.cache/kdev-control/runs/6032/attempt2/stable/lint-final",
      "~/.cache/kdev-control/runs/6032/attempt2/stable/i18n",
      "~/.cache/kdev-control/runs/6032/attempt2/e1",
      "~/.cache/kdev-control/runs/6032/attempt2/e3",
      "~/.cache/kdev-control/runs/6032/attempt2/stable/interrupted",
      "~/.cache/kdev-control/runs/6032/attempt2/spec",
      "~/.cache/kdev-control/runs/6032/attempt2/listdocs",
      "~/.cache/kdev-control/runs/6032/attempt2/docs",
      "~/.cache/kdev-control/runs/6032/attempt2/docs-test"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/6032/attempt2/stable/desktop.log": "6474a56e61e9de14a988891ba4086c6b3dd68abf70b4a68b744e6e75ce6d40ac",
      "~/.cache/kdev-control/runs/6032/attempt2/stable/phone.log": "30e52e7307388dc98937b852216904a2822b4e15a217de7efbfef2e4ea2d66f1",
      "~/.cache/kdev-control/runs/6032/attempt2/stable/desktop-raw": "87c3b455c189312b2815a19cd7fb0e80f1681e37857ef681b2c874907de10ad4",
      "~/.cache/kdev-control/runs/6032/attempt2/stable/phone-raw": "601e1d46e8d1d987a8adb21fe1b242e9dc78d90fcd1d701250116cf4897ae075",
      "~/.cache/kdev-control/runs/6032/attempt2/stable/count-grace": "b71c1d769aea46610fe53344678cd1e5ea271d4b3b6d9a5ade6665ee1f72af3c",
      "~/.cache/kdev-control/runs/6032/attempt2/stable/count-recovery": "6842474d7d0a0bb3a5d212ba82762eb7de779368dc145884571ae94b959fc5de",
      "~/.cache/kdev-control/runs/6032/attempt2/stable/types-final": "aeb332d2fff9d48f658fe11f7b3c7b6bc9fbf197d9cf4052246e01d4ea561fe9",
      "~/.cache/kdev-control/runs/6032/attempt2/stable/lint-final": "71ba5f600401e0d01e6acb10dc1f42178d767f03fdea1e312d35143b9e785055",
      "~/.cache/kdev-control/runs/6032/attempt2/stable/i18n": "7332bed1f652af5099be6e35a551c6eb25550e2f51cd3c567022d4b0ec656ac9",
      "~/.cache/kdev-control/runs/6032/attempt2/e1": "ed5e90cda4512cd2d6d339e192e18a2e3acf45ead4d52ab11b75eb2ee16fbda0",
      "~/.cache/kdev-control/runs/6032/attempt2/e3": "9ca285ddffd597ebee8c402e83eac2436646fddace53de84523a2bbbc1016e26",
      "~/.cache/kdev-control/runs/6032/attempt2/stable/interrupted": "8e7e9c7eff4377fb63b8c519dae8b2a0e7a12a21abffa61d8b07a8ce47919cf0",
      "~/.cache/kdev-control/runs/6032/attempt2/spec": "24ae7e9cee590624a3fb10ce2efa3e6675afbc288672128ed7c19611efecadce",
      "~/.cache/kdev-control/runs/6032/attempt2/listdocs": "1bbc5133f104c9fdfdc0bf0ce8a7d7bf018195704de93b24368c484c745e5345",
      "~/.cache/kdev-control/runs/6032/attempt2/docs": "ced9fe1bbd2692ad89ac17af81003d94a645fda32d01040f4e27df119ae9b968",
      "~/.cache/kdev-control/runs/6032/attempt2/docs-test": "b27c8bc13c1c8a792286bece29498b61a287d0755af3fb8f4caf9f1e7967ce91",
      "~/.cache/kdev-control/runs/6032/attempt2/desktop/active.png": "065479990e3e160195b023f32ac442a40874f7197e7e9d15dd823b56061f7afa",
      "~/.cache/kdev-control/runs/6032/attempt2/desktop/details.png": "e5a0d4f6f63872f1c36d71844adfd8fe65bacbf9c78d74e7e2087bdfcb0a1368",
      "~/.cache/kdev-control/runs/6032/attempt2/desktop/unknown.png": "f010116382fd6c719ff6958bfa1b275ae8e5266b200651c3ac21f3a898462955",
      "~/.cache/kdev-control/runs/6032/attempt2/desktop/grace.png": "591e993e727a388df7c317feb49e0a00b28d2a562b89d12f9afb87217e3ad2ba",
      "~/.cache/kdev-control/runs/6032/attempt2/desktop/recovery.png": "793f624cf4d607947b35460880ce36d2265e92af209b1bae56beb819e1d7c5e2",
      "~/.cache/kdev-control/runs/6032/attempt2/desktop/question.png": "8b6b7584e41eb49b3c1a69defd379656d7456946b2f0444f548433f9fb3a218f",
      "~/.cache/kdev-control/runs/6032/attempt2/desktop/cleared.png": "2f0d58f1d5e54b0bac089f8caf1c2f5d69963a055937edf60f90d62f982cf71d",
      "~/.cache/kdev-control/runs/6032/attempt2/desktop/unsupported.png": "1d1cdab5d28fd043f2acdacf42d2ea646efca15012532901232770a76033c8b3",
      "~/.cache/kdev-control/runs/6032/attempt2/phone/active.png": "ce3a9839f1781b30c6bb732f59368003ae9e468d188ff07e321106d47e851f53",
      "~/.cache/kdev-control/runs/6032/attempt2/phone/details.png": "66fc18eedfe9d6803eaa4cab6b02aa8964372692830bd9e52ba161f984a53365",
      "~/.cache/kdev-control/runs/6032/attempt2/phone/unknown.png": "77be55abe0e29c7f76d8e7eee2be20c9a04fb3caa9e86d1bd99d2c680fdfc345",
      "~/.cache/kdev-control/runs/6032/attempt2/phone/grace.png": "6e9594b8f655b3ed33173c054be560d1ad12c59e922bed31bcbf89ca33ada1b4",
      "~/.cache/kdev-control/runs/6032/attempt2/phone/recovery.png": "fdbf04c9197ed98848d230ccf91285694fcc01d89b117822b2137dd75aa980a2",
      "~/.cache/kdev-control/runs/6032/attempt2/phone/question.png": "78de68ea8bfcdd8d8b178aba0f3dddf4e514163973e29401dc3a6b9307bb2d00",
      "~/.cache/kdev-control/runs/6032/attempt2/phone/cleared.png": "7205c91fae93add75a723b4ff3d2b85e41a6c613f4d78704599060cb6ef91455",
      "~/.cache/kdev-control/runs/6032/attempt2/phone/unsupported.png": "e8db601199f77152f76fba53606a2e3820da692679e044f2b535701d3fe764d4"
    },
    "verdict": "pass",
    "review": {
      "desktop/active": {
        "capture": "~/.cache/kdev-control/runs/6032/attempt2/desktop/active.png",
        "simplicity_verdict": "pass",
        "simplicity": "One count represents both jobs above the composer.",
        "visual_verdict": "pass",
        "visual": "The label fits beside the existing controls without moving the editor."
      },
      "desktop/details": {
        "capture": "~/.cache/kdev-control/runs/6032/attempt2/desktop/details.png",
        "simplicity_verdict": "pass",
        "simplicity": "The popover groups duration and confirmation with one History action.",
        "visual_verdict": "pass",
        "visual": "The panel sits above its trigger and leaves the conversation readable."
      },
      "desktop/unknown": {
        "capture": "~/.cache/kdev-control/runs/6032/attempt2/desktop/unknown.png",
        "simplicity_verdict": "pass",
        "simplicity": "Unconfirmed work retains the known failure without a running count.",
        "visual_verdict": "pass",
        "visual": "The uncertainty label fits in both the panel and trigger."
      },
      "desktop/grace": {
        "capture": "~/.cache/kdev-control/runs/6032/attempt2/desktop/grace.png",
        "simplicity_verdict": "pass",
        "simplicity": "The open panel switches to provider resumption with both outcomes.",
        "visual_verdict": "pass",
        "visual": "The outcome totals fit on one line above History."
      },
      "desktop/recovery": {
        "capture": "~/.cache/kdev-control/runs/6032/attempt2/desktop/recovery.png",
        "simplicity_verdict": "pass",
        "simplicity": "The advice points to inspection before manual continuation.",
        "visual_verdict": "pass",
        "visual": "The expanded panel grows upward and keeps its button visible."
      },
      "desktop/question": {
        "capture": "~/.cache/kdev-control/runs/6032/attempt2/desktop/question.png",
        "simplicity_verdict": "pass",
        "simplicity": "The clarification has priority over the command reason.",
        "visual_verdict": "pass",
        "visual": "All database options and the custom answer field are unobstructed."
      },
      "desktop/cleared": {
        "capture": "~/.cache/kdev-control/runs/6032/attempt2/desktop/cleared.png",
        "simplicity_verdict": "pass",
        "simplicity": "Reload leaves the background tab available without a wait prompt.",
        "visual_verdict": "pass",
        "visual": "The composer row returns to its normal height and alignment."
      },
      "desktop/unsupported": {
        "capture": "~/.cache/kdev-control/runs/6032/attempt2/desktop/unsupported.png",
        "simplicity_verdict": "pass",
        "simplicity": "Launch-only evidence leaves chat in its ordinary state.",
        "visual_verdict": "pass",
        "visual": "The idle composer has no empty chip or overlapping controls."
      },
      "phone/active": {
        "capture": "~/.cache/kdev-control/runs/6032/attempt2/phone/active.png",
        "simplicity_verdict": "pass",
        "simplicity": "Both jobs share a single touch target beside Done.",
        "visual_verdict": "pass",
        "visual": "The count fits on one line at 390px with clearance from adjacent controls."
      },
      "phone/details": {
        "capture": "~/.cache/kdev-control/runs/6032/attempt2/phone/details.png",
        "simplicity_verdict": "pass",
        "simplicity": "The bottom drawer puts timing and History in one place.",
        "visual_verdict": "pass",
        "visual": "The dimmed backdrop separates the panel from the conversation."
      },
      "phone/unknown": {
        "capture": "~/.cache/kdev-control/runs/6032/attempt2/phone/unknown.png",
        "simplicity_verdict": "pass",
        "simplicity": "The drawer identifies unconfirmed status while retaining the failure.",
        "visual_verdict": "pass",
        "visual": "The complete status and summary fit above the bottom inset."
      },
      "phone/grace": {
        "capture": "~/.cache/kdev-control/runs/6032/attempt2/phone/grace.png",
        "simplicity_verdict": "pass",
        "simplicity": "Waiting for OpenCode replaces the count without closing details.",
        "visual_verdict": "pass",
        "visual": "The outcome line stays inside the drawer with room below for History."
      },
      "phone/recovery": {
        "capture": "~/.cache/kdev-control/runs/6032/attempt2/phone/recovery.png",
        "simplicity_verdict": "pass",
        "simplicity": "One instruction leads directly to inspection.",
        "visual_verdict": "pass",
        "visual": "The guidance wraps to two lines above a fully visible touch target."
      },
      "phone/question": {
        "capture": "~/.cache/kdev-control/runs/6032/attempt2/phone/question.png",
        "simplicity_verdict": "pass",
        "simplicity": "The real question keeps its three options and custom reply.",
        "visual_verdict": "pass",
        "visual": "The answer area sits above the queued input without a competing drawer."
      },
      "phone/cleared": {
        "capture": "~/.cache/kdev-control/runs/6032/attempt2/phone/cleared.png",
        "simplicity_verdict": "pass",
        "simplicity": "The user returns to the ordinary chat after reload.",
        "visual_verdict": "pass",
        "visual": "The action row and composer have no leftover modal backdrop."
      },
      "phone/unsupported": {
        "capture": "~/.cache/kdev-control/runs/6032/attempt2/phone/unsupported.png",
        "simplicity_verdict": "pass",
        "simplicity": "No status is inferred from the launch message alone.",
        "visual_verdict": "pass",
        "visual": "The compact toolbar retains its alignment without a wait label."
      }
    }
  },
  {
    "id": "ordering",
    "attempt": 2,
    "revision": "1344827998eebb0c8d4360f71a19260f4f443616 with workspace changes",
    "digest": "9f3d9aed1c3c90545942b7ebb7d44b9d2faa42acf09aa586caa6de491bef5c30",
    "observed": "Both database upgrades and round trips ran. Restart, original turn ownership, terminal replay, deadlines, parked projection and session merge checks passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/6032/attempt2/red-back",
      "~/.cache/kdev-control/runs/6032/attempt2/fence-red",
      "~/.cache/kdev-control/runs/6032/attempt2/stable/backend-final",
      "~/.cache/kdev-control/runs/6032/attempt2/stable/web",
      "~/.cache/kdev-control/runs/6032/attempt2/red-web",
      "~/.cache/kdev-control/runs/6032/attempt2/stable/agent",
      "~/.cache/kdev-control/runs/6032/attempt2/stable/spec-index",
      "~/.cache/kdev-control/runs/6032/attempt2/stable/spec-lint"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/6032/attempt2/red-back": "fd7661fc3e886be7854be95a9a58c85122c6a7a0e053ef78cf6b657b41efb787",
      "~/.cache/kdev-control/runs/6032/attempt2/fence-red": "a854d549545e032da6f655b9b9dc399ddd543f7b357e15d6c81c79359d05f932",
      "~/.cache/kdev-control/runs/6032/attempt2/stable/backend-final": "5cad933a64f7820384c6f5e7e3d6209ab38804acc11e0d17514aca63a8283221",
      "~/.cache/kdev-control/runs/6032/attempt2/stable/web": "8bb7d81e2377984129e945286047362fe53066a97e35c264c875569a590f8373",
      "~/.cache/kdev-control/runs/6032/attempt2/red-web": "d464d1f62cf3198d2809f19ec15d0d8ceb13976b60529fbcd5a8b1aa25c5289a",
      "~/.cache/kdev-control/runs/6032/attempt2/stable/agent": "40f8483fc005fad82acd130df79d4bce1c45658e3f07aa5dfe3270f60f912335",
      "~/.cache/kdev-control/runs/6032/attempt2/stable/spec-index": "1bbc5133f104c9fdfdc0bf0ce8a7d7bf018195704de93b24368c484c745e5345",
      "~/.cache/kdev-control/runs/6032/attempt2/stable/spec-lint": "24ae7e9cee590624a3fb10ce2efa3e6675afbc288672128ed7c19611efecadce"
    },
    "verdict": "pass",
    "resolution": "Declared the related ADR, plugin contracts and spec index. Revalidated the spec files and index. Verified the previous input digest before adding only these documentation paths. Reused the unchanged runtime checks and reviewed captures."
  },
  {
    "id": "command-journey",
    "attempt": 2,
    "revision": "1344827998eebb0c8d4360f71a19260f4f443616 with workspace changes",
    "digest": "9f3d9aed1c3c90545942b7ebb7d44b9d2faa42acf09aa586caa6de491bef5c30",
    "observed": "Five desktop and four phone checks passed. Both layouts retained the open details through loss and grace expiry. Inspection showed completed and failed jobs. Delivery cleared the reason across reload. The desktop database retained one user message and one turn on the same step across expiry.",
    "evidence": [
      "~/.cache/kdev-control/runs/6032/attempt2/stable/desktop.log",
      "~/.cache/kdev-control/runs/6032/attempt2/stable/phone.log",
      "~/.cache/kdev-control/runs/6032/attempt2/stable/desktop-raw",
      "~/.cache/kdev-control/runs/6032/attempt2/stable/phone-raw",
      "~/.cache/kdev-control/runs/6032/attempt2/stable/count-grace",
      "~/.cache/kdev-control/runs/6032/attempt2/stable/count-recovery",
      "~/.cache/kdev-control/runs/6032/attempt2/stable/types-final",
      "~/.cache/kdev-control/runs/6032/attempt2/stable/lint-final",
      "~/.cache/kdev-control/runs/6032/attempt2/stable/i18n",
      "~/.cache/kdev-control/runs/6032/attempt2/e1",
      "~/.cache/kdev-control/runs/6032/attempt2/e3",
      "~/.cache/kdev-control/runs/6032/attempt2/stable/interrupted",
      "~/.cache/kdev-control/runs/6032/attempt2/spec",
      "~/.cache/kdev-control/runs/6032/attempt2/listdocs",
      "~/.cache/kdev-control/runs/6032/attempt2/docs",
      "~/.cache/kdev-control/runs/6032/attempt2/docs-test",
      "~/.cache/kdev-control/runs/6032/attempt2/stable/spec-index",
      "~/.cache/kdev-control/runs/6032/attempt2/stable/spec-lint"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/6032/attempt2/stable/desktop.log": "6474a56e61e9de14a988891ba4086c6b3dd68abf70b4a68b744e6e75ce6d40ac",
      "~/.cache/kdev-control/runs/6032/attempt2/stable/phone.log": "30e52e7307388dc98937b852216904a2822b4e15a217de7efbfef2e4ea2d66f1",
      "~/.cache/kdev-control/runs/6032/attempt2/stable/desktop-raw": "87c3b455c189312b2815a19cd7fb0e80f1681e37857ef681b2c874907de10ad4",
      "~/.cache/kdev-control/runs/6032/attempt2/stable/phone-raw": "601e1d46e8d1d987a8adb21fe1b242e9dc78d90fcd1d701250116cf4897ae075",
      "~/.cache/kdev-control/runs/6032/attempt2/stable/count-grace": "b71c1d769aea46610fe53344678cd1e5ea271d4b3b6d9a5ade6665ee1f72af3c",
      "~/.cache/kdev-control/runs/6032/attempt2/stable/count-recovery": "6842474d7d0a0bb3a5d212ba82762eb7de779368dc145884571ae94b959fc5de",
      "~/.cache/kdev-control/runs/6032/attempt2/stable/types-final": "aeb332d2fff9d48f658fe11f7b3c7b6bc9fbf197d9cf4052246e01d4ea561fe9",
      "~/.cache/kdev-control/runs/6032/attempt2/stable/lint-final": "71ba5f600401e0d01e6acb10dc1f42178d767f03fdea1e312d35143b9e785055",
      "~/.cache/kdev-control/runs/6032/attempt2/stable/i18n": "7332bed1f652af5099be6e35a551c6eb25550e2f51cd3c567022d4b0ec656ac9",
      "~/.cache/kdev-control/runs/6032/attempt2/e1": "ed5e90cda4512cd2d6d339e192e18a2e3acf45ead4d52ab11b75eb2ee16fbda0",
      "~/.cache/kdev-control/runs/6032/attempt2/e3": "9ca285ddffd597ebee8c402e83eac2436646fddace53de84523a2bbbc1016e26",
      "~/.cache/kdev-control/runs/6032/attempt2/stable/interrupted": "8e7e9c7eff4377fb63b8c519dae8b2a0e7a12a21abffa61d8b07a8ce47919cf0",
      "~/.cache/kdev-control/runs/6032/attempt2/spec": "24ae7e9cee590624a3fb10ce2efa3e6675afbc288672128ed7c19611efecadce",
      "~/.cache/kdev-control/runs/6032/attempt2/listdocs": "1bbc5133f104c9fdfdc0bf0ce8a7d7bf018195704de93b24368c484c745e5345",
      "~/.cache/kdev-control/runs/6032/attempt2/docs": "ced9fe1bbd2692ad89ac17af81003d94a645fda32d01040f4e27df119ae9b968",
      "~/.cache/kdev-control/runs/6032/attempt2/docs-test": "b27c8bc13c1c8a792286bece29498b61a287d0755af3fb8f4caf9f1e7967ce91",
      "~/.cache/kdev-control/runs/6032/attempt2/desktop/active.png": "065479990e3e160195b023f32ac442a40874f7197e7e9d15dd823b56061f7afa",
      "~/.cache/kdev-control/runs/6032/attempt2/desktop/details.png": "e5a0d4f6f63872f1c36d71844adfd8fe65bacbf9c78d74e7e2087bdfcb0a1368",
      "~/.cache/kdev-control/runs/6032/attempt2/desktop/unknown.png": "f010116382fd6c719ff6958bfa1b275ae8e5266b200651c3ac21f3a898462955",
      "~/.cache/kdev-control/runs/6032/attempt2/desktop/grace.png": "591e993e727a388df7c317feb49e0a00b28d2a562b89d12f9afb87217e3ad2ba",
      "~/.cache/kdev-control/runs/6032/attempt2/desktop/recovery.png": "793f624cf4d607947b35460880ce36d2265e92af209b1bae56beb819e1d7c5e2",
      "~/.cache/kdev-control/runs/6032/attempt2/desktop/question.png": "8b6b7584e41eb49b3c1a69defd379656d7456946b2f0444f548433f9fb3a218f",
      "~/.cache/kdev-control/runs/6032/attempt2/desktop/cleared.png": "2f0d58f1d5e54b0bac089f8caf1c2f5d69963a055937edf60f90d62f982cf71d",
      "~/.cache/kdev-control/runs/6032/attempt2/desktop/unsupported.png": "1d1cdab5d28fd043f2acdacf42d2ea646efca15012532901232770a76033c8b3",
      "~/.cache/kdev-control/runs/6032/attempt2/phone/active.png": "ce3a9839f1781b30c6bb732f59368003ae9e468d188ff07e321106d47e851f53",
      "~/.cache/kdev-control/runs/6032/attempt2/phone/details.png": "66fc18eedfe9d6803eaa4cab6b02aa8964372692830bd9e52ba161f984a53365",
      "~/.cache/kdev-control/runs/6032/attempt2/phone/unknown.png": "77be55abe0e29c7f76d8e7eee2be20c9a04fb3caa9e86d1bd99d2c680fdfc345",
      "~/.cache/kdev-control/runs/6032/attempt2/phone/grace.png": "6e9594b8f655b3ed33173c054be560d1ad12c59e922bed31bcbf89ca33ada1b4",
      "~/.cache/kdev-control/runs/6032/attempt2/phone/recovery.png": "fdbf04c9197ed98848d230ccf91285694fcc01d89b117822b2137dd75aa980a2",
      "~/.cache/kdev-control/runs/6032/attempt2/phone/question.png": "78de68ea8bfcdd8d8b178aba0f3dddf4e514163973e29401dc3a6b9307bb2d00",
      "~/.cache/kdev-control/runs/6032/attempt2/phone/cleared.png": "7205c91fae93add75a723b4ff3d2b85e41a6c613f4d78704599060cb6ef91455",
      "~/.cache/kdev-control/runs/6032/attempt2/phone/unsupported.png": "e8db601199f77152f76fba53606a2e3820da692679e044f2b535701d3fe764d4",
      "~/.cache/kdev-control/runs/6032/attempt2/stable/spec-index": "1bbc5133f104c9fdfdc0bf0ce8a7d7bf018195704de93b24368c484c745e5345",
      "~/.cache/kdev-control/runs/6032/attempt2/stable/spec-lint": "24ae7e9cee590624a3fb10ce2efa3e6675afbc288672128ed7c19611efecadce"
    },
    "verdict": "pass",
    "review": {
      "desktop/active": {
        "capture": "~/.cache/kdev-control/runs/6032/attempt2/desktop/active.png",
        "simplicity_verdict": "pass",
        "simplicity": "One count represents both jobs above the composer.",
        "visual_verdict": "pass",
        "visual": "The label fits beside the existing controls without moving the editor."
      },
      "desktop/details": {
        "capture": "~/.cache/kdev-control/runs/6032/attempt2/desktop/details.png",
        "simplicity_verdict": "pass",
        "simplicity": "The popover groups duration and confirmation with one History action.",
        "visual_verdict": "pass",
        "visual": "The panel sits above its trigger and leaves the conversation readable."
      },
      "desktop/unknown": {
        "capture": "~/.cache/kdev-control/runs/6032/attempt2/desktop/unknown.png",
        "simplicity_verdict": "pass",
        "simplicity": "Unconfirmed work retains the known failure without a running count.",
        "visual_verdict": "pass",
        "visual": "The uncertainty label fits in both the panel and trigger."
      },
      "desktop/grace": {
        "capture": "~/.cache/kdev-control/runs/6032/attempt2/desktop/grace.png",
        "simplicity_verdict": "pass",
        "simplicity": "The open panel switches to provider resumption with both outcomes.",
        "visual_verdict": "pass",
        "visual": "The outcome totals fit on one line above History."
      },
      "desktop/recovery": {
        "capture": "~/.cache/kdev-control/runs/6032/attempt2/desktop/recovery.png",
        "simplicity_verdict": "pass",
        "simplicity": "The advice points to inspection before manual continuation.",
        "visual_verdict": "pass",
        "visual": "The expanded panel grows upward and keeps its button visible."
      },
      "desktop/question": {
        "capture": "~/.cache/kdev-control/runs/6032/attempt2/desktop/question.png",
        "simplicity_verdict": "pass",
        "simplicity": "The clarification has priority over the command reason.",
        "visual_verdict": "pass",
        "visual": "All database options and the custom answer field are unobstructed."
      },
      "desktop/cleared": {
        "capture": "~/.cache/kdev-control/runs/6032/attempt2/desktop/cleared.png",
        "simplicity_verdict": "pass",
        "simplicity": "Reload leaves the background tab available without a wait prompt.",
        "visual_verdict": "pass",
        "visual": "The composer row returns to its normal height and alignment."
      },
      "desktop/unsupported": {
        "capture": "~/.cache/kdev-control/runs/6032/attempt2/desktop/unsupported.png",
        "simplicity_verdict": "pass",
        "simplicity": "Launch-only evidence leaves chat in its ordinary state.",
        "visual_verdict": "pass",
        "visual": "The idle composer has no empty chip or overlapping controls."
      },
      "phone/active": {
        "capture": "~/.cache/kdev-control/runs/6032/attempt2/phone/active.png",
        "simplicity_verdict": "pass",
        "simplicity": "Both jobs share a single touch target beside Done.",
        "visual_verdict": "pass",
        "visual": "The count fits on one line at 390px with clearance from adjacent controls."
      },
      "phone/details": {
        "capture": "~/.cache/kdev-control/runs/6032/attempt2/phone/details.png",
        "simplicity_verdict": "pass",
        "simplicity": "The bottom drawer puts timing and History in one place.",
        "visual_verdict": "pass",
        "visual": "The dimmed backdrop separates the panel from the conversation."
      },
      "phone/unknown": {
        "capture": "~/.cache/kdev-control/runs/6032/attempt2/phone/unknown.png",
        "simplicity_verdict": "pass",
        "simplicity": "The drawer identifies unconfirmed status while retaining the failure.",
        "visual_verdict": "pass",
        "visual": "The complete status and summary fit above the bottom inset."
      },
      "phone/grace": {
        "capture": "~/.cache/kdev-control/runs/6032/attempt2/phone/grace.png",
        "simplicity_verdict": "pass",
        "simplicity": "Waiting for OpenCode replaces the count without closing details.",
        "visual_verdict": "pass",
        "visual": "The outcome line stays inside the drawer with room below for History."
      },
      "phone/recovery": {
        "capture": "~/.cache/kdev-control/runs/6032/attempt2/phone/recovery.png",
        "simplicity_verdict": "pass",
        "simplicity": "One instruction leads directly to inspection.",
        "visual_verdict": "pass",
        "visual": "The guidance wraps to two lines above a fully visible touch target."
      },
      "phone/question": {
        "capture": "~/.cache/kdev-control/runs/6032/attempt2/phone/question.png",
        "simplicity_verdict": "pass",
        "simplicity": "The real question keeps its three options and custom reply.",
        "visual_verdict": "pass",
        "visual": "The answer area sits above the queued input without a competing drawer."
      },
      "phone/cleared": {
        "capture": "~/.cache/kdev-control/runs/6032/attempt2/phone/cleared.png",
        "simplicity_verdict": "pass",
        "simplicity": "The user returns to the ordinary chat after reload.",
        "visual_verdict": "pass",
        "visual": "The action row and composer have no leftover modal backdrop."
      },
      "phone/unsupported": {
        "capture": "~/.cache/kdev-control/runs/6032/attempt2/phone/unsupported.png",
        "simplicity_verdict": "pass",
        "simplicity": "No status is inferred from the launch message alone.",
        "visual_verdict": "pass",
        "visual": "The compact toolbar retains its alignment without a wait label."
      }
    },
    "resolution": "Declared the related ADR, plugin contracts and spec index. Revalidated the spec files and index. Verified the previous input digest before adding only these documentation paths. Reused the unchanged runtime checks and reviewed captures."
  },
  {
    "id": "ordering",
    "attempt": 3,
    "revision": "1344827998eebb0c8d4360f71a19260f4f443616 with workspace changes",
    "digest": "9e5a989945c6ccd5dc9ed83a52e2732d2c313482d5536f9f2dba73fbdab7d429",
    "observed": "Both cleanup orders retained Running. A lost run became Unknown and a fresh confirmation restored it. Native reset prevented revival. Reaper, retry, input resolution, stale turn, workflow move, revision merge and both database checks passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/6032/attempt2/review/red-back",
      "~/.cache/kdev-control/runs/6032/attempt2/review/backend",
      "~/.cache/kdev-control/runs/6032/attempt2/review/backend3",
      "~/.cache/kdev-control/runs/6032/attempt2/review/adjacent",
      "~/.cache/kdev-control/runs/6032/attempt2/review/web",
      "~/.cache/kdev-control/runs/6032/attempt2/review/agent3",
      "~/.cache/kdev-control/runs/6032/attempt2/review/index",
      "~/.cache/kdev-control/runs/6032/attempt2/review/spec"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/6032/attempt2/review/red-back": "df0c8087c08ac4988aa880fc411f35fe414398f0efc63f682c290edd3e5e6894",
      "~/.cache/kdev-control/runs/6032/attempt2/review/backend": "e529e8d3e49a4f488aef29447aea5906add3dec989d471f18b36f8edaf8e0244",
      "~/.cache/kdev-control/runs/6032/attempt2/review/backend3": "13f2b38c37513e5798b4fa5f2e56c5d8138d9a7c5824dba405783c878776717f",
      "~/.cache/kdev-control/runs/6032/attempt2/review/adjacent": "2e0dd03440f7efc6bf7bd640c4d120a6f8878a0194d086e233e8f59b6f995af2",
      "~/.cache/kdev-control/runs/6032/attempt2/review/web": "f22b662f967d0fd5c932eac9c9b5bcfc62f6df4954ed21de8a074890fe184e3d",
      "~/.cache/kdev-control/runs/6032/attempt2/review/agent3": "cb8add79877f143207785ace6f9051082dffe2cc15ca5962bb341b3aa48c5258",
      "~/.cache/kdev-control/runs/6032/attempt2/review/index": "1bbc5133f104c9fdfdc0bf0ce8a7d7bf018195704de93b24368c484c745e5345",
      "~/.cache/kdev-control/runs/6032/attempt2/review/spec": "24ae7e9cee590624a3fb10ce2efa3e6675afbc288672128ed7c19611efecadce"
    },
    "verdict": "pass",
    "resolution": "Added reaper protection, independent activity, prompt ownership and cleanup ordering, retries, input resolution and scoped recovery. Rechecked desktop and mobile with a fixed step entry for manual continuation."
  },
  {
    "id": "command-journey",
    "attempt": 3,
    "revision": "1344827998eebb0c8d4360f71a19260f4f443616 with workspace changes",
    "digest": "9e5a989945c6ccd5dc9ed83a52e2732d2c313482d5536f9f2dba73fbdab7d429",
    "observed": "Five desktop and four phone tests passed. Manual input cleared advice and loss withdrew Running. A newer snapshot restored the wait. Late exit, stop, clarification precedence, grace expiry, mixed outcomes and reload passed. One user message and one turn remained on the same step across expiry.",
    "evidence": [
      "~/.cache/kdev-control/runs/6032/attempt2/review/desktop.log",
      "~/.cache/kdev-control/runs/6032/attempt2/review/phone.log",
      "~/.cache/kdev-control/runs/6032/attempt2/review/desktop-raw",
      "~/.cache/kdev-control/runs/6032/attempt2/review/phone-raw",
      "~/.cache/kdev-control/runs/6032/attempt2/review/count-grace",
      "~/.cache/kdev-control/runs/6032/attempt2/review/count-recovery",
      "~/.cache/kdev-control/runs/6032/attempt2/review/types",
      "~/.cache/kdev-control/runs/6032/attempt2/review/i18n",
      "~/.cache/kdev-control/runs/6032/attempt2/review/lint",
      "~/.cache/kdev-control/runs/6032/attempt2/review/format",
      "~/.cache/kdev-control/runs/6032/attempt2/review/first-desktop"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/6032/attempt2/review/desktop.log": "0da1e64c6606f9a62d24e3bef7861a551fc54df2242a0ab695882529cc2eef5f",
      "~/.cache/kdev-control/runs/6032/attempt2/review/phone.log": "c4c371e24accd02fbfe804af2d891d9a259815cd3bdf527aca4a395c15faf25d",
      "~/.cache/kdev-control/runs/6032/attempt2/review/desktop-raw": "75d9cc479af7928dcd95ab66cf6f9d21edb5479a8602522675531c953ed88a31",
      "~/.cache/kdev-control/runs/6032/attempt2/review/phone-raw": "bf56f875f1477d7af2ab6e5e0683d37a339a4cd57dbbcde686f638f7e92651dd",
      "~/.cache/kdev-control/runs/6032/attempt2/review/count-grace": "c834aae4e407c18bf506b6968cf2eca511e0bb05f32875c005f97fba0e22b93e",
      "~/.cache/kdev-control/runs/6032/attempt2/review/count-recovery": "466aa4e14340e7204c4c9a89bef79025aa41769ddad8d85d056c371ced79ecce",
      "~/.cache/kdev-control/runs/6032/attempt2/review/types": "aeb332d2fff9d48f658fe11f7b3c7b6bc9fbf197d9cf4052246e01d4ea561fe9",
      "~/.cache/kdev-control/runs/6032/attempt2/review/i18n": "7332bed1f652af5099be6e35a551c6eb25550e2f51cd3c567022d4b0ec656ac9",
      "~/.cache/kdev-control/runs/6032/attempt2/review/lint": "71ba5f600401e0d01e6acb10dc1f42178d767f03fdea1e312d35143b9e785055",
      "~/.cache/kdev-control/runs/6032/attempt2/review/format": "6c40cad0d53acdc915d4d37a5624cfe4c673542a4948ad50ae95ebd8b9254b02",
      "~/.cache/kdev-control/runs/6032/attempt2/review/first-desktop": "6ac3fcc7bbb02007ff63863bf291a274e0220c23f0fc1737d1567cd2c23f1428",
      "~/.cache/kdev-control/runs/6032/attempt2/review/desktop/active.png": "f4e2c0cca56f4548821839e3afa17254c3bc57ea2a25c04fa44caeee40b43ed1",
      "~/.cache/kdev-control/runs/6032/attempt2/review/desktop/details.png": "24cdfeb260a9665b185b86e601d9511f79c72d29ee7a8306ec806439026772cc",
      "~/.cache/kdev-control/runs/6032/attempt2/review/desktop/unknown.png": "e2fe959e4d72a58799a2a4e81c27a1a4cb642d16f73bb3291af2297935016b2c",
      "~/.cache/kdev-control/runs/6032/attempt2/review/desktop/grace.png": "df32427244f43636c7ca74d558e32ea528dafbc29fb9eb9497e5757cbfcf9eeb",
      "~/.cache/kdev-control/runs/6032/attempt2/review/desktop/recovery.png": "7e75fc055b6fd0960969f5980561d9afe8dac1774763462db541b080f43fc767",
      "~/.cache/kdev-control/runs/6032/attempt2/review/desktop/question.png": "8b6b7584e41eb49b3c1a69defd379656d7456946b2f0444f548433f9fb3a218f",
      "~/.cache/kdev-control/runs/6032/attempt2/review/desktop/cleared.png": "2f0d58f1d5e54b0bac089f8caf1c2f5d69963a055937edf60f90d62f982cf71d",
      "~/.cache/kdev-control/runs/6032/attempt2/review/desktop/unsupported.png": "44901363568ac6909eb07f291b8d062484f15852ea86f139dfc9590204544de3",
      "~/.cache/kdev-control/runs/6032/attempt2/review/phone/active.png": "35e708069b4192b2a3928c5959420e31ce2e6a3240436ace92f9f46c513a7af4",
      "~/.cache/kdev-control/runs/6032/attempt2/review/phone/details.png": "aca2148f4dd64fb3e6c1aa9bf378af53abf12472e029c789cea5a6c8e9af2fdb",
      "~/.cache/kdev-control/runs/6032/attempt2/review/phone/unknown.png": "19d79303a4ec7d0388cace391fe206202ab9d45cbc8ab1ad3bd5f2dfe11a1c89",
      "~/.cache/kdev-control/runs/6032/attempt2/review/phone/grace.png": "9fc2803fd80453bac3b83037dc8587de8a43c14924dd2d22bfa9703fcb5d9e5c",
      "~/.cache/kdev-control/runs/6032/attempt2/review/phone/recovery.png": "665c104b91d90a5432f723b83898961db1c24a024df5e42a7d09d2dbbb14329a",
      "~/.cache/kdev-control/runs/6032/attempt2/review/phone/question.png": "ebe13686e81ad7d58cfa653f9823eff355c4761f1b8f1c4d33fc48404365ee36",
      "~/.cache/kdev-control/runs/6032/attempt2/review/phone/cleared.png": "cec65a1d324692ea37523ff385cd644e49f9302babc18a85ac1f67ff56e87ecc",
      "~/.cache/kdev-control/runs/6032/attempt2/review/phone/unsupported.png": "450ac73daec862b4e58528f0142be3b7cfdea61566085516dddbb32b09d2f2cb"
    },
    "verdict": "pass",
    "review": {
      "desktop/active": {
        "capture": "~/.cache/kdev-control/runs/6032/attempt2/review/desktop/active.png",
        "simplicity_verdict": "pass",
        "simplicity": "One count represents both jobs above the composer.",
        "visual_verdict": "pass",
        "visual": "The label fits beside the existing controls without moving the editor."
      },
      "desktop/details": {
        "capture": "~/.cache/kdev-control/runs/6032/attempt2/review/desktop/details.png",
        "simplicity_verdict": "pass",
        "simplicity": "The popover groups duration and confirmation with one History action.",
        "visual_verdict": "pass",
        "visual": "The panel sits above its trigger and leaves the conversation readable."
      },
      "desktop/unknown": {
        "capture": "~/.cache/kdev-control/runs/6032/attempt2/review/desktop/unknown.png",
        "simplicity_verdict": "pass",
        "simplicity": "Unconfirmed work retains the known failure without a running count.",
        "visual_verdict": "pass",
        "visual": "The uncertainty label fits in both the panel and trigger."
      },
      "desktop/grace": {
        "capture": "~/.cache/kdev-control/runs/6032/attempt2/review/desktop/grace.png",
        "simplicity_verdict": "pass",
        "simplicity": "The open panel switches to provider resumption with both outcomes.",
        "visual_verdict": "pass",
        "visual": "The outcome totals fit on one line above History."
      },
      "desktop/recovery": {
        "capture": "~/.cache/kdev-control/runs/6032/attempt2/review/desktop/recovery.png",
        "simplicity_verdict": "pass",
        "simplicity": "The advice points to inspection before manual continuation.",
        "visual_verdict": "pass",
        "visual": "The expanded panel grows upward and keeps its button visible."
      },
      "desktop/question": {
        "capture": "~/.cache/kdev-control/runs/6032/attempt2/review/desktop/question.png",
        "simplicity_verdict": "pass",
        "simplicity": "The clarification has priority over the command reason.",
        "visual_verdict": "pass",
        "visual": "All database options and the custom answer field are unobstructed."
      },
      "desktop/cleared": {
        "capture": "~/.cache/kdev-control/runs/6032/attempt2/review/desktop/cleared.png",
        "simplicity_verdict": "pass",
        "simplicity": "Reload leaves the background tab available without a wait prompt.",
        "visual_verdict": "pass",
        "visual": "The composer row returns to its normal height and alignment."
      },
      "desktop/unsupported": {
        "capture": "~/.cache/kdev-control/runs/6032/attempt2/review/desktop/unsupported.png",
        "simplicity_verdict": "pass",
        "simplicity": "Launch-only evidence leaves chat in its ordinary state.",
        "visual_verdict": "pass",
        "visual": "The idle composer has no empty chip or overlapping controls."
      },
      "phone/active": {
        "capture": "~/.cache/kdev-control/runs/6032/attempt2/review/phone/active.png",
        "simplicity_verdict": "pass",
        "simplicity": "Both jobs share a single touch target beside Done.",
        "visual_verdict": "pass",
        "visual": "The count fits on one line at 390px with clearance from adjacent controls."
      },
      "phone/details": {
        "capture": "~/.cache/kdev-control/runs/6032/attempt2/review/phone/details.png",
        "simplicity_verdict": "pass",
        "simplicity": "The bottom drawer puts timing, History and Close in one place.",
        "visual_verdict": "pass",
        "visual": "The dimmed backdrop separates the panel from the conversation."
      },
      "phone/unknown": {
        "capture": "~/.cache/kdev-control/runs/6032/attempt2/review/phone/unknown.png",
        "simplicity_verdict": "pass",
        "simplicity": "The drawer identifies unconfirmed status while retaining the failure.",
        "visual_verdict": "pass",
        "visual": "The complete status and summary fit above the bottom inset."
      },
      "phone/grace": {
        "capture": "~/.cache/kdev-control/runs/6032/attempt2/review/phone/grace.png",
        "simplicity_verdict": "pass",
        "simplicity": "Waiting for OpenCode replaces the count without closing details.",
        "visual_verdict": "pass",
        "visual": "The outcome line stays inside the drawer with room below for History."
      },
      "phone/recovery": {
        "capture": "~/.cache/kdev-control/runs/6032/attempt2/review/phone/recovery.png",
        "simplicity_verdict": "pass",
        "simplicity": "One instruction leads directly to inspection.",
        "visual_verdict": "pass",
        "visual": "The guidance wraps to two lines above a fully visible touch target."
      },
      "phone/question": {
        "capture": "~/.cache/kdev-control/runs/6032/attempt2/review/phone/question.png",
        "simplicity_verdict": "pass",
        "simplicity": "The real question keeps its three options and custom reply.",
        "visual_verdict": "pass",
        "visual": "The answer area sits above the queued input without a competing drawer."
      },
      "phone/cleared": {
        "capture": "~/.cache/kdev-control/runs/6032/attempt2/review/phone/cleared.png",
        "simplicity_verdict": "pass",
        "simplicity": "The user returns to the ordinary chat after reload.",
        "visual_verdict": "pass",
        "visual": "The action row and composer have no leftover modal backdrop."
      },
      "phone/unsupported": {
        "capture": "~/.cache/kdev-control/runs/6032/attempt2/review/phone/unsupported.png",
        "simplicity_verdict": "pass",
        "simplicity": "No command count is inferred from launch text. The API had settled while the chat still displayed its transient Working state.",
        "visual_verdict": "pass",
        "visual": "The composer and action controls are visible without a command chip."
      }
    },
    "resolution": "Added reaper protection, independent activity, prompt ownership and cleanup ordering, retries, input resolution and scoped recovery. Rechecked desktop and mobile with a fixed step entry for manual continuation."
  },
  {
    "id": "ordering",
    "attempt": 4,
    "revision": "1344827998eebb0c8d4360f71a19260f4f443616 with workspace changes",
    "digest": "948430d4e1914597bafebfb8a962ce9ca1c86c0e5a81246d3a5309861bb2a29c",
    "observed": "Live jobs kept idle protection, lost jobs retained their deadline and manual state survived two entry changes. The matching completion transaction carried the early result on SQLite and PostgreSQL. Unrelated finished advice retired.",
    "evidence": [
      "~/.cache/kdev-control/runs/6032/attempt2/kanban/red",
      "~/.cache/kdev-control/runs/6032/attempt2/kanban/backend",
      "~/.cache/kdev-control/runs/6032/attempt2/kanban/adjacent",
      "~/.cache/kdev-control/runs/6032/attempt2/kanban/mock",
      "~/.cache/kdev-control/runs/6032/attempt2/kanban/web",
      "~/.cache/kdev-control/runs/6032/attempt2/kanban/index",
      "~/.cache/kdev-control/runs/6032/attempt2/kanban/spec"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/6032/attempt2/kanban/red": "76e47a121bff97ee55d779da24220bb4c28f767c97afb73f22d09f7f6c2c8aba",
      "~/.cache/kdev-control/runs/6032/attempt2/kanban/backend": "77f5c2aa08ba6baed14c4936ae733d716ffcc080ce803449c393f1e6641e6e6a",
      "~/.cache/kdev-control/runs/6032/attempt2/kanban/adjacent": "6dad6ed6fb296a6b2f8acd7cec432f9a940d8fb84bec8f66fdbb6bb9590eae73",
      "~/.cache/kdev-control/runs/6032/attempt2/kanban/mock": "fe19d829bb74a7e3ffc7f10eb8bb5e9f8d5084bd55ea759446f4c5047d7b6508",
      "~/.cache/kdev-control/runs/6032/attempt2/kanban/web": "b9a5abd8ac4ced628c3ede1da28979c97c43604fc7bd6362986c0ffaf2f73034",
      "~/.cache/kdev-control/runs/6032/attempt2/kanban/index": "1bbc5133f104c9fdfdc0bf0ce8a7d7bf018195704de93b24368c484c745e5345",
      "~/.cache/kdev-control/runs/6032/attempt2/kanban/spec": "24ae7e9cee590624a3fb10ce2efa3e6675afbc288672128ed7c19611efecadce"
    },
    "verdict": "pass",
    "resolution": "Preserved unfinished facts across step changes and carried the verified completion turn inside the step transaction. Replaced the one-step fixture with the seeded workflow and a controlled prompt boundary."
  },
  {
    "id": "command-journey",
    "attempt": 4,
    "revision": "1344827998eebb0c8d4360f71a19260f4f443616 with workspace changes",
    "digest": "948430d4e1914597bafebfb8a962ce9ca1c86c0e5a81246d3a5309861bb2a29c",
    "observed": "Five desktop and four phone tests passed. The first turn remained open until the shell was running. Waiting for command appeared after the move to Review and returned after a fresh snapshot following manual input. Grace expiry preserved the step and prompt count.",
    "evidence": [
      "~/.cache/kdev-control/runs/6032/attempt2/kanban/desktop.log",
      "~/.cache/kdev-control/runs/6032/attempt2/kanban/phone.log",
      "~/.cache/kdev-control/runs/6032/attempt2/kanban/desktop-raw",
      "~/.cache/kdev-control/runs/6032/attempt2/kanban/phone-raw",
      "~/.cache/kdev-control/runs/6032/attempt2/kanban/count-grace",
      "~/.cache/kdev-control/runs/6032/attempt2/kanban/count-recovery",
      "~/.cache/kdev-control/runs/6032/attempt2/kanban/types",
      "~/.cache/kdev-control/runs/6032/attempt2/kanban/i18n",
      "~/.cache/kdev-control/runs/6032/attempt2/kanban/lint",
      "~/.cache/kdev-control/runs/6032/attempt2/kanban/format"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/6032/attempt2/kanban/desktop.log": "e75ba305ed3a1f93358a4f85ee6906c808a48a6cbdddb72816a0560230942760",
      "~/.cache/kdev-control/runs/6032/attempt2/kanban/phone.log": "c8ac194d136803e89e673e6c5824c8b50e7d616e7363f9fd971ed8cf3f786e2e",
      "~/.cache/kdev-control/runs/6032/attempt2/kanban/desktop-raw": "870666a527a019620a5307ca357f65898b4050b90eb80fcfca1c87c4a5e48a1a",
      "~/.cache/kdev-control/runs/6032/attempt2/kanban/phone-raw": "392eab7c9cbed85e6de3441611185491109e7582f6eb8574b23b40e6e82b9849",
      "~/.cache/kdev-control/runs/6032/attempt2/kanban/count-grace": "b6d39feb09cdd785b2a30cd107a8327ef33f0e450ff9ac2f32f46f6d4df6bccc",
      "~/.cache/kdev-control/runs/6032/attempt2/kanban/count-recovery": "d79ec48775f60d19cb7ae54b75476fe47d1041822fbddf86623c1792cccc3899",
      "~/.cache/kdev-control/runs/6032/attempt2/kanban/types": "aeb332d2fff9d48f658fe11f7b3c7b6bc9fbf197d9cf4052246e01d4ea561fe9",
      "~/.cache/kdev-control/runs/6032/attempt2/kanban/i18n": "7332bed1f652af5099be6e35a551c6eb25550e2f51cd3c567022d4b0ec656ac9",
      "~/.cache/kdev-control/runs/6032/attempt2/kanban/lint": "71ba5f600401e0d01e6acb10dc1f42178d767f03fdea1e312d35143b9e785055",
      "~/.cache/kdev-control/runs/6032/attempt2/kanban/format": "c9f93b3108f0c16f81b22c99cf3ef8f6b716482b1b480d500cf63edfce24a60b",
      "~/.cache/kdev-control/runs/6032/attempt2/kanban/desktop/active.png": "dfe0e8d3f034dbce195fa70aa9f9046131b32acfcfeeed7dd3f70cabd597bac5",
      "~/.cache/kdev-control/runs/6032/attempt2/kanban/desktop/details.png": "fccebbaa872c122473a4ae08865c630b590e4ae2fc29fe6dc63e44fa79086cbd",
      "~/.cache/kdev-control/runs/6032/attempt2/kanban/desktop/unknown.png": "32a2b58b3d1308a2bfb2ba9c9767ac9fbfe75ea99c4611d311ea7dff0e41f8e5",
      "~/.cache/kdev-control/runs/6032/attempt2/kanban/desktop/grace.png": "bdbfd440bbd6b507eb7b40266122498d231b3945f07e448965acffc1c5d812d1",
      "~/.cache/kdev-control/runs/6032/attempt2/kanban/desktop/recovery.png": "03bc976013e5244f1c69424446ee3c7845aadfa0f1803c7c95ad4b0685cf0460",
      "~/.cache/kdev-control/runs/6032/attempt2/kanban/desktop/question.png": "9157a7ad606b794369a631437638bf6e105f3619dc28a31f35ae8f3121157562",
      "~/.cache/kdev-control/runs/6032/attempt2/kanban/desktop/cleared.png": "31eed79ac99b48da70404789d18a851507bdbdc1c38800a4b35b2c8b81af59f5",
      "~/.cache/kdev-control/runs/6032/attempt2/kanban/desktop/unsupported.png": "d6cba1c0db7975aabfc4be04f26da6934d1611d356d66f40a68a620973fc61b8",
      "~/.cache/kdev-control/runs/6032/attempt2/kanban/phone/active.png": "ae1b9ea9119683d8931d0309e9b633f62ddf51902603af1c5130ba91d49c679f",
      "~/.cache/kdev-control/runs/6032/attempt2/kanban/phone/details.png": "6e97a65952e494bf0b48afa01d5430353f67765f3b37179b562d3ff64efe41e8",
      "~/.cache/kdev-control/runs/6032/attempt2/kanban/phone/unknown.png": "d03bd00168fc5fe17de51abd54dfa2a682ad6323c3eef31c8a3eaa2b23e6efd2",
      "~/.cache/kdev-control/runs/6032/attempt2/kanban/phone/grace.png": "2facdf822a86532442c50c7d5bf24a0926e54a6acd6c366c6ae8d13fb7d78aab",
      "~/.cache/kdev-control/runs/6032/attempt2/kanban/phone/recovery.png": "93474cc83bd6e677fd3631894f4837663087692980f050c3fe85fde8c2f3a827",
      "~/.cache/kdev-control/runs/6032/attempt2/kanban/phone/question.png": "78de68ea8bfcdd8d8b178aba0f3dddf4e514163973e29401dc3a6b9307bb2d00",
      "~/.cache/kdev-control/runs/6032/attempt2/kanban/phone/cleared.png": "6487b913420575c8e75670a9e45fc81142afb4496b337185eadb91c31f49f182",
      "~/.cache/kdev-control/runs/6032/attempt2/kanban/phone/unsupported.png": "eb71b06102058d835b2a84d2ba67892c3283bb17e959fc324672e2f90fc41d48"
    },
    "verdict": "pass",
    "review": {
      "desktop/active": {
        "capture": "~/.cache/kdev-control/runs/6032/attempt2/kanban/desktop/active.png",
        "simplicity_verdict": "pass",
        "simplicity": "One count represents both jobs above the composer.",
        "visual_verdict": "pass",
        "visual": "The label fits beside the existing controls without moving the editor."
      },
      "desktop/details": {
        "capture": "~/.cache/kdev-control/runs/6032/attempt2/kanban/desktop/details.png",
        "simplicity_verdict": "pass",
        "simplicity": "The popover groups duration and confirmation with one History action.",
        "visual_verdict": "pass",
        "visual": "The panel sits above its trigger and leaves the conversation readable."
      },
      "desktop/unknown": {
        "capture": "~/.cache/kdev-control/runs/6032/attempt2/kanban/desktop/unknown.png",
        "simplicity_verdict": "pass",
        "simplicity": "Unconfirmed work retains the known failure without a running count.",
        "visual_verdict": "pass",
        "visual": "The uncertainty label fits in both the panel and trigger."
      },
      "desktop/grace": {
        "capture": "~/.cache/kdev-control/runs/6032/attempt2/kanban/desktop/grace.png",
        "simplicity_verdict": "pass",
        "simplicity": "The open panel switches to provider resumption with both outcomes.",
        "visual_verdict": "pass",
        "visual": "The outcome totals fit on one line above History."
      },
      "desktop/recovery": {
        "capture": "~/.cache/kdev-control/runs/6032/attempt2/kanban/desktop/recovery.png",
        "simplicity_verdict": "pass",
        "simplicity": "The advice points to inspection before manual continuation.",
        "visual_verdict": "pass",
        "visual": "The expanded panel grows upward and keeps its button visible."
      },
      "desktop/question": {
        "capture": "~/.cache/kdev-control/runs/6032/attempt2/kanban/desktop/question.png",
        "simplicity_verdict": "pass",
        "simplicity": "The clarification has priority over the command reason.",
        "visual_verdict": "pass",
        "visual": "All database options and the custom answer field are unobstructed."
      },
      "desktop/cleared": {
        "capture": "~/.cache/kdev-control/runs/6032/attempt2/kanban/desktop/cleared.png",
        "simplicity_verdict": "pass",
        "simplicity": "Reload leaves the background tab available without a wait prompt.",
        "visual_verdict": "pass",
        "visual": "The composer row returns to its normal height and alignment."
      },
      "desktop/unsupported": {
        "capture": "~/.cache/kdev-control/runs/6032/attempt2/kanban/desktop/unsupported.png",
        "simplicity_verdict": "pass",
        "simplicity": "Launch-only evidence leaves chat in its ordinary state.",
        "visual_verdict": "pass",
        "visual": "The idle composer has no empty chip or overlapping controls."
      },
      "phone/active": {
        "capture": "~/.cache/kdev-control/runs/6032/attempt2/kanban/phone/active.png",
        "simplicity_verdict": "pass",
        "simplicity": "Both jobs share a single touch target beside Done.",
        "visual_verdict": "pass",
        "visual": "The count fits on one line at 390px with clearance from adjacent controls."
      },
      "phone/details": {
        "capture": "~/.cache/kdev-control/runs/6032/attempt2/kanban/phone/details.png",
        "simplicity_verdict": "pass",
        "simplicity": "The bottom drawer puts timing, History and Close in one place.",
        "visual_verdict": "pass",
        "visual": "The dimmed backdrop separates the panel from the conversation."
      },
      "phone/unknown": {
        "capture": "~/.cache/kdev-control/runs/6032/attempt2/kanban/phone/unknown.png",
        "simplicity_verdict": "pass",
        "simplicity": "The drawer identifies unconfirmed status while retaining the failure.",
        "visual_verdict": "pass",
        "visual": "The complete status and summary fit above the bottom inset."
      },
      "phone/grace": {
        "capture": "~/.cache/kdev-control/runs/6032/attempt2/kanban/phone/grace.png",
        "simplicity_verdict": "pass",
        "simplicity": "Waiting for OpenCode replaces the count without closing details.",
        "visual_verdict": "pass",
        "visual": "The outcome line stays inside the drawer with room below for History."
      },
      "phone/recovery": {
        "capture": "~/.cache/kdev-control/runs/6032/attempt2/kanban/phone/recovery.png",
        "simplicity_verdict": "pass",
        "simplicity": "One instruction leads directly to inspection.",
        "visual_verdict": "pass",
        "visual": "The guidance wraps to two lines above a fully visible touch target."
      },
      "phone/question": {
        "capture": "~/.cache/kdev-control/runs/6032/attempt2/kanban/phone/question.png",
        "simplicity_verdict": "pass",
        "simplicity": "The real question keeps its three options and custom reply.",
        "visual_verdict": "pass",
        "visual": "The answer area sits above the queued input without a competing drawer."
      },
      "phone/cleared": {
        "capture": "~/.cache/kdev-control/runs/6032/attempt2/kanban/phone/cleared.png",
        "simplicity_verdict": "pass",
        "simplicity": "The user returns to the ordinary chat after reload.",
        "visual_verdict": "pass",
        "visual": "The action row and composer have no leftover modal backdrop."
      },
      "phone/unsupported": {
        "capture": "~/.cache/kdev-control/runs/6032/attempt2/kanban/phone/unsupported.png",
        "simplicity_verdict": "pass",
        "simplicity": "No status is inferred from the launch message alone.",
        "visual_verdict": "pass",
        "visual": "The compact toolbar retains its alignment without a wait label."
      }
    },
    "resolution": "Preserved unfinished facts across step changes and carried the verified completion turn inside the step transaction. Replaced the one-step fixture with the seeded workflow and a controlled prompt boundary."
  }
]
```
