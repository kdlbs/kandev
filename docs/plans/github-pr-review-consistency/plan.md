---
created: 2026-12-21
status: draft
requirements:
  - REQ-INTEGRATIONS-GITHUB-PR-REVIEW-CONSISTENCY-001
system_design:
  - ../../specs/integrations/system-design/github-pr-review-consistency.md
legacy_specs: []
---

# Implementation Plan: Stable sidebar PR review status

## Overview

For #6046 the backend repeatedly changed review state and pending count.
The logs omit values. The observed two requests could be real or inferred.
Reproduce both cases before changing behavior. First establish consistent
stored facts, then prove they survive summary delivery and task entry.

## Scope

### In scope

Align GitHub readers, preserve partial observations, test deferred recovery
and verify inactive desktop and phone rows against detail and reload.

### Out of scope

No new color, polling interval, request budget or repository discovery work.
The discovery 502 was on a different route. Publication is deferred to the assigned PR step.

## Technical approach

Follow the [design](../../specs/integrations/system-design/github-pr-review-consistency.md).
Reuse the existing review reducer and optional count. Trace the first mismatch
through persisted row, summary aggregate and rendered icon. Correct a delivery
defect only if the regression reproduces there. Avoid a client refresh on selection
as a workaround. Keep the existing monitoring continuation and event contracts.

| GitHub reader | Evidence | Missing data | Proof |
| --- | --- | --- | --- |
| Batched GraphQL | Request total and review nodes | Preserve unobserved values | Adapter replay |
| PAT REST | Requested users and teams plus reviews | Partial list is unknown | Feedback replay |
| gh CLI | Review requests and review history | Absent field is unknown | Adapter replay |

## ASCII UI preview

Existing views for AC-INTEGRATIONS-GITHUB-PR-REVIEW-CONSISTENCY-001.3. No layout or copy changes.

```text
Desktop sidebar                 Phone Tasks picker
Other task (selected)           Other task (selected)
Target [PR blue]                Target [PR blue]

Desktop popover                 Phone PR drawer
Awaiting review · 2 requested   Awaiting review · 2 requested
```

With only comments and a branch protection block, the same icon is gray.
Check the requested count independently from unresolved threads.

## Tests

- AC-INTEGRATIONS-GITHUB-PR-REVIEW-CONSISTENCY-001.1 and AC-INTEGRATIONS-GITHUB-PR-REVIEW-CONSISTENCY-001.2 use `internal/github/service_pr_status_test.go`
  (`TestPRReviewConsistency`) and `internal/orchestrator/event_handlers_github_ci_automation_test.go`
  (`TestCIAutomationReadyToMerge`). Replay both orders, missing fields and cleared requests.
- AC-INTEGRATIONS-GITHUB-PR-REVIEW-CONSISTENCY-001.2 and AC-INTEGRATIONS-GITHUB-PR-REVIEW-CONSISTENCY-001.3 extend `internal/github/pr_sidebar_status_delivery_test.go`
  (`TestPRSidebarDelivery_InactiveTaskReceivesSummary`) with deferred review-only delivery.
- AC-INTEGRATIONS-GITHUB-PR-REVIEW-CONSISTENCY-001.3 also exercises compact summary precedence in `internal/task/statussummary/projector_pr_precedence_test.go`: unresolved comments remain separate from requested reviews and branch protection.

## E2E tests

AC-INTEGRATIONS-GITHUB-PR-REVIEW-CONSISTENCY-001.3 uses the existing desktop and mobile background-refresh specs
in `apps/web/e2e/tests/pr`. Inspect the icon before any detail fetch, after entry
and after reload. Exact project commands are in Task 02.

## Work orders

- [x] [Task 01: Unify review evidence across GitHub readers](task-01-review-evidence.md)
- [x] [Task 02: Verify inactive rows and recovery through task entry](task-02-sidebar-delivery.md)

## Verification results

- `review-resume`: passed reader-order, missing-versus-zero, deferred continuation, review-only delivery and automation safeguard regressions.
- `inactive-review`: passed 2 Chromium tests and 2 mobile-Chromium tests; both rows remained blue before entry and after reload, showed two requests, and turned gray after explicit removal while the comment stayed visible.
- Compact summary precedence tests passed; the projector no longer classifies unresolved comment threads as a PR failure.
- Changed-Go lint, full web lint, typecheck, E2E sleep lint, repository formatting and `git diff --check` passed.
- Desktop and phone captures were inspected for row color, request count, comment visibility and clipping. Hosted CI must be refreshed for the corrected PR head.
- The latest late-history decision regression passes: complete review history now combines with the newest accepted request count, while request-only updates preserve submitted decisions. The exact isolated reviewer probes, focused backend and CI-automation suite, compact summary regressions, changed-Go lint, and formatting checks pass.
- Fresh desktop and phone background-refresh journeys each passed 2 tests, and current captures were inspected. The first combined desktop attempt hit a workspace-not-found fixture response; its isolated approval spec passed on a fresh worker. The corrected candidate remains local and unpushed, so exact-head reviewer approval and hosted CI are pending.
- The latest head-transition and stale-write fixes pass focused permanent regressions after helper extraction. Changed-file Go lint, formatting, plan validation and `git diff --check` pass.
- To avoid the shared local orchestrator compile queue, full backend/race coverage and exact-head frontend/browser/container coverage are assigned to `Backend Tests`, `Frontend Tests` and `E2E Tests` in PR CI. The retained desktop (3), phone (2), user-namespace (1) and compact-projector proof was run on code commit `4d3ba907b123ba345383b99e788fddc713424102`; this correction has no UI, E2E fixture or projector input changes. Exact-head hosted proof remains pending scoped reviewer renewal.

## Risks

A false zero can remove a merge blocker. A test that opens the task before
asserting color can hide the original defect. Keep provider fixtures fixed
while changing only the reader, then change the underlying request count.
