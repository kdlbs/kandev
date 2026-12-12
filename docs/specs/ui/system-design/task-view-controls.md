---
status: current
system: ui
requirements:
  - REQ-UI-TASK-VIEW-CONTROLS-001
  - REQ-UI-TASK-VIEW-CONTROLS-002
---

# Board and list controls

## Requirement mapping

| Requirement | Design section |
| --- | --- |
| `REQ-UI-TASK-VIEW-CONTROLS-001` | [Toolbar and navigation](#toolbar-and-navigation), [Task list presentation](#task-list-presentation) |
| `REQ-UI-TASK-VIEW-CONTROLS-002` | [Card presentation](#card-presentation) |

## Toolbar and navigation

`KanbanHeader` and the Office `TasksToolbar` share the order and accessible names of the task controls.
The toolbar uses square icon triggers with tooltips and accessible names. The view switch retains its selected state.
Each surface supplies its current labels and handlers. The phone sheet uses visible labels for its choices.
The regular toolbar keeps Pipeline, Graph, and Threads available in the existing navigation.

The regular surface uses `resolveTaskListingNavigation` for explicit view changes and `useTaskListingView` for its remembered view.
Carry the current search text and supported scope when the operator chooses Board or List.
Use the existing workspace-scoped workflow and repository settings.
On the List route, read explicit `workflow`, `repository`, and `q` through the current query parser.
Explicit routes and Back/Forward retain priority over remembered views.
Carry the effective search once. The existing List debounce owns subsequent typing.

The Board can select several repositories. List can represent one.
If the Board selection contains several repositories, retain that selection for Board.
List uses its prior compatible repository scope or shows All repositories with its effective selection visible.
Archive scope belongs to List. Board keeps its current archive policy.
Resolve scope against the destination workspace before applying it.

Desktop Filter opens the existing filter controls. Display uses the grouped menu.
On the regular Board, the Filter shortcut can reveal the existing Filters group directly.
An independent Display opening starts with the existing collapsed groups.
List owns its archive and repository actions. Retain active plugin filters on eligible views.

On phones, `KanbanHeaderMobile` and `MobileMenuSheet` own view settings and one sheet scroll region.
Reuse their labeled controls and safe-area handling. Keep search readable and selectable.
The Office presentation and its grouping rules are in [Office task browsing and details](../../office/system-design/task-workspace.md).

## Task list presentation

Regular and Office List share the row frame, title, separators, and group headings.
Headings show a disclosure control and count. Each surface owns its group identity and collapse state.
Regular List keeps collapse local to the current list. It keeps its task metadata, archive actions, and rich details preference.
Desktop rows can show two lines of title text. Phone rows use one title line to keep the list compact.
The row reserves space for the title and keeps actions reachable at narrow widths.

## Card presentation

`CardTitle` uses two lines inside `KanbanCardBody`. Keep enough width for the title when actions and indicators appear.
Optional details control description and repository chips. Active work, review, priority, relationship, and move indicators keep their current contracts.
Place the preference in the existing display state path as a browser-local Board choice.
Keep the portable List details preference independent.

Changing the display choice only affects presentation. Use the existing variable-height card measurement in [Adaptive Kanban](adaptive-kanban.md).
Exercise keyboard focus and the selected-card preview after card height changes.

## Related contracts

- [Task listing display preferences](task-listing-display-preferences.md)
- [Task List workflow grouping](task-list-workflow-step-grouping.md)
- [Control sizing](../requirements/control-sizing.md)
