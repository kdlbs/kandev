---
id: "03-publication"
specification_version: 1
title: "Publish one durable presentation per invocation"
status: done
wave: 1
depends_on: []
finishes_after: ["02-transport"]
plan: plan.md
requirements:
  - REQ-AGENTS-RICH-OUTPUT-PUBLICATION-001
acceptance_criteria:
  - AC-AGENTS-RICH-OUTPUT-PUBLICATION-001.1
  - AC-AGENTS-RICH-OUTPUT-PUBLICATION-001.2
  - AC-AGENTS-RICH-OUTPUT-PUBLICATION-001.3
  - AC-AGENTS-RICH-OUTPUT-PUBLICATION-001.4
  - AC-AGENTS-RICH-OUTPUT-PUBLICATION-001.5
  - AC-AGENTS-RICH-OUTPUT-PUBLICATION-001.6
system_design:
  - ../../specs/agents/system-design/rich-output-publication.md
---

# Task 03: Publish one durable presentation per invocation

## Summary

Connect the built-in server to authenticated message admission and the existing
chat renderer. Switch echo ownership with publication for new bindings. Verify
Task MCP in Chromium, Office handler and seeded transcript coverage, legacy fallback and durable replay.

## In scope

Follow the linked design for the cases below. Start by reproducing the first
failure with a focused regression. Extend existing fixtures where possible.

Before 02, run commit, reject, rollout and ordering with echo suppressed.
After 02, run replay with real provider fixtures and repeat any invalidated
checks. Ordering uses the actual built-in publisher and no adapter echo.
Negotiate ordered publication only for fresh compatible executions. Record
mode in instance configuration and on journaled publications and echoes. Use a receipt action to confirm
projection. Probe backend receipt support before journal admission and reject
unsupported readers without publishing a card. Update discovery hints and
retain legacy echo rendering.

Current backend clients send the projection protocol marker on the WebSocket
and durable HTTP delivery paths. A publication-enabled agentctl rejects an
older backend before it can read or acknowledge publication entries; pending
entries stay journaled for replay after a compatible backend reconnects.

## Out of scope

No screenshot archive, historical repair, new provider or general message queue.

## Acceptance

- One ordered stored item per invocation, stable receipt and original values survive restart and lost replies.
- No false success or partial write. Existing committed content and other sessions remain untouched.
- One live and replayed composition per accepted call, usable adjacent cards, stable CSV, local file recovery, accessible error and intact legacy history.

## ASCII UI preview

[Combined preview](plan.md#ascii-ui-preview)

### UI-02 Task and Office chat, accepted screenshot

```text
Before    [Terminal >]
Desktop   Sign-in changes
          [Desktop screenshot]
          [Phone screenshot]
Phone     Sign-in changes
          [Desktop screenshot]
          [Phone screenshot]
Recovery  [Preview unavailable] [Open]
          [Next working preview]
```

For .1 to .3 and .5, preserve a standalone composition in transcript order and the
existing viewer, disclosure preference and keyboard access. The transcript
scrolls. A vertical Stack stays vertical on both devices. Pending activity stays compact and
failed calls retain the existing error trigger for .4.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "docs/decisions/2026-12-27-rich-output-publication.md",
    "docs/specs/agents/system-design/agent-rich-output.md",
    "apps/backend/internal/mcp/server/rich_output.go",
    "apps/backend/internal/mcp/server/handlers.go",
    "apps/backend/internal/mcp/server/rich_output_test.go",
    "apps/backend/internal/mcp/handlers/rich_output.go",
    "apps/backend/internal/mcp/handlers/rich_output_test.go",
    "apps/backend/internal/task/service/service_messages.go",
    "apps/backend/internal/task/repository/sqlite/message_rich_output_test.go",
    "apps/backend/cmd/mock-agent/scenarios_codex_rich_output.go",
    "apps/web/components/task/chat/types.ts",
    "apps/web/components/task/chat/messages/assistant-sandbox-publication.ts",
    "apps/web/components/task/chat/messages/kandev-tool-message-rich-output.test.tsx",
    "apps/web/e2e/tests/chat/codex-rich-output-helpers.ts",
    "apps/web/e2e/tests/chat/codex-rich-output.spec.ts",
    "apps/web/e2e/tests/chat/mobile-codex-rich-output.spec.ts",
    "apps/backend/pkg/websocket/actions.go",
    "apps/backend/cmd/agentctl/main.go",
    "apps/backend/internal/mcp/handlers/handlers.go",
    "apps/backend/internal/mcp/server/builtin_generation.go",
    "apps/backend/internal/agentctl/server/api/builtin_mcp.go",
    "apps/backend/internal/agentctl/server/process/manager.go",
    "apps/backend/internal/agentctl/server/process/posted_message.go",
    "apps/backend/internal/agentctl/server/process/rich_output.go",
    "apps/backend/internal/agentctl/server/process/rich_output_test.go",
    "apps/backend/internal/agentctl/types/streams/builtin_mcp.go",
    "apps/backend/internal/agent/runtime/lifecycle/builtin_mcp_dispatch.go",
    "apps/backend/internal/agent/runtime/lifecycle/execution_create_workspace.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_streaming.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_events.go",
    "apps/backend/internal/orchestrator/event_handlers_streaming.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_projection.go",
    "apps/backend/internal/task/repository/sqlite/session.go",
    "apps/backend/internal/agent/runtime/agentctl/rich_output_test.go",
    "apps/backend/internal/agentctl/types/streams/rich_output.go",
    "apps/backend/internal/mcp/server/rich_output_publication_test.go",
    "apps/backend/cmd/mock-agent/scenarios.go",
    "apps/backend/internal/agent/runtime/agentctl/builtin_mcp.go",
    "apps/backend/internal/agent/runtime/agentctl/control.go",
    "apps/backend/internal/agent/runtime/lifecycle/builtin_mcp_remote.go",
    "apps/backend/internal/agent/runtime/lifecycle/durable_delivery_stream.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_backend.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_operations.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_ssh_operations.go",
    "apps/backend/internal/agentctl/server/api/identity.go",
    "apps/backend/internal/agentctl/server/config/config.go",
    "apps/backend/internal/agentctl/server/instance/instance.go",
    "apps/backend/internal/agentctl/server/instance/manager.go",
    "apps/backend/internal/agentctl/server/process/posted_message_test.go",
    "apps/backend/internal/agentctl/types/streams/agent.go",
    "apps/backend/internal/agentctl/types/streams/tool_payload.go",
    "apps/backend/internal/mcp/profile/builtin_binding.go",
    "apps/backend/internal/mcp/profile/builtin_descriptors.go",
    "apps/web/e2e/tests/chat/mobile-office-publication.spec.ts",
    "apps/web/e2e/tests/chat/office-publication-helpers.ts",
    "apps/web/e2e/tests/chat/office-publication.spec.ts",
    "apps/web/components/task/simple/OfficeSimplePane.tsx",
    "apps/backend/internal/agentctl/server/process/delivery_failure.go",
    "apps/backend/internal/agent/runtime/lifecycle/rich_output_test.go",
    "apps/backend/internal/agentctl/server/api/agent.go",
    "apps/backend/internal/agentctl/server/api/durable_delivery_stream_test.go",
    "apps/backend/internal/agentctl/server/api/delivery_protocol.go",
    "apps/backend/internal/agentctl/server/api/incremental_shell_protocol_test.go",
    "apps/backend/internal/agent/runtime/agentctl/client.go",
    "apps/backend/internal/agent/runtime/agentctl/client_core_test.go",
    "apps/backend/internal/agent/runtime/agentctl/client_delivery.go",
    "apps/backend/internal/agent/runtime/agentctl/client_delivery_test.go",
    "apps/backend/internal/agentctl/journal/delivery_protocol.go"
  ],
  "scenarios": [
    {
      "id": "commit",
      "ac": [
        "AC-AGENTS-RICH-OUTPUT-PUBLICATION-001.1",
        "AC-AGENTS-RICH-OUTPUT-PUBLICATION-001.2"
      ],
      "owner": "03-publication",
      "setup": "Bound Task and Office sessions, simultaneous calls and a CSV",
      "action": "Submit separate simultaneous cards, resolve an Office CSV, and replay a received but unprojected batch twice on SQLite and PostgreSQL.",
      "expected": "Each verified invocation keeps its original snapshot and one ordered transcript row through repeated projection. CSV values and continuation-turn scope remain intact.",
      "check": "TestRichOutputBackgroundPublication, TestRichOutputPublicationCSV, TestRichOutputContinuationReceipt and TestRichOutputPublication check concurrent calls, CSV data, turn scope and idempotent projection on both databases.",
      "surfaces": []
    },
    {
      "id": "reject",
      "ac": [
        "AC-AGENTS-RICH-OUTPUT-PUBLICATION-001.2",
        "AC-AGENTS-RICH-OUTPUT-PUBLICATION-001.4"
      ],
      "owner": "03-publication",
      "setup": "Invalid arguments, stale bindings, conflicting request, cancelled write and storage fault",
      "action": "Test invalid and cross-session calls, cancel before journal admission, simulate projection outage after durable append and resume projection",
      "expected": "Nothing admitted on precommit rejection. Post-admission uncertainty returns no success until projection. Recovery projects once without changing other sessions.",
      "check": "TestRichOutputBackgroundPublication, TestRichOutputPublicationReceiptScope, TestRichOutputPublicationReceipt, TestRichOutputPublicationRejectsUnsupportedBackend, TestRichOutputPublicationReceiptIsBounded, TestRichOutputFailureSettlesPendingPublication and TestDeliveryFailureDrainsActualTerminal cover cancellation, scope rejection, unsupported readers, bounded receipt, and recovery after delivery failure.",
      "surfaces": []
    },
    {
      "id": "replay",
      "ac": [
        "AC-AGENTS-RICH-OUTPUT-PUBLICATION-001.1",
        "AC-AGENTS-RICH-OUTPUT-PUBLICATION-001.3",
        "AC-AGENTS-RICH-OUTPUT-PUBLICATION-001.4"
      ],
      "owner": "03-publication",
      "setup": "Task browser MCP invocation with image previews, Office handler CSV invocation and seeded Office transcripts with legacy history",
      "action": "Reload Task history without an echo, open a working preview alongside an unavailable image, check a failed call and inspect seeded Office rows.",
      "expected": "One live and replayed composition per accepted call, usable adjacent cards, stable CSV, local file recovery, accessible error and intact legacy history.",
      "check": "Both codex-rich-output and Office publication browser pairs, TestRichOutputPublicationCSV and renderer tests.",
      "surfaces": [
        "desktop/task-live",
        "desktop/office-live",
        "desktop/replay",
        "desktop/missing-file",
        "desktop/reopened",
        "desktop/error",
        "desktop/legacy",
        "phone/task-live",
        "phone/office-live",
        "phone/replay",
        "phone/missing-file",
        "phone/reopened",
        "phone/error",
        "phone/legacy"
      ]
    },
    {
      "id": "ordering",
      "ac": [
        "AC-AGENTS-RICH-OUTPUT-PUBLICATION-001.1",
        "AC-AGENTS-RICH-OUTPUT-PUBLICATION-001.5"
      ],
      "owner": "03-publication",
      "setup": "No echo, buffered Task text and a provider reusing its message ID",
      "action": "Publish a card then stream a delta or cumulative snapshot. Resume interrupted database projection and reload Task history.",
      "expected": "A, one card, then B and the late chunk in identical live and replay order. No earlier text row extended or duplicated.",
      "check": "TestRichOutputPublicationOrdering, TestRichOutputPublicationOrderingAfterShrunkenSnapshot and TestRichOutputPublicationWithoutEcho check sequences, including a replacement snapshot that shrinks before a later delta. Both codex-rich-output specs check live and reload order.",
      "surfaces": [
        "desktop/ordered-live",
        "desktop/ordered-reloaded",
        "phone/ordered-live",
        "phone/ordered-reloaded"
      ]
    },
    {
      "id": "rollout",
      "ac": [
        "AC-AGENTS-RICH-OUTPUT-PUBLICATION-001.2",
        "AC-AGENTS-RICH-OUTPUT-PUBLICATION-001.6"
      ],
      "owner": "03-publication",
      "setup": "Old and current remote identity fixtures, enabled and disabled process configurations",
      "action": "Negotiate successive instance requests. Probe receipt support on current and unsupported backends, then inspect discovery hints, normal echoes and echoes persisted during shutdown.",
      "expected": "Legacy execution stays legacy. New mode confirms one projected row and advertises a chat write. Unsupported backends receive no card, and failure never enables echo fallback.",
      "check": "TestRichOutputPublicationRejectsUnsupportedBackend, TestRichOutputPublicationCapabilityProbe, TestRichOutputPublicationRollout, TestRichOutputRollout, TestRichOutputPublicationRejectsReadersWithoutProjectionSupport, TestDeliveryClientAcceptsSubmissionAndAcknowledges, TestWsAuthHeaders, TestRichOutputEcho, TestRichOutputStopEcho and TestRichOutputToolDescriptionStaysFocusedAndDiscoverable.",
      "surfaces": []
    }
  ]
}
```

## Verification

Tag no-echo ordering cases in both specs with "ordered publication" and run
the focused commands first. Reserve the unfiltered browser runs for replay
after 02. Use isolated SQLite and PostgreSQL. Verify the old remote case with
a capability-absent fixture, then renegotiate on new creation requests.

Exercise recovery by storing events before projection and replaying the batch twice. Track live remote upgrades and production restart as separate deployment checks.
Record command output and the observed invariant for each scenario. Include
new and changed inputs before collecting receipts. Capture and inspect each named viewport state privately. Run managed browser checks after installing dependencies once per workspace.

```bash
test -n "${KANDEV_TEST_POSTGRES_DSN:?Use an isolated PostgreSQL test database}"
(cd apps/backend && go test -trimpath -tags fts5 ./internal/agentctl/server/process ./internal/agent/runtime/lifecycle ./internal/agent/runtime/agentctl ./internal/agentctl/server/api ./internal/mcp/server ./internal/mcp/handlers ./internal/task/repository/sqlite -run 'TestRichOutputPublication|Test.*RichOutput|TestDeliveryFailureDrainsActualTerminal|TestDeliveryOriginFailsClosedDuringDeliveryFailureDrain|TestDeliveryClientAcceptsSubmissionAndAcknowledges|TestWsAuthHeaders' -count=1)
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run components/task/chat/messages/kandev-tool-message-rich-output.test.tsx)
(cd apps/web && pnpm e2e:run --project=chromium e2e/tests/chat/codex-rich-output.spec.ts --grep "ordered publication")
(cd apps/web && pnpm e2e:run --project=mobile-chrome e2e/tests/chat/mobile-codex-rich-output.spec.ts --grep "ordered publication")
(cd apps/web && pnpm e2e:run --project=chromium e2e/tests/chat/codex-rich-output.spec.ts)
(cd apps/web && pnpm e2e:run --project=mobile-chrome e2e/tests/chat/mobile-codex-rich-output.spec.ts)
(cd apps/web && pnpm e2e:run --project=chromium e2e/tests/chat/office-publication.spec.ts)
(cd apps/web && pnpm e2e:run --project=mobile-chrome e2e/tests/chat/mobile-office-publication.spec.ts)
```

## Files likely touched

- `apps/backend/internal/mcp/server/rich_output.go`
- `apps/backend/internal/mcp/server/handlers.go`
- `apps/backend/internal/mcp/server/rich_output_test.go`
- `apps/backend/internal/mcp/handlers/rich_output.go`
- `apps/backend/internal/mcp/handlers/rich_output_test.go`
- `apps/backend/internal/task/service/service_messages.go`
- `apps/backend/internal/task/repository/sqlite/message_rich_output_test.go`
- `apps/backend/cmd/mock-agent/scenarios_codex_rich_output.go`
- `apps/web/components/task/chat/types.ts`
- `apps/web/components/task/chat/messages/assistant-sandbox-publication.ts`
- `apps/web/components/task/chat/messages/kandev-tool-message-rich-output.test.tsx`
- `apps/web/e2e/tests/chat/codex-rich-output-helpers.ts`
- `apps/web/e2e/tests/chat/codex-rich-output.spec.ts`
- `apps/web/e2e/tests/chat/mobile-codex-rich-output.spec.ts`
- `apps/backend/pkg/websocket/actions.go`
- `apps/backend/cmd/agentctl/main.go`
- `apps/backend/internal/mcp/handlers/handlers.go`
- `apps/backend/internal/mcp/server/builtin_generation.go`
- `apps/backend/internal/agentctl/server/api/builtin_mcp.go`
- `apps/backend/internal/agentctl/server/process/manager.go`
- `apps/backend/internal/agentctl/server/process/posted_message.go`
- `apps/backend/internal/agentctl/server/process/rich_output.go`
- `apps/backend/internal/agentctl/server/process/rich_output_test.go`
- `apps/backend/internal/agentctl/types/streams/builtin_mcp.go`
- `apps/backend/internal/agent/runtime/lifecycle/builtin_mcp_dispatch.go`
- `apps/backend/internal/agent/runtime/lifecycle/execution_create_workspace.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_streaming.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_events.go`
- `apps/backend/internal/orchestrator/event_handlers_streaming.go`
- `apps/backend/internal/task/repository/sqlite/agent_delivery_projection.go`
- `apps/backend/internal/task/repository/sqlite/session.go`
- `apps/backend/internal/agent/runtime/agentctl/rich_output_test.go`
- `apps/backend/internal/agentctl/types/streams/rich_output.go`
- `apps/backend/internal/mcp/server/rich_output_publication_test.go`
- `apps/backend/cmd/mock-agent/scenarios.go`
- `apps/backend/internal/agent/runtime/agentctl/builtin_mcp.go`
- `apps/backend/internal/agent/runtime/agentctl/control.go`
- `apps/backend/internal/agent/runtime/lifecycle/builtin_mcp_remote.go`
- `apps/backend/internal/agent/runtime/lifecycle/durable_delivery_stream.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_backend.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites_operations.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_ssh_operations.go`
- `apps/backend/internal/agentctl/server/api/identity.go`
- `apps/backend/internal/agentctl/server/config/config.go`
- `apps/backend/internal/agentctl/server/instance/instance.go`
- `apps/backend/internal/agentctl/server/instance/manager.go`
- `apps/backend/internal/agentctl/server/process/posted_message_test.go`
- `apps/backend/internal/agentctl/types/streams/agent.go`
- `apps/backend/internal/agentctl/types/streams/tool_payload.go`
- `apps/backend/internal/mcp/profile/builtin_binding.go`
- `apps/backend/internal/mcp/profile/builtin_descriptors.go`
- `apps/web/e2e/tests/chat/mobile-office-publication.spec.ts`
- `apps/web/e2e/tests/chat/office-publication-helpers.ts`
- `apps/web/e2e/tests/chat/office-publication.spec.ts`
- `apps/web/components/task/simple/OfficeSimplePane.tsx`
- `apps/backend/internal/agentctl/server/process/delivery_failure.go`
- `apps/backend/internal/agent/runtime/lifecycle/rich_output_test.go`
- `apps/backend/internal/agentctl/server/api/agent.go`
- `apps/backend/internal/agentctl/server/api/durable_delivery_stream_test.go`
- `apps/backend/internal/agentctl/server/api/delivery_protocol.go`
- `apps/backend/internal/agentctl/server/api/incremental_shell_protocol_test.go`
- `apps/backend/internal/agent/runtime/agentctl/client.go`
- `apps/backend/internal/agent/runtime/agentctl/client_core_test.go`
- `apps/backend/internal/agent/runtime/agentctl/client_delivery.go`
- `apps/backend/internal/agent/runtime/agentctl/client_delivery_test.go`
- `apps/backend/internal/agentctl/journal/delivery_protocol.go`

## Dependencies

Start independently. Finish after 02-transport verifies the echo contract.

## Risks

Drop the reply after commit, restart and inspect history. Compare message IDs and sequences before introducing a late echo in replay.

## Parallelism

parallel-safe

## Inputs

[Requirement](../../specs/agents/requirements/rich-output-publication.md) and [design](../../specs/agents/system-design/rich-output-publication.md). See scenario inputs for the code and tests.

## Results

```json
[
  {
    "id": "commit",
    "attempt": 1,
    "revision": "8999931fd77f580b8f8fae75fd9012e868e2348c",
    "digest": "665281e35e3ded617bc1c231f0b009a10e3aaf88ec48dcdddebeadd8a01dbc4f",
    "observed": "The journal committed one publication between two text chunks. Both SQLite and PostgreSQL returned the same completed tool row after duplicate batch delivery. Receipt scope tests rejected a different task, session, invocation or message.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/target.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/verified.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/desc2.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/desktop.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/mobile.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/office-final-chromium.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/office-final-mobile-chrome.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/render3.txt"
    ],
    "verdict": "pass"
  },
  {
    "id": "reject",
    "attempt": 1,
    "revision": "8999931fd77f580b8f8fae75fd9012e868e2348c",
    "digest": "665281e35e3ded617bc1c231f0b009a10e3aaf88ec48dcdddebeadd8a01dbc4f",
    "observed": "Invalid arguments failed before publication. No receipt produced an error, a confirmed receipt returned success in Task and Office, and ambiguous active submissions were rejected.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/target.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/verified.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/desc2.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/desktop.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/mobile.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/office-final-chromium.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/office-final-mobile-chrome.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/render3.txt"
    ],
    "verdict": "pass"
  },
  {
    "id": "replay",
    "attempt": 1,
    "revision": "8999931fd77f580b8f8fae75fd9012e868e2348c",
    "digest": "665281e35e3ded617bc1c231f0b009a10e3aaf88ec48dcdddebeadd8a01dbc4f",
    "observed": "Task browser runs used real local mock MCP calls and checked a single card on reload, a working image, unavailable file and error disclosure. Office used seeded rows to isolate live and historical rendering. Initial phone captures showed the fixed-width sidebar obscuring chat. The layout now stacks properties below content and verifies report bounds.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/target.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/verified.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/desc2.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/desktop.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/mobile.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/office-final-chromium.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/office-final-mobile-chrome.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/render3.txt"
    ],
    "verdict": "pass"
  },
  {
    "id": "ordering",
    "attempt": 1,
    "revision": "8999931fd77f580b8f8fae75fd9012e868e2348c",
    "digest": "665281e35e3ded617bc1c231f0b009a10e3aaf88ec48dcdddebeadd8a01dbc4f",
    "observed": "Desktop and mobile Chromium verified text before and after the single card, live and on reload, without an ACP echo. The journal check also covered a continuing provider message ID.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/target.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/verified.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/desc2.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/desktop.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/mobile.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/office-final-chromium.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/office-final-mobile-chrome.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/render3.txt"
    ],
    "verdict": "pass"
  },
  {
    "id": "rollout",
    "attempt": 1,
    "revision": "8999931fd77f580b8f8fae75fd9012e868e2348c",
    "digest": "665281e35e3ded617bc1c231f0b009a10e3aaf88ec48dcdddebeadd8a01dbc4f",
    "observed": "The capability check selected Task and Office on fresh compatible helpers. Old helper identities stayed in legacy mode. Process tests checked the echo marker and handler tests verified discovery and receipt behavior.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/target.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/verified.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/desc2.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/desktop.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/mobile.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/office-final-chromium.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/office-final-mobile-chrome.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/render3.txt"
    ],
    "verdict": "pass"
  },
  {
    "id": "commit",
    "attempt": 2,
    "revision": "8999931fd77f580b8f8fae75fd9012e868e2348c",
    "digest": "301c532ed9f3e06bd5d1059ee1791ce34479c45952ae05fe8f900cb5df6c4d2e",
    "observed": "The journal committed one publication between two text chunks. Both SQLite and PostgreSQL returned the same completed tool row after duplicate batch delivery. Receipt scope tests rejected a different task, session, invocation or message.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/target.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/verified.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/desc2.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/desktop.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/mobile.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/office-final-chromium.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/office-final-mobile-chrome.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/render3.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/catalog.log"
    ],
    "verdict": "pass",
    "resolution": "Added the existing ADR and catalog to declared inputs. Rechecked their publication and annotation contracts and reran documentation validation. No runtime, test or capture changed."
  },
  {
    "id": "reject",
    "attempt": 2,
    "revision": "8999931fd77f580b8f8fae75fd9012e868e2348c",
    "digest": "301c532ed9f3e06bd5d1059ee1791ce34479c45952ae05fe8f900cb5df6c4d2e",
    "observed": "Invalid arguments failed before publication. No receipt produced an error, a confirmed receipt returned success in Task and Office, and ambiguous active submissions were rejected.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/target.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/verified.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/desc2.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/desktop.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/mobile.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/office-final-chromium.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/office-final-mobile-chrome.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/render3.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/catalog.log"
    ],
    "verdict": "pass",
    "resolution": "Added the existing ADR and catalog to declared inputs. Rechecked their publication and annotation contracts and reran documentation validation. No runtime, test or capture changed."
  },
  {
    "id": "replay",
    "attempt": 2,
    "revision": "8999931fd77f580b8f8fae75fd9012e868e2348c",
    "digest": "301c532ed9f3e06bd5d1059ee1791ce34479c45952ae05fe8f900cb5df6c4d2e",
    "observed": "Task browser runs used real local mock MCP calls and checked a single card on reload, a working image, unavailable file and error disclosure. Office used seeded rows to isolate live and historical rendering. Initial phone captures showed the fixed-width sidebar obscuring chat. The layout now stacks properties below content and verifies report bounds.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/target.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/verified.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/desc2.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/desktop.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/mobile.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/office-final-chromium.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/office-final-mobile-chrome.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/render3.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/catalog.log"
    ],
    "verdict": "pass",
    "resolution": "Added the existing ADR and catalog to declared inputs. Rechecked their publication and annotation contracts and reran documentation validation. No runtime, test or capture changed."
  },
  {
    "id": "ordering",
    "attempt": 2,
    "revision": "8999931fd77f580b8f8fae75fd9012e868e2348c",
    "digest": "301c532ed9f3e06bd5d1059ee1791ce34479c45952ae05fe8f900cb5df6c4d2e",
    "observed": "Desktop and mobile Chromium verified text before and after the single card, live and on reload, without an ACP echo. The journal check also covered a continuing provider message ID.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/target.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/verified.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/desc2.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/desktop.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/mobile.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/office-final-chromium.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/office-final-mobile-chrome.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/render3.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/catalog.log"
    ],
    "verdict": "pass",
    "resolution": "Added the existing ADR and catalog to declared inputs. Rechecked their publication and annotation contracts and reran documentation validation. No runtime, test or capture changed."
  },
  {
    "id": "rollout",
    "attempt": 2,
    "revision": "8999931fd77f580b8f8fae75fd9012e868e2348c",
    "digest": "301c532ed9f3e06bd5d1059ee1791ce34479c45952ae05fe8f900cb5df6c4d2e",
    "observed": "The capability check selected Task and Office on fresh compatible helpers. Old helper identities stayed in legacy mode. Process tests checked the echo marker and handler tests verified discovery and receipt behavior.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/target.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/verified.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/desc2.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/desktop.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/mobile.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/office-final-chromium.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/office-final-mobile-chrome.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/render3.txt",
      "/root/.cache/kdev-control/runs/workflow-and-rich-output-77417147/catalog.log"
    ],
    "verdict": "pass",
    "resolution": "Added the existing ADR and catalog to declared inputs. Rechecked their publication and annotation contracts and reran documentation validation. No runtime, test or capture changed."
  },
  {
    "id": "commit",
    "attempt": 3,
    "revision": "8999931fd77f580b8f8fae75fd9012e868e2348c",
    "digest": "874db3408ec8f7c63551489eb93d35c9c97a4593ed25c58bf17e147d4ea9a520",
    "observed": "Two concurrent background requests produced distinct journal entries. The Office handler retained the resolved CSV data. Both databases replayed a previously received batch twice with a single projected card.",
    "evidence": [
      "/root/.cache/kdev-control/runs/77417147/review-results.txt",
      "/root/.cache/kdev-control/runs/77417147/review-next.txt",
      "/root/.cache/kdev-control/runs/77417147/review-renderer.txt",
      "/root/.cache/kdev-control/runs/77417147/review-handler.txt",
      "/root/.cache/kdev-control/runs/77417147/review-process.txt"
    ],
    "verdict": "pass",
    "resolution": "The routed fixture corrected the initial owner setup. Reran handlers and process tests. Reused browser captures."
  },
  {
    "id": "reject",
    "attempt": 3,
    "revision": "8999931fd77f580b8f8fae75fd9012e868e2348c",
    "digest": "874db3408ec8f7c63551489eb93d35c9c97a4593ed25c58bf17e147d4ea9a520",
    "observed": "Cancellation before admission and a changed generation produced no journal entry. A continuation receipt accepted the linked original turn and rejected another invocation. Invalid requests and missing receipts returned errors.",
    "evidence": [
      "/root/.cache/kdev-control/runs/77417147/review-results.txt",
      "/root/.cache/kdev-control/runs/77417147/review-next.txt",
      "/root/.cache/kdev-control/runs/77417147/review-renderer.txt",
      "/root/.cache/kdev-control/runs/77417147/review-handler.txt",
      "/root/.cache/kdev-control/runs/77417147/review-process.txt"
    ],
    "verdict": "pass",
    "resolution": "The routed fixture corrected the initial owner setup. Reran handlers and process tests. Reused browser captures."
  },
  {
    "id": "replay",
    "attempt": 3,
    "revision": "8999931fd77f580b8f8fae75fd9012e868e2348c",
    "digest": "874db3408ec8f7c63551489eb93d35c9c97a4593ed25c58bf17e147d4ea9a520",
    "observed": "Reran renderer and handler tests, including the Office CSV snapshot. Retained desktop and phone views cover Task via local MCP and Office via seeded transcript rows. No live Office executor run is claimed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/77417147/review-results.txt",
      "/root/.cache/kdev-control/runs/77417147/review-next.txt",
      "/root/.cache/kdev-control/runs/77417147/review-renderer.txt",
      "/root/.cache/kdev-control/runs/77417147/review-handler.txt",
      "/root/.cache/kdev-control/runs/77417147/review-process.txt",
      "/root/.cache/kdev-control/runs/77417147/desktop.txt",
      "/root/.cache/kdev-control/runs/77417147/mobile.txt",
      "/root/.cache/kdev-control/runs/77417147/office-final-chromium.txt",
      "/root/.cache/kdev-control/runs/77417147/office-final-mobile-chrome.txt"
    ],
    "verdict": "pass",
    "resolution": "The routed fixture corrected the initial owner setup. Reran handlers and process tests. Reused browser captures."
  },
  {
    "id": "ordering",
    "attempt": 3,
    "revision": "8999931fd77f580b8f8fae75fd9012e868e2348c",
    "digest": "874db3408ec8f7c63551489eb93d35c9c97a4593ed25c58bf17e147d4ea9a520",
    "observed": "A cumulative snapshot using the same provider ID preserved the earlier Unicode text and emitted only its suffix after the card. SQLite and PostgreSQL preserved order after interrupted projection. Prior Task browser captures show the unchanged live and reloaded sequence.",
    "evidence": [
      "/root/.cache/kdev-control/runs/77417147/review-results.txt",
      "/root/.cache/kdev-control/runs/77417147/review-next.txt",
      "/root/.cache/kdev-control/runs/77417147/review-renderer.txt",
      "/root/.cache/kdev-control/runs/77417147/review-handler.txt",
      "/root/.cache/kdev-control/runs/77417147/review-process.txt",
      "/root/.cache/kdev-control/runs/77417147/desktop.txt",
      "/root/.cache/kdev-control/runs/77417147/mobile.txt",
      "/root/.cache/kdev-control/runs/77417147/office-final-chromium.txt",
      "/root/.cache/kdev-control/runs/77417147/office-final-mobile-chrome.txt"
    ],
    "verdict": "pass",
    "resolution": "The routed fixture corrected the initial owner setup. Reran handlers and process tests. Reused browser captures."
  },
  {
    "id": "rollout",
    "attempt": 3,
    "revision": "8999931fd77f580b8f8fae75fd9012e868e2348c",
    "digest": "874db3408ec8f7c63551489eb93d35c9c97a4593ed25c58bf17e147d4ea9a520",
    "observed": "Remote helper fixtures toggled publication off, on and off across instance requests. The shutdown drain persisted a marked echo without a provider-supplied publication. Live remote upgrades remain outside local coverage.",
    "evidence": [
      "/root/.cache/kdev-control/runs/77417147/review-results.txt",
      "/root/.cache/kdev-control/runs/77417147/review-next.txt",
      "/root/.cache/kdev-control/runs/77417147/review-renderer.txt",
      "/root/.cache/kdev-control/runs/77417147/review-handler.txt",
      "/root/.cache/kdev-control/runs/77417147/review-process.txt"
    ],
    "verdict": "pass",
    "resolution": "The routed fixture corrected the initial owner setup. Reran handlers and process tests. Reused browser captures."
  },
  {
    "id": "commit",
    "attempt": 4,
    "revision": "8999931fd77f580b8f8fae75fd9012e868e2348c",
    "digest": "1e09e418ea61db18f7a0cf3ad58d8dbfa8d78b30ebf5ce26e106c32a09da1fa0",
    "observed": "Publication receipt and server tests passed in the focused Go run; desktop and phone Task and Office publication E2E passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/77417147/pr-go-focused.txt",
      "/root/.cache/kdev-control/runs/77417147/pr-e2e-desktop.txt",
      "/root/.cache/kdev-control/runs/77417147/pr-e2e-phone.txt"
    ],
    "verdict": "pass",
    "resolution": "Reran focused Go, renderer and desktop/phone browser checks after the E2E capture changes; all applicable checks passed."
  },
  {
    "id": "reject",
    "attempt": 4,
    "revision": "8999931fd77f580b8f8fae75fd9012e868e2348c",
    "digest": "1e09e418ea61db18f7a0cf3ad58d8dbfa8d78b30ebf5ce26e106c32a09da1fa0",
    "observed": "Focused Go publication tests passed rejection, cancellation, receipt and recovery cases.",
    "evidence": [
      "/root/.cache/kdev-control/runs/77417147/pr-go-focused.txt",
      "/root/.cache/kdev-control/runs/77417147/pr-e2e-desktop.txt",
      "/root/.cache/kdev-control/runs/77417147/pr-e2e-phone.txt"
    ],
    "verdict": "pass",
    "resolution": "Reran focused Go, renderer and desktop/phone browser checks after the E2E capture changes; all applicable checks passed."
  },
  {
    "id": "replay",
    "attempt": 4,
    "revision": "8999931fd77f580b8f8fae75fd9012e868e2348c",
    "digest": "1e09e418ea61db18f7a0cf3ad58d8dbfa8d78b30ebf5ce26e106c32a09da1fa0",
    "observed": "Renderer tests passed (32 tests); desktop and phone E2E each passed Task reload and Office transcript checks.",
    "evidence": [
      "/root/.cache/kdev-control/runs/77417147/pr-go-focused.txt",
      "/root/.cache/kdev-control/runs/77417147/pr-e2e-desktop.txt",
      "/root/.cache/kdev-control/runs/77417147/pr-e2e-phone.txt",
      "/root/.cache/kdev-control/runs/77417147/pr-renderer.txt",
      "/root/.cache/kdev-control/runs/77417147/desktop-codex-task-live.png",
      "/root/.cache/kdev-control/runs/77417147/office-final-chromium-office-live.png",
      "/root/.cache/kdev-control/runs/77417147/desktop-codex-replay.png",
      "/root/.cache/kdev-control/runs/77417147/desktop-codex-unavailable.png",
      "/root/.cache/kdev-control/runs/77417147/desktop-codex-reopened.png",
      "/root/.cache/kdev-control/runs/77417147/desktop-codex-error.png",
      "/root/.cache/kdev-control/runs/77417147/office-final-chromium-legacy.png",
      "/root/.cache/kdev-control/runs/77417147/phone-codex-task-live.png",
      "/root/.cache/kdev-control/runs/77417147/office-final-mobile-chrome-office-live.png",
      "/root/.cache/kdev-control/runs/77417147/phone-codex-replay.png",
      "/root/.cache/kdev-control/runs/77417147/phone-codex-unavailable.png",
      "/root/.cache/kdev-control/runs/77417147/phone-codex-reopened.png",
      "/root/.cache/kdev-control/runs/77417147/phone-codex-error.png",
      "/root/.cache/kdev-control/runs/77417147/office-final-mobile-chrome-legacy.png"
    ],
    "verdict": "pass",
    "resolution": "Reran focused Go, renderer and desktop/phone browser checks after the E2E capture changes; all applicable checks passed."
  },
  {
    "id": "ordering",
    "attempt": 4,
    "revision": "8999931fd77f580b8f8fae75fd9012e868e2348c",
    "digest": "1e09e418ea61db18f7a0cf3ad58d8dbfa8d78b30ebf5ce26e106c32a09da1fa0",
    "observed": "Publication ordering tests passed in Go, and desktop and phone E2E confirmed one ordered card without a provider echo.",
    "evidence": [
      "/root/.cache/kdev-control/runs/77417147/pr-go-focused.txt",
      "/root/.cache/kdev-control/runs/77417147/pr-e2e-desktop.txt",
      "/root/.cache/kdev-control/runs/77417147/pr-e2e-phone.txt",
      "/root/.cache/kdev-control/runs/77417147/desktop-ordered-live.png",
      "/root/.cache/kdev-control/runs/77417147/desktop-ordered-reloaded.png",
      "/root/.cache/kdev-control/runs/77417147/phone-ordered-live.png",
      "/root/.cache/kdev-control/runs/77417147/phone-ordered-reloaded.png"
    ],
    "verdict": "pass",
    "resolution": "Reran focused Go, renderer and desktop/phone browser checks after the E2E capture changes; all applicable checks passed."
  },
  {
    "id": "rollout",
    "attempt": 4,
    "revision": "8999931fd77f580b8f8fae75fd9012e868e2348c",
    "digest": "1e09e418ea61db18f7a0cf3ad58d8dbfa8d78b30ebf5ce26e106c32a09da1fa0",
    "observed": "Focused Go tests passed publication capability, echo, shutdown-drain and receipt cases.",
    "evidence": [
      "/root/.cache/kdev-control/runs/77417147/pr-go-focused.txt",
      "/root/.cache/kdev-control/runs/77417147/pr-e2e-desktop.txt",
      "/root/.cache/kdev-control/runs/77417147/pr-e2e-phone.txt"
    ],
    "verdict": "pass",
    "resolution": "Reran focused Go, renderer and desktop/phone browser checks after the E2E capture changes; all applicable checks passed."
  },
  {
    "id": "commit",
    "attempt": 5,
    "revision": "8999931fd77f580b8f8fae75fd9012e868e2348c",
    "digest": "1e09e418ea61db18f7a0cf3ad58d8dbfa8d78b30ebf5ce26e106c32a09da1fa0",
    "observed": "Publication receipt and server tests passed in the final focused Go run; formatted desktop and phone Task and Office E2E passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/77417147/pr-go-focused.txt",
      "/root/.cache/kdev-control/runs/77417147/pr-e2e-desktop.txt",
      "/root/.cache/kdev-control/runs/77417147/pr-e2e-phone.txt"
    ],
    "verdict": "pass",
    "resolution": "Reran focused Go, renderer and formatted desktop/phone browser checks after the final E2E source formatting; all applicable checks passed."
  },
  {
    "id": "reject",
    "attempt": 5,
    "revision": "8999931fd77f580b8f8fae75fd9012e868e2348c",
    "digest": "1e09e418ea61db18f7a0cf3ad58d8dbfa8d78b30ebf5ce26e106c32a09da1fa0",
    "observed": "Final focused Go publication tests passed rejection, cancellation, receipt and recovery cases.",
    "evidence": [
      "/root/.cache/kdev-control/runs/77417147/pr-go-focused.txt",
      "/root/.cache/kdev-control/runs/77417147/pr-e2e-desktop.txt",
      "/root/.cache/kdev-control/runs/77417147/pr-e2e-phone.txt"
    ],
    "verdict": "pass",
    "resolution": "Reran focused Go, renderer and formatted desktop/phone browser checks after the final E2E source formatting; all applicable checks passed."
  },
  {
    "id": "replay",
    "attempt": 5,
    "revision": "8999931fd77f580b8f8fae75fd9012e868e2348c",
    "digest": "1e09e418ea61db18f7a0cf3ad58d8dbfa8d78b30ebf5ce26e106c32a09da1fa0",
    "observed": "Renderer tests passed (32 tests); the final desktop and phone E2E runs passed Task reload and Office transcript checks.",
    "evidence": [
      "/root/.cache/kdev-control/runs/77417147/pr-go-focused.txt",
      "/root/.cache/kdev-control/runs/77417147/pr-e2e-desktop.txt",
      "/root/.cache/kdev-control/runs/77417147/pr-e2e-phone.txt",
      "/root/.cache/kdev-control/runs/77417147/pr-renderer.txt",
      "/root/.cache/kdev-control/runs/77417147/desktop-codex-task-live.png",
      "/root/.cache/kdev-control/runs/77417147/office-final-chromium-office-live.png",
      "/root/.cache/kdev-control/runs/77417147/desktop-codex-replay.png",
      "/root/.cache/kdev-control/runs/77417147/desktop-codex-unavailable.png",
      "/root/.cache/kdev-control/runs/77417147/desktop-codex-reopened.png",
      "/root/.cache/kdev-control/runs/77417147/desktop-codex-error.png",
      "/root/.cache/kdev-control/runs/77417147/office-final-chromium-legacy.png",
      "/root/.cache/kdev-control/runs/77417147/phone-codex-task-live.png",
      "/root/.cache/kdev-control/runs/77417147/office-final-mobile-chrome-office-live.png",
      "/root/.cache/kdev-control/runs/77417147/phone-codex-replay.png",
      "/root/.cache/kdev-control/runs/77417147/phone-codex-unavailable.png",
      "/root/.cache/kdev-control/runs/77417147/phone-codex-reopened.png",
      "/root/.cache/kdev-control/runs/77417147/phone-codex-error.png",
      "/root/.cache/kdev-control/runs/77417147/office-final-mobile-chrome-legacy.png"
    ],
    "verdict": "pass",
    "resolution": "Reran focused Go, renderer and formatted desktop/phone browser checks after the final E2E source formatting; all applicable checks passed."
  },
  {
    "id": "ordering",
    "attempt": 5,
    "revision": "8999931fd77f580b8f8fae75fd9012e868e2348c",
    "digest": "1e09e418ea61db18f7a0cf3ad58d8dbfa8d78b30ebf5ce26e106c32a09da1fa0",
    "observed": "Publication ordering tests passed in Go; formatted desktop and phone E2E confirmed one ordered card without a provider echo.",
    "evidence": [
      "/root/.cache/kdev-control/runs/77417147/pr-go-focused.txt",
      "/root/.cache/kdev-control/runs/77417147/pr-e2e-desktop.txt",
      "/root/.cache/kdev-control/runs/77417147/pr-e2e-phone.txt",
      "/root/.cache/kdev-control/runs/77417147/desktop-ordered-live.png",
      "/root/.cache/kdev-control/runs/77417147/desktop-ordered-reloaded.png",
      "/root/.cache/kdev-control/runs/77417147/phone-ordered-live.png",
      "/root/.cache/kdev-control/runs/77417147/phone-ordered-reloaded.png"
    ],
    "verdict": "pass",
    "resolution": "Reran focused Go, renderer and formatted desktop/phone browser checks after the final E2E source formatting; all applicable checks passed."
  },
  {
    "id": "rollout",
    "attempt": 5,
    "revision": "8999931fd77f580b8f8fae75fd9012e868e2348c",
    "digest": "1e09e418ea61db18f7a0cf3ad58d8dbfa8d78b30ebf5ce26e106c32a09da1fa0",
    "observed": "Final focused Go tests passed publication capability, echo, shutdown-drain and receipt cases.",
    "evidence": [
      "/root/.cache/kdev-control/runs/77417147/pr-go-focused.txt",
      "/root/.cache/kdev-control/runs/77417147/pr-e2e-desktop.txt",
      "/root/.cache/kdev-control/runs/77417147/pr-e2e-phone.txt"
    ],
    "verdict": "pass",
    "resolution": "Reran focused Go, renderer and formatted desktop/phone browser checks after the final E2E source formatting; all applicable checks passed."
  },
  {
    "id": "commit",
    "attempt": 6,
    "revision": "e918fd9207a06be2982912b6cdf211d0ab8a82b6",
    "digest": "aee677d78c3f83e436bd2b8f9b2e1e08bc0205d4913c243e12f7380ec7e1c92b",
    "observed": "Publication receipt and server tests passed in the focused Go run; final desktop and phone Task and Office E2E passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/77417147/pr-go-focused.txt",
      "/root/.cache/kdev-control/runs/77417147/pr-e2e-desktop.txt",
      "/root/.cache/kdev-control/runs/77417147/pr-e2e-phone.txt"
    ],
    "verdict": "pass",
    "resolution": "After refactoring the changed frontend helpers to meet lint limits, reran frontend tests and both browser projects; all applicable checks passed.",
    "sha256": {
      "/root/.cache/kdev-control/runs/77417147/pr-go-focused.txt": "8b65d4cf9b537d49f6ab95c16ec8c4736e76c7cc7252c04019cd22fa0ad3c036",
      "/root/.cache/kdev-control/runs/77417147/pr-e2e-desktop.txt": "04a5469860f299d1a8ba0ad257d59051c2abccaebe99a347e6db990a0980d810",
      "/root/.cache/kdev-control/runs/77417147/pr-e2e-phone.txt": "31a2dd577e5bf2b8a9c673a3f73aa3421877666f71e0a8c82e07ee558c6598a7"
    }
  },
  {
    "id": "reject",
    "attempt": 6,
    "revision": "e918fd9207a06be2982912b6cdf211d0ab8a82b6",
    "digest": "aee677d78c3f83e436bd2b8f9b2e1e08bc0205d4913c243e12f7380ec7e1c92b",
    "observed": "Focused Go publication tests passed rejection, cancellation, receipt and recovery cases.",
    "evidence": [
      "/root/.cache/kdev-control/runs/77417147/pr-go-focused.txt",
      "/root/.cache/kdev-control/runs/77417147/pr-e2e-desktop.txt",
      "/root/.cache/kdev-control/runs/77417147/pr-e2e-phone.txt"
    ],
    "verdict": "pass",
    "resolution": "After refactoring the changed frontend helpers to meet lint limits, reran frontend tests and both browser projects; all applicable checks passed.",
    "sha256": {
      "/root/.cache/kdev-control/runs/77417147/pr-go-focused.txt": "8b65d4cf9b537d49f6ab95c16ec8c4736e76c7cc7252c04019cd22fa0ad3c036",
      "/root/.cache/kdev-control/runs/77417147/pr-e2e-desktop.txt": "04a5469860f299d1a8ba0ad257d59051c2abccaebe99a347e6db990a0980d810",
      "/root/.cache/kdev-control/runs/77417147/pr-e2e-phone.txt": "31a2dd577e5bf2b8a9c673a3f73aa3421877666f71e0a8c82e07ee558c6598a7"
    }
  },
  {
    "id": "replay",
    "attempt": 6,
    "revision": "e918fd9207a06be2982912b6cdf211d0ab8a82b6",
    "digest": "aee677d78c3f83e436bd2b8f9b2e1e08bc0205d4913c243e12f7380ec7e1c92b",
    "observed": "Renderer tests passed (78 tests); final desktop and phone E2E runs passed Task reload and Office transcript checks.",
    "evidence": [
      "/root/.cache/kdev-control/runs/77417147/pr-go-focused.txt",
      "/root/.cache/kdev-control/runs/77417147/pr-e2e-desktop.txt",
      "/root/.cache/kdev-control/runs/77417147/pr-e2e-phone.txt",
      "/root/.cache/kdev-control/runs/77417147/pr-renderer.txt",
      "/root/.cache/kdev-control/runs/77417147/desktop-codex-task-live.png",
      "/root/.cache/kdev-control/runs/77417147/office-final-chromium-office-live.png",
      "/root/.cache/kdev-control/runs/77417147/desktop-codex-replay.png",
      "/root/.cache/kdev-control/runs/77417147/desktop-codex-unavailable.png",
      "/root/.cache/kdev-control/runs/77417147/desktop-codex-reopened.png",
      "/root/.cache/kdev-control/runs/77417147/desktop-codex-error.png",
      "/root/.cache/kdev-control/runs/77417147/office-final-chromium-legacy.png",
      "/root/.cache/kdev-control/runs/77417147/phone-codex-task-live.png",
      "/root/.cache/kdev-control/runs/77417147/office-final-mobile-chrome-office-live.png",
      "/root/.cache/kdev-control/runs/77417147/phone-codex-replay.png",
      "/root/.cache/kdev-control/runs/77417147/phone-codex-unavailable.png",
      "/root/.cache/kdev-control/runs/77417147/phone-codex-reopened.png",
      "/root/.cache/kdev-control/runs/77417147/phone-codex-error.png",
      "/root/.cache/kdev-control/runs/77417147/office-final-mobile-chrome-legacy.png"
    ],
    "verdict": "pass",
    "resolution": "After refactoring the changed frontend helpers to meet lint limits, reran frontend tests and both browser projects; all applicable checks passed.",
    "sha256": {
      "/root/.cache/kdev-control/runs/77417147/pr-go-focused.txt": "8b65d4cf9b537d49f6ab95c16ec8c4736e76c7cc7252c04019cd22fa0ad3c036",
      "/root/.cache/kdev-control/runs/77417147/pr-e2e-desktop.txt": "04a5469860f299d1a8ba0ad257d59051c2abccaebe99a347e6db990a0980d810",
      "/root/.cache/kdev-control/runs/77417147/pr-e2e-phone.txt": "31a2dd577e5bf2b8a9c673a3f73aa3421877666f71e0a8c82e07ee558c6598a7",
      "/root/.cache/kdev-control/runs/77417147/pr-renderer.txt": "df5feadd1157231dc03e34618859d7755670970bac48ac4671cb1339ffa4f2ac",
      "/root/.cache/kdev-control/runs/77417147/desktop-codex-task-live.png": "fad1332d4f9c52f563b014d437add32b01f224b29bfb0c85f49a84a244094f7c",
      "/root/.cache/kdev-control/runs/77417147/office-final-chromium-office-live.png": "cd716b29e24e5ba3ab89e3f2eb99d13e03f4a4d497b343ce279d01e5fe33cc11",
      "/root/.cache/kdev-control/runs/77417147/desktop-codex-replay.png": "552ce3c464f45f40d5220d6021ddcaa06d70664b84118900440b8e3ab3bf8e8f",
      "/root/.cache/kdev-control/runs/77417147/desktop-codex-unavailable.png": "95bb2247e569b584b53980b64a138936a45e9cba4c16f3fdde87f2a8f1782e01",
      "/root/.cache/kdev-control/runs/77417147/desktop-codex-reopened.png": "45659adc56844e2f0ad78afc23e7b0badabf44b7204ca7767b468a27eb0d7648",
      "/root/.cache/kdev-control/runs/77417147/desktop-codex-error.png": "677ca17cefd5e9cdb3954eccf1ba5b44a4ad21e8ff933311cf84e29b26615712",
      "/root/.cache/kdev-control/runs/77417147/office-final-chromium-legacy.png": "22211e83de808a769a88248a9ac02ffcd2be7fdd95151c0ed76fe60d4321a732",
      "/root/.cache/kdev-control/runs/77417147/phone-codex-task-live.png": "fc1b93a9f6fe4c8e38f9dc2e9eae98e4720943c12458a6d3dd2b86b39bc0a9fc",
      "/root/.cache/kdev-control/runs/77417147/office-final-mobile-chrome-office-live.png": "722daa7a64885bf533ff44c0b0a29351474c2a7eb4d8faeb8151eab7a7297722",
      "/root/.cache/kdev-control/runs/77417147/phone-codex-replay.png": "d9900364e2d9c170eae6b3634f8c135c6635e55b9ce97da4597e87482d2f374b",
      "/root/.cache/kdev-control/runs/77417147/phone-codex-unavailable.png": "7528747d62a2792b11ce3889b1940a03a7a50753a80dc29d134628635fe5e9a9",
      "/root/.cache/kdev-control/runs/77417147/phone-codex-reopened.png": "8154bd886dd8e02f808680be23e1bc79353d89e0c04339cbb0ecf23be5cff2e2",
      "/root/.cache/kdev-control/runs/77417147/phone-codex-error.png": "22a3647f6241355ecc6614f8ce661bdc2a3897a80f9e02e7634c0f193ef2b87d",
      "/root/.cache/kdev-control/runs/77417147/office-final-mobile-chrome-legacy.png": "17f9f2690e7fb3b5aa51eaeb540bef24ec80aff300b441ad1068a2df211190aa"
    },
    "review": {
      "desktop/task-live": {
        "capture": "/root/.cache/kdev-control/runs/77417147/desktop-codex-task-live.png",
        "simplicity_verdict": "pass",
        "simplicity": "One composition includes the working image and unavailable file.",
        "visual_verdict": "pass",
        "visual": "Image and file controls fit the chat column."
      },
      "desktop/office-live": {
        "capture": "/root/.cache/kdev-control/runs/77417147/office-final-chromium-office-live.png",
        "simplicity_verdict": "pass",
        "simplicity": "Office receives one report without reloading.",
        "visual_verdict": "pass",
        "visual": "The transcript displays the callout inside its panel."
      },
      "desktop/replay": {
        "capture": "/root/.cache/kdev-control/runs/77417147/desktop-codex-replay.png",
        "simplicity_verdict": "pass",
        "simplicity": "Reload retains the report without duplicating activity.",
        "visual_verdict": "pass",
        "visual": "The transcript retains file preview and recovery text."
      },
      "desktop/missing-file": {
        "capture": "/root/.cache/kdev-control/runs/77417147/desktop-codex-unavailable.png",
        "simplicity_verdict": "pass",
        "simplicity": "An unavailable file leaves the working preview usable.",
        "visual_verdict": "pass",
        "visual": "The unavailable state stays inside the file card."
      },
      "desktop/reopened": {
        "capture": "/root/.cache/kdev-control/runs/77417147/desktop-codex-reopened.png",
        "simplicity_verdict": "pass",
        "simplicity": "Opening the available file displays the viewer.",
        "visual_verdict": "pass",
        "visual": "The image is centered with a visible close control."
      },
      "desktop/error": {
        "capture": "/root/.cache/kdev-control/runs/77417147/desktop-codex-error.png",
        "simplicity_verdict": "pass",
        "simplicity": "A rejected preview uses the existing error disclosure.",
        "visual_verdict": "pass",
        "visual": "The error indicator stays with its activity."
      },
      "desktop/legacy": {
        "capture": "/root/.cache/kdev-control/runs/77417147/office-final-chromium-legacy.png",
        "simplicity_verdict": "pass",
        "simplicity": "The original tool format and new publication both render.",
        "visual_verdict": "pass",
        "visual": "The two reports stack in the Office transcript."
      },
      "phone/task-live": {
        "capture": "/root/.cache/kdev-control/runs/77417147/phone-codex-task-live.png",
        "simplicity_verdict": "pass",
        "simplicity": "One composition includes the working image and unavailable file.",
        "visual_verdict": "pass",
        "visual": "Image and file controls fit the chat column."
      },
      "phone/office-live": {
        "capture": "/root/.cache/kdev-control/runs/77417147/office-final-mobile-chrome-office-live.png",
        "simplicity_verdict": "pass",
        "simplicity": "Office receives one report without reloading.",
        "visual_verdict": "pass",
        "visual": "The transcript displays the callout inside its panel."
      },
      "phone/replay": {
        "capture": "/root/.cache/kdev-control/runs/77417147/phone-codex-replay.png",
        "simplicity_verdict": "pass",
        "simplicity": "Reload retains the report without duplicating activity.",
        "visual_verdict": "pass",
        "visual": "The transcript retains file preview and recovery text."
      },
      "phone/missing-file": {
        "capture": "/root/.cache/kdev-control/runs/77417147/phone-codex-unavailable.png",
        "simplicity_verdict": "pass",
        "simplicity": "An unavailable file leaves the working preview usable.",
        "visual_verdict": "pass",
        "visual": "The unavailable state stays inside the file card."
      },
      "phone/reopened": {
        "capture": "/root/.cache/kdev-control/runs/77417147/phone-codex-reopened.png",
        "simplicity_verdict": "pass",
        "simplicity": "Opening the available file displays the viewer.",
        "visual_verdict": "pass",
        "visual": "The image is centered with a visible close control."
      },
      "phone/error": {
        "capture": "/root/.cache/kdev-control/runs/77417147/phone-codex-error.png",
        "simplicity_verdict": "pass",
        "simplicity": "A rejected preview uses the existing error disclosure.",
        "visual_verdict": "pass",
        "visual": "The error indicator stays with its activity."
      },
      "phone/legacy": {
        "capture": "/root/.cache/kdev-control/runs/77417147/office-final-mobile-chrome-legacy.png",
        "simplicity_verdict": "pass",
        "simplicity": "The original tool format and new publication both render.",
        "visual_verdict": "pass",
        "visual": "The two reports stack in the Office transcript."
      }
    }
  },
  {
    "id": "ordering",
    "attempt": 6,
    "revision": "e918fd9207a06be2982912b6cdf211d0ab8a82b6",
    "digest": "aee677d78c3f83e436bd2b8f9b2e1e08bc0205d4913c243e12f7380ec7e1c92b",
    "observed": "Publication ordering tests passed in Go; final desktop and phone E2E confirmed one ordered card without a provider echo.",
    "evidence": [
      "/root/.cache/kdev-control/runs/77417147/pr-go-focused.txt",
      "/root/.cache/kdev-control/runs/77417147/pr-e2e-desktop.txt",
      "/root/.cache/kdev-control/runs/77417147/pr-e2e-phone.txt",
      "/root/.cache/kdev-control/runs/77417147/desktop-ordered-live.png",
      "/root/.cache/kdev-control/runs/77417147/desktop-ordered-reloaded.png",
      "/root/.cache/kdev-control/runs/77417147/phone-ordered-live.png",
      "/root/.cache/kdev-control/runs/77417147/phone-ordered-reloaded.png"
    ],
    "verdict": "pass",
    "resolution": "After refactoring the changed frontend helpers to meet lint limits, reran frontend tests and both browser projects; all applicable checks passed.",
    "sha256": {
      "/root/.cache/kdev-control/runs/77417147/pr-go-focused.txt": "8b65d4cf9b537d49f6ab95c16ec8c4736e76c7cc7252c04019cd22fa0ad3c036",
      "/root/.cache/kdev-control/runs/77417147/pr-e2e-desktop.txt": "04a5469860f299d1a8ba0ad257d59051c2abccaebe99a347e6db990a0980d810",
      "/root/.cache/kdev-control/runs/77417147/pr-e2e-phone.txt": "31a2dd577e5bf2b8a9c673a3f73aa3421877666f71e0a8c82e07ee558c6598a7",
      "/root/.cache/kdev-control/runs/77417147/desktop-ordered-live.png": "43f6bee36f6db0c8864826e0763f94b42a9c038fbf277b85be1828b1bc73135c",
      "/root/.cache/kdev-control/runs/77417147/desktop-ordered-reloaded.png": "e3174c19708f04464908d1d3a66e616902c09fda2f54c621a4005515044fa7e5",
      "/root/.cache/kdev-control/runs/77417147/phone-ordered-live.png": "5bf08d8b153f6f3ddd6595ddc315601f9e89942c26ea12d7fd90451c23f56520",
      "/root/.cache/kdev-control/runs/77417147/phone-ordered-reloaded.png": "2302f44e577379be1bc57f2db68ce452dd4e86a255f6c5d7d5d23440d68a14f6"
    },
    "review": {
      "desktop/ordered-live": {
        "capture": "/root/.cache/kdev-control/runs/77417147/desktop-ordered-live.png",
        "simplicity_verdict": "pass",
        "simplicity": "Text and the preview appear in journal order without a provider tool call.",
        "visual_verdict": "pass",
        "visual": "Following text starts below the card."
      },
      "desktop/ordered-reloaded": {
        "capture": "/root/.cache/kdev-control/runs/77417147/desktop-ordered-reloaded.png",
        "simplicity_verdict": "pass",
        "simplicity": "Reload keeps the order and single composition.",
        "visual_verdict": "pass",
        "visual": "The card and following paragraph remain separate."
      },
      "phone/ordered-live": {
        "capture": "/root/.cache/kdev-control/runs/77417147/phone-ordered-live.png",
        "simplicity_verdict": "pass",
        "simplicity": "Text and the preview appear in journal order without a provider tool call.",
        "visual_verdict": "pass",
        "visual": "Following text starts below the card."
      },
      "phone/ordered-reloaded": {
        "capture": "/root/.cache/kdev-control/runs/77417147/phone-ordered-reloaded.png",
        "simplicity_verdict": "pass",
        "simplicity": "Reload keeps the order and single composition.",
        "visual_verdict": "pass",
        "visual": "The card and following paragraph remain separate."
      }
    }
  },
  {
    "id": "rollout",
    "attempt": 6,
    "revision": "e918fd9207a06be2982912b6cdf211d0ab8a82b6",
    "digest": "aee677d78c3f83e436bd2b8f9b2e1e08bc0205d4913c243e12f7380ec7e1c92b",
    "observed": "Focused Go tests passed publication capability, echo, shutdown-drain and receipt cases.",
    "evidence": [
      "/root/.cache/kdev-control/runs/77417147/pr-go-focused.txt",
      "/root/.cache/kdev-control/runs/77417147/pr-e2e-desktop.txt",
      "/root/.cache/kdev-control/runs/77417147/pr-e2e-phone.txt"
    ],
    "verdict": "pass",
    "resolution": "After refactoring the changed frontend helpers to meet lint limits, reran frontend tests and both browser projects; all applicable checks passed.",
    "sha256": {
      "/root/.cache/kdev-control/runs/77417147/pr-go-focused.txt": "8b65d4cf9b537d49f6ab95c16ec8c4736e76c7cc7252c04019cd22fa0ad3c036",
      "/root/.cache/kdev-control/runs/77417147/pr-e2e-desktop.txt": "04a5469860f299d1a8ba0ad257d59051c2abccaebe99a347e6db990a0980d810",
      "/root/.cache/kdev-control/runs/77417147/pr-e2e-phone.txt": "31a2dd577e5bf2b8a9c673a3f73aa3421877666f71e0a8c82e07ee558c6598a7"
    }
  },
  {
    "id": "commit",
    "attempt": 7,
    "resolution": "Refreshed after rebasing PR #6332 and re-ran the focused checks on the fixup revision.",
    "revision": "28fc3e410a61ce88697656e47e85eb9d5d80419a",
    "digest": "7af3b22743242646fe8f00c01abd66ad99ccee2f3619378cc497abdb661b73c0",
    "observed": "Concurrent background cards, Office CSV resolution, continuation receipts and idempotent ordered projection on SQLite and PostgreSQL passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/commands.txt",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/task03-publication-go.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/commands.txt": "081fabdfacca037c703f64ddc5bbd904ef05e7231a70a33dc98e809d1453d22c",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/task03-publication-go.log": "d1be05d1df317ae04c740b78f3f0e55e3e35c458d887c988822c55756564c3b9"
    },
    "verdict": "pass"
  },
  {
    "id": "reject",
    "attempt": 7,
    "resolution": "Refreshed after rebasing PR #6332 and re-ran the focused checks on the fixup revision.",
    "revision": "28fc3e410a61ce88697656e47e85eb9d5d80419a",
    "digest": "7af3b22743242646fe8f00c01abd66ad99ccee2f3619378cc497abdb661b73c0",
    "observed": "Cancelled admission, unsupported backend, receipt timeout, pending-publication rejection and post-failure recovery regressions passed; the existing delivery-fence regression also passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/commands.txt",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/task03-publication-go.log",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/delivery-fence-go.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/commands.txt": "081fabdfacca037c703f64ddc5bbd904ef05e7231a70a33dc98e809d1453d22c",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/delivery-fence-go.log": "4cfb941ba52a040f33e479fc3e37df43e55cf74c0201ce8a66295d0d5e1f4438",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/task03-publication-go.log": "d1be05d1df317ae04c740b78f3f0e55e3e35c458d887c988822c55756564c3b9"
    },
    "verdict": "pass"
  },
  {
    "id": "replay",
    "attempt": 7,
    "resolution": "Refreshed after rebasing PR #6332 and re-ran the focused checks on the fixup revision.",
    "revision": "28fc3e410a61ce88697656e47e85eb9d5d80419a",
    "digest": "7af3b22743242646fe8f00c01abd66ad99ccee2f3619378cc497abdb661b73c0",
    "observed": "Task publication and Office transcript reload cases passed in desktop and phone Playwright runs; renderer tests passed 16/16 and SQLite/PostgreSQL replay projection remained idempotent.",
    "evidence": [
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/commands.txt",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/task03-publication-go.log",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/rich-output-renderer-vitest.log",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/desktop-e2e.log",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/mobile-e2e.log"
    ],
    "review": {
      "desktop/task-live": {
        "capture": "/root/.cache/kdev-control/runs/77417147/desktop-codex-task-live.png",
        "simplicity_verdict": "pass",
        "simplicity": "One composition includes the working image and unavailable file.",
        "visual_verdict": "pass",
        "visual": "Image and file controls fit the chat column."
      },
      "desktop/office-live": {
        "capture": "/root/.cache/kdev-control/runs/77417147/office-final-chromium-office-live.png",
        "simplicity_verdict": "pass",
        "simplicity": "Office receives one report without reloading.",
        "visual_verdict": "pass",
        "visual": "The transcript displays the callout inside its panel."
      },
      "desktop/replay": {
        "capture": "/root/.cache/kdev-control/runs/77417147/desktop-codex-replay.png",
        "simplicity_verdict": "pass",
        "simplicity": "Reload retains the report without duplicating activity.",
        "visual_verdict": "pass",
        "visual": "The transcript retains file preview and recovery text."
      },
      "desktop/missing-file": {
        "capture": "/root/.cache/kdev-control/runs/77417147/desktop-codex-unavailable.png",
        "simplicity_verdict": "pass",
        "simplicity": "An unavailable file leaves the working preview usable.",
        "visual_verdict": "pass",
        "visual": "The unavailable state stays inside the file card."
      },
      "desktop/reopened": {
        "capture": "/root/.cache/kdev-control/runs/77417147/desktop-codex-reopened.png",
        "simplicity_verdict": "pass",
        "simplicity": "Opening the available file displays the viewer.",
        "visual_verdict": "pass",
        "visual": "The image is centered with a visible close control."
      },
      "desktop/error": {
        "capture": "/root/.cache/kdev-control/runs/77417147/desktop-codex-error.png",
        "simplicity_verdict": "pass",
        "simplicity": "A rejected preview uses the existing error disclosure.",
        "visual_verdict": "pass",
        "visual": "The error indicator stays with its activity."
      },
      "desktop/legacy": {
        "capture": "/root/.cache/kdev-control/runs/77417147/office-final-chromium-legacy.png",
        "simplicity_verdict": "pass",
        "simplicity": "The original tool format and new publication both render.",
        "visual_verdict": "pass",
        "visual": "The two reports stack in the Office transcript."
      },
      "phone/task-live": {
        "capture": "/root/.cache/kdev-control/runs/77417147/phone-codex-task-live.png",
        "simplicity_verdict": "pass",
        "simplicity": "One composition includes the working image and unavailable file.",
        "visual_verdict": "pass",
        "visual": "Image and file controls fit the chat column."
      },
      "phone/office-live": {
        "capture": "/root/.cache/kdev-control/runs/77417147/office-final-mobile-chrome-office-live.png",
        "simplicity_verdict": "pass",
        "simplicity": "Office receives one report without reloading.",
        "visual_verdict": "pass",
        "visual": "The transcript displays the callout inside its panel."
      },
      "phone/replay": {
        "capture": "/root/.cache/kdev-control/runs/77417147/phone-codex-replay.png",
        "simplicity_verdict": "pass",
        "simplicity": "Reload retains the report without duplicating activity.",
        "visual_verdict": "pass",
        "visual": "The transcript retains file preview and recovery text."
      },
      "phone/missing-file": {
        "capture": "/root/.cache/kdev-control/runs/77417147/phone-codex-unavailable.png",
        "simplicity_verdict": "pass",
        "simplicity": "An unavailable file leaves the working preview usable.",
        "visual_verdict": "pass",
        "visual": "The unavailable state stays inside the file card."
      },
      "phone/reopened": {
        "capture": "/root/.cache/kdev-control/runs/77417147/phone-codex-reopened.png",
        "simplicity_verdict": "pass",
        "simplicity": "Opening the available file displays the viewer.",
        "visual_verdict": "pass",
        "visual": "The image is centered with a visible close control."
      },
      "phone/error": {
        "capture": "/root/.cache/kdev-control/runs/77417147/phone-codex-error.png",
        "simplicity_verdict": "pass",
        "simplicity": "A rejected preview uses the existing error disclosure.",
        "visual_verdict": "pass",
        "visual": "The error indicator stays with its activity."
      },
      "phone/legacy": {
        "capture": "/root/.cache/kdev-control/runs/77417147/office-final-mobile-chrome-legacy.png",
        "simplicity_verdict": "pass",
        "simplicity": "The original tool format and new publication both render.",
        "visual_verdict": "pass",
        "visual": "The two reports stack in the Office transcript."
      }
    },
    "sha256": {
      "/root/.cache/kdev-control/runs/77417147/desktop-codex-error.png": "677ca17cefd5e9cdb3954eccf1ba5b44a4ad21e8ff933311cf84e29b26615712",
      "/root/.cache/kdev-control/runs/77417147/desktop-codex-reopened.png": "45659adc56844e2f0ad78afc23e7b0badabf44b7204ca7767b468a27eb0d7648",
      "/root/.cache/kdev-control/runs/77417147/desktop-codex-replay.png": "552ce3c464f45f40d5220d6021ddcaa06d70664b84118900440b8e3ab3bf8e8f",
      "/root/.cache/kdev-control/runs/77417147/desktop-codex-task-live.png": "fad1332d4f9c52f563b014d437add32b01f224b29bfb0c85f49a84a244094f7c",
      "/root/.cache/kdev-control/runs/77417147/desktop-codex-unavailable.png": "95bb2247e569b584b53980b64a138936a45e9cba4c16f3fdde87f2a8f1782e01",
      "/root/.cache/kdev-control/runs/77417147/office-final-chromium-legacy.png": "22211e83de808a769a88248a9ac02ffcd2be7fdd95151c0ed76fe60d4321a732",
      "/root/.cache/kdev-control/runs/77417147/office-final-chromium-office-live.png": "cd716b29e24e5ba3ab89e3f2eb99d13e03f4a4d497b343ce279d01e5fe33cc11",
      "/root/.cache/kdev-control/runs/77417147/office-final-mobile-chrome-legacy.png": "17f9f2690e7fb3b5aa51eaeb540bef24ec80aff300b441ad1068a2df211190aa",
      "/root/.cache/kdev-control/runs/77417147/office-final-mobile-chrome-office-live.png": "722daa7a64885bf533ff44c0b0a29351474c2a7eb4d8faeb8151eab7a7297722",
      "/root/.cache/kdev-control/runs/77417147/phone-codex-error.png": "22a3647f6241355ecc6614f8ce661bdc2a3897a80f9e02e7634c0f193ef2b87d",
      "/root/.cache/kdev-control/runs/77417147/phone-codex-reopened.png": "8154bd886dd8e02f808680be23e1bc79353d89e0c04339cbb0ecf23be5cff2e2",
      "/root/.cache/kdev-control/runs/77417147/phone-codex-replay.png": "d9900364e2d9c170eae6b3634f8c135c6635e55b9ce97da4597e87482d2f374b",
      "/root/.cache/kdev-control/runs/77417147/phone-codex-task-live.png": "fc1b93a9f6fe4c8e38f9dc2e9eae98e4720943c12458a6d3dd2b86b39bc0a9fc",
      "/root/.cache/kdev-control/runs/77417147/phone-codex-unavailable.png": "7528747d62a2792b11ce3889b1940a03a7a50753a80dc29d134628635fe5e9a9",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/commands.txt": "081fabdfacca037c703f64ddc5bbd904ef05e7231a70a33dc98e809d1453d22c",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/desktop-e2e.log": "ea7884fd8f30aa1bc5062c9be9afe0c59ede11af68e2b62a9fda62631b61e127",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/mobile-e2e.log": "c6a2845117ab1ea89f40ad7b6aa55ed39a585fd51faad4a30630c135c05fc03f",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/rich-output-renderer-vitest.log": "2425391b7fb31654dccfb9aec1c816136f4ed1120b593f3cb2f0125426a46193",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/task03-publication-go.log": "d1be05d1df317ae04c740b78f3f0e55e3e35c458d887c988822c55756564c3b9"
    },
    "verdict": "pass"
  },
  {
    "id": "ordering",
    "attempt": 7,
    "resolution": "Refreshed after rebasing PR #6332 and re-ran the focused checks on the fixup revision.",
    "revision": "28fc3e410a61ce88697656e47e85eb9d5d80419a",
    "digest": "7af3b22743242646fe8f00c01abd66ad99ccee2f3619378cc497abdb661b73c0",
    "observed": "No-echo ordering and a cumulative replacement after a card preserved the text/card/text sequence; ordered publication and reload E2E cases passed on desktop and phone.",
    "evidence": [
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/commands.txt",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/task03-publication-go.log",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/desktop-e2e.log",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/mobile-e2e.log"
    ],
    "review": {
      "desktop/ordered-live": {
        "capture": "/root/.cache/kdev-control/runs/77417147/desktop-ordered-live.png",
        "simplicity_verdict": "pass",
        "simplicity": "Text and the preview appear in journal order without a provider tool call.",
        "visual_verdict": "pass",
        "visual": "Following text starts below the card."
      },
      "desktop/ordered-reloaded": {
        "capture": "/root/.cache/kdev-control/runs/77417147/desktop-ordered-reloaded.png",
        "simplicity_verdict": "pass",
        "simplicity": "Reload keeps the order and single composition.",
        "visual_verdict": "pass",
        "visual": "The card and following paragraph remain separate."
      },
      "phone/ordered-live": {
        "capture": "/root/.cache/kdev-control/runs/77417147/phone-ordered-live.png",
        "simplicity_verdict": "pass",
        "simplicity": "Text and the preview appear in journal order without a provider tool call.",
        "visual_verdict": "pass",
        "visual": "Following text starts below the card."
      },
      "phone/ordered-reloaded": {
        "capture": "/root/.cache/kdev-control/runs/77417147/phone-ordered-reloaded.png",
        "simplicity_verdict": "pass",
        "simplicity": "Reload keeps the order and single composition.",
        "visual_verdict": "pass",
        "visual": "The card and following paragraph remain separate."
      }
    },
    "sha256": {
      "/root/.cache/kdev-control/runs/77417147/desktop-ordered-live.png": "43f6bee36f6db0c8864826e0763f94b42a9c038fbf277b85be1828b1bc73135c",
      "/root/.cache/kdev-control/runs/77417147/desktop-ordered-reloaded.png": "e3174c19708f04464908d1d3a66e616902c09fda2f54c621a4005515044fa7e5",
      "/root/.cache/kdev-control/runs/77417147/phone-ordered-live.png": "5bf08d8b153f6f3ddd6595ddc315601f9e89942c26ea12d7fd90451c23f56520",
      "/root/.cache/kdev-control/runs/77417147/phone-ordered-reloaded.png": "2302f44e577379be1bc57f2db68ce452dd4e86a255f6c5d7d5d23440d68a14f6",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/commands.txt": "081fabdfacca037c703f64ddc5bbd904ef05e7231a70a33dc98e809d1453d22c",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/desktop-e2e.log": "ea7884fd8f30aa1bc5062c9be9afe0c59ede11af68e2b62a9fda62631b61e127",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/mobile-e2e.log": "c6a2845117ab1ea89f40ad7b6aa55ed39a585fd51faad4a30630c135c05fc03f",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/task03-publication-go.log": "d1be05d1df317ae04c740b78f3f0e55e3e35c458d887c988822c55756564c3b9"
    },
    "verdict": "pass"
  },
  {
    "id": "rollout",
    "attempt": 7,
    "resolution": "Refreshed after rebasing PR #6332 and re-ran the focused checks on the fixup revision.",
    "revision": "28fc3e410a61ce88697656e47e85eb9d5d80419a",
    "digest": "7af3b22743242646fe8f00c01abd66ad99ccee2f3619378cc497abdb661b73c0",
    "observed": "Enabled/disabled instance negotiation, the backend receipt capability probe, fail-closed unsupported-backend handling, bounded confirmation and shutdown echo marking passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/commands.txt",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/task03-publication-go.log",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/delivery-fence-go.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/commands.txt": "081fabdfacca037c703f64ddc5bbd904ef05e7231a70a33dc98e809d1453d22c",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/delivery-fence-go.log": "4cfb941ba52a040f33e479fc3e37df43e55cf74c0201ce8a66295d0d5e1f4438",
      "/root/.cache/kdev-control/runs/77417147/pr-fixup-2026-12-27/task03-publication-go.log": "d1be05d1df317ae04c740b78f3f0e55e3e35c458d887c988822c55756564c3b9"
    },
    "verdict": "pass"
  }
]
```
