---
id: "01-claude-quota-recovery"
specification_version: 1
title: "Promote Claude quota recovery metadata"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-AGENTS-CLAUDE-SESSION-LIMIT-001
acceptance_criteria:
  - AC-AGENTS-CLAUDE-SESSION-LIMIT-001.12
system_design:
  - ../../specs/agents/system-design/claude-session-limit-classification.md
---

# Task 01: Promote Claude quota recovery metadata

## Summary

Make a validated Claude quota failure use the existing localized recovery
surface while preserving stable generic transcript content and routing.

## In scope

- Pin the exact observed Claude payload through ACP v2 projection and
  classification.
- Share typed quota metadata promotion between retained-turn failures and
  generic recovery messages for approved Claude and OpenCode diagnostics.
- Derive `reset_at` from the existing classifier hint when the provider
  diagnostic has no structured reset timestamp.
- Keep the sanitized explanation in collapsed `error_output` and improve the
  task turn-error preview without changing transcript content.
- Preserve the existing current-turn Dismiss and Dismiss-and-continue controls
  and retained recovery feedback inside the typed quota card; keep historical
  cards read-only.
- Render quota-card actions through the existing settled action workflow so
  session-aware resume, refusal, and follow-up choices retain their error-stamp
  handling.
- Add backend and frontend regression coverage and update the governing
  requirement and system design.

## Out of scope

- New classifier rules, provider source allowlists, protocol fields, or raw
  provider payload persistence.
- New recovery actions, automatic retries, model switching, or reset-time
  wakeups.
- Changing Codex policy-warning pairing or historical persisted messages.

## Acceptance

1. A validated high-confidence Claude quota failure renders through the
   existing localized quota card with Claude, model, reset context, and
   collapsed sanitized details. Its stored transcript content remains the
   generic ACP foreground text, and current cards retain Dismiss and
   Dismiss-and-continue controls while historical cards remain read-only.
2. Invalid, unapproved-source, and non-quota diagnostics retain the existing
   error card with no quota metadata; OpenCode and Codex behavior remain
   unchanged.
3. The task turn-error preview and retained metadata carry the sanitized
   provider explanation, with no new actions or automatic retry.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".changelog/pr-6175.json",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/state_provider_error_test.go",
    "apps/backend/internal/orchestrator/event_handlers_agent.go",
    "apps/backend/internal/orchestrator/event_handlers_turn_failure.go",
    "apps/backend/internal/orchestrator/event_handlers_turn_failure_test.go",
    "apps/backend/internal/orchestrator/recovery_actions_test.go",
    "apps/web/components/task/chat/messages/action-message.tsx",
    "apps/web/components/task/chat/messages/action-message.test.tsx",
    "apps/web/components/task/chat/messages/action-message-recovery.test.tsx",
    "apps/web/components/task/chat/messages/action-message-turn-error-continue.test.tsx"
  ],
  "scenarios": [
    {
      "id": "terminal-wire",
      "ac": ["AC-AGENTS-CLAUDE-SESSION-LIMIT-001.12"],
      "owner": "01-claude-quota-recovery",
      "setup": "Drive ACP v2 with the existing Claude fixture and the observed rate_limit payload containing resets 8pm (Europe/Prague).",
      "action": "Send the accepted terminal idle error, inspect ProviderError, then classify it with routingerr.",
      "expected": "The stable generic foreground text is retained while ProviderError carries the sanitized Claude message and rate_limit metadata; classification is high-confidence hard quota with reset at 20:00 Europe/Prague.",
      "check": "(cd apps/backend && go test -trimpath ./internal/agentctl/server/adapter/transport/acpv2 -run '^(TestClaudeLimitInAcceptedTurnReachesRouting|TestObservedClaudeFiveHourLimitInAcceptedTurnReachesQuotaRecovery|TestWireProviderErrorIsolation)$' -count=1 -v)",
      "surfaces": []
    },
    {
      "id": "retained-metadata",
      "ac": ["AC-AGENTS-CLAUDE-SESSION-LIMIT-001.12"],
      "owner": "01-claude-quota-recovery",
      "setup": "Settle a retained Claude quota failure with the observed typed diagnostic; include invalid, unapproved-source, non-quota, OpenCode, Codex-pairing, and failover controls.",
      "action": "Persist the failure, record task error attention, promote recovery metadata, and exercise the shared recovery and routing paths.",
      "expected": "Claude metadata contains provider_quota_limited, Claude, model, derived reset time, and sanitized error_output; transcript content stays generic; task preview uses the sanitized explanation; controls keep their existing behavior and no automatic retry is added.",
      "check": "(cd apps/backend && go test -trimpath ./internal/orchestrator -run '^(TestAgentTurnFailedPersistsClaudeQuotaRecoveryMetadata|TestApplyProviderQuotaMetadataRequiresApprovedTypedClaudeQuota|TestRetainedACPForegroundFailureKeepsCodexWarningPairingText|TestAgentTurnFailedGenericPromptError|TestCreateRecoveryStatusMessage_OpenCodeQuotaCarriesSafeMetadata|TestCreateRecoveryStatusMessage_ClaudeQuotaCarriesSafeMetadata|TestMidTurnFailover_EnabledHandsOffOnceWithContinuation)$' -count=1 -v)",
      "surfaces": []
    },
    {
      "id": "quota-card",
      "ac": ["AC-AGENTS-CLAUDE-SESSION-LIMIT-001.12"],
      "owner": "01-claude-quota-recovery",
      "setup": "Render a retained error status with the typed Claude quota metadata alongside the existing OpenCode and generic reset controls.",
      "action": "Render ActionMessage in WAITING_FOR_INPUT and expand the technical details disclosure.",
      "expected": "The existing quota recovery card displays the localized Claude title, model, and reset guidance with collapsed sanitized details and structured provider fields; existing quota rendering stays unchanged.",
      "check": "(cd apps/web && pnpm exec vitest run components/task/chat/messages/action-message.test.tsx -t 'provider quota recovery')",
      "surfaces": []
    },
    {
      "id": "quota-card-controls",
      "ac": ["AC-AGENTS-CLAUDE-SESSION-LIMIT-001.12"],
      "owner": "01-claude-quota-recovery",
      "setup": "Render current and historical retained Claude quota errors with task turn-error attention metadata.",
      "action": "Render ActionMessage for the current failed turn and a historical row, then trigger a session-aware quota-card resume refusal and inspect the controls inside the typed quota card.",
      "expected": "The current card keeps Dismiss and continue before Dismiss turn error inside the card; the historical card remains read-only; a quota-card resume refusal keeps the follow-up choice and error-stamp workflow inside the card; existing continuation, dismissal, Codex warning, and other action-message tests remain green.",
      "check": "(cd apps/web && pnpm exec vitest run components/task/chat/messages/action-message-turn-error-continue.test.tsx components/task/chat/messages/action-message-recovery.test.tsx -t 'quota card')",
      "surfaces": []
    }
  ]
}
```

## Verification

Run from the repository root. All checks are local and nonvisual except the
existing React component test.

```bash
(cd apps/backend && go test -trimpath ./internal/agentctl/server/adapter/transport/acpv2 -run '^(TestClaudeLimitInAcceptedTurnReachesRouting|TestObservedClaudeFiveHourLimitInAcceptedTurnReachesQuotaRecovery|TestWireProviderErrorIsolation)$' -count=1 -v)
(cd apps/backend && go test -trimpath ./internal/orchestrator -run '^(TestAgentTurnFailedPersistsClaudeQuotaRecoveryMetadata|TestApplyProviderQuotaMetadataRequiresApprovedTypedClaudeQuota|TestRetainedACPForegroundFailureKeepsCodexWarningPairingText|TestAgentTurnFailedGenericPromptError|TestCreateRecoveryStatusMessage_OpenCodeQuotaCarriesSafeMetadata|TestCreateRecoveryStatusMessage_ClaudeQuotaCarriesSafeMetadata|TestMidTurnFailover_EnabledHandsOffOnceWithContinuation)$' -count=1 -v)
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run components/task/chat/messages/action-message.test.tsx -t 'provider quota recovery')
(cd apps/web && pnpm exec vitest run components/task/chat/messages/action-message-turn-error-continue.test.tsx components/task/chat/messages/action-message-recovery.test.tsx -t 'quota card')
(cd apps/web && pnpm exec vitest run components/task/chat/messages/action-message.test.tsx components/task/chat/messages/action-message-actions.test.tsx components/task/chat/messages/action-message-recovery.test.tsx components/task/chat/messages/action-message-turn-error-continue.test.tsx components/task/chat/messages/turn-error-actions.test.tsx)
(cd apps/web && pnpm exec oxlint -c oxlint.config.mjs --deny-warnings components/task/chat/messages/action-message.tsx components/task/chat/messages/action-message.test.tsx components/task/chat/messages/action-message-recovery.test.tsx components/task/chat/messages/action-message-turn-error-continue.test.tsx)
(cd apps && pnpm --filter @kandev/web run typecheck)
python3 scripts/lint-spec-files.py --all
python3 scripts/list-docs.py validate
PYTHONPATH=../.tools/pydeps python3 scripts/plan.py validate docs/plans/claude-quota-recovery-surface
git diff --check
```

## Files likely touched

- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/state_provider_error_test.go`
- `apps/backend/internal/orchestrator/event_handlers_agent.go`
- `apps/backend/internal/orchestrator/event_handlers_turn_failure.go`
- `apps/backend/internal/orchestrator/event_handlers_turn_failure_test.go`
- `apps/backend/internal/orchestrator/recovery_actions_test.go`
- `apps/web/components/task/chat/messages/action-message.tsx`
- `apps/web/components/task/chat/messages/action-message.test.tsx`
- `apps/web/components/task/chat/messages/action-message-recovery.test.tsx`
- `apps/web/components/task/chat/messages/action-message-turn-error-continue.test.tsx`
- `.changelog/pr-6175.json`
- This plan, work order, and governing requirement/design documents.

## Dependencies

None.

## Risks

The classification and reset hint depend on the existing sanitized
`ProviderError` and `routingerr` contract. Historically persisted rows without
that metadata cannot be backfilled and retain their generic error text.

## Parallelism

`sequential`

## Results

```json
[
  {
    "id": "terminal-wire",
    "attempt": 1,
    "observed": "Accepted-turn wire tests pass against the existing fixture, the exact observed rate_limit payload with an 8pm Europe/Prague reset, and missing/mismatched diagnostics. The observed payload produces the sanitized ProviderError, stable generic foreground text, and high-confidence hard quota with a reset at 20:00 Europe/Prague.",
    "evidence": [
      "~/.cache/kdev-control/runs/claude-quota-recovery-surface/backend-wire-tests.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/claude-quota-recovery-surface/backend-wire-tests.txt": "000eead402cfd61b81875870c78b8c55e41365d447a909398a89cbc53bbf7e27"
    },
    "digest": "319aa168956c1738695bee16cb4182cf7d4b9f23d9b628752946e9ef446ece77",
    "verdict": "pass",
    "revision": "cabaad17f dirty worktree inputs"
  },
  {
    "id": "retained-metadata",
    "attempt": 1,
    "observed": "Retained and generic recovery tests pass. Claude quota metadata carries provider_quota_limited, Claude, the model, the classified 19:00 UTC reset, and sanitized error_output while transcript content stays generic and task preview is informative. Invalid, unapproved, non-quota, generic, OpenCode compatibility, Codex pairing, and mid-turn failover controls retain their expected behavior.",
    "evidence": [
      "~/.cache/kdev-control/runs/claude-quota-recovery-surface/backend-orchestrator-tests.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/claude-quota-recovery-surface/backend-orchestrator-tests.txt": "0218a521b649c4be43c487581ac8de37e9e3ffccc145ba60f9d2437400923ba0"
    },
    "digest": "319aa168956c1738695bee16cb4182cf7d4b9f23d9b628752946e9ef446ece77",
    "verdict": "pass",
    "revision": "cabaad17f dirty worktree inputs"
  },
  {
    "id": "quota-card",
    "attempt": 1,
    "observed": "ActionMessage quota tests pass (3 passed, 60 skipped). The typed Claude metadata renders the localized Claude title, model, reset guidance, collapsed sanitized details, and provider structured fields; existing OpenCode and missing-reset cases remain green.",
    "evidence": [
      "~/.cache/kdev-control/runs/claude-quota-recovery-surface/frontend-quota-tests.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/claude-quota-recovery-surface/frontend-quota-tests.txt": "a425db5549754aa415ae4bb53bcc34c2019f6276d3a62978cc706c37564c0cdc"
    },
    "digest": "319aa168956c1738695bee16cb4182cf7d4b9f23d9b628752946e9ef446ece77",
    "verdict": "pass",
    "revision": "cabaad17f dirty worktree inputs"
  },
  {
    "id": "quota-card-controls",
    "attempt": 1,
    "observed": "Quota-card action tests pass (3 passed, 36 skipped). The current Claude typed quota card contains Dismiss and continue and Dismiss turn error; the historical card remains read-only; a session-aware quota-card resume refusal keeps its follow-up choice and workflow inside the card.",
    "evidence": [
      "~/.cache/kdev-control/runs/claude-quota-recovery-surface/frontend-quota-controls-tests.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/claude-quota-recovery-surface/frontend-quota-controls-tests.txt": "aa3ac856f2c78c6b906493564dd80de78fcd1c57d883dfac667786891d98fae4"
    },
    "digest": "319aa168956c1738695bee16cb4182cf7d4b9f23d9b628752946e9ef446ece77",
    "verdict": "pass",
    "revision": "cabaad17f dirty worktree inputs"
  }
]
```
