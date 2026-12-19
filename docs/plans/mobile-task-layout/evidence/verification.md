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

## v11 composer visibility correction (2026-12-17)

The independent reviewer found a remaining AC-UI-MOBILE-TASK-LAYOUT-001.2 clip during a width and keyboard viewport transition: at 360×727 with simulated `visualViewport.height=415`, the latest response bottom settled at 155.375px while the transcript bottom was 133px. This corrects the verification boundary for the existing criterion; no acceptance requirement changed.

The panel now distinguishes transcript scroll measurements from resize measurements. While the reader was at the latest response, resize measurements reapply scroll alignment to the latest agent response after the transcript's measured geometry changes. The test waits for stable transcript and response bounds, cycles widths 360, 375, 390 and 393px with the keyboard overlay active, ending at 393px before keyboard-active submission, checks viewport/transcript/composer bounds plus center hit testing after each change, dismisses the keyboard and checks the same response again, then reopens the overlay and sends before dismissal. The response is also verified before the first resize. Captures show the latest response with the focused multiline editor and actions during the overlay, after a 415→500px resize, and after keyboard dismissal.

Fresh checks on the final local implementation:

- `pnpm --filter @kandev/web build:e2e`: passed.
- Mobile Chromium regression without capture and with capture, retries disabled: 1/1 passed in each run. Both runs exercise 360/375/390/393px width changes, 415→500→415px simulated viewport changes, response hit tests and clipping bounds, dismissal/recovery, keyboard reopen, and sending while the overlay is active.
- `pnpm run typecheck` and `pnpm run lint` from `apps/web`: passed.
- `pnpm exec vitest run components/task/chat/message-list-native-scroll.test.ts components/task/chat/message-list-shared.test.tsx --maxWorkers=1`: 2 files and 73 tests passed.
- `make build-web`: passed. Vite emitted the existing `advancedChunks` deprecation, ineffective dynamic-import, and large-chunk warnings.
- `git diff --check`: passed before the final plan/evidence refresh; rerun after digest refresh.

The first lint run after the composer correction reported the touched shared message-list type module above its 600-line limit and the scroll callback above its 100-line limit (`/root/.cache/kdev-control/runs/layout-review-1797422121075/implementer-v12-lint.log`). The new scroll options are now in `message-list-types.ts`, and target selection is a small helper; lint passes without changing the assertions. An exploratory assertion requiring a newly-generated mock-agent reply immediately after Send also failed while the mock runner was still in its Thinking/Searching phase. That check was removed because this review repro concerns the latest existing final response during composition; the retained regression still sends while the overlay is active and does not claim that a generated post-send reply has completed.

The latest response remains readable and hit-testable during Chromium mobile emulation with a simulated `visualViewport`, after keyboard dismissal, and after reopening the overlay. No physical phone keyboard was tested. The corrected candidate is returned to the existing reviewer; PR #5971 remains unchanged until renewed approval.

The previously approved Create Task, List, Files, Changes, and desktop evidence covers code paths unchanged by this transcript-only correction. Those checks are carried forward from the prior independent review; the composer regression, message-list unit tests, E2E build, typecheck, lint, and web build were rerun on this candidate.

## v13 narrow composer visibility correction (2026-12-17)

The independent reviewer in session `a8229063-4c8b-494e-b1a7-5ea6377d0784` reported a settled AC-UI-MOBILE-TASK-LAYOUT-001.2 failure on candidate `827da651`: at 360×727 with a simulated visual viewport of 415px and a two-line draft, the composer wrapped its Done control into a second row, grew to 275px, left only 28px for the transcript, and clipped the seeded final response at y=134.25–155.375. A second repro at 393×727 grew the draft to five lines and left the transcript at zero height. The reviewer asked for narrow-width regression coverage that retains response clipping and hit-test checks after settling, and evidence after keyboard dismissal. These reports refine verification of the existing criterion; no acceptance criterion changes.

The phone composer now reserves 136px for the transcript while the keyboard is docked. It keeps usage, attachment, model, More and Send in one reachable row, exposes secondary tools from More during docking, and restores the secondary toolbar row after dismissal. The regression uses the seeded final response with a two-line draft at 360px and a five-line draft at 393px, keeps the layout viewport at 727px, sets `visualViewport` to top 0/height 415, waits 1200ms for settled layout, and asserts response bounds inside the transcript and visible viewport, above the composer, plus center hit testing. It repeats these checks through width changes and after keyboard dismissal, then verifies overlay send, focus and draft recovery. Current captures are `evidence/mobile/mobile-composer-focus-after-send--keyboard-two-line-narrow-v13.png`, `...--keyboard-five-line-growth-v13.png`, `...--keyboard-overlay-v13.png`, `...--keyboard-resized-v13.png`, `...--keyboard-dismissed-response-v13.png`, `...--mobile-send-v13.png`, and `...--mobile-composer-restored-v13.png`; the manifest records their descriptions.

Fresh candidate checks:

- The mobile composer Playwright regression passed without capture at `E2E_PORT_OFFSET=29`; raw output: `/root/.cache/kdev-control/runs/layout-review-1797422121075/v13/composer-no-capture.log`.
- A repeated no-capture run passed 3/3 with retries disabled at offset 29; raw output: `/root/.cache/kdev-control/runs/layout-review-1797422121075/v13/composer-repeat-no-capture-rerun.log`. A first launch at offset 31 failed setup validation because E2E offsets must be 0–29 and did not run tests; its output is retained at `composer-repeat-no-capture.log`.
- The latest captured regression run passed 1/1 with retries disabled; raw output: `/root/.cache/kdev-control/runs/layout-review-1797422121075/v13/composer-capture.log`.
- `pnpm run typecheck`, `pnpm run lint`, the five-file focused chat Vitest run (119 tests), and `pnpm --filter @kandev/web build:e2e` passed. Logs: `typecheck.log`, `lint.log`, `chat-unit.log`, and `build-e2e.log` in the same private run directory.
- `make build-web` passed in 1m25s; Vite reported the existing large-chunk and ineffective-dynamic-import warnings. Log: `build-web.log` in the same private run directory.
- `python3 -B scripts/list-docs.py validate` passed, validating 504 decisions and 2,336 specifications. `python3 -B scripts/lint-spec-files.py --all` passed. After refreshing the result records, `python3 scripts/plan.py validate` and `next` passed with both orders complete and no evidence gaps; `handoff --phase implement` completed for all seven scenarios against base `ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66`. `git diff --check` passed after the final result refresh.

Retained v13 implementation attempts: the first 136px transcript reservation still overflowed because the two-row toolbar extended to y=436 while the keyboard-docked area ended at y=407; the phone now uses a single primary row while docked. The first geometry helper also incorrectly expected the keyboard-docked state after visual-viewport restoration; its expected-state argument now reflects the restored viewport. A post-send helper incorrectly required a nonempty secondary toolbar row after the usage indicator disappeared; it now permits an empty row when restored and still requires the docked secondary row to be absent. The first `--repeat-each=3` run from the preceding candidate was interrupted with exit 143 after two passing repetitions. A later launch with offset 31 failed before Playwright because the configured range ends at 29; rerunning at offset 29 passed three repetitions. An attempt on port offset 28 collided with a backend from another workspace and produced invalid geometry; the successful no-capture and capture reruns use free offsets. An initial typecheck exposed a missing optional scroll parameter, and the initial lint run exposed complexity/file-length limits; the parameter was made optional with a false default and small helpers were extracted, then typecheck and lint passed. No assertion was weakened to accept clipped content.

The new phone screenshots and viewport behavior use Chromium emulation with a simulated `visualViewport`; no physical phone was available. Unchanged Create Task, List, Files, Changes and desktop surfaces continue to use the independent v10/v9 review evidence. This candidate is returned for renewed independent review; delivery remains on hold until it is approved.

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

## v15 narrow composer alignment correction (2026-12-18)

The independent reviewer reported that, at 360×727 with the simulated visual viewport reduced directly to 350px, the latest response moved above the transcript. A 393px case with a five-line draft present before keyboard opening also clipped the response; a prior partial-resize run left the response outside the transcript at 350px. These reports refine verification of AC-UI-MOBILE-TASK-LAYOUT-001.2 and change no acceptance criterion.

The chat panel now snapshots whether the latest response is visible at the visual-viewport resize boundary before the keyboard-driven dock reflow. It preserves that response while the dock remains active, and releases the preservation adjustment after deliberate transcript scrolling. The response's alignment margin scales down with the available transcript height. The docked allocation keeps one editable line, the full Send row, and a nonzero transcript through the 350px case; longer drafts continue to scroll inside the editor.

The regression now checks a focused two-line draft at 360×727 with a direct 350px visual viewport, then 415→390→375→350→415px. At 393×727 it checks a five-line draft before keyboard opening, after incremental typing growth, through the same shrinking viewports, and after shrinking back to two lines. Each settled state checks focus, draft preservation, caret visibility, the latest response's full transcript and visual-viewport bounds, center hit testing, and Send geometry. It also checks keyboard dismissal, keyboard-active sending, and restored follow-up input. The final screenshots are `evidence/mobile/mobile-composer-focus-after-send--mobile-composer-direct-open-350-narrow-v15.png`, `...--mobile-composer-five-lines-before-keyboard-v15.png`, `...--mobile-composer-keyboard-overlay-v15.png`, `...--mobile-composer-keyboard-resized-v15.png`, `...--mobile-composer-dismissed-response-v15.png`, and `...--mobile-composer-restored-v15.png`; the manifest records all ten captures.

Fresh checks on this candidate:

- `scripts/run-quiet build -- make build-web`: passed. Vite emitted the existing chunk and ineffective dynamic-import warnings. Log: `/root/.cache/kdev-control/runs/layout-review-1797422121075/v16/build-web.log`.
- `pnpm run typecheck` and `pnpm run lint` from `apps/web`: passed. Logs: `typecheck.log` and `lint.log` in the same private run directory.
- The focused Vitest run for transcript resize, docked allocation, caret visibility, and visual viewport hooks passed four files and 33 tests. Log: `unit.log`.
- The mobile composer E2E passed 1/1 with capture enabled and 3/3 in a no-capture repeat with retries disabled. The repeat cases took 44.8s, 47.9s and 52.7s. Logs: `mobile-chat-capture.log` and `mobile-chat-repeat-three.log`.
- The E2E screenshots are copied into `evidence/mobile/` with a `v15` suffix. The run exercises the 360px direct-open and resize path, 393px prefilled five-line path, growth and shrink recovery, keyboard dismissal, sends, and restored composer focus.

Retained failed attempts and fixes: the first alignment attempt treated browser anchoring as a user scroll and left the response at y=94.25 above the transcript. A subsequent attempt lacked a pre-reflow visibility snapshot and left it at y=11.25 on direct opening. Both failure logs remain under `/root/.cache/kdev-control/runs/layout-review-1797422121075/v16/`. The final path captures the response before dock reflow and only releases its alignment for observed user scroll input; the focused run and three uninstrumented repetitions pass.

All keyboard sizes are simulated through Chromium's `visualViewport`; no physical phone was available. The reviewer previously identified a conflict between this candidate and the newer local main revision in `chat-input-body.tsx`. The candidate remains unchanged against its current review base while the updated evidence is returned for renewed review. No PR or branch update was made.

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

The fresh phone and desktop screenshots are in the plan evidence folders. Keyboard occlusion and panning use browser-simulated `visualViewport`; no physical phone was available. At the end of the earlier v6 implementation handoff, CI and renewed reviewer approval were pending and the PR had not been created. The PR was opened later; current delivery state is recorded at the end of this report. Older superseded passing attempts retain their observations and resolutions; failed attempts are unchanged, and the current passing attempts carry refreshed evidence hashes.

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

The focused v7 checks use Chromium's simulated `visualViewport`; no physical phone keyboard was available. At the time of this v7 review handoff, renewed reviewer approval was pending and the pull request had not yet been created.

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

## v10 Greptile P1 transcript correction (2026-12-17)

Greptile's unresolved P1 thread `PRRT_kwDOQ2-eWs7Fk27g` on PR #5971 identified that a fixed composer covered the newest response when the phone keyboard reduced the visible viewport. This review correction extends AC-UI-MOBILE-TASK-LAYOUT-001.2: if the user was at the latest response before the viewport changes, that response remains readable above the composer. The original criterion covered the editor and actions only; the narrower criterion is superseded for keyboard overlays. The decision and source are recorded in `docs/plans/mobile-task-layout/plan.md`.

The composer remains docked above the visual viewport and reserves its measured height in the footer allocation. `TaskChatPanel` tracks whether the transcript had content below the reader. When the keyboard changes viewport height or top offset and the reader was already at the latest response, it centers the last rendered agent response inside the transcript without taking focus from the editor. Readers who had scrolled above the latest response are not sent to the end.

Verification on the latest local worktree:

- `E2E_PORT_OFFSET=22 CAPTURE_PR_ASSETS=true scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --no-build --shards 1 --project mobile-chrome --retries=0 tests/chat/mobile-composer-focus-after-send.spec.ts`: passed 1/1 in 18.5 seconds. The case uses a 393x727 layout viewport, long seeded transcript, usage controls and a multiline draft. Simulated visual viewport heights 415px → 500px → 415px retain focus and keep the latest response inside the transcript clipping bounds, above the composer and inside the visible viewport. It checks center hit testing at each state, sends before dismissal, then restores, sends a second draft and verifies both messages after reload.
- The exact focused case passed 3/3 with retries disabled in 50 seconds. Private log: `/root/.cache/kdev-control/runs/layout-review-1797422121075/v9-fix/greptile-transcript/repeat-final.log`.
- `pnpm --dir apps/web run typecheck`, `pnpm --dir apps/web run lint`, and `make build-web`: passed after the measurement hook extraction.
- `python3 -B scripts/list-docs.py validate` and `python3 -B scripts/lint-spec-files.py --all`: passed after the requirement and design correction.
- Fresh captures are in `evidence/mobile/mobile-composer-focus-after-send--mobile-composer-keyboard-overlay.png`, `mobile-composer-focus-after-send--mobile-composer-keyboard-resized.png`, `mobile-composer-focus-after-send--mobile-send.png`, and `mobile-composer-focus-after-send--mobile-composer-restored.png`. The keyboard captures show the latest response above the editor and action rows; focus and send recovery are checked in the live test. The updated images were inspected at full size.

- An adjacent desktop Chromium run of `composer-focus-after-send.spec.ts` failed once when the follow-up editor still contained `second message after send` after activation. The unchanged spec then passed 3/3 repetitions with retries disabled. The failed run and repeat are retained at `/root/.cache/kdev-control/runs/layout-v10/desktop-chat-first.log` and `desktop-chat-repeat-3.log`.
  ```sh
  E2E_PORT_OFFSET=20 scripts/run-quiet e2e --summary -- \
    pnpm --dir /tmp/kandev-layout-bind/apps/web e2e:run --host --no-build --shards 1 \
    --project chromium --retries=0 tests/chat/composer-focus-after-send.spec.ts
  ```
  The repeated passing command was:
  ```sh
  E2E_PORT_OFFSET=20 scripts/run-quiet e2e --summary -- \
    pnpm --dir /tmp/kandev-layout-bind/apps/web e2e:run --host --no-build --shards 1 \
    --project chromium --retries=0 --repeat-each=3 tests/chat/composer-focus-after-send.spec.ts
  ```
  Both used a temporary bind mount to bypass the `on-mobile` Chromium project path filter. The mount was removed after the run; the checkout top-level remained unchanged and `core.worktree` stayed unset.

Correction attempts are preserved privately under `/root/.cache/kdev-control/runs/layout-review-1797422121075/v9-fix/greptile-transcript/`. The first flow spacer consumed the chat body; a measured footer placeholder alone preserved layout allocation but did not move the latest response into the shortened transcript. The first scroll-to-bottom adjustment placed the response above its clipping edge and failed hit testing. A missing `useLayoutEffect` import caused a route render error; it was added. The latest-callback polarity was corrected after the first post-import run left the response below the composer. The final change centers the rendered agent response within the transcript; the focused case and repeat run now pass with explicit clipping and hit-test assertions. One lint failure from `ChatInputArea` exceeding its 100-line limit is also retained; extracting the height observer into `useMeasuredHeight` restored the limit.

Keyboard layout uses Chromium's simulated `visualViewport`; no physical phone keyboard was available. The code, requirement and screenshots materially change the reviewed behavior. Independent review is pending before publishing these corrections to PR #5971.

## v11 WebKit dialog positioning correction (2026-12-17)

CodeRabbit thread 4962825362 on PR #5971 identified that WebKit's safe-motion rule leaves zero insets and automatic margins active while the keyboard style applies `translate: -50% 0`. The viewport style now sets `left: 50%`, `right: auto`, `bottom: auto`, and `margin: 0` with the existing top, height and translation. This keeps horizontal centering and the requested visual-viewport top together.

The focused unit assertion failed against the pre-correction helper because those four keyboard-open positioning values were absent. The negative-control output is preserved at `/root/.cache/kdev-control/runs/layout-v10/viewport-style-red.log`, `.stderr`, and `.exit`; the passing unit run is `viewport-style-green.log` in the same directory.

Checks after the correction:

- `scripts/run-quiet build -- make build-web`: passed. Log: `/tmp/kandev-run.build.cIwIzwvO.log`.
- `pnpm --dir apps/web exec vitest run components/task-create-dialog-viewport.test.ts`: passed 1/1.
- `E2E_PORT_OFFSET=21 scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --no-build --shards 1 --project mobile-chrome --retries=0 tests/task/mobile-task-create-composition.spec.ts`: passed 6/6 in 36.5 seconds. The focused-prompt case enabled the WebKit safe-motion CSS branch, simulated keyboard heights and panning, and retained strict visible dialog, footer and caret bounds. Log: `/root/.cache/kdev-control/runs/layout-v10/mobile-create-webkit-change.log`.
- `E2E_PORT_OFFSET=20 scripts/run-quiet e2e --summary -- pnpm --dir /tmp/kandev-layout-bind/apps/web e2e:run --host --no-build --shards 1 --project chromium --retries=0 tests/task/task-create-composition.spec.ts`: passed 3/3 in 14.3 seconds. The temporary bind mount bypassed the `on-mobile` project path filter and was removed. Log: `/root/.cache/kdev-control/runs/layout-v10/desktop-create-webkit-change.log`.

The phone check uses Chromium with the WebKit safe-motion CSS selector enabled and a simulated visual viewport; no physical iPhone or Safari runtime was available. Renewed independent review is required for this correction and the preceding transcript fix before publishing.

## Delivery candidate verification (2026-12-17)

This delivery pass rechecked the local PR #5971 worktree based on `69bbc29e6d2524e6ea48c930662b6bd3e187baaa`. During validation, `origin/main` advanced to `44b0ccb02b84`, including `e5055bf6611f` for the Environment panel and `44b0ccb02b84` for phone composer controls in WebKit. `git merge-tree --write-tree origin/main HEAD` completed without conflicts before the local validation fixes. The PR's current synthetic merge tree must be checked again after the delivery commit.

Current local checks:

- `pnpm --dir apps/web run typecheck`: passed.
- `pnpm --dir apps/web run lint`: passed with warnings denied.
- `pnpm --dir apps/web exec vitest run components/task-create-dialog-viewport.test.ts hooks/use-visual-viewport-offset.test.ts components/task/file-context-menu.test.tsx --reporter=dot`: 3 files, 37 tests passed. The pre-existing React `act(...)` warnings in file rename tests remain non-fatal.
- `scripts/run-quiet build -- make build-web`: passed. Vite emitted the existing chunk-size, ineffective dynamic-import, and deprecated `advancedChunks` warnings.
- `python3 scripts/list-docs.py validate`: validated 504 decisions and 2,336 specifications.
- `python3 scripts/lint-spec-files.py --all`: passed.
- `git diff --check`: passed before the final evidence update; rerun after digest refresh.

Phone and desktop browser coverage on the local worktree:

- Mobile Create Task composition passed all 7 cases, including no-submit after opening More options, delayed Plan mode hit testing, exact single-submit/API readback, short and panned keyboard viewports, and visible submit errors. The adjacent recovery test's first run exposed an overstrict assertion that required internal scrolling when the discard-confirmation actions were already visible. The helper now requires `scrollTop > 0` only when measured target bounds require scrolling; it still checks visible bounds, hit testing, zero page scroll, and a scrollable form. The recovery spec then passed 2/2.
- The phone Files last-row test passed 1/1 after replacing a 100-step Tab traversal through virtualized content with direct focus of the visible native action button followed by real Enter and Space key activation and Escape dismissal. The earlier traversal exceeded the 120-second test timeout because navigation scrolled the virtualized last row out of view. The keyboard activation assertions remain.
- The six saved-view cases passed in the same mobile run. A width-768 measurement attempt failed because the phone List surface switches to the desktop board at that breakpoint and unmounts the phone chip. The phone hit-target measurements now cover 393px and 767px; the test returns to 393px and verifies the selected view and results.
- The mobile composer-focus and Quick Chat tests passed 3/3 with the simulated keyboard open. A capture run of the Quick Chat spec passed 2/2 and added `mobile-quick-chat-idle-dot--mobile-quick-chat-keyboard.png` to the mobile evidence manifest.
- Desktop Create Task and composer-focus tests passed 4/4 from a temporary bind mount used to avoid the `on-mobile` project-path filter. An initial runner invocation used unsupported `E2E_PORT_OFFSET=31` and stopped before collecting tests; the retry used supported offset 29 and passed. The bind mount was removed afterward.

All current-source test failures were resolved and their causes are retained above. The screenshots are browser captures. Keyboard panning and overlay sizes use Chromium's simulated `visualViewport`; no physical phone or native keyboard was available. Current PR checks and independent approval of the refreshed delivery identity remain pending before publication.

Exact E2E commands for this delivery pass:

```sh
E2E_PORT_OFFSET=21 scripts/run-quiet e2e --summary -- \
  pnpm --dir apps/web e2e:run --host --no-build --shards 1 --project mobile-chrome --retries=0 \
  tests/task/mobile-task-create-composition.spec.ts \
  tests/task/mobile-task-create-recovery.spec.ts

E2E_PORT_OFFSET=21 scripts/run-quiet e2e --summary -- \
  pnpm --dir apps/web e2e:run --host --no-build --shards 1 --project mobile-chrome --retries=0 \
  tests/task/mobile-large-file-tree-virtualization.spec.ts \
  tests/task/mobile-list-saved-views.spec.ts

E2E_PORT_OFFSET=21 scripts/run-quiet e2e --summary -- \
  pnpm --dir apps/web e2e:run --host --no-build --shards 1 --project mobile-chrome --retries=0 \
  tests/task/mobile-large-file-tree-virtualization.spec.ts

E2E_PORT_OFFSET=21 scripts/run-quiet e2e --summary -- \
  pnpm --dir apps/web e2e:run --host --no-build --shards 1 --project mobile-chrome --retries=0 \
  tests/chat/mobile-composer-focus-after-send.spec.ts \
  tests/chat/mobile-quick-chat-idle-dot.spec.ts

E2E_PORT_OFFSET=21 scripts/run-quiet e2e --summary -- \
  pnpm --dir apps/web e2e:run --host --no-build --shards 1 --project mobile-chrome --retries=0 \
  tests/task/mobile-task-create-recovery.spec.ts

CAPTURE_PR_ASSETS=true E2E_PORT_OFFSET=21 scripts/run-quiet e2e --summary -- \
  pnpm --dir apps/web e2e:run --host --no-build --shards 1 --project mobile-chrome --retries=0 \
  tests/chat/mobile-quick-chat-idle-dot.spec.ts

E2E_PORT_OFFSET=29 scripts/run-quiet e2e --summary -- \
  pnpm --dir /tmp/kandev-layout-bind/apps/web e2e:run --host --no-build --shards 1 \
  --project chromium --retries=0 \
  tests/task/task-create-composition.spec.ts \
  tests/chat/composer-focus-after-send.spec.ts
```

The saved-view cases ran alongside the first large-file run: 6/6 passed while the virtualized keyboard traversal timed out. The final focused large-file rerun passed 1/1 after the test was narrowed to Enter/Space activation of the visible native action button.

## Delivery recheck after grouped review follow-ups (2026-12-17)

The CodeRabbit review's additional in-scope suggestions are implemented under the unchanged criteria: the compact submit error scrolls into view, recovery actions have an internal scroll path, Quick Chat avoids keyboard-dock translation at widths where the mobile dock is active, file menus close when their touch actions disappear, the usage setup arms its WebSocket observer before navigation, saved-view style checks cover 767px and the 768px desktop transition, and Files activation uses real keyboard input plus the shared finite-animation wait. The composer spacer and latest-response bounds cover Greptile's open P1; the normalized visual-viewport anchors cover CodeRabbit's open WebKit positioning comment. Their source and unchanged-criteria disposition are recorded in the plan's Decision history.

The first delivery rerun of the Files keyboard case plus saved-view suite retained a failed attempt. The Files case reached its 120-second limit because a visible-only `Locator.evaluate` waited while the target last row was outside the virtualized window during Tab traversal; the saved-view suite passed all 6 cases, including the 767px phone styles and 768px desktop picker state. The failure and raw runner output are preserved privately under `/root/.cache/kdev-control/runs/layout-delivery-20261217/` (`focused-mobile-regressions.raw.log` and `file-tab-traversal-failure.png`). The keyboard probe now reads `document.activeElement` directly after each real Tab key, without waiting for an unmounted row locator. Starting from the Files view opener, the test confirms Tab reaches the final row action and then exercises Enter, Space and Escape. The focused Files test passed 1/1 in 34.7 seconds with retries disabled; its runner output is `focused-file-tab-recheck.raw.log` in the same private run directory.

Fresh checks after that test correction:

- `pnpm --dir apps/web run typecheck`: passed.
- `pnpm --dir apps/web run lint`: passed with warnings denied.
- `pnpm --dir apps/web exec vitest run components/task-create-dialog-viewport.test.ts hooks/use-visual-viewport-offset.test.ts components/task/file-context-menu.test.tsx --reporter=dot`: 3 files and 37 tests passed. Existing non-fatal React `act(...)` warnings in file rename tests remain.
- `python3 -B scripts/list-docs.py validate`: passed, validating 504 decisions and 2,336 specifications.
- `python3 -B scripts/lint-spec-files.py --all`: passed.
- `scripts/run-quiet build -- make build-web`: passed. Vite emitted the existing large-chunk and ineffective-dynamic-import warnings.
- `git diff --check`: passed before this verification update and is rerun before the implementation handoff.
- Work-order digest refresh, final diff check and implementation handoff remain pending in this pass.

The live PR snapshot at 16:00 UTC still showed PR #5971 open on its historical head `69bbc29e6d2524e6ea48c930662b6bd3e187baaa`, with six failed statuses from that head and two unresolved review threads (Greptile P1 and CodeRabbit Major). Those failures and approvals are stale for the uncommitted delivery corrections; the current head has no CI run yet. The latest target branch is `origin/main` at `44b0ccb02b84937b0be629525164bd7c353fef4d`, including the independent WebKit composer sizing fix. The synthetic merge of that base with the committed historical head is clean; rerun it against the committed delivery candidate before review handoff. No new PR head will be published until the exact corrected candidate is independently approved.

## Follow-up verification after grouped review feedback (2026-12-17)

The Files focus traversal now checks native Tab order from the visible Files view-switcher, then activates the final row action with Enter and Space and dismisses it with Escape. The first version timed out while a visible-only locator waited on the virtualized final row; the direct `document.activeElement` probe removes that wait and retains the focus and activation assertions. The failure and screenshot remain in `/root/.cache/kdev-control/runs/layout-delivery-20261217/focused-mobile-regressions.raw.log` and `file-tab-traversal-failure.png`.

- The corrected Files keyboard test passed 1/1, then passed three repeated runs with retries disabled. The repeat log is `/root/.cache/kdev-control/runs/layout-delivery-20261217/focused-file-tab-repeat.raw.log`.
- The standalone mobile saved-view suite passed 6/6 in 42.8 seconds with retries disabled, including 767px phone chip styling and the 768px desktop picker transition. Log: `/root/.cache/kdev-control/runs/layout-delivery-20261217/saved-view-standalone.raw.log`.
- After these test edits, web typecheck and lint passed; focused Vitest passed 3 files and 37 tests; `make build-web` passed with the existing large-chunk and ineffective-dynamic-import warnings. Their logs are in `/root/.cache/kdev-control/runs/layout-delivery-20261217/`.
- `python3 -B scripts/list-docs.py validate` validated 504 decisions and 2,336 specifications, and `python3 -B scripts/lint-spec-files.py --all` passed before the final evidence refresh. The plan validation and diff check are rerun after refreshing their result digests.

The target `origin/main` advanced from `44b0ccb02b84937b0be629525164bd7c353fef4d` to `7e9761fcedf91cc8d2e5dfa4e009829efc49150f` (`fix(office): bind skill flags as integers`). `git merge-tree --write-tree origin/main HEAD` returned tree `6cd1f824c0ea865852348f71a536a8e8ed705521` without conflicts for the committed historical HEAD; this check is repeated against the final delivery commit. The branch has not been rebased. PR #5971 still points at its historical published commit, so its status checks and review activity do not verify these local corrections. The current candidate will be sent for renewed review before the PR is updated or pushed.

These final browser rechecks use mobile Chromium emulation. The keyboard cases simulate `visualViewport`; no physical phone was available.

## Final candidate checks before renewed review (2026-12-17)

The first current-candidate capture run passed 35/36 phone cases. Its recovery discard case failed only the assertion that the outer form's `scrollTop` must be positive. During the resize, the first status bounds were y=311–493; after the visual viewport reflow completed, the status was y=25–207 and both confirmation buttons were y=102–146 and y=154–198, fully within the 260px viewport and hit-testable. The form scroll position remained zero, and page scroll remained zero. The test had treated the pre-reflow bounds as evidence that internal scrolling was required. The initial failure and two diagnostic runs are preserved as `mobile-suite-transition-failure.raw.log`, `recovery-no-settle-diagnostic.raw.log`, and `recovery-ancestor-diagnostic.raw.log` under `/root/.cache/kdev-control/runs/layout-delivery-20261217/`.

The test now waits for two consecutive stable animation-frame samples of the dialog, form, actions, viewport, and scroll position (0.25px tolerance) before checking geometry. It still requires every action to fit the visible viewport and hit-test correctly; if settled bounds require scrolling, it still requires a positive internal form scroll position. The corrected discard case passed 3/3 with retries disabled (`recovery-settled-repeat.raw.log`), and the complete current phone suite then passed 36/36 in 6.4 minutes (`mobile-suite-capture-pass.raw.log`).

Current browser checks:

- Phone Create Task, recovery, chat composer, Quick Chat, List, Files, Changes, file context, path copy and confirmations: 36/36 passed with capture enabled and retries disabled. The run used mobile Chromium emulation.
- Desktop Create Task, Files and Changes: 9/9 passed with capture enabled and retries disabled. The temporary bind mount used to avoid this checkout path's Chromium filter was unmounted after the run; `core.worktree` remained unset. Log: `/root/.cache/kdev-control/runs/layout-delivery-20261217/desktop-suite-capture-pass.raw.log`.
- The focused Create Task keyboard/caret case passed 1/1 with captures after the full run. Its fresh 330px, 260px, panned, 419px, 420px, and restored images are in `apps/web/.pr-assets/` while preparing the PR screenshot set; the full phone manifest is privately preserved under `/root/.cache/kdev-control/runs/layout-delivery-20261217/pr-assets-mobile/`.

Final repository checks after the recovery test correction:

- `pnpm --dir apps/web run typecheck`: passed (`typecheck-final.raw.log`).
- `pnpm --dir apps/web run lint`: passed with warnings denied (`lint-final.raw.log`).
- Focused Vitest for the viewport helper, viewport positioning, and Files touch menu: 3 files, 37 tests passed. Existing non-fatal React `act(...)` warnings remain (`unit-final.raw.log`).
- `python3 -B scripts/list-docs.py validate`: passed, validating 504 decisions and 2,336 specifications (`docs-validate-final.raw.log`).
- `python3 -B scripts/lint-spec-files.py --all`: passed (`spec-lint-final.raw.log`).
- `scripts/run-quiet build -- make build-web`: passed. Vite emitted the existing large-chunk and ineffective-dynamic-import warnings (`build-web-final.raw.log`).

The latest browser captures are synthetic Chromium evidence; native phone and keyboard behavior was not tested on physical hardware.

## v12 delivery candidate and independent-review boundary (2026-12-17)

The v9 approval covers committed HEAD `69bbc29e6d2524e6ea48c930662b6bd3e187baaa` over base `ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66`, with review identity `f43e26021bdebb5e723246fed5200e916f5bb30255bfa8468a23c26c9d743adf`. The current worktree contains later local code, test, and evidence corrections, so that approval does not cover this delivery candidate. The live `main` branch is `7e9761fcedf91cc8d2e5dfa4e009829efc49150f`, confirmed by `git ls-remote` and the GitHub branches API; it advanced after the approved base. The pull request still points at the older published head. The pull-request REST response also returned `ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66` as its base SHA, so mergeability was checked directly against the live `main` ref; `git merge-tree --write-tree origin/main HEAD` completed without conflicts. The final candidate is sent for renewed review before pushing or updating the PR.

The current changes preserve the existing acceptance criteria. They add viewport recovery checks for pending task creation, retain the focused prompt caret while short-screen content reflows, reserve measured chat composer space while keeping the latest response readable during keyboard resizing, use the visual viewport for Quick Chat while the phone keyboard is docked, and clear touch-menu state when a virtualized Files row leaves the tree. The delayed Create Task options test continues to verify no request occurs on menu open and one deliberate Plan selection creates exactly once. AC-002.3 continues to check narrow-width Files menus, unchanged selection/context before a deliberate action, and the exact Changes diff path after dismissal and resize. No acceptance criterion was replaced.

The first delivery-candidate phone capture run passed 35/36 cases. The recovery-discard test read action bounds before the visual-viewport transition had settled and incorrectly required `form.scrollTop > 0`; stable geometry placed all controls inside the viewport with no page scroll and zero internal scroll. That failed output and diagnostics remain under `/root/.cache/kdev-control/runs/layout-delivery-20261217/`. The regression now samples dialog, form, controls, viewport and scroll position across consecutive stable animation frames. It retains strict visible-bound, focus and hit-test assertions and requires internal scrolling when the settled geometry actually needs it. The corrected recovery case passed 3/3 with retries disabled, followed by the full captured mobile suite at 36/36 with retries disabled.

Current delivery-candidate verification:

- Phone Create Task, recovery, chat composer, Quick Chat, saved views, Files, Changes, file context, path copy and confirmations: 36/36 passed in mobile Chromium with capture enabled and retries disabled. Raw log: `/root/.cache/kdev-control/runs/layout-delivery-20261217/mobile-suite-capture-pass.raw.log`.
- Desktop Create Task, Files and Changes: 9/9 passed in Chromium with capture enabled and retries disabled. Raw log: `/root/.cache/kdev-control/runs/layout-delivery-20261217/desktop-suite-capture-pass.raw.log`.
- Focused Create Task caret, boundary, short viewport and panning capture case: 1/1 passed. Log: `/root/.cache/kdev-control/runs/layout-delivery-20261217/create-focus-capture.raw.log`.
- Standalone saved views suite: 6/6 passed. Log: `/root/.cache/kdev-control/runs/layout-delivery-20261217/saved-view-standalone.raw.log`.
- Focused Files keyboard traversal passed 1/1 and then 3 repeated runs. Log: `/root/.cache/kdev-control/runs/layout-delivery-20261217/focused-file-tab-repeat.raw.log`.
- Web typecheck and lint passed. Focused Vitest passed 3 files and 37 tests. `make build-web` passed with existing Vite chunk-size and ineffective dynamic-import warnings. Logs: `typecheck-final.raw.log`, `lint-final.raw.log`, `unit-final.raw.log`, and `build-web-final.raw.log` in the same private run directory.
- Documentation validation passed for 504 decisions and 2,336 specifications; spec lint passed. Logs: `docs-validate-final.raw.log` and `spec-lint-final.raw.log` in the same private run directory.

The first 35/36 run, the recovery diagnostics, the corrected repeated recovery run, focused checks, and successful full-suite logs are retained. Results retain all failed and blocked attempts; redundant older passing attempts are pruned and retained attempt numbers are made consecutive. Current passing records include fresh file hashes for logs, tests, screenshots and review captures.

During the Results refresh, the first writer pass omitted YAML frontmatter because the plan reader returns only a work-order body. I restored both headers from the committed work-order metadata before validation; the requirements and status metadata were unchanged. The first implementation handoff also reported nine in-scope paths absent from the scenario input declarations. Those paths are now declared by their owning work orders, and the refreshed handoff completes with both work orders done and no evidence gaps. `git diff --check`, docs validation, spec lint, plan validation, `next`, and handoff are rerun after final hashes are in place.

The browser keyboard checks use a simulated `visualViewport` in Chromium; no physical phone was available. Mobile, desktop, responsive, caret-boundary, panning, delayed-menu, narrow Files, and Changes captures are synthetic test data. Existing checks on the historical PR head do not validate this local candidate.

## Final package checks after input and evidence refresh (2026-12-17)

- `python3 -B scripts/list-docs.py validate`: passed, 504 decisions and 2,336 specifications.
- `python3 -B scripts/lint-spec-files.py --all`: passed.
- `python3 -B scripts/plan.py validate docs/plans/mobile-task-layout --json`: action `complete`; both work orders are done with no evidence gaps.
- `python3 -B scripts/plan.py next docs/plans/mobile-task-layout --json`: action `complete`.
- `python3 -B scripts/plan.py handoff docs/plans/mobile-task-layout --phase implement --base origin/main --json`: action `complete`, both work orders and all seven scenarios included. The script reported comparison base `ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66`; the current fetched PR target is `origin/main` at `7e9761fcedf91cc8d2e5dfa4e009829efc49150f`, which is separately checked for merge conflicts before review and publication.
- `git diff --check`: passed.

The first handoff after refreshing Results rejected nine in-scope code/test/evidence paths because they were missing from the scenario contracts. The owning work orders now declare those paths; validation and the implementation handoff pass with the refreshed fingerprints and proof hashes.

## First normal commit attempt and post-format verification (2026-12-17)

The first normal commit attempt did not create a commit. Harness lint, documentation catalog validation, architecture lint, specification structure/size lint, changed-file web lint, i18n guard, E2E sleep guard and public-copy guard passed; backend Go hooks skipped because no Go files changed. The Prettier hook stopped the commit after formatting five files: the task chat panel, mobile composer E2E, Quick Chat E2E, task recovery E2E, and visual viewport unit test. The complete hook output is preserved at `/root/.cache/kdev-control/runs/layout-delivery-20261217/commit-hook-attempt1.log`.

After reviewing and staging those formatting-only changes, typecheck passed, web lint passed, and the affected viewport, dialog-position and Files touch unit tests passed 37/37. The formatted mobile composer, Quick Chat and task recovery browser cases passed 5/5 with retries disabled; raw output is `/root/.cache/kdev-control/runs/layout-delivery-20261217/post-format-focused-e2e.raw.log`. The earlier complete mobile 36/36 and desktop 9/9 runs and successful web build remain applicable because Prettier changed formatting only. The second normal commit attempt then passed the pre-commit and commit-message hooks without bypass; its full receipt is `/root/.cache/kdev-control/runs/layout-delivery-20261217/commit-hook-attempt2.log`. The initial failed attempt remains preserved separately.

## v14 correction for five-line drafts during keyboard overlay (2026-12-17)

The reviewer found that AC-UI-MOBILE-TASK-LAYOUT-001.2 still clipped the latest response at 393×727 with a simulated 415px visual viewport when a five-line draft was present before keyboard opening or grew from two lines while docked. Reducing the draft did not restore the response to the transcript. This correction retains the existing acceptance criteria and adds explicit pre-open, growth and recovery coverage.

While the phone keyboard is docked, the chat layout now reserves 96px for the transcript and bounds the composer to the remaining visible viewport. The editor field clips its contents and the ProseMirror editor scrolls internally; a caret visibility hook adjusts that scroll after typing and selection changes. Transcript resize handling captures a visible latest response before the viewport transition and restores it after nonzero geometry returns. The test verifies that the response stays inside the transcript and visual viewport, above the composer and center-hit-testable after the five-line pre-open case, each growth step, shrink recovery, width and viewport changes, and keyboard dismissal. It also checks editor focus, caret bounds, internal overflow and the Send hit target. The flow sends while the overlay is active and verifies a focused follow-up draft after restoration.

Verification on the current worktree:

- Fresh managed build plus focused Mobile Chromium E2E: 1/1 passed. Log: `/root/.cache/kdev-control/runs/layout-review-1797422121075/v14/build-and-mobile-e2e.log`.
- Focused Mobile Chromium E2E repeated three times with retries disabled and no capture: 3/3 passed. Log: `/root/.cache/kdev-control/runs/layout-review-1797422121075/v14/repeat-three-no-capture.log`.
- Mobile Chromium capture run with retries disabled: 1/1 passed. Log and capture manifest: `/root/.cache/kdev-control/runs/layout-review-1797422121075/v14/capture-e2e.log` and `capture-manifest.json`. Public captures are listed in `evidence/mobile/manifest.json` under v14 names.
- `pnpm run typecheck`: passed; `pnpm run lint`: passed with warnings denied.
- Focused chat and viewport Vitest: 3 files, 30 tests passed.
- `python3 -B scripts/plan.py validate docs/plans/mobile-task-layout --json`: action `complete`; both work orders have no evidence gaps. `python3 -B scripts/plan.py handoff docs/plans/mobile-task-layout --phase implement --base origin/main --json`: action `complete`; all changed code, tests and captures are declared and verified.
- `git diff --check`: passed. All 61 entries in the mobile evidence manifest point to existing files. The fetched `origin/main` is `a6c2b6791ab5cb43fc172650abf8a2f689d98cf9`; `git merge-tree --write-tree origin/main HEAD` completed without conflicts.
- The first targeted lint after splitting geometry measurement reported an unused duplicate `rect` helper, duplicate-function warning and complexity 20 in the geometry callback. Caret range measurement was moved into a separate browser evaluation; targeted and full lint then passed. The earlier broad lint findings from the initial implementation were also resolved by extracting helpers and splitting the overlong test.

The screenshot set includes the 393px pre-keyboard five-line draft, five-line keyboard growth, shrink back to two lines, the 360px two-line case, keyboard viewport resize, keyboard dismissal, and restored composer. These checks use Mobile Chromium emulation and a simulated `visualViewport`; no physical phone or native keyboard was available. The capture build emits existing Vite chunk-size and ineffective dynamic-import warnings.

## v17 keyboard-active response and short-viewport correction (2026-12-18)

The latest review found that a successful send while the simulated keyboard remained open could leave the new assistant response below the visible transcript. It also requested an explicit check for keyboard-active sending, API persistence, and response visibility after dismissal. The docked transcript now observes response insertion and streaming text changes and realigns its latest response while the user has not scrolled away. The regression keeps the visual viewport open through Send, checks the exact user message in the API once, then verifies a readable, hit-testable slice of the new response above the composer. After keyboard dismissal, it repeats response reachability checks and captures the restored layout. Existing cases retain strict response bounds for the seeded latest reply, full Send containment and center hit tests from 330px through 415px, prefilled and growing five-line drafts, caret recovery, shrink, resize, and focus.

Verification on the current worktree:

- Captured Mobile Chromium composer E2E passed 1/1 with retries disabled. This run checks keyboard-active Send, API readback, the latest assistant response before and after keyboard dismissal, and viewport/caret/hit geometry. Raw log: `/root/.cache/kdev-control/runs/layout-review-1797422121075/v17/captured-chat-final-response-pass.log`.
- The same Mobile Chromium E2E passed three consecutive runs with retries disabled. Raw log: `/root/.cache/kdev-control/runs/layout-review-1797422121075/v17/repeat-three-chat-after-send-pass.log`.
- Focused chat and visual-viewport Vitest passed 4 files and 34 tests. Raw log: `/root/.cache/kdev-control/runs/layout-review-1797422121075/v17/focused-vitest-final-pass.log`.
- Fresh web typecheck, lint, and `make build-web` all passed after the transcript observer change. Logs: `/root/.cache/kdev-control/runs/layout-review-1797422121075/v17/typecheck-final-pass.log`, `lint-final-pass.log`, and `build-web-final-pass.log`.
- The current source also passes a final captured 330px/350px geometry check; screenshots include keyboard-active readiness, direct narrow keyboard open, 393px keyboard open, 330px and 350px short states, keyboard-active response after sending, and the same response after dismissal. The corresponding `v17` assets and hashes are listed in `evidence/mobile/manifest.json`.

The first post-send capture exposed a real latest-response clipping case. Its raw output and screenshot are preserved privately as `post-send-response-clipping-failure.log` and `post-send-response-clipping-failure.png`. An earlier empty-editor caret assertion also failed because the cleared editor exposes a zero-size selection range; the resolved check still requires focus, full composer bounds, and Send hit testing while applying caret bounds only to nonempty drafts. Its failure remains as `post-send-empty-range-assertion-failure.log`. The final code and tests were rerun after these corrections; no failure was deleted or rewritten.

The live `origin/main` ref and remote `main` both resolve to `5c7be37b66178ccabd1a47f7455308feb98ef9f6`. An exact synthetic candidate tree containing the current tracked and untracked worktree was checked with `git merge-tree --write-tree origin/main <candidate>`; it reports a content conflict in `apps/web/components/task/chat/chat-input-body.tsx`. The raw merge output and status are preserved in `/root/.cache/kdev-control/runs/layout-review-1797422121075/v17/merge-origin-main.stdout`, `merge-origin-main.stderr`, and `merge-origin-main.status`. The candidate has not been merged or rebased. Review remains open, so this evidence is returned for renewed review before any PR update or publication. Browser keyboard checks use Mobile Chromium emulation and a simulated `visualViewport`; no physical phone was available.

Final repository checks after the v17 evidence refresh:

- `python3 -B scripts/plan.py validate docs/plans/mobile-task-layout --json`: action `complete`, both work orders done with no evidence gaps.
- `python3 -B scripts/plan.py next docs/plans/mobile-task-layout --json`: action `complete`.
- `python3 -B scripts/plan.py handoff docs/plans/mobile-task-layout --phase implement --base origin/main --json`: action `complete`; it verifies all changed code, screenshots, logs and documents are declared. Its comparison base remains `ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66`; the exact current-target merge check above is separate.
- `python3 -B scripts/list-docs.py validate`: passed, 504 decisions and 2,336 specifications.
- `python3 -B scripts/lint-spec-files.py --all`: passed.
- `git diff --check`: passed.

The first handoff after adding the v17 screenshots identified earlier untracked composer screenshots missing from the task inputs. All 61 composer screenshots in the worktree are now declared by Task 01, their result digests are refreshed, and the final handoff completes with no undeclared changes.

## v18 short keyboard viewport and active-send correction (2026-12-18)

The next review found that the Send control extended below an `overflow: hidden` editor ancestor at a 350px keyboard viewport, and that a wrapped latest reply could repeatedly change transcript scroll position. It also found that the submitted test dismissed the keyboard before its send assertion. The docked layout now reserves a 190px composer area and leaves 48px of transcript at a 350px visible bottom, 38px at 340px, and 28px at 330px. The editor shell flexes inside that allocation so the whole Send button fits its clipping ancestors. The latest reply aligns to the transcript start when its height exceeds the available space, avoiding alternating top and bottom alignment.

The regression checks Send bounds against every clipping ancestor, hit tests its center and a point 3px above the lower edge, and samples scroll position for one second at 360×727 / 350px and 393×727 / 350px. It also checks the 340px and 330px recovery states. At 350px the wrapped seeded reply fits fully above the composer. At shorter heights the test retains at least 24px of the latest reply with a successful center hit test and stable scroll; the remaining reply stays in the scrollable transcript.

The send flow first checks recovery after dismissing the simulated keyboard, then reopens it at 415px. With focus and the two-line draft restored, it checks viewport, response, composer, clipping-ancestor and Send hit geometry and submits while the keyboard remains open. API readback confirms exactly one matching message. It checks the generated reply while docked and requires the complete reply to fit above the composer after keyboard dismissal, then continues the consecutive-send and reload checks.

Verification on the current worktree:

- A fresh managed build and captured Mobile Chromium E2E passed 1/1 after the production layout correction. The initial invocation used invalid `E2E_PORT_OFFSET=30` and stopped before test discovery; the runner permits 0–29. That setup failure is preserved in `/root/.cache/kdev-control/runs/layout-review-1797422121075/v18/captured-mobile-e2e-final.log`. The corrected `E2E_PORT_OFFSET=29` run passed 1/1: `/root/.cache/kdev-control/runs/layout-review-1797422121075/v18/captured-mobile-e2e-retry.log`.
- After adding direct 350px scroll-stability checks at both widths, the captured Mobile Chromium spec passed three consecutive runs with retries disabled: `/root/.cache/kdev-control/runs/layout-review-1797422121075/v18/repeat-three-captured-mobile-e2e-final.log`.
- After tightening the post-dismissal check to require the whole latest reply inside the transcript and above the composer, the current spec passed 1/1: `/root/.cache/kdev-control/runs/layout-review-1797422121075/v18/post-dismiss-full-response-mobile-e2e.log`.
- Web typecheck, lint, and Prettier checks passed after the final test changes. Logs: `/root/.cache/kdev-control/runs/layout-review-1797422121075/v18/typecheck-final.log`, `lint-final.log`, and `prettier-final.log`.
- Focused chat and visual-viewport Vitest passed 4 files and 34 tests: `/root/.cache/kdev-control/runs/layout-review-1797422121075/v18/vitest-final.log`.
- Captures in `evidence/mobile/manifest.json` show the direct 350px narrow case, 330px and 350px wide states, keyboard-open pre-send, the response after keyboard-active send, and the complete response after dismissal. The response is fully visible after dismissal; with the keyboard open, the visible slice is hit-testable and remaining text can be reached by scrolling.

The first E2E helper revision used an unbounded timer and lint rejected it under `e2e-sleeps`. The sampler now uses the repository's `dwell` helper; that lint failure remains preserved at `/root/.cache/kdev-control/runs/layout-review-1797422121075/v18/lint-raw-sleep-failure.log`. The first package validation reported stale result digests after the evidence manifest and verification input changed; its output is preserved at `/root/.cache/kdev-control/runs/layout-review-1797422121075/v18/validate-before-refresh.log`. Appending revalidation records then exceeded the Results parser's 65,536-byte limit. Superseded passing records were pruned and retained attempt numbers made consecutive; every failed and blocked attempt remains. A later validation identified an empty `git diff --check` output and hashes for overwritten validator logs as invalid proof, so those outputs were removed from the evidence set. The oversized-Results and missing-proof failures are preserved at `/root/.cache/kdev-control/runs/layout-review-1797422121075/v18/results-oversized-validation.log` and `validate-missing-proof.log`.

No acceptance criterion changed. The Create Task, List, Files, and Changes implementation and their prior passing evidence were not modified in this correction. The existing candidate was kept unrebased during review as requested. Browser keyboard checks use Mobile Chromium with a simulated `visualViewport`; no physical phone or native keyboard was available.

## v19 oversized-response alignment correction (2026-12-18)

The reviewer reported continuous transcript movement for responses taller than the docked transcript, both at 360×727 with a 350px visual viewport and after sending a five-line prompt at 393×727 with a 415px viewport. The two resize paths selected opposite edges for oversized content: the docked alignment effect pinned the response top while viewport preservation could align its bottom. They now use one shared correction rule. Oversized responses pin to the transcript top; shorter responses keep their existing edge spacing in the dock effect and preserve their prior edge alignment during viewport resize.

The browser regression now checks a 63.375px seeded response in 48px of transcript at 360×727 / 350px, then checks the 169px generated response in 96px of transcript after keyboard-active send at 393×727 / 415px. At each state it verifies the response is taller than the transcript and samples `scrollTop`, response top and bottom 30 times over 1.45 seconds after settling. The readable portion remains hit-testable; full response visibility is asserted after keyboard dismissal.

Verification on the current worktree:

- The new resize unit regression first failed against the existing bottom-alignment behavior (`scrollTop` 1600 instead of the expected top-aligned 1550). A first shared-helper version changed short-response resize spacing by 8px; that failure is preserved and corrected by using zero edge margin for resize preservation. Final focused Vitest passed 20 tests across `transcript-viewport-resize.test.ts` and `transcript-response-alignment.test.ts`. Logs: `/root/.cache/kdev-control/runs/layout-review-1797422121075/v19/resize-red.log` and the final Vitest run in the current check records.
- The first browser assertion tried to require full containment for the 63.375px reply in a 48px transcript and failed at 393×727 / 350px. That was an invalid expectation for the oversized case; the regression now asserts a readable hit-testable portion and stable bounds while preserving strict full containment wherever the response fits. The attempt remains at `/root/.cache/kdev-control/runs/layout-review-1797422121075/v19/e2e-red.log`.
- A fresh managed build and Mobile Chromium test passed 1/1 after the production change: `/root/.cache/kdev-control/runs/layout-review-1797422121075/v19/e2e-fixed.log`. The final captured Mobile Chromium run passed 1/1 and measured zero movement in every required sample: `/root/.cache/kdev-control/runs/layout-review-1797422121075/v19/e2e-captured-final.log`. At 360×727 / 350px the response top and bottom stayed at 104.25px and 167.625px, with `scrollTop` 2269 across 30 samples. After send, the 169px response stayed at 104.25px–273.25px with `scrollTop` 2626 across 30 samples.
- Captured screenshots for the direct 350px opening and keyboard-active response after send are listed in `evidence/mobile/manifest.json` under v19 names. Other existing keyboard, send persistence, and dismissal checks remain in the same captured flow.

No acceptance criterion changed. The checks use Mobile Chromium and a simulated `visualViewport`; no physical phone or native keyboard was available. Review remains open for the refreshed candidate.

## v19 final verification refresh (2026-12-18)

After the final test-helper refactor, the exact current mobile spec passed again with retries disabled. The direct 360×727 / 350px state held a 63.375px reply at y104.25–167.625 in a 48px transcript with `scrollTop` fixed at 2269 for all 30 samples. The reviewer later instrumented the submitted v19/v20 send flow and measured both keyboard-active-ready-to-send and keyboard-active-after-send at 360×727 / 415px. Those older runner logs did not record `layoutWidth`; the earlier attribution of the generated reply at 393×727 was unsupported. The stable response coordinates and 30-sample result remain valid for 360px. The separate panning regression used 393px. At 340px and 330px, the seeded reply remained taller than the transcript while its top and scroll position stayed fixed; its visible portion remained reachable and hit-testable.

The final current-source checks passed:

- `pnpm e2e:run --host --no-build --shards 1 --project mobile-chrome tests/chat/mobile-composer-focus-after-send.spec.ts -- --grep 'fits usage'`: 1/1 passed. Log: `/root/.cache/kdev-control/runs/layout-review-1797422121075/v19/e2e-refactor-no-capture.log`.
- `pnpm run lint`: passed with warnings denied. Log: `/root/.cache/kdev-control/runs/layout-review-1797422121075/v19/full-lint-refactor-final.log`.
- `pnpm run typecheck`: passed. Log: `/root/.cache/kdev-control/runs/layout-review-1797422121075/v19/typecheck-refactor-final.log`.
- Focused chat and visual-viewport Vitest: 4 files, 38 tests passed. Log: `/root/.cache/kdev-control/runs/layout-review-1797422121075/v19/focused-vitest-refactor-final.log`.
- Prettier check passed for the changed production, unit-test, and E2E files. Log: `/root/.cache/kdev-control/runs/layout-review-1797422121075/v19/prettier-refactor-final.log`.

The fresh managed build and captured browser run remain recorded in `/root/.cache/kdev-control/runs/layout-review-1797422121075/v19/e2e-fixed.log` and `e2e-captured-final.log`; production code did not change during this final test-only refactor. The earlier alignment assertion and lint attempts remain preserved in the same v19 directory. The captured v19 screenshots in the mobile evidence manifest use the same production code. Browser keyboard checks use Mobile Chromium with a simulated `visualViewport`; no physical phone or native keyboard was available.

## v20 panned keyboard visible-top correction (2026-12-18)

The independent reviewer found that a panned keyboard viewport could leave the latest response above the visible top edge: at 393×727, changing the simulated viewport from `offsetTop=0/height=415` to `offsetTop=210/height=350` left the transcript at y104–200 and the response at y171.25–192.375. The first local panned browser assertion and allocation unit tests reproduced that failure; their output remains at `/root/.cache/kdev-control/runs/layout-review-1797422121075/v20/pan-e2e-red.log` and `docked-layout-red.log`.

The docked allocation now reserves transcript space at both the visible top and bottom. The panel retains the base transcript top separately from the applied top reservation, moves transcript content below a panned visible top, and removes that reservation when the viewport returns. The new browser case checks a focused two-line draft and latest response at 393×727 through the 415px overlay, the 210px/350px panned viewport, return to 0px/415px, and keyboard dismissal. It verifies the response bounds and hit target, editor focus and draft, and Send center/lower-edge hit targets against clipping ancestors and the visible viewport. Captures are `evidence/mobile/mobile-composer-focus-after-send--mobile-composer-keyboard-panned-v20.png` and `...--mobile-composer-keyboard-pan-recovered-v20.png`.

Verification on the current worktree:

- A managed E2E build and focused panning regression passed 1/1 in Mobile Chromium. Log: `/root/.cache/kdev-control/runs/layout-review-1797422121075/v20/pan-e2e-managed-final.log`.
- The full captured Mobile Chromium spec passed 2/2 with retries disabled. The submitted send flow was measured by the reviewer at 360×727/415px for both keyboard-active-ready-to-send and keyboard-active-after-send; the v20 runner log did not contain `layoutWidth`, so its earlier 393px label was not supported. The separate panning/recovery case ran at 393×727 and passed. Log: `/root/.cache/kdev-control/runs/layout-review-1797422121075/v20/full-mobile-captured-final.log`; independent measurement: `/root/.cache/kdev-control/runs/layout-review-1797422121075/v20-review/mobile`.
- Final focused Vitest passed 6 files and 45 tests with the panning regression and all affected chat/visual-viewport helpers: `pnpm exec vitest run components/task/chat/chat-input-area-docked-layout.test.ts components/task/chat/transcript-viewport-resize.test.ts components/task/chat/transcript-response-alignment.test.ts components/task/chat/use-chat-scroll-motion.test.tsx components/task/chat/use-composer-caret-visibility.test.ts hooks/use-visual-viewport-offset.test.ts --maxWorkers=1`. Log: `/root/.cache/kdev-control/runs/layout-review-1797422121075/v20/unit-final-v20.log`. The earlier 5-file/42-test run is also retained at `unit-final2.log`.
- Final web lint, typecheck, and targeted Prettier checks passed. Commands: `pnpm run lint`, `pnpm run typecheck`, and `pnpm exec prettier --check components/task/chat/chat-input-area-docked-layout.ts components/task/chat/chat-input-area-docked-layout.test.ts components/task/task-chat-panel.tsx e2e/tests/chat/mobile-composer-focus-after-send.spec.ts`. Logs: `/root/.cache/kdev-control/runs/layout-review-1797422121075/v20/lint-final-v20.log`, `typecheck-final-v20.log`, and `prettier-final-v20.log`.
- `python3 -B scripts/list-docs.py validate` passed, validating 504 decisions and 2,336 specifications; `python3 -B scripts/lint-spec-files.py --all` passed. Logs: `/root/.cache/kdev-control/runs/layout-review-1797422121075/v20/docs-validate-final-v20.log` and `spec-lint-final-v20.log`.

The panned composition keeps the latest response, editing field and Send control in the visible viewport without adding another control or competing layout. Simplicity and visual review pass: the same transcript/composer grouping remains clear while panned and after recovery. The keyboard and panning use Chromium `visualViewport` simulation; no physical phone was available. No acceptance criterion changed, and review remains open.

The first v20 Results refresh exceeded the plan parser limit at 75,856 characters; the writer output is preserved at `/root/.cache/kdev-control/runs/layout-review-1797422121075/v20/results-oversized-after-panning.log`. Duplicate proof references from superseded passing attempts were compacted while retaining every failed attempt and the current passing evidence.

The first `git diff --check` found an extra blank line at end of this report; the finding is preserved in `/root/.cache/kdev-control/runs/layout-review-1797422121075/v20/git-diff-check-red.log`. The trailing blank line was removed before the final package checks.

The first final implementation handoff listed three previously captured v18 phone images as undeclared inputs. Its report is preserved at `/root/.cache/kdev-control/runs/layout-review-1797422121075/v20/handoff-final-v20.json`. Those direct-open, keyboard-active-send, and short-height screenshots are now declared by Task 01; the scenario fingerprints and proof hashes are refreshed before retrying the handoff.

## v21 panning recheck and 393px keyboard-active send evidence (2026-12-18)

The independent report at `/root/.cache/kdev-control/runs/layout-review-1797422121075/v19-review/review.md` describes candidate `e06373fd` and the response clipping after panning to `offsetTop=210px/height=350px`. That report is preserved. The current worktree at `827da651` includes the visible-top reservation and a settled browser regression for 393×727, direct 415px keyboard opening, panning to 210px/350px, return to 0px/415px, and keyboard dismissal. The captured current Mobile Chromium spec passed both cases, including panned response bounds/hit testing, focus, draft and complete Send checks. The panned and recovered screenshots are the v20 captures listed in the mobile evidence manifest; production layout code is unchanged in this v21 test/evidence refresh.

The reviewer measured the submitted v20 send flow at 360×727/415px, despite its report claiming 393px; the independent readback is preserved at `/root/.cache/kdev-control/runs/layout-review-1797422121075/v20-review/mobile`. A width guard first failed with expected 393 and received 360; the red log is `/root/.cache/kdev-control/runs/layout-review-1797422121075/v21/width-red.log`. The v21 correction made the width loop end at 393px and asserted 393 after sending, and its captured log confirmed the post-send width. However, that run did not independently assert or record the ready-to-send viewport. The v22 test now explicitly requires 393×727 and `visualViewport offsetTop=0/height=415` before tapping Send, samples stability at that state, then repeats width and viewport checks after sending. It records both ready-to-send and after-send measurements; the exact metrics and captures follow below.

Current-worktree checks passed:

- Captured Mobile Chromium: 2/2 tests passed with retries disabled. The log includes viewport measurements and the panning/recovery case: `/root/.cache/kdev-control/runs/layout-review-1797422121075/v21/mobile-captured-final.log`.
- Focused Vitest: 6 files, 45 tests passed: `/root/.cache/kdev-control/runs/layout-review-1797422121075/v21/unit-final.log`.
- `pnpm run typecheck` and `pnpm run lint` passed: `/root/.cache/kdev-control/runs/layout-review-1797422121075/v21/typecheck-final-rerun.log` and `lint-final.log`.
- Targeted Prettier passed: `/root/.cache/kdev-control/runs/layout-review-1797422121075/v21/prettier-final-corrected.log`. The first invocation used the wrong helper-file path and exited 2 before checking that file; its log is retained at `prettier-final.log`, and the corrected invocation includes the helper under `e2e/tests/chat/`.

The acceptance criteria are unchanged. Keyboard and panning checks use Mobile Chromium with a simulated `visualViewport`; no physical phone or native keyboard was available. This evidence is not an independent review approval; the review remains open.

## v22 explicit 393px ready-to-send width evidence (2026-12-18)

The first captured v22 run adds an explicit `innerWidth=393` and `innerHeight=727` assertion in the keyboard-active ready-to-send callback, alongside `visualViewport offsetTop=0/height=415`. It records 30 stationary transcript samples before Send and again after the generated reply. Both measurements report 393×727 / 415px: ready-to-send response y112.25–175.625, transcript height 96px, `scrollTop=2261`; after-send response y104.25–231, transcript height 96px, `scrollTop=2614`. Each state remained fixed across all 30 samples. The full captured Mobile Chromium spec passed 2/2 with retries disabled; its separate 393px panning/recovery case passed. Log: `/root/.cache/kdev-control/runs/layout-review-1797422121075/v22/mobile-captured-pre-send-width.log`.

Four captures from that exact run are in the manifest: ready-to-send, after-send, panned and panning recovery, all at 393 CSS pixels. The ready-to-send and after-send screenshots are each 1081×1999 pixels at DPR 2.75. This closes the width evidence gap for the v22 candidate. The next section records the integrated run and refreshed captures.

## v23 integrated compact-context and keyboard-docking verification (2026-12-18)

Fetched `origin/main` at `5c7be37b66178ccabd1a47f7455308feb98ef9f6` and merged it in commit `022294239df329fb2bec565ba019709a3dabe396`. The merge parent is the fetched target tip. The `chat-input-body.tsx` conflict combined the upstream compact-context editor sizing and `.composer-editor-field:has(~ .phone-composer-toolbar)` CSS with the keyboard-docked flex allocation. The obsolete `.composer-editor-shell` class sizing was removed, and `getChatInputEditorShellStyle` now keeps compact context at its configured minimum height when undocked while using the available flex height while keyboard docked. Its three state cases are covered by `chat-input-body-classes.test.ts`.

The final captured Mobile Chromium run passed 2/2 with retries disabled. Before keyboard-active send it explicitly asserts 393×727 and simulated `visualViewport offsetTop=0/height=415`, then samples the transcript for 30 stationary frames. The ready-to-send reply bounds were y112.25–175.625 with a 96px transcript and `scrollTop=2261`. After Send, the generated response was y104.25–231 with a 96px transcript and `scrollTop=2614`; bounds and scroll position remained unchanged in all 30 samples. After keyboard dismissal the completed response remained visible and the composer was reachable; the panned 393×727 recovery case also passed with reply bounds/hit testing, focused draft, and complete Send checks. Log: `/root/.cache/kdev-control/runs/layout-review-1797422121075/v23/mobile-integrated-captured-final.log`.

The nine refreshed v23 screenshots are declared in `evidence/mobile/manifest.json`; eight are 1081×1999 pixels and the direct-open-350-narrow capture is 990×1999, all at DPR 2.75. They cover ready-to-send, keyboard-active after-send, after dismissal, panned/recovered, direct narrow opening, five-line growth, short-height controls, and restored layout. The upstream compact-context WebKit regression passed 1/1 with `--no-build`, checking usage-row sizing and full toolbar containment. Log: `/root/.cache/kdev-control/runs/layout-review-1797422121075/v23/compact-webkit-integrated.log`.

The integrated phone task suite passed 28/28 across Create Task, chat, saved Views, Files and Changes. The desktop counterparts passed 9/9. Logs: `/root/.cache/kdev-control/runs/layout-review-1797422121075/v23/mobile-scope-integrated.log` and `desktop-scope-integrated.log`. The desktop project initially discovered zero tests because the workspace path contains `on-mobile-`; a temporary local test-filter anchor was used for the run, then the config was restored with no diff. The failed discovery is retained at `/root/.cache/kdev-control/runs/layout-review-1797422121075/v23/desktop-scope-selection-red.log`.

Final focused Vitest passed 7 files, including all three compact/docked style states: `pnpm exec vitest run components/task/chat/chat-input-body-classes.test.ts components/task/chat/chat-input-area-docked-layout.test.ts components/task/chat/transcript-viewport-resize.test.ts components/task/chat/transcript-response-alignment.test.ts components/task/chat/use-chat-scroll-motion.test.tsx components/task/chat/use-composer-caret-visibility.test.ts hooks/use-visual-viewport-offset.test.ts --maxWorkers=1`. `pnpm run typecheck`, `pnpm run lint`, and Prettier on all changed TypeScript files passed. Logs: `/root/.cache/kdev-control/runs/layout-review-1797422121075/v23/focused-vitest-integrated-final.log`, `typecheck-integrated-final.log`, `lint-integrated-final.log`, and `prettier-integrated-final.log`. Initial formatting findings are retained at `/root/.cache/kdev-control/runs/layout-review-1797422121075/v23/prettier-integrated-red.log`; both files were formatted and the final check passed. The first captured build exited before tests because offset 31 exceeded the runner limit; its log is `/root/.cache/kdev-control/runs/layout-review-1797422121075/v23/mobile-integrated-offset-red.log`. The valid-offset retry passed.

Exact commands from `apps/web`: `CAPTURE_PR_ASSETS=true E2E_PORT_OFFSET=27 pnpm e2e:run --no-build --host --shards 1 --project mobile-chrome tests/chat/mobile-composer-focus-after-send.spec.ts -- --retries=0`; `E2E_PORT_OFFSET=28 pnpm e2e:run --no-build --host --shards 1 --project mobile-chrome tests/task/mobile-task-create-composition.spec.ts tests/chat/mobile-composer-focus-after-send.spec.ts tests/task/mobile-list-saved-views.spec.ts tests/task/mobile-large-file-tree-virtualization.spec.ts tests/task/mobile-changes-panel.spec.ts tests/git/mobile-large-changes-virtualization.spec.ts -- --retries=0`; `E2E_PORT_OFFSET=29 pnpm e2e:run --no-build --host --shards 1 --project chromium tests/task/task-create-composition.spec.ts tests/task/large-file-tree-virtualization.spec.ts tests/git/large-changes-virtualization.spec.ts -- --retries=0` (with the temporary anchored `testIgnore` filter described above); and `E2E_PORT_OFFSET=27 pnpm e2e:run --no-build --host --shards 1 --project mobile-chrome tests/chat/mobile-composer-webkit.spec.ts -- --retries=0`.

The current review remains open. Browser keyboard behavior is simulated with Chromium `visualViewport`; no physical phone or native keyboard was available.

## v25 current-base integration and CI timeout correction (2026-12-18)

The target branch advanced from `3044a5a369ead91bd3e58923c4125f862b760a8e` to `0de00412633f682714f61958c9a2930b00ab9be3`. The updated branch merges that target in `86162a094487`; the merge check found one conflict in `use-chat-scroll-motion.test.tsx`. Resolution retains both the mobile keyboard-resize assertion and upstream inspection-pause test. The changed scroll hook gained a small follow-motion helper to remain below its lint limit. Its first lint pass reported two unused bindings; those bindings were removed before the final clean lint run.

PR run `50268483937`, attempt 2, again timed out in required E2E shard 19/28 at the existing 120-second limit. The timeout occurred after the same composer test had run its full visual-viewport matrix and sent/reloaded two messages. The test is now split into a layout-matrix case and a separate keyboard-active send/persistence case. No timeout was increased and no acceptance assertion was removed. The CI test and trace artifacts are preserved in `/root/.cache/kdev-control/runs/layout-delivery-20261218/ci-test-results-19.zip`, `ci-blob-report-19.zip`, `ci-normal-19-3-report.zip`, and `ci-composer-error-context.md`.

The first 29-test integrated mobile run passed 28 tests and failed the active-send check because it required full containment of a generated 105.625px reply in a 96px transcript. That is not the keyboard-open contract: an oversized response must remain stable and hit-testable where visible, with its full text reachable after keyboard dismissal. The failure is retained in `mobile-regression-integrated.log`. The regression now sends with the keyboard open, then seeds a deterministic 237.25px latest reply in the 96px transcript, checks its visible portion and hit target, and samples scroll position and bounds 30 times. After dismissal it checks the complete reply, focus, follow-up send and reload persistence.

Current integrated-source checks:

- The full composer file passed 3/3 with retries disabled in Mobile Chromium after the correction: `/root/.cache/kdev-control/runs/layout-delivery-20261218/mobile-composer-final-integrated.log`. The active-send sample at 393x727 / offsetTop 0 / height 415 kept `scrollTop=2825` and response bounds y103.5–340.75 unchanged across all 30 samples; response height was 237.25px and transcript height 96px. The focused case passed separately with the same oversized response: `mobile-active-send-oversized-final.log`.
- The broader 29-test mobile task suite passed 28 other cases, including all Create Task, saved Views, Files and Changes scenarios. Its sole failure was the superseded full-containment assertion described above; the full corrected composer file passed separately. Log: `mobile-regression-integrated.log`.
- The desktop Create Task, Files and Changes suite passed 9/9 with retries disabled: `desktop-regression-integrated.log`. A temporary filename-anchored Playwright filter avoided matching the workspace directory name; the config was restored after the run.
- Focused chat and visual-viewport Vitest passed 7 files and 49 tests: `/root/.cache/kdev-control/runs/layout-delivery-20261218/vitest-current-final.log`.
- Web typecheck and full lint passed: `typecheck-current-final.log` and `lint-current-final-confirmed.log`. Prettier passed for the merged scroll hook, its test and the mobile composer spec: `prettier-current-final.log`.
- The fresh managed E2E build completed before the focused composer run. Later changes affected only E2E assertions; the final focused runs used `--no-build` against the same production sources.

Two desktop-run setup attempts exited before test discovery: the first temporary filter edit expected one match but found two browser-project patterns, and the next invocation ran `pnpm` from the repository root where no package manifest exists. Both left the Playwright config restored. The third attempt anchored the Chromium and WebKit filters to file names, ran from `apps/web`, passed 9/9, and restored the config. The E2E timeout from PR CI and the broad-suite assertion failure above are separate test failures and remain preserved.

The v23 capture dimensions remain accurately summarized: the direct-open narrow capture is 990px wide at DPR 2.75, and the other eight v23 captures are 1081px wide. No product acceptance criterion changed. The new base and regression evidence need a fresh independent review before push. Keyboard and pan behavior use Chromium `visualViewport` simulation; no physical phone or native keyboard was available.

The first staged diff check found an extra blank line at the end of this report; the failed check is preserved at `/root/.cache/kdev-control/runs/layout-review-1797422121075/v23/git-diff-check-final-red.log`. The trailing blank line was removed, and the staged diff check passed on retry.

The first post-correction plan validation found Task 01 Results exceeded the 65,536-character parser limit after appending the revalidation attempts; the failure is preserved at `/root/.cache/kdev-control/runs/layout-review-1797422121075/v23/plan-validate-oversize-red.json`. The work order retains every failed attempt, revision, digest, proof hash, capture, and review verdict. Repeated successful-result prose and duplicate capture references were compacted; the full measurements remain in this report and the linked run logs.

## v24 CI failure correction and final local checks (2026-12-18)

The first PR CI run on `11a3616df745a53900fb0fc023719b336650ffec` failed E2E shards 12/28, 19/28, and 9/28. It also failed the E2E aggregate. The desktop workflow-option case exposed the desktop Create Task dialog clipping its popover; `task-create-dialog.tsx` now restores `overflow-visible` from the `md` breakpoint while retaining mobile clipping. The exact scrolling case then passed, and `task-create-workflow-step-previews.spec.ts` passed 3/3. The other shard failures were the prompt-composer check comparing a pre-keyboard 17px inset with the docked 9px inset, plus three unrelated cases under shard load. The prompt test now checks the behavior contract—composer fits and Send is reachable—without requiring an identical pixel inset; its exact case and complete spec passed 1/1 and 3/3. The long mobile composer case, sidebar automation indicator case, desktop agent-goal case, and plugin grouping case each passed isolated local reruns; the full mobile composer file passed 2/2. Current fresh logs from the focused runs are in the local test runner output and the prior CI job logs are retained at `/tmp/kandev-e2e-shard12.zip`, `/tmp/kandev-pr-5971-shard9`, `/tmp/kandev-pr-5971-shard19`, `/tmp/pr-job-154995052095.log`, `/tmp/pr-job-154995052059.log`, and `/tmp/pr-job-154995051985.log`.

The same PR run's preview deployment failed while creating a temporary archive under `/tmp` (`Permission denied`); this was a runner filesystem failure, not an application test. It is recorded at `/tmp/kandev-run.gh-run.eP2OnXy4.log`. All these CI results are for the previous head and must be replaced by fresh checks on the reviewed and pushed candidate.

The final local checks for this correction passed: E2E production build, `pnpm run typecheck`, `pnpm run lint`, targeted Prettier, E2E sleep lint, task creation E2E 7/7, prompt-composer E2E 3/3, workflow-preview E2E 3/3, and mobile composer focus/recovery E2E 2/2. The source change is limited to the desktop dialog overflow breakpoint; the prompt-composer change removes an obsolete pixel-equality assertion and retains bounds and hit-target checks. `git diff --check` passed. The previous v23 review does not cover these changes; the candidate needs renewed independent review before push.

The optional verification-map maintenance run is not green because the repository inventory reports missing `panel:environment`; its aggregate smoke also found no Chromium tests for its current filtered route, while its three matched mobile journeys passed. `node --test scripts/kdev-control.test.mjs` passed 13/15; the two maintenance tests stop on the same inventory drift before reaching their intended dirty-checkout and smoke-error branches. The private smoke report is `/root/.cache/kdev-control/runs/run-MN0CwC/summary.json`. The mapping is unrelated to the mobile layout change, so it was left unchanged and remains a repository verification limitation.

The v23 integrated review remains valid evidence for unchanged mobile behavior only. This correction was tested with Mobile and Desktop Chromium; keyboard changes use simulated `visualViewport`, not a physical phone or native keyboard. The next verification must use the final pushed head and include the required CI and automated reviews.

## v26 latest-main integration and affected checks (2026-12-18)

Fetched `origin/main` through `f37f1d925c501c3b1dd8cc0cafdf76f120c045a0` after it advanced from `0de00412633f682714f61958c9a2930b00ab9be3`. The feature branch now includes merge commit `15d94308250fbc0ec04a682b7d62db5bfd49a7d7` with the latest target. The pre-merge tree check returned exit 0. Merge hooks passed, including Conventional Commit, harness lint, architecture lint, and public-copy checks. This target adds task submission error mapping and localized folder-only deletion behavior; its changes do not modify the Chat, Files, or Changes surfaces.

The independent approval for pushed PR head `a5ea56c13b19f801b87b5074ab6b1825396b2bae` is bound to base `5c7be37b66178ccabd1a47f7455308feb98ef9f6` and identity `72e060e5cd17d5c238a1ce6ed0573a5c74150dc605952ea79cc3e9ddeea9aee4`. It does not cover this later main merge, the composer test correction, or the refreshed work orders. The integrated candidate is awaiting a fresh independent review. The live PR's required E2E run failed on the previous head's shard timeout; the Preview Environment check failed while creating a temporary archive under `/tmp`. The locally split composer cases and corrected keyboard-open assertions pass below; the preview failure remains an infrastructure failure to retry on a pushed revision.

A fresh managed E2E build completed after the latest merge. The first mobile Create Task invocation used invalid `E2E_PORT_OFFSET=30`; the runner correctly rejected the value because the valid range is 0–29 before discovering tests. The failed command and output are preserved in `/root/.cache/kdev-control/runs/layout-delivery-20261218/mobile-task-create-after-main-merge.log`. Reusing that completed build at offset 29 passed the full mobile Create Task file 7/7, including short-screen errors, unintended-submit protection, delayed Plan choice, and persisted task checks. Log: `/root/.cache/kdev-control/runs/layout-delivery-20261218/mobile-task-create-after-main-merge-offset29.log`.

The desktop Create Task file passed 3/3 at offset 28. A temporary filename-anchored `testIgnore` pattern avoided the workspace path's `on-mobile-` segment; the Playwright config was restored afterward. Log: `/root/.cache/kdev-control/runs/layout-delivery-20261218/desktop-task-create-after-main-merge.log`.

On the same built artifacts, the final mobile composer file passed 3/3 at offset 26, and saved Views passed 6/6 at offset 25. The keyboard-active send retained a stable scroll position across 30 samples at 393×727 with a simulated visual viewport of top 0/height 415; the generated response was 237.25px tall in a 96px transcript and remained reachable until dismissal. Panning, recovery, follow-up send, and reload persistence passed. Logs: `/root/.cache/kdev-control/runs/layout-delivery-20261218/mobile-composer-after-main-merge.log` and `mobile-saved-views-after-main-merge.log`. The saved-view run emitted Node listener-count warnings but all tests passed.

The first post-update `git diff --check` reported the extra blank line at EOF; trimming it made the retry pass. Focused submission, workspace error-copy, and viewport-style Vitest passed 54 tests across three files: `/root/.cache/kdev-control/runs/layout-delivery-20261218/vitest-main-merge-create-final.log`. Earlier current-base integrated mobile/desktop Files and Changes checks, composer behavior, typecheck, lint, and formatting remain recorded above; the latest target commit changed none of those product surfaces. Keyboard and pan behavior use simulated Chromium `visualViewport`; no physical phone or native keyboard was available.

## v27 latest-main integration and affected checks (2026-12-18)

Fetched `origin/main` at `f38f26d97a8edcdc6c5dca45cbafd852865f7c65` and merged it in `7639fbf8dafd`. The merge completed without conflicts. This target adds task-plan implementation routing and updates its panel and workflow tests; the mobile composer, Files, Changes and saved-view implementation files are unchanged. The integrated identity before this documentation refresh was `318df1c222add27376c9a6507feca9a120c96deb820659c718a627f8eeac0941`.

The mobile Create Task E2E suite passed 7/7 with retries disabled from a fresh managed build, including the settled keyboard form, no request when opening More options, delayed Plan hit testing and a single intentional Plan selection. Log: `/root/.cache/kdev-control/runs/layout-delivery-20261218/mobile-task-create-after-main-f38.log`.

The mobile composer E2E suite passed 3/3 with retries disabled on the same build. It covered a 360×727 short keyboard state, 393×727 with a 415px simulated viewport, a 350px direct-open viewport, growth/recovery, panning/recovery, keyboard-active Send and persistence. The oversized response after Send remained at y104.375–341.625 in a 96px transcript, with `scrollTop=2695` unchanged across 30 samples. Log: `/root/.cache/kdev-control/runs/layout-delivery-20261218/mobile-composer-after-main-f38.log`.

The mobile saved Views suite passed 6/6. The Node runner emitted its existing `MaxListenersExceededWarning` messages; no test failed. Log: `/root/.cache/kdev-control/runs/layout-delivery-20261218/mobile-saved-views-after-main-f38.log`. Desktop Create Task passed 3/3 with retries disabled: `/root/.cache/kdev-control/runs/layout-delivery-20261218/desktop-task-create-after-main-f38.log`. Its first temporary filter edit aborted before test discovery because it expected two mobile filename patterns but found three; the retry anchored all three patterns to the filename and restored the config after the run.

Mobile Files and Changes passed 13/13, and desktop Files and Changes passed 6/6, both with retries disabled. The desktop run used the same temporary filename-anchored filter and restored the config afterward. Logs: `/root/.cache/kdev-control/runs/layout-delivery-20261218/mobile-files-changes-after-main-f38.log` and `desktop-files-changes-after-main-f38.log`.

Focused Vitest passed 163 tests across 12 files, including Create Task submit/options/viewport and chat docking, transcript alignment, resize and caret behavior: `/root/.cache/kdev-control/runs/layout-delivery-20261218/vitest-after-main-f38.log`. `pnpm run typecheck` and `pnpm run lint` passed: `typecheck-after-main-f38.log` and `lint-after-main-f38.log` in the same private run directory. The E2E managed build passed with existing Vite chunk-size and ineffective dynamic-import warnings.

The saved v24 review covers the earlier identity `72e060e5cd17d5c238a1ce6ed0573a5c74150dc605952ea79cc3e9ddeea9aee4`; it does not cover this merged base or current inputs. Its report is retained under `/root/.cache/kdev-control/runs/layout-review-1797422121075/v24-review/`. The earlier delivery-gate command using the v24 raw review record returned `action=invalid` because it is not the full approved report format. The review handoff returned blocked because the record's identity predates this main merge. No push or PR update was made. A current implementation handoff passes on the latest base. Renewed independent approval is pending before any push or PR update. The release highlight in `.changelog/pr-5971.json` validates against the current base and branch head. Keyboard checks use simulated Chromium `visualViewport`; no physical phone was available.

## v28 oversized response end-scroll correction (2026-12-18)

The independent v27 review found that a fast two-step wheel gesture on an oversized latest response could reach the transcript end, then trigger automatic start alignment and move the final paragraph outside the visible transcript. The finding applied to HEAD `7a4374383189069631fd051656739bbc860a7054` over base `f38f26d97a8edcdc6c5dca45cbafd852865f7c65`; its failing measurements and screenshots remain with the reviewer.

The docked response alignment now records whether alignment is automatic or follows a reader's deliberate scroll to the transcript end. Automatic alignment keeps the oversized response beginning visible through keyboard resizing. When deliberate scrolling reaches the end, alignment instead keeps the response's final edge at the transcript end. User scrolls away from that edge clear the pin. The system design and Task 01 work order now state this behavior as a clarification of AC-UI-MOBILE-TASK-LAYOUT-001.2; no acceptance criterion was replaced.

The keyboard-active send case now seeds a deterministic five-paragraph response, wheels 125px over the transcript, waits 900ms, wheels another 100px, and waits another 900ms. It checks final-paragraph bounds against the transcript, composer and visible viewport; hit-tests its center; and verifies its lower edge is aligned with the transcript end. The final captured Mobile Chromium run passed 1/1. At 393×727 with simulated visualViewport top 0/height 415, the transcript measured y104–200 and the final paragraph y157.375–199.625; hit testing succeeded. After the second wheel, `scrollTop=2837`; 77px of transcript content remains after the latest response, so the assertion correctly targets the response paragraph rather than requiring the entire list to end there. Capture: `evidence/mobile/mobile-composer-focus-after-send--mobile-composer-fast-wheel-response-tail-v28.png` (1081×1999 pixels at DPR 2.75). Raw stability and wheel metrics are attached to the E2E result.

Verification on the current worktree:

- The complete mobile composer file passed 3/3 with a fresh managed production build and retries disabled: `/root/.cache/kdev-control/runs/layout-delivery-20261218/mobile-composer-wheel-fix-suite.log`. A final no-build rerun also passed 3/3: `/root/.cache/kdev-control/runs/layout-delivery-20261218/mobile-composer-wheel-fix-final-all.log`.
- The final strict captured keyboard-active send/wheel regression passed 1/1 with retries disabled. It includes the final-paragraph end alignment assertion and screenshot: `/root/.cache/kdev-control/runs/layout-delivery-20261218/mobile-composer-wheel-fix-capture-final-strict.log`.
- Focused transcript-alignment Vitest passed 4/4: `/root/.cache/kdev-control/runs/layout-delivery-20261218/vitest-wheel-fix-final.log`.
- `pnpm run typecheck`, `pnpm run lint`, and targeted Prettier passed: `/root/.cache/kdev-control/runs/layout-delivery-20261218/typecheck-wheel-fix-final.log`, `lint-wheel-fix-final.log`, and `prettier-wheel-fix-final.log` in the same private run directory.
- Specification validation passed for 506 decisions and 2,354 specifications; the all-specification lint passed. Logs: `/root/.cache/kdev-control/runs/layout-delivery-20261218/docs-wheel-fix-final.log` and `spec-lint-wheel-fix-final.log`.
- The original fast-wheel snapback remained reproducible before the correction; the reviewer recorded the response jumping from y≈−21 to y≈104 with its bottom at y≈341 against a transcript ending at y200. The first local retry used an overly broad whole-transcript-end assertion and failed with 77px of trailing transcript content after the response. That assertion was replaced with the user-facing requirement: the final response paragraph remains visible, hit-testable and at the transcript end. A subsequent capture attempt failed after assertions because the test had not requested the `prCapture` fixture; the fixture was added, then the strict captured run passed. These failed attempts are retained in the private run history and described in this report.

The managed build emitted its existing chunk-size and ineffective dynamic-import warnings. Keyboard behavior uses Chromium `visualViewport` simulation; no physical phone or native keyboard was available. This is local implementation evidence only; renewed independent approval for the exact updated candidate is still required before pushing or updating PR #5971.

## v28 oversized response end-scroll correction (2026-12-18)

The independent v27 review found that a fast two-step wheel gesture on an oversized latest response could reach the transcript end, then trigger automatic start alignment and move the final paragraph outside the visible transcript. The finding applied to HEAD `7a4374383189069631fd051656739bbc860a7054` over base `f38f26d97a8edcdc6c5dca45cbafd852865f7c65`; its failing measurements and screenshots remain with the reviewer.

The docked response alignment now records whether alignment is automatic or follows a reader's deliberate scroll to the transcript end. Automatic alignment keeps the oversized response beginning visible through keyboard resizing. When deliberate scrolling reaches the end, alignment instead keeps the response's final edge at the transcript end. User scrolls away from that edge clear the pin. The system design and Task 01 work order now state this behavior as a clarification of AC-UI-MOBILE-TASK-LAYOUT-001.2; no acceptance criterion was replaced.

The keyboard-active send case now seeds a deterministic five-paragraph response, wheels 125px over the transcript, waits 900ms, wheels another 100px, and waits another 900ms. It checks final-paragraph bounds against the transcript, composer and visible viewport; hit-tests its center; and verifies its lower edge is aligned with the transcript end. The final captured Mobile Chromium run passed 1/1. At 393×727 with simulated visualViewport top 0/height 415, the transcript measured y104–200 and the final paragraph y157.375–199.625; hit testing succeeded. After the second wheel, `scrollTop=2837`; 77px of transcript content remains after the latest response, so the assertion correctly targets the response paragraph rather than requiring the entire list to end there. Capture: `evidence/mobile/mobile-composer-focus-after-send--mobile-composer-fast-wheel-response-tail-v28.png` (1081×1999 pixels at DPR 2.75). Raw stability and wheel metrics are attached to the E2E result.

Verification on the current worktree:

- The complete mobile composer file passed 3/3 with a fresh managed production build and retries disabled, covering narrow/short viewports, keyboard growth and recovery, panning, send while the keyboard is open, response persistence and follow-up typing. Log: `/root/.cache/kdev-control/runs/layout-delivery-20261218/mobile-composer-wheel-fix-suite.log`.
- The final strict captured keyboard-active send/wheel regression passed 1/1 with retries disabled. It includes the final-paragraph end alignment assertion and screenshot: `/root/.cache/kdev-control/runs/layout-delivery-20261218/mobile-composer-wheel-fix-capture-final-strict.log`.
- Focused transcript-alignment Vitest passed 4/4: `/root/.cache/kdev-control/runs/layout-delivery-20261218/vitest-wheel-fix-final.log`.
- `pnpm run typecheck`, `pnpm run lint`, and targeted Prettier passed: `/root/.cache/kdev-control/runs/layout-delivery-20261218/typecheck-wheel-fix-final.log`, `lint-wheel-fix-final.log`, and `prettier-wheel-fix-final.log` in the same private run directory.
- The original fast-wheel snapback remained reproducible before the correction; the reviewer recorded the response jumping from y≈−21 to y≈104 with its bottom at y≈341 against a transcript ending at y200. The first local retry used an overly broad whole-transcript-end assertion and failed with 77px of trailing transcript content after the response. That assertion was replaced with the user-facing requirement: the final response paragraph remains visible, hit-testable and at the transcript end. A subsequent capture attempt failed after assertions because the test had not requested the `prCapture` fixture; the fixture was added, then the strict captured run passed. These failed attempts are retained in the private run history and described in this report.

The managed build emitted its existing chunk-size and ineffective dynamic-import warnings. Keyboard behavior uses Chromium `visualViewport` simulation; no physical phone or native keyboard was available. This is local implementation evidence only; renewed independent approval for the exact updated candidate is still required before pushing or updating PR #5971.
