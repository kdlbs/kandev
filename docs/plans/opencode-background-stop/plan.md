---
created: 2026-12-21
status: implemented
requirements:
  - REQ-AGENTS-BACKGROUND-WORK-008
system_design:
  - ../../specs/agents/system-design/background-work-opencode.md
legacy_specs: []
---

# Stop automatic OpenCode responses

## Overview

Stop the current response and offer optional suppression of future wakeups.
Agents owns execution identity and automatic delivery. Extend the existing
[requirement](../../specs/agents/requirements/background-work.md#req-agents-background-work-008-opencode-automatic-follow-up-delivery)
and [design](../../specs/agents/system-design/background-work-opencode.md#user-stop-during-automatic-execution).
Prove provider control first, then connect it to cancellation and recovery.

## Evidence and root cause

On 2026-12-21 OpenCode 2.5.1 recorded one synthetic shell result at
21:38:13 UTC (native message sequence 6724). No new user input or scheduled
automation explains the repeated activity. After cancellations at 21:43:11,
21:43:20 and 21:43:38, raw ACP lines 5250, 5304 and 5341 show new shell
calls. After a fourth cancellation at 21:49:54 a new delivery turn opened
at 21:50:18. Native busy time still pointed to 21:38:13. This is consistent
with one continuing execution. There is no proof of four independent wakes.

Reproduce by letting a detached shell finish after its initiating prompt
returns. Stop while its automatic follow-up is calling tools. With no tracked
prompt, waitForPromptRPCAfterCancel(nil) returns success without native
evidence. The orchestrator can close the turn, then
canonicalDeliveryTurnWithCreationTx sees no open turn and creates another.
A local escalation can also release a prompt without stopping native work.
The first failing regression must withhold the native terminal after ACP
accepts cancel and observe premature success.

## Decisions

2026-12-21. The user chose optional Pause wakeups and Resume wakeups after
manual Stop, requested hover help, and ruled out upstream changes. This
supersedes automatic pausing and the no-controls exclusion. Criteria
AC-AGENTS-BACKGROUND-WORK-008.7 and .8 now cover an explicitly selected
guard. New .9 covers explanations. The earlier failed provider-pause attempt
remains recorded. OpenCode may internally fail a guarded execution if no
model or tool calls escape and genuine errors remain visible. Recheck
provider-stop, provider-pause, cancel-owner, recover, visible-stop and chip-help
with fresh evidence. Keep the sequence because the UI requires proof of a
working Kandev-only guard. No OpenCode repository work.

## Scope

Stop affects the current response. Offer a separate action only for supported
OpenCode sessions with a confirmed manual Stop and live work or known pending
wakeups. Preserve jobs, results and queues. Exclude new job controls, global
scheduler changes, unrelated providers and historical repair.

## Technical approach

Use the [plugin decision](../../decisions/2026-10-28-opencode-integration-plugin.md)
and existing execution ownership. The work orders list source and test paths.
Extend session metadata with a guarded pause revision and owner. No new table.
Use the private plugin only for capabilities absent from ACP and proven in the
packaged runtime. Do not equate transcript filtering with stopping execution.

| Runtime | Identity and capability | Behavior and proof |
| --- | --- | --- |
| OpenCode ACP v2 with verified control | Bound root execution and launch generation | Native interruption plus optional request guard, packaged conformance and task 02 |
| Missing capability, older runtime or plugin loss | No verified control | Attempt ACP cancel, expose uncertainty, keep ordinary chat compatible, negative fixture |
| Other ACP providers and ordinary user prompts | Existing prompt RPC | Retain prompt cancellation tests and scope guards |

## ASCII UI preview

UI-01. Composer after manual Stop, then after confirmation. AC-AGENTS-BACKGROUND-WORK-008.7 through .9.
The status row stays above the editor. Count and action are independent.
Spacing is illustrative.

```text
[2 Background Jobs] [|| Pause wakeups]
                   Keep background jobs running, but stop job results
                   and scheduled prompts from restarting the agent
                   until you resume or send a message.

[2 Background Jobs] [> Resume wakeups]
                   Let job results and scheduled prompts restart the
                   agent again. Running jobs are unaffected.
```

Show the explanation above the button on hover or keyboard focus. Preserve
the last confirmed label while pending. On failure retain it and offer retry.
With no verified work or known pending wake, omit the initial offer.

UI-02. Phone after tapping either chip. Show a bottom drawer with the same
localized explanation and one explicit action. Closing leaves state unchanged.

```text
[2 Background Jobs] [|| Pause wakeups]
-------------------------------------
Pause wakeups                     [x]
Keep background jobs running, ...
[          Pause wakeups            ]
```

Use 44px touch targets and allow wrapping without displacing send. Verify
both views under visible-stop and chip-help in task 02.

## Tests

Task 01 proves provider behavior with isolated shell and schedule triggers.
Task 02 covers AC-AGENTS-BACKGROUND-WORK-008.6 through .9 at the adapter,
orchestrator and durable projection. Exact test names and commands follow
in each order. Include earlier .1 through .4 behavior as compatibility controls.

## E2E tests

Extend tests/task/opencode-background-work.spec.ts (chromium) and
tests/task/mobile-opencode-background-work.spec.ts (mobile-chrome) for
.6 through .9. Compare actual provider counters with the visible state after
Stop, reload and explicit send. Mock evidence alone cannot establish native control.

## Work orders

- [x] [Task 01: Prove native control](task-01-native-control.md)
- [x] [Task 02: Stop and resume automatic work](task-02-stop-resume.md)

## Verification results

Task 01 passed packaged interruption and admission checks on 2.4.2, 2.5.1 and 2.6.3. See [results](task-01-native-control.md#results).

Task 02 passed manual Stop and restart checks, scoped action tests, localization,
desktop Chromium and mobile Chrome emulation. The browser fixture simulates
the plugin response. The separate packaged checks use real OpenCode CLIs
with a local model. See [integration results](task-02-stop-resume.md#results).

The composer refreshes the control through the existing authenticated action
on stop, workload updates, focus and reconnect. While a chip is visible, it
also checks every 15 seconds for expired schedules. This keeps the session
control independent of the job count. The current cancellation message and a
conditional revision protect against stale clicks across tabs. Native plugin
storage restores the pause even before a replacement process receives host
configuration.

## Risks

OpenCode may expose only post-start notifications. If the supported runtime
cannot prevent model and tool work or confirm interruption, document the
missing upstream capability and block rollout. Never report a pause based on
silence. Retained runtimes and delayed events can race a new user prompt.
