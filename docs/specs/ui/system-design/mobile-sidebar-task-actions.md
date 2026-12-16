---
status: current
system: ui
requirements:
  - REQ-UI-MOBILE-SIDEBAR-TASK-ACTIONS-001
---

# Mobile Sidebar Task Actions System Design

## Purpose and boundaries

The UI system owns the sidebar action surface and how it responds to the viewport. The existing sidebar action owners still decide eligibility, selection scope, confirmation, and mutation behavior. The [shared mobile menu design](mobile-menu-backdrops.md) governs other Radix menus and keeps its 640px breakpoint.

## Requirement mapping

| Acceptance criteria | Design section |
| --- | --- |
| 001.1 and 001.2 | [Phone sheet](#phone-sheet) |
| 001.3 | [Page navigation](#page-navigation) |
| 001.4 | [Action ownership and lifecycle](#action-ownership-and-lifecycle) |

## Phone sheet

Select the phone presentation at the sidebar row with `useResponsiveBreakpoint().isMobile`. This covers both `SessionTaskSwitcherSheet` and the sidebar rendered into main navigation by `MobileTaskNavigationProvider`. Pass an explicit opener to the existing `TaskMenuButton` on phones and expose dialog semantics. Keep the row tap as task navigation. Route long-press and right-click to the same phone opener via the existing row gesture and `useMenuTouchDragCancel` coordination. Only the anchored presentation mounts modal Radix menu content.

Use the existing Drawer and the layout of `TaskManagementSheet` in `task-management-drawer.tsx` as the shipped pattern for the fixed header, Back, Close, and scroll body. Reuse shell markup where the callers can share it without altering Threads behavior. A transient action list fits an inset bottom sheet, including when a short landscape viewport makes its body scroll. Show the task title in the fixed header. Use the existing localized action, Close, and Back labels.

Keep the header outside the body. Bound the sheet by dynamic viewport height and bottom safe area. Use a single `min-h-0` vertical scroller with contained overscroll. Pin a pointer-transparent overflow cue to the bottom of the scroll region while content remains below it. Recalculate the cue when the viewport, page, or action list size changes. Keep the cue clear of the last row when the list reaches its end.

The sortable activator starts a drag only when the event target is within the row's DOM subtree. A portal does not remove a surface from its React ancestry. This boundary lets sheet touches reach the overlay's scroll machinery without arming a row drag. When a held touch opens the phone sheet, the row cancels that touch's release event so the browser cannot turn it into a click on the new content. The topmost active sheet owns touch and dismissal while the originating drawer retains its scroll position. There is one action-sheet backdrop across all its pages.

## Page navigation

Keep a transient page stack in the open action surface. Each page records a stable branch key, a heading, and its own scroll offset. A child opens at the top. Back restores the previous page's offset, clamped to its current scroll range, and focuses the originating button without changing that offset. Use the page heading when the origin is unavailable. Escape backs out one level in a child. Close and outside dismissal clear the stack and return to the opener when the sidebar is still present. Opening another row or leaving phone presentation starts a fresh interaction.

Use a single dialog with native buttons for actions and nested page links. Expose current choices through text or selection semantics. Only the current page is interactive. The existing order of action groups supplies the hierarchy, including the final removal group.

## Action ownership and lifecycle

Share sidebar action derivation from `TaskContextMenuItems` and its single and bulk groups. Keep existing handlers, lazy Nest candidates, plugin action entries, pending flags, and workflow options. Adapt the presentation of leaf items, separators, and branches at the sidebar boundary. Keep shared components that serve other surfaces on their current default presentation. Reuse existing option builders where available. Do not copy the existing Threads action list into the sidebar because its availability rules differ.

Opening a branch only changes the local page. Choosing a leaf uses the existing close and handoff sequence for that action. Release the action overlay before the next confirmation or form receives focus. Where an existing flow also closes the originating drawer, hand focus to the next surface through the existing handler. Keep actions keyed to the row or active selection. Close if the owning row disappears or the parent sidebar closes. A stale focus target falls back to the sidebar opener when available.

The phone sheet has no server or persistence changes. Existing task dialogs, requests, errors, and toasts remain authoritative.

## Reproduction and verification

Before the phone sheet, the sidebar path through `TaskItemWithContextMenu` stopped `touchstart` to protect the sortable row. The Radix scroll lock depended on that event and cancelled touch swipes in Chromium. A browser-only bypass restored scrolling. Use browser-level touch input for proof because `scrollIntoViewIfNeeded` can reach clipped rows even when user scrolling fails.

Cover both phone entry points, the 640–767px range, a long list, nested navigation, and the archive or form handoff. Confirm the drawer behind the action sheet stays stationary. Use the existing desktop grouping and sidebar action tests for compatibility.
