---
created: 2026-12-09
status: done
requirements:
  - REQ-WORKSPACES-WORKTREE-BASE-REFRESH-001
system_design:
  - ../../specs/workspaces/system-design/worktree-base-refresh.md
legacy_specs: []
---

# Implementation Plan: Stacked PR diverged base

## Overview

A stacked pull-request task failed to launch because its local base branch was
a stale copy of a parent branch that was later force-pushed. The refreshed
remote base did not contain the local ref, so base-ref selection failed. PR
tasks now use the refreshed remote base, leave both refs unchanged, and warn.

## Requirements and design

- [Requirements](../../specs/workspaces/requirements/worktree-base-refresh.md)
- [System design](../../specs/workspaces/system-design/worktree-base-refresh.md)

## Tasks

1. [Task 01: Use the refreshed remote base for diverged PR bases](task-01-diverged-pr-base.md)
