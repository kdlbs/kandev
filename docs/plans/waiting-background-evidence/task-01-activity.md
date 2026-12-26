---
id: "01-activity"
specification_version: 1
title: "Align waiting activity with provider evidence"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-DW-EVIDENCE-001
system_design:
  - ../../specs/disambiguate-waiting/system-design/background-evidence.md
acceptance_criteria:
  - AC-DW-EVIDENCE-001.1
  - AC-DW-EVIDENCE-001.2
  - AC-DW-EVIDENCE-001.3
---

# Task 01: Align waiting activity with provider evidence

## Summary

Carry verified root state into both terminal paths and reconcile late deltas. Update session snapshots, WebSocket events, epoch merges and localized composer details in all locales. Extend the mock fixture to reproduce the autonomous turn.

## In scope

Provider ordering, process match logging and desktop and phone activity.

## Out of scope

No new workflow moves, polling cadence, notification policy or storage schema.

## Acceptance

- No selected-session spinner or active chip at any point, sibling keeps task spinner.
- One job with details and spinner, then neither active indicator.
- Accessible process explanation only while live, no leaked controls or overflow, local redacted match log.

## ASCII UI preview

Waiting session, AC-DW-EVIDENCE-001.1 through .3

```text
Desktop sidebar     Fixed composer status            Open details
Before  (*) Task    [Continue working...]            -
Empty   ( ) Task    [Continue working...]            -
Active  (*) Task    [1 job] [Continue working...]    Job popover
Probe   (*) Task    [Process detected]               Process popover
                    [Continue working...]            Live process. Job details unavailable.

Phone session picker -> selected chat -> bottom drawer
Empty   ( ) Session    [Continue working...]
Active  (*) Session    [1 job]             -> Job details
Probe   (*) Session    [Process detected]  -> Process detected   [Close]
                       [Continue...]          Job details unavailable.
```

(*) means violet activity. ( ) means ordinary waiting. Before represents
the observed mismatch. Require one status entry above the input, with
no process controls. Labels and spacing are illustrative. Follow the
existing job viewer for touch targets, safe areas and scrolling within
the drawer. Keep send reachable with the keyboard open. Verify both
parked-background-work browser specs with narrow and translated labels.

[Combined preview](plan.md#ascii-ui-preview)

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/cmd/mock-agent/acp_preview.go",
    "apps/backend/cmd/mock-agent/handler.go",
    "apps/backend/internal/agent/runtime/lifecycle/event_types.go",
    "apps/backend/internal/agent/runtime/lifecycle/events.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/adapter_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/background_work.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/prompt.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/updates.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/updates_test.go",
    "apps/backend/internal/agentctl/server/api/agent.go",
    "apps/backend/internal/agentctl/server/api/background_probe_test.go",
    "apps/backend/internal/agentctl/server/api/server.go",
    "apps/backend/internal/agentctl/server/process/probe/cursor_linux.go",
    "apps/backend/internal/agentctl/server/process/probe/probe.go",
    "apps/backend/internal/agentctl/server/process/probe/probe_test.go",
    "apps/backend/internal/agentctl/server/process/probe/provider.go",
    "apps/backend/internal/agentctl/types/streams/agent.go",
    "apps/backend/internal/agentctl/types/streams/background_work.go",
    "apps/backend/internal/orchestrator/event_handlers_agent.go",
    "apps/backend/internal/orchestrator/event_handlers_background_work.go",
    "apps/backend/internal/orchestrator/event_handlers_streaming.go",
    "apps/backend/internal/orchestrator/parked_evidence_test.go",
    "apps/backend/internal/orchestrator/parked_projection.go",
    "apps/backend/internal/orchestrator/parked_projection_test.go",
    "apps/backend/internal/orchestrator/watcher/watcher.go",
    "apps/backend/internal/task/dto/dto.go",
    "apps/backend/internal/task/dto/parked_projection.go",
    "apps/web/components/task/chat/background-work/background-work-chip.tsx",
    "apps/web/components/task/chat/background-work/background-work.test.tsx",
    "apps/web/components/task/chat/chat-status-bar.test.tsx",
    "apps/web/components/task/chat/chat-status-bar.tsx",
    "apps/web/e2e/helpers/claude-shell-identity.ts",
    "apps/web/e2e/tests/session/claude-shell-identity.spec.ts",
    "apps/web/e2e/tests/session/mobile-claude-shell-identity.spec.ts",
    "apps/web/e2e/tests/task/mobile-parked-background-work.spec.ts",
    "apps/web/e2e/tests/task/parked-background-work-helpers.ts",
    "apps/web/e2e/tests/task/parked-background-work.spec.ts",
    "apps/web/lib/state/slices/session/session-merge.ts",
    "apps/web/lib/state/slices/session/session-slice.upsert.test.ts",
    "apps/web/lib/types/http.ts",
    "apps/web/lib/types/session-events.ts",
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
    "docs/specs/disambiguate-waiting/README.md"
  ],
  "scenarios": [
    {
      "id": "empty",
      "ac": [
        "AC-DW-EVIDENCE-001.1"
      ],
      "owner": "01-activity",
      "setup": "Claude job ends, independent output resumes with no turn_started, residual process and a blocked older probe",
      "action": "deliver idle with explicit empty background twice, release probe and reload with active sibling",
      "expected": "no selected-session spinner or active chip at any point, sibling keeps task spinner",
      "check": "TestBackgroundEvidence, TestParkedEvidence and both browser specs",
      "surfaces": [
        "desktop/empty",
        "phone/empty"
      ]
    },
    {
      "id": "active",
      "ac": [
        "AC-DW-EVIDENCE-001.2"
      ],
      "owner": "01-activity",
      "setup": "verified terminal active, probe unavailable",
      "action": "settle, inspect job, then end it and reconnect",
      "expected": "one job with details and spinner, then neither active indicator",
      "check": "TestParkedEvidence and both browser specs",
      "surfaces": [
        "desktop/active",
        "phone/active"
      ]
    },
    {
      "id": "fallback",
      "ac": [
        "AC-DW-EVIDENCE-001.3"
      ],
      "owner": "01-activity",
      "setup": "missing or partial snapshot and attested shell",
      "action": "script live, open details, dismiss, switch session, then return after unknown sample",
      "expected": "accessible process explanation only while live, no leaked controls or overflow, local redacted match log",
      "check": "TestProbeMatchDiagnostics, Vitest and both browser specs",
      "surfaces": [
        "desktop/fallback",
        "phone/fallback"
      ]
    }
  ]
}
```

## Verification

An older probe can override an empty list. Block it until after settlement and assert the entire revision sequence. Record failing then passing assertions, redacted diagnostic output and screenshots for each surface, including open details and recovery. Check focus return, safe areas and no clipped send control.

```bash
export CAPTURE_PR_ASSETS=1
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run 'Test(NativeAsyncStepCompletion|MaintenanceOnlyCompletion|BackgroundEvidence|Wire.*Background|WireUnsolicited|Parked|SettleParkedProjectionSync|ProbeMatchDiagnostics|HandleWSBackgroundProbe|EnrichParked|TaskParkedSnapshot|SampleParked|ClearParked|HandleAgentStreamEvent_TurnStarted|OnSessionStateChangedForParked)' ./internal/orchestrator ./internal/agentctl/server/adapter/transport/acpv2 ./internal/agentctl/server/process/probe ./internal/agentctl/server/api ./internal/task/dto)
(cd apps && pnpm install --frozen-lockfile)
(cd apps && pnpm --filter @kandev/web exec vitest run components/task/chat/background-work/background-work.test.tsx components/task/chat/chat-status-bar.test.tsx lib/state/slices/session/session-slice.upsert.test.ts)
(cd apps && pnpm --filter @kandev/web e2e:run --host --reuse-build --project chromium tests/task/parked-background-work.spec.ts tests/session/claude-shell-identity.spec.ts)
(cd apps && pnpm --filter @kandev/web e2e:run --host --reuse-build --project mobile-chrome tests/task/mobile-parked-background-work.spec.ts tests/session/mobile-claude-shell-identity.spec.ts)
git diff --check
```

## Files likely touched

- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/updates.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/background_work.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/adapter_test.go`
- `apps/backend/internal/orchestrator/parked_projection.go`
- `apps/backend/internal/orchestrator/parked_projection_test.go`
- `apps/backend/internal/orchestrator/event_handlers_streaming.go`
- `apps/backend/internal/agentctl/server/process/probe/probe.go`
- `apps/backend/internal/agentctl/server/process/probe/probe_test.go`
- `apps/backend/cmd/mock-agent/handler.go`
- `apps/web/lib/state/slices/session/session-merge.ts`
- `apps/web/components/task/chat/background-work/background-work-chip.tsx`
- `apps/web/components/task/chat/background-work/background-work.test.tsx`
- `apps/web/e2e/tests/task/parked-background-work.spec.ts`
- `apps/web/e2e/tests/task/mobile-parked-background-work.spec.ts`

## Dependencies

None.

## Risks

An older probe can override an empty list. Block it until after settlement and assert the entire revision sequence.

## Parallelism

`sequential`

## Inputs

Use the linked design and the existing fixtures listed in Scenarios.
Include any additional touched sources, translations and tests before recording evidence.

## Results

```json
[
  {
    "id": "empty",
    "attempt": 1,
    "revision": "f576f2dd2575 + local changes bound by digest",
    "digest": "5e0e281e815333878005b5568ff2822e271304dcfcb465d700bc30f3b4243e79",
    "observed": "TestBackgroundEvidence initially got nil for unknown. The adapter now distinguishes missing and complete empty lists. After the automatic response the live probe cannot restore the spinner and the chip stays cleared after reload.",
    "evidence": [
      "~/.cache/kdev-control/runs/parked-9a8aa699/go.log",
      "~/.cache/kdev-control/runs/parked-9a8aa699/parkred",
      "~/.cache/kdev-control/runs/parked-9a8aa699/parkvitfinal",
      "~/.cache/kdev-control/runs/parked-9a8aa699/desktop.log",
      "~/.cache/kdev-control/runs/parked-9a8aa699/phone.log"
    ],
    "verdict": "pass",
    "review": {
      "desktop/empty": {
        "capture": "~/.cache/kdev-control/runs/parked-9a8aa699/desk/claude-shell-identity--desktop-empty.png",
        "simplicity_verdict": "pass",
        "simplicity": "No extra control remains after completion.",
        "visual_verdict": "pass",
        "visual": "The finished check and clear composer agree after reload."
      },
      "phone/empty": {
        "capture": "~/.cache/kdev-control/runs/parked-9a8aa699/phone/mobile-claude-shell-identity--phone-empty.png",
        "simplicity_verdict": "pass",
        "simplicity": "The completed command stays in history with no active chip.",
        "visual_verdict": "pass",
        "visual": "The text field and action row fit below the transcript."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/parked-9a8aa699/desk/claude-shell-identity--desktop-empty.png": "d709f46042d1cbc464b52731bc043ac77e6b18c7e4afc4c8e1f8032ed8a14c31",
      "~/.cache/kdev-control/runs/parked-9a8aa699/desktop.log": "6adcc9c744e9d7dc55d9d15bac18d9aef2b3a130ab1bb29008232a47b7218bc1",
      "~/.cache/kdev-control/runs/parked-9a8aa699/go.log": "eafb45b0021817045b156f4a78307b8b37aa8ee4c53f9e075f4adb58c0bffd57",
      "~/.cache/kdev-control/runs/parked-9a8aa699/parkred": "ccffb3c182f878c5799545c9e76089d39f72326c82b3065024c1c0d6cb0008da",
      "~/.cache/kdev-control/runs/parked-9a8aa699/parkvitfinal": "9621a0c3516d8b5d2b13ca119cbf5fc46f93448adb8b996097e4224db5f4575d",
      "~/.cache/kdev-control/runs/parked-9a8aa699/phone.log": "347e448f0520839cce297ab3c4d2f93cac9192c7715397df222d9b04a2167f4d",
      "~/.cache/kdev-control/runs/parked-9a8aa699/phone/mobile-claude-shell-identity--phone-empty.png": "1522d8d4d6d6719addb7e1bc2d9a0fe1711e0918f0d089d7c75ea0103261887d"
    }
  },
  {
    "id": "active",
    "attempt": 1,
    "revision": "f576f2dd2575 + local changes bound by digest",
    "digest": "5e0e281e815333878005b5568ff2822e271304dcfcb465d700bc30f3b4243e79",
    "observed": "Tracked work wins over process detection and preserves job details, reload and stop behavior on both surfaces.",
    "evidence": [
      "~/.cache/kdev-control/runs/parked-9a8aa699/go.log",
      "~/.cache/kdev-control/runs/parked-9a8aa699/parkvitfinal",
      "~/.cache/kdev-control/runs/parked-9a8aa699/desktop.log",
      "~/.cache/kdev-control/runs/parked-9a8aa699/phone.log"
    ],
    "verdict": "pass",
    "review": {
      "desktop/active": {
        "capture": "~/.cache/kdev-control/runs/parked-9a8aa699/desk/claude-shell-identity--desktop-live.png",
        "simplicity_verdict": "pass",
        "simplicity": "Only the named job appears in the activity popover.",
        "visual_verdict": "pass",
        "visual": "The violet spinner agrees with the count and the job label fits."
      },
      "phone/active": {
        "capture": "~/.cache/kdev-control/runs/parked-9a8aa699/phone/mobile-claude-shell-identity--phone-live.png",
        "simplicity_verdict": "pass",
        "simplicity": "One named row links to job details.",
        "visual_verdict": "pass",
        "visual": "The title, timer, chevron and close control fit in the sheet."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/parked-9a8aa699/desk/claude-shell-identity--desktop-live.png": "8459423da479745e8034396517a024e9db61beed1d480737941e830261b7e771",
      "~/.cache/kdev-control/runs/parked-9a8aa699/desktop.log": "6adcc9c744e9d7dc55d9d15bac18d9aef2b3a130ab1bb29008232a47b7218bc1",
      "~/.cache/kdev-control/runs/parked-9a8aa699/go.log": "eafb45b0021817045b156f4a78307b8b37aa8ee4c53f9e075f4adb58c0bffd57",
      "~/.cache/kdev-control/runs/parked-9a8aa699/parkvitfinal": "9621a0c3516d8b5d2b13ca119cbf5fc46f93448adb8b996097e4224db5f4575d",
      "~/.cache/kdev-control/runs/parked-9a8aa699/phone.log": "347e448f0520839cce297ab3c4d2f93cac9192c7715397df222d9b04a2167f4d",
      "~/.cache/kdev-control/runs/parked-9a8aa699/phone/mobile-claude-shell-identity--phone-live.png": "57412023f1b5e57bd1e5bbcf2273733d81f63618a77d7f4cac7754df92913287"
    }
  },
  {
    "id": "fallback",
    "attempt": 1,
    "revision": "f576f2dd2575 + local changes bound by digest",
    "digest": "5e0e281e815333878005b5568ff2822e271304dcfcb465d700bc30f3b4243e79",
    "observed": "The initial browser fixture still had one tracked job. Ending that job while keeping the independent process live verified Process detected in both browsers. Go regressions cover late samples and restricted diagnostics.",
    "evidence": [
      "~/.cache/kdev-control/runs/parked-9a8aa699/go.log",
      "~/.cache/kdev-control/runs/parked-9a8aa699/parkvitfinal",
      "~/.cache/kdev-control/runs/parked-9a8aa699/desktop.log",
      "~/.cache/kdev-control/runs/parked-9a8aa699/phone.log"
    ],
    "verdict": "pass",
    "review": {
      "desktop/fallback": {
        "capture": "~/.cache/kdev-control/runs/parked-9a8aa699/desk/parked-background-work--process-details.png",
        "simplicity_verdict": "pass",
        "simplicity": "Process detected explains the spinner without offering job controls.",
        "visual_verdict": "pass",
        "visual": "The two-line description fits above the composer."
      },
      "phone/fallback": {
        "capture": "~/.cache/kdev-control/runs/parked-9a8aa699/phone/mobile-parked-background-work--process-details.png",
        "simplicity_verdict": "pass",
        "simplicity": "The sheet explains why job details are absent without adding actions.",
        "visual_verdict": "pass",
        "visual": "The title and wrapped description fit with margins on both sides."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/parked-9a8aa699/desk/parked-background-work--process-details.png": "92906f1ae9ef8e804eadfe59093b2bcf5b4521ed6a67f4802972bee94c0e468b",
      "~/.cache/kdev-control/runs/parked-9a8aa699/desktop.log": "6adcc9c744e9d7dc55d9d15bac18d9aef2b3a130ab1bb29008232a47b7218bc1",
      "~/.cache/kdev-control/runs/parked-9a8aa699/go.log": "eafb45b0021817045b156f4a78307b8b37aa8ee4c53f9e075f4adb58c0bffd57",
      "~/.cache/kdev-control/runs/parked-9a8aa699/parkvitfinal": "9621a0c3516d8b5d2b13ca119cbf5fc46f93448adb8b996097e4224db5f4575d",
      "~/.cache/kdev-control/runs/parked-9a8aa699/phone.log": "347e448f0520839cce297ab3c4d2f93cac9192c7715397df222d9b04a2167f4d",
      "~/.cache/kdev-control/runs/parked-9a8aa699/phone/mobile-parked-background-work--process-details.png": "77c729d76a791c7a4a16f97c201f667aefe4449a98842db61fbe5cc4dba42a37"
    }
  },
  {
    "id": "empty",
    "attempt": 2,
    "revision": "661c9e0d3f25 + local changes bound by digest",
    "digest": "295d2799cbb1e8100aecab1fc7b4095f2e7026a90d648b36cb674453bdcfc43c",
    "observed": "TestBackgroundEvidence initially got nil for unknown. The adapter now distinguishes missing and complete empty lists. After the automatic response the live probe cannot restore the spinner and the chip stays cleared after reload.",
    "evidence": [
      "~/.cache/kdev-control/runs/parked-9a8aa699/rebase-go.log",
      "~/.cache/kdev-control/runs/parked-9a8aa699/rebase-vitest.log",
      "~/.cache/kdev-control/runs/parked-9a8aa699/rebase-desktop.log",
      "~/.cache/kdev-control/runs/parked-9a8aa699/rebase-phone.log"
    ],
    "verdict": "pass",
    "review": {
      "desktop/empty": {
        "capture": "~/.cache/kdev-control/runs/parked-9a8aa699/rebase-desk/claude-shell-identity--desktop-empty.png",
        "simplicity_verdict": "pass",
        "simplicity": "No extra control remains after completion.",
        "visual_verdict": "pass",
        "visual": "The finished check and clear composer agree after reload."
      },
      "phone/empty": {
        "capture": "~/.cache/kdev-control/runs/parked-9a8aa699/rebase-phone/mobile-claude-shell-identity--phone-empty.png",
        "simplicity_verdict": "pass",
        "simplicity": "The completed command stays in history with no active chip.",
        "visual_verdict": "pass",
        "visual": "The text field and action row fit below the transcript."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/parked-9a8aa699/rebase-desk/claude-shell-identity--desktop-empty.png": "7a785ce6c3404b59a9678cb1c2c56829f90301afb24e19e2cdf86884bd98c2a0",
      "~/.cache/kdev-control/runs/parked-9a8aa699/rebase-desktop.log": "d5389a325a332573fd8caa3ea9840b6f3485dec002b520aaef26631867dd14f7",
      "~/.cache/kdev-control/runs/parked-9a8aa699/rebase-go.log": "ce38b0a4da30a37555c5ecd14de675cd92907372e937c22a60e82ffe516d70fe",
      "~/.cache/kdev-control/runs/parked-9a8aa699/rebase-phone.log": "52e048a67032455f214eda04311306214e6753e0d73a83a110afb80ac693e529",
      "~/.cache/kdev-control/runs/parked-9a8aa699/rebase-phone/mobile-claude-shell-identity--phone-empty.png": "d7a0cfc4d3fb8069ccbd428a7683487fae09463961e5f7c0649bdf023e79e413",
      "~/.cache/kdev-control/runs/parked-9a8aa699/rebase-vitest.log": "49417b0f1246d43156e6adf8dc125f0fc4b242c859d295a7b2af67b4bd2c6d4d"
    },
    "resolution": "Rebased on main and reran the affected checks."
  },
  {
    "id": "active",
    "attempt": 2,
    "revision": "661c9e0d3f25 + local changes bound by digest",
    "digest": "295d2799cbb1e8100aecab1fc7b4095f2e7026a90d648b36cb674453bdcfc43c",
    "observed": "Tracked work wins over process detection and preserves job details, reload and stop behavior on both surfaces.",
    "evidence": [
      "~/.cache/kdev-control/runs/parked-9a8aa699/rebase-go.log",
      "~/.cache/kdev-control/runs/parked-9a8aa699/rebase-vitest.log",
      "~/.cache/kdev-control/runs/parked-9a8aa699/rebase-desktop.log",
      "~/.cache/kdev-control/runs/parked-9a8aa699/rebase-phone.log"
    ],
    "verdict": "pass",
    "review": {
      "desktop/active": {
        "capture": "~/.cache/kdev-control/runs/parked-9a8aa699/rebase-desk/claude-shell-identity--desktop-live.png",
        "simplicity_verdict": "pass",
        "simplicity": "Only the named job appears in the activity popover.",
        "visual_verdict": "pass",
        "visual": "The violet spinner agrees with the count and the job label fits."
      },
      "phone/active": {
        "capture": "~/.cache/kdev-control/runs/parked-9a8aa699/rebase-phone/mobile-claude-shell-identity--phone-live.png",
        "simplicity_verdict": "pass",
        "simplicity": "One named row links to job details.",
        "visual_verdict": "pass",
        "visual": "The title, timer, chevron and close control fit in the sheet."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/parked-9a8aa699/rebase-desk/claude-shell-identity--desktop-live.png": "31a9f92349bcd34ffc14530217a7b837a8b329fffa8af0f928b3df4d2d6e5865",
      "~/.cache/kdev-control/runs/parked-9a8aa699/rebase-desktop.log": "d5389a325a332573fd8caa3ea9840b6f3485dec002b520aaef26631867dd14f7",
      "~/.cache/kdev-control/runs/parked-9a8aa699/rebase-go.log": "ce38b0a4da30a37555c5ecd14de675cd92907372e937c22a60e82ffe516d70fe",
      "~/.cache/kdev-control/runs/parked-9a8aa699/rebase-phone.log": "52e048a67032455f214eda04311306214e6753e0d73a83a110afb80ac693e529",
      "~/.cache/kdev-control/runs/parked-9a8aa699/rebase-phone/mobile-claude-shell-identity--phone-live.png": "3a878ea810d0958f5b12db2eaa11b729364858bbc86d64baadcd120eec0d0c0e",
      "~/.cache/kdev-control/runs/parked-9a8aa699/rebase-vitest.log": "49417b0f1246d43156e6adf8dc125f0fc4b242c859d295a7b2af67b4bd2c6d4d"
    },
    "resolution": "Rebased on main and reran the affected checks."
  },
  {
    "id": "fallback",
    "attempt": 2,
    "revision": "661c9e0d3f25 + local changes bound by digest",
    "digest": "295d2799cbb1e8100aecab1fc7b4095f2e7026a90d648b36cb674453bdcfc43c",
    "observed": "The initial browser fixture still had one tracked job. Ending that job while keeping the independent process live verified Process detected in both browsers. Go regressions cover late samples and restricted diagnostics.",
    "evidence": [
      "~/.cache/kdev-control/runs/parked-9a8aa699/rebase-go.log",
      "~/.cache/kdev-control/runs/parked-9a8aa699/rebase-vitest.log",
      "~/.cache/kdev-control/runs/parked-9a8aa699/rebase-desktop.log",
      "~/.cache/kdev-control/runs/parked-9a8aa699/rebase-phone.log"
    ],
    "verdict": "pass",
    "review": {
      "desktop/fallback": {
        "capture": "~/.cache/kdev-control/runs/parked-9a8aa699/rebase-desk/parked-background-work--process-details.png",
        "simplicity_verdict": "pass",
        "simplicity": "Process detected explains the spinner without offering job controls.",
        "visual_verdict": "pass",
        "visual": "The two-line description fits above the composer."
      },
      "phone/fallback": {
        "capture": "~/.cache/kdev-control/runs/parked-9a8aa699/rebase-phone/mobile-parked-background-work--process-details.png",
        "simplicity_verdict": "pass",
        "simplicity": "The sheet explains why job details are absent without adding actions.",
        "visual_verdict": "pass",
        "visual": "The title and wrapped description fit with margins on both sides."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/parked-9a8aa699/rebase-desk/parked-background-work--process-details.png": "b7fb07fc22cce897ccce54eefa242f9304ca1acb58cbba940432678bce99e992",
      "~/.cache/kdev-control/runs/parked-9a8aa699/rebase-desktop.log": "d5389a325a332573fd8caa3ea9840b6f3485dec002b520aaef26631867dd14f7",
      "~/.cache/kdev-control/runs/parked-9a8aa699/rebase-go.log": "ce38b0a4da30a37555c5ecd14de675cd92907372e937c22a60e82ffe516d70fe",
      "~/.cache/kdev-control/runs/parked-9a8aa699/rebase-phone.log": "52e048a67032455f214eda04311306214e6753e0d73a83a110afb80ac693e529",
      "~/.cache/kdev-control/runs/parked-9a8aa699/rebase-phone/mobile-parked-background-work--process-details.png": "7854ec2bf867443208611ae24721c2473c7bb4241aa78b4fd5a3f6d93f5cd682",
      "~/.cache/kdev-control/runs/parked-9a8aa699/rebase-vitest.log": "49417b0f1246d43156e6adf8dc125f0fc4b242c859d295a7b2af67b4bd2c6d4d"
    },
    "resolution": "Rebased on main and reran the affected checks."
  },
  {
    "id": "empty",
    "attempt": 3,
    "revision": "661c9e0d3f25 + local changes bound by digest",
    "digest": "27d48b3a06c362cb17565dd426b0992b60485ea8b831faf2f8bca14c45fa27bf",
    "observed": "TestBackgroundEvidence initially got nil for unknown. The adapter now distinguishes missing and complete empty lists. After the automatic response the live probe cannot restore the spinner and the chip stays cleared after reload.",
    "evidence": [
      "~/.cache/kdev-control/runs/parked-9a8aa699/rebase-go.log",
      "~/.cache/kdev-control/runs/parked-9a8aa699/lint-fix-vitest.log",
      "~/.cache/kdev-control/runs/parked-9a8aa699/lint-fix-desktop.log",
      "~/.cache/kdev-control/runs/parked-9a8aa699/lint-fix-phone.log"
    ],
    "verdict": "pass",
    "review": {
      "desktop/empty": {
        "capture": "~/.cache/kdev-control/runs/parked-9a8aa699/lint-fix-desk/claude-shell-identity--desktop-empty.png",
        "simplicity_verdict": "pass",
        "simplicity": "No extra control remains after completion.",
        "visual_verdict": "pass",
        "visual": "The finished check and clear composer agree after reload."
      },
      "phone/empty": {
        "capture": "~/.cache/kdev-control/runs/parked-9a8aa699/lint-fix-phone/mobile-claude-shell-identity--phone-empty.png",
        "simplicity_verdict": "pass",
        "simplicity": "The completed command stays in history with no active chip.",
        "visual_verdict": "pass",
        "visual": "The text field and action row fit below the transcript."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/parked-9a8aa699/lint-fix-desk/claude-shell-identity--desktop-empty.png": "0ca94fb54739c166e112b95540faa344bc7478b1b85db8bc02384cd601c4b135",
      "~/.cache/kdev-control/runs/parked-9a8aa699/lint-fix-desktop.log": "e46f08373e58820d2eb42d2926bf660319dfbde18d5e078fca74b0a401def79a",
      "~/.cache/kdev-control/runs/parked-9a8aa699/lint-fix-phone.log": "c587896185a80c11d6f057968fede2cad1403f565e4b9740ce3ecb52756c6449",
      "~/.cache/kdev-control/runs/parked-9a8aa699/lint-fix-phone/mobile-claude-shell-identity--phone-empty.png": "b9a7d6afbcec6f22027a713548b5680fdb106aaf1b604dba4efd73df07ecc30e",
      "~/.cache/kdev-control/runs/parked-9a8aa699/lint-fix-vitest.log": "448417425b08d7872b6ab3516f0df21225af8b72fdd45839522cb67fa7dc33c8",
      "~/.cache/kdev-control/runs/parked-9a8aa699/rebase-go.log": "ce38b0a4da30a37555c5ecd14de675cd92907372e937c22a60e82ffe516d70fe"
    },
    "resolution": "Simplified the frontend selectors and merge branches to pass the commit lint limits, then reran frontend tests and browser journeys. Backend inputs kept the rebased Go evidence."
  },
  {
    "id": "active",
    "attempt": 3,
    "revision": "661c9e0d3f25 + local changes bound by digest",
    "digest": "27d48b3a06c362cb17565dd426b0992b60485ea8b831faf2f8bca14c45fa27bf",
    "observed": "Tracked work wins over process detection and preserves job details, reload and stop behavior on both surfaces.",
    "evidence": [
      "~/.cache/kdev-control/runs/parked-9a8aa699/rebase-go.log",
      "~/.cache/kdev-control/runs/parked-9a8aa699/lint-fix-vitest.log",
      "~/.cache/kdev-control/runs/parked-9a8aa699/lint-fix-desktop.log",
      "~/.cache/kdev-control/runs/parked-9a8aa699/lint-fix-phone.log"
    ],
    "verdict": "pass",
    "review": {
      "desktop/active": {
        "capture": "~/.cache/kdev-control/runs/parked-9a8aa699/lint-fix-desk/claude-shell-identity--desktop-live.png",
        "simplicity_verdict": "pass",
        "simplicity": "Only the named job appears in the activity popover.",
        "visual_verdict": "pass",
        "visual": "The violet spinner agrees with the count and the job label fits."
      },
      "phone/active": {
        "capture": "~/.cache/kdev-control/runs/parked-9a8aa699/lint-fix-phone/mobile-claude-shell-identity--phone-live.png",
        "simplicity_verdict": "pass",
        "simplicity": "One named row links to job details.",
        "visual_verdict": "pass",
        "visual": "The title, timer, chevron and close control fit in the sheet."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/parked-9a8aa699/lint-fix-desk/claude-shell-identity--desktop-live.png": "e88237880ecbd96d102412b06293fda6441489da32c7864f5fe49a6c43cb8511",
      "~/.cache/kdev-control/runs/parked-9a8aa699/lint-fix-desktop.log": "e46f08373e58820d2eb42d2926bf660319dfbde18d5e078fca74b0a401def79a",
      "~/.cache/kdev-control/runs/parked-9a8aa699/lint-fix-phone.log": "c587896185a80c11d6f057968fede2cad1403f565e4b9740ce3ecb52756c6449",
      "~/.cache/kdev-control/runs/parked-9a8aa699/lint-fix-phone/mobile-claude-shell-identity--phone-live.png": "2e6b54022ff0c6b18778054c03d2a8383aa8d92f072a75aff5f2d934bf0534ba",
      "~/.cache/kdev-control/runs/parked-9a8aa699/lint-fix-vitest.log": "448417425b08d7872b6ab3516f0df21225af8b72fdd45839522cb67fa7dc33c8",
      "~/.cache/kdev-control/runs/parked-9a8aa699/rebase-go.log": "ce38b0a4da30a37555c5ecd14de675cd92907372e937c22a60e82ffe516d70fe"
    },
    "resolution": "Simplified the frontend selectors and merge branches to pass the commit lint limits, then reran frontend tests and browser journeys. Backend inputs kept the rebased Go evidence."
  },
  {
    "id": "fallback",
    "attempt": 3,
    "revision": "661c9e0d3f25 + local changes bound by digest",
    "digest": "27d48b3a06c362cb17565dd426b0992b60485ea8b831faf2f8bca14c45fa27bf",
    "observed": "The initial browser fixture still had one tracked job. Ending that job while keeping the independent process live verified Process detected in both browsers. Go regressions cover late samples and restricted diagnostics.",
    "evidence": [
      "~/.cache/kdev-control/runs/parked-9a8aa699/rebase-go.log",
      "~/.cache/kdev-control/runs/parked-9a8aa699/lint-fix-vitest.log",
      "~/.cache/kdev-control/runs/parked-9a8aa699/lint-fix-desktop.log",
      "~/.cache/kdev-control/runs/parked-9a8aa699/lint-fix-phone.log"
    ],
    "verdict": "pass",
    "review": {
      "desktop/fallback": {
        "capture": "~/.cache/kdev-control/runs/parked-9a8aa699/lint-fix-desk/parked-background-work--process-details.png",
        "simplicity_verdict": "pass",
        "simplicity": "Process detected explains the spinner without offering job controls.",
        "visual_verdict": "pass",
        "visual": "The two-line description fits above the composer."
      },
      "phone/fallback": {
        "capture": "~/.cache/kdev-control/runs/parked-9a8aa699/lint-fix-phone/mobile-parked-background-work--process-details.png",
        "simplicity_verdict": "pass",
        "simplicity": "The sheet explains why job details are absent without adding actions.",
        "visual_verdict": "pass",
        "visual": "The title and wrapped description fit with margins on both sides."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/parked-9a8aa699/lint-fix-desk/parked-background-work--process-details.png": "57cdc1f5621f7554f7849eeff434c8551b80c0bdf3123ac180f362037b378db4",
      "~/.cache/kdev-control/runs/parked-9a8aa699/lint-fix-desktop.log": "e46f08373e58820d2eb42d2926bf660319dfbde18d5e078fca74b0a401def79a",
      "~/.cache/kdev-control/runs/parked-9a8aa699/lint-fix-phone.log": "c587896185a80c11d6f057968fede2cad1403f565e4b9740ce3ecb52756c6449",
      "~/.cache/kdev-control/runs/parked-9a8aa699/lint-fix-phone/mobile-parked-background-work--process-details.png": "089d6b85848334a24276970db76b985e3803696d11186b46914b6f1d16aea3f5",
      "~/.cache/kdev-control/runs/parked-9a8aa699/lint-fix-vitest.log": "448417425b08d7872b6ab3516f0df21225af8b72fdd45839522cb67fa7dc33c8",
      "~/.cache/kdev-control/runs/parked-9a8aa699/rebase-go.log": "ce38b0a4da30a37555c5ecd14de675cd92907372e937c22a60e82ffe516d70fe"
    },
    "resolution": "Simplified the frontend selectors and merge branches to pass the commit lint limits, then reran frontend tests and browser journeys. Backend inputs kept the rebased Go evidence."
  },
  {
    "id": "empty",
    "attempt": 4,
    "revision": "6e86e1003fee + fixup bound by digest",
    "digest": "43d739679a29a326820dd78b88f8391c3296f227f180b3e1218113486b80e21f",
    "observed": "The idle empty-list regression first produced no event. A metadata-only background event now clears the projection without an extra probe.",
    "evidence": [
      "~/.cache/kdev-control/runs/parked-9a8aa699/fix-green.log",
      "~/.cache/kdev-control/runs/parked-9a8aa699/fix-idle-red.log",
      "~/.cache/kdev-control/runs/parked-9a8aa699/fix-acp-final.log",
      "~/.cache/kdev-control/runs/parked-9a8aa699/lint-fix-desktop.log",
      "~/.cache/kdev-control/runs/parked-9a8aa699/lint-fix-phone.log"
    ],
    "verdict": "pass",
    "review": {
      "desktop/empty": {
        "capture": "~/.cache/kdev-control/runs/parked-9a8aa699/lint-fix-desk/claude-shell-identity--desktop-empty.png",
        "simplicity_verdict": "pass",
        "simplicity": "No extra control remains after completion.",
        "visual_verdict": "pass",
        "visual": "The finished check and clear composer agree after reload."
      },
      "phone/empty": {
        "capture": "~/.cache/kdev-control/runs/parked-9a8aa699/lint-fix-phone/mobile-claude-shell-identity--phone-empty.png",
        "simplicity_verdict": "pass",
        "simplicity": "The completed command stays in history with no active chip.",
        "visual_verdict": "pass",
        "visual": "The text field and action row fit below the transcript."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/parked-9a8aa699/fix-acp-final.log": "9ab1f2c32334e56c3031ad0eda46479e5656db544cbfb9c3ce78a8b89e106dce",
      "~/.cache/kdev-control/runs/parked-9a8aa699/fix-green.log": "46da16d98a9551c87039808b7f0529b532951c8bc5eee6d0805ca96a5db41262",
      "~/.cache/kdev-control/runs/parked-9a8aa699/fix-idle-red.log": "bc29cabb815e540f73960942d25ac21e2cc3036f5e2d2633b4161ae2893e5c66",
      "~/.cache/kdev-control/runs/parked-9a8aa699/lint-fix-desk/claude-shell-identity--desktop-empty.png": "0ca94fb54739c166e112b95540faa344bc7478b1b85db8bc02384cd601c4b135",
      "~/.cache/kdev-control/runs/parked-9a8aa699/lint-fix-desktop.log": "e46f08373e58820d2eb42d2926bf660319dfbde18d5e078fca74b0a401def79a",
      "~/.cache/kdev-control/runs/parked-9a8aa699/lint-fix-phone.log": "c587896185a80c11d6f057968fede2cad1403f565e4b9740ce3ecb52756c6449",
      "~/.cache/kdev-control/runs/parked-9a8aa699/lint-fix-phone/mobile-claude-shell-identity--phone-empty.png": "b9a7d6afbcec6f22027a713548b5680fdb106aaf1b604dba4efd73df07ecc30e"
    },
    "resolution": "Addressed PR review feedback and reran the affected Go checks. Reused the visual review because layout and copy were unchanged."
  },
  {
    "id": "active",
    "attempt": 4,
    "revision": "6e86e1003fee + fixup bound by digest",
    "digest": "43d739679a29a326820dd78b88f8391c3296f227f180b3e1218113486b80e21f",
    "observed": "An active job observation survives later foreground chunks and remains the authority when the turn settles.",
    "evidence": [
      "~/.cache/kdev-control/runs/parked-9a8aa699/fix-green.log",
      "~/.cache/kdev-control/runs/parked-9a8aa699/fix-idle-red.log",
      "~/.cache/kdev-control/runs/parked-9a8aa699/fix-acp-final.log",
      "~/.cache/kdev-control/runs/parked-9a8aa699/lint-fix-desktop.log",
      "~/.cache/kdev-control/runs/parked-9a8aa699/lint-fix-phone.log"
    ],
    "verdict": "pass",
    "review": {
      "desktop/active": {
        "capture": "~/.cache/kdev-control/runs/parked-9a8aa699/lint-fix-desk/claude-shell-identity--desktop-live.png",
        "simplicity_verdict": "pass",
        "simplicity": "Only the named job appears in the activity popover.",
        "visual_verdict": "pass",
        "visual": "The violet spinner agrees with the count and the job label fits."
      },
      "phone/active": {
        "capture": "~/.cache/kdev-control/runs/parked-9a8aa699/lint-fix-phone/mobile-claude-shell-identity--phone-live.png",
        "simplicity_verdict": "pass",
        "simplicity": "One named row links to job details.",
        "visual_verdict": "pass",
        "visual": "The title, timer, chevron and close control fit in the sheet."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/parked-9a8aa699/fix-acp-final.log": "9ab1f2c32334e56c3031ad0eda46479e5656db544cbfb9c3ce78a8b89e106dce",
      "~/.cache/kdev-control/runs/parked-9a8aa699/fix-green.log": "46da16d98a9551c87039808b7f0529b532951c8bc5eee6d0805ca96a5db41262",
      "~/.cache/kdev-control/runs/parked-9a8aa699/fix-idle-red.log": "bc29cabb815e540f73960942d25ac21e2cc3036f5e2d2633b4161ae2893e5c66",
      "~/.cache/kdev-control/runs/parked-9a8aa699/lint-fix-desk/claude-shell-identity--desktop-live.png": "e88237880ecbd96d102412b06293fda6441489da32c7864f5fe49a6c43cb8511",
      "~/.cache/kdev-control/runs/parked-9a8aa699/lint-fix-desktop.log": "e46f08373e58820d2eb42d2926bf660319dfbde18d5e078fca74b0a401def79a",
      "~/.cache/kdev-control/runs/parked-9a8aa699/lint-fix-phone.log": "c587896185a80c11d6f057968fede2cad1403f565e4b9740ce3ecb52756c6449",
      "~/.cache/kdev-control/runs/parked-9a8aa699/lint-fix-phone/mobile-claude-shell-identity--phone-live.png": "2e6b54022ff0c6b18778054c03d2a8383aa8d92f072a75aff5f2d934bf0534ba"
    },
    "resolution": "Addressed PR review feedback and reran the affected Go checks. Reused the visual review because layout and copy were unchanged."
  },
  {
    "id": "fallback",
    "attempt": 4,
    "revision": "6e86e1003fee + fixup bound by digest",
    "digest": "43d739679a29a326820dd78b88f8391c3296f227f180b3e1218113486b80e21f",
    "observed": "The activity event keeps the process source and parked flag in the same revision. Switching from probe evidence to a provider job advances the session revision without changing the task aggregate.",
    "evidence": [
      "~/.cache/kdev-control/runs/parked-9a8aa699/fix-green.log",
      "~/.cache/kdev-control/runs/parked-9a8aa699/fix-idle-red.log",
      "~/.cache/kdev-control/runs/parked-9a8aa699/fix-acp-final.log",
      "~/.cache/kdev-control/runs/parked-9a8aa699/lint-fix-desktop.log",
      "~/.cache/kdev-control/runs/parked-9a8aa699/lint-fix-phone.log"
    ],
    "verdict": "pass",
    "review": {
      "desktop/fallback": {
        "capture": "~/.cache/kdev-control/runs/parked-9a8aa699/lint-fix-desk/parked-background-work--process-details.png",
        "simplicity_verdict": "pass",
        "simplicity": "Process detected explains the spinner without offering job controls.",
        "visual_verdict": "pass",
        "visual": "The two-line description fits above the composer."
      },
      "phone/fallback": {
        "capture": "~/.cache/kdev-control/runs/parked-9a8aa699/lint-fix-phone/mobile-parked-background-work--process-details.png",
        "simplicity_verdict": "pass",
        "simplicity": "The sheet explains why job details are absent without adding actions.",
        "visual_verdict": "pass",
        "visual": "The title and wrapped description fit with margins on both sides."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/parked-9a8aa699/fix-acp-final.log": "9ab1f2c32334e56c3031ad0eda46479e5656db544cbfb9c3ce78a8b89e106dce",
      "~/.cache/kdev-control/runs/parked-9a8aa699/fix-green.log": "46da16d98a9551c87039808b7f0529b532951c8bc5eee6d0805ca96a5db41262",
      "~/.cache/kdev-control/runs/parked-9a8aa699/fix-idle-red.log": "bc29cabb815e540f73960942d25ac21e2cc3036f5e2d2633b4161ae2893e5c66",
      "~/.cache/kdev-control/runs/parked-9a8aa699/lint-fix-desk/parked-background-work--process-details.png": "57cdc1f5621f7554f7849eeff434c8551b80c0bdf3123ac180f362037b378db4",
      "~/.cache/kdev-control/runs/parked-9a8aa699/lint-fix-desktop.log": "e46f08373e58820d2eb42d2926bf660319dfbde18d5e078fca74b0a401def79a",
      "~/.cache/kdev-control/runs/parked-9a8aa699/lint-fix-phone.log": "c587896185a80c11d6f057968fede2cad1403f565e4b9740ce3ecb52756c6449",
      "~/.cache/kdev-control/runs/parked-9a8aa699/lint-fix-phone/mobile-parked-background-work--process-details.png": "089d6b85848334a24276970db76b985e3803696d11186b46914b6f1d16aea3f5"
    },
    "resolution": "Addressed PR review feedback and reran the affected Go checks. Reused the visual review because layout and copy were unchanged."
  },
  {
    "id": "empty",
    "attempt": 5,
    "revision": "7f8706548cf3 + fixup bound by digest",
    "digest": "74517054f1706545c5444600137d92fe5c6cf9737a6ec21fd57a5a05d14de6ac",
    "observed": "The missing-report regression first failed because loss of coverage was silent. A metadata-only idle event now withdraws the earlier empty observation and restores process fallback while the process remains live.",
    "evidence": [
      "~/.cache/kdev-control/runs/parked-9a8aa699/coverage-go.log",
      "~/.cache/kdev-control/runs/parked-9a8aa699/coverage-parked-final.log",
      "~/.cache/kdev-control/runs/parked-9a8aa699/coverage-acp-final.log",
      "~/.cache/kdev-control/runs/parked-9a8aa699/fix-coverage-red.log",
      "~/.cache/kdev-control/runs/parked-9a8aa699/fix-focus-red.log",
      "~/.cache/kdev-control/runs/parked-9a8aa699/coverage-web.log",
      "~/.cache/kdev-control/runs/parked-9a8aa699/coverage-desktop.log",
      "~/.cache/kdev-control/runs/parked-9a8aa699/coverage-phone.log"
    ],
    "verdict": "pass",
    "review": {
      "desktop/empty": {
        "capture": "~/.cache/kdev-control/runs/parked-9a8aa699/coverage-desk/claude-shell-identity--desktop-empty.png",
        "simplicity_verdict": "pass",
        "simplicity": "No extra control remains after completion.",
        "visual_verdict": "pass",
        "visual": "The finished check and clear composer agree after reload."
      },
      "phone/empty": {
        "capture": "~/.cache/kdev-control/runs/parked-9a8aa699/coverage-phone/mobile-claude-shell-identity--phone-empty.png",
        "simplicity_verdict": "pass",
        "simplicity": "The completed command stays in history with no active chip.",
        "visual_verdict": "pass",
        "visual": "The text field and action row fit below the transcript."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/parked-9a8aa699/coverage-acp-final.log": "d57cc3980d6959717349bb6f40a4ea51bb0eae48f078f7261bb34ad7c7a43de4",
      "~/.cache/kdev-control/runs/parked-9a8aa699/coverage-desk/claude-shell-identity--desktop-empty.png": "e1b6863609c93322d0c83548f5ba02813fe13d6e3287f3c5f9c6f235915c5890",
      "~/.cache/kdev-control/runs/parked-9a8aa699/coverage-desktop.log": "89e4a728123a581f2d1584a1cbac85e6433319bfdba8db2cdf09f8b1c9d0f6de",
      "~/.cache/kdev-control/runs/parked-9a8aa699/coverage-go.log": "9bf912210d8d5a6cde6743aefed3b19d22baaf8b0902c9e4d9cd33a2e1a7df0c",
      "~/.cache/kdev-control/runs/parked-9a8aa699/coverage-parked-final.log": "14b40dbd98cc66f3af445957705c8f54b4ec6189dfb7e76f9c62830e460f6816",
      "~/.cache/kdev-control/runs/parked-9a8aa699/coverage-phone.log": "83855ac10d5f6b6d9e9d6dece248591b973daadd118af90decd576d0aa3f1df3",
      "~/.cache/kdev-control/runs/parked-9a8aa699/coverage-phone/mobile-claude-shell-identity--phone-empty.png": "497cae95f282652b96c759140accecad82af20c5589ad17d9e2788eeab4a292e",
      "~/.cache/kdev-control/runs/parked-9a8aa699/coverage-web.log": "9c461fe436776d7e8e6e1cdf029cc63c61f4d3793956e3e52e2546663a98a314",
      "~/.cache/kdev-control/runs/parked-9a8aa699/fix-coverage-red.log": "739eb233d3350ea4c9fd454dc27493d72bfba1f83bab63ae5f547ee1dcae2e99",
      "~/.cache/kdev-control/runs/parked-9a8aa699/fix-focus-red.log": "7230a791f4fd62b266ee4ba94c28520b9e052709e579ae9c81ac57d8f9db2d87"
    },
    "resolution": "Addressed CodeRabbit's findings on coverage changes, delayed completion, probe lookup races and process chip accessibility."
  },
  {
    "id": "active",
    "attempt": 5,
    "revision": "7f8706548cf3 + fixup bound by digest",
    "digest": "74517054f1706545c5444600137d92fe5c6cf9737a6ec21fd57a5a05d14de6ac",
    "observed": "An unresolved listed child no longer certifies emptiness. A delayed prompt reply carries the latest report. New probe tests establish that a failed older lookup cannot erase a newer report.",
    "evidence": [
      "~/.cache/kdev-control/runs/parked-9a8aa699/coverage-go.log",
      "~/.cache/kdev-control/runs/parked-9a8aa699/coverage-parked-final.log",
      "~/.cache/kdev-control/runs/parked-9a8aa699/coverage-acp-final.log",
      "~/.cache/kdev-control/runs/parked-9a8aa699/fix-coverage-red.log",
      "~/.cache/kdev-control/runs/parked-9a8aa699/fix-focus-red.log",
      "~/.cache/kdev-control/runs/parked-9a8aa699/coverage-web.log",
      "~/.cache/kdev-control/runs/parked-9a8aa699/coverage-desktop.log",
      "~/.cache/kdev-control/runs/parked-9a8aa699/coverage-phone.log"
    ],
    "verdict": "pass",
    "review": {
      "desktop/active": {
        "capture": "~/.cache/kdev-control/runs/parked-9a8aa699/coverage-desk/claude-shell-identity--desktop-live.png",
        "simplicity_verdict": "pass",
        "simplicity": "Only the named job appears in the activity popover.",
        "visual_verdict": "pass",
        "visual": "The violet spinner agrees with the count and the job label fits."
      },
      "phone/active": {
        "capture": "~/.cache/kdev-control/runs/parked-9a8aa699/coverage-phone/mobile-claude-shell-identity--phone-live.png",
        "simplicity_verdict": "pass",
        "simplicity": "One named row links to job details.",
        "visual_verdict": "pass",
        "visual": "The title, timer, chevron and close control fit in the sheet."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/parked-9a8aa699/coverage-acp-final.log": "d57cc3980d6959717349bb6f40a4ea51bb0eae48f078f7261bb34ad7c7a43de4",
      "~/.cache/kdev-control/runs/parked-9a8aa699/coverage-desk/claude-shell-identity--desktop-live.png": "ed94ccd57d529f4f15c4a90744e212ac860d085257f87d8671bdc61cd8a00cc3",
      "~/.cache/kdev-control/runs/parked-9a8aa699/coverage-desktop.log": "89e4a728123a581f2d1584a1cbac85e6433319bfdba8db2cdf09f8b1c9d0f6de",
      "~/.cache/kdev-control/runs/parked-9a8aa699/coverage-go.log": "9bf912210d8d5a6cde6743aefed3b19d22baaf8b0902c9e4d9cd33a2e1a7df0c",
      "~/.cache/kdev-control/runs/parked-9a8aa699/coverage-parked-final.log": "14b40dbd98cc66f3af445957705c8f54b4ec6189dfb7e76f9c62830e460f6816",
      "~/.cache/kdev-control/runs/parked-9a8aa699/coverage-phone.log": "83855ac10d5f6b6d9e9d6dece248591b973daadd118af90decd576d0aa3f1df3",
      "~/.cache/kdev-control/runs/parked-9a8aa699/coverage-phone/mobile-claude-shell-identity--phone-live.png": "3fada852dd73d98f96e8bbb5c19a0a28aaadc89bac2b64d5a90e95dc77e35e9e",
      "~/.cache/kdev-control/runs/parked-9a8aa699/coverage-web.log": "9c461fe436776d7e8e6e1cdf029cc63c61f4d3793956e3e52e2546663a98a314",
      "~/.cache/kdev-control/runs/parked-9a8aa699/fix-coverage-red.log": "739eb233d3350ea4c9fd454dc27493d72bfba1f83bab63ae5f547ee1dcae2e99",
      "~/.cache/kdev-control/runs/parked-9a8aa699/fix-focus-red.log": "7230a791f4fd62b266ee4ba94c28520b9e052709e579ae9c81ac57d8f9db2d87"
    },
    "resolution": "Addressed CodeRabbit's findings on coverage changes, delayed completion, probe lookup races and process chip accessibility."
  },
  {
    "id": "fallback",
    "attempt": 5,
    "revision": "7f8706548cf3 + fixup bound by digest",
    "digest": "74517054f1706545c5444600137d92fe5c6cf9737a6ec21fd57a5a05d14de6ac",
    "observed": "The process chip announces activity in a persistent status region and restores focus from the trigger and explanation. Desktop and mobile Playwright journeys were rerun.",
    "evidence": [
      "~/.cache/kdev-control/runs/parked-9a8aa699/coverage-go.log",
      "~/.cache/kdev-control/runs/parked-9a8aa699/coverage-parked-final.log",
      "~/.cache/kdev-control/runs/parked-9a8aa699/coverage-acp-final.log",
      "~/.cache/kdev-control/runs/parked-9a8aa699/fix-coverage-red.log",
      "~/.cache/kdev-control/runs/parked-9a8aa699/fix-focus-red.log",
      "~/.cache/kdev-control/runs/parked-9a8aa699/coverage-web.log",
      "~/.cache/kdev-control/runs/parked-9a8aa699/coverage-desktop.log",
      "~/.cache/kdev-control/runs/parked-9a8aa699/coverage-phone.log"
    ],
    "verdict": "pass",
    "review": {
      "desktop/fallback": {
        "capture": "~/.cache/kdev-control/runs/parked-9a8aa699/coverage-desk/parked-background-work--process-details.png",
        "simplicity_verdict": "pass",
        "simplicity": "Process detected explains the spinner without offering job controls.",
        "visual_verdict": "pass",
        "visual": "The two-line description fits above the composer."
      },
      "phone/fallback": {
        "capture": "~/.cache/kdev-control/runs/parked-9a8aa699/coverage-phone/mobile-parked-background-work--process-details.png",
        "simplicity_verdict": "pass",
        "simplicity": "The sheet explains why job details are absent without adding actions.",
        "visual_verdict": "pass",
        "visual": "The title and wrapped description fit with margins on both sides."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/parked-9a8aa699/coverage-acp-final.log": "d57cc3980d6959717349bb6f40a4ea51bb0eae48f078f7261bb34ad7c7a43de4",
      "~/.cache/kdev-control/runs/parked-9a8aa699/coverage-desk/parked-background-work--process-details.png": "597fd60ca9f9e0f3ac327a80f23609311f3ca5efd866397309a23cda95f00c0d",
      "~/.cache/kdev-control/runs/parked-9a8aa699/coverage-desktop.log": "89e4a728123a581f2d1584a1cbac85e6433319bfdba8db2cdf09f8b1c9d0f6de",
      "~/.cache/kdev-control/runs/parked-9a8aa699/coverage-go.log": "9bf912210d8d5a6cde6743aefed3b19d22baaf8b0902c9e4d9cd33a2e1a7df0c",
      "~/.cache/kdev-control/runs/parked-9a8aa699/coverage-parked-final.log": "14b40dbd98cc66f3af445957705c8f54b4ec6189dfb7e76f9c62830e460f6816",
      "~/.cache/kdev-control/runs/parked-9a8aa699/coverage-phone.log": "83855ac10d5f6b6d9e9d6dece248591b973daadd118af90decd576d0aa3f1df3",
      "~/.cache/kdev-control/runs/parked-9a8aa699/coverage-phone/mobile-parked-background-work--process-details.png": "77c729d76a791c7a4a16f97c201f667aefe4449a98842db61fbe5cc4dba42a37",
      "~/.cache/kdev-control/runs/parked-9a8aa699/coverage-web.log": "9c461fe436776d7e8e6e1cdf029cc63c61f4d3793956e3e52e2546663a98a314",
      "~/.cache/kdev-control/runs/parked-9a8aa699/fix-coverage-red.log": "739eb233d3350ea4c9fd454dc27493d72bfba1f83bab63ae5f547ee1dcae2e99",
      "~/.cache/kdev-control/runs/parked-9a8aa699/fix-focus-red.log": "7230a791f4fd62b266ee4ba94c28520b9e052709e579ae9c81ac57d8f9db2d87"
    },
    "resolution": "Addressed CodeRabbit's findings on coverage changes, delayed completion, probe lookup races and process chip accessibility."
  }
]
```
