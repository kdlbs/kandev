---
created: 2026-12-26
status: draft
requirements:
  - REQ-PLUGINS-FILES-001
  - REQ-PLUGINS-FILES-002
  - REQ-PLUGINS-FILES-003
  - REQ-PLUGINS-FILES-004
system_design:
  - ../../specs/plugins/system-design/files-providers.md
legacy_specs: []
---

# Official and custom task Files providers

> **Note, 2026-12-28:** Implementation is paused. Do not start these work
> orders without new authorization.

## Overview

Deliver the [Files requirements](../../specs/plugins/requirements/files-providers.md)
in place. Prove reads and safe writes before exposing replacement. Verify
external packaging independently and integrate on the same host.

## Decisions

2026-12-26 — The coordinator authorized design only under
[epic 6215](https://github.com/kdlbs/kandev/issues/6215) and
[archived R07 criteria](https://github.com/kdlbs/kandev/issues/6226).
Use [R06](../../decisions/2026-12-26-files-first-view-extraction.md) at
0170b587fcf73d23953a15ae5f0cc3ae21c82a30 and reviewed R05
plugin-sdk-compatibility design provisionally. Before starting require
independent coordinator review, prerequisite verification including R05
implementation and acceptance, confirmed stack base and explicit authorization.
Reconcile public contract, SDK floor and comparison command at that base.
The original assignment deferred publication until coordinator review.

2026-12-26 — The overnight coordinator independently reviewed the Files
requirements, actor, installation, root and lease checks, guarded writes,
unknown outcomes, native recovery, startup bypass, SDK floor, archive
prerequisites and five-order dependency graph. The coordinator reported a
ready plan handoff with only 01-projection eligible and no diagnostics on
[PR 6249](https://github.com/kdlbs/kandev/pull/6249) at
bb41bdecf3f7fb36f4a3479337f55e0cdc182f17 and explicitly authorized committing,
pushing and opening the design-only PR directly above that base.
All criteria and scenarios remain unchanged. Implementation still requires
separate authorization, a confirmed implementation base and verified
prerequisites. R05 implementation, provider proof and merge acceptance remain
pending.

2026-12-26 — The coordinator requested clarification of
[the pagination finding](https://github.com/kdlbs/kandev/pull/6250#discussion_r5058812513).
AC-PLUGINS-FILES-001.1 and AC-PLUGINS-FILES-001.2 now distinguish ordered
result validity from projection updates. The previous shared revision could
invalidate a cursor on its own page publication. Recheck order 01 scenarios
`pages` and `freshness` for uninterrupted paging and conflict recovery.
Both remain pending.

## Scope

Include full browser presentation, both shells, native recovery and isolated
archive builds. Exclude source management, unrelated plugins, new runtimes
and replacement of viewer, editor or session ownership.

## Technical approach

Adapt FileBrowser once for FilesPanel and TaskFilesPanel. Implement the
[design](../../specs/plugins/system-design/files-providers.md) using
readOwnedTree, WorkspaceFileHandlers, WorkspaceTracker and the existing
registry transaction. Keep host prompts and session state outside React
provider lifetime. Version Files v1 separately from manifest API.
Use existing local choice storage with its own schema. No database migration.

| Consumer | Transport and identity | Expected proof | Unsupported path |
| --- | --- | --- | --- |
| Native | Existing session WS and actor | Unchanged baseline and offline startup | Existing guards |
| Official and custom | Public controller over host WS, approved owner, generation and root | Same operations and external archives | Native on unavailable v1 |
| Remote | Authorized executor with guarded commit and status | Delayed-write disk readback | Deny unsafe calls and block required parity |
| Older host | Feature detection and manifest floor | Legacy consumer and minimum-host check | Skip or reject incompatible package |

## ASCII UI preview

**UI-01 Desktop** Open Files in the saved panel. Keep the picker fixed above
the scrolling tree when choices exist. The menu shows provider attribution.

```text
Files              [View v] | Open diff
[Search] [+] [Collapse all] | dirty tab *
v api          +---------------------+
  v src        | Default             |
    main.go    | Official (Files)    |
               | Compact (Custom)    |
               +---------------------+
```

**UI-02 Phone and tablet** Use the current Files navigation and a touch
sheet over the browser. Pin the title, scroll choices, return focus on close.

```text
< Files          [View]
[Search]        [+] ...
v api / src
  main.go         [...]
+---------------------+
| View            [x] |
| Default             |
| Official (Files)    |
| Compact (Custom)    |
+---------------------+
```

**UI-03 Recovery** Both shells keep native rows usable below the host notice.

```text
View unavailable
[Retry] [Restore default]
v api
  main.go           [...]
```

Structure and host recovery are required. Labels, icons and spacing illustrate
localized UI Kit controls. No picker in the ordinary native-only path.
UI-01/02 cover AC-PLUGINS-FILES-003.1 and AC-PLUGINS-FILES-004.2.
UI-03 covers AC-PLUGINS-FILES-003.2. Check focus and retained context
under AC-PLUGINS-FILES-003.3 in the integrated run.

## Tests

Use the following proposed cases. Numeric suffixes refer to AC-PLUGINS-FILES.

- 001.1–2 — files-controller.test.ts shared cancellation and stale publication,
  files_projection_test.go TestFilesProjection.
- 002.1–3 — files-intents.test.ts effect routing and settlement,
  files_commands_test.go TestFilesCommands at admission and executor.
- 003.1–3 — registry-files-views.test.ts duplicate and sorted identity,
  host-lifecycle.test.ts failed staging and retirement.
- 004.1–2 — sdk-contract.test.ts optional registration, external
  src/files.test.ts fixture parity and integrated rendered comparisons.

## E2E tests

Run the following unchanged baseline before production edits. Capture the
same environment, tree, timings and row counts for comparison in order 05.

```bash
set -e
(cd apps && pnpm install --frozen-lockfile)
scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/task/file-tree-lazy-load.spec.ts tests/task/file-tree-search.spec.ts tests/task/file-tree-natural-order.spec.ts tests/file-tree-multi-select.spec.ts tests/task/file-tree-create.spec.ts tests/task/file-tree-drag-drop.spec.ts tests/task/file-editor-rename-continuity.spec.ts tests/task/workspace-file-transfer.spec.ts tests/task/file-tree-download.spec.ts tests/task/large-file-tree-virtualization.spec.ts tests/task/file-tree-chat-context.spec.ts tests/task/file-tree-path-copy.spec.ts tests/task/file-tree-rename.spec.ts tests/task/file-tree-sorting.spec.ts
scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --shards 1 --project mobile-chrome tests/task/mobile-large-file-tree-virtualization.spec.ts tests/task/mobile-file-confirmations.spec.ts tests/task/mobile-file-tree-chat-context.spec.ts tests/task/mobile-file-tree-path-copy.spec.ts tests/task/mobile-file-tree-natural-order.spec.ts tests/session/mobile-multi-repo-session-resume-recovery.spec.ts
```

Use chromium and mobile-chrome with task/files-provider-choice.spec.ts
and its mobile- counterpart for 003.1–3 and 004.2. Run task/files-provider.spec.ts
and its mobile- counterpart for 001–004 across all views, including tablet
resize and recovery. Preserve the [ADR regression map](../../decisions/2026-12-26-files-first-view-extraction.md#regression-map).
Keep focused proof local. Broad CI cannot establish custom archive use.
Retain existing CI, review, release and independent consumer gates.
Packed proof alone cannot establish published availability. Record released
floor evidence before claiming release support.

## Work orders

- [ ] [01-projection — Expose a scoped Files projection](task-01-projection.md)
- [ ] [02-commands — Guard host intents and settle writes](task-02-commands.md)
- [ ] [03-mount — Mount and recover Files views in both shells](task-03-mount.md)
- [ ] [04-archives — Build two external Files archives](task-04-archives.md)
- [ ] [05-parity — Integrate archives and remove superseded browser code](task-05-parity.md)

Order 01 supplies types for 02 and 04. Mounting needs 01 and 02.
Order 05 integrates all four. No delegation implied.

## Verification results

Pending.

## Risks

Permission changes during confirmation and unknown remote outcomes can
cause data loss. Block writes until proven. Trusted JavaScript can hang.
Test startup bypass separately. External source access, approved artifacts,
compatible remote executor and released SDK availability remain prerequisites
for their respective checks.
