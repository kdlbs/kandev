---
status: current
system: ui
created: 2026-09-11
updated: 2026-12-25
owners:
  - kandev
requirements:
  - REQ-UI-AGENT-LAUNCH-PROMPT-COMPOSER-001
  - REQ-UI-AGENT-LAUNCH-PROMPT-COMPOSER-002
---

# Agent launch prompt composer

## Boundary

This design extends the existing UI-owned launch-composer interaction contract.
It owns prompt initialization and user context selection in New Agent and handoff.
Task environment reuse and agent profile eligibility remain owned by their
[task](../../tasks/system-design/additional-session-workspace-reuse.md) and
[agent](../../agents/system-design/profile-recent-use.md) contracts.

## Components

`NewSessionDialog` in `apps/web/components/task/new-session-dialog.tsx` renders
`NewSessionForm` keyed by task, open state, and handoff source/target identity.
The form renders shared `TaskFormInputs` in session mode and reads its current
prompt and attachments through `TaskFormInputsHandle`.

`buildHandoffInitialState` in `handoff-types.ts` returns the target profile and
`contextValue: "blank"`. The source session remains part of `HandoffPreset` and
the form identity; it does not authorize summary generation.
`useSessionProfileSelection` independently preserves the existing compatible
handoff target and fallback behavior.

## Context lifecycle

The form initializes Blank and an empty composer for every fresh opening.
Keep the keyed reset on closing/reopening or changing handoff identity.
Ordinary rerenders and session/profile data hydration preserve the current draft.

Remove `useHandoffAutoSummarize` and its invocation. Mounting the form must not
call `useSessionContextChange`'s returned action. Only `ContextSelect` user
selection invokes that action:

- `blank` clears the composer and prompt-presence state.
- `copy_prompt` inserts the existing initial prompt.
- `summarize:<sessionId>` invokes `useSummarizeSession` for that selected session.

The summary hook reads the selected transcript and calls the existing
`builtin-summarize-session` utility. Opening the form may load session options,
but must not request a transcript for automatic summary generation or execute
the summary utility. There is no stored context preference or migration.

## Composer, launch, and failure behavior

Retain `useSessionPromptController` enhancement delivery and recovery.
`useSessionLaunchSubmit` reads the current shared handle and uses the existing
launch service. Empty-prompt, busy, attachment-upload, and compatible-profile
guards remain in force. Manual summary loading and
`applySummarizeSessionResult` success/failure behavior remain in force, including
Blank recovery and the existing error toast on failure. Broader asynchronous
summary cancellation or stale-result handling is outside this change.

## Launch acceptance

`session.launch` accepts an optional `return_on_accept` boolean. It applies only
to `intent: start`; the New Agent and handoff form sets it for non-passthrough
profiles. Passthrough profiles keep the synchronous response path so terminal
preparation remains visible until the session is ready. Omitting the flag
preserves the existing response timing for every other caller.

`startTask` accepts the launch immediately before
`launchPreparedSessionWithDynamicFallback`. At that point the session row exists,
its created event is published, and attachment, profile, capacity, MCP selection,
and prompt checks have passed. The slow work starts after it. An error before
this point returns through the existing `wsLaunchSession` error mapping. After
it, `handleSessionLaunchFailure` already records failure on the session.

The acceptance response uses the existing shape with `session_id`, the resolved
`agent_profile_id`, `state: CREATED`, and no `agent_execution_id`. A capacity
deferral does not reach acceptance and keeps its current response.

The orchestrator runs the opted-in start in a tracked worker and returns on the
first of acceptance or completion. The worker uses the hub dispatch context, so
a client disconnect does not cancel it. Server shutdown cancels it, and
`Service.Stop` joins it before stopping the scheduler. The worker logs a
post-acceptance error once and never sends a second response.

Acceptance is persisted on the session before the response is sent. The worker
clears that marker when its launch outcome is recorded. After a backend restart,
session status reconciles a marked `CREATED` or `STARTING` session with the
executor inventory: an existing executor record follows normal runtime
recovery; an absent record becomes a failed launch with its prompt retained.
An active in-memory worker remains authoritative, and an unavailable inventory
does not imply that the executor is absent.

An opted-in start also seeds `initial_prompt_preview` through
`withInitialPromptPreview`. The existing chat projection shows that preview until
the persisted user message replaces it, and keeps it when startup fails.

The orchestrator marks the session as launch-pending from acceptance until the
worker ends. The session is active before it has an execution, so recovery paths
must not compete with its launch:

- `task.session.status` reports a launch in progress, with neither resume nor
  workspace restore needed.
- `EnsurePassthroughExecution` returns `ErrSessionWorkspaceNotReady`, and the
  terminal connection keeps waiting for the launch.

`useSessionLaunchSubmit` keeps its await, then activates the session and closes
the dialog. The wait is now bounded by acceptance. Closing before the response
is rejected: it would discard the draft on a validation error and would have no
session to activate.

## Responsive behavior

Desktop session actions and phone session actions open the same `NewSessionDialog`.
The nearest shipped phone exemplar is `mobile-handoff.spec.ts`, using
`SessionPage.openMobileHandoffDialog` through the mobile sessions controls.
This correction changes shared initialization only. It retains the existing
dialog, control order, scroll behavior, and touch presentation. Explicit summary
selection and typed-prompt launch receive desktop and Pixel 5 coverage.
Reuse the existing localized Blank and summary labels.

On phone, an accepted New Agent or handoff launch also closes the sessions sheet
through `onLaunched`, so the active session is visible. Dismissing the dialog
leaves the sheet open.

## Requirement mapping and evidence

| Acceptance criteria | Design boundary | Evidence |
| --- | --- | --- |
| AC-UI-AGENT-LAUNCH-PROMPT-COMPOSER-001.1 through .5 | Shared composer and launch | Existing composer and action tests |
| AC-UI-AGENT-LAUNCH-PROMPT-COMPOSER-001.6 through .8 | Guards and responsive launch | Dialog tests and desktop/mobile session E2E |
| AC-UI-AGENT-LAUNCH-PROMPT-COMPOSER-001.9 | Fresh-open initialization | Helper and dialog regressions, reopen E2E |
| AC-UI-AGENT-LAUNCH-PROMPT-COMPOSER-001.10 | Explicit context action | Summary spy/request counting and manual selection |
| AC-UI-AGENT-LAUNCH-PROMPT-COMPOSER-002.1 through .5 | [Launch acceptance](#launch-acceptance) | Blocked-launch service test, submit hook test, desktop and phone E2E |
| AC-UI-AGENT-LAUNCH-PROMPT-COMPOSER-001.11 | Independent profile selection | Target preservation and typed-prompt launch on both viewports |

## Implementation Plans

[Responsive New Agent launch](../../../plans/new-agent-async-launch/plan.md) delivers launch acceptance.

[Blank handoff context](../../../plans/handoff-blank-context/plan.md) records the
completed correction and its implementation evidence.
