---
id: "04-composer"
specification_version: 1
title: "Home card toggle, states, opt-out and journeys"
status: pending
wave: 3
depends_on: ["01-admission", "02-reach-check", "03-restrictions"]
finishes_after: []
plan: plan.md
requirements:
  - REQ-PLUGINS-CARDISO-003
  - REQ-PLUGINS-CARDISO-004
acceptance_criteria:
  - AC-PLUGINS-CARDISO-003.1
  - AC-PLUGINS-CARDISO-003.2
  - AC-PLUGINS-CARDISO-003.3
  - AC-PLUGINS-CARDISO-003.5
  - AC-PLUGINS-CARDISO-004.2
system_design:
  - ../../specs/plugins/system-design/chat-home-card-isolation.md
---

# Task 04 · Home card toggle, states, opt-out and journeys

## Summary

A person starts a card chat with one control, understands a blocked state and can opt out knowingly.

## In scope

- Home card switch row, Docker-only environment choices, setup line, blocked states, confirmation and Settings switch, in new files where possible.
- `homeCard` on the request; preview controls show the refusal reason.
- All locales; short public docs note.

## Out of scope

- New settings page or environment picker.

## Acceptance

- States match the plan on 1440 and 390 wide, light and dark, with the toolbar still one row at 320 wide.
- A real Docker run sends an Allow request from inside a card chat container and it fails, with sign-in on and off.

## ASCII UI preview

See [UI-01 to UI-03](plan.md#ascii-ui-preview) (AC-PLUGINS-CARDISO-003.1, .2, .3, .5).

## Scenarios

```json
{"version":1,"inputs":["apps/web/components/quick-chat/quick-chat-home-card-toggle.tsx","apps/web/components/quick-chat/quick-chat-home-card-toggle.test.tsx","apps/web/components/quick-chat/use-quick-chat-environment.ts","apps/web/components/quick-chat/quick-chat-setup-fields.tsx","apps/web/components/settings/home-card-isolation-setting.tsx","apps/web/e2e/tests/plugins/card-isolation.spec.ts","docs/public/plugins-authoring.md","apps/backend/internal/plugins/authoring_access.go","apps/backend/internal/plugins/authoring_isolation_test.go","apps/backend/internal/task/handlers/task_handlers.go","apps/backend/internal/task/handlers/quick_chat_executor_profile.go","apps/backend/internal/task/handlers/quick_chat_home_card_test.go","apps/backend/internal/user/models/models.go","apps/backend/internal/user/store/sqlite.go","apps/backend/internal/backendapp/plugin_authoring.go","apps/backend/internal/sysprompt/sysprompt.go","apps/backend/internal/agentctl/server/api/reach.go","apps/backend/internal/agentctl/server/api/reach_test.go","apps/backend/internal/agent/runtime/agentctl/reach.go","apps/backend/internal/agent/runtime/lifecycle/card_chat_reach.go","apps/backend/internal/agent/runtime/lifecycle/card_chat_reach_test.go","apps/backend/internal/agent/runtime/lifecycle/docker_launch.go","apps/backend/internal/agent/runtime/lifecycle/default_scripts.go","apps/backend/internal/mcp/handlers/card_chat_authorization.go","apps/backend/internal/mcp/handlers/card_chat_authorization_test.go","apps/backend/internal/mcp/profile/profile.go","apps/backend/internal/orchestrator/executor/executor_execute.go","apps/backend/internal/gateway/websocket/port_proxy.go","apps/backend/internal/gateway/websocket/vscode_proxy.go","apps/backend/internal/gateway/websocket/port_tunnel.go","apps/backend/internal/agent/handlers/port_handlers.go","apps/backend/internal/agent/runtime/lifecycle/card_chat_mounts_test.go"],"scenarios":[{"id":"journey","ac":["AC-PLUGINS-CARDISO-003.1","AC-PLUGINS-CARDISO-003.2","AC-PLUGINS-CARDISO-003.3","AC-PLUGINS-CARDISO-003.5"],"setup":"Docker fixture and a fixture without Docker","action":"start a card chat, hit a blocked state, opt out, turn isolation back on","expected":"states and focus as drawn","check":"managed Playwright","surfaces":["desktop","phone"],"owner":"04-composer"},{"id":"real-docker","ac":["AC-PLUGINS-CARDISO-003.1","AC-PLUGINS-CARDISO-004.2"],"setup":"throwaway instance, real Docker","action":"curl Allow from inside the card chat container","expected":"refused or unreachable","check":"manual trial recorded in Results","surfaces":[],"risk":"standard","cadence":"integrated","owner":"04-composer"}]}
```

## Verification

```bash
cd apps && pnpm --filter @kandev/web test -- quick-chat
cd apps && pnpm --filter @kandev/web run typecheck && pnpm --filter @kandev/web run i18n:check
flock /tmp/epic-6215-heavy.lock sh -c 'cd apps/web && pnpm exec playwright test e2e/tests/plugins/card-isolation'
```

## Files likely touched

- `apps/web/components/quick-chat/quick-chat-home-card-toggle.tsx`
- `apps/web/components/quick-chat/quick-chat-home-card-toggle.test.tsx`
- `apps/web/components/quick-chat/use-quick-chat-environment.ts`
- `apps/web/components/quick-chat/quick-chat-setup-fields.tsx`
- `apps/web/components/settings/home-card-isolation-setting.tsx`
- `apps/web/e2e/tests/plugins/card-isolation.spec.ts`
- `docs/public/plugins-authoring.md`

## Dependencies

01-admission, 02-reach-check, 03-restrictions

## Risks

- The extra row takes height from the message field on a phone with the keyboard open; check it.

## Parallelism

sequential

## Inputs

[Design](../../specs/plugins/system-design/chat-home-card-isolation.md).

## Resume

## Results

Pending.
