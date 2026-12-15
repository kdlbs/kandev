---
status: current
system: ui
requirements:
  - REQ-UI-PHONE-COMPOSER-001
---

# Phone composer actions

## Scope and ownership

The standard task and Quick Chat input share MobileChatInputToolbar with
other compact layouts. Use the existing isMobile branch for phone changes.
Retain existing availability checks, session state, request handlers,
plugin capabilities and translations. No new persistence, API, permission,
telemetry or migration is needed.

## Row composition

For .1 and .4, replace the phone max-content strip, hidden scrollbar,
trailing padding and fade in MobileLeftActions with a flexible row.
Keep AttachFilesButton, ModelSelector, an ellipsis labelled More actions
and SubmitButton in that order. Give present icon controls 44px slots
and the model the remaining space. Keep the provider icon and chevron
fixed and truncate only the label. Follow the shared phone button sizing
for visible faces. Keep the full label accessible. At enlarged sizes let
the model occupy a full line before collapsing it to an unreadable fragment.

Render eligible TokenUsageDisplay, ImplementPlanButton and
ChatInputPluginActions in a visible wrapping group above the main row
when they need space. No empty row or duplicate plugin mounts. Preserve
native submit, queue and cancel state transitions, busy gates and the
existing plugin insertion target. Keep the input mounted through resize.

## Settings and actions

For .2 and .5, reuse ModelConfigSheet and its selected model, option
descriptions, configuration and failure feedback. Add a phone-only slot
for the existing ModeSelector content when available. Show the effective
mode and any discrepancy. Expand mode choices inline under the current mode and
preserve the current model sheet's selection behavior. Avoid simultaneous
modal focus traps. When model selection is unavailable keep an eligible
mode selector directly in the row. Preserve provider-specific meanings,
including permission mode versus thinking. Changing models must never
silently change permissions.

For .3 and .5, use the MobilePickerSheet pattern for a short inset drawer
with labelled Plan mode, session context, MCP connections, Enhance prompt
and Reset context entries subject to their existing gates. Keep active
state and counts on the trigger. Separate Reset at the bottom. Use the same drawer for context and reset confirmation. Close it when opening the MCP explorer.
Use one vertical scroller with dynamic viewport and safe-area clearance.
Return focus to the visible opener after dismissal. Clear transient sheet
navigation on session switch. Keep existing session-scoped mutations and
error handling, including failed saves and unavailable catalogs.

## Verification

Exercise the [composer work order](../../../plans/mobile-action-density/task-02-composer.md)
with real taps and bounds before Playwright scrolls a locator into view.
Check native and plugin actions, stale state, keyboard-height viewports,
long names, focus and unchanged desktop interaction.
