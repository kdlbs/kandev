---
created: 2026-12-28
status: implemented
requirements:
  - REQ-TASKS-AD-HOC-SESSION-PROMPTS-001
  - REQ-TASKS-AD-HOC-SESSION-PROMPTS-002
system_design:
  - ../../specs/tasks/system-design/ad-hoc-session-prompts.md
legacy_specs: []
---

# Preserve ad hoc session prompts

## Overview

The reported New session preview contained the user's design request. The
first stored message and raw ACP user chunk instead contained the Review & QA
template. The attachment survived. Fix creation first, then consume the same
durable distinction when selecting a later workflow recipient.

## Scope

### In scope

Protect direct input, deferred launches, recovery and automatic delivery.
Preserve existing completion capabilities, including automatic actions.

### Out of scope

Retroactive repair, layout changes, new permissions and changing workflow
configuration. Publication is deferred to the assigned PR step.

## Decisions

The user confirmed an auxiliary agent may advance the workflow. Preserve
existing source checks. An auxiliary session can advance an eligible
unrouted step. Routed steps retain exclusive owner guards for signals and
automatic completion. A missing required owner still blocks signals. Treat explicit workflow assignment as entry-specific.
The tasks system owns this boundary because it selects workflow destinations
and composes task input. See [requirements](../../specs/tasks/requirements/ad-hoc-session-prompts.md)
and [design](../../specs/tasks/system-design/ad-hoc-session-prompts.md).

## Technical approach

1. Distinguish New session in buildStartRequest with optional ad_hoc.
   Persist purpose on insertion and in deferred payloads. In task_operations.go
   skip the inferred prompt step and source binding for auxiliary launches.
   Use the same direct branch in initial_recovery_prompt.go. Leave ordinary
   start defaults intact for existing callers. No schema change.
2. In workflow_session_target.go and workflow_auto_start_admission.go
   resolve and recheck the managed recipient independently of the event source.
   Keep the existing workflow completion and handoff machinery.

| Boundary | Expected evidence |
| --- | --- |
| ACP including early acceptance | Mock launch captures visible input once and trusted references separately |
| Passthrough with synchronous start | Same user text with no hidden reference blocks |
| Legacy requests without purpose | Existing ordinary start tests stay green |
| Unknown or stale workflow destination | No fallback to an unrelated primary, existing recovery or start error |

### Additional boundaries

Task 01 validates explicit and inferred intent before side effects, bypasses
step profile and description fallbacks, and seeds a durable submission before
acknowledging a new tab. DirectPrompt belongs to the submission on borrowed
rows. Task 02 applies the same destination eligibility during preview,
manual moves, initial selection, promotion and turn-start actions. Personal
Chat input stays with the initiating session through profile switches.
New session from recovery or empty states follows the same contract.
Conversation forks remain outside this change.

## Tests

Extend these orchestrator fixtures. Exact commands and evidence are in each order.

- AC-TASKS-AD-HOC-SESSION-PROMPTS-001.1 in task_start_workflow_prompt_test.go via TestAdHocLaunch
- AC-TASKS-AD-HOC-SESSION-PROMPTS-001.2 in task_start_workflow_prompt_test.go via TestAdHocPrepared
- AC-TASKS-AD-HOC-SESSION-PROMPTS-001.3 in ceiling_spawn_binding_test.go via TestAdHocReplay
- AC-TASKS-AD-HOC-SESSION-PROMPTS-002.1 in workflow_start_prompt_fencing_test.go via TestAdHocDestination
- AC-TASKS-AD-HOC-SESSION-PROMPTS-002.2 in spawn_session_workflow_binding_test.go via TestAdHocCompletion
- AC-TASKS-AD-HOC-SESSION-PROMPTS-002.3 in spawn_session_workflow_binding_test.go via TestAdHocControls

- AC-TASKS-AD-HOC-SESSION-PROMPTS-001.4 in handlers/handlers_test.go via TestAdHocValidation and new-session-form-actions.test.ts for both launch modes.
- AC-TASKS-AD-HOC-SESSION-PROMPTS-001.5 in fresh_start_submission_review_test.go via TestAdHocReceipt.
- AC-TASKS-AD-HOC-SESSION-PROMPTS-002.2 in mcp/handlers/step_complete_self_started_test.go via TestSelfStartedOwnerRefusals alongside TestAdHocOwnerGuard and TestAdHocCompletion.
- AC-TASKS-AD-HOC-SESSION-PROMPTS-002.4 in service_workflow_event_source_test.go and workflow_start_prompt_fencing_test.go via TestAdHocMove and TestAdHocSelection.
- AC-TASKS-AD-HOC-SESSION-PROMPTS-002.5 in message_handlers_initial_task_brief_test.go and workflow_turn_start_profile_error_test.go via TestAdHocChat and TestAdHocTurnStart.
- AC-TASKS-AD-HOC-SESSION-PROMPTS-001.6 in spawn_session_workflow_binding_test.go and handlers_test.go via TestAdHocOfficeLaunchRejectsBeforeReusingSession and TestAdHocLaunchErrorsUseValidationCode.

## E2E tests

Task 02 owns AC-TASKS-AD-HOC-SESSION-PROMPTS-001.1 in apps/web/e2e/tests/session/new-session-dialog.spec.ts
(chromium) and mobile-new-session-dialog.spec.ts (mobile-chrome).
Review sent and reloaded content on both devices. Rendering and layout are unchanged.
All other scenarios inspect service boundaries. No provider credentials required.

## Work orders

- [x] [Preserve ad hoc input through launch and replay](task-01-direct-launch.md)
- [x] [Route workflow prompts independently of the triggering tab](task-02-managed-delivery.md)
- [x] [Keep the chosen primary session and restore helper launch defaults](task-03-keep-primary-selection.md)

## Verification results

Focused Go checks passed across six packages. Race-enabled SQLite and PostgreSQL checks, store conformance, SQL guard, 17 web unit tests, 8 desktop and 5 phone browser tests passed. The mock agent echoed the direct request. Reopening the exact session preserved one user message and the screenshot. Documentation and specification checks passed.

## Risks

The incident confirms replacement on fresh start. Prepared launch, recovery,
queue replay and destination selection are source-derived risks to exercise
before changing each path. Profile selection and primary status cannot prove
workflow ownership. Old clients and historical rows lack explicit purpose.
