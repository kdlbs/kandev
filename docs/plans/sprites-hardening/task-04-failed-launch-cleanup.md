---
id: "04-failed-launch-cleanup"
specification_version: 1
title: "Clean up after a failed first launch"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-SPRITE-RUNTIME-001
acceptance_criteria:
  - AC-EXECUTORS-SPRITE-RUNTIME-001.10
system_design:
  - ../../specs/executors/system-design/sprite-runtime.md
---

# Task 04: Clean up after a failed first launch

## Summary

A failed first launch does not leave a billed sandbox without telling the user, and one slow
connection close does not delay other Sprites tasks.

## In scope

- Delete by name after an ambiguous create error.
- Bounded delete retries, and a warning on the create step with the name of a sandbox that remains.
- Close proxy sessions after the executor lock is released.

## Out of scope

- A background job that searches for old sandboxes. The profile's list covers them.
- Reconnect failures, which keep the sandbox.

## Acceptance

- After any create error except a definite refusal, Kandev deletes the sandbox or the launch error names it.
- No code waits on a proxy session while it holds the executor lock.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_backend.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_operations.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_resources.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_lifecycle.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_lifecycle_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_remote_test.go"
  ],
  "scenarios": [
    {
      "id": "ambiguous-create-is-deleted",
      "ac": [
        "AC-EXECUTORS-SPRITE-RUNTIME-001.10"
      ],
      "owner": "04-failed-launch-cleanup",
      "setup": "a provider fixture that creates the sandbox and then drops the create response, once before and once after the first delete request",
      "action": "launch",
      "expected": "the sandbox is deleted by its exact name, the token cache entry is removed, and a 401, 403 or 422 create response sends no delete",
      "check": "TestSpritesAmbiguousCreateDeletesSandbox",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "unconfirmed-delete-is-named",
      "ac": [
        "AC-EXECUTORS-SPRITE-RUNTIME-001.10"
      ],
      "owner": "04-failed-launch-cleanup",
      "setup": "a launch that fails after creation and a provider that answers every delete with HTTP 500",
      "action": "launch",
      "expected": "at most three delete requests run within 15 seconds, also after cancellation; the create step has a warning with the sandbox name; a failed reconnect sends no delete",
      "check": "TestSpritesExecutorCleanupOnFailure",
      "surfaces": []
    },
    {
      "id": "slow-close-does-not-block",
      "ac": [
        "AC-EXECUTORS-SPRITE-RUNTIME-001.10"
      ],
      "owner": "04-failed-launch-cleanup",
      "setup": "a proxy session that does not finish closing",
      "action": "clean up that instance while another instance reads its token",
      "expected": "the second operation returns without waiting for the close",
      "check": "TestSpritesSlowProxyCloseDoesNotHoldLock",
      "surfaces": []
    }
  ]
}
```

## Verification

The most likely failure is a delete that hits a sandbox that an earlier launch owns. The
fixture therefore rejects any name except the one that this attempt generated.

```bash
(cd apps/backend && go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestSpritesAmbiguousCreate|TestSpritesExecutorCleanup|TestSpritesSlowProxy|TestSpritesStop|TestSpritesShouldReconnect|TestSpritesCreateInstance)' -count=1 -timeout=180s)
(cd apps/backend && go test -race -trimpath ./internal/agent/runtime/lifecycle -run '^(TestSpritesSlowProxy|TestSpritesExecutorCleanup)' -count=1 -timeout=180s)
```

## Files likely touched

- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites_operations.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites_resources.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites_lifecycle.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites_lifecycle_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites_remote_test.go`

## Dependencies

None.

## Risks

- `sprite.Destroy()` has no context parameter. Use the client call that accepts one, or bound it in the helper.
- The create step's warning must be published before the launch result is recorded.

## Parallelism

`sequential`

## Inputs

- [Failed first launch](../../specs/executors/system-design/sprite-runtime.md#failed-first-launch)
- `executor_sprites_operations.go:56` `createSprite` and `executor_sprites_resources.go:105` `createSpriteWithResources`.
- `executor_sprites_lifecycle.go:347` `cleanupOnFailure`, which returns early without a sprite, and `:43`, `:375` `closeProxySession` under the lock.
- `setupPortForwarding`, which already closes outside the lock.

## Results

```json
[
  {
    "id": "ambiguous-create-is-deleted",
    "attempt": 1,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "8e2be81122f229e040d958f168df78b0380a3f972628d3e46ecd731cd3ae4507",
    "command": "go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestSpritesAmbiguousCreateDeletesSandbox|TestSpritesExecutorCleanupOnFailure|TestSpritesSlowProxyCloseDoesNotHoldLock)$' -count=1 -timeout=180s",
    "observed": "The provider fixture dropped the create response before cleanup and also committed a sandbox after the first delete returned 404. The executor deleted only the exact generated name on both paths; HTTP 401, 403, and 422 refusals issued no delete.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task04-cleanup.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task04-cleanup.md": "4d7fdfb831fe690f8e073c6b755824a1e03db5d3d96ad765ba7812c376d2247e"
    },
    "verdict": "pass"
  },
  {
    "id": "ambiguous-create-is-deleted",
    "attempt": 2,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "b44c58fa6447e6d9ade15cbcb033ad9e494b4979b7a4cc6dd5044b1d1d1a9aef",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestSpritesAmbiguousCreate|TestSpritesExecutorCleanup|TestSpritesSlowProxy|TestSpritesStop|TestSpritesShouldReconnect|TestSpritesCreateInstance)' -count=1 -timeout=180s",
    "observed": "Refreshed on the current checkout: dropped create responses and late-created resources were deleted only by their exact generated name; HTTP 401, 403 and 422 refusals issued no delete.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task04-cleanup.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task04-cleanup.md": "6ec898b9f908d1193b0cd5856cdae11970c6eb1fe95c77ec30361795a4670a3a"
    },
    "verdict": "pass",
    "resolution": "The earlier receipt was stale after Task05 changed a shared lifecycle input; this rerun binds the current inputs and passed."
  },
  {
    "id": "unconfirmed-delete-is-named",
    "attempt": 1,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "8e2be81122f229e040d958f168df78b0380a3f972628d3e46ecd731cd3ae4507",
    "command": "go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestSpritesAmbiguousCreate|TestSpritesExecutorCleanup|TestSpritesSlowProxy|TestSpritesStop|TestSpritesShouldReconnect|TestSpritesCreateInstance)' -count=1 -timeout=180s",
    "observed": "A canceled launch context did not cancel cleanup; the helper made three exact-name delete attempts. When a later launch step failed and all deletes returned HTTP 500, CreateInstance returned an error naming the sandbox and emitted a create-step warning naming it.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task04-cleanup.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task04-cleanup.md": "4d7fdfb831fe690f8e073c6b755824a1e03db5d3d96ad765ba7812c376d2247e"
    },
    "verdict": "pass"
  },
  {
    "id": "unconfirmed-delete-is-named",
    "attempt": 2,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "b44c58fa6447e6d9ade15cbcb033ad9e494b4979b7a4cc6dd5044b1d1d1a9aef",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestSpritesAmbiguousCreate|TestSpritesExecutorCleanup|TestSpritesSlowProxy|TestSpritesStop|TestSpritesShouldReconnect|TestSpritesCreateInstance)' -count=1 -timeout=180s",
    "observed": "Refreshed on the current checkout: canceled cleanup retried; when a later launch step failed and deletes returned HTTP 500, the launch error and create-step warning named the remaining sandbox.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task04-cleanup.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task04-cleanup.md": "6ec898b9f908d1193b0cd5856cdae11970c6eb1fe95c77ec30361795a4670a3a"
    },
    "verdict": "pass",
    "resolution": "The earlier receipt was stale after Task05 changed a shared lifecycle input; this rerun binds the current inputs and passed."
  },
  {
    "id": "slow-close-does-not-block",
    "attempt": 1,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "8e2be81122f229e040d958f168df78b0380a3f972628d3e46ecd731cd3ae4507",
    "command": "go test -race -trimpath ./internal/agent/runtime/lifecycle -run '^(TestSpritesSlowProxy|TestSpritesExecutorCleanup)' -count=1 -timeout=180s",
    "observed": "A proxy close blocked on its completion channel while a second instance read its cached token without waiting; the race-enabled check passed.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task04-cleanup.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task04-cleanup.md": "4d7fdfb831fe690f8e073c6b755824a1e03db5d3d96ad765ba7812c376d2247e"
    },
    "verdict": "pass"
  },
  {
    "id": "slow-close-does-not-block",
    "attempt": 2,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "b44c58fa6447e6d9ade15cbcb033ad9e494b4979b7a4cc6dd5044b1d1d1a9aef",
    "command": "TMPDIR=/private/tmp go test -race -trimpath ./internal/agent/runtime/lifecycle -run '^(TestSpritesSlowProxy|TestSpritesExecutorCleanup)' -count=1 -timeout=180s",
    "observed": "Refreshed with the race detector: another instance read its cached token while the proxy close was waiting; cleanup finished after close completed.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task04-cleanup.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task04-cleanup.md": "6ec898b9f908d1193b0cd5856cdae11970c6eb1fe95c77ec30361795a4670a3a"
    },
    "verdict": "pass",
    "resolution": "The earlier receipt was stale after Task05 changed a shared lifecycle input; this rerun binds the current inputs and passed."
  },
  {
    "id": "ambiguous-create-is-deleted",
    "attempt": 3,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "d80a41110dc19d9e82534767732c69a96f0243caffc6509e3440891b588dbd48",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestSpritesAmbiguousCreate|TestSpritesExecutorCleanup|TestSpritesSlowProxy|TestSpritesStop|TestSpritesShouldReconnect|TestSpritesCreateInstance)' -count=1 -timeout=180s",
    "observed": "Refreshed after Task06 changed shared lifecycle inputs. Exact-name cleanup and definite refusal cases passed; canceled cleanup retried and an unconfirmed cleanup named the remaining sandbox.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task04-cleanup.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task04-cleanup.md": "fb01fb142fbf4ae583fadd6ff810f216f7eaea187e5e35304ee3e567492c0cf6"
    },
    "verdict": "pass",
    "resolution": "Refreshed the current shared lifecycle input set after Task06 changed it; the focused regression suite passed."
  },
  {
    "id": "unconfirmed-delete-is-named",
    "attempt": 3,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "d80a41110dc19d9e82534767732c69a96f0243caffc6509e3440891b588dbd48",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestSpritesAmbiguousCreate|TestSpritesExecutorCleanup|TestSpritesSlowProxy|TestSpritesStop|TestSpritesShouldReconnect|TestSpritesCreateInstance)' -count=1 -timeout=180s",
    "observed": "Refreshed after Task06 changed shared lifecycle inputs. Exact-name cleanup and definite refusal cases passed; canceled cleanup retried and an unconfirmed cleanup named the remaining sandbox.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task04-cleanup.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task04-cleanup.md": "fb01fb142fbf4ae583fadd6ff810f216f7eaea187e5e35304ee3e567492c0cf6"
    },
    "verdict": "pass",
    "resolution": "Refreshed the current shared lifecycle input set after Task06 changed it; the focused regression suite passed."
  },
  {
    "id": "slow-close-does-not-block",
    "attempt": 3,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "d80a41110dc19d9e82534767732c69a96f0243caffc6509e3440891b588dbd48",
    "command": "TMPDIR=/private/tmp go test -race -trimpath ./internal/agent/runtime/lifecycle -run '^(TestSpritesSlowProxy|TestSpritesExecutorCleanup)' -count=1 -timeout=180s",
    "observed": "Refreshed with the race detector after Task06 changed shared lifecycle inputs; token reads did not wait for proxy close.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task04-cleanup.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task04-cleanup.md": "fb01fb142fbf4ae583fadd6ff810f216f7eaea187e5e35304ee3e567492c0cf6"
    },
    "verdict": "pass",
    "resolution": "Refreshed the current shared lifecycle input set after Task06 changed it; the race-enabled regression passed."
  },
  {
    "id": "ambiguous-create-is-deleted",
    "attempt": 4,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "a1dc040526d3e15aabe6f670caa726cfece30d9559966c1a61bae231d12b2bfe",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestSpritesAmbiguousCreate|TestSpritesExecutorCleanup|TestSpritesSlowProxyClose|TestSpritesStop|TestSpritesShouldReconnect|TestSpritesCreateInstance|TestSpritesLargeUpload|TestSpritesTransfer|TestSpritesPromote|TestValidateSpriteTransferPath|TestSpritesUploadAgentctl|TestSpritesProbe|TestSpritesExecutorTracksLaunchingNames)' -count=1 -timeout=180s",
    "observed": "Passed; ambiguous create and late resource cases deleted only the exact generated sandbox name, and definite provider refusals issued no delete.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task04-cleanup.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task04-cleanup.md": "423504037c2a91d54518cd80261dcb854ff6a33d124c83f7d01f6fd385613bf6"
    },
    "verdict": "pass",
    "resolution": "Refreshed all stale scenario receipts against the current order inputs after the lifecycle, race, and handler checks passed."
  },
  {
    "id": "unconfirmed-delete-is-named",
    "attempt": 4,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "a1dc040526d3e15aabe6f670caa726cfece30d9559966c1a61bae231d12b2bfe",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestSpritesAmbiguousCreate|TestSpritesExecutorCleanup|TestSpritesSlowProxyClose|TestSpritesStop|TestSpritesShouldReconnect|TestSpritesCreateInstance|TestSpritesLargeUpload|TestSpritesTransfer|TestSpritesPromote|TestValidateSpriteTransferPath|TestSpritesUploadAgentctl|TestSpritesProbe|TestSpritesExecutorTracksLaunchingNames)' -count=1 -timeout=180s",
    "observed": "Passed; canceled cleanup retried and an unconfirmed cleanup named the remaining sandbox in the launch error and warning.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task04-cleanup.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task04-cleanup.md": "423504037c2a91d54518cd80261dcb854ff6a33d124c83f7d01f6fd385613bf6"
    },
    "verdict": "pass",
    "resolution": "Refreshed all stale scenario receipts against the current order inputs after the lifecycle, race, and handler checks passed."
  },
  {
    "id": "slow-close-does-not-block",
    "attempt": 4,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "a1dc040526d3e15aabe6f670caa726cfece30d9559966c1a61bae231d12b2bfe",
    "command": "TMPDIR=/private/tmp go test -race -trimpath ./internal/agent/runtime/lifecycle -run '^(TestSpritesSlowProxyClose|TestSpritesExecutorCleanup)' -count=1 -timeout=180s",
    "observed": "Passed with the race detector; token reads did not wait for proxy close.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task04-cleanup.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task04-cleanup.md": "423504037c2a91d54518cd80261dcb854ff6a33d124c83f7d01f6fd385613bf6"
    },
    "verdict": "pass",
    "resolution": "Refreshed all stale scenario receipts against the current order inputs after the race-enabled regression passed."
  },
  {
    "id": "ambiguous-create-is-deleted",
    "attempt": 5,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "14895e580a0350b2db876bb770d86fac6f567fb4e4cc7af2a59ef79a13395a87",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestSpritesAmbiguousCreate|TestSpritesExecutorCleanup|TestSpritesSlowProxy|TestSpritesStop|TestSpritesShouldReconnect|TestSpritesCreateInstance)' -count=1 -timeout=180s; TMPDIR=/private/tmp go test -race -trimpath ./internal/agent/runtime/lifecycle -run '^(TestSpritesSlowProxy|TestSpritesExecutorCleanup)' -count=1 -timeout=180s",
    "observed": "Passed; ambiguous creates were cleaned up only by their exact name; definite refusals sent no delete.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task04-cleanup-current.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task04-cleanup-current.md": "e826a8f8a5acb03c72021841324259c0e217b53ff2f67d824e561431878f43a6"
    },
    "verdict": "pass",
    "resolution": "Refreshed the stale cleanup receipts after the approved shared design and Task 05 lifecycle changes."
  },
  {
    "id": "unconfirmed-delete-is-named",
    "attempt": 5,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "14895e580a0350b2db876bb770d86fac6f567fb4e4cc7af2a59ef79a13395a87",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestSpritesAmbiguousCreate|TestSpritesExecutorCleanup|TestSpritesSlowProxy|TestSpritesStop|TestSpritesShouldReconnect|TestSpritesCreateInstance)' -count=1 -timeout=180s; TMPDIR=/private/tmp go test -race -trimpath ./internal/agent/runtime/lifecycle -run '^(TestSpritesSlowProxy|TestSpritesExecutorCleanup)' -count=1 -timeout=180s",
    "observed": "Passed; canceled cleanup retried, and the final failed cleanup named the remaining sandbox in its launch error and warning.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task04-cleanup-current.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task04-cleanup-current.md": "e826a8f8a5acb03c72021841324259c0e217b53ff2f67d824e561431878f43a6"
    },
    "verdict": "pass",
    "resolution": "Refreshed the stale cleanup receipts after the approved shared design and Task 05 lifecycle changes."
  },
  {
    "id": "slow-close-does-not-block",
    "attempt": 5,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "14895e580a0350b2db876bb770d86fac6f567fb4e4cc7af2a59ef79a13395a87",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestSpritesAmbiguousCreate|TestSpritesExecutorCleanup|TestSpritesSlowProxy|TestSpritesStop|TestSpritesShouldReconnect|TestSpritesCreateInstance)' -count=1 -timeout=180s; TMPDIR=/private/tmp go test -race -trimpath ./internal/agent/runtime/lifecycle -run '^(TestSpritesSlowProxy|TestSpritesExecutorCleanup)' -count=1 -timeout=180s",
    "observed": "Passed, including race detection; another instance read its token without waiting for a slow proxy close.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task04-cleanup-current.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task04-cleanup-current.md": "e826a8f8a5acb03c72021841324259c0e217b53ff2f67d824e561431878f43a6"
    },
    "verdict": "pass",
    "resolution": "Refreshed the stale cleanup receipts after the approved shared design and Task 05 lifecycle changes."
  },
  {
    "id": "ambiguous-create-is-deleted",
    "attempt": 6,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "b7bb4cfb5f5ecae90fb49658097d17c86d7021636c51e1161bef56dc4a1bede3",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestSpritesAmbiguousCreate|TestSpritesExecutorCleanup|TestSpritesSlowProxy|TestSpritesStop|TestSpritesShouldReconnect|TestSpritesCreateInstance)' -count=1 -timeout=180s; TMPDIR=/private/tmp go test -race -trimpath ./internal/agent/runtime/lifecycle -run '^(TestSpritesSlowProxy|TestSpritesExecutorCleanup)' -count=1 -timeout=180s",
    "observed": "Passed; ambiguous creates were cleaned up only by their exact name; definite refusals sent no delete.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task04-cleanup-current.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task04-cleanup-current.md": "e826a8f8a5acb03c72021841324259c0e217b53ff2f67d824e561431878f43a6"
    },
    "verdict": "pass",
    "resolution": "Reused the prior passing evidence after confirming only plan/work-order documentation changed; no checked code or executed test input changed, so this digest refresh did not rerun the command."
  },
  {
    "id": "unconfirmed-delete-is-named",
    "attempt": 6,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "b7bb4cfb5f5ecae90fb49658097d17c86d7021636c51e1161bef56dc4a1bede3",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestSpritesAmbiguousCreate|TestSpritesExecutorCleanup|TestSpritesSlowProxy|TestSpritesStop|TestSpritesShouldReconnect|TestSpritesCreateInstance)' -count=1 -timeout=180s; TMPDIR=/private/tmp go test -race -trimpath ./internal/agent/runtime/lifecycle -run '^(TestSpritesSlowProxy|TestSpritesExecutorCleanup)' -count=1 -timeout=180s",
    "observed": "Passed; canceled cleanup retried, and the final failed cleanup named the remaining sandbox in its launch error and warning.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task04-cleanup-current.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task04-cleanup-current.md": "e826a8f8a5acb03c72021841324259c0e217b53ff2f67d824e561431878f43a6"
    },
    "verdict": "pass",
    "resolution": "Reused the prior passing evidence after confirming only plan/work-order documentation changed; no checked code or executed test input changed, so this digest refresh did not rerun the command."
  },
  {
    "id": "slow-close-does-not-block",
    "attempt": 6,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "b7bb4cfb5f5ecae90fb49658097d17c86d7021636c51e1161bef56dc4a1bede3",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestSpritesAmbiguousCreate|TestSpritesExecutorCleanup|TestSpritesSlowProxy|TestSpritesStop|TestSpritesShouldReconnect|TestSpritesCreateInstance)' -count=1 -timeout=180s; TMPDIR=/private/tmp go test -race -trimpath ./internal/agent/runtime/lifecycle -run '^(TestSpritesSlowProxy|TestSpritesExecutorCleanup)' -count=1 -timeout=180s",
    "observed": "Passed, including race detection; another instance read its token without waiting for a slow proxy close.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task04-cleanup-current.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task04-cleanup-current.md": "e826a8f8a5acb03c72021841324259c0e217b53ff2f67d824e561431878f43a6"
    },
    "verdict": "pass",
    "resolution": "Reused the prior passing evidence after confirming only plan/work-order documentation changed; no checked code or executed test input changed, so this digest refresh did not rerun the command."
  },
  {
    "id": "ambiguous-create-is-deleted",
    "attempt": 7,
    "revision": "e1c6ae499c1a43074ab62cc2de651584c8f93544+dirty-worktree",
    "digest": "71eee3ca3952ed3a2d2fdfe4ce5fef1342610f190027b9a568ad6d8005aa74d1",
    "command": "(cd apps/backend && TMPDIR=/private/tmp bash ../../scripts/test-go-darwin.sh go test -trimpath -tags fts5 -count=1 -p=1 -timeout=4m ./internal/agent/runtime/lifecycle ./internal/agent/runtime/lifecycle/skill ./internal/office/service ./internal/agentctl/server/process ./internal/sprites ./internal/task/repository/sqlite -run '^(TestSpritesPrepareScriptStaysWithinCommandLimit|TestSpritesPrepareScriptExit137RunsRequiredSteps|TestSpritesCommandsKeepValuesOutOfRequests|TestSpritesPrepareUploadFailureNeverConfirmsOrRunsRequiredSteps|TestSpritesAccountTokenStaysInBackend|TestMergeEnvWithStrip_RemovesDeclaredParentAndCustomVars|TestPrepareScriptFailureKeepsFirstCause|TestScriptRunnerUnconfirmedStopsBlockRecovery|TestSpritesCredentialSetupFailureShowsWarning|TestLaunchPrepareCompletionProjectsSpriteControllerFailure|TestSpritesAmbiguousCreateDeletesSandbox|TestSpritesExecutorCleanupOnFailure|TestSpritesSlowProxyCloseDoesNotHoldLock|TestSpritesLargeUploadUsesSupportedTransport|TestSpritesTransferScriptVerifiesAndPublishesAtomically|TestSpritesCompressedTransferVerifiesDecompressedBytesBeforePublish|TestDeploy_Sprites_SetsManifestJSONMetadata|TestInstructionsDirForSpritesUsesSharedRuntimePath|TestSpritesInstructionUploadUsesLibexecRoot|TestSpritesExecutorTracksLaunchingNames|TestListInstancesPagesAndMarksUse|TestDestroyInstancesReportsEachExactNameAndLimitsConcurrency|TestSpriteNamesInUseIgnoresRetiredTaskEnvironments|TestSpritesProbeRunsCommandAndDeletes)$' -v)",
    "observed": "TestSpritesAmbiguousCreateDeletesSandbox printed PASS for committed create timeouts and refusal statuses, including safe naming when deletion is unconfirmed.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-fixup-20270101/local-go-scenarios.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-fixup-20270101/local-go-scenarios.log": "eb8b5ea2f2271d1708eaf37e11d36df9231cf27e91e6b76fb9df3fc16f96c9e1"
    },
    "verdict": "pass",
    "resolution": "Refreshed this stale receipt after shared lifecycle inputs changed."
  },
  {
    "id": "unconfirmed-delete-is-named",
    "attempt": 7,
    "revision": "e1c6ae499c1a43074ab62cc2de651584c8f93544+dirty-worktree",
    "digest": "71eee3ca3952ed3a2d2fdfe4ce5fef1342610f190027b9a568ad6d8005aa74d1",
    "command": "(cd apps/backend && TMPDIR=/private/tmp bash ../../scripts/test-go-darwin.sh go test -trimpath -tags fts5 -count=1 -p=1 -timeout=4m ./internal/agent/runtime/lifecycle ./internal/agent/runtime/lifecycle/skill ./internal/office/service ./internal/agentctl/server/process ./internal/sprites ./internal/task/repository/sqlite -run '^(TestSpritesPrepareScriptStaysWithinCommandLimit|TestSpritesPrepareScriptExit137RunsRequiredSteps|TestSpritesCommandsKeepValuesOutOfRequests|TestSpritesPrepareUploadFailureNeverConfirmsOrRunsRequiredSteps|TestSpritesAccountTokenStaysInBackend|TestMergeEnvWithStrip_RemovesDeclaredParentAndCustomVars|TestPrepareScriptFailureKeepsFirstCause|TestScriptRunnerUnconfirmedStopsBlockRecovery|TestSpritesCredentialSetupFailureShowsWarning|TestLaunchPrepareCompletionProjectsSpriteControllerFailure|TestSpritesAmbiguousCreateDeletesSandbox|TestSpritesExecutorCleanupOnFailure|TestSpritesSlowProxyCloseDoesNotHoldLock|TestSpritesLargeUploadUsesSupportedTransport|TestSpritesTransferScriptVerifiesAndPublishesAtomically|TestSpritesCompressedTransferVerifiesDecompressedBytesBeforePublish|TestDeploy_Sprites_SetsManifestJSONMetadata|TestInstructionsDirForSpritesUsesSharedRuntimePath|TestSpritesInstructionUploadUsesLibexecRoot|TestSpritesExecutorTracksLaunchingNames|TestListInstancesPagesAndMarksUse|TestDestroyInstancesReportsEachExactNameAndLimitsConcurrency|TestSpriteNamesInUseIgnoresRetiredTaskEnvironments|TestSpritesProbeRunsCommandAndDeletes)$' -v)",
    "observed": "TestSpritesExecutorCleanupOnFailure printed PASS, including bounded retries, cancellation handling, and safe remaining-sandbox reporting.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-fixup-20270101/local-go-scenarios.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-fixup-20270101/local-go-scenarios.log": "eb8b5ea2f2271d1708eaf37e11d36df9231cf27e91e6b76fb9df3fc16f96c9e1"
    },
    "verdict": "pass",
    "resolution": "Refreshed the exact named cleanup test."
  },
  {
    "id": "slow-close-does-not-block",
    "attempt": 7,
    "revision": "e1c6ae499c1a43074ab62cc2de651584c8f93544+dirty-worktree",
    "digest": "71eee3ca3952ed3a2d2fdfe4ce5fef1342610f190027b9a568ad6d8005aa74d1",
    "command": "(cd apps/backend && TMPDIR=/private/tmp bash ../../scripts/test-go-darwin.sh go test -trimpath -tags fts5 -count=1 -p=1 -timeout=4m ./internal/agent/runtime/lifecycle ./internal/agent/runtime/lifecycle/skill ./internal/office/service ./internal/agentctl/server/process ./internal/sprites ./internal/task/repository/sqlite -run '^(TestSpritesPrepareScriptStaysWithinCommandLimit|TestSpritesPrepareScriptExit137RunsRequiredSteps|TestSpritesCommandsKeepValuesOutOfRequests|TestSpritesPrepareUploadFailureNeverConfirmsOrRunsRequiredSteps|TestSpritesAccountTokenStaysInBackend|TestMergeEnvWithStrip_RemovesDeclaredParentAndCustomVars|TestPrepareScriptFailureKeepsFirstCause|TestScriptRunnerUnconfirmedStopsBlockRecovery|TestSpritesCredentialSetupFailureShowsWarning|TestLaunchPrepareCompletionProjectsSpriteControllerFailure|TestSpritesAmbiguousCreateDeletesSandbox|TestSpritesExecutorCleanupOnFailure|TestSpritesSlowProxyCloseDoesNotHoldLock|TestSpritesLargeUploadUsesSupportedTransport|TestSpritesTransferScriptVerifiesAndPublishesAtomically|TestSpritesCompressedTransferVerifiesDecompressedBytesBeforePublish|TestDeploy_Sprites_SetsManifestJSONMetadata|TestInstructionsDirForSpritesUsesSharedRuntimePath|TestSpritesInstructionUploadUsesLibexecRoot|TestSpritesExecutorTracksLaunchingNames|TestListInstancesPagesAndMarksUse|TestDestroyInstancesReportsEachExactNameAndLimitsConcurrency|TestSpriteNamesInUseIgnoresRetiredTaskEnvironments|TestSpritesProbeRunsCommandAndDeletes)$' -v)",
    "observed": "TestSpritesSlowProxyCloseDoesNotHoldLock printed PASS; another instance read its token while proxy close remained blocked.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-fixup-20270101/local-go-scenarios.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-fixup-20270101/local-go-scenarios.log": "eb8b5ea2f2271d1708eaf37e11d36df9231cf27e91e6b76fb9df3fc16f96c9e1"
    },
    "verdict": "pass",
    "resolution": "Refreshed the exact named test after shared lifecycle inputs changed."
  }
]
```
