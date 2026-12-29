---
id: "01-follow-output"
specification_version: 1
title: "Follow output across tab switches"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-BACKGROUND-OUTPUT-001
acceptance_criteria:
  - AC-AGENTS-BACKGROUND-OUTPUT-001.1
  - AC-AGENTS-BACKGROUND-OUTPUT-001.2
  - AC-AGENTS-BACKGROUND-OUTPUT-001.3
system_design:
  - ../../specs/agents/system-design/background-work-output-view.md
---


# Task 01: Follow output across tab switches

## Summary

Keep the newest output visible while auto-scroll is on, including after the job's
tab was hidden. Keep the reading position when nothing new arrived.

## In scope

- New hook file with instant scrolling, missed-output tracking and a
  `ResizeObserver` on the scroller. Remove the hook from the panel.
- Remove the pause effect that cancelled a smooth scroll.
- Replace `pauseDuringSmoothScroll` in the paused-output helper with a check that
  resuming reaches the end and pausing again holds that position.
- Component cases and one desktop browser case.

## Out of scope

- Phone drawer, store, retention and transport changes.

## Acceptance

- Returning to a job tab that received output shows its last line, for running and
  finished jobs. Returning without new output keeps the position.
- With auto-scroll off, returning never scrolls.
- The first open still starts at the command.

## ASCII UI preview

UI-01 from the [plan](plan.md#ascii-ui-preview)
(AC-AGENTS-BACKGROUND-OUTPUT-001.2):

```text
| Search | Auto-scroll: on | Clear view |  fixed
|---------------------------------------|
| line 0199                             |  scrolls
| line 0200  <- visible on return       |
```

## Scenarios

```json
{"version":1,"inputs":["apps/web/components/task/chat/background-work/use-output-following.ts","apps/web/components/task/chat/background-work/background-work-panel.tsx","apps/web/components/task/chat/background-work/workload-output-viewer.tsx","apps/web/components/task/chat/background-work/background-work-clear-window.test.tsx","apps/web/e2e/tests/task/background-work-viewer.spec.ts","apps/web/e2e/tests/task/background-work-paused-output.helpers.ts","apps/web/e2e/tests/task/background-work-output-following.helpers.ts"],"scenarios":[{"id":"following-rules","ac":["AC-AGENTS-BACKGROUND-OUTPUT-001.1","AC-AGENTS-BACKGROUND-OUTPUT-001.2","AC-AGENTS-BACKGROUND-OUTPUT-001.3"],"owner":"01-follow-output","setup":"real panel and store with a controlled scroller height","action":"append while visible, append while hidden, return, return again without output, and return with auto-scroll off","expected":"instant scroll per append, one catch-up scroll, then no scroll","check":"background-work-clear-window.test.tsx","surfaces":[]},{"id":"tab-return","ac":["AC-AGENTS-BACKGROUND-OUTPUT-001.1","AC-AGENTS-BACKGROUND-OUTPUT-001.2","AC-AGENTS-BACKGROUND-OUTPUT-001.3"],"owner":"01-follow-output","setup":"running job with more output than fits, auto-scroll on","action":"switch to chat, append 100 lines and finish the job, return; then scroll up, switch away and back without output","expected":"the last line is inside the scroller on the first return; the position is unchanged on the second","check":"managed Playwright, chromium","surfaces":["desktop/returned"]},{"id":"paused-regression","ac":["AC-AGENTS-BACKGROUND-OUTPUT-001.3"],"owner":"01-follow-output","setup":"existing paused-output case","action":"roll the window while paused, resume, pause again","expected":"the observed line holds, resume shows the newest line, and the second pause holds that position","check":"managed Playwright, chromium","surfaces":["desktop/paused"]}]}
```

## Verification

The most likely failure is a catch-up scroll that runs before the panel has its
final height. The browser case must measure the last line against the scroller's
box, not count calls.

Run from the repository root. Before the correction, the new component and browser
cases must fail; record those failures. The second and third groups are
independent of each other.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run components/task/chat/background-work)
(cd apps/web && pnpm run typecheck && pnpm run lint)
(cd apps/web && pnpm e2e:run --host --project chromium tests/task/background-work-viewer.spec.ts -- --grep "newest job output|keeps paused job output" --retries=0)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

If Vitest reports EMFILE on file watchers, set `CHOKIDAR_USEPOLLING=true`.

## Files likely touched

- `apps/web/components/task/chat/background-work/use-output-following.ts`
- `apps/web/components/task/chat/background-work/background-work-panel.tsx`
- `apps/web/components/task/chat/background-work/background-work-clear-window.test.tsx`
- `apps/web/e2e/tests/task/background-work-viewer.spec.ts`
- `apps/web/e2e/tests/task/background-work-paused-output.helpers.ts`
- `apps/web/e2e/tests/task/background-work-output-following.helpers.ts`

## Dependencies

None.

## Risks

- `background-work-viewer.spec.ts` is already long. Put new steps in a helper file.

## Parallelism

`sequential`

## Inputs

- [Following output design](../../specs/agents/system-design/background-work-output-view.md#following-output)
- [Paused output repair](../paused-job-output/plan.md)
- The tests and measurements in issue 6439.

## Results

All three scenarios passed on the tested working tree; captures are kept in `~/.cache/kdev-control/runs/issue-6439-6441`.

```json
[{"id":"following-rules","attempt":1,"digest":"feab57afb6d64dda7d706e9c79de0fcf18c91ec98559f726924cc4819229121f","revision":"f05cdd1e91 (dirty working tree)","evidence":["~/.cache/kdev-control/runs/issue-6439-6441/vitest-background.log"],"sha256":{"~/.cache/kdev-control/runs/issue-6439-6441/vitest-background.log":"30048bb7c53db285fc5f15497142a82fced464073edc6fbe9ee96d8db664d203"},"observed":"119 background-work tests passed, including instant following and hidden-panel catch-up cases.","verdict":"pass"},{"id":"tab-return","attempt":1,"digest":"feab57afb6d64dda7d706e9c79de0fcf18c91ec98559f726924cc4819229121f","revision":"f05cdd1e91 (dirty working tree)","evidence":["~/.cache/kdev-control/runs/issue-6439-6441/e2e-background.log","~/.cache/kdev-control/runs/issue-6439-6441/issue-6439-returned.png"],"sha256":{"~/.cache/kdev-control/runs/issue-6439-6441/e2e-background.log":"9c3b2deaa75232a72fbe1376e2b1e45de065f2bd3eace18ccb453d93a55b6b6f","~/.cache/kdev-control/runs/issue-6439-6441/issue-6439-returned.png":"869c975821384f40189e3af00f9b918ea1816fc4b7608bf6614d07e644faab6a"},"observed":"Desktop Chromium case passed; returning to the job tab placed the newest line at the bottom of the scroller, with the capture showing lines through 00899.","verdict":"pass","review":{"desktop/returned":{"capture":"~/.cache/kdev-control/runs/issue-6439-6441/issue-6439-returned.png","simplicity_verdict":"pass","simplicity":"Returning to the job tab scrolls to the newest output without a new control.","visual_verdict":"pass","visual":"The newest job lines fill the output pane with the toolbar and completed status visible."}}},{"id":"paused-regression","attempt":1,"digest":"feab57afb6d64dda7d706e9c79de0fcf18c91ec98559f726924cc4819229121f","revision":"f05cdd1e91 (dirty working tree)","evidence":["~/.cache/kdev-control/runs/issue-6439-6441/e2e-background.log","~/.cache/kdev-control/runs/issue-6439-6441/issue-6439-paused.png","~/.cache/kdev-control/runs/issue-6439-6441/issue-6439-resumed.png"],"sha256":{"~/.cache/kdev-control/runs/issue-6439-6441/e2e-background.log":"9c3b2deaa75232a72fbe1376e2b1e45de065f2bd3eace18ccb453d93a55b6b6f","~/.cache/kdev-control/runs/issue-6439-6441/issue-6439-paused.png":"afbbb38225ddbc611ff1c3f98558ef016df7e0896552aaaa9c35f5f4f99306c0","~/.cache/kdev-control/runs/issue-6439-6441/issue-6439-resumed.png":"3c8d2ddd4048daf9e51aca366aa4fa28c81737c7f8bf2b9009f1f17eedcce1ab"},"observed":"Desktop Chromium case passed: pausing held the observed line while the window rolled, resuming showed the newest line, and pausing again held the settled end position.","verdict":"pass","review":{"desktop/paused":{"capture":"~/.cache/kdev-control/runs/issue-6439-6441/issue-6439-paused.png","simplicity_verdict":"pass","simplicity":"The existing Auto-scroll toggle pauses and resumes the view.","visual_verdict":"pass","visual":"Paused output stays readable at the observed line with the toggle showing off."}}},{"id":"following-rules","attempt":2,"digest":"a91b3bb7ff0606bf6751dce353a243bcde8366d05294322131ed53c383d22d48","revision":"c42bfdf368","evidence":["~/.cache/kdev-control/runs/issue-6439-6441/rebased/vitest-background.log"],"sha256":{"~/.cache/kdev-control/runs/issue-6439-6441/rebased/vitest-background.log":"7b29c7a4f9da816fba4aec5a24288106f338869fca3a5b4f538eaa4253f7db50"},"observed":"Background-work component tests passed on the rebased commit.","verdict":"pass","resolution":"Reran after the commit hook reformatted inputs and the branch was rebased on main."},{"id":"tab-return","attempt":2,"digest":"a91b3bb7ff0606bf6751dce353a243bcde8366d05294322131ed53c383d22d48","revision":"c42bfdf368","evidence":["~/.cache/kdev-control/runs/issue-6439-6441/rebased/e2e-background.log","~/.cache/kdev-control/runs/issue-6439-6441/rebased/background-work-viewer--background-work-returned-output.png"],"sha256":{"~/.cache/kdev-control/runs/issue-6439-6441/rebased/e2e-background.log":"8eae24fe361ce6e40f6a437b1d2f855ae97c43977067723ac8e156edb0fcad72","~/.cache/kdev-control/runs/issue-6439-6441/rebased/background-work-viewer--background-work-returned-output.png":"8b7d2365263a809f5407ef730881abaf3944541e5c751c80ead9fc928124718d"},"observed":"Chromium case passed: returning to the job tab showed line 00899 at the end of the scroller.","verdict":"pass","resolution":"Reran after the commit hook reformatted inputs and the branch was rebased on main.","review":{"desktop/returned":{"capture":"~/.cache/kdev-control/runs/issue-6439-6441/rebased/background-work-viewer--background-work-returned-output.png","simplicity_verdict":"pass","simplicity":"Returning to the job tab scrolls to the newest output without a new control.","visual_verdict":"pass","visual":"The newest job lines fill the output pane with the toolbar and completed status visible."}}},{"id":"paused-regression","attempt":2,"digest":"a91b3bb7ff0606bf6751dce353a243bcde8366d05294322131ed53c383d22d48","revision":"c42bfdf368","evidence":["~/.cache/kdev-control/runs/issue-6439-6441/rebased/e2e-background.log","~/.cache/kdev-control/runs/issue-6439-6441/rebased/background-work-viewer--background-work-paused-output.png","~/.cache/kdev-control/runs/issue-6439-6441/rebased/background-work-viewer--background-work-resumed-output.png"],"sha256":{"~/.cache/kdev-control/runs/issue-6439-6441/rebased/e2e-background.log":"8eae24fe361ce6e40f6a437b1d2f855ae97c43977067723ac8e156edb0fcad72","~/.cache/kdev-control/runs/issue-6439-6441/rebased/background-work-viewer--background-work-paused-output.png":"0bd71f6454e0291b779cbe5cddced5e4f6d4e4395686188d50776935b56850a5","~/.cache/kdev-control/runs/issue-6439-6441/rebased/background-work-viewer--background-work-resumed-output.png":"5f604b3af540fe9ab488d105492d4c03f92c94709b28369e2fc15b10c55b15ba"},"observed":"Chromium case passed: paused output held its line, resume showed the newest line.","verdict":"pass","resolution":"Reran after the commit hook reformatted inputs and the branch was rebased on main.","review":{"desktop/paused":{"capture":"~/.cache/kdev-control/runs/issue-6439-6441/rebased/background-work-viewer--background-work-paused-output.png","simplicity_verdict":"pass","simplicity":"The existing Auto-scroll toggle pauses and resumes the view.","visual_verdict":"pass","visual":"Paused output stays readable at the observed line with the toggle showing off."}}}]
```

