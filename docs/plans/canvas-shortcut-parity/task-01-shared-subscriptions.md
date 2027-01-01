---
id: "01-shared-subscriptions"
title: "Share native shortcut subscriptions"
status: done
wave: 1
depends_on: []
plan: plan.md
requirements:
  - REQ-CANVASES-KEYBOARD-001
  - REQ-CANVASES-KEYBOARD-002
system_design:
  - ../../specs/canvases/system-design/canvas-keyboard.md
acceptance_criteria:
  - AC-CANVASES-KEYBOARD-002.1
  - AC-CANVASES-KEYBOARD-002.2
  - AC-CANVASES-KEYBOARD-002.3
---

# Share native shortcut subscriptions

Introduce native shortcut subscriptions and canvas document registration.
Migrate default host subscriptions for the Command Panel and Quick Chat,
useAppShortcuts, and usePluginShortcuts. Keep explicit local targets local.
Reuse WebAppFrame lifecycle reporting and remove the Search-only binding from
CanvasPage. Retain the existing phone focus behavior.

Acceptance requires the same effective core and plugin bindings on both
surfaces, the same ordering for overlapping bindings, and immediate response
to remaps and unbinding. Exercise input, textarea, contenteditable, composition
and locally consumed events. Test two mounted frames, replacement and cleanup.

Run from the repository root.

```sh
(cd apps && pnpm install --frozen-lockfile)
pnpm --dir apps/web exec vitest run components/plugins/canvas-page.test.tsx hooks/use-app-shortcuts.test.ts hooks/use-plugin-shortcuts.test.ts hooks/use-command-panel-shortcuts.test.ts
(cd apps/backend && go test -trimpath -tags fts5 ./internal/user/service)
```

## Results

The app-scoped registry attaches native listeners to the host and loaded canvas
documents. The Command Panel, Quick Chat, application shortcuts, integration
navigation and plugin handlers use the registry. CanvasPage registers the
document WebAppFrame provides. Host handlers resolve their bindings. The user
settings service accepts the shortcut recorder's empty and Space keys.

The alternate Command Panel binding failed in Chromium before the change.
Focused tests cover two mounted canvases, live override and unbind changes,
plugin reservations, editable targets, composition, event cancellation and
document replacement.
