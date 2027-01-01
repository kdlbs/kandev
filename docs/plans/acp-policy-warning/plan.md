---
created: 2026-12-18
status: implemented
legacy_specs: []
requirements:
  - REQ-PLATFORM-TURN-CONTINUITY-005
  - REQ-AGENTS-BACKGROUND-WORK-002
  - REQ-AGENTS-BACKGROUND-WORK-010
  - REQ-TASKS-SESSION-TURN-SETTLEMENT-002
system_design:
  - ../../specs/agents/system-design/claude-background-shell-terminal-evidence.md
  - ../../specs/tasks/system-design/session-turn-settlement.md
  - ../../specs/platform/system-design/acp-prompt-error-continuity.md
---

# ACP warnings and Claude session recovery

## Overview

Prioritize Claude shell accounting, then test notification settlement against the corrected job stream. The independent Codex change presents an existing explanation once. Platform owns [turn attention](../../specs/platform/requirements/acp-prompt-error-continuity.md). Preserve the [runtime decision](../../decisions/2026-10-29-acp-prompt-error-runtime-lifetime.md).

## Scope

Repair duplicate Claude shell jobs and missed agent-started completion. Exclude permission overrides, automatic review approval, live session edits and changes to other providers. For the warning, cover Codex ACP v2 Chat and loaded history. Exclude new retry policy, runtime changes, log ingestion and other providers.

## Technical approach

In use-processed-messages.ts derive a display pair before grouping. In action-message.tsx keep the error variant for action eligibility and select warning styling separately. No schema change. Both rows already exist. Never infer provider authority from text.

### Claude ACP recovery

The native reply ended after two denied tools and a cancelled wakeup. The projected stream lacked completion. A single launch had two workload IDs. Reproduce both defects independently before changing code. No causal link between them is assumed.

| Provider and evidence | Behavior | Proof |
| --- | --- | --- |
| Verified Claude ACP detached shell, matching terminal exit | Resolve fallback and shell IDs before persistence and repair exact stored pairs | shell-pair, shell-fences |
| Claude task notification, owned synthetic turn | Finalize once and admit eligible follow-up | notification, recheck, takeover |
| Ambiguous identity, unsupported bridge or another provider | Preserve existing tracking and admission | shell-fences, takeover |

## Decisions

2026-12-18. User requested Claude recovery in addition to the warning. Previously only UI-01 was planned. Add Agents 002.2 and 010.6 and Tasks 002.1 through 002.5 and 002.8 for the scenarios above. Run both new orders and repeat the warning checks in the integrated tree. Existing warning criteria remain unchanged.

## ASCII UI preview

UI-01. Chat after a failed turn, desktop and phone, AC-PLATFORM-TURN-CONTINUITY-005.13 and AC-PLATFORM-TURN-CONTINUITY-005.14.

```text
Before / fallback
Agent message
(!) ACP v2 agent reported a foreground error

Current
[!] This content was flagged for possible cybersecurity risk.
    ... [provider access link] ...
    [Dismiss and continue] [Dismiss turn error]

Phone
[!] This content was flagged
    for possible cybersecurity
    risk. ... [access link] ...
    [Dismiss and continue]
    [Dismiss turn error]
```

Keep the full notice in scrolling history. Ellipses indicate omitted text in this sketch only. Use the warning token and a semantic warning cue, wrap links and stack 44px phone actions. Keep the composer available. Acknowledged history retains the explanation without live controls. Verify both layouts in Playwright.

## Tests

Extend use-processed-messages.test.ts (pair policy notice, 005.14) and action-message-turn-error-continue.test.tsx (warning actions, 005.13). Check paging, exact link and stamp preservation.

Extend claude_background_terminal_projection_test.go (TestClaudeBackgroundTerminalProjection) and background_work_identity_test.go (TestClaudeShellAliasRecovery) for Agents 002.2 and 010.6. Exercise Tasks 002.1 through 002.5 and 002.8 in async_complete_status_test.go (TestAsyncTurnComplete_ClaudeNotification) and native_async_turn_identity_test.go (TestNativeAsyncNotificationRecovery). Cover legacy shell positive-identity collapse fences, the production inspection-to-snapshot capability pair, mismatched terminal siblings, duplicate providers and unrelated-row preservation in background_work_legacy_repair_test.go, and provenance persistence, migration replay and alias reconciliation on PostgreSQL in background_work_postgres_test.go. Cover ACP v2 notification error, duplicate, cancelled, successor and post-replay reconnect settlement in notification_recovery_test.go and lifecycle safeguards in native_notification_error_test.go.

## E2E tests

The Claude orders restore existing UI behavior without new controls. Verify the job count, history, idle composer and queue delivery on chromium and mobile-chrome with the exact tests in orders 02 and 03.


Both warning criteria use tests/session/acp-prompt-error-continuity.spec.ts (chromium) and its mobile- prefixed sibling (mobile-chrome). Check reload, acknowledgement and mismatched text.

## Work orders

- [x] [Task 02. Reconcile Claude shell jobs](task-02-shell.md)
- [x] [Task 03. Recover notification turns](task-03-notification.md) after 02
- [x] [Task 01. Show one warning](task-01-warning.md)

## Verification results

Fixup round 11 fixed worker-scoped mobile E2E fixture isolation exposed when the branch's added suites moved `mobile-plugin-identity-links.spec.ts` ahead of `mobile-list-preview-conformance.spec.ts` in CI shard 10: the plugin identity test now uninstalls the fixture plugin in `afterEach`, and a fresh combined mobile-chrome run passed both specs (4 tests). Web typecheck, oxlint, i18n guard, Prettier and E2E sleep guard passed; round-11 evidence is in `/root/.cache/kdev-control/runs/acp-policy-warning-r11-plugin-isolation-20261219/`.

Fixup round 10 replaced object-key retirement tombstones with prototype-safe array membership after renewed review found prototype-named unrelated workload IDs were silently filtered; opaque-ID regression coverage and fresh web checks passed.

Fixup round 9 merged `origin/main` (`646780c2ebfc1aee72c57e29e9b9678f1246d198`), preserving both projection field sets in `acpv2/updates.go` and extracting the warning pairing helper for the merged web lint limit. It also fixed both renewed-review shell regressions: retired provider identities are retained as per-session tombstones so delayed snapshots cannot restore them, and rejected Claude shell alias observations preserve the existing provider source identity so replays cannot become mergeable. Fresh merged-tree targeted Go race suites, all shell identity, warning, and v1/v2 notification recovery desktop/mobile E2E specs with refreshed captures, web Vitest, typecheck, oxlint, i18n guard, Prettier, specification lint, and plan validation passed. Round-9 evidence is retained in `/root/.cache/kdev-control/runs/acp-policy-warning-r9-merge-20261219/`.

Fixup round 8 addressed the review findings without expanding scope: Claude shell alias rejection keeps the provider identity, concurrent completion revalidates the canonical row, committed merges and rekeys publish retired identities in `replaced_work_ids` and the web store removes those rows, and ACP v2 unsolicited activity requires turn content or a tool update with a reported active status while ignoring statusless and terminal-bound tool updates. Fresh targeted Go race suites, shell identity and notification recovery desktop/mobile E2E specs, web Vitest, typecheck, oxlint, i18n guard, Prettier and changed-Go lint passed. Round-8 evidence is retained in `/root/.cache/kdev-control/runs/acp-policy-warning-r8-fixup-20261218/`.

Delivery hook-compliance and review-requested extraction checks passed 2026-12-18 without lint suppressions: action-message.tsx extracts settled failure extra actions, the shell identity E2E helper is split into focused journey helpers with an options object, and the added Codex warning tests moved to two focused test files listed in the task inputs. The branch was merged with current `origin/main` (`867600e62a21cbba1f2106451c990b355a290e63`), combining main's background-work command/run projection with the shell provenance and repair changes. Current extraction evidence is retained in `/root/.cache/kdev-control/runs/acp-policy-warning-r7-hooks-20261218/`; merged-tree evidence is in `/root/.cache/kdev-control/runs/acp-policy-warning-r6-merge-20261218/`; earlier delivery evidence remains in `/root/.cache/kdev-control/runs/acp-policy-warning-r5-delivery-20261218/`, incident-capability evidence in `/root/.cache/kdev-control/runs/acp-policy-warning-r4-20261218/`, round-3 proof in `/root/.cache/kdev-control/runs/acp-policy-warning-r3-20261218/`, and pre-correction proof in `/root/.cache/kdev-control/runs/acp-policy-warning-corrections-20261218/` and `/root/.cache/kdev-control/runs/acp-policy-warning-20261218/`.

- **Task 01 (Show one Codex policy warning):** lint suppressions were replaced with extraction and test splitting: `settledFailureExtraActions` was extracted from `action-message.tsx`, and the added Codex warning tests moved into two focused files while preserving every positive and negative pairing assertion. Fresh Vitest passed all 4 files / 73 tests, web typecheck exited 0, oxlint `--deny-warnings` exited 0 and the i18n guard passed. Desktop chromium passed 11 tests (1.5m) and mobile-chrome passed 4 tests (34.6s), with refreshed captures in the round-7 directory.
- **Task 02 (Reconcile Claude shell jobs):** legacy read-time repair accepts both the verified streaming bridge split and the production inspection-only launch plus snapshot provider split when the provider `shell:` entity names the exact launch call, with matching native scope, source/origin and unique provider/run evidence; unencoded, malformed, mismatched-terminal, duplicate-provider, foreign-capability and unrelated rows stay separate. The shell identity E2E helper was refactored into an options object and focused journey helpers with no complexity/max-params suppressions while preserving all legacy/incident assertions. Fresh desktop chromium (1 test, 36.9s) and mobile-chrome (1 test, 19.1s) passed with Active (0)/History (1) assertions and refreshed captures; typecheck, oxlint and i18n guard exited 0. Merged-tree race suite (`order02-race.log` in r6), verbose blocker tests, isolated `TestReviewIncidentCapabilities` probe, PostgreSQL dialect tests, `sqlguard`, race storeconformance against disposable PostgreSQL 18 and merge-commit hook receipt passed.
- **Task 03 (Recover Claude notification turns):** ACP v2 settles an explicit unsolicited idle error as one failure with lifecycle sequence, native-session, pending-successor and terminal-state safeguards, clears activity so stale end_turn cannot synthesize success, and treats post-replay-complete frames as live only for a fresh complete running-to-idle cycle during reconnect commit. Notification inputs are unchanged by the merge; merged-tree race suite (`order03-race.log`) and `cmd/mock-agent` tests (`order03-mock-agent.log`) passed and round-3 evidence remains valid for adapter/orchestrator/lifecycle cases, verbose v2/lifecycle blocker tests, v1 and v2 desktop/mobile specs and four refreshed v2 captures; first v2 attempt failure logs are retained.
- **Persistence and upgrade checks:** `go run ./cmd/sqlguard ./internal` exited 0 (`sqlguard.log`); round-3 `go test -trimpath -tags fts5 -race -count=1 ./internal/persistence/storeconformance` passed against an isolated disposable PostgreSQL 18 database selected by `KANDEV_TEST_POSTGRES_DSN` (`storeconformance.log`). The upgrade manifest requires `task_session_background_work.source_provenance` and v0.93.0 upgrade/replay passed for SQLite and PostgreSQL.
- **Shared checks:** round-5 commit hook receipt shows harness file lint, documentation catalog, architecture lint, specification lint, gofmt, changed-Go lint, Prettier, web lint, i18n guard, e2e sleep guard, public copy em-dash guard and commitlint all passed (`commit-hooks.log`); `pnpm run typecheck` exited 0 (`typecheck.log`); `python3 scripts/plan.py validate docs/plans/acp-policy-warning` validated all work orders with zero evidence gaps and implementation handoff returned `action=complete`; `python3 scripts/list-docs.py validate` and `python3 scripts/lint-spec-files.py --all` passed; `git diff --check` passed.
- **Public docs:** No public documentation change is needed; this restores existing warning and background-work behavior without changing CLI commands, config keys, install/deploy flows, APIs, or user-facing workflow contracts.

## Risks

An overly broad repair could end a live successor. Require matching evidence and negative replay tests. Provider wording can drift. Preserve both rows on any discrepancy.
