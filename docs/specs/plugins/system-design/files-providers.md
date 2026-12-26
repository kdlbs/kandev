---
status: draft
system: plugins
requirements:
  - REQ-PLUGINS-FILES-001
  - REQ-PLUGINS-FILES-002
  - REQ-PLUGINS-FILES-003
  - REQ-PLUGINS-FILES-004
---

# Task Files provider design

## Purpose and mapping

Apply the [Files decision](../../../decisions/2026-12-26-files-first-view-extraction.md)
and [replacement audit](../../../decisions/2026-12-25-plugin-replacement-boundaries.md).
The following v1 additions are proposed. Existing private tree calls lack
the public revision and settlement guarantees required here.

| Requirement | Boundary |
| --- | --- |
| REQ-PLUGINS-FILES-001 | Projection |
| REQ-PLUGINS-FILES-002 | Commands |
| REQ-PLUGINS-FILES-003 | Mount and recovery |
| REQ-PLUGINS-FILES-004 | Packaging and presentation |

## Projection

Keep one controller above the replaceable subtree in FileBrowser. Drive native
from it first. Adapt file-browser-data.ts, readOwnedTree and useFileBrowserSearch
under the [existing freshness rules](../../ui/system-design/file-browser-reply-freshness.md).
Share workspace WS and cache ownership. Each provider gets a disposable facade
bound to its generation and an opaque epoch. Derive a fresh epoch on any
actor, workspace, task, session, executor, root set or access change, including
A to B to A. Clear inaccessible cache, focus, pending drafts and cursors before
publishing the next scope. No plugin receives a client, path handle or store.

- snapshot() returns a frozen value stable until change. Include epoch, monotonic
  projection revision, authorized ordered roots, current folder, loaded rows,
  active file, expanded and selected IDs, range anchor, focus, scroll row and
  offset, search text/results, edit draft, transfer state and loading, empty,
  retry or error status. Each row has opaque ID, parent/root IDs, display name,
  relative label, kind, child state, decorations and allowed actions with reasons.
  Keep ID across confirmed rename. Invalidate uncertain identities on refresh.
  Recreated paths get new IDs. Exclude absolute paths, bytes and credentials.
- children(parentId,cursor?,signal?) reads one level lazily. search(text,cursor?,signal?)
  retains 300 ms debounce and 50-result limit. Return epoch, resultRevision,
  rows and next cursor or end. Slice naturally ordered children into pages of
  at most 100. Expose the corresponding resultRevision on each loaded
  collection in the snapshot. Bind opaque cursors to generation, epoch,
  collection (parent ID or search query and intent), resultRevision and offset.
- The host tracks resultRevision independently for each ordered result.
  Advance it on membership, item identity, name or sort-key changes, including
  insertion, deletion, recreation, rename and moves affecting either parent.
  Invalidate affected searches when matches or their order change. Changing
  or closing search retires that intent even if the same text returns.
  Unrelated folders and search edits leave other collections valid.
  Publishing loaded rows, loading transitions, scrolling, focus, selection,
  draft edits and transfer progress may advance the projection revision
  without changing resultRevision. Never compare a cursor to the projection
  revision. Mutation admission below retains its own revision checks.
- Validate continuation at request and publication. On stale continuation
  return conflict without rows. Discard late replies from superseded requests
  without disturbing newer results. For a conflict on the current request,
  drop that collection's pages and cursor, reauthorize and restart at offset
  zero for the still-active parent or query. Replace the old pages atomically.
  Coalesce concurrent restarts. On repeated conflict show Retry instead of
  looping. Never restart closed, retired or denied requests.
  Cancelled consumers detach independently from the host-owned shared read.
  Only retire transport on owner invalidation or last waiter departure where
  supported. Fence every completion including errors and loading settlement
  against current binding, epoch, generation and latest request intent.
- subscribe(listener) returns an idempotent disposer. Subscribe before snapshot,
  buffer notifications through acquisition, discard old revisions and apply
  contiguous invalidations only. Coalesce before assigning revisions. On queue
  overflow, gap or disconnect retire all result revisions and cursors,
  suspend effects,
  reauthorize, refresh visible folders and current search and replace snapshot
  before resuming. No second socket or durable event stream. Projection
  revisions describe published state, never filesystem transaction authority.

## Commands

Dispatch a closed union. Local intents set focus, scroll, visible range or
toggle selection, expansion, collapse all, search, draft and reveal. Resolve
IDs in current display order. Bind open, configured editor, copy path, add to
Chat, download, folder picker and add sources to existing host actions.
Enforce current scope and rights even on stale menu invocation. Keep native
user gestures, clipboard, picker handles, confirmations and focus return in
host code. A provider requests upload by destination and picker kind only.

Introduce a Files-specific admission path beside WorkspaceFileHandlers.
Bind the authenticated connection to the server-resolved actor, session,
execution root, installation revision, approved manifest and live mount lease.
Issue opaque resource references from authorized metadata. Invalidate leases
on retirement, disconnect and revocation. Extend existing approval checks with
explicit Files read and write grants and action-specific existing rights.
Check the intersection of actor rights, plugin grants and workspace/runtime
policy before reads, subscription delivery, actions and status. Recheck
immediately before each filesystem effect including after prompts. Never
trust a claimed generation, caller IDs or row flags. Browser JS remains
trusted and same-origin. These checks protect mediated calls only.

Mutations carry host request ID, epoch, expected projection revision and
create(parent,relativeName,kind), rename(id,name), move(ids,destination),
delete(ids) or upload(destination). Host binds revision to an authoritative
root version and object preconditions captured on read. Reject stale projection
before dispatch. At the executor serialize conflicting changes within the
root, verify current source and parent identities and destination occupancy,
resolve beneath the authorized root without following escaping links and
reject traversal, recursive moves and swapped targets. Validate each nested
create component. Use guarded executor operations through commit. If a remote
adapter cannot enforce these conditions, deny the operation and retain native
access under existing rules. Block parity signoff for required unsupported roots.

Reserve a scoped request record before dispatch under actor, workspace,
session, root, installation and unique request ID. Bind normalized payload.
Repeated identical requests join or read the recorded outcome. Conflicting
reuse fails. Use a bounded host session ledger, reject admission at capacity
and invalidate issuance on restart or expiry so missing records cannot
re-execute. Return pending, committed with affected IDs and revision,
denied, conflict, cancelled, typed failure or unknown, per item for batches.
On timeout use status(requestId) with current authorization, refresh tree
and show unresolved effects for inspection. Never replay unknown work.
Retirement cancels prompts and unsubmitted edits but preserves same-scope text.
Core finishes admitted work subject to live permission and target checks.
Only the original scoped cache and editor rename adapter consume settlement.
A retired facade cannot observe it. Log request ID, reason, revision and
counts without filenames, queries, contents or tokens.

## Mount and recovery

FilesPanel and TaskFilesPanel retain archive, session, sources and dialog
guards, routes, visibility and layout keys. Inside their shared FileBrowser
keep picker, controller and error boundary outside the keyed renderer.
Use optional PluginRegistry.registerFilesView({id,label,version:1,Component})
in the existing forPlugin staging transaction. Validate local ID, label,
component and version. Reject duplicate owner/local IDs before commit.
Publish only committed generations, with native first then stable owner/local
order. Attribute identical labels. Do not mount unknown or ambiguous entries.

Mirror Changes choice scoping in browser storage with a separate versioned
Files key per account and workspace. Store only owner and local ID. Ignore
unsupported schemas without rewriting. Hide picker with no alternatives or
preference. Preview an already approved enabled provider temporarily.
Cancel returns to prior view. Explicit selection persists. Restore default
removes this key only. Keep other tabs independently authorized.

Failed import or init retains an eligible predecessor in the current tab.
On success dispose old subscriptions, abort reads, release listeners, timers
and handles, then mount with a fresh facade. On render error, incompatible
update without authorized predecessor, disable, uninstall or lost permission,
show native with reason, Retry and Restore default outside the boundary.
Keep choice until cleared. Retry checks eligibility again. Rollback uses
explicit reinstall of a verified compatible artifact with renewed approvals.
Provide a host bootstrap recovery URL option that skips contributed UI imports
before loader startup for this page and exposes native reset. This allows
reopening after a hang, without claiming synchronous code can be interrupted.
No backend activation or agent restart on view changes.

## Packaging and presentation

Two external repositories consume the same pinned public @kdlbs/plugin-sdk,
host React, localized labels, input mode, focus targets and public UI Kit
including ActionMenu. Feature-detect registration and required controls,
skip Files on older hosts and honor manifest minimums. Follow
[SDK distribution](sdk-distribution.md). Keep SDK types dependency-free.
Each provider owns virtualized rows, toolbar, search, inline editing, menus,
keyboard handling outside editable inputs, drag and touch, transfer display
and transient hover. Restore requested focus after virtualization mounts.
Use the same accessible names and stable interaction selectors. Official
matches native. Custom changes desktop density and adds repository cues
alongside text. Keep touch geometry and mobile sheets. No bundled React,
private aliases, backend facet or privileged official registration.

Retain native presentation offline. Remove displaced private bridges and
unreferenced dependencies after parity, keeping shared host behavior once.
Retiring native requires a separate decision after offline official startup,
equivalent recovery and regression evidence.
