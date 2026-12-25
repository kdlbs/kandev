---
created: 2026-12-24
status: implemented
requirements:
  - REQ-UI-MOBILE-TASK-ACTION-BAR-001
  - REQ-UI-MOBILE-TASK-ACTION-BAR-002
system_design:
  - ../../specs/ui/system-design/mobile-task-action-bar.md
legacy_specs: []
---

# Implementation Plan: Quiet Composer Status Items

## Overview

Give every status item above the chat composer one borderless style, and turn the
terminal PR banner into an inline item. The user chose this option ("B. Quiet
inline") from four mockups. One work order covers it because the style, labels,
and notice placement share the same files and the same rendered checks.

## Scope

### In scope

- One shared style for todo, autopilot, dependency, goal, background, wakeup, and queue items.
- Count-first labels for related tasks and background work, in all locales.
- Inline merged and closed PR notices in chat, Threads, and passthrough.

### Out of scope

- The right-hand transcript controls, workflow action, and PR/MR CI chips.
- Queue panel, background activity panel, and disclosure contents.
- Archive eligibility, confirmation, and dismissal persistence.
- Publication is deferred to the assigned PR step.

## Technical approach

- Add `composer-status-item.ts` in `apps/web/components/task/chat/` with the shared classes.
- Replace local pill classes in the eight components named in the design.
- Move `ChatStatusBarArchiveBanners` into the status group and remove the separate slot.
- Use the existing concise `*NoticeMobile` translation values at every width. Keep
  the `prMergedNotice` family as the key names and delete the `Mobile` variants.
- Shorten `taskDependencyRelatedCount` and replace `backgroundPill` with a plural key.

This is the simplest sufficient approach: class constants and translation values,
with no new component, state, or setting.

## ASCII UI preview

UI-01: Desktop chat, one of each item, merged PR (AC 002.1, .2, .5)

```text
Before (28/26/21px pills, stretched banner)
(@ 1 related task) (Background 1) (= 1 queued) [Y PR #6132 has been merged. You can...  Archive x]  :: ^ < A
+--------------------------------------------------------------------------------------------------+
| Queue instructions to the agent...                                                               |

After
@ 1 related   ~ 1 background   = 1 queued  |  Y PR #6132 merged  Archive  x                 :: ^ < A
+--------------------------------------------------------------------------------------------------+
| Queue instructions to the agent...                                                               |
```

UI-02: Phone, 393px, same state (AC 001.1, .2, .3)

```text
@ 1 related   ~ 1 background   = 1 queued
Y PR #6132 merged  Archive  x
                           :: ^ A
+----------------------------------------+
| Queue instructions to the agent...     |
```

UI-03: States that use color (AC 002.3)

```text
! 1 blocked by (red, failed)   = 10 queued · full (amber)   Y PR #6132 merged (purple)
```

Required: item order, no borders or resting fills, the divider on desktop only,
and whole items wrapping. Icons, spacing, and line breaks are illustrative.
On phones each item keeps a 44px target, which is invisible without a border.

## Tests

| Criteria | Evidence |
| --- | --- |
| 001.1, 002.5 | `pr-archive-banners.test.tsx`: concise text for one and many PRs, merged and closed |
| 002.2 | `task-dependency-chip.test.tsx`, `background-work.test.tsx`: labels and accessible names |
| 002.3 | `task-dependency-chip.test.tsx`: failed versus waiting tone |

## E2E tests

| Criteria | File | Project |
| --- | --- | --- |
| 002.1, .2, .4, .5 | `e2e/tests/chat/chat-status-bar.spec.ts` | chromium |
| 001.1, .2, .3 | `e2e/tests/chat/mobile-chat-status-bar.spec.ts` | mobile-chrome |
| 001.9 | `e2e/tests/task/threads-pr-notice-layout.spec.ts` | chromium |
| 001.1 | `e2e/tests/task/mobile-threads-pr-notice-layout.spec.ts` | mobile-chrome |
| 001.1 | `e2e/tests/cli-mode/mobile-passthrough-composer.spec.ts` | mobile-chrome |

## Work orders

- [x] [Task 01: Apply quiet status items](task-01-apply-quiet-status-items.md)

## Verification results

Unit, i18n, typecheck, lint and the listed browser tests passed on 2026-12-24. Details and unrelated failures are in Task 01.

Package gates, run from the repository root: `python3 scripts/lint-spec-files.py --all`,
`python3 scripts/list-docs.py validate`, `git diff --check` and the implement
`plan.py handoff` check all passed.

## Risks

- Existing browser tests assert the old full-width phone notice and old label text.
  They change with the contract and must not be loosened further.
- Borderless items look less clickable. The hover fill and focus ring mitigate this.
