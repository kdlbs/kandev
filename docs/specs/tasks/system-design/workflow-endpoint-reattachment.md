---
status: current
system: tasks
created: 2026-12-28
requirements:
  - REQ-TASKS-STEP-AUTHORITY-001
  - REQ-TASKS-WORKFLOW-STEP-AGENT-START-OWNERSHIP-002
  - REQ-TASKS-WORKFLOW-SESSION-SETTINGS-001
owners:
  - kandev
---

# Completion endpoint reattachment

This extends the [adapter boundary](workflow-completion.md#real-adapter-boundary-and-rollout) for AC-TASKS-STEP-AUTHORITY-001.2. It defines how a reused conversation gets the endpoint for its next routed prompt, and what happens when it cannot. See the [requirements](../requirements/workflow-completion.md), [plan](../../../plans/load-only-completion-endpoint/plan.md) [re-adoption fix plan](../../../plans/readopted-session-capabilities/plan.md) [unprompted conversation fix plan](../../../plans/unprompted-conversation-rebind/plan.md) and [model preservation fix plan](../../../plans/reattachment-model-preservation/plan.md).

## Choosing the path

REQ-TASKS-STEP-AUTHORITY-001

Use what the client negotiated on this connection, in this order:

1. Agents declared to cache their MCP connection resume on a fresh transport process and require `session/resume`.
2. Clients that advertise `session/resume` reattach in place. So do clients that advertise `session/load` when the agent declares that a running process accepts it.
3. Clients that advertise only `session/load` restore the same conversation on a fresh transport process, if the agent declares native restore and a running process does not accept a load. This includes operator-registered ACP agents.
4. Any other client gets no endpoint. The reason is `unsupported`.

### Capabilities after re-adoption

Unknown capabilities are not declined capabilities. A backend that re-adopts a surviving agent has a new agentctl client that never sent `initialize`, so it must learn them before it chooses a path.

- Read them from the authenticated `GET /api/v1/agent/session` response, which reports what the live adapter negotiated. Do this once, when a routed prompt first needs a path, for every executor that can re-adopt a session.
- Never send `agent.initialize` to a session that is already running. It opens a second ACP connection on the live agent's standard input and output.
- Agentctl reads the native conversation ID and the capabilities from one captured adapter. If the adapter, its process generation or its status changes during the read, it omits the capabilities. It never combines values from two adapters.
- Accept the values only from a running agent whose instance, Kandev session and native conversation match the execution. Also match the incarnation and harness generation when the execution has recorded them. Limit the read to two seconds.
- If the read fails, does not match, or omits either value, as an older agentctl does, the reason is `unverified`. Keep the capabilities unknown, so that the next attempt reads them again.
- Use `unsupported` only when the capabilities are known and, with the agent's declared runtime behavior, allow no path.

### Conversations that never received a prompt

REQ-TASKS-WORKFLOW-STEP-AGENT-START-OWNERSHIP-002

A provider can save a conversation only after its first prompt. Codex does. Paths 1 and 3 stop the process, so such a conversation cannot be loaded afterwards. A context reset immediately before a step prompt always leaves one.

- Lifecycle records that a conversation is unprompted when this execution creates it with `session/new` or an in-place reset. The record clears before any prompt or steer request is handed to agentctl, and stays cleared if the outcome is unknown.
- A loaded, resumed or re-adopted conversation is never recorded as unprompted. Without the record, paths 1 and 3 restore the conversation as before. A failed restore never creates a replacement.
- For an unprompted conversation, paths 1 and 3 keep their checks and process restart, then send `session/new` with the new turn's endpoint instead of `session/load`. Model, mode and options are restored as after a context reset. Nothing is lost, because the conversation has no content. Path 3 requires the same [attachment proof](#attachment-proof-on-path-3) from `session/new` as from `session/load`. Without it the new ID is still committed and the reason is `unverified`.
- The native ID changes. The orchestrator verifies the committed identity before the bind and allows the replacement only if that succeeds. Without this permission, lifecycle returns an error before it stops the process.
- Before the prompt is sent, the orchestrator commits the new ID, resume token and generation through the [context reset rebind](../../agents/system-design/harness-session-continuity.md#in-place-context-reset). If the commit fails, the prompt is not sent and admission stays blocked for the existing reset reconciliation.
- Path 2 keeps the process and is unchanged.

The record is held in memory. After a backend restart between a reset and the first prompt, the restore is attempted and can fail with the existing recovery actions.

### Model settings during reattachment

REQ-TASKS-WORKFLOW-SESSION-SETTINGS-001

Reattachment can reset the model, mode and options in the agent. Kandev captures them before it and applies them again after it. This also applies to an MCP update of an idle session and to Cursor MCP recovery.

- Capture from the newest state reported for the current native conversation. The execution cache follows queued `session_models` events, so after a confirmed model change it can still name the provider default. The agentctl client remembers the state in a confirmed `set_model` reply. Use that state when its settings generation is higher than the cached one. Otherwise keep the cache.
- A saved session model still takes precedence over the captured live model.
- After reattachment, cache the model state from the reply before the restore evaluates the model policy. A backend that re-adopts a surviving agent has no catalog until then. If the reply has no model state, keep the cached catalog. Do not wait for an event, because reattachment holds the prompt lock.
- Report a missing model catalog only after evaluating the reply.
- Capture with the agentctl client that the caller has leased. Never acquire the client lease again while holding it. A waiting stop or replacement would block the second acquisition and never proceed itself.

## Restart safety on path 3

Stop the process only with positive evidence that nothing it started is still running.

- Measure from the first prompt dispatched to this agent process, or from session attachment if there was none. Never measure from the latest prompt. Work from an earlier turn would then look settled while it still runs.
- Keep that baseline for the life of the process. Loading the same conversation again must not move it.
- Treat an active prompt, a scheduled wakeup or unresolved background work in the adapter as live. Those can exist without a process. The adapter releases a finished prompt shortly after it reports completion, so wait up to 500 ms for it to become idle.
- Use the provider workload probe. It covers descendants and detached processes that carry this process's marker, and it returns unknown when it cannot read that marker. It has Linux, macOS and Windows implementations.
- Restart only on `settled`. Live, unknown, timed out and failed probes, and an agentctl without this probe, all keep the process. The reason is `background_work` for a live result and `unverified` for the others.
- Use a separate agentctl action for this probe. An older agentctl must reject it, not answer for the latest turn only.

## Attachment proof on path 3

A successful `session/load`, or `session/new` for a replacement, is not enough. Agentctl waits up to 10 seconds for an MCP `initialize` on the new route and reports the result with the response. Without it the reason is `unverified`. The conversation is loaded in both cases, so restore its model, mode and options before returning the reason. If the prompt is then sent, its route stays valid. A client that connects later in that turn names the right turn and passes the normal checks. If the prompt is held, see [held turns](#held-turns).

If the restore of a prompted conversation fails after the stop, do not send the prompt, create a new conversation or record the endpoint as attached. Use the existing session recovery.

## Dispatch without an endpoint

| Prompt | Step requires a completion signal | Step does not |
| --- | --- | --- |
| Sent by a person, directly, from the queue or with Send Now | Send | Send |
| Created by Kandev, such as a step start or a wait result | Hold | Send |

A step without the signal advances from the stamped turn end, so it does not need the endpoint.

A held prompt stays in the session queue and is not retried in a loop. Queue head selection skips it, so it never blocks a direct message or the entries behind it, and those entries keep their normal delivery guarantees. Saving it must not resume the session, even if the execution has disappeared. If the prompt absorbed a queued handoff, the saved prompt is the only copy.

When a turn ends without a workflow transition, release a `background_work` hold for one new attempt, because that work can finish. `unsupported` and `unverified` holds wait for a person. Another automatic restart would not change those results. Send Now sends any held prompt as a person's prompt. Classify by who created the queue entry. The launch origin is not enough, because queued messages from people are also dispatched as automatic.

Write one notice in the conversation for each held prompt and reason. Store a stable reason code. The web client uses it to choose the translated text, because only `background_work` is temporary.

Save the workflow entry with the held prompt. Check it before every later dispatch, including Send Now. If the task has left that entry, or entered the same step again, discard the prompt without sending it. The end of a turn also releases such a prompt, so that dispatch can discard it. When Send Now combines several entries, check each one and leave out those from an earlier entry.

### Held turns

The endpoint is bound before the prompt is accepted, so a held prompt already has a turn. That turn was never sent and must not own anything.

- On a hold, mark the turn as lifecycle-only and close it, in one write. Current-turn lookups already skip these turns.
- Do not delete it. The prompt's message is recorded before the endpoint is bound, and that message needs its turn. Closing it without the mark is not enough either, because a closed turn is still the latest owner turn and could accept a late call.
- Mark only a turn that this dispatch opened. If the prompt joined a turn in which the agent already ran, leave that turn and its workflow entry stamp unchanged.
- Refuse a call through a marked turn's route with the existing unavailable message, and change nothing. Do not fall back to another turn.
- The previous turn is the latest again. A late call through its own route keeps the rights it had before the hold.
- Each new attempt opens a new turn and attaches a new route.

## Refusals

When a prompt is sent without an endpoint, record the reason on its turn. At admission, if the caller is the committed owner and the latest turn belongs to the current entry and carries a reason, the refusal explains it:

| Reason | Guidance |
| --- | --- |
| `unsupported` | Permanent for this conversation. Move the task manually or continue the step in a new conversation. |
| `background_work` | Temporary. Prompt again after the background work ends, or move the task manually. |
| `unverified` | The connection could not be confirmed. Prompt again, or move the task manually. |

Without a recorded reason, or when the turn lookup fails or finds no turn, keep the existing unavailable message. Do not guess that the connection is detached. Peers get the existing owner message.

Never accept a call by session identity alone. A delayed call from an older turn has the same session, so it could complete newer work.
