---
status: current
system: tasks
requirements:
  - REQ-TASKS-SUBTASK-COMPLETION-TRIGGER-001
  - REQ-TASKS-SUBTASK-COMPLETION-TRIGGER-005
---

# Subtask Completion Busy Parent Wake System Design

## Purpose and boundaries

This design covers how a step prompt reaches a parent session that is still in a
turn when `on_children_completed` fires: from an `auto_start_agent` action on the
same step, or from `on_enter: auto_start_agent` after a move. Trigger detection, child-set idempotency, and step transitions follow the
[subtask completion trigger requirements](../requirements/subtask-completion-trigger.md)
and are unchanged.

## Requirement mapping

| Acceptance criteria | Design sections |
| --- | --- |
| `AC-TASKS-SUBTASK-COMPLETION-TRIGGER-001.1` (busy parent failure mode and scenario) | Queue when busy, Step handoff across attempts, Turn ending while queueing, Operation settlement |
| `AC-TASKS-SUBTASK-COMPLETION-TRIGGER-005.1` through `.3` | Move during an active turn |

## Queue when busy

`compileGenericActions` compiles a generic `auto_start_agent` action with
`AutoStartAgentAction{QueueIfBusy: true}`. The engine runs it through
`autoStartAgentCallback`, which honors that flag:

1. When the session is `RUNNING` or `STARTING`, the callback builds the step's
   workflow entry prompt (`buildWorkflowEntryPrompt`) and passes it to
   `autoStartStepPromptWithPromptContext` with `shouldQueueIfBusy`. That is the
   function the `on_enter` auto-start uses: for a running session it queues the
   prompt as a workflow message (`queueAutoStartPromptIfRunning`), merging any
   queued hand-off message and carrying a claimed step handoff as metadata. The
   ordinary queue drain delivers it after the current turn ends.
2. Otherwise the callback launches through `LaunchSession(IntentWorkflowStep)`
   as before. If that launch is refused before the prompt reaches the agent
   because the session is running a turn (`isPromptRejectedAsBusy`: agent
   already running, prompt in progress, or session not promptable), the prompt
   is still owed, so the callback starts over: it queues the prompt if the
   session is now mid-turn, or launches again if that turn has already ended.
   It makes at most `maxBusyAutoStartAttempts` (3) launch attempts, and checks
   for a running turn once more after the last busy rejection. A failure
   after the agent accepted the prompt, such as a stream disconnect or an
   uncertain delivery, is returned unchanged, so a prompt that may already have
   been delivered is never queued or sent again.

The busy queue path retains the direct launch's prompt authorization, task/session
binding, effective profile, and pending-approval checks. Each callback snapshots
one session incarnation and cancellation revision. Queue insertion revalidates them under
the session guard and uses identity-bound queue admission; a busy retry passes
the same identity and revision to prompt admission. Direct launch validates
the original incarnation before constructing the prompt or claiming one-shot
inputs. Input validation and each fallback or handoff claim share the session
guard, including after the post-readiness session reload. The guard is released
before runtime readiness or provider I/O. The captured admission remains present
when a reload returns another task binding; the complete original tuple must
still match before any claim. An acknowledged cancellation
or a replaced incarnation therefore cannot become a fresh launch attempt.

The same captured identity and cancellation revision are checked when a resume
attempt registers under its existing session guard. Cancellation can finish
after prompt input admission but before runtime startup; that stale action must
not register new startup work. Both locally acquired and caller-held registration
guards apply this check. Calls without workflow auto-start admission retain their
existing behavior, and provider work remains outside the registration guard.

A confirmed busy refusal does not authorize terminal-session recovery. A retry
stops when the original session becomes terminal; initial and manual recovery
routes keep their existing policy.

## Step handoff across attempts

A step handoff carry token is claimed once per step entry.
`StartSessionForWorkflowStep` claims it before `promptTask` can refuse the
prompt as busy. The callback therefore creates one `stepHandoffOnce` per
action and passes it in the context, scoped to the task and step
(`withStepHandoffOnce`). `StartSessionForWorkflowStep` claims through it
(`claimStepHandoffTextForLaunch`), and the queue path receives the same once, so
text claimed by a refused launch rides on the retry or on the queued prompt.
Without a scoped once, the launch claims directly as before.

For an empty step prompt, `buildWorkflowEntryPrompt` can claim the initial
task-description fallback before prompt admission. A callback retains the exact
claimed description for its task, step, session, and incarnation across busy
retries and queue fallback. The SQL claim remains single-use; another action or
session incarnation must claim independently.

## Turn ending while queueing

The ready handler that ends a turn settles it and drains the queue under the
session guard. The callback initially reads the session outside that guard.
The turn can end before guarded queue insertion, so the ready handler can
find an empty queue. Insertion releases any guard it acquired before the
callback re-reads the session. When the session is no longer mid-turn, it runs
the guarded queue drain
(`drainQueuedMessageForPromptableSession`), which delivers the prompt once; a
concurrent drain claims the same message at most once. The callback skips this
drain when its caller already holds the session guard, since that caller owns
the turn settlement and its drain. Ownership is session-scoped: a child's held
guard cannot suppress the parent's drain. Dynamic successor launch records the
owning session alongside its existing generic held-guard marker. Resume-attempt
registration clears the generic marker before detached lifecycle work, which
also invalidates the scoped ownership check. When targeting a different session,
the callback clears unowned inherited guard authority before direct launch or
queue-triggered resume, so legacy resume registration acquires the target's
guard rather than inheriting the child's.

## Move during an active turn

`applyEngineTransitionWithCommitResultMode` settles a `RUNNING` or `STARTING`
session to `WAITING_FOR_INPUT` before it launches `processOnEnter`. This is
correct for `on_turn_complete` and `on_agent_error`, where the turn is over. The
external triggers `on_children_completed`, `on_pr_merged` and `on_pr_closed` can
fire in the middle of a turn.

The settlement is skipped, together with its task `REVIEW` write, when all of
these hold:

- the trigger is external;
- `activeTurns` has an entry for the session;
- the session is not passthrough;
- the destination has `on_enter: auto_start_agent`.

`processOnEnter` then sees the `RUNNING` session. `flipStaleRunningToWaiting`
leaves it alone because of the active turn, and `queueAutoStartPromptIfRunning`
queues the prompt.

The kept turn belongs to the source step. The move records it as carried, and
`processOnTurnCompleteViaEngineWithCause` settles its completion without running
the destination's `on_turn_complete`. This covers a turn that ends before
`on_enter` records the destination's owner or queues the prompt, and a queue with
auto-run off. The record is in memory and matches one turn ID.

Without an active turn the settlement runs as before and the prompt is sent
directly.

The turn can end between the active-turn check and the queue insertion. After a
successful non-passthrough `on_enter` auto-start, `processOnEnter` therefore uses
the check described under Turn ending while queueing. `drainIfTurnEnded` becomes
a `Service` method shared by both callers. Its session-scoped guard check and
at-most-once queue claim are unchanged.

A destination that resets context still stops and reconciles the active turn
first, and one that switches profile still follows the source session's end
policy. Both read persisted state under their own guards.

The settlement is unchanged for these cases:

- **WIP-deferred moves.** The task already sits on the destination step without
  admission. Leaving the session `RUNNING` would let the earlier turn's end
  evaluate that step's `on_turn_complete`.
- **Destinations without `auto_start_agent`.** No prompt is queued ahead of
  `on_turn_complete`, so the same early completion would apply.
- **Passthrough sessions.** Their prompts go to PTY stdin, not this queue.

## Operation settlement

A queued prompt is a successful action, so `evaluateChildrenCompleted` returns
the non-transition result and `processOnChildrenCompleted` marks the
children-completed operation applied. A second delivery of the same completed
child set (task state change and terminal step move) finds the operation applied
and does not queue a second prompt.

## Verification boundary

`TestProcessOnChildrenCompleted_QueuesAutoStartWhileParentIsRunning` covers a
running parent receiving two deliveries of the same completion: no direct
prompt, one queued workflow message, the operation applied, and one prompt after
the queue drains. `TestProcessOnChildrenCompleted_DeliversWakeWhenTurnEndsWhileQueueing`
ends the parent's turn between the session read and the queue insert and checks
that the prompt is delivered once and leaves the queue. The
`TestAutoStartAgentCallback_*` tests cover a busy rejection followed by an ended
turn (launched again), by a started turn (queued), a non-busy launch error
(returned, nothing queued), and a handoff claimed by a refused launch (carried
on the queued prompt).

`event_handlers_external_move_busy_test.go` covers moves during an active turn:
each external trigger, a duplicate completion, a turn ending during queue
insertion, a stale running state, and the unchanged cases above.

Review remediation also exercises real `LaunchSession` / `promptTask` busy
rejections, acknowledged cancellation, profile/approval rejection, and a
session-incarnation replacement before insertion. SQLite queue tests check
fallback and handoff retention through queue merging and concurrent duplicate
completion delivery, followed by exactly one consumer dispatch.
