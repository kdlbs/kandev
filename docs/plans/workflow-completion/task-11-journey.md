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
    ".changelog/pr-6088.json",
    ".github/workflows/backend-tests.yml",
    ".github/workflows/e2e-tests.yml",
    "apps/backend/config/prompts/kandev-context.md",
    "apps/backend/config/workflows/loader.go",
    "apps/backend/internal/agent/agents/agent.go",
    "apps/backend/internal/agent/agents/codex_acp.go",
    "apps/backend/internal/agent/agents/codex_app_server.go",
    "apps/backend/internal/agent/agents/opencode_acp.go",
    "apps/backend/internal/agent/runtime/agentctl/agent.go",
    "apps/backend/internal/agent/runtime/agentctl/agent_session_test.go",
    "apps/backend/internal/agent/runtime/agentctl/client.go",
    "apps/backend/internal/agent/runtime/agentctl/client_process.go",
    "apps/backend/internal/agent/runtime/lifecycle/event_types.go",
    "apps/backend/internal/agent/runtime/lifecycle/events.go",
    "apps/backend/internal/agent/runtime/lifecycle/lock_observer.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_interaction_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_launch.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_mcp_reconfiguration.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_mcp_reconfiguration_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/process_runner.go",
    "apps/backend/internal/agent/runtime/lifecycle/session.go",
    "apps/backend/internal/agent/runtime/lifecycle/types.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt_cancel.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_session.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_session_resume.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_session_transition.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/builtin_mcp.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/workflow_owner_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/mcp.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/prompt.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/session.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/workflow_owner_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/codexappserver/adapter.go",
    "apps/backend/internal/agentctl/server/adapter/transport/codexappserver/workflow_owner_test.go",
    "apps/backend/internal/agentctl/server/api/agent.go",
    "apps/backend/internal/agentctl/server/api/agent_mcp_host_test.go",
    "apps/backend/internal/agentctl/server/api/agent_test.go",
    "apps/backend/internal/agentctl/server/api/builtin_mcp.go",
    "apps/backend/internal/agentctl/server/api/builtin_mcp_session_test.go",
    "apps/backend/internal/agentctl/server/api/identity.go",
    "apps/backend/internal/agentctl/server/api/instance_guard.go",
    "apps/backend/internal/agentctl/server/api/processes.go",
    "apps/backend/internal/agentctl/server/api/processes_test.go",
    "apps/backend/internal/agentctl/server/api/workflow_process_test.go",
    "apps/backend/internal/agentctl/server/config/builtin_mcp.go",
    "apps/backend/internal/agentctl/server/process/manager.go",
    "apps/backend/internal/agentctl/server/process/runner.go",
    "apps/backend/internal/agentctl/server/process/runner_observation.go",
    "apps/backend/internal/agentctl/types/process_observation.go",
    "apps/backend/internal/agentctl/types/streams/workflow_invocation.go",
    "apps/backend/internal/backendapp/adapters.go",
    "apps/backend/internal/backendapp/boot_state_routes.go",
    "apps/backend/internal/backendapp/gateway.go",
    "apps/backend/internal/backendapp/helpers.go",
    "apps/backend/internal/backendapp/orchestrator.go",
    "apps/backend/internal/backendapp/task_change_link_coordinator.go",
    "apps/backend/internal/backendapp/task_change_request_read.go",
    "apps/backend/internal/backendapp/workflow_completion_provider.go",
    "apps/backend/internal/backendapp/workflow_completion_public_surface_test.go",
    "apps/backend/internal/backendapp/workflow_conditions_test.go",
    "apps/backend/internal/backendapp/workflow_provider_test.go",
    "apps/backend/internal/events/types.go",
    "apps/backend/internal/github/app_client.go",
    "apps/backend/internal/github/branch_protection.go",
    "apps/backend/internal/github/check_selection.go",
    "apps/backend/internal/github/check_selection_test.go",
    "apps/backend/internal/github/client_helpers.go",
    "apps/backend/internal/github/client_helpers_test.go",
    "apps/backend/internal/github/completion_budget.go",
    "apps/backend/internal/github/completion_budget_test.go",
    "apps/backend/internal/github/completion_ci.go",
    "apps/backend/internal/github/completion_ci_regression_test.go",
    "apps/backend/internal/github/completion_evidence.go",
    "apps/backend/internal/github/completion_provider.go",
    "apps/backend/internal/github/completion_rules.go",
    "apps/backend/internal/github/completion_rules_test.go",
    "apps/backend/internal/github/constants.go",
    "apps/backend/internal/github/gh_client.go",
    "apps/backend/internal/github/gh_client_commands_test.go",
    "apps/backend/internal/github/gh_client_completion_budget_test.go",
    "apps/backend/internal/github/gh_client_reads_test.go",
    "apps/backend/internal/github/gh_client_runtime_test.go",
    "apps/backend/internal/github/gh_client_test.go",
    "apps/backend/internal/github/graphql.go",
    "apps/backend/internal/github/models.go",
    "apps/backend/internal/github/pat_client.go",
    "apps/backend/internal/github/pat_client_test.go",
    "apps/backend/internal/github/pat_client_writes_test.go",
    "apps/backend/internal/github/poller.go",
    "apps/backend/internal/github/rate_coordinator.go",
    "apps/backend/internal/github/service_fork_ci_approval_review_event_test.go",
    "apps/backend/internal/github/service_pr_workflow_phase.go",
    "apps/backend/internal/github/token_client.go",
    "apps/backend/internal/github/workflow_attention.go",
    "apps/backend/internal/github/workflow_provider_test.go",
    "apps/backend/internal/github/workflow_trigger_evidence.go",
    "apps/backend/internal/github/workflow_trigger_evidence_test.go",
    "apps/backend/internal/github/workflow_wait.go",
    "apps/backend/internal/github/workflow_wait_test.go",
    "apps/backend/internal/gitlab/client.go",
    "apps/backend/internal/gitlab/service.go",
    "apps/backend/internal/mcp/handlers/config_workflow_handlers.go",
    "apps/backend/internal/mcp/handlers/handlers.go",
    "apps/backend/internal/mcp/handlers/message_task_operation.go",
    "apps/backend/internal/mcp/handlers/step_complete_outcomes.go",
    "apps/backend/internal/mcp/handlers/step_complete_outcomes_test.go",
    "apps/backend/internal/mcp/handlers/step_complete_test.go",
    "apps/backend/internal/mcp/handlers/step_completion_entry.go",
    "apps/backend/internal/mcp/handlers/task_change_request.go",
    "apps/backend/internal/mcp/handlers/task_pr_enrich.go",
    "apps/backend/internal/mcp/handlers/workflow_conditions_test.go",
    "apps/backend/internal/mcp/handlers/workflow_revision_failclosed_test.go",
    "apps/backend/internal/mcp/handlers/workflow_revision_handler_test.go",
    "apps/backend/internal/mcp/handlers/workflow_revision_handlers.go",
    "apps/backend/internal/mcp/handlers/workflow_revision_test.go",
    "apps/backend/internal/mcp/handlers/workflow_wait.go",
    "apps/backend/internal/mcp/handlers/workflow_wait_sources.go",
    "apps/backend/internal/mcp/handlers/workflow_wait_test.go",
    "apps/backend/internal/mcp/handlers/workflow_wait_verification.go",
    "apps/backend/internal/mcp/handlers/workflow_wait_verification_test.go",
    "apps/backend/internal/mcp/server/builtin_package_transport_test.go",
    "apps/backend/internal/mcp/server/builtin_packages.go",
    "apps/backend/internal/mcp/server/config_handlers.go",
    "apps/backend/internal/mcp/server/core_registration.go",
    "apps/backend/internal/mcp/server/handlers.go",
    "apps/backend/internal/mcp/server/message_operation.go",
    "apps/backend/internal/mcp/server/server.go",
    "apps/backend/internal/mcp/server/server_test.go",
    "apps/backend/internal/mcp/server/step_complete_outcomes_test.go",
    "apps/backend/internal/mcp/server/tool_argument_validation.go",
    "apps/backend/internal/mcp/server/workflow_invocation.go",
    "apps/backend/internal/mcp/server/workflow_invocation_test.go",
    "apps/backend/internal/mcp/server/workflow_owner_test.go",
    "apps/backend/internal/mcp/server/workflow_revision_test.go",
    "apps/backend/internal/mcp/server/workflow_wait.go",
    "apps/backend/internal/mcp/server/workflow_wait_test.go",
    "apps/backend/internal/orchestrator/completion_verification.go",
    "apps/backend/internal/orchestrator/event_handlers_agent.go",
    "apps/backend/internal/orchestrator/event_handlers_clarification.go",
    "apps/backend/internal/orchestrator/event_handlers_clarification_pause.go",
    "apps/backend/internal/orchestrator/event_handlers_github.go",
    "apps/backend/internal/orchestrator/event_handlers_github_pr_workflow.go",
    "apps/backend/internal/orchestrator/event_handlers_step_completion.go",
    "apps/backend/internal/orchestrator/event_handlers_step_completion_test.go",
    "apps/backend/internal/orchestrator/event_handlers_workflow.go",
    "apps/backend/internal/orchestrator/event_handlers_workflow_completion.go",
    "apps/backend/internal/orchestrator/event_handlers_workflow_queue.go",
    "apps/backend/internal/orchestrator/executor/executor.go",
    "apps/backend/internal/orchestrator/executor/executor_execute.go",
    "apps/backend/internal/orchestrator/messagequeue/admission.go",
    "apps/backend/internal/orchestrator/messagequeue/external_queue_receipt_test.go",
    "apps/backend/internal/orchestrator/messagequeue/repository_sqlite.go",
    "apps/backend/internal/orchestrator/messagequeue/service.go",
    "apps/backend/internal/orchestrator/native_async_step_completion.go",
    "apps/backend/internal/orchestrator/native_async_step_completion_test.go",
    "apps/backend/internal/orchestrator/peer_message_clarification_delivery_test.go",
    "apps/backend/internal/orchestrator/peer_message_initial_launch.go",
    "apps/backend/internal/orchestrator/queue_idle_drain.go",
    "apps/backend/internal/orchestrator/queue_send_now.go",
    "apps/backend/internal/orchestrator/queued_dispatch.go",
    "apps/backend/internal/orchestrator/restart_restore_queue.go",
    "apps/backend/internal/orchestrator/service.go",
    "apps/backend/internal/orchestrator/step_completion_entry.go",
    "apps/backend/internal/orchestrator/step_completion_handoff_entry_test.go",
    "apps/backend/internal/orchestrator/step_completion_outcomes_acceptance_test.go",
    "apps/backend/internal/orchestrator/step_completion_outcomes_test.go",
    "apps/backend/internal/orchestrator/step_completion_receipt.go",
    "apps/backend/internal/orchestrator/step_handoff_carry.go",
    "apps/backend/internal/orchestrator/stuck_signal_watchdog.go",
    "apps/backend/internal/orchestrator/task_operations.go",
    "apps/backend/internal/orchestrator/workflow_commit_test.go",
    "apps/backend/internal/orchestrator/workflow_completion_recovery_test.go",
    "apps/backend/internal/orchestrator/workflow_dedup_test.go",
    "apps/backend/internal/orchestrator/workflow_e2e_test.go",
    "apps/backend/internal/orchestrator/workflow_entry_before_advance_test.go",
    "apps/backend/internal/orchestrator/workflow_interrupt.go",
    "apps/backend/internal/orchestrator/workflow_interrupt_test.go",
    "apps/backend/internal/orchestrator/workflow_journey_postgres_test.go",
    "apps/backend/internal/orchestrator/workflow_journey_test.go",
    "apps/backend/internal/orchestrator/workflow_owner_clients_model_test.go",
    "apps/backend/internal/orchestrator/workflow_owner_clients_test.go",
    "apps/backend/internal/orchestrator/workflow_owner_test.go",
    "apps/backend/internal/orchestrator/workflow_process.go",
    "apps/backend/internal/orchestrator/workflow_process_test.go",
    "apps/backend/internal/orchestrator/workflow_profile_session_lifecycle.go",
    "apps/backend/internal/orchestrator/workflow_public_journey_test.go",
    "apps/backend/internal/orchestrator/workflow_review_guard_test.go",
    "apps/backend/internal/orchestrator/workflow_review_notice.go",
    "apps/backend/internal/orchestrator/workflow_revision.go",
    "apps/backend/internal/orchestrator/workflow_revision_test.go",
    "apps/backend/internal/orchestrator/workflow_session_target.go",
    "apps/backend/internal/orchestrator/workflow_session_target_test.go",
    "apps/backend/internal/orchestrator/workflow_store.go",
    "apps/backend/internal/orchestrator/workflow_verification.go",
    "apps/backend/internal/orchestrator/workflow_verification_test.go",
    "apps/backend/internal/orchestrator/workflow_wait.go",
    "apps/backend/internal/orchestrator/workflow_wait_budget_test.go",
    "apps/backend/internal/orchestrator/workflow_wait_review_test.go",
    "apps/backend/internal/orchestrator/workflow_wait_test.go",
    "apps/backend/internal/persistence/requiredstores/catalog.go",
    "apps/backend/internal/persistence/storeconformance/adapters.go",
    "apps/backend/internal/persistence/storeconformance/suite_test.go",
    "apps/backend/internal/persistence/storeconformance/testdata/upgrades/v0.93.0/manifest.json",
    "apps/backend/internal/persistence/storeconformance/upgrade_test.go",
    "apps/backend/internal/settingscatalog/defaults.go",
    "apps/backend/internal/settingscatalog/defaults_test.go",
    "apps/backend/internal/steptelemetry/metrics.go",
    "apps/backend/internal/steptelemetry/metrics_vars.go",
    "apps/backend/internal/steptelemetry/workflow_dedup_test.go",
    "apps/backend/internal/steptelemetry/workflow_metrics.go",
    "apps/backend/internal/sysprompt/mcp_discovery_test.go",
    "apps/backend/internal/sysprompt/sysprompt.go",
    "apps/backend/internal/task/dto/converters.go",
    "apps/backend/internal/task/dto/dto.go",
    "apps/backend/internal/task/dto/workflow_conditions_test.go",
    "apps/backend/internal/task/handlers/external_management_http.go",
    "apps/backend/internal/task/handlers/process_handlers.go",
    "apps/backend/internal/task/handlers/task_handlers.go",
    "apps/backend/internal/task/handlers/workflow_commit_test.go",
    "apps/backend/internal/task/handlers/workflow_completion.go",
    "apps/backend/internal/task/handlers/workflow_conditions_test.go",
    "apps/backend/internal/task/handlers/workflow_process_test.go",
    "apps/backend/internal/task/models/message_send_operation.go",
    "apps/backend/internal/task/models/models.go",
    "apps/backend/internal/task/models/step_completion_entry.go",
    "apps/backend/internal/task/models/step_completion_outcomes.go",
    "apps/backend/internal/task/models/step_completion_outcomes_test.go",
    "apps/backend/internal/task/models/workflow_completion.go",
    "apps/backend/internal/task/models/workflow_process.go",
    "apps/backend/internal/task/models/workflow_review.go",
    "apps/backend/internal/task/models/workflow_step_transition_guard.go",
    "apps/backend/internal/task/models/workflow_verification.go",
    "apps/backend/internal/task/models/workflow_wait.go",
    "apps/backend/internal/task/repository/interface.go",
    "apps/backend/internal/task/repository/repoerrors/errors.go",
    "apps/backend/internal/task/repository/sqlite/base.go",
    "apps/backend/internal/task/repository/sqlite/base_migrations.go",
    "apps/backend/internal/task/repository/sqlite/base_schema.go",
    "apps/backend/internal/task/repository/sqlite/completion_admission.go",
    "apps/backend/internal/task/repository/sqlite/completion_gates.go",
    "apps/backend/internal/task/repository/sqlite/completion_step_entry_test.go",
    "apps/backend/internal/task/repository/sqlite/defaults.go",
    "apps/backend/internal/task/repository/sqlite/git_snapshots.go",
    "apps/backend/internal/task/repository/sqlite/message.go",
    "apps/backend/internal/task/repository/sqlite/review_candidate.go",
    "apps/backend/internal/task/repository/sqlite/review_candidate_postgres_test.go",
    "apps/backend/internal/task/repository/sqlite/review_candidate_test.go",
    "apps/backend/internal/task/repository/sqlite/review_input_digest.go",
    "apps/backend/internal/task/repository/sqlite/session.go",
    "apps/backend/internal/task/repository/sqlite/session_primary.go",
    "apps/backend/internal/task/repository/sqlite/step_completion_entry.go",
    "apps/backend/internal/task/repository/sqlite/step_completion_entry_postgres_test.go",
    "apps/backend/internal/task/repository/sqlite/step_completion_entry_test.go",
    "apps/backend/internal/task/repository/sqlite/step_transitions.go",
    "apps/backend/internal/task/repository/sqlite/task.go",
    "apps/backend/internal/task/repository/sqlite/task_message_send_operation.go",
    "apps/backend/internal/task/repository/sqlite/task_queue_promotion_claim.go",
    "apps/backend/internal/task/repository/sqlite/task_transfer.go",
    "apps/backend/internal/task/repository/sqlite/task_transfer_step_semantics.go",
    "apps/backend/internal/task/repository/sqlite/turn_step_entry_stamp_test.go",
    "apps/backend/internal/task/repository/sqlite/turn_step_stamp_test.go",
    "apps/backend/internal/task/repository/sqlite/workflow_allocation_test.go",
    "apps/backend/internal/task/repository/sqlite/workflow_completion.go",
    "apps/backend/internal/task/repository/sqlite/workflow_completion_admission_test.go",
    "apps/backend/internal/task/repository/sqlite/workflow_completion_postgres_test.go",
    "apps/backend/internal/task/repository/sqlite/workflow_completion_recovery.go",
    "apps/backend/internal/task/repository/sqlite/workflow_completion_recovery_test.go",
    "apps/backend/internal/task/repository/sqlite/workflow_completion_test.go",
    "apps/backend/internal/task/repository/sqlite/workflow_conditions.go",
    "apps/backend/internal/task/repository/sqlite/workflow_conditions_test.go",
    "apps/backend/internal/task/repository/sqlite/workflow_owner_test.go",
    "apps/backend/internal/task/repository/sqlite/workflow_review_generation.go",
    "apps/backend/internal/task/repository/sqlite/workflow_review_generation_test.go",
    "apps/backend/internal/task/repository/sqlite/workflow_wait.go",
    "apps/backend/internal/task/repository/sqlite/workflow_wait_dispatch.go",
    "apps/backend/internal/task/repository/sqlite/workflow_wait_evaluation.go",
    "apps/backend/internal/task/repository/sqlite/workflow_wait_postgres_test.go",
    "apps/backend/internal/task/repository/sqlite/workflow_wait_projection_test.go",
    "apps/backend/internal/task/repository/sqlite/workflow_wait_sources.go",
    "apps/backend/internal/task/repository/sqlite/workflow_wait_test.go",
    "apps/backend/internal/task/repository/sqlite/workspace_bootstrap.go",
    "apps/backend/internal/task/service/completion_gates.go",
    "apps/backend/internal/task/service/workflow_completion.go",
    "apps/backend/internal/task/statussummary/model.go",
    "apps/backend/internal/task/statussummary/projector.go",
    "apps/backend/internal/task/statussummary/projector_derive.go",
    "apps/backend/internal/task/statussummary/projector_events.go",
    "apps/backend/internal/task/statussummary/rebuild.go",
    "apps/backend/internal/task/statussummary/workflow_commit_test.go",
    "apps/backend/internal/task/statussummary/workflow_completion.go",
    "apps/backend/internal/task/statussummary/workflow_completion_test.go",
    "apps/backend/internal/task/statussummary/workflow_completion_wait_test.go",
    "apps/backend/internal/workflow/controller/controller.go",
    "apps/backend/internal/workflow/controller/workflow_conditions_test.go",
    "apps/backend/internal/workflow/engine/engine.go",
    "apps/backend/internal/workflow/models/completion_conditions.go",
    "apps/backend/internal/workflow/models/export.go",
    "apps/backend/internal/workflow/models/export_test.go",
    "apps/backend/internal/workflow/models/models.go",
    "apps/backend/internal/workflow/models/session_config.go",
    "apps/backend/internal/workflow/models/workflow_conditions_test.go",
    "apps/backend/internal/workflow/repository/sqlite.go",
    "apps/backend/internal/workflow/repository/workflow_conditions_test.go",
    "apps/backend/internal/workflow/repository/workspace_clone.go",
    "apps/backend/internal/workflow/service/service.go",
    "apps/backend/internal/workflow/service/sync_apply.go",
    "apps/backend/internal/workflow/service/workflow_conditions_test.go",
    "apps/backend/internal/workflow/stepevents/stepevents.go",
    "apps/backend/internal/workflow/stepevents/stepevents_test.go",
    "apps/backend/pkg/websocket/actions.go",
    "apps/web/app/actions/workspaces.test.ts",
    "apps/web/app/actions/workspaces.ts",
    "apps/web/app/settings/workspace/use-workflow-creation.test.ts",
    "apps/web/app/settings/workspace/use-workflow-creation.ts",
    "apps/web/app/settings/workspace/workflow-duplication.test.ts",
    "apps/web/app/settings/workspace/workflow-duplication.ts",
    "apps/web/app/settings/workspace/workspace-workflows-client.tsx",
    "apps/web/app/settings/workspace/workspace-workflows-list.tsx",
    "apps/web/components/settings/settings-prompt-editor.tsx",
    "apps/web/components/settings/settings-save-provider.tsx",
    "apps/web/components/settings/use-workflow-draft-contributor-reconciliation.test.ts",
    "apps/web/components/settings/use-workflow-draft-contributor.test.ts",
    "apps/web/components/settings/use-workflow-draft-contributor.ts",
    "apps/web/components/settings/workflow-card-actions.test.ts",
    "apps/web/components/settings/workflow-card-actions.ts",
    "apps/web/components/settings/workflow-card.tsx",
    "apps/web/components/settings/workflow-completion-condition-control.tsx",
    "apps/web/components/settings/workflow-dirty-state.test.ts",
    "apps/web/components/settings/workflow-dirty-state.ts",
    "apps/web/components/settings/workflow-pipeline-editor-event-transitions.test.tsx",
    "apps/web/components/settings/workflow-pipeline-editor-helpers.test.tsx",
    "apps/web/components/settings/workflow-pipeline-editor-helpers.tsx",
    "apps/web/components/settings/workflow-pipeline-editor-panels.tsx",
    "apps/web/components/settings/workflow-pipeline-editor-step-actions.test.tsx",
    "apps/web/components/settings/workflow-pipeline-editor-step-actions.tsx",
    "apps/web/components/settings/workflow-pipeline-editor-wip-controls.tsx",
    "apps/web/components/settings/workflow-pipeline-editor.tsx",
    "apps/web/components/settings/workflow-session-config-editor.test.tsx",
    "apps/web/components/settings/workflow-session-config-editor.tsx",
    "apps/web/components/settings/workflow-session-config-rule-card.tsx",
    "apps/web/components/settings/workflow-session-config-shared.ts",
    "apps/web/components/settings/workflow-session-target-surfaces.tsx",
    "apps/web/components/settings/workflow-session-target-validation.test.ts",
    "apps/web/components/settings/workflow-session-target-validation.ts",
    "apps/web/components/settings/workflow-step-agent-profile-selector.test.tsx",
    "apps/web/components/settings/workflow-step-agent-profile-selector.tsx",
    "apps/web/components/settings/workflow-step-draft-equality.ts",
    "apps/web/components/settings/workflow-step-editor.test.tsx",
    "apps/web/components/settings/workflow-step-equality.test.ts",
    "apps/web/components/settings/workflow-step-equality.ts",
    "apps/web/components/settings/workflow-step-panel-header.tsx",
    "apps/web/components/settings/workflow-step-prompt-section.test.tsx",
    "apps/web/components/settings/workflow-step-prompt-section.tsx",
    "apps/web/components/settings/workflow-step-rules-editor.tsx",
    "apps/web/components/settings/workflow-step-rules.test.ts",
    "apps/web/components/settings/workflow-step-rules.ts",
    "apps/web/components/settings/workflow-step-settings-sections.tsx",
    "apps/web/components/task/mobile/session-mobile-layout.tsx",
    "apps/web/components/task/task-chat-panel.tsx",
    "apps/web/components/task/task-state-icon.tsx",
    "apps/web/components/task/workflow-completion-status.test.tsx",
    "apps/web/components/task/workflow-completion-status.tsx",
    "apps/web/components/task/workflow-step-disclosure.tsx",
    "apps/web/e2e/fixtures/test-base.ts",
    "apps/web/e2e/helpers/api-client.ts",
    "apps/web/e2e/helpers/workflow-completion-capture.ts",
    "apps/web/e2e/helpers/workflow-completion-fixture.ts",
    "apps/web/e2e/helpers/workflow-step-layout.ts",
    "apps/web/e2e/pages/workflow-settings-page.ts",
    "apps/web/e2e/tests/workflow/mobile-start-step-vs-auto-start-step.spec.ts",
    "apps/web/e2e/tests/workflow/mobile-workflow-cancel-completion.spec.ts",
    "apps/web/e2e/tests/workflow/mobile-workflow-completion.spec.ts",
    "apps/web/e2e/tests/workflow/mobile-workflow-pr-events.spec.ts",
    "apps/web/e2e/tests/workflow/mobile-workflow-session-targeting.spec.ts",
    "apps/web/e2e/tests/workflow/mobile-workflow-settings.spec.ts",
    "apps/web/e2e/tests/workflow/mobile-workflow-task-completion.spec.ts",
    "apps/web/e2e/tests/workflow/start-step-vs-auto-start-step.spec.ts",
    "apps/web/e2e/tests/workflow/workflow-agent-switch-helpers.ts",
    "apps/web/e2e/tests/workflow/workflow-cancel-completion.spec.ts",
    "apps/web/e2e/tests/workflow/workflow-children-completed.spec.ts",
    "apps/web/e2e/tests/workflow/workflow-completion.spec.ts",
    "apps/web/e2e/tests/workflow/workflow-pr-merged.spec.ts",
    "apps/web/e2e/tests/workflow/workflow-restore-editor-helpers.ts",
    "apps/web/e2e/tests/workflow/workflow-session-targeting.spec.ts",
    "apps/web/e2e/tests/workflow/workflow-settings.spec.ts",
    "apps/web/e2e/tests/workflow/workflow-step-autocomplete.spec.ts",
    "apps/web/e2e/tests/workflow/workflow-task-completion.spec.ts",
    "apps/web/hooks/domains/kanban/use-all-workflow-snapshots.signal-gated.test.ts",
    "apps/web/hooks/domains/kanban/use-all-workflow-snapshots.test.ts",
    "apps/web/hooks/domains/kanban/use-all-workflow-snapshots.ts",
    "apps/web/hooks/domains/kanban/use-workflow-steps-by-id.ts",
    "apps/web/hooks/domains/settings/use-workflow-settings.test.ts",
    "apps/web/hooks/domains/settings/use-workflow-settings.ts",
    "apps/web/hooks/use-responsive-breakpoint.ts",
    "apps/web/lib/api/domains/workflow-api.test.ts",
    "apps/web/lib/api/domains/workflow-api.ts",
    "apps/web/lib/api/domains/workflow-completion-api.test.ts",
    "apps/web/lib/api/domains/workflow-completion-api.ts",
    "apps/web/lib/ssr/mapper.test.ts",
    "apps/web/lib/ssr/mapper.ts",
    "apps/web/lib/state/slices/kanban/types.ts",
    "apps/web/lib/types/backend.ts",
    "apps/web/lib/types/http.ts",
    "apps/web/lib/types/task-status-summary.ts",
    "apps/web/lib/ui/waiting-reason.test.ts",
    "apps/web/lib/ui/waiting-reason.tsx",
    "apps/web/lib/ws/handlers/kanban.ts",
    "apps/web/lib/ws/handlers/task-status-summary.ts",
    "apps/web/lib/ws/handlers/tasks-status-summary.test.ts",
    "apps/web/lib/ws/handlers/tasks.ts",
    "apps/web/lib/ws/handlers/workflows.ts",
    "apps/web/src/locales/en/workflows.json",
    "apps/web/src/locales/fr/workflows.json",
    "apps/web/src/locales/ja/workflows.json",
    "apps/web/src/locales/ko/workflows.json",
    "apps/web/src/locales/pseudo/workflows.json",
    "apps/web/src/locales/pt-pt/workflows.json",
    "apps/web/src/locales/zh-cn/workflows.json",
    "apps/web/src/locales/zh-hk/workflows.json",
    "apps/web/src/locales/zh-tw/workflows.json",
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
    "docs/public/automation-and-mcp.md",
    "docs/public/tasks-and-workflows.md",
    "docs/public/workflow-import-export.md",
    "docs/public/workflow-tips.md"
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
(cd apps/backend && go test -trimpath -tags fts5 -p 1 -race -count=1 -v ./internal/orchestrator ./internal/mcp/handlers ./internal/task/repository/sqlite ./internal/task/statussummary ./internal/github ./internal/backendapp -run '^(TestWorkflow(Public)?Journey|TestWorkflowReviewInputGenerationABASQLite|TestPostgresWorkflowReviewInputGenerationABA|TestWorkflowReviewMoveGuard|TestWorkflowVerificationWait|TestWorkflowWaitTrustedVerification(Source|RegistrationAfterVerificationSettles)|TestWorkflowCompletionPublicTools|TestWorkflowReviewerReplyWait|TestWorkflowCompletionCIRequiresStableBaseAndPromotionEvidence|TestWorkflowCompletionRecovery.*|TestWorkflowCompletionReviewFailsClosedOnReadErrors|TestGetCurrentWorkflowWaitForTaskProjectsOnlyPrimaryRecipient|TestWorkflowCompletionSummaryFromWait)$')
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
    "observed": "TestWorkflowJourney/journey-1 and TestWorkflowPublicJourney/journey-1 passed under race with isolated PostgreSQL coverage for review revision and 75-minute CI/process wait behavior. SQL guard and full race store conformance passed with PostgreSQL enabled. Chromium public-reference and workflow suites passed 45 tests; mobile-chrome suites passed 20 tests. All 72 declared desktop and phone surfaces were captured, inspected and reviewed with persisted readback from the E2E flows.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/order11-journey-backend-final.log",
      "/root/.cache/kdev-control/runs/workflow-completion/order11-sqlguard-final.log"
    ],
    "verdict": "pass"
  },
  {
    "id": "journey-1",
    "attempt": 2,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + dirty worktree; lint-only refactor inputs",
    "digest": "2aada1fb339371a0680bfe60d8a6c22656d9d324d9d0d6d293d0ed0b35249718",
    "observed": "After the lint-only refactor of shared workflow code, the PostgreSQL-enabled TestWorkflowJourney/TestWorkflowPublicJourney race selector, sqlguard and full race store conformance passed against the current declared inputs. Frontend code was unchanged, so the recorded Chromium/mobile workflow E2E logs and all 72 surface review captures remain bound to the same UI.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/lintfix-order11-journey-backend.log",
      "/root/.cache/kdev-control/runs/workflow-completion/lintfix-order11-sqlguard.log"
    ],
    "verdict": "pass",
    "resolution": "Refreshed proof after lint-only refactors to shared workflow code and declaration of split source inputs; reran the exact affected selector against the current digest."
  },
  {
    "id": "journey-1",
    "attempt": 3,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + dirty worktree; changelog declaration refresh",
    "digest": "8dc1552d757dd2a050b81454a3fb9a39c51f585bffc4027dfe90474c03317723",
    "observed": "Only the release highlight input was added; code and frontend were unchanged. The current backend, persistence, E2E logs, and all 72 reviewed surface captures remain valid for the updated digest.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/lintfix-order11-journey-backend.log",
      "/root/.cache/kdev-control/runs/workflow-completion/lintfix-order11-sqlguard.log"
    ],
    "verdict": "pass",
    "resolution": "Added the release highlight path to the declared inputs after PR publication; no behavior or UI changed, so current verification and surface captures were retained."
  },
  {
    "id": "journey-1",
    "attempt": 4,
    "revision": "302488ec8452fd69552f4a8371ce4420ef1eb28e + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "936894ac913e4057e581c5a689cf6ec40045f60833737d57baedb8e7f8fafff5",
    "observed": "TestWorkflowJourney/TestWorkflowPublicJourney and the review regression selectors passed, SQL guard reported no findings, store conformance passed, and the full desktop (41 tests) and mobile-chrome (20 tests) workflow E2E suites passed with fresh captures reviewed for all 72 journey surfaces.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/order11-journey.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/order11-regressions.log"
    ],
    "verdict": "pass",
    "resolution": "Corrected the PR #6088 review findings and refreshed affected proof and declarations against the current digest."
  },
  {
    "id": "journey-1",
    "attempt": 5,
    "revision": "95da7284f085939c0bef952fe1e8cdd8b8ecfe26 + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "64d44b99724508367771a3c941860e466b4ef8a6fa34fa9e5a924954e96fbf85",
    "observed": "PostgreSQL-enabled TestWorkflowJourney/TestWorkflowPublicJourney and regression selectors passed under race, including review input generation ABA on SQLite/PostgreSQL, verification wait updates, public tool discover/register/reply/verdict and managed process lifecycle. SQL guard reported no findings; full race store conformance passed. Final Chromium (42 tests) and mobile-chrome (22 tests) workflow E2E suites passed, focused web checks passed 23 files/180 tests plus i18n/typecheck/lint, and all 72 declared desktop/phone surfaces plus four recovery captures were refreshed and reviewed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order11-journey.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order11-sqlguard.log"
    ],
    "verdict": "pass",
    "resolution": "Corrected the PR #6088 review findings and refreshed the affected selector, captures and declarations against the current digest."
  },
  {
    "id": "journey-1",
    "attempt": 6,
    "revision": "95da7284f085939c0bef952fe1e8cdd8b8ecfe26 + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "c5f3e8f325ebeeba2be63bbc84d822507f6fba5b55465654e00a92f0d02a04ad",
    "command": "PostgreSQL-enabled TestWorkflowJourney/TestWorkflowPublicJourney and regression selectors, SQL guard, full race store conformance, full Chromium/mobile-chrome workflow E2E suites, focused web checks and fresh captures from Verification",
    "observed": "After the lint-feedback helper refactor, PostgreSQL-enabled TestWorkflowJourney/TestWorkflowPublicJourney and regression selectors passed under race including review input generation ABA, verification waits, public tools and managed process lifecycle; SQL guard reported no findings and full race store conformance passed. Final Chromium (42) and mobile-chrome (22) workflow E2E logs and refreshed captures remain valid for the unchanged frontend, with focused web checks passing 23 files/180 tests plus i18n/typecheck/lint and all declared surfaces reviewed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order11-journey.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order11-sqlguard.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order11-storeconformance.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order11-e2e-chromium.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order11-e2e-mobile.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order05-web.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures-desktop.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures-mobile.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Refactored the flagged complex helper functions without behavior changes and reran the affected verification selectors and lint against the current digest.",
    "review": {
      "desktop/review": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-review.png",
        "simplicity_verdict": "pass",
        "simplicity": "The selected review-step conversation on desktop shows the review status row above the focused session.",
        "visual_verdict": "pass",
        "visual": "The status evidence and conversation surfaces remain separated and readable."
      },
      "desktop/wait": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-wait.png",
        "simplicity_verdict": "pass",
        "simplicity": "The selected wait conversation on desktop keeps the waiting reason and recovery actions visible.",
        "visual_verdict": "pass",
        "visual": "The waiting row wraps cleanly above the selected conversation."
      },
      "desktop/done": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-done.png",
        "simplicity_verdict": "pass",
        "simplicity": "The done-step conversation on desktop confirms checks passed while keeping the selected session focused.",
        "visual_verdict": "pass",
        "visual": "The success status, PR link and conversation layout remain aligned."
      },
      "phone/review": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-review.png",
        "simplicity_verdict": "pass",
        "simplicity": "The selected review-step conversation on phone shows the review status row above the focused session.",
        "visual_verdict": "pass",
        "visual": "The status evidence and conversation surfaces remain separated and readable."
      },
      "phone/wait": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-wait.png",
        "simplicity_verdict": "pass",
        "simplicity": "The selected wait conversation on phone keeps the waiting reason and recovery actions visible.",
        "visual_verdict": "pass",
        "visual": "The waiting row wraps cleanly above the selected conversation."
      },
      "phone/done": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-done.png",
        "simplicity_verdict": "pass",
        "simplicity": "The done-step conversation on phone confirms checks passed while keeping the selected session focused.",
        "visual_verdict": "pass",
        "visual": "The success status, PR link and conversation layout remain aligned."
      },
      "desktop/settings-default": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-settings-default.png",
        "simplicity_verdict": "pass",
        "simplicity": "The workflow settings card on desktop shows the untouched default workflow without extra policy controls.",
        "visual_verdict": "pass",
        "visual": "The card header, step strip and details stay aligned within the settings shell."
      },
      "desktop/settings-configured": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-settings-configured.png",
        "simplicity_verdict": "pass",
        "simplicity": "The workflow settings card on desktop shows the configured completion rule and selected step together.",
        "visual_verdict": "pass",
        "visual": "The configured sentence remains readable within the expanded card."
      },
      "desktop/settings-validation": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-settings-validation.png",
        "simplicity_verdict": "pass",
        "simplicity": "The workflow settings card on desktop keeps validation conflict visible and blocks silent saving.",
        "visual_verdict": "pass",
        "visual": "The amber validation message and unsaved marker remain readable in the card."
      },
      "desktop/settings-readonly": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-settings-readonly.png",
        "simplicity_verdict": "pass",
        "simplicity": "The workflow settings card on desktop shows the synced read-only badge with edits disabled.",
        "visual_verdict": "pass",
        "visual": "The card header, details and step strip remain contained without overflow."
      },
      "desktop/settings-reset": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-settings-reset.png",
        "simplicity_verdict": "pass",
        "simplicity": "The workflow settings card on desktop reflects the local reset without losing workflow details.",
        "visual_verdict": "pass",
        "visual": "The restored local sentence is clear and the card layout remains stable."
      },
      "phone/settings-default": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-settings-default.png",
        "simplicity_verdict": "pass",
        "simplicity": "The workflow settings card on phone shows the untouched default workflow without extra policy controls.",
        "visual_verdict": "pass",
        "visual": "The card header, step strip and details stay aligned within the settings shell."
      },
      "phone/settings-configured": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-settings-configured.png",
        "simplicity_verdict": "pass",
        "simplicity": "The workflow settings card on phone shows the configured completion rule and selected step together.",
        "visual_verdict": "pass",
        "visual": "The configured sentence remains readable within the expanded card."
      },
      "phone/settings-validation": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-settings-validation.png",
        "simplicity_verdict": "pass",
        "simplicity": "The workflow settings card on phone keeps validation conflict visible and blocks silent saving.",
        "visual_verdict": "pass",
        "visual": "The amber validation message and unsaved marker remain readable in the card."
      },
      "phone/settings-readonly": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-settings-readonly.png",
        "simplicity_verdict": "pass",
        "simplicity": "The workflow settings card on phone shows the synced read-only badge with edits disabled.",
        "visual_verdict": "pass",
        "visual": "The card header, details and step strip remain contained without overflow."
      },
      "phone/settings-reset": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-settings-reset.png",
        "simplicity_verdict": "pass",
        "simplicity": "The workflow settings card on phone reflects the local reset without losing workflow details.",
        "visual_verdict": "pass",
        "visual": "The restored local sentence is clear and the card layout remains stable."
      },
      "phone/settings-unrelated": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-settings-unrelated.png",
        "simplicity_verdict": "pass",
        "simplicity": "The workflow settings card on phone keeps an unrelated manual step's settings readable.",
        "visual_verdict": "pass",
        "visual": "The expanded access group and card body wrap cleanly on this width."
      },
      "phone/settings-conflicting-trigger": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-settings-conflicting-trigger.png",
        "simplicity_verdict": "pass",
        "simplicity": "The workflow settings card on phone explains the named conflicting trigger before saving.",
        "visual_verdict": "pass",
        "visual": "The conflict notice wraps cleanly inside the card without obscuring controls."
      },
      "desktop/settings-unrelated": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-settings-unrelated.png",
        "simplicity_verdict": "pass",
        "simplicity": "The workflow settings card on desktop keeps an unrelated manual step's settings readable.",
        "visual_verdict": "pass",
        "visual": "The expanded access group and card body wrap cleanly on this width."
      },
      "desktop/settings-conflicting-trigger": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-settings-conflicting-trigger.png",
        "simplicity_verdict": "pass",
        "simplicity": "The workflow settings card on desktop explains the named conflicting trigger before saving.",
        "visual_verdict": "pass",
        "visual": "The conflict notice wraps cleanly inside the card without obscuring controls."
      },
      "desktop/default": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-default.png",
        "simplicity_verdict": "pass",
        "simplicity": "The untouched default workflow opens directly on the selected manual step on desktop without extra setup choices.",
        "visual_verdict": "pass",
        "visual": "The compact header, sentence controls and prompt area stay aligned and fully inside the viewport."
      },
      "desktop/expanded": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-expanded.png",
        "simplicity_verdict": "pass",
        "simplicity": "Step settings reveals all five groups in one accordion on desktop without duplicating controls.",
        "visual_verdict": "pass",
        "visual": "Group headings, separators and summaries fit inside the panel without horizontal overflow."
      },
      "desktop/invalid": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-invalid.png",
        "simplicity_verdict": "pass",
        "simplicity": "An incompatible local draft on desktop becomes visibly unsaved and explains the repair before persistence.",
        "visual_verdict": "pass",
        "visual": "The amber conflict callout is readable above unchanged controls and the unsaved marker stays visible."
      },
      "desktop/saved": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-saved.png",
        "simplicity_verdict": "pass",
        "simplicity": "The saved rule on desktop remains legible after reload and matches the persisted completion policy.",
        "visual_verdict": "pass",
        "visual": "The reloaded editor keeps the same layout and shows the configured rule without shift."
      },
      "desktop/readonly": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-readonly.png",
        "simplicity_verdict": "pass",
        "simplicity": "A synced workflow on desktop keeps the step inspectable while disabling edits and destructive actions.",
        "visual_verdict": "pass",
        "visual": "The read-only badge and disabled controls remain clear and the panel fits without overflow."
      },
      "desktop/reset": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-reset.png",
        "simplicity_verdict": "pass",
        "simplicity": "Reset on desktop removes only the PR policy and immediately restores the local sentence.",
        "visual_verdict": "pass",
        "visual": "The reset sentence is clear and the surrounding editor layout is unchanged."
      },
      "phone/default": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-default.png",
        "simplicity_verdict": "pass",
        "simplicity": "The untouched default workflow opens directly on the selected manual step on phone without extra setup choices.",
        "visual_verdict": "pass",
        "visual": "The compact header, sentence controls and prompt area stay aligned and fully inside the viewport."
      },
      "phone/expanded": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-expanded.png",
        "simplicity_verdict": "pass",
        "simplicity": "Step settings reveals all five groups in one accordion on phone without duplicating controls.",
        "visual_verdict": "pass",
        "visual": "Group headings, separators and summaries fit inside the panel without horizontal overflow."
      },
      "phone/invalid": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-invalid.png",
        "simplicity_verdict": "pass",
        "simplicity": "An incompatible local draft on phone becomes visibly unsaved and explains the repair before persistence.",
        "visual_verdict": "pass",
        "visual": "The amber conflict callout is readable above unchanged controls and the unsaved marker stays visible."
      },
      "phone/saved": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-saved.png",
        "simplicity_verdict": "pass",
        "simplicity": "The saved rule on phone remains legible after reload and matches the persisted completion policy.",
        "visual_verdict": "pass",
        "visual": "The reloaded editor keeps the same layout and shows the configured rule without shift."
      },
      "phone/readonly": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-readonly.png",
        "simplicity_verdict": "pass",
        "simplicity": "A synced workflow on phone keeps the step inspectable while disabling edits and destructive actions.",
        "visual_verdict": "pass",
        "visual": "The read-only badge and disabled controls remain clear and the panel fits without overflow."
      },
      "phone/reset": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-reset.png",
        "simplicity_verdict": "pass",
        "simplicity": "Reset on phone removes only the PR policy and immediately restores the local sentence.",
        "visual_verdict": "pass",
        "visual": "The reset sentence is clear and the surrounding editor layout is unchanged."
      },
      "phone/unrelated": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-unrelated.png",
        "simplicity_verdict": "pass",
        "simplicity": "An unrelated manual step on phone exposes no PR options and stays focused on its local completion state.",
        "visual_verdict": "pass",
        "visual": "The disabled completion control is readable and the empty policy state is obvious."
      },
      "phone/conflicting-trigger": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-conflicting-trigger.png",
        "simplicity_verdict": "pass",
        "simplicity": "The conflict on phone names the turn-start trigger and keeps the PR policy visible until repaired.",
        "visual_verdict": "pass",
        "visual": "The conflict notice wraps cleanly and does not hide the primary rule or save status."
      },
      "desktop/unrelated": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-unrelated.png",
        "simplicity_verdict": "pass",
        "simplicity": "An unrelated manual step on desktop exposes no PR options and stays focused on its local completion state.",
        "visual_verdict": "pass",
        "visual": "The disabled completion control is readable and the empty policy state is obvious."
      },
      "desktop/conflicting-trigger": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-conflicting-trigger.png",
        "simplicity_verdict": "pass",
        "simplicity": "The conflict on desktop names the turn-start trigger and keeps the PR policy visible until repaired.",
        "visual_verdict": "pass",
        "visual": "The conflict notice wraps cleanly and does not hide the primary rule or save status."
      },
      "desktop/overview": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-overview.png",
        "simplicity_verdict": "pass",
        "simplicity": "The workflow strip remains visible above the selected step editor on desktop with one panel and no duplicate controls.",
        "visual_verdict": "pass",
        "visual": "The selected step border, color dot and sentence flow are clear without clipping or overlap."
      },
      "desktop/completion": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-completion.png",
        "simplicity_verdict": "pass",
        "simplicity": "Completion is edited from one phrase on desktop instead of separate form fields.",
        "visual_verdict": "pass",
        "visual": "The option list is readable, contained, and marks the active rule clearly."
      },
      "desktop/custom": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-custom.png",
        "simplicity_verdict": "pass",
        "simplicity": "Custom conditions keep PR state and independent checkboxes together on desktop with local Reset and Done actions.",
        "visual_verdict": "pass",
        "visual": "Fields and checkboxes remain inside the popover or sheet and the draft values are clear."
      },
      "phone/overview": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-overview.png",
        "simplicity_verdict": "pass",
        "simplicity": "The workflow strip remains visible above the selected step editor on phone with one panel and no duplicate controls.",
        "visual_verdict": "pass",
        "visual": "The selected step border, color dot and sentence flow are clear without clipping or overlap."
      },
      "phone/completion": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-completion.png",
        "simplicity_verdict": "pass",
        "simplicity": "Completion is edited from one phrase on phone instead of separate form fields.",
        "visual_verdict": "pass",
        "visual": "The option list is readable, contained, and marks the active rule clearly."
      },
      "phone/custom": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-custom.png",
        "simplicity_verdict": "pass",
        "simplicity": "Custom conditions keep PR state and independent checkboxes together on phone with local Reset and Done actions.",
        "visual_verdict": "pass",
        "visual": "Fields and checkboxes remain inside the popover or sheet and the draft values are clear."
      },
      "desktop/blocked": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-blocked.png",
        "simplicity_verdict": "pass",
        "simplicity": "The blocked state on desktop puts expected and observed evidence, the PR link and recovery actions together.",
        "visual_verdict": "pass",
        "visual": "The status row wraps cleanly above the conversation with readable, reachable actions."
      },
      "desktop/offline": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-offline.png",
        "simplicity_verdict": "pass",
        "simplicity": "The offline state on desktop explains reconnection while keeping the last evidence visible.",
        "visual_verdict": "pass",
        "visual": "The destructive alert is readable beneath the status row without shifting the page."
      },
      "desktop/checking": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-checking.png",
        "simplicity_verdict": "pass",
        "simplicity": "Checking state on desktop uses one live status label and a safe retry path.",
        "visual_verdict": "pass",
        "visual": "The compact checking row shows expected and observed evidence without overflow."
      },
      "desktop/recovered": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-recovered.png",
        "simplicity_verdict": "pass",
        "simplicity": "Recovered state on desktop confirms checks passed after a fresh read.",
        "visual_verdict": "pass",
        "visual": "The success label and evidence remain aligned with no stale warning."
      },
      "phone/blocked": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-blocked.png",
        "simplicity_verdict": "pass",
        "simplicity": "The blocked state on phone puts expected and observed evidence, the PR link and recovery actions together.",
        "visual_verdict": "pass",
        "visual": "The status row wraps cleanly above the conversation with readable, reachable actions."
      },
      "phone/offline": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-offline.png",
        "simplicity_verdict": "pass",
        "simplicity": "The offline state on phone explains reconnection while keeping the last evidence visible.",
        "visual_verdict": "pass",
        "visual": "The destructive alert is readable beneath the status row without shifting the page."
      },
      "phone/checking": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-checking.png",
        "simplicity_verdict": "pass",
        "simplicity": "Checking state on phone uses one live status label and a safe retry path.",
        "visual_verdict": "pass",
        "visual": "The compact checking row shows expected and observed evidence without overflow."
      },
      "phone/recovered": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-recovered.png",
        "simplicity_verdict": "pass",
        "simplicity": "Recovered state on phone confirms checks passed after a fresh read.",
        "visual_verdict": "pass",
        "visual": "The success label and evidence remain aligned with no stale warning."
      },
      "desktop/agent": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-agent.png",
        "simplicity_verdict": "pass",
        "simplicity": "The agent phrase on desktop opens one picker with the default agent and session target choices.",
        "visual_verdict": "pass",
        "visual": "The picker stays inside the viewport with grouped choices and a clear selected state."
      },
      "desktop/session": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-session.png",
        "simplicity_verdict": "pass",
        "simplicity": "Agent & conversation on desktop groups entry and exit lifecycle controls without leaving the selected step.",
        "visual_verdict": "pass",
        "visual": "Labels, selectors and help captions stack cleanly and remain reachable."
      },
      "desktop/exit": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-exit.png",
        "simplicity_verdict": "pass",
        "simplicity": "Completion & cancellation on desktop keeps signal timing and cancel behavior in one group.",
        "visual_verdict": "pass",
        "visual": "Rows remain aligned and helper text does not overlap controls."
      },
      "desktop/advanced": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-advanced.png",
        "simplicity_verdict": "pass",
        "simplicity": "Capacity & queue on desktop presents WIP and feeder controls with clear summaries.",
        "visual_verdict": "pass",
        "visual": "Numeric and select inputs fit the panel with no horizontal scrolling."
      },
      "desktop/board": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-board.png",
        "simplicity_verdict": "pass",
        "simplicity": "Board & access on desktop places manual-move, command-panel and start-step controls together.",
        "visual_verdict": "pass",
        "visual": "Checkboxes and labels keep consistent spacing and target size."
      },
      "desktop/archive": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-archive.png",
        "simplicity_verdict": "pass",
        "simplicity": "Hold & archive on desktop keeps hold state and archive duration controls together.",
        "visual_verdict": "pass",
        "visual": "Rows wrap cleanly with the helper affordance visible."
      },
      "phone/agent": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-agent.png",
        "simplicity_verdict": "pass",
        "simplicity": "The agent phrase on phone opens one picker with the default agent and session target choices.",
        "visual_verdict": "pass",
        "visual": "The picker stays inside the viewport with grouped choices and a clear selected state."
      },
      "phone/session": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-session.png",
        "simplicity_verdict": "pass",
        "simplicity": "Agent & conversation on phone groups entry and exit lifecycle controls without leaving the selected step.",
        "visual_verdict": "pass",
        "visual": "Labels, selectors and help captions stack cleanly and remain reachable."
      },
      "phone/exit": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-exit.png",
        "simplicity_verdict": "pass",
        "simplicity": "Completion & cancellation on phone keeps signal timing and cancel behavior in one group.",
        "visual_verdict": "pass",
        "visual": "Rows remain aligned and helper text does not overlap controls."
      },
      "phone/advanced": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-advanced.png",
        "simplicity_verdict": "pass",
        "simplicity": "Capacity & queue on phone presents WIP and feeder controls with clear summaries.",
        "visual_verdict": "pass",
        "visual": "Numeric and select inputs fit the panel with no horizontal scrolling."
      },
      "phone/board": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-board.png",
        "simplicity_verdict": "pass",
        "simplicity": "Board & access on phone places manual-move, command-panel and start-step controls together.",
        "visual_verdict": "pass",
        "visual": "Checkboxes and labels keep consistent spacing and target size."
      },
      "phone/archive": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-archive.png",
        "simplicity_verdict": "pass",
        "simplicity": "Hold & archive on phone keeps hold state and archive duration controls together.",
        "visual_verdict": "pass",
        "visual": "Rows wrap cleanly with the helper affordance visible."
      },
      "desktop/rules": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-rules.png",
        "simplicity_verdict": "pass",
        "simplicity": "Add rule on desktop stays adjacent to the configured moves and opens a compact event picker.",
        "visual_verdict": "pass",
        "visual": "The three existing rules and the open event list are readable without overlap."
      },
      "desktop/conflict": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-conflict.png",
        "simplicity_verdict": "pass",
        "simplicity": "The closed-PR move on desktop remains visible beside the PR policy and explains the incompatibility.",
        "visual_verdict": "pass",
        "visual": "The amber conflict banner and unsaved label fit the panel on this width."
      },
      "phone/rules": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-rules.png",
        "simplicity_verdict": "pass",
        "simplicity": "Add rule on phone stays adjacent to the configured moves and opens a compact event picker.",
        "visual_verdict": "pass",
        "visual": "The three existing rules and the open event list are readable without overlap."
      },
      "phone/conflict": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-conflict.png",
        "simplicity_verdict": "pass",
        "simplicity": "The closed-PR move on phone remains visible beside the PR policy and explains the incompatibility.",
        "visual_verdict": "pass",
        "visual": "The amber conflict banner and unsaved label fit the panel on this width."
      },
      "desktop/localized": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-localized.png",
        "simplicity_verdict": "pass",
        "simplicity": "Long pseudo-localized labels on desktop reflow within the same sentence controls.",
        "visual_verdict": "pass",
        "visual": "Translated copy wraps inside the panel without clipping or horizontal overflow."
      },
      "desktop/zoom": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-zoom.png",
        "simplicity_verdict": "pass",
        "simplicity": "The completion picker on desktop remains usable at the zoom equivalent and reports the same choices.",
        "visual_verdict": "pass",
        "visual": "The menu or drawer stays inside the viewport and the focused option remains readable."
      },
      "desktop/short-viewport": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-short-viewport.png",
        "simplicity_verdict": "pass",
        "simplicity": "The completion picker on desktop remains reachable in the short viewport with its actions scrollable.",
        "visual_verdict": "pass",
        "visual": "The surface stays within the viewport and the final choice is reachable without clipping."
      },
      "phone/localized": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-localized.png",
        "simplicity_verdict": "pass",
        "simplicity": "Long pseudo-localized labels on phone reflow within the same sentence controls.",
        "visual_verdict": "pass",
        "visual": "Translated copy wraps inside the panel without clipping or horizontal overflow."
      },
      "phone/zoom": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-zoom.png",
        "simplicity_verdict": "pass",
        "simplicity": "The completion picker on phone remains usable at the zoom equivalent and reports the same choices.",
        "visual_verdict": "pass",
        "visual": "The menu or drawer stays inside the viewport and the focused option remains readable."
      },
      "phone/short-viewport": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-short-viewport.png",
        "simplicity_verdict": "pass",
        "simplicity": "The completion picker on phone remains reachable in the short viewport with its actions scrollable.",
        "visual_verdict": "pass",
        "visual": "The surface stays within the viewport and the final choice is reachable without clipping."
      }
    },
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures-desktop.log": "d1bc5b4dc1be78c63e261efa313fcb30e1b0aea7e85e3000e7d19373c5bb3e36",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures-mobile.log": "ea5bbdd30b0fcd93e255d4a7fdca5d16eab4904d9f16d300e42b59dda348a3fe",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-advanced.png": "933be9a35b8cf6f43cc92438f63c31ee05d177e65220ba9e71ec078aad0ef5bc",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-agent.png": "b7940786f7960bc2b9a7435bc4fbccc193bdc0e200111ab3e1e6795e0f520f7e",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-archive.png": "e79567d88dbf808c1d2bbd7b7d38eaa5e2a6a0d853111d8e53c8b335b26fb252",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-blocked.png": "9a37943d56d84c0d12c17bad09bd5ce2249f17fa23006af06f40027dadf2c0fe",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-board.png": "6f868d463353852293c3d2e051f66b1b15cb8d963488d9107341bdf1c3236361",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-checking.png": "32f52773cd6371cc1868f2f2ac6a5098141440dec9912bd6a0f52fc8fed58e1d",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-completion.png": "ab14628ea7e2a6b68e9567355161e3add1de16030fd4596bee2a84272dae4ce8",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-conflict.png": "8fe62ae157efc875c9a66350e81590aa8e0d5dbce45c449d280ff5ebb755f431",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-conflicting-trigger.png": "3dd88cd6b4c14f94fe8866c2dcb979979da606ecee52196ff663683911f88016",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-custom.png": "98e98277425a14b6bd17f0b1839ce8475a87fbe6b455500c6dd54c419dbb9259",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-default.png": "63a98f88768fb5d9e49c0237d536f75ba739abbe793f5778ef3d07d7d965f38d",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-done.png": "4a6fd4f5abee41ec002eb4e90624a1bc65170894ecf005740544e6207765dfc5",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-exit.png": "3f46b85629cbfdb0148e25a020479c560b6f6f154416ad805416af5cbdc0df52",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-expanded.png": "30196cb7fec4d05461f6e4ef1ced54d8b41bf75fdf9963144a0beee1048df8f9",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-invalid.png": "5f7c67bf0671837e0c2d1affdf1994ba2b95b03ee44e2e9e2763bc7576eda56d",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-localized.png": "1d988d8ae2e3521e53fa55cf36fb4b7c55ca68c8a71cee52608e4b62f75b0933",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-offline.png": "28d4417e3dfeb75b654703ee3e6324126978af74f6b51ad4664d84d961e4fc15",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-overview.png": "20b3a71bd2e7dcb2c0a0b91dfe3ad828dcdbda27edce0a7509c7d43b0f506285",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-readonly.png": "242c523ea7c12a13e52b85abcf741ff3b7eddf30ff62cb680a9a6f643d39c8af",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-recovered.png": "9d320ecadcec14fa1596dcfcdd77df0d3204dd699b26638d3cd53b856c428f93",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-reset.png": "c13dfa263a8986b8728601789fec0d7f5bfd74d6457fd9f0e52578c26d70ae57",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-review.png": "ad1ed13994690a5214b4b54c62fa81bfaba2931f689225592c2ba5a6d230f3c3",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-rules.png": "a256c3e8a074954960f6e6178c42e709c8da198fce05bd7f046f9d5aa7f3cb82",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-saved.png": "a474de6cd5a3eda18a4ec548e824826d89ad30fe84afcb8f029aeaf70ce98dfc",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-session.png": "8977a9144c3aa8c2a1767d4656832868ea6f68cf247265365555ff814b54677c",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-settings-configured.png": "af79e8680cc1bd78b76ded0f40221d8b888457717c9b6c40d5be9bca630e2ebc",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-settings-conflicting-trigger.png": "c40a2c105061912f51c81d8dd0031ed89d175f2e15b2e308de199c2318b16826",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-settings-default.png": "96c316276501b50d7d1686281e15bda2e140633d742ef328efafc095d78f5f5d",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-settings-readonly.png": "169e690f04e12673c538190235f6e8048ffb41b52999d275267a22cc949539b0",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-settings-reset.png": "3a76012e53bb7dbd2463be792ed1d97136984f8fbb01d2678917e738dc3138de",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-settings-unrelated.png": "c7209f7fafaa2b38273c616d6b4f769cc576b532941987e5420df09fe499fa5c",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-settings-validation.png": "c4abd0b87da18f08ab0e315c2dce284d18eacbc3601e7583d5f99a8aa6474a3b",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-short-viewport.png": "04268c0aa0ce61659d03eed37ab83bcab42bd82e185361ae844d10beb4aee9ce",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-unrelated.png": "f3fc22f0977c4d154e61f08e20dd283e6ab99f2dabec6633fd5fc4b933dd3f2a",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-wait.png": "05f5e686115bb6d98d92150484900456cd93057d47052b0d6659800e9c129cbd",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/desktop-zoom.png": "c44bdc59e43f60390adaedcb580aa62850fe5376f3f3207e95aa055b54888fff",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-advanced.png": "0c7da7b378a912073f57d58498658b3fe2b33c972f225a2b76ba51b59ff0f20a",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-agent.png": "ab74ca02d985ac50a18f6e4aa1db4ed031a6ed603b47c36940ea19dc7599add3",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-archive.png": "bf148e58f4d459dddf0e7e878537aa6cc55a0bd60e7fee798bb98db900fe6650",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-blocked.png": "cfdcac3971238114f87192333e6df4672fc7ace88ff3d390cf8fc769ff5035a7",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-board.png": "b3a2901ca6350454dd86517c7f257ffe8bc6f9b8ee950b24e192c6f0d07b5296",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-checking.png": "f4ef0744a860ee2d494d83b3dc9b05dcb8e6b47af7b3697f14ce7659821710db",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-completion.png": "b5cafa422529feac48f6cb8f7a75b9938292fba7efc463706a9e1aa28d1902b5",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-conflict.png": "01124e2faa27ff24ec0d540d6eae8fc65b972a2327a0b7f5b6ad1a7688eab14a",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-conflicting-trigger.png": "4306f72258d4c6b3aee7aafbaf9d10ca062a171b7b53e94757c50c06971eda1c",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-custom.png": "af9d5061fdb577d98cb9658929ad6878b5f7415ae310dbd7df105d3c2b6be3f9",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-default.png": "4bdf0bfcd550149b8980a1dd8840a438d17c3802403aad57e38ecb680a0d92ff",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-done.png": "e47c41045a0ffc88e6ebc86d62aaaed469341bb8d91389f3058d77b8a0f3a2b5",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-exit.png": "28746ca582146772b5c8581ed819e1c10204c0ddea63efff6b561a73f99f02a0",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-expanded.png": "155354379c80b93ec30d4417cf6448258318a5f6d8a85f7c683fbd2cd6da23d6",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-invalid.png": "7ca6cf49ff1c5938ea95397cc172d90f76fd649a99a485113f92a6aa8948fbf9",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-localized.png": "b97d9f11727f6f59d45677d629e6adeb18e68684ea07b307401c06465cf29f8a",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-offline.png": "bf3af5bdfefdbc317a1ab2ecebef70182aa4b9c4917174366ece263bc2e99799",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-overview.png": "14a117bbe070c8653a25583874f4297121c5fc091b64e9e3852470fc754b5d25",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-readonly.png": "1baabbf7f6042ddf5784860cb6c468b0e79b75585216de48d4ac0e58eb2af4a2",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-recovered.png": "bfc007afdb226e71e83769b41c5e302caed2df7c5ffe1bb628934660c945e030",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-reset.png": "d45681486d4d26ab6305b9b1f31af6bfd7d45cea8d64b784c56df7b08100bf99",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-review.png": "5084b9e4b2fc993eeede883bed05a6aa8e24450d7cf46e08f699346639546dc5",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-rules.png": "da70107590d28857695eb5d83c37fa9a4337a162bc4cc44cc8e57266f63bf259",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-saved.png": "082f4f18c170cc4e2b8504445bbfc1cf85fd8c6c84904787bee49d24725f6aa8",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-session.png": "74e83d83b1d7ef5ddb89b7e4db21b57ce8d0179fc46f90a2e85b07b12a331445",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-settings-configured.png": "db44d455a794a40cbe064e29e7619f3a5f082988c02c0642879168d52e47f979",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-settings-conflicting-trigger.png": "9c95fb6090a529cf342cd5c292203203708c7ebc990108db68525142add5009d",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-settings-default.png": "b2a3709f84a3e96d8ebf9da0beb44f063ee8d650920a598d10e518f6a2dc51be",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-settings-readonly.png": "476a3e4cd15df301ed105a77e438f37b143d9eb31a0fd14745935f8d3ab06163",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-settings-reset.png": "4a9121f9232e6642ca89f2dcf27e6e8e9b27ba063933c9ff28395c2617939390",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-settings-unrelated.png": "b4418b338465dd07d2e669340a78c083b7f2669774002ff2a1c81868d3a96f09",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-settings-validation.png": "a630ad487c50690802363b1254936ec302e024df2cc58ef07867172128883412",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-short-viewport.png": "eb62451acedcb570c9ba8a262db8f5021ce261991b012e0cd926e0c2222e4ead",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-unrelated.png": "4bdf0bfcd550149b8980a1dd8840a438d17c3802403aad57e38ecb680a0d92ff",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-wait.png": "58f088fb72c46fae38049fa378e8dcc5b08469a6b917874c5fb3e1610d23f792",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/captures/phone-zoom.png": "47009917d417b0f8e970f2e6901990a9aa4afcb42b5d2b945d40ab4c19cd056a",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/go-lint-changed.log": "adfe48507b04540ba98b3dad852ff8833f36d41ca5b5c4013142e4f5c0633352",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order05-web.log": "a90830fd400d99a22dd9c21ec328a919eb3b56bfa96b571b8db094982866769c",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order11-e2e-chromium.log": "39db528b9a6a5a36505aa3311cad4c70637eba09b951636d8fc04dbbf225677b",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order11-e2e-mobile.log": "5d394ebbdd73a3e06efbb5181bbb30707fd399ca792d6691abdc093116b8f233",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order11-journey.log": "76c055d32a3b261259811e24da976a2b34119cf155ac9c0a26c0820ee2b4349d",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order11-sqlguard.log": "4bfdeeae901f5299911e0cd575dfb64d87ae88103a51eaf5a2fa10929becb392",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order11-storeconformance.log": "9fde7be8ae2b7ded1d58e4f745a9adf4fcc01826a96e968a054510467f321cb4"
    }
  }
]
```
