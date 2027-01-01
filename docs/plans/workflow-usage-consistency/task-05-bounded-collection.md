---
id: "05-bounded-collection"
specification_version: 1
title: "Collect only changed sessions"
status: in_progress
wave: 2
depends_on: ["03-hover-save"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-COSTS-USAGE-CONSISTENCY-001
acceptance_criteria:
  - AC-COSTS-USAGE-CONSISTENCY-001.3
  - AC-COSTS-USAGE-CONSISTENCY-001.6
  - AC-COSTS-USAGE-CONSISTENCY-001.8
  - AC-COSTS-USAGE-CONSISTENCY-001.9
system_design:
  - ../../specs/costs/system-design/workflow-usage-consistency.md
---

# Task 05-bounded-collection: Collect only changed sessions

## Summary

Stop scheduled and hover collection from inventorying whole agent histories. Emit ownership claims from session-scoped readers, preserve all other sources without opening them, and publish a negotiated delta generation for changed sources only. Limit background rereads of one large active transcript. Skip transcript reads entirely when the agent reported tokens and cost for every finished turn, and show those amounts instead.

## In scope

The summary and scenarios below, with focused tests.

## Out of scope

Historical import behavior, native ledger repair, new provider parsers and live user installations.

## Acceptance

- All owned scenarios pass on SQLite and disposable PostgreSQL where storage changes.
- Totals, deduplication, authorization and erasure match existing full generations.
- Older Host and plugin combinations fail safely without losing saved usage.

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
    "apps/backend/internal/plugins/host_usage_ownership.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_manifest.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_seal.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_delta_test.go",
    "docs/plans/workflow-usage-consistency/plugin-inputs.md"
  ],
  "scenarios": [
    {
      "id": "agent-reported",
      "ac": [
        "AC-COSTS-USAGE-CONSISTENCY-001.9"
      ],
      "owner": "05-bounded-collection",
      "setup": "Sessions with full agent-reported tokens and cost, tokens only, zero tokens and cost, positive tokens with zero cost, one missing turn, a counter gap, and a first active turn; history on and off; process launch counter",
      "action": "Hover, refresh, run scheduled and final collection, start and finish another turn, then lose evidence on a later turn; repeat with an older Host",
      "expected": "Fully reported sessions show agent amounts with zero reader or Tokscale launches; the amount updates at turn end; every other session keeps transcript collection",
      "check": "Plugin TestAgentReportedUsageSkipsReader, Host TestNativeUsageCoverageStatus and bundle.test.mjs",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "bounded-read",
      "ac": [
        "AC-COSTS-USAGE-CONSISTENCY-001.3",
        "AC-COSTS-USAGE-CONSISTENCY-001.6",
        "AC-COSTS-USAGE-CONSISTENCY-001.8"
      ],
      "owner": "05-bounded-collection",
      "setup": "Stores for each scoped provider with one target session and many unrelated large sessions; one client without a scoped reader; read and open counters",
      "action": "Hover, run scheduled passes unchanged, append to the target, grow unrelated history tenfold, use a slow large transcript, finish the session",
      "expected": "Only target content is read; unchanged passes parse and publish nothing; content bytes read do not grow with unrelated history; OpenCode uses its session index; unsupported client is not scanned; background rereads respect the 5 percent limit; final read runs",
      "check": "Plugin TestBoundedCollection and reader cargo tests with counters, not wall-clock assertions",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "delta-publication",
      "ac": [
        "AC-COSTS-USAGE-CONSISTENCY-001.3",
        "AC-COSTS-USAGE-CONSISTENCY-001.8"
      ],
      "owner": "05-bounded-collection",
      "setup": "Workspace with many retained sources, forked sessions sharing claims, one changed source and one new source; SQLite and PostgreSQL",
      "action": "Publish by delta and by full generation, race revisions, erase and transfer a source, retry after restart, use an older Host",
      "expected": "Delta and full results are identical; only affected aggregates change; processed claim count follows changed sources; conflicts fail closed; older Host receives no unknown fields",
      "check": "TestUsageDeltaGeneration on both database engines",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    }
  ]
}
```

## Verification

Run from core root. Use synthetic data, private provider homes and disposable
PostgreSQL, never a production DSN. Repeat storage cases with
KANDEV_TEST_POSTGRES_DSN set; a skipped PostgreSQL case is not passing proof.
Named tests that do not exist yet are planned. Record sibling plugin revision,
dirty diff and source hashes. Apply the TDD test-value gate.

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/analytics/repository/sqlite ./internal/plugins -run 'Test.*(UsageDeltaGeneration|UsageOwnership|NativeUsageCoverageStatus)')
(cd pluginsdk && go test ./... -run 'Test.*UsageOwnership')
(cd ../kdlbs-kandev-plugin-session-cost-main && go test ./server/... -run 'Test.*(BoundedCollection|AgentReportedUsage|Ownership|Collector|LiveUsage)')
(cd ../kdlbs-kandev-plugin-session-cost-main && node --test test/bundle.test.mjs)
(cd ../kdlbs-kandev-plugin-session-cost-main/reader-rs && cargo test --locked)
git diff --check
```

## Files likely touched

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
- `apps/backend/internal/plugins/host_usage_ownership.go`
- `apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_manifest.go`
- `apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_seal.go`
- `apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_delta_test.go`
- `docs/plans/workflow-usage-consistency/plugin-inputs.md`

Plugin-owned paths and revision requirements: [plugin inputs](plugin-inputs.md).

## Dependencies

03-hover-save

## Risks

Source ranks currently require the full inventory. A delta must keep fork winners
identical to a full generation. If parity cannot be proved, stop and revise the design.

## Parallelism

sequential

## Inputs

[Requirements](../../specs/costs/requirements/workflow-usage-consistency.md),
[design](../../specs/costs/system-design/workflow-usage-consistency.md) and existing
ownership tests. No subagents authorized.

## Resume

```json
{
  "progress": "Scheduled and hover passes read only admitted sessions through scoped readers and preserve every other saved source.",
  "files": "Plugin server/source_reader.go, server/usage_ownership.go and reader-rs/src/{history,main,scoped,vibe}.rs.",
  "evidence": "All plugin Go tests in four shards and 74 reader tests passed.",
  "remaining": "Agent-reported skip, delta publication, the reread limit and read counters for each scoped provider.",
  "next": "Add the Host contract fields in core and release the SDK."
}
```

## Results

Stage one is implemented in the plugin. `TestAssignSourceOwnershipRanksWithHiddenSources`,
`TestPreserveUnadmittedOwnershipSourcesKeepsAliasesOfAdmittedTranscript`,
`TestOwnershipWriteReadsActiveTargetAcrossPagesAndPreservesClosedPriorSources` and the
reader test `bounded_inventory_matches_the_client_scan_without_other_sessions` pass.
Clients without a scoped reader still use the whole-client scan.

Job 2B source update: host and SDK contract additions implement the
agent-reported skip, delta generations (carried-forward manifests with unchanged
outputs preserved), negotiated occurrence times, and the 20x reread wait.
`TestNativeUsageCoverageStatus`, `TestUsageDeltaGeneration`,
`TestAgentReportedUsageSkipsReader`,
`TestAgentReportedUsageSkipsBackgroundAndFinalCollection`,
`TestBoundedCollectionUsesDeltaOnlyWhenHostAdvertisesIt` and the Rust reader
tests pass on SQLite/local toolchains. Unscoped clients skip whole-client scans on
scheduled/hover passes; explicit import and rebuild retain full scans. The 5
percent limit and delta parity still need PostgreSQL repeats and an installed
released-plugin package run; no scenario is claimed complete until those run.

Job 2B verification: plugin Go server tests, 115 bundle tests, Rust reader 77
tests, SDK tests and core focused SQLite tests passed with a local SDK
replacement. SDK v0.12.0 publication, PostgreSQL repeats, and the installed
package proof remain blocked; defaults were not changed.
