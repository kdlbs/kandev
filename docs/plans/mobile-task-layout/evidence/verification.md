# Implementation verification

## Revision and checks

The original implementation started from `a238eeaed126` with local changes. Delivery validation now uses base `754bd756046be063af071afd2b78d68de628eb61`; each base refresh and review return is recorded below. The composer action sizing is already present in base commit `004d2389ba9e` (`fix(web): keep mobile actions compact and easy to find`); this package adds coverage for usage, viewport resize, and consecutive sending.

## Request and scope

The original request in the first session asked to improve mobile task creation, the chat input bottom row, and spacing between the List header and task list. A second original user message added the Files tree and Changes panel spacing. The current requirements and work orders record those five surfaces.

## Review correction and criteria

The reviewer session `a8229063-4c8b-494e-b1a7-5ea6377d0784` asked for specific regressions under AC-UI-MOBILE-TASK-LAYOUT-001.1, .2 and .4, plus direct AC-UI-MOBILE-TASK-LAYOUT-002.3 menu and path evidence. This correction did not change an acceptance criterion; it adds coverage for short and panned visual viewports, an overlay send before keyboard dismissal, short-screen secondary actions, and last-row menu state.

## Additional review correction on d4c254e2

The same reviewer session reported that one touch on More options at (321,291) could create a task before a choice, and that the focused prompt caret left the form body at the 419px to 420px viewport boundary. These findings refine AC-UI-MOBILE-TASK-LAYOUT-001.1 and .4 verification; the acceptance criteria remain unchanged. They replace the earlier check that verified the target geometry and menu labels without checking requests, persisted state, or caret bounds. The reviewer's repro, native event trace, screenshots and logs are in `/root/.cache/kdev-control/runs/layout-review-1797422121075/v2/`.

- `pnpm run typecheck` from `apps/web`: passed on the final implementation and E2E capture changes.
- `pnpm run lint` from `apps/web`: passed on the final implementation and E2E capture changes.
- `pnpm exec vitest run hooks/use-visual-viewport-offset.test.ts components/task/changes-panel-file-row.test.tsx components/task/changes-panel-tree.test.tsx components/task/mobile/mobile-changes-panel.test.tsx` from `apps/web`: 4 files and 41 tests passed.
- `make build-web`: passed in 1m27s. Vite reported the existing `advancedChunks` deprecation, ineffective dynamic-import, and large-chunk warnings.
- Final `pnpm run typecheck` from `apps/web`: passed after the review-specific regression additions.
- Final `pnpm run lint` from `apps/web`: passed.
- Final focused Vitest run for visual viewport, task dialog/footer, chat input, and Changes panel files: 7 files and 118 tests passed.
- Final `make build-web`: passed. Vite reported the existing `advancedChunks` deprecation, ineffective dynamic-import, and large-chunk warnings.
- `python3 scripts/list-docs.py validate`: validated 499 decisions and 2,315 specifications after the requirement and design statuses were promoted.
- `python3 scripts/lint-spec-files.py --all`: all specification files passed.
- `python3 scripts/plan.py validate docs/plans/mobile-task-layout`: validated both work orders before the final results were recorded; the final validation result is recorded below after Results are complete.
- `git diff --check`: final result is recorded below after Results are complete.
- Updated combined mobile Playwright run from `/tmp/kandev-layout-bind/apps/web`, with `CAPTURE_PR_ASSETS=true pnpm e2e:run --host --no-build --shards 1 --project mobile-chrome tests/task/mobile-task-create-composition.spec.ts tests/chat/mobile-composer-focus-after-send.spec.ts tests/task/mobile-list-saved-views.spec.ts tests/task/mobile-large-file-tree-virtualization.spec.ts tests/task/mobile-changes-panel.spec.ts tests/git/mobile-large-changes-virtualization.spec.ts`: 24 passed in 3 minutes. This run includes the 669px Changes-tree geometry check and captures both All tasks and Archived results. Node emitted nonfatal `MaxListenersExceededWarning` and `NO_COLOR`/`FORCE_COLOR` warnings.
- Review-specific Playwright rerun from `/tmp/kandev-layout-bind/apps/web` for the short/panned Create Task flow, short-screen alternate actions, chat visual-viewport overlay send, Files last-row, and Changes last-row: 4 passed in 39.7 seconds before the alternate-actions case was split into its own test. The final focused rerun of `short and panned|alternate submit actions`: 2 passed in 11.1 seconds.
- Updated desktop Playwright run from `/tmp/kandev-layout-bind/apps/web`, with `CAPTURE_PR_ASSETS=true pnpm e2e:run --host --no-build --shards 1 --project chromium tests/task/task-create-composition.spec.ts tests/task/large-file-tree-virtualization.spec.ts tests/git/large-changes-virtualization.spec.ts`: 9 passed in 1.1 minutes. The browser reported bounded Changes row windows at 50,000 entries.
- Final saved-view capture run from `/tmp/kandev-layout-bind/apps/web`, with `CAPTURE_PR_ASSETS=true pnpm e2e:run --host --no-build --shards 1 --project mobile-chrome tests/task/mobile-list-saved-views.spec.ts`: 6 passed in 1.0 minute. It emitted the same nonfatal Node listener and color-environment warnings.
- `CAPTURE_PR_ASSETS=true pnpm e2e:run --host --no-build --shards 1 --project mobile-chrome tests/task/mobile-changes-panel.spec.ts` from `/tmp/kandev-layout-bind/apps/web`: 9 passed in 1.6 minutes.
- Combined desktop Playwright run from `/tmp/kandev-layout-bind/apps/web`, with `CAPTURE_PR_ASSETS=true pnpm e2e:run --host --no-build --shards 1 --project chromium tests/task/task-create-composition.spec.ts tests/task/large-file-tree-virtualization.spec.ts tests/git/large-changes-virtualization.spec.ts`: 9 passed in 2.1 minutes. Node emitted the nonfatal `NO_COLOR`/`FORCE_COLOR` warning.

The temporary bind mount avoided Playwright project filtering on the original checkout path, which contains `on-mobile-improve`. The checked-in Playwright configuration was not changed. The capture manifests and PNGs in this directory are the browser evidence for those runs.

## UI review

- Create Task at 360x740 with Advanced expanded and the prompt focused: Cancel and Start task stay inside the visual viewport at heights 330px and 260px and at offsetTop 380px/height 330px. The body remains the scroll area, the 44px More options target remains reachable, and prompt text/focus survive viewport restoration. The case uses a simulated visualViewport and waits for dialog transitions before measuring.
- Chat composer with the layout viewport fixed at 393x727 and visualViewport simulated at 415px/offsetTop 0: the editable line, toolbar and Send remain within the visible viewport. The test sends before restoring the visual viewport, verifies focus after recovery, then types and sends a second draft. The usage row is required during the keyboard overlay; the post-send recovery check permits it to disappear with the response state.
- The earlier 520px Create Task case remains covered. Create Task at 360, 669, 767, 768, and 1280 CSS pixels retains visible actions and independent body scrolling; desktop returns to a centered dialog.
- At 360x740 with a 330px visual viewport, the short-screen check waits 450ms after one touch on More options, then confirms zero task POSTs and zero matching API tasks. It dismisses and reopens the menu, selects Create without starting agent, and verifies one POST with `state: CREATED` and `prepare_session: true`, plus exactly one matching API task.
- List saved views: the visible chip has a 44px target and at least 8px separation from the header divider and first result; edge taps select Archived and All tasks and return the expected rows. Captures include the Archived and All tasks results.
- Files at 393 and 669 CSS pixels and Changes tree at 393 and 669 CSS pixels: nested folders retain distinct indentation, 44px contiguous rows, 44px trailing menus, and the final virtualized file opens by its exact path. At the final row, Files opens and dismisses Copy path without changing selection or opening the viewer; Changes opens and dismisses Stage file without changing unstaged state. After resize/scroll, the exact final diff path is checked.
- Changes tree and list: short names align with counts, long names wrap before metadata, list directories stay below names, menus remain separate from row taps, and the last row clears review progress. The desktop file tree and Changes timeline retain their dense controls.

The screenshots show a clear task action order, one effective phone gutter in Files and Changes, readable filenames, and separated row menus. The keyboard cases use a simulated `visualViewport`; no physical phone keyboard was available in this workspace.

## Retained failed attempts and resolutions

These intermediate attempts were reported in the session history; their original runner logs were not retained, so this record preserves the observed failure and correction without presenting reconstructed output as raw logs.

- Task 01 first mobile run: 7 of 10 cases passed. The failures exposed 40px List chips and a Create Task dialog with a left edge around -115px. The phone target was raised to 44px and the dialog was made full-width below the desktop breakpoint.
- Task creation keyboard geometry was first read during the height transition (520px requested while the previous 855px rectangle was still rendered). The browser helper now waits for the transition before checking footer bounds.
- Task creation edge tap at `width - 1` hit the neighboring target. The test now taps at `width - 8` and verifies `elementFromPoint` resolves to the submit button.
- The desktop responsive check failed at exactly 768px when the dialog unmounted. The Kanban preview now keeps the board and dialog state mounted across the breakpoint; the resize helper also waits for animations. The 360/767/768/1280px cases pass.
- First lint/typecheck attempts found a file-length/complexity limit in the task-create component and an optional boolean in the file-row renderer. The pending-discard modal and browser geometry reader were extracted, and the pointer flag is normalized to a boolean. Final lint and typecheck pass.
- Task 02 first compact-row check measured a 46px row where the contract requires 44px because the phone row had an extra border. The phone row now uses a selection ring without increasing layout height.
- Task 02 alignment first compared icon and text top edges and reported a 3px baseline offset. The assertion now compares their centers; the rendered name and metadata remain on one line when they fit.
- Task 02 deep-row assertion treated natural text width as available content width after wrapping. It now checks the identity button's available width while retaining wrap and menu-boundary assertions. An earlier focused run passed 13/13; the later combined run passed 23/23, and the focused Changes panel run passed 9/9.

The reviewer reproduced an unintended task creation twice: the touch began on the More options trigger, but the menu mounted before click dispatch finished, so the click activated Create without starting agent. The initial local correction also missed caret visibility by 6.84px after the 260px transition and could not dismiss the menu with Escape. Deferring menu mount until the touch click returns prevents the opening gesture from reaching a menu item; tapping the title field dismisses the menu while keeping the dialog open. A following run passed the caret cases but failed because its test expected `start_agent: false`; the established no-agent request contract omits that field and uses `state: CREATED` and `prepare_session: true`. The final test asserts that contract and persisted API state directly.

The first focused Vitest command did not finish within six minutes and was stopped before it reported results. Re-running the same focused component coverage with one worker completed in 2.87 seconds with 23 tests; the separate viewport hook file passed 10 tests.

## Current checks for the d4c254e2 correction

- `pnpm run typecheck` from `apps/web`: passed after the current implementation and test edits.
- `pnpm run lint` from `apps/web`: passed.
- `pnpm exec vitest run components/task-create-dialog-footer.test.tsx components/task-create-dialog.test.tsx hooks/use-visual-viewport-offset.test.ts --maxWorkers=1` from `apps/web`: 2 files and 23 tests passed. `pnpm exec vitest run hooks/use-visual-viewport-offset.test.ts --maxWorkers=1`: 1 file and 10 tests passed.
- `make -C /root/.kandev/tasks/on-mobile-improve-th_x95zg05o/kandev build-web`: passed in 46.81s. Vite emitted the existing `advancedChunks` deprecation, ineffective dynamic-import, and large-chunk warnings.
- Full current mobile Create Task file: 5 tests passed, including the 450ms no-POST/API-readback check, intentional alternate submission, caret bounds at 330/260/panned/419/420, and restored focus.
- Focused review-specific mobile rerun: 2 tests passed.
- Desktop Create Task responsive suite from `/tmp/kandev-layout-bind/apps/web`: 3 tests passed at 360, 767, 768 and 1280px. The equivalent invocation from the checkout path found no tests because the checkout directory name contains `mobile`, matching the Chromium project's ignore regex; no source or Playwright config change was needed.
- Screenshots from the current mobile and desktop runs were copied into the evidence directories and the asset manifests refreshed. All keyboard sizes in these browser runs use the simulated `visualViewport`; no physical phone keyboard was available.

The first keyboard-recovery assertion measured the dialog while its restore transition was still running (bottom 777px against a 740px viewport). The final test waits for finite dialog animations before checking restored geometry; both focus and the original prompt then pass. An overlapping exploratory Playwright run also produced visualViewport timeouts; the final focused and full mobile suites were run sequentially.

Earlier session history also records a chat fixture setup correction; its exact failure text was not retained. The final combined composer test passes.


## Completion check failures and fixes

- The first final `python3 scripts/plan.py validate docs/plans/mobile-task-layout` run failed with `missing resolution`. Two retained follow-on attempts lacked their resolution fields. Those fields were added; validation then passed for both work orders.
- The first `python3 scripts/plan.py handoff docs/plans/mobile-task-layout --phase implement --base origin/main --json` run found `evidence/verification.md` and four existing captures undeclared in the changed-file set. The report is now a declared Task 01 scenario input, and the four captures are attached with SHA-256 values to the relevant passing results. The handoff is rerun after this correction.

## Package checks before the review correction

These checks passed for the earlier implementation snapshot before the new reviewer scenarios and screenshot evidence were added. The current package is revalidated after its refreshed result records below.

- `python3 scripts/plan.py validate docs/plans/mobile-task-layout`: passed; both work orders validated with result evidence.
- `python3 scripts/plan.py next docs/plans/mobile-task-layout --json`: action `complete`; both orders are `done`, `can_finish: true`, and have no evidence gaps.
- `python3 scripts/plan.py handoff docs/plans/mobile-task-layout --phase implement --base origin/main --json`: passed with action `complete`; `origin/main` resolves to the implementation base `a238eeaed126cea5fa21d28a21683375e23d9893`.
- `git diff --check`: passed after this report update.

## Final package checks after the review correction

- `python3 scripts/plan.py validate docs/plans/mobile-task-layout`: passed; both work orders validated after the review-specific results were recorded.
- `python3 scripts/plan.py next docs/plans/mobile-task-layout --json`: action `complete`; both work orders are `done`, can finish, and have no evidence gaps.
- `python3 scripts/plan.py handoff docs/plans/mobile-task-layout --phase implement --base origin/main --json`: passed with action `complete` and base `a238eeaed126cea5fa21d28a21683375e23d9893`. The current identity is included in the review handoff.
- `git diff --check`: passed after the final report and Results updates.

## Current AC-UI-MOBILE-TASK-LAYOUT-001.4 review correction

Review session `a8229063-4c8b-494e-b1a7-5ea6377d0784` reported this finding against implementation identity `8bd12f0a08130445ce1e3f16b16327729caba53805442ed66e0959ec9c025179`. At 360x740 with Advanced expanded, the prompt focused and visualViewport height set to 330px, opening More options let the delayed Ctrl+Enter tooltip cover and intercept the Plan mode choice. The menu dismissed on the choice tap and no task was created. The reviewer reproduced it after 1.2–2.5 seconds; original captures and trace evidence remain private under `/root/.cache/kdev-control/runs/layout-review-1797422121075/v3/` (`delay-0.png`, `trace-0.png`, `trace-1.png`, and `tooltip.png`).

The active acceptance criteria are unchanged. The correction closes the delayed-obstruction gap in AC-UI-MOBILE-TASK-LAYOUT-001.4. `KeyboardShortcutTooltip` now supports rendering its description without shortcut keys. On phone, valid submit actions do not expose the shortcut tooltip; disabled actions still show their disabled reason, without keys. Desktop continues to show Ctrl+Enter. The mobile browser regression waits 2.5 seconds after opening More options, checks the Plan choice center with `elementFromPoint`, and asserts zero create POSTs and zero matching API records before selection. It then deliberately selects Plan mode and asserts one request with `plan_mode: true` and one persisted task. A separate phone assertion retains the disabled reason without shortcut keys, and the desktop responsive flow verifies Ctrl+Enter.

The first run of the new delayed regression failed as expected: after the 2.5-second dwell it found two active shortcut key groups where zero were expected. After the production correction, the targeted case and the complete affected mobile and desktop suites passed. An earlier lint run found a duplicated E2E observer function and a footer over the line limit; extracting the shared request observer and simplifying the description resolution fixed both. Typecheck and lint then passed.

Current implementation checks:

- `pnpm run typecheck` from `apps/web`: passed.
- `pnpm run lint` from `apps/web`: passed.
- `pnpm exec vitest run components/task-create-dialog-footer.test.ts components/task-create-dialog.test.tsx --maxWorkers=1` from `apps/web`: 2 files, 48 tests passed.
- `make build-web`: passed. Vite emitted the existing `advancedChunks` deprecation, ineffective dynamic-import, and large-chunk warnings.
- Full mobile E2E suite from `/tmp/kandev-layout-bind/apps/web`: 26 tests passed, including Create Task short/panned/boundary caret recovery, accidental-submit prevention, delayed Plan choice hit testing, disabled reason, Plan mode API readback, chat send before keyboard dismissal, saved views, and Files/Changes last-row menu/state/path checks.
- Full desktop E2E suite from `/tmp/kandev-layout-bind/apps/web`: 9 tests passed, including responsive Create Task widths and the desktop Ctrl+Enter tooltip.
- `python3 scripts/list-docs.py validate`: passed, validating 499 decisions and 2,315 specifications.
- `python3 scripts/lint-spec-files.py --all`: passed.

The first package validation after adding the review correction reported stale scenario fingerprints for both work orders because their declared source/specification inputs had changed. The evidence records and hashes are refreshed below, then package validation, next, handoff, and `git diff --check` are rerun before returning to Review.

Phone keyboard and visualViewport behavior in these browser runs is simulated; no physical phone keyboard was available. The screenshot evidence for the corrected surfaces is in `evidence/mobile/` and `evidence/desktop/`. Phone and desktop simplicity and visual quality were reviewed separately: the phone keeps the delayed choice readable and reachable without extra keyboard hints, and desktop preserves its centered dialog and Ctrl+Enter guidance.

## Final package checks for this review return

- `python3 scripts/plan.py validate docs/plans/mobile-task-layout --json`: passed. Both work orders are done, have current fingerprints and hashes, and report no evidence gaps.
- `python3 scripts/plan.py next docs/plans/mobile-task-layout --json`: action `complete`; both work orders can finish and have no blockers.
- `python3 scripts/plan.py handoff docs/plans/mobile-task-layout --phase implement --base origin/main --json`: action `complete`; base resolves to `a238eeaed126cea5fa21d28a21683375e23d9893`. The resulting identity is returned directly to the existing review session.
- `git diff --check`: passed.
- `python3 scripts/list-docs.py validate`: passed, validating 499 decisions and 2,315 specifications.
- `python3 scripts/lint-spec-files.py --all`: passed.

## Integrated-base review return (2026-12-16)

The previous v4 review approved implementation identity `7b303370f5c86962bb3fda122f5e18a82f10ee42c98a97f9370d7f70e65929f3` against base `a238eeaed126cea5fa21d28a21683375e23d9893`. Before delivery, `origin/main` advanced 13 commits to `5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713`. This includes `681c85759b08` (`fix(web): keep the phone composer above the keyboard`), which overlaps the mobile session layout and adds visual-viewport chat clearance. The feature branch was fast-forwarded to that base and the implementation stash applied cleanly. The only overlapping source path was `apps/web/components/task/mobile/session-mobile-layout.tsx`; both the base clearance and this change's panel spacing remain present. A final fetch confirmed the base had not advanced again. The refreshed PNGs and manifests are included as work-order fingerprint inputs.

The base advance changes the reviewed snapshot and the previous identity no longer approves it. The original requirements and acceptance criteria remain unchanged. Two integration checks exposed layout details that are now corrected: the fixed Chat composer needs the same `0.5rem` bottom spacing as `MobileChatArea`'s `pb-2`, and the focused prompt needs an 8px inset from the scroll body's clipping edge. The current mobile screenshot evidence is in `evidence/mobile/`; current desktop captures are in `evidence/desktop/`.

Current checks on base `5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713`:

- `make build-web`: passed after the final source edits. Vite emitted the existing `advancedChunks` deprecation, ineffective dynamic-import, and large-chunk warnings.
- `pnpm run typecheck` from `apps/web`: passed.
- `pnpm run lint` from `apps/web`: passed.
- `pnpm exec vitest run components/task-create-dialog-footer.test.ts components/task-create-dialog.test.tsx hooks/use-visual-viewport-offset.test.ts --maxWorkers=1`: 3 files and 58 tests passed.
- Mobile E2E from `/tmp/kandev-layout-bind/apps/web`, using `E2E_PORT_OFFSET=13 CAPTURE_PR_ASSETS=true pnpm e2e:run --host --no-build --shards 1 --project mobile-chrome` with the Create Task, composer, prompt/mention, saved views, Files, Changes and Git virtualization specs: 29 passed in 3.9 minutes.
- Desktop E2E from `/tmp/kandev-layout-bind/apps/web`, using `E2E_PORT_OFFSET=13 CAPTURE_PR_ASSETS=true pnpm e2e:run --host --no-build --shards 1 --project chromium tests/task/task-create-composition.spec.ts tests/task/large-file-tree-virtualization.spec.ts tests/git/large-changes-virtualization.spec.ts`: 9 passed in 1.7 minutes.
- Current mobile and desktop screenshots and manifests were copied to this evidence package. Visual review confirms the 330px Create Task footer and focused prompt remain readable, the delayed Plan choice is unobstructed, the chat composer and Send fit above the simulated keyboard, and the final Files/Changes paths remain visible.

Retained integration attempts and resolutions:

- The first mobile E2E setup rejected stale `apps/backend/bin/kandev`. The broad backend `make build` was stopped while compiling cross-platform `agentctl` sidecars; focused `make build-kandev`, `build-mock-agent`, `build-e2e-delivery-fixture`, `build-e2e-send-now-fixture`, and `e2e-plugin-package` targets refreshed the required host artifacts. Subsequent mobile and desktop runs passed.
- The first integrated mobile suite had 28 passes and one composer failure: the overlay composer had a 9px bottom inset while the baseline was 17px. A source-only retry still failed because `--no-build` served the previous bundle. After rebuilding, the focused overlay check passed. The fixed composer now adds the matching `0.5rem` chat-area spacing.
- The next full mobile suite had 28 passes and one panned caret failure: the caret bottom was 188.84px and the body bottom was 182px. The focused case passed once in isolation; the caret margin was increased from 4px to 8px and failure geometry is now reported. The focused case and the subsequent full mobile suite passed.
- An initial desktop command from the checkout path reported `No tests found` because its `on-mobile-improve-*` path matched the Chromium project's ignore expression. Running from the repository's `/tmp/kandev-layout-bind` bind mount executed the intended suite and passed 9/9. No Playwright configuration was changed.
- A later `review-handoff.py` check against the old v4 report now returns `blocked` because its approved identity/base are stale. The refreshed implementation handoff and evidence are returned to the existing reviewer before any commit or pull request is published.

Keyboard occlusion and panning are simulated through Chromium's `visualViewport`; no physical phone keyboard was available. Mobile E2E emitted nonfatal `MaxListenersExceededWarning` and `NO_COLOR`/`FORCE_COLOR` warnings. CI and automated reviews remain pending because the materially changed base requires renewed review before opening the pull request.

## Delivery-base refresh (2026-12-16)

The independent v5 review approved implementation identity `b2bc2214776a80830c0247dcdb02ed85ef5ecd9b586096b309d2b11d165e6b6b` against `5ae8ba25ee4b8914fb07bc2baeed0b2f17af3713`. Before delivery, `origin/main` advanced to `754bd756046be063af071afd2b78d68de628eb61`. The feature branch was fast-forwarded to that base. The only overlap with local edits was `apps/web/components/task/task-files-panel.tsx`: the new base's `AgentProjectFileRoots` wrapper and the mobile panel classes are both retained. Requirements and acceptance criteria remain unchanged, but the prior review identity no longer covers the refreshed base.

Checks on base `754bd756046be063af071afd2b78d68de628eb61`:

- `make build-web`: passed.
- `pnpm run typecheck` from `apps/web`: passed.
- `pnpm run lint` from `apps/web`: passed.
- `pnpm exec vitest run components/task-create-dialog-footer.test.ts components/task-create-dialog.test.tsx hooks/use-visual-viewport-offset.test.ts --maxWorkers=1` from `apps/web`: 3 files and 58 tests passed.
- Mobile E2E: 29 passed in 5.3 minutes; the run rebuilt the backend and E2E fixtures for this base. Vite emitted its existing chunk and dynamic-import warnings; Node emitted nonfatal color-environment and listener warnings. Exact command:
  ```sh
  E2E_PORT_OFFSET=13 CAPTURE_PR_ASSETS=true scripts/run-quiet e2e --summary -- \
    pnpm --dir /tmp/kandev-layout-bind/apps/web e2e:run --host --shards 1 --project mobile-chrome \
    tests/task/mobile-task-create-composition.spec.ts \
    tests/chat/mobile-composer-focus-after-send.spec.ts \
    tests/chat/mobile-prompt-mention-composer.spec.ts \
    tests/task/mobile-list-saved-views.spec.ts \
    tests/task/mobile-large-file-tree-virtualization.spec.ts \
    tests/task/mobile-changes-panel.spec.ts \
    tests/git/mobile-large-changes-virtualization.spec.ts
  ```
- The first managed desktop E2E attempt stopped before Playwright because the Go linker could not open a cached build artifact under `/root/.cache/go-build`. The attempt is preserved at `/tmp/kandev-run.e2e.oGTfFSvg.log`; it used the same desktop command below without `--no-build`. A retry used fresh backend and fixtures from the current-base mobile run with the documented `--no-build` mode; global E2E artifact freshness checks passed. All 9 desktop Create Task, Files virtualization and Changes virtualization tests passed in 1.7 minutes. Browser observations showed bounded row windows for 50,000-file lists. Exact passing command:
  ```sh
  E2E_PORT_OFFSET=13 CAPTURE_PR_ASSETS=true scripts/run-quiet e2e --summary -- \
    pnpm --dir /tmp/kandev-layout-bind/apps/web e2e:run --host --no-build --shards 1 --project chromium \
    tests/task/task-create-composition.spec.ts \
    tests/task/large-file-tree-virtualization.spec.ts \
    tests/git/large-changes-virtualization.spec.ts
  ```
- The refreshed mobile and desktop screenshots and manifests were copied to `evidence/mobile/` and `evidence/desktop/` from those passing runs. The Files screenshots include the merged `AgentProjectFileRoots` wrapper.
- `python3 -B scripts/list-docs.py validate`: passed, validating 503 decisions and 2,334 specifications.
- `python3 -B scripts/lint-spec-files.py --all`: passed.
- `python3 -B scripts/plan.py validate docs/plans/mobile-task-layout --json`: passed with both work orders done and no evidence gaps.
- `python3 -B scripts/plan.py next docs/plans/mobile-task-layout --json`: action `complete`; both work orders can finish.
- `python3 -B scripts/plan.py handoff docs/plans/mobile-task-layout --phase implement --base origin/main --json`: action `complete`, base `754bd756046be063af071afd2b78d68de628eb61`; the fresh identity is returned to the existing review session.
- `git diff --check`: passed.

Keyboard occlusion and panning in these browser runs use a simulated `visualViewport`; no physical phone keyboard was available. CI and automated review for the delivery candidate remain pending. The fresh implementation identity is returned to the existing reviewer before any commit or pull request is published.

## v6 Files touch correction and current-base refresh (2026-12-17)

The reviewer reported a blocking AC-UI-MOBILE-TASK-LAYOUT-002.3 defect against candidate `a3343ee868c40e0b9539cfc1ae491f17d37c07547ebc98694a5c5640ab177ffb`. In mobile Chromium, after scrolling to the last file and resizing, a single center tap on its action button opened the menu during `pointerdown`; the same touch's `click` then landed on `Add to chat context`. This reproduced at 393, 360 and 320px, while 669px remained open. The independent screenshots and trace remain private under `/root/.cache/kdev-control/runs/layout-review-1797422121075/v6/` (`action-393.png`, `action-360.png`, `action-320.png`, `action-669.png`, `widths2`, `repeat`, and `post.png`). The reviewer also noted one transient caret measurement at 360x762 with a simulated 260px viewport; the settled rerun and standard 740px case passed. The caret code was not changed by this correction.

The requirement and acceptance criterion are unchanged. `FileTreeNodeTouchActions` now controls the menu's open state and defers touch opening until after the triggering click has finished. Radix continues to handle mouse and keyboard activation. The existing large-tree browser test now covers the exact last file at 393, 360, 320 and 669px, holds the open menu through a 1.2-second negative-observation window, dismisses with Escape, and checks file selection and viewer state. It opens the same menu with Enter, verifies no chat context was added before a deliberate choice, then adds the exact path once. Screenshots of the open menu at 393 and 320px are declared in the mobile evidence manifest.

Retained correction attempts:

- The pre-fix regression failed at 393px because the menu was not visible after the center tap, matching the retargeted-click finding. Log: `/tmp/kandev-run.e2e.0Yjov4VK.log`.
- The first post-fix test ordering timed out after the positive chat-context check left Chat active before the existing Files geometry assertions. Log: `/tmp/kandev-run.e2e.YyVDJ61o.log`. The geometry checks now run before switching to Chat.
- The corrected Files regression plus adjacent context, path-copy and confirmation coverage passed 6/6 in 1.5 minutes on base `754bd756046be063af071afd2b78d68de628eb61`. Log: `/tmp/kandev-run.e2e.goVlijrS.log`. Captured screenshots showed the full menu unobstructed at both 393 and 320px.
- One lint attempt found the component over the 100-line limit and a raw `waitForTimeout`. The touch handlers are now in a small hook, and the 1.2-second negative assertion uses the sanctioned `dwell` helper. Typecheck and lint pass after those changes.
- A current-base `--no-build` E2E attempt stopped before Playwright because `e2e-delivery-fixture` was older than backend sources. Log: `/tmp/kandev-run.e2e.Xg3wJMGl.log`. The Kandev and mock-agent binaries, delivery and send-now fixtures, and the plugin package were refreshed before the current-base passing runs.
- An earlier default E2E attempt ended during fixture compilation with `make: wait: No child processes`, before Playwright. Log: `/tmp/kandev-run.e2e.jPU7kz2n.log`.

Before final verification, `origin/main` advanced seven commits from `754bd756046be063af071afd2b78d68de628eb61` to `ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66`. The branch was fast-forwarded after preserving the complete local work in `stash@{0}`; applying it merged without conflict. The only overlapping file is `apps/web/components/task/changes-panel-body.tsx`: the upstream layout-key extraction and this work's mobile insets are both present in separate hunks. The base change invalidates the previous review identity; renewed review is required before publication.


## v6 current-base implementation verification (2026-12-17)

The current base is `ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66`; `origin/main` and `HEAD` match, and `origin/main` is an ancestor. The implementation and evidence were checked after the AC-UI-MOBILE-TASK-LAYOUT-002.3 reviewer correction. Requirements and acceptance criteria remain unchanged.

The touch menu now waits until the initiating touch click finishes before opening. Radix continues to handle mouse and keyboard activation. The added Files regression uses center taps at 393, 360, 320 and 669px, holds each menu open for 1.2 seconds, verifies no viewer or selected-file change, dismisses with Escape, tests Enter activation, then confirms the chat context remains empty until the explicit Add to chat action. The positive control adds the exact final path once. The 393px and 320px captures are in `evidence/mobile/mobile-large-file-tree-virtualization--mobile-files-last-menu-393.png` and `evidence/mobile/mobile-large-file-tree-virtualization--mobile-files-last-menu-320.png`; both show the full menu with all choices visible and unobstructed.

Current-base checks:

- The focused Files menu regression passed: 1 test in 29.7 seconds. Private log: `/root/.cache/kdev-control/runs/layout-review-1797422121075/v6/implementer-current-base/focused-files-menu-pass.log`.
  ```sh
  E2E_PORT_OFFSET=13 scripts/run-quiet e2e --summary -- \
    pnpm --dir apps/web e2e:run --host --no-build --shards 1 --project mobile-chrome --retries=0 \
    e2e/tests/task/mobile-large-file-tree-virtualization.spec.ts
  ```
- The complete phone suite passed 34/34 in 5.2 minutes. Its captured rerun passed 34/34 in 4.8 minutes. This covers Create Task, chat send and recovery, saved views, Files touch actions, Changes, file context, path copy and confirmations. Private logs are `mobile-suite-first-pass.log` and `mobile-suite-capture-pass.log` in the same run directory. The capture command was:
  ```sh
  E2E_PORT_OFFSET=13 CAPTURE_PR_ASSETS=true scripts/run-quiet e2e --summary -- \
    pnpm --dir /tmp/kandev-layout-bind/apps/web e2e:run --host --no-build --shards 1 --project mobile-chrome --retries=0 \
    tests/task/mobile-task-create-composition.spec.ts \
    tests/chat/mobile-composer-focus-after-send.spec.ts \
    tests/chat/mobile-prompt-mention-composer.spec.ts \
    tests/task/mobile-list-saved-views.spec.ts \
    tests/task/mobile-large-file-tree-virtualization.spec.ts \
    tests/task/mobile-changes-panel.spec.ts \
    tests/git/mobile-large-changes-virtualization.spec.ts \
    tests/task/mobile-file-tree-chat-context.spec.ts \
    tests/task/mobile-file-tree-path-copy.spec.ts \
    tests/task/mobile-file-confirmations.spec.ts
  ```
- The desktop Create Task, Files and Changes suite passed 9/9 in 1.1 minutes. Private log: `desktop-suite-pass.log` in the same run directory. The run used the temporary bind mount `/tmp/kandev-layout-bind` because the repository path contains `on-mobile`, which matches the Chromium project's mobile-only ignore pattern. The mount resolved to the same checkout and did not set `core.worktree`. Exact command:
  ```sh
  E2E_PORT_OFFSET=13 CAPTURE_PR_ASSETS=true scripts/run-quiet e2e --summary -- \
    pnpm --dir /tmp/kandev-layout-bind/apps/web e2e:run --host --no-build --shards 1 --project chromium --retries=0 \
    tests/task/task-create-composition.spec.ts \
    tests/task/large-file-tree-virtualization.spec.ts \
    tests/git/large-changes-virtualization.spec.ts
  ```
- `(cd apps/web && pnpm run typecheck)`, `(cd apps/web && pnpm run lint)`, `make build-web`, `pnpm --filter @kandev/web build:e2e`, `make -C apps/backend build-kandev build-mock-agent`, `make -C apps/backend build-e2e-delivery-fixture build-e2e-send-now-fixture`, and `make -C apps/backend e2e-plugin-package` passed on the refreshed base before these E2E runs.
- `python3 -B scripts/list-docs.py validate` passed, validating 504 decisions and 2,336 specifications; `python3 -B scripts/lint-spec-files.py --all` passed. Plan validation, `next`, implementation handoff and `git diff --check` are run after refreshing the result digests; their outputs are returned with the review handoff.

Retained current-base setup attempts:

- The first managed phone attempt stopped before Playwright because the prebuilt plugin package was older than backend source. Log: `mobile-stale-plugin-artifact-block.log`; rebuilding `make -C apps/backend e2e-plugin-package` resolved the guard.
- Two direct desktop invocations from the original checkout produced `No tests found` because its absolute path matched the configured mobile-only ignore. Logs: `desktop-path-filter-attempt-1.log` and `desktop-path-filter-attempt-2.log`. The bind-mount run then collected and passed all nine desktop cases.
- Earlier v6 red, ordering timeout, fixture build interruption and lint failures remain preserved above. No current-source failure remains.

The fresh phone and desktop screenshots are in the plan evidence folders. Keyboard occlusion and panning use browser-simulated `visualViewport`; no physical phone was available. CI and renewed reviewer approval are pending, so PR creation remains deferred. Older superseded passing attempts retain their observations and resolutions; failed attempts are unchanged, and the current passing attempts carry refreshed evidence hashes.

## v7 focused-caret settlement correction (2026-12-17)

The reviewer reported one failure in five runs of the focused-phone Create Task case against candidate `c9a94d64`. At 360x740, after changing the simulated visual viewport from 330px to 260px, the assertion read a caret bottom at 188.84px while the scroll body's clipping boundary was 182px. Their frame samples showed the pending scroll adjustment moving `scrollTop` from 0 to 49 on the following animation frame, followed by stable visible caret geometry. This is retained as a test timing failure; the evidence and exact output remain private under `/root/.cache/kdev-control/runs/layout-review-1797422121075/v7/` (`repo-output`, `exact`, `recovery`, `frames`, `probe`, `mobile`, and `metrics-d`).

The reviewer did not change an acceptance criterion. The correction replaces a single immediate geometry read after resize with `settleTaskCreateDialog`: it waits for dialog animations, then samples the dialog, body, editor, footer, scroll position, visual viewport and selection caret on animation frames until two consecutive samples differ by at most 0.25 CSS pixels. It fails after 60 frames with the last geometry. The test still asserts focus before and after the wait and keeps the original strict editor and caret clipping bounds. It does not relax the clipping threshold or accept an unsettled layout.

Current checks after the correction:

- The complete mobile Create Task spec passed 6/6 in 48.9 seconds without capture. Log: `/root/.cache/kdev-control/runs/layout-review-1797422121075/v7/implementer-return/mobile-create-full.log`.
- The exact focused case passed 5/5 without capture in 37.4 seconds. The command used port offset 22; log: `/root/.cache/kdev-control/runs/layout-review-1797422121075/v7/implementer-return/mobile-create-focus-repeat-no-capture.log`.
- The exact focused case passed 5/5 with capture in 45.8 seconds. The command used port offset 23; log: `/root/.cache/kdev-control/runs/layout-review-1797422121075/v7/implementer-return/mobile-create-focus-repeat-capture.log`. The six fresh 330px, 260px, panned, 419px, 420px and restored-state captures are in `evidence/mobile/` and its manifest. Visual inspection confirms the prompt remains visible and the footer controls remain usable.
- The shared desktop Create Task responsive spec passed 3/3 in 16.3 seconds with retries disabled. Log: `/root/.cache/kdev-control/runs/layout-review-1797422121075/v7/implementer-return/desktop-create-responsive.log`. It ran from a temporary bind mount to bypass the repository-path project filter; the mount was removed, `core.worktree` remained unset, and the original checkout status was unchanged.
- `pnpm run typecheck` and `pnpm run lint` from `apps/web`: passed after the helper change.
- The prior v6 current-base implementation still has its 34/34 mobile suite and 9/9 desktop Files/Changes suite, recorded above. The v7 correction changes only E2E geometry settling; the current full Create Task run and focused repeated runs exercise the affected path.

The focused v7 checks use Chromium's simulated `visualViewport`; no physical phone keyboard was available. Renewed reviewer approval is pending. No pull request has been created.

## v9 delivery hook correction (2026-12-17)

The first normal commit attempt was stopped by the repository hooks. Prettier formatted three files, then web lint found `TaskCreateDialogFooter` at 102 lines and reported destructured props made unused after the render branch moved. The branch selection is now in a small `SubmitAction` component, and the unused locals were removed. This keeps the same submit choices and conditions. The original failed hook output is preserved in the private v9 delivery evidence.

Checks after that correction:

- `cd apps/web && pnpm run typecheck`: passed.
- `cd apps/web && pnpm run lint`: passed.
- `make build-web`: passed. Vite reported the existing chunk-size, ineffective dynamic-import, and deprecated `advancedChunks` warnings.
- The captured mobile Chromium suite passed 34/34 with retries disabled, including chat composer recovery, List saved views, Files and Changes actions, and all six Create Task cases.
- The focused Create Task keyboard/caret case passed 1/1 with fresh captures.
- The desktop Chromium Create Task, Files, and Changes suite passed 9/9 with retries disabled.
- The fresh phone and desktop captures replaced their existing named evidence images. Selected screenshots were inspected at full size and as a contact sheet.

The keyboard viewport checks use Chromium's simulated `visualViewport`; no physical phone was available. Current command output and the first failed hook attempt are retained under `/root/.cache/kdev-control/runs/layout-review-1797422121075/v9/`.
