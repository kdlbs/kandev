---
created: 2026-12-04
status: complete
requirements:
  - REQ-UI-KANDEV-MCP-TOOL-RESULTS-001
system_design:
  - ../../specs/ui/system-design/kandev-mcp-tool-results.md
legacy_specs: []
---

# Fix plan for MCP list counts

## Overview

Correct the task transcript summaries for `list_agents_kandev`,
`list_workspaces_kandev`, and `list_workflows_kandev`. One work order adds the
regression, corrects the summaries, and verifies the desktop and phone rows.
[GitHub issue #5721](https://github.com/kdlbs/kandev/issues/5721)

## Evidence

The MCP handlers return the lists as JSON text to the agent. The reported
Cursor ACP activity has `metadata.normalized.generic.output` of
`{"success": true}`. The Cursor adapter passes this shape through in its
existing fixture. The original Cursor ACP frame is unavailable for this
investigation. [MCP handlers](../../../apps/backend/internal/mcp/server/handlers.go),
[agent list handler](../../../apps/backend/internal/mcp/server/config_handlers.go),
[Cursor adapter test](../../../apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_cursor_test.go)

`extractMcpResult` keeps the plain success object. All three renderers replace
the absent array with `[]` before they calculate the count. The resulting
`items.length` is zero. A temporary Vitest test reached the normal
`KandevToolMessage` entry point and reproduced each false zero. Three control
cases showed the correct counts for actual empty and non-empty lists.
[Result parser](../../../apps/web/components/task/chat/messages/kandev/parse.ts),
[list renderers](../../../apps/web/components/task/chat/messages/kandev/list-renderers.tsx)

## Scope

The UI system owns the transcript summary and the fallback for missing count
data. The Agents system owns ACP result normalization. The MCP handlers own
the list response that the agent receives.

## Technical approach

Keep the collection optional during result selection in the renderer.
Reuse `pickArray` and `pickNumber`. Share the total validation and array length
fallback across the three affected renderers. If the result supplies a valid
total, use it. If the total is absent or invalid, use the array length. Both
forms can represent zero.

When neither source supplies a count, let the row opt in to a completion label.
Reuse `task:completed`. In `KandevRow`, use the existing permission and status
rules to show this label for a successful completion. An explicit MCP failure
marker (`isError: true` or a non-empty `error`) overrides an ACP `complete`
status before the fallback so failed calls use the existing error presentation.
The workflow row keeps its workspace ID. Show the separator only between the ID
and a numeric count. The real list items remain available in the expandable
body.

## ASCII UI preview

### UI-01 Discovery list row

Open the task chat and view a completed list call that has only a success flag.

```text
Current     Kandev: List Agents   0 agents
Proposed    Kandev: List Agents   Completed
```

Desktop and phone use the same inline summary in the scrollable transcript.
Spacing is illustrative. The label occupies the result summary area and needs
no tap. When results contain items, users can expand the row.
`AC-UI-KANDEV-MCP-TOOL-RESULTS-001.3` through `.5` apply to this view.

## Tests

- `.1` and `.2` use the existing `kandev/parse.test.ts` cases for structured
  content and JSON text fallback.
- `.4` uses `kandev-tool-message-list-counts.test.tsx` to cover a total, a list
  without a total, and a known zero. The existing renderer suite covers the
  workspace list body and permission states.
- `.5` adds `shows completion for %s when count data is absent` for all three
  tools in `kandev-tool-message-list-counts.test.tsx`. The success-only fixture
  shows a zero and fails before the fix. Invalid count data, a raw `error`
  marker under ACP status `complete`, the standard MCP `isError: true` envelope,
  and a failed call cover the completion status boundary.

## E2E tests

Use `mcp-list-counts.spec.ts` in `chromium` and `mobile-mcp-list-counts.spec.ts`
in `mobile-chrome`. Seed a status-only workflow call and a workflow call with
entries through the existing session-message fixture. Wait for the
session-specific subscription acknowledgements before seeding live messages,
then arm the session message wait before adding each normalized completion.
Assert the visible completion label, workspace context, count, and disclosed
item in task chat. Check the result summaries again after reload. These checks
cover `.3` through `.5` and use the persisted activity shape from the report.

## Work orders

- [x] [Task 01 Render list completion](task-01-render-list-completion.md)

## Verification results

- Temporary renderer reproduction at `017db85a50a3` showed false zeros for all
  three success-only results. All three controls passed. The temporary test
  file was removed.
- `TestCursorMCPFrameNormalizesIdentityArgumentsAndResult` passed and confirmed
  that the adapter preserves the synthetic success object.
- The existing renderer and parser suites passed 64 tests. The specification
  catalog, specification lint, and PR documentation coverage preflight passed.
- Implementation resolves the count from a non-negative safe integer `total`
  first, then the named item array. The three list renderers opt in to the
  `KandevRow` completion fallback only when both sources are absent. `KandevRow`
  shows `task:completed` only for a complete, non-rejected row without a pending
  permission.
- Explicit MCP failure markers (`isError: true` or a non-empty `error`) override
  an ACP `complete` status before the completion choice, so raw mock-agent
  failures and standard MCP error envelopes use the existing error presentation.
- `pnpm exec vitest run components/task/chat/messages` passed 74 files and 777
  tests. The focused parser/renderer run passed 96 tests, including the new
  count, raw-error, and `isError` envelope regressions.
- `pnpm run typecheck`, `pnpm run lint`, specification validation and lint, and
  the i18n key check passed.
- `pnpm e2e:run --host --shards 1 --project chromium -- tests/chat/mcp-list-counts.spec.ts`
  passed. The matching `--no-build` `mobile-chrome` run for
  `tests/chat/mobile-mcp-list-counts.spec.ts` also passed.
- The E2E helper waits for `session.subscribe` and
  `session.conversation.subscribe` acknowledgements before seeding live
  messages.
- Review hardening checks `content` after empty `output` and `result`
  envelopes, documents all accepted failure-marker envelopes, and asserts the
  separator appears between the workspace chip and the count.

## Risks

- A truthiness check on the total can hide an actual zero.
- If a completion label bypasses the status rules in `KandevRow`, it can
  conflict with a rejected permission.
