---
created: 2026-12-30
status: done
requirements:
  - REQ-EXECUTORS-TASK-MEMORY-001
  - REQ-EXECUTORS-TASK-MEMORY-002
  - REQ-EXECUTORS-TASK-MEMORY-003
  - REQ-EXECUTORS-TASK-MEMORY-004
  - REQ-EXECUTORS-TASK-MEMORY-005
system_design:
  - ../../specs/executors/system-design/task-memory-pool.md
legacy_specs: []
---

# Implementation Plan: Task memory pool

## Overview

Add an optional memory limit shared by all tasks on a machine. Build the pool
and the agentctl join first, because every other part depends on that mechanism.
Then add the setting with local and remote wiring, and finally the interface.

## Scope

### In scope

- The Linux pool, agentctl join, kill preference and out-of-memory error.
- The saved local and remote settings, live changes, pause, CLI-mode agents and
  SSH hosts.
- Desktop and phone settings, all locales and public documentation.

### Out of scope

- Per-task limits, CPU limits, queues, macOS and Windows enforcement.
- New provider limits for Docker, Kubernetes, Sprites or plugins.

Publication is deferred to the assigned PR step.

## Technical approach

- **Pool:** new `apps/backend/internal/common/taskmemory` with `_linux.go` and
  `_other.go` files. It uses the existing `godbus` dependency.
- **Join:** `runMain` in `cmd/agentctl/main.go`, configured by a new optional
  field on `AgentctlStartupConfig`.
- **Setting:** new `internal/system/taskmemory`, copied in shape from
  `internal/system/sessioncapacity` and wired in `internal/system/system.go`.
- **Interface:** one component and hook beside `session-capacity-settings.tsx`.

This is the simplest sufficient approach: one slice, no new daemon, no privilege
and no wrapper around each start. The startup contract already reaches every
executor, so remote support needs only a mode translation.

| Executor | Behavior | Evidence | Fallback |
| --- | --- | --- | --- |
| Local, worktree | Saved mode, local pool | Task 01 integration, Task 02 | Runs unlimited, reason shown |
| SSH, Linux | Remote switch: Automatic, pool per remote user | Task 02 startup contract test | Runs unlimited, reason logged |
| SSH, Windows | None | Task 02 startup contract test | Runs unlimited |
| Docker, Kubernetes, Sprites, plugin | Provider limit; remote switch adds kill preference | Task 01 unit, Task 02 contract test | Provider behavior |

## ASCII UI preview

```text
UI-01 Desktop: Settings > Preferences > Task behavior > Runtime

 Limit memory for tasks on this computer (i)                 [on ]
 Tasks share this limit. Kandev keeps the rest free.
 [===============================O//////////]
 16.5 GB for tasks                             5.5 GB kept free
 [Automatic] [Active] 3 processes stopped         [ Pause limit ]
 -----------------------------------------------------------------
 Limit memory for remote tasks                               [off]
 SSH hosts get an automatic limit based on their own memory.

 Remote draft:  (!) Running sessions keep their current limit.
                    This change applies to new sessions.
 Custom draft:  [Custom] Use automatic [Active at 16.5 GB]
 Local off:     no slider or status; the remote switch stays
 macOS/Windows: local switch off and disabled with [Linux only];
                the remote switch stays enabled

UI-02 Phone: same page

 Limit memory for tasks on this
 computer (i)                     [on ]
 Tasks share this limit. ...
 [====================O///////]
 16.5 GB for tasks     5.5 GB kept free
 [Automatic] [Active] 3 processes stopped
 [            Pause limit             ]
 --------------------------------------
 Limit memory for remote tasks    [off]
 SSH hosts get an automatic limit...
 (!) warning below, as on desktop

UI-03 State line in both layouts

 Paused       No limit until you resume or Kandev restarts  [ Resume ]
 Restart      Starts after Kandev restarts
 Inherited    Set by the Kandev that runs this one
 Unavailable  Linux must keep your user services running. Run:
              sudo loginctl enable-linger <user>            [ Copy ]

UI-04 Information: tooltip on desktop, bottom drawer on phone

 On this computer
   All tasks share this memory. One task can use all of it when the
   others need little.
   At the limit, Linux stops a task process, usually the largest.
   Kandev keeps running.
   Pause the limit for a benchmark or another large job.
 Remote tasks
   Remote tasks have their own switch.
   SSH (Linux): each host gets an automatic limit based on its own
   memory. The size and Pause above do not apply.
   Docker, Kubernetes, Sprites and plugins: keep their own limits.
   Windows hosts: no limit.
   Changes apply to new sessions. Running sessions keep their current
   limit.
```

UI-01 to UI-04 cover AC-EXECUTORS-TASK-MEMORY-002.3, 003.1, 003.2, 003.5, 003.6, 004.2, 004.3, 004.5 and
005.1 to 005.5. Required structure: the group
follows session capacity, the switch comes first, the slider appears only when
the limit is on, the remote switch is independent, and phone actions are full width with 44 px targets. Spacing and
exact copy are illustrative. Pause and Resume act immediately; other changes use
the existing floating save bar.

Approved mocks, kept outside the repository in
`~/.cache/kdev-control/runs/task-memory-mocks/`: `c-final.png` (desktop and
phone: active, custom draft, local off, macOS and Windows, remote warning, information open) and
`d-other-states.png` (UI-03, desktop and phone).

## Tests

| Criteria | Evidence |
| --- | --- |
| 001.2, 001.5 | `internal/common/taskmemory/limit_test.go`: `TestAutomaticLimit` |
| 001.4, 002.1, 004.1 | `internal/common/taskmemory/pool_linux_integration_test.go`: `TestPoolKillsOversizedChildOnly` |
| 002.2 | `internal/agentctl/server/process/manager_stderr_exit_test.go`: `TestWaitForExitReportsOutOfMemory` |
| 003.1, 003.2, 003.5 | `internal/common/taskmemory/join_test.go`: `TestJoinOutcomes` |
| 003.3, 003.4, 004.5 | `internal/agent/runtime/lifecycle/agentctl_startup_test.go`: `TestAgentctlStartupTaskMemoryByExecutor` |
| 001.1, 001.3, 003.6, 004.1 to 004.4, 005.1 | `internal/system/taskmemory/service_test.go`, `handler_test.go` |
| 001.6 | `internal/agentctl/server/process/interactive_lifecycle_test.go`: `TestInteractiveStartCallsProcessStartHook` |

Go paths are relative to `apps/backend`.

## E2E tests

- `apps/web/e2e/tests/system/task-memory-settings.spec.ts`, project `chromium`:
  005.1 to 005.5 with real save and reload, and UI-03 states from routed responses.
- `apps/web/e2e/tests/system/mobile-task-memory-settings.spec.ts`, project
  `mobile-chrome`: the same journey by touch.

## Work orders

- [x] [Task 01: Join a shared memory pool](task-01-pool-and-join.md)
- [x] [Task 02: Add the setting and apply it](task-02-setting-and-wiring.md)
- [x] [Task 03: Add the settings interface](task-03-settings-interface.md)

## Verification results

All three work orders passed on Debian 13 with systemd 257. Their Results hold
the commands and evidence. Review corrected these points:

- The D-Bus connection now uses `dbus.Dial`. The generic transport crashed
  agentctl when the connection closed during a read.
- Stopped scopes are collected, so they leave no failed units.
- The interface was adjusted to match the approved mocks on desktop and phone.

Still untested: older systemd, real SSH hosts, root and system-service installs,
and the production pool on a host with lingering on.

## Risks

- **Mechanism, tested:** on Debian 13 with systemd 257, a temporary Go program
  joined a slice over the private socket in 43 ms. A child over the limit was
  killed, the helper survived, and raising the limit took effect immediately.
  Without `Delegate=true` the helper was also stopped. The program was removed.
- **Not tested:** older systemd, SSH hosts, root, a system-service install, and
  the PTY attachment by the backend. Task 01 starts with the pool check.
- **Lingering:** hosts with lingering off show the limit as unavailable until the
  user runs one command. The development host used for planning is one of them.
- **Kill choice:** the kernel normally selects the largest process, which may
  belong to a different task than the one that filled the pool.
- **Swap:** the pool can use swap up to half of its limit, so a heavy job can still
  swap. Its share is bounded.
