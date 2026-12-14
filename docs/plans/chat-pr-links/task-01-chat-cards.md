---
id: "01-chat-cards"
title: "Render GitHub cards in chat"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-INTEGRATIONS-CHAT-PR-001
acceptance_criteria:
  - AC-INTEGRATIONS-CHAT-PR-001.1
  - AC-INTEGRATIONS-CHAT-PR-001.2
system_design:
  - ../../specs/integrations/system-design/chat-pr-links.md
---

# Render GitHub cards in chat

## Summary

Share Markdown destination extraction between user and assistant messages. Extend the existing URL parser with strict chat validation, reuse scoped PR data and localize all new labels.

## In scope

Implement UI-01 and its unit and browser scenarios in the [plan](plan.md#tests).

## Out of scope

Task mutations and agent instructions.

## Acceptance

- Both message roles handle raw and named links once per identity, skip code and preserve prose.
- Cards remain accessible and useful on provider failure and phone layouts.

## ASCII UI preview

[Combined preview](plan.md#ascii-ui-preview)

### UI-01 Chat below a completed message

```text
Both PRs are ready. [Core] [Website]
[ kdlbs/kandev #5887   Open   Checks passed ]
[ Release highlights                        ]
[ kdlbs/landing #199                        ]
```

Keep prose and stack links in the scrolling conversation. The second card
shows loading or unavailable metadata. On phones wrap state and checks onto
the next line within the same tap target. Labels are illustrative. Verify
keyboard focus, wrapping and replay for AC-INTEGRATIONS-CHAT-PR-001.1 and AC-INTEGRATIONS-CHAT-PR-001.2.

## Verification

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm run typecheck)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
(cd apps && pnpm --filter @kandev/web exec vitest run components/task/chat/messages/chat-pr-cards.test.tsx components/task/task-github-pr-url)
(cd apps/web && pnpm run i18n:check)
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/chat/chat-pr-cards.spec.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --project mobile-chrome tests/chat/mobile-chat-pr-cards.spec.ts)
```

## Files likely touched

- `apps/web/components/task/chat/messages/user-message-body.tsx`
- `apps/web/components/task/chat/messages/agent-message-content.tsx`
- `apps/web/components/task/task-github-pr-url.ts`
- `apps/web/hooks/domains/github/use-pr-info-by-url.ts`
- `apps/web/components/task/chat/messages/chat-pr-cards.test.tsx`

## Dependencies

None.

## Risks

Streaming may duplicate links or expose stale provider data after switching workspaces.

## Parallelism

sequential

## Inputs

[Design](../../specs/integrations/system-design/chat-pr-links.md) and [test mapping](plan.md#tests).

## Results

Implemented Work Order 01.

- Extended the shared URL parser with strict chat validation and added
  Markdown prose destination extraction for user and assistant messages,
  skipping code, hidden content, workflow instructions, and tool records while
  preserving prose and deduplicating identities.
- Added ordered accessible PR cards with viewer-authorized task PR metadata
  joins, scoped fallback lookup for known public repositories, stale response
  protection, localized labels, and phone wrapping/tap-target behavior.
- Added unit coverage for extraction, URL validation, metadata joins, stale
  lookups, accessibility, streaming, and tool-record skipping. Added desktop
  and mobile browser specs covering live and replayed cards, duplicates, code,
  long labels, failed metadata, keyboard/touch activation, and wrapping.
- Hardened follow-up: task metadata requires public `github.com` host identity
  with safe legacy `pr_url` fallback, draft state is carried through cards,
  provider lookups skip already-loaded targets while streaming, and access
  changes clear stale metadata with retry after transient failure.
- Verified targeted Vitest, `pnpm run typecheck`, i18n checks, changed-file
  Oxlint, docs validation, and the chromium/mobile-chrome `chat-pr-cards`
  Playwright specs.
