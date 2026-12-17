---
created: 2026-12-17
status: implemented
requirements:
  - REQ-AGENTS-GOAL-VISIBILITY-001
  - REQ-AGENTS-NATIVE-SUGGEST-002
system_design:
  - ../../specs/agents/system-design/goal-visibility.md
  - ../../specs/agents/system-design/native-prompt-suggestion-capability.md
legacy_specs: []
---

# Restore ACP goal visibility

## Overview

Repair delivery of provider goals to the existing read-only chat chip. Agents owns
the session state and the provider compatibility rules. Reuse the active
[goal requirement](../../specs/agents/requirements/goal-visibility.md) and
[suggestion policy](../../specs/agents/requirements/native-prompt-suggestion-capability.md).
The [original work order](../quick-chat-selection/task-02-goal-visibility.md)
remains a record of the flat metadata implementation.

## Evidence and scope

At 7e9761fced the live adapter omits the Air namespace and forwards session
metadata unchanged. The retained goal parser reads only a flat goal with both
timestamps. The default Codex 2.14.1 and Claude 0.109.0 bridges suppress goal
delivery without the namespace. Claude can also omit both timestamps.

On 2026-12-17, isolated ACP v1 initialize probes with terminal output and
compaction found no goal declaration from either default. Adding the version-1
Air object with an empty capability list yielded the goal declaration and
an extra subagent capability on both. Codex required authentication after
initialize. No goal was started. Repeat with the versions in
`apps/backend/internal/agent/agents/managed_npm_runtime_versions.json` in an
isolated home, using the following two probes for each installed executable.

```bash
make -C apps/backend build-acpdbg
for bridge in codex-acp claude-agent-acp; do
  apps/backend/bin/acpdbg probe --exec "$bridge" --out "$HOME/probes" --client-capabilities '{"_meta":{"terminal_output":true},"session":{"compaction":{}}}'
  apps/backend/bin/acpdbg probe --exec "$bridge" --out "$HOME/probes-air" --client-capabilities '{"_meta":{"terminal_output":true,"jetbrains":{"air":{"version":1,"capabilities":[]}}},"session":{"compaction":{}}}'
done
```

Compare the initialize results independently of session authentication.
Keep raw frames private. The implementation uses deterministic pipe fixtures
and existing browser scenarios without credentials.

### In scope

- Repair live ACP v1 negotiation, normalize updates, preserve legacy snapshots
  and prove that the existing session and UI behavior still works.
- Prevent ancillary changes to permissions, prompt suggestions, subagents,
  terminal output or background work. Retain the current bridge versions.

### Out of scope

- New controls, counters, task or sidebar badges, scheduling, goal inference,
  native app-server, terminal passthrough and experimental ACP v2 changes.
- No changes to layouts, strings, task completion, persistence schema or polling.

## Technical approach

Use the [goal design](../../specs/agents/system-design/goal-visibility.md)
and [suggestion configuration](../../specs/agents/system-design/native-prompt-suggestion-capability.md#session-configuration).
One order covers the handshake through the existing composer. Fixing either
negotiation or parsing in isolation leaves the failure in place.

| Provider and transport | Evidence | Behavior and fallback | Check |
| --- | --- | --- | --- |
| Codex ACP v1 | Official name and Air goal v1 | Project nested goal and null. Preserve timestamps and supported statuses. Keep flat snapshots without negotiation. | Pipe handshake, conversion, retained state |
| Claude ACP v1 | Official name and Air goal v1 | Accept sparse active, enrichment, rollback and clear in stream order. Preserve suggestion policy. Reject unsupported sparse shapes. | Pipe session options, conversion, clear and replacement |
| Other or unverified | Missing or invalid declaration or wrong identity | No nested projection. Preserve existing flat handling and unrelated capabilities. | Negative handshake and update fixtures |
| Mock ACP | Test fixtures | Exercise the same projection with explicit test evidence. Keep legacy fixture coverage. | Mock and browser tests |

In `apps/backend/internal/agentctl/server/adapter/transport/acp/` keep
connection negotiation in `adapter.go`, capabilities in `adapter_helpers.go`
and translation at the session-info case in `adapter_updates.go`. Use the
existing dialect table. Carry only the normalized goal through the ordinary
session-info flow. Reuse `mergeACPGoalMetaWithClearWatermark`,
`registerSessionInfoHandlers` and `AgentGoalChip`. No second state store.

## Tests

All numbered goal references below use AC-AGENTS-GOAL-VISIBILITY-001.

- .1, .5, .7 and AC-AGENTS-NATIVE-SUGGEST-002.2 through .4. Extend
  `adapter_client_capabilities_test.go` with `TestInitialize_GoalNegotiation`
  using `handshakeMeta`. Extend `prompt_suggestion_session_test.go` with
  `TestGoalHandshakePreservesPromptSuggestionPolicy`.
- .1, .2, .5, .6. Extend `conversion_test.go` coverage of
  `TestConvertNotification_SessionInfoUpdateGoalFixture` with negotiated
  fixtures in `dialect_goal_test.go`. Reuse `event_handlers_goal_test.go`
  for persistence, sparse updates, stale attachment and ordered clears.
- .3, .4, .7, .8. Run the existing chip, status bar and session reconciliation
  suites and the browser cases below. Verify no provider control request.

## E2E tests

Use `apps/web/e2e/tests/chat/agent-goal.spec.ts` on chromium for task chat,
idle, reload, popover and Quick Chat (.1–.3, .5–.8). Use
`mobile-agent-goal.spec.ts` on mobile-chrome for the drawer, touch, completion
and clear (.1, .2, .4, .5, .7, .8). Include negotiated inputs in the
mock journey. The existing composer geometry and gestures stay unchanged.

## Work orders

- [x] [Task 01. Restore negotiated session goals](task-01-session-goals.md)

## Verification results

Regression tests reproduced the missing negotiation and projection, the Claude
suggestion default and an equal-time replay after clearing. The ACP race suite,
focused orchestrator race tests, mock tests, backend build and changed Go lint
passed. Lint ran separately with limited concurrency after an interrupted run.
All 41 focused web tests and five desktop and mobile browser tests passed.
Real bridge verification covered initialization. The session and browser tests
used synthetic goal events without an authenticated provider run.

## Decisions

On 2026-12-17, PR review identified a mixed timestamp case under the existing
goal freshness rules (.5 and .6, snapshots). A full update with a provider
creation time before a partial update's observation time could be ignored.
The adapter now keeps both shapes in stream order after a partial update and
preserves the ordering of full pairs independently. The regression test
reproduced the comparison failure before the correction. Repeat all four
scenarios against this change.

## Risks

Air metadata changes the bridge's tool reports and Claude prediction defaults.
An empty list alone cannot guarantee parity. Compare representative real wire
shapes, including permission requests, before release. A stale active update
after clear would falsely indicate ongoing work. Check readback after reload.
