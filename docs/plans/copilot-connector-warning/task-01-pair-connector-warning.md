---
id: "01-pair-connector-warning"
title: "Pair Copilot connector warnings with their text"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-ACP-SESSION-EVENTS-003
acceptance_criteria:
  - AC-AGENTS-ACP-SESSION-EVENTS-003.1
  - AC-AGENTS-ACP-SESSION-EVENTS-003.3
  - AC-AGENTS-ACP-SESSION-EVENTS-003.5
  - AC-AGENTS-ACP-SESSION-EVENTS-003.6
  - AC-AGENTS-ACP-SESSION-EVENTS-003.7
  - AC-AGENTS-ACP-SESSION-EVENTS-003.8
  - AC-AGENTS-ACP-SESSION-EVENTS-003.13
system_design:
  - ../../specs/agents/system-design/acp-session-events.md
---

# Pair Copilot connector warnings with their text

## Summary

Keep one generic warning per receipt. Consume only its immediate duplicate
before assistant activity starts.

## Inputs

Use the [captured frames and control](https://github.com/kdlbs/kandev/issues/5878),
[provider notices](../../specs/agents/requirements/acp-session-events.md#req-agents-acp-session-events-003-provider-notices)
and [ordered binding rules](../../specs/agents/system-design/acp-session-events.md#startup-binding-and-echo-consumption).

## In scope

1. Add TestObservedCopilotConnectorWarningPair beside the skill-budget tests.
   Use their helpers with creation and native binding pending. Replay the two
   captured frames. Drain before and after the matching binding barrier.
   Run the first command and observe the unexpected pre-bind assistant chunk.
2. In qualifyCopilotNativeWarning keep the eligible generic notice intact.
   Return data.Message alongside it only for exact `managed_connectors_unavailable`.
   Update stale skill-only matcher comments. Keep existing acceptance gates,
   FIFO ordering, barrier and one-shot clearing.
3. Extend the mock's subscribed startup sequence with the captured pair before
   the existing skill-budget pair. Share the pair emitter by passing the warning
   type. Keep idle skill-budget behavior. Extend both existing browser tests
   through their shared helper. Filter generic rows by the connector title.

## Out of scope

Historical duplicates, new condition keys, renderer changes and broad text filters.

## Acceptance

1. Startup emits nothing for the pair before binding, then one warning with
   original title and empty condition. Live pairs also emit one notice each.
   Native-only warnings survive. Text alone remains an assistant chunk.
2. Only the next same-session ID-less text exactly equal to `Warning: ` plus
   the original message is consumed. Reuse boundary cases for whitespace,
   changed text, different session, message ID, intervening events and replay.
   Check an unrelated generic warning with identical text cannot arm the matcher.
3. Verify UI-01 before and after reload, one setup turn, no stored assistant
   echo or extra unread activity, and phone wrapping without overflow. Reuse
   the projection test for receipt retries and independent equal occurrences.

## ASCII UI preview

[UI-01](plan.md#ascii-ui-preview). Desktop and phone task chat at startup and
reload (003.5, 003.8, 003.13). Preserve the scrolling transcript and normal
reply. The abbreviated provider text wraps on phone.

```text
Before: Assistant warning + warning row + reply
After:  [!] Connected Connectors could not be loaded...
        Assistant  Fixture ready.
```

## Files likely touched

- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_copilot_connector_warning_test.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_copilot_skill_budget_warning.go`
- `apps/backend/cmd/mock-agent/copilot_skill_budget_fixture.go`
- `apps/backend/cmd/mock-agent/copilot_connector_warning_fixture_test.go`
- `apps/web/e2e/tests/chat/copilot-skill-budget-warning-helpers.ts`
- `apps/web/e2e/tests/chat/copilot-skill-budget-warning.spec.ts`
- `apps/web/e2e/tests/chat/mobile-copilot-skill-budget-warning.spec.ts`

## Verification

From the repository root, run the focused commands:

```bash
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run '^(TestObservedCopilotConnectorWarningPair|TestCopilotConnectorWarningPairBoundaries|TestCopilotSkillBudgetWarning.*|TestSessionNoticeCopilotStructuredAdvisories)$' ./internal/agentctl/server/adapter/transport/acp)
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run '^(TestCopilotConnectorWarningStartupPrecedesSkillBudgetPair|TestCopilotSkillBudgetFixtureEmitsNativePair|TestCopilotSkillBudgetIdlePairsEmitBothWarnings)$' ./cmd/mock-agent)
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run '^TestSessionNoticeProjectionKeepsIndependentOccurrences$/^sqlite$' ./internal/task/repository/sqlite)
(cd apps && pnpm install --frozen-lockfile)
make -C apps/backend build
bash scripts/lint-go-changed \
  apps/backend/cmd/mock-agent/copilot_connector_warning_fixture_test.go \
  apps/backend/cmd/mock-agent/copilot_skill_budget_fixture.go \
  apps/backend/cmd/mock-agent/copilot_skill_budget_fixture_test.go \
  apps/backend/internal/agentctl/server/adapter/transport/acp/adapter.go \
  apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_copilot_connector_warning_test.go \
  apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_copilot_skill_budget_warning.go \
  apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_updates.go \
  apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_copilot_session_events.go
(cd apps/web && pnpm run typecheck)
(cd apps/web && pnpm exec oxlint -c oxlint.config.mjs --deny-warnings e2e/tests/chat/copilot-skill-budget-warning-helpers.ts e2e/tests/chat/copilot-skill-budget-warning.spec.ts e2e/tests/chat/mobile-copilot-skill-budget-warning.spec.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/chat/copilot-skill-budget-warning.spec.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --project mobile-chrome tests/chat/mobile-copilot-skill-budget-warning.spec.ts)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Dependencies

None.

## Risks

A generic matcher could suppress legitimate output. Preserve the category gate
and verify the normal reply remains visible.

## Parallelism

Sequential.

## Results

- `TestObservedCopilotConnectorWarningPair` passes in the ACP adapter package.
  The startup pair emits nothing before the binding barrier, then publishes one
  generic warning with the original title and no assistant chunk. Two live pairs
  publish one warning each and consume one echo each.
- `TestCopilotConnectorWarningPairBoundaries` passes for text-only control,
  native-only warnings, an unrelated generic warning with equal text, a
  different session, a message ID, an intervening native event, a second echo,
  exact provider whitespace, and load replay.
- `TestCopilotConnectorWarningStartupPrecedesSkillBudgetPair` passes in the
  mock-agent package. Startup writes the captured connector pair before the
  existing skill-budget pair.
- `TestCopilotSkillBudgetIdlePairsEmitBothWarnings` passes in the mock-agent
  package. The idle emitter writes both skill-budget warnings with their exact
  messages and echoes.
- The existing skill-budget and structured-advisory adapter tests remain green.
  `TestSessionNoticeProjectionKeepsIndependentOccurrences` passes on SQLite for
  independent equal generic occurrences, receipt replay, and list projection.
- Desktop and phone Playwright tests pass with one connector row before the
  skill-budget row and setup reply, zero stored `Warning:` echoes, one setup
  turn, no unread activity, reload persistence, and phone wrapping without
  overflow.
- `make -C apps/backend build`, changed-package Go lint, `pnpm run typecheck`,
  targeted Oxlint, the specification catalog and linter, and `git diff --check`
  pass.
