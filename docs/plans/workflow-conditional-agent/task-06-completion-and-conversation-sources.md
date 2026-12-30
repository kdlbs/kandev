---
id: "06-completion-and-conversation-sources"
specification_version: 1
title: "Fix first-step completion and Dynamic recording, and widen conversation sources"
status: done
wave: 5
depends_on: ["05-choices-and-pinned-rules"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-WORKFLOW-CONDITIONAL-AGENT-001
  - REQ-TASKS-WORKFLOW-PROFILE-SESSIONS-002
acceptance_criteria:
  - AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-001.2
  - AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-001.3
  - AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-001.11
  - AC-TASKS-WORKFLOW-PROFILE-SESSIONS-002.2
  - AC-TASKS-WORKFLOW-PROFILE-SESSIONS-002.4
  - AC-TASKS-WORKFLOW-PROFILE-SESSIONS-002.9
  - AC-TASKS-WORKFLOW-PROFILE-SESSIONS-002.10
system_design:
  - ../../specs/tasks/system-design/workflow-conditional-agent.md
  - ../../specs/tasks/system-design/workflow-profile-session-lifecycle.md
---

# Task 06: Fix first-step completion and Dynamic recording, and widen conversation sources

## Summary

Review of the pull request found two defects. An agent on a start step with rules could not signal completion, and a task started by a Dynamic profile was recorded as the agent it routed to. Authors also need a later step to continue a step whose agent is not fixed.

## In scope

- The owner check for step completion.
- The family recorded for a routed session.
- Session targets on earlier steps that use the default agent or rules, in routing, preview, save, import and sync.

## Out of scope

- Continuing a step that itself continues another conversation.

## Acceptance

- A start step with rules completes when its agent signals.
- A Dynamic task matches only rules for Dynamic.
- Fix can continue In Progress when In Progress uses the default agent.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/mcp/handlers/step_complete_agent_rules_test.go",
    "apps/backend/internal/mcp/handlers/step_completion_entry.go",
    "apps/backend/internal/mcp/server/config_handlers.go",
    "apps/backend/internal/orchestrator/move_instruction_saved_prompt_test.go",
    "apps/backend/internal/orchestrator/session_ensure_test.go",
    "apps/backend/internal/orchestrator/workflow_move_preview.go",
    "apps/backend/internal/orchestrator/workflow_session_target.go",
    "apps/backend/internal/orchestrator/workflow_session_target_default_agent_test.go",
    "apps/backend/internal/orchestrator/workflow_session_target_test.go",
    "apps/backend/internal/orchestrator/workflow_step_agent_preview.go",
    "apps/backend/internal/task/repository/sqlite/workflow_initial_agent.go",
    "apps/backend/internal/task/repository/sqlite/workflow_initial_agent_test.go",
    "apps/backend/internal/workflow/controller/controller.go",
    "apps/backend/internal/workflow/controller/session_target_test.go",
    "apps/backend/internal/workflow/models/export.go",
    "apps/backend/internal/workflow/models/export_test.go",
    "apps/backend/internal/workflow/service/service.go",
    "docs/specs/tasks/requirements/workflow-profile-session-lifecycle.md"
  ],
  "scenarios": [
    {
      "id": "first-step-completes",
      "ac": [
        "AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-001.11"
      ],
      "owner": "06-completion-and-conversation-sources",
      "setup": "a start step with rules, a later step with rules, and a task with an unknown initial agent",
      "action": "signal completion with and without an owned route",
      "expected": "the first step and unknown tasks need no owner; later steps still do",
      "check": "go test mcp/handlers",
      "surfaces": []
    },
    {
      "id": "dynamic-family",
      "ac": [
        "AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-001.2",
        "AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-001.3"
      ],
      "owner": "06-completion-and-conversation-sources",
      "setup": "a Dynamic session routed to a concrete agent before it runs",
      "action": "enter RUNNING",
      "expected": "the recorded family is Dynamic",
      "check": "go test task/repository/sqlite",
      "surfaces": []
    },
    {
      "id": "default-agent-source",
      "ac": [
        "AC-TASKS-WORKFLOW-PROFILE-SESSIONS-002.2",
        "AC-TASKS-WORKFLOW-PROFILE-SESSIONS-002.4",
        "AC-TASKS-WORKFLOW-PROFILE-SESSIONS-002.10"
      ],
      "owner": "06-completion-and-conversation-sources",
      "setup": "a source step without a fixed profile, visited or skipped, with and without a workflow default",
      "action": "resolve and preview a step that continues it",
      "expected": "the source conversation is reused; a skipped source uses its agent or the original conversation",
      "check": "go test orchestrator",
      "surfaces": []
    },
    {
      "id": "source-validation",
      "ac": [
        "AC-TASKS-WORKFLOW-PROFILE-SESSIONS-002.9"
      ],
      "owner": "06-completion-and-conversation-sources",
      "setup": "sources with a fixed profile, the default agent, or their own target",
      "action": "save, update and import",
      "expected": "only a source that continues another conversation is rejected",
      "check": "go test workflow controller and models",
      "surfaces": []
    }
  ]
}
```

## Verification

```bash
(cd apps/backend && go test -trimpath ./internal/mcp/handlers -run 'StepComplete')
(cd apps/backend && go test -trimpath ./internal/task/repository/sqlite -run 'InitialAgent')
(cd apps/backend && go test -trimpath ./internal/orchestrator -run 'SessionTarget')
(cd apps/backend && go test -trimpath ./internal/workflow/...)
```

## Files likely touched

- `apps/backend/internal/mcp/handlers/step_complete_agent_rules_test.go`
- `apps/backend/internal/mcp/handlers/step_completion_entry.go`
- `apps/backend/internal/mcp/server/config_handlers.go`
- `apps/backend/internal/orchestrator/workflow_move_preview.go`
- `apps/backend/internal/orchestrator/workflow_session_target.go`
- `apps/backend/internal/orchestrator/workflow_session_target_default_agent_test.go`
- `apps/backend/internal/orchestrator/workflow_session_target_test.go`
- `apps/backend/internal/orchestrator/workflow_step_agent_preview.go`
- `apps/backend/internal/task/repository/sqlite/workflow_initial_agent.go`
- `apps/backend/internal/task/repository/sqlite/workflow_initial_agent_test.go`
- `apps/backend/internal/workflow/controller/controller.go`
- `apps/backend/internal/workflow/controller/session_target_test.go`
- `apps/backend/internal/workflow/models/export.go`
- `apps/backend/internal/workflow/models/export_test.go`
- `apps/backend/internal/workflow/service/service.go`
- `docs/specs/tasks/requirements/workflow-profile-session-lifecycle.md`

## Dependencies

Task 05.

## Risks

- A source without a fixed profile can have a binding for any profile, so its binding decides the profile.

## Parallelism

`sequential`

## Inputs

- [Requirements](../../specs/tasks/requirements/workflow-conditional-agent.md)
- [Session lifecycle requirements](../../specs/tasks/requirements/workflow-profile-session-lifecycle.md)
- [System design](../../specs/tasks/system-design/workflow-conditional-agent.md)

## Results

```json
[
  {
    "id": "first-step-completes",
    "attempt": 1,
    "revision": "a1bdc0dc24fb4d70a00b0a3134cea8693bc5eb3e",
    "digest": "e89bba890c30623a9aaf3b61422352f7d36d3358c269b457ad597c290a9f221f",
    "observed": "The step where the first agent ran completed without a routed owner, as did a task with an unknown initial agent. A later step with rules still needed its owner.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/packages"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/packages": "071cfb89510277dc01c183e603e5df60225c9a784eb7f8680d4ceb182dad771d"
    }
  },
  {
    "id": "dynamic-family",
    "attempt": 1,
    "revision": "a1bdc0dc24fb4d70a00b0a3134cea8693bc5eb3e",
    "digest": "e89bba890c30623a9aaf3b61422352f7d36d3358c269b457ad597c290a9f221f",
    "observed": "A routed session recorded the Dynamic family although its snapshot named the routed agent.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/repository"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/repository": "9bf6cc4ef0346edcfb475b307d2205347325dd53f326a58c27552e93e3cf69c2"
    }
  },
  {
    "id": "default-agent-source",
    "attempt": 1,
    "revision": "a1bdc0dc24fb4d70a00b0a3134cea8693bc5eb3e",
    "digest": "e89bba890c30623a9aaf3b61422352f7d36d3358c269b457ad597c290a9f221f",
    "observed": "A step continued the conversation of a source without a fixed profile. A skipped source used its agent or the original conversation, and preview agreed.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/orchestrator"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/orchestrator": "ec94872bd0c58f70dfadcd408547f2919298c2d6db87e517f4782de4ca876330"
    }
  },
  {
    "id": "source-validation",
    "attempt": 1,
    "revision": "a1bdc0dc24fb4d70a00b0a3134cea8693bc5eb3e",
    "digest": "e89bba890c30623a9aaf3b61422352f7d36d3358c269b457ad597c290a9f221f",
    "observed": "Controller, service and import checks accepted default-agent sources and rejected a source that continues another conversation.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/packages"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/packages": "071cfb89510277dc01c183e603e5df60225c9a784eb7f8680d4ceb182dad771d"
    }
  }
]
```
