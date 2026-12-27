---
status: draft
system: tasks
created: 2026-12-26
requirements:
  - REQ-TASKS-STEP-AUTHORITY-001
owners:
  - kandev
---

# Self-started turn completion

This extends [source correlation](workflow-completion.md#source-correlation-and-late-delivery) for AC-TASKS-STEP-AUTHORITY-001.3. See the [requirements](../requirements/workflow-completion.md) and [plan](../../../plans/self-started-turn-completion/plan.md).

## Turn continuation

REQ-TASKS-STEP-AUTHORITY-001

A self-started turn runs in the transport that still holds the endpoint of the last prompted turn. The endpoint cannot be replaced while the agent is running, so the backend records the relationship instead.

- When delivery output creates a turn, stamp the owner epoch for its actual session and `workflow_invocation_turn_id` in the same transaction as the turn. The value is the immediately preceding turn, skipping lifecycle-only turns and counting an accepted prompt that is not yet published, or the value that turn already carries, so consecutive self-started turns name the same prompted turn. Write it only when both turns have the same step, entry and owner epoch. Every self-started turn carries the field, empty when it continues nothing, so a later turn does not treat it as prompted. Prompted turns never carry it, even when later stream events add a delivery origin to them.
- Cover both creators: canonical projection, and ordinary turns opened by a stream event such as a tool call. Pass the delivery origin of the latter at creation, not in a later patch.
- At admission, resolve a bound invocation to the latest turn only when that turn names it and step, entry and owner epoch all match. Otherwise keep the bound turn, which the existing owner guard rejects. Completion and workflow waits share this resolution.
- The resolved turn becomes the signal source. Claim, settlement and movement keep their existing checks. A canonical output turn advances at its idle terminal. A turn opened by a tool call has no canonical proof, so the [signal watchdog](workflow-explicit-completion-signal.md#asynchronous-acp-turn-settlement) applies its stored signal. Never infer a continuation for turns created before this field existed. A canonical output turn without the field is never named as the prompted one. An older turn opened by a stream event cannot be told apart from a prompted turn, so a self-started turn that follows it in the same step, entry and owner epoch can name it. No endpoint is bound to such a turn, so the call is still refused. A retry through a retired endpoint can still read the exact receipt of a turn that continued it; it grants no new claim.

This applies the [entry-bound delivery decision](../../../decisions/2026-10-22-entry-bound-delivery-turns.md) to routed owners.
