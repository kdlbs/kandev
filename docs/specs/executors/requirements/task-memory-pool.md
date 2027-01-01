---
status: draft
system: executors
created: 2026-12-30
owners:
  - kandev
---

# Task memory pool requirements

## Overview

One task can start a build or test suite that needs more memory than the machine
has. The machine then swaps and every task slows down. An optional shared limit
stops the oversized work and leaves Kandev and the other tasks running. The
executor system owns this contract because it owns runtime resource admission
and agent process lifetime.

## Terminology

- **Pool:** the processes that Kandev tasks run for one operating-system user on
  one machine, sharing one memory limit.
- **Helper:** the Kandev process that starts and supervises task processes on
  the machine where they run.
- **Usable memory:** the machine's physical memory, or a smaller limit already
  imposed on Kandev.

## Requirements

### REQ-EXECUTORS-TASK-MEMORY-001: Shared limit

**Intent:** Use the whole machine when it is idle and keep it responsive when
several tasks are busy.

#### Acceptance criteria

- **AC-EXECUTORS-TASK-MEMORY-001.1:** The setting for the machine that runs
  Kandev shall offer Off, Automatic and Custom. A separate remote setting shall
  be on or off. Both shall default to off, which leaves task processes unlimited
  by Kandev. Each shall work without the other.
- **AC-EXECUTORS-TASK-MEMORY-001.2:** Automatic shall reserve 25 percent of
  usable memory, at least 4 GiB and at most 8 GiB, but never more than half of
  usable memory. The rest shall be the pool limit.
- **AC-EXECUTORS-TASK-MEMORY-001.3:** Custom shall accept whole GiB values from
  1 up to usable memory. Other values shall be rejected without changing the
  saved setting or the active limit. Custom shall apply only to the machine that
  runs Kandev.
- **AC-EXECUTORS-TASK-MEMORY-001.4:** All tasks in a pool shall share one limit,
  including separate SSH sessions on one host. A task shall have no individual
  memory cap, CPU limit or queue because of this setting.
- **AC-EXECUTORS-TASK-MEMORY-001.5:** The pool can also use swap up to half of
  its memory limit.
- **AC-EXECUTORS-TASK-MEMORY-001.6:** The local pool shall include agents that
  run through the helper, agents in CLI mode, terminals and editors, together
  with the processes they start.

### REQ-EXECUTORS-TASK-MEMORY-002: Contained failure

**Intent:** Lose one oversized process, not every session.

#### Acceptance criteria

- **AC-EXECUTORS-TASK-MEMORY-002.1:** When the pool is full, the system shall
  stop task processes before the helper. The helper, the Kandev server and
  sessions whose processes were not selected shall keep running.
- **AC-EXECUTORS-TASK-MEMORY-002.2:** When an agent process itself is stopped
  for memory, its session shall report that tasks ran out of memory and shall
  offer the normal recovery action. When only a command run by the agent is
  stopped, the agent shall receive that command's normal failure.
- **AC-EXECUTORS-TASK-MEMORY-002.3:** The setting shall show how many processes
  the local pool has stopped since the pool was created.

### REQ-EXECUTORS-TASK-MEMORY-003: Availability

**Intent:** A machine that cannot enforce the limit still runs tasks, and says so.

#### Acceptance criteria

- **AC-EXECUTORS-TASK-MEMORY-003.1:** When the local machine cannot enforce the
  limit, tasks shall start without it. The setting shall show that the limit is
  unavailable and the reason. It shall never appear active.
- **AC-EXECUTORS-TASK-MEMORY-003.2:** When joining a pool would end task
  processes at user logout, the helper shall not join. The setting shall show
  the command that permits the pool.
- **AC-EXECUTORS-TASK-MEMORY-003.3:** When the remote setting is on, a new SSH
  session shall use an Automatic pool sized from its own host. If that
  host cannot enforce it, the session shall start without it and record why.
- **AC-EXECUTORS-TASK-MEMORY-003.4:** Docker, Kubernetes, Sprites and plugin
  environments shall keep the limits of their provider or profile. While the
  remote setting is on, their helper shall also prefer to lose task processes before
  itself.
- **AC-EXECUTORS-TASK-MEMORY-003.5:** When Kandev itself runs inside a pool, it
  shall leave that pool's limit unchanged and shall say that it is inherited.
- **AC-EXECUTORS-TASK-MEMORY-003.6:** When Kandev runs on macOS or Windows, the
  local setting shall be off, disabled and labelled as Linux only. The remote
  setting shall stay available because its Linux hosts can enforce a limit.

### REQ-EXECUTORS-TASK-MEMORY-004: Changing the limit

**Intent:** Adjust or lift the limit for a benchmark without stopping work.

#### Acceptance criteria

- **AC-EXECUTORS-TASK-MEMORY-004.1:** A new size shall apply to an active local
  pool without restarting tasks. Off shall lift the limit immediately.
- **AC-EXECUTORS-TASK-MEMORY-004.2:** Pause shall lift an active limit until the
  user resumes it or Kandev restarts. The saved mode and size shall not change.
- **AC-EXECUTORS-TASK-MEMORY-004.3:** When the setting is turned on while the
  local helper is outside the pool, the setting shall say that the limit starts
  after the helper restarts. Running tasks shall not be stopped.
- **AC-EXECUTORS-TASK-MEMORY-004.4:** When tasks survive a Kandev restart, their
  pool shall keep its limit.
- **AC-EXECUTORS-TASK-MEMORY-004.5:** Changing the remote setting shall affect only
  new sessions. A running remote session shall keep the limit, or lack of one,
  that it started with. The user shall see this warning before saving the change.

### REQ-EXECUTORS-TASK-MEMORY-005: Settings surface

**Intent:** Make the limit and its real state easy to find on any screen.

#### Acceptance criteria

- **AC-EXECUTORS-TASK-MEMORY-005.1:** Users who can change system settings shall
  manage the limit with the other task runtime settings. Other users shall not
  be able to change it.
- **AC-EXECUTORS-TASK-MEMORY-005.2:** The setting shall show the calculated
  Automatic size before it is saved, and the actual state: off, active, paused,
  waiting for a restart, inherited or unavailable.
- **AC-EXECUTORS-TASK-MEMORY-005.3:** Desktop and phone shall offer the same
  controls, keyboard and touch access, and supported languages. A failed save
  shall keep the draft and allow retry.
- **AC-EXECUTORS-TASK-MEMORY-005.4:** Turning the limit on shall start with
  Automatic. A slider shall select a Custom size in whole GiB and show the memory
  left free. One action shall return to Automatic.
- **AC-EXECUTORS-TASK-MEMORY-005.5:** Information beside the setting shall
  explain sharing, what happens at the limit, pausing, the behavior of SSH,
  contained and Windows environments, and that remote changes affect only new
  sessions. It shall open by hover or keyboard focus
  on desktop and by tap on phones.

## Out of scope

- Per-task limits, CPU limits, job queues and admission by free memory.
- Limits on macOS and Windows, which show as unavailable.
- Containers started by a task through a container service on the same machine.
- New limits for Docker, Kubernetes, Sprites or plugin environments.
- Different remote settings for each SSH host, and pausing a remote limit.
- Automatic by default for existing or new installations.
