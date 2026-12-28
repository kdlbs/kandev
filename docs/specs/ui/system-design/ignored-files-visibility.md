---
status: current
system: ui
requirements:
  - REQ-UI-IGNORED-FILES-VISIBILITY-001
  - REQ-UI-IGNORED-FILES-VISIBILITY-002
  - REQ-UI-IGNORED-FILES-VISIBILITY-003
  - REQ-UI-IGNORED-FILES-VISIBILITY-004
---

# Ignored Files Visibility System Design

## Purpose and boundaries

UI owns the two display choices and how both panels present ignored entries.
agentctl supplies two read-only views: ignore flags on tree nodes for Files, and
a repository-wide listing for Changes. Git status, its polling, and the
`ChangedFile` model do not change, so counts, staging, and review cannot pick
up ignored paths by accident.

## Requirement mapping

| Requirement | Design section |
| --- | --- |
| `REQ-UI-IGNORED-FILES-VISIBILITY-001` | [Preferences](#preferences), [Panel settings menu](#panel-settings-menu) |
| `REQ-UI-IGNORED-FILES-VISIBILITY-002` | [Changes](#changes) |
| `REQ-UI-IGNORED-FILES-VISIBILITY-003` | [Tree contents](#tree-contents), [Files](#files), [Search](#search) |
| `REQ-UI-IGNORED-FILES-VISIBILITY-004` | [Listing](#listing), [Tree contents](#tree-contents), [Client state and refresh](#client-state-and-refresh) |

## Preferences

`UserSettings` gains `changes_panel_show_ignored` (default false) and
`files_panel_show_ignored` (default true). They follow the existing
`review_auto_mark_on_scroll` boolean path through the user model, DTO, service,
controller, SQLite settings payload, boot-state mapper, settings catalog, and
web user-settings mapper. The stored payload is JSON, so there is no schema
migration. The store reads both as `*bool` so an absent value takes the default.

The menu updates the store optimistically and saves only its own field through
`user.settings.update`, with the existing HTTP fallback. Its checkbox stays
disabled until both transports settle, so saves for one field cannot overlap. If
both fail, the menu restores that field to the value confirmed before the save.
It applies the change to the latest store state, never to a captured settings
object, so it cannot undo the other panel's choice. The backend's existing
compare-and-swap update preserves concurrent saves of different fields.

## Listing

New action `workspace.ignored.list` maps to agentctl
`GET /api/v1/workspace/ignored`, following `workspace.root_files.list`. It uses
the same read-only session resolution and recovery-artifact exclusions.

```text
{ entries: [{ repository_name, path, tree_path, is_dir }],
  truncated_repositories: [string],
  failed_repositories: [string] }
```

`path` is repository-relative and `tree_path` is task-root-relative, so the
client never derives a checkout directory from a repository name.

For each Git tracker the manager runs:

```text
git --no-optional-locks status --porcelain=v1 -z
    --ignored=matching --untracked-files=normal
```

It keeps `!!` records and strips the trailing slash that marks a folder.
`matching` collapses each ignored folder, so `node_modules` is one record. This
was chosen over `ls-files --others --ignored --directory`, which returns both a
parent and its nested ignored child. NUL termination keeps literal paths.
`--no-optional-locks` avoids an index refresh write. The command uses the
`GitInteractive` admission class and the existing timeout. Ownership markers and
recovery exclusions are removed before the 2,000-entry limit is applied. The
limit applies to this Changes response only. Search uses the untruncated records.

One failed repository is named in `failed_repositories` and does not discard the
others. A workspace with no Git repository returns an empty listing.

## Tree contents

`workspace.tree.get` gains optional `include_ignored`. When true, agentctl:

- skips only `.git` by name, rather than also `node_modules`, `.next`, `dist`,
  and `build`;
- sets `is_ignored` on each returned node that Git ignores;
- returns `ignore_status_failed` repository names when classification fails.

Omitted, the response keeps its current behavior for other callers.

Classification sends the returned paths to one `git check-ignore --stdin -z` per
owning repository, using the nearest repository scope for each path. Without
`--no-index`, Git consults the index: it reports neither a tracked file nor a
folder that contains one, but does report an untracked ignored file beside it.
Exit status 1 means no matches and is not a failure. It uses the same admission
class and timeout as the listing.

Files reads with depth 1, so each folder read adds one Git process per repository
and classifies every returned child. It therefore has no entry limit and does not
depend on the capped Changes listing.

## Client state and refresh

The workspace monitor cannot see ignored writes: its fingerprint covers the
index, dirty tracked files, and non-ignored untracked files. Both panels
therefore also refresh when the connection recovers and when
`turns.activeBySession[sessionId]` changes from a turn to none. Polling was
rejected because it would repeat a full status walk in every open panel.

**Files** adds no second store. The two extra signals call the existing
`refreshChanges` with `operation: "refresh"`, which rereads the root and every
expanded folder and merges them. This covers additions and removals anywhere
visible and keeps expansion and scroll. `FolderRefreshes` tickets already let a
newer read supersede an older one. A signal during the initial load or expansion
restore, when no tree exists to merge into, is remembered and runs one refresh
after that load. If classification fails, nodes keep their previous flag by path;
new paths have no flag and stay visible.

**Changes** stores the latest listing in
`workspaceIgnoredFiles.byEnvironmentId`. `useWorkspaceIgnoredFiles(sessionId,
enabled)` follows `useWorkspaceRootFiles`, with cleanup by environment. It also
fetches on enablement and on `session.workspace.file.changes` (300 ms debounce).
Mounted consumers share a read, but every refresh signal starts a new generation
even while a read is in flight, and only the newest generation is stored. Each
stored listing also reloads expanded ignored folders and drops expansion for
removed ones. A repository in `failed_repositories` keeps its previous entries.

The settings menu's retry runs the same refresh for its panel.

## Panel settings menu

A shared `PanelSettingsMenu` renders the settings icon button, a **View** label,
the checkbox item, an optional retry item, and optional extra items. It builds on
the existing dropdown primitives, which already become a bottom sheet on phones.

- Files passes **Open workspace folder** with its existing focus-return
  behavior. `WorkspaceActionsMenu` is removed.
- Changes passes Diff and Walkthrough below the 350 px overflow width, replacing
  `ChangesPanelHeaderOverflowActions`. The button is available even when the
  repository is clean.

## Changes

`ChangesWorkingTree` receives ignored entries separately from `unstagedFiles`.
`ChangesTimelineSectionInput` gains `ignored`, and the timeline model gains
distinct `ignored-directory` and `ignored-file` row kinds. Selection, counts,
and Git actions are typed to existing file rows and cannot receive them.

In the tree layout the model merges ignored nodes into the unstaged directory
tree, then applies the existing sort and single-child folder compaction.
Compaction stops at an ignored folder so its disclosure stays separate. In the
flat layout ignored rows follow unstaged files.

Ignored folders record expanded keys, the reverse of the existing collapsed set,
so new folders start closed. Expansion loads children through
`workspace.tree.get`; every descendant of an ignored folder is ignored.

The phone shortcut that places a section's only file in its header is disabled
when that section has ignored entries, because it would drop their rows. The
panel-level empty state also considers ignored entries.

## Files

The panel always requests `include_ignored`, so switching is immediate and needs
no tree reload. All reads pass it: initial load, restore, expansion, and refresh.
When off, the child accessor passed to `useTree` omits nodes with `is_ignored`.
Rendered rows and range selection share that accessor and agree. When on, the row
receives the muted class.

A node inserted optimistically by create or rename has no flag until its folder
is reread. A tracked folder named `build` or `dist`, hidden today by name, becomes
visible in both states. An unignored folder whose contents are all ignored can
appear empty when off.

## Search

`workspace.files.search` gains optional `include_ignored`. When true, agentctl
adds ignored files to the candidates before the existing scoring and limit. It
starts from the untruncated ignored records, walks ignored folders without
following symbolic links, and skips dependency and build folders and `.git`. It
stops after 10,000 ignored files or two seconds and then sets `ignored_truncated`,
which the panel shows as a notice. These bounds are separate from the Changes
limit. It reaches the walk only for a nonempty query. The panel repeats an active
query when the choice changes. Other search callers omit the flag.

## Security

Listing, tree reads, and search stay inside existing workspace containment and
session authorization. Ignored files can hold secrets; the listing returns paths
only. Files already exposes the same paths, so this adds no new access. Paths
are not written to logs.

## Verification

Go fixtures cover mixed folders, tracked files under an ignore rule, literal
names, nested repositories, exclusions, partial failure, an unchanged index, and
2,001 individually ignored siblings beside a tracked file. Web unit tests cover
save failure, merge order, counts, flags, both panels' first-load failure and
retry, and delayed reads. Desktop and `mobile-chrome` Playwright journeys use a
real ignored image written during a turn.

## Related contracts

- [Workspace root files](../../tasks/system-design/workspace-root-files.md)
- [File tree natural order](file-tree-natural-order.md)
