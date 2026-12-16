---
created: 2026-12-01
status: in_progress
requirements:
  - REQ-AGENTS-AGENT-POSTED-MESSAGES-001
  - REQ-AGENTS-AGENT-POSTED-MESSAGES-002
  - REQ-AGENTS-AGENT-POSTED-MESSAGES-003
system_design:
  - ../../specs/agents/system-design/agent-posted-messages.md
legacy_specs: []
---

# Implementation Plan: Agent Posted Messages

## Overview

Add `post_message_kandev`, a built-in MCP tool that posts verbatim Markdown as
an ordinary agent message. agentctl injects the post into the agent output
stream after the matching tool call, so transcript order matches what the agent
did. Then point `ask_user_question_kandev` guidance at the tool. Narration
labelling follows once claude-agent-acp reports the thinking block kind.

Source: [kdlbs/kandev#5612](https://github.com/kdlbs/kandev/issues/5612).

## Decisions

- **Real message, not a rendered tool call (user, 2026-12-01).** Search,
  sharing, and conversation readers see posts without special cases.
- **Route tag (user, 2026-12-01).** `metadata.posted_via` records the route.
  `metadata.posted_ordering` records whether the ordering barrier was confirmed.
- **32 KiB content cap (user, 2026-12-01).**
- **Ordered through the agent output stream (user asked to prevent the race,
  2026-12-01).** agentctl's `forwardUpdates` persists the post after the
  matching tool call, with a 2-second barrier and an unconfirmed fallback. This
  replaces the earlier direct backend write.
- **Show narration when distinguishable (user, 2026-12-01).** It is not
  distinguishable today: the pinned claude-agent-acp 0.109.0 drops the signature. Kandev
  reads an explicit kind and never decodes signatures.
- **Retire when Anthropic fixes the defect (user, 2026-12-01).** The tool is a
  workaround. The system design's Retirement section defines the trigger and
  removal steps. Keep posting logic in new files so removal stays small.
  Narration labelling stays.
- **No existing upstream work (checked 2026-12-01).** claude-agent-acp has no
  issue or PR for forwarding the thinking kind. Pinned 0.109.0 and latest
  0.113.0 drop it.
- **Guidance on by default (user, 2026-12-01).** The defect is easy to miss, so
  Claude sessions get the routing guidance without an opt-in. No toggle;
  retirement removes it.
- **Claude ACP only (user, 2026-12-01).** Only `claude-acp` sessions that offer
  `ask_user_question_kandev` get the tool and its guidance, through a new
  `CapabilityPostMessage` set during executor profile resolution. Other agents
  keep today's tool list, descriptions, and prompt text.

## Work orders

| Order | Work order | Wave | Depends on | Result |
| --- | --- | --- | --- | --- |
| 01 | [Ordered post-message tool and guidance](task-01-backend-post-message-tool.md) | 1 | None | Tool, agentctl barrier and injection, projection tags, prompt and description changes |
| 02 | [Transcript row, E2E, and docs](task-02-transcript-row-e2e-docs.md) | 2 | 01 | Compact tool row, mock-agent scenario, desktop and phone E2E, public docs |
| 03 | [Upstream thinking-kind proposal](task-03-upstream-thinking-kind.md) | 1 | None | Cancelled: no per-block kind exists upstream to forward. |
| 04 | [Narration rendering](task-04-narration-rendering.md) | 3 | 03 | Cancelled: superseded by kdlbs/kandev#5631. |

Orders 01 to 02 deliver the issue's acceptance criteria. Orders 03 and 04 were
cancelled on 2026-12-02: Claude Code and the API report no per-block narration
kind. Narration labelling (requirement 003) is deferred to kdlbs/kandev#5631 as
a nice-to-have.

## ASCII UI preview

`UI-01: Task chat, agent explains then asks` (entry: task session chat while a
turn is running). The posted message uses the existing agent-message layout.
The only new row is the compact tool row. Structure is a requirement; spacing
and icons are illustrative.

Desktop:

```text
+--------------------------------------------------------------+
| [agent]  Let me check the options.                           |
|                                                              |
|  (wrench) Posted message                          [ok]       |   <- compact, not expandable
|                                                              |
| [agent]  ## Two ways to fix the import                       |   <- posted Markdown, same
|          1. **Pin the version**: keeps today's API.          |      renderer as agent text
|          2. **Upgrade**: needs three call-site changes.      |
|                                                              |
| [question] Which fix should I apply?                         |
|            ( ) Pin the version   ( ) Upgrade                 |
+--------------------------------------------------------------+
```

Phone: same order in the single-column transcript, wrapped to the viewport. The
transcript remains the scroll owner.

```text
+------------------------------+
| (wrench) Posted message [ok] |
| [agent]                      |
| ## Two ways to fix the       |
| import                       |
| 1. **Pin the version**: ...  |
| [question] Which fix ...     |
+------------------------------+
```

States: pending shows the compact row with a spinner. A failed call shows the
existing compact tool error, and no posted message appears.

`UI-02: Narration thinking row` (task 04, cancelled; see kdlbs/kandev#5631). Collapsed by default, like
Thinking. Phone uses the same row and wraps the label.

```text
+--------------------------------------------------------------+
| (thought) Summary: the original text was not delivered   [v] |   <- localized label
|   Explained two fix options for the import error.            |   <- expanded summary text
+--------------------------------------------------------------+
```

Maps to AC 001.3, 001.8, and 003.2.

## Verification strategy

- Go unit tests cover tool validation and gating, barrier claim and timeout,
  in-order injection between adapter events, commit failure, projection tags,
  and prompt text.
- A vitest case covers the compact row.
- Desktop and phone Playwright specs drive a mock-agent scenario that reports
  text and a tool call before posting, then asks. They assert transcript order
  and reload survival.
- Task 04 was cancelled; kdlbs/kandev#5631 tracks the narration label.

## Risks

- **Agents that report tool calls late or never.** The barrier times out after
  2 seconds and posts unconfirmed. `posted_ordering` measures how often.
- **Concurrent posts in one response.** FIFO claim pairs calls with tool calls
  in report order. Exact pairing is not guaranteed if an agent reorders
  parallel MCP calls.
- **`forwardUpdates` complexity.** The loop is central to delivery. Keep the
  publish request path small and covered by tests in a new file.
- **Upstream uncertainty.** Resolved: no per-block kind exists upstream, so
  Tasks 03 and 04 were cancelled (kdlbs/kandev#5631).
- **Prompt budget.** New guidance must fit the existing budget tests.

## Exclusions

- Recovering prose behind narration blocks, decoding signatures, or reading CLI
  transcript files.
- Cross-session posting, attachments, rich components, edits, or deletes.
- UI for the route or ordering tags.
