---
id: "01-backend-post-message-tool"
title: "Ordered post-message tool and guidance"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-AGENT-POSTED-MESSAGES-001
  - REQ-AGENTS-AGENT-POSTED-MESSAGES-002
acceptance_criteria:
  - AC-AGENTS-AGENT-POSTED-MESSAGES-001.1
  - AC-AGENTS-AGENT-POSTED-MESSAGES-001.2
  - AC-AGENTS-AGENT-POSTED-MESSAGES-001.4
  - AC-AGENTS-AGENT-POSTED-MESSAGES-001.5
  - AC-AGENTS-AGENT-POSTED-MESSAGES-001.6
  - AC-AGENTS-AGENT-POSTED-MESSAGES-001.7
  - AC-AGENTS-AGENT-POSTED-MESSAGES-001.9
  - AC-AGENTS-AGENT-POSTED-MESSAGES-001.10
  - AC-AGENTS-AGENT-POSTED-MESSAGES-001.11
  - AC-AGENTS-AGENT-POSTED-MESSAGES-001.12
  - AC-AGENTS-AGENT-POSTED-MESSAGES-001.13
  - AC-AGENTS-AGENT-POSTED-MESSAGES-002.1
  - AC-AGENTS-AGENT-POSTED-MESSAGES-002.2
  - AC-AGENTS-AGENT-POSTED-MESSAGES-002.3
  - AC-AGENTS-AGENT-POSTED-MESSAGES-002.4
system_design:
  - ../../specs/agents/system-design/agent-posted-messages.md
---

# Task 01: Ordered Post-Message Tool and Guidance

## Summary

Add `post_message_kandev`. agentctl injects each post into the agent output
stream after the matching tool call and replies after the durable commit. The
projection stores it as an agent `message` row with the route and ordering
tags. Update the question tool and system-prompt guidance.

## In scope

- `internal/mcp/profile/profile.go`: add `CapabilityPostMessage`.
- `internal/orchestrator/executor/executor_execute.go`
  (`resolveTaskSessionMCPProfile`): add `CapabilityPostMessage` next to every
  `CapabilityUserQuestion` grant when the session's agent profile snapshot has
  `agent_name = "claude-acp"` (the agent type; `agent_id` is the row UUID).
- `internal/mcp/server`: `PostedMessagePublisher` interface and `ServerOption`.
  Register the tool only when the profile has `CapabilityPostMessage` and a
  publisher is set. Validate blank and
  over-32 KiB content. Return `{message_id}`.
- `cmd/agentctl/main.go`: pass the process manager as the publisher.
- `internal/agentctl/server/process`: in a new file, add
  `PublishPostedMessage`, `SettlePostedMessages`, and a barrier that
  `forwardUpdates` feeds with every committed event. The barrier holds the
  unclaimed `post_message_kandev` and `ask_user_question_kandev` tool calls of
  the current prompt generation. A post claims its call within 2 seconds,
  persists the post event through the durable delivery writer, and publishes
  it; a question claims its own call, then waits for earlier posts and their
  acknowledgement. A stopped stream returns an error.
- `internal/agentctl/types/streams`: posted-message data keys and a constructor
  for the post event (fresh canonical ID, fixed protocol message ID, route and
  ordering data).
- `internal/task/repository/sqlite/agent_delivery_projection.go`: copy the
  route and ordering data into message metadata.
- `internal/mcp/profile/builtin_catalog.go` and `builtin_descriptors.go`: map
  the tool to `PackageCore`.
- `internal/mcp/server/server.go`: when the profile has
  `CapabilityPostMessage`, use the Claude variant of the
  `ask_user_question_kandev` description. Otherwise keep today's text.
- `internal/sysprompt/sysprompt.go`: add `IncludePostMessageTool` and a Claude
  variant of `userQuestionSection` with the `post_message_kandev` entry. Set the
  option from the resolved profile at each prompt-building site
  (`task/handlers/message_handlers.go`, `orchestrator/task_operations.go`).
  Update synced copies checked by `sysprompt_sync_test.go`.

## Out of scope

- Frontend renderer, E2E, and public docs (Task 02).
- Narration kind (Tasks 03 and 04).

## Acceptance

- With adapter events `text A`, `tool_call post_message`, and later `text B`,
  a post is persisted after the tool call and before `text B`, with
  `posted_ordering = "confirmed"` and byte-identical content. Without a tool
  call, it posts after 2 seconds with `"unconfirmed"`.
- A journal commit failure returns a tool error and persists no post. Blank and
  oversized content publish nothing.
- A `claude-acp` session with the question capability lists the tool and gets
  the Claude guidance. A `codex-acp` session with the same task state, and any
  profile without the question capability, has neither the tool nor any
  `post_message_kandev` reference in descriptions or prompt.
- The Claude guidance passes the sync and budget tests and does not contain
  "outside this call, before it".

## Verification

```bash
# From the repository root:
(cd apps/backend && go test -trimpath -tags fts5 ./internal/agentctl/server/process/... -run 'PostedMessage|SettlePostedMessages|WaitForDeliveryAck|IsPostMessage' -race -count=1)
(cd apps/backend && go test -trimpath -tags fts5 ./internal/mcp/server/... -run 'PostMessage|AskUserQuestion|BuiltinPackages|Sysprompt|ToolArgument' -count=1)
(cd apps/backend && go test -trimpath -tags fts5 ./internal/task/repository/sqlite/... -run 'PostedMessage|UnconfirmedPost|CanonicalAgentDelivery' -count=1)
(cd apps/backend && go test -trimpath -tags fts5 ./internal/mcp/profile/... ./internal/sysprompt/... ./internal/agentctl/types/streams/... -count=1)
(cd apps/backend && go test -trimpath -tags fts5 ./internal/orchestrator/executor/... -run 'MCPProfile|PostMessage' -count=1)
(cd apps/backend && go test -trimpath -tags fts5 ./internal/orchestrator/... ./internal/task/handlers/... -run 'KandevContext|Sysprompt|PostMessage|SessionKeyed' -count=1)
bash scripts/lint-go-changed $(git diff --name-only origin/main...HEAD -- '*.go')
python3 scripts/lint-spec-files.py --all
```

## Files likely touched

- `apps/backend/internal/mcp/server/post_message.go` (new) and test
- `apps/backend/internal/mcp/server/server.go`
- `apps/backend/cmd/agentctl/main.go`
- `apps/backend/internal/agentctl/server/process/posted_message.go` (new) and test
- `apps/backend/internal/agentctl/server/process/manager.go` (`forwardUpdates` feeds the barrier)
- `apps/backend/internal/agentctl/types/streams/posted_message.go` (new)
- `apps/backend/internal/task/repository/sqlite/agent_delivery_projection.go` and test
- `apps/backend/internal/mcp/profile/builtin_catalog.go`, `builtin_descriptors.go`
- `apps/backend/internal/sysprompt/sysprompt.go` and its tests
- `apps/backend/internal/mcp/profile/profile.go`
- `apps/backend/internal/orchestrator/executor/executor_execute.go` and test
- `apps/backend/internal/orchestrator/task_operations.go`
- `apps/backend/internal/task/handlers/message_handlers.go`
- Existing tests that snapshot tool lists or descriptions

## Dependencies

- None.

## Risks

- `forwardUpdates` handles storage failure and drain. The new select case must
  not change those paths. Cover it with `-race` tests.
- Tool-call stem detection must match server-qualified names (for example
  `mcp__kandev__post_message_kandev`). Reuse existing normalization.
- `manager.go` and `server.go` are large; put new logic in new files.

## Parallelism

`sequential`

## Results

- `CapabilityPostMessage` is granted in `resolveSessionMCPProfile`, the wrapper
  every launch and prompt profile goes through, only for `claude-acp` sessions
  with the question capability. The gate reads `agent_name`; `agent_id` is the
  agent row UUID.
- `process.Manager.PublishPostedMessage` claims the matching committed tool call
  (2 s wait, bounded FIFO, terminal updates discard unclaimed calls), validates
  content, persists through the ordered delivery writer, and publishes. This
  reuses the OpenCode plugin observation path instead of a new channel in
  `forwardUpdates`; `forwardUpdates` only feeds the barrier.
- The projection copies `posted_via` and `posted_ordering` into message
  metadata. The MCP tool, Claude question-tool copy, and
  `IncludePostMessageTool` prompt option follow the capability. Prompt sites
  resolve it on demand; message handlers reach it through the backendapp
  wrapper.
- Verification: targeted tests for executor gating, streams helpers,
  projection (SQLite; PostgreSQL skipped without DSN), manager barrier under
  `-race`, MCP registration and handler, sysprompt, orchestrator resolver,
  handler resolver, and wrapper forwarding. Full suites of touched packages
  pass except one load-dependent flake
  (`TestStartTaskWithEnv_OfficeCreateThenReusePublishesOneCreatedEvent`), which
  passed 20/20 in isolation. `scripts/lint-go-changed`: 0 issues.
- Follow-up from a live Claude run: Claude sent `post_message_kandev` and
  `ask_user_question_kandev` in one tool-call batch, so both MCP calls ran at
  once and the question was created 16 ms after the post. The question handler
  now calls `SettlePostedMessages`. It waits, for up to 2 seconds, until no
  observed post call is still uncommitted (`AC-AGENTS-AGENT-POSTED-MESSAGES-001.13`).
  The guidance now tells the agent to wait for the post result before asking.
- Sibling review (13 findings), addressed:
  - The question waits for the backend's post-projection acknowledgement of
    the latest post, polled on the post's own delivery stream.
  - Launches reconcile `CapabilityPostMessage` with the session's current
    agent, including profiles prepared before an agent switch.
  - The tool is registered only on runtimes with a durable delivery journal.
  - Pairing is scoped to the current prompt generation and retired at turn
    end. A late call after a timeout is not claimable, and duplicate or
    terminal starts are skipped. Tool names match exactly, reusing
    `types.ParseQualifiedMCPToolName` and the shared `terminalToolStatus`.
  - The projection treats a post as a segment boundary.
  - Office prompts list the tool when the launch offers it.
  - Prompt guidance follows the prepared or retained launch binding
    (`PromptOffersPostMessage`).
  - The Claude question section is no longer than the default, keeping the
    ordinary prompt within its budget.
  - The input schema rejects unknown arguments.
  - The design states that cancellation after writer admission cannot revoke
    the commit.
  - The mock scenario is documented in `SCENARIOS.md`.
- Test-phase follow-up: in a live Claude run, the first post failed because
  Claude had not loaded the tool schema and guessed the argument `message`.
  Claude Code returned the schema and the retry succeeded. The Claude prompt
  entry now reads `post_message_kandev(content)`; the section stays at the
  default section's length. Pairing tests also cover a rejected post followed
  by a valid one.
- The Office template keeps its `ask_user_question_kandev` entry, which the
  onboarding contract test reads as the CEO capability catalog. Only the
  `post_message_kandev` line is injected ahead of it, and only when offered.
- Merging `main` after #5609 (compact tool discovery): the default question
  description and both context argument descriptions now match `main`. Only
  the description's placement sentence differs for sessions that offer
  `post_message_kandev`.
- PR review (Greptile): settling a question now first claims the question's own
  reported tool call, so a question cannot overtake a batched post whose
  notification is still queued. The latest committed position no longer moves
  back when concurrent publishers finish out of order. The mock posted-context
  scenario reports the question's tool call the way Claude does.
- PR review (cubic, CodeRabbit): prompts for a session with a running
  execution now omit the guidance when that execution's delivery capability
  is legacy or not durable. Remaining, recorded in AC 002.4: on such a
  runtime the first launch prompt, built before the execution exists, can
  still name the tool, and the agent falls back to the question's `context`.
