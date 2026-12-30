---
created: 2026-12-29
status: implemented
requirements:
  - REQ-PLATFORM-UNREADABLE-JOURNAL-001
system_design:
  - ../../specs/platform/system-design/unreadable-journal-resume.md
legacy_specs: []
---

# Implementation Plan: Resume with an unreadable delivery journal

## Overview

Let an explicit Resume restore a conversation whose delivery journal is
damaged. See the
[requirements](../../specs/platform/requirements/unreadable-journal-resume.md)
and [design](../../specs/platform/system-design/unreadable-journal-resume.md).
It ships in the same pull request as the delivery backlog package.

## ASCII UI preview

**UI-01. Before and after Resume, desktop and phone**
(AC-PLATFORM-UNREADABLE-JOURNAL-001.1, .5).

```text
Blocked (existing recovery surface)
[amber warning] The delivery record for this session is damaged.      [Resume]

After Resume (in the transcript)
[info] Session restored. Some agent output may be missing.
```

No new buttons. Phone uses the existing recovery layout.

## Work orders

- [x] [Task 01: Set a damaged journal aside in agentctl](task-01-set-aside.md)
- [x] [Task 02: Restore the conversation on explicit Resume](task-02-resume.md)

## Risks

- A wrong damage classification would set aside good data. Only `corrupt`
  qualifies, and the file is renamed, never removed.
- A new journal must not reuse stream identity, or old cursors could release
  new output.
