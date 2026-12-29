---
id: "03-full-page-failures"
specification_version: 1
title: "Give full-page failures a clear recovery page"
status: done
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
    "apps/web/e2e/tests/layout/mobile-full-page-failures.spec.ts",
    "apps/web/e2e/helpers/full-page-failures.ts",
    "apps/web/e2e/tests/layout/spa-resilience.spec.ts",
    "apps/web/e2e/tests/layout/mobile-spa-resilience.spec.ts"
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
- `apps/web/e2e/helpers/full-page-failures.ts`
- `apps/web/e2e/tests/layout/spa-resilience.spec.ts`
- `apps/web/e2e/tests/layout/mobile-spa-resilience.spec.ts`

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

```json
[
  {
    "review": {
      "desktop/startup": {
        "capture": "~/.cache/kdev-control/runs/app-recovery-notices/full-page-failures--startup-failure-desktop.png",
        "simplicity": "Centred title, one sentence and the recovery action; nothing competes.",
        "visual": "Balanced spacing and hierarchy, no clipping or wrapping problems.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "desktop/route": {
        "capture": "~/.cache/kdev-control/runs/app-recovery-notices/full-page-failures--route-failure-desktop.png",
        "simplicity": "Centred title, one sentence and the recovery action; nothing competes.",
        "visual": "Balanced spacing and hierarchy, no clipping or wrapping problems.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/startup": {
        "capture": "~/.cache/kdev-control/runs/app-recovery-notices/mobile-full-page-failures--startup-failure-mobile.png",
        "simplicity": "Centred title, one sentence and the recovery action; nothing competes.",
        "visual": "Balanced spacing and hierarchy, no clipping or wrapping problems.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/route": {
        "capture": "~/.cache/kdev-control/runs/app-recovery-notices/mobile-full-page-failures--route-failure-mobile.png",
        "simplicity": "Centred title, one sentence and the recovery action; nothing competes.",
        "visual": "Balanced spacing and hierarchy, no clipping or wrapping problems.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      }
    },
    "proof_environment": "local host e2e",
    "id": "startup-and-route-failure",
    "attempt": 1,
    "revision": "2bf76c4d58 plus uncommitted plan and spec status records",
    "digest": "19b26f7c6239508f9b735ecc16ee0e1332c5b8a1731635cd31ace884a3057611",
    "observed": "Startup and route failures show the shared layout, navigation keeps working, and copied details omit the query. Copy failure reporting is covered by the component test.",
    "evidence": [
      "~/.cache/kdev-control/runs/app-recovery-notices/unit.log",
      "~/.cache/kdev-control/runs/app-recovery-notices/e2e-desktop.log",
      "~/.cache/kdev-control/runs/app-recovery-notices/e2e-phone.log",
      "~/.cache/kdev-control/runs/app-recovery-notices/full-page-failures--startup-failure-desktop.png",
      "~/.cache/kdev-control/runs/app-recovery-notices/full-page-failures--route-failure-desktop.png",
      "~/.cache/kdev-control/runs/app-recovery-notices/mobile-full-page-failures--startup-failure-mobile.png",
      "~/.cache/kdev-control/runs/app-recovery-notices/mobile-full-page-failures--route-failure-mobile.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/app-recovery-notices/unit.log": "be4bef9432f6bfb6671d9c63f18e5c939786882d6cf3d047b3dd704ec01a613f",
      "~/.cache/kdev-control/runs/app-recovery-notices/e2e-desktop.log": "0572f13651e89c002bbd6f97810ea42f96f3f0e8d9090d040b69d61ab589ab4d",
      "~/.cache/kdev-control/runs/app-recovery-notices/e2e-phone.log": "a4ccdf816cf2522c0b05e351fff01e2732a7923cb27f9cde8e80b0a6c1e73e14",
      "~/.cache/kdev-control/runs/app-recovery-notices/full-page-failures--startup-failure-desktop.png": "9483ece48c6a1c39891f454aca88a00bedd9c18f7fa2412f4d3946bd8a70796d",
      "~/.cache/kdev-control/runs/app-recovery-notices/full-page-failures--route-failure-desktop.png": "b6345533ef37cd92cffb9ed5e0cb697ae89f17b5e49250f095d83b4c784d0a63",
      "~/.cache/kdev-control/runs/app-recovery-notices/mobile-full-page-failures--startup-failure-mobile.png": "75ff89ae9e62bf99c11d9ddca3a5cfcb55405d488cbf0f965b3ec173a6ac4e15",
      "~/.cache/kdev-control/runs/app-recovery-notices/mobile-full-page-failures--route-failure-mobile.png": "a08555f16aa7c55a75023b36b7b4d392d579ad58ab4196474d0c50048e16c508"
    },
    "verdict": "pass"
  },
  {
    "review": {
      "desktop/offline": {
        "capture": "~/.cache/kdev-control/runs/app-recovery-notices/full-page-failures--offline-desktop.png",
        "simplicity": "Centred title, one sentence and the recovery action; nothing competes.",
        "visual": "Balanced spacing and hierarchy, no clipping or wrapping problems.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/offline": {
        "capture": "~/.cache/kdev-control/runs/app-recovery-notices/mobile-full-page-failures--offline-mobile.png",
        "simplicity": "Centred title, one sentence and the recovery action; nothing competes.",
        "visual": "Balanced spacing and hierarchy, no clipping or wrapping problems.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      }
    },
    "proof_environment": "local host e2e",
    "id": "offline-recovery",
    "attempt": 1,
    "revision": "2bf76c4d58 plus uncommitted plan and spec status records",
    "digest": "19b26f7c6239508f9b735ecc16ee0e1332c5b8a1731635cd31ace884a3057611",
    "observed": "Localized copy, no polling while hidden, reload at the same location once /ready succeeds, and Try now reloads.",
    "evidence": [
      "~/.cache/kdev-control/runs/app-recovery-notices/unit.log",
      "~/.cache/kdev-control/runs/app-recovery-notices/e2e-desktop.log",
      "~/.cache/kdev-control/runs/app-recovery-notices/e2e-phone.log",
      "~/.cache/kdev-control/runs/app-recovery-notices/full-page-failures--offline-desktop.png",
      "~/.cache/kdev-control/runs/app-recovery-notices/mobile-full-page-failures--offline-mobile.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/app-recovery-notices/unit.log": "be4bef9432f6bfb6671d9c63f18e5c939786882d6cf3d047b3dd704ec01a613f",
      "~/.cache/kdev-control/runs/app-recovery-notices/e2e-desktop.log": "0572f13651e89c002bbd6f97810ea42f96f3f0e8d9090d040b69d61ab589ab4d",
      "~/.cache/kdev-control/runs/app-recovery-notices/e2e-phone.log": "a4ccdf816cf2522c0b05e351fff01e2732a7923cb27f9cde8e80b0a6c1e73e14",
      "~/.cache/kdev-control/runs/app-recovery-notices/full-page-failures--offline-desktop.png": "98fba2cbd2ed436014fca17f9fc42e7e2edcfadd1d3e77d2aefcf16bee6701c5",
      "~/.cache/kdev-control/runs/app-recovery-notices/mobile-full-page-failures--offline-mobile.png": "9b186d7ef3c2ea2a64a01f7bd2dd256c738340975476fe01935add27bac925f3"
    },
    "verdict": "pass"
  }
]
```
