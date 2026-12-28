---
status: current
system: ui
requirements:
  - REQ-UI-COMPOSER-IME-SUBMIT-001
---

# Composer IME Submit System Design

## Purpose and boundaries

UI owns keyboard submission and IME admission in the shared TipTap chat
composer under `apps/web/components/task/chat`, used by task chat and Quick
Chat. Message delivery, queueing, persistence, and session state remain with the
existing submit handlers. This design does not change generic shortcut hooks,
non-TipTap composers, or the composer's rendered layout.

## Requirement mapping

| Requirement | Design sections |
| --- | --- |
| `REQ-UI-COMPOSER-IME-SUBMIT-001` | Root cause, Event admission, Submit decision, Companion keydown suppression, Compatibility, Verification |

## Root cause

TipTap compiles `addKeyboardShortcuts` into `prosemirror-keymap` `handleKeyDown`
bindings. In `prosemirror-view` 1.42.3, `editHandlers.keydown` returns early
through `inOrNearComposition(view, event)` before running `handleKeyDown` when
`view.composing` is true, or on Safari within 500 ms after `compositionend`.
A Ctrl/Cmd+Enter press during IME composition therefore never reaches the
TipTap submit keymap. Composition ends on that press, and a second press is
needed to submit.

## Event admission

`createSubmitKeymapExtension` in `tiptap-submit-keymap.ts` registers a
ProseMirror plugin with `handleDOMEvents.keydown`. ProseMirror calls
`handleDOMEvents` before `editHandlers.keydown`, independent of
`view.composing`, so this handler observes the chord during composition and in
Safari's post-compositionend window.

`isSubmitModEnter` accepts Enter when `key === "Enter"`, `code === "Enter"`, or
`code === "NumpadEnter"`, which also admits IME events that report
`key: "Process"` or legacy `keyCode` 229. It rejects Alt and Shift chords and
requires Meta or Ctrl. The handler is not an IME confirmation guard: it
intentionally owns Cmd/Ctrl+Enter while composition is active.

## Submit decision

The DOM handler reuses `decideSubmitShortcut` with `pressed: "mod-enter"`:
disabled composers return `consume-noop`, `submitKey: "enter"` returns `defer`,
and `submitKey: "cmd_enter"` returns `submit`. A deferred chord is left
unconsumed so the tooltip and hard-break behavior stay unchanged. A handled
chord calls `preventDefault` to suppress newline or hard-break insertion and,
for `submit`, calls `submitWithPromptSuggestion` using the current editor
content. Plain Enter remains in `addKeyboardShortcuts` only, so IME
confirmation, suggestion selection, and newline behavior are untouched.

Because `handleDOMEvents` runs before ProseMirror's own keydown prelude, the
submit branch first flushes the view's DOM observer (`domObserver.flush()`).
That applies pending composition DOM mutations to editor state and runs
TipTap's synchronous `onUpdate`, which updates the parent draft ref before
`submitWithPromptSuggestion` reads it. Without this flush, a chord delivered
in the same task as the IME's last DOM update could submit the previous text.

## Companion keydown suppression

Korean Chrome can emit a second, non-composing Enter keydown after the
composition-ending keydown for one physical press. The plugin sets a local
`swallowCompanionKeydown` flag when it handles a submitting chord, prevents and
consumes Enter keydowns until a keyup or blur clears the flag. This makes one
physical press submit once without blocking a later ordinary press.

## Failure and recovery

The design adds no timers, storage, network state, or retry policy. If the
submit handler rejects or keeps an in-flight submission, the existing composer
state machine owns recovery and draft preservation. Clearing the editor after a
successful submit continues through the existing submit path; composition
cleanup and focus restoration remain owned by ProseMirror and
`useSyncDisabledState`.

## Compatibility

- The change is local to the shared TipTap chat composer; task chat and Quick
  Chat receive it together.
- Existing prompt-suggestion, suggestion-menu, disabled, and `submitKey: enter`
  decisions are reused rather than reimplemented.
- Other text fields with their own composition guards are outside this
  contract, including Quick Chat setup, clarification answers, diff comments,
  task creation, and the command palette.
- No public API, settings, localization, persistence, backend, security, or
  observability contract changes.

## Verification

- Mounted TipTap editor tests cover active composition with `isComposing`,
  pending DOM-only composition text flushed before submit, legacy 229/`Process`,
  ordinary Cmd+Enter, the Korean Chrome companion keydown followed by keyup and
  a later press, and hard-break preservation under `submitKey: enter`.
- Pure decision and event-matcher tests cover modifier and key-code matrices.
- Desktop Chromium Playwright coverage in
  `e2e/tests/chat/composer-ime-submit.spec.ts` exercises the rendered task chat
  composer with a synthesized active composition and the companion keydown.
  Browser-synthesized events cover routing and single-submission behavior, not
  physical OS IME integration.

## Implementation Plans

- [Composer IME submit](../../../plans/composer-ime-submit/plan.md)
