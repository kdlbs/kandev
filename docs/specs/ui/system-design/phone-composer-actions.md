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

Render eligible TokenUsageDisplay and
ChatInputPluginActions in a visible wrapping group above the main row
when they need space. No empty row or duplicate plugin mounts. Preserve
native submit, queue and cancel state transitions, busy gates and the
existing plugin insertion target. Keep the input mounted through resize.

For .1 and .4, use the height from `useResizableInput` as a minimum on
the standard phone editor shell in `ChatInputBody`. Use the existing
`phone.context.compact` condition. Let the editor's minimum line area
and the full in-flow toolbar determine the natural height, including
when usage arrives after mount. Keep size containment and a definite
zero flex basis on the editor field. This lets the full-height Tiptap
scroller resolve against the space left above the toolbar even when
the shell height is automatic. Preserve explicit heights on other
layouts and leave the saved resize preference unchanged by row wrapping.

## Context and implementation

For .6, scope the compact treatment to the standard phone ChatInputContextArea.
Remove ContextZone vertical padding and the chip wrapper's vertical padding.
Paint a centered 28px rounded background behind the 44px controls. Keep the
existing text size and truncate the label before shortening a tap target.
Use a scalable minimum for enlarged text. Keep the preview drawer, pin state
and removal handlers on their own controls. Preserve bounded vertical scrolling
for extra items. Shared chips in other surfaces keep their existing presentation.

For .7, pass the existing implementation action through ChatInputBody to the
context area. Render the actual PlanItem once on the left of a fixed first
line and ImplementPlanButton on the right. Other chips wrap below it in the
bounded scroller. Remove Implement from the phone SecondaryActions group.
Keep ordinary tablet and desktop toolbars and the separate Plan panel intact.

Use the actual available inline size. First omit the decorative rocket and
reduce horizontal gaps. Keep separate 44px targets for the label, removal,
primary command and menu trigger. Limit the split button's coarse-pointer
insets to its own bounds. If the localized controls cannot fit or there is
no Plan item, expose the two labelled actions in PhoneComposerTools instead.
Do not infer plan mode from the presence of plan context. Use the same
availability, busy and pending upload checks for both placements. Keep
one action owner and pass the existing fresh flag unchanged. Preserve
[the implementation marker](../../../decisions/0033-durable-plan-implementation-start.md).
Removing or opening a chip must never start implementation.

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

## Task Chat keyboard clearance

For .8, `MobilePanelArea` uses the existing `useVisualViewportOffset` result
to clear an overlay keyboard in managed Chat. Apply the larger of the bottom
safe area and the reported bottom occlusion while the keyboard is open. The
hook measures the gap below the visual viewport, including its vertical
offset. When the browser resizes the layout viewport itself, the gap is zero
and normal safe-area padding suffices.

Keep the composer in the existing flex layout. The transcript scroll area
absorbs the height change and the editor keeps its draft and focus. Reuse the
passthrough Chat clearance as the nearby layout precedent. The task header
continues to host Views. See [phone task view switching](mobile-task-view-switcher.md)
and [composer suggestion overlays](composer-suggestion-overlays.md).

## Verification

Exercise the [composer work order](../../../plans/mobile-action-density/task-02-composer.md)
with real taps and bounds before Playwright scrolls a locator into view.
Check native and plugin actions, stale state, keyboard-height viewports,
long names, focus and unchanged desktop interaction.
