---
status: active
system: ui
created: 2026-12-29
owners:
  - kandev
---

# Composer IME Submit Requirements

## Overview

UI owns the shared chat composer used by task chat and Quick Chat. When the
configured submit key is Cmd/Ctrl+Enter, a user composing Korean or another IME
draft must be able to send that draft with one press instead of pressing the
chord twice.

## Requirements

### REQ-UI-COMPOSER-IME-SUBMIT-001: Submit during IME composition with the configured chord

**Intent:** Let people send the current draft with one configured Cmd/Ctrl+Enter
press while an IME composition is active, without changing what plain Enter
does for composition confirmation.

#### Acceptance criteria

- **AC-UI-COMPOSER-IME-SUBMIT-001.1:** While an IME composition is active in the
  shared TipTap chat composer and the configured submit key is Cmd/Ctrl+Enter,
  one Cmd/Ctrl+Enter chord shall submit the current draft once without requiring
  a separate composition-confirmation press.
- **AC-UI-COMPOSER-IME-SUBMIT-001.2:** The submitted draft shall include the
  currently composed text, including text the IME has written to the DOM but
  ProseMirror has not yet applied to editor state. The chord shall not insert a
  line break or other editor content.
- **AC-UI-COMPOSER-IME-SUBMIT-001.3:** The shortcut shall be admitted when the
  keydown reports `isComposing`, legacy `keyCode` 229, or an Enter `code` with a
  non-Enter `key`, and when a Safari-style keydown arrives after
  `compositionend`. Meta+Enter and Ctrl+Enter shall match; Alt or Shift chords
  shall not match.
- **AC-UI-COMPOSER-IME-SUBMIT-001.4:** One physical key press shall submit at
  most once, including when the browser emits a companion non-composing Enter
  keydown after composition commits. After keyup, a later press shall submit
  again.
- **AC-UI-COMPOSER-IME-SUBMIT-001.5:** Existing submit policy shall remain
  unchanged: a disabled composer consumes the chord without submitting,
  suggestion-menu and prompt-suggestion behavior keep their existing decision
  rules, `submitKey: enter` leaves modifier+Enter as a hard break, and plain
  Enter remains available to IME confirmation, suggestion menus, and newline
  behavior.
- **AC-UI-COMPOSER-IME-SUBMIT-001.6:** Task chat and Quick Chat shall share
  this behavior on desktop; touch submission, composer layout, copy, and
  non-TipTap composers shall remain unchanged.

## Out of scope

- IME rendering, candidate windows, or physical keyboard behavior owned by the
  OS or browser.
- Quick Chat setup, clarification answers, diff comments, task creation, command
  palette, or other text fields that retain their existing composition guards.
- Default submit-key preferences, public docs, backend transport, persistence,
  or local validation.
- Reload or recovery behavior after submission.

## Implementation Plans

- [Composer IME submit](../../../plans/composer-ime-submit/plan.md)
