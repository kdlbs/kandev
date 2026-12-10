---
id: "01-deliver-file-drops"
title: "Deliver file drops to the WebView"
status: in_progress
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-DESKTOP-FILE-DROP-001
acceptance_criteria:
  - AC-DESKTOP-FILE-DROP-001.1
  - AC-DESKTOP-FILE-DROP-001.2
  - AC-DESKTOP-FILE-DROP-001.3
  - AC-DESKTOP-FILE-DROP-001.4
  - AC-DESKTOP-FILE-DROP-001.5
system_design:
  - ../../specs/desktop/system-design/file-drop.md
---

# Task 01: Deliver File Drops to the WebView

## Summary

Turn off Tauri's native drag-drop handler on the main window so the web
composers receive operating-system file drops. Cancel `file:` navigation so
an unhandled drop cannot open a local file in the main window.

## In scope

- `dragDropEnabled: false` on the `main` window in `tauri.conf.json`.
- Reject `file:` URL navigation in the main window builder.
- A desktop smoke-test assertion for that setting.
- Native drop checks in a packaged app.

## Out of scope

Composer code, upload limits, new drop targets, and Tauri event listeners.

## Acceptance

1. A Finder file dropped onto the task chat or task creation composer in the
   desktop app attaches as it does in the browser.
2. The configuration test fails without the setting and passes with it.
3. Paste and the attachment picker keep working.
4. A file dropped outside a composer does not replace the Kandev page.

## Implementation sequence

1. Add the smoke-test assertion and observe it fail on the current configuration.
2. Set `dragDropEnabled: false` on the `main` window and reject `file:` URL
   navigation in its builder.
3. Build the packaged app and run the native checks below.

## Verification

Run these commands from the repository root:

```bash
(cd apps/desktop && node --test --test-name-pattern="file drops" e2e/desktop-launch-smoke.test.mjs)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

On macOS, build the app with `make desktop-build`. Drop a PNG from Finder onto
the task creation composer and onto a task chat composer. Each drop must show
an attachment chip. Paste an image and use the attachment picker once.
Drop a file outside the composers while a draft is open. The app must keep the
draft and remain on the Kandev page.

## Results

- The smoke-test assertion failed before the change and passed after it.
- macOS 26.5.2 (arm64), Tauri 2.12.0, Wry 0.57.1: a release `Kandev.app` built
  from this change with `pnpm tauri build --features desktop-runtime --bundles app`
  and the v0.105.0 `macos-arm64` runtime. A PNG dragged from Finder attached as an
  image chip on the task creation composer and on a task chat composer. Neither
  drop attached anything in the v0.105.0 desktop app before the change.
- Windows was not checked natively.
- The `file:` navigation guard was added after review. Its behavior still needs
  a packaged macOS check with a file dropped outside a composer.
