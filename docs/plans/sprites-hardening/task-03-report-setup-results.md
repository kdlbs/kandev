---
id: "03-report-setup-results"
specification_version: 1
title: "Report setup results correctly"
status: done
wave: 2
depends_on: []
finishes_after:
  - "01-deliver-as-file"
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-ENVIRONMENT-RECOVERY-001
  - REQ-EXECUTORS-ENVIRONMENT-RECOVERY-002
  - REQ-EXECUTORS-SPRITE-RUNTIME-001
acceptance_criteria:
  - AC-EXECUTORS-ENVIRONMENT-RECOVERY-001.2
  - AC-EXECUTORS-ENVIRONMENT-RECOVERY-001.8
  - AC-EXECUTORS-ENVIRONMENT-RECOVERY-002.3
  - AC-EXECUTORS-ENVIRONMENT-RECOVERY-002.4
  - AC-EXECUTORS-ENVIRONMENT-RECOVERY-002.9
  - AC-EXECUTORS-SPRITE-RUNTIME-001.11
system_design:
  - ../../specs/executors/system-design/environment-failure-recovery.md
  - ../../specs/executors/system-design/sprite-runtime.md
---

# Task 03: Report setup results correctly

## Summary

A stopped launch names what failed and how long it ran. A failed credential setup script
shows a warning. Today these read `sprite command failed`, 2 ms and a completed step.

## In scope

- Wrap the earlier error in the not-stopped error, and give the required-steps failure a type that Sprites formatting recognizes.
- Add the provider's error code to the HTTP status error. Log the status, code and request ID.
- Set `Warning` and `WarningDetail` on the credentials step when a setup script fails.
- Set the duration of a stopped launch from `recorder.preparationStartedAt`.

## Out of scope

- UI changes. The existing error block and step list show the new values.
- Provider messages and response bodies, which stay hidden.

## Acceptance

- The error states that the stop was not confirmed and includes the earlier safe cause; a required-steps failure keeps its exit status or timeout.
- No provider message, script text, script output or credential appears in the error, the warning or the log.
- The duration of a stopped launch covers the whole preparation.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_operations.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_transfer.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_credentials.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_credentials_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/prepare_output.go",
    "apps/backend/internal/agent/runtime/lifecycle/script_runner.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_launch.go",
    "apps/backend/internal/agent/runtime/lifecycle/prepare_output_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/script_runner_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_prepare_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_transport_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_launch_prepare_events_test.go"
  ],
  "scenarios": [
    {
      "id": "stopped-launch-cause",
      "ac": [
        "AC-EXECUTORS-ENVIRONMENT-RECOVERY-001.2",
        "AC-EXECUTORS-ENVIRONMENT-RECOVERY-002.3",
        "AC-EXECUTORS-ENVIRONMENT-RECOVERY-002.4"
      ],
      "owner": "03-report-setup-results",
      "setup": "a rejected command with HTTP 400 invalid_argv and a private message, then a failed confirm; separately, required steps that exit 1 and that time out",
      "action": "format each failure with prepareScriptFailureError",
      "expected": "the texts name HTTP 400 and invalid_argv, exit status 1, and the timeout; none contains the private message",
      "check": "TestPrepareScriptFailureKeepsFirstCause",
      "surfaces": []
    },
    {
      "id": "unconfirmed-stop-still-blocks",
      "ac": [
        "AC-EXECUTORS-ENVIRONMENT-RECOVERY-001.8"
      ],
      "owner": "03-report-setup-results",
      "setup": "a script that exits 7 and a confirm command that fails with a secret in its message",
      "action": "run the script with confirmation and format the result",
      "expected": "the error still matches errEnvironmentScriptNotStopped, hides the secret, and is not reported as a plain exit status 7",
      "check": "TestScriptRunnerUnconfirmedStopsBlockRecovery and TestPrepareScriptFailureKeepsFirstCause",
      "surfaces": []
    },
    {
      "id": "credential-setup-warning",
      "ac": [
        "AC-EXECUTORS-SPRITE-RUNTIME-001.11"
      ],
      "owner": "03-report-setup-results",
      "setup": "a credential setup script that prints a secret and exits 1",
      "action": "run the credentials step",
      "expected": "the step is completed with a warning that names the provider and exit status 1; the secret is in neither the step nor the log; the launch continues",
      "check": "TestSpritesCredentialSetupFailureShowsWarning",
      "surfaces": []
    },
    {
      "id": "stopped-launch-duration",
      "ac": [
        "AC-EXECUTORS-ENVIRONMENT-RECOVERY-002.9"
      ],
      "owner": "03-report-setup-results",
      "setup": "a launch whose preparation started 8 seconds ago and that stops with an error and a 2 ms rollback result",
      "action": "publish the completed preparation",
      "expected": "the event and the stored result have a duration of at least 8 seconds",
      "check": "TestLaunchPrepareCompletionProjectsSpriteControllerFailure",
      "surfaces": []
    }
  ]
}
```

## Verification

Nightly backend lint checks that the Sprites command runner has no unused result helpers.

The most likely failure is that wrapping the earlier exit error makes `spriteExitStatus`
find it and hide the unconfirmed stop. The second scenario exposes it.

```bash
(cd apps/backend && go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestPrepareScriptFailure|TestPrepareFailure|TestScriptRunner|TestSpritesCredentialSetup|TestSpritesV1CommandErrors|TestSpritesRestrictedExec|TestLaunchPrepareCompletion|TestExecutionPrepareCompletion|TestSSH.*(TaskDir|Prepare|Marker))' -count=1 -timeout=300s)
```

## Files likely touched

- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites_operations.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites_transfer.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites_credentials.go`
- `apps/backend/internal/agent/runtime/lifecycle/prepare_output.go`
- `apps/backend/internal/agent/runtime/lifecycle/script_runner.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_launch.go`
- `apps/backend/internal/agent/runtime/lifecycle/prepare_output_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/script_runner_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites_transport_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_launch_prepare_events_test.go`

## Dependencies

Start after the code of task 01 is complete. Close this task only after task 01 closes.

Task 01, which changes the same functions and adds the "never started" result.

## Risks

- SSH and Kubernetes also match `errEnvironmentScriptNotStopped`. Keep `errors.Is` working, and let only the Sprites formatter print a cause, after `safeSpriteCommandError`.
- Accept a provider code only when it is a short lowercase identifier.

## Parallelism

`sequential`

## Inputs

- [Script termination](../../specs/executors/system-design/environment-failure-recovery.md#script-termination) and [Observability](../../specs/executors/system-design/environment-failure-recovery.md#observability)
- `script_runner.go`: `runScriptWithConfirmation` discards the first error; `runScriptWithRequiredInvocations` creates the required-steps error.
- `prepare_output.go`: `prepareScriptFailureError` and `spriteExitStatus`.
- `executor_sprites_transfer.go`: `safeSpriteCommandError` and `spriteCommandHTTPStatusError`.
- `executor_sprites_credentials.go:125`: the failure branch that logs output.
- `manager_launch.go:2235` `publishLaunchPrepareCompleted`; `mergePreparationAttemptResult` already computes the duration for success.

## Results

```json
[
  {
    "id": "stopped-launch-cause",
    "attempt": 1,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "ca9cc7acb6920401e48d89cc564aef3f8d37f5c9d0744ed2eafe10e6888d3c50",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestPrepareScriptFailure|TestPrepareFailure|TestScriptRunner|TestSpritesCredentialSetup|TestSpritesV1CommandErrors|TestSpritesRestrictedExec|TestLaunchPrepareCompletion|TestExecutionPrepareCompletion|TestSSH.*(TaskDir|Prepare|Marker))' -count=1 -timeout=180s",
    "observed": "The broad filter hit the 180s deadline while running TestScriptRunnerShellContracts; this attempt did not finish.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task03-broad-timeout.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task03-broad-timeout.md": "674b928736604091fe0f0d8964c547cddb6227c134c1a78b0d23ad1937dee2dd"
    },
    "verdict": "fail"
  },
  {
    "id": "stopped-launch-cause",
    "attempt": 2,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "ca9cc7acb6920401e48d89cc564aef3f8d37f5c9d0744ed2eafe10e6888d3c50",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestPrepareScriptFailure|TestPrepareFailure|TestScriptRunner|TestSpritesCredentialSetup|TestSpritesV1CommandErrors|TestSpritesRestrictedExec|TestLaunchPrepareCompletion|TestExecutionPrepareCompletion|TestSSH.*(TaskDir|Prepare|Marker))' -count=1 -timeout=300s",
    "observed": "Passed; the original safe cause is retained for the stopped prepare script.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task03-setup-results.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task03-setup-results.md": "c4a0750897f20bbd524ac455f030dde76246298a2141658840ae21b6f3171e39"
    },
    "verdict": "pass",
    "resolution": "The exact broad filter exceeded 180s in the shell contract matrix. The matrix passed alone in 91.010s, and this same filter passed with a 300s timeout in 198.479s."
  },
  {
    "id": "unconfirmed-stop-still-blocks",
    "attempt": 1,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "ca9cc7acb6920401e48d89cc564aef3f8d37f5c9d0744ed2eafe10e6888d3c50",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestPrepareScriptFailure|TestPrepareFailure|TestScriptRunner|TestSpritesCredentialSetup|TestSpritesV1CommandErrors|TestSpritesRestrictedExec|TestLaunchPrepareCompletion|TestExecutionPrepareCompletion|TestSSH.*(TaskDir|Prepare|Marker))' -count=1 -timeout=180s",
    "observed": "The broad filter hit the 180s deadline while running TestScriptRunnerShellContracts; this attempt did not finish.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task03-broad-timeout.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task03-broad-timeout.md": "674b928736604091fe0f0d8964c547cddb6227c134c1a78b0d23ad1937dee2dd"
    },
    "verdict": "fail"
  },
  {
    "id": "unconfirmed-stop-still-blocks",
    "attempt": 2,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "ca9cc7acb6920401e48d89cc564aef3f8d37f5c9d0744ed2eafe10e6888d3c50",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestPrepareScriptFailure|TestPrepareFailure|TestScriptRunner|TestSpritesCredentialSetup|TestSpritesV1CommandErrors|TestSpritesRestrictedExec|TestLaunchPrepareCompletion|TestExecutionPrepareCompletion|TestSSH.*(TaskDir|Prepare|Marker))' -count=1 -timeout=300s",
    "observed": "Passed; an unconfirmed stop remains an error while preserving the original script exit status.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task03-setup-results.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task03-setup-results.md": "c4a0750897f20bbd524ac455f030dde76246298a2141658840ae21b6f3171e39"
    },
    "verdict": "pass",
    "resolution": "The broad filter exceeded 180s in the shell contract matrix. That matrix passed alone in 91.010s; this filter passed with 300s in 198.479s."
  },
  {
    "id": "credential-setup-warning",
    "attempt": 1,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "ca9cc7acb6920401e48d89cc564aef3f8d37f5c9d0744ed2eafe10e6888d3c50",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestPrepareScriptFailure|TestPrepareFailure|TestScriptRunner|TestSpritesCredentialSetup|TestSpritesV1CommandErrors|TestSpritesRestrictedExec|TestLaunchPrepareCompletion|TestExecutionPrepareCompletion|TestSSH.*(TaskDir|Prepare|Marker))' -count=1 -timeout=180s",
    "observed": "The broad filter hit the 180s deadline while running TestScriptRunnerShellContracts; this attempt did not finish.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task03-broad-timeout.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task03-broad-timeout.md": "674b928736604091fe0f0d8964c547cddb6227c134c1a78b0d23ad1937dee2dd"
    },
    "verdict": "fail"
  },
  {
    "id": "credential-setup-warning",
    "attempt": 2,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "ca9cc7acb6920401e48d89cc564aef3f8d37f5c9d0744ed2eafe10e6888d3c50",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestPrepareScriptFailure|TestPrepareFailure|TestScriptRunner|TestSpritesCredentialSetup|TestSpritesV1CommandErrors|TestSpritesRestrictedExec|TestLaunchPrepareCompletion|TestExecutionPrepareCompletion|TestSSH.*(TaskDir|Prepare|Marker))' -count=1 -timeout=300s",
    "observed": "Passed; failed credential setup emits a warning and omits the private provider response.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task03-setup-results.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task03-setup-results.md": "c4a0750897f20bbd524ac455f030dde76246298a2141658840ae21b6f3171e39"
    },
    "verdict": "pass",
    "resolution": "The broad filter exceeded 180s in the shell contract matrix. That matrix passed alone in 91.010s; this filter passed with 300s in 198.479s."
  },
  {
    "id": "stopped-launch-duration",
    "attempt": 1,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "ca9cc7acb6920401e48d89cc564aef3f8d37f5c9d0744ed2eafe10e6888d3c50",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestPrepareScriptFailure|TestPrepareFailure|TestScriptRunner|TestSpritesCredentialSetup|TestSpritesV1CommandErrors|TestSpritesRestrictedExec|TestLaunchPrepareCompletion|TestExecutionPrepareCompletion|TestSSH.*(TaskDir|Prepare|Marker))' -count=1 -timeout=180s",
    "observed": "The broad filter hit the 180s deadline while running TestScriptRunnerShellContracts; this attempt did not finish.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task03-broad-timeout.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task03-broad-timeout.md": "674b928736604091fe0f0d8964c547cddb6227c134c1a78b0d23ad1937dee2dd"
    },
    "verdict": "fail"
  },
  {
    "id": "stopped-launch-duration",
    "attempt": 2,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "ca9cc7acb6920401e48d89cc564aef3f8d37f5c9d0744ed2eafe10e6888d3c50",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestPrepareScriptFailure|TestPrepareFailure|TestScriptRunner|TestSpritesCredentialSetup|TestSpritesV1CommandErrors|TestSpritesRestrictedExec|TestLaunchPrepareCompletion|TestExecutionPrepareCompletion|TestSSH.*(TaskDir|Prepare|Marker))' -count=1 -timeout=300s",
    "observed": "Passed; the failed launch duration includes the full preparation attempt.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task03-setup-results.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task03-setup-results.md": "c4a0750897f20bbd524ac455f030dde76246298a2141658840ae21b6f3171e39"
    },
    "verdict": "pass",
    "resolution": "The broad filter exceeded 180s in the shell contract matrix. That matrix passed alone in 91.010s; this filter passed with 300s in 198.479s."
  },
  {
    "id": "stopped-launch-cause",
    "attempt": 3,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "952fbc688a237af1c8b7f375350514a0c27f731fe45524c9dcd2b6d602de6cfc",
    "command": "go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestPrepareScriptFailure|TestPrepareFailure|TestScriptRunner|TestSpritesCredentialSetup|TestSpritesV1CommandErrors|TestSpritesRestrictedExec|TestLaunchPrepareCompletion|TestExecutionPrepareCompletion|TestSSH.*(TaskDir|Prepare|Marker))' -count=1 -timeout=300s",
    "observed": "Passed in 205.748s; the safe initial failure cause is retained for a stopped prepare script.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task03-setup-results-current.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task03-setup-results-current.md": "b4efae479fcd197a82e18b08e5a1bc3946153fbe2fc235a9b9ac9a96c6368c2c"
    },
    "verdict": "pass",
    "resolution": "Refreshed the current input digest with a fresh 300s run of the broad focused lifecycle filter."
  },
  {
    "id": "unconfirmed-stop-still-blocks",
    "attempt": 3,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "952fbc688a237af1c8b7f375350514a0c27f731fe45524c9dcd2b6d602de6cfc",
    "command": "go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestPrepareScriptFailure|TestPrepareFailure|TestScriptRunner|TestSpritesCredentialSetup|TestSpritesV1CommandErrors|TestSpritesRestrictedExec|TestLaunchPrepareCompletion|TestExecutionPrepareCompletion|TestSSH.*(TaskDir|Prepare|Marker))' -count=1 -timeout=300s",
    "observed": "Passed; an unconfirmed stop remains an error while preserving the original script exit status.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task03-setup-results-current.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task03-setup-results-current.md": "b4efae479fcd197a82e18b08e5a1bc3946153fbe2fc235a9b9ac9a96c6368c2c"
    },
    "verdict": "pass",
    "resolution": "Refreshed the current input digest with a fresh 300s run of the broad focused lifecycle filter."
  },
  {
    "id": "credential-setup-warning",
    "attempt": 3,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "952fbc688a237af1c8b7f375350514a0c27f731fe45524c9dcd2b6d602de6cfc",
    "command": "go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestPrepareScriptFailure|TestPrepareFailure|TestScriptRunner|TestSpritesCredentialSetup|TestSpritesV1CommandErrors|TestSpritesRestrictedExec|TestLaunchPrepareCompletion|TestExecutionPrepareCompletion|TestSSH.*(TaskDir|Prepare|Marker))' -count=1 -timeout=300s",
    "observed": "Passed; failed credential setup emits a warning and omits the private provider response.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task03-setup-results-current.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task03-setup-results-current.md": "b4efae479fcd197a82e18b08e5a1bc3946153fbe2fc235a9b9ac9a96c6368c2c"
    },
    "verdict": "pass",
    "resolution": "Refreshed the current input digest with a fresh 300s run of the broad focused lifecycle filter."
  },
  {
    "id": "stopped-launch-duration",
    "attempt": 3,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "952fbc688a237af1c8b7f375350514a0c27f731fe45524c9dcd2b6d602de6cfc",
    "command": "go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestPrepareScriptFailure|TestPrepareFailure|TestScriptRunner|TestSpritesCredentialSetup|TestSpritesV1CommandErrors|TestSpritesRestrictedExec|TestLaunchPrepareCompletion|TestExecutionPrepareCompletion|TestSSH.*(TaskDir|Prepare|Marker))' -count=1 -timeout=300s",
    "observed": "Passed; the failed launch duration includes the full preparation attempt.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task03-setup-results-current.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task03-setup-results-current.md": "b4efae479fcd197a82e18b08e5a1bc3946153fbe2fc235a9b9ac9a96c6368c2c"
    },
    "verdict": "pass",
    "resolution": "The earlier 180s filter timed out; this fresh current-input run completed within 300s and refreshes the current input digest."
  },
  {
    "id": "stopped-launch-cause",
    "attempt": 4,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "205b59892ef35cc881b27ada9b081037e8f9ec0f612a532f28ffc4d0b0b6aaef",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestPrepareScriptFailure|TestPrepareFailure|TestScriptRunner|TestSpritesCredentialSetup|TestSpritesV1CommandErrors|TestSpritesRestrictedExec|TestLaunchPrepareCompletion|TestExecutionPrepareCompletion|TestSSH.*(TaskDir|Prepare|Marker))' -count=1 -timeout=300s",
    "observed": "Passed in 202.111s; first safe prepare failure cause was retained and secrets were redacted.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task03-setup-results-current.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task03-setup-results-current.md": "1bfaba3ff8039a032451b88b7eb4c4ce2071fef49f24a4656ce9271b9d58ac22"
    },
    "verdict": "pass",
    "resolution": "Repeated the broad filter after the transport test fixture changed; kept its documented 300s timeout because the suite takes about 200s."
  },
  {
    "id": "unconfirmed-stop-still-blocks",
    "attempt": 4,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "205b59892ef35cc881b27ada9b081037e8f9ec0f612a532f28ffc4d0b0b6aaef",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestPrepareScriptFailure|TestPrepareFailure|TestScriptRunner|TestSpritesCredentialSetup|TestSpritesV1CommandErrors|TestSpritesRestrictedExec|TestLaunchPrepareCompletion|TestExecutionPrepareCompletion|TestSSH.*(TaskDir|Prepare|Marker))' -count=1 -timeout=300s",
    "observed": "Passed in 202.111s; an unconfirmed stop still blocks recovery and does not become a plain exit status.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task03-setup-results-current.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task03-setup-results-current.md": "1bfaba3ff8039a032451b88b7eb4c4ce2071fef49f24a4656ce9271b9d58ac22"
    },
    "verdict": "pass",
    "resolution": "Repeated the broad filter after the transport test fixture changed; kept its documented 300s timeout because the suite takes about 200s."
  },
  {
    "id": "credential-setup-warning",
    "attempt": 4,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "205b59892ef35cc881b27ada9b081037e8f9ec0f612a532f28ffc4d0b0b6aaef",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestPrepareScriptFailure|TestPrepareFailure|TestScriptRunner|TestSpritesCredentialSetup|TestSpritesV1CommandErrors|TestSpritesRestrictedExec|TestLaunchPrepareCompletion|TestExecutionPrepareCompletion|TestSSH.*(TaskDir|Prepare|Marker))' -count=1 -timeout=300s",
    "observed": "Passed in 202.111s; credential setup failure published a safe warning while the launch continued.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task03-setup-results-current.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task03-setup-results-current.md": "1bfaba3ff8039a032451b88b7eb4c4ce2071fef49f24a4656ce9271b9d58ac22"
    },
    "verdict": "pass",
    "resolution": "Repeated the broad filter after the transport test fixture changed; kept its documented 300s timeout because the suite takes about 200s."
  },
  {
    "id": "stopped-launch-duration",
    "attempt": 4,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "205b59892ef35cc881b27ada9b081037e8f9ec0f612a532f28ffc4d0b0b6aaef",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestPrepareScriptFailure|TestPrepareFailure|TestScriptRunner|TestSpritesCredentialSetup|TestSpritesV1CommandErrors|TestSpritesRestrictedExec|TestLaunchPrepareCompletion|TestExecutionPrepareCompletion|TestSSH.*(TaskDir|Prepare|Marker))' -count=1 -timeout=300s",
    "observed": "Passed in 202.111s; the stopped launch kept the actual preparation duration rather than its short rollback duration.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task03-setup-results-current.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task03-setup-results-current.md": "1bfaba3ff8039a032451b88b7eb4c4ce2071fef49f24a4656ce9271b9d58ac22"
    },
    "verdict": "pass",
    "resolution": "Repeated the broad filter after the transport test fixture changed; kept its documented 300s timeout because the suite takes about 200s."
  },
  {
    "id": "stopped-launch-cause",
    "attempt": 5,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "fac77e24753526a794ee41bdb154383c4906e304f15a828461dc4f6f75906a53",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestPrepareScriptFailure|TestPrepareFailure|TestScriptRunner|TestSpritesCredentialSetup|TestSpritesV1CommandErrors|TestSpritesRestrictedExec|TestLaunchPrepareCompletion|TestExecutionPrepareCompletion|TestSSH.*(TaskDir|Prepare|Marker))' -count=1 -timeout=300s",
    "observed": "Passed in 202.111s; first safe prepare failure cause was retained and secrets were redacted.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task03-setup-results-current.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task03-setup-results-current.md": "1bfaba3ff8039a032451b88b7eb4c4ce2071fef49f24a4656ce9271b9d58ac22"
    },
    "verdict": "pass",
    "resolution": "Reused the prior passing evidence after confirming the work-order review-gate and deferred-check metadata changed but no checked code or test input changed; this receipt refresh did not rerun the command."
  },
  {
    "id": "unconfirmed-stop-still-blocks",
    "attempt": 5,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "fac77e24753526a794ee41bdb154383c4906e304f15a828461dc4f6f75906a53",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestPrepareScriptFailure|TestPrepareFailure|TestScriptRunner|TestSpritesCredentialSetup|TestSpritesV1CommandErrors|TestSpritesRestrictedExec|TestLaunchPrepareCompletion|TestExecutionPrepareCompletion|TestSSH.*(TaskDir|Prepare|Marker))' -count=1 -timeout=300s",
    "observed": "Passed in 202.111s; an unconfirmed stop still blocks recovery and does not become a plain exit status.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task03-setup-results-current.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task03-setup-results-current.md": "1bfaba3ff8039a032451b88b7eb4c4ce2071fef49f24a4656ce9271b9d58ac22"
    },
    "verdict": "pass",
    "resolution": "Reused the prior passing evidence after confirming the work-order review-gate and deferred-check metadata changed but no checked code or test input changed; this receipt refresh did not rerun the command."
  },
  {
    "id": "credential-setup-warning",
    "attempt": 5,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "fac77e24753526a794ee41bdb154383c4906e304f15a828461dc4f6f75906a53",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestPrepareScriptFailure|TestPrepareFailure|TestScriptRunner|TestSpritesCredentialSetup|TestSpritesV1CommandErrors|TestSpritesRestrictedExec|TestLaunchPrepareCompletion|TestExecutionPrepareCompletion|TestSSH.*(TaskDir|Prepare|Marker))' -count=1 -timeout=300s",
    "observed": "Passed in 202.111s; credential setup failure published a safe warning while the launch continued.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task03-setup-results-current.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task03-setup-results-current.md": "1bfaba3ff8039a032451b88b7eb4c4ce2071fef49f24a4656ce9271b9d58ac22"
    },
    "verdict": "pass",
    "resolution": "Reused the prior passing evidence after confirming the work-order review-gate and deferred-check metadata changed but no checked code or test input changed; this receipt refresh did not rerun the command."
  },
  {
    "id": "stopped-launch-duration",
    "attempt": 5,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "fac77e24753526a794ee41bdb154383c4906e304f15a828461dc4f6f75906a53",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestPrepareScriptFailure|TestPrepareFailure|TestScriptRunner|TestSpritesCredentialSetup|TestSpritesV1CommandErrors|TestSpritesRestrictedExec|TestLaunchPrepareCompletion|TestExecutionPrepareCompletion|TestSSH.*(TaskDir|Prepare|Marker))' -count=1 -timeout=300s",
    "observed": "Passed in 202.111s; the stopped launch kept the actual preparation duration rather than its short rollback duration.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task03-setup-results-current.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task03-setup-results-current.md": "1bfaba3ff8039a032451b88b7eb4c4ce2071fef49f24a4656ce9271b9d58ac22"
    },
    "verdict": "pass",
    "resolution": "Reused the prior passing evidence after confirming the work-order review-gate and deferred-check metadata changed but no checked code or test input changed; this receipt refresh did not rerun the command."
  },
  {
    "id": "stopped-launch-cause",
    "attempt": 6,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "3c416820dcb2935b349de7151320fa4ad81a58e79c17d98b97a19f087915f92a",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestPrepareScriptFailure|TestPrepareFailure|TestScriptRunner|TestSpritesCredentialSetup|TestSpritesV1CommandErrors|TestSpritesRestrictedExec|TestLaunchPrepareCompletion|TestExecutionPrepareCompletion|TestSSH.*(TaskDir|Prepare|Marker))' -count=1 -timeout=300s",
    "observed": "Passed in 202.111s; first safe prepare failure cause was retained and secrets were redacted.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task03-setup-results-current.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task03-setup-results-current.md": "1bfaba3ff8039a032451b88b7eb4c4ce2071fef49f24a4656ce9271b9d58ac22"
    },
    "verdict": "pass",
    "resolution": "Reused the existing pass because only plan documentation and the declared-input list changed; the broad test had already run against executor_sprites_credentials_test.go, so no checked code or executed test input changed."
  },
  {
    "id": "unconfirmed-stop-still-blocks",
    "attempt": 6,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "3c416820dcb2935b349de7151320fa4ad81a58e79c17d98b97a19f087915f92a",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestPrepareScriptFailure|TestPrepareFailure|TestScriptRunner|TestSpritesCredentialSetup|TestSpritesV1CommandErrors|TestSpritesRestrictedExec|TestLaunchPrepareCompletion|TestExecutionPrepareCompletion|TestSSH.*(TaskDir|Prepare|Marker))' -count=1 -timeout=300s",
    "observed": "Passed in 202.111s; an unconfirmed stop still blocks recovery and does not become a plain exit status.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task03-setup-results-current.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task03-setup-results-current.md": "1bfaba3ff8039a032451b88b7eb4c4ce2071fef49f24a4656ce9271b9d58ac22"
    },
    "verdict": "pass",
    "resolution": "Reused the existing pass because only plan documentation and the declared-input list changed; the broad test had already run against executor_sprites_credentials_test.go, so no checked code or executed test input changed."
  },
  {
    "id": "credential-setup-warning",
    "attempt": 6,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "3c416820dcb2935b349de7151320fa4ad81a58e79c17d98b97a19f087915f92a",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestPrepareScriptFailure|TestPrepareFailure|TestScriptRunner|TestSpritesCredentialSetup|TestSpritesV1CommandErrors|TestSpritesRestrictedExec|TestLaunchPrepareCompletion|TestExecutionPrepareCompletion|TestSSH.*(TaskDir|Prepare|Marker))' -count=1 -timeout=300s",
    "observed": "Passed in 202.111s; credential setup failure published a safe warning while the launch continued.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task03-setup-results-current.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task03-setup-results-current.md": "1bfaba3ff8039a032451b88b7eb4c4ce2071fef49f24a4656ce9271b9d58ac22"
    },
    "verdict": "pass",
    "resolution": "Reused the existing pass because only plan documentation and the declared-input list changed; the broad test had already run against executor_sprites_credentials_test.go, so no checked code or executed test input changed."
  },
  {
    "id": "stopped-launch-duration",
    "attempt": 6,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "3c416820dcb2935b349de7151320fa4ad81a58e79c17d98b97a19f087915f92a",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestPrepareScriptFailure|TestPrepareFailure|TestScriptRunner|TestSpritesCredentialSetup|TestSpritesV1CommandErrors|TestSpritesRestrictedExec|TestLaunchPrepareCompletion|TestExecutionPrepareCompletion|TestSSH.*(TaskDir|Prepare|Marker))' -count=1 -timeout=300s",
    "observed": "Passed in 202.111s; the stopped launch kept the actual preparation duration rather than its short rollback duration.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task03-setup-results-current.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task03-setup-results-current.md": "1bfaba3ff8039a032451b88b7eb4c4ce2071fef49f24a4656ce9271b9d58ac22"
    },
    "verdict": "pass",
    "resolution": "Reused the existing pass because only plan documentation and the declared-input list changed; the broad test had already run against executor_sprites_credentials_test.go, so no checked code or executed test input changed."
  },
  {
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "verdict": "pass",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task01-03-05-refresh-20270101.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task01-03-05-refresh-20270101.md": "d5aeff4e78ca8b5e7108b9a445074ed1c1f51fc71fec02b64f641ebd8a3b184e"
    },
    "id": "stopped-launch-cause",
    "attempt": 7,
    "digest": "857a142c77ed1c875871ffa38044be221f70be27838064e0df2295f8d03dc54a",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestPrepareScriptFailure|TestPrepareFailure|TestScriptRunner|TestSpritesCredentialSetup|TestSpritesV1CommandErrors|TestSpritesRestrictedExec|TestLaunchPrepareCompletion|TestExecutionPrepareCompletion|TestSSH.*(TaskDir|Prepare|Marker))' -count=1 -timeout=300s",
    "observed": "Passed in 207.454s. Safe provider/exit causes remained visible, private messages stayed hidden, and the unconfirmed-stop error retained its sentinel.",
    "resolution": "The shared transfer file changed only in its privileged-root classification. Reran the full Task 03 local filter with TMPDIR=/private/tmp on the current digest; error, warning, stop, and duration scenarios passed."
  },
  {
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "verdict": "pass",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task01-03-05-refresh-20270101.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task01-03-05-refresh-20270101.md": "d5aeff4e78ca8b5e7108b9a445074ed1c1f51fc71fec02b64f641ebd8a3b184e"
    },
    "id": "unconfirmed-stop-still-blocks",
    "attempt": 7,
    "digest": "857a142c77ed1c875871ffa38044be221f70be27838064e0df2295f8d03dc54a",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestPrepareScriptFailure|TestPrepareFailure|TestScriptRunner|TestSpritesCredentialSetup|TestSpritesV1CommandErrors|TestSpritesRestrictedExec|TestLaunchPrepareCompletion|TestExecutionPrepareCompletion|TestSSH.*(TaskDir|Prepare|Marker))' -count=1 -timeout=300s",
    "observed": "Passed in 207.454s. Confirmation failure still blocked recovery and did not collapse to the script exit status.",
    "resolution": "The shared transfer file changed only in its privileged-root classification. Reran the full Task 03 local filter with TMPDIR=/private/tmp on the current digest; error, warning, stop, and duration scenarios passed."
  },
  {
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "verdict": "pass",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task01-03-05-refresh-20270101.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task01-03-05-refresh-20270101.md": "d5aeff4e78ca8b5e7108b9a445074ed1c1f51fc71fec02b64f641ebd8a3b184e"
    },
    "id": "credential-setup-warning",
    "attempt": 7,
    "digest": "857a142c77ed1c875871ffa38044be221f70be27838064e0df2295f8d03dc54a",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestPrepareScriptFailure|TestPrepareFailure|TestScriptRunner|TestSpritesCredentialSetup|TestSpritesV1CommandErrors|TestSpritesRestrictedExec|TestLaunchPrepareCompletion|TestExecutionPrepareCompletion|TestSSH.*(TaskDir|Prepare|Marker))' -count=1 -timeout=300s",
    "observed": "Passed in 207.454s. Credential setup failure emitted a provider and exit-status warning without exposing secret output, and launch continued.",
    "resolution": "The shared transfer file changed only in its privileged-root classification. Reran the full Task 03 local filter with TMPDIR=/private/tmp on the current digest; error, warning, stop, and duration scenarios passed."
  },
  {
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "verdict": "pass",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task01-03-05-refresh-20270101.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task01-03-05-refresh-20270101.md": "d5aeff4e78ca8b5e7108b9a445074ed1c1f51fc71fec02b64f641ebd8a3b184e"
    },
    "id": "stopped-launch-duration",
    "attempt": 7,
    "digest": "857a142c77ed1c875871ffa38044be221f70be27838064e0df2295f8d03dc54a",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestPrepareScriptFailure|TestPrepareFailure|TestScriptRunner|TestSpritesCredentialSetup|TestSpritesV1CommandErrors|TestSpritesRestrictedExec|TestLaunchPrepareCompletion|TestExecutionPrepareCompletion|TestSSH.*(TaskDir|Prepare|Marker))' -count=1 -timeout=300s",
    "observed": "Passed in 207.454s. Completed preparation duration included the full preparation interval rather than only rollback time.",
    "resolution": "The shared transfer file changed only in its privileged-root classification. Reran the full Task 03 local filter with TMPDIR=/private/tmp on the current digest; error, warning, stop, and duration scenarios passed."
  },
  {
    "id": "stopped-launch-cause",
    "attempt": 8,
    "revision": "e1c6ae499c1a43074ab62cc2de651584c8f93544+dirty-worktree",
    "digest": "0943847fe8f5abaeed2a3968461751087b5b0f1ccee863064f47d0bd801693af",
    "command": "(cd apps/backend && TMPDIR=/private/tmp bash ../../scripts/test-go-darwin.sh go test -trimpath -tags fts5 -count=1 -p=1 -timeout=4m ./internal/agent/runtime/lifecycle ./internal/agent/runtime/lifecycle/skill ./internal/office/service ./internal/agentctl/server/process ./internal/sprites ./internal/task/repository/sqlite -run '^(TestSpritesPrepareScriptStaysWithinCommandLimit|TestSpritesPrepareScriptExit137RunsRequiredSteps|TestSpritesCommandsKeepValuesOutOfRequests|TestSpritesPrepareUploadFailureNeverConfirmsOrRunsRequiredSteps|TestSpritesAccountTokenStaysInBackend|TestMergeEnvWithStrip_RemovesDeclaredParentAndCustomVars|TestPrepareScriptFailureKeepsFirstCause|TestScriptRunnerUnconfirmedStopsBlockRecovery|TestSpritesCredentialSetupFailureShowsWarning|TestLaunchPrepareCompletionProjectsSpriteControllerFailure|TestSpritesAmbiguousCreateDeletesSandbox|TestSpritesExecutorCleanupOnFailure|TestSpritesSlowProxyCloseDoesNotHoldLock|TestSpritesLargeUploadUsesSupportedTransport|TestSpritesTransferScriptVerifiesAndPublishesAtomically|TestSpritesCompressedTransferVerifiesDecompressedBytesBeforePublish|TestDeploy_Sprites_SetsManifestJSONMetadata|TestInstructionsDirForSpritesUsesSharedRuntimePath|TestSpritesInstructionUploadUsesLibexecRoot|TestSpritesExecutorTracksLaunchingNames|TestListInstancesPagesAndMarksUse|TestDestroyInstancesReportsEachExactNameAndLimitsConcurrency|TestSpriteNamesInUseIgnoresRetiredTaskEnvironments|TestSpritesProbeRunsCommandAndDeletes)$' -v)",
    "observed": "TestPrepareScriptFailureKeepsFirstCause printed PASS, including a required-step permission failure: the typed error retains exit status 1 and the safe message omits private permission detail.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-fixup-20270101/local-go-scenarios.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-fixup-20270101/local-go-scenarios.log": "eb8b5ea2f2271d1708eaf37e11d36df9231cf27e91e6b76fb9df3fc16f96c9e1"
    },
    "verdict": "pass",
    "resolution": "Refreshed the typed-error test, including its required-environment-step subtest."
  },
  {
    "id": "unconfirmed-stop-still-blocks",
    "attempt": 8,
    "revision": "e1c6ae499c1a43074ab62cc2de651584c8f93544+dirty-worktree",
    "digest": "0943847fe8f5abaeed2a3968461751087b5b0f1ccee863064f47d0bd801693af",
    "command": "(cd apps/backend && TMPDIR=/private/tmp bash ../../scripts/test-go-darwin.sh go test -trimpath -tags fts5 -count=1 -p=1 -timeout=4m ./internal/agent/runtime/lifecycle ./internal/agent/runtime/lifecycle/skill ./internal/office/service ./internal/agentctl/server/process ./internal/sprites ./internal/task/repository/sqlite -run '^(TestSpritesPrepareScriptStaysWithinCommandLimit|TestSpritesPrepareScriptExit137RunsRequiredSteps|TestSpritesCommandsKeepValuesOutOfRequests|TestSpritesPrepareUploadFailureNeverConfirmsOrRunsRequiredSteps|TestSpritesAccountTokenStaysInBackend|TestMergeEnvWithStrip_RemovesDeclaredParentAndCustomVars|TestPrepareScriptFailureKeepsFirstCause|TestScriptRunnerUnconfirmedStopsBlockRecovery|TestSpritesCredentialSetupFailureShowsWarning|TestLaunchPrepareCompletionProjectsSpriteControllerFailure|TestSpritesAmbiguousCreateDeletesSandbox|TestSpritesExecutorCleanupOnFailure|TestSpritesSlowProxyCloseDoesNotHoldLock|TestSpritesLargeUploadUsesSupportedTransport|TestSpritesTransferScriptVerifiesAndPublishesAtomically|TestSpritesCompressedTransferVerifiesDecompressedBytesBeforePublish|TestDeploy_Sprites_SetsManifestJSONMetadata|TestInstructionsDirForSpritesUsesSharedRuntimePath|TestSpritesInstructionUploadUsesLibexecRoot|TestSpritesExecutorTracksLaunchingNames|TestListInstancesPagesAndMarksUse|TestDestroyInstancesReportsEachExactNameAndLimitsConcurrency|TestSpriteNamesInUseIgnoresRetiredTaskEnvironments|TestSpritesProbeRunsCommandAndDeletes)$' -v)",
    "observed": "TestScriptRunnerUnconfirmedStopsBlockRecovery and TestPrepareScriptFailureKeepsFirstCause printed PASS; confirmation failure still blocks recovery and preserves the safe error chain.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-fixup-20270101/local-go-scenarios.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-fixup-20270101/local-go-scenarios.log": "eb8b5ea2f2271d1708eaf37e11d36df9231cf27e91e6b76fb9df3fc16f96c9e1"
    },
    "verdict": "pass",
    "resolution": "Refreshed both exact named checks against the current runner and formatter."
  },
  {
    "id": "credential-setup-warning",
    "attempt": 8,
    "revision": "e1c6ae499c1a43074ab62cc2de651584c8f93544+dirty-worktree",
    "digest": "0943847fe8f5abaeed2a3968461751087b5b0f1ccee863064f47d0bd801693af",
    "command": "(cd apps/backend && TMPDIR=/private/tmp bash ../../scripts/test-go-darwin.sh go test -trimpath -tags fts5 -count=1 -p=1 -timeout=4m ./internal/agent/runtime/lifecycle ./internal/agent/runtime/lifecycle/skill ./internal/office/service ./internal/agentctl/server/process ./internal/sprites ./internal/task/repository/sqlite -run '^(TestSpritesPrepareScriptStaysWithinCommandLimit|TestSpritesPrepareScriptExit137RunsRequiredSteps|TestSpritesCommandsKeepValuesOutOfRequests|TestSpritesPrepareUploadFailureNeverConfirmsOrRunsRequiredSteps|TestSpritesAccountTokenStaysInBackend|TestMergeEnvWithStrip_RemovesDeclaredParentAndCustomVars|TestPrepareScriptFailureKeepsFirstCause|TestScriptRunnerUnconfirmedStopsBlockRecovery|TestSpritesCredentialSetupFailureShowsWarning|TestLaunchPrepareCompletionProjectsSpriteControllerFailure|TestSpritesAmbiguousCreateDeletesSandbox|TestSpritesExecutorCleanupOnFailure|TestSpritesSlowProxyCloseDoesNotHoldLock|TestSpritesLargeUploadUsesSupportedTransport|TestSpritesTransferScriptVerifiesAndPublishesAtomically|TestSpritesCompressedTransferVerifiesDecompressedBytesBeforePublish|TestDeploy_Sprites_SetsManifestJSONMetadata|TestInstructionsDirForSpritesUsesSharedRuntimePath|TestSpritesInstructionUploadUsesLibexecRoot|TestSpritesExecutorTracksLaunchingNames|TestListInstancesPagesAndMarksUse|TestDestroyInstancesReportsEachExactNameAndLimitsConcurrency|TestSpriteNamesInUseIgnoresRetiredTaskEnvironments|TestSpritesProbeRunsCommandAndDeletes)$' -v)",
    "observed": "TestSpritesCredentialSetupFailureShowsWarning printed PASS; launch continues with the provider and exit-status warning while the secret stays redacted.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-fixup-20270101/local-go-scenarios.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-fixup-20270101/local-go-scenarios.log": "eb8b5ea2f2271d1708eaf37e11d36df9231cf27e91e6b76fb9df3fc16f96c9e1"
    },
    "verdict": "pass",
    "resolution": "Refreshed the exact named credential warning test."
  },
  {
    "id": "stopped-launch-duration",
    "attempt": 8,
    "revision": "e1c6ae499c1a43074ab62cc2de651584c8f93544+dirty-worktree",
    "digest": "0943847fe8f5abaeed2a3968461751087b5b0f1ccee863064f47d0bd801693af",
    "command": "(cd apps/backend && TMPDIR=/private/tmp bash ../../scripts/test-go-darwin.sh go test -trimpath -tags fts5 -count=1 -p=1 -timeout=4m ./internal/agent/runtime/lifecycle ./internal/agent/runtime/lifecycle/skill ./internal/office/service ./internal/agentctl/server/process ./internal/sprites ./internal/task/repository/sqlite -run '^(TestSpritesPrepareScriptStaysWithinCommandLimit|TestSpritesPrepareScriptExit137RunsRequiredSteps|TestSpritesCommandsKeepValuesOutOfRequests|TestSpritesPrepareUploadFailureNeverConfirmsOrRunsRequiredSteps|TestSpritesAccountTokenStaysInBackend|TestMergeEnvWithStrip_RemovesDeclaredParentAndCustomVars|TestPrepareScriptFailureKeepsFirstCause|TestScriptRunnerUnconfirmedStopsBlockRecovery|TestSpritesCredentialSetupFailureShowsWarning|TestLaunchPrepareCompletionProjectsSpriteControllerFailure|TestSpritesAmbiguousCreateDeletesSandbox|TestSpritesExecutorCleanupOnFailure|TestSpritesSlowProxyCloseDoesNotHoldLock|TestSpritesLargeUploadUsesSupportedTransport|TestSpritesTransferScriptVerifiesAndPublishesAtomically|TestSpritesCompressedTransferVerifiesDecompressedBytesBeforePublish|TestDeploy_Sprites_SetsManifestJSONMetadata|TestInstructionsDirForSpritesUsesSharedRuntimePath|TestSpritesInstructionUploadUsesLibexecRoot|TestSpritesExecutorTracksLaunchingNames|TestListInstancesPagesAndMarksUse|TestDestroyInstancesReportsEachExactNameAndLimitsConcurrency|TestSpriteNamesInUseIgnoresRetiredTaskEnvironments|TestSpritesProbeRunsCommandAndDeletes)$' -v)",
    "observed": "TestLaunchPrepareCompletionProjectsSpriteControllerFailure printed PASS and preserved the original preparation duration through rollback.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-fixup-20270101/local-go-scenarios.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-fixup-20270101/local-go-scenarios.log": "eb8b5ea2f2271d1708eaf37e11d36df9231cf27e91e6b76fb9df3fc16f96c9e1"
    },
    "verdict": "pass",
    "resolution": "Refreshed the exact named launch-duration test."
  }
]
```
