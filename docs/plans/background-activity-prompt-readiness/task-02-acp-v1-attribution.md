---
id: "02-acp-v1-attribution"
specification_version: 1
title: "Attribute ACP v1 child content"
status: done
wave: 2
depends_on:
  - "01-readiness-rule"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-PROMPT-COMPLETION-OWNERSHIP-001
acceptance_criteria:
  - AC-PLATFORM-PROMPT-COMPLETION-OWNERSHIP-001.13
system_design:
  - ../../specs/platform/system-design/prompt-completion-ownership.md
---

# Task 02: Attribute ACP v1 child content

## Summary

Carry the parent of ACP v1 subagent text to the shared readiness rule, and let a
main-agent turn finish while its subagents keep working.

## In scope

1. Set `ParentToolCallID` on message and thought chunks with the existing
   `parentToolUseID` helper.
2. Give child chunks without a provider message ID a synthetic ID separate from the main
   agent's, stable for one parent within the turn.
3. Once the main agent has been active, keep a pending idle completion on its original
   deadline when a child event arrives. Child-only activity still extends its own window.
   A stopped timer or a finalizer created only to hold a message ID is not pending.
4. Carry the recorded tool parent on permission requests in `PermissionParentToolCallID`.
   Do not mark them background or set `ParentToolCallID`, which would hide them in a held
   session.

## Out of scope

ACP v2, Codex app-server, permission policy, and guessing the owner of unmarked
content.

## Acceptance

- A chunk with parent metadata reaches lifecycle with that parent and its own message ID.
- Continuous child activity does not delay the idle completion of a main-agent turn.
- Child-only activity produces one completion, after it stops.
- A permission for a child tool carries its parent, and a held session treats it as before.
- Unmarked chunks and foreground tool tracking keep their existing behavior.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agent/runtime/lifecycle/manager_events.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_async_complete.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_updates.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/async_complete_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_child_chunks_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_permissions.go",
    "apps/backend/internal/agentctl/server/process/manager.go",
    "apps/backend/internal/agentctl/types/streams/agent.go",
    "apps/backend/internal/agentctl/types/types.go"
  ],
  "scenarios": [
    {
      "id": "child-chunk-identity",
      "owner": "02-acp-v1-attribution",
      "ac": ["AC-PLATFORM-PROMPT-COMPLETION-OWNERSHIP-001.13"],
      "setup": "Use recorded-shape Claude message and thought chunks with and without parent metadata.",
      "action": "Interleave main and child chunks outside a prompt.",
      "expected": "Child events carry the parent and a separate stable message ID. Main events are unchanged.",
      "check": "TestHandleACPUpdate_ChildChunksKeepParentAndMessageScope.",
      "surfaces": []
    },
    {
      "id": "main-turn-completes",
      "owner": "02-acp-v1-attribution",
      "ac": ["AC-PLATFORM-PROMPT-COMPLETION-OWNERSHIP-001.13"],
      "setup": "Start a main-agent turn outside a prompt with a short idle window.",
      "action": "Send child events more often than the idle window, with and without main activity, and reclassify an active foreground tool as a child.",
      "expected": "The main turn completes once at its own deadline. Child-only activity completes once after it stops. A foreground tool still holds the turn open, and a reclassified tool does not.",
      "check": "TestAsyncTurnComplete_ChildActivityDoesNotPostponeIdle and the existing async completion tests.",
      "surfaces": []
    }
  ]
}
```

## Verification

```bash
(cd apps/backend && go test -trimpath -race ./internal/agentctl/server/adapter/transport/acp -run 'Async|Subagent|Child|Monitor|Wakeup|Permission' -count=1)
(cd apps/backend && go test -trimpath ./internal/agentctl/server/process -run 'Permission' -count=1)
(cd apps/backend && go test -trimpath ./internal/agentctl/server/adapter/transport/acp -count=1)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

The files listed as scenario inputs, except `manager_events.go`, which Task 01 owns.

## Dependencies

Task 01 makes attributed child content neutral for readiness.

## Risks

Attributed text no longer counts as the main agent's reply. Check that the final reply
and provider diagnostic paths still use main-agent text.

## Parallelism

sequential

## Inputs

Read the linked design section, `adapter_async_complete.go`, and `parentToolUseID` in
`subagent.go`.

## Results

```json
[
  {
    "id": "child-chunk-identity",
    "attempt": 1,
    "revision": "d4e3867497 with working tree inputs",
    "digest": "b8e7370e7903943892f31640032b55285acfb46b98320faa70b3ff783f38f32f",
    "observed": "Child chunks kept their parent and a separate stable message ID.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/background-readiness/acp-race.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/background-readiness/acp-race.log": "226a906d73c89258ffd8477fdcb70eba1e616d49f65cc2e4cf116540c4632a95"
    }
  },
  {
    "id": "main-turn-completes",
    "attempt": 1,
    "revision": "d4e3867497 with working tree inputs",
    "digest": "b8e7370e7903943892f31640032b55285acfb46b98320faa70b3ff783f38f32f",
    "observed": "Main turns completed at their own deadline and child-only activity completed once.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/background-readiness/acp-race.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/background-readiness/acp-race.log": "226a906d73c89258ffd8477fdcb70eba1e616d49f65cc2e4cf116540c4632a95"
    }
  }
]
```
