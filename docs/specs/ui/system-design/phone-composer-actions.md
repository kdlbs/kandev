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

For .1, .2, .4 and .9, use one PhoneToolbar for both keyboard states.
Order the available controls as AttachFilesButton, ModelSelector,
TokenUsageDisplay, PhoneComposerTools and Submission. Remove the phone
secondary row. Preserve SecondaryActions for other layouts. Keep
TokenUsageDisplay independent of model availability. Its button opens
context details when it fits. Conversation costs have a separate entry in the header.

Keep each icon in a 44px square. Center a 36px face inside that target.
Use the transparent insets for spacing. Let the model take the remaining
width. At 320px with Stop and Queue, five icon targets take 220px before
insets. Let the configuration summary truncate before the model name.
Preserve the provider icon, chevron, accessible name and fallback warnings.
When the model would get less than 6rem, use the context ring around the
adjacent More glyph. Put the existing context usage button and details
inside More in that case. Use the actual available width. Preserve existing
badges and the More accessible name. Never nest buttons.
Derive this fallback from the width needed by the complete row, even
while the separate button is absent. This prevents layout oscillation.
Reuse ContextWindowRing and the trustworthy sample from
useSessionContextWindow. Expose pending and measured values to assistive
technology in either placement. Reflow enlarged
text without shrinking touch targets.

For .9 and .11, keep the shared paperclip and use a square for Stop. Retain
the existing attachment picker, SubmitButton gates, pending spinner and
submit decoration. A draft can add Queue while Stop stays present. Use
the existing cancel handler only for Stop. Keep Send at the trailing edge.

In ChatInputBody use phone.context.compact to omit ChatInputGlow on
standard phones. Keep the existing activity indicators, resize affordance,
drag, warning and recovery states. Use a 16px radius, one neutral outer
border and a distinct focus-within outline. Remove the phone toolbar's
top border. Keep per-control focus indicators. Leave shared pulse styles
and other layouts intact.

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
modal focus traps. Use the same model eligibility decision to place the
mode control in More when the model selector is unavailable. Reuse the inline
choices and feedback in either sheet. Use the composer's startup state to omit
mode from both sheets during session startup.
Preserve provider-specific meanings,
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

## Plugin controls in More

For .3, .5 and .10, generalize KeyboardDockedPluginActions in
PhoneComposerTools to both keyboard states. Reuse its mobile slot props,
disabled reason, task and session IDs, saved selection and composer
capability. Keep native rows and plugin controls in one MobilePickerSheet
with a fixed title and one bounded, overscroll-contained body. Retain the
bottom safe inset. Keep plugin controls intact, including their own labels
and active stop actions. Use the existing localized names for native tools.

Keep one ChatInputPluginActions instance per active phone composer across
keyboard changes and sheet dismissal. A drawer can unmount on close. Anchor
the plugin subtree outside that lifecycle and place its stable portal host
inside the open tools region. Detach the host on close or when switching
to context content. Keep closed controls out of focus order and release
the host on session change. Never leave a hidden modal or duplicate a
plugin mount. Dismissal returns focus to More unless an action explicitly
requests editor focus. While Session context is open, return `unavailable`
for plugin focus requests. Keep the dialog open and return focus to More on
dismissal. Check selection and session identity before insertion.

## Task header and status

For .12, use the existing SessionMobileTopBar menu in managed task Chat.
Supply labelled Usage and Share rows through AppNavSheet's taskActions
in both compact and regular headers. Use the same task and effective
session as MobileChatPanelContent. Scope the relocation to that mounted
header and chat pair. Preserve other ChatStatusBar callers, including
surfaces without a matching header. Keep the archived ChatFooter unchanged.

Pass the same eligibility decision to ChatStatusBarRightControls so
TranscriptNavGroup omits these two controls only when the header owns
them. Preserve workflow, CI, queue, Threads, transcript navigation,
selection and graph controls in their existing order. Release empty space.

Reuse shareableSessionStateClient, ShareDialog and the
[Usage disclosure](../../costs/system-design/conversation-usage.md).
Keep disclosure state above the transient menu. Close navigation before
opening the chosen surface, then return focus to the header menu trigger
on dismissal. Clear the selection when task or session changes. Keep
usage reads bound to the existing detail activation and subscription
billing rules. No second fetch owner or new session state is needed.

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

Exercise the [phone layout plan](../../../plans/phone-chat-composer/plan.md)
with real taps and bounds before Playwright scrolls a locator into view.
Check native and plugin actions, stale state, keyboard-height viewports,
long names, focus and unchanged desktop interaction.
