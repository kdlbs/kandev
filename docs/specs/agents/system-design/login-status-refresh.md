---
status: current
system: agents
requirements:
  - REQ-AGENTS-LOGIN-STATUS-001
---

# Sign-in status refresh system design

## Purpose and boundaries

The agents system owns agent sign-in status. The login PTY manager owns session
lifetime and only reports that a session ended.

## Requirement mapping

| Requirement | Design section |
| --- | --- |
| `REQ-AGENTS-LOGIN-STATUS-001` | [Control flow](#control-flow) |

## Components and responsibilities

- `loginpty.Manager`: invokes its exit callback for every ended session.
- `backendapp.buildLoginPTYServices`: forwards the agent ID to the agent
  settings controller after discovery invalidation.
- Agent settings controller: refreshes host capabilities and broadcasts the
  available-agents snapshot.
- Web: the existing `agent.available.updated` handler updates cards and pickers.

## Data and contracts

No new API, event or stored data. Two capability results exist: the agent-level
host result and per-context profile results. Profile refresh does not publish
the agent-level result, so clients cannot be relied on to refresh it.

## Control flow

```text
session ends -> exit callback -> invalidate discovery
             -> (inference agent only, asynchronous) host Refresh(agent)
             -> broadcast agent.available.updated
```

The server triggers the check so that dialog dismissal, profile-page sign-in,
disconnected browsers and timeouts follow one path.

## Failure and recovery

The check is asynchronous and time-bounded, so session cleanup and backend
shutdown do not wait for it. A failed check is logged and the current snapshot
is still broadcast. A client Done action may refresh the same agent at the same
time; both observe the same credentials and the later publication wins.

## Persistence

None. Capability results remain in memory.

## Security

No credential is read or logged by this path. The check uses the existing probe
and its execution-policy admission.

## Observability

Existing capability probe logs, plus a debug log when the refresh fails.
