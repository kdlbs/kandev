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

In `changes-panel-data.tsx` derive header metadata from `useReviewPRSelection`
and active repository IDs. `groupRootPullRequests` groups observations across
the whole panel by provider PR identity. Recognized `pull`, `pullrequest`, and
`-/merge_requests` URL routes use the provider host, case-insensitive
repository path and PR number, ignoring query and fragment. Opaque URL shapes
retain their canonical full URL identity, including path, query and fragment.
This keeps hosts and repositories distinct while allowing a pending link to
match its confirmed PR. Use the same identity to match older records that lack
provider metadata. Retain the external target and presentation fields from the
confirmed status observation with the latest `last_synced_at` value. If status
observations have no sync timestamp, use the persisted row `updated_at` values
to select the latest presentation. Show the pending URL as its task-wide label
when owner and repository metadata have not arrived.

Place each grouped PR on a unique checkout using the associated repository IDs.
If the records point to several checkouts, use a unique match on the PR head
branch. With no unique match, place the PR in the task-wide Pull requests list.
A pending link can fill an empty checkout slot until its provider record arrives.
Preserve the empty Git key for the primary checkout alongside named roots or
submodules and the existing unambiguous single-root fallback. Keep real
worktrees distinct even when they share a provider repository.

Create PR availability continues to use the branch-scoped association and pending
creation for the owning checkout. The badge's placement carries no mutation or
comparison authority. Keep provider history and its original detail targets
available through the existing presentation paths.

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

The shared Changes scroll owner contains the task-wide Pull requests list, the
virtual timeline, and Outside repositories in that order. Measure the timeline
origin from the same scroll owner for virtual row coordinates. Reserve the
height reported by `getTotalSize()` plus bottom padding for the timeline in
normal flow. TanStack has already accounted for `scrollMargin` in that height.
This gives the following section its own space as the PR list and timeline
change size on desktop and phone.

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
