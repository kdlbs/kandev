---
id: "05-settings-ui"
title: "Remote machines settings UI"
status: done
wave: 2
depends_on: ["01-registry"]
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-MACHINE-ENROLL-001
  - REQ-EXECUTORS-MACHINE-ENROLL-002
  - REQ-EXECUTORS-MACHINE-ENROLL-004
  - REQ-EXECUTORS-MACHINE-ENROLL-006
  - REQ-EXECUTORS-MACHINE-ENROLL-007
acceptance_criteria:
  - AC-EXECUTORS-MACHINE-ENROLL-001.1
  - AC-EXECUTORS-MACHINE-ENROLL-001.4
  - AC-EXECUTORS-MACHINE-ENROLL-001.6
  - AC-EXECUTORS-MACHINE-ENROLL-002.5
  - AC-EXECUTORS-MACHINE-ENROLL-004.2
  - AC-EXECUTORS-MACHINE-ENROLL-004.6
  - AC-EXECUTORS-MACHINE-ENROLL-006.2
  - AC-EXECUTORS-MACHINE-ENROLL-007.1
  - AC-EXECUTORS-MACHINE-ENROLL-007.2
  - AC-EXECUTORS-MACHINE-ENROLL-007.3
  - AC-EXECUTORS-MACHINE-ENROLL-007.4
system_design:
  - ../../specs/executors/system-design/remote-machine-enrollment.md
---

# Task 05: Remote machines settings UI

## Summary

Add the Remote machines entry, page, link dialog, and machine list for desktop
and phone. The page reads a `remoteMachines` store slice that refetches on the
`remote_machines.changed` signal and every 15 seconds while it is visible.

## In scope

- The `RemoteMachinesEntry` on the executors hub, with a pending badge, gated by
  `useFeature("remoteMachines")` and `useIsAdmin()`.
- `app/settings/executors/remote-machines/page.tsx` with Links and Machines
  `SettingsGroup`s.
- The two-step `NewLinkDialog` (form, then result), where the address defaults
  to `window.location.origin`. Its result shows the copyable command, the
  shown-once secret, the trust guidance, and the downloads with their digests.
- State-dependent actions on each machine row: approve, deny, revoke, and
  dismiss, plus closing links.
- The API client, the store slice, the WebSocket handler, and `executors`
  namespace keys in every locale (run the pseudo and zh-hant generators, then
  revert any unrelated catalogs).

## Out of scope

- Backend endpoints that Task 01 does not deliver. Until Tasks 02 and 03 land,
  `helpers[]` and presence can be empty.

## Acceptance

- Vitest covers state-to-action mapping, the shown-once secret (it is not in the
  store after the dialog closes), address validation messages, and the hidden
  entry with the flag off.
- At 393 px width the layout matches `UI-04`, with no horizontal scrolling.

## ASCII UI preview

From [plan.md](plan.md#ascii-ui-preview): `UI-01`, `UI-02`, `UI-03`, and `UI-04`.
Excerpt for `UI-04: Phone machine card`:

```text
+-----------------------------------+
| SHA256:Qm4f…9a          pending   |
| build-01 · linux/arm64            |
| alice · ~/src/app                 |
| Lab boxes · Core                  |
| [        Deny        ]            |
| [       Approve      ]            |
+-----------------------------------+
```

Applies to AC-001.1, AC-001.6, AC-002.5, AC-004.2, AC-004.6, AC-006.2, and
AC-007.1 to AC-007.3.

## Verification

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run app/settings/executors/remote-machines components/settings/remote-machines lib/state/slices/remote-machines lib/api/domains/remote-machines-api)
(cd apps/web && pnpm run typecheck && pnpm run lint)
```

## Files likely touched

- `apps/web/app/settings/executors/page.tsx`
- `apps/web/app/settings/executors/remote-machines/page.tsx` and tests
- `apps/web/components/settings/remote-machines/*.tsx` and tests
- `apps/web/lib/api/domains/remote-machines-api.ts`
- `apps/web/lib/state/slices/remote-machines/*`
- `apps/web/lib/ws/handlers/` (the remote machines handler)
- `apps/web/src/locales/*/executors.json`

## Dependencies

Task 01.

## Risks

- The i18n generators touch unrelated catalogs. Revert those catalogs before
  committing.

## Parallelism

`parallel-safe` with Tasks 02 to 04 (only `apps/web` files).

## Inputs

- `apps/web/AGENTS.md`, `UI-COMPONENTS.md`, `LOCALIZATION.md`, `/mobile-parity`.
- Pattern: `components/settings/ssh-connections/`.

## Results

Done on 2026-12-14.

- `pnpm exec vitest run components/settings/remote-machines lib/remote-machines hooks/domains/settings/use-remote-machines.test.ts app/settings/executors lib/ws lib/state`: 297 files and 3082 tests pass.
- `pnpm exec vitest run src/settings-routes`: 74 tests pass, including the reserved `/settings/executors/remote-machines` route.
- `pnpm run typecheck`, `pnpm run lint`, `pnpm run lint:i18n`, and `pnpm run i18n:check`: exit 0.
- The pseudo and zh-Hant generators ran; unrelated catalogs were reverted. Three French values that match English are declared in `fr/_verbatim.json`.
- `pnpm exec vitest run lib/settings-discovery hooks/domains/settings`: 84 files and 707 tests pass. The page has a settings search entry gated like the SSH connections manager.
- Deviations: the page is the `RemoteMachinesSettings` component routed from `src/settings-routes.tsx`, like the SSH connections manager, instead of an `app/.../page.tsx` file. The dynamic executor-profile route now excludes this path. The phone dialog is a scrolling dialog within the dynamic viewport, like the other settings dialogs.
