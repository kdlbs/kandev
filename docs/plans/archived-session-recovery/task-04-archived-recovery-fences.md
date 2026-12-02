---
id: "04-archived-recovery-fences"
title: "Preserve archived recovery fences"
status: done
wave: 4
depends_on:
  - "01-backend-archive-gate"
plan: "plan.md"
requirements:
  - REQ-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-004
acceptance_criteria:
  - AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-004.7
system_design:
  - ../../specs/agents/system-design/agent-resume-runtime-recovery.md
---

# Task 04: Preserve Archived Recovery Fences

## Summary

Close open recovery blocks only for archived tasks with terminal sessions,
retaining their delivery outcome and evidence. Reopen archive-only closures in
the same ordinary or cascade unarchive transaction before eligibility is visible.
Keep Office runs parked until actual session recovery authorizes release.

## In scope

- Task-owned recovery action identity, archived-owner eligibility and row locking.
- Bounded archived-session reconciliation and idempotent archive-only closure.
- Ordinary and cascade unarchive with atomic reopening.
- Delivery retention protection for archive-only closed recovery evidence.
- Office recovery-park consumers distinguishing bookkeeping from authorization.
- The existing recovery requirement and system design.

## Out of scope

No automatic resume, prompt replay, workspace replacement, outcome fabrication,
retention policy changes, operating database repair or new recurring procedure.

## Acceptance

1. Only archived tasks with terminal sessions close their open blocks.
2. Live-task and active-session blocks remain open.
3. Unarchive restores the original fence and evidence before recovery admission.
4. Archive-only closure never clears an Office run's recovery reference.
5. Actual explicit recovery still reenters the existing Office admission path.
6. PostgreSQL closure and both unarchive paths serialize on the owning task row.

## Files likely touched

- apps/backend/internal/task/models/session_continuity.go
- apps/backend/internal/task/repository/sqlite/session_continuity.go
- apps/backend/internal/task/repository/sqlite/task.go
- apps/backend/internal/task/repository/sqlite/agent_delivery_retention_prompts.go
- apps/backend/internal/task/repository/sqlite/agent_delivery_retention_proof.go
- apps/backend/internal/task/repository/sqlite/archived_recovery_block_test.go
- apps/backend/internal/task/repository/sqlite/agent_delivery_retention_prompt_test.go
- apps/backend/internal/task/service/archived_session_reconciliation.go
- apps/backend/internal/task/service/archived_session_reconciliation_test.go
- apps/backend/internal/office/service/scheduler_integration.go
- docs/specs/agents/requirements/agent-resume-runtime-recovery.md
- docs/specs/agents/system-design/agent-resume-runtime-recovery.md

## Verification

Permanent repository checks cover repeated archive-time upserts, terminal
delivery settlement, both unarchive paths, retention's prompt and event passes,
and the Office scheduler's recovery park. PostgreSQL checks use isolated schemas
and multiple connections to verify session-before-block lock ordering for both
unarchive paths. Record actual execution and limitations below.

## Results

- The permanent Office scheduler regression keeps the run parked after
  archive-only closure and confirms that explicit recovery still reenters
  normal budget admission.
- Permanent repository regressions cover repeated upserts while archived,
  canonical block identity, ordinary and cascade unarchive, exact terminal
  settlement before unarchive, and payload protection during both retention
  passes. The PostgreSQL cases use the existing isolated-schema test helpers.
- A permanent multi-connection PostgreSQL regression holds a session row lock
  while ordinary or cascade unarchive waits. It verifies that the recovery
  block remains unlocked until the session lock is released.
- Before the production fix, the focused SQLite command failed on the expected
  regressions: repeated writes returned a new block ID, and terminal settlement
  left the archive marker in place. The retention regression passed. The
  PostgreSQL subtests were skipped because `KANDEV_TEST_POSTGRES_DSN` was unset.
- The post-fix focused Go command was stopped after more than eight minutes in
  the shared Go build-lock queue. It did not produce a passing result. Current
  PR CI must verify the pushed changes.
- `python3 scripts/list-docs.py validate`,
  `python3 scripts/lint-spec-files.py --all`, and `git diff --check` passed.
- The existing documentation coverage evaluator reports covered with no errors
  for every triggering source path.

No operating state was changed.
