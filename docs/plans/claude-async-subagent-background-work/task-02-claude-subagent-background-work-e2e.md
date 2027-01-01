---
id: "02-claude-subagent-background-work-e2e"
title: "Add desktop and mobile E2E assertions for Claude subagent background work"
status: completed
wave: 2
depends_on:
  - "01-claude-subagent-identity-and-settlement"
plan: "plan.md"
requirements:
  - REQ-AGENTS-BACKGROUND-WORK-002
  - REQ-AGENTS-BACKGROUND-WORK-005
  - REQ-AGENTS-BACKGROUND-WORK-010
  - REQ-AGENTS-SUBAGENT-LIFECYCLE-003
acceptance_criteria:
  - AC-AGENTS-BACKGROUND-WORK-002.2
  - AC-AGENTS-BACKGROUND-WORK-005.1
  - AC-AGENTS-BACKGROUND-WORK-010.5
  - AC-AGENTS-SUBAGENT-LIFECYCLE-003.1
  - AC-AGENTS-SUBAGENT-LIFECYCLE-003.4
  - AC-AGENTS-SUBAGENT-LIFECYCLE-003.7
system_design:
  - ../../specs/agents/system-design/background-work.md
  - ../../specs/agents/system-design/subagent-provider-lifecycle.md
---

# Task 02: Add desktop and mobile E2E assertions for Claude subagent background work

## Summary

Extend the existing desktop (`chromium`) and mobile (`mobile-chrome`) subagent Playwright specs to assert that foreground and async Claude subagents each produce one settled `task_session_background_work` row with `finished_at` set, clear the Background Jobs composer chip, remain inspectable across reload, and stay settled without duplication after `SendMessage` resume.

## In scope

- Add optional `finished_at?: string | null` to the `listBackgroundWorkloads` return type in `apps/web/e2e/helpers/api-client.ts`.
- Extend `apps/web/e2e/tests/chat/subagent.spec.ts` (`chromium`) and `apps/web/e2e/tests/chat/mobile-subagent.spec.ts` (`mobile-chrome`) for `/e2e:subagent`, `/e2e:subagent-resume-setup`, and `/e2e:subagent-resume`:
  - Assert `apiClient.listBackgroundWorkloads(sessionId)` returns exactly one subagent row (`work_id === source_call_id`, `state === "completed"`, non-empty `finished_at`) after `/e2e:subagent` and immediately after `/e2e:subagent-resume-setup` completes (including `foregroundIdle()` without transfer).
  - Assert the subagent card shows `Completed` after `/e2e:subagent-resume-setup` (before sending `/e2e:subagent-resume`) and the Background Jobs composer chip is absent.
  - Reload the page after `/e2e:subagent-resume-setup` and confirm the single `completed` workload remains persisted and the chip remains absent.
  - After `/e2e:subagent-resume`, confirm there is still exactly one `completed` subagent row and the chip stays absent.

## Out of scope

- Backend adapter or orchestrator changes (owned by Task 01).
- Frontend component, layout, or localization changes.

## Acceptance

- Both `chromium` (`subagent.spec.ts`) and `mobile-chrome` (`mobile-subagent.spec.ts`) prove single-row `completed` persistence with `finished_at` set and an absent Background Jobs chip for foreground, async (`foregroundIdle` + un-transferred `end_turn`), reloaded, and resumed Claude subagents.
- Web typecheck and lint pass with zero errors.

## Verification

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm run typecheck && pnpm run lint)
make -C apps/backend build
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/chat/subagent.spec.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --project mobile-chrome tests/chat/mobile-subagent.spec.ts)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- `apps/web/e2e/helpers/api-client.ts`
- `apps/web/e2e/tests/chat/subagent-background-work-helpers.ts`
- `apps/web/e2e/tests/chat/subagent.spec.ts`
- `apps/web/e2e/tests/chat/mobile-subagent.spec.ts`

## Dependencies

Task 01 (`01-claude-subagent-identity-and-settlement`).

## Risks

- Rebuilding the backend binary (`make -C apps/backend build`) is required before running `pnpm e2e:run --host` so the Playwright harness exercises Task 01's Go changes.

## Parallelism

`sequential`

## Inputs

- [Agent Background Work requirements](../../specs/agents/requirements/background-work.md) (`REQ-AGENTS-BACKGROUND-WORK-002`, `005`, `010`)
- [Subagent Provider Lifecycle requirements](../../specs/agents/requirements/subagent-provider-lifecycle.md) (`REQ-AGENTS-SUBAGENT-LIFECYCLE-003`)
- [Agent Background Work system design](../../specs/agents/system-design/background-work.md)
- [Subagent Provider Lifecycle system design](../../specs/agents/system-design/subagent-provider-lifecycle.md)
- Existing E2E scenarios in `apps/backend/cmd/mock-agent/scenarios.go` (`scenarioSubagent`, `scenarioSubagentResumeSetup`, `scenarioSubagentResume`)

## Results

Extended the desktop and mobile subagent specs with durable background-work assertions.

- Added optional `finished_at` to the `listBackgroundWorkloads` E2E API client type.
- Added shared helpers that assert exactly one subagent row keyed by its launch tool call (`work_id === source_call_id`), `completed` state, a non-empty `finished_at`, and preservation of the same row across reload and resume.
- Desktop `/e2e:subagent` now proves the foreground subagent persists one completed row with `finished_at` and no Background Jobs chip.
- Desktop and mobile `/e2e:subagent-resume-setup` now assert the async subagent card is `Completed`, the projection holds one completed row with `finished_at`, the Background Jobs chip is absent, reload preserves the row, and `/e2e:subagent-resume` neither duplicates nor rewrites it.
- Focused Playwright runs passed: `chromium` 3 tests and `mobile-chrome` 3 tests; physical-device validation was unavailable and remains an issue-closure gate.
- Aligned the `/detached-background` mock fixture with the settled-async-subagent contract: it now launches a detached shell and reports the provider task-notification boundary, so process-end and cancellation coverage still exercises work that outlives the prompt.
- `(cd apps/web && pnpm run typecheck)` and `pnpm run lint` passed with zero errors.
- `python3 scripts/list-docs.py validate`, `python3 scripts/lint-spec-files.py --all`, and `git diff --check` passed.
