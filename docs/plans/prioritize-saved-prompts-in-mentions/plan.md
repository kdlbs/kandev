---
created: 2026-12-12
status: implemented
requirements:
  - REQ-UI-COMPOSER-MENTION-RECENCY-001
system_design:
  - ../../specs/ui/system-design/composer-mention-recency.md
legacy_specs: []
---

# Prioritize saved prompts in mentions

## Overview

Put matching saved prompts at the top of the shared chat `@` menu. One work
order covers the ranking function, desktop and phone tests, and the saved-prompt
guide.

## Scope

Task chat, Quick Chat, and passthrough chat use the same result order on desktop
and phone. This package covers the mixed chat picker. The prompt-only editors,
other suggestion triggers, candidate lookup, and prompt delivery are outside its
scope.

## Technical approach

Apply a stable partition in `rankMentionItems` after the current filter and
rank. Preserve the relative order within saved prompts and within the other
rows. Apply the partition when the browser has no valid history. Use the same
rank call in `TipTapInput` and the existing `MentionMenu` and `PopupMenu`.

## ASCII UI preview

### UI-01 · Mixed chat mention results

Type `@release` in the composer. This example includes a recent task and a
matching saved prompt with a weaker text match.

```text
Current                         Proposed
+-------------------------+     +-------------------------+
| Release task            |     | Draft release notes     |
| Draft release notes     |     | Release task            |
| draft-release.md        |     | draft-release.md        |
+-------------------------+     +-------------------------+
  @release                        @release
```

The left view follows the current rank for this example. The right view shows
the required order for
[AC-UI-COMPOSER-MENTION-RECENCY-001.9](../../specs/ui/requirements/composer-mention-recency.md#requirements).
Labels and spacing are examples. The existing popup contains the scrolling
result list. The same row composition and caret anchor apply on phones. Reuse
the viewport containment and 44px touch rows from the
[existing overlay design](../../specs/ui/system-design/composer-suggestion-overlays.md).
Select a row by keyboard, pointer, or touch. The ranking change requires no
new motion, label, or control.

## Tests

Extend `apps/web/lib/chat-mention-recency.test.ts`.

- Check bare `@` with no history, including prompt, task, file, and Plan rows.
- Check a typed query where an eligible prompt beats stronger task and file
  matches with recent selections. Exclude an unmatched prompt. Preserve
  recency and stable text order within each set of results.
- Update the existing filtered-query Plan case and keep a no-prompt case that
  checks the order of task, file, and Plan rows. Keep history and identity
  coverage.

These checks cover `AC-UI-COMPOSER-MENTION-RECENCY-001.1` through `.3`, `.5`,
`.6`, `.9`, and `.10`. Existing selection and identity checks cover `.4` and
`.7`.

## E2E tests

| Project and existing test | Planned evidence |
| --- | --- |
| `chromium` · `tests/chat/mention-recency.spec.ts` · ranks saved prompts first and preserves task recency after reload | Seed a matching saved prompt. Check it leads, including after reload. Check the original two tasks still change relative order after selection. |
| `mobile-chrome` · `tests/chat/mobile-mention-recency.spec.ts` · touch selection uses the shared recency order in the mobile popup | Add a matching task to the existing two-prompt flow. Check prompt rows lead in the mixed list and that tapping the weaker prompt still inserts it and changes prompt recency. |

The browser checks cover `AC-UI-COMPOSER-MENTION-RECENCY-001.8` and `.9`. Use the
existing mobile popup as the rendered reference.

## Work orders

- [x] [Task 01 · Rank saved prompts first](task-01-rank-saved-prompts-first.md)

## Verification results

The 30 focused unit tests and both browser tests passed. The browser tests
confirm task recency after reload and prompt insertion by touch. See the work
order for the commands and results.

## Risks

The Plan action has a fixed index before the final partition. Its displayed
index can move when prompts pass it. Keep the existing relative order among
all remaining rows.

## Public documentation

The saved-prompt chat instructions now describe the result order.
[Developer tools](../../public/developer-tools.md#saved-prompts)
