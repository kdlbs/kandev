---
id: "05-managed-uploads"
specification_version: 1
title: "Fix and speed up managed uploads"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-SPRITE-RUNTIME-001
acceptance_criteria:
  - AC-EXECUTORS-SPRITE-RUNTIME-001.1
  - AC-EXECUTORS-SPRITE-RUNTIME-001.5
  - AC-EXECUTORS-SPRITE-RUNTIME-001.12
system_design:
  - ../../specs/executors/system-design/sprite-runtime.md
---

# Task 05: Fix and speed up managed uploads

## Summary

Office agents can read their instruction files in a Sprite, and the controller upload takes
less time.

## In scope

- One exported constant for the instructions folder in the existing `internal/common/instructionrefs` package, used by the uploader, the prompt builder and the Office service.
- Gzip transfer of the controller with verification of the decompressed file on both generations.

## Out of scope

- Compression of other files.
- Kubernetes and host paths for instructions.

## Acceptance

- The agent user can read an uploaded instruction file at the path that its prompt names.
- The installed controller matches the original bytes, mode and owner; corrupt or truncated compressed data never replaces an existing controller.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_operations.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_remote_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_lifecycle_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_transfer.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_transport_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_prepare_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_prepare_e2e_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_upload_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/skill/paths.go",
    "apps/backend/internal/agent/runtime/lifecycle/skill/deployer_test.go",
    "apps/backend/internal/office/service/skill_lookup.go",
    "apps/backend/internal/office/service/kubernetes_parity_test.go",
    "apps/backend/internal/common/instructionrefs/refs.go"
  ],
  "scenarios": [
    {
      "id": "controller-compressed",
      "ac": [
        "AC-EXECUTORS-SPRITE-RUNTIME-001.1",
        "AC-EXECUTORS-SPRITE-RUNTIME-001.5"
      ],
      "owner": "05-managed-uploads",
      "setup": "upload fixtures for both generations",
      "action": "upload a controller; repeat with truncated data, a wrong digest and an interrupted transfer",
      "expected": "fewer bytes are sent; the installed file matches size, digest, mode and root owner; each failure keeps the previous controller and leaves no temporary file",
      "check": "TestSpritesLargeUploadUsesSupportedTransport, TestSpritesTransferScriptVerifiesAndPublishesAtomically, and TestSpritesCompressedTransferVerifiesDecompressedBytesBeforePublish",
      "surfaces": []
    },
    {
      "id": "one-instructions-path",
      "ac": [
        "AC-EXECUTORS-SPRITE-RUNTIME-001.12"
      ],
      "owner": "05-managed-uploads",
      "setup": "an Office manifest for a Sprites agent",
      "action": "deploy it and build the prompt",
      "expected": "the upload target and the path in the prompt are equal and are not under /root; the transfer uses /usr/local/libexec as its allowed root and keeps the full runtime path as the destination",
      "check": "TestDeploy_Sprites_SetsManifestJSONMetadata, TestInstructionsDirForSpritesUsesSharedRuntimePath, and TestSpritesInstructionUploadUsesLibexecRoot",
      "surfaces": []
    },
    {
      "id": "live-readable-instructions",
      "ac": [
        "AC-EXECUTORS-SPRITE-RUNTIME-001.1",
        "AC-EXECUTORS-SPRITE-RUNTIME-001.12"
      ],
      "owner": "05-managed-uploads",
      "setup": "one temporary Sprite 2 that the test creates and always deletes",
      "action": "upload the controller and an instruction file through the production functions",
      "expected": "the agent user reads the instruction file; the installed controller runs `agentctl --help` with exit status 0 and prints its `-port` flag; the Sprite is gone afterwards",
      "check": "TestSpritesE2EManagedUploads with the sprites_e2e tag",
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

The most likely failure is that a fixture hides folder permissions. Only the live check
exposes it, because the fixture runs as one user.

```bash
(cd apps/backend && go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestSpritesLargeUpload|TestSpritesTransfer|TestSpritesCompressedTransfer|TestSpritesUploadAgentctl|TestSpritesPromote|TestValidateSpriteTransfer|TestSpritesInstructionUploadUsesLibexecRoot)' -count=1 -timeout=180s)
(cd apps/backend && go test -trimpath ./internal/agent/runtime/lifecycle/skill -run '^(TestDeploy_Sprites)' -count=1 -timeout=180s)
(cd apps/backend && go test -trimpath ./internal/office/service -run 'Sprites|Instructions' -count=1 -timeout=180s)
(cd apps/backend && make build-agentctl-linux)
(cd apps/backend && env KANDEV_AGENTCTL_LINUX_BINARY="$PWD/bin/agentctl-linux-amd64" go test -trimpath -tags sprites_e2e,fts5 ./internal/agent/runtime/lifecycle -run '^TestSpritesE2EManagedUploads$' -count=1 -timeout=10m -v)
```

## Files likely touched

- `apps/backend/internal/common/instructionrefs/refs.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites_operations.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites_remote_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites_transfer.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites_transport_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites_prepare_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites_prepare_e2e_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/skill/paths.go`
- `apps/backend/internal/agent/runtime/lifecycle/skill/deployer_test.go`
- `apps/backend/internal/office/service/skill_lookup.go`
- `apps/backend/internal/office/service/kubernetes_parity_test.go`

## Dependencies

None.

## Risks

- Instruction files must be readable by the agent user, but not writable. Keep root ownership and mode `0644`.
- Compress in memory once per launch. Do not compress again on a retry.
- An existing sandbox gets its instruction files at the new path on its next launch. Check the reconnect path.

## Parallelism

`sequential`

## Inputs

- [Managed file uploads](../../specs/executors/system-design/sprite-runtime.md#managed-file-uploads)
- `executor_sprites_operations.go:88` controller upload, and `:210` instruction upload with allowed root `/usr/local/libexec`.
- `executor_sprites_remote_test.go` and `executor_sprites_lifecycle_test.go`: Sprite API and executor fixtures used by the local checks.
- `internal/common/instructionrefs/refs.go` `SpritesRuntimeBase`, shared by the deployer, prompt builder and Office service.

## Deferred live check

`live-readable-instructions` passed in Review on 2027-01-01. The user supplied the token.

## Results

```json
[
  {
    "id": "controller-compressed",
    "attempt": 1,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "2c7f1b289d5243f41aa3264f72bb3cbf786441617affa0f9e7c5f6fed0888c88",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestSpritesLargeUpload|TestSpritesTransfer|TestSpritesPromote|TestValidateSpriteTransfer|TestSpritesUploadAgentctl)' -count=1 -timeout=180s",
    "observed": "The focused lifecycle suite passed. Controller payload compression reduced bytes, both transports verified decompressed payloads, and truncated or wrong-digest uploads kept the existing controller and removed temporary files.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task05-managed-uploads.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task05-managed-uploads.md": "6757745bfa88f9681b294af4047a6a253c6ff4f611d7aa1e846b344925dac29c"
    },
    "verdict": "pass"
  },
  {
    "id": "controller-compressed",
    "attempt": 2,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "91eed1367aa2d3058691354f52edf8cae31065c3f3550eca87ee772ecf8cf294",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestSpritesLargeUpload|TestSpritesTransfer|TestSpritesPromote|TestValidateSpriteTransfer|TestSpritesUploadAgentctl)' -count=1 -timeout=180s",
    "observed": "The focused lifecycle suite was reused after the tagged E2E test-only change; the tagged lifecycle package compiled successfully with -run '^$'.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task05-managed-uploads.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task05-managed-uploads.md": "abc0690f0da14704ab5af7c63f8c9ad8831175345b310f5e4e1e46a51c25e0e7"
    },
    "verdict": "pass",
    "resolution": "Refreshed this scenario receipt after adding the tagged managed-upload E2E test; its behavior checks remain unchanged."
  },
  {
    "id": "one-instructions-path",
    "attempt": 1,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "2c7f1b289d5243f41aa3264f72bb3cbf786441617affa0f9e7c5f6fed0888c88",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle/skill -run '^(TestDeploy_Sprites)' -count=1 -timeout=180s; TMPDIR=/private/tmp go test -trimpath ./internal/office/service -run 'Sprites|Instructions' -count=1 -timeout=180s",
    "observed": "The skill deployment and Office service suites passed. Both prompt generation and upload target use the shared Sprites instructions root.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task05-managed-uploads.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task05-managed-uploads.md": "6757745bfa88f9681b294af4047a6a253c6ff4f611d7aa1e846b344925dac29c"
    },
    "verdict": "pass"
  },
  {
    "id": "one-instructions-path",
    "attempt": 2,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "91eed1367aa2d3058691354f52edf8cae31065c3f3550eca87ee772ecf8cf294",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle/skill -run '^(TestDeploy_Sprites)' -count=1 -timeout=180s; TMPDIR=/private/tmp go test -trimpath ./internal/office/service -run 'Sprites|Instructions' -count=1 -timeout=180s",
    "observed": "The skill deployment and Office service suites were reused after the tagged E2E test-only change; the tagged lifecycle package compiled successfully with -run ^$.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task05-managed-uploads.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task05-managed-uploads.md": "abc0690f0da14704ab5af7c63f8c9ad8831175345b310f5e4e1e46a51c25e0e7"
    },
    "verdict": "pass",
    "resolution": "Refreshed this scenario receipt after adding the tagged managed-upload E2E test; its behavior checks remain unchanged."
  },
  {
    "id": "controller-compressed",
    "attempt": 3,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "84e2ebdfedbac7f1617cb767eb81b8b6adeb4928b27b89d708b92963fc94f2e6",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestSpritesAmbiguousCreate|TestSpritesExecutorCleanup|TestSpritesSlowProxyClose|TestSpritesStop|TestSpritesShouldReconnect|TestSpritesCreateInstance|TestSpritesLargeUpload|TestSpritesTransfer|TestSpritesPromote|TestValidateSpriteTransferPath|TestSpritesUploadAgentctl|TestSpritesProbe|TestSpritesExecutorTracksLaunchingNames)' -count=1 -timeout=180s",
    "observed": "Passed; compressed controller upload and transfer integrity checks succeeded for both transport paths.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task05-managed-uploads.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task05-managed-uploads.md": "c2bd8a5b362f5db5b4d7808042eea6a519f39970fcf1817c8f4de35531516d12"
    },
    "verdict": "pass",
    "resolution": "Refreshed local receipts after rerunning the upload, transfer, deployment, and Office instructions checks against current inputs."
  },
  {
    "id": "one-instructions-path",
    "attempt": 3,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "84e2ebdfedbac7f1617cb767eb81b8b6adeb4928b27b89d708b92963fc94f2e6",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle/skill -run '^TestDeploy_Sprites' -count=1 -timeout=180s; TMPDIR=/private/tmp go test -trimpath ./internal/office/service -run 'Sprites|Instructions' -count=1 -timeout=180s",
    "observed": "Passed; prompt lookup and upload use the shared readable Sprites instructions root.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task05-managed-uploads.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task05-managed-uploads.md": "c2bd8a5b362f5db5b4d7808042eea6a519f39970fcf1817c8f4de35531516d12"
    },
    "verdict": "pass",
    "resolution": "Refreshed local receipts after rerunning the upload, transfer, deployment, and Office instructions checks against current inputs."
  },
  {
    "id": "controller-compressed",
    "attempt": 4,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "efca0ac8f1ceffa9e1cd3001aa4934e90f92af94595d28e545c111d2ce6a61cf",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestSpritesLargeUpload|TestSpritesTransfer|TestSpritesPromote|TestValidateSpriteTransfer)' -count=1 -timeout=180s; make build-agentctl-linux; TMPDIR=/private/tmp KANDEV_AGENTCTL_LINUX_BINARY=\"$PWD/bin/agentctl-linux-amd64\" go test -trimpath -tags sprites_e2e,fts5 ./internal/agent/runtime/lifecycle -run '^$' -count=1 -timeout=180s",
    "observed": "The first fixture attempt failed because macOS's default /var/folders temp path traverses the /var symlink, which the transfer script correctly rejects. With TMPDIR=/private/tmp, the suite passed in 6.833s; the Linux helper built and the tagged live package compiled.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task05-managed-uploads-current.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task05-managed-uploads-current.md": "e7e46aca88ec5cc53ca7412e31955adc660e40bd0e4536c73ca0eff429c3b6f4"
    },
    "verdict": "pass",
    "resolution": "Refreshed the scenario receipt after the tagged E2E test changed. The default macOS temp symlink is rejected by design; rerun with TMPDIR=/private/tmp."
  },
  {
    "id": "one-instructions-path",
    "attempt": 4,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "efca0ac8f1ceffa9e1cd3001aa4934e90f92af94595d28e545c111d2ce6a61cf",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle/skill -run '^(TestDeploy_Sprites)' -count=1 -timeout=180s; TMPDIR=/private/tmp go test -trimpath ./internal/office/service -run 'Sprites|Instructions' -count=1 -timeout=180s",
    "observed": "Passed; Sprite instruction deployment and Office lookup passed in 0.457s and 0.884s with the shared path.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task05-managed-uploads-current.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task05-managed-uploads-current.md": "e7e46aca88ec5cc53ca7412e31955adc660e40bd0e4536c73ca0eff429c3b6f4"
    },
    "verdict": "pass",
    "resolution": "Refreshed the current input digest after rerunning the deployment and Office lookup suites."
  },
  {
    "id": "controller-compressed",
    "attempt": 5,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "627a0b3a4026df0a62bae17d14020a26b4498f82330a0cdd53feb807da016d2e",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestSpritesLargeUpload|TestSpritesTransfer|TestSpritesCompressedTransfer|TestSpritesUploadAgentctl|TestSpritesPromote|TestValidateSpriteTransfer|TestSpritesInstructionUploadUsesLibexecRoot)' -count=1 -timeout=180s",
    "observed": "The expanded run exposed exit status 35 in the Sprite 1 compressed promote fixture because it had not created the pre-upload temporary file.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task05-managed-uploads-current.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task05-managed-uploads-current.md": "626ea915e22e6a81eaf0377956f7bc5207d9d560f524dc386c1e5b83326b906b"
    },
    "verdict": "fail",
    "resolution": "Staged the compressed payload at the fixture temp path to model the Sprite 1 Filesystem upload, then reran the same check."
  },
  {
    "id": "controller-compressed",
    "attempt": 6,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "3471404cc44046772b336fd233856744846dd99e43c69dab29b0cd5cb1d45ca6",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestSpritesLargeUpload|TestSpritesTransfer|TestSpritesCompressedTransfer|TestSpritesUploadAgentctl|TestSpritesPromote|TestValidateSpriteTransfer|TestSpritesInstructionUploadUsesLibexecRoot)' -count=1 -timeout=180s",
    "observed": "Passed in 8.506s. Both transfer generations verified decompressed size and SHA-256, mode, owner and atomic publication/cleanup; the uploaded controller executable check remains covered by the fixture.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task05-managed-uploads-current.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task05-managed-uploads-current.md": "626ea915e22e6a81eaf0377956f7bc5207d9d560f524dc386c1e5b83326b906b"
    },
    "verdict": "pass",
    "resolution": "The Sprite 1 fixture now stages the already uploaded compressed file and the integrity checks pass for both generations."
  },
  {
    "id": "one-instructions-path",
    "attempt": 5,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "3471404cc44046772b336fd233856744846dd99e43c69dab29b0cd5cb1d45ca6",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestSpritesLargeUpload|TestSpritesTransfer|TestSpritesCompressedTransfer|TestSpritesUploadAgentctl|TestSpritesPromote|TestValidateSpriteTransfer|TestSpritesInstructionUploadUsesLibexecRoot)' -count=1 -timeout=180s; TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle/skill -run '^(TestDeploy_Sprites)' -count=1 -timeout=180s; TMPDIR=/private/tmp go test -trimpath ./internal/office/service -run 'Sprites|Instructions' -count=1 -timeout=180s",
    "observed": "Passed; one common instruction path feeds deployment and prompt lookup, and the upload command uses allowed root /usr/local/libexec with the full instruction destination.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task05-managed-uploads-current.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task05-managed-uploads-current.md": "626ea915e22e6a81eaf0377956f7bc5207d9d560f524dc386c1e5b83326b906b"
    },
    "verdict": "pass",
    "resolution": "Refreshed the shared path and upload-root checks on the final transport-test fixture."
  },
  {
    "id": "controller-compressed",
    "attempt": 7,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "10ce9cf55420ccdcfa8c728fb0d6852653ab8c94b898bc6efeffce50cc4d384b",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestSpritesLargeUpload|TestSpritesTransfer|TestSpritesCompressedTransfer|TestSpritesUploadAgentctl|TestSpritesPromote|TestValidateSpriteTransfer|TestSpritesInstructionUploadUsesLibexecRoot)' -count=1 -timeout=180s",
    "observed": "Passed in 8.506s. Both transfer generations verified decompressed size and SHA-256, mode, owner and atomic publication/cleanup; the uploaded controller executable check remains covered by the fixture.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task05-managed-uploads-current.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task05-managed-uploads-current.md": "626ea915e22e6a81eaf0377956f7bc5207d9d560f524dc386c1e5b83326b906b"
    },
    "verdict": "pass",
    "resolution": "Reused the prior passing evidence after confirming the work-order review-gate and deferred-check metadata changed but no checked code or test input changed; this receipt refresh did not rerun the command."
  },
  {
    "id": "one-instructions-path",
    "attempt": 6,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "10ce9cf55420ccdcfa8c728fb0d6852653ab8c94b898bc6efeffce50cc4d384b",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestSpritesLargeUpload|TestSpritesTransfer|TestSpritesCompressedTransfer|TestSpritesUploadAgentctl|TestSpritesPromote|TestValidateSpriteTransfer|TestSpritesInstructionUploadUsesLibexecRoot)' -count=1 -timeout=180s; TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle/skill -run '^(TestDeploy_Sprites)' -count=1 -timeout=180s; TMPDIR=/private/tmp go test -trimpath ./internal/office/service -run 'Sprites|Instructions' -count=1 -timeout=180s",
    "observed": "Passed; one common instruction path feeds deployment and prompt lookup, and the upload command uses allowed root /usr/local/libexec with the full instruction destination.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task05-managed-uploads-current.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task05-managed-uploads-current.md": "626ea915e22e6a81eaf0377956f7bc5207d9d560f524dc386c1e5b83326b906b"
    },
    "verdict": "pass",
    "resolution": "Reused the prior passing evidence after confirming the work-order review-gate and deferred-check metadata changed but no checked code or test input changed; this receipt refresh did not rerun the command."
  },
  {
    "id": "controller-compressed",
    "attempt": 8,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "ac757574233d04322b1e94da84bff7d261acc7816928b3d6cf31a9683bdc13c9",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestSpritesLargeUpload|TestSpritesTransfer|TestSpritesCompressedTransfer|TestSpritesUploadAgentctl|TestSpritesPromote|TestValidateSpriteTransfer|TestSpritesInstructionUploadUsesLibexecRoot)' -count=1 -timeout=180s",
    "observed": "Passed in 8.506s. Both transfer generations verified decompressed size and SHA-256, mode, owner and atomic publication/cleanup; the uploaded controller executable check remains covered by the fixture.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task05-managed-uploads-current.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task05-managed-uploads-current.md": "626ea915e22e6a81eaf0377956f7bc5207d9d560f524dc386c1e5b83326b906b"
    },
    "verdict": "pass",
    "resolution": "Reused the prior passing evidence after confirming only plan/work-order documentation changed; no checked code or executed test input changed, so this digest refresh did not rerun the command."
  },
  {
    "id": "one-instructions-path",
    "attempt": 7,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "ac757574233d04322b1e94da84bff7d261acc7816928b3d6cf31a9683bdc13c9",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestSpritesLargeUpload|TestSpritesTransfer|TestSpritesCompressedTransfer|TestSpritesUploadAgentctl|TestSpritesPromote|TestValidateSpriteTransfer|TestSpritesInstructionUploadUsesLibexecRoot)' -count=1 -timeout=180s; TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle/skill -run '^(TestDeploy_Sprites)' -count=1 -timeout=180s; TMPDIR=/private/tmp go test -trimpath ./internal/office/service -run 'Sprites|Instructions' -count=1 -timeout=180s",
    "observed": "Passed; one common instruction path feeds deployment and prompt lookup, and the upload command uses allowed root /usr/local/libexec with the full instruction destination.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task05-managed-uploads-current.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task05-managed-uploads-current.md": "626ea915e22e6a81eaf0377956f7bc5207d9d560f524dc386c1e5b83326b906b"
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
    "id": "controller-compressed",
    "attempt": 9,
    "digest": "bebe70fb7c6a80ca9fcaf766a7d1043c67ede420e22f12184f6f8009507688d5",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestSpritesLargeUpload|TestSpritesTransfer|TestSpritesCompressedTransfer|TestSpritesUploadAgentctl|TestSpritesPromote|TestValidateSpriteTransfer|TestSpritesInstructionUploadUsesLibexecRoot)' -count=1 -timeout=180s; TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle/skill -run '^TestDeploy_Sprites' -count=1 -timeout=180s; TMPDIR=/private/tmp go test -trimpath ./internal/office/service -run 'Sprites|Instructions' -count=1 -timeout=180s",
    "observed": "Passed: lifecycle upload/transfer checks in 8.697s, deployer checks in 0.480s, and Office instruction lookup checks in 0.911s. Both transfer generations verified decompressed bytes, size, digest, mode, owner, atomic publication, and cleanup.",
    "resolution": "The default macOS TMPDIR run and its isolated rerun failed because /var/folders traversed the /var symlink, which the existing transfer script intentionally rejects. Reran with TMPDIR=/private/tmp; lifecycle, deployer, and Office path checks passed. No symlink checks or fixtures were changed. The allowed root remains /usr/local/libexec while the full runtime path remains the destination."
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
    "id": "one-instructions-path",
    "attempt": 8,
    "digest": "bebe70fb7c6a80ca9fcaf766a7d1043c67ede420e22f12184f6f8009507688d5",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestSpritesLargeUpload|TestSpritesTransfer|TestSpritesCompressedTransfer|TestSpritesUploadAgentctl|TestSpritesPromote|TestValidateSpriteTransfer|TestSpritesInstructionUploadUsesLibexecRoot)' -count=1 -timeout=180s; TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle/skill -run '^TestDeploy_Sprites' -count=1 -timeout=180s; TMPDIR=/private/tmp go test -trimpath ./internal/office/service -run 'Sprites|Instructions' -count=1 -timeout=180s",
    "observed": "Passed: lifecycle instruction-root assertion, Sprite deployer checks, and Office prompt lookup checks. Upload uses /usr/local/libexec as allowed root and preserves the full runtime destination.",
    "resolution": "The default macOS TMPDIR run and its isolated rerun failed because /var/folders traversed the /var symlink, which the existing transfer script intentionally rejects. Reran with TMPDIR=/private/tmp; lifecycle, deployer, and Office path checks passed. No symlink checks or fixtures were changed. The allowed root remains /usr/local/libexec while the full runtime path remains the destination."
  },
  {
    "id": "controller-compressed",
    "attempt": 10,
    "revision": "e1c6ae499c1a43074ab62cc2de651584c8f93544+dirty-worktree",
    "digest": "c7829b09fe81741a08049b7aa7e36014f3539372414d85b0773df58c530b9853",
    "command": "(cd apps/backend && TMPDIR=/private/tmp bash ../../scripts/test-go-darwin.sh go test -trimpath -tags fts5 -count=1 -p=1 -timeout=4m ./internal/agent/runtime/lifecycle ./internal/agent/runtime/lifecycle/skill ./internal/office/service ./internal/agentctl/server/process ./internal/sprites ./internal/task/repository/sqlite -run '^(TestSpritesPrepareScriptStaysWithinCommandLimit|TestSpritesPrepareScriptExit137RunsRequiredSteps|TestSpritesCommandsKeepValuesOutOfRequests|TestSpritesPrepareUploadFailureNeverConfirmsOrRunsRequiredSteps|TestSpritesAccountTokenStaysInBackend|TestMergeEnvWithStrip_RemovesDeclaredParentAndCustomVars|TestPrepareScriptFailureKeepsFirstCause|TestScriptRunnerUnconfirmedStopsBlockRecovery|TestSpritesCredentialSetupFailureShowsWarning|TestLaunchPrepareCompletionProjectsSpriteControllerFailure|TestSpritesAmbiguousCreateDeletesSandbox|TestSpritesExecutorCleanupOnFailure|TestSpritesSlowProxyCloseDoesNotHoldLock|TestSpritesLargeUploadUsesSupportedTransport|TestSpritesTransferScriptVerifiesAndPublishesAtomically|TestSpritesCompressedTransferVerifiesDecompressedBytesBeforePublish|TestDeploy_Sprites_SetsManifestJSONMetadata|TestInstructionsDirForSpritesUsesSharedRuntimePath|TestSpritesInstructionUploadUsesLibexecRoot|TestSpritesExecutorTracksLaunchingNames|TestListInstancesPagesAndMarksUse|TestDestroyInstancesReportsEachExactNameAndLimitsConcurrency|TestSpriteNamesInUseIgnoresRetiredTaskEnvironments|TestSpritesProbeRunsCommandAndDeletes)$' -v); make -C apps/backend build-agentctl-linux; (cd apps/backend && TMPDIR=/private/tmp KANDEV_AGENTCTL_LINUX_BINARY=\"$PWD/bin/agentctl-linux-amd64\" bash ../../scripts/test-go-darwin.sh go test -trimpath -tags sprites_e2e,fts5 -count=1 -p=1 -timeout=3m ./internal/agent/runtime/lifecycle -run '^$' -v)",
    "observed": "The exact compressed-transfer and atomic publication tests printed PASS. The current Linux agentctl built and the tagged live test package compiled with no tests selected; no live Sprite test was run.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-fixup-20270101/local-go-scenarios.log",
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-fixup-20270101/agentctl-linux-build.log",
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-fixup-20270101/sprites-e2e-compile.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-fixup-20270101/local-go-scenarios.log": "eb8b5ea2f2271d1708eaf37e11d36df9231cf27e91e6b76fb9df3fc16f96c9e1",
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-fixup-20270101/agentctl-linux-build.log": "673329d7dd7ca381184acbf0c30d369713d1bfe6b65fb45e4f60eda21bcc6aaa",
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-fixup-20270101/sprites-e2e-compile.log": "46c618566473debbbfd62ba2d195172c082b1ca11c09f6596396d3b0d8fb1e80"
    },
    "verdict": "pass",
    "resolution": "Refreshed local integrity proof and confirmed the live test compiles on current sources. The separate live-readable-instructions scenario remains open for Review."
  },
  {
    "id": "one-instructions-path",
    "attempt": 9,
    "revision": "e1c6ae499c1a43074ab62cc2de651584c8f93544+dirty-worktree",
    "digest": "c7829b09fe81741a08049b7aa7e36014f3539372414d85b0773df58c530b9853",
    "command": "(cd apps/backend && TMPDIR=/private/tmp bash ../../scripts/test-go-darwin.sh go test -trimpath -tags fts5 -count=1 -p=1 -timeout=4m ./internal/agent/runtime/lifecycle ./internal/agent/runtime/lifecycle/skill ./internal/office/service ./internal/agentctl/server/process ./internal/sprites ./internal/task/repository/sqlite -run '^(TestSpritesPrepareScriptStaysWithinCommandLimit|TestSpritesPrepareScriptExit137RunsRequiredSteps|TestSpritesCommandsKeepValuesOutOfRequests|TestSpritesPrepareUploadFailureNeverConfirmsOrRunsRequiredSteps|TestSpritesAccountTokenStaysInBackend|TestMergeEnvWithStrip_RemovesDeclaredParentAndCustomVars|TestPrepareScriptFailureKeepsFirstCause|TestScriptRunnerUnconfirmedStopsBlockRecovery|TestSpritesCredentialSetupFailureShowsWarning|TestLaunchPrepareCompletionProjectsSpriteControllerFailure|TestSpritesAmbiguousCreateDeletesSandbox|TestSpritesExecutorCleanupOnFailure|TestSpritesSlowProxyCloseDoesNotHoldLock|TestSpritesLargeUploadUsesSupportedTransport|TestSpritesTransferScriptVerifiesAndPublishesAtomically|TestSpritesCompressedTransferVerifiesDecompressedBytesBeforePublish|TestDeploy_Sprites_SetsManifestJSONMetadata|TestInstructionsDirForSpritesUsesSharedRuntimePath|TestSpritesInstructionUploadUsesLibexecRoot|TestSpritesExecutorTracksLaunchingNames|TestListInstancesPagesAndMarksUse|TestDestroyInstancesReportsEachExactNameAndLimitsConcurrency|TestSpriteNamesInUseIgnoresRetiredTaskEnvironments|TestSpritesProbeRunsCommandAndDeletes)$' -v)",
    "observed": "The exact deployer, Office shared-path, and instruction upload-root tests printed PASS; the upload uses /usr/local/libexec as root and the full runtime path as destination.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-fixup-20270101/local-go-scenarios.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-fixup-20270101/local-go-scenarios.log": "eb8b5ea2f2271d1708eaf37e11d36df9231cf27e91e6b76fb9df3fc16f96c9e1"
    },
    "verdict": "pass",
    "resolution": "Refreshed after adding the Office prompt-path test to the exact named checks."
  },
  {
    "revision": "e1c6ae499c1a43074ab62cc2de651584c8f93544+dirty-worktree",
    "command": "(cd apps/backend && TMPDIR=/private/tmp bash ../../scripts/test-go-darwin.sh go test -trimpath -tags fts5 -count=1 -p=1 -timeout=4m ./internal/agent/runtime/lifecycle ./internal/agent/runtime/lifecycle/skill ./internal/office/service ./internal/agentctl/server/process ./internal/sprites ./internal/task/repository/sqlite -run '^(TestSpritesPrepareScriptStaysWithinCommandLimit|TestSpritesPrepareScriptExit137RunsRequiredSteps|TestSpritesCommandsKeepValuesOutOfRequests|TestSpritesPrepareUploadFailureNeverConfirmsOrRunsRequiredSteps|TestSpritesAccountTokenStaysInBackend|TestMergeEnvWithStrip_RemovesDeclaredParentAndCustomVars|TestPrepareScriptFailureKeepsFirstCause|TestScriptRunnerUnconfirmedStopsBlockRecovery|TestSpritesCredentialSetupFailureShowsWarning|TestLaunchPrepareCompletionProjectsSpriteControllerFailure|TestSpritesAmbiguousCreateDeletesSandbox|TestSpritesExecutorCleanupOnFailure|TestSpritesSlowProxyCloseDoesNotHoldLock|TestSpritesLargeUploadUsesSupportedTransport|TestSpritesTransferScriptVerifiesAndPublishesAtomically|TestSpritesCompressedTransferVerifiesDecompressedBytesBeforePublish|TestDeploy_Sprites_SetsManifestJSONMetadata|TestInstructionsDirForSpritesUsesSharedRuntimePath|TestSpritesInstructionUploadUsesLibexecRoot|TestSpritesExecutorTracksLaunchingNames|TestListInstancesPagesAndMarksUse|TestDestroyInstancesReportsEachExactNameAndLimitsConcurrency|TestSpriteNamesInUseIgnoresRetiredTaskEnvironments|TestSpritesProbeRunsCommandAndDeletes)$' -v)",
    "proof_kind": "local",
    "id": "controller-compressed",
    "digest": "49adb6ccc0f90acf586aec6f9a69d0e396df41823ac8b4498b2ae7a28eeaf893",
    "observed": "The exact local transfer tests passed, including compressed-byte integrity and atomic publish behavior. The agentctl Linux build and tagged live-test compilation also passed; no live Sprite 2 run is claimed.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-fixup-20270101/task01-05-local-refresh.log",
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-fixup-20270101/agentctl-linux-build.log",
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-fixup-20270101/sprites-e2e-compile-final.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-fixup-20270101/task01-05-local-refresh.log": "27eeb06f1cad6a47ec7a729d91baac6d1e5e790de895f57689f1c8ce061683c2",
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-fixup-20270101/agentctl-linux-build.log": "673329d7dd7ca381184acbf0c30d369713d1bfe6b65fb45e4f60eda21bcc6aaa",
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-fixup-20270101/sprites-e2e-compile-final.log": "2c18f6714bd2452aaa1e8993f5d53eccabe87ba7efd067f409aa89df051e749f"
    },
    "verdict": "pass",
    "resolution": "Reran the exact local upload checks and refreshed the tagged test compile after idle-connection cleanup. Earlier macOS runs using the default /var/folders TMPDIR failed because /var is a symlink and the transfer script intentionally rejects symlinked paths; this run used TMPDIR=/private/tmp. No symlink checks or fixtures were changed. The live readable-instructions check remains a Review obligation and was not run on this code.",
    "attempt": 11
  },
  {
    "revision": "e1c6ae499c1a43074ab62cc2de651584c8f93544+dirty-worktree",
    "command": "(cd apps/backend && TMPDIR=/private/tmp bash ../../scripts/test-go-darwin.sh go test -trimpath -tags fts5 -count=1 -p=1 -timeout=4m ./internal/agent/runtime/lifecycle ./internal/agent/runtime/lifecycle/skill ./internal/office/service ./internal/agentctl/server/process ./internal/sprites ./internal/task/repository/sqlite -run '^(TestSpritesPrepareScriptStaysWithinCommandLimit|TestSpritesPrepareScriptExit137RunsRequiredSteps|TestSpritesCommandsKeepValuesOutOfRequests|TestSpritesPrepareUploadFailureNeverConfirmsOrRunsRequiredSteps|TestSpritesAccountTokenStaysInBackend|TestMergeEnvWithStrip_RemovesDeclaredParentAndCustomVars|TestPrepareScriptFailureKeepsFirstCause|TestScriptRunnerUnconfirmedStopsBlockRecovery|TestSpritesCredentialSetupFailureShowsWarning|TestLaunchPrepareCompletionProjectsSpriteControllerFailure|TestSpritesAmbiguousCreateDeletesSandbox|TestSpritesExecutorCleanupOnFailure|TestSpritesSlowProxyCloseDoesNotHoldLock|TestSpritesLargeUploadUsesSupportedTransport|TestSpritesTransferScriptVerifiesAndPublishesAtomically|TestSpritesCompressedTransferVerifiesDecompressedBytesBeforePublish|TestDeploy_Sprites_SetsManifestJSONMetadata|TestInstructionsDirForSpritesUsesSharedRuntimePath|TestSpritesInstructionUploadUsesLibexecRoot|TestSpritesExecutorTracksLaunchingNames|TestListInstancesPagesAndMarksUse|TestDestroyInstancesReportsEachExactNameAndLimitsConcurrency|TestSpriteNamesInUseIgnoresRetiredTaskEnvironments|TestSpritesProbeRunsCommandAndDeletes)$' -v)",
    "proof_kind": "local",
    "id": "one-instructions-path",
    "digest": "49adb6ccc0f90acf586aec6f9a69d0e396df41823ac8b4498b2ae7a28eeaf893",
    "observed": "The shared prompt/upload path and allowed-root assertion passed in the exact local lifecycle, deployer and Office tests.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-fixup-20270101/task01-05-local-refresh.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-fixup-20270101/task01-05-local-refresh.log": "27eeb06f1cad6a47ec7a729d91baac6d1e5e790de895f57689f1c8ce061683c2"
    },
    "verdict": "pass",
    "resolution": "Reran the local exact-path test including TestSpritesInstructionUploadUsesLibexecRoot. The live readable-instructions check remains a Review obligation.",
    "attempt": 10
  },
  {
    "id": "controller-compressed",
    "attempt": 12,
    "revision": "a2e24bf7ef8af8cb23cae737b5f16074f722928f",
    "digest": "8b1c19867cef08851607c8f0c23c208f07dbe9868f80cc6f6f20b436499e95f4",
    "command": "(cd apps/backend && go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestSpritesLargeUpload|TestSpritesTransfer|TestSpritesCompressedTransfer|TestSpritesUploadAgentctl|TestSpritesPromote|TestValidateSpriteTransfer|TestSpritesInstructionUploadUsesLibexecRoot)' -count=1 -timeout=180s) && (cd apps/backend && go test -trimpath ./internal/agent/runtime/lifecycle/skill -run '^(TestDeploy_Sprites)' -count=1 -timeout=180s) && (cd apps/backend && go test -trimpath ./internal/office/service -run 'Sprites|Instructions' -count=1 -timeout=180s) && (cd apps/backend && make build-agentctl-linux)",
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
    "id": "one-instructions-path",
    "attempt": 11,
    "revision": "a2e24bf7ef8af8cb23cae737b5f16074f722928f",
    "digest": "8b1c19867cef08851607c8f0c23c208f07dbe9868f80cc6f6f20b436499e95f4",
    "command": "(cd apps/backend && go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestSpritesLargeUpload|TestSpritesTransfer|TestSpritesCompressedTransfer|TestSpritesUploadAgentctl|TestSpritesPromote|TestValidateSpriteTransfer|TestSpritesInstructionUploadUsesLibexecRoot)' -count=1 -timeout=180s) && (cd apps/backend && go test -trimpath ./internal/agent/runtime/lifecycle/skill -run '^(TestDeploy_Sprites)' -count=1 -timeout=180s) && (cd apps/backend && go test -trimpath ./internal/office/service -run 'Sprites|Instructions' -count=1 -timeout=180s) && (cd apps/backend && make build-agentctl-linux)",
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
    "id": "live-readable-instructions",
    "attempt": 1,
    "revision": "a2e24bf7ef8af8cb23cae737b5f16074f722928f",
    "digest": "8b1c19867cef08851607c8f0c23c208f07dbe9868f80cc6f6f20b436499e95f4",
    "command": "(cd apps/backend && env KANDEV_AGENTCTL_LINUX_BINARY=\"$PWD/bin/agentctl-linux-amd64\" go test -trimpath -tags sprites_e2e,fts5 ./internal/agent/runtime/lifecycle -run '^TestSpritesE2EManagedUploads$' -count=1 -timeout=10m -v)",
    "observed": "--- PASS on a temporary Sprite 2 with exit status 0. The run used the test file committed as this revision. The sandbox list was empty after the run.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-live-20270101/dc9cbb0-testfix-TestSpritesE2EManagedUploads.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-live-20270101/dc9cbb0-testfix-TestSpritesE2EManagedUploads.log": "febaa549dc3583e9e6686ae423a5c42f492439604f4eefa0326051111e1fe01b"
    },
    "verdict": "pass",
    "proof_kind": "staging"
  }
]
```

## Resume

```json
{
  "progress": "The local transfer integrity, readable-path fixtures, Office/deployer tests, Linux controller build, tagged compilation, architecture lint, and hooks passed. A peer's live run on an earlier PR head reached the assertions but exited nonzero because goleak found idle HTTP connections; this code closes them. The live Sprites 2 check remains a Review gate.",
  "files": "apps/backend/internal/common/instructionrefs/refs.go; apps/backend/internal/agent/runtime/lifecycle/executor_sprites_operations.go; executor_sprites_remote_test.go; executor_sprites_transfer.go; executor_sprites_transport_test.go; executor_sprites_prepare_test.go; executor_sprites_prepare_e2e_test.go; skill/paths.go; skill/deployer_test.go; office/service/skill_lookup.go; office/service/kubernetes_parity_test.go",
  "evidence": "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-fixup-20270101/local-go-scenarios.log; /Users/cfl12/.cache/kdev-control/runs/sprites-hardening-fixup-20270101/agentctl-linux-build.log; /Users/cfl12/.cache/kdev-control/runs/sprites-hardening-fixup-20270101/sprites-e2e-compile.log",
  "remaining": "Pass the live Sprites 2 check on the current PR head with an fm2_ token from a disposable Sprites 2 test organization. The test shell must set SPRITES_API_TOKEN and KANDEV_REMOTE_CONTINUITY_SPRITES_DISPOSABLE_ORG=1.",
  "next": "(cd apps/backend && make build-agentctl-linux && TMPDIR=/private/tmp SPRITES_API_TOKEN=\"${SPRITES_API_TOKEN:?set an fm2_ token from a disposable Sprites 2 organization}\" KANDEV_REMOTE_CONTINUITY_SPRITES_DISPOSABLE_ORG=1 KANDEV_AGENTCTL_LINUX_BINARY=\"$PWD/bin/agentctl-linux-amd64\" go test -trimpath -tags sprites_e2e,fts5 ./internal/agent/runtime/lifecycle -run '^TestSpritesE2EManagedUploads$' -count=1 -timeout=10m -v)"
}
```
