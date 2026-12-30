---
created: 2026-12-30
status: implemented
requirements:
  - REQ-TASKS-CLARIFICATION-RESPONSE-RELIABILITY-003
system_design:
  - ../../specs/tasks/system-design/clarification-response-reliability.md
legacy_specs: []
---

# Implementation Plan: Submit key in question forms

## Overview

The question form always shows "Enter" and always saves on plain Enter, also when
the chat submit setting is Cmd/Ctrl+Enter, the default. In a form with several
questions the shown key then never sends. Make the custom answer follow the
[setting](../../specs/tasks/requirements/clarification-response-reliability.md#req-tasks-clarification-response-reliability-003-answer-keys-follow-the-chat-submit-setting)
in one web-only change.

## Scope

### In scope

- The keys, the hints and the update placeholder of the custom answer.
- The key inside the Send button of a single question.
- Two texts in every supported locale and one paragraph in the public docs.

### Out of scope

- The setting itself, its default, and the composer.
- Choice buttons, number keys, Escape, and the header Submit button.
- A new action for Enter on the last answer when Enter is the submit key.

## Technical approach

`ClarificationCustomInput` reads `chatSubmitKey` from the store. `buildCustomInputKeyDown`
leaves plain Enter to the textarea under `cmd_enter`. `handleModifiedEnter` uses the
existing `finalSubmitDisabled` value: while the form cannot be sent it saves the
answer through `onSubmit`, which already moves on, otherwise it requests the final
submit. From the last question `onSubmit` then opens the first one without an answer. The hints use `formatShortcut` with the existing `SHORTCUTS.SUBMIT` pair.

## ASCII UI preview

UI-01. Custom answer row in a form with several questions, desktop. Covers
AC-TASKS-CLARIFICATION-RESPONSE-RELIABILITY-003.4.

```text
Setting Cmd/Ctrl+Enter
  [ Or type a custom answer...      @  [ <- Ctrl+Enter ] <- newline ]
Setting Enter (as before)
  [ Or type a custom answer...      @  [ <- Enter ] shift <- newline ]
```

UI-02. The same row for a single question, desktop. Covers
AC-TASKS-CLARIFICATION-RESPONSE-RELIABILITY-003.4.

```text
Setting Cmd/Ctrl+Enter
  [ first line                      @  [ Send Ctrl+Enter ] ]
Setting Enter (as before)
  [ first line                      @  [ Send <- ] ]
```

Required: the named key matches the setting and the platform. The row keeps its
current layout. Touch devices keep the Send button without a key.

## Tests

| Criterion | Evidence |
| --- | --- |
| 003.1, 003.2, 003.3, 003.5 | `clarification-custom-input.test.tsx`: every key under both settings, with empty, held and over-limit answers, and touch |
| 003.2 | `clarification-input-overlay.test.tsx`: two questions answered and sent with one key |
| 003.4 | `clarification-custom-input.test.tsx`: hints, placeholder and Send button |

## E2E tests

| Criterion | Test |
| --- | --- |
| 003.1, 003.2, 003.3, 003.4 | `clarification-submit-key.spec.ts` (`chromium`) |
| 003.5 | `mobile-clarification.spec.ts` (`mobile-chrome`), the existing touch journey |

`clarification.spec.ts` runs with the default setting. Its four custom answers now
use Cmd/Ctrl+Enter, and the rest of the file is the control.

## Work orders

- [x] [Task 01: Follow the submit setting](task-01-submit-key.md)

## Verification results

- Seven new cases failed before the change for the expected reason.
- 9724 focused web tests in 998 files passed, with typecheck, lint, format and locale checks.
- Three new browser tests passed. The existing question form tests passed as
  controls: 29 on desktop and 17 on the emulated phone.

## Risks

- People on the default setting who learned plain Enter in this form now get a new
  line, the same as in the composer. The hint next to the field names the right key.
