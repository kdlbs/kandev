---
status: current
system: agents
requirements:
  - REQ-AGENTS-WAKEUP-HOLD-001
  - REQ-AGENTS-WAKEUP-HOLD-002
  - REQ-AGENTS-WAKEUP-HOLD-003
  - REQ-AGENTS-WAKEUP-HOLD-004
---

# Wakeup hold system design

## Purpose and boundaries

The hold is one session-level policy enforced in the shared lifecycle manager.
Adapters translate provider facts and can add an earlier native block. No
service, handler or React component branches on an agent name.

[Background work](background-work.md) keeps job identity and storage.
[Turn settlement](../../tasks/system-design/session-turn-settlement.md) keeps
interruption of agent-started turns. The
[decision](../../../decisions/2026-12-24-wakeup-hold-after-stop.md) records the
alternatives.

## Requirement mapping

| Requirement | Design section |
| --- | --- |
| REQ-AGENTS-WAKEUP-HOLD-001 | Hold record; Creating and ending a hold; Native block; Restart |
| REQ-AGENTS-WAKEUP-HOLD-002 | Wakeup guard; Resuming; Failure |
| REQ-AGENTS-WAKEUP-HOLD-003 | Surviving commands |
| REQ-AGENTS-WAKEUP-HOLD-004 | Client projection |

## Evidence

A live probe of Copilot CLI 1.0.129 on 2026-12-24 found:

- Cancelling a prompted turn returns `cancelled` at once. A shell started by that
  turn survives and wakes the agent when it exits.
- Killing only that shell also wakes the agent, with exit code 143. The hold must
  therefore exist before a command is ended.
- Cancelling an agent-started turn has no effect.
- The shell has its own process group. Closing agent stdin ended both processes.
  Killing the agent's group left the shell running.

ACP has no standard message for background work or for refusing a wakeup, so the
common rule cannot depend on either.

## Hold record

Store one `wakeup_hold` value in session metadata through the existing
conditional metadata writes (`SetSessionMetadataKeyIfAbsent`,
`SetSessionMetadataKeyIfJSONValue`). No table is needed: a session has at most one
hold and its history has no consumer.

| Field | Meaning |
| --- | --- |
| `revision` | New opaque ID per hold. Every change compares it. |
| `turn_id`, `turn_started_at` | The stopped turn |
| `state` | `arming`, `held` or `blocked` |
| `blocked` | Time, cause (`background_work`, `scheduled_prompt` or `unknown`), latest finished `work_id`, title and exit code if known, first tool title if one started, whether buffered events had a gap, and `resumable` |

Absence means no hold. For sessions stored by an earlier version, read
`opencode_wakeups` with mode `paused` as `held` when its stop is still the
session's `LatestManualStop`. Writes use only the new key.

Publish changes through the existing `session.state_changed` metadata path.

## Creating and ending a hold

`runExplicitCancellationOwned` owns creation because only
`cancellationKindExplicit` represents a user's Stop.

1. After the idle check, write `arming` and arm the lifecycle guard. This precedes
   `session/cancel`, because cancellation itself can end a job.
2. Run the existing cancellation. The guard ignores the turn being stopped.
3. In `finishCancelledAgentTurn`, change the matching revision to `held`.
4. If cancellation fails, remove the matching revision and disarm the guard.

Stop retains its configured `on_turn_complete` behavior, including the
user-cancellation signal-gate bypass, terminal transitions and destination
auto-start. The hold gates background-result and scheduled-prompt continuations,
not the user's own Stop.

Prompt admission ends the hold. The lifecycle manager disarms the guard in the
same critical section that reserves the prompt generation. Persisted removal
follows accepted dispatch. A definite rejection arms the guard again with the same
revision. An uncertain dispatch follows existing delivery recovery and stays
disarmed, because the agent may own the prompt.

Replace `openCodeWakeupsHoldQueue` with a check of the common record. All other
Kandev prompt paths, including workflow and peer messages, are accepted prompts.

A new user message that must queue also releases the hold revision it observed on
arrival, after its admission commits and only while Auto-run is ON. The
[queue pause design](../../ui/system-design/message-queue-stop-pause.md#wakeup-hold)
owns that step. Other queue writers leave the hold in place.

Allow wakeups removes a `held` revision without sending a prompt. It is not
offered in `blocked`, where the process is stopped and nothing can wake.

## Wakeup guard

`recordActivity` in `manager_events.go` is where turn content for a `Ready`
execution changes it to `Running`. Every managed agent passes through it. Before
that change, a held execution calls the guard. Only events that would start an
agent turn reach it:

- The hold stores the stopped prompt generation and turn identity. Output
  attributed to that turn is projected as history on the stopped turn, without
  activity, status changes or a new turn. Unowned output while the hold is
  `arming` follows the same history-only path.
- Output for the active dispatched generation passes through when it is bound
  to a different turn than the stopped turn. Compare the bound turn identity as
  well as the active generation; prompt generation counters can restart after
  process replacement.
- Unowned generation-zero output while `held` or `blocked` is a wakeup and is
  never projected into chat. Other uncertain turn content is blocked.
- Settled updates resolved by `resolveSettledToolUpdate` are late output.
- Events whose parent call belongs to a known background child are child output.
- Without a hold, retained events preserve the existing projection behavior
  across process epochs and startup attempts.

The guard must run before publication and before `handleAgentEventState`, so that
blocked wakeups create no transcript, turn or workflow effect. It claims the
wakeup once, buffers that execution's events, and starts a manager-owned operation.
The event path never waits for the process. Reuse the buffering pattern of idle suspension
(`bufferIdleSuspensionEvent`), with a limit of 256 events. On overflow keep the
first events and record a gap.

For durable delivery, evaluate the guard before canonical conversation projection.
A blocked event still advances the durable inbox and its acknowledgement, but it
must not create a transcript message or delivery turn. Replayed retained events use
the same pre-projection guard.

The operation retires the agent process through the shared retirement path from
[turn settlement](../../tasks/system-design/session-turn-settlement.md). It holds
`remoteInstanceLifecycleMu`, rechecks execution and hold ownership, stops the
process and confirms exit. On success it discards the buffer, keeps the execution
`Ready`, writes `blocked` and logs the discarded event count. Job outcomes found
in buffered events are applied to background work first.

For an agent-started wakeup, the cause is the most recent workload of the session
that ended after the stopped turn. This is a correlation, so the alert calls it
the latest finished job and not the reason. Without one, the cause is unknown.
A skipped scheduled prompt is identified as a scheduled wakeup, not as a finished
job.

## Native block

Extend the existing `wakeups` control on the adapter to every ACP transport.
Setting it is best effort and never replaces the guard.

| Provider | Native behavior | Guard |
| --- | --- | --- |
| OpenCode with a verified plugin | Existing `AutomaticControl` pause blocks model and tool calls | Backstop |
| Claude ACP | `fireWakeup` does not inject a scheduled prompt while held | Required for job results |
| Copilot, custom and other ACP agents | None | Required |
| ACP v2 and Codex app-server | None unless the adapter proves one | Required |
| Terminal passthrough | Not covered | Not armed |

A skipped scheduled prompt produces one normalized blocked-wakeup report with its
schedule as the cause. The process stays running, because no turn started. Native
state is set again after an adapter reconnects.

OpenCode's plugin can absorb a wakeup without visible output. The session then
remains `held`, and the finished job is visible in background history.

## Resuming

A `blocked` session uses the shared retired-agent resume before any dispatch. It
restarts the agent process in the retained workspace and loads the stored native
conversation. Prompt admission waits for an unfinished retirement.

An agent with `NativeSessionResume: false` uses the existing new-conversation path.
`resumable` carries that fact to the alert.

Resume agent calls the server with the hold revision. The server builds one
ordinary user-visible message from the stored fields and sends it through
`PromptTask`. The message is data for the agent, so it is English and contains only
the job title, outcome and any started tool title. Text from providers is bounded
and quoted. The revision makes the action idempotent.
For a skipped scheduled prompt, the message identifies the scheduled wakeup
instead of describing a finished job.

## Surviving commands

Extend `process/probe` with a list operation beside `ProbeBackgroundWorkloads`.
From one process snapshot, return process groups that satisfy all conditions:

- The leader descends from the live agent, matches a PID/start-datum/group identity
  recorded as agent-owned during an earlier list or pre-stop snapshot, or carries
  this process manager's `KANDEV_PROVIDER_WORKLOAD_ID` where the platform can read it.
- The leader started at or after `turn_started_at`, and its group differs from
  the agent and agentctl groups.
- `KANDEV_SESSION_ID` is not ownership evidence; user terminals can carry it too.
  This applies only to process-group listing and Stop; `ProbeBackgroundWorkloads`
  keeps its Linux session-ID orphan attribution and remains descendant-only on
  macOS.
- An unreadable or mismatched provider marker skips that process. An unreadable
  candidate makes the inventory `unknown`, but does not hide other verified rows.

Immediately before closing agent stdin, agentctl takes one best-effort process
snapshot. It applies the agent-group, agentctl-group and configured-MCP
exclusions, but not the turn-start filter. The snapshot cannot fail or hold up
the stop path. Keep each captured leader's PID, OS start datum, process-group
ID, members, commands, start time and the agent's group in manager memory. A
new agent process clears this inventory.

While the agent is live, list from one process-table snapshot and retain the
verified identities. After an intentional stop, refresh the process table and
return only captured groups whose original leader still matches by PID, OS
start datum and group ID and started no earlier than `turn_started_at`. Their
status is `unknown`, because a command may have started between capture and exit.
A crash, agentctl restart or unavailable
pre-stop snapshot returns `unknown` with no rows. On macOS, system binaries
such as `/bin/zsh` and `/bin/sleep` may hide their environment; a command that
reparented before any capture and has an unreadable marker is not listed.

Keep the agent's helpers and configured MCP servers excluded. Also exclude any
group that contains a configured MCP command, because an agent can restart one
during a turn.

Inspect command lines only for listed-group members and their live agent
descendant ancestry. Match configured `npx`, `npm exec`, and `npm x` launches
after normalizing title-rewritten argv and supported `--yes` flags. Also match
interpreter-launched configured scripts through `argv[1]`. An exact launcher
excludes all descendants, including descendants in separate process groups. If
the launcher has exited, a cache executable matching the configured package's
unscoped binary name after stripping a version is excluded and makes the
inventory unknown. Other orphaned `_npx` cache processes are also excluded and
make the inventory unknown while an npx or npm-exec MCP server is configured,
because a package may expose a binary under another name. An unreadable process
that could be a launcher for a listed group also makes the inventory unknown
and excludes that affected group; unreadable descendants unrelated to any
listed group do not change inventory completeness.

agentctl assigns a stable opaque handle to each process identity; the PID never
leaves agentctl. The response carries the handle, start time and a bounded
command. Command text follows the redaction rules for tool commands.

Match a group to an open shell workload only when exactly one group contains
that workload's exact command and meets its start-time lower bound. For a
workload whose `origin_turn_id` equals the stopped turn ID, use
`turn_started_at`; the provider's workload timestamp can follow process
creation. For other workloads, use their own start time and skip the candidate
when that time is absent. A matched row gains Stop. An unmatched group appears
as a shell workload with command and no output. Ambiguous matches add no
control. List when the hold is set and on view open or refresh; there is no new
polling loop.

Stop command uses the existing authorized, receipted `stop` action. agentctl
revalidates the handle and leader PID, OS start datum and group against the
recorded ownership proof before each signal. It sends SIGTERM and, after the
existing process grace period, SIGKILL. It reports success only when the group is
empty. The action is rejected unless the session is `held`, `blocked` or
unprompted with an armed guard. Unsupported process tables report `unknown`,
and the view shows the inspection notice alongside any verified rows.

## Client projection

In `ChatStatusBar`, the session-keyed `SessionBackgroundWork` owns the
`useBackgroundWork` subscription. Render `WakeupHoldControl` alongside the job
summary for an active session detail. Pass the same
`runningWorkloads.length > 0` used for the job count. This includes verified
commands projected as running. History, waiting or unknown rows, a generic
process indicator and an empty initial read cannot establish running work.

Read `wakeup_hold` from session metadata as before. No hold or an arming hold
renders nothing. Apply the job condition only to the held branch. Recompute on
session changes, initial load and subsequent updates, without another fetch or
a snapshot at Stop. At zero, unmount the held control and its overlay without
dispatching Allow, changing the draft or ending the hold. A later running
row mounts a closed control.

Track focus on the trigger and the portalled popover. In the still-mounted
control for the same held revision, handle a positive-to-zero count change in
a layout effect. If either surface owned desktop focus at removal and focus
has not moved elsewhere, call `onRequestComposerFocus` once. The existing
hold-end cleanup cannot detect this transition because metadata stays held.
Keep hold-end handling separate. Never transfer focus on session switches,
inactive details, unrelated unmounts or touch dismissal. Release drawer locks
so an explicit tap can focus the editor.

- `held` with running work: one status item with the shared composer status style and an amber
  label. It opens a popover with a fine pointer, or a bottom drawer on phone and
  coarse pointers. Both hold the explanation, Allow wakeups and any action
  failure, so no path depends on hover. The row stays quiet because sending a
  message already ends the hold.
- `blocked` at any job count: compact neutral banner in a dedicated full-width row above status actions, with Resume agent, Details and Close.

The alert is inline because it explains the state of the composer below it. A modal
would block the draft. The chat remains the scroll owner.

## Failure

| Failure | Result |
| --- | --- |
| Cancellation fails | Hold removed, existing error shown |
| Exit not confirmed after a wakeup | Hold removed, buffered events replayed in order, session shown as running, notice shown |
| Backend stops during retirement | Startup finds `held`, arms the guard and evaluates retained events |
| Resume fails | Hold and unsent message kept, existing recovery controls shown |
| Metadata write fails after exit | In-memory guard stays armed and the write is retried on the next hold change or restart |

## Restart

The lifecycle manager reads the hold through a small injected reader when it
registers or adopts an execution, before it replays retained events. `arming` is
treated as `held` when the stopped turn is closed, and removed otherwise. Retained
wakeup output is evaluated by the same guard, so a wakeup that began while the
backend was down is stopped and reported. Its tools may already have run.

## Security

Allow wakeups, Resume agent and Stop command require the existing
`ScopeSessionExec` authorization. Process control runs only in the owning
agentctl and only for handles it issued. Provider text is untrusted data.

## Observability

Log hold creation, end, block and failed block with session, execution and
revision. Add `wakeup_holds_total` with the closed outcomes `held`, `released`,
`blocked` and `block_failed`. Command text and IDs are never labels.

## Compact blocked notice and dismissal

For REQ-AGENTS-WAKEUP-HOLD-004, mount the blocked banner outside the wrapping
background-chip group in `chat-status-bar.tsx`. Keep `BackgroundWorkChip` and
its held control in the existing status group, avoiding duplicate blocked
controls. A background count arriving after hydration must not determine the
banner's horizontal position or width.

Use the selected B treatment: pause icon, “Agent stopped”, “Background work
cannot resume it without you.”, Resume agent, Details, and an accessible Close
button. Use existing neutral border/background tokens and a polite status
announcement; reserve destructive styling for an actual action failure.
Details uses the existing popover on fine-pointer desktop and Drawer on phone
or coarse pointers. Reuse `BlockedWakeupDetails`, including scheduled/unknown
causes and any tool that started. Describe the latest finished job as correlation.

Persist only the dismissed hold revision per session in browser local storage,
using the existing safe-storage conventions. Do not write session metadata or
call the wakeup action API on Close. Read dismissal before showing the banner
so reload does not flash it. Catch unavailable storage and keep in-memory
state for the mounted view. Compare the active revision on every projection;
a new revision is never hidden by an earlier dismissal.

A dismissed incident renders a compact Agent stopped status control even at
zero jobs. It opens the same details and Resume action. Keyboard dismissal
returns focus to that control, not the editor. Disable Close during a pending
resume and preserve existing uncertain-result and retry behavior.

On phone the banner has a title/Close row, wrapping explanation, and action
row; use 44px hit areas with compact visible faces. The chat keeps scroll
ownership. Details uses the shipped held-wakeup Drawer as its exemplar, with
safe-area clearance and internal scrolling for long job/tool titles. All copy
uses task translations in every supported locale.
