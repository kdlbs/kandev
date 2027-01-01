---
id: "01-config-picker"
title: "Restore the configuration picker"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-TASKS-PROMPT-ATTACHMENTS-001
acceptance_criteria:
  - AC-TASKS-PROMPT-ATTACHMENTS-001.12
  - AC-TASKS-PROMPT-ATTACHMENTS-001.13
  - AC-TASKS-PROMPT-ATTACHMENTS-001.14
  - AC-TASKS-PROMPT-ATTACHMENTS-001.15
system_design:
  - ../../specs/tasks/system-design/prompt-attachments.md
---

# Task 01. Restore the configuration picker

## Summary

Make file selection reachable in active configuration sessions. Preserve
the shared editor and task-scoped upload and submission paths.

## In scope

1. First add “opens the file chooser in an active configuration chat” to
   the desktop popover spec. Use openConfigChatFromSettings and startConfigChat.
   Confirm the editor is visible and the test fails because the popover has
   no chat-attachments-button. Register the filechooser listener before clicking.
2. Replace the internal minimalToolbar boolean with a shared toolbarVariant
   type (standard by default, minimal, attachments). Resolve hideSessionSelectors
   first to minimal, then config to attachments. Forward the value unchanged.
3. Reuse MinimalToolbar for both reduced variants. Only pass onAttachFiles
   for attachments. When present, render AttachFilesButton with presentation
   and the callback at the leading edge. Keep SubmitButton trailing with
   its existing disabled, busy and cancel logic. Reuse task:attachFiles.
4. Update routing and toolbar cases, including explicit suppression, standard
   defaults, both presentations, callback invocation and hidden plan/actions.
   Migrate the draft test helper to the minimal variant.

## Out of scope

No new upload handler, setup form changes, extra tools, permission changes,
new copy or changes to the standard toolbar.

## Acceptance

- Desktop picker selects a small configuration file. Paste a PNG and drop a
  separate file. Verify one upload per file in the session workspace and
  matching ready descriptors on send. Check the mock agent receives the
  corresponding attachment references and can access the fixture contents.
- Hold an upload, verify Send is blocked, then fail and retry it. Removal
  restores text-only sending. Replacing the session cannot carry files over.
- On a 390px phone tap Attach, select, preview, remove, reselect and send.
  Check UI-01 for overflow and reachable actions. Ordinary chat retains its
  controls and explicit minimal hosts still show only Send or Stop.

## ASCII UI preview

[UI-01 in the plan](plan.md#ascii-ui-preview). Settings > Configuration Chat,
active follow-up on desktop and phone, AC-TASKS-PROMPT-ATTACHMENTS-001.13 and .15.

```text
Before                           [Send]
Ready    [Attach]                [Send]
Pending  [file uploading]        (chip)
         [Attach]       [Send disabled]
```

Compare both rendered views with the leading picker and trailing Send or Stop.
History scrolls independently. Keep chips above the editor and phone hit areas
at least 44px. Icon labels and spacing are illustrative.

## Verification

Run from the repository root. Run the Chromium case first to establish failure.

```bash
(cd apps && pnpm install --frozen-lockfile)
cd apps/web
pnpm e2e:run --host --shards 1 --project chromium tests/settings/config-chat-popover.spec.ts
pnpm e2e:run --host --shards 1 --project mobile-chrome tests/settings/mobile-config-chat-popover.spec.ts
pnpm test components/quick-chat/quick-chat-session-view.test.tsx components/task/chat/chat-input-toolbar.test.tsx components/task/chat/chat-input-draft-ownership
pnpm run typecheck
pnpm run lint
```

## Files likely touched

Under `apps/web/`:

- `components/quick-chat/quick-chat-session-view.tsx`, `quick-chat-session-view.test.tsx` and `quick-chat-content.tsx` in the same directory.
- Under `components/task/chat/`, update `chat-input-area.tsx`, `chat-input-container.tsx`, `use-composer-props.ts`, `chat-input-body.tsx`, `chat-input-toolbar.tsx`, `chat-input-toolbar.test.tsx` and `chat-input-draft-ownership.test-helpers.tsx`. Reuse `chat-input-toolbar-primitives.tsx`.
- `e2e/tests/settings/config-chat-popover.spec.ts` and `e2e/tests/settings/mobile-config-chat-popover.spec.ts`.

## Results

- Replaced the internal `minimalToolbar` boolean with the shared
  `ChatInputToolbarVariant` type. `QuickChatSessionView` resolves
  `hideSessionSelectors` to `minimal`, kind `config` to `attachments`, and
  other kinds to `standard`, then forwards the variant unchanged through
  `QuickChatContent`, `ChatInputArea`, `ChatInputContainer`, and
  `ChatInputBody`.
- `ChatInputToolbar` reuses `MinimalToolbar` for both reduced rows. It passes
  the attach callback only for `attachments` and renders `AttachFilesButton`
  with the responsive presentation at the leading edge, keeping submit/stop
  trailing. A forwarded `undefined` normalizes to `standard`, so ordinary task
  chat keeps its model, attachment, plan, and context controls, plus the
  sessions dropdown where the layout exposes it.
- Unit coverage distinguishes `standard`, `minimal`, and `attachments`,
  including config resolution, explicit minimal precedence, callback
  invocation, hidden plan/context controls, responsive presentation, and
  explicitly forwarded `undefined` on desktop and mobile.
- Added desktop E2E coverage for the file chooser, pasted PNG, dropped file,
  one upload per file, session-workspace scope, ready draft descriptors,
  delivered attachment descriptors, and materialized fixture contents.
- Added desktop upload-gating coverage: a held upload keeps submit disabled, a
  failed upload exposes retry, retry completes, and removal restores text-only
  sending.
- Added mobile E2E coverage for attach, preview, removal, reselection, send,
  44px touch targets, and no horizontal overflow.

### Verification

- `cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/settings/config-chat-popover.spec.ts`
  — 8 passed.
- `cd apps/web && pnpm e2e:run --host --shards 1 --project mobile-chrome tests/settings/mobile-config-chat-popover.spec.ts`
  — 2 passed.
- `cd apps/web && pnpm test components/task/chat components/quick-chat components/config-chat`
  — 271 files / 2907 tests passed.
- `cd apps/web && pnpm run typecheck` — passed.
- `cd apps/web && pnpm run lint` — passed.
- `python3 scripts/list-docs.py validate` and
  `python3 scripts/lint-spec-files.py --all` — passed.


### CI follow-up

Open the image drawer before dismissing it and verify that Configuration Chat
stays open. Wait for both touch dimensions to reach 44px. The same shard also
exposed slow session hydration, so the boot fixture waits for session activation
before checking which conversation is visible.

- `cd apps/web && pnpm e2e:run --host --shards 1 --project mobile-chrome tests/settings/mobile-config-chat-popover.spec.ts --retries=0 --repeat-each=3` passed all six checks.
- `cd apps/web && pnpm e2e:run --host --no-build --shards 1 --project chromium tests/session/session-primary-removal.spec.ts --grep 'real Go boot' --retries=0` passed all six checks.

A repeat boot run exposed a race between dragging a tab and maximizing the
source group. The parked split case now waits for both active views in the
saved environment layout. `cd apps/web && pnpm e2e:run --host --no-build --shards 1 --project chromium tests/session/session-primary-removal.spec.ts --grep 'parked split conversation' --retries=0 --repeat-each=3` passed three times.
