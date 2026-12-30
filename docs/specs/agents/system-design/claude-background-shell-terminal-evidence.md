---
status: current
system: agents
requirements:
  - REQ-AGENTS-BACKGROUND-WORK-002
  - REQ-AGENTS-BACKGROUND-WORK-003
  - REQ-AGENTS-BACKGROUND-WORK-005
  - REQ-AGENTS-BACKGROUND-WORK-010
  - REQ-AGENTS-CLAUDE-BACKGROUND-JOBS-001
---

# Claude background shell termination evidence

## Ownership and scope

Agents owns provider workload identity and termination evidence. This design
extends the [shared background-work design](background-work.md). Task persistence
and desktop/phone selectors consume its existing normalized observations.

| Requirement | Design boundary |
| --- | --- |
| REQ-AGENTS-BACKGROUND-WORK-002 | Exact shell identity, duplicate handling, retained history |
| REQ-AGENTS-BACKGROUND-WORK-003 | Targeted Stop through ACP v2 terminal cancellation |
| REQ-AGENTS-BACKGROUND-WORK-005 | Shared running count and History selection |
| REQ-AGENTS-BACKGROUND-WORK-010 | Claude terminal evidence and conservative fallback |
| REQ-AGENTS-CLAUDE-BACKGROUND-JOBS-001 | Exact terminal match, job names and targeted Stop |

## Verified provider behavior

Official `@agentclientprotocol/claude-agent-acp` 0.97.0 retains a display terminal
after a Bash command detaches. Its `withRunningTerminal` helper suppresses the
launch result's terminal exit. Its `endBackgroundTerminal` sends a separate
`tool_call_update` when the command's task ends. This update names the original
`toolCallId` and repeats that ID as `_meta.terminal_exit.terminal_id`.
Both `exit_code` and `signal` can be null. Null proves no outcome. A non-null
signal proves the command was terminated by that signal and still carries no
exit code.

The managed 0.107.0 release uses the same launch suppression and reports the
same null-code exit from `SessionBackgroundWork.taskEnded` on ACP v1. The
managed 0.109.0 release retains that contract, and the 0.113.0 release
installed by runtime updates emits the same ACP v1 launch sentence and
`terminal_exit` envelope. Runtime updates install new bridge releases several
times a week, ahead of the managed pin, so an exact-version list silently turns
these features off. Qualification therefore uses a version floor. The
managed-default regression exercises the version returned by
`agents.DefaultManagedNPMRuntimeVersion`.

The inspected 0.81.2 bridge emits terminal-exit metadata with the launch result
and has no equivalent retained-terminal path. The same metadata name therefore
does not establish detached-command termination across all bridge versions.

The [rejected async-task proposal](../../../decisions/2026-11-01-claude-async-task-lifecycle-capability.md)
remains rejected. This design consumes existing `tool_call_update` metadata.
It does not advertise `asyncTasks`, decode unknown SDK union variants, or add
task-notification turns. The pinned Go SDK already preserves this metadata.

## Recognition boundary

Keep recognition in a Claude dialect helper beside
`dialect_claude_prompt_suggestions.go`. The adapter supplies immutable connected
agent information, the current tool update, and its tracked shell payload.

For null-code termination, require all of these conditions:

1. The configured provider uses the Claude dialect.
2. Initialize identifies the official bridge name and a qualified release:
   exactly `0.97.0`, or a stable SemVer release at or above `0.107.0`.
   Releases `0.98.0` through `0.106.x`, pre-releases, and unparseable versions
   are unverified and retain the existing fallback.
3. The payload belongs to an already recognized detached shell in this session.
4. The terminal envelope is an object with a nonempty `terminal_id` equal to the
   current `toolCallId`. The bridge uses this same ID for its display terminal.
5. The envelope has a null `exit_code` and a valid `signal` field: null or a
   nonempty string. Invalid non-null exit-code types or malformed signal values
   do not qualify as unknown-outcome evidence.

The verified version also handles a fast command whose terminal exit accompanies
the launch result: that bridge suppresses the exit while the command remains live.
Keep the existing numeric-exit path for other providers and older bridges.
Missing agent information, foreign providers, mismatched IDs, malformed envelopes,
and unbound tools establish no new termination evidence. Do not settle the
oldest row or infer completion from silence or output text.

Version qualification uses existing `Adapter.agentInfo`. It adds no operator
configuration or feature flag. The floor is safe for later releases because
every other recognition condition stays structural: a release that changes the
launch sentence or the terminal envelope yields no evidence, so the job keeps
its open-until-process-end fallback rather than settling incorrectly. Raise the
floor or exclude a release only when inspected source contradicts this
contract. The Claude Monitor evidence gate uses separate bridge and native version floors. Model
names, including Opus, do not participate.

## Adapter and durable projection

`convertToolCallResultUpdateForGeneration` applies recognized evidence under its
existing tool-state lock. It marks `BackgroundWorkPayload.Ended`, retires the
matching active tool, and emits a terminal tool update for existing accounting.
The tool invocation can be complete while its workload outcome remains unknown.
For the verified bridge, a detached-shell binding remains tracked after the
foreground prompt ends, so a later tool-scoped terminal frame can still settle
the exact job. The typed terminal observation also retires the session's
execution-scoped background-accounting registration for that tool call; a live
sibling or successor execution is unaffected. Unverified providers keep their
prompt-end settlement path.

Attach an existing `streams.WorkloadRunObservation` through
`AgentEvent.BackgroundWork` for the same workload and source call. A null code
maps to `RunStateEnded` with `ExitCode=nil`. A reported numeric code retains its
actual success or failure and code. Do not convert null to zero. Preserve the
adapter's existing work/run identity and capability declaration. Use observation
time for `FinishedAt` when the provider supplies no timestamp.

`recordBackgroundWorkObservationFromToolPayload` already prefers this typed
observation. Use that path so `buildObservationFromNormalized` does not map the
unknown outcome to `completed`. Preserve the committed projection's revision and
origin association before publishing the existing session websocket update.
No schema, DTO, public event, or alternate persistence path is necessary.

Duplicate terminal evidence must not recreate active tool state or another
workload. Existing terminal monotonicity rejects delayed nonterminal reopening.
A terminal frame without its session's launch binding cannot settle another
job. No event creates a prompt, changes a successor turn, or emits root completion.

### Exit delivery after turn cancellation

Chat Stop sends `session/cancel` to the current Claude bridge before it waits
for notification processing. The bridge can report a detached shell's exit on
the same connection after that request. Stop queues a FIFO cleanup barrier
behind notifications already accepted from ACP, so a queued completed launch
can establish its binding before the remaining tool calls are swept. The wait
for this barrier is bounded by the caller's deadline and a short timeout; if
the wait expires, the cleanup remains queued and still runs at the barrier.
Pending Bash and foreground calls receive ordinary cancellation from that
cleanup.
When the qualified bridge confirms a detached launch, the adapter fills the
existing workload ID with the launch tool-call ID. The durable row already
uses that same ID. The cancel sweep keeps that entry in `activeToolCalls` for
the current native session. A pending Bash request remains eligible for the
ordinary cancel sweep, and its unconfirmed workload is ended by cancellation.
The cancellation event carries an explicit `RunStateEnded` workload
observation so projection does not infer `completed` from the normalized
payload's ended marker.

The existing exit handler consumes the entry on a terminal frame for the
same native session and launch call. Native session replacement drops the
old shell entries at the binding boundary. Tool starts and updates from an
outgoing qualified Claude native session are rejected before payload shape or
metadata can affect the current binding, including frames that omit shell
metadata. This protects a reused tool-call ID from late old-session frames.
Adapter close ends their lifetime.

See the [turn cancellation fix plan](../../../plans/claude-shell-exit-after-cancel/plan.md).

## Existing desktop and phone behavior

The existing shared running selector excludes `ended` rows. The chip decreases
from two jobs to one when the first job ends. It disappears after the second.
History retains both rows with unavailable outcomes and null exit codes.

Reuse the shipped desktop overview/detail tabs and phone full-height overview.
No component, navigation, layout, copy, or localization change is required.
Preserve an open detail, selection, search, and the composer draft during updates.
If the last job leaves an open summary, use existing dismissal and focus behavior.

## Recovery and rollout limits

Already consumed null-exit frames cannot repair stored rows automatically after
deployment. This package adds no transcript scan, raw-log replay, or database
backfill. Existing verified owning-process termination remains the fallback for
historical stale rows and unsupported bridge versions. A reload alone cannot
repair a persisted `running` record.

## Verification

Use sanitized frames from the [0.97.0 repair](../../../plans/claude-background-terminal-exit/plan.md)
and the [managed-bridge repair](../../../plans/claude-background-job-settlement/plan.md).
Adapter cases cover delayed null exit, numeric exit, fast completion, legacy
launch exit, foreign or malformed evidence, duplicate exit, and late launch
replay. Use two simultaneous jobs to prove exact settlement.

An integration test carries the adapter event through the existing durable
projection and publication path. It asserts `ended`, no exit code, preserved
identity, and no duplicate or root completion. Desktop and mobile browser tests
use a mock bridge with the verified initialize tuple and captured wire shape.
They assert persisted state before checking the count, History, and draft.
The fixture identity is test-owned and restored after the scenario. Production
code must not bypass the evidence rule for the mock provider.

## Reconciling shell identities (002.2 and 010.6)

For the [Claude notification repair](../../../plans/acp-policy-warning/plan.md),
resolve the launch fallback ID and the provider shell ID to one job before
recording observations. Require a verified Claude shell, the same native and
Kandev session, launch call and origin, and compatible run identity. A missing
run ID is acceptable only for a unique matching launch. Never join arbitrary
provider IDs by suffix, command text or time.

Reuse the launch identity for output and completion. For retained duplicate
rows, reconcile the exact pair on session recovery through the existing
revision-checked writer. Preserve terminal evidence, output, history and
references. Expose one job in snapshots and live updates, including the retired
provider identity in a replacement publication so connected pages remove the
duplicate row. A rejected merge or rekey keeps the provider identity; a
concurrent completion revalidates the canonical row before reusing it. Do not
invent a status code, delete history or let a delayed launch reopen a terminal
job. Ambiguous pairs stay separate. Job accounting has no turn-settlement authority.

Persist source provenance with recorded workloads. Read-time recovery repairs
only an exact unclassified legacy pair and requires positive identity evidence:
encoded IDs that decode to the same native session, a provider `shell:` entity
distinct from the non-shell launch call, exact source-call equality, and the
verified Claude capability attribution. That attribution is either the
streaming bridge split or the production inspection-only launch paired with a
snapshot provider whose terminal entity equals the launch call after `shell:`.
Missing or malformed IDs, foreign capabilities, mismatched terminal siblings,
duplicate providers and observations from an unverified, foreign, ambiguous or
unrelated source remain separate across reads and restarts without losing
unrelated rows. A repaired legacy pair becomes verified so delayed replays stay
idempotent and readback cannot select it again.

### Exact terminal match

The ACP v2 bridge names a command's terminal after its launch call. An exact
match means a verified Claude shell update with entity `shell:<call>`, source
call `<call>`, and the same native and Kandev session as launch `<call>`.
For an exact match the launch row owns the origin turn. The update's origin can
be empty or name another turn, because turns that Claude starts itself carry no
prompt generation and the orchestrator falls back to the active turn. That
fallback does not reject the match and never replaces the launch origin. Run
compatibility checks still apply. All other pairs keep the origin rule above.

Read-time recovery also accepts a pair where both rows are Claude-verified and
match exactly. It keeps the single-provider rule, the revision-checked writer
and terminal precedence. No migration is needed.

## Job names (Claude jobs 001.2)

The ACP v2 projection reads `description` from the bound launch call's merged
raw input. It becomes the observation title; `Command` keeps the full command.
A later verified update whose title only repeats the command does not replace
a stored description. The `Terminal` placeholder written before terminal
evidence arrives is not a description, so the command replaces it and pair
merges prefer a real title. Do not change the transcript's tool-call payload.

## Targeted Stop

The ACP v2 terminal projection retains `capabilities.cancel`. While it is
present and the job is listed, declare the shared `stop` action as available.
After withdrawal, declare it unavailable. An absent capabilities field keeps the
previous value; null clears it. A newer nonempty action declaration replaces the
stored one, so withdrawal reaches the persisted row.

The ACP v2 adapter implements the optional `BackgroundWorkProvider`. It maps
the persisted launch ID or the `shell:` ID to one tracked terminal in the
attached native session, rechecks current list membership, running state and
the capability, and sends `terminal/cancel` with `sessionId` and `terminalId`.
Unknown, delisted, ended or uncancellable jobs are rejected before dispatch.
An empty success response acknowledges the request only; the later terminal
exit settles the job. A timeout or lost connection is uncertain. Desktop and
phone details show uncertain Stop feedback separately from a rejected Stop and
keep the control usable. Never fall back to `session/cancel` or a host process
ID. ACP v1 sessions declare no Stop action.

The typed request belongs in the v2 client of `kdlbs/acp-go-sdk`, under the
[wire boundary](acp-v2-preview.md#go-wire-boundary). See the
[repair plan](../../../plans/claude-background-job-identity/plan.md).

## Failed launches (Claude jobs 001.4)

An explicit ACP v2 failure of a recognized detached Bash launch is evidence
that the launch failed. In `setToolEvent`, mark that shell's background work
ended before retaining the payload snapshot. Keep the error status, launch
identity and capabilities. The orchestrator projects the same call as failed
with a finish time. No terminal exit or synthetic exit code is needed.
A successful launch, missing status or denial text alone gives no such evidence.
Existing terminal evidence retains precedence.

## Exit before listing (002.2 and 010.6)

The ACP v2 bridge can report a short command's exit before the launch call
completes. It then never adds that terminal to `state_update.background`. The
launch call has already created the job, so its exit must settle that job
without waiting for a list entry.

In `projectBackgroundEntityUpdate`, a terminal update with an exit status and
no background record creates one when all of these conditions hold:

1. The configured agent is Claude.
2. The terminal is bound to a launch call in the same native session.
3. The retained payload of that call is a detached shell that has not ended.

Create the record as unlisted through `projectBackgroundRecord`, so it keeps
the launch origin, name, output and unavailable outcome. It never counts as
active. Exact terminal matching resolves it to the launch row, and existing
terminal precedence rejects the later launch completion. Repeated exits change
nothing. Foreground commands, unbound terminals, other providers and replayed
frames keep their current behavior. An empty background list alone still
settles nothing. See the
[repair plan](../../../plans/claude-exit-before-listing/plan.md).
