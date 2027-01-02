---
status: draft
system: costs
created: 2026-12-29
requirements:
  - REQ-COSTS-CONVERSATION-USAGE-008
  - REQ-COSTS-TOKEN-USAGE-006
owners:
  - kandev
---

# ACP v2 reported cost and estimates

## Data flow


REQ-COSTS-CONVERSATION-USAGE-008 is delivered by the [ACP upgrade](../../../plans/acp-schema-upgrade/plan.md).

Reuse the [task ledger](../../task-cost-ledger/spec.md), including its immutable events, counter baseline and existing admission identity. Factor the v1 addCumulativeCounterUsage logic and shared.DeriveUsageIdentity for both adapters. Keep transport, lifecycle, scoped opaque counter key, epoch, currency, verified start mode and explicit baseline. Associate each sample with the native session and attachment generation. Never key a counter solely by model. Convert decimal USD to checked subcents using the existing monetary conversion.

Merge cost in the same live and staged state as counts, independently of capacity. A verified fresh session may start at zero. On resume keep the verified native counter identity across process restarts. Pass the restored start mode and any valid replay baseline only after commit. Never substitute the first live sample as its own baseline. Reuse advanceExistingUsageCounterTx in usage_events_acceptance.go. Its observed durable high-water mark survives missing replay cost. The effective floor is the greater of that mark and a trusted same-counter replay baseline. Respect interrupted candidate recovery, unobserved counters and decrease guards. For a restored session with neither row nor trusted replay baseline use insertUsageCounterTx to record a missing_baseline gap and establish the first high-water mark. Never borrow a parent row for a fork.

Regression fixture with a durable USD 0.093245, no replay cost and a first live USD 0.098105 must preserve the difference (USD 0.004860 before ledger rounding). Assert the difference of the converted counter values using existing precision. Repeat delivery contributes nothing. Test the same trace without a prior row and with an unresolved interruption separately. Failed staging leaves the prior baseline intact. Omission retains state but creates no new charge. Null invalidates continuity. Malformed, negative, overflow, unverified identity, decreasing or non-USD samples produce no USD delta. Retain the durable high-water mark and apply the existing counter gap and recovery policy. Do not reset the floor on a decrease. An explicit valid zero is distinct from no sample. Isolate epochs across replacements. An idle sample outside a turn advances the session baseline only, with an attribution gap. Never carry it as spend into the next prompt. Late unmatched spend remains unavailable at turn scope.

Capture usage before releasing turn state. Share one finalizer across finishTurn, synthetic completion and error/cancel carriers. Populate AgentEvent.Usage or its existing error equivalent when evidence exists, even without counts. Pass through publishPromptUsage to the single writer. Empty evidence remains absent. Use stable admission keys across retries. A cumulative parent amount covers descendants. Child metrics retain their scope, with covered amounts excluded from additive totals.

For a Claude turn with counts and reported spend, attach counts and counter to one terminal observation for a single model. For multiple models or children store scoped count observations and one counter observation without duplicate counts. Suppress overlapping pricing in the projection. If reported spend arrives after an estimate with proven matching scope, prefer it via reconciliation over immutable evidence, never add both or rewrite the event. Without provable overlap keep uncertain ranges separate and mark coverage partial. Treat session history and plugin recovery as alternative evidence for the same coverage. Show provider-reported USD, calculated estimates with model and catalog, measured zero, partial coverage and unavailable distinctly in conversation usage, including after reload.

## Model calls

Use the [normalization and pricing rules](token-usage.md#normalize-draft-acp-v2-model-calls) when a turn carries token deltas.

Claude may include internal Haiku work in cumulative cost and cumulativeUsage that never appears in token_usage. Keep the reported amount and the observed call counts. This difference alone is not a gap. Do not fabricate calls, require equality or add cumulativeUsage. Model-less Codex estimates use only the qualified terminal metadata described in the token design.

A turn can report cost with no token deltas, such as a context compaction. Label it with the root conversation's last known model. A root token report names that model whether or not the agent qualifies for token counting, and the operator intake switch disables this source. `_meta.quota.model_usage` on a root idle state applies on arrival and never replaces a reported name. A changed model selection or a new session forgets the model. A resume of the same session with the same selection keeps it. A record without reported cost, such as a counter gap, stays unlabelled.
