---
id: "02-contextual-shortcuts"
title: "Complete contextual shortcut coverage"
status: done
wave: 2
depends_on: ["01-shared-subscriptions"]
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
  - AC-CANVASES-KEYBOARD-002.4
  - AC-CANVASES-KEYBOARD-002.5
---

# Complete contextual shortcut coverage

Trace each ConfigurableShortcutId to its action owner. Include fixed host
shortcuts and plugin bindings in the audit. Record the owner and eligibility
in the implementation results. Check useEditorKeybinds, recent-task-switcher-hooks,
use-task-review-shortcut, homepage/new-task commands, task PR, panel search,
chat input and passthrough toolbar. Inspect raw listeners, command registrations
and editor keymaps. Migrate route-wide and workbench-wide owners to shared
subscriptions. Preserve element-scoped bindings at their existing targets.

Verify equivalent host and canvas actions with an actual user override, a
disabled binding, a plugin collision and a route-restricted command. Exercise
hold, forward/reverse cycle, release and cancellation across focus transfer.
Check editable guest controls and ordinary typing on both routes. Check the
existing mobile drawer with a hardware shortcut and the next typed character.

Run from the repository root.

```sh
(cd apps && pnpm install --frozen-lockfile)
pnpm --dir apps/web typecheck
pnpm --dir apps/web exec vitest run hooks/use-editor-keybinds.test.ts components/task/use-task-review-shortcut.test.ts components/task/task-plan-panel.save-ack.test.tsx
pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/canvas/plugin-canvas.spec.ts
pnpm --dir apps/web e2e:run --host --shards 1 --project mobile-chrome tests/canvas/mobile-plugin-canvas.spec.ts
```

## Results

The recent-task switcher and task review picker receive press and release
events through the registry. The recent-task switcher snapshots the physical
modifier so release works with either key accepted by a Ctrl/Cmd binding.

| Action | Owner and eligibility |
| --- | --- |
| Primary and alternate Command Panel, fixed shifted alternate, file search | Command Panel. File search requires an active workbench session. |
| Content search, sidebar, workspace picker | Application shortcut hook. Content search requires a task session. Sidebar and picker respect editing focus. The picker requires the desktop sidebar. |
| Quick Chat, integration navigation, plugin bindings | Global Commands and its shortcut hooks. Existing availability, conflict and editing rules apply. |
| Forward and reverse recent-task cycling | Recent task switcher. The active binding owns the release. |
| Tab navigation, terminal focus and bottom terminal | Desktop workbench hook, scoped to the mounted workbench. |
| Open task PR or MR | Task review shortcut, scoped to the active task. |
| Focus chat or passthrough input | Owning task surface. The original event determines whether the user is editing. |
| Save Plan | Plan panel, The visible panel handles the chord. A dirty draft saves when no save is active. |
| New task | Command metadata on the homepage and task creation button. Those registrations present the binding with the command. |
| Plan mode, reverse chat history, panel Find and editing commands | Editor or panel owns the action and its focus condition. |

Desktop Chromium exercised command and file search in a focused canvas field,
then switched tasks on modifier release after focus entered the host dialog.
Mobile Chromium exercised a saved remap, disabled defaults, route-gated file
search and search-field autofocus. The Plan save regression exercises explicit
save and draft acknowledgement from both documents.

The phone test uses Playwright Chromium mobile emulation with keyboard input.
Physical phone and hardware-keyboard validation was unavailable.

CI shard 2 exposed a mobile recovery race during a regular Resume request.
The recovery card displayed the action to move files, but a generic request
error displaced the clone relocation instructions. The fix keeps the typed
instructions visible while preserving specific guard errors and errors from
the relocation request itself. The recovery-card regression tests the two
outcomes together.

The 64 recovery-card tests, web type checks, and dirty-clone recovery scenarios
on desktop and mobile Chromium passed after the repair. Run from the repository root.

```sh
(cd apps/web && pnpm exec vitest run components/task/chat/session-recovery-card*.test.tsx)
pnpm --dir apps/web typecheck
pnpm --dir apps/web e2e:run --host --no-build --project chromium tests/session/session-resume-recovery.spec.ts --grep 'moves a dirty managed worktree' --retries=0
pnpm --dir apps/web e2e:run --host --no-build --project mobile-chrome tests/session/mobile-session-resume-recovery.spec.ts --grep 'moves the dirty worktree through touch confirmation' --retries=0
```
