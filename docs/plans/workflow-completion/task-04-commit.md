---
id: "04-commit"
specification_version: 1
title: "Guard automatic movement with fresh proof"
status: done
wave: 2
depends_on:
  - 01-owner
  - 02-conditions
  - 03-provider
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-STEP-AUTHORITY-004
acceptance_criteria:
  - AC-TASKS-STEP-AUTHORITY-004.1
  - AC-TASKS-STEP-AUTHORITY-004.2
system_design:
  - ../../specs/tasks/system-design/workflow-completion.md
  - ../../specs/tasks/system-design/workflow-completion-continuity.md
---

# Task 04 — Guard automatic movement with fresh proof

## Summary

Persist pending evaluation and candidate snapshot, route every eligible automatic exit through fresh proof and lock-checked admission. Project blocked status and support explicit link selection and retry. Activate the policy API only after readers upgrade.

## In scope

Exercise legacy reply delivery, explicit ID acknowledgment, lost replies and ambiguous multiple corrections before typed verdict support. Implement GET workflow-completion and POST retry and selection under the task routes. Verify authorization, operation replay, stale versions, rate limits, cross-workspace refusal, projection byte caps, semantic equality and boot/WS convergence. Include the agent event caller and capacity promotion.

Implement the [design](../../specs/tasks/system-design/workflow-completion.md) for REQ-TASKS-STEP-AUTHORITY-004. Exercise SQLite and isolated PostgreSQL with two connections, migration replay and restart. Require KANDEV_TEST_POSTGRES_DSN and report skips as gaps.

## Out of scope

Editor layout and generalized agent subscriptions.

## Acceptance

- Neither move nor queue stale work. One unchanged retry commits once with proof.
- Hold automation with actionable feedback. Preserve human control and require no extra signal for valid automatic retries.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/orchestrator/task_operations.go",
    "apps/backend/internal/mcp/handlers/step_completion_entry.go",
    "apps/backend/internal/mcp/handlers/handlers.go",
    "apps/backend/internal/mcp/server/server.go",
    "apps/backend/internal/orchestrator/event_handlers_workflow.go",
    "apps/backend/internal/orchestrator/workflow_wait.go",
    "apps/backend/internal/orchestrator/workflow_wait_test.go",
    "apps/backend/internal/task/models/workflow_wait.go",
    "apps/backend/internal/task/repository/sqlite/workflow_wait.go",
    "apps/backend/internal/task/repository/sqlite/workflow_wait_evaluation.go",
    "apps/backend/internal/task/repository/sqlite/workflow_wait_test.go",
    "apps/backend/internal/orchestrator/step_completion_entry.go",
    "apps/backend/internal/orchestrator/event_handlers_step_completion.go",
    "apps/backend/internal/orchestrator/event_handlers_github_pr_workflow.go",
    "apps/backend/internal/orchestrator/workflow_store.go",
    "apps/backend/internal/orchestrator/event_handlers_workflow_queue.go",
    "apps/backend/internal/orchestrator/step_completion_receipt.go",
    "apps/backend/internal/workflow/engine/engine.go",
    "apps/backend/internal/task/repository/sqlite/step_completion_entry.go",
    "apps/backend/internal/task/repository/sqlite/task_queue_promotion_claim.go",
    "apps/backend/internal/orchestrator/event_handlers_step_completion_test.go",
    "apps/backend/internal/orchestrator/completion_verification.go",
    "apps/backend/internal/task/statussummary/model.go",
    "apps/backend/internal/task/statussummary/projector.go",
    "apps/backend/internal/orchestrator/workflow_commit_test.go",
    "apps/backend/internal/workflow/models/models.go",
    "apps/backend/internal/github/completion_evidence.go",
    "apps/backend/internal/backendapp/task_change_request_read.go",
    "apps/backend/internal/task/repository/sqlite/completion_admission.go",
    "apps/backend/internal/task/repository/sqlite/completion_step_entry_test.go",
    "apps/backend/internal/task/repository/sqlite/completion_gates.go",
    "apps/backend/internal/orchestrator/event_handlers_agent.go",
    "apps/backend/internal/orchestrator/event_handlers_workflow_completion.go",
    "apps/backend/internal/task/handlers/task_handlers.go",
    "apps/backend/internal/task/handlers/workflow_completion.go",
    "apps/backend/internal/task/models/workflow_completion.go",
    "apps/backend/internal/task/repository/interface.go",
    "apps/backend/internal/task/repository/repoerrors/errors.go",
    "apps/backend/internal/task/repository/sqlite/workflow_completion.go",
    "apps/backend/internal/task/repository/sqlite/workflow_completion_recovery.go",
    "apps/backend/internal/task/repository/sqlite/workflow_completion_test.go",
    "apps/backend/internal/task/repository/sqlite/workflow_completion_postgres_test.go",
    "apps/backend/internal/task/repository/sqlite/workflow_completion_admission_test.go",
    "apps/backend/internal/task/service/workflow_completion.go",
    "apps/backend/internal/task/statussummary/rebuild.go",
    "apps/backend/internal/task/statussummary/workflow_completion.go",
    "apps/backend/internal/task/statussummary/workflow_completion_test.go",
    "apps/backend/internal/events/types.go",
    "apps/backend/internal/task/handlers/workflow_commit_test.go",
    "apps/backend/internal/task/statussummary/workflow_commit_test.go",
    "apps/backend/internal/workflow/stepevents/stepevents.go",
    "apps/backend/internal/task/repository/sqlite/base_migrations.go",
    "apps/backend/internal/task/repository/sqlite/base_schema.go",
    "apps/backend/internal/workflow/repository/sqlite.go",
    "apps/backend/internal/github/workflow_trigger_evidence.go",
    "apps/backend/internal/orchestrator/executor/executor.go",
    "apps/backend/internal/orchestrator/service.go",
    "apps/backend/internal/orchestrator/workflow_entry_before_advance_test.go",
    "apps/backend/internal/task/models/step_completion_outcomes_test.go",
    "apps/backend/internal/task/models/workflow_step_transition_guard.go",
    "apps/backend/internal/task/repository/sqlite/workflow_allocation_test.go",
    "apps/backend/internal/orchestrator/workflow_completion_recovery_test.go",
    "apps/backend/internal/task/repository/sqlite/workflow_completion_recovery_test.go"
  ],
  "scenarios": [
    {
      "id": "commit-1",
      "ac": [
        "AC-TASKS-STEP-AUTHORITY-004.1"
      ],
      "owner": "04-commit",
      "setup": "Pending owner intent on A with valid checks",
      "action": "Pause after verification and change head, base, policy, task entry, link, owner or correction before admission. Replay after restart",
      "expected": "Neither move nor queue stale work. One unchanged retry commits once with proof",
      "check": "Go race test TestWorkflowCommit/commit-1 and TestPostgresWorkflowCommit/commit-1. Inspect independent readback and side-effect counts with the Verification command. Pause at final write on both engines. Return head A through B to A and edit then revert policy. Persist each mutation before releasing the barrier. Reject prior approval, reservation and deferred replay despite equal final digests.",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "commit-2",
      "ac": [
        "AC-TASKS-STEP-AUTHORITY-004.2"
      ],
      "owner": "04-commit",
      "setup": "Ready policy and failed checks on eligible turn-completion exits, plus policy-free event controls",
      "action": "Exercise engine, legacy, late, watchdog, cancellation and deferred paths then recover or explicitly move",
      "expected": "Hold automation with actionable feedback. Preserve human control and require no extra signal for valid automatic retries",
      "check": "Go race test TestWorkflowCommit/commit-2. Inspect independent readback and side-effect counts with the Verification command. Reject incompatible PR event and turn-start configurations before activation. Preserve existing ungated events. Race the final required ready run against another promotion. Exercise standalone exhaustion at 12 evaluations or 30 minutes and one actionable status.",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    }
  ]
}
```

## Verification

Use TestWorkflowCommit with the scenario IDs as subtests in each listed package for its boundary, plus the isolated-PostgreSQL TestPostgresWorkflowCommit/commit-1 race. Verify every package reports the named test and applicable subcases. Zero matches or skips are evidence gaps.

Start with the failing case in `apps/backend/internal/orchestrator/workflow_commit_test.go`. An intervening correction could queue after verification. Hold the last provider read, enqueue steering from a second connection and inspect both reservation and transition tables. Also exhaust retries with fake time. Retain the failing and passing output, observed effects and exact input hashes under the [evidence rules](plan.md#evidence-and-resume). This order verifies a nonvisual service boundary.

```bash
set -e
test -n "$KANDEV_TEST_POSTGRES_DSN"
(cd apps/backend && go test -trimpath -tags fts5 -p 1 -race -count=1 -v ./internal/orchestrator ./internal/task/handlers ./internal/task/statussummary ./internal/task/repository/sqlite -run '^(TestWorkflowCommit|TestPostgresWorkflowCommit|TestWorkflowCompletionAutomaticRecovery|TestWorkflowCompletionRecovery.*)$')
(cd apps/backend && go test -trimpath -tags fts5 -p 1 -race -count=1 -v ./internal/task/repository/sqlite -run '^TestWorkflowCompletionRecovery(CheckingLeaseExpiryAndLateResultRejection|ReadyLeaseExpiryAllowsRecovery)$')
```

## Files likely touched

- `apps/backend/internal/orchestrator/event_handlers_workflow.go`
- `apps/backend/internal/orchestrator/step_completion_entry.go`
- `apps/backend/internal/orchestrator/event_handlers_step_completion.go`
- `apps/backend/internal/orchestrator/event_handlers_github_pr_workflow.go`
- `apps/backend/internal/orchestrator/workflow_store.go`
- `apps/backend/internal/orchestrator/event_handlers_workflow_queue.go`
- `apps/backend/internal/orchestrator/step_completion_receipt.go`
- `apps/backend/internal/workflow/engine/engine.go`
- `apps/backend/internal/task/repository/sqlite/step_completion_entry.go`
- `apps/backend/internal/task/repository/sqlite/task_queue_promotion_claim.go`
- `apps/backend/internal/orchestrator/event_handlers_step_completion_test.go`
- `apps/backend/internal/orchestrator/completion_verification.go`
- `apps/backend/internal/task/statussummary/model.go`
- `apps/backend/internal/task/statussummary/projector.go`
- `apps/backend/internal/orchestrator/workflow_commit_test.go`

The focused test consumes the persisted model and the real provider adapter from 02 and 03. Confirm existing task completion criteria still veto terminal entry independently.

- `apps/backend/internal/orchestrator/event_handlers_agent.go`
- `apps/backend/internal/task/handlers/task_handlers.go`
- `apps/backend/internal/task/handlers/workflow_completion.go`
- `apps/backend/internal/task/statussummary/rebuild.go`
- `apps/backend/internal/events/types.go`
- `apps/backend/internal/task/handlers/workflow_commit_test.go`
- `apps/backend/internal/task/statussummary/workflow_commit_test.go`

Additional source, fixture and verification inputs

- `apps/backend/internal/workflow/stepevents/stepevents.go`
- `apps/backend/internal/task/repository/sqlite/base_migrations.go`
- `apps/backend/internal/task/repository/sqlite/base_schema.go`
- `apps/backend/internal/workflow/repository/sqlite.go`
- `apps/backend/internal/github/workflow_trigger_evidence.go`

## Dependencies

01-owner, 02-conditions, 03-provider

## Risks

An intervening correction could queue after verification. Hold the last provider read, enqueue steering from a second connection and inspect both reservation and transition tables. Also exhaust retries with fake time.

## Parallelism

sequential

## Inputs

[Requirements](../../specs/tasks/requirements/workflow-completion.md), linked design, [plan](plan.md) and the scenario input list. Reconcile actual touched paths before verification.

## Results
### Attempts — 2026-12-21

- The exact isolated-PostgreSQL race selector passed after the final formatting and lint-driven refactors. Both orchestrator commit scenarios passed, as did handler recovery, status projection, SQLite proof admission, and PostgreSQL correction/admission cases. Log: `/root/.cache/kdev-control/runs/workflow-completion/commit-order04-race-20261221-attempt5.log`, SHA-256 `a96458c9e5714388de24149c53ad044c2dab187e7b85468dc5d9dd6b408ba962`.
- The 18-package changed-code lint was terminated by the runner with exit 143 after about 7½ minutes, before producing diagnostics. Its empty log is `/root/.cache/kdev-control/runs/workflow-completion/lint-order04-direct-final-20261221.log`, SHA-256 `e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855`. A narrower lint over `internal/orchestrator`, `internal/task/repository/sqlite`, `internal/task/service` and `internal/task/statussummary` passed with 0 issues. Log: `/root/.cache/kdev-control/runs/workflow-completion/lint-order04-four-packages-20261221.log`, SHA-256 `e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47`. The order 01 and 02 changed-package lint reruns also passed with 0 issues.
- On 2026-12-22, the exact four-package race selector passed with isolated PostgreSQL configured against the refreshed commit and wait inputs. The changed wait/schema files also passed changed-file lint in the order 01 refresh.

```json
[
  {
    "id": "commit-1",
    "attempt": 1,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + current dirty worktree; scenario digest binds all order 04 inputs",
    "digest": "1e95dda0a553d0c973eedbb094e33ca5fff955000b9411fa31c2a913bb534f36",
    "observed": "The orchestrator proof barrier and SQLite/PostgreSQL admission matrix passed. Head, base, policy, link and correction changes were rejected without admission; the PostgreSQL correction race preserved the reservation and transition invariants.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/commit-order04-race-20261221-attempt5.log"
    ],
    "verdict": "pass",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/commit-order04-race-20261221-attempt5.log": "a96458c9e5714388de24149c53ad044c2dab187e7b85468dc5d9dd6b408ba962"
    }
  },
  {
    "id": "commit-2",
    "attempt": 1,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + current dirty worktree; scenario digest binds all order 04 inputs",
    "digest": "1e95dda0a553d0c973eedbb094e33ca5fff955000b9411fa31c2a913bb534f36",
    "observed": "Fresh proof committed once. Exhaustion remained actionable with a retry after the 12-evaluation budget, and task recovery requests rejected malformed or forbidden actions while the status projection remained visible.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/commit-order04-race-20261221-attempt5.log"
    ],
    "verdict": "pass",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/commit-order04-race-20261221-attempt5.log": "a96458c9e5714388de24149c53ad044c2dab187e7b85468dc5d9dd6b408ba962"
    }
  },
  {
    "id": "commit-1",
    "attempt": 2,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + current dirty worktree; digest binds declared order 04 inputs",
    "digest": "4df159e967d93475e5946b2586808ffed2ca3f3ded9f4a74389e1725ac616eb8",
    "command": "go -C apps/backend test -trimpath -tags fts5 -p 1 -race -count=1 -v ./internal/orchestrator ./internal/task/handlers ./internal/task/statussummary ./internal/task/repository/sqlite -run '^(TestWorkflowCommit|TestPostgresWorkflowCommit)$'",
    "observed": "The orchestrator commit-1 barrier and PostgreSQL proof/admission cases passed. The two-connection correction and reservation races preserved their transition invariants; no package skipped the selected test.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/kandev-run.backend-test.nDxH2h5T.log",
      "/root/.cache/kdev-control/runs/workflow-completion/kandev-run.backend-lint.FgNN3Xvg.log"
    ],
    "verdict": "pass",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/kandev-run.backend-test.nDxH2h5T.log": "e08deae7d467345b6bc27054c5e0dc04371a79cf034107593c593bc879f79796",
      "/root/.cache/kdev-control/runs/workflow-completion/kandev-run.backend-lint.FgNN3Xvg.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "resolution": "Refreshed commit-1 after the shared event handler, base schema and workflow-wait inputs were reconciled."
  },
  {
    "id": "commit-2",
    "attempt": 2,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + current dirty worktree; digest binds declared order 04 inputs",
    "digest": "4df159e967d93475e5946b2586808ffed2ca3f3ded9f4a74389e1725ac616eb8",
    "command": "go -C apps/backend test -trimpath -tags fts5 -p 1 -race -count=1 -v ./internal/orchestrator ./internal/task/handlers ./internal/task/statussummary ./internal/task/repository/sqlite -run '^(TestWorkflowCommit|TestPostgresWorkflowCommit)$'",
    "observed": "The orchestrator commit-2 recovery and exhaustion cases passed. Handler recovery, status projection, SQLite proof admission and PostgreSQL admission/correction cases all passed with no selected-package skips.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/kandev-run.backend-test.nDxH2h5T.log",
      "/root/.cache/kdev-control/runs/workflow-completion/kandev-run.backend-lint.FgNN3Xvg.log"
    ],
    "verdict": "pass",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/kandev-run.backend-test.nDxH2h5T.log": "e08deae7d467345b6bc27054c5e0dc04371a79cf034107593c593bc879f79796",
      "/root/.cache/kdev-control/runs/workflow-completion/kandev-run.backend-lint.FgNN3Xvg.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "resolution": "Refreshed commit-2 after the shared event handler, base schema and workflow-wait inputs were reconciled."
  },
  {
    "id": "commit-1",
    "attempt": 3,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + current dirty worktree; digest binds current declared commit inputs",
    "digest": "dc88da288f9edafb79e5e13328590424db051e742e4148d0d0b79eb31c870c71",
    "command": "go -C apps/backend test -trimpath -tags fts5 -p 1 -race -count=1 -v ./internal/orchestrator ./internal/task/handlers ./internal/task/statussummary ./internal/task/repository/sqlite -run '^(TestWorkflowCommit|TestPostgresWorkflowCommit)$'",
    "observed": "The four-package race selector passed the commit-1 barrier and PostgreSQL proof/admission cases. Correction and reservation races preserved their transition invariants; no package skipped the selected test.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/commit-current-20261222-attempt1.log",
      "/root/.cache/kdev-control/runs/workflow-completion/task06-go-lint-focused-20261222-attempt1.log",
      "/root/.cache/kdev-control/runs/workflow-completion/task06-go-lint-infra-20261222-attempt1.log"
    ],
    "verdict": "pass",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/commit-current-20261222-attempt1.log": "1428c3638ca17b4ab1d3d41f72bdeb4797bcd8cc7c0327b125fb865c35b91c51",
      "/root/.cache/kdev-control/runs/workflow-completion/task06-go-lint-focused-20261222-attempt1.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/workflow-completion/task06-go-lint-infra-20261222-attempt1.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "resolution": "Reran the exact commit race selector after the wait admission and persistence refactors."
  },
  {
    "id": "commit-2",
    "attempt": 3,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + current dirty worktree; digest binds current declared commit inputs",
    "digest": "dc88da288f9edafb79e5e13328590424db051e742e4148d0d0b79eb31c870c71",
    "command": "go -C apps/backend test -trimpath -tags fts5 -p 1 -race -count=1 -v ./internal/orchestrator ./internal/task/handlers ./internal/task/statussummary ./internal/task/repository/sqlite -run '^(TestWorkflowCommit|TestPostgresWorkflowCommit)$'",
    "observed": "The four-package race selector passed commit-2 recovery and exhaustion plus handler recovery, status projection, SQLite proof admission and PostgreSQL correction/admission cases. No selected package skipped the test.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/commit-current-20261222-attempt1.log",
      "/root/.cache/kdev-control/runs/workflow-completion/task06-go-lint-focused-20261222-attempt1.log",
      "/root/.cache/kdev-control/runs/workflow-completion/task06-go-lint-infra-20261222-attempt1.log"
    ],
    "verdict": "pass",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/commit-current-20261222-attempt1.log": "1428c3638ca17b4ab1d3d41f72bdeb4797bcd8cc7c0327b125fb865c35b91c51",
      "/root/.cache/kdev-control/runs/workflow-completion/task06-go-lint-focused-20261222-attempt1.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/workflow-completion/task06-go-lint-infra-20261222-attempt1.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "resolution": "Reran the exact commit race selector after the wait admission and persistence refactors."
  },
  {
    "id": "commit-1",
    "attempt": 4,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + dirty worktree; digest binds declared order inputs",
    "digest": "c398c1b9fb695d90963ec1083242bcfc9b2b2a4e5c039830fe448b0f33309210",
    "command": "PostgreSQL-enabled four-package TestWorkflowCommit/TestPostgresWorkflowCommit race selector from Verification",
    "observed": "The orchestrator, task handlers, statussummary and SQLite packages passed commit-1/commit-2 and isolated PostgreSQL TestPostgresWorkflowCommit/commit-1 proof-admission and correction-race cases with no skips.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/order04-commit-final.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/order04-commit-final.log": "d7ac0e62edcad8f547c4e3887c1c64ab054063f720da728a3d9484a34b770eca"
    },
    "verdict": "pass",
    "resolution": "Refreshed current evidence after shared workflow changes and expanded declared inputs; reran the exact selectors and UI capture/review suites against the current digest."
  },
  {
    "id": "commit-2",
    "attempt": 4,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + dirty worktree; digest binds declared order inputs",
    "digest": "c398c1b9fb695d90963ec1083242bcfc9b2b2a4e5c039830fe448b0f33309210",
    "command": "PostgreSQL-enabled four-package TestWorkflowCommit/TestPostgresWorkflowCommit race selector from Verification",
    "observed": "The orchestrator, task handlers, statussummary and SQLite packages passed commit-1/commit-2 and isolated PostgreSQL TestPostgresWorkflowCommit/commit-1 proof-admission and correction-race cases with no skips.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/order04-commit-final.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/order04-commit-final.log": "d7ac0e62edcad8f547c4e3887c1c64ab054063f720da728a3d9484a34b770eca"
    },
    "verdict": "pass",
    "resolution": "Refreshed current evidence after shared workflow changes and expanded declared inputs; reran the exact selectors and UI capture/review suites against the current digest."
  },
  {
    "id": "commit-1",
    "attempt": 5,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + dirty worktree; lint-only refactor inputs",
    "digest": "319d51d47acc05d26ba248b2cd712e724b10b8f5df872ba1218f94e89f04978b",
    "command": "PostgreSQL-enabled four-package TestWorkflowCommit/TestPostgresWorkflowCommit race selector from Verification",
    "observed": "After the lint-only refactor of shared workflow code, the exact four-package PostgreSQL-enabled TestWorkflowCommit/TestPostgresWorkflowCommit race selector passed against the current declared inputs.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/lintfix-order04-commit.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/lintfix-order04-commit.log": "49f7c7a86cf899fbee9bb716ade2aca5a5ef38ad3a6eca3ec30a74836f545f29"
    },
    "verdict": "pass",
    "resolution": "Refreshed proof after lint-only refactors to shared workflow code and declaration of split source inputs; reran the exact affected selector against the current digest."
  },
  {
    "id": "commit-2",
    "attempt": 5,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + dirty worktree; lint-only refactor inputs",
    "digest": "319d51d47acc05d26ba248b2cd712e724b10b8f5df872ba1218f94e89f04978b",
    "command": "PostgreSQL-enabled four-package TestWorkflowCommit/TestPostgresWorkflowCommit race selector from Verification",
    "observed": "After the lint-only refactor of shared workflow code, the exact four-package PostgreSQL-enabled TestWorkflowCommit/TestPostgresWorkflowCommit race selector passed against the current declared inputs.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/lintfix-order04-commit.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/lintfix-order04-commit.log": "49f7c7a86cf899fbee9bb716ade2aca5a5ef38ad3a6eca3ec30a74836f545f29"
    },
    "verdict": "pass",
    "resolution": "Refreshed proof after lint-only refactors to shared workflow code and declaration of split source inputs; reran the exact affected selector against the current digest."
  },
  {
    "id": "commit-1",
    "attempt": 6,
    "revision": "302488ec8452fd69552f4a8371ce4420ef1eb28e + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "43be314e427dafe0c927e15d93643269c8e3c6ab2636d5d144a1ad8db8175ec9",
    "command": "PostgreSQL-enabled four-package TestWorkflowCommit/TestPostgresWorkflowCommit plus completion recovery selector from Verification",
    "observed": "The PostgreSQL-enabled four-package commit selector passed, including automatic recovery, reserved-intent invalidation, restart due-intent listing, and correction during retry verification.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/order04-commit.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/go-lint-changed.log"
    ],
    "verdict": "pass",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/go-lint-changed.log": "adfe48507b04540ba98b3dad852ff8833f36d41ca5b5c4013142e4f5c0633352",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/order04-commit.log": "49eb462fa24250fc77a844cfeae0f20f2117a95986cf60a04e181f73116de24c"
    },
    "resolution": "Corrected the PR #6088 review findings and refreshed affected proof and declarations against the current digest."
  },
  {
    "id": "commit-2",
    "attempt": 6,
    "revision": "302488ec8452fd69552f4a8371ce4420ef1eb28e + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "43be314e427dafe0c927e15d93643269c8e3c6ab2636d5d144a1ad8db8175ec9",
    "command": "PostgreSQL-enabled four-package TestWorkflowCommit/TestPostgresWorkflowCommit plus completion recovery selector from Verification",
    "observed": "The PostgreSQL-enabled four-package commit selector passed, including automatic recovery, reserved-intent invalidation, restart due-intent listing, and correction during retry verification.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/order04-commit.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/go-lint-changed.log"
    ],
    "verdict": "pass",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/go-lint-changed.log": "adfe48507b04540ba98b3dad852ff8833f36d41ca5b5c4013142e4f5c0633352",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/order04-commit.log": "49eb462fa24250fc77a844cfeae0f20f2117a95986cf60a04e181f73116de24c"
    },
    "resolution": "Corrected the PR #6088 review findings and refreshed affected proof and declarations against the current digest."
  },
  {
    "id": "commit-1",
    "attempt": 7,
    "revision": "95da7284f085939c0bef952fe1e8cdd8b8ecfe26 + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "9aaee5304efce555902f4dedda4c5d5c1b9c73c4efeef387761742519ffe831c",
    "command": "PostgreSQL-enabled TestWorkflowCommit/TestPostgresWorkflowCommit, automatic recovery and completion recovery race selectors plus changed-package lint from Verification",
    "observed": "TestWorkflowCommit/TestPostgresWorkflowCommit, automatic recovery and completion recovery selectors passed under race with PostgreSQL, including expired checking/ready lease recovery and late-result rejection; Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order04-commit.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Corrected the PR #6088 review findings and refreshed the affected selector, captures and declarations against the current digest.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/go-lint-changed.log": "adfe48507b04540ba98b3dad852ff8833f36d41ca5b5c4013142e4f5c0633352",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order04-commit.log": "eda0e39ec6741ade81ed5c919f57403ee9acdfafdd143ea087c3b3b4a5df13f2"
    }
  },
  {
    "id": "commit-2",
    "attempt": 7,
    "revision": "95da7284f085939c0bef952fe1e8cdd8b8ecfe26 + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "9aaee5304efce555902f4dedda4c5d5c1b9c73c4efeef387761742519ffe831c",
    "command": "PostgreSQL-enabled TestWorkflowCommit/TestPostgresWorkflowCommit, automatic recovery and completion recovery race selectors plus changed-package lint from Verification",
    "observed": "TestWorkflowCommit/TestPostgresWorkflowCommit, automatic recovery and completion recovery selectors passed under race with PostgreSQL, including expired checking/ready lease recovery and late-result rejection; Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order04-commit.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Corrected the PR #6088 review findings and refreshed the affected selector, captures and declarations against the current digest.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/go-lint-changed.log": "adfe48507b04540ba98b3dad852ff8833f36d41ca5b5c4013142e4f5c0633352",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order04-commit.log": "eda0e39ec6741ade81ed5c919f57403ee9acdfafdd143ea087c3b3b4a5df13f2"
    }
  },
  {
    "id": "commit-1",
    "attempt": 8,
    "revision": "95da7284f085939c0bef952fe1e8cdd8b8ecfe26 + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "1b18b285651bba836bda0a479bf44cf8e3ff4eeba0ee8c332ccb7b2f96bacb28",
    "command": "PostgreSQL-enabled TestWorkflowCommit/TestPostgresWorkflowCommit, automatic recovery and completion recovery race selectors plus changed-package lint from Verification",
    "observed": "After extracting the recovery per-intent helper, TestWorkflowCommit/TestPostgresWorkflowCommit, automatic recovery and completion recovery lease/late-result selectors passed under race with PostgreSQL; Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order04-commit.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Refactored the flagged complex helper functions without behavior changes and reran the affected verification selectors and lint against the current digest.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/go-lint-changed.log": "adfe48507b04540ba98b3dad852ff8833f36d41ca5b5c4013142e4f5c0633352",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order04-commit.log": "b867bc1d4ba511aedad0c0ecc3e22eb1cdb44d7f41e5ed44c3d559067d8e2cd1"
    }
  },
  {
    "id": "commit-2",
    "attempt": 8,
    "revision": "95da7284f085939c0bef952fe1e8cdd8b8ecfe26 + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "1b18b285651bba836bda0a479bf44cf8e3ff4eeba0ee8c332ccb7b2f96bacb28",
    "command": "PostgreSQL-enabled TestWorkflowCommit/TestPostgresWorkflowCommit, automatic recovery and completion recovery race selectors plus changed-package lint from Verification",
    "observed": "After extracting the recovery per-intent helper, TestWorkflowCommit/TestPostgresWorkflowCommit, automatic recovery and completion recovery lease/late-result selectors passed under race with PostgreSQL; Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order04-commit.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Refactored the flagged complex helper functions without behavior changes and reran the affected verification selectors and lint against the current digest.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/go-lint-changed.log": "adfe48507b04540ba98b3dad852ff8833f36d41ca5b5c4013142e4f5c0633352",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order04-commit.log": "b867bc1d4ba511aedad0c0ecc3e22eb1cdb44d7f41e5ed44c3d559067d8e2cd1"
    }
  },
  {
    "id": "commit-1",
    "attempt": 9,
    "revision": "6719951ac2e4a916f2eb515fc600fad593cc9bb7 + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "d6f42803555320f9d2c7a3bcb51dfd6fe44e09fc3599af69a11361486f380d26",
    "command": "Four-package TestWorkflowCommit/PostgresWorkflowCommit/automatic and completion recovery race selector from Verification",
    "observed": "TestWorkflowCommit, PostgreSQL proof-admission/replay races and completion recovery selectors passed under the current shared wait inputs; Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r3/order04-commit.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r3/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Corrected the three PR #6088 regressions and refreshed the affected selector, capture and declaration evidence for the current digest.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r3/go-lint-changed.log": "adfe48507b04540ba98b3dad852ff8833f36d41ca5b5c4013142e4f5c0633352",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r3/order04-commit.log": "9cbc67f9a5a964cac78f212b19253f58f6cecf557805869c168a5b5db554321f"
    }
  },
  {
    "id": "commit-2",
    "attempt": 9,
    "revision": "6719951ac2e4a916f2eb515fc600fad593cc9bb7 + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "d6f42803555320f9d2c7a3bcb51dfd6fe44e09fc3599af69a11361486f380d26",
    "command": "TestWorkflowCommit recovery/retry, automatic completion recovery and lease-expiry selectors from Verification",
    "observed": "Commit retry/recovery, forbidden recovery visibility and completion recovery lease/late-result selectors passed under race; Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r3/order04-commit.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r3/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Corrected the three PR #6088 regressions and refreshed the affected selector, capture and declaration evidence for the current digest.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r3/go-lint-changed.log": "adfe48507b04540ba98b3dad852ff8833f36d41ca5b5c4013142e4f5c0633352",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r3/order04-commit.log": "9cbc67f9a5a964cac78f212b19253f58f6cecf557805869c168a5b5db554321f"
    }
  },
  {
    "id": "commit-1",
    "attempt": 10,
    "revision": "408e0fd97fe9cfd63e7d18af7832c6b5d40c3468 + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "7a2b06945e631e5d08a23618084a924b080288c879172c3a5441ec3117f70586",
    "command": "Four-package TestWorkflowCommit/PostgresWorkflowCommit/automatic and completion recovery race selector from Verification",
    "observed": "TestWorkflowCommit, PostgreSQL proof-admission/replay races and completion recovery selectors passed with the current shared wait schema/model inputs; Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r4/order02-04.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r4/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Corrected the PR #6088 first-PUT navigation guard and startup/lease terminal recovery follow-ups and refreshed affected evidence.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r4/go-lint-changed.log": "adfe48507b04540ba98b3dad852ff8833f36d41ca5b5c4013142e4f5c0633352",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r4/order02-04.log": "5e8ad5de6b4f1af3c7d4847d4d33d692f0bf5cd1a59f99955f4a67dd0cdfd470"
    }
  },
  {
    "id": "commit-2",
    "attempt": 10,
    "revision": "408e0fd97fe9cfd63e7d18af7832c6b5d40c3468 + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "7a2b06945e631e5d08a23618084a924b080288c879172c3a5441ec3117f70586",
    "command": "TestWorkflowCommit recovery/retry, automatic completion recovery and lease-expiry selectors from Verification",
    "observed": "Commit retry/recovery, forbidden recovery visibility and completion recovery lease/late-result selectors passed under race with the current migration inputs; Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r4/order02-04.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r4/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Corrected the PR #6088 first-PUT navigation guard and startup/lease terminal recovery follow-ups and refreshed affected evidence.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r4/go-lint-changed.log": "adfe48507b04540ba98b3dad852ff8833f36d41ca5b5c4013142e4f5c0633352",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r4/order02-04.log": "5e8ad5de6b4f1af3c7d4847d4d33d692f0bf5cd1a59f99955f4a67dd0cdfd470"
    }
  },
  {
    "id": "commit-1",
    "attempt": 11,
    "revision": "4faa8a3f431d80a0b2662a812baa31a8ceb172a7 + PR #6088 round-5 review correction worktree; digest binds declared order inputs",
    "digest": "2ab1e65d6d54795e27eb4401cf3b7ac832e18bce343c4bb9739a95625ef61571",
    "command": "Four-package TestWorkflowCommit/PostgresWorkflowCommit/automatic and completion recovery race selector from Verification",
    "observed": "TestWorkflowCommit, PostgreSQL proof-admission/replay races and completion recovery selectors passed with the current shared wait schema/model inputs; Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r5/order04-commit.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r5/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Corrected the PR #6088 terminal-slot and repeated-restart capacity review findings and refreshed affected backend evidence while reusing unchanged UI proof.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r5/go-lint-changed.log": "adfe48507b04540ba98b3dad852ff8833f36d41ca5b5c4013142e4f5c0633352",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r5/order04-commit.log": "e9d10d25f6ae464d930fc3c1a505c4dc080c8cf8a7142e36180255f09a35c543"
    }
  },
  {
    "id": "commit-2",
    "attempt": 11,
    "revision": "4faa8a3f431d80a0b2662a812baa31a8ceb172a7 + PR #6088 round-5 review correction worktree; digest binds declared order inputs",
    "digest": "2ab1e65d6d54795e27eb4401cf3b7ac832e18bce343c4bb9739a95625ef61571",
    "command": "TestWorkflowCommit recovery/retry, automatic completion recovery and lease-expiry selectors from Verification",
    "observed": "Commit retry/recovery, forbidden recovery visibility and completion recovery lease/late-result selectors passed under race with the current migration inputs; Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r5/order04-commit.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r5/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Corrected the PR #6088 terminal-slot and repeated-restart capacity review findings and refreshed affected backend evidence while reusing unchanged UI proof.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r5/go-lint-changed.log": "adfe48507b04540ba98b3dad852ff8833f36d41ca5b5c4013142e4f5c0633352",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r5/order04-commit.log": "e9d10d25f6ae464d930fc3c1a505c4dc080c8cf8a7142e36180255f09a35c543"
    }
  },
  {
    "id": "commit-1",
    "attempt": 12,
    "revision": "65ef15d2a564 + PR #6088 round-7 review correction worktree; digest binds declared order inputs",
    "digest": "229f77682ef56ad5e7c35e14e4440af4cf1097840520fa069fa08adaca547c5d",
    "command": "Four-package TestWorkflowCommit/PostgresWorkflowCommit/automatic and completion recovery race selector from Verification",
    "observed": "TestWorkflowCommit, PostgreSQL proof-admission/replay races and completion recovery selectors passed with the current shared wait schema/model and hint-observation claim inputs; Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r7/order04-commit.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r7/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Bounded and durably coalesced hint prechecks before I/O, including transient errors and restart replay, preserved pending authoritative refresh and actual terminal delivery, and refreshed affected evidence.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r7/go-lint-changed.log": "adfe48507b04540ba98b3dad852ff8833f36d41ca5b5c4013142e4f5c0633352",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r7/order04-commit.log": "3b90bee40b1b985d5c20a767b5b064d50a19f3a3d6efc5233015fc1f87c7642b"
    }
  },
  {
    "id": "commit-2",
    "attempt": 12,
    "revision": "65ef15d2a564 + PR #6088 round-7 review correction worktree; digest binds declared order inputs",
    "digest": "229f77682ef56ad5e7c35e14e4440af4cf1097840520fa069fa08adaca547c5d",
    "command": "TestWorkflowCommit recovery/retry, automatic completion recovery and lease-expiry selectors from Verification",
    "observed": "Commit retry/recovery, forbidden recovery visibility and completion recovery lease/late-result selectors passed under race with the current migration and hint-coalescing inputs; Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r7/order04-commit.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r7/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Bounded and durably coalesced hint prechecks before I/O, including transient errors and restart replay, preserved pending authoritative refresh and actual terminal delivery, and refreshed affected evidence.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r7/go-lint-changed.log": "adfe48507b04540ba98b3dad852ff8833f36d41ca5b5c4013142e4f5c0633352",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r7/order04-commit.log": "3b90bee40b1b985d5c20a767b5b064d50a19f3a3d6efc5233015fc1f87c7642b"
    }
  },
  {
    "id": "commit-1",
    "attempt": 13,
    "revision": "622f625a8d7f + PR #6088 merge and review fixup worktree; digest binds declared order inputs",
    "digest": "c600a7ebcbdf72fe36fa8f6f52975df83001ab466ce5787c49d0889f356728a6",
    "command": "Four-package TestWorkflowCommit/PostgresWorkflowCommit/automatic and completion recovery race selector from Verification",
    "observed": "TestWorkflowCommit, PostgreSQL proof-admission/replay races and completion recovery selectors passed with the merged base and current shared wait schema/model, pending-terminal-refresh and hint-observation inputs; Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order04-commit.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Resolved the base merge conflict, preserved pending terminal-refresh and stable hint fixes, and corrected the seven PR #6088 review findings with refreshed evidence.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/go-lint-changed.log": "adfe48507b04540ba98b3dad852ff8833f36d41ca5b5c4013142e4f5c0633352",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order04-commit.log": "cb2f28710d5c2e74f6b9016fff133df5e87249e00da36e0c1fdc5abb3033381c"
    }
  },
  {
    "id": "commit-2",
    "attempt": 13,
    "revision": "622f625a8d7f + PR #6088 merge and review fixup worktree; digest binds declared order inputs",
    "digest": "c600a7ebcbdf72fe36fa8f6f52975df83001ab466ce5787c49d0889f356728a6",
    "command": "TestWorkflowCommit recovery/retry, automatic completion recovery and lease-expiry selectors from Verification",
    "observed": "Commit retry/recovery, forbidden recovery visibility and completion recovery lease/late-result selectors passed under race with current migration, merged executor/service wiring and hint-coalescing inputs; Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order04-commit.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Resolved the base merge conflict, preserved pending terminal-refresh and stable hint fixes, and corrected the seven PR #6088 review findings with refreshed evidence.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/go-lint-changed.log": "adfe48507b04540ba98b3dad852ff8833f36d41ca5b5c4013142e4f5c0633352",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order04-commit.log": "cb2f28710d5c2e74f6b9016fff133df5e87249e00da36e0c1fdc5abb3033381c"
    }
  },
  {
    "id": "commit-1",
    "attempt": 14,
    "revision": "005a473f0636 + PR #6088 review fixup after merging origin/main 3c582b48; digest binds declared order inputs",
    "digest": "9abbea5fa62ef04ce7f2879f3ef0867fd47316d2ecf03b72482c18610ee23ca6",
    "command": "Four-package TestWorkflowCommit/PostgresWorkflowCommit/automatic and completion recovery race selector from Verification",
    "observed": "TestWorkflowCommit, PostgreSQL proof-admission/replay races and completion recovery selectors passed after merging current origin/main; Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order04-commit.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Refreshed affected order evidence after merging current origin/main while retaining the PR #6088 review fixes.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/go-lint-changed.log": "adfe48507b04540ba98b3dad852ff8833f36d41ca5b5c4013142e4f5c0633352",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order04-commit.log": "4593b9e276b77da8a70f4a0f42d7145f99d4a7287997d4ae18c38d7a6a752dae"
    }
  },
  {
    "id": "commit-2",
    "attempt": 14,
    "revision": "005a473f0636 + PR #6088 review fixup after merging origin/main 3c582b48; digest binds declared order inputs",
    "digest": "9abbea5fa62ef04ce7f2879f3ef0867fd47316d2ecf03b72482c18610ee23ca6",
    "command": "TestWorkflowCommit recovery/retry, automatic completion recovery and lease-expiry selectors from Verification",
    "observed": "Commit retry/recovery, forbidden recovery visibility and completion recovery lease/late-result selectors passed under race on the merged base; Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order04-commit.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Refreshed affected order evidence after merging current origin/main while retaining the PR #6088 review fixes.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/go-lint-changed.log": "adfe48507b04540ba98b3dad852ff8833f36d41ca5b5c4013142e4f5c0633352",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order04-commit.log": "4593b9e276b77da8a70f4a0f42d7145f99d4a7287997d4ae18c38d7a6a752dae"
    }
  },
  {
    "id": "commit-1",
    "attempt": 15,
    "revision": "85f33efb7d65 + PR #6088 interleaved duplicate-tick fix worktree; digest binds declared order inputs",
    "digest": "42ac4fdcf1a404c40308e385ba526a0a8699e2e8b0ecfbb032e08ce1150992e0",
    "command": "Four-package TestWorkflowCommit/PostgresWorkflowCommit/automatic and completion recovery race selector from Verification",
    "observed": "TestWorkflowCommit, PostgreSQL proof-admission/replay races and completion recovery selectors passed with the interleaved duplicate-tick hint claim fix; Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order04-commit.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/go-lint-interleave.log"
    ],
    "verdict": "pass",
    "resolution": "Differentiated duplicate unchanged hints from failed/in-flight observations so duplicate ticks preserve reserved terminal capacity while fresh terminal results still dispatch.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/go-lint-interleave.log": "d400795f616c43023d2dbd1f0e4ca3c972ed1ca6b49f28dbf54d4dcb042644af",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order04-commit.log": "8f631c66dc21bf1f0b35e6dcccbb3325e7ca98728b2c7a02dadff55479b7f389"
    }
  },
  {
    "id": "commit-2",
    "attempt": 15,
    "revision": "85f33efb7d65 + PR #6088 interleaved duplicate-tick fix worktree; digest binds declared order inputs",
    "digest": "42ac4fdcf1a404c40308e385ba526a0a8699e2e8b0ecfbb032e08ce1150992e0",
    "command": "TestWorkflowCommit recovery/retry, automatic completion recovery and lease-expiry selectors from Verification",
    "observed": "Commit retry/recovery, forbidden recovery visibility and completion recovery lease/late-result selectors passed under race with current shared wait inputs; Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order04-commit.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/go-lint-interleave.log"
    ],
    "verdict": "pass",
    "resolution": "Differentiated duplicate unchanged hints from failed/in-flight observations so duplicate ticks preserve reserved terminal capacity while fresh terminal results still dispatch.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/go-lint-interleave.log": "d400795f616c43023d2dbd1f0e4ca3c972ed1ca6b49f28dbf54d4dcb042644af",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order04-commit.log": "8f631c66dc21bf1f0b35e6dcccbb3325e7ca98728b2c7a02dadff55479b7f389"
    }
  },
  {
    "id": "commit-1",
    "attempt": 16,
    "revision": "6aa008cf68f6 + dirty worktree; R9 focused verification",
    "digest": "2fd7022d8493d37dacd36bdda8ccec1d9ff241e865899e57ef215f5d58c934a8",
    "command": "TestWorkflowCommit, PostgreSQL proof-admission/replay and completion recovery race selectors from Verification",
    "observed": "SQLite and PostgreSQL commit-1 proof admission, correction races, replay and restart retention passed under race; changed-Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/remaining-backend-scenarios-race.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Refreshed commit-1 and commit-2 evidence after the current owner and wait changes.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/remaining-backend-scenarios-race.log": "f9023d3170dec58877db98578007d8a1db0ce9b52fe163be31bc2b1ae04c12a8",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/go-lint-changed.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    }
  },
  {
    "id": "commit-2",
    "attempt": 16,
    "revision": "6aa008cf68f6 + dirty worktree; R9 focused verification",
    "digest": "2fd7022d8493d37dacd36bdda8ccec1d9ff241e865899e57ef215f5d58c934a8",
    "command": "TestWorkflowCommit retry/recovery, forbidden recovery visibility and completion recovery lease selectors from Verification",
    "observed": "Commit-2 malformed retry, forbidden recovery visibility, lease expiry and late-result selectors passed under race; changed-Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/remaining-backend-scenarios-race.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Refreshed commit-1 and commit-2 evidence after the current owner and wait changes.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/remaining-backend-scenarios-race.log": "f9023d3170dec58877db98578007d8a1db0ce9b52fe163be31bc2b1ae04c12a8",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/go-lint-changed.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    }
  },
  {
    "id": "commit-1",
    "attempt": 17,
    "revision": "135bcdae76e7ada616600f7cc9a94ff63d3a1b41",
    "digest": "d9d4da57f010e2d71b2e7f863248334eb6482eb1a41f0e8951b17b8af78bea50",
    "command": "Verification Go race selectors, local PostgreSQL and changed-Go lint. Reused unaffected packages from the rebased parent.",
    "observed": "SQLite and PostgreSQL covered commit and recovery, including intervening correction, lease expiry and candidate A-B-A.",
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
    "id": "commit-2",
    "attempt": 17,
    "revision": "135bcdae76e7ada616600f7cc9a94ff63d3a1b41",
    "digest": "d9d4da57f010e2d71b2e7f863248334eb6482eb1a41f0e8951b17b8af78bea50",
    "command": "Verification Go race selectors, local PostgreSQL and changed-Go lint. Reused unaffected packages from the rebased parent.",
    "observed": "SQLite and PostgreSQL covered commit and recovery, including intervening correction, lease expiry and candidate A-B-A.",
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
    "id": "commit-1",
    "attempt": 18,
    "revision": "ea6256e615e7427c4342c82f1efcd7750bb783bb plus text-only plan evidence",
    "digest": "7cd15b78bc64ee2ac553ac8322eaaaccd861ac2e6bcb6568850eb7a3be6629c5",
    "command": "Verification Go race selectors, local PostgreSQL and changed-Go lint. Reused unaffected packages from the rebased parent. Current scoped Go verification on the rebased tree.",
    "observed": "SQLite and PostgreSQL covered commit and recovery, including intervening correction, lease expiry and candidate A-B-A.",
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
    "id": "commit-2",
    "attempt": 18,
    "revision": "ea6256e615e7427c4342c82f1efcd7750bb783bb plus text-only plan evidence",
    "digest": "7cd15b78bc64ee2ac553ac8322eaaaccd861ac2e6bcb6568850eb7a3be6629c5",
    "command": "Verification Go race selectors, local PostgreSQL and changed-Go lint. Reused unaffected packages from the rebased parent. Current scoped Go verification on the rebased tree.",
    "observed": "SQLite and PostgreSQL covered commit and recovery, including intervening correction, lease expiry and candidate A-B-A.",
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
    "id": "commit-1",
    "attempt": 19,
    "revision": "e91053be7f51 + starter and editor changes",
    "digest": "6879df6a0ee09e2f8add47f57f01ad0f6a722d0b82746b8309d8ef9dde4d755d",
    "command": "Reused e91053be7f51 evidence for unchanged behavior.",
    "observed": "SQLite and PostgreSQL covered commit and recovery, including intervening correction, lease expiry and candidate A-B-A.",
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
    "id": "commit-2",
    "attempt": 19,
    "revision": "e91053be7f51 + starter and editor changes",
    "digest": "6879df6a0ee09e2f8add47f57f01ad0f6a722d0b82746b8309d8ef9dde4d755d",
    "command": "Reused e91053be7f51 evidence for unchanged behavior.",
    "observed": "SQLite and PostgreSQL covered commit and recovery, including intervening correction, lease expiry and candidate A-B-A.",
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
    "id": "commit-1",
    "attempt": 20,
    "revision": "3b04b4b9843a716261c0c3e08e03c5efb4eeb5cc plus text-only plan evidence",
    "digest": "2a003dcbbd261df4c25e93c67b91c98c37fd910c8a55e615864c7fefa90c4e4c",
    "command": "Focused workflow engine and provider checks on the rebased tree. See the attached logs.",
    "observed": "SQLite and PostgreSQL covered commit and recovery, including intervening correction, lease expiry and candidate A-B-A.",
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
  },
  {
    "id": "commit-2",
    "attempt": 20,
    "revision": "3b04b4b9843a716261c0c3e08e03c5efb4eeb5cc plus text-only plan evidence",
    "digest": "2a003dcbbd261df4c25e93c67b91c98c37fd910c8a55e615864c7fefa90c4e4c",
    "command": "Focused workflow engine and provider checks on the rebased tree. See the attached logs.",
    "observed": "SQLite and PostgreSQL covered commit and recovery, including intervening correction, lease expiry and candidate A-B-A.",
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
