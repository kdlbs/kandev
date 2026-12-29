---
status: active
system: integrations
created: 2026-12-28
owners:
  - Kandev
---
# GitHub connection availability requirements

## Overview

Pull request monitoring runs in the background while people use the same
workspace connection for settings, repository selection and task creation.
Monitoring must never make that connection permanently unavailable.
Integrations owns this contract because it owns the connection and its watches.
This extends [workspace authentication](github-authentication.md) without
changing credential selection.

## Requirements

### REQ-INTEGRATIONS-GITHUB-CONNECTION-AVAILABILITY-001: Monitoring keeps the connection usable

#### Acceptance criteria

- **AC-INTEGRATIONS-GITHUB-CONNECTION-AVAILABILITY-001.1:** For every supported
  connection source, applying a pull request status or discovery result shall
  finish and release the workspace connection. This includes a result without a
  required review count, a result whose update event causes another GitHub read,
  and results from batched polling, single-watch polling or a task sync.
  Later connection reads in that workspace shall then complete.
- **AC-INTEGRATIONS-GITHUB-CONNECTION-AVAILABILITY-001.2:** When an on-demand sync
  and a background poll apply results for the same watch concurrently, both shall
  finish, and neither shall block the workspace connection permanently. A result
  still waiting for its required review count shall not overwrite the state or
  publish after a newer result that was applied during that wait.
- **AC-INTEGRATIONS-GITHUB-CONNECTION-AVAILABILITY-001.3:** Connection replacement
  and PAT reads shall remain mutually exclusive. Work that outlives an operation
  shall not inherit that operation's exclusive access. Synchronous work nested
  directly in an operation shall not block on access that operation already holds,
  including when two workspaces share it.
- **AC-INTEGRATIONS-GITHUB-CONNECTION-AVAILABILITY-001.4:** For every supported
  connection source, a pull request feedback read shall finish when its update
  event requests the same feedback, and when another operation that holds the
  workspace connection requests it concurrently. Linked tasks shall still receive
  the state from that read, and one task's verified workflow reason shall not be
  stored for another task.

## Out of scope

Credential selection, rate limits, polling cadence, watch retirement semantics,
request timeouts and rendered UI.

## Related documents

- [Design](../system-design/github-connection-availability.md)
- [Watch retirement](github-pr-watch-retirement.md)
- [Implementation plan](../../../plans/github-pat-watch-deadlock/plan.md)
