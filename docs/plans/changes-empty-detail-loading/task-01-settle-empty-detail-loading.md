---
id: "01-settle-empty-detail-loading"
title: "Settle the empty Git detail loading state"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-UI-CHANGES-LOADING-001
acceptance_criteria:
  - AC-UI-CHANGES-LOADING-001.4
  - AC-UI-CHANGES-LOADING-001.6
system_design:
  - ../../specs/ui/system-design/changes-loading-feedback.md
---

# Task 01: Settle the empty Git detail loading state

## Summary

When the current branch has no file differences from its reference branch, the
Changes panel can miss the update that completes Git detail enrichment.
Snapshot-level pending detail state also covers branch divergence counts, even
when the file map is empty. The panel shows its clean empty state after complete
membership arrives and keeps toolbar loading feedback while details remain
pending. The refresh coordinator replays pending details after 60 seconds.

## In scope

- `changes-panel-git-status.ts`: pending snapshot details keep the toolbar
  loading state active with empty or non-empty file membership.
- `git-status-refresh-coordinator.ts`: complete membership with pending details
  schedules replay, regardless of the file count.
- Regression tests for the empty-worktree toolbar state and detail replay.

## Out of scope

- Toolbar spinner presentation, priorities, and localization, which follow the
  linked requirement unchanged.
- Backend Git publication and wire formats.

## Acceptance

- With complete empty file membership, the panel shows its empty state while
  pending details keep the toolbar loading indicator visible.
- A replay of a pending empty file map can restore ready remote divergence
  counts to the session store.
- With a non-empty file set and pending details, the loading indicator behaves
  as before.
- The panel and refresh-coordinator regression tests pass.

## Verification

Run the focused unit tests from the repository root:

```bash
cd apps/web && pnpm exec vitest run components/task/changes-panel-git-status.test.ts hooks/domains/session/git-status-refresh-coordinator.test.ts
cd apps/web && pnpm run typecheck
```

## Files Likely Touched

- `apps/web/components/task/changes-panel-git-status.ts`
- `apps/web/components/task/changes-panel-git-status.test.ts`
- `apps/web/hooks/domains/session/git-status-refresh-coordinator.ts`
- `docs/plans/changes-empty-detail-loading/plan.md`
- `docs/plans/changes-empty-detail-loading/task-01-settle-empty-detail-loading.md`

## Dependencies

None.

## Results

Implemented empty-file detail replay recovery.

- Pending snapshot details continue to drive the toolbar spinner with an empty
  file map because branch divergence counts can still be unresolved.
- The refresh coordinator replays a complete empty membership snapshot with
  pending details. Its regression confirms that replay restores remote-ahead
  counts.
- The panel regression confirms that the empty body state appears while the
  toolbar spinner remains active. Details-ready empty membership clears it.
- `cd apps/web && pnpm exec vitest run components/task/changes-panel-git-status.test.ts hooks/domains/session/git-status-refresh-coordinator.test.ts` passed with 37 tests.
- `cd apps/web && pnpm run typecheck` passed.
