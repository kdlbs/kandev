---
id: "01-warm-resume-baseline"
specification_version: 1
title: "Carry the launch baseline across warm resume"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-WORKSPACES-TASK-ENV-MANAGER-010
acceptance_criteria:
  - AC-WORKSPACES-TASK-ENV-MANAGER-010.1
  - AC-WORKSPACES-TASK-ENV-MANAGER-010.3
  - AC-WORKSPACES-TASK-ENV-MANAGER-010.5
system_design:
  - ../../specs/workspaces/system-design/task-environment-focus.md
---

# Task 01: Carry the launch baseline across warm resume

## Summary

A warm resume registers a new execution ID, and the pending check then rejects
the session's launch record, so a resumed session loses a verified difference.
Carry the stored record to the resumed execution without re-fingerprinting it.
A reattached agent process keeps a complete baseline. A replacement process gets
current values merged over a possibly reused environment, so its carried
baseline is differences-only: it reports differences but never verifies a
match. A resume into a newly provisioned environment captures a new baseline,
and a completed reset clears the old records.

## In scope

- Rebased on the upstream workspace-slot freshness change, which carries the
  record only for a reattached process. Extend `persistResumedLaunchEnvironmentRecord`
  to carry it to a replacement process as well, marked `DifferencesOnly`.
- `TaskEnvironmentPending` returns `recorded=false` for a differences-only
  record with no differences.
- A workspace-only execution (opening a stopped session) carries the record from
  the execution it replaces as differences-only, with the same predecessor and
  environment checks.
- The orchestrator marks a resume whose task environment has no persisted row
  (`TaskEnvironmentProvisioned`) in `prepareResumeRepositorySettings` and the
  prepared-session launch; that launch captures a new baseline.
- A successful reset that keeps the environment row deletes the launch records
  of every session bound to it before releasing the cleanup barrier. A failed
  reset keeps them.
- A Kubernetes Sandbox resume that bootstraps a replacement Pod captures a new
  baseline. A resume on the same Pod carries the earlier one.
- Differences-only records use their own record version, so a backend that does
  not know the mark treats them as absent.
- `task.environment.pending` adds `untracked=true` when the session has no usable
  baseline for its current execution, so the client can tell it from a
  comparison that may change on retry, such as an unbound workspace slot.

## Out of scope

- Resumes without `PreviousExecutionID`, sessions with no record, and any
  frontend change.
- Schema changes; `DifferencesOnly` is an optional field of the JSON record.

## Acceptance

- After a fresh launch, a settings change and a warm resume,
  `TaskEnvironmentPending` returns `recorded=true` with the change still listed,
  whether the process was reattached or replaced.
- After a replacement resume or a reopened workspace, reverting the change
  returns `recorded=false`, never current.
- A record from a different predecessor execution or a different environment is
  never carried.
- A resume into a newly provisioned environment (for example after a reset)
  compares against what that environment received, so reverting a setting
  after the reset is reported.
- A reset that fails keeps the launch records. A successful reset that keeps the
  environment row removes that environment's records and keeps those of others.
- The first resume after a Kubernetes Sandbox reset records a new baseline.
- A pending answer for an execution replaced during the check is inconclusive,
  never untracked.
- The carried record keeps the original digests and salt; only `execution_id`
  and the differences-only mark and version differ.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/agent/runtime/lifecycle/launch_environment_record.go","apps/backend/internal/agent/runtime/lifecycle/executor_backend.go","apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes_reconnect.go","apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes_sandbox_transition_test.go","apps/backend/internal/agent/runtime/environment/fingerprint_test.go","apps/backend/internal/task/repository/sqlite/session_launch_environment.go","apps/backend/internal/task/service/service_task_environments.go","apps/backend/internal/task/service/service_task_environments_test.go","apps/backend/internal/task/service/service_kubernetes_environment_cleanup_test.go","apps/backend/internal/agent/runtime/lifecycle/launch_environment_resume_test.go","apps/backend/internal/agent/runtime/lifecycle/launch_environment_replacement_test.go","apps/backend/internal/agent/runtime/lifecycle/workspace_slot_freshness_regressions_test.go","apps/backend/internal/agent/runtime/lifecycle/environment_conflicts.go","apps/backend/internal/agent/runtime/lifecycle/manager_execution.go","apps/backend/internal/agent/runtime/lifecycle/manager_launch.go","apps/backend/internal/agent/runtime/lifecycle/types.go","apps/backend/internal/agent/runtime/environment/fingerprint.go","apps/backend/internal/backendapp/adapters.go","apps/backend/internal/orchestrator/executor/executor.go","apps/backend/internal/orchestrator/executor/executor_resume.go","apps/backend/internal/orchestrator/executor/executor_execute.go","apps/backend/internal/orchestrator/executor/executor_resume_materialization_reuse_test.go","apps/backend/internal/task/repository/sqlite/task_environment.go","apps/backend/internal/task/repository/sqlite/session_launch_environment_test.go","apps/backend/internal/agent/handlers/task_environment_handlers.go","apps/backend/internal/agent/handlers/task_environment_handlers_test.go","apps/backend/internal/agent/runtime/environment_conflicts.go","apps/backend/internal/agent/runtime/lifecycle/slot_freshness_test_helpers_test.go"],"scenarios":[{"id":"resume-baseline","ac":["AC-WORKSPACES-TASK-ENV-MANAGER-010.1"],"owner":"01-warm-resume-baseline","setup":"record a launch for execution-1, change a binding, then warm-resume as execution-2 with a reattached or a replacement process","action":"call TaskEnvironmentPending","expected":"recorded=true and the changed key is reported; the stored record differs only in execution_id, plus differences_only and its version for a replacement","check":"go test TestPersistResumedLaunchEnvironmentRecordCarriesOnlyMatchingBaseline, TestTaskEnvironmentPendingRetainedProcessResumeKeepsOldBaseline, TestReplacementResumeKeepsVerifiedDifferenceWithoutCertifying","surfaces":[]},{"id":"resume-mismatch","ac":["AC-WORKSPACES-TASK-ENV-MANAGER-010.3"],"owner":"01-warm-resume-baseline","setup":"stored record for another predecessor execution or environment, a replacement resume whose difference was reverted, or a resume into a kept environment with no carry","action":"call TaskEnvironmentPending","expected":"no record is carried or a differences-only record has no differences; recorded=false, never current","check":"go test TestPersistResumedLaunchEnvironmentRecordCarriesOnlyMatchingBaseline, TestTaskEnvironmentPendingReplacementResumeDoesNotCertifyOldBaseline, TestReplacementResumeKeepsVerifiedDifferenceWithoutCertifying, TestResumeIntoKeptEnvironmentRecordsNoBaseline","surfaces":[]},{"id":"resume-provisioned","ac":["AC-WORKSPACES-TASK-ENV-MANAGER-010.1"],"owner":"01-warm-resume-baseline","setup":"record a launch, add a binding, then resume with PreviousExecutionID=execution-1 into an environment the launch provisions; prepareResumeRepositorySettings marks a missing environment row as provisioned and an attached row as not","action":"call TaskEnvironmentPending, then revert the binding and call it again","expected":"current right after the resume; the reverted key is reported against the new baseline","check":"go test TestResumeIntoProvisionedEnvironmentCapturesCurrentBaseline, TestPrepareResumeRepositorySettings_ReusesFreshMaterializationIdentity","surfaces":[]},{"id":"reset-fence","ac":["AC-WORKSPACES-TASK-ENV-MANAGER-010.3"],"owner":"01-warm-resume-baseline","setup":"sessions with launch records bound to environment-reset and to another environment","action":"ClaimTaskEnvironmentReset for environment-reset, then ClearTaskEnvironmentLaunchRecords; separately, ResetTaskEnvironment on a retained Sandbox that succeeds and one that fails","expected":"the claim keeps the records; clearing removes only the reset environment's record; the service clears before release on success and not on failure","check":"go test TestTaskEnvironmentResetClearsLaunchRecordsOnlyOnRequest, TestResetKubernetesSandboxPreservesEnvironment","surfaces":[]},{"id":"sandbox-reprovision","ac":["AC-WORKSPACES-TASK-ENV-MANAGER-010.1","AC-WORKSPACES-TASK-ENV-MANAGER-010.5"],"owner":"01-warm-resume-baseline","setup":"a Kubernetes session without a launch record after a Sandbox reset","action":"resume on a replacement Pod, change a binding, then resume on the same Pod","expected":"current after the first resume; the change is reported after the second; only the replacement reports a provisioned environment","check":"go test TestSandboxResumeRecordsBaselineOnlyForReplacementCompute, TestKubernetesSandboxResumeRotatesControlTokenForReplacementPod","surfaces":[]},{"id":"record-guards","ac":["AC-WORKSPACES-TASK-ENV-MANAGER-010.3"],"owner":"01-warm-resume-baseline","setup":"a differences-only record, and an execution replaced while its check runs","action":"read the record as the earlier version, and call TaskEnvironmentPendingStatus","expected":"the earlier version rejects the record; the replaced execution answers neither recorded nor untracked","check":"go test TestDifferencesOnlyRecordUsesVersionOlderReadersReject, TestPendingStatusOfReplacedExecutionIsInconclusive","surfaces":[]},{"id":"workspace-carry","ac":["AC-WORKSPACES-TASK-ENV-MANAGER-010.1","AC-WORKSPACES-TASK-ENV-MANAGER-010.3"],"owner":"01-warm-resume-baseline","setup":"record a launch, change a binding, then start a workspace-only execution for the stopped session; repeat with a record from another predecessor and from another environment","action":"call TaskEnvironmentPending for the session","expected":"the matching record is carried differences-only: the change is reported, and reverting it returns recorded=false; records from another predecessor or environment are not carried","check":"go test TestWorkspaceExecutionKeepsVerifiedDifferenceWithoutCertifying","surfaces":[]},{"id":"untracked-signal","ac":["AC-WORKSPACES-TASK-ENV-MANAGER-010.3"],"owner":"01-warm-resume-baseline","setup":"a session with no launch record, a session whose bound workspace slot was unbound after launch, and a differences-only record without differences","action":"call task.environment.pending","expected":"untracked=true without a record and for the differences-only record; the unbound slot returns recorded=false with untracked unset","check":"go test TestPendingStatusSeparatesUntrackedFromUncomparable, TestReplacementResumeKeepsVerifiedDifferenceWithoutCertifying, TestTaskEnvironmentPendingReportsUntrackedSession","surfaces":[]}]}
```

## Verification

Write `TestReplacementResumeKeepsVerifiedDifferenceWithoutCertifying` and
`TestWorkspaceExecutionKeepsVerifiedDifferenceWithoutCertifying` first, in
`launch_environment_replacement_test.go`, and confirm that they fail before the
change. Keep the upstream `TestTaskEnvironmentPendingReplacementResumeDoesNotCertifyOldBaseline`
and `TestWarmResumeDoesNotCaptureNewLaunchBaseline` green.

- resume-baseline (AC-010.1): see the scenario. The check is the named Go test.
- resume-mismatch (AC-010.3): see the scenario. The check is the named Go test.
- resume-provisioned (AC-010.1): see the scenario. The checks are the named Go tests.
- reset-fence (AC-010.3): see the scenario. The checks are the named Go tests.
- sandbox-reprovision (AC-010.1, AC-010.5): see the scenario. The checks are the named Go tests.
- record-guards (AC-010.3): see the scenario. The checks are the named Go tests.
- workspace-carry (AC-010.1, AC-010.3): see the scenario. The check is the named Go test.
- untracked-signal (AC-010.3): see the scenario. The checks are the named Go tests.

```bash
set -e
(cd apps/backend && go test -trimpath ./internal/agent/runtime/lifecycle/ -run 'LaunchEnvironment|TaskEnvironmentPending|WarmResume|ResumeInto|ReplacementResume|WorkspaceExecution|PendingStatus|SandboxResume' -count=1)
(cd apps/backend && go test -trimpath ./internal/agent/runtime/environment/ -count=1)
(cd apps/backend && go test -trimpath ./internal/orchestrator/executor/ -run 'TestPrepareResumeRepositorySettings_ReusesFreshMaterializationIdentity' -count=1)
(cd apps/backend && go test -trimpath ./internal/task/repository/sqlite/ -run 'TaskEnvironmentReset|TestSessionLaunchEnvironment' -count=1)
(cd apps/backend && go test -trimpath ./internal/task/service/ -run 'ResetTaskEnvironment|ResetKubernetesSandbox' -count=1)
(cd apps/backend && go test -trimpath ./internal/agent/handlers/ -run 'TaskEnvironment' -count=1)
bash scripts/lint-go-changed $(git diff --name-only origin/main -- 'apps/backend/*.go')
git diff --check
```

## Files likely touched

- `apps/backend/internal/agent/runtime/lifecycle/launch_environment_record.go`, `environment_conflicts.go`, `manager_execution.go`, `types.go`
- `apps/backend/internal/agent/runtime/environment/fingerprint.go`
- `apps/backend/internal/orchestrator/executor/executor_resume.go`, `executor_execute.go`, `executor.go`
- `apps/backend/internal/backendapp/adapters.go`
- `apps/backend/internal/task/repository/sqlite/task_environment.go`, `session_launch_environment.go`
- `apps/backend/internal/task/service/service_task_environments.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes_reconnect.go`, `executor_backend.go`

## Dependencies

None

## Risks

- A differences-only baseline can keep reporting a change that a replacement
  process already received. That is the conservative side of AC-010.2; it
  clears after a fresh launch.
- Some executors' resume paths may leave `PreviousExecutionID` empty. Those
  sessions stay untracked and get Task 02's explanation.

## Parallelism

`parallel-safe`

## Inputs

- [System design: Provisioning identity](../../specs/workspaces/system-design/task-environment-focus.md#provisioning-identity)
- `launch_environment_record_test.go` fixtures.

## Results

The new survival test failed first with recorded=false, as expected. `carriedLaunchEnvironmentRecord` now moves a matching predecessor record to the resumed execution. All 19 launch-record and pending tests pass, `go test ./internal/agent/runtime/lifecycle/ ./internal/task/repository/sqlite/` passes in full, and `scripts/lint-go-changed` reports 0 issues. Runs with `-trimpath` hit a cgo SIGSEGV in `sqlite3_open_v2` from a cached build artifact; the same packages pass without `-trimpath`, so the targeted command above was run without it. Review remediation: the orchestrator now classifies each resume (retained, provisioned or unknown) in both the resume path and the prepared-session launch; only retained resumes carry the baseline, provisioned ones capture a new baseline, and a reset claim deletes the environment's launch records. The strengthened warm-resume E2E failed first because the prepared-session path was unclassified and the client never re-checked; both are fixed. Lifecycle, executor, sqlite, handlers and backendapp packages pass, and lint-go-changed reports 0 issues.

QA remediation: `startWorkspaceExecution` now carries the predecessor's record to the workspace-only execution it creates when a stopped session is opened. The new test failed first, the lifecycle package passes with `-race`, and lint-go-changed reports 0 issues.

```json
[
  {
    "id": "resume-baseline",
    "attempt": 1,
    "revision": "867600e62a+dirty",
    "digest": "dc43cec0b451562cec8f4a6b7d6c7f49e1634cb44c7d9a41e0cc6a2a2c5a4aab",
    "observed": "Before the change TestTaskEnvironmentPendingSurvivesWarmResume failed with recorded=false. After it, the warm-resumed execution-2 reports API_URL changed:definition and the stored record differs from the original only in execution_id.",
    "evidence": [
      "~/.cache/kdev-control/runs/fix-unknown-env/backend/go-test.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/fix-unknown-env/backend/go-test.log": "b1d6b6a3750d59c92f2370b30c5372a56ef7f73ad44cd197e43613b2dfb0af13"
    },
    "verdict": "pass"
  },
  {
    "id": "resume-mismatch",
    "attempt": 1,
    "revision": "867600e62a+dirty",
    "digest": "dc43cec0b451562cec8f4a6b7d6c7f49e1634cb44c7d9a41e0cc6a2a2c5a4aab",
    "observed": "Another predecessor, another environment, or no predecessor carries nothing: pending stays recorded=false and the stored record keeps execution-1.",
    "evidence": [
      "~/.cache/kdev-control/runs/fix-unknown-env/backend/go-test.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/fix-unknown-env/backend/go-test.log": "b1d6b6a3750d59c92f2370b30c5372a56ef7f73ad44cd197e43613b2dfb0af13"
    },
    "verdict": "pass"
  },
  {
    "id": "resume-baseline",
    "attempt": 2,
    "revision": "6f5e97be63+dirty",
    "digest": "ef0805c2522c04403e1ca932dbb0d504098e28ca11dd6bed277ea966363ee5bf",
    "observed": "A resume classified retained carries the record to execution-2 with only execution_id changed, and API_URL stays changed:definition. In the desktop and phone warm-resume journeys the session's execution ID changes, the client sends a new pending request, and the backend answers recorded=true with the rotated key.",
    "evidence": [
      "~/.cache/kdev-control/runs/fix-unknown-env/review/backend/lifecycle.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/review/desktop/run.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/review/phone/run.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/fix-unknown-env/review/backend/lifecycle.log": "da7b555954526444f111a8fb6d98e82b64ae62fa3fa4bc93f0156d1d1f70be11",
      "~/.cache/kdev-control/runs/fix-unknown-env/review/desktop/run.log": "56faca8579e1eb3f64185f81a4c4055eb2ffc570c270b25ef7bc779e685bc40f",
      "~/.cache/kdev-control/runs/fix-unknown-env/review/phone/run.log": "827f3f5b6ba214f84d4646c054a30f96688a32a823e88061f7dff774f521392c"
    },
    "verdict": "pass",
    "resolution": "Review found that carrying on every resume with a matching predecessor reused a stale baseline after a reset recreated the environment under the same ID. Carry now requires a retained classification from the orchestrator, and the warm-resume E2E now proves a changed execution ID and a new recorded answer."
  },
  {
    "id": "resume-mismatch",
    "attempt": 2,
    "revision": "6f5e97be63+dirty",
    "digest": "ef0805c2522c04403e1ca932dbb0d504098e28ca11dd6bed277ea966363ee5bf",
    "observed": "Records from another predecessor or environment, a resume without a predecessor, and a resume with unknown provisioning are not carried; recorded=false and the stored record keeps execution-1.",
    "evidence": [
      "~/.cache/kdev-control/runs/fix-unknown-env/review/backend/lifecycle.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/fix-unknown-env/review/backend/lifecycle.log": "da7b555954526444f111a8fb6d98e82b64ae62fa3fa4bc93f0156d1d1f70be11"
    },
    "verdict": "pass",
    "resolution": "Review found that carrying on every resume with a matching predecessor reused a stale baseline after a reset recreated the environment under the same ID. Carry now requires a retained classification from the orchestrator, and the warm-resume E2E now proves a changed execution ID and a new recorded answer."
  },
  {
    "id": "resume-provisioned",
    "attempt": 1,
    "revision": "6f5e97be63+dirty",
    "digest": "ef0805c2522c04403e1ca932dbb0d504098e28ca11dd6bed277ea966363ee5bf",
    "observed": "A resume into a provisioned environment captures the current baseline (no pending keys); reverting the binding afterwards reports API_URL. prepareResumeRepositorySettings classifies a fresh materialization as provisioned and an attached environment as retained; an executor-type change reports no reuse.",
    "evidence": [
      "~/.cache/kdev-control/runs/fix-unknown-env/review/backend/lifecycle.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/review/backend/executor.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/fix-unknown-env/review/backend/lifecycle.log": "da7b555954526444f111a8fb6d98e82b64ae62fa3fa4bc93f0156d1d1f70be11",
      "~/.cache/kdev-control/runs/fix-unknown-env/review/backend/executor.log": "5c5420f087bdf1514115cde41572804149cf38917f98eaad09c88ce24f0f54a1"
    },
    "verdict": "pass"
  },
  {
    "id": "reset-fence",
    "attempt": 1,
    "revision": "6f5e97be63+dirty",
    "digest": "ef0805c2522c04403e1ca932dbb0d504098e28ca11dd6bed277ea966363ee5bf",
    "observed": "Claiming a reset deletes the launch record of the reset environment's session and keeps the other environment's record. The test failed with the delete disabled.",
    "evidence": [
      "~/.cache/kdev-control/runs/fix-unknown-env/review/backend/sqlite.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/review/backend/lint.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/fix-unknown-env/review/backend/sqlite.log": "379502edbbd294fae9b4fd030e85a8284cc220be544ecd058d134ba152d68dd9",
      "~/.cache/kdev-control/runs/fix-unknown-env/review/backend/lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "verdict": "pass"
  },
  {
    "id": "resume-baseline",
    "attempt": 3,
    "revision": "9edc32e4ce+dirty",
    "digest": "feebd08209f1772a460b17baff15116c5c1d52e54b10de4951c95e04f50416d7",
    "observed": "A retained resume still carries the record to the new execution with only execution_id changed and reports the changed key.",
    "evidence": [
      "~/.cache/kdev-control/runs/fix-unknown-env/qa/backend/lifecycle.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/qa/backend/lint.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/fix-unknown-env/qa/backend/lifecycle.log": "3487038ee4700a4d2cf4c90101016f8fc9281d41b13c676c2321900adfd37922",
      "~/.cache/kdev-control/runs/fix-unknown-env/qa/backend/lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "verdict": "pass",
    "resolution": "Test-instance QA found that opening a stopped session's page starts a workspace-only execution that replaced the registered execution ID and left the session untracked. That execution now carries the predecessor's record; all task scenarios were rerun on the new inputs."
  },
  {
    "id": "resume-mismatch",
    "attempt": 3,
    "revision": "9edc32e4ce+dirty",
    "digest": "feebd08209f1772a460b17baff15116c5c1d52e54b10de4951c95e04f50416d7",
    "observed": "Another predecessor, another environment, no predecessor, or unknown provisioning still carries nothing; recorded=false.",
    "evidence": [
      "~/.cache/kdev-control/runs/fix-unknown-env/qa/backend/lifecycle.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/qa/backend/lint.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/fix-unknown-env/qa/backend/lifecycle.log": "3487038ee4700a4d2cf4c90101016f8fc9281d41b13c676c2321900adfd37922",
      "~/.cache/kdev-control/runs/fix-unknown-env/qa/backend/lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "verdict": "pass",
    "resolution": "Test-instance QA found that opening a stopped session's page starts a workspace-only execution that replaced the registered execution ID and left the session untracked. That execution now carries the predecessor's record; all task scenarios were rerun on the new inputs."
  },
  {
    "id": "resume-provisioned",
    "attempt": 2,
    "revision": "9edc32e4ce+dirty",
    "digest": "feebd08209f1772a460b17baff15116c5c1d52e54b10de4951c95e04f50416d7",
    "observed": "A provisioned resume captures the current baseline and reports a later revert; the orchestrator classifies fresh materializations as provisioned and attached environments as retained.",
    "evidence": [
      "~/.cache/kdev-control/runs/fix-unknown-env/qa/backend/lifecycle.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/qa/backend/lint.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/qa/backend/executor.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/fix-unknown-env/qa/backend/lifecycle.log": "3487038ee4700a4d2cf4c90101016f8fc9281d41b13c676c2321900adfd37922",
      "~/.cache/kdev-control/runs/fix-unknown-env/qa/backend/lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "~/.cache/kdev-control/runs/fix-unknown-env/qa/backend/executor.log": "16152e4b2ee727f365002aee4ff7dde36bccde6759b8b9a61a08b169732dcc80"
    },
    "verdict": "pass",
    "resolution": "Test-instance QA found that opening a stopped session's page starts a workspace-only execution that replaced the registered execution ID and left the session untracked. That execution now carries the predecessor's record; all task scenarios were rerun on the new inputs."
  },
  {
    "id": "reset-fence",
    "attempt": 2,
    "revision": "9edc32e4ce+dirty",
    "digest": "feebd08209f1772a460b17baff15116c5c1d52e54b10de4951c95e04f50416d7",
    "observed": "Claiming a reset deletes the reset environment's launch records and keeps the other environment's. The -trimpath build hit the known cgo SIGSEGV in sqlite3_open_v2 (kept as sqlite-trimpath-sigsegv.log); the same tests pass without -trimpath.",
    "evidence": [
      "~/.cache/kdev-control/runs/fix-unknown-env/qa/backend/sqlite.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/qa/backend/sqlite-trimpath-sigsegv.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/qa/backend/lint.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/fix-unknown-env/qa/backend/sqlite.log": "ebd1ebb3ef55b8bc975c7000b37272f2376c8c70c218523899ac7d4db2a0dd7d",
      "~/.cache/kdev-control/runs/fix-unknown-env/qa/backend/sqlite-trimpath-sigsegv.log": "1880e4e0bf6fcee22a4e5b54460a18fd2ad5b79400a1e8e5b64974e2ffdf106b",
      "~/.cache/kdev-control/runs/fix-unknown-env/qa/backend/lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "verdict": "pass",
    "resolution": "Test-instance QA found that opening a stopped session's page starts a workspace-only execution that replaced the registered execution ID and left the session untracked. That execution now carries the predecessor's record; all task scenarios were rerun on the new inputs."
  },
  {
    "id": "workspace-carry",
    "attempt": 1,
    "revision": "9edc32e4ce+dirty",
    "digest": "feebd08209f1772a460b17baff15116c5c1d52e54b10de4951c95e04f50416d7",
    "observed": "TestWorkspaceExecutionCarriesBaselineFromPredecessor failed before the change and passes after it: the workspace-only execution carries the same-environment record from its predecessor, and records from another predecessor or environment are not carried. On the test instance, Stop then reopening the page kept the pending state, and a session launched from the phone sessions sheet reports current.",
    "evidence": [
      "~/.cache/kdev-control/runs/fix-unknown-env/qa/backend/lifecycle.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/qa/backend/handlers.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/qa/instance.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/fix-unknown-env/qa/backend/lifecycle.log": "3487038ee4700a4d2cf4c90101016f8fc9281d41b13c676c2321900adfd37922",
      "~/.cache/kdev-control/runs/fix-unknown-env/qa/backend/handlers.log": "89991228dd1c34350df16bca6c059ee1bfa95b45c708d962670e458ea5f77eed",
      "~/.cache/kdev-control/runs/fix-unknown-env/qa/instance.log": "ea9b41ab3f900296b89af298564be060f59c578cf2a8aa362f25781659f1b4bd"
    },
    "verdict": "pass"
  },
  {
    "id": "resume-baseline",
    "attempt": 4,
    "revision": "4429fea030+dirty",
    "digest": "c08fa1123d1365f78359a4e73ba5aa293b033bcfb71394c41080eeaa5c1e803f",
    "observed": "A reattached resume carries the record unchanged except execution_id; a replacement resume carries it with differences_only and still reports the changed slot key.",
    "evidence": [
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase/backend/lifecycle.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase/backend/lint.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase/backend/lifecycle.log": "1c5288de91a7d86eb3525831a695f94abaf28e5c0dcc9541c1b6758515232f39",
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase/backend/lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "verdict": "pass",
    "resolution": "Rebased onto upstream main, whose workspace-slot freshness change carries the baseline only for a reattached process and reports an unbound slot as unknown. A replacement resume and a reopened workspace now carry the baseline differences-only, the pending response marks untracked sessions explicitly, and all scenarios were rerun."
  },
  {
    "id": "resume-mismatch",
    "attempt": 4,
    "revision": "4429fea030+dirty",
    "digest": "c08fa1123d1365f78359a4e73ba5aa293b033bcfb71394c41080eeaa5c1e803f",
    "observed": "Records from another predecessor or environment are not carried; after a replacement resume, reverting the change returns recorded=false; a resume into a kept environment records no new baseline.",
    "evidence": [
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase/backend/lifecycle.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase/backend/lint.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase/backend/lifecycle.log": "1c5288de91a7d86eb3525831a695f94abaf28e5c0dcc9541c1b6758515232f39",
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase/backend/lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "verdict": "pass",
    "resolution": "Rebased onto upstream main, whose workspace-slot freshness change carries the baseline only for a reattached process and reports an unbound slot as unknown. A replacement resume and a reopened workspace now carry the baseline differences-only, the pending response marks untracked sessions explicitly, and all scenarios were rerun."
  },
  {
    "id": "resume-provisioned",
    "attempt": 3,
    "revision": "4429fea030+dirty",
    "digest": "c08fa1123d1365f78359a4e73ba5aa293b033bcfb71394c41080eeaa5c1e803f",
    "observed": "A resume into a provisioned environment captures the current baseline and reports a later revert; prepareResumeRepositorySettings marks a fresh materialization as provisioning and an attached environment as not.",
    "evidence": [
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase/backend/lifecycle.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase/backend/lint.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase/backend/handlers-executor.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase/backend/lifecycle.log": "1c5288de91a7d86eb3525831a695f94abaf28e5c0dcc9541c1b6758515232f39",
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase/backend/lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase/backend/handlers-executor.log": "81f4fbb076c67fc5a4f36374bdb9028d94b6bf09c4c977a1a4fc77ba6ba0b5c5"
    },
    "verdict": "pass",
    "resolution": "Rebased onto upstream main, whose workspace-slot freshness change carries the baseline only for a reattached process and reports an unbound slot as unknown. A replacement resume and a reopened workspace now carry the baseline differences-only, the pending response marks untracked sessions explicitly, and all scenarios were rerun."
  },
  {
    "id": "reset-fence",
    "attempt": 3,
    "revision": "4429fea030+dirty",
    "digest": "c08fa1123d1365f78359a4e73ba5aa293b033bcfb71394c41080eeaa5c1e803f",
    "observed": "Claiming a reset deletes the reset environment's launch records and keeps the other environment's.",
    "evidence": [
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase/backend/sqlite.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase/backend/lint.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase/backend/sqlite.log": "78ed7749316f8d45ef7a1d0e01aed63d16ae18c2dce6fcf19b3b18b4c2ca4f69",
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase/backend/lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "verdict": "pass",
    "resolution": "Rebased onto upstream main, whose workspace-slot freshness change carries the baseline only for a reattached process and reports an unbound slot as unknown. A replacement resume and a reopened workspace now carry the baseline differences-only, the pending response marks untracked sessions explicitly, and all scenarios were rerun."
  },
  {
    "id": "workspace-carry",
    "attempt": 2,
    "revision": "4429fea030+dirty",
    "digest": "c08fa1123d1365f78359a4e73ba5aa293b033bcfb71394c41080eeaa5c1e803f",
    "observed": "The workspace-only execution carries the matching record differences-only: the change is reported, reverting it returns recorded=false, and records from another predecessor or environment are not carried.",
    "evidence": [
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase/backend/lifecycle.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase/backend/lint.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase/backend/lifecycle.log": "1c5288de91a7d86eb3525831a695f94abaf28e5c0dcc9541c1b6758515232f39",
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase/backend/lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "verdict": "pass",
    "resolution": "Rebased onto upstream main, whose workspace-slot freshness change carries the baseline only for a reattached process and reports an unbound slot as unknown. A replacement resume and a reopened workspace now carry the baseline differences-only, the pending response marks untracked sessions explicitly, and all scenarios were rerun."
  },
  {
    "id": "untracked-signal",
    "attempt": 1,
    "revision": "4429fea030+dirty",
    "digest": "c08fa1123d1365f78359a4e73ba5aa293b033bcfb71394c41080eeaa5c1e803f",
    "observed": "The new tests failed to build before the change. A session with no record and a differences-only record without differences return untracked=true; an unbound slot returns recorded=false without untracked; the WebSocket response carries untracked.",
    "evidence": [
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase/backend/lifecycle.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase/backend/lint.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase/backend/handlers-executor.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase/backend/lifecycle.log": "1c5288de91a7d86eb3525831a695f94abaf28e5c0dcc9541c1b6758515232f39",
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase/backend/lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase/backend/handlers-executor.log": "81f4fbb076c67fc5a4f36374bdb9028d94b6bf09c4c977a1a4fc77ba6ba0b5c5"
    },
    "verdict": "pass"
  },
  {
    "id": "resume-baseline",
    "attempt": 5,
    "revision": "b801f6899c",
    "digest": "f76041fdca0b8b36eed1f017024328efe062479a8290a3cb598ac39db9d39c2a",
    "observed": "The matching record is carried to the resumed execution and the changed key is still reported; a replacement also sets differences_only.",
    "evidence": [
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase2/backend/lifecycle.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase2/backend/lint.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase2/backend/lifecycle.log": "8f36ed78cbc758794ca44d9bb6686e1b0aaac63ea0104b6f59cb129cff34c107",
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase2/backend/lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "verdict": "pass",
    "resolution": "Rebased onto newer upstream main (38849ea314). Conflicts were additive (locale keys, one struct field, one test helper); behavior is unchanged and all scenarios were rerun."
  },
  {
    "id": "resume-mismatch",
    "attempt": 5,
    "revision": "b801f6899c",
    "digest": "f76041fdca0b8b36eed1f017024328efe062479a8290a3cb598ac39db9d39c2a",
    "observed": "Records from another predecessor or environment are not carried, and a reverted difference on a replacement resume returns recorded=false.",
    "evidence": [
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase2/backend/lifecycle.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase2/backend/lint.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase2/backend/lifecycle.log": "8f36ed78cbc758794ca44d9bb6686e1b0aaac63ea0104b6f59cb129cff34c107",
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase2/backend/lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "verdict": "pass",
    "resolution": "Rebased onto newer upstream main (38849ea314). Conflicts were additive (locale keys, one struct field, one test helper); behavior is unchanged and all scenarios were rerun."
  },
  {
    "id": "resume-provisioned",
    "attempt": 4,
    "revision": "b801f6899c",
    "digest": "f76041fdca0b8b36eed1f017024328efe062479a8290a3cb598ac39db9d39c2a",
    "observed": "A resume into a provisioned environment captures the current baseline and reports a later revert; the orchestrator marks only a missing environment row as provisioned.",
    "evidence": [
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase2/backend/lifecycle.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase2/backend/handlers-executor.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase2/backend/lifecycle.log": "8f36ed78cbc758794ca44d9bb6686e1b0aaac63ea0104b6f59cb129cff34c107",
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase2/backend/handlers-executor.log": "6a8c33e2fc4fbaba6bc690f3f0974e90ae2a664fd0f7e8afc25e8c5efe016b9e"
    },
    "verdict": "pass",
    "resolution": "Rebased onto newer upstream main (38849ea314). Conflicts were additive (locale keys, one struct field, one test helper); behavior is unchanged and all scenarios were rerun."
  },
  {
    "id": "reset-fence",
    "attempt": 4,
    "revision": "b801f6899c",
    "digest": "f76041fdca0b8b36eed1f017024328efe062479a8290a3cb598ac39db9d39c2a",
    "observed": "Claiming a reset deletes the reset environment's launch records and keeps the other environment's.",
    "evidence": [
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase2/backend/sqlite.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase2/backend/lint.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase2/backend/sqlite.log": "5937c8446880a32fb1f46f6c559ace6135a3006acc219ca475bee78af59965d4",
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase2/backend/lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "verdict": "pass",
    "resolution": "Rebased onto newer upstream main (38849ea314). Conflicts were additive (locale keys, one struct field, one test helper); behavior is unchanged and all scenarios were rerun."
  },
  {
    "id": "workspace-carry",
    "attempt": 3,
    "revision": "b801f6899c",
    "digest": "f76041fdca0b8b36eed1f017024328efe062479a8290a3cb598ac39db9d39c2a",
    "observed": "A workspace-only execution reports the change from the carried record, and reverting it returns recorded=false.",
    "evidence": [
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase2/backend/lifecycle.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase2/backend/lint.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase2/backend/lifecycle.log": "8f36ed78cbc758794ca44d9bb6686e1b0aaac63ea0104b6f59cb129cff34c107",
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase2/backend/lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "verdict": "pass",
    "resolution": "Rebased onto newer upstream main (38849ea314). Conflicts were additive (locale keys, one struct field, one test helper); behavior is unchanged and all scenarios were rerun."
  },
  {
    "id": "untracked-signal",
    "attempt": 2,
    "revision": "b801f6899c",
    "digest": "f76041fdca0b8b36eed1f017024328efe062479a8290a3cb598ac39db9d39c2a",
    "observed": "untracked=true without a record and for a differences-only record without differences; an unbound slot leaves it unset.",
    "evidence": [
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase2/backend/lifecycle.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase2/backend/handlers-executor.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase2/backend/lifecycle.log": "8f36ed78cbc758794ca44d9bb6686e1b0aaac63ea0104b6f59cb129cff34c107",
      "~/.cache/kdev-control/runs/fix-unknown-env/rebase2/backend/handlers-executor.log": "6a8c33e2fc4fbaba6bc690f3f0974e90ae2a664fd0f7e8afc25e8c5efe016b9e"
    },
    "verdict": "pass",
    "resolution": "Rebased onto newer upstream main (38849ea314). Conflicts were additive (locale keys, one struct field, one test helper); behavior is unchanged and all scenarios were rerun."
  },
  {
    "id": "resume-baseline",
    "attempt": 6,
    "revision": "41fb7de894",
    "digest": "564d6640ed1206e6ab36482ba135f4c501f0d719b0f73c309c08471c9247289b",
    "observed": "The matching record is carried to the resumed execution and the changed key is still reported; a replacement also sets differences_only.",
    "evidence": [
      "~/.cache/kdev-control/runs/fix-unknown-env/revert/backend/lifecycle.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/revert/backend/lint.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/fix-unknown-env/revert/backend/lifecycle.log": "9fb5a2dc8e942b355e9eefb91d977764476104ced2631e6383faffa12324890d",
      "~/.cache/kdev-control/runs/fix-unknown-env/revert/backend/lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "verdict": "pass",
    "resolution": "Rebased onto newer upstream main (902f6d2ae4) without conflicts, and an untracked answer now clears the last known chat warning. All scenarios were rerun."
  },
  {
    "id": "resume-mismatch",
    "attempt": 6,
    "revision": "41fb7de894",
    "digest": "564d6640ed1206e6ab36482ba135f4c501f0d719b0f73c309c08471c9247289b",
    "observed": "Records from another predecessor or environment are not carried, and a reverted difference on a replacement resume returns recorded=false.",
    "evidence": [
      "~/.cache/kdev-control/runs/fix-unknown-env/revert/backend/lifecycle.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/revert/backend/lint.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/fix-unknown-env/revert/backend/lifecycle.log": "9fb5a2dc8e942b355e9eefb91d977764476104ced2631e6383faffa12324890d",
      "~/.cache/kdev-control/runs/fix-unknown-env/revert/backend/lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "verdict": "pass",
    "resolution": "Rebased onto newer upstream main (902f6d2ae4) without conflicts, and an untracked answer now clears the last known chat warning. All scenarios were rerun."
  },
  {
    "id": "resume-provisioned",
    "attempt": 5,
    "revision": "41fb7de894",
    "digest": "564d6640ed1206e6ab36482ba135f4c501f0d719b0f73c309c08471c9247289b",
    "observed": "A resume into a provisioned environment captures the current baseline and reports a later revert; the orchestrator marks only a missing environment row as provisioned.",
    "evidence": [
      "~/.cache/kdev-control/runs/fix-unknown-env/revert/backend/lifecycle.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/revert/backend/handlers-executor.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/fix-unknown-env/revert/backend/lifecycle.log": "9fb5a2dc8e942b355e9eefb91d977764476104ced2631e6383faffa12324890d",
      "~/.cache/kdev-control/runs/fix-unknown-env/revert/backend/handlers-executor.log": "bcea37e31b357daf1a5034937291ae6ad35563059d431826b82925fd49e0f854"
    },
    "verdict": "pass",
    "resolution": "Rebased onto newer upstream main (902f6d2ae4) without conflicts, and an untracked answer now clears the last known chat warning. All scenarios were rerun."
  },
  {
    "id": "reset-fence",
    "attempt": 5,
    "revision": "41fb7de894",
    "digest": "564d6640ed1206e6ab36482ba135f4c501f0d719b0f73c309c08471c9247289b",
    "observed": "Claiming a reset deletes the reset environment's launch records and keeps the other environment's.",
    "evidence": [
      "~/.cache/kdev-control/runs/fix-unknown-env/revert/backend/sqlite.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/revert/backend/lint.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/fix-unknown-env/revert/backend/sqlite.log": "b947fadc5b8556f7eb8f8effeab299482b3a66439a0e40bfa434e78f38ea31a2",
      "~/.cache/kdev-control/runs/fix-unknown-env/revert/backend/lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "verdict": "pass",
    "resolution": "Rebased onto newer upstream main (902f6d2ae4) without conflicts, and an untracked answer now clears the last known chat warning. All scenarios were rerun."
  },
  {
    "id": "workspace-carry",
    "attempt": 4,
    "revision": "41fb7de894",
    "digest": "564d6640ed1206e6ab36482ba135f4c501f0d719b0f73c309c08471c9247289b",
    "observed": "A workspace-only execution reports the change from the carried record, and reverting it returns recorded=false.",
    "evidence": [
      "~/.cache/kdev-control/runs/fix-unknown-env/revert/backend/lifecycle.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/revert/backend/lint.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/fix-unknown-env/revert/backend/lifecycle.log": "9fb5a2dc8e942b355e9eefb91d977764476104ced2631e6383faffa12324890d",
      "~/.cache/kdev-control/runs/fix-unknown-env/revert/backend/lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "verdict": "pass",
    "resolution": "Rebased onto newer upstream main (902f6d2ae4) without conflicts, and an untracked answer now clears the last known chat warning. All scenarios were rerun."
  },
  {
    "id": "untracked-signal",
    "attempt": 3,
    "revision": "41fb7de894",
    "digest": "564d6640ed1206e6ab36482ba135f4c501f0d719b0f73c309c08471c9247289b",
    "observed": "untracked=true without a record and for a differences-only record without differences; an unbound slot leaves it unset.",
    "evidence": [
      "~/.cache/kdev-control/runs/fix-unknown-env/revert/backend/lifecycle.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/revert/backend/handlers-executor.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/fix-unknown-env/revert/backend/lifecycle.log": "9fb5a2dc8e942b355e9eefb91d977764476104ced2631e6383faffa12324890d",
      "~/.cache/kdev-control/runs/fix-unknown-env/revert/backend/handlers-executor.log": "bcea37e31b357daf1a5034937291ae6ad35563059d431826b82925fd49e0f854"
    },
    "verdict": "pass",
    "resolution": "Rebased onto newer upstream main (902f6d2ae4) without conflicts, and an untracked answer now clears the last known chat warning. All scenarios were rerun."
  },
  {
    "id": "resume-baseline",
    "attempt": 7,
    "revision": "f160a9b7e9",
    "digest": "88410ab51708d94f5d8f8cb4198fdee90561f5bd83d83207741a3ecc07463fa7",
    "observed": "The matching record is carried to the resumed execution and the changed key is still reported; a replacement also sets differences_only and its version.",
    "evidence": [
      "~/.cache/kdev-control/runs/fix-unknown-env/fixup/backend/lifecycle.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/fixup/backend/lint.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/fix-unknown-env/fixup/backend/lifecycle.log": "1e2f0bbc394aa67f7d92cb86c6e9b083ffbab68a11e2ba4700203b8b57d694c7",
      "~/.cache/kdev-control/runs/fix-unknown-env/fixup/backend/lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "verdict": "pass",
    "resolution": "PR review fixes changed reset, Sandbox resume and record handling. All scenarios were rerun on the fixed code."
  },
  {
    "id": "resume-mismatch",
    "attempt": 7,
    "revision": "f160a9b7e9",
    "digest": "88410ab51708d94f5d8f8cb4198fdee90561f5bd83d83207741a3ecc07463fa7",
    "observed": "Records from another predecessor or environment are not carried, and a reverted difference on a replacement resume returns recorded=false.",
    "evidence": [
      "~/.cache/kdev-control/runs/fix-unknown-env/fixup/backend/lifecycle.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/fixup/backend/lint.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/fix-unknown-env/fixup/backend/lifecycle.log": "1e2f0bbc394aa67f7d92cb86c6e9b083ffbab68a11e2ba4700203b8b57d694c7",
      "~/.cache/kdev-control/runs/fix-unknown-env/fixup/backend/lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "verdict": "pass",
    "resolution": "PR review fixes changed reset, Sandbox resume and record handling. All scenarios were rerun on the fixed code."
  },
  {
    "id": "resume-provisioned",
    "attempt": 6,
    "revision": "f160a9b7e9",
    "digest": "88410ab51708d94f5d8f8cb4198fdee90561f5bd83d83207741a3ecc07463fa7",
    "observed": "A resume into a provisioned environment captures the current baseline and reports a later revert; the orchestrator marks only a missing environment row as provisioned.",
    "evidence": [
      "~/.cache/kdev-control/runs/fix-unknown-env/fixup/backend/lifecycle.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/fixup/backend/handlers-executor.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/fix-unknown-env/fixup/backend/lifecycle.log": "1e2f0bbc394aa67f7d92cb86c6e9b083ffbab68a11e2ba4700203b8b57d694c7",
      "~/.cache/kdev-control/runs/fix-unknown-env/fixup/backend/handlers-executor.log": "db8de70c5591092f37f1129b088528ccacf279ca789d086ea0c9fa0255e54da9"
    },
    "verdict": "pass",
    "resolution": "PR review fixes changed reset, Sandbox resume and record handling. All scenarios were rerun on the fixed code."
  },
  {
    "id": "reset-fence",
    "attempt": 6,
    "revision": "f160a9b7e9",
    "digest": "88410ab51708d94f5d8f8cb4198fdee90561f5bd83d83207741a3ecc07463fa7",
    "observed": "Claiming keeps every launch record; clearing removes only the reset environment. The service clears before release after a successful Sandbox reset and not after a failed one.",
    "evidence": [
      "~/.cache/kdev-control/runs/fix-unknown-env/fixup/backend/sqlite.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/fixup/backend/service.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/fixup/backend/lint.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/fix-unknown-env/fixup/backend/sqlite.log": "4f8cfc1c9f6ec2091b61f50063954a8f299fa18bfb906896e57bed5afdd17034",
      "~/.cache/kdev-control/runs/fix-unknown-env/fixup/backend/service.log": "ec36c757c1936861f5ec5cdb5d85e86ca5b511d310ea49754dd11de18a9e4931",
      "~/.cache/kdev-control/runs/fix-unknown-env/fixup/backend/lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "verdict": "pass",
    "resolution": "PR review fixes changed reset, Sandbox resume and record handling. All scenarios were rerun on the fixed code."
  },
  {
    "id": "sandbox-reprovision",
    "attempt": 1,
    "revision": "f160a9b7e9",
    "digest": "88410ab51708d94f5d8f8cb4198fdee90561f5bd83d83207741a3ecc07463fa7",
    "observed": "A resume on a replacement Pod records a current baseline without an earlier record, and a later resume on the same Pod still reports the changed key. Only the Pod replacement reports a provisioned environment.",
    "evidence": [
      "~/.cache/kdev-control/runs/fix-unknown-env/fixup/backend/lifecycle.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/fixup/backend/lint.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/fix-unknown-env/fixup/backend/lifecycle.log": "1e2f0bbc394aa67f7d92cb86c6e9b083ffbab68a11e2ba4700203b8b57d694c7",
      "~/.cache/kdev-control/runs/fix-unknown-env/fixup/backend/lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "verdict": "pass"
  },
  {
    "id": "record-guards",
    "attempt": 1,
    "revision": "f160a9b7e9",
    "digest": "88410ab51708d94f5d8f8cb4198fdee90561f5bd83d83207741a3ecc07463fa7",
    "observed": "The earlier record version rejects a differences-only record, and an execution replaced during the check answers neither recorded nor untracked. Both tests failed before the fix.",
    "evidence": [
      "~/.cache/kdev-control/runs/fix-unknown-env/fixup/backend/lifecycle.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/fixup/backend/lint.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/fix-unknown-env/fixup/backend/lifecycle.log": "1e2f0bbc394aa67f7d92cb86c6e9b083ffbab68a11e2ba4700203b8b57d694c7",
      "~/.cache/kdev-control/runs/fix-unknown-env/fixup/backend/lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "verdict": "pass"
  },
  {
    "id": "workspace-carry",
    "attempt": 5,
    "revision": "f160a9b7e9",
    "digest": "88410ab51708d94f5d8f8cb4198fdee90561f5bd83d83207741a3ecc07463fa7",
    "observed": "A workspace-only execution reports the change from the carried record, and reverting it returns recorded=false.",
    "evidence": [
      "~/.cache/kdev-control/runs/fix-unknown-env/fixup/backend/lifecycle.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/fixup/backend/lint.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/fix-unknown-env/fixup/backend/lifecycle.log": "1e2f0bbc394aa67f7d92cb86c6e9b083ffbab68a11e2ba4700203b8b57d694c7",
      "~/.cache/kdev-control/runs/fix-unknown-env/fixup/backend/lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "verdict": "pass",
    "resolution": "PR review fixes changed reset, Sandbox resume and record handling. All scenarios were rerun on the fixed code."
  },
  {
    "id": "untracked-signal",
    "attempt": 4,
    "revision": "f160a9b7e9",
    "digest": "88410ab51708d94f5d8f8cb4198fdee90561f5bd83d83207741a3ecc07463fa7",
    "observed": "untracked=true without a record and for a differences-only record without differences; an unbound slot leaves it unset.",
    "evidence": [
      "~/.cache/kdev-control/runs/fix-unknown-env/fixup/backend/lifecycle.log",
      "~/.cache/kdev-control/runs/fix-unknown-env/fixup/backend/handlers-executor.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/fix-unknown-env/fixup/backend/lifecycle.log": "1e2f0bbc394aa67f7d92cb86c6e9b083ffbab68a11e2ba4700203b8b57d694c7",
      "~/.cache/kdev-control/runs/fix-unknown-env/fixup/backend/handlers-executor.log": "db8de70c5591092f37f1129b088528ccacf279ca789d086ea0c9fa0255e54da9"
    },
    "verdict": "pass",
    "resolution": "PR review fixes changed reset, Sandbox resume and record handling. All scenarios were rerun on the fixed code."
  }
]
```
