---
id: "03-plugin-settings-ui-and-e2e"
title: "Plugin transport settings UI, locales, and desktop/phone E2E"
status: done
wave: 3
depends_on:
  - "01-origin-policy-and-inspection"
  - "02-git-credentials-and-executors"
plan: "plan.md"
requirements:
  - REQ-PLUGINS-REPOSITORY-TASK-CREATION-002
acceptance_criteria:
  - AC-PLUGINS-REPOSITORY-TASK-CREATION-002.2
  - AC-PLUGINS-REPOSITORY-TASK-CREATION-002.3
  - AC-PLUGINS-REPOSITORY-TASK-CREATION-002.4
  - AC-PLUGINS-REPOSITORY-TASK-CREATION-002.6
system_design:
  - ../../specs/plugins/system-design/repository-provider-task-creation.md
---

# Task 03: Plugin transport settings UI, locales, and desktop/phone E2E

## Summary

Expose the admin-only `Allow insecure HTTP` toggle and explicit cleartext
credential warning on `Settings > Plugins > <plugin>` for plugins declaring
`repository_providers`, map the `repository_selection_insecure_http` error code
through i18next across all rendered web surfaces, extend `cmd/plugin-fixture`
with a deterministic `http://` repository fixture descriptor, and prove the
desktop and phone settings + HTTP repository registration flows with Playwright
E2E tests.

## In scope

- Add `allow_insecure_http?: boolean` to `PluginRecord` (`apps/web/lib/types/plugins.ts`) and `setPluginAllowInsecureHTTP(id: string, allowInsecureHTTP: boolean)` (`PUT /api/plugins/:id/insecure-http`) in `apps/web/lib/api/domains/plugins-api.ts`.
- Create `apps/web/components/settings/plugins/plugin-repository-transport.tsx` using `SettingsGroup`, `SettingsRow` (`touchTarget="switch"`, `className="flex-row items-center gap-4"`, `controlWrapperClassName="max-md:w-auto"`), `Switch` (`data-testid="plugin-allow-insecure-http"`), an explicit cleartext-credential warning banner recommending a TLS reverse proxy, and an inline `role="alert"` error message on failed saves; render it inside `PluginDetail` only when `canManage && !!plugin.repository_providers?.length`.
- Map `error_code: "repository_selection_insecure_http"` to localized i18next key `task:repositorySelectionInsecureHTTP` across all rendered web surfaces where plugin repository selection can fail:
  - Task creation dialog (`apps/web/components/task-create-dialog-submit.tsx`, `REPOSITORY_SELECTION_ERROR_KEYS`),
  - Workspace remote repository registration dialog (`apps/web/app/settings/workspace/workspace-add-remote-repository-dialog.tsx`),
  - Add workspace sources dialog (`apps/web/components/task/add-workspace-sources/use-submit-workspace-sources.ts`),
  using one shared localized repository-selection error helper so no surface drops `repository_selection_insecure_http` or relies on raw English backend copy.
- Add localized copy in `plugins.json` (toggle, description, cleartext warning, error) and `task.json` (`repositorySelectionInsecureHTTP`) across all supported locales (`en`, `ja`, `ko`, `pt-pt`, `zh-cn`, `zh-hk`, `zh-tw`, `pseudo`), avoiding Unicode em dashes.
- Unconditionally extend `apps/backend/cmd/plugin-fixture/plugin.go` to serve a deterministic `http://` repository descriptor (e.g., `http://forge-fixture.internal:3000/team/http-repo.git`) from `repositories.inspect`, owned by this work order and exercised by `plugin-insecure-http.spec.ts`.
- Add unit/component tests (`plugins-api.test.ts`, `plugin-repository-transport.test.tsx`, `task-create-dialog-submit.test.tsx`, `workspace-add-remote-repository-dialog.test.tsx`, `use-submit-workspace-sources.test.ts`) plus desktop (`plugin-insecure-http.spec.ts`) and phone (`mobile-plugin-insecure-http.spec.ts`) Playwright E2E tests covering default-off rejection with the localized actionable message, enabling opt-in with persistence across reload, HTTP repository registration, and mobile touch target (>= 44px) and zero horizontal overflow.

## Out of scope

- Backend credential broker or origin validation changes (owned by Tasks 01 and 02).
- Public documentation updates (owned by Task 04).

## Acceptance

- Administrators see the `Repository transport` card with the `Allow insecure HTTP` switch and cleartext credential warning only on plugins declaring `repository_providers`; non-admins and non-provider plugins do not see it.
- Toggling persists via `PUT /api/plugins/:id/insecure-http`, updates store state immediately, disables the switch while saving, and surfaces a `role="alert"` error without retaining a failed state on request error.
- `repository_selection_insecure_http` renders the localized i18next message in `task-create-dialog-submit`, `workspace-add-remote-repository-dialog`, and `add-workspace-sources-dialog`, and desktop (`chromium`) + phone (`mobile-chrome`) Playwright tests pass against rebuilt web + backend + `plugin-fixture` artifacts, asserting default-off actionable error, opt-in registration success, >= 44px phone switch touch target, and zero horizontal overflow.

## ASCII UI preview

Relevant view from [UI-01 in plan.md](plan.md#ui-01-plugin-repository-transport-section-settings--plugins--plugin)
(`AC-PLUGINS-REPOSITORY-TASK-CREATION-002.3`, `AC-PLUGINS-REPOSITORY-TASK-CREATION-002.4`):

```text
Desktop (>= 768px)                           Phone (< 768px, Pixel 5)
+----------------------------------------+   +-------------------------------+
| Repository transport                   |   | Repository transport          |
+----------------------------------------+   +-------------------------------+
| Allow insecure HTTP clone URLs  [ o  ] |   | Allow insecure HTTP   [ o  ]  |
| Accept http:// clone URLs from this    |   | clone URLs       (44px target)|
| plugin for internal networks.          |   | Accept http:// clone URLs...  |
|                                        |   |                               |
| ! Security warning: Git credentials    |   | ! Security warning: Git       |
|   and access tokens are sent in        |   |   credentials and access      |
|   cleartext over HTTP. Use a TLS       |   |   tokens are sent in          |
|   reverse proxy for production.        |   |   cleartext over HTTP.        |
| [role="alert"] (shown on save failure) |   +-------------------------------+
+----------------------------------------+
```

## Verification

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run lib/api/domains/plugins-api.test.ts components/settings/plugins/plugin-repository-transport.test.tsx components/task-create-dialog-submit.test.tsx app/settings/workspace/workspace-add-remote-repository-dialog.test.tsx components/task/add-workspace-sources/use-submit-workspace-sources.test.ts app/actions/workspaces-remote-repository.test.ts app/settings/plugins/page.test.tsx)
(cd apps && pnpm --filter @kandev/web run lint && pnpm --filter @kandev/web run typecheck)
make build-web build-backend
(cd apps/web/e2e && pnpm exec playwright test --project=chromium tests/plugins/plugin-insecure-http.spec.ts)
(cd apps/web/e2e && pnpm exec playwright test --project=mobile-chrome tests/plugins/mobile-plugin-insecure-http.spec.ts)
```

## Files likely touched

- `apps/web/lib/types/plugins.ts`
- `apps/web/lib/api/domains/plugins-api.ts`
- `apps/web/lib/api/domains/plugins-api.test.ts`
- `apps/web/components/settings/plugins/plugin-repository-transport.tsx`
- `apps/web/components/settings/plugins/plugin-repository-transport.test.tsx`
- `apps/web/components/settings/plugins/plugin-detail.tsx`
- `apps/web/components/task-create-dialog-submit.tsx`
- `apps/web/components/task-create-dialog-submit.test.tsx`
- `apps/web/app/settings/workspace/workspace-add-remote-repository-dialog.tsx`
- `apps/web/app/settings/workspace/workspace-add-remote-repository-dialog.test.tsx`
- `apps/web/components/task/add-workspace-sources/use-submit-workspace-sources.ts`
- `apps/web/components/task/add-workspace-sources/use-submit-workspace-sources.test.ts`
- `apps/web/src/locales/en/plugins.json`
- `apps/web/src/locales/ja/plugins.json`
- `apps/web/src/locales/ko/plugins.json`
- `apps/web/src/locales/pt-pt/plugins.json`
- `apps/web/src/locales/zh-cn/plugins.json`
- `apps/web/src/locales/zh-hk/plugins.json`
- `apps/web/src/locales/zh-tw/plugins.json`
- `apps/web/src/locales/pseudo/plugins.json`
- `apps/web/src/locales/en/task.json`
- `apps/web/src/locales/ja/task.json`
- `apps/web/src/locales/ko/task.json`
- `apps/web/src/locales/pt-pt/task.json`
- `apps/web/src/locales/zh-cn/task.json`
- `apps/web/src/locales/zh-hk/task.json`
- `apps/web/src/locales/zh-tw/task.json`
- `apps/web/src/locales/pseudo/task.json`
- `apps/backend/cmd/plugin-fixture/plugin.go`
- `apps/web/e2e/tests/plugins/plugin-insecure-http.spec.ts`
- `apps/web/e2e/tests/plugins/mobile-plugin-insecure-http.spec.ts`

## Dependencies

- `01-origin-policy-and-inspection`
- `02-git-credentials-and-executors`

## Risks

- Forgetting to rebuild `make build-web build-backend` before Playwright E2E silently tests stale compiled assets.
- Missing a locale key in any supported locale breaks i18n parity checks; run the web i18n check or lint alongside Vitest.

## Parallelism

`sequential`

## Inputs

- `docs/specs/plugins/system-design/repository-provider-task-creation.md` (`Plugin transport settings UI`)
- `apps/web/LOCALIZATION.md`
- Existing exemplars: `apps/web/components/settings/plugins/plugins-settings.tsx` (`GlobalAutoUpdateToggle`), `apps/web/components/settings/plugins/file-preview-policy.tsx`, `apps/web/e2e/tests/plugins/plugin-auto-update.spec.ts`, and `apps/web/e2e/tests/plugins/mobile-plugin-auto-update.spec.ts`

## Results

Implemented.

- Added `allow_insecure_http` to the web plugin record and `setPluginAllowInsecureHTTP` to the plugins API client.
- Added the admin-only `Repository transport` card to plugin detail with a 44px switch target, persistent setting, saving/disabled state, cleartext warning in both states, and inline `role="alert"` failure recovery.
- Moved repository-selection error localization into one shared helper and mapped `repository_selection_insecure_http` on task creation, workspace remote-registration, and add-workspace-sources surfaces.
- The workspace registration server action now returns a result union carrying the stable error code, so the dialog renders localized copy instead of the raw backend message.
- Added `plugins` and `task` copy across all supported locales (including pseudo) with no em dashes.
- Extended `cmd/plugin-fixture` with a deterministic HTTP repository descriptor and added desktop and phone Playwright specs for default-off rejection, opt-in persistence, HTTP registration, touch-target size, and horizontal overflow.
- Unit/component tests cover the API call, settings card behavior, and all three localized web surfaces.
- Desktop Playwright covers the rendered localized policy error in the workspace registration dialog, toggle persistence, and HTTP registration success; phone Playwright covers the 44px touch target, warning visibility, persistence, and zero horizontal overflow. Both projects passed against rebuilt web, backend, and fixture artifacts.

### Verification commands

- `(cd apps && pnpm install --frozen-lockfile)` -> passed (lockfile up to date).
- `(cd apps/web && pnpm exec vitest run lib/api/domains/plugins-api.test.ts components/settings/plugins/plugin-repository-transport.test.tsx components/task-create-dialog-submit.test.tsx app/settings/workspace/workspace-add-remote-repository-dialog.test.tsx components/task/add-workspace-sources/use-submit-workspace-sources.test.ts app/actions/workspaces-remote-repository.test.ts app/settings/plugins/page.test.tsx)` -> passed (124 tests).
- `(cd apps && pnpm --filter @kandev/web run lint && pnpm --filter @kandev/web run typecheck)` -> passed.
- `(cd apps/web && pnpm run i18n:check)` -> passed.
- `make build-web build-backend` -> passed.
- `(cd apps/web/e2e && pnpm exec playwright test --project=chromium tests/plugins/plugin-insecure-http.spec.ts)` -> passed.
- `(cd apps/web/e2e && pnpm exec playwright test --project=mobile-chrome tests/plugins/mobile-plugin-insecure-http.spec.ts)` -> passed.
