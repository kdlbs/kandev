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
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_transfer.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_helpers.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_operations.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_transport_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_upload_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_remote_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_retry_test.go"
  ],
  "scenarios": [
    {
      "id": "retry",
      "ac": [
        "AC-EXECUTORS-SPRITE-RUNTIME-001.4"
      ],
      "owner": "01-transfer",
      "setup": "Fake v1 filesystem and v2 streaming endpoints with one reset",
      "action": "Interrupt the first write then allow a clean retry",
      "expected": "A fresh file receives all bytes, passes verification and launches once within budget",
      "check": "TestSpritesLargeUploadUsesSupportedTransport checks payload, cleanup and attempts",
      "surfaces": []
    },
    {
      "id": "terminal",
      "ac": [
        "AC-EXECUTORS-SPRITE-RUNTIME-001.4"
      ],
      "owner": "01-transfer",
      "setup": "Both command adapters and fake cleanup",
      "action": "Inject gate 80 and 81, script exits 30 through 39, failed test -x, HTTP 403, unknown failure, cancellation, exhausted 503 and failed cleanup",
      "expected": "Preserve operation-specific reasons and both cleanup and primary categories. Stop on cleanup failure. No raw detail in step.error, prepare_result, returned errors or logs",
      "check": "TestSpritesUploadFailureClassification checks redacted outputs, attempt counts and no start",
      "surfaces": []
    },
    {
      "id": "budget",
      "ac": [
        "AC-EXECUTORS-SPRITE-RUNTIME-001.4"
      ],
      "owner": "01-transfer",
      "setup": "Pinned v1 PUT and v2 streaming clients with delayed reads and responses",
      "action": "Exercise slow progress, body write timeout, header timeout and parent cancellation",
      "expected": "Slow upload succeeds inside budget. Only transient failures with time remaining and verified cleanup retry. General API calls stay bounded",
      "check": "TestSpritesUploadBudget verifies effective deadlines and request counts",
      "surfaces": []
    }
  ]
}
```

## Verification

For live confirmation, use an authorized disposable test profile and a synthetic prompt. Verify helper installation, one reply and cleanup. Record the observed generation and redacted transfer evidence. If access is missing, report live confirmation as outstanding. A skipped test cannot establish success.

- AC-EXECUTORS-SPRITE-RUNTIME-001.4 Fake v1 filesystem and v2 streaming endpoints with one reset. Interrupt the first write then allow a clean retry. A fresh file receives all bytes, passes verification and launches once within budget. TestSpritesLargeUploadUsesSupportedTransport checks payload, cleanup and attempts.
- AC-EXECUTORS-SPRITE-RUNTIME-001.4 Both command adapters and fake cleanup. Inject gate exits 80 and 81, script exits 30 through 39, a failed test -x, HTTP 403, unknown failure, cancellation, exhausted 503 and failed cleanup. No unsafe retry, partial launch or secret leakage. Known codes survive both normalization passes and repeated 503 stops at the configured limit. TestSpritesUploadFailureClassification checks redacted outputs, attempt counts and no start.

AC-EXECUTORS-SPRITE-RUNTIME-001.4 TestSpritesUploadBudget checks slow reads and wrapped body and header timeouts on both adapters with controlled deadlines. Check retained non-upload limits, prompt cancellation and redaction using sentinel errors.

Capture the pre-fix failure and passing output with attempt counts or screenshots for every listed surface. The first scenario is highest risk. Verify it through the actual boundary to catch a false success.

```bash
cd apps/backend && go test -trimpath -tags fts5 ./internal/agent/runtime/lifecycle -run '^Test(Sprites(Upload|LargeUpload|Transfer|Restricted)|SafeSpriteCommandError)' -count=1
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
  }
]
```
