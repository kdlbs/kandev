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
step after the boundary and, for the CLI only, the highest index. Two rules
differ from standalone:

- The error step counts only when it is the turn's last step. The CLI retries
  some provider errors itself, and a recovered error is followed by more steps.
- An unverifiable CLI store returns no reason, so the ACP success stands.

The standalone 1.4.5 refusal mapping stays standalone only. A wire prompt
error still returns before the outcome check, so it wins for both runtimes.

## Record parsing

The CLI error payload is a protobuf record, not the Go harness line. Its
printable fields hold `RESOURCE_EXHAUSTED (code 429): <message>` and the Google
API error JSON with `"reason": "QUOTA_EXHAUSTED"`. A length byte can sit
directly before a token, so the status pattern names the canonical gRPC codes
instead of using a word boundary, and the message keeps the text up to its last
sentence terminator. JSON `reason` and `quotaResetDelay` fill fields the
harness forms left empty. The result feeds the existing `ClassifyAntigravity`.

## Verification

See the [work order](../../../plans/antigravity-cli-end-turn-errors/task-01-cli-error-steps.md).
