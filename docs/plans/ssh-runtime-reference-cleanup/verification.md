# SSH runtime-reference verification

Revision: `a489e55efd50ec73b247bb5756430cdc437f4364` plus the test,
comment, and work-order corrections in this commit. No runtime logic changed.

The first plan validation reported `Missing Scenarios`. The work order now
records the task-purge, session-purge, and conditional-deletion contracts.

## Focused regression check

From `apps/backend`, with `GOMAXPROCS=2 GOMEMLIMIT=3GiB`:

```sh
go test -trimpath ./internal/sshconnections ./internal/task/repository/sqlite -run 'Test(TaskDelete|SessionDeleteThenTaskDelete|ConditionalRuntimeDelete)KeepsRetainedSSHRouteAdmissible|TestDeleteTaskKeepsRuntimeReference|TestDeleteTaskReleasesRuntimeReference|TestDeleteTaskSessionKeepsRuntimeReference' -count=1 -v
```

Exit status: 0. Captured test output:

```text
=== RUN   TestTaskDeleteKeepsRetainedSSHRouteAdmissible
--- PASS: TestTaskDeleteKeepsRetainedSSHRouteAdmissible (0.35s)
=== RUN   TestSessionDeleteThenTaskDeleteKeepsRetainedSSHRouteAdmissible
--- PASS: TestSessionDeleteThenTaskDeleteKeepsRetainedSSHRouteAdmissible (0.22s)
=== RUN   TestConditionalRuntimeDeleteKeepsRetainedSSHRouteAdmissible
=== RUN   TestConditionalRuntimeDeleteKeepsRetainedSSHRouteAdmissible/execution_ID
=== RUN   TestConditionalRuntimeDeleteKeepsRetainedSSHRouteAdmissible/timestamp
--- PASS: TestConditionalRuntimeDeleteKeepsRetainedSSHRouteAdmissible (0.19s)
    --- PASS: TestConditionalRuntimeDeleteKeepsRetainedSSHRouteAdmissible/execution_ID (0.00s)
    --- PASS: TestConditionalRuntimeDeleteKeepsRetainedSSHRouteAdmissible/timestamp (0.00s)
PASS
ok  	github.com/kandev/kandev/internal/sshconnections	1.902s
=== RUN   TestDeleteTaskKeepsRuntimeReferenceWhileExecutorRunningRowExists
--- PASS: TestDeleteTaskKeepsRuntimeReferenceWhileExecutorRunningRowExists (0.13s)
=== RUN   TestDeleteTaskReleasesRuntimeReferenceWithoutExecutorRunningRow
--- PASS: TestDeleteTaskReleasesRuntimeReferenceWithoutExecutorRunningRow (0.11s)
=== RUN   TestDeleteTaskSessionKeepsRuntimeReferenceWhileExecutorRunningRowExists
--- PASS: TestDeleteTaskSessionKeepsRuntimeReferenceWhileExecutorRunningRowExists (0.13s)
PASS
ok  	github.com/kandev/kandev/internal/task/repository/sqlite	1.741s
```

Both stale identity cases retain the exact executor identity and one managed
runtime reference. Admission succeeds after each failed deletion. Matching
deletion removes the row and reference. The other cases cover task and session
purges and immediate release when no retained row exists.

This is SQLite service/repository coverage. It does not open a real SSH
connection or test PostgreSQL. Hosted CI and external review remain separate.

## Race check

The same focused package/filter selection also passed with `-race` and without
`-v`, using the same resource limits. Exit status: 0.

```text
ok  	github.com/kandev/kandev/internal/sshconnections	2.977s
ok  	github.com/kandev/kandev/internal/task/repository/sqlite	3.209s
```

Documentation catalog validation and full specification lint also passed.
The current base `ff7962dda0b414ec289ad1dc213b9620338b2c72` merges without
conflicts. Its changes concern prompt activity and timeline handling; they
do not change runtime-reference storage or the cleanup deletion contract.

## Contributor update integration

The contributor independently added the scenario contract and trimpath flags
in `f22e02435a7ac22a0fac7643be695d0ae966ea34`. Their original scenario, result,
and evidence file are retained. The fixup adds the conditional-deletion scenario
and refreshes both results. After rebasing onto that commit, the same focused
race command passed again (exit status 0):

```text
ok  	github.com/kandev/kandev/internal/sshconnections	2.489s
ok  	github.com/kandev/kandev/internal/task/repository/sqlite	3.457s
```
