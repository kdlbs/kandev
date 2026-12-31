---
created: 2026-12-30
status: complete
requirements:
  - REQ-AGENTS-OPENCODE-PLUGIN-007
  - REQ-AGENTS-OPENCODE-PLUGIN-008
system_design:
  - ../../specs/agents/system-design/opencode-plugin-reload.md
legacy_specs: []
---

# Implementation Plan: OpenCode plugin reload

## Overview

An agent said that its tests were running, but Kandev showed no background job. The tests were
running. OpenCode had unloaded the idle workspace with the Kandev plugin, and the launch host
rejected the plugin when it was loaded again.

These orders ship in the same pull request as
[agent stream continuity](../agent-stream-continuity/plan.md). The two plans share
only the web locale files and can be implemented in either order.

## Root cause

1. OpenCode unloads a workspace after about one hour without activity, and disposes its plugins.
2. The next prompt loads the plugin again. `handleHello` returns `already_active`, because the
   host never leaves the ready state.
3. The plugin stops after one rejected `hello`.
4. Later jobs have no plugin evidence. The adapter marks them unknown at the end of the turn,
   and the composer counts only running jobs.

## Evidence

- The last activity was at 11:08:26 UTC on 2026-12-30. The OpenCode log shows the unload at
  12:08:55 and the reload at 12:28:20. All 45 jobs recorded from 12:35 to the time of the check
  are unknown. The 54 jobs in the other nine OpenCode sessions have a known state.
- The plugin of this session had no connection to its host. The other four live sessions had one.
- A temporary host test returned status 409 with `already_active` for a second `hello`. The test
  was removed.
- One OpenCode process on this host loaded two workspaces, so a process ID alone is not a
  sufficient identity.
- **Not proven:** the host log for 12:28 was no longer available.

## Scope

### In scope

- Plugin replacement within one launch, loss diagnostics, and the unknown job label.

### Out of scope

- Existing unknown jobs, a server process restart inside one launch, and other agents.
- Publication is deferred to the assigned PR step.

## Technical approach

The [system design](../../specs/agents/system-design/opencode-plugin-reload.md) defines the contract. The host accepts a new instance only when the
old one is gone and the process and workspace match.

"Newest instance wins" is not safe. Commands that an agent starts inherit the launch
configuration. Three of the eleven rejections in the available log came about one second after
an `opencode --version` command, which suggests that such processes contact the host.

| Runtime | Behavior | Evidence |
| --- | --- | --- |
| Managed OpenCode, default and minimum version | Full behavior | Packaged reload test |
| Native OpenCode | Same contract | Unit tests; not tested live |
| Remote executors | Same; host and plugin run in the executor | Unit tests; not tested live |
| Retained agentctl from an older build | Unchanged until restart | None needed |
| OpenCode v1 and other agents | Unchanged | Existing tests |

## ASCII UI preview

UI-01: Unknown job label above the composer. Entry point: an idle OpenCode conversation.

Desktop, five recent jobs without confirmed state:

```text
Full Go tests are still running; next are the Playwright runs.

(~) 5 jobs, status unknown                 <- opens History panel
+----------------------------------------------------------+
| Continue working on the task...                          |
+----------------------------------------------------------+
```

Phone:

```text
(~) 5 jobs, status unknown    <- opens full-height History
+-------------------------------+
| Continue working...           |
+-------------------------------+
```

Other states:

```text
Running job confirmed:   (~) 2 background        (unchanged)
Command wait:            existing wait label     (unchanged)
After the next message:  no label
```

The count, the unknown wording, the History target and the hidden states are required by AC
008.1 and 008.2. The icon and spacing are illustrative.

## Tests

| Criteria | Evidence |
| --- | --- |
| 007.1 | Task 01 host tests, Task 02 packaged reload test |
| 007.2, 007.3 | Task 01 host tests, Task 02 plugin tests |
| 007.4 | Task 01 log test |
| 008.1, 008.2 | Task 03 unit and component tests |

## E2E tests

The existing `opencode-background-work.spec.ts` (chromium) and
`mobile-opencode-background-work.spec.ts` (mobile-chrome) gain the label journey for 008.1 and
008.2. The packaged test covers the reload, because the browser fixture does not run OpenCode.

## Work orders

- [x] [Task 01: Let the host replace a plugin instance](task-01-replace-instance.md)
- [x] [Task 02: Release and reconnect the plugin](task-02-plugin-reconnect.md)
- [x] [Task 03: Show jobs with unknown status](task-03-unknown-label.md)

Task 02 needs Task 01. Task 03 is independent and can be removed without effect on the others.

## Verification results

Passed: plugin host and process Go tests, plugin tests, type check and artifact check, the
packaged reload and shell outcome tests on OpenCode 2.2.0 and 2.6.7, web unit tests, locale
checks, and the desktop and phone unknown label journeys. Not run: the one-hour idle unload
itself. Each work order holds the evidence.

## Risks

- **Reload trigger.** The packaged test reloads the plugin through a file change, not through the
  one-hour unload. Both dispose and load the plugin, but the unload itself is not tested.
- **Changed product rule.** Current tests require no composer label for unknown jobs. Task 03
  changes this for OpenCode.
- **Lost evidence.** A job that runs during the reload stays unknown.
