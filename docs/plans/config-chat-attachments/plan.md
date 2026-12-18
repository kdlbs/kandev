---
created: 2026-12-14
status: completed
requirements:
  - REQ-TASKS-PROMPT-ATTACHMENTS-001
system_design:
  - ../../specs/tasks/system-design/prompt-attachments.md
legacy_specs: []
---

# Configuration Chat attachments

## Overview

[Issue #5871](https://github.com/kdlbs/kandev/issues/5871) allows attachments alone.
Restore file selection in an active configuration session in one work order.
[REQ-TASKS-PROMPT-ATTACHMENTS-001](../../specs/tasks/requirements/prompt-attachments.md)
already covers this editable task-session composer under AC-TASKS-PROMPT-ATTACHMENTS-001.12
through .15. The missing picker violates .15.

## Scope

Include picker, paste, drop and delivery checks for desktop and phone.
Keep the setup prompt, other toolbar actions, standard chats, embedded assistants,
backend and MCP permissions unchanged.

## Technical approach

From Settings, start Configuration Chat and inspect the follow-up editor.
The source trace confirmed that QuickChatSessionView reduced config sessions
to the minimal toolbar. ChatInputBody supplies onAttachFiles, but ChatInputToolbar
returned MinimalToolbar before either responsive picker rendered. Image paste and
drop still call addFiles independently. Their runtime behavior needs coverage.

Use the [configuration toolbar design](../../specs/tasks/system-design/prompt-attachments.md#configuration-chat).
Keep a single shared row and distinguish its two action sets at the session boundary.
The [work order](task-01-config-picker.md) lists the complete prop path and commands.

## ASCII UI preview

UI-01. Settings > Configuration Chat, editable session on desktop and phone.

```text
Before                           [Send]
Ready    [Attach]                [Send]
Pending  [file uploading]        (chip)
         [Attach]       [Send disabled]
```

For AC-TASKS-PROMPT-ATTACHMENTS-001.13 and .15, keep Attach leading and
Send or Stop trailing below the editor as history scrolls. Chips stay above
the editor. Labels and spacing illustrate existing localized icons and states.
On phones use touch targets of at least 44px without horizontal scrolling.

## Tests

Extend the session routing and toolbar tests to catch the missing picker
and preserve the existing embedded and standard variants.

## E2E tests

Use the settings popover specs on Chromium and mobile Chrome. Exercise real
file selection, upload gating, delivery and UI-01 geometry. Cover image
paste and drop on desktop and tap-based selection and removal on phone.

## Work orders

- [x] [Task 01. Restore the configuration picker](task-01-config-picker.md) has no dependencies.

## Risks

Enabling attachments for every minimal row would also change Coordinator
and Integrated Control. A visible chip alone cannot prove agent delivery.

## Verification results

Implemented `ChatInputToolbarVariant` (`standard`, `minimal`, `attachments`).
Kind `config` resolves to `attachments` unless `hideSessionSelectors` selects
`minimal`. An explicitly forwarded `undefined` stays `standard`, so ordinary
task chats keep their full toolbar. The reduced row renders the shared attach
control leading and the submit/stop control trailing.

- `cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/settings/config-chat-popover.spec.ts`
  — 8 passed, including picker, paste, drop, ready descriptors, one upload per
  file, session-workspace scope, delivery, materialized fixture contents,
  upload gating, failed-upload retry, and removal restoring text-only sending.
- `cd apps/web && pnpm e2e:run --host --shards 1 --project mobile-chrome tests/settings/mobile-config-chat-popover.spec.ts`
  — 2 passed, including phone select, preview, removal, reselection, send,
  touch targets, and horizontal overflow.
- `cd apps/web && pnpm test components/task/chat components/quick-chat components/config-chat`
  — 271 files / 2907 tests passed.
- `cd apps/web && pnpm run typecheck` — passed.
- `cd apps/web && pnpm run lint` — passed.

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
