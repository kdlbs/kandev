---
created: 2026-12-11
status: done
requirements:
  - REQ-TASKS-PRIMARY-SESSION-OWNERSHIP-001
system_design:
  - ../../specs/tasks/system-design/primary-session-ownership.md
legacy_specs: []
---

# Implementation plan for opening the newer live session

## Overview

When a task's primary session needs recovery or has ended, opening the task
can select a newer healthy session. A newer session can also become primary
when it becomes live. The task system owns the primary flag and the selection
rules.

The [requirements](../../specs/tasks/requirements/primary-session-ownership.md)
and [design](../../specs/tasks/system-design/primary-session-ownership.md)
define eligibility and startup ownership. The work order delivers the
repository checks, the session summary field, and its use in navigation
together.

## UI-01 Open the newer conversation

The desktop board opens its existing preview. The phone task route opens
its existing chat view. Both use the same default session from the backend.

```text
Desktop: [ Task card ] -> [ Preview: newer session selected ]
Phone:   [ Open task ] -> [ Session picker: newer session  ]
                          [ Chat: newer session history   ]
```

The selection changes the transcript that opens. The session controls and
layout are the existing ones.

## Risks and verification

A delayed session event can arrive after the primary recovers or changes.
The repository checks the observed primary and candidate in the promotion
transaction. The orchestrator preserves startup ownership during an
unaccepted resume attempt. The work order records tests for these cases
and verifies the default navigation on desktop and phone.

## Work orders

- [x] [Task 01: Select a newer healthy session](task-01-select-newer-healthy-session.md)
