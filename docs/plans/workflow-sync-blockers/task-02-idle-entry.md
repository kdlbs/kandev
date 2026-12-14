---
id: "02-idle-entry"
title: "Guarantee idle cross-workflow entry"
status: done
wave: 2
depends_on: ["01-blocker-status"]
plan: "plan.md"
requirements:
  - REQ-TASKS-SYNC-BLOCKERS-001
system_design:
  - ../../specs/tasks/system-design/workflow-sync-blockers.md
acceptance_criteria:
  - AC-TASKS-SYNC-BLOCKERS-001.3
---

# Task 02: Guarantee idle cross-workflow entry

## Summary and scope

Exercise workflow_change together with skip_step_prompt and no instructions.
Check recipient validation and guard deferred launch before it can consume
intent. Preserve normal move behavior.

## Out of scope

Bulk actions and changes to provider selection or permanent step configuration.

## Acceptance

- TestWorkflowChangeIdleEntry in task/service/change_workflow_test.go proves valid placement, revision conflict handling and queue option retention.
- TestIdleWorkflowChangeBeforeDeferredLaunch in orchestrator/event_handlers_workflow_move_override_findings_test.go asserts zero launch calls, new sessions and turns for direct and promoted entries with and without a session, including deferred intent. Check marker cleanup, duplicate delivery, manual start and a normal next entry.

## Verification

Run from the repository root.

```bash
make -C apps/backend test
```

## Files likely touched

Under apps/backend/internal, task/service/service_workflow.go,
orchestrator/event_handlers_workflow.go, orchestrator/workflow_move_preview.go,
workflow/move/overlay.go and tests above.

## Dependencies

Task 01 must pass first.

## Risks

A suppressed prompt alone can leave a deferred launch eligible. Record lifecycle cases and observed side effects in Results.

## Parallelism

sequential

## Inputs

[Requirement](../../specs/tasks/requirements/workflow-sync-blockers.md) and
[design](../../specs/tasks/system-design/workflow-sync-blockers.md), criteria 3.

## Results

Done. Workflow changes accept `skip_step_prompt` through the existing entry
options transport, keep it on the queued-move marker for WIP promotion, and
return it in the move result. The sessionless entry path now reads and consumes
the marker before checking deferred launch intent, so a suppressed entry
creates no session or run while the deferred intent remains available to a
later eligible entry. Tests cover valid placement, revision conflicts, queue
retention, direct moves and promoted entries with a pre-existing deferred
launch. Existing office, queue-promotion and ordinary move cases still pass.

Verification: `go build ./...` passed; `go test ./internal/task/service`
passed; `go test ./internal/orchestrator -run
'TestIdleWorkflowChange|TestOfficeAutoStart|TestQueuePromotionExistingSession'`
passed; desktop and mobile blocker E2E flows passed.

The local full backend run stopped because the build cache lacked imported
packages. The [backend CI gate](https://github.com/kdlbs/kandev/actions/runs/49378013780/job/151989935366)
passed for implementation commit `444168cc3f5e`. Subsequent changes require
fresh CI results.
