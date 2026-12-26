---
status: active
system: ui
created: 2026-12-18
owners:
  - kandev
---

# Changes by repository

## Overview

The Changes panel lets users see which repository owns a file, commit or pull
request before acting. UI owns the shared hierarchy across local and provider
views. A root here means a repository in the current task workspace.

## Requirements

### REQ-UI-CHANGES-ROOTS-001: Repository sections

Users can work across roots without losing their place in either file tree.

#### Acceptance criteria

- **AC-UI-CHANGES-ROOTS-001.1:** With one root, Changes shall show only populated
  local sections, Staged then Unstaged, together when both exist. Keep the
  chosen layout, nested folders, file icons, counts and line statistics.
  Omit a redundant root heading unless showing linked PR context.
- **AC-UI-CHANGES-ROOTS-001.2:** With multiple roots, Changes shall show one
  collapsible heading per represented root above its local groups and history.
  Each matched PR shall expose its number, external link and known status
  even with commits collapsed. Distinguish multiple PRs on one root. Keep
  unassigned PRs separate and never infer their root from list position.
- **AC-UI-CHANGES-ROOTS-001.3:** Stage all, Unstage all, Commit, file actions,
  diff and history navigation shall target only the indicated root and group,
  including identical paths and partially staged files. On failure retain
  actionable feedback and allow retry without changing another root.
- **AC-UI-CHANGES-ROOTS-001.4:** Commits shall start collapsed for a root with
  local edits. Preserve history access for clean roots and independent user
  expansion through filtering and refresh. Missing PR data shall leave local
  work usable. Restore confirmed links and status when data returns.
- **AC-UI-CHANGES-ROOTS-001.5:** Keyboard and phone users shall be able to
  expand roots and sections, open links and use scoped actions independently.
  Long names shall leave actions reachable without horizontal scrolling.
  Repository headings shall span the panel without narrowing the file tree.
  Center the disclosure, repository name and PR details vertically in one row.
  Each heading shall identify its root and scroll with its contents without
  covering any file, section or commit as users scroll in either direction.
- **AC-UI-CHANGES-ROOTS-001.6:** On pointer entry and exit, showing commit
  metadata and available actions shall preserve row height, neighboring row
  positions and scroll offset. Keep the commit subject on one line.
- **AC-UI-CHANGES-ROOTS-001.7:** Repository headings shall use the panel
  background without a bottom rule or extra space between adjacent headings.
  Align disclosure centers with section dots and name starts with section
  labels in expanded, mixed and collapsed lists. Preserve file indentation.
- **AC-UI-CHANGES-ROOTS-001.8:** Each heading shall stay on one line as
  the panel resizes. Show as many complete linked status icons and numbers
  as fit while keeping the repository identifiable. Omit external arrows
  and inline state words. Provide accessible status and a counted overflow
  menu for all remaining links. Opening links or dismissing the menu shall
  preserve root expansion. Restore inline links as space returns.

## Out of scope

PR creation policy, branch selection, Git permissions, provider polling,
new layout preferences and unrelated toolbar changes remain unchanged.
