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
    ".changelog/pr-6076.json",
    "docs/specs/costs/system-design/usage-history-import.md"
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
    "revision": "core 619387deb6db + plugin b23d2f76adf6 (source hashes in revision.txt)",
    "observed": "Desktop chromium spec passed (2 tests: native + Session Cost), and phone mobile-chrome spec passed 2/2 in each of three consecutive stability runs (6/6 phone cases) with candidate package 3597499cdbf7f20c2ac04af61e24330ec843e02596b0415f1b3d8c0677cb805b. Native Settings off/on restart preserved 150-token conversation usage and Stats token usage while enabled; off preserved native conversation usage, returned 404 for Stats API, hid the Token Usage tab, and restored totals after re-enable. Refreshed desktop/phone captures cover all native and plugin surfaces. Core focused startup suite and synthetic merge remain recorded at unchanged core app source; docs and changelog validation passed.",
    "digest": "935f49897376b026c9af380d236ad167aa48053cefdbe0afa752a41950b04e2b",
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
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/e2e-desktop.txt": "170a2a2a5a0c583af76ced7a74eb9a8a39429e50f5f1b60a4b6667dc99b5b51f",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/e2e-mobile.txt": "472cce9a8e052b54d8306502fab049d8d6a84eb154a14cb3365fa38a960c1dd3",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/baseline-plugin.txt": "ec9102040b950e59737815c702e7ce5d9446aafdda9eb5f2298f244d72cfdbe8",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/features-contract.txt": "916fa8f96d7b4533d37160f18b6cdb8030f32d79fc6813d54a0496272af9477c",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/plugin-package.txt": "4f906a06a6d2c5924561a98090d74073aff2df816b4dc13e614147e550f39bbe",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/plugin-make-test.txt": "76fc8b671ea92428d49bff0a20f716f948f44230ab55f9efcc376424eba9f972",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/revision.txt": "f64bc9e35799520a70e511053214267871532dcaa5b20a5c883293637d9047fe",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-recovered.png": "b8fa42f2482684dbdd3155639f787d970f175f2dc740018dc06e1c2171a0249a",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-recovered.png": "c551f039b5ad7216105e7d07b3b9cef5ac2aa6c597070ab51f9c578f0953359b",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-baseline-saved.png": "220ebcf851237afd809d15b9071c331172f84b348f87accad5d24383ddbcea8c",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-baseline-saved.png": "23f06a8956ac6d97a771d685f28a234fb3686204dfaca3bfb275a61858a25515",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-settings.png": "bba21975413d3a09192a79e3e6c251a7482d4b885b81c8f62fb77b5354158350",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-settings.png": "305811a9709a8997428884cfd9366a5125c24d9e50fcb639a5ddcea8fb4cf396",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-conversation.png": "89465cd1393da73aa537dc95d15a2650964d23f863a9cd58cf2a28f2879dec91",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-conversation.png": "c8fcbf5f8f6ea98912d88d3126e0910b21f773433f02878b193b0582f50a0405",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-stats.png": "79b78a3ebe87546f5a03624b158e8f6c5fcf670cfa9559955c5a94e1ae6f319b",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-stats.png": "0e2f110d0b2eac1150435dc75a7011f19c4de84a01d8d9325582dfc1db4597bd",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-off.png": "c4a32302d74975136d0ba50efcc486944162732477014983395eaf42c0280c8b",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-off.png": "3d719673a23453d584870039f4d596898824b1dafd55a35f463c2aa25ea2835f",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-live.png": "4470b04b858014cf17e78708ff1ae455b44c7fa3a2901a6c92b582564fe2951b",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-live.png": "13a0ac13cfbcb328eee9a488c058ffd21646fe61398b72dc563867821bffcc64",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-preparing.png": "eb5d9ae00f995c7769e0e5dbf08dabebb78d2ba6ae407d2091387e11861de589",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-preparing.png": "353fa91e9ce8a18591fc1ab6827a6009646ab2ebfe7b7f22381035250eb24c22",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-estimate.png": "eb5d9ae00f995c7769e0e5dbf08dabebb78d2ba6ae407d2091387e11861de589",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-estimate.png": "353fa91e9ce8a18591fc1ab6827a6009646ab2ebfe7b7f22381035250eb24c22",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-updating.png": "1c69b070a7f57c922f1f99388b879c872d6ded4ccc69a61ee9783a238dc7e149",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-updating.png": "c84153647bc4a74290f25bf0d46d6e947e564bb864d80c01a7a291190cdd621b",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-timeout.png": "7dbd07c817a6c5dac78e384ea5eff9862eeee0eee6e1047021cbd82512ef9f97",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-timeout.png": "0b7e788e787011c1c7a68c359bf6928e13fe0c63c3255d47e8ada7bb3fa3753c",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-failed.png": "38fc48b373ea1e77ac576b3215fc07460646aa6212fe3cb3a5bd62f5b90b1657",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-failed.png": "636fd991f05352917b0a0f4105006313108ec0c354ce95f6b3cb5ef8ec0dcddb",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-ready.png": "c435f00a609af2a212e31589d72d60f642dafa5f8f547238af3372d720777730",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-ready.png": "3c2e001fd33f1f6530373ed5fe80c66743a15e2b65665f396fcb46bc7d2c0267",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/core-merge.txt": "a22fe367efff9447f449b1a6637fc1f49cad1d592af225ad58f4b96c5a547c2b"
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
    "revision": "core 619387deb6db + plugin b23d2f76adf6 (source hashes in revision.txt)",
    "observed": "Desktop chromium and phone mobile-chrome Session Cost scenarios passed with candidate package 3597499cdbf7f20c2ac04af61e24330ec843e02596b0415f1b3d8c0677cb805b; phone spec completed three consecutive runs (all 2 passed) after source-scoped toolbar path changes. Candidate exercised off live estimate, preparing estimate distinct from saved, held rebuild retaining last saved, server-side saved_unavailable failure with explicit Retry and recovery to saved data, finite request timeout with accessible Retry, fresh ready recovery, and one visible refresh control. Refreshed captures reviewed; phone host sheet stayed open through refresh/retry and recovered without duplicate or placeholder zero. Unchanged 5a575f8 baseline remains recorded.",
    "digest": "935f49897376b026c9af380d236ad167aa48053cefdbe0afa752a41950b04e2b",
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
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/core-merge.txt",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/host-action-live.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/e2e-desktop.txt": "170a2a2a5a0c583af76ced7a74eb9a8a39429e50f5f1b60a4b6667dc99b5b51f",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/e2e-mobile.txt": "472cce9a8e052b54d8306502fab049d8d6a84eb154a14cb3365fa38a960c1dd3",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/baseline-plugin.txt": "ec9102040b950e59737815c702e7ce5d9446aafdda9eb5f2298f244d72cfdbe8",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/features-contract.txt": "916fa8f96d7b4533d37160f18b6cdb8030f32d79fc6813d54a0496272af9477c",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/plugin-package.txt": "4f906a06a6d2c5924561a98090d74073aff2df816b4dc13e614147e550f39bbe",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/plugin-make-test.txt": "76fc8b671ea92428d49bff0a20f716f948f44230ab55f9efcc376424eba9f972",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/revision.txt": "f64bc9e35799520a70e511053214267871532dcaa5b20a5c883293637d9047fe",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-recovered.png": "b8fa42f2482684dbdd3155639f787d970f175f2dc740018dc06e1c2171a0249a",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-recovered.png": "c551f039b5ad7216105e7d07b3b9cef5ac2aa6c597070ab51f9c578f0953359b",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-baseline-saved.png": "220ebcf851237afd809d15b9071c331172f84b348f87accad5d24383ddbcea8c",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-baseline-saved.png": "23f06a8956ac6d97a771d685f28a234fb3686204dfaca3bfb275a61858a25515",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-settings.png": "bba21975413d3a09192a79e3e6c251a7482d4b885b81c8f62fb77b5354158350",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-settings.png": "305811a9709a8997428884cfd9366a5125c24d9e50fcb639a5ddcea8fb4cf396",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-conversation.png": "89465cd1393da73aa537dc95d15a2650964d23f863a9cd58cf2a28f2879dec91",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-conversation.png": "c8fcbf5f8f6ea98912d88d3126e0910b21f773433f02878b193b0582f50a0405",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-stats.png": "79b78a3ebe87546f5a03624b158e8f6c5fcf670cfa9559955c5a94e1ae6f319b",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-stats.png": "0e2f110d0b2eac1150435dc75a7011f19c4de84a01d8d9325582dfc1db4597bd",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-off.png": "c4a32302d74975136d0ba50efcc486944162732477014983395eaf42c0280c8b",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-off.png": "3d719673a23453d584870039f4d596898824b1dafd55a35f463c2aa25ea2835f",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-live.png": "4470b04b858014cf17e78708ff1ae455b44c7fa3a2901a6c92b582564fe2951b",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-live.png": "13a0ac13cfbcb328eee9a488c058ffd21646fe61398b72dc563867821bffcc64",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-preparing.png": "eb5d9ae00f995c7769e0e5dbf08dabebb78d2ba6ae407d2091387e11861de589",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-preparing.png": "353fa91e9ce8a18591fc1ab6827a6009646ab2ebfe7b7f22381035250eb24c22",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-estimate.png": "eb5d9ae00f995c7769e0e5dbf08dabebb78d2ba6ae407d2091387e11861de589",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-estimate.png": "353fa91e9ce8a18591fc1ab6827a6009646ab2ebfe7b7f22381035250eb24c22",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-updating.png": "1c69b070a7f57c922f1f99388b879c872d6ded4ccc69a61ee9783a238dc7e149",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-updating.png": "c84153647bc4a74290f25bf0d46d6e947e564bb864d80c01a7a291190cdd621b",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-timeout.png": "7dbd07c817a6c5dac78e384ea5eff9862eeee0eee6e1047021cbd82512ef9f97",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-timeout.png": "0b7e788e787011c1c7a68c359bf6928e13fe0c63c3255d47e8ada7bb3fa3753c",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-failed.png": "38fc48b373ea1e77ac576b3215fc07460646aa6212fe3cb3a5bd62f5b90b1657",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-failed.png": "636fd991f05352917b0a0f4105006313108ec0c354ce95f6b3cb5ef8ec0dcddb",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/desktop-ready.png": "c435f00a609af2a212e31589d72d60f642dafa5f8f547238af3372d720777730",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/captures/phone-ready.png": "3c2e001fd33f1f6530373ed5fe80c66743a15e2b65665f396fcb46bc7d2c0267",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/core-merge.txt": "a22fe367efff9447f449b1a6637fc1f49cad1d592af225ad58f4b96c5a547c2b",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/host-action-live.txt": "d95945eafd0c1eaabfa1442852cdf32e4ea28e17d51be821cb7323f59126aa15"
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
