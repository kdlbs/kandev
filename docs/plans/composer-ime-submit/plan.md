---
created: 2026-12-29
status: complete
requirements:
  - REQ-UI-COMPOSER-IME-SUBMIT-001
system_design:
  - ../../specs/ui/system-design/composer-ime-submit.md
legacy_specs: []
---

# Implementation Plan: Composer IME Submit

## Overview

Typing Korean in the shared chat composer required pressing Cmd/Ctrl+Enter twice
to send: the first press only ended the IME composition, and the second reached
the TipTap submit keymap. The fix admits the configured submit chord before
ProseMirror's composition guard while preserving every existing submit and
plain-Enter decision.

## Root cause

TipTap compiles `addKeyboardShortcuts` into ProseMirror `keymap` bindings. In
`prosemirror-view` 1.42.3, `editHandlers.keydown` returns through
`inOrNearComposition` before running `handleKeyDown` while `view.composing` is
true, and on Safari within 500 ms of `compositionend`. A Cmd/Ctrl+Enter press
during composition therefore never reached the `Mod-Enter` binding in
`use-tiptap-editor.ts`.

## Approach

Move the submit extension into `tiptap-submit-keymap.ts`. Register a
ProseMirror plugin `handleDOMEvents.keydown` that runs before
`editHandlers.keydown`, admits Enter by `key` or `code` with Meta/Ctrl and
without Alt/Shift, reuses `decideSubmitShortcut` for `mod-enter`, and prevents
the default editor action when handled. Flush the view's DOM observer before
submitting so pending composition text reaches editor state and the parent
draft ref first. Suppress a companion Enter keydown from the same physical
press until keyup or blur. Keep plain Enter on the existing TipTap keymap and
leave non-TipTap composers unchanged.

## Scope

### In scope

- Shared TipTap chat composer used by task chat and Quick Chat.
- Active composition, legacy 229/`Process`, Safari post-composition timing,
  companion Korean-Chrome keydown, ordinary Cmd/Ctrl+Enter, disabled and
  `submitKey: enter` compatibility.
- Mounted editor regression tests and desktop Chromium Playwright coverage with
  fresh screenshots of the existing composer.

### Out of scope

- Quick Chat setup, clarification answers, diff comments, task creation,
  command palette, and other text fields with their own composition guards.
- IME rendering, candidate windows, physical OS IME behavior, default submit
  preference changes, and non-chat submit controls.
- Backend, persistence, public API, copy, or layout changes.

## Work orders

- [x] [Task 01: Submit the chat composer once during IME composition](task-01-ime-submit.md)

## Verification results

- RED: the new Playwright test failed on the pre-fix production file because
  the composer stayed non-empty after one Cmd/Ctrl+Enter during composition.
- GREEN: the targeted Vitest suite, full web lint, typecheck, e2e build, and
  the new plus related chat Playwright tests passed.
- A broad `components/task/chat components/quick-chat` run passed 3293 tests;
  five unrelated locale/time tests failed identically standalone before and
  after this change.
- Requirements, system design, plan, work order, catalog, spec lint,
  documentation coverage preflight, and whitespace checks passed.
- Two fresh desktop screenshots of the existing composer were captured,
  inspected, and compressed; no layout change is introduced.
- After rebasing onto `origin/main` at `a37e69ed4`, the targeted Vitest suite
  (76 tests), full web lint, typecheck, 9 related Playwright tests, and the
  documentation checks passed again.
- Greptile review found that the shortcut could submit stale text when IME DOM
  mutations had not yet flushed into editor state. A mounted regression
  reproduced this synchronously (`안녕` submitted instead of `안녕하세요`); the
  submit branch now flushes `domObserver` first. The final targeted Vitest
  suite (77 tests), 10 related Playwright tests, full lint, and typecheck
  passed on the updated tree.

## Risks

- Browsers expose different Enter sequences during IME composition; the
  implementation accepts `key`, `code`, legacy 229, and companion keydowns
  rather than relying on one key variant.
- A synthetic Playwright composition proves event routing and single-submit
  behavior, not physical OS IME rendering.
- The companion-keydown suppression depends on a keyup or blur to clear; a
  lost keyup without blur would delay the next chord until either event.
