---
status: draft
system: agents
requirements:
  - REQ-AGENTS-COPILOT-BACKGROUND-EVENTS-001
---

# Copilot background events system design

## Purpose and boundaries

This design adds one event to the Copilot subscription defined by
[native compaction](copilot-native-compaction.md#transport-prerequisite-and-negotiation).
The adapter translates it into the shared
[background work](background-work.md) records. Consumers do not change.

It extends the shell tracking merged in
[PR #6174](https://github.com/kdlbs/kandev/pull/6174), which records launches by
Copilot shell ID and settles them from later shell results.

| Requirement | Design section |
| --- | --- |
| REQ-AGENTS-COPILOT-BACKGROUND-EVENTS-001 | Observed event; Recognition and settlement; Compatibility |

## Observed event

With `system.notification` in `_meta["github.com/copilot"].events`, Copilot CLI
1.0.129 sends this data through `github.com/copilot/sessionEvent` when a shell
ends:

| Field | Use |
| --- | --- |
| `kind.type` | Must be `shell_completed` |
| `kind.shellId` | Finds the tracked launch |
| `kind.exitCode` | Retained outcome |
| `kind.description`, `kind.startedAt` | Not used; the launch already has them |

It arrives just before the first tool call of the resulting wakeup.
`session.background_tasks_changed` has empty data, `assistant.turn_start` arrives
after that first call, and `session.idle` arrives only after jobs finish. None adds
usable evidence, so none is subscribed.

## Recognition and settlement

Add the type to `clientCapabilitiesForAgent` and `knownCopilotNativeType`. Decode
the data in `dialect_copilot_session_events.go`. Accept only a root event with
valid `shell_completed` data for the active native session. Resolve the shell
using both native session ID and shell ID in `copilotShells`.

Dispatch through `applyCopilotNativeEvent` on the existing ordered worker. Look up
`copilotShells` by native session and shell ID, remove the entry and use the shared
settlement path from #6174. The map outlives prompt completion and cancellation,
so a late report still finds its launch. The first source to report wins: a
subsequent native report or shell result finds no entry and does nothing.

Settlement emits an update for the original launch call. Lifecycle correlation
marks it as a settled tool update, so the turn-identity and wakeup-hold guards
treat it as historical output rather than turn content. The report does not
release or clear a wakeup hold. Missing or non-integer `exitCode` settles the
shell as ended with no known outcome.

Lost events of this type do not reduce compaction coverage, so
`copilotNativeEventAffectsCoverage` continues to return false for them.

## Compatibility

`copilotRuntimeQualified` still controls the subscription. A runtime that ignores
the added name sends nothing, and shell-result recognition remains the fallback.
Silence is not evidence that a shell runs or has ended.
