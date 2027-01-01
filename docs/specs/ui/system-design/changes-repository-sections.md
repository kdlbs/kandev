---
status: current
system: ui
requirements:
  - REQ-UI-CHANGES-ROOTS-001
---

# Changes by repository design

## Purpose and boundaries

UI composes existing Git and PR data in the shared Changes timeline.
Keep [bounded rendering](bounded-changes-rendering.md) and
[progressive Git refresh](../../../decisions/2026-09-30-progressive-workspace-git-refresh.md).
No new queries, storage or action permissions.

## Requirement mapping

REQ-UI-CHANGES-ROOTS-001 maps to grouping (criteria 1 and 2), interaction
(3 and 4) and responsive rendering (5 through 8).

## Grouping

In changes-panel-data.tsx derive header metadata from useReviewPRSelection and active
repository IDs with groupRootPullRequests before selecting a URL per root.
Only branch-scoped PRs and pending creations suppress Create PR. A linked
PR from another branch remains visible. Preserve the empty Git key for
the primary checkout when attached roots or submodules have named keys.
Preserve existing URL consumers. Match repository_id to the current root,
deduplicate by provider identity and retain each distinct PR. Use explicit
pending URLs only until synced. Allow the empty key as a single-root fallback
only when unambiguous. Keep unmatched provider items in a separate read-only
group with their original detail targets. Never assign task-wide PR metadata
to every root. Display only known states and use existing external link handling.

In ChangesPanelTimelineContent and ChangesWorkingTree group working and
history inputs before flattening with buildChangesTimelineRows. Use active
root order and include roots with only history or PRs. Retain the single-root
path and existing section defaults for clean roots. Keep session-wide content
outside root repetition. Emit one ordered row stream in the existing viewport.
Carry the parent identity through group descriptors, focus and measurement.
Use unfiltered membership and complete counts for actions and defaults.

## Interaction and recovery

Scope expansion, row keys and selection by context, stable root and section,
then path or commit detail target as applicable. Initialize defaults once per
group after membership resolves. Keep user overrides through enrichment,
filter clearing and reorder. Reset on context change. Preserve comparison
focus and reveal its ancestors. Bind FileSectionActions to onRepoStageAll,
onRepoUnstageAll and onRepoCommit for the owning repository. Reuse existing
pending, error and retry paths. Disable mutations when routing is ambiguous.
Retain existing push, create PR, base comparison and latest-commit behavior.
Refresh metadata in place without replacing local trees on provider failure.

## Responsive rendering

Keep full-width, transparent repository rows in VisibleTimelineNode without
a bottom shadow or border. Return the ordered rows from buildChangesTimelineRows
without adjacent repository padding. Keep history spacing, focused-row retention
and normal virtual measurements. Use the existing content gutter. In
ChangesRootHeader center the 12px disclosure over the 6px section marker
and start the name at the section label offset (6px plus 10px at default
scale). Apply the same geometry to collapsed roots and phone sections,
including inline files. Keep file indentation separate.

Use one nonwrapping line with a truncating name and sibling links. Measure
available row width on resize, reserving room for disclosure and a readable
name. Fit complete links in source order. When they cannot all fit, reserve
the actual +N trigger width and fit the longest remaining prefix. Allow
overflow alone at extreme widths. Recompute on font and data changes.
Use a single anchor for each status icon and number with a localized
accessible name and tooltip. Use emerald for open, purple and a merge
glyph for merged, and existing lifecycle icons for other known states.
Keep unknown states neutral. Preserve external targets and unassigned rows.

Use the shared responsive dropdown for remaining links with their numbers,
status and available titles. Keep trigger and menu independent of disclosure.
Restore focus on dismissal or to the root toggle if resize removes the trigger.
Use 44px touch targets and the phone bottom sheet.

In CommitRow reserve the desktop action height (18px at default scale)
on the inner flex line before hover. Keep the time and action controls
on one line, allowing the subject to truncate. Preserve natural growth
for larger fonts, separate detail rows and the touch layout.

Separate disclosure
buttons with aria-expanded from sibling links and actions. Use localized
status text and accessible names. Keep compact directory chains and preserve
the saved tree or flat preference. In the phone tree, an expanded top-level folder
with a single file shares one row with that file. If the entire section
contains just that file, the section disclosure also toggles the folder.
Place the folder under the state label, keep the diff and primary action
beside it and use the file menu for unstaging. Filtering a larger section
to one visible entry must retain the full section actions. Keep separate 44px tap
targets for disclosure, diff and actions. In the mobile task Changes view reuse the
full-height panel and its safe-area inset and single scroll owner for deep
trees. Keep the primary action visible, use counted overflow for extra PRs
and use the shared responsive menu for secondary actions when crowded.
Use 36px phone header controls inside 44px targets. Restore focus on dismissal.
