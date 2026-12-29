---
id: "16-context-routing"
specification_version: 1
title: "Qualify append-mode system instructions before title adoption"
status: done
wave: 12
depends_on: ["14-cost-display"]
plan: "plan.md"
requirements: ["REQ-AGENTS-ACP-SESSION-EVENTS-011"]
acceptance_criteria: ["AC-AGENTS-ACP-SESSION-EVENTS-011.1", "AC-AGENTS-ACP-SESSION-EVENTS-011.2"]
system_design: ["../../specs/agents/system-design/acp-session-events.md"]
---

# Qualify append-mode system instructions before title adoption

## Summary

Capture setup and turn frames with synthetic peers. Run the five-version matrix from the manifest and repeat across a second turn and reattachment.

## In scope

Apply the [independent runtime controls](plan.md#independent-runtime-controls). For an unknown agent version or an operator denial, retain the existing wrapped prompt with one copy of required instructions. Test both global and route-specific disable without a revert. If qualification fails, ship disabled or omit this feature. Verify fallback and proceed without delaying cost work.

Inventory prompt composition, display stripping and transcript reconstruction. Route only trusted invariant context via advertised append on qualified setup routes. Keep changing instructions and untrusted text at turn scope. Compare fresh, load, resume, fallback and restart behavior. Track actual tool adherence and title relevance, including residual dynamic tags.

## Out of scope

Automatic native title adoption, overriding provider instructions or storing private test inputs.

## Acceptance

- The unqualified and disabled paths retain the existing wrapped prompt with one copy of required instructions. If qualification fails, ship disabled or omit this feature. Verify fallback and proceed without delaying cost work.
- One copy of each required instruction, no escalation of user content or visible system text, no loss of tool behavior. Record qualification per route. Unknown or failed cells keep the prompt path and title fallback.

## Scenarios

```json
{"version": 1, "inputs": ["apps/backend/internal/sysprompt/sysprompt.go", "apps/backend/internal/orchestrator/session_launch.go", "apps/backend/internal/orchestrator/task_operations.go", "apps/backend/internal/task/handlers/message_handlers.go", "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_session.go", "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_session_resume.go", "apps/backend/internal/agentctl/server/adapter/transport/acpv2/session.go", "apps/backend/internal/agentctl/server/adapter/transport/acpv2/prompt.go", "apps/backend/internal/agentctl/server/adapter/transport/acpv2/system_prompt_test.go", "apps/web/lib/utils/system-tags.ts", "apps/web/lib/utils/system-tags.test.ts", "docs/plans/acp-schema-upgrade/audit.md"], "scenarios": [{"id": "context-routing", "ac": ["AC-AGENTS-ACP-SESSION-EVENTS-011.1", "AC-AGENTS-ACP-SESSION-EVENTS-011.2"], "owner": "16-context-routing", "setup": "Synthetic prompts with inline context, append context and no injection. Exercise v1 and v2 capability presence, unsupported routes and legacy passthrough. Repeat with an unqualified version and an explicit operational disable.", "action": "Capture setup and turn frames with synthetic peers. Run the five-version matrix from the manifest and repeat across a second turn and reattachment.", "expected": "One copy of each required instruction, no escalation of user content or visible system text, no loss of tool behavior. Record qualification per route. Unknown or failed cells keep the prompt path and title fallback. Disabled paths retain the existing wrapped prompt with one copy of required instructions. If qualification fails, ship disabled or omit this feature. Verify fallback and proceed without delaying cost work.", "check": "(cd apps/backend && go test -race ./internal/sysprompt ./internal/orchestrator ./internal/task/handlers ./internal/agentctl/server/adapter/transport/acp ./internal/agentctl/server/adapter/transport/acpv2 -run \"SystemPrompt|SystemTag|SessionContext|TaskTitle|Resume|LoadSession\")\n(cd apps/web && pnpm exec vitest run lib/utils/system-tags.test.ts)", "surfaces": []}]}
```

## Verification

Run from the Kandev root. Confirm the named regression runs before recording the result.

```bash
(cd apps/backend && go test -race ./internal/sysprompt ./internal/orchestrator ./internal/task/handlers ./internal/agentctl/server/adapter/transport/acp ./internal/agentctl/server/adapter/transport/acpv2 -run "SystemPrompt|SystemTag|SessionContext|TaskTitle|Resume|LoadSession")
(cd apps/web && pnpm exec vitest run lib/utils/system-tags.test.ts)
```

## Files likely touched

- `apps/backend/internal/sysprompt/sysprompt.go`
- `apps/backend/internal/orchestrator/session_launch.go`
- `apps/backend/internal/orchestrator/task_operations.go`
- `apps/backend/internal/task/handlers/message_handlers.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_session.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_session_resume.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/session.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/prompt.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/system_prompt_test.go`
- `apps/web/lib/utils/system-tags.ts`
- `apps/web/lib/utils/system-tags.test.ts`

## Dependencies

Kandev PR, group G. Requires 14-cost-display. A tested disabled or omitted decision completes this assessment. Positive qualification is optional.

## Risks

Do not retry ambiguous setup or duplicate retained prompts. Disable the route per version and restore wrapping on a clean attachment.

## Inputs

See [delivery and rollback](plan.md#delivery-and-rollback) and the [audit](audit.md). Record the exact external SDK revision with verification evidence.

## Results

**Omitted.** The wrapped prompt stays on every route and no setup request carries `systemPrompt`.

One run each of Claude Agent ACP 0.120.1 and Codex ACP 2.18.0 followed an appended instruction on turns 1 and 2, and after resume in a new process without sending it again. A changed instruction sent on resume was not followed.

Reasons to omit:

- The Kandev block mixes stable rules with step and first-turn instructions, so it would need splitting first.
- Tool adherence with the real block and changes between turns are untested.
- The main visible gain is better Codex titles, which the title tool already covers.
