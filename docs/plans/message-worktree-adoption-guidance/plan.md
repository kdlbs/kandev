---
created: 2026-12-01
status: done
requirements:
  - REQ-TASKS-AGENT-WORKTREE-ADOPTION-006
system_design:
  - ../../specs/tasks/system-design/agent-worktree-adoption.md
legacy_specs: []
---

# Implementation plan for worktree adoption guidance in message prompts

## Overview

First-turn prompts built by the message handler omit worktree adoption guidance
for supported executors. The backend adapter must forward the existing capability
lookup to the orchestrator. [Issue #5614](https://github.com/kdlbs/kandev/issues/5614)

The repair implements `REQ-TASKS-AGENT-WORKTREE-ADOPTION-006`, including
`AC-TASKS-AGENT-WORKTREE-ADOPTION-006.1` and
`AC-TASKS-AGENT-WORKTREE-ADOPTION-006.2`. [Requirements](../../specs/tasks/requirements/agent-worktree-adoption.md#req-tasks-agent-worktree-adoption-006-agent-guidance)
· [Agent guidance design](../../specs/tasks/system-design/agent-worktree-adoption.md#agent-guidance)

## Scope

- The capability lookup used by `message.add` to build first-turn Kandev context.
- Regression coverage for the saved prompt and the prompt sent to the launch boundary.

## Technical approach

`registerTaskRoutes` gives the message handler an `orchestratorWrapper`.
`resolveWorktreeAdoptionGuidance` checks whether that wrapper exposes
`WorktreeAdoptionGuidance`. The wrapper lacks the method, so the handler uses
`false` and omits the section. [Route registration](../../../apps/backend/internal/backendapp/helpers.go)
· [Message handler](../../../apps/backend/internal/task/handlers/message_handlers.go)

Add `WorktreeAdoptionGuidance` to `orchestratorWrapper` beside
`TaskSessionCanvasGuidanceEnabled`. The method passes the context and both IDs to
`orchestrator.Service.WorktreeAdoptionGuidance` and returns its result.
[Adapter](../../../apps/backend/internal/backendapp/adapters.go)
· [Capability lookup](../../../apps/backend/internal/orchestrator/worktree_adoption_prompt.go)

The service checks the session environment first. If it finds no session
environment, it checks the task environment. The executor type controls the
section in the first-turn Kandev context.

| Executor | Stored type | Expected prompt | Evidence |
| --- | --- | --- | --- |
| Host Worktree | `worktree` | Include the section once | WebSocket regression |
| Host Local | `local` | Include the section once | WebSocket regression |
| Legacy host Local | `local_pc` | Include the section once | Existing resolver branch |
| Container or remote | For example, `local_docker` | Omit the section | Local Docker WebSocket case and resolver default |
| Unresolved environment | No executor type available to the resolver | Omit the section | Existing resolver fallback |

## Tests

| Acceptance criterion | Evidence |
| --- | --- |
| `AC-TASKS-AGENT-WORKTREE-ADOPTION-006.1` | `TestWSAddMessage_WorktreeAdoptionGuidance` in `apps/backend/internal/backendapp/adapters_worktree_adoption_test.go` checks the saved first prompt and launch payload for Worktree and Local. |
| `AC-TASKS-AGENT-WORKTREE-ADOPTION-006.2` | The same test checks that Local Docker omits the section from both outputs. |

`TestFormatKandevContext_WorktreeAdoptionFollowsCapability` covers the section
text and its visibility given an explicit option. The WebSocket regression covers
how the production adapter supplies that option.

## Work orders

- [x] [Forward worktree adoption guidance](task-01-forward-guidance.md)

## Verification results

At `b6058fca6fdd`, a temporary Go test sent `message.add` through the registered
handler and production adapter. The test captured the prompt at the launch
boundary.

- The direct service lookup enabled guidance for Worktree and Local. Both
  first-turn prompts omitted the section from the saved message and launch
  payload. The Local Docker case passed.
- A second run added only the forwarding method in the temporary Go test
  build. All three executor cases passed.
- The existing canvas guidance and worktree section formatting tests passed.

The Go overlay used temporary files. Implementation verification is recorded in
the work order:

- `TestWSAddMessage_WorktreeAdoptionGuidance` failed before the adapter method
  for Worktree, Local, and legacy host Local, and passed all five executor
  cases after it.
- The saved first-turn prompt matched the launch payload in every case. The
  section appeared exactly once for supported executors and never for Local
  Docker or an unresolved environment.
- The canvas guidance and formatter regressions passed.
- `internal/backendapp` reported 0 lint issues, and `go build -tags fts5 ./...`
  passed.

## Risks

An unprepared session can lack an environment at both lookup levels. In that
case, the existing service returns `false` until it can resolve the executor
type. The reproduction covers sessions with a stored environment.
