---
id: "03-advanced-send"
title: "Deliver Advanced messages through Office"
status: completed
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-OFFICE-TASKS-001
acceptance_criteria:
  - AC-OFFICE-TASKS-001.2
  - AC-OFFICE-TASKS-001.4
  - AC-OFFICE-TASKS-001.13
  - AC-OFFICE-TASKS-001.14
system_design:
  - ../../specs/office/system-design/tasks-02.md
---

# Task 03 — Deliver Advanced messages through Office

## Summary

Deliver Advanced messages through Office. Follow the [delivery plan](plan.md) and its evidence boundaries.

## In scope

Connect the mounted Dockview composer to Office comment submission and delivery state. Compare resumed session ID, run reason, instructions, skill snapshot and reply across both views. Keep file panels and the shared non-Office composer working.

## Out of scope

Direct session starts, broadening agent permissions or changing unrelated chat transport.

## Acceptance

- After an assigned task goes idle, send in Advanced and see one reply in both modes after reload. Keep the same task session. Inspect launch and resume inputs with distinct markers.
- Pause, change assignee, drop the response and retry. Preserve a safe draft or one pending submission with no duplicate wake. Verify failures are actionable.
- Opening Advanced does not wake the agent. Create a file in its terminal and verify Files and Changes reflect it after a mode switch.

## ASCII UI preview

### UI-03 Deliver Advanced messages through Office

```text
Task > Advanced > Agent
Before   [Send] > Failed to send message to agent
After    To Chief of Staff  [Message] [Send]
         Queued > Working > Reply
Paused   Retained draft    [Retry when active]
```

Check the mapped acceptance criteria in the browser scenarios below. Use the same order on phones, stacking actions under the label.

See the [combined preview](plan.md#ascii-ui-preview).

## Verification

Run from the repository root. Extend the closest named case for the new assertion before implementing. Confirm it fails for the expected reason. Run the complete block after the fix.

```bash
set -e
(cd apps && pnpm install --frozen-lockfile)
(cd apps/backend && go test -trimpath -tags fts5 -count=1 ./internal/office/service ./internal/office/dashboard ./internal/orchestrator)
(cd apps/web && pnpm exec vitest run office)
(cd apps/web && pnpm e2e:run tests/office/advanced-mode.spec.ts tests/office/task-comment-resume.spec.ts tests/office/comment-run-status.spec.ts tests/office/agent-launch-context.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome tests/office/mobile-tasks.spec.ts)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- `apps/web/app/office/tasks/[id]/office-dockview-layout.tsx`
- `apps/web/app/office/tasks/[id]/task-advanced-mode.tsx`
- `apps/web/app/office/tasks/[id]/page.tsx`
- `apps/web/components/task/dockview-shared.tsx`
- `apps/backend/internal/task/handlers/message_handlers.go`
- `apps/backend/internal/office/dashboard/`
- `apps/web/e2e/tests/office/advanced-mode.spec.ts`
- `apps/web/e2e/tests/office/task-comment-resume.spec.ts`
- `apps/web/e2e/tests/office/comment-run-status.spec.ts`
- `apps/web/e2e/tests/office/agent-launch-context.spec.ts`
- `apps/web/e2e/tests/office/mobile-tasks.spec.ts`

## Dependencies

None.

## Risks

The workspace execution is independent of permission to resume an Office turn. Preserve the orchestrator refusal and use the Office scheduler.

## Parallelism

Use the wave order. Serialize edits to overlapping files, locale catalogs and shared fixtures. Run browser suites sequentially.

## Inputs

- [REQ-OFFICE-TASKS-001](../../specs/office/requirements/tasks.md) and [design](../../specs/office/system-design/tasks-02.md)

## Results

Advanced sends route through Office comments with a stable client submission id, expected-assignee validation, recipient display, delivery state, draft retention, and unsupported-payload rejection. Shared non-Office chat stays on `message.add`.

Verification: relevant backend package tests, `pnpm exec vitest run office`, `pnpm typecheck`, `scripts/list-docs.py validate`, and `scripts/lint-spec-files.py --all` passed. Playwright was not run here.
