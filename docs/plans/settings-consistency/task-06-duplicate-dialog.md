---
id: "06-duplicate-dialog"
specification_version: 1
title: "Duplicate dialog for agent profiles"
status: pending
wave: 4
depends_on:
  - "02-duplicate-api"
  - "05-profile-page"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-PROFILE-DUPLICATE-001
  - REQ-AGENTS-PROFILE-DUPLICATE-002
acceptance_criteria:
  - AC-AGENTS-PROFILE-DUPLICATE-001.1
  - AC-AGENTS-PROFILE-DUPLICATE-001.2
  - AC-AGENTS-PROFILE-DUPLICATE-002.1
  - AC-AGENTS-PROFILE-DUPLICATE-002.2
  - AC-AGENTS-PROFILE-DUPLICATE-002.3
  - AC-AGENTS-PROFILE-DUPLICATE-002.4
  - AC-AGENTS-PROFILE-DUPLICATE-002.5
  - AC-AGENTS-PROFILE-DUPLICATE-002.6
  - AC-AGENTS-PROFILE-DUPLICATE-002.7
  - AC-AGENTS-PROFILE-DUPLICATE-002.8
  - AC-AGENTS-PROFILE-DUPLICATE-002.10
system_design:
  - ../../specs/agents/system-design/profile-duplicate.md
---

# Task 06: Duplicate dialog for agent profiles

## Summary

Both Duplicate actions open one dialog for name, model, and mode. The copy receives unsaved page changes and the source stays as saved.

## In scope

- `ProfileDuplicateDialog` and both entry points.
- The client request, store merge, and navigation.
- Removal of `saveAll()` before duplication.
- Duplicate text in the public profile guide.

## Out of scope

- Executor, workflow, and workspace duplication.

## Acceptance

- Duplicating with unsaved changes never changes the saved source.
- Cancel and failure leave the page draft intact.

## UI mocks

`final-dup-a` and `phone-dup` (approved dialog option). Required: Name selected, Start model, Start mode, one line about copied values, then Cancel and Create copy.
The views are described in the [plan](plan.md#ui-mocks).

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/agent/settings/controller/profile_crud.go","apps/backend/internal/agent/settings/handlers/profile_handlers.go","apps/web/app/actions/agents.ts","apps/web/components/settings/agent-profile-duplicate-action.test.tsx","apps/web/components/settings/agent-profile-duplicate-action.ts","apps/web/components/settings/agent-profile-page.tsx","apps/web/components/settings/profile-duplicate-dialog.test.tsx","apps/web/components/settings/profile-duplicate-dialog.tsx","apps/web/components/settings/settings-dialog.tsx","apps/web/components/settings/settings-error.tsx","apps/web/components/settings/settings-floating-save.tsx","apps/web/components/settings/settings-save-provider.tsx","apps/web/e2e/tests/settings/agent-profile-duplicate.spec.ts","apps/web/e2e/tests/settings/mobile-agent-profile-duplicate.spec.ts","apps/web/hooks/domains/settings/use-profile-duplicate.ts","apps/web/src/locales/en/agents.json","apps/web/src/locales/fr/agents.json","apps/web/src/locales/ja/agents.json","apps/web/src/locales/ko/agents.json","apps/web/src/locales/pseudo/agents.json","apps/web/src/locales/pt-pt/agents.json","apps/web/src/locales/zh-cn/agents.json","apps/web/src/locales/zh-hk/agents.json","apps/web/src/locales/zh-tw/agents.json","docs/public/agents-and-profiles.md"],"scenarios":[{"id":"duplicate-list","ac":["AC-AGENTS-PROFILE-DUPLICATE-001.1","AC-AGENTS-PROFILE-DUPLICATE-002.1","AC-AGENTS-PROFILE-DUPLICATE-002.2","AC-AGENTS-PROFILE-DUPLICATE-002.3","AC-AGENTS-PROFILE-DUPLICATE-002.4","AC-AGENTS-PROFILE-DUPLICATE-002.6"],"setup":"Seeded profile","action":"Duplicate from the list, change name and model, and confirm twice quickly; reload","expected":"One copy with the chosen values; the list stays open","check":"agent-profile-duplicate.spec.ts","surfaces":["desktop"],"owner":"06-duplicate-dialog"},{"id":"duplicate-unsaved","ac":["AC-AGENTS-PROFILE-DUPLICATE-001.2","AC-AGENTS-PROFILE-DUPLICATE-002.5","AC-AGENTS-PROFILE-DUPLICATE-002.6","AC-AGENTS-PROFILE-DUPLICATE-002.7"],"setup":"Profile page with unsaved flag and MCP changes","action":"Cancel once, then create the copy; read both profiles from the API","expected":"Cancel keeps the draft; the copy has the changes; the source equals its saved state; no leave warning","check":"agent-profile-duplicate.spec.ts with API readback","surfaces":["desktop"],"owner":"06-duplicate-dialog"},{"id":"duplicate-failure","ac":["AC-AGENTS-PROFILE-DUPLICATE-002.8","AC-AGENTS-PROFILE-DUPLICATE-002.10"],"setup":"Empty name, then an intercepted 500, on desktop and Pixel 5","action":"Submit, correct, and retry","expected":"Errors at the field and above the footer; values remain; one copy after the retry","check":"agent-profile-duplicate.spec.ts and mobile-agent-profile-duplicate.spec.ts","surfaces":["desktop","phone"],"owner":"06-duplicate-dialog"}]}
```

## Verification

- `duplicate-list`: Duplicate from the list, change name and model, and confirm twice quickly; reload. Expected: One copy with the chosen values; the list stays open. Check: agent-profile-duplicate.spec.ts.
- `duplicate-unsaved`: Cancel once, then create the copy; read both profiles from the API. Expected: Cancel keeps the draft; the copy has the changes; the source equals its saved state; no leave warning. Check: agent-profile-duplicate.spec.ts with API readback.
- `duplicate-failure`: Submit, correct, and retry. Expected: Errors at the field and above the footer; values remain; one copy after the retry. Check: agent-profile-duplicate.spec.ts and mobile-agent-profile-duplicate.spec.ts.

```bash
(cd apps/web && pnpm exec vitest run components/settings/profile-duplicate-dialog.test.tsx components/settings/agent-profile-duplicate-action.test.tsx)
(cd apps/web && pnpm e2e:run e2e/tests/settings/agent-profile-duplicate.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome e2e/tests/settings/mobile-agent-profile-duplicate.spec.ts)
(cd apps/web && pnpm run i18n:check && pnpm run i18n:parity)
```

## Files likely touched

The scenario inputs above.

## Dependencies

- [Task 02](task-02-duplicate-api.md)
- [Task 05](task-05-profile-page.md)

## Risks

- The created event can arrive before the response. Keep the existing newest-wins merge.

## Parallelism

`sequential`

## Inputs

- `agent-profile-duplicate-action.ts`: `useProfileDuplicateAction`.
- `use-profile-duplicate.ts`: `applyProfileDuplicated`, `useProfileDuplicate`.

## Results

Pending.
