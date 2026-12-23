---
id: "01-launch-progress"
specification_version: 1
title: "Show preparation through checkout and agent startup"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-SESSION-PREPARATION-PROGRESS-001
acceptance_criteria:
  - AC-TASKS-SESSION-PREPARATION-PROGRESS-001.1
  - AC-TASKS-SESSION-PREPARATION-PROGRESS-001.2
  - AC-TASKS-SESSION-PREPARATION-PROGRESS-001.3
system_design:
  - ../../specs/tasks/system-design/session-preparation-progress.md
---
# Task 01: Show launch progress

## Summary

Start with `TestSessionPreparationProgress` blocking the first clone. Require
a preparation event before release, then carry the attempt through agent startup.

## In scope

Plumb the attempt through launch and resume, parse bounded Git measurements,
merge replay and live steps, and localize the existing row in every locale.

## Out of scope

No clone policy changes, new screens, raw progress logs or new controls.

## Acceptance

1. A cold clone is visible before any message and remains visible after reload.
2. Only actual steps and trusted numeric measurements appear.
3. A failure, cancellation or retry cannot leave duplicate or stale progress.

## ASCII UI preview

UI-01: [Task chat, desktop and phone](plan.md#ascii-ui-preview), 001.1-3.

```text
Desktop: (...) Cloning repository  42%  18 MiB  [Show details]
Phone:   (...) Cloning repository
               42%  18 MiB
               [Show details]
Failure: (!)   Clone failed: check GitHub access
```

Reuse the existing chat disclosure and scroll owner. Values are illustrative.

## Scenarios

```json
{"version":1,"inputs":[
"apps/backend/internal/repoclone/checkout_options.go","apps/backend/internal/repoclone/clone_checkout_options_test.go",
"apps/backend/internal/orchestrator/executor/executor_execute.go","apps/backend/internal/orchestrator/executor/executor_resume.go","apps/backend/internal/repoclone/clone.go","apps/backend/internal/repoclone/clone_test.go","apps/backend/internal/repoclone/progress.go","apps/backend/internal/common/subproc/shared.go","apps/backend/internal/backendapp/adapters.go",
"apps/backend/internal/agent/runtime/lifecycle/manager_launch.go","apps/backend/internal/agent/runtime/lifecycle/env_preparer.go","apps/backend/internal/agent/runtime/lifecycle/env_preparer_worktree.go","apps/backend/internal/agent/runtime/lifecycle/event_types.go","apps/backend/internal/agent/runtime/lifecycle/repository_progress.go","apps/backend/internal/orchestrator/event_handlers_prepare.go","apps/backend/internal/orchestrator/event_handlers_prepare_test.go","apps/backend/internal/orchestrator/remote_continuity_projection.go","apps/backend/internal/gateway/websocket/task_notifications.go",
"apps/web/lib/types/executor-payloads.ts","apps/web/lib/state/slices/session-runtime/types.ts","apps/web/lib/state/slices/session-runtime/prepare-step-info.ts","apps/web/lib/state/slices/session-runtime/prepare-result.ts","apps/web/lib/state/slices/session-runtime/prepare-result.test.ts","apps/web/lib/state/slices/session/session-environment-sync.ts","apps/web/lib/ws/handlers/executor-prepare.ts","apps/web/lib/ws/handlers/executor-prepare.test.ts","apps/web/hooks/use-processed-messages.ts","apps/web/hooks/use-processed-messages.test.ts","apps/web/components/session/prepare-progress.tsx","apps/web/components/session/prepare-progress-labels.ts","apps/web/components/session/prepare-progress-details.tsx","apps/web/components/session/prepare-progress.test.tsx",
"apps/web/src/locales/en/task.json","apps/web/src/locales/fr/task.json","apps/web/src/locales/ja/task.json","apps/web/src/locales/ko/task.json","apps/web/src/locales/pt-pt/task.json","apps/web/src/locales/zh-cn/task.json","apps/web/src/locales/zh-hk/task.json","apps/web/src/locales/zh-tw/task.json","apps/web/src/locales/pseudo/task.json","docs/public/use-kandev.md",
"apps/web/e2e/fixtures/test-base.ts","apps/web/e2e/tests/session-preparation-helpers.ts","apps/web/e2e/tests/session-preparation.spec.ts","apps/web/e2e/tests/mobile-session-preparation.spec.ts"],"scenarios":[
{"id":"stream","owner":"01-launch-progress","risk":"high","cadence":"early","ac":["AC-TASKS-SESSION-PREPARATION-PROGRESS-001.1","AC-TASKS-SESSION-PREPARATION-PROGRESS-001.2","AC-TASKS-SESSION-PREPARATION-PROGRESS-001.3"],"setup":"Gate Git clone with split CR records, malformed data and a secret sentinel","action":"Observe before release, cancel, retry, replay late events and compare warm fetch and scratch","expected":"One ordered attempt, bounded metrics, no raw bytes or phantom stages, terminal state wins","check":"TestSessionPreparationProgress event and session metadata assertions","surfaces":[]},
{"id":"chat","owner":"01-launch-progress","ac":["AC-TASKS-SESSION-PREPARATION-PROGRESS-001.1","AC-TASKS-SESSION-PREPARATION-PROGRESS-001.2","AC-TASKS-SESSION-PREPARATION-PROGRESS-001.3"],"setup":"Disposable Worktree with delayed Git and no messages","action":"Open, emit receiving data, reload, fail authentication, retry successfully and open details","expected":"One current stage before release, real values, safe error, worktree and startup then settled state, no overflow","check":"Managed Playwright UI-01 on chromium and mobile-chrome","surfaces":["desktop/loading","desktop/transfer","desktop/error","desktop/recovered","phone/loading","phone/transfer","phone/error","phone/recovered"]}
]}
```

## Verification

Capture failing pre-release assertion first. Record event order, final metadata
and UI-01 screenshots for each state. Force a late completion after retry:
it must not hide the new attempt. Assert no horizontal overflow, a 44px phone
details target and no repeated live announcements on numeric updates.

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/repoclone -run 'Test(SessionPreparationProgress|AuthenticatedCloneCheckoutOptions|AuthenticatedCloneDoesNotLeavePromisorCheckout)')
(cd apps/backend && go test -trimpath -tags fts5 ./internal/repoclone ./internal/orchestrator ./internal/orchestrator/executor ./internal/agent/runtime/lifecycle -run 'Test(SessionPreparationProgress|AuthenticatedCloneDoesNotLeavePromisorCheckout|HandlePrepare)')
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run lib/ws/handlers/executor-prepare.test.ts components/session/prepare-progress.test.tsx hooks/use-processed-messages.test.ts && pnpm run i18n:check)
(cd apps/web && pnpm e2e:run --project chromium tests/session-preparation.spec.ts)
(cd apps/web && pnpm e2e:run --no-build --project mobile-chrome tests/mobile-session-preparation.spec.ts)
git diff --check
```

## Files likely touched

See scenario inputs; include all translated `apps/web/src/locales/*/task.json`
files and fixture changes in the evidence inputs before recording results.

## Dependencies

None. Use Node 24 and the repository managed browser runner.

## Risks

Do not block stderr on UI delivery, persist output, reorder setup steps,
or treat nonfatal refresh warnings as fatal.

## Parallelism

sequential

## Inputs

[Session preparation requirements](../../specs/tasks/requirements/session-preparation-progress.md)
and the paired design, existing prepare attempt and Quick Chat behavior.

## Results

QA correction: `TestSessionPreparationProgressUnsupportedFilter` first returned
nil with progress enabled against a local Git HTTP server with filtering disabled.
After preserving the warning classification, both paths rejected the checkout
before cache publication. The focused checkout command passed, including a
standard retry and authenticated lazy reads. The expanded Go selector,
79 web tests, locale checks and both host browser projects passed again.

The final pre-commit hook found the preparation view and two state helpers above
their lint-complexity limits. The existing labels, details and attempt branches
were extracted without changing rendering. The complete hook set, affected
component tests, typecheck and both managed E2E projects passed afterward.

Initial Go marker assertion failed on absent stage; Vitest failed on stale
completion and lost samples. The focused Go selector plus recorder and
continuity cases passed. Vitest including `prepare-result.test.ts` passed
79 tests. Typecheck, changed-file lint and locale checks passed. The Docker
build became stale while editing; the native run initially rejected a STARTING
fixture. Used supported RUNNING with an empty conversation, persisted attempt
and gateway notifications. Both Playwright selectors passed with
`--host --reuse-build` and checked artifacts. Real Git subprocess timing was
covered separately by a gated fake Git executable. Existing agent-start
notifications remain separate from the preparation result.

```json
[
{"id":"stream","attempt":1,"revision":"a34b856bc5+working-tree","digest":"5e3ddc710f131f903110252798cde8477f8f9497256a0144141746ec51a88b52","observed":"Live receiving sample released a blocked clone before exit, auth failure excluded the sentinel, split records flushed, replay after completion stayed terminal and reordered samples retained the newest value.","evidence":["~/.cache/kdev-control/runs/c1674ee7/stream.txt","~/.cache/kdev-control/runs/c1674ee7/web.txt"],"sha256":{"~/.cache/kdev-control/runs/c1674ee7/stream.txt":"b036fa5dbd496184c9fdfbcfbb55970ecea27f5c1bd6f02e4c7e092387aca770","~/.cache/kdev-control/runs/c1674ee7/web.txt":"1841fb1d3ec90ee1478e2304858c719defbdccf17e6f3d44dd63f265182e981e"},"verdict":"pass"},
{"id":"chat","attempt":1,"revision":"a34b856bc5+working-tree","digest":"5e3ddc710f131f903110252798cde8477f8f9497256a0144141746ec51a88b52","observed":"Desktop and phone restored one clone row on reload, displayed transfer data, opened details, showed safe auth recovery and settled the replacement attempt despite stale progress.","verdict":"pass","evidence":["~/.cache/kdev-control/runs/c1674ee7/desktop/transfer.png","~/.cache/kdev-control/runs/c1674ee7/phone/transfer.png"],
"review":{
"desktop/loading":{"capture":"~/.cache/kdev-control/runs/c1674ee7/desktop/loading.png","simplicity_verdict":"pass","simplicity":"Stage visible before details.","visual_verdict":"pass","visual":"Single compact label beside spinner."},
"desktop/transfer":{"capture":"~/.cache/kdev-control/runs/c1674ee7/desktop/transfer.png","simplicity_verdict":"pass","simplicity":"No interaction to see measurements.","visual_verdict":"pass","visual":"Both numbers inline with room for details."},
"desktop/error":{"capture":"~/.cache/kdev-control/runs/c1674ee7/desktop/error.png","simplicity_verdict":"pass","simplicity":"Access guidance in header.","visual_verdict":"pass","visual":"Red failure and failed step are legible."},
"desktop/recovered":{"capture":"~/.cache/kdev-control/runs/c1674ee7/desktop/recovered.png","simplicity_verdict":"pass","simplicity":"Success replaces the failure.","visual_verdict":"pass","visual":"Checkmark and worktree history align."},
"phone/loading":{"capture":"~/.cache/kdev-control/runs/c1674ee7/phone/loading.png","simplicity_verdict":"pass","simplicity":"One stage and one action.","visual_verdict":"pass","visual":"Title and details fit without clipping."},
"phone/transfer":{"capture":"~/.cache/kdev-control/runs/c1674ee7/phone/transfer.png","simplicity_verdict":"pass","simplicity":"Values remain visible while collapsed.","visual_verdict":"pass","visual":"Second line keeps the touch target clear."},
"phone/error":{"capture":"~/.cache/kdev-control/runs/c1674ee7/phone/error.png","simplicity_verdict":"pass","simplicity":"Direct retry guidance.","visual_verdict":"pass","visual":"Error wraps beside the disclosure."},
"phone/recovered":{"capture":"~/.cache/kdev-control/runs/c1674ee7/phone/recovered.png","simplicity_verdict":"pass","simplicity":"No stale transfer status.","visual_verdict":"pass","visual":"Success and checked step fit the narrow column."}},
"sha256":{
"~/.cache/kdev-control/runs/c1674ee7/desktop/error.png":"cd7afe489b57ee16cc62c96633e54ec7cb2d98b10863e0df08e87cacce2a4b84",
"~/.cache/kdev-control/runs/c1674ee7/desktop/loading.png":"ed3dcf5400af5ae1af945e9a5a980d116c7b22259b52a4146e429fadc50e7595",
"~/.cache/kdev-control/runs/c1674ee7/desktop/recovered.png":"41d998cd2bffb90a25b6cd41c4ce9d908261288648b2b4e20e5cd24bfd96ad1b",
"~/.cache/kdev-control/runs/c1674ee7/desktop/transfer.png":"5cd3896b8bbd6fe859840991df4d9bc1781349745a16967e432fd4898a571004",
"~/.cache/kdev-control/runs/c1674ee7/phone/error.png":"76718d5d0d510e57e01cd3bd4681e9240a84df240dbd90a0fc8bcdb16e780ee6",
"~/.cache/kdev-control/runs/c1674ee7/phone/loading.png":"6232df4b3d8216d1cf138a718aa84bcb4333a8ac12e445cffd9e647eed949fcb",
"~/.cache/kdev-control/runs/c1674ee7/phone/recovered.png":"60e072a64123c67089f3963814c2b0982d295eeb054338274d5bdda2031d21c9",
"~/.cache/kdev-control/runs/c1674ee7/phone/transfer.png":"aa4f64e4eb7eb3509130e25ea61c320a5fe034489946e58c7cef0250cde67007"}}
,
{"id":"stream","attempt":2,"revision":"a34b856bc5+progress-only","digest":"f82d5e19b83ab72f7580aec3c4231863c029aa2b920b1264c798e6db90d3001a","resolution":"Ran focused Go and Vitest groups on a separate checkout without the credential changes.","observed":"Blocked clone, first sample, final flush, safe failure, retained marker and terminal ordering assertions passed; 79 web tests passed.","evidence":["~/.cache/kdev-control/runs/c1674ee7/stream-2.txt","~/.cache/kdev-control/runs/c1674ee7/web-2.txt"],"sha256":{"~/.cache/kdev-control/runs/c1674ee7/stream-2.txt":"0385f4585ae7f958773ec12f2316aa811003e7112e066106da7085aaf83e5961","~/.cache/kdev-control/runs/c1674ee7/web-2.txt":"50fcb250c9786287c8c9d5ce256d67f896894390003a9f56424395720f76f794"},"verdict":"pass"},
{"id":"chat","attempt":2,"revision":"a34b856bc5+progress-only","digest":"f82d5e19b83ab72f7580aec3c4231863c029aa2b920b1264c798e6db90d3001a","resolution":"Rebuilt and ran both host browser projects on progress alone.","observed":"Both projects passed reload, transfer, disclosure, recovery and stale event checks. Only desktop spinner frames differed from prior captures.","verdict":"pass","evidence":["~/.cache/kdev-control/runs/c1674ee7/desktop-2/transfer.png","~/.cache/kdev-control/runs/c1674ee7/phone-2/transfer.png"],
"review":{
"desktop/loading":{"capture":"~/.cache/kdev-control/runs/c1674ee7/desktop-2/loading.png","simplicity_verdict":"pass","simplicity":"One stage.","visual_verdict":"pass","visual":"Spinner and title aligned."},
"desktop/transfer":{"capture":"~/.cache/kdev-control/runs/c1674ee7/desktop-2/transfer.png","simplicity_verdict":"pass","simplicity":"Numbers visible without expansion.","visual_verdict":"pass","visual":"Transfer fits inline."},
"desktop/error":{"capture":"~/.cache/kdev-control/runs/c1674ee7/desktop-2/error.png","simplicity_verdict":"pass","simplicity":"Direct recovery guidance.","visual_verdict":"pass","visual":"Failure text and step readable."},
"desktop/recovered":{"capture":"~/.cache/kdev-control/runs/c1674ee7/desktop-2/recovered.png","simplicity_verdict":"pass","simplicity":"One success row.","visual_verdict":"pass","visual":"Checked worktree step below title."},
"phone/loading":{"capture":"~/.cache/kdev-control/runs/c1674ee7/phone-2/loading.png","simplicity_verdict":"pass","simplicity":"Stage is immediately visible.","visual_verdict":"pass","visual":"Details clear of the title."},
"phone/transfer":{"capture":"~/.cache/kdev-control/runs/c1674ee7/phone-2/transfer.png","simplicity_verdict":"pass","simplicity":"No extra gesture.","visual_verdict":"pass","visual":"Values wrap below the label."},
"phone/error":{"capture":"~/.cache/kdev-control/runs/c1674ee7/phone-2/error.png","simplicity_verdict":"pass","simplicity":"Access guidance stays visible.","visual_verdict":"pass","visual":"No clipping beside disclosure."},
"phone/recovered":{"capture":"~/.cache/kdev-control/runs/c1674ee7/phone-2/recovered.png","simplicity_verdict":"pass","simplicity":"Obsolete error cleared.","visual_verdict":"pass","visual":"One success heading with checked step."}},
"sha256":{
"~/.cache/kdev-control/runs/c1674ee7/desktop-2/error.png":"cd7afe489b57ee16cc62c96633e54ec7cb2d98b10863e0df08e87cacce2a4b84",
"~/.cache/kdev-control/runs/c1674ee7/desktop-2/loading.png":"96a60d351d42a8bc22a3ca5133b3e86176af97e4427b83faab62555f1e2f2211",
"~/.cache/kdev-control/runs/c1674ee7/desktop-2/recovered.png":"41d998cd2bffb90a25b6cd41c4ce9d908261288648b2b4e20e5cd24bfd96ad1b",
"~/.cache/kdev-control/runs/c1674ee7/desktop-2/transfer.png":"f66a5b49f8d326a0e0aa96b4ddbd61a702f47af94ebfd76f7deeaa8151bff4ff",
"~/.cache/kdev-control/runs/c1674ee7/phone-2/error.png":"76718d5d0d510e57e01cd3bd4681e9240a84df240dbd90a0fc8bcdb16e780ee6",
"~/.cache/kdev-control/runs/c1674ee7/phone-2/loading.png":"6232df4b3d8216d1cf138a718aa84bcb4333a8ac12e445cffd9e647eed949fcb",
"~/.cache/kdev-control/runs/c1674ee7/phone-2/recovered.png":"60e072a64123c67089f3963814c2b0982d295eeb054338274d5bdda2031d21c9",
"~/.cache/kdev-control/runs/c1674ee7/phone-2/transfer.png":"aa4f64e4eb7eb3509130e25ea61c320a5fe034489946e58c7cef0250cde67007"}},
{"id":"stream","attempt":3,"revision":"a34b856bc5+filter-fix","digest":"c77cc21928fdbd36dccf7e8ce0810d9992709b4e6be4d5d2bf046984d1b9ffb5","resolution":"Classify ignored filters before publishing clone completion.","observed":"Unsupported on-demand clones failed with and without observation, emitted one failure when observed and left no cache. Standard and supported filtered clones succeeded.","evidence":["~/.cache/kdev-control/runs/c1674ee7/stream-3.txt"],"sha256":{"~/.cache/kdev-control/runs/c1674ee7/stream-3.txt":"eb66da1298618de41c60b751b57c195d12ff6ba68ed6a3a079e221d877b715c2"},"verdict":"pass"},
{"id":"chat","attempt":3,"revision":"a34b856bc5+filter-fix","digest":"c77cc21928fdbd36dccf7e8ce0810d9992709b4e6be4d5d2bf046984d1b9ffb5","resolution":"Rebuilt the progress candidate with the compatibility correction.","observed":"Both browser projects passed transfer, disclosure, failure and retry. Phone and desktop success captures matched prior checks; changed desktop frames reviewed.","verdict":"pass","evidence":["~/.cache/kdev-control/runs/c1674ee7/web-3.txt"],
"review":{
"desktop/loading":{"capture":"~/.cache/kdev-control/runs/c1674ee7/desktop-3/loading.png","simplicity_verdict":"pass","simplicity":"One stage.","visual_verdict":"pass","visual":"Compact aligned title."},
"desktop/transfer":{"capture":"~/.cache/kdev-control/runs/c1674ee7/desktop-3/transfer.png","simplicity_verdict":"pass","simplicity":"Metrics require no click.","visual_verdict":"pass","visual":"Values fit inline."},
"desktop/error":{"capture":"~/.cache/kdev-control/runs/c1674ee7/desktop-3/error.png","simplicity_verdict":"pass","simplicity":"Recovery visible in summary.","visual_verdict":"pass","visual":"Error and detail legible."},
"desktop/recovered":{"capture":"~/.cache/kdev-control/runs/c1674ee7/desktop-3/recovered.png","simplicity_verdict":"pass","simplicity":"Error replaced.","visual_verdict":"pass","visual":"Checked step aligned."},
"phone/loading":{"capture":"~/.cache/kdev-control/runs/c1674ee7/phone-3/loading.png","simplicity_verdict":"pass","simplicity":"One visible stage.","visual_verdict":"pass","visual":"Clear disclosure."},
"phone/transfer":{"capture":"~/.cache/kdev-control/runs/c1674ee7/phone-3/transfer.png","simplicity_verdict":"pass","simplicity":"No tap needed.","visual_verdict":"pass","visual":"Values on second line."},
"phone/error":{"capture":"~/.cache/kdev-control/runs/c1674ee7/phone-3/error.png","simplicity_verdict":"pass","simplicity":"Direct recovery text.","visual_verdict":"pass","visual":"Message wraps cleanly."},
"phone/recovered":{"capture":"~/.cache/kdev-control/runs/c1674ee7/phone-3/recovered.png","simplicity_verdict":"pass","simplicity":"No stale numbers.","visual_verdict":"pass","visual":"Success fits the column."}},
"sha256":{
"~/.cache/kdev-control/runs/c1674ee7/web-3.txt":"b4094d7bfe9347fec4d5b2e4426fed50f3905c3b3636dfaacc802d790a3d17a3",
"~/.cache/kdev-control/runs/c1674ee7/desktop-3/error.png":"2ae1dbe63b9c7305f3f6ca4c441bfbd934c8d174c897172656f4d347991ee302",
"~/.cache/kdev-control/runs/c1674ee7/desktop-3/loading.png":"be72ad3bcf5a07016ef9de41c1c9727fa2fc9ae490dbffeacee774a80c79c5ee",
"~/.cache/kdev-control/runs/c1674ee7/desktop-3/recovered.png":"41d998cd2bffb90a25b6cd41c4ce9d908261288648b2b4e20e5cd24bfd96ad1b",
"~/.cache/kdev-control/runs/c1674ee7/desktop-3/transfer.png":"a7e969b51403bf20b403fb994317a675bac806e67297b26b4fd404a452e1073f",
"~/.cache/kdev-control/runs/c1674ee7/phone-3/error.png":"76718d5d0d510e57e01cd3bd4681e9240a84df240dbd90a0fc8bcdb16e780ee6",
"~/.cache/kdev-control/runs/c1674ee7/phone-3/loading.png":"6232df4b3d8216d1cf138a718aa84bcb4333a8ac12e445cffd9e647eed949fcb",
"~/.cache/kdev-control/runs/c1674ee7/phone-3/recovered.png":"60e072a64123c67089f3963814c2b0982d295eeb054338274d5bdda2031d21c9",
"~/.cache/kdev-control/runs/c1674ee7/phone-3/transfer.png":"aa4f64e4eb7eb3509130e25ea61c320a5fe034489946e58c7cef0250cde67007"}}
,
{"id":"stream","attempt":4,"revision":"a51b5a40+working-tree","digest":"bc14d44ab0f520e1a7456fda549610e8ae6bd8e2fe7323e33944504bb33b0656","resolution":"Rechecked clone/server compatibility after the final progress parsing and UI source extraction.","observed":"Unsupported filter failed before cache publication; filtered and standard clones passed. Progress, attempt persistence and terminal ordering regressions passed.","evidence":["~/.cache/kdev-control/runs/c1674ee7/final/stream.txt"],"sha256":{"~/.cache/kdev-control/runs/c1674ee7/final/stream.txt":"b51510f1c9ae61e1e0782b7a818fec9d1289f927ba56f8bfdafcb77d394b3ef4"},"verdict":"pass"},
{"id":"chat","attempt":4,"revision":"a51b5a40+working-tree","digest":"bc14d44ab0f520e1a7456fda549610e8ae6bd8e2fe7323e33944504bb33b0656","resolution":"Extracted labels and step details to satisfy changed-file lint; reran typecheck, browser projects and component tests on the final tree.","observed":"The 570-line main component, extracted label/details helpers and session/runtime state passed typecheck and all browser, progress, reload and retry tests.","verdict":"pass","evidence":["~/.cache/kdev-control/runs/c1674ee7/final/web.txt","~/.cache/kdev-control/runs/c1674ee7/final/typecheck.txt","~/.cache/kdev-control/runs/c1674ee7/final/desktop.txt","~/.cache/kdev-control/runs/c1674ee7/final/phone.txt","~/.cache/kdev-control/runs/c1674ee7/final/hooks.txt"],
"review":{
"desktop/loading":{"capture":"~/.cache/kdev-control/runs/c1674ee7/final/desktop/loading.png","simplicity_verdict":"pass","simplicity":"Clone stage is immediately visible.","visual_verdict":"pass","visual":"Header and details control align."},
"desktop/transfer":{"capture":"~/.cache/kdev-control/runs/c1674ee7/final/desktop/transfer.png","simplicity_verdict":"pass","simplicity":"No interaction to see progress.","visual_verdict":"pass","visual":"Percentage and bytes fit inline."},
"desktop/error":{"capture":"~/.cache/kdev-control/runs/c1674ee7/final/desktop/error.png","simplicity_verdict":"pass","simplicity":"Error and recovery guidance are direct.","visual_verdict":"pass","visual":"Error row remains readable."},
"desktop/recovered":{"capture":"~/.cache/kdev-control/runs/c1674ee7/final/desktop/recovered.png","simplicity_verdict":"pass","simplicity":"Success replaces progress.","visual_verdict":"pass","visual":"Worktree completion remains clear."},
"phone/loading":{"capture":"~/.cache/kdev-control/runs/c1674ee7/final/phone/loading.png","simplicity_verdict":"pass","simplicity":"One task stage at a time.","visual_verdict":"pass","visual":"Touch disclosure remains reachable."},
"phone/transfer":{"capture":"~/.cache/kdev-control/runs/c1674ee7/final/phone/transfer.png","simplicity_verdict":"pass","simplicity":"Progress appears without opening details.","visual_verdict":"pass","visual":"Metrics wrap under stage text."},
"phone/error":{"capture":"~/.cache/kdev-control/runs/c1674ee7/final/phone/error.png","simplicity_verdict":"pass","simplicity":"Recovery action is apparent.","visual_verdict":"pass","visual":"Error text wraps within chat."},
"phone/recovered":{"capture":"~/.cache/kdev-control/runs/c1674ee7/final/phone/recovered.png","simplicity_verdict":"pass","simplicity":"The stale failure clears.","visual_verdict":"pass","visual":"Success stays within the narrow layout."}},
"sha256":{
"~/.cache/kdev-control/runs/c1674ee7/final/web.txt":"d726e1255c7b363aa65f26656dd3a13abd094769d0245f523faa3bfd2aead9ca",
"~/.cache/kdev-control/runs/c1674ee7/final/typecheck.txt":"86d053c331f14efef710147855dcc7da058223089d01d1d8acacb31679c01554",
"~/.cache/kdev-control/runs/c1674ee7/final/desktop.txt":"a4cb7bdac4076fd5420eceeabd7ed6ecebb41f6bbe700ea69e994879d34cf92f",
"~/.cache/kdev-control/runs/c1674ee7/final/phone.txt":"75c4bd6089b22a2593af39b53601bca56cd408cf79a352d53abd37eba731d70f",
"~/.cache/kdev-control/runs/c1674ee7/final/hooks.txt":"fd762be7b7fa5b16f6798e805863981973b631d43d97dcf964c9b363991331c3",
"~/.cache/kdev-control/runs/c1674ee7/final/desktop/error.png":"2ae1dbe63b9c7305f3f6ca4c441bfbd934c8d174c897172656f4d347991ee302",
"~/.cache/kdev-control/runs/c1674ee7/final/desktop/loading.png":"be72ad3bcf5a07016ef9de41c1c9727fa2fc9ae490dbffeacee774a80c79c5ee",
"~/.cache/kdev-control/runs/c1674ee7/final/desktop/recovered.png":"41d998cd2bffb90a25b6cd41c4ce9d908261288648b2b4e20e5cd24bfd96ad1b",
"~/.cache/kdev-control/runs/c1674ee7/final/desktop/transfer.png":"a7e969b51403bf20b403fb994317a675bac806e67297b26b4fd404a452e1073f",
"~/.cache/kdev-control/runs/c1674ee7/final/phone/error.png":"76718d5d0d510e57e01cd3bd4681e9240a84df240dbd90a0fc8bcdb16e780ee6",
"~/.cache/kdev-control/runs/c1674ee7/final/phone/loading.png":"6232df4b3d8216d1cf138a718aa84bcb4333a8ac12e445cffd9e647eed949fcb",
"~/.cache/kdev-control/runs/c1674ee7/final/phone/recovered.png":"60e072a64123c67089f3963814c2b0982d295eeb054338274d5bdda2031d21c9",
"~/.cache/kdev-control/runs/c1674ee7/final/phone/transfer.png":"aa4f64e4eb7eb3509130e25ea61c320a5fe034489946e58c7cef0250cde67007"}},
{"id":"stream","attempt":5,"revision":"a51b5a40+web-lint-refactor","digest":"bc14d44ab0f520e1a7456fda549610e8ae6bd8e2fe7323e33944504bb33b0656","resolution":"Rechecked the focused backend path alongside the UI helper extraction.","observed":"Unsupported-filter rejection, standard and supported partial clones, progress publication and terminal persistence passed.","evidence":["~/.cache/kdev-control/runs/c1674ee7/final/stream.txt","~/.cache/kdev-control/runs/c1674ee7/final/hooks.txt"],"sha256":{"~/.cache/kdev-control/runs/c1674ee7/final/stream.txt":"b51510f1c9ae61e1e0782b7a818fec9d1289f927ba56f8bfdafcb77d394b3ef4","~/.cache/kdev-control/runs/c1674ee7/final/hooks.txt":"fd762be7b7fa5b16f6798e805863981973b631d43d97dcf964c9b363991331c3"},"verdict":"pass"},
{"id":"chat","attempt":5,"revision":"a51b5a40+web-lint-refactor","digest":"bc14d44ab0f520e1a7456fda549610e8ae6bd8e2fe7323e33944504bb33b0656","resolution":"Rechecked component behavior, types and both managed browser projects after the presentation-only extraction.","observed":"Desktop and phone still show clone progress, authentication recovery and replacement-attempt success; tests and typecheck pass with the extracted helpers.","verdict":"pass","evidence":["~/.cache/kdev-control/runs/c1674ee7/final/web.txt","~/.cache/kdev-control/runs/c1674ee7/final/typecheck.txt","~/.cache/kdev-control/runs/c1674ee7/final/desktop.txt","~/.cache/kdev-control/runs/c1674ee7/final/phone.txt"],
"review":{
"desktop/loading":{"capture":"~/.cache/kdev-control/runs/c1674ee7/final/desktop/loading.png","simplicity_verdict":"pass","simplicity":"Clone stage is immediately visible.","visual_verdict":"pass","visual":"Header and details control align."},
"desktop/transfer":{"capture":"~/.cache/kdev-control/runs/c1674ee7/final/desktop/transfer.png","simplicity_verdict":"pass","simplicity":"No interaction to see progress.","visual_verdict":"pass","visual":"Percentage and bytes fit inline."},
"desktop/error":{"capture":"~/.cache/kdev-control/runs/c1674ee7/final/desktop/error.png","simplicity_verdict":"pass","simplicity":"Error and recovery guidance are direct.","visual_verdict":"pass","visual":"Error row remains readable."},
"desktop/recovered":{"capture":"~/.cache/kdev-control/runs/c1674ee7/final/desktop/recovered.png","simplicity_verdict":"pass","simplicity":"Success replaces progress.","visual_verdict":"pass","visual":"Worktree completion remains clear."},
"phone/loading":{"capture":"~/.cache/kdev-control/runs/c1674ee7/final/phone/loading.png","simplicity_verdict":"pass","simplicity":"One task stage at a time.","visual_verdict":"pass","visual":"Touch disclosure remains reachable."},
"phone/transfer":{"capture":"~/.cache/kdev-control/runs/c1674ee7/final/phone/transfer.png","simplicity_verdict":"pass","simplicity":"Progress appears without opening details.","visual_verdict":"pass","visual":"Metrics wrap under stage text."},
"phone/error":{"capture":"~/.cache/kdev-control/runs/c1674ee7/final/phone/error.png","simplicity_verdict":"pass","simplicity":"Recovery action is apparent.","visual_verdict":"pass","visual":"Error text wraps within chat."},
"phone/recovered":{"capture":"~/.cache/kdev-control/runs/c1674ee7/final/phone/recovered.png","simplicity_verdict":"pass","simplicity":"The stale failure clears.","visual_verdict":"pass","visual":"Success stays within the narrow layout."}},
"sha256":{
"~/.cache/kdev-control/runs/c1674ee7/final/web.txt":"d726e1255c7b363aa65f26656dd3a13abd094769d0245f523faa3bfd2aead9ca",
"~/.cache/kdev-control/runs/c1674ee7/final/typecheck.txt":"86d053c331f14efef710147855dcc7da058223089d01d1d8acacb31679c01554",
"~/.cache/kdev-control/runs/c1674ee7/final/desktop.txt":"a4cb7bdac4076fd5420eceeabd7ed6ecebb41f6bbe700ea69e994879d34cf92f",
"~/.cache/kdev-control/runs/c1674ee7/final/phone.txt":"75c4bd6089b22a2593af39b53601bca56cd408cf79a352d53abd37eba731d70f",
"~/.cache/kdev-control/runs/c1674ee7/final/desktop/error.png":"2ae1dbe63b9c7305f3f6ca4c441bfbd934c8d174c897172656f4d347991ee302",
"~/.cache/kdev-control/runs/c1674ee7/final/desktop/loading.png":"be72ad3bcf5a07016ef9de41c1c9727fa2fc9ae490dbffeacee774a80c79c5ee",
"~/.cache/kdev-control/runs/c1674ee7/final/desktop/recovered.png":"41d998cd2bffb90a25b6cd41c4ce9d908261288648b2b4e20e5cd24bfd96ad1b",
"~/.cache/kdev-control/runs/c1674ee7/final/desktop/transfer.png":"a7e969b51403bf20b403fb994317a675bac806e67297b26b4fd404a452e1073f",
"~/.cache/kdev-control/runs/c1674ee7/final/phone/error.png":"76718d5d0d510e57e01cd3bd4681e9240a84df240dbd90a0fc8bcdb16e780ee6",
"~/.cache/kdev-control/runs/c1674ee7/final/phone/loading.png":"6232df4b3d8216d1cf138a718aa84bcb4333a8ac12e445cffd9e647eed949fcb",
"~/.cache/kdev-control/runs/c1674ee7/final/phone/recovered.png":"60e072a64123c67089f3963814c2b0982d295eeb054338274d5bdda2031d21c9",
"~/.cache/kdev-control/runs/c1674ee7/final/phone/transfer.png":"aa4f64e4eb7eb3509130e25ea61c320a5fe034489946e58c7cef0250cde67007"}}
]
```
