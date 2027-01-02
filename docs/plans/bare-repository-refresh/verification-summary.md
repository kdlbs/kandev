# Verification summary

This portable summary records the implementation and review evidence for the
bare repository refresh change. It contains no checkout-local artifact paths.

## Scenario evidence

- Bare base selection: ordinary and pull request worktrees started at the
  fetched commit without a warning. The source setting stayed true, and the
  informational skip log included the repository path, branch, and fixed
  reason.
- First start: an unused host worktree advanced to the fetched base before
  agent work began. No refresh warning appeared, and the source setting stayed
  true.
- Divergence: ordinary tasks kept the local base; pull request tasks used
  origin/main. Both retained the existing divergence warning and left the refs
  unchanged.
- Probe failure and cancellation: a failed bare probe kept the pull route.
  Cancellation during the probe returned context.Canceled, marked the sync
  step failed, and created no worktree.
- Missing working tree diagnostic: Git's refusal classified as
  work_tree_required with a fixed explanation and no raw command output.

## Local checks

On Linux with Go 1.26.0, this focused test command passed:

    (cd apps/backend && go test -trimpath -tags fts5 ./internal/worktree -run 'Test(BareRepository|RefreshDiagnostic|BaseRefreshDiagnosticEmission|PullBaseBranch|CreateWorktree_|RefreshWorktreeForFirstStart)' -count=1)

The worktree package tests completed successfully in 21.332 seconds. Review also
ran the cancellation regression with the race detector for 10 repetitions.

The following checks passed:

- Changed-file Go lint: 0 issues.
- Explicit gofmt check over the four changed Go files.
- Documentation catalog validation: 556 decisions and 2642 specifications.
- Spec lint: all specification files passed.
- git diff --check: no whitespace errors.

## Regression history and limits

Before the bare-repository fix, ordinary refresh produced a fallback warning
and pull request creation failed with exit status 128. Before the first-start
path was corrected, it fast-forwarded but reported a refresh warning.

Local execution was on Linux. macOS and Windows coverage remains with CI.
