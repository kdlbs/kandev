---
id: "02-scheduled-turns"
specification_version: 1
title: "Observe OpenCode scheduled runs in chat"
status: done
wave: 2
depends_on: ["01-negotiate"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-OPENCODE-PLUGIN-005
  - REQ-AGENTS-BACKGROUND-WORK-008
  - REQ-AGENTS-OPENCODE-PLUGIN-002
system_design:
  - ../../specs/agents/system-design/opencode-kandev-plugin.md
  - ../../specs/agents/system-design/background-work-opencode.md
acceptance_criteria:
  - AC-AGENTS-OPENCODE-PLUGIN-002.4
  - AC-AGENTS-OPENCODE-PLUGIN-005.1
  - AC-AGENTS-OPENCODE-PLUGIN-005.2
  - AC-AGENTS-BACKGROUND-WORK-008.2
  - AC-AGENTS-BACKGROUND-WORK-008.3
  - AC-AGENTS-BACKGROUND-WORK-008.4
  - AC-AGENTS-BACKGROUND-WORK-008.5
---

# Task 02: Observe OpenCode scheduled runs in chat

## Summary

First capture the native scenario. Verify the result at the consuming connection.

## In scope

First capture the native scenario. Require explicit root execution and automation evidence. Implement the negotiated behavior, regenerate embedded assets, bind after fallback and project via existing journal and queue. Check unauthorized callbacks, duplicate parts, user sends, permission isolation and workflow placement. Document supported limits.

## Out of scope

Remote launches, new flags, new scheduling services and historical import.

## Acceptance

- One attributed native run reaches the journal. Both disabled and unsupported variants preserve ordinary chat and shell behavior.
- One owner, ordered parts, no duplicate prompt or completion. Gaps remain uncertain. Success, failure and cancellation settle only the owning run.
- One live turn and tool, one terminal outcome, preserved input and exactly one queued send when safe.

## ASCII UI preview

Scheduled run in the existing desktop and phone conversation (AC-AGENTS-OPENCODE-PLUGIN-005.1 and .2). Both use the current responsive layout and localized states.

~~~text
Desktop                               Phone
[Session   Running]                   [Session   Running]
  Tool   Check review threads           Tool   Check review
  Assistant   Checking CI…                     threads
[Draft                 Queue]           Checking CI…
                                      [Draft       Queue]
~~~

After completion retain output and restore normal input. A failed or interrupted run shows its existing terminal state. Keep drafts and focus on reconnect and expose uncertainty while activity is unverified.

[Full preview](plan.md#ascii-ui-preview)

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/packages/opencode-plugin/README.md",
    "apps/packages/opencode-plugin/package.json",
    "apps/packages/opencode-plugin/src/behaviors/registry.ts",
    "apps/packages/opencode-plugin/src/behaviors/scheduled-turns.ts",
    "apps/packages/opencode-plugin/src/behaviors/types.ts",
    "apps/packages/opencode-plugin/src/core/core.ts",
    "apps/packages/opencode-plugin/src/core/outbox.ts",
    "apps/packages/opencode-plugin/src/index.ts",
    "apps/packages/opencode-plugin/src/protocol.ts",
    "apps/packages/opencode-plugin/test/core.test.mjs",
    "apps/packages/opencode-plugin/test/outbox.test.mjs",
    "apps/packages/opencode-plugin/test/registry.test.mjs",
    "apps/packages/opencode-plugin/test/scheduled-turns.test.mjs",
    "apps/backend/internal/agent/runtime/agentctl/agent.go",
    "apps/backend/internal/agent/runtime/agentctl/client_prompt_recovery.go",
    "apps/backend/internal/agent/runtime/lifecycle/event_types.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_events.go",
    "apps/backend/internal/agent/runtime/lifecycle/scheduled_turn_prompt_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/session.go",
    "apps/backend/internal/agent/runtime/lifecycle/testing_support.go",
    "apps/backend/internal/agent/runtime/lifecycle/types.go",
    "apps/backend/internal/agentctl/journal/journal.go",
    "apps/backend/internal/agentctl/journal/journal_identity.go",
    "apps/backend/internal/agentctl/journal/journal_operation.go",
    "apps/backend/internal/agentctl/journal/journal_operation_test.go",
    "apps/backend/internal/agentctl/journal/stream_rollover.go",
    "apps/backend/internal/agentctl/journal/successor_stream.go",
    "apps/backend/internal/agentctl/server/adapter/e2e/opencode_plugin_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_session.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/opencode_plugin_claims.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/opencode_scheduled_ownership_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/adapter.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/opencode_plugin_scheduled.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/opencode_scheduled_ownership_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/prompt.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/session.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/updates.go",
    "apps/backend/internal/agentctl/server/adapter/transport/shared/scheduled_ownership.go",
    "apps/backend/internal/agentctl/server/api/agent.go",
    "apps/backend/internal/agentctl/server/api/opencode_scheduled_prompt_test.go",
    "apps/backend/internal/agentctl/server/opencodeplugin/assets/artifact.json",
    "apps/backend/internal/agentctl/server/opencodeplugin/assets/index.mjs",
    "apps/backend/internal/agentctl/server/opencodeplugin/host.go",
    "apps/backend/internal/agentctl/server/opencodeplugin/limits.go",
    "apps/backend/internal/agentctl/server/opencodeplugin/registry.go",
    "apps/backend/internal/agentctl/server/opencodeplugin/registry_test.go",
    "apps/backend/internal/agentctl/server/opencodeplugin/scheduled_turns.go",
    "apps/backend/internal/agentctl/server/opencodeplugin/scheduled_turns_test.go",
    "apps/backend/internal/agentctl/server/process/manager.go",
    "apps/backend/internal/agentctl/server/process/offline_budget.go",
    "apps/backend/internal/agentctl/server/process/opencode_plugin_delivery.go",
    "apps/backend/internal/agentctl/server/process/opencode_plugin_launch.go",
    "apps/backend/internal/agentctl/server/process/opencode_scheduled.go",
    "apps/backend/internal/agentctl/server/process/opencode_scheduled_host_recovery_test.go",
    "apps/backend/internal/agentctl/server/process/opencode_scheduled_recovery.go",
    "apps/backend/internal/agentctl/server/process/opencode_scheduled_recovery_test.go",
    "apps/backend/internal/agentctl/server/process/opencode_scheduled_test.go",
    "apps/backend/internal/agentctl/server/process/opencode_scheduled_v2_test.go",
    "apps/backend/internal/agentctl/types/streams/agent.go",
    "apps/backend/internal/office/testharness/opencode_scheduled.go",
    "apps/backend/internal/office/testharness/routes.go",
    "apps/backend/internal/orchestrator/event_handlers_agent.go",
    "apps/backend/internal/orchestrator/event_handlers_streaming.go",
    "apps/backend/internal/orchestrator/scheduled_turn_lifecycle_test.go",
    "apps/backend/internal/orchestrator/watcher/watcher.go",
    "apps/web/e2e/playwright.config.ts",
    "apps/web/e2e/tests/task/opencode-scheduled-turn.spec.ts",
    "docs/public/agents-and-profiles.md",
    "docs/public/configuration.md",
    "docs/specs/agents/requirements/background-work.md",
    "docs/specs/agents/requirements/opencode-kandev-plugin.md",
    "docs/specs/agents/system-design/background-work-opencode.md",
    "docs/specs/agents/system-design/opencode-kandev-plugin.md"
  ],
  "scenarios": [
    {
      "id": "native",
      "ac": [
        "AC-AGENTS-OPENCODE-PLUGIN-002.4",
        "AC-AGENTS-OPENCODE-PLUGIN-005.1",
        "AC-AGENTS-BACKGROUND-WORK-008.5"
      ],
      "owner": "02-scheduled-turns",
      "setup": "Use isolated real OpenCode 2.5.1 with packaged plugin and local model stub",
      "action": "Schedule a harmless one-shot tool and final answer, finish the original prompt, then observe both streams through v1 fallback",
      "expected": "One attributed native run reaches the journal. Both disabled and unsupported variants preserve ordinary chat and shell behavior",
      "check": "TestOpenCodePluginScheduledTurn",
      "surfaces": []
    },
    {
      "id": "ownership",
      "ac": [
        "AC-AGENTS-OPENCODE-PLUGIN-005.2",
        "AC-AGENTS-BACKGROUND-WORK-008.2",
        "AC-AGENTS-BACKGROUND-WORK-008.3",
        "AC-AGENTS-BACKGROUND-WORK-008.4"
      ],
      "owner": "02-scheduled-turns",
      "setup": "Bind a root session, queue input and inject overlapping, mirrored, child and stale events",
      "action": "Race admission on ACP v1 fallback and ACP v2, queue input, inject unsolicited ACP frames, acknowledge event history before live terminals and before restart/rebinding or uncertainty settlement, restart mid-run with prefix replay or lost replay through the real host config and journal, and append suffixes",
      "expected": "One owner, ordered parts, no duplicate prompt, frame or completion. Partial restart restores only open verified runs, preserves finished runs and successor prompts, and marks lost replay explicitly uncertain. Bounded durable operation state survives acknowledgement pruning, compaction, reopen and idle rollover while abandoned stream state is removed; live and recovered matching terminals settle once, finished replay stays closed, and foreign or unproven terminals remain rejected. Host binding reconciliation reconstructs durable open runs, signals deterministic uncertainty before any native event, preserves queued input, accepts only matching attributed suffixes and terminals, and still rejects terminals without durable open evidence. Gaps remain uncertain. Success, failure and cancellation settle only the owning run",
      "check": "TestScheduledTurnOwnership, TestScheduledTurnPartialRestartRestoresOwnershipAndAppendsOnce, TestScheduledTurnLossWithoutReplayRecordsExplicitUncertainty, TestScheduledTurnHostConfigRecoverySignalsAndSettlesOnce, TestScheduledTurnHostConfigRecoveryDeduplicatesPluginUncertainty, TestScheduledTurnHostConfigRejectsTerminalWithoutDurableOpenRun, TestScheduledTurnAckBeforeLiveTerminal, TestScheduledTurnAckBeforeRestartRebindingRecoversSnapshot, TestScheduledTurnAckOfUncertaintyBeforeTerminal, TestScheduledTurnFinishedReplayAfterAck, TestOperationStateSurvivesAcknowledgeAndReopen, TestOperationStateBoundsRolloverAndAbandonCleanup, and TestOpenCodeACPv2ScheduledBindingSerializesPromptsAndFencesSuccessors",
      "surfaces": []
    },
    {
      "id": "chat",
      "ac": [
        "AC-AGENTS-OPENCODE-PLUGIN-005.1",
        "AC-AGENTS-OPENCODE-PLUGIN-005.2",
        "AC-AGENTS-BACKGROUND-WORK-008.3"
      ],
      "owner": "02-scheduled-turns",
      "setup": "Open an idle session with a draft",
      "action": "Trigger a scheduled tool, queue input, finish or fail and reload",
      "expected": "One live turn and tool, one terminal outcome, preserved input and exactly one queued send when safe",
      "check": "Managed Playwright and UI review",
      "surfaces": [
        "desktop",
        "phone"
      ]
    }
  ]
}
```

## Verification

Run from the repository root. Match each scenario above to its named check and record independent readback. A skipped fixture cannot establish support.

```bash
(cd apps && pnpm install --frozen-lockfile && pnpm --filter @kandev/opencode-plugin typecheck && pnpm --filter @kandev/opencode-plugin test && pnpm --filter @kandev/opencode-plugin test:conformance && pnpm --filter @kandev/opencode-plugin check:artifact)
(cd apps/backend && KANDEV_OPENCODE_REAL_E2E=1 go test -trimpath -tags 'fts5 e2e' -count=1 ./internal/agentctl/server/adapter/e2e -run '^TestOpenCodePlugin(PackagedShellOutcome|ScheduledTurn)$')
(cd apps/backend && go test -trimpath -tags fts5 ./internal/agentctl/server/opencodeplugin ./internal/agentctl/server/process ./internal/agentctl/server/adapter/transport/acp)
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/task/opencode-scheduled-turn.spec.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --project mobile-chrome tests/task/opencode-scheduled-turn.spec.ts)
node scripts/validate-public-docs.mjs
```

## Files likely touched

- `apps/packages/opencode-plugin/src/behaviors/registry.ts`
- `apps/packages/opencode-plugin/src/behaviors/scheduled-turns.ts`
- `apps/packages/opencode-plugin/src/protocol.ts`
- `apps/packages/opencode-plugin/test/core.test.mjs`
- `apps/packages/opencode-plugin/test/registry.test.mjs`
- `apps/backend/internal/agentctl/server/opencodeplugin/host.go`
- `apps/backend/internal/agentctl/server/adapter/e2e/opencode_plugin_test.go`
- `apps/backend/internal/agentctl/server/process/opencode_scheduled.go`
- `apps/backend/internal/agentctl/server/process/opencode_scheduled_test.go`
- `apps/web/e2e/tests/task/opencode-scheduled-turn.spec.ts`
- `docs/public/agents-and-profiles.md`

## Dependencies

01-negotiate establishes the surviving process and lease.

## Risks

A server may route timers outside the subscribed instance. If the real fixture cannot prove coverage, record the missing event contract and keep the order pending. No guesses from timing or tool names.

## Parallelism

sequential

## Inputs

Use the linked design sections on scheduled observations and automatic foreground turns.

## Results

```json
[
  {
    "id": "native",
    "attempt": 1,
    "observed": "Plugin typecheck, 40 unit tests including the bounded multibyte terminal error/reason and recovered-binding uncertainty regressions, opt-in conformance against packaged OpenCode 2.2.0, and artifact verification passed. The embedded artifact SHA-256 is 99ca0a0587bfbe74c6c9b4ce75812c4c922c8ec972b05738b5b41e35875e8abc. Real OpenCode 2.2.0 and 2.4.2 packaged shell-outcome tests and the 2.5.1 attributed scheduled turn through v1 fallback passed.",
    "revision": "b7a5e61ec051b0b4b4bc2904c37664f34b70644b+uncommitted-working-tree",
    "digest": "d20874e5fd53d37ba5861e04a0a067148d09ddd10a9b10f88a76d3b44cdadec7",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/acp-negotiation-and-scheduled-turns/plugin-checks.log",
      "/root/.cache/kdev-control/runs/acp-negotiation-and-scheduled-turns/plugin-conformance.log",
      "/root/.cache/kdev-control/runs/acp-negotiation-and-scheduled-turns/npm-install-2.2.0.log",
      "/root/.cache/kdev-control/runs/acp-negotiation-and-scheduled-turns/real-opencode-e2e.log",
      "/root/.cache/kdev-control/runs/acp-negotiation-and-scheduled-turns/public-docs.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/acp-negotiation-and-scheduled-turns/plugin-checks.log": "b97a78cb43e5cf39919f539ba4648c0f2c8a4c6f00436d2acc864f888092fb66",
      "/root/.cache/kdev-control/runs/acp-negotiation-and-scheduled-turns/plugin-conformance.log": "c05375afc8fabe9f86d3367ba9837a388fe04843f33460e0ad7654459fdb393d",
      "/root/.cache/kdev-control/runs/acp-negotiation-and-scheduled-turns/npm-install-2.2.0.log": "d2d913138b8aa875d094017e95076e76b7658320913642e26023b422b2e2d8f9",
      "/root/.cache/kdev-control/runs/acp-negotiation-and-scheduled-turns/real-opencode-e2e.log": "ec74f0c4849f188cf5725b87e6873171897a12adceddd193e79283c34f83fa51",
      "/root/.cache/kdev-control/runs/acp-negotiation-and-scheduled-turns/public-docs.log": "b29b9d98325962b617361bf93c1c912077313e2652a35d52123712f9d8f80872"
    }
  },
  {
    "id": "ownership",
    "attempt": 1,
    "observed": "Correction tests passed through real lifecycle, adapter, host/config and journal paths: failure and interruption outcomes persist before queued dispatch with reasons; gap and proactive uncertainty are disclosed once and preserve queued input without draining, including with no terminal; foreground prompt admission serializes before RUNNING projection and retries after release; terminals fence successors; restart replay dedupes committed identities. Bounded durable journal operation state survives ACK pruning independently of retained events, compaction, reopen, live terminals, restart/rebinding without replay, uncertainty settlement, and finished replay after ACK; state is stream-scoped, moved on idle rollover, cleaned on abandoned streams, and foreign or unproven terminals remain rejected. Host binding recovery reconstructs durable open-run snapshots and deterministic uncertainty through actual host config and journal paths, plugin uncertainty identity deduplicates, scoped ACP v2 binding is wire-tested, and the peer review partial-restart, rebound-host, and ack-during-scheduled-turn reproductions pass. Go lint reported 0 issues.",
    "revision": "b7a5e61ec051b0b4b4bc2904c37664f34b70644b+uncommitted-working-tree",
    "digest": "d20874e5fd53d37ba5861e04a0a067148d09ddd10a9b10f88a76d3b44cdadec7",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/acp-negotiation-and-scheduled-turns/backend-corrections.log",
      "/root/.cache/kdev-control/runs/acp-negotiation-and-scheduled-turns/review-partial-restart.log",
      "/root/.cache/kdev-control/runs/acp-negotiation-and-scheduled-turns/review-rebound-host.log",
      "/root/.cache/kdev-control/runs/acp-negotiation-and-scheduled-turns/review-ack-during-scheduled-turn.log",
      "/root/.cache/kdev-control/runs/acp-negotiation-and-scheduled-turns/backend-verification.log",
      "/root/.cache/kdev-control/runs/acp-negotiation-and-scheduled-turns/plugin-checks.log",
      "/root/.cache/kdev-control/runs/acp-negotiation-and-scheduled-turns/lint-go.log",
      "/root/.cache/kdev-control/runs/acp-negotiation-and-scheduled-turns/spec-validation.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/acp-negotiation-and-scheduled-turns/backend-corrections.log": "29dd5b017a8de0f252167238172b8c71aeedf9b2c4d7a294ec8e0c61af239579",
      "/root/.cache/kdev-control/runs/acp-negotiation-and-scheduled-turns/review-partial-restart.log": "e2ee26500138ace7c61e37c3aeb5075b33a6faf9ee251847084a852e1890f3af",
      "/root/.cache/kdev-control/runs/acp-negotiation-and-scheduled-turns/review-rebound-host.log": "92f14628c64396b9b08095e444c2b2fceb5f76b533c27dc6bea8a8ed525d0eae",
      "/root/.cache/kdev-control/runs/acp-negotiation-and-scheduled-turns/review-ack-during-scheduled-turn.log": "0331686588d5a4394bee3032dc1478d61fc452d49580b44760af68eccb42d5f7",
      "/root/.cache/kdev-control/runs/acp-negotiation-and-scheduled-turns/backend-verification.log": "4b5c0b476d496188a568a1d1580c376535253b7424075bc8a34a2153a015f0a5",
      "/root/.cache/kdev-control/runs/acp-negotiation-and-scheduled-turns/plugin-checks.log": "b97a78cb43e5cf39919f539ba4648c0f2c8a4c6f00436d2acc864f888092fb66",
      "/root/.cache/kdev-control/runs/acp-negotiation-and-scheduled-turns/lint-go.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/acp-negotiation-and-scheduled-turns/spec-validation.log": "4513755ec784841b9c01f2aff3fb5b083b35f8f23c998f72402f270cb2d6ffd4"
    }
  },
  {
    "id": "chat",
    "attempt": 1,
    "observed": "Chromium and mobile-chrome Playwright tests passed with one live scheduled turn and tool, one terminal outcome, preserved draft, exactly one queued dispatch, retained history after reload, failure settlement and unchanged workflow placement. Desktop and phone captures reviewed: the active running state, tool, assistant output and queue chip are readable, completed output is retained and the composer restores without layout overlap. Simplicity and visual verdicts pass.",
    "revision": "b7a5e61ec051b0b4b4bc2904c37664f34b70644b+uncommitted-working-tree",
    "digest": "d20874e5fd53d37ba5861e04a0a067148d09ddd10a9b10f88a76d3b44cdadec7",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/acp-negotiation-and-scheduled-turns/desktop-e2e.log",
      "/root/.cache/kdev-control/runs/acp-negotiation-and-scheduled-turns/mobile-e2e.log",
      "/root/.cache/kdev-control/runs/acp-negotiation-and-scheduled-turns/desktop-scheduled-active.png",
      "/root/.cache/kdev-control/runs/acp-negotiation-and-scheduled-turns/desktop-scheduled-completed.png",
      "/root/.cache/kdev-control/runs/acp-negotiation-and-scheduled-turns/phone-scheduled-active.png",
      "/root/.cache/kdev-control/runs/acp-negotiation-and-scheduled-turns/phone-scheduled-completed.png",
      "/root/.cache/kdev-control/runs/acp-negotiation-and-scheduled-turns/public-docs.log"
    ],
    "review": {
      "desktop": {
        "capture": "/root/.cache/kdev-control/runs/acp-negotiation-and-scheduled-turns/desktop-scheduled-active.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Reuses the existing conversation transcript, composer draft, and single queue control without new panels or competing states.",
        "visual": "Desktop active and completed captures keep tool, assistant output, draft, and queue status visible and aligned without overlap."
      },
      "phone": {
        "capture": "/root/.cache/kdev-control/runs/acp-negotiation-and-scheduled-turns/phone-scheduled-active.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Keeps the same native chat interaction and single queue chip on the phone layout without extra controls.",
        "visual": "Phone active and completed captures show readable scheduled tool/output, preserved draft, and queue state with responsive spacing and no truncation of the primary content."
      }
    },
    "sha256": {
      "/root/.cache/kdev-control/runs/acp-negotiation-and-scheduled-turns/desktop-e2e.log": "c9827f93a11cc10cdbb9430c0c8c86beb0345ed5cc219a53cf23f430920e4fad",
      "/root/.cache/kdev-control/runs/acp-negotiation-and-scheduled-turns/mobile-e2e.log": "1a7a5924dd5c7b1c1210ee7b0342f7f921c3603719041048d827c5d6b361c931",
      "/root/.cache/kdev-control/runs/acp-negotiation-and-scheduled-turns/desktop-scheduled-active.png": "027c9cc1449657b1cce377d172c0f65276b8156ad0cf372fe2431997faf174f7",
      "/root/.cache/kdev-control/runs/acp-negotiation-and-scheduled-turns/desktop-scheduled-completed.png": "fdb5fc027a47291b29c21a34e3f8d15ced7d0ead92c951718dfe291e0ecbad39",
      "/root/.cache/kdev-control/runs/acp-negotiation-and-scheduled-turns/phone-scheduled-active.png": "b04595cbc8808870e13f54b7df8f9b6a7947758a56bc93cc8c8eba7906c31eff",
      "/root/.cache/kdev-control/runs/acp-negotiation-and-scheduled-turns/phone-scheduled-completed.png": "b3079d4104b00ba935eb5139d1fd9674f2e073759699c3281c989e6bf524190a",
      "/root/.cache/kdev-control/runs/acp-negotiation-and-scheduled-turns/public-docs.log": "b29b9d98325962b617361bf93c1c912077313e2652a35d52123712f9d8f80872"
    }
  }
]
```
