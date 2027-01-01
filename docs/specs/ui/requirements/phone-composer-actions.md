---
status: active
system: ui
created: 2026-12-15
owners:
  - Kandev frontend
---

# Phone composer actions

## Overview

Task chat and Quick Chat users need to see the current model, attach files
and find available tools without discovering a sideways gesture. UI owns
the standard phone composer below 768px. Agent and session policies still
determine which controls and options exist.

## Requirements

### REQ-UI-PHONE-COMPOSER-001: Discoverable composer commands

**Intent:** Users can identify the active model and find every available
action before entering a message.

#### Acceptance criteria

- **AC-UI-PHONE-COMPOSER-001.1:** At 320px, 360px and 390px with standard
  text, show Attach, the named model selector, More and Send in one row
  when available, including when usage arrives or plugins are installed.
  Keep the primary controls visible without horizontal scrolling or
  overlap, including on narrow fine-pointer screens. Hidden controls release their space.
- **AC-UI-PHONE-COMPOSER-001.2:** A single tap on the model opens its
  settings with the full current selection, available alternatives and
  supported configuration. Keep the active provider and a recognizable
  model label visible on the trigger. Keep the composer row free of mode
  controls. Show the effective mode and requested versus running feedback
  in the model sheet when available, or in More when only mode is available.
  Hide the mode selector while the session is starting or preparing its workspace.
- **AC-UI-PHONE-COMPOSER-001.3:** A visible, accessible More button shall
  reveal all eligible secondary actions by name. Preserve active plan,
  context and warning cues when closed. Actions requiring confirmation
  keep it. Hide the trigger if there are no secondary actions.
- **AC-UI-PHONE-COMPOSER-001.4:** Keep submit, stop, queue, usage,
  plan implementation and installed plugin controls reachable according
  to existing availability. Enlarged text may reflow without horizontal
  scrolling. Native phone targets retain at least 44px in each dimension.
- **AC-UI-PHONE-COMPOSER-001.5:** Opening, closing or retrying a picker
  preserves the unsent draft, attachments and transcript position.
  Dismissal restores focus to the opener. Session changes shall never
  apply a previous session's settings to the new one.
- **AC-UI-PHONE-COMPOSER-001.6:** In the standard phone composer, a
  single line of context uses at most 44px plus its divider at default
  text size. File, image, mention and Plan chips have a 28px visible
  background. Keep preview, unpin and remove as separate 44px targets
  when available. Preserve full names in accessible labels and previews,
  upload progress, failure recovery and draft contents. Wrap extra chips
  vertically and release the space when the last one is removed.
- **AC-UI-PHONE-COMPOSER-001.7:** At the widths in .1, place eligible
  Implement and its fresh-agent menu beside the Plan chip above the
  editor. Keep the primary action labelled and visible at standard
  English text size. Never reserve a line solely for Implement. Keep both
  choices reachable from More if the chip is absent or space is insufficient.
  Preserve existing action eligibility, busy states and upload restrictions.
  Sending plan feedback remains a separate action.
- **AC-UI-PHONE-COMPOSER-001.8:** In managed task Chat, when the on-screen
  keyboard reduces the visible area and there is room for the editor and
  action row, keep both visible and the primary action tappable above the
  keyboard. When the visible area changes again, keep the draft, leave
  focus with the user's active control, and position the composer at the
  visible bottom edge with its normal inset.
- **AC-UI-PHONE-COMPOSER-001.9:** Task chat and Quick Chat shall keep one
  action row with the keyboard open or closed at the widths in .1. Show
  context usage beside the model when available. Keep details accessible
  by touch, including pending measurements. On narrow screens the ring
  can share the More target. Keep Stop available during a cancellable turn.
  With a draft, show Queue beside Stop. Queue shall preserve the running
  turn. Stop shall cancel only that turn.
- **AC-UI-PHONE-COMPOSER-001.10:** More shall contain the available voice
  and plugin controls in both keyboard states. Users shall be able to
  insert text at the saved selection, submit through the active composer
  and reach an active plugin's stop control after reopening More. Closing
  the sheet shall preserve the draft and active work. A session switch
  shall never transfer a plugin action to another draft.
- **AC-UI-PHONE-COMPOSER-001.11:** The phone editor and action row shall
  share a rounded surface without a divider or a pulsing glow. Show focus
  clearly and keep running, disabled and cancelling states distinct.
  Use a paperclip for Attach and a square for Stop. Keep accessible names and
  preserve visible warnings, upload errors and recovery actions.
- **AC-UI-PHONE-COMPOSER-001.12:** In active phone task chat, users shall
  find eligible Share and [Usage](../../costs/requirements/conversation-usage.md)
  actions in the header menu. Keep status and transcript navigation above
  the editor. Each action shall appear once and use the selected session.
  Dismissal shall restore focus without losing the draft or reading position.

## Out of scope

Desktop and tablet composition, reduced composer variants, CLI passthrough,
workflow and scroll behavior, new provider options and backend changes.

## References

- [Design](../system-design/phone-composer-actions.md)
- [Provider identity](composer-provider-icon.md)
- [Send accessibility](composer-send-accessibility.md)
- [Phone layout plan](../../../plans/phone-chat-composer/plan.md)
- [Earlier delivery plan](../../../plans/mobile-action-density/plan.md)
