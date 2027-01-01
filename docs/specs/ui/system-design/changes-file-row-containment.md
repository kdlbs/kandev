---
status: current
system: ui
requirements:
  - REQ-UI-CHANGES-FILE-ROW-CONTAINMENT-001
  - REQ-UI-CHANGES-FILE-ROW-CONTAINMENT-002
  - REQ-UI-CHANGES-FILE-ROW-CONTAINMENT-003
---

# File-row containment

## Purpose and boundaries

The shared Changes timeline renders working-tree files and provider pull-request
files in both desktop `ChangesPanel` and phone `MobileChangesPanel`. This design
owns their responsive layout and path presentation. Existing Git and provider hooks remain
authoritative for paths, statistics, statuses, repository identity, and diff
selection.

## Requirement mapping

| Requirement | Design section |
| --- | --- |
| `REQ-UI-CHANGES-FILE-ROW-CONTAINMENT-001` | [Row layout contract](#row-layout-contract), [Responsive composition](#responsive-composition), [Verification](#verification) |
| `REQ-UI-CHANGES-FILE-ROW-CONTAINMENT-002` | [Touch file rows](#touch-file-rows), [Verification](#verification) |
| `REQ-UI-CHANGES-FILE-ROW-CONTAINMENT-003` | [Embedded checkouts](#embedded-checkouts) |

## Embedded checkouts

For display, treat a final slash as part of the last nonempty name. Split
`tools/nested/` into parent `tools` and leaf `nested/`. Share this convention
between `buildChangesTree` and `FileRow`. Preserve the input object, raw leaf
path, repository and layer for keys, titles, selection and actions. Continue
to skip empty paths. Generic tree nodes carry no Git classification.

Only working-tree untracked records ending in a slash receive the embedded
repository cue. This relies on the [status collector](../../platform/system-design/workspace-git-status.md)
enumerating individual files, with embedded checkouts returned as single
entries. Revisit this inference if ordinary directories can be collapsed.
Do not infer a remote, PR, branch or initialized submodule from the path.

Place a repository glyph beside the name with a localized accessible description.
On desktop show the explanation on hover or focus of the identity button.
On touch include it under the full path in the existing action menu. Use
`repositoryName` when present and localized attached-repository wording otherwise.
Keep the full path title and current row height, scroll owner and action slots.
Derive this presentation on each render so a complete status refresh removes
stale cues. Cover the shared path rule in model tests and exercise both
disclosures with a real nested clone in browser tests.

## Components and responsibilities

- `apps/web/components/task/changes-panel-file-row.tsx` remains the shipped
  working-tree exemplar: its path region can shrink, its directory context
  yields before the basename, and its trailing metadata cannot shrink.
- `apps/web/components/task/changes-panel-pr-files.tsx` renders provider file
  rows through `PRFileRow` and shall use the same shrink priorities without
  changing PR/repository-aware `onOpenDiff` arguments.
- `LineStat` and `FileStatusIcon` keep their current semantic and visual
  contracts. They do not own row sizing.
- `ChangesPanelBody` remains shared by desktop and phone compositions, so one
  row correction serves both viewports.

## Row layout contract

Each row keeps two horizontal regions. The leading icon-and-path region has a
zero minimum inline size and may shrink. Directory context truncates first;
the basename also accepts truncation when it alone exceeds the remaining width.
The trailing statistics-and-status region does not shrink. The existing full
path `title` remains on the path control.

Provider rows retain their existing containment layout. Working-tree rows also
apply the touch presentation below without rewriting paths or measuring text.

## Touch file rows

`FileRow` uses `useResponsiveBreakpoint` to choose the compact presentation
when `isMobile || !isFinePointer`. The existing row click handler continues
to own selection, image editing, and repository/layer-aware diff opening.
`FileRow` splits the path once for either presentation.
`TouchFileRowContent` renders a small file icon, a flexible filename-first
identity button, and one 44px ellipsis trigger. List mode puts the directory
on a secondary line; tree mode retains parent context and caps file indentation
at 24px so deep nesting cannot consume the filename or metadata width. Long
basenames wrap instead of ending in an ellipsis. The identity button itself
is at least 44px tall. Inline statistics share the secondary line without
taking space from the basename.

`TouchFileRowActions` reuses the shared DropdownMenu primitives, including
their inset phone sheet below 640px. Its label shows the full path with wrapping.
Stage/Unstage, Edit, and Discard call the existing callbacks with repository
identity. Menu events stop propagation so actions cannot open the diff. Pending
staging uses the existing per-file pending flag. Discard passes the persistent
ellipsis trigger as its confirmation anchor, outside the transient menu.

The action menu uses the shared DropdownMenu primitive for touch, keyboard,
and fine-pointer input. Browser checks wait for finite opening animations
before measuring or selecting a menu item. Single-file deletion opens its
confirmation after the menu's focus scope closes. Coarse-pointer file actions
use the compact Drawer at phone and tablet widths. Fine pointers retain the
anchored confirmation popover.

This follows the mobile UI language's visible contextual menu pattern and
the shipped `MobileChangesPanel` full-height content surface. Primary content
stays inline because scanning files is frequent; temporary action choices
use the existing bottom menu. The menu's open state is transient and is not
persisted. No file-list preference, scroll owner, or viewport container is
introduced. Fine-pointer desktop composition is retained.

## Responsive composition

- **Desktop outcome:** a resizable Dockview Changes panel, including its 180px
  supported minimum, keeps long paths clear of trailing metadata.
- **Mobile entry point and surface:** the existing Changes bottom-navigation
  item opens the focused `MobileChangesPanel`; the shared inline timeline and
  its single `PanelBody` scroll owner remain unchanged.
- **Nearest shipped exemplars:** the working-tree `FileRow` supplies the flex
  shrink geometry, while `MobileChangesPanel` supplies the phone composition.
- **Hierarchy and primary action:** file identity stays first, change evidence
  stays visible, and tapping the row still opens its diff.
- **Surface rationale:** file rows are primary, frequently scanned content, so
  in-place truncation fits better than a drawer, route, or horizontal scroller.
- **Shared logic:** all data, selection, Git mutations, and diff handlers remain
  shared; working-tree touch rows specialize presentation only.
- **Geometry:** dynamic viewport behavior, safe-area handling, touch sizing,
  and vertical scroll ownership are unchanged. The correction must not add
  panel-level or document-level horizontal overflow.

## Verification

- The existing focused Vitest suite continues to guard PR/repository-aware diff
  routing; browser tests own flex geometry and hit-testing evidence.
- Desktop Playwright seeds a long PR basename, resizes the Changes column to its
  supported minimum, and proves path/metadata separation, containment,
  hit-testing, diff opening, and no row or document horizontal overflow.
- Pixel 5 Playwright exercises the same seeded PR row through the existing
  mobile Changes entry point and proves the same visible and actionable result.
- Working-tree phone Playwright proves filename width, row density, long-name
  wrapping, menu containment and focus return, staging/unstaging, Edit, discard
  cancellation, diff navigation, and a 22-level tree. It checks 393px and 767px
  touch widths; the fine-pointer desktop test checks the 767px/768px transition.
- Desktop Git E2E and the existing file-row and tree Vitest suites guard inline
  actions, touch-menu routing, pending feedback, and tree behavior. Screenshots record the phone list, menu, and desktop surface.

## Related decisions

None. The correction reuses an existing row layout pattern and changes no
architecture boundary.
