---
id: "01-composer-send-now"
specification_version: 1
title: "Add Send now to the composer"
status: in_progress
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-COMPOSER-SEND-NOW-001
acceptance_criteria:
  - AC-UI-COMPOSER-SEND-NOW-001.1
  - AC-UI-COMPOSER-SEND-NOW-001.2
  - AC-UI-COMPOSER-SEND-NOW-001.3
  - AC-UI-COMPOSER-SEND-NOW-001.4
  - AC-UI-COMPOSER-SEND-NOW-001.5
  - AC-UI-COMPOSER-SEND-NOW-001.6
  - AC-UI-COMPOSER-SEND-NOW-001.7
  - AC-UI-COMPOSER-SEND-NOW-001.8
system_design:
  - ../../specs/ui/system-design/composer-send-now.md
---

# Task 01: Add Send now to the composer

## Summary

While an agent works, let a person choose at the send button between the queue and
**Send now**, which stops the running turn and starts again with the message.

## In scope

- The payload, queue admission and replacement of the running turn, with feedback.
- The menu on the send button for mouse, touch and keyboard, and the shortcut with its settings row.
- Texts in every supported locale, and paragraphs in `docs/public/sessions-and-review.md` and
  `docs/public/coordination.md`.

## Out of scope

- Server and protocol changes, queue rules and the queue rows.
- Another default for the send button.

## Acceptance

- A click, a tap and the submit key work as before, and an idle agent shows no difference.
- **Send now** replaces the running turn with the whole message and leaves other queued messages in order.
- A message is never lost between the two steps. If the second one fails, it is in the queue and a notice says so.

## ASCII UI preview

See the [full preview](plan.md#ascii-ui-preview). UI-01 covers AC-UI-COMPOSER-SEND-NOW-001.1,
AC-UI-COMPOSER-SEND-NOW-001.2 and AC-UI-COMPOSER-SEND-NOW-001.4. UI-02
covers AC-UI-COMPOSER-SEND-NOW-001.1 and AC-UI-COMPOSER-SEND-NOW-001.8. UI-03 covers
AC-UI-COMPOSER-SEND-NOW-001.7.

```text
UI-01, desktop
                              +-----------------------------------------+
                              | (o) Add to queue           [Ctrl][Enter]|
                              |     Runs after the current turn.        |
                              | (>) Send now        [Ctrl][Shift][Enter]|
                              |     Stops the agent and starts again    |
                              |     with this message.                  |
 +----------------------------+-----------------------------------------+
 | stop, use the other file                                             |
 | ...                                                      ( || ) ( ^ )|
 +----------------------------------------------------------------------+

UI-02, phone
 +------------------------------------+
 | (o) Add to queue                   |
 |     Runs after the current turn.   |
 | (>) Send now                       |
 |     Stops the agent and starts     |
 |     again with this message.       |
 +------------------------------------+

UI-03, a click goes into the running turn
 | (>) Add to running turn            |
 |     Delivered without stopping     |
 |     the agent.                     |
```

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/cmd/mock-agent/handler.go",
    "apps/backend/cmd/mock-agent/scenarios.go",
    "apps/backend/cmd/mock-agent/stream_gap.go",
    "apps/backend/internal/agent/runtime/agentctl/agent.go",
    "apps/backend/internal/agent/runtime/agentctl/agent_late_reply_test.go",
    "apps/backend/internal/agent/runtime/agentctl/client_delivery.go",
    "apps/backend/internal/agent/runtime/agentctl/client_delivery_time_test.go",
    "apps/backend/internal/agent/runtime/agentctl/client_stream.go",
    "apps/backend/internal/agent/runtime/lifecycle/durable_delivery_stream.go",
    "apps/backend/internal/agent/runtime/lifecycle/durable_stream_legacy_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/e2e_stream_hold.go",
    "apps/backend/internal/agent/runtime/lifecycle/event_types.go",
    "apps/backend/internal/agent/runtime/lifecycle/events.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_events.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_interaction.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_lifecycle.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_ready_event.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_stream_check.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_stream_check_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/received_delivery_projection.go",
    "apps/backend/internal/agent/runtime/lifecycle/stream_catch_up.go",
    "apps/backend/internal/agent/runtime/lifecycle/stream_catch_up_replay_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/stream_catch_up_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/stream_event_processor.go",
    "apps/backend/internal/agent/runtime/lifecycle/stream_event_time_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/streams.go",
    "apps/backend/internal/agent/runtime/lifecycle/streams_events.go",
    "apps/backend/internal/agent/runtime/lifecycle/streams_generation_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/streams_reattach.go",
    "apps/backend/internal/agent/runtime/lifecycle/streams_reattach_scope_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/streams_reattach_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/streams_recovery_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/testing_support.go",
    "apps/backend/internal/agent/runtime/lifecycle/types.go",
    "apps/backend/internal/agent/runtime/lifecycle/update_stream_stage.go",
    "apps/backend/internal/agentctl/journal/journal.go",
    "apps/backend/internal/agentctl/server/adapter/e2e/opencode_plugin_reload_test.go",
    "apps/backend/internal/agentctl/server/adapter/e2e/opencode_plugin_test.go",
    "apps/backend/internal/agentctl/server/api/durable_delivery.go",
    "apps/backend/internal/agentctl/server/api/durable_delivery_stream_test.go",
    "apps/backend/internal/agentctl/server/opencodeplugin/assets/artifact.json",
    "apps/backend/internal/agentctl/server/opencodeplugin/assets/index.mjs",
    "apps/backend/internal/agentctl/server/opencodeplugin/automatic_control.go",
    "apps/backend/internal/agentctl/server/opencodeplugin/automatic_control_test.go",
    "apps/backend/internal/agentctl/server/opencodeplugin/command_wait.go",
    "apps/backend/internal/agentctl/server/opencodeplugin/command_wait_test.go",
    "apps/backend/internal/agentctl/server/opencodeplugin/host.go",
    "apps/backend/internal/agentctl/server/opencodeplugin/host_instance.go",
    "apps/backend/internal/agentctl/server/opencodeplugin/host_instance_test.go",
    "apps/backend/internal/agentctl/server/opencodeplugin/host_test.go",
    "apps/backend/internal/agentctl/server/opencodeplugin/limits.go",
    "apps/backend/internal/agentctl/server/opencodeplugin/limits_test.go",
    "apps/backend/internal/agentctl/server/opencodeplugin/protocol.go",
    "apps/backend/internal/agentctl/server/opencodeplugin/scheduled_turns_test.go",
    "apps/backend/internal/agentctl/server/process/opencode_context_binding_test.go",
    "apps/backend/internal/agentctl/server/process/opencode_plugin_control_test.go",
    "apps/backend/internal/agentctl/server/process/opencode_plugin_delivery.go",
    "apps/backend/internal/agentctl/server/process/opencode_scheduled_host_recovery_test.go",
    "apps/backend/internal/agentctl/types/streams/agent.go",
    "apps/backend/internal/analytics/repository/sqlite/repository.go",
    "apps/backend/internal/backendapp/adapters.go",
    "apps/backend/internal/backendapp/cleanup_candidates.go",
    "apps/backend/internal/backendapp/e2e_reset.go",
    "apps/backend/internal/backendapp/main.go",
    "apps/backend/internal/db/dialect/pendingindex.go",
    "apps/backend/internal/db/dialect/promptindex.go",
    "apps/backend/internal/maintenance/report.go",
    "apps/backend/internal/orchestrator/dynamic_launch.go",
    "apps/backend/internal/orchestrator/event_handlers_agent.go",
    "apps/backend/internal/orchestrator/event_handlers_context_permission.go",
    "apps/backend/internal/orchestrator/event_handlers_streaming.go",
    "apps/backend/internal/orchestrator/event_handlers_streaming_event_time_test.go",
    "apps/backend/internal/orchestrator/event_handlers_transient.go",
    "apps/backend/internal/orchestrator/event_handlers_turn_failure.go",
    "apps/backend/internal/orchestrator/image_messages.go",
    "apps/backend/internal/orchestrator/low_disk_resume_settlement.go",
    "apps/backend/internal/orchestrator/replayed_wakes_test.go",
    "apps/backend/internal/orchestrator/service.go",
    "apps/backend/internal/orchestrator/session_stream_catch_up.go",
    "apps/backend/internal/orchestrator/session_stream_catch_up_test.go",
    "apps/backend/internal/orchestrator/turn_outcome_completion_test.go",
    "apps/backend/internal/orchestrator/turn_status_record.go",
    "apps/backend/internal/orchestrator/turn_status_record_test.go",
    "apps/backend/internal/orchestrator/watcher/watcher.go",
    "apps/backend/internal/persistence/requiredstores/catalog.go",
    "apps/backend/internal/persistence/storeconformance/testdata/upgrades/v0.93.0/manifest.json",
    "apps/backend/internal/system/cleanup/analysis_fixture_test.go",
    "apps/backend/internal/system/cleanup/analysis_test.go",
    "apps/backend/internal/system/cleanup/compressed_output_test.go",
    "apps/backend/internal/system/cleanup/github_results_test.go",
    "apps/backend/internal/system/cleanup/runner.go",
    "apps/backend/internal/system/cleanup/runner_test.go",
    "apps/backend/internal/system/cleanup/schedule.go",
    "apps/backend/internal/system/cleanup/schedule_test.go",
    "apps/backend/internal/system/cleanup/scheduled_run.go",
    "apps/backend/internal/system/cleanup/service_status.go",
    "apps/backend/internal/system/cleanup/types.go",
    "apps/backend/internal/system/cleanup/usage_fixture_test.go",
    "apps/backend/internal/system/database/stats_scanner.go",
    "apps/backend/internal/system/database/stats_scanner_test.go",
    "apps/backend/internal/system/database/stats_test.go",
    "apps/backend/internal/system/dataretention/scan_messages.go",
    "apps/backend/internal/system/system.go",
    "apps/backend/internal/system/toolretention/analysis_test.go",
    "apps/backend/internal/system/toolretention/scan.go",
    "apps/backend/internal/task/detailpacking/worker.go",
    "apps/backend/internal/task/detailpacking/worker_lifecycle_test.go",
    "apps/backend/internal/task/detailpacking/worker_test.go",
    "apps/backend/internal/task/handlers/compressed_output_test.go",
    "apps/backend/internal/task/handlers/message_catch_up_test.go",
    "apps/backend/internal/task/handlers/message_handlers.go",
    "apps/backend/internal/task/models/accounting_guard.go",
    "apps/backend/internal/task/models/accounting_guard_test.go",
    "apps/backend/internal/task/models/agent_delivery.go",
    "apps/backend/internal/task/models/detail_packing.go",
    "apps/backend/internal/task/models/incremental_shell_retention_test.go",
    "apps/backend/internal/task/models/self_started_turn.go",
    "apps/backend/internal/task/models/tool_payload_retention.go",
    "apps/backend/internal/task/models/tool_payload_retention_test.go",
    "apps/backend/internal/task/repository/repository_indexes_test.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_event_time_test.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_projection.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_shell_projection.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_shell_projection_test.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_shell_start.go",
    "apps/backend/internal/task/repository/sqlite/archived_message_retention_scan.go",
    "apps/backend/internal/task/repository/sqlite/archived_message_retention_scan_test.go",
    "apps/backend/internal/task/repository/sqlite/base.go",
    "apps/backend/internal/task/repository/sqlite/base_migrations.go",
    "apps/backend/internal/task/repository/sqlite/base_schema.go",
    "apps/backend/internal/task/repository/sqlite/cleanup_preview.go",
    "apps/backend/internal/task/repository/sqlite/cleanup_preview_apply.go",
    "apps/backend/internal/task/repository/sqlite/cleanup_preview_eligibility_test.go",
    "apps/backend/internal/task/repository/sqlite/cleanup_preview_scanners.go",
    "apps/backend/internal/task/repository/sqlite/conversation_receipts.go",
    "apps/backend/internal/task/repository/sqlite/conversation_source.go",
    "apps/backend/internal/task/repository/sqlite/detail_pack_messages.go",
    "apps/backend/internal/task/repository/sqlite/detail_pack_shell_test.go",
    "apps/backend/internal/task/repository/sqlite/detail_pack_store.go",
    "apps/backend/internal/task/repository/sqlite/detail_pack_store_test.go",
    "apps/backend/internal/task/repository/sqlite/git_snapshot_digest.go",
    "apps/backend/internal/task/repository/sqlite/git_snapshot_environment_migration.go",
    "apps/backend/internal/task/repository/sqlite/git_snapshot_pack.go",
    "apps/backend/internal/task/repository/sqlite/git_snapshot_pack_cleanup_test.go",
    "apps/backend/internal/task/repository/sqlite/git_snapshot_pack_postgres_test.go",
    "apps/backend/internal/task/repository/sqlite/git_snapshot_pack_test.go",
    "apps/backend/internal/task/repository/sqlite/git_snapshots.go",
    "apps/backend/internal/task/repository/sqlite/message.go",
    "apps/backend/internal/task/repository/sqlite/message_clarification_claim_index_test.go",
    "apps/backend/internal/task/repository/sqlite/message_file_tools_test.go",
    "apps/backend/internal/task/repository/sqlite/message_index_footprint_postgres_test.go",
    "apps/backend/internal/task/repository/sqlite/message_index_footprint_test.go",
    "apps/backend/internal/task/repository/sqlite/message_payload_replay.go",
    "apps/backend/internal/task/repository/sqlite/message_payload_replay_postgres_test.go",
    "apps/backend/internal/task/repository/sqlite/message_pending_index_postgres_test.go",
    "apps/backend/internal/task/repository/sqlite/message_pending_index_test.go",
    "apps/backend/internal/task/repository/sqlite/message_postgres_test.go",
    "apps/backend/internal/task/repository/sqlite/message_prompt_index.go",
    "apps/backend/internal/task/repository/sqlite/message_shell_chunks.go",
    "apps/backend/internal/task/repository/sqlite/message_shell_transition.go",
    "apps/backend/internal/task/repository/sqlite/message_test.go",
    "apps/backend/internal/task/repository/sqlite/reply_outcome.go",
    "apps/backend/internal/task/repository/sqlite/session.go",
    "apps/backend/internal/task/repository/sqlite/startup_cost_test.go",
    "apps/backend/internal/task/repository/sqlite/subagent_context_migration_test.go",
    "apps/backend/internal/task/repository/sqlite/subagent_context_postgres_test.go",
    "apps/backend/internal/task/repository/sqlite/subagent_messages.go",
    "apps/backend/internal/task/repository/sqlite/subagent_messages_index_test.go",
    "apps/backend/internal/task/repository/sqlite/task_status_summary.go",
    "apps/backend/internal/task/repository/sqlite/tool_payload_retention_scan_test.go",
    "apps/backend/internal/task/repository/sqlite/workflow_wait.go",
    "apps/backend/internal/task/service/service_messages.go",
    "apps/backend/internal/task/service/service_turns.go",
    "apps/backend/internal/task/service/service_turns_event_time_test.go",
    "apps/packages/opencode-plugin/src/behaviors/automatic-control.ts",
    "apps/packages/opencode-plugin/src/core/client.ts",
    "apps/packages/opencode-plugin/src/core/core.ts",
    "apps/packages/opencode-plugin/src/core/outbox.ts",
    "apps/packages/opencode-plugin/src/protocol.ts",
    "apps/packages/opencode-plugin/test/automatic-control.test.mjs",
    "apps/packages/opencode-plugin/test/conformance.test.mjs",
    "apps/packages/opencode-plugin/test/core.test.mjs",
    "apps/packages/opencode-plugin/test/helpers/bridge.mjs",
    "apps/web/app/settings/agents/agent-options-dialog.tsx",
    "apps/web/app/settings/agents/custom-tui-mcp-mount.test.tsx",
    "apps/web/app/settings/agents/page.agent-list-snapshot.test.tsx",
    "apps/web/app/settings/agents/page.test.tsx",
    "apps/web/app/settings/agents/page.tsx",
    "apps/web/components/keyboard-shortcut-tooltip.tsx",
    "apps/web/components/onboarding-dialog.test.tsx",
    "apps/web/components/onboarding/agent-setup-fields.test.tsx",
    "apps/web/components/onboarding/onboarding-agent-row.tsx",
    "apps/web/components/onboarding/onboarding-install-section.test.tsx",
    "apps/web/components/onboarding/onboarding-install-section.tsx",
    "apps/web/components/onboarding/step-agents.test.tsx",
    "apps/web/components/onboarding/step-agents.tsx",
    "apps/web/components/settings/add-tui-agent-dialog.tsx",
    "apps/web/components/settings/agent-host-setup-actions.tsx",
    "apps/web/components/settings/agent-login-dialog.tsx",
    "apps/web/components/settings/agent-row-actions.tsx",
    "apps/web/components/settings/agent-runtime-summary.test.tsx",
    "apps/web/components/settings/agent-runtime-summary.tsx",
    "apps/web/components/settings/agent-sign-in-action.test.tsx",
    "apps/web/components/settings/agent-sign-in-action.tsx",
    "apps/web/components/settings/agents-page-actions.tsx",
    "apps/web/components/settings/agents-page-menu.test.tsx",
    "apps/web/components/settings/agents-page-menu.tsx",
    "apps/web/components/settings/agents-runtime-entry.tsx",
    "apps/web/components/settings/agents/agent-admin-gating.test.tsx",
    "apps/web/components/settings/agents/agent-profiles-section-delete-inventory.test.tsx",
    "apps/web/components/settings/agents/agent-profiles-section.test.tsx",
    "apps/web/components/settings/agents/agent-profiles-section.tsx",
    "apps/web/components/settings/agents/agent-readiness-list.test.tsx",
    "apps/web/components/settings/agents/agent-readiness-list.tsx",
    "apps/web/components/settings/antigravity-login-dialog.tsx",
    "apps/web/components/settings/codex-login-dialog.test.tsx",
    "apps/web/components/settings/host-shell-dialog.tsx",
    "apps/web/components/settings/installed-agent-card-actions.tsx",
    "apps/web/components/settings/installed-agent-card.test.tsx",
    "apps/web/components/settings/installed-agent-card.tsx",
    "apps/web/components/settings/installed-agents-header.tsx",
    "apps/web/components/settings/runtime-updates-button.tsx",
    "apps/web/components/settings/system/cleanup-model.ts",
    "apps/web/components/settings/system/cleanup-review.test.tsx",
    "apps/web/components/settings/system/cleanup-run-panel.tsx",
    "apps/web/components/settings/system/cleanup-schedule-rows.test.tsx",
    "apps/web/components/settings/system/cleanup-schedule.tsx",
    "apps/web/components/settings/system/cleanup-workspace-hooks.ts",
    "apps/web/components/settings/system/database-cleanup-results.test.tsx",
    "apps/web/components/settings/system/database-cleanup.tsx",
    "apps/web/components/settings/use-menu-surface-action.ts",
    "apps/web/components/task-create-dialog-agent-host-setup.tsx",
    "apps/web/components/task-create-dialog-agent-sign-in.tsx",
    "apps/web/components/task-create-dialog-computed.ts",
    "apps/web/components/task-create-dialog-create-mode-selectors.tsx",
    "apps/web/components/task-create-dialog-edit-hydration-notice.tsx",
    "apps/web/components/task-create-dialog-footer-slot.tsx",
    "apps/web/components/task-create-dialog-footer.tsx",
    "apps/web/components/task-create-dialog-form-body.tsx",
    "apps/web/components/task-create-dialog-host-setup-action.test.tsx",
    "apps/web/components/task-create-dialog-host-setup-action.tsx",
    "apps/web/components/task-create-dialog-options.test.tsx",
    "apps/web/components/task-create-dialog-options.tsx",
    "apps/web/components/task-create-dialog-prop-builders.test.ts",
    "apps/web/components/task-create-dialog-prop-builders.ts",
    "apps/web/components/task-create-dialog-types.ts",
    "apps/web/components/task-create-dialog.tsx",
    "apps/web/components/task/chat/background-work/background-work-chip.tsx",
    "apps/web/components/task/chat/background-work/background-work.test.tsx",
    "apps/web/components/task/chat/background-work/unknown-jobs-label.tsx",
    "apps/web/components/task/chat/chat-input-area.test.tsx",
    "apps/web/components/task/chat/chat-input-area.tsx",
    "apps/web/components/task/chat/chat-input-body.test.tsx",
    "apps/web/components/task/chat/chat-input-body.tsx",
    "apps/web/components/task/chat/chat-input-container.tsx",
    "apps/web/components/task/chat/chat-input-toolbar-desktop.tsx",
    "apps/web/components/task/chat/chat-input-toolbar-mobile.tsx",
    "apps/web/components/task/chat/chat-input-toolbar-primitives.tsx",
    "apps/web/components/task/chat/chat-input-toolbar.tsx",
    "apps/web/components/task/chat/clarification-answer-attachment-submit.test.tsx",
    "apps/web/components/task/chat/clarification-custom-input.test.tsx",
    "apps/web/components/task/chat/clarification-input-overlay.test.tsx",
    "apps/web/components/task/chat/clarification-input-overlay.tsx",
    "apps/web/components/task/chat/clarification-overlay-parts.tsx",
    "apps/web/components/task/chat/clarification-panel-section.test.tsx",
    "apps/web/components/task/chat/composer-submit-handlers.ts",
    "apps/web/components/task/chat/messages/clarification-request-message.test.tsx",
    "apps/web/components/task/chat/messages/status-message.test.tsx",
    "apps/web/components/task/chat/question-review/question-review-items.test.tsx",
    "apps/web/components/task/chat/question-review/question-review-late.test.tsx",
    "apps/web/components/task/chat/question-review/question-review-overlay.test.tsx",
    "apps/web/components/task/chat/queued-ghost-list.tsx",
    "apps/web/components/task/chat/send-options-menu.test.tsx",
    "apps/web/components/task/chat/send-options-menu.tsx",
    "apps/web/components/task/chat/tiptap-input.tsx",
    "apps/web/components/task/chat/tiptap-submit-keymap.ts",
    "apps/web/components/task/chat/use-chat-input-container.test.ts",
    "apps/web/components/task/chat/use-chat-input-container.ts",
    "apps/web/components/task/chat/use-chat-input-state.ts",
    "apps/web/components/task/chat/use-tiptap-editor.test.ts",
    "apps/web/components/task/chat/use-tiptap-editor.ts",
    "apps/web/components/task/task-chat-panel.tsx",
    "apps/web/e2e/helpers/agents-settings-menus.ts",
    "apps/web/e2e/helpers/api-client.ts",
    "apps/web/e2e/helpers/profile-capability-discovery.ts",
    "apps/web/e2e/tests/chat/clarification-submit-key.spec.ts",
    "apps/web/e2e/tests/chat/clarification.spec.ts",
    "apps/web/e2e/tests/chat/composer-send-now-helpers.ts",
    "apps/web/e2e/tests/chat/composer-send-now.spec.ts",
    "apps/web/e2e/tests/chat/detached-episode.spec.ts",
    "apps/web/e2e/tests/chat/mid-turn-steering.spec.ts",
    "apps/web/e2e/tests/chat/mobile-composer-send-now.spec.ts",
    "apps/web/e2e/tests/chat/mobile-detached-episode.spec.ts",
    "apps/web/e2e/tests/office/mobile-onboarding-dialog-rich.spec.ts",
    "apps/web/e2e/tests/office/mobile-onboarding-dialog.spec.ts",
    "apps/web/e2e/tests/session/mobile-stream-gap.spec.ts",
    "apps/web/e2e/tests/session/stream-gap-helpers.ts",
    "apps/web/e2e/tests/session/stream-gap.spec.ts",
    "apps/web/e2e/tests/settings/agent-block-collapse.spec.ts",
    "apps/web/e2e/tests/settings/agent-host-cli.spec.ts",
    "apps/web/e2e/tests/settings/agent-page-options.spec.ts",
    "apps/web/e2e/tests/settings/agent-profile-disable.spec.ts",
    "apps/web/e2e/tests/settings/agent-profile-duplicate.spec.ts",
    "apps/web/e2e/tests/settings/agent-profile-layout.spec.ts",
    "apps/web/e2e/tests/settings/agent-profile-order.spec.ts",
    "apps/web/e2e/tests/settings/agent-runtime-bulk-update-helpers.ts",
    "apps/web/e2e/tests/settings/agent-runtime-bulk-update.spec.ts",
    "apps/web/e2e/tests/settings/agent-runtime-identity-helpers.ts",
    "apps/web/e2e/tests/settings/agent-runtime-identity.spec.ts",
    "apps/web/e2e/tests/settings/agent-runtime-settings-helpers.ts",
    "apps/web/e2e/tests/settings/agent-runtime-update-copilot.spec.ts",
    "apps/web/e2e/tests/settings/agent-runtime-update.spec.ts",
    "apps/web/e2e/tests/settings/agent-self-update.spec.ts",
    "apps/web/e2e/tests/settings/agent-setup-readiness-helpers.ts",
    "apps/web/e2e/tests/settings/agent-setup-readiness.spec.ts",
    "apps/web/e2e/tests/settings/agents-browse-page.spec.ts",
    "apps/web/e2e/tests/settings/antigravity-runtime-setup-helpers.ts",
    "apps/web/e2e/tests/settings/antigravity-runtime-setup.spec.ts",
    "apps/web/e2e/tests/settings/custom-acp-agent.spec.ts",
    "apps/web/e2e/tests/settings/custom-tui-mcp-strategy-selector.spec.ts",
    "apps/web/e2e/tests/settings/hide-disabled-agent-profiles-nav.spec.ts",
    "apps/web/e2e/tests/settings/keyboard-shortcuts.spec.ts",
    "apps/web/e2e/tests/settings/minimax-agent-helpers.ts",
    "apps/web/e2e/tests/settings/mobile-agent-block-collapse.spec.ts",
    "apps/web/e2e/tests/settings/mobile-agent-host-cli.spec.ts",
    "apps/web/e2e/tests/settings/mobile-agent-page-options.spec.ts",
    "apps/web/e2e/tests/settings/mobile-agent-profile-delete.spec.ts",
    "apps/web/e2e/tests/settings/mobile-agent-profile-duplicate.spec.ts",
    "apps/web/e2e/tests/settings/mobile-agent-profile-layout.spec.ts",
    "apps/web/e2e/tests/settings/mobile-agent-runtime-bulk-update.spec.ts",
    "apps/web/e2e/tests/settings/mobile-agent-runtime-identity.spec.ts",
    "apps/web/e2e/tests/settings/mobile-agent-runtime-update-copilot.spec.ts",
    "apps/web/e2e/tests/settings/mobile-agent-runtime-update.spec.ts",
    "apps/web/e2e/tests/settings/mobile-agent-self-update.spec.ts",
    "apps/web/e2e/tests/settings/mobile-agent-setup-readiness.spec.ts",
    "apps/web/e2e/tests/settings/mobile-agents-browse-page.spec.ts",
    "apps/web/e2e/tests/settings/mobile-antigravity-runtime-setup.spec.ts",
    "apps/web/e2e/tests/settings/mobile-custom-acp-agent.spec.ts",
    "apps/web/e2e/tests/settings/mobile-custom-tui-mcp-strategy-selector.spec.ts",
    "apps/web/e2e/tests/settings/mobile-settings-composition.spec.ts",
    "apps/web/e2e/tests/settings/onboarding-agent-setup.spec.ts",
    "apps/web/e2e/tests/settings/settings-composition.spec.ts",
    "apps/web/e2e/tests/settings/unified-grok-helpers.ts",
    "apps/web/e2e/tests/system/database-cleanup.spec.ts",
    "apps/web/e2e/tests/system/mobile-database-cleanup.spec.ts",
    "apps/web/e2e/tests/task/create-task-agent-setup.spec.ts",
    "apps/web/e2e/tests/task/mobile-create-task-agent-setup.spec.ts",
    "apps/web/e2e/tests/task/mobile-opencode-background-work.spec.ts",
    "apps/web/e2e/tests/task/mobile-task-create-escape.spec.ts",
    "apps/web/e2e/tests/task/opencode-background-work.spec.ts",
    "apps/web/e2e/tests/task/task-graph.spec.ts",
    "apps/web/hooks/domains/session/session-input-mode.ts",
    "apps/web/hooks/domains/session/use-background-work.test.ts",
    "apps/web/hooks/domains/session/use-background-work.ts",
    "apps/web/hooks/domains/session/use-queue-admission.ts",
    "apps/web/hooks/domains/session/use-queue-send-now.test.ts",
    "apps/web/hooks/domains/session/use-queue-types.ts",
    "apps/web/hooks/domains/settings/use-agent-page-state.ts",
    "apps/web/hooks/domains/settings/use-agent-readiness-groups.ts",
    "apps/web/hooks/domains/settings/use-agent-setup.ts",
    "apps/web/hooks/domains/settings/use-collapsed-agent-blocks.test.ts",
    "apps/web/hooks/domains/settings/use-collapsed-agent-blocks.ts",
    "apps/web/hooks/domains/settings/use-task-sign-in-coverage.ts",
    "apps/web/hooks/domains/system/use-database-size-warning.ts",
    "apps/web/hooks/domains/system/use-dismissed-cleanup-run.test.ts",
    "apps/web/hooks/domains/system/use-dismissed-cleanup-run.ts",
    "apps/web/hooks/use-message-handler.test.ts",
    "apps/web/hooks/use-message-handler.ts",
    "apps/web/lib/agent-readiness.test.ts",
    "apps/web/lib/agent-readiness.ts",
    "apps/web/lib/background-work/workload-views.test.ts",
    "apps/web/lib/background-work/workload-views.ts",
    "apps/web/lib/keyboard/constants.ts",
    "apps/web/lib/keyboard/shortcut-overrides.test.ts",
    "apps/web/lib/keyboard/shortcut-overrides.ts",
    "apps/web/lib/queue-mutation-error.ts",
    "apps/web/lib/task-host-setup-context.ts",
    "apps/web/src/locales/en/agents.json",
    "apps/web/src/locales/en/chat.json",
    "apps/web/src/locales/en/common.json",
    "apps/web/src/locales/en/settings.json",
    "apps/web/src/locales/en/system.json",
    "apps/web/src/locales/en/task.json",
    "apps/web/src/locales/fr/agents.json",
    "apps/web/src/locales/fr/chat.json",
    "apps/web/src/locales/fr/common.json",
    "apps/web/src/locales/fr/settings.json",
    "apps/web/src/locales/fr/system.json",
    "apps/web/src/locales/fr/task.json",
    "apps/web/src/locales/ja/agents.json",
    "apps/web/src/locales/ja/chat.json",
    "apps/web/src/locales/ja/common.json",
    "apps/web/src/locales/ja/settings.json",
    "apps/web/src/locales/ja/system.json",
    "apps/web/src/locales/ja/task.json",
    "apps/web/src/locales/ko/agents.json",
    "apps/web/src/locales/ko/chat.json",
    "apps/web/src/locales/ko/common.json",
    "apps/web/src/locales/ko/settings.json",
    "apps/web/src/locales/ko/system.json",
    "apps/web/src/locales/ko/task.json",
    "apps/web/src/locales/pseudo/agents.json",
    "apps/web/src/locales/pseudo/chat.json",
    "apps/web/src/locales/pseudo/common.json",
    "apps/web/src/locales/pseudo/settings.json",
    "apps/web/src/locales/pseudo/system.json",
    "apps/web/src/locales/pseudo/task.json",
    "apps/web/src/locales/pt-pt/agents.json",
    "apps/web/src/locales/pt-pt/chat.json",
    "apps/web/src/locales/pt-pt/common.json",
    "apps/web/src/locales/pt-pt/settings.json",
    "apps/web/src/locales/pt-pt/system.json",
    "apps/web/src/locales/pt-pt/task.json",
    "apps/web/src/locales/zh-cn/agents.json",
    "apps/web/src/locales/zh-cn/chat.json",
    "apps/web/src/locales/zh-cn/common.json",
    "apps/web/src/locales/zh-cn/settings.json",
    "apps/web/src/locales/zh-cn/system.json",
    "apps/web/src/locales/zh-cn/task.json",
    "apps/web/src/locales/zh-hk/agents.json",
    "apps/web/src/locales/zh-hk/chat.json",
    "apps/web/src/locales/zh-hk/common.json",
    "apps/web/src/locales/zh-hk/settings.json",
    "apps/web/src/locales/zh-hk/system.json",
    "apps/web/src/locales/zh-hk/task.json",
    "apps/web/src/locales/zh-tw/agents.json",
    "apps/web/src/locales/zh-tw/chat.json",
    "apps/web/src/locales/zh-tw/common.json",
    "apps/web/src/locales/zh-tw/settings.json",
    "apps/web/src/locales/zh-tw/system.json",
    "apps/web/src/locales/zh-tw/task.json",
    "docs/public/agents-and-profiles.md",
    "docs/public/coordination.md",
    "docs/public/operations.md",
    "docs/public/sessions-and-review.md",
    "docs/public/use-kandev.md"
  ],
  "scenarios": [
    {
      "id": "safe-delivery",
      "ac": [
        "AC-UI-COMPOSER-SEND-NOW-001.3",
        "AC-UI-COMPOSER-SEND-NOW-001.5",
        "AC-UI-COMPOSER-SEND-NOW-001.6"
      ],
      "owner": "01-composer-send-now",
      "setup": "Sessions that run, are idle, start, wait for an answer, are being cancelled or work in the background. A queue that accepts or refuses the message, and a replacement that succeeds, is refused, or comes after ordinary delivery.",
      "action": "Submit a draft with Send now.",
      "expected": "Only a replaceable turn is replaced, with the entry the queue named. A refused replacement keeps the message queued and says so. A refused admission leaves the turn alone.",
      "check": "Run the web tests of the message handler, the queue hooks, the input area and the composer hooks.",
      "surfaces": []
    },
    {
      "id": "menu-and-key",
      "ac": [
        "AC-UI-COMPOSER-SEND-NOW-001.1",
        "AC-UI-COMPOSER-SEND-NOW-001.2",
        "AC-UI-COMPOSER-SEND-NOW-001.4",
        "AC-UI-COMPOSER-SEND-NOW-001.7",
        "AC-UI-COMPOSER-SEND-NOW-001.8"
      ],
      "owner": "01-composer-send-now",
      "setup": "The send button on a fine pointer and on touch, with and without a turn to replace, and the editor with both submit keys.",
      "action": "Hover, click, hold, press the arrow keys and the shortcut, and record other shortcuts.",
      "expected": "UI-01 and UI-03. The menu opens only for a moving pointer, a long press or an arrow key, takes no focus on hover, and never swallows a normal click. The shortcut follows its setting and never takes the submit key.",
      "check": "Run the web tests of the menu, the toolbar, the editor and the shortcut settings, with typecheck, lint and locale checks.",
      "surfaces": []
    },
    {
      "id": "correct-a-running-agent",
      "ac": [
        "AC-UI-COMPOSER-SEND-NOW-001.1",
        "AC-UI-COMPOSER-SEND-NOW-001.2",
        "AC-UI-COMPOSER-SEND-NOW-001.3",
        "AC-UI-COMPOSER-SEND-NOW-001.4",
        "AC-UI-COMPOSER-SEND-NOW-001.5",
        "AC-UI-COMPOSER-SEND-NOW-001.6",
        "AC-UI-COMPOSER-SEND-NOW-001.7",
        "AC-UI-COMPOSER-SEND-NOW-001.8"
      ],
      "owner": "01-composer-send-now",
      "setup": "A turn that works for 90 seconds, one queued message, an image attachment, the steering toggle on, and an emulated phone.",
      "action": "Queue with a click, then send now from the menu, with the arrow keys and with the shortcut under both submit keys. Refuse the replacement once.",
      "expected": "UI-01 and UI-02 are shown. The new message starts the next turn long before the first one would have ended, and the queued message follows. After a refusal the message is in the queue and a notice says so.",
      "check": "Run composer-send-now.spec.ts, mobile-composer-send-now.spec.ts, mid-turn-steering.spec.ts and keyboard-shortcuts.spec.ts, with the existing queue, focus and IME tests as controls. Inspect the captures against UI-01, UI-02 and the shared UI review.",
      "surfaces": [
        "desktop/send-menu",
        "phone/send-menu"
      ]
    }
  ]
}
```

## Verification

Run from the repository root.

```bash
(cd apps/web && TZ=UTC pnpm exec vitest run --maxWorkers=3 components/task/chat components/task/task-chat-panel components/task/workflow-move components/quick-chat components/runs components/settings/keyboard components/keyboard hooks/domains/session hooks/domains/comments hooks/domains/kanban hooks/use-message-handler lib/keyboard lib/plugins lib/api/domains/queue app/office/tasks)
(cd apps/web && pnpm run typecheck && pnpm run lint && pnpm run i18n:check)
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --reuse-build --project chromium e2e/tests/chat/composer-send-now.spec.ts -- --retries=0)
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --reuse-build --project mobile-chrome e2e/tests/chat/mobile-composer-send-now.spec.ts -- --retries=0)
(cd apps/web && pnpm e2e:run --host --reuse-build --shards 2 --project chromium e2e/tests/chat/message-queue.spec.ts e2e/tests/chat/mid-turn-steering.spec.ts e2e/tests/settings/keyboard-shortcuts.spec.ts e2e/tests/chat/composer-focus-after-send.spec.ts e2e/tests/chat/composer-ime-submit.spec.ts -- --retries=0)
(cd apps/web && pnpm e2e:run --host --reuse-build --project mobile-chrome e2e/tests/chat/mobile-message-queue-management.spec.ts e2e/tests/chat/mobile-composer-focus-after-send.spec.ts -- --retries=0)
git diff --check
```

## Files likely touched

- The files in the scenario inputs.

## Dependencies

None.

## Risks

- The two steps are two requests. The first one is durable, so the worst outcome is an
  ordinary queued message.

## Parallelism

`sequential`

## Inputs

- [Requirement](../../specs/ui/requirements/composer-send-now.md) and
  [design](../../specs/ui/system-design/composer-send-now.md).
- [Send Queued Messages Now](../../specs/ui/requirements/message-queue-send-now.md): what replacing a turn means.
- `apps/web/components/task/workflow-move-proceed-button.tsx`: the pattern for hover and long press.

## Results

```json
[]
```
