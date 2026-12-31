---
id: "02-show-timing"
specification_version: 1
title: "Show start time and duration"
status: done
wave: 1
depends_on: []
finishes_after: ["01-run-scoped-start"]
plan: "plan.md"
requirements:
  - REQ-AGENTS-BACKGROUND-WORK-TIMING-001
acceptance_criteria:
  - AC-AGENTS-BACKGROUND-WORK-TIMING-001.1
  - AC-AGENTS-BACKGROUND-WORK-TIMING-001.2
  - AC-AGENTS-BACKGROUND-WORK-TIMING-001.3
  - AC-AGENTS-BACKGROUND-WORK-TIMING-001.4
  - AC-AGENTS-BACKGROUND-WORK-TIMING-001.6
system_design:
  - ../../specs/agents/system-design/background-work-timing.md
---

# Task 02: Show start time and duration

## Summary

Show the start date and time in overview rows and job details. Add live elapsed
time for active jobs and a fixed duration for finished jobs in the detail view.

## In scope

- One timing helper and one timing component shared by desktop and phone.
- Locale catalogs, public help, and optional times in the E2E seed route.

## Out of scope

- Finish timestamps, sorting, duration in rows, and summary layout.

## Acceptance

- Rows and details show the same start on desktop and phone, including after
  reload.
- Active details tick, finished details stay fixed, and values that cannot be
  established are absent.
- Timing and controls stay contained and reachable in a 180px dock and on a
  phone.

## ASCII UI preview

[Full preview](plan.md#ascii-ui-preview).

UI-01: Overview rows. TIMING-001.1, 001.4, 001.6.

```text
[>_] npm run build                            [Completed]  >
     Shell  Started Dec 28, 2026, 4:17 PM  No output
```

UI-02: Desktop detail toolbar. TIMING-001.2 to 001.4, 001.6.

```text
[Shell] [Running]  Started Dec 28, 2026, 4:17 PM  Elapsed 2m 14s
[Shell] [Completed] [Exit 0]  Started Dec 28, 2026, 4:17 PM  Duration 3m 5s
[Shell] [Ended]  Started Dec 28, 2026, 4:17 PM
```

UI-03: Phone detail header. TIMING-001.2, 001.6.

```text
[Back]  npm run build                      [x]
[Running]  Shell
Started Dec 28, 2026, 4:17 PM  Elapsed 2m 14s
[Stop]
```

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/office/testharness/background_work.go",
    "apps/web/components/task/chat/background-work/background-work-mobile-surface.tsx",
    "apps/web/components/task/chat/background-work/background-work-overview.tsx",
    "apps/web/components/task/chat/background-work/background-work-panel.test.tsx",
    "apps/web/components/task/chat/background-work/background-work-panel.tsx",
    "apps/web/components/task/chat/background-work/background-work.test.tsx",
    "apps/web/components/task/chat/background-work/workload-timing.tsx",
    "apps/web/e2e/helpers/api-client.ts",
    "apps/web/e2e/tests/task/background-work-narrow-toolbar.spec.ts",
    "apps/web/e2e/tests/task/background-work-viewer-helpers.ts",
    "apps/web/e2e/tests/task/background-work-viewer.spec.ts",
    "apps/web/e2e/tests/task/mobile-background-work-viewer.spec.ts",
    "apps/web/lib/background-work/timing.test.ts",
    "apps/web/lib/background-work/timing.ts",
    "apps/web/src/locales/en/task.json",
    "apps/web/src/locales/fr/task.json",
    "apps/web/src/locales/ja/task.json",
    "apps/web/src/locales/ko/task.json",
    "apps/web/src/locales/pseudo/task.json",
    "apps/web/src/locales/pt-pt/task.json",
    "apps/web/src/locales/zh-cn/task.json",
    "apps/web/src/locales/zh-hk/task.json",
    "apps/web/src/locales/zh-tw/task.json",
    "docs/public/tasks-and-workflows.md"
  ],
  "scenarios": [
    {
      "id": "timing-rules",
      "ac": [
        "AC-AGENTS-BACKGROUND-WORK-TIMING-001.2",
        "AC-AGENTS-BACKGROUND-WORK-TIMING-001.3",
        "AC-AGENTS-BACKGROUND-WORK-TIMING-001.4"
      ],
      "owner": "02-show-timing",
      "setup": "Use a fixed clock and jobs in every state, with valid, missing, malformed, future and reversed times.",
      "action": "Derive timing, then render an active and a completed detail and advance the clock.",
      "expected": "Active elapsed time advances and completed duration does not. Ended and unknown jobs show only the start. Values that cannot be established are absent.",
      "check": "timing.test.ts, background-work-panel.test.tsx, and the existing summary timing case in background-work.test.tsx.",
      "surfaces": []
    },
    {
      "id": "desktop-timing",
      "ac": [
        "AC-AGENTS-BACKGROUND-WORK-TIMING-001.1",
        "AC-AGENTS-BACKGROUND-WORK-TIMING-001.2",
        "AC-AGENTS-BACKGROUND-WORK-TIMING-001.3",
        "AC-AGENTS-BACKGROUND-WORK-TIMING-001.4"
      ],
      "owner": "02-show-timing",
      "setup": "Seed a running job, a completed job lasting 3m 5s, and an ended job with start and finish times.",
      "action": "Open the overview, compare both tabs, open each job, then reload.",
      "expected": "Rows and details show the same start. The running detail advances, the completed detail shows 3m 5s before and after reload, and the ended detail shows no duration.",
      "check": "background-work-viewer.spec.ts. Inspect captures against UI-01 and UI-02.",
      "surfaces": ["desktop/overview", "desktop/detail"]
    },
    {
      "id": "narrow-localized-timing",
      "ac": ["AC-AGENTS-BACKGROUND-WORK-TIMING-001.6"],
      "owner": "02-show-timing",
      "setup": "Seed a running job with a start time and use Portuguese in the existing 180px and 200px dock cases.",
      "action": "Open the detail and use the output controls.",
      "expected": "Timing wraps inside the toolbar and every control receives its pointer action.",
      "check": "background-work-narrow-toolbar.spec.ts geometry checks and an inspected capture.",
      "surfaces": ["desktop/narrow-detail"]
    },
    {
      "id": "phone-timing",
      "ac": [
        "AC-AGENTS-BACKGROUND-WORK-TIMING-001.1",
        "AC-AGENTS-BACKGROUND-WORK-TIMING-001.2",
        "AC-AGENTS-BACKGROUND-WORK-TIMING-001.3",
        "AC-AGENTS-BACKGROUND-WORK-TIMING-001.6"
      ],
      "owner": "02-show-timing",
      "setup": "Seed a stoppable running job and a completed job with start and finish times.",
      "action": "Open Background Work from Views, tap each job, and return with Back.",
      "expected": "Phone shows the same start, elapsed time and duration as desktop with no horizontal overflow. Stop, Back and Close keep 44px targets.",
      "check": "mobile-background-work-viewer.spec.ts. Inspect captures against UI-01 and UI-03.",
      "surfaces": ["phone/overview", "phone/detail"]
    }
  ]
}
```

## Verification

The highest-risk journey is a localized running job in a 180px dock, where the
added text could push output controls out of reach.

Run from the repository root. In a fresh checkout, first run
`pnpm --dir apps install --frozen-lockfile`. After editing English copy and
translations, run `pnpm --dir apps/web run i18n:zh-hant` and
`pnpm --dir apps/web run i18n:pseudo`.

```bash
(cd apps/web && pnpm exec vitest run lib/background-work/timing.test.ts components/task/chat/background-work/background-work-panel.test.tsx components/task/chat/background-work/background-work.test.tsx)
(cd apps/web && pnpm run i18n:check && pnpm run i18n:parity)
(cd apps/web && pnpm run typecheck)
(cd apps/web && pnpm exec oxlint -c oxlint.config.mjs --deny-warnings lib/background-work components/task/chat/background-work e2e/helpers/api-client.ts e2e/tests/task)
(cd apps/backend && go test -trimpath ./internal/office/testharness)
node scripts/validate-public-docs.mjs
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/task/background-work-viewer.spec.ts tests/task/background-work-narrow-toolbar.spec.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --project mobile-chrome tests/task/mobile-background-work-viewer.spec.ts)
```

## Files likely touched

- The files listed in `inputs`.

## Dependencies

- Finishes after Task 01, so the displayed start belongs to the current run. It
  can start independently.

## Risks

- A timer above the output viewer would re-render long logs each second. Keep
  the interval inside the timing component.
- Date text depends on locale and time zone. Compare against the browser's own
  formatter or the `dateTime` attribute, not a fixed string.

## Parallelism

`sequential`

## Inputs

- [Timing rules](../../specs/agents/system-design/background-work-timing.md#timing-rules)
  and [Presentation](../../specs/agents/system-design/background-work-timing.md#presentation).
- `lib/i18n/formats.ts` and `lib/turn-duration.ts`.

## Results

Implemented on 2026-12-30. The records below are
from 2026-12-31, after the rebase. The timing and panel tests failed first because no
value was derived and no timing was rendered. The browser cases were added after
the implementation, because those unit tests already covered the missing values.

The first desktop run failed in the new test, not in the product. The test
waited for the chat after reload, but Kandev restores the open job tab in front.
The test now waits for that tab.

Playwright's pinned Chromium 149 could not be downloaded on this host. The browser
runs used the installed Chromium 159. CI uses the pinned version.

The Traditional Chinese and pseudo generators also rewrote unrelated existing
strings. Only the three new keys were kept.

```json
[
  {
    "id": "timing-rules",
    "attempt": 1,
    "revision": "ad7ed17d41e",
    "digest": "82c9515d4f7141e4c161752f665982e5c7b8954f8d227315bd4671655b472e8d",
    "observed": "Every state, missing, malformed, future and reversed times gave the specified values. The active detail advanced and the completed detail did not. 343 unit tests passed in the affected folders.",
    "evidence": [
      "~/.cache/kdev-control/runs/background-work-timing-20261231/unit.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/background-work-timing-20261231/unit.log": "54bb4301b50a4c9309643dca0413ceeb35dd9cb3cacbcdaf3db2b41a079a334d"
    },
    "verdict": "pass"
  },
  {
    "id": "desktop-timing",
    "attempt": 1,
    "revision": "ad7ed17d41e",
    "digest": "82c9515d4f7141e4c161752f665982e5c7b8954f8d227315bd4671655b472e8d",
    "observed": "Rows and details showed the same start. Elapsed time advanced without moving the output scroll position. The completed job showed 3m 5s before and after reload. The ended job showed no duration and the unknown job no timing.",
    "evidence": [
      "~/.cache/kdev-control/runs/background-work-timing-20261231/e2e-viewer.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/background-work-timing-20261231/e2e-viewer.log": "1474816cc5070564892f558b2a462cfc0bf93e55ce6f41de52a6f4823d4eab7a",
      "~/.cache/kdev-control/runs/background-work-timing-20261231/captures/desktop-history.png": "0616904b72a733c05cd454b4ff100d3209153e3b992b81cd203a384d47138f7e",
      "~/.cache/kdev-control/runs/background-work-timing-20261231/captures/desktop-completed.png": "7baa5f222f240c1a08b50833afc1105a5b45810ca1b9bf427431c36642c7335b"
    },
    "verdict": "pass",
    "review": {
      "desktop/overview": {
        "capture": "~/.cache/kdev-control/runs/background-work-timing-20261231/captures/desktop-history.png",
        "simplicity_verdict": "pass",
        "simplicity": "The start joins the existing secondary line and adds no control",
        "visual_verdict": "pass",
        "visual": "Rows keep their height. The unknown job has no gap or placeholder"
      },
      "desktop/detail": {
        "capture": "~/.cache/kdev-control/runs/background-work-timing-20261231/captures/desktop-completed.png",
        "simplicity_verdict": "pass",
        "simplicity": "Start and duration read in one line beside the status",
        "visual_verdict": "pass",
        "visual": "The timing line sits after the badges. Text and controls do not overlap or clip"
      }
    }
  },
  {
    "id": "narrow-localized-timing",
    "attempt": 1,
    "revision": "ad7ed17d41e",
    "digest": "82c9515d4f7141e4c161752f665982e5c7b8954f8d227315bd4671655b472e8d",
    "observed": "At 180px and 200px the Portuguese timing stayed inside the toolbar. Stop, auto-scroll, Clear and the command controls received their pointer actions.",
    "evidence": [
      "~/.cache/kdev-control/runs/background-work-timing-20261231/e2e-viewer.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/background-work-timing-20261231/e2e-viewer.log": "1474816cc5070564892f558b2a462cfc0bf93e55ce6f41de52a6f4823d4eab7a",
      "~/.cache/kdev-control/runs/background-work-timing-20261231/captures/narrow-pt-180.png": "fdaa7f91cc874c26af01df46fd7a833f717903a8f516e7949c545164632dc9ca"
    },
    "verdict": "pass",
    "review": {
      "desktop/narrow-detail": {
        "capture": "~/.cache/kdev-control/runs/background-work-timing-20261231/captures/narrow-pt-180.png",
        "simplicity_verdict": "pass",
        "simplicity": "Start and elapsed time take two short lines above Stop",
        "visual_verdict": "pass",
        "visual": "Timing wraps inside the 180px dock and no control is clipped"
      }
    }
  },
  {
    "id": "phone-timing",
    "attempt": 1,
    "revision": "ad7ed17d41e",
    "digest": "82c9515d4f7141e4c161752f665982e5c7b8954f8d227315bd4671655b472e8d",
    "observed": "The phone showed the same start, live elapsed time and 3m 5s duration without horizontal overflow. Stop, Back and Close measured at least 44px.",
    "evidence": [
      "~/.cache/kdev-control/runs/background-work-timing-20261231/e2e-viewer-phone.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/background-work-timing-20261231/e2e-viewer-phone.log": "7950dcb3404cb344f3dd8bfc584c6d6a88e286b83f1340b6a3175cb175a076eb",
      "~/.cache/kdev-control/runs/background-work-timing-20261231/captures/phone-rows.png": "4576cf70d5c352890fe2570f2bec9999681be6a74933e53ce7ec8f87b14b9675",
      "~/.cache/kdev-control/runs/background-work-timing-20261231/captures/phone-running.png": "24dc15478498fbf794b4341a358150c90de6dc1dfd312d6289061226ac21429a"
    },
    "verdict": "pass",
    "review": {
      "phone/overview": {
        "capture": "~/.cache/kdev-control/runs/background-work-timing-20261231/captures/phone-rows.png",
        "simplicity_verdict": "pass",
        "simplicity": "The start joins the existing secondary line of the tappable row",
        "visual_verdict": "pass",
        "visual": "The line fits beside the kind and output notice"
      },
      "phone/detail": {
        "capture": "~/.cache/kdev-control/runs/background-work-timing-20261231/captures/phone-running.png",
        "simplicity_verdict": "pass",
        "simplicity": "Timing has its own line between the status and Stop",
        "visual_verdict": "pass",
        "visual": "The line is secondary to the status and is not clipped"
      }
    }
  }
]
```
