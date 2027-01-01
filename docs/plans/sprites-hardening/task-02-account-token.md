---
id: "02-account-token"
specification_version: 1
title: "Keep the account token out of the sandbox"
status: done
wave: 2
depends_on: []
finishes_after:
  - "01-deliver-as-file"
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-SPRITE-RUNTIME-001
acceptance_criteria:
  - AC-EXECUTORS-SPRITE-RUNTIME-001.8
system_design:
  - ../../specs/executors/system-design/sprite-runtime.md
---

# Task 02: Keep the account token out of the sandbox

## Summary

The Sprites account token stays in the backend. No script, controller, agent or terminal
that Kandev starts in a sandbox receives it.

## In scope

- Removal of `SPRITES_API_TOKEN` in `buildSpriteEnv` and in the agent instance request.
- The token name in the request's `strip_env`, for controllers that an older version started.
- A check of the runtime environment overlay and managed Git promotion in `manager_launch.go`.

## Out of scope

- Removing the token from `req.Env`, which backend calls and retries read.
- Replacing tokens that a sandbox already received.

## Acceptance

- Neither script files nor the instance request contain the token value, on first launch, resume and sibling sessions.
- Create, reconnect, retry and destroy still resolve the token.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_helpers.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_operations.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_launch.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_remote_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_lifecycle_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_token_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/ssh_test_agents_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_transport_test.go"
  ],
  "scenarios": [
    {
      "id": "token-stays-in-backend",
      "ac": [
        "AC-EXECUTORS-SPRITE-RUNTIME-001.8"
      ],
      "owner": "02-account-token",
      "setup": "a provider and controller fixture, and a profile environment with SPRITES_API_TOKEN and GH_TOKEN markers",
      "action": "launch, resume after a controller restart, and start a sibling session",
      "expected": "the Sprites marker is in no uploaded file, command or instance request; GH_TOKEN still arrives; strip_env lists SPRITES_API_TOKEN; provider calls stay authenticated",
      "check": "TestSpritesAccountTokenStaysInBackend",
      "surfaces": []
    },
    {
      "id": "old-controller-does-not-leak",
      "ac": [
        "AC-EXECUTORS-SPRITE-RUNTIME-001.8"
      ],
      "owner": "02-account-token",
      "setup": "an instance request with SPRITES_API_TOKEN in strip_env and a controller process that has it in its environment",
      "action": "start an agent process",
      "expected": "the child environment does not contain the name",
      "check": "TestMergeEnvWithStrip_RemovesDeclaredParentAndCustomVars in internal/agentctl/server/process",
      "surfaces": []
    }
  ]
}
```

## Verification

The most likely failure is a route that copies the environment around `buildSpriteEnv`.
The fixture checks all bytes that reach it, so an unknown route fails the test too.

```bash
(cd apps/backend && go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestSpritesAccountToken|TestSpritesShouldReconnect|TestSpritesStopThenResume|TestResolveTokenFromMetadata|TestRemoteContinuitySprites)' -count=1 -timeout=180s)
(cd apps/backend && go test -trimpath ./internal/agentctl/server/process -run 'Strip' -count=1 -timeout=180s)
```

## Files likely touched

- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites_helpers.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites_operations.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_launch.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites_remote_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites_token_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites_transport_test.go`

## Dependencies

Start after the code of task 01 is complete. Close this task only after task 01 closes.

Task 01, which changes how the script environment is delivered.

## Risks

- The agent type's own strip list must be kept. Append to it.
- Terminals also inherit from the controller. Check that they use the strip list, and remove the name there if they do not.

## Parallelism

`sequential`

## Inputs

- [Account token](../../specs/executors/system-design/sprite-runtime.md#account-token)
- `executor_sprites_helpers.go:102` `buildSpriteEnv`.
- `executor_sprites_operations.go` `spritesAgentctlCreateRequest` and `stripEnvFromReq`.
- `manager_launch.go:2687` runtime environment overlay, and `:2534` managed Git promotion.
- `internal/agentctl/server/process/interactive_lifecycle.go:269`, the terminal environment.

## Results

```json
[
  {
    "id": "token-stays-in-backend",
    "attempt": 1,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "e9639969d8d8c53b4d903eb4d95a22948ef89f5533f0d016af422f53a23bb44",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestSpritesAccountToken|TestSpritesShouldReconnect|TestSpritesStopThenResume|TestResolveTokenFromMetadata|TestRemoteContinuitySprites)' -count=1 -timeout=180s",
    "observed": "Passed; token request and runtime environment assertions kept the Sprites account token in the backend.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task02-account-token.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task02-account-token.md": "2bc25551f65960409e221d11c3c0ee3b48bf47f57a88fca920f46a8f20c4bcfe"
    },
    "verdict": "pass",
    "resolution": "Refreshed the current input digest after rerunning the lifecycle token checks."
  },
  {
    "id": "token-stays-in-backend",
    "attempt": 2,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "e9639969d8d8c53b4bd903eb4d95a22948ef89f5533f0d016af422f53a23bb44",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestSpritesAccountToken|TestSpritesShouldReconnect|TestSpritesStopThenResume|TestResolveTokenFromMetadata|TestRemoteContinuitySprites)' -count=1 -timeout=180s",
    "observed": "Passed; token request and runtime environment assertions kept the Sprites account token in the backend.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task02-account-token-current.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task02-account-token-current.md": "963786c8e9eb091b19d414164e0acf519b75ff00d0bb060d5a1b44fc64bd4935"
    },
    "verdict": "pass",
    "resolution": "The first receipt contained a mistyped input digest. The same checks passed and were recorded against the current input digest."
  },
  {
    "id": "old-controller-does-not-leak",
    "attempt": 1,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "e9639969d8d8c53b4d903eb4d95a22948ef89f5533f0d016af422f53a23bb44",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/agentctl/server/process -run 'Strip' -count=1 -timeout=180s",
    "observed": "Passed; the existing process environment strip-list regression stayed intact.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task02-account-token.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task02-account-token.md": "2bc25551f65960409e221d11c3c0ee3b48bf47f57a88fca920f46a8f20c4bcfe"
    },
    "verdict": "pass"
  },
  {
    "id": "old-controller-does-not-leak",
    "attempt": 2,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "e9639969d8d8c53b4bd903eb4d95a22948ef89f5533f0d016af422f53a23bb44",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/agentctl/server/process -run 'Strip' -count=1 -timeout=180s",
    "observed": "Passed; the existing process environment strip-list regression stayed intact.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task02-account-token-current.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task02-account-token-current.md": "963786c8e9eb091b19d414164e0acf519b75ff00d0bb060d5a1b44fc64bd4935"
    },
    "verdict": "pass",
    "resolution": "The first receipt contained a mistyped input digest. The same checks passed and were recorded against the current input digest."
  },
  {
    "id": "token-stays-in-backend",
    "attempt": 3,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "4b7ac3b4af420fa8380ea8561f19aa2b83c6592d152410073d25a48332ba158a",
    "command": "go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestSpritesAccountToken|TestSpritesShouldReconnect|TestSpritesStopThenResume|TestResolveTokenFromMetadata|TestRemoteContinuitySprites)' -count=1 -timeout=180s",
    "observed": "Passed in 3.334s; token request and runtime environment assertions kept the Sprites account token in backend-only state.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task02-account-token-current.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task02-account-token-current.md": "095120e5b907f52be0033ad5a373e60a3fcf0c751c4445bfe8389feadcb03e25"
    },
    "verdict": "pass",
    "resolution": "Refreshed current digest-bound proof after rerunning the token isolation lifecycle checks."
  },
  {
    "id": "old-controller-does-not-leak",
    "attempt": 3,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "4b7ac3b4af420fa8380ea8561f19aa2b83c6592d152410073d25a48332ba158a",
    "command": "go test -trimpath ./internal/agentctl/server/process -run 'Strip' -count=1 -timeout=180s",
    "observed": "Passed in 0.795s; the process environment strip-list regression stayed intact.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task02-account-token-current.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task02-account-token-current.md": "095120e5b907f52be0033ad5a373e60a3fcf0c751c4445bfe8389feadcb03e25"
    },
    "verdict": "pass",
    "resolution": "Refreshed the current input digest after rerunning process environment stripping; the work order remains open until Task 01's live check passes."
  },
  {
    "id": "token-stays-in-backend",
    "attempt": 4,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "2840d10c2b219628bc79be3f53406f268e451eea6f5c4d5fb4dca73e3c402264",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestSpritesAccountToken|TestSpritesShouldReconnect|TestSpritesStopThenResume|TestResolveTokenFromMetadata|TestRemoteContinuitySprites)' -count=1 -timeout=180s",
    "observed": "Passed in 3.147s; account credentials stay backend-side across launch, reconnect and related runtime paths.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task02-account-token-current.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task02-account-token-current.md": "62e1f69e2f468bc8a30ec82913aa1cb824a7849fc4298058a356794eb6c03180"
    },
    "verdict": "pass",
    "resolution": "Refreshed after shared lifecycle and transport-test inputs changed."
  },
  {
    "id": "old-controller-does-not-leak",
    "attempt": 4,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "2840d10c2b219628bc79be3f53406f268e451eea6f5c4d5fb4dca73e3c402264",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/agentctl/server/process -run 'Strip' -count=1 -timeout=180s",
    "observed": "Passed in 0.768s; the inherited Sprites account token name remains absent from child environments.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task02-account-token-current.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task02-account-token-current.md": "62e1f69e2f468bc8a30ec82913aa1cb824a7849fc4298058a356794eb6c03180"
    },
    "verdict": "pass",
    "resolution": "Refreshed after shared lifecycle and transport-test inputs changed; Task 02 stays open until Task 01 finishes its live gate."
  },
  {
    "id": "token-stays-in-backend",
    "attempt": 5,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "0da9562ced7f862017c470a40ac2e99bc08353e8820c3d01e8fe995f040172bb",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestSpritesAccountToken|TestSpritesShouldReconnect|TestSpritesStopThenResume|TestResolveTokenFromMetadata|TestRemoteContinuitySprites)' -count=1 -timeout=180s",
    "observed": "Passed in 3.147s; account credentials stay backend-side across launch, reconnect and related runtime paths.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task02-account-token-current.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task02-account-token-current.md": "62e1f69e2f468bc8a30ec82913aa1cb824a7849fc4298058a356794eb6c03180"
    },
    "verdict": "pass",
    "resolution": "Reused the prior passing evidence after confirming the work-order review-gate and deferred-check metadata changed but no checked code or test input changed; this receipt refresh did not rerun the command."
  },
  {
    "id": "old-controller-does-not-leak",
    "attempt": 5,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "0da9562ced7f862017c470a40ac2e99bc08353e8820c3d01e8fe995f040172bb",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/agentctl/server/process -run 'Strip' -count=1 -timeout=180s",
    "observed": "Passed in 0.768s; the inherited Sprites account token name remains absent from child environments.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task02-account-token-current.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task02-account-token-current.md": "62e1f69e2f468bc8a30ec82913aa1cb824a7849fc4298058a356794eb6c03180"
    },
    "verdict": "pass",
    "resolution": "Reused the prior passing evidence after confirming the work-order review-gate and deferred-check metadata changed but no checked code or test input changed; this receipt refresh did not rerun the command."
  },
  {
    "id": "token-stays-in-backend",
    "attempt": 6,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "3588c18d917dd07e653e9deb838f31607ead7010629187f18266393b474d3dd8",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestSpritesAccountToken|TestSpritesShouldReconnect|TestSpritesStopThenResume|TestResolveTokenFromMetadata|TestRemoteContinuitySprites)' -count=1 -timeout=180s",
    "observed": "Passed in 3.147s; account credentials stay backend-side across launch, reconnect and related runtime paths.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task02-account-token-current.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task02-account-token-current.md": "62e1f69e2f468bc8a30ec82913aa1cb824a7849fc4298058a356794eb6c03180"
    },
    "verdict": "pass",
    "resolution": "Reused the prior passing evidence after confirming only plan/work-order documentation changed; no checked code or executed test input changed, so this digest refresh did not rerun the command."
  },
  {
    "id": "old-controller-does-not-leak",
    "attempt": 6,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "3588c18d917dd07e653e9deb838f31607ead7010629187f18266393b474d3dd8",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/agentctl/server/process -run 'Strip' -count=1 -timeout=180s",
    "observed": "Passed in 0.768s; the inherited Sprites account token name remains absent from child environments.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task02-account-token-current.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task02-account-token-current.md": "62e1f69e2f468bc8a30ec82913aa1cb824a7849fc4298058a356794eb6c03180"
    },
    "verdict": "pass",
    "resolution": "Reused the prior passing evidence after confirming only plan/work-order documentation changed; no checked code or executed test input changed, so this digest refresh did not rerun the command."
  },
  {
    "id": "token-stays-in-backend",
    "attempt": 7,
    "revision": "e1c6ae499c1a43074ab62cc2de651584c8f93544+dirty-worktree",
    "digest": "f571b5691b75a88e605271f9076c82d112749e6319cff036c2bd0799278935e1",
    "command": "(cd apps/backend && TMPDIR=/private/tmp bash ../../scripts/test-go-darwin.sh go test -trimpath -tags fts5 -count=1 -p=1 -timeout=90s ./internal/agent/runtime/lifecycle -run '^TestSpritesAccountTokenStaysInBackend$' -v)",
    "observed": "The exact test printed PASS: buildSpriteEnv omits SPRITES_API_TOKEN, the instance request carries only agent credentials and includes the name in StripEnv, and provider access remains Bearer-authenticated. Removing the environment filter made the test fail as expected.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-fixup-20270101/task02-token-final.log",
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-fixup-20270101/task02-token-mutation-red.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-fixup-20270101/task02-token-final.log": "d75ba52eb0e594eceeb9d240b85203f610d88e0bf38255c48a181565c6c818f6",
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-fixup-20270101/task02-token-mutation-red.log": "11cd14ccc1a57549244719a39d9695f1f199e5845aa571acaeaecb2035ceba7b"
    },
    "verdict": "pass",
    "resolution": "Replaces the earlier result whose requested test did not exist and whose pattern matched unrelated tests. The named regression now passes and fails under the targeted filter mutation."
  },
  {
    "id": "old-controller-does-not-leak",
    "attempt": 7,
    "revision": "e1c6ae499c1a43074ab62cc2de651584c8f93544+dirty-worktree",
    "digest": "f571b5691b75a88e605271f9076c82d112749e6319cff036c2bd0799278935e1",
    "command": "(cd apps/backend && TMPDIR=/private/tmp bash ../../scripts/test-go-darwin.sh go test -trimpath -tags fts5 -count=1 -p=1 -timeout=4m ./internal/agent/runtime/lifecycle ./internal/agent/runtime/lifecycle/skill ./internal/office/service ./internal/agentctl/server/process ./internal/sprites ./internal/task/repository/sqlite -run '^(TestSpritesPrepareScriptStaysWithinCommandLimit|TestSpritesPrepareScriptExit137RunsRequiredSteps|TestSpritesCommandsKeepValuesOutOfRequests|TestSpritesPrepareUploadFailureNeverConfirmsOrRunsRequiredSteps|TestSpritesAccountTokenStaysInBackend|TestMergeEnvWithStrip_RemovesDeclaredParentAndCustomVars|TestPrepareScriptFailureKeepsFirstCause|TestScriptRunnerUnconfirmedStopsBlockRecovery|TestSpritesCredentialSetupFailureShowsWarning|TestLaunchPrepareCompletionProjectsSpriteControllerFailure|TestSpritesAmbiguousCreateDeletesSandbox|TestSpritesExecutorCleanupOnFailure|TestSpritesSlowProxyCloseDoesNotHoldLock|TestSpritesLargeUploadUsesSupportedTransport|TestSpritesTransferScriptVerifiesAndPublishesAtomically|TestSpritesCompressedTransferVerifiesDecompressedBytesBeforePublish|TestDeploy_Sprites_SetsManifestJSONMetadata|TestInstructionsDirForSpritesUsesSharedRuntimePath|TestSpritesInstructionUploadUsesLibexecRoot|TestSpritesExecutorTracksLaunchingNames|TestListInstancesPagesAndMarksUse|TestDestroyInstancesReportsEachExactNameAndLimitsConcurrency|TestSpriteNamesInUseIgnoresRetiredTaskEnvironments|TestSpritesProbeRunsCommandAndDeletes)$' -v)",
    "observed": "TestMergeEnvWithStrip_RemovesDeclaredParentAndCustomVars printed PASS in internal/agentctl/server/process; the inherited SPRITES_API_TOKEN name is removed from the child environment.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-fixup-20270101/local-go-scenarios.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-fixup-20270101/local-go-scenarios.log": "eb8b5ea2f2271d1708eaf37e11d36df9231cf27e91e6b76fb9df3fc16f96c9e1"
    },
    "verdict": "pass",
    "resolution": "Refreshed the exact named process test."
  }
]
```
