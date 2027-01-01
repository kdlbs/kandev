---
created: 2026-12-27
status: implemented
requirements:
  - REQ-UI-MOBILE-MENU-009
  - REQ-UI-MOBILE-TASK-CHROME-002
  - REQ-AGENTS-SHARED-IMAGE-INSPECTION-001
  - REQ-TASKS-QUESTION-IMAGES-003
system_design:
  - ../../specs/ui/system-design/unified-mobile-navigation.md
  - ../../specs/agents/system-design/shared-image-inspection.md
  - ../../specs/tasks/system-design/question-image-previews.md
  - ../../specs/ui/system-design/mobile-task-chrome.md
legacy_specs: []
---

# Implementation Plan: Phone task context

## Overview

Follow one journey from List into a task and between its sessions.
Establish per-session correctness first, then fit that information into
the existing phone surfaces and verify the journey together.

## Scope

### In scope

Full-width List, full-screen creation, complex selectors, workflow subtitle, session identity and live activity in the
phone picker, explicit request indicators and one toolbar for chat images. See [requirements](../../specs/ui/requirements/mobile-task-chrome.md).

### Out of scope

No new routes, task sorting, provider behavior, persisted rename,
workflow mutation or desktop redesign. Publication is deferred to the assigned PR step.

## Technical approach

Keep KanbanHeaderMobile on PageTopbar and scope the solid treatment to List.
Reuse the task switcher's step lookup in MobileTaskTitle. Share the model
selector's pure summary with useSessionRows and reconcile per-session data
before StateBadge renders. Keep the existing drawer and actions.
Remove the extra list inset in mobile-tasks-page-client.tsx. Retain the
TaskCreateDialog form and size its phone shell to the visible viewport.
Inspect ComboboxTrigger, ModelConfigSelectorTrigger and specialized trigger
wrappers for event interception across the entire painted selector. See the
[design](../../specs/ui/system-design/mobile-task-chrome.md#phone-task-context).

[T3 Code](https://github.com/pingdotgg/t3code/blob/main/docs/user/thread-sidebar.md)
reduces repeated information within mobile groups. Apply that to the count
and duplicate model labels. [Paseo](https://paseo.sh/) makes work states
easy to scan. Use a consistent status line without reordering sessions.

## ASCII UI preview

UI-01. Open List, then open a task (.1, .2, .5, .6, .9). The supplied screenshot
shows a blurred workspace above List and a Git-only subtitle. Keep both
headers fixed, with only the rows or current panel scrolling.

```text
Phone List                         Phone task
All tasks v Default [Search][Menu]  <  Database backup v   [Question]
Database backup      1m     [...]     Review . o Fix and verify
Review . Question
Pi Roam              2m     [...]    Chat
Done
                      (+)            [Luna High v]        [Send]
```

The plus floats above the bottom safe area. Scroll the last row above it.
Saved views remain available through the current view name.

UI-02. Tap the title area or request label (.3 through .5, .9 and .10).
Open one drawer. Back dismisses it without leaving the task.

```text
Phone context drawer
Database backup
Review     Step 3 of 4                 [Move]
Sessions (2)                           [+ New]
  Audit                                  [...]
  Question . Astra Medium
> Fix and verify *                       [...]
  o Running . Luna High
[Chat] [Changes +1453 -71] [Files] [Terminal]
[More views] [Switch task]
[Task actions] [App menu]

After model change     Fix and verify . Luna High
After rejected change  Fix and verify . Luna Max
Idle                   Review (no request badge)
Permission pending     Review . Approval
Unavailable step       title only
Failed initial read    Sessions unavailable  [Retry]
```

UI-03. Desktop and tablet remain on their existing layouts (.5).

```text
Desktop: sidebar | task title / workflow | layout actions
                 | session tabs          | workbench
Tablet:  task title / actions
         current panel
```

The hierarchy and entry points are required. Wording, widths, icons and
example values are illustrative. The chevron opens a picker. The leading
marker denotes selection and the star denotes primary. The drawer body scrolls under the heading. Compare each view to the corresponding browser
scenario, including localized labels and safe-area clearance.

UI-04. New task from List or board (.7, .8). Phone fills the visual
viewport. Header and actions stay fixed. Only the form scrolls. A picker
returns to the same draft. Desktop retains its centered dialog.

```text
Phone                          Desktop
[X] New task        [Options]  +------ New task ------+
                               | Existing desktop form |
+---------------------------+  | Repository   Branch   |
| What should the agent do? |  | Agent        Executor |
|                           |  | [Create] [Start task] |
|   flexible writing area   |  +-----------------------+
|                           |
| [Attach files]            |  Phone Options drawer
+---------------------------+  Runs on        Local >
[kandev / main v] [Feature v]  Priority      Normal >
[Codex          Luna High v]  Dependencies    None >
[Save only]      [Start task]  Tools      Default >
                               [Done]
```

Tap Codex, the gap or Luna High to open the existing agent picker.
Use a screen-reader label for the description. Show one setup summary
while typing in short viewports. Preserve the existing submit policy.
Each bracketed choice is one target from icon through chevron. Preserve
existing optional controls, localized labels and creation defaults.
On failure show inline feedback and keep the draft editable.

UI-05. Tap an image in chat. Both shared and question previews (.6
and .7 respectively) use one fixed phone bar above the scrolling canvas.
Keep desktop placement. Labels are illustrative. Verify both modes and
dismissal in the image inspection and question preview browser cases.

```text
Phone, Fit or Actual size          Desktop (unchanged)
[Fit] [Actual size]       [X]      Image title             [X]
                                   +--------------------------+
   Image canvas                    |       Image canvas       |
   <     gallery only      >       +--------------------------+
   Caption and 1/3 if present      [Fit] [Actual size]
```

A failed image still has Close. No empty footer or second controls row.

UI-06. App menu from List or task context, AC-UI-MOBILE-MENU-009.1 through
.3. Replace separate title, workspace and customize rows and bare percentage
chips. Keep workspace and close fixed, then scroll content as a unit.
The plugin data below is illustrative. Saved layouts can vary the rows.

```text
Phone, closed details               Phone, expanded in place
[Default v]       [Customize] [X]   [Default v]       [Customize] [X]
[Search tasks                  ]   [Search tasks                  ]
[New task] [Quick Chat] [Terminal]  [New task] [Quick Chat] [Terminal]
Home / Projects / Tasks             Home / Projects / Tasks
Plugins                             Plugins
[Codex usage           20%   >]    [Codex usage            20%  v]
[Plugin command]          [Info]      5-hour limit . 20% used
System metrics / Utilities            Resets in 2h 15m
                                    [Plugin command]          [Info]
Desktop (unchanged)                 System metrics / Utilities
Sidebar | Top bar [Action] -> hover or focus help
```

Status details expand without a second sheet. Commands and destinations
keep their own actions. Show no disclosure for a readout without details.

UI-07. Rotate List or a task (.11 through .13). Today desktop panels crowd
the chat and every message has a footer. Use two panes on wide phones.

```text
All tasks  Search Menu | Backup failure v
                       | Review · Fix and verify
> Backup failure       |              Why did the backup fail?
  Review · 1m          | The archive started too soon.
  Pi Roam              | > 4  Working… · 12m 59s
  Done · 2m            | Tap message -> Copy Source Info Star Time
                  (+)  | [ Write a message…     Model v  Send ]
```

Select a row to change chat. Tap a message to reveal its footer.
Tap again to collapse. Desktop keeps hover and focus.

## Tests

Order 04 extends plugin-action.test.tsx for help versus activation and
app-nav-sheet.test.tsx for menu lifetime. See the [menu design](../../specs/ui/system-design/unified-mobile-navigation.md#compact-phone-menu-and-disclosure).


Extend use-task-pending-input.test.tsx for resolved and idle requests
(.10). Order 03 covers image toolbar geometry through browser tests.


Extend session-mobile-top-bar.test.tsx with “updates the current step”
(.2), mobile-sessions-section.test.tsx with “tracks model rollback” and
“keeps sibling states independent” (.3, .4). Measure .1 and .5 in browser.

Extend combobox.test.tsx and model-config-selector.test.tsx for single
activation and disabled controls (.8). Browser geometry proves .6 and .7.

Order 01 covers breakpoint transitions and live activity in Vitest.
Extend mobile-message-metadata-overflow, mobile-session-context and
mobile-list-saved-views for UI-07. Exercise existing favorite and timestamp
flows after revealing their controls.

## E2E tests

Order 04 covers menu reachability and plugin details with mobile-chrome
mobile-unified-navigation.spec.ts and mobile-plugin-topbar.spec.ts, plus
chromium plugin-action-ux.spec.ts. It can start independently.


Order 01 covers idle, question and approval transitions in
session/mobile-session-context.spec.ts on mobile-chrome. Order 03 extends
chat/mobile-image-inspection.spec.ts and chat/mobile-question-image-previews.spec.ts
and their chromium equivalents. It can start independently.


Order 02 uses mobile-chrome mobile-task-create-escape, mobile-model-selector
and mobile-create-task-agent-compatibility for .7 and .8. Its inventory
scenario requires a tap matrix across the remaining distinct trigger families.

Under apps/web/e2e/tests use mobile-chrome for task/mobile-list-saved-views.spec.ts
(.1, .6), workflow/mobile-workflow-session-focus.spec.ts (.2, .9) and
session/mobile-session-context.spec.ts (.3 through .5). Check chromium
workflow/workflow-session-focus.spec.ts for .5. Exact scenario names and
commands are in the order.

## Work orders

- [x] [Task 01: Phone task context](task-01-phone-context.md)
- [x] [Task 02: Screen and selector interaction](task-02-screen-selectors.md)
- [x] [Task 03: One phone image toolbar](task-03-image-toolbar.md)
- [x] [Task 04: Mobile menu and plugin details](task-04-menu-plugins.md)

## Decisions

2026-12-27. User feedback on UI-01 and UI-02 requests less header clutter,
full-width rows, full-screen creation and reliable taps. For .2 and .3
replace the proposed Git line and duplicate model pill with title, step,
session position and Views. Recheck step and model. Extend list and step
for .6 and .9. Add create-screen and selector scenarios for .7 and .8.
B is the working proposal pending visual choice. A would need an explicit
change to the existing Views contract for persistent bottom navigation.
Both orders can start independently. Run the combined List-to-create
journey in 02 after 01 lands. No implementation evidence exists yet.

2026-12-27. The user chose a B/C mix, the Opus list with floating
creation and more writing room. This supersedes the provisional B choice.
Keep direct Views and use one session context drawer instead of the simple
picker. Use the two-line Opus variant and restore the floating plus instead
of inline creation. Replace the tall setup fields with two compact rows
and Options. Recheck .1, .6, .9 in list, step and drawer and .7, .8 in
create-screen, agent-hit and inventory-hit, including draft preservation.
The two-line list and exact Options grouping are design interpretations.
No implementation evidence existed before the change.

2026-12-27. The user requested the Opus review suggestions in updated
screenshots. UI-01 and UI-02 now use a single header opening one context
drawer. UI-04 moves Options to the header and frames the setup controls.
This replaces the direct Views and two-bar proposal. Recheck list (.6),
step and drawer (.9), create-screen (.7) and selector activation (.8).
The screenshots exercise a preview. Product integration must reconcile
the standalone Views and title-picker requirements before rollout.

2026-12-27. The user accepted the reviewed layout and requested explicit
questions and approvals only. This supersedes the generic amber input icon
and waiting count in UI-01 and UI-02. Repeat list, activity, drawer and
requests for .4, .6, .9 and .10. The user also reported two toolbars on
chat images. UI-05 replaces the split controls with one phone bar. Run
shared-image, question-image and desktop-image in 03 for the image criteria.
Earlier preview captures illustrate the prior proposal only.

2026-12-27. The user identified the crowded Menu and a plugin hover
interaction. Propose a compact workspace header and explicit tap disclosure
in UI-06. Verify menu, plugin-details and desktop-help against
AC-UI-MOBILE-MENU-009.1 through .3. Identify the actual contributions before
assuming that the host can expose their help. The prototype uses sample data.

2026-12-27. The user requested hidden message footers, elapsed time on the
left and a usable landscape layout. Extend order 01 with message-reveal,
working-time and rotation. Recheck .11 through .13 and List, drawer and
creation across rotation. The 951 by 669 viewport approximates the supplied
image at 3x scale. Actual browser dimensions and pointer mode remain unknown.

2026-12-27. The user chose a compact left task sidebar and selected chat
on the right for iPhone Duo landscape. This supersedes the wide single-pane
proposal. Recheck .13 in rotation including delayed selection, independent
scrolling and draft isolation. Pane widths are provisional.

## Verification results

Implementation is recorded at the current revision in each work order receipt. The focused changed-file suite passed (224 Vitest tests across 15 files), along with web typecheck, i18n validation, documentation and plan validation, and format checks. Mobile E2E ran 44 cases; one shared-run backend port collision passed on isolated rerun. Desktop E2E ran 17 cases; one fixture-dependent workflow case passed on isolated rerun. Mobile list conformance passed 3 cases. Browser screenshots are retained under `/root/.cache/kdev-control/runs/phone-task-context-impl-20261227/captures/`; detailed run logs are under the sibling `reports/` directory.

## Risks

A late list response can reverse a session transition or make the user
answer the wrong conversation. Hold an old response across a newer event
and inspect both rows before and after releasing it. The precise source
of the reported blur and wrong state still needs rendered reproduction.
