---
status: current
system: agents
requirements:
  - REQ-AGENTS-COPILOT-BACKGROUND-SHELLS-001
  - REQ-AGENTS-BACKGROUND-WORK-002
---

# Copilot background shells

## Ownership and scope

Agents owns provider workload identity. This design extends the
[shared background-work design](background-work.md). Persistence, counts and the
desktop and phone views consume the existing normalized observations.

| Requirement | Design boundary |
| --- | --- |
| REQ-AGENTS-COPILOT-BACKGROUND-SHELLS-001 | Launch recognition, exact settlement, open prompt ownership |
| REQ-AGENTS-BACKGROUND-WORK-002 | Per-session identity and safe transition settlement |

## Observed provider behavior

Local Copilot CLI 1.0.129 ACP frames report every shell result as a `completed`
tool call. `rawOutput.structuredContent.shellId` names the shell in all cases, so
its presence does not prove that the shell is still running. The last line of
`rawOutput.content` carries the state:

| Tool | Final line | Meaning |
| --- | --- | --- |
| `bash`, `read_bash` | `<command with shellId: ID is still running after N seconds. ...>` | Running |
| `bash` with `mode: async` | `<command started in background with shellId: ID>` | Running |
| `bash`, `read_bash` | `<shellId: ID completed with exit code N>` | Ended with exit code |
| `stop_bash` | `<command with id: ID stopped>` | Stopped |

Copilot can end its response and keep the ACP prompt open while a shell runs. It
continues in the same prompt after the shell ends. Local sessions show this wait
lasting from seconds to 71 minutes. Kandev therefore must not treat a final
message or silence as turn completion.

## Recognition

Keep parsing in a Copilot dialect helper. Accept a state only when the final
line matches one complete form and its ID equals `structuredContent.shellId`.
Earlier output is never searched. Any other shape keeps existing behavior.

`trackCopilotShellLocked` confirms a launch only for a shell-execution payload with
a command and a running result. It stamps verified detached shell identity with
inspection-only capabilities. The launch tool-call ID is the workload identity,
because a shell ID can repeat after a native restart. Replayed history is ignored:
it does not prove that a shell still runs.

This does not use the shared `backgroundlaunch` registry. That seam only classifies
one call, while a Copilot shell settles through a later call and needs session state.

## Settlement

The adapter keeps a map from native session ID and shell ID to the launch
tool-call ID. The map is separate from `activeToolCalls`, so prompt-end cleanup
does not cancel a running shell. Failed `session/new`, `session/load`, or
`session/resume` operations preserve correlations for the still-bound session.
A successful native-generation transition clears old correlations. This lets a
delayed shell result settle after a failed transition while preventing the same
shell ID from another native session from settling it.

A matching ended or stopped result removes the entry. The adapter then emits
one tool update for the launch call with an ended workload. Verified Claude
shells use the same path, so stored rows and turn accounting settle together.
Unknown IDs and repeated results do nothing. Existing process-end settlement
covers shells with no later result.

Exit code zero is completed and nonzero is failed. A stopped shell has no exit
code and is interrupted. When an exit code is reported, copy it onto the
launch's normalized shell output as well as its background-work observation.
This keeps the existing chat card and Background history consistent.

## Limits

ACP exposes no operation to stop one Copilot shell. The shell has no Stop control,
and **Cancel turn** remains the way to end the turn. Cancellation does not prove
that the shell stopped: in one local session a hung shell was still running 36
minutes after its turn was cancelled. The workload therefore stays running until
a later Copilot result or process-end settlement. Shells started with
`detach: true` are not recognized until their result shape is captured.
