---
id: "01-unified-multi-pr-projection-and-selector"
specification_version: 1
title: "Unify multi-PR projection and winning-PR selector"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-001
acceptance_criteria:
  - AC-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-001.1
  - AC-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-001.2
  - AC-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-001.3
system_design:
  - ../../specs/integrations/system-design/github-multi-pr-status-presentation.md
---

# Task 01: Unify multi-PR projection and winning-PR selector

## Summary

Implement the open non-draft > open draft > terminal pool precedence and single
unified winning-PR attention ranking in both the Go task-status projector and
the shared frontend PR status selectors so collapsed task, topbar, composer,
and subtask glyphs stay coherent between compact and hydrated states.

## In scope

- Update `apps/backend/internal/task/statussummary/projector_pr.go` so
  `derivePullRequestSummary` partitions PRs into active non-draft, draft, and
  terminal pools, selects one winning PR by the unified attention rank and
  deterministic tie-breaker, and populates collapsed glyph fields
  (`AggregateState`, `HasMergeConflicts`, `CIState`, `CornerHasProgress`,
  `CornerHasFailure`) from that single winner while preserving `Count`,
  `OpenCount`, and open-PR automation flags.
- Add `selectWinningTaskPR` in frontend GitHub status helpers and route
  `aggregatePRStatusColor`, `pickDefaultPR`, `PRTaskIcon`, `PRTopbarButton`,
  `PRStatusChip`, and `SubtaskCIGlyph` through it so collapsed color and corner
  marks come from the same winner.
- Preserve per-PR rows in hover tooltips/drawers and complete accessible labels
  describing non-winning or draft siblings' independent conditions.
- Add and update Go and Vitest unit/component tests proving parity between Go
  projection and TypeScript full-PR selection.
- Persist the PR projection version in the canonical summary payload, read live
  review decisions from the `TaskPR` JSON field, and apply explicit review
  decisions when the configured review count is zero or incomplete.

## Out of scope

- Popover tab rendering (`PRTab`), tab wrapping, repo truncation, and moving
  the unlink button to `PRCIPopoverHeader` (owned by Task 02).
- Playwright E2E suite updates (owned by Task 03).

## Acceptance

1. A task with a conflicted open draft PR and a non-draft open PR with running
   CI projects and renders the non-draft PR's yellow color and amber progress
   ring (without the draft's red conflict triangle) in both compact and
   hydrated views, while keeping the draft's conflict visible in full tooltip
   summaries and accessible text (`AC-001.1`, `AC-001.3`).
2. When multiple open non-draft PRs have different states (conflict, failing+running
   CI, idle failing CI, workflow approval, running CI, ready), one winning PR
   drives base color, corner symbol, progress ring, failure ring color, and
   `pickDefaultPR` identically in Go and TypeScript (`AC-001.2`, `AC-001.3`).
3. Single-PR tasks (including a single conflicted draft PR) and all-draft /
   all-terminal multi-PR tasks retain their existing conflict, CI, and color
   presentation (`AC-001.1`, `AC-001.2`).

## ASCII UI preview

Relevant excerpts of [UI-01 and UI-02 in plan.md](plan.md#ascii-ui-preview)
(`AC-001.1`–`.3`):

```text
Desktop task row (UI-01):
BEFORE: [PR(yellow) + red ! + 2]
AFTER:  [PR(yellow) + amber ring + 2]
        Active #5953 drives color and corner; draft #3920 remains in tooltip.

Phone composer chip (UI-02):
BEFORE: [checks] [yellow PR + red !] [2]
AFTER:  [checks] [yellow PR + amber ring] [2]
        The selected status is the same before and after the drawer opens.
```

The structural requirements are that one winning PR drives collapsed glyph
color, conflict/CI corner, progress ring, and default tab, while status details
continue to name each linked PR. Exact labels and spacing are illustrative.

## Scenarios

```json
{"version":1,"inputs":[".changelog/pr-5968.json","apps/backend/internal/backendapp/status_summary_adapter.go","apps/backend/internal/backendapp/status_summary_adapter_test.go","apps/backend/internal/github/inbox_evidence.go","apps/backend/internal/github/inbox_evidence_test.go","apps/backend/internal/github/models.go","apps/backend/internal/task/service/service_status_summary_rebuild.go","apps/backend/internal/task/service/service_status_summary_rebuild_test.go","apps/backend/internal/task/statussummary/model.go","apps/backend/internal/task/statussummary/projector.go","apps/backend/internal/task/statussummary/projector_ci_state_test.go","apps/backend/internal/task/statussummary/projector_derive.go","apps/backend/internal/task/statussummary/projector_events.go","apps/backend/internal/task/statussummary/projector_pr.go","apps/backend/internal/task/statussummary/projector_pr_precedence_test.go","apps/backend/internal/task/statussummary/rebuild.go","apps/backend/internal/task/statussummary/rebuild_test.go","docs/specs/integrations/requirements/github-pr-ci-bubble.md","docs/specs/integrations/requirements/github-pr-conflict-indicator.md","apps/web/components/github/pr-status-chip.ci-state.test.tsx","apps/web/components/github/pr-status-chip.test.tsx","apps/web/components/github/pr-status-chip.tsx","apps/web/components/github/pr-task-icon.compact-ci.test.tsx","apps/web/components/github/pr-task-icon.test.ts","apps/web/components/github/pr-task-icon.winner.test.ts","apps/web/components/github/pr-task-icon.tsx","apps/web/components/github/pr-task-pr-compact.ts","apps/web/components/github/pr-task-status.ts","apps/web/components/github/pr-task-workflow-projection.ci-disclosure.test.ts","apps/web/components/github/pr-task-workflow-projection.ts","apps/web/components/github/pr-topbar-button.ci-state.test.tsx","apps/web/components/github/pr-topbar-button.tsx","apps/web/components/task/task-subtask-row.test.tsx","apps/web/components/task/task-subtask-row.tsx","apps/web/lib/task-pr-info.test.ts","apps/web/lib/task-pr-info.ts","apps/web/lib/types/github-task-pr.ts","apps/web/lib/types/github.ts","apps/web/lib/types/task-status-summary.ts","apps/web/components/github/pr-task-icon.negative-projection.test.tsx","apps/backend/internal/task/service/service_status_summary_pr_projection_persistence_test.go","apps/backend/internal/task/statussummary/model_test.go","apps/backend/internal/task/statussummary/projector_review_decision_external_test.go"],"scenarios":[{"id":"draft-plus-active-precedence","ac":["AC-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-001.1","AC-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-001.3"],"owner":"01-unified-multi-pr-projection-and-selector","setup":"Task with open draft PR having has_merge_conflicts=true and open non-draft PR having pending checks","action":"Project TaskStatusSummary in Go and render PRTaskIcon, PRTopbarButton, PRStatusChip, and SubtaskCIGlyph in Vitest","expected":"Collapsed glyph shows non-draft yellow + amber progress ring without conflict triangle; compact summary matches hydrated state; tooltip summary and accessible text retain draft conflict details","check":"go test ./internal/task/statussummary/... and targeted Vitest consumer suites; browser UI review is recorded in Task 03","surfaces":[]},{"id":"mixed-open-single-winner-parity","ac":["AC-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-001.2","AC-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-001.3"],"owner":"01-unified-multi-pr-projection-and-selector","setup":"Multi-PR fixtures combining conflict (idle) + failed_in_progress, approval_required + in_progress, and all-draft conflicted + draft clean","action":"Evaluate Go projector_pr and frontend selectWinningTaskPR/aggregatePRStatusColor/pickDefaultPR","expected":"Go projection and frontend selector pick the identical winning PR and derive both color and corner marks strictly from that winner, including multi-PR aggregate-state color parity","check":"go test ./internal/task/statussummary/... and vitest targeted suites","surfaces":[]}]}
```

## Verification

Highest-risk boundary: drift between Go `derivePullRequestSummary` (compact
rows on reload) and frontend `selectWinningTaskPR` (hydrated rows/topbar).
Verify equivalent multi-PR matrices in both Go and Vitest. Desktop and phone
browser captures and visual review are owned by Task 03, which validates these
same collapsed consumers in the integrated flow. The cases are:
- Conflicted draft + running active PR -> active PR wins color, corner, and
  `pickDefaultPR`, while tooltip/aria retains draft conflict.
- Idle conflict + failing-while-running non-draft PR -> conflict PR wins color
  (red), corner (red triangle, no borrowed spinner), and `pickDefaultPR`.
- Workflow approval + running non-draft PR -> approval PR wins lock badge and
  `pickDefaultPR` regardless of array creation order.
- All-draft multi-PR task -> conflicted draft still shows muted icon + red
  triangle.

```sh
(cd apps/backend && go test -trimpath -count=1 ./internal/task/statussummary/... ./internal/task/service/...)
(cd apps && pnpm --filter @kandev/web exec vitest run components/github/pr-task-icon.test.ts components/github/pr-task-icon.winner.test.ts components/github/pr-task-icon-conflicts.test.ts components/github/pr-ci-state.test.ts components/github/pr-topbar-button.ci-state.test.tsx components/github/pr-status-chip.test.tsx components/github/pr-status-chip.ci-state.test.tsx components/github/pr-task-icon.ci-bubble.test.tsx components/github/pr-task-icon.compact-ci.test.tsx components/task/task-subtask-row.test.tsx)
(cd apps/web && pnpm exec oxlint components/github/pr-task-icon.winner.test.ts)
(cd apps/web && pnpm exec prettier --check components/github/pr-task-icon.winner.test.ts)
```

## Files likely touched

- `apps/backend/internal/task/statussummary/projector_pr.go`
- `apps/backend/internal/task/statussummary/projector_pr_precedence_test.go`
- `apps/backend/internal/task/statussummary/model.go`
- `apps/backend/internal/task/statussummary/model_test.go`
- `apps/backend/internal/task/statussummary/projector_events.go`
- `apps/backend/internal/task/statussummary/projector_review_decision_external_test.go`
- `apps/backend/internal/task/service/service_status_summary_rebuild.go`
- `apps/backend/internal/task/service/service_status_summary_rebuild_test.go`
- `apps/backend/internal/task/service/service_status_summary_pr_projection_persistence_test.go`
- `apps/backend/internal/task/statussummary/projector_pr_observation_test.go`
- `apps/backend/internal/task/statussummary/projector_ci_state_test.go`
- `docs/specs/integrations/requirements/github-pr-ci-bubble.md`
- `docs/specs/integrations/requirements/github-pr-conflict-indicator.md`
- `apps/web/components/github/pr-task-icon.tsx`
- `apps/web/components/github/pr-ci-state.ts`
- `apps/web/components/github/pr-task-pr-compact.ts`
- `apps/web/components/github/pr-topbar-button.tsx`
- `apps/web/components/github/pr-status-chip.tsx`
- `apps/web/components/task/task-subtask-row.tsx`
- `apps/web/components/github/pr-task-icon.test.ts`
- `apps/web/components/github/pr-task-icon-conflicts.test.ts`
- `apps/web/components/github/pr-ci-state.test.ts`
- `apps/web/components/github/pr-topbar-button.ci-state.test.tsx`
- `apps/web/components/github/pr-status-chip.ci-state.test.tsx`

## Dependencies

None.

## Risks

- Watch for circular imports between `pr-task-icon.tsx` and `pr-ci-state.ts`
  when extracting the unified winner selector; keep pure ranking helpers in one
  leaf module if needed.
- Existing `projector_workflow_approval_test.go` or `pr-task-icon.negative-projection.test.tsx`
  cases with mixed draft/active PRs may need expectation updates if they
  previously expected a draft conflict to override an active sibling.

## Parallelism

`sequential`

## Inputs

- [Plan](plan.md)
- [Requirements](../../specs/integrations/requirements/github-multi-pr-status-presentation.md)
- [System design](../../specs/integrations/system-design/github-multi-pr-status-presentation.md)

## Results

Design clarification source: `AC-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-001.3`
requires compact rows to match hydrated rows, while the requirements explicitly
exclude changing single-PR status color rules. This resolves the prior system
-design ambiguity: for multi-PR summaries, `AggregateState` mirrors the winning
PR's hydrated color decision; single-PR summaries keep
`pullRequestAggregateState(winner)`. The internal projector carries the stored
`review_count` and applicable current-head `reviewDecision` evidence to rank
approval shortfalls reliably when GitHub's latest-100 review list is
truncated. Explicit `is_draft` state takes precedence over mergeable-state
inference. Desktop and phone screenshot and visual review evidence is recorded
in Task 03.

The independent review of handoff identity
`9b93187556dc5ac4c33df5edf12bf17e47e5407f900ce2ffe8c087df9d53ce65` found
compact/hydrated status precedence differences at review and check-display
boundaries, missing all-terminal status glyphs, and compact-only conflict or
approval loss before hydration. The multi-PR Go projection now follows the
frontend color branch order and awaiting-review rule while preserving the
single-PR aggregate path; terminal and compact-only indicators use their
available summary pool. These correct AC-001.1 through AC-001.3 without
changing their expected behavior. Red and green test evidence is recorded in
attempt 3 below.

PR #5968 review thread `4961175702` then identified that a newer compact
winner summary must not erase sibling PR workflow rows or accessible status
labels. This correction retains per-PR failure, approval, and conflict
disclosure while applying compact stale-state removal only to the uniquely
identified winner. It implements the existing per-PR disclosure contract in
AC-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-001.3; no acceptance criterion was
replaced. The red/green tests, typecheck, lint, and focused desktop flow are
recorded in attempts 5 and 8 below. Attempt 6 retains the formatting failure,
and attempt 8 includes the commit-hook and typecheck issues resolved before
the final passing verification.

PR #5968 CodeRabbit review then identified that bounded review-list counts and
provider draft inference could still make compact winner selection disagree
with hydrated rows. The projector now uses stored, applicable head-scoped
`reviewDecision` evidence when present, falls back to review counts otherwise,
and respects explicit draft state. The summary version marker triggers a
one-time local rebuild from persisted TaskPR rows, preserving other summary
fields and skipping repair when the reader is unavailable. Regression coverage
verifies approval transitions, legacy-row repair, unknown-reader recovery, and
unchanged single-PR aggregate behavior. These corrections retain
AC-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-001.3 and the single-PR exclusion.


The final compact fallback keeps `data-pr-state` as a lower-case machine token even when the displayed compact status was title-cased. This fixes the machine-readable state boundary exercised by the existing status-badge E2E check and keeps AC-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-001.3 unchanged. The final implementation evidence is recorded in attempt 9 for each scenario.

A delivery commit hook exposed one cognitive-complexity limit, two repeated GitHub review-state literals, and two now-unused single-PR helpers. The repair flow is split into focused helpers, existing package constants are reused, and dead helpers are removed without changing the compact or hydrated status rules. The failed hook output is retained as attempt 10; the changed-package Go lint and regression suites pass in attempt 11.

The independent re-review of handoff identity `750a2051a10bd3adb4f9b28903cce4c640347d943a0bb2f8c9b5ff19be8b971d` found three Go projection defects: the summary JSON omitted `PRProjectionVersion`, live PR events read a field name no publisher emits, and multi-PR helpers ignored authoritative review decisions when configured review counts were zero or incomplete. The fix persists the projection version, reads `review_decision_required` from serialized `github.TaskPR`, and honors explicit review decisions in both Go readiness helpers. SQLite reload tests cover zero and unchanged single-PR rows; an external projector test covers the actual TaskPR wire field; paired Go and TypeScript cases cover the review-decision boundaries. These corrections preserve AC-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-001.3; no acceptance criterion or expected behavior was replaced. The initial test-only import cycle is retained in the red evidence and was resolved by moving the wire-format case to an external test package.

For this renewed review, `origin/main` is `7e9761fcedf91cc8d2e5dfa4e009829efc49150f`, advanced from the approved base `5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713`. The intervening target changes do not touch these projection or selector files, and `git merge-tree --write-tree origin/main HEAD` completed cleanly.

```json
[
  {
    "id": "draft-plus-active-precedence",
    "attempt": 1,
    "observed": "5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713 (working tree before lint correction)",
    "digest": "c1c69555f1c3e36da3cc4ee0f584c46c63c25aa9175b8cdb076813656aefbcb0",
    "verdict": "fail",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/web-oxlint.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/web-oxlint.log": "f46e1ac17af1fd91567d36c86f0fccbbb8745be3269d519a64187bdcc2d2c357"
    },
    "revision": "5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713"
  },
  {
    "id": "draft-plus-active-precedence",
    "attempt": 2,
    "observed": "5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713 with the current uncommitted changes",
    "digest": "5704600fd12de65aa437688a2c352375312953b88a72c62324ab2dfa76119790",
    "verdict": "pass",
    "resolution": "Removed the unnecessary test-fixture spread that oxlint flagged, then reran frontend tests, typecheck, lint, Go projection tests, and diff checks successfully. Desktop and phone browser review is assigned to Task 03.",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/backend-status-summary.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/web-vitest-final.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/web-typecheck-final.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/web-oxlint-final-status.txt",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/diff-check.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/backend-status-summary.log": "187f9b1d0ed862ed12110d7ef03c95cbc0e910685c7d52f208943c9f93060751",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/web-vitest-final.log": "0dd2a31a54e6cf45362073d9b1e14732b9027d253265f818ca35564556671ebd",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/web-typecheck-final.log": "9efac934074e5d015983896ba90fdb0c0beb9e774b390100dd89737faba3dae8",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/web-oxlint-final-status.txt": "3399276442fda89e5da2af7c55e3f2b520f54b04e09ebe880b457a9ebe309393",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/diff-check.log": "cec008285586fdaf0052bfdabe10eff9725146e49a4966b5181a0761e168f66d",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/specs-validate.log": "dd950f6d6eb77939c4dd52f4291bcc738e75e8d147e7689f406bd40055e08e92",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/specs-lint.log": "24ae7e9cee590624a3fb10ce2efa3e6675afbc288672128ed7c19611efecadce"
    },
    "revision": "5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713"
  },
  {
    "id": "mixed-open-single-winner-parity",
    "attempt": 1,
    "observed": "5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713 (working tree before lint correction)",
    "digest": "c1c69555f1c3e36da3cc4ee0f584c46c63c25aa9175b8cdb076813656aefbcb0",
    "verdict": "fail",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/web-oxlint.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/web-oxlint.log": "f46e1ac17af1fd91567d36c86f0fccbbb8745be3269d519a64187bdcc2d2c357"
    },
    "revision": "5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713"
  },
  {
    "id": "mixed-open-single-winner-parity",
    "attempt": 2,
    "observed": "5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713 with the current uncommitted changes",
    "digest": "5704600fd12de65aa437688a2c352375312953b88a72c62324ab2dfa76119790",
    "verdict": "pass",
    "resolution": "Removed the unnecessary test-fixture spread that oxlint flagged, then reran frontend tests, typecheck, lint, Go projection tests, and diff checks successfully. Desktop and phone browser review is assigned to Task 03.",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/backend-status-summary.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/web-vitest-final.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/web-typecheck-final.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/web-oxlint-final-status.txt",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/diff-check.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/backend-status-summary.log": "187f9b1d0ed862ed12110d7ef03c95cbc0e910685c7d52f208943c9f93060751",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/web-vitest-final.log": "0dd2a31a54e6cf45362073d9b1e14732b9027d253265f818ca35564556671ebd",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/web-typecheck-final.log": "9efac934074e5d015983896ba90fdb0c0beb9e774b390100dd89737faba3dae8",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/web-oxlint-final-status.txt": "3399276442fda89e5da2af7c55e3f2b520f54b04e09ebe880b457a9ebe309393",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/diff-check.log": "cec008285586fdaf0052bfdabe10eff9725146e49a4966b5181a0761e168f66d",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/specs-validate.log": "dd950f6d6eb77939c4dd52f4291bcc738e75e8d147e7689f406bd40055e08e92",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/specs-lint.log": "24ae7e9cee590624a3fb10ce2efa3e6675afbc288672128ed7c19611efecadce"
    },
    "revision": "5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713"
  },
  {
    "id": "draft-plus-active-precedence",
    "attempt": 3,
    "revision": "5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713",
    "observed": "5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713 with review-fix changes in the working tree",
    "digest": "8ed7d9023299051eecc307248dcb21861b5703a9b5bdc7417c10ef803629dd7c",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/review-fix-20261217/go-red.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/review-fix-20261217/web-red.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/review-fix-20261217/go-lint.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/review-fix-20261217/go-tests-final2.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/review-fix-20261217/go-lint-pass.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/review-fix-20261217/web-tests-rerun.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/review-fix-20261217/web-typecheck-rerun.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/review-fix-20261217/web-lint.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/review-fix-20261217/web-lint-rerun.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/review-fix-20261217/go-red.log": "5d11fe379853c60545539ba696396259527e6aa55353515463df2d35399d3560",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/review-fix-20261217/web-red.log": "c7deadd65e3f18ad7e07b9c421ec687ae974a2a8476c56f6f1c2b69353fd07fc",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/review-fix-20261217/go-lint.log": "d0d5b7738ee1dcb765da3724926595d1ab548eb2c83a0361f5bc577b123cd17f",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/review-fix-20261217/go-tests-final2.log": "a14602a60e6206399fb19907d354586ed9c37421c782bb50dbaabaefdb4dd5a4",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/review-fix-20261217/go-lint-pass.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/review-fix-20261217/web-tests-rerun.log": "9966e42aa7bd67cd1e5e328ec480f84274bd9519fc3513d666f5e88dbaccd24b",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/review-fix-20261217/web-typecheck-rerun.log": "88a570e9ce27f8caa7847d316e02c9cd62b16731c9ffe05627f6a5311df28b8c",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/review-fix-20261217/web-lint.log": "df304f7ecd94f359be4d119ad2dca53fee5cca0a03d451a45d7394613f945f8b",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/review-fix-20261217/web-lint-rerun.log": "7e92825c3213bf7505cce53f301812acee8d3806fcd7a79081ae8289e58831ae"
    },
    "resolution": "The new Go and TypeScript boundary cases reproduced compact/hydrated divergence before the fix. The final projection preserves legacy single-PR state while matching multi-PR awaiting-review and color precedence; terminal and empty-hydration compact states now retain their glyphs. Cyclop first reported complexity 16 in the multi aggregate, then the extracted queue/draft helper brought it below the limit. The final Go and frontend checks passed after two intermediate scoped lint retries were blocked by another active repository lint."
  },
  {
    "id": "mixed-open-single-winner-parity",
    "attempt": 3,
    "revision": "5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713",
    "observed": "5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713 with review-fix changes in the working tree",
    "digest": "8ed7d9023299051eecc307248dcb21861b5703a9b5bdc7417c10ef803629dd7c",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/review-fix-20261217/go-red.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/review-fix-20261217/web-red.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/review-fix-20261217/go-lint.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/review-fix-20261217/go-tests-final2.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/review-fix-20261217/go-lint-pass.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/review-fix-20261217/web-tests-rerun.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/review-fix-20261217/web-typecheck-rerun.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/review-fix-20261217/web-lint.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/review-fix-20261217/web-lint-rerun.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/review-fix-20261217/go-red.log": "5d11fe379853c60545539ba696396259527e6aa55353515463df2d35399d3560",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/review-fix-20261217/web-red.log": "c7deadd65e3f18ad7e07b9c421ec687ae974a2a8476c56f6f1c2b69353fd07fc",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/review-fix-20261217/go-lint.log": "d0d5b7738ee1dcb765da3724926595d1ab548eb2c83a0361f5bc577b123cd17f",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/review-fix-20261217/go-tests-final2.log": "a14602a60e6206399fb19907d354586ed9c37421c782bb50dbaabaefdb4dd5a4",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/review-fix-20261217/go-lint-pass.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/review-fix-20261217/web-tests-rerun.log": "9966e42aa7bd67cd1e5e328ec480f84274bd9519fc3513d666f5e88dbaccd24b",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/review-fix-20261217/web-typecheck-rerun.log": "88a570e9ce27f8caa7847d316e02c9cd62b16731c9ffe05627f6a5311df28b8c",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/review-fix-20261217/web-lint.log": "df304f7ecd94f359be4d119ad2dca53fee5cca0a03d451a45d7394613f945f8b",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-implementation/review-fix-20261217/web-lint-rerun.log": "7e92825c3213bf7505cce53f301812acee8d3806fcd7a79081ae8289e58831ae"
    },
    "resolution": "The paired Go and TypeScript cases now agree on awaiting-review rank/color, branch-protection ordering, explicit conflict clearing, and ready state with pending display checks. The added all-terminal chip and compact-summary cases pass with the existing winner matrix. Final Go tests, scoped lint, all nine requested Vitest suites, web typecheck, and web lint passed."
  },
  {
    "id": "draft-plus-active-precedence",
    "attempt": 4,
    "revision": "5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713 (working tree with Prettier formatting)",
    "observed": "The approved draft/active winner assertions remained unchanged after Prettier normalized two test expressions; the status-summary Go tests and all nine targeted Vitest suites passed.",
    "digest": "e2658cfab92ab0dd9ab8b59cf9bff8e7d961aa25c7b0b0ad8912e8f2c2ebf0e9",
    "verdict": "pass",
    "resolution": "A normal commit hook formatted the test file. Reran the Go status-summary package and the nine targeted frontend suites against the formatted input; no assertion or behavior changed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/go-statussummary-recheck.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/web-vitest-recheck.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/go-statussummary-recheck.log": "5c35548ebf5ac35dc80840feec316fbc325fa7ddf562e0a1d46083dbb9d6a815",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/web-vitest-recheck.log": "36304e7a44f06b88778ca894c4532bfb771f7a8784aa899e64322013fcef24c0"
    }
  },
  {
    "id": "mixed-open-single-winner-parity",
    "attempt": 4,
    "revision": "5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713 (working tree with Prettier formatting)",
    "observed": "Go multi-PR status tests and all nine frontend winner, glyph, and accessibility suites passed against the formatted input.",
    "digest": "e2658cfab92ab0dd9ab8b59cf9bff8e7d961aa25c7b0b0ad8912e8f2c2ebf0e9",
    "verdict": "pass",
    "resolution": "A normal commit hook formatted the test file. Reran the Go status-summary package and the nine targeted frontend suites against the formatted input; no assertion or behavior changed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/go-statussummary-recheck.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/web-vitest-recheck.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/go-statussummary-recheck.log": "5c35548ebf5ac35dc80840feec316fbc325fa7ddf562e0a1d46083dbb9d6a815",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/web-vitest-recheck.log": "36304e7a44f06b88778ca894c4532bfb771f7a8784aa899e64322013fcef24c0"
    }
  },
  {
    "id": "draft-plus-active-precedence",
    "attempt": 5,
    "revision": "0d6b9f6e5192758e260af331d7052ddbcdca5d4b with local PR review correction",
    "observed": "The P1 review regression now preserves sibling failures, approval rows, conflicts, and accessible labels when the compact summary describes only the winning PR. The corrected compact disclosure removes stale rows only from the identified winner. The 10 targeted Vitest suites passed (196 tests), as did web typecheck, Oxlint on all changed frontend files, and a fresh built desktop winner flow.",
    "digest": "b924e207eacd93971564c0b91f4294067d442a789b51bf2902a94639dc2a314a",
    "verdict": "pass",
    "resolution": "Added failing-before-fix projection and rendered accessibility regressions. Sibling PR conditions remain independently visible while compact stale-state removal applies only to the uniquely identified winner.",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/review-fix-red-attempt.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/vitest-review-fix-final.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/oxlint-review-fix-final.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/typecheck-review-fix-final.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/e2e-desktop-winner-capture.raw.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/review-fix-red-attempt.log": "ae85babfbccdfe4f1e5a90ea1fbe5a7ca4e408fcdd149892b19b3d4556b7166d",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/vitest-review-fix-final.log": "ac80f3197f720b58e20830b85002844da71bb1ca1d4662056ad201c9ba1038da",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/oxlint-review-fix-final.log": "19eaf43821a7660ec323a87c8457bf74823beb296c39f5e01aa8a683aa50f061",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/typecheck-review-fix-final.log": "627c5649fb9eb0fffb47a251c4fe6f0de1a238f286318bac2ecab02774760a18",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/e2e-desktop-winner-capture.raw.log": "7e86cfd7cd1af9f43ad199f30d2ce5116b9ba04fa6726f3c1f85f3b1fceb9033"
    }
  },
  {
    "id": "mixed-open-single-winner-parity",
    "attempt": 5,
    "revision": "0d6b9f6e5192758e260af331d7052ddbcdca5d4b with local PR review correction",
    "observed": "The P1 review regression now preserves sibling failures, approval rows, conflicts, and accessible labels when the compact summary describes only the winning PR. The corrected compact disclosure removes stale rows only from the identified winner. The 10 targeted Vitest suites passed (196 tests), as did web typecheck, Oxlint on all changed frontend files, and a fresh built desktop winner flow.",
    "digest": "b924e207eacd93971564c0b91f4294067d442a789b51bf2902a94639dc2a314a",
    "verdict": "pass",
    "resolution": "The added compact-sibling rows and accessible labels now remain distinct from the collapsed winner state; all relevant projection and consumer regression suites passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/review-fix-red-attempt.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/vitest-review-fix-final.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/oxlint-review-fix-final.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/typecheck-review-fix-final.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/e2e-desktop-winner-capture.raw.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/review-fix-red-attempt.log": "ae85babfbccdfe4f1e5a90ea1fbe5a7ca4e408fcdd149892b19b3d4556b7166d",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/vitest-review-fix-final.log": "ac80f3197f720b58e20830b85002844da71bb1ca1d4662056ad201c9ba1038da",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/oxlint-review-fix-final.log": "19eaf43821a7660ec323a87c8457bf74823beb296c39f5e01aa8a683aa50f061",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/typecheck-review-fix-final.log": "627c5649fb9eb0fffb47a251c4fe6f0de1a238f286318bac2ecab02774760a18",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/e2e-desktop-winner-capture.raw.log": "7e86cfd7cd1af9f43ad199f30d2ce5116b9ba04fa6726f3c1f85f3b1fceb9033"
    }
  },
  {
    "id": "draft-plus-active-precedence",
    "attempt": 6,
    "revision": "0d6b9f6e5192758e260af331d7052ddbcdca5d4b with local PR review correction",
    "observed": "Prettier check reported formatting drift in the new projection regression test; no runtime assertion had failed.",
    "digest": "b924e207eacd93971564c0b91f4294067d442a789b51bf2902a94639dc2a314a",
    "verdict": "fail",
    "resolution": "Ran Prettier on the test file and repeated formatting, lint, typecheck, and all 10 targeted Vitest suites against the formatted source.",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/prettier-review-fix-failed.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/prettier-review-fix-failed.log": "531647603b397da0a7345f4ecac17f164583a418f8d671336fb46aa7f8c6e63f"
    }
  },
  {
    "attempt": 7,
    "revision": "0d6b9f6e5192758e260af331d7052ddbcdca5d4b with formatted PR review correction",
    "observed": "After Prettier normalized the projection regression test, all 10 targeted Vitest suites passed (196 tests), and the web typecheck, formatting, Oxlint, and diff checks passed.",
    "digest": "8d000f248afed3c7dc437189fb4cde09edbc7a11d19618f74f50e7544915d26c",
    "verdict": "pass",
    "resolution": "The formatting-only correction was verified with the same focused suites and static checks; no production behavior changed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/vitest-review-fix-formatted.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/typecheck-review-fix-formatted.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/format-lint-review-fix-final.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/diff-check-review-fix-final.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/vitest-review-fix-formatted.log": "ba04326c0d70503bbf3b02c51246fe8d78531539e99dc9d523fb6c9b089f6219",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/typecheck-review-fix-formatted.log": "627c5649fb9eb0fffb47a251c4fe6f0de1a238f286318bac2ecab02774760a18",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/format-lint-review-fix-final.log": "c56633f3dbc2c907514b3113770242ec7587c8e7f356a51e3693b5b82773e824",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/diff-check-review-fix-final.log": "19eaf43821a7660ec323a87c8457bf74823beb296c39f5e01aa8a683aa50f061"
    },
    "id": "draft-plus-active-precedence"
  },
  {
    "id": "mixed-open-single-winner-parity",
    "attempt": 6,
    "revision": "0d6b9f6e5192758e260af331d7052ddbcdca5d4b with local PR review correction",
    "observed": "Prettier check reported formatting drift in the new projection regression test; no runtime assertion had failed.",
    "digest": "b924e207eacd93971564c0b91f4294067d442a789b51bf2902a94639dc2a314a",
    "verdict": "fail",
    "resolution": "Ran Prettier on the test file and repeated formatting, lint, typecheck, and all 10 targeted Vitest suites against the formatted source.",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/prettier-review-fix-failed.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/prettier-review-fix-failed.log": "531647603b397da0a7345f4ecac17f164583a418f8d671336fb46aa7f8c6e63f"
    }
  },
  {
    "attempt": 7,
    "revision": "0d6b9f6e5192758e260af331d7052ddbcdca5d4b with formatted PR review correction",
    "observed": "After Prettier normalized the projection regression test, all 10 targeted Vitest suites passed (196 tests), and the web typecheck, formatting, Oxlint, and diff checks passed.",
    "digest": "8d000f248afed3c7dc437189fb4cde09edbc7a11d19618f74f50e7544915d26c",
    "verdict": "pass",
    "resolution": "The formatting-only correction was verified with the same focused suites and static checks; no production behavior changed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/vitest-review-fix-formatted.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/typecheck-review-fix-formatted.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/format-lint-review-fix-final.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/diff-check-review-fix-final.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/vitest-review-fix-formatted.log": "ba04326c0d70503bbf3b02c51246fe8d78531539e99dc9d523fb6c9b089f6219",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/typecheck-review-fix-formatted.log": "627c5649fb9eb0fffb47a251c4fe6f0de1a238f286318bac2ecab02774760a18",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/format-lint-review-fix-final.log": "c56633f3dbc2c907514b3113770242ec7587c8e7f356a51e3693b5b82773e824",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/diff-check-review-fix-final.log": "19eaf43821a7660ec323a87c8457bf74823beb296c39f5e01aa8a683aa50f061"
    },
    "id": "mixed-open-single-winner-parity"
  },
  {
    "id": "draft-plus-active-precedence",
    "attempt": 8,
    "revision": "0d6b9f6e5192758e260af331d7052ddbcdca5d4b with final PR review correction",
    "observed": "The final helper extraction preserves compact-winner and sibling disclosures; all 10 targeted Vitest suites passed (196 tests), typecheck and static checks passed, and fresh built desktop and phone browser flows passed.",
    "digest": "49e9e0ad25ecdfb2d10337b930da4046e4f4629795bb45a428352c5593b5672a",
    "verdict": "pass",
    "resolution": "The initial commit-hook lint findings and the widened summary-number type found during helper extraction are preserved in the evidence. Label constants, focused projection helpers, and the precise projected-summary type resolve them; all relevant checks passed afterward.",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/eslint-hook-failed.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/typecheck-review-fix-final2.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/vitest-review-fix-final4.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/typecheck-review-fix-final4.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/static-review-fix-final4.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/e2e-desktop-winner-final4.raw.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/e2e-mobile-short-viewport-final2.raw.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/eslint-hook-failed.log": "a689f9bf9c7c77c1c5e34131bd005ab523d8b38335e8f0424f99225554a4f662",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/typecheck-review-fix-final2.log": "9e0613c2949fd1b09f513feb5c71abc6e3332086db913ab4f9f5afa7c8be3e0a",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/vitest-review-fix-final4.log": "055fd062bc0ef34b17665125943c31e15bc98dd2579882a1473eec0a19f43739",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/typecheck-review-fix-final4.log": "627c5649fb9eb0fffb47a251c4fe6f0de1a238f286318bac2ecab02774760a18",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/static-review-fix-final4.log": "2d75aafeb1c9b2db016029f71ca44122d10202c16551e6d1ad7efc8c6f5389c6",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/e2e-desktop-winner-final4.raw.log": "9d757330e2993b223147258306f5d84447a2889a71e3c5a1b763923535ceed98",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/e2e-mobile-short-viewport-final2.raw.log": "5ce92528422cfe171e9d74f46c69430a06df5d241748446b12737c162efd1274"
    }
  },
  {
    "id": "mixed-open-single-winner-parity",
    "attempt": 8,
    "revision": "0d6b9f6e5192758e260af331d7052ddbcdca5d4b with final PR review correction",
    "observed": "The final helper extraction preserves compact-winner and sibling disclosures; all 10 targeted Vitest suites passed (196 tests), typecheck and static checks passed, and fresh built desktop and phone browser flows passed.",
    "digest": "49e9e0ad25ecdfb2d10337b930da4046e4f4629795bb45a428352c5593b5672a",
    "verdict": "pass",
    "resolution": "The initial commit-hook lint findings and the widened summary-number type found during helper extraction are preserved in the evidence. Label constants, focused projection helpers, and the precise projected-summary type resolve them; all relevant checks passed afterward.",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/eslint-hook-failed.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/typecheck-review-fix-final2.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/vitest-review-fix-final4.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/typecheck-review-fix-final4.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/static-review-fix-final4.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/e2e-desktop-winner-final4.raw.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/e2e-mobile-short-viewport-final2.raw.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/eslint-hook-failed.log": "a689f9bf9c7c77c1c5e34131bd005ab523d8b38335e8f0424f99225554a4f662",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/typecheck-review-fix-final2.log": "9e0613c2949fd1b09f513feb5c71abc6e3332086db913ab4f9f5afa7c8be3e0a",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/vitest-review-fix-final4.log": "055fd062bc0ef34b17665125943c31e15bc98dd2579882a1473eec0a19f43739",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/typecheck-review-fix-final4.log": "627c5649fb9eb0fffb47a251c4fe6f0de1a238f286318bac2ecab02774760a18",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/static-review-fix-final4.log": "2d75aafeb1c9b2db016029f71ca44122d10202c16551e6d1ad7efc8c6f5389c6",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/e2e-desktop-winner-final4.raw.log": "9d757330e2993b223147258306f5d84447a2889a71e3c5a1b763923535ceed98",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery.HAHkFN/e2e-mobile-short-viewport-final2.raw.log": "5ce92528422cfe171e9d74f46c69430a06df5d241748446b12737c162efd1274"
    }
  },
  {
    "id": "draft-plus-active-precedence",
    "attempt": 9,
    "revision": "1c1cd7473be0c7bb38c3b98e6fee8dfebe99d2b9",
    "observed": "Current implementation worktree after compact machine-state normalization; targeted regression suites and backend checks completed.",
    "digest": "97a31df35a174b9771e7bcc7be175c36c7868c6d78731418c93f9a282431d6a3",
    "verdict": "pass",
    "resolution": "The current compact summary and hydrated selector agree across the regression matrix. Backend projector/service tests, targeted frontend tests, Go lint, web typecheck, web lint, and Prettier all passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/backend-tests.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/go-lint-final.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/vitest-final-current.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/web-typecheck-final2.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/web-lint-final2.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/prettier-final.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/backend-tests.log": "5d525687ed5078b5018d9977c7f0d066459e7928f7f002d6f4ef3cdcc288b7e6",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/go-lint-final.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/vitest-final-current.log": "31b0147fa241493d7e942ed7c1bdc048d936eecb8f1023fd77dcdcc2ac27e43b",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/web-typecheck-final2.log": "9efac934074e5d015983896ba90fdb0c0beb9e774b390100dd89737faba3dae8",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/web-lint-final2.log": "9a0144252f3f0e71834262b1e0a7881206e08858f952468a5e94f6e629ea387a",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/prettier-final.log": "17aa973d3f004560237d9a95171210b0671deff23d61628eecf7322ff5938f20"
    }
  },
  {
    "id": "mixed-open-single-winner-parity",
    "attempt": 9,
    "revision": "1c1cd7473be0c7bb38c3b98e6fee8dfebe99d2b9",
    "observed": "Current implementation worktree after compact machine-state normalization; targeted regression suites and backend checks completed.",
    "digest": "97a31df35a174b9771e7bcc7be175c36c7868c6d78731418c93f9a282431d6a3",
    "verdict": "pass",
    "resolution": "The current Go and TypeScript winner and aggregate-state parity cases passed, including the review/check-display boundary cases.",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/backend-tests.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/go-lint-final.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/vitest-final-current.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/web-typecheck-final2.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/web-lint-final2.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/prettier-final.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/backend-tests.log": "5d525687ed5078b5018d9977c7f0d066459e7928f7f002d6f4ef3cdcc288b7e6",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/go-lint-final.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/vitest-final-current.log": "31b0147fa241493d7e942ed7c1bdc048d936eecb8f1023fd77dcdcc2ac27e43b",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/web-typecheck-final2.log": "9efac934074e5d015983896ba90fdb0c0beb9e774b390100dd89737faba3dae8",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/web-lint-final2.log": "9a0144252f3f0e71834262b1e0a7881206e08858f952468a5e94f6e629ea387a",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/prettier-final.log": "17aa973d3f004560237d9a95171210b0671deff23d61628eecf7322ff5938f20"
    }
  },
  {
    "id": "draft-plus-active-precedence",
    "attempt": 10,
    "revision": "1c1cd7473be0c7bb38c3b98e6fee8dfebe99d2b9",
    "observed": "The first delivery commit hook ran changed-package Go lint against the current pre-fix worktree.",
    "digest": "97a31df35a174b9771e7bcc7be175c36c7868c6d78731418c93f9a282431d6a3",
    "verdict": "fail",
    "resolution": "The hook found one cognitive-complexity violation, two repeated review-state literals, and two unused single-PR helpers. Extracted the repair helper, reused the package constants, and removed the dead helpers before retesting.",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/commit-delivery-failed.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/commit-delivery-failed.log": "8dba173e62b2a6d67619796d4f5d91d71d36f2cd6b1eb90cff69cdd3bcb2af1d"
    }
  },
  {
    "id": "draft-plus-active-precedence",
    "attempt": 11,
    "revision": "1c1cd7473be0c7bb38c3b98e6fee8dfebe99d2b9",
    "observed": "Current Go source after the changed-package lint corrections; backend and frontend regression suites completed.",
    "digest": "b2f4511c1cd61990edc12f5a5a377544e3d8d34760169ad89f4a72cfda176c83",
    "verdict": "pass",
    "resolution": "All relevant backend tests passed, including status-summary projection, GitHub evidence, backend adapter, and task-service repair packages. Changed-package Go lint passed with 0 issues; the current frontend targeted suite, typecheck, lint, and formatting checks also passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/backend-tests-after-hooks.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/go-lint-after-hooks.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/vitest-final-current.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/web-typecheck-final2.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/web-lint-final2.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/prettier-final.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/backend-tests-after-hooks.log": "abf694c3603d044c2e649069faaf518711ad8a39f866203f8be2463c10797686",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/go-lint-after-hooks.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/vitest-final-current.log": "31b0147fa241493d7e942ed7c1bdc048d936eecb8f1023fd77dcdcc2ac27e43b",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/web-typecheck-final2.log": "9efac934074e5d015983896ba90fdb0c0beb9e774b390100dd89737faba3dae8",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/web-lint-final2.log": "9a0144252f3f0e71834262b1e0a7881206e08858f952468a5e94f6e629ea387a",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/prettier-final.log": "17aa973d3f004560237d9a95171210b0671deff23d61628eecf7322ff5938f20"
    }
  },
  {
    "id": "mixed-open-single-winner-parity",
    "attempt": 10,
    "revision": "1c1cd7473be0c7bb38c3b98e6fee8dfebe99d2b9",
    "observed": "The first delivery commit hook ran changed-package Go lint against the current pre-fix worktree.",
    "digest": "97a31df35a174b9771e7bcc7be175c36c7868c6d78731418c93f9a282431d6a3",
    "verdict": "fail",
    "resolution": "The hook found one cognitive-complexity violation, two repeated review-state literals, and two unused single-PR helpers. Extracted the repair helper, reused the package constants, and removed the dead helpers before retesting.",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/commit-delivery-failed.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/commit-delivery-failed.log": "8dba173e62b2a6d67619796d4f5d91d71d36f2cd6b1eb90cff69cdd3bcb2af1d"
    }
  },
  {
    "id": "mixed-open-single-winner-parity",
    "attempt": 11,
    "revision": "1c1cd7473be0c7bb38c3b98e6fee8dfebe99d2b9",
    "observed": "Current Go source after the changed-package lint corrections; backend and frontend regression suites completed.",
    "digest": "b2f4511c1cd61990edc12f5a5a377544e3d8d34760169ad89f4a72cfda176c83",
    "verdict": "pass",
    "resolution": "All relevant backend tests passed, including status-summary projection, GitHub evidence, backend adapter, and task-service repair packages. Changed-package Go lint passed with 0 issues; the current frontend targeted suite, typecheck, lint, and formatting checks also passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/backend-tests-after-hooks.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/go-lint-after-hooks.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/vitest-final-current.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/web-typecheck-final2.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/web-lint-final2.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/prettier-final.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/backend-tests-after-hooks.log": "abf694c3603d044c2e649069faaf518711ad8a39f866203f8be2463c10797686",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/go-lint-after-hooks.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/vitest-final-current.log": "31b0147fa241493d7e942ed7c1bdc048d936eecb8f1023fd77dcdcc2ac27e43b",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/web-typecheck-final2.log": "9efac934074e5d015983896ba90fdb0c0beb9e774b390100dd89737faba3dae8",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/web-lint-final2.log": "9a0144252f3f0e71834262b1e0a7881206e08858f952468a5e94f6e629ea387a",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/prettier-final.log": "17aa973d3f004560237d9a95171210b0671deff23d61628eecf7322ff5938f20"
    }
  },
  {
    "id": "draft-plus-active-precedence",
    "attempt": 12,
    "observed": "The re-review regression tests reproduced the persistence, live-event wire-key, and multi-PR readiness mismatches before the fixes.",
    "revision": "78c6cf9c1b0c58f1aa0f5224b59f91308676b947 with regression tests added before the production fixes",
    "digest": "ea91ef828f2a47a852eaffa7a6077ebcc21d4615c9552039e3c034956abd5b22",
    "verdict": "fail",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/review-fix-red/go.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/review-fix-red/statussummary.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/review-fix-red/service.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/review-fix-red/go.log": "d4a0556b0b30dd4d81757ab37859f1352521e3d8ec4b952b79aeb92482c7262d",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/review-fix-red/statussummary.log": "444105796c2ed1df3dbe1b6410c4e7a8d33a1cb2d3b783c224a5ba2798a3fece",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/review-fix-red/service.log": "03d9fa5989b74a2afc09aa58e00b1fc36df615a2fb5f0d6e0b75e9621bc806cc"
    },
    "resolution": "Persisting PRProjectionVersion and reading the serialized TaskPR review_decision_required field fixed the persistence and live-event failures. The initial test-only import cycle is retained in go.log and was resolved by moving the wire-format case to an external test package."
  },
  {
    "id": "draft-plus-active-precedence",
    "attempt": 13,
    "observed": "The committed fix passes the reload, live TaskPR event, Go/TypeScript parity, package test, lint, formatting, and commit-hook checks.",
    "revision": "fb53fae4777961522ef665faee3a5b55060cfa2a",
    "digest": "ea91ef828f2a47a852eaffa7a6077ebcc21d4615c9552039e3c034956abd5b22",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/review-fix-red/backend-tests-after-fix.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/review-fix-red/statussummary-final.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/review-fix-red/service-after-fix.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/review-fix-red/go-lint-final.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/review-fix-red/vitest-targeted-final.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/review-fix-red/web-oxlint-final.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/review-fix-red/prettier.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/review-fix-red/commit-hook.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/review-fix-red/backend-tests-after-fix.log": "e60bbc8528e57c2a94a6202f8c8a3373e9d1bee57e39688c37fa69838d9392b7",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/review-fix-red/statussummary-final.log": "ea46aff497fdd845e5a612424637fac8767bd5f4d778d04ab80b5ba949fa1a3d",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/review-fix-red/service-after-fix.log": "38d4e67310c7385db9c5772536e86bf635d5b9b81daed4519232b79d05a35c22",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/review-fix-red/go-lint-final.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/review-fix-red/vitest-targeted-final.log": "f36eaae78cbdc4a8aa47abb11c522ecca5311b4ff3ea443f4ea544c6c8cab026",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/review-fix-red/web-oxlint-final.log": "bde294368bfed77c2cddf8cec271d398aee9cdbab3b26e1059281bd33adb0120",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/review-fix-red/prettier.log": "17aa973d3f004560237d9a95171210b0671deff23d61628eecf7322ff5938f20",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/review-fix-red/commit-hook.log": "9e7b41cad1df5f0bb6cb1c8f441e8aed2bd7b7609a1b199df90b6deb52c01adf"
    },
    "resolution": "PRProjectionVersion now round-trips and persists, so zero-PR and unchanged-PR legacy rows upgrade once and are skipped after reload. Live TaskPR events read review_decision_required. Explicit true and false review decisions now apply independently of required_reviews, matching the hydrated selector. No acceptance criterion was changed."
  },
  {
    "id": "mixed-open-single-winner-parity",
    "attempt": 12,
    "observed": "The re-review regression cases reproduced both explicit review-decision boundary mismatches in multi-PR winner state.",
    "revision": "78c6cf9c1b0c58f1aa0f5224b59f91308676b947 with regression tests added before the production fixes",
    "digest": "ea91ef828f2a47a852eaffa7a6077ebcc21d4615c9552039e3c034956abd5b22",
    "verdict": "fail",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/review-fix-red/go.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/review-fix-red/statussummary.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/review-fix-red/go.log": "d4a0556b0b30dd4d81757ab37859f1352521e3d8ec4b952b79aeb92482c7262d",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/review-fix-red/statussummary.log": "444105796c2ed1df3dbe1b6410c4e7a8d33a1cb2d3b783c224a5ba2798a3fece"
    },
    "resolution": "Applying explicit review decisions regardless of required_reviews fixed both Go/TypeScript readiness mismatches; paired cases pass in attempt 13."
  },
  {
    "id": "mixed-open-single-winner-parity",
    "attempt": 13,
    "observed": "The committed fix passes the reload, live TaskPR event, Go/TypeScript parity, package test, lint, formatting, and commit-hook checks.",
    "revision": "fb53fae4777961522ef665faee3a5b55060cfa2a",
    "digest": "ea91ef828f2a47a852eaffa7a6077ebcc21d4615c9552039e3c034956abd5b22",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/review-fix-red/backend-tests-after-fix.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/review-fix-red/statussummary-final.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/review-fix-red/service-after-fix.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/review-fix-red/go-lint-final.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/review-fix-red/vitest-targeted-final.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/review-fix-red/web-oxlint-final.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/review-fix-red/prettier.log",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/review-fix-red/commit-hook.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/review-fix-red/backend-tests-after-fix.log": "e60bbc8528e57c2a94a6202f8c8a3373e9d1bee57e39688c37fa69838d9392b7",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/review-fix-red/statussummary-final.log": "ea46aff497fdd845e5a612424637fac8767bd5f4d778d04ab80b5ba949fa1a3d",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/review-fix-red/service-after-fix.log": "38d4e67310c7385db9c5772536e86bf635d5b9b81daed4519232b79d05a35c22",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/review-fix-red/go-lint-final.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/review-fix-red/vitest-targeted-final.log": "f36eaae78cbdc4a8aa47abb11c522ecca5311b4ff3ea443f4ea544c6c8cab026",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/review-fix-red/web-oxlint-final.log": "bde294368bfed77c2cddf8cec271d398aee9cdbab3b26e1059281bd33adb0120",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/review-fix-red/prettier.log": "17aa973d3f004560237d9a95171210b0671deff23d61628eecf7322ff5938f20",
      "/root/.cache/kdev-control/runs/20261217-multi-pr-status-delivery/review-fix-red/commit-hook.log": "9e7b41cad1df5f0bb6cb1c8f441e8aed2bd7b7609a1b199df90b6deb52c01adf"
    },
    "resolution": "The Go multi-PR readiness helpers now honor explicit review_decision_required values regardless of required_reviews, matching the TypeScript selector for zero-count and incomplete-count cases. Paired regression tests pass. No acceptance criterion was changed."
  }
]
```
