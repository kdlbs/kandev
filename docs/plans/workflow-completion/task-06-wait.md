---
id: "06-wait"
specification_version: 1
title: "Resume durable subscriptions"
status: done
wave: 2
depends_on:
  - 01-owner
finishes_after:
  - 04-commit
plan: "plan.md"
requirements:
  - REQ-TASKS-STEP-AUTHORITY-006
acceptance_criteria:
  - AC-TASKS-STEP-AUTHORITY-006.1
system_design:
  - ../../specs/tasks/system-design/workflow-completion.md
  - ../../specs/tasks/system-design/workflow-completion-continuity.md
---

# Task 06 — Resume durable subscriptions

## Summary

Add typed wait admission, durable subscriptions, bounded reconciliation and a receipt-backed queue relay. Include basic cancel, invalidation and question checks before any adapter is enabled.

## In scope

Register wait_for_event_kandev and teach the system prompt to yield. Mirror base schema and migration. Exercise registration versus turn close for both values of auto_advance_requires_signal, including settlement before return and restart before callback. Verify the 04 status shape before finishing.

Implement the [design](../../specs/tasks/system-design/workflow-completion.md) for REQ-TASKS-STEP-AUTHORITY-006. Exercise SQLite and isolated PostgreSQL with two connections, migration replay and restart. Require KANDEV_TEST_POSTGRES_DSN and report skips as gaps.

## Out of scope

Raw shell supervision and policy decisions.

## Acceptance

- No inference during unchanged waits. Resume the intended session once with compact evidence or timeout. Never complete the step.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/config/prompts/kandev-context.md",
    "apps/backend/internal/backendapp/helpers.go",
    "apps/backend/internal/backendapp/workflow_completion_public_surface_test.go",
    "apps/backend/internal/events/types.go",
    "apps/backend/internal/github/poller.go",
    "apps/backend/internal/github/rate_coordinator.go",
    "apps/backend/internal/github/workflow_wait.go",
    "apps/backend/internal/github/workflow_wait_test.go",
    "apps/backend/internal/mcp/handlers/handlers.go",
    "apps/backend/internal/mcp/handlers/task_change_request.go",
    "apps/backend/internal/mcp/handlers/task_pr_enrich.go",
    "apps/backend/internal/mcp/handlers/workflow_wait.go",
    "apps/backend/internal/mcp/handlers/workflow_wait_registration_retry_test.go",
    "apps/backend/internal/mcp/handlers/workflow_wait_sources.go",
    "apps/backend/internal/mcp/handlers/workflow_wait_test.go",
    "apps/backend/internal/mcp/handlers/workflow_wait_verification.go",
    "apps/backend/internal/mcp/handlers/workflow_wait_verification_test.go",
    "apps/backend/internal/mcp/profile/builtin_catalog.go",
    "apps/backend/internal/mcp/server/core_registration.go",
    "apps/backend/internal/mcp/server/handlers.go",
    "apps/backend/internal/mcp/server/server.go",
    "apps/backend/internal/mcp/server/tool_argument_validation.go",
    "apps/backend/internal/mcp/server/workflow_wait.go",
    "apps/backend/internal/mcp/server/workflow_wait_test.go",
    "apps/backend/internal/orchestrator/completion_verification.go",
    "apps/backend/internal/orchestrator/repo_double_test.go",
    "apps/backend/internal/orchestrator/event_handlers_agent.go",
    "apps/backend/internal/orchestrator/event_handlers_clarification.go",
    "apps/backend/internal/orchestrator/event_handlers_workflow.go",
    "apps/backend/internal/orchestrator/event_handlers_workflow_completion.go",
    "apps/backend/internal/orchestrator/messagequeue/external_queue_receipt_test.go",
    "apps/backend/internal/orchestrator/messagequeue/repository_sqlite.go",
    "apps/backend/internal/orchestrator/messagequeue/service.go",
    "apps/backend/internal/orchestrator/queue_idle_drain.go",
    "apps/backend/internal/orchestrator/restart_restore_queue.go",
    "apps/backend/internal/orchestrator/service.go",
    "apps/backend/internal/orchestrator/workflow_verification.go",
    "apps/backend/internal/orchestrator/workflow_verification_test.go",
    "apps/backend/internal/orchestrator/workflow_wait.go",
    "apps/backend/internal/orchestrator/workflow_wait_budget_test.go",
    "apps/backend/internal/orchestrator/workflow_wait_fairness_test.go",
    "apps/backend/internal/orchestrator/workflow_wait_hint_burst_test.go",
    "apps/backend/internal/orchestrator/workflow_wait_short_deadline_test.go",
    "apps/backend/internal/orchestrator/workflow_wait_review_test.go",
    "apps/backend/internal/orchestrator/workflow_wait_test.go",
    "apps/backend/internal/persistence/requiredstores/catalog.go",
    "apps/backend/internal/persistence/storeconformance/adapters.go",
    "apps/backend/internal/persistence/storeconformance/suite_test.go",
    "apps/backend/internal/persistence/storeconformance/testdata/upgrades/v0.93.0/manifest.json",
    "apps/backend/internal/persistence/storeconformance/upgrade_test.go",
    "apps/backend/internal/sysprompt/sysprompt.go",
    "apps/backend/internal/task/models/workflow_verification.go",
    "apps/backend/internal/task/models/workflow_wait.go",
    "apps/backend/internal/task/repository/sqlite/base_migrations.go",
    "apps/backend/internal/task/repository/sqlite/base_schema.go",
    "apps/backend/internal/task/repository/sqlite/session.go",
    "apps/backend/internal/task/repository/sqlite/step_completion_entry.go",
    "apps/backend/internal/task/repository/sqlite/workflow_wait.go",
    "apps/backend/internal/task/repository/sqlite/workflow_wait_dispatch.go",
    "apps/backend/internal/task/repository/sqlite/workflow_wait_evaluation.go",
    "apps/backend/internal/task/repository/sqlite/workflow_wait_fairness_test.go",
    "apps/backend/internal/task/repository/sqlite/workflow_wait_postgres_test.go",
    "apps/backend/internal/task/repository/sqlite/workflow_wait_projection_test.go",
    "apps/backend/internal/task/repository/sqlite/workflow_wait_sources.go",
    "apps/backend/internal/task/repository/sqlite/workflow_wait_test.go",
    "apps/backend/internal/task/service/completion_gates.go",
    "apps/backend/internal/task/statussummary/model.go",
    "apps/backend/internal/task/statussummary/projector.go",
    "apps/backend/internal/task/statussummary/workflow_completion_wait_test.go"
  ],
  "scenarios": [
    {
      "id": "wait-1",
      "ac": [
        "AC-TASKS-STEP-AUTHORITY-006.1"
      ],
      "owner": "06-wait",
      "setup": "Idle and busy sessions with CI, reviewer response or authenticated external subscriptions",
      "action": "Yield, disconnect, restart around event and enqueue, replay and expire a silent source",
      "expected": "No inference during unchanged waits. Resume the intended session once with compact evidence or timeout. Never complete the step",
      "check": "Go race test TestWorkflowWait/wait-1. Inspect independent readback and side-effect counts with the Verification command. Use discover and returned handles only. Test stale scope, retry and rediscovery. Run the 75-minute CI schedule with duplicates and restart from the continuity design. Assert zero interim turns, one eventual wake and at most 32 evaluations or 1024 HTTP calls. Exercise expiry separately.",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    }
  ]
}
```

## Verification

Use TestWorkflowWait with the scenario IDs as subtests in each listed package for its boundary. Verify every package reports the named test and applicable subcases. Zero matches or skips are evidence gaps.

Start with the failing case in `apps/backend/internal/orchestrator/workflow_wait_test.go`. Lost notification between registration and yield. Inject async bus delivery before subscribe, crash before and after queue acceptance, cancel one of two shared readers and inspect the other. Retain the failing and passing output, observed effects and exact input hashes under the [evidence rules](plan.md#evidence-and-resume). This order verifies a nonvisual service boundary.

```bash
set -e
test -n "$KANDEV_TEST_POSTGRES_DSN"
(cd apps/backend && go test -trimpath -tags fts5 -p 1 -race -count=1 -v ./internal/orchestrator ./internal/mcp/server -run '^(TestWorkflowWait(Budget)?|TestWorkflowVerificationWait)$')
(cd apps/backend && go test -trimpath -tags fts5 -p 1 -race -count=1 -v ./internal/orchestrator ./internal/mcp/handlers ./internal/task/repository/sqlite ./internal/task/statussummary -run '^(TestWorkflowWaitFairness|TestWorkflowReviewerReplyWait|TestWorkflowWaitTrustedVerification(Source|RegistrationAfterVerificationSettles)|TestWorkflowWait((Process|Verification)RegistrationRetriesPendingTerminalHint|PendingRetriesSettleExhaustedBudget)|TestGetCurrentWorkflowWaitForTaskProjectsOnlyPrimaryRecipient|TestWorkflowCompletionSummaryFromWait)$')
(cd apps/backend && go test -trimpath -tags fts5 -p 1 -race -count=1 -v ./internal/backendapp -run '^TestWorkflowCompletionPublicTools$/^public-wait-verification')
```

## Files likely touched

- `apps/backend/internal/mcp/server/server.go`
- `apps/backend/internal/mcp/server/handlers.go`
- `apps/backend/internal/mcp/handlers/handlers.go`
- `apps/backend/internal/orchestrator/messagequeue/service.go`
- `apps/backend/internal/orchestrator/messagequeue/repository_sqlite.go`
- `apps/backend/internal/orchestrator/messagequeue/external_queue_receipt_test.go`
- `apps/backend/internal/orchestrator/queue_idle_drain.go`
- `apps/backend/internal/orchestrator/restart_restore_queue.go`
- `apps/backend/internal/orchestrator/workflow_wait.go`
- `apps/backend/internal/task/repository/sqlite/base_migrations.go`
- `apps/backend/internal/task/repository/sqlite/workflow_wait.go`
- `apps/backend/internal/github/poller.go`
- `apps/backend/internal/orchestrator/workflow_wait_test.go`

- `apps/backend/internal/task/repository/sqlite/base_schema.go`
- `apps/backend/internal/sysprompt/sysprompt.go`
- `apps/backend/internal/task/statussummary/model.go`
- `apps/backend/internal/task/statussummary/projector.go`
- `apps/backend/internal/orchestrator/event_handlers_workflow.go`
- `apps/backend/internal/orchestrator/event_handlers_agent.go`
- `apps/backend/internal/mcp/server/workflow_wait.go`
- `apps/backend/internal/mcp/server/workflow_wait_test.go`

Additional source, fixture and verification inputs

- `apps/backend/internal/mcp/server/tool_argument_validation.go`
- `apps/backend/internal/mcp/handlers/task_change_request.go`
- `apps/backend/internal/orchestrator/completion_verification.go`
- `apps/backend/internal/github/rate_coordinator.go`
- `apps/backend/internal/orchestrator/workflow_wait_budget_test.go`
- `apps/backend/config/prompts/kandev-context.md`
- `apps/backend/internal/backendapp/helpers.go`
- `apps/backend/internal/github/workflow_wait.go`
- `apps/backend/internal/github/workflow_wait_test.go`
- `apps/backend/internal/mcp/handlers/task_pr_enrich.go`
- `apps/backend/internal/mcp/handlers/workflow_wait.go`
- `apps/backend/internal/mcp/handlers/workflow_wait_test.go`
- `apps/backend/internal/orchestrator/event_handlers_clarification.go`
- `apps/backend/internal/orchestrator/service.go`
- `apps/backend/internal/persistence/requiredstores/catalog.go`
- `apps/backend/internal/persistence/storeconformance/adapters.go`
- `apps/backend/internal/persistence/storeconformance/suite_test.go`
- `apps/backend/internal/persistence/storeconformance/upgrade_test.go`
- `apps/backend/internal/persistence/storeconformance/testdata/upgrades/v0.93.0/manifest.json`
- `apps/backend/internal/task/repository/sqlite/session.go`
- `apps/backend/internal/task/repository/sqlite/step_completion_entry.go`
- `apps/backend/internal/task/repository/sqlite/workflow_wait_postgres_test.go`
- `apps/backend/internal/task/repository/sqlite/workflow_wait_dispatch.go`
- `apps/backend/internal/task/repository/sqlite/workflow_wait_sources.go`

## Dependencies

Start after 01-owner. Finish after 04-commit supplies the shared workflow_completion projection.

## Risks

Lost notification between registration and yield. Inject async bus delivery before subscribe, crash before and after queue acceptance, cancel one of two shared readers and inspect the other.

## Parallelism

sequential

## Inputs

[Requirements](../../specs/tasks/requirements/workflow-completion.md), linked design, [plan](plan.md) and the scenario input list. Reconcile actual touched paths before verification.

## Results
### Attempts — 2026-12-22

- The first focused regression run exposed two defects: expired source rediscovery could return no rotated handle, and an unavailable queue admission left a dispatch lease stuck. Log: `/root/.cache/kdev-control/runs/workflow-completion/wait-implementation-attempt4.log`, SHA-256 `ddbb2d01fd700ffd99f2f58781a96e6bd92cb5921a4ba5177b8afc9b27b622c6`.
- The first store-conformance run failed because the historical v0.93.0 fixture manifest omitted the workflow wait tables. Added both tables to the fixture manifest, then reran the focused migration and full suite. Failed log: `/root/.cache/kdev-control/runs/workflow-completion/storeconformance-attempt2-20261222.json`, SHA-256 `0557268031cb968a98c19e5d09bced4bdcdd747f638ffbae099ac3fb71c7b977`.
- After implementation, lint-driven refactors and refreshed predecessor inputs, the exact wait race selector and boundary selector passed. The full persistence conformance suite passed 642 cases with 0 failures and 0 skips. SQL guard passed. Changed-package lint passed in three groups, each with 0 issues; together they cover all 12 changed packages. Task06 has no rendered surface.

```json
[
  {
    "id": "wait-1",
    "attempt": 1,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + current dirty worktree; digest binds declared order 06 inputs",
    "digest": "d9a934dab029c5e7469db0f8d218ac4adc05987cc502e58f2ab3e0eac7516f1d",
    "command": "KANDEV_TEST_POSTGRES_DSN=<isolated PostgreSQL DSN> go -C apps/backend test -trimpath -tags fts5 -p 1 -race -count=1 -v ./internal/orchestrator ./internal/mcp/server -run '^TestWorkflowWait(Budget)?$'",
    "observed": "The orchestrator wait and budget tests passed across legacy and engine auto-advance, explicit-signal, settled-before-callback and relay-registration cases. The boundary selector passed across MCP handlers, GitHub polling, SQLite and PostgreSQL. Full store conformance passed 642 tests, 0 failures and 0 skips. SQL guard and all three changed-package lint groups passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/task06-focused-20261222-attempt4.log",
      "/root/.cache/kdev-control/runs/workflow-completion/task06-boundaries-20261222-attempt4.log",
      "/root/.cache/kdev-control/runs/workflow-completion/storeconformance-final-20261222-attempt2.json",
      "/root/.cache/kdev-control/runs/workflow-completion/task06-sqlguard-20261222-attempt1.log",
      "/root/.cache/kdev-control/runs/workflow-completion/task06-go-lint-focused-20261222-attempt1.log",
      "/root/.cache/kdev-control/runs/workflow-completion/task06-go-lint-support-20261222-attempt1.log",
      "/root/.cache/kdev-control/runs/workflow-completion/task06-go-lint-infra-20261222-attempt1.log"
    ],
    "verdict": "pass",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/task06-focused-20261222-attempt4.log": "c790105e3677fae65674bc88e81f2c88d94630707ca9224d5a51e48e324abd60",
      "/root/.cache/kdev-control/runs/workflow-completion/task06-boundaries-20261222-attempt4.log": "72d8127a1bdd67a61101724aa1f5c2bfa6c5b28089e6e84e5ed088175b2a769e",
      "/root/.cache/kdev-control/runs/workflow-completion/storeconformance-final-20261222-attempt2.json": "3296118c97ed8796c51a84a08ddfdef38cb5c5d948a2839227a05cbc5bcb1e89",
      "/root/.cache/kdev-control/runs/workflow-completion/task06-sqlguard-20261222-attempt1.log": "f27347b95bc0d6ec27d671993850e9b88f4ca0ca960253b63717e6413904aaff",
      "/root/.cache/kdev-control/runs/workflow-completion/task06-go-lint-focused-20261222-attempt1.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/workflow-completion/task06-go-lint-support-20261222-attempt1.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/workflow-completion/task06-go-lint-infra-20261222-attempt1.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "resolution": "Rotated expired source references through the repository upsert result, released dispatch leases after failed admission, honored retry timestamps, and repaired historical schema fixture expectations. Refreshed orders 01, 02 and 04 after shared wait changes."
  },
  {
    "id": "wait-1",
    "attempt": 2,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + dirty worktree; digest binds declared order inputs",
    "digest": "9bdf5ebaac76b3d8945d09a3caff42037ba1fc08ec6d081d538b1cbbf952cb20",
    "command": "PostgreSQL-enabled orchestrator and MCP server TestWorkflowWait/TestWorkflowWaitBudget race selector from Verification",
    "observed": "The orchestrator and MCP server packages reported TestWorkflowWait/wait-1 and TestWorkflowWaitBudget/wait-1 passing under race with PostgreSQL enabled, including 75-minute budget, registration, settled-callback and invocation cases.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/order06-wait-final.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/order06-wait-final.log": "5036c7c195bbf5cf45f9dab8d6a06270f07272a09178985c1d4508d88b4fd10c"
    },
    "verdict": "pass",
    "resolution": "Refreshed current evidence after shared workflow changes and expanded declared inputs; reran the exact selectors and UI capture/review suites against the current digest."
  },
  {
    "id": "wait-1",
    "attempt": 3,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + dirty worktree; lint-only refactor inputs",
    "digest": "f0bf087a718fe7350fea25d6ffaeee57e18bc1fdb6fbf3865bfa90692a96338b",
    "command": "PostgreSQL-enabled orchestrator and MCP server TestWorkflowWait/TestWorkflowWaitBudget race selector from Verification",
    "observed": "After the lint-only refactor of shared workflow code, the exact PostgreSQL-enabled orchestrator and MCP server TestWorkflowWait/TestWorkflowWaitBudget race selector passed against the current declared inputs.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/lintfix-order06-wait.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/lintfix-order06-wait.log": "b714cc3e7ec78257a70c88380de88d5d41b5f9782028476473b9b581c481258c"
    },
    "verdict": "pass",
    "resolution": "Refreshed proof after lint-only refactors to shared workflow code and declaration of split source inputs; reran the exact affected selector against the current digest."
  },
  {
    "id": "wait-1",
    "attempt": 4,
    "revision": "302488ec8452fd69552f4a8371ce4420ef1eb28e + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "71ab5fd1ef24c9ba3e6341beaa399ffcf7c8cf48da3bd24a7bb67b7ccf10c0e5",
    "command": "PostgreSQL-enabled TestWorkflowWait/TestWorkflowWaitBudget race selector and reviewer-reply/projection boundary selector from Verification",
    "observed": "The PostgreSQL-enabled orchestrator and MCP server wait/budget race selector passed, and the new reviewer-reply wait, trusted-verification unsupported, primary-recipient wait projection and completion-summary-from-wait tests passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/order06-wait.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/go-lint-changed.log"
    ],
    "verdict": "pass",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/go-lint-changed.log": "adfe48507b04540ba98b3dad852ff8833f36d41ca5b5c4013142e4f5c0633352",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/order06-wait.log": "b5caefe113712dfb0d12eab76597b98ff1923f83268cb94f42ad94c173de5db0"
    },
    "resolution": "Corrected the PR #6088 review findings and refreshed affected proof and declarations against the current digest."
  },
  {
    "id": "wait-1",
    "attempt": 5,
    "revision": "95da7284f085939c0bef952fe1e8cdd8b8ecfe26 + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "84ef477e61cf2ff248b5f000f0d56a9b2e261d82e8525b78f3b95a6c7c64c2e9",
    "command": "PostgreSQL-enabled TestWorkflowWait/TestWorkflowWaitBudget/TestWorkflowVerificationWait race selectors, reviewer-reply/trusted-verification/projection boundary selectors, public wait verification tools and changed-package lint from Verification",
    "observed": "TestWorkflowWait, TestWorkflowWaitBudget, TestWorkflowVerificationWait, reviewer-reply/trusted-verification/projection selectors and public verification discover/register/wake/restart/settled flows passed under race; registration reads charged budget without consuming the event slot and Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order06-wait.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Corrected the PR #6088 review findings and refreshed the affected selector, captures and declarations against the current digest.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/go-lint-changed.log": "adfe48507b04540ba98b3dad852ff8833f36d41ca5b5c4013142e4f5c0633352",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order06-wait.log": "3a055ee0ba2fcf9d98cd81ee3c7a72689fa2a38b3f04b812b97fee458e5642f0"
    }
  },
  {
    "id": "wait-1",
    "attempt": 6,
    "revision": "95da7284f085939c0bef952fe1e8cdd8b8ecfe26 + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "781ef5b1e4860d136af2428a68ffa301731e6d935835719c22b3aa2e29408cc4",
    "command": "PostgreSQL-enabled TestWorkflowWait/TestWorkflowWaitBudget/TestWorkflowVerificationWait race selectors, reviewer-reply/trusted-verification/projection boundary selectors, public wait verification tools and changed-package lint from Verification",
    "observed": "After splitting wait payload helpers without behavior changes, the wait/budget/verification race selectors, handler/projection tests and public verification tool flows passed again; Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order06-wait.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Refactored the flagged complex helper functions without behavior changes and reran the affected verification selectors and lint against the current digest.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/go-lint-changed.log": "adfe48507b04540ba98b3dad852ff8833f36d41ca5b5c4013142e4f5c0633352",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order06-wait.log": "865255abd17474ac293c10cf4e374fb279513bc23af8812a7699d37d0ef31c6c"
    }
  },
  {
    "id": "wait-1",
    "attempt": 7,
    "revision": "6719951ac2e4a916f2eb515fc600fad593cc9bb7 + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "d6ad2fa81e6817e5b321e1b5c733353472114b1e3173865c05a3d1fb1b1c97f5",
    "command": "PostgreSQL-enabled wait/budget/verification race selectors, repository fairness and public verification tool selector from Verification",
    "observed": "TestWorkflowWait, WaitBudget, VerificationWait, WaitFairness and handler/statussummary/public verification selectors passed under race. Short-deadline scheduled recovery preserves the event slot and wakes once with actual exit/verification results; event evaluations advance next_attempt_at; >128 mixed waits page fairly with task-scoped event lookup and no duplicate wakes; Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r3/order06-wait.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r3/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Corrected the three PR #6088 regressions and refreshed the affected selector, capture and declaration evidence for the current digest.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r3/go-lint-changed.log": "adfe48507b04540ba98b3dad852ff8833f36d41ca5b5c4013142e4f5c0633352",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r3/order06-wait.log": "98b49fc4871624f85188dd988ec94829626ba32e91818ff2d5765ae812452030"
    }
  },
  {
    "id": "wait-1",
    "attempt": 8,
    "revision": "408e0fd97fe9cfd63e7d18af7832c6b5d40c3468 + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "5c618e9e9235f8e3ab39faef75e02550f697addf5dc86671ed65273ed44d39d9",
    "command": "PostgreSQL-enabled wait/budget/verification race selectors, repository fairness and public verification tool selector from Verification",
    "observed": "TestWorkflowWait, WaitBudget, VerificationWait, WaitFairness and handler/statussummary/public verification selectors passed under race. Restart reconciliation reserves event capacity with a bounded restart counter and rechecks pending terminal hints after lease collisions; short-deadline startup, scheduled and in-flight tests wake once with actual exit/verification results; >128 mixed waits page fairly with no duplicate wakes; Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r4/order06-wait.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r4/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Corrected the PR #6088 first-PUT navigation guard and startup/lease terminal recovery follow-ups and refreshed affected evidence.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r4/go-lint-changed.log": "adfe48507b04540ba98b3dad852ff8833f36d41ca5b5c4013142e4f5c0633352",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r4/order06-wait.log": "17007dc68ed16565c0924e896a9b915b85a8c991eccef97d482f150b650201a5"
    }
  },
  {
    "id": "wait-1",
    "attempt": 9,
    "revision": "4faa8a3f431d80a0b2662a812baa31a8ceb172a7 + PR #6088 round-5 review correction worktree; digest binds declared order inputs",
    "digest": "7c6e313cf8b6dbb6b65c270b35859c21a8d446183d484a850b87bba1032f0c7f",
    "command": "PostgreSQL-enabled wait/budget/verification race selectors, repository fairness and public verification tool selector from Verification",
    "observed": "TestWorkflowWait, WaitBudget, VerificationWait, WaitFairness, reviewer reply, MCP pending registration retries and public verification tool selectors passed under race. Final evaluation capacity is reserved for terminal event refreshes; running probes and restarts coalesce through last_probe_at without consuming the event slot; replayed or unchanged events release that slot; pending terminal hints survive registration lease release and competing lease-release races for both process and verification; Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r5/order06-wait.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r5/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Corrected the PR #6088 terminal-slot and repeated-restart capacity review findings and refreshed affected backend evidence while reusing unchanged UI proof.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r5/go-lint-changed.log": "adfe48507b04540ba98b3dad852ff8833f36d41ca5b5c4013142e4f5c0633352",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r5/order06-wait.log": "d3bd4a4dd113ef6746c0d152299dc6bd13630fc04587dcf675dbef7d931ff86e"
    }
  },
  {
    "id": "wait-1",
    "attempt": 10,
    "revision": "4a2cda1bc44c + PR #6088 round-6 review correction worktree; digest binds declared order inputs",
    "digest": "30705fb54dc4111b1b68d428e6a410be55c21c0f0e53b0d7f8caafb126334591",
    "command": "PostgreSQL-enabled wait/budget/verification race selectors, repository fairness, MCP retry settlement and public verification tool selector from Verification",
    "observed": "TestWorkflowWait, WaitBudget, VerificationWait, WaitFairness, reviewer reply, MCP pending-retry budget-exhaustion settlement and public verification tool selectors passed under race. Verification and process event hints now authoritatively precheck durable source revision/identity before claiming terminal capacity: unchanged verification replays and stale process terminal hints coalesce without spending evaluations or waking, while genuine verified/exit changes still claim the terminal evaluation and dispatch once with the actual result; continuous and restarted duplicate bursts with registration charged deliver verified once; pending retries check exhaustion before acquired and settle observation_budget_exhausted consistently; versioned criterion cursor bursts coalesce before reads; Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r6/order06-wait.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r6/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Coalesced stale and duplicate verification/process observations before terminal budget spend, retained authoritative revalidation and bounded capacity, settled pending retries consistently, and refreshed affected evidence.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r6/go-lint-changed.log": "adfe48507b04540ba98b3dad852ff8833f36d41ca5b5c4013142e4f5c0633352",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r6/order06-wait.log": "3079d70da2bdc12de7a0772b7df2348f61a81e3567698a711a360b34ac71ba33"
    }
  },
  {
    "id": "wait-1",
    "attempt": 11,
    "revision": "65ef15d2a564 + PR #6088 round-7 review correction worktree; digest binds declared order inputs",
    "digest": "0ad3952f80cfdcfa7ee7d60b62ac191859d78df988dbb5d6cf2ffccb587fa5e0",
    "command": "PostgreSQL-enabled wait/budget/verification race selectors, repository fairness, MCP retry settlement and public verification tool selector from Verification",
    "observed": "TestWorkflowWait, WaitBudget, VerificationWait, WaitFairness, reviewer reply, MCP pending-retry settlement and public verification tool selectors passed under race. Durable hint_key/hint_attempts/hint_at coalesces verification and process hints before any I/O, including transient errors and restart replay, while preserving a pending authoritative refresh via next_attempt_at. Unversioned verification bursts are bounded by actual gate-call counters; continuous, concurrent and restarted healthy/transient bursts recover to deliver the verified result once after the source changes; versioned criterion-cursor duplicates coalesce before reads; Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r7/order06-wait.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r7/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Bounded and durably coalesced hint prechecks before I/O, including transient errors and restart replay, preserved pending authoritative refresh and actual terminal delivery, and refreshed affected evidence.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r7/go-lint-changed.log": "adfe48507b04540ba98b3dad852ff8833f36d41ca5b5c4013142e4f5c0633352",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r7/order06-wait.log": "6af7d217574b3895d4618191d3d937146959a2bd5fb3f0d588d6e0047ae9a98f"
    }
  },
  {
    "id": "wait-1",
    "attempt": 12,
    "revision": "622f625a8d7f + PR #6088 merge and review fixup worktree; digest binds declared order inputs",
    "digest": "521176209d615a9c373921a10eb464e3297b7713fa0d238a4aaf0a7b2618e6fe",
    "command": "PostgreSQL-enabled wait/budget/verification race selectors, repository fairness, MCP retry settlement and public verification tool selector from Verification",
    "observed": "TestWorkflowWait, WaitBudget, VerificationWait, WaitFairness, reviewer reply, MCP pending-retry settlement and public verification selectors passed under race. Pending terminal refresh spends the reserved final evaluation after actual startup, registration-plus-running probe, replay or no new hint and delivers the actual verified result once; hint prechecks remain durably coalesced; an expired verification wait now reports deadline expiry instead of claiming submitted evidence. Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order06-wait.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Resolved the base merge conflict, preserved pending terminal-refresh and stable hint fixes, and corrected the seven PR #6088 review findings with refreshed evidence.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/go-lint-changed.log": "adfe48507b04540ba98b3dad852ff8833f36d41ca5b5c4013142e4f5c0633352",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order06-wait.log": "d8dde3bf56ba8c1d31582de0f82faab75052c6cace3b915e481ad6696b803824"
    }
  },
  {
    "id": "wait-1",
    "attempt": 13,
    "revision": "85f33efb7d65 + PR #6088 interleaved duplicate-tick fix worktree; digest binds declared order inputs",
    "digest": "90f7dca3f1e0791354336d1a46c728687c646bcfd867e0d0f3fcf4dc60df6e30",
    "command": "PostgreSQL-enabled wait/budget/verification race selectors, repository fairness, MCP retry settlement and public verification tool selector from Verification",
    "observed": "TestWorkflowWait, WaitBudget, VerificationWait, WaitFairness, reviewer reply, MCP retry settlement and public verification selectors passed under race. Duplicate same-key verification hints after an unchanged read no longer set pending_terminal_refresh or spend the reserved evaluation on an ordinary tick; interleaved continuous/restart cases deliver the verified result after the fresh cursor. Failed/in-flight observations still preserve pending retry, transient restart retry, no-new-hint recovery and duplicate wake bounds; prechecked verified results survive exhausted budget. Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order06-wait.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/go-lint-interleave.log"
    ],
    "verdict": "pass",
    "resolution": "Differentiated duplicate unchanged hints from failed/in-flight observations so duplicate ticks preserve reserved terminal capacity while fresh terminal results still dispatch.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/go-lint-interleave.log": "d400795f616c43023d2dbd1f0e4ca3c972ed1ca6b49f28dbf54d4dcb042644af",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order06-wait.log": "794ed5e42a52131fe4e34152b22e4ccc0bdc9ec2ea5b1d3212e89822670ac5bf"
    }
  },
  {
    "id": "wait-1",
    "attempt": 14,
    "revision": "6aa008cf68f6 + dirty worktree; R9 focused verification",
    "digest": "f791ec2bfbe1a5be495181b96ce85acec1c0bf095957556b45c33086e89f84d0",
    "command": "PostgreSQL-enabled wait, budget, verification, fairness and retry-settlement race selectors from Verification",
    "observed": "Wait, wait-budget, verification, fairness, trusted source, registration retry settlement, exhausted-budget and duplicate-hint recovery selectors passed under race with PostgreSQL; changed-Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/remaining-backend-scenarios-race.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Refreshed wait evidence against the current owner, provider and retry-settlement inputs.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/remaining-backend-scenarios-race.log": "f9023d3170dec58877db98578007d8a1db0ce9b52fe163be31bc2b1ae04c12a8",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/go-lint-changed.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    }
  },
  {
    "id": "wait-1",
    "attempt": 15,
    "revision": "135bcdae76e7ada616600f7cc9a94ff63d3a1b41",
    "digest": "3d69e5a7dbfec33197078bbcfdcc1bb775805280ba6f252effdae6694df085ed",
    "command": "Verification Go race selectors, local PostgreSQL and changed-Go lint. Reused unaffected packages from the rebased parent.",
    "observed": "Wait registration, fallback budget, fairness, trusted verification and public tools passed, including the independent duplicate-terminal replay.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race-remaining.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-race.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-lint.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/regressions.log"
    ],
    "verdict": "pass",
    "resolution": "Rechecked against main 4efb6ccd6a16.",
    "sha256": {
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race.log": "98fb9a0cc4b137b805d761a9c05ba47cb65800025ced8797b7b469d936c91eff",
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race-remaining.log": "b667a4940cacb414088624b19394757fe22d29878ef8bd910d23d602d9feff26",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-race.log": "b860546bc2e880ec396ed74eb562aaa9210f613e080a020d16e7bf7f4c86947a",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/pr6088-rebase/regressions.log": "e78f2ca9088c77f319bb524aa901f46922cf523eee4b46a7e014ef680c96af0c"
    }
  },
  {
    "id": "wait-1",
    "attempt": 16,
    "revision": "ea6256e615e7427c4342c82f1efcd7750bb783bb plus text-only plan evidence",
    "digest": "b2f4d7dee3cdb6ae6292ee889ed094df47790fbab4f7813764b172652c06825b",
    "command": "Verification Go race selectors, local PostgreSQL and changed-Go lint. Reused unaffected packages from the rebased parent. Current scoped Go verification on the rebased tree.",
    "observed": "Wait registration, fallback budget, fairness, trusted verification and public tools passed, including the independent duplicate-terminal replay.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race-remaining.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-race.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-lint.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/regressions.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/backend-race.log"
    ],
    "verdict": "pass",
    "resolution": "Rebased onto main 1b4e00dfac3a. Reused matching proof for unchanged contracts, and checked the affected paths on the rebased tree.",
    "sha256": {
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race.log": "98fb9a0cc4b137b805d761a9c05ba47cb65800025ced8797b7b469d936c91eff",
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race-remaining.log": "b667a4940cacb414088624b19394757fe22d29878ef8bd910d23d602d9feff26",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-race.log": "b860546bc2e880ec396ed74eb562aaa9210f613e080a020d16e7bf7f4c86947a",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/pr6088-rebase/regressions.log": "e78f2ca9088c77f319bb524aa901f46922cf523eee4b46a7e014ef680c96af0c",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/backend-race.log": "86246e44691cfcfe4f9b7387b29da941e470d37dc466535ad955799691fd5aa5"
    }
  },
  {
    "id": "wait-1",
    "attempt": 17,
    "revision": "e91053be7f51 + starter and editor changes",
    "digest": "9ee29ae8c6664deac40ce47da8216ffd3b78f51eaa3f910109c6db75d3e7fd9b",
    "command": "Reused e91053be7f51 evidence for unchanged behavior.",
    "observed": "Wait registration, fallback budget, fairness, trusted verification and public tools passed, including the independent duplicate-terminal replay.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race-remaining.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-race.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-lint.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/regressions.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/backend-race.log"
    ],
    "verdict": "pass",
    "resolution": "Retained prior proof for unchanged contracts. Scope of this follow-up is the editor and four built-in templates.",
    "sha256": {
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race.log": "98fb9a0cc4b137b805d761a9c05ba47cb65800025ced8797b7b469d936c91eff",
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race-remaining.log": "b667a4940cacb414088624b19394757fe22d29878ef8bd910d23d602d9feff26",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-race.log": "b860546bc2e880ec396ed74eb562aaa9210f613e080a020d16e7bf7f4c86947a",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/pr6088-rebase/regressions.log": "e78f2ca9088c77f319bb524aa901f46922cf523eee4b46a7e014ef680c96af0c",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/backend-race.log": "86246e44691cfcfe4f9b7387b29da941e470d37dc466535ad955799691fd5aa5"
    }
  },
  {
    "id": "wait-1",
    "attempt": 18,
    "revision": "3b04b4b9843a716261c0c3e08e03c5efb4eeb5cc plus text-only plan evidence",
    "digest": "e8605e271c97f1d647639120c6feac935a5903e7c09e96dbad600d9c78ecb570",
    "command": "Focused workflow engine and provider checks on the rebased tree. See the attached logs.",
    "observed": "Wait registration, fallback budget, fairness, trusted verification and public tools passed, including the independent duplicate-terminal replay.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race-remaining.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-race.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-lint.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/regressions.log",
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
      "/root/.cache/kdev-control/runs/pr6088-rebase/regressions.log": "e78f2ca9088c77f319bb524aa901f46922cf523eee4b46a7e014ef680c96af0c",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/backend-race.log": "86246e44691cfcfe4f9b7387b29da941e470d37dc466535ad955799691fd5aa5",
      "/root/.cache/kdev-control/runs/pr6088-final-rebase/engine.log": "dfeb9cb5c3e24fd56f6a96832b7bcdc102e555fc25ab8cfd1875e74e0b322038"
    }
  }
]
```
