---
id: "02-slot-invalidation"
specification_version: 1
title: "Refresh chat and panel after slot changes"
status: done
wave: 2
depends_on: ["01-slot-freshness"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-WORKSPACES-TASK-ENV-MANAGER-010
acceptance_criteria:
  - AC-WORKSPACES-TASK-ENV-MANAGER-010.1
  - AC-WORKSPACES-TASK-ENV-MANAGER-010.2
  - AC-WORKSPACES-TASK-ENV-MANAGER-010.3
  - AC-WORKSPACES-TASK-ENV-MANAGER-010.4
system_design:
  - ../../specs/workspaces/system-design/task-environment-focus.md
---

# Task 02: Refresh chat and panel after slot changes

## Summary

Make committed slot changes and rotations refresh active sessions. Verify the comparison from Task 01 in chat and Environment.

## In scope

- Publish one workspace-only event after a successful slot batch through the existing task Service.eventBus wired by NewService in task/service/service.go. Preserve acknowledgements on publish failure.
- Resolve Org routing internally before constructing ChangeEvent. Deduplicate referencing workspaces within the tenant and publish once per workspace. Preserve Shared workspace and personal owner boundaries and actor refresh for direct Global consumers.
- Remove secret_id from events and from failure logs in backendapp/secret_change_events.go secretChangePublisher. Remove the empty secret_id guard in routeSecretChanged. Require an authorized audience and exercise workspace-only routing, personal priority and malformed events.
- In apps/web/lib/types/backend.ts remove the required secret_id field. In task-environment-refresh.ts forSecret accept {} for owner-routed Global or single-user notifications and matching workspace IDs. Ignore invalid or unrelated scopes. Test coalescing, late responses and reconnect with the panel closed.

## Out of scope

Digest changes, new UI controls, reload, task secrets, MCP and files.

## Acceptance

- Only authorized recipients receive redacted invalidations, including workspace-only signals.
- Chat and panel converge after a live edit, missed rotation, retry and verified provisioning.

## ASCII UI preview

### UI-01: Existing freshness states

Desktop dock and phone Views share this content for AC-WORKSPACES-TASK-ENV-MANAGER-010.2, AC-WORKSPACES-TASK-ENV-MANAGER-010.3, AC-WORKSPACES-TASK-ENV-MANAGER-010.4.

```text
Before rebind   Chat    [no warning]       Environment   Current
After rebind    Chat    Fresh environment needed  [Environment]
                Panel   TOKEN (definition changed)
After rotation  Panel   TOKEN (secret rotated)
Unverified      Panel   Unknown  [Retry]
Fresh launch    Chat    [no warning]       Environment   Current
```

Preserve current layout and localized copy. These labels illustrate state only. Only the panel names keys. Keep any prior warning qualified during uncertainty. Verify both layouts in recovery.

[Full preview](plan.md#ascii-ui-preview)

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/secrets/change_events.go",
    "apps/backend/internal/secrets/change_events_test.go",
    "apps/backend/internal/secrets/handlers.go",
    "apps/backend/internal/secrets/service.go",
    "apps/backend/internal/task/service/profile_secret_bindings_test.go",
    "apps/backend/internal/task/repository/sqlite/profile_secret_bindings.go",
    "apps/backend/internal/backendapp/secret_change_events.go",
    "apps/backend/internal/backendapp/secret_change_events_test.go",
    "apps/backend/internal/backendapp/workspace_profile_slot_references.go",
    "apps/backend/internal/backendapp/workspace_profile_slot_references_test.go",
    "apps/backend/internal/gateway/websocket/secret_notifications.go",
    "apps/backend/internal/gateway/websocket/secret_notifications_test.go",
    "apps/backend/internal/events/types.go",
    "apps/web/lib/types/backend.ts",
    "apps/web/lib/state/task-environment-refresh.ts",
    "apps/web/lib/state/task-environment-freshness.ts",
    "apps/web/components/task/environment/environment-live-refresh.test.ts",
    "apps/web/e2e/tests/task/task-environment-freshness-journeys.ts",
    "apps/web/e2e/tests/task/task-environment-freshness-flows.ts",
    "apps/web/e2e/tests/task/task-environment-panel-helpers.ts",
    "apps/web/e2e/tests/task/task-environment-slot-freshness.ts",
    "apps/web/e2e/tests/task/task-environment-panel.spec.ts",
    "apps/web/e2e/tests/task/mobile-task-environment-panel.spec.ts",
    "apps/backend/internal/task/service/service.go",
    "apps/backend/internal/task/service/profile_secret_bindings.go",
    "apps/backend/internal/backendapp/main.go",
    "apps/backend/internal/gateway/websocket/hub.go",
    "apps/web/components/task/environment/environment-panel.tsx",
    "apps/web/src/locales/en/task.json"
  ],
  "scenarios": [
    {
      "id": "routing",
      "owner": "02-slot-invalidation",
      "ac": [
        "AC-WORKSPACES-TASK-ENV-MANAGER-010.4"
      ],
      "setup": "Connect owner, workspace peer, unrelated workspace and foreign tenant. Seed distinctive synthetic target and value markers.",
      "action": "Commit and reject slot batches, unbind, rotate Shared and Org as another manager and change a personal secret. Force publish failure. Use two referencing workspaces and duplicate references in one. Exercise missing audiences under auth and single-user fallback.",
      "expected": "A workspace-only payload reaches exactly the permitted workspace clients without secret_id. One signal per committed batch and per distinct referencing Org workspace on rotation. No rejected-write signal, cross-tenant delivery or personal broadcast under auth. No synthetic markers in bus, wire or failure logs. Owner-only Global events refresh with {}.",
      "check": "TestSlotBindingInvalidation in profile_secret_bindings_test.go, TestSecretRotationInvalidation in change_events_test.go and TestSecretChangedRoutesByScope in secret_notifications_test.go. Assert exact payloads, recipient sets, duplicate suppression and sanitized publisher failures.",
      "surfaces": []
    },
    {
      "id": "recovery",
      "owner": "02-slot-invalidation",
      "ac": [
        "AC-WORKSPACES-TASK-ENV-MANAGER-010.1",
        "AC-WORKSPACES-TASK-ENV-MANAGER-010.2",
        "AC-WORKSPACES-TASK-ENV-MANAGER-010.3",
        "AC-WORKSPACES-TASK-ENV-MANAGER-010.4"
      ],
      "setup": "Start a verified session with the panel closed on desktop and phone.",
      "action": "Edit slot in another client, open warning, launch on B, rotate B while disconnected, reconnect, unbind, return to task, retry while unbound, restore the binding and provision again. Delay an old response and switch sessions.",
      "expected": "One generic chat warning and matching panel cause. Unknown on unbind, no stale overwrite, no leaked key in chat. Verified launch clears warning. Retry cannot repair missing evidence. No synthetic target or value appears in the UI.",
      "check": "Run workspace slot freshness in both panel specs. Check WS traffic, screenshots, accessible labels, narrow layout and UI review at each state.",
      "surfaces": [
        "desktop/warning",
        "desktop/definition",
        "desktop/rotation",
        "desktop/unknown",
        "desktop/current",
        "phone/warning",
        "phone/definition",
        "phone/rotation",
        "phone/unknown",
        "phone/current"
      ]
    }
  ]
}
```

## Verification

First reproduce the dropped workspace-only event in TestSecretChangedRoutesByScope. The highest risk is an Org rotation reaching only its editor. Capture per-workspace recipient counts and sanitized failure assertions, then inspect chat before opening the panel. Keep private desktop and phone captures and redacted browser results. Verify reconnect, stale replies and a subsequent successful launch.

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/secrets ./internal/task/service ./internal/gateway/websocket ./internal/backendapp -run 'SlotBindingInvalidation|SecretRotationInvalidation|SecretChanged|SecretWritesPublish|ChangeEvent|ProfileSecretBinding' -count=1)
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run components/task/environment components/task/task-page-session-ownership.test.tsx lib/ws/task-environment.test.ts)
(cd apps/web && pnpm run typecheck)
(cd apps/web && pnpm e2e:run --project chromium tests/task/task-environment-panel.spec.ts -g 'workspace slot freshness')
(cd apps/web && pnpm e2e:run --project mobile-chrome tests/task/mobile-task-environment-panel.spec.ts -g 'workspace slot freshness')
git diff --check
```

## Files likely touched

Use the exact paths listed in Scenarios. Include any additional changed dependencies before recording evidence.

## Dependencies

[Task 01](task-01-slot-freshness.md) must supply trustworthy comparison before live recovery can be verified.

## Risks

A workspace-less event is safe only when the server enforces its audience. Keep subscriber routing separate from authorization to compare.

## Parallelism

sequential

## Inputs

[Session freshness](../../specs/workspaces/requirements/task-environment-focus.md) and [provisioning identity and refresh](../../specs/workspaces/system-design/task-environment-focus.md). Extend existing launch revision ordering and browser freshness fixtures.

## Results

Implemented redacted secret invalidation and live recovery. A committed nonempty `PatchWorkspaceProfileSecretBindings` batch, including unbind, publishes one workspace-only `secret.changed` event through the task service event bus; rejected writes publish nothing and publish failures preserve the acknowledgement while logging only operation and safe category. Shared rotations publish once to the owning workspace. Org rotations resolve distinct same-tenant workspaces that actively reference the secret through profile slot bindings, deduplicate and sort them internally, publish one workspace-only event per workspace, keep the actor notification, and never widen on lookup failure. `ChangeEvent`, the bus publisher, and the WebSocket wire no longer carry `secret_id`; the gateway validates audience, prioritizes personal routing, drops malformed or unauthenticated events, keeps single-user fallback, and strips internal routing fields so the wire payload is `{}` or `{"workspace_id":"..."}`. The frontend refresh listener accepts only `{}` or a matching workspace and ignores malformed or foreign payloads.

Verification passed. `task02-required.log` and `task02-routing-verbose.log` record `TestSlotBindingInvalidation`, `TestSecretRotationInvalidation`, `TestSecretWritesPublishOneChangeWithoutSecretData`, `TestSecretChangedRoutesByScope`, `TestSecretChangedDropsMalformedPayload`, `TestSecretChangedPayloadHoldsOnlyRedactedWorkspace`, `TestSecretChangePublisher`, and workspace slot routing tests. The focused Vitest suite passed 15 files and 100 tests; typecheck, Prettier check, changed-Go lint (0 issues), and `git diff --check` passed. Desktop Chromium and mobile-chrome host E2E runs `workspace slot freshness follows definition, rotation, unbind and fresh launch` each passed with the captured 10 surfaces reviewed below; the run also asserts redacted WebSocket frames, accessible roles/labels, mobile width overflow, and body text without secret values or IDs.

```json
[
  {
    "id": "routing",
    "observed": "Routing tests passed: committed slot batches and unbind publish exactly one workspace-only event, rejected batches publish none, publish failures keep acknowledgements and log only safe fields, Shared rotation sends one event, Org rotation deduplicates and sorts same-tenant referencing workspaces with a separate actor event, routing failures do not widen audiences, gateway routing covers workspace-only, personal priority, auth drops, single-user fallback and malformed payloads, wire payloads contain only workspace_id or {}, and frontend forSecret accepts only {} or matching workspace_id.",
    "evidence": [
      "~/.cache/kdev-control/runs/workspace-slot-freshness/task02-required.log",
      "~/.cache/kdev-control/runs/workspace-slot-freshness/task02-routing-verbose.log",
      "~/.cache/kdev-control/runs/workspace-slot-freshness/web-vitest.log",
      "~/.cache/kdev-control/runs/workspace-slot-freshness/web-typecheck.log"
    ],
    "attempt": 1,
    "revision": "1e7ccc199f + working tree",
    "digest": "9c4a83c646d2abca6e4df8fb30e1be4c84ea9a866d07949a7251861ccfbec530",
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/workspace-slot-freshness/task02-required.log": "9e43e6fd215466f842e5ac19fafc64ecf6a93efda255ff68a6b049387199ce75",
      "~/.cache/kdev-control/runs/workspace-slot-freshness/task02-routing-verbose.log": "01766bcf993152ad30c73ec8e491d2250bcf7eeeffce4ec4771e2183fc1806a3",
      "~/.cache/kdev-control/runs/workspace-slot-freshness/web-vitest.log": "e4714d8ac593d73983945922ee2bcd86fa93e73c91c8632fa62addb87bbdc68f",
      "~/.cache/kdev-control/runs/workspace-slot-freshness/web-typecheck.log": "dc3908fbdd5aa102c4e64d7268a019e0ef88dde49157ab7551d345212c9c23e9"
    }
  },
  {
    "id": "recovery",
    "observed": "Chromium and mobile-chrome workspace slot freshness journeys passed end to end. The active chat showed one generic keyless warning after an external slot rebind; the panel named only the effective key with definition cause; a fresh launch restored verified current and cleared the warning; after reconnect and rotation the panel reported secret_value with no value exposed; unbinding yielded unknown with Retry and retry stayed unknown; restoring the binding and provisioning again returned verified current. WebSocket frames contained no secret IDs or values and every payload was {} or the matching workspace_id. Both layouts passed accessibility assertions, phone layout had no horizontal overflow, and all ten surfaced captures were visually reviewed.",
    "evidence": [
      "~/.cache/kdev-control/runs/workspace-slot-freshness/chromium.log",
      "~/.cache/kdev-control/runs/workspace-slot-freshness/mobile.log",
      "~/.cache/kdev-control/runs/workspace-slot-freshness/captures-chromium/environment-journeys.ndjson",
      "~/.cache/kdev-control/runs/workspace-slot-freshness/captures-mobile/environment-journeys.ndjson",
      "~/.cache/kdev-control/runs/workspace-slot-freshness/web-vitest.log"
    ],
    "review": {
      "desktop/warning": {
        "capture": "~/.cache/kdev-control/runs/workspace-slot-freshness/captures-chromium/desktop-warning.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The chat shows one compact warning banner above the composer with a single View environment action and no key or value.",
        "visual": "The warning stays inside the chat column without clipping or obscuring the transcript and its action is readable in the desktop dock."
      },
      "desktop/definition": {
        "capture": "~/.cache/kdev-control/runs/workspace-slot-freshness/captures-chromium/desktop-definition.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The Environment panel names the single affected effective key with its definition-changed cause in one notice.",
        "visual": "The notice and selected key row remain readable in the desktop panel without overlap or horizontal overflow."
      },
      "desktop/rotation": {
        "capture": "~/.cache/kdev-control/runs/workspace-slot-freshness/captures-chromium/desktop-rotation.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The panel distinguishes rotation from definition change by labeling the single affected key as secret rotated.",
        "visual": "The notice fits the desktop dock and keeps the environment rows and controls clear."
      },
      "desktop/unknown": {
        "capture": "~/.cache/kdev-control/runs/workspace-slot-freshness/captures-chromium/desktop-unknown.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Unknown status offers one Retry control while the still-declared unbound slot stays visible as selected.",
        "visual": "The status row and Retry action align cleanly in the desktop panel with no clipped labels."
      },
      "desktop/current": {
        "capture": "~/.cache/kdev-control/runs/workspace-slot-freshness/captures-chromium/desktop-current.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Fresh provisioning clears the notice and shows the concise up-to-date status.",
        "visual": "The cleared desktop panel remains compact and readable with no layout jump or overflow."
      },
      "phone/warning": {
        "capture": "~/.cache/kdev-control/runs/workspace-slot-freshness/captures-mobile/phone-warning.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "One warning banner with a touch-sized View environment action sits above the phone composer and exposes no key or value.",
        "visual": "The banner wraps within the phone width without horizontal overflow and keeps composer controls usable."
      },
      "phone/definition": {
        "capture": "~/.cache/kdev-control/runs/workspace-slot-freshness/captures-mobile/phone-definition.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The phone Environment view names the single affected key and definition change in one notice.",
        "visual": "The notice and key row wrap cleanly at phone width without clipping or horizontal scrolling."
      },
      "phone/rotation": {
        "capture": "~/.cache/kdev-control/runs/workspace-slot-freshness/captures-mobile/phone-rotation.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The phone Environment view labels the single affected key as secret rotated.",
        "visual": "The rotated-key notice and environment rows fit the phone viewport with no clipped or overlapping text."
      },
      "phone/unknown": {
        "capture": "~/.cache/kdev-control/runs/workspace-slot-freshness/captures-mobile/phone-unknown.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Unknown status pairs the Retry control with the still-declared unbound slot visible beneath it.",
        "visual": "The status text and Retry control remain legible and touch-sized at the narrow phone width without horizontal overflow."
      },
      "phone/current": {
        "capture": "~/.cache/kdev-control/runs/workspace-slot-freshness/captures-mobile/phone-current.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Fresh provisioning clears the pending notice and shows up to date on the phone panel.",
        "visual": "The cleared phone panel keeps the environment source list readable within the viewport with no overflow."
      }
    },
    "attempt": 1,
    "revision": "1e7ccc199f + working tree",
    "digest": "9c4a83c646d2abca6e4df8fb30e1be4c84ea9a866d07949a7251861ccfbec530",
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/workspace-slot-freshness/chromium.log": "fc47029ade4e40114a736271960e2263db8654640ec7213c4a51d81d9ff64684",
      "~/.cache/kdev-control/runs/workspace-slot-freshness/mobile.log": "797f000450874bd48e0f24754e54e19d1b8d4ba3fc7c220bf7d827caffa0933f",
      "~/.cache/kdev-control/runs/workspace-slot-freshness/web-vitest.log": "e4714d8ac593d73983945922ee2bcd86fa93e73c91c8632fa62addb87bbdc68f",
      "~/.cache/kdev-control/runs/workspace-slot-freshness/captures-chromium/environment-journeys.ndjson": "84450bdb3bf04583bda71ed200aa220bd37bba8ed8ddf721a7f137ba4df235a4",
      "~/.cache/kdev-control/runs/workspace-slot-freshness/captures-mobile/environment-journeys.ndjson": "6ddba63777c73c079a6b0d3ffe722748f9e129304b3e506af4f0ce0e686fb71e",
      "~/.cache/kdev-control/runs/workspace-slot-freshness/captures-chromium/desktop-warning.png": "36ea2c3598b74fb19394d56e97aa5f1401274805f7ca8acc73a70dcd30c1d197",
      "~/.cache/kdev-control/runs/workspace-slot-freshness/captures-chromium/desktop-definition.png": "8816a2f949da62b6bd6439aed161c9c3c3bd6ca86dc6639f9f0511933afffa5b",
      "~/.cache/kdev-control/runs/workspace-slot-freshness/captures-chromium/desktop-rotation.png": "2364fec9f943bf1073ee211bd80065eea881adaea9319987952b3047629e9357",
      "~/.cache/kdev-control/runs/workspace-slot-freshness/captures-chromium/desktop-unknown.png": "18a0eedce13abd62416979eb64b1835d4ceb2815238fc088ed30ecdd91a6fcfb",
      "~/.cache/kdev-control/runs/workspace-slot-freshness/captures-chromium/desktop-current.png": "99d2d66abe9ebb8f81c96448fd4ab9c05f73989161e06ff50907e476e3aa2b63",
      "~/.cache/kdev-control/runs/workspace-slot-freshness/captures-mobile/phone-warning.png": "2ce24eb0636bab527715b49c28d27fce4feeb85d44d1711ee0a8d2286a809902",
      "~/.cache/kdev-control/runs/workspace-slot-freshness/captures-mobile/phone-definition.png": "70b7447f85ed9ae4f02b63e6a7378594a631deb3741a48a34dc98110270002f5",
      "~/.cache/kdev-control/runs/workspace-slot-freshness/captures-mobile/phone-rotation.png": "d8592ab7052b1aa1c1d794295f47b06a6e748ee82a1b162901c1e78b66cb8045",
      "~/.cache/kdev-control/runs/workspace-slot-freshness/captures-mobile/phone-unknown.png": "127b2cee292b3361bc7c827a67ffdc13cd08e0c66204111569bb16d358dd2113",
      "~/.cache/kdev-control/runs/workspace-slot-freshness/captures-mobile/phone-current.png": "c5f9608c2b06a33d9ab781bfdcda438bc2805fcffa1b8bad94f48e39f411d481"
    }
  }
]
```
