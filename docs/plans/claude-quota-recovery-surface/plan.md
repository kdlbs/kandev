---
created: 2026-12-24
status: implemented
requirements:
  - REQ-AGENTS-CLAUDE-SESSION-LIMIT-001
system_design:
  - ../../specs/agents/system-design/claude-session-limit-classification.md
legacy_specs: []
---

# Render Claude quota recovery from typed provider metadata

## Overview

ACP v2 preserves Claude's sanitized terminal diagnostic in `ProviderError`,
and `routingerr.Classify` recognizes the five-hour notice as high-confidence
hard quota with a reset hint. The retained-turn error still renders the
generic `ACP v2 agent reported a foreground error` text because the stable
transcript content protects Codex policy-warning pairing.

## Scope

Promote an already validated high-confidence Claude quota classification into
the existing `provider_quota_limited` recovery metadata when the interactive
turn settles. Reuse the existing localized `ProviderQuotaRecovery` card and
collapsed sanitized details while preserving the existing current-turn
Dismiss and Dismiss-and-continue controls inside the card. Keep transcript
content generic, keep Codex pairing intact, and use the sanitized provider
diagnostic for the task turn-error attention preview.

Do not add classifier rules, read raw provider fields, add recovery actions,
start automatic retries, or wake a task at the reset deadline.

## Technical approach

Share `applyProviderQuotaMetadata` between the retained-turn failure path in
`event_handlers_turn_failure.go` and the generic recovery path in
`event_handlers_agent.go`. The helper receives the existing classification
result and accepts only approved agent/source pairs, a valid `ProviderError`,
and high-confidence `quota_limited`.

For Claude, write `failure_kind=provider_quota_limited`, `provider_name=Claude`,
the sanitized model ID, `reset_at` from the structured reset hint or existing
classifier `ResetHint`, and `error_output` from the sanitized diagnostic.
Retained transcript content remains the stable generic ACP foreground text;
the task turn-error preview uses the sanitized provider explanation. Pass the
existing settled-failure extra actions and retained recovery feedback into the
quota card so current errors keep their controls and historical errors remain
read-only. Reuse the existing settled action renderer for quota-card actions
so session-aware resume, refusal, and follow-up choices keep their error-stamp
workflow.

## Tests

- `TestObservedClaudeFiveHourLimitInAcceptedTurnReachesQuotaRecovery` pins the
  observed `errorKind=rate_limit` and `resets 8pm (Europe/Prague)` payload
  through the ACP v2 accepted-turn projection and existing classifier.
- `TestAgentTurnFailedPersistsClaudeQuotaRecoveryMetadata` verifies retained
  transcript content, typed recovery metadata, reset time, preview, manual
  recovery disposition, and duplicate-delivery idempotence.
- `TestApplyProviderQuotaMetadataRequiresApprovedTypedClaudeQuota` rejects
  invalid, unapproved-source, and non-quota classifications.
- `TestCreateRecoveryStatusMessage_ClaudeQuotaCarriesSafeMetadata` verifies
  the shared helper in the generic recovery path while existing OpenCode and
  Codex pairing tests guard compatibility.
- The existing `ActionMessage` quota recovery tests render the Claude typed
  metadata through the localized card and collapsed technical details.
- `ActionMessage Claude quota card recovery controls` tests prove current
  Claude quota cards retain Dismiss and Dismiss-and-continue inside the card,
  while historical cards remain read-only.
- `ActionMessage history continuation` verifies a quota-card resume refusal
  still enters the session-aware follow-up workflow inside the card.

## Work orders

- [x] [Task 01: Promote Claude quota recovery metadata](task-01-claude-quota-recovery.md)

## Verification results

- ACP v2 wire, exact observed payload, and provider-error isolation tests pass.
- Retained and generic Claude quota metadata tests, OpenCode compatibility,
  Codex pairing, generic fallback, and mid-turn failover tests pass.
- Related action-message, recovery, and turn-error tests (110), frontend lint,
  and web typecheck pass.
- Spec lint, documentation validation, plan validation, and diff checks pass.
- Release highlight `.changelog/pr-6175.json` records the user-visible fix.

## Risks

The projection depends on the validated `ProviderError` and existing
high-confidence classification; unknown or malformed diagnostics keep the
generic card and never gain quota metadata. Existing rows persisted before
typed provider errors were captured have no diagnostic to promote.
