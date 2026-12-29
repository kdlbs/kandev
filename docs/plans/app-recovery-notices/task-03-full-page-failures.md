---
id: "03-full-page-failures"
specification_version: 1
title: "Give full-page failures a clear recovery page"
status: pending
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-APPLICATION-RECOVERY-NOTICES-002
acceptance_criteria:
  - AC-UI-APPLICATION-RECOVERY-NOTICES-002.1
  - AC-UI-APPLICATION-RECOVERY-NOTICES-002.2
  - AC-UI-APPLICATION-RECOVERY-NOTICES-002.3
  - AC-UI-APPLICATION-RECOVERY-NOTICES-002.4
  - AC-UI-APPLICATION-RECOVERY-NOTICES-002.5
system_design:
  - ../../specs/ui/system-design/application-recovery-notices.md
---

# Task 03: Give full-page failures a clear recovery page

## Summary

Give startup, route, and offline failures the same clear layout. The offline page recovers without user action.

## In scope

- Share the recovery content across the root boundary, route boundary, and boot failure.
- Add Copy error details to the route failure.
- Update the offline page copy, layout, and readiness check.

## Out of scope

- Plugin, diff, and panel error boundaries.
- The backend startup progress page.

## Acceptance

- Startup failure renders the recovery page instead of plain text.
- Copied details contain the error and path, without a query or fragment.
- The offline page reloads after `/ready` succeeds and has at most one request in flight.

## ASCII UI preview

[Full preview](plan.md#ascii-ui-preview). UI-04 covers AC-UI-APPLICATION-RECOVERY-NOTICES-002.1. UI-05 covers .2 and .3. UI-06 covers .4 and .5.

```text
UI-04: Full page, same composition on desktop and phone
                 (!)
        Kandev could not start
 Reload to try again. If it keeps failing,
        check the Kandev logs.
              [Reload]

UI-05: Route failure, navigation stays
                 (!)
          This page crashed
   The rest of Kandev still works.
   [Copy error details]  [Reload]

UI-06: Offline page
         Cannot reach Kandev
 Check that Kandev is running and your
 network is up. This page retries itself.
             [Try now]
```

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/src/app-error-boundary.tsx",
    "apps/web/src/app-error-boundary.test.tsx",
    "apps/web/src/main.tsx",
    "apps/web/public/offline.html",
    "apps/web/vite-plugins/service-worker.ts",
    "apps/web/vite-plugins/service-worker.test.ts",
    "apps/web/src/locales/en/common.json",
    "apps/web/src/locales/fr/common.json",
    "apps/web/src/locales/ja/common.json",
    "apps/web/src/locales/ko/common.json",
    "apps/web/src/locales/pseudo/common.json",
    "apps/web/src/locales/pt-pt/common.json",
    "apps/web/src/locales/zh-cn/common.json",
    "apps/web/src/locales/zh-hk/common.json",
    "apps/web/src/locales/zh-tw/common.json",
    "apps/web/e2e/tests/layout/full-page-failures.spec.ts",
    "apps/web/e2e/tests/layout/mobile-full-page-failures.spec.ts"
  ],
  "scenarios": [
    {
      "id": "startup-and-route-failure",
      "ac": [
        "AC-UI-APPLICATION-RECOVERY-NOTICES-002.1",
        "AC-UI-APPLICATION-RECOVERY-NOTICES-002.2",
        "AC-UI-APPLICATION-RECOVERY-NOTICES-002.3"
      ],
      "setup": "Abort a lazy route chunk, and separately force the boot chain to reject. Add a secret-like query value.",
      "action": "Open each failure, copy the details, block the clipboard, and navigate away.",
      "expected": "Both show the shared layout. Navigation works for the route failure. Copy omits the query and reports success or failure.",
      "check": "app-error-boundary.test.tsx and both new Playwright specs.",
      "surfaces": [
        "desktop/startup",
        "desktop/route",
        "phone/startup",
        "phone/route"
      ],
      "owner": "03-full-page-failures"
    },
    {
      "id": "offline-recovery",
      "ac": [
        "AC-UI-APPLICATION-RECOVERY-NOTICES-002.4",
        "AC-UI-APPLICATION-RECOVERY-NOTICES-002.5"
      ],
      "setup": "Serve the built offline page while `/ready` fails, then succeeds.",
      "action": "Wait, hide and show the page, and select Try now.",
      "expected": "Copy names Kandev and the network. Hidden pages do not poll. The page reloads at the same location when ready.",
      "check": "Vite plugin test for localized copy, then both new Playwright specs with routed `/ready` responses.",
      "surfaces": [
        "desktop/offline",
        "phone/offline"
      ],
      "owner": "03-full-page-failures"
    }
  ]
}
```

## Verification

The likely failure is a reload loop when a proxy answers `/ready` with a login page. Require an OK, non-redirected response and cover it in `offline-recovery`.

```bash
set -e
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run src/app-error-boundary.test.tsx vite-plugins/service-worker.test.ts)
(cd apps/web && pnpm run i18n:zh-hant && pnpm run i18n:pseudo && pnpm run i18n:check && pnpm run i18n:parity)
(cd apps/web && pnpm run typecheck)
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/layout/full-page-failures.spec.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --project mobile-chrome tests/layout/mobile-full-page-failures.spec.ts)
git diff --check
```

## Files likely touched

- `apps/web/src/app-error-boundary.tsx`
- `apps/web/src/app-error-boundary.test.tsx`
- `apps/web/src/main.tsx`
- `apps/web/public/offline.html`
- `apps/web/vite-plugins/service-worker.ts`
- `apps/web/vite-plugins/service-worker.test.ts`
- `apps/web/src/locales/en/common.json`
- `apps/web/src/locales/fr/common.json`
- `apps/web/src/locales/ja/common.json`
- `apps/web/src/locales/ko/common.json`
- `apps/web/src/locales/pseudo/common.json`
- `apps/web/src/locales/pt-pt/common.json`
- `apps/web/src/locales/zh-cn/common.json`
- `apps/web/src/locales/zh-hk/common.json`
- `apps/web/src/locales/zh-tw/common.json`
- `apps/web/e2e/tests/layout/full-page-failures.spec.ts`
- `apps/web/e2e/tests/layout/mobile-full-page-failures.spec.ts`

## Dependencies

None.

## Risks

- The boot failure page can render before translations load. English copy ships in the entry bundle and is the fallback.

## Parallelism

`sequential`

## Inputs

- The linked requirements and system designs.
- Existing tests beside each file listed above.

## Results

Pending.
