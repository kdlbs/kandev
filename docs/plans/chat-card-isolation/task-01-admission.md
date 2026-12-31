---
id: "01-admission"
specification_version: 1
title: "Card chat marker, opt-out setting and admission"
status: pending
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-PLUGINS-CARDISO-001
  - REQ-PLUGINS-CARDISO-003
  - REQ-PLUGINS-CARDISO-004
acceptance_criteria:
  - AC-PLUGINS-CARDISO-001.1
  - AC-PLUGINS-CARDISO-001.3
  - AC-PLUGINS-CARDISO-001.4
  - AC-PLUGINS-CARDISO-003.3
  - AC-PLUGINS-CARDISO-003.4
  - AC-PLUGINS-CARDISO-004.1
system_design:
  - ../../specs/plugins/system-design/chat-home-card-isolation.md
---

# Task 01 · Card chat marker, opt-out setting and admission

## Summary

Card tools are listed and run only in an isolated card chat, or with the person's opt-out. Creation refuses a card chat on a host executor. Security sensitive: the architect writes this.

## In scope

- `home_card_chat` task metadata from a `homeCard` request field; no last-used write; excluded with configuration mode, folders and passthrough.
- `home_card_isolation` user setting through the existing user settings route, preserved by unrelated writes on SQLite and Postgres; absent from `settingscatalog` and every MCP action.
- `AuthorAccess.Authorize` rules from the design; sign-in off returns not isolated until task 02 records a pass.
- Guidance line for an eligible chat that is not a card chat.

## Out of scope

- Reach check, action allow list, previews and web screens.

## Acceptance

- Raw card actions from a host chat, an ordinary Docker chat and an existing pre-upgrade chat are refused; existing cards and approvals are unchanged.
- A `homeCard` request with a Local or Worktree pair is refused and no task exists; retry and resume never change the executor.
- With the opt-out, the earlier authoring tests behave as before.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/plugins/authoring_access.go","apps/backend/internal/plugins/authoring_isolation_test.go","apps/backend/internal/task/handlers/task_handlers.go","apps/backend/internal/task/handlers/quick_chat_executor_profile.go","apps/backend/internal/task/handlers/quick_chat_home_card_test.go","apps/backend/internal/user/models/models.go","apps/backend/internal/user/store/sqlite.go","apps/backend/internal/backendapp/plugin_authoring.go","apps/backend/internal/sysprompt/sysprompt.go"],"scenarios":[{"id":"admission","ac":["AC-PLUGINS-CARDISO-001.1","AC-PLUGINS-CARDISO-001.4","AC-PLUGINS-CARDISO-004.1"],"setup":"host, Docker and card chats with one stored card","action":"call card actions","expected":"only the isolated card chat is accepted","check":"Go TestCardIsolationAdmission","surfaces":[],"risk":"high","cadence":"early","owner":"01-admission"},{"id":"create","ac":["AC-PLUGINS-CARDISO-001.3","AC-PLUGINS-CARDISO-003.4"],"setup":"one Local and one Docker profile","action":"post homeCard with each","expected":"Local refused, Docker accepted, remembered setup unchanged","check":"Go TestQuickChatHomeCard","surfaces":[],"risk":"high","owner":"01-admission","cadence":"early"},{"id":"optout","ac":["AC-PLUGINS-CARDISO-003.3"],"setup":"setting set to host","action":"list and apply a card from a host chat","expected":"works as before; no MCP action exposes the setting","check":"Go TestCardIsolationOptOut","surfaces":[],"owner":"01-admission"}]}
```

## Verification

```bash
cd apps/backend && go test -trimpath -tags fts5 ./internal/plugins -run 'Card' -count=1
cd apps/backend && go test -trimpath -tags fts5 ./internal/task/handlers ./internal/user/... ./internal/settingscatalog -count=1
cd apps/backend && go test -trimpath -tags fts5 ./internal/orchestrator -run 'Prompt|HomeCard' -count=1
```

## Files likely touched

- `apps/backend/internal/plugins/authoring_access.go`
- `apps/backend/internal/plugins/authoring_isolation_test.go`
- `apps/backend/internal/task/handlers/task_handlers.go`
- `apps/backend/internal/task/handlers/quick_chat_executor_profile.go`
- `apps/backend/internal/task/handlers/quick_chat_home_card_test.go`
- `apps/backend/internal/user/models/models.go`
- `apps/backend/internal/user/store/sqlite.go`
- `apps/backend/internal/backendapp/plugin_authoring.go`
- `apps/backend/internal/sysprompt/sysprompt.go`

## Dependencies

None

## Risks

- Task metadata writable through another route would let a chat mark itself; check every metadata write path.
- This order alone removes card tools from ordinary chats; ship it only with tasks 02 to 04.

## Parallelism

sequential

## Inputs

[Design](../../specs/plugins/system-design/chat-home-card-isolation.md).

## Resume

## Results

Pending.
