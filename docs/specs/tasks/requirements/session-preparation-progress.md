---
status: active
system: tasks
created: 2026-12-23
owners:
  - kandev
---
# Session preparation progress

## Overview

Users opening a starting task need to distinguish repository transfer from
environment setup and agent startup even before chat contains a message.

## Requirements

### REQ-TASKS-SESSION-PREPARATION-PROGRESS-001: Visible launch attempts

#### Acceptance criteria

- **AC-TASKS-SESSION-PREPARATION-PROGRESS-001.1:** On desktop and phone, the task conversation shall show one accessible preparation status from the first view of an admitted launch, before repository work finishes. It shall identify actual clone, fetch, worktree creation, environment preparation and agent startup stages as applicable, skipping unused stages.
- **AC-TASKS-SESSION-PREPARATION-PROGRESS-001.2:** During clone, the status shall show the current receiving percentage and downloaded size as Git reports them. Absent or unrecognized measurements shall leave a meaningful stage label without fabricated totals. Opening or reconnecting mid-launch shall show the current stage.
- **AC-TASKS-SESSION-PREPARATION-PROGRESS-001.3:** Failure shall identify the affected stage and safe recovery guidance, distinguishing authentication failure. When a Git server rejects on-demand clone filtering, the status shall identify that condition and advise switching the repository to Standard download mode. Cancellation and completion shall stop progress. Retry shall replace the previous attempt without stale updates or duplicate rows. No raw Git output or credentials shall appear in transfer status.

## Exclusions

This does not change checkout strategy, retries, task admission, queue semantics
or the visibility of intentionally suppressed Quick Chat rows.
