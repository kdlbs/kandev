---
created: 2026-12-23
status: implemented
requirements:
  - REQ-AGENTS-ANTIGRAVITY-CLI-OUTCOME-001
system_design:
  - ../../specs/agents/system-design/antigravity-cli-end-turn-errors.md
legacy_specs: []
---

# Antigravity CLI errors behind end_turn

## Overview

[Issue #6135](https://github.com/kdlbs/kandev/issues/6135) violates
[AC-AGENTS-ANTIGRAVITY-ACP-013.2](../../specs/agents/requirements/antigravity-acp-agent.md)
for local CLI ACP; [REQ-AGENTS-ANTIGRAVITY-CLI-OUTCOME-001](../../specs/agents/requirements/antigravity-cli-end-turn-errors.md)
extends it. agy 1.6.3 reports an exhausted quota as one assistant
message, `⚠ Your usage limit has been reached. Contact your administrator to
enable overages.`, followed by `end_turn`. The outcome reader was scoped to the
standalone runtime, so the CLI turn completed as a success, no provider error
reached routing, and a dynamic profile never advanced to its next candidate.

## Evidence

Observed on a self-hosted v0.108.0 install with agy 1.6.3:

| Source | Observation |
| --- | --- |
| agentctl log | `prompt completed`, `stop_reason: end_turn`, `message_length: 0` |
| Session metadata | `last_agent_error` null, route generation 1 |
| `agy -p` on the same account | `RESOURCE_EXHAUSTED (code 429)`, reason `QUOTA_EXHAUSTED` |
| CLI native store | `steps` table with `idx`, `step_type`, `step_payload`; the failed turn's step 1 has type 17 |

The type 17 payload is a protobuf record. Its printable fields hold the
`STATUS (code NNN): message` line and the Google API error JSON. The existing
parser matched neither, because the record has no Go harness line and a length
byte can sit directly before the status token.

## Technical approach

- Add `AntigravityCLIConfigRelDir` and resolve the journal root by runtime.
- Capture the outcome boundary for both runtimes. For the CLI, report only an
  error step that is the turn's last step, and ignore unverifiable journals.
  Standalone behavior, including the 1.4.5 refusal mapping, is unchanged.
- Teach `ParseAntigravityNativeErrorPayload` the CLI status line, the JSON
  `reason`, and the JSON `quotaResetDelay`. The Go harness line keeps priority.

## Compatibility

| Runtime / transport | Native identity | Outcome | Missing or unreadable store | Evidence |
| --- | --- | --- | --- | --- |
| agy 1.6.3 / ACP | CLI session ID, one SQLite file | Only a new last-step error overrides `end_turn`. A matching warning is diagnostic. | Keep wire result | CLI adapter fixtures, copied journal for parsing only |
| Standalone 1.4.5 / ACP | Standalone session ID, one SQLite file | Any new error counts. Refusal maps to quota. | Missing root keeps wire result; unverifiable journal withholds success | Existing standalone adapter fixtures |

## Tests

`TestAntigravityNativeErrorPayloadCLIRecord` covers both CLI record shapes.
`TestAntigravityCLIQuotaWarning` covers a split warning and a terminal quota step.
`TestAntigravityCLIEndTurnOutcome` covers a recovered
step, a stale step, a missing store and an unverifiable journal. The existing
`TestAntigravityCLIPromptUsesWireOutcome` still proves that a wire error wins.

## Work orders

- [x] [Task 01: Read CLI error steps behind end_turn](task-01-cli-error-steps.md)

## Verification results

Focused acpcompat, ACP adapter and routingerr packages pass. Without the fix,
the new parser cases and the terminal-step adapter case fail. A disposable test
read a real agy 1.6.3 journal holding one quota error step through the patched
reader and classified it as `quota_limited`. This was not a live failover test.
The correction also passed focused race checks for the adapter, parser,
routing classifier and orchestrator. See the work order for commands.

## Risks

The CLI store is a private vendor format. A schema change disables the CLI
check silently and leaves the previous wire-only behavior.
