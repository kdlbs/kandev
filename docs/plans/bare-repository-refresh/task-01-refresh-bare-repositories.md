---
id: "01-refresh-bare-repositories"
specification_version: 1
title: "Refresh bare source repositories"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-WORKSPACES-WORKTREE-BASE-REFRESH-001
acceptance_criteria:
  - AC-WORKSPACES-WORKTREE-BASE-REFRESH-001.36
  - AC-WORKSPACES-WORKTREE-BASE-REFRESH-001.37
  - AC-WORKSPACES-WORKTREE-BASE-REFRESH-001.5
  - AC-WORKSPACES-WORKTREE-BASE-REFRESH-001.10
  - AC-WORKSPACES-WORKTREE-BASE-REFRESH-001.14
  - AC-WORKSPACES-WORKTREE-BASE-REFRESH-001.35
system_design:
  - ../../specs/workspaces/system-design/worktree-base-refresh.md
  - ../../specs/workspaces/system-design/worktree-base-refresh-recovery.md
---

# Task 01: Refresh bare source repositories

## Summary

Skip the base pull when Git reports the source repository as bare. Select the
base from the fetched refs, so pull-request and ordinary tasks both start.

## In scope

- The bounded bare-repository probe and its use before the pull.
- The skip log entry and the `work_tree_required` diagnostic.
- Real Git regression tests in temporary repositories.

## Out of scope

- Writing `core.bare` or any other repository configuration.
- Changing required-refresh policy for other failures.
- User-facing warnings, recovery actions and UI.

## Acceptance

1. With `core.bare=true` and a base behind its origin, pull-request and ordinary
   creation both produce a worktree at the fetched commit without a refresh
   warning. The setting stays `true`.
2. Divergence keeps its existing result for each task type. A failed probe keeps
   the pull route, and cancellation creates no worktree.
3. Git's missing-work-tree refusal is logged as `work_tree_required`, without
   raw output.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/worktree/manager_git.go","apps/backend/internal/worktree/manager_lifecycle.go","apps/backend/internal/worktree/first_start_refresh.go","apps/backend/internal/worktree/refresh_diagnostics.go","apps/backend/internal/worktree/refresh_diagnostics_test.go","apps/backend/internal/worktree/manager_bare_repository_test.go","apps/backend/internal/worktree/first_start_refresh_test.go",".changelog/pr-6617.json"],"scenarios":[{"id":"bare-base-selected","ac":["AC-WORKSPACES-WORKTREE-BASE-REFRESH-001.36","AC-WORKSPACES-WORKTREE-BASE-REFRESH-001.37"],"owner":"01-refresh-bare-repositories","setup":"real repository on main, behind origin, with core.bare=true","action":"create a pull-request worktree and an ordinary worktree","expected":"both worktrees start at the fetched commit without a warning, the skip is logged and core.bare stays true","check":"go test TestBareRepositoryRefreshUsesFetchedBase","surfaces":[]},{"id":"bare-first-start","ac":["AC-WORKSPACES-WORKTREE-BASE-REFRESH-001.36"],"owner":"01-refresh-bare-repositories","setup":"unused host worktree with a bare source repository and origin/main ahead","action":"run the first-start refresh","expected":"the task worktree fast-forwards to the fetched base without a warning, and core.bare remains true","check":"go test TestBareRepositoryFirstStartRefreshUsesFetchedBase","surfaces":[]},{"id":"bare-divergence","ac":["AC-WORKSPACES-WORKTREE-BASE-REFRESH-001.5","AC-WORKSPACES-WORKTREE-BASE-REFRESH-001.35","AC-WORKSPACES-WORKTREE-BASE-REFRESH-001.36"],"owner":"01-refresh-bare-repositories","setup":"bare repository whose local and remote main diverged","action":"refresh the base for each task type","expected":"the pull-request task uses origin/main, the ordinary task uses local main, and both show the existing warning","check":"go test TestBareRepositoryRefreshKeepsDivergencePolicy","surfaces":[]},{"id":"probe-failure","ac":["AC-WORKSPACES-WORKTREE-BASE-REFRESH-001.10","AC-WORKSPACES-WORKTREE-BASE-REFRESH-001.36"],"owner":"01-refresh-bare-repositories","setup":"scripted probe failure, and separately a caller that cancels during the probe","action":"refresh the base","expected":"the failed probe still runs the pull, and cancellation returns the context error, reports the sync step as failed and adds no worktree","check":"go test -run 'TestBareRepository(ProbeFailureKeepsPullPolicy|RefreshCancellationDoesNotCreateWorktree)'","surfaces":[]},{"id":"known-diagnostic","ac":["AC-WORKSPACES-WORKTREE-BASE-REFRESH-001.14","AC-WORKSPACES-WORKTREE-BASE-REFRESH-001.37"],"owner":"01-refresh-bare-repositories","setup":"Git output that refuses an operation outside a work tree","action":"classify the failure","expected":"the code is work_tree_required with a fixed explanation","check":"go test TestRefreshDiagnosticClassification","surfaces":[]}]}
```

## Verification

Run from the repository root. Write the tests first. Before the correction,
the pull-request case must fail with exit status 128.

```bash
(cd apps/backend && go test -trimpath ./internal/worktree -run 'Test(BareRepository|RefreshDiagnostic|BaseRefreshDiagnosticEmission|PullBaseBranch|CreateWorktree_|RefreshWorktreeForFirstStart)' -count=1)
bash scripts/lint-go-changed apps/backend/internal/worktree/manager_git.go apps/backend/internal/worktree/refresh_diagnostics.go apps/backend/internal/worktree/refresh_diagnostics_test.go apps/backend/internal/worktree/manager_bare_repository_test.go
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

The highest-risk journey is a pull-request launch, because its refresh is
required. Assert the worktree commit, not only the returned ref name.

## Files likely touched

- `apps/backend/internal/worktree/manager_git.go`
- `apps/backend/internal/worktree/refresh_diagnostics.go`
- `apps/backend/internal/worktree/refresh_diagnostics_test.go`
- `apps/backend/internal/worktree/manager_bare_repository_test.go` (new)
- This work order and `plan.md`, for results.
- `.changelog/pr-6617.json`, for the release highlight.

## Dependencies

None.

## Risks

- Tests must use `t.TempDir` and the package Git helpers. Inherited `GIT_DIR`
  could otherwise change a real shared repository.
- The probe adds one short local Git command when the base is checked out.

## Parallelism

`sequential`

## Inputs

- [Requirement](../../specs/workspaces/requirements/worktree-base-refresh.md#repositories-without-a-checkout), criteria .36 and .37.
- [Design](../../specs/workspaces/system-design/worktree-base-refresh-recovery.md#bare-source-repositories).
- `manager_git.go`: `resolveLocalBaseRefWithOutcome` owns the decision, `currentBranch` shows the bounded inspection pattern, and `selectContainingRef` is reused.
- `manager_lifecycle.go`: the `PullBeforeWorktree` cases call `pullPRBaseBranchWithFallback` and `pullBaseBranch`.
- `first_start_refresh.go`: `refreshFirstStartBase` inherits the decision.
- `manager_pull_fallback_test.go`: `initGitRepoWithDivergedOrigin`, `captureSyncProgress` and `TestPullBaseBranch_SuccessfulPullStillAdoptsRemoteCommits` are the patterns to reuse.

## Results

```json
[{"id":"bare-base-selected","attempt":1,"revision":"c830020e57be9346f2435b22b468670055cfc02f+release-note and plan worktree changes","digest":"5169ef56a55a01feb630a7276d44c7a82b12529cbdf22763316777140bf4b621","observed":"ordinary and PR worktrees reached the fetched commit without warnings; core.bare remained true and source main remained unchanged; one informational skip entry contained repository_path, branch, and reason. The initial red run reproduced the ordinary fallback warning and PR exit 128.","evidence":["/home/worker/.kandev/tasks/https-kandev2-cfl-to_vgkk75u0/.kandev-artifacts/runs/bare-repository-refresh-20270102-implement/bare-repository-verification-summary.json"],"sha256":{"/home/worker/.kandev/tasks/https-kandev2-cfl-to_vgkk75u0/.kandev-artifacts/runs/bare-repository-refresh-20270102-implement/bare-repository-verification-summary.json":"3b25a217f674baad64202c9ef643bbeac183c09c697bd24bdfdc0fb1e53f444e"},"verdict":"pass"},{"id":"bare-first-start","attempt":1,"revision":"c830020e57be9346f2435b22b468670055cfc02f+release-note and plan worktree changes","digest":"5169ef56a55a01feb630a7276d44c7a82b12529cbdf22763316777140bf4b621","observed":"the unused first-start worktree fast-forwarded to the fetched commit without a warning; core.bare remained true and source main remained unchanged. With the production patch reverted, the regression returned the previous git_command_failed warning.","evidence":["/home/worker/.kandev/tasks/https-kandev2-cfl-to_vgkk75u0/.kandev-artifacts/runs/bare-repository-refresh-20270102-implement/bare-repository-verification-summary.json"],"sha256":{"/home/worker/.kandev/tasks/https-kandev2-cfl-to_vgkk75u0/.kandev-artifacts/runs/bare-repository-refresh-20270102-implement/bare-repository-verification-summary.json":"3b25a217f674baad64202c9ef643bbeac183c09c697bd24bdfdc0fb1e53f444e"},"verdict":"pass"},{"id":"bare-divergence","attempt":1,"revision":"c830020e57be9346f2435b22b468670055cfc02f+release-note and plan worktree changes","digest":"5169ef56a55a01feb630a7276d44c7a82b12529cbdf22763316777140bf4b621","observed":"ordinary task kept local main and PR task used origin/main; both retained the existing divergence warning and neither ref changed. The initial red run reproduced the PR exit 128.","evidence":["/home/worker/.kandev/tasks/https-kandev2-cfl-to_vgkk75u0/.kandev-artifacts/runs/bare-repository-refresh-20270102-implement/bare-repository-verification-summary.json"],"sha256":{"/home/worker/.kandev/tasks/https-kandev2-cfl-to_vgkk75u0/.kandev-artifacts/runs/bare-repository-refresh-20270102-implement/bare-repository-verification-summary.json":"3b25a217f674baad64202c9ef643bbeac183c09c697bd24bdfdc0fb1e53f444e"},"verdict":"pass"},{"id":"probe-failure","attempt":1,"revision":"c830020e57be9346f2435b22b468670055cfc02f+release-note and plan worktree changes","digest":"5169ef56a55a01feb630a7276d44c7a82b12529cbdf22763316777140bf4b621","observed":"a scripted probe failure still ran the pull and advanced local main; a canceled caller returned context.Canceled and added no worktree. An intermediate implementation failed to pull after the probe error; that fallback was corrected and the final check passed.","evidence":["/home/worker/.kandev/tasks/https-kandev2-cfl-to_vgkk75u0/.kandev-artifacts/runs/bare-repository-refresh-20270102-implement/bare-repository-verification-summary.json"],"sha256":{"/home/worker/.kandev/tasks/https-kandev2-cfl-to_vgkk75u0/.kandev-artifacts/runs/bare-repository-refresh-20270102-implement/bare-repository-verification-summary.json":"3b25a217f674baad64202c9ef643bbeac183c09c697bd24bdfdc0fb1e53f444e"},"verdict":"pass"},{"id":"known-diagnostic","attempt":1,"revision":"c830020e57be9346f2435b22b468670055cfc02f+release-note and plan worktree changes","digest":"5169ef56a55a01feb630a7276d44c7a82b12529cbdf22763316777140bf4b621","observed":"missing-work-tree output classified as work_tree_required with fixed detail that excludes raw Git output. The initial red run classified it as unknown.","evidence":["/home/worker/.kandev/tasks/https-kandev2-cfl-to_vgkk75u0/.kandev-artifacts/runs/bare-repository-refresh-20270102-implement/bare-repository-verification-summary.json"],"sha256":{"/home/worker/.kandev/tasks/https-kandev2-cfl-to_vgkk75u0/.kandev-artifacts/runs/bare-repository-refresh-20270102-implement/bare-repository-verification-summary.json":"3b25a217f674baad64202c9ef643bbeac183c09c697bd24bdfdc0fb1e53f444e"},"verdict":"pass"},{"id":"bare-base-selected","attempt":2,"revision":"9e110eacc338c0465dc7eda2282396d393365038+review corrections","digest":"653df52684b061dcc72059240cefaa4204bbdfa7abf854bf9f100d7585cbc58f","observed":"ordinary and PR worktrees reached the fetched commit without warnings and core.bare stayed true. Against origin/main production code the PR case returned exit status 128.","evidence":["/home/worker/.kandev/tasks/https-kandev2-cfl-to_vgkk75u0/.kandev-artifacts/runs/bare-repository-refresh-20270102-review/package-race.log"],"sha256":{"/home/worker/.kandev/tasks/https-kandev2-cfl-to_vgkk75u0/.kandev-artifacts/runs/bare-repository-refresh-20270102-review/package-race.log":"fc8f8f43acef63dfff097e9c4e90eba048c800aa8e8c1f18c9fe9c023607f537"},"verdict":"pass","resolution":"Repeated with the race detector after the review corrections."},{"id":"bare-first-start","attempt":2,"revision":"9e110eacc338c0465dc7eda2282396d393365038+review corrections","digest":"653df52684b061dcc72059240cefaa4204bbdfa7abf854bf9f100d7585cbc58f","observed":"the unused worktree fast-forwarded to the fetched commit without a warning and core.bare stayed true.","evidence":["/home/worker/.kandev/tasks/https-kandev2-cfl-to_vgkk75u0/.kandev-artifacts/runs/bare-repository-refresh-20270102-review/package-race.log"],"sha256":{"/home/worker/.kandev/tasks/https-kandev2-cfl-to_vgkk75u0/.kandev-artifacts/runs/bare-repository-refresh-20270102-review/package-race.log":"fc8f8f43acef63dfff097e9c4e90eba048c800aa8e8c1f18c9fe9c023607f537"},"verdict":"pass","resolution":"Repeated with the race detector after the review corrections."},{"id":"bare-divergence","attempt":2,"revision":"9e110eacc338c0465dc7eda2282396d393365038+review corrections","digest":"653df52684b061dcc72059240cefaa4204bbdfa7abf854bf9f100d7585cbc58f","observed":"the ordinary task kept local main, the PR task used origin/main, and both kept the divergence warning.","evidence":["/home/worker/.kandev/tasks/https-kandev2-cfl-to_vgkk75u0/.kandev-artifacts/runs/bare-repository-refresh-20270102-review/package-race.log"],"sha256":{"/home/worker/.kandev/tasks/https-kandev2-cfl-to_vgkk75u0/.kandev-artifacts/runs/bare-repository-refresh-20270102-review/package-race.log":"fc8f8f43acef63dfff097e9c4e90eba048c800aa8e8c1f18c9fe9c023607f537"},"verdict":"pass","resolution":"Repeated with the race detector after the review corrections."},{"id":"probe-failure","attempt":2,"revision":"9e110eacc338c0465dc7eda2282396d393365038+review corrections","digest":"653df52684b061dcc72059240cefaa4204bbdfa7abf854bf9f100d7585cbc58f","observed":"a failed probe still ran the pull. Cancellation during the probe returned context.Canceled, added no worktree and reported the sync step as failed.","evidence":["/home/worker/.kandev/tasks/https-kandev2-cfl-to_vgkk75u0/.kandev-artifacts/runs/bare-repository-refresh-20270102-review/package-race.log"],"sha256":{"/home/worker/.kandev/tasks/https-kandev2-cfl-to_vgkk75u0/.kandev-artifacts/runs/bare-repository-refresh-20270102-review/package-race.log":"fc8f8f43acef63dfff097e9c4e90eba048c800aa8e8c1f18c9fe9c023607f537"},"verdict":"pass","resolution":"Review found that cancellation during the probe left the sync step running and that the original cancellation test never reached the probe. The path now reports failure, and the replacement test failed before the correction."},{"id":"known-diagnostic","attempt":2,"revision":"9e110eacc338c0465dc7eda2282396d393365038+review corrections","digest":"653df52684b061dcc72059240cefaa4204bbdfa7abf854bf9f100d7585cbc58f","observed":"the missing-work-tree refusal classified as work_tree_required without raw output.","evidence":["/home/worker/.kandev/tasks/https-kandev2-cfl-to_vgkk75u0/.kandev-artifacts/runs/bare-repository-refresh-20270102-review/package-race.log"],"sha256":{"/home/worker/.kandev/tasks/https-kandev2-cfl-to_vgkk75u0/.kandev-artifacts/runs/bare-repository-refresh-20270102-review/package-race.log":"fc8f8f43acef63dfff097e9c4e90eba048c800aa8e8c1f18c9fe9c023607f537"},"verdict":"pass","resolution":"Repeated with the race detector after the review corrections."}]
```
