---
id: "01-apply-quiet-status-items"
specification_version: 1
title: "Apply quiet status items"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-MOBILE-TASK-ACTION-BAR-001
  - REQ-UI-MOBILE-TASK-ACTION-BAR-002
acceptance_criteria:
  - AC-UI-MOBILE-TASK-ACTION-BAR-001.1
  - AC-UI-MOBILE-TASK-ACTION-BAR-001.2
  - AC-UI-MOBILE-TASK-ACTION-BAR-001.3
  - AC-UI-MOBILE-TASK-ACTION-BAR-001.9
  - AC-UI-MOBILE-TASK-ACTION-BAR-002.1
  - AC-UI-MOBILE-TASK-ACTION-BAR-002.2
  - AC-UI-MOBILE-TASK-ACTION-BAR-002.3
  - AC-UI-MOBILE-TASK-ACTION-BAR-002.4
  - AC-UI-MOBILE-TASK-ACTION-BAR-002.5
system_design:
  - ../../specs/ui/system-design/mobile-task-action-bar.md
---

# Task 01: Apply quiet status items

## Summary

Status items above the composer share one borderless 24px style with count-first
labels. Merged and closed PR notices become inline items that use only the width
they need.

## In scope

- Shared class constants and their use in the eight status components.
- Notice placement, concise notice text, and the desktop divider.
- Locale values, generated locales, and the affected unit and browser tests.

## Out of scope

- Right-hand controls, workflow action, CI chips, and disclosure contents.

## Acceptance

- All listed items render at 24px on fine-pointer desktop, with no border or resting fill.
- The notice sits after the status items at content width, on desktop and phone.
- Phone and coarse-pointer targets stay at least 44px, contained, and non-overlapping.

## ASCII UI preview

UI-01 and UI-02 from the [full preview](plan.md#ascii-ui-preview) (AC 001.1, 002.1, .2, .5):

```text
Desktop
@ 1 related   ~ 1 background   = 1 queued  |  Y PR #6132 merged  Archive  x      :: ^ < A

Phone
@ 1 related   ~ 1 background   = 1 queued
Y PR #6132 merged  Archive  x
                           :: ^ A
```

## Scenarios

```json
{"version":1,"inputs":["apps/web/components/task/chat/composer-status-item.ts","apps/web/components/task/chat/chat-status-bar.tsx","apps/web/components/task/chat/pr-archive-banners.tsx","apps/web/components/task/chat/pr-archive-banners.test.tsx","apps/web/components/task/chat/queued-ghost-list.tsx","apps/web/components/task/chat/todo-indicator.tsx","apps/web/components/task/chat/task-autopilot-chat-chip.tsx","apps/web/components/task/chat/agent-goal-chip.tsx","apps/web/components/task/chat/background-work/background-work-chip.tsx","apps/web/components/task/chat/background-work/background-work.test.tsx","apps/web/components/task/chat/background-work/wakeup-chip.tsx","apps/web/components/task/task-dependency-chip.tsx","apps/web/components/task/task-dependency-chip.test.tsx","apps/web/components/task/passthrough-toolbar.tsx","apps/web/src/locales/en/task.json","apps/web/e2e/tests/chat/chat-status-bar.spec.ts","apps/web/e2e/tests/chat/mobile-chat-status-bar.spec.ts","apps/web/e2e/tests/task/threads-pr-notice-layout.spec.ts","apps/web/e2e/tests/task/mobile-threads-pr-notice-layout.spec.ts","apps/web/e2e/tests/task/threads-pr-notice-helpers.ts","apps/web/e2e/tests/task/background-work-viewer.spec.ts","apps/web/e2e/tests/task/mobile-background-work-viewer.spec.ts","apps/web/e2e/tests/cli-mode/mobile-passthrough-composer.spec.ts","apps/web/e2e/helpers/claude-shell-identity.ts","apps/web/src/locales/fr/task.json","apps/web/src/locales/ja/task.json","apps/web/src/locales/ko/task.json","apps/web/src/locales/pt-pt/task.json","apps/web/src/locales/zh-cn/task.json","apps/web/src/locales/zh-hk/task.json","apps/web/src/locales/zh-tw/task.json","apps/web/src/locales/pseudo/task.json","docs/specs/agents/requirements/background-work.md","docs/specs/agents/system-design/background-work.md","docs/specs/ui/requirements/composer-action-wrapping.md","docs/specs/ui/system-design/composer-action-wrapping.md","apps/web/components/github/pr-entry-status.test.tsx"],"scenarios":[{"id":"labels-and-tones","ac":["AC-UI-MOBILE-TASK-ACTION-BAR-002.2","AC-UI-MOBILE-TASK-ACTION-BAR-002.3","AC-UI-MOBILE-TASK-ACTION-BAR-002.5"],"owner":"01-apply-quiet-status-items","setup":"render items with one and many entries, failed and waiting dependencies, merged and closed PRs","action":"read text, accessible names and tone","expected":"count-first labels, full accessible names, red only for failed dependencies, concise notices","check":"component tests","surfaces":[]},{"id":"desktop-row","ac":["AC-UI-MOBILE-TASK-ACTION-BAR-002.1","AC-UI-MOBILE-TASK-ACTION-BAR-002.4","AC-UI-MOBILE-TASK-ACTION-BAR-002.5"],"owner":"01-apply-quiet-status-items","setup":"task with todos, a related task, a queued message and a merged PR at 1280px","action":"measure items, focus and activate them, dismiss the notice","expected":"24px borderless items on one line, notice at content width with a divider, actions still work","check":"managed Playwright chat-status-bar.spec.ts","surfaces":["desktop"]},{"id":"phone-row","ac":["AC-UI-MOBILE-TASK-ACTION-BAR-001.1","AC-UI-MOBILE-TASK-ACTION-BAR-001.2","AC-UI-MOBILE-TASK-ACTION-BAR-001.3"],"owner":"01-apply-quiet-status-items","setup":"same task at 320, 393, 640 and 767px, plus a translated closed notice","action":"measure targets, then archive, cancel and dismiss","expected":"notice follows status items, 44px targets, no overlap, clipping or page overflow","check":"managed Playwright mobile-chat-status-bar.spec.ts, mobile-threads-pr-notice-layout.spec.ts and mobile-passthrough-composer.spec.ts","surfaces":["phone"]},{"id":"narrow-tile","ac":["AC-UI-MOBILE-TASK-ACTION-BAR-001.9"],"owner":"01-apply-quiet-status-items","setup":"Threads columns and grid tiles at 360, 384 and 480px in a desktop viewport","action":"measure the notice text and buttons","expected":"readable words, contained buttons, no overlap with other controls","check":"managed Playwright threads-pr-notice-layout.spec.ts","surfaces":["desktop/narrow-tile"]}]}
```

## Verification

The highest-risk failure is the notice collapsing to a column of single characters
in a narrow tile, because its reserved width is removed. The `narrow-tile` scenario
measures the text width to expose it. The scenarios above map to these commands,
run from the repository root:

```bash
pnpm --dir apps install --frozen-lockfile
pnpm --dir apps/web run i18n:zh-hant
pnpm --dir apps/web run i18n:pseudo
pnpm --dir apps/web run i18n:check
pnpm --dir apps/web exec vitest run components/task/chat components/task/task-dependency-chip.test.tsx components/task/passthrough-toolbar.test.tsx
pnpm --dir apps/web run typecheck
pnpm --dir apps/web run lint
pnpm --dir apps/web e2e:run --project chromium e2e/tests/chat/chat-status-bar.spec.ts e2e/tests/task/threads-pr-notice-layout.spec.ts e2e/tests/task/background-work-viewer.spec.ts -- --retries=0
pnpm --dir apps/web e2e:run --no-build --project mobile-chrome e2e/tests/chat/mobile-chat-status-bar.spec.ts e2e/tests/task/mobile-threads-pr-notice-layout.spec.ts e2e/tests/task/mobile-background-work-viewer.spec.ts -- --retries=0
pnpm --dir apps/web e2e:run --no-build --project mobile-chrome e2e/tests/cli-mode/mobile-passthrough-composer.spec.ts -- --retries=0
```

## Files likely touched

- The files listed in the scenario inputs.
- `apps/web/src/locales/*/task.json`

## Dependencies

None.

## Risks

- `display: contents` on the phone status group must not break the rule that hides an empty group.
- Other tests can reference the old labels or removed translation keys; search before running.

## Parallelism

`sequential`

## Inputs

- [Requirements](../../specs/ui/requirements/mobile-task-action-bar.md)
- [Quiet status items design](../../specs/ui/system-design/mobile-task-action-bar.md#quiet-status-items)

## Results

Attempt 2 repeats every check after the four other edited specification files were added to the inputs.

TDD: the three changed unit files first failed 7 of 54 tests on the old labels, notice text and tones, then passed.

The first failures and their disposition:

- `mobile-passthrough-composer.spec.ts` still required a full-width notice. The assertion now matches the new contract and passes.
- `mobile-agent-goal.spec.ts` missed an agent reply once and passed on rerun.
- `mobile-message-queue-management.spec.ts` "Send Now resumes Auto-run" fails here and on an unchanged checkout of `cabaad17fe`. It is not caused by this work.
- `passthrough-toolbar.spec.ts` tooltip assertion expects `Cmd+Shift+Y`; macOS renders `⌘+⇧+Y`. This work does not touch it.

PR fixup: on phones the transcript controls could join the notice row, so a scroll control
appearing moved the transcript by 50px in CI. A new browser assertion failed first and then
passed. `mobile-jump-to-latest.spec.ts` "fits coarse targets" also fails on a clean `origin/main`.
Attempt 3 repeats every check.

```json
[{"id":"labels-and-tones","attempt":1,"revision":"cabaad17fe+dirty","digest":"ac21c54a2b990abcb63d4062f7878d367d8e0974977569c2a4a3f66f057dbb25","verdict":"pass","observed":"255 unit files, 2977 tests passed; i18n check, typecheck and lint passed","evidence":["/Users/cfl12/.cache/kdev-control/runs/quiet-status/vitest.log","/Users/cfl12/.cache/kdev-control/runs/quiet-status/static.log"],"sha256":{"/Users/cfl12/.cache/kdev-control/runs/quiet-status/vitest.log":"70e12a5626fab212d67d12e27317dfadb217866ea4a0f272cc11aaac2ddaa2dc","/Users/cfl12/.cache/kdev-control/runs/quiet-status/static.log":"08f22b1c7f69350bf00fc2c7b295d9c6993dee1abbcbfe822568a2765f22385a"}},{"id":"desktop-row","attempt":1,"revision":"cabaad17fe+dirty","digest":"ac21c54a2b990abcb63d4062f7878d367d8e0974977569c2a4a3f66f057dbb25","verdict":"pass","observed":"24 chromium tests passed, including the quiet-line test","evidence":["/Users/cfl12/.cache/kdev-control/runs/quiet-status/e2e-desktop.log"],"sha256":{"/Users/cfl12/.cache/kdev-control/runs/quiet-status/e2e-desktop.log":"2c81b84249896b4ed5533a7a9f8f504f7214e5226e43630c48b1fcf79c5616cb","/Users/cfl12/.cache/kdev-control/runs/quiet-status/desktop.png":"34be0f8b28ae4fc4cd186875cbe6709e992f3847f1dfe67f4f04749b0d9cbf63"},"review":{"desktop":{"capture":"/Users/cfl12/.cache/kdev-control/runs/quiet-status/desktop.png","simplicity_verdict":"pass","simplicity":"Status and PR notice read as one line; Archive and dismiss stay one click","visual_verdict":"pass","visual":"Borderless items share one baseline with a divider before the notice; no clipping"}}},{"id":"phone-row","attempt":1,"revision":"cabaad17fe+dirty","digest":"ac21c54a2b990abcb63d4062f7878d367d8e0974977569c2a4a3f66f057dbb25","verdict":"pass","observed":"18 mobile-chrome tests passed, including passthrough","evidence":["/Users/cfl12/.cache/kdev-control/runs/quiet-status/e2e-mobile.log"],"sha256":{"/Users/cfl12/.cache/kdev-control/runs/quiet-status/e2e-mobile.log":"815ef19b781514f3bcb8b3a11c56107ba76e443ba5300e6df1a5e6aabea8612d","/Users/cfl12/.cache/kdev-control/runs/quiet-status/phone.png":"2fb9bf39a82a798f441ef35585560466666d56431ad39c7fa05fc2e8fab7cfdd"},"review":{"phone":{"capture":"/Users/cfl12/.cache/kdev-control/runs/quiet-status/phone.png","simplicity_verdict":"pass","simplicity":"Notice follows status items and keeps direct Archive and dismiss","visual_verdict":"pass","visual":"Notice uses only its content width; no overlap or page overflow"}}},{"id":"narrow-tile","attempt":1,"revision":"cabaad17fe+dirty","digest":"ac21c54a2b990abcb63d4062f7878d367d8e0974977569c2a4a3f66f057dbb25","verdict":"pass","observed":"5 threads-pr-notice-layout tests passed in columns and grid","evidence":["/Users/cfl12/.cache/kdev-control/runs/quiet-status/e2e-narrow.log"],"sha256":{"/Users/cfl12/.cache/kdev-control/runs/quiet-status/e2e-narrow.log":"b0e7cd0229341812bc2887a7d9cda3dc13898fc8a0ad63aaaeafb2579618e1d8","/Users/cfl12/.cache/kdev-control/runs/quiet-status/narrow.png":"9fb63b8910faddb600c035a2202f78c97ceac47dd907612cf7bc7d4d174f31ee"},"review":{"desktop/narrow-tile":{"capture":"/Users/cfl12/.cache/kdev-control/runs/quiet-status/narrow.png","simplicity_verdict":"pass","simplicity":"Notice actions remain visible beside transcript controls","visual_verdict":"pass","visual":"Text stays on readable lines; Done wraps to its own row without overlap"}}},{"id":"labels-and-tones","attempt":2,"resolution":"repeated after adding edited specification files to the inputs","revision":"cabaad17fe+dirty","digest":"2e493e7ab99d08e376f623a9ca13d5c19bd2593a8f4b0822622080ecd6e13dd3","verdict":"pass","observed":"Unit tests, i18n check, typecheck and lint passed","evidence":["/Users/cfl12/.cache/kdev-control/runs/quiet-status/attempt-2/vitest.log","/Users/cfl12/.cache/kdev-control/runs/quiet-status/attempt-2/static.log"],"sha256":{"/Users/cfl12/.cache/kdev-control/runs/quiet-status/attempt-2/vitest.log":"10106b55299154c8fcdfbe7588673eb849454b5255041552c0dc9641bdfa2e31","/Users/cfl12/.cache/kdev-control/runs/quiet-status/attempt-2/static.log":"08f22b1c7f69350bf00fc2c7b295d9c6993dee1abbcbfe822568a2765f22385a"}},{"id":"desktop-row","attempt":2,"resolution":"repeated after adding edited specification files to the inputs","revision":"cabaad17fe+dirty","digest":"2e493e7ab99d08e376f623a9ca13d5c19bd2593a8f4b0822622080ecd6e13dd3","verdict":"pass","observed":"19 chromium tests passed, including the quiet-line test","evidence":["/Users/cfl12/.cache/kdev-control/runs/quiet-status/attempt-2/e2e-desktop.log"],"sha256":{"/Users/cfl12/.cache/kdev-control/runs/quiet-status/attempt-2/e2e-desktop.log":"d603e08b207a339c34e7006a33dbe6fbbd89eac3da2c95e66fc53c713784b7f1","/Users/cfl12/.cache/kdev-control/runs/quiet-status/attempt-2/desktop.png":"2b13ff1a241302b508abdac21825e73845e05a6befb587a86dfacc7e908fa4b7"},"review":{"desktop":{"capture":"/Users/cfl12/.cache/kdev-control/runs/quiet-status/attempt-2/desktop.png","simplicity_verdict":"pass","simplicity":"Status and PR notice read as one line with direct Archive and dismiss","visual_verdict":"pass","visual":"Borderless items share one baseline with a divider before the notice; no clipping"}}},{"id":"phone-row","attempt":2,"resolution":"repeated after adding edited specification files to the inputs","revision":"cabaad17fe+dirty","digest":"2e493e7ab99d08e376f623a9ca13d5c19bd2593a8f4b0822622080ecd6e13dd3","verdict":"pass","observed":"18 mobile-chrome tests passed, including passthrough","evidence":["/Users/cfl12/.cache/kdev-control/runs/quiet-status/attempt-2/e2e-mobile.log"],"sha256":{"/Users/cfl12/.cache/kdev-control/runs/quiet-status/attempt-2/e2e-mobile.log":"80ec4542231d4c6b43397b5aef479bee0ed77af5f34a3ec12b669d5eb1d6288f","/Users/cfl12/.cache/kdev-control/runs/quiet-status/attempt-2/phone.png":"84c7632066506b4b533051d4219ceb3f5de6153b0962c377478a10473d769d64"},"review":{"phone":{"capture":"/Users/cfl12/.cache/kdev-control/runs/quiet-status/attempt-2/phone.png","simplicity_verdict":"pass","simplicity":"Notice follows status items and keeps direct actions","visual_verdict":"pass","visual":"Notice uses only its content width; no overlap or page overflow"}}},{"id":"narrow-tile","attempt":2,"resolution":"repeated after adding edited specification files to the inputs","revision":"cabaad17fe+dirty","digest":"2e493e7ab99d08e376f623a9ca13d5c19bd2593a8f4b0822622080ecd6e13dd3","verdict":"pass","observed":"5 narrow tile tests passed in columns and grid","evidence":["/Users/cfl12/.cache/kdev-control/runs/quiet-status/attempt-2/e2e-narrow.log"],"sha256":{"/Users/cfl12/.cache/kdev-control/runs/quiet-status/attempt-2/e2e-narrow.log":"3bee1a8e893abf0414d1941565520a663603123c3da86e54ac876ba2e47bf959","/Users/cfl12/.cache/kdev-control/runs/quiet-status/attempt-2/narrow.png":"33f4e0ad93ca82134e125a17113e1a754ad6b272b0d32779cd9e65afe3715487"},"review":{"desktop/narrow-tile":{"capture":"/Users/cfl12/.cache/kdev-control/runs/quiet-status/attempt-2/narrow.png","simplicity_verdict":"pass","simplicity":"Notice actions stay visible beside transcript controls","visual_verdict":"pass","visual":"Text stays on a readable line with contained controls"}}},{"id":"labels-and-tones","attempt":3,"resolution":"repeated after PR review and CI fixes","revision":"eb67a7149e+dirty","digest":"fb3010b86badc7b87a66561acf49e110efaaea17641174e1283e824c24d24bd2","verdict":"pass","observed":"3913 unit tests, i18n check, typecheck and lint passed","evidence":["/Users/cfl12/.cache/kdev-control/runs/quiet-status/attempt-3/vitest.log","/Users/cfl12/.cache/kdev-control/runs/quiet-status/attempt-3/static.log"],"sha256":{"/Users/cfl12/.cache/kdev-control/runs/quiet-status/attempt-3/vitest.log":"2e9b5447340a0d11c459995965c1b39b322b8dbd32e2283ed7fa389b9dc471c7","/Users/cfl12/.cache/kdev-control/runs/quiet-status/attempt-3/static.log":"a4e50afcdfd27c5f9e47724862df20c5c086e0a1bf0324932833844c7fb8416d"}},{"id":"desktop-row","attempt":3,"resolution":"repeated after PR review and CI fixes","revision":"eb67a7149e+dirty","digest":"fb3010b86badc7b87a66561acf49e110efaaea17641174e1283e824c24d24bd2","verdict":"pass","observed":"19 chromium tests passed, with dependency focus reached by Tab","evidence":["/Users/cfl12/.cache/kdev-control/runs/quiet-status/attempt-3/e2e-desktop.log"],"sha256":{"/Users/cfl12/.cache/kdev-control/runs/quiet-status/attempt-3/e2e-desktop.log":"56ff17344ac9f4a6bc22d80eb8993c141b0d1e1a70d38ab1582582b8669d1421","/Users/cfl12/.cache/kdev-control/runs/quiet-status/attempt-3/desktop.png":"bbc654788fddc9fb70126a9718635aada54ca8ef466f9a2edd1a4be70031aac8"},"review":{"desktop":{"capture":"/Users/cfl12/.cache/kdev-control/runs/quiet-status/attempt-3/desktop.png","simplicity_verdict":"pass","simplicity":"Status and PR notice read as one line with direct actions","visual_verdict":"pass","visual":"Borderless items share one baseline with a divider; no clipping"}}},{"id":"phone-row","attempt":3,"resolution":"repeated after PR review and CI fixes","revision":"eb67a7149e+dirty","digest":"fb3010b86badc7b87a66561acf49e110efaaea17641174e1283e824c24d24bd2","verdict":"pass","observed":"19 mobile-chrome tests passed; transcript controls stay below the notice","evidence":["/Users/cfl12/.cache/kdev-control/runs/quiet-status/attempt-3/e2e-mobile.log"],"sha256":{"/Users/cfl12/.cache/kdev-control/runs/quiet-status/attempt-3/e2e-mobile.log":"4173f48dca752701ac416121b5fb76d5fcd70287933d1606c396f839a2dfd216","/Users/cfl12/.cache/kdev-control/runs/quiet-status/attempt-3/phone.png":"7f7725f7ac2fd35a9708f9e6904916221074f1370869fa972817ad631bf2e8b8"},"review":{"phone":{"capture":"/Users/cfl12/.cache/kdev-control/runs/quiet-status/attempt-3/phone.png","simplicity_verdict":"pass","simplicity":"Notice follows status items; scroll controls have their own row","visual_verdict":"pass","visual":"Notice uses its content width; no overlap or overflow"}}},{"id":"narrow-tile","attempt":3,"resolution":"repeated after PR review and CI fixes","revision":"eb67a7149e+dirty","digest":"fb3010b86badc7b87a66561acf49e110efaaea17641174e1283e824c24d24bd2","verdict":"pass","observed":"5 narrow tile tests passed in columns and grid","evidence":["/Users/cfl12/.cache/kdev-control/runs/quiet-status/attempt-3/e2e-narrow.log"],"sha256":{"/Users/cfl12/.cache/kdev-control/runs/quiet-status/attempt-3/e2e-narrow.log":"c1ef6426d8415bcf26c1171714f7a86b2d20bce639d2d36707b2c5eadaf1dd3c","/Users/cfl12/.cache/kdev-control/runs/quiet-status/attempt-3/narrow.png":"95b9170992d9c6336544e36349ed5f6870c6222997cd156dc1f503c09d5e4b81"},"review":{"desktop/narrow-tile":{"capture":"/Users/cfl12/.cache/kdev-control/runs/quiet-status/attempt-3/narrow.png","simplicity_verdict":"pass","simplicity":"Notice actions stay visible beside transcript controls","visual_verdict":"pass","visual":"Text stays on a readable line with contained controls"}}}]
```
