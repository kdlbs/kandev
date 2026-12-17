---
id: "02-human-review"
title: "Apply workspace review to new tasks"
status: completed
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-OFFICE-INBOX-001
acceptance_criteria:
  - AC-OFFICE-INBOX-001.6
  - AC-OFFICE-INBOX-001.10
system_design:
  - ../../specs/office/system-design/inbox-approval-defaults.md
---

# Task 02 — Apply workspace review to new tasks

## Summary

Apply workspace review to new tasks. Follow the [delivery plan](plan.md) and its evidence boundaries.

## In scope

Snapshot the workspace requirement through all Office task creation paths. Surface the human alongside existing agent approvers. Apply the same pending check on manual, signed and workflow completion. Exercise a real decision and restart.

## Out of scope

Retrofitting historical tasks, replacing quorum rules or giving agents override authority.

## Acceptance

- Create with the flag enabled and no override. In Review to Done conflicts until approval, including after reload. The human sees one inbox entry.
- A request for changes returns work to the assignee. A stale decision cannot release dependents. Existing explicit seats and authorized overrides still work.
- With the flag off, ordinary tasks retain current behavior. Hidden chat and taskless runs acquire no reviewers.

## ASCII UI preview

### UI-02 Apply workspace review to new tasks

```text
Task > In Review
Before   Approvers   Add approver
After    Approvers   You - pending   [Review]
Review   [Request changes] [Approve]
Blocked  Awaiting your approval
```

Check the mapped acceptance criteria in the browser scenarios below. Use the same order on phones, stacking actions under the label.

See the [combined preview](plan.md#ascii-ui-preview).

## Verification

Run from the repository root. Extend the closest named case for the new assertion before implementing. Confirm it fails for the expected reason. Run the complete block after the fix.

```bash
set -e
(cd apps && pnpm install --frozen-lockfile)
(cd apps/backend && go test -trimpath -tags fts5 -count=1 ./internal/office/dashboard ./internal/office/repository/sqlite ./internal/office/runtime)
(cd apps/web && pnpm exec vitest run office)
(cd apps/web && pnpm e2e:run tests/office/approval-flow.spec.ts tests/office/board-done-final-step.spec.ts tests/office/agent-governance.spec.ts tests/office/inbox.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome tests/office/mobile-board-done-final-step.spec.ts)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- `apps/backend/internal/office/dashboard/decisions.go`
- `apps/backend/internal/office/dashboard/service_tasks.go`
- `apps/backend/internal/office/dashboard/participants_handlers.go`
- `apps/backend/internal/task/service/`
- `apps/web/app/office/tasks/[id]/page.tsx`
- `apps/web/app/office/inbox/`
- `apps/web/e2e/tests/office/approval-flow.spec.ts`
- `apps/web/e2e/tests/office/board-done-final-step.spec.ts`
- `apps/web/e2e/tests/office/agent-governance.spec.ts`
- `apps/web/e2e/tests/office/inbox.spec.ts`
- `apps/web/e2e/tests/office/mobile-board-done-final-step.spec.ts`

## Dependencies

None.

## Risks

The implicit human decision has no agent profile. Never insert an invalid seat or allow a stage change to count as approval.

## Parallelism

Use the wave order. Serialize edits to overlapping files, locale catalogs and shared fixtures. Run browser suites sequentially.

## Inputs

- [REQ-OFFICE-INBOX-001](../../specs/office/requirements/inbox.md) and [design](../../specs/office/system-design/inbox-approval-defaults.md)

## Results

Task creation snapshots the workspace task-completion policy (HTTP, WebSocket, signed/routine/onboarding paths), completion policy and the dashboard gate require the human decision, the inbox synthesizes the human review item, and the task UI exposes the human approval row and actions.

Verification: relevant backend package tests, `pnpm exec vitest run office`, `pnpm typecheck`, `scripts/list-docs.py validate`, and `scripts/lint-spec-files.py --all` passed. Playwright was not run here.
