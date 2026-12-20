---
status: active
system: tasks
created: 2026-12-16
updated: 2026-12-17
owners:
  - kandev
---

# Repository Picker Recency and Search Ranking Requirements

## Overview

Task creation and workspace-source attachment let users choose repositories from
local checkouts and eligible remote providers in one picker. Without recency
ordering, search-relevance ranking, and internal-clone hygiene, frequently used
repositories sink below recently registered or unrelated clones, all local
entries push remote entries out of view in `All sources`, and managed clones or
task worktrees duplicate into `Local` and pollute search results.

Tasks owns this contract because the picker defines task-creation and
workspace-source selection order across local and remote candidates. Workspaces
owns stored repository entities, the user service owns portable per-user
recency storage, and integrations and plugins own remote repository listing and
provider timestamps.

## Terminology

- **Unified list:** A single ranked list in `All sources` mode that interleaves
  eligible local and remote repository candidates.
- **Per-user recency:** The authenticated user's bounded ordered list of
  recently used workspace repository IDs for the current workspace.
- **Workspace task recency:** The latest timestamp at which any task in the
  current workspace attached a workspace repository.
- **Provider activity:** An upstream repository activity timestamp returned by
  a remote provider (for example, GitHub push time or GitLab last activity).
- **Managed clone:** A Kandev-managed clone of a provider-backed repository
  stored under Kandev's configured repository clone base path.
- **Kandev task worktree:** A per-task worktree checkout located under a
  configured task worktree root or linked to a Kandev-managed repository clone.

## Requirements

### REQ-TASKS-REPO-PICKER-RANKING-001: Unified cross-source ordering and recency hierarchy

**Intent:** Surface the repositories a user most recently worked in first across
local and remote sources, on both desktop and phone.

**User story:** As a user choosing repositories for a task, I want my most
recently used local and remote repositories to appear first in the picker, so
that I can attach them without scrolling through unrelated repositories.

#### Acceptance criteria

- **AC-TASKS-REPO-PICKER-RANKING-001.1:** When `All sources` is active, the
  repository picker shall rank and render eligible local and remote candidates
  in one unified list rather than placing all local candidates ahead of all
  remote candidates.
- **AC-TASKS-REPO-PICKER-RANKING-001.2:** When the search input is empty, the
  picker shall order eligible candidates by this precedence:
  1. Authenticated user's per-workspace recent-use order (most recently used
     first).
  2. Workspace task recency (`last_used_at` descending) for candidates absent
     from the user's recent-use order.
  3. Provider activity timestamp (descending) for remote candidates not in
     tiers 1 or 2 that supply a provider activity timestamp (including remote
     candidates matching an unused registered workspace repository).
  4. Unused registered workspace repositories without a higher recency signal
     (ordered by `updated_at` / `created_at` descending, before name
     tie-breaking), followed by discovered local repositories and
     timestamp-less remote repositories ordered by case-insensitive display
     name and stable source tie-breaking.
- **AC-TASKS-REPO-PICKER-RANKING-001.3:** When filtered to `Local` or a single
  eligible remote provider, the picker shall apply the same recency and
  tie-breaking rules to the filtered subset without altering selected rows,
  provider eligibility, or source-error presentation.
- **AC-TASKS-REPO-PICKER-RANKING-001.4:** When a workspace repository has both
  a user-owned local checkout (outside Kandev's managed clone storage and task
  worktrees) and a matching eligible remote entry, recency for that workspace
  repository shall apply to both entries while preserving both rows and their
  distinct source labels; no remote-to-local substitution shall occur.
- **AC-TASKS-REPO-PICKER-RANKING-001.5:** New Task, editable New Subtask, and
  Add Workspace Sources pickers on both desktop popovers and phone bottom
  sheets shall produce the same ranking order while preserving keyboard
  navigation (`ArrowUp`/`ArrowDown`), visible source labels, touch target
  geometry (at least 44 CSS pixels on phone), single internal scroll ownership,
  and zero document horizontal overflow.

### REQ-TASKS-REPO-PICKER-RANKING-002: Relevance-ranked search

**Intent:** Ensure search queries return matching repository names ahead of
incidental path or URL matches without noise from Kandev's internal storage.

#### Acceptance criteria

- **AC-TASKS-REPO-PICKER-RANKING-002.1:** When a non-empty search query is
  entered, the picker shall classify matching candidates into relevance tiers in
  strict priority order:
  1. Exact repository short-name or full-name match.
  2. Repository short-name or full-name prefix match.
  3. Word or segment prefix match within the repository short name or full name.
  4. Substring match within the repository short name or full name.
  5. Substring match within the local checkout path, remote URL, or provider
     host.
- **AC-TASKS-REPO-PICKER-RANKING-002.2:** Within each relevance tier, ties
  shall be ordered by the recency hierarchy defined in
  `AC-TASKS-REPO-PICKER-RANKING-001.2`.
- **AC-TASKS-REPO-PICKER-RANKING-002.3:** Because managed clones and Kandev
  task worktrees are excluded from `Local` candidates (`AC-TASKS-REPO-PICKER-RANKING-004.3`),
  searching terms present in Kandev's internal storage paths (such as `kandev`)
  shall not match unrelated managed clones via their storage path, while
  user-owned local paths outside Kandev storage remain searchable in tier 5.
- **AC-TASKS-REPO-PICKER-RANKING-002.4:** Unified and filtered ranked results
  shall retain pasted remote URL submission, `alreadyAdded` indicators,
  remote-origin clone-source inspection and disabled states, and distinct
  loading, empty, and provider-error states.

### REQ-TASKS-REPO-PICKER-RANKING-003: Portable per-user recency and workspace fallback persistence

**Intent:** Keep per-user repository recency portable across reloads and
devices, provide immediate workspace fallback from existing task history, and
prevent recording side effects on cancelled or failed actions.

#### Acceptance criteria

- **AC-TASKS-REPO-PICKER-RANKING-003.1:** When an authenticated user
  successfully creates a task or subtask, or attaches new repository sources to
  an existing task through interactive task APIs, the system shall prepend
  those resolved workspace repository IDs (preserving attachment order and
  removing duplicates) to that user's recent-use history for that workspace.
- **AC-TASKS-REPO-PICKER-RANKING-003.2:** Per-user repository recent-use
  history shall be scoped to `(user_id, workspace_id)`, capped at 25 distinct
  repository IDs per workspace, stored independently of general user settings,
  restored after reload, synchronized in real time to other connected clients
  of the same user, filtered to workspaces currently accessible to that user,
  and never exposed to other users.
- **AC-TASKS-REPO-PICKER-RANKING-003.3:** Workspace repository listings shall
  expose each repository's latest workspace task-usage timestamp
  (`last_used_at`) derived from persisted task-repository associations so
  previously used repositories rank ahead of unused repositories immediately
  without manual backfill.
- **AC-TASKS-REPO-PICKER-RANKING-003.4:** Opening the picker, typing queries,
  selecting or removing draft rows without submitting, cancelling a dialog,
  failing task creation or source attachment, or replaying an unchanged
  idempotent attachment shall not update per-user recency. Reusing the exact
  repository IDs already at the front of the workspace history in the same
  order shall not perform a database write or publish a synchronization event.
- **AC-TASKS-REPO-PICKER-RANKING-003.5:** A failure to read or persist per-user
  recency shall never fail, undo, or block task creation, workspace-source
  attachment, or application boot; deleted, missing, or ineligible remembered
  repository IDs shall be ignored cleanly during ranking.

### REQ-TASKS-REPO-PICKER-RANKING-004: Internal clone and worktree hygiene

**Intent:** Prevent Kandev's internal task worktrees and managed remote clone
caches from polluting local repository discovery or duplicating remote
repositories in the picker.

#### Acceptance criteria

- **AC-TASKS-REPO-PICKER-RANKING-004.1:** Automatic local repository discovery
  shall not scan Kandev's managed clone storage root or configured task
  worktree roots, even when those directories are non-hidden or lie inside a
  configured discovery root, while keeping the managed clone root allowed for
  branch and repository read operations on already-cloned repositories.
- **AC-TASKS-REPO-PICKER-RANKING-004.2:** Automatic local repository discovery
  shall exclude Kandev-owned linked Git worktrees (`.git` files whose `gitdir:`
  target points inside a configured task worktree root or managed clone storage
  root) while continuing to allow a developer's own non-Kandev linked Git
  worktrees.
- **AC-TASKS-REPO-PICKER-RANKING-004.3:** Provider-backed workspace
  repositories whose local path points inside Kandev's managed clone storage
  root, and legacy workspace repositories pointing inside a Kandev task
  worktree root, shall not appear as `Local` choices in the repository picker.
  Real user-owned local checkouts (including checkouts that also carry provider
  metadata) shall remain selectable under `Local`.
- **AC-TASKS-REPO-PICKER-RANKING-004.4:** Excluding a managed clone cache from
  `Local` choices shall not drop its recency: the corresponding remote provider
  entry shall continue to receive the workspace repository's per-user recency
  and `last_used_at` ranking, including legacy workspace rows whose provider
  host was omitted and defaults to the provider's canonical host.

## Compatibility and exclusions

- Existing provider readiness checks, workspace authorization, duplicate
  detection, branch policies, and remote-origin verification remain unchanged.
- Automatic color-rule configuration selectors, workspace repository settings
  tables, Quick Chat, and repository-set member order are excluded from
  recent-use reordering.
- Manual pinning, custom drag-to-reorder, recency-clearing UI, section headers
  splitting recent from non-recent rows, and changes to the plugin repository
  provider SDK wire schema are excluded.
- Programmatic or background task creation (for example, watches, Office
  runtime, or MCP calls outside interactive HTTP/WS user creation) does not
  overwrite a user's interactive per-user recent-use list, though its persisted
  task-repository rows remain visible through workspace task recency.

## Related contracts

- [Mixed repository selection](mixed-repository-selection.md)
- [Attach workspace sources](attach-workspace-sources.md)
- [Agent profile recent use](../../agents/requirements/profile-recent-use.md)
- [System design](../system-design/repository-picker-ranking.md)
- [Implementation plan](../../../plans/repository-picker-ranking/plan.md)
