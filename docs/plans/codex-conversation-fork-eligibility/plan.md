---
created: 2026-12-01
status: implemented
requirements:
  - REQ-AGENTS-CODEX-NATIVE-004
system_design:
  - ../../specs/agents/system-design/codex-app-server.md
legacy_specs: []
---

# Fix plan for Codex conversation forks

## Overview

Restore native forks through completed turns for Codex app-server sessions.
The Agents system owns the profile and native turn identities required by this operation.
The repair follows `AC-AGENTS-CODEX-NATIVE-004.1` and `AC-AGENTS-CODEX-NATIVE-004.4`. [Issue #5615](https://github.com/kdlbs/kandev/issues/5615) · [Requirements](../../specs/agents/requirements/codex-app-server.md#req-agents-codex-native-004-conversation-forks) · [System design](../../specs/agents/system-design/codex-app-server.md#forks)

## Evidence

`resolveAgentProfileSnapshot` saves `AgentID` as `agent_id` and `AgentName` as `agent_name`.
The profile resolver supplies the agent row UUID and registry slug, respectively.

`newCodexForkOperation` compares that UUID to `codex-app-server` and rejects eligible sources before the provider call.
`persistNativeCodexTurnID` makes the same comparison on `turn_started` and skips the metadata write.
`validateCodexForkTurn` requires the saved native ID for the provider call.

At `b6058fca6fdd`, temporary Go test overlays replaced three fixtures with a UUID in `agent_id` and `codex-app-server` in `agent_name`.
`TestForkOwnershipAndIdempotency/successful_request_reuses_one_persisted_destination` returned `ErrCodexForkUnsupported`.
`TestPersistNativeCodexTurnIDBindsProviderTurnToActiveKandevTurn` read `nil` where it expected `native-turn-1`.
The Office-source fork test also returned `ErrCodexForkUnsupported`.

## Scope and approach

- In `conversation_fork.go` and `event_handlers_streaming.go`, use `models.StringFromAny` to read `agent_name` at the two provider checks.
- Require the exact `codex-app-server` slug at both checks. Use the existing saved snapshot and the existing provider turn metadata key.
- Use the existing task and `session.prompt` authorization, turn ownership, quiescence, request idempotency, and same-task destination flow.
- Use the established **Fork conversation** workflow. [Agents and profiles](../../public/agents-and-profiles.md#codex-app-server-experimental)

## Tests

- For `AC-AGENTS-CODEX-NATIVE-004.1`, use production-shaped snapshots in `TestForkOwnershipAndIdempotency`, `TestForkConversationOfficeSourceDoesNotUseLaunchProfilePreview`, and `TestPersistNativeCodexTurnIDBindsProviderTurnToActiveKandevTurn`.
- Add a repository-backed `TestForkConversationUsesNativeTurnCapturedWithoutUsage` that starts a native turn, completes it without usage, forks through the stored turn, and asserts the captured provider turn ID and same-task destination.
- For `AC-AGENTS-CODEX-NATIVE-004.4`, exercise a Codex ACP source in `TestForkOwnershipAndIdempotency`. Assert zero provider calls, an absent request marker, and zero new destinations.
- Use the turn-ID test to assert that the same event shape for Codex ACP leaves the native ID absent.
- Run the existing orchestrator controls for disabled native support, active sources, prompt authorization, retry ownership, and request idempotency.

## End-to-end evidence

The existing desktop and phone specs cover confirmation and destination selection for `AC-AGENTS-CODEX-NATIVE-004.1`.
They stub `session.fork`. The SQLite-backed Go tests exercise the backend changes with a provider stub. [Desktop spec](../../../apps/web/e2e/tests/chat/codex-app-server.spec.ts) · [Phone spec](../../../apps/web/e2e/tests/chat/mobile-codex-app-server.spec.ts)

## Work order

- [x] [Task 01 — Fix native Codex identity checks](task-01-fix-native-identity-checks.md)

One sequential work order covers the turn-ID producer and the fork consumer.

## Verification results

- The fixture-only Go test overlay exited 1 with the expected eligibility and turn-ID failures.
- The baseline and the candidate overlay each passed all five focused Go tests. The candidate combined both field corrections with the three updated fixtures.
- `python3 scripts/list-docs.py validate`, `python3 scripts/lint-spec-files.test.py`, and `python3 scripts/lint-spec-files.py --all` passed.
- The PR documentation preflight returned `covered` for the package and planned Go paths. It resolved the work order to the existing requirement and the updated design.
- Implementation on 2026-12-01 changed both provider checks to `models.StringFromAny(snapshot["agent_name"])`, persisted `agent_type` in the same native turn metadata patch as `codex_native_turn_id`, and updated the fixtures to the saved snapshot shape (`agent_id` UUID, `agent_name` slug).
- The focused Go suite passed after the fix, including the new Codex ACP rejection and turn-ID absence cases plus the no-usage fork regression. The full `internal/orchestrator` package and `go build ./...` passed.
- Changed-file Go lint, `gofmt`, `git diff --check`, specification validation, and specification lint passed.

## Risks

- Previously completed turns that lack `codex_native_turn_id` cannot be forked. A later native turn can capture the required ID.
- Live Codex provider acceptance remains untested and is the closure gate for the broader [native Codex plan](../../codex-app-server/plan.md). This repair is otherwise complete against repository-backed regressions and a stubbed provider boundary.
