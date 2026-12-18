---
id: "04-review"
specification_version: 1
title: "Review a specific worker revision"
status: in_progress
wave: 4
depends_on: ["03-policy"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PROJECTS-WORKERS-001
acceptance_criteria:
  - AC-PROJECTS-WORKERS-001.4
system_design:
  - ../../specs/projects/system-design/worker-lifecycle.md
---

# Task 04: Review a specific worker revision

## Summary

Worker creation and review covers create, race, ordinary, ineligible. Verify each case independently.

## In scope

Display auto_archive at creation and read-only thereafter. Guard operator
chat and MCP revisions with generation checks. Persist acceptance together
with the history item. Keep automatic cleanup disabled until Task 05.
Test ordinary manual archive and cancellation-to-revision recovery.

## Out of scope

Changes to ordinary task lifecycle or Office policy.

## Acceptance

- AC-PROJECTS-WORKERS-001.4 requires the following outcome. Only current successful revision accepted, same history retained, ordinary worker remains available.

## ASCII UI preview

[Full preview](plan.md#ascii-ui-preview) for AC-PROJECTS-WORKERS-001.4

```text
UI-04 Worker creation and review
Desktop  [New worker | [ ] Archive automatically after acceptance]
Phone    [Back | New worker] fixed
         [[ ] Archive automatically after acceptance] scroll
         [Create worker] fixed
Detail: Revision 2 | Request changes | Accept
Accepted (manual): Request changes | Archive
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
    "apps/backend/internal/projects/handlers.go",
    "apps/backend/internal/projects/review.go",
    "apps/backend/internal/projects/store.go",
    "apps/backend/internal/mcp/handlers/project_handlers.go",
    "apps/backend/internal/orchestrator/messagequeue/service.go",
    "apps/backend/internal/task/repository/sqlite/base_migrations.go",
    "apps/backend/internal/projects/model.go",
    "apps/backend/internal/projects/review_test.go",
    "apps/web/components/agent-projects/worker-review.tsx",
    "apps/web/components/agent-projects/worker-create.tsx",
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
    "apps/web/src/locales/zh-tw/projects.json"
  ],
  "scenarios": [
    {
      "id": "review-create",
      "ac": [
        "AC-PROJECTS-WORKERS-001.4"
      ],
      "owner": "04-review",
      "setup": "new worker form",
      "action": "leave default then create second opted-in worker",
      "expected": "first off and second on, both immutable",
      "check": "TestProjectReviewCreate and Playwright review-create",
      "surfaces": [
        "desktop/review-create",
        "phone/review-create"
      ]
    },
    {
      "id": "review-race",
      "ac": [
        "AC-PROJECTS-WORKERS-001.4"
      ],
      "owner": "04-review",
      "setup": "revision one ready",
      "action": "queue changes then accept old ID",
      "expected": "generation advances on admission and stale acceptance fails",
      "check": "TestProjectReviewRace and Playwright review-race",
      "surfaces": [
        "desktop/review-race",
        "phone/review-race"
      ]
    },
    {
      "id": "review-ordinary",
      "ac": [
        "AC-PROJECTS-WORKERS-001.4"
      ],
      "owner": "04-review",
      "setup": "non-opted worker",
      "action": "accept revision two then revise again",
      "expected": "one retained handoff and same worker history",
      "check": "TestProjectReviewOrdinary and Playwright review-ordinary",
      "surfaces": [
        "desktop/review-ordinary",
        "phone/review-ordinary"
      ]
    },
    {
      "id": "review-ineligible",
      "ac": [
        "AC-PROJECTS-WORKERS-001.4"
      ],
      "owner": "04-review",
      "setup": "failed, blocked, cancelled or orphaned worker",
      "action": "attempt acceptance",
      "expected": "no handoff or archive",
      "check": "TestProjectReviewIneligible and Playwright review-ineligible",
      "surfaces": [
        "desktop/review-ineligible",
        "phone/review-ineligible"
      ]
    }
  ]
}
```

## Verification

- AC-PROJECTS-WORKERS-001.4 `review-create` with new worker form. Leave default then create second opted-in worker. Expect first off and second on, both immutable. Verify via TestProjectReviewCreate and Playwright review-create.
- AC-PROJECTS-WORKERS-001.4 `review-race` with revision one ready. Queue changes then accept old id. Expect generation advances on admission and stale acceptance fails. Verify via TestProjectReviewRace and Playwright review-race.
- AC-PROJECTS-WORKERS-001.4 `review-ordinary` with non-opted worker. Accept revision two then revise again. Expect one retained handoff and same worker history. Verify via TestProjectReviewOrdinary and Playwright review-ordinary.
- AC-PROJECTS-WORKERS-001.4 `review-ineligible` with failed, blocked, cancelled or orphaned worker. Attempt acceptance. Expect no handoff or archive. Verify via TestProjectReviewIneligible and Playwright review-ineligible.

Capture before/after screenshots at 1440px and 390px for each rendered case. Record IDs, state transitions and redacted logs. Check the failure in Risks.

```bash
(cd apps/backend && go test -tags fts5 -count=1 ./internal/projects ./internal/mcp/handlers ./internal/task/repository/sqlite)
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
- `apps/backend/internal/projects/handlers.go`
- `apps/backend/internal/projects/review.go`
- `apps/backend/internal/projects/store.go`
- `apps/backend/internal/mcp/handlers/project_handlers.go`
- `apps/backend/internal/orchestrator/messagequeue/service.go`
- `apps/backend/internal/task/repository/sqlite/base_migrations.go`
- `apps/backend/internal/projects/model.go`
- `apps/backend/internal/projects/review_test.go`
- `apps/web/components/agent-projects/worker-review.tsx`
- `apps/web/components/agent-projects/worker-create.tsx`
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

## Dependencies

03-policy

## Risks

Stale acceptance retires new work. Race queued input against the old ID and inspect persisted state.

## Parallelism

`sequential`

## Inputs

[Requirements](../../specs/projects/requirements/worker-lifecycle.md) and [design](../../specs/projects/system-design/worker-lifecycle.md).
Use the PR fixture and current task queue tests.

## Results

Implemented report review, request changes, acceptance and accepted
history. Worker actions check project membership before replay. Queue
admission uses a stable request identity, then the review generation and
action receipt commit together before draining. The desktop test reopened
the accepted revision from history. The phone test requested changes,
received generation two on the same worker and accepted its report.
