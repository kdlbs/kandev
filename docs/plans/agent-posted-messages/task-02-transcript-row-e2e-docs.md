---
id: "02-transcript-row-e2e-docs"
title: "Transcript row, E2E, and docs"
status: done
wave: 2
depends_on:
  - "01-backend-post-message-tool"
plan: "plan.md"
requirements:
  - REQ-AGENTS-AGENT-POSTED-MESSAGES-001
acceptance_criteria:
  - AC-AGENTS-AGENT-POSTED-MESSAGES-001.1
  - AC-AGENTS-AGENT-POSTED-MESSAGES-001.3
  - AC-AGENTS-AGENT-POSTED-MESSAGES-001.8
  - AC-AGENTS-AGENT-POSTED-MESSAGES-001.9
  - AC-AGENTS-AGENT-POSTED-MESSAGES-001.10
system_design:
  - ../../specs/agents/system-design/agent-posted-messages.md
---

# Task 02: Transcript Row, E2E, and Docs

## Summary

Show the `post_message_kandev` tool call as a compact row that does not repeat
the content, prove the explain-then-ask workflow on desktop and phone, and
document the tool.

## In scope

- `apps/web/components/task/chat/messages/kandev/`: add a `post_message`
  renderer to `KANDEV_RENDERERS` that returns a non-expandable `KandevRow`
  titled "Posted message" for every status. Add the key to every locale under
  `apps/web/src/locales/` per `apps/web/LOCALIZATION.md`.
- `apps/backend/cmd/mock-agent`: add a `clarification-posted-context` scenario
  that emits short text, reports a `tool_call` for `post_message_kandev`, calls
  the tool with Markdown (heading, list, bold), calls
  `ask_user_question_kandev`, then reports the answer. The mock emitter's
  `callMCPTool` does not report tool calls, so the scenario must emit one
  before the call to exercise the confirmed barrier.
  Register it and list it in `SCENARIOS.md`.
- `apps/web/e2e/tests/chat/`: add a desktop spec and a `mobile-` spec using
  `seedClarificationSession` with a profile whose mock agent is registered
  under the `claude-acp` ID (the mock supports routing-ID overrides in E2E
  mode). The default `mock-agent` profile does not get the tool; cover that
  gating in Task 01's Go tests, not E2E. Assert that the posted Markdown renders as agent
  text (heading and list elements) after the leading text and before the
  question card, that the compact
  row shows no posted content, and that the posted message remains after
  reload.
- `docs/public/agent-communication.md`: document `post_message_kandev` and the
  explain-then-ask pattern. Posts are published inside agentctl, so there is
  no `mcp.post_message` backend action to add to `docs/public/websocket-api.md`.

## Out of scope

- Any change to how ordinary agent messages render.
- Rendering the route tag.

## ASCII UI preview

See [UI-01 in the plan](plan.md#ascii-ui-preview). Required structure: compact,
non-expandable tool row; posted content in the normal agent-message layout;
question card after it; same order on phone.

## Acceptance

- Desktop and phone E2E pass and show the leading text, the posted Markdown,
  and the question in that order, live and after reload.
- The compact row never contains the posted content.
- Locale and public-doc validators pass.

## Verification

```bash
# From the repository root, in a fresh worktree:
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm vitest run components/task/chat/messages/kandev/registry.test.ts components/task/chat/messages/kandev/post-message-renderer.test.tsx)
(cd apps/web && pnpm run typecheck)
(cd apps/web && pnpm run lint)
(cd apps/web && pnpm e2e:run --host e2e/tests/chat/clarification-posted-context.spec.ts)
(cd apps/web && pnpm e2e:run --host --project mobile-chrome e2e/tests/chat/mobile-clarification-posted-context.spec.ts)
(cd apps/backend && go test -trimpath -tags fts5 ./cmd/mock-agent/... -count=1)
node scripts/validate-public-docs.mjs
python3 scripts/lint-spec-files.py --all
```

## Files likely touched

- `apps/web/components/task/chat/messages/kandev/registry.ts`
- `apps/web/components/task/chat/messages/kandev/post-message-renderer.tsx` (new)
- `apps/web/components/task/chat/messages/kandev/registry.test.ts`
- `apps/web/src/locales/*/task.json`
- `apps/backend/cmd/mock-agent/scenarios.go`
- `apps/backend/cmd/mock-agent/scenarios_clarification.go`
- `apps/backend/cmd/mock-agent/SCENARIOS.md`
- `apps/web/e2e/tests/chat/clarification-posted-context.spec.ts` (new)
- `apps/web/e2e/tests/chat/mobile-clarification-posted-context.spec.ts` (new)
- `docs/public/agent-communication.md`

## Dependencies

- Task 01 provides the tool and action the mock agent calls.

## Risks

- The E2E profile must resolve to `agent_name = "claude-acp"`, or the tool is
  not offered and the scenario fails at the MCP call. Check
  `apps/web/e2e/helpers/api-client.ts` for the existing override.
- The mock-agent binary must be rebuilt for E2E; follow
  `apps/backend/cmd/mock-agent/AGENTS.md`.
- i18n generators can touch unrelated catalogs; revert unrelated locale files.

## Parallelism

`sequential`

## Results

- `PostMessageRenderer` shows a compact, non-expandable "Kandev: posted
  message" row; `postMessageTool` is in every locale. zh-hk, zh-tw, and pseudo
  were added by hand because the generators rewrote unrelated entries.
- Mock scenario `clarification-posted-context` reports a Claude-shaped
  `post_message_kandev` tool call, posts Markdown, then asks.
- `clarification-posted-context.spec.ts` (chromium) and
  `mobile-clarification-posted-context.spec.ts` (mobile-chrome) run the mock
  under `claude-acp` through `KANDEV_MOCK_PROVIDERS`. They assert the Markdown
  renders once as agent text below the leading text, survives reload and the
  answer, stays within the phone viewport, and is stored as an agent `message`
  with `posted_ordering: "confirmed"`. Both pass.
- Public docs: new section in `docs/public/agent-communication.md` and a row
  in its related-tools table; `validate-public-docs.mjs` passes.
- Also passing: renderer vitest, `pnpm run lint`, `pnpm run typecheck`,
  `pnpm run i18n:check`, mock-agent build and vet.
- Review follow-up: both E2E specs check the stored order (post tool call,
  posted message, then question) as soon as the question is pending. Both
  reload and check the transcript again on desktop and phone.
