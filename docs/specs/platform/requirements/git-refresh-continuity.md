---
status: active
system: platform
created: 2026-10-07
owners:
  - kandev
---

# Git Refresh Continuity Requirements

## Overview

During workspace Git refreshes, users must be able to keep reading eligible existing content and retain their position when that content changes.

## Requirements

### REQ-PLATFORM-GIT-REFRESH-CONTINUITY-001: Git Refresh Display Continuity

**Intent:** Preserve Changes and Review content across refresh phases and keep the reading location stable when ready content changes.

#### Acceptance criteria

- **AC-PLATFORM-GIT-REFRESH-CONTINUITY-001.1:** While refresh is pending or fails, Changes and open diff views shall retain previous counts and patches for files and layers that remain in the same checkout and comparison. The interface shall identify retained data as stale; without a prior patch it shall show loading or unavailable. Retained patches shall not authorize patch mutations or new line-based review actions.
- **AC-PLATFORM-GIT-REFRESH-CONTINUITY-001.2:** When refresh returns identical displayed content, the view shall preserve scroll position, selection, folding, and expanded context. Pending refresh shall not reset these states or replace readable content. Desktop and phone shall provide the same behavior.
- **AC-PLATFORM-GIT-REFRESH-CONTINUITY-001.3:** When refresh changes displayed content, the view shall keep the same file and surviving line at its previous viewport offset. If the line is removed, it shall restore to nearest surviving same-side content, then clamp the previous offset if no line survives. Confirmed file removal or checkout, environment, repository, layer, or comparison replacement shall not reuse unrelated content.

- **AC-PLATFORM-GIT-REFRESH-CONTINUITY-001.4:** Changes shall automatically retry temporary failures when reading session commits or the cumulative diff. During recovery it shall retain the last successful result, including a confirmed empty result. Before the first successful commits result it shall show loading rather than a clean empty message. Recovery shall stop after success or loss of the read's active scope; permanent errors shall not retry indefinitely.
- **AC-PLATFORM-GIT-REFRESH-CONTINUITY-001.5:** When an accepted Git status for an environment and repository reports a new HEAD commit that the cached session commits do not contain in that repository, Changes shall reread session commits for that environment. This includes a cached empty list, a Changes view that was closed when the commit happened, and a status delivered on task reopen, foreground refresh, or reconnect. A live commit whose parent neither continues nor amends the cached repository head shall also reread, and an authoritative snapshot that overlaps a live commit mutation shall not replace the newer list. The commit list and change count shall converge without a manual reload or a later commit notification. The first status for an environment, an unchanged HEAD, a HEAD already in the cached repository, and a rejected late status shall not cause an extra read.

## Out of scope

- Backend Git publication and wire formats.
- Working-tree enrichment scheduling and retry policy.
- Persistent historical diff storage.

## System design

See the [Git refresh display continuity design](../system-design/git-refresh-continuity.md) and [implementation plan](../../../plans/git-refresh-continuity/plan.md). Criterion `.5` is delivered by the [commit history reconciliation plan](../../../plans/commit-history-head-reconciliation/plan.md).
