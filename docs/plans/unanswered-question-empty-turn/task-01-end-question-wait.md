---
id: "01-end-question-wait"
specification_version: 1
title: "End the question wait on a new user message"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-USER-QUESTION-TURN-BOUNDARY-001
acceptance_criteria:
  - AC-TASKS-USER-QUESTION-TURN-BOUNDARY-001.2
  - AC-TASKS-USER-QUESTION-TURN-BOUNDARY-001.3
  - AC-TASKS-USER-QUESTION-TURN-BOUNDARY-001.4
system_design:
  - ../../specs/tasks/system-design/user-question-turn-boundary.md
---

# Task 01: End the question wait on a new user message

## Summary

Tell agents that the user's next message lifts the question barrier. Put the
rule in the block sent with each prompt and in the first-turn question guidance.

## In scope

- Add to the fixed text in `CompletionContext`: “A new user message ends any wait
  for an unanswered question: act on it, or ask again if you still need the
  answer, and reply in this turn. It is not an answer or approval. Messages from
  other agents do not end the wait.”
- Append “A new user message ends the wait.” to `userQuestionSection` and
  `postMessageQuestionSection`.
- Make room in `userQuestionSection`: “Ask the user 1-4” becomes “Ask 1-4”, and
  “Treat this as a hard” becomes “This is a hard”.
- Make room in `postMessageQuestionSection`: “On validation error before question
  creation, fix and retry.” becomes “Fix and retry validation errors.”

## Out of scope

- Autopilot, configuration-chat and passthrough guidance.
- Question lookups or conditional text.

## Acceptance

- The per-prompt block states both rules for every completion mode.
- Both question sections state what ends the wait, and the existing size tests
  pass with unchanged limits.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/sysprompt/completion_policy.go","apps/backend/internal/sysprompt/completion_policy_test.go","apps/backend/internal/sysprompt/sysprompt.go","apps/backend/internal/sysprompt/sysprompt_test.go","apps/backend/internal/sysprompt/post_message_test.go","apps/backend/internal/sysprompt/mcp_discovery_test.go","apps/backend/internal/agent/runtime/lifecycle/session.go","apps/backend/internal/agent/runtime/lifecycle/completion_guidance_test.go"],"scenarios":[{"id":"per-prompt-guidance","ac":["AC-TASKS-USER-QUESTION-TURN-BOUNDARY-001.3","AC-TASKS-USER-QUESTION-TURN-BOUNDARY-001.4"],"owner":"01-end-question-wait","setup":"each completion mode, with and without a restriction","action":"build the block and dispatch a follow-up prompt","expected":"the block states the user-message and peer-message rules and precedes the prompt","check":"sysprompt and lifecycle Go tests","surfaces":[]},{"id":"first-turn-guidance","ac":["AC-TASKS-USER-QUESTION-TURN-BOUNDARY-001.2"],"owner":"01-end-question-wait","setup":"sessions with and without the post-message tool, and autopilot sessions","action":"format the first-turn context","expected":"user-question sessions state what ends the wait, autopilot text is unchanged, size limits hold","check":"sysprompt Go tests","surfaces":[]}]}
```

## Verification

Write the assertions first. They fail because the sentences do not exist. The
likely failure is exceeding the prompt size limit, which
`TestPostMessageGuidanceFitsTheOrdinaryPromptBudget` exposes.

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/sysprompt -count=1)
(cd apps/backend && go test -trimpath -tags fts5 ./internal/agent/runtime/lifecycle -run 'TestCompletionPolicyDispatch' -count=1)
git diff --check
```

## Files likely touched

- `apps/backend/internal/sysprompt/completion_policy.go`
- `apps/backend/internal/sysprompt/completion_policy_test.go`
- `apps/backend/internal/sysprompt/sysprompt.go`
- `apps/backend/internal/sysprompt/sysprompt_test.go`
- `apps/backend/internal/sysprompt/post_message_test.go`

## Dependencies

None.

## Risks

- Repeated per-prompt text costs tokens. Keep it to the sentences above.

## Parallelism

`parallel-safe`

## Inputs

- [Requirements](../../specs/tasks/requirements/user-question-turn-boundary.md#requirements)
- [Per-prompt guidance](../../specs/tasks/system-design/user-question-turn-boundary.md#per-prompt-guidance)
- `apps/backend/internal/sysprompt/completion_policy.go`: `CompletionContext`, the text to extend.
- `apps/backend/internal/agent/runtime/lifecycle/session.go`: `withCompletionGuidance`, the dispatch hook. No change is needed.
- `apps/backend/internal/sysprompt/completion_policy_test.go`: `TestCompletionPolicyContext`, the table to extend.

## Results

Passed on 2027-01-02. The new assertions failed before the change. Afterwards
`go test -trimpath -tags fts5 ./internal/sysprompt -count=1` and the
`TestCompletionPolicyDispatch` lifecycle run passed, with unchanged size limits.

```json
[
 {
  "id": "per-prompt-guidance",
  "attempt": 1,
  "observed": "2027-01-02T11:44:46Z: sysprompt and completion-dispatch tests pass with the new per-prompt sentences",
  "revision": "31c7efc151b36406d677225b1a6af69d54df1b8c plus uncommitted changes",
  "digest": "f15e1bc2c7e319bf6fbe088b3a11e3a4abdc58421173649a3a475d0bea08ecde",
  "verdict": "pass",
  "evidence": [
   "/home/worker/.kandev/tasks/task-id-9715748e-9ee_awlo53ml/.kandev-artifacts/unanswered-question/go-sysprompt.log",
   "/home/worker/.kandev/tasks/task-id-9715748e-9ee_awlo53ml/.kandev-artifacts/unanswered-question/go-lifecycle.log"
  ],
  "sha256": {
   "/home/worker/.kandev/tasks/task-id-9715748e-9ee_awlo53ml/.kandev-artifacts/unanswered-question/go-sysprompt.log": "51aeddd97f06f077134a6eb21cdf38ea37dfc3dcd1b87ae6be605d5e7601894e",
   "/home/worker/.kandev/tasks/task-id-9715748e-9ee_awlo53ml/.kandev-artifacts/unanswered-question/go-lifecycle.log": "a5f2c3a169a24de155e198f9eafb6c495ebfcde8dd2594deeefd5c41d49b2fff"
  }
 },
 {
  "id": "first-turn-guidance",
  "attempt": 1,
  "observed": "2027-01-02T11:44:46Z: question sections state what ends the wait; size tests pass with unchanged limits",
  "revision": "31c7efc151b36406d677225b1a6af69d54df1b8c plus uncommitted changes",
  "digest": "f15e1bc2c7e319bf6fbe088b3a11e3a4abdc58421173649a3a475d0bea08ecde",
  "verdict": "pass",
  "evidence": [
   "/home/worker/.kandev/tasks/task-id-9715748e-9ee_awlo53ml/.kandev-artifacts/unanswered-question/go-sysprompt.log"
  ],
  "sha256": {
   "/home/worker/.kandev/tasks/task-id-9715748e-9ee_awlo53ml/.kandev-artifacts/unanswered-question/go-sysprompt.log": "51aeddd97f06f077134a6eb21cdf38ea37dfc3dcd1b87ae6be605d5e7601894e"
  }
 }
]
```
