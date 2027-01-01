---
id: "01-fix-native-identity-checks"
title: "Fix native Codex identity checks"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-CODEX-NATIVE-004
acceptance_criteria:
  - AC-AGENTS-CODEX-NATIVE-004.1
  - AC-AGENTS-CODEX-NATIVE-004.4
system_design:
  - ../../specs/agents/system-design/codex-app-server.md
---

# Task 01 — Fix native Codex identity checks

## Summary

Use the saved registry slug for fork admission and native turn-ID capture.
The scope covers the two orchestrator predicates and their regression tests.

## Implementation

1. Put a UUID in `agent_id` in the common fork fixture, the Office-source fixture, and the turn-ID fixture. Add `agent_name: codex-app-server` to each.
2. Add a Codex ACP case to the existing fork and turn-ID tests. Use the same prerequisites and set the snapshot's `agent_name` to `codex-acp`.
3. Run the focused Go tests before changing the predicates. Expect `ErrCodexForkUnsupported` and the missing turn ID in the native cases.
4. Use `models.StringFromAny` on the snapshot's `agent_name` in `newCodexForkOperation` and `persistNativeCodexTurnID`.
5. Persist `agent_type: codex-app-server` in the same turn metadata patch as `codex_native_turn_id`, so a native completion without usage remains forkable.
6. Add a repository-backed regression that starts a native turn, completes it without usage, forks through it, and asserts the provider turn ID and same-task destination.
7. Run the focused tests again. Record the results in this work order and its plan.

## Acceptance

- A native turn-start event writes its provider ID and `agent_type` onto the active Kandev turn. The same event shape for Codex ACP leaves that metadata absent.
- An eligible native source produces one same-task destination with the expected lineage. A repeated request returns the same session and uses one provider call.
- The fork returns `ErrCodexForkUnsupported` for a Codex ACP source before it writes a request marker or creates a destination.

## Verification

Run the Go command for the failing regression before the source edit. Run all commands from the repository root after implementation.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -v ./internal/orchestrator -run '^Test(ForkOwnershipAndIdempotency|ForkConversation.*|PersistNativeCodexTurnID.*)$')
bash scripts/lint-go-changed \
  apps/backend/internal/orchestrator/conversation_fork.go \
  apps/backend/internal/orchestrator/conversation_fork_test.go \
  apps/backend/internal/orchestrator/event_handlers_streaming.go \
  apps/backend/internal/orchestrator/event_handlers_streaming_test.go \
  apps/backend/internal/orchestrator/event_handlers_streaming_codex_turn_test.go
git diff --check
```

## Files

- [Fork admission](../../../apps/backend/internal/orchestrator/conversation_fork.go)
- [Fork integration tests](../../../apps/backend/internal/orchestrator/conversation_fork_test.go)
- [Native turn-ID capture](../../../apps/backend/internal/orchestrator/event_handlers_streaming.go)
- [Native turn-ID and no-usage fork regression tests](../../../apps/backend/internal/orchestrator/event_handlers_streaming_codex_turn_test.go)
- [Turn-ID integration test](../../../apps/backend/internal/orchestrator/event_handlers_streaming_test.go)

## Inputs

Use the executor's [`resolveAgentProfileSnapshot`](../../../apps/backend/internal/orchestrator/executor/executor_execute.go) as the fixture shape.
Follow the [Codex fork requirement](../../specs/agents/requirements/codex-app-server.md#req-agents-codex-native-004-conversation-forks) and [fork design](../../specs/agents/system-design/codex-app-server.md#forks).

## Execution order

This work order has no dependencies. Run its steps sequentially.

## Risks

The fork requires a stored provider turn ID. For an older session with missing IDs, a later native turn can supply an eligible turn.

## Results

Implemented on 2026-12-01.

- Fixtures now mirror `resolveAgentProfileSnapshot`: a valid UUID in `agent_id` and the registry slug in `agent_name`.
- The Codex ACP turn-ID case and no-usage fork regression live in `event_handlers_streaming_codex_turn_test.go` because the existing streaming test file already exceeds the 800-line file limit.
- Before the source edit, the focused suite failed with `ErrCodexForkUnsupported` and an absent native turn ID in the native cases.
- The no-usage fork regression failed with `ErrCodexForkActive` before `agent_type` was added to the native turn patch, then passed.
- `cd apps/backend && go test -trimpath -tags fts5 -count=1 -v ./internal/orchestrator -run '^Test(ForkOwnershipAndIdempotency|ForkConversation.*|PersistNativeCodexTurnID.*)$'` passed all focused cases, including `TestForkConversationUsesNativeTurnCapturedWithoutUsage`.
- `cd apps/backend && go test -trimpath -tags fts5 -count=1 ./internal/orchestrator` passed.
- `cd apps/backend && go build -trimpath ./...` passed.
- Changed-file Go lint reported `0 issues`; `gofmt` and `git diff --check` passed.
- `python3 scripts/list-docs.py validate` and `python3 scripts/lint-spec-files.py --all` passed.
