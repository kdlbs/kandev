---
id: "02-claude-suggestions"
specification_version: 1
title: "Recognize Claude suggestions by identity, not version"
status: done
wave: 2
depends_on:
  - ../managed-runtime-pin-qualification/task-01-codex-evidence-gate.md
  - ../managed-runtime-pin-qualification/task-02-claude-pin-tests.md
  - ../managed-runtime-pin-qualification/task-03-windows-tests.md
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-NATIVE-SUGGEST-001
acceptance_criteria:
  - AC-AGENTS-NATIVE-SUGGEST-001.1
  - AC-AGENTS-NATIVE-SUGGEST-001.2
  - AC-AGENTS-NATIVE-SUGGEST-001.3
  - AC-AGENTS-NATIVE-SUGGEST-001.4
system_design:
  - ../../specs/agents/system-design/native-prompt-suggestion-capability.md
---

# Task 02: Recognize Claude suggestions by identity, not version

## Summary

Without a declaration, suggestions are limited to bridges 0.81.2 and 0.100.0, so the pinned bridge has them off. Its published source still supports the same contract.

## In scope

- Remove the version set and the version argument from the fallback rule.
- Keep the explicit declaration first. Explicit true wins for any identity, and false or malformed values deny without fallback.
- Replace the version-only test rows with one unlisted-version case for the official identity. Keep the custom explicit-true, denied, malformed and incomplete-metadata cases.
- Remove the two bridge versions from the Prompt suggestions section of the public docs.

## Out of scope

- The newer ACP `session.promptSuggestions` capability. The Go SDK has no support for it yet.

## Acceptance

- With no declaration, the official identity with complete metadata qualifies at any version, and other identities do not.
- An explicit declaration decides support for every identity, including custom bridges.

## Scenarios

```json
{
 "version": 1,
 "inputs": [
  "docs/public/developer-tools.md",
  "apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_claude_prompt_suggestions.go",
  "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter.go",
  "apps/backend/internal/agentctl/server/adapter/transport/acp/prompt_suggestion_test.go"
 ],
 "scenarios": [
  {
   "id": "suggestion-identity",
   "ac": [
    "AC-AGENTS-NATIVE-SUGGEST-001.1",
    "AC-AGENTS-NATIVE-SUGGEST-001.2",
    "AC-AGENTS-NATIVE-SUGGEST-001.3",
    "AC-AGENTS-NATIVE-SUGGEST-001.4"
   ],
   "setup": "Initialize responses with varied declaration, identity, metadata and version",
   "action": "Evaluate support",
   "expected": "Results match the design's evidence table, and version has no effect",
   "check": "Prompt suggestion tests in transport/acp",
   "owner": "02-claude-suggestions",
   "surfaces": []
  }
 ]
}
```

## Verification

```bash
(cd apps/backend && go test -trimpath -tags fts5 -count=1 ./internal/agentctl/server/adapter/transport/acp)
```

## Files likely touched

- `docs/public/developer-tools.md`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_claude_prompt_suggestions.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/prompt_suggestion_test.go`

## Dependencies

All work orders in the [first package](../managed-runtime-pin-qualification/plan.md), so this work starts from a repaired main.

## Risks

- Suggestions start working for users who enabled the setting. Each one costs an extra model request per turn.

## Parallelism

`sequential`

## Results

```json
[
 {
  "id": "suggestion-identity",
  "attempt": 1,
  "revision": "a0c6f95d78",
  "digest": "b3230b1c0f2fb4ce0ac6a26b47ffd3bc7f0c3f547f3bfa7cac8039eea3cdb0d8",
  "observed": "Prompt suggestion tests pass; support no longer reads the bridge version",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/provider-release-gates/suggest.log"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/provider-release-gates/suggest.log": "1b2647b60aeb3c18111c8739aeb817f288fdec8f8b679d5e4ff3371f59125dbe"
  },
  "verdict": "pass"
 }
]
```
