---
status: draft
system: platform
created: 2026-12-29
requirements:
  - REQ-PLATFORM-UNREADABLE-JOURNAL-001
---

# Unreadable journal recovery design

Platform owns this path across agentctl and the backend. The
[requirement](../requirements/unreadable-journal-resume.md) narrows the
fail-closed rule of [durable delivery](durable-agent-delivery.md) for one
explicit user action. See the
[decision](../../../decisions/2026-12-29-set-aside-unreadable-journal.md).

## Requirement mapping

| REQ-PLATFORM-UNREADABLE-JOURNAL-001 | Responsibility |
| --- | --- |
| .1, .2 | [Admission](#admission) |
| .3, .7 | [Setting the file aside](#setting-the-file-aside) |
| .4, .5 | [Settlement and notice](#settlement-and-notice) |
| .6 | [Interrupted recovery](#interrupted-recovery) |

## Current behavior

Without this path, `process.Manager` keeps the journal open failure and the
instance manager refuses to create the instance.
`journal.classifyOpenFailure` already separates a damaged file from a lock,
permission or newer-version failure.

## Admission

Only an explicit Resume can set a journal aside. agentctl refuses instance
creation when the stored journal is damaged, and the backend recognizes that
refusal as a typed launch error. Automatic opening, startup recovery rounds and
restart record the failure with the cause `delivery_record_damaged` and keep the
file. The owner check is the one
[ACP-first recovery](acp-first-delivery-recovery.md) uses.

On an explicit Resume, the refused launch is internal: the backend records the
damaged stream (`<incarnation>:g<generation>`) on the session and launches once
more in the same request.

## Setting the file aside

The second launch carries a set-aside ID, derived from the damaged stream, on
instance creation. There is no separate agentctl operation or capability. When
the stored open reason is `corrupt`, agentctl:

1. Renames the file to `<name>.unreadable-<ID>` in the same directory and syncs
   the directory. It never overwrites an existing target.
2. Writes the initialization marker again and opens a new journal.

If a crash leaves the preserved copy and no journal, a later start with the same
ID finishes the replacement, although the open failure is not `corrupt`.

Other open failures change nothing. An older agentctl ignores the ID, refuses
the instance again, and the block remains.

## Settlement and notice

The launch requests a successor harness generation, which gives a new durable
stream identity, and requires the successor to load the native conversation
saved by the previous generation. It sends no prompt.

After the successor generation is committed, the backend:

- settles unsettled submissions as `interrupted_unknown` and marks their user
  messages `interrupted`;
- resolves the delivery recovery blocks and settles the recovery record;
- adds one notice with an ID derived from the damaged stream;
- clears the damage marker.

Queue Auto-run is turned off before the second launch when the queue is not
empty, so the user releases queued instructions.

The backend transcript already holds everything it had projected. Output that
existed only in the damaged file is not shown. The agent's own history can
still contain it, which is what the notice says.

## Interrupted recovery

The damage marker is saved before the second launch and cleared last. Every
step is repeatable: the rename finds its target, settled rows do not change and
the notice ID does not change. After a restart nothing resumes by itself. The
next explicit Resume continues from the marker, or only finishes the settlement
when the successor generation is already committed.

## Observability

A failed finishing step logs the session, stream and error. Do not log paths or
payloads. Add no session identifier to metric labels.

## Failure

A failed rename or open leaves the block in place with the typed cause. The
file is never removed. Delete of the session removes retained copies with the
rest of the journal directory.
