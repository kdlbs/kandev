---
id: external-management-03
title: Sessions and questions
status: done
wave: 3
depends_on:
  - external-management-02
plan: plan.md
requirements:
  - REQ-INTEGRATIONS-EXTERNAL-MANAGEMENT-001
  - REQ-INTEGRATIONS-EXTERNAL-MANAGEMENT-003
acceptance_criteria:
  - AC-INTEGRATIONS-EXTERNAL-MANAGEMENT-001.3
  - AC-INTEGRATIONS-EXTERNAL-MANAGEMENT-001.6
  - AC-INTEGRATIONS-EXTERNAL-MANAGEMENT-003.1
  - AC-INTEGRATIONS-EXTERNAL-MANAGEMENT-003.2
  - AC-INTEGRATIONS-EXTERNAL-MANAGEMENT-003.3
system_design:
  - ../../specs/integrations/system-design/external-management.md
---

# Sessions and questions

## Summary

Allow a session manager to discover and control sessions and resolve
ordinary agent clarifications through the external API.

## In scope

- Add typed session list, launch, resume, follow-up, message receipt, and
  stop operations. Share the external message admission, use the native
  session identity and authorization, and preserve Office run ownership.
- Expose pending questions with workspace, task, and session identifiers
  and cursor paging. Share the existing selection and answer validation
  and use the same bundle resolver to admit a response.
- Update OpenAPI, response projections, and attribution. Keep question
  prompts and response content out of logs.

## Out of scope

- Provider-native human approval or autopilot parent-question protocols.
- A new delivery queue or replay store.

## Acceptance

1. An authorized client can list, launch or resume, message, and stop an
   eligible session. A lost-response follow-up returns its existing
   receipt. An older session identity cannot act on a successor.
2. The pending-question list is filtered before paging. A qualified
   response uses the owning task and session, live workspace scope, and
   current grant.
3. A browser and external client racing to answer get one delivery. The
   other caller sees the recorded answer or rejection, and superseded
   bundles with no winner return the stale outcome.

## Verification

Use the production API fixture with a durable question, a recording
dispatch boundary, and two reachable workspaces plus an inaccessible
one. Cover native Office and Kanban admission where their start behavior
differs. Check expected message receipts separately from provider
execution results.

| Lifecycle case | Evidence |
| --- | --- |
| Duplicate and stale follow-up | `TestExternalManagementSessions` checks one admission, changed-content conflict, and an observed session incarnation that was replaced. |
| Simultaneous answer and deferred resume | `TestExternalManagementQuestions` verifies one claim and one resume across HTTP and the existing answer path, including the detached-waiter case. |
| Scope change | Issue a session grant with one workspace that permits prompts, verify it can answer, and downgrade that workspace to viewer. Assert read-only discovery, `can_manage: false` in the account list, and a denied response with the pending bundle intact. Also check 404 after membership removal. |
| Restart | Existing follow-up and clarification recovery tests cover the persisted queue entries and outcomes. The HTTP fixture uses them through the owner service. |

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/backendapp -run '^(TestExternalManagementSessions.*|TestExternalManagementQuestions.*|TestExternalAgentAPIMatchesOpenAPI)$' -count=1)
(cd apps/backend && go test -trimpath -tags fts5 ./internal/clarification ./internal/mcp/handlers ./internal/orchestrator -run 'Test.*(ExternalUserFollowUp|ExternalTaskMessage|ResolveBundle|PendingQuestion|AnswerQuestion)' -count=1)
make -C apps/backend check-external-openapi
```

## Files likely touched

- `apps/backend/internal/clarification/{resolver.go,handlers.go}` and
  the reusable pending bundle query behind `internal/mcp/handlers/question_handlers.go`.
- `apps/backend/internal/mcp/handlers/external_task_message.go` and
  `apps/backend/internal/orchestrator/external_user_follow_up.go`
- `apps/backend/internal/backendapp/external_management_sessions_test.go`
  and the external HTTP composition.
- `apps/backend/internal/externalagent/apiv1/`

## Dependencies and risks

Requires grant issuance and follows task management to keep schema changes
serial. Filter question pages before revealing counts or responses. A
transport-only authorization precheck cannot replace the ownership check
at bundle resolution or message admission.

## Inputs

- [Session and question design](../../specs/integrations/system-design/external-management.md#sessions-and-questions)
- [External task conversation](../../specs/integrations/system-design/external-mcp-task-conversation.md)
- [External question resolution](../../specs/integrations/requirements/external-question-answering.md)

## Results

Focused backendapp route tests passed for session start, resume, stop,
follow-up receipt retries, stale incarnation checks, and question discovery
and responses. The clarification resolver, MCP question, and native launch,
stop, and follow-up tests passed.
The OpenAPI route and generation checks passed at the schema handoff.
