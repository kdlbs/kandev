---
created: 2026-12-16
status: done
requirements:
  - REQ-TASKS-MIXED-REPOSITORIES-004
  - REQ-TASKS-DELETE-RECOVERY-003
system_design:
  - ../../specs/tasks/system-design/mixed-repository-selection.md
  - ../../specs/tasks/system-design/task-delete-recovery.md
legacy_specs: []
---

# Fix: clear delete confirmation for folder and executor context

## Overview

Deleting a task that runs in a host folder, such as `~/Downloads`, warns that
"the task's git worktree and its branch will be deleted". Nothing says that
the folder survives. The dialog also hides where the task runs, and
"Keep workspace files" is unexplained.

This package:

1. Adds a server-owned scope summary to the delete preflight. Consequences use
   it to show a folder note and to drop false worktree claims (order 01).
2. Names the task in the heading, adds a "Runs on" context panel and a generic
   keep-files explanation, and replaces keep-files with a folder callout when
   only user folders are involved (order 02).

## Confirmed root cause

- `apps/web/components/task/task-cleanup-summary.ts` derives every effect and
  note from the executor type alone.
- A host task with folders and no repository can keep a Worktree executor. One
  folder runs directly in that folder (`resolveWorkspaceInfoPath` in
  `apps/backend/internal/agent/runtime/lifecycle/workspace_source_layout.go`).
  Several folders use a Kandev-owned root of links. Neither creates a worktree,
  yet the dialog shows worktree copy.
- The client store cannot supply source facts reliably. The boot payload
  (`apps/backend/internal/backendapp/boot_state_routes.go`) and the snapshot
  mapper (`apps/web/lib/ssr/mapper.ts`) omit `workspaceFolders`. Lightweight WS
  merges (`apps/web/lib/ws/handlers/task-merge.ts`) keep it only on full
  updates. `/tasks` rows and archived tasks may be absent from board snapshots.
- `models.IsRemoteExecutorType` returns true for `local_docker`, so
  `isRemoteExecutor` cannot classify location.

## Decisions

- **No folder-content metadata.** Cleanup removes only directories with a
  Kandev ownership marker (`system/storage/workspaces/marker.go`), so a
  user-selected folder is never deleted, whether empty or full. A physical
  cleanup test locks this in (order 01).
- **Preflight, not store, owns source facts.** The preflight already resolves
  the exact scope, including cascade descendants, on every dialog open. It
  covers `/tasks`, archived tasks, and repository display names. Fixing three
  store hydration paths would still miss descendants and list-view rows.
- **Archive is excluded.** It has no preflight. Archive copy is unchanged.
- The bulk folder note pluralizes by the number of scoped tasks with folders;
  `scope.folder_task_count` carries that count separately from the distinct
  path total in `scope.folder_count`.

### Authorized correction history (2026-12-16)

- The user's original request in task conversation session
  `22927a59-1dbc-4d80-84ef-3c7f1f73fef4` (12:10 UTC) asked for delete copy
  that makes clear host-folder files survive. The user's follow-up messages
  (13:42 and 13:49 UTC) expanded that request to include the task title,
  executor/location context, and one generic keep-files explanation per
  location, including remote executor plugins. Those messages supersede the
  original wording-only scope and are represented by
  AC-TASKS-MIXED-REPOSITORIES-004.9 and
  AC-TASKS-DELETE-RECOVERY-003.1-.5. The same 13:49 message raised possible
  folder-content metadata; code inspection confirmed ownership markers already
  protect user-selected folders, so no metadata requirement was added.
- After the independent package review, peer-review corrections accepted by
  the primary session and reported to the user in task
  conversation session `33314213-97f7-42a1-88b2-e37dde1a943b` (14:11 UTC)
  refined the preflight and dialog behavior: count only executors with cleanup
  effects, keep the checkbox usable while inspection loads, keep single-root
  context through cascade, and build scope from database data only. These
  corrections refine AC-TASKS-MIXED-REPOSITORIES-004.9,
  AC-TASKS-DELETE-RECOVERY-001.1/.6, and
  AC-TASKS-DELETE-RECOVERY-003.2/.5. They replace the earlier plan's
  store-derived source facts, loading placeholder for the checkbox, and
  target-count-based single-task context. No acceptance criterion is retired.
- The independent implementation review in task conversation session
  `22927a59-1dbc-4d80-84ef-3c7f1f73fef4` (2026-12-17) found that the
  candidate omitted cleanup counts for every repository-less host task. The
  existing design excludes only folder-only host and `inherit_parent` targets,
  so source-free Local and Worktree tasks must retain their cleanup counts.
  This corrects the candidate behavior and prior scenario expectation for
  AC-TASKS-MIXED-REPOSITORIES-004.9 and
  AC-TASKS-DELETE-RECOVERY-003.2; it does not change either criterion.
  The scope matrix and desktop/phone dialog scenarios now cover scratch tasks.
- The same review found no visible separator between the executor and host
  location. A centered dot now separates those values. The phone rerun also
  sampled the 44px help target during the alert dialog's 100ms zoom-in
  animation, when its transformed bounds were 42.3px. The E2E sizing helper
  now waits for the target to settle before checking its 44px minimum. These
  presentation checks cover AC-TASKS-DELETE-RECOVERY-003.2/.5.
- The review's optional suggestion to omit scope after a build error was not
  adopted. Scope reads task and attachment inventory before a confirmation
  ticket is issued; degrading a failed query to an empty summary would hide an
  inventory failure. The system design keeps database inventory errors as
  errors. This leaves the current preflight error behavior unchanged.
- This implementation also makes the approved bulk plural copy precise:
  `folder_task_count` counts scoped tasks with folders, while `folder_count`
  remains the number of distinct paths. This does not change
  AC-TASKS-MIXED-REPOSITORIES-004.9; it supplies the count needed by its bulk
  confirmation behavior.

### PR review remediation (2026-12-17)

- Greptile's open review threads on PR #5969 (comments 4961309065 and
  4961309084) identified that a task may retain cleanup-owned environment
  worktrees after its task-repository attachments are cleared, and that a
  retain preview can replace the cached delete inspection with
  `not_requested`. The scope summary now uses the live per-task worktree
  inventory for cleanup effects and folder-only classification. The hook
  preserves prior delete inspection and consent when the retain preview has no
  physical inspection. These correct the worktree and keep-files behavior
  required by AC-TASKS-MIXED-REPOSITORIES-004.9 and
  AC-TASKS-DELETE-RECOVERY-003.5.
- Claude's partial review on PR #5969 (comment
  [7804145447](https://github.com/kdlbs/kandev/pull/5969#issuecomment-7804145447))
  also found that blank executor IDs on an environment row discarded task
  metadata fallback and that repeated tasks repeated profile/executor reads.
  Non-empty environment IDs now override metadata; blank values preserve it.
  Profile and executor results are cached within one scope aggregation. The
  fallback preserves the existing source-precedence contract, while the cache
  is an internal query reduction with no additional product behavior.
- The follow-up F3 review in task conversation session
  `22927a59-1dbc-4d80-84ef-3c7f1f73fef4` (2026-12-17) found that a non-empty
  worktree ID on an already deleted environment row is not cleanup work, and
  that cleanup inventory includes every environment for a task. Preflight now
  uses the same live inventory as cleanup: non-empty IDs with null `deleted_at`
  and status other than `deleted`, including live rows in retired environments.
  It reuses that inventory for dirty-worktree inspection. This supersedes the
  previous persisted-ID wording and clarifies the live-worktree condition in
  AC-TASKS-MIXED-REPOSITORIES-004.9 and AC-TASKS-DELETE-RECOVERY-003.5.
- The optional scope-read degradation suggestion was not adopted. Required
  database inventory remains fail-closed as documented in the system design.
- The PR release-highlight guidance was evaluated for PR #5969. Because task
  deletion is destructive and the updated confirmation clarifies which local
  folders survive and which resources are removed, the branch includes
  `.changelog/pr-5969.json`. This release note documents the approved behavior
  and does not change any acceptance criterion or runtime behavior.

## Requirements

- [REQ-TASKS-MIXED-REPOSITORIES-004](../../specs/tasks/requirements/mixed-repository-selection.md):
  AC-TASKS-MIXED-REPOSITORIES-004.9.
- [REQ-TASKS-DELETE-RECOVERY-003](../../specs/tasks/requirements/task-delete-recovery.md):
  AC-TASKS-DELETE-RECOVERY-003.1-.5. AC-TASKS-DELETE-RECOVERY-001.6 now defers to 003.5.
- Designs: [task-delete-recovery: execution context](../../specs/tasks/system-design/task-delete-recovery.md#execution-context-and-keep-files-explanation)
  and [mixed-repository-selection](../../specs/tasks/system-design/mixed-repository-selection.md#persistence-and-first-launch).

## Scope

### In scope

- Preflight `scope` summary: backend service, HTTP DTO, web API types, and the
  preflight hook (order 01).
- Source-aware delete consequences, single and bulk (order 01).
- Physical regression: selected folders survive normal and retain deletion,
  with one folder and with several, on Local and Worktree (order 01).
- Heading, context panel, keep-files explanation, folder-only callout, Escape
  and focus behavior, desktop and phone (order 02).

### Out of scope

- Archive dialogs, Quick Chat delete, per-provider copy, and new persisted fields.
- Store hydration fixes for `workspaceFolders`. They are not needed here; record a follow-up if other surfaces need them.

## Technical approach

Order 01 adds `scope` to `TaskDeletePreflightResult`
(`apps/backend/internal/task/service/task_delete_preflight.go`). It is built
from the same resolved targets used for worktree inspection. The shape and
the location rules are in the system design. The web API type
(`apps/web/lib/api/domains/kanban-api.ts`) and
`apps/web/hooks/use-task-delete-preflight.ts` expose it, cached per scope key
across keep-files toggles. `task-cleanup-summary.ts` accepts the summary:
- The folder note is keyed on folders being present.
- Worktree and local effects are dropped only for folder-only host tasks.
- Effects are counted from `scope.cleanup_executor_counts`, so bulk counts
  exclude folder-only and inherit_parent tasks.

For cleanup disclosure, the server uses the same live per-task worktree
inventory as cleanup, across every task environment. Rows with an empty
`worktree_id`, a non-null `deleted_at`, or status `deleted` do not count. A live
row remains repository-backed after its task repository attachment has been
cleared, including when the row belongs to a retired environment. The
single-task repository display still uses current task repository attachments.

Without a summary it keeps today's output.

Order 02 adds the following, wired into `TaskDeleteConfirmDialog`:
- `TaskDeleteContextPanel`, `KeepFilesInfo`, and `FolderOnlyDeleteNotice` (built on `@kandev/ui/alert`).
- `hideKeepFiles` and `effectiveKeepFiles`, as defined in the design.

The per-scope cache keeps delete-mode inspection and discard-consent data when
a retain preview returns `workspace_inspection: "not_requested"`.

Keep-files explanations (en), one per location:

| Location | Executor types | Explanation |
|---|---|---|
| host | local, local_pc, worktree | "Keeps the task's workspace folder and branches on this machine. Kandev will not remove them later." |
| host_container | local_docker | "Keeps the task's container and its files on this machine. They use disk space until you remove them." |
| remote | every other type, including plugin_remote | "Keeps the task's workspace on {{executor}}. The agent still stops. Kept resources can use space or incur provider charges until you remove them." |
| bulk (any mix) | n/a | "Keeps each task's workspace where it runs. Agents still stop. Kept resources can use space or incur provider charges until you remove them." |

Folder notes (en):

- Consequence note: "Folders used by this task are not deleted. Their files
  stay where they are." The bulk version is plural-aware.
- Folder-only callout title: "Your folder is not deleted" or "Your folders are not deleted".
- Callout body: "This folder and its files stay where they are. Only the task
  and its conversation are removed." There is a plural variant, plus "+{{count}} more".

## ASCII UI preview

UI-01: Single folder-only task (Local), after order 02.

```text
+------------------------------------------------------+
| Delete "hello"                                       |
| This action cannot be undone.                        |
| +--------------------------------------------------+ |
| | Runs on     [laptop] Local · this machine        | |
| | Files       [folder] ~/Downloads        (folder) | |
| +--------------------------------------------------+ |
|  * Any running agent sessions will be stopped.       |
| +--------------------------------------------------+ |
| | (i) Your folder is not deleted                   | |
| |     ~/Downloads                                  | |
| |     This folder and its files stay where they    | |
| |     are. Only the task and its conversation are  | |
| |     removed.                                     | |
| +--------------------------------------------------+ |
|                                  [Cancel] [Delete]   |
+------------------------------------------------------+
```

There is no keep-files checkbox. While the preflight loads, only the panel shows
a placeholder. The keep-files checkbox stays usable without its (i) button. If
the scope then resolves as folder-only, the notice replaces the checkbox.

UI-02: Remote repository task (Kubernetes), keep-files info open.

```text
| Delete "Migrate ingest worker to queue v2"           |
| This action cannot be undone.                        |
| | Runs on     [cloud] Kubernetes · prod-cluster [remote] |
| | Repository  [repo]  kdlbs/ingest feature/queue-v2    |
|  * The Kubernetes Pod will be removed. ...           |
|  * Any running agent sessions will be stopped.       |
| Your local repo is not touched.                      |
| [ ] Keep workspace files (i)                         |
|     [Keeps the task's workspace on prod-cluster...]  |
```

UI-03: Repository + folder task (Worktree), after order 01. The worktree
effects stay and the grey folder note follows them. Keep-files remains.

UI-04: Phone. The panel stacks each label over its value, and the heading
truncates on one line. The (i) button has a 44px target and expands inline,
with Escape closing only the disclosure. Callout paths wrap. Buttons stack
full width.

Rendered mockups: `.preview/folder-delete/v4-*.png` (folder-only) and
`v3-*.png` (remote and plugin info). They are local only, not committed. The
structure is required; spacing, icons, and badge color are illustrative.

## Work orders

- [x] [Task 01: Preflight scope summary and source-aware consequences](task-01-source-aware-cleanup-copy.md)
- [x] [Task 02: Delete dialog context, keep-files explanation, folder-only notice](task-02-delete-dialog-context.md)

Order 02 depends on 01.

## Verification strategy

- Backend: the scope summary matrix (locations including `local_docker` and
  `plugin_remote`, folder-only, mixed, cascade descendants, inherit_parent,
  live and soft-deleted environment worktrees across current and retired
  environments, deduplication, and the cap), plus physical folder survival.
- Web: summary-driven consequences, the `hideKeepFiles`/`effectiveKeepFiles`
  matrix, and dialog interaction.
- E2E desktop and phone: a repository + folder task shows the folder note
  (order 01). A folder-only task shows the callout, no checkbox, and its files
  survive. A repository task's info control opens by hover, focus, and tap (order 02).

## Risks

- The preflight response grows. The summary is bounded (10 folders, one task detail, one count map).
- Scope must stay database-only. A filesystem probe would let an unmounted folder stall preflight.
- Existing preflight consumers, including Quick Chat, must ignore the new field. Add a compatibility test.
- Existing tests assert the old heading and description. Update them.
