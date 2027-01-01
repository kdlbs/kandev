---
id: "04-defaults"
specification_version: 1
title: "Enable defaults and prove the installed flow"
status: pending
wave: 4
depends_on: ["01-panel", "02-selected-usage", "03-hover-save", "05-bounded-collection", "06-step-attribution"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-COSTS-USAGE-CONSISTENCY-001
acceptance_criteria:
  - AC-COSTS-USAGE-CONSISTENCY-001.2
  - AC-COSTS-USAGE-CONSISTENCY-001.3
  - AC-COSTS-USAGE-CONSISTENCY-001.4
  - AC-COSTS-USAGE-CONSISTENCY-001.5
  - AC-COSTS-USAGE-CONSISTENCY-001.6
system_design:
  - ../../specs/costs/system-design/workflow-usage-consistency.md
---

# Task 04-defaults: Enable defaults and prove the installed flow

## Summary

By explicit user decision on 2026-12-31, the runtime `features.usageHistory`
default was flipped on in production, development, and E2E ahead of this
order's installed-release gate. The gate remains open: the compatible plugin
absent-setting default and the installed desktop/phone, upgrade, duplicate
refresh, recovery, and opt-out proof are still pending. Preserve all explicit
false values and existing restart precedence. Update public usage guides and
prove the full installed-plugin flow on a disposable instance.

## In scope

The boundary and scenarios below, plus corresponding localization and focused tests.

## Out of scope

Historical import, native ledger repair, live user installations and unrelated settings.

## Acceptance

- All owned scenarios pass against current source and linked contracts.
- No duplicated usage, implicit opt-in migration or unsafe scope expansion.
- Visible outcomes use shared data and accessible desktop/phone surfaces.

## ASCII UI preview

UI-01: Desktop plus menu and panel (AC .1)
```text
[Conversation] [Workflow usage] [+]
                              Plan
                              Workflow usage
                              ...
```
Workflow usage remains selectable when already open: focus one panel. It also
opens an empty report. Place it next to Plan; spacing and icons are illustrative.

UI-02: Desktop saved usage states (AC .3-.6)
```text
Conversation | Workflow                  [Close]
Est. cost $1.22       Tokens 1.2M         Saved
Analysis             $1.22
Unattributed         $0.00
[Full breakdown]

Live estimate $1.30   Saving...
Last saved $1.22      Waiting for publication
Last saved $1.22      Could not update [Retry]
Live estimate $1.30   Tracking off; not saved
No measurement       Unavailable
Measured zero        $0.00
```
Alternative states, not simultaneous rows. Keep source/coverage visible; an
unknown step is not zero. Partial known totals retain the existing partial marker.

UI-03: Phone entry and full-height report (AC .1, .5)
```text
Task actions
[Usage]
  Conversation | Workflow
  [Full breakdown]

[Back] Workflow usage
Whole task, all time
Est. cost       $1.22
Tokens          1.2M
Agent time      3m 36s
Turns           3
Analysis        $1.22
Unattributed    $0.00
```
Reuse PhoneTaskNavigation, Usage drawer and MobileWorkflowUsage. Keep the header
fixed, body as the single vertical scroll owner, safe-area clearance and 44px
touch actions. Close the entry drawer before opening the full-height view.
Empty, preparing, partial and retry states use the same hierarchy. Returning to
desktop preserves its layout. These structural choices are required; copy and
amounts are illustrative and must be localized.

Full combined preview: [plan](plan.md#ascii-ui-preview).

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/profiles/profiles.yaml",
    "apps/backend/internal/runtimeflags/registry.go",
    "apps/backend/internal/runtimeflags/service_test.go",
    "apps/backend/internal/backendapp/usage_history_startup_test.go",
    "apps/backend/internal/plugins/config_test.go",
    "apps/web/lib/state/slices/features/features-contract.test.ts",
    "apps/web/e2e/tests/layout/usage-history-startup.spec.ts",
    "apps/web/e2e/tests/layout/mobile-usage-history-startup.spec.ts",
    "apps/web/e2e/helpers/usage-history-startup.ts",
    "docs/public/usage-history.md",
    "docs/public/workflow-usage.md",
    "docs/plans/workflow-usage-consistency/plugin-inputs.md",
    "apps/web/components/task/dockview-add-panel-items.tsx",
    "apps/web/lib/state/dockview-extra-panel-actions.ts",
    "apps/web/components/task/mobile/phone-task-navigation.tsx",
    "apps/web/components/task/usage/mobile-workflow-usage.tsx",
    "apps/web/e2e/tests/chat/workflow-usage-panel.spec.ts",
    "apps/web/e2e/tests/chat/mobile-workflow-usage-panel.spec.ts",
    "apps/backend/internal/task/service/service_usage.go",
    "apps/backend/internal/task/stepusage/measure.go",
    "apps/backend/internal/task/stepusage/evidence.go",
    "apps/backend/internal/task/repository/sqlite/step_usage_read.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_canonical.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_segments_native.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_segments_preference.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_segments_preference_test.go",
    "apps/backend/internal/analytics/repository/sqlite/workflow_usage_attribution.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_segments_quality.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_segments_selection.go",
    "apps/backend/internal/analytics/repository/sqlite/workflow_usage.go",
    "apps/backend/internal/task/handlers/task_usage_handlers.go",
    "apps/backend/internal/task/service/service_usage_test.go",
    "apps/backend/internal/analytics/repository/sqlite/workflow_usage_selection_test.go",
    "apps/web/hooks/domains/session/use-conversation-usage.ts",
    "apps/web/hooks/domains/session/use-workflow-usage.ts",
    "apps/web/lib/utils/workflow-usage.ts",
    "apps/web/components/task/chat/conversation-usage-display.tsx",
    "apps/web/components/task/chat/conversation-usage-display.test.tsx",
    "apps/web/e2e/tests/chat/workflow-usage.spec.ts",
    "apps/web/e2e/tests/chat/mobile-workflow-usage.spec.ts",
    "apps/backend/internal/plugins/host_usage_history.go",
    "apps/backend/internal/plugins/host_usage_ownership.go",
    "apps/backend/internal/plugins/host_usage_publication_test.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_publish.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_aggregate.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_aggregate_publish.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_schema.go",
    "pluginsdk/usage_ownership.go",
    "pluginsdk/usage_history.go",
    "pluginsdk/live_usage_source.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_current_target.go",
    "pluginsdk/usage_ownership_proto.go",
    "pluginsdk/usage_ownership_validation.go",
    "pluginsdk/proto/kandev/plugin/v1/plugin.proto",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_manifest.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_seal.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_delta_test.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_step_split_test.go",
    "apps/web/components/task/usage/workflow-usage-summary.tsx",
    "apps/web/e2e/tests/chat/workflow-usage-helpers.ts",
    "apps/web/components/task/dockview-header-actions.tsx",
    "apps/backend/internal/task/dto/step_usage_availability_test.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_metric_applicability_integration_test.go",
    "apps/web/lib/utils/workflow-usage.test.ts",
    "apps/web/components/task/usage/workflow-usage-visit.tsx",
    "apps/backend/internal/analytics/repository/sqlite/repository.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_projection_generation.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_projection_publication.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_projection_read.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_projection_schema.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_report.go",
    "apps/backend/internal/backendapp/services.go",
    "apps/backend/internal/task/dto/step_usage.go",
    "apps/backend/internal/task/dto/usage_totals.go",
    "apps/backend/internal/task/models/usage_totals.go",
    "apps/backend/internal/task/service/service.go",
    "apps/backend/internal/task/stepusage/aggregate.go",
    "apps/backend/internal/task/stepusage/input.go",
    "apps/backend/internal/task/stepusage/report.go",
    "apps/web/components/task/usage/conversation-usage-charts.tsx",
    "apps/web/components/task/usage/workflow-usage-panel.tsx",
    "apps/web/lib/api/domains/conversation-usage-api.test.ts",
    "apps/web/lib/api/domains/conversation-usage-api.ts",
    "apps/web/lib/types/conversation-usage.ts",
    "apps/web/lib/types/workflow-usage.ts",
    "apps/web/lib/utils/conversation-usage.ts",
    "apps/web/src/locales/en/task.json",
    "apps/web/src/locales/fr/task.json",
    "apps/web/src/locales/ja/task.json",
    "apps/web/src/locales/ko/task.json",
    "apps/web/src/locales/pseudo/task.json",
    "apps/web/src/locales/pt-pt/task.json",
    "apps/web/src/locales/zh-cn/task.json",
    "apps/web/src/locales/zh-hk/task.json",
    "apps/web/src/locales/zh-tw/task.json",
    "apps/backend/internal/analytics/repository/sqlite/workflow_usage_selection.go",
    "apps/web/e2e/tests/chat/native-workflow-usage-fixture.ts",
    "apps/web/e2e/tests/layout/stats-workflows.spec.ts",
    "apps/web/e2e/tests/layout/mobile-stats-workflows.spec.ts"
  ],
  "scenarios": [
    {
      "id": "default-precedence",
      "ac": [
        "AC-COSTS-USAGE-CONSISTENCY-001.2",
        "AC-COSTS-USAGE-CONSISTENCY-001.6"
      ],
      "owner": "04-defaults",
      "setup": "Fresh prod/dev/E2E profiles and upgraded saved configs with absent/true/false/malformed plugin setting; explicit environment and database overrides",
      "action": "Boot, save unrelated setting, restart, disable history and collection independently",
      "expected": "Prod, dev and E2E history plus absent plugin choice enabled; explicit or ambiguous false preserved; no closed-session import; disabled gates hold",
      "check": "Runtime/profile tests, TestUsageHistoryStartup and plugin TestHoverPersistence/default cases",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "installed-flow",
      "ac": [
        "AC-COSTS-USAGE-CONSISTENCY-001.2",
        "AC-COSTS-USAGE-CONSISTENCY-001.3",
        "AC-COSTS-USAGE-CONSISTENCY-001.4",
        "AC-COSTS-USAGE-CONSISTENCY-001.5",
        "AC-COSTS-USAGE-CONSISTENCY-001.6"
      ],
      "owner": "04-defaults",
      "setup": "Candidate packaged plugin with a one-minute collection interval on isolated SQLite and PostgreSQL instances with synthetic bound transcripts; record core SHA, plugin SHA, dirty diff and package SHA256",
      "action": "Upgrade/restart; with Workflow usage open, append usage and hover/tap, then append again and wait for a one-minute interval without hover; observe saving/publication, open report, reload, repeat, interrupt saving, retry, opt out, finish a session without hover",
      "expected": "Open report updates after the hover and again after the interval, with no reload; saved plugin amount matches conversation and whole-task workflow; cost appears on the active step; Unattributed holds only unproved usage; no duplicate; recovery and opt-out persist; no broad scan",
      "check": "Extend usage-history-startup desktop/mobile specs using actual installed package; independent database/canonical readback; UI review and screenshots",
      "surfaces": [
        "desktop/saved",
        "desktop/saving-retry",
        "desktop/tracking-off",
        "phone/saved",
        "phone/saving-retry",
        "phone/tracking-off"
      ],
      "cadence": "integrated"
    }
  ]
}
```

## Verification

Run from core root. In a fresh workspace install dependencies once with
`(cd apps && pnpm install --frozen-lockfile)`. Managed E2E must rebuild affected
inputs; do not reuse stale binaries. Use synthetic data, private provider homes,
loopback services and disposable PostgreSQL, never a production DSN. Repeat
storage cases with KANDEV_TEST_POSTGRES_DSN set to that disposable database;
a skipped PostgreSQL case is not passing proof. Read scoped instructions and
TDD test-value gate before extending tests. Newly named tests below are planned,
not existing proof. Existing tests should be extended where sufficient.

```bash
usage_package_name=$(make -s -C ../kdlbs-kandev-plugin-session-cost-main package-file)
case "$usage_package_name" in
  kandev-session-cost-*.tar.gz) ;;
  *) exit 1 ;;
esac
export SESSION_COST_PACKAGE="$PWD/../kdlbs-kandev-plugin-session-cost-main/$usage_package_name"
test -s "$SESSION_COST_PACKAGE"
(cd apps/backend && go test -trimpath -tags fts5 ./internal/runtimeflags ./internal/common/config ./internal/profiles)
(cd apps/backend && go test -trimpath -tags fts5 ./internal/backendapp -run 'TestUsageHistoryStartup')
(cd apps/web && pnpm exec vitest run lib/state/slices/features/features-contract.test.ts)
(cd apps/web && pnpm e2e:run --host --project=chromium e2e/tests/layout/usage-history-startup.spec.ts)
(cd apps/web && pnpm e2e:run --host --project=mobile-chrome e2e/tests/layout/mobile-usage-history-startup.spec.ts)
node --test scripts/validate-public-docs.test.mjs
node scripts/validate-public-docs.mjs
git diff --check
```

The E2E commands run on the host because the Docker runner does not forward
`SESSION_COST_PACKAGE`. A skipped installed-plugin case is a failure.

The most consequential failure is overlapping native and plugin usage appearing
twice after a concurrent refresh/restart. The selected-usage and installed-flow
fixtures must assert independent readback, not merely a successful response.
Also inspect source eligibility and opt-out side effects. Keep every failure,
record exact commands, test counts, dirty revisions and capture hashes. Run
focused changed-file formatting/lint and the applicable type/build checks before
handoff. Broad CI is supplementary; no required local scenario is deferred.

## Files likely touched

- `profiles.yaml`
- `apps/backend/internal/runtimeflags/registry.go`
- `apps/backend/internal/runtimeflags/service_test.go`
- `apps/backend/internal/backendapp/usage_history_startup_test.go`
- `apps/backend/internal/plugins/config_test.go`
- `apps/web/lib/state/slices/features/features-contract.test.ts`
- `apps/web/e2e/tests/layout/usage-history-startup.spec.ts`
- `apps/web/e2e/tests/layout/mobile-usage-history-startup.spec.ts`
- `apps/web/e2e/helpers/usage-history-startup.ts`
- `docs/public/usage-history.md`
- `docs/public/workflow-usage.md`
- `docs/plans/workflow-usage-consistency/plugin-inputs.md`
- `apps/web/components/task/dockview-add-panel-items.tsx`
- `apps/web/lib/state/dockview-extra-panel-actions.ts`
- `apps/web/components/task/mobile/phone-task-navigation.tsx`
- `apps/web/components/task/usage/mobile-workflow-usage.tsx`
- `apps/web/e2e/tests/chat/workflow-usage-panel.spec.ts`
- `apps/web/e2e/tests/chat/mobile-workflow-usage-panel.spec.ts`
- `apps/backend/internal/task/service/service_usage.go`
- `apps/backend/internal/task/stepusage/measure.go`
- `apps/backend/internal/task/stepusage/evidence.go`
- `apps/backend/internal/task/repository/sqlite/step_usage_read.go`
- `apps/backend/internal/analytics/repository/sqlite/usage_history_canonical.go`
- `apps/backend/internal/analytics/repository/sqlite/workflow_usage.go`
- `apps/backend/internal/task/handlers/task_usage_handlers.go`
- `apps/backend/internal/task/service/service_usage_test.go`
- `apps/backend/internal/analytics/repository/sqlite/workflow_usage_selection_test.go`
- `apps/web/hooks/domains/session/use-conversation-usage.ts`
- `apps/web/hooks/domains/session/use-workflow-usage.ts`
- `apps/web/lib/utils/workflow-usage.ts`
- `apps/web/components/task/chat/conversation-usage-display.tsx`
- `apps/web/components/task/chat/conversation-usage-display.test.tsx`
- `apps/web/e2e/tests/chat/workflow-usage.spec.ts`
- `apps/web/e2e/tests/chat/mobile-workflow-usage.spec.ts`
- `apps/backend/internal/plugins/host_usage_history.go`
- `apps/backend/internal/plugins/host_usage_ownership.go`
- `apps/backend/internal/plugins/host_usage_publication_test.go`
- `apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_publish.go`
- `apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_aggregate.go`
- `apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_aggregate_publish.go`
- `apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_schema.go`
- `pluginsdk/usage_ownership.go`
- `pluginsdk/usage_history.go`
- `pluginsdk/live_usage_source.go`
- `apps/backend/internal/analytics/repository/sqlite/usage_history_current_target.go`
- `pluginsdk/usage_ownership_proto.go`
- `pluginsdk/usage_ownership_validation.go`
- `pluginsdk/proto/kandev/plugin/v1/plugin.proto`
- `apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_manifest.go`
- `apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_seal.go`
- `apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_delta_test.go`
- `apps/backend/internal/analytics/repository/sqlite/usage_history_step_split_test.go`

Plugin-owned paths and revision requirements: [plugin inputs](plugin-inputs.md).

The installed-flow must fail if SESSION_COST_PACKAGE is absent or invalid; never accept a skipped plugin case. Capture the archive SHA256 and actual loaded plugin version. Repeat the two browser commands against the isolated PostgreSQL setup as well as SQLite.

## Dependencies

01-panel, 02-selected-usage, 03-hover-save, 05-bounded-collection, 06-step-attribution

## Risks

Canonical publication can lag admission. Preserve source/coverage instead of
filling gaps with zero. Plugin and core ship separately; exact package proof is
required and missing local prerequisites block affected verification.

## Parallelism

sequential

## Inputs

[Requirements](../../specs/costs/requirements/workflow-usage-consistency.md),
[design](../../specs/costs/system-design/workflow-usage-consistency.md), existing
usage tests and the scenario source list. Add newly discovered inputs before
recording proof. No subagents authorized.

## Results

Pending the installed-release gate. On 2026-12-31 the user explicitly directed
the runtime `features.usageHistory` / `KANDEV_FEATURES_USAGE_HISTORY` default
on in production, development, and E2E ahead of that gate. `profiles.yaml`, the
backend config test, and the frontend fallback now reflect that early flip;
explicit configured, saved, and environment false remain effective. Focused
SQLite and PostgreSQL startup tests prove that an explicit-false upgrade stays
off and that the default-on first boot imports existing native usage in
background batches with idempotent later boots. This is not installed-plugin
flow proof and does not close the gate.

The installed Chromium test verified saved task usage with both settings
explicitly enabled. The plugin `collect_statistics` default and absent-key
fallback remain false, and no plugin repository was changed. The required
release order remains: merge core, cut host `0.112.0` so its release workflow
publishes SDK `0.12.0`; update plugin `go.sum` (`go mod tidy`), verify/package
against SDK `0.12.0`, and release the plugin; then run the installed
desktop/phone plus SQLite/PostgreSQL upgrade, concurrent refresh, recovery, and
opt-out scenarios. No plugin default promotion or installed receipt is claimed
here.
