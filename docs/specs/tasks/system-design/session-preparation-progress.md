---
status: current
system: tasks
requirements:
  - REQ-TASKS-SESSION-PREPARATION-PROGRESS-001
created: 2026-12-23
owners:
  - kandev
---
# Session preparation progress

## Attempt ownership (REQ-TASKS-SESSION-PREPARATION-PROGRESS-001, criterion 1)

Allocate the existing preparation ID and start time at admitted launch or
resume in `orchestrator/executor`, before repository resolution. Pass the
same attempt and recorded steps into lifecycle's progress recorder; offset
later steps rather than restarting numbering. Keep repository observation live
through lifecycle handoff; taking ownership must not close progress recording.
Publish `executor.prepare.progress` before blocking work, including actual
clone or refresh inside `repoclone`. Begin the worktree-creation stage only
after deferred refresh and reuse checks finish; a reused worktree must not
appear to be actively created. Reuse existing environment and agent steps.
Do not label a queued task as launching or invent transfers for remote
executors. Preserve existing completion semantics and use actual process
startup status if environment completion precedes agent start.

## Transfer and replay (criterion 2)

For observed clone calls request `--progress` without changing filters,
timeouts, credential cleanup or subprocess admission. Drain stderr as bounded
CR/LF records, including partial writes. Preserve a bounded tail of non-progress
stderr in the credential-redacted clone error path; never send raw diagnostics
to the status event. Parse only Git receiving-object records under a stable
command locale.
Validate percent (0-100) and finite nonnegative sizes, converting known
binary units to bytes. Drop unknown output. Coalesce updates per attempt and
step at most four times per second, flushing the last sample before transition.
Never forward raw lines. The operation's caller owns cancellation; observers
cannot cancel it. A waiter on the clone lock reports its own eventual operation.

Extend `PrepareProgressEventPayload` and gateway projection with optional
stage, sequence and measurements. Store only the latest safe stage and
sequence alongside `prepare_attempt` on stage change, not every sample.
Hydrate via `session-environment-sync.ts`; merge with live updates by attempt
time, ID and sequence. An older snapshot cannot erase newer measurements.
Existing payloads without metrics still render.

## Terminal states and presentation (criteria 1-3)

Persist `prepare_result` before marking `prepare_attempt` finished. If outcome
persistence fails, leave the attempt marker unfinished; a matching result or
authoritative ready/terminal session state supersedes a restored running stage.
Hide the stale running step and do not infer a stage-specific failure from its
marker after it is superseded.
Settle every pre-lifecycle failure or cancellation once through the existing
completion path; after handoff lifecycle owns settlement. Keep nonfatal fetch
warnings nonfatal. Terminal state dominates late events, including after
reconnect; a new attempt resets samples. Use bounded failure categories
for authentication, unsupported on-demand filtering, transfer and setup, not
raw stderr, URLs or secrets. Unsupported filtering gives recovery guidance to
switch the repository to Standard download mode.

Reuse `use-processed-messages.ts` and `PrepareProgress` in task chat even
when empty. Show localized stage text and optional transfer values inline,
wrapping measurements below the stage on phones. Keep the existing details
disclosure and chat scroll owner. Announce stage changes politely, not every
sample. Preserve Quick Chat filtering and existing retry actions.
