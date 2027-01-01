---
id: "01-render-list-completion"
title: "Render list completion"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-UI-KANDEV-MCP-TOOL-RESULTS-001
acceptance_criteria:
  - AC-UI-KANDEV-MCP-TOOL-RESULTS-001.1
  - AC-UI-KANDEV-MCP-TOOL-RESULTS-001.2
  - AC-UI-KANDEV-MCP-TOOL-RESULTS-001.3
  - AC-UI-KANDEV-MCP-TOOL-RESULTS-001.4
  - AC-UI-KANDEV-MCP-TOOL-RESULTS-001.5
system_design:
  - ../../specs/ui/system-design/kandev-mcp-tool-results.md
---

# Task 01 Render list completion

## Summary

When the activity result supplies a count, show that count. When a successful
list call has insufficient count data, show the localized completion label.

## In scope

- Add `shows completion for %s when count data is absent` to the focused Vitest
  suite. Use `kandevToolCall` with `{ success: true }` and a compatible Cursor
  tool name. Observe the false zero before changing the renderer. Cover a
  known zero, a non-empty list, an explicit total, and invalid count data.
  Verify that the completion label respects the error and permission states.
- Read count availability before applying an empty array default to body data.
  Add the completion label to the status path in `KandevRow`. If the count is
  unknown, opt in from the agent, workspace, and workflow list renderers.
- Use a shared Playwright scenario in both viewport projects. Use the existing
  `seedSessionMessage` and `SessionPage.activeChat` paths. Arm the session
  message wait before adding the normalized completion. Scope assertions to
  rows by seeded message ID. Verify live and replayed summaries. In the case
  with entries, expand the row and verify an item name.

## Acceptance

- A successful row with only completion metadata shows `Completed`. An error
  or a pending or rejected permission keeps its own status.
- A row with count data shows the correct pluralized count, including zero.
  When a workflow call names a workspace, the row shows its ID.
- Desktop and phone task chat show the same summaries live and after reload.

## ASCII UI preview

### UI-01 Discovery list row

```text
Current     Kandev: List Agents   0 agents
Proposed    Kandev: List Agents   Completed
```

Use [the full preview](plan.md#ui-01-discovery-list-row) for the shared desktop
and phone placement. This view covers `AC-UI-KANDEV-MCP-TOOL-RESULTS-001.3`
through `.5`.

## Verification

Run the first command before and after the renderer change. Run the remaining
commands after the renderer and browser tests are complete.

```bash
pnpm --dir apps install --frozen-lockfile
(cd apps/web && pnpm run test components/task/chat/messages/kandev-tool-message-list-counts.test.tsx components/task/chat/messages/kandev-tool-message.test.tsx components/task/chat/messages/kandev/parse.test.ts)
(cd apps/web && pnpm exec oxlint -c oxlint.config.mjs --deny-warnings components/task/chat/messages/kandev/list-renderers.tsx components/task/chat/messages/kandev/shared.tsx components/task/chat/messages/kandev-tool-message-list-counts.test.tsx e2e/tests/chat/mcp-list-counts-helpers.ts e2e/tests/chat/mcp-list-counts.spec.ts e2e/tests/chat/mobile-mcp-list-counts.spec.ts)
(cd apps/web && pnpm run typecheck)
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium -- tests/chat/mcp-list-counts.spec.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --project mobile-chrome -- tests/chat/mobile-mcp-list-counts.spec.ts)
```

## Files likely touched

- `apps/web/components/task/chat/messages/kandev/list-renderers.tsx`
- `apps/web/components/task/chat/messages/kandev/shared.tsx`
- `apps/web/components/task/chat/messages/kandev-tool-message-list-counts.test.tsx`
- `apps/web/e2e/tests/chat/mcp-list-counts-helpers.ts`
- `apps/web/e2e/tests/chat/mcp-list-counts.spec.ts`
- `apps/web/e2e/tests/chat/mobile-mcp-list-counts.spec.ts`

## Dependencies

None.

## Risks

The reported ACP activity omits the list. Use the saved result shape in the
browser fixture so the test exercises the fallback in the real transcript.

## Parallelism

`sequential`

## Inputs

- [Requirements](../../specs/ui/requirements/kandev-mcp-tool-results.md)
- [Discovery list summary design](../../specs/ui/system-design/kandev-mcp-tool-results.md#discovery-list-summaries)
- [Nearby browser fixture](../../../apps/web/e2e/tests/chat/copilot-rich-output-helpers.ts)

## Results

Completed on 2026-12-04. Discovery list summaries now prefer a non-negative
safe integer `total`, then the named item array, and show the localized
`Completed` fallback only when both count sources are absent. `KandevRow`
checks tool status and permission state before the fallback, so errors, pending
permissions, and rejected permissions keep their own presentation. Explicit MCP
failure markers (`isError: true` or a non-empty `error`) override an ACP
`complete` status, including when parsing text content would otherwise discard
the marker. Workflow rows retain the workspace ID and add the separator only
before a numeric count.

The focused and full chat-message suites, `pnpm run typecheck`, `pnpm run lint`,
and both Playwright viewport runs pass. The E2E helper waits for the session
subscription acknowledgements before seeding, and the desktop and mobile
scenarios assert the live and replayed summaries, workspace context, count, and
disclosed workflow item.
