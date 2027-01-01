---
status: active
system: ui
created: 2027-01-01
owners:
  - kandev
---

# Changed Lines In Diffs

## Overview

Diff viewers and review comments read the lines of a file from its unified diff.
A changed line can look like a diff header: a removed SQL comment `-- seed data`
is written as `--- seed data`. UI owns how the web app reads these lines.

## Requirements

### REQ-UI-DIFF-CHANGED-LINES-001: Keep every changed line

**Intent:** The code that a reviewer sees and comments on is the code that the
agent receives.

#### Acceptance criteria

- **AC-UI-DIFF-CHANGED-LINES-001.1:** A comment on a diff shall quote exactly the
  selected lines, also when a line in the same hunk starts with `--` or `++`, or
  when the diff marks a side as having no newline at the end of the file.
- **AC-UI-DIFF-CHANGED-LINES-001.2:** The editor diff views and the editor gutter
  marks shall include changed lines that start with `--` or `++` and keep the
  line numbers after them correct.

## Out of scope

Diff creation in the backend, diff rendering, and the format of the comment
message.

## Related artifacts

- [System design](../system-design/diff-changed-lines.md)
- [Implementation plan](../../../plans/diff-changed-lines/plan.md)
