# ADR-2026-12-26-files-first-view-extraction: Extract the task Files browser first

**Status:** accepted
**Date:** 2026-12-26
**Area:** frontend

> **Note, 2026-12-28:** The decision stands, but Files provider implementation
> is paused.

## Context

[R06](https://github.com/kdlbs/kandev/issues/6224) selects the first complete
view for the [workbench migration](https://github.com/kdlbs/kandev/issues/6215).
The decision fixes the scope for design. The contracts below are proposals.
Confirm them on the epic before extraction. No SDK or runtime changes ship here.

Evidence comes from the [R02 candidate](https://github.com/kdlbs/kandev/tree/57bbf4ebf8904d033e5708d09fbbae1185ac2780)
including [Changes](https://github.com/kdlbs/kandev/pull/6217) and the
[lifecycle audit](2026-12-25-plugin-replacement-boundaries.md). The coordinator
allowed design against this open stack. Merge, release and prerequisite
acceptance remain separate gates. Changes demonstrated local switching during
a turn with host-rendered rows. R02 exercised the responsive menu in a
separately built example. Neither proves replacement of a mounted browser.

## Decision

Extract **Files**, from toolbar and search through the virtualized tree,
inline edits, row menus, input handling and transfer status. The provider
renders the whole browser. Preserve the existing Files panel, title, route,
layout keys, visibility and responsive navigation. Keep viewer tabs, diffs,
editor buffers, Chat, source management, agent and executor lifetimes in core.

### Why this boundary works

- Desktop [FilesPanel](../../apps/web/components/task/files-panel.tsx) and
  phone/tablet [TaskFilesPanel](../../apps/web/components/task/task-files-panel.tsx)
  already mount [FileBrowser](../../apps/web/components/task/file-browser.tsx).
  Both guard archived tasks and wrap project roots. Keep those guards,
  no-session states, source availability and dialogs outside provider code.
  Swap at the shared browser boundary in both paths.
- The [public SDK](../../apps/packages/plugin-sdk/src/index.ts) adds task
  panels, selects file viewers for opened content and groups working changes
  via `registerTaskPanel`, `registerFileViewer` and `registerChangesView`
  (proposed in [PR 6217](https://github.com/kdlbs/kandev/pull/6217)).
  None supplies a live directory tree. Reuse host React and UI Kit actions,
  including compatible `host.ui.ActionMenu`, without exposing private UI imports.
- Today [tree reads](../../apps/web/components/task/file-browser-tree-reader.ts)
  and [search](../../apps/web/components/task/file-browser-search.ts) use
  private workspace WebSocket requests. [Opening and scroll persistence](../../apps/web/components/task/file-browser-actions.ts),
  [moves](../../apps/web/components/task/file-browser-move.ts),
  [file operations](../../apps/web/hooks/use-file-operations.ts) and the
  context-files store tie rows to navigation, disk and Chat. Adapt these
  behind one host controller per mounted scope. Keep transport, cache,
  rename continuity, clipboard, pickers and confirmation authority there.

### Minimum proposed public contract for R05 and R07

Use the existing SDK and registration lifecycle. Names illustrate the required
operations. Version the following together and check compatibility before mount.

1. **View.** Optional `registerFilesView({id, label, version: 1, Component})`
   contributes to one host-defined task Files target. Key by plugin and local
   ID, reject duplicates in a generation and dispose on retirement. Supply
   the component a bound controller, current viewport/input mode, localized
   action labels and stable focus targets. It owns presentation and transient
   hover. The host owns the picker, error boundary and durable interaction state.
2. **Read.** `snapshot()` returns an immutable authorized projection with
   scope epoch, revision, ordered roots, current folder, loaded rows, active
   file, expansion, selection and range anchor, focus, scroll anchor, search,
   edit draft, transfer progress and loading, empty, retry or error states.
   Rows carry opaque stable IDs within scope, parent/root IDs, display names
   and relative labels, kind, child availability, status decorations and
   allowed actions with disabled reasons. Use bounded `children(parentId, cursor)`
   and `search(text, cursor)` pages with revision, next cursor and cancellation.
   Bind cursors to scope, query and revision. Keep unloaded children lazy.
   No file bytes, absolute host paths, credentials or store handles are needed.
3. **Observe.** `subscribe(listener)` returns a disposer. Subscribe before
   reading, buffer changes and apply only contiguous revisions after the
   snapshot. Share the host connection. Coalesce invalidations, discard
   duplicates and obsolete search responses, invalidate pages and read a
   fresh authorized snapshot on gaps, overflow or reconnect. Rebind on root,
   task, session, workspace or identity change and clear inaccessible rows
   immediately. A recreated path must never inherit a stale mutation target.
4. **Interact.** Typed intents update focus, scroll, selection by displayed
   range or toggle, expansion, collapse all, search, draft and reveal.
   Open by ID through the host viewer or configured editor. Request copy
   path, add to Chat, download, folder picker or add sources through existing
   host actions. The host resolves the actual path and restores focus after
   menus, sheets and dialogs. Preserve keyboard shortcuts and editable input
   exclusions, pointer drag, touch menus and accessible names.
5. **Mutate.** Limit writes to create(parent, relative name), rename(id, name),
   move(ids, destination), delete(ids) and upload(destination, files or folder
   picker). Carry request ID and expected revision. Core checks live actor,
   workspace, task, session, executor root, generation, approved capability
   and policy on reads, subscriptions and each action. Recheck at commit,
   validate containment including symlinks, nested create paths and recursive
   moves, and retain host-owned destructive and collision prompts. Row flags
   are hints. Never accept arbitrary filesystem calls or a caller-selected
   session as authority.
6. **Outcomes.** Return committed revision and affected IDs, conflict, denied,
   cancelled or typed failure with per-item results for partial work. Cancel
   pending reads and unsubmitted edits on retirement while retaining draft
   text in the same scope. Accepted writes complete under core ownership.
   On timeout query host operation status by scoped request ID and reconcile
   the tree before retry. Deduplicate repeats and surface unknown outcomes
   for inspection without automatic replay. Apply committed changes to the
   original scope even if its provider disappeared. Fence late callbacks
   from the new view. Revision checks and outcome lookup need proof before
   enabling writes through this API.

### Selection and recovery

Default to native offline. Installation, enablement and explicit choice are
separate. List compatible approved providers deterministically by stable key
with provider attribution. Remember one personal choice per account and
workspace for Files. Preview must leave that choice untouched. On older
hosts feature-detect the registration and skip it. Keep unrelated contributions
working. Stage compatible updates before retiring the working generation.

On failed import or initialization retain the last healthy authorized view.
On render failure, removal, disablement, revocation or incompatible state,
show native immediately with a host-owned explanation and Restore default
that clears the choice. Never silently pick another plugin. Allow explicit
retry or rollback to a verified compatible artifact with current grants.
Keep provider preferences separately versioned and ignore incompatible data
without overwriting it. Dispose subscriptions, timers and listeners on swap.
Restore focus, selection, scroll and pending input from the host controller
within scope. Keep open dirty files, current diff, saved layout and running
turn intact. Trusted same-origin code can hang the browser. Require a tested
startup path that skips contributed code before depending on plugin recovery.

## Consequences

[R07](https://github.com/kdlbs/kandev/issues/6226) follows contract approval
and R05 compatibility checks. First exercise the controller with native UI,
then enable opt-in replacement. Build two separate repositories from clean
checkouts, each with manifest, lockfile, source, tests and packaging instructions.

- The forkable official Files provider reproduces native appearance and order.
- A blank-project alternative adds repository color cues and a compact desktop
  presentation while preserving labels, ordering, touch sizes and every action.

For each, install the same pinned public `@kdlbs/plugin-sdk`, use host-provided
React and public UI, typecheck, test against fixture snapshots, build and
package independently without a host checkout, private aliases or privileged
registration. Check imports and run both archives in the same installed host.
Record versions, digests and commands. Exercise an edited fork, failed rebuild,
upgrade and restore without losing source edits. A packed SDK proves local
compatibility only. Verify the released floor separately. Remove obsolete
presentation dependencies as ownership moves. Retire duplicated native UI
only after offline official startup, safe recovery and parity are proven.

### Regression map

Paths below are relative to [the E2E suite](../../apps/web/e2e/tests).
These are existing assertions inspected for selection. Run unchanged before
and after extraction with native, official and custom views where applicable.

| Journey | Existing evidence |
| --- | --- |
| Lazy expansion, cached reopen, collapsed search and Escape | `task/file-tree-lazy-load.spec.ts`, `task/file-tree-search.spec.ts` |
| Natural order, range selection, editable focus and bulk delete | `task/file-tree-natural-order.spec.ts`, `file-tree-multi-select.spec.ts`, `task/file-tree-create.spec.ts` |
| Move descendants, reject self-drop and save a dirty renamed file | `task/file-tree-drag-drop.spec.ts`, `task/file-editor-rename-continuity.spec.ts` |
| Upload collision, cancel and download | `task/workspace-file-transfer.spec.ts`, `task/file-tree-download.spec.ts` |
| Bounded rows, hidden panel restoration and phone touch actions | `task/large-file-tree-virtualization.spec.ts`, `task/mobile-large-file-tree-virtualization.spec.ts` |
| Touch delete sheet, Chat context and multi-root path copy | `task/mobile-file-confirmations.spec.ts`, `task/mobile-file-tree-chat-context.spec.ts`, `task/mobile-file-tree-path-copy.spec.ts` |
| Reconnect and repository labels | `session/mobile-multi-repo-session-resume-recovery.spec.ts` |

Add replacement-specific coverage on desktop, tablet and phone for saved
layouts, archived and absent sessions, remote roots, denied or stale actions,
reconnect gaps and switching during a turn with pending writes. Inject failed
mount, crash, disable, uninstall, incompatible downgrade and repeated reloads.
Check focus, dirty buffers, no duplicated effects, resource cleanup and
isolation across workspaces. Compare mounted rows, read counts and interaction
latency on identical large trees before setting budgets.

## Alternatives Considered

**Kanban** would exercise richer composition sooner. The SDK exposes
`registerTaskFilter`, `registerTaskListFacet`, `registerTaskMenuAction` and
task status reads. [KanbanBoard](../../apps/web/components/kanban-board.tsx)
also consumes private workflow snapshots, route and settings selection,
PR/MR state, bulk selection, responsive swimlanes and domain actions.
A board provider needs coherent cross-workflow ordering, navigation,
creation, transition policy and reconciliation of optimistic moves.

Under `kanban/`, `workflow-filter.spec.ts` preserves All Workflows through
navigation, `kanban-reorder.spec.ts` checks keyboard and pointer persistence,
and `mobile-kanban-reorder.spec.ts` checks the phone breakpoint.
`cross-step-rollback.spec.ts` protects newer authoritative moves from late
failures. `mobile-task-multi-select-bulk-move-refused.spec.ts` keeps refused
tasks in their source step. Defer Kanban until those domain contracts can
be tested independently. Files still requires careful write authorization,
but proves full replacement without moving workflow authority.

**Another grouping callback** would leave the host rendering the browser
and exclude independent interaction, focus and recovery from the experiment.
