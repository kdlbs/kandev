---
id: 06-configuration-chat
title: Move Configuration Chat into the phone header
status: done
wave: 6
depends_on: []
plan: plan.md
requirements:
  - REQ-UI-SETTINGS-HEADER-ACTIONS-001
acceptance_criteria:
  - AC-UI-SETTINGS-HEADER-ACTIONS-001.1
  - AC-UI-SETTINGS-HEADER-ACTIONS-001.2
  - AC-UI-SETTINGS-HEADER-ACTIONS-001.3
system_design:
  - ../../specs/ui/system-design/settings-header-actions.md
---

# Move Configuration Chat into the phone header

## Scope

Place the existing Configuration Chat trigger beside Close settings on phones. Reuse the Settings header action row and existing popover controller. Use a noninteractive anchor for the current lower popover and its Save portal. Keep the desktop launcher, workspace gate, chat lifecycle, and save contributor state.

Own `settings-layout-client.tsx`, `config-chat-provider.tsx`, `config-chat-panel.tsx`, and the required anchor input to `chat-popover-shell.tsx`. Use the Settings Close button for touch sizing. The shared Coordinator popover keeps its existing anchor. No second chat panel or settings scroll region is needed.

## ASCII UI preview

UI-05 excerpt from the [combined preview](plan.md#ui-05--phone-settings-header-and-configuration-chat).

```text
[< Settings]  Settings page              [Chat] [Close]
------------------------------------------------------
Settings select [                                    v]

Chat open (existing position)
            [Reset] [Save changes]     If a draft exists
            [Configuration Chat                Close]
```

The phone header is outside the scroll pane. On desktop retain the lower corner launcher. Both use the same chat state.

## Implementation acceptance

1. At 393px with touch and at 767px with a fine pointer, the single header launcher has a 44px target and settings controls are unobstructed. At 768px and above, the desktop launcher is present.
2. Opening and closing chat returns focus, preserves the current draft, and exposes Save and Reset in the usable viewport. No document-level horizontal overflow occurs.

## Verification

Extend the existing phone Configuration Chat spec. Verify desktop and breakpoint behavior in the panel test and settings composition browser spec. Use measured bounds and hit testing for overlap and touch targets.

```bash
pnpm --dir apps --filter @kandev/web exec vitest run components/config-chat/config-chat-panel-shell.test.tsx components/settings/settings-layout-client.test.tsx
pnpm --dir apps/web e2e:run --host --shards 1 --project mobile-chrome tests/settings/mobile-configuration-chat.spec.ts
pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/settings/settings-composition.spec.ts
```

## Results

- Panel, shell, and settings-layout unit suites passed.
- `tests/settings/mobile-configuration-chat.spec.ts` passed in a real browser at the Pixel 5 project.
- The header trigger stays visible while open, and the existing overlay still expands to Quick Chat.
