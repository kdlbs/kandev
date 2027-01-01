---
created: 2026-12-01
status: implemented
requirements:
  - REQ-UI-INBOX-RECOVERY-BLOCKS-001
system_design:
  - ../../specs/ui/system-design/inbox-recovery-blocks.md
legacy_specs: []
---

# Implementation Plan: Inbox recovery blocks

## Overview

Open session recovery blocks are visible only on each task's chat card. This
adds a read-only, workspace-scoped list next to the other Needs-you Inbox reads,
per the [requirements](../../specs/ui/requirements/inbox-recovery-blocks.md).

## Scope

### In scope

- `GET /api/v1/clarification-inbox/recovery-blocks`.
- A repository read of current-generation open blocks for one workspace.

### Out of scope

- Deciding a block from the Inbox, and any web surface.

## Work orders

- [x] [Task 01: List open recovery blocks](task-01-list-recovery-blocks.md)

## Verification results

Verification is recorded in Task 01. The endpoint returns keyset pages and
matches task chat for all current open blocks, including blocks owned by failed
or terminal sessions and archived tasks.
