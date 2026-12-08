---
id: "02-workspace-handles"
title: "Manage workspace secret-use handles"
status: completed
wave: 2
depends_on:
  - "01-proxy-discovery"
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002
  - REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003
acceptance_criteria:
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002.2
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002.5
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003.6
system_design:
  - ../../specs/executors/system-design/remote-agent-credentials.md
---

# Task 02. Manage workspace secret-use handles

## Summary

Add a metadata-only handles group to the workspace Secrets page. A current
installation admin with workspace management authority can create or revoke
a handle using the existing HTTP endpoints. Entitled members can read the
metadata.

## In scope

- In `SecretsSettings`, mount the group in the workspace body rendered by
  the live Settings route. Use the workspace route parameter. Reuse the
  Settings shell and keep the ordinary Secrets form's save contributor
  independent. Use a typed handle client and workspace-scoped hook shared
  with the later profile picker.
- Represent metadata separately from the write-only POST payload. Use a
  required trimmed name (1 to 100 UTF-8 bytes), a registered route with its
  selected allowed auth kind, and a masked key input (up to 10,000 UTF-8
  bytes per the service). Submit the original nonblank value as typed. Clear
  the key on submission, dismissal, or context change. Preserve the other
  fields after failure and prompt the user to enter the key again.
- Derive display permissions from authenticated mode, actual role, and
  workspace scopes. Use `workspace.read` and `session.prompt` for the
  list, and a live installation admin plus `secret.manage` for actions.
  Honor API denials and refresh metadata after create or revoke. Fence late
  responses by identity and workspace. Map the existing multi-user-required
  403 separately from ordinary permission denials, and localize empty,
  loading, unavailable and retry states. A failed route catalog disables
  creation while list and revoke continue to use their existing endpoints.
- Reuse desktop Dialog and mobile Drawer patterns. Use
  `MobileActionConfirmation` with a stable owner for revoke, returning
  focus to the row or a logical next action. Describe the effect on future
  proxy requests and require explicit confirmation. Handle duplicate clicks,
  concurrent revoke, errors, and Cancel without changing unrelated secrets.
- Localize new text in `settings.json` and any shared labels in
  `common.json` for all seven locales and generated `pseudo`.

## Out of scope

- Editing or revealing handle values, showing handles in the ordinary secret
  store or pickers, and changes to workspace roles or handle endpoints.

## Acceptance

1. A permitted admin creates through the catalog-backed form. The POST is the
   only consumer of the entered value. The response, reloaded list, and
   confirmation display metadata only. Cancel and failed submission leave
   no retained value, and revoke is persisted only on confirmation.
2. An authorized member sees the read-only list. A viewer or a single-user
   operator gets the applicable explanation and no admin buttons. A workspace
   change or denied read does not expose a previous scope's rows.
3. Desktop and phone users can complete the same actions. Phone forms and
   confirmations fit the viewport, scroll internally when needed, clear safe
   areas and have touch targets at least 44px.

## ASCII UI preview

### UI-01. Workspace Secrets, handle list and create

[Full UI-01 preview and states](plan.md#ui-01-workspace-secrets-handle-list-and-create).
AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002.2 and .002.5.

```text
Desktop, workspace Secrets
LLM proxy secret-use handles                    [Add handle]
Team key          /anthropic       API key          [Revoke]
  Add dialog > Name > Route > Auth kind > Secret > [Create]
  Revoke dialog > Team key > [Cancel] [Revoke]

Phone, 375px
+-------------------------------+
| Secrets                       |
| LLM proxy secret-use handles  |
| [ Add handle                ] |
| Team key                      |
| /anthropic | API key          |
| [ Revoke                    ] |
+-------------------------------+
  Add drawer > stacked fields
  [Cancel] [Create] below scroll body
  Revoke drawer > [Cancel] [Revoke]
```

## Verification

Extend the existing auth fixture pattern with a disposable workspace and
separate logged-in admin, collaborator and viewer. Use the real HTTP routes.
Test list scoping, allowed/default choices, write-only create, member
visibility, and cancelled and confirmed revoke in both projects. Extend one
ordinary workspace Secrets case for the auth-disabled state. Measure drawer
bounds, scroll owner, usable rendered controls and focus after dismiss.
Unit-test late response and permission loss in the scoped state hook.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -count=1 ./internal/secrets -run 'Test(LLMProxyHandleHTTPRoutes|LLMProxyHandleMutationRequiresAdmin|RevokeLLMProxyHandleCrossWorkspace)$')
pnpm --dir apps/web exec vitest run hooks/domains/settings/use-llm-proxy-handles.test.tsx
pnpm --dir apps/web run i18n:check
pnpm --dir apps/web e2e:run --host --shards 1 --project auth tests/auth/llm-proxy-secret-handles.spec.ts
pnpm --dir apps/web e2e:run --host --shards 1 --project mobile-chrome tests/auth/mobile-llm-proxy-secret-handles.spec.ts
pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/settings/secrets-edit.spec.ts
git diff --check
```

## Files likely touched

- `apps/web/components/settings/secrets-settings.tsx` and the new handles
  group and form alongside it.
- `apps/web/lib/api/domains/llm-proxy-api.ts`,
  `apps/web/hooks/domains/settings/use-llm-proxy-handles.ts` and its test.
- `apps/web/src/locales/*/{settings,common}.json` as needed, including
  generated catalogs.
- `apps/web/e2e/tests/auth/{llm-proxy-secret-handles,mobile-llm-proxy-secret-handles}.spec.ts`,
  a shared test helper, and `apps/web/e2e/tests/settings/secrets-edit.spec.ts`.

## Dependencies

[Task 01](task-01-proxy-discovery.md).

## Risks

`useIsAdmin` includes the synthetic admin when auth is off. Gate it by
authenticated mode and scope. On a lost create response, refresh metadata
before offering another submission because POST can already have committed.
Use a workspace/identity guard so either that response or a late list never
repopulates a different context.

## Parallelism

`sequential`

## Inputs

- [Workspace handle flow and permissions](plan.md#manage-workspace-handles).
- `secrets/llm_proxy_handles_{handlers,service,store}.go`,
  `SecretsSettings`, `SecretsShareConfirmation`, and
  `e2e/tests/auth/shared-secrets-helpers.ts`.

## Results

Implemented the workspace Secrets handles group with catalog-backed creation,
write-only value handling, metadata-only member rows, role/scope gating,
localized error states, and responsive Dialog/Drawer surfaces. Hook and group
tests cover stale reads, permission loss, create, revoke, and rendering states.
Focused Vitest, typecheck, lint, and i18n checks pass. The authenticated
desktop and phone specs cover admin create/revoke, collaborator metadata-only
access, viewer explanation, a member-selected handle binding, and repair after
revocation; all six auth-project cases pass.
