---
id: "04-hold-controls"
specification_version: 1
title: "Show the hold and resume the agent"
status: done
wave: 3
depends_on: ["03-hold-guard"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-WAKEUP-HOLD-001
  - REQ-AGENTS-WAKEUP-HOLD-002
  - REQ-AGENTS-WAKEUP-HOLD-004
  - REQ-AGENTS-BACKGROUND-WORK-008
acceptance_criteria:
  - AC-AGENTS-WAKEUP-HOLD-001.3
  - AC-AGENTS-WAKEUP-HOLD-002.2
  - AC-AGENTS-WAKEUP-HOLD-002.3
  - AC-AGENTS-WAKEUP-HOLD-002.4
  - AC-AGENTS-WAKEUP-HOLD-002.6
  - AC-AGENTS-WAKEUP-HOLD-004.1
  - AC-AGENTS-WAKEUP-HOLD-004.2
  - AC-AGENTS-WAKEUP-HOLD-004.3
  - AC-AGENTS-WAKEUP-HOLD-004.4
  - AC-AGENTS-WAKEUP-HOLD-004.5
system_design:
  - ../../specs/agents/system-design/wakeup-hold.md
  - ../../specs/agents/system-design/background-work-opencode.md
---

# Task 04: Show the hold and resume the agent

## Summary

Replace the OpenCode-only chip with one hold control for every agent, add the
blocked-wakeup alert, and add Allow wakeups and Resume agent. This order owns the full
browser journey.

## In scope

- Server actions with revision, authorization and one visible resume message.
- `WakeupHold` in the chat status row, read from the session store.
- Removal of `ManualStopWakeups`, the inspection timer and all agent-name checks in this feature.
- Mock-agent fixture with an undetected shell that wakes the agent.
- All locales and public documentation for the hold across managed agents.

## Out of scope

- Ending commands.
- Inbox, sidebar or desktop notifications.

## Acceptance

1. Desktop and phone show the same state for OpenCode, Copilot and a custom agent.
2. Resume agent sends one message even after a double click or reload.
3. The draft survives each state change.

## ASCII UI preview

UI-01. Composer after Stop, desktop. AC-AGENTS-WAKEUP-HOLD-004.1, .2.

```text
[2 Background Jobs] [|| Wakeups paused | Allow wakeups]
                     Jobs keep running, but they cannot restart the
                     agent. Send a message to continue.
+--------------------------------------------------------------+
| Message...                                            [Send] |
+--------------------------------------------------------------+
```

UI-02. Composer after a blocked wakeup, desktop. AC-AGENTS-WAKEUP-HOLD-002.3, .4, .6 and 004.3.

```text
+--------------------------------------------------------------+
| (!) Background work tried to restart the agent.              |
|     Kandev stopped it.                                       |
|     Latest finished job: scripts/pr-await 6171 (exit 0)      |
|     Started before it stopped: Read PR checks [Resume agent] |
+--------------------------------------------------------------+
[1 Background Job]
+--------------------------------------------------------------+
| Message...                                            [Send] |
+--------------------------------------------------------------+
```

Unknown cause replaces the job line with "Kandev could not identify the job."
The started line appears only when a tool call began. An agent without resume adds
"Your next message starts a new agent conversation."

UI-03. Phone, held state after a tap, then blocked. AC-AGENTS-WAKEUP-HOLD-004.2, .3, .5.

```text
[2 Jobs] [|| Wakeups paused]      | (!) Background work tried  |
----------------------------      |     to restart the agent.  |
Wakeups paused           [x]      |     Kandev stopped it.     |
Jobs keep running, but they       |     Latest finished job:   |
cannot restart the agent.         |     scripts/pr-await 6171  |
[      Allow wakeups       ]      | [      Resume agent      ] |
```

Order, grouping and actions are requirements. Spacing and icons are illustrative.
The chat is the only scroll owner. Phone targets are at least 44px.

[Combined preview](plan.md#ascii-ui-preview)

## Scenarios

```json
{"version":1,"inputs":["apps/backend/cmd/mock-agent/main.go","apps/backend/cmd/mock-agent/scenarios.go","apps/backend/cmd/mock-agent/wakeup_hold_fixture.go","apps/backend/cmd/mock-agent/wakeup_hold_fixture_test.go","apps/backend/internal/agent/runtime/lifecycle/delivery_reconciliation.go","apps/backend/internal/agent/runtime/lifecycle/execution_store.go","apps/backend/internal/agent/runtime/lifecycle/executor_ssh_recovery_test.go","apps/backend/internal/agent/runtime/lifecycle/manager.go","apps/backend/internal/agent/runtime/lifecycle/manager_boot_test.go","apps/backend/internal/agent/runtime/lifecycle/manager_events.go","apps/backend/internal/agent/runtime/lifecycle/manager_execution.go","apps/backend/internal/agent/runtime/lifecycle/manager_idle_parking.go","apps/backend/internal/agent/runtime/lifecycle/manager_interaction.go","apps/backend/internal/agent/runtime/lifecycle/manager_interaction_copilot_async.go","apps/backend/internal/agent/runtime/lifecycle/manager_launch.go","apps/backend/internal/agent/runtime/lifecycle/manager_lifecycle.go","apps/backend/internal/agent/runtime/lifecycle/manager_ssh_delivery_recovery.go","apps/backend/internal/agent/runtime/lifecycle/manager_wakeup_hold.go","apps/backend/internal/agent/runtime/lifecycle/manager_wakeup_hold_retirement.go","apps/backend/internal/agent/runtime/lifecycle/manager_wakeup_hold_scheduled_test.go","apps/backend/internal/agent/runtime/lifecycle/manager_wakeup_hold_test.go","apps/backend/internal/agent/runtime/lifecycle/metrics/metrics.go","apps/backend/internal/agent/runtime/lifecycle/metrics/metrics_test.go","apps/backend/internal/agent/runtime/lifecycle/remote_recovery.go","apps/backend/internal/agent/runtime/lifecycle/ssh_delivery_reattach_test.go","apps/backend/internal/agent/runtime/lifecycle/stream_event_processor.go","apps/backend/internal/agent/runtime/lifecycle/streams.go","apps/backend/internal/agent/runtime/lifecycle/streams_events.go","apps/backend/internal/agent/runtime/lifecycle/types.go","apps/backend/internal/agent/runtime/lifecycle/wakeup_hold_canonical_projection_test.go","apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt.go","apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_wakeup_hold.go","apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_wakeup_hold_test.go","apps/backend/internal/agentctl/server/adapter/transport/acp/opencode_plugin_claims.go","apps/backend/internal/agentctl/server/adapter/transport/acp/opencode_scheduled_ownership_test.go","apps/backend/internal/agentctl/server/adapter/transport/acp/wakeup.go","apps/backend/internal/agentctl/server/adapter/transport/acp/wakeup_test.go","apps/backend/internal/agentctl/server/adapter/transport/acpv2/opencode_plugin_scheduled.go","apps/backend/internal/agentctl/server/adapter/transport/acpv2/opencode_scheduled_ownership_test.go","apps/backend/internal/agentctl/server/adapter/transport/shared/automatic_control.go","apps/backend/internal/agentctl/server/process/opencode_plugin_delivery.go","apps/backend/internal/agentctl/server/process/wakeup_hold_control_test.go","apps/backend/internal/agentctl/types/streams/agent.go","apps/backend/internal/agentctl/types/streams/background_work_contract.go","apps/backend/internal/backendapp/adapters.go","apps/backend/internal/backendapp/adapters_acp_session_test.go","apps/backend/internal/backendapp/main.go","apps/backend/internal/backendapp/orchestrator.go","apps/backend/internal/orchestrator/cancel_turn_test.go","apps/backend/internal/orchestrator/ceiling_boot_deadlock_test.go","apps/backend/internal/orchestrator/ceiling_replay.go","apps/backend/internal/orchestrator/dynamic_midturn_agent_turn_test.go","apps/backend/internal/orchestrator/dynamic_midturn_failover.go","apps/backend/internal/orchestrator/dynamic_midturn_failover_test.go","apps/backend/internal/orchestrator/event_handlers_agent.go","apps/backend/internal/orchestrator/event_handlers_streaming.go","apps/backend/internal/orchestrator/event_handlers_wakeup_hold.go","apps/backend/internal/orchestrator/event_handlers_wakeup_hold_test.go","apps/backend/internal/orchestrator/event_handlers_workflow.go","apps/backend/internal/orchestrator/launch_failure_replay_test.go","apps/backend/internal/orchestrator/queue_auto_run_review_test.go","apps/backend/internal/orchestrator/queue_idle_drain.go","apps/backend/internal/orchestrator/queue_idle_drain_test.go","apps/backend/internal/orchestrator/service.go","apps/backend/internal/orchestrator/session_delivery_recovery.go","apps/backend/internal/orchestrator/session_delivery_retry_test.go","apps/backend/internal/orchestrator/task_operations.go","apps/backend/internal/orchestrator/task_operations_cancellation_deadline_test.go","apps/backend/internal/orchestrator/task_operations_test.go","apps/backend/internal/orchestrator/task_operations_wakeup_hold.go","apps/backend/internal/orchestrator/wakeup_hold.go","apps/backend/internal/orchestrator/wakeup_hold_actions.go","apps/backend/internal/orchestrator/wakeup_hold_actions_test.go","apps/backend/internal/orchestrator/wakeup_hold_test.go","apps/backend/internal/orchestrator/watcher/watcher.go","apps/backend/internal/task/handlers/background_work_handlers.go","apps/backend/internal/task/models/models.go","apps/backend/internal/task/models/wakeup_hold.go","apps/backend/internal/task/repository/sqlite/metadata_initial_prompt_submission_cas_test.go","apps/backend/internal/task/repository/sqlite/session.go","apps/backend/internal/task/repository/sqlite/session_manual_stop.go","apps/backend/internal/task/service/background_work_actions.go","apps/backend/internal/task/service/background_work_actions_test.go","apps/backend/internal/task/service/service.go","apps/web/components/task/chat/background-work/background-work.test.tsx","apps/web/components/task/chat/background-work/wakeup-hold.test.tsx","apps/web/components/task/chat/background-work/wakeup-hold.tsx","apps/web/components/task/chat/chat-status-bar.tsx","apps/web/e2e/helpers/session-resume-settings-recovery.ts","apps/web/e2e/tests/task/mobile-opencode-background-work.spec.ts","apps/web/e2e/tests/task/mobile-wakeup-hold.spec.ts","apps/web/e2e/tests/task/opencode-background-work.spec.ts","apps/web/e2e/tests/task/wakeup-hold-helpers.ts","apps/web/e2e/tests/task/wakeup-hold.spec.ts","apps/web/hooks/domains/session/use-background-work-race.test.ts","apps/web/hooks/domains/session/use-wakeup-hold-action.ts","apps/web/lib/background-work/wakeup-hold.ts","apps/web/lib/types/background-work.ts","apps/web/lib/types/http.ts","apps/web/lib/types/session-events.ts","apps/web/lib/ws/handlers/agent-session.ts","apps/web/src/locales/en/task.json","apps/web/src/locales/fr/task.json","apps/web/src/locales/ja/task.json","apps/web/src/locales/ko/task.json","apps/web/src/locales/pseudo/task.json","apps/web/src/locales/pt-pt/task.json","apps/web/src/locales/zh-cn/task.json","apps/web/src/locales/zh-hk/task.json","apps/web/src/locales/zh-tw/task.json","docs/agent-observability.md","docs/decisions/2026-12-24-wakeup-hold-after-stop.md","docs/public/agents-and-profiles.md","docs/specs/agents/requirements/background-work.md","docs/specs/agents/system-design/background-work-opencode.md"],"scenarios":[{"id":"hold-actions","ac":["AC-AGENTS-WAKEUP-HOLD-001.3","AC-AGENTS-WAKEUP-HOLD-002.4","AC-AGENTS-WAKEUP-HOLD-002.6"],"owner":"04-hold-controls","setup":"Held and blocked sessions, one without native resume and one stale revision","action":"Allow, resume twice, and call without permission","expected":"One message; stale and unauthorized calls rejected; new-conversation notice data present","check":"TestWakeupHoldActions; TestWakeupHold_ArmsBeforeStopAndPersistsHeld","surfaces":[]},{"id":"hold-component","ac":["AC-AGENTS-WAKEUP-HOLD-002.3","AC-AGENTS-WAKEUP-HOLD-004.2","AC-AGENTS-WAKEUP-HOLD-004.4"],"owner":"04-hold-controls","setup":"Known, unknown and long job names, pending and failed actions","action":"Hover, focus, tap, fail and retry","expected":"Correct copy, last confirmed state kept, alert announced","check":"wakeup-hold.test.tsx and i18n:check","surfaces":["desktop/held","desktop/blocked","desktop/failed"]},{"id":"hold-journey","ac":["AC-AGENTS-WAKEUP-HOLD-001.3","AC-AGENTS-WAKEUP-HOLD-002.2","AC-AGENTS-WAKEUP-HOLD-002.3","AC-AGENTS-WAKEUP-HOLD-002.4","AC-AGENTS-WAKEUP-HOLD-004.1","AC-AGENTS-WAKEUP-HOLD-004.3","AC-AGENTS-WAKEUP-HOLD-004.5"],"owner":"04-hold-controls","setup":"Mock custom ACP agent with a draft and an unreported shell","action":"Stop, let the shell finish, reload, select Resume agent. Repeat with Allow wakeups before the shell finishes","expected":"Session stays idle and the alert survives reload; resume gives one message and one turn; Allow lets the wakeup run","check":"Playwright wakeup-hold.spec.ts and mobile-wakeup-hold.spec.ts with UI review","surfaces":["desktop/held","desktop/blocked","phone/held","phone/blocked"],"cadence":"integrated"}],"deleted":["apps/web/components/task/chat/background-work/wakeup-chip.tsx","apps/web/e2e/tests/task/opencode-wakeup-fixture.ts","apps/web/hooks/domains/session/use-wakeups.ts"]}
```

## Verification

The highest risk is a second message or lost draft on Resume agent. Compare the mock
agent's prompt count with the transcript. Update the OpenCode specs, because their
Pause wakeups step no longer exists. Install workspace dependencies in `apps`
first; the E2E runner builds its own artifacts.

```bash
(cd apps/backend && go test -race -trimpath -tags fts5 -count=1 ./internal/task/service ./internal/task/handlers ./internal/orchestrator ./cmd/mock-agent -run 'WakeupHold')
(cd apps/web && pnpm test components/task/chat/background-work && pnpm run i18n:check)
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/task/wakeup-hold.spec.ts tests/task/opencode-background-work.spec.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --project mobile-chrome tests/task/mobile-wakeup-hold.spec.ts tests/task/mobile-opencode-background-work.spec.ts)
git diff --check
```

## Files likely touched

- `apps/web/components/task/chat/background-work/wakeup-hold.tsx`
- `apps/web/components/task/chat/chat-status-bar.tsx`
- `apps/backend/internal/task/service/background_work_actions.go`
- `apps/backend/internal/orchestrator/wakeup_hold.go`
- `docs/public/agents-and-profiles.md`

## Dependencies

03-hold-guard provides the hold record and blocked state.

## Risks

- Users of OpenCode lose the opt-in choice; the docs must state the new default.
- Long command titles can crowd a phone alert.

## Parallelism

`sequential`

## Inputs

- [Client projection](../../specs/agents/system-design/wakeup-hold.md#client-projection)
- [OpenCode native-control contract](../../specs/agents/system-design/background-work-opencode.md#native-control-and-recovery)
- [Hold-after-Stop decision](../../decisions/2026-12-24-wakeup-hold-after-stop.md)
- `apps/web/LOCALIZATION.md` and the mobile UI language reference.

## Results

```json
[
  {
    "id": "hold-actions",
    "attempt": 1,
    "revision": "fd3967e2fe62+dirty",
    "digest": "ef1accdef280752aeb1062cf796e13e979ad7832fae93edff420bcd6a096caaa",
    "command": "cd apps/backend && go test -race -trimpath -tags fts5 -count=1 ./internal/task/service ./internal/task/handlers ./internal/orchestrator ./cmd/mock-agent -run 'WakeupHold'",
    "observed": "Wakeup hold actions, cancellation and retirement paths, and mock-agent wakeup fixture tests passed with the race detector.",
    "evidence": [
      "~/.cursor/projects/Users-cfl12-kandev-tasks-task-id2b95f9b4-0f4e-4h8r2mge-kdlbs-kandev/terminals/57030.txt"
    ],
    "sha256": {
      "~/.cursor/projects/Users-cfl12-kandev-tasks-task-id2b95f9b4-0f4e-4h8r2mge-kdlbs-kandev/terminals/57030.txt": "b7c58d88882d15e5f1508f0c32eaed4e72eb0db85d93954deb3efbf60e04cf3a"
    },
    "verdict": "pass"
  },
  {
    "id": "hold-component",
    "attempt": 1,
    "revision": "fd3967e2fe62+dirty",
    "digest": "ef1accdef280752aeb1062cf796e13e979ad7832fae93edff420bcd6a096caaa",
    "command": "cd apps/web && pnpm test components/task/chat/background-work && pnpm run i18n:check",
    "observed": "All 70 background-work UI tests across six files passed. The i18n check passed for all supported locales; only the existing orphan-catalog warning remained.",
    "evidence": [
      "~/.cursor/projects/Users-cfl12-kandev-tasks-task-id2b95f9b4-0f4e-4h8r2mge-kdlbs-kandev/terminals/57033.txt"
    ],
    "sha256": {
      "~/.cursor/projects/Users-cfl12-kandev-tasks-task-id2b95f9b4-0f4e-4h8r2mge-kdlbs-kandev/terminals/57033.txt": "8980d4cc82e1d7cffc836db2ffdf67fa7afb9c6ea03a6f0b258075910a7b1f16"
    },
    "verdict": "pass"
  },
  {
    "id": "hold-journey",
    "attempt": 1,
    "revision": "fd3967e2fe62+dirty",
    "digest": "ef1accdef280752aeb1062cf796e13e979ad7832fae93edff420bcd6a096caaa",
    "command": "CAPTURE_PR_ASSETS=true pnpm e2e:run --host --shards 1 --project chromium tests/task/wakeup-hold.spec.ts tests/task/opencode-background-work.spec.ts tests/task/wakeup-hold-commands.spec.ts; CAPTURE_PR_ASSETS=true pnpm e2e:run --host --reuse-build --shards 1 --project mobile-chrome tests/task/mobile-wakeup-hold.spec.ts tests/task/mobile-opencode-background-work.spec.ts tests/task/mobile-wakeup-hold-commands.spec.ts",
    "observed": "All five desktop and four phone tests passed. Stop blocked the wakeup, persisted the alert and draft through reload, Resume sent one message and turn, Allow released the hold, and OpenCode inspection remained functional.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/task-04-05-final-desktop.log",
      "~/.cache/kdev-control/runs/wakeup-hold/task-04-05-final-phone.log",
      "apps/web/.pr-assets-history/run.iu341DNo/assets/wakeup-hold--held-desktop.png",
      "apps/web/.pr-assets-history/run.iu341DNo/assets/wakeup-hold--blocked-desktop.png",
      "apps/web/.pr-assets/mobile-wakeup-hold--held-phone.png",
      "apps/web/.pr-assets/mobile-wakeup-hold--blocked-phone.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/task-04-05-final-desktop.log": "b79f1e1bf3f43f33756f55296163a19583ab0a3e949f2fd0ad81510a044d74f6",
      "~/.cache/kdev-control/runs/wakeup-hold/task-04-05-final-phone.log": "6de06c7922c61bc73f50eda112119ac39001c737bf8a21ed55a4e24dcf744f0c",
      "apps/web/.pr-assets-history/run.iu341DNo/assets/wakeup-hold--held-desktop.png": "bfee63bd571e6329b600392e1a7d46a09396cea222202c36b48836b37e47c7fa",
      "apps/web/.pr-assets-history/run.iu341DNo/assets/wakeup-hold--blocked-desktop.png": "733c43ca5f42ebd68b349bd3fdb990eade6789e570ac325f1e303bc78d2155bc",
      "apps/web/.pr-assets/mobile-wakeup-hold--held-phone.png": "2b17d9dc8c3d01646806d76a2fdd3c98297d628802df4de0a746f29dfc6f085b",
      "apps/web/.pr-assets/mobile-wakeup-hold--blocked-phone.png": "b134e221048824d03f1fb735317e8876364565b43456ae0734171d802cb88de0"
    },
    "proof_environment": "Local host Chromium 1280x720 and Pixel 5 emulation 393x727 at DPR 2.75, mock ACP provider.",
    "simulated_provider": true,
    "review": {
      "desktop-held": {
        "capture": "apps/web/.pr-assets-history/run.iu341DNo/assets/wakeup-hold--held-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "Allow wakeups and its explanation are adjacent to the retained draft, with no extra confirmation step.",
        "visual_verdict": "pass",
        "visual": "The amber status and action read as one control group; the explanation wraps cleanly and the draft remains visible."
      },
      "desktop-blocked": {
        "capture": "apps/web/.pr-assets-history/run.iu341DNo/assets/wakeup-hold--blocked-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "The alert explains the blocked wakeup and exposes one Resume action while preserving the draft.",
        "visual_verdict": "pass",
        "visual": "Warning title, cause and resume action are legible in a compact alert without clipping."
      },
      "phone-held": {
        "capture": "apps/web/.pr-assets/mobile-wakeup-hold--held-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "The same Allow action and explanation remain directly reachable above the phone composer.",
        "visual_verdict": "pass",
        "visual": "The alert wraps into a full-width touch-friendly row, and the draft and send control remain visible."
      },
      "phone-blocked": {
        "capture": "apps/web/.pr-assets/mobile-wakeup-hold--blocked-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "The blocked state offers Resume without requiring navigation away from the chat.",
        "visual_verdict": "pass",
        "visual": "The warning and 44px Resume target remain visible; the long tool title wraps without horizontal overflow."
      }
    },
    "verdict": "pass"
  },
  {
    "id": "hold-actions",
    "attempt": 2,
    "revision": "fd3967e2fe62+dirty",
    "digest": "b50b2abbef83bfdb5e164c0a791c20ae2de857fc5cefeb4d243796c0abb18d4a",
    "resolution": "Reran the affected backend checks after the shared hold inputs were finalized and recorded the run in the repository cache.",
    "command": "cd apps/backend && go test -race -trimpath -tags fts5 -count=1 ./internal/task/service ./internal/task/handlers ./internal/orchestrator ./cmd/mock-agent -run 'WakeupHold'",
    "observed": "Wakeup hold actions, cancellation and retirement paths, and mock-agent wakeup fixtures passed with the race detector.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/task-04-final-backend-attempt2.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/task-04-final-backend-attempt2.log": "5780b2433b5583be8852554d622bc965e5ecb7afbb42867bdca8ae359df1d9e0"
    },
    "verdict": "pass"
  },
  {
    "id": "hold-component",
    "attempt": 2,
    "revision": "fd3967e2fe62+dirty",
    "digest": "b50b2abbef83bfdb5e164c0a791c20ae2de857fc5cefeb4d243796c0abb18d4a",
    "resolution": "Reran the component suite and locale validation after the shared UI and copy inputs were finalized; reviewed current desktop state captures.",
    "command": "cd apps/web && pnpm test components/task/chat/background-work && pnpm run i18n:check",
    "observed": "All 70 background-work UI tests passed. i18n validation passed across supported locales; the existing orphan-catalog warning remains.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/task-04-final-web.log",
      "apps/web/.pr-assets-history/run.mQbMSOsi/assets/wakeup-hold--held-desktop.png",
      "apps/web/.pr-assets-history/run.mQbMSOsi/assets/wakeup-hold--blocked-desktop.png",
      "apps/web/.pr-assets-history/run.mQbMSOsi/assets/wakeup-hold--failed-desktop.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/task-04-final-web.log": "bee23720340a4168c6aab585dfde21ed467fb7367327f89b075ef33cd88ed62a",
      "apps/web/.pr-assets-history/run.mQbMSOsi/assets/wakeup-hold--held-desktop.png": "10a6f26a06bea7707ed37dd75d1c69ea4daf3cf6175d0aa8de17d2a924f68bbf",
      "apps/web/.pr-assets-history/run.mQbMSOsi/assets/wakeup-hold--blocked-desktop.png": "6a6595a2e117b641e2e4a531df271105d5ae5b3a7441571523afc5d625f6823f",
      "apps/web/.pr-assets-history/run.mQbMSOsi/assets/wakeup-hold--failed-desktop.png": "6bcb3d6e3f4b138768249c6b07f8524a281d34f4a91ccdea79ec7a509b90d9c1"
    },
    "review": {
      "desktop/held": {
        "capture": "apps/web/.pr-assets-history/run.mQbMSOsi/assets/wakeup-hold--held-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "The Allow action sits beside the held-state explanation while the draft remains visible.",
        "visual_verdict": "pass",
        "visual": "The hold status, action and retained draft are legible without clipping."
      },
      "desktop/blocked": {
        "capture": "apps/web/.pr-assets-history/run.mQbMSOsi/assets/wakeup-hold--blocked-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "The alert explains the blocked wakeup and offers one Resume action.",
        "visual_verdict": "pass",
        "visual": "The warning, cause and action remain readable above the unobstructed composer."
      },
      "desktop/failed": {
        "capture": "apps/web/.pr-assets-history/run.mQbMSOsi/assets/wakeup-hold--failed-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "The failed action feedback is paired with retry while Allow remains available.",
        "visual_verdict": "pass",
        "visual": "Failure feedback is legible, and the draft area is unobstructed."
      }
    },
    "verdict": "pass"
  },
  {
    "id": "hold-journey",
    "attempt": 2,
    "revision": "fd3967e2fe62+dirty",
    "digest": "b50b2abbef83bfdb5e164c0a791c20ae2de857fc5cefeb4d243796c0abb18d4a",
    "resolution": "Reran desktop and phone journeys after the shared design inputs were finalized; inspected each current capture.",
    "command": "CAPTURE_PR_ASSETS=true pnpm e2e:run --host --shards 1 --project chromium tests/task/wakeup-hold.spec.ts tests/task/opencode-background-work.spec.ts; CAPTURE_PR_ASSETS=true pnpm e2e:run --host --reuse-build --shards 1 --project mobile-chrome tests/task/mobile-wakeup-hold.spec.ts tests/task/mobile-opencode-background-work.spec.ts tests/task/mobile-wakeup-hold-commands.spec.ts",
    "observed": "Five desktop and four phone tests passed. Stop blocked the wakeup; the alert and draft survived reload; Resume sent one message; Allow released the hold. The phone command journey also stopped only the unreported command.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/quiet/kandev-run.e2e.OAiUhQ7N.log",
      "~/.cache/kdev-control/runs/wakeup-hold/task-04-05-final-phone-20261225.log",
      "apps/web/.pr-assets-history/run.mQbMSOsi/assets/wakeup-hold--held-desktop.png",
      "apps/web/.pr-assets-history/run.mQbMSOsi/assets/wakeup-hold--blocked-desktop.png",
      "apps/web/.pr-assets-history/run.mQbMSOsi/assets/wakeup-hold--failed-desktop.png",
      "apps/web/.pr-assets/mobile-wakeup-hold--held-phone.png",
      "apps/web/.pr-assets/mobile-wakeup-hold--blocked-phone.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/quiet/kandev-run.e2e.OAiUhQ7N.log": "cb0bc27fd883888f3c726ef3415ada1d92674dbd7953f746e37daef88ac79556",
      "~/.cache/kdev-control/runs/wakeup-hold/task-04-05-final-phone-20261225.log": "24a0e105bb2d05616f3f499d1303c9eb734c75e6c1ac8131452f3ec38873dcdb",
      "apps/web/.pr-assets-history/run.mQbMSOsi/assets/wakeup-hold--held-desktop.png": "10a6f26a06bea7707ed37dd75d1c69ea4daf3cf6175d0aa8de17d2a924f68bbf",
      "apps/web/.pr-assets-history/run.mQbMSOsi/assets/wakeup-hold--blocked-desktop.png": "6a6595a2e117b641e2e4a531df271105d5ae5b3a7441571523afc5d625f6823f",
      "apps/web/.pr-assets-history/run.mQbMSOsi/assets/wakeup-hold--failed-desktop.png": "6bcb3d6e3f4b138768249c6b07f8524a281d34f4a91ccdea79ec7a509b90d9c1",
      "apps/web/.pr-assets/mobile-wakeup-hold--held-phone.png": "a9150dc9ac4bc11732c13685c09b0151109f953a06e31b96e52a2b95d265f767",
      "apps/web/.pr-assets/mobile-wakeup-hold--blocked-phone.png": "7e04ab58cd39fad9373d8f0a54a9af31da2f442f5b4cca0b3e4fdf3df99d9541"
    },
    "proof_environment": "Local host Chromium 1280x720 and Pixel 5 emulation 393x727 at DPR 2.75 with the mock ACP provider.",
    "simulated_provider": true,
    "review": {
      "desktop/held": {
        "capture": "apps/web/.pr-assets-history/run.mQbMSOsi/assets/wakeup-hold--held-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "Allow wakeups and its explanation are adjacent to the retained draft.",
        "visual_verdict": "pass",
        "visual": "The hold status and action are legible and the draft remains visible."
      },
      "desktop/blocked": {
        "capture": "apps/web/.pr-assets-history/run.mQbMSOsi/assets/wakeup-hold--blocked-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "The blocked-wakeup alert exposes a single Resume action.",
        "visual_verdict": "pass",
        "visual": "Warning title, cause and action are readable without clipping."
      },
      "phone/held": {
        "capture": "apps/web/.pr-assets/mobile-wakeup-hold--held-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "Allow wakeups is directly reachable above the phone composer.",
        "visual_verdict": "pass",
        "visual": "The touch-sized action, explanation and retained draft fit the phone layout."
      },
      "phone/blocked": {
        "capture": "apps/web/.pr-assets/mobile-wakeup-hold--blocked-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "The blocked state offers Resume without leaving the conversation.",
        "visual_verdict": "pass",
        "visual": "The alert and Resume action fit above the composer without horizontal overflow."
      }
    },
    "verdict": "pass"
  },
  {
    "id": "hold-actions",
    "attempt": 3,
    "revision": "53e9dccbfb7f8e77467ba3f4b23700da1d642b49+dirty",
    "digest": "76b917932f31ca43d3c142090ef583f34440c744b4c58e2a90f528ca2f24f979",
    "command": "cd apps/backend && /Users/cfl12/.local/share/mise/installs/go/1.26.0/bin/go test -race -trimpath -tags fts5 -count=1 ./internal/task/service ./internal/task/handlers ./internal/orchestrator ./cmd/mock-agent -run 'WakeupHold'",
    "observed": "Wakeup hold actions, cancellation and retirement paths, and mock-agent wakeup fixtures passed with the race detector.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/final/focused-go/task04-actions.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/final/focused-go/task04-actions.log": "5e59edd2e6bdb6f529d12218c7bc0c055c915e7646dc43cb9629fbf851c14dfc"
    },
    "verdict": "pass",
    "resolution": "Reran hold actions against the post-merge scenario digest."
  },
  {
    "id": "hold-component",
    "attempt": 3,
    "revision": "53e9dccbfb7f8e77467ba3f4b23700da1d642b49+dirty",
    "digest": "76b917932f31ca43d3c142090ef583f34440c744b4c58e2a90f528ca2f24f979",
    "command": "cd apps/web && pnpm exec vitest run components/task/chat/background-work hooks/domains/session/use-background-work hooks/domains/session/use-background-work-race lib/background-work/turn-process-groups; cd apps/web && pnpm run i18n:check",
    "observed": "All 99 related Vitest tests passed. i18n validation passed across supported locales; the existing orphan-catalog warning remains.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/final/web-final/vitest.log",
      "~/.cache/kdev-control/runs/wakeup-hold/final/web-final/i18n.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/final/web-final/vitest.log": "5a77a0122ad01526f3881290077aa175a4e8161e6bd619ae951edb1baf17f35d",
      "~/.cache/kdev-control/runs/wakeup-hold/final/web-final/i18n.log": "d7dfca2c79438304813ae3fd7bbe8566080d632aab9191836e29b6d139caf496"
    },
    "verdict": "pass",
    "resolution": "Reran focused UI, hook, process-group client and locale checks on the final shared UI inputs."
  },
  {
    "id": "hold-journey",
    "attempt": 3,
    "revision": "53e9dccbfb7f8e77467ba3f4b23700da1d642b49+dirty",
    "digest": "76b917932f31ca43d3c142090ef583f34440c744b4c58e2a90f528ca2f24f979",
    "command": "CAPTURE_PR_ASSETS=true scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/task/wakeup-hold.spec.ts tests/task/wakeup-hold-commands.spec.ts tests/task/opencode-background-work.spec.ts; CAPTURE_PR_ASSETS=true scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --reuse-build --shards 1 --project mobile-chrome tests/task/mobile-wakeup-hold.spec.ts tests/task/mobile-wakeup-hold-commands.spec.ts tests/task/mobile-opencode-background-work.spec.ts",
    "observed": "Six desktop and four phone tests passed. Stop blocked the wakeup, the alert and draft survived reload, Resume sent one message, Allow released the hold, and command stopping left the sibling running. Inspected fresh captures at both sizes.",
    "evidence": [
      "/var/folders/d5/46f750lj1ln_ty5f02vffj500000gp/T/kandev-run.e2e.9EN5NRV5.log",
      "/var/folders/d5/46f750lj1ln_ty5f02vffj500000gp/T/kandev-run.e2e.txEhHuAp.log",
      "apps/web/.pr-assets-history/run.tlI29xMy/assets/wakeup-hold--held-desktop.png",
      "apps/web/.pr-assets-history/run.tlI29xMy/assets/wakeup-hold--blocked-desktop.png",
      "apps/web/.pr-assets-history/run.tlI29xMy/assets/wakeup-hold--failed-desktop.png",
      "apps/web/.pr-assets/mobile-wakeup-hold--held-phone.png",
      "apps/web/.pr-assets/mobile-wakeup-hold--blocked-phone.png"
    ],
    "sha256": {
      "/var/folders/d5/46f750lj1ln_ty5f02vffj500000gp/T/kandev-run.e2e.9EN5NRV5.log": "8cd12895bcd9dbce053ce8e38229d491dc297484ce5f30291051afefdf1cc513",
      "/var/folders/d5/46f750lj1ln_ty5f02vffj500000gp/T/kandev-run.e2e.txEhHuAp.log": "e4e863af6e9bb0d2b38e7f0b11ed5e39bcb3a5599ed40fc2e8755779c5710f9f",
      "apps/web/.pr-assets-history/run.tlI29xMy/assets/wakeup-hold--held-desktop.png": "8aa10cec7230f5e604274cb9e793f4f64e513a130f825301ff7be3fc44b31326",
      "apps/web/.pr-assets-history/run.tlI29xMy/assets/wakeup-hold--blocked-desktop.png": "a9b2569874cbfbb1d660f663fdc9060f5fe92d7c7fb3237fef787809d92f5c5d",
      "apps/web/.pr-assets-history/run.tlI29xMy/assets/wakeup-hold--failed-desktop.png": "2deddac6aafef40641c1a7299b00a40c3cbf7aa14645dcd9e747776c640b34c7",
      "apps/web/.pr-assets/mobile-wakeup-hold--held-phone.png": "4d67185c6e39c2615e066ca1af9dec80e35afed5a9f9d9f6962340e4722d9e3d",
      "apps/web/.pr-assets/mobile-wakeup-hold--blocked-phone.png": "ee0a2c8df654b3345edd2e2d110119b68c2a4fe241c489d57c1876eb178e101c"
    },
    "proof_environment": "Local host Chromium 1280x720 and Pixel 5 emulation 393x727 at DPR 2.75 with the mock ACP provider.",
    "simulated_provider": true,
    "review": {
      "desktop/held": {
        "capture": "apps/web/.pr-assets-history/run.tlI29xMy/assets/wakeup-hold--held-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "Allow wakeups is placed beside the paused-state explanation and the retained draft.",
        "visual_verdict": "pass",
        "visual": "The status, action and draft are legible at desktop width without clipping."
      },
      "desktop/blocked": {
        "capture": "apps/web/.pr-assets-history/run.tlI29xMy/assets/wakeup-hold--blocked-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "The blocked alert offers one Resume action and preserves the draft.",
        "visual_verdict": "pass",
        "visual": "The warning, cause and action remain readable above the composer."
      },
      "phone/held": {
        "capture": "apps/web/.pr-assets/mobile-wakeup-hold--held-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "Allow wakeups is reachable in the held chat without navigation.",
        "visual_verdict": "pass",
        "visual": "The touch-sized action, explanation and draft fit the phone layout."
      },
      "phone/blocked": {
        "capture": "apps/web/.pr-assets/mobile-wakeup-hold--blocked-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "Resume remains directly available in the blocked state.",
        "visual_verdict": "pass",
        "visual": "The alert wraps cleanly with no horizontal overflow."
      }
    },
    "verdict": "pass",
    "resolution": "Rebuilt and reran all requested desktop and phone journeys on the final feature code."
  },
  {
    "id": "hold-component",
    "attempt": 4,
    "revision": "53e9dccbfb7f8e77467ba3f4b23700da1d642b49+dirty",
    "digest": "76b917932f31ca43d3c142090ef583f34440c744b4c58e2a90f528ca2f24f979",
    "command": "cd apps/web && pnpm exec vitest run components/task/chat/background-work hooks/domains/session/use-background-work hooks/domains/session/use-background-work-race lib/background-work/turn-process-groups; cd apps/web && pnpm run i18n:check",
    "observed": "All 99 related Vitest tests passed and locale validation passed. Inspected fresh held, blocked and failed desktop captures; the status, action and retained draft are readable without clipping.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/final/web-final/vitest.log",
      "~/.cache/kdev-control/runs/wakeup-hold/final/web-final/i18n.log",
      "apps/web/.pr-assets-history/run.mOAZWKpl/assets/wakeup-hold--held-desktop.png",
      "apps/web/.pr-assets-history/run.mOAZWKpl/assets/wakeup-hold--blocked-desktop.png",
      "apps/web/.pr-assets-history/run.mOAZWKpl/assets/wakeup-hold--failed-desktop.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/final/web-final/vitest.log": "5a77a0122ad01526f3881290077aa175a4e8161e6bd619ae951edb1baf17f35d",
      "~/.cache/kdev-control/runs/wakeup-hold/final/web-final/i18n.log": "d7dfca2c79438304813ae3fd7bbe8566080d632aab9191836e29b6d139caf496",
      "apps/web/.pr-assets-history/run.mOAZWKpl/assets/wakeup-hold--held-desktop.png": "bf247e8ecb5cf16a82d3269905f086fa0b4b7f015205f7e24fba8d663249d02b",
      "apps/web/.pr-assets-history/run.mOAZWKpl/assets/wakeup-hold--blocked-desktop.png": "8cfa4c485e36c0c32f977401a3b646c368a1a90fa4b6f5d94fb9a3b117155ffb",
      "apps/web/.pr-assets-history/run.mOAZWKpl/assets/wakeup-hold--failed-desktop.png": "4eb19948810e59b6e3edba7db916e28c6fd05f0432177a69882a6c77a398ca07"
    },
    "review": {
      "desktop/held": {
        "capture": "apps/web/.pr-assets-history/run.mOAZWKpl/assets/wakeup-hold--held-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "Allow wakeups and its explanation stay beside the retained draft.",
        "visual_verdict": "pass",
        "visual": "The hold status and action are legible, with the draft visible and unobstructed."
      },
      "desktop/blocked": {
        "capture": "apps/web/.pr-assets-history/run.mOAZWKpl/assets/wakeup-hold--blocked-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "The blocked alert offers one Resume action and preserves the draft.",
        "visual_verdict": "pass",
        "visual": "The warning, cause and action remain readable above the composer."
      },
      "desktop/failed": {
        "capture": "apps/web/.pr-assets-history/run.mOAZWKpl/assets/wakeup-hold--failed-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "Retry is shown beside failure feedback while Allow remains available.",
        "visual_verdict": "pass",
        "visual": "Failure feedback is legible and the draft area is unobstructed."
      }
    },
    "verdict": "pass",
    "resolution": "Attached the current capture review to the existing component and locale checks."
  },
  {
    "id": "hold-journey",
    "attempt": 4,
    "revision": "53e9dccbfb7f8e77467ba3f4b23700da1d642b49+dirty",
    "digest": "76b917932f31ca43d3c142090ef583f34440c744b4c58e2a90f528ca2f24f979",
    "command": "export KANDEV_RUN_QUIET_DIR=\"$HOME/.cache/kdev-control/runs/wakeup-hold/final\"; export CAPTURE_PR_ASSETS=true; scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/task/wakeup-hold.spec.ts tests/task/wakeup-hold-commands.spec.ts tests/task/opencode-background-work.spec.ts; scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --reuse-build --shards 1 --project mobile-chrome tests/task/mobile-wakeup-hold.spec.ts tests/task/mobile-wakeup-hold-commands.spec.ts tests/task/mobile-opencode-background-work.spec.ts",
    "observed": "Fresh production-build E2E runs passed all six desktop and four phone tests. The hold and draft survived reload, Resume sent one message, Allow released the hold, and command stopping left the held session idle. Inspected the fresh desktop and phone captures.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/final/kandev-run.e2e.pes3atH0.log",
      "~/.cache/kdev-control/runs/wakeup-hold/final/kandev-run.e2e.397PcwoJ.log",
      "apps/web/.pr-assets-history/run.mOAZWKpl/assets/wakeup-hold--held-desktop.png",
      "apps/web/.pr-assets-history/run.mOAZWKpl/assets/wakeup-hold--blocked-desktop.png",
      "apps/web/.pr-assets/mobile-wakeup-hold--held-phone.png",
      "apps/web/.pr-assets/mobile-wakeup-hold--blocked-phone.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/final/kandev-run.e2e.pes3atH0.log": "a5be36fff77b2118ca1a87850ba8afebab1f2c140f19f96700c26fec519fd966",
      "~/.cache/kdev-control/runs/wakeup-hold/final/kandev-run.e2e.397PcwoJ.log": "5b60fa1e0c2b3d400f9bd15bb7043061528fbf1d2e683eb4b62891cc646728fa",
      "apps/web/.pr-assets-history/run.mOAZWKpl/assets/wakeup-hold--held-desktop.png": "bf247e8ecb5cf16a82d3269905f086fa0b4b7f015205f7e24fba8d663249d02b",
      "apps/web/.pr-assets-history/run.mOAZWKpl/assets/wakeup-hold--blocked-desktop.png": "8cfa4c485e36c0c32f977401a3b646c368a1a90fa4b6f5d94fb9a3b117155ffb",
      "apps/web/.pr-assets/mobile-wakeup-hold--held-phone.png": "8391d29a2e1e07ad3788380200dc5eef8779eb27a09bf025d9107bef0d850e7c",
      "apps/web/.pr-assets/mobile-wakeup-hold--blocked-phone.png": "9dfb9e445439862b54fb31dbe07fa9bc40dec7f12046ad2b6ff75117fcb5088f"
    },
    "proof_environment": "Local macOS host Chromium 1280x720 and Pixel 5 emulation 393x727 at DPR 2.75 with the mock ACP provider.",
    "simulated_provider": true,
    "review": {
      "desktop/held": {
        "capture": "apps/web/.pr-assets-history/run.mOAZWKpl/assets/wakeup-hold--held-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "Allow wakeups remains adjacent to the hold explanation and draft.",
        "visual_verdict": "pass",
        "visual": "The status, action and retained draft are visible without clipping."
      },
      "desktop/blocked": {
        "capture": "apps/web/.pr-assets-history/run.mOAZWKpl/assets/wakeup-hold--blocked-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "The blocked alert provides one Resume action.",
        "visual_verdict": "pass",
        "visual": "The cause and action are readable in the compact alert."
      },
      "phone/held": {
        "capture": "apps/web/.pr-assets/mobile-wakeup-hold--held-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "Allow wakeups is directly reachable above the phone composer.",
        "visual_verdict": "pass",
        "visual": "The touch-sized action, explanation and draft fit the phone layout."
      },
      "phone/blocked": {
        "capture": "apps/web/.pr-assets/mobile-wakeup-hold--blocked-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "Resume remains directly available in the blocked state.",
        "visual_verdict": "pass",
        "visual": "The warning, cause and action wrap without horizontal overflow."
      }
    },
    "verdict": "pass",
    "resolution": "Replaced the unsafe temporary E2E proof with the final durable runs and current captures."
  },
  {
    "id": "hold-actions",
    "attempt": 4,
    "revision": "295305842679a9280da25607aec5f21f5e894310+dirty",
    "digest": "d9fc96f9bca11dfeb8c45cdf196f3f58ef1e6c2ea440ca90dfc0f04451202279",
    "command": "cd apps/backend && /Users/cfl12/.local/share/mise/installs/go/1.26.0/bin/go test -race -trimpath -tags fts5 -count=1 ./internal/task/service ./internal/task/handlers ./internal/orchestrator ./cmd/mock-agent -run 'WakeupHold'",
    "observed": "Wakeup-hold service actions, authorization, cancellation, retirement and mock-agent fixture checks passed with the race detector.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/review-fix/final-20261225/backend/task04-backend.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/review-fix/final-20261225/backend/task04-backend.log": "47357ca725a6d5091700fc9b1f2abb37bce1ef949a5ff8b9f96e0b34e5858099"
    },
    "verdict": "pass",
    "resolution": "Reran the focused hold-action backend suite on the merged final code."
  },
  {
    "id": "hold-component",
    "attempt": 5,
    "revision": "295305842679a9280da25607aec5f21f5e894310+dirty",
    "digest": "d9fc96f9bca11dfeb8c45cdf196f3f58ef1e6c2ea440ca90dfc0f04451202279",
    "command": "cd apps/web && pnpm exec vitest run components/task/chat/background-work hooks/domains/session/use-background-work hooks/domains/session/use-background-work-race lib/background-work/turn-process-groups; cd apps/web && pnpm run i18n:check; cd apps/web && pnpm run typecheck",
    "observed": "All 99 related Vitest tests passed across 10 files. Locale validation, changed-file Oxlint and the repository TypeScript check passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/review-fix/final-20261225/web-vitest.log",
      "~/.cache/kdev-control/runs/wakeup-hold/review-fix/final-20261225/web-i18n.log",
      "~/.cache/kdev-control/runs/wakeup-hold/review-fix/final-20261225/web-lint-changed.log",
      "~/.cache/kdev-control/runs/wakeup-hold/review-fix/final-20261225/web-typecheck.log",
      "apps/web/.pr-assets-history/run.cC1da0sF/assets/wakeup-hold--held-desktop.png",
      "apps/web/.pr-assets-history/run.cC1da0sF/assets/wakeup-hold--blocked-desktop.png",
      "apps/web/.pr-assets-history/run.cC1da0sF/assets/wakeup-hold--failed-desktop.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/review-fix/final-20261225/web-vitest.log": "de590b8b2bbadb85cafca1d02dd9fa160316d5c55a9cb7b67e8c36062cfa372a",
      "~/.cache/kdev-control/runs/wakeup-hold/review-fix/final-20261225/web-i18n.log": "af3203f218a604b4c39e732b9fd9d24ec6c67934b68ce855265fb67afb27736c",
      "~/.cache/kdev-control/runs/wakeup-hold/review-fix/final-20261225/web-lint-changed.log": "54a7211de351e6cf06b55f99d0eb2e3a75f7425bb82357a08b2085868c9cce5c",
      "~/.cache/kdev-control/runs/wakeup-hold/review-fix/final-20261225/web-typecheck.log": "6bce3550689c10a022bf0b25e71ba84afe2f83e3f6908f08fa6ad4090f1a41de",
      "apps/web/.pr-assets-history/run.cC1da0sF/assets/wakeup-hold--held-desktop.png": "bf247e8ecb5cf16a82d3269905f086fa0b4b7f015205f7e24fba8d663249d02b",
      "apps/web/.pr-assets-history/run.cC1da0sF/assets/wakeup-hold--blocked-desktop.png": "8cfa4c485e36c0c32f977401a3b646c368a1a90fa4b6f5d94fb9a3b117155ffb",
      "apps/web/.pr-assets-history/run.cC1da0sF/assets/wakeup-hold--failed-desktop.png": "2deddac6aafef40641c1a7299b00a40c3cbf7aa14645dcd9e747776c640b34c7"
    },
    "review": {
      "desktop/held": {
        "capture": "apps/web/.pr-assets-history/run.cC1da0sF/assets/wakeup-hold--held-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "Allow wakeups and its explanation sit beside the retained draft.",
        "visual_verdict": "pass",
        "visual": "The status, action and draft are visible without clipping."
      },
      "desktop/blocked": {
        "capture": "apps/web/.pr-assets-history/run.cC1da0sF/assets/wakeup-hold--blocked-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "The blocked alert offers one Resume action.",
        "visual_verdict": "pass",
        "visual": "The warning, cause and action remain readable above the composer."
      },
      "desktop/failed": {
        "capture": "apps/web/.pr-assets-history/run.cC1da0sF/assets/wakeup-hold--failed-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "Failure feedback and retry are shown while Allow remains available.",
        "visual_verdict": "pass",
        "visual": "The failure copy is legible and does not obstruct the composer."
      }
    },
    "verdict": "pass",
    "resolution": "Reran the related frontend tests and checks against final feature inputs."
  },
  {
    "id": "hold-journey",
    "attempt": 5,
    "revision": "295305842679a9280da25607aec5f21f5e894310+dirty",
    "digest": "d9fc96f9bca11dfeb8c45cdf196f3f58ef1e6c2ea440ca90dfc0f04451202279",
    "command": "export CAPTURE_PR_ASSETS=true; scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/task/wakeup-hold.spec.ts tests/task/wakeup-hold-commands.spec.ts tests/task/opencode-background-work.spec.ts; scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --reuse-build --shards 1 --project mobile-chrome tests/task/mobile-wakeup-hold.spec.ts tests/task/mobile-wakeup-hold-commands.spec.ts tests/task/mobile-opencode-background-work.spec.ts",
    "observed": "Fresh production artifacts passed all six desktop and four phone E2E tests. The cancellation message is visible before turn-count assertions; the hold and draft survive reload, Resume sends one message, Allow releases the hold, and command stopping leaves the session idle. Reviewed fresh desktop and phone captures.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/review-fix/final-20261225/e2e/kandev-run.e2e.v3vUAFWv.log",
      "~/.cache/kdev-control/runs/wakeup-hold/review-fix/final-20261225/e2e/kandev-run.e2e.fE9zuKNv.log",
      "apps/web/.pr-assets-history/run.cC1da0sF/assets/wakeup-hold--held-desktop.png",
      "apps/web/.pr-assets-history/run.cC1da0sF/assets/wakeup-hold--blocked-desktop.png",
      "apps/web/.pr-assets/mobile-wakeup-hold--held-phone.png",
      "apps/web/.pr-assets/mobile-wakeup-hold--blocked-phone.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/review-fix/final-20261225/e2e/kandev-run.e2e.v3vUAFWv.log": "1929511ee2d3f4cdd06644989b21727f43053390d0470d083820c4021ca6c23a",
      "~/.cache/kdev-control/runs/wakeup-hold/review-fix/final-20261225/e2e/kandev-run.e2e.fE9zuKNv.log": "5dbb3329c365a1b955709f5636b1bb1c8da75e440a902c2e5eb85090c6d38162",
      "apps/web/.pr-assets-history/run.cC1da0sF/assets/wakeup-hold--held-desktop.png": "bf247e8ecb5cf16a82d3269905f086fa0b4b7f015205f7e24fba8d663249d02b",
      "apps/web/.pr-assets-history/run.cC1da0sF/assets/wakeup-hold--blocked-desktop.png": "8cfa4c485e36c0c32f977401a3b646c368a1a90fa4b6f5d94fb9a3b117155ffb",
      "apps/web/.pr-assets/mobile-wakeup-hold--held-phone.png": "b2b93ac6783a10ea05e2e197c99a184b57139e0333fd97a070dea9a6c3e35424",
      "apps/web/.pr-assets/mobile-wakeup-hold--blocked-phone.png": "16fab51f6cba1ad710b59dfa9df40ef8f83083ba188c15f1e2fbaaa688fbe54d"
    },
    "proof_environment": "Local macOS host Chromium 1280x720 and Pixel 5 emulation 393x727 at DPR 2.75 with the mock ACP provider.",
    "simulated_provider": true,
    "review": {
      "desktop/held": {
        "capture": "apps/web/.pr-assets-history/run.cC1da0sF/assets/wakeup-hold--held-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "Allow wakeups stays beside the hold explanation and retained draft.",
        "visual_verdict": "pass",
        "visual": "The status, action and draft are visible without clipping."
      },
      "desktop/blocked": {
        "capture": "apps/web/.pr-assets-history/run.cC1da0sF/assets/wakeup-hold--blocked-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "The blocked alert offers one Resume action while preserving the draft.",
        "visual_verdict": "pass",
        "visual": "The warning, cause and action remain readable above the composer."
      },
      "phone/held": {
        "capture": "apps/web/.pr-assets/mobile-wakeup-hold--held-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "Allow wakeups is directly reachable in the held chat.",
        "visual_verdict": "pass",
        "visual": "The action, explanation and draft fit the phone layout."
      },
      "phone/blocked": {
        "capture": "apps/web/.pr-assets/mobile-wakeup-hold--blocked-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "Resume remains directly available in the blocked state.",
        "visual_verdict": "pass",
        "visual": "The alert wraps without horizontal overflow."
      }
    },
    "verdict": "pass",
    "resolution": "Rebuilt backend and web artifacts, reran both projects, and inspected the fresh captures."
  },
  {
    "id": "hold-actions",
    "attempt": 5,
    "revision": "4fd85c226b137d717c56f4e0f768c00d4329f343",
    "digest": "941470b1dbd98f68f7ebd14ff17f32e5a32a3b795ba9b1197db171239ba0291f",
    "command": "See Verification and linked evidence.",
    "observed": "Wakeup-hold service actions, authorization, cancellation, retirement and mock-agent fixture checks passed with the race detector on the rebased code.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/final/post-rebase/backend/task-01-05-current-main-382/task04-hold-actions.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/final/post-rebase/backend/task-01-05-current-main-382/task04-hold-actions.log": "298daacd693400a8d04c9f6ec52e539567f574ffa681172873bcde73f48f61c2"
    },
    "verdict": "pass",
    "resolution": "Recorded the passing current-main checks against the complete declared inputs."
  },
  {
    "id": "hold-component",
    "attempt": 6,
    "revision": "4fd85c226b137d717c56f4e0f768c00d4329f343",
    "digest": "941470b1dbd98f68f7ebd14ff17f32e5a32a3b795ba9b1197db171239ba0291f",
    "command": "See Verification and linked evidence.",
    "observed": "All 71 background-work UI tests passed. Locale validation, web lint and typecheck passed. Reviewed held, blocked and failed action states at desktop size.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/final/post-rebase/web/main-382/task04-background-work.log",
      "~/.cache/kdev-control/runs/wakeup-hold/final/post-rebase/web/main-382/i18n-check.log",
      "~/.cache/kdev-control/runs/wakeup-hold/final/post-rebase/web/main-382/lint.log",
      "~/.cache/kdev-control/runs/wakeup-hold/final/post-rebase/web/main-382/typecheck.log",
      "apps/web/.pr-assets-history/run.wAXiGVIF/assets/wakeup-hold--held-desktop.png",
      "apps/web/.pr-assets-history/run.wAXiGVIF/assets/wakeup-hold--blocked-desktop.png",
      "apps/web/.pr-assets-history/run.wAXiGVIF/assets/wakeup-hold--failed-desktop.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/final/post-rebase/web/main-382/task04-background-work.log": "bfde0964dbf7076f216de2b89124ddf20736c58ce4341b46fa1cd086d713e3ed",
      "~/.cache/kdev-control/runs/wakeup-hold/final/post-rebase/web/main-382/i18n-check.log": "29a55312ae9fbfaafc532f3d0c9ed62733a9b2ba8c158ddb207c3a805216bac8",
      "~/.cache/kdev-control/runs/wakeup-hold/final/post-rebase/web/main-382/lint.log": "b8fb59404c2425148b482b0d5fd01b26932a37e18ce8cb65eaabb1ae586e9d6e",
      "~/.cache/kdev-control/runs/wakeup-hold/final/post-rebase/web/main-382/typecheck.log": "891304d7611323942591235dbe39e9e826d1407fdbc5748ae547a2cb8406260e",
      "apps/web/.pr-assets-history/run.wAXiGVIF/assets/wakeup-hold--held-desktop.png": "bf247e8ecb5cf16a82d3269905f086fa0b4b7f015205f7e24fba8d663249d02b",
      "apps/web/.pr-assets-history/run.wAXiGVIF/assets/wakeup-hold--blocked-desktop.png": "8cfa4c485e36c0c32f977401a3b646c368a1a90fa4b6f5d94fb9a3b117155ffb",
      "apps/web/.pr-assets-history/run.wAXiGVIF/assets/wakeup-hold--failed-desktop.png": "2deddac6aafef40641c1a7299b00a40c3cbf7aa14645dcd9e747776c640b34c7"
    },
    "review": {
      "desktop/held": {
        "capture": "apps/web/.pr-assets-history/run.wAXiGVIF/assets/wakeup-hold--held-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "Allow wakeups sits beside the hold explanation and retained draft.",
        "visual_verdict": "pass",
        "visual": "Status, action and draft are visible without clipping."
      },
      "desktop/blocked": {
        "capture": "apps/web/.pr-assets-history/run.wAXiGVIF/assets/wakeup-hold--blocked-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "The blocked alert offers one Resume action.",
        "visual_verdict": "pass",
        "visual": "Warning, cause and action remain readable above the composer."
      },
      "desktop/failed": {
        "capture": "apps/web/.pr-assets-history/run.wAXiGVIF/assets/wakeup-hold--failed-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "Failure feedback and retry are shown while Allow remains available.",
        "visual_verdict": "pass",
        "visual": "Failure copy is legible and does not obstruct the composer."
      }
    },
    "verdict": "pass",
    "resolution": "Recorded the passing current-main checks against the complete declared inputs."
  },
  {
    "id": "hold-journey",
    "attempt": 6,
    "revision": "4fd85c226b137d717c56f4e0f768c00d4329f343",
    "digest": "941470b1dbd98f68f7ebd14ff17f32e5a32a3b795ba9b1197db171239ba0291f",
    "command": "See Verification and linked evidence.",
    "observed": "Fresh production builds passed all seven desktop and five phone E2E cases. The hold and draft survived reload, Resume sent one message, Allow released the hold, OpenCode background work remained covered, and the settings-recovery journey passed. Reviewed fresh desktop and phone captures.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/final/post-rebase/e2e-382/logs/kandev-run.e2e.xAr08zuw.log",
      "~/.cache/kdev-control/runs/wakeup-hold/final/post-rebase/e2e-382/logs/kandev-run.e2e.jxUA1Qo6.log",
      "apps/web/.pr-assets-history/run.wAXiGVIF/assets/wakeup-hold--held-desktop.png",
      "apps/web/.pr-assets-history/run.wAXiGVIF/assets/wakeup-hold--blocked-desktop.png",
      "apps/web/.pr-assets/mobile-wakeup-hold--held-phone.png",
      "apps/web/.pr-assets/mobile-wakeup-hold--blocked-phone.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/final/post-rebase/e2e-382/logs/kandev-run.e2e.xAr08zuw.log": "d03cb3c954467cc154573d6f3611d8a678276016d3d8057de64aa1f74209125a",
      "~/.cache/kdev-control/runs/wakeup-hold/final/post-rebase/e2e-382/logs/kandev-run.e2e.jxUA1Qo6.log": "8006355320716c0a0048e175edcb0e1151b863e4f009785d42bafc7034b904bc",
      "apps/web/.pr-assets-history/run.wAXiGVIF/assets/wakeup-hold--held-desktop.png": "bf247e8ecb5cf16a82d3269905f086fa0b4b7f015205f7e24fba8d663249d02b",
      "apps/web/.pr-assets-history/run.wAXiGVIF/assets/wakeup-hold--blocked-desktop.png": "8cfa4c485e36c0c32f977401a3b646c368a1a90fa4b6f5d94fb9a3b117155ffb",
      "apps/web/.pr-assets/mobile-wakeup-hold--held-phone.png": "9d792bb62a309b3bb5879fa833e836e5bcd32330ed76ea59401a01e50e740d2a",
      "apps/web/.pr-assets/mobile-wakeup-hold--blocked-phone.png": "b1d2b6a26ffdc9f652f7cf4e357172fcf41f0d0aa15e23993fb653c163674a2a"
    },
    "proof_environment": "Local macOS production builds; Chromium 1280x720 and Pixel 5 emulation 393x727 at DPR 2.75 with the mock ACP provider.",
    "simulated_provider": true,
    "review": {
      "desktop/held": {
        "capture": "apps/web/.pr-assets-history/run.wAXiGVIF/assets/wakeup-hold--held-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "Allow wakeups stays beside the hold explanation and retained draft.",
        "visual_verdict": "pass",
        "visual": "Status, action and draft are visible without clipping."
      },
      "desktop/blocked": {
        "capture": "apps/web/.pr-assets-history/run.wAXiGVIF/assets/wakeup-hold--blocked-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "The blocked alert offers one Resume action while preserving the draft.",
        "visual_verdict": "pass",
        "visual": "Warning, cause and action remain readable above the composer."
      },
      "phone/held": {
        "capture": "apps/web/.pr-assets/mobile-wakeup-hold--held-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "Allow wakeups is directly reachable in the held chat.",
        "visual_verdict": "pass",
        "visual": "The action, explanation and draft fit the phone layout."
      },
      "phone/blocked": {
        "capture": "apps/web/.pr-assets/mobile-wakeup-hold--blocked-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "Resume remains directly available in the blocked state.",
        "visual_verdict": "pass",
        "visual": "The warning, cause and action wrap without horizontal overflow."
      }
    },
    "verdict": "pass",
    "resolution": "Recorded the passing current-main checks against the complete declared inputs."
  },
  {
    "id": "hold-actions",
    "attempt": 6,
    "revision": "5fedbf3404ec",
    "digest": "ebae80c997170cd82a2b102b01a4212615c2378fc324773ddb60cbb9426ec9f3",
    "command": "See Verification and linked evidence.",
    "observed": "Rerun after the PR review fixes: the work order verification commands passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/task-04-pr6251-fixup.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/task-04-pr6251-fixup.txt": "b1f2b7bfafba7664aed296449837cfdfb7ae4308fd67e84a88ec193035404037"
    },
    "verdict": "pass",
    "resolution": "Inputs changed by the PR 6251 review and CI fixes; verification was rerun."
  },
  {
    "id": "hold-component",
    "attempt": 7,
    "revision": "5fedbf3404ec",
    "digest": "ebae80c997170cd82a2b102b01a4212615c2378fc324773ddb60cbb9426ec9f3",
    "command": "See Verification and linked evidence.",
    "observed": "Rerun after the PR review fixes: the work order verification commands passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/task-04-pr6251-fixup.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/task-04-pr6251-fixup.txt": "b1f2b7bfafba7664aed296449837cfdfb7ae4308fd67e84a88ec193035404037",
      "~/.cache/kdev-control/runs/wakeup-hold/pr6251-captures/wakeup-hold--held-desktop.png": "750103f8fff4f01ced991defa4df8d69f66488663a7d41641e6ed2f5e7e958c1",
      "~/.cache/kdev-control/runs/wakeup-hold/pr6251-captures/wakeup-hold--blocked-desktop.png": "07c2460fb6b8f1122616432d5af6d676af94df9a5bcf025b8cb0427335e52b12",
      "~/.cache/kdev-control/runs/wakeup-hold/pr6251-captures/wakeup-hold--failed-desktop.png": "8b18cc7f020652d32cea8eeb7deb9368548a6aabe00bd698d4803e0cfacd29b3"
    },
    "verdict": "pass",
    "resolution": "Inputs changed by the PR 6251 review and CI fixes; verification was rerun.",
    "review": {
      "desktop/held": {
        "capture": "~/.cache/kdev-control/runs/wakeup-hold/pr6251-captures/wakeup-hold--held-desktop.png",
        "simplicity": "One banner with one action above the composer.",
        "visual": "Banner, button and draft are visible without clipping or overlap.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "desktop/blocked": {
        "capture": "~/.cache/kdev-control/runs/wakeup-hold/pr6251-captures/wakeup-hold--blocked-desktop.png",
        "simplicity": "One alert with one Resume agent action.",
        "visual": "Alert text and button are readable and the draft is kept.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "desktop/failed": {
        "capture": "~/.cache/kdev-control/runs/wakeup-hold/pr6251-captures/wakeup-hold--failed-desktop.png",
        "simplicity": "The same control stays with a short retry message.",
        "visual": "Error text sits beside the button without overlap.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      }
    }
  },
  {
    "id": "hold-journey",
    "attempt": 7,
    "revision": "5fedbf3404ec",
    "digest": "ebae80c997170cd82a2b102b01a4212615c2378fc324773ddb60cbb9426ec9f3",
    "command": "See Verification and linked evidence.",
    "observed": "Rerun after the PR review fixes: the work order verification commands passed, and the desktop and phone journeys passed on rebuilt artifacts.",
    "evidence": [
      "~/.cache/kdev-control/runs/wakeup-hold/task-04-pr6251-fixup.txt",
      "~/.cache/kdev-control/runs/wakeup-hold/pr6251-fixup-e2e.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/wakeup-hold/task-04-pr6251-fixup.txt": "b1f2b7bfafba7664aed296449837cfdfb7ae4308fd67e84a88ec193035404037",
      "~/.cache/kdev-control/runs/wakeup-hold/pr6251-fixup-e2e.txt": "68105d6112cddef6091ef304013903663dfe289f095235af365c9c309a5d5d4f",
      "~/.cache/kdev-control/runs/wakeup-hold/pr6251-captures/wakeup-hold--held-desktop.png": "750103f8fff4f01ced991defa4df8d69f66488663a7d41641e6ed2f5e7e958c1",
      "~/.cache/kdev-control/runs/wakeup-hold/pr6251-captures/wakeup-hold--blocked-desktop.png": "07c2460fb6b8f1122616432d5af6d676af94df9a5bcf025b8cb0427335e52b12",
      "~/.cache/kdev-control/runs/wakeup-hold/pr6251-captures/mobile-wakeup-hold--held-phone.png": "81534af61851c27b5ed556afb16a247fdb47dd38a816ed004bd6e4b0877854bc",
      "~/.cache/kdev-control/runs/wakeup-hold/pr6251-captures/mobile-wakeup-hold--blocked-phone.png": "79b77043e8d0dfa101ba86c68876f0c264b0ee8f4cb5bb007920024856024976"
    },
    "verdict": "pass",
    "resolution": "Inputs changed by the PR 6251 review and CI fixes; verification was rerun.",
    "review": {
      "desktop/held": {
        "capture": "~/.cache/kdev-control/runs/wakeup-hold/pr6251-captures/wakeup-hold--held-desktop.png",
        "simplicity": "One banner with one action above the composer.",
        "visual": "Banner, button and draft are visible without clipping or overlap.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "desktop/blocked": {
        "capture": "~/.cache/kdev-control/runs/wakeup-hold/pr6251-captures/wakeup-hold--blocked-desktop.png",
        "simplicity": "One alert with one Resume agent action.",
        "visual": "Alert text and button are readable and the draft is kept.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/held": {
        "capture": "~/.cache/kdev-control/runs/wakeup-hold/pr6251-captures/mobile-wakeup-hold--held-phone.png",
        "simplicity": "One banner with one large action.",
        "visual": "Text wraps cleanly and the target is large enough.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/blocked": {
        "capture": "~/.cache/kdev-control/runs/wakeup-hold/pr6251-captures/mobile-wakeup-hold--blocked-phone.png",
        "simplicity": "One alert with one large action.",
        "visual": "Text wraps cleanly with no horizontal overflow.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      }
    }
  }
]
```
