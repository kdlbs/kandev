---
id: "03-live-refresh"
title: "Live refresh"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-WORKSPACES-TASK-ENV-MANAGER-003
acceptance_criteria:
  - AC-WORKSPACES-TASK-ENV-MANAGER-003.5
system_design:
  - ../../specs/workspaces/system-design/task-environment-manager.md
---

# Task 03: Live refresh

## Summary

Publish `secret.changed` from the secrets service, route it by scope, and
reload the panel on profile and secret change events. Design:
[Secret change event](../../specs/workspaces/system-design/task-environment-manager.md#secret-change-event),
[Live refresh](../../specs/workspaces/system-design/task-environment-manager.md#live-refresh).

## In scope

- `events.SecretChanged`, an optional publisher on `secrets.Service`, and a
  publish after each successful create, update, move, copy, and delete.
- A WebSocket broadcaster for `secret.changed`: workspace members for a
  Workspace secret, the owner for a user-owned Global secret, dropped for an
  organization secret. Payload `{secret_id, workspace_id}` only.
- `ws.ActionSecretChanged`, backend wiring, and the web action type.
- `useEnvironmentLiveRefresh` with a 300 ms trailing debounce for profile
  events naming the session's profiles and for `secret.changed`.
- E2E: a profile env var added through the API while the panel is open
  appears in the profile group without a refresh, and is marked.

## Out of scope

Env file change events; organization secret events.

## Acceptance

1. Adding an executor or agent profile variable in Settings shows the row and
   its mark in an open panel without a refresh.
2. Changing a Workspace secret's value from Settings marks its binding and
   secret rows in an open panel without a refresh.
3. A user who cannot list a secret receives no `secret.changed` for it.

## Verification

```bash
cd apps/backend && go test ./internal/secrets/ -run 'SecretChanged' -count=1
cd apps/backend && go test ./internal/gateway/websocket/ -run 'SecretChanged' -count=1
cd apps/web && pnpm exec vitest run components/task/environment
cd apps/web && pnpm e2e:run tests/task/task-environment-panel.spec.ts
bash scripts/lint-go-changed <changed-go-files>
make -C apps/backend lint-architecture
```

## Likely files

- `apps/backend/internal/events/` subject constant
- `apps/backend/internal/secrets/service.go`, `delete.go` (+ test)
- `apps/backend/internal/gateway/websocket/secret_notifications.go` (+ test)
- `apps/backend/pkg/websocket/actions.go`, `apps/backend/internal/backendapp/` wiring
- `apps/web/components/task/environment/use-task-environment-sources.ts` or a
  sibling `use-environment-live-refresh.ts`
- `apps/web/e2e/tests/task/task-environment-panel.spec.ts`

## Risks

Secret writes happen on several service paths (legacy, workspace, org);
publish from the shared post-write point so no path is missed. Event fan-out
must not reveal secret existence to users outside its scope.
