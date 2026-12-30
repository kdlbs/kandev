---
created: 2026-12-29
status: implemented
requirements:
  - REQ-UI-MARKDOWN-PREVIEW-WIDTH-001
system_design:
  - ../../specs/ui/system-design/markdown-preview-width.md
legacy_specs: []
---

# Implementation Plan: Markdown preview width

## Overview

[Issue #6406](https://github.com/kdlbs/kandev/issues/6406) adds a reading preference.
Source inspection shows both preview wrappers always use max-w-3xl. Open a long README
and a rendered Markdown diff, then widen each inner area past 64rem. The body still
stops at 48rem. The existing opening switch only selects the initial file mode.

## Scope

Implement the [account preference](../../specs/ui/requirements/markdown-preview-width.md)
in one vertical work order. Apply accepted changes immediately through Settings Save.

Keep the optional toolbar shortcut, raw source, opening policy, global Markdown styles
and diff extraction outside this change. Publication is deferred to the assigned PR step.

## Technical approach

First round-trip markdown_preview_width through internal/user/store/sqlite.go,
the user DTO and service, backendapp/boot_state_mappers.go and settingscatalog/defaults.go.
Then extend lib/ssr/user-settings.ts and the Editors contributor. Bind both wrappers
to one useMarkdownPreviewWidthClass hook. This keeps the existing JSON store, save coordinator
and renderer. Update the Markdown paragraph in docs/public/developer-tools.md.

## ASCII UI preview

UI-01. Terminal & Editors, desktop draft and phone draft (.1, .4, settings journey).

```text
Desktop                                  Phone
Editors                                  Editors
Open Markdown files in Preview [Off]     Open Markdown files in Preview
Markdown preview width      [Wide v]     [Off]
  Compact / Wide / Full                  Markdown preview width
                                         [Wide             v]
          [Reset] [Save changes]         [Reset] [Save changes]
```

The row scrolls with Editors. Keep actions fixed while dirty. On failure retain Wide,
show the route error and keep Save available. Choices appear when expanded.
Order and phone stacking matter. Spacing and copy are illustrative.

UI-02. Files > Preview and Review > Preview markdown, same roomy panel (.2, .3, live journey).

```text
Before / Compact |[body 48rem      ]            |
Saved Wide       |[body 64rem             ]     |
Saved Full       |[body fills inner space      ]|
Phone, any mode  |[body fits]|
```

Only the body cap changes. Keep existing insets and scrolling. Narrow panels can look
identical across choices, so check the computed maximum too.

## Tests

- .3: internal/user/store/markdown_preview_test.go, TestMarkdownPreviewWidth, then controller and boot projection tests. Extend lib/ssr/user-settings.test.ts for partial and unknown values.
- .1 and .4: components/settings/settings-dirty.test.ts, width-only dirty and reset, plus real save failure below.
- .2: measure rendered bodies in the live journey.

## E2E tests

Extend e2e/tests/settings/{,mobile-}markdown-default-preview.spec.ts for .1-.4
and e2e/tests/review/{,mobile-}review-markdown-preview.spec.ts for .2-.3.
Use chromium and mobile-chrome respectively. See the work order for exact commands.

## Work orders

- [x] [Task 01: Persist and apply preview width](task-01-preview-width.md)

## Verification results

Passed focused Go checks, settings catalog verification, 127 frontend tests, typecheck, localization, changed-file lint and public documentation validation. All three Chromium and three mobile Chrome cases passed. See the work order for measurements, recovery checks and capture references.

The review follow-up passed 19 targeted frontend tests, four Go package checks, typecheck, lint, both desktop Review repetitions, two desktop Settings tests and three mobile cases. A separate disposable checkout returned to its clean baseline on both seed cycles. PR #6431's save-race fixup passed 20 targeted settings tests, web typecheck, changed-file Oxlint, desktop and phone Settings E2E, documentation validation and spec lint. A Compact draft selected while Wide was saving remained dirty against the new baseline.

## Risks

A successful save can mask a stale mounted Review body or missing boot field.
Check both before reload and after independent readback. A narrow viewport alone hides this failure.
