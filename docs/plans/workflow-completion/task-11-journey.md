---
id: "11-journey"
specification_version: 1
title: "Replay routed review through verified delivery"
status: done
wave: 5
depends_on:
  - 01-owner
  - 02-conditions
  - 03-provider
  - 04-commit
  - 05-editor
  - 06-wait
  - 07-process
  - 08-interrupt
  - 09-revision
  - 10-dedup
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-STEP-AUTHORITY-001
  - REQ-TASKS-STEP-AUTHORITY-002
  - REQ-TASKS-STEP-AUTHORITY-003
  - REQ-TASKS-STEP-AUTHORITY-004
  - REQ-TASKS-STEP-AUTHORITY-005
  - REQ-TASKS-STEP-AUTHORITY-006
  - REQ-TASKS-STEP-AUTHORITY-007
  - REQ-TASKS-STEP-AUTHORITY-008
  - REQ-TASKS-STEP-AUTHORITY-009
  - REQ-TASKS-STEP-AUTHORITY-010
acceptance_criteria:
  - AC-TASKS-STEP-AUTHORITY-001.1
  - AC-TASKS-STEP-AUTHORITY-001.2
  - AC-TASKS-STEP-AUTHORITY-002.1
  - AC-TASKS-STEP-AUTHORITY-003.1
  - AC-TASKS-STEP-AUTHORITY-003.2
  - AC-TASKS-STEP-AUTHORITY-003.3
  - AC-TASKS-STEP-AUTHORITY-004.1
  - AC-TASKS-STEP-AUTHORITY-004.2
  - AC-TASKS-STEP-AUTHORITY-005.1
  - AC-TASKS-STEP-AUTHORITY-005.2
  - AC-TASKS-STEP-AUTHORITY-005.3
  - AC-TASKS-STEP-AUTHORITY-005.4
  - AC-TASKS-STEP-AUTHORITY-005.5
  - AC-TASKS-STEP-AUTHORITY-006.1
  - AC-TASKS-STEP-AUTHORITY-007.1
  - AC-TASKS-STEP-AUTHORITY-008.1
  - AC-TASKS-STEP-AUTHORITY-009.1
  - AC-TASKS-STEP-AUTHORITY-010.1
system_design:
  - ../../specs/tasks/system-design/workflow-completion.md
  - ../../specs/tasks/system-design/workflow-completion-continuity.md
---

# Task 11 — Replay routed review through verified delivery

## Summary

Build the shared mock-agent journey with real persisted routing, a scripted integration endpoint and fake clock. Inspect board, task, conversation and transition history after reload.

## In scope

Independently reproduce [UI-01a–k](editor-guide.md#reference-gallery) using the documented fixtures through visible UI controls on both projects. Compare 22 fresh captures to the paired references after fonts settle. Record deviations and read back saved IDs and actions. Test the final-step eligibility exception separately. Verify defaults and task recovery outside the reference fixture.

Replay the complete UTC trace through the Go engine on SQLite and isolated multi-connection PostgreSQL. Run managed desktop and phone E2E for workflow settings, review, wait interruption and delivery. Perform rendered UI review of keyboard and touch recovery, focus, clipping, contrast, status announcements and persisted readback. Record the assigned reviewer’s independent verdict separately.

## Out of scope

Live providers, publication and reviewer verdicts.

## Acceptance

- Independent review remains effective, one current move reaches the destination, no duplicate wake and no regression for default workflows.

## ASCII UI preview

UI-01 | Step editor | AC-TASKS-STEP-AUTHORITY-005.1, 005.3, 005.4, 005.5

[Implementation guide and 11 paired states](editor-guide.md) · [Desktop](references/overview-desktop.png) · [Phone](references/overview-phone.png)

```text
In Progress [pencil]  Start step                      [...]
Start [automatically v] with [the default agent v]
Instructions                                    Templates
[Implement the requested changes and run the relevant tests.]
When [PR is ready and checks pass v] move to [Review v]
+ Add rule
> Step settings                             Limit 3 tasks

Phone
In Progress [pencil] Start step [...]
Start [automatically v]
with [the default agent v]
Instructions                Templates
[Implement the requested changes ...]
When [PR is ready and checks pass v]
move to [Review v]
+ Add rule
> Step settings         Limit 3 tasks
```

UI-01a shows an example saved rule. Untouched steps keep their actual values. UI-01b–e cover agent, presets, Custom conditions and Add rule. Open a desktop popover or phone sheet from the selected phrase. Done closes Custom conditions. Reset clears only the PR policy. UI-01f–j expose five settings groups. UI-01k keeps a conflict visible and unsaved until repaired. Follow the PNGs and guide for copy, geometry and interaction.

UI-02 | Selected task, near conversation status | AC-TASKS-STEP-AUTHORITY-005.2

```text
Waiting for required checks   [PR #42]   [Check again]
Expected a ready PR. This PR is a draft. [View PR]
Cannot read checks. Ask a maintainer for access. [Retry]
Several PRs match. [Choose linked PR v]
Checking...   [Retry disabled]
Checks passed
```

UI-03 | Phone task recovery | AC-TASKS-STEP-AUTHORITY-005.2

```text
Waiting for required checks
[PR #42]   [Check again]
```

Wrap status above reachable actions. Announce each change once and preserve focus. Check both themes at 1250×910 and 390×844, plus a short phone viewport.

[Combined preview](plan.md#ascii-ui-preview)

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/orchestrator/workflow_session_target.go",
    "apps/backend/internal/orchestrator/workflow_profile_session_lifecycle.go",
    "apps/backend/internal/orchestrator/step_completion_entry.go",
    "apps/backend/internal/orchestrator/event_handlers_step_completion.go",
    "apps/backend/internal/orchestrator/event_handlers_workflow.go",
    "apps/backend/internal/orchestrator/native_async_step_completion.go",
    "apps/backend/internal/orchestrator/stuck_signal_watchdog.go",
    "apps/backend/internal/orchestrator/workflow_store.go",
    "apps/backend/internal/mcp/handlers/handlers.go",
    "apps/backend/internal/mcp/handlers/step_completion_entry.go",
    "apps/backend/internal/mcp/server/handlers.go",
    "apps/backend/internal/task/models/step_completion_entry.go",
    "apps/backend/internal/task/models/step_completion_outcomes.go",
    "apps/backend/internal/task/repository/sqlite/session_primary.go",
    "apps/backend/internal/task/repository/sqlite/session.go",
    "apps/backend/internal/task/repository/sqlite/step_completion_entry.go",
    "apps/backend/internal/task/repository/sqlite/task.go",
    "apps/backend/internal/task/repository/sqlite/step_completion_entry_postgres_test.go",
    "apps/backend/internal/orchestrator/step_completion_outcomes_acceptance_test.go",
    "apps/backend/internal/mcp/handlers/step_complete_outcomes_test.go",
    "apps/backend/internal/orchestrator/workflow_owner_test.go",
    "apps/backend/internal/mcp/handlers/step_complete_outcomes.go",
    "apps/backend/internal/workflow/models/completion_conditions.go",
    "apps/backend/internal/workflow/models/models.go",
    "apps/backend/internal/workflow/models/export.go",
    "apps/backend/internal/workflow/controller/controller.go",
    "apps/backend/internal/workflow/service/service.go",
    "apps/backend/internal/workflow/service/sync_apply.go",
    "apps/backend/internal/workflow/repository/sqlite.go",
    "apps/backend/internal/task/repository/sqlite/workflow_conditions.go",
    "apps/backend/internal/workflow/repository/workspace_clone.go",
    "apps/backend/internal/workflow/models/export_test.go",
    "apps/backend/internal/workflow/repository/workflow_conditions_test.go",
    "docs/public/automation-and-mcp.md",
    "docs/public/workflow-import-export.md",
    "docs/public/tasks-and-workflows.md",
    "docs/public/workflow-tips.md",
    "apps/backend/internal/backendapp/task_change_request_read.go",
    "apps/backend/internal/backendapp/task_change_link_coordinator.go",
    "apps/backend/internal/github/check_selection.go",
    "apps/backend/internal/github/check_selection_test.go",
    "apps/backend/internal/github/client_helpers.go",
    "apps/backend/internal/github/client_helpers_test.go",
    "apps/backend/internal/github/rate_coordinator.go",
    "apps/backend/internal/github/poller.go",
    "apps/backend/internal/github/service_fork_ci_approval_review_event_test.go",
    "apps/backend/internal/github/completion_evidence.go",
    "apps/backend/internal/github/completion_ci.go",
    "apps/backend/internal/github/completion_budget.go",
    "apps/backend/internal/github/completion_budget_test.go",
    "apps/backend/internal/github/completion_provider.go",
    "apps/backend/internal/github/completion_rules.go",
    "apps/backend/internal/github/completion_rules_test.go",
    "apps/backend/internal/github/gh_client_commands_test.go",
    "apps/backend/internal/github/gh_client_completion_budget_test.go",
    "apps/backend/internal/github/gh_client_reads_test.go",
    "apps/backend/internal/github/gh_client_runtime_test.go",
    "apps/backend/internal/github/pat_client_test.go",
    "apps/backend/internal/github/pat_client_writes_test.go",
    "apps/backend/internal/github/token_client.go",
    "apps/backend/internal/github/models.go",
    "apps/backend/internal/backendapp/workflow_completion_provider.go",
    "apps/backend/internal/backendapp/workflow_provider_test.go",
    "apps/backend/internal/orchestrator/event_handlers_github_pr_workflow.go",
    "apps/backend/internal/orchestrator/event_handlers_workflow_queue.go",
    "apps/backend/internal/orchestrator/step_completion_receipt.go",
    "apps/backend/internal/workflow/engine/engine.go",
    "apps/backend/internal/task/repository/sqlite/task_queue_promotion_claim.go",
    "apps/backend/internal/orchestrator/event_handlers_step_completion_test.go",
    "apps/backend/internal/orchestrator/step_completion_handoff_entry_test.go",
    "apps/backend/internal/orchestrator/step_completion_outcomes_test.go",
    "apps/backend/internal/orchestrator/completion_verification.go",
    "apps/backend/internal/task/statussummary/model.go",
    "apps/backend/internal/task/statussummary/projector.go",
    "apps/backend/internal/orchestrator/workflow_commit_test.go",
    "apps/backend/internal/orchestrator/event_handlers_workflow_completion.go",
    "apps/backend/internal/task/models/workflow_completion.go",
    "apps/backend/internal/task/repository/interface.go",
    "apps/backend/internal/task/repository/repoerrors/errors.go",
    "apps/backend/internal/task/repository/sqlite/workflow_completion.go",
    "apps/backend/internal/task/repository/sqlite/workflow_completion_test.go",
    "apps/backend/internal/task/repository/sqlite/workflow_completion_postgres_test.go",
    "apps/backend/internal/task/repository/sqlite/workflow_completion_admission_test.go",
    "apps/backend/internal/task/service/workflow_completion.go",
    "apps/backend/internal/task/statussummary/workflow_completion.go",
    "apps/backend/internal/task/statussummary/workflow_completion_test.go",
    "apps/web/components/settings/workflow-pipeline-editor-step-actions.tsx",
    "apps/web/components/settings/workflow-step-draft-equality.ts",
    "apps/web/components/settings/workflow-step-equality.ts",
    "apps/web/components/task/task-state-icon.tsx",
    "apps/web/components/task/workflow-completion-status.tsx",
    "apps/web/lib/api/domains/workflow-api.ts",
    "apps/web/lib/types/backend.ts",
    "apps/web/lib/types/http.ts",
    "apps/web/lib/ssr/mapper.ts",
    "apps/web/lib/ws/handlers/workflows.ts",
    "apps/web/lib/state/slices/kanban/types.ts",
    "apps/web/app/settings/workspace/workflow-duplication.ts",
    "apps/web/src/locales/en/workflows.json",
    "apps/web/src/locales/fr/workflows.json",
    "apps/web/src/locales/ja/workflows.json",
    "apps/web/src/locales/ko/workflows.json",
    "apps/web/src/locales/pseudo/workflows.json",
    "apps/web/src/locales/pt-pt/workflows.json",
    "apps/web/src/locales/zh-cn/workflows.json",
    "apps/web/src/locales/zh-hk/workflows.json",
    "apps/web/src/locales/zh-tw/workflows.json",
    "apps/web/components/settings/workflow-step-equality.test.ts",
    "apps/backend/internal/mcp/server/server.go",
    "apps/backend/internal/orchestrator/messagequeue/service.go",
    "apps/backend/internal/orchestrator/messagequeue/repository_sqlite.go",
    "apps/backend/internal/orchestrator/messagequeue/external_queue_receipt_test.go",
    "apps/backend/internal/orchestrator/queue_idle_drain.go",
    "apps/backend/internal/orchestrator/restart_restore_queue.go",
    "apps/backend/internal/orchestrator/workflow_wait.go",
    "apps/backend/internal/task/models/workflow_wait.go",
    "apps/backend/internal/task/repository/sqlite/base_migrations.go",
    "apps/backend/internal/task/repository/sqlite/workflow_wait.go",
    "apps/backend/internal/task/repository/sqlite/workflow_wait_evaluation.go",
    "apps/backend/internal/task/repository/sqlite/workflow_wait_dispatch.go",
    "apps/backend/internal/task/repository/sqlite/workflow_wait_test.go",
    "apps/backend/internal/orchestrator/workflow_wait_test.go",
    "apps/backend/internal/task/handlers/process_handlers.go",
    "apps/backend/internal/agent/runtime/agentctl/client_process.go",
    "apps/backend/internal/orchestrator/workflow_process_test.go",
    "apps/backend/internal/orchestrator/task_operations.go",
    "apps/backend/internal/orchestrator/messagequeue/admission.go",
    "apps/backend/internal/orchestrator/queued_dispatch.go",
    "apps/backend/internal/orchestrator/peer_message_clarification_delivery_test.go",
    "apps/backend/internal/orchestrator/queue_send_now.go",
    "apps/backend/internal/orchestrator/peer_message_initial_launch.go",
    "apps/backend/internal/orchestrator/workflow_interrupt_test.go",
    "apps/backend/internal/orchestrator/workflow_review_notice.go",
    "apps/backend/internal/task/repository/sqlite/review_candidate.go",
    "apps/backend/internal/orchestrator/workflow_revision_test.go",
    "apps/backend/internal/orchestrator/workflow_dedup_test.go",
    "apps/backend/internal/orchestrator/workflow_journey_test.go",
    "apps/web/e2e/fixtures/test-base.ts",
    "apps/web/e2e/helpers/api-client.ts",
    "apps/web/e2e/helpers/workflow-completion-fixture.ts",
    "apps/web/e2e/pages/workflow-settings-page.ts",
    "apps/web/e2e/tests/workflow/workflow-agent-switch-helpers.ts",
    "apps/web/e2e/tests/workflow/workflow-completion.spec.ts",
    "apps/web/e2e/tests/workflow/mobile-workflow-completion.spec.ts",
    "apps/backend/internal/mcp/server/core_registration.go",
    "apps/backend/internal/mcp/server/step_complete_outcomes_test.go",
    "apps/backend/internal/task/models/models.go",
    "apps/backend/internal/orchestrator/workflow_session_target_test.go",
    "apps/backend/internal/orchestrator/native_async_step_completion_test.go",
    "apps/backend/internal/task/repository/sqlite/step_completion_entry_test.go",
    "apps/backend/internal/task/repository/sqlite/completion_admission.go",
    "apps/backend/internal/task/repository/sqlite/completion_step_entry_test.go",
    "apps/backend/internal/task/repository/sqlite/completion_gates.go",
    "apps/backend/internal/task/repository/sqlite/step_transitions.go",
    "apps/backend/internal/orchestrator/executor/executor_execute.go",
    "apps/backend/internal/agentctl/server/api/builtin_mcp.go",
    "apps/backend/internal/mcp/server/workflow_invocation.go",
    "apps/backend/internal/task/repository/sqlite/turn_step_entry_stamp_test.go",
    "apps/backend/internal/task/repository/sqlite/turn_step_stamp_test.go",
    "apps/backend/internal/mcp/server/workflow_owner_test.go",
    "apps/backend/internal/task/repository/sqlite/base_schema.go",
    "apps/backend/internal/task/repository/sqlite/workspace_bootstrap.go",
    "apps/backend/internal/task/repository/sqlite/defaults.go",
    "apps/backend/internal/task/repository/sqlite/task_transfer.go",
    "apps/backend/internal/task/repository/sqlite/task_transfer_step_semantics.go",
    "apps/backend/internal/task/dto/dto.go",
    "apps/backend/internal/task/dto/converters.go",
    "apps/backend/internal/backendapp/boot_state_routes.go",
    "apps/backend/internal/workflow/stepevents/stepevents.go",
    "apps/backend/internal/mcp/handlers/config_workflow_handlers.go",
    "apps/backend/internal/mcp/server/config_handlers.go",
    "apps/backend/internal/task/handlers/external_management_http.go",
    "apps/backend/internal/settingscatalog/defaults.go",
    "apps/backend/config/workflows/loader.go",
    "apps/backend/internal/workflow/models/workflow_conditions_test.go",
    "apps/backend/internal/workflow/controller/workflow_conditions_test.go",
    "apps/backend/internal/workflow/service/workflow_conditions_test.go",
    "apps/backend/internal/task/repository/sqlite/workflow_conditions_test.go",
    "apps/backend/internal/backendapp/workflow_conditions_test.go",
    "apps/backend/internal/mcp/handlers/workflow_conditions_test.go",
    "apps/backend/internal/task/handlers/workflow_conditions_test.go",
    "apps/backend/internal/github/branch_protection.go",
    "apps/backend/internal/github/graphql.go",
    "apps/backend/internal/github/pat_client.go",
    "apps/backend/internal/github/gh_client.go",
    "apps/backend/internal/github/app_client.go",
    "apps/backend/internal/github/workflow_attention.go",
    "apps/backend/internal/github/service_pr_workflow_phase.go",
    "apps/backend/internal/gitlab/client.go",
    "apps/backend/internal/gitlab/service.go",
    "apps/backend/internal/github/workflow_provider_test.go",
    "apps/backend/internal/orchestrator/event_handlers_agent.go",
    "apps/backend/internal/task/handlers/task_handlers.go",
    "apps/backend/internal/task/handlers/workflow_completion.go",
    "apps/backend/internal/task/statussummary/rebuild.go",
    "apps/backend/internal/events/types.go",
    "apps/backend/internal/task/handlers/workflow_commit_test.go",
    "apps/backend/internal/task/statussummary/workflow_commit_test.go",
    "apps/web/components/settings/workflow-card-actions.ts",
    "apps/web/app/actions/workspaces.ts",
    "apps/web/app/settings/workspace/use-workflow-creation.ts",
    "apps/web/lib/ws/handlers/kanban.ts",
    "apps/web/hooks/domains/kanban/use-all-workflow-snapshots.ts",
    "apps/web/components/task/task-chat-panel.tsx",
    "apps/web/components/task/mobile/session-mobile-layout.tsx",
    "apps/web/lib/types/task-status-summary.ts",
    "apps/web/lib/ui/waiting-reason.tsx",
    "apps/web/lib/api/domains/workflow-completion-api.ts",
    "apps/web/lib/ws/handlers/task-status-summary.ts",
    "apps/web/lib/ws/handlers/tasks.ts",
    "apps/web/components/settings/workflow-pipeline-editor-step-actions.test.tsx",
    "apps/web/components/settings/workflow-card-actions.test.ts",
    "apps/web/components/task/workflow-completion-status.test.tsx",
    "apps/web/lib/ui/waiting-reason.test.ts",
    "apps/web/lib/api/domains/workflow-completion-api.test.ts",
    "apps/web/lib/ws/handlers/tasks-status-summary.test.ts",
    "apps/web/hooks/domains/kanban/use-all-workflow-snapshots.signal-gated.test.ts",
    "apps/backend/internal/sysprompt/sysprompt.go",
    "apps/backend/internal/mcp/server/workflow_wait.go",
    "apps/backend/internal/mcp/server/workflow_wait_test.go",
    "apps/backend/internal/agentctl/server/api/identity.go",
    "apps/backend/internal/agentctl/server/api/instance_guard.go",
    "apps/backend/internal/agentctl/server/api/processes.go",
    "apps/backend/internal/agent/runtime/agentctl/client.go",
    "apps/backend/internal/agentctl/server/api/workflow_process_test.go",
    "apps/backend/internal/mcp/server/message_operation.go",
    "apps/backend/internal/mcp/handlers/message_task_operation.go",
    "apps/backend/internal/orchestrator/step_handoff_carry.go",
    "apps/backend/internal/mcp/server/workflow_revision_test.go",
    "apps/backend/internal/steptelemetry/metrics.go",
    "apps/backend/internal/steptelemetry/metrics_vars.go",
    "apps/backend/internal/steptelemetry/workflow_dedup_test.go",
    "apps/backend/internal/orchestrator/workflow_public_journey_test.go",
    "apps/backend/internal/agent/agents/codex_acp.go",
    "apps/backend/internal/agent/agents/codex_app_server.go",
    "apps/backend/internal/agent/agents/opencode_acp.go",
    "apps/backend/internal/agentctl/server/config/builtin_mcp.go",
    "apps/backend/internal/agentctl/server/process/manager.go",
    "apps/backend/internal/agentctl/server/api/builtin_mcp_session_test.go",
    "apps/backend/internal/orchestrator/workflow_owner_clients_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_session.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_session_resume.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_session_transition.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt_cancel.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/builtin_mcp.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/mcp.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/session.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/prompt.go",
    "apps/backend/internal/agentctl/server/adapter/transport/codexappserver/adapter.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/workflow_owner_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/workflow_owner_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/codexappserver/workflow_owner_test.go",
    "apps/backend/internal/workflow/stepevents/stepevents_test.go",
    "apps/backend/internal/github/workflow_trigger_evidence.go",
    "apps/backend/internal/github/workflow_trigger_evidence_test.go",
    ".github/workflows/backend-tests.yml",
    ".github/workflows/e2e-tests.yml",
    "apps/backend/internal/mcp/server/tool_argument_validation.go",
    "apps/backend/internal/mcp/handlers/task_change_request.go",
    "apps/backend/internal/orchestrator/workflow_wait_budget_test.go",
    "apps/backend/internal/task/handlers/workflow_process_test.go",
    "apps/backend/internal/agentctl/server/api/processes_test.go",
    "docs/plans/workflow-completion/editor-guide.md",
    "docs/plans/workflow-completion/references/advanced-desktop.png",
    "docs/plans/workflow-completion/references/advanced-phone.png",
    "docs/plans/workflow-completion/references/agent-desktop.png",
    "docs/plans/workflow-completion/references/agent-phone.png",
    "docs/plans/workflow-completion/references/archive-desktop.png",
    "docs/plans/workflow-completion/references/archive-phone.png",
    "docs/plans/workflow-completion/references/board-desktop.png",
    "docs/plans/workflow-completion/references/board-phone.png",
    "docs/plans/workflow-completion/references/completion-desktop.png",
    "docs/plans/workflow-completion/references/completion-phone.png",
    "docs/plans/workflow-completion/references/conflict-desktop.png",
    "docs/plans/workflow-completion/references/conflict-phone.png",
    "docs/plans/workflow-completion/references/custom-desktop.png",
    "docs/plans/workflow-completion/references/custom-phone.png",
    "docs/plans/workflow-completion/references/exit-desktop.png",
    "docs/plans/workflow-completion/references/exit-phone.png",
    "docs/plans/workflow-completion/references/overview-desktop.png",
    "docs/plans/workflow-completion/references/overview-phone.png",
    "docs/plans/workflow-completion/references/rules-desktop.png",
    "docs/plans/workflow-completion/references/rules-phone.png",
    "docs/plans/workflow-completion/references/session-desktop.png",
    "docs/plans/workflow-completion/references/session-phone.png",
    "apps/web/components/settings/workflow-pipeline-editor.tsx",
    "apps/web/components/settings/workflow-pipeline-editor-panels.tsx",
    "apps/web/components/settings/workflow-completion-condition-control.tsx",
    "apps/web/components/settings/workflow-step-rules-editor.tsx",
    "apps/web/components/settings/workflow-step-settings-sections.tsx",
    "apps/web/components/settings/workflow-pipeline-editor-helpers.tsx",
    "apps/web/components/settings/workflow-pipeline-editor-wip-controls.tsx",
    "apps/web/components/settings/workflow-session-config-editor.tsx",
    "apps/web/components/settings/workflow-session-config-rule-card.tsx",
    "apps/web/components/settings/workflow-session-config-shared.ts",
    "apps/web/components/settings/workflow-session-target-surfaces.tsx",
    "apps/web/components/settings/workflow-session-target-validation.ts",
    "apps/web/components/settings/workflow-step-agent-profile-selector.tsx",
    "apps/web/components/settings/workflow-step-prompt-section.tsx",
    "apps/web/components/settings/workflow-dirty-state.ts",
    "apps/web/components/settings/workflow-pipeline-editor-event-transitions.test.tsx",
    "apps/web/components/settings/workflow-pipeline-editor-helpers.test.tsx",
    "apps/web/components/settings/workflow-dirty-state.test.ts",
    "apps/web/components/settings/workflow-session-config-editor.test.tsx",
    "apps/web/components/settings/workflow-step-agent-profile-selector.test.tsx",
    "apps/web/components/settings/workflow-session-target-validation.test.ts",
    "apps/web/components/settings/workflow-step-prompt-section.test.tsx",
    "apps/web/components/settings/workflow-step-editor.test.tsx",
    "apps/web/components/settings/workflow-step-rules.test.ts",
    "apps/web/components/settings/workflow-step-rules.ts",
    "apps/web/hooks/use-responsive-breakpoint.ts",
    "apps/web/e2e/tests/workflow/workflow-settings.spec.ts",
    "apps/web/e2e/tests/workflow/workflow-restore-editor-helpers.ts",
    "apps/web/e2e/tests/workflow/workflow-session-targeting.spec.ts",
    "apps/web/e2e/tests/workflow/workflow-cancel-completion.spec.ts",
    "apps/web/e2e/tests/workflow/workflow-pr-merged.spec.ts",
    "apps/web/e2e/tests/workflow/workflow-children-completed.spec.ts",
    "apps/web/e2e/tests/workflow/workflow-task-completion.spec.ts",
    "apps/web/e2e/tests/workflow/start-step-vs-auto-start-step.spec.ts",
    "apps/web/e2e/tests/workflow/mobile-workflow-settings.spec.ts",
    "apps/web/e2e/tests/workflow/mobile-workflow-session-targeting.spec.ts",
    "apps/web/e2e/tests/workflow/mobile-workflow-cancel-completion.spec.ts",
    "apps/web/e2e/tests/workflow/mobile-workflow-pr-events.spec.ts",
    "apps/web/e2e/tests/workflow/mobile-workflow-task-completion.spec.ts",
    "apps/web/e2e/tests/workflow/mobile-start-step-vs-auto-start-step.spec.ts",
    "apps/backend/internal/agent/runtime/agentctl/agent.go",
    "apps/backend/internal/agent/runtime/agentctl/agent_session_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_launch.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_mcp_reconfiguration.go",
    "apps/backend/internal/agent/runtime/lifecycle/session.go",
    "apps/backend/internal/agent/runtime/lifecycle/types.go",
    "apps/backend/internal/agentctl/server/api/agent.go",
    "apps/backend/internal/agentctl/server/api/agent_mcp_host_test.go",
    "apps/backend/internal/agentctl/server/api/agent_test.go",
    "apps/backend/internal/agentctl/types/streams/workflow_invocation.go",
    "apps/backend/internal/github/constants.go",
    "apps/backend/internal/github/gh_client_test.go",
    "apps/backend/internal/mcp/handlers/step_complete_test.go",
    "apps/backend/internal/mcp/server/builtin_package_transport_test.go",
    "apps/backend/internal/mcp/server/builtin_packages.go",
    "apps/backend/internal/mcp/server/workflow_invocation_test.go",
    "apps/backend/internal/orchestrator/executor/executor.go",
    "apps/backend/internal/orchestrator/service.go",
    "apps/backend/internal/orchestrator/workflow_entry_before_advance_test.go",
    "apps/backend/internal/settingscatalog/defaults_test.go",
    "apps/backend/internal/task/dto/workflow_conditions_test.go",
    "apps/backend/internal/task/models/step_completion_outcomes_test.go",
    "apps/backend/internal/task/models/workflow_step_transition_guard.go",
    "apps/backend/internal/task/repository/sqlite/workflow_allocation_test.go",
    "apps/backend/internal/task/repository/sqlite/workflow_owner_test.go",
    "apps/backend/internal/workflow/models/session_config.go",
    "apps/web/app/actions/workspaces.test.ts",
    "apps/web/app/settings/workspace/use-workflow-creation.test.ts",
    "apps/web/app/settings/workspace/workflow-duplication.test.ts",
    "apps/web/components/task/workflow-step-disclosure.tsx",
    "apps/web/hooks/domains/kanban/use-all-workflow-snapshots.test.ts",
    "apps/web/hooks/domains/kanban/use-workflow-steps-by-id.ts",
    "apps/web/lib/api/domains/workflow-api.test.ts",
    "apps/web/lib/ssr/mapper.test.ts",
    "apps/backend/config/prompts/kandev-context.md",
    "apps/backend/internal/backendapp/helpers.go",
    "apps/backend/internal/github/workflow_wait.go",
    "apps/backend/internal/github/workflow_wait_test.go",
    "apps/backend/internal/mcp/handlers/task_pr_enrich.go",
    "apps/backend/internal/mcp/handlers/workflow_wait.go",
    "apps/backend/internal/mcp/handlers/workflow_wait_sources.go",
    "apps/backend/internal/mcp/handlers/workflow_wait_test.go",
    "apps/backend/internal/orchestrator/event_handlers_clarification.go",
    "apps/backend/internal/persistence/requiredstores/catalog.go",
    "apps/backend/internal/persistence/storeconformance/adapters.go",
    "apps/backend/internal/persistence/storeconformance/suite_test.go",
    "apps/backend/internal/persistence/storeconformance/upgrade_test.go",
    "apps/backend/internal/persistence/storeconformance/testdata/upgrades/v0.93.0/manifest.json",
    "apps/backend/internal/task/repository/sqlite/workflow_wait_postgres_test.go",
    "apps/backend/internal/task/repository/sqlite/workflow_wait_sources.go",
    "apps/backend/internal/agent/runtime/lifecycle/event_types.go",
    "apps/backend/internal/agent/runtime/lifecycle/events.go",
    "apps/backend/internal/agent/runtime/lifecycle/lock_observer.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager.go",
    "apps/backend/internal/agent/runtime/lifecycle/process_runner.go",
    "apps/backend/internal/agentctl/server/process/runner.go",
    "apps/backend/internal/agentctl/server/process/runner_observation.go",
    "apps/backend/internal/agentctl/types/process_observation.go",
    "apps/backend/internal/backendapp/adapters.go",
    "apps/backend/internal/backendapp/gateway.go",
    "apps/backend/internal/backendapp/orchestrator.go",
    "apps/backend/internal/mcp/handlers/workflow_revision_handler_test.go",
    "apps/backend/internal/mcp/handlers/workflow_revision_handlers.go",
    "apps/backend/internal/mcp/handlers/workflow_revision_test.go",
    "apps/backend/internal/mcp/server/server_test.go",
    "apps/backend/internal/orchestrator/event_handlers_clarification_pause.go",
    "apps/backend/internal/orchestrator/event_handlers_github.go",
    "apps/backend/internal/orchestrator/workflow_e2e_test.go",
    "apps/backend/internal/orchestrator/workflow_interrupt.go",
    "apps/backend/internal/orchestrator/workflow_journey_postgres_test.go",
    "apps/backend/internal/orchestrator/workflow_process.go",
    "apps/backend/internal/orchestrator/workflow_revision.go",
    "apps/backend/internal/steptelemetry/workflow_metrics.go",
    "apps/backend/internal/sysprompt/mcp_discovery_test.go",
    "apps/backend/internal/task/models/message_send_operation.go",
    "apps/backend/internal/task/models/workflow_process.go",
    "apps/backend/internal/task/models/workflow_review.go",
    "apps/backend/internal/task/repository/sqlite/message.go",
    "apps/backend/internal/task/repository/sqlite/review_candidate_postgres_test.go",
    "apps/backend/internal/task/repository/sqlite/review_candidate_test.go",
    "apps/backend/internal/task/repository/sqlite/task_message_send_operation.go",
    "apps/backend/internal/task/statussummary/projector_derive.go",
    "apps/backend/internal/task/statussummary/projector_events.go",
    "apps/backend/pkg/websocket/actions.go",
    "apps/web/components/settings/workflow-step-panel-header.tsx",
    "apps/web/e2e/helpers/workflow-completion-capture.ts",
    "apps/web/e2e/tests/workflow/workflow-step-autocomplete.spec.ts",
    ".changelog/pr-6088.json"
  ],
  "scenarios": [
    {
      "id": "journey-1",
      "ac": [
        "AC-TASKS-STEP-AUTHORITY-001.1",
        "AC-TASKS-STEP-AUTHORITY-001.2",
        "AC-TASKS-STEP-AUTHORITY-002.1",
        "AC-TASKS-STEP-AUTHORITY-003.1",
        "AC-TASKS-STEP-AUTHORITY-003.2",
        "AC-TASKS-STEP-AUTHORITY-003.3",
        "AC-TASKS-STEP-AUTHORITY-004.1",
        "AC-TASKS-STEP-AUTHORITY-004.2",
        "AC-TASKS-STEP-AUTHORITY-005.1",
        "AC-TASKS-STEP-AUTHORITY-005.2",
        "AC-TASKS-STEP-AUTHORITY-006.1",
        "AC-TASKS-STEP-AUTHORITY-007.1",
        "AC-TASKS-STEP-AUTHORITY-008.1",
        "AC-TASKS-STEP-AUTHORITY-009.1",
        "AC-TASKS-STEP-AUTHORITY-010.1",
        "AC-TASKS-STEP-AUTHORITY-005.3",
        "AC-TASKS-STEP-AUTHORITY-005.4",
        "AC-TASKS-STEP-AUTHORITY-005.5"
      ],
      "owner": "11-journey",
      "setup": "Real routed workflow with mock agents and scripted provider on both layouts",
      "action": "Replay both peer calls, delayed correction, approval renewal, promotion race, crash and eventual green including a managed job exit, held fork, link selection, repeated event, offline retry and a local-only control",
      "expected": "Independent review remains effective, one current move reaches the destination, no duplicate wake and no regression for default workflows",
      "check": "Persisted engine replay and managed Playwright TestWorkflowJourney/journey-1. Compare persisted readback and UI-01 through UI-03 using the shared UI review. Capture each state. Capture editor states and the selected conversation on both projects. Record independent readback for each database. Run the public reference lifecycle without seeded references. Exercise both promotions, a managed test exit, a 75-minute CI wait with restart and burst, and the correction fork. Verify the registration and read/wake bounds from both designs. Match UI-01a–k per editor-guide.md. Replay a settings edit through reload and execution. Record actual filenames, geometry, focus, repair and readback per surface.",
      "surfaces": [
        "desktop/review",
        "desktop/wait",
        "desktop/done",
        "phone/review",
        "phone/wait",
        "phone/done",
        "desktop/settings-default",
        "desktop/settings-configured",
        "desktop/settings-validation",
        "desktop/settings-readonly",
        "desktop/settings-reset",
        "phone/settings-default",
        "phone/settings-configured",
        "phone/settings-validation",
        "phone/settings-readonly",
        "phone/settings-reset",
        "phone/settings-unrelated",
        "phone/settings-conflicting-trigger",
        "desktop/settings-unrelated",
        "desktop/settings-conflicting-trigger",
        "desktop/default",
        "desktop/expanded",
        "desktop/invalid",
        "desktop/saved",
        "desktop/readonly",
        "desktop/reset",
        "phone/default",
        "phone/expanded",
        "phone/invalid",
        "phone/saved",
        "phone/readonly",
        "phone/reset",
        "phone/unrelated",
        "phone/conflicting-trigger",
        "desktop/unrelated",
        "desktop/conflicting-trigger",
        "desktop/overview",
        "desktop/completion",
        "desktop/custom",
        "phone/overview",
        "phone/completion",
        "phone/custom",
        "desktop/blocked",
        "desktop/offline",
        "desktop/checking",
        "desktop/recovered",
        "phone/blocked",
        "phone/offline",
        "phone/checking",
        "phone/recovered",
        "desktop/agent",
        "desktop/session",
        "desktop/exit",
        "desktop/advanced",
        "desktop/board",
        "desktop/archive",
        "phone/agent",
        "phone/session",
        "phone/exit",
        "phone/advanced",
        "phone/board",
        "phone/archive",
        "desktop/rules",
        "desktop/conflict",
        "phone/rules",
        "phone/conflict",
        "desktop/localized",
        "desktop/zoom",
        "desktop/short-viewport",
        "phone/localized",
        "phone/zoom",
        "phone/short-viewport"
      ],
      "cadence": "integrated"
    }
  ]
}
```

## Verification

Start with the failing case in `apps/backend/internal/orchestrator/workflow_journey_test.go`. A correct API result could mask wrong recipient focus, duplicate work or premature Done. Read durable history and compare actual conversation starts with rendered state. Retain the failing and passing output, observed effects and exact input hashes under the [evidence rules](plan.md#evidence-and-resume). Use the [trace](plan.md#regression-trace) with barriers instead of sleeps. Capture the visible recipient, waiting state and final history on both projects.

```bash
set -e
test -n "$KANDEV_TEST_POSTGRES_DSN"
(cd apps/backend && go test -trimpath -tags fts5 -p 1 -race -count=1 -v ./internal/orchestrator -run '^TestWorkflow(Public)?Journey$')
(cd apps/backend && go run -trimpath ./cmd/sqlguard ./internal && go test -trimpath -p 1 -race ./internal/persistence/storeconformance -count=1)
scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/workflow/workflow-completion.spec.ts tests/workflow/workflow-settings.spec.ts tests/workflow/workflow-session-targeting.spec.ts tests/workflow/workflow-cancel-completion.spec.ts tests/workflow/workflow-pr-merged.spec.ts tests/workflow/workflow-children-completed.spec.ts tests/workflow/workflow-task-completion.spec.ts tests/workflow/start-step-vs-auto-start-step.spec.ts
scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --shards 1 --project mobile-chrome tests/workflow/mobile-workflow-completion.spec.ts tests/workflow/mobile-workflow-settings.spec.ts tests/workflow/mobile-workflow-session-targeting.spec.ts tests/workflow/mobile-workflow-cancel-completion.spec.ts tests/workflow/mobile-workflow-pr-events.spec.ts tests/workflow/mobile-workflow-task-completion.spec.ts tests/workflow/mobile-start-step-vs-auto-start-step.spec.ts
```

## Files likely touched

- `apps/backend/internal/orchestrator/workflow_journey_test.go`
- `apps/web/e2e/fixtures/test-base.ts`
- `apps/web/e2e/helpers/api-client.ts`
- `apps/web/e2e/pages/workflow-settings-page.ts`
- `apps/web/e2e/tests/workflow/workflow-agent-switch-helpers.ts`
- `apps/web/e2e/tests/workflow/workflow-completion.spec.ts`
- `apps/web/e2e/tests/workflow/mobile-workflow-completion.spec.ts`

## Dependencies

01-owner, 02-conditions, 03-provider, 04-commit, 05-editor, 06-wait, 07-process, 08-interrupt, 09-revision, 10-dedup

## Risks

A correct API result could mask wrong recipient focus, duplicate work or premature Done. Read durable history and compare actual conversation starts with rendered state.

## Parallelism

sequential

## Inputs

[Requirements](../../specs/tasks/requirements/workflow-completion.md), linked design, [plan](plan.md) and the scenario input list. Reconcile actual touched paths before verification.

## Results









Pending.

```json
[
  {
    "id": "journey-1",
    "attempt": 1,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + dirty worktree; digest binds declared order inputs",
    "digest": "b6178d13192f1712a3a73dc8583276afa8f8d31892d39c178ea8d2b39b0f537f",
    "command": "PostgreSQL-enabled TestWorkflowJourney/TestWorkflowPublicJourney race selector; sqlguard; full race store conformance; Chromium and mobile-chrome listed workflow E2E suites plus public saved-prompt reference test",
    "observed": "TestWorkflowJourney/journey-1 and TestWorkflowPublicJourney/journey-1 passed under race with isolated PostgreSQL coverage for review revision and 75-minute CI/process wait behavior. SQL guard and full race store conformance passed with PostgreSQL enabled. Chromium public-reference and workflow suites passed 45 tests; mobile-chrome suites passed 20 tests. All 72 declared desktop and phone surfaces were captured, inspected and reviewed with persisted readback from the E2E flows.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/order11-journey-backend-final.log",
      "/root/.cache/kdev-control/runs/workflow-completion/order11-sqlguard-final.log",
      "/root/.cache/kdev-control/runs/workflow-completion/order11-storeconformance-final.log",
      "/root/.cache/kdev-control/runs/workflow-completion/order11-e2e-chromium-full-final.log",
      "/root/.cache/kdev-control/runs/workflow-completion/order11-e2e-mobile-full-final.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/order11-journey-backend-final.log": "f6423b138a4133e7647492adca202b8500c5b0cefd584a6efed6c2386dbcb1de",
      "/root/.cache/kdev-control/runs/workflow-completion/order11-sqlguard-final.log": "11193a857354312d0d0af7b9c72eb5ab0d5d2b5df350ed8354904bdce6176033",
      "/root/.cache/kdev-control/runs/workflow-completion/order11-storeconformance-final.log": "0c5fc41334e45ba63dfb511a4e5dc74ef1d17b9c8d262b34569061eb1cc0881f",
      "/root/.cache/kdev-control/runs/workflow-completion/order11-e2e-chromium-full-final.log": "b1473656a27a120ee00484d8d7a15566106946afa359187b8a05b747567c0b31",
      "/root/.cache/kdev-control/runs/workflow-completion/order11-e2e-mobile-full-final.log": "f128e48d26c87cf018ab686699beb697863442e6d6ec85211f2f711b5dc770bc"
    },
    "verdict": "pass"
  },
  {
    "id": "journey-1",
    "attempt": 2,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + dirty worktree; lint-only refactor inputs",
    "digest": "2aada1fb339371a0680bfe60d8a6c22656d9d324d9d0d6d293d0ed0b35249718",
    "command": "PostgreSQL-enabled TestWorkflowJourney/TestWorkflowPublicJourney race selector; sqlguard; full race store conformance; reused Chromium and mobile-chrome workflow E2E logs and reviewed surface captures",
    "observed": "After the lint-only refactor of shared workflow code, the PostgreSQL-enabled TestWorkflowJourney/TestWorkflowPublicJourney race selector, sqlguard and full race store conformance passed against the current declared inputs. Frontend code was unchanged, so the recorded Chromium/mobile workflow E2E logs and all 72 surface review captures remain bound to the same UI.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/lintfix-order11-journey-backend.log",
      "/root/.cache/kdev-control/runs/workflow-completion/lintfix-order11-sqlguard.log",
      "/root/.cache/kdev-control/runs/workflow-completion/lintfix-order11-storeconformance.log",
      "/root/.cache/kdev-control/runs/workflow-completion/order11-e2e-chromium-full-final.log",
      "/root/.cache/kdev-control/runs/workflow-completion/order11-e2e-mobile-full-final.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/lintfix-order11-journey-backend.log": "d9a6a68d2fd6c0d6b9c361d67e4638fc600f7bcc3aa8c53626ca9d8f04f255f6",
      "/root/.cache/kdev-control/runs/workflow-completion/lintfix-order11-sqlguard.log": "b2c467b9872d200925a4ebfca7048935ca186254fb1f535fb69cae6e895851de",
      "/root/.cache/kdev-control/runs/workflow-completion/lintfix-order11-storeconformance.log": "9d6fea41e963f33a6bee3f83a6f49c22aa42d169d809506aad4ce8716035d363",
      "/root/.cache/kdev-control/runs/workflow-completion/order11-e2e-chromium-full-final.log": "b1473656a27a120ee00484d8d7a15566106946afa359187b8a05b747567c0b31",
      "/root/.cache/kdev-control/runs/workflow-completion/order11-e2e-mobile-full-final.log": "f128e48d26c87cf018ab686699beb697863442e6d6ec85211f2f711b5dc770bc"
    },
    "verdict": "pass",
    "resolution": "Refreshed proof after lint-only refactors to shared workflow code and declaration of split source inputs; reran the exact affected selector against the current digest."
  },
  {
    "id": "journey-1",
    "attempt": 3,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + dirty worktree; changelog declaration refresh",
    "digest": "8dc1552d757dd2a050b81454a3fb9a39c51f585bffc4027dfe90474c03317723",
    "command": "Declared .changelog/pr-6088.json in the integrated journey inputs; reused current PostgreSQL race journey, sqlguard, full race store conformance, E2E logs, and reviewed surface captures.",
    "observed": "Only the release highlight input was added; code and frontend were unchanged. The current backend, persistence, E2E logs, and all 72 reviewed surface captures remain valid for the updated digest.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/lintfix-order11-journey-backend.log",
      "/root/.cache/kdev-control/runs/workflow-completion/lintfix-order11-sqlguard.log",
      "/root/.cache/kdev-control/runs/workflow-completion/lintfix-order11-storeconformance.log",
      "/root/.cache/kdev-control/runs/workflow-completion/order11-e2e-chromium-full-final.log",
      "/root/.cache/kdev-control/runs/workflow-completion/order11-e2e-mobile-full-final.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/lintfix-order11-journey-backend.log": "d9a6a68d2fd6c0d6b9c361d67e4638fc600f7bcc3aa8c53626ca9d8f04f255f6",
      "/root/.cache/kdev-control/runs/workflow-completion/lintfix-order11-sqlguard.log": "b2c467b9872d200925a4ebfca7048935ca186254fb1f535fb69cae6e895851de",
      "/root/.cache/kdev-control/runs/workflow-completion/lintfix-order11-storeconformance.log": "9d6fea41e963f33a6bee3f83a6f49c22aa42d169d809506aad4ce8716035d363",
      "/root/.cache/kdev-control/runs/workflow-completion/order11-e2e-chromium-full-final.log": "b1473656a27a120ee00484d8d7a15566106946afa359187b8a05b747567c0b31",
      "/root/.cache/kdev-control/runs/workflow-completion/order11-e2e-mobile-full-final.log": "f128e48d26c87cf018ab686699beb697863442e6d6ec85211f2f711b5dc770bc",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-review.png": "32a38c88d2a28cb7880c766fda1ca192f8c964c5386aa0deffd5edd889d312b1",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-wait.png": "c8dd134704773911a4bc4bd5c7f8ea3a37e742d52021191463622d77c3bdf533",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-done.png": "ebb0908f10d85dd27e1f0955c8fc9640ffd45adf8b110b99df3f5b4b0f4bec50",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-review.png": "0aeb594d9c5ada350571e1106a2ab6c1e4c3a29153cd8f679c15a92055af5f6d",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-wait.png": "85d9bfcb13ab199f45c7c0c581adc19678e0f9c35584d6cfaf05541761264a73",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-done.png": "88e8e7141c1cb6874682f9a1c24d6ee4d3d83c3dbf685aca5cda66fd9cef9bab",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-settings-default.png": "4159d66da4499700a5ebce283f82b73e6ec1001ec69f6e5ead1d3640c86ce709",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-settings-configured.png": "c2c156f2f02e0816ac3420b31ee6a462fb49fa1b4b6495aefec3c85027998983",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-settings-validation.png": "b7822ec5c29f7a1b6a32348e4422c8b7e57f77726fa8514b4c075c2f9e965aa8",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-settings-readonly.png": "474c073ba95ed585a7a5bda91a300fd34f24a518998f84fc947178bebf296d59",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-settings-reset.png": "aeafe779a12402c23a3640843cc9fa5f0058ef9a5e79c73af61f40ec67b6a0da",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-settings-default.png": "9b5882f390d56661a7e9578615ea37192ae905318e525259bfa738009fe5cf44",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-settings-configured.png": "712c7478f9da36ffb94c7cb9f491e789cea0352e41a19c95fbc11f22f7df20fd",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-settings-validation.png": "7171c871a7bc1653007ca89494632edea175ca895e9ba485c26aea3664f6b04a",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-settings-readonly.png": "0e0d0f4ccc59aa35ef465783127f5e004e497db4533431948e934d668bdddee1",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-settings-reset.png": "eee1b2615e7f39c81841f478a73071280653a0d3c0284dcad64a014b0349becf",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-settings-unrelated.png": "41d5f39c6a90e9967314066fba0d180e19697ebb19f831fbcf0e812155432672",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-settings-conflicting-trigger.png": "bff0fcc01c7fd6c1ed037c38e9acefd2d8d0f376ac46069f5a84bb058ecc82b7",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-settings-unrelated.png": "f6225a31e99794cb462ccb7969825ce0f689aebd585c03a6864db4dd3714d69b",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-settings-conflicting-trigger.png": "d9d6bb2018ac72afd06d6c36790347aa62d6913232ad8b414823c81de1d16a0c",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-default.png": "6b31150c21484c31742eb619597340e487951757fcbc3701860a9ff87d72df9f",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-expanded.png": "c8a4125022b83b9b8751a7ed43af797f4871d9166675c3132390aa3cf67597b8",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-invalid.png": "1b2750ecbaae874581514d24a9b50196c037760802302b3ce5b943dc16e0f026",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-saved.png": "cc7baeacf6c47d0ae3538dfc9c211af798a99e94a538073a691df5889922d5fe",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-readonly.png": "5f46f6b633ef195c2e30fc507270ce76ebb55b46444f90bc978ecd2b1f3092d7",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-reset.png": "40a9f3bd32dab295e30c1f4367e56677222b4182543ffb0b83fbf020506915a0",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-default.png": "9b5882f390d56661a7e9578615ea37192ae905318e525259bfa738009fe5cf44",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-expanded.png": "141d9b547b22445e61651ab678b1e3d6e7fd9ee0faed94d9a22854902c57718e",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-invalid.png": "dda212b55536f8e35259211b5536428231ee96c6cfca346786238e0c18213acd",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-saved.png": "7b31d910f040cba491924eaa365527bc16c4607a01fc4907cefb8c7deec8b958",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-readonly.png": "382afb907fdb6fdd8c93e8df28381a20b169fe34e788631fe1c94a2d854a2b3c",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-reset.png": "4df41b7afdd72eb0fe390d90fe4cbb542f6089b4849f9aa95f19f0cf4330acb4",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-unrelated.png": "9b5882f390d56661a7e9578615ea37192ae905318e525259bfa738009fe5cf44",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-conflicting-trigger.png": "bff0fcc01c7fd6c1ed037c38e9acefd2d8d0f376ac46069f5a84bb058ecc82b7",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-unrelated.png": "52b967e8c3b326c2f6b92caaf6edb575200f05ceb638a166751c276c0919bd1e",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-conflicting-trigger.png": "bcebb1833d61e5963a9156103e9f39db45a6dc94a14f404e609e1a04563d5b36",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-overview.png": "bd5fc166a43789e0851c3bd53532065d8b621b00a3667eb2b94c27e1843d9313",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-completion.png": "f836972cd8157866af8cf91ecaeac0f26bd9d859da5ef735e50e13477692b942",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-custom.png": "d15f49c859f37e430e589c0f9db46c4dff6474e4ce02f33243c552f6e17b025d",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-overview.png": "2584d6cb32b61b00a215fcb582f3c34ad6de9b7e7443987cba3fb2a86b5eca74",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-completion.png": "b90445e5a7c3e534fc03a817cf917f795f9cc25b2bd95765e191269c2f6f09dc",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-custom.png": "33a7e4a438e2d166bbe3305203a8ca6f4257592924ef1afc07ecbef5e142bfa2",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-blocked.png": "54c7f2a50a596cb94db5ac977a55d2cc73cbe7042dec224a878125d95a654d22",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-offline.png": "801cdc2d215f0e55fdedacc7badf4a466f6c83e5602ad47c357cb4213c3ad965",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-checking.png": "18e47bfadd36cc2860c4401dd9686268d947899c4a59f372e38517f1d1d7f6f4",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-recovered.png": "619c3e364c50657b98d122851a09ab19b2fecad9137dac86a8f00722491015d8",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-blocked.png": "72f3b5633d9333884aa93fb1ee74ccbcf7a28baffbadaf23c7ccfd25138fd6f7",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-offline.png": "d162642cf3a5c6a52de9f3fd9dd7332a01236a541a346a83c8728484c17bd7bc",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-checking.png": "4b934e5db71bed9ea9c19e9266bc05e533d3e0e5d520a310948367871a062bc1",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-recovered.png": "5d1ead20dedea37cfc40b3c9ac05edf9126b465f70da0f94223dff0d1c7b0cac",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-agent.png": "aa1cf95f70c299f237fc510cadfb36e50fd2571daf58bf1e88eac3a86448d80b",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-session.png": "9e993f94ff68f0558691e20fc62ad1a4fb1c4a52866ed7369e13f19261c56c54",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-exit.png": "29c4986d92e9a123a60fcb9fd7a462af0da2249dc2ccc6c3317e5245f9ab8b1a",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-advanced.png": "53d28200f1dd52eafb7144172e3d166567bd7a953e388f1c09ce6db57d5efd0f",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-board.png": "111b17518e923b656df20349e276277d338012a67f7e9d0aebbd9f492d3b3164",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-archive.png": "b435082515386ed8222f1afb93ac64d956fbc4d1ed8b9df373f20228feb062a4",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-agent.png": "c08ece080ce45a56e1f9dde2848e4d6be7f740e8c0e62ceef318d2a2b23baf60",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-session.png": "78afc2579d8bc2f5bc1685863361844bd36332a7a440886e0b29f0f134245147",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-exit.png": "eaf91717f5ea383d739a783b5dcb4b45adfaf593848e22f442173cb00beaf294",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-advanced.png": "baccf9511f22fbcde4e516085dcad6a2a2f7d5cfa0556299edd33807a0f710fd",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-board.png": "b4c3f4a28b36703d28ded8662e634bd9f5f2c13093c8acafd6f0adbbb777d046",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-archive.png": "691c51c20984d1fa4597bbfcc53edde696e31a6f3eb010638d6627b70d2b90c6",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-rules.png": "496dcb1a66a0fd9e3c8442b38ec2273335b38aa55bbd01564d47631366a56c51",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-conflict.png": "582d559f05974eb292b02fe58003d514fa20963fbedf95fb6b9a1c40f83fe7f8",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-rules.png": "6e69a927ba0b67a5fac03c3b509f103982e73bf1fdc9a65d63d7b1bff9d6e9c9",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-conflict.png": "7171c871a7bc1653007ca89494632edea175ca895e9ba485c26aea3664f6b04a",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-localized.png": "4ffe25bcd62acce0c2fed4f6b5a3f8a324432aa301c4ec99c1480719935ed668",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-zoom.png": "062559a304bf8e445c793f1fa84d1343608b8a49ee818f129ae3add8a228e0be",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-short-viewport.png": "7d8ec243d7f1dbaba0fa11217387ed6f39f03b22befec23fd42c199382c01996",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-localized.png": "1ac9252f48381e0b6e5b27398f8707548405d5b9a119c56d8dcbf9d5f9d794e4",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-zoom.png": "27c0cbb543e4dc0f9e3a7b1bedf5e55ffffaafc7cf21fd397700cc394660eb39",
      "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-short-viewport.png": "f10ac437c5cc18a92e52dedfe417e014284cbb705493cd177505dc3cccc525a8"
    },
    "verdict": "pass",
    "review": {
      "desktop/review": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-review.png",
        "simplicity_verdict": "pass",
        "simplicity": "The selected review-step conversation on desktop shows the review status row above the focused session.",
        "visual_verdict": "pass",
        "visual": "The status evidence and conversation surfaces remain separated and readable."
      },
      "desktop/wait": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-wait.png",
        "simplicity_verdict": "pass",
        "simplicity": "The selected wait conversation on desktop keeps the waiting reason and recovery actions visible.",
        "visual_verdict": "pass",
        "visual": "The waiting row wraps cleanly above the selected conversation."
      },
      "desktop/done": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-done.png",
        "simplicity_verdict": "pass",
        "simplicity": "The done-step conversation on desktop confirms checks passed while keeping the selected session focused.",
        "visual_verdict": "pass",
        "visual": "The success status, PR link and conversation layout remain aligned."
      },
      "phone/review": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-review.png",
        "simplicity_verdict": "pass",
        "simplicity": "The selected review-step conversation on phone shows the review status row above the focused session.",
        "visual_verdict": "pass",
        "visual": "The status evidence and conversation surfaces remain separated and readable."
      },
      "phone/wait": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-wait.png",
        "simplicity_verdict": "pass",
        "simplicity": "The selected wait conversation on phone keeps the waiting reason and recovery actions visible.",
        "visual_verdict": "pass",
        "visual": "The waiting row wraps cleanly above the selected conversation."
      },
      "phone/done": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-done.png",
        "simplicity_verdict": "pass",
        "simplicity": "The done-step conversation on phone confirms checks passed while keeping the selected session focused.",
        "visual_verdict": "pass",
        "visual": "The success status, PR link and conversation layout remain aligned."
      },
      "desktop/settings-default": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-settings-default.png",
        "simplicity_verdict": "pass",
        "simplicity": "The workflow settings card on desktop shows the untouched default workflow without extra policy controls.",
        "visual_verdict": "pass",
        "visual": "The card header, step strip and details stay aligned within the settings shell."
      },
      "desktop/settings-configured": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-settings-configured.png",
        "simplicity_verdict": "pass",
        "simplicity": "The workflow settings card on desktop shows the configured completion rule and selected step together.",
        "visual_verdict": "pass",
        "visual": "The configured sentence remains readable within the expanded card."
      },
      "desktop/settings-validation": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-settings-validation.png",
        "simplicity_verdict": "pass",
        "simplicity": "The workflow settings card on desktop keeps validation conflict visible and blocks silent saving.",
        "visual_verdict": "pass",
        "visual": "The amber validation message and unsaved marker remain readable in the card."
      },
      "desktop/settings-readonly": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-settings-readonly.png",
        "simplicity_verdict": "pass",
        "simplicity": "The workflow settings card on desktop shows the synced read-only badge with edits disabled.",
        "visual_verdict": "pass",
        "visual": "The card header, details and step strip remain contained without overflow."
      },
      "desktop/settings-reset": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-settings-reset.png",
        "simplicity_verdict": "pass",
        "simplicity": "The workflow settings card on desktop reflects the local reset without losing workflow details.",
        "visual_verdict": "pass",
        "visual": "The restored local sentence is clear and the card layout remains stable."
      },
      "phone/settings-default": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-settings-default.png",
        "simplicity_verdict": "pass",
        "simplicity": "The workflow settings card on phone shows the untouched default workflow without extra policy controls.",
        "visual_verdict": "pass",
        "visual": "The card header, step strip and details stay aligned within the settings shell."
      },
      "phone/settings-configured": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-settings-configured.png",
        "simplicity_verdict": "pass",
        "simplicity": "The workflow settings card on phone shows the configured completion rule and selected step together.",
        "visual_verdict": "pass",
        "visual": "The configured sentence remains readable within the expanded card."
      },
      "phone/settings-validation": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-settings-validation.png",
        "simplicity_verdict": "pass",
        "simplicity": "The workflow settings card on phone keeps validation conflict visible and blocks silent saving.",
        "visual_verdict": "pass",
        "visual": "The amber validation message and unsaved marker remain readable in the card."
      },
      "phone/settings-readonly": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-settings-readonly.png",
        "simplicity_verdict": "pass",
        "simplicity": "The workflow settings card on phone shows the synced read-only badge with edits disabled.",
        "visual_verdict": "pass",
        "visual": "The card header, details and step strip remain contained without overflow."
      },
      "phone/settings-reset": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-settings-reset.png",
        "simplicity_verdict": "pass",
        "simplicity": "The workflow settings card on phone reflects the local reset without losing workflow details.",
        "visual_verdict": "pass",
        "visual": "The restored local sentence is clear and the card layout remains stable."
      },
      "phone/settings-unrelated": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-settings-unrelated.png",
        "simplicity_verdict": "pass",
        "simplicity": "The workflow settings card on phone keeps an unrelated manual step's settings readable.",
        "visual_verdict": "pass",
        "visual": "The expanded access group and card body wrap cleanly on this width."
      },
      "phone/settings-conflicting-trigger": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-settings-conflicting-trigger.png",
        "simplicity_verdict": "pass",
        "simplicity": "The workflow settings card on phone explains the named conflicting trigger before saving.",
        "visual_verdict": "pass",
        "visual": "The conflict notice wraps cleanly inside the card without obscuring controls."
      },
      "desktop/settings-unrelated": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-settings-unrelated.png",
        "simplicity_verdict": "pass",
        "simplicity": "The workflow settings card on desktop keeps an unrelated manual step's settings readable.",
        "visual_verdict": "pass",
        "visual": "The expanded access group and card body wrap cleanly on this width."
      },
      "desktop/settings-conflicting-trigger": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-settings-conflicting-trigger.png",
        "simplicity_verdict": "pass",
        "simplicity": "The workflow settings card on desktop explains the named conflicting trigger before saving.",
        "visual_verdict": "pass",
        "visual": "The conflict notice wraps cleanly inside the card without obscuring controls."
      },
      "desktop/default": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-default.png",
        "simplicity_verdict": "pass",
        "simplicity": "The untouched default workflow opens directly on the selected manual step on desktop without extra setup choices.",
        "visual_verdict": "pass",
        "visual": "The compact header, sentence controls and prompt area stay aligned and fully inside the viewport."
      },
      "desktop/expanded": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-expanded.png",
        "simplicity_verdict": "pass",
        "simplicity": "Step settings reveals all five groups in one accordion on desktop without duplicating controls.",
        "visual_verdict": "pass",
        "visual": "Group headings, separators and summaries fit inside the panel without horizontal overflow."
      },
      "desktop/invalid": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-invalid.png",
        "simplicity_verdict": "pass",
        "simplicity": "An incompatible local draft on desktop becomes visibly unsaved and explains the repair before persistence.",
        "visual_verdict": "pass",
        "visual": "The amber conflict callout is readable above unchanged controls and the unsaved marker stays visible."
      },
      "desktop/saved": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-saved.png",
        "simplicity_verdict": "pass",
        "simplicity": "The saved rule on desktop remains legible after reload and matches the persisted completion policy.",
        "visual_verdict": "pass",
        "visual": "The reloaded editor keeps the same layout and shows the configured rule without shift."
      },
      "desktop/readonly": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-readonly.png",
        "simplicity_verdict": "pass",
        "simplicity": "A synced workflow on desktop keeps the step inspectable while disabling edits and destructive actions.",
        "visual_verdict": "pass",
        "visual": "The read-only badge and disabled controls remain clear and the panel fits without overflow."
      },
      "desktop/reset": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-reset.png",
        "simplicity_verdict": "pass",
        "simplicity": "Reset on desktop removes only the PR policy and immediately restores the local sentence.",
        "visual_verdict": "pass",
        "visual": "The reset sentence is clear and the surrounding editor layout is unchanged."
      },
      "phone/default": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-default.png",
        "simplicity_verdict": "pass",
        "simplicity": "The untouched default workflow opens directly on the selected manual step on phone without extra setup choices.",
        "visual_verdict": "pass",
        "visual": "The compact header, sentence controls and prompt area stay aligned and fully inside the viewport."
      },
      "phone/expanded": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-expanded.png",
        "simplicity_verdict": "pass",
        "simplicity": "Step settings reveals all five groups in one accordion on phone without duplicating controls.",
        "visual_verdict": "pass",
        "visual": "Group headings, separators and summaries fit inside the panel without horizontal overflow."
      },
      "phone/invalid": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-invalid.png",
        "simplicity_verdict": "pass",
        "simplicity": "An incompatible local draft on phone becomes visibly unsaved and explains the repair before persistence.",
        "visual_verdict": "pass",
        "visual": "The amber conflict callout is readable above unchanged controls and the unsaved marker stays visible."
      },
      "phone/saved": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-saved.png",
        "simplicity_verdict": "pass",
        "simplicity": "The saved rule on phone remains legible after reload and matches the persisted completion policy.",
        "visual_verdict": "pass",
        "visual": "The reloaded editor keeps the same layout and shows the configured rule without shift."
      },
      "phone/readonly": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-readonly.png",
        "simplicity_verdict": "pass",
        "simplicity": "A synced workflow on phone keeps the step inspectable while disabling edits and destructive actions.",
        "visual_verdict": "pass",
        "visual": "The read-only badge and disabled controls remain clear and the panel fits without overflow."
      },
      "phone/reset": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-reset.png",
        "simplicity_verdict": "pass",
        "simplicity": "Reset on phone removes only the PR policy and immediately restores the local sentence.",
        "visual_verdict": "pass",
        "visual": "The reset sentence is clear and the surrounding editor layout is unchanged."
      },
      "phone/unrelated": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-unrelated.png",
        "simplicity_verdict": "pass",
        "simplicity": "An unrelated manual step on phone exposes no PR options and stays focused on its local completion state.",
        "visual_verdict": "pass",
        "visual": "The disabled completion control is readable and the empty policy state is obvious."
      },
      "phone/conflicting-trigger": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-conflicting-trigger.png",
        "simplicity_verdict": "pass",
        "simplicity": "The conflict on phone names the turn-start trigger and keeps the PR policy visible until repaired.",
        "visual_verdict": "pass",
        "visual": "The conflict notice wraps cleanly and does not hide the primary rule or save status."
      },
      "desktop/unrelated": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-unrelated.png",
        "simplicity_verdict": "pass",
        "simplicity": "An unrelated manual step on desktop exposes no PR options and stays focused on its local completion state.",
        "visual_verdict": "pass",
        "visual": "The disabled completion control is readable and the empty policy state is obvious."
      },
      "desktop/conflicting-trigger": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-conflicting-trigger.png",
        "simplicity_verdict": "pass",
        "simplicity": "The conflict on desktop names the turn-start trigger and keeps the PR policy visible until repaired.",
        "visual_verdict": "pass",
        "visual": "The conflict notice wraps cleanly and does not hide the primary rule or save status."
      },
      "desktop/overview": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-overview.png",
        "simplicity_verdict": "pass",
        "simplicity": "The workflow strip remains visible above the selected step editor on desktop with one panel and no duplicate controls.",
        "visual_verdict": "pass",
        "visual": "The selected step border, color dot and sentence flow are clear without clipping or overlap."
      },
      "desktop/completion": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-completion.png",
        "simplicity_verdict": "pass",
        "simplicity": "Completion is edited from one phrase on desktop instead of separate form fields.",
        "visual_verdict": "pass",
        "visual": "The option list is readable, contained, and marks the active rule clearly."
      },
      "desktop/custom": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-custom.png",
        "simplicity_verdict": "pass",
        "simplicity": "Custom conditions keep PR state and independent checkboxes together on desktop with local Reset and Done actions.",
        "visual_verdict": "pass",
        "visual": "Fields and checkboxes remain inside the popover or sheet and the draft values are clear."
      },
      "phone/overview": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-overview.png",
        "simplicity_verdict": "pass",
        "simplicity": "The workflow strip remains visible above the selected step editor on phone with one panel and no duplicate controls.",
        "visual_verdict": "pass",
        "visual": "The selected step border, color dot and sentence flow are clear without clipping or overlap."
      },
      "phone/completion": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-completion.png",
        "simplicity_verdict": "pass",
        "simplicity": "Completion is edited from one phrase on phone instead of separate form fields.",
        "visual_verdict": "pass",
        "visual": "The option list is readable, contained, and marks the active rule clearly."
      },
      "phone/custom": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-custom.png",
        "simplicity_verdict": "pass",
        "simplicity": "Custom conditions keep PR state and independent checkboxes together on phone with local Reset and Done actions.",
        "visual_verdict": "pass",
        "visual": "Fields and checkboxes remain inside the popover or sheet and the draft values are clear."
      },
      "desktop/blocked": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-blocked.png",
        "simplicity_verdict": "pass",
        "simplicity": "The blocked state on desktop puts expected and observed evidence, the PR link and recovery actions together.",
        "visual_verdict": "pass",
        "visual": "The status row wraps cleanly above the conversation with readable, reachable actions."
      },
      "desktop/offline": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-offline.png",
        "simplicity_verdict": "pass",
        "simplicity": "The offline state on desktop explains reconnection while keeping the last evidence visible.",
        "visual_verdict": "pass",
        "visual": "The destructive alert is readable beneath the status row without shifting the page."
      },
      "desktop/checking": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-checking.png",
        "simplicity_verdict": "pass",
        "simplicity": "Checking state on desktop uses one live status label and a safe retry path.",
        "visual_verdict": "pass",
        "visual": "The compact checking row shows expected and observed evidence without overflow."
      },
      "desktop/recovered": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-recovered.png",
        "simplicity_verdict": "pass",
        "simplicity": "Recovered state on desktop confirms checks passed after a fresh read.",
        "visual_verdict": "pass",
        "visual": "The success label and evidence remain aligned with no stale warning."
      },
      "phone/blocked": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-blocked.png",
        "simplicity_verdict": "pass",
        "simplicity": "The blocked state on phone puts expected and observed evidence, the PR link and recovery actions together.",
        "visual_verdict": "pass",
        "visual": "The status row wraps cleanly above the conversation with readable, reachable actions."
      },
      "phone/offline": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-offline.png",
        "simplicity_verdict": "pass",
        "simplicity": "The offline state on phone explains reconnection while keeping the last evidence visible.",
        "visual_verdict": "pass",
        "visual": "The destructive alert is readable beneath the status row without shifting the page."
      },
      "phone/checking": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-checking.png",
        "simplicity_verdict": "pass",
        "simplicity": "Checking state on phone uses one live status label and a safe retry path.",
        "visual_verdict": "pass",
        "visual": "The compact checking row shows expected and observed evidence without overflow."
      },
      "phone/recovered": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-recovered.png",
        "simplicity_verdict": "pass",
        "simplicity": "Recovered state on phone confirms checks passed after a fresh read.",
        "visual_verdict": "pass",
        "visual": "The success label and evidence remain aligned with no stale warning."
      },
      "desktop/agent": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-agent.png",
        "simplicity_verdict": "pass",
        "simplicity": "The agent phrase on desktop opens one picker with the default agent and session target choices.",
        "visual_verdict": "pass",
        "visual": "The picker stays inside the viewport with grouped choices and a clear selected state."
      },
      "desktop/session": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-session.png",
        "simplicity_verdict": "pass",
        "simplicity": "Agent & conversation on desktop groups entry and exit lifecycle controls without leaving the selected step.",
        "visual_verdict": "pass",
        "visual": "Labels, selectors and help captions stack cleanly and remain reachable."
      },
      "desktop/exit": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-exit.png",
        "simplicity_verdict": "pass",
        "simplicity": "Completion & cancellation on desktop keeps signal timing and cancel behavior in one group.",
        "visual_verdict": "pass",
        "visual": "Rows remain aligned and helper text does not overlap controls."
      },
      "desktop/advanced": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-advanced.png",
        "simplicity_verdict": "pass",
        "simplicity": "Capacity & queue on desktop presents WIP and feeder controls with clear summaries.",
        "visual_verdict": "pass",
        "visual": "Numeric and select inputs fit the panel with no horizontal scrolling."
      },
      "desktop/board": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-board.png",
        "simplicity_verdict": "pass",
        "simplicity": "Board & access on desktop places manual-move, command-panel and start-step controls together.",
        "visual_verdict": "pass",
        "visual": "Checkboxes and labels keep consistent spacing and target size."
      },
      "desktop/archive": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-archive.png",
        "simplicity_verdict": "pass",
        "simplicity": "Hold & archive on desktop keeps hold state and archive duration controls together.",
        "visual_verdict": "pass",
        "visual": "Rows wrap cleanly with the helper affordance visible."
      },
      "phone/agent": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-agent.png",
        "simplicity_verdict": "pass",
        "simplicity": "The agent phrase on phone opens one picker with the default agent and session target choices.",
        "visual_verdict": "pass",
        "visual": "The picker stays inside the viewport with grouped choices and a clear selected state."
      },
      "phone/session": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-session.png",
        "simplicity_verdict": "pass",
        "simplicity": "Agent & conversation on phone groups entry and exit lifecycle controls without leaving the selected step.",
        "visual_verdict": "pass",
        "visual": "Labels, selectors and help captions stack cleanly and remain reachable."
      },
      "phone/exit": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-exit.png",
        "simplicity_verdict": "pass",
        "simplicity": "Completion & cancellation on phone keeps signal timing and cancel behavior in one group.",
        "visual_verdict": "pass",
        "visual": "Rows remain aligned and helper text does not overlap controls."
      },
      "phone/advanced": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-advanced.png",
        "simplicity_verdict": "pass",
        "simplicity": "Capacity & queue on phone presents WIP and feeder controls with clear summaries.",
        "visual_verdict": "pass",
        "visual": "Numeric and select inputs fit the panel with no horizontal scrolling."
      },
      "phone/board": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-board.png",
        "simplicity_verdict": "pass",
        "simplicity": "Board & access on phone places manual-move, command-panel and start-step controls together.",
        "visual_verdict": "pass",
        "visual": "Checkboxes and labels keep consistent spacing and target size."
      },
      "phone/archive": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-archive.png",
        "simplicity_verdict": "pass",
        "simplicity": "Hold & archive on phone keeps hold state and archive duration controls together.",
        "visual_verdict": "pass",
        "visual": "Rows wrap cleanly with the helper affordance visible."
      },
      "desktop/rules": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-rules.png",
        "simplicity_verdict": "pass",
        "simplicity": "Add rule on desktop stays adjacent to the configured moves and opens a compact event picker.",
        "visual_verdict": "pass",
        "visual": "The three existing rules and the open event list are readable without overlap."
      },
      "desktop/conflict": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-conflict.png",
        "simplicity_verdict": "pass",
        "simplicity": "The closed-PR move on desktop remains visible beside the PR policy and explains the incompatibility.",
        "visual_verdict": "pass",
        "visual": "The amber conflict banner and unsaved label fit the panel on this width."
      },
      "phone/rules": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-rules.png",
        "simplicity_verdict": "pass",
        "simplicity": "Add rule on phone stays adjacent to the configured moves and opens a compact event picker.",
        "visual_verdict": "pass",
        "visual": "The three existing rules and the open event list are readable without overlap."
      },
      "phone/conflict": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-conflict.png",
        "simplicity_verdict": "pass",
        "simplicity": "The closed-PR move on phone remains visible beside the PR policy and explains the incompatibility.",
        "visual_verdict": "pass",
        "visual": "The amber conflict banner and unsaved label fit the panel on this width."
      },
      "desktop/localized": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-localized.png",
        "simplicity_verdict": "pass",
        "simplicity": "Long pseudo-localized labels on desktop reflow within the same sentence controls.",
        "visual_verdict": "pass",
        "visual": "Translated copy wraps inside the panel without clipping or horizontal overflow."
      },
      "desktop/zoom": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-zoom.png",
        "simplicity_verdict": "pass",
        "simplicity": "The completion picker on desktop remains usable at the zoom equivalent and reports the same choices.",
        "visual_verdict": "pass",
        "visual": "The menu or drawer stays inside the viewport and the focused option remains readable."
      },
      "desktop/short-viewport": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/desktop-short-viewport.png",
        "simplicity_verdict": "pass",
        "simplicity": "The completion picker on desktop remains reachable in the short viewport with its actions scrollable.",
        "visual_verdict": "pass",
        "visual": "The surface stays within the viewport and the final choice is reachable without clipping."
      },
      "phone/localized": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-localized.png",
        "simplicity_verdict": "pass",
        "simplicity": "Long pseudo-localized labels on phone reflow within the same sentence controls.",
        "visual_verdict": "pass",
        "visual": "Translated copy wraps inside the panel without clipping or horizontal overflow."
      },
      "phone/zoom": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-zoom.png",
        "simplicity_verdict": "pass",
        "simplicity": "The completion picker on phone remains usable at the zoom equivalent and reports the same choices.",
        "visual_verdict": "pass",
        "visual": "The menu or drawer stays inside the viewport and the focused option remains readable."
      },
      "phone/short-viewport": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/journey-captures/phone-short-viewport.png",
        "simplicity_verdict": "pass",
        "simplicity": "The completion picker on phone remains reachable in the short viewport with its actions scrollable.",
        "visual_verdict": "pass",
        "visual": "The surface stays within the viewport and the final choice is reachable without clipping."
      }
    },
    "resolution": "Added the release highlight path to the declared inputs after PR publication; no behavior or UI changed, so current verification and surface captures were retained."
  }
]
```
