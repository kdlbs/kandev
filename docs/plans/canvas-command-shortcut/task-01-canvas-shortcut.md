---
id: "01-canvas-shortcut"
title: "Open the Command Panel from a focused canvas"
status: superseded
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-CANVASES-KEYBOARD-001
acceptance_criteria:
  - AC-CANVASES-KEYBOARD-001.1
system_design:
  - ../../specs/canvases/system-design/canvas-host-chrome.md
---

# Open the Command Panel from a focused canvas

Delivery continued in the [canvas shortcut parity package](../canvas-shortcut-parity/task-01-shared-subscriptions.md). The scope and results below record the initial Search fix.


1. Extend the existing canvas browser fixtures. Focus an editable guest
   control and press the platform Search shortcut. Assert that one host panel
   opens in commands mode and its input receives the next typed character.
   Cover both the direct route and the task panel.
2. Wire canvas-page and web-app-frame load and cleanup to the Search shortcut
   using the shared keyboard hook and command-panel opening logic. Keep the
   binding current across reloads and shortcut overrides. Leave unrelated
   plugin frames and other shortcut actions outside this change.
3. Check plain K, extra modifiers, composition and remapped Search. Confirm
   unrelated input still reaches the guest and the shortcut works after reload.
   Exercise the phone canvas with a hardware-keyboard event using Playwright.

## Verification

Run from the repository root.

```sh
(cd apps && pnpm install --frozen-lockfile)
pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/canvas/plugin-canvas.spec.ts
pnpm --dir apps/web e2e:run --host --shards 1 --project mobile-chrome tests/canvas/mobile-plugin-canvas.spec.ts
```

## Results

The regression test reproduced the missing shortcut before implementation.
All 13 focused unit tests, 7 desktop browser tests and 5 mobile browser tests
passed. The browser tests typed into a canvas input, opened the host panel,
typed into search and checked that the canvas retained its text after dismissal.
Web type checking and targeted lint passed.
