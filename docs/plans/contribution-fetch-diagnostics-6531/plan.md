---
created: 2026-12-31
status: implemented
requirements:
  - REQ-TASKS-TASK-LAUNCH-FAILURE-RECOVERY-001
  - REQ-EXECUTORS-REPOSITORY-BRANCH-002
system_design:
  - ../../specs/tasks/system-design/task-launch-failure-recovery.md
  - ../../specs/executors/system-design/repository-branch-resolution.md
legacy_specs: []
---

# Contribution fetch diagnostics implementation plan

## Overview

Fix [issue #6531](https://github.com/kdlbs/kandev/issues/6531) in two sequential
orders. First preserve a safe reason for the required contribution fetch.
Then make the separate best-effort history expansion visible. After the
managed stderr reader is implemented, assemble both changes before running
the shared verification. Close the fetch order before closing the warning
order so the same Kubernetes candidate supplies both results.

## Confirmed root cause

- `RemoteContributionSetupScript` discards both Git streams and emits the same
  line for every nonzero fetch. Kubernetes already captures and sanitizes
  failed preparation output, so the real reason is gone before it can reach
  the launch error.
- `materializeGitOutput` drops failed output. Fresh materialization replaces
  its error with a fixed message, and retained materialization returns the
  generic command failure. The HTTP handler then turns both into a generic
  422 response.
- In the generated-branch postlude, an unshallow failure is best effort.
  The subshell's outer `|| true` permits continuation. Kubernetes discards
  captured output when preparation succeeds, so a Git line alone cannot
  establish a visible warning there.

## Evidence and decisions

On checkout `7bf0bb7c59`, a temporary Python harness extracted and rendered the
two current POSIX templates, then invoked `sh` and real Git with an isolated
repository and a loopback HTTP server. A direct fetch reported HTTP 504,
missing credentials after a 401 challenge, and a missing exact ref from a
local Git remote. For each, the rendered contribution fragment failed with the
same generic message. A depth-one clone with an existing task branch stayed
shallow after an HTTP 504 during `fetch --unshallow`. The postlude still exited
successfully and selected the branch without a Kandev warning. An isolated
Go test overlay sent real materialization requests to the agentctl HTTP
handler. Both a new destination and a retained checkout reached a source
server returning HTTP 504 and got the same generic 422 response. The fresh
destination was absent afterward and the retained HEAD was intact. The
fixtures were temporary. Kubernetes's success-stream behavior was confirmed
by source tracing.

The task system owns the blocking launch diagnostic under
[task launch failure recovery](../../specs/tasks/requirements/task-launch-failure-recovery.md#contribution-source-fetch).
The executor system owns the independent, non-blocking generated-branch notice
under [repository branch resolution](../../specs/executors/requirements/repository-branch-resolution.md#req-executors-repository-branch-002-selected-remote-checkout).
The existing [contribution binding decision](../../decisions/2026-08-04-remote-contribution-bindings.md)
and [resume preflight decision](../../decisions/2026-09-11-contribution-resume-preflight.md)
continue to govern checkout identity and push admission.

## Scope

- Required source fetch diagnostics in the shared clone fragment and agentctl
  fresh and retained materialization. Check Kubernetes propagation into task
  launch recovery and agentctl propagation into the existing caller.
- Best-effort unshallow warnings in the shared POSIX generated-branch postlude
  and Kubernetes preparation progress.
- Exclusions include SSH-specific contribution object-format handling, native
  Windows prepare scripts, strict explicit checkout semantics, changes to
  credentials, retry budgets, and branch selection. Publication is deferred
  to the assigned PR step.

## Technical approach

Use the failed Git invocation as the evidence source. Normalize recognized
diagnostics to fixed reason values and bounded text before any value crosses
the shell or HTTP boundary. Use the existing process wrapper and timeout for
agentctl, and the existing preparation capture and progress paths in Kubernetes.
The exact-ref missing case requires Git's own missing-ref diagnostic with the
requested ref. Ambiguous statuses and arbitrary remote text use the neutral
failure. See the [launch design](../../specs/tasks/system-design/task-launch-failure-recovery.md#contribution-source-fetch)
and [history expansion design](../../specs/executors/system-design/repository-branch-resolution.md#best-effort-history-expansion).

| Runtime or transport | Preparation boundary | Evidence and fallback |
| --- | --- | --- |
| Kubernetes POSIX | Shared script, then failed-preparation details or successful warning progress | Loopback Git plus simulated Kubernetes exec. Unknown output uses the existing neutral handling. |
| Local/Remote Docker and Sprites POSIX | Same script fragment and existing output handling | Exercise the shared fragment. Executor-specific capture and launch policy follow the existing consumers. |
| Agentctl remote materialization | Fresh clone and retained checkout use the same contribution fetch handling | Real Git plus HTTP handler and client tests with a binding-derived source remote. An older peer can use the existing error field. |
| SSH contribution prepare | Dedicated exact-ref and object-format logic | Existing SSH regression as a compatibility control. |

## Tests

- `AC-TASKS-TASK-LAUNCH-FAILURE-RECOVERY-001.13` uses the real-Git script and
  API cases and the recovery projection checks in Task 01. The earliest
  regression is `TestRemoteContributionSetupScriptReportsFetchFailure`.
- `AC-EXECUTORS-REPOSITORY-BRANCH-002.9` uses
  `TestKandevBranchCheckoutPostludeWarnsWhenUnshallowFails` and
  `TestKubernetesBootstrapReportsShallowHistoryWarning` in Task 02.

## E2E tests

Confirm the cause and retry through the existing desktop and phone
launch-recovery views using a seeded safe failure record. The real Git and
Kubernetes stream simulations prove how the record is produced. Check the
warning's existing successful preparation projection through the executor
progress callback. This package changes diagnostic content within existing
surfaces. It specifies no new controls or layout.

## Work orders

- [x] [Task 01 – Report contribution source fetch failures](task-01-contribution-fetch-failures.md)
- [x] [Task 02 – Show incomplete history warnings](task-02-shallow-history-warning.md)

## Verification results

- Focused Go regressions passed across the affected diagnostics, script,
  materialization, and launch packages. Both browser projects passed against
  the stable candidate, and 25 preparation panel tests passed.
- The specification catalog and lint checks, local PR documentation coverage,
  public documentation validators, and changed-file checks passed.
- See the work-order Results for baseline failures, checks, and proof.

- Loopback and local Git reproduction completed on `7bf0bb7c59`. All three
  blocking failure variants reproduced, and generated checkout continued with
  incomplete history. The tests for corrected behavior belong to implementation.
- Temporary `go test -trimpath -overlay <fixture> -v -count=1 -run '^TestIssue6531MaterializationBaseline$' ./internal/agentctl/server/api`
  passed from `apps/backend` and reproduced generic 422 in both materialization
  paths.
- Existing invalid-binding, retained-contribution, cancelled-clone and typed
  materialization client checks passed.

```bash
(cd apps/backend && go test -trimpath -count=1 -run '^(TestRemoteContributionSetupScriptRejectsInvalidBinding|TestMaterializeRepository_RemoteContributionReusePreservesLocalCommit|TestMaterializeRepository_CancelledCloneLeavesNoDestination|TestMaterializeRepository_ReturnsTypedRemoteError)$' ./internal/scriptengine ./internal/agentctl/server/api ./internal/agent/runtime/agentctl)
```

## Risks

The most consequential failure would be surfacing Git credentials in user
diagnostics while fixing HTTP 504. Test credential-bearing URL and arbitrary
provider-text sentinels, including shell tracing and HTTP error serialization.
Use real Git controls where possible because stderr varies by Git version and
transport. This analysis used Linux and loopback Git. The reporter's live
Kubernetes and self-hosted Git deployment were outside the reproduction.

## Documentation impact

Update the existing [Executors troubleshooting](../../../public/executors.md#troubleshooting)
section during implementation with two concise entries covering the contribution
fetch failure and incomplete-history warning. The target page is primarily a
reference. Use its existing troubleshooting guidance to direct readers to the
executor's Git connectivity and credentials.
