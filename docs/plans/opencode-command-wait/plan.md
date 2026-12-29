---
created: 2026-12-28
status: implemented
requirements:
  - REQ-DW-COMMAND-001
system_design:
  - ../../specs/disambiguate-waiting/system-design/command-wait.md
legacy_specs: []
---

# OpenCode command waits

## Overview

For [#6032](https://github.com/kdlbs/kandev/issues/6032), qualify actual
provider signals first, then expose a recoverable waiting reason. See the
[requirements](../../specs/disambiguate-waiting/requirements/command-wait.md)
and [design](../../specs/disambiguate-waiting/system-design/command-wait.md).

## Scope

Include foreground timeout, explicit detach, activity, outcome, missed wakes,
recovery and input attention. Exclude general notification deferral, native
shell controls and full automatic transcript delivery. Publication is deferred
to the assigned PR step.

## Technical approach

Extend confirmsOpenCodeBackgroundLaunch and the private shell-outcomes
behavior only for qualified claims. Reuse the journal, add nullable
command_wait_json to task_session_background_runs, and extend
EnrichParkedProjection and BackgroundWorkChip. See the [plugin plan](../opencode-kandev-plugin/plan.md). The existing
[continuity plan](../opencode-background-continuity/plan.md) still owns
full upstream negotiation. Leave its blocked tasks unchanged.

| Provider and transport | Evidence and expected behavior | Check |
| --- | --- | --- |
| OpenCode ACP 1 with qualified plugin | Root shell claim, live feed and correlated wake enable the reason | Packaged timeout and explicit launch |
| ACP 2, missing signals or legacy OpenCode | Preserve launch-only History and available outcomes | Disabled plugin and malformed frames |
| Other ACP and native providers | Ignore OpenCode-shaped metadata and retain existing activity | Foreign provider replay |

## ASCII UI preview

UI-01, selected session above the composer, desktop popover and phone drawer.
AC-DW-COMMAND-001.2 through .5, verified by command-journey.

```text
Background activity                       View all
  Running   Run backend tests                  4m
  Finished  Build web app                      2m
OpenCode continues when it finishes.
[1 background]

Background activity                       View all
  Failed    Build web app                  Failed
OpenCode hasn't continued. Send a message to carry on.
[1 failed]

Background activity                       View all
  Unconfirmed   Run backend tests   Last seen 2m ago
One command may still be running. Check it before you send a message.
[1 unconfirmed]
```

Rows illustrate alternate states. Keep the trigger fixed above input and
details scrollable inside the existing popover or drawer. Wrap the same
recovery text on phone. Questions replace the wait and retain their actions.
Clear on resume or stop. Reuse localized controls and focus return. Order
and accessible status are required, spacing and sample times illustrative.

## Tests

- .1 and .3 in conformance.test.mjs (managed command wait) and
  opencode_plugin_claims_test.go (TestOpenCodeCommandWaitTimeout).
- .2 through .5 in command_wait_test.go (TestCommandWaitLifecycle) with
  fake time, restart, duplicate delivery, question and ownership races.
  Check schema upgrades and readback in background_work_evidence_test.go
  (TestCommandWaitRecovery).

## E2E tests

For .1 through .5 extend opencode-background-work.spec.ts (chromium) and
mobile-opencode-background-work.spec.ts (mobile-chrome) with command wait
and recovery journeys. Verify the consumed state after reload.

## Work orders

- [x] [Task 01: Qualify shell evidence](task-01-shell-evidence.md)
- [x] [Task 02: Project and recover command waits](task-02-command-wait.md)

## Verification results

Task 01 passed on attempts two through five. On 2026-12-29 the managed OpenCode 2.6.7 probe
negotiated ACP 1 when offered ACP 2. The native experimental idle hook
identified both jobs. Their terminal callbacks and delivered inbox IDs
matched distinct shell notices. The execution start contained only the root
session ID. Delivery identified the inbox item and session. The unrelated
manual prompt retained both old shell results in model context.
See [Task 01](task-01-shell-evidence.md) for the exact delivery evidence.

Task 02 passed SQLite and PostgreSQL recovery checks, revision ordering,
desktop and phone journeys. The browser fixture supplies plugin observations
at the stream boundary. The packaged probe tests native events separately.
On both layouts the open details changed from a two-job wait through loss
and reconfirmation to one failure and one completion. After 60 seconds,
History remained accessible and matching deliveries cleared the advice.
Real questions took priority. Turn-finished notifications remain enabled
for subscribers.

Review corrections cover idle suspension, subscription recovery, manual
takeover, prompt-end cleanup, storage retries, input precedence, reset and
fact retention. The seeded Kanban journey verifies the wait across initial completion and a manual round trip. See the latest evidence in both work orders.

## Pull request follow-up

Integrated the current main branch, including its wakeup controls and
locale keys. Stable OpenCode 2.x starting with 2.6.7 may negotiate command
waits when the idle hook registers successfully. A terminal delivery gap
ends coverage and lets the host expire outstanding waits.

Both databases use the shared migration runner. PostgreSQL locks the run
row before the compare-and-swap to coordinate with workflow transitions.
The earlier work-order receipts describe the pre-publication candidate.

## Risks

2.6.7 source shows native wake handling. It does not establish shell-specific
resume attribution on the shipped plugin. A false match could hide a genuine
question or lead an operator to duplicate a build. Keep qualification blocked
if the real trace cannot distinguish concurrent shells and unrelated input.
