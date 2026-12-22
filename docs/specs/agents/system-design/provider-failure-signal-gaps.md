---
status: current
system: agents
requirements:
  - REQ-AGENTS-PROVIDER-FAILURE-SIGNALS-001
  - REQ-AGENTS-PROVIDER-FAILURE-SIGNALS-002
created: 2026-12-03
updated: 2026-12-03
owners:
  - kandev
---

# Provider Failure Signal Gaps System Design

## Purpose and boundaries

This design covers two places where a provider failure was visible in the
stream but did not reach routing: a quota notice ending a normally returned
ACP prompt, and OpenCode relative reset durations. It adds no setting and does
not change routing policy.

## Requirement mapping

| Requirement | Design section |
| --- | --- |
| `REQ-AGENTS-PROVIDER-FAILURE-SIGNALS-001` | [Agent quota notice](#agent-quota-notice) |
| `REQ-AGENTS-PROVIDER-FAILURE-SIGNALS-002` | [OpenCode reset units](#opencode-reset-units) |

## Agent quota notice

`routingerr` recognizes the complete `provider.quota_notice.v1` signature and
parses its relative reset. Its grammar includes the notice without final
punctuation, which is also the form the diagnostic sanitizer produces.

The ACP adapter owns a buffer of at most 1 KiB for a possible opening notice.
The buffer keeps the prompt and message identity and the time of the first
fragment. The adapter sends the buffered text as ordinary output when the
prefix stops matching or the next event breaks the notice. This includes
multimodal output and tool updates. Handoff, an abandoned RPC, or cancellation
prevents text from becoming terminal evidence when prompt ownership is uncertain.

After `end_turn` and the notification drain, the adapter marks a whole notice
as one diagnostic message and emits the quota error on the same ordered
stream. It returns `ReportedPromptFailure` so agentctl records the failed
submission and uses the error it already received from the adapter. The
structured stderr and prompt-error paths retain their existing settlement
signals. The per-chunk diagnostic path reserves the relative notice for the
turn-level decision, including for Codex generic prompt errors.

Lifecycle and the orchestrator use the existing diagnostic correlation and
prompt evidence snapshot. The error carries the sanitized notice and its
observation time. The shared classifier derives the reset from these fields
and marks it as inferred so that the resource circuit applies its existing
limit. Earlier output or effects still prevent automatic replay.

The [platform recovery contract](../../platform/requirements/provider-error-recovery.md)
defines the pre-result evidence gate.

## OpenCode reset units

`openCodeResetPattern` in the ACP OpenCode stderr adapter accepts an optional
seconds group and a separator of spaces, an optional comma, and an optional
`and` between units. `openCodeResetAt` sums all units; a zero total gives no
reset.
