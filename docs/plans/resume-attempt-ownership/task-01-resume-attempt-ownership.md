---
id: "01-resume-attempt-ownership"
specification_version: 1
title: "Keep active resume ownership across status and fallback"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-001
  - REQ-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-002
acceptance_criteria:
  - AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-001.12
  - AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-002.14
system_design:
  - ../../specs/agents/system-design/agent-resume-runtime-recovery.md
---

# Task 01: Keep active resume ownership across status and fallback

## Summary

Prevent passive status from advertising a duplicate auto-resume while an
authorized attempt is already starting the session, and prevent a late failed
resume from invoking read-only workspace restoration after the live session
newly reaches `RUNNING` from a non-running baseline.

## In scope

- Expose active resume ownership through the existing session-status response.
- Skip read-only fallback and clear feedback only when the live session newly
  reaches `RUNNING` from a non-running baseline during the attempt; keep the
  fallback for a persisted stale `RUNNING` state.
- Add focused backend and frontend regressions and update the governing
  requirements and system design.

## Out of scope

- Changes to workflow routing, provider resume tokens, or workspace recovery
  ownership.
- New UI controls, rendering changes, or localized copy.

## Acceptance

1. A passive status read during an active non-cancelled resume attempt reports
   no idle suspension and no resume request, keeps resumability metadata, and
   does not claim the agent is running. After settlement, ordinary eligibility
   resumes.
2. When resume fails or times out after another owner made the session
   `RUNNING`, no `restore_workspace` request is sent and no read-only or error
   feedback is left behind.

## Inputs

- `apps/backend/internal/orchestrator/task_operations.go`
- `apps/backend/internal/orchestrator/task_session_status_active_resume_test.go`
- `apps/web/hooks/domains/session/use-session-resumption-operations.ts`
- `apps/web/hooks/domains/session/use-session-resumption.test.ts`

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/orchestrator/task_operations.go",
    "apps/backend/internal/orchestrator/task_session_status_active_resume_test.go",
    "apps/web/hooks/domains/session/use-session-resumption-operations.ts",
    "apps/web/hooks/domains/session/use-session-resumption.test.ts"
  ],
  "scenarios": [
    {
      "id": "active-attempt-status",
      "ac": ["AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-001.12"],
      "owner": "01-resume-attempt-ownership",
      "setup": "Seed a waiting session with a resumable, idle-suspended runtime and acquire a resume attempt for that task session.",
      "action": "Read task.session.status while the attempt is active, then finish the attempt and read status again.",
      "expected": "During the attempt status reports neither idle suspension nor a needed resume, keeps resumable metadata, identifies launch_in_progress, and does not claim the agent is running. After settlement the idle session is resumable again.",
      "check": "(cd apps/backend && go test -trimpath ./internal/orchestrator -run 'TestGetTaskSessionStatusDoesNotRequestResumeDuringActiveAttempt' -count=1 -v)",
      "surfaces": []
    },
    {
      "id": "late-running-fallback",
      "ac": ["AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-002.14"],
      "owner": "01-resume-attempt-ownership",
      "setup": "A passive resume request times out after another owner has made the live session RUNNING.",
      "action": "Finish the silent resume fallback with the live session in RUNNING state.",
      "expected": "A session that newly reaches RUNNING from a non-running baseline sends only the initial resume request, starts no workspace restoration, settles as running, and leaves error/read-only feedback clear. A persisted stale RUNNING session still runs the read-only restore fallback.",
      "check": "(cd apps/web && pnpm exec vitest run hooks/domains/session/use-session-resumption.test.ts -t 'resumeWithSilentFallback')",
      "surfaces": []
    }
  ]
}
```

## Verification

Run from the repository root:

```bash
(cd apps/backend && go test -trimpath ./internal/orchestrator -run 'TestGetTaskSessionStatusDoesNotRequestResumeDuringActiveAttempt|TestGetTaskSessionStatusPreparedLaunchResumeTiming|TestGetTaskSessionStatus_AutoResumesNormalWaitingSession|TestGetTaskSessionStatus_NoAutoResumeOnErrorRecovery' -count=1)
(cd apps/web && pnpm exec vitest run hooks/domains/session/use-session-resumption.test.ts hooks/domains/session/use-workspace-restoration.test.ts)
(cd apps && pnpm exec oxlint -c web/oxlint.config.mjs --deny-warnings web/hooks/domains/session/use-session-resumption-operations.ts web/hooks/domains/session/use-session-resumption.test.ts)
(cd apps && pnpm --filter @kandev/web run typecheck)
python3 scripts/lint-spec-files.py --all
python3 scripts/list-docs.py validate
python3 scripts/plan.py next docs/plans/resume-attempt-ownership --json
git diff --check
```

The first two commands are the scenario checks. The lint, typecheck, spec, and
diff checks cover the changed boundaries and documentation references.

## Files likely touched

- `apps/backend/internal/orchestrator/task_operations.go`
- `apps/backend/internal/orchestrator/task_session_status_active_resume_test.go`
- `apps/web/hooks/domains/session/use-session-resumption-operations.ts`
- `apps/web/hooks/domains/session/use-session-resumption.test.ts`
- `docs/specs/agents/requirements/agent-resume-runtime-recovery.md`
- `docs/specs/agents/system-design/agent-resume-runtime-recovery.md`
- This plan and work order.

## Dependencies

None.

## Risks

Status suppression lasts only while a non-cancelled attempt owns the session.
A cancelled attempt no longer suppresses passive recovery, and a genuine
failed resume without a live `RUNNING` owner keeps the existing read-only
workspace restoration and notice.

## Parallelism

`sequential`

## Results

```json
[
  {
    "id": "active-attempt-status",
    "attempt": 1,
    "observed": "The active attempt status regression and adjacent status eligibility tests pass; the idle-suspended session is not advertised for passive resume during startup and returns to resumability after settlement.",
    "evidence": [
      "docs/plans/resume-attempt-ownership/evidence/backend-status-tests.txt"
    ],
    "sha256": {
      "docs/plans/resume-attempt-ownership/evidence/backend-status-tests.txt": "e0614c3ae6f1d5d4f72cd127d4d0d9c5e171ab41e6dc7a43db742981c975cd9f"
    },
    "digest": "e1b4543d099c80f41ee9b5aaf150f90f455a2df469dfd9f31937258ed912349f",
    "verdict": "pass",
    "revision": "3e59dca7c dirty worktree inputs"
  },
  {
    "id": "late-running-fallback",
    "attempt": 1,
    "observed": "The frontend resumption and workspace-restoration suites pass. A newly RUNNING live session settles as running without restore_workspace or read-only feedback, while a persisted stale RUNNING session still uses the read-only fallback.",
    "evidence": [
      "docs/plans/resume-attempt-ownership/evidence/frontend-resumption-tests.txt"
    ],
    "sha256": {
      "docs/plans/resume-attempt-ownership/evidence/frontend-resumption-tests.txt": "3c5998f02fd20635551f8c567623c835854bc9185cf2f00f4a5916f4d79dfd80"
    },
    "digest": "e1b4543d099c80f41ee9b5aaf150f90f455a2df469dfd9f31937258ed912349f",
    "verdict": "pass",
    "revision": "3e59dca7c dirty worktree inputs"
  }
]
```

Additional verification evidence is retained in the same directory for changed
frontend lint, web typecheck, and specification validation. The local
orchestrator-package lint helper is covered by CI because package loading
exceeds this machine's lint budget.
