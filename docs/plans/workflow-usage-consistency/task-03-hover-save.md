---
id: "03-hover-save"
specification_version: 1
title: "Persist changed Session Cost observations"
status: in_progress
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-COSTS-USAGE-CONSISTENCY-001
acceptance_criteria:
  - AC-COSTS-USAGE-CONSISTENCY-001.3
  - AC-COSTS-USAGE-CONSISTENCY-001.5
  - AC-COSTS-USAGE-CONSISTENCY-001.6
system_design:
  - ../../specs/costs/system-design/workflow-usage-consistency.md
---

# Task 03-hover-save: Persist changed Session Cost observations

## Summary

In the dedicated Session Cost checkout, route stale/changed hover requests through the existing ownership refresh queue. Preserve read-only failures, target eligibility, publication readback, cancellation boundaries and explicit off behavior. Keep the worker responsible for background and final collection.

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
    "apps/backend/internal/plugins/host_usage_history.go",
    "apps/backend/internal/plugins/host_usage_ownership.go",
    "apps/backend/internal/plugins/host_usage_publication_test.go",
    "docs/plans/workflow-usage-consistency/plugin-inputs.md"
  ],
  "scenarios": [
    {
      "id": "hover-persistence",
      "ac": [
        "AC-COSTS-USAGE-CONSISTENCY-001.3",
        "AC-COSTS-USAGE-CONSISTENCY-001.5",
        "AC-COSTS-USAGE-CONSISTENCY-001.6"
      ],
      "owner": "03-hover-save",
      "setup": "Synthetic local transcript and compatible Host; both tracking toggles; stale canonical publication",
      "action": "Let the collector interval elapse on a running session without hover; hover inside and outside the 30-second freshness window; hover concurrently, append usage, repeat unchanged, cancel one waiter, restart worker, revoke target, finish session without hover",
      "expected": "Running session saves at the interval; only a hover outside the window requests collection; one current scoped publication; no duplicate revisions; worker survives waiter close; off/denied requests never write; final collection succeeds",
      "check": "Plugin TestHoverPersistence plus canonical/collector tests and bundle.test.mjs; record actual sibling source hashes and package digest",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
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
(cd ../kdlbs-kandev-plugin-session-cost-main && go test ./server/... -run 'Test.*(HoverPersistence|Canonical|Collector|LiveUsage|OwnershipRefresh|ResponsiveActionHover)')
(cd ../kdlbs-kandev-plugin-session-cost-main && node --test test/bundle.test.mjs)
(cd ../kdlbs-kandev-plugin-session-cost-main && make check-format vet)
(cd ../kdlbs-kandev-plugin-session-cost-main && make verify-package-host KANDEV_PACK_ROOT=../kdlbs-kandev)
(cd apps/backend && go test -trimpath -tags fts5 ./internal/plugins -run 'TestUsageHistoryHost')
git diff --check
```

The most consequential failure is overlapping native and plugin usage appearing
twice after a concurrent refresh/restart. The selected-usage and installed-flow
fixtures must assert independent readback, not merely a successful response.
Also inspect source eligibility and opt-out side effects. Keep every failure,
record exact commands, test counts, dirty revisions and capture hashes. Run
focused changed-file formatting/lint and the applicable type/build checks before
handoff. Broad CI is supplementary; no required local scenario is deferred.

## Files likely touched

- `apps/backend/internal/plugins/host_usage_history.go`
- `apps/backend/internal/plugins/host_usage_ownership.go`
- `apps/backend/internal/plugins/host_usage_publication_test.go`
- `docs/plans/workflow-usage-consistency/plugin-inputs.md`

Plugin-owned paths and revision requirements: [plugin inputs](plugin-inputs.md).

## Dependencies

None; independent implementation may start after explicit authorization.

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

## Resume

```json
{
  "progress": "A stale hover saves through the ownership queue and unchanged hovers add no publication. A ready live estimate is labelled Not saved.",
  "files": "Plugin ui/bundle.js, test/bundle.test.mjs and server/responsive_usage_test.go.",
  "evidence": "All plugin Go tests passed. The installed scenario passed on desktop and phone, including rebuild and restart.",
  "remaining": "Cancelled waiter, revoked target and final collection without hover as one integrated case.",
  "next": "Add those cases to the hover persistence test."
}
```

## Results

`TestResponsiveActionHoverPollsAndPersistsOverSavedUsage` passes. The installed scenario
that earlier stopped on the rebuild status text now completes on desktop and phone.
Ten plugin tests in `retained-usage-state-inspection` fail in this environment with and
without the change. The candidate package is recorded in [plugin inputs](plugin-inputs.md).

Job 2B source update: `TestHoverPersistence` now covers a running session saved
by the scheduled pass without hover, the 30-second freshness window, concurrent
hover coalescing, a cancelled caller not stopping the admitted worker, a revoked
target writing nothing, and final collection without hover. A separate
`TestReportCoordinatorCancelledWaiterKeepsSharedReport` covers the shared waiter
boundary. Plugin-only tests pass with the local SDK checkout; installed package
and SDK v0.12.0 release proof remain blocked as reported in plugin inputs.
