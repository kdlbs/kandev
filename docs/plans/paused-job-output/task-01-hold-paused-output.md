---
id: "01-hold-paused-output"
specification_version: 1
title: "Keep paused output in place"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-BACKGROUND-WORK-004
acceptance_criteria:
  - AC-AGENTS-BACKGROUND-WORK-004.2
  - AC-AGENTS-BACKGROUND-WORK-004.5
  - AC-AGENTS-BACKGROUND-WORK-004.6
system_design:
  - ../../specs/agents/system-design/background-work-output-view.md
---

# Task 01: Keep paused output in place

## Summary

Hold the visible job output while auto-scroll is off and append new output below
it. Return to the live window when auto-scroll is turned on.

## In scope

- The hold in `useClearedOutput`, applied after Clear and before search.
- The held truncation flag and the notice for output that cannot be appended.
- One new `task` key, `newerOutputPaused`, in all supported locales.
- Stopping a running smooth scroll when the user pauses.
- Component regressions and one desktop browser regression.
- The read-order race in the existing snapshot browser test, fixed at the user's request.

## Out of scope

- Store, backend, transport and phone drawer changes.

## Acceptance

- With a full window and auto-scroll off, appends leave the visible text and
  scroll offset unchanged. Resuming shows the latest retained output.
- Clear, search, snapshots and run changes during a pause follow the design.
- When newer output cannot be appended, the notice appears below the output.

## ASCII UI preview

UI-01 and UI-02 from the [plan](plan.md#ascii-ui-preview)
(AC-AGENTS-BACKGROUND-WORK-004.6):

```text
| Search | Auto-scroll: off | Clear view                |  fixed
|-------------------------------------------------------|
| line 4093  <- stays while the job writes              |  scrolls
| ...                                                   |
| [New output is paused. Turn auto-scroll on to see it] |  only when needed
```

## Scenarios

```json
{"version":1,"inputs":["docs/specs/agents/system-design/background-work.md","apps/web/hooks/domains/session/use-cleared-background-output.ts","apps/web/components/task/chat/background-work/background-work-panel.tsx","apps/web/components/task/chat/background-work/workload-output-viewer.tsx","apps/web/components/task/chat/background-work/background-work-clear-window.test.tsx","apps/web/lib/state/slices/session-runtime/background-output-window.ts","apps/web/e2e/tests/task/background-work-viewer.spec.ts","apps/web/e2e/tests/task/background-work-paused-output.helpers.ts","apps/web/e2e/tests/task/background-work-snapshot.helpers.ts","apps/web/src/locales/en/task.json","apps/web/src/locales/fr/task.json","apps/web/src/locales/ja/task.json","apps/web/src/locales/ko/task.json","apps/web/src/locales/pseudo/task.json","apps/web/src/locales/pt-pt/task.json","apps/web/src/locales/zh-cn/task.json","apps/web/src/locales/zh-hk/task.json","apps/web/src/locales/zh-tw/task.json"],"scenarios":[{"id":"hold-rules","ac":["AC-AGENTS-BACKGROUND-WORK-004.2","AC-AGENTS-BACKGROUND-WORK-004.5","AC-AGENTS-BACKGROUND-WORK-004.6"],"owner":"01-hold-paused-output","setup":"real panel and store with auto-scroll off","action":"append past 200 KiB and 1 MiB, clear, search, replace the snapshot, change the run and resume","expected":"text keeps its start, follows the design rules and shows each notice only when it applies","check":"background-work-clear-window.test.tsx","surfaces":[]},{"id":"paused-position","ac":["AC-AGENTS-BACKGROUND-WORK-004.6"],"owner":"01-hold-paused-output","setup":"running job with numbered lines and a full window, auto-scroll off, scrolled to the middle","action":"append 500 lines through the browser store, resume and pause again during the smooth scroll, then turn auto-scroll on","expected":"the observed line keeps its screen position, the interrupted scroll stops, then the newest line is visible","check":"managed Playwright, chromium","surfaces":["desktop/paused","desktop/resumed"]}]}
```

## Verification

The most likely failure is text that stays in the DOM but still moves on screen,
for example when the truncation notice appears. The browser case must start
without truncation, cross the limit while paused, and compare the line's
bounding box before and after.

Run from the repository root. The install command is setup. Before the
correction, the Vitest and Playwright commands are the expected failing checks;
record their failures.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run components/task/chat/background-work lib/state/slices/session-runtime/background-work-clear-window.test.ts)
(cd apps/web && pnpm e2e:run --host --project chromium tests/task/background-work-viewer.spec.ts -- --grep "keeps paused job output in place" --retries=0)
(cd apps/web && pnpm run i18n:zh-hant && pnpm run i18n:pseudo && pnpm run i18n:check)
(cd apps/web && pnpm run typecheck && pnpm run lint)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- `apps/web/hooks/domains/session/use-cleared-background-output.ts`
- `apps/web/components/task/chat/background-work/background-work-panel.tsx`
- `apps/web/components/task/chat/background-work/workload-output-viewer.tsx`
- `apps/web/components/task/chat/background-work/background-work-clear-window.test.tsx`
- `apps/web/e2e/tests/task/background-work-viewer.spec.ts` and `background-work-paused-output.helpers.ts`
- `apps/web/e2e/tests/task/background-work-snapshot.helpers.ts`
- `apps/web/src/locales/*/task.json`

## Dependencies

None.

## Risks

- The hold updates state during render. It must return the same object when
  nothing changed, including for empty output, or React will loop.
- `background-work-panel.tsx` is near the 600-line limit. Keep the rules in the hook.

## Parallelism

`sequential`

## Inputs

- [Requirement 004](../../specs/agents/requirements/background-work.md) and the
  [output view design](../../specs/agents/system-design/background-work-output-view.md#paused-output).
- [Clear-window repair](../background-work-clear-window/plan.md) for the anchor.
- The issue's patch and measurements.

## Results

The working tree on this revision contained the uncommitted change.

```json
[{"id": "hold-rules", "attempt": 1, "revision": "ff0fa7db67", "digest": "d43bb6397e167ca9ddf8fe478431c1254cb1c563eb201bfc7e4f68771cc58197", "observed": "119 tests passed, including the three cases that failed before the correction", "evidence": ["~/.cache/kdev-control/runs/paused-job-output/unit.log"], "sha256": {"~/.cache/kdev-control/runs/paused-job-output/unit.log": "73e6bc61f0573d619c20f3419ee77c328b023bb6e25226e992e10da41f3395a5"}, "verdict": "pass"}, {"id": "hold-rules", "attempt": 2, "revision": "ff0fa7db67", "digest": "fdc780ea2c66c8b77e9e90b08f7239100b26177653c0e75617f68c41b574d670", "observed": "120 tests passed, including a single append larger than the retained window", "evidence": ["~/.cache/kdev-control/runs/paused-job-output/unit.log"], "sha256": {"~/.cache/kdev-control/runs/paused-job-output/unit.log": "016d6b06322a70a58e9ae6e5dedef9afe9cfc7da9241a7ebc3ba7f372d99c0e0"}, "verdict": "pass", "resolution": "Code review found that pausing did not stop a running smooth scroll. Added the correction, its browser case and the oversized-append case, then repeated the checks"}, {"id": "paused-position", "attempt": 1, "revision": "ff0fa7db67", "digest": "d43bb6397e167ca9ddf8fe478431c1254cb1c563eb201bfc7e4f68771cc58197", "observed": "The observed line moved at most 1 px while 500 lines arrived; resuming showed the newest line. Before the correction the line moved 2880 px", "evidence": ["~/.cache/kdev-control/runs/paused-job-output/e2e-final.log", "~/.cache/kdev-control/runs/paused-job-output/e2e-red.log"], "sha256": {"~/.cache/kdev-control/runs/paused-job-output/e2e-final.log": "aa7e0439746767aa35730f8dfc15fc6f802f3f287534f668a01076fd26e5bb5e", "~/.cache/kdev-control/runs/paused-job-output/e2e-red.log": "68473d8c0667872a6779bcb9ef49079168ea910cd23ddc710e46e620f811a3d4", "~/.cache/kdev-control/runs/paused-job-output/paused.png": "e2fb43beb5c61f37978275049167e1e70eb2571d1c38e3530164a0cd4ab2aadc", "~/.cache/kdev-control/runs/paused-job-output/resumed.png": "ce5c1de9e6e25b613cb2480a2cf9c6cffc884462242406d6f0b164224f8c4107"}, "verdict": "pass", "review": {"desktop/paused": {"capture": "~/.cache/kdev-control/runs/paused-job-output/paused.png", "simplicity_verdict": "pass", "simplicity": "The existing toggle pauses the text without a new control", "visual_verdict": "pass", "visual": "Output is legible and fills the panel with no notice inserted above it"}, "desktop/resumed": {"capture": "~/.cache/kdev-control/runs/paused-job-output/resumed.png", "simplicity_verdict": "pass", "simplicity": "One click returns to the newest output", "visual_verdict": "pass", "visual": "The last line is fully visible at the bottom of the panel"}}}, {"id": "paused-position", "attempt": 2, "revision": "ff0fa7db67", "digest": "fdc780ea2c66c8b77e9e90b08f7239100b26177653c0e75617f68c41b574d670", "observed": "The line moved at most 1 px while 500 lines arrived, an interrupted smooth scroll stopped within 1 px, and resuming showed the newest line; passed in the full run and five repeats", "evidence": ["~/.cache/kdev-control/runs/paused-job-output/e2e-repeat.log", "~/.cache/kdev-control/runs/paused-job-output/e2e-smooth-red.log"], "sha256": {"~/.cache/kdev-control/runs/paused-job-output/e2e-repeat.log": "c541a256b5972c1184a3141ae27bac04c855aef52a530d4556103c949a6903ef", "~/.cache/kdev-control/runs/paused-job-output/e2e-smooth-red.log": "d9fd438dba7e52d36026ec3dbbe3277d51b4caa3dfb4f804885df0e30b973a02", "~/.cache/kdev-control/runs/paused-job-output/paused.png": "4bc63b65cdfae2ae387987ef98fc6960ef050010dd58630c9f45d56108a1ce8d", "~/.cache/kdev-control/runs/paused-job-output/resumed.png": "cfd4e96a62223cfb74df1bf57a97ea8310c499f645953bcc2bbc6acc2f015a45"}, "verdict": "pass", "review": {"desktop/paused": {"capture": "~/.cache/kdev-control/runs/paused-job-output/paused.png", "simplicity_verdict": "pass", "simplicity": "The existing toggle pauses the text without a new control", "visual_verdict": "pass", "visual": "Output is legible and fills the panel with no notice inserted above it"}, "desktop/resumed": {"capture": "~/.cache/kdev-control/runs/paused-job-output/resumed.png", "simplicity_verdict": "pass", "simplicity": "One click returns to the newest output", "visual_verdict": "pass", "visual": "The last line is fully visible at the bottom of the panel"}}, "resolution": "Code review found that pausing did not stop a running smooth scroll. Added the correction, its browser case and the oversized-append case, then repeated the checks"}, {"id": "hold-rules", "attempt": 3, "revision": "ac4278bb11", "digest": "c72a9d311445422a5e23ef1238e503d2636ac37472e9526c283b0bc99b5152a3", "observed": "120 component and store tests passed after the helper and plan fixes; no production code changed since the commit", "evidence": ["~/.cache/kdev-control/runs/paused-job-output/unit-attempt3.log"], "sha256": {"~/.cache/kdev-control/runs/paused-job-output/unit-attempt3.log": "aae056d27cd31eb7b361c06f7d250c6c75f970bc132c5a8ba2c9dbec4c414418"}, "verdict": "pass", "resolution": "Review found the order-scoped helper could hide a read during the hold; the helper and plan were corrected, so these checks were rerun on the new digest"}, {"id": "paused-position", "attempt": 3, "revision": "ac4278bb11", "digest": "c72a9d311445422a5e23ef1238e503d2636ac37472e9526c283b0bc99b5152a3", "observed": "Desktop paused case and older-snapshot case passed three repeats with the held-read assertion; a deliberate read during the hold failed that assertion, then the helper was restored", "evidence": ["~/.cache/kdev-control/runs/paused-job-output/e2e-attempt3.log", "~/.cache/kdev-control/runs/paused-job-output/negative-extra-read.log"], "sha256": {"~/.cache/kdev-control/runs/paused-job-output/e2e-attempt3.log": "f1ab756933a075e45b70ae720bdc5908a8dcb6833cd1ebb1c933580d97efd9d5", "~/.cache/kdev-control/runs/paused-job-output/negative-extra-read.log": "377d88b2f2d5e91b5717f72ac66594f2022e0819eb72388bff2c6bb09b22eae8", "~/.cache/kdev-control/runs/paused-job-output/paused.png": "4bc63b65cdfae2ae387987ef98fc6960ef050010dd58630c9f45d56108a1ce8d", "~/.cache/kdev-control/runs/paused-job-output/resumed.png": "cfd4e96a62223cfb74df1bf57a97ea8310c499f645953bcc2bbc6acc2f015a45"}, "verdict": "pass", "review": {"desktop/paused": {"capture": "~/.cache/kdev-control/runs/paused-job-output/paused.png", "simplicity_verdict": "pass", "simplicity": "The existing toggle pauses the text without a new control", "visual_verdict": "pass", "visual": "Output is legible and fills the panel with no notice inserted above it"}, "desktop/resumed": {"capture": "~/.cache/kdev-control/runs/paused-job-output/resumed.png", "simplicity_verdict": "pass", "simplicity": "One click returns to the newest output", "visual_verdict": "pass", "visual": "The last line is fully visible at the bottom of the panel"}}, "resolution": "Review found the order-scoped helper could hide a read during the hold; the helper and plan were corrected, so these checks were rerun on the new digest"}]
```
