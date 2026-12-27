---
status: draft
system: agents
created: 2026-10-31
updated: 2026-12-26
owners:
  - cfl
---

# Dynamic Circuit Health Requirements

## Requirements

### REQ-AGENTS-DYNAMIC-CIRCUIT-HEALTH-001: Shared circuit admission and readback

#### Acceptance criteria

- **AC-AGENTS-DYNAMIC-CIRCUIT-HEALTH-001.1:** While `features.dynamicAgentRouting` is enabled, a new dispatch or prompt for a concrete profile shall respect its own shared resource circuit and owner-release account hold. Refusal shall preserve the configured profile and model, shall not choose a successor, and shall not stop an already running turn. An expired timed suspension or restored half-open probe shall not indefinitely refuse a fixed-profile dispatch. The manual attempt in REQ-AGENTS-DYNAMIC-CIRCUIT-HEALTH-002 is the only exception to refusal.
- **AC-AGENTS-DYNAMIC-CIRCUIT-HEALTH-001.2:** A classified failure shall affect only the resource of the execution that produced it. Stale route generations, predecessor executions, unknown execution identity, and unclassified failures shall not charge another candidate. Recording a circuit shall not authorize failover after output or effects.
- **AC-AGENTS-DYNAMIC-CIRCUIT-HEALTH-001.3:** Fixed and dynamic profiles shall use the same shared circuit backoff policy. Enabling dynamic agents shall require no separate backoff opt-in. Existing routing selection, model order, exclusive probes, and owner-release holds shall retain their behavior. The default ladder and durable count contract are owned by AC-AGENTS-DYNAMIC-AGENT-ROUTING-001.20 and AC-AGENTS-DYNAMIC-AGENT-ROUTING-001.21.
- **AC-AGENTS-DYNAMIC-CIRCUIT-HEALTH-001.4:** A read-only API shall report a consistent copy of the live circuit state, resource scope, reason, next-attempt/probe time, retained failure count, and known recording time. A read shall not write, probe, retry, release, select, or launch. An unwired reader or failed read shall remain distinguishable from a real empty list.
- **AC-AGENTS-DYNAMIC-CIRCUIT-HEALTH-001.5:** The authorized integrated-control providers view shall display this installation-wide circuit readback, including open, half-open, and retained closed states. It shall distinguish loading, denied, unsupported, failed, and real empty reads; an empty list shall not claim provider reachability. A transient refresh failure may retain only the same authorized owner's dated snapshot, marked stale. Denied or unsupported reads shall clear it. Old-scope or cancelled reads shall not publish into a later control snapshot. Refresh shall follow the existing control read lifetime without polling.
- **AC-AGENTS-DYNAMIC-CIRCUIT-HEALTH-001.6:** The circuit view shall preserve desktop and phone readability, localization, and existing access boundaries. It shall not expose credentials, prompts, or raw logs. Provider-policy default/learned/override/effective budgets and their reset/display consumer remain a separate requirement; circuit readback shall not fabricate those values.

### REQ-AGENTS-DYNAMIC-CIRCUIT-HEALTH-002: Visible provider wait and manual attempt

**Intent:** A provider limit can end before its reported reset, for example after a plan upgrade. The user must see why a session waits, keep writing, and be able to try the provider again without a restart.

A **timed wait** is a fixed-profile suspension with a reset time. A **manual attempt** is one user's permission for one turn in one session during that wait.

#### Acceptance criteria

- **AC-AGENTS-DYNAMIC-CIRCUIT-HEALTH-002.1:** While an interactive fixed-profile session waits and has no unresolved recovery card, the chat shall show one notice above the composer with the provider, the reason, and the reset time in the user's locale. An unknown provider or reason shall use general wording. After the reset time passes, the notice shall say that the provider is being checked again. A wait alone shall not disable the composer, show the session as failed, or ask the user to resume. The notice shall disappear without a reload when the wait ends, and shall not be hidden by a collapsed composer.
- **AC-AGENTS-DYNAMIC-CIRCUIT-HEALTH-002.2:** A message sent during a wait, including the first message of a session that has not started, shall be kept once in that session's queue with its attachments, references, and plan mode. It shall be shown as queued, produce no error message, and be delivered after the wait ends under the existing queue auto-run setting. The queue's **Send now** action shall be unavailable during a wait; a refused request shall keep the entry.
- **AC-AGENTS-DYNAMIC-CIRCUIT-HEALTH-002.3:** A timed wait shall offer **Try now**. Activating it shall permit one turn in that session. With auto-run on, the next queued message shall be sent once and later entries shall stay queued until that turn ends. With auto-run off or an empty queue, the notice shall close, nothing shall be sent, and the next message that the user sends shall use the permission. No message shall be created or repeated. Other sessions on the same provider resource shall keep waiting.
- **AC-AGENTS-DYNAMIC-CIRCUIT-HEALTH-002.4:** When the permitted turn completes without a provider error, the wait shall end for every session on that resource. When the provider reports a limit again, the wait shall continue with the new reset time and the existing recovery card shall show the failure. Cancellation or an unrelated failure shall end the permission, shall not end the wait for any session, and shall show the notice again. A dispatch that fails before the provider receives the prompt shall keep the permission.
- **AC-AGENTS-DYNAMIC-CIRCUIT-HEALTH-002.5:** The user's **Resume session**, **Start fresh session**, and continue-from-history actions shall also grant a manual attempt. If the action fails to start the session, the permission shall be removed. Opening a task, automatic resume, plugin or system recovery, queue sweeps, and a backend restart shall not grant one. A restart shall discard unused attempts and retain the wait.
- **AC-AGENTS-DYNAMIC-CIRCUIT-HEALTH-002.6:** An owner-release hold has no reset time. Its notice shall say that the provider account needs attention and shall not offer **Try now**; the existing owner-release action remains the only release. Dynamic-profile and Office recovery shall not change.
- **AC-AGENTS-DYNAMIC-CIRCUIT-HEALTH-002.7:** During a request, **Try now** shall be disabled and show progress. A failed request shall keep the wait and queued messages, show an inline error, and allow another try. Repeated requests shall not permit a second turn or send a message twice. If the wait has already ended, the request shall succeed. A caller who may view but not prompt the session shall be refused.
- **AC-AGENTS-DYNAMIC-CIRCUIT-HEALTH-002.8:** Desktop and phone shall offer the same information and action, localized in every supported locale and usable by keyboard and screen reader. The action shall use the standard 28 px desktop height. On phones and coarse pointers it shall have a touch target of at least 44 px that is not clipped, with no horizontal page overflow.
- **AC-AGENTS-DYNAMIC-CIRCUIT-HEALTH-002.9:** A session locked by a wait recorded before this change shall become usable after upgrade without a manual repair. With `features.dynamicAgentRouting` off, behavior shall not change.

## Out of scope

- Detecting plan upgrades, polling providers, or trying automatically before the reset.
- Sharing one wait between profiles that use separate resource keys.

## System design

- [Dynamic circuit health](../system-design/dynamic-circuit-health.md)
- [Circuit backoff](../system-design/dynamic-circuit-backoff.md)
