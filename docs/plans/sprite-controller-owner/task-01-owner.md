---
id: "01-owner"
specification_version: 1
title: "Verify ownership before controller publication"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-SPRITE-RUNTIME-001
acceptance_criteria:
  - AC-EXECUTORS-SPRITE-RUNTIME-001.5
system_design:
  - ../../specs/executors/system-design/sprite-runtime.md
---

# Task 01: Verify ownership before controller publication

## Summary

Reproduce exit 39 by running the real promotion script with a guest-owned file. Install a private copy created by the privileged command and verify it before atomic replacement.

## In scope

Use the existing protected parent, a unique staging path tied to the upload nonce, restrictive permissions and exact cleanup on interruption. Validate the source type before copying. Keep size, digest, mode and owner checks. Reject collisions and symlinks.

## Out of scope

Changes to provider selection, remote credentials, retained sessions, user-facing copy or the live task.

## Acceptance

- AC-EXECUTORS-SPRITE-RUNTIME-001.5 A guest-owned upload installs as a separate root-owned executable with matching bytes and mode.
- AC-EXECUTORS-SPRITE-RUNTIME-001.5 Corruption or failed installation blocks startup and preserves the prior controller. Clean only attempt-owned paths.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_transfer.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_transport_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_operations.go"
  ],
  "scenarios": [
    {
      "id": "owner",
      "owner": "01-owner",
      "ac": ["AC-EXECUTORS-SPRITE-RUNTIME-001.5"],
      "setup": "Use a protected test directory and a mode 0600 upload owned by UID 1001. Keep a writable descriptor open.",
      "action": "Run the actual Sprite 1 promotion shell as root, then modify the original through the descriptor.",
      "expected": "Exit zero, separate inode, stable digest, UID 0, mode 0755 and no staging residue.",
      "check": "TestSpritesPromoteGuestOwnedController shows exit 39 before correction and checks stat and content afterward.",
      "surfaces": []
    },
    {
      "id": "failure",
      "owner": "01-owner",
      "ac": ["AC-EXECUTORS-SPRITE-RUNTIME-001.5"],
      "setup": "Seed a previous controller and a separate unrelated file.",
      "action": "Exercise a bad digest, a symlink, incorrect expected owner and interrupted staging.",
      "expected": "No replacement or startup, no damage to unrelated files, exact cleanup and safe failure.",
      "check": "Extend the promotion regression and existing corruption and cleanup tests. Compare before and after file contents.",
      "surfaces": []
    },
    {
      "id": "provider",
      "owner": "01-owner",
      "ac": ["AC-EXECUTORS-SPRITE-RUNTIME-001.5"],
      "setup": "Create a disposable Sprite and verify sprites_1. Use a harmless synthetic executable padded to 54857890 bytes.",
      "action": "Run the production upload and promotion path, then execute the fixture once and destroy the disposable Sprite.",
      "expected": "Successful probe, matching digest, root ownership, 0755 mode, one fixture response and verified teardown.",
      "check": "Capture sanitized provider generation, file stat, digest comparison, exit status, response and exact-name absence after cleanup.",
      "verification_kind": "hosted",
      "prerequisites": ["Disposable Sprite 1 with authorized upload and command access"],
      "surfaces": []
    }
  ]
}
```

## Verification

Run the owner case first on Linux with distinct UIDs. Keep an unprivileged portable assertion that the published inode differs from the original. Record red and green results. A mocked command exit cannot establish ownership. Run the provider scenario before implementation handoff.

```bash
go -C apps/backend test -trimpath -tags fts5 ./internal/agent/runtime/lifecycle -run '^TestSpritesPromoteGuestOwnedController$' -count=1 -v
go -C apps/backend test -trimpath -tags fts5 ./internal/agent/runtime/lifecycle -run '^TestSprites(PromoteGuestOwnedController|TransferScript.*|TransferCleanup.*|LargeUploadUsesSupportedTransport|UploadFailureClassification|UploadAgentctlFilesystemPutAndExecutableCheck)$' -count=1
git diff --check
```

## Files likely touched

- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites_transfer.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites_transport_test.go`

## Dependencies

None.

## Risks

The guest can retain access to the original inode. Verify isolation by writing through the old descriptor. A second copy requires free space. On failure verify cleanup before retry.

## Parallelism

Sequential.

## Inputs

Use the production shell functions and existing upload fixtures. The original command moved the file before detecting the wrong owner.

## Results

```json
[
  {
    "id": "owner",
    "attempt": 1,
    "revision": "3907ce20af09d46d9e832c2dc33e0de746dc0772 + working tree",
    "digest": "61f158c301fcceb5380d01ea3b54e37492650e7be3be9bcf980d6d47953e1dca",
    "observed": "The initial regression exited 39. After the fix, the installed inode retains the verified bytes, mode and owner after writes through the original descriptor.",
    "evidence": [
      "/root/.cache/kdev-control/runs/sprite-owner-e95c/green.log",
      "/root/.cache/kdev-control/runs/sprite-owner-e95c/red.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/sprite-owner-e95c/green.log": "fcafda0f99e16ce930fafe32003713a91a40b4186b34924f38498692b6bb0a76",
      "/root/.cache/kdev-control/runs/sprite-owner-e95c/red.log": "35a5183d4f3f094b42131a40638cc53c68c4ca2f7e5915a17b7c43a725b5a807"
    },
    "verdict": "pass",
    "proof_kind": "local"
  },
  {
    "id": "failure",
    "attempt": 1,
    "revision": "3907ce20af09d46d9e832c2dc33e0de746dc0772 + working tree",
    "digest": "61f158c301fcceb5380d01ea3b54e37492650e7be3be9bcf980d6d47953e1dca",
    "observed": "Corruption, owner mismatch and symlinks preserved the prior executable. Interrupted cleanup preserved unrelated files. Both transports and launch failure classification passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/sprite-owner-e95c/green.log",
      "/root/.cache/kdev-control/runs/sprite-owner-e95c/launch.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/sprite-owner-e95c/green.log": "fcafda0f99e16ce930fafe32003713a91a40b4186b34924f38498692b6bb0a76",
      "/root/.cache/kdev-control/runs/sprite-owner-e95c/launch.log": "6e1580ea89764e1dbac4619fb701e0642caf6c07ee89ac3d0cf7b85672eaafd6"
    },
    "verdict": "pass",
    "proof_kind": "local"
  },
  {
    "id": "provider",
    "attempt": 1,
    "revision": "3907ce20af09d46d9e832c2dc33e0de746dc0772 + working tree",
    "digest": "61f158c301fcceb5380d01ea3b54e37492650e7be3be9bcf980d6d47953e1dca",
    "observed": "Removed an unused import from the temporary harness after its first build failed. Replayed the production upload payload, promotion and executable probe through the CLI on sprites_1. The 54,857,890 byte fixture went from UID 1001 mode 0600 to UID 0 mode 0755, matched SHA-256, ran once and left no temporary files. Both disposable Sprites were confirmed absent.",
    "evidence": [
      "/root/.cache/kdev-control/runs/sprite-owner-e95c/provider.log",
      "/root/.cache/kdev-control/runs/sprite-owner-e95c/harness-build.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/sprite-owner-e95c/provider.log": "1d53fa59a47d31daeef6492374a9e8f0fbf4f1af91adc35399a4cd45886078e5",
      "/root/.cache/kdev-control/runs/sprite-owner-e95c/harness-build.log": "12364ae291a25dd3e916c69f027eae3f47863a14eec1d71ee1847c1dac348e09"
    },
    "verdict": "pass",
    "proof_kind": "hosted"
  },
  {
    "id": "owner",
    "attempt": 2,
    "resolution": "Reran the scenario after checking the fixture close result.",
    "revision": "3f7fdc6d383658dab5bcf17419a52a3468a26a3d + working tree",
    "digest": "30b7ed5950ff330af963c80dbe53b10c3aead342d810ec23fcf541c8d8ff20c8",
    "observed": "After checking the test file close, repeated verification. Focused lifecycle tests passed, including ownership, corruption, cleanup, both upload transports and launch failure classification.",
    "evidence": [
      "/root/.cache/kdev-control/runs/sprite-owner-e95c/green-fixup.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/sprite-owner-e95c/green-fixup.log": "16fb8ff2c6b07fb03f249eae7f4fd829052b34f4a4b571bcc8e375d89e411f15"
    },
    "verdict": "pass",
    "proof_kind": "local"
  },
  {
    "id": "failure",
    "attempt": 2,
    "resolution": "Reran the scenario after checking the fixture close result.",
    "revision": "3f7fdc6d383658dab5bcf17419a52a3468a26a3d + working tree",
    "digest": "30b7ed5950ff330af963c80dbe53b10c3aead342d810ec23fcf541c8d8ff20c8",
    "observed": "After checking the test file close, repeated verification. Focused lifecycle tests passed, including ownership, corruption, cleanup, both upload transports and launch failure classification.",
    "evidence": [
      "/root/.cache/kdev-control/runs/sprite-owner-e95c/green-fixup.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/sprite-owner-e95c/green-fixup.log": "16fb8ff2c6b07fb03f249eae7f4fd829052b34f4a4b571bcc8e375d89e411f15"
    },
    "verdict": "pass",
    "proof_kind": "local"
  },
  {
    "id": "provider",
    "attempt": 2,
    "resolution": "Reran the scenario after checking the fixture close result.",
    "revision": "3f7fdc6d383658dab5bcf17419a52a3468a26a3d + working tree",
    "digest": "30b7ed5950ff330af963c80dbe53b10c3aead342d810ec23fcf541c8d8ff20c8",
    "observed": "After checking the test file close, repeated verification. Disposable Sprite 1 passed ownership, digest, execution and teardown checks.",
    "evidence": [
      "/root/.cache/kdev-control/runs/sprite-owner-e95c/provider-fixup.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/sprite-owner-e95c/provider-fixup.log": "ad7037664d543c521be43dac33943d1c77a43a5c63a9fd993459877a9244d206"
    },
    "verdict": "pass",
    "proof_kind": "hosted"
  }
]
```
