---
status: draft
system: ui
created: 2026-12-31
requirements:
  - REQ-UI-MOBILE-TASK-NAVIGATION-002
  - REQ-UI-MOBILE-TASK-NAVIGATION-003
  - REQ-UI-MOBILE-TASK-NAVIGATION-004
  - REQ-UI-MOBILE-TASK-NAVIGATION-005
owners:
  - kandev
---

# Phone task feedback system design

## Purpose and boundaries

Phone presentation behavior for overlays, board position and state labels. See
[mobile task navigation](../requirements/mobile-task-navigation.md). No backend
or API change. Desktop behavior does not change.

## Requirement mapping

| Requirement | Section |
| --- | --- |
| REQ-UI-MOBILE-TASK-NAVIGATION-002 | Back dismissal |
| REQ-UI-MOBILE-TASK-NAVIGATION-003 | Board position after creation |
| REQ-UI-MOBILE-TASK-NAVIGATION-004 | State labels and targets |
| REQ-UI-MOBILE-TASK-NAVIGATION-005 | Compact controls |

## Back dismissal

One shared hook owns a history entry per open phone overlay. Opening pushes an
entry; `popstate` closes the topmost overlay; closing from the UI removes the
entry. `components/settings/editable-card.tsx` is the in-repo precedent for the
push and pop. The hook must work with `lib/routing/navigation-guard.ts`, which
wraps `pushState` to record positions. A navigation started inside an overlay
replaces the overlay entry instead of traversing back afterwards. A handoff from
one drawer to another reuses the entry.

## Board position after creation

The board already stores the phone step per workflow
(`mobileKanban.activeStepIdByWorkflowId`). After a successful phone creation
with `autoFocus`, the board records a one-shot intent for the new task ID, sets
the step from the task's current step, and follows its first step change. A
manual step or workflow change cancels the intent.

## State labels and targets

The phone session row maps `WAITING_FOR_INPUT` without a pending request to the
"Ready" label through i18next. The creation footer renders its existing
`disabledReason` as text on phone. Small controls grow their hit area with
coarse-pointer padding; their visible size is unchanged.

## Compact controls

The listed actions force their face to 44px with `min-h-11` or `h-11` on a
bordered or filled control. Remove those overrides so the shared Button's own
touch face and invisible target apply, using the `phone-action` class where a
36px inline action is required. Do not add a new size variant. Desktop classes
stay as they are.

The step navigator, board header, navigation menu header and Changes toolbar are
phone layout changes in their existing components. Select tasks stays visible as
required by the bulk task color contract.

## Verification design

Phone Playwright covers each journey with real history traversal. Desktop keeps
its current specs.

## Plugin actions in phone menus

The composer's More actions sheet and the navigation menu's Plugins group set
`PluginActionRowsContext`. Inside them `host.ui.Action` renders a full-width row:
name, then value. Headers and desktop surfaces keep compact actions. A custom
plugin trigger with `aria-expanded` below mid-screen scrolls up before the
plugin handles the tap, so a panel that sizes itself from the trigger has room.

## Phone session list

Rows share one column order: number, agent logo, name and details, actions menu.
The primary star follows the name. Model, repository and state share the line
under it.
