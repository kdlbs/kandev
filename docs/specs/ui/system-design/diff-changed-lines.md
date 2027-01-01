---
status: current
system: ui
requirements:
  - REQ-UI-DIFF-CHANGED-LINES-001
created: 2027-01-01
owners:
  - kandev
---

# Changed Lines In Diffs System Design

## Purpose and boundaries

This design covers how the web app reads the lines of a one-file unified diff
([requirement](../requirements/diff-changed-lines.md)). The backend already reads
its diffs by hunk position and does not change.

## Reading a diff

`apps/web/lib/diff/patch-lines.ts` tells file headers and changed lines apart by
position. Everything before the first `@@` line is a header, and everything after
it belongs to the file until the next `diff` line. The marker
`\ No newline at end of file` is not a line of the file and is left out. A snippet
without any `@@` line has no position, so its headers are recognized by prefix.

- `patchLines` returns the hunk headers and hunk lines. `extractCodeFromDiff` uses
  it for the quoted code of a comment (`.1`), and the editor gutter marks use it
  for their line numbers (`.2`).
- `patchSides` returns the old and the new text. The two Monaco diff views use it
  (`.2`).
