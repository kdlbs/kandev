---
id: "04-retention"
specification_version: 1
title: "Verify the Costs rollout against installation policy"
status: pending
wave: 4
depends_on: ["../workflow-usage-consistency/task-04-defaults.md"]
finishes_after: []
plan: plan.md
requirements:
  - REQ-PLATFORM-ROLLOUT-004
acceptance_criteria:
  - AC-PLATFORM-ROLLOUT-004.1
  - AC-PLATFORM-ROLLOUT-004.2
system_design:
  - ../../specs/platform/system-design/runtime-control-rollout.md
---

# Verify the Costs rollout against installation policy

## Summary

Extend upgrade and deletion coverage, reconcile startup documentation with the Costs delivery. Reuse its installed-plugin proof. Never flip the default independently.

## In scope

REQ-PLATFORM-ROLLOUT-004 and affected contract tests. Extend existing fixtures, keep unrelated defaults intact.

## Out of scope

Other controls, new permissions and plugin implementation.

## Acceptance

- AC-PLATFORM-ROLLOUT-004.1 Only the approved fallback changes. Native row persists with host off, no new retained rows or import. Plugin off stops plugin collection only.
- AC-PLATFORM-ROLLOUT-004.2 No automatic plugin import. One contribution per metric, no invented history, retained totals survive task deletion and scoped rows disappear on workspace deletion.

## ASCII UI preview

### UI-04 — Verify the Costs rollout against installation policy

AC-PLATFORM-ROLLOUT-004.1 and AC-PLATFORM-ROLLOUT-004.2. Workspace on desktop and phone.

```text
Stats > Token Usage
Preparing usage history > Saved totals
Off: Token Usage hidden
```

Use one scrolling column. On phones wrap labels and place actions below values. Preserve keyboard focus and accessible status text. Grouping and visibility are required, spacing and wording illustrative.

[Combined preview](plan.md#ascii-ui-preview)

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/profiles/profiles.yaml",
    "apps/backend/internal/profiles/profiles_test.go",
    "apps/backend/internal/runtimeflags/registry.go",
    "apps/backend/internal/runtimeflags/service_test.go",
    "apps/backend/internal/backendapp/storage.go",
    "apps/backend/internal/backendapp/services.go",
    "apps/backend/internal/task/repository/sqlite/usage_events_acceptance.go",
    "apps/web/e2e/helpers/usage-history-startup.ts",
    "apps/web/e2e/tests/layout/usage-history-startup.spec.ts",
    "apps/web/e2e/tests/layout/usage-history-toggle.spec.ts",
    "apps/web/e2e/tests/auth/usage-history-scope.spec.ts",
    "apps/web/e2e/tests/layout/mobile-usage-history-startup.spec.ts",
    "apps/backend/internal/backendapp/usage_history_toggle_test.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_source_reuse_test.go"
  ],
  "scenarios": [
    {
      "id": "retention-default",
      "ac": [
        "AC-PLATFORM-ROLLOUT-004.1"
      ],
      "owner": "04-retention",
      "setup": "Disposable upgrade with native usage, compatible plugin and separate explicit false cases",
      "action": "Compare production fallback before and after the Costs release gate, restart with host off and plugin off independently, send native usage",
      "expected": "Only the approved fallback changes. Native row persists with host off, no new retained rows or import. Plugin off stops plugin collection only",
      "check": "TestApplyProfile_DefaultsToProd and TestUsageHistoryOverrides plus layout/usage-history-startup.spec.ts and layout/mobile-usage-history-startup.spec.ts. Capture assertions and screenshots on both layouts.",
      "surfaces": [
        "desktop/default",
        "desktop/reload",
        "phone/default",
        "phone/reload"
      ]
    },
    {
      "id": "retention-recovery",
      "ac": [
        "AC-PLATFORM-ROLLOUT-004.2"
      ],
      "owner": "04-retention",
      "setup": "Disposable upgrade with native usage, compatible plugin and separate explicit false cases",
      "action": "Enable both, import the same eligible local work twice alongside ACP, restart, delete task, disable history and delete workspace. Include one missing transcript",
      "expected": "No automatic plugin import. One contribution per metric, no invented history, retained totals survive task deletion and scoped rows disappear on workspace deletion",
      "check": "Extend both startup specs with \u201creplayed import counts overlapping ACP once and skips missing transcripts\u201d. Run auth/usage-history-scope.spec.ts deleted-task owner case, TestUsageHistoryToggleOffStopsWritesAndKeepsErasure and TestUsageHistoryProductionWorkspaceEraseKeepsSourceGuards.",
      "surfaces": [
        "desktop/disabled",
        "desktop/restored",
        "phone/disabled",
        "phone/restored"
      ]
    }
  ]
}
```

## Verification

Follow the [pilot and release gates](plan.md#release-gates-and-owner-documents) and record evidence in Results.

Externally blocked on Costs 04, which depends on 01, 02, 03, 05 and 06 there. Capture the old production fallback from the previous build. Only after Costs changes it extend TestApplyProfile_DefaultsToProd for the new value. Never change the fallback here. Use the approved archive from [Costs verification](../workflow-usage-consistency/task-04-defaults.md#verification). Record its SHA256 and loaded version. Missing, invalid or skipped plugin cases fail this order.

For AC-PLATFORM-ROLLOUT-004.2 extend both startup specs with the named replay case above. Seed one identified ACP response, an overlapping plugin record and a missing transcript. Assert no implicit import, unchanged published totals after two explicit imports and restart, and no fabricated contribution. Verify retained task deletion in the auth suite's deleted-task owner case and disabled workspace erasure with TestUsageHistoryToggleOffStopsWritesAndKeepsErasure and TestUsageHistoryProductionWorkspaceEraseKeepsSourceGuards.

Highest risk is summing an ACP charge and its overlapping plugin estimate, or retaining data after erasure. Disposable upgrade with native usage, compatible plugin and separate explicit false cases. For AC-PLATFORM-ROLLOUT-004.1, compare production fallback before and after the Costs release gate, restart with host off and plugin off independently, send native usage. For AC-PLATFORM-ROLLOUT-004.2, enable both, import the same eligible local work twice alongside ACP, restart, delete task, disable history and delete workspace. Include one missing transcript. Record before and after values, relevant route responses and desktop and phone captures for each state. Use profile tests for real defaults and explicit matching overrides for E2E. Do not infer production behavior from E2E defaults. Run from root after manifest setup.

```bash
set -e
export SESSION_COST_PACKAGE="${SESSION_COST_PACKAGE:?Supply the approved Costs archive by absolute path}"
test -s "$SESSION_COST_PACKAGE"
sha256sum "$SESSION_COST_PACKAGE"
(cd apps/backend && go test -trimpath ./internal/profiles ./internal/runtimeflags ./internal/common/config -run 'UsageHistory|Profile|RuntimeFlag')
(cd apps/backend && go test -trimpath ./internal/backendapp ./internal/task/repository/sqlite ./internal/analytics/repository/sqlite -run "UsageHistory|RetainNative")
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/layout/usage-history-startup.spec.ts tests/layout/usage-history-toggle.spec.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --project auth tests/auth/usage-history-scope.spec.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --project mobile-chrome tests/layout/mobile-usage-history-startup.spec.ts)
git diff --check
```

## Files likely touched

See scenario inputs and docs/public/configuration.md. Update affected owner specs alongside the rollout.

## Dependencies

Require completed installed evidence from [Costs order 04](../workflow-usage-consistency/task-04-defaults.md) before closing this order. The runtime `features.usageHistory` profile default was flipped early by explicit user decision on 2026-12-31; that does not supply the installed evidence or close the gate. Use its disposable plugin fixture and approved build, never a user database.

## Risks

Summing an ACP charge and its overlapping plugin estimate, or retaining data after erasure. Stop on mismatches and restore the prior override before retry.

## Parallelism

sequential

## Inputs

[Requirements](../../specs/platform/requirements/runtime-control-rollout.md), [design](../../specs/platform/system-design/runtime-control-rollout.md) and the scenario files above.

## Results

Blocked by the installed-plugin evidence and policy gate in [Costs order 04](../workflow-usage-consistency/task-04-defaults.md), which remains pending. On 2026-12-31 the user explicitly directed the runtime `features.usageHistory` default on in production, development, and E2E ahead of that gate. `profiles.yaml`, the profile/config/frontend contract tests, startup/upgrade SQLite and PostgreSQL tests, specs, and public docs now record the early flip; explicit configured, saved, or environment false remains effective after upgrade. The compatible Session Cost plugin default and installed desktop/phone, upgrade, recovery, and opt-out receipts remain pending. No browser, installed, or policy receipt is claimed here, and no plugin repository was changed.
