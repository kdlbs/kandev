---
id: "01-reconcile-displayed-check-status"
title: "Reconcile displayed check status"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-INTEGRATIONS-GITHUB-PR-CHECK-RESULTS-002
acceptance_criteria:
  - AC-INTEGRATIONS-GITHUB-PR-CHECK-RESULTS-002.3
  - AC-INTEGRATIONS-GITHUB-PR-CHECK-RESULTS-002.4
  - AC-INTEGRATIONS-GITHUB-PR-CHECK-RESULTS-002.6
  - AC-INTEGRATIONS-GITHUB-PR-CHECK-RESULTS-002.7
  - AC-INTEGRATIONS-GITHUB-PR-CHECK-RESULTS-002.8
system_design:
  - ../../specs/integrations/system-design/github-pr-check-results.md
---

# Reconcile displayed check status

## Summary

Store one display state for the PR head from the evidence each refresh supplies.
Use it in the compact projection and the hydrated PR surfaces.

## In scope

- Add the GitHub.com counter fields to the existing watch queries.
- Derive and reconcile the bounded display state at the task PR write boundary.
- Use the state in the full and compact projections. Keep readiness on the
  existing provider fields.
- Reuse the mock GitHub fixture for rendered desktop and phone coverage.

## Out of scope

- Workflow attention classification and repository policy.
- A new provider request, stored column, or PR control.

## Acceptance

- `TestTaskPRDisplayChecksAcrossRefresh` exposes the red state before the fix.
  With the fix, batch, feedback, and another batch show pending for one head.
- Tests cover an actual failure, incomplete counters, a newer provider sample,
  and a head change. A legacy row still reads and refreshes.
- The compact sidebar and focused composer agree before and after the
  disclosure on desktop and phone. Readiness tests cover a passing display
  state with a failing provider state.

## ASCII UI preview

See [UI-01 and UI-02](plan.md#ascii-ui-preview) for the full fixture.
This order covers `AC-INTEGRATIONS-GITHUB-PR-CHECK-RESULTS-002.7` and `002.8`.

```text
UI-01  Sidebar [amber CI]  Composer [amber CI] -> hover -> In progress 1
UI-02                      Composer [amber CI] -> tap   -> In progress 1
```

## Verification

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/github ./internal/task/statussummary ./internal/orchestrator -run '^(TestBatchedPRDisplayCheckObservation|TestTaskPRDisplayChecksAcrossRefresh|TestPullRequestDisplayChecksProjection|TestCIAutomationReadyToMerge)$')
pnpm --dir apps --filter @kandev/web exec vitest run components/github/pr-task-icon.test.ts components/github/pr-status-chip.ci-state.test.tsx components/github/pr-task-icon.ci-bubble.test.tsx
pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/pr/pr-ci-bubble.spec.ts -- --grep 'PR check indicator stays stable' --retries=0
pnpm --dir apps/web e2e:run --host --shards 1 --project mobile-chrome tests/pr/mobile-pr-ci-bubble.spec.ts -- --grep 'PR check indicator stays stable' --retries=0
```

## Files likely touched

- `apps/backend/internal/github/graphql.go`, `graphql_enterprise.go`, and `models.go`
- `apps/backend/internal/github/check_summary.go`, `service_pr_watch.go`, and `store.go`
- `apps/backend/internal/github/client_helpers.go` and `service_pr_feedback_sync.go`
- `apps/backend/internal/backendapp/status_summary_adapter.go`
- `apps/backend/internal/task/statussummary/projector_events.go` and `projector_pr.go`
- `apps/web/lib/types/github-checks.ts` and `apps/web/components/github/pr-ci-state.ts`
- `apps/web/components/github/pr-task-icon.tsx`, `pr-status-chip.tsx`,
  `pr-task-status-summary.tsx`, and `pr-ci-popover.tsx`
- `apps/web/e2e/tests/pr/pr-ci-bubble.spec.ts` and `mobile-pr-ci-bubble.spec.ts`

## Dependencies

None.

## Risks

Cover both the live event and the stored summary rebuild. A consumer that reads
the raw rollup for its color can revive the disagreement.

## Parallelism

`sequential`

## Inputs

- [Check results requirements](../../specs/integrations/requirements/github-pr-check-results.md)
- [Display reconciliation](../../specs/integrations/system-design/github-pr-check-results.md#display-reconciliation)
- Existing GraphQL conversion and feedback sync test fixtures.

## Results

Implemented on 2026-12-05.

- GitHub.com batched queries read the last commit OID and
  `statusCheckRollup.contexts(first: 0)` counters. The counter-derived display
  state replaces a failing aggregate only when both count sets are complete;
  incomplete counters keep the rollup fallback. Enterprise keeps the
  rollup-only selection.
- `PRStatus.CheckDisplay` carries the effective display state.
  `TaskPR.check_summary.display` persists it with the summary head and provider
  observation time. Batched display evidence is stamped with the provider read
  start time, selected-count updates compare display samples independently, and
  older detailed or batch responses cannot replace newer evidence for one head.
- The compact status-summary adapter, live and rebuilt projectors, and the
  hydrated web surfaces use the display state for CI classification. Merge
  readiness and automation continue to consume provider `checks_state`, so a
  display-only success cannot make a compact row ready while the rollup fails.
- The disclosure and accessible labels stop inventing job counts from a display
  state; they use the unnumbered status label until selected check rows load.
- `TestBatchedPRDisplayCheckObservation`, `TestTaskPRDisplayChecksAcrossRefresh`,
  `TestTaskPRDisplayChecksLegacyRefresh`, `TestDisplayCheckStateFromRollupCounts`,
  `TestPullRequestDisplayChecksProjection`,
  `TestGitHubTaskStatusSummaryPRReaderIncludesCheckDisplay`,
  `TestTaskPRDisplayChecksOlderFeedbackCannotReplaceBatch`,
  `TestTaskPRDisplayChecksDelayedBatchCannotReplaceFeedback`, and the extended
  readiness tests cover actual failure, incomplete counters, newer and older
  samples, a head change, legacy storage, compact/event parity, and merge
  gating through the real batch and feedback writers.
- The desktop and phone `PR check indicator stays stable across same-head
  refreshes` scenarios passed, including amber before disclosure and after a
  causally confirmed later batch.
- Verification passed:
  `(cd apps/backend && go test -trimpath -tags fts5 ./internal/github ./internal/task/statussummary ./internal/orchestrator -run '^(TestBatchedPRDisplayCheckObservation|TestTaskPRDisplayChecksAcrossRefresh|TestPullRequestDisplayChecksProjection|TestCIAutomationReadyToMerge)$')`;
  `(cd apps && pnpm --filter @kandev/web exec vitest run components/github/pr-task-icon.test.ts components/github/pr-status-chip.ci-state.test.tsx components/github/pr-task-icon.ci-bubble.test.tsx)`;
  desktop and phone Playwright same-head refresh scenarios with capture enabled.
