---
id: "01-transfer"
specification_version: 1
title: "Preserve transfer failures and retry safely"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-SPRITE-RUNTIME-001
acceptance_criteria:
  - AC-EXECUTORS-SPRITE-RUNTIME-001.4
system_design:
  - ../../specs/executors/system-design/sprite-runtime.md
---

# Task 01: Preserve transfer failures and retry safely

## Summary

Exercise the pinned SDK transports with a synthetic 54,390,946-byte helper. Preserve typed causes across cleanup and classify transient failures before redaction. Repair any reproducible transfer defect at its source and verify final bytes, mode and owner before launch.

Trace the entire v1 PUT through the configured HTTP client. Separate the 30-second general API cap from the upload context. Check v2 streaming deadlines independently. Normalize wrapped network failures before redaction. Emit only safe step and aggregate errors at stepSetupEnvironment, including when cleanup fails. Pass the safe reason to order 02.

## In scope

- Fake v1 filesystem and v2 streaming endpoints with one reset
- Both command adapters and fake cleanup

## Out of scope

Live customer retries, provider migration and changes to launch defaults.

## Acceptance

- AC-EXECUTORS-SPRITE-RUNTIME-001.4 A fresh file receives all bytes, passes verification and launches once within budget
- AC-EXECUTORS-SPRITE-RUNTIME-001.4 No unsafe retry, partial launch or secret leakage. Known codes survive both normalization passes and repeated 503 stops at the configured limit

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".changelog/pr-6050.json",
    "apps/backend/internal/agent/runtime/lifecycle/bootstrap_failure.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_transfer.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_helpers.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_operations.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_transport_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_upload_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_remote_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_retry_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_launch.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_launch_error_chain_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_launch_prepare_events_test.go",
    "apps/backend/internal/orchestrator/executor/executor_launch_failure_classification_test.go",
    "apps/backend/internal/task/models/launch_errors.go"
  ],
  "scenarios": [
    {
      "id": "retry",
      "ac": ["AC-EXECUTORS-SPRITE-RUNTIME-001.4"],
      "owner": "01-transfer",
      "setup": "Fake v1 filesystem and v2 streaming endpoints with one reset",
      "action": "Interrupt the first write then allow a clean retry",
      "expected": "A fresh file receives all bytes, passes verification and launches once within budget",
      "check": "TestSpritesLargeUploadUsesSupportedTransport checks payload, cleanup and attempts",
      "surfaces": []
    },
    {
      "id": "terminal",
      "ac": ["AC-EXECUTORS-SPRITE-RUNTIME-001.4"],
      "owner": "01-transfer",
      "setup": "Both command adapters and fake cleanup",
      "action": "Inject gate 80 and 81, script exits 30 through 39, failed test -x, HTTP 403, unknown failure, cancellation, exhausted 503 and failed cleanup",
      "expected": "Preserve operation-specific reasons and both cleanup and primary categories. Stop on cleanup failure. No raw detail in step.error, prepare_result, returned errors or logs",
      "check": "TestSpritesUploadFailureClassification covers terminal statuses and retry limits; TestSpritesCreateInstanceClassifiesControllerUploadFailure checks 36 versus 37, probe, cleanup, unknown provider failure, safe cause normalization, failed step, and event/result projection from the actual CreateInstance error",
      "surfaces": []
    },
    {
      "id": "budget",
      "ac": ["AC-EXECUTORS-SPRITE-RUNTIME-001.4"],
      "owner": "01-transfer",
      "setup": "Pinned v1 PUT and v2 streaming clients with a delayed response, stalled request body, parent cancellation, full upload budget observation, and a held v2 command",
      "action": "Exercise response delay after request upload, cancel a stalled v1 body, verify the attempt budget covers the upload budget, and end a v2 stream at the parent deadline",
      "expected": "A progressing upload can use the full budget. Cancellation stops the stalled v1 write and the v2 stream at the parent deadline. Transient retries remain bounded and unrelated API calls retain their limits",
      "check": "TestSpritesUploadBudget and TestSpritesUploadCancellationAndV2Deadline verify parent deadlines and cleanup; TestSpriteUploadAttemptBudgetCoversOverallUploadBudget protects the full progressing-transfer budget",
      "surfaces": []
    }
  ]
}
```

## Verification

For live confirmation, use an authorized disposable test profile and a synthetic prompt. Verify helper installation, one reply and cleanup. Record the observed generation and redacted transfer evidence. If access is missing, report live confirmation as outstanding. A skipped test cannot establish success.

- AC-EXECUTORS-SPRITE-RUNTIME-001.4 Fake v1 filesystem and v2 streaming endpoints with one reset. Interrupt the first write then allow a clean retry. A fresh file receives all bytes, passes verification and launches once within budget. TestSpritesLargeUploadUsesSupportedTransport checks payload, cleanup and attempts.
- AC-EXECUTORS-SPRITE-RUNTIME-001.4 Both command adapters and fake cleanup. Inject gate exits 80 and 81, script exits 30 through 39, a failed test -x, HTTP 403, unknown failure, cancellation, exhausted 503 and failed cleanup. No unsafe retry, partial launch or secret leakage. Known codes survive both normalization passes and repeated 503 stops at the configured limit. TestSpritesUploadFailureClassification checks redacted outputs, attempt counts and no start.

AC-EXECUTORS-SPRITE-RUNTIME-001.4 TestSpritesUploadBudget checks the delayed v1 response after request upload. TestSpritesUploadCancellationAndV2Deadline checks parent cancellation with a stalled v1 request body and the v2 streaming deadline. TestSpriteUploadAttemptBudgetCoversOverallUploadBudget protects the full upload budget for progressing transfers. These deterministic cases do not claim a live provider upload.

Capture the pre-fix failure and passing output with attempt counts or screenshots for every listed surface. The first scenario is highest risk. Verify it through the actual boundary to catch a false success.

```bash
go -C apps/backend test -trimpath -p=2 -tags fts5 ./internal/agent/runtime/lifecycle ./internal/orchestrator/executor -run '^(TestSpritesLargeUploadUsesSupportedTransport|TestSpritesCreateInstanceClassifiesControllerUploadFailure|TestSpritesUploadFailureClassification|TestSpritesUploadBudget|TestSpritesUploadCancellationAndV2Deadline|TestSpriteUploadAttemptBudgetCoversOverallUploadBudget|TestSafeSpriteCommandErrorRetainsRetryableHTTPStatus|TestSafeSpriteCommandErrorRetainsCommandExitStatus|TestLaunchPrepareCompletionProjectsSpriteControllerFailure|TestSpriteSetupFailure)$' -count=1
```

## Files likely touched

- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites_remote_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites_retry_test.go`

- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites_transfer.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites_helpers.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites_operations.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites_transport_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites_upload_test.go`

## Dependencies

None

## Risks

A cleanup error can mask the original failure or accidentally enable retry. Verify both categories and a single attempt. A shared client change could remove time limits from unrelated API calls.

## Parallelism

sequential

## Inputs

See the linked design and AC-EXECUTORS-SPRITE-RUNTIME-001.4. Extend existing fixtures before adding new ones.

## Results

```json
[
  {
    "id": "retry",
    "attempt": 1,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + working tree",
    "digest": "35f5c7db430d815ffe1118ca96b09c3621ebab70f6a8603fbf2aaff665e32085",
    "observed": "The synthetic 54,390,946-byte helper transferred through the pinned v1 filesystem and v2 streaming adapters, passed byte verification and cleanup, and retried the scripted reset without a partial launch.",
    "commands": [
      "(cd apps/backend && go test -trimpath -tags fts5 ./internal/agent/runtime/lifecycle -run '^(TestSpritesLargeUploadUsesSupportedTransport|TestSpritesUploadFailureClassification|TestSpritesUploadBudget|TestSafeSpriteCommandErrorRetainsRetryableHTTPStatus|TestSafeSpriteCommandErrorRetainsCommandExitStatus)$' -count=1)"
    ],
    "evidence": [
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/kandev-run.go-test.gICeHU0Y.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/kandev-run.go-test.gICeHU0Y.log": "2be291dfd728dda94f17af7d8ee2e4dfcc1cbc1048ac89045bf249579cb9dfc8"
    },
    "verdict": "pass"
  },
  {
    "id": "terminal",
    "attempt": 1,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + working tree",
    "digest": "35f5c7db430d815ffe1118ca96b09c3621ebab70f6a8603fbf2aaff665e32085",
    "observed": "Terminal upload failures, cleanup failures, cancellation, HTTP 403, exhausted 503 and command exits preserved safe operation-specific reasons. Attempts stopped at the limit, no unsafe launch occurred, and normalization retained typed provider status without raw diagnostic output.",
    "commands": [
      "(cd apps/backend && go test -trimpath -tags fts5 ./internal/agent/runtime/lifecycle -run '^(TestSpritesLargeUploadUsesSupportedTransport|TestSpritesUploadFailureClassification|TestSpritesUploadBudget|TestSafeSpriteCommandErrorRetainsRetryableHTTPStatus|TestSafeSpriteCommandErrorRetainsCommandExitStatus)$' -count=1)"
    ],
    "evidence": [
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/kandev-run.go-test.gICeHU0Y.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/kandev-run.go-test.gICeHU0Y.log": "2be291dfd728dda94f17af7d8ee2e4dfcc1cbc1048ac89045bf249579cb9dfc8"
    },
    "verdict": "pass"
  },
  {
    "id": "budget",
    "attempt": 1,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + working tree",
    "digest": "35f5c7db430d815ffe1118ca96b09c3621ebab70f6a8603fbf2aaff665e32085",
    "observed": "Controlled slow progress, request body and header timeouts, and parent cancellation passed with independent upload deadlines. Non-upload API bounds stayed in place; only eligible transient failures with time remaining and verified cleanup retried.",
    "commands": [
      "(cd apps/backend && go test -trimpath -tags fts5 ./internal/agent/runtime/lifecycle -run '^(TestSpritesLargeUploadUsesSupportedTransport|TestSpritesUploadFailureClassification|TestSpritesUploadBudget|TestSafeSpriteCommandErrorRetainsRetryableHTTPStatus|TestSafeSpriteCommandErrorRetainsCommandExitStatus)$' -count=1)"
    ],
    "evidence": [
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/kandev-run.go-test.gICeHU0Y.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/sprite-launch-implementation/kandev-run.go-test.gICeHU0Y.log": "2be291dfd728dda94f17af7d8ee2e4dfcc1cbc1048ac89045bf249579cb9dfc8"
    },
    "verdict": "pass",
    "resolution": "The test suite uses deterministic fake v1 and v2 endpoints; no disposable authenticated Sprite profile is available in this environment, so live provider confirmation remains outstanding."
  },
  {
    "id": "retry",
    "attempt": 2,
    "revision": "d209111caf69701cc34bf0a6c6de77618611e222 + working tree",
    "digest": "7d05d778b03074c50984ed3ed266e2a9a5abf02fe961948bc0d37d7a05754133",
    "observed": "The synthetic 54,390,946-byte helper transferred through the fake v1 filesystem and v2 streaming command, passed byte verification and cleanup, and retried the scripted reset without a partial launch.",
    "commands": [
      "go -C apps/backend test -trimpath -tags fts5 ./internal/agent/runtime/lifecycle ./internal/orchestrator/executor -run '^(TestSpritesLargeUploadUsesSupportedTransport|TestSpritesCreateInstanceClassifiesControllerUploadFailure|TestSpritesUploadFailureClassification|TestSpritesUploadBudget|TestSpritesUploadCancellationAndV2Deadline|TestSafeSpriteCommandErrorRetainsRetryableHTTPStatus|TestSafeSpriteCommandErrorRetainsCommandExitStatus|TestLaunchPrepareCompletionProjectsSpriteControllerFailure|TestSpriteSetupFailure)$' -count=1"
    ],
    "evidence": [
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-evidence/go-focused-tests.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-evidence/go-focused-tests.log": "a3b28f8c7c5aa2d4eb2a8e9086c9564bd0649efb51a34cd6d020b155936641e2"
    },
    "verdict": "pass",
    "resolution": "Fake v1/v2 endpoints were used; no authenticated disposable Sprite profile was available, so live provider confirmation remains outstanding."
  },
  {
    "id": "terminal",
    "attempt": 2,
    "revision": "d209111caf69701cc34bf0a6c6de77618611e222 + working tree",
    "digest": "7d05d778b03074c50984ed3ed266e2a9a5abf02fe961948bc0d37d7a05754133",
    "observed": "Actual CreateInstance failures preserved distinct safe size (exit 36), digest (37), probe, cleanup and unknown reasons. Failed-step progress, launch-completed events and persisted prepare results carried localized safe details without the sentinel. Gate and script exit cases, HTTP 403, cancellation and exhausted 503 retries stayed terminal.",
    "commands": [
      "go -C apps/backend test -trimpath -tags fts5 ./internal/agent/runtime/lifecycle ./internal/orchestrator/executor -run '^(TestSpritesLargeUploadUsesSupportedTransport|TestSpritesCreateInstanceClassifiesControllerUploadFailure|TestSpritesUploadFailureClassification|TestSpritesUploadBudget|TestSpritesUploadCancellationAndV2Deadline|TestSafeSpriteCommandErrorRetainsRetryableHTTPStatus|TestSafeSpriteCommandErrorRetainsCommandExitStatus|TestLaunchPrepareCompletionProjectsSpriteControllerFailure|TestSpriteSetupFailure)$' -count=1"
    ],
    "evidence": [
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-evidence/go-focused-tests.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-evidence/go-focused-tests.log": "a3b28f8c7c5aa2d4eb2a8e9086c9564bd0649efb51a34cd6d020b155936641e2"
    },
    "verdict": "pass",
    "resolution": "The provider was simulated locally; live disposable Sprite confirmation remains outstanding."
  },
  {
    "id": "budget",
    "attempt": 2,
    "revision": "d209111caf69701cc34bf0a6c6de77618611e222 + working tree",
    "digest": "7d05d778b03074c50984ed3ed266e2a9a5abf02fe961948bc0d37d7a05754133",
    "observed": "The v1 response-delay test still drains the request body first. Separate tests now hold a v1 request body until parent cancellation and hold the v2 stream through the parent deadline; request counts and cleanup were checked. No test claims the five-minute per-attempt timeout independently.",
    "commands": [
      "go -C apps/backend test -trimpath -tags fts5 ./internal/agent/runtime/lifecycle ./internal/orchestrator/executor -run '^(TestSpritesLargeUploadUsesSupportedTransport|TestSpritesCreateInstanceClassifiesControllerUploadFailure|TestSpritesUploadFailureClassification|TestSpritesUploadBudget|TestSpritesUploadCancellationAndV2Deadline|TestSafeSpriteCommandErrorRetainsRetryableHTTPStatus|TestSafeSpriteCommandErrorRetainsCommandExitStatus|TestLaunchPrepareCompletionProjectsSpriteControllerFailure|TestSpriteSetupFailure)$' -count=1"
    ],
    "evidence": [
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-evidence/go-focused-tests.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-evidence/go-focused-tests.log": "a3b28f8c7c5aa2d4eb2a8e9086c9564bd0649efb51a34cd6d020b155936641e2"
    },
    "verdict": "pass",
    "resolution": "These deterministic transport tests do not establish live Sprite behavior; live confirmation remains outstanding."
  },
  {
    "id": "retry",
    "attempt": 3,
    "revision": "44b24c02277c9d1540122885b07e4aabe7e7de31 + working tree",
    "digest": "0d8bf058f3bd7cdae68783cc4dbef619794771470db5aa51babbe4a83d3f482f",
    "observed": "The synthetic helper transfer passed byte and executable checks through fake v1 and v2 transports, cleaned temporary data, and retried the scripted reset without partial launch.",
    "commands": [
      "go -C apps/backend test -trimpath -p=2 -tags fts5 ./internal/agent/runtime/lifecycle ./internal/orchestrator/executor -run '^(TestSpritesLargeUploadUsesSupportedTransport|TestSpritesCreateInstanceClassifiesControllerUploadFailure|TestSpritesUploadFailureClassification|TestSpritesUploadBudget|TestSpritesUploadCancellationAndV2Deadline|TestSpriteUploadAttemptBudgetCoversOverallUploadBudget|TestSafeSpriteCommandErrorRetainsRetryableHTTPStatus|TestSafeSpriteCommandErrorRetainsCommandExitStatus|TestLaunchPrepareCompletionProjectsSpriteControllerFailure|TestSpriteSetupFailure)$' -count=1"
    ],
    "evidence": [
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-evidence/go-focused-tests-review-fix.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-evidence/go-focused-tests-review-fix.log": "b4bb74c12582af26fb6f15d58a91b3c1ced8f8dbed1c3d0d4a31c7fd45fa7e08"
    },
    "verdict": "pass",
    "resolution": "The provider was simulated locally; live disposable Sprite confirmation remains outstanding."
  },
  {
    "id": "terminal",
    "attempt": 3,
    "revision": "44b24c02277c9d1540122885b07e4aabe7e7de31 + working tree",
    "digest": "0d8bf058f3bd7cdae68783cc4dbef619794771470db5aa51babbe4a83d3f482f",
    "observed": "Actual CreateInstance failures retained distinct safe size, digest, probe, cleanup, and unknown reasons. Progress, events, persisted results, cancellation, exhausted retries, and sentinel redaction passed the focused suite.",
    "commands": [
      "go -C apps/backend test -trimpath -p=2 -tags fts5 ./internal/agent/runtime/lifecycle ./internal/orchestrator/executor -run '^(TestSpritesLargeUploadUsesSupportedTransport|TestSpritesCreateInstanceClassifiesControllerUploadFailure|TestSpritesUploadFailureClassification|TestSpritesUploadBudget|TestSpritesUploadCancellationAndV2Deadline|TestSpriteUploadAttemptBudgetCoversOverallUploadBudget|TestSafeSpriteCommandErrorRetainsRetryableHTTPStatus|TestSafeSpriteCommandErrorRetainsCommandExitStatus|TestLaunchPrepareCompletionProjectsSpriteControllerFailure|TestSpriteSetupFailure)$' -count=1"
    ],
    "evidence": [
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-evidence/go-focused-tests-review-fix.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-evidence/go-focused-tests-review-fix.log": "b4bb74c12582af26fb6f15d58a91b3c1ced8f8dbed1c3d0d4a31c7fd45fa7e08"
    },
    "verdict": "pass",
    "resolution": "The provider was simulated locally; live disposable Sprite confirmation remains outstanding."
  },
  {
    "id": "budget",
    "attempt": 3,
    "revision": "44b24c02277c9d1540122885b07e4aabe7e7de31 + working tree",
    "digest": "0d8bf058f3bd7cdae68783cc4dbef619794771470db5aa51babbe4a83d3f482f",
    "observed": "The five-minute child timeout was shorter than the ten-minute upload budget; the invariant test failed before the fix. The attempt cap now matches the full upload timeout, and the same test passes. The v1 body-stall cancellation and v2 parent-deadline tests still pass with cleanup. No live provider was used.",
    "commands": [
      "go -C apps/backend test -trimpath -p=2 -tags fts5 ./internal/agent/runtime/lifecycle -run '^TestSpriteUploadAttemptBudgetCoversOverallUploadBudget$' -count=1",
      "go -C apps/backend test -trimpath -p=2 -tags fts5 ./internal/agent/runtime/lifecycle ./internal/orchestrator/executor -run '^(TestSpritesLargeUploadUsesSupportedTransport|TestSpritesCreateInstanceClassifiesControllerUploadFailure|TestSpritesUploadFailureClassification|TestSpritesUploadBudget|TestSpritesUploadCancellationAndV2Deadline|TestSpriteUploadAttemptBudgetCoversOverallUploadBudget|TestSafeSpriteCommandErrorRetainsRetryableHTTPStatus|TestSafeSpriteCommandErrorRetainsCommandExitStatus|TestLaunchPrepareCompletionProjectsSpriteControllerFailure|TestSpriteSetupFailure)$' -count=1",
      "bash scripts/lint-go-changed apps/backend/internal/agent/runtime/lifecycle/executor_sprites.go apps/backend/internal/agent/runtime/lifecycle/executor_sprites_retry_test.go"
    ],
    "evidence": [
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-evidence/go-upload-full-budget-red-final.log",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-evidence/go-upload-full-budget-green.log",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-evidence/go-focused-tests-review-fix.log",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-evidence/go-lint-review-fix.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-evidence/go-upload-full-budget-red-final.log": "1855f571858fef20b9fd30e97316ff97975d29d05f8f89e0dbd9e6e4ef8e3bb8",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-evidence/go-upload-full-budget-green.log": "87b94491308c27b41f9ace8eed3c9dbaacfd85b87c27e4e9436ac30953e1829f",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-evidence/go-focused-tests-review-fix.log": "b4bb74c12582af26fb6f15d58a91b3c1ced8f8dbed1c3d0d4a31c7fd45fa7e08",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-evidence/go-lint-review-fix.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "verdict": "pass",
    "resolution": "Fake v1/v2 endpoints only; live disposable Sprite confirmation remains outstanding."
  },
  {
    "id": "retry",
    "attempt": 4,
    "revision": "6d7de73d43d9cf98ddbb3f4c7e977bf14dace3d7 + working tree",
    "digest": "e7c0ea505f0af5ea87791bdbfa55c0685d421a781b4f5f9f45debbcb84437b54",
    "observed": "The synthetic 54,390,946-byte transfer passed through both fake transports, verified final bytes and executable mode, cleaned temporary data, and retried the scripted reset without partial launch. This is simulated transport evidence, not live Sprite proof.",
    "commands": [
      "go -C apps/backend test -trimpath -p=2 -tags fts5 ./internal/agent/runtime/lifecycle ./internal/orchestrator/executor ./internal/orchestrator -run '^(TestSpritesLargeUploadUsesSupportedTransport|TestSpritesCreateInstanceClassifiesControllerUploadFailure|TestSpritesUploadFailureClassification|TestSpritesUploadBudget|TestSpritesUploadCancellationAndV2Deadline|TestSpriteUploadAttemptBudgetCoversOverallUploadBudget|TestSafeSpriteCommandErrorRetainsRetryableHTTPStatus|TestSafeSpriteCommandErrorRetainsCommandExitStatus|TestLaunchPrepareCompletionProjectsSpriteControllerFailure|TestSpriteSetupFailure|TestRemoteContinuityProjectionStartupPreparation)$' -count=1"
    ],
    "evidence": [
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-validation/go-focused.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-validation/go-focused.log": "87fb19320166ffd912d086fd605ebf5e2772abb5770893086eed21aadb25c54e"
    },
    "verdict": "pass",
    "resolution": "Fake v1/v2 endpoints only; live disposable Sprite confirmation remains outstanding."
  },
  {
    "id": "terminal",
    "attempt": 4,
    "revision": "6d7de73d43d9cf98ddbb3f4c7e977bf14dace3d7 + working tree",
    "digest": "e7c0ea505f0af5ea87791bdbfa55c0685d421a781b4f5f9f45debbcb84437b54",
    "observed": "Actual CreateInstance failure classification retained safe size (36), digest (37), probe, cleanup, and unknown reasons. Failed-step state, launch events, persisted prepare results, cleanup causes, retry exhaustion, and sentinel redaction passed the focused suite.",
    "commands": [
      "go -C apps/backend test -trimpath -p=2 -tags fts5 ./internal/agent/runtime/lifecycle ./internal/orchestrator/executor ./internal/orchestrator -run '^(TestSpritesLargeUploadUsesSupportedTransport|TestSpritesCreateInstanceClassifiesControllerUploadFailure|TestSpritesUploadFailureClassification|TestSpritesUploadBudget|TestSpritesUploadCancellationAndV2Deadline|TestSpriteUploadAttemptBudgetCoversOverallUploadBudget|TestSafeSpriteCommandErrorRetainsRetryableHTTPStatus|TestSafeSpriteCommandErrorRetainsCommandExitStatus|TestLaunchPrepareCompletionProjectsSpriteControllerFailure|TestSpriteSetupFailure|TestRemoteContinuityProjectionStartupPreparation)$' -count=1",
      "bash scripts/lint-go-changed"
    ],
    "evidence": [
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-validation/go-focused.log",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-validation/go-changed-lint.status"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-validation/go-focused.log": "87fb19320166ffd912d086fd605ebf5e2772abb5770893086eed21aadb25c54e",
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-validation/go-changed-lint.status": "0b86db9393f0479a356304265c4997465153c7acb037620ed17e7a7414319141"
    },
    "verdict": "pass",
    "resolution": "The provider boundary remains covered by fake-controller tests; live provider confirmation is unavailable."
  },
  {
    "id": "budget",
    "attempt": 4,
    "revision": "6d7de73d43d9cf98ddbb3f4c7e977bf14dace3d7 + working tree",
    "digest": "e7c0ea505f0af5ea87791bdbfa55c0685d421a781b4f5f9f45debbcb84437b54",
    "observed": "The response-delay case drains the body first. Separate cases stall the v1 request body until parent cancellation and hold v2 streaming through the parent deadline; attempt budget, bounded retries, and cleanup were checked. No independent proof of a five-minute per-attempt timeout is claimed.",
    "commands": [
      "go -C apps/backend test -trimpath -p=2 -tags fts5 ./internal/agent/runtime/lifecycle ./internal/orchestrator/executor ./internal/orchestrator -run '^(TestSpritesLargeUploadUsesSupportedTransport|TestSpritesCreateInstanceClassifiesControllerUploadFailure|TestSpritesUploadFailureClassification|TestSpritesUploadBudget|TestSpritesUploadCancellationAndV2Deadline|TestSpriteUploadAttemptBudgetCoversOverallUploadBudget|TestSafeSpriteCommandErrorRetainsRetryableHTTPStatus|TestSafeSpriteCommandErrorRetainsCommandExitStatus|TestLaunchPrepareCompletionProjectsSpriteControllerFailure|TestSpriteSetupFailure|TestRemoteContinuityProjectionStartupPreparation)$' -count=1"
    ],
    "evidence": [
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-validation/go-focused.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/review-6050-correction-20261221/final-validation/go-focused.log": "87fb19320166ffd912d086fd605ebf5e2772abb5770893086eed21aadb25c54e"
    },
    "verdict": "pass",
    "resolution": "All transfer cases use local fake endpoints; live Sprite confirmation remains outstanding."
  }
]
```
