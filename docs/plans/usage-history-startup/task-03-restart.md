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
    "apps/backend/internal/backendapp/usage_history_startup_replay_test.go",
    "apps/backend/internal/backendapp/usage_history_startup_shutdown_test.go",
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
    "observed": "Desktop chromium spec (2 passed: native + plugin) and phone mobile-chrome spec (2 passed: native + plugin) passed. Real Settings toggles off/on with backend restarts produced accepted 150-token conversation usage and Stats token usage while enabled; off preserved native conversation usage, returned 404 for the Stats API and hid the Token Usage tab, then restored totals. Core regression suite also verifies ordinary unprimed restart recovery on SQLite and PostgreSQL. Captures reviewed for all eight desktop/phone native surfaces.",
    "digest": "9e7ccd68cb0e94678ba42c6a3ad0ec8b79493fdff052df9f07a04312e59bf05c",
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
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-ready.png",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/core-merge.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/e2e-desktop.txt": "cc403a3310fc3dab254ec179cba48e033203a4209fa4e6f453ec6381e1650e65",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/e2e-mobile.txt": "1cdb7c5fcdbe9b2e4dfc31cc1bd593ee8a5a7a260bdf62f8984ae2e207b98294",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/baseline-plugin.txt": "ec9102040b950e59737815c702e7ce5d9446aafdda9eb5f2298f244d72cfdbe8",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/features-contract.txt": "673a357ccc0d26afacba50159874e276c071ef12a6ba437b8c4703bb0c287e5a",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/plugin-package.txt": "e2a84fa37feb088762112d0e2f48ae47333ff7a27d07088de84309a788d7547d",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/plugin-make-test.txt": "29d97438b15ce5ba52e6f0c5b5d10dbbbe8427a55c2250345590129543465da2",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/revision.txt": "3d31ba7f157b3494c83b275102a248ae53f0284f48838a876ab23b5eb9765d37",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-recovered.png": "0237b290eafc35a09d7ae33f6f4be138bb06246bff29cd3ebe35170bdbb02846",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-recovered.png": "4507b72b353e7f77692c8a1ff374765a027142d0ba233ddba047c17f32e63da4",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-baseline-saved.png": "220ebcf851237afd809d15b9071c331172f84b348f87accad5d24383ddbcea8c",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-baseline-saved.png": "23f06a8956ac6d97a771d685f28a234fb3686204dfaca3bfb275a61858a25515",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-settings.png": "bba21975413d3a09192a79e3e6c251a7482d4b885b81c8f62fb77b5354158350",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-settings.png": "305811a9709a8997428884cfd9366a5125c24d9e50fcb639a5ddcea8fb4cf396",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-conversation.png": "31e8bb21748b52e2f38c435a23160686249f304046162e86be9bc26067811fc7",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-conversation.png": "b4ab26bbd5770276a304689b91cd2b53f8a8a9f37ef34fb125d58f2509b3dc27",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-stats.png": "7923ab75c099085869f15ad0d7a94f3c20c5d72ab8c56dd0c974ca4864075294",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-stats.png": "55b33934304b538a26316778007142ad30fa8f6a608c11d78b850cae4ac8476f",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-off.png": "3e9428348861e39ffa50b464b83286c7f60e759542a260682d4af1c282459200",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-off.png": "3d719673a23453d584870039f4d596898824b1dafd55a35f463c2aa25ea2835f",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-live.png": "a4c65353ae21710b35e16dd8f7db75f0e3f608d680ed53a271f6d32d6805aa5f",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-live.png": "13a0ac13cfbcb328eee9a488c058ffd21646fe61398b72dc563867821bffcc64",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-preparing.png": "6cc484419f13bb4b366042ad022df532cd8a6a408b30f3e0ebd07c7e6e620edb",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-preparing.png": "7f6bf400d8fe2c9deecf4bb9819a76e1ec8485e0114c00215b360a0abd237e20",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-estimate.png": "6cc484419f13bb4b366042ad022df532cd8a6a408b30f3e0ebd07c7e6e620edb",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-estimate.png": "7f6bf400d8fe2c9deecf4bb9819a76e1ec8485e0114c00215b360a0abd237e20",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-updating.png": "10c0f4fddf9b2e5d498df94c3c2441a01ce0e19199afecf2ac059f54b6035353",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-updating.png": "0991311fb3a919de2d74df124e5e779cb6ccb65b1d936dc9bd0b1225c9127b1f",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-timeout.png": "90b9e057228fe8112b72358650132dfce135c2866b9c21999ec04cb776e73582",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-timeout.png": "2ad2a7fd0b25780aa9c117f2719731a1b6f7f18485f21b64cd442162e0ad457a",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-failed.png": "eb38c14d427e932d4b1fb7647caa5144d4df64d5d6979339638639307121fd84",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-failed.png": "a3c97f5e037985930886d4c1585cf21f16d4db956eb35e8ddd2dc9380e94c2d4",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-ready.png": "83cfc48ad29074e5ada5ad39b2130a255ce1c9192cc8ab93ae16917ece8e042a",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-ready.png": "fd42b9429a7e213c8b52509d8f6e6d64b21f2d90b01d7ab806f8954d129e3330",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/core-merge.txt": "f5e385c16d4403c24f2ec4bc4d841ec1740c8fe13170d05f7f978b841bd6473e"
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
    "observed": "Desktop and phone Session Cost specs passed with verified candidate package 6da48dbfc193c6f9630e175c554e47e4cc420420ca35c122be54cf1685a008f5; unchanged 5a575f8 package baseline also passed desktop and phone checks for off live source and eventual canonical saved read. Candidate exercised off Live estimate, preparing estimate distinct from saved, held rebuild retaining last saved, a server-side saved_unavailable failure with explicit Retry and recovery to saved data, finite request timeout with accessible Retry, and fresh ready recovery. Retry and Refresh accessible names matched visible labels; server-scoped history-off live estimates avoided unfiltered CLI scans. All fourteen desktop/phone surfaces plus recovered and baseline captures reviewed; phone host sheet stayed open through refresh/retry and retry recovered to ready saved data without duplicate or placeholder zero.",
    "digest": "9e7ccd68cb0e94678ba42c6a3ad0ec8b79493fdff052df9f07a04312e59bf05c",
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
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-ready.png",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/core-merge.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/e2e-desktop.txt": "cc403a3310fc3dab254ec179cba48e033203a4209fa4e6f453ec6381e1650e65",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/e2e-mobile.txt": "1cdb7c5fcdbe9b2e4dfc31cc1bd593ee8a5a7a260bdf62f8984ae2e207b98294",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/baseline-plugin.txt": "ec9102040b950e59737815c702e7ce5d9446aafdda9eb5f2298f244d72cfdbe8",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/features-contract.txt": "673a357ccc0d26afacba50159874e276c071ef12a6ba437b8c4703bb0c287e5a",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/plugin-package.txt": "e2a84fa37feb088762112d0e2f48ae47333ff7a27d07088de84309a788d7547d",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/plugin-make-test.txt": "29d97438b15ce5ba52e6f0c5b5d10dbbbe8427a55c2250345590129543465da2",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/revision.txt": "3d31ba7f157b3494c83b275102a248ae53f0284f48838a876ab23b5eb9765d37",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-recovered.png": "0237b290eafc35a09d7ae33f6f4be138bb06246bff29cd3ebe35170bdbb02846",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-recovered.png": "4507b72b353e7f77692c8a1ff374765a027142d0ba233ddba047c17f32e63da4",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-baseline-saved.png": "220ebcf851237afd809d15b9071c331172f84b348f87accad5d24383ddbcea8c",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-baseline-saved.png": "23f06a8956ac6d97a771d685f28a234fb3686204dfaca3bfb275a61858a25515",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-settings.png": "bba21975413d3a09192a79e3e6c251a7482d4b885b81c8f62fb77b5354158350",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-settings.png": "305811a9709a8997428884cfd9366a5125c24d9e50fcb639a5ddcea8fb4cf396",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-conversation.png": "31e8bb21748b52e2f38c435a23160686249f304046162e86be9bc26067811fc7",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-conversation.png": "b4ab26bbd5770276a304689b91cd2b53f8a8a9f37ef34fb125d58f2509b3dc27",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-stats.png": "7923ab75c099085869f15ad0d7a94f3c20c5d72ab8c56dd0c974ca4864075294",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-stats.png": "55b33934304b538a26316778007142ad30fa8f6a608c11d78b850cae4ac8476f",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-off.png": "3e9428348861e39ffa50b464b83286c7f60e759542a260682d4af1c282459200",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-off.png": "3d719673a23453d584870039f4d596898824b1dafd55a35f463c2aa25ea2835f",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-live.png": "a4c65353ae21710b35e16dd8f7db75f0e3f608d680ed53a271f6d32d6805aa5f",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-live.png": "13a0ac13cfbcb328eee9a488c058ffd21646fe61398b72dc563867821bffcc64",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-preparing.png": "6cc484419f13bb4b366042ad022df532cd8a6a408b30f3e0ebd07c7e6e620edb",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-preparing.png": "7f6bf400d8fe2c9deecf4bb9819a76e1ec8485e0114c00215b360a0abd237e20",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-estimate.png": "6cc484419f13bb4b366042ad022df532cd8a6a408b30f3e0ebd07c7e6e620edb",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-estimate.png": "7f6bf400d8fe2c9deecf4bb9819a76e1ec8485e0114c00215b360a0abd237e20",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-updating.png": "10c0f4fddf9b2e5d498df94c3c2441a01ce0e19199afecf2ac059f54b6035353",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-updating.png": "0991311fb3a919de2d74df124e5e779cb6ccb65b1d936dc9bd0b1225c9127b1f",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-timeout.png": "90b9e057228fe8112b72358650132dfce135c2866b9c21999ec04cb776e73582",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-timeout.png": "2ad2a7fd0b25780aa9c117f2719731a1b6f7f18485f21b64cd442162e0ad457a",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-failed.png": "eb38c14d427e932d4b1fb7647caa5144d4df64d5d6979339638639307121fd84",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-failed.png": "a3c97f5e037985930886d4c1585cf21f16d4db956eb35e8ddd2dc9380e94c2d4",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-ready.png": "83cfc48ad29074e5ada5ad39b2130a255ce1c9192cc8ab93ae16917ece8e042a",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-ready.png": "fd42b9429a7e213c8b52509d8f6e6d64b21f2d90b01d7ab806f8954d129e3330",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/core-merge.txt": "f5e385c16d4403c24f2ec4bc4d841ec1740c8fe13170d05f7f978b841bd6473e"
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
        "visual": "Desktop capture shows finite timeout copy and Retry whose accessible name matches visible text, with no spinner or stuck busy state.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/timeout": {
        "capture": "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-timeout.png",
        "simplicity": "Existing phone host sheet and cost panel stay; the details render in one scrolling body with touch-sized existing action and no added controls.",
        "visual": "Phone capture shows timeout copy and touch-sized Retry with matching accessible name inside the still-open host sheet and no clipping.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "desktop/failed": {
        "capture": "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-failed.png",
        "simplicity": "Existing failure shell and single action are reused; only localized temporary-unavailable copy and accessible Retry label are shown, with no invented zero.",
        "visual": "Desktop capture shows Saved usage is temporarily unavailable. Try again. with the Retry action and matching accessible name; no preparing copy, overlap, or clipping.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/failed": {
        "capture": "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-failed.png",
        "simplicity": "Existing phone host sheet and single action are reused; failure copy and touch-sized Retry stay inside the panel with no added controls.",
        "visual": "Phone capture shows temporary saved usage unavailable copy and touch-sized Retry inside the still-open host sheet with no clipping or preparing text.",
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
