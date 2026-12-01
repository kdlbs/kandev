---
id: "01-list-recovery-blocks"
title: "List open recovery blocks"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-UI-INBOX-RECOVERY-BLOCKS-001
acceptance_criteria:
  - AC-UI-INBOX-RECOVERY-BLOCKS-001.1
  - AC-UI-INBOX-RECOVERY-BLOCKS-001.2
  - AC-UI-INBOX-RECOVERY-BLOCKS-001.3
  - AC-UI-INBOX-RECOVERY-BLOCKS-001.4
system_design: []
---

# Task 01: List open recovery blocks

## Summary

Return the open session recovery blocks of one workspace, read-only.

## In scope

- `ListOpenWorkspaceRecoveryBlocks` in the SQLite repository.
- `httpListInboxRecoveryBlocks` and its route, using the shared Inbox query
  parsing, workspace-read authorization, and read timeout.

## Out of scope

Deciding blocks, web UI, and any change to block state.

## Acceptance

- Only current-incarnation, current-generation open blocks are listed.
- `truncated` reports more rows than the page holds.
- A store without the reader answers 501.

## Verification

```bash
(cd apps/backend && go test ./internal/clarification/ -count=1)
(cd apps/backend && go test ./internal/task/repository/sqlite -run RecoveryBlock -count=1)
```
