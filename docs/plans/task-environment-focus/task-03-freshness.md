---
id: "03-freshness"
specification_version: 1
title: "Warn when the active agent has old settings"
status: done
wave: 3
depends_on: ["02-bindings"]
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

# Task 03: Warn when the active agent has old settings

## Summary

Compare the correct provisioning record with current settings. Share one refresh path between chat and Environment.

## In scope

Version the existing record and verify execution and environment IDs before comparison. Use the existing lifecycle registration and scoped session reader. Preserve the baseline on warm resume. Route current-session refresh to the panel and ComposerStatusNotices. Keep only authorized IDs in notifications. Remove reset affordances and stale local dismissal overrides. Update public lifecycle guidance and translated copy.

## Out of scope

Hot reload, terminal mutation, new reset behavior and background polling.

## Acceptance

- Correct causes and removed key persist, unrelated and shadowed changes absent, no secret data in payloads.
- Generic chat notice opens key details, warning persists and no destructive action runs.
- Both additional journeys (identity and refresh) pass on the listed surfaces.

## ASCII UI preview

[Full preview](plan.md#ascii-ui-preview)

### UI-03: Warn when the active agent has old settings

```text
Desktop chat and dock                 Phone chat
Agent needs a fresh environment       Agent needs a fresh environment
[View environment]                    [View environment]
Environment / 2 changes               < Environment / 2 changes
STRIPE_KEY      Value changed         STRIPE_KEY   Value changed
OLD_KEY         Removed               OLD_KEY      Removed
Status unknown  [Retry]               Unknown      [Retry]
```

AC-WORKSPACES-TASK-ENV-MANAGER-010.1 through AC-WORKSPACES-TASK-ENV-MANAGER-010.4. From chat to Environment. Unknown replaces the list on failure. Show Checking during load, Up to date after a verified match or No environment before launch.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agent/handlers/task_environment_handlers.go",
    "apps/backend/internal/agent/handlers/task_environment_handlers_test.go",
    "apps/backend/internal/agent/runtime/environment/fingerprint.go",
    "apps/backend/internal/agent/runtime/environment/fingerprint_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/environment_conflicts.go",
    "apps/backend/internal/agent/runtime/lifecycle/environment_resolution.go",
    "apps/backend/internal/agent/runtime/lifecycle/launch_environment_record.go",
    "apps/backend/internal/agent/runtime/lifecycle/launch_environment_record_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/launch_environment_revision_order_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_launch.go",
    "apps/backend/internal/gateway/websocket/secret_notifications.go",
    "apps/backend/internal/gateway/websocket/secret_notifications_test.go",
    "apps/backend/internal/secrets/change_events.go",
    "apps/backend/internal/secrets/change_events_test.go",
    "apps/backend/internal/secrets/value_revisions.go",
    "apps/backend/internal/secrets/value_revisions_test.go",
    "apps/backend/internal/task/repository/sqlite/session_launch_environment.go",
    "apps/backend/internal/task/repository/sqlite/session_launch_environment_test.go",
    "apps/web/components/task/chat/composer-status-notices.test.tsx",
    "apps/web/components/task/chat/composer-status-notices.tsx",
    "apps/web/components/task/environment/environment-apply-notice.test.tsx",
    "apps/web/components/task/environment/environment-apply-notice.tsx",
    "apps/web/components/task/environment/environment-live-refresh.test.ts",
    "apps/web/components/task/environment/environment-live-refresh.ts",
    "apps/web/components/task/environment/environment-panel.tsx",
    "apps/web/components/task/environment/environment-pending.test.ts",
    "apps/web/components/task/environment/environment-pending.ts",
    "apps/web/components/task/environment/task-environment-freshness.test.ts",
    "apps/web/components/task/environment/use-task-environment-sources.ts",
    "apps/web/components/task/task-page-content.tsx",
    "apps/web/e2e/tests/task/mobile-task-environment-panel.spec.ts",
    "apps/web/e2e/tests/task/task-environment-freshness-flows.ts",
    "apps/web/e2e/tests/task/task-environment-freshness-journeys.ts",
    "apps/web/e2e/tests/task/task-environment-panel-helpers.ts",
    "apps/web/e2e/tests/task/task-environment-panel.spec.ts",
    "apps/web/hooks/domains/session/use-task-environment-freshness.ts",
    "apps/web/lib/state/slices/ui/environment-apply-actions.test.ts",
    "apps/web/lib/state/slices/ui/environment-apply-actions.ts",
    "apps/web/lib/state/store-overrides.ts",
    "apps/web/lib/state/task-environment-freshness.ts",
    "apps/web/lib/state/task-environment-refresh.ts",
    "apps/web/lib/types/task-environment.ts",
    "apps/web/lib/ws/task-environment.test.ts",
    "apps/web/lib/ws/task-environment.ts",
    "apps/web/src/locales/en/task.json",
    "apps/web/src/locales/fr/_verbatim.json",
    "apps/web/src/locales/fr/task.json",
    "apps/web/src/locales/ja/task.json",
    "apps/web/src/locales/ko/task.json",
    "apps/web/src/locales/pseudo/task.json",
    "apps/web/src/locales/pt-pt/task.json",
    "apps/web/src/locales/zh-cn/task.json",
    "apps/web/src/locales/zh-hk/task.json",
    "apps/web/src/locales/zh-tw/task.json",
    "docs/public/executors.md"
  ],
  "scenarios": [
    {
      "id": "compare",
      "ac": [
        "AC-WORKSPACES-TASK-ENV-MANAGER-010.1"
      ],
      "owner": "03-freshness",
      "setup": "Two sessions with different launch records, selected and shadowed secrets",
      "action": "Rotate a referenced value, replace a binding, add and remove keys, refresh browser and warm resume",
      "expected": "Correct causes and removed key persist, unrelated and shadowed changes absent, no secret data in payloads",
      "check": "launch_environment_record_test.go / TestPendingSurvivesWarmResume and both Playwright projects / compare",
      "surfaces": [
        "desktop/changed",
        "phone/changed"
      ]
    },
    {
      "id": "warning",
      "ac": [
        "AC-WORKSPACES-TASK-ENV-MANAGER-010.2"
      ],
      "owner": "03-freshness",
      "setup": "Running agent with chat open and Environment closed",
      "action": "Rotate from Settings, follow chat warning and resume without reprovisioning",
      "expected": "Generic chat notice opens key details, warning persists and no destructive action runs",
      "check": "environment-pending.test.ts / retains verified differences and both Playwright projects / warning",
      "surfaces": [
        "desktop/chat",
        "phone/chat",
        "phone/details"
      ]
    },
    {
      "id": "identity",
      "ac": [
        "AC-WORKSPACES-TASK-ENV-MANAGER-010.3"
      ],
      "owner": "03-freshness",
      "setup": "Persist A, register B with failed record write, re-open store, then provision C",
      "action": "Check after failure, replay A, simulate missing record, no environment and failed read, retry C",
      "expected": "Never show current for old or failed records, no environment has its own message, only matching C clears warning",
      "check": "session_launch_environment_test.go / TestLaunchRecordIdentityRecovery and both Playwright projects / identity",
      "surfaces": [
        "desktop/unknown",
        "phone/unknown",
        "desktop/current",
        "phone/no-environment"
      ]
    },
    {
      "id": "refresh",
      "ac": [
        "AC-WORKSPACES-TASK-ENV-MANAGER-010.4"
      ],
      "owner": "03-freshness",
      "setup": "Two users and overlapping sessions with stale requests and a disconnected client",
      "action": "Change a profile, repository and personal secret, close panel, switch session, replay events and reconnect",
      "expected": "Only eligible clients refresh, latest identity wins, no duplicate warning or private event for peers",
      "check": "environment-live-refresh.test.ts / ignores previous sessions and recovers missed changes and both Playwright projects / refresh",
      "surfaces": [
        "desktop/reconnected",
        "phone/reconnected"
      ]
    }
  ]
}
```

## Verification

Run from the repository root. Add or adapt the named tests using the existing panel fixtures. For each scenario above, run its action after the stated setup and capture the expected effect on each listed surface. Save masked screenshots, assertion output and sanitized request or event counts. Include the UI review, keyboard behavior and failure recovery. Record revision, paths, hashes and verdict per scenario. Never retain credential payloads. Update inputs if file ownership changes.

- AC-WORKSPACES-TASK-ENV-MANAGER-010.1 (compare). Two sessions with different launch records, selected and shadowed secrets. Rotate a referenced value, replace a binding, add and remove keys, refresh browser and warm resume. Correct causes and removed key persist, unrelated and shadowed changes absent, no secret data in payloads. Check with launch_environment_record_test.go / TestPendingSurvivesWarmResume and both Playwright projects / compare.
- AC-WORKSPACES-TASK-ENV-MANAGER-010.2 (warning). Running agent with chat open and Environment closed. Rotate from Settings, follow chat warning and resume without reprovisioning. Generic chat notice opens key details, warning persists and no destructive action runs. Check with environment-pending.test.ts / retains verified differences and both Playwright projects / warning.
- AC-WORKSPACES-TASK-ENV-MANAGER-010.3 (identity). Persist A, register B with failed record write, re-open store, then provision C. Check after failure, replay A, simulate missing record, no environment and failed read, retry C. Never show current for old or failed records, no environment has its own message, only matching C clears warning. Check with session_launch_environment_test.go / TestLaunchRecordIdentityRecovery and both Playwright projects / identity.
- AC-WORKSPACES-TASK-ENV-MANAGER-010.4 (refresh). Two users and overlapping sessions with stale requests and a disconnected client. Change a profile, repository and personal secret, close panel, switch session, replay events and reconnect. Only eligible clients refresh, latest identity wins, no duplicate warning or private event for peers. Check with environment-live-refresh.test.ts / ignores previous sessions and recovers missed changes and both Playwright projects / refresh.

```bash
set -e
make -C apps/backend test
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run components/task/environment components/task/chat/composer-status-notices.test.tsx lib/ws/task-environment.test.ts)
(cd apps/web && pnpm run typecheck && pnpm run i18n:check)
(cd apps/web && pnpm e2e:run --project chromium tests/task/task-environment-panel.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome tests/task/mobile-task-environment-panel.spec.ts)
git diff --check
```

## Files likely touched

See the scenario input inventory. Start with `apps/backend/internal/agent/handlers/task_environment_handlers.go` and `apps/web/components/task/environment/environment-pending.ts`.

## Dependencies

02-bindings

## Risks

An old launch record or late response could show a false current state after a failed record write or session switch.

## Parallelism

sequential

Within this order the following slices are parallel-safe after confirming disjoint ownership: backend implementation and Go tests, web implementation with unit tests and locales, and Playwright fixtures with documentation. No shared generated contracts, package configuration or lockfile changes. Keep orders sequential.

## Inputs

[Requirements](../../specs/workspaces/requirements/task-environment-focus.md) and [design](../../specs/workspaces/system-design/task-environment-focus.md), section Provisioning identity and Refresh. Extend task-environment-panel-helpers.ts and the existing desktop and mobile specs.

## Results

Working tree based on 9dc0bb220854. The initial tests exposed a stale launch record, incorrect inherited environment identity, and overlapping browser queries. The launch writer checks the registered execution. The pending reader checks both identities and the effective provider policy. Chat and Environment share one session check. A failed check after a confirmed absence of an environment must show unknown and allow retry. The tests also check listener cleanup and the scope of the previous warning.

The first Go lint attempt timed out. The next attempt found excess complexity and two static analysis issues. The worker split the comparison and simplified the launch guard. A focused lifecycle rerun passed. The first Chromium attempt stopped for these fixes. A shared Go cache lost package archives during the next host build and full Go suite. The retries use a separate cache and bounded concurrency.

The host interruption stopped the first isolated build. The fixture rebuild and full suite then passed with `GOCACHE=/root/.cache/k5943-go-build GOMAXPROCS=4 make -C apps/backend test GOFLAGS='-p=3 -timeout=40m'`. The first managed browser run rejected nested Playwright options. The next runs exposed fixture errors in the new preview capture, restored active panel, cleanup and resume event boundary. The tests now distinguish a deliberate API resume from any action by the chat link. The initial desktop and phone runs passed, but visual review showed that only removal had a visible cause. A failing rendering test confirmed this gap. The panel now labels added keys, removals, changed definitions and rotated secrets. The browser checks read the visible labels.

The final build passed 85 focused web tests, type checking, translations, lint and formatting. The full Go suite and changed Go package lint passed. Desktop run 45 and emulated phone run 46 passed all twelve scenarios each. See the manifest for the final commands.

```json
[
  {
    "id": "compare",
    "observed": "After reload, the active session shows added, removed, definition-changed, and rotated keys with distinct labels. Stable, shadowed, and unrelated keys are absent from the change notice, and pending requests contain no secret values or off-scope fields.",
    "evidence": [
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/desktop-changed.png",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/environment-journeys.ndjson",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/freshness-evidence.ndjson",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/runner-summary.json",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/phone-changed.png",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/environment-journeys.ndjson",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/freshness-evidence.ndjson",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/runner-summary.json"
    ],
    "review": {
      "desktop/changed": {
        "capture": "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/desktop-changed.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The notice names each changed key and labels added, removed, definition-changed, and rotated values. Stable and shadowed inputs remain out of the notice.",
        "visual": "The compact notice keeps each cause label readable on the desktop panel, with no clipping or overlap."
      },
      "phone/changed": {
        "capture": "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/phone-changed.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The notice distinguishes all four change kinds and keeps stable and shadowed inputs out of the changed list.",
        "visual": "Long keys wrap cleanly; all four labels and the affected repository rows remain readable in the phone panel."
      }
    },
    "attempt": 1,
    "revision": "9dc0bb220854dec6497b223d649949a49c7b226f + working tree 953ff1bd67fc",
    "digest": "953ff1bd67fc0044d4ad3351c52eb6aa995b2e85ae32eb757cfb7332b1359138",
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/desktop-changed.png": "a7c16c5bea5109265257e01d04a4d9470df54a24040b3e10848a5ef6e75a07b1",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/environment-journeys.ndjson": "70238332351357592e6c539404a95f5f1391115dffa158e93c8baf352ef61aed",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/freshness-evidence.ndjson": "c8e401ca9b6ddf507d73f5286e723f44d418e7e707daf4a76d3467bb3d3b8157",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/runner-summary.json": "aab64b8c42afdfd347f3d583825a71feea3a9a6d696daf24c2740f7179566b28",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/phone-changed.png": "aef440ecb17aade18a8acfe817cf0bcb5515ce34b8a380d27a6f83c4782daff1",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/environment-journeys.ndjson": "c3d8e88fb9e158a38e820eeb24b5461e6a69000e9c3cd5282175d2e2aade780c",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/freshness-evidence.ndjson": "76e99a2c179534e6969f082fb5cd581ee705878c90ed60663e688c1791ddb842",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/runner-summary.json": "cebf1019ed023aa71918f67779b125f11d201d7537b56a45a92c2e9ed608c76b"
    }
  },
  {
    "id": "warning",
    "observed": "Task chat shows a keyless warning with a View environment action. Opening it reveals the changed key and cause; warm resume preserves the warning, and the journey sends no reset or stop action.",
    "evidence": [
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/desktop-chat.png",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/environment-journeys.ndjson",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/freshness-evidence.ndjson",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/runner-summary.json",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/phone-chat.png",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/phone-details.png",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/environment-journeys.ndjson",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/freshness-evidence.ndjson",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/runner-summary.json"
    ],
    "review": {
      "desktop/chat": {
        "capture": "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/desktop-chat.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The chat warning states that the session needs a fresh environment without exposing key names and provides a direct View environment action.",
        "visual": "The short inline banner sits above the composer and its action remains easy to find."
      },
      "phone/chat": {
        "capture": "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/phone-chat.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The same generic warning stays in chat and links to the environment details without listing secrets or keys.",
        "visual": "The message wraps inside the phone chat card, with the link visible and tappable."
      },
      "phone/details": {
        "capture": "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/phone-details.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Following the warning reveals the rotated key and its cause in the Environment panel while values remain masked.",
        "visual": "The details panel preserves spacing and makes the changed key and label readable on the narrow viewport."
      }
    },
    "attempt": 1,
    "revision": "9dc0bb220854dec6497b223d649949a49c7b226f + working tree 953ff1bd67fc",
    "digest": "953ff1bd67fc0044d4ad3351c52eb6aa995b2e85ae32eb757cfb7332b1359138",
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/desktop-chat.png": "b2dfd3a01f71d7005944321576bb6fe5761580bb92a085d212dee82003b5754e",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/environment-journeys.ndjson": "70238332351357592e6c539404a95f5f1391115dffa158e93c8baf352ef61aed",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/freshness-evidence.ndjson": "c8e401ca9b6ddf507d73f5286e723f44d418e7e707daf4a76d3467bb3d3b8157",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/runner-summary.json": "aab64b8c42afdfd347f3d583825a71feea3a9a6d696daf24c2740f7179566b28",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/phone-chat.png": "1c51806726b8157c4c777aaec9a31fb71481796e5fafb5e32639792089e0226a",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/phone-details.png": "3690c7810904aa72411eed44c433e9d2c0802692e75631fb7f347254884f8044",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/environment-journeys.ndjson": "c3d8e88fb9e158a38e820eeb24b5461e6a69000e9c3cd5282175d2e2aade780c",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/freshness-evidence.ndjson": "76e99a2c179534e6969f082fb5cd581ee705878c90ed60663e688c1791ddb842",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/runner-summary.json": "cebf1019ed023aa71918f67779b125f11d201d7537b56a45a92c2e9ed608c76b"
    }
  },
  {
    "id": "identity",
    "observed": "Failed or missing launch records remain Unknown and retryable. Only a matching record reports Up to date; an unprovisioned phone task gets a separate no-environment message.",
    "evidence": [
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/desktop-unknown.png",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/desktop-current.png",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/environment-journeys.ndjson",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/freshness-evidence.ndjson",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/runner-summary.json",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/phone-unknown.png",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/phone-no-environment.png",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/environment-journeys.ndjson",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/freshness-evidence.ndjson",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/runner-summary.json"
    ],
    "review": {
      "desktop/unknown": {
        "capture": "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/desktop-unknown.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "An unverifiable record is reported as Unknown with a Retry action; it is not shown as current.",
        "visual": "The status and retry control occupy one clear row above the launch-source groups."
      },
      "phone/unknown": {
        "capture": "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/phone-unknown.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The phone reports Unknown and keeps the Retry control available without presenting a false key comparison.",
        "visual": "The status wraps at the phone width and Retry remains visible beside it."
      },
      "desktop/current": {
        "capture": "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/desktop-current.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "A verified matching record reports Up to date and clears the pending warning.",
        "visual": "The neutral status fits in the panel header without competing with the source inventory."
      },
      "phone/no-environment": {
        "capture": "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/phone-no-environment.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Before provisioning, the panel explains that the next launch will use current settings instead of claiming an existing session is current.",
        "visual": "The message wraps cleanly above the source groups with no extra action or clipped copy."
      }
    },
    "attempt": 1,
    "revision": "9dc0bb220854dec6497b223d649949a49c7b226f + working tree 953ff1bd67fc",
    "digest": "953ff1bd67fc0044d4ad3351c52eb6aa995b2e85ae32eb757cfb7332b1359138",
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/desktop-unknown.png": "53b2254161f377b0d9e58a97f492c980e87cd2d43f738d1a51480d892ad6f30b",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/desktop-current.png": "99059320ff574801a4d91ea1438e194c01f241dfbd0f8649d145d9c584eb96c5",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/environment-journeys.ndjson": "70238332351357592e6c539404a95f5f1391115dffa158e93c8baf352ef61aed",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/freshness-evidence.ndjson": "c8e401ca9b6ddf507d73f5286e723f44d418e7e707daf4a76d3467bb3d3b8157",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/runner-summary.json": "aab64b8c42afdfd347f3d583825a71feea3a9a6d696daf24c2740f7179566b28",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/phone-unknown.png": "3835ab9943f5165c7acbd1c6cbecd30bba9311bca58cec216a244a2006b6ada2",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/phone-no-environment.png": "2ae6172165195202c36bbc5badb1be27d60b98eff10e6297590e1fae9875a9bb",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/environment-journeys.ndjson": "c3d8e88fb9e158a38e820eeb24b5461e6a69000e9c3cd5282175d2e2aade780c",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/freshness-evidence.ndjson": "76e99a2c179534e6969f082fb5cd581ee705878c90ed60663e688c1791ddb842",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/runner-summary.json": "cebf1019ed023aa71918f67779b125f11d201d7537b56a45a92c2e9ed608c76b"
    }
  },
  {
    "id": "refresh",
    "observed": "After reconnect, the active task recovers selected profile, repository, and personal-secret changes once, while an unrelated task stays clear. The pending request contains no secret values.",
    "evidence": [
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/desktop-reconnected.png",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/environment-journeys.ndjson",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/freshness-evidence.ndjson",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/runner-summary.json",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/phone-reconnected.png",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/environment-journeys.ndjson",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/freshness-evidence.ndjson",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/runner-summary.json"
    ],
    "review": {
      "desktop/reconnected": {
        "capture": "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/desktop-reconnected.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The recovered notice identifies the selected changed keys while unchanged and shadowed inputs remain unmarked.",
        "visual": "The notice, key causes, and selected source rows fit in the desktop panel and remain visually distinct."
      },
      "phone/reconnected": {
        "capture": "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/phone-reconnected.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The reconnected session shows the same three changes and leaves stable rows unmarked.",
        "visual": "Cause labels wrap with their keys, and the phone inventory remains readable without horizontal overflow."
      }
    },
    "attempt": 1,
    "revision": "9dc0bb220854dec6497b223d649949a49c7b226f + working tree 953ff1bd67fc",
    "digest": "953ff1bd67fc0044d4ad3351c52eb6aa995b2e85ae32eb757cfb7332b1359138",
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/desktop-reconnected.png": "973cc714a9023bcfba3f98485c759b8fe87b115cb61bc678a00075f64666ecce",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/environment-journeys.ndjson": "70238332351357592e6c539404a95f5f1391115dffa158e93c8baf352ef61aed",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/freshness-evidence.ndjson": "c8e401ca9b6ddf507d73f5286e723f44d418e7e707daf4a76d3467bb3d3b8157",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/runner-summary.json": "aab64b8c42afdfd347f3d583825a71feea3a9a6d696daf24c2740f7179566b28",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/phone-reconnected.png": "510c8f1fe54caf1926b7b21fffd249593f47ea77ccba68a3f1852093a1fd1c23",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/environment-journeys.ndjson": "c3d8e88fb9e158a38e820eeb24b5461e6a69000e9c3cd5282175d2e2aade780c",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/freshness-evidence.ndjson": "76e99a2c179534e6969f082fb5cd581ee705878c90ed60663e688c1791ddb842",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/runner-summary.json": "cebf1019ed023aa71918f67779b125f11d201d7537b56a45a92c2e9ed608c76b"
    }
  }
]
```
