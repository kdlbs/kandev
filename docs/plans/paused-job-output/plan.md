---
created: 2026-12-29
status: implemented
requirements:
  - REQ-AGENTS-BACKGROUND-WORK-004
system_design:
  - ../../specs/agents/system-design/background-work-output-view.md
legacy_specs: []
---

# Implementation Plan: Paused job output

## Overview

Fix [issue 6417](https://github.com/kdlbs/kandev/issues/6417): keep job output
in place while auto-scroll is off. One work order changes the frontend view.

## Root cause

`background-output-window.ts` keeps the last 200 \* 1024 code units of output.
`useClearedOutput` renders that string directly. Once the window is full, each
append removes text from the start. The scroll offset does not change, so the
text moves up. `autoScroll` only controls `scrollIntoView`; it never affects
which text is rendered.

A temporary component test on `ff0fa7db67` confirmed this. With a full window
and auto-scroll off, one append removed the first line. The same steps below
the limit kept it. The temporary test was removed.

## Scope

### In scope

- Hold and extend the visible output while auto-scroll is off.
- Keep Clear, search, truncation and run isolation correct during a pause.
- Show a localized notice when newer output cannot be appended.

### Out of scope

- The 200 KiB store window, backend retention, transport and persisted data.
- The phone drawer, which has no auto-scroll control and does not use this hook.
- Pausing automatically when the user scrolls.
- Publication is deferred to the assigned PR step.

## Technical approach

Change `use-cleared-background-output.ts` to apply the clear anchor first, then
the hold, then search. `WorkloadDetailView` passes `!autoScroll` as the hold flag.
The hook returns the displayed text, its truncation flag, whether newer output is
missing, and `clear`. `WorkloadOutputViewer` renders both notices. The
[system design](../../specs/agents/system-design/background-work-output-view.md#paused-output)
defines the rules for joining text.

View-local state is enough because each detail view pauses independently. A
larger store window would only delay the bug and would cost memory for every job.

The patch in the issue has the right direction. This plan changes these cases:

| Case | Issue patch | This plan |
|---|---|---|
| Clear after the 1 MiB limit | New output stays hidden until resume | Clear starts a fresh copy |
| Pause with no output, then a snapshot loads | Snapshot text is skipped | Snapshot is shown |
| Snapshot replaces output | Matches the last 1,000 characters, which can repeat | Appends only on an exact prefix match |
| Truncation starts during a pause | A new line appears above the text | The flag is held with the text |
| Newer output cannot be shown | No indication | A localized notice |

A temporary prototype of the joining rules passed all 116 tests in the
background-work component folder, including three temporary cases for the first
three rows, the 1 MiB limit and resume. It did not cover the held truncation flag
or the rendered notice. The prototype was reverted.

Pausing also cancels a running smooth scroll. Otherwise the text keeps moving
after the user turns auto-scroll off.

## ASCII UI preview

UI-01: Desktop job detail, auto-scroll off, output over 200 KiB
(AC-AGENTS-BACKGROUND-WORK-004.6). Entry: open a running job from the overview.

```text
Before, after 500 more lines       After, same moment
+-----------------------------+    +-----------------------------+
| Search | Auto-scroll: off | |    | Search | Auto-scroll: off | |
|-----------------------------|    |-----------------------------|
| line 4593  <- text moved    |    | line 4093  <- text stays    |
| line 4594                   |    | line 4094                   |
+-----------------------------+    +-----------------------------+
```

UI-02: End of the paused output when newer output cannot be appended.

```text
| last held line                                        |
| [New output is paused. Turn auto-scroll on to see it] |
```

The toolbar is fixed and the output scrolls. The notice must follow the output.
It uses the truncation notice's existing style. Spacing is illustrative. The
phone drawer composition does not change.

## Tests

| Criterion | Evidence |
|---|---|
| 004.6 | New cases in `background-work-clear-window.test.tsx` for hold, resume, limit, clear, snapshots and truncation |
| 004.2, 004.5 | Existing cases in the same file |

The regression is `keeps the text in place while auto-scroll is off and the window is full`.
It must fail before the correction.

## E2E tests

Add `keeps paused job output in place while the window rolls` to
`e2e/tests/task/background-work-viewer.spec.ts` in the `chromium` project. It
measures the position of a numbered line, which component tests cannot prove.
No phone case is needed because the phone drawer has no pause control.

## Work orders

- [x] [Task 01: Keep paused output in place](task-01-hold-paused-output.md)

## Verification results

- Before the correction, the new component cases failed and the browser case
  measured a 2,880 px jump. Pausing during a smooth scroll let it run on for
  41,241 px.
- After it, 120 component and store tests passed. Localization checks,
  typecheck and lint passed.
- The viewer and narrow-toolbar browser specs passed 14 of 14 tests. The paused
  output case also passed five of five repeats, and the phone viewer spec passed
  six of six.
- `a live background job survives an older empty snapshot` had a read-order race:
  it recorded the job after the first of two initial reads. It now waits for
  both. With the second read delayed by 1.5 seconds, the old helper failed and
  the new helper passed. It also passed five of five normal repeats.
- The Chinese conversion tool also rewrote unrelated strings. Those changes were
  discarded, keeping only its output for the new key.

## Risks

- A paused view can hold up to 1 MiB of text in one `pre` element, compared with
  200 KiB today. Resuming releases it.
- A reload that replaces a rolled window stops further appends until resume. The
  notice explains this. Guessing where the texts overlap could hide or repeat output.
