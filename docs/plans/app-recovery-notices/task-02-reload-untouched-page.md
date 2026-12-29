---
id: "02-reload-untouched-page"
specification_version: 1
title: "Reload an untouched page after a restart"
status: pending
wave: 2
depends_on:
  - "01-slim-notice-bar"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-BACKEND-RESTART-PAGE-RECOVERY-001
acceptance_criteria:
  - AC-PLATFORM-BACKEND-RESTART-PAGE-RECOVERY-001.7
  - AC-PLATFORM-BACKEND-RESTART-PAGE-RECOVERY-001.8
  - AC-PLATFORM-BACKEND-RESTART-PAGE-RECOVERY-001.10
  - AC-PLATFORM-BACKEND-RESTART-PAGE-RECOVERY-001.13
  - AC-PLATFORM-BACKEND-RESTART-PAGE-RECOVERY-001.14
  - AC-PLATFORM-BACKEND-RESTART-PAGE-RECOVERY-001.15
system_design:
  - ../../specs/platform/system-design/backend-restart-page-recovery.md
---

# Task 02: Reload an untouched page after a restart

## Summary

Reload a page once when Kandev restarted and the user has not touched it. Touched pages keep the notice, so no edits are lost.

## In scope

- Add the interaction tracker and install it before React mounts.
- Add the guarded reload to the coordinator and generation guard.
- Update browser tests that expect a notice on an untouched page.

## Out of scope

- Detection of individual unsaved edits.
- The existing stale-chunk, page-restore, and self-update reloads.

## Acceptance

- An untouched page reloads once and shows no notice.
- A pointer press, key press, paste, or drop prevents automatic reload.
- A recent marker, blocked storage, a reload owner, or a stale-interlock rejection shows the existing recovery path instead.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/lib/platform/document-interaction.ts",
    "apps/web/lib/platform/document-interaction.test.ts",
    "apps/web/lib/platform/backend-reload-coordinator.ts",
    "apps/web/lib/platform/backend-reload-coordinator.test.ts",
    "apps/web/hooks/domains/system/use-backend-generation-guard.ts",
    "apps/web/hooks/domains/system/use-backend-generation-guard.test.ts",
    "apps/web/src/main.tsx",
    "apps/web/components/app-status-bar/backend-reload-required-alert.tsx",
    "apps/web/e2e/tests/layout/backend-restart-page-recovery.spec.ts",
    "apps/web/e2e/tests/layout/mobile-backend-restart-page-recovery.spec.ts"
  ],
  "scenarios": [
    {
      "id": "touched-page-kept",
      "risk": "high",
      "cadence": "early",
      "ac": [
        "AC-PLATFORM-BACKEND-RESTART-PAGE-RECOVERY-001.7",
        "AC-PLATFORM-BACKEND-RESTART-PAGE-RECOVERY-001.14"
      ],
      "setup": "Type unsent text in a route editor, or press one control, before a real backend restart.",
      "action": "Wait for reconnection and identity confirmation.",
      "expected": "The document marker and typed text survive. The notice appears and nothing reloads until the user selects Reload.",
      "check": "Coordinator and tracker unit tests for each event, then the desktop and phone Playwright specs.",
      "surfaces": [
        "desktop/touched",
        "phone/touched"
      ],
      "owner": "02-reload-untouched-page"
    },
    {
      "id": "untouched-page-reloads",
      "ac": [
        "AC-PLATFORM-BACKEND-RESTART-PAGE-RECOVERY-001.8",
        "AC-PLATFORM-BACKEND-RESTART-PAGE-RECOVERY-001.13"
      ],
      "setup": "Open a route with a query and send no input.",
      "action": "Restart the backend and wait for reconnection.",
      "expected": "One document load at the same location with the new boot ID and no notice.",
      "check": "Playwright specs count main-frame navigations.",
      "surfaces": [
        "desktop/reloaded",
        "phone/reloaded"
      ],
      "owner": "02-reload-untouched-page"
    },
    {
      "id": "reload-bounded",
      "ac": [
        "AC-PLATFORM-BACKEND-RESTART-PAGE-RECOVERY-001.10",
        "AC-PLATFORM-BACKEND-RESTART-PAGE-RECOVERY-001.14",
        "AC-PLATFORM-BACKEND-RESTART-PAGE-RECOVERY-001.15"
      ],
      "setup": "Alternate boot IDs, block sessionStorage, register an owner, and use a stale-interlock signal.",
      "action": "Run the guard for each condition.",
      "expected": "At most one automatic reload in 60 seconds. Every other condition skips it.",
      "check": "Coordinator and generation guard unit tests.",
      "surfaces": [],
      "owner": "02-reload-untouched-page"
    }
  ]
}
```

## Verification

The worst failure is losing typed text. Run `touched-page-kept` first.

```bash
set -e
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run lib/platform/ hooks/domains/system/use-backend-generation-guard.test.ts hooks/domains/system/use-kandev-restart.test.ts hooks/domains/system/use-self-update.test.ts)
(cd apps/web && pnpm run i18n:zh-hant && pnpm run i18n:pseudo && pnpm run i18n:check && pnpm run i18n:parity)
(cd apps/web && pnpm run typecheck)
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/layout/backend-restart-page-recovery.spec.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --project mobile-chrome tests/layout/mobile-backend-restart-page-recovery.spec.ts)
git diff --check
```

## Files likely touched

- `apps/web/lib/platform/document-interaction.ts`
- `apps/web/lib/platform/document-interaction.test.ts`
- `apps/web/lib/platform/backend-reload-coordinator.ts`
- `apps/web/lib/platform/backend-reload-coordinator.test.ts`
- `apps/web/hooks/domains/system/use-backend-generation-guard.ts`
- `apps/web/hooks/domains/system/use-backend-generation-guard.test.ts`
- `apps/web/src/main.tsx`
- `apps/web/components/app-status-bar/backend-reload-required-alert.tsx`
- `apps/web/e2e/tests/layout/backend-restart-page-recovery.spec.ts`
- `apps/web/e2e/tests/layout/mobile-backend-restart-page-recovery.spec.ts`

## Dependencies

Task 01-slim-notice-bar.

## Risks

- About 160 browser test files restart the backend. An unexpected reload can race with their assertions. PR CI runs the broad suite; fix the affected tests by waiting for the reloaded page.
- A page used earlier still shows the notice, even when it has no unsaved edits. This is the accepted safe default.

## Parallelism

`sequential`

## Inputs

- The linked requirements and system designs.
- Existing tests beside each file listed above.

## Results

Pending.
