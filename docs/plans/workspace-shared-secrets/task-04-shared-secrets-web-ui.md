---
id: "04-shared-secrets-web-ui"
title: "Shared secrets web UI"
status: completed
wave: 4
depends_on:
  - "03-automation-shared-secrets"
plan: "plan.md"
requirements:
  - REQ-WORKSPACES-SHARED-SECRETS-001
  - REQ-WORKSPACES-SHARED-SECRETS-002
  - REQ-WORKSPACES-SHARED-SECRETS-003
  - REQ-WORKSPACES-SHARED-SECRETS-004
acceptance_criteria:
  - AC-WORKSPACES-SHARED-SECRETS-001.1
  - AC-WORKSPACES-SHARED-SECRETS-001.2
  - AC-WORKSPACES-SHARED-SECRETS-001.5
  - AC-WORKSPACES-SHARED-SECRETS-001.6
  - AC-WORKSPACES-SHARED-SECRETS-002.1
  - AC-WORKSPACES-SHARED-SECRETS-002.2
  - AC-WORKSPACES-SHARED-SECRETS-003.4
  - AC-WORKSPACES-SHARED-SECRETS-004.2
system_design:
  - ../../specs/workspaces/system-design/shared-secrets.md
---

# Task 04: Shared secrets web UI

## Summary

Managers create Shared secrets, choose and confirm the use policy, and view usage. Other members see read-only Shared rows.
The binding selector and automation editor show Shared status. Desktop and phone flows pass E2E.

## In scope

- `secrets-api.ts` fields and `listSecretUses`.
- Ownership and policy fields, the confirmation (dialog or drawer), Shared row badges and actions, and the usage dialog or drawer.
- The Shared label in `repository-secret-bindings.tsx`. The `shared_available` status in `automation-credential-choice-controls.tsx`.
- Localized copy for `en`, `ja`, `ko`, `pt-pt`, `zh-cn`, `zh-hk`, and `zh-tw`. Regenerate `pseudo`.
- The desktop and phone E2E specs from the plan.

## Out of scope

- Backend behavior (Tasks 01 to 03). Public docs (Task 05).

## Acceptance

- UI-01 to UI-05 render as specified on desktop and phone, and their unit tests pass.
- Both E2E specs pass with isolated databases and distinct owner, collaborator, and viewer accounts.

## ASCII UI preview

See [plan UI-01 to UI-05](plan.md#ascii-ui-preview). Excerpt:

```text
UI-01  Ownership   ( ) Personal   (o) Shared
       Who can use it  (o) Workspace owner only  ( ) Owner and collaborators
UI-03  ANTHROPIC_API_KEY  [Shared] Owner and collaborators   [...]
UI-05  ANTHROPIC_API_KEY  Shared secret, available to collaborators
```

## Verification

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm run typecheck && pnpm run lint && pnpm run lint:i18n && pnpm run i18n:check)
(cd apps/web && pnpm exec vitest run components/settings components/automations lib/api/domains/secrets-api.test.ts)
(cd apps/web && pnpm e2e:run --project auth tests/auth/shared-secrets.spec.ts)
(cd apps/web && pnpm e2e:run --no-build --project mobile-chrome tests/auth/mobile-shared-secrets.spec.ts)
(cd apps/web && pnpm e2e:run --host --no-build --project chromium tests/i18n/pseudo-coverage.spec.ts -- --retries=0)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- `apps/web/lib/api/domains/secrets-api.ts`, `secrets-api.test.ts`
- `apps/web/components/settings/secrets-settings.tsx`
- `apps/web/components/settings/secrets-list-item-row.tsx`
- `apps/web/components/settings/secrets-share-confirmation.tsx` (new)
- `apps/web/components/settings/secrets-usage-dialog.tsx` (new), `secrets-usage-dialog.test.tsx` (new)
- `apps/web/components/settings/secrets-settings.shared.test.tsx` (new)
- `apps/web/components/settings/repository-secret-bindings.tsx`
- `apps/web/components/automations/automation-credential-choice-controls.tsx`
- `apps/web/src/locales/*/settings.json`, `apps/web/src/locales/*/automations.json`
- `apps/web/e2e/tests/auth/shared-secrets.spec.ts`, `mobile-shared-secrets.spec.ts`, `shared-secrets-helpers.ts` (new)

## Dependencies

Task 03.

## Risks

- `secrets-settings.tsx` is 633 lines. Put the ownership fields and confirmation in new components to stay within the Oxlint limits.

## Parallelism

`sequential`

## Inputs

- [Web UI](../../specs/workspaces/system-design/shared-secrets.md#web-ui), `/mobile-parity`, `/e2e`.
- Existing patterns: `e2e/tests/auth/automation-credentials.spec.ts`, `copy-move-secret-dialog.tsx`.

## Results

Implemented ownership and policy fields, the share confirmation, Shared row badges and read-only rows, View usage, the binding label, `shared_available` status, locales, unit tests, and desktop/phone E2E specs.

Verification results:

- `pnpm install --frozen-lockfile`: passed.
- `pnpm run typecheck`, `pnpm run lint`, `pnpm run lint:i18n`, and `pnpm run i18n:check`: passed.
- `pnpm exec vitest run components/settings components/automations lib/api/domains/secrets-api.test.ts`: passed.
- Desktop and phone E2E specs: passed, including a collaborator task that resolves the Shared secret and records usage.
- The Chromium pseudo-locale suite passed all 23 checks with retries disabled. It associates each saved secret name with its own row and checks its action labels for untranslated copy.
- Specification, diff, and public-doc gates: passed.
