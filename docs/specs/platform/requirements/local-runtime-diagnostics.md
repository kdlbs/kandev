---
status: draft
system: platform
created: 2026-12-19
owners:
  - kandev
---

# Local runtime reliability for platform

## Overview

Platform owns shared runtime startup, background work and failure reporting. Task state and credentials stay with their existing owners.

## Requirements

### REQ-PLATFORM-LOCAL-RUNTIME-001: Reliable local execution under contention

**Intent:** Users can distinguish recoverable interruptions from failures that require action while retaining their work.

#### Acceptance criteria

- **AC-PLATFORM-LOCAL-RUNTIME-001.1:** Use a real directory, the macOS /tmp alias, a redirected child and a swapped marker. Start and stop the utility manager twice. The supported alias and real root permit registration and removal of owned files only. Redirected children and changed markers fail closed.

- **AC-PLATFORM-LOCAL-RUNTIME-001.5:** Seed many protected streams, sparse eligible rows and an interrupted batch. Compare discovery and candidate query plans, force a timeout, reopen the database and drain eligible work. Both scans make forward progress within the existing budget on the measured fixture. Restart skips no eligible rows and leaves protected data intact.

- **AC-PLATFORM-LOCAL-RUNTIME-001.6:** Hold the first Cursor inventory read and start another preparation for the same workspace. Block the current list-tools command, release stale inventory and check cancellation and explicit recovery separately. Only the current preparation verifies the server. Superseded inventory returns without waiting for a newer native command. Recovery and distinct credentials run independently. A bounded diagnostic names the operation, stage and exit status without exposing the secret.

- **AC-PLATFORM-LOCAL-RUNTIME-001.7:** Remove an execution, register a successor and inject a separate database failure. Deliver duplicate disconnects for the old execution and a real failure for the live one. The retired execution produces no duplicate failure notification or warning. The successor remains live and the database failure remains visible.

- **AC-PLATFORM-LOCAL-RUNTIME-001.8:** Pair a non-repository, cancelled Git request and absent subscriber with a broken repository, live timeout and failing provider. Run polling, status inspection and update delivery for each pair. Expected cases emit at most debug records. Each genuine failure remains visible at warning or higher with bounded context.

## Out of scope

Changing deletion authority, provider credentials or the meaning of completed work.
