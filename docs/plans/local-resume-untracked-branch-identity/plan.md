---
created: 2026-12-02
status: complete
requirements:
  - REQ-TASKS-ADDITIONAL-SESSION-WORKSPACE-REUSE-001
  - REQ-TASKS-ADDITIONAL-SESSION-WORKSPACE-REUSE-002
system_design:
  - ../../specs/tasks/system-design/additional-session-workspace-reuse.md
legacy_specs: []
---

# Fix plan for local resume on non-default branches

## Outcome

Local and Local PC sessions resume in their existing checkout when the
repository default branch differs from the canonical inventory branch. Saving
the resume retains the existing repository slot for the next resume.

The reported repository defaults to `master`, with `release-v2.56` as both
the task's comparison base and the saved inventory branch. An earlier report
reaches the same failure when workflow reuse resumes a feature branch.
[Issue #5658](https://github.com/kdlbs/kandev/issues/5658) ·
[Issue #5648](https://github.com/kdlbs/kandev/issues/5648)

## Root cause

`applyResumeRepoConfig` and `applyResumeRepoBasics` copy the repository and
its default branch into the resume request. The branch selection fields stay
empty so `LocalPreparer` can use the checkout already on disk.
`topLevelLaunchRepoSpec` then calls `topLevelBranchIdentitySlug`, which
falls back to `master`. The reuse guard looks for that branch key and finds
zero matches for the `release-v2.56` row.

`environmentReposForLaunch` uses the same fallback when it saves the
environment. An admission-only fix therefore lets the first resume write an
extra default-branch row. The next branch-untracked resume sees two eligible
rows and refuses reuse.

A second persistence path counts history differently from admission.
`indexTaskEnvironmentReposTx` keys its sole-slot index by repository only and
includes detached rows, while admission excludes detached, failed, and deleted
rows. An untracked save after a sibling checkout was detached therefore finds
no sole row, inserts a fresh active row, and leaves two eligible rows for the
primary placement.

## Approach

Guard the default fallback in `topLevelBranchIdentitySlug`. Return an empty
derived key for required reuse of a Local or Local PC checkout when the
checkout and base fields are empty. Both admission and persistence call the
helper after checking their explicit identity fields. The matcher requires
exactly one eligible row for the repository and placement. The existing
non-replacement transition can retain the stored key when the incoming key
is empty. The SQLite transition selects an untracked slot by repository and
workspace-relative placement after excluding detached, failed, and deleted
history, so the row admitted by the inventory guard is the row updated in
place. A row claimed by an earlier incoming slot in the same transition is
never reused for a later slot; an unmatched untracked slot inserts its own
row instead of moving the claimed placement.

For Worktree, fresh materialization, and clone-URL requests, the fallback
checks the checkout, base, and default branch in that order. A legacy
clone-URL resume can carry just `DefaultBranch` when the session has no
recorded base or task repository attachment. That default supplies the
branch key for both admission and persistence.

The merged PR #5662 change at `551a220106ce` uses a call-site predicate that
suppresses the default for every non-worktree reuse. That drops the branch key
for legacy clone-URL resumes. Remove that predicate and its broad helper; keep
the scoped fallback in `topLevelBranchIdentitySlug`.
[PR #5662](https://github.com/kdlbs/kandev/pull/5662)

The public executor reference describes the Local checkout behavior.
[Executor reference](../../public/executors.md#local)

## Tests

- `AC-TASKS-ADDITIONAL-SESSION-WORKSPACE-REUSE-001.1` covers the required
  inventory match. Exercise the exact reported Local fixture and its Local PC
  equivalent. Cover legacy clone-URL default-only admission with a matching
  row and a mismatched row.
- `AC-TASKS-ADDITIONAL-SESSION-WORKSPACE-REUSE-002.1` covers continuity.
  Run the Local resume settings and persistence paths against SQLite with
  one eligible row, one failed row, and a detached same-repository sibling.
  Reload and verify both historical rows survive unchanged and a second
  resume resolves the same environment and retained branch key. A direct
  SQLite transition regression covers two eligible placements for one
  repository.

## Work orders

- [x] [Task 01 — Keep local resume branch-untracked](task-01-keep-local-resume-branch-untracked.md)

## Diagnostic results

Temporary Go overlays on main `1b266bc58854` reproduced the issue with
`master` and `release-v2.56`. The admission-only PR commit `c75e848d28c8`
failed the saved-inventory regression. The full PR patch at `c6c05a11853a`
passed the reported Local case, but failed both legacy clone-URL checks.
The merged patch at `551a220106ce` keeps the broad call-site predicate and
fails the same clone-URL checks. Static review of the merged patch also found
the detached-sibling duplicate: admission excludes detached history while the
SQLite sole-slot index includes it, so the untracked save inserts a second
active row. The scoped candidate passes the Local, Local PC, clone-URL,
detached-sibling, and placement fixtures. The SQLite resume, save, and reload
sequence with failed and detached history rows passes on the scoped candidate.
It failed before the persistence fix. The existing Local preparer and SQLite
transition tests also passed.

## Verification results

The scoped helper, the merged-main reconciliation, and the persistence slot
fix are implemented. Focused executor and SQLite suites, the full executor
package, backend build, Go lint, specification validation, and
`git diff --check` passed. Exact commands and outcomes are recorded in the
[work order results](task-01-keep-local-resume-branch-untracked.md#results).

## Risks

Two active rows for the same Local repository and placement are ambiguous
and trigger the existing reuse refusal. Persistence must therefore exclude
detached, failed, and deleted history and select by placement, or a save can
silently create the ambiguous pair. The compatibility fixtures cover legacy
clone-URL requests that rely on the same default fallback.
