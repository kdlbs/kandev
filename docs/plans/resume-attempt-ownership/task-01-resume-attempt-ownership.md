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
newly reaches `RUNNING` from a non-running baseline. Keep stale `STARTING`
healing from rewriting an active startup, and clear any stale resume-skipped
marker when another owner settles the session to `RUNNING`.

## In scope

- Expose active resume ownership through the existing session-status response.
- Gate stale-`STARTING` healing on the absence of an active resume attempt.
- Skip read-only fallback and clear feedback only when the live session newly
  reaches `RUNNING` from a non-running baseline during the attempt; keep the
  fallback for a persisted stale `RUNNING` state.
- Clear the resume-skipped marker when concurrent `RUNNING` settlement skips
  workspace restoration.
- Add focused backend and frontend regressions and update the governing
  requirements and system design.

## Out of scope

- Changes to workflow routing, provider resume tokens, or workspace recovery
  ownership.
- New UI controls, rendering changes, or localized copy.

## Acceptance

1. A passive status read during an active non-cancelled resume attempt reports
   no idle suspension and no resume request, keeps resumability metadata, and
   does not claim the agent is running. It does not heal a `STARTING` session
   or rewrite task state; after settlement or cancellation, ordinary
   eligibility resumes.
2. When resume fails or times out after the session newly reaches `RUNNING`
   from a non-running baseline under another owner, no `restore_workspace`
   request is sent and no read-only, error, or resume-skipped feedback is left
   behind. A stale persisted `RUNNING` session still restores read-only
   workspace access.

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
      "setup": "Cover a resumable suspended session, a stale STARTING session with a ready runtime past the startup grace period, and a cancelled attempt; acquire a resume attempt for each task session where applicable.",
      "action": "Read task.session.status while the attempt is active, after cancelling it, and after settlement; inspect persisted session and task state.",
      "expected": "An active attempt reports neither idle suspension nor a needed resume, keeps resumable metadata, identifies launch_in_progress, does not claim the agent is running, and does not heal STARTING session or task state. A cancelled or settled attempt returns to ordinary eligibility.",
      "check": "(cd apps/backend && go test -trimpath ./internal/orchestrator -run 'TestGetTaskSessionStatus(DoesNotRequestResumeDuringActiveAttempt|DoesNotHealStartingDuringActiveAttempt|CancelledAttemptAllowsResume)$' -count=1 -v)",
      "surfaces": []
    },
    {
      "id": "late-running-fallback",
      "ac": ["AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-002.14"],
      "owner": "01-resume-attempt-ownership",
      "setup": "A passive resume request times out after another owner has made the live session RUNNING.",
      "action": "Finish the silent resume fallback with the live session in RUNNING state.",
      "expected": "A session that newly reaches RUNNING from a non-running baseline sends only the initial resume request, starts no workspace restoration, settles as running, clears the resume-skipped marker, and leaves error/read-only feedback clear. A persisted stale RUNNING session still runs the read-only restore fallback.",
      "check": "(cd apps/web && pnpm exec vitest run hooks/domains/session/use-session-resumption.test.ts -t 'resumeWithSilentFallback')",
      "surfaces": []
    }
  ]
}
```

## Verification

Run from the repository root:

```bash
(cd apps/backend && go test -trimpath ./internal/orchestrator -run 'TestGetTaskSessionStatus(DoesNotRequestResumeDuringActiveAttempt|DoesNotHealStartingDuringActiveAttempt|CancelledAttemptAllowsResume|PreparedLaunchResumeTiming|_AutoResumesNormalWaitingSession|_NoAutoResumeOnErrorRecovery|_HealsStuckStartingSession)$' -count=1)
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
    "observed": "The backend status regressions pass. An active attempt prevents passive resume eligibility and stale-STARTING healing without changing persisted session or task state; settled and cancelled attempts return to ordinary eligibility.",
    "evidence": [
      "docs/plans/resume-attempt-ownership/evidence/backend-status-tests.txt"
    ],
    "sha256": {
      "docs/plans/resume-attempt-ownership/evidence/backend-status-tests.txt": "91f2b31d6ec6b7a2ccc73b6142353b638cb8f614ea3687cdd083f5e391046dbb"
    },
    "digest": "64fcb5af9b53b62de33e88b04ae064a1fb12a51837b27c7d07a80a1bb4a086a8",
    "verdict": "pass",
    "revision": "d86c103f0 dirty worktree inputs"
  },
  {
    "id": "late-running-fallback",
    "attempt": 1,
    "observed": "The frontend resumption and workspace-restoration suites pass (68 tests). A newly RUNNING live session settles as running, clears resumeSkipped, and skips restore_workspace and read-only feedback; a persisted stale RUNNING session still uses the read-only fallback.",
    "evidence": [
      "docs/plans/resume-attempt-ownership/evidence/frontend-resumption-tests.txt"
    ],
    "sha256": {
      "docs/plans/resume-attempt-ownership/evidence/frontend-resumption-tests.txt": "001b1fff38d40ffcc8b9fc20bce0bdd8ce59b047949f4e8a9e12a15a23024a6f"
    },
    "digest": "64fcb5af9b53b62de33e88b04ae064a1fb12a51837b27c7d07a80a1bb4a086a8",
    "verdict": "pass",
    "revision": "d86c103f0 dirty worktree inputs"
  }
]
```

Additional verification evidence is retained in the same directory for changed
frontend lint, web typecheck, and specification validation. The local
orchestrator-package lint helper is covered by CI because package loading
exceeds this machine's lint budget.
