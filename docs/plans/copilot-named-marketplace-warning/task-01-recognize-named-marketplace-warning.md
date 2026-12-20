---
id: "01-recognize-named-marketplace-warning"
title: "Match the Copilot warning prefix"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-ACP-SESSION-EVENTS-008
acceptance_criteria:
  - AC-AGENTS-ACP-SESSION-EVENTS-008.1
  - AC-AGENTS-ACP-SESSION-EVENTS-008.2
  - AC-AGENTS-ACP-SESSION-EVENTS-008.3
  - AC-AGENTS-ACP-SESSION-EVENTS-008.4
system_design:
  - ../../specs/agents/system-design/acp-session-events.md
---

# Task 01. Match the Copilot warning prefix

## Summary

Match the exact warning prefix in the Copilot ACP classifier. Use the existing
session warning event for recognized chunks.

## In scope

- Add `TestCopilotManagedPluginsWarningPreparedPrefix` at the adapter boundary.
  Cover the prefix by itself and with generic inline and multiline details.
- Check normal handling for a prefix inside assistant text, a message ID,
  another provider, and an unbound session.
- Update the mock Copilot idle warning to use the exact prefix with a generic
  detail. Reuse the desktop and phone assertions.

## Out of scope

Historical transcript cleanup, marketplace connectivity, other warning types,
and changes to the status component or persistence.

## Acceptance

- The exact prefix emits one `copilot_managed_plugins_warning` per frame.
- The previous warning formats retain their classification. A prefix inside
  assistant text follows normal conversion.
- Idle retries result in one existing status row. They add zero assistant
  messages, turns, or unread state. The next reply remains visible.

## Verification

Run the new adapter regression first and record its expected failure. After
the repair, run the focused checks from the repository root.

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/agentctl/server/adapter/transport/acp ./cmd/mock-agent -run '^TestCopilotManagedPlugins' -count=1)
bash scripts/lint-go-changed apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_copilot_managed_plugins.go apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_copilot_managed_plugins_test.go apps/backend/cmd/mock-agent/copilot_managed_plugins_fixture.go
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm e2e:run --project chromium tests/chat/copilot-managed-plugins-warning.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome tests/chat/mobile-copilot-managed-plugins-warning.spec.ts)
git diff --check
```

## Files likely touched

- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_copilot_managed_plugins.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_copilot_managed_plugins_test.go`
- `apps/backend/cmd/mock-agent/copilot_managed_plugins_fixture.go`

## Dependencies

None.

## Risks

The prefix rule applies to the whole ACP chunk. The existing message ID and
session guards limit the scope of the match.

## Parallelism

Sequential.

## Inputs

- [ACP session events requirement](../../specs/agents/requirements/acp-session-events.md#req-agents-acp-session-events-008-copilot-managed-plugin-refresh-warnings)
- [ACP session events system design](../../specs/agents/system-design/acp-session-events.md#copilot-managed-plugin-refresh-warnings)
- [Reproduction and warning formats](plan.md#evidence)

## Results

The regression failed as expected before the fix. The prefix alone, the inline
detail, and the multiline detail each emitted `message_chunk`.

- The focused adapter and mock-agent tests passed after the fix.
- The changed-file Go lint command reported zero issues.
- Playwright passed one test each on desktop and phone. The desktop run built
  the artifacts. The phone run reused them with `--no-build`. The test shell
  cleared inherited `KANDEV_*` variables and added the host's Playwright
  library directory to `LD_LIBRARY_PATH`.
- The specification catalog, specification lint, and `git diff --check`
  passed. The privacy scan found no private marketplace identifier in the
  diff or changed files.
