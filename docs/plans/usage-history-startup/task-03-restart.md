---
id: "03-restart"
specification_version: 1
title: "Exercise Settings restart and recovery"
status: done
wave: 2
depends_on: ["01-startup","02-toolbar"]
finishes_after: []
plan: plan.md
requirements:
  - REQ-COSTS-USAGE-STARTUP-001
  - REQ-COSTS-USAGE-STARTUP-002
  - REQ-COSTS-USAGE-STARTUP-003
system_design:
  - ../../specs/costs/system-design/usage-history-startup.md
acceptance_criteria:
  - AC-COSTS-USAGE-STARTUP-001.1
  - AC-COSTS-USAGE-STARTUP-001.2
  - AC-COSTS-USAGE-STARTUP-002.1
  - AC-COSTS-USAGE-STARTUP-002.2
  - AC-COSTS-USAGE-STARTUP-003.1
  - AC-COSTS-USAGE-STARTUP-003.2
---

# Task 03: Exercise Settings restart and recovery

## Summary

Add managed restart coverage using actual Settings and isolated plugin installation. Document upgrade recovery with sanitized results.

## In scope

Exercise both views and plugin states on desktop and phone.

## Out of scope

No live data, real provider homes, workflow analytics, release, merge or unrelated refactoring.

## Acceptance

- Exercise both views and plugin states on desktop and phone.
- Confirm compatibility with unchanged plugin for eventual saved reads and updated plugin for pending UX.

## ASCII UI preview

UI-01, composer cost details, desktop and phone. Covers AC-COSTS-USAGE-STARTUP-003.1 and AC-COSTS-USAGE-STARTUP-003.2 in toolbar and restart scenarios.

```text
Before   Saved usage is preparing.      [Refreshing...]
After    Live estimate   $0.12          Saved usage is preparing
         Last saved      $0.10          Updating
         Amount unavailable             Checking eligibility
         Last saved      $0.10          Update timed out [Retry]
         Saved usage unavailable        Could not load   [Retry]
         Saved           $0.15          [Refresh]
Off      Live estimate   $0.12          [Refresh]

Phone    Live estimate   $0.12
         Saved usage is preparing
         ------------------------
         [Retry]  (after timeout)
```

Rows are alternative states. Require basis before amount, then status and one action.
Keep the existing panel and pin control. Wrap on phone within a single scrolling
body, keep the action reachable by touch and keyboard. Copy and amounts are illustrative.
Keep attribution rejection explicit. Never show a placeholder zero.

[Combined preview](plan.md#ascii-ui-preview)

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/backendapp/main.go",
    "apps/backend/internal/backendapp/storage.go",
    "apps/backend/internal/backendapp/services.go",
    "apps/backend/internal/backendapp/usage_history_projection.go",
    "apps/backend/internal/backendapp/usage_history_projection_test.go",
    "apps/backend/internal/backendapp/usage_history_toggle_test.go",
    "apps/backend/internal/backendapp/usage_history_startup_test.go",
    "apps/backend/internal/runtimeflags/config.go",
    "apps/backend/internal/runtimeflags/registry.go",
    "apps/backend/internal/runtimeflags/service.go",
    "apps/backend/internal/profiles/profiles.yaml",
    "apps/backend/internal/common/config/config.go",
    "apps/backend/internal/analytics/service/usage_history_worker.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_migration.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_native_accounting_state_test.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_stage_test.go",
    "apps/backend/internal/plugins/live_usage_action.go",
    "apps/backend/internal/analytics/repository/sqlite/live_usage_source.go",
    "apps/backend/internal/analytics/service/usage_history.go",
    "apps/backend/internal/backendapp/e2e_usage_history.go",
    "apps/web/e2e/helpers/usage-history.ts",
    "apps/web/e2e/fixtures/test-base.ts",
    "apps/web/e2e/helpers/usage-history-startup.ts",
    "apps/web/e2e/tests/layout/usage-history-startup.spec.ts",
    "apps/web/e2e/tests/layout/mobile-usage-history-startup.spec.ts",
    "docs/public/usage-history.md",
    ".changelog/pr-6076.json"
  ],
  "scenarios": [
    {
      "id": "native",
      "ac": [
        "AC-COSTS-USAGE-STARTUP-001.1",
        "AC-COSTS-USAGE-STARTUP-001.2",
        "AC-COSTS-USAGE-STARTUP-002.1",
        "AC-COSTS-USAGE-STARTUP-002.2"
      ],
      "setup": "Isolated backend without plugin. Mock priced usage with known accepted counts.",
      "action": "Toggle in Settings, restart on the same home, reload conversation and Stats. Disable and restart again.",
      "expected": "Exact accepted usage on both views while enabled. Off preserves conversation, hides Stats token usage and rejects direct access.",
      "check": "Playwright native case, capture Settings, accepted totals and off route response.",
      "surfaces": [
        "desktop/settings",
        "phone/settings",
        "desktop/conversation",
        "phone/conversation",
        "desktop/stats",
        "phone/stats",
        "desktop/off",
        "phone/off"
      ],
      "cadence": "integrated",
      "owner": "03-restart"
    },
    {
      "id": "restart",
      "ac": [
        "AC-COSTS-USAGE-STARTUP-001.2",
        "AC-COSTS-USAGE-STARTUP-002.2",
        "AC-COSTS-USAGE-STARTUP-003.1",
        "AC-COSTS-USAGE-STARTUP-003.2"
      ],
      "setup": "Install verified sibling package in temporary home. Use eligible synthetic transcript, no import.",
      "action": "Open while off, persist on and restart. Hold real projection before new usage, inspect first and later pending states, timeout, retry, release and reload.",
      "expected": "Live estimate off and during eligible first build, saved amount remains during rebuild, accessible retry recovers to exact saved total. No duplicate or false zero.",
      "check": "Playwright restart case with authorized hold and release, compare conversation, Stats and toolbar. Inspect request trace, focus and touch, capture each state.",
      "surfaces": [
        "desktop/live",
        "phone/live",
        "desktop/preparing",
        "phone/preparing",
        "desktop/estimate",
        "phone/estimate",
        "desktop/updating",
        "phone/updating",
        "desktop/timeout",
        "phone/timeout",
        "desktop/failed",
        "phone/failed",
        "desktop/ready",
        "phone/ready"
      ],
      "cadence": "integrated",
      "owner": "03-restart"
    }
  ]
}
```

## Verification

Use existing E2E projection controls and independent readback. Release holds in finally. Exercise separate source failure with no value, transient failure with prior publication, and genuine pending without a transcript. Avoid a mocked ready response. Compare no-plugin and installed totals on the same synthetic prices. Save sanitized captures for every surface plus request counts, package digest, simplicity and visual verdicts. Check keyboard, touch, clipping, focus return and short landscape. Run from core root.

```bash
set -eu
: "${SESSION_COST_PACKAGE:?absolute path to verified isolated candidate}"
export SESSION_COST_PACKAGE
(cd apps && pnpm install --frozen-lockfile && pnpm --filter @kandev/web test -- lib/state/slices/features/features-contract.test.ts)
scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/layout/usage-history-startup.spec.ts
scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --shards 1 --project mobile-chrome tests/layout/mobile-usage-history-startup.spec.ts
git diff --check
```

## Files likely touched

apps/web/e2e/tests/layout/{usage-history-startup,mobile-usage-history-startup}.spec.ts and apps/web/e2e/helpers/usage-history.ts.

## Dependencies

01-startup and 02-toolbar

## Risks

E2E defaults on. An explicit environment lock or a fresh database on restart would invalidate the Settings journey.

## Parallelism

sequential

## Inputs

[Activation and recovery](../../specs/costs/system-design/usage-history-startup.md), scenario files and [shared isolation rules](plan.md#tests).

## Results

```json
[
  {
    "id": "native",
    "attempt": 1,
    "revision": "core 3907ce20af09 + plugin 5a575f8 + implement checkouts (source hashes in revision.txt)",
    "observed": "Desktop chromium spec (2 passed: native + plugin) and phone mobile-chrome spec (2 passed: native + plugin) passed. Real Settings toggles off/on with backend restarts produced accepted 150-token conversation usage and Stats token usage while enabled; off preserved native conversation usage, returned 404 for the Stats API and hid the Token Usage tab, then restored totals. Captures reviewed for all eight desktop/phone native surfaces and retained-result states. Feedback-contract test passed (13 tests); package and source hashes in revision.txt.",
    "digest": "e690f18717aa3fceb278cbb81351e644dcd8235ef2691e6de43f3f2cc4a89194",
    "verdict": "pass",
    "proof_kind": "local",
    "evidence": [
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/e2e-desktop.txt",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/e2e-mobile.txt",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/baseline-plugin.txt",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/features-contract.txt",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/plugin-package.txt",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/plugin-make-test.txt",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/revision.txt",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-recovered.png",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-recovered.png",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-baseline-saved.png",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-baseline-saved.png",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-settings.png",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-settings.png",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-conversation.png",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-conversation.png",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-stats.png",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-stats.png",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-off.png",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-off.png",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-live.png",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-live.png",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-preparing.png",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-preparing.png",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-estimate.png",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-estimate.png",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-updating.png",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-updating.png",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-timeout.png",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-timeout.png",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-failed.png",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-failed.png",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-ready.png",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-ready.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/e2e-desktop.txt": "d9bd699e15440bb0a84c981be684f3c26b04d22d2e5d65dfbee2d2dbc7ff57e5",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/e2e-mobile.txt": "91efba5155524800a5d0f9501d5f301fc65a9c7dfea735a8f3bd827766660304",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/baseline-plugin.txt": "ec9102040b950e59737815c702e7ce5d9446aafdda9eb5f2298f244d72cfdbe8",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/features-contract.txt": "5f0cfff59319bf51413d0edbb67e80d62b4ae8d1c68e04a6e7f2f19a3db494de",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/plugin-package.txt": "a7be305131536a748e320d771774897be2b1c202c46b3ed2f0fc841e7f71c003",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/plugin-make-test.txt": "c6dd849c64d08c7e218c7ea01d15dabcaa979ff61c8fa1260339c1299ad8fcb8",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/revision.txt": "ffc6a165b84811a7a11d56820d5d33611f952d7897d140a16bc1e23957c2e9a1",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-recovered.png": "ba4220236defce30510a8c954223f8fc9adf029d94cd07b27dedee50f1955eac",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-recovered.png": "22649e03544bb76d31a07a08dfefda219739cf9494e5728ff8ce21d461e748b4",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-baseline-saved.png": "220ebcf851237afd809d15b9071c331172f84b348f87accad5d24383ddbcea8c",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-baseline-saved.png": "23f06a8956ac6d97a771d685f28a234fb3686204dfaca3bfb275a61858a25515",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-settings.png": "bba21975413d3a09192a79e3e6c251a7482d4b885b81c8f62fb77b5354158350",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-settings.png": "305811a9709a8997428884cfd9366a5125c24d9e50fcb639a5ddcea8fb4cf396",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-conversation.png": "611278e95c0701d16cf67b42e66014a2071c199755da6471564b7bbad76044fc",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-conversation.png": "f979216f9c79a61c01254f91d5a5f92b415294f0594f68bdac1a73b58026e494",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-stats.png": "2005f2ff8791794dbe29d8a0b9a4dd3aec5f6452ca275f91fbc4a346277e7943",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-stats.png": "d847aee4183d3623d290d7f01aec88c5494215a09f151d7d3c2d087e6f2642ff",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-off.png": "83a9b32d13dba12428699a6af5f587ecefedc55f3eb8d387c8c3ea2b6afd585f",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-off.png": "b12fbba58306174e5717369492556c8a04c521a137002053aa5593d734a255d8",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-live.png": "d700fe3afc399bd14be6d68e71427a6063ca7a2fa15d61eb6b10c478ffa91a2a",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-live.png": "6c4e1f502084fc1f7cf9007025105917d6887c52b14e7179fd5c2615afafa021",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-preparing.png": "7e6929754334ce9ebd33af5a1ca3096563c1392d999ea88727e1b4740fb34560",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-preparing.png": "7f6bf400d8fe2c9deecf4bb9819a76e1ec8485e0114c00215b360a0abd237e20",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-estimate.png": "7e6929754334ce9ebd33af5a1ca3096563c1392d999ea88727e1b4740fb34560",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-estimate.png": "7f6bf400d8fe2c9deecf4bb9819a76e1ec8485e0114c00215b360a0abd237e20",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-updating.png": "611a338a43e402c91afb214aa810fbd6289b2cab61ebe1d7a18f88fc06553ad0",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-updating.png": "0991311fb3a919de2d74df124e5e779cb6ccb65b1d936dc9bd0b1225c9127b1f",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-timeout.png": "d5bb3a4431c96a04179080f2bf7bb24617dd14d1fa6b815e6360867b443f4b29",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-timeout.png": "0b7e788e787011c1c7a68c359bf6928e13fe0c63c3255d47e8ada7bb3fa3753c",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-failed.png": "d2592e493565b185d1ac77945d1c4ab9b06f12ec6d48f717d27c98833e8ff8f1",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-failed.png": "5642043f8698d3cbf585b1b475a006b82459f7539c59705bbb12e523360dd889",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-ready.png": "4675773939caa9f20b86b7b9ee3dcbd94317614b927ea57780d79a9a856b0e41",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-ready.png": "c0e0d95d1c38fb2df159db088b6115e8477444531124f190e5d63b4c0dcd348c"
    },
    "review": {
      "desktop/settings": {
        "capture": "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-settings.png",
        "simplicity": "Existing Feature Toggles row and save controls are reused; only the Usage history value and existing pending-restart copy change.",
        "visual": "Desktop capture shows Usage history off, saved override source, lock environment name and Pending restart above the existing save bar without clipping or overlap.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/settings": {
        "capture": "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-settings.png",
        "simplicity": "Existing mobile Settings row and save toast/control are unchanged; only the Usage history state is shown.",
        "visual": "Phone capture shows the Usage history card, off toggle, source, environment name and Pending restart fully readable within viewport width.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "desktop/conversation": {
        "capture": "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-conversation.png",
        "simplicity": "Existing conversation usage popover is unchanged; no usage-history-only UI is added.",
        "visual": "Desktop capture shows Conversation usage open with accepted total 150 and token breakdown fully visible, no clipping or overlap.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/conversation": {
        "capture": "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-conversation.png",
        "simplicity": "Existing conversation usage bottom sheet is unchanged; totals reuse the existing single scrolling sheet.",
        "visual": "Phone capture shows Conversation usage sheet with total tokens 150 and breakdown readable without horizontal overflow.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "desktop/stats": {
        "capture": "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-stats.png",
        "simplicity": "Existing Token Usage statistics view is unchanged; accepted native totals reuse current cards and breakdown.",
        "visual": "Desktop capture shows Token Usage tab active with Total tokens 150 and input/output/cache breakdown aligned and readable.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/stats": {
        "capture": "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-stats.png",
        "simplicity": "Existing phone Statistics Token Usage cards are unchanged and stack in the current layout.",
        "visual": "Phone capture shows Total tokens 150 and token cards stacked cleanly with no clipping or horizontal overflow.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "desktop/off": {
        "capture": "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-off.png",
        "simplicity": "Existing conversation usage popover and off-state Stats navigation reuse current controls with no retained-data UI.",
        "visual": "Desktop capture with history off still shows Conversation usage total 150; Stats token usage is absent and no retained amount is shown.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/off": {
        "capture": "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-off.png",
        "simplicity": "Existing phone conversation usage sheet and off-state navigation reuse current controls with no retained-data UI.",
        "visual": "Phone capture with history off still shows Conversation usage total 150 in the bottom sheet with no clipping or retained Stats amount.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      }
    }
  },
  {
    "id": "restart",
    "attempt": 1,
    "revision": "core 3907ce20af09 + plugin 5a575f8 + implement checkouts (source hashes in revision.txt)",
    "observed": "Desktop and phone Session Cost specs passed with verified candidate package f1736...; unchanged 5a575f8 package baseline also passed desktop and phone checks for off live source and eventual canonical saved read. Candidate exercised off Live estimate, preparing estimate distinct from saved, held rebuild retaining last saved, failure with Retry, finite timeout with accessible Retry, and recovery to ready saved total; request traces and bounded single-target behavior are covered by plugin tests. All fourteen desktop/phone surfaces plus recovered and baseline captures reviewed; phone host sheet stays open through refresh/retry and retry recovers to ready saved data without duplicate or placeholder zero.",
    "digest": "e690f18717aa3fceb278cbb81351e644dcd8235ef2691e6de43f3f2cc4a89194",
    "verdict": "pass",
    "proof_kind": "local",
    "evidence": [
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/e2e-desktop.txt",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/e2e-mobile.txt",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/baseline-plugin.txt",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/features-contract.txt",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/plugin-package.txt",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/plugin-make-test.txt",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/revision.txt",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-recovered.png",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-recovered.png",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-baseline-saved.png",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-baseline-saved.png",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-settings.png",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-settings.png",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-conversation.png",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-conversation.png",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-stats.png",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-stats.png",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-off.png",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-off.png",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-live.png",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-live.png",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-preparing.png",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-preparing.png",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-estimate.png",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-estimate.png",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-updating.png",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-updating.png",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-timeout.png",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-timeout.png",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-failed.png",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-failed.png",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-ready.png",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-ready.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/e2e-desktop.txt": "d9bd699e15440bb0a84c981be684f3c26b04d22d2e5d65dfbee2d2dbc7ff57e5",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/e2e-mobile.txt": "91efba5155524800a5d0f9501d5f301fc65a9c7dfea735a8f3bd827766660304",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/baseline-plugin.txt": "ec9102040b950e59737815c702e7ce5d9446aafdda9eb5f2298f244d72cfdbe8",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/features-contract.txt": "5f0cfff59319bf51413d0edbb67e80d62b4ae8d1c68e04a6e7f2f19a3db494de",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/plugin-package.txt": "a7be305131536a748e320d771774897be2b1c202c46b3ed2f0fc841e7f71c003",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/plugin-make-test.txt": "c6dd849c64d08c7e218c7ea01d15dabcaa979ff61c8fa1260339c1299ad8fcb8",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/revision.txt": "ffc6a165b84811a7a11d56820d5d33611f952d7897d140a16bc1e23957c2e9a1",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-recovered.png": "ba4220236defce30510a8c954223f8fc9adf029d94cd07b27dedee50f1955eac",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-recovered.png": "22649e03544bb76d31a07a08dfefda219739cf9494e5728ff8ce21d461e748b4",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-baseline-saved.png": "220ebcf851237afd809d15b9071c331172f84b348f87accad5d24383ddbcea8c",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-baseline-saved.png": "23f06a8956ac6d97a771d685f28a234fb3686204dfaca3bfb275a61858a25515",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-settings.png": "bba21975413d3a09192a79e3e6c251a7482d4b885b81c8f62fb77b5354158350",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-settings.png": "305811a9709a8997428884cfd9366a5125c24d9e50fcb639a5ddcea8fb4cf396",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-conversation.png": "611278e95c0701d16cf67b42e66014a2071c199755da6471564b7bbad76044fc",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-conversation.png": "f979216f9c79a61c01254f91d5a5f92b415294f0594f68bdac1a73b58026e494",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-stats.png": "2005f2ff8791794dbe29d8a0b9a4dd3aec5f6452ca275f91fbc4a346277e7943",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-stats.png": "d847aee4183d3623d290d7f01aec88c5494215a09f151d7d3c2d087e6f2642ff",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-off.png": "83a9b32d13dba12428699a6af5f587ecefedc55f3eb8d387c8c3ea2b6afd585f",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-off.png": "b12fbba58306174e5717369492556c8a04c521a137002053aa5593d734a255d8",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-live.png": "d700fe3afc399bd14be6d68e71427a6063ca7a2fa15d61eb6b10c478ffa91a2a",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-live.png": "6c4e1f502084fc1f7cf9007025105917d6887c52b14e7179fd5c2615afafa021",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-preparing.png": "7e6929754334ce9ebd33af5a1ca3096563c1392d999ea88727e1b4740fb34560",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-preparing.png": "7f6bf400d8fe2c9deecf4bb9819a76e1ec8485e0114c00215b360a0abd237e20",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-estimate.png": "7e6929754334ce9ebd33af5a1ca3096563c1392d999ea88727e1b4740fb34560",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-estimate.png": "7f6bf400d8fe2c9deecf4bb9819a76e1ec8485e0114c00215b360a0abd237e20",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-updating.png": "611a338a43e402c91afb214aa810fbd6289b2cab61ebe1d7a18f88fc06553ad0",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-updating.png": "0991311fb3a919de2d74df124e5e779cb6ccb65b1d936dc9bd0b1225c9127b1f",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-timeout.png": "d5bb3a4431c96a04179080f2bf7bb24617dd14d1fa6b815e6360867b443f4b29",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-timeout.png": "0b7e788e787011c1c7a68c359bf6928e13fe0c63c3255d47e8ada7bb3fa3753c",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-failed.png": "d2592e493565b185d1ac77945d1c4ab9b06f12ec6d48f717d27c98833e8ff8f1",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-failed.png": "5642043f8698d3cbf585b1b475a006b82459f7539c59705bbb12e523360dd889",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-ready.png": "4675773939caa9f20b86b7b9ee3dcbd94317614b927ea57780d79a9a856b0e41",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-ready.png": "c0e0d95d1c38fb2df159db088b6115e8477444531124f190e5d63b4c0dcd348c"
    },
    "review": {
      "desktop/live": {
        "capture": "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-live.png",
        "simplicity": "Existing composer details panel and pin/action controls stay; changes are additive basis/status copy and one existing refresh/retry action, with no new controls or layout layers.",
        "visual": "Desktop capture shows Live estimate basis before $0.02, token/model details and one Refresh action; no clipping or invented zero.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/live": {
        "capture": "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-live.png",
        "simplicity": "Existing phone host sheet and cost panel stay; the details render in one scrolling body with touch-sized existing action and no added controls.",
        "visual": "Phone capture shows Live estimate basis before $0.02 inside the existing host sheet and tooltip, with Refresh reachable and text wrapped.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "desktop/preparing": {
        "capture": "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-preparing.png",
        "simplicity": "Existing composer details panel and pin/action controls stay; changes are additive basis/status copy and one existing refresh/retry action, with no new controls or layout layers.",
        "visual": "Desktop capture shows Live estimate basis, $0.02 amount, Saved usage is preparing status and Refreshing disabled state in order.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/preparing": {
        "capture": "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-preparing.png",
        "simplicity": "Existing phone host sheet and cost panel stay; the details render in one scrolling body with touch-sized existing action and no added controls.",
        "visual": "Phone capture shows Live estimate basis, $0.02, Saved usage is preparing status and Refreshing in one scrollable panel inside the host sheet.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "desktop/estimate": {
        "capture": "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-estimate.png",
        "simplicity": "Existing composer details panel and pin/action controls stay; changes are additive basis/status copy and one existing refresh/retry action, with no new controls or layout layers.",
        "visual": "Desktop capture shows the eligible estimate $0.02 with basis and status distinct from saved usage and no placeholder zero.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/estimate": {
        "capture": "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-estimate.png",
        "simplicity": "Existing phone host sheet and cost panel stay; the details render in one scrolling body with touch-sized existing action and no added controls.",
        "visual": "Phone capture shows the eligible estimate $0.02 with basis and preparing status; model and token rows fit without clipping.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "desktop/updating": {
        "capture": "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-updating.png",
        "simplicity": "Existing composer details panel and pin/action controls stay; changes are additive basis/status copy and one existing refresh/retry action, with no new controls or layout layers.",
        "visual": "Desktop capture shows Last saved basis, retained $0.02, Saved usage is updating status and Refreshing; previous amount remains visible.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/updating": {
        "capture": "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-updating.png",
        "simplicity": "Existing phone host sheet and cost panel stay; the details render in one scrolling body with touch-sized existing action and no added controls.",
        "visual": "Phone capture shows Last saved basis, retained $0.02 and Saved usage is updating in the scrollable panel while the host sheet remains open.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "desktop/timeout": {
        "capture": "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-timeout.png",
        "simplicity": "Existing composer details panel and pin/action controls stay; changes are additive basis/status copy and one existing refresh/retry action, with no new controls or layout layers.",
        "visual": "Desktop capture shows finite timeout copy and Retry with no spinner or stuck busy state; Retry is the single action.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/timeout": {
        "capture": "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-timeout.png",
        "simplicity": "Existing phone host sheet and cost panel stay; the details render in one scrolling body with touch-sized existing action and no added controls.",
        "visual": "Phone capture shows the timeout message and touch-sized Retry inside the still-open host sheet with no clipping.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "desktop/failed": {
        "capture": "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-failed.png",
        "simplicity": "Existing composer details panel and pin/action controls stay; changes are additive basis/status copy and one existing refresh/retry action, with no new controls or layout layers.",
        "visual": "Desktop capture shows load/refresh failure copy and Retry with no invented zero or retained amount.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/failed": {
        "capture": "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-failed.png",
        "simplicity": "Existing phone host sheet and cost panel stay; the details render in one scrolling body with touch-sized existing action and no added controls.",
        "visual": "Phone capture shows failure copy and touch-sized Retry inside the host sheet without clipping or placeholder amount.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "desktop/ready": {
        "capture": "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-ready.png",
        "simplicity": "Existing composer details panel and pin/action controls stay; changes are additive basis/status copy and one existing refresh/retry action, with no new controls or layout layers.",
        "visual": "Desktop capture shows saved cost $0.02 with Saved timestamp and enabled Refresh; Live estimate and preparing/updating copy are gone.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/ready": {
        "capture": "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-ready.png",
        "simplicity": "Existing phone host sheet and cost panel stay; the details render in one scrolling body with touch-sized existing action and no added controls.",
        "visual": "Phone capture shows saved cost $0.02 with Saved timestamp and Refresh inside the still-open host sheet, no top-left popover or clipping.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      }
    }
  }
]
```
