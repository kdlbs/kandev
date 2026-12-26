---
id: "01-advisory-review"
specification_version: 1
title: "Separate review evidence from completion"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-STEP-AUTHORITY-011
acceptance_criteria:
  - AC-TASKS-STEP-AUTHORITY-011.1
  - AC-TASKS-STEP-AUTHORITY-011.2
system_design:
  - ../../specs/tasks/system-design/workflow-completion-continuity.md
---

# Task 01: Separate review evidence from completion

## Summary

Reproduce the refused owner signal after an offered review goes stale. Remove the implicit veto throughout automatic advancement while keeping review writes protected.

## In scope

- Extend existing tests first. Cover request creation through the source signal and the actual destination commit.
- Remove candidate disposition and digest vetoes, preserve correction acknowledgments and separate renewal from admission.
- Explain the advisory flag in MCP help and public workflow tips.

## Out of scope

- Schema changes, new policy, UI or changes to live sessions.

## Acceptance

- AC-TASKS-STEP-AUTHORITY-011.1 covers retry and transition parity for persisted and fresh offers.
- AC-TASKS-STEP-AUTHORITY-011.2 protects configured checks, evidence and ownership.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/backendapp/workflow_completion_public_surface_test.go",
    "apps/backend/internal/backendapp/workflow_review_discovery_test.go",
    "apps/backend/internal/github/workflow_provider_test.go",
    "apps/backend/internal/mcp/handlers/handlers.go",
    "apps/backend/internal/mcp/handlers/step_complete_test.go",
    "apps/backend/internal/mcp/handlers/workflow_revision_failclosed_test.go",
    "apps/backend/internal/mcp/handlers/workflow_revision_handler_test.go",
    "apps/backend/internal/mcp/handlers/workflow_revision_handlers.go",
    "apps/backend/internal/mcp/handlers/workflow_revision_test.go",
    "apps/backend/internal/mcp/handlers/workflow_wait_sources.go",
    "apps/backend/internal/mcp/server/server.go",
    "apps/backend/internal/mcp/server/workflow_revision_test.go",
    "apps/backend/internal/orchestrator/event_handlers_clarification_test.go",
    "apps/backend/internal/orchestrator/event_handlers_test.go",
    "apps/backend/internal/orchestrator/event_handlers_workflow.go",
    "apps/backend/internal/orchestrator/event_handlers_workflow_profile_session_policy_test.go",
    "apps/backend/internal/orchestrator/service.go",
    "apps/backend/internal/orchestrator/step_completion_outcomes_acceptance_test.go",
    "apps/backend/internal/orchestrator/workflow_commit_test.go",
    "apps/backend/internal/orchestrator/workflow_dedup_test.go",
    "apps/backend/internal/orchestrator/workflow_journey_test.go",
    "apps/backend/internal/orchestrator/workflow_owner_test.go",
    "apps/backend/internal/orchestrator/workflow_review_guard_test.go",
    "apps/backend/internal/orchestrator/workflow_revision.go",
    "apps/backend/internal/orchestrator/workflow_revision_test.go",
    "apps/backend/internal/orchestrator/workflow_store.go",
    "apps/backend/internal/task/models/workflow_review.go",
    "apps/backend/internal/task/repository/sqlite/review_candidate.go",
    "apps/backend/internal/task/repository/sqlite/review_candidate_postgres_test.go",
    "apps/backend/internal/task/repository/sqlite/review_candidate_test.go",
    "apps/backend/internal/task/repository/sqlite/review_input_digest.go",
    "apps/backend/internal/task/repository/sqlite/task.go",
    "apps/backend/internal/task/repository/sqlite/workflow_completion_test.go",
    "apps/backend/internal/task/repository/sqlite/workflow_review_generation_test.go",
    "docs/public/automation-and-mcp.md",
    "docs/public/workflow-tips.md"
  ],
  "scenarios": [
    {
      "id": "retry",
      "ac": [
        "AC-TASKS-STEP-AUTHORITY-011.1"
      ],
      "owner": "01-advisory-review",
      "setup": "Offer review via MCP into a signal-only step. Change the PR head and reopen the database with a requested candidate.",
      "action": "Reject an old verdict, then signal as current owner, end the turn and replay completion.",
      "expected": "One durable destination entry and one handoff. No synthetic verdict or lost findings.",
      "check": "TestWorkflowCompletionPublicTools for MCP, TestWorkflowReviewMoveGuard for restart and ledger, and TestWorkflowReviewInputGenerationABASQLite for generation changes plus TestWorkflowReviewDiscoveryRetriesFailedRenewal for public retry after rollback and TestPostgresWorkflowReviewCandidateTwoConnectionsAndRestart for competing renewals",
      "surfaces": []
    },
    {
      "id": "parity",
      "ac": [
        "AC-TASKS-STEP-AUTHORITY-011.1"
      ],
      "owner": "01-advisory-review",
      "setup": "Compare ordinary handoff with pending, changes requested, blocked and approved offers, including open findings.",
      "action": "Complete through owner and normal turn-end routes with their respective signal settings.",
      "expected": "Same transition as the ordinary handoff in each case. Findings stay visible.",
      "check": "TestWorkflowReviewMoveGuard and TestWorkflowRevision at handler and orchestrator boundaries",
      "surfaces": []
    },
    {
      "id": "controls",
      "ac": [
        "AC-TASKS-STEP-AUTHORITY-011.2"
      ],
      "owner": "01-advisory-review",
      "setup": "Require a signal and provider approval. Include a peer, a replaced owner and a delivered correction.",
      "action": "Try peer and stale signals, unauthorized verdict, outstanding correction, clarification, pass alone and missing approval separately. Then satisfy every condition and signal.",
      "expected": "No premature move or altered evidence. Only the valid final attempt advances once.",
      "check": "TestWorkflowOwner, TestWorkflowCommit, TestWorkflowProvider, TestWorkflowCompletionReviewAcknowledgment, TestWorkflowJourney and clarification tests at admission and persistence boundaries",
      "surfaces": []
    }
  ]
}
```

## Verification

Run the named cases below from the repository root. Start with the retry regression. The highest risk is an accepted signal followed by a silent SQL refusal. Capture the tool result, transition history, destination session and candidate state after reload and duplicate delivery. For parity compare with the no-offer control. For controls retain refusal reasons and unchanged rows before the final success. Record red and green test output by scenario. No browser surface changes.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -v -run '^(TestWorkflowReviewDiscoveryRetriesFailedRenewal|TestWorkflowCompletionReviewFailsClosedOnReadErrors|TestWorkflowCompletionPublicTools|TestWorkflowJourney|TestWorkflowReviewMoveGuard|TestWorkflowRevision.*|TestWorkflowCompletionReviewAcknowledgment|TestWorkflowReviewCandidate.*|TestWorkflowReviewInputGenerationABASQLite|TestPostgresWorkflowReview.*|TestWorkflowCommit|TestPostgresWorkflowCommit|TestWorkflowOwner|TestWorkflowConditions|TestWorkflowProvider|TestPauseForClarificationInput_SilentlyCancelsTurnWithoutWorkflowTransition|TestWorkflowDedup)$' ./internal/backendapp ./internal/mcp/handlers ./internal/mcp/server ./internal/orchestrator ./internal/task/repository/sqlite ./internal/github)
git diff --check
```

Run PostgreSQL cases with KANDEV_TEST_POSTGRES_DSN pointing to an isolated local instance. Run the persistence checks from the repository root.

```bash
(cd apps/backend && go run ./cmd/sqlguard ./internal)
(cd apps/backend && go test -trimpath -race ./internal/persistence/storeconformance -count=1)
node --test scripts/validate-public-docs.test.mjs
node scripts/validate-public-docs.mjs
```

## Files likely touched

- `apps/backend/internal/mcp/handlers/workflow_revision_failclosed_test.go`
- `apps/backend/internal/backendapp/workflow_review_discovery_test.go`
- `apps/backend/internal/task/repository/sqlite/review_candidate_postgres_test.go`
- `apps/backend/internal/mcp/handlers/handlers.go`
- `apps/backend/internal/mcp/handlers/workflow_revision_handlers.go`
- `apps/backend/internal/mcp/handlers/workflow_revision_handler_test.go`
- `apps/backend/internal/mcp/handlers/workflow_revision_test.go`
- `apps/backend/internal/mcp/server/server.go`
- `apps/backend/internal/mcp/handlers/workflow_wait_sources.go`
- `apps/backend/internal/orchestrator/workflow_commit_test.go`
- `apps/backend/internal/task/repository/sqlite/workflow_review_generation_test.go`
- `apps/backend/internal/orchestrator/service.go`
- `apps/backend/internal/orchestrator/event_handlers_workflow.go`
- `apps/backend/internal/orchestrator/workflow_revision.go`
- `apps/backend/internal/orchestrator/workflow_store.go`
- `apps/backend/internal/orchestrator/workflow_review_guard_test.go`
- `apps/backend/internal/orchestrator/workflow_revision_test.go`
- `apps/backend/internal/orchestrator/workflow_journey_test.go`
- `apps/backend/internal/task/models/workflow_review.go`
- `apps/backend/internal/task/repository/sqlite/task.go`
- `apps/backend/internal/task/repository/sqlite/review_candidate.go`
- `apps/backend/internal/task/repository/sqlite/review_input_digest.go`
- `apps/backend/internal/task/repository/sqlite/review_candidate_test.go`
- `apps/backend/internal/backendapp/workflow_completion_public_surface_test.go`
- `docs/public/workflow-tips.md`
- `docs/public/automation-and-mcp.md`

## Dependencies

None.

## Risks

Renewal can race the owner signal. Check that concurrent review writes preserve history and that genuinely new instructions still retire stale intent.

## Parallelism

sequential

## Inputs

Use the advisory review section of the linked design and the existing public journey and review guard fixtures.

## Results

PR fixup reproduced an interrupted renewal leaving the request stale and an obsolete handler expectation for findings lookup failure. Transactional renewal and the corrected assertion passed the extended Verification command. Separating reviewer selection from renewal resolved the complexity finding. Checked the affected packages with `bash scripts/lint-go-changed` on all five changed Go files.

The handler regression first returned review_disposition_required instead of checking the delivered correction. Removing the disposition veto restored that check. The initial transition fixture omitted a verified turn. Supplying the stamped owner turn exercised the intended path. The first ledger count included task creation. Comparing the ledger before and after the retry isolates the one new movement. Ran the Verification commands above, including the isolated PostgreSQL cases.

```json
[
  {
    "id": "retry",
    "attempt": 1,
    "revision": "e26a97c8b120a4639dcf083cc0116c36fa4cb116 + working tree",
    "digest": "edf0ed22717f1a1ab7839233729f49849af2c62605ae78613bf626fb791ee620",
    "observed": "After restart a changed PR head rejected the old pass. The assigned owner signaled successfully and replay left one destination transition. The public MCP call stored a signal without fabricating a verdict.",
    "evidence": [
      "/root/.cache/kdev-control/runs/advisory-review.DgJPvUQg/go.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/advisory-review.DgJPvUQg/go.log": "c83b8fdbe965bebcd6dcf49a5cd4dc6ee58ed8011f26c5ae8d13964eebf0adf1"
    },
    "verdict": "pass"
  },
  {
    "id": "parity",
    "attempt": 1,
    "revision": "e26a97c8b120a4639dcf083cc0116c36fa4cb116 + working tree",
    "digest": "edf0ed22717f1a1ab7839233729f49849af2c62605ae78613bf626fb791ee620",
    "observed": "Ordinary, requested, correction, blocked, changes requested and approved cases reached Delivery. An open finding survived. SQLite and PostgreSQL rejected stale verdicts without vetoing movement.",
    "evidence": [
      "/root/.cache/kdev-control/runs/advisory-review.DgJPvUQg/go.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/advisory-review.DgJPvUQg/go.log": "c83b8fdbe965bebcd6dcf49a5cd4dc6ee58ed8011f26c5ae8d13964eebf0adf1"
    },
    "verdict": "pass"
  },
  {
    "id": "controls",
    "attempt": 1,
    "revision": "e26a97c8b120a4639dcf083cc0116c36fa4cb116 + working tree",
    "digest": "edf0ed22717f1a1ab7839233729f49849af2c62605ae78613bf626fb791ee620",
    "observed": "Wrong or replaced owners, pending clarification and unacknowledged corrections remained protected. An agent approval could not substitute for provider proof. Fresh proof committed once.",
    "evidence": [
      "/root/.cache/kdev-control/runs/advisory-review.DgJPvUQg/go.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/advisory-review.DgJPvUQg/go.log": "c83b8fdbe965bebcd6dcf49a5cd4dc6ee58ed8011f26c5ae8d13964eebf0adf1"
    },
    "verdict": "pass"
  },
  {
    "id": "retry",
    "attempt": 2,
    "resolution": "Reran the focused suite after transactional renewal, reviewer discovery coverage and the findings lookup test correction.",
    "revision": "0d7c383fe035a9ddee28e1a31bfe0fea6ea6e2eb + working tree",
    "digest": "4e3f6808bc279f8c6c24a76c223d4596848d0b6261ac0c9e54c8d3b0724ea756",
    "observed": "After restart a changed PR head rejected the old pass. The assigned owner signaled successfully and replay left one destination transition. The public MCP call stored a signal without fabricating a verdict. Public discovery recovered after a failed insert and kept open findings. Two PostgreSQL connections produced one successor.",
    "evidence": [
      "/root/.cache/kdev-control/runs/advisory-review.DgJPvUQg/fixup/advisory-fix1.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/advisory-review.DgJPvUQg/fixup/advisory-fix1.log": "10890daf1cc9cf690132453708d41d5a439f84f70677eb114f2bcb96f3d713ca"
    },
    "verdict": "pass"
  },
  {
    "id": "parity",
    "attempt": 2,
    "resolution": "Reran the focused suite after transactional renewal, reviewer discovery coverage and the findings lookup test correction.",
    "revision": "0d7c383fe035a9ddee28e1a31bfe0fea6ea6e2eb + working tree",
    "digest": "4e3f6808bc279f8c6c24a76c223d4596848d0b6261ac0c9e54c8d3b0724ea756",
    "observed": "Ordinary, requested, correction, blocked, changes requested and approved cases reached Delivery. An open finding survived. SQLite and PostgreSQL rejected stale verdicts without vetoing movement.",
    "evidence": [
      "/root/.cache/kdev-control/runs/advisory-review.DgJPvUQg/fixup/advisory-fix1.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/advisory-review.DgJPvUQg/fixup/advisory-fix1.log": "10890daf1cc9cf690132453708d41d5a439f84f70677eb114f2bcb96f3d713ca"
    },
    "verdict": "pass"
  },
  {
    "id": "controls",
    "attempt": 2,
    "resolution": "Reran the focused suite after transactional renewal, reviewer discovery coverage and the findings lookup test correction.",
    "revision": "0d7c383fe035a9ddee28e1a31bfe0fea6ea6e2eb + working tree",
    "digest": "4e3f6808bc279f8c6c24a76c223d4596848d0b6261ac0c9e54c8d3b0724ea756",
    "observed": "Wrong or replaced owners, pending clarification and unacknowledged corrections remained protected. An agent approval could not substitute for provider proof. Fresh proof committed once. A findings lookup outage allowed completion while a candidate lookup error preserved the correction barrier.",
    "evidence": [
      "/root/.cache/kdev-control/runs/advisory-review.DgJPvUQg/fixup/advisory-fix1.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/advisory-review.DgJPvUQg/fixup/advisory-fix1.log": "10890daf1cc9cf690132453708d41d5a439f84f70677eb114f2bcb96f3d713ca"
    },
    "verdict": "pass"
  }
]
```
