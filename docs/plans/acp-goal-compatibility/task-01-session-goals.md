---
id: "01-session-goals"
specification_version: 1
title: "Restore negotiated session goals"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-GOAL-VISIBILITY-001
  - REQ-AGENTS-NATIVE-SUGGEST-002
acceptance_criteria:
  - AC-AGENTS-GOAL-VISIBILITY-001.1
  - AC-AGENTS-GOAL-VISIBILITY-001.2
  - AC-AGENTS-GOAL-VISIBILITY-001.3
  - AC-AGENTS-GOAL-VISIBILITY-001.4
  - AC-AGENTS-GOAL-VISIBILITY-001.5
  - AC-AGENTS-GOAL-VISIBILITY-001.6
  - AC-AGENTS-GOAL-VISIBILITY-001.7
  - AC-AGENTS-GOAL-VISIBILITY-001.8
  - AC-AGENTS-NATIVE-SUGGEST-002.2
  - AC-AGENTS-NATIVE-SUGGEST-002.3
  - AC-AGENTS-NATIVE-SUGGEST-002.4
system_design:
  - ../../specs/agents/system-design/goal-visibility.md
  - ../../specs/agents/system-design/native-prompt-suggestion-capability.md
---

# Restore negotiated session goals

## Summary

Restore the existing chat disclosure for Codex and Claude ACP v1. The session
adapter currently omits the required namespace and passes a nested goal through
without projecting it to the retained flat key. Claude can omit ordering times.

## In scope

1. Start with `TestInitialize_GoalNegotiation` in the pipe harness. Expect the
   missing Air object on both agents before the fix. In `dialect_goal_test.go`
   feed a negotiated nested active update through the SDK. Preserve the initial
   missing flat projection failure and the passing legacy fixture.
2. Follow the [wire contract](../../specs/agents/system-design/goal-visibility.md#current-bridge-negotiation).
   Isolate the opt-in to the live v1 provider dialects. Keep real client identity,
   empty optional capability list, top-level response evidence and connection-local
   ordering. Clone the affected metadata branches. Never persist duplicate raw goals.
3. Guard Claude prediction defaults through the existing session options builder.
   Exercise suggestions on and off, denied support, permission choices, tool update
   merging, terminal output and subagent parent association with Air reporting.
4. Extend the mock goal scenarios with nested Codex and sparse Claude cases.
   Reuse the mock dialect for explicit test-only recognition. Keep flat controls.
   Exercise the actual normalizer through persisted session readback and the
   existing desktop and mobile journeys. Preserve the existing clear and complete
   assertions, and check cleared state again after reload.

## Out of scope

No new UI, provider controls, planning or scheduling behavior, native sessions,
v2 changes, transcript parsing, provider upgrades or new dependencies.

## Acceptance

- Both intended handshakes allow negotiated updates, with unrelated providers,
  permissions, suggestions, terminal output and subagents retaining their behavior.
- Valid nested and flat goals reach the same retained field. Unknown and malformed
  states fail closed, and stale snapshots cannot undo completion or clearing.
- Task chat and Quick Chat show the existing read-only disclosure for active goals
  and remove it on explicit inactive state, including after reload.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_helpers.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_session_notice.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_session.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_updates.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt_suggestion.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/dialect.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_codex.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_claude.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_mock.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_goal.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_client_capabilities_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/conversion_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_goal_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/prompt_suggestion_session_test.go",
    "apps/backend/internal/orchestrator/event_handlers_goal.go",
    "apps/backend/internal/orchestrator/event_handlers_goal_test.go",
    "apps/backend/internal/orchestrator/event_handlers_streaming.go",
    "apps/backend/cmd/mock-agent/goal.go",
    "apps/backend/cmd/mock-agent/goal_test.go",
    "apps/backend/cmd/mock-agent/scenarios.go",
    "apps/backend/cmd/mock-agent/main.go",
    "apps/web/lib/agent-goal.ts",
    "apps/web/lib/agent-goal.test.ts",
    "apps/web/lib/ws/handlers/session-info.ts",
    "apps/web/lib/ws/handlers/session-info.test.ts",
    "apps/web/lib/state/slices/session/session-merge.ts",
    "apps/web/lib/state/slices/session/session-merge-goal.test.ts",
    "apps/web/components/task/chat/agent-goal-chip.tsx",
    "apps/web/components/task/chat/agent-goal-chip.test.tsx",
    "apps/web/components/task/chat/agent-goal-chip.responsive.test.tsx",
    "apps/web/components/task/chat/chat-status-bar.tsx",
    "apps/web/components/task/chat/chat-status-bar.test.tsx",
    "apps/web/e2e/tests/chat/agent-goal.spec.ts",
    "apps/web/e2e/tests/chat/mobile-agent-goal.spec.ts",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/codex_v2_subagent_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_claude_test.go",
    "docs/specs/agents/system-design/claude-background-shell-output.md"
  ],
  "scenarios": [
    {
      "id": "handshake",
      "ac": [
        "AC-AGENTS-GOAL-VISIBILITY-001.1",
        "AC-AGENTS-GOAL-VISIBILITY-001.7",
        "AC-AGENTS-NATIVE-SUGGEST-002.2",
        "AC-AGENTS-NATIVE-SUGGEST-002.3",
        "AC-AGENTS-NATIVE-SUGGEST-002.4"
      ],
      "owner": "01-session-goals",
      "setup": "Use ACP v1 pipes with the two official bridge identities plus unsupported and malformed peers.",
      "action": "Initialize, new, load and resume with suggestion support and preference varied. Compare Air and standard tool fixtures.",
      "expected": "Only the intended sessions negotiate goals. Preserve suggestions policy, terminal output, tool nesting, permissions and existing agent capabilities. No asyncTasks.",
      "check": "Run the ACP Go suite. Inspect the sent initialize and session options and normalized tool and permission events.",
      "surfaces": []
    },
    {
      "id": "snapshots",
      "ac": [
        "AC-AGENTS-GOAL-VISIBILITY-001.1",
        "AC-AGENTS-GOAL-VISIBILITY-001.2",
        "AC-AGENTS-GOAL-VISIBILITY-001.5",
        "AC-AGENTS-GOAL-VISIBILITY-001.6",
        "AC-AGENTS-GOAL-VISIBILITY-001.7",
        "AC-AGENTS-GOAL-VISIBILITY-001.8"
      ],
      "owner": "01-session-goals",
      "setup": "Feed captured-shape session updates for flat and nested Codex, negotiated Claude and an unrelated dialect.",
      "action": "Send active, sparse idle, enrichment, mixed provider and observation timestamps, replacement, rollback, clear, same-millisecond reactivation, inactive and malformed states. Replay late data and change attachments.",
      "expected": "Only explicit accepted active goals appear. Check stored metadata and published session info, then delayed hydration. Unrelated or stale data cannot erase or revive the goal. No control request.",
      "check": "Run the ACP, orchestrator, mock and Vitest checks. Compare decoded updates, persisted metadata, WebSocket projection and client state.",
      "surfaces": []
    },
    {
      "id": "task-chat",
      "ac": [
        "AC-AGENTS-GOAL-VISIBILITY-001.1",
        "AC-AGENTS-GOAL-VISIBILITY-001.2",
        "AC-AGENTS-GOAL-VISIBILITY-001.3",
        "AC-AGENTS-GOAL-VISIBILITY-001.5",
        "AC-AGENTS-GOAL-VISIBILITY-001.6",
        "AC-AGENTS-GOAL-VISIBILITY-001.7",
        "AC-AGENTS-GOAL-VISIBILITY-001.8"
      ],
      "owner": "01-session-goals",
      "setup": "Start a task with the nested Codex fixture and load Quick Chat separately.",
      "action": "Wait for idle, inspect the chip, open details, dismiss, reload, reconnect, complete and clear. Check Quick Chat in a second session.",
      "expected": "The selected active objective survives idle and reload. The popover exposes the correct objective. Completion and clear hide it after reload. No cross-session leak or extra turn.",
      "check": "Run the chromium command and inspect active, expanded and cleared states with the UI review guide. Check keyboard behavior and read-only interactions in Vitest.",
      "surfaces": [
        "desktop/active",
        "desktop/popover",
        "desktop/cleared"
      ]
    },
    {
      "id": "quick-chat",
      "ac": [
        "AC-AGENTS-GOAL-VISIBILITY-001.1",
        "AC-AGENTS-GOAL-VISIBILITY-001.2",
        "AC-AGENTS-GOAL-VISIBILITY-001.4",
        "AC-AGENTS-GOAL-VISIBILITY-001.5",
        "AC-AGENTS-GOAL-VISIBILITY-001.7",
        "AC-AGENTS-GOAL-VISIBILITY-001.8"
      ],
      "owner": "01-session-goals",
      "setup": "Open Quick Chat on a phone using the sparse Claude fixture.",
      "action": "Wait for the reply, tap the chip, read and dismiss the drawer, then clear the goal.",
      "expected": "The objective appears in a contained touch drawer. Dismissal leaves the goal intact until clear. No extra prompt, clipping or overflow.",
      "check": "Run the mobile-chrome command and inspect active, open and cleared states with the UI review guide. Verify long content and focus in component tests.",
      "surfaces": [
        "phone/active",
        "phone/drawer",
        "phone/cleared"
      ]
    }
  ]
}
```

## Verification

Run the following from the repository root. Start the ACP regression with
`-run 'TestInitialize_GoalNegotiation|Test.*Goal'` before production changes.
Keep the first failure and rerun the full affected suites after correction.

```bash
set -e
(cd apps/backend && go test -trimpath -tags fts5 -race ./internal/agentctl/server/adapter/transport/acp -count=1)
(cd apps/backend && go test -trimpath -tags fts5 -race ./internal/orchestrator -run 'TestHandleSessionInfoEvent|Test.*Goal' -count=1)
(cd apps/backend && go test -trimpath -tags fts5 ./cmd/mock-agent -count=1)
make -C apps/backend build
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run lib/agent-goal.test.ts lib/ws/handlers/session-info.test.ts lib/state/slices/session/session-merge-goal.test.ts components/task/chat/agent-goal-chip.test.tsx components/task/chat/agent-goal-chip.responsive.test.tsx components/task/chat/chat-status-bar.test.tsx)
(cd apps/web && pnpm e2e:run --project chromium tests/chat/agent-goal.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome tests/chat/mobile-agent-goal.spec.ts)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

Highest risk is a stale active chip after an explicit clear. Hold an older
hydration response, deliver clear, release the older response and reopen.
Read the saved session and confirm absence in the composer. Reissue a real
new active fixture to exclude a permanently suppressed chip. Save sanitized
test reports and captures for each listed state in a private run directory.
Record simplicity and visual quality separately using the
[UI review guide](../../../.agents/skills/qa/references/ui-review.md).
The expected layout and controls are unchanged.

## Files likely touched

- Under `apps/backend/internal/agentctl/server/adapter/transport/acp/` use
  `adapter.go`, `adapter_helpers.go`, `adapter_updates.go`,
  `adapter_prompt_suggestion.go`, `dialect.go`, `dialect_codex.go`,
  `dialect_claude.go`, `dialect_mock.go` and new `dialect_goal.go`.
  Extend `adapter_client_capabilities_test.go`, `prompt_suggestion_session_test.go`
  and add `dialect_goal_test.go`. Use the legacy case in `conversion_test.go`.
- Extend `apps/backend/internal/orchestrator/event_handlers_goal_test.go`
  and `apps/backend/cmd/mock-agent/{goal.go,goal_test.go,scenarios.go}`.
- Extend `apps/web/e2e/tests/chat/{agent-goal,mobile-agent-goal}.spec.ts`
  to select the negotiated scenarios. Reuse existing components and store tests.

## Dependencies

None.

## Risks

Air is experimental. Preserve full provider clocks when supplied and never
substitute a local time for a malformed field. Keep the optional capability
list empty. If a changed tool shape breaks a control, correct its dialect
translation before enabling delivery.

## Parallelism

Sequential.

## Inputs

Use the [plan and probe evidence](plan.md), linked designs,
[ADR 0044](../../decisions/0044-acp-agent-compatibility-dialects.md),
`handshakeMeta`, `TestConvertNotification_SessionInfoUpdateGoalFixture`,
`TestPromptSuggestionSessionConfiguration` and
`TestGoalScenariosEmitGoalLifecycleFrames`.

## Results

```json
[
  {
    "id": "handshake",
    "attempt": 1,
    "revision": "7e9761fced + working tree",
    "digest": "78577c43ffe9ae09cce89fb70ca5c596f9ce19505bf76ccf942f01ad357ae946",
    "observed": "The initial pipe checks found missing Air metadata and an absent Claude disable instruction. The ACP race suite now passes the two handshakes, negative peers, prediction policy, shell updates, nested spawns and permission identity checks.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/acp-goal-tru345c6/red.txt",
      "~/.cache/kdev-control/runs/acp-goal-tru345c6/acp.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/acp-goal-tru345c6/red.txt": "e28a4100bf18b707211b88ca718c053805c82b043f771e46535e35a67689a101",
      "~/.cache/kdev-control/runs/acp-goal-tru345c6/acp.txt": "78148a57138003591f497dae7a3a1f5105debcfc7d743fd5f6e4225a84fb9572"
    }
  },
  {
    "id": "snapshots",
    "attempt": 1,
    "revision": "7e9761fced + working tree",
    "digest": "78577c43ffe9ae09cce89fb70ca5c596f9ce19505bf76ccf942f01ad357ae946",
    "observed": "The initial adapter omitted the flat key. The server accepted a replay with equal timestamps after clear. The corrected conversion, persisted session and publication tests, mock scenarios and delayed frontend hydration tests passed.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/acp-goal-tru345c6/red.txt",
      "~/.cache/kdev-control/runs/acp-goal-tru345c6/replay-red.txt",
      "~/.cache/kdev-control/runs/acp-goal-tru345c6/mock-red.txt",
      "~/.cache/kdev-control/runs/acp-goal-tru345c6/acp.txt",
      "~/.cache/kdev-control/runs/acp-goal-tru345c6/orchestrator.txt",
      "~/.cache/kdev-control/runs/acp-goal-tru345c6/mock.txt",
      "~/.cache/kdev-control/runs/acp-goal-tru345c6/web.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/acp-goal-tru345c6/red.txt": "e28a4100bf18b707211b88ca718c053805c82b043f771e46535e35a67689a101",
      "~/.cache/kdev-control/runs/acp-goal-tru345c6/replay-red.txt": "c1f30e5a01a9d25fd06c53d65f6e9be8f62a183e400b058b48c24ba1c84a5190",
      "~/.cache/kdev-control/runs/acp-goal-tru345c6/mock-red.txt": "27411697461321344b6232a786d923dfd284a241d42558318f3f33bf56a8d50c",
      "~/.cache/kdev-control/runs/acp-goal-tru345c6/acp.txt": "78148a57138003591f497dae7a3a1f5105debcfc7d743fd5f6e4225a84fb9572",
      "~/.cache/kdev-control/runs/acp-goal-tru345c6/orchestrator.txt": "572415655912a797f1dee6cd15e00be868e60af61c017f538f58ae44fd9a7206",
      "~/.cache/kdev-control/runs/acp-goal-tru345c6/mock.txt": "720050672a08b0227060b960b5007d1e06072b11f0fcffc4a7aa4ab4d8feac7f",
      "~/.cache/kdev-control/runs/acp-goal-tru345c6/web.txt": "b9aad5f4df0ee6f2678c551ffed89943b73ed7acfdfe84dcbe74463cd29226b3"
    }
  },
  {
    "id": "task-chat",
    "attempt": 1,
    "revision": "7e9761fced + working tree",
    "digest": "78577c43ffe9ae09cce89fb70ca5c596f9ce19505bf76ccf942f01ad357ae946",
    "observed": "Chromium task chat preserved the objective across idle and reload, exposed hover and focus details, then stayed cleared after reload. Long text and Quick Chat passed too.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/acp-goal-tru345c6/desktop.txt"
    ],
    "review": {
      "desktop/active": {
        "capture": "~/.cache/kdev-control/runs/acp-goal-tru345c6/agent-goal--desktop-goal-active.png",
        "simplicity_verdict": "pass",
        "simplicity": "The objective is reachable from the composer in one step.",
        "visual_verdict": "pass",
        "visual": "The compact chip aligns with the controls above the input, clear of the update notice."
      },
      "desktop/popover": {
        "capture": "~/.cache/kdev-control/runs/acp-goal-tru345c6/agent-goal--desktop-goal-popover.png",
        "simplicity_verdict": "pass",
        "simplicity": "The objective and automatic continuation explanation are together.",
        "visual_verdict": "pass",
        "visual": "The popover fits above the input and the objective wraps inside the panel."
      },
      "desktop/cleared": {
        "capture": "~/.cache/kdev-control/runs/acp-goal-tru345c6/agent-goal--desktop-goal-cleared.png",
        "simplicity_verdict": "pass",
        "simplicity": "The clear confirmation stays in chat and the chip disappears.",
        "visual_verdict": "pass",
        "visual": "The status row stays aligned with no empty badge or overlay after reload."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/acp-goal-tru345c6/desktop.txt": "efec6aa776dda88856f6016d2a9b927ca620cee58d45d8bc7706743f7c43aa71",
      "~/.cache/kdev-control/runs/acp-goal-tru345c6/agent-goal--desktop-goal-active.png": "0c57c685f7e54a98a97ac6258078bc1d32a32249808820016161cd1afd614475",
      "~/.cache/kdev-control/runs/acp-goal-tru345c6/agent-goal--desktop-goal-popover.png": "7458635a0c76404fe5535c2f6c47d773094f254e7b77b402d488f3eaefad3ddd",
      "~/.cache/kdev-control/runs/acp-goal-tru345c6/agent-goal--desktop-goal-cleared.png": "99447ae521b8442f437c3f39165a37ab5380758a3296468ef9a6c92202bcea2e"
    }
  },
  {
    "id": "quick-chat",
    "attempt": 1,
    "revision": "7e9761fced + working tree",
    "digest": "78577c43ffe9ae09cce89fb70ca5c596f9ce19505bf76ccf942f01ad357ae946",
    "observed": "Mobile Chrome displayed the sparse Claude objective, opened details on tap and removed the chip on completion and clear. The delayed acknowledgement case passed.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/acp-goal-tru345c6/phone.txt"
    ],
    "review": {
      "phone/active": {
        "capture": "~/.cache/kdev-control/runs/acp-goal-tru345c6/mobile-agent-goal--phone-goal-active.png",
        "simplicity_verdict": "pass",
        "simplicity": "The chip provides one tap access above the input.",
        "visual_verdict": "pass",
        "visual": "The status is legible alongside the toolbar with the composer still visible."
      },
      "phone/drawer": {
        "capture": "~/.cache/kdev-control/runs/acp-goal-tru345c6/mobile-agent-goal--phone-agent-goal.png",
        "simplicity_verdict": "pass",
        "simplicity": "The drawer puts the objective and explanation together.",
        "visual_verdict": "pass",
        "visual": "The long objective wraps inside the panel and the close button remains accessible."
      },
      "phone/cleared": {
        "capture": "~/.cache/kdev-control/runs/acp-goal-tru345c6/mobile-agent-goal--phone-goal-cleared.png",
        "simplicity_verdict": "pass",
        "simplicity": "The confirmation stays in chat with no remaining chip.",
        "visual_verdict": "pass",
        "visual": "The composer and action icons are unobstructed after clear."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/acp-goal-tru345c6/phone.txt": "93302bc90a624d1c4508fbb25ea1931303dded28ed2bac36705617098d4615b4",
      "~/.cache/kdev-control/runs/acp-goal-tru345c6/mobile-agent-goal--phone-goal-active.png": "f690131616be338ad3e0142029d3e5f13cdd196eb7ad3214d685312cf476f06a",
      "~/.cache/kdev-control/runs/acp-goal-tru345c6/mobile-agent-goal--phone-agent-goal.png": "f5f4455830a5d42f7a8cd65b76b901cbe4439de1927d509b872ce59a819c3f40",
      "~/.cache/kdev-control/runs/acp-goal-tru345c6/mobile-agent-goal--phone-goal-cleared.png": "004d3daa9cd742e141842c79eac4372d7219db18e5a9f792cbcfd188fdad65ad"
    }
  },
  {
    "id": "handshake",
    "attempt": 2,
    "resolution": "Repeated after separating provider timestamps from the ordering of mixed Claude snapshots.",
    "revision": "fe7eb7574c + working tree",
    "digest": "ee22c820a964322d234eebce6e5a2e1657f04c98708b02e87eeade66b1c2b798",
    "observed": "The initial pipe checks found missing Air metadata and an absent Claude disable instruction. The ACP race suite now passes the two handshakes, negative peers, prediction policy, shell updates, nested spawns and permission identity checks.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/acp-goal-tru345c6/round2/red.txt",
      "~/.cache/kdev-control/runs/acp-goal-tru345c6/round2/acp.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/acp-goal-tru345c6/round2/red.txt": "e28a4100bf18b707211b88ca718c053805c82b043f771e46535e35a67689a101",
      "~/.cache/kdev-control/runs/acp-goal-tru345c6/round2/acp.txt": "1c637569bc22c5e0c51e29cba882aa56c7936a1b402336009d56f99093086891"
    }
  },
  {
    "id": "snapshots",
    "attempt": 2,
    "resolution": "Repeated after separating provider timestamps from the ordering of mixed Claude snapshots.",
    "revision": "fe7eb7574c + working tree",
    "digest": "ee22c820a964322d234eebce6e5a2e1657f04c98708b02e87eeade66b1c2b798",
    "observed": "The initial adapter omitted the flat key. The server accepted a replay with equal timestamps after clear. The mixed timestamp regression also failed before the correction. The corrected conversion, persisted session and publication tests, mock scenarios and delayed frontend hydration tests passed.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/acp-goal-tru345c6/round2/red.txt",
      "~/.cache/kdev-control/runs/acp-goal-tru345c6/round2/replay-red.txt",
      "~/.cache/kdev-control/runs/acp-goal-tru345c6/round2/mock-red.txt",
      "~/.cache/kdev-control/runs/acp-goal-tru345c6/round2/mixed-red.txt",
      "~/.cache/kdev-control/runs/acp-goal-tru345c6/round2/acp.txt",
      "~/.cache/kdev-control/runs/acp-goal-tru345c6/round2/orchestrator.txt",
      "~/.cache/kdev-control/runs/acp-goal-tru345c6/round2/mock.txt",
      "~/.cache/kdev-control/runs/acp-goal-tru345c6/round2/web.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/acp-goal-tru345c6/round2/red.txt": "e28a4100bf18b707211b88ca718c053805c82b043f771e46535e35a67689a101",
      "~/.cache/kdev-control/runs/acp-goal-tru345c6/round2/replay-red.txt": "c1f30e5a01a9d25fd06c53d65f6e9be8f62a183e400b058b48c24ba1c84a5190",
      "~/.cache/kdev-control/runs/acp-goal-tru345c6/round2/mock-red.txt": "27411697461321344b6232a786d923dfd284a241d42558318f3f33bf56a8d50c",
      "~/.cache/kdev-control/runs/acp-goal-tru345c6/round2/mixed-red.txt": "2598686c1f3c82b9356a51c0fcb99ff3624019ea04fda6e400de448e3494a2fb",
      "~/.cache/kdev-control/runs/acp-goal-tru345c6/round2/acp.txt": "1c637569bc22c5e0c51e29cba882aa56c7936a1b402336009d56f99093086891",
      "~/.cache/kdev-control/runs/acp-goal-tru345c6/round2/orchestrator.txt": "2ad50b7fadf005160a4c3b1f0565ab2c2ccd34e297f4894fe902e969b239939e",
      "~/.cache/kdev-control/runs/acp-goal-tru345c6/round2/mock.txt": "abb62db53801c97428d810ff70070fef7b1f9c1508f41dc7bcec6982dc7afe9c",
      "~/.cache/kdev-control/runs/acp-goal-tru345c6/round2/web.txt": "b780dff029ccdd4e93afa260e2844aa9ac7ddad3bbf49e194d4ba2a456cbf6b0"
    }
  },
  {
    "id": "task-chat",
    "attempt": 2,
    "resolution": "Repeated after separating provider timestamps from the ordering of mixed Claude snapshots.",
    "revision": "fe7eb7574c + working tree",
    "digest": "ee22c820a964322d234eebce6e5a2e1657f04c98708b02e87eeade66b1c2b798",
    "observed": "Chromium task chat preserved the objective across idle and reload, exposed hover and focus details, then stayed cleared after reload. Long text and Quick Chat passed too.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/acp-goal-tru345c6/round2/desktop.txt"
    ],
    "review": {
      "desktop/active": {
        "capture": "~/.cache/kdev-control/runs/acp-goal-tru345c6/round2/agent-goal--desktop-goal-active.png",
        "simplicity_verdict": "pass",
        "simplicity": "The objective is reachable from the composer in one step.",
        "visual_verdict": "pass",
        "visual": "The compact chip aligns with the controls above the input, clear of the update notice."
      },
      "desktop/popover": {
        "capture": "~/.cache/kdev-control/runs/acp-goal-tru345c6/round2/agent-goal--desktop-goal-popover.png",
        "simplicity_verdict": "pass",
        "simplicity": "The objective and automatic continuation explanation are together.",
        "visual_verdict": "pass",
        "visual": "The popover fits above the input and the objective wraps inside the panel."
      },
      "desktop/cleared": {
        "capture": "~/.cache/kdev-control/runs/acp-goal-tru345c6/round2/agent-goal--desktop-goal-cleared.png",
        "simplicity_verdict": "pass",
        "simplicity": "The clear confirmation stays in chat and the chip disappears.",
        "visual_verdict": "pass",
        "visual": "The status row stays aligned with no empty badge or overlay after reload."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/acp-goal-tru345c6/round2/desktop.txt": "e61364a5432b418b989e543f454f3de1f3db87596551b362244d580481760252",
      "~/.cache/kdev-control/runs/acp-goal-tru345c6/round2/agent-goal--desktop-goal-active.png": "39500fc5e52cd22e4547eb4c78389f309ae87c36e59c9dc40e31b3c81bc63f22",
      "~/.cache/kdev-control/runs/acp-goal-tru345c6/round2/agent-goal--desktop-goal-popover.png": "2b5e3bbb662fb2059df6947211f3327c029fc278faed34870b9243190cbac84e",
      "~/.cache/kdev-control/runs/acp-goal-tru345c6/round2/agent-goal--desktop-goal-cleared.png": "57d2d7cfd39ae20d442f35096c727652383b61d182bb06fa31ecfff79f77016a"
    }
  },
  {
    "id": "quick-chat",
    "attempt": 2,
    "resolution": "Repeated after separating provider timestamps from the ordering of mixed Claude snapshots.",
    "revision": "fe7eb7574c + working tree",
    "digest": "ee22c820a964322d234eebce6e5a2e1657f04c98708b02e87eeade66b1c2b798",
    "observed": "Mobile Chrome displayed the sparse Claude objective, opened details on tap and removed the chip on completion and clear. The delayed acknowledgement case passed.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/acp-goal-tru345c6/round2/phone.txt"
    ],
    "review": {
      "phone/active": {
        "capture": "~/.cache/kdev-control/runs/acp-goal-tru345c6/round2/mobile-agent-goal--phone-goal-active.png",
        "simplicity_verdict": "pass",
        "simplicity": "The chip provides one tap access above the input.",
        "visual_verdict": "pass",
        "visual": "The status is legible alongside the toolbar with the composer still visible."
      },
      "phone/drawer": {
        "capture": "~/.cache/kdev-control/runs/acp-goal-tru345c6/round2/mobile-agent-goal--phone-agent-goal.png",
        "simplicity_verdict": "pass",
        "simplicity": "The drawer puts the objective and explanation together.",
        "visual_verdict": "pass",
        "visual": "The long objective wraps inside the panel and the close button remains accessible."
      },
      "phone/cleared": {
        "capture": "~/.cache/kdev-control/runs/acp-goal-tru345c6/round2/mobile-agent-goal--phone-goal-cleared.png",
        "simplicity_verdict": "pass",
        "simplicity": "The confirmation stays in chat with no remaining chip.",
        "visual_verdict": "pass",
        "visual": "The composer and action icons are unobstructed after clear."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/acp-goal-tru345c6/round2/phone.txt": "8b8109195cf6744b40323b2df0552dcfc08c604eea3a42d3dacaecfbcf426e47",
      "~/.cache/kdev-control/runs/acp-goal-tru345c6/round2/mobile-agent-goal--phone-goal-active.png": "91170ec6e728cdb129b9aac94486af41f2b94eeab983854a1305c721bc1651f6",
      "~/.cache/kdev-control/runs/acp-goal-tru345c6/round2/mobile-agent-goal--phone-agent-goal.png": "1a202344e21de2599e513ae3cbd19175f8e3ba03e0dfd401625ddec07a90584e",
      "~/.cache/kdev-control/runs/acp-goal-tru345c6/round2/mobile-agent-goal--phone-goal-cleared.png": "4eaa538b006d55507919db7b944efdeb256410d19e1e1fe83917e0c4ca152ec8"
    }
  }
]
```
