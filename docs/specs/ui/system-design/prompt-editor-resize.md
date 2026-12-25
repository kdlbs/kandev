---
status: current
system: ui
requirements:
  - REQ-UI-PROMPT-EDITOR-RESIZE-001
---

# Prompt Editor Resizing System Design

## Purpose and boundaries

UI owns reusable editor presentation. This design adds opt-in sizing to
`SettingsPromptEditor`. Workflow draft and save ownership do not change.

## Requirement mapping

| Requirement | Design section |
| --- | --- |
| `REQ-UI-PROMPT-EDITOR-RESIZE-001` | [Components](#components-and-responsibilities), [Control flow](#control-flow) |

## Components and responsibilities

- `SettingsPromptEditor` accepts an opt-in `resizable` prop. Other callers keep
  their current line-count sizing.
- `ScriptEditor` reports Monaco content height through an optional callback, fed
  by `getContentHeight()` at mount and `onDidContentSizeChange` afterwards.
  Monaco follows its container through the `automaticLayout` default of
  `@monaco-editor/react`, which `ScriptEditor` must not override.
- A height hook holds the content height and an optional manual height.
- A resize handle below the editor frame content uses pointer events and
  `role="separator"`. CSS `resize` is not used because it has no reliable touch
  support. The pointer and keyboard pattern follows `SidebarNavigationSplit`.
- `StepPromptSection` enables the behavior. `StepConfigPanel` is already keyed
  by step ID, so the manual height resets when the selected step changes.

## Control flow

The rendered height is the manual height when set, otherwise the content height
clamped to 100..400 px. A manual height is clamped to 100 px..the larger of
400 px and 80% of the viewport, so resizing never shrinks a fitted editor on a
short viewport. The hook subscribes to window resizes to keep that limit current.

Content height comes from Monaco, not from a newline count, because word wrap
is enabled. `resolvePromptEditorHeight` currently discards the `px` string that
`computeEditorHeight` returns whenever `minHeight` is set, which pins the step
editor at 100 px. The resizable path does not depend on that calculation, and
the existing `minHeight` path is removed if it has no other caller.

## Failure and recovery

Until Monaco mounts, the editor uses the minimum height. A cancelled pointer
gesture keeps the last applied height and ends the drag. Only the pointer that
started a drag can move or end it.

## Persistence

None. The manual height is component state.
