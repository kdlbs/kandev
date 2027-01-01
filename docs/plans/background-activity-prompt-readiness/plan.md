---
created: 2026-12-30
status: done
requirements:
  - REQ-PLATFORM-PROMPT-COMPLETION-OWNERSHIP-001
system_design:
  - ../../specs/platform/system-design/prompt-completion-ownership.md
legacy_specs: []
---

# Keep an idle agent ready while background work runs

## Overview

A user messages a session whose main agent is idle while a subagent works. The
message waits 30 seconds, then Kandev force-stops and resumes the agent. The restart
also ends the subagent.

[AC-PLATFORM-PROMPT-COMPLETION-OWNERSHIP-001.13](../../specs/platform/requirements/prompt-completion-ownership.md)
defines the behavior. The
[design](../../specs/platform/system-design/prompt-completion-ownership.md#background-activity-and-readiness)
defines the rule.

## Root cause

`recordActivityState` in the lifecycle manager moves a READY execution to RUNNING for
any non-terminal turn content. It does not check who produced the content. Only a main-agent
completion restores READY, so the execution stays RUNNING while the session shows
`WAITING_FOR_INPUT`. `waitForAgentPromptReady` then times out and
`reapPromptUnreadyExecution` stops the process.

## Evidence

- Live session, Claude over ACP v2: the main turn completed at 14:06:44. The first
  subagent message moved the execution to RUNNING at 14:07:03. A prompt at 14:15:20 timed
  out at 14:15:50 and the agent was resumed.
- A temporary lifecycle test moved a READY execution to RUNNING for child text, child
  reasoning, a child tool call, a card or shell update, and marked and unmarked
  permission requests.
- Recorded Claude ACP v1 traffic contains message chunks with
  `_meta.claudeCode.parentToolUseId`. The ACP v1 adapter drops that parent.

## Technical approach

1. Restrict the READY to RUNNING transition to content that starts a main-agent turn.
   This shared rule covers every provider.
2. Close the ACP v1 attribution gap, and stop child events from postponing the idle
   completion of a main-agent turn.
3. Child text now appears in the subagent card, so its header must count tool calls
   only, as AC-UI-SUBAGENT-OBSERVABILITY-001.7 requires. The timeline summary reports
   `tool_count` beside `count`.

## Provider compatibility

| Provider and transport | Background identity | Covered by | Evidence |
| --- | --- | --- | --- |
| Any provider, ACP v2 | Parent on child content; subagent card payload; settled tool origin for terminals | Task 01 | Live Claude session; source |
| Codex app-server | Parent on child content | Task 01 | Source |
| Claude, ACP v1 | Parent on tools and their permissions; parent metadata on text | Tasks 01 and 02 | Recorded traffic |
| Codex, Copilot, Cursor, OpenCode, ACP v1 | Parent on attributed child tools; OpenCode child text uses a separate output event | Tasks 01 and 02 | Source; live providers unverified |
| Any provider sending unmarked child text or tool calls | None | Not covered | Treated as main-agent content; ACP v1 idle completion still restores READY |

## Work orders

- [x] [Task 01: Ignore background activity for readiness](task-01-readiness-rule.md)
- [x] [Task 02: Attribute ACP v1 child content](task-02-acp-v1-attribution.md)

Task 02 depends on Task 01.

## Verification

Each work order lists its focused commands. Broad suites and Go lint run in CI. The
`streaming-subagent` mock scenario drives one desktop and one phone browser test that
message a session while its subagent keeps streaming text. On the unfixed backend the
desktop test gets no reply within 15 seconds.

## Risks

- The settled origin check needs the stored tool message. Without it, an update for a
  background terminal that carries no background marker can still start a turn. No retained
  log shows this.
- Attributed ACP v1 child text moves from the main transcript to the subagent card, which
  matches ACP v2 and existing child tools.

## Out of scope

The 30 second readiness timeout, the restart recovery path, wakeup hold classification,
prompt queue policy, other UI, and persisted data.
