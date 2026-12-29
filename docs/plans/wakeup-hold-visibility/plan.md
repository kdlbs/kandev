---
created: 2026-12-29
status: implemented
requirements:
  - REQ-AGENTS-WAKEUP-HOLD-004
system_design:
  - ../../specs/agents/system-design/wakeup-hold.md
legacy_specs: []
---

# Show paused wakeups only for running jobs

## Overview

Keep the composer quiet after cancellation unless a job is still running.
One work order covers the status row, its tests and the public explanation.

## Decisions

On 2026-12-29 the user narrowed [hold presentation](../../specs/agents/requirements/wakeup-hold.md#req-agents-wakeup-hold-004-hold-presentation)
from every held session to held sessions with running jobs. This prevents the
badge from implying a finished job is still running. Check 004.1 and 004.6 in
`job-count`, `cancel-empty` and `last-job`. Preserve 004.3 in `cancel-empty`.

On 2026-12-29 design review identified a focus gap in 004.4 and 004.6.
The existing cleanup only handles a hold ending. Apply the existing composer
focus convention when a focused item disappears in the same active session.
Recheck `job-count` and `last-job` for focus and closed restoration. Recheck
004.2 and 004.5 on running fixtures.

## Scope

Change visibility on desktop and phone. Preserve the underlying hold even for
undetected work, all existing release paths, job discovery and the blocked alert.
Exclude server, protocol, polling, copy and styling changes. Publication is deferred to the assigned PR step.

## Technical approach

In `apps/web/components/task/chat/chat-status-bar.tsx`, move the adjacent
`WakeupHoldControl` into the existing keyed `SessionBackgroundWork` fragment in
`background-work/background-work-chip.tsx`. Keep the active detail and session
guards. Pass a required boolean derived from the existing running count into
`background-work/wakeup-hold.tsx`. Gate only the held branch. This shares the
same verified command projection and avoids a second subscription. Update
[the guide](../../public/agents-and-profiles.md) to explain that Wakeups paused and Allow wakeups appear only for listed
running jobs. The hold still applies at zero and a blocked wakeup still offers
Resume agent. Keep SessionBackgroundWork within the 100-line function limit
by extracting a small rendering helper if needed.

## ASCII UI preview

UI-01. Task chat after Stop, desktop and phone (004.1 through 004.6).

```text
Current, zero jobs    [Wakeups paused]  [1 queued]
Proposed, zero jobs                     [1 queued]
One job               [1 background] [Wakeups paused] [1 queued]
Last job finishes     [1 queued]
Late job              [1 background] [Wakeups paused] [1 queued]
Blocked, any count    [Wakeup blocked    Resume agent]
                      [Continue working on the task...]
```

The composer status row stays above the draft. Remove the entire paused item
and close its overlay at zero, leaving no gap. The queue is illustrative.
A late job restores the closed badge. Keep Allow wakeups in the desktop popover and phone drawer. Keep the inline
alert accessible independently of job count. Spacing and abbreviated labels
are illustrative. Compare both layouts in the browser scenarios below.

## Tests

Add “tracks running jobs in the held session” to
`background-work-wakeup-hold.test.tsx` using StateProvider and useBackgroundWork
(004.1, 004.6). In that file distinguish focused removal from navigation
(004.4). Extend `wakeup-hold.test.tsx` with “offers Resume with no jobs”
(004.3) and retain existing action and focus tests.

## E2E tests

Run `wakeup-hold.spec.ts` in chromium and `mobile-wakeup-hold.spec.ts` in
mobile-chrome for cancellation, reload and blocked recovery (004.1, 004.3,
004.6), then use `apiClient.recordBackgroundWorkload` for two jobs, one survivor,
last-job exit, reload and a late job. Verify focus, keyboard and touch actions,
explanation and retry in running cases (004.1, 004.2, 004.4 through 004.6). Include the matching
commands specs for verified surviving jobs (004.1).

## Work orders

- [x] [Task 01. Synchronize paused wakeups with the running count](task-01-job-count.md)

## Verification results

The [verification commands](task-01-job-count.md#verification) passed on the
local working tree. Frozen install, focused Oxlint, type checking and diff
checks passed. Vitest passed 68 tests, including the stale Allow action regressions. Managed Playwright passed three
Chromium and two emulated Mobile Chrome tests with the mock agent.
Desktop and phone captures matched UI-01. Public docs, catalog and spec
validation passed. The work order records the regression and proof.

## Risks

A zero-count guard around both controls would hide Resume agent. A one-time
check at cancellation would miss late discovery and leave stale badges.
