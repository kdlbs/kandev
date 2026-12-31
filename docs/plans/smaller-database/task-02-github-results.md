---
id: "02-github-results"
specification_version: 1
title: "Remove old GitHub tool results"
status: in_progress
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-SYSTEM-PAGE-DATABASE-CLEANUP-001
acceptance_criteria:
  - AC-SYSTEM-PAGE-DATABASE-CLEANUP-001.3
  - AC-SYSTEM-PAGE-DATABASE-CLEANUP-001.4
system_design:
  - ../../specs/system-page/system-design/database-cleanup.md
---

# Task 02: Remove old GitHub tool results

## Summary

Let a reviewed cleanup remove structured results of read-only GitHub tools. Older schedules keep the rules that they approved.

## In scope

- A versioned rule set for `ReduceToolPayload` with whole-identifier action matching.
- The narrower accounting guard inside recognized GitHub output only.
- The rule-set version on saved schedules and estimates.

## Out of scope

- Other integrations, Kandev tools and GitHub write tools.
- Changes to age, scope or task eligibility.

## Acceptance

- Recognized results are removed, and near-miss names and write tools stay intact.
- Usage evidence inside a GitHub result blocks its removal.
- Legacy rules and earlier schedules skip GitHub results.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/backendapp/cleanup_candidates.go",
    "apps/backend/internal/system/cleanup/analysis.go",
    "apps/backend/internal/system/cleanup/analysis_fixture_test.go",
    "apps/backend/internal/system/cleanup/analysis_test.go",
    "apps/backend/internal/system/cleanup/github_results_test.go",
    "apps/backend/internal/system/cleanup/runner.go",
    "apps/backend/internal/system/cleanup/runner_remove.go",
    "apps/backend/internal/system/cleanup/runner_test.go",
    "apps/backend/internal/system/cleanup/schedule.go",
    "apps/backend/internal/system/cleanup/schedule_test.go",
    "apps/backend/internal/system/cleanup/scheduled_run.go",
    "apps/backend/internal/system/cleanup/types.go",
    "apps/backend/internal/system/cleanup/usage_fixture_test.go",
    "apps/backend/internal/system/dataretention/scan_messages.go",
    "apps/backend/internal/system/toolretention/analysis_test.go",
    "apps/backend/internal/system/toolretention/scan.go",
    "apps/backend/internal/task/models/accounting_guard.go",
    "apps/backend/internal/task/models/accounting_guard_test.go",
    "apps/backend/internal/task/models/incremental_shell_retention_test.go",
    "apps/backend/internal/task/models/tool_payload_retention.go",
    "apps/backend/internal/task/models/tool_payload_retention_test.go",
    "apps/backend/internal/task/repository/sqlite/archived_message_retention_scan_test.go",
    "apps/backend/internal/task/repository/sqlite/cleanup_preview.go",
    "apps/backend/internal/task/repository/sqlite/cleanup_preview_apply.go",
    "apps/backend/internal/task/repository/sqlite/cleanup_preview_eligibility_test.go",
    "apps/backend/internal/task/repository/sqlite/message_file_tools_test.go",
    "apps/backend/internal/task/repository/sqlite/message_payload_replay_postgres_test.go",
    "apps/backend/internal/task/repository/sqlite/tool_payload_retention_scan_test.go",
    "docs/public/operations.md"
  ],
  "scenarios": [
    {
      "id": "github-reads",
      "ac": [
        "AC-SYSTEM-PAGE-DATABASE-CLEANUP-001.3"
      ],
      "owner": "02-github-results",
      "setup": "Store fetch, list, get and search results with created_at fields, plus create, update, prefetch-like, Kandev and unknown names, and one result with token usage.",
      "action": "Analyze and run a 30-day cleanup.",
      "expected": "Only the recognized read results lose their output. The estimate equals the removal, and each row keeps its name, status and title.",
      "check": "TestReduceToolPayloadGitHubReads and TestCleanupRunRemovesGitHubReads",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "schedule-consent",
      "ac": [
        "AC-SYSTEM-PAGE-DATABASE-CLEANUP-001.4"
      ],
      "owner": "02-github-results",
      "setup": "Load a legacy active rule, a saved schedule without a version and an estimate made with the original rules.",
      "action": "Run each schedule, try the estimate, then save the schedule again and run it.",
      "expected": "The first runs keep GitHub results. The estimate is stale. The saved schedule removes the results.",
      "check": "TestScheduleKeepsApprovedRemovalRules",
      "surfaces": []
    }
  ]
}
```

## Verification

The most likely failure is a rule that is too wide and removes a write result or usage evidence. `github-reads` uses near-miss names for that reason.

```bash
cd apps/backend
go test -trimpath -race ./internal/task/models -count=1
go test -trimpath -race ./internal/system/cleanup ./internal/system/toolretention ./internal/system/dataretention -count=1
```

## Files likely touched

- `apps/backend/internal/backendapp/cleanup_candidates.go`
- `apps/backend/internal/system/cleanup/analysis.go`
- `apps/backend/internal/system/cleanup/analysis_fixture_test.go`
- `apps/backend/internal/system/cleanup/analysis_test.go`
- `apps/backend/internal/system/cleanup/github_results_test.go`
- `apps/backend/internal/system/cleanup/runner.go`
- `apps/backend/internal/system/cleanup/runner_remove.go`
- `apps/backend/internal/system/cleanup/runner_test.go`
- `apps/backend/internal/system/cleanup/schedule.go`
- `apps/backend/internal/system/cleanup/schedule_test.go`
- `apps/backend/internal/system/cleanup/scheduled_run.go`
- `apps/backend/internal/system/cleanup/types.go`
- `apps/backend/internal/system/cleanup/usage_fixture_test.go`
- `apps/backend/internal/system/dataretention/scan_messages.go`
- `apps/backend/internal/system/toolretention/analysis_test.go`
- `apps/backend/internal/system/toolretention/scan.go`
- `apps/backend/internal/task/models/accounting_guard.go`
- `apps/backend/internal/task/models/accounting_guard_test.go`
- `apps/backend/internal/task/models/incremental_shell_retention_test.go`
- `apps/backend/internal/task/models/tool_payload_retention.go`
- `apps/backend/internal/task/models/tool_payload_retention_test.go`
- `apps/backend/internal/task/repository/sqlite/archived_message_retention_scan_test.go`
- `apps/backend/internal/task/repository/sqlite/cleanup_preview.go`
- `apps/backend/internal/task/repository/sqlite/cleanup_preview_apply.go`
- `apps/backend/internal/task/repository/sqlite/cleanup_preview_eligibility_test.go`
- `apps/backend/internal/task/repository/sqlite/message_file_tools_test.go`
- `apps/backend/internal/task/repository/sqlite/message_payload_replay_postgres_test.go`
- `apps/backend/internal/task/repository/sqlite/tool_payload_retention_scan_test.go`
- `docs/public/operations.md`

## Dependencies

None.

## Risks

- Removal is permanent. Content that GitHub no longer holds is lost.
- Another MCP server could use the same name prefix. The full prefix limits this.

## Parallelism

`sequential`

## Inputs

- The linked requirements and the matching design sections.
- The existing tests beside the listed files.

## Results

Implemented as designed. Usage evidence inside JSON text, including MCP text
envelopes, also blocks removal. The selection digest covers the rule-set version.

- `go test -trimpath -race ./internal/task/models -count=1`: pass.
- `go test -trimpath -race ./internal/system/cleanup ./internal/system/toolretention ./internal/system/dataretention -count=1`: pass.
