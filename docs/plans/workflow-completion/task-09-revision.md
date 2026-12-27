---
id: "09-revision"
specification_version: 1
title: "Renew review on changed inputs"
status: done
wave: 3
depends_on:
  - 04-commit
finishes_after:
  - 06-wait
plan: "plan.md"
requirements:
  - REQ-TASKS-STEP-AUTHORITY-009
acceptance_criteria:
  - AC-TASKS-STEP-AUTHORITY-009.1
system_design:
  - ../../specs/tasks/system-design/workflow-completion.md
  - ../../specs/tasks/system-design/workflow-completion-continuity.md
---

# Task 09 — Renew review on changed inputs

## Summary

Carry structured reviewer identity, versioned findings and scenario input references through existing evidence handoffs. Bind renewal to the reviewer and current candidate. Make proof updates conditional on expected generation.

## In scope

Extend message_task_kandev and its operation digest. Persist candidate and finding records in both schema paths. Carry references through step_handoff_carry.go and event_handlers_workflow.go. Test pending receipt refusal, skipped-review neutrality, plain legacy prompts, forged metadata and stale dispositions.

Implement the [design](../../specs/tasks/system-design/workflow-completion.md) for REQ-TASKS-STEP-AUTHORITY-009. Exercise SQLite and isolated PostgreSQL with two connections, migration replay and restart. Require KANDEV_TEST_POSTGRES_DSN and report skips as gaps.

## Out of scope

Universal PASS gates and reviewer replacement by the implementer.

## Acceptance

- Carry findings, invalidate affected proof and return to the original reviewer. Keep unrelated proof and distinguish human, agent and CI decisions.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/backendapp/workflow_completion_public_surface_test.go",
    "apps/backend/internal/github/workflow_wait.go",
    "apps/backend/internal/github/workflow_wait_test.go",
    "apps/backend/internal/mcp/handlers/handlers.go",
    "apps/backend/internal/mcp/handlers/message_task_operation.go",
    "apps/backend/internal/mcp/handlers/step_completion_entry.go",
    "apps/backend/internal/mcp/handlers/workflow_revision_failclosed_test.go",
    "apps/backend/internal/mcp/handlers/workflow_revision_handler_test.go",
    "apps/backend/internal/mcp/handlers/workflow_revision_handlers.go",
    "apps/backend/internal/mcp/handlers/workflow_revision_test.go",
    "apps/backend/internal/mcp/handlers/workflow_wait.go",
    "apps/backend/internal/mcp/handlers/workflow_wait_sources.go",
    "apps/backend/internal/mcp/handlers/workflow_wait_test.go",
    "apps/backend/internal/mcp/server/handlers.go",
    "apps/backend/internal/mcp/server/message_operation.go",
    "apps/backend/internal/mcp/server/server.go",
    "apps/backend/internal/mcp/server/tool_argument_validation.go",
    "apps/backend/internal/mcp/server/workflow_revision_test.go",
    "apps/backend/internal/mcp/server/workflow_wait.go",
    "apps/backend/internal/mcp/server/workflow_wait_test.go",
    "apps/backend/internal/orchestrator/completion_verification.go",
    "apps/backend/internal/orchestrator/event_handlers_workflow.go",
    "apps/backend/internal/orchestrator/event_handlers_workflow_completion.go",
    "apps/backend/internal/orchestrator/step_completion_entry.go",
    "apps/backend/internal/orchestrator/step_completion_receipt.go",
    "apps/backend/internal/orchestrator/step_handoff_carry.go",
    "apps/backend/internal/orchestrator/task_operations.go",
    "apps/backend/internal/orchestrator/workflow_review_guard_test.go",
    "apps/backend/internal/orchestrator/workflow_review_notice.go",
    "apps/backend/internal/orchestrator/workflow_revision.go",
    "apps/backend/internal/orchestrator/workflow_revision_test.go",
    "apps/backend/internal/orchestrator/workflow_wait.go",
    "apps/backend/internal/orchestrator/workflow_wait_budget_test.go",
    "apps/backend/internal/orchestrator/workflow_wait_review_test.go",
    "apps/backend/internal/orchestrator/workflow_wait_test.go",
    "apps/backend/internal/persistence/requiredstores/catalog.go",
    "apps/backend/internal/persistence/storeconformance/testdata/upgrades/v0.93.0/manifest.json",
    "apps/backend/internal/task/handlers/workflow_completion.go",
    "apps/backend/internal/task/models/message_send_operation.go",
    "apps/backend/internal/task/models/models.go",
    "apps/backend/internal/task/models/step_completion_entry.go",
    "apps/backend/internal/task/models/step_completion_outcomes.go",
    "apps/backend/internal/task/models/workflow_completion.go",
    "apps/backend/internal/task/models/workflow_review.go",
    "apps/backend/internal/task/models/workflow_wait.go",
    "apps/backend/internal/task/repository/sqlite/base.go",
    "apps/backend/internal/task/repository/sqlite/base_migrations.go",
    "apps/backend/internal/task/repository/sqlite/base_schema.go",
    "apps/backend/internal/task/repository/sqlite/git_snapshot_environment_migration.go",
    "apps/backend/internal/task/repository/sqlite/git_snapshots.go",
    "apps/backend/internal/task/repository/sqlite/review_candidate.go",
    "apps/backend/internal/task/repository/sqlite/review_candidate_postgres_test.go",
    "apps/backend/internal/task/repository/sqlite/review_candidate_test.go",
    "apps/backend/internal/task/repository/sqlite/review_input_digest.go",
    "apps/backend/internal/task/repository/sqlite/step_completion_entry.go",
    "apps/backend/internal/task/repository/sqlite/task_message_send_operation.go",
    "apps/backend/internal/task/repository/sqlite/workflow_allocation_test.go",
    "apps/backend/internal/task/repository/sqlite/workflow_completion.go",
    "apps/backend/internal/task/repository/sqlite/workflow_completion_recovery.go",
    "apps/backend/internal/task/repository/sqlite/workflow_review_generation.go",
    "apps/backend/internal/task/repository/sqlite/workflow_review_generation_test.go",
    "apps/backend/internal/task/repository/sqlite/workflow_wait.go",
    "apps/backend/internal/task/repository/sqlite/workflow_wait_dispatch.go",
    "apps/backend/internal/task/repository/sqlite/workflow_wait_evaluation.go",
    "apps/backend/internal/task/repository/sqlite/workflow_wait_postgres_test.go",
    "apps/backend/internal/task/repository/sqlite/workflow_wait_sources.go",
    "apps/backend/internal/task/repository/sqlite/workflow_wait_test.go",
    "apps/backend/internal/task/service/workflow_completion.go",
    "apps/backend/internal/task/statussummary/workflow_completion.go",
    "apps/backend/internal/workflow/models/models.go"
  ],
  "scenarios": [
    {
      "id": "revision-1",
      "ac": [
        "AC-TASKS-STEP-AUTHORITY-009.1"
      ],
      "owner": "09-revision",
      "setup": "Independent review on A with unresolved findings and CI pending",
      "action": "Replace head, force push, drift base, edit dirty input or append only delivery evidence while approval arrives",
      "expected": "Carry findings, invalidate affected proof and return to the original reviewer. Keep unrelated proof and distinguish human, agent and CI decisions",
      "check": "Go race test TestWorkflowRevision/revision-1. Inspect independent readback and side-effect counts with the Verification command. Offer review via public step completion, bind the actual independent destination and obtain candidate_ref from discovery. Deliver revised proof, expire a stale handle and renew after A to B to A. Assert a verdict cannot move the task.",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    }
  ]
}
```

## Verification

Use TestWorkflowRevision with the scenario IDs as subtests in each listed package for its boundary. Verify every package reports the named test and applicable subcases. Zero matches or skips are evidence gaps.

Start with the failing case in `apps/backend/internal/orchestrator/workflow_revision_test.go`. Delivery-only receipt changes could restart review or a late verdict could close a new finding. Interleave both with a head rewrite and revoke the reviewer session. Retain the failing and passing output, observed effects and exact input hashes under the [evidence rules](plan.md#evidence-and-resume). This order verifies a nonvisual service boundary.

```bash
set -e
test -n "$KANDEV_TEST_POSTGRES_DSN"
(cd apps/backend && go test -trimpath -tags fts5 -p 1 -race -count=1 -v ./internal/orchestrator ./internal/mcp/server ./internal/task/repository/sqlite -run '^(TestWorkflowRevision|TestWorkflowReviewInputGenerationABASQLite|TestPostgresWorkflowReviewInputGenerationABA)$')
(cd apps/backend && go test -trimpath -tags fts5 -p 1 -race -count=1 -v ./internal/orchestrator ./internal/mcp/handlers -run '^(TestWorkflowReviewMoveGuard|TestWorkflowCompletionReviewFailsClosedOnReadErrors)$')
(cd apps/backend && go test -trimpath -tags fts5 -p 1 -race -count=1 -v ./internal/backendapp -run '^TestWorkflowCompletionPublicTools$/^public-message-tool-records-review-reply-and-verdict$')
```

## Files likely touched

- `apps/backend/internal/orchestrator/step_completion_receipt.go`
- `apps/backend/internal/orchestrator/completion_verification.go`
- `apps/backend/internal/task/models/step_completion_outcomes.go`
- `apps/backend/internal/task/repository/sqlite/review_candidate.go`
- `apps/backend/internal/orchestrator/task_operations.go`
- `apps/backend/internal/mcp/handlers/handlers.go`
- `apps/backend/internal/orchestrator/workflow_revision_test.go`

- `apps/backend/internal/mcp/server/server.go`
- `apps/backend/internal/mcp/server/handlers.go`
- `apps/backend/internal/mcp/server/message_operation.go`
- `apps/backend/internal/mcp/handlers/message_task_operation.go`
- `apps/backend/internal/orchestrator/step_handoff_carry.go`
- `apps/backend/internal/orchestrator/event_handlers_workflow.go`
- `apps/backend/internal/task/repository/sqlite/base_schema.go`
- `apps/backend/internal/task/repository/sqlite/base_migrations.go`
- `apps/backend/internal/mcp/server/workflow_revision_test.go`

Additional source, fixture and verification inputs

- `apps/backend/internal/mcp/server/workflow_wait.go`
- `apps/backend/internal/mcp/server/tool_argument_validation.go`
- `apps/backend/internal/mcp/handlers/step_completion_entry.go`
- `apps/backend/internal/task/repository/sqlite/step_completion_entry.go`

## Dependencies

Start after 04-commit. Finish after 06-wait provides public discovery.

## Risks

Delivery-only receipt changes could restart review or a late verdict could close a new finding. Interleave both with a head rewrite and revoke the reviewer session.

## Parallelism

sequential

## Inputs

[Requirements](../../specs/tasks/requirements/workflow-completion.md), linked design, [plan](plan.md) and the scenario input list. Reconcile actual touched paths before verification.

## Results
Pending.

```json
[
  {
    "id": "revision-1",
    "attempt": 1,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + dirty worktree; digest binds declared order inputs",
    "digest": "e853fdf2080f2cffaa91d87203f4451469b1056315b197782a74c14a831ffd57",
    "command": "PostgreSQL-enabled orchestrator and MCP server TestWorkflowRevision race selector; MCP handler revision tests",
    "observed": "TestWorkflowRevision/revision-1 passed under race in orchestrator and MCP server, including public offer, independent reviewer binding, carry reference, neutral skipped/plain review, actor/version/stale validation, renewal A-to-B-to-A and isolated PostgreSQL two-connection restart. MCP handler revision tests also passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/order09-revision-final.log",
      "/root/.cache/kdev-control/runs/workflow-completion/order09-handlers-final.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/order09-revision-final.log": "d7b516f920ecb5111750a47f9027afe38d58e0fb9510f229cfdf8f19f29e988c",
      "/root/.cache/kdev-control/runs/workflow-completion/order09-handlers-final.log": "6276342ee6d4cc040f4a345ccd04dea31510ced28332b196d7de7b0a7a4c73c2"
    },
    "verdict": "pass"
  },
  {
    "id": "revision-1",
    "attempt": 2,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + dirty worktree; lint-only refactor inputs",
    "digest": "529db09692e3cb1da34eab215c5141e4d31addcbfb1d2e659f5ab1c517d1ab33",
    "command": "PostgreSQL-enabled orchestrator and MCP server TestWorkflowRevision race selector; MCP handler revision and acknowledgment tests",
    "observed": "After the lint-only refactor of shared workflow code, the PostgreSQL-enabled orchestrator and MCP server TestWorkflowRevision race selector and the MCP handler revision/acknowledgment tests passed against the current declared inputs.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/lintfix-order09-revision.log",
      "/root/.cache/kdev-control/runs/workflow-completion/lintfix-order09-handlers.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/lintfix-order09-revision.log": "98d433bf03835a050c5db6bdef3d71eef3e860474a929ed62762fe7af5c7fb23",
      "/root/.cache/kdev-control/runs/workflow-completion/lintfix-order09-handlers.log": "c9767e6ea378011cfa39077f1360ddd577b9e4062a03fb8b7ead38905efeda36"
    },
    "verdict": "pass",
    "resolution": "Refreshed proof after lint-only refactors to shared workflow code and declaration of split source inputs; reran the exact affected selector against the current digest."
  },
  {
    "id": "revision-1",
    "attempt": 3,
    "revision": "302488ec8452fd69552f4a8371ce4420ef1eb28e + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "294a2297a7cb4fcb4c81ee3f7d3ebdb4f40537bfae08307b75c990f96c07450a",
    "command": "PostgreSQL-enabled TestWorkflowRevision race selector plus review move guard and fail-closed handler selector from Verification",
    "observed": "The PostgreSQL-enabled orchestrator/MCP server TestWorkflowRevision race selector passed; review move guard and fail-closed handler read-error tests also passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/order09-revision.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/go-lint-changed.log"
    ],
    "verdict": "pass",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/go-lint-changed.log": "adfe48507b04540ba98b3dad852ff8833f36d41ca5b5c4013142e4f5c0633352",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/order09-revision.log": "249b6d8537f98731e1d5572cc05787ca25a45ea30c0b198f8e86fc425e3b0ff6"
    },
    "resolution": "Corrected the PR #6088 review findings and refreshed affected proof and declarations against the current digest."
  },
  {
    "id": "revision-1",
    "attempt": 4,
    "revision": "95da7284f085939c0bef952fe1e8cdd8b8ecfe26 + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "964ab0c76c45a27e238bc87569986c03b911629451148f781065b7610fd2ff66",
    "command": "PostgreSQL-enabled TestWorkflowRevision, review input generation A-B-A SQLite/PostgreSQL, review move guard/fail-closed handler, public review reply/verdict tools and changed-package lint from Verification",
    "observed": "TestWorkflowRevision and review move guard selectors passed under race; A-B-A input generation tests passed on SQLite and PostgreSQL including evidence-only updates preserved; public review reply/verdict and Go lint passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order09-revision.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Corrected the PR #6088 review findings and refreshed the affected selector, captures and declarations against the current digest.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/go-lint-changed.log": "adfe48507b04540ba98b3dad852ff8833f36d41ca5b5c4013142e4f5c0633352",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order09-revision.log": "ace7f8f862723b46ab0b4e8deb9d2b92c90993e0a2ff7ad5a348490ccf2bc7b0"
    }
  },
  {
    "id": "revision-1",
    "attempt": 5,
    "revision": "95da7284f085939c0bef952fe1e8cdd8b8ecfe26 + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "3db95887be622dfea7a67b5a4cf08f266270c6a851a017e77729e4e2d77dd339",
    "command": "PostgreSQL-enabled TestWorkflowRevision, review input generation A-B-A SQLite/PostgreSQL, review move guard/fail-closed handler, public review reply/verdict tools and changed-package lint from Verification",
    "observed": "After extracting the review generation guard helper, TestWorkflowRevision, review generation ABA SQLite/PostgreSQL, move guard/fail-closed and public review reply/verdict selectors passed again; Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order09-revision.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Refactored the flagged complex helper functions without behavior changes and reran the affected verification selectors and lint against the current digest.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/go-lint-changed.log": "adfe48507b04540ba98b3dad852ff8833f36d41ca5b5c4013142e4f5c0633352",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order09-revision.log": "dbfe9fe996b4a43bd898a34bca87e9f30b61bb19b479e22fa18e4e74d8f349f4"
    }
  },
  {
    "id": "revision-1",
    "attempt": 6,
    "revision": "6719951ac2e4a916f2eb515fc600fad593cc9bb7 + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "7677d31163f07116c167224c52dc8c495a58d25416c1e452831e79ee09835089",
    "command": "PostgreSQL-enabled review revision/ABA race selectors, move guard and public message tool selector from Verification",
    "observed": "TestWorkflowRevision, SQLite/PostgreSQL review generation ABA, move guard/fail-closed and public message tool selectors passed under race with the current shared wait inputs; Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r3/order09-revision.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r3/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Corrected the three PR #6088 regressions and refreshed the affected selector, capture and declaration evidence for the current digest.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r3/go-lint-changed.log": "adfe48507b04540ba98b3dad852ff8833f36d41ca5b5c4013142e4f5c0633352",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r3/order09-revision.log": "7e43862d97294dc1924cdc7d82a78cce9824a8c2110a0cadb749614233fa7641"
    }
  },
  {
    "id": "revision-1",
    "attempt": 7,
    "revision": "408e0fd97fe9cfd63e7d18af7832c6b5d40c3468 + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "8547e3f4e27ea5fb5a48853cd8f7e01a9639b57a99dbd0d986621bc83de4a78b",
    "command": "PostgreSQL-enabled review revision/ABA race selectors, move guard and public message tool selector from Verification",
    "observed": "TestWorkflowRevision, SQLite/PostgreSQL review generation ABA, move guard/fail-closed and public message tool selectors passed under race with the current shared wait schema/model inputs; Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r4/order09-revision.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r4/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Corrected the PR #6088 first-PUT navigation guard and startup/lease terminal recovery follow-ups and refreshed affected evidence.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r4/go-lint-changed.log": "adfe48507b04540ba98b3dad852ff8833f36d41ca5b5c4013142e4f5c0633352",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r4/order09-revision.log": "a3b3a5e7b68d07407db119acb150f93dd8accfb86c1d844ce3ed45c7d1f5eda6"
    }
  },
  {
    "id": "revision-1",
    "attempt": 8,
    "revision": "4faa8a3f431d80a0b2662a812baa31a8ceb172a7 + PR #6088 round-5 review correction worktree; digest binds declared order inputs",
    "digest": "7a2439ff13d0ef700b4c668c4a3404684d2914df97ec3ad1637c77837697549b",
    "command": "PostgreSQL-enabled review revision/ABA race selectors, move guard and public message tool selector from Verification",
    "observed": "TestWorkflowRevision, SQLite/PostgreSQL review generation ABA, move guard/fail-closed and public message tool selectors passed under race with the current shared wait schema/model inputs; Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r5/order09-revision.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r5/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Corrected the PR #6088 terminal-slot and repeated-restart capacity review findings and refreshed affected backend evidence while reusing unchanged UI proof.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r5/go-lint-changed.log": "adfe48507b04540ba98b3dad852ff8833f36d41ca5b5c4013142e4f5c0633352",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r5/order09-revision.log": "f8e923e8f9c559fd010168deccbcd0e734ae7e866932a8c34ce2fcad7fd7fc32"
    }
  },
  {
    "id": "revision-1",
    "attempt": 9,
    "revision": "4a2cda1bc44c + PR #6088 round-6 review correction worktree; digest binds declared order inputs",
    "digest": "e87e654ade0f3f23379440aced5dfacb03c718c51da17e3314f86a908ebce7b7",
    "command": "PostgreSQL-enabled review revision/ABA race selectors, move guard and public message tool selector from Verification",
    "observed": "TestWorkflowRevision, SQLite/PostgreSQL review generation ABA, move guard/fail-closed and public message tool selectors passed under race with the current shared wait schema/model, criterion cursor publisher and handler inputs; Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r6/order09-revision.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r6/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Coalesced stale and duplicate verification/process observations before terminal budget spend, retained authoritative revalidation and bounded capacity, settled pending retries consistently, and refreshed affected evidence.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r6/go-lint-changed.log": "adfe48507b04540ba98b3dad852ff8833f36d41ca5b5c4013142e4f5c0633352",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r6/order09-revision.log": "3c80cda750729a930494ce93001fe706d36ef8c09ab6c45417077b49f52475bd"
    }
  },
  {
    "id": "revision-1",
    "attempt": 10,
    "revision": "65ef15d2a564 + PR #6088 round-7 review correction worktree; digest binds declared order inputs",
    "digest": "35ced58a96b5b22165df6b6872a380fcf07ff45757938a04abfafc3b4a0e112a",
    "command": "PostgreSQL-enabled review revision/ABA race selectors, move guard and public message tool selector from Verification",
    "observed": "TestWorkflowRevision, SQLite/PostgreSQL review generation ABA, move guard/fail-closed and public message tool selectors passed under race with the current shared wait schema/manifest hint columns, criterion cursor publisher and handler inputs; Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r7/order09-revision.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r7/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Bounded and durably coalesced hint prechecks before I/O, including transient errors and restart replay, preserved pending authoritative refresh and actual terminal delivery, and refreshed affected evidence.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r7/go-lint-changed.log": "adfe48507b04540ba98b3dad852ff8833f36d41ca5b5c4013142e4f5c0633352",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r7/order09-revision.log": "e88e95e7a775ca4f98d4798ac450685d6fc07eab67a6fa9be3699bd054784067"
    }
  },
  {
    "id": "revision-1",
    "attempt": 11,
    "revision": "622f625a8d7f + PR #6088 merge and review fixup worktree; digest binds declared order inputs",
    "digest": "392525bb33122df7cd309da75585c3d626e680301f20412f7d61ac9818521b3f",
    "command": "PostgreSQL-enabled review revision/ABA race selectors, move guard and public message tool selector from Verification",
    "observed": "TestWorkflowRevision, SQLite/PostgreSQL review generation ABA, move guard/fail-closed and public message tool selectors passed under race. Renewal now publishes queue status and checks queue admission readiness, so an idle reviewer receives the revised-candidate prompt and the queue drains instead of staying blocked. Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order09-revision.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Resolved the base merge conflict, preserved pending terminal-refresh and stable hint fixes, and corrected the seven PR #6088 review findings with refreshed evidence.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/go-lint-changed.log": "adfe48507b04540ba98b3dad852ff8833f36d41ca5b5c4013142e4f5c0633352",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order09-revision.log": "9fc8f738926a3921e8b125df2f63d5f92057656278683f052931f844e00cc664"
    }
  },
  {
    "id": "revision-1",
    "attempt": 12,
    "revision": "005a473f0636 + PR #6088 review fixup after merging origin/main 3c582b48; digest binds declared order inputs",
    "digest": "17be7270f53b32223f2184e32b603b4ee3bb373b229a615f2db28e1c6cac16dd",
    "command": "PostgreSQL-enabled review revision/ABA race selectors, move guard and public message tool selector from Verification",
    "observed": "TestWorkflowRevision, SQLite/PostgreSQL review generation ABA, move guard/fail-closed and public message tool selectors passed after merging current origin/main, including idle reviewer renewal dispatch; Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order09-revision.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Refreshed affected order evidence after merging current origin/main while retaining the PR #6088 review fixes.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/go-lint-changed.log": "adfe48507b04540ba98b3dad852ff8833f36d41ca5b5c4013142e4f5c0633352",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order09-revision.log": "621b3f9c142ed9a7574810c3ba33f13a461c83ec7b3fdd99182f9dca76a23402"
    }
  },
  {
    "id": "revision-1",
    "attempt": 13,
    "revision": "85f33efb7d65 + PR #6088 interleaved duplicate-tick fix worktree; digest binds declared order inputs",
    "digest": "5fe928022dab152d58776c001ae9eee78b49f2a530ba9747c4b452b2b5123ef0",
    "command": "PostgreSQL-enabled review revision/ABA race selectors, move guard and public message tool selector from Verification",
    "observed": "TestWorkflowRevision, SQLite/PostgreSQL review generation ABA, move guard/fail-closed and public message tool selectors passed under race with the current wait claim/recovery inputs; Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order09-revision.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/go-lint-interleave.log"
    ],
    "verdict": "pass",
    "resolution": "Differentiated duplicate unchanged hints from failed/in-flight observations so duplicate ticks preserve reserved terminal capacity while fresh terminal results still dispatch.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/go-lint-interleave.log": "d400795f616c43023d2dbd1f0e4ca3c972ed1ca6b49f28dbf54d4dcb042644af",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order09-revision.log": "936b66422e78e73295234a1eafe846abd85b30b7c2f08db203447d74b649919f"
    }
  },
  {
    "id": "revision-1",
    "attempt": 14,
    "revision": "6aa008cf68f6 + dirty worktree; R9 focused verification",
    "digest": "00ac2204d8ffcf4e42baefcecc0ad92a786f8e4807aebcbe808d5f1e7c2bf225",
    "command": "PostgreSQL-enabled review revision/ABA, move guard and public message tool race selectors from Verification",
    "observed": "Revision, SQLite/PostgreSQL ABA, move fail-closed and public message tool selectors passed under race; changed-Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/remaining-backend-scenarios-race.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Refreshed revision evidence against the current owner and wait inputs.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/remaining-backend-scenarios-race.log": "f9023d3170dec58877db98578007d8a1db0ce9b52fe163be31bc2b1ae04c12a8",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/go-lint-changed.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    }
  },
  {
    "id": "revision-1",
    "attempt": 15,
    "revision": "135bcdae76e7ada616600f7cc9a94ff63d3a1b41",
    "digest": "6a4e53719c2a8b99c50193376e3e36fd28946b39c9dd9515b828d088ba282d23",
    "command": "Verification Go race selectors, local PostgreSQL and changed-Go lint. Reused unaffected packages from the rebased parent.",
    "observed": "SQLite and PostgreSQL A-B-A generations, reviewer renewal, stale move rejection and public reviewer messages passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race-remaining.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-race.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-lint.log"
    ],
    "verdict": "pass",
    "resolution": "Rechecked against main 4efb6ccd6a16.",
    "sha256": {
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race.log": "98fb9a0cc4b137b805d761a9c05ba47cb65800025ced8797b7b469d936c91eff",
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race-remaining.log": "b667a4940cacb414088624b19394757fe22d29878ef8bd910d23d602d9feff26",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-race.log": "b860546bc2e880ec396ed74eb562aaa9210f613e080a020d16e7bf7f4c86947a",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    }
  },
  {
    "id": "revision-1",
    "attempt": 16,
    "revision": "ea6256e615e7427c4342c82f1efcd7750bb783bb plus text-only plan evidence",
    "digest": "0be18fc2b769cf37a0a5b28a085ed07953854b822a783bc049511c81b79ab341",
    "command": "Verification Go race selectors, local PostgreSQL and changed-Go lint. Reused unaffected packages from the rebased parent. Current scoped Go verification on the rebased tree.",
    "observed": "SQLite and PostgreSQL A-B-A generations, reviewer renewal, stale move rejection and public reviewer messages passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race-remaining.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-race.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-lint.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/backend-race.log"
    ],
    "verdict": "pass",
    "resolution": "Rebased onto main 1b4e00dfac3a. Reused matching proof for unchanged contracts, and checked the affected paths on the rebased tree.",
    "sha256": {
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race.log": "98fb9a0cc4b137b805d761a9c05ba47cb65800025ced8797b7b469d936c91eff",
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race-remaining.log": "b667a4940cacb414088624b19394757fe22d29878ef8bd910d23d602d9feff26",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-race.log": "b860546bc2e880ec396ed74eb562aaa9210f613e080a020d16e7bf7f4c86947a",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/backend-race.log": "86246e44691cfcfe4f9b7387b29da941e470d37dc466535ad955799691fd5aa5"
    }
  },
  {
    "id": "revision-1",
    "attempt": 17,
    "revision": "e91053be7f51 + starter and editor changes",
    "digest": "d481df3cee0dd700be70d8915210486fc388d9a039a182bf0d3d326f56511bc5",
    "command": "Reused e91053be7f51 evidence for unchanged behavior.",
    "observed": "SQLite and PostgreSQL A-B-A generations, reviewer renewal, stale move rejection and public reviewer messages passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race-remaining.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-race.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-lint.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/backend-race.log"
    ],
    "verdict": "pass",
    "resolution": "Retained prior proof for unchanged contracts. Scope of this follow-up is the editor and four built-in templates.",
    "sha256": {
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race.log": "98fb9a0cc4b137b805d761a9c05ba47cb65800025ced8797b7b469d936c91eff",
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race-remaining.log": "b667a4940cacb414088624b19394757fe22d29878ef8bd910d23d602d9feff26",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-race.log": "b860546bc2e880ec396ed74eb562aaa9210f613e080a020d16e7bf7f4c86947a",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/backend-race.log": "86246e44691cfcfe4f9b7387b29da941e470d37dc466535ad955799691fd5aa5"
    }
  },
  {
    "id": "revision-1",
    "attempt": 18,
    "revision": "3b04b4b9843a716261c0c3e08e03c5efb4eeb5cc plus text-only plan evidence",
    "digest": "a9a7f4ad1f20972e3e24fbdbbbcf0a12fd005d1a027f473bbbd9ccf7af00ca89",
    "command": "Focused workflow engine and provider checks on the rebased tree. See the attached logs.",
    "observed": "SQLite and PostgreSQL A-B-A generations, reviewer renewal, stale move rejection and public reviewer messages passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race-remaining.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-race.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-lint.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/backend-race.log",
      "/root/.cache/kdev-control/runs/pr6088-final-rebase/engine.log"
    ],
    "verdict": "pass",
    "resolution": "Rebased onto main cabaad17fe37. Reused the prior evidence for unchanged behavior and ran affected backend checks.",
    "sha256": {
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race.log": "98fb9a0cc4b137b805d761a9c05ba47cb65800025ced8797b7b469d936c91eff",
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race-remaining.log": "b667a4940cacb414088624b19394757fe22d29878ef8bd910d23d602d9feff26",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-race.log": "b860546bc2e880ec396ed74eb562aaa9210f613e080a020d16e7bf7f4c86947a",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/backend-race.log": "86246e44691cfcfe4f9b7387b29da941e470d37dc466535ad955799691fd5aa5",
      "/root/.cache/kdev-control/runs/pr6088-final-rebase/engine.log": "dfeb9cb5c3e24fd56f6a96832b7bcdc102e555fc25ab8cfd1875e74e0b322038"
    }
  }
]
```
