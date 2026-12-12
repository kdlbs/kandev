---
status: draft
system: ui
requirements:
  - REQ-UI-SETTINGS-HEADER-ACTIONS-001
---

# Settings header actions design

`REQ-UI-SETTINGS-HEADER-ACTIONS-001` maps to the launcher and overlay behavior described here. The Settings shell owns launcher placement. Configuration Chat retains its own session state and actions.

## Launcher

Place the phone trigger in the `PageShell` action row in `SettingsShell`, beside Close settings. Follow the shipped Settings Close button for touch sizing and the header's breadcrumb truncation. Use `useResponsiveBreakpoint` for the phone boundary at 768px. A narrow fine-pointer viewport receives the same phone placement and target size.

When the fixed actions and the current page title need more room, move the remaining parent breadcrumb into the existing breadcrumb menu. Keep the workspace reachable from that menu.

Mount one `ConfigChatPanel`. Use its existing trigger and controller. Within `ConfigChatProvider`, give the panel access to the Settings header action position on phones. Keep the trigger with the existing corner presentation at desktop widths. Keep the panel owner stable across viewport changes and settings subroutes. Reuse the existing workspace and route availability check.

## Overlay and save actions

Keep the chat popover's bottom-side position on phones with an independent, noninteractive `PopoverAnchor`. The header button remains the focus return target. The lower anchor reserves geometry for the existing Save actions above the panel. Keep one vertical scroll pane per active settings or chat surface. Preserve dynamic viewport and safe-area limits from `ChatPopoverShell`.

The existing `ConfigChatFloatingActionsContext` continues to supply the open panel's Save portal. Closing chat restores the Save surface to Settings. The launcher, settings fields, and pending Save and Reset actions shall retain their hit areas. Verify the 393px phone, a 767px fine-pointer viewport, and desktop.

The contract depends on [Settings manual save](settings-manual-save.md) and [control sizing](../requirements/control-sizing.md).
