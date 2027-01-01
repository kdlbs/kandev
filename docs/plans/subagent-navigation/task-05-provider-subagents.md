---
id: "05-provider-subagents"
specification_version: 1
title: "Grok and Antigravity subagents"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-SUBAGENT-NAVIGATION-005
acceptance_criteria:
  - AC-AGENTS-SUBAGENT-NAVIGATION-005.1
  - AC-AGENTS-SUBAGENT-NAVIGATION-005.2
  - AC-AGENTS-SUBAGENT-NAVIGATION-005.3
  - AC-AGENTS-SUBAGENT-NAVIGATION-005.5
system_design:
  - ../../specs/agents/system-design/subagent-navigation.md
---

# Task 05: Grok and Antigravity subagents

## Summary

Map the captured Grok and Antigravity subagent frames to Kandev's existing
subagent events. This also stops Grok child text from entering the main chat.

## In scope

- Grok launch, child binding, routing, detached launches and outcomes.
- Antigravity detached launches.
- Replay tests on the sanitized captures.

## Out of scope

- The standard ACP v1 `subagent_update`, which no unmapped provider sends.
- Changes to Claude, Codex, OpenCode, Cursor, Copilot or Auggie.
- Grok actions on a child, such as resume.

## Acceptance

- No child frame reaches the main conversation.
- A background launch is never reported as finished work.

## Scenarios

```json
{
 "version": 1,
 "inputs": [
  "apps/backend/internal/agentctl/server/adapter/transport/acp/grok_child.go",
  "apps/backend/internal/agentctl/server/adapter/transport/acp/grok_child_test.go",
  "apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_grok.go",
  "apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_antigravity.go",
  "apps/backend/internal/agentctl/server/adapter/transport/acp/dialect.go",
  "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter.go",
  "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_updates.go",
  "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_tools.go",
  "apps/backend/internal/agentctl/server/adapter/transport/acp/normalize.go",
  "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt_suggestion.go",
  "apps/backend/internal/agentctl/server/adapter/transport/acp/opencode_plugin_claims.go",
  "apps/backend/internal/agentctl/server/adapter/transport/compatibility/testdata/approved.json",
  "apps/backend/internal/agentctl/server/adapter/transport/acp/antigravity_subagent_test.go",
  "apps/backend/internal/agentctl/server/adapter/transport/acp/testdata/grok-subagents-foreground.jsonl",
  "apps/backend/internal/agentctl/server/adapter/transport/acp/testdata/grok-subagents-background.jsonl",
  "apps/backend/internal/agentctl/server/adapter/transport/acp/testdata/antigravity-subagents.jsonl",
  "apps/backend/internal/agentctl/server/adapter/transport/acp/subagent_failure_test.go",
  "apps/backend/internal/agentctl/server/adapter/transport/acp/grok_child_frames.go"
 ],
 "scenarios": [
  {
   "id": "grok-replay",
   "ac": [
    "AC-AGENTS-SUBAGENT-NAVIGATION-005.1",
    "AC-AGENTS-SUBAGENT-NAVIGATION-005.3",
    "AC-AGENTS-SUBAGENT-NAVIGATION-005.5"
   ],
   "owner": "05-provider-subagents",
   "setup": "captured foreground and background Grok frames, plus reordered, unknown-child and replayed variants",
   "action": "feed the frames through the adapter",
   "expected": "one card per agent, child text and tools only under it, correct outcome for both launch kinds, and no root text from any child",
   "check": "TestGrokSubagent in the acp package",
   "surfaces": [],
   "risk": "high",
   "cadence": "early"
  },
  {
   "id": "antigravity-replay",
   "ac": [
    "AC-AGENTS-SUBAGENT-NAVIGATION-005.1",
    "AC-AGENTS-SUBAGENT-NAVIGATION-005.2",
    "AC-AGENTS-SUBAGENT-NAVIGATION-005.3"
   ],
   "owner": "05-provider-subagents",
   "setup": "captured Antigravity frames",
   "action": "feed the frames through the adapter",
   "expected": "two agents with role, type and prompt, each marked as a detached launch without a result",
   "check": "TestAntigravitySubagent in the acp package",
   "surfaces": []
  }
 ]
}
```

## Verification

```bash
(cd apps/backend && unset "${!KANDEV_FEATURES_@}" && go test -trimpath ./internal/agentctl/server/adapter/transport/acp ./internal/agentctl/server/adapter/transport/compatibility)
```

## Files likely touched

- `apps/backend/internal/agentctl/server/adapter/transport/acp/grok_child.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/grok_child_test.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_grok.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_antigravity.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/dialect.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_updates.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_tools.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/normalize.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt_suggestion.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/opencode_plugin_claims.go`
- `apps/backend/internal/agentctl/server/adapter/transport/compatibility/testdata/approved.json`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/antigravity_subagent_test.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/testdata/grok-subagents-foreground.jsonl`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/testdata/grok-subagents-background.jsonl`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/testdata/antigravity-subagents.jsonl`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/subagent_failure_test.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/grok_child_frames.go`

## Dependencies

None.

## Risks

- Most likely consequential failure: dropping root updates while filtering child
  sessions during load, resume or session replacement. Cover each with a test.
- Tool call IDs from Grok contain a newline. Keep them byte-for-byte.

## Parallelism

`parallel-safe` with 01

## Inputs

- [Requirements](../../specs/agents/requirements/subagent-navigation.md)
- [System design](../../specs/agents/system-design/subagent-navigation.md)

## Results

```json
[
  {
    "id": "grok-replay",
    "attempt": 1,
    "revision": "acd8e0c84b3be91f868562d8ef7cc538a88ccfef + working tree",
    "digest": "25b5c12295a97f7ee0c9760966c03cfcedb15723ddea497f5487c523e327bde8",
    "observed": "Grok capture replays passed. Each agent has one card, child text stays out of the root transcript, and both launch kinds report the right outcome.",
    "evidence": [
      ".kandev/proof/subnav-go-providers.txt"
    ],
    "sha256": {
      ".kandev/proof/subnav-go-providers.txt": "a0c3b57616288d7e1b49479d54e1dd6d14e1385db4f8bbc1ba13a4deb86b017e"
    },
    "verdict": "pass"
  },
  {
    "id": "antigravity-replay",
    "attempt": 1,
    "revision": "acd8e0c84b3be91f868562d8ef7cc538a88ccfef + working tree",
    "digest": "25b5c12295a97f7ee0c9760966c03cfcedb15723ddea497f5487c523e327bde8",
    "observed": "Antigravity capture replays passed. Two detached agents keep role, type and prompt without a reported result.",
    "evidence": [
      ".kandev/proof/subnav-go-providers.txt"
    ],
    "sha256": {
      ".kandev/proof/subnav-go-providers.txt": "a0c3b57616288d7e1b49479d54e1dd6d14e1385db4f8bbc1ba13a4deb86b017e"
    },
    "verdict": "pass"
  }
]
```
