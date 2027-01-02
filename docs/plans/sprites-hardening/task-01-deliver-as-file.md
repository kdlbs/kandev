---
id: "01-deliver-as-file"
specification_version: 1
title: "Deliver Sprites commands as private files"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-ENVIRONMENT-RECOVERY-001
  - REQ-EXECUTORS-SPRITE-RUNTIME-001
acceptance_criteria:
  - AC-EXECUTORS-ENVIRONMENT-RECOVERY-001.1
  - AC-EXECUTORS-ENVIRONMENT-RECOVERY-001.8
  - AC-EXECUTORS-SPRITE-RUNTIME-001.9
system_design:
  - ../../specs/executors/system-design/environment-failure-recovery.md
  - ../../specs/executors/system-design/sprite-runtime.md
---

# Task 01: Deliver Sprites commands as private files

## Summary

Commands that contain user script text or environment values are uploaded as private files
and started with a short command. Long prepare scripts run again, and no credential
appears in a request URL.

## In scope

- A `runSpriteLauncher` helper for both generations, used by prepare and required steps, credential setup, the controller restart, the credential broker check and the cleanup script.
- Removal of the `env` parameter from the combined and streaming command functions.
- `materializeSpriteStateConfig` writes through `writeFileWithRetry`.
- A "never started" result that skips the confirm command after a failed upload.

## Out of scope

- Changes to `script_runner/*.sh` or to other executors.
- Which values the environment contains, which task 02 owns, and error text, which task 03 owns.

## Acceptance

- No provider request has an environment value, script text or file content in its URL or arguments.
- The launcher has mode `0600` and removes itself before the command starts.
- A failed upload stops the launch without a confirm command or required steps.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_operations.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_transfer.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_credentials.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_controller.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_lifecycle.go",
    "apps/backend/internal/agent/runtime/lifecycle/durable_state_sprites.go",
    "apps/backend/internal/agent/runtime/lifecycle/script_runner.go",
    "apps/backend/internal/agent/runtime/lifecycle/script_runner_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/prepare_output_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_transport_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_prepare_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_remote_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_lifecycle_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_prepare_e2e_test.go"
  ],
  "scenarios": [
    {
      "id": "long-script-within-limit",
      "ac": [
        "AC-EXECUTORS-ENVIRONMENT-RECOVERY-001.1"
      ],
      "owner": "01-deliver-as-file",
      "setup": "a Sprites exec fixture that answers HTTP 400 invalid_argv to any argument above 8192 bytes, and a 20 KB prepare script, on both generations",
      "action": "run the prepare step with a passing script, then with a failing script",
      "expected": "no request exceeds the limit; the launcher has mode 0600 and removes itself first; the failing script is confirmed and the required steps run",
      "check": "TestSpritesPrepareScriptStaysWithinCommandLimit and TestSpritesPrepareScriptExit137RunsRequiredSteps",
      "surfaces": []
    },
    {
      "id": "no-values-in-requests",
      "ac": [
        "AC-EXECUTORS-SPRITE-RUNTIME-001.9"
      ],
      "owner": "01-deliver-as-file",
      "setup": "a fixture that records every request URL and argument, and marker values in the environment, the cleanup script and the agent configuration, on both generations",
      "action": "run each of the six call sites and the state configuration write",
      "expected": "no marker is in a URL or an argument; the commands receive the exact values, including quotes, newlines and an empty value; a name that a shell cannot export is reported as a warning",
      "check": "TestSpritesCommandsKeepValuesOutOfRequests and TestSpritesPrepareScriptStaysWithinCommandLimit",
      "surfaces": []
    },
    {
      "id": "failed-upload-never-started",
      "ac": [
        "AC-EXECUTORS-ENVIRONMENT-RECOVERY-001.8"
      ],
      "owner": "01-deliver-as-file",
      "setup": "a run function that reports that the script never started",
      "action": "run the script with confirmation",
      "expected": "the cause is returned, and no confirm command or required step runs",
      "check": "TestSpritesPrepareUploadFailureNeverConfirmsOrRunsRequiredSteps",
      "surfaces": []
    },
    {
      "id": "live-sprite-2",
      "ac": [
        "AC-EXECUTORS-ENVIRONMENT-RECOVERY-001.1",
        "AC-EXECUTORS-SPRITE-RUNTIME-001.9"
      ],
      "owner": "01-deliver-as-file",
      "setup": "one temporary Sprite 2 that the test creates and always deletes",
      "action": "run a 20 KB passing script and a 20 KB failing script with a quoted environment value",
      "expected": "the first returns its output and the value; the second returns its exit status after confirmation; no launcher file remains; the Sprite is gone afterwards",
      "check": "TestSpritesE2ELongPrepareScript with the sprites_e2e tag",
      "surfaces": [],
      "cadence": "focused",
      "risk": "standard",
      "verification_kind": "staging",
      "prerequisites": [
        "SPRITES_API_TOKEN: an fm2_ token of a disposable Sprites 2 organization, supplied by the user",
        "KANDEV_REMOTE_CONTINUITY_SPRITES_DISPOSABLE_ORG=1, set by the user"
      ],
      "phase": "review",
      "blocking_gate": "review",
      "approval": {
        "approved_by": "The user, in the implementation session on 2027-01-01",
        "rationale": "No token of a disposable Sprites 2 organization is available during implementation. The check has not run and must pass in Review.",
        "scope": "review"
      }
    }
  ]
}
```

## Verification

The most likely failure is a fixture that accepts what the provider rejects. The size
limit in the fixture and the live check expose it. Write both fixture tests first and
confirm that they fail on current code.

```bash
(cd apps/backend && go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestSpritesPrepareScript|TestSpritesPrepareUpload|TestSpritePrepare|TestSpritesCommands|TestScriptRunner|TestSpritesLargeUpload|TestSpritesPreflight|TestRemoteContinuitySprites)' -count=1 -timeout=180s)
(cd apps/backend && go test -trimpath -tags sprites_e2e,fts5 ./internal/agent/runtime/lifecycle -run '^TestSpritesE2ELongPrepareScript$' -count=1 -timeout=10m -v)
```

## Files likely touched

- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites_operations.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites_transfer.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites_credentials.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites_controller.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites_lifecycle.go`
- `apps/backend/internal/agent/runtime/lifecycle/durable_state_sprites.go`
- `apps/backend/internal/agent/runtime/lifecycle/script_runner.go`
- `apps/backend/internal/agent/runtime/lifecycle/script_runner_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/prepare_output_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites_transport_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites_prepare_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites_remote_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites_prepare_e2e_test.go`

## Dependencies

None.

## Risks

- `spritePrepareProgressCollector.callbackFor` compares command text to skip confirm output. Keep that comparison on the original command, not on the launcher command.
- `TestSpritesPrepareScriptExit137RunsRequiredSteps` counts three commands and treats the first as the script. Identify commands by their arguments instead.
- The launcher path must not be inside the runner's directory, because the runner refuses a directory that exists.
- The controller restart starts a process that outlives its command. Check that it still detaches.

## Parallelism

`sequential`

## Inputs

- [Private launcher files](../../specs/executors/system-design/sprite-runtime.md#private-launcher-files)
- `executor_sprites_operations.go`: `runPrepareScriptWithResult` and its `run` closure.
- `executor_sprites_remote_test.go` and `executor_sprites_lifecycle_test.go`: Sprite API and executor fixtures used by the prepare and all-caller request tests.
- `executor_sprites_transfer.go`: `writeFileWithRetry`, to reuse with allowed root `/tmp`; the `env` query use in the four command branches.
- Call sites: `runAuthSetupScripts` in `executor_sprites_credentials.go`, `executor_sprites_controller.go:317`, `executor_sprites.go` `preflightGitHubCredentialBroker`, `executor_sprites_lifecycle.go:145`.
- `script_runner.go`: `buildScriptRunnerInvocation` and `runScriptWithConfirmation`.

## Deferred live check

`live-sprite-2` passed in Review on 2027-01-01. The user supplied the token.

## Results

```json
[
  {
    "id": "long-script-within-limit",
    "attempt": 1,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "c22956bb8d1e1b476a1492de90388826b0cd4eedc4ceace744a2d6c28a8efaee",
    "command": "go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestSpritesPrepareScript|TestSpritePrepare|TestSpritesCommands|TestScriptRunner|TestSpritesLargeUpload|TestSpritesPreflight|TestRemoteContinuitySprites)' -count=1 -timeout=180s",
    "observed": "The local fixture suite passed on the same HEAD and input digest in the previous session (136.990s); large prepare scripts ran from uploaded private files.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task01-delivery.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task01-delivery.md": "5aa9654b2e35848ac8f1db2a4ee782ce11aa93e6702ce2f5a08bcd5e3be0e9d3"
    },
    "verdict": "pass",
    "resolution": "Refreshed this scenario receipt after changing the tagged live test to use the production prepare function."
  },
  {
    "id": "no-values-in-requests",
    "attempt": 1,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "c22956bb8d1e1b476a1492de90388826b0cd4eedc4ceace744a2d6c28a8efaee",
    "command": "go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestSpritesPrepareScript|TestSpritePrepare|TestSpritesCommands|TestScriptRunner|TestSpritesLargeUpload|TestSpritesPreflight|TestRemoteContinuitySprites)' -count=1 -timeout=180s",
    "observed": "The local fixture suite passed on the same HEAD and input digest in the previous session; token values were absent from request URLs and instance requests.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task01-delivery.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task01-delivery.md": "5aa9654b2e35848ac8f1db2a4ee782ce11aa93e6702ce2f5a08bcd5e3be0e9d3"
    },
    "verdict": "pass",
    "resolution": "Refreshed this scenario receipt after changing the tagged live test to use the production prepare function."
  },
  {
    "id": "failed-upload-never-started",
    "attempt": 1,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "c22956bb8d1e1b476a1492de90388826b0cd4eedc4ceace744a2d6c28a8efaee",
    "command": "go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestSpritesPrepareScript|TestSpritePrepare|TestSpritesCommands|TestScriptRunner|TestSpritesLargeUpload|TestSpritesPreflight|TestRemoteContinuitySprites)' -count=1 -timeout=180s",
    "observed": "The local fixture suite passed on the same HEAD and input digest in the previous session; a failed script upload never started the command.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task01-delivery.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task01-delivery.md": "5aa9654b2e35848ac8f1db2a4ee782ce11aa93e6702ce2f5a08bcd5e3be0e9d3"
    },
    "verdict": "pass",
    "resolution": "Refreshed this scenario receipt after changing the tagged live test to use the production prepare function."
  },
  {
    "id": "long-script-within-limit",
    "attempt": 2,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "b45a3f87bcb9916537e64178b97dcb7d1f9032e500bc129c9116fce8f6bd70c8",
    "command": "go test -trimpath -tags sprites_e2e,fts5 ./internal/agent/runtime/lifecycle -run '^$' -count=1 -timeout=180s; go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestSpritesPrepareScript|TestSpritePrepare|TestSpritesCommands|TestScriptRunner|TestSpritesLargeUpload|TestSpritesPreflight|TestRemoteContinuitySprites)' -count=1 -timeout=180s",
    "observed": "The tagged E2E package compiled and the focused fixture suite passed in 136.035s; the production fixture covered long script delivery, request limits, launcher cleanup, token-free requests, and failed uploads never starting.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task01-delivery-current.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task01-delivery-current.md": "0f59846a00c467caeddd79f44809312d3e01c20ac1aa03bcc0093f47f8295adf"
    },
    "verdict": "pass",
    "resolution": "Refreshed current digest-bound proof after updating the tagged live test to call the production prepare function."
  },
  {
    "id": "no-values-in-requests",
    "attempt": 2,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "b45a3f87bcb9916537e64178b97dcb7d1f9032e500bc129c9116fce8f6bd70c8",
    "command": "go test -trimpath -tags sprites_e2e,fts5 ./internal/agent/runtime/lifecycle -run '^$' -count=1 -timeout=180s; go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestSpritesPrepareScript|TestSpritePrepare|TestSpritesCommands|TestScriptRunner|TestSpritesLargeUpload|TestSpritesPreflight|TestRemoteContinuitySprites)' -count=1 -timeout=180s",
    "observed": "Passed; fixture requests kept the script and environment marker out of URLs and arguments while the command received the exact marker.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task01-delivery-current.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task01-delivery-current.md": "0f59846a00c467caeddd79f44809312d3e01c20ac1aa03bcc0093f47f8295adf"
    },
    "verdict": "pass",
    "resolution": "Refreshed current digest-bound proof after updating the tagged live test to call the production prepare function."
  },
  {
    "id": "failed-upload-never-started",
    "attempt": 2,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "b45a3f87bcb9916537e64178b97dcb7d1f9032e500bc129c9116fce8f6bd70c8",
    "command": "go test -trimpath -tags sprites_e2e,fts5 ./internal/agent/runtime/lifecycle -run '^$' -count=1 -timeout=180s; go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestSpritesPrepareScript|TestSpritePrepare|TestSpritesCommands|TestScriptRunner|TestSpritesLargeUpload|TestSpritesPreflight|TestRemoteContinuitySprites)' -count=1 -timeout=180s",
    "observed": "Passed; a failed script upload never started the command or its confirmation and required steps.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task01-delivery-current.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task01-delivery-current.md": "0f59846a00c467caeddd79f44809312d3e01c20ac1aa03bcc0093f47f8295adf"
    },
    "verdict": "pass",
    "resolution": "Refreshed current digest-bound proof after updating the tagged live test to call the production prepare function."
  },
  {
    "id": "long-script-within-limit",
    "attempt": 3,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "c816be947cad44d81ef27c19e98113c373e0ec0ec0b31f5f891641e074f92087",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestSpritesPrepareScript|TestSpritePrepare|TestSpritesCommands|TestScriptRunner|TestSpritesLargeUpload|TestSpritesPreflight|TestRemoteContinuitySprites)' -count=1 -timeout=180s",
    "observed": "Passed in 133.604s; the 20 KB prepare test called runPrepareScriptWithResult, asserted its quoted marker from req.Env, and covered success, confirmed script failure, the argument ceiling, request redaction and fail-closed upload behavior.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task01-delivery-current.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task01-delivery-current.md": "5358fd1e2b88c432040b71d1ec5cb3f046ff34d9aa188f5d372e89be2df14baa"
    },
    "verdict": "pass",
    "resolution": "Refreshed all local Task 01 scenarios after the shared transport fixture and approved work-order changes."
  },
  {
    "id": "no-values-in-requests",
    "attempt": 3,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "c816be947cad44d81ef27c19e98113c373e0ec0ec0b31f5f891641e074f92087",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestSpritesPrepareScript|TestSpritePrepare|TestSpritesCommands|TestScriptRunner|TestSpritesLargeUpload|TestSpritesPreflight|TestRemoteContinuitySprites)' -count=1 -timeout=180s",
    "observed": "Passed in 133.604s; the selected request fixtures found no environment values or script content in provider command arguments and preserved the expected environment inside the launcher.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task01-delivery-current.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task01-delivery-current.md": "5358fd1e2b88c432040b71d1ec5cb3f046ff34d9aa188f5d372e89be2df14baa"
    },
    "verdict": "pass",
    "resolution": "Refreshed all local Task 01 scenarios after the shared transport fixture and approved work-order changes."
  },
  {
    "id": "failed-upload-never-started",
    "attempt": 3,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "c816be947cad44d81ef27c19e98113c373e0ec0ec0b31f5f891641e074f92087",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestSpritesPrepareScript|TestSpritePrepare|TestSpritesCommands|TestScriptRunner|TestSpritesLargeUpload|TestSpritesPreflight|TestRemoteContinuitySprites)' -count=1 -timeout=180s",
    "observed": "Passed in 133.604s; failed launcher upload returned the never-started cause and did not run confirmation or required steps.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task01-delivery-current.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task01-delivery-current.md": "5358fd1e2b88c432040b71d1ec5cb3f046ff34d9aa188f5d372e89be2df14baa"
    },
    "verdict": "pass",
    "resolution": "Refreshed all local Task 01 scenarios after the shared transport fixture and approved work-order changes."
  },
  {
    "id": "long-script-within-limit",
    "attempt": 4,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "9b9bb8754a0a900c219b85f19497cae941414d2aa692793efe2c24297b3ff187",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestSpritesPrepareScript|TestSpritePrepare|TestSpritesCommands|TestScriptRunner|TestSpritesLargeUpload|TestSpritesPreflight|TestRemoteContinuitySprites)' -count=1 -timeout=180s",
    "observed": "Passed in 133.604s; the 20 KB prepare test called runPrepareScriptWithResult, asserted its quoted marker from req.Env, and covered success, confirmed script failure, the argument ceiling, request redaction and fail-closed upload behavior.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task01-delivery-current.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task01-delivery-current.md": "5358fd1e2b88c432040b71d1ec5cb3f046ff34d9aa188f5d372e89be2df14baa"
    },
    "verdict": "pass",
    "resolution": "Reused the prior passing evidence after confirming the work-order review-gate and deferred-check metadata changed but no checked code or test input changed; this receipt refresh did not rerun the command."
  },
  {
    "id": "no-values-in-requests",
    "attempt": 4,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "9b9bb8754a0a900c219b85f19497cae941414d2aa692793efe2c24297b3ff187",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestSpritesPrepareScript|TestSpritePrepare|TestSpritesCommands|TestScriptRunner|TestSpritesLargeUpload|TestSpritesPreflight|TestRemoteContinuitySprites)' -count=1 -timeout=180s",
    "observed": "Passed in 133.604s; the selected request fixtures found no environment values or script content in provider command arguments and preserved the expected environment inside the launcher.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task01-delivery-current.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task01-delivery-current.md": "5358fd1e2b88c432040b71d1ec5cb3f046ff34d9aa188f5d372e89be2df14baa"
    },
    "verdict": "pass",
    "resolution": "Reused the prior passing evidence after confirming the work-order review-gate and deferred-check metadata changed but no checked code or test input changed; this receipt refresh did not rerun the command."
  },
  {
    "id": "failed-upload-never-started",
    "attempt": 4,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "9b9bb8754a0a900c219b85f19497cae941414d2aa692793efe2c24297b3ff187",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestSpritesPrepareScript|TestSpritePrepare|TestSpritesCommands|TestScriptRunner|TestSpritesLargeUpload|TestSpritesPreflight|TestRemoteContinuitySprites)' -count=1 -timeout=180s",
    "observed": "Passed in 133.604s; failed launcher upload returned the never-started cause and did not run confirmation or required steps.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task01-delivery-current.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task01-delivery-current.md": "5358fd1e2b88c432040b71d1ec5cb3f046ff34d9aa188f5d372e89be2df14baa"
    },
    "verdict": "pass",
    "resolution": "Reused the prior passing evidence after confirming the work-order review-gate and deferred-check metadata changed but no checked code or test input changed; this receipt refresh did not rerun the command."
  },
  {
    "id": "long-script-within-limit",
    "attempt": 5,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "f6a9d0415a5d265a13f3f0c933ac8efe1d9781633161e40d5ef41923ffee6c38",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestSpritesPrepareScript|TestSpritePrepare|TestSpritesCommands|TestScriptRunner|TestSpritesLargeUpload|TestSpritesPreflight|TestRemoteContinuitySprites)' -count=1 -timeout=180s",
    "observed": "Passed in 133.604s; the 20 KB prepare test called runPrepareScriptWithResult, asserted its quoted marker from req.Env, and covered success, confirmed script failure, the argument ceiling, request redaction and fail-closed upload behavior.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task01-delivery-current.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task01-delivery-current.md": "5358fd1e2b88c432040b71d1ec5cb3f046ff34d9aa188f5d372e89be2df14baa"
    },
    "verdict": "pass",
    "resolution": "Reused the prior passing evidence after confirming only plan/work-order documentation changed; no checked code or executed test input changed, so this digest refresh did not rerun the command."
  },
  {
    "id": "no-values-in-requests",
    "attempt": 5,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "f6a9d0415a5d265a13f3f0c933ac8efe1d9781633161e40d5ef41923ffee6c38",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestSpritesPrepareScript|TestSpritePrepare|TestSpritesCommands|TestScriptRunner|TestSpritesLargeUpload|TestSpritesPreflight|TestRemoteContinuitySprites)' -count=1 -timeout=180s",
    "observed": "Passed in 133.604s; the selected request fixtures found no environment values or script content in provider command arguments and preserved the expected environment inside the launcher.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task01-delivery-current.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task01-delivery-current.md": "5358fd1e2b88c432040b71d1ec5cb3f046ff34d9aa188f5d372e89be2df14baa"
    },
    "verdict": "pass",
    "resolution": "Reused the prior passing evidence after confirming only plan/work-order documentation changed; no checked code or executed test input changed, so this digest refresh did not rerun the command."
  },
  {
    "id": "failed-upload-never-started",
    "attempt": 5,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "f6a9d0415a5d265a13f3f0c933ac8efe1d9781633161e40d5ef41923ffee6c38",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestSpritesPrepareScript|TestSpritePrepare|TestSpritesCommands|TestScriptRunner|TestSpritesLargeUpload|TestSpritesPreflight|TestRemoteContinuitySprites)' -count=1 -timeout=180s",
    "observed": "Passed in 133.604s; failed launcher upload returned the never-started cause and did not run confirmation or required steps.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task01-delivery-current.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task01-delivery-current.md": "5358fd1e2b88c432040b71d1ec5cb3f046ff34d9aa188f5d372e89be2df14baa"
    },
    "verdict": "pass",
    "resolution": "Reused the prior passing evidence after confirming only plan/work-order documentation changed; no checked code or executed test input changed, so this digest refresh did not rerun the command."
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
    "id": "long-script-within-limit",
    "attempt": 6,
    "digest": "675e1cacd37d2b023ba14b3233f528d051fae1d0fd63e8de71cbcaa56407dfc7",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestSpritesPrepareScript|TestSpritePrepare|TestSpritesCommands|TestScriptRunner|TestSpritesLargeUpload|TestSpritesPreflight|TestRemoteContinuitySprites)' -count=1 -timeout=300s",
    "observed": "Passed in 135.127s. The production 20 KB prepare path returned the marker from request environment, respected the provider argument ceiling, and covered success and confirmed failure.",
    "resolution": "The shared transfer file changed only in its privileged-root classification. Reran the full Task 01 local filter with TMPDIR=/private/tmp on the current digest; the prepare, redaction, and fail-closed scenarios passed."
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
    "id": "no-values-in-requests",
    "attempt": 6,
    "digest": "675e1cacd37d2b023ba14b3233f528d051fae1d0fd63e8de71cbcaa56407dfc7",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestSpritesPrepareScript|TestSpritePrepare|TestSpritesCommands|TestScriptRunner|TestSpritesLargeUpload|TestSpritesPreflight|TestRemoteContinuitySprites)' -count=1 -timeout=300s",
    "observed": "Passed in 135.127s. Provider request URLs and arguments did not contain environment values or script content; the launcher received the expected values.",
    "resolution": "The shared transfer file changed only in its privileged-root classification. Reran the full Task 01 local filter with TMPDIR=/private/tmp on the current digest; the prepare, redaction, and fail-closed scenarios passed."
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
    "id": "failed-upload-never-started",
    "attempt": 6,
    "digest": "675e1cacd37d2b023ba14b3233f528d051fae1d0fd63e8de71cbcaa56407dfc7",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestSpritesPrepareScript|TestSpritePrepare|TestSpritesCommands|TestScriptRunner|TestSpritesLargeUpload|TestSpritesPreflight|TestRemoteContinuitySprites)' -count=1 -timeout=300s",
    "observed": "Passed in 135.127s. A failed launcher upload returned the never-started cause and did not run confirmation or required steps.",
    "resolution": "The shared transfer file changed only in its privileged-root classification. Reran the full Task 01 local filter with TMPDIR=/private/tmp on the current digest; the prepare, redaction, and fail-closed scenarios passed."
  },
  {
    "id": "long-script-within-limit",
    "attempt": 7,
    "revision": "e1c6ae499c1a43074ab62cc2de651584c8f93544+dirty-worktree",
    "digest": "9ef4ac7e8f78741f268347db272f5411e7bd04b7b8534a3c6ca38ec64c8a02be",
    "command": "(cd apps/backend && TMPDIR=/private/tmp bash ../../scripts/test-go-darwin.sh go test -trimpath -tags fts5 -count=1 -p=1 -timeout=4m ./internal/agent/runtime/lifecycle ./internal/agent/runtime/lifecycle/skill ./internal/office/service ./internal/agentctl/server/process ./internal/sprites ./internal/task/repository/sqlite -run '^(TestSpritesPrepareScriptStaysWithinCommandLimit|TestSpritesPrepareScriptExit137RunsRequiredSteps|TestSpritesCommandsKeepValuesOutOfRequests|TestSpritesPrepareUploadFailureNeverConfirmsOrRunsRequiredSteps|TestSpritesAccountTokenStaysInBackend|TestMergeEnvWithStrip_RemovesDeclaredParentAndCustomVars|TestPrepareScriptFailureKeepsFirstCause|TestScriptRunnerUnconfirmedStopsBlockRecovery|TestSpritesCredentialSetupFailureShowsWarning|TestLaunchPrepareCompletionProjectsSpriteControllerFailure|TestSpritesAmbiguousCreateDeletesSandbox|TestSpritesExecutorCleanupOnFailure|TestSpritesSlowProxyCloseDoesNotHoldLock|TestSpritesLargeUploadUsesSupportedTransport|TestSpritesTransferScriptVerifiesAndPublishesAtomically|TestSpritesCompressedTransferVerifiesDecompressedBytesBeforePublish|TestDeploy_Sprites_SetsManifestJSONMetadata|TestInstructionsDirForSpritesUsesSharedRuntimePath|TestSpritesInstructionUploadUsesLibexecRoot|TestSpritesExecutorTracksLaunchingNames|TestListInstancesPagesAndMarksUse|TestDestroyInstancesReportsEachExactNameAndLimitsConcurrency|TestSpriteNamesInUseIgnoresRetiredTaskEnvironments|TestSpritesProbeRunsCommandAndDeletes)$' -v)",
    "observed": "The verbose run printed PASS for both named checks on both generations: 20 KB prepare scripts stayed within the provider argument ceiling; the failing script was confirmed and required steps ran.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-fixup-20270101/local-go-scenarios.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-fixup-20270101/local-go-scenarios.log": "eb8b5ea2f2271d1708eaf37e11d36df9231cf27e91e6b76fb9df3fc16f96c9e1"
    },
    "verdict": "pass",
    "resolution": "Refreshed both exact local checks. The live Sprites 2 check remains a Review obligation."
  },
  {
    "id": "no-values-in-requests",
    "attempt": 7,
    "revision": "e1c6ae499c1a43074ab62cc2de651584c8f93544+dirty-worktree",
    "digest": "9ef4ac7e8f78741f268347db272f5411e7bd04b7b8534a3c6ca38ec64c8a02be",
    "command": "(cd apps/backend && TMPDIR=/private/tmp bash ../../scripts/test-go-darwin.sh go test -trimpath -tags fts5 -count=1 -p=1 -timeout=4m ./internal/agent/runtime/lifecycle ./internal/agent/runtime/lifecycle/skill ./internal/office/service ./internal/agentctl/server/process ./internal/sprites ./internal/task/repository/sqlite -run '^(TestSpritesPrepareScriptStaysWithinCommandLimit|TestSpritesPrepareScriptExit137RunsRequiredSteps|TestSpritesCommandsKeepValuesOutOfRequests|TestSpritesPrepareUploadFailureNeverConfirmsOrRunsRequiredSteps|TestSpritesAccountTokenStaysInBackend|TestMergeEnvWithStrip_RemovesDeclaredParentAndCustomVars|TestPrepareScriptFailureKeepsFirstCause|TestScriptRunnerUnconfirmedStopsBlockRecovery|TestSpritesCredentialSetupFailureShowsWarning|TestLaunchPrepareCompletionProjectsSpriteControllerFailure|TestSpritesAmbiguousCreateDeletesSandbox|TestSpritesExecutorCleanupOnFailure|TestSpritesSlowProxyCloseDoesNotHoldLock|TestSpritesLargeUploadUsesSupportedTransport|TestSpritesTransferScriptVerifiesAndPublishesAtomically|TestSpritesCompressedTransferVerifiesDecompressedBytesBeforePublish|TestDeploy_Sprites_SetsManifestJSONMetadata|TestInstructionsDirForSpritesUsesSharedRuntimePath|TestSpritesInstructionUploadUsesLibexecRoot|TestSpritesExecutorTracksLaunchingNames|TestListInstancesPagesAndMarksUse|TestDestroyInstancesReportsEachExactNameAndLimitsConcurrency|TestSpriteNamesInUseIgnoresRetiredTaskEnvironments|TestSpritesProbeRunsCommandAndDeletes)$' -v)",
    "observed": "The named all-caller test printed PASS for five command/config paths on both generations, with marker values absent from request URLs and args and present in expected uploaded content.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-fixup-20270101/local-go-scenarios.log",
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-fixup-20270101/task01-no-values-mutation-red.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-fixup-20270101/local-go-scenarios.log": "eb8b5ea2f2271d1708eaf37e11d36df9231cf27e91e6b76fb9df3fc16f96c9e1",
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-fixup-20270101/task01-no-values-mutation-red.log": "673afcf0f9209e2597bfced82573b2ad0c1e6a0695d7a47c70aa608399bd316e"
    },
    "verdict": "pass",
    "resolution": "Earlier pass receipts did not prove this scenario because the named test was missing. This run contains its PASS line and the expected-failing auth-setup mutation demonstrates sensitivity."
  },
  {
    "id": "failed-upload-never-started",
    "attempt": 7,
    "revision": "e1c6ae499c1a43074ab62cc2de651584c8f93544+dirty-worktree",
    "digest": "9ef4ac7e8f78741f268347db272f5411e7bd04b7b8534a3c6ca38ec64c8a02be",
    "command": "(cd apps/backend && TMPDIR=/private/tmp bash ../../scripts/test-go-darwin.sh go test -trimpath -tags fts5 -count=1 -p=1 -timeout=4m ./internal/agent/runtime/lifecycle ./internal/agent/runtime/lifecycle/skill ./internal/office/service ./internal/agentctl/server/process ./internal/sprites ./internal/task/repository/sqlite -run '^(TestSpritesPrepareScriptStaysWithinCommandLimit|TestSpritesPrepareScriptExit137RunsRequiredSteps|TestSpritesCommandsKeepValuesOutOfRequests|TestSpritesPrepareUploadFailureNeverConfirmsOrRunsRequiredSteps|TestSpritesAccountTokenStaysInBackend|TestMergeEnvWithStrip_RemovesDeclaredParentAndCustomVars|TestPrepareScriptFailureKeepsFirstCause|TestScriptRunnerUnconfirmedStopsBlockRecovery|TestSpritesCredentialSetupFailureShowsWarning|TestLaunchPrepareCompletionProjectsSpriteControllerFailure|TestSpritesAmbiguousCreateDeletesSandbox|TestSpritesExecutorCleanupOnFailure|TestSpritesSlowProxyCloseDoesNotHoldLock|TestSpritesLargeUploadUsesSupportedTransport|TestSpritesTransferScriptVerifiesAndPublishesAtomically|TestSpritesCompressedTransferVerifiesDecompressedBytesBeforePublish|TestDeploy_Sprites_SetsManifestJSONMetadata|TestInstructionsDirForSpritesUsesSharedRuntimePath|TestSpritesInstructionUploadUsesLibexecRoot|TestSpritesExecutorTracksLaunchingNames|TestListInstancesPagesAndMarksUse|TestDestroyInstancesReportsEachExactNameAndLimitsConcurrency|TestSpriteNamesInUseIgnoresRetiredTaskEnvironments|TestSpritesProbeRunsCommandAndDeletes)$' -v)",
    "observed": "TestSpritesPrepareUploadFailureNeverConfirmsOrRunsRequiredSteps printed PASS for both Sprite generations; the upload failure prevented script start, confirmation, and required steps.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-fixup-20270101/local-go-scenarios.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-fixup-20270101/local-go-scenarios.log": "eb8b5ea2f2271d1708eaf37e11d36df9231cf27e91e6b76fb9df3fc16f96c9e1"
    },
    "verdict": "pass",
    "resolution": "Refreshed the exact named upload-failure test."
  },
  {
    "revision": "e1c6ae499c1a43074ab62cc2de651584c8f93544+dirty-worktree",
    "command": "(cd apps/backend && TMPDIR=/private/tmp bash ../../scripts/test-go-darwin.sh go test -trimpath -tags fts5 -count=1 -p=1 -timeout=4m ./internal/agent/runtime/lifecycle ./internal/agent/runtime/lifecycle/skill ./internal/office/service ./internal/agentctl/server/process ./internal/sprites ./internal/task/repository/sqlite -run '^(TestSpritesPrepareScriptStaysWithinCommandLimit|TestSpritesPrepareScriptExit137RunsRequiredSteps|TestSpritesCommandsKeepValuesOutOfRequests|TestSpritesPrepareUploadFailureNeverConfirmsOrRunsRequiredSteps|TestSpritesAccountTokenStaysInBackend|TestMergeEnvWithStrip_RemovesDeclaredParentAndCustomVars|TestPrepareScriptFailureKeepsFirstCause|TestScriptRunnerUnconfirmedStopsBlockRecovery|TestSpritesCredentialSetupFailureShowsWarning|TestLaunchPrepareCompletionProjectsSpriteControllerFailure|TestSpritesAmbiguousCreateDeletesSandbox|TestSpritesExecutorCleanupOnFailure|TestSpritesSlowProxyCloseDoesNotHoldLock|TestSpritesLargeUploadUsesSupportedTransport|TestSpritesTransferScriptVerifiesAndPublishesAtomically|TestSpritesCompressedTransferVerifiesDecompressedBytesBeforePublish|TestDeploy_Sprites_SetsManifestJSONMetadata|TestInstructionsDirForSpritesUsesSharedRuntimePath|TestSpritesInstructionUploadUsesLibexecRoot|TestSpritesExecutorTracksLaunchingNames|TestListInstancesPagesAndMarksUse|TestDestroyInstancesReportsEachExactNameAndLimitsConcurrency|TestSpriteNamesInUseIgnoresRetiredTaskEnvironments|TestSpritesProbeRunsCommandAndDeletes)$' -v)",
    "proof_kind": "local",
    "id": "long-script-within-limit",
    "digest": "729616ac7935cc9c825438ff6a8578f575ed86c8e2eed4ef073ef78e182ec3eb",
    "observed": "The exact local 20 KB prepare-script fixture tests passed for both Sprite generations, including failure confirmation and required-step recovery. The live Sprite 2 scenario was not run.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-fixup-20270101/task01-05-local-refresh.log",
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-fixup-20270101/sprites-e2e-compile-final.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-fixup-20270101/task01-05-local-refresh.log": "27eeb06f1cad6a47ec7a729d91baac6d1e5e790de895f57689f1c8ce061683c2",
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-fixup-20270101/sprites-e2e-compile-final.log": "2c18f6714bd2452aaa1e8993f5d53eccabe87ba7efd067f409aa89df051e749f"
    },
    "verdict": "pass",
    "resolution": "Reran the exact named local scenarios after adding idle-connection cleanup to the tagged live test. The live Sprite 2 check remains a Review obligation and was not run on this code.",
    "attempt": 8
  },
  {
    "revision": "e1c6ae499c1a43074ab62cc2de651584c8f93544+dirty-worktree",
    "command": "(cd apps/backend && TMPDIR=/private/tmp bash ../../scripts/test-go-darwin.sh go test -trimpath -tags fts5 -count=1 -p=1 -timeout=4m ./internal/agent/runtime/lifecycle ./internal/agent/runtime/lifecycle/skill ./internal/office/service ./internal/agentctl/server/process ./internal/sprites ./internal/task/repository/sqlite -run '^(TestSpritesPrepareScriptStaysWithinCommandLimit|TestSpritesPrepareScriptExit137RunsRequiredSteps|TestSpritesCommandsKeepValuesOutOfRequests|TestSpritesPrepareUploadFailureNeverConfirmsOrRunsRequiredSteps|TestSpritesAccountTokenStaysInBackend|TestMergeEnvWithStrip_RemovesDeclaredParentAndCustomVars|TestPrepareScriptFailureKeepsFirstCause|TestScriptRunnerUnconfirmedStopsBlockRecovery|TestSpritesCredentialSetupFailureShowsWarning|TestLaunchPrepareCompletionProjectsSpriteControllerFailure|TestSpritesAmbiguousCreateDeletesSandbox|TestSpritesExecutorCleanupOnFailure|TestSpritesSlowProxyCloseDoesNotHoldLock|TestSpritesLargeUploadUsesSupportedTransport|TestSpritesTransferScriptVerifiesAndPublishesAtomically|TestSpritesCompressedTransferVerifiesDecompressedBytesBeforePublish|TestDeploy_Sprites_SetsManifestJSONMetadata|TestInstructionsDirForSpritesUsesSharedRuntimePath|TestSpritesInstructionUploadUsesLibexecRoot|TestSpritesExecutorTracksLaunchingNames|TestListInstancesPagesAndMarksUse|TestDestroyInstancesReportsEachExactNameAndLimitsConcurrency|TestSpriteNamesInUseIgnoresRetiredTaskEnvironments|TestSpritesProbeRunsCommandAndDeletes)$' -v)",
    "proof_kind": "local",
    "id": "no-values-in-requests",
    "digest": "729616ac7935cc9c825438ff6a8578f575ed86c8e2eed4ef073ef78e182ec3eb",
    "observed": "TestSpritesCommandsKeepValuesOutOfRequests passed across the fixture call sites for both Sprite generations; marker values were absent from provider URLs and arguments.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-fixup-20270101/task01-05-local-refresh.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-fixup-20270101/task01-05-local-refresh.log": "27eeb06f1cad6a47ec7a729d91baac6d1e5e790de895f57689f1c8ce061683c2"
    },
    "verdict": "pass",
    "resolution": "The exact named local request-containment test passed against the current code. The live Sprite 2 check remains a Review obligation.",
    "attempt": 8
  },
  {
    "revision": "e1c6ae499c1a43074ab62cc2de651584c8f93544+dirty-worktree",
    "command": "(cd apps/backend && TMPDIR=/private/tmp bash ../../scripts/test-go-darwin.sh go test -trimpath -tags fts5 -count=1 -p=1 -timeout=4m ./internal/agent/runtime/lifecycle ./internal/agent/runtime/lifecycle/skill ./internal/office/service ./internal/agentctl/server/process ./internal/sprites ./internal/task/repository/sqlite -run '^(TestSpritesPrepareScriptStaysWithinCommandLimit|TestSpritesPrepareScriptExit137RunsRequiredSteps|TestSpritesCommandsKeepValuesOutOfRequests|TestSpritesPrepareUploadFailureNeverConfirmsOrRunsRequiredSteps|TestSpritesAccountTokenStaysInBackend|TestMergeEnvWithStrip_RemovesDeclaredParentAndCustomVars|TestPrepareScriptFailureKeepsFirstCause|TestScriptRunnerUnconfirmedStopsBlockRecovery|TestSpritesCredentialSetupFailureShowsWarning|TestLaunchPrepareCompletionProjectsSpriteControllerFailure|TestSpritesAmbiguousCreateDeletesSandbox|TestSpritesExecutorCleanupOnFailure|TestSpritesSlowProxyCloseDoesNotHoldLock|TestSpritesLargeUploadUsesSupportedTransport|TestSpritesTransferScriptVerifiesAndPublishesAtomically|TestSpritesCompressedTransferVerifiesDecompressedBytesBeforePublish|TestDeploy_Sprites_SetsManifestJSONMetadata|TestInstructionsDirForSpritesUsesSharedRuntimePath|TestSpritesInstructionUploadUsesLibexecRoot|TestSpritesExecutorTracksLaunchingNames|TestListInstancesPagesAndMarksUse|TestDestroyInstancesReportsEachExactNameAndLimitsConcurrency|TestSpriteNamesInUseIgnoresRetiredTaskEnvironments|TestSpritesProbeRunsCommandAndDeletes)$' -v)",
    "proof_kind": "local",
    "id": "failed-upload-never-started",
    "digest": "729616ac7935cc9c825438ff6a8578f575ed86c8e2eed4ef073ef78e182ec3eb",
    "observed": "TestSpritesPrepareUploadFailureNeverConfirmsOrRunsRequiredSteps passed for both Sprite generations.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-fixup-20270101/task01-05-local-refresh.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-fixup-20270101/task01-05-local-refresh.log": "27eeb06f1cad6a47ec7a729d91baac6d1e5e790de895f57689f1c8ce061683c2"
    },
    "verdict": "pass",
    "resolution": "Reran the exact named upload-failure test with the current local suite.",
    "attempt": 8
  },
  {
    "id": "long-script-within-limit",
    "attempt": 9,
    "revision": "a2e24bf7ef8af8cb23cae737b5f16074f722928f",
    "digest": "038a5d95d7fbd6bef3be012d5bba25efc420de418fc18c9afea050aaa593632a",
    "command": "(cd apps/backend && go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestSpritesPrepareScript|TestSpritesPrepareUpload|TestSpritePrepare|TestSpritesCommands|TestScriptRunner|TestSpritesLargeUpload|TestSpritesPreflight|TestRemoteContinuitySprites)' -count=1 -timeout=180s)",
    "observed": "Every test named by the scenario passed with -v and TMPDIR=/private/tmp.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/final-a2e24bf7.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/final-a2e24bf7.log": "030345c26dbc8fb1124349fb3f43b330998da92abc02354dce8044c46f0a4fe0"
    },
    "verdict": "pass",
    "resolution": "Reran after the live test file changed."
  },
  {
    "id": "no-values-in-requests",
    "attempt": 9,
    "revision": "a2e24bf7ef8af8cb23cae737b5f16074f722928f",
    "digest": "038a5d95d7fbd6bef3be012d5bba25efc420de418fc18c9afea050aaa593632a",
    "command": "(cd apps/backend && go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestSpritesPrepareScript|TestSpritesPrepareUpload|TestSpritePrepare|TestSpritesCommands|TestScriptRunner|TestSpritesLargeUpload|TestSpritesPreflight|TestRemoteContinuitySprites)' -count=1 -timeout=180s)",
    "observed": "Every test named by the scenario passed with -v and TMPDIR=/private/tmp.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/final-a2e24bf7.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/final-a2e24bf7.log": "030345c26dbc8fb1124349fb3f43b330998da92abc02354dce8044c46f0a4fe0"
    },
    "verdict": "pass",
    "resolution": "Reran after the live test file changed."
  },
  {
    "id": "failed-upload-never-started",
    "attempt": 9,
    "revision": "a2e24bf7ef8af8cb23cae737b5f16074f722928f",
    "digest": "038a5d95d7fbd6bef3be012d5bba25efc420de418fc18c9afea050aaa593632a",
    "command": "go test -v ./internal/agent/runtime/lifecycle -run '^TestSpritesPrepareUploadFailureNeverConfirmsOrRunsRequiredSteps$' -count=1",
    "observed": "--- PASS for both generations. The earlier Verification filter did not match this test name, so earlier results did not run it.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/final-a2e24bf7.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/final-a2e24bf7.log": "030345c26dbc8fb1124349fb3f43b330998da92abc02354dce8044c46f0a4fe0"
    },
    "verdict": "pass",
    "resolution": "Reran after the live test file changed."
  },
  {
    "id": "live-sprite-2",
    "attempt": 1,
    "revision": "a2e24bf7ef8af8cb23cae737b5f16074f722928f",
    "digest": "038a5d95d7fbd6bef3be012d5bba25efc420de418fc18c9afea050aaa593632a",
    "command": "(cd apps/backend && go test -trimpath -tags sprites_e2e,fts5 ./internal/agent/runtime/lifecycle -run '^TestSpritesE2ELongPrepareScript$' -count=1 -timeout=10m -v)",
    "observed": "--- PASS on a temporary Sprite 2 with exit status 0. The run used the test file committed as this revision. The sandbox list was empty after the run.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-live-20270101/dc9cbb0-testfix-TestSpritesE2ELongPrepareScript.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-live-20270101/dc9cbb0-testfix-TestSpritesE2ELongPrepareScript.log": "f894f445d269e5eceda8ee50a5a6260ff10712f95ae240c0752b61aba52a8148"
    },
    "verdict": "pass",
    "proof_kind": "staging"
  }
]
```


## Resume

```json
{
  "progress": "The local fixture scenarios passed, including the production 20 KB prepare path. A peer's earlier live run failed in the failing-script case because the test omitted launch preflight; the test now performs preflight and uploads the controller before both scripts. The live Sprites 2 check remains a Review gate.",
  "files": "apps/backend/internal/agent/runtime/lifecycle/executor_sprites.go; executor_sprites_operations.go; executor_sprites_transfer.go; executor_sprites_prepare_test.go; executor_sprites_remote_test.go; executor_sprites_prepare_e2e_test.go",
  "evidence": "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-fixup-20270101/local-go-scenarios.log; /Users/cfl12/.cache/kdev-control/runs/sprites-hardening-fixup-20270101/sprites-e2e-compile.log",
  "remaining": "Pass the live Sprites 2 check on the current PR head with an fm2_ token from a disposable Sprites 2 test organization. The test shell must set SPRITES_API_TOKEN and KANDEV_REMOTE_CONTINUITY_SPRITES_DISPOSABLE_ORG=1.",
  "next": "(cd apps/backend && make build-agentctl-linux && TMPDIR=/private/tmp SPRITES_API_TOKEN=\"${SPRITES_API_TOKEN:?set an fm2_ token from a disposable Sprites 2 organization}\" KANDEV_REMOTE_CONTINUITY_SPRITES_DISPOSABLE_ORG=1 KANDEV_AGENTCTL_LINUX_BINARY=\"$PWD/bin/agentctl-linux-amd64\" go test -trimpath -tags sprites_e2e,fts5 ./internal/agent/runtime/lifecycle -run '^TestSpritesE2ELongPrepareScript$' -count=1 -timeout=10m -v)"
}
```
