---
status: current
system: ui
requirements:
  - REQ-UI-MOBILE-TASK-LAYOUT-001
  - REQ-UI-MOBILE-TASK-LAYOUT-002
  - REQ-UI-MOBILE-TASK-LAYOUT-003
---

# Mobile task layout design

## Purpose and boundaries

REQ-UI-MOBILE-TASK-LAYOUT-001 belongs to UI because these surfaces share a responsive layout rule. Reserve intrinsic space for controls before allocating the remaining viewport to scrolling content. Reuse existing handlers, accessible names, disabled states and focus management. There are no changes to APIs, storage, permissions or telemetry.

## Task creation (.1)

Keep TaskCreateDialogContent mounted across resizes. Follow the full-height view editor in mobile-tasks-page-client.tsx for dynamic height and a single scrolling body. The form has enough nested settings to justify the whole phone screen. Scope overrides to this dialog. Neutralize DialogContent's sm width cap and DialogFooter's sm row below md. Move the caller's 900px sizing and coordinated footer variants to md and cap width at the available space. Retain the centered desktop dialog.

Reuse useVisualViewportOffset for keyboard updates. Detect a keyboard from the reduction in visual viewport height relative to the layout viewport, independently of offsetTop. Position the dialog at the visual viewport's top and size it to the visible height so panning does not hide the footer. Use 100dvh when no keyboard overlays the layout viewport. Clear safe insets once. Let the form fill the column with min-height zero. Keep dismissal and the primary submit group outside task-create-form-body. On short phone viewports, move supporting text and errors into the scroll region and keep alternate submit actions in a 44px More options control beside the primary action. Mount the overflow menu after the trigger's touch click finishes so its actions cannot receive the same touch sequence. Keep delayed keyboard-shortcut tooltips off phone submit targets so they cannot cover the overflow menu. Retain the disabled-reason explanation on phone and the shortcut tooltip on desktop. Keep the focused prompt caret within the form body's clipping bounds as viewport changes settle. Preserve recovery actions, pending state, draft and focus return.

## Task chat (.2, .5)

For .5, use the visual viewport allocation as an upper bound. In resolveDockedChatInputLayout keep the fixed bottom anchor and maxHeight, and let the dock size to its controls. Use the standard 110px composer default as the docked shell minimum, including the action row. Let the shell fit taller controls when text is enlarged. Keep status and context outside that basis. Allow intrinsic controls to fit, with long text scrolling inside the editor. Keep docked auto-expansion disabled and leave the saved undocked height untouched. ChatInputArea already observes the actual dock height. Use that measurement plus bottom occlusion for the spacer so the clarification panel can use released space. Preserve the existing panning and transcript reservations.

When a phone keyboard docks the composer, measure the space left after its footer and other siblings. Reserve up to 80px for the transcript while leaving at least 48px for the question when space permits. Fit the answer field within the question scroll region, including the row borders, and scroll longer answers inside the field. Restore the normal reservation on dismissal.

On phones, the question region can shrink after the browser has already scrolled to the focused answer. Observe that region and the answer row while mounted, and also check visibility when focus enters the row. When the row contains focus and its bottom falls below the region, scroll only that region by the overflow. Leave browsing and transcript scrolling alone.

Follow [phone composer actions](phone-composer-actions.md). In ChatInputBody allow the editor shell to fit the single phone action row and any enlarged text. Measure the actual clipped ancestor. Make the phone minimum the toolbar's intrinsic block size plus the editable line, retaining user height above that floor. Prefer intrinsic flex sizing. If the resize calculation requires a number, observe the toolbar alone and release the observer on unmount. Keep long drafts scrolling inside the field and let history yield space. When visualViewport reports a keyboard overlay, dock the composer to its visible bottom even when offsetTop shows panning. Keep the transcript and response inside both visible viewport edges: reserve top space when panning moves the visible top below the transcript's layout top, then restore that space when the viewport returns. Reserve the docked composer's measured height in the footer allocation so the transcript ends above it. If the newest response was visible before the viewport changed, align it without taking focus from the composer; keep the reader's position when they were browsing older messages. For an oversized latest response, keep its beginning visible during automatic keyboard alignment. When the reader deliberately scrolls to the transcript end, align the response's final edge to the transcript end and keep that alignment stable through subsequent scroll and resize events. Retain one editable line, usage controls and Send together. Do not reserve space for a second toolbar.

## List (.3)

Follow [phone List views](mobile-list-saved-views.md) and [the List decision](../../../decisions/2026-10-26-phone-list-sidebar-views.md). Give mobile-list-view-tabs 4px block padding around a 44px target with a centered 36px visible face. Preserve the 16px gutter, selected styling, tab strip scrolling, search and results scroller. Scope SidebarViewChips changes to phone List.

## Responsive checks (.4)

Use the existing md boundary regardless of pointer precision. Check target edges against each clipping ancestor and the visual viewport after resize and keyboard recovery. Keep native controls focusable and preserve visible focus indicators. Compare the desktop and phone layouts without remounting an edited form.

## Files and Changes (REQ-UI-MOBILE-TASK-LAYOUT-002)

### Panel spacing (.1)

Use the existing phone Views destinations and full-height panel scrollers. TaskFilesPanel nests SessionPanel and SessionPanelContent, both padded by default. Override those in the phone Files branch only. Remove the extra outer padding around MobileChangesPanel in session-mobile-layout.tsx and override PanelBody padding locally. Give each toolbar and tree a single effective 8px inset before root controls. Count row padding toward that inset. Eliminate extra block padding between toolbar, section and rows. Keep the safe bottom inset and review progress outside the scrollable rows. Leave shared primitives and the file viewer unchanged.

In file-browser-parts.tsx keep the 44px minimum and reserve the rightmost 44px for the menu. Use 8px phone depth increments with a bounded indentation budget like Changes. Align file icons with folder icons at the same depth. Retain the full path and distinct disclosure state at the cap. Center a compact selection highlight within the hit area.

### Metadata (.2)

Preserve [Changes row containment](../requirements/changes-file-row-containment.md). Remove outer vertical padding around touch file buttons on phones. In changes-panel-touch-file-row.tsx use a wrapping flex line for tree basename and a nonshrinking group of counts and status. Let the group move intact below the name when necessary. Keep list-mode directory placement and the existing full-path menu. Allow enlarged text, long names and confirmations to increase measured height.

### Scrolling and actions (.3)

Match normal phone estimates in file-browser-parts.tsx and changes-timeline-working-tree.tsx to the rendered 44px rows. Retain measured overrides, stable keys and scroll anchoring. Recheck after mode or width changes. Keep menu activation separate from opening the row, preserving repository and staged-layer identity. No file mutation, Git operation, saved preference or routing change.

## Phone writing space (REQ-UI-MOBILE-TASK-LAYOUT-003)

### Height allocation (.1, .2)

The `mobileWritingSpace` classes in `TaskDescriptionInput` size the editor in `dvh`. A keyboard that overlays the layout viewport does not change `dvh`, so the editor can be taller than the visible form. Replace those classes with flex allocation inside `task-create-form-body`, whose height already follows `useVisualViewportOffset`. Do not compute a pixel height in JavaScript.

On phone create mode the body is a flex column. The prompt section grows through `DialogPromptSection`, `TaskFormInputs` and `TaskPromptReferenceEditor`. Attachments and the toolbar keep their intrinsic size; the editor element takes the rest and stays the scroll container, so `useKeepFocusedTaskPromptCaretVisible` keeps working. The minimum is one editable line plus the toolbar.

With the keyboard closed, the prompt shares the body with the choices below it. With the keyboard open, the prompt takes the full body height and the choices follow it in the same scroll region. Supporting notices move below the choices so they do not push the composer actions out of view; a submit error stays first. While a text input such as Task name is focused, the prompt drops to its minimum so the field stays visible. Attachments that wrap shrink and scroll within the box before the editor or toolbar is clipped. Switch on the existing `keyboardOpen` flag without remounting the editor. Session, edit and desktop forms keep their sizing.

### Choices (.3, .4)

The `compact` trigger in `WorkflowSelectorRow` adopts the frame of the inline repository trigger in the mixed repository chips and left-aligns its name. The non-compact trigger is unchanged.

`renderExecutorProfileOptionLabel` serves both options and the trigger. For the trigger, omit the provider badge when it matches the profile name, and size a differing badge without a percentage of the trigger content so the name truncates first. Option rows are unchanged.

### Footer inset (.5)

`TaskCreateDialogFooterSlot` applies `env(safe-area-inset-bottom)` only while the keyboard is closed.
