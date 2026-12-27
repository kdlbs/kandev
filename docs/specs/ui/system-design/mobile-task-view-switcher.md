---
status: current
system: ui
requirements:
  - REQ-UI-TASK-VIEW-SWITCHER-001
---

# Phone task view switcher design

UI owns the interaction because it switches between task views across multiple
systems. The Canvas system continues to own release eligibility, authorization,
host runtime state, and first presentation.

## One header control and one sheet

Reuse the existing header row in `SessionMobileLayout` and `CanvasHostFrame`.
Put **Views ▾** before the existing trailing actions and let the title
truncate. Keep the task picker and app navigation distinct. The data scope
label also truncates on narrow Canvas headers. On the narrowest screens, keep
the Views label and reduce decorative spacing in the task header. The Kandev
header sits outside the frame and can show Views while the runtime loads or
fails. Bind it to authorized task metadata from the host. A workspace
Canvas or a host that cannot resolve an authorized task keeps app navigation.

Extend the shipped Panels `MobilePickerSheet` pattern to take the same
destination list in both hosts. Put Chat, Plan, and Terminal at the top. List
task Canvases by name. Group Changes, Files, Review, Status, and eligible
tools below them. Mark the current view with a check and an accessible
current-state indicator. Put plan and change counts or indicators on their rows.
Keep an unseen-plan indicator on Views and urgent connection feedback in the
header. Load the plan on Canvas for the indicator. Mark it seen when the user
opens Plan. Reuse eligibility and existing view, tool, and Status handlers.

A temporary sheet fits a choice between full-screen surfaces. It frees the
fixed footer and puts destination rows within reach near the bottom of the
screen. The tradeoff is one extra tap for Chat, Plan, and Terminal. Keep the
trigger in a predictable position and the main choices in a fixed order.
The sheet owns its vertical scroll. Use dynamic viewport sizing and safe-area
padding. Escape and tap outside dismiss it and restore trigger focus. On
selection, move focus into the destination after it mounts.

## Route handoff and layout

Keep the focused Canvas route and the receipt-based automatic presentation.
The task shell switches local panels through the existing session action.
From Canvas, open the canonical task link with a view activation scoped to
the task, workspace, and browser history entry. Reuse an available session from
the task's authorized session list, preferring its last selected session.
The workbench applies the requested view when its matching task mounts and
carries the choice into the session if session data arrives later.
Consume a Port Forwarding request when management opens. Keep the explicit task
entry after consuming the request so reload does not reopen management or
redirect to a Canvas.
The entry receives no automatic Canvas redirect, so an unseen Canvas
cannot override the choice. Ordinary task navigation uses a new history entry. Use existing view fallback behavior
when a destination becomes unavailable. Push only when the route changes so
browser Back still works after opening Canvas.

Remove the phone footer and its layout reservation together. Keep composer,
plan actions, and terminal keybar offsets based on their own controls,
the visual viewport, and the device safe area. Reuse the existing state
owners for chat drafts, plan state, terminal sessions, and Canvas runtime.

## Compatibility and proof

The [mobile task chrome design](mobile-task-chrome.md) defines the surrounding
header and its task controls. The view switcher uses the
same focused Canvas route defined in the
[task-entry presentation design](../../canvases/system-design/task-entry-presentation.md).
Test automatic and direct Canvas entry, a second unseen Canvas during explicit
return, both directions of switching, long lists, keyboard and safe-area
clearance, and the desktop and tablet breakpoint paths.

See the [work package](../../../plans/mobile-task-view-switcher/plan.md).
