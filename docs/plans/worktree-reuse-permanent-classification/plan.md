---
status: in_progress
created: 2026-12-07
requirements:
  - REQ-TASKS-WORKTREE-REUSE-PERMANENT-001
system_design:
  - ../../specs/tasks/system-design/worktree-reuse-permanent-classification.md
---

# Worktree reuse permanent classification

## Overview

Mark only confirmed worktree reuse refusals as permanent. Keep inconclusive
database, Git, and filesystem inspections retryable. When a replay stops after
Office binds its run to a session, settle that exact claim before clearing the
deferred launch.

## Requirements and design

- [Requirements](../../specs/tasks/requirements/worktree-reuse-permanent-classification.md)
- [System design](../../specs/tasks/system-design/worktree-reuse-permanent-classification.md)

## Tasks

1. [Task 01: Classify worktree reuse-unavailable as permanent](task-01-classify-worktree-reuse-unavailable-as-permanent.md)
