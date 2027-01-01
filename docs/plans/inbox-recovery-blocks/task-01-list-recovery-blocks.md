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
  - AC-UI-INBOX-RECOVERY-BLOCKS-001.5
system_design:
  - ../../specs/ui/system-design/inbox-recovery-blocks.md
---

# Task 01: List open recovery blocks

## Summary

Return the current open session recovery blocks of one workspace, read-only.

## In scope

- `ListOpenWorkspaceRecoveryBlocks` in the SQLite repository.
- `httpListInboxRecoveryBlocks` and its route, using the shared Inbox query
  parsing, workspace-read authorization, and read timeout.

## Out of scope

Deciding blocks, web UI, and any change to block state.

## Acceptance

- Only current-incarnation, newest-generation open blocks are listed, with the
  same projection for archived tasks and terminal sessions as task chat.
- `truncated` reports more rows than the page holds. A creation-time and block
  ID cursor reads the next page, including rows with identical timestamps.
- The response includes all block fields, `count`, and `next_cursor` only when
  another page exists. Workspace authorization, query parsing, and the 10-second
  timeout match the other Inbox reads.
- A store without the reader answers 501.

## Verification

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/clarification ./internal/task/repository/sqlite -run 'Test(HttpListInboxRecoveryBlocks|ListOpenWorkspaceRecoveryBlocks)' -count=1)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Results

- The focused clarification and SQLite repository tests passed.
- `python3 scripts/list-docs.py validate` passed.
- `python3 scripts/lint-spec-files.py --all` passed.
- `git diff --check` passed.
