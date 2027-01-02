# Open bug batch implementation verification

Run date: 2027-01-02 UTC
Base: `8d641eaf82f5991e8f5bf61d840668056d7acdbc`
Source base before the current working tree: `baacaca6ed9ccae7145abd553680ce9f2eab43e0`

The focused checks below passed against the current source working tree. The
working tree also contains the Task 04, Task 05, Task 09, and clarification UI
changes recorded by this candidate. No source files changed after the listed
focused checks. Browser runs used the managed E2E runner; screenshot artifacts
remain in ignored local `.pr-assets` storage.

## Backend work orders

| Order | Scenario | Check and result |
| --- | --- | --- |
| 01 | S1 | `go test -trimpath -tags fts5 ./internal/automation -run 'Authoriz|Forbidden' -count=1` passed. Viewer mutations and secret reads were denied without changing stored state. |
| 01 | S2 | `go test -trimpath -tags fts5 ./internal/workflowsync -run 'Authoriz|Forbidden' -count=1` passed. Workflow sync mutation and manual run authorization behaved as specified. |
| 01 | S3 | The same automation and workflow sync checks passed for authorized collaborators, reads, and background execution. |
| 02 | S1 | `go test -trimpath ./internal/orchestrator -run 'TestColdResumeAdmission|TestPreparedSession' -count=1` passed. Missing actor admission fails before runtime work. |
| 02 | S2 | `go test -trimpath ./internal/orchestrator/executor -run 'TestResumeSessionWithOptionsRequires' -count=1` passed, including a real identity with an empty user ID. |
| 02 | S3 | The orchestrator cold-resume/prepared-session checks passed for user, executor, and synthetic identity paths. The fixture models a backend restart so a persisted execution ID is not treated as an in-memory execution. |
| 03 | S1 | `go test -trimpath ./internal/agent/runtime/lifecycle -run 'TurnChange|RemoteRecovery' -count=1` passed. |
| 03 | S2 | The same lifecycle checks passed for turn change and remote recovery state. |
| 04 | S1 | `go test -trimpath -gcflags='-c=3' ./internal/task/service -run 'CloneSource|SwitchTaskRunner|RemoteDockerRejectsWorkspaceFolders|WorktreeAllowsWorkspaceFolders' -count=1` passed. Named remote Docker folder-only and mixed requests are rejected before task creation; a worktree request remains allowed. |
| 04 | S2 | `go test -trimpath ./internal/task/handlers -run 'CreationRejection|PreAllocationServiceFailure' -count=1` passed. Rejections do not persist a task row. |
| 04 | S3 | `go test -trimpath ./internal/orchestrator/executor -run 'NoCloneURL|ApplyRepositoryConfig|ValidateWorkspaceFoldersForExecutor|FirstStart' -count=1` passed, including the launch error remedy. |
| 05 | S1 | `go test -trimpath ./internal/worktree -run 'FirstStart' -count=1`, `go test -trimpath ./internal/orchestrator/executor -run 'FirstStart' -count=1`, and `go test -trimpath ./internal/orchestrator -run '^TestServiceFirstStartRefreshesPreparedEnvironment$' -count=1` passed. Both service launch paths observe the post-preparation remote commit in `LaunchAgent`. |
| 05 | S2 | Worktree and executor first-start checks passed. Local commits, rewritten bases, prior turns and sibling turns keep HEAD unchanged and continue launch. |
| 05 | S3 | Worktree first-start checks passed for fetch failure, ignored-file collision and cancellation. The ignored file is retained when the new base tracks it. An overlay run against the `baacaca6` source failed both service-path subtests at the expected stale-HEAD assertion; the current implementation passes both. |
| 06 | S1 | `go test -trimpath ./internal/orchestrator/executor -run 'SSHBranchIdentity|ReuseEnvironmentInventory|ResumeCheckout' -count=1` passed. |
| 06 | S2 | `go test -trimpath ./internal/agent/runtime/lifecycle -run 'SSHCloneCheckoutIdentityProbe' -count=1` passed. |
| 06 | S3 | `go test -trimpath ./internal/task/repository/sqlite -run 'CompareAndSetSSHCloneBranchIdentity' -count=1` passed. |
| 08 | S1 | `go test -trimpath ./internal/agentctl/server/process -run 'TestOpenCodeServerOwnership$/^mixed$' -count=200` passed. |
| 08 | S2 | `go test -trimpath ./internal/agentctl/server/process -count=1` passed. |
| 09 | wait-before-claim | `go test -trimpath ./internal/clarification -run 'TestResolverWaitsForRestoreBeforeClaim' -count=1` passed. Concurrent answers remain unclaimed until restore completes. |
| 09 | join-restore | `go test -trimpath ./internal/orchestrator -run 'TestWaitForDetachedResumeJoinsRestartRestore' -count=1` passed. |
| 09 | not-ready | The focused clarification and orchestrator checks passed for failed/not-ready restore, including `TestWaitForDetachedResumeReportsRecoveryRequired`. The wait timeout does not cancel the shared restore job. |
| 09 | no-wait | Focused `TestResolverSkipsRestoreWait` and `TestWaitForDetachedResumeWithoutBlock` checks passed. |
| 09 | same-readiness | Focused `TestWaitForDetachedResumeUsesPromptAdmission` and `TestWaitForDetachedResumeKeepsLookupErrors` checks passed. |
| 09 | write-deadline | `go test -trimpath ./internal/clarification -run 'TestRespondOutlivesServerWriteTimeout' -count=1` passed. `TestResolverAcceptedResumeFailureRemainsTerminal` also proves replay returns the recorded outcome without a second delivery. |

## Web work orders

| Order | Scenario | Check and result |
| --- | --- | --- |
| 07 | S1 | Combined Vitest run across the pending clarification, panel section, retained answer, group timeout, group hook, Inbox row, input overlay, settings discovery target, and system metrics settings card suites passed: 214 tests in 9 files. |
| 07 | S2 | Managed Chromium desktop retained-answer and restart-answer journeys passed (2 tests); managed mobile-Chrome equivalents passed (2 tests). A fresh desktop capture run also passed (2 tests). |
| 07 | S3 | Desktop and mobile recovery journeys passed with retained answers, attachment clearing, and question updates. |
| 10 | client-codes | The combined Vitest run passed the timeout, Inbox, and clarification overlay tests; the retry POST retains the selected PostgreSQL answer. |
| 10 | restart-answer | Managed Chromium desktop restart-answer journeys passed (2 tests); managed mobile-Chrome equivalents passed (2 tests). |
| 10 | recovery-required | The input overlay suite passed for the recovery-required notice and retry state. |
| 11 | S1 | The settings discovery target and system metrics settings card Vitest checks passed as part of the 214-test run. |
| 11 | S2 | Managed Chromium desktop and mobile-Chrome metrics journeys passed (1 test each). |

## Clarification and server regressions

The resolver restore wait, terminal replay, MCP question handlers, loaded-native
recovery, restart synthesis, silent restore, and cancellation focused suites
passed. The OpenCode mixed ownership case passed 200 repetitions and the whole
process package passed. These checks cover cross-order recovery and process
ownership regressions in addition to the scenario rows above.

## Review limitations

The browser runs used Chromium desktop and mobile emulation. No physical iOS or
Android device was available. A known 568x320 landscape question-panel height
issue also affects ordinary questions and predates this candidate.

## Final changed-file checks

The first changed-file Go lint run found cyclomatic complexity 21 in
`validateTaskCreationCloneSources`. The remote-Docker folder admission and
repository clone checks were split into focused helpers. After that change,
the Task 04 service, handler, and executor tests passed again, and the changed
Go-file lint passed with 0 issues. The changed web-file Oxlint check,
`pnpm run i18n:check`, and `pnpm run typecheck` also passed.

## Visual inspection captures

The matching desktop and phone captures were opened and inspected for hierarchy,
readability, control visibility, and overflow. The retained answer and current
question remain distinguishable, recovery keeps the selected answer visible,
and the metrics settings controls remain readable on both viewports.

| State | Desktop | Phone |
| --- | --- | --- |
| Retained answer | `retained-answer-desktop.png` | `retained-answer-phone.png` |
| Retained answer after the agent moved on | `retained-answer-moved-on-desktop.png` | `retained-answer-moved-on-phone.png` |
| Transcript restored | `retained-answer-transcript-restored-desktop.png` | `retained-answer-transcript-restored-phone.png` |
| Restart answer in Inbox | `clarification-resume-desktop.png` | `clarification-resume-phone.png` |
| Recovery required with saved answer | `clarification-recovery-expanded-desktop.png` | `clarification-recovery-expanded-phone.png` |
| Metrics collection setting | `resource-collection-on-setting-desktop.png` | `resource-collection-on-setting-phone.png` |
