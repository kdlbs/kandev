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
    "apps/backend/internal/orchestrator/ceiling_spawn_binding_test.go",
    "apps/backend/internal/orchestrator/event_handlers_workflow_profile_test.go",
    "apps/backend/internal/orchestrator/event_handlers_test.go",
    "apps/web/e2e/tests/chat/acp-v2-preview.spec.ts",
    "apps/web/e2e/tests/workflow/mobile-workflow-cycle-guardrails.spec.ts",
    "apps/web/e2e/tests/workflow/workflow-agent-switch.spec.ts",
    "apps/web/e2e/tests/workflow/workflow-cycle-guardrails.spec.ts",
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
    "apps/backend/internal/backendapp/sso_upgrade_control_test.go",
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
    "observed": "TestWorkflowJourney/PublicJourney and all regression selectors passed under race with PostgreSQL after differentiating duplicate unchanged hints from failed/in-flight observations. Interleaved continuous and restarted process/verification regressions preserve the reserved evaluation across an ordinary tick and deliver the fresh real result after authority changes with bounded actual reads; charged recovery, transient restart retry, no-new-hint recovery, duplicate wake bounds and prechecked-result survival under exhausted budget remain green. SQL guard, full race store conformance, backend build and changed-file lint all passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6088-fixup2/11-journey-pre-rebase-results.json"
    ],
    "verdict": "pass",
    "resolution": "Full prior attempt preserved in the versioned work order and its archived receipt."
  },
  {
    "id": "journey-1",
    "attempt": 15,
    "revision": "6aa008cf68f6 + dirty worktree; R9 focused verification",
    "digest": "8955275fee203390090e38052e509d088aa1e30e42b7f2ebe5bb45607cac4e44",
    "observed": "Journey and regression selectors passed under race with PostgreSQL; SQL guard, store conformance, focused settings contract (9 tests), desktop E2E (42) and mobile E2E (22) passed; Go lint reported 0 issues. R8 UI captures remained hash-valid; no UI component/layout source changed, and the E2E flows reran.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6088-rebase/11-journey-results-before-refresh.json"
    ],
    "verdict": "pass",
    "resolution": "Full earlier attempt is preserved in 11-journey-results-before-refresh.json and Git revision 66c67180c024."
  },
  {
    "id": "journey-1",
    "attempt": 16,
    "revision": "028f86dd8ff97b8a981365b699b7f3750eb956d2",
    "digest": "a34d50b10ff73ea000ae304dc568ab509fe3afdb94773c1a8ae85740a7cdf81d",
    "observed": "The integrated workflow race selectors passed, with PostgreSQL and full race store conformance. Desktop and phone exercise covered settings save, reload, execution and recovery. The 72 required surfaces were inspected.",
    "verdict": "pass",
    "resolution": "The full preceding attempt is retained in Git and the archived receipt.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6088-fixup2/journey-prior-receipts.json"
    ]
  },
  {
    "id": "journey-1",
    "attempt": 17,
    "revision": "ddc201a33b8a60cd6a2dd413c58c8bba9e674a49 plus tested SSO control-overlay fix",
    "digest": "eb22312c296ba546e3acba22571acf59ad51d632e887fb4fc4e6a1c40f2b21b8",
    "observed": "The integrated workflow race selectors passed, with PostgreSQL and full race store conformance. Desktop and phone exercise covered settings save, reload, execution and recovery. The 72 required surfaces were inspected. The pinned SSO order 03 control compiled and all ten SQLite and PostgreSQL 18 upgrade cells passed.",
    "verdict": "pass",
    "resolution": "Original attempt retained in the pre-rebase Git revision and archived receipt.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6088-fixup2/11-journey-pre-rebase-results.json"
    ]
  },
  {
    "id": "journey-1",
    "attempt": 18,
    "revision": "bd1b74ae289ef96e34c3707825cb2f7616b3a3ab plus tested CI fixture corrections",
    "digest": "dbdb79712fecdcdc24daaac89ee9e10e82258b4e33dd43934265e0f1b89136c3",
    "command": "Targeted Playwright Chromium and mobile-chrome with verified local build reuse, focused Vitest, typecheck and lint; reviewed current rendered states. Go race selectors, SQL guard and full PostgreSQL race store conformance. Pinned order 03 TestSSOUpgradeCompatibility and report verification. Current scoped Go race selectors and changed-file lint. Current public docs, focused frontend, typecheck and desktop/phone Playwright.",
    "observed": "The integrated workflow race selectors passed, with PostgreSQL and full race store conformance. Desktop and phone exercise covered settings save, reload, execution and recovery. The 72 required surfaces were inspected. The pinned SSO order 03 control compiled and all ten SQLite and PostgreSQL 18 upgrade cells passed. Rechecked manual workflow moves and retained-session compatibility after the rebase.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6088-rebase/hydration-tests-scoped.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/hydration-types.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/hydration-lint.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-chromium.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-mobile-chrome.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/postfix-mobile-chrome.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/journey-chromium.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/journey-mobile-chrome.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race-remaining.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-race.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/storeconformance.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/sqlguard.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-lint.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/clean-sso-03/matrix.jsonl",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/clean-sso-03/checker.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/changed-go-lint.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/route-green.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/final-go-lint.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/second-public-docs.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/second-web-tests.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/second-web-types.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/second-chromium.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/second-mobile-chrome.log"
    ],
    "verdict": "pass",
    "resolution": "Rechecked changed integration boundaries after both upstream updates. Prior evidence is retained for unchanged surfaces and contracts.",
    "review": {
      "desktop/review": {
        "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-review.png",
        "simplicity_verdict": "pass",
        "simplicity": "The selected review conversation shows its current verification status.",
        "visual_verdict": "pass",
        "visual": "Expected and observed proof are visible near the review status."
      },
      "desktop/wait": {
        "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-wait.png",
        "simplicity_verdict": "pass",
        "simplicity": "The waiting status names the check requirement and offers recovery.",
        "visual_verdict": "pass",
        "visual": "The conversation and status actions remain separate."
      },
      "desktop/done": {
        "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-done.png",
        "simplicity_verdict": "pass",
        "simplicity": "The conversation reports that the expected checks passed.",
        "visual_verdict": "pass",
        "visual": "Status and observed evidence appear together at the top."
      },
      "phone/review": {
        "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-review.png",
        "simplicity_verdict": "pass",
        "simplicity": "The selected review conversation shows its current verification status.",
        "visual_verdict": "pass",
        "visual": "Expected and observed proof are visible near the review status."
      },
      "phone/wait": {
        "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-wait.png",
        "simplicity_verdict": "pass",
        "simplicity": "The waiting status names the check requirement and offers recovery.",
        "visual_verdict": "pass",
        "visual": "The conversation and status actions remain separate."
      },
      "phone/done": {
        "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-done.png",
        "simplicity_verdict": "pass",
        "simplicity": "The conversation reports that the expected checks passed.",
        "visual_verdict": "pass",
        "visual": "Status and observed evidence appear together at the top."
      },
      "desktop/settings-default": {
        "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-settings-default.png",
        "simplicity_verdict": "pass",
        "simplicity": "The untouched manual workflow opens without an unsaved-changes prompt.",
        "visual_verdict": "pass",
        "visual": "The step and its local completion sentence are visible."
      },
      "desktop/settings-configured": {
        "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-settings-configured.png",
        "simplicity_verdict": "pass",
        "simplicity": "The persisted policy reads as a ready PR with required checks.",
        "visual_verdict": "pass",
        "visual": "The rule itself is framed with its destination."
      },
      "desktop/settings-validation": {
        "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-settings-validation.png",
        "simplicity_verdict": "pass",
        "simplicity": "The conflicting closed-PR move has an inline recovery instruction.",
        "visual_verdict": "pass",
        "visual": "The full validation row fits the viewport."
      },
      "desktop/settings-readonly": {
        "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-settings-readonly.png",
        "simplicity_verdict": "pass",
        "simplicity": "The synchronized step shows inspection-only controls.",
        "visual_verdict": "pass",
        "visual": "The loaded prompt remains readable above the disabled rule."
      },
      "desktop/settings-reset": {
        "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-settings-reset.png",
        "simplicity_verdict": "pass",
        "simplicity": "The settings card shows the local completion phrase after Reset.",
        "visual_verdict": "pass",
        "visual": "The edited rule is visible at the time of the reset."
      },
      "phone/settings-default": {
        "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-settings-default.png",
        "simplicity_verdict": "pass",
        "simplicity": "The untouched manual workflow opens without an unsaved-changes prompt.",
        "visual_verdict": "pass",
        "visual": "The step and its local completion sentence are visible."
      },
      "phone/settings-configured": {
        "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-settings-configured.png",
        "simplicity_verdict": "pass",
        "simplicity": "The persisted policy reads as a ready PR with required checks.",
        "visual_verdict": "pass",
        "visual": "The rule itself is framed with its destination."
      },
      "phone/settings-validation": {
        "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-settings-validation.png",
        "simplicity_verdict": "pass",
        "simplicity": "The conflicting closed-PR move has an inline recovery instruction.",
        "visual_verdict": "pass",
        "visual": "The full validation row fits the viewport."
      },
      "phone/settings-readonly": {
        "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-settings-readonly.png",
        "simplicity_verdict": "pass",
        "simplicity": "The synchronized step shows inspection-only controls.",
        "visual_verdict": "pass",
        "visual": "The loaded prompt remains readable above the disabled rule."
      },
      "phone/settings-reset": {
        "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-settings-reset.png",
        "simplicity_verdict": "pass",
        "simplicity": "The settings card shows the local completion phrase after Reset.",
        "visual_verdict": "pass",
        "visual": "The edited rule is visible at the time of the reset."
      },
      "phone/settings-unrelated": {
        "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-settings-unrelated.png",
        "simplicity_verdict": "pass",
        "simplicity": "Access settings open independently of the PR policy.",
        "visual_verdict": "pass",
        "visual": "The Board and access group is framed with its controls."
      },
      "phone/settings-conflicting-trigger": {
        "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-settings-conflicting-trigger.png",
        "simplicity_verdict": "pass",
        "simplicity": "The inline warning names the incompatible turn-start rule.",
        "visual_verdict": "pass",
        "visual": "The full warning is visible beside its affected rules."
      },
      "desktop/settings-unrelated": {
        "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-settings-unrelated.png",
        "simplicity_verdict": "pass",
        "simplicity": "Access settings open independently of the PR policy.",
        "visual_verdict": "pass",
        "visual": "The Board and access group is framed with its controls."
      },
      "desktop/settings-conflicting-trigger": {
        "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-settings-conflicting-trigger.png",
        "simplicity_verdict": "pass",
        "simplicity": "The inline warning names the incompatible turn-start rule.",
        "visual_verdict": "pass",
        "visual": "The full warning is visible beside its affected rules."
      },
      "desktop/default": {
        "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-default.png",
        "simplicity_verdict": "pass",
        "simplicity": "Manual start and the default agent can be read without opening settings.",
        "visual_verdict": "pass",
        "visual": "The idle editor shows the sentence controls without the unsaved footer."
      },
      "desktop/expanded": {
        "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-expanded.png",
        "simplicity_verdict": "pass",
        "simplicity": "The one Step settings control reveals the five existing groups.",
        "visual_verdict": "pass",
        "visual": "The group headings are separated and fit the editor width."
      },
      "desktop/invalid": {
        "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-invalid.png",
        "simplicity_verdict": "pass",
        "simplicity": "The closed-PR move shows a local conflict with the ready-PR rule.",
        "visual_verdict": "pass",
        "visual": "The validation message is framed inside the viewport."
      },
      "desktop/saved": {
        "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-saved.png",
        "simplicity_verdict": "pass",
        "simplicity": "The saved rule remains selected after a reload and API readback.",
        "visual_verdict": "pass",
        "visual": "The loaded prompt and persisted completion phrase are visible."
      },
      "desktop/readonly": {
        "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-readonly.png",
        "simplicity_verdict": "pass",
        "simplicity": "The synchronized step can be inspected with editing disabled.",
        "visual_verdict": "pass",
        "visual": "The disabled controls remain legible as a group."
      },
      "desktop/reset": {
        "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-reset.png",
        "simplicity_verdict": "pass",
        "simplicity": "Reset restores the local completion phrase in the editor.",
        "visual_verdict": "pass",
        "visual": "The local edit state and explicit save action are separate."
      },
      "phone/default": {
        "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-default.png",
        "simplicity_verdict": "pass",
        "simplicity": "Manual start and the default agent can be read without opening settings.",
        "visual_verdict": "pass",
        "visual": "The idle editor shows the sentence controls without the unsaved footer."
      },
      "phone/expanded": {
        "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-expanded.png",
        "simplicity_verdict": "pass",
        "simplicity": "The one Step settings control reveals the five existing groups.",
        "visual_verdict": "pass",
        "visual": "The group headings are separated and fit the editor width."
      },
      "phone/invalid": {
        "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-invalid.png",
        "simplicity_verdict": "pass",
        "simplicity": "The closed-PR move shows a local conflict with the ready-PR rule.",
        "visual_verdict": "pass",
        "visual": "The validation message is framed inside the viewport."
      },
      "phone/saved": {
        "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-saved.png",
        "simplicity_verdict": "pass",
        "simplicity": "The saved rule remains selected after a reload and API readback.",
        "visual_verdict": "pass",
        "visual": "The loaded prompt and persisted completion phrase are visible."
      },
      "phone/readonly": {
        "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-readonly.png",
        "simplicity_verdict": "pass",
        "simplicity": "The synchronized step can be inspected with editing disabled.",
        "visual_verdict": "pass",
        "visual": "The disabled controls remain legible as a group."
      },
      "phone/reset": {
        "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-reset.png",
        "simplicity_verdict": "pass",
        "simplicity": "Reset restores the local completion phrase in the editor.",
        "visual_verdict": "pass",
        "visual": "The local edit state and explicit save action are separate."
      },
      "phone/unrelated": {
        "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-unrelated.png",
        "simplicity_verdict": "pass",
        "simplicity": "A manual step can be inspected without entering PR settings.",
        "visual_verdict": "pass",
        "visual": "The manual move sentence is shown in its disabled state."
      },
      "phone/conflicting-trigger": {
        "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-conflicting-trigger.png",
        "simplicity_verdict": "pass",
        "simplicity": "The turn-start rule is identified as the conflict.",
        "visual_verdict": "pass",
        "visual": "The incompatible rule and its inline warning are visible."
      },
      "desktop/unrelated": {
        "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-unrelated.png",
        "simplicity_verdict": "pass",
        "simplicity": "A manual step can be inspected without entering PR settings.",
        "visual_verdict": "pass",
        "visual": "The manual move sentence is shown in its disabled state."
      },
      "desktop/conflicting-trigger": {
        "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-conflicting-trigger.png",
        "simplicity_verdict": "pass",
        "simplicity": "The turn-start rule is identified as the conflict.",
        "visual_verdict": "pass",
        "visual": "The incompatible rule and its inline warning are visible."
      },
      "desktop/overview": {
        "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-overview.png",
        "simplicity_verdict": "pass",
        "simplicity": "Start, instructions, completion and destination form one readable sequence.",
        "visual_verdict": "pass",
        "visual": "The selected step and its sentence controls retain their hierarchy."
      },
      "desktop/completion": {
        "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-completion.png",
        "simplicity_verdict": "pass",
        "simplicity": "The active completion preset and custom entry share a single chooser.",
        "visual_verdict": "pass",
        "visual": "The selected preset is highlighted among the sentence choices."
      },
      "desktop/custom": {
        "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-custom.png",
        "simplicity_verdict": "pass",
        "simplicity": "The PR state and three evidence choices are grouped in one disclosure.",
        "visual_verdict": "pass",
        "visual": "The selection, independent checkboxes, Reset and Done are readable."
      },
      "phone/overview": {
        "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-overview.png",
        "simplicity_verdict": "pass",
        "simplicity": "Start, instructions, completion and destination form one readable sequence.",
        "visual_verdict": "pass",
        "visual": "The selected step and its sentence controls retain their hierarchy."
      },
      "phone/completion": {
        "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-completion.png",
        "simplicity_verdict": "pass",
        "simplicity": "The active completion preset and custom entry share a single chooser.",
        "visual_verdict": "pass",
        "visual": "The selected preset is highlighted among the sentence choices."
      },
      "phone/custom": {
        "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-custom.png",
        "simplicity_verdict": "pass",
        "simplicity": "The PR state and three evidence choices are grouped in one disclosure.",
        "visual_verdict": "pass",
        "visual": "The selection, independent checkboxes, Reset and Done are readable."
      },
      "desktop/blocked": {
        "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-blocked.png",
        "simplicity_verdict": "pass",
        "simplicity": "Expected and observed evidence explain the blocker beside its recovery actions.",
        "visual_verdict": "pass",
        "visual": "The action row and evidence appear above the conversation."
      },
      "desktop/offline": {
        "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-offline.png",
        "simplicity_verdict": "pass",
        "simplicity": "The offline message tells the user to reconnect.",
        "visual_verdict": "pass",
        "visual": "Recovery feedback sits with its status and actions."
      },
      "desktop/checking": {
        "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-checking.png",
        "simplicity_verdict": "pass",
        "simplicity": "A checking message replaces the retry decision while the request runs.",
        "visual_verdict": "pass",
        "visual": "The status and expected/observed rows share one region."
      },
      "desktop/recovered": {
        "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-recovered.png",
        "simplicity_verdict": "pass",
        "simplicity": "The recovery row confirms the checks passed after retry.",
        "visual_verdict": "pass",
        "visual": "The PR link accompanies the confirmed result."
      },
      "phone/blocked": {
        "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-blocked.png",
        "simplicity_verdict": "pass",
        "simplicity": "Expected and observed evidence explain the blocker beside its recovery actions.",
        "visual_verdict": "pass",
        "visual": "The action row and evidence appear above the conversation."
      },
      "phone/offline": {
        "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-offline.png",
        "simplicity_verdict": "pass",
        "simplicity": "The offline message tells the user to reconnect.",
        "visual_verdict": "pass",
        "visual": "Recovery feedback sits with its status and actions."
      },
      "phone/checking": {
        "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-checking.png",
        "simplicity_verdict": "pass",
        "simplicity": "A checking message replaces the retry decision while the request runs.",
        "visual_verdict": "pass",
        "visual": "The status and expected/observed rows share one region."
      },
      "phone/recovered": {
        "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-recovered.png",
        "simplicity_verdict": "pass",
        "simplicity": "The recovery row confirms the checks passed after retry.",
        "visual_verdict": "pass",
        "visual": "The PR link accompanies the confirmed result."
      },
      "desktop/agent": {
        "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-agent.png",
        "simplicity_verdict": "pass",
        "simplicity": "The agent chooser groups session routing and agent profiles.",
        "visual_verdict": "pass",
        "visual": "The search and current selection share a single chooser."
      },
      "desktop/session": {
        "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-session.png",
        "simplicity_verdict": "pass",
        "simplicity": "Agent and conversation settings are available within a single group.",
        "visual_verdict": "pass",
        "visual": "The plan mode, reset and override options have their own labels."
      },
      "desktop/exit": {
        "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-exit.png",
        "simplicity_verdict": "pass",
        "simplicity": "Transition settings are available through the completion disclosure.",
        "visual_verdict": "pass",
        "visual": "Trigger labels remain associated with their selectors."
      },
      "desktop/advanced": {
        "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-advanced.png",
        "simplicity_verdict": "pass",
        "simplicity": "Only the capacity group is open.",
        "visual_verdict": "pass",
        "visual": "The WIP limit and pull source appear together."
      },
      "desktop/board": {
        "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-board.png",
        "simplicity_verdict": "pass",
        "simplicity": "Board settings expose the start, manual move and command-panel choices together.",
        "visual_verdict": "pass",
        "visual": "The labeled controls line up under their group."
      },
      "desktop/archive": {
        "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-archive.png",
        "simplicity_verdict": "pass",
        "simplicity": "Hold and auto-archive are grouped under the selected disclosure.",
        "visual_verdict": "pass",
        "visual": "The disclosure and checkboxes remain aligned."
      },
      "phone/agent": {
        "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-agent.png",
        "simplicity_verdict": "pass",
        "simplicity": "The agent chooser groups session routing and agent profiles.",
        "visual_verdict": "pass",
        "visual": "The search and current selection share a single chooser."
      },
      "phone/session": {
        "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-session.png",
        "simplicity_verdict": "pass",
        "simplicity": "Agent and conversation settings are available within a single group.",
        "visual_verdict": "pass",
        "visual": "The plan mode, reset and override options have their own labels."
      },
      "phone/exit": {
        "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-exit.png",
        "simplicity_verdict": "pass",
        "simplicity": "Transition settings are available through the completion disclosure.",
        "visual_verdict": "pass",
        "visual": "Trigger labels remain associated with their selectors."
      },
      "phone/advanced": {
        "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-advanced.png",
        "simplicity_verdict": "pass",
        "simplicity": "Only the capacity group is open.",
        "visual_verdict": "pass",
        "visual": "The WIP limit and pull source appear together."
      },
      "phone/board": {
        "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-board.png",
        "simplicity_verdict": "pass",
        "simplicity": "Board settings expose the start, manual move and command-panel choices together.",
        "visual_verdict": "pass",
        "visual": "The labeled controls line up under their group."
      },
      "phone/archive": {
        "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-archive.png",
        "simplicity_verdict": "pass",
        "simplicity": "Hold and auto-archive are grouped under the selected disclosure.",
        "visual_verdict": "pass",
        "visual": "The disclosure and checkboxes remain aligned."
      },
      "desktop/rules": {
        "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-rules.png",
        "simplicity_verdict": "pass",
        "simplicity": "Separate rules expose their triggers and destinations and the add action.",
        "visual_verdict": "pass",
        "visual": "Each rule occupies its own row or wrapped group."
      },
      "desktop/conflict": {
        "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-conflict.png",
        "simplicity_verdict": "pass",
        "simplicity": "The warning names the closed-PR conflict and how to repair it.",
        "visual_verdict": "pass",
        "visual": "The warning is adjacent to the offending rules."
      },
      "phone/rules": {
        "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-rules.png",
        "simplicity_verdict": "pass",
        "simplicity": "Separate rules expose their triggers and destinations and the add action.",
        "visual_verdict": "pass",
        "visual": "Each rule occupies its own row or wrapped group."
      },
      "phone/conflict": {
        "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-conflict.png",
        "simplicity_verdict": "pass",
        "simplicity": "The warning names the closed-PR conflict and how to repair it.",
        "visual_verdict": "pass",
        "visual": "The warning is adjacent to the offending rules."
      },
      "desktop/localized": {
        "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-localized.png",
        "simplicity_verdict": "pass",
        "simplicity": "The pseudo-localized sentence keeps the settings hierarchy.",
        "visual_verdict": "pass",
        "visual": "Longer phrases fit the available width."
      },
      "desktop/zoom": {
        "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-zoom.png",
        "simplicity_verdict": "pass",
        "simplicity": "The narrowed view retains selectable completion choices.",
        "visual_verdict": "pass",
        "visual": "The sheet keeps the selected preset visible at reduced width."
      },
      "desktop/short-viewport": {
        "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-short-viewport.png",
        "simplicity_verdict": "pass",
        "simplicity": "The completion chooser keeps its final custom choice reachable.",
        "visual_verdict": "pass",
        "visual": "The shortened viewport contains the active menu or sheet."
      },
      "phone/localized": {
        "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-localized.png",
        "simplicity_verdict": "pass",
        "simplicity": "The pseudo-localized sentence keeps the settings hierarchy.",
        "visual_verdict": "pass",
        "visual": "Longer phrases fit the available width."
      },
      "phone/zoom": {
        "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-zoom.png",
        "simplicity_verdict": "pass",
        "simplicity": "The narrowed view retains selectable completion choices.",
        "visual_verdict": "pass",
        "visual": "The sheet keeps the selected preset visible at reduced width."
      },
      "phone/short-viewport": {
        "capture": "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-short-viewport.png",
        "simplicity_verdict": "pass",
        "simplicity": "The completion chooser keeps its final custom choice reachable.",
        "visual_verdict": "pass",
        "visual": "The shortened viewport contains the active menu or sheet."
      }
    },
    "sha256": {
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race-remaining.log": "b667a4940cacb414088624b19394757fe22d29878ef8bd910d23d602d9feff26",
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race.log": "98fb9a0cc4b137b805d761a9c05ba47cb65800025ced8797b7b469d936c91eff",
      "/root/.cache/kdev-control/runs/pr6088-rebase/hydration-lint.log": "1564485b02fc492c53a2588b81cf507ec4eccbda36b2519b178a43dfa3013c1b",
      "/root/.cache/kdev-control/runs/pr6088-rebase/hydration-tests-scoped.log": "f059ef8f6945cd0392da3e948a544233d8a7d62df93df33c752348d61a66d663",
      "/root/.cache/kdev-control/runs/pr6088-rebase/hydration-types.log": "6803ff884b3349d26d03c719ed2316ad4a77cdae736499c7e02f8d6e0fca0b5f",
      "/root/.cache/kdev-control/runs/pr6088-rebase/journey-chromium.log": "3d7c9c7d7351fb3ae35caf9b4d8e81d25a1f9d87aa40038c4963d51baf8bf8a2",
      "/root/.cache/kdev-control/runs/pr6088-rebase/journey-mobile-chrome.log": "b92ca34be6275977b86d04446543295f9b3f188350a7bd0c7cd376efa86385bd",
      "/root/.cache/kdev-control/runs/pr6088-rebase/postfix-mobile-chrome.log": "686e646d5e205f5c40270c653edc95f2e0fe225c563e4f322349f9907d3c88cc",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-race.log": "b860546bc2e880ec396ed74eb562aaa9210f613e080a020d16e7bf7f4c86947a",
      "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-advanced.png": "7317835fc08d868acc69e7aa20a3e5a51476c91041bbabb6a492856bc69e16c8",
      "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-agent.png": "3176214085ff3001b77f31aa4f462e72964a2e8d7ea328920b6c29d25010b82e",
      "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-archive.png": "e019d040a8e243849d6701a9b9961b6fa6c096f1d94ce594d3000e3772e085c1",
      "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-blocked.png": "be6ce608e28a2fa828b437f5a1f9370ecbcedd8d74769d6523fe0127d4c3b61c",
      "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-board.png": "f35ed4ec06d08680296a2c580f508f856b449024c3d50c2ab35f8c3e5de2d9e1",
      "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-checking.png": "e928aa3d9bdebce3789182197ce6589fae215b9def3267e5827ebb4001740a7e",
      "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-completion.png": "f7705d8949006b904c52c2e2b83eada1ada7a198a2f7a5bae35440256e185df1",
      "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-conflict.png": "113323354dc6327e650440cf2f1b696009ffdb4c600fd21480d0e937cca13b0b",
      "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-conflicting-trigger.png": "38352f97e0269457da0ac4233a3fb038e32a8d27a00aa79f3a3c3f1fdc652ab7",
      "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-custom.png": "930d1c005c7e618a3396d2293f0f1a6df4ef60f98c2c99a6201c1571c2cc6cea",
      "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-default.png": "178badabd8a4d131d86d5574f4b4b66d34bc30b36a80e7096dde50fea2268396",
      "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-done.png": "714be4cda14269c1bdaa5161adc8c3e0feafc8370798ba25106ef2b679587486",
      "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-exit.png": "c77b54b57a854d17467669f97acd11266e9903990c4b2952f35a50f7512379f6",
      "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-expanded.png": "8089308db174b650f57293e5fd6f675570f28c0416300852762f5ab70953a16f",
      "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-invalid.png": "5a5d089cd1c4c430bfa9647c9f060d1d87f2efc7a218fd3cdf6bb8c0b83d0131",
      "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-localized.png": "2e6a7d25ae96cd2008e6f94f4eb128c152bfe3a5e17db7d8b830c3b7674724a7",
      "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-offline.png": "4c6be3171ac9cbfd1031d7521bd540ac6a9eaee947c947735ef59f0f852d8798",
      "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-overview.png": "25198d9cfd08e03a5d4cec00aeb1932b653d1d47064c4ecc8c402e66e1999684",
      "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-readonly.png": "6729b4aaa21692b6383b6f5b83f63e359716a6d38da9f0f30f7df885c51c3419",
      "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-recovered.png": "17eadc2b870b4a76f0b2fb51c1e56d5c4d8fb81d3f92c83549cd199f082c3b91",
      "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-reset.png": "9cbade138a746a53c7d44044c02d341913267f40d69cae4eb49e2086e08fea43",
      "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-review.png": "f063a8964cd3d9e800be21ddd0b2716ad1d932f774077dfcec2bf638eb648281",
      "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-rules.png": "066d5c31f1e86e81364bd9e3bb784ac9f604d554190cc55811b90b6c336d41e7",
      "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-saved.png": "025ec31872a797c9b0a0da674920b960e6d230a9351f060d4ca04e3a799a65f2",
      "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-session.png": "756c2b7ac344353e701782e75fa4f47a6bd92da131553aea5a6af8ecfbdeb1b0",
      "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-settings-configured.png": "38115272153b321598f40bf27a71ba008eb2be9b33d16e8d9082040c791afbe2",
      "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-settings-conflicting-trigger.png": "38352f97e0269457da0ac4233a3fb038e32a8d27a00aa79f3a3c3f1fdc652ab7",
      "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-settings-default.png": "8c694d819ad8002142857cd7f352e8e59f83e23e7306dfb03a35b3ed05b1402e",
      "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-settings-readonly.png": "6729b4aaa21692b6383b6f5b83f63e359716a6d38da9f0f30f7df885c51c3419",
      "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-settings-reset.png": "a34e1d742afdfafe7c9eb8917a139ec6ade3e1013c982e0a7411e9a97576a113",
      "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-settings-unrelated.png": "446f3020e00f351d38262547ed38ac38aa4104fa831a18c4296787f45055a75b",
      "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-settings-validation.png": "113323354dc6327e650440cf2f1b696009ffdb4c600fd21480d0e937cca13b0b",
      "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-short-viewport.png": "04268c0aa0ce61659d03eed37ab83bcab42bd82e185361ae844d10beb4aee9ce",
      "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-unrelated.png": "d6c327387a745bb0449845d2cb8d031ea87bbf98521a16290ce94a061ed56093",
      "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-wait.png": "45451920b2d6f8ee3e552301dd4e867fa9c73f7e531c6d0887e1a01925dcd33b",
      "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-zoom.png": "310753768920d974482556ae0574feb9f0fa26692c0f2f7c49fc5881394c6591",
      "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-advanced.png": "fa2807728ebcee5fffa2da0f4454b66c09c2d523fc67d90ce299638d4e91b33d",
      "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-agent.png": "fd14f49668a052f11003f599628ef615509b9521e735a10a752483a5c590d6d4",
      "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-archive.png": "fd0748c78555466cd39a2f87d26af7649548cf6cc4088fb2c680ed95ef8b5246",
      "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-blocked.png": "3401ea5d4301d5ba534ed5ea5eb0d3220318712ed381e00cd6dd68121f749265",
      "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-board.png": "8f1404e355441a9142a32eed2e0ce0f40a034044ad0a65134582d12963b947bd",
      "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-checking.png": "75438167fb138736367351666fcd5c9fcba9a3729d2fb4435b6b5e7bd6d981e2",
      "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-completion.png": "b5cafa422529feac48f6cb8f7a75b9938292fba7efc463706a9e1aa28d1902b5",
      "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-conflict.png": "970bcceb6bf85d633baf3b8b3812def75f722759e72f1bbdc48f3ba0e3557b9c",
      "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-conflicting-trigger.png": "4306f72258d4c6b3aee7aafbaf9d10ca062a171b7b53e94757c50c06971eda1c",
      "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-custom.png": "af9d5061fdb577d98cb9658929ad6878b5f7415ae310dbd7df105d3c2b6be3f9",
      "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-default.png": "b54da1e5f3b02ce8862b65523d4af789f55fe91ae2c0948b85545dc8e8a248c0",
      "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-done.png": "5c38b1f8c3de0d14c3baf8dc0a2f509fb0f98c0065c88dabfe112178dbab3b6b",
      "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-exit.png": "a95d01046d6eb3e948b4f667f8d730fafa317ea345da8b902948eb3450870ab8",
      "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-expanded.png": "a21ce207b95a20de5ea6dfbb42d3192304b6088e2d9c8cd6378afd0d35e32471",
      "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-invalid.png": "99b72cd3eb6b261c4b4c0d83c727f1ec9acac4e18ca57fb53e47a757a2a10d0b",
      "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-localized.png": "b97d9f11727f6f59d45677d629e6adeb18e68684ea07b307401c06465cf29f8a",
      "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-offline.png": "cd16b2059898042735109e0dc9b392174cd4f461853cbb038f5322a7ad203b72",
      "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-overview.png": "14a117bbe070c8653a25583874f4297121c5fc091b64e9e3852470fc754b5d25",
      "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-readonly.png": "1baabbf7f6042ddf5784860cb6c468b0e79b75585216de48d4ac0e58eb2af4a2",
      "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-recovered.png": "2df3f92396945d7a309ea06317229322f4e38fe2bd1ed67c66c0f8d0744abff5",
      "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-reset.png": "64c46887bf8777b4a6a4551d3d7489662215fa92734d2139e55e3826fc2980f0",
      "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-review.png": "04dca6970182478f0b083ec5293b604ee53cebda2c7f9217994d9b9edcd9ceb8",
      "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-rules.png": "da70107590d28857695eb5d83c37fa9a4337a162bc4cc44cc8e57266f63bf259",
      "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-saved.png": "b875b204ff2973f056e83888f2f835029ed176638de72198807789879319cdbc",
      "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-session.png": "a54ef12577c339a1b9e70cd19eeada70d85c1e3a7a14a6b64aff24401662712f",
      "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-settings-configured.png": "76f70e31e072c0135a3e25634a7b8d936fd1e9c5b9a43f14b613980bbfd60738",
      "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-settings-conflicting-trigger.png": "06961242bcfea6cd3c9826f09fe194636df8bb3bdd19d462b5caa0cd20454fed",
      "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-settings-default.png": "b54da1e5f3b02ce8862b65523d4af789f55fe91ae2c0948b85545dc8e8a248c0",
      "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-settings-readonly.png": "1baabbf7f6042ddf5784860cb6c468b0e79b75585216de48d4ac0e58eb2af4a2",
      "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-settings-reset.png": "d45681486d4d26ab6305b9b1f31af6bfd7d45cea8d64b784c56df7b08100bf99",
      "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-settings-unrelated.png": "5a2632002888f7b002d0b96a4bdf6f297b9dc2419146b0b8b7da6615830dde4c",
      "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-settings-validation.png": "e1f42484ebc753a3274591dc28bc0544e094f64bb381cab926dd71ceb08e59d2",
      "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-short-viewport.png": "be8a3e739f60582e644208322db715a0c438869646ae2614af0e27ccac50a4ab",
      "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-unrelated.png": "b54da1e5f3b02ce8862b65523d4af789f55fe91ae2c0948b85545dc8e8a248c0",
      "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-wait.png": "82a693873d7c2a63afe2772a9681e0c9a0b096577da8653a5ce0c5d7262de4eb",
      "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-zoom.png": "2caa1f9e540cfc15406a22662a68846861163199c356a84209856901a8e78ced",
      "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-chromium.log": "4d9329d89cda542433e6c7a99d9118fbb3424efb22d5ec6e107475855b733721",
      "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-mobile-chrome.log": "f11b6a29a7eca9401fc370cf3fea2b6474c317c4890be65f9ed62e65df19a69d",
      "/root/.cache/kdev-control/runs/pr6088-rebase/sqlguard.log": "e8e641060b3beb85b6d9cd20dd427652d8bf27caf9be9b3a97d0711ce92eb399",
      "/root/.cache/kdev-control/runs/pr6088-rebase/storeconformance.log": "303cffdc13cf54462deabf90e511413931210323f853a736d925d4540e71af71",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/clean-sso-03/matrix.jsonl": "cf8f8bc9e8a5c405c0b2f0b7080e4af38145805fe495a009a8e863ea43b14822",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/clean-sso-03/checker.log": "9dbdfdd60a86c12c62b160c500e3e034ed998b9a3a60ab783ff62a77c1b908cc",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/changed-go-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/route-green.log": "3030ad5f0363fc171efbd86c3dac869ad40031816b74268b32232a7088673de0",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/final-go-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/second-public-docs.log": "ced9fe1bbd2692ad89ac17af81003d94a645fda32d01040f4e27df119ae9b968",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/second-web-tests.log": "7c2cbcd94a692a4082ba1a3136ee5208149eedec26e34b87f78c9877ce37d01a",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/second-web-types.log": "6803ff884b3349d26d03c719ed2316ad4a77cdae736499c7e02f8d6e0fca0b5f",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/second-chromium.log": "efee380c2d15a0fc44665eb8c098c896501f90c7dd72c0723ececa84f23c8e84",
      "/root/.cache/kdev-control/runs/pr6088-fixup2/second-mobile-chrome.log": "bbdc9be2a6bd3fe07a0e7c84ac1aa8e92661850a9d984cea10db26d7c844c2f6"
    }
  }
]
```
