---
id: "02-context-window"
specification_version: 1
title: "Keep OpenCode context current during long turns"
status: done
wave: 2
depends_on: ["01-agent-defaults"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-OPENCODE-PLUGIN-006
acceptance_criteria:
  - AC-AGENTS-OPENCODE-PLUGIN-006.1
  - AC-AGENTS-OPENCODE-PLUGIN-006.2
  - AC-AGENTS-OPENCODE-PLUGIN-006.3
  - AC-AGENTS-OPENCODE-PLUGIN-006.4
  - AC-AGENTS-OPENCODE-PLUGIN-006.5
system_design:
  - ../../specs/agents/system-design/acp-v2-preview.md
  - ../../specs/agents/system-design/opencode-kandev-plugin.md
---

# Task 02: Keep OpenCode context current during long turns

## Summary

Keep OpenCode context current during long turns. Preserve ordinary chat when the peer lacks optional capabilities.

## In scope

First exercise the packaged plugin against the real CLI with the existing
isolated provider fixture. Verify event shape, root attribution, model limit
and timing before relying on them. Extend the static TS and Go behavior
registries, binding, authenticated delivery and artifact together. Include
the new test in the explicit package test script. Regenerate embedded assets.

Calculate locally per step. Apply the design's ten-second budget before
the outbox. Keep one pending value, one timer and one outstanding observation.
Use the existing acceptance and gap callbacks. Cancel on takeover or teardown.
Preserve native report precedence in both transports.
Separate host eligibility from shell support for context-only launches.
Check bounded buffering, rebind, duplicate and out-of-order delivery,
compaction, failure recovery and persistence. Drive browser fixtures through
normal session events with final text held. Reuse the current ring.

## Out of scope

Protocol expansion to new executor types, runtime upgrades and usage billing changes.

## Acceptance

- Real step samples and model limit precede completion. Equivalent final sample matches native ACP where present.
- Lower valid sample wins. Invalid or old samples ignored. Native reading preserved. No extra accounting or terminal event.
- Ring appears immediately on first evidence and refreshes within the publication budget. Counts survive reload, recover on native report and fit both layouts.

## ASCII UI preview

[Full preview](plan.md#ascii-ui-preview)

### UI-02 Running OpenCode chat

Desktop and phone composer during one turn (AC-AGENTS-OPENCODE-PLUGIN-006.1 through .5).

```text
Before first sample     [ Message ... ]       [ Stop ]
After a tool step       [ Message ... ] (12%) [ Stop ]
Hover or tap details    [ 120,000 / 1,000,000 tokens ]
After refresh           [ Message ... ] (12%) [ Stop ]
After refresh interval  [ Message ... ] (15%) [ Stop ]
```

Reuse the existing ring, position and anchored details in the fixed composer.
Numbers and spacing illustrate states. On phone keep the trigger reachable
by touch and the details inside the viewport. Missing evidence preserves
the existing empty or pending state. During a burst the ring holds its last
reading until the next eligible update. No new control or text is required.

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
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/opencode_plugin_context.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/opencode_plugin_context_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/opencode_plugin_scheduled.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/prompt.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/session.go",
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
    "apps/backend/internal/agentctl/server/opencodeplugin/protocol.go",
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
    "apps/backend/internal/orchestrator/context_window.go",
    "apps/backend/internal/orchestrator/context_window_budget_test.go",
    "apps/backend/internal/orchestrator/event_handlers_git.go",
    "apps/backend/internal/orchestrator/event_handlers_git_test.go",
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
    "apps/packages/opencode-plugin/src/behaviors/types.ts",
    "apps/packages/opencode-plugin/src/core/core.ts",
    "apps/packages/opencode-plugin/src/core/outbox.ts",
    "apps/packages/opencode-plugin/src/index.ts",
    "apps/packages/opencode-plugin/src/protocol.ts",
    "apps/packages/opencode-plugin/test/conformance.test.mjs",
    "apps/packages/opencode-plugin/test/context-window.test.mjs",
    "apps/packages/opencode-plugin/test/outbox.test.mjs",
    "apps/packages/opencode-plugin/test/registry.test.mjs",
    "apps/web/components/settings/system/feature-toggle-card.tsx",
    "apps/web/components/task/chat/token-usage-display.tsx",
    "apps/web/e2e/helpers/acp-prompt-error-continuity.ts",
    "apps/web/e2e/helpers/claude-shell-identity.ts",
    "apps/web/e2e/tests/chat/acp-v2-preview.spec.ts",
    "apps/web/e2e/tests/chat/context-window-source-helpers.ts",
    "apps/web/e2e/tests/chat/context-window-source.spec.ts",
    "apps/web/e2e/tests/chat/mobile-context-window-source.spec.ts",
    "apps/web/e2e/tests/chat/ordered-context-window-fixture.ts",
    "apps/web/e2e/tests/session/acp-v2-notification-recovery.spec.ts",
    "apps/web/e2e/tests/session/mobile-acp-v2-notification-recovery.spec.ts",
    "apps/web/e2e/tests/settings/candidate-flags.spec.ts",
    "apps/web/e2e/tests/settings/feature-toggles-restart-helpers.ts",
    "apps/web/e2e/tests/settings/feature-toggles-restart.spec.ts",
    "apps/web/e2e/tests/settings/mobile-feature-toggles-restart.spec.ts",
    "apps/web/hooks/domains/session/use-session-context-window.ts",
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
      "id": "native-step",
      "ac": [
        "AC-AGENTS-OPENCODE-PLUGIN-006.1",
        "AC-AGENTS-OPENCODE-PLUGIN-006.2"
      ],
      "setup": "Packaged 2.5.1 and managed default with deterministic tool calls, cache and reasoning",
      "action": "Pause after two tool steps before final text and then release",
      "expected": "Real step samples and model limit precede completion. Equivalent final sample matches native ACP where present.",
      "check": "TestOpenCodePluginContextWindow using real CLI and local provider fixture",
      "surfaces": [],
      "risk": "high",
      "cadence": "early",
      "owner": "02-context-window"
    },
    {
      "id": "burst-budget",
      "ac": [
        "AC-AGENTS-OPENCODE-PLUGIN-006.5",
        "AC-AGENTS-OPENCODE-PLUGIN-006.3"
      ],
      "setup": "Fake monotonic clock, fixed model, immediate acceptance, one bound turn and counting repository and event bus",
      "action": "Emit 100 distinct readings 100 ms apart, then idle. Repeat with duplicates, continuous steps, stalled outbox, native takeover and cancellation.",
      "expected": "Healthy burst emits first at 0 and latest at 10 s only. Two metadata writes and two publications. Bounded queue and no stale timer emission.",
      "check": "context-window.test.mjs, outbox.test.mjs and TestOpenCodeContextBudget with recorded counts",
      "surfaces": [],
      "risk": "high",
      "cadence": "early",
      "owner": "02-context-window"
    },
    {
      "id": "ordering",
      "ac": [
        "AC-AGENTS-OPENCODE-PLUGIN-006.2",
        "AC-AGENTS-OPENCODE-PLUGIN-006.3",
        "AC-AGENTS-OPENCODE-PLUGIN-006.4"
      ],
      "setup": "Bound root plus child, old generation, delayed lookup, retries and missing limits",
      "action": "Switch model, compact, reorder observations, detach and deliver native ACP before a delayed sample",
      "expected": "Lower valid sample wins. Invalid or old samples ignored. Native reading preserved. No extra accounting or terminal event.",
      "check": "TestOpenCodeContextOrdering in process plus context-window.test.mjs on both adapter paths",
      "surfaces": [],
      "risk": "standard",
      "cadence": "focused",
      "owner": "02-context-window"
    },
    {
      "id": "running-ring",
      "ac": [
        "AC-AGENTS-OPENCODE-PLUGIN-006.1",
        "AC-AGENTS-OPENCODE-PLUGIN-006.2",
        "AC-AGENTS-OPENCODE-PLUGIN-006.3",
        "AC-AGENTS-OPENCODE-PLUGIN-006.4",
        "AC-AGENTS-OPENCODE-PLUGIN-006.5"
      ],
      "setup": "Open first turn with empty context on desktop and phone, then hold final response",
      "action": "Release first sample, burst and pause past deadline. Inspect details, reload, deliver native usage with a timer pending and reconnect.",
      "expected": "First reading appears before completion, remains steady through burst then shows latest. Native report wins immediately and survives reload on both layouts.",
      "check": "Managed context-window-source Playwright with ordered fixture and matching agentctl trace",
      "surfaces": [
        "desktop/empty",
        "desktop/running",
        "desktop/details",
        "desktop/recovered",
        "phone/empty",
        "phone/running",
        "phone/details",
        "phone/recovered"
      ],
      "risk": "standard",
      "cadence": "integrated",
      "owner": "02-context-window"
    }
  ]
}
```

## Verification

For burst-budget, record fake timestamps, lookup calls, new observations,
metadata writes, session reads and state publications. In the healthy burst
expect one model lookup, two emissions, two writes, two authoritative reads
and two publications. Feed the emitted samples through the real handler with
counting doubles. Repeat the same value for one minute and expect one
emission. Run continuously for 60 seconds and expect at most seven emissions
including both endpoints. Verify independent deadlines for two sessions.
Stall acceptance past a deadline and check one outstanding plus one pending,
no catch-up burst, and no loss of sibling terminal observations. Cancel,
replace the model and inject native takeover just before expiry in separate
runs. Check cleanup and equal native compaction counts with plugin on and off.
Capture actual first-sample and refresh times separately in packaged tests.
Keep the turn open through a deadline and reject a timer that slides on input.

A delayed step can replace a newer native reading. Hold the lookup until after native delivery and reload. Record the ordered event trace, unchanged usage totals and last visible value. Save sanitized test output, observed versions, and desktop
and phone screenshots for each named surface. Reject skipped or empty runs.
Add any newly touched inputs to the manifest before collecting proof.

```bash
set -e
(cd apps/packages/opencode-plugin && pnpm run typecheck && pnpm test && pnpm run build && pnpm run check:artifact)
(cd apps/backend && go test -tags fts5 ./internal/agentctl/server/{opencodeplugin,process,adapter/transport/acp,adapter/transport/acpv2} -run 'OpenCode|ContextWindow|LegacyRestart' -count=1)
(cd apps/backend && go test -tags fts5 ./internal/orchestrator -run 'TestOpenCodeContextBudget|TestContextWindow' -count=1)
(cd apps/backend && KANDEV_OPENCODE_REAL_E2E=1 go test -tags=e2e ./internal/agentctl/server/adapter/e2e -run '^TestOpenCodePlugin(ContextWindow|PackagedShellOutcome|ScheduledTurn)$' -count=1 -v)
pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/chat/context-window-source.spec.ts
pnpm --dir apps/web e2e:run --host --shards 1 --project mobile-chrome tests/chat/mobile-context-window-source.spec.ts
git diff --check
```

## Files likely touched

- `apps/packages/opencode-plugin/package.json`
- `apps/packages/opencode-plugin/src/index.ts`
- `apps/packages/opencode-plugin/src/protocol.ts`
- `apps/packages/opencode-plugin/src/core/core.ts`
- `apps/packages/opencode-plugin/src/behaviors/types.ts`
- `apps/packages/opencode-plugin/src/behaviors/registry.ts`
- `apps/packages/opencode-plugin/src/behaviors/context-window.ts`
- `apps/packages/opencode-plugin/test/context-window.test.mjs`
- `apps/packages/opencode-plugin/test/registry.test.mjs`
- `apps/packages/opencode-plugin/test/conformance.test.mjs`
- `apps/backend/internal/agentctl/server/opencodeplugin/protocol.go`
- `apps/backend/internal/agentctl/server/opencodeplugin/registry.go`
- `apps/backend/internal/agentctl/server/opencodeplugin/host.go`
- `apps/backend/internal/agentctl/server/opencodeplugin/assets/index.mjs`
- `apps/backend/internal/agentctl/server/process/opencode_plugin_delivery.go`
- `apps/backend/internal/agentctl/server/process/opencode_plugin_delivery_test.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_updates.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/updates.go`
- `apps/web/hooks/domains/session/use-session-context-window.ts`
- `apps/web/components/task/chat/token-usage-display.tsx`
- `apps/web/e2e/tests/chat/context-window-source-helpers.ts`
- `apps/web/e2e/tests/chat/context-window-source.spec.ts`
- `apps/web/e2e/tests/chat/mobile-context-window-source.spec.ts`
- `apps/backend/internal/agentctl/server/adapter/e2e/opencode_plugin_test.go`
- `apps/backend/internal/agentctl/server/process/opencode_plugin_launch.go`

## Dependencies

01-agent-defaults establishes production launch and fallback paths.

## Risks

For burst-budget, record fake timestamps, lookup calls, new observations,
metadata writes, session reads and state publications. In the healthy burst
expect one model lookup, two emissions, two writes, two authoritative reads
and two publications. Feed the emitted samples through the real handler with
counting doubles. Repeat the same value for one minute and expect one
emission. Run continuously for 60 seconds and expect at most seven emissions
including both endpoints. Verify independent deadlines for two sessions.
Stall acceptance past a deadline and check one outstanding plus one pending,
no catch-up burst, and no loss of sibling terminal observations. Cancel,
replace the model and inject native takeover just before expiry in separate
runs. Check cleanup and equal native compaction counts with plugin on and off.
Capture actual first-sample and refresh times separately in packaged tests.
Keep the turn open through a deadline and reject a timer that slides on input.

A delayed step can replace a newer native reading. Hold the lookup until after native delivery and reload. Record the ordered event trace, unchanged usage totals and last visible value.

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
  {
    "id": "native-step",
    "attempt": 1,
    "revision": "b5d683e292bd3982a079a3bc94d930c2961cdced-dirty",
    "observed": "The packaged real-CLI test passed on the final rebuilt plugin artifact with OpenCode 2.5.1: plugin context appeared at used=120 size=200000 before completion, refreshed to used=250 after 10.001s from the first sample while the turn stayed open, and native ACP delivered used=380 before complete. OpenCode 2.4.2 stayed on ordinary chat with no plugin context events; adapter and real shell/scheduled runs passed.",
    "digest": "abc97c9fe9df684dc209f2aa0bd532726810f8bca9349ed80f10bd59a4945334",
    "verdict": "pass",
    "evidence": [
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-real-e2e.txt",
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-go-adapters-process.txt"
    ],
    "sha256": {
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-go-adapters-process.txt": "3e213267c6b8c4f775ae9611440ee0ed2eb6922d7c4d71a93ea5345513a46bfc",
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-real-e2e.txt": "5fe9b47d578fdd12e1a47c3d6b7e85420113f6d4e51a7884fdb89b17af36d010"
    }
  },
  {
    "id": "burst-budget",
    "attempt": 1,
    "revision": "b5d683e292bd3982a079a3bc94d930c2961cdced-dirty",
    "observed": "The opencode plugin suite passed 79/79 tests, covering fake-clock timestamps, cached model lookup, the 100-step burst emitting at 0 and 10s, duplicate suppression, continuous 60s emission count, independent session deadlines, stalled outbox pressure, cancellation, model change, native takeover, revoked-binding stale attribution, completed-step replay, native created-watermark rejection of evicted identity replays at 64/65/100 steps including cross-turn, ambiguous ordering rejection, healthy later lower readings, backpressure acknowledgment/gap restoration, and bounded lookup failure/timeout/teardown recovery. TestOpenCodeContextBudget passed with counting persistence and publication doubles: two plugin samples produced two metadata writes, two authoritative reads and two publications while preserving native compaction counts.",
    "digest": "abc97c9fe9df684dc209f2aa0bd532726810f8bca9349ed80f10bd59a4945334",
    "verdict": "pass",
    "evidence": [
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-opencode-plugin.txt",
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-orchestrator-budget.txt",
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-go-adapters-process.txt",
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-reviewer-probe.txt"
    ],
    "sha256": {
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-go-adapters-process.txt": "3e213267c6b8c4f775ae9611440ee0ed2eb6922d7c4d71a93ea5345513a46bfc",
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-opencode-plugin.txt": "408cb6589fa7abaaf89f17d9e1544bea734d6bf763ce9c894af8f943993d46a3",
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-orchestrator-budget.txt": "792f6356a5641feb1442fbf03536f48310c3213fb7da2d231dae9044fad12514",
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-reviewer-probe.txt": "dadb38555cf78761ee52cdf4386bec88e09da04eafba146d5099a4aa929e919a"
    }
  },
  {
    "id": "ordering",
    "attempt": 1,
    "revision": "b5d683e292bd3982a079a3bc94d930c2961cdced-dirty",
    "observed": "TestOpenCodeContextOrdering passed for both adapter protocols, rejecting stale generations, out-of-order and duplicate steps while native ACP took precedence immediately and terminal states revoked sampling. The actual PostgreSQL 16 parity test passed native/plugin/native updates, excluded baselines, reset and compaction counts alongside both PostgreSQL context tests; the replay probe confirmed original first-pair replay after 64, 65 and 100 steps is ignored on the same turn and across turn rebind, while a healthy later step with a genuine lower reading publishes; the short rebind/backpressure/lookup probes also pass. Plugin ordering tests, SQLite compaction/persistence tests, watcher and mock-agent fixture tests all passed on the final tree.",
    "digest": "abc97c9fe9df684dc209f2aa0bd532726810f8bca9349ed80f10bd59a4945334",
    "verdict": "pass",
    "evidence": [
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-go-adapters-process.txt",
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-opencode-plugin.txt",
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-repository-watcher.txt",
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-mock-agent-fixture.txt",
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-postgres-context-window.txt",
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-reviewer-probe.txt"
    ],
    "sha256": {
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-go-adapters-process.txt": "3e213267c6b8c4f775ae9611440ee0ed2eb6922d7c4d71a93ea5345513a46bfc",
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-mock-agent-fixture.txt": "bc13e677aa303da3948749915db9c24fc9ba42cce7a59579178c309293057db0",
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-opencode-plugin.txt": "408cb6589fa7abaaf89f17d9e1544bea734d6bf763ce9c894af8f943993d46a3",
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-postgres-context-window.txt": "2be37f74481242678c0b1898533917685857d346a6e06c119e0113883565734f",
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-repository-watcher.txt": "2d86edab6de7fc6a334abd351b476f0c52a6a9bedf28c2286d9669c8f2f259cc",
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-reviewer-probe.txt": "dadb38555cf78761ee52cdf4386bec88e09da04eafba146d5099a4aa929e919a"
    }
  },
  {
    "id": "running-ring",
    "attempt": 1,
    "revision": "b5d683e292bd3982a079a3bc94d930c2961cdced-dirty",
    "observed": "The ordered event-driven browser specs passed 4/4 on desktop chromium and 4/4 on mobile-chrome: first evidence appeared during the held turn, burst values kept the ring steady, the existing details showed 120.0K of 1.0M tokens, the native ACP reading recovered to 180.0K immediately, and reload retained the value on both layouts. The rebuilt packaged plugin trace and fixture tests passed alongside browser evidence; the 8 captured desktop and phone states were visually inspected and fit their viewports.",
    "digest": "abc97c9fe9df684dc209f2aa0bd532726810f8bca9349ed80f10bd59a4945334",
    "verdict": "pass",
    "evidence": [
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-e2e-desktop-context.txt",
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-e2e-mobile-context.txt",
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-real-e2e.txt",
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-mock-agent-fixture.txt",
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-opencode-plugin.txt",
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-go-adapters-process.txt",
      "docs/plans/opencode-context-and-acp-defaults/evidence/public-docs.txt",
      "docs/plans/opencode-context-and-acp-defaults/evidence/spec-validation.txt",
      "docs/plans/opencode-context-and-acp-defaults/evidence/git-diff-check.txt",
      "docs/plans/opencode-context-and-acp-defaults/evidence/desktop/context-window-source--desktop-empty.png",
      "docs/plans/opencode-context-and-acp-defaults/evidence/desktop/context-window-source--desktop-running.png",
      "docs/plans/opencode-context-and-acp-defaults/evidence/desktop/context-window-source--desktop-details.png",
      "docs/plans/opencode-context-and-acp-defaults/evidence/desktop/context-window-source--desktop-recovered.png",
      "docs/plans/opencode-context-and-acp-defaults/evidence/mobile/mobile-context-window-source--phone-empty.png",
      "docs/plans/opencode-context-and-acp-defaults/evidence/mobile/mobile-context-window-source--phone-running.png",
      "docs/plans/opencode-context-and-acp-defaults/evidence/mobile/mobile-context-window-source--phone-details.png",
      "docs/plans/opencode-context-and-acp-defaults/evidence/mobile/mobile-context-window-source--phone-recovered.png",
      "docs/plans/opencode-context-and-acp-defaults/evidence/desktop/context-window-source--context-source-help.png",
      "docs/plans/opencode-context-and-acp-defaults/evidence/desktop/context-window-source--context-window-unmeasured.png",
      "docs/plans/opencode-context-and-acp-defaults/evidence/mobile/mobile-context-window-source--large-text.png",
      "docs/plans/opencode-context-and-acp-defaults/evidence/mobile/mobile-context-window-source--long-draft.png",
      "docs/plans/opencode-context-and-acp-defaults/evidence/mobile/mobile-context-window-source--shortened.png",
      "docs/plans/opencode-context-and-acp-defaults/evidence/mobile/mobile-context-window-source--usage.png"
    ],
    "review": {
      "desktop/empty": {
        "capture": "docs/plans/opencode-context-and-acp-defaults/evidence/desktop/context-window-source--desktop-empty.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Desktop running chat before the first context sample shows no ring and keeps the existing composer layout.",
        "visual": "Desktop running chat before the first context sample shows no ring and keeps the existing composer layout."
      },
      "desktop/running": {
        "capture": "docs/plans/opencode-context-and-acp-defaults/evidence/desktop/context-window-source--desktop-running.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Desktop running composer keeps the ring compact and anchored without shifting controls.",
        "visual": "Desktop running composer keeps the ring compact and anchored without shifting controls."
      },
      "desktop/details": {
        "capture": "docs/plans/opencode-context-and-acp-defaults/evidence/desktop/context-window-source--desktop-details.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Desktop context details show 12% (120.0K of 1.0M tokens, Source ACP, Compactions 0) in the anchored popover without overflow.",
        "visual": "Desktop context details show 12% (120.0K of 1.0M tokens, Source ACP, Compactions 0) in the anchored popover without overflow."
      },
      "desktop/recovered": {
        "capture": "docs/plans/opencode-context-and-acp-defaults/evidence/desktop/context-window-source--desktop-recovered.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Desktop recovered reading shows 18% (180.0K of 1.0M tokens, Source ACP, Compactions 0) with native precedence retained.",
        "visual": "Desktop recovered reading shows 18% (180.0K of 1.0M tokens, Source ACP, Compactions 0) with native precedence retained."
      },
      "phone/empty": {
        "capture": "docs/plans/opencode-context-and-acp-defaults/evidence/mobile/mobile-context-window-source--phone-empty.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Phone running chat before the first sample keeps the empty state and reachable composer controls.",
        "visual": "Phone running chat before the first sample keeps the empty state and reachable composer controls."
      },
      "phone/running": {
        "capture": "docs/plans/opencode-context-and-acp-defaults/evidence/mobile/mobile-context-window-source--phone-running.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Phone running composer shows the compact ring without overflowing the fixed composer.",
        "visual": "Phone running composer shows the compact ring without overflowing the fixed composer."
      },
      "phone/details": {
        "capture": "docs/plans/opencode-context-and-acp-defaults/evidence/mobile/mobile-context-window-source--phone-details.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Phone context details show 12% (120.0K of 1.0M tokens, Source ACP, Compactions 0) inside the viewport.",
        "visual": "Phone context details show 12% (120.0K of 1.0M tokens, Source ACP, Compactions 0) inside the viewport."
      },
      "phone/recovered": {
        "capture": "docs/plans/opencode-context-and-acp-defaults/evidence/mobile/mobile-context-window-source--phone-recovered.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Phone recovered reading shows 18% (180.0K of 1.0M tokens, Source ACP, Compactions 0) with touch access preserved.",
        "visual": "Phone recovered reading shows 18% (180.0K of 1.0M tokens, Source ACP, Compactions 0) with touch access preserved."
      }
    },
    "sha256": {
      "docs/plans/opencode-context-and-acp-defaults/evidence/desktop/context-window-source--context-source-help.png": "7f11928b31b77487109810cac2ef436b4d5246a9cbb7e986af1d8d870b088ff3",
      "docs/plans/opencode-context-and-acp-defaults/evidence/desktop/context-window-source--context-window-unmeasured.png": "6e286eeba0bd40ea865a31739c87e65c8c5f1d08fa16b9014586bc7c3e779538",
      "docs/plans/opencode-context-and-acp-defaults/evidence/desktop/context-window-source--desktop-details.png": "9681814207515fded31589f98438f2426ba9220ad67476142a7a792ebc8fda6d",
      "docs/plans/opencode-context-and-acp-defaults/evidence/desktop/context-window-source--desktop-empty.png": "921be19407d07a14ea0e352bbbc26b804ab7b5567b8785fea484475fd379c018",
      "docs/plans/opencode-context-and-acp-defaults/evidence/desktop/context-window-source--desktop-recovered.png": "e7c4330437aebaab5b7f3c38028c174bdf49daad4211b938dae80cacb2996210",
      "docs/plans/opencode-context-and-acp-defaults/evidence/desktop/context-window-source--desktop-running.png": "1a31fd2793d3976e053165debc5295032da1eac826da11dd5607bb6fcfc7c33c",
      "docs/plans/opencode-context-and-acp-defaults/evidence/git-diff-check.txt": "f6a7d2113895ff7c42d5ce1b8ed901898e65102abf499b98eebd4c7ba5a0c7a2",
      "docs/plans/opencode-context-and-acp-defaults/evidence/mobile/mobile-context-window-source--large-text.png": "fa6fa9c14d3a9b75533ec5cee250bf560383c09651e8fefc51eb484315110fa2",
      "docs/plans/opencode-context-and-acp-defaults/evidence/mobile/mobile-context-window-source--long-draft.png": "cd94bfcacc0ef20d6f698999bb66ccee861c6ff5d86f48b90f5f2903aba97ea2",
      "docs/plans/opencode-context-and-acp-defaults/evidence/mobile/mobile-context-window-source--phone-details.png": "62f9ae9a2b672950abb0552717702eb3648928eb54bbba3521df6f3ec1f951ec",
      "docs/plans/opencode-context-and-acp-defaults/evidence/mobile/mobile-context-window-source--phone-empty.png": "6b441f78899befd2cfe6c96fc6f13386aecdb24850410b35cdea89842339fa26",
      "docs/plans/opencode-context-and-acp-defaults/evidence/mobile/mobile-context-window-source--phone-recovered.png": "50c2ce3f92024df8fe25bea008e75963811b4d6ece469b35bf866c74df1ae017",
      "docs/plans/opencode-context-and-acp-defaults/evidence/mobile/mobile-context-window-source--phone-running.png": "42774a63147d06fb18e49016f965e0c837a36f6bb06272177c7c9802f57436e2",
      "docs/plans/opencode-context-and-acp-defaults/evidence/mobile/mobile-context-window-source--shortened.png": "e0c39caedd46ab8f49004bb7db579085906125b3aea4be7f1f7671e9c336d3d2",
      "docs/plans/opencode-context-and-acp-defaults/evidence/mobile/mobile-context-window-source--usage.png": "10265a5afb94ea8b70dd7784f03ed97b3f7bd8e43e2d8717efbdeedf8a8c9a8a",
      "docs/plans/opencode-context-and-acp-defaults/evidence/public-docs.txt": "ad94bca633a67dfb0523c9f471165c53bf87867a1f927a2e2047381a6341c8e4",
      "docs/plans/opencode-context-and-acp-defaults/evidence/spec-validation.txt": "5bdbfea943c1845a59f7eec845f560f05640ed274d664f79241c26e0acacbebc",
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-e2e-desktop-context.txt": "6cff96a10dc3880d028d92558ad274a20b4261c95231df13e5dee68d27968afc",
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-e2e-mobile-context.txt": "6d78200300413b922c144bc9b4cab31b6d95e3122b29ad91e0a67fd9094fc7e5",
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-go-adapters-process.txt": "3e213267c6b8c4f775ae9611440ee0ed2eb6922d7c4d71a93ea5345513a46bfc",
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-mock-agent-fixture.txt": "bc13e677aa303da3948749915db9c24fc9ba42cce7a59579178c309293057db0",
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-opencode-plugin.txt": "408cb6589fa7abaaf89f17d9e1544bea734d6bf763ce9c894af8f943993d46a3",
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-real-e2e.txt": "5fe9b47d578fdd12e1a47c3d6b7e85420113f6d4e51a7884fdb89b17af36d010"
    }
  },
  {
    "id": "native-step",
    "attempt": 2,
    "revision": "c44c4887bdac65ed5057541a2e6ade4f3a567004",
    "observed": "Fresh real-CLI E2E passed on the rebuilt and verified plugin artifact with OpenCode 2.5.1: plugin context appeared at used=120 size=200000 before completion, refreshed to used=250 after 9.9996s from the first sample while the turn stayed open, and native ACP delivered used=380 before complete. OpenCode 2.4.2 stayed on ordinary chat with no plugin context events; adapter and real shell/scheduled runs passed.",
    "digest": "88008d828824baee892a1acbefa0f045d234ab3b5fcbf1a9d4c78671c0e84f65",
    "verdict": "pass",
    "resolution": "Merged main for the SSO workflow dependencies. Rechecked the affected paths against the integrated tree.",
    "evidence": [
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-real-e2e.txt",
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-go-adapters-process.txt",
      "docs/plans/opencode-context-and-acp-defaults/evidence/main-sync/checks.txt"
    ],
    "sha256": {
      "docs/plans/opencode-context-and-acp-defaults/evidence/main-sync/checks.txt": "935c97971434b14f02a290f279d49a2345ed190b7572486f0e00452d4901677d",
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-go-adapters-process.txt": "3e213267c6b8c4f775ae9611440ee0ed2eb6922d7c4d71a93ea5345513a46bfc",
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-real-e2e.txt": "5fe9b47d578fdd12e1a47c3d6b7e85420113f6d4e51a7884fdb89b17af36d010"
    }
  },
  {
    "id": "burst-budget",
    "attempt": 2,
    "revision": "c44c4887bdac65ed5057541a2e6ade4f3a567004",
    "observed": "The opencode plugin suite passed 79/79 tests on the merged tree, covering fake-clock timestamps, cached model lookup, the 100-step burst emitting at 0 and 10s, duplicate suppression, continuous 60s emission count, independent session deadlines, stalled outbox pressure, cancellation, model change, native takeover, revoked-binding stale attribution, completed-step replay, created-watermark rejection of evicted identity replays, ambiguous ordering rejection, healthy later lower readings, backpressure acknowledgment/gap restoration, and bounded lookup failure/timeout/teardown recovery. TestOpenCodeContextBudget passed with counting persistence and publication doubles: two plugin samples produced two metadata writes, two authoritative reads and two publications while preserving native compaction counts.",
    "digest": "88008d828824baee892a1acbefa0f045d234ab3b5fcbf1a9d4c78671c0e84f65",
    "verdict": "pass",
    "resolution": "Merged main for the SSO workflow dependencies. Rechecked the affected paths against the integrated tree.",
    "evidence": [
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-opencode-plugin.txt",
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-orchestrator-budget.txt",
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-go-adapters-process.txt",
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-reviewer-probe.txt",
      "docs/plans/opencode-context-and-acp-defaults/evidence/main-sync/checks.txt"
    ],
    "sha256": {
      "docs/plans/opencode-context-and-acp-defaults/evidence/main-sync/checks.txt": "935c97971434b14f02a290f279d49a2345ed190b7572486f0e00452d4901677d",
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-go-adapters-process.txt": "3e213267c6b8c4f775ae9611440ee0ed2eb6922d7c4d71a93ea5345513a46bfc",
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-opencode-plugin.txt": "408cb6589fa7abaaf89f17d9e1544bea734d6bf763ce9c894af8f943993d46a3",
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-orchestrator-budget.txt": "792f6356a5641feb1442fbf03536f48310c3213fb7da2d231dae9044fad12514",
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-reviewer-probe.txt": "dadb38555cf78761ee52cdf4386bec88e09da04eafba146d5099a4aa929e919a"
    }
  },
  {
    "id": "ordering",
    "attempt": 2,
    "revision": "c44c4887bdac65ed5057541a2e6ade4f3a567004",
    "observed": "TestOpenCodeContextOrdering and focused process/adapter/SQLite/watcher/mock-agent tests passed on the merged tree, rejecting stale generations, out-of-order and duplicate steps while native ACP took precedence immediately and terminal states revoked sampling. Retained PostgreSQL 16 parity evidence (native/plugin/native, excluded baselines, reset and compaction counts) and the 64/65/100-step replay probes remain valid because the feature patch is byte-identical.",
    "digest": "88008d828824baee892a1acbefa0f045d234ab3b5fcbf1a9d4c78671c0e84f65",
    "verdict": "pass",
    "resolution": "Merged main for the SSO workflow dependencies. Rechecked the affected paths against the integrated tree.",
    "evidence": [
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-go-adapters-process.txt",
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-opencode-plugin.txt",
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-repository-watcher.txt",
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-mock-agent-fixture.txt",
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-postgres-context-window.txt",
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-reviewer-probe.txt",
      "docs/plans/opencode-context-and-acp-defaults/evidence/main-sync/checks.txt"
    ],
    "sha256": {
      "docs/plans/opencode-context-and-acp-defaults/evidence/main-sync/checks.txt": "935c97971434b14f02a290f279d49a2345ed190b7572486f0e00452d4901677d",
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-go-adapters-process.txt": "3e213267c6b8c4f775ae9611440ee0ed2eb6922d7c4d71a93ea5345513a46bfc",
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-mock-agent-fixture.txt": "bc13e677aa303da3948749915db9c24fc9ba42cce7a59579178c309293057db0",
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-opencode-plugin.txt": "408cb6589fa7abaaf89f17d9e1544bea734d6bf763ce9c894af8f943993d46a3",
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-postgres-context-window.txt": "2be37f74481242678c0b1898533917685857d346a6e06c119e0113883565734f",
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-repository-watcher.txt": "2d86edab6de7fc6a334abd351b476f0c52a6a9bedf28c2286d9669c8f2f259cc",
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-reviewer-probe.txt": "dadb38555cf78761ee52cdf4386bec88e09da04eafba146d5099a4aa929e919a"
    }
  },
  {
    "id": "running-ring",
    "attempt": 2,
    "revision": "c44c4887bdac65ed5057541a2e6ade4f3a567004",
    "observed": "Fresh managed chromium context-window specs passed 4/4 and mobile-chrome passed 4/4 on the merged tree: first evidence appeared during the held turn, burst values kept the ring steady, the existing details showed 120.0K of 1.0M tokens, the native ACP reading recovered immediately, and reload retained the value on both layouts. Retained desktop and phone captures and review verdicts remain valid because rendered UI sources are unchanged.",
    "digest": "88008d828824baee892a1acbefa0f045d234ab3b5fcbf1a9d4c78671c0e84f65",
    "verdict": "pass",
    "resolution": "Merged main for the SSO workflow dependencies. Rechecked the affected paths against the integrated tree.",
    "evidence": [
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-e2e-desktop-context.txt",
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-e2e-mobile-context.txt",
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-real-e2e.txt",
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-mock-agent-fixture.txt",
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-opencode-plugin.txt",
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-go-adapters-process.txt",
      "docs/plans/opencode-context-and-acp-defaults/evidence/public-docs.txt",
      "docs/plans/opencode-context-and-acp-defaults/evidence/spec-validation.txt",
      "docs/plans/opencode-context-and-acp-defaults/evidence/git-diff-check.txt",
      "docs/plans/opencode-context-and-acp-defaults/evidence/desktop/context-window-source--desktop-empty.png",
      "docs/plans/opencode-context-and-acp-defaults/evidence/desktop/context-window-source--desktop-running.png",
      "docs/plans/opencode-context-and-acp-defaults/evidence/desktop/context-window-source--desktop-details.png",
      "docs/plans/opencode-context-and-acp-defaults/evidence/desktop/context-window-source--desktop-recovered.png",
      "docs/plans/opencode-context-and-acp-defaults/evidence/mobile/mobile-context-window-source--phone-empty.png",
      "docs/plans/opencode-context-and-acp-defaults/evidence/mobile/mobile-context-window-source--phone-running.png",
      "docs/plans/opencode-context-and-acp-defaults/evidence/mobile/mobile-context-window-source--phone-details.png",
      "docs/plans/opencode-context-and-acp-defaults/evidence/mobile/mobile-context-window-source--phone-recovered.png",
      "docs/plans/opencode-context-and-acp-defaults/evidence/desktop/context-window-source--context-source-help.png",
      "docs/plans/opencode-context-and-acp-defaults/evidence/desktop/context-window-source--context-window-unmeasured.png",
      "docs/plans/opencode-context-and-acp-defaults/evidence/mobile/mobile-context-window-source--large-text.png",
      "docs/plans/opencode-context-and-acp-defaults/evidence/mobile/mobile-context-window-source--long-draft.png",
      "docs/plans/opencode-context-and-acp-defaults/evidence/mobile/mobile-context-window-source--shortened.png",
      "docs/plans/opencode-context-and-acp-defaults/evidence/mobile/mobile-context-window-source--usage.png",
      "docs/plans/opencode-context-and-acp-defaults/evidence/main-sync/checks.txt"
    ],
    "review": {
      "desktop/empty": {
        "capture": "docs/plans/opencode-context-and-acp-defaults/evidence/desktop/context-window-source--desktop-empty.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Desktop running chat before the first context sample shows no ring and keeps the existing composer layout.",
        "visual": "Desktop running chat before the first context sample shows no ring and keeps the existing composer layout."
      },
      "desktop/running": {
        "capture": "docs/plans/opencode-context-and-acp-defaults/evidence/desktop/context-window-source--desktop-running.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Desktop running composer keeps the ring compact and anchored without shifting controls.",
        "visual": "Desktop running composer keeps the ring compact and anchored without shifting controls."
      },
      "desktop/details": {
        "capture": "docs/plans/opencode-context-and-acp-defaults/evidence/desktop/context-window-source--desktop-details.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Desktop context details show 12% (120.0K of 1.0M tokens, Source ACP, Compactions 0) in the anchored popover without overflow.",
        "visual": "Desktop context details show 12% (120.0K of 1.0M tokens, Source ACP, Compactions 0) in the anchored popover without overflow."
      },
      "desktop/recovered": {
        "capture": "docs/plans/opencode-context-and-acp-defaults/evidence/desktop/context-window-source--desktop-recovered.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Desktop recovered reading shows 18% (180.0K of 1.0M tokens, Source ACP, Compactions 0) with native precedence retained.",
        "visual": "Desktop recovered reading shows 18% (180.0K of 1.0M tokens, Source ACP, Compactions 0) with native precedence retained."
      },
      "phone/empty": {
        "capture": "docs/plans/opencode-context-and-acp-defaults/evidence/mobile/mobile-context-window-source--phone-empty.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Phone running chat before the first sample keeps the empty state and reachable composer controls.",
        "visual": "Phone running chat before the first sample keeps the empty state and reachable composer controls."
      },
      "phone/running": {
        "capture": "docs/plans/opencode-context-and-acp-defaults/evidence/mobile/mobile-context-window-source--phone-running.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Phone running composer shows the compact ring without overflowing the fixed composer.",
        "visual": "Phone running composer shows the compact ring without overflowing the fixed composer."
      },
      "phone/details": {
        "capture": "docs/plans/opencode-context-and-acp-defaults/evidence/mobile/mobile-context-window-source--phone-details.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Phone context details show 12% (120.0K of 1.0M tokens, Source ACP, Compactions 0) inside the viewport.",
        "visual": "Phone context details show 12% (120.0K of 1.0M tokens, Source ACP, Compactions 0) inside the viewport."
      },
      "phone/recovered": {
        "capture": "docs/plans/opencode-context-and-acp-defaults/evidence/mobile/mobile-context-window-source--phone-recovered.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Phone recovered reading shows 18% (180.0K of 1.0M tokens, Source ACP, Compactions 0) with touch access preserved.",
        "visual": "Phone recovered reading shows 18% (180.0K of 1.0M tokens, Source ACP, Compactions 0) with touch access preserved."
      }
    },
    "sha256": {
      "docs/plans/opencode-context-and-acp-defaults/evidence/desktop/context-window-source--context-source-help.png": "7f11928b31b77487109810cac2ef436b4d5246a9cbb7e986af1d8d870b088ff3",
      "docs/plans/opencode-context-and-acp-defaults/evidence/desktop/context-window-source--context-window-unmeasured.png": "6e286eeba0bd40ea865a31739c87e65c8c5f1d08fa16b9014586bc7c3e779538",
      "docs/plans/opencode-context-and-acp-defaults/evidence/desktop/context-window-source--desktop-details.png": "9681814207515fded31589f98438f2426ba9220ad67476142a7a792ebc8fda6d",
      "docs/plans/opencode-context-and-acp-defaults/evidence/desktop/context-window-source--desktop-empty.png": "921be19407d07a14ea0e352bbbc26b804ab7b5567b8785fea484475fd379c018",
      "docs/plans/opencode-context-and-acp-defaults/evidence/desktop/context-window-source--desktop-recovered.png": "e7c4330437aebaab5b7f3c38028c174bdf49daad4211b938dae80cacb2996210",
      "docs/plans/opencode-context-and-acp-defaults/evidence/desktop/context-window-source--desktop-running.png": "1a31fd2793d3976e053165debc5295032da1eac826da11dd5607bb6fcfc7c33c",
      "docs/plans/opencode-context-and-acp-defaults/evidence/git-diff-check.txt": "f6a7d2113895ff7c42d5ce1b8ed901898e65102abf499b98eebd4c7ba5a0c7a2",
      "docs/plans/opencode-context-and-acp-defaults/evidence/main-sync/checks.txt": "935c97971434b14f02a290f279d49a2345ed190b7572486f0e00452d4901677d",
      "docs/plans/opencode-context-and-acp-defaults/evidence/mobile/mobile-context-window-source--large-text.png": "fa6fa9c14d3a9b75533ec5cee250bf560383c09651e8fefc51eb484315110fa2",
      "docs/plans/opencode-context-and-acp-defaults/evidence/mobile/mobile-context-window-source--long-draft.png": "cd94bfcacc0ef20d6f698999bb66ccee861c6ff5d86f48b90f5f2903aba97ea2",
      "docs/plans/opencode-context-and-acp-defaults/evidence/mobile/mobile-context-window-source--phone-details.png": "62f9ae9a2b672950abb0552717702eb3648928eb54bbba3521df6f3ec1f951ec",
      "docs/plans/opencode-context-and-acp-defaults/evidence/mobile/mobile-context-window-source--phone-empty.png": "6b441f78899befd2cfe6c96fc6f13386aecdb24850410b35cdea89842339fa26",
      "docs/plans/opencode-context-and-acp-defaults/evidence/mobile/mobile-context-window-source--phone-recovered.png": "50c2ce3f92024df8fe25bea008e75963811b4d6ece469b35bf866c74df1ae017",
      "docs/plans/opencode-context-and-acp-defaults/evidence/mobile/mobile-context-window-source--phone-running.png": "42774a63147d06fb18e49016f965e0c837a36f6bb06272177c7c9802f57436e2",
      "docs/plans/opencode-context-and-acp-defaults/evidence/mobile/mobile-context-window-source--shortened.png": "e0c39caedd46ab8f49004bb7db579085906125b3aea4be7f1f7671e9c336d3d2",
      "docs/plans/opencode-context-and-acp-defaults/evidence/mobile/mobile-context-window-source--usage.png": "10265a5afb94ea8b70dd7784f03ed97b3f7bd8e43e2d8717efbdeedf8a8c9a8a",
      "docs/plans/opencode-context-and-acp-defaults/evidence/public-docs.txt": "ad94bca633a67dfb0523c9f471165c53bf87867a1f927a2e2047381a6341c8e4",
      "docs/plans/opencode-context-and-acp-defaults/evidence/spec-validation.txt": "5bdbfea943c1845a59f7eec845f560f05640ed274d664f79241c26e0acacbebc",
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-e2e-desktop-context.txt": "6cff96a10dc3880d028d92558ad274a20b4261c95231df13e5dee68d27968afc",
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-e2e-mobile-context.txt": "6d78200300413b922c144bc9b4cab31b6d95e3122b29ad91e0a67fd9094fc7e5",
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-go-adapters-process.txt": "3e213267c6b8c4f775ae9611440ee0ed2eb6922d7c4d71a93ea5345513a46bfc",
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-mock-agent-fixture.txt": "bc13e677aa303da3948749915db9c24fc9ba42cce7a59579178c309293057db0",
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-opencode-plugin.txt": "408cb6589fa7abaaf89f17d9e1544bea734d6bf763ce9c894af8f943993d46a3",
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-real-e2e.txt": "5fe9b47d578fdd12e1a47c3d6b7e85420113f6d4e51a7884fdb89b17af36d010"
    }
  },
  {
    "id": "native-step",
    "attempt": 3,
    "revision": "5ac20550c10e671ab4c717caffa0936001d8abc4",
    "observed": "Fresh real-CLI E2E passed on the final tree: OpenCode 2.5.1 emitted plugin context used=120 size=200000 before tool step 2, refreshed to used=250 after 9.9987s while the turn remained open, then native ACP used=380 before complete. OpenCode 2.4.2 stayed on ordinary chat with no plugin context events; packaged 2.2.0/2.4.2 shell outcomes and the scheduled turn passed. Focused process, opencodeplugin, adapter and mock-agent tests plus changed-Go lint passed; plugin 79/79 tests and artifact verification passed.",
    "digest": "2fb849df59942afbd5a38d052d06cd06dc45100f1ca144c0a1dc928995881a3e",
    "verdict": "pass",
    "resolution": "Recorded fresh attempt after the Greptile delayed-config fix (wait for the plugin-requested config revision before enabling prompt context binding) and ACP v2 preview compatibility/compaction changes.",
    "evidence": [
      "docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/base-drift.txt",
      "docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/go-focused.txt",
      "docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/go-lint.txt",
      "docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/real-e2e.txt",
      "docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/plugin.txt"
    ],
    "sha256": {
      "docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/base-drift.txt": "7c4128286499ba2892fd122752a4106878d55eb63d3ed60607cb24b39daddc5d",
      "docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/go-focused.txt": "f157c0a7ad719bc265d5950646f4479db9de2d5e18b68a47c8d3e380c821faf1",
      "docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/go-lint.txt": "134e905ae01fd4e77a39555b8779279bffe3a3becf05b4666116b6c893c52761",
      "docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/plugin.txt": "8df915228e5396e5afff74c8d7b1296699a9c0950194079227e42b2c424c41e5",
      "docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/real-e2e.txt": "aaba6349c4c2eccd4da81af478752a4811935425db542aaa7a79357a569248e2"
    }
  },
  {
    "id": "burst-budget",
    "attempt": 3,
    "revision": "5ac20550c10e671ab4c717caffa0936001d8abc4",
    "observed": "Plugin typecheck and all 79 tests passed with build and artifact check verified (sha256 0cbd8defc9177e05da737f01a322b311926c55b20a2230d8f037ca7e9772e929, 78416 bytes), covering the 100-step burst, duplicate suppression, outbox backpressure, cancellation, native takeover and bounded lookup recovery. TestOpenCodeContextBudget also passed on the final tree with counting persistence and publication doubles; prior unchanged reviewer-probe evidence remains valid.",
    "digest": "2fb849df59942afbd5a38d052d06cd06dc45100f1ca144c0a1dc928995881a3e",
    "verdict": "pass",
    "resolution": "Re-ran the plugin typecheck, test, build and artifact checks on the final tree; plugin and orchestrator behavior sources are unchanged, so prior fake-clock budget and reviewer-probe evidence remains valid.",
    "evidence": [
      "docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/base-drift.txt",
      "docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/go-focused.txt",
      "docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/go-lint.txt",
      "docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/plugin.txt",
      "docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/orchestrator-budget.txt",
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-reviewer-probe.txt"
    ],
    "sha256": {
      "docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/base-drift.txt": "7c4128286499ba2892fd122752a4106878d55eb63d3ed60607cb24b39daddc5d",
      "docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/go-focused.txt": "f157c0a7ad719bc265d5950646f4479db9de2d5e18b68a47c8d3e380c821faf1",
      "docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/go-lint.txt": "134e905ae01fd4e77a39555b8779279bffe3a3becf05b4666116b6c893c52761",
      "docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/orchestrator-budget.txt": "efc3309367dae70fe048c4fb3257140bae7d254704eb0800ca6b04ea5fa99c16",
      "docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/plugin.txt": "8df915228e5396e5afff74c8d7b1296699a9c0950194079227e42b2c424c41e5",
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-reviewer-probe.txt": "dadb38555cf78761ee52cdf4386bec88e09da04eafba146d5099a4aa929e919a"
    }
  },
  {
    "id": "ordering",
    "attempt": 3,
    "revision": "5ac20550c10e671ab4c717caffa0936001d8abc4",
    "observed": "Focused Go suite passed on the final tree including TestOpenCodePluginWaitConfigAppliedRequiresNextPluginRequest and TestOpenCodeContextBindingWaitsForPluginConfigApplication, proving context binding does not return until the plugin requests its next configuration revision. Existing ordering, stale-generation and native-precedence tests passed; changed-Go lint reported 0 issues. Fresh desktop and mobile context Playwright runs passed with the ordered ACP v2 fixture.",
    "digest": "2fb849df59942afbd5a38d052d06cd06dc45100f1ca144c0a1dc928995881a3e",
    "verdict": "pass",
    "resolution": "Address the Greptile delayed-config finding with explicit plugin-requested revision tracking and manager wait after enabling context binding; added host and process regression tests and reran ordered context journeys on desktop and phone.",
    "evidence": [
      "docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/base-drift.txt",
      "docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/go-focused.txt",
      "docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/go-lint.txt",
      "docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/e2e-desktop-context.txt",
      "docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/e2e-mobile-context.txt",
      "docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/plugin.txt",
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-postgres-context-window.txt",
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-repository-watcher.txt",
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-reviewer-probe.txt"
    ],
    "sha256": {
      "docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/base-drift.txt": "7c4128286499ba2892fd122752a4106878d55eb63d3ed60607cb24b39daddc5d",
      "docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/e2e-desktop-context.txt": "eed64c41b0b63bf69e335fe6c470adeadeb9110f6f3e36729ee98ce98850e3d6",
      "docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/e2e-mobile-context.txt": "0120b431dafa157c24bc2b3a0a71bc8a63b736fedac584909a64a3c4a5d44864",
      "docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/go-focused.txt": "f157c0a7ad719bc265d5950646f4479db9de2d5e18b68a47c8d3e380c821faf1",
      "docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/go-lint.txt": "134e905ae01fd4e77a39555b8779279bffe3a3becf05b4666116b6c893c52761",
      "docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/plugin.txt": "8df915228e5396e5afff74c8d7b1296699a9c0950194079227e42b2c424c41e5",
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-postgres-context-window.txt": "2be37f74481242678c0b1898533917685857d346a6e06c119e0113883565734f",
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-repository-watcher.txt": "2d86edab6de7fc6a334abd351b476f0c52a6a9bedf28c2286d9669c8f2f259cc",
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-reviewer-probe.txt": "dadb38555cf78761ee52cdf4386bec88e09da04eafba146d5099a4aa929e919a"
    }
  },
  {
    "id": "running-ring",
    "attempt": 3,
    "revision": "5ac20550c10e671ab4c717caffa0936001d8abc4",
    "observed": "Fresh desktop chromium and mobile-chrome context-window-source runs passed 4/4 each on the final binary: first usage appeared before completion, burst values kept the ring steady, details showed 120.0K of 1.0M tokens, native ACP precedence recovered immediately and reload retained the reading. The ordered fixture opted into ACP v2 preview to exercise delegated script, usage and context projection. Web typecheck/lint, changed-Go lint and git diff check passed.",
    "digest": "2fb849df59942afbd5a38d052d06cd06dc45100f1ca144c0a1dc928995881a3e",
    "verdict": "pass",
    "resolution": "Refreshed managed desktop and mobile context-window journeys on the final binary with the ordered fixture opted into ACP v2 preview; rendered UI sources are unchanged, so retained captures and visual review remain valid.",
    "evidence": [
      "docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/base-drift.txt",
      "docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/go-focused.txt",
      "docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/go-lint.txt",
      "docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/e2e-desktop-context.txt",
      "docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/e2e-mobile-context.txt",
      "docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/web-typecheck-lint.txt",
      "docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/real-e2e.txt",
      "docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/plugin.txt",
      "docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/git-diff-check.txt",
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-e2e-desktop-context.txt",
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-e2e-mobile-context.txt",
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-real-e2e.txt",
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-mock-agent-fixture.txt",
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-opencode-plugin.txt",
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-go-adapters-process.txt",
      "docs/plans/opencode-context-and-acp-defaults/evidence/public-docs.txt",
      "docs/plans/opencode-context-and-acp-defaults/evidence/spec-validation.txt"
    ],
    "review": {
      "desktop/empty": {
        "capture": "docs/plans/opencode-context-and-acp-defaults/evidence/desktop/context-window-source--desktop-empty.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Desktop running chat before the first context sample shows no ring and keeps the existing composer layout.",
        "visual": "Desktop running chat before the first context sample shows no ring and keeps the existing composer layout."
      },
      "desktop/running": {
        "capture": "docs/plans/opencode-context-and-acp-defaults/evidence/desktop/context-window-source--desktop-running.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Desktop running composer keeps the ring compact and anchored without shifting controls.",
        "visual": "Desktop running composer keeps the ring compact and anchored without shifting controls."
      },
      "desktop/details": {
        "capture": "docs/plans/opencode-context-and-acp-defaults/evidence/desktop/context-window-source--desktop-details.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Desktop context details show 12% (120.0K of 1.0M tokens, Source ACP, Compactions 0) in the anchored popover without overflow.",
        "visual": "Desktop context details show 12% (120.0K of 1.0M tokens, Source ACP, Compactions 0) in the anchored popover without overflow."
      },
      "desktop/recovered": {
        "capture": "docs/plans/opencode-context-and-acp-defaults/evidence/desktop/context-window-source--desktop-recovered.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Desktop recovered reading shows 18% (180.0K of 1.0M tokens, Source ACP, Compactions 0) with native precedence retained.",
        "visual": "Desktop recovered reading shows 18% (180.0K of 1.0M tokens, Source ACP, Compactions 0) with native precedence retained."
      },
      "phone/empty": {
        "capture": "docs/plans/opencode-context-and-acp-defaults/evidence/mobile/mobile-context-window-source--phone-empty.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Phone running chat before the first sample keeps the empty state and reachable composer controls.",
        "visual": "Phone running chat before the first sample keeps the empty state and reachable composer controls."
      },
      "phone/running": {
        "capture": "docs/plans/opencode-context-and-acp-defaults/evidence/mobile/mobile-context-window-source--phone-running.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Phone running composer shows the compact ring without overflowing the fixed composer.",
        "visual": "Phone running composer shows the compact ring without overflowing the fixed composer."
      },
      "phone/details": {
        "capture": "docs/plans/opencode-context-and-acp-defaults/evidence/mobile/mobile-context-window-source--phone-details.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Phone context details show 12% (120.0K of 1.0M tokens, Source ACP, Compactions 0) inside the viewport.",
        "visual": "Phone context details show 12% (120.0K of 1.0M tokens, Source ACP, Compactions 0) inside the viewport."
      },
      "phone/recovered": {
        "capture": "docs/plans/opencode-context-and-acp-defaults/evidence/mobile/mobile-context-window-source--phone-recovered.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Phone recovered reading shows 18% (180.0K of 1.0M tokens, Source ACP, Compactions 0) with touch access preserved.",
        "visual": "Phone recovered reading shows 18% (180.0K of 1.0M tokens, Source ACP, Compactions 0) with touch access preserved."
      }
    },
    "sha256": {
      "docs/plans/opencode-context-and-acp-defaults/evidence/desktop/context-window-source--desktop-details.png": "9681814207515fded31589f98438f2426ba9220ad67476142a7a792ebc8fda6d",
      "docs/plans/opencode-context-and-acp-defaults/evidence/desktop/context-window-source--desktop-empty.png": "921be19407d07a14ea0e352bbbc26b804ab7b5567b8785fea484475fd379c018",
      "docs/plans/opencode-context-and-acp-defaults/evidence/desktop/context-window-source--desktop-recovered.png": "e7c4330437aebaab5b7f3c38028c174bdf49daad4211b938dae80cacb2996210",
      "docs/plans/opencode-context-and-acp-defaults/evidence/desktop/context-window-source--desktop-running.png": "1a31fd2793d3976e053165debc5295032da1eac826da11dd5607bb6fcfc7c33c",
      "docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/base-drift.txt": "7c4128286499ba2892fd122752a4106878d55eb63d3ed60607cb24b39daddc5d",
      "docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/e2e-desktop-context.txt": "eed64c41b0b63bf69e335fe6c470adeadeb9110f6f3e36729ee98ce98850e3d6",
      "docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/e2e-mobile-context.txt": "0120b431dafa157c24bc2b3a0a71bc8a63b736fedac584909a64a3c4a5d44864",
      "docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/git-diff-check.txt": "f6a7d2113895ff7c42d5ce1b8ed901898e65102abf499b98eebd4c7ba5a0c7a2",
      "docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/go-focused.txt": "f157c0a7ad719bc265d5950646f4479db9de2d5e18b68a47c8d3e380c821faf1",
      "docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/go-lint.txt": "134e905ae01fd4e77a39555b8779279bffe3a3becf05b4666116b6c893c52761",
      "docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/plugin.txt": "8df915228e5396e5afff74c8d7b1296699a9c0950194079227e42b2c424c41e5",
      "docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/real-e2e.txt": "aaba6349c4c2eccd4da81af478752a4811935425db542aaa7a79357a569248e2",
      "docs/plans/opencode-context-and-acp-defaults/evidence/fixup-6036/web-typecheck-lint.txt": "204e8a9894abcf9179cd32eca3dd7351d2b817c7f61057084dfd09448191e750",
      "docs/plans/opencode-context-and-acp-defaults/evidence/mobile/mobile-context-window-source--phone-details.png": "62f9ae9a2b672950abb0552717702eb3648928eb54bbba3521df6f3ec1f951ec",
      "docs/plans/opencode-context-and-acp-defaults/evidence/mobile/mobile-context-window-source--phone-empty.png": "6b441f78899befd2cfe6c96fc6f13386aecdb24850410b35cdea89842339fa26",
      "docs/plans/opencode-context-and-acp-defaults/evidence/mobile/mobile-context-window-source--phone-recovered.png": "50c2ce3f92024df8fe25bea008e75963811b4d6ece469b35bf866c74df1ae017",
      "docs/plans/opencode-context-and-acp-defaults/evidence/mobile/mobile-context-window-source--phone-running.png": "42774a63147d06fb18e49016f965e0c837a36f6bb06272177c7c9802f57436e2",
      "docs/plans/opencode-context-and-acp-defaults/evidence/public-docs.txt": "ad94bca633a67dfb0523c9f471165c53bf87867a1f927a2e2047381a6341c8e4",
      "docs/plans/opencode-context-and-acp-defaults/evidence/spec-validation.txt": "5bdbfea943c1845a59f7eec845f560f05640ed274d664f79241c26e0acacbebc",
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-e2e-desktop-context.txt": "6cff96a10dc3880d028d92558ad274a20b4261c95231df13e5dee68d27968afc",
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-e2e-mobile-context.txt": "6d78200300413b922c144bc9b4cab31b6d95e3122b29ad91e0a67fd9094fc7e5",
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-go-adapters-process.txt": "3e213267c6b8c4f775ae9611440ee0ed2eb6922d7c4d71a93ea5345513a46bfc",
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-mock-agent-fixture.txt": "bc13e677aa303da3948749915db9c24fc9ba42cce7a59579178c309293057db0",
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-opencode-plugin.txt": "408cb6589fa7abaaf89f17d9e1544bea734d6bf763ce9c894af8f943993d46a3",
      "docs/plans/opencode-context-and-acp-defaults/evidence/task02-real-e2e.txt": "5fe9b47d578fdd12e1a47c3d6b7e85420113f6d4e51a7884fdb89b17af36d010"
    }
  },
  {
    "id": "native-step",
    "attempt": 4,
    "revision": "working tree on fe42fd9123 + replay/child attribution fix",
    "observed": "Unchanged real OpenCode E2E evidence remains valid (2.5.1 120 -> 250 after ~10s -> native 380; 2.4.2 ineligible). Final ACP v2 replay/child projection fix passed full acpv2 tests, reviewer overlay TestRenewalReplay, changed-Go lint (0 issues) and git diff check.",
    "digest": "4c22ce25af60e1e6684fe836b88a35c901bedf750e2a0cc6fd3ca030806b5b28",
    "verdict": "pass",
    "resolution": "Fixed blocked renewal findings: replay rebuilds compaction/notice state without batch writes or panic; child updates keep parent/turn attribution and per-session compaction keys; muted/invalid notices emit nothing. Added wire replay/child tests; TestRenewalReplay passes.",
    "evidence": [
      "docs/plans/opencode-context-and-acp-defaults/evidence/fixup-replay/go-tests.txt",
      "docs/plans/opencode-context-and-acp-defaults/evidence/fixup-replay/go-lint.txt",
      "docs/plans/opencode-context-and-acp-defaults/evidence/fixup-replay/git-diff-check.txt"
    ],
    "sha256": {
      "docs/plans/opencode-context-and-acp-defaults/evidence/fixup-replay/git-diff-check.txt": "f6a7d2113895ff7c42d5ce1b8ed901898e65102abf499b98eebd4c7ba5a0c7a2",
      "docs/plans/opencode-context-and-acp-defaults/evidence/fixup-replay/go-lint.txt": "e5fd1694ad4620984165d053b6425ae137bd3e54dad14e2b4003a3ff6c78cef2",
      "docs/plans/opencode-context-and-acp-defaults/evidence/fixup-replay/go-tests.txt": "b43700e32f861dac045275eef71670d30021f06c3e04e4339065782df0490a72"
    }
  },
  {
    "id": "burst-budget",
    "attempt": 4,
    "revision": "working tree on fe42fd9123 + replay/child attribution fix",
    "observed": "Plugin 79/79, artifact verification and TestOpenCodeContextBudget evidence remain valid. Final ACP v2 replay/child projection fix passed full acpv2 tests, reviewer overlay TestRenewalReplay, changed-Go lint (0 issues) and git diff check.",
    "digest": "4c22ce25af60e1e6684fe836b88a35c901bedf750e2a0cc6fd3ca030806b5b28",
    "verdict": "pass",
    "resolution": "Fixed blocked renewal findings: replay rebuilds compaction/notice state without batch writes or panic; child updates keep parent/turn attribution and per-session compaction keys; muted/invalid notices emit nothing. Added wire replay/child tests; TestRenewalReplay passes.",
    "evidence": [
      "docs/plans/opencode-context-and-acp-defaults/evidence/fixup-replay/go-tests.txt",
      "docs/plans/opencode-context-and-acp-defaults/evidence/fixup-replay/go-lint.txt",
      "docs/plans/opencode-context-and-acp-defaults/evidence/fixup-replay/git-diff-check.txt"
    ],
    "sha256": {
      "docs/plans/opencode-context-and-acp-defaults/evidence/fixup-replay/git-diff-check.txt": "f6a7d2113895ff7c42d5ce1b8ed901898e65102abf499b98eebd4c7ba5a0c7a2",
      "docs/plans/opencode-context-and-acp-defaults/evidence/fixup-replay/go-lint.txt": "e5fd1694ad4620984165d053b6425ae137bd3e54dad14e2b4003a3ff6c78cef2",
      "docs/plans/opencode-context-and-acp-defaults/evidence/fixup-replay/go-tests.txt": "b43700e32f861dac045275eef71670d30021f06c3e04e4339065782df0490a72"
    }
  },
  {
    "id": "ordering",
    "attempt": 4,
    "revision": "working tree on fe42fd9123 + replay/child attribution fix",
    "observed": "Context binding ordering and real/desktop/mobile evidence remain valid. Final ACP v2 replay/child projection fix passed full acpv2 tests, reviewer overlay TestRenewalReplay, changed-Go lint (0 issues) and git diff check.",
    "digest": "4c22ce25af60e1e6684fe836b88a35c901bedf750e2a0cc6fd3ca030806b5b28",
    "verdict": "pass",
    "resolution": "Fixed blocked renewal findings: replay rebuilds compaction/notice state without batch writes or panic; child updates keep parent/turn attribution and per-session compaction keys; muted/invalid notices emit nothing. Added wire replay/child tests; TestRenewalReplay passes.",
    "evidence": [
      "docs/plans/opencode-context-and-acp-defaults/evidence/fixup-replay/go-tests.txt",
      "docs/plans/opencode-context-and-acp-defaults/evidence/fixup-replay/go-lint.txt",
      "docs/plans/opencode-context-and-acp-defaults/evidence/fixup-replay/git-diff-check.txt"
    ],
    "sha256": {
      "docs/plans/opencode-context-and-acp-defaults/evidence/fixup-replay/git-diff-check.txt": "f6a7d2113895ff7c42d5ce1b8ed901898e65102abf499b98eebd4c7ba5a0c7a2",
      "docs/plans/opencode-context-and-acp-defaults/evidence/fixup-replay/go-lint.txt": "e5fd1694ad4620984165d053b6425ae137bd3e54dad14e2b4003a3ff6c78cef2",
      "docs/plans/opencode-context-and-acp-defaults/evidence/fixup-replay/go-tests.txt": "b43700e32f861dac045275eef71670d30021f06c3e04e4339065782df0490a72"
    }
  },
  {
    "id": "running-ring",
    "attempt": 4,
    "revision": "working tree on fe42fd9123 + replay/child attribution fix",
    "observed": "Desktop and mobile context-window E2E evidence remains valid; rendered UI sources are unchanged. Final ACP v2 replay/child projection fix passed full acpv2 tests, reviewer overlay TestRenewalReplay, changed-Go lint (0 issues) and git diff check.",
    "digest": "4c22ce25af60e1e6684fe836b88a35c901bedf750e2a0cc6fd3ca030806b5b28",
    "verdict": "pass",
    "resolution": "Fixed blocked renewal findings: replay rebuilds compaction/notice state without batch writes or panic; child updates keep parent/turn attribution and per-session compaction keys; muted/invalid notices emit nothing. Added wire replay/child tests; TestRenewalReplay passes.",
    "evidence": [
      "docs/plans/opencode-context-and-acp-defaults/evidence/fixup-replay/go-tests.txt",
      "docs/plans/opencode-context-and-acp-defaults/evidence/fixup-replay/go-lint.txt",
      "docs/plans/opencode-context-and-acp-defaults/evidence/fixup-replay/git-diff-check.txt"
    ],
    "review": {
      "desktop/empty": {
        "capture": "docs/plans/opencode-context-and-acp-defaults/evidence/desktop/context-window-source--desktop-empty.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Retained desktop/empty capture matches the approved context-window layout.",
        "visual": "Retained desktop/empty capture shows the approved readable state."
      },
      "desktop/running": {
        "capture": "docs/plans/opencode-context-and-acp-defaults/evidence/desktop/context-window-source--desktop-running.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Retained desktop/running capture matches the approved context-window layout.",
        "visual": "Retained desktop/running capture shows the approved readable state."
      },
      "desktop/details": {
        "capture": "docs/plans/opencode-context-and-acp-defaults/evidence/desktop/context-window-source--desktop-details.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Retained desktop/details capture matches the approved context-window layout.",
        "visual": "Retained desktop/details capture shows the approved readable state."
      },
      "desktop/recovered": {
        "capture": "docs/plans/opencode-context-and-acp-defaults/evidence/desktop/context-window-source--desktop-recovered.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Retained desktop/recovered capture matches the approved context-window layout.",
        "visual": "Retained desktop/recovered capture shows the approved readable state."
      },
      "phone/empty": {
        "capture": "docs/plans/opencode-context-and-acp-defaults/evidence/mobile/mobile-context-window-source--phone-empty.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Retained phone/empty capture matches the approved context-window layout.",
        "visual": "Retained phone/empty capture shows the approved readable state."
      },
      "phone/running": {
        "capture": "docs/plans/opencode-context-and-acp-defaults/evidence/mobile/mobile-context-window-source--phone-running.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Retained phone/running capture matches the approved context-window layout.",
        "visual": "Retained phone/running capture shows the approved readable state."
      },
      "phone/details": {
        "capture": "docs/plans/opencode-context-and-acp-defaults/evidence/mobile/mobile-context-window-source--phone-details.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Retained phone/details capture matches the approved context-window layout.",
        "visual": "Retained phone/details capture shows the approved readable state."
      },
      "phone/recovered": {
        "capture": "docs/plans/opencode-context-and-acp-defaults/evidence/mobile/mobile-context-window-source--phone-recovered.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Retained phone/recovered capture matches the approved context-window layout.",
        "visual": "Retained phone/recovered capture shows the approved readable state."
      }
    },
    "sha256": {
      "docs/plans/opencode-context-and-acp-defaults/evidence/desktop/context-window-source--desktop-details.png": "9681814207515fded31589f98438f2426ba9220ad67476142a7a792ebc8fda6d",
      "docs/plans/opencode-context-and-acp-defaults/evidence/desktop/context-window-source--desktop-empty.png": "921be19407d07a14ea0e352bbbc26b804ab7b5567b8785fea484475fd379c018",
      "docs/plans/opencode-context-and-acp-defaults/evidence/desktop/context-window-source--desktop-recovered.png": "e7c4330437aebaab5b7f3c38028c174bdf49daad4211b938dae80cacb2996210",
      "docs/plans/opencode-context-and-acp-defaults/evidence/desktop/context-window-source--desktop-running.png": "1a31fd2793d3976e053165debc5295032da1eac826da11dd5607bb6fcfc7c33c",
      "docs/plans/opencode-context-and-acp-defaults/evidence/fixup-replay/git-diff-check.txt": "f6a7d2113895ff7c42d5ce1b8ed901898e65102abf499b98eebd4c7ba5a0c7a2",
      "docs/plans/opencode-context-and-acp-defaults/evidence/fixup-replay/go-lint.txt": "e5fd1694ad4620984165d053b6425ae137bd3e54dad14e2b4003a3ff6c78cef2",
      "docs/plans/opencode-context-and-acp-defaults/evidence/fixup-replay/go-tests.txt": "b43700e32f861dac045275eef71670d30021f06c3e04e4339065782df0490a72",
      "docs/plans/opencode-context-and-acp-defaults/evidence/mobile/mobile-context-window-source--phone-details.png": "62f9ae9a2b672950abb0552717702eb3648928eb54bbba3521df6f3ec1f951ec",
      "docs/plans/opencode-context-and-acp-defaults/evidence/mobile/mobile-context-window-source--phone-empty.png": "6b441f78899befd2cfe6c96fc6f13386aecdb24850410b35cdea89842339fa26",
      "docs/plans/opencode-context-and-acp-defaults/evidence/mobile/mobile-context-window-source--phone-recovered.png": "50c2ce3f92024df8fe25bea008e75963811b4d6ece469b35bf866c74df1ae017",
      "docs/plans/opencode-context-and-acp-defaults/evidence/mobile/mobile-context-window-source--phone-running.png": "42774a63147d06fb18e49016f965e0c837a36f6bb06272177c7c9802f57436e2"
    }
  }
]
```
