---
status: draft
system: executors
created: 2026-12-27
owners:
  - kandev
---

# SSH setup flow requirements

## Overview

An administrator can go from a new identity to a working SSH executor without
guessing which step is missing. Executors owns this flow because it owns
connections, their verification state, and executor bindings. It extends the
[SSH connection manager](ssh-connection-manager.md), which keeps ownership of
custody, trust, enrollment, and binding safety.

## Terminology

- **Ready:** defined by the [connection manager](ssh-connection-manager.md#terms).
- **Testable:** the connection has complete details, an available identity, a
  trusted server key, and a ready bastion when it uses one. It has not
  necessarily passed a sign-in test.

## Requirements

### REQ-EXECUTORS-SSH-SETUP-001: Choose any saved connection for an executor

**Intent:** A saved connection never disappears from executor setup.

- **AC-EXECUTORS-SSH-SETUP-001.1:** The SSH executor connection choice shall
  list every saved connection with its name, endpoint, and setup status,
  including connections that are not ready. Ready connections shall come first.
- **AC-EXECUTORS-SSH-SETUP-001.2:** Selecting a testable connection shall enable
  Test executor. That one action shall test SSH sign-in, then check the
  executor's remote platform. A sign-in failure shall stop the sequence and
  show its cause. Selecting alone shall not contact the host.
- **AC-EXECUTORS-SSH-SETUP-001.3:** Selecting a connection that is not testable
  shall name the missing step and offer one action that opens that connection.
  Returning shall restore the executor draft.
- **AC-EXECUTORS-SSH-SETUP-001.4:** Saving an executor shall still require a
  ready connection and a successful executor check for its current revision.
- **AC-EXECUTORS-SSH-SETUP-001.5:** Executor setup shall offer New connection
  beside the choice. With no saved connections it shall say so and make New
  connection the main action. A failed read shall offer Retry and shall not
  appear as an empty list.
- **AC-EXECUTORS-SSH-SETUP-001.6:** The bastion choice shall also list direct
  connections that are not ready. They shall be unselectable and show why.

### REQ-EXECUTORS-SSH-SETUP-002: Keep the latest sign-in result

**Intent:** The administrator can confirm whether a connection worked.

- **AC-EXECUTORS-SSH-SETUP-002.1:** A saved connection shall show the outcome
  and time of the latest completed sign-in test for its current revision. The
  result shall survive reload and appear consistently in the collection,
  connection page, and executor choice. When tests of one connection overlap, the
  result of the sign-in that completes last shall remain.
- **AC-EXECUTORS-SSH-SETUP-002.2:** A failed result shall show a safe cause, the
  affected hop when known, and a retry. It shall not appear as untested.
- **AC-EXECUTORS-SSH-SETUP-002.3:** Changing connection details or server trust
  shall make the earlier result inapplicable. A connection verified before
  results were recorded shall stay verified, without an invented time.
- **AC-EXECUTORS-SSH-SETUP-002.4:** Results shall contain no credentials or raw
  remote output.

### REQ-EXECUTORS-SSH-SETUP-003: Readable setup pages

**Intent:** Each page makes the current state and next action obvious.

- **AC-EXECUTORS-SSH-SETUP-003.1:** The connection page shall group sign-in,
  server key, and local checks in one framed section. Each row shall keep its
  status, explanation, and action together. Only the next required action shall
  have primary emphasis.
- **AC-EXECUTORS-SSH-SETUP-003.2:** A new connection shall state that saving is
  followed by server verification and a sign-in test. After saving, the
  connection page shall show the next required step.
- **AC-EXECUTORS-SSH-SETUP-003.3:** Wide layouts shall place related connection
  fields side by side. Phones shall use one column. Neither shall scroll
  horizontally. Existing control sizes and touch targets shall apply.
- **AC-EXECUTORS-SSH-SETUP-003.4:** Identity creation shall show one title and
  only the labels and guidance for the selected source. Key-file creation shall
  offer usable keys found on the backend and keep manual path entry. An
  encrypted key shall be unselectable with a reason.
- **AC-EXECUTORS-SSH-SETUP-003.5:** An unavailable Create identity or Create
  bastion action shall state what is required to enable it.
- **AC-EXECUTORS-SSH-SETUP-003.6:** A saved identity shall state that it is
  tested through a connection. It shall offer New connection with that identity
  preselected, and links to connections already using it.

## Out of scope

- Automatic server trust, tests on page open, or scheduled sign-in tests.
- Binding or launching an executor through a connection that is not ready.
- Changes to key custody, enrollment, migration, or Windows remote support.
- Remote Docker, Kubernetes, and plugin executor forms.

## Related artifacts

- [System design](../system-design/ssh-setup-flow.md)
- [Implementation plan](../../../plans/ssh-setup-flow/plan.md)
