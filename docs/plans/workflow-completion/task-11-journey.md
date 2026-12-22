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
    "apps/backend/internal/task/repository/sqlite/workflow_completion_recovery.go",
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
    "apps/backend/internal/orchestrator/workflow_owner_clients_model_test.go",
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
    "apps/web/hooks/domains/settings/use-workflow-settings.ts",
    "apps/web/hooks/domains/settings/use-workflow-settings.test.ts",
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
    ".changelog/pr-6088.json",
    "apps/backend/internal/github/completion_ci_regression_test.go",
    "apps/backend/internal/orchestrator/workflow_completion_recovery_test.go",
    "apps/backend/internal/orchestrator/workflow_review_guard_test.go",
    "apps/backend/internal/orchestrator/workflow_wait_review_test.go",
    "apps/backend/internal/task/repository/sqlite/git_snapshots.go",
    "apps/backend/internal/task/repository/sqlite/review_input_digest.go",
    "apps/backend/internal/task/repository/sqlite/workflow_completion_recovery_test.go",
    "apps/backend/internal/task/repository/sqlite/workflow_wait_projection_test.go",
    "apps/backend/internal/task/statussummary/workflow_completion_wait_test.go",
    "apps/backend/internal/mcp/handlers/workflow_revision_failclosed_test.go",
    "apps/backend/internal/mcp/handlers/workflow_wait_verification_test.go",
    "apps/web/components/settings/settings-prompt-editor.tsx",
    "apps/web/components/settings/settings-save-provider.tsx",
    "apps/web/components/settings/use-workflow-draft-contributor.ts",
    "apps/web/components/settings/use-workflow-draft-contributor.test.ts"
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
(cd apps/backend && go test -trimpath -tags fts5 -p 1 -race -count=1 -v ./internal/orchestrator ./internal/mcp/handlers ./internal/task/repository/sqlite ./internal/task/statussummary ./internal/github -run '^Test(WorkflowCompletionAutomaticRecovery|WorkflowReviewMoveGuard|WorkflowReviewerReplyWait|WorkflowCompletionCIRequiresStableBaseAndPromotionEvidence|WorkflowCompletionRecovery.*|WorkflowCompletionReviewFailsClosedOnReadErrors|WorkflowWaitTrustedVerificationIsExplicitlyUnsupported|GetCurrentWorkflowWaitForTaskProjectsOnlyPrimaryRecipient|WorkflowCompletionSummaryFromWait)$')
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
[{"id":"journey-1","attempt":1,"revision":"094fe7eb06a286b64d2766059f86cd2fa2dbb707 + dirty worktree; digest binds declared order inputs","digest":"b6178d13192f1712a3a73dc8583276afa8f8d31892d39c178ea8d2b39b0f537f","command":"PostgreSQL-enabled TestWorkflowJourney/TestWorkflowPublicJourney race selector; sqlguard; full race store conformance; Chromium and mobile-chrome listed workflow E2E suites plus public saved-prompt reference test","observed":"TestWorkflowJourney/journey-1 and TestWorkflowPublicJourney/journey-1 passed under race with isolated PostgreSQL coverage for review revision and 75-minute CI/process wait behavior. SQL guard and full race store conformance passed with PostgreSQL enabled. Chromium public-reference and workflow suites passed 45 tests; mobile-chrome suites passed 20 tests. All 72 declared desktop and phone surfaces were captured, inspected and reviewed with persisted readback from the E2E flows.","evidence":["/root/.cache/kdev-control/runs/workflow-completion/order11-journey-backend-final.log","/root/.cache/kdev-control/runs/workflow-completion/order11-sqlguard-final.log","/root/.cache/kdev-control/runs/workflow-completion/order11-storeconformance-final.log","/root/.cache/kdev-control/runs/workflow-completion/order11-e2e-chromium-full-final.log","/root/.cache/kdev-control/runs/workflow-completion/order11-e2e-mobile-full-final.log"],"sha256":{"/root/.cache/kdev-control/runs/workflow-completion/order11-journey-backend-final.log":"f6423b138a4133e7647492adca202b8500c5b0cefd584a6efed6c2386dbcb1de","/root/.cache/kdev-control/runs/workflow-completion/order11-sqlguard-final.log":"11193a857354312d0d0af7b9c72eb5ab0d5d2b5df350ed8354904bdce6176033","/root/.cache/kdev-control/runs/workflow-completion/order11-storeconformance-final.log":"0c5fc41334e45ba63dfb511a4e5dc74ef1d17b9c8d262b34569061eb1cc0881f","/root/.cache/kdev-control/runs/workflow-completion/order11-e2e-chromium-full-final.log":"b1473656a27a120ee00484d8d7a15566106946afa359187b8a05b747567c0b31","/root/.cache/kdev-control/runs/workflow-completion/order11-e2e-mobile-full-final.log":"f128e48d26c87cf018ab686699beb697863442e6d6ec85211f2f711b5dc770bc"},"verdict":"pass"},{"id":"journey-1","attempt":2,"revision":"094fe7eb06a286b64d2766059f86cd2fa2dbb707 + dirty worktree; lint-only refactor inputs","digest":"2aada1fb339371a0680bfe60d8a6c22656d9d324d9d0d6d293d0ed0b35249718","command":"PostgreSQL-enabled TestWorkflowJourney/TestWorkflowPublicJourney race selector; sqlguard; full race store conformance; reused Chromium and mobile-chrome workflow E2E logs and reviewed surface captures","observed":"After the lint-only refactor of shared workflow code, the PostgreSQL-enabled TestWorkflowJourney/TestWorkflowPublicJourney race selector, sqlguard and full race store conformance passed against the current declared inputs. Frontend code was unchanged, so the recorded Chromium/mobile workflow E2E logs and all 72 surface review captures remain bound to the same UI.","evidence":["/root/.cache/kdev-control/runs/workflow-completion/lintfix-order11-journey-backend.log","/root/.cache/kdev-control/runs/workflow-completion/lintfix-order11-sqlguard.log","/root/.cache/kdev-control/runs/workflow-completion/lintfix-order11-storeconformance.log","/root/.cache/kdev-control/runs/workflow-completion/order11-e2e-chromium-full-final.log","/root/.cache/kdev-control/runs/workflow-completion/order11-e2e-mobile-full-final.log"],"sha256":{"/root/.cache/kdev-control/runs/workflow-completion/lintfix-order11-journey-backend.log":"d9a6a68d2fd6c0d6b9c361d67e4638fc600f7bcc3aa8c53626ca9d8f04f255f6","/root/.cache/kdev-control/runs/workflow-completion/lintfix-order11-sqlguard.log":"b2c467b9872d200925a4ebfca7048935ca186254fb1f535fb69cae6e895851de","/root/.cache/kdev-control/runs/workflow-completion/lintfix-order11-storeconformance.log":"9d6fea41e963f33a6bee3f83a6f49c22aa42d169d809506aad4ce8716035d363","/root/.cache/kdev-control/runs/workflow-completion/order11-e2e-chromium-full-final.log":"b1473656a27a120ee00484d8d7a15566106946afa359187b8a05b747567c0b31","/root/.cache/kdev-control/runs/workflow-completion/order11-e2e-mobile-full-final.log":"f128e48d26c87cf018ab686699beb697863442e6d6ec85211f2f711b5dc770bc"},"verdict":"pass","resolution":"Refreshed proof after lint-only refactors to shared workflow code and declaration of split source inputs; reran the exact affected selector against the current digest."},{"id":"journey-1","attempt":3,"revision":"094fe7eb06a286b64d2766059f86cd2fa2dbb707 + dirty worktree; changelog declaration refresh","digest":"8dc1552d757dd2a050b81454a3fb9a39c51f585bffc4027dfe90474c03317723","command":"Declared .changelog/pr-6088.json in the integrated journey inputs; reused current PostgreSQL race journey, sqlguard, full race store conformance, E2E logs, and reviewed surface captures.","observed":"Only the release highlight input was added; code and frontend were unchanged. The current backend, persistence, E2E logs, and all 72 reviewed surface captures remain valid for the updated digest.","evidence":["/root/.cache/kdev-control/runs/workflow-completion/lintfix-order11-journey-backend.log","/root/.cache/kdev-control/runs/workflow-completion/lintfix-order11-sqlguard.log","/root/.cache/kdev-control/runs/workflow-completion/lintfix-order11-storeconformance.log","/root/.cache/kdev-control/runs/workflow-completion/order11-e2e-chromium-full-final.log","/root/.cache/kdev-control/runs/workflow-completion/order11-e2e-mobile-full-final.log"],"verdict":"pass","resolution":"Added the release highlight path to the declared inputs after PR publication; no behavior or UI changed, so current verification and surface captures were retained."},{"id":"journey-1","attempt":4,"revision":"302488ec8452fd69552f4a8371ce4420ef1eb28e + PR #6088 review correction worktree; digest binds declared order inputs","digest":"936894ac913e4057e581c5a689cf6ec40045f60833737d57baedb8e7f8fafff5","command":"PostgreSQL-enabled TestWorkflowJourney/TestWorkflowPublicJourney and regression selectors, SQL guard, store conformance, and full Chromium/mobile-chrome workflow E2E suites with fresh captures","observed":"TestWorkflowJourney/TestWorkflowPublicJourney and the review regression selectors passed, SQL guard reported no findings, store conformance passed, and the full desktop (41 tests) and mobile-chrome (20 tests) workflow E2E suites passed with fresh captures reviewed for all 72 journey surfaces.","evidence":["/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/order11-journey.log","/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/order11-regressions.log","/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/order11-sqlguard.log","/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/order11-storeconformance.log","/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/order11-e2e-chromium.log","/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/order11-e2e-mobile.log","/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/go-lint-changed.log"],"verdict":"pass","sha256":{"/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/desktop-advanced.png":"ffc53fd4130d6ed6dde52d93d9127e6a935ed72e4ffaa466fb209f59fdd74c22","/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/desktop-agent.png":"74ea05aa4d8f17eb0dc44eeedfc28017e10f918400fe83320862fb3bda5d7127","/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/desktop-archive.png":"854f0867325c409b390f3d46917f1c4587ba4e766c5490558d1978e17b985d36","/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/desktop-blocked.png":"5d43ae097855f3d950a09640733098f0cfcfdc46f085a79694c5a5889fdb6a7c","/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/desktop-board.png":"a18cd583d4577e956cd06a47750bd5d9aec3e6fa159ff5c4e6c567b8fd5f2134","/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/desktop-checking.png":"890543c221dee5d8f6b2cc911f8e97f3f9524e6e8a345e2fa45a7c41febd8784","/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/desktop-completion.png":"52b8f3c1ced1630b7e497cf080fda455cbd3a2dfce1c4427a85a858d9d1eb975","/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/desktop-conflict.png":"b43b892c371d1e28236830acd3b9346989627fbe132650e3c6d524ff7abeb342","/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/desktop-conflicting-trigger.png":"48c489b614fc194e04611e77402aa7873fe32bd98e1c351ff678342e8e5a3b9e","/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/desktop-custom.png":"5daa15fc361b800216926eba1035ca9f0d305d2b3e9f053095a61807a69082f6","/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/desktop-default.png":"8194a188b14754f367bb58faced7c6cf4f9d95dfc2208a4210ccb05d0fdb05f0","/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/desktop-done.png":"c5dd27623da5b317c48dd44aaa97f15b7241ddb86433ffdbfe9711001c09ad80","/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/desktop-exit.png":"3f46b85629cbfdb0148e25a020479c560b6f6f154416ad805416af5cbdc0df52","/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/desktop-expanded.png":"e32885afcad03773b30b02fddb0d8d56aa4baaf93f4a791f76c640ff6624a99c","/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/desktop-invalid.png":"eac5d5444ad74b1baf6a21f8c9e39f65b78a0b7f8b8d667a5fd6b10b48f7c03b","/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/desktop-localized.png":"149d9751586787bc3e7fa0931ec3ab9a20de65a1af907973bbf8b850787673f6","/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/desktop-offline.png":"1eb905af3a3dd8c2feb89e558b940d3efe02cd14b7f1cb6f0cfde224225e9952","/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/desktop-overview.png":"8545ca6831b6220da343758b98e6f629904ef3d3c3658621bcda21ff2e145b1d","/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/desktop-readonly.png":"6120839af5ddef2d31a84dd25fd1cbc095caab929d8cefdd18e7c634de9de77f","/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/desktop-recovered.png":"544e478cf4c41b888f45cdc1238c1cdd1443b7f7ee72cd2e0d266c2ee3ebf6ad","/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/desktop-reset.png":"ce8e690825fbecb47371694c1e0326deb3f9af739af60b9a9c2bac26eb732191","/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/desktop-review.png":"03a107221237399c084eb168162b45265252c6d247e4408f4927cc6610bb61b9","/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/desktop-rules.png":"f3f413b09b4b88a050362845d43a82562766d3e9744bf80ac532643500eb8668","/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/desktop-saved.png":"3dad20e906f16ef991d6f557b3c41519d3fbd06d6ba36760cbacb350ce2f4739","/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/desktop-session.png":"0305b7e402e7294fd1173408422fcacd70849bb338ddc2960ec953480c21c803","/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/desktop-settings-configured.png":"1330ff3e2c70e9d879e7205711d37ccd242b85a3755db9c9c39bddd141e4624b","/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/desktop-settings-conflicting-trigger.png":"2a980211e71d9fd2dda66dca3743d6e5888599805ba9435cd0d3add9ae8d588a","/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/desktop-settings-default.png":"8894a39f7fe22ab3f0d755bd106ffa95a3115a6d64353f2a65e5a46f2c4eefdc","/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/desktop-settings-readonly.png":"714f8260f37c7d62ea98b1765bae61c6cf076a07e70515c77249ccf1ec870b5f","/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/desktop-settings-reset.png":"7948fe6facc4ca15080457eaa7b5857135ab294a19578af26f72b779f2b6aa37","/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/desktop-settings-unrelated.png":"3f1234f3d913396d75e85a6b074364bd2fb8ab731b18800241de628057edefab","/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/desktop-settings-validation.png":"af31742ce8c5b51a7c2dd8efac448e0589c1e2ee49c20bcfb1acf48d87ad8568","/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/desktop-short-viewport.png":"04268c0aa0ce61659d03eed37ab83bcab42bd82e185361ae844d10beb4aee9ce","/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/desktop-unrelated.png":"175deab84036800135422353cd350ea0e99c1c66f40b1901374d65d8aae75f3a","/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/desktop-wait.png":"65177663aa75f361b19eaab1cb7481e5490df323ac8ec1dabc41b9cd312b22e4","/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/desktop-zoom.png":"310753768920d974482556ae0574feb9f0fa26692c0f2f7c49fc5881394c6591","/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/phone-advanced.png":"0e52132630b83b879449f9248e5e366c8bd3ce3b790b9e4d073222be20b82844","/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/phone-agent.png":"d3414b7d501f162a3fccf2628c42f6c033df19301a4f413eeea202e735f36b04","/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/phone-archive.png":"2fc4fd9a6485dc2fecd36672821134e3e731ff01eb81460fd393ec4a2b2aae87","/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/phone-blocked.png":"2396ca3b1f22514b8ec2c16435c595b72adadae85e900f1628bf62be86c969ee","/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/phone-board.png":"ba98d76a9e774df815c61649d820eff9afc5b429907e1c3a09030e40c55bdb28","/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/phone-checking.png":"7c5fd85745c6f7a9e66ddae134a075a145d5c1596d5e16f08429a60afc41faa7","/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/phone-completion.png":"247cb2d870e46836cc23c6b4bfae30480ea57a7449933f5e2b67fd1bcc24940d","/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/phone-conflict.png":"19de684802eee7f41bcf920bb47353597ec28078787f601f3b4a2f23e1ca00bb","/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/phone-conflicting-trigger.png":"8d11f3063818c629e57af3feae8751d09311ec121d6ef698fb0b538a9cf4f839","/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/phone-custom.png":"ed2dc8d53875c4d6cf0579efc4dc1180475f9b6f7c45a24e2042d8ccca77f184","/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/phone-default.png":"334aaba0114af74256916e307e34c91f7ab83b73cc717dba92f2013c8ce50980","/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/phone-done.png":"03794340702435a95df0ff848a79784e14304d47215dc63aa45123070619974c","/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/phone-exit.png":"aef735d0792b1922bd11d4cad70d9aa9ea7ac5dbd9b75a76ab7dc9d606e305b3","/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/phone-expanded.png":"e053deb18c6b7b47b5bd0bd3da7dbd07f2ca481134fc5ca906f5402a1f143d46","/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/phone-invalid.png":"1261f671158ccdbca481edf62247cd03af3984b4d8fd2f9ee1a246b88e4821ed","/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/phone-localized.png":"9c4d53a192b14a506275ae069603cfa13bc7eb63ee2d70a102935bba3d15ae6a","/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/phone-offline.png":"2ce6b5061b8fada8ca8097d5c85a44d15286d8df962443580b5118eb259d04e5","/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/phone-overview.png":"251e7cc16548f6c3895fd72a90a26176d80689ded1fdf92cde619cbb3f8ab960","/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/phone-readonly.png":"55de9d310237d8279a9c2ae2fe354944484f01373c7f15d9b701434583e4754a","/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/phone-recovered.png":"67c13e2f80a72d8574cc21dd88c31435162c924f4691647eb3ea73186acbac5a","/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/phone-reset.png":"8b60dd0631d9cb8b726caa17054232462d06c209c30c0d98120dd27d0fd72995","/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/phone-review.png":"e49e7eed43e661a21eb72cbd54e41113a0c83cab49536d661ed47fbc58af07bc","/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/phone-rules.png":"2b154d6dfd8d89e7e94ba677be2c106248c9d5b7f711d1479e0fe3e4a3dd4dd5","/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/phone-saved.png":"2905e1ba77bfe96a83a008975e2e3a29ca39cde305d5dc9a83df75c7d61a0f9a","/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/phone-session.png":"af7b39f0d66c34d958c47488daf0739c8f64b4f3f61d8b492ef16fcd6c2bfdc4","/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/phone-settings-configured.png":"c83c204c2f5576dd676cde6293f31c0b2d902c6cffbdeda880d788a78630e059","/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/phone-settings-conflicting-trigger.png":"402089e3362a4d80704ef553523dc409d130a37ff7ed40b0102de2146bb8d769","/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/phone-settings-default.png":"6d493a492838c0155a741fb8a2b60179474c5360d638a2ed787f954c303711e3","/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/phone-settings-readonly.png":"865a9f01f0f5fb98f58073dbbd4cea38e839383651e3e14d4ee1793d752bc415","/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/phone-settings-reset.png":"22cabee7d754fbb27662d85451ccdc447ca8fbb1c9450f87dab5ba2ab0f20c03","/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/phone-settings-unrelated.png":"1fcde47cd671ed2ac679a249d09d7a18b854c4269692840d6d99c69b3e951fc3","/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/phone-settings-validation.png":"ea39a4c8a372ff12544674e19305638298b84c26607774a51f7439007c95538e","/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/phone-short-viewport.png":"be8a3e739f60582e644208322db715a0c438869646ae2614af0e27ccac50a4ab","/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/phone-unrelated.png":"334aaba0114af74256916e307e34c91f7ab83b73cc717dba92f2013c8ce50980","/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/phone-wait.png":"8643fa81c3ede2f6b69cb0fcf9e17fa2b24467743d1ed7ad68cedb6ac37d4cfc","/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/phone-zoom.png":"156595d076625a2596081be974e2a546c4228ca56598b295871c771906af3e05","/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/go-lint-changed.log":"adfe48507b04540ba98b3dad852ff8833f36d41ca5b5c4013142e4f5c0633352","/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/order11-e2e-chromium.log":"88793f8a2849520d2c112becd0c7ad94f752d20be8c0cd7b841f5e5a32536623","/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/order11-e2e-mobile.log":"0c77e440f6a3fdbeb44b2d1713c674b2b82636e30f0b14dab83882608befcbf6","/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/order11-journey.log":"879e5390f9a30b1f0c546e5e806973df52daadfd6d3c65e0b077d0da109d0125","/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/order11-regressions.log":"2f631346b0442b13c91cf1f46c8e1228a33334e06953e5d1e85485f4b9d15824","/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/order11-sqlguard.log":"aebb3cb288942d04b518f95ab63bae23b6895a6007f239de63e17b146cd85c2d","/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/order11-storeconformance.log":"68ad4b8168d39d0aae4d61ef92b9d61ff0e0d0bb578e0198afaa2ff40d7cc011"},"resolution":"Corrected the PR #6088 review findings and refreshed affected proof and declarations against the current digest.","review":{"desktop/review":{"capture":"/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/desktop-review.png","simplicity_verdict":"pass","simplicity":"The selected review-step conversation on desktop shows the review status row above the focused session.","visual_verdict":"pass","visual":"The status evidence and conversation surfaces remain separated and readable."},"desktop/wait":{"capture":"/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/desktop-wait.png","simplicity_verdict":"pass","simplicity":"The selected wait conversation on desktop keeps the waiting reason and recovery actions visible.","visual_verdict":"pass","visual":"The waiting row wraps cleanly above the selected conversation."},"desktop/done":{"capture":"/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/desktop-done.png","simplicity_verdict":"pass","simplicity":"The done-step conversation on desktop confirms checks passed while keeping the selected session focused.","visual_verdict":"pass","visual":"The success status, PR link and conversation layout remain aligned."},"phone/review":{"capture":"/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/phone-review.png","simplicity_verdict":"pass","simplicity":"The selected review-step conversation on phone shows the review status row above the focused session.","visual_verdict":"pass","visual":"The status evidence and conversation surfaces remain separated and readable."},"phone/wait":{"capture":"/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/phone-wait.png","simplicity_verdict":"pass","simplicity":"The selected wait conversation on phone keeps the waiting reason and recovery actions visible.","visual_verdict":"pass","visual":"The waiting row wraps cleanly above the selected conversation."},"phone/done":{"capture":"/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/phone-done.png","simplicity_verdict":"pass","simplicity":"The done-step conversation on phone confirms checks passed while keeping the selected session focused.","visual_verdict":"pass","visual":"The success status, PR link and conversation layout remain aligned."},"desktop/settings-default":{"capture":"/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/desktop-settings-default.png","simplicity_verdict":"pass","simplicity":"The workflow settings card on desktop shows the untouched default workflow without extra policy controls.","visual_verdict":"pass","visual":"The card header, step strip and details stay aligned within the settings shell."},"desktop/settings-configured":{"capture":"/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/desktop-settings-configured.png","simplicity_verdict":"pass","simplicity":"The workflow settings card on desktop shows the configured completion rule and selected step together.","visual_verdict":"pass","visual":"The configured sentence remains readable within the expanded card."},"desktop/settings-validation":{"capture":"/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/desktop-settings-validation.png","simplicity_verdict":"pass","simplicity":"The workflow settings card on desktop keeps validation conflict visible and blocks silent saving.","visual_verdict":"pass","visual":"The amber validation message and unsaved marker remain readable in the card."},"desktop/settings-readonly":{"capture":"/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/desktop-settings-readonly.png","simplicity_verdict":"pass","simplicity":"The workflow settings card on desktop shows the synced read-only badge with edits disabled.","visual_verdict":"pass","visual":"The card header, details and step strip remain contained without overflow."},"desktop/settings-reset":{"capture":"/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/desktop-settings-reset.png","simplicity_verdict":"pass","simplicity":"The workflow settings card on desktop reflects the local reset without losing workflow details.","visual_verdict":"pass","visual":"The restored local sentence is clear and the card layout remains stable."},"phone/settings-default":{"capture":"/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/phone-settings-default.png","simplicity_verdict":"pass","simplicity":"The workflow settings card on phone shows the untouched default workflow without extra policy controls.","visual_verdict":"pass","visual":"The card header, step strip and details stay aligned within the settings shell."},"phone/settings-configured":{"capture":"/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/phone-settings-configured.png","simplicity_verdict":"pass","simplicity":"The workflow settings card on phone shows the configured completion rule and selected step together.","visual_verdict":"pass","visual":"The configured sentence remains readable within the expanded card."},"phone/settings-validation":{"capture":"/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/phone-settings-validation.png","simplicity_verdict":"pass","simplicity":"The workflow settings card on phone keeps validation conflict visible and blocks silent saving.","visual_verdict":"pass","visual":"The amber validation message and unsaved marker remain readable in the card."},"phone/settings-readonly":{"capture":"/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/phone-settings-readonly.png","simplicity_verdict":"pass","simplicity":"The workflow settings card on phone shows the synced read-only badge with edits disabled.","visual_verdict":"pass","visual":"The card header, details and step strip remain contained without overflow."},"phone/settings-reset":{"capture":"/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/phone-settings-reset.png","simplicity_verdict":"pass","simplicity":"The workflow settings card on phone reflects the local reset without losing workflow details.","visual_verdict":"pass","visual":"The restored local sentence is clear and the card layout remains stable."},"phone/settings-unrelated":{"capture":"/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/phone-settings-unrelated.png","simplicity_verdict":"pass","simplicity":"The workflow settings card on phone keeps an unrelated manual step's settings readable.","visual_verdict":"pass","visual":"The expanded access group and card body wrap cleanly on this width."},"phone/settings-conflicting-trigger":{"capture":"/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/phone-settings-conflicting-trigger.png","simplicity_verdict":"pass","simplicity":"The workflow settings card on phone explains the named conflicting trigger before saving.","visual_verdict":"pass","visual":"The conflict notice wraps cleanly inside the card without obscuring controls."},"desktop/settings-unrelated":{"capture":"/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/desktop-settings-unrelated.png","simplicity_verdict":"pass","simplicity":"The workflow settings card on desktop keeps an unrelated manual step's settings readable.","visual_verdict":"pass","visual":"The expanded access group and card body wrap cleanly on this width."},"desktop/settings-conflicting-trigger":{"capture":"/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/desktop-settings-conflicting-trigger.png","simplicity_verdict":"pass","simplicity":"The workflow settings card on desktop explains the named conflicting trigger before saving.","visual_verdict":"pass","visual":"The conflict notice wraps cleanly inside the card without obscuring controls."},"desktop/default":{"capture":"/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/desktop-default.png","simplicity_verdict":"pass","simplicity":"The untouched default workflow opens directly on the selected manual step on desktop without extra setup choices.","visual_verdict":"pass","visual":"The compact header, sentence controls and prompt area stay aligned and fully inside the viewport."},"desktop/expanded":{"capture":"/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/desktop-expanded.png","simplicity_verdict":"pass","simplicity":"Step settings reveals all five groups in one accordion on desktop without duplicating controls.","visual_verdict":"pass","visual":"Group headings, separators and summaries fit inside the panel without horizontal overflow."},"desktop/invalid":{"capture":"/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/desktop-invalid.png","simplicity_verdict":"pass","simplicity":"An incompatible local draft on desktop becomes visibly unsaved and explains the repair before persistence.","visual_verdict":"pass","visual":"The amber conflict callout is readable above unchanged controls and the unsaved marker stays visible."},"desktop/saved":{"capture":"/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/desktop-saved.png","simplicity_verdict":"pass","simplicity":"The saved rule on desktop remains legible after reload and matches the persisted completion policy.","visual_verdict":"pass","visual":"The reloaded editor keeps the same layout and shows the configured rule without shift."},"desktop/readonly":{"capture":"/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/desktop-readonly.png","simplicity_verdict":"pass","simplicity":"A synced workflow on desktop keeps the step inspectable while disabling edits and destructive actions.","visual_verdict":"pass","visual":"The read-only badge and disabled controls remain clear and the panel fits without overflow."},"desktop/reset":{"capture":"/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/desktop-reset.png","simplicity_verdict":"pass","simplicity":"Reset on desktop removes only the PR policy and immediately restores the local sentence.","visual_verdict":"pass","visual":"The reset sentence is clear and the surrounding editor layout is unchanged."},"phone/default":{"capture":"/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/phone-default.png","simplicity_verdict":"pass","simplicity":"The untouched default workflow opens directly on the selected manual step on phone without extra setup choices.","visual_verdict":"pass","visual":"The compact header, sentence controls and prompt area stay aligned and fully inside the viewport."},"phone/expanded":{"capture":"/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/phone-expanded.png","simplicity_verdict":"pass","simplicity":"Step settings reveals all five groups in one accordion on phone without duplicating controls.","visual_verdict":"pass","visual":"Group headings, separators and summaries fit inside the panel without horizontal overflow."},"phone/invalid":{"capture":"/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/phone-invalid.png","simplicity_verdict":"pass","simplicity":"An incompatible local draft on phone becomes visibly unsaved and explains the repair before persistence.","visual_verdict":"pass","visual":"The amber conflict callout is readable above unchanged controls and the unsaved marker stays visible."},"phone/saved":{"capture":"/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/phone-saved.png","simplicity_verdict":"pass","simplicity":"The saved rule on phone remains legible after reload and matches the persisted completion policy.","visual_verdict":"pass","visual":"The reloaded editor keeps the same layout and shows the configured rule without shift."},"phone/readonly":{"capture":"/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/phone-readonly.png","simplicity_verdict":"pass","simplicity":"A synced workflow on phone keeps the step inspectable while disabling edits and destructive actions.","visual_verdict":"pass","visual":"The read-only badge and disabled controls remain clear and the panel fits without overflow."},"phone/reset":{"capture":"/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/phone-reset.png","simplicity_verdict":"pass","simplicity":"Reset on phone removes only the PR policy and immediately restores the local sentence.","visual_verdict":"pass","visual":"The reset sentence is clear and the surrounding editor layout is unchanged."},"phone/unrelated":{"capture":"/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/phone-unrelated.png","simplicity_verdict":"pass","simplicity":"An unrelated manual step on phone exposes no PR options and stays focused on its local completion state.","visual_verdict":"pass","visual":"The disabled completion control is readable and the empty policy state is obvious."},"phone/conflicting-trigger":{"capture":"/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/phone-conflicting-trigger.png","simplicity_verdict":"pass","simplicity":"The conflict on phone names the turn-start trigger and keeps the PR policy visible until repaired.","visual_verdict":"pass","visual":"The conflict notice wraps cleanly and does not hide the primary rule or save status."},"desktop/unrelated":{"capture":"/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/desktop-unrelated.png","simplicity_verdict":"pass","simplicity":"An unrelated manual step on desktop exposes no PR options and stays focused on its local completion state.","visual_verdict":"pass","visual":"The disabled completion control is readable and the empty policy state is obvious."},"desktop/conflicting-trigger":{"capture":"/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/desktop-conflicting-trigger.png","simplicity_verdict":"pass","simplicity":"The conflict on desktop names the turn-start trigger and keeps the PR policy visible until repaired.","visual_verdict":"pass","visual":"The conflict notice wraps cleanly and does not hide the primary rule or save status."},"desktop/overview":{"capture":"/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/desktop-overview.png","simplicity_verdict":"pass","simplicity":"The workflow strip remains visible above the selected step editor on desktop with one panel and no duplicate controls.","visual_verdict":"pass","visual":"The selected step border, color dot and sentence flow are clear without clipping or overlap."},"desktop/completion":{"capture":"/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/desktop-completion.png","simplicity_verdict":"pass","simplicity":"Completion is edited from one phrase on desktop instead of separate form fields.","visual_verdict":"pass","visual":"The option list is readable, contained, and marks the active rule clearly."},"desktop/custom":{"capture":"/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/desktop-custom.png","simplicity_verdict":"pass","simplicity":"Custom conditions keep PR state and independent checkboxes together on desktop with local Reset and Done actions.","visual_verdict":"pass","visual":"Fields and checkboxes remain inside the popover or sheet and the draft values are clear."},"phone/overview":{"capture":"/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/phone-overview.png","simplicity_verdict":"pass","simplicity":"The workflow strip remains visible above the selected step editor on phone with one panel and no duplicate controls.","visual_verdict":"pass","visual":"The selected step border, color dot and sentence flow are clear without clipping or overlap."},"phone/completion":{"capture":"/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/phone-completion.png","simplicity_verdict":"pass","simplicity":"Completion is edited from one phrase on phone instead of separate form fields.","visual_verdict":"pass","visual":"The option list is readable, contained, and marks the active rule clearly."},"phone/custom":{"capture":"/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/phone-custom.png","simplicity_verdict":"pass","simplicity":"Custom conditions keep PR state and independent checkboxes together on phone with local Reset and Done actions.","visual_verdict":"pass","visual":"Fields and checkboxes remain inside the popover or sheet and the draft values are clear."},"desktop/blocked":{"capture":"/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/desktop-blocked.png","simplicity_verdict":"pass","simplicity":"The blocked state on desktop puts expected and observed evidence, the PR link and recovery actions together.","visual_verdict":"pass","visual":"The status row wraps cleanly above the conversation with readable, reachable actions."},"desktop/offline":{"capture":"/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/desktop-offline.png","simplicity_verdict":"pass","simplicity":"The offline state on desktop explains reconnection while keeping the last evidence visible.","visual_verdict":"pass","visual":"The destructive alert is readable beneath the status row without shifting the page."},"desktop/checking":{"capture":"/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/desktop-checking.png","simplicity_verdict":"pass","simplicity":"Checking state on desktop uses one live status label and a safe retry path.","visual_verdict":"pass","visual":"The compact checking row shows expected and observed evidence without overflow."},"desktop/recovered":{"capture":"/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/desktop-recovered.png","simplicity_verdict":"pass","simplicity":"Recovered state on desktop confirms checks passed after a fresh read.","visual_verdict":"pass","visual":"The success label and evidence remain aligned with no stale warning."},"phone/blocked":{"capture":"/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/phone-blocked.png","simplicity_verdict":"pass","simplicity":"The blocked state on phone puts expected and observed evidence, the PR link and recovery actions together.","visual_verdict":"pass","visual":"The status row wraps cleanly above the conversation with readable, reachable actions."},"phone/offline":{"capture":"/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/phone-offline.png","simplicity_verdict":"pass","simplicity":"The offline state on phone explains reconnection while keeping the last evidence visible.","visual_verdict":"pass","visual":"The destructive alert is readable beneath the status row without shifting the page."},"phone/checking":{"capture":"/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/phone-checking.png","simplicity_verdict":"pass","simplicity":"Checking state on phone uses one live status label and a safe retry path.","visual_verdict":"pass","visual":"The compact checking row shows expected and observed evidence without overflow."},"phone/recovered":{"capture":"/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/phone-recovered.png","simplicity_verdict":"pass","simplicity":"Recovered state on phone confirms checks passed after a fresh read.","visual_verdict":"pass","visual":"The success label and evidence remain aligned with no stale warning."},"desktop/agent":{"capture":"/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/desktop-agent.png","simplicity_verdict":"pass","simplicity":"The agent phrase on desktop opens one picker with the default agent and session target choices.","visual_verdict":"pass","visual":"The picker stays inside the viewport with grouped choices and a clear selected state."},"desktop/session":{"capture":"/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/desktop-session.png","simplicity_verdict":"pass","simplicity":"Agent & conversation on desktop groups entry and exit lifecycle controls without leaving the selected step.","visual_verdict":"pass","visual":"Labels, selectors and help captions stack cleanly and remain reachable."},"desktop/exit":{"capture":"/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/desktop-exit.png","simplicity_verdict":"pass","simplicity":"Completion & cancellation on desktop keeps signal timing and cancel behavior in one group.","visual_verdict":"pass","visual":"Rows remain aligned and helper text does not overlap controls."},"desktop/advanced":{"capture":"/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/desktop-advanced.png","simplicity_verdict":"pass","simplicity":"Capacity & queue on desktop presents WIP and feeder controls with clear summaries.","visual_verdict":"pass","visual":"Numeric and select inputs fit the panel with no horizontal scrolling."},"desktop/board":{"capture":"/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/desktop-board.png","simplicity_verdict":"pass","simplicity":"Board & access on desktop places manual-move, command-panel and start-step controls together.","visual_verdict":"pass","visual":"Checkboxes and labels keep consistent spacing and target size."},"desktop/archive":{"capture":"/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/desktop-archive.png","simplicity_verdict":"pass","simplicity":"Hold & archive on desktop keeps hold state and archive duration controls together.","visual_verdict":"pass","visual":"Rows wrap cleanly with the helper affordance visible."},"phone/agent":{"capture":"/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/phone-agent.png","simplicity_verdict":"pass","simplicity":"The agent phrase on phone opens one picker with the default agent and session target choices.","visual_verdict":"pass","visual":"The picker stays inside the viewport with grouped choices and a clear selected state."},"phone/session":{"capture":"/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/phone-session.png","simplicity_verdict":"pass","simplicity":"Agent & conversation on phone groups entry and exit lifecycle controls without leaving the selected step.","visual_verdict":"pass","visual":"Labels, selectors and help captions stack cleanly and remain reachable."},"phone/exit":{"capture":"/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/phone-exit.png","simplicity_verdict":"pass","simplicity":"Completion & cancellation on phone keeps signal timing and cancel behavior in one group.","visual_verdict":"pass","visual":"Rows remain aligned and helper text does not overlap controls."},"phone/advanced":{"capture":"/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/phone-advanced.png","simplicity_verdict":"pass","simplicity":"Capacity & queue on phone presents WIP and feeder controls with clear summaries.","visual_verdict":"pass","visual":"Numeric and select inputs fit the panel with no horizontal scrolling."},"phone/board":{"capture":"/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/phone-board.png","simplicity_verdict":"pass","simplicity":"Board & access on phone places manual-move, command-panel and start-step controls together.","visual_verdict":"pass","visual":"Checkboxes and labels keep consistent spacing and target size."},"phone/archive":{"capture":"/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/phone-archive.png","simplicity_verdict":"pass","simplicity":"Hold & archive on phone keeps hold state and archive duration controls together.","visual_verdict":"pass","visual":"Rows wrap cleanly with the helper affordance visible."},"desktop/rules":{"capture":"/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/desktop-rules.png","simplicity_verdict":"pass","simplicity":"Add rule on desktop stays adjacent to the configured moves and opens a compact event picker.","visual_verdict":"pass","visual":"The three existing rules and the open event list are readable without overlap."},"desktop/conflict":{"capture":"/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/desktop-conflict.png","simplicity_verdict":"pass","simplicity":"The closed-PR move on desktop remains visible beside the PR policy and explains the incompatibility.","visual_verdict":"pass","visual":"The amber conflict banner and unsaved label fit the panel on this width."},"phone/rules":{"capture":"/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/phone-rules.png","simplicity_verdict":"pass","simplicity":"Add rule on phone stays adjacent to the configured moves and opens a compact event picker.","visual_verdict":"pass","visual":"The three existing rules and the open event list are readable without overlap."},"phone/conflict":{"capture":"/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/phone-conflict.png","simplicity_verdict":"pass","simplicity":"The closed-PR move on phone remains visible beside the PR policy and explains the incompatibility.","visual_verdict":"pass","visual":"The amber conflict banner and unsaved label fit the panel on this width."},"desktop/localized":{"capture":"/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/desktop-localized.png","simplicity_verdict":"pass","simplicity":"Long pseudo-localized labels on desktop reflow within the same sentence controls.","visual_verdict":"pass","visual":"Translated copy wraps inside the panel without clipping or horizontal overflow."},"desktop/zoom":{"capture":"/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/desktop-zoom.png","simplicity_verdict":"pass","simplicity":"The completion picker on desktop remains usable at the zoom equivalent and reports the same choices.","visual_verdict":"pass","visual":"The menu or drawer stays inside the viewport and the focused option remains readable."},"desktop/short-viewport":{"capture":"/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/desktop-short-viewport.png","simplicity_verdict":"pass","simplicity":"The completion picker on desktop remains reachable in the short viewport with its actions scrollable.","visual_verdict":"pass","visual":"The surface stays within the viewport and the final choice is reachable without clipping."},"phone/localized":{"capture":"/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/phone-localized.png","simplicity_verdict":"pass","simplicity":"Long pseudo-localized labels on phone reflow within the same sentence controls.","visual_verdict":"pass","visual":"Translated copy wraps inside the panel without clipping or horizontal overflow."},"phone/zoom":{"capture":"/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/phone-zoom.png","simplicity_verdict":"pass","simplicity":"The completion picker on phone remains usable at the zoom equivalent and reports the same choices.","visual_verdict":"pass","visual":"The menu or drawer stays inside the viewport and the focused option remains readable."},"phone/short-viewport":{"capture":"/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/captures/phone-short-viewport.png","simplicity_verdict":"pass","simplicity":"The completion picker on phone remains reachable in the short viewport with its actions scrollable.","visual_verdict":"pass","visual":"The surface stays within the viewport and the final choice is reachable without clipping."}}}]
```
