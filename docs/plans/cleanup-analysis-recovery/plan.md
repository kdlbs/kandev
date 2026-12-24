---
created: 2026-12-23
status: implemented
requirements:
  - REQ-SYSTEM-PAGE-DATABASE-CLEANUP-001
  - REQ-SYSTEM-PAGE-DATABASE-CLEANUP-002
system_design:
  - ../../specs/system-page/system-design/database-cleanup.md
legacy_specs: []
---

# Implementation Plan: Recover slow cleanup analysis

## Overview

Keep the same preview when a slow SQLite batch cannot advance. Prove a recovered run preserves native and Session Cost history. System page owns preview progress and approval. Costs owns retained measurements.

## Scope

### In scope

Recover transient slow reads, bound repeated failures, improve failure diagnostics and verify imported history against the unified cleanup path.

### Out of scope

No live cleanup, plugin changes, backfill, statistics UI, new settings, rendered changes or expansion of eligibility. Publication is deferred to the assigned PR step.

## Technical approach

The December 23 preview stopped in tool_payloads after 204,152 candidates. The next 100 rows read successfully afterward. SQLite can spend its 250 ms budget loading metadata before processing the first row. The coordinator treats any unchanged nonterminal cursor as a stall. The exact duration of the original read was not logged.

Follow [Slow preview reads](../../specs/system-page/system-design/database-cleanup.md#slow-preview-reads) and [cleanup requirements](../../specs/system-page/requirements/database-cleanup.md). Add bounded recovery around PreviewPage in internal/system/cleanup/analysis.go. Reuse PageLimits and the existing operation. No schema, API or scheduler changes. Only the unified SQLite scanner supplies this deadline signal. Other engines remain unsupported. Keep approval separate from analysis under [the cleanup decision](../../decisions/2026-12-17-database-cleanup.md).

## Tests

In analysis_test.go, TestAnalysisSlowPage covers AC-SYSTEM-PAGE-DATABASE-CLEANUP-002.3 and TestIncompletePreview covers AC-SYSTEM-PAGE-DATABASE-CLEANUP-002.2. In usage_test.go extend TestAccountingParity for AC-SYSTEM-PAGE-DATABASE-CLEANUP-001.1 through a recovered one-time run.

## E2E tests

The failure occurs between preview reads. Inject it deterministically at the Go service boundary. Existing browser controls and layouts are unchanged. No browser timing dependency.

## Work orders

- [x] [Task 01: Recover timed-out preview reads](task-01-recover-preview.md)

## Verification results

- Focused cleanup service tests passed:
  - `(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run '^(TestAnalysisSlowPage|TestIncompletePreview|TestAccountingParity|TestProtectedCandidates)$' ./internal/system/cleanup)` — `ok`, 6.034s.
  - `(cd apps/backend && go test -race -trimpath -tags fts5 -count=1 -run '^(TestAnalysisSlowPage|TestIncompletePreview|TestAccountingParity|TestProtectedCandidates)$' ./internal/system/cleanup)` — `ok`, 7.954s. The passing race run used task-owned temporary storage after the default `/tmp` filesystem filled before a prior run could start.
- Plan and documentation gates passed:
  - `python3 scripts/plan.py validate docs/plans/cleanup-analysis-recovery` — validated 1 work order.
  - `python3 scripts/list-docs.py validate` — validated 519 decisions and 2420 specifications.
  - `python3 scripts/lint-spec-files.py --all` — all specification files passed.
- Formatting and diff gates passed:
  - `python3 scripts/verification_format.py apps/backend/internal/system/cleanup/analysis.go apps/backend/internal/system/cleanup/analysis_test.go apps/backend/internal/system/cleanup/analysis_slow_test.go apps/backend/internal/system/cleanup/constants.go apps/backend/internal/system/cleanup/usage_fixture_test.go apps/backend/internal/system/cleanup/usage_test.go` — checked 6 hook-selected files.
  - `git diff --check` — passed.
- On the synthetic merge of current `main` (`4852921e10c86d637aa5f5b95e2ffef219358d24`) with the correction candidate, the focused cleanup normal and race commands above passed again (5.993s and 8.198s).
  `bash scripts/lint-go-changed apps/backend/internal/system/cleanup/analysis.go apps/backend/internal/system/cleanup/analysis_slow_test.go` passed with 0 issues.
- `python3 scripts/plan.py handoff docs/plans/cleanup-analysis-recovery --phase implement --base origin/main --check-format --summary` — `action=complete`, no carried obligations.

## Risks

A retry could duplicate totals, change the preview boundary or authorize an incomplete result. A permanently slow first row may still fail safely. Missing historical transcripts cannot be reconstructed by cleanup.
