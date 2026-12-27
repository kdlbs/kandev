---
created: 2026-12-15
status: in_progress
requirements:
  - REQ-PROJECTS-WORKERS-001
system_design:
  - ../../specs/projects/system-design/worker-lifecycle.md
legacy_specs: []
---

# Implementation Plan: Project worker lifecycle

## Overview

Recover [Agent Projects](https://github.com/kdlbs/kandev/pull/3920) first.
Prove delivery before using reports as review records. Test cleanup last.

## Scope

### In scope

Restore the reviewed project and context packages, then implement #5938 and
#5940 for project workers. Preserve the existing flag and project history.

### Out of scope

Kanban roles, Office changes, remote context sync and automatic deletion.

## Technical approach

Reapply the reviewed branch on current main in the owning workspace while
preserving the remote head until verified. Reconcile docs/specs/projects
and both original plan records. Extend registerProjectCoordinatorTools,
registerProjectWorkerTools and Service.CreateWorker with project-scoped
report and acceptance actions. Use additive migrations for delegation mode,
worker generation, archive opt-in and report records with unique submission
and handoff identities. See the [design](../../specs/projects/system-design/worker-lifecycle.md) for ordering and recovery.

| Provider | Route | Expected behavior | Proof |
| --- | --- | --- | --- |
| Copilot | Host ACP coordinator | Enforced only after verification | Real shell denial, note write and resume |
| Eligible ACP profiles | Worker or advisory coordinator | Existing tools | Same-profile execution and reload |
| Unknown or changed | Enforced | Refuse before input | Zero provider prompts |

Reconcile docs/specs/projects/README.md (byte-identical at 7e976eb88eac),
docs/specs/projects/requirements/agent-projects.md and
docs/specs/projects/system-design/agent-projects.md with the two
worker-lifecycle.md files. Agent Projects owns membership and passive
completion. Worker lifecycle owns explicit reporting and acceptance.
Preserve requirements/context-knowledge.md and system-design/context-knowledge.md
under that same system. Record the superseding scope in
docs/plans/agent-projects/plan.md and docs/plans/agent-project-context-knowledge/plan.md
without treating historical QA as current evidence.

At a238eeaed126 the trial merge found 42 backend, 24 web and one public
documentation conflict. Preserve current principal binding, queue incarnation
checks, archive cascade guards, launch and resume authorization. Port project
migrations after current SQLite and PostgreSQL versions and verify fresh and
upgraded databases. Reconcile prod/dev/e2e flags with current profiles. Keep
the current app shell, phone navigation, queue recovery tests and localized
copy. Reapply project entries and tests without replacing main's changes.

## ASCII UI preview

```text
UI-01 Project navigation
Desktop  [Projects | Chat | Notes | Workers]
Phone    [Back | Project chat] fixed
         [Workers (2) | Notes] scroll
         [Reopen chat] fixed
Disabled: no entry. Restore: notes and both worker IDs.

UI-02 Coordinator inbox
Desktop  [Coordinator | Reports | Pending question]
Phone    [Back | Coordinator] fixed
         [Queue paused | Reports] scroll
         [Reply] fixed
Manual hold: queued. Resume: each report once.

UI-03 Project settings
Desktop  [Settings | Delegation [Advisory / Enforced]]
Phone    [Back | Project settings] fixed
         [Delegation | Unavailable reason] scroll
         [Save] fixed
Busy: finish turn first. Unsupported: retain draft.

UI-04 Worker creation and review
Desktop  [New worker | [ ] Archive automatically after acceptance]
Phone    [Back | New worker] fixed
         [[ ] Archive automatically after acceptance] scroll
         [Create worker] fixed
Detail: Revision 2 | Request changes | Accept
Accepted (manual): Request changes | Archive

UI-05 Worker cleanup
Desktop  [Worker | Cleanup blocked | Reason]
Phone    [Back | Worker] fixed
         [Reason | Preserved draft] scroll
         [Retry | Cancel cleanup] fixed
Cancel cleanup > Request changes
Archived: Open report
```

Follow AppNavSheet on phones. One scroll body between fixed header and safe-area footer. Keep keyboard clearance, return focus and preserve drafts. Use 44px targets for phone or coarse pointer, 28px desktop. Verify disabled, pending, accepted, blocked and recovered states.

## Tests

- AC-PROJECTS-WORKERS-001.1 in `apps/backend/internal/projects/restore_test.go` via TestProjectRestoreReopen, TestProjectRestoreDisabled, TestProjectRestoreUpgrade.
- AC-PROJECTS-WORKERS-001.2 in `apps/backend/internal/projects/reports_test.go` via TestProjectReportsDelivery, TestProjectReportsReplay, TestProjectReportsManual, TestProjectReportsRestart, TestProjectReportsBarrier, TestProjectReportsForeign.
- AC-PROJECTS-WORKERS-001.3 in `apps/backend/internal/projects/policy_test.go` via TestProjectPolicyLaunch, TestProjectPolicyResume, TestProjectPolicySwitch, TestProjectPolicyUnsupported.
- AC-PROJECTS-WORKERS-001.4 in `apps/backend/internal/projects/review_test.go` via TestProjectReviewCreate, TestProjectReviewRace, TestProjectReviewOrdinary, TestProjectReviewIneligible.
- AC-PROJECTS-WORKERS-001.5 in `apps/backend/internal/projects/archive_test.go` via TestProjectArchiveSafe, TestProjectArchiveDirty, TestProjectArchiveCancel, TestProjectArchiveRecovery, TestProjectArchiveOwnership, TestProjectArchiveParent.

## E2E tests

Run the named journeys above in apps/web/e2e/tests/projects/agent-projects.spec.ts
(chromium) and mobile-agent-projects.spec.ts (mobile-chrome). Record screenshots,
trace IDs and backend observations for each state. Mocked providers cannot
qualify enforcement. Repeat the two-worker journey with live Copilot ACP.

## Work orders

- [ ] [Task 01: Restore Agent Projects on current main](task-01-restore.md)
- [ ] [Task 02: Deliver worker reports and questions](task-02-reports.md)
- [ ] [Task 03: Verify coordinator delegation policy](task-03-policy.md)
- [ ] [Task 04: Review a specific worker revision](task-04-review.md)
- [ ] [Task 05: Recover safe worker archive](task-05-archive.md)

## Final review and QA

After all work orders review the combined diff against live main. Run the
complete backend suite, web checks and both managed Projects suites. Follow
one live two-worker project through questions, revision, archive and restart
on desktop and phone. Capture screenshots and outstanding route limitations
separately from work-order evidence.

## Verification results

The changed web test set passed 312 tests across 30 files. Type checking,
changed-file lint, locale parity and the new-code translation guard passed.
The project service, MCP catalog and launch policy have targeted Go coverage.
All eight desktop and tablet browser tests passed with the mock provider.
All three phone tests passed together after switching the navigation test
to the current Views menu. Desktop QA also opened
the accepted report from project history and checked its artifacts.
Live Copilot
qualification, full-suite verification and per-scenario visual evidence
remain outstanding. Enforced mode remains unavailable on unverified routes.

## Risks

MCP catalog restrictions alone cannot confine a native provider. Archive
must retain work whenever ownership or durable publication is uncertain.
