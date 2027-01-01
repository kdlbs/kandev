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

[Implementation guide and 11 paired states](editor-guide.md) · [Desktop](https://github.com/kdlbs/kandev/blob/c36d238eebc3529376c69b25e9b1c3235098e701/docs/plans/workflow-completion/references/overview-desktop.png) · [Phone](https://github.com/kdlbs/kandev/blob/c36d238eebc3529376c69b25e9b1c3235098e701/docs/plans/workflow-completion/references/overview-phone.png)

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
    "apps/backend/config/workflows/architecture.yml",
    "apps/backend/config/workflows/plan-and-build.yml",
    "apps/backend/config/workflows/feature-dev.yml",
    "apps/backend/config/workflows/pr-review.yml",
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
    "apps/backend/internal/agent/runtime/lifecycle/manager_events.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_interaction_runtime_config_catalog_correlation_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_candidate_schema_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_comparison_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_control_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_order03_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_order04_test.go",
    "apps/backend/internal/backendapp/sso_upgrade_order05_test.go",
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
   "/root/.cache/kdev-control/runs/pr6088-fixup3/11-journey-pre-rebase-results.json"
  ],
  "verdict": "pass",
  "resolution": "See prior Git revision."
 },
 {
  "id": "journey-1",
  "attempt": 2,
  "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + dirty worktree; lint-only refactor inputs",
  "digest": "2aada1fb339371a0680bfe60d8a6c22656d9d324d9d0d6d293d0ed0b35249718",
  "observed": "After the lint-only refactor of shared workflow code, the PostgreSQL-e",
  "evidence": [
   "/root/.cache/kdev-control/runs/pr6088-fixup3/11-journey-pre-rebase-results.json"
  ],
  "verdict": "pass",
  "resolution": "See prior Git revision."
 },
 {
  "id": "journey-1",
  "attempt": 3,
  "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + dirty worktree; changelog declaration refresh",
  "digest": "8dc1552d757dd2a050b81454a3fb9a39c51f585bffc4027dfe90474c03317723",
  "observed": "Only the release highlight input was added; code and frontend were unc",
  "evidence": [
   "/root/.cache/kdev-control/runs/pr6088-fixup3/11-journey-pre-rebase-results.json"
  ],
  "verdict": "pass",
  "resolution": "See prior Git revision."
 },
 {
  "id": "journey-1",
  "attempt": 4,
  "revision": "302488ec8452fd69552f4a8371ce4420ef1eb28e + PR #6088 review correction worktree; digest binds declared order inputs",
  "digest": "936894ac913e4057e581c5a689cf6ec40045f60833737d57baedb8e7f8fafff5",
  "observed": "TestWorkflowJourney/TestWorkflowPublicJourney and the review regressio",
  "evidence": [
   "/root/.cache/kdev-control/runs/pr6088-fixup3/11-journey-pre-rebase-results.json"
  ],
  "verdict": "pass",
  "resolution": "See prior Git revision."
 },
 {
  "id": "journey-1",
  "attempt": 5,
  "revision": "95da7284f085939c0bef952fe1e8cdd8b8ecfe26 + PR #6088 review correction worktree; digest binds declared order inputs",
  "digest": "64d44b99724508367771a3c941860e466b4ef8a6fa34fa9e5a924954e96fbf85",
  "observed": "PostgreSQL-enabled TestWorkflowJourney/TestWorkflowPublicJourney and r",
  "evidence": [
   "/root/.cache/kdev-control/runs/pr6088-fixup3/11-journey-pre-rebase-results.json"
  ],
  "verdict": "pass",
  "resolution": "See prior Git revision."
 },
 {
  "id": "journey-1",
  "attempt": 6,
  "revision": "95da7284f085939c0bef952fe1e8cdd8b8ecfe26 + PR #6088 review correction worktree; digest binds declared order inputs",
  "digest": "c5f3e8f325ebeeba2be63bbc84d822507f6fba5b55465654e00a92f0d02a04ad",
  "observed": "After the lint-feedback helper refactor, PostgreSQL-enabled TestWorkfl",
  "evidence": [
   "/root/.cache/kdev-control/runs/pr6088-fixup3/11-journey-pre-rebase-results.json"
  ],
  "verdict": "pass",
  "resolution": "See prior Git revision."
 },
 {
  "id": "journey-1",
  "attempt": 7,
  "revision": "6719951ac2e4a916f2eb515fc600fad593cc9bb7 + PR #6088 review correction worktree; digest binds declared order inputs",
  "digest": "0b06d0861ed85a5a0fb6f88bb3caad3422ba7fdcf5743d99f87156c31f231ddd",
  "observed": "TestWorkflowJourney/PublicJourney and all regression selectors passed ",
  "evidence": [
   "/root/.cache/kdev-control/runs/pr6088-fixup3/11-journey-pre-rebase-results.json"
  ],
  "verdict": "pass",
  "resolution": "See prior Git revision."
 },
 {
  "id": "journey-1",
  "attempt": 8,
  "revision": "408e0fd97fe9cfd63e7d18af7832c6b5d40c3468 + PR #6088 review correction worktree; digest binds declared order inputs",
  "digest": "f38fa8859fb57e50f47811d2a14df155abbec3d7aa12ce6ccee2c612f6d5e3ce",
  "observed": "TestWorkflowJourney/PublicJourney and all regression selectors passed ",
  "evidence": [
   "/root/.cache/kdev-control/runs/pr6088-fixup3/11-journey-pre-rebase-results.json"
  ],
  "verdict": "pass",
  "resolution": "See prior Git revision."
 },
 {
  "id": "journey-1",
  "attempt": 9,
  "revision": "4faa8a3f431d80a0b2662a812baa31a8ceb172a7 + PR #6088 round-5 review correction worktree; digest binds declared order inputs",
  "digest": "c8ac81e223a8fd121b44341995037af5e89c91093e7157342bfcd64d3413ce15",
  "observed": "TestWorkflowJourney/PublicJourney and all regression selectors passed ",
  "evidence": [
   "/root/.cache/kdev-control/runs/pr6088-fixup3/11-journey-pre-rebase-results.json"
  ],
  "verdict": "pass",
  "resolution": "See prior Git revision."
 },
 {
  "id": "journey-1",
  "attempt": 10,
  "revision": "4a2cda1bc44c + PR #6088 round-6 review correction worktree; digest binds declared order inputs",
  "digest": "85712feb7a64673dedad4c26ea63de5e3da16aaa4ee0de0cc486eb1ab6ba8541",
  "observed": "TestWorkflowJourney/PublicJourney and all regression selectors passed ",
  "evidence": [
   "/root/.cache/kdev-control/runs/pr6088-fixup3/11-journey-pre-rebase-results.json"
  ],
  "verdict": "pass",
  "resolution": "See prior Git revision."
 },
 {
  "id": "journey-1",
  "attempt": 11,
  "revision": "65ef15d2a564 + PR #6088 round-7 review correction worktree; digest binds declared order inputs",
  "digest": "4f5f9db426058ddaad13ab9ce11bd2273ef9fa6ac193e68929cf0ec086e54b3f",
  "observed": "TestWorkflowJourney/PublicJourney and all regression selectors passed ",
  "evidence": [
   "/root/.cache/kdev-control/runs/pr6088-fixup3/11-journey-pre-rebase-results.json"
  ],
  "verdict": "pass",
  "resolution": "See prior Git revision."
 },
 {
  "id": "journey-1",
  "attempt": 12,
  "revision": "622f625a8d7f + PR #6088 merge and review fixup worktree; digest binds declared order inputs",
  "digest": "b13bc22ecd34740762f02acab5ee22ea49880ea551bb987db80f0591479603b7",
  "observed": "TestWorkflowJourney/PublicJourney and all regression selectors passed ",
  "evidence": [
   "/root/.cache/kdev-control/runs/pr6088-fixup3/11-journey-pre-rebase-results.json"
  ],
  "verdict": "pass",
  "resolution": "See prior Git revision."
 },
 {
  "id": "journey-1",
  "attempt": 13,
  "revision": "005a473f0636 + PR #6088 review fixup after merging origin/main 3c582b48; digest binds declared order inputs",
  "digest": "ecebf309f0634f63f4f2074f2d31c69c3f32c0d121686fcc91ef8a0954e02a51",
  "observed": "TestWorkflowJourney/PublicJourney and all regression selectors passed ",
  "evidence": [
   "/root/.cache/kdev-control/runs/pr6088-fixup3/11-journey-pre-rebase-results.json"
  ],
  "verdict": "pass",
  "resolution": "See prior Git revision."
 },
 {
  "id": "journey-1",
  "attempt": 14,
  "revision": "85f33efb7d65 + PR #6088 interleaved duplicate-tick fix worktree; digest binds declared order inputs",
  "digest": "a472941547d552b28186311cd2447d81d7970d718dc41ca0d88714df9770a111",
  "observed": "TestWorkflowJourney/PublicJourney and all regression selectors passed un…",
  "evidence": [
   "/root/.cache/kdev-control/runs/pr6088-fixup3/11-journey-pre-rebase-results.json"
  ],
  "verdict": "pass",
  "resolution": "See prior Git revision."
 },
 {
  "id": "journey-1",
  "attempt": 15,
  "revision": "6aa008cf68f6 + dirty worktree; R9 focused verification",
  "digest": "8955275fee203390090e38052e509d088aa1e30e42b7f2ebe5bb45607cac4e44",
  "observed": "Journey and regression selectors passed under race with PostgreSQL; SQL …",
  "evidence": [
   "/root/.cache/kdev-control/runs/pr6088-fixup3/11-journey-pre-rebase-results.json"
  ],
  "verdict": "pass",
  "resolution": "See prior Git revision."
 },
 {
  "id": "journey-1",
  "attempt": 16,
  "revision": "028f86dd8ff97b8a981365b699b7f3750eb956d2",
  "digest": "a34d50b10ff73ea000ae304dc568ab509fe3afdb94773c1a8ae85740a7cdf81d",
  "observed": "The integrated workflow race selectors passed, with PostgreSQL and full …",
  "verdict": "pass",
  "resolution": "See prior Git revision.",
  "evidence": [
   "/root/.cache/kdev-control/runs/pr6088-fixup3/11-journey-pre-rebase-results.json"
  ]
 },
 {
  "id": "journey-1",
  "attempt": 17,
  "revision": "ddc201a33b8a60cd6a2dd413c58c8bba9e674a49 plus tested SSO control-overlay fix",
  "digest": "eb22312c296ba546e3acba22571acf59ad51d632e887fb4fc4e6a1c40f2b21b8",
  "observed": "The integrated workflow race selectors passed, with PostgreSQL and full …",
  "verdict": "pass",
  "resolution": "See prior Git revision.",
  "evidence": [
   "/root/.cache/kdev-control/runs/pr6088-fixup3/11-journey-pre-rebase-results.json"
  ]
 },
 {
  "id": "journey-1",
  "attempt": 18,
  "revision": "bd1b74ae289ef96e34c3707825cb2f7616b3a3ab plus tested CI fixture corrections",
  "digest": "dbdb79712fecdcdc24daaac89ee9e10e82258b4e33dd43934265e0f1b89136c3",
  "observed": "The integrated workflow race selectors passed, with PostgreSQL and full …",
  "evidence": [
   "/root/.cache/kdev-control/runs/pr6088-fixup3/11-journey-pre-rebase-results.json"
  ],
  "verdict": "pass",
  "resolution": "See prior Git revision."
 },
 {
  "id": "journey-1",
  "attempt": 19,
  "revision": "ea6256e615e7",
  "digest": "3468b9a67c271c31256ca785b0e9adf642e834e8ff6298195c0491f83d07c7ca",
  "observed": "See e91053be7f51",
  "evidence": [
   "git:e91053be7f51"
  ],
  "verdict": "pass",
  "resolution": "Archived."
 },
 {
  "id": "journey-1",
  "attempt": 20,
  "revision": "e91053be7f51 + starter and editor changes",
  "digest": "08edc5a8e316f552028108ad22410afcba6fa7c7f6c7f75a661839bcbb5fc7ac",
  "observed": "See previous revision.",
  "evidence": [
   "git:b4cbc5f5ae43"
  ],
  "verdict": "pass",
  "resolution": "Archived."
 },
 {
  "id": "journey-1",
  "attempt": 21,
  "revision": "b4cbc5f5ae43 + CI corrections",
  "digest": "d7059efcd308e531a9f16fe6538cd1dd051a14be3987dfe3f1884a56953e1bf7",
  "observed": "Verified exact starter definitions and strict custom-row preservation af…",
  "evidence": [
   "git:016764899db4"
  ],
  "verdict": "pass",
  "resolution": "See prior Git revision."
 },
 {
  "id": "journey-1",
  "attempt": 22,
  "revision": "3b04b4b9843a716261c0c3e08e03c5efb4eeb5cc plus text-only plan evidence",
  "digest": "cb490f5c1660360fc92b7975f89c7a596b41bab956614fb41085716149353d05",
  "command": "Focused workflow engine and provider checks on the rebased tree. See the attached logs.",
  "observed": "The rebased engine checks and pinned order 05 upgrade replay passed. Earlier browser and visual evidence was retained.",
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
   "/root/.cache/kdev-control/runs/pr6088-fixup2/second-mobile-chrome.log",
   "/root/.cache/kdev-control/runs/pr6088-fixup3/backend-race.log",
   "/root/.cache/kdev-control/runs/pr6088-fixup3/browser-chromium.log",
   "/root/.cache/kdev-control/runs/pr6088-fixup3/browser-mobile-chrome.log",
   "/root/.cache/kdev-control/runs/pr6088-fixup3/docs-and-harness.log",
   "/root/.cache/kdev-control/runs/pr6088-fixup3/doc-coverage.log",
   "/root/.cache/kdev-control/runs/pr6088-fixup3/plan-media-green.log",
   "/root/.cache/kdev-control/runs/pr6088-fixup3/approved-editor-refs.sha256",
   "/root/.cache/kdev-control/runs/pr6088-defaults/go-green",
   "/root/.cache/kdev-control/runs/pr6088-defaults/pg2",
   "/root/.cache/kdev-control/runs/pr6088-defaults/golint",
   "/root/.cache/kdev-control/runs/pr6088-defaults/browser-chromium.log",
   "/root/.cache/kdev-control/runs/pr6088-defaults/browser-mobile-chrome.log",
   "/root/.cache/kdev-control/runs/pr6088-defaults/shots-chromium.log",
   "/root/.cache/kdev-control/runs/pr6088-defaults/shots-mobile-chrome.log",
   "/root/.cache/kdev-control/runs/pr6088-defaults/final-mobile.log",
   "/root/.cache/kdev-control/runs/pr6088-ci-fix/local03-r3.log",
   "/root/.cache/kdev-control/runs/pr6088-ci-fix/race2.log",
   "/root/.cache/kdev-control/runs/pr6088-ci-fix/comparator.log",
   "/root/.cache/kdev-control/runs/pr6088-final-rebase/engine.log",
   "/root/.cache/kdev-control/runs/pr6088-final-rebase/sso05.log",
   "/root/.cache/kdev-control/runs/pr6088-final-rebase/sso-negative.log",
   "/root/.cache/kdev-control/runs/pr6088-final-rebase/race.log"
  ],
  "verdict": "pass",
  "resolution": "Rebased onto main cabaad17fe37. Reused the prior evidence for unchanged behavior and ran affected backend checks.",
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
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-settings-default.png",
    "simplicity_verdict": "pass",
    "simplicity": "The untouched manual workflow opens without an unsaved-changes prompt.",
    "visual_verdict": "pass",
    "visual": "The step and its local completion sentence are visible."
   },
   "desktop/settings-configured": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-settings-configured.png",
    "simplicity_verdict": "pass",
    "simplicity": "The persisted policy reads as a ready PR with required checks.",
    "visual_verdict": "pass",
    "visual": "The rule itself is framed with its destination."
   },
   "desktop/settings-validation": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-settings-validation.png",
    "simplicity_verdict": "pass",
    "simplicity": "The conflicting closed-PR move has an inline recovery instruction.",
    "visual_verdict": "pass",
    "visual": "The full validation row fits the viewport."
   },
   "desktop/settings-readonly": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-settings-readonly.png",
    "simplicity_verdict": "pass",
    "simplicity": "The synchronized step shows inspection-only controls.",
    "visual_verdict": "pass",
    "visual": "The loaded prompt remains readable above the disabled rule."
   },
   "desktop/settings-reset": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-settings-reset.png",
    "simplicity_verdict": "pass",
    "simplicity": "The settings card shows the local completion phrase after Reset.",
    "visual_verdict": "pass",
    "visual": "The edited rule is visible at the time of the reset."
   },
   "phone/settings-default": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-settings-default.png",
    "simplicity_verdict": "pass",
    "simplicity": "The untouched manual workflow opens without an unsaved-changes prompt.",
    "visual_verdict": "pass",
    "visual": "The step and its local completion sentence are visible."
   },
   "phone/settings-configured": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-settings-configured.png",
    "simplicity_verdict": "pass",
    "simplicity": "The persisted policy reads as a ready PR with required checks.",
    "visual_verdict": "pass",
    "visual": "The rule itself is framed with its destination."
   },
   "phone/settings-validation": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-settings-validation.png",
    "simplicity_verdict": "pass",
    "simplicity": "The conflicting closed-PR move has an inline recovery instruction.",
    "visual_verdict": "pass",
    "visual": "The full validation row fits the viewport."
   },
   "phone/settings-readonly": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-settings-readonly.png",
    "simplicity_verdict": "pass",
    "simplicity": "The synchronized step shows inspection-only controls.",
    "visual_verdict": "pass",
    "visual": "The loaded prompt remains readable above the disabled rule."
   },
   "phone/settings-reset": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-settings-reset.png",
    "simplicity_verdict": "pass",
    "simplicity": "The settings card shows the local completion phrase after Reset.",
    "visual_verdict": "pass",
    "visual": "The edited rule is visible at the time of the reset."
   },
   "phone/settings-unrelated": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-settings-unrelated.png",
    "simplicity_verdict": "pass",
    "simplicity": "Access settings open independently of the PR policy.",
    "visual_verdict": "pass",
    "visual": "The Board and access group is framed with its controls."
   },
   "phone/settings-conflicting-trigger": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-settings-conflicting-trigger.png",
    "simplicity_verdict": "pass",
    "simplicity": "The inline warning names the incompatible turn-start rule.",
    "visual_verdict": "pass",
    "visual": "The full warning is visible beside its affected rules."
   },
   "desktop/settings-unrelated": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-settings-unrelated.png",
    "simplicity_verdict": "pass",
    "simplicity": "Access settings open independently of the PR policy.",
    "visual_verdict": "pass",
    "visual": "The Board and access group is framed with its controls."
   },
   "desktop/settings-conflicting-trigger": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-settings-conflicting-trigger.png",
    "simplicity_verdict": "pass",
    "simplicity": "The inline warning names the incompatible turn-start rule.",
    "visual_verdict": "pass",
    "visual": "The full warning is visible beside its affected rules."
   },
   "desktop/default": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-default.png",
    "simplicity_verdict": "pass",
    "simplicity": "Manual start and the default agent can be read without opening settings.",
    "visual_verdict": "pass",
    "visual": "The idle editor shows the sentence controls without the unsaved footer."
   },
   "desktop/expanded": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-expanded.png",
    "simplicity_verdict": "pass",
    "simplicity": "The one Step settings control reveals the five existing groups.",
    "visual_verdict": "pass",
    "visual": "The group headings are separated and fit the editor width."
   },
   "desktop/invalid": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-invalid.png",
    "simplicity_verdict": "pass",
    "simplicity": "The closed-PR move shows a local conflict with the ready-PR rule.",
    "visual_verdict": "pass",
    "visual": "The validation message is framed inside the viewport."
   },
   "desktop/saved": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-saved.png",
    "simplicity_verdict": "pass",
    "simplicity": "The saved rule remains selected after a reload and API readback.",
    "visual_verdict": "pass",
    "visual": "The loaded prompt and persisted completion phrase are visible."
   },
   "desktop/readonly": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-readonly.png",
    "simplicity_verdict": "pass",
    "simplicity": "The synchronized step can be inspected with editing disabled.",
    "visual_verdict": "pass",
    "visual": "The disabled controls remain legible as a group."
   },
   "desktop/reset": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-reset.png",
    "simplicity_verdict": "pass",
    "simplicity": "Reset restores the local completion phrase in the editor.",
    "visual_verdict": "pass",
    "visual": "The local edit state and explicit save action are separate."
   },
   "phone/default": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-default.png",
    "simplicity_verdict": "pass",
    "simplicity": "Manual start and the default agent can be read without opening settings.",
    "visual_verdict": "pass",
    "visual": "The idle editor shows the sentence controls without the unsaved footer."
   },
   "phone/expanded": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-expanded.png",
    "simplicity_verdict": "pass",
    "simplicity": "The one Step settings control reveals the five existing groups.",
    "visual_verdict": "pass",
    "visual": "The group headings are separated and fit the editor width."
   },
   "phone/invalid": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-invalid.png",
    "simplicity_verdict": "pass",
    "simplicity": "The closed-PR move shows a local conflict with the ready-PR rule.",
    "visual_verdict": "pass",
    "visual": "The validation message is framed inside the viewport."
   },
   "phone/saved": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-saved.png",
    "simplicity_verdict": "pass",
    "simplicity": "The saved rule remains selected after a reload and API readback.",
    "visual_verdict": "pass",
    "visual": "The loaded prompt and persisted completion phrase are visible."
   },
   "phone/readonly": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-readonly.png",
    "simplicity_verdict": "pass",
    "simplicity": "The synchronized step can be inspected with editing disabled.",
    "visual_verdict": "pass",
    "visual": "The disabled controls remain legible as a group."
   },
   "phone/reset": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-reset.png",
    "simplicity_verdict": "pass",
    "simplicity": "Reset restores the local completion phrase in the editor.",
    "visual_verdict": "pass",
    "visual": "The local edit state and explicit save action are separate."
   },
   "phone/unrelated": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-unrelated.png",
    "simplicity_verdict": "pass",
    "simplicity": "A manual step can be inspected without entering PR settings.",
    "visual_verdict": "pass",
    "visual": "The manual move sentence is shown in its disabled state."
   },
   "phone/conflicting-trigger": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-conflicting-trigger.png",
    "simplicity_verdict": "pass",
    "simplicity": "The turn-start rule is identified as the conflict.",
    "visual_verdict": "pass",
    "visual": "The incompatible rule and its inline warning are visible."
   },
   "desktop/unrelated": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-unrelated.png",
    "simplicity_verdict": "pass",
    "simplicity": "A manual step can be inspected without entering PR settings.",
    "visual_verdict": "pass",
    "visual": "The manual move sentence is shown in its disabled state."
   },
   "desktop/conflicting-trigger": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-conflicting-trigger.png",
    "simplicity_verdict": "pass",
    "simplicity": "The turn-start rule is identified as the conflict.",
    "visual_verdict": "pass",
    "visual": "The incompatible rule and its inline warning are visible."
   },
   "desktop/overview": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-overview.png",
    "simplicity_verdict": "pass",
    "simplicity": "Start, instructions, completion and destination form one readable sequence.",
    "visual_verdict": "pass",
    "visual": "The selected step and its sentence controls retain their hierarchy."
   },
   "desktop/completion": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-completion.png",
    "simplicity_verdict": "pass",
    "simplicity": "The active completion preset and custom entry share a single chooser.",
    "visual_verdict": "pass",
    "visual": "The selected preset is highlighted among the sentence choices."
   },
   "desktop/custom": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-custom.png",
    "simplicity_verdict": "pass",
    "simplicity": "The PR state and three evidence choices are grouped in one disclosure.",
    "visual_verdict": "pass",
    "visual": "The selection, independent checkboxes, Reset and Done are readable."
   },
   "phone/overview": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-overview.png",
    "simplicity_verdict": "pass",
    "simplicity": "Start, instructions, completion and destination form one readable sequence.",
    "visual_verdict": "pass",
    "visual": "The selected step and its sentence controls retain their hierarchy."
   },
   "phone/completion": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-completion.png",
    "simplicity_verdict": "pass",
    "simplicity": "The active completion preset and custom entry share a single chooser.",
    "visual_verdict": "pass",
    "visual": "The selected preset is highlighted among the sentence choices."
   },
   "phone/custom": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-custom.png",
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
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-agent.png",
    "simplicity_verdict": "pass",
    "simplicity": "The agent chooser groups session routing and agent profiles.",
    "visual_verdict": "pass",
    "visual": "The search and current selection share a single chooser."
   },
   "desktop/session": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-session.png",
    "simplicity_verdict": "pass",
    "simplicity": "Agent and conversation settings are available within a single group.",
    "visual_verdict": "pass",
    "visual": "The plan mode, reset and override options have their own labels."
   },
   "desktop/exit": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-exit.png",
    "simplicity_verdict": "pass",
    "simplicity": "Cancellation has one location. Rule destinations stay in the sentence list.",
    "visual_verdict": "pass",
    "visual": "The Step behavior label and cancellation control fit the accordion."
   },
   "desktop/advanced": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-advanced.png",
    "simplicity_verdict": "pass",
    "simplicity": "Only the capacity group is open.",
    "visual_verdict": "pass",
    "visual": "The WIP limit and pull source appear together."
   },
   "desktop/board": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-board.png",
    "simplicity_verdict": "pass",
    "simplicity": "Board settings expose the start, manual move and command-panel choices together.",
    "visual_verdict": "pass",
    "visual": "The labeled controls line up under their group."
   },
   "desktop/archive": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-archive.png",
    "simplicity_verdict": "pass",
    "simplicity": "Hold and auto-archive are grouped under the selected disclosure.",
    "visual_verdict": "pass",
    "visual": "The disclosure and checkboxes remain aligned."
   },
   "phone/agent": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-agent.png",
    "simplicity_verdict": "pass",
    "simplicity": "The agent chooser groups session routing and agent profiles.",
    "visual_verdict": "pass",
    "visual": "The search and current selection share a single chooser."
   },
   "phone/session": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-session.png",
    "simplicity_verdict": "pass",
    "simplicity": "Agent and conversation settings are available within a single group.",
    "visual_verdict": "pass",
    "visual": "The plan mode, reset and override options have their own labels."
   },
   "phone/exit": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-exit.png",
    "simplicity_verdict": "pass",
    "simplicity": "Cancellation has one location. Rule destinations stay in the sentence list.",
    "visual_verdict": "pass",
    "visual": "The Step behavior label and cancellation control fit the accordion."
   },
   "phone/advanced": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-advanced.png",
    "simplicity_verdict": "pass",
    "simplicity": "Only the capacity group is open.",
    "visual_verdict": "pass",
    "visual": "The WIP limit and pull source appear together."
   },
   "phone/board": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-board.png",
    "simplicity_verdict": "pass",
    "simplicity": "Board settings expose the start, manual move and command-panel choices together.",
    "visual_verdict": "pass",
    "visual": "The labeled controls line up under their group."
   },
   "phone/archive": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-archive.png",
    "simplicity_verdict": "pass",
    "simplicity": "Hold and auto-archive are grouped under the selected disclosure.",
    "visual_verdict": "pass",
    "visual": "The disclosure and checkboxes remain aligned."
   },
   "desktop/rules": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-rules.png",
    "simplicity_verdict": "pass",
    "simplicity": "Separate rules expose their triggers and destinations and the add action.",
    "visual_verdict": "pass",
    "visual": "Each rule occupies its own row or wrapped group."
   },
   "desktop/conflict": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-conflict.png",
    "simplicity_verdict": "pass",
    "simplicity": "The warning names the closed-PR conflict and how to repair it.",
    "visual_verdict": "pass",
    "visual": "The warning is adjacent to the offending rules."
   },
   "phone/rules": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-rules.png",
    "simplicity_verdict": "pass",
    "simplicity": "Separate rules expose their triggers and destinations and the add action.",
    "visual_verdict": "pass",
    "visual": "Each rule occupies its own row or wrapped group."
   },
   "phone/conflict": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-conflict.png",
    "simplicity_verdict": "pass",
    "simplicity": "The warning names the closed-PR conflict and how to repair it.",
    "visual_verdict": "pass",
    "visual": "The warning is adjacent to the offending rules."
   },
   "desktop/localized": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-localized.png",
    "simplicity_verdict": "pass",
    "simplicity": "The pseudo-localized sentence keeps the settings hierarchy.",
    "visual_verdict": "pass",
    "visual": "Longer phrases fit the available width."
   },
   "desktop/zoom": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-zoom.png",
    "simplicity_verdict": "pass",
    "simplicity": "The narrowed view retains selectable completion choices.",
    "visual_verdict": "pass",
    "visual": "The sheet keeps the selected preset visible at reduced width."
   },
   "desktop/short-viewport": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-short-viewport.png",
    "simplicity_verdict": "pass",
    "simplicity": "The completion chooser keeps its final custom choice reachable.",
    "visual_verdict": "pass",
    "visual": "The shortened viewport contains the active menu or sheet."
   },
   "phone/localized": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-localized.png",
    "simplicity_verdict": "pass",
    "simplicity": "The pseudo-localized sentence keeps the settings hierarchy.",
    "visual_verdict": "pass",
    "visual": "Longer phrases fit the available width."
   },
   "phone/zoom": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-zoom.png",
    "simplicity_verdict": "pass",
    "simplicity": "The narrowed view retains selectable completion choices.",
    "visual_verdict": "pass",
    "visual": "The sheet keeps the selected preset visible at reduced width."
   },
   "phone/short-viewport": {
    "capture": "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-short-viewport.png",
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
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-blocked.png": "be6ce608e28a2fa828b437f5a1f9370ecbcedd8d74769d6523fe0127d4c3b61c",
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-checking.png": "e928aa3d9bdebce3789182197ce6589fae215b9def3267e5827ebb4001740a7e",
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-done.png": "714be4cda14269c1bdaa5161adc8c3e0feafc8370798ba25106ef2b679587486",
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-offline.png": "4c6be3171ac9cbfd1031d7521bd540ac6a9eaee947c947735ef59f0f852d8798",
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-recovered.png": "17eadc2b870b4a76f0b2fb51c1e56d5c4d8fb81d3f92c83549cd199f082c3b91",
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-review.png": "f063a8964cd3d9e800be21ddd0b2716ad1d932f774077dfcec2bf638eb648281",
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/desktop-wait.png": "45451920b2d6f8ee3e552301dd4e867fa9c73f7e531c6d0887e1a01925dcd33b",
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-blocked.png": "3401ea5d4301d5ba534ed5ea5eb0d3220318712ed381e00cd6dd68121f749265",
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-checking.png": "75438167fb138736367351666fcd5c9fcba9a3729d2fb4435b6b5e7bd6d981e2",
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-done.png": "5c38b1f8c3de0d14c3baf8dc0a2f509fb0f98c0065c88dabfe112178dbab3b6b",
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-offline.png": "cd16b2059898042735109e0dc9b392174cd4f461853cbb038f5322a7ad203b72",
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-recovered.png": "2df3f92396945d7a309ea06317229322f4e38fe2bd1ed67c66c0f8d0744abff5",
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-review.png": "04dca6970182478f0b083ec5293b604ee53cebda2c7f9217994d9b9edcd9ceb8",
   "/root/.cache/kdev-control/runs/pr6088-rebase/reviewed-captures/phone-wait.png": "82a693873d7c2a63afe2772a9681e0c9a0b096577da8653a5ce0c5d7262de4eb",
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
   "/root/.cache/kdev-control/runs/pr6088-fixup2/second-mobile-chrome.log": "bbdc9be2a6bd3fe07a0e7c84ac1aa8e92661850a9d984cea10db26d7c844c2f6",
   "/root/.cache/kdev-control/runs/pr6088-fixup3/backend-race.log": "86246e44691cfcfe4f9b7387b29da941e470d37dc466535ad955799691fd5aa5",
   "/root/.cache/kdev-control/runs/pr6088-fixup3/browser-chromium.log": "d817d02a4bcacb827b3e6ddf697a3981f93bed7d61a1649b68300522afb94675",
   "/root/.cache/kdev-control/runs/pr6088-fixup3/browser-mobile-chrome.log": "4fa29693b4165a780cfc71eeda4baed1d571f5bc209af8cda6b3b87b76cb413b",
   "/root/.cache/kdev-control/runs/pr6088-fixup3/docs-and-harness.log": "176081d4cfdc2799242951d8579ca9bb8ee628fe2fe7b36517f3311e38bb2074",
   "/root/.cache/kdev-control/runs/pr6088-fixup3/doc-coverage.log": "91434770733366fffe1dcd568b689c9aaf7c7323af39f872b4770359976660a2",
   "/root/.cache/kdev-control/runs/pr6088-fixup3/plan-media-green.log": "eec519a8f25a51f47c1b3dc75a05720fd7f52b0034fcd760e50e295d3d48a69f",
   "/root/.cache/kdev-control/runs/pr6088-fixup3/approved-editor-refs.sha256": "b6a85d782d144f0318c5d17481b03831403d650672dab9445863f6f326dc7937",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-settings-default.png": "678436af1c4f606fbee6c1f0611fe1dbed07d7fec7e4e323fc641101c9861161",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-settings-configured.png": "7b6b0ee82d694f742337d193ffe02da749b73215da0915ab900aed755c9322ac",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-settings-validation.png": "5b8464bc3bc229402a2c6a74576d4454ac3d0729706e540354bdd734e7526169",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-settings-readonly.png": "e810a7b41de57984fb996c022845f207715de63919a9858c9e02286403993957",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-settings-reset.png": "4cf5e60db792e01c9fcd8df6e801885a3d5351f75efa8388e3c66268bfc200d7",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-settings-default.png": "6183cdc25eceb5006ca1124fc70cdb149909d959308361fcdfd76938eb095372",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-settings-configured.png": "ff5c563ce47fc66a427768ab1d529a999f19b474362e0e1b5bd8de669e6bd273",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-settings-validation.png": "822886d2db499844099f96b14b1b7edc79d3a222e00d6a23b373280773b6eb72",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-settings-readonly.png": "22f122f2fceae14b7aa62d98f46962e5e90b3f74163ccca6238d8cda6d59f3ed",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-settings-reset.png": "d45681486d4d26ab6305b9b1f31af6bfd7d45cea8d64b784c56df7b08100bf99",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-settings-unrelated.png": "82b24e71c2d4e0295771b7a07e831d54212bf6351054ae4c0af0bb4156d1d38d",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-settings-conflicting-trigger.png": "8ae638365117c8d8b5d2a915742f8e4c853aedeca46ffb8517ba27fe33a4ded4",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-settings-unrelated.png": "67b16f565901d24a6069355118e2dd6bce5e499dfc5b742736cb54ce771db00f",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-settings-conflicting-trigger.png": "cfda0fd8dba2b549207caf2ddc8082b2bac1353215bb078c76226ffc1632fc3d",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-default.png": "b9517d62379a5d03e797c4e309909fca75cdd8e2c744953a6aeba70984311454",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-expanded.png": "c9582ec20815ee0470583f48f458304c28520753b5e2b5ccbe5d5ed3e18ca77f",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-invalid.png": "252484ea7b8764ca2d1cd41799cb88ffffbc6a8d30a5883b0744994174cc0b17",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-saved.png": "f81a3063e1b163a20be2a76ff4c03b1387a2d617b6363a0c9fb84a01501e056b",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-readonly.png": "e810a7b41de57984fb996c022845f207715de63919a9858c9e02286403993957",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-reset.png": "6106ba9962ce305d38f49020705d59b1b5a31bcc327efd3748180af474c3a9cb",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-default.png": "6183cdc25eceb5006ca1124fc70cdb149909d959308361fcdfd76938eb095372",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-expanded.png": "d73c4b81963e8cd47c33cdab57b384df8ab9d270a866cbb6aee939b5567310cd",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-invalid.png": "7034d0fb0d8329dab8baf1aa29702dda7fd2cac027971f7164f00ab14699bb1b",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-saved.png": "b875b204ff2973f056e83888f2f835029ed176638de72198807789879319cdbc",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-readonly.png": "22f122f2fceae14b7aa62d98f46962e5e90b3f74163ccca6238d8cda6d59f3ed",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-reset.png": "64c46887bf8777b4a6a4551d3d7489662215fa92734d2139e55e3826fc2980f0",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-unrelated.png": "6183cdc25eceb5006ca1124fc70cdb149909d959308361fcdfd76938eb095372",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-conflicting-trigger.png": "2db9a90587aabc1a8577f2f312bcccafdb4d19fe137fd0d68e8b50042cd56832",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-unrelated.png": "5c59c376976a6e284a31a36d53e795e527eda868c50694ef58fa81e7284e7397",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-conflicting-trigger.png": "cfda0fd8dba2b549207caf2ddc8082b2bac1353215bb078c76226ffc1632fc3d",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-overview.png": "f6eb75462f880c763fd7c393a54f6e70a7328588fb2e3b64fd77b61111010e5d",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-completion.png": "27337fd5d29c6016fdb89be8a51724680cf940a0c9686076ec59f28dd0c7bace",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-custom.png": "fefcb5a83a0f60ca4465a8e445944098af0615db06fffd3ccb46a50e56666460",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-overview.png": "14a117bbe070c8653a25583874f4297121c5fc091b64e9e3852470fc754b5d25",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-completion.png": "b5cafa422529feac48f6cb8f7a75b9938292fba7efc463706a9e1aa28d1902b5",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-custom.png": "68ab2715e801b039a09a45365ae8cf3842e9a36a8274c5aa456331f8710d3caf",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-agent.png": "ca020be7b6306cd6ad7a67cdc9bde7a215be3fdcc57247bba9d39059b6671ffe",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-session.png": "8993a549f98dd59dfd721681def99353ca9786998dce58abbe5a9ba41b3052b3",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-exit.png": "0334108daeaa692ae20db7a4ba55ffaf5d2f4fdf10fab6f64ffd66e5e07b7c18",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-advanced.png": "ba191da6d46299c428873a6475ec386acfcc840a5077d2ed8803cc80efa51f49",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-board.png": "f60968e6e415f39e4e7ae697fcd4eedde37cffcebc5466687f5f73be2cac09cb",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-archive.png": "818be544639821e90032ca9c8b3b4acde9d3ab6eeae7a4f9d6828a2f2b6cf745",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-agent.png": "d0929830386556ba1eca2ec970350fcf82b75958dc635f9f3aa5c16b871f4a76",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-session.png": "700692adbedd6d9817e9192deb839a40b7ca9a19b223ec2b96c8afd1ec7fae67",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-exit.png": "5fa5485c552b3c1e5e554d0e2b15e9b1fd8e3d714f42d16e819b07e98442829c",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-advanced.png": "d690c48ee6db3346315e48be122b67656124c85f87e6565cb71e3ca56c22cf61",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-board.png": "49896c0eee0a028c5ae52ce89b06d961d85c1141ed3dc499691ca5c6b8492a6e",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-archive.png": "aa45a8f11a3d7d14d5199c9cc28cafde88e7f564314be3cac0817edaffb8aa05",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-rules.png": "7cfc689ef5c5247ab393441e41bc63e259f097848b4ca1fbb6b468b90e1b0360",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-conflict.png": "5b8464bc3bc229402a2c6a74576d4454ac3d0729706e540354bdd734e7526169",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-rules.png": "e60157e06a828be9abe9312a7de1c44e32f0e2e1773d4c95d556b1dcaffd2814",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-conflict.png": "685f2d0a22a63580e8ef3c4dc3d0e7df1b8d8ccf907830a443183e68b737552e",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-localized.png": "986dda9c63242686f7d81dc0170a5dc3b3a6c2878643194aac3278f7ef3b0c4c",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-zoom.png": "310753768920d974482556ae0574feb9f0fa26692c0f2f7c49fc5881394c6591",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/workflow-completion--desktop-short-viewport.png": "04268c0aa0ce61659d03eed37ab83bcab42bd82e185361ae844d10beb4aee9ce",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-localized.png": "06b409c564861dab7886652854b56ca609fbfe6fc84633499e989d347e6d89a4",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-zoom.png": "2caa1f9e540cfc15406a22662a68846861163199c356a84209856901a8e78ced",
   "/root/.cache/kdev-control/runs/pr6088-defaults/captures/mobile-workflow-completion--phone-short-viewport.png": "be8a3e739f60582e644208322db715a0c438869646ae2614af0e27ccac50a4ab",
   "/root/.cache/kdev-control/runs/pr6088-defaults/go-green": "621c7be38a675cbf1f33357da24515bd69ccd67ea82ff083d42ca60bcf54e2bf",
   "/root/.cache/kdev-control/runs/pr6088-defaults/pg2": "2e87a0d4d5e3897861037b4fb0ad090994b2db9335abce02e419b686a7eeb0b4",
   "/root/.cache/kdev-control/runs/pr6088-defaults/golint": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
   "/root/.cache/kdev-control/runs/pr6088-defaults/browser-chromium.log": "6ed70e282f1dd7da57c0b82dda3ec8eeb6e92ec9fa326c9271ebf59648c9bb79",
   "/root/.cache/kdev-control/runs/pr6088-defaults/browser-mobile-chrome.log": "518fbb820a14f90c47291eef90fb5838a92018d8814146de82f4323d3143c558",
   "/root/.cache/kdev-control/runs/pr6088-defaults/shots-chromium.log": "764168924b2b3874f0706cdb4d184846f8c32d118adddcdfff43424df36dc461",
   "/root/.cache/kdev-control/runs/pr6088-defaults/shots-mobile-chrome.log": "e64842b0166ab806bff3d0f28cb50eef38cacac256a2a6c796931c542cc249d0",
   "/root/.cache/kdev-control/runs/pr6088-defaults/final-mobile.log": "75d1f32feb1c68967524747b49b9a7fecda8255ce8ca9bd39c08a40c584a1788",
   "/root/.cache/kdev-control/runs/pr6088-ci-fix/local03-r3.log": "f5e989c1db10f807e04ae3cf10e6549215f9c10eb407093dcf89ac5e196d2c15",
   "/root/.cache/kdev-control/runs/pr6088-ci-fix/race2.log": "5380385917e9e3b17443617383039ff23ea664ea0ea330e4cd72b1e8f55062db",
   "/root/.cache/kdev-control/runs/pr6088-ci-fix/comparator.log": "fcf678792b4548fa78b5e9bf0fd7b3bd66b3d1416224c629ad71185701767075",
   "/root/.cache/kdev-control/runs/pr6088-final-rebase/engine.log": "dfeb9cb5c3e24fd56f6a96832b7bcdc102e555fc25ab8cfd1875e74e0b322038",
   "/root/.cache/kdev-control/runs/pr6088-final-rebase/sso05.log": "d74550dd5fc54e94f880c7f2b360862b247a06b34ad10e878c54feb98107f63b",
   "/root/.cache/kdev-control/runs/pr6088-final-rebase/sso-negative.log": "a1c01472eac165428a67e768389c72437f1d1594ca4a84cdef4bd106159566c1",
   "/root/.cache/kdev-control/runs/pr6088-final-rebase/race.log": "53b5300ec545ea64d1e04678dd3eb12b4c028f5309c4019fd6df0dfc8e870aac"
  }
 }
]
```
