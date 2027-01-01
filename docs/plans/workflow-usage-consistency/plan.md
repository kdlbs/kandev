---
created: 2026-12-29
status: in_progress
requirements:
  - REQ-COSTS-USAGE-CONSISTENCY-001
system_design:
  - ../../specs/costs/system-design/workflow-usage-consistency.md
legacy_specs: []
---

# Implementation Plan: Workflow usage access and saved costs

## Overview

Deliver [requirements](../../specs/costs/requirements/workflow-usage-consistency.md)
through the [design](../../specs/costs/system-design/workflow-usage-consistency.md). Costs owns both persisted selection and its
visible reports. Panel access, canonical reads and the plugin save path are
independent deliverables. Bounded collection then replaces whole-history scans, and
step attribution builds on it. Enable defaults only after all of these pass, then
prove their combined installed flow. Order 01 is done. Orders 02, 03, 05 and 06 are implemented in source with SQLite test proof; PostgreSQL repeats and the released-SDK installed flow remain pending. Order 04's runtime usage-history default was flipped on across production, development, and E2E by explicit user decision on 2026-12-31 ahead of the gate; the compatible plugin default and installed proof remain pending.

## Scope

### In scope

Plus-menu access; phone parity; default-on usage history in production, development,
and E2E plus absent plugin collection choice; changed-hover persistence; selected task/session/workflow
summaries; publication refresh; unavailable, partial and unattributed states;
session-scoped collection and publication; step attribution of plugin usage.

### Out of scope

Historical import, native ledger repair, Office budget policy, new remote
readers, live-installation changes, plugin auto-install and release automation.
Publication is deferred to the assigned PR step.

## Decisions and assumptions

The user chose step attribution on 2026-12-29 and asked that large agent stores stay
cheap. Collection cost is described from source inspection; it has not been profiled.

The user confirmed default-on tracking, preserving explicit opt-outs, saving
changed hover results and the initial plus-menu request. Existing stored false
without provenance remains off. On 2026-12-31 the user directed the runtime
usage-history default on in production, development, and E2E ahead of the
installed-release gate; explicit configured, saved, or environment false remains
effective after upgrade. The compatible plugin default and installed proof
remain open. The core checkout was clean before these design edits.
The Session Cost repository was attached for source inspection, not implementation.
No deployment, release, commit or delegation is authorized by this package.

## Technical approach

Reuse AddPanelMenuItems and addWorkflowUsagePanel. Reuse canonical contribution
selection for display reads, with per-metric coverage and reliable attribution;
do not copy costs into task metadata. Keep native events and Office unchanged.
Reuse the plugin ownership refresh queue; never submit an aggregate live value
as a fabricated native event. Keep profiles.yaml usage history on across
production, development, and E2E; the plugin missing-key default remains
pending. Retain restart/override semantics and all gates. Exact files and test
commands are in the six work orders.

Order 05 adds delta generations and scoped claim readers, so cost follows changed
sessions. Order 06 adds occurrence times and a split table; it does not alter
canonical selection. Both are the smallest additions that meet AC .7 and .8:
day-level data cannot identify a step, and a longer interval does not bound a scan.

Compatibility: native-only providers keep native evidence; supported local plugin
sources use verified binding and existing reader capability; missing/remote/unsafe
sources show unavailable or native-only coverage. Old Hosts do not gain writes
through live context. Verify Codex ACP/app-server synthetic bound sources plus
native-only and unsupported cases; do not infer other provider support from a
shared adapter. Orders 05 and 06 extend the
public Host ownership contract with negotiated capabilities.

| Provider | Bounded collection | Step evidence |
|---|---|---|
| Codex, Claude, OpenCode, Copilot, Cursor, Antigravity, Grok | Session-scoped | Message time where the source records it |
| Vibe | Session store | None today; Unattributed |
| Other clients | Explicit import only | Message time after import, else Unattributed |

Fixtures must prove each listed provider before it is described as supported.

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


## Tests

- AC .1: extend workflow-usage-panel.spec.ts and mobile-workflow-usage-panel.spec.ts.
- AC .4-.6: TestReadSelectedTaskWorkflowUsagePublishedPlugin and selected metric attribution in workflow_usage_selection_test.go,
  service_usage_test.go and conversation-usage-display.test.tsx.
- AC .3,.5,.6: plugin TestHoverPersistence, existing canonical/collector cases
  and test/bundle.test.mjs, recording the exact sibling revision.
- AC .7: planned TestUsageStepSplit in usage_history_step_split_test.go.
- AC .9: planned plugin TestAgentReportedUsageSkipsReader and Host
  TestNativeUsageCoverageStatus in order 05.
- AC .8: planned TestUsageDeltaGeneration in usage_history_ownership_delta_test.go,
  plus plugin TestBoundedCollection and reader cargo tests with read counters.
- AC .2,.6: runtimeflags/profile tests and TestUsageHistoryStartup, plus plugin
  missing/false/malformed config cases.

## E2E tests

Extend existing chat workflow usage specs in chromium and mobile-chrome. The
final order extends layout/usage-history-startup.spec.ts and its mobile counterpart
with the actual candidate package and independent published readback. Test all
labelled surfaces and failure/recovery states. Keep early storage/opt-out proof
before dependent work. Broad CI may add coverage but replaces none of these
local gates; exact CI selectors must be confirmed at publication time.

## Work orders

- [x] [Task 01-panel: Open Workflow usage from task navigation](task-01-panel.md)
- [ ] [Task 02-selected-usage: Reconcile saved usage in task and workflow views](task-02-selected-usage.md)
- [ ] [Task 03-hover-save: Persist changed Session Cost observations](task-03-hover-save.md)
- [ ] [Task 05-bounded-collection: Collect only changed sessions](task-05-bounded-collection.md)
- [ ] [Task 06-step-attribution: Put saved usage on its workflow step](task-06-step-attribution.md)
- [ ] [Task 04-defaults: Enable defaults and prove the installed flow](task-04-defaults.md)

## Companion packages and evidence

[Workflow step usage](../workflow-step-usage/plan.md),
[refreshed views](../workflow-step-usage-refresh/plan.md),
[startup](../usage-history-startup/plan.md) and
[Session Cost recovery](../session-cost-recovery/plan.md) retain their historical
results. This package explicitly changes native-only display and toolbar-read-only
boundaries. It does not claim their old results validate these changes or close
their unrelated pending work. Reconcile overlapping plugin edits at implementation
start. [Plugin inputs](plugin-inputs.md) identifies the external source boundary.

## Verification results

Design checks passed on 2026-12-29:

- `python3 scripts/plan.py handoff docs/plans/workflow-usage-consistency --phase plan --json`: action=ready.
- `python3 scripts/list-docs.py validate`: passed.
- `python3 scripts/lint-spec-files.test.py`: 36 tests passed.
- `python3 scripts/lint-spec-files.py --all`: passed.
- `git diff --check`: passed.

All referenced existing scenario inputs were checked. The selected-workflow regression is in workflow_usage_selection_test.go. No standalone PR documentation-coverage preflight
was found in scripts; the plan gate validates requirement/design references.
This design proof predates the implementation. After merging main, workflow usage
specs and the installed Session Cost scenario passed on desktop and phone, and the
analytics tests passed on SQLite and PostgreSQL 18. The plugin cost appears on the
workflow step that ran the work.

The Host contract additions are implemented for agent-reported completeness, delta
generations with negotiated compliance, negotiated claim occurrence times, and the
split table for step attribution. Plugin source is updated against SDK v0.12.0.
Storage proof is SQLite only for the package scenarios in this environment;
PostgreSQL cases skip without a disposable `KANDEV_TEST_POSTGRES_DSN`. The
runtime usage-history default was flipped on across production, development,
and E2E by explicit user decision on 2026-12-31 ahead of the installed-release
gate. Focused SQLite and PostgreSQL startup tests prove explicit-false upgrade
stays off and default-on background adoption is idempotent, but the order 04
compatible plugin default and installed desktop/phone, upgrade, recovery, and
opt-out flows remain open until host `0.112.0`, SDK `0.12.0`, and the updated
plugin are released and proven.

## Risks

- Sources without message times stay Unattributed. Verify each provider early.
- Delta publication changes how forked sessions share claims; prove parity with full
  generations before using it.
- Agents without a scoped reader lose background saving until one is added.
- Agent totals can omit usage that only the transcript contains, such as some child
  agents. The user chose agent-reported amounts without a comparison read.
- Correcting the shared selector can change totals already shown in Stats, down where
  usage was double counted. Mention this in the release notes.
- Per-metric selection cannot be replaced with total subtraction or naive addition.
- Existing saved false may represent old defaults; preserve it when provenance is absent.
- Source authorization, concurrent publication, corrections and erasure need early proof.
- Installed-plugin verification requires a compatible separately built artifact and
  disposable PostgreSQL. Missing prerequisites remain blockers, not passing mocks.
- Publication delays must not show false Saved or zero. The runtime default was
  flipped early by explicit user decision, so the operator kill switch,
  explicit-false preservation, and background-adoption proof are required while
  the compatible plugin and installed-release gate remain open.
