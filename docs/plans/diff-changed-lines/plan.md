---
created: 2027-01-01
status: implemented
requirements:
  - REQ-UI-DIFF-CHANGED-LINES-001
system_design:
  - ../../specs/ui/system-design/diff-changed-lines.md
legacy_specs: []
---

# Changed lines in diffs

## Overview

A comment on a removed line such as `-- seed data` reaches the agent without the
code, and comments below it quote the wrong line. The line looks like a `---`
file header and is dropped.

## Approach

Read the diff by hunk position in one place and use it in the comment code, the
Monaco diff views, and the editor gutter marks.

## Work orders

- [x] [Task 01: Read diffs by hunk position](task-01-read-by-position.md)
