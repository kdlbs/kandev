---
status: current
system: tasks
requirements:
  - REQ-TASKS-WORKTREE-REUSE-PERMANENT-001
created: 2026-12-07
updated: 2026-12-07
owners:
  - kandev
---

# Worktree Reuse Permanent Classification System Design

## Purpose

This design covers classifying `worktree.ErrReuseWorktreeUnavailable` as a
permanent launch failure across the ceiling replay, launch failure
classification, and office run retry paths.

## Design

Classification uses the typed sentinel chain (`errors.Is`) only, so transient
memory/capacity/quota/network failures keep the bounded retry path unchanged.
No new caps, backoff, or notification systems; reason, original task, and
parent are preserved through the existing failure screen / recovery card /
control notification.