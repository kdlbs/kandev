---
id: "01-pin-profiles"
specification_version: 1
title: "Pin workflow profiles and route from the pin"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-WORKFLOW-PROFILE-PINNING-001
acceptance_criteria:
  - AC-TASKS-WORKFLOW-PROFILE-PINNING-001.1
  - AC-TASKS-WORKFLOW-PROFILE-PINNING-001.2
  - AC-TASKS-WORKFLOW-PROFILE-PINNING-001.3
  - AC-TASKS-WORKFLOW-PROFILE-PINNING-001.4
  - AC-TASKS-WORKFLOW-PROFILE-PINNING-001.5
  - AC-TASKS-WORKFLOW-PROFILE-PINNING-001.6
  - AC-TASKS-WORKFLOW-PROFILE-PINNING-001.7
  - AC-TASKS-WORKFLOW-PROFILE-PINNING-001.8
system_design:
  - ../../specs/tasks/system-design/workflow-step-profile-pinning.md
---

# Task 01: Pin workflow profiles and route from the pin

## Summary

The first admitted agent start records the workflow's profiles on the task. All
later routing uses that record, so a settings edit no longer replaces a session.

## In scope

- The typed record, column, migration, scans, and task DTO field.
- The eligibility column, its insert value, and replayable upgrade classification.
- Write-once capture for eligible tasks.
- Recapture in the workflow-changing transaction for pinned tasks.
- One resolution order for start, ensure, move, session target, and preview.
- An inventory of first-launch callers and direct step-profile reads.

## Out of scope

- The move field, picker, and web changes.
- Changes to session policies, bindings, or creation-time replacements.

## Acceptance

- After Implement starts with profile A and Settings changes it to B, entering
  the step that targets Implement reuses the original session.
- Opened, queued, and previously started tasks have no pinned record. Deleting
  sessions before or after the upgrade does not make a started task eligible.
- Generic task updates and concurrent first starts cannot erase or replace it.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/backendapp/boot_state_mappers.go","apps/backend/internal/backendapp/boot_state_routes_test.go","apps/backend/internal/office/repository/sqlite/base_migrations.go","apps/backend/internal/office/repository/sqlite/migrations_priority_assignee_test.go","apps/backend/internal/orchestrator/event_handlers_workflow.go","apps/backend/internal/orchestrator/queue_send_now_test.go","apps/backend/internal/orchestrator/service.go","apps/backend/internal/orchestrator/session_ensure.go","apps/backend/internal/orchestrator/task_operations.go","apps/backend/internal/orchestrator/task_operations_test.go","apps/backend/internal/orchestrator/task_start_workflow_prompt_test.go","apps/backend/internal/orchestrator/watcher_auto_start_defaults_test.go","apps/backend/internal/orchestrator/workflow_completing_step_session_test.go","apps/backend/internal/orchestrator/workflow_move_preview.go","apps/backend/internal/orchestrator/workflow_move_preview_test.go","apps/backend/internal/orchestrator/workflow_profile_pinning.go","apps/backend/internal/orchestrator/workflow_profile_pinning_start_test.go","apps/backend/internal/orchestrator/workflow_profile_pinning_test.go","apps/backend/internal/orchestrator/workflow_revision.go","apps/backend/internal/orchestrator/workflow_session_target.go","apps/backend/internal/orchestrator/workflow_session_target_test.go","apps/backend/internal/persistence/storeconformance/testdata/upgrades/v0.93.0/manifest.json","apps/backend/internal/task/dto/dto.go","apps/backend/internal/task/models/models.go","apps/backend/internal/task/models/workflow_profile_snapshot.go","apps/backend/internal/task/models/workflow_profile_snapshot_test.go","apps/backend/internal/task/repository/interface.go","apps/backend/internal/task/repository/sqlite/base_migrations.go","apps/backend/internal/task/repository/sqlite/base_schema.go","apps/backend/internal/task/repository/sqlite/step_transitions.go","apps/backend/internal/task/repository/sqlite/task.go","apps/backend/internal/task/repository/sqlite/workflow_profile_pinning_migration_test.go","apps/backend/internal/task/repository/sqlite/workflow_profile_snapshot.go","apps/backend/internal/task/repository/sqlite/workflow_profile_snapshot_test.go","docs/decisions/2026-12-28-task-workflow-profile-pinning.md","docs/specs/tasks/requirements/workflow-profile-session-lifecycle.md","docs/specs/tasks/system-design/workflow-profile-session-lifecycle.md"],"scenarios":[{"id":"settings-edit-reuses-session","ac":["AC-TASKS-WORKFLOW-PROFILE-PINNING-001.1","AC-TASKS-WORKFLOW-PROFILE-PINNING-001.2"],"owner":"01-pin-profiles","setup":"task started; Implement ran with profile A; a later step targets Implement","action":"change Implement and the workflow default to profile B, then enter the later step","expected":"the original Implement session is selected and no session is created","check":"orchestrator Go test","surfaces":[]},{"id":"capture-boundary","ac":["AC-TASKS-WORKFLOW-PROFILE-PINNING-001.3","AC-TASKS-WORKFLOW-PROFILE-PINNING-001.4"],"owner":"01-pin-profiles","setup":"one opened task and one capacity-deferred task inserted as eligible, and one task classified live","action":"edit the workflow profile, then start each task","expected":"the first two pin the edited profile only when admitted; the live task stays unpinned","check":"orchestrator and repository Go tests","surfaces":[]},{"id":"legacy-session-deletion","ac":["AC-TASKS-WORKFLOW-PROFILE-PINNING-001.4"],"owner":"01-pin-profiles","setup":"legacy database with: a started task whose sessions were deleted before the upgrade; a started task whose last session is deleted after it; a prepared-only task with its session present; a prepared-only task whose session was deleted","action":"upgrade, replay the classification after an interruption, perform the later deletion, then start every task","expected":"both started tasks and the ambiguous deleted-prepared task stay unpinned; the prepared-only control with its session pins","check":"repository migration and orchestrator Go tests on SQLite and PostgreSQL","surfaces":[]},{"id":"live-edits-and-workflow-change","ac":["AC-TASKS-WORKFLOW-PROFILE-PINNING-001.5","AC-TASKS-WORKFLOW-PROFILE-PINNING-001.6"],"owner":"01-pin-profiles","setup":"pinned and unpinned tasks","action":"edit a prompt, add a step, then change each task to another workflow and back","expected":"prompt and new step apply; only the pinned task records current destination profiles","check":"orchestrator and repository Go tests","surfaces":[]},{"id":"durable-and-visible-errors","ac":["AC-TASKS-WORKFLOW-PROFILE-PINNING-001.7","AC-TASKS-WORKFLOW-PROFILE-PINNING-001.8"],"owner":"01-pin-profiles","setup":"two concurrent first starts, a stale task update, a reopened database, and a disabled pinned profile","action":"complete the writes and enter the step","expected":"one unchanged record; the disabled profile reports an error without fallback","check":"repository and orchestrator Go tests on SQLite and PostgreSQL","surfaces":[]}]}
```

## Verification

Write `settings-edit-reuses-session` first and record its failure. PostgreSQL
coverage requires `KANDEV_TEST_POSTGRES_DSN`; report it as blocked if unset.

```bash
(cd apps/backend && go test -trimpath ./internal/task/models ./internal/task/repository/sqlite -run 'WorkflowProfileSnapshot|WorkflowProfilePinning|WorkflowAgentOverrides|WorkflowChange' -count=1)
(cd apps/backend && go test -trimpath ./internal/orchestrator -run 'WorkflowProfilePinning|Pinned|PreparedSessionFirstStart|WorkflowSessionTarget|WorkflowMovePreview' -count=1)
(cd apps/backend && go run ./cmd/sqlguard ./internal)
(cd apps/backend && test -n "$KANDEV_TEST_POSTGRES_DSN" && go test -trimpath -race ./internal/persistence/storeconformance -count=1)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- The scenario inputs above.
- The upgrade fixture and manifest under
  `apps/backend/internal/persistence/storeconformance/testdata/upgrades/`.

## Dependencies

None.

## Risks

- `startTask` resolves a profile before admission. Resolve again after capture.
- Follow the existing PostgreSQL order: hierarchy, steps, then the task row.
- Classification must run after every evidence table exists and before any start.
- New query text must preserve positional task scans in every projection.

## Parallelism

`sequential`

## Inputs

- Design: Pinned record, Pin eligibility, Capture, Resolution, and Workflow change.
- `workflow_agent_overrides.go` for encoding and `recordStepTransition` for recapture.
- `prepareWorkflowInitialSessionTx` for ad hoc filtering and write-once behavior.

## Results

```json
[{"id":"settings-edit-reuses-session","attempt":1,"revision":"1cb520908f23b6ec63493dcc0136c6d24c5adae9+working-tree","digest":"e8f16ac0814be496550382cced894de9c971c89e105fe78f6750aaab8a461f52","observed":"Pinned resolution uses the captured Implement profile after live Settings edits; TestPinnedTaskContinuesOriginalSessionAfterSettingsEdit reuses the original session, and the desktop E2E settings-edit journey chooses Profile B and continues its session at PR.","evidence":["/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/logs/go-task01-orchestrator.log","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/logs/e2e-desktop.log","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/results-summary.md"],"sha256":{"/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/logs/go-task01-orchestrator.log":"347b582af81f949a49ccaeab93c7e0a1b14d81247298c93a01253073cfb6a694","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/logs/e2e-desktop.log":"de500b6086812b75d7900200905c83408a7a421afeff3f2e5cddb66934291898","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/results-summary.md":"e57f437ace6448f21491ff9241c5458a8cb86777b24df9e3cfbe78e0d7f5c839"},"verdict":"pass"},{"id":"capture-boundary","attempt":1,"revision":"1cb520908f23b6ec63493dcc0136c6d24c5adae9+working-tree","digest":"e8f16ac0814be496550382cced894de9c971c89e105fe78f6750aaab8a461f52","observed":"Capture tests confirm write-once capture, skip for ad hoc/live tasks, admitted-start capture, preservation across generic task updates, and the orchestrator capture hook; TestCaptureWorkflowProfileSnapshotIsWriteOnce... and skips test passed.","evidence":["/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/logs/go-task01-repo.log","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/logs/go-task01-orchestrator.log","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/results-summary.md"],"sha256":{"/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/logs/go-task01-repo.log":"87866b64077cad6f0ce48a54f57a1e48f7db153e0aafd3a46aa9687508c520ec","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/logs/go-task01-orchestrator.log":"347b582af81f949a49ccaeab93c7e0a1b14d81247298c93a01253073cfb6a694","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/results-summary.md":"e57f437ace6448f21491ff9241c5458a8cb86777b24df9e3cfbe78e0d7f5c839"},"verdict":"pass"},{"id":"legacy-session-deletion","attempt":1,"revision":"1cb520908f23b6ec63493dcc0136c6d24c5adae9+working-tree","digest":"e8f16ac0814be496550382cced894de9c971c89e105fe78f6750aaab8a461f52","observed":"Legacy classification tests cover unstarted, prepared, prepared-deleted, started, started-with-deleted-session, and start-attempt cases on SQLite and PostgreSQL; replay leaves classified rows unchanged and upgraded eligible tasks pin at next start.","evidence":["/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/logs/go-task01-repo.log","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/logs/storeconformance-postgres-race.log","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/results-summary.md"],"sha256":{"/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/logs/go-task01-repo.log":"87866b64077cad6f0ce48a54f57a1e48f7db153e0aafd3a46aa9687508c520ec","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/logs/storeconformance-postgres-race.log":"a5815c39b59f52ebe561e69b3ad94c40bb3481bc0c0c52953794c2ac962e1441","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/results-summary.md":"e57f437ace6448f21491ff9241c5458a8cb86777b24df9e3cfbe78e0d7f5c839"},"verdict":"pass"},{"id":"live-edits-and-workflow-change","attempt":1,"revision":"1cb520908f23b6ec63493dcc0136c6d24c5adae9+working-tree","digest":"e8f16ac0814be496550382cced894de9c971c89e105fe78f6750aaab8a461f52","observed":"Prompt/profile edits and steps added after capture resolve live; TestWorkflowChangeRecapturesPinnedTaskSnapshot recaptures only pinned tasks, while unpinned tasks stay live through workflow change.","evidence":["/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/logs/go-task01-repo.log","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/logs/go-task01-orchestrator.log","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/results-summary.md"],"sha256":{"/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/logs/go-task01-repo.log":"87866b64077cad6f0ce48a54f57a1e48f7db153e0aafd3a46aa9687508c520ec","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/logs/go-task01-orchestrator.log":"347b582af81f949a49ccaeab93c7e0a1b14d81247298c93a01253073cfb6a694","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/results-summary.md":"e57f437ace6448f21491ff9241c5458a8cb86777b24df9e3cfbe78e0d7f5c839"},"verdict":"pass"},{"id":"durable-and-visible-errors","attempt":1,"revision":"1cb520908f23b6ec63493dcc0136c6d24c5adae9+working-tree","digest":"e8f16ac0814be496550382cced894de9c971c89e105fe78f6750aaab8a461f52","observed":"Write-once capture rejects malformed records and keeps snapshot durability across updates; pinned resolution never falls back to live defaults, and existing profile-not-found guidance maps visible errors. SQLite/PostgreSQL repo and orchestrator checks passed.","evidence":["/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/logs/go-task01-repo.log","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/logs/go-task01-orchestrator.log","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/results-summary.md"],"sha256":{"/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/logs/go-task01-repo.log":"87866b64077cad6f0ce48a54f57a1e48f7db153e0aafd3a46aa9687508c520ec","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/logs/go-task01-orchestrator.log":"347b582af81f949a49ccaeab93c7e0a1b14d81247298c93a01253073cfb6a694","/home/worker/.cache/kdev-control/runs/wsp-pinning-20261228/results-summary.md":"e57f437ace6448f21491ff9241c5458a8cb86777b24df9e3cfbe78e0d7f5c839"},"verdict":"pass"},{"id":"settings-edit-reuses-session","attempt":2,"revision":"7dd2f772fc0447c82a0b15f27316aabdd4d0e8d7+working-tree","digest":"5adea9d3277bf9f29f7bcda600f003fe9e6dc0813de693a5fd538e73c162e239","observed":"The original Implement session is reused after Settings changes; a session prepared before the first start runs the recorded profile.","evidence":["/home/worker/.cache/kdev-control/runs/pin-fix-20261228/go-orchestrator.log","/home/worker/.cache/kdev-control/runs/pin-fix-20261228/orchfinal.log"],"verdict":"pass","resolution":"Rerun after the review fixes and the rebase; replaces attempt 1.","sha256":{"/home/worker/.cache/kdev-control/runs/pin-fix-20261228/go-orchestrator.log":"c76642bd52e59a1a5e3f74210e5e8a05b2cb1448744495ad67ca934e468ebc32","/home/worker/.cache/kdev-control/runs/pin-fix-20261228/orchfinal.log":"c6e1d53044cec3228bfcfbf69e44dff1b4117d86e474652090707d96122430eb"}},{"id":"capture-boundary","attempt":2,"revision":"7dd2f772fc0447c82a0b15f27316aabdd4d0e8d7+working-tree","digest":"5adea9d3277bf9f29f7bcda600f003fe9e6dc0813de693a5fd538e73c162e239","observed":"Capture is write-once, skips ad hoc, live, and missing-workflow tasks, and happens at the admitted start, including a prompt that first starts a prepared session.","evidence":["/home/worker/.cache/kdev-control/runs/pin-fix-20261228/go-pg-repo.log","/home/worker/.cache/kdev-control/runs/pin-fix-20261228/go-orchestrator.log"],"verdict":"pass","resolution":"Rerun after the review fixes and the rebase; replaces attempt 1.","sha256":{"/home/worker/.cache/kdev-control/runs/pin-fix-20261228/go-pg-repo.log":"40d0fe45fff180f2329f3aa3f5beddd7133448e8360eb10db937ddf8dc0468db","/home/worker/.cache/kdev-control/runs/pin-fix-20261228/go-orchestrator.log":"c76642bd52e59a1a5e3f74210e5e8a05b2cb1448744495ad67ca934e468ebc32"}},{"id":"legacy-session-deletion","attempt":2,"revision":"7dd2f772fc0447c82a0b15f27316aabdd4d0e8d7+working-tree","digest":"5adea9d3277bf9f29f7bcda600f003fe9e6dc0813de693a5fd538e73c162e239","observed":"Classification keeps started tasks live and replay leaves classified rows unchanged after the start evidence is erased, on SQLite and PostgreSQL.","evidence":["/home/worker/.cache/kdev-control/runs/pin-fix-20261228/go-pg-repo.log","/home/worker/.cache/kdev-control/runs/pin-fix-20261228/go-pg-conformance.log"],"verdict":"pass","resolution":"Rerun after the review fixes and the rebase; replaces attempt 1.","sha256":{"/home/worker/.cache/kdev-control/runs/pin-fix-20261228/go-pg-repo.log":"40d0fe45fff180f2329f3aa3f5beddd7133448e8360eb10db937ddf8dc0468db","/home/worker/.cache/kdev-control/runs/pin-fix-20261228/go-pg-conformance.log":"ccad1ae24fe6574766863876a799cadd22986a30e3fc0927c5d73de99bf1e8b7"}},{"id":"live-edits-and-workflow-change","attempt":2,"revision":"7dd2f772fc0447c82a0b15f27316aabdd4d0e8d7+working-tree","digest":"5adea9d3277bf9f29f7bcda600f003fe9e6dc0813de693a5fd538e73c162e239","observed":"Steps added after capture resolve live; a workflow change recaptures only pinned tasks on SQLite and PostgreSQL.","evidence":["/home/worker/.cache/kdev-control/runs/pin-fix-20261228/go-pg-repo.log","/home/worker/.cache/kdev-control/runs/pin-fix-20261228/go-orchestrator.log"],"verdict":"pass","resolution":"Rerun after the review fixes and the rebase; replaces attempt 1.","sha256":{"/home/worker/.cache/kdev-control/runs/pin-fix-20261228/go-pg-repo.log":"40d0fe45fff180f2329f3aa3f5beddd7133448e8360eb10db937ddf8dc0468db","/home/worker/.cache/kdev-control/runs/pin-fix-20261228/go-orchestrator.log":"c76642bd52e59a1a5e3f74210e5e8a05b2cb1448744495ad67ca934e468ebc32"}},{"id":"durable-and-visible-errors","attempt":2,"revision":"7dd2f772fc0447c82a0b15f27316aabdd4d0e8d7+working-tree","digest":"5adea9d3277bf9f29f7bcda600f003fe9e6dc0813de693a5fd538e73c162e239","observed":"The record survives generic updates and repeat captures on both databases; malformed or unavailable profiles return errors without a fallback.","evidence":["/home/worker/.cache/kdev-control/runs/pin-fix-20261228/go-pg-repo.log","/home/worker/.cache/kdev-control/runs/pin-fix-20261228/go-orchestrator.log"],"verdict":"pass","resolution":"Rerun after the review fixes and the rebase; replaces attempt 1.","sha256":{"/home/worker/.cache/kdev-control/runs/pin-fix-20261228/go-pg-repo.log":"40d0fe45fff180f2329f3aa3f5beddd7133448e8360eb10db937ddf8dc0468db","/home/worker/.cache/kdev-control/runs/pin-fix-20261228/go-orchestrator.log":"c76642bd52e59a1a5e3f74210e5e8a05b2cb1448744495ad67ca934e468ebc32"}}]
```
