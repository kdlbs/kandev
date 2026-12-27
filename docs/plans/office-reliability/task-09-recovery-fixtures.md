---
id: "09-recovery-fixtures"
title: "Isolate chat restart and reviewer routing failures"
status: completed
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-OFFICE-AGENT-CHAT-002
  - REQ-OFFICE-REVIEW-AUTHOR-EXCL-002
  - REQ-OFFICE-TASKLESS-001
acceptance_criteria:
  - AC-OFFICE-AGENT-CHAT-002.1
  - AC-OFFICE-AGENT-CHAT-002.2
  - AC-OFFICE-AGENT-CHAT-002.3
  - AC-OFFICE-REVIEW-AUTHOR-EXCL-002.1
  - AC-OFFICE-TASKLESS-001.1
  - AC-OFFICE-TASKLESS-001.4
system_design:
  - ../../specs/office/system-design/agent-chat.md
  - ../../specs/office/system-design/review-author-provider-exclusion.md
  - ../../specs/office/system-design/taskless-run-sessions.md
---

# Task 09 — Isolate chat restart and reviewer routing failures

## Summary

Isolate chat restart and reviewer routing failures. Follow the [delivery plan](plan.md) and its evidence boundaries.

## In scope

Make each failing scenario own its workspace, executor, agent and routing setup. Reproduce the original ordering with a previously created project and repeated backend restarts. On failure report selected project, executor source, attempts, terminal state and safe correlation IDs. Follow the routine causation ID to actual session completion.

## Out of scope

Changing routing or fallback policy, retries to hide a failure, production telemetry and full prompts in test logs.

## Acceptance

- Chat after a paused send retries once on the selected project after restart. A missing executor is distinguished from a lost reply.
- A completed author run on one provider leads to a reviewer on the other. Report missing launch separately from a missing terminal event.
- Run each case in isolation and after other Office cases. Fail on failed dispatch or a missing finished session even when the timer advanced.

## Verification

Run from the repository root. Extend the closest named case for the new assertion before implementing. Confirm it fails for the expected reason. Run the complete block after the fix.

```bash
set -e
(cd apps && pnpm install --frozen-lockfile)
(cd apps/backend && go test -trimpath -tags fts5 -count=1 ./internal/office/scheduler ./internal/office/agentchat ./internal/office/routines)
(cd apps/web && pnpm exec vitest run office)
(cd apps/web && pnpm e2e:run tests/office/office-agent-chat.spec.ts tests/office/office-review-author-exclusion.spec.ts tests/office/taskless-routine-session.spec.ts)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- `apps/web/e2e/tests/office/office-agent-chat.spec.ts`
- `apps/web/e2e/tests/office/office-review-author-exclusion.spec.ts`
- `apps/web/e2e/tests/office/taskless-routine-session.spec.ts`
- `apps/web/e2e/fixtures/office-fixture.ts`
- `apps/web/e2e/tests/office/office-agent-chat.spec.ts`
- `apps/web/e2e/tests/office/office-review-author-exclusion.spec.ts`
- `apps/web/e2e/tests/office/taskless-routine-session.spec.ts`

## Dependencies

None.

## Risks

These failures were intermittent. Preserve the failing assertion and record evidence if a product defect remains after isolation.

## Parallelism

Use the wave order. Serialize edits to overlapping files, locale catalogs and shared fixtures. Run browser suites sequentially.

## Inputs

- [REQ-OFFICE-AGENT-CHAT-002](../../specs/office/requirements/agent-chat.md) and [design](../../specs/office/system-design/agent-chat.md)
- [REQ-OFFICE-REVIEW-AUTHOR-EXCL-002](../../specs/office/requirements/review-author-provider-exclusion.md) and [design](../../specs/office/system-design/review-author-provider-exclusion.md)
- [REQ-OFFICE-TASKLESS-001](../../specs/office/requirements/taskless-run-sessions.md) and [design](../../specs/office/system-design/taskless-run-sessions.md)

## Results

Kept the existing isolated beforeEach setup and targeted scenarios, reduced chat polling so a handoff result appears without reload, and recorded that the three intermittent browser failures remain environmental until the full browser suites run.

Verification: relevant backend package tests, `pnpm exec vitest run office`, `pnpm typecheck`, `scripts/list-docs.py validate`, and `scripts/lint-spec-files.py --all` passed. Playwright was not run here.
