---
status: active
system: agents
created: 2026-10-01
updated: 2026-12-31
owners:
  - kandev
---

# Claude Session-Limit Classification Requirements

## Overview

Claude ACP reports subscription exhaustion with a session-limit notice and a zoned reset clock.
The Agents system owns provider classification and timing hints consumed by recovery policies.
Recognizing this notice lets existing policies distinguish exhausted quota from an unknown runtime error.

## Terminology

- **Session-limit notice:** Claude's statement that the account has hit its session limit.
- **Weekly-limit notice:** Claude's statement that the account has hit its weekly limit.
- **Five-hour notice:** Claude's statement that the account has hit its `5-hour` or `five-hour` limit.
- **Usage-limit notice:** Claude's statement that the account has hit its usage limit without naming a renewal period.
- **Reset clock:** A twelve-hour time after `resets`, with an explicit timezone in parentheses.
- **Usage-limit bar:** The compact notice shown in place of the message composer when a session stopped at a provider usage limit.
- **Reset hint:** An absolute timestamp available to existing recovery consumers.

## Requirements

### REQ-AGENTS-CLAUDE-SESSION-LIMIT-001: Recognize Claude session exhaustion

**Intent:** Claude session exhaustion must expose a quota classification and a trustworthy reset hint when the notice supplies one.

#### Acceptance criteria

- **AC-AGENTS-CLAUDE-SESSION-LIMIT-001.1:** Claude session-limit notices shall classify as high-confidence `quota_limited`, in the hard policy class, with fallback allowed.
  Straight and typographic apostrophes, `you have`, case differences, and whitespace differences shall be accepted.
- **AC-AGENTS-CLAUDE-SESSION-LIMIT-001.2:** Without a structured hint, a valid `resets <h>[:<mm>]<am|pm> (<zone>)` shall produce an absolute reset hint.
  Supported zones are UTC and slash-separated IANA location names.
  Abbreviations such as `GMT` and `EET` are not supported.
  Minutes omitted from the notice mean zero minutes.
- **AC-AGENTS-CLAUDE-SESSION-LIMIT-001.3:** An unambiguous reset clock shall resolve to its next occurrence strictly after the provider diagnostic's observation time in the stated zone.
  If no observation time is supplied, classification time shall be used.
  The backend's local timezone shall not affect the result.
  Calendar-day rollover shall respect the stated zone's offset changes.
- **AC-AGENTS-CLAUDE-SESSION-LIMIT-001.4:** Missing or unknown zones and invalid clocks shall produce no text-derived hint.
  A selected future wall time in a daylight-saving gap or repeated interval shall produce no hint.
  When today's requested wall time has elapsed, including a nonexistent gap time, selection shall advance to the next calendar date and validate that date's occurrence.
  An invalid hint shall not change a recognized notice's quota classification.
- **AC-AGENTS-CLAUDE-SESSION-LIMIT-001.5:** A supplied structured reset hint shall take precedence over notice text.
  Existing dated Codex reset formats and structured HTTP precedence shall retain their behavior.
- **AC-AGENTS-CLAUDE-SESSION-LIMIT-001.6:** Classification shall retain existing recovery policy and replay-safety boundaries.
  A fixed-profile Kanban quota failure shall remain manual recovery.
  An eligible dynamic route shall apply its saved hard-error policy and credential circuit rules.
- **AC-AGENTS-CLAUDE-SESSION-LIMIT-001.7:** Unrelated limit text and other providers shall not acquire Claude's session-limit classification.
  A rate-limit notice shall retain its rate classification.
- **AC-AGENTS-CLAUDE-SESSION-LIMIT-001.8:** Claude weekly-limit notices shall classify like session-limit notices under AC-AGENTS-CLAUDE-SESSION-LIMIT-001.1.
  Their reset clock names no date, so they shall produce no text-derived reset hint; a structured hint still applies.
  Unrelated weekly-limit text and other providers shall not acquire this classification.
- **AC-AGENTS-CLAUDE-SESSION-LIMIT-001.9:** Claude five-hour and usage-limit notices shall receive the classification and flags in criterion .1.
  Matching shall accept straight or typographic apostrophes, `you have`, case differences, and horizontal whitespace differences.
  Five-hour notices shall also accept a space instead of the hyphen.
  The notice shall start a diagnostic line, optionally after `Error:`, `Internal error:`, or `API Error:`.
  Mid-sentence quotations, fenced examples, split-line phrases, incomplete phrases, and unrelated providers shall not match these additions.
  Rate-limit notices shall retain their existing classification.
- **AC-AGENTS-CLAUDE-SESSION-LIMIT-001.10:** Five-hour notices shall use the reset-clock rules in criteria .2 through .5.
  A usage-limit notice without a renewal period shall not acquire a deadline from a clock alone.
  Structured hints and valid dated hints with an explicit timezone shall retain precedence.
  Without a usable hint, the quota classification shall remain available to existing recovery policies.
- **AC-AGENTS-CLAUDE-SESSION-LIMIT-001.11:** Explicit five-hour and usage exhaustion shall remain hard quota failures alongside HTTP 429 metadata.
  Other structured HTTP statuses shall retain their existing precedence.
  These additions shall preserve criterion .6 and existing Office routing and failure-accounting boundaries.
  A quota failure handled by configured Office routing shall not increase the agent's consecutive-failure count or cause an automatic pause.
- **AC-AGENTS-CLAUDE-SESSION-LIMIT-001.12:** When a validated Claude ACP prompt diagnostic classifies as high-confidence `quota_limited`, interactive turn settlement shall expose the existing typed `provider_quota_limited` recovery metadata naming Claude, the safe model and the classified reset hint when available, with the sanitized diagnostic confined to collapsed technical details. The stable generic ACP foreground content, Codex policy-warning pairing, and routing policies shall remain unchanged. Invalid, unapproved-source or lower-confidence diagnostics shall retain the existing error card.
  The task turn-error preview shall show the sanitized provider explanation when it is available instead of the generic ACP foreground text.
  The typed card shall preserve the existing current-turn Dismiss and Dismiss-and-continue controls and the read-only historical presentation; it shall not add automatic retries or a wake at the reset time. Criteria .13 through .15 define how a non-retained failure appears above the composer.
- **AC-AGENTS-CLAUDE-SESSION-LIMIT-001.13:** A session that waits after a non-retained `provider_quota_limited` failure of any provider shall show the usage-limit bar.
  The bar shall show the provider's limit title, one reset line, **Resume** when it is available, and **Use another agent**, which opens the existing handoff dialog for the chosen profile and does not offer the session's current profile.
  **Start fresh session** and the technical details, including the model and the sanitized provider message, shall be in a More actions menu. A provider remediation link shall stay visible.
  Desktop and phone shall offer the same actions without horizontal overflow, and phone controls shall have touch targets of at least 44 px.
- **AC-AGENTS-CLAUDE-SESSION-LIMIT-001.14:** The reset line shall show the local reset time, with the date when it is not today, and the remaining time.
  It shall say that the limit should have reset once that time has passed, and suggest trying later or using another agent when the time is unknown.
  **Use another agent** shall be the primary action until the reset time passes. **Resume** shall then be the primary action, without a reload.
- **AC-AGENTS-CLAUDE-SESSION-LIMIT-001.15:** After a recovery attempt fails or is refused, the bar shall stay in place and show what could not be done and a short reason instead of the limit title and reset line.
  A failed resume that can be repeated shall offer **Try again** in place of **Resume**. **Use another agent** shall stay available, and criterion .14 shall still select the primary action.
  The limit, its reset line and the sanitized diagnostics shall remain in the technical details. The bar shall not state that Kandev will retry.
  A refusal that cannot be repeated shall remove the session's recovery actions and keep **Use another agent**.
  The full recovery card shall replace the bar only when authentication, storage, branch, history or workspace recovery applies.
- **AC-AGENTS-CLAUDE-SESSION-LIMIT-001.16:** After a non-retained `provider_quota_limited` failure of any provider moves into the transcript history, it shall show one quiet row in the failure's position.
  The row shall name the provider's usage limit and say that the turn did not finish. It shall not show the generic agent error, a Resolved or Dismissed badge, or a warning surface.
  **Show details** shall reveal the sanitized provider message, the model when known, and the existing time, attempt and execution identifiers. Details shall be closed at first.
- **AC-AGENTS-CLAUDE-SESSION-LIMIT-001.17:** The row shall offer **Continue** when the failure's session was resumed with its conversation, the session accepts ordinary manual input, and no user message, agent output or newer failure follows the row.
  Availability shall not depend on the reset time. One activation shall submit one visible `continue` message to that session and keep the composer draft. Repeated activation or another viewer shall not submit another one.
  A rejected submission shall keep **Continue** and show localized feedback. If the limit still applies, the new failure shall show the usage-limit bar.
  **Continue** shall be absent after a fresh start, on older failures, and once work follows the row. **Resume** shall keep its behavior and shall not submit a message.
  Phone shall offer the same actions without horizontal overflow, with touch targets of at least 44 px.

## Out of scope

- Automatic resume or workflow deferral for fixed profiles after reset.
- Additional Claude limit-period signatures without observed evidence.
- Changes to recovery cards for failures other than a provider usage limit, candidate order, or replay authorization.
- Reconstruction of timing text removed by upstream sanitization.

## Implementation plans

- [Claude session-limit fix](../../../plans/claude-session-limit-classification/plan.md).
- [Dynamic handoff error retirement](../../../plans/dynamic-handoff-error-retirement/plan.md) plans criteria .13 through .15.
- [Usage-limit history row](../../../plans/usage-limit-history-row/plan.md) plans criteria .16 and .17.
- [Office mid-run quota notices](../../../plans/office-midrun-quota-classification/plan.md) extends the notice catalogue for issue #5222.
