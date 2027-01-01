---
status: active
system: ui
created: 2026-09-09
owners:
  - Kandev frontend
---

# Control sizing requirements

## Overview

Equivalent controls must have consistent dimensions across Kandev.
The desktop Start Task dialog provides the reference density.
The UI system owns this reusable presentation contract across task, settings,
integration, and Office surfaces.

## Terminology

- **Standard control:** An ordinary action button or single-line field, including
  a select trigger or combobox trigger.
- **Compact control:** An explicit inline action within dense application chrome.
- **Touch context:** A phone viewport below 768px or a device whose primary pointer is coarse.
- **Desktop context:** A viewport of at least 768px with a fine primary pointer.
- **Content surface:** A selection card, navigation row, menu option, or multiline field.

## Requirements

### REQ-UI-CONTROL-SIZING-001: Consistent control dimensions

**Intent:** Equivalent actions and fields retain consistent desktop density
without reducing touch usability.

#### Acceptance criteria

- **AC-UI-CONTROL-SIZING-001.1:** In desktop context, standard controls shall
  have a height of 28px at the standard root font size.
- **AC-UI-CONTROL-SIZING-001.2:** In desktop context, explicit compact controls
  shall have a height of 24px at the standard root font size.
- **AC-UI-CONTROL-SIZING-001.3:** Adjacent controls with the same size role
  shall have equal heights, including attached picker, clear, and reveal actions.
- **AC-UI-CONTROL-SIZING-001.4:** In touch context, standard controls shall
  provide an active target at least 44px high. Standalone icon actions shall
  also provide an active target at least 44px wide.
- **AC-UI-CONTROL-SIZING-001.5:** When a viewport or pointer changes context,
  shared controls shall use that context's dimensions without losing their values or focus.
- **AC-UI-CONTROL-SIZING-001.6:** Disabled and busy states shall retain the
  control's size role. Primary styling shall not increase an ordinary action's height.
- **AC-UI-CONTROL-SIZING-001.7:** Long translated labels shall remain readable
  without overlapping neighboring controls. Equivalent controls shall retain equal heights.
- **AC-UI-CONTROL-SIZING-001.8:** Keyboard and touch activation shall retain
  existing actions, accessible names, focus behavior, and disabled behavior.
- **AC-UI-CONTROL-SIZING-001.9:** Text scaling shall remain available. Editable
  touch fields shall retain the existing focus anti-zoom behavior.
- **AC-UI-CONTROL-SIZING-001.10:** Content surfaces and documented specialized
  chrome shall retain their independent geometry. Their ordinary embedded actions
  shall follow the standard or compact control role.
- **AC-UI-CONTROL-SIZING-001.11:** At the standard root size, routine phone
  toolbar and list-header buttons shall have a 36px visible face within a
  non-overlapping target of at least 44px in each dimension. One line of
  actions shall occupy 44px including the target, with no extra vertical
  padding around the group. Floating buttons and calendar days retain their
  existing dimensions. Other shared controls follow
  AC-UI-CONTROL-SIZING-001.15.
- **AC-UI-CONTROL-SIZING-001.12:** At phone widths from 320px, the Automations
  list shall expose New Automation and a visible secondary menu trigger on
  one line at default English text size. Export and Import YAML shall remain
  reachable in one additional tap. Long translations and enlarged text may
  wrap without clipping actions or scrolling the document sideways.
- **AC-UI-CONTROL-SIZING-001.13:** In each phone action row, buttons shall
  have matching visible heights and aligned top and bottom edges regardless
  of variant, icon, priority or enabled state. Widths may follow content.
  In the Tasks sheet, Chat and New shall both use the routine 36px face
  and independent 44px minimum targets at standard text size.
- **AC-UI-CONTROL-SIZING-001.14:** At standard text size from 320px through
  the phone breakpoint, routine icon toolbars shall keep all actions on one
  line when their targets fit without decorative spacing. Office Tasks list
  view shall expose List, Board, Nesting, Filter, Sort and Group by together
  without clipping or horizontal scrolling.
- **AC-UI-CONTROL-SIZING-001.15:** In touch context, and on a desktop with an
  additional coarse pointer, shared standard buttons, single-line fields,
  select triggers and input groups shall paint a 32px face centered in a
  target of at least 44px at the standard root size. Standalone icon actions
  shall paint a 32px square. Background, outline, focus, invalid and unsaved
  states shall follow the face. A tap in the transparent part of the target
  shall activate the same control. Content that wraps shall enlarge the face.

## Compatibility

The dimensions use CSS pixels at a 16px root font and scale with that root font.
Existing documented compact mobile chrome, such as MobilePillButton, retains
its explicit exception. The sidebar New Task row follows the
[navigation hierarchy](navigation-hierarchy.md) contract.
Its compact Quick Chat and Terminal icon controls use 24px on fine-pointer desktop.
The simple New Task style and its labelled quick-action bar use ordinary 28px
controls. The old compact creation style retains its 36px navigation-row geometry.
Phone and coarse-pointer controls retain the 44px minimum target.

The settings typography contract remains authoritative for text roles.
This requirement adds the shared height contract for its controls.
The compact workflow navigation contract retains its overlay and task-move behavior.

## Out of scope

- Changes to task state, permissions, APIs, persistence, or action semantics.
- A new theme, density preference, or user-facing configuration.
- Uniform heights for multiline editors, selection cards, and menu options.
- Geometry inside third-party editors, terminals, or external plugin applications.

## Related documents

- [System design](../system-design/control-sizing.md)
- [Settings typography](settings-typography.md)
- [Compact workflow navigation](compact-workflow-step-navigation.md)
