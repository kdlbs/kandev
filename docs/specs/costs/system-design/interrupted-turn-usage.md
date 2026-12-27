---
status: draft
system: costs
created: 2026-12-22
requirements:
  - REQ-COSTS-CONVERSATION-USAGE-007
---

# Interrupted turn usage system design

## Boundary

This design extends [live acceptance](conversation-usage.md#live-acceptance-and-recovery)
and the [accepted usage decision](../../../decisions/2026-12-19-accepted-usage.md).
The task ledger transaction remains the only owner of counter advancement.
[Durable delivery failure](../../platform/system-design/durable-delivery-failure.md)
keeps ownership of terminal outcomes and storage pressure.

| Requirement                      | Sections                                         |
| -------------------------------- | ------------------------------------------------ |
| REQ-COSTS-CONVERSATION-USAGE-007 | Terminal usage, Restored balance, Coverage reads |

## Provider evidence

OpenCode 1.18.18 and 1.19.6 send `usage_update` after a prompt settles and after
`session/load`. They send no usage during a prompt. The amount is the cumulative
session cost from OpenCode's own message store. A failed prompt sends the update
and then returns an RPC error without token counts. A cancelled prompt returns a
normal response with token counts.

A checkpoint during a turn therefore has no provider data to save. The two
usable records are the update before a failed terminal and the balance replayed
at load.

## Terminal usage

The ACP adapter builds prompt usage in one helper for success and failure.
Every path that owns a prompt terminal consumes the pending sample. An error
event carries the result in its existing `usage` field. A returned prompt error
carries it to `SendErrorEventWithProviderError`. A suppressed or handed-off
prompt consumes nothing. Failed terminals never synthesize tokens from context
growth and never add a `missing_counter_endpoint` gap.

Lifecycle settles a raw `error` event without publishing it. For durable agent
delivery, the stream processor publishes one internal `prompt_usage` stream
event with the execution, prompt generation and captured turn ID before it
projects or acknowledges the terminal event. A failed publication leaves the
terminal event available for replay. Once the handoff succeeds, the terminal
lifecycle callback does not publish the same sample again. Non-durable delivery
keeps the direct before-settlement publish. The existing event ID from session,
execution and generation deduplicates replay. The orchestrator routes
`prompt_usage` directly to usage acceptance before activity and cancellation
guards. It never selects the active turn when the captured turn ID is absent.

## Restored balance

After each prompt the adapter keeps the consumed cumulative reading as the
baseline of the next sample. A load replay supplies the same field after a
restart. A baseline is thus present whenever the start of a turn is proved.

In the acceptance transaction, compare a present baseline with the stored high
water while holding the counter lock. If the baseline is greater, the difference
is spend that no turn recorded.

Select the predecessor: the latest turn in this session with a receipt for this
counter. Accepted receipts and gaps with reason `unknown_counter_interval` or
`missing_baseline` qualify even when the endpoint is unchanged; the accepted
sample still proves the cumulative balance at that turn. A `counter_decrease`
gap does not qualify because it does not establish a trusted endpoint.
Candidates are ended turns of the same session that started after the
predecessor and before the current turn, and that have no usage row.

| Evidence                                                              | Result                                                                      |
| --------------------------------------------------------------------- | --------------------------------------------------------------------------- |
| Predecessor and exactly one candidate                                 | One cost-only row for the candidate                                         |
| No predecessor, no candidate or several candidates                    | Gap receipt `unattributed_counter_interval`                                 |
| No counter row and a positive baseline                                | Gap receipt `unattributed_counter_interval`                                 |
| Positive baseline with no session or turn owner                       | Gap receipt `unattributed_counter_interval`                                 |
| Observed counter, restored start, no baseline, at least one candidate | Existing `unknown_counter_interval` gap for the current sample. Tokens stay |
| Observed counter, restored start, no baseline, no candidate           | Charge the current cumulative reading above high water                      |
| Counter with `observed = 0`                                           | Existing unknown interval rule. No recovery                                 |

The recovered row uses `provider_reported` cost, `partial` completeness, no
output token value and zero input tokens. It takes task, session, turn and usage
binding from the candidate turn. Its model stays empty when the turn has no
recorded model. Its occurrence time is the turn's completion time, so budgets
use the correct period. Commit the row, rollup, receipt, native retention and
Office obligation in the same transaction as the current event. Derive both the
row ID and the gap receipt ID from the counter key and turn ID or current event
ID. A retry then has no further effect.

A late terminal keeps its own event ID. After recovery its endpoint is not above
the high water, so it adds its tokens and no cost. Before recovery it advances
the counter and no difference remains.

A decrease keeps the existing `counter_decrease` rule. A new epoch has a new
counter key and cannot recover an older one.

This needs no table or column. The turn, counter and receipt tables hold all
required evidence, also after a crash that prevented any terminal processing.

## Coverage reads

Task and session totals gain `coverage_complete`. It is false when the scope has
at least one usage row or receipt and either condition is true:

- An ended turn has neither a usage row nor an accepted receipt.
- An `unattributed_counter_interval` or `usage_admission_failed` receipt exists.

The aggregate and coverage flag are read from one repeatable-read snapshot so a
recovery cannot make the response pair pre-recovery amounts with post-recovery
coverage.

A scope without any usage evidence stays complete, because the agent might not
report usage. The recovered turn itself reads as `partial` through the existing
turn projection. The Usage disclosure shows one localized note under the session
total when coverage is incomplete. For a gap-only session with no usage row, it
shows usage as unavailable beside the note and never presents numeric zero as a
measured total. An absent field from an older backend means complete. Office,
Stats and plugin contracts do not change.

## Failure and compatibility

No schema migration is required. An older agentctl omits error usage. The
restored balance still recovers its cost. An older backend ignores the field.

If disk pressure prevents the terminal from committing, no usage is invented.
Recovery occurs at the next accepted sample after load. If the session never
resumes, coverage remains incomplete.

Provider use of the same OpenCode session outside Kandev during the interval is
indistinguishable from the interrupted turn. The `partial` label records that
limit.

## Verification

Test each table row on SQLite and PostgreSQL. Test the adapter with an update
followed by an RPC error. Test the lifecycle and orchestrator dispatch path,
because a unit test of the adapter alone cannot prove publication.
