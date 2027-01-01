---
status: draft
system: tasks
created: 2026-12-19
owners:
  - kandev
---

# Local runtime reliability for tasks

## Overview

Tasks owns the ordering of archive, recovery and turn history. The [runtime cleanup](runtime-cleanup.md) and [turn history](turn-changed-files.md) contracts continue to govern ownership and availability.

## Requirements

### REQ-TASKS-LOCAL-RUNTIME-001: Reliable local execution under contention

**Intent:** Users can distinguish recoverable interruptions from failures that require action while retaining their work.

#### Acceptance criteria

- **AC-TASKS-LOCAL-RUNTIME-001.2:** Hold an automatic resume before registration, with a second active task open. Archive the first task, release the resume, replay it after reload and then cause a genuine launch failure on the second task. Cleanup wins without a new execution or failure toast on either task. The genuine failure still appears once on its own task. Unarchive permits a fresh resume.

- **AC-TASKS-LOCAL-RUNTIME-001.3:** Seed competing registration, changed commit and replaced task directory jobs past the normal retry schedule. Restart twice before the stored deadline, advance a fake clock to expiry, then repair ownership and replay a stale claim. No early claim or unsafe deletion occurs. Each due conflict retains one scheduled retry and reports the comparison and safe inspection action. Current ownership permits recovery and stale claims cannot mutate it.

- **AC-TASKS-LOCAL-RUNTIME-001.4:** Use identical clean, dirty and large untracked Git fixtures with a contended checkout and a forced deadline. Admit repeated prompts and compare start trees, dispatch order and elapsed time against the baseline. The slow fixture shows lower median capture time across ten matched runs with identical tree contents. A deadline still records unavailable history and dispatches once.

## Out of scope

Changing deletion authority, provider credentials or the meaning of completed work.
