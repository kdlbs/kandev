---
id: "01-classify-worktree-reuse-unavailable-as-permanent"
title: "Classify worktree reuse-unavailable as permanent"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-TASKS-WORKTREE-REUSE-PERMANENT-001
acceptance_criteria:
  - AC-TASKS-WORKTREE-REUSE-PERMANENT-001.1
  - AC-TASKS-WORKTREE-REUSE-PERMANENT-001.2
  - AC-TASKS-WORKTREE-REUSE-PERMANENT-001.3
  - AC-TASKS-WORKTREE-REUSE-PERMANENT-001.4
system_design:
  - ../../specs/tasks/system-design/worktree-reuse-permanent-classification.md
---

# Task 01: Classify worktree reuse-unavailable as permanent

## Summary

Classify `worktree.ErrReuseWorktreeUnavailable` as a permanent launch failure
in `ceiling_replay_result.go`, `launch_failure.go`, and `retry.go`.