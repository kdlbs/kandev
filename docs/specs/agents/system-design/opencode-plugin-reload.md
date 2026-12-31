---
status: draft
system: agents
requirements:
  - REQ-AGENTS-OPENCODE-PLUGIN-007
  - REQ-AGENTS-OPENCODE-PLUGIN-008
---

# OpenCode plugin reload

## Purpose and boundaries

OpenCode loads the plugin once for each workspace location, not once for each process. It
unloads an idle location after about one hour and loads it again on the next prompt. The
launch host keeps `ready` set from the first instance, so it answers the second `hello` with
`already_active`. The plugin then stops, and no behavior works until the process ends.

This design lets one instance replace another inside the same
[launch lease](opencode-kandev-plugin.md#ownership-and-private-transport). It does not change
claims, admission or the outbox.

## Requirement mapping

| Requirement | Design section |
| --- | --- |
| `REQ-AGENTS-OPENCODE-PLUGIN-007` | [Instance identity](#instance-identity), [Replacement](#replacement), [Plugin retry](#plugin-retry), [Observability](#observability) |
| `REQ-AGENTS-OPENCODE-PLUGIN-008` | [Unknown job label](#unknown-job-label) |

## Instance identity

`hello` gains three fields:

| Field | Source | Use |
| --- | --- | --- |
| `instanceId` | Random value for each plugin setup | Identifies the active instance |
| `processId` | `process.pid` | Binds the lease to the server process |
| `directory` | `context.location.directory` | Binds the lease to one workspace |

The first activated instance binds `processId` and `directory` to the lease. Later instances
must match both. A command that the agent starts can inherit the launch configuration and the
credential. It has another process ID, so it cannot take the lease. Another workspace in the
same process has another directory.

`activate`, `config` and `events` carry `instanceId`. The host rejects a value that is not the
active instance with `instance_superseded`. The plugin and host ship in one agentctl build, and
the artifact hash is checked, so the protocol version stays 1.

## Replacement

The host has these states:

| State | Matching `hello` | Other `hello` |
| --- | --- | --- |
| Waiting for the first instance | Accept | Accept |
| Active | `already_active` | `already_active` |
| Released or stale | Accept | `instance_mismatch` |

- **Active:** An instance completed `activate`. An accepted `hello` alone does not make the host
  active, so a newer `hello` replaces an unfinished handshake. After the first activation, it must
  also match the bound process and directory.
- **Released:** The plugin cleanup sends `POST /v1/release` with its `instanceId`.
- **Stale:** No configuration poll is open, and the last one ended at least 10 seconds ago.
  This covers a lost release. The longest plugin retry delay is below this limit.

Leaving the active state uses the admission fence, so no commit overlaps it. The host then:

1. Marks live command waits as lost through the existing lease expiry path.
2. Clears readiness, negotiated behaviors and the applied configuration revision. It keeps
   claims, receipts and behavior configurations.
3. Continues to report the first handshake as complete. Stop then uses ordinary ACP cancel, and
   a prompt does not wait for configuration that no instance can apply.

The replacement completes the normal `hello` and `activate` steps. Its first poll starts at
revision zero and receives the complete configuration, including claims and a wakeup pause.

Interrupt and inspect are requests, not state. When the host leaves the active state, it fails a
pending request at once. It removes a stored interrupt or inspect configuration before it accepts
a replacement, so an old Stop cannot interrupt a later prompt.

`hello` returns `lastSequence`, the highest sequence that the host accepted in this lease. The
new instance continues after it. Without this, the scheduled-turn behavior would reject its
observations as stale. Event IDs for native facts and receipts do not change, so a repeated fact has one effect. Control
acknowledgements use a counter that restarts with each instance. Their event IDs include a random
value for the instance, so an earlier receipt cannot reject them.

A shell that started before the reload has no creation event in the new instance. It stays
unknown unless existing evidence settles it.

## Plugin retry

`setup` must return quickly, because OpenCode waits for it before it serves the prompt. When the
first `hello` returns `already_active`, `setup` returns its cleanup function and retries in the
background. The delay starts at 250 ms and doubles to 5 seconds, for at most 60 seconds. The
event subscription stays open during this time, so new shells are kept within existing limits.

An instance that sent `activate` and then gets `already_active` treats itself as accepted,
because the host can have committed an activation whose reply was lost. The next configuration
poll confirms it. Startup sends one more `hello` after a lost reply, and activates again only
when the host accepts that `hello`.

Only `already_active` is retried. All other rejections stop the instance as they do now. Cleanup
stops the retry. Cleanup sends `release` only from an activated instance, waits at most one
second, and ignores errors.

A paused or overloaded process can become stale and then continue. An instance that receives
`instance_superseded` from a configuration poll sends one new `hello` with the same `instanceId`,
then `activate`, and polls from revision zero. Behaviors keep running. If the host rejects this
`hello`, another instance owns the lease and this instance stops.

## Unknown job label

The composer summary keeps its order: command wait, running jobs, process indicator. When none
of these is visible, an idle `opencode-acp` session shows the count of jobs that:

- have the state `unknown`, and
- have a `started_at` later than the latest loaded user message.

When the loaded message window has no user message, the time of its oldest message is the limit.
The count can then be too low, but it never includes jobs from an earlier message.

The label is a button without a spinner. It opens the existing History view: the overview panel
on desktop and the full-height drawer on phone. New copy uses all supported locales. No
workload state or server projection changes.

## Failure and compatibility

- If no replacement succeeds, ordinary chat continues and the label shows the uncertainty.
- If OpenCode restarts its server process inside one launch, the new process ID does not match.
  The integration stays off for that launch, as it does today, and the loss is logged.
- Retained agentctl processes keep their old host and plugin until they restart.

## Observability

The host logs one warning when an activated instance becomes stale without a release, and one
information entry for a release and for a replacement. Entries contain the lease ID, reason and
time without contact. They contain no directory, credential or command.
