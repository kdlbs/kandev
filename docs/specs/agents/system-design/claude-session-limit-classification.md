---
status: current
system: agents
updated: 2026-12-31
requirements:
  - REQ-AGENTS-CLAUDE-SESSION-LIMIT-001
---

# Claude Session-Limit Classification System Design

## Purpose and boundaries

Agents owns this provider signature and the shared reset parser.
Platform recovery and dynamic routing consume the existing classification contract.
Provider classification remains unchanged; the orchestrator projects its typed
result into the existing localized quota recovery surface.

## Requirement mapping

| Requirement | Design sections |
| --- | --- |
| `REQ-AGENTS-CLAUDE-SESSION-LIMIT-001` | [Classification](#classification), [Reset clock](#reset-clock), [Consumer integration](#consumer-integration), [Quota recovery surface](#quota-recovery-surface), [Usage-limit bar](#usage-limit-bar), [Usage-limit history row](#usage-limit-history-row), [Compatibility](#compatibility) |

## Components and responsibilities

- `internal/agent/runtime/routingerr` owns provider rules, `Classify`, reset parsing, and error invariants.
- `internal/agentctl/server/adapter/transport/acp` projects terminal ACP errors through `ProviderErrorFromError`.
- `internal/orchestrator.classifyKanbanFailure` passes the agent identity, projected message, structured reset hint, and provider diagnostic observation time to the classifier.
- `internal/orchestrator` promotes a validated high-confidence Claude quota
  diagnostic to existing recovery-message metadata without changing its
  classification or transcript content.
- `apps/web` renders the existing `ProviderQuotaRecovery` card for retained
  failures and the usage-limit bar for settled ones from that typed metadata.
- `internal/agent/runtime/dynamic.Engine` applies saved policies and shared credential circuits.

## Classification

Add the provider-scoped rule `claude.stderr.session_limit.v1` before the existing Claude rate and subscription rules.
Its bounded expression is `(?i)\b(?:you['’]ve|you\s+have)\s+hit\s+your\s+session\s+limit\b`.
It yields `CodeQuotaLimited` and `ConfHigh`.
Existing invariants assign `ClassHard`, enable fallback and the classification's retry flag, and leave user action false.
The retry flag alone does not authorize replay.

Keep the period word `session` explicit.
A generic period-word expression also matches `you've hit your rate limit`, incorrectly changing a transient throttle to a hard quota error.
Other period signatures require captured evidence before expansion.
Claude's weekly notice is captured evidence (`Internal error: You've hit your weekly limit · resets 4am (<zone>)`).
Add `claude.stderr.weekly_limit.v1` with the same shape as the session-limit rule and the explicit period word `weekly`.
Clock-only reset parsing applies to the session and five-hour rules.
A weekly reset can be days away, so its clock alone does not identify the date.
Structured HTTP status runs before provider rules, with the existing explicit hard-quota exception for HTTP 429.

Criteria .9 through .11 add `claude.stderr.five_hour_limit.v1` and `claude.stderr.usage_limit.v1`.
Keep these rules separate because only the five-hour wording establishes a renewal period for clock inference.
Use `mustRuleOutsideMarkdownFences` with a diagnostic-line anchor and horizontal whitespace.
Accept the complete second-person phrase and the established optional error labels.
Keep existing credit and session rules ahead of these additions, and keep the new rules ahead of the rate rule.
Add both rule IDs to `hardQuotaRuleOutranksRateStatus` so HTTP 429 cannot relabel explicit quota exhaustion as a transient throttle.
Other structured signals retain precedence.

## Reset clock

Keep `parseResetHintAt(text, now)` for the existing dated `try again at` format and its year-resolution behavior.
Use the existing clock-only parser for `claude.stderr.session_limit.v1` and `claude.stderr.five_hour_limit.v1`.
Do not broaden the existing offset parser to load arbitrary zone strings.

The new branch accepts `resets 11:10am (Europe/Helsinki)` and `resets 11am (Europe/Helsinki)`.
It requires an AM/PM suffix, validates hours 1 through 12 and minutes 0 through 59, and requires balanced zone parentheses.
Preserve timezone-name case when calling `time.LoadLocation`.
Accept UTC and valid slash-separated IANA location names, including names with multiple components.
Reject `GMT`, `Local`, abbreviations such as `EET`, unknown names, absolute paths, dot-prefixed path components, and malformed names.
Use the standard `time/tzdata` fallback so packaged binaries do not depend on host timezone files.

Resolve the clock against `Input.OccurredAt`, which carries the diagnostic's existing provider observation time; use classification time only when that field is zero.
Do not roll an elapsed reset forward again when classification is delayed.
Convert the observation time into the explicit location before selecting the calendar date.
Use calendar dates rather than adding twenty-four hours for rollover.
Select today's requested wall time when it is future, otherwise select the next calendar day's wall time.
At exact equality, select the next day.
Validate the selected wall time and reject daylight-saving gaps or repeated wall times instead of choosing an arbitrary offset.
If today's gap or repeated wall time has fully elapsed, advance to the next calendar date before validating that day's occurrence.
Compare the resulting instant with the observation time before returning it.

For example, at `2026-10-01T08:03:00Z`, Helsinki's `11:10am` resolves to `2026-10-01T08:10:00Z`.
At `2026-10-01T08:11:00Z`, it resolves to `2026-10-02T08:10:00Z`.
The parser receives a clock argument for deterministic tests.
No new public clock API is needed.

`Classify` parses text only for quota or rate errors with no structured `ResetHint`.
It retains generic dated parsing for compatibility.
Clock-only parsing is restricted to the exact Claude session and five-hour rules.
The generic usage rule has no renewal period and therefore receives no clock-only hint.
For the five-hour and usage rules, both dated and clock text hints come only from the unfenced diagnostic line that matched the rule, so fenced examples, unrelated prose, and the other output channel cannot supply a deadline.
It passes that scoped text to the parser, while rules consume sanitized text.
Retain this separation and do not persist raw text.

The provider diagnostic already carries `OccurredAt`; `classifyKanbanFailure` passes it through the internal `routingerr.Input.OccurredAt` field.
No new stream/event field or automatic replay authority is introduced.

## Consumer integration

Claude's reported terminal error already contains the complete notice.
Unlike the Codex message-only failure, it does not require attaching a separate assistant chunk to `Internal error`.
Verify the existing terminal projection and `classifyKanbanFailure` with the exact issue message.

Dynamic routing consumes the hard quota classification through its existing saved policy.
`Engine.openCircuitForFailure` sets the shared binding deadline to the later of its minimum backoff and the reset hint.
Sibling candidates on that binding remain ineligible while a distinct healthy binding can be selected.
At the deadline, the existing exclusive-probe path admits one candidate; the circuit closes only after that probe succeeds.
Invocation correlation and output/tool safety remain prerequisites for automatic recovery.

`routingerr.Decide(ContextKanban, ...)` keeps fixed-profile quota failures in manual recovery.
The existing localized quota recovery surface consumes validated Claude ACP
prompt diagnostics as described below. It promises no automatic wake at
Claude's reset time.

Legacy Office consumes the same result through `SchedulerService.HandlePostStartFailure` and `applyPostStartFallback`.
These functions update provider health, finish the failed route attempt, and requeue the run before terminal agent-failure accounting.
`routing.Schedule` uses the validated reset hint or its existing bounded backoff when no hint exists.
`Service.handleAgentFailed` and its taskless counterpart return after a handled fallback.
Thus, configured quota fallback does not reach `IncrementAgentConsecutiveFailures` or automatic pause.
Current dynamic profiles consume the same classification through their saved hard-error policies and credential circuits.
Keep both consumers unchanged and prove their behavior with real classifier results.

## Quota recovery surface

The shared `applyProviderQuotaMetadata` promotion accepts only an approved
agent/source pair and a validated `ProviderError` whose classification is
`CodeQuotaLimited` with `ConfHigh`. Claude uses the `claude-acp` agent identity
and `acp_prompt` diagnostic source. Unknown sources and lower-confidence
classifications retain the generic retained-turn error card.

Promotion writes `failure_kind: provider_quota_limited`, `provider_name:
Claude`, and the sanitized model identifier when present. `reset_at` prefers
the provider's structured reset hint and otherwise uses the classifier's
`ResetHint`; therefore a valid zoned clock in the Claude notice can populate
the reset time even when `ProviderError.ResetAt` is absent. The already
sanitized diagnostic message is copied to `error_output` for the existing
collapsed technical-details disclosure. No provider payload data, URLs, or
identifiers cross this projection.

`persistRetainedTurnFailureMessage` uses the classification it already
computes before persisting the transcript row, so one classification feeds
both `failure_code` and recovery metadata. `buildRecoveryStatusMessage` uses
the same helper for recoverable failures. The stored transcript content stays
the stable generic ACP foreground text in the retained path, preserving Codex
policy-warning pairing and idempotent message identity. The task turn-error
attention preview uses the sanitized provider explanation when available.

The existing `ProviderQuotaRecovery` component renders the localized Claude
usage-limit title, model and reset context, and collapsed technical details.
Retained quota cards keep the existing current-turn Dismiss and
Dismiss-and-continue controls inside the card, while historical cards remain
read-only. The retained path does not promote backend actions or start
another retry mechanism. Non-retained quota cards render their actions through
the same settled action controls as generic recovery cards, preserving the
session-aware recovery workflow, displayed-error stamp, and workspace
restoration choices.

### Usage-limit bar

`SessionRecoveryCard` keeps ownership of the composer position, focus return and
recovery state. For a `provider_quota_limited` model it renders
`ProviderQuotaRecoveryBar` instead of the card header and body.
`showsProviderQuotaBar` allows this while no authentication, storage, branch or
workspace recovery applies and the choices are limited to resume, fresh start
and read-only restore. Every other state renders the full card.

`providerQuotaOutcome` turns the latest attempt into a title, a reason and
whether resume can be repeated. Known guard reasons and typed causes have
localized text. An error without either points to the technical details, because
its message can contain raw backend text. A pending remote machine is not a
failure, so it keeps the limit title. The shared guard text says that Kandev
will retry its connection check. The bar uses its own text because that check
does not resume the session.

The bar uses the same `useRecoveryChoices` result as the card. Its Resume and
Start fresh session actions therefore keep the displayed-error stamp and
workspace choices. **Use another agent** lists profiles through the shared
`HandoffProfileMenuItems` and opens `NewSessionDialog` with the handoff preset.
It adds no backend action.

`providerQuotaReset` derives the unknown, upcoming or passed state from
`reset_at` and the current time. The bar refreshes that time every 30 seconds.
It never resumes the session.

### Usage-limit history row

`RecoveryHistory` selects `UsageLimitHistoryRow` when the message has
`failure_kind: provider_quota_limited`. The title comes from `provider_name` and
the details from `error_output`, `model_id` and the existing structured fields.
The stable generic transcript content is never the visible reason. Other
failures keep the existing history view.

**Continue** reuses `useContinueTurnError` with the message's `error_stamp`. The
hook already owns admission, one stable message ID per error, plan mode and
failure feedback. The task turn-error acknowledgement compares its own stamp, so
a session failure stamp leaves unrelated task attention unchanged.

A pure helper decides whether the row still ends the conversation. It needs a
`resolved` history status and a later successful `agent_boot` row with
`is_resuming: true`. A later user message, agent output or recovery failure
removes the action. A fresh start has no resuming boot, so it cannot offer to
continue a conversation that the agent no longer has. No backend change or new
persisted state is needed.

## Compatibility

| Input boundary | Behavior | Unsupported-shape fallback |
| --- | --- | --- |
| Claude terminal notice, Helsinki zone | High-confidence quota with reset hint | Quota without hint if clock is invalid |
| Claude notice after existing ACP sanitization | Same result when the explicit zone survives | Quota without hint if sanitization removed the zone |
| Raw clock with a nested IANA name | Shared parser loads the complete zone name | No hint for an unknown name |
| Codex dated notice | Existing date and explicit-offset parser | Existing no-hint behavior for an unzoned date |
| Structured HTTP status or reset hint | Existing precedence, including hard quota over HTTP 429 | Other statuses and supplied reset hints retain authority |
| Claude accepted/unsolicited terminal quota with valid source | Localized quota card with sanitized diagnostic and reset hint | Invalid or unapproved diagnostics keep the generic card and no reset metadata |
| Other provider, same session prose | Existing provider classification | Unknown post-start error unless another existing rule matches |

The existing path sanitizer removes part of `America/Argentina/Buenos_Aires` in projected messages.
Direct parser support does not imply that this name survives every adapter boundary.
Retain redaction guarantees and fail closed when only the sanitized text remains.

## Observability and verification

Existing lifecycle logs expose the semantic code, confidence, rule ID, and recovery flags.
The new rule ID distinguishes this notice without adding metric labels or logging raw diagnostics.
Classifier, fixed-clock parser, ACP projection, orchestrator, and dynamic-engine regressions cover the contract.
An existing action-message component regression verifies the typed Claude
metadata renders through the localized quota card. Desktop and phone browser
tests cover the usage-limit bar, the handoff dialog and a failed resume.

## Related decisions and contracts

- [Provider-neutral error recovery](../../../decisions/2026-08-08-provider-neutral-agent-error-recovery.md).
- [Provider classes and saved policies](../../../decisions/2026-08-17-provider-error-classes-and-policies.md).
- [Platform recovery requirements](../../platform/requirements/provider-error-recovery.md).
- [Codex reset parser design](codex-usage-limit-classification.md).
- [Fix package](../../../plans/claude-session-limit-classification/plan.md).
- [Usage-limit history row package](../../../plans/usage-limit-history-row/plan.md).
- [Office mid-run quota package](../../../plans/office-midrun-quota-classification/plan.md).
