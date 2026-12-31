---
status: draft
system: executors
requirements:
  - REQ-EXECUTORS-TASK-MEMORY-001
  - REQ-EXECUTORS-TASK-MEMORY-002
  - REQ-EXECUTORS-TASK-MEMORY-003
  - REQ-EXECUTORS-TASK-MEMORY-004
  - REQ-EXECUTORS-TASK-MEMORY-005
---

# Task memory pool system design

## Purpose and boundaries

On Linux, a systemd user slice named `kandev-tasks.slice` holds the pool limit.
systemd nests slices at each dash, so its cgroup is `kandev.slice/kandev-tasks.slice`
under the user manager. Only the inner slice has a limit.
Each agentctl process joins the slice when it starts, so its children inherit
membership. The rationale is in the
[ADR](../../../decisions/2026-12-30-shared-task-memory-pool.md). Docker memory
stays with [container limits](docker-storage-bounds.md), and helper lifetime
stays with [agent survival](agent-survival-across-restart-01.md).

## Requirement mapping

| Requirement | Design section |
| --- | --- |
| `REQ-EXECUTORS-TASK-MEMORY-001` | [Sizing](#sizing), [Joining the pool](#joining-the-pool), [CLI-mode agents](#cli-mode-agents) |
| `REQ-EXECUTORS-TASK-MEMORY-002` | [Kill preference and reporting](#kill-preference-and-reporting) |
| `REQ-EXECUTORS-TASK-MEMORY-003` | [Availability](#availability), [Executor behavior](#executor-behavior) |
| `REQ-EXECUTORS-TASK-MEMORY-004` | [Settings service](#settings-service) |
| `REQ-EXECUTORS-TASK-MEMORY-005` | [Settings surface](#settings-surface) |

## Components

- `internal/common/taskmemory` (new) computes the limit and owns every systemd
  and cgroup operation. Non-Linux builds return `unavailable`.
- `cmd/agentctl` joins the pool before it starts its HTTP server.
- `internal/system/taskmemory` (new) stores the setting, applies it to the local
  slice and reports state. It follows `internal/system/sessioncapacity`.
- The web setting sits beside session capacity in Task behavior, Runtime.

## Sizing

Usable memory is the smaller of `MemTotal` and every finite `memory.max` from
the process's own cgroup to the root. With `u` as usable memory:

```text
reserve = min(clamp(u / 4, 4 GiB, 8 GiB), u / 2)
limit   = u - reserve
swap    = limit / 2
```

Set `MemoryMax` and `MemorySwapMax` on the slice. Do not set `MemoryHigh`: it
throttles work below the limit.

## Joining the pool

`AgentctlStartupConfig` gains an optional `TaskMemory` with a mode and, for
Custom, a byte limit. An older agentctl ignores the field and runs unlimited.
The existing startup handoff carries it to local and remote helpers.

After subcommand dispatch and configuration loading, agentctl:

1. Returns early when the mode is off.
2. Keeps an inherited pool when its cgroup path already contains the slice. It
   changes neither the limit nor its own scope.
3. Checks [availability](#availability).
4. Sets the slice properties with `SetUnitProperties` and `runtime=true`.
5. Calls `StartTransientUnit` for a scope that contains its own PID, with
   `Slice=kandev-tasks.slice`, `Delegate=true` and
   `CollectMode=inactive-or-failed`, so a stopped scope leaves no failed unit.
6. Polls `/proc/self/cgroup` for at most two seconds to confirm membership.

An error at any step is logged with a reason code, and startup continues.

`Delegate=true` is an invariant. Without it, systemd applies `OOMPolicy=stop` to
the scope and one kill also terminates agentctl.

Use `github.com/godbus/dbus/v5`, already a direct dependency, over
`$XDG_RUNTIME_DIR/systemd/private`, or `/run/user/<uid>/systemd/private` when the
variable is unset. This socket needs no session bus. Open it with `dbus.Dial`,
which uses the Unix transport. The generic transport from `dbus.NewConn` panics
when the connection closes during a read, which would stop agentctl. Joining does not re-execute
agentctl, so its PID, start time, liveness pipe and parent-death signal are
unchanged.

## Availability

The pool requires Linux, cgroup v2 with the memory controller delegated to the
user manager, that manager's private socket, and lingering for the user
(`/var/lib/systemd/linger/<user>`). Without lingering, systemd stops the user
manager and its scopes at logout. This would end SSH helpers that currently
outlive their connection.

Reason codes are `unsupported_platform`, `cgroup_v2_missing`,
`user_manager_missing`, `linger_disabled` and `setup_failed`. For
`linger_disabled` the interface shows `sudo loginctl enable-linger <user>`.
Kandev does not run the command.

## CLI-mode agents

Local CLI-mode agents and terminals use the backend's own
`process.InteractiveRunner`, outside agentctl. The backend stays outside the
pool. After each PTY start, it moves that process and any existing descendants
into a delegated scope in the slice. A failure is logged and leaves the
process running.

## Executor behavior

| Executor | Startup value | Result |
| --- | --- | --- |
| Local, worktree | local mode | joins the local pool |
| SSH, Linux | Automatic when remote is on | joins one pool per remote user; sessions set the same calculated limit |
| SSH, Windows | Automatic when remote is on | `unsupported_platform`; no limit |
| Docker, Kubernetes, Sprites, plugin | Automatic when remote is on | no user manager; the provider limit applies, kill preference only |

When remote is off, the startup value is omitted. The remote switch does not
depend on the local mode or on local availability, so a macOS or Windows Kandev
can still limit Linux SSH hosts. The value is fixed when a remote helper starts.
Kandev does not contact running helpers after a change.

A Kubernetes node can configure grouped memory kills, which end the whole
container. Kandev cannot override this.

## Kill preference and reporting

While its startup value or local mode is on, agentctl and the backend runner write `oom_score_adj=500`
for each agent, utility agent, terminal, workspace command and editor directly
after start. Its
descendants inherit the value and agentctl keeps its own, so the kernel selects
the largest task process first. Raising the value needs no privilege.

When an agent process exits through `SIGKILL`, or with the status 137 that a
wrapper reports for it, without a requested stop, agentctl
compares `oom_kill` in its cgroup's `memory.events` with the value recorded when
that process started. An increase changes the existing exit error to say that
tasks ran out of memory and adds `"reason":"out_of_memory"` to its data. A
concurrent unrelated kill can cause the same wording; the exit remains a failure
either way. The settings count reads `memory.events` of the local slice.

## Settings service

`task_memory_limit` in the system settings store holds
`{"mode":"off|automatic|custom","custom_gib":<int>,"remote":<bool>}`. An absent
row means both are off. Pause is held in memory only. A row that cannot be read is logged and
treated as both off, so it never prevents Kandev from starting.

- `GET /api/v1/system/task-memory/settings` returns settings, usable memory, the
  calculated Automatic limit, effective limit, state, reason and kill count.
- `PATCH` on the same path is admin-only and accepts `mode`, `custom_gib`,
  `remote` and `paused`. It rejects unknown fields and invalid sizes.

The backend applies changes directly to the local slice because it runs as the
same user. Active, paused and off map to the calculated, infinite and infinite
limits. It derives state from systemd and from the cgroup of
`cfg.Agent.StandalonePID`: a helper outside the slice while the mode is on means
`restart_required`, unless this backend started that helper with the mode on
while the pool was available. In that case the join failed and the state is `unavailable` with `setup_failed`. The
order of precedence is unsupported, off, inherited, unavailable, paused, helper
outside, active. A systemd failure after a save returns the saved settings
with `unavailable`, never `active`.

At startup the backend resolves the setting before it launches or adopts
agentctl. It reapplies the limit for an adopted helper inside the slice.

## Settings surface

Add one row group after session capacity:

- A switch selects Off or, when turned on, Automatic. Off hides the slider.
- `@kandev/ui/slider` runs from 1 to the whole GiB of usable memory in steps of
  1. Moving it selects Custom. "Use automatic" restores Automatic. The
  whole slider is a 44 px high touch area on coarse pointers, and `aria-valuetext` names the unit.
- Text below shows memory for tasks and memory kept free. These describe the
  draft. The state badge describes the server state, so an unsaved draft shows
  the size that is still active. The badge is hidden while the server state is off.
- The state line carries the stopped-process count and Pause or Resume.
- For `unsupported_platform`, the local switch is off and disabled, a "Linux
  only" badge replaces the status, and no slider is shown. `PATCH` rejects a local
  mode other than off. Other reasons can be fixed on the host, so their switch
  stays enabled and the state line shows the reason.
- A second switch, "Limit memory for remote tasks", stays visible and usable
  whatever the local state is. While its draft differs from the saved value, a
  warning below it says that running sessions keep their current limit.
- `SettingsInfo` provides the explanation: a tooltip on desktop and a drawer on
  touch devices. It covers this computer, then remote tasks as defined in
  [Executor behavior](#executor-behavior).

Pause and Resume act immediately on the local pool only. Other changes use the
page's existing save, discard and retry behavior and the `system` locale
namespace.

## Security

Only the existing admin group can write. The helper accepts the mode only from
its private startup configuration. No request value reaches a unit name, shell
or path. Kandev never requests elevated privileges.

## Observability

Log joins, limit changes and unavailability once per helper start with mode,
limit bytes and reason code. Do not log commands or environment values.

## Test isolation

The browser-test profile (`KANDEV_E2E_MOCK=true`) makes no systemd call and starts
every helper with the mode off, so tests never change the developer's pool. It
reports `unavailable` with `setup_failed`, which still permits saving a mode. Opt-in Linux
integration tests use a unique slice name passed in code, not configuration.
