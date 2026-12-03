---
status: current
system: ui
requirements:
  - REQ-UI-COMPOSER-SEND-A11Y-001
---

# Composer Send Accessibility System Design

## Root cause

`SendSubmitButton` in
`apps/web/components/task/chat/chat-input-toolbar-primitives.tsx` renders
a native button with an icon and no accessible name. The surrounding
`KeyboardShortcutTooltip` is disabled on mobile. The wrapper's disabled-only
label did not name the active native button. The same source was present at
`f145d350fb849a85e4cbc2f38b145e191b6af141`.

In a clean Pixel 5 browser context, open a task from Kanban, tap its chat
composer, and enter a draft. The enabled button appears in the accessibility
tree as an unnamed button with an image. The button and its wrapper have no
name, title, or tooltip. This reproduced on `7e6535d61ed7`. The draft sends
on touch, but assistive technology cannot identify Send by name.

## Design

Apply the current action's translated name directly to the native button in
the mobile presentation. All supported locales already provide these keys.

| Action condition | Existing translation | English name |
| --- | --- | --- |
| Agent busy with a submittable draft | `task:submitTooltipQueueMessage` | Queue message |
| Plan mode with no higher-priority queue action | `task:submitTooltipRequestPlanChanges` | Request plan changes |
| Ordinary submission | `task:send` | Send |

Use the existing queue-before-plan precedence. Disabled explanations belong
to the existing wrapper descriptions. Reuse the native button and its
submit handler. Keep the desktop shortcut tooltip, disabled behavior, icons,
and touch sizing in their current paths.

The phone entry point is the task's Chat tab. The named arrow stays in the
composer's lower toolbar, next to the standard controls and above bottom
navigation. The rendered exemplar is the current mobile task chat. The
existing composer provides the tap path, viewport handling, and focus policy.
The desktop visual composition and navigation require no design change.

## Verification

Extend the existing mobile submit target component coverage to locate each
enabled action by its accessible name. Include the queue-before-plan case.
Extend the existing Pixel 5 E2E follow-up so it finds Send by role and name,
taps it, and continues the existing message and focus checks.
