---
id: "11-journey"
specification_version: 1
title: "Replay routed review through verified delivery"
status: in_progress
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
    "apps/backend/internal/agentctl/server/api/provider_replacement_test.go",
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
    "apps/backend/internal/backendapp/sso_upgrade_candidate_schema_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_comparison_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_order03_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_order04_test.go",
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
    "apps/backend/internal/mcp/handlers/workflow_wait_registration_retry_test.go",
    "apps/backend/internal/mcp/handlers/workflow_wait_sources.go",
    "apps/backend/internal/mcp/handlers/workflow_wait_test.go",
    "apps/backend/internal/mcp/handlers/workflow_wait_verification.go",
    "apps/backend/internal/mcp/handlers/workflow_wait_verification_test.go",
    "apps/backend/internal/mcp/profile/builtin_catalog.go",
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
    "apps/backend/internal/orchestrator/repo_double_test.go",
    "apps/backend/internal/orchestrator/restart_restore_queue.go",
    "apps/backend/internal/orchestrator/service.go",
    "apps/backend/internal/orchestrator/step_completion_entry.go",
    "apps/backend/internal/orchestrator/step_completion_handoff_entry_test.go",
    "apps/backend/internal/orchestrator/step_completion_outcomes_acceptance_test.go",
    "apps/backend/internal/orchestrator/step_completion_outcomes_test.go",
    "apps/backend/internal/orchestrator/step_completion_receipt.go",
    "apps/backend/internal/orchestrator/step_entry_dispatch_test.go",
    "apps/backend/internal/orchestrator/step_handoff_carry.go",
    "apps/backend/internal/orchestrator/stuck_signal_watchdog.go",
    "apps/backend/internal/orchestrator/task_operations.go",
    "apps/backend/internal/orchestrator/turn_lifecycle_test.go",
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
    "apps/backend/internal/orchestrator/workflow_wait_fairness_test.go",
    "apps/backend/internal/orchestrator/workflow_wait_hint_burst_test.go",
    "apps/backend/internal/orchestrator/workflow_wait_short_deadline_test.go",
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
    "apps/backend/internal/task/repository/sqlite/git_snapshot_environment_migration.go",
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
    "apps/backend/internal/task/repository/sqlite/task_transfer_projection_catalog.go",
    "apps/backend/internal/task/repository/sqlite/task_transfer_step_semantics.go",
    "apps/backend/internal/task/repository/sqlite/task_transfer_workflow_state_test.go",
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
    "apps/backend/internal/task/repository/sqlite/workflow_wait_fairness_test.go",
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
    "apps/backend/internal/workflow/service/sync_apply_test.go",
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
    "apps/web/components/settings/use-workflow-draft-contributor-in-flight.test.ts",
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
    "apps/web/e2e/helpers/workflow-completion-autosave.ts",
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
    "apps/web/lib/settings-discovery/contract.generated.json",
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
    "docs/public/coverage.json",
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
(cd apps/backend && go test -trimpath -tags fts5 -p 1 -race -count=1 -v ./internal/orchestrator ./internal/mcp/handlers ./internal/task/repository/sqlite ./internal/task/statussummary ./internal/github ./internal/backendapp -run '^(TestWorkflow(Public)?Journey|TestWorkflowReviewInputGenerationABASQLite|TestPostgresWorkflowReviewInputGenerationABA|TestWorkflowReviewMoveGuard|TestWorkflowVerificationWait|TestWorkflowWaitTrustedVerification(Source|RegistrationAfterVerificationSettles)|TestWorkflowWait((Process|Verification)RegistrationRetriesPendingTerminalHint|PendingRetriesSettleExhaustedBudget)|TestWorkflowCompletionPublicTools|TestWorkflowReviewerReplyWait|TestWorkflowCompletionCIRequiresStableBaseAndPromotionEvidence|TestWorkflowCompletionRecovery.*|TestWorkflowCompletionReviewFailsClosedOnReadErrors|TestGetCurrentWorkflowWaitForTaskProjectsOnlyPrimaryRecipient|TestWorkflowCompletionSummaryFromWait)$')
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
    "observed": "TestWorkflowJourney/journey-1 and TestWorkflowPublicJourney/journey-1 ",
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
    "observed": "After the lint-only refactor of shared workflow code, the PostgreSQL-e",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/lintfix-order11-journey-backend.log",
      "/root/.cache/kdev-control/runs/workflow-completion/lintfix-order11-sqlguard.log"
    ],
    "verdict": "pass",
    "resolution": "Refreshed proof after lint-o"
  },
  {
    "id": "journey-1",
    "attempt": 3,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + dirty worktree; changelog declaration refresh",
    "digest": "8dc1552d757dd2a050b81454a3fb9a39c51f585bffc4027dfe90474c03317723",
    "observed": "Only the release highlight input was added; code and frontend were unc",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/lintfix-order11-journey-backend.log",
      "/root/.cache/kdev-control/runs/workflow-completion/lintfix-order11-sqlguard.log"
    ],
    "verdict": "pass",
    "resolution": "Added the release highlight "
  },
  {
    "id": "journey-1",
    "attempt": 4,
    "revision": "302488ec8452fd69552f4a8371ce4420ef1eb28e + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "936894ac913e4057e581c5a689cf6ec40045f60833737d57baedb8e7f8fafff5",
    "observed": "TestWorkflowJourney/TestWorkflowPublicJourney and the review regressio",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/order11-journey.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/order11-regressions.log"
    ],
    "verdict": "pass",
    "resolution": "Corrected the PR #6088 revie"
  },
  {
    "id": "journey-1",
    "attempt": 5,
    "revision": "95da7284f085939c0bef952fe1e8cdd8b8ecfe26 + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "64d44b99724508367771a3c941860e466b4ef8a6fa34fa9e5a924954e96fbf85",
    "observed": "PostgreSQL-enabled TestWorkflowJourney/TestWorkflowPublicJourney and r",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order11-journey.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order11-sqlguard.log"
    ],
    "verdict": "pass",
    "resolution": "Corrected the PR #6088 revie"
  },
  {
    "id": "journey-1",
    "attempt": 6,
    "revision": "95da7284f085939c0bef952fe1e8cdd8b8ecfe26 + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "c5f3e8f325ebeeba2be63bbc84d822507f6fba5b55465654e00a92f0d02a04ad",
    "observed": "After the lint-feedback helper refactor, PostgreSQL-enabled TestWorkfl",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order11-journey.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order11-sqlguard.log"
    ],
    "verdict": "pass",
    "resolution": "Refactored the flagged compl"
  },
  {
    "id": "journey-1",
    "attempt": 7,
    "revision": "6719951ac2e4a916f2eb515fc600fad593cc9bb7 + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "0b06d0861ed85a5a0fb6f88bb3caad3422ba7fdcf5743d99f87156c31f231ddd",
    "observed": "TestWorkflowJourney/PublicJourney and all regression selectors passed ",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r3/order11-journey.log"
    ],
    "verdict": "pass",
    "resolution": "Corrected the three PR #6088"
  },
  {
    "id": "journey-1",
    "attempt": 8,
    "revision": "408e0fd97fe9cfd63e7d18af7832c6b5d40c3468 + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "f38fa8859fb57e50f47811d2a14df155abbec3d7aa12ce6ccee2c612f6d5e3ce",
    "observed": "TestWorkflowJourney/PublicJourney and all regression selectors passed ",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r4/order11-journey.log"
    ],
    "verdict": "pass",
    "resolution": "Corrected the PR #6088 first"
  },
  {
    "id": "journey-1",
    "attempt": 9,
    "revision": "4faa8a3f431d80a0b2662a812baa31a8ceb172a7 + PR #6088 round-5 review correction worktree; digest binds declared order inputs",
    "digest": "c8ac81e223a8fd121b44341995037af5e89c91093e7157342bfcd64d3413ce15",
    "observed": "TestWorkflowJourney/PublicJourney and all regression selectors passed ",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r5/order11-journey.log"
    ],
    "verdict": "pass",
    "resolution": "Corrected the PR #6088 termi"
  },
  {
    "id": "journey-1",
    "attempt": 10,
    "revision": "4a2cda1bc44c + PR #6088 round-6 review correction worktree; digest binds declared order inputs",
    "digest": "85712feb7a64673dedad4c26ea63de5e3da16aaa4ee0de0cc486eb1ab6ba8541",
    "observed": "TestWorkflowJourney/PublicJourney and all regression selectors passed ",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r6/order11-journey.log"
    ],
    "verdict": "pass",
    "resolution": "Coalesced stale and duplicat"
  },
  {
    "id": "journey-1",
    "attempt": 11,
    "revision": "65ef15d2a564 + PR #6088 round-7 review correction worktree; digest binds declared order inputs",
    "digest": "4f5f9db426058ddaad13ab9ce11bd2273ef9fa6ac193e68929cf0ec086e54b3f",
    "observed": "TestWorkflowJourney/PublicJourney and all regression selectors passed ",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r7/order11-journey.log"
    ],
    "verdict": "pass",
    "resolution": "Bounded and durably coalesce"
  },
  {
    "id": "journey-1",
    "attempt": 12,
    "revision": "622f625a8d7f + PR #6088 merge and review fixup worktree; digest binds declared order inputs",
    "digest": "b13bc22ecd34740762f02acab5ee22ea49880ea551bb987db80f0591479603b7",
    "observed": "TestWorkflowJourney/PublicJourney and all regression selectors passed ",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order11-journey.log"
    ],
    "verdict": "pass",
    "resolution": "Resolved the base merge conf"
  },
  {
    "id": "journey-1",
    "attempt": 13,
    "revision": "005a473f0636 + PR #6088 review fixup after merging origin/main 3c582b48; digest binds declared order inputs",
    "digest": "ecebf309f0634f63f4f2074f2d31c69c3f32c0d121686fcc91ef8a0954e02a51",
    "observed": "TestWorkflowJourney/PublicJourney and all regression selectors passed ",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order11-journey.log"
    ],
    "verdict": "pass",
    "resolution": "Refreshed affected order evi"
  },
  {
    "id": "journey-1",
    "attempt": 14,
    "revision": "85f33efb7d65 + PR #6088 interleaved duplicate-tick fix worktree; digest binds declared order inputs",
    "digest": "a472941547d552b28186311cd2447d81d7970d718dc41ca0d88714df9770a111",
    "command": "PostgreSQL-enabled journey and regression race selectors, SQL guard, full race store conformance, backend build and changed-file lint from Verification",
    "observed": "TestWorkflowJourney/PublicJourney and all regression selectors passed under race with PostgreSQL after differentiating duplicate unchanged hints from failed/in-flight observations. Interleaved continuous and restarted process/verification regressions preserve the reserved evaluation across an ordinary tick and deliver the fresh real result after authority changes with bounded actual reads; charged recovery, transient restart retry, no-new-hint recovery, duplicate wake bounds and prechecked-result survival under exhausted budget remain green. SQL guard, full race store conformance, backend build and changed-file lint all passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order11-journey.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order11-sqlguard.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order11-storeconformance.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order11-e2e-chromium.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order11-e2e-mobile.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order05-web.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order02-transfer.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order03-provider.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order01-merge-api.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/build-backend.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/go-lint-interleave.log"
    ],
    "verdict": "pass",
    "resolution": "Differentiated duplicate unchanged hints from failed/in-flight observations so duplicate ticks preserve reserved terminal capacity while fresh terminal results still dispatch.",
    "review": {},
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/build-backend.log": "cf564cda29a9b7f37cc22f9e7d4c860b5045e01ea76274840ebe81bff61435fb",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/go-lint-interleave.log": "d400795f616c43023d2dbd1f0e4ca3c972ed1ca6b49f28dbf54d4dcb042644af",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order01-merge-api.log": "e70e08e21e0f6ebba91b9a924d733a475d2c48708eaa4025e5bea58690242985",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order02-transfer.log": "0a295b19b29264c5e80eec45b4369351938a7b169e21d3aa509f356e414061ac",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order03-provider.log": "1c79a7709190ae37d169f02b92d6f7a2804758c5ef931f111551d98a0a61da0e",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order05-web.log": "52f26c87275a32e4e93743371cf0bf0121f58892b41b77f633aeead012a2b6cc",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order11-e2e-chromium.log": "de2e5303142fea0a29ee19e6c4723fa94893985f605e0ebab2946642bc733ca8",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order11-e2e-mobile.log": "648ebbcf51a00ae720bb1c9f7a461dcb1f6adf695bd14fcc66b27e12a9fe94a4",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order11-journey.log": "ab6508e98550aa4bf4410fe5caa67db0707556c97235260264e6a842f7ee3c65",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order11-sqlguard.log": "194ff5bca66278888f0f00be5c7ca523d15098ece958b14952533811089f6106",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order11-storeconformance.log": "0be72f0138a284d248ad1b958a7d80af70be3977dde3c45308f33b8f4cba9c63"
    }
  },
  {
    "id": "journey-1",
    "attempt": 15,
    "revision": "6aa008cf68f6 + dirty worktree; R9 focused verification",
    "digest": "8955275fee203390090e38052e509d088aa1e30e42b7f2ebe5bb45607cac4e44",
    "command": "R9 integrated race suite, SQL guard and store conformance, settings contract Vitest, Chromium and mobile workflow E2E, and changed-Go lint",
    "observed": "Journey and regression selectors passed under race with PostgreSQL; SQL guard, store conformance, focused settings contract (9 tests), desktop E2E (42) and mobile E2E (22) passed; Go lint reported 0 issues. R8 UI captures remained hash-valid; no UI component/layout source changed, and the E2E flows reran.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/remaining-backend-scenarios-race.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/sqlguard-storeconformance.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/settings-contract-focused-vitest.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/kandev-run.e2e.E7uWDn0F.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/kandev-run.e2e.R1LgQPq3.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Re-ran backend, data-layer and viewport checks against the current worktree. Reused the visually reviewed R8 captures because no UI component or layout source changed; the prior review notes and capture hashes are retained here.",
    "review": {
      "desktop/review": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-review.png",
        "simplicity_verdict": "pass",
        "simplicity": "The selected review-step conversation on desktop shows the review status row above the focused session.",
        "visual_verdict": "pass",
        "visual": "The status evidence and conversation surfaces remain separated and readable."
      },
      "desktop/wait": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-wait.png",
        "simplicity_verdict": "pass",
        "simplicity": "The selected wait conversation on desktop keeps the waiting reason and recovery actions visible.",
        "visual_verdict": "pass",
        "visual": "The waiting row wraps cleanly above the selected conversation."
      },
      "desktop/done": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-done.png",
        "simplicity_verdict": "pass",
        "simplicity": "The done-step conversation on desktop confirms checks passed while keeping the selected session focused.",
        "visual_verdict": "pass",
        "visual": "The success status, PR link and conversation layout remain aligned."
      },
      "phone/review": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-review.png",
        "simplicity_verdict": "pass",
        "simplicity": "The selected review-step conversation on phone shows the review status row above the focused session.",
        "visual_verdict": "pass",
        "visual": "The status evidence and conversation surfaces remain separated and readable."
      },
      "phone/wait": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-wait.png",
        "simplicity_verdict": "pass",
        "simplicity": "The selected wait conversation on phone keeps the waiting reason and recovery actions visible.",
        "visual_verdict": "pass",
        "visual": "The waiting row wraps cleanly above the selected conversation."
      },
      "phone/done": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-done.png",
        "simplicity_verdict": "pass",
        "simplicity": "The done-step conversation on phone confirms checks passed while keeping the selected session focused.",
        "visual_verdict": "pass",
        "visual": "The success status, PR link and conversation layout remain aligned."
      },
      "desktop/settings-default": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-settings-default.png",
        "simplicity_verdict": "pass",
        "simplicity": "The workflow settings card on desktop shows the untouched default workflow without extra policy controls.",
        "visual_verdict": "pass",
        "visual": "The card header, step strip and details stay aligned within the settings shell."
      },
      "desktop/settings-configured": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-settings-configured.png",
        "simplicity_verdict": "pass",
        "simplicity": "The workflow settings card on desktop shows the configured completion rule and selected step together.",
        "visual_verdict": "pass",
        "visual": "The configured sentence remains readable within the expanded card."
      },
      "desktop/settings-validation": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-settings-validation.png",
        "simplicity_verdict": "pass",
        "simplicity": "The workflow settings card on desktop keeps validation conflict visible and blocks silent saving.",
        "visual_verdict": "pass",
        "visual": "The amber validation message and unsaved marker remain readable in the card."
      },
      "desktop/settings-readonly": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-settings-readonly.png",
        "simplicity_verdict": "pass",
        "simplicity": "The workflow settings card on desktop shows the synced read-only badge with edits disabled.",
        "visual_verdict": "pass",
        "visual": "The card header, details and step strip remain contained without overflow."
      },
      "desktop/settings-reset": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-settings-reset.png",
        "simplicity_verdict": "pass",
        "simplicity": "The workflow settings card on desktop reflects the local reset without losing workflow details.",
        "visual_verdict": "pass",
        "visual": "The restored local sentence is clear and the card layout remains stable."
      },
      "phone/settings-default": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-settings-default.png",
        "simplicity_verdict": "pass",
        "simplicity": "The workflow settings card on phone shows the untouched default workflow without extra policy controls.",
        "visual_verdict": "pass",
        "visual": "The card header, step strip and details stay aligned within the settings shell."
      },
      "phone/settings-configured": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-settings-configured.png",
        "simplicity_verdict": "pass",
        "simplicity": "The workflow settings card on phone shows the configured completion rule and selected step together.",
        "visual_verdict": "pass",
        "visual": "The configured sentence remains readable within the expanded card."
      },
      "phone/settings-validation": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-settings-validation.png",
        "simplicity_verdict": "pass",
        "simplicity": "The workflow settings card on phone keeps validation conflict visible and blocks silent saving.",
        "visual_verdict": "pass",
        "visual": "The amber validation message and unsaved marker remain readable in the card."
      },
      "phone/settings-readonly": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-settings-readonly.png",
        "simplicity_verdict": "pass",
        "simplicity": "The workflow settings card on phone shows the synced read-only badge with edits disabled.",
        "visual_verdict": "pass",
        "visual": "The card header, details and step strip remain contained without overflow."
      },
      "phone/settings-reset": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-settings-reset.png",
        "simplicity_verdict": "pass",
        "simplicity": "The workflow settings card on phone reflects the local reset without losing workflow details.",
        "visual_verdict": "pass",
        "visual": "The restored local sentence is clear and the card layout remains stable."
      },
      "phone/settings-unrelated": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-settings-unrelated.png",
        "simplicity_verdict": "pass",
        "simplicity": "The workflow settings card on phone keeps an unrelated manual step's settings readable.",
        "visual_verdict": "pass",
        "visual": "The expanded access group and card body wrap cleanly on this width."
      },
      "phone/settings-conflicting-trigger": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-settings-conflicting-trigger.png",
        "simplicity_verdict": "pass",
        "simplicity": "The workflow settings card on phone explains the named conflicting trigger before saving.",
        "visual_verdict": "pass",
        "visual": "The conflict notice wraps cleanly inside the card without obscuring controls."
      },
      "desktop/settings-unrelated": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-settings-unrelated.png",
        "simplicity_verdict": "pass",
        "simplicity": "The workflow settings card on desktop keeps an unrelated manual step's settings readable.",
        "visual_verdict": "pass",
        "visual": "The expanded access group and card body wrap cleanly on this width."
      },
      "desktop/settings-conflicting-trigger": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-settings-conflicting-trigger.png",
        "simplicity_verdict": "pass",
        "simplicity": "The workflow settings card on desktop explains the named conflicting trigger before saving.",
        "visual_verdict": "pass",
        "visual": "The conflict notice wraps cleanly inside the card without obscuring controls."
      },
      "desktop/default": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-default.png",
        "simplicity_verdict": "pass",
        "simplicity": "The untouched default workflow opens directly on the selected manual step on desktop without extra setup choices.",
        "visual_verdict": "pass",
        "visual": "The compact header, sentence controls and prompt area stay aligned and fully inside the viewport."
      },
      "desktop/expanded": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-expanded.png",
        "simplicity_verdict": "pass",
        "simplicity": "Step settings reveals all five groups in one accordion on desktop without duplicating controls.",
        "visual_verdict": "pass",
        "visual": "Group headings, separators and summaries fit inside the panel without horizontal overflow."
      },
      "desktop/invalid": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-invalid.png",
        "simplicity_verdict": "pass",
        "simplicity": "An incompatible local draft on desktop becomes visibly unsaved and explains the repair before persistence.",
        "visual_verdict": "pass",
        "visual": "The amber conflict callout is readable above unchanged controls and the unsaved marker stays visible."
      },
      "desktop/saved": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-saved.png",
        "simplicity_verdict": "pass",
        "simplicity": "The saved rule on desktop remains legible after reload and matches the persisted completion policy.",
        "visual_verdict": "pass",
        "visual": "The reloaded editor keeps the same layout and shows the configured rule without shift."
      },
      "desktop/readonly": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-readonly.png",
        "simplicity_verdict": "pass",
        "simplicity": "A synced workflow on desktop keeps the step inspectable while disabling edits and destructive actions.",
        "visual_verdict": "pass",
        "visual": "The read-only badge and disabled controls remain clear and the panel fits without overflow."
      },
      "desktop/reset": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-reset.png",
        "simplicity_verdict": "pass",
        "simplicity": "Reset on desktop removes only the PR policy and immediately restores the local sentence.",
        "visual_verdict": "pass",
        "visual": "The reset sentence is clear and the surrounding editor layout is unchanged."
      },
      "phone/default": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-default.png",
        "simplicity_verdict": "pass",
        "simplicity": "The untouched default workflow opens directly on the selected manual step on phone without extra setup choices.",
        "visual_verdict": "pass",
        "visual": "The compact header, sentence controls and prompt area stay aligned and fully inside the viewport."
      },
      "phone/expanded": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-expanded.png",
        "simplicity_verdict": "pass",
        "simplicity": "Step settings reveals all five groups in one accordion on phone without duplicating controls.",
        "visual_verdict": "pass",
        "visual": "Group headings, separators and summaries fit inside the panel without horizontal overflow."
      },
      "phone/invalid": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-invalid.png",
        "simplicity_verdict": "pass",
        "simplicity": "An incompatible local draft on phone becomes visibly unsaved and explains the repair before persistence.",
        "visual_verdict": "pass",
        "visual": "The amber conflict callout is readable above unchanged controls and the unsaved marker stays visible."
      },
      "phone/saved": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-saved.png",
        "simplicity_verdict": "pass",
        "simplicity": "The saved rule on phone remains legible after reload and matches the persisted completion policy.",
        "visual_verdict": "pass",
        "visual": "The reloaded editor keeps the same layout and shows the configured rule without shift."
      },
      "phone/readonly": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-readonly.png",
        "simplicity_verdict": "pass",
        "simplicity": "A synced workflow on phone keeps the step inspectable while disabling edits and destructive actions.",
        "visual_verdict": "pass",
        "visual": "The read-only badge and disabled controls remain clear and the panel fits without overflow."
      },
      "phone/reset": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-reset.png",
        "simplicity_verdict": "pass",
        "simplicity": "Reset on phone removes only the PR policy and immediately restores the local sentence.",
        "visual_verdict": "pass",
        "visual": "The reset sentence is clear and the surrounding editor layout is unchanged."
      },
      "phone/unrelated": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-unrelated.png",
        "simplicity_verdict": "pass",
        "simplicity": "An unrelated manual step on phone exposes no PR options and stays focused on its local completion state.",
        "visual_verdict": "pass",
        "visual": "The disabled completion control is readable and the empty policy state is obvious."
      },
      "phone/conflicting-trigger": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-conflicting-trigger.png",
        "simplicity_verdict": "pass",
        "simplicity": "The conflict on phone names the turn-start trigger and keeps the PR policy visible until repaired.",
        "visual_verdict": "pass",
        "visual": "The conflict notice wraps cleanly and does not hide the primary rule or save status."
      },
      "desktop/unrelated": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-unrelated.png",
        "simplicity_verdict": "pass",
        "simplicity": "An unrelated manual step on desktop exposes no PR options and stays focused on its local completion state.",
        "visual_verdict": "pass",
        "visual": "The disabled completion control is readable and the empty policy state is obvious."
      },
      "desktop/conflicting-trigger": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-conflicting-trigger.png",
        "simplicity_verdict": "pass",
        "simplicity": "The conflict on desktop names the turn-start trigger and keeps the PR policy visible until repaired.",
        "visual_verdict": "pass",
        "visual": "The conflict notice wraps cleanly and does not hide the primary rule or save status."
      },
      "desktop/overview": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-overview.png",
        "simplicity_verdict": "pass",
        "simplicity": "The workflow strip remains visible above the selected step editor on desktop with one panel and no duplicate controls.",
        "visual_verdict": "pass",
        "visual": "The selected step border, color dot and sentence flow are clear without clipping or overlap."
      },
      "desktop/completion": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-completion.png",
        "simplicity_verdict": "pass",
        "simplicity": "Completion is edited from one phrase on desktop instead of separate form fields.",
        "visual_verdict": "pass",
        "visual": "The option list is readable, contained, and marks the active rule clearly."
      },
      "desktop/custom": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-custom.png",
        "simplicity_verdict": "pass",
        "simplicity": "Custom conditions keep PR state and independent checkboxes together on desktop with local Reset and Done actions.",
        "visual_verdict": "pass",
        "visual": "Fields and checkboxes remain inside the popover or sheet and the draft values are clear."
      },
      "phone/overview": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-overview.png",
        "simplicity_verdict": "pass",
        "simplicity": "The workflow strip remains visible above the selected step editor on phone with one panel and no duplicate controls.",
        "visual_verdict": "pass",
        "visual": "The selected step border, color dot and sentence flow are clear without clipping or overlap."
      },
      "phone/completion": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-completion.png",
        "simplicity_verdict": "pass",
        "simplicity": "Completion is edited from one phrase on phone instead of separate form fields.",
        "visual_verdict": "pass",
        "visual": "The option list is readable, contained, and marks the active rule clearly."
      },
      "phone/custom": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-custom.png",
        "simplicity_verdict": "pass",
        "simplicity": "Custom conditions keep PR state and independent checkboxes together on phone with local Reset and Done actions.",
        "visual_verdict": "pass",
        "visual": "Fields and checkboxes remain inside the popover or sheet and the draft values are clear."
      },
      "desktop/blocked": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-blocked.png",
        "simplicity_verdict": "pass",
        "simplicity": "The blocked state on desktop puts expected and observed evidence, the PR link and recovery actions together.",
        "visual_verdict": "pass",
        "visual": "The status row wraps cleanly above the conversation with readable, reachable actions."
      },
      "desktop/offline": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-offline.png",
        "simplicity_verdict": "pass",
        "simplicity": "The offline state on desktop explains reconnection while keeping the last evidence visible.",
        "visual_verdict": "pass",
        "visual": "The destructive alert is readable beneath the status row without shifting the page."
      },
      "desktop/checking": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-checking.png",
        "simplicity_verdict": "pass",
        "simplicity": "Checking state on desktop uses one live status label and a safe retry path.",
        "visual_verdict": "pass",
        "visual": "The compact checking row shows expected and observed evidence without overflow."
      },
      "desktop/recovered": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-recovered.png",
        "simplicity_verdict": "pass",
        "simplicity": "Recovered state on desktop confirms checks passed after a fresh read.",
        "visual_verdict": "pass",
        "visual": "The success label and evidence remain aligned with no stale warning."
      },
      "phone/blocked": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-blocked.png",
        "simplicity_verdict": "pass",
        "simplicity": "The blocked state on phone puts expected and observed evidence, the PR link and recovery actions together.",
        "visual_verdict": "pass",
        "visual": "The status row wraps cleanly above the conversation with readable, reachable actions."
      },
      "phone/offline": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-offline.png",
        "simplicity_verdict": "pass",
        "simplicity": "The offline state on phone explains reconnection while keeping the last evidence visible.",
        "visual_verdict": "pass",
        "visual": "The destructive alert is readable beneath the status row without shifting the page."
      },
      "phone/checking": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-checking.png",
        "simplicity_verdict": "pass",
        "simplicity": "Checking state on phone uses one live status label and a safe retry path.",
        "visual_verdict": "pass",
        "visual": "The compact checking row shows expected and observed evidence without overflow."
      },
      "phone/recovered": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-recovered.png",
        "simplicity_verdict": "pass",
        "simplicity": "Recovered state on phone confirms checks passed after a fresh read.",
        "visual_verdict": "pass",
        "visual": "The success label and evidence remain aligned with no stale warning."
      },
      "desktop/agent": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-agent.png",
        "simplicity_verdict": "pass",
        "simplicity": "The agent phrase on desktop opens one picker with the default agent and session target choices.",
        "visual_verdict": "pass",
        "visual": "The picker stays inside the viewport with grouped choices and a clear selected state."
      },
      "desktop/session": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-session.png",
        "simplicity_verdict": "pass",
        "simplicity": "Agent & conversation on desktop groups entry and exit lifecycle controls without leaving the selected step.",
        "visual_verdict": "pass",
        "visual": "Labels, selectors and help captions stack cleanly and remain reachable."
      },
      "desktop/exit": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-exit.png",
        "simplicity_verdict": "pass",
        "simplicity": "Completion & cancellation on desktop keeps signal timing and cancel behavior in one group.",
        "visual_verdict": "pass",
        "visual": "Rows remain aligned and helper text does not overlap controls."
      },
      "desktop/advanced": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-advanced.png",
        "simplicity_verdict": "pass",
        "simplicity": "Capacity & queue on desktop presents WIP and feeder controls with clear summaries.",
        "visual_verdict": "pass",
        "visual": "Numeric and select inputs fit the panel with no horizontal scrolling."
      },
      "desktop/board": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-board.png",
        "simplicity_verdict": "pass",
        "simplicity": "Board & access on desktop places manual-move, command-panel and start-step controls together.",
        "visual_verdict": "pass",
        "visual": "Checkboxes and labels keep consistent spacing and target size."
      },
      "desktop/archive": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-archive.png",
        "simplicity_verdict": "pass",
        "simplicity": "Hold & archive on desktop keeps hold state and archive duration controls together.",
        "visual_verdict": "pass",
        "visual": "Rows wrap cleanly with the helper affordance visible."
      },
      "phone/agent": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-agent.png",
        "simplicity_verdict": "pass",
        "simplicity": "The agent phrase on phone opens one picker with the default agent and session target choices.",
        "visual_verdict": "pass",
        "visual": "The picker stays inside the viewport with grouped choices and a clear selected state."
      },
      "phone/session": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-session.png",
        "simplicity_verdict": "pass",
        "simplicity": "Agent & conversation on phone groups entry and exit lifecycle controls without leaving the selected step.",
        "visual_verdict": "pass",
        "visual": "Labels, selectors and help captions stack cleanly and remain reachable."
      },
      "phone/exit": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-exit.png",
        "simplicity_verdict": "pass",
        "simplicity": "Completion & cancellation on phone keeps signal timing and cancel behavior in one group.",
        "visual_verdict": "pass",
        "visual": "Rows remain aligned and helper text does not overlap controls."
      },
      "phone/advanced": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-advanced.png",
        "simplicity_verdict": "pass",
        "simplicity": "Capacity & queue on phone presents WIP and feeder controls with clear summaries.",
        "visual_verdict": "pass",
        "visual": "Numeric and select inputs fit the panel with no horizontal scrolling."
      },
      "phone/board": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-board.png",
        "simplicity_verdict": "pass",
        "simplicity": "Board & access on phone places manual-move, command-panel and start-step controls together.",
        "visual_verdict": "pass",
        "visual": "Checkboxes and labels keep consistent spacing and target size."
      },
      "phone/archive": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-archive.png",
        "simplicity_verdict": "pass",
        "simplicity": "Hold & archive on phone keeps hold state and archive duration controls together.",
        "visual_verdict": "pass",
        "visual": "Rows wrap cleanly with the helper affordance visible."
      },
      "desktop/rules": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-rules.png",
        "simplicity_verdict": "pass",
        "simplicity": "Add rule on desktop stays adjacent to the configured moves and opens a compact event picker.",
        "visual_verdict": "pass",
        "visual": "The three existing rules and the open event list are readable without overlap."
      },
      "desktop/conflict": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-conflict.png",
        "simplicity_verdict": "pass",
        "simplicity": "The closed-PR move on desktop remains visible beside the PR policy and explains the incompatibility.",
        "visual_verdict": "pass",
        "visual": "The amber conflict banner and unsaved label fit the panel on this width."
      },
      "phone/rules": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-rules.png",
        "simplicity_verdict": "pass",
        "simplicity": "Add rule on phone stays adjacent to the configured moves and opens a compact event picker.",
        "visual_verdict": "pass",
        "visual": "The three existing rules and the open event list are readable without overlap."
      },
      "phone/conflict": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-conflict.png",
        "simplicity_verdict": "pass",
        "simplicity": "The closed-PR move on phone remains visible beside the PR policy and explains the incompatibility.",
        "visual_verdict": "pass",
        "visual": "The amber conflict banner and unsaved label fit the panel on this width."
      },
      "desktop/localized": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-localized.png",
        "simplicity_verdict": "pass",
        "simplicity": "Long pseudo-localized labels on desktop reflow within the same sentence controls.",
        "visual_verdict": "pass",
        "visual": "Translated copy wraps inside the panel without clipping or horizontal overflow."
      },
      "desktop/zoom": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-zoom.png",
        "simplicity_verdict": "pass",
        "simplicity": "The completion picker on desktop remains usable at the zoom equivalent and reports the same choices.",
        "visual_verdict": "pass",
        "visual": "The menu or drawer stays inside the viewport and the focused option remains readable."
      },
      "desktop/short-viewport": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-short-viewport.png",
        "simplicity_verdict": "pass",
        "simplicity": "The completion picker on desktop remains reachable in the short viewport with its actions scrollable.",
        "visual_verdict": "pass",
        "visual": "The surface stays within the viewport and the final choice is reachable without clipping."
      },
      "phone/localized": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-localized.png",
        "simplicity_verdict": "pass",
        "simplicity": "Long pseudo-localized labels on phone reflow within the same sentence controls.",
        "visual_verdict": "pass",
        "visual": "Translated copy wraps inside the panel without clipping or horizontal overflow."
      },
      "phone/zoom": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-zoom.png",
        "simplicity_verdict": "pass",
        "simplicity": "The completion picker on phone remains usable at the zoom equivalent and reports the same choices.",
        "visual_verdict": "pass",
        "visual": "The menu or drawer stays inside the viewport and the focused option remains readable."
      },
      "phone/short-viewport": {
        "capture": "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-short-viewport.png",
        "simplicity_verdict": "pass",
        "simplicity": "The completion picker on phone remains reachable in the short viewport with its actions scrollable.",
        "visual_verdict": "pass",
        "visual": "The surface stays within the viewport and the final choice is reachable without clipping."
      }
    },
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-settings-reset.png": "0790ce3e1d351b83145999a3772d056e0068ea7b65b5f49e6623d97322b97fed",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-saved.png": "0c6ce4fdacd135da9be6899f6a6ff328624de9cb2e544e340fe635375da6282d",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-checking.png": "f8babbf2e96d100509a8ee2ef0ac9dd0f3c2a86a6be65dfdb0e9cb796fe5d0ec",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-default.png": "dcc4136db880363f2c9d535ee67dd51bc5d953d531ba82bd0cf668fb4593a5b4",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-overview.png": "dcb809b855b8737dc5dca14e7be83f55ba64f32d66465515ad72ae0eb2fc29d6",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-exit.png": "3f46b85629cbfdb0148e25a020479c560b6f6f154416ad805416af5cbdc0df52",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-board.png": "6f868d463353852293c3d2e051f66b1b15cb8d963488d9107341bdf1c3236361",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-archive.png": "e79567d88dbf808c1d2bbd7b7d38eaa5e2a6a0d853111d8e53c8b335b26fb252",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-settings-validation.png": "ac9ab9db238440e2bcb2bc1b70ac4cecc2de619636cf1413524d18deb0f0b06c",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-blocked.png": "af538c64476348f5318964d0c1782c0de4fa8ab592122f468425908d2536baad",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-zoom.png": "c44bdc59e43f60390adaedcb580aa62850fe5376f3f3207e95aa055b54888fff",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-wait.png": "062b79cd589c75835ac77845d5baf77627de613a5fec687cf74d5de80df0ebf4",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-offline.png": "42f1eef0a394eea3f0a6b88fad2d4ca67c30d2517414dc3fc9917f705f310fc6",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-review.png": "339499f707b7dffbbc78ab78019fedba820bec210d0dcb57daecdbb52e9e087c",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-agent.png": "c716a33c1f2d0e81397ef803997e8505324c063c8fe01c087ad3b762bf9f6b08",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-localized.png": "b97d9f11727f6f59d45677d629e6adeb18e68684ea07b307401c06465cf29f8a",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-settings-default.png": "b2a3709f84a3e96d8ebf9da0beb44f063ee8d650920a598d10e518f6a2dc51be",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-unrelated.png": "11e4a37cad2f2237a3cf11e5b5368912f372c38edec26de5a9c1edf5b9017a4b",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-session.png": "74e83d83b1d7ef5ddb89b7e4db21b57ce8d0179fc46f90a2e85b07b12a331445",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-settings-conflicting-trigger.png": "9c95fb6090a529cf342cd5c292203203708c7ebc990108db68525142add5009d",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-settings-configured.png": "c85390d47f3a19507d46a8835fcf162886a3523e7dcf24f6b6c7d5df272c0322",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-custom.png": "01e757125c38fa9d30cf9678277d0e7788bc0d29cfdf2f48d4f8bc969381f19c",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-exit.png": "57d7887ade611479dfd7e228cbcd8e56ee672e8bb3d599dd2ee8af6d4d306878",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-default.png": "38d39c5e9db55204700136f84da70776c15d41d1a8ffd3cb22064b9a3cb1f751",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-settings-validation.png": "a630ad487c50690802363b1254936ec302e024df2cc58ef07867172128883412",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-rules.png": "aee6a29573dc59161864eca9514698ce7f5324219af0de9c069db67a02c8035d",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-settings-configured.png": "db44d455a794a40cbe064e29e7619f3a5f082988c02c0642879168d52e47f979",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-unrelated.png": "206dfe88f331fce2ca57186436982537503414c3a547559438441a52c10f3468",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-recovered.png": "723b985627c533ee0e17bcb80dbaedd5578c2b1a26ea13ab93f69f9f31212bf3",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-short-viewport.png": "eb62451acedcb570c9ba8a262db8f5021ce261991b012e0cd926e0c2222e4ead",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-conflicting-trigger.png": "4306f72258d4c6b3aee7aafbaf9d10ca062a171b7b53e94757c50c06971eda1c",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-settings-unrelated.png": "0f3e424512c259f2ae40fbc543644f5edadc7c468fe0e8de1e75acb4b4331fe9",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-localized.png": "d6718aa26c05039c7ef38c4147729c7e2bda93da70a97b5d91ffbcfb1c1cbc88",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-archive.png": "3c1ebe9691367753bf8fbf34b92518e31fee461bad454b5959cb043ab398227b",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-recovered.png": "1b55cbc16ef08a83e1081cc9dcf2e647ba36ff7b142191819759c6583bc3822d",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-overview.png": "a051c4c349e6d17efaf1f1f0418656d3dddb545d87992b9989742c01865d0734",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-conflict.png": "01124e2faa27ff24ec0d540d6eae8fc65b972a2327a0b7f5b6ad1a7688eab14a",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-checking.png": "c228272e632a9e742dc2df88647bbb679cbf79440d310817cdd9ae27778cfc08",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-short-viewport.png": "44f65729ab81a075ed1d32ed2fe9e8c59f09e1ce09bcbd91b04e275b96b0f8a7",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-invalid.png": "02b0f02381a380467241d66457d5c5d0f8565310e10b5cbdf503468ec75a87eb",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-conflicting-trigger.png": "6c9c4613fd80e2512d41055d0b8902f0f84c435dedfa1d92acbc7cb4c0dfcbfd",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-completion.png": "b5cafa422529feac48f6cb8f7a75b9938292fba7efc463706a9e1aa28d1902b5",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-review.png": "b301ce8c2d8e8bfe89705b00343ca9fce82444754ae0276a5e2f037b0d996925",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-reset.png": "d45681486d4d26ab6305b9b1f31af6bfd7d45cea8d64b784c56df7b08100bf99",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-blocked.png": "0172745d6b006d2804bd2cd5d89b4655f19af975da2ece70ca1bb4c58460870d",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-conflict.png": "266f1b117f787910e8ca89c2d4a7fa7fb0253d8c1fba0789e51b52600fca7e9b",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-settings-reset.png": "013a694a5491178eb2efe9a5c62de8d5d36c18ec1de0ecd296567042fa90d40a",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-settings-conflicting-trigger.png": "4647bb53ac8c176f6cbd3ceee3e1a965c23e1c7a6f388250b8d3f272d6a9cfd2",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-expanded.png": "155354379c80b93ec30d4417cf6448258318a5f6d8a85f7c683fbd2cd6da23d6",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-readonly.png": "d5fd27eb8978dde585be76fd3b96d45c0439006df936fbdc10ef2eaf532e426e",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-custom.png": "d48c60eda792cfa52802be4d4903356ec36cdf242effaa3c5cb8e3480c594da5",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-board.png": "b3a2901ca6350454dd86517c7f257ffe8bc6f9b8ee950b24e192c6f0d07b5296",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-zoom.png": "2caa1f9e540cfc15406a22662a68846861163199c356a84209856901a8e78ced",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-reset.png": "d3bbf41180d8971fdbd4da35db35bac77efb5f7434054f2ca8e1c9fd954655d3",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-saved.png": "d0f9163c32eebac8f6f1c3b1e2ac6ff46db3214e7f2fd2adb9577f95e6cc3fee",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-done.png": "5a28e42b999b62192d42808852d13f2cf4c1f12672570f26d3eab28b4441765f",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-invalid.png": "8c0ce5581c20af2ada2ec5fece45f6592c50bafc2e4cf4473bb5bb27d6424315",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-settings-readonly.png": "ad42e0c770068995be1597d401256bcd5516614f72b39783f8e059153088ac73",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-readonly.png": "1baabbf7f6042ddf5784860cb6c468b0e79b75585216de48d4ac0e58eb2af4a2",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-wait.png": "2c34b84fbfb1edb8b1b0141516090be08421b8ef0e71a463ce5ebc184d59ae68",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-settings-default.png": "e28da268af919d841981e039f1c50a48b101afe23088f9b190ec1c334d681675",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-settings-unrelated.png": "048fb951695a3b5e297e7be891a391305934a4cbc16f3fc2dd3db8af077aaed6",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-offline.png": "d0d4a9336af396cf53d84005eef175a05cd3871394c2eeae16dfb7d53401d003",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-agent.png": "ab74ca02d985ac50a18f6e4aa1db4ed031a6ed603b47c36940ea19dc7599add3",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/phone-advanced.png": "5c07cc4667ef64b2ce0e7888761cc8f9fb9c930f6b6716b1c021c3c7f00d27d8",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-rules.png": "761c2f27c7b8d5430471f249414d11c3936f99315001837554aec4496da86de0",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-settings-readonly.png": "aa08ce9f3291f2e74b7d2915882d7400450c2b1a0c7b020344c03cdb92e72ad3",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-done.png": "e58609c1e6179570f435683c6551a2439850c4e18f6df15d775e1d2c29a8e831",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-advanced.png": "23e3e1bf8c38676fbec6efc4cd2cbefa620e7390017c36ede18cd03df5070591",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-expanded.png": "1817bed304857222db7c5972ac4f6fb282e7a7fa2543446e8f9985834e0aa35e",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-completion.png": "469374dfc8ba883d1909670a854c78ddcfa6f64b9993f02ac2a97148a1da80bf",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/captures/desktop-session.png": "8977a9144c3aa8c2a1767d4656832868ea6f68cf247265365555ff814b54677c",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/remaining-backend-scenarios-race.log": "f9023d3170dec58877db98578007d8a1db0ce9b52fe163be31bc2b1ae04c12a8",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/sqlguard-storeconformance.log": "b247217a3008d2e5014a2f35c05505029917596a279db34bdc1650e729c01316",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/settings-contract-focused-vitest.log": "9a2eb0276a5dcec22ba8b72a191869d464442c010a71008df64c52476ccc519d",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/kandev-run.e2e.E7uWDn0F.log": "af1d9134cf64a331a7ffa776b3a75e2b408fb5ef935d001b553e17727ae0a2de",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/kandev-run.e2e.R1LgQPq3.log": "750f2a4a862b7a7339cdcd40a302a0fe7509e195470fc010ed8988de414054a6",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/go-lint-changed.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    }
  }
]
```

## Resume

```json
{
  "progress": "Implementation and review fixes are committed at 135bcdae76e7ada616600f7cc9a94ff63d3a1b41.",
  "files": "See the declared scenario inputs and the diff against main 4efb6ccd6a16.",
  "evidence": "/root/.cache/kdev-control/runs/pr6088-rebase: hydration-tests-scoped.log (185 tests), hydration-green.log, hydration-chromium-assets, postfix-mobile-chrome-assets, grouped-race*.log, pty-race.log, storeconformance.log and the journey logs.",
  "remaining": "Independent review of the revised editor and integrated journey, including the declared surfaces and pending hosted checks.",
  "next": "Reuse the current source-matched checks and compare the affected rendered states with the approved designs before issuing the remaining scenario receipts."
}
```
