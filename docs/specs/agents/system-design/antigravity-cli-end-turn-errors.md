---
status: draft
system: agents
updated: 2026-12-23
requirements:
  - REQ-AGENTS-ANTIGRAVITY-CLI-OUTCOME-001
---

# Antigravity CLI End-Turn Error System Design

## Purpose and boundaries

The ACP adapter owns turn outcomes. This design covers how a local CLI turn
that ends with `end_turn` is checked against the CLI store. It reuses the
standalone outcome reader from the [Antigravity design](antigravity-acp-agent.md#errors-hidden-behind-end_turn)
and does not change routing, circuits or the standalone rules.

## Requirement mapping

| Requirement | Design sections |
| --- | --- |
| `REQ-AGENTS-ANTIGRAVITY-CLI-OUTCOME-001` | [Store](#store), [Outcome](#outcome), [Record parsing](#record-parsing) |

## Store

agy 1.6.3 keeps `~/.gemini/antigravity-cli/conversations/<native-session-id>.db`.
It has the standalone `steps` columns, `idx`, `step_type` and `step_payload`,
and error step type 17. `antigravityJournalBase` picks the root by runtime.
The same containment, identity, WAL and payload bounds apply.

## Outcome

`captureAntigravityOutcomeBoundary` records the high-water index for both
runtimes. After `end_turn`, `checkAntigravityOutcome` reads the newest error
step after the boundary. Only the CLI query requires `idx = (SELECT MAX(idx)
FROM steps)` in the same SQLite snapshot. Two rules
differ from standalone:

- The error step counts only when it is the turn's last step. The CLI retries
  some provider errors itself, and a recovered error is followed by more steps.
- An unverifiable CLI store returns no reason, so the ACP success stands.

The standalone 1.4.5 refusal mapping stays standalone only. A wire prompt
error still returns before the outcome check, so it wins for both runtimes.

The ACP quota notice buffer holds a possible CLI warning from one assistant
message until the prompt returns. Only a matching native quota failure for
that turn confirms the complete warning. The adapter then sends the normalized
error text as a diagnostic chunk before the error event. The orchestrator can
match the code and text in either delivery order. Without confirmation, the
adapter sends the original text as output. Other output and tool effects
still prevent automatic replay. No routing rule changes.

## Record parsing

The CLI error payload is a protobuf record, not the Go harness line. Its
printable fields hold `RESOURCE_EXHAUSTED (code 429): <message>` and the Google
API error JSON with `"reason": "QUOTA_EXHAUSTED"`. A length byte can sit
directly before a token, so the status pattern names the canonical gRPC codes
instead of using a word boundary. The parser reads the protobuf field length
so that punctuation in a model name cannot truncate the message. A Go harness
line takes priority over CLI status, JSON `reason` and `quotaResetDelay`.
The result feeds the existing `ClassifyAntigravity`.

## Verification

See the [work order](../../../plans/antigravity-cli-end-turn-errors/task-01-cli-error-steps.md).
