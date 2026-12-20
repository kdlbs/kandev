---
id: "01-agent-defaults"
specification_version: 1
title: "Retire both switches and preserve launch compatibility"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-ACP-V2-001
  - REQ-AGENTS-ACP-V2-003
  - REQ-AGENTS-OPENCODE-PLUGIN-001
  - REQ-AGENTS-OPENCODE-PLUGIN-004
acceptance_criteria:
  - AC-AGENTS-ACP-V2-001.2
  - AC-AGENTS-ACP-V2-001.3
  - AC-AGENTS-ACP-V2-003.2
  - AC-AGENTS-ACP-V2-003.3
  - AC-AGENTS-OPENCODE-PLUGIN-001.1
  - AC-AGENTS-OPENCODE-PLUGIN-001.3
  - AC-AGENTS-OPENCODE-PLUGIN-001.6
  - AC-AGENTS-OPENCODE-PLUGIN-001.7
  - AC-AGENTS-OPENCODE-PLUGIN-004.2
  - AC-AGENTS-OPENCODE-PLUGIN-004.7
  - AC-AGENTS-OPENCODE-PLUGIN-004.8
  - AC-AGENTS-ACP-V2-001.1
  - AC-AGENTS-OPENCODE-PLUGIN-004.1
system_design:
  - ../../specs/agents/system-design/acp-v2-preview.md
  - ../../specs/agents/system-design/opencode-kandev-plugin.md
---

# Task 01: Retire both switches and preserve launch compatibility

## Summary

Retire both switches and preserve launch compatibility. Preserve ordinary chat when the peer lacks optional capabilities.

## In scope

Remove both live identities from profiles, config, registry, boot payload,
web defaults, card special cases and every locale. Append retired pairs,
preserve stale rows, and replace any flag-specific restart fixture with a
live restart-required control. Update both public guides and obsolete links.
Check all env, JSON and key references including scripts and mocks.

Remove the lifecycle setter, rollback-only prompt fences and plugin enable
parameter through startup, instance, promotion and executor paths. Keep
per-launch preference, task and auth checks, runtime evidence, handshake,
lease replacement and executable choice. Verify older helper compatibility
and existing shell and scheduled behavior. Keep unrelated capability gates.

## Out of scope

Protocol expansion to new executor types, runtime upgrades and usage billing changes.

## Acceptance

- Eligible launches offer v2. Legacy gets one fresh v1 and same ID. Ambiguity stops. Retained sessions accept once.
- One eligible lease per fresh process. Old lease revoked. No injection on adoption or ineligible launches. Ordinary chat survives failure.
- Both controls absent. Old keys inert. Live restart behavior still works.

## ASCII UI preview

[Full preview](plan.md#ascii-ui-preview)

### UI-01 Feature Toggles

Settings > System on desktop and phone, after upgrade (AC-AGENTS-ACP-V2-001.1 and AC-AGENTS-OPENCODE-PLUGIN-004.1).

```text
Before                    After
Feature Toggles           Feature Toggles
  ACP v2 preview  [ ]       Other live toggle  [ ]
  OpenCode plugin [ ]
  Other live toggle [ ]
```

Remove both cards and their pending restart notices. Keep the remaining
scrolling list, order and controls. The neighboring label is illustrative.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".changelog/pr-6036.json",
    "apps/backend/cmd/mock-agent/acp_preview.go",
    "apps/backend/cmd/mock-agent/acp_preview_compat.go",
    "apps/backend/cmd/mock-agent/acp_preview_compat_test.go",
    "apps/backend/cmd/mock-agent/acp_preview_script.go",
    "apps/backend/cmd/mock-agent/acp_preview_script_test.go",
    "apps/backend/cmd/mock-agent/context_window_script.go",
    "apps/backend/cmd/mock-agent/context_window_script_test.go",
    "apps/backend/cmd/mock-agent/main.go",
    "apps/backend/cmd/mock-agent/mcp_client.go",
    "apps/backend/cmd/mock-agent/script.go",
    "apps/backend/internal/agent/runtime/lifecycle/acp_preview.go",
    "apps/backend/internal/agent/runtime/lifecycle/acp_preview_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/event_types.go",
    "apps/backend/internal/agent/runtime/lifecycle/events.go",
    "apps/backend/internal/agent/runtime/lifecycle/events_context_window_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_backend.go",
    "apps/backend/internal/agent/runtime/lifecycle/fallback_opencode_options_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_events.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_execution.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_launch.go",
    "apps/backend/internal/agent/runtime/lifecycle/opencode_plugin_runtime.go",
    "apps/backend/internal/agent/runtime/lifecycle/opencode_plugin_runtime_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/session.go",
    "apps/backend/internal/agentctl/server/adapter/adapter.go",
    "apps/backend/internal/agentctl/server/adapter/e2e/llm_proxy_qualification_layers_test.go",
    "apps/backend/internal/agentctl/server/adapter/e2e/llm_proxy_qualification_run_test.go",
    "apps/backend/internal/agentctl/server/adapter/e2e/llm_proxy_qualification_test.go",
    "apps/backend/internal/agentctl/server/adapter/e2e/opencode_plugin_context_test.go",
    "apps/backend/internal/agentctl/server/adapter/e2e/opencode_plugin_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_copilot_native.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_updates.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/opencode_plugin_claims.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/opencode_plugin_context.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/opencode_plugin_context_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/adapter.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/compaction.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/compaction_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/configuration_command.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/configuration_command_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/opencode_plugin_context.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/opencode_plugin_context_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/opencode_plugin_scheduled.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/prompt.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/prompt_attachments_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/prompt_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/session.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/settings.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/shell_output.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/shell_output_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/tools.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/updates.go",
    "apps/backend/internal/agentctl/server/adapter/transport/shared/context_window_ownership.go",
    "apps/backend/internal/agentctl/server/adapter/transport/shared/context_window_ownership_test.go",
    "apps/backend/internal/agentctl/server/config/config.go",
    "apps/backend/internal/agentctl/server/opencodeplugin/assets/artifact.json",
    "apps/backend/internal/agentctl/server/opencodeplugin/assets/index.mjs",
    "apps/backend/internal/agentctl/server/opencodeplugin/context_window.go",
    "apps/backend/internal/agentctl/server/opencodeplugin/context_window_test.go",
    "apps/backend/internal/agentctl/server/opencodeplugin/host.go",
    "apps/backend/internal/agentctl/server/opencodeplugin/host_test.go",
    "apps/backend/internal/agentctl/server/opencodeplugin/limits.go",
    "apps/backend/internal/agentctl/server/opencodeplugin/registry.go",
    "apps/backend/internal/agentctl/server/opencodeplugin/registry_test.go",
    "apps/backend/internal/agentctl/server/opencodeplugin/scheduled_turns.go",
    "apps/backend/internal/agentctl/server/process/acp_preview.go",
    "apps/backend/internal/agentctl/server/process/acp_preview_test.go",
    "apps/backend/internal/agentctl/server/process/manager.go",
    "apps/backend/internal/agentctl/server/process/opencode_context_binding_test.go",
    "apps/backend/internal/agentctl/server/process/opencode_plugin_context.go",
    "apps/backend/internal/agentctl/server/process/opencode_plugin_delivery.go",
    "apps/backend/internal/agentctl/server/process/opencode_plugin_delivery_test.go",
    "apps/backend/internal/agentctl/server/process/opencode_plugin_launch.go",
    "apps/backend/internal/agentctl/server/process/opencode_plugin_launch_test.go",
    "apps/backend/internal/agentctl/types/streams/agent.go",
    "apps/backend/internal/backendapp/agents.go",
    "apps/backend/internal/common/config/agentctl.go",
    "apps/backend/internal/common/config/config.go",
    "apps/backend/internal/common/config/opencode_plugin_test.go",
    "apps/backend/internal/common/opencodeplugin/version.go",
    "apps/backend/internal/common/opencodeplugin/version_test.go",
    "apps/backend/internal/orchestrator/context_window_budget_test.go",
    "apps/backend/internal/orchestrator/event_handlers_git.go",
    "apps/backend/internal/orchestrator/watcher/context_window_test.go",
    "apps/backend/internal/orchestrator/watcher/watcher.go",
    "apps/backend/internal/profiles/opencode_plugin_test.go",
    "apps/backend/internal/profiles/profiles.yaml",
    "apps/backend/internal/runtimeflags/registry.go",
    "apps/backend/internal/runtimeflags/registry_test.go",
    "apps/backend/internal/runtimeflags/service_test.go",
    "apps/backend/internal/task/repository/sqlite/context_window_query.go",
    "apps/backend/internal/task/repository/sqlite/postgres_context_window_test.go",
    "apps/backend/internal/task/repository/sqlite/session.go",
    "apps/backend/internal/task/repository/sqlite/session_context_window_test.go",
    "apps/packages/opencode-plugin/package.json",
    "apps/packages/opencode-plugin/src/behaviors/context-window.ts",
    "apps/packages/opencode-plugin/src/behaviors/registry.ts",
    "apps/packages/opencode-plugin/src/core/core.ts",
    "apps/packages/opencode-plugin/src/core/outbox.ts",
    "apps/packages/opencode-plugin/src/index.ts",
    "apps/packages/opencode-plugin/src/protocol.ts",
    "apps/packages/opencode-plugin/test/context-window.test.mjs",
    "apps/packages/opencode-plugin/test/outbox.test.mjs",
    "apps/packages/opencode-plugin/test/registry.test.mjs",
    "apps/web/components/settings/system/feature-toggle-card.tsx",
    "apps/web/e2e/helpers/acp-prompt-error-continuity.ts",
    "apps/web/e2e/helpers/claude-shell-identity.ts",
    "apps/web/e2e/helpers/incremental-shell-output.ts",
    "apps/web/e2e/helpers/legacy-mock-agent.ts",
    "apps/web/e2e/tests/chat/acp-v2-preview.spec.ts",
    "apps/web/e2e/tests/chat/agent-goal.spec.ts",
    "apps/web/e2e/tests/chat/busy-signal.spec.ts",
    "apps/web/e2e/tests/chat/cancel-turn-availability.spec.ts",
    "apps/web/e2e/tests/chat/context-window-source-helpers.ts",
    "apps/web/e2e/tests/chat/context-window-source.spec.ts",
    "apps/web/e2e/tests/chat/copilot-interrupted-tool-notice.spec.ts",
    "apps/web/e2e/tests/chat/copilot-managed-plugins-warning.spec.ts",
    "apps/web/e2e/tests/chat/copilot-native-compaction.spec.ts",
    "apps/web/e2e/tests/chat/copilot-skill-budget-warning.spec.ts",
    "apps/web/e2e/tests/chat/empty-turn.spec.ts",
    "apps/web/e2e/tests/chat/mid-turn-attachment.spec.ts",
    "apps/web/e2e/tests/chat/mid-turn-steering.spec.ts",
    "apps/web/e2e/tests/chat/mobile-agent-goal.spec.ts",
    "apps/web/e2e/tests/chat/mobile-busy-signal.spec.ts",
    "apps/web/e2e/tests/chat/mobile-cancel-turn-availability.spec.ts",
    "apps/web/e2e/tests/chat/mobile-context-window-source.spec.ts",
    "apps/web/e2e/tests/chat/mobile-copilot-interrupted-tool-notice.spec.ts",
    "apps/web/e2e/tests/chat/mobile-copilot-managed-plugins-warning.spec.ts",
    "apps/web/e2e/tests/chat/mobile-copilot-native-compaction.spec.ts",
    "apps/web/e2e/tests/chat/mobile-copilot-skill-budget-warning.spec.ts",
    "apps/web/e2e/tests/chat/mobile-empty-turn.spec.ts",
    "apps/web/e2e/tests/chat/mobile-prompt-suggestions.spec.ts",
    "apps/web/e2e/tests/chat/mobile-quick-chat-cancel-palette.spec.ts",
    "apps/web/e2e/tests/chat/mobile-subagent.spec.ts",
    "apps/web/e2e/tests/chat/ordered-context-window-fixture.ts",
    "apps/web/e2e/tests/chat/prompt-suggestions.spec.ts",
    "apps/web/e2e/tests/chat/queue-after-background-followup.spec.ts",
    "apps/web/e2e/tests/chat/quick-chat-cancel-palette.spec.ts",
    "apps/web/e2e/tests/chat/subagent.spec.ts",
    "apps/web/e2e/tests/session/acp-v2-notification-recovery.spec.ts",
    "apps/web/e2e/tests/session/delayed-capacity-retries.spec.ts",
    "apps/web/e2e/tests/session/delivery-retention.spec.ts",
    "apps/web/e2e/tests/session/dynamic-unclassified-fallback.spec.ts",
    "apps/web/e2e/tests/session/mobile-acp-v2-notification-recovery.spec.ts",
    "apps/web/e2e/tests/session/mobile-delayed-capacity-retries.spec.ts",
    "apps/web/e2e/tests/session/mobile-delivery-retention.spec.ts",
    "apps/web/e2e/tests/session/mobile-dynamic-unclassified-fallback.spec.ts",
    "apps/web/e2e/tests/session/mobile-opencode-capacity-retry.spec.ts",
    "apps/web/e2e/tests/session/mobile-provider-interruption-continuation.spec.ts",
    "apps/web/e2e/tests/session/mobile-provider-response-retry.spec.ts",
    "apps/web/e2e/tests/session/mobile-transient-retry.spec.ts",
    "apps/web/e2e/tests/session/mobile-transient-turn-runtime-continuity.spec.ts",
    "apps/web/e2e/tests/session/opencode-capacity-retry.spec.ts",
    "apps/web/e2e/tests/session/provider-interruption-continuation.spec.ts",
    "apps/web/e2e/tests/session/provider-response-retry.spec.ts",
    "apps/web/e2e/tests/session/transient-retry.spec.ts",
    "apps/web/e2e/tests/session/transient-turn-runtime-continuity.spec.ts",
    "apps/web/e2e/tests/settings/candidate-flags.spec.ts",
    "apps/web/e2e/tests/settings/feature-toggles-restart-helpers.ts",
    "apps/web/e2e/tests/settings/feature-toggles-restart.spec.ts",
    "apps/web/e2e/tests/settings/mobile-feature-toggles-restart.spec.ts",
    "apps/web/e2e/tests/task/claude-background-shell-output.spec.ts",
    "apps/web/e2e/tests/task/claude-background-terminal-exit.spec.ts",
    "apps/web/e2e/tests/task/claude-monitor-lifecycle.spec.ts",
    "apps/web/e2e/tests/task/mobile-claude-background-terminal-exit.spec.ts",
    "apps/web/e2e/tests/task/mobile-claude-monitor-lifecycle.spec.ts",
    "apps/web/e2e/tests/task/mobile-opencode-background-work.spec.ts",
    "apps/web/e2e/tests/task/opencode-background-work.spec.ts",
    "apps/web/lib/state/slices/features/features-contract.test.ts",
    "apps/web/lib/state/slices/features/types.ts",
    "apps/web/src/locales/en/system.json",
    "apps/web/src/locales/fr/system.json",
    "apps/web/src/locales/ja/system.json",
    "apps/web/src/locales/ko/system.json",
    "apps/web/src/locales/pseudo/system.json",
    "apps/web/src/locales/pt-pt/system.json",
    "apps/web/src/locales/zh-cn/system.json",
    "apps/web/src/locales/zh-hk/system.json",
    "apps/web/src/locales/zh-tw/system.json",
    "docs/public/agents-and-profiles.md",
    "docs/public/configuration.md",
    "docs/specs/agents/README.md",
    "docs/specs/agents/requirements/acp-v2-preview.md",
    "docs/specs/agents/requirements/opencode-kandev-plugin.md",
    "docs/specs/agents/system-design/acp-v2-preview.md",
    "docs/specs/agents/system-design/opencode-kandev-plugin.md"
  ],
  "scenarios": [
    {
      "id": "negotiate",
      "ac": [
        "AC-AGENTS-ACP-V2-001.2",
        "AC-AGENTS-ACP-V2-001.3",
        "AC-AGENTS-ACP-V2-003.2",
        "AC-AGENTS-ACP-V2-003.3"
      ],
      "setup": "Local task with saved ID and legacy, v2 and malformed peers",
      "action": "Launch, promote, restore and adopt. Send one prompt after restart.",
      "expected": "Eligible launches offer v2. Legacy gets one fresh v1 and same ID. Ambiguity stops. Retained sessions accept once.",
      "check": "TestLocalACPSelection, TestLegacyRestart and TestRetainedACPAdmission with process and submission counts",
      "surfaces": [],
      "risk": "high",
      "cadence": "early",
      "owner": "01-agent-defaults"
    },
    {
      "id": "plugin-launch",
      "ac": [
        "AC-AGENTS-OPENCODE-PLUGIN-001.1",
        "AC-AGENTS-OPENCODE-PLUGIN-001.3",
        "AC-AGENTS-OPENCODE-PLUGIN-001.6",
        "AC-AGENTS-OPENCODE-PLUGIN-001.7",
        "AC-AGENTS-OPENCODE-PLUGIN-004.2",
        "AC-AGENTS-OPENCODE-PLUGIN-004.7",
        "AC-AGENTS-OPENCODE-PLUGIN-004.8"
      ],
      "setup": "Managed and native versions, remote executor configs, user plugin and incompatible peer",
      "action": "Start, fail handshake, fall back and adopt",
      "expected": "One eligible lease per fresh process. Old lease revoked. No injection on adoption or ineligible launches. Ordinary chat survives failure.",
      "check": "TestOpenCodePluginRuntimeEligibility, TestOpenCodePluginLaunch and TestLegacyRestartReplacesLaunchScopedPluginLease",
      "surfaces": [],
      "risk": "standard",
      "cadence": "focused",
      "owner": "01-agent-defaults"
    },
    {
      "id": "retire",
      "ac": [
        "AC-AGENTS-ACP-V2-001.1",
        "AC-AGENTS-OPENCODE-PLUGIN-004.1"
      ],
      "setup": "All profiles with both old false env values and persisted overrides plus an unrelated live flag",
      "action": "Restart, inspect API, try stale writes and open Settings on both layouts",
      "expected": "Both controls absent. Old keys inert. Live restart behavior still works.",
      "check": "TestGraduatedAgentDefaults, features contract and managed settings Playwright",
      "surfaces": [
        "desktop/settings",
        "phone/settings"
      ],
      "risk": "standard",
      "cadence": "focused",
      "owner": "01-agent-defaults"
    }
  ]
}
```

## Verification

A fallback could create a second prompt or leak the first plugin lease. Record both process IDs, lease revocation, saved conversation ID and one submission. Save sanitized test output, observed versions, and desktop
and phone screenshots for each named surface. Reject skipped or empty runs.
Add any newly touched inputs to the manifest before collecting proof.

```bash
set -e
(cd apps && pnpm install --frozen-lockfile)
(cd apps/backend && go test -tags fts5 ./internal/runtimeflags ./internal/common/config ./internal/profiles -count=1)
(cd apps/backend && go test -tags fts5 ./internal/agent/runtime/lifecycle ./internal/agentctl/server/process ./internal/agentctl/server/config -run 'ACP|LegacyRestart|OpenCodePlugin' -count=1)
(cd apps && pnpm --filter @kandev/web test -- lib/state/slices/features/features-contract.test.ts)
(cd apps/web && pnpm run typecheck && pnpm run lint)
pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/settings/feature-toggles-restart.spec.ts tests/settings/candidate-flags.spec.ts
pnpm --dir apps/web e2e:run --host --shards 1 --project mobile-chrome tests/settings/mobile-feature-toggles-restart.spec.ts
node scripts/validate-public-docs.mjs
git diff --check
```

## Files likely touched

- `apps/backend/internal/profiles/profiles.yaml`
- `apps/backend/internal/profiles/opencode_plugin_test.go`
- `apps/backend/internal/runtimeflags/registry.go`
- `apps/backend/internal/runtimeflags/registry_test.go`
- `apps/backend/internal/runtimeflags/service_test.go`
- `apps/backend/internal/common/config/config.go`
- `apps/backend/internal/common/config/agentctl.go`
- `apps/backend/internal/common/config/opencode_plugin_test.go`
- `apps/backend/internal/backendapp/agents.go`
- `apps/backend/internal/agent/runtime/lifecycle/session.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_backend.go`
- `apps/backend/internal/agent/runtime/lifecycle/acp_preview.go`
- `apps/backend/internal/agent/runtime/lifecycle/acp_preview_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_launch.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_execution.go`
- `apps/backend/internal/agent/runtime/lifecycle/opencode_plugin_runtime.go`
- `apps/backend/internal/agent/runtime/lifecycle/opencode_plugin_runtime_test.go`
- `apps/backend/internal/agentctl/server/config/config.go`
- `apps/backend/internal/agentctl/server/process/acp_preview.go`
- `apps/backend/internal/agentctl/server/process/acp_preview_test.go`
- `apps/backend/internal/agentctl/server/process/opencode_plugin_launch.go`
- `apps/backend/internal/agentctl/server/process/opencode_plugin_launch_test.go`
- `apps/backend/internal/agentctl/server/adapter/e2e/opencode_plugin_test.go`
- `apps/web/lib/state/slices/features/types.ts`
- `apps/web/lib/state/slices/features/features-contract.test.ts`
- `apps/web/components/settings/system/feature-toggle-card.tsx`
- `apps/web/e2e/tests/settings/feature-toggles-restart.spec.ts`
- `apps/web/e2e/tests/settings/mobile-feature-toggles-restart.spec.ts`
- `apps/web/e2e/tests/settings/feature-toggles-restart-helpers.ts`
- `apps/web/e2e/tests/settings/candidate-flags.spec.ts`
- `apps/web/src/locales/en/system.json`
- `apps/web/src/locales/fr/system.json`
- `apps/web/src/locales/ja/system.json`
- `apps/web/src/locales/ko/system.json`
- `apps/web/src/locales/pseudo/system.json`
- `apps/web/src/locales/pt-pt/system.json`
- `apps/web/src/locales/zh-cn/system.json`
- `apps/web/src/locales/zh-hk/system.json`
- `apps/web/src/locales/zh-tw/system.json`
- `docs/public/configuration.md`
- `docs/public/agents-and-profiles.md`

## Dependencies

None.

## Risks

A fallback could create a second prompt or leak the first plugin lease. Record both process IDs, lease revocation, saved conversation ID and one submission.

## Parallelism

sequential

## Inputs

Use the linked designs and the scenario manifest above. Run in an isolated
workspace with Go, pnpm and managed Playwright. Packaged tests require npm
access to exact CLI versions and an isolated local provider stub.

## Results

Implementation and verification checks passed on the final working tree. Evidence files and hashes are retained beside the captures.

```json
[
{"id":"negotiate","attempt":1,"revision":"b5d683e292bd3982a079a3bc94d930c2961cdced-dirty","observed":"TestLocalACPSelection, TestLegacyRestart and TestRetainedACPAdmission passed on the final tree. Eligible local launches offered ACP v2, legacy peers kept one fresh v1 retry with the saved ID, ambiguity failed closed, and retained sessions accepted admission once.","digest":"4292264f198521d575d8ec563c79b37df3162620663dae9d0aaafa20ee1de100","verdict":"pass","evidence":["docs/plans/opencode-context-and-acp-defaults/evidence/task01-lifecycle-process.txt"],"sha256":{"docs/plans/opencode-context-and-acp-defaults/evidence/task01-lifecycle-process.txt":"17c0e28cedcae9abdd058548695126c95ce1401ca567aed543a1d976b688a744"}},
{"id":"plugin-launch","attempt":1,"revision":"b5d683e292bd3982a079a3bc94d930c2961cdced-dirty","observed":"Runtime eligibility, launch and lease replacement tests passed for managed and native versions, fallback and adoption. The real packaged run also passed OpenCode 2.2.0 and 2.4.2 shell outcomes plus the scheduled-turn case, preserving ordinary chat and existing shell/scheduled behavior.","digest":"4292264f198521d575d8ec563c79b37df3162620663dae9d0aaafa20ee1de100","verdict":"pass","evidence":["docs/plans/opencode-context-and-acp-defaults/evidence/task01-lifecycle-process.txt","docs/plans/opencode-context-and-acp-defaults/evidence/task01-runtimeflags-profiles.txt","docs/plans/opencode-context-and-acp-defaults/evidence/task02-real-e2e.txt"],"sha256":{"docs/plans/opencode-context-and-acp-defaults/evidence/task01-lifecycle-process.txt":"17c0e28cedcae9abdd058548695126c95ce1401ca567aed543a1d976b688a744","docs/plans/opencode-context-and-acp-defaults/evidence/task01-runtimeflags-profiles.txt":"66a8437f48a5656f45ab2a05276d07569cfe6ed5217d814719f963f2a4bbe9d9","docs/plans/opencode-context-and-acp-defaults/evidence/task02-real-e2e.txt":"5fe9b47d578fdd12e1a47c3d6b7e85420113f6d4e51a7884fdb89b17af36d010"}},
{"id":"retire","attempt":1,"revision":"b5d683e292bd3982a079a3bc94d930c2961cdced-dirty","observed":"TestGraduatedAgentDefaults and the features contract test passed, confirming both retired identities are inert while unrelated live restart flags remain. Managed chromium passed 7/7 settings tests and mobile-chrome passed 3/3; desktop and phone captures were inspected and contain no retired ACP v2 or OpenCode plugin cards or restart notices.","digest":"4292264f198521d575d8ec563c79b37df3162620663dae9d0aaafa20ee1de100","verdict":"pass","evidence":["docs/plans/opencode-context-and-acp-defaults/evidence/task01-runtimeflags-profiles.txt","docs/plans/opencode-context-and-acp-defaults/evidence/task01-web-contract.txt","docs/plans/opencode-context-and-acp-defaults/evidence/task01-web-typecheck-lint.txt","docs/plans/opencode-context-and-acp-defaults/evidence/task01-pnpm-install.txt","docs/plans/opencode-context-and-acp-defaults/evidence/task01-e2e-desktop-settings.txt","docs/plans/opencode-context-and-acp-defaults/evidence/task01-e2e-mobile-settings.txt","docs/plans/opencode-context-and-acp-defaults/evidence/public-docs.txt","docs/plans/opencode-context-and-acp-defaults/evidence/spec-validation.txt","docs/plans/opencode-context-and-acp-defaults/evidence/git-diff-check.txt","docs/plans/opencode-context-and-acp-defaults/evidence/desktop/desktop-settings.png","docs/plans/opencode-context-and-acp-defaults/evidence/mobile/phone-settings.png"],"review":{"desktop/settings":{"capture":"docs/plans/opencode-context-and-acp-defaults/evidence/desktop/desktop-settings.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The Feature Toggles list keeps its existing card structure and controls; the retired ACP v2 and OpenCode plugin cards are absent.","visual":"Desktop cards keep aligned spacing and readable controls without clipping or retired restart notices."},"phone/settings":{"capture":"docs/plans/opencode-context-and-acp-defaults/evidence/mobile/phone-settings.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The phone Feature Toggles list keeps full-width experimental cards and touch-sized controls without adding a new control.","visual":"Cards fit the narrow viewport with readable typography and no horizontal overflow or retired notices."}},"sha256":{"docs/plans/opencode-context-and-acp-defaults/evidence/desktop/desktop-settings.png":"79a2dc962c94c376087374fb08046146a03ab6a6d763aa39a6cf52dade18d21c","docs/plans/opencode-context-and-acp-defaults/evidence/git-diff-check.txt":"f6a7d2113895ff7c42d5ce1b8ed901898e65102abf499b98eebd4c7ba5a0c7a2","docs/plans/opencode-context-and-acp-defaults/evidence/mobile/phone-settings.png":"54460ead3ecca5a6c400098a4090be3e4a95ca0badedf07335e134225cdba757","docs/plans/opencode-context-and-acp-defaults/evidence/public-docs.txt":"ad94bca633a67dfb0523c9f471165c53bf87867a1f927a2e2047381a6341c8e4","docs/plans/opencode-context-and-acp-defaults/evidence/spec-validation.txt":"5bdbfea943c1845a59f7eec845f560f05640ed274d664f79241c26e0acacbebc","docs/plans/opencode-context-and-acp-defaults/evidence/task01-e2e-desktop-settings.txt":"b2f2ceb736083cab0bf5ae59cdf93abaa82664d61f4ac4a9b18085f98a30deb5","docs/plans/opencode-context-and-acp-defaults/evidence/task01-e2e-mobile-settings.txt":"f34e31d39ab1ac56aad5c8735afff4c50d7f6f87edb8db678475388e57e3196d","docs/plans/opencode-context-and-acp-defaults/evidence/task01-pnpm-install.txt":"4dc0ff251d6ab3d7da76bbb148340d7fe3657aa8836ed2fd7454f45158e7ee06","docs/plans/opencode-context-and-acp-defaults/evidence/task01-runtimeflags-profiles.txt":"66a8437f48a5656f45ab2a05276d07569cfe6ed5217d814719f963f2a4bbe9d9","docs/plans/opencode-context-and-acp-defaults/evidence/task01-web-contract.txt":"d02440bce5c7d66ef37a580087ff04e417494260ea51866fd05e2488b7df954e","docs/plans/opencode-context-and-acp-defaults/evidence/task01-web-typecheck-lint.txt":"37d8abb8ae3cbd07966efe266f2821fda5cfe9553dce47d1aaf3e1ef47459d84"}},
{"id":"negotiate","attempt":2,"revision":"c44c4887bdac65ed5057541a2e6ade4f3a567004","observed":"Integrated tree preserved the approved feature patch. TestLocalACPSelection, TestLegacyRestart and TestRetainedACPAdmission passed: eligible local launches offered ACP v2, legacy peers kept one fresh v1 retry with the saved ID, ambiguity failed closed, and retained sessions accepted admission once.","digest":"915beeefe4747a5255da4a6eaf02cefb9dcf56b442ef080211862a584713a46c","verdict":"pass","resolution":"Merged main for the SSO workflow dependencies. Rechecked the affected paths against the integrated tree.","evidence":["docs/plans/opencode-context-and-acp-defaults/evidence/task01-lifecycle-process.txt","docs/plans/opencode-context-and-acp-defaults/evidence/main-sync/checks.txt"],"sha256":{"docs/plans/opencode-context-and-acp-defaults/evidence/main-sync/checks.txt":"935c97971434b14f02a290f279d49a2345ed190b7572486f0e00452d4901677d","docs/plans/opencode-context-and-acp-defaults/evidence/task01-lifecycle-process.txt":"17c0e28cedcae9abdd058548695126c95ce1401ca567aed543a1d976b688a744"}},
{"id":"plugin-launch","attempt":2,"revision":"c44c4887bdac65ed5057541a2e6ade4f3a567004","observed":"Runtime eligibility, launch and lease replacement tests passed on the merged tree for managed and native versions, fallback and adoption. Fresh real-CLI E2E passed OpenCode 2.2.0 and 2.4.2 shell outcomes and the scheduled-turn case, preserving ordinary chat and existing shell/scheduled behavior.","digest":"915beeefe4747a5255da4a6eaf02cefb9dcf56b442ef080211862a584713a46c","verdict":"pass","resolution":"Merged main for the SSO workflow dependencies. Rechecked the affected paths against the integrated tree.","evidence":["docs/plans/opencode-context-and-acp-defaults/evidence/task01-lifecycle-process.txt","docs/plans/opencode-context-and-acp-defaults/evidence/task01-runtimeflags-profiles.txt","docs/plans/opencode-context-and-acp-defaults/evidence/task02-real-e2e.txt","docs/plans/opencode-context-and-acp-defaults/evidence/main-sync/checks.txt"],"sha256":{"docs/plans/opencode-context-and-acp-defaults/evidence/main-sync/checks.txt":"935c97971434b14f02a290f279d49a2345ed190b7572486f0e00452d4901677d","docs/plans/opencode-context-and-acp-defaults/evidence/task01-lifecycle-process.txt":"17c0e28cedcae9abdd058548695126c95ce1401ca567aed543a1d976b688a744","docs/plans/opencode-context-and-acp-defaults/evidence/task01-runtimeflags-profiles.txt":"66a8437f48a5656f45ab2a05276d07569cfe6ed5217d814719f963f2a4bbe9d9","docs/plans/opencode-context-and-acp-defaults/evidence/task02-real-e2e.txt":"5fe9b47d578fdd12e1a47c3d6b7e85420113f6d4e51a7884fdb89b17af36d010"}},
{"id":"retire","attempt":2,"revision":"c44c4887bdac65ed5057541a2e6ade4f3a567004","observed":"TestGraduatedAgentDefaults, config/profile/runtimeflags tests and the features contract test passed on the merged tree. Fresh managed chromium desktop runs passed 7/7 settings and 4/4 context checks, and mobile-chrome passed 3/3 phone settings and 4/4 context checks; retained desktop and phone captures show no retired ACP v2 or OpenCode plugin cards or restart notices.","digest":"915beeefe4747a5255da4a6eaf02cefb9dcf56b442ef080211862a584713a46c","verdict":"pass","resolution":"Merged main for the SSO workflow dependencies. Rechecked the affected paths against the integrated tree.","evidence":["docs/plans/opencode-context-and-acp-defaults/evidence/task01-runtimeflags-profiles.txt","docs/plans/opencode-context-and-acp-defaults/evidence/task01-web-contract.txt","docs/plans/opencode-context-and-acp-defaults/evidence/task01-web-typecheck-lint.txt","docs/plans/opencode-context-and-acp-defaults/evidence/task01-pnpm-install.txt","docs/plans/opencode-context-and-acp-defaults/evidence/task01-e2e-desktop-settings.txt","docs/plans/opencode-context-and-acp-defaults/evidence/task01-e2e-mobile-settings.txt","docs/plans/opencode-context-and-acp-defaults/evidence/public-docs.txt","docs/plans/opencode-context-and-acp-defaults/evidence/spec-validation.txt","docs/plans/opencode-context-and-acp-defaults/evidence/git-diff-check.txt","docs/plans/opencode-context-and-acp-defaults/evidence/desktop/desktop-settings.png","docs/plans/opencode-context-and-acp-defaults/evidence/mobile/phone-settings.png","docs/plans/opencode-context-and-acp-defaults/evidence/main-sync/checks.txt"],"review":{"desktop/settings":{"capture":"docs/plans/opencode-context-and-acp-defaults/evidence/desktop/desktop-settings.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The Feature Toggles list keeps its existing card structure and controls; the retired ACP v2 and OpenCode plugin cards are absent.","visual":"Desktop cards keep aligned spacing and readable controls without clipping or retired restart notices."},"phone/settings":{"capture":"docs/plans/opencode-context-and-acp-defaults/evidence/mobile/phone-settings.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The phone Feature Toggles list keeps full-width experimental cards and touch-sized controls without adding a new control.","visual":"Cards fit the narrow viewport with readable typography and no horizontal overflow or retired notices."}},"sha256":{"docs/plans/opencode-context-and-acp-defaults/evidence/desktop/desktop-settings.png":"79a2dc962c94c376087374fb08046146a03ab6a6d763aa39a6cf52dade18d21c","docs/plans/opencode-context-and-acp-defaults/evidence/git-diff-check.txt":"f6a7d2113895ff7c42d5ce1b8ed901898e65102abf499b98eebd4c7ba5a0c7a2","docs/plans/opencode-context-and-acp-defaults/evidence/main-sync/checks.txt":"935c97971434b14f02a290f279d49a2345ed190b7572486f0e00452d4901677d","docs/plans/opencode-context-and-acp-defaults/evidence/mobile/phone-settings.png":"54460ead3ecca5a6c400098a4090be3e4a95ca0badedf07335e134225cdba757","docs/plans/opencode-context-and-acp-defaults/evidence/public-docs.txt":"ad94bca633a67dfb0523c9f471165c53bf87867a1f927a2e2047381a6341c8e4","docs/plans/opencode-context-and-acp-defaults/evidence/spec-validation.txt":"5bdbfea943c1845a59f7eec845f560f05640ed274d664f79241c26e0acacbebc","docs/plans/opencode-context-and-acp-defaults/evidence/task01-e2e-desktop-settings.txt":"b2f2ceb736083cab0bf5ae59cdf93abaa82664d61f4ac4a9b18085f98a30deb5","docs/plans/opencode-context-and-acp-defaults/evidence/task01-e2e-mobile-settings.txt":"f34e31d39ab1ac56aad5c8735afff4c50d7f6f87edb8db678475388e57e3196d","docs/plans/opencode-context-and-acp-defaults/evidence/task01-pnpm-install.txt":"4dc0ff251d6ab3d7da76bbb148340d7fe3657aa8836ed2fd7454f45158e7ee06","docs/plans/opencode-context-and-acp-defaults/evidence/task01-runtimeflags-profiles.txt":"66a8437f48a5656f45ab2a05276d07569cfe6ed5217d814719f963f2a4bbe9d9","docs/plans/opencode-context-and-acp-defaults/evidence/task01-web-contract.txt":"d02440bce5c7d66ef37a580087ff04e417494260ea51866fd05e2488b7df954e","docs/plans/opencode-context-and-acp-defaults/evidence/task01-web-typecheck-lint.txt":"37d8abb8ae3cbd07966efe266f2821fda5cfe9553dce47d1aaf3e1ef47459d84"}},
{"id":"negotiate","attempt":3,"revision":"5ac20550c10e671ab4c717caffa0936001d8abc4","observed":"Final-tree focused Go packages passed for lifecycle, agentctl config, process, opencodeplugin, ACP, ACP v2, shared and mock-agent, including TestLocalACPSelection, TestLegacyRestart, TestRetainedACPAdmission and the new preview delegation/cancel/error conversion tests. Managed Playwright passed ACP v2 preview (stream, cancel, restore), desktop ACP v2 notification recovery, Claude shell identity, Codex policy warning plus generic fallback prompt continuity, prompt suggestions, session notices and compaction. Changed-Go lint reported 0 issues; base drift had no overlapping paths or synthetic merge conflicts.","digest":"ff236316720594486b5400f58ea1c1f45ee338a86e125157b082bde13cbeb23f","verdict":"pass","resolution":"Address the Greptile mock-Agent P1/P2 findings by delegating ACP v2 preview scripts to the shared mock-agent executor with cancellation and MCP HTTP transport, and adding ACP v2 compaction/notice projection. Kept v2-specific E2E fixtures opted into preview while ordinary legacy-extension fixtures exercise recognizable v1 fallback.","evidence":["docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/base-drift.txt","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/go-focused.txt","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/go-lint.txt","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/e2e-acp-v2-preview.txt","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/e2e-acp-v2-notification.txt","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/e2e-claude-shell-identity.txt","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/e2e-acp-prompt-continuity.txt","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/e2e-prompt-suggestions.txt","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/e2e-session-notice.txt","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/e2e-compaction.txt"],"sha256":{"docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/base-drift.txt":"7c4128286499ba2892fd122752a4106878d55eb63d3ed60607cb24b39daddc5d","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/e2e-acp-prompt-continuity.txt":"0131e5c713d40d77cb157d119c62ab012a0f99944725da7a17c102130c01c30e","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/e2e-acp-v2-notification.txt":"0e3d9d0651a24b7db5fa671cf8cfbc5abbeaac9fd82b087f6d96ce9304a41ecc","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/e2e-acp-v2-preview.txt":"8b39eadff1c86bb82a7fb40dfeb0918285881e5bd98b23024d0d379ee018243e","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/e2e-claude-shell-identity.txt":"d825d70963bb1e3b1f2f1accad5e894be05bb270b3121263ab0bb199ffb34dde","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/e2e-compaction.txt":"6ad05458817b4de4d3454897b5292c0f56899a55fd57813e6d98188a00bb0fec","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/e2e-prompt-suggestions.txt":"5fc428b71ff33e6e38149da52c5c1fd65105bce2c91371c47cb0c5dda2d20c50","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/e2e-session-notice.txt":"09ef63c2860ce16f7cb9a42f7a287e8e9f3933bb0968cf7362c26a2f45b49d5e","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/go-focused.txt":"f157c0a7ad719bc265d5950646f4479db9de2d5e18b68a47c8d3e380c821faf1","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/go-lint.txt":"134e905ae01fd4e77a39555b8779279bffe3a3becf05b4666116b6c893c52761"}},
{"id":"plugin-launch","attempt":3,"revision":"5ac20550c10e671ab4c717caffa0936001d8abc4","observed":"Final-tree focused Go packages passed for lifecycle, config, process, opencodeplugin, ACP, ACP v2, shared and mock-agent; changed-Go lint reported 0 issues. Fresh real OpenCode CLI E2E passed v2.5.1 context first sample before tool step 2, 10s refresh while the turn stayed open, native precedence before complete, v2.4.2 ineligible ordinary chat, packaged shell outcomes for v2.2.0/v2.4.2 and the scheduled turn. Plugin typecheck, 79/79 tests, build and artifact verification passed with sha256 0cbd8defc9177e05da737f01a322b311926c55b20a2230d8f037ca7e9772e929.","digest":"ff236316720594486b5400f58ea1c1f45ee338a86e125157b082bde13cbeb23f","verdict":"pass","resolution":"Address the Greptile delayed-config finding by ordering OpenCode context binding delivery before prompt start: the host tracks the plugin-requested config revision and the manager waits for the next plugin config request within ConfigApplyBudget after enabling the behavior.","evidence":["docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/base-drift.txt","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/go-focused.txt","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/go-lint.txt","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/real-e2e.txt","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/plugin.txt","docs/plans/opencode-context-and-acp-defaults/evidence/task01-runtimeflags-profiles.txt"],"sha256":{"docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/base-drift.txt":"7c4128286499ba2892fd122752a4106878d55eb63d3ed60607cb24b39daddc5d","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/go-focused.txt":"f157c0a7ad719bc265d5950646f4479db9de2d5e18b68a47c8d3e380c821faf1","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/go-lint.txt":"134e905ae01fd4e77a39555b8779279bffe3a3becf05b4666116b6c893c52761","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/plugin.txt":"8df915228e5396e5afff74c8d7b1296699a9c0950194079227e42b2c424c41e5","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/real-e2e.txt":"aaba6349c4c2eccd4da81af478752a4811935425db542aaa7a79357a569248e2","docs/plans/opencode-context-and-acp-defaults/evidence/task01-runtimeflags-profiles.txt":"66a8437f48a5656f45ab2a05276d07569cfe6ed5217d814719f963f2a4bbe9d9"}},
{"id":"retire","attempt":3,"revision":"5ac20550c10e671ab4c717caffa0936001d8abc4","observed":"Web typecheck and oxlint passed on the final tree. Fresh Playwright runs passed prompt suggestions (6/6), session notices (3/3), context compaction, mid-turn steering (6/6) and the v2 opt-in journeys, confirming ordinary fixtures retain retired-control behavior and provider extensions. Retained desktop and phone settings captures still show no ACP v2 or OpenCode plugin cards or restart notices; changed-Go lint and git diff check passed.","digest":"ff236316720594486b5400f58ea1c1f45ee338a86e125157b082bde13cbeb23f","verdict":"pass","resolution":"Re-ran web formatting, typecheck and lint checks and fresh fallback/v2 Playwright journeys after fixture changes; retired settings controls and rendered UI sources are unchanged, so the prior desktop/phone captures and visual review remain valid.","evidence":["docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/base-drift.txt","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/go-lint.txt","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/web-typecheck-lint.txt","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/e2e-prompt-suggestions.txt","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/e2e-mid-turn-steering.txt","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/e2e-session-notice.txt","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/e2e-compaction.txt","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/git-diff-check.txt","docs/plans/opencode-context-and-acp-defaults/evidence/task01-runtimeflags-profiles.txt","docs/plans/opencode-context-and-acp-defaults/evidence/task01-web-contract.txt","docs/plans/opencode-context-and-acp-defaults/evidence/task01-pnpm-install.txt","docs/plans/opencode-context-and-acp-defaults/evidence/task01-e2e-desktop-settings.txt","docs/plans/opencode-context-and-acp-defaults/evidence/task01-e2e-mobile-settings.txt","docs/plans/opencode-context-and-acp-defaults/evidence/public-docs.txt","docs/plans/opencode-context-and-acp-defaults/evidence/spec-validation.txt"],"review":{"desktop/settings":{"capture":"docs/plans/opencode-context-and-acp-defaults/evidence/desktop/desktop-settings.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The Feature Toggles list keeps its existing card structure and controls; the retired ACP v2 and OpenCode plugin cards are absent.","visual":"Desktop cards keep aligned spacing and readable controls without clipping or retired restart notices."},"phone/settings":{"capture":"docs/plans/opencode-context-and-acp-defaults/evidence/mobile/phone-settings.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The phone Feature Toggles list keeps full-width experimental cards and touch-sized controls without adding a new control.","visual":"Cards fit the narrow viewport with readable typography and no horizontal overflow or retired notices."}},"sha256":{"docs/plans/opencode-context-and-acp-defaults/evidence/desktop/desktop-settings.png":"79a2dc962c94c376087374fb08046146a03ab6a6d763aa39a6cf52dade18d21c","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/base-drift.txt":"7c4128286499ba2892fd122752a4106878d55eb63d3ed60607cb24b39daddc5d","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/e2e-compaction.txt":"6ad05458817b4de4d3454897b5292c0f56899a55fd57813e6d98188a00bb0fec","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/e2e-mid-turn-steering.txt":"1f316b13fbfb632073b1648fa037d0956dee10d7a713f344be5453de69e3789f","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/e2e-prompt-suggestions.txt":"5fc428b71ff33e6e38149da52c5c1fd65105bce2c91371c47cb0c5dda2d20c50","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/e2e-session-notice.txt":"09ef63c2860ce16f7cb9a42f7a287e8e9f3933bb0968cf7362c26a2f45b49d5e","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/git-diff-check.txt":"f6a7d2113895ff7c42d5ce1b8ed901898e65102abf499b98eebd4c7ba5a0c7a2","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/go-lint.txt":"134e905ae01fd4e77a39555b8779279bffe3a3becf05b4666116b6c893c52761","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/web-typecheck-lint.txt":"204e8a9894abcf9179cd32eca3dd7351d2b817c7f61057084dfd09448191e750","docs/plans/opencode-context-and-acp-defaults/evidence/mobile/phone-settings.png":"54460ead3ecca5a6c400098a4090be3e4a95ca0badedf07335e134225cdba757","docs/plans/opencode-context-and-acp-defaults/evidence/public-docs.txt":"ad94bca633a67dfb0523c9f471165c53bf87867a1f927a2e2047381a6341c8e4","docs/plans/opencode-context-and-acp-defaults/evidence/spec-validation.txt":"5bdbfea943c1845a59f7eec845f560f05640ed274d664f79241c26e0acacbebc","docs/plans/opencode-context-and-acp-defaults/evidence/task01-e2e-desktop-settings.txt":"b2f2ceb736083cab0bf5ae59cdf93abaa82664d61f4ac4a9b18085f98a30deb5","docs/plans/opencode-context-and-acp-defaults/evidence/task01-e2e-mobile-settings.txt":"f34e31d39ab1ac56aad5c8735afff4c50d7f6f87edb8db678475388e57e3196d","docs/plans/opencode-context-and-acp-defaults/evidence/task01-pnpm-install.txt":"4dc0ff251d6ab3d7da76bbb148340d7fe3657aa8836ed2fd7454f45158e7ee06","docs/plans/opencode-context-and-acp-defaults/evidence/task01-runtimeflags-profiles.txt":"66a8437f48a5656f45ab2a05276d07569cfe6ed5217d814719f963f2a4bbe9d9","docs/plans/opencode-context-and-acp-defaults/evidence/task01-web-contract.txt":"d02440bce5c7d66ef37a580087ff04e417494260ea51866fd05e2488b7df954e"}},
{"id":"negotiate","attempt":4,"revision":"working tree on fe42fd9123 + replay/child attribution fix","observed":"Replayed compaction_update, compaction_summary_chunk and notice frames now rebuild state without panic, and live ACP v2 frames emit properly typed root/child events. Greptile P1 replay/child regression review blockers fixed in ACP v2 projection: compaction and notice updates now populate projection state silently during replay staging and only emit on live frames, preserving root parent/turn attribution and per-session compaction keys for child sessions while muted or invalid notices emit nothing. The reviewer overlay probe TestRenewalReplay and the full acpv2 package passed, including new wire-resume replay and child attribution tests; changed-Go lint reported 0 issues and git diff --check passed.","digest":"f1b3d8aebbc30dfc11156add5d4117ab1414543512859ed35ebf13456a1e1f9a","verdict":"pass","resolution":"Fixed both blocked renewal findings in acpv2 projection: removed direct batch writes from compaction/notice helpers, routed root and child frames through projectEntity event construction, and kept replay state rebuild silent with nil-batch safety. Added wire resume replay, live update, child per-session key, muted notice and no-empty-event coverage; reviewer overlay TestRenewalReplay now passes.","evidence":["docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/base-drift.txt","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/go-focused.txt","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/go-lint.txt","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/e2e-acp-v2-preview.txt","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/e2e-acp-v2-notification.txt","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/e2e-claude-shell-identity.txt","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/e2e-acp-prompt-continuity.txt","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/e2e-prompt-suggestions.txt","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/e2e-session-notice.txt","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/e2e-compaction.txt","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-replay/go-tests.txt","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-replay/go-lint.txt","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-replay/git-diff-check.txt"],"sha256":{"docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/base-drift.txt":"7c4128286499ba2892fd122752a4106878d55eb63d3ed60607cb24b39daddc5d","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/e2e-acp-prompt-continuity.txt":"0131e5c713d40d77cb157d119c62ab012a0f99944725da7a17c102130c01c30e","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/e2e-acp-v2-notification.txt":"0e3d9d0651a24b7db5fa671cf8cfbc5abbeaac9fd82b087f6d96ce9304a41ecc","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/e2e-acp-v2-preview.txt":"8b39eadff1c86bb82a7fb40dfeb0918285881e5bd98b23024d0d379ee018243e","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/e2e-claude-shell-identity.txt":"d825d70963bb1e3b1f2f1accad5e894be05bb270b3121263ab0bb199ffb34dde","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/e2e-compaction.txt":"6ad05458817b4de4d3454897b5292c0f56899a55fd57813e6d98188a00bb0fec","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/e2e-prompt-suggestions.txt":"5fc428b71ff33e6e38149da52c5c1fd65105bce2c91371c47cb0c5dda2d20c50","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/e2e-session-notice.txt":"09ef63c2860ce16f7cb9a42f7a287e8e9f3933bb0968cf7362c26a2f45b49d5e","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/go-focused.txt":"f157c0a7ad719bc265d5950646f4479db9de2d5e18b68a47c8d3e380c821faf1","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/go-lint.txt":"134e905ae01fd4e77a39555b8779279bffe3a3becf05b4666116b6c893c52761","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-replay/git-diff-check.txt":"f6a7d2113895ff7c42d5ce1b8ed901898e65102abf499b98eebd4c7ba5a0c7a2","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-replay/go-lint.txt":"e5fd1694ad4620984165d053b6425ae137bd3e54dad14e2b4003a3ff6c78cef2","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-replay/go-tests.txt":"b43700e32f861dac045275eef71670d30021f06c3e04e4339065782df0490a72"}},
{"id":"plugin-launch","attempt":4,"revision":"working tree on fe42fd9123 + replay/child attribution fix","observed":"Unchanged real OpenCode/plugin evidence remains valid; the final focused ACP v2 rerun and reviewer overlay confirm no projection regression. Greptile P1 replay/child regression review blockers fixed in ACP v2 projection: compaction and notice updates now populate projection state silently during replay staging and only emit on live frames, preserving root parent/turn attribution and per-session compaction keys for child sessions while muted or invalid notices emit nothing. The reviewer overlay probe TestRenewalReplay and the full acpv2 package passed, including new wire-resume replay and child attribution tests; changed-Go lint reported 0 issues and git diff --check passed.","digest":"f1b3d8aebbc30dfc11156add5d4117ab1414543512859ed35ebf13456a1e1f9a","verdict":"pass","resolution":"Fixed both blocked renewal findings in acpv2 projection: removed direct batch writes from compaction/notice helpers, routed root and child frames through projectEntity event construction, and kept replay state rebuild silent with nil-batch safety. Added wire resume replay, live update, child per-session key, muted notice and no-empty-event coverage; reviewer overlay TestRenewalReplay now passes.","evidence":["docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/base-drift.txt","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/go-focused.txt","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/go-lint.txt","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/real-e2e.txt","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/plugin.txt","docs/plans/opencode-context-and-acp-defaults/evidence/task01-runtimeflags-profiles.txt","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-replay/go-tests.txt","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-replay/go-lint.txt","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-replay/git-diff-check.txt"],"sha256":{"docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/base-drift.txt":"7c4128286499ba2892fd122752a4106878d55eb63d3ed60607cb24b39daddc5d","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/go-focused.txt":"f157c0a7ad719bc265d5950646f4479db9de2d5e18b68a47c8d3e380c821faf1","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/go-lint.txt":"134e905ae01fd4e77a39555b8779279bffe3a3becf05b4666116b6c893c52761","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/plugin.txt":"8df915228e5396e5afff74c8d7b1296699a9c0950194079227e42b2c424c41e5","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/real-e2e.txt":"aaba6349c4c2eccd4da81af478752a4811935425db542aaa7a79357a569248e2","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-replay/git-diff-check.txt":"f6a7d2113895ff7c42d5ce1b8ed901898e65102abf499b98eebd4c7ba5a0c7a2","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-replay/go-lint.txt":"e5fd1694ad4620984165d053b6425ae137bd3e54dad14e2b4003a3ff6c78cef2","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-replay/go-tests.txt":"b43700e32f861dac045275eef71670d30021f06c3e04e4339065782df0490a72","docs/plans/opencode-context-and-acp-defaults/evidence/task01-runtimeflags-profiles.txt":"66a8437f48a5656f45ab2a05276d07569cfe6ed5217d814719f963f2a4bbe9d9"}},
{"id":"retire","attempt":4,"revision":"working tree on fe42fd9123 + replay/child attribution fix","observed":"Rendered UI sources are unchanged; retained settings captures and visual review remain valid. Greptile P1 replay/child regression review blockers fixed in ACP v2 projection: compaction and notice updates now populate projection state silently during replay staging and only emit on live frames, preserving root parent/turn attribution and per-session compaction keys for child sessions while muted or invalid notices emit nothing. The reviewer overlay probe TestRenewalReplay and the full acpv2 package passed, including new wire-resume replay and child attribution tests; changed-Go lint reported 0 issues and git diff --check passed.","digest":"f1b3d8aebbc30dfc11156add5d4117ab1414543512859ed35ebf13456a1e1f9a","verdict":"pass","resolution":"Fixed both blocked renewal findings in acpv2 projection: removed direct batch writes from compaction/notice helpers, routed root and child frames through projectEntity event construction, and kept replay state rebuild silent with nil-batch safety. Added wire resume replay, live update, child per-session key, muted notice and no-empty-event coverage; reviewer overlay TestRenewalReplay now passes.","evidence":["docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/base-drift.txt","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/go-lint.txt","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/web-typecheck-lint.txt","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/e2e-prompt-suggestions.txt","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/e2e-mid-turn-steering.txt","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/e2e-session-notice.txt","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/e2e-compaction.txt","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/git-diff-check.txt","docs/plans/opencode-context-and-acp-defaults/evidence/task01-runtimeflags-profiles.txt","docs/plans/opencode-context-and-acp-defaults/evidence/task01-web-contract.txt","docs/plans/opencode-context-and-acp-defaults/evidence/task01-pnpm-install.txt","docs/plans/opencode-context-and-acp-defaults/evidence/task01-e2e-desktop-settings.txt","docs/plans/opencode-context-and-acp-defaults/evidence/task01-e2e-mobile-settings.txt","docs/plans/opencode-context-and-acp-defaults/evidence/public-docs.txt","docs/plans/opencode-context-and-acp-defaults/evidence/spec-validation.txt","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-replay/go-tests.txt","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-replay/go-lint.txt","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-replay/git-diff-check.txt"],"review":{"desktop/settings":{"capture":"docs/plans/opencode-context-and-acp-defaults/evidence/desktop/desktop-settings.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The Feature Toggles list keeps its existing card structure and controls; the retired ACP v2 and OpenCode plugin cards are absent.","visual":"Desktop cards keep aligned spacing and readable controls without clipping or retired restart notices."},"phone/settings":{"capture":"docs/plans/opencode-context-and-acp-defaults/evidence/mobile/phone-settings.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The phone Feature Toggles list keeps full-width experimental cards and touch-sized controls without adding a new control.","visual":"Cards fit the narrow viewport with readable typography and no horizontal overflow or retired notices."}},"sha256":{"docs/plans/opencode-context-and-acp-defaults/evidence/desktop/desktop-settings.png":"79a2dc962c94c376087374fb08046146a03ab6a6d763aa39a6cf52dade18d21c","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/base-drift.txt":"7c4128286499ba2892fd122752a4106878d55eb63d3ed60607cb24b39daddc5d","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/e2e-compaction.txt":"6ad05458817b4de4d3454897b5292c0f56899a55fd57813e6d98188a00bb0fec","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/e2e-mid-turn-steering.txt":"1f316b13fbfb632073b1648fa037d0956dee10d7a713f344be5453de69e3789f","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/e2e-prompt-suggestions.txt":"5fc428b71ff33e6e38149da52c5c1fd65105bce2c91371c47cb0c5dda2d20c50","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/e2e-session-notice.txt":"09ef63c2860ce16f7cb9a42f7a287e8e9f3933bb0968cf7362c26a2f45b49d5e","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/git-diff-check.txt":"f6a7d2113895ff7c42d5ce1b8ed901898e65102abf499b98eebd4c7ba5a0c7a2","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/go-lint.txt":"134e905ae01fd4e77a39555b8779279bffe3a3becf05b4666116b6c893c52761","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/web-typecheck-lint.txt":"204e8a9894abcf9179cd32eca3dd7351d2b817c7f61057084dfd09448191e750","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-replay/git-diff-check.txt":"f6a7d2113895ff7c42d5ce1b8ed901898e65102abf499b98eebd4c7ba5a0c7a2","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-replay/go-lint.txt":"e5fd1694ad4620984165d053b6425ae137bd3e54dad14e2b4003a3ff6c78cef2","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-replay/go-tests.txt":"b43700e32f861dac045275eef71670d30021f06c3e04e4339065782df0490a72","docs/plans/opencode-context-and-acp-defaults/evidence/mobile/phone-settings.png":"54460ead3ecca5a6c400098a4090be3e4a95ca0badedf07335e134225cdba757","docs/plans/opencode-context-and-acp-defaults/evidence/public-docs.txt":"ad94bca633a67dfb0523c9f471165c53bf87867a1f927a2e2047381a6341c8e4","docs/plans/opencode-context-and-acp-defaults/evidence/spec-validation.txt":"5bdbfea943c1845a59f7eec845f560f05640ed274d664f79241c26e0acacbebc","docs/plans/opencode-context-and-acp-defaults/evidence/task01-e2e-desktop-settings.txt":"b2f2ceb736083cab0bf5ae59cdf93abaa82664d61f4ac4a9b18085f98a30deb5","docs/plans/opencode-context-and-acp-defaults/evidence/task01-e2e-mobile-settings.txt":"f34e31d39ab1ac56aad5c8735afff4c50d7f6f87edb8db678475388e57e3196d","docs/plans/opencode-context-and-acp-defaults/evidence/task01-pnpm-install.txt":"4dc0ff251d6ab3d7da76bbb148340d7fe3657aa8836ed2fd7454f45158e7ee06","docs/plans/opencode-context-and-acp-defaults/evidence/task01-runtimeflags-profiles.txt":"66a8437f48a5656f45ab2a05276d07569cfe6ed5217d814719f963f2a4bbe9d9","docs/plans/opencode-context-and-acp-defaults/evidence/task01-web-contract.txt":"d02440bce5c7d66ef37a580087ff04e417494260ea51866fd05e2488b7df954e"}},
{"id":"negotiate","attempt":5,"revision":"working tree on aa773925b3 + default ACP v2 preview parity fixes","observed":"Final-tree focused Go packages passed for acpv2, mock-agent and process, including wire shell-output delta/terminal parity, silent model configuration command result, attachment materialization parity, prompt error retention, startup model notice and Codex MCP startup warning tests; reviewer overlay TestRenewalReplay passed. Changed-Go lint reported 0 issues. Fresh final-build Playwright desktop and mobile runs passed default ACP v2 preview, prompt-error continuity, session recovery and resume, repeated native resume, git diff/history, background work, incremental shell output, context-window and notification recovery specs; web typecheck, oxlint and Prettier passed; git diff --check passed.","digest":"5bed8d5f7ff9eff67d7c1437580192192ad73e12a7e897acda42dacd5bc8168b","verdict":"pass","resolution":"Defaulted mock-agent preview to ACP v2 single-process launch; use explicit E2E_MOCK_AGENT_ACP_V1=true only for v1-only provider/fixture extensions. Restored ACP v2 parity for incremental shell output compaction, silent /model configuration feedback, delayed-resume stderr boot messages, prompt error retention and continuation, reset-context session/close, attachment materialization, startup model notices and Codex MCP startup warnings. Moved preview session history outside task worktrees and matched the compact-event assertion to ACP v2 session-scoped tool IDs.","evidence":["docs/plans/opencode-context-and-acp-defaults/evidence/fixup-default-v2/go-tests.txt","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-default-v2/go-lint.txt","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-default-v2/overlay-test.txt","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-default-v2/e2e-desktop.txt","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-default-v2/e2e-mobile.txt","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-default-v2/build.txt","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-default-v2/git-diff-check.txt"],"sha256":{"docs/plans/opencode-context-and-acp-defaults/evidence/fixup-default-v2/build.txt":"a6affa01658fb282bbf1dcc39a07a01887f7397d98b55cabd96cc390422c9391","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-default-v2/e2e-desktop.txt":"014f4ea4ac11f757cc11f9358fddbfdf84fd784803c7f68157e9468be6ddc4ec","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-default-v2/e2e-mobile.txt":"871c7cf0a5df84c51ebd2e35524efe2edf269233f33d96c9522ff5ab2be5bf71","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-default-v2/git-diff-check.txt":"f6a7d2113895ff7c42d5ce1b8ed901898e65102abf499b98eebd4c7ba5a0c7a2","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-default-v2/go-lint.txt":"049cded89a250cc5e9388ab00755916997422d0a076374382c67a6e9d7139642","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-default-v2/go-tests.txt":"de11d0c677efa11574cc16e7b38a2dd9b9f3b701212cdab618eed1f49e97d35c","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-default-v2/overlay-test.txt":"df011328853cbf48ff68d643a01427b5b8122f660b6d01befc53443b9e17e681"}},
{"id":"plugin-launch","attempt":5,"revision":"working tree on aa773925b3 + default ACP v2 preview parity fixes","observed":"Unchanged real OpenCode/plugin evidence remains valid. Final-tree acpv2, mock-agent and process Go tests, reviewer overlay TestRenewalReplay, changed-Go lint (0 issues), fresh desktop/mobile Playwright parity runs on the final rebuild and git diff --check passed after defaulting mock-agent preview to ACP v2 single-process launch with an explicit E2E_MOCK_AGENT_ACP_V1 opt-out for legacy provider fixtures.","digest":"5bed8d5f7ff9eff67d7c1437580192192ad73e12a7e897acda42dacd5bc8168b","verdict":"pass","resolution":"Extended the explicit legacy mock-agent opt-out to background-work and queued-followup fixtures while keeping real OpenCode/plugin behavior unchanged; revalidated final Go, lint and E2E parity.","evidence":["docs/plans/opencode-context-and-acp-defaults/evidence/fixup-default-v2/go-tests.txt","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-default-v2/go-lint.txt","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-default-v2/overlay-test.txt","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-default-v2/e2e-desktop.txt","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-default-v2/e2e-mobile.txt","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-default-v2/build.txt","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-default-v2/git-diff-check.txt"],"sha256":{"docs/plans/opencode-context-and-acp-defaults/evidence/fixup-default-v2/build.txt":"a6affa01658fb282bbf1dcc39a07a01887f7397d98b55cabd96cc390422c9391","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-default-v2/e2e-desktop.txt":"014f4ea4ac11f757cc11f9358fddbfdf84fd784803c7f68157e9468be6ddc4ec","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-default-v2/e2e-mobile.txt":"871c7cf0a5df84c51ebd2e35524efe2edf269233f33d96c9522ff5ab2be5bf71","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-default-v2/git-diff-check.txt":"f6a7d2113895ff7c42d5ce1b8ed901898e65102abf499b98eebd4c7ba5a0c7a2","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-default-v2/go-lint.txt":"049cded89a250cc5e9388ab00755916997422d0a076374382c67a6e9d7139642","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-default-v2/go-tests.txt":"de11d0c677efa11574cc16e7b38a2dd9b9f3b701212cdab618eed1f49e97d35c","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-default-v2/overlay-test.txt":"df011328853cbf48ff68d643a01427b5b8122f660b6d01befc53443b9e17e681"}},
{"id":"retire","attempt":5,"revision":"working tree on aa773925b3 + default ACP v2 preview parity fixes","observed":"Rendered settings UI sources are unchanged; retained desktop and phone captures and visual review remain valid. Fresh final-build Playwright passed reset-context confirmation desktop/mobile, incremental shell output desktop/mobile, session configuration feedback desktop/mobile, notification recovery, context-window and background-work specs; web typecheck, oxlint and Prettier passed; changed-Go lint reported 0 issues and git diff --check passed.","digest":"5bed8d5f7ff9eff67d7c1437580192192ad73e12a7e897acda42dacd5bc8168b","verdict":"pass","resolution":"Re-ran web checks and fresh E2E coverage after the fixture/default changes; retired settings controls and rendered UI sources are unchanged, so retained captures and review verdicts remain valid.","evidence":["docs/plans/opencode-context-and-acp-defaults/evidence/fixup-default-v2/go-tests.txt","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-default-v2/go-lint.txt","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-default-v2/overlay-test.txt","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-default-v2/e2e-desktop.txt","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-default-v2/e2e-mobile.txt","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-default-v2/build.txt","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-default-v2/git-diff-check.txt","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-default-v2/web-typecheck-lint.txt"],"review":{"desktop/settings":{"capture":"docs/plans/opencode-context-and-acp-defaults/evidence/desktop/desktop-settings.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The Feature Toggles list keeps its existing card structure and controls; the retired ACP v2 and OpenCode plugin cards are absent.","visual":"Desktop cards keep aligned spacing and readable controls without clipping or retired restart notices."},"phone/settings":{"capture":"docs/plans/opencode-context-and-acp-defaults/evidence/mobile/phone-settings.png","simplicity_verdict":"pass","visual_verdict":"pass","simplicity":"The phone Feature Toggles list keeps full-width experimental cards and touch-sized controls without adding a new control.","visual":"Cards fit the narrow viewport with readable typography and no horizontal overflow or retired notices."}},"sha256":{"docs/plans/opencode-context-and-acp-defaults/evidence/desktop/desktop-settings.png":"79a2dc962c94c376087374fb08046146a03ab6a6d763aa39a6cf52dade18d21c","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-default-v2/build.txt":"a6affa01658fb282bbf1dcc39a07a01887f7397d98b55cabd96cc390422c9391","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-default-v2/e2e-desktop.txt":"014f4ea4ac11f757cc11f9358fddbfdf84fd784803c7f68157e9468be6ddc4ec","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-default-v2/e2e-mobile.txt":"871c7cf0a5df84c51ebd2e35524efe2edf269233f33d96c9522ff5ab2be5bf71","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-default-v2/git-diff-check.txt":"f6a7d2113895ff7c42d5ce1b8ed901898e65102abf499b98eebd4c7ba5a0c7a2","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-default-v2/go-lint.txt":"049cded89a250cc5e9388ab00755916997422d0a076374382c67a6e9d7139642","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-default-v2/go-tests.txt":"de11d0c677efa11574cc16e7b38a2dd9b9f3b701212cdab618eed1f49e97d35c","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-default-v2/overlay-test.txt":"df011328853cbf48ff68d643a01427b5b8122f660b6d01befc53443b9e17e681","docs/plans/opencode-context-and-acp-defaults/evidence/fixup-default-v2/web-typecheck-lint.txt":"9deb38aa5b2103e5cebc6a7f561f0e602f1d2baf5887387f6f9f7747391d91a9","docs/plans/opencode-context-and-acp-defaults/evidence/mobile/phone-settings.png":"54460ead3ecca5a6c400098a4090be3e4a95ca0badedf07335e134225cdba757"}}
]
```
