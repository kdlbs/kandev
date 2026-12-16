---
id: "02-reports"
specification_version: 1
title: "Deliver worker reports and questions"
status: in_progress
wave: 2
depends_on: ["01-restore"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PROJECTS-WORKERS-001
acceptance_criteria:
  - AC-PROJECTS-WORKERS-001.2
system_design:
  - ../../specs/projects/system-design/worker-lifecycle.md
---

# Task 02: Deliver worker reports and questions

## Summary

Coordinator inbox covers delivery, replay, manual, restart, barrier, foreign. Verify each case independently.

## In scope

Reconcile docs/specs/projects/README.md (byte-identical at 7e976eb88eac),
docs/specs/projects/requirements/agent-projects.md and
docs/specs/projects/system-design/agent-projects.md with the two
worker-lifecycle.md files. Agent Projects owns membership and passive
completion. Worker lifecycle owns explicit reporting and acceptance.
Preserve requirements/context-knowledge.md and system-design/context-knowledge.md
under that same system. Record the superseding scope in
docs/plans/agent-projects/plan.md and docs/plans/agent-project-context-knowledge/plan.md
without treating historical QA as current evidence.

Admit a verified scoped worker separately from the Autopilot branch.
Bind reply_to_question_id to message_agent_project_worker_kandev and validate
the live waiting session. Use QueueMessageWithMetadataForSession and
DrainQueuedMessageIfAutoRun for questions and reports even when idle.
Preserve manual and clarification holds. No boot dispatch.

## Out of scope

Changes to ordinary task lifecycle or Office policy.

## Acceptance

- AC-PROJECTS-WORKERS-001.2 requires the following outcome. Ordered single deliveries, decision before CI finishes, no forced send or bypass of manual hold.

## ASCII UI preview

[Full preview](plan.md#ascii-ui-preview) for AC-PROJECTS-WORKERS-001.2

```text
UI-02 Coordinator inbox
Desktop  [Coordinator | Reports | Pending question]
Phone    [Back | Coordinator] fixed
         [Queue paused | Reports] scroll
         [Reply] fixed
Manual hold: queued. Resume: each report once.
```

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/projects/workers.go",
    "apps/backend/internal/mcp/server/project_tools.go",
    "apps/web/e2e/tests/projects/agent-projects.spec.ts",
    "apps/web/e2e/tests/projects/mobile-agent-projects.spec.ts",
    "apps/web/e2e/tests/projects/agent-projects-fixture.ts",
    "apps/backend/internal/mcp/handlers/parent_question.go",
    "apps/backend/internal/mcp/handlers/handlers.go",
    "apps/backend/internal/mcp/handlers/project_handlers.go",
    "apps/backend/internal/orchestrator/messagequeue/service.go",
    "apps/backend/internal/orchestrator/task_operations.go",
    "apps/backend/internal/orchestrator/queue_restart_no_autostart_test.go",
    "apps/backend/internal/projects/delivery.go",
    "apps/backend/internal/task/repository/sqlite/base_migrations.go",
    "apps/backend/internal/projects/model.go",
    "apps/backend/internal/projects/reports_test.go",
    "apps/web/lib/ws/handlers/tasks.ts",
    "apps/web/components/agent-projects/project-inbox.tsx",
    "apps/web/lib/state/slices/agent-projects/agent-projects-slice.ts",
    "apps/web/lib/api/domains/agent-projects-api.ts",
    "apps/web/lib/state/slices/agent-projects/agent-projects-slice.test.ts",
    "apps/web/src/locales/en/projects.json",
    "apps/web/src/locales/fr/projects.json",
    "apps/web/src/locales/ja/projects.json",
    "apps/web/src/locales/ko/projects.json",
    "apps/web/src/locales/pseudo/projects.json",
    "apps/web/src/locales/pt-pt/projects.json",
    "apps/web/src/locales/zh-cn/projects.json",
    "apps/web/src/locales/zh-hk/projects.json",
    "apps/web/src/locales/zh-tw/projects.json",
    "docs/specs/projects/README.md",
    "docs/specs/projects/requirements/agent-projects.md",
    "docs/specs/projects/requirements/context-knowledge.md",
    "docs/specs/projects/system-design/agent-projects.md",
    "docs/specs/projects/system-design/context-knowledge.md",
    "docs/plans/agent-projects/plan.md",
    "docs/plans/agent-project-context-knowledge/plan.md"
  ],
  "scenarios": [
    {
      "id": "reports-delivery",
      "ac": [
        "AC-PROJECTS-WORKERS-001.2"
      ],
      "owner": "02-reports",
      "setup": "busy CI sibling and auto-run on",
      "action": "send two distinct reports and a worker question",
      "expected": "ordered reports once and scoped answer before CI finishes",
      "check": "TestProjectReportsDelivery and Playwright reports-delivery",
      "surfaces": [
        "desktop/reports-delivery",
        "phone/reports-delivery"
      ]
    },
    {
      "id": "reports-replay",
      "ac": [
        "AC-PROJECTS-WORKERS-001.2"
      ],
      "owner": "02-reports",
      "setup": "queue admission persisted",
      "action": "repeat submission ID after a crash",
      "expected": "one receipt and one delivered message",
      "check": "TestProjectReportsReplay at service boundary",
      "surfaces": []
    },
    {
      "id": "reports-manual",
      "ac": [
        "AC-PROJECTS-WORKERS-001.2"
      ],
      "owner": "02-reports",
      "setup": "idle coordinator with auto-run off",
      "action": "send a question and a report",
      "expected": "both queued until manual processing",
      "check": "TestProjectReportsManual and Playwright reports-manual",
      "surfaces": [
        "desktop/reports-manual",
        "phone/reports-manual"
      ]
    },
    {
      "id": "reports-restart",
      "ac": [
        "AC-PROJECTS-WORKERS-001.2"
      ],
      "owner": "02-reports",
      "setup": "pending reports",
      "action": "restart backend then open coordinator",
      "expected": "no boot launch and one eligible drain on open",
      "check": "TestProjectReportsRestart and Playwright reports-restart",
      "surfaces": [
        "desktop/reports-restart",
        "phone/reports-restart"
      ]
    },
    {
      "id": "reports-barrier",
      "ac": [
        "AC-PROJECTS-WORKERS-001.2"
      ],
      "owner": "02-reports",
      "setup": "active clarification",
      "action": "send report and resolve clarification",
      "expected": "report follows answer without interrupt",
      "check": "TestProjectReportsBarrier and Playwright reports-barrier",
      "surfaces": [
        "desktop/reports-barrier",
        "phone/reports-barrier"
      ]
    },
    {
      "id": "reports-foreign",
      "ac": [
        "AC-PROJECTS-WORKERS-001.2"
      ],
      "owner": "02-reports",
      "setup": "another project question",
      "action": "reply with foreign ID",
      "expected": "deny without resuming either child",
      "check": "TestProjectReportsForeign at service boundary",
      "surfaces": []
    }
  ]
}
```

## Verification

- AC-PROJECTS-WORKERS-001.2 `reports-delivery` with busy CI sibling and auto-run on. Send two distinct reports and a worker question. Expect ordered reports once and scoped answer before CI finishes. Verify via TestProjectReportsDelivery and Playwright reports-delivery.
- AC-PROJECTS-WORKERS-001.2 `reports-replay` with queue admission persisted. Repeat submission id after a crash. Expect one receipt and one delivered message. Verify via TestProjectReportsReplay at service boundary.
- AC-PROJECTS-WORKERS-001.2 `reports-manual` with idle coordinator with auto-run off. Send a question and a report. Expect both queued until manual processing. Verify via TestProjectReportsManual and Playwright reports-manual.
- AC-PROJECTS-WORKERS-001.2 `reports-restart` with pending reports. Restart backend then open coordinator. Expect no boot launch and one eligible drain on open. Verify via TestProjectReportsRestart and Playwright reports-restart.
- AC-PROJECTS-WORKERS-001.2 `reports-barrier` with active clarification. Send report and resolve clarification. Expect report follows answer without interrupt. Verify via TestProjectReportsBarrier and Playwright reports-barrier.
- AC-PROJECTS-WORKERS-001.2 `reports-foreign` with another project question. Reply with foreign id. Expect deny without resuming either child. Verify via TestProjectReportsForeign at service boundary.

Capture before/after screenshots at 1440px and 390px for each rendered case. Record IDs, state transitions and redacted logs. Check the failure in Risks.

```bash
(cd apps/backend && go test -tags fts5 -count=1 ./internal/projects ./internal/mcp/handlers ./internal/orchestrator/messagequeue ./internal/orchestrator)
(cd apps/web && pnpm test lib/state/slices/agent-projects && pnpm lint && pnpm run typecheck && pnpm run i18n:check)
(cd apps/web && pnpm e2e:run --host --project chromium e2e/tests/projects/)
(cd apps/web && pnpm e2e:run --host --project mobile-chrome e2e/tests/projects/)
python3 scripts/list-docs.py validate && python3 scripts/lint-spec-files.py --all
```

## Files likely touched

- `apps/backend/internal/projects/workers.go`
- `apps/backend/internal/mcp/server/project_tools.go`
- `apps/web/e2e/tests/projects/agent-projects.spec.ts`
- `apps/web/e2e/tests/projects/mobile-agent-projects.spec.ts`
- `apps/web/e2e/tests/projects/agent-projects-fixture.ts`
- `apps/backend/internal/mcp/handlers/parent_question.go`
- `apps/backend/internal/mcp/handlers/handlers.go`
- `apps/backend/internal/mcp/handlers/project_handlers.go`
- `apps/backend/internal/orchestrator/messagequeue/service.go`
- `apps/backend/internal/orchestrator/task_operations.go`
- `apps/backend/internal/orchestrator/queue_restart_no_autostart_test.go`
- `apps/backend/internal/projects/delivery.go`
- `apps/backend/internal/task/repository/sqlite/base_migrations.go`
- `apps/backend/internal/projects/model.go`
- `apps/backend/internal/projects/reports_test.go`
- `apps/web/lib/ws/handlers/tasks.ts`
- `apps/web/components/agent-projects/project-inbox.tsx`
- `apps/web/lib/state/slices/agent-projects/agent-projects-slice.ts`
- `apps/web/lib/api/domains/agent-projects-api.ts`
- `apps/web/lib/state/slices/agent-projects/agent-projects-slice.test.ts`
- `apps/web/src/locales/en/projects.json`
- `apps/web/src/locales/fr/projects.json`
- `apps/web/src/locales/ja/projects.json`
- `apps/web/src/locales/ko/projects.json`
- `apps/web/src/locales/pseudo/projects.json`
- `apps/web/src/locales/pt-pt/projects.json`
- `apps/web/src/locales/zh-cn/projects.json`
- `apps/web/src/locales/zh-hk/projects.json`
- `apps/web/src/locales/zh-tw/projects.json`
- `docs/specs/projects/README.md`
- `docs/specs/projects/requirements/agent-projects.md`
- `docs/specs/projects/requirements/context-knowledge.md`
- `docs/specs/projects/system-design/agent-projects.md`
- `docs/specs/projects/system-design/context-knowledge.md`
- `docs/plans/agent-projects/plan.md`
- `docs/plans/agent-project-context-knowledge/plan.md`

## Dependencies

01-restore

## Risks

A replay after admission can duplicate the turn. Compare message IDs and actual provider submissions.

## Parallelism

`sequential`

## Inputs

[Requirements](../../specs/projects/requirements/worker-lifecycle.md) and [design](../../specs/projects/system-design/worker-lifecycle.md).
Use the PR fixture and current task queue tests.

## Results

Implemented report and question delivery through the coordinator queue.
The Projects package tests exercise replay, manual holds, restart and
explicit open. GET requests leave the queue untouched. Check the real
provider journey before marking end-to-end delivery complete.

PR review covered synchronous worker prompt callbacks and the accepted
Send Now recovery path. The Projects and orchestrator tests reproduced
the held lock and missing delivery receipt and passed after the fixes.
Autopilot requests keep their original heading and reply tool.
