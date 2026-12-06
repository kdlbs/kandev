---
status: draft
system: agents
requirements:
  - REQ-AGENTS-DYNAMIC-AGENT-ROUTING-002
created: 2026-09-28
updated: 2026-10-12
owners:
  - cfl
---
# Repeated Unclassified Fallback Design

## Purpose and boundaries

The agent system owns candidate selection and durable route state.
This design extends [dynamic routing](dynamic-agent-routing-01.md), with a narrow exception to the shared provider policy.
The [decision](../../../decisions/2026-09-28-repeated-unclassified-fallback.md) records the accepted boundary.
The [implementation package](../../../plans/dynamic-unclassified-fallback/plan.md) and its three work orders are complete.
The [empty turn package](../../../plans/upstream-no-result-dynamic-turn/plan.md) adds the empty normal turn end origin.

## Requirement mapping

| Requirement | Sections |
| --- | --- |
| `REQ-AGENTS-DYNAMIC-AGENT-ROUTING-002` | Configuration, Evidence admission, Empty turn ends, Streak lifecycle, Integration, Compatibility and presentation |

## Configuration

Extend each candidate's `routingpolicy.Document` and `dto.DynamicAgentPolicyDTO` with optional `unclassified`:

```json
{"enabled": true, "consecutive_failure_threshold": 3}
```

Retain document version 1 for this additive field. Old readers fail closed by ignoring the extension.
Absent or null means disabled. Canonical disabled form uses `enabled: false` and threshold zero.
Enabled thresholds are integers from 2 through 10. Reject disabled nonzero thresholds and malformed sections.
The sample threshold is illustrative, not an enabled default.
Backend DTO normalization and `routingpolicy.ValidateDocument` must use matching validation rules.
Legacy rule conversion never enables this extension.

Add `disable_unclassified_fallback` to workflow step models, requests, export definitions, and event payloads.
Use a non-null database boolean with false default, through the repository's existing dialect-compatible migration mechanism.
Update requests use presence semantics: omitted preserves, false clears, true sets, and explicit null is invalid.
Old imports omit the field and receive false. Export/import and repository synchronization retain true and false.
Step read failures block admission. A task with authoritatively no step has no step veto.

This is saved candidate policy, not a new runtime feature flag. Existing dynamic-routing availability gates remain authoritative.

## Evidence admission

Do not set `routingerr.Error.FallbackAllowed` globally for unknown errors.
`routingpolicy.Evaluate` currently gates both semantic eligibility and safety through that flag.
Add a separate typed failure context for the exception, with a zero value that refuses admission.
The conductor and orchestrator supply the context from their trusted launch or terminal-event boundary.
Client-submitted events and diagnostic prose cannot supply it.

The context carries execution scope, session, step, route generation, concrete profile, attempt identity, phase, and effect evidence.
Prompt attempts use concrete execution ID plus nonzero prompt generation.
Pre-execution startup attempts receive a unique attempt ID before launch and retain it through all error wrappers.
No attempt ID can be synthesized at error-consumption time.

Eligible origins are:

- `unknown_provider_error` from an authoritative terminal provider result, before any output or effects.
- `agent_runtime_error` from a proven agent process-start or session-initialization failure, before prompt dispatch.
- `agent_runtime_error` at `prompt_send` from an empty normal turn end, as defined in [Empty turn ends](#empty-turn-ends).

A generic task launch error, a missing phase, or an arbitrary wrapped `errors.New` is not proven agent startup failure.
The startup boundary must distinguish agent process/session initialization from executor, repository, and task preparation.
All other unclassified codes remain excluded in this version.
User denial, cancellation, managed-runtime policy errors, and resume corruption remain vetoes even during startup.
Known transient and hard errors continue through the existing evaluator without altered flags or classification.
Low semantic confidence alone is not proof of unsafe execution, but missing or conflicting provenance always refuses admission.

Task ownership must positively exclude Office runs and utility invocations.
Do not infer task scope only from a session ID or the absence of an Office field in a partial DTO.
Revalidate the current step, route generation, and concrete candidate at the durable transition boundary.
Use the current cancellation/settlement owner so a step change or stop cannot race a successor launch.

## Empty turn ends

A prompt turn can end normally with stop reason `end_turn` and no error frame, yet produce no assistant answer text, plan content, or tool activity/effects. Reasoning-only turns also have no final result.
Error paths never see it, so without this origin a candidate that keeps returning empty completions is never counted.

The orchestrator's stream completion handler is the only producer of the `empty_turn_completion` origin.
It runs before the ordinary completion follow-up and while the process-local prompt evidence for the turn still exists.
It produces evidence only when all of these hold:

- the completion is not a terminal replay, the stop reason is exactly `end_turn`, and the frame is not marked as an error;
- the prompt attempt is a dynamic task attempt whose execution ID and nonzero prompt generation own the session;
- that attempt has known evidence with no answer/plan output and no effects;
- no cancellation is in flight for the session;
- the current concrete candidate has an enabled `unclassified` policy with a valid threshold;
- the workflow step is known and does not veto the policy.

Assistant text or plan content on the completion frame itself is output, even when no earlier stream event carried it. The current prompt evidence records that output and clears a previous failure streak through the existing fenced reset boundary.

Record reasoning separately from answer output in the process-local attempt evidence. Only the normal empty-completion producer may exclude reasoning from its output check. Generic provider/runtime failure evidence continues to treat reasoning as observed output, and tool effects remain a veto in both paths. Reasoning alone does not create a pending success reset, so consecutive reasoning-only empty completions can reach the existing threshold.

If any precondition fails, the handler does nothing and the completion keeps its existing behavior.
The policy and step checks happen before routing because the engine treats a current ineligible failure as a manual-recovery stop.
Without them, a disabled or vetoed profile would newly stop on every empty turn.

The producer builds an unclassified `agent_runtime_error` failure at `prompt_send` and passes typed evidence through the existing failure route.
Its attempt identity is the existing prompt attempt identity: concrete execution ID plus prompt generation.
The origin carries no provider diagnostic, so the `DiagnosticComplete` and provider identity requirements are waived for this origin only.
Every other origin keeps both requirements.

Its fingerprint is a fixed, versioned tuple of code, origin, phase, and a constant non-secret label that represents `end_turn`.
It contains no transcript, diagnostic, or prompt text.
Consecutive empty ends on one candidate therefore match each other and never match a provider or startup diagnostic.

A handled empty end with a launched successor skips the ordinary completion follow-up, as the error path does.
Below the threshold, the route records the count with `action_required` and the ordinary completion follow-up still runs.
If the route declines, the ordinary completion runs unchanged.

A counted empty end must not clear its own count.
The orchestrator records the counted execution ID and prompt generation for the session.
The later successful completion or process exit for that same turn consumes the record instead of clearing the streak.
A new turn start retires the record, and the identity check prevents a later turn from consuming a stale one.

This origin does not cover a post-start runtime failure that arrives before any result without a complete diagnostic.
Such failures retain manual recovery.

## Matching identity

Count identical diagnostics, not merely identical classes or candidate IDs.
A versioned fingerprint includes code, trusted origin, phase, provider identity, and the complete diagnostic text after whitespace normalization.
Empty turn ends use the fixed tuple in [Empty turn ends](#empty-turn-ends) instead.
Retain the case and punctuation. Do not strip timestamps, paths, IDs, or variable suffixes to manufacture equality.

Before hashing, apply the existing diagnostic sanitizer and bounds.
Only a nonempty diagnostic of at most 1024 UTF-8 bytes that requires no redaction or truncation can qualify.
The producing boundary must attest completeness before a lossy projection.
An already sanitized projection without this attestation cannot prove identity and remains manual.
Persist only the SHA-256 fingerprint and bounded structured identity fields, never raw diagnostic text.
This deliberately sacrifices coverage when diagnostics contain sensitive or unstable identifiers.

## Streak lifecycle

Extend `dynamic.PolicyState` in `RouteState.PolicyStateJSON` with a versioned streak record:

- concrete candidate and logical profile IDs, profile version, and step ID,
- fingerprint and count, bounded by the configured threshold,
- last accepted attempt identity and its route generation.

Missing old JSON means no streak. Malformed streak data fails closed.
The record belongs to one task session, not to shared health or candidate configuration.
A failure can extend the record only after all currentness and safety gates pass.
A different eligible fingerprint starts a new count of one.
A duplicate attempt or stale generation changes nothing.
A current ineligible failure clears the count and enters manual recovery.

Below threshold, persist the count with `action_required`. Do not create a timer.
An explicit retry of the same candidate preserves the count across the route generation change.
A successful process launch alone does not clear a streak for prompt failures.
Successful turn completion, output, or tool activity clears it through the same current-attempt fencing.
For a startup streak, successful initialization clears it before prompt dispatch.
Explicit stop, candidate/profile/step changes, profile-version changes, policy disabling, or step veto clear it.

Prompt output and effects update the in-memory safety evidence as their original
events arrive. Answer output and effects mark one coalesced pending clear intent
per session; reasoning alone does not. Raw callbacks do not read or write
route state. Transcript projections are not evidence sources and never create
another clear intent. Persist a pending clear at a real tool-call boundary,
terminal-failure decision, successful completion, explicit stop or before a
replacement prompt begins.

If a reset read or write fails, retain the intent. A terminal failure with an
unresolved reset remains in manual recovery and does not advance the candidate
or the streak. A captured intent is discarded without writing when its route
generation, candidate or logical profile is no longer current. Before route
identity has been captured, apply the intent only while its exact prompt
evidence and generation still own the session; if that proof is lost, retain
the intent and fail closed. A manager-owned successful completion is an
independent clear reason: clear the current route once, and retire an older
pending intent only after that persistence succeeds. A stale completion does
no repository reads or writes. Permanent session deletion retires any retained
pending intent only after the session row is deleted successfully; a failed
deletion preserves it.

At threshold, claim the next candidate once, in configured order, using the existing route transaction.
Do not wrap, open a shared circuit, or transfer the count to the successor.
Persist continuation and attribution before downstream launch, as current routing requires.
If selection, persistence, or continuation fails, expose manual recovery without launching an unrecorded successor.

Restart restores committed counts but never reconstructs missing in-flight safety evidence.
Only a new attempt can extend the streak after restart.
Manual recovery must preserve the record in both selection and action-required repair paths.
Generation-and-status compare-and-swap protects concurrent handling of the same failure.
Repeated delivery while already `action_required` must not increment again.

## Integration

`dynamic.Engine.preparePolicyFailure` owns streak evaluation and policy snapshots.
`applyPolicyFailure` owns fenced persistence and successor selection.
Extend `Conductor.nextAfterLaunchFailure` so eligible unknown failures reach evaluation before the current `ActionFor`/`FallbackAllowed` shortcuts reject them.
Extend `RouteAfterFailure` and `ProfileExecutionResolver` to carry typed context, without permissive defaults for existing callers.
`ProfileExecutionResolver` also reports whether a concrete candidate has an enabled, valid unclassified policy, for the empty turn precheck.
The stream completion handler in `orchestrator/event_handlers_streaming.go` calls the empty turn producer.

`orchestrator/dynamic_evidence.go` remains the authority for prompt output/effect evidence.
The backend route-action handler preserves a same-candidate streak through manual retries.
Workflow step gates must reach both synchronous startup failures and asynchronous terminal failures.
Existing callers without an eligible context retain their current behavior.

## Compatibility and presentation

Workflow storage, task-side step projections, import/export, copy/sync paths, HTTP/WS handlers, and `stepevents.payload` retain the optional veto.
Use the existing profile-session-policy fields as a propagation reference, including frontend step event types and state merging.
Candidate policy API serialization, browser normalization, editor drafts, and save requests preserve the new section.
A browser edit of unrelated settings must not disable an API-configured policy.

The dynamic profile editor renders one unclassified policy per candidate inside each expanded candidate row: a switch and a bounded consecutive-failure threshold (2 to 10), with a summary above the transient, hard and unclassified policy editors and an invalid threshold annotating the save reason. A profile-wide apply control sets every candidate to enabled with a threshold of 2, leaving candidate order, model options, and the transient and hard policies unchanged. Desktop and phone use the existing manual recovery and route-change presentation; the workflow veto is unchanged.
The parent agent setup save flow validates the current dynamic draft with the same unclassified-policy predicate as the standalone editor. An enabled fractional or out-of-range threshold blocks the shared Save and exposes the threshold validation reason; valid and disabled policies retain their existing save behavior.
Public documentation must explain API configuration, threshold counting, the workflow veto, and the conservative eligibility limits when implementation ships.

## Verification boundaries

Pure policy tests prove defaults, bounds, matching, and threshold decisions.
Engine/repository tests prove restart, resets, deduplication, and generation/status races.
Conductor/orchestrator tests prove actual evidence admission, not caller-supplied true booleans alone.
API and workflow tests prove round trips and veto propagation.
Desktop and mobile E2E seed the policy through the API and exercise existing recovery controls.
