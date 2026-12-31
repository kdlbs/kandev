---
status: draft
system: tasks
created: 2026-12-30
owners:
  - kandev
---

# Retained detail storage requirements

## Overview

Tasks owns the messages, command output and diffs that stay after cleanup. Users
want a smaller database without losing any of that history.
[Database cleanup](../../system-page/requirements/database-cleanup.md) owns removal.

## Terminology

Retained detail is command output or a saved diff that no cleanup removed.
A quiet task is archived or finished and had no activity for seven days.

## Requirements

### REQ-TASKS-RETAINED-DETAIL-STORAGE-001: Compressed history of quiet tasks

**Intent:** Reduce storage for old work without changing what a user can read.

#### Acceptance criteria

- **AC-TASKS-RETAINED-DETAIL-STORAGE-001.1:** Kandev shall compress large command output and saved diffs of quiet tasks in SQLite databases automatically. Opening the task, its command output or its diff shall show the same content as before.
- **AC-TASKS-RETAINED-DETAIL-STORAGE-001.2:** Compression shall not change message order, timestamps, task activity, search results, usage totals or line-change statistics. Work that is active, queued or recently changed shall stay unchanged.
- **AC-TASKS-RETAINED-DETAIL-STORAGE-001.3:** An interruption shall leave each item in its complete original or complete compressed form. Damaged compressed content shall produce an error and never partial or empty content.
- **AC-TASKS-RETAINED-DETAIL-STORAGE-001.4:** Compression shall run in small steps that let other writes proceed. It shall wait while cleanup, a backup, a shrink or a reviewable cleanup estimate is active.
- **AC-TASKS-RETAINED-DETAIL-STORAGE-001.5:** Cleanup shall remove compressed command output under the same scope and age rules as uncompressed output, and report the stored bytes that it removes.
- **AC-TASKS-RETAINED-DETAIL-STORAGE-001.6:** The supported previous release shall start on a compressed database. It shall show compressed command output and the file list with line counts of compressed diffs.

### REQ-TASKS-RETAINED-DETAIL-STORAGE-002: Message index footprint

**Intent:** Remove index data that no query needs.

#### Acceptance criteria

- **AC-TASKS-RETAINED-DETAIL-STORAGE-002.1:** Each message index shall serve a query that no other index serves as well. Existing message, prompt, permission, clarification and tool lookups shall keep an index-backed plan on SQLite and PostgreSQL.
- **AC-TASKS-RETAINED-DETAIL-STORAGE-002.2:** The change shall apply once to an existing database, survive an interrupted upgrade and stay in place after later starts.

## Out of scope

Compression of cleanup-job records, generic tool results, message text and
search data. Automatic shrinking of the database file. PostgreSQL compression,
which its storage engine already provides.
