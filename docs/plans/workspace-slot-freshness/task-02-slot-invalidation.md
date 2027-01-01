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
- Resolve Org routing internally before constructing ChangeEvent. Deduplicate referencing workspaces within the tenant and publish once per workspace. Detach request cancellation after commit before lookup while preserving context identity, and never widen on genuine routing failures. Obtain the Org tenant for deletion invalidation from the authorized deletion result instead of a separate visibility lookup whose failure could be discarded. Preserve Shared workspace and personal owner boundaries and actor refresh for direct Global consumers.
- Remove secret_id from events and from failure logs in backendapp/secret_change_events.go secretChangePublisher. Remove the empty secret_id guard in routeSecretChanged. Require an authorized audience and exercise workspace-only routing, personal priority and malformed events.
- In apps/web/lib/types/backend.ts remove the required secret_id field. In task-environment-refresh.ts forSecret accept {} for owner-routed Global or single-user notifications and matching workspace IDs. Ignore invalid or unrelated scopes. Test coalescing, late responses and reconnect with the panel closed. In E2E, closing and opening a new browser page is page-load recovery of a missed rotation, not a live socket reconnect; keep live reconnect and request-generation coverage in task-environment-freshness.test.ts and subscription coverage in environment-live-refresh.test.ts.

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
    "apps/backend/internal/secrets/org_delete_routing_test.go",
    "apps/backend/internal/secrets/org_service.go",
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
    "apps/web/src/locales/en/task.json",
    ".changelog/pr-6038.json"
  ],
  "scenarios": [
    {
      "id": "routing",
      "owner": "02-slot-invalidation",
      "ac": [
        "AC-WORKSPACES-TASK-ENV-MANAGER-010.4"
      ],
      "setup": "Connect owner, workspace peer, unrelated workspace and foreign tenant. Seed distinctive synthetic target and value markers.",
      "action": "Commit and reject slot batches, unbind, rotate Shared and Org as another manager, cancel the request after commit during Org workspace routing, and change a personal secret. Force publish failure. Use two referencing workspaces and duplicate references in one. Exercise missing audiences under auth and single-user fallback.",
      "expected": "A workspace-only payload reaches exactly the permitted workspace clients without secret_id. One signal per committed batch and per distinct referencing Org workspace on rotation. Post-commit cancellation still publishes the manager and every referencing workspace, while genuine routing failures keep only the actor and widen no audience. No rejected-write signal, cross-tenant delivery or personal broadcast under auth. No synthetic markers in bus, wire or failure logs. Owner-only Global events refresh with {}.",
      "check": "TestSlotBindingInvalidation in profile_secret_bindings_test.go, TestSecretRotationInvalidation, TestSharedRotationInvalidation, TestOrgChangeRoutingDetachesPostCommitCancellation and TestDeleteOrgSecretRoutesTenantWhenVisibilityLookupFails in change_events_test.go/org_delete_routing_test.go, TestSecretChangePublisher* in backendapp/secret_change_events_test.go, TestWorkspaceProfileSlotRoutingResolvesDistinctSameTenantWorkspaces in backendapp/workspace_profile_slot_references_test.go, and TestSecretChangedRoutesByScope in secret_notifications_test.go. Assert exact payloads, recipient sets, duplicate suppression, canceled post-commit routing, deletion tenant routing and sanitized publisher failures.",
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
      "action": "Edit slot in another client, open warning, launch on B, rotate B after closing the page, reopen a new page, unbind, return to task, retry while unbound, restore the binding and provision again. Delay an old response and switch sessions.",
      "expected": "One generic chat warning and matching panel cause. Unknown on unbind, no stale overwrite, no leaked key in chat. Verified launch clears warning. Retry cannot repair missing evidence. No synthetic target or value appears in the UI. Browser recovery uses a closed and reopened page for persisted missed-rotation state; live socket reconnect and request-generation fencing remain covered by task-environment-freshness.test.ts and environment-live-refresh.test.ts.",
      "check": "Run workspace slot freshness in both panel specs. Check WS traffic, screenshots, accessible labels, narrow layout and UI review at each state. Keep live reconnect and generation checks in the retained Vitest suites.",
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

First reproduce the dropped workspace-only event in TestSecretChangedRoutesByScope and the post-commit cancellation routing gap in TestOrgChangeRoutingDetachesPostCommitCancellation. The highest risk is an Org rotation reaching only its editor. Capture per-workspace recipient counts, canceled post-commit routing and sanitized failure assertions, then inspect chat before opening the panel. Keep private desktop and phone captures and redacted browser results. Verify page-reopen recovery of a missed rotation, retained unit reconnect/generation behavior, stale replies and a subsequent successful launch.

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/secrets ./internal/task/service ./internal/gateway/websocket ./internal/backendapp -run 'SlotBindingInvalidation|SecretRotationInvalidation|SharedRotationInvalidation|DeleteOrgSecretRoutesTenant|SecretChanged|SecretWritesPublish|ChangeRouting|SecretChangePublisher|WorkspaceProfileSlotRouting|ProfileSecretBinding|FailedSecretWrite' -count=1)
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

Implemented redacted secret invalidation and live recovery. A committed nonempty `PatchWorkspaceProfileSecretBindings` batch, including unbind, publishes one workspace-only `secret.changed` event through the task service event bus; rejected writes publish nothing and publish failures preserve the acknowledgement while logging only operation and safe category. Shared rotations publish once to the owning workspace. Org rotations detach cancellation after commit before routing lookup while preserving context identity, resolve distinct same-tenant workspaces that actively reference the secret through profile slot bindings, deduplicate and sort them internally, publish one workspace-only event per workspace, keep the actor notification, and never widen on genuine routing failure or post-commit cancellation. Org deletion publishes using the tenant returned by the authorized deletion result instead of discarding a separate visibility lookup failure before routing. `ChangeEvent`, the bus publisher, and the WebSocket wire no longer carry `secret_id`; the gateway validates audience, prioritizes personal routing, drops malformed or unauthenticated events, keeps single-user fallback, and strips internal routing fields so the wire payload is `{}` or `{"workspace_id":"..."}`. The frontend refresh listener accepts only `{}` or a matching workspace and ignores malformed or foreign payloads.

Verification passed. `task02-required.log` and `task02-routing-verbose.log` record `TestSlotBindingInvalidation`, `TestSecretRotationInvalidation`, `TestSecretWritesPublishOneChangeWithoutSecretData`, `TestSharedRotationInvalidation`, `TestOrgChangeRoutingDetachesPostCommitCancellation`, `TestDeleteOrgSecretRoutesTenantWhenVisibilityLookupFails`, `TestSecretChangePublisherPublishesOnlyRedactedAudience`, `TestSecretChangePublisherLogsOnlySafeFailureCategory`, `TestWorkspaceProfileSlotRoutingResolvesDistinctSameTenantWorkspaces`, `TestSecretChangedRoutesByScope`, `TestSecretChangedDropsMalformedPayload`, `TestSecretChangedPayloadHoldsOnlyRedactedWorkspace`, and related workspace slot routing tests with `backendapp` tests executed rather than skipped. The focused Vitest suite passed 15 files and 100 tests, including retained request-generation/reconnect coverage in task-environment-freshness.test.ts and subscription coalescing in environment-live-refresh.test.ts; typecheck, Prettier check, `gofmt -l`, and `git diff --check` passed. Desktop Chromium and mobile-chrome host E2E runs `workspace slot freshness follows definition, rotation, unbind and fresh launch` each passed with the captured 10 surfaces reviewed below; the run closes its page and opens a new page to verify persisted page-load recovery of the missed rotation, not a live socket reconnect, and also asserts redacted WebSocket frames, accessible roles/labels, mobile width overflow, and body text without secret values or IDs.

```json
[
  {
    "id": "routing",
    "observed": "Routing tests passed: committed slot batches and unbind publish exactly one workspace-only event, rejected batches publish none, publish failures keep acknowledgements and log only safe fields, Shared rotation sends one event, Org rotation detaches post-commit cancellation while preserving context identity, deduplicates and sorts same-tenant referencing workspaces with a separate actor event, genuine routing failures and canceled post-commit routing failures do not widen audiences, Org deletion routes using the authorized deletion tenant even when a separate visibility lookup fails, gateway routing covers workspace-only, personal priority, auth drops, single-user fallback and malformed payloads, wire payloads contain only workspace_id or {}, and frontend forSecret accepts only {} or matching workspace_id. TestSecretChangePublisherPublishesOnlyRedactedAudience, TestSecretChangePublisherLogsOnlySafeFailureCategory and TestWorkspaceProfileSlotRoutingResolvesDistinctSameTenantWorkspaces executed in backendapp rather than being skipped.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workspace-slot-freshness/task02-required.log",
      "/root/.cache/kdev-control/runs/workspace-slot-freshness/task02-routing-verbose.log",
      "/root/.cache/kdev-control/runs/workspace-slot-freshness/web-vitest.log",
      "/root/.cache/kdev-control/runs/workspace-slot-freshness/web-typecheck.log",
      "/root/.cache/kdev-control/runs/workspace-slot-freshness/web-prettier.log"
    ],
    "attempt": 1,
    "revision": "1e7ccc199f + working tree",
    "digest": "7a630d39c322620ecaa328a3994c222ff5c6d00b6f5d64d0e7b769e898a8cac0",
    "verdict": "pass",
    "sha256": {
      "/root/.cache/kdev-control/runs/workspace-slot-freshness/task02-required.log": "5c4d936a07d2fb7a1f0fc4853a6e38f9ce6010f8fd614b37232e858940aa832d",
      "/root/.cache/kdev-control/runs/workspace-slot-freshness/task02-routing-verbose.log": "4d36eb627687dc88bb51ca88f08572056a6933ca2433d1b91d33ad43e78eff2c",
      "/root/.cache/kdev-control/runs/workspace-slot-freshness/web-prettier.log": "17aa973d3f004560237d9a95171210b0671deff23d61628eecf7322ff5938f20",
      "/root/.cache/kdev-control/runs/workspace-slot-freshness/web-typecheck.log": "dc3908fbdd5aa102c4e64d7268a019e0ef88dde49157ab7551d345212c9c23e9",
      "/root/.cache/kdev-control/runs/workspace-slot-freshness/web-vitest.log": "b29f4da29eef66d1c065dbeba276b527cf19b66f0dcd70a51af6e342a921529e"
    }
  },
  {
    "id": "recovery",
    "observed": "Chromium and mobile-chrome workspace slot freshness journeys passed end to end. The active chat showed one generic keyless warning after an external slot rebind; the panel named only the effective key with definition cause; a fresh launch restored verified current and cleared the warning; the journey then closed its page and opened a new page and reported the missed rotation as secret_value with no value exposed; unbinding yielded unknown with Retry and retry stayed unknown; restoring the binding and provisioning again returned verified current. This browser journey verifies persisted page-load recovery, not a live socket reconnect; retained Vitest coverage in task-environment-freshness.test.ts verifies request-generation invalidation and reconnect, and environment-live-refresh.test.ts verifies subscription coalescing. WebSocket frames contained no secret IDs or values and every payload was {} or the matching workspace_id. Both layouts passed accessibility assertions, phone layout had no horizontal overflow, and all ten surfaced captures were visually reviewed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workspace-slot-freshness/chromium.log",
      "/root/.cache/kdev-control/runs/workspace-slot-freshness/mobile.log",
      "/root/.cache/kdev-control/runs/workspace-slot-freshness/captures-chromium/environment-journeys.ndjson",
      "/root/.cache/kdev-control/runs/workspace-slot-freshness/captures-mobile/environment-journeys.ndjson",
      "/root/.cache/kdev-control/runs/workspace-slot-freshness/web-vitest.log"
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
    "digest": "7a630d39c322620ecaa328a3994c222ff5c6d00b6f5d64d0e7b769e898a8cac0",
    "verdict": "pass",
    "sha256": {
      "/root/.cache/kdev-control/runs/workspace-slot-freshness/captures-chromium/environment-journeys.ndjson": "1b4bc75f12ee835c9d417e1d74024a50a2aa794f8c0bee6186ee97cbdf3cf955",
      "/root/.cache/kdev-control/runs/workspace-slot-freshness/captures-mobile/environment-journeys.ndjson": "1978fa6650060485f83a5c448c81620e37287aeca7f55c04ecc6ed5484a62f57",
      "/root/.cache/kdev-control/runs/workspace-slot-freshness/chromium.log": "7ae5c4cdf86e9a2b7e7a6fcbc58b70b98193735edb1ad278756903d48425f1b5",
      "/root/.cache/kdev-control/runs/workspace-slot-freshness/mobile.log": "127f7a649b1fc478b6de7a9ddcec6c9b3fc7030e62ad7a49666a62a7633d38b8",
      "/root/.cache/kdev-control/runs/workspace-slot-freshness/web-vitest.log": "b29f4da29eef66d1c065dbeba276b527cf19b66f0dcd70a51af6e342a921529e",
      "~/.cache/kdev-control/runs/workspace-slot-freshness/captures-chromium/desktop-current.png": "9e27c77f386589058a75e722197d05dd68d7aa3bd7bb0a6be7cccfec48de6133",
      "~/.cache/kdev-control/runs/workspace-slot-freshness/captures-chromium/desktop-definition.png": "7759a97d87a6d0225c54abd3fcf094ab4316d75c19e4a2155080317296c5bb25",
      "~/.cache/kdev-control/runs/workspace-slot-freshness/captures-chromium/desktop-rotation.png": "ee2f73965fdfaa042ad6e939826c28c58d97c6eae0315e84af6875e5173d61ff",
      "~/.cache/kdev-control/runs/workspace-slot-freshness/captures-chromium/desktop-unknown.png": "ea8311e44c62a7df998fac5cac1b9c9afd3616037f1daaec9de7c7824d5deff0",
      "~/.cache/kdev-control/runs/workspace-slot-freshness/captures-chromium/desktop-warning.png": "d73d5dd97fa749c411083ca8eb895fda1e429e58266b4de55b38282188912a36",
      "~/.cache/kdev-control/runs/workspace-slot-freshness/captures-mobile/phone-current.png": "c5f9608c2b06a33d9ab781bfdcda438bc2805fcffa1b8bad94f48e39f411d481",
      "~/.cache/kdev-control/runs/workspace-slot-freshness/captures-mobile/phone-definition.png": "70b7447f85ed9ae4f02b63e6a7378594a631deb3741a48a34dc98110270002f5",
      "~/.cache/kdev-control/runs/workspace-slot-freshness/captures-mobile/phone-rotation.png": "d8592ab7052b1aa1c1d794295f47b06a6e748ee82a1b162901c1e78b66cb8045",
      "~/.cache/kdev-control/runs/workspace-slot-freshness/captures-mobile/phone-unknown.png": "127b2cee292b3361bc7c827a67ffdc13cd08e0c66204111569bb16d358dd2113",
      "~/.cache/kdev-control/runs/workspace-slot-freshness/captures-mobile/phone-warning.png": "e2fa669b5a2653d04ad7feebed341144ab3000560d6de33c0772dd4ef47d810b"
    }
  }
]
```
