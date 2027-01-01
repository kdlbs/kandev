---
id: "01-deliver-as-file"
specification_version: 1
title: "Deliver Sprites commands as private files"
status: in_progress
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
      "check": "TestSpritesCommandsKeepValuesOutOfRequests",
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
      "check": "TestScriptRunnerSkipsConfirmWhenScriptNeverStarted",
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
(cd apps/backend && go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestSpritesPrepareScript|TestSpritePrepare|TestSpritesCommands|TestScriptRunner|TestSpritesLargeUpload|TestSpritesPreflight|TestRemoteContinuitySprites)' -count=1 -timeout=180s)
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
- `executor_sprites_transfer.go`: `writeFileWithRetry`, to reuse with allowed root `/tmp`; the `env` query use in the four command branches.
- Call sites: `runAuthSetupScripts` in `executor_sprites_credentials.go`, `executor_sprites_controller.go:317`, `executor_sprites.go` `preflightGitHubCredentialBroker`, `executor_sprites_lifecycle.go:145`.
- `script_runner.go`: `buildScriptRunnerInvocation` and `runScriptWithConfirmation`.

## Deferred live check

`live-sprite-2` has **not run**. 3 earlier entries recorded it as blocked because the
token and the disposable-organization variable were missing. No provider request was
made. They were removed from Results because they are not test attempts. The user
approved moving the check from Implement to Review on 2027-01-01. It must pass there.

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
  }
]
```


## Resume

```json
{
  "progress": "The local fixture scenarios passed, including the production 20 KB prepare path. The live Sprites 2 check has not run and is a Review gate under the user-approved 2027-01-01 deferral.",
  "files": "apps/backend/internal/agent/runtime/lifecycle/executor_sprites.go; executor_sprites_operations.go; executor_sprites_transfer.go; executor_sprites_prepare_test.go; executor_sprites_prepare_e2e_test.go",
  "evidence": "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task01-delivery-current.md",
  "remaining": "Run the live Sprites 2 check with an fm2_ token from a disposable Sprites 2 test organization; the test shell must set SPRITES_API_TOKEN and KANDEV_REMOTE_CONTINUITY_SPRITES_DISPOSABLE_ORG=1.",
  "next": "(cd apps/backend && SPRITES_API_TOKEN=\"${SPRITES_API_TOKEN:?set an fm2_ token from a disposable Sprites 2 organization}\" KANDEV_REMOTE_CONTINUITY_SPRITES_DISPOSABLE_ORG=1 go test -trimpath -tags sprites_e2e,fts5 ./internal/agent/runtime/lifecycle -run '^TestSpritesE2ELongPrepareScript$' -count=1 -timeout=10m -v)"
}
```
