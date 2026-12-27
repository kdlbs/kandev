---
created: 2026-12-15
status: done
requirements:
  - REQ-UI-CONTROL-SIZING-001
  - REQ-UI-PHONE-COMPOSER-001
system_design:
  - ../../specs/ui/system-design/control-sizing.md
  - ../../specs/ui/system-design/phone-composer-actions.md
legacy_specs: []
---

# Implementation Plan: Mobile action density

## Overview

Recover room for content on phones while preserving reliable taps. Apply the
[shared sizing requirements](../../specs/ui/requirements/control-sizing.md)
to toolbar and list actions, starting with workspace Automations.

## Scope

Include the shared button treatment, the Automations list and matching
routine actions identified in the [journey review](qa.md). Preserve tablet
and desktop sizing, field groups, menu rows, dialog safety actions, floating
creation actions and specialized navigation. No data or permission changes.

## Technical approach

Follow [Phone action rows](../../specs/ui/system-design/control-sizing.md#phone-action-rows).
Opt in at action groups. Keep shared Button defaults intact for other consumers.
Use the existing phone breakpoint, one settings scroller and responsive menu.
Keep export and import state in the page subtree across menu dismissal.
Reuse translated commands and the existing localized overflow label.

For the [phone composer](../../specs/ui/requirements/phone-composer-actions.md),
replace sideways discovery with fixed entry points and two focused sheets.
Follow the [composer design](../../specs/ui/system-design/phone-composer-actions.md).
See the [source comparison and width checks](qa.md#composer-investigation).

## ASCII UI preview

Workspace settings, Automations list. The header scrolls with the list.
The overflow menu owns its own scrolling and clears the safe area.

```text
Desktop unchanged
Automations        [Export] [Import YAML] [+ New Automation]

Phone before at 320px
Automations
      [Export] [Import YAML]
          [+ New Automation]

Phone proposed
Automations
[+ New Automation] [...]
------------------------
Daily issue triage

Phone overflow open
[ Export      ]
[ Import YAML ]

Office Tasks below search, 320px before
[List] [Board] | [Nest] [Filter] [Sort]
[Group]

Office Tasks proposed, icons shown by name
[List][Board][Nest][Filter][Sort][Group]

Phone routine actions, existing positions
Kanban       [Select tasks]
Office       [+ New Task]  Show system tasks
Task         [Done]              [Share]
Tasks sheet              [Chat] [+ New]
Automation row     Rule name    [On] [...]
                   Trigger and last run
Save bar           Required field message
                           [Reset] [Save]
```

For AC-UI-CONTROL-SIZING-001.14, hide the phone separator and remove
extra column gaps. Keep all six icons within the row at 320, 360 and 390px.
Verify active filter badges and the reduced board control set.

For AC-UI-CONTROL-SIZING-001.13, the fixed Tasks sheet header keeps Chat
and New aligned at 36px inside separate 44px targets. Check the visible
edges with and without Chat activity.

For AC-UI-CONTROL-SIZING-001.11 and .12 the visible primary action, adjacent
menu and single line at 320px, 360px and 390px are required.
Keep both commands content-sized and aligned within the page insets. Apply the same face to MobileSelectionToggle, Office New Task and the
task workflow step action. Remove the extra py-1 around MobileSelectionToggle.
Also keep settings validation above the actions when invalid, with no
duplicate dirty status. Place the bar in flow on phones. Show compact
automation rows with a separate switch and action menu. Collapse ancestors
before losing the current breadcrumb. Reclaim the Kanban selection row
by putting its entry in the existing header. Preserve direct cancellation. The sample data and alignment
are illustrative. Measure the 36px face, 44px target and space to first row.

### Task chat and Quick Chat

```text
Desktop unchanged
[Existing toolbar and model options]       [Send]

Phone before, partial strip
[Plan] [MCP] [Default] [Mo...       [Send]

Phone proposed
[Write a message                         ]
[Attach] [Mock Fast v]     [...]     [Send]

Model settings             More actions
Mock Fast (selected)       Plan mode
Mock Smart                 Session context
Reasoning     Medium       MCP connections
Mode          Default      Enhance prompt
                           Reset context

Running with extra controls
[Usage] [Plugin actions]
[Attach] [Mock Fast v]     [...]     [Stop]
```

For AC-UI-PHONE-COMPOSER-001.1 through .5 the main controls stay visible
below the editor. Bracketed text names icon functions. The two sheets
open separately and scroll vertically. Additional actions are conditional.
Keep the mode and provider labels supplied by the session.

### UI-03: Task chat with attachments and plan mode

```text
Phone today                     Phone proposed
[ Plan            x ]           [Plan  x]       [Implement][v]
[Continue working... ]          [Continue working...          ]
        [Implement][v]          [+] [Mock Slow v]  [...] [Send]
[+] [Model v] [...] [Send]

Phone file draft                Phone with no Plan chip
[@ changes... pin x]            [Continue working...          ]
[Write a message   ]            [+] [Mock Slow v]  [...] [Send]
[+] [Model v] [...] [Send]      More > Implement
                                     > Implement in fresh agent

Desktop unchanged
[Context chips]
[Editor]
[Existing toolbar ...] [Implement][v] [Send]
```

For AC-UI-PHONE-COMPOSER-001.6 and .7, the Plan chip and eligible action
share a fixed line above the editor. Extra chips scroll vertically below
that line. Keep one visible compact surface per chip. Spacing and labels
are illustrative. Pending uploads disable both implementation paths.
A failed upload retains its preview and retry. Verify with the chips and
plan-actions scenarios before and after the change.

## Tests

Use browser geometry and interaction checks. No new business logic is planned.

## E2E tests

Extend mobile-chrome layout/mobile-navigation-hierarchy.spec.ts for .4, .7,
.8, .11 and .12 including real edge taps and menu dismissal. Keep mobile
automation deletion and desktop managed import coverage. See the work order
for exact commands and adjacent journey checks.

For AC-UI-PHONE-COMPOSER-001.1 through .5, extend mobile-model-selector,
mobile-session-mode-mismatch and mobile-session-configuration-feedback in
mobile-chrome. Task 02 lists adjacent reset, attachment and plugin checks.

## Work orders

- [x] [Task 01: Compact phone actions](task-01-phone-actions.md) establishes shared sizing.
- [x] [Task 02: Phone composer](task-02-composer.md) applies it to the input row and verifies model, mode, action and plugin journeys.

## Verification results

Verified compact attachment chips and both implementation paths. Plan and
Implement share one line at 320, 360 and 390px. More keeps both commands
available with enlarged text or after removing the Plan chip.
See [the journey review](qa.md#follow-up-verification) for measured outcomes and the work orders for individual checks.

## Risks

Shrinking only the paint leaves stacked rows just as tall. Closing the menu
can unmount an import dialog or reset an export request. Check both outcomes.
