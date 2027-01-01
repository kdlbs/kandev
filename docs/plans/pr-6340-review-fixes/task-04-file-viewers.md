---
id: "04-file-viewers"
title: "Keep large-file viewers current"
status: done
wave: 1
depends_on: []
plan: plan.md
requirements:
  - REQ-UI-WORKSPACE-FILE-TRANSFER-006
acceptance_criteria:
  - AC-UI-WORKSPACE-FILE-TRANSFER-006.3
  - AC-UI-WORKSPACE-FILE-TRANSFER-006.5
system_design:
  - ../../specs/ui/system-design/workspace-file-transfer.md
---

# Task 04: Keep large-file viewers current

## Summary

The tablet and phone file viewers read the plugin registry without subscribing. A restored file can
get stuck on the too-large screen if its plugin arrives later. In the desktop editor, workspace sync
also swallows a size refusal and leaves outdated content on screen.

## Scope

Subscribe `FileTabContent` and `MobileFileViewerPanel` to the existing registry so a preferred viewer
replaces the fallback without delaying restoration. In `syncOpenFileFromWorkspace`, apply the typed
size refusal only to the same current clean buffer. Reuse the current too-large view and download
action. Exclude dirty drafts and stale refresh owners from the transition.

## Acceptance

- Restoring a large file on tablet and phone shows the plugin when it registers without a parent rerender.
- A clean file that grows over the limit changes to the too-large view. A dirty file keeps its draft.

## ASCII UI preview

```text
Tablet + phone       Too large to open → Plugin preview when registered
Desktop clean tab    Editor → Too large to open  [Download]
Desktop dirty tab    Editor (unsaved draft stays open)
```

## Verification

- `cd apps/web && pnpm exec vitest run components/task/file-tab-content.test.tsx components/task/mobile/mobile-file-viewer-panel.test.tsx components/task/file-editor-panel.workspace-sync.test.tsx`

## Results

Implemented:

- `FileTabContent` and `MobileFileViewerPanel` read the plugin registry. A viewer that registers later replaces the too-large fallback without a parent rerender.
- `syncOpenFileFromWorkspace` applies a `file_too_large` refusal only to the same clean buffer. Dirty drafts and stale refresh owners are left unchanged.

Verified:

- RED: three new tests (late viewer registration in both panels; clean buffer to too-large; dirty draft and stale owner ignored) failed before the change.
- GREEN: `components/task/file-tab-content.test.tsx`, `components/task/mobile/mobile-file-viewer-panel.test.tsx`, `components/task/file-editor-panel.workspace-sync.test.tsx`, and `hooks/file-editors-sync.test.ts` pass (part of the 283-test web run).
- This work order lists no E2E command.
