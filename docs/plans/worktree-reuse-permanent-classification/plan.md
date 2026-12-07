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

Classify `worktree.ErrReuseWorktreeUnavailable` as a permanent launch failure
across the ceiling replay, launch failure classification, and office run retry
paths.

## Tasks

1. [Task 01: Classify worktree reuse-unavailable as permanent](task-01-classify-worktree-reuse-unavailable-as-permanent.md)