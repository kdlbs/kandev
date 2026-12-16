---
status: draft
system: tasks
created: 2026-12-14
owners:
  - kandev
---

# Resolve removed Workflow Sync workflows

## Overview

A workspace member replacing a synced workflow needs to find the tasks keeping
the old workflow alive, even when both definitions use the same name. The task
system owns membership, entry behavior and deletion eligibility. Repository
connections remain with Integrations.

## Requirements

### REQ-TASKS-SYNC-BLOCKERS-001: Resolve blocking tasks from settings

**Intent:** Resolve a removed workflow without querying storage or accidentally
launching work. A blocker is an unarchived, non-ephemeral task of that workflow
whose origin is outside automation.

#### Acceptance criteria

- **AC-TASKS-SYNC-BLOCKERS-001.1:** After manual or scheduled sync retains a
  removed workflow with at least one blocker, authorized Workflows settings
  readers shall see every current blocker exactly once under its source path
  and workflow identity, including after reload. Each title shall link to the
  corresponding task. Same-name replacements and excluded tasks shall contribute
  no rows to that group.
- **AC-TASKS-SYNC-BLOCKERS-001.2:** Each row shall offer Move and Archive.
  Move shall support choosing a different eligible workflow and a destination
  step in the same workspace. Archive shall use normal confirmation and access
  checks. Cancellation shall leave the task unchanged.
- **AC-TASKS-SYNC-BLOCKERS-001.3:** Move shall offer a choice that starts no
  agent session or turn for that entry, including after queue promotion into
  an auto-start step. The task shall retain valid destination placement and
  remain manually startable. Normal moves and later entries shall retain their
  configured behavior.
- **AC-TASKS-SYNC-BLOCKERS-001.4:** On desktop and phone, successful actions
  shall refresh affected rows. Failures shall offer recovery without reporting
  success. Switching workspaces shall discard prior actions and results from
  view. With no blockers left, the next successful sync of the still-absent
  definition shall delete the old workflow and clear its warning.

## Exclusions

Bulk actions, stopping current runs, changing workflow definitions, removed
steps, and changes to provider credentials or task permissions.

## Implementation plans

[Workflow Sync blockers](../../../plans/workflow-sync-blockers/plan.md)
