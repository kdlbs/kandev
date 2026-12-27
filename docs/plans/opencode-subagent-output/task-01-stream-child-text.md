---
id: "01-stream-child-text"
specification_version: 1
title: "Stream child text into its job"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-BACKGROUND-WORK-004
  - REQ-AGENTS-SUBAGENT-LIFECYCLE-006
acceptance_criteria:
  - AC-AGENTS-BACKGROUND-WORK-004.1
  - AC-AGENTS-SUBAGENT-LIFECYCLE-006.2
system_design:
  - ../../specs/agents/system-design/background-work.md
  - ../../specs/agents/system-design/subagent-provider-lifecycle.md
---

# Task 01: Stream child text into its job

## Summary

Send OpenCode child assistant text through the existing workload output stream.
The current desktop and phone details then show it live and after completion
without web changes.

## In scope

- New `opencode_child_output.go` with the child capability declaration, the
  text buffer and the chunk event builder. Keep `opencode_child.go` below its
  800-line limit.
- Use the declaration on both the card payload and the observation, with output
  `stream`. Leave transcript `false` until order 02 can render it.
- Buffer and flush per the
  [output design](../../specs/agents/system-design/subagent-provider-lifecycle.md#opencode-child-output-in-background-work),
  including retirement, new rounds, and adapter close.
- Mark retention gaps visibly when chunk append fails or an offset skips text.

## Out of scope

- Web changes, result-text changes and other providers.
- Changes to `InspectionOnlyWorkloadCapabilities()`, which other adapters use.

## Acceptance

1. A running child declares output `stream`, and its text arrives in ordered
   chunks after the running observation and before the terminal one.
2. Text without newlines, text around tool frames, retirement, adapter close
   and a follow-up round lose no buffered text and never mix runs. Small
   deltas are combined. Retention gaps are marked as truncated.
3. Stored output survives settlement. Child text opens no turn and creates no
   root message.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agentctl/server/adapter/transport/acp/opencode_child.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/opencode_child_output.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/opencode_child_output_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/opencode_child_test.go",
    "apps/backend/internal/agentctl/types/streams/background_work.go",
    "apps/backend/internal/agentctl/types/streams/background_work_contract.go",
    "apps/backend/internal/orchestrator/event_handlers_background_work.go",
    "apps/backend/internal/orchestrator/opencode_child_output_delivery_test.go",
    "apps/backend/internal/task/service/background_work.go"
  ],
  "scenarios": [
    {
      "id": "child-text-stream",
      "ac": ["AC-AGENTS-BACKGROUND-WORK-004.1"],
      "owner": "01-stream-child-text",
      "setup": "Start one confirmed child through the simulated wire",
      "action": "Send small text deltas, a tool call, more text and completion",
      "expected": "Combined chunks have contiguous byte offsets, one work ID and precede the terminal observation",
      "check": "Go adapter test TestOpenCodeChildOutputStreams",
      "surfaces": []
    },
    {
      "id": "child-text-boundaries",
      "ac": ["AC-AGENTS-BACKGROUND-WORK-004.1"],
      "owner": "01-stream-child-text",
      "setup": "Buffer text without a newline",
      "action": "Exceed 1 KiB, interrupt, replace the session and start a follow-up round in separate cases",
      "expected": "Buffered text is flushed once to its own run and offsets restart for the new run",
      "check": "Go adapter test TestOpenCodeChildOutputBoundaries",
      "surfaces": []
    },
    {
      "id": "child-text-delivery",
      "ac": [
        "AC-AGENTS-BACKGROUND-WORK-004.1",
        "AC-AGENTS-SUBAGENT-LIFECYCLE-006.2"
      ],
      "owner": "01-stream-child-text",
      "setup": "Persist a running child whose parent turn has ended",
      "action": "Deliver output chunks and the terminal event, then read the job again",
      "expected": "The stored job keeps all text, no turn is opened and no root message exists",
      "check": "Go orchestrator test TestOpenCodeChildOutputDelivery",
      "surfaces": []
    }
  ]
}
```

## Verification

The most likely serious failure is a lost final sentence when the terminal
frame arrives before a buffer boundary. `child-text-boundaries` exposes it.
Run the new tests before the correction and confirm they fail on output `none`.

```bash
(cd apps/backend && go test -trimpath -p=2 ./internal/agentctl/server/adapter/transport/acp ./cmd/mock-agent ./internal/orchestrator ./internal/task/service -run 'TestOpenCode|TestBackgroundWorkOutput|TestMarkBackgroundWorkloadOutputTruncated|TestFailedOutputRetentionMarksGapBeforePublishingLiveChunk' -count=1)
KANDEV_GO_LINT_TIMEOUT=10m bash scripts/lint-go-changed apps/backend/internal/agentctl/server/adapter/transport/acp/adapter.go apps/backend/internal/agentctl/server/adapter/transport/acp/opencode_child.go apps/backend/internal/agentctl/server/adapter/transport/acp/opencode_child_output_test.go apps/backend/internal/orchestrator/background_work_projection_test.go apps/backend/internal/orchestrator/event_handlers_background_work.go apps/backend/internal/orchestrator/service.go apps/backend/internal/task/service/background_work.go apps/backend/internal/task/service/background_work_test.go

## Files likely touched

- `apps/backend/internal/agentctl/server/adapter/transport/acp/opencode_child.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/opencode_child_output.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/opencode_child_output_test.go`
- `apps/backend/internal/orchestrator/opencode_child_output_delivery_test.go`

## Dependencies

None.

## Risks

- Output must carry the child card as `ParentToolCallID`. Otherwise a session
  held after Stop could treat it as agent-started work.

## Parallelism

`sequential`

## Inputs

- `claude_shell_output.go` for the existing chunk producer.
- `opencode_child_test.go` for wire helpers.

## Results

```json
[
  {
    "id": "child-text-stream",
    "attempt": 1,
    "verdict": "fail",
    "evidence": [
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/adapter-baseline.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/adapter-baseline.log": "cb57e655aef0b6b27bb64544c9346718d00fb2606a7ceb5f16f55adca69402b5"
    },
    "revision": "cfe6b9455b58d497e020c36ca8e8910d183a0da9 + OpenCode working tree",
    "digest": "cc9fa4eeabf2d6b1959625c0c44442a6996b3d4e073ca0cfc43d1a7c6ef59082",
    "observed": "The original adapter declared output none where the regression required stream.",
    "command": "Go test of TestOpenCodeChildOutputStreams with a read-only overlay of the base adapter.",
    "revision_description": "Original adapter with the new regression test."
  },
  {
    "id": "child-text-stream",
    "attempt": 2,
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/adapter-race-initial.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/adapter-race-initial.log": "5f25c8d6f2d6145fadae8e59810fa52fb98d43ef6cc60bb6c25d93fe24b80d66"
    },
    "revision": "cfe6b9455b58d497e020c36ca8e8910d183a0da9 + OpenCode working tree",
    "digest": "cc9fa4eeabf2d6b1959625c0c44442a6996b3d4e073ca0cfc43d1a7c6ef59082",
    "observed": "Running precedes contiguous text chunks and terminal follows them.",
    "command": "go test -trimpath -p=2 -race ./internal/agentctl/server/adapter/transport/acp -run 'TestOpenCode' -count=1",
    "resolution": "The adapter declares streaming and flushes grouped text at the tested boundaries."
  },
  {
    "id": "child-text-boundaries",
    "attempt": 1,
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/adapter-race-initial.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/adapter-race-initial.log": "5f25c8d6f2d6145fadae8e59810fa52fb98d43ef6cc60bb6c25d93fe24b80d66"
    },
    "revision": "cfe6b9455b58d497e020c36ca8e8910d183a0da9 + OpenCode working tree",
    "digest": "cc9fa4eeabf2d6b1959625c0c44442a6996b3d4e073ca0cfc43d1a7c6ef59082",
    "observed": "Newline, size, interruption, retirement, and follow-up boundaries preserved buffered text and run offsets.",
    "command": "go test -trimpath -p=2 -race ./internal/agentctl/server/adapter/transport/acp -run 'TestOpenCode' -count=1"
  },
  {
    "id": "child-text-delivery",
    "attempt": 1,
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/delivery.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/delivery.log": "a28b1c7b26e4923fe672d9d725b6c3d37867a45c15cf1c93ba2b597d257dd4c9"
    },
    "revision": "cfe6b9455b58d497e020c36ca8e8910d183a0da9 + OpenCode working tree",
    "digest": "cc9fa4eeabf2d6b1959625c0c44442a6996b3d4e073ca0cfc43d1a7c6ef59082",
    "observed": "The SQLite-backed delivery test retained the completed child output without a new turn or root message. Task-service output regressions passed.",
    "command": "go test -trimpath -p=2 ./internal/orchestrator ./internal/task/service -run 'TestOpenCodeChild|TestBackgroundWorkOutput' -count=1"
  },
  {
    "id": "child-text-stream",
    "attempt": 3,
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/adapter-race-final.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/adapter-race-final.log": "33997597636789ef1388ca7ec6b0138051aed1a5949f797a90717e98a4499bf3"
    },
    "revision": "cfe6b9455b58d497e020c36ca8e8910d183a0da9 + OpenCode working tree",
    "digest": "115bea9a006b759541776f1c0308473e20454da7623a787ffb7ba5257495dfe3",
    "observed": "Running, text chunks, and terminal observations arrived in order with transcript support enabled.",
    "command": "go test -trimpath -p=2 -race ./internal/agentctl/server/adapter/transport/acp -run 'TestOpenCode' -count=1",
    "resolution": "Rechecked on the integrated candidate after enabling transcript support."
  },
  {
    "id": "child-text-boundaries",
    "attempt": 2,
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/adapter-race-final.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/adapter-race-final.log": "33997597636789ef1388ca7ec6b0138051aed1a5949f797a90717e98a4499bf3"
    },
    "revision": "cfe6b9455b58d497e020c36ca8e8910d183a0da9 + OpenCode working tree",
    "digest": "115bea9a006b759541776f1c0308473e20454da7623a787ffb7ba5257495dfe3",
    "observed": "The updated adapter passed all OpenCode buffer, interruption, retirement, and follow-up checks under the race detector.",
    "command": "go test -trimpath -p=2 -race ./internal/agentctl/server/adapter/transport/acp -run 'TestOpenCode' -count=1",
    "resolution": "Rechecked on the integrated candidate after enabling transcript support."
  },
  {
    "id": "child-text-delivery",
    "attempt": 2,
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/backend-final.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/backend-final.log": "1fd917575016c96fc3ec4f32f71503d63c3e65a4f087395e47bc5084bf191688"
    },
    "revision": "cfe6b9455b58d497e020c36ca8e8910d183a0da9 + OpenCode working tree",
    "digest": "115bea9a006b759541776f1c0308473e20454da7623a787ffb7ba5257495dfe3",
    "observed": "The integrated candidate passed the persistence and turn-isolation regressions in the orchestrator and task service.",
    "command": "go test -trimpath -p=2 ./internal/agentctl/server/adapter/transport/acp ./cmd/mock-agent ./internal/orchestrator ./internal/task/service -run 'TestOpenCode|TestBackgroundWorkOutput' -count=1",
    "resolution": "Rechecked on the integrated candidate after enabling transcript support."
  },
  {
    "id": "child-text-stream",
    "attempt": 4,
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/review/adapter-race.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/review/adapter-race.log": "d82f0ee562141b0147ccbc2dbcd0cb857f02ccb0a91df591a6c55276f0833db3"
    },
    "revision": "cfe6b9455b58d497e020c36ca8e8910d183a0da9 + review-corrected working tree",
    "digest": "80f3bacee59a2d586440ba35dd58b2c5583446a26a9274dd34c67293331bcbaa",
    "observed": "The OpenCode wire suite passed the ordered streaming regression.",
    "command": "go test -trimpath -p=2 -race ./internal/agentctl/server/adapter/transport/acp -run 'TestOpenCode' -count=1",
    "resolution": "Repeated against the updated design and adapter tests."
  },
  {
    "id": "child-text-boundaries",
    "attempt": 3,
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/review/adapter-race.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/review/adapter-race.log": "d82f0ee562141b0147ccbc2dbcd0cb857f02ccb0a91df591a6c55276f0833db3"
    },
    "revision": "cfe6b9455b58d497e020c36ca8e8910d183a0da9 + review-corrected working tree",
    "digest": "80f3bacee59a2d586440ba35dd58b2c5583446a26a9274dd34c67293331bcbaa",
    "observed": "The existing flush checks and new one-newline, two-newline, and tool-before-text cases passed with contiguous UTF-8 byte offsets.",
    "command": "go test -trimpath -p=2 -race ./internal/agentctl/server/adapter/transport/acp -run 'TestOpenCode' -count=1",
    "resolution": "Covered the additional separator boundaries identified in review."
  },
  {
    "id": "child-text-delivery",
    "attempt": 3,
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/review/backend-results.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/review/backend-results.log": "149d4f7419b8705758b4c3f8704e110aacc8410d3819d394a7de430b7e628c5a"
    },
    "revision": "cfe6b9455b58d497e020c36ca8e8910d183a0da9 + review-corrected working tree",
    "digest": "80f3bacee59a2d586440ba35dd58b2c5583446a26a9274dd34c67293331bcbaa",
    "observed": "Focused adapter, mock, orchestrator, and task storage regressions passed.",
    "command": "go test -trimpath -p=2 ./internal/agentctl/server/adapter/transport/acp ./cmd/mock-agent ./internal/orchestrator ./internal/task/service -run 'TestOpenCode|TestBackgroundWorkOutput' -count=1",
    "resolution": "Repeated after the review correction."
  },
  {
    "id": "child-text-stream",
    "attempt": 5,
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/review/adapter-race-final.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/review/adapter-race-final.log": "7d1ea338a512f22b9bd437b6093bdb73a43685b76aa5f62cc42b9ba144da7667"
    },
    "revision": "cfe6b9455b58d497e020c36ca8e8910d183a0da9 + review-corrected working tree",
    "digest": "5b5ded73266aa3eb5f06f809d28b20a3d29714db41f08d0afc7c8ee7b9e4d3c3",
    "observed": "The OpenCode wire suite passed the ordered streaming regression.",
    "command": "go test -trimpath -p=2 -race ./internal/agentctl/server/adapter/transport/acp -run 'TestOpenCode' -count=1",
    "resolution": "Repeated against the final design with local delivery-gap recovery."
  },
  {
    "id": "child-text-boundaries",
    "attempt": 4,
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/review/adapter-race-final.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/review/adapter-race-final.log": "7d1ea338a512f22b9bd437b6093bdb73a43685b76aa5f62cc42b9ba144da7667"
    },
    "revision": "cfe6b9455b58d497e020c36ca8e8910d183a0da9 + review-corrected working tree",
    "digest": "5b5ded73266aa3eb5f06f809d28b20a3d29714db41f08d0afc7c8ee7b9e4d3c3",
    "observed": "The original flush checks and new separator cases passed with contiguous UTF-8 byte offsets.",
    "command": "go test -trimpath -p=2 -race ./internal/agentctl/server/adapter/transport/acp -run 'TestOpenCode' -count=1",
    "resolution": "Repeated against the final design with local delivery-gap recovery."
  },
  {
    "id": "child-text-delivery",
    "attempt": 4,
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/review/backend-results-final.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/review/backend-results-final.log": "0d12ee2b0fd979a081004c994e0cabf9487fbd7843a947d37d21de768db50749"
    },
    "revision": "cfe6b9455b58d497e020c36ca8e8910d183a0da9 + review-corrected working tree",
    "digest": "5b5ded73266aa3eb5f06f809d28b20a3d29714db41f08d0afc7c8ee7b9e4d3c3",
    "observed": "Adapter, mock, orchestrator, and task storage regressions passed.",
    "command": "go test -trimpath -p=2 ./internal/agentctl/server/adapter/transport/acp ./cmd/mock-agent ./internal/orchestrator ./internal/task/service -run 'TestOpenCode|TestBackgroundWorkOutput' -count=1",
    "resolution": "Repeated against the final design with local delivery-gap recovery."
  },
  {
    "id": "child-text-stream",
    "attempt": 6,
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/review/final-fixup/backend-tests.log",
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/review/final-fixup/go-lint.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/review/final-fixup/backend-tests.log": "7cb651f62014468fd075f2673e022cff9aa57ad20ec7a0cd2aaf80e0c467f653",
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/review/final-fixup/go-lint.log": "5df3bed94a29a7f6c1ccd35ae48a2ee7645cf36a79a96183ee328c2b8238e064"
    },
    "revision": "7679d029b0a5737dad623685fb7744f399ec6b76 + final fixup working tree",
    "digest": "4b32582cd616d668df7efd94a1d70e9122f41ca8057a5dd7a23431d113143328",
    "observed": "Adapter, mock-agent, orchestrator and task-service tests passed; changed-package Go lint reported 0 issues.",
    "command": "go test -trimpath -p=2 ./internal/agentctl/server/adapter/transport/acp ./cmd/mock-agent ./internal/orchestrator ./internal/task/service -run 'TestOpenCode|TestBackgroundWorkOutput|TestMarkBackgroundWorkloadOutputTruncated|TestFailedOutputRetentionMarksGapBeforePublishingLiveChunk' -count=1; changed-package scripts/lint-go-changed.",
    "resolution": "The final candidate preserves output order, flushes a short tail at adapter close and records missing retained output as truncated."
  },
  {
    "id": "child-text-boundaries",
    "attempt": 5,
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/review/final-fixup/backend-tests.log",
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/review/final-fixup/go-lint.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/review/final-fixup/backend-tests.log": "7cb651f62014468fd075f2673e022cff9aa57ad20ec7a0cd2aaf80e0c467f653",
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/review/final-fixup/go-lint.log": "5df3bed94a29a7f6c1ccd35ae48a2ee7645cf36a79a96183ee328c2b8238e064"
    },
    "revision": "7679d029b0a5737dad623685fb7744f399ec6b76 + final fixup working tree",
    "digest": "4b32582cd616d668df7efd94a1d70e9122f41ca8057a5dd7a23431d113143328",
    "observed": "The OpenCode adapter boundary tests passed, including adapter-close flush and separator offsets; changed-package Go lint reported 0 issues.",
    "command": "go test -trimpath -p=2 ./internal/agentctl/server/adapter/transport/acp ./cmd/mock-agent ./internal/orchestrator ./internal/task/service -run 'TestOpenCode|TestBackgroundWorkOutput|TestMarkBackgroundWorkloadOutputTruncated|TestFailedOutputRetentionMarksGapBeforePublishingLiveChunk' -count=1; changed-package scripts/lint-go-changed.",
    "resolution": "Buffered text retains contiguous byte offsets through all tested boundaries."
  },
  {
    "id": "child-text-delivery",
    "attempt": 5,
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/review/final-fixup/backend-tests.log",
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/review/final-fixup/go-lint.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/review/final-fixup/backend-tests.log": "7cb651f62014468fd075f2673e022cff9aa57ad20ec7a0cd2aaf80e0c467f653",
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/review/final-fixup/go-lint.log": "5df3bed94a29a7f6c1ccd35ae48a2ee7645cf36a79a96183ee328c2b8238e064"
    },
    "revision": "7679d029b0a5737dad623685fb7744f399ec6b76 + final fixup working tree",
    "digest": "4b32582cd616d668df7efd94a1d70e9122f41ca8057a5dd7a23431d113143328",
    "observed": "Focused orchestrator and task-service output tests passed, including a failed append gap marker and forward-offset truncation; changed-package Go lint reported 0 issues.",
    "command": "go test -trimpath -p=2 ./internal/agentctl/server/adapter/transport/acp ./cmd/mock-agent ./internal/orchestrator ./internal/task/service -run 'TestOpenCode|TestBackgroundWorkOutput|TestMarkBackgroundWorkloadOutputTruncated|TestFailedOutputRetentionMarksGapBeforePublishingLiveChunk' -count=1; changed-package scripts/lint-go-changed.",
    "resolution": "Persist truncation on failed retention and offset gaps before subsequent reads can imply complete output."
  }
]
```
