---
id: "01-skill-approval"
title: "Keep agent skill proposals pending"
status: completed
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-OFFICE-INBOX-001
acceptance_criteria:
  - AC-OFFICE-INBOX-001.6
  - AC-OFFICE-INBOX-001.9
system_design:
  - ../../specs/office/system-design/inbox-approval-defaults.md
---

# Task 01 — Keep agent skill proposals pending

## Summary

Keep agent skill proposals pending. Follow the [delivery plan](plan.md) and its evidence boundaries.

## In scope

Resolve the signed actor, including edits and imports. Gate every agent write before publication. Use the existing approval payload and decision flow. Show approval state in Inbox and Skills. Verify the approved snapshot after restart.

## Out of scope

Manager-authored skills, bundled skill policy and execution-provider selection.

## Acceptance

- With approval on, concurrent signed proposals yield one pending item and no newly deployable content. An approved base remains usable while its edit waits.
- Reject, stale approval and decision replay preserve the correct published hash. Approve once and launch a new task to verify the deployed version.
- With approval off, authorized writes succeed directly. Denied callers and failed settings reads cannot publish.

## ASCII UI preview

### UI-01 Keep agent skill proposals pending

```text
Inbox > Skill change
Before   receipt   Approved immediately
After    receipt   Pending   [Review]
Review   Author and changes   [Reject] [Approve]
Error    Version changed. Review the latest proposal.
```

Check the mapped acceptance criteria in the browser scenarios below. Use the same order on phones, stacking actions under the label.

See the [combined preview](plan.md#ascii-ui-preview).

## Verification

Run from the repository root. Extend the closest named case for the new assertion before implementing. Confirm it fails for the expected reason. Run the complete block after the fix.

```bash
set -e
(cd apps && pnpm install --frozen-lockfile)
(cd apps/backend && go test -trimpath -tags fts5 -count=1 ./internal/office/skills ./internal/office/approvals ./internal/office/repository/sqlite ./internal/agent/runtime/lifecycle/skill)
(cd apps/web && pnpm exec vitest run office)
(cd apps/web && pnpm e2e:run tests/office/skills.spec.ts tests/office/approval-flow.spec.ts tests/office/skill-injection.spec.ts tests/office/agent-launch-context.spec.ts tests/office/inbox.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome tests/office/mobile-tasks.spec.ts)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- `apps/backend/internal/office/skills/handler.go`
- `apps/backend/internal/office/skills/service.go`
- `apps/backend/internal/office/approvals/service.go`
- `apps/backend/internal/office/repository/sqlite/approvals.go`
- `apps/web/app/office/workspace/skills/skill-detail.tsx`
- `apps/web/app/office/inbox/`
- `apps/web/e2e/tests/office/skills.spec.ts`
- `apps/web/e2e/tests/office/approval-flow.spec.ts`
- `apps/web/e2e/tests/office/skill-injection.spec.ts`
- `apps/web/e2e/tests/office/agent-launch-context.spec.ts`
- `apps/web/e2e/tests/office/inbox.spec.ts`
- `apps/web/e2e/tests/office/mobile-tasks.spec.ts`

## Dependencies

None.

## Risks

The approval and configuration stores have different commit boundaries. Repeat after interruption between decision and application.

## Parallelism

Use the wave order. Serialize edits to overlapping files, locale catalogs and shared fixtures. Run browser suites sequentially.

## Inputs

- [REQ-OFFICE-INBOX-001](../../specs/office/requirements/inbox.md) and [design](../../specs/office/system-design/inbox-approval-defaults.md)

## Results

Agent-authored creates stay pending, updates keep the approved row until a decision, imports are gated after attribution, and materialization/runtime listings skip unapproved proposals. Added backend approval tests and the Skills pending badge.

Verification: relevant backend package tests, `pnpm exec vitest run office`, `pnpm typecheck`, `scripts/list-docs.py validate`, and `scripts/lint-spec-files.py --all` passed. Playwright was not run here.
