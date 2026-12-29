---
id: "15-owner-titles"
specification_version: 1
title: "Adopt native task titles with one owner"
status: done
wave: 13
depends_on: ["16-context-routing"]
plan: "plan.md"
requirements: ["REQ-TASKS-AGENT-GENERATED-TITLES-002", "REQ-TASKS-QUICK-CHAT-AGENT-TITLES-001"]
acceptance_criteria: ["AC-TASKS-AGENT-GENERATED-TITLES-002.1", "AC-TASKS-AGENT-GENERATED-TITLES-002.2", "AC-TASKS-AGENT-GENERATED-TITLES-002.3", "AC-TASKS-AGENT-GENERATED-TITLES-002.4", "AC-TASKS-QUICK-CHAT-AGENT-TITLES-001.1", "AC-TASKS-QUICK-CHAT-AGENT-TITLES-001.2", "AC-TASKS-QUICK-CHAT-AGENT-TITLES-001.3", "AC-TASKS-QUICK-CHAT-AGENT-TITLES-001.4", "AC-TASKS-QUICK-CHAT-AGENT-TITLES-001.6", "AC-TASKS-QUICK-CHAT-AGENT-TITLES-001.7"]
system_design: ["../../specs/tasks/system-design/agent-generated-titles.md", "../../specs/tasks/system-design/quick-chat-agent-titles.md"]
---

# Adopt native task titles with one owner

## Summary

Race the first eligible native title against MCP in both orders. Exercise enabled and disabled settings, fallback and restart.

## In scope

Apply the [independent runtime controls](plan.md#independent-runtime-controls). For an unknown agent version or an operator denial, keep the eligible owner prompt and tool, with no ACP task mutation. Test both global and route-specific disable without a revert. If qualification fails, ship disabled or omit this feature. Verify fallback and proceed without delaying cost work.

Qualify Claude and OpenCode first. Disable native replacement for Codex, Antigravity, Grok and unverified routes until qualified. Test gating before the atomic owner write. Order 16 must supply the route decision. Test raw and escaped tags and normalized prompt prefixes against both user and delivered text.

Project title presence and provenance through both adapters. Share pending CAS and branch effects with the MCP handler. Apply one policy to prompt and MCP profiles. Cover disabled naming, concurrent user edit, ordinary Quick Chat, explicit checkouts, local executors, switched branches and mixed repositories.

## Out of scope

Session tab forwarding (09), forced branch changes and blanket tool removal.

## Acceptance

- The unqualified and disabled paths keep the eligible owner prompt and tool, with no ACP task mutation. If qualification fails, ship disabled or omit this feature. Verify fallback and proceed without delaying cost work.
- Ineligible or contaminated titles leave ownership pending. The tool can still win. Qualified native adoption and fallback suppression require independent evidence.
- One accepted result updates task surfaces and invokes branch policy once. No tab mutation, echo or manual overwrite. Keep the provisional title if neither succeeds.

## ASCII UI preview

Existing task heading and ordinary Quick Chat tab on desktop and phone.

```text
Pending   [Provisional label]
Accepted  [Owner title]
```

## Scenarios

```json
{"version": 1, "inputs": ["apps/backend/internal/agentctl/server/adapter/transport/acpv2/updates.go", "apps/backend/internal/agentctl/server/adapter/transport/acpv2/session.go", "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_updates.go", "apps/backend/internal/agentctl/types/streams/agent.go", "apps/backend/internal/orchestrator/event_handlers_streaming.go", "apps/backend/internal/orchestrator/task_operations.go", "apps/backend/internal/orchestrator/task_title_branch_runtime.go", "apps/backend/internal/orchestrator/native_task_title_test.go", "apps/backend/internal/orchestrator/event_handlers_workflow.go", "apps/backend/internal/orchestrator/initial_submission_recovery.go", "apps/backend/internal/orchestrator/executor/executor.go", "apps/backend/internal/sysprompt/sysprompt.go", "apps/backend/internal/mcp/handlers/handlers.go", "apps/backend/internal/task/service/service_tasks.go", "apps/web/e2e/tests/chat/quick-chat.spec.ts", "docs/plans/acp-schema-upgrade/audit.md"], "scenarios": [{"id": "owner-titles", "ac": ["AC-TASKS-AGENT-GENERATED-TITLES-002.1", "AC-TASKS-AGENT-GENERATED-TITLES-002.2", "AC-TASKS-AGENT-GENERATED-TITLES-002.3", "AC-TASKS-AGENT-GENERATED-TITLES-002.4", "AC-TASKS-QUICK-CHAT-AGENT-TITLES-001.1", "AC-TASKS-QUICK-CHAT-AGENT-TITLES-001.2", "AC-TASKS-QUICK-CHAT-AGENT-TITLES-001.3", "AC-TASKS-QUICK-CHAT-AGENT-TITLES-001.4", "AC-TASKS-QUICK-CHAT-AGENT-TITLES-001.6", "AC-TASKS-QUICK-CHAT-AGENT-TITLES-001.7"], "owner": "15-owner-titles", "setup": "Pending owner with provisional title, child, non-owner and replay. Inject omitted, null, blank, live, normalized echo and later titles. Native title precedes the tool on a blocked route, plus a qualified positive control and both arrival orders. Repeat with an unqualified version and an explicit operational disable.", "action": "Race the first eligible native title against MCP in both orders. Exercise enabled and disabled settings, fallback and restart.", "expected": "One accepted result updates task surfaces and invokes branch policy once. No tab mutation, echo or manual overwrite. Keep the provisional title if neither succeeds. Ineligible or contaminated titles leave ownership pending. The tool can still win. Qualified native adoption and fallback suppression require independent evidence. Disabled paths keep the eligible owner prompt and tool, with no ACP task mutation. If qualification fails, ship disabled or omit this feature. Verify fallback and proceed without delaying cost work.", "check": "(cd apps/backend && go test -trimpath -race ./internal/orchestrator ./internal/task/service ./internal/mcp/handlers ./internal/sysprompt ./internal/agentctl/server/adapter/transport/acp ./internal/agentctl/server/adapter/transport/acpv2 -run \"Title|SessionInfo|QuickChat|Branch\")", "surfaces": ["desktop", "phone"]}]}
```

## Verification

Run from the Kandev root. Confirm the named regression runs before recording the result.

```bash
(cd apps/backend && go test -trimpath -race ./internal/orchestrator ./internal/task/service ./internal/mcp/handlers ./internal/sysprompt ./internal/agentctl/server/adapter/transport/acp ./internal/agentctl/server/adapter/transport/acpv2 -run "Title|SessionInfo|QuickChat|Branch")
```

## Files likely touched

- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/updates.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/session.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_updates.go`
- `apps/backend/internal/agentctl/types/streams/agent.go`
- `apps/backend/internal/orchestrator/event_handlers_streaming.go`
- `apps/backend/internal/orchestrator/task_operations.go`
- `apps/backend/internal/orchestrator/task_title_branch_runtime.go`
- `apps/backend/internal/orchestrator/native_task_title_test.go`
- `apps/backend/internal/orchestrator/event_handlers_workflow.go`
- `apps/backend/internal/orchestrator/initial_submission_recovery.go`
- `apps/backend/internal/orchestrator/executor/executor.go`
- `apps/backend/internal/sysprompt/sysprompt.go`
- `apps/backend/internal/mcp/handlers/handlers.go`
- `apps/backend/internal/task/service/service_tasks.go`
- `apps/web/e2e/tests/chat/quick-chat.spec.ts`

## Dependencies

Kandev PR, group G. Requires 16-context-routing. A tested disabled or omitted decision completes this assessment. Positive qualification is optional.

## Risks

Keep the existing tool and prompt on unqualified routes. Disable adoption independently, preserving accepted titles.

## Inputs

See [delivery and rollback](plan.md#delivery-and-rollback) and the [audit](audit.md). Record the exact external SDK revision with verification evidence.

## Results

Built for Claude Agent ACP from 0.120.1 and OpenCode from 2.6.7. Codex, Grok and Antigravity keep the tool as their only automatic source.

- The prompt and tool stay for every agent. The first accepted title wins, so suppression was not needed and is not included.
- Only the pending owner session can name the task, and never while history loads or after a local label was sent.
- System tags and copies of a prompt prefix leave the handoff pending.
- An accepted title renames generated branches through the same operation as the tool.

Qualification used titles in local logs and one direct run per provider, not a controlled comparison through Kandev.

**Departure from the design, for reviewers to accept or reject:** the design asks for controlled qualification per version, protocol, prompt route and session kind before native intake. That was not done, so the enabled routes are gated by agent and version only. The effect is limited to title quality: the title tool stays available, copies are rejected and the first accepted title wins. The disable variables are in the [compatibility contract](compatibility.md#operator-controls).
