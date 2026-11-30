---
status: done
created: 2026-11-30
requirements:
  - REQ-UI-CHANGES-LOADING-001
system_design:
  - ../../specs/ui/system-design/changes-loading-feedback.md
---

# Changes empty detail loading settlement

## Overview

When a task's current branch had no file differences from its reference branch,
the Changes panel could keep showing its toolbar loading spinner if it missed
the Git details update. Snapshot-level `detail_state: pending` also covers
branch divergence counts, even when the file map is empty. The panel can show
the empty state after complete file membership arrives while its toolbar keeps
loading feedback until details settle. The refresh coordinator must replay
pending details for empty file maps so it can recover a missed update.

## Technical approach

Keep snapshot-level pending details in the toolbar projection. Keep the replay
guard based on complete membership and `detail_state: pending`, regardless of
file count. A complete empty membership shows the existing body empty state.
The toolbar keeps its spinner while Git details remain pending. Replay restores
the missed completed snapshot or marks details unavailable.

## Delivery order

1. [Task 01: Settle the empty Git detail loading state](task-01-settle-empty-detail-loading.md)

## Verification strategy

- Add a panel regression for an empty worktree with pending details and its
  toolbar loading state.
- Add a refresh-coordinator regression for replaying pending details with an
  empty file map and restoring remote divergence counts.
- Run both focused tests and the fast typecheck.

## Verification results

- `cd apps/web && pnpm exec vitest run components/task/changes-panel-git-status.test.ts hooks/domains/session/git-status-refresh-coordinator.test.ts` passed.
- `cd apps/web && pnpm run typecheck` passed.
