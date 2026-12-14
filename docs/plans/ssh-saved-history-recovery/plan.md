---
created: 2026-12-10
status: implemented
requirements:
  - REQ-AGENTS-HARNESS-SESSION-CONTINUITY-002
system_design:
  - ../../specs/agents/system-design/harness-session-continuity.md
legacy_specs: []
---

# Fix SSH saved history recovery

## Evidence

Ocean ran backend commit `5fbc6dbeeb5050636adeae0957733ca7fe980d08`.
Two explicit `session.recover` requests initialized replacement native
conversations and advanced their existing Kandev sessions from generation 1
to generation 2. Both preserved the original remote workspace. Both returned
`session_restore_required` with `unknown_prompt_outcome` for the action already
requested. The delivery blocks still referred to the generation 1 submissions.

The backend committed each replacement and moved its open blocks to generation
2 in one transaction. Early prompt admission and turn claim accepted the
internal recovery action. The final `prepareAgentDeliverySubmission` callback
still called `checkUnknownPromptAdmission` unconditionally. It rejected the
continuation before the backend could reserve its delivery submission or call
agentctl. The checkpoint became uncertain and block settlement never ran.

At current main `df413f8c7fa501433d2a5f3f2212b53d54224588`, commit `1a1d0f4dd`
already exempts the explicit recovery action from that final check. The original
admission fix belongs in regression coverage. The remaining repair belongs
around the existing attempt, final authorization, and settlement.

Evidence source is `zeval-koi@ed4579b`,
`log/2026-12-09-ocean-task-recovery.md` and its sanitized response records.

## Verification on current main

A temporary service test used SQLite, the supported recovery entry point, and
a mock SSH runtime that advertised durable delivery. It seeded an open
generation 1 block with the existing session incarnation. The first request
launched once, retained the task, session, and SSH workspace at the runtime
boundary, dispatched once, and resolved the carried block in generation 2.
The second identical request returned success after a second launch and a
second history prompt. This isolates the remaining duplicate-admission defect.
The fixture did not connect to SSH or test remote journal persistence.

The existing generation CAS failure and stale-generation admission tests
passed. The focused SQLite continuation and recovery block tests passed.
The temporary reproduction was removed.

## Scope

- Keep the original task ID, session ID, and SSH workspace.
- Check for an existing continuation before building a new prompt or launching.
- Give only the authorized replacement submission the admission exception.
- Settle each exact carried block after durable evidence of continuation delivery.
- Preserve the original submission, independent blocks, and ordinary admission.

The plan covers the backend service used by `session.recover`. It excludes UI
changes, new recovery actions, production deployment, live retries, and direct
database edits.

## Work order

- [x] [Task 01 — Finish authorized SSH continuation once](task-01-finish-ssh-continuation.md)

## Ocean after deployment

Both [Migrate tasks between executors](/t/46bfa820-5a95-4f46-909b-f629edb000ef)
and [Investigate incorrect SSH executor status](/t/342515a4-27b1-4353-bee4-0b3c12412425)
already have generation 2 and a carried generation 1 delivery block.
`WAITING_FOR_INPUT` and an empty error do not establish delivery.
The recorded failure occurred before the continuation reached agentctl.

After deployment and verification of the partial-state path:

1. Open each original session and inspect its current recovery state. Later activity can change the evidence.
2. Select **Continue from saved history** once if it still identifies the same unresolved incident. The backend must verify the saved checkpoint and the generation 2 identity before admission.
3. Check that the session reports continuation and still points to its original SSH workspace. Check the migration task's preserved untracked documents.
4. If ownership or delivery remains uncertain, leave the fence open for diagnosis. The recorded **Retry connection** probes returned `independent_recovery_block` for migration and `stale_recovery` for SSH status.
