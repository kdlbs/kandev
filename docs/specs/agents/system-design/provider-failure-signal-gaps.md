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

- `routingerr.ClassifyAgentNotice` classifies only a rule that matches at the
  start of the assistant text (optionally after an `...Error:` label), using
  the agent's provider rules and the provider-neutral rules with the same
  phase gate as `Classify`.
- `provider.quota_notice.v1` (high confidence) matches the full opening of the
  relative quota notice; `provider.quota_notice_prose.v1` (medium) is the
  prose form and never settles a prompt by itself. The relative duration is
  parsed by `parseRelativeQuotaResetAt` in `inferTextResetHint`.
- The ACP adapter (`observeUsageLimitNotice`) buffers the first 1 KiB of the
  turn's assistant text. Only `provider.quota_notice.v1` is acted on; other
  notices keep the existing Codex and OpenCode paths. A recognized notice
  marks its chunks as provider diagnostic evidence. A complete notice is queued on the turn's provider
  error channel. A notice still waiting for its duration is held, and
  `quotaNoticeOnNormalPromptReturn` settles a normal return from it.
  Text after a delivered notice clears the completed notice.
- Turn hand-off, ownership invalidation, and user cancellation close the
  correlation for that turn or session.
- The orchestrator (`extendProviderQuotaDiagnostic`) appends later fragments
  to the recorded diagnostic while the joined text still classifies as the
  notice. A terminal message carrying more than the whole notice keeps the
  output fence.

## OpenCode reset units

`openCodeResetPattern` in the ACP OpenCode stderr adapter accepts an optional
seconds group and a separator of spaces, an optional comma, and an optional
`and` between units. `openCodeResetAt` sums all units; a zero total gives no
reset.
