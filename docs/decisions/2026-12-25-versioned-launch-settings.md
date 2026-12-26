# ADR-2026-12-25-versioned-launch-settings: Version saved launch settings and drop unavailable values

**Status:** accepted
**Date:** 2026-12-25
**Area:** backend, protocol

## Context

Saved launch settings are JSON values in task and session metadata. They outlive
the Kandev and agent versions that produced them. Issues #6147 and #6179 came
from replaying a value in a form that the connected agent no longer accepted.

Kandev controls the record format. Agents control their options, and release
almost daily. Only a connected agent can say which values it offers.

## Decision

- Saved settings carry a format version, stamped during JSON encoding. A missing
  version means format 0. Migrations run in memory when a record is loaded.
- Each format has a frozen sample, and a test ties the encoded shape to it.
- Compare saved option values with the choices the connected agent offers. Do not
  record or compare agent versions.
- A verifiably unavailable option value is skipped and removed from the session.
  The session continues with the agent's value and one muted chat line.
- This refines the
  [context reset decision](2026-08-18-context-reset-preserves-runtime-configuration.md):
  an unavailable value is not a restoration failure. A refused model, mode or
  offered option value still fails the reset.

## Consequences

- Agent updates need no Kandev change unless they rename an equivalent value.
- A task can continue with a different option value than the user chose.
- A format change needs a version, a migration and a sample in the same PR.
- Format 1 only adds a field, so earlier releases can read it. A record from a
  newer format is read on a best-effort basis, and the next write replaces it.

## Alternatives Considered

- **Stop the launch and ask the user**, as issue #6180 proposes. Rejected: the
  case is rare, unattended workflows would block, and it needs a recovery UI.
  Permission modes already stop when they cannot be confirmed.
- **Record the agent and protocol version.** Rejected: agents update almost
  daily, and the version does not show which values are offered.
- **Skip the value but keep it saved.** Rejected: every later start and reset
  would repeat the check and the message.
- **Rewrite all rows at startup.** Rejected: agent values cannot be checked
  before the agent connects.
