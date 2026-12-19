---
status: draft
system: agents
created: 2026-12-18
owners:
  - kandev
---

# ACP file and search tools

## Overview

A person following an agent in task chat needs to distinguish consecutive edits,
understand the scope of reads and searches, and inspect what changed. Agents
owns the meaning of provider tool events across OpenCode, Antigravity, Codex
and Claude. Chat consumes those facts and follows the existing
[file opening rules](../../ui/requirements/tool-file-reference-opening.md).

## Requirements

### REQ-AGENTS-ACP-FILE-TOOLS-001: Identify the work behind each tool call

A call may start with a generic action, supply arguments in stages and finish
with only a status. Each call shall keep its own identity and evidence.

#### Acceptance criteria

- **AC-AGENTS-ACP-FILE-TOOLS-001.1:** A read shall retain a supplied valid line
  range, including lines 2 through 3 for a start of 2 and a count of 2 or an
  inclusive end of 3. Missing, invalid or ambiguous bounds shall never imply
  a precise range or apply one range to unrelated files.
- **AC-AGENTS-ACP-FILE-TOOLS-001.2:** Text searches shall distinguish the query,
  directory and file filter. File discovery shall retain its glob. A recognizable
  Codex search title shall supply missing details without adding quoting or
  the word "for" to the query. Structured values shall take priority.
- **AC-AGENTS-ACP-FILE-TOOLS-001.3:** A streamed edit or write shall retain its
  path, operation and available content through repeated, partial and status-only
  updates. A better confirmed diff for the same change shall supersede a preview.
  Empty files, failed attempts and absent data shall remain distinguishable.
- **AC-AGENTS-ACP-FILE-TOOLS-001.4:** A call affecting multiple files shall retain
  every reported target within display limits in stable order with its own changes. Explicit creation,
  modification, deletion and rename shall remain distinct, including both rename
  paths. No file shall inherit another file's body or navigation target.
- **AC-AGENTS-ACP-FILE-TOOLS-001.5:** After delivery, reconnect or reload, retained
  facts shall agree with the live call. Content limits and removal shall cover
  all files. Removed bodies shall stay unavailable. Older single-file entries
  shall remain usable without rewriting history.
- **AC-AGENTS-ACP-FILE-TOOLS-001.6:** On desktop and phone, chat shall show the
  action and known target once, using workspace-relative paths where possible,
  read ranges, search scope and glob when available. Generic pending labels
  shall improve in place. Failures shall stay visible. Missing facts shall
  leave a useful fallback. Keyboard and touch users shall retain safe access
  to file actions without expanding the wrong row.
- **AC-AGENTS-ACP-FILE-TOOLS-001.7:** Users shall be able to inspect each file
  and its changes within one call, including rename destinations, on desktop
  and phone. Show per-file additions and deletions only for reliable complete
  changes and line totals for complete writes. Omit misleading totals for
  partial, failed, ambiguous or unavailable changes.

## Out of scope

Changing provider permissions, executing suggested shell commands, reconstructing
missing history from the current checkout, changing retention policy, and
changing native non-ACP agent protocols.
