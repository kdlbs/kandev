---
status: draft
system: agents
requirements:
  - REQ-AGENTS-NATIVE-CODE-REVIEW-LOCAL-SOURCE-002
---

# Native Code Review Local Sources

## Purpose and requirement mapping

A writer can change a Git checkout outside the Kandev task workspace, such as
a gate-slot worktree. This design extends the existing review runner instead
of adding another review pipeline. The task-bound fallback reader of
`REQ-AGENTS-NATIVE-CODE-REVIEW-LOCAL-SOURCE-001` is described in
[abandoned native review admission](native-code-review-recovery.md).

| Acceptance criteria | Design section |
| --- | --- |
| `AC-AGENTS-NATIVE-CODE-REVIEW-LOCAL-SOURCE-002.1` | Opt-in |
| `AC-AGENTS-NATIVE-CODE-REVIEW-LOCAL-SOURCE-002.2` | MCP tools |
| `AC-AGENTS-NATIVE-CODE-REVIEW-LOCAL-SOURCE-002.3` | Explicit source |
| `AC-AGENTS-NATIVE-CODE-REVIEW-LOCAL-SOURCE-002.4` | Saved source |
| `AC-AGENTS-NATIVE-CODE-REVIEW-LOCAL-SOURCE-002.5` | Saved source |
| `AC-AGENTS-NATIVE-CODE-REVIEW-LOCAL-SOURCE-002.6` | Admission |
| `AC-AGENTS-NATIVE-CODE-REVIEW-LOCAL-SOURCE-002.7` | Operator selection |

## Opt-in

`features.reviewMcpTools` is read once at startup. It sets the orchestrator
executor's `reviewToolsEnabled`, which adds `CapabilityTaskReview` to Kanban
task MCP profiles, the same way `features.canvases` adds the canvas
capability. It also calls `Handlers.SetReviewSourcesEnabled` before handler
registration and wires `RunnerDeps.ReviewSources`. With the flag off the
capability, the source setter, the source fields on `task.review.run`, and the
saved-source fallback are all absent.

## MCP tools

`mcp/server/task_review.go` registers the three tools when the profile has
`CapabilityTaskReview`. Each tool resolves the target task (the caller's task
by default) and forwards only the documented fields to `task.review.run`,
`task.review.source.set`, or `task.review.get`. The builtin catalog lists them
in the Core package with exactly those backend actions.

## Explicit source

`task.review.run` accepts `worktree_path`, `base_ref`, and optional `head_ref`.
A request that carries a source field, or comes from an MCP caller, requires
task write access. The explicit source takes precedence over workspace
changes. `review.ValidateSource` requires an absolute local path without a UNC
prefix or `..` segment, resolves symlinks, and checks that the directory is in
a Git work tree. Refs resolve to commits before any diff runs. Local Git runs
with repository-binding variables such as `GIT_DIR` removed from the
environment, so it reads only the selected checkout.

## Saved source

`task.review.source.set` authorizes the task for write before it examines the
path, validates the source like an explicit run, and stores it in
`task.metadata.review_source` with `MergeTaskReviewSource`. `clear=true` stores
no source and cannot be combined with source fields. Ordinary metadata merges,
full-row task writes, and task creation keep or drop the key, so only the
setter writes it.

`Runner.collectRequestChanges` reads the saved source only after workspace
collection returns no files or fails. Task metadata takes precedence over a
`review_source` in the reviewed session's metadata. `reviewSourceContext`
re-admits the saved path against the task's current checkouts at collection.

## Admission

`review.TaskReviewSource` lists the task's admitted roots: the `local_path` of
each registered task repository, plus the workspace and worktree paths of each
session on a `local`, `worktree`, or `local_pc` executor. The executor type is
read through `ReadExecutorType`, which does not refresh the plugin executor
catalog. Paths are compared after symlink resolution and, on Windows,
lower-casing, by path components.

An in-root checkout must also use a Git common directory inside the admitted
roots, or be another worktree of a registered repository: its common directory
matches the registered checkout's and its linked-worktree admin directory
points back at the checkout. The probes use
`git rev-parse --path-format=absolute` with a neutral environment. A checkout
whose object store has alternates is rejected. The admitted checkout is pinned
to its common directory and root, and collection refuses it if either changed.

## Operator selection

A path outside the admitted roots is accepted only from an authenticated,
non-synthetic browser identity with a login session, no MCP principal, and not
the external MCP transport, that passes `AuthorizeReviewSourceOperator`
(workspace read and manage, plus collaboration control). The approval record
(operator, path, common directory, root, refs) is written to
`task_review_source_approvals` in the same transaction as the metadata. A
later task-owned selection or a clear deletes it. Collection re-reads the
operator with `auth.Service.IdentityForUser` and rechecks the authority.
