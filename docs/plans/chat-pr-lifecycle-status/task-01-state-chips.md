---
id: "01-state-chips"
specification_version: 1
title: "Show PR state on chat chips"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-INTEGRATIONS-CHAT-PR-001
acceptance_criteria:
  - AC-INTEGRATIONS-CHAT-PR-001.3
  - AC-INTEGRATIONS-CHAT-PR-001.6
system_design:
  - ../../specs/integrations/system-design/chat-pr-links.md
---

# Task 01: Show PR state on chat chips

## Summary

Chat chips fetch any accessible PR and use one color per PR state.

## In scope

- The changes in the plan's technical approach and their tests.

## Out of scope

- Other PR status surfaces and server changes.

## Acceptance

- An open PR in a repository outside the workspace list shows its title and a
  green icon. Draft, unknown and refused PRs stay gray.
- Checks and review changes do not alter the icon.
- No more than six lookups run at once.

## ASCII UI preview

See [UI-01](plan.md#ui-01-chat-chip-states) for AC-INTEGRATIONS-CHAT-PR-001.3.

```text
[green PR] #25  open
[gray PR] #26   draft or unknown
```

## Scenarios

```json
{"version":1,"inputs":["apps/web/components/task/chat/messages/chat-pr-card-lookup.ts","apps/web/components/task/chat/messages/chat-pr-cards.tsx","apps/web/components/task/chat/messages/chat-pr-cards.test.tsx","apps/web/e2e/tests/chat/chat-pr-cards-helpers.ts"],"scenarios":[{"id":"lookup","ac":["AC-INTEGRATIONS-CHAT-PR-001.6"],"owner":"01-state-chips","setup":"empty workspace repository list and many PR links","action":"render the message, including a refused lookup","expected":"allowed PRs resolve, refusal stays gray, at most six requests run at once","check":"vitest chat-pr-cards.test.tsx","surfaces":[]},{"id":"state-colors","ac":["AC-INTEGRATIONS-CHAT-PR-001.3"],"owner":"01-state-chips","setup":"linked and unlinked PRs","action":"load live and replayed chat, then change checks, review and state","expected":"the icon follows only the PR state","check":"Playwright chat-pr-cards and mobile-chat-pr-cards","surfaces":["desktop","phone"]}]}
```

## Verification

```bash
(cd apps/web && pnpm exec vitest run components/task/chat/messages/chat-pr-cards.test.tsx)
(cd apps/web && pnpm run typecheck)
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/chat/chat-pr-cards.spec.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --no-build --project mobile-chrome tests/chat/mobile-chat-pr-cards.spec.ts)
```

## Files likely touched

- The scenario inputs above.

## Dependencies

None.

## Risks

- Dropping the client gate must not surface metadata after a workspace or
  viewer change. The existing stale-response tests cover this.

## Parallelism

`sequential`

## Inputs

- System design: Metadata and geometry.

## Results

Completed 2026-12-29.

- Seven new or changed component tests failed before the source edits. All 918
  tests in `components/task/chat/messages` pass after them.
- `typecheck` and `oxlint` on the changed files pass.
- The chat PR card and task PR observation specs pass on `chromium` and
  `mobile-chrome`, with a fresh backend and web build.
