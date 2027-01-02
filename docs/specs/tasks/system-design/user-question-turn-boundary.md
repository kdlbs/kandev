---
status: current
system: tasks
requirements:
  - REQ-TASKS-USER-QUESTION-TURN-BOUNDARY-001
---

# User Question Turn Boundary System Design

## Purpose and boundaries

The task system owns the instructions that tell an agent when to stop for user
input and when that stop ends. The
[clarification lifecycle](clarification-active-lifecycle.md) owns question state
and delivery. This design changes prompt text only.

## Requirement mapping

| Criteria under REQ-TASKS-USER-QUESTION-TURN-BOUNDARY-001 | Design section |
| --- | --- |
| .1, .2 | [First-turn guidance](#first-turn-guidance) |
| .3, .4 | [Per-prompt guidance](#per-prompt-guidance) |

## First-turn guidance

`userQuestionSection` and `postMessageQuestionSection` in
`apps/backend/internal/sysprompt/sysprompt.go` describe the barrier. Both end
with the sentence that lifts it. They have tested size limits, so other wording
in the same sections is shortened to make room. Autopilot sections are
unchanged. This text covers tasks without a workflow step, which receive no
per-prompt block.

## Per-prompt guidance

`sysprompt.CompletionContext` builds the block that
`SessionManager.withCompletionGuidance` puts before each outgoing prompt. It
gains fixed sentences stating the rules in .3 and .4. Existing sessions receive
them on their next prompt, including after a resume.

The sentences are unconditional. Peer messages already carry their own
identification, so the agent can tell them apart. A conditional sentence would
need a question lookup and prompt authorship at the dispatch boundary for no
additional meaning.

Existing exclusions stay: passthrough sessions, slash commands, configuration
chats and tasks without a workflow step receive no block.

## Failure and recovery

Guidance cannot force a model to reply. When a turn still ends empty, the
[empty-turn notice](../../ui/system-design/empty-turn-notice.md#unanswered-question-link)
links to the unanswered question. Kandev does not retry the turn automatically.
