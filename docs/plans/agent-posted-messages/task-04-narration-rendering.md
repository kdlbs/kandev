---
id: "04-narration-rendering"
title: "Narration rendering"
status: cancelled
wave: 3
depends_on:
  - "03-upstream-thinking-kind"
plan: "plan.md"
requirements:
  - REQ-AGENTS-AGENT-POSTED-MESSAGES-003
acceptance_criteria:
  - AC-AGENTS-AGENT-POSTED-MESSAGES-003.1
  - AC-AGENTS-AGENT-POSTED-MESSAGES-003.2
  - AC-AGENTS-AGENT-POSTED-MESSAGES-003.3
  - AC-AGENTS-AGENT-POSTED-MESSAGES-003.4
system_design:
  - ../../specs/agents/system-design/agent-posted-messages.md
---

# Task 04: Narration Rendering

## Summary

Carry the upstream thinking kind from the ACP adapter to the stored thinking
row, and label narration rows in the transcript.

Blocked until Task 03 records a shipped upstream contract.

## In scope

- `internal/agentctl/server/adapter/transport/acp/adapter_updates.go`: read the
  agreed `_meta` key on `agent_thought_chunk` and set `ThinkingKind` on the
  reasoning event. Ignore unknown values.
- `internal/agentctl/types/streams`: `ThinkingKind` field. A kind change starts
  a new canonical message segment.
- `internal/task/repository/sqlite/agent_delivery_projection.go`: store
  `metadata.thinking_kind`.
- `apps/web` thinking renderer: localized narration label in every locale,
  text still expandable. Rows without the kind are unchanged.
- Mock-agent scenario and one desktop plus one phone E2E using a recorded
  narration frame.
- Bump the claude-agent-acp pin to the first version with the contract.

## Out of scope

- Signature decoding or heuristics.
- Recovering original prose.

## ASCII UI preview

See [UI-02 in the plan](plan.md#ascii-ui-preview). Required structure: same
collapsible row as Thinking, narration label in place of the Thinking label,
summary text inside.

## Acceptance

- A thought chunk with the narration kind produces a thinking row with
  `metadata.thinking_kind = "narration"` and the localized label, live and
  after reload, on desktop and phone.
- Chunks without the kind, or with an unknown kind, render as ordinary
  Thinking.

## Verification

```bash
# From the repository root, in a fresh worktree:
(cd apps && pnpm install --frozen-lockfile)
(cd apps/backend && go test -trimpath -tags fts5 ./internal/agentctl/server/adapter/transport/acp/... -run 'Thought|Narration' -count=1)
(cd apps/backend && go test -trimpath -tags fts5 ./internal/task/repository/sqlite/... -run 'Narration|CanonicalAgentDelivery' -count=1)
(cd apps/web && pnpm run typecheck)
(cd apps/web && pnpm run lint)
(cd apps/web && pnpm e2e:run --host e2e/tests/chat/narration-thinking.spec.ts)
(cd apps/web && pnpm e2e:run --host --project mobile-chrome e2e/tests/chat/mobile-narration-thinking.spec.ts)
python3 scripts/lint-spec-files.py --all
```

## Files likely touched

- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_updates.go`
- `apps/backend/internal/agentctl/types/streams/agent.go`
- `apps/backend/internal/task/repository/sqlite/agent_delivery_projection.go`
- `apps/web/components/task/chat/messages/` thinking renderer
- `apps/web/src/locales/*/task.json`
- `apps/backend/cmd/mock-agent/` scenario
- `apps/web/e2e/tests/chat/narration-thinking.spec.ts` (new)
- `apps/web/e2e/tests/chat/mobile-narration-thinking.spec.ts` (new)
- claude-agent-acp version pin

## Dependencies

- Task 03: an agreed and shipped upstream contract.

## Risks

- The contract may differ from the proposal. Revise this work order first.

## Parallelism

`sequential`

## Results

Cancelled on 2026-12-02. The upstream contract this order waited for cannot
exist (see Task 03 results). A Kandev-only label for the default `updates`
display mode, where every Claude thinking row with text is a narration summary,
is tracked as a nice-to-have in kdlbs/kandev#5631.
