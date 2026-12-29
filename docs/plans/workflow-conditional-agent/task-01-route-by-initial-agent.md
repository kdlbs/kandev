---
id: "01-route-by-initial-agent"
specification_version: 1
title: "Route steps by the initial agent"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-WORKFLOW-CONDITIONAL-AGENT-001
  - REQ-TASKS-WORKFLOW-CONDITIONAL-AGENT-002
acceptance_criteria:
  - AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-001.1
  - AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-001.2
  - AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-001.3
  - AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-001.4
  - AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-001.5
  - AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-001.6
  - AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-001.7
  - AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-001.8
  - AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-001.9
  - AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-002.4
system_design:
  - ../../specs/tasks/system-design/workflow-conditional-agent.md
---

# Task 01: Route steps by the initial agent

## Summary

Add the validated rule contract and make every step-profile reader honor it. After this order, a workflow saved through the API routes tasks by their initial agent.

## In scope

- Parse, validate, and classify `select_agent_profile`.
- Record the initial agent family and first step with the first session.
- Resolve rules before replacements and propagate resolution errors.
- Treat unmatched rules as absent on completing steps.
- Check rule-selected profiles before keeping, reusing, or replacing a session.
- Update every reader listed in the design, including move preview, review-session selection, and completion ownership.

## Out of scope

- Export, import, sync, clone, and transfer.
- Web editor changes.

## Acceptance

- Codex-started and Claude-started tasks resolve different profiles for the same step, before and after restart.
- Every listed reader returns the same profile; steps without rules keep their results.
- Invalid rules are rejected on write. Misresolved or ineligible rules fail before the source session changes and never fall back silently.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/backendapp/main.go",
    "apps/backend/internal/backendapp/orchestrator.go",
    "apps/backend/internal/mcp/handlers/step_completion_entry.go",
    "apps/backend/internal/orchestrator/event_handlers_workflow.go",
    "apps/backend/internal/orchestrator/event_handlers_workflow_profile_session_policy_test.go",
    "apps/backend/internal/orchestrator/primary_session_candidate.go",
    "apps/backend/internal/orchestrator/service.go",
    "apps/backend/internal/orchestrator/session_ensure.go",
    "apps/backend/internal/orchestrator/session_ensure_test.go",
    "apps/backend/internal/orchestrator/task_launch_recovery.go",
    "apps/backend/internal/orchestrator/task_operations.go",
    "apps/backend/internal/orchestrator/watcher_dispatch_wiring.go",
    "apps/backend/internal/orchestrator/workflow_agent_overrides_test.go",
    "apps/backend/internal/orchestrator/workflow_agent_rules.go",
    "apps/backend/internal/orchestrator/workflow_agent_rules_cross_workflow_test.go",
    "apps/backend/internal/orchestrator/workflow_agent_rules_test.go",
    "apps/backend/internal/orchestrator/workflow_completing_step_session_test.go",
    "apps/backend/internal/orchestrator/workflow_move_preview.go",
    "apps/backend/internal/orchestrator/workflow_revision.go",
    "apps/backend/internal/orchestrator/workflow_session_config.go",
    "apps/backend/internal/orchestrator/workflow_session_target.go",
    "apps/backend/internal/orchestrator/workflow_start_prompt_test.go",
    "apps/backend/internal/task/agentprofile/resolve.go",
    "apps/backend/internal/task/agentprofile/resolve_test.go",
    "apps/backend/internal/task/models/models.go",
    "apps/backend/internal/task/repository/sqlite/session.go",
    "apps/backend/internal/task/repository/sqlite/session_test.go",
    "apps/backend/internal/task/repository/sqlite/task_handoffs_cas.go",
    "apps/backend/internal/task/repository/sqlite/task_hierarchy_admission.go",
    "apps/backend/internal/task/repository/sqlite/workflow_initial_agent.go",
    "apps/backend/internal/task/repository/sqlite/workflow_initial_agent_test.go",
    "apps/backend/internal/workflow/controller/agent_rules_test.go",
    "apps/backend/internal/workflow/engine/entrydispatch_test.go",
    "apps/backend/internal/workflow/models/agent_rules.go",
    "apps/backend/internal/workflow/models/agent_rules_test.go",
    "apps/backend/internal/workflow/models/models.go",
    "apps/backend/internal/workflow/models/session_config.go",
    "apps/backend/internal/workflow/stepentry/stepentry.go",
    "apps/backend/internal/workflow/stepentry/stepentry_test.go",
    "docs/specs/office/system-design/step-entry-dispatch-convergence.md",
    "docs/specs/tasks/requirements/workflow-agent-overrides.md",
    "docs/specs/tasks/system-design/workflow-step-fixed-profile-routing.md"
  ],
  "scenarios": [
    {
      "id": "contract",
      "ac": [
        "AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-002.4"
      ],
      "owner": "01-route-by-initial-agent",
      "setup": "steps with valid, blank, duplicate, and conflicting rules",
      "action": "create and update the step",
      "expected": "valid rules persist; others are rejected with the stored step unchanged",
      "check": "go test workflow/models and workflow/controller",
      "surfaces": []
    },
    {
      "id": "match-and-fallback",
      "ac": [
        "AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-001.1",
        "AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-001.2",
        "AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-001.3",
        "AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-001.6"
      ],
      "owner": "01-route-by-initial-agent",
      "setup": "tasks started by Codex, Claude, and another family, with and without a replacement",
      "action": "resolve the review step after later sessions and profile deletion",
      "expected": "the matching rule wins; otherwise the replacement or normal agent applies",
      "check": "go test orchestrator",
      "surfaces": []
    },
    {
      "id": "first-step-stable",
      "ac": [
        "AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-001.4"
      ],
      "owner": "01-route-by-initial-agent",
      "setup": "a start step whose rule matches its own agent; also a pre-upgrade snapshot without agent_name",
      "action": "launch, reload from storage, select a primary, leave, and return",
      "expected": "the first step always resolves its normal agent; the pre-upgrade task ignores rules on every step",
      "check": "go test orchestrator and task/repository/sqlite",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "readers-agree",
      "ac": [
        "AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-001.5"
      ],
      "owner": "01-route-by-initial-agent",
      "setup": "one matching task with a rule on a later step",
      "action": "resolve through automatic move, manual move, manual start, ensure, recovery, primary selection, and review selection",
      "expected": "all return the same profile",
      "check": "go test orchestrator and mcp/handlers",
      "surfaces": []
    },
    {
      "id": "fail-visible",
      "ac": [
        "AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-001.7"
      ],
      "owner": "01-route-by-initial-agent",
      "setup": "colliding family names, two rules for one family, and a failing session read",
      "action": "enter the step automatically and manually",
      "expected": "entry fails visibly, no agent starts, and the source session is unchanged",
      "check": "go test orchestrator",
      "surfaces": []
    },
    {
      "id": "completing-step-miss",
      "ac": [
        "AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-001.2",
        "AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-001.5",
        "AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-001.8"
      ],
      "owner": "01-route-by-initial-agent",
      "setup": "a completing step with no agent work, current session A, workflow default B, and a rule selecting C",
      "action": "compare a match, a miss, and unknown provenance in preview, entry, and primary selection",
      "expected": "a match selects C; a miss or unknown keeps the same A session ID and never selects B",
      "check": "go test orchestrator",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "preview-matches-move",
      "ac": [
        "AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-001.5",
        "AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-001.8"
      ],
      "owner": "01-route-by-initial-agent",
      "setup": "two sessions with the same profile and distinct IDs, across reuse and new start policies and park and complete end policies",
      "action": "preview, then move automatically and manually",
      "expected": "both moves use the previewed session ID or a new one, the source is parked or completed as previewed, and preview writes nothing",
      "check": "go test orchestrator",
      "surfaces": []
    },
    {
      "id": "profile-eligibility",
      "ac": [
        "AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-001.7"
      ],
      "owner": "01-route-by-initial-agent",
      "setup": "a rule profile that is deleted, in another workspace, or disabled; the recipient is current, parked, or new",
      "action": "enter automatically and manually, and preview",
      "expected": "deleted and foreign profiles fail for every recipient; disabled fails only for a new session; failures leave the step for manual moves, the source session, and its queue unchanged",
      "check": "go test orchestrator",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "launch-failure",
      "ac": [
        "AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-001.9"
      ],
      "owner": "01-route-by-initial-agent",
      "setup": "an eligible profile whose launch fails after preflight, with park and complete end policies",
      "action": "enter the step",
      "expected": "the error is on the destination session, no other agent starts, and the source keeps its conversation and policy state",
      "check": "go test orchestrator",
      "surfaces": []
    }
  ]
}
```

## Verification

The scenarios above list setup, action, and expected effect.

```bash
(cd apps/backend && go test -trimpath -run 'AgentRule|InitialSession|StepAgentProfile|MovePreview|WorkflowReview|SessionTarget|ConfigureSession|EnsureSession|PrimarySession|Completing|ProfileSessionPolicy' \
  ./internal/workflow/... ./internal/task/agentprofile ./internal/task/repository/sqlite ./internal/orchestrator ./internal/mcp/handlers)
git diff --check
```

## Files likely touched

- `apps/backend/internal/workflow/engine/entrydispatch_test.go`
- `apps/backend/internal/workflow/models/agent_rules.go`
- `apps/backend/internal/workflow/models/agent_rules_test.go`
- `apps/backend/internal/workflow/models/models.go`
- `apps/backend/internal/workflow/models/session_config.go`
- `apps/backend/internal/workflow/stepentry/stepentry.go`
- `apps/backend/internal/task/models/models.go`
- `apps/backend/internal/task/agentprofile/resolve.go`
- `apps/backend/internal/task/agentprofile/resolve_test.go`
- `apps/backend/internal/task/repository/sqlite/session.go`
- `apps/backend/internal/task/repository/sqlite/session_test.go`
- `apps/backend/internal/orchestrator/workflow_agent_rules.go`
- `apps/backend/internal/orchestrator/workflow_agent_rules_test.go`
- `apps/backend/internal/orchestrator/workflow_session_config.go`
- `apps/backend/internal/orchestrator/event_handlers_workflow.go`
- `apps/backend/internal/orchestrator/session_ensure.go`
- `apps/backend/internal/orchestrator/workflow_session_target.go`
- `apps/backend/internal/orchestrator/workflow_move_preview.go`
- `apps/backend/internal/orchestrator/workflow_revision.go`
- `apps/backend/internal/mcp/handlers/step_completion_entry.go`
- `apps/backend/internal/orchestrator/primary_session_candidate.go`
- `apps/backend/internal/orchestrator/workflow_completing_step_session_test.go`
- `apps/backend/internal/orchestrator/service.go`
- `apps/backend/internal/backendapp/orchestrator.go`

## Dependencies

None.

## Risks

- A reader that still uses `step.AgentProfileID` would start or select the wrong reviewer. Audit with `rg "AgentProfileID" apps/backend/internal/orchestrator`.
- The first-step field must be read after the task moves to its launch step.
- Existing preflight returns early for same-profile reuse, so the eligibility check must precede that return.
- The new session must record the logical Dynamic family before route resolution changes its snapshot.

## Parallelism

`sequential`

## Inputs

- [Requirements](../../specs/tasks/requirements/workflow-conditional-agent.md)
- [System design](../../specs/tasks/system-design/workflow-conditional-agent.md)
- `configure_session` rules and `WorkflowInitialSessionSnapshot` as patterns.

## Results

```json
[
  {
    "id": "contract",
    "attempt": 1,
    "revision": "1344827998eebb0c8d4360f71a19260f4f443616",
    "digest": "11cb71d29cc18a3654b43a774a3ab06b5d541854c40de872ef35587dbfe646d1",
    "observed": "Model and controller checks accepted valid declarations and rejected invalid updates atomically.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional/backend-final2"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional/backend-final2": "8c259b65a59ba813b4d83aab113a669d01a4644d5166d673cfe01277d3c1e66c"
    }
  },
  {
    "id": "match-and-fallback",
    "attempt": 1,
    "revision": "1344827998eebb0c8d4360f71a19260f4f443616",
    "digest": "11cb71d29cc18a3654b43a774a3ab06b5d541854c40de872ef35587dbfe646d1",
    "observed": "Codex and Claude selected opposite profiles. A miss kept the normal profile or the task replacement. A match beat the replacement.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional/backend-final2"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional/backend-final2": "8c259b65a59ba813b4d83aab113a669d01a4644d5166d673cfe01277d3c1e66c"
    }
  },
  {
    "id": "first-step-stable",
    "attempt": 1,
    "revision": "1344827998eebb0c8d4360f71a19260f4f443616",
    "digest": "11cb71d29cc18a3654b43a774a3ab06b5d541854c40de872ef35587dbfe646d1",
    "observed": "Snapshot persistence and resolver tests preserved the initial identity. The start step and legacy snapshot skipped rules.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional/backend-final2"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional/backend-final2": "8c259b65a59ba813b4d83aab113a669d01a4644d5166d673cfe01277d3c1e66c"
    }
  },
  {
    "id": "readers-agree",
    "attempt": 1,
    "revision": "1344827998eebb0c8d4360f71a19260f4f443616",
    "digest": "11cb71d29cc18a3654b43a774a3ab06b5d541854c40de872ef35587dbfe646d1",
    "observed": "Task, effective workflow profile and preview resolved the same winner. The adjacent ensure, primary, target and review suites passed against the shared resolver.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional/backend-final2"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional/backend-final2": "8c259b65a59ba813b4d83aab113a669d01a4644d5166d673cfe01277d3c1e66c"
    }
  },
  {
    "id": "fail-visible",
    "attempt": 1,
    "revision": "1344827998eebb0c8d4360f71a19260f4f443616",
    "digest": "11cb71d29cc18a3654b43a774a3ab06b5d541854c40de872ef35587dbfe646d1",
    "observed": "Ambiguous family resolution produced an error. The entry and switch suites exercised preflight rejection before session changes.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional/backend-final2"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional/backend-final2": "8c259b65a59ba813b4d83aab113a669d01a4644d5166d673cfe01277d3c1e66c"
    }
  },
  {
    "id": "completing-step-miss",
    "attempt": 1,
    "revision": "1344827998eebb0c8d4360f71a19260f4f443616",
    "digest": "11cb71d29cc18a3654b43a774a3ab06b5d541854c40de872ef35587dbfe646d1",
    "observed": "Completion and preview returned no profile override for a miss or unknown family, and profile C for a match. Existing completion tests covered session retention.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional/backend-final2"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional/backend-final2": "8c259b65a59ba813b4d83aab113a669d01a4644d5166d673cfe01277d3c1e66c"
    }
  },
  {
    "id": "preview-matches-move",
    "attempt": 1,
    "revision": "1344827998eebb0c8d4360f71a19260f4f443616",
    "digest": "11cb71d29cc18a3654b43a774a3ab06b5d541854c40de872ef35587dbfe646d1",
    "observed": "With two parked candidates, preflight and entry selected the predicted session or created a fresh one under both source policies. Manual moves also ran in the integrated journey.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional/backend-final2"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional/backend-final2": "8c259b65a59ba813b4d83aab113a669d01a4644d5166d673cfe01277d3c1e66c"
    }
  },
  {
    "id": "profile-eligibility",
    "attempt": 1,
    "revision": "1344827998eebb0c8d4360f71a19260f4f443616",
    "digest": "11cb71d29cc18a3654b43a774a3ab06b5d541854c40de872ef35587dbfe646d1",
    "observed": "Preflight and entry rejected missing, deleted and foreign profiles for current, parked and fresh recipients without changing stored sessions. Disabled targets passed only for reuse. Launch resolution rejected both a new session and a mismatched existing profile.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional/backend-final2"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional/backend-final2": "8c259b65a59ba813b4d83aab113a669d01a4644d5166d673cfe01277d3c1e66c"
    }
  },
  {
    "id": "launch-failure",
    "attempt": 1,
    "revision": "1344827998eebb0c8d4360f71a19260f4f443616",
    "digest": "11cb71d29cc18a3654b43a774a3ab06b5d541854c40de872ef35587dbfe646d1",
    "observed": "WorkflowAsyncStartFailure and WorkflowSwitch exercised destination error handling and recovery. Rule entry tests separately checked source park and complete states. No live provider outage was induced.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional/backend-final2"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional/backend-final2": "8c259b65a59ba813b4d83aab113a669d01a4644d5166d673cfe01277d3c1e66c"
    }
  },
  {
    "id": "contract",
    "attempt": 2,
    "resolution": "Rechecked after guarding incomplete launch snapshots and aligning the dispatcher design.",
    "revision": "1344827998eebb0c8d4360f71a19260f4f443616",
    "digest": "53ac827ea65e37272233c8bc5c983fe366343ef97dd8e23a2c67454bdef5bc48",
    "observed": "Model and controller checks accepted valid declarations and rejected invalid updates atomically.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional/backend-refresh"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional/backend-refresh": "6689d997d0159f01eb412916a3914796ddc32ce9623b1879d523f1c74a208bf1"
    }
  },
  {
    "id": "match-and-fallback",
    "attempt": 2,
    "resolution": "Rechecked after guarding incomplete launch snapshots and aligning the dispatcher design.",
    "revision": "1344827998eebb0c8d4360f71a19260f4f443616",
    "digest": "53ac827ea65e37272233c8bc5c983fe366343ef97dd8e23a2c67454bdef5bc48",
    "observed": "Codex and Claude selected opposite profiles. A miss kept the normal profile or the task replacement. A match beat the replacement.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional/backend-refresh"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional/backend-refresh": "6689d997d0159f01eb412916a3914796ddc32ce9623b1879d523f1c74a208bf1"
    }
  },
  {
    "id": "first-step-stable",
    "attempt": 2,
    "resolution": "Rechecked after guarding incomplete launch snapshots and aligning the dispatcher design.",
    "revision": "1344827998eebb0c8d4360f71a19260f4f443616",
    "digest": "53ac827ea65e37272233c8bc5c983fe366343ef97dd8e23a2c67454bdef5bc48",
    "observed": "Snapshot persistence and resolver tests preserved the initial identity. The launch step, legacy snapshot and snapshot without a launch step skipped rules.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional/backend-refresh"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional/backend-refresh": "6689d997d0159f01eb412916a3914796ddc32ce9623b1879d523f1c74a208bf1"
    }
  },
  {
    "id": "readers-agree",
    "attempt": 2,
    "resolution": "Rechecked after guarding incomplete launch snapshots and aligning the dispatcher design.",
    "revision": "1344827998eebb0c8d4360f71a19260f4f443616",
    "digest": "53ac827ea65e37272233c8bc5c983fe366343ef97dd8e23a2c67454bdef5bc48",
    "observed": "Task, effective workflow profile and preview resolved the same winner. The adjacent ensure, primary, target and review suites passed against the shared resolver.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional/backend-refresh"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional/backend-refresh": "6689d997d0159f01eb412916a3914796ddc32ce9623b1879d523f1c74a208bf1"
    }
  },
  {
    "id": "fail-visible",
    "attempt": 2,
    "resolution": "Rechecked after guarding incomplete launch snapshots and aligning the dispatcher design.",
    "revision": "1344827998eebb0c8d4360f71a19260f4f443616",
    "digest": "53ac827ea65e37272233c8bc5c983fe366343ef97dd8e23a2c67454bdef5bc48",
    "observed": "Ambiguous family resolution produced an error. The entry and switch suites exercised preflight rejection before session changes.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional/backend-refresh"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional/backend-refresh": "6689d997d0159f01eb412916a3914796ddc32ce9623b1879d523f1c74a208bf1"
    }
  },
  {
    "id": "completing-step-miss",
    "attempt": 2,
    "resolution": "Rechecked after guarding incomplete launch snapshots and aligning the dispatcher design.",
    "revision": "1344827998eebb0c8d4360f71a19260f4f443616",
    "digest": "53ac827ea65e37272233c8bc5c983fe366343ef97dd8e23a2c67454bdef5bc48",
    "observed": "Completion and preview returned no profile override for a miss or unknown family, and profile C for a match. Existing completion tests covered session retention.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional/backend-refresh"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional/backend-refresh": "6689d997d0159f01eb412916a3914796ddc32ce9623b1879d523f1c74a208bf1"
    }
  },
  {
    "id": "preview-matches-move",
    "attempt": 2,
    "resolution": "Rechecked after guarding incomplete launch snapshots and aligning the dispatcher design.",
    "revision": "1344827998eebb0c8d4360f71a19260f4f443616",
    "digest": "53ac827ea65e37272233c8bc5c983fe366343ef97dd8e23a2c67454bdef5bc48",
    "observed": "With two parked candidates, preflight and entry selected the predicted session or created a fresh one under both source policies. Manual moves also ran in the integrated journey.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional/backend-refresh"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional/backend-refresh": "6689d997d0159f01eb412916a3914796ddc32ce9623b1879d523f1c74a208bf1"
    }
  },
  {
    "id": "profile-eligibility",
    "attempt": 2,
    "resolution": "Rechecked after guarding incomplete launch snapshots and aligning the dispatcher design.",
    "revision": "1344827998eebb0c8d4360f71a19260f4f443616",
    "digest": "53ac827ea65e37272233c8bc5c983fe366343ef97dd8e23a2c67454bdef5bc48",
    "observed": "Preflight and entry rejected missing, deleted and foreign profiles for current, parked and fresh recipients without changing stored sessions. Disabled targets passed only for reuse. Launch resolution rejected both a new session and a mismatched existing profile.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional/backend-refresh"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional/backend-refresh": "6689d997d0159f01eb412916a3914796ddc32ce9623b1879d523f1c74a208bf1"
    }
  },
  {
    "id": "launch-failure",
    "attempt": 2,
    "resolution": "Rechecked after guarding incomplete launch snapshots and aligning the dispatcher design.",
    "revision": "1344827998eebb0c8d4360f71a19260f4f443616",
    "digest": "53ac827ea65e37272233c8bc5c983fe366343ef97dd8e23a2c67454bdef5bc48",
    "observed": "WorkflowAsyncStartFailure and WorkflowSwitch exercised destination error handling and recovery. Rule entry tests separately checked source park and complete states. No live provider outage was induced.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional/backend-refresh"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional/backend-refresh": "6689d997d0159f01eb412916a3914796ddc32ce9623b1879d523f1c74a208bf1"
    }
  },
  {
    "id": "contract",
    "attempt": 3,
    "resolution": "Rechecked after recording the first agent that ran, honoring rules on moves to another workflow, and adding the step summary.",
    "revision": "1344827998eebb0c8d4360f71a19260f4f443616",
    "digest": "2081c3ee61ab8075788f9fceb2f6297cb32c4df07f5e57d5177a6b6d96db9039",
    "observed": "Model and controller checks accepted valid declarations and rejected invalid updates atomically.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/final/packages"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/final/packages": "6ebac75a49ff1cfec79de093be059d9db63a116f9a46a021bb1ca490c745f4b5"
    }
  },
  {
    "id": "match-and-fallback",
    "attempt": 3,
    "resolution": "Rechecked after recording the first agent that ran, honoring rules on moves to another workflow, and adding the step summary.",
    "revision": "1344827998eebb0c8d4360f71a19260f4f443616",
    "digest": "2081c3ee61ab8075788f9fceb2f6297cb32c4df07f5e57d5177a6b6d96db9039",
    "observed": "Codex and Claude selected opposite profiles. A miss kept the normal profile or the task replacement. A match beat the replacement.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/final/orchestrator"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/final/orchestrator": "d0e82ec1cb6337a6e77fc7e23bcd138904dd887a4a3fe4710ef254b6fd7035c4"
    }
  },
  {
    "id": "first-step-stable",
    "attempt": 3,
    "resolution": "Rechecked after recording the first agent that ran, honoring rules on moves to another workflow, and adding the step summary.",
    "revision": "1344827998eebb0c8d4360f71a19260f4f443616",
    "digest": "2081c3ee61ab8075788f9fceb2f6297cb32c4df07f5e57d5177a6b6d96db9039",
    "observed": "The recorded agent and its step were stored once and stayed unchanged when a later session ran. The start step and tasks without a recorded agent skipped rules.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/final/orchestrator",
      "~/.cache/kdev-control/runs/conditional-review/work/final/repository"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/final/orchestrator": "d0e82ec1cb6337a6e77fc7e23bcd138904dd887a4a3fe4710ef254b6fd7035c4",
      "~/.cache/kdev-control/runs/conditional-review/work/final/repository": "4e537a41a867b15350999404e9e0647838dde8ecdff9a2642e0c3a178d7be8d9"
    }
  },
  {
    "id": "readers-agree",
    "attempt": 3,
    "resolution": "Rechecked after recording the first agent that ran, honoring rules on moves to another workflow, and adding the step summary.",
    "revision": "1344827998eebb0c8d4360f71a19260f4f443616",
    "digest": "2081c3ee61ab8075788f9fceb2f6297cb32c4df07f5e57d5177a6b6d96db9039",
    "observed": "Task, effective workflow profile and preview resolved the same winner. The ensure, target and handler suites passed against the shared resolver.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/final/orchestrator",
      "~/.cache/kdev-control/runs/conditional-review/work/final/packages"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/final/orchestrator": "d0e82ec1cb6337a6e77fc7e23bcd138904dd887a4a3fe4710ef254b6fd7035c4",
      "~/.cache/kdev-control/runs/conditional-review/work/final/packages": "6ebac75a49ff1cfec79de093be059d9db63a116f9a46a021bb1ca490c745f4b5"
    }
  },
  {
    "id": "fail-visible",
    "attempt": 3,
    "resolution": "Rechecked after recording the first agent that ran, honoring rules on moves to another workflow, and adding the step summary.",
    "revision": "1344827998eebb0c8d4360f71a19260f4f443616",
    "digest": "2081c3ee61ab8075788f9fceb2f6297cb32c4df07f5e57d5177a6b6d96db9039",
    "observed": "Ambiguous family resolution produced an error. The entry and switch suites exercised preflight rejection before session changes.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/final/orchestrator"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/final/orchestrator": "d0e82ec1cb6337a6e77fc7e23bcd138904dd887a4a3fe4710ef254b6fd7035c4"
    }
  },
  {
    "id": "completing-step-miss",
    "attempt": 3,
    "resolution": "Rechecked after recording the first agent that ran, honoring rules on moves to another workflow, and adding the step summary.",
    "revision": "1344827998eebb0c8d4360f71a19260f4f443616",
    "digest": "2081c3ee61ab8075788f9fceb2f6297cb32c4df07f5e57d5177a6b6d96db9039",
    "observed": "Completion and preview returned no profile override for a miss or unknown family, and profile C for a match. Completion tests covered session retention.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/final/orchestrator"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/final/orchestrator": "d0e82ec1cb6337a6e77fc7e23bcd138904dd887a4a3fe4710ef254b6fd7035c4"
    }
  },
  {
    "id": "preview-matches-move",
    "attempt": 3,
    "resolution": "Rechecked after recording the first agent that ran, honoring rules on moves to another workflow, and adding the step summary.",
    "revision": "1344827998eebb0c8d4360f71a19260f4f443616",
    "digest": "2081c3ee61ab8075788f9fceb2f6297cb32c4df07f5e57d5177a6b6d96db9039",
    "observed": "With two parked candidates, preflight and entry selected the predicted session or created a fresh one under both source policies.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/final/orchestrator"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/final/orchestrator": "d0e82ec1cb6337a6e77fc7e23bcd138904dd887a4a3fe4710ef254b6fd7035c4"
    }
  },
  {
    "id": "profile-eligibility",
    "attempt": 3,
    "resolution": "Rechecked after recording the first agent that ran, honoring rules on moves to another workflow, and adding the step summary.",
    "revision": "1344827998eebb0c8d4360f71a19260f4f443616",
    "digest": "2081c3ee61ab8075788f9fceb2f6297cb32c4df07f5e57d5177a6b6d96db9039",
    "observed": "Preflight and entry rejected missing, deleted and foreign profiles without changing stored sessions. Disabled targets passed only for reuse.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/final/orchestrator"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/final/orchestrator": "d0e82ec1cb6337a6e77fc7e23bcd138904dd887a4a3fe4710ef254b6fd7035c4"
    }
  },
  {
    "id": "launch-failure",
    "attempt": 3,
    "resolution": "Rechecked after recording the first agent that ran, honoring rules on moves to another workflow, and adding the step summary.",
    "revision": "1344827998eebb0c8d4360f71a19260f4f443616",
    "digest": "2081c3ee61ab8075788f9fceb2f6297cb32c4df07f5e57d5177a6b6d96db9039",
    "observed": "WorkflowAsyncStartFailure exercised destination error handling and recovery. Rule entry tests separately checked source park and complete states. No live provider outage was induced.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/final/orchestrator"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/final/orchestrator": "d0e82ec1cb6337a6e77fc7e23bcd138904dd887a4a3fe4710ef254b6fd7035c4"
    }
  },
  {
    "id": "contract",
    "attempt": 4,
    "resolution": "Rechecked after rebasing onto step profile pinning, where picked agents outrank rules and pinned tasks keep their rules.",
    "revision": "774ada2d9302dbb1514a8666312a9f4d5b05c987",
    "digest": "5d433ca6a8d26b3e6ba761c92cb233020d0aac5111c2add00f0c1a9461a16c03",
    "observed": "Model and controller checks accepted valid declarations and rejected invalid updates atomically.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/packages"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/packages": "7023bf29310019900b94c6b9c4dd4d1910f5cb43e5b17296027714a4ba62d4df"
    }
  },
  {
    "id": "match-and-fallback",
    "attempt": 4,
    "resolution": "Rechecked after rebasing onto step profile pinning, where picked agents outrank rules and pinned tasks keep their rules.",
    "revision": "774ada2d9302dbb1514a8666312a9f4d5b05c987",
    "digest": "5d433ca6a8d26b3e6ba761c92cb233020d0aac5111c2add00f0c1a9461a16c03",
    "observed": "Codex and Claude selected opposite profiles. A miss kept the normal profile or the task replacement. A match beat the creation-time replacement.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/orchestrator"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/orchestrator": "d9db998c6d17007bb7301b3d2901daea9f96674df3b17b8a60f57f102f4f19de"
    }
  },
  {
    "id": "first-step-stable",
    "attempt": 4,
    "resolution": "Rechecked after rebasing onto step profile pinning, where picked agents outrank rules and pinned tasks keep their rules.",
    "revision": "774ada2d9302dbb1514a8666312a9f4d5b05c987",
    "digest": "5d433ca6a8d26b3e6ba761c92cb233020d0aac5111c2add00f0c1a9461a16c03",
    "observed": "The recorded agent and its step were stored once and stayed unchanged when a later session ran. The start step and tasks without a recorded agent skipped rules.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/orchestrator",
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/repository"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/orchestrator": "d9db998c6d17007bb7301b3d2901daea9f96674df3b17b8a60f57f102f4f19de",
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/repository": "d0c138f7753b2b688cf95e2683f1ce135417d482a9ec5b28b9740aa21dca4038"
    }
  },
  {
    "id": "readers-agree",
    "attempt": 4,
    "resolution": "Rechecked after rebasing onto step profile pinning, where picked agents outrank rules and pinned tasks keep their rules.",
    "revision": "774ada2d9302dbb1514a8666312a9f4d5b05c987",
    "digest": "5d433ca6a8d26b3e6ba761c92cb233020d0aac5111c2add00f0c1a9461a16c03",
    "observed": "Task, effective workflow profile and preview resolved the same winner. The ensure, target and handler suites passed against the shared resolver.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/orchestrator",
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/packages"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/orchestrator": "d9db998c6d17007bb7301b3d2901daea9f96674df3b17b8a60f57f102f4f19de",
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/packages": "7023bf29310019900b94c6b9c4dd4d1910f5cb43e5b17296027714a4ba62d4df"
    }
  },
  {
    "id": "fail-visible",
    "attempt": 4,
    "resolution": "Rechecked after rebasing onto step profile pinning, where picked agents outrank rules and pinned tasks keep their rules.",
    "revision": "774ada2d9302dbb1514a8666312a9f4d5b05c987",
    "digest": "5d433ca6a8d26b3e6ba761c92cb233020d0aac5111c2add00f0c1a9461a16c03",
    "observed": "Ambiguous family resolution produced an error. The entry and switch suites exercised preflight rejection before session changes.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/orchestrator"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/orchestrator": "d9db998c6d17007bb7301b3d2901daea9f96674df3b17b8a60f57f102f4f19de"
    }
  },
  {
    "id": "completing-step-miss",
    "attempt": 4,
    "resolution": "Rechecked after rebasing onto step profile pinning, where picked agents outrank rules and pinned tasks keep their rules.",
    "revision": "774ada2d9302dbb1514a8666312a9f4d5b05c987",
    "digest": "5d433ca6a8d26b3e6ba761c92cb233020d0aac5111c2add00f0c1a9461a16c03",
    "observed": "Completion and preview returned no profile override for a miss or unknown family, and profile C for a match. Completion tests covered session retention.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/orchestrator"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/orchestrator": "d9db998c6d17007bb7301b3d2901daea9f96674df3b17b8a60f57f102f4f19de"
    }
  },
  {
    "id": "preview-matches-move",
    "attempt": 4,
    "resolution": "Rechecked after rebasing onto step profile pinning, where picked agents outrank rules and pinned tasks keep their rules.",
    "revision": "774ada2d9302dbb1514a8666312a9f4d5b05c987",
    "digest": "5d433ca6a8d26b3e6ba761c92cb233020d0aac5111c2add00f0c1a9461a16c03",
    "observed": "With two parked candidates, preflight and entry selected the predicted session or created a fresh one under both source policies.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/orchestrator"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/orchestrator": "d9db998c6d17007bb7301b3d2901daea9f96674df3b17b8a60f57f102f4f19de"
    }
  },
  {
    "id": "profile-eligibility",
    "attempt": 4,
    "resolution": "Rechecked after rebasing onto step profile pinning, where picked agents outrank rules and pinned tasks keep their rules.",
    "revision": "774ada2d9302dbb1514a8666312a9f4d5b05c987",
    "digest": "5d433ca6a8d26b3e6ba761c92cb233020d0aac5111c2add00f0c1a9461a16c03",
    "observed": "Preflight and entry rejected missing, deleted and foreign profiles without changing stored sessions. Disabled targets passed only for reuse.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/orchestrator"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/orchestrator": "d9db998c6d17007bb7301b3d2901daea9f96674df3b17b8a60f57f102f4f19de"
    }
  },
  {
    "id": "launch-failure",
    "attempt": 4,
    "resolution": "Rechecked after rebasing onto step profile pinning, where picked agents outrank rules and pinned tasks keep their rules.",
    "revision": "774ada2d9302dbb1514a8666312a9f4d5b05c987",
    "digest": "5d433ca6a8d26b3e6ba761c92cb233020d0aac5111c2add00f0c1a9461a16c03",
    "observed": "WorkflowAsyncStartFailure exercised destination error handling and recovery. Rule entry tests separately checked source park and complete states. No live provider outage was induced.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/orchestrator"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/orchestrator": "d9db998c6d17007bb7301b3d2901daea9f96674df3b17b8a60f57f102f4f19de"
    }
  },
  {
    "id": "contract",
    "attempt": 5,
    "resolution": "Rechecked after rebasing onto newer dependency-launch and pull-limit changes.",
    "revision": "91382c1f19d8dde3727706ed353d52f14d5866b8",
    "digest": "faac1a2e09fd4cd1d6c148bda9197b4e158b7cfd62e65bfd580a01622229ff96",
    "observed": "Model and controller checks accepted valid declarations and rejected invalid updates atomically.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/packages"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/packages": "897cd9dd8a37c27e59ab188be664a935361742646ec67d9f92778a86d2dff25a"
    }
  },
  {
    "id": "match-and-fallback",
    "attempt": 5,
    "resolution": "Rechecked after rebasing onto newer dependency-launch and pull-limit changes.",
    "revision": "91382c1f19d8dde3727706ed353d52f14d5866b8",
    "digest": "faac1a2e09fd4cd1d6c148bda9197b4e158b7cfd62e65bfd580a01622229ff96",
    "observed": "Codex and Claude selected opposite profiles. A miss kept the normal profile or the task replacement. A match beat the creation-time replacement.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/orchestrator"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/orchestrator": "a4413b134aa1a1f69fbb61c61f68f20eadd39bae86315488fe2faf3311f90ef9"
    }
  },
  {
    "id": "first-step-stable",
    "attempt": 5,
    "resolution": "Rechecked after rebasing onto newer dependency-launch and pull-limit changes.",
    "revision": "91382c1f19d8dde3727706ed353d52f14d5866b8",
    "digest": "faac1a2e09fd4cd1d6c148bda9197b4e158b7cfd62e65bfd580a01622229ff96",
    "observed": "The recorded agent and its step were stored once and stayed unchanged when a later session ran. The start step and tasks without a recorded agent skipped rules.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/orchestrator",
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/repository"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/orchestrator": "a4413b134aa1a1f69fbb61c61f68f20eadd39bae86315488fe2faf3311f90ef9",
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/repository": "fd332604e59497ba3915284d8856ab5b995273edf0298b83a4e80b54658fc5d1"
    }
  },
  {
    "id": "readers-agree",
    "attempt": 5,
    "resolution": "Rechecked after rebasing onto newer dependency-launch and pull-limit changes.",
    "revision": "91382c1f19d8dde3727706ed353d52f14d5866b8",
    "digest": "faac1a2e09fd4cd1d6c148bda9197b4e158b7cfd62e65bfd580a01622229ff96",
    "observed": "Task, effective workflow profile and preview resolved the same winner. The ensure, target and handler suites passed against the shared resolver.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/orchestrator",
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/packages"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/orchestrator": "a4413b134aa1a1f69fbb61c61f68f20eadd39bae86315488fe2faf3311f90ef9",
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/packages": "897cd9dd8a37c27e59ab188be664a935361742646ec67d9f92778a86d2dff25a"
    }
  },
  {
    "id": "fail-visible",
    "attempt": 5,
    "resolution": "Rechecked after rebasing onto newer dependency-launch and pull-limit changes.",
    "revision": "91382c1f19d8dde3727706ed353d52f14d5866b8",
    "digest": "faac1a2e09fd4cd1d6c148bda9197b4e158b7cfd62e65bfd580a01622229ff96",
    "observed": "Ambiguous family resolution produced an error. The entry and switch suites exercised preflight rejection before session changes.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/orchestrator"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/orchestrator": "a4413b134aa1a1f69fbb61c61f68f20eadd39bae86315488fe2faf3311f90ef9"
    }
  },
  {
    "id": "completing-step-miss",
    "attempt": 5,
    "resolution": "Rechecked after rebasing onto newer dependency-launch and pull-limit changes.",
    "revision": "91382c1f19d8dde3727706ed353d52f14d5866b8",
    "digest": "faac1a2e09fd4cd1d6c148bda9197b4e158b7cfd62e65bfd580a01622229ff96",
    "observed": "Completion and preview returned no profile override for a miss or unknown family, and profile C for a match. Completion tests covered session retention.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/orchestrator"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/orchestrator": "a4413b134aa1a1f69fbb61c61f68f20eadd39bae86315488fe2faf3311f90ef9"
    }
  },
  {
    "id": "preview-matches-move",
    "attempt": 5,
    "resolution": "Rechecked after rebasing onto newer dependency-launch and pull-limit changes.",
    "revision": "91382c1f19d8dde3727706ed353d52f14d5866b8",
    "digest": "faac1a2e09fd4cd1d6c148bda9197b4e158b7cfd62e65bfd580a01622229ff96",
    "observed": "With two parked candidates, preflight and entry selected the predicted session or created a fresh one under both source policies.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/orchestrator"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/orchestrator": "a4413b134aa1a1f69fbb61c61f68f20eadd39bae86315488fe2faf3311f90ef9"
    }
  },
  {
    "id": "profile-eligibility",
    "attempt": 5,
    "resolution": "Rechecked after rebasing onto newer dependency-launch and pull-limit changes.",
    "revision": "91382c1f19d8dde3727706ed353d52f14d5866b8",
    "digest": "faac1a2e09fd4cd1d6c148bda9197b4e158b7cfd62e65bfd580a01622229ff96",
    "observed": "Preflight and entry rejected missing, deleted and foreign profiles without changing stored sessions. Disabled targets passed only for reuse.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/orchestrator"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/orchestrator": "a4413b134aa1a1f69fbb61c61f68f20eadd39bae86315488fe2faf3311f90ef9"
    }
  },
  {
    "id": "launch-failure",
    "attempt": 5,
    "resolution": "Rechecked after rebasing onto newer dependency-launch and pull-limit changes.",
    "revision": "91382c1f19d8dde3727706ed353d52f14d5866b8",
    "digest": "faac1a2e09fd4cd1d6c148bda9197b4e158b7cfd62e65bfd580a01622229ff96",
    "observed": "WorkflowAsyncStartFailure exercised destination error handling and recovery. Rule entry tests separately checked source park and complete states. No live provider outage was induced.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/orchestrator"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/orchestrator": "a4413b134aa1a1f69fbb61c61f68f20eadd39bae86315488fe2faf3311f90ef9"
    }
  },
  {
    "id": "contract",
    "attempt": 6,
    "resolution": "Rechecked after the conversation source fixes, the step editor redesign and a rebase.",
    "revision": "a1bdc0dc24fb4d70a00b0a3134cea8693bc5eb3e",
    "digest": "bfca553d99bedece637361a64850b168b1e4644cdbed1b8fb8283b453829ec10",
    "observed": "Model and controller checks accepted valid declarations and rejected invalid updates atomically.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/packages"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/packages": "071cfb89510277dc01c183e603e5df60225c9a784eb7f8680d4ceb182dad771d"
    }
  },
  {
    "id": "match-and-fallback",
    "attempt": 6,
    "resolution": "Rechecked after the conversation source fixes, the step editor redesign and a rebase.",
    "revision": "a1bdc0dc24fb4d70a00b0a3134cea8693bc5eb3e",
    "digest": "bfca553d99bedece637361a64850b168b1e4644cdbed1b8fb8283b453829ec10",
    "observed": "Codex and Claude selected opposite profiles. A miss kept the normal profile or the task replacement. A match beat the creation-time replacement.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/orchestrator"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/orchestrator": "ec94872bd0c58f70dfadcd408547f2919298c2d6db87e517f4782de4ca876330"
    }
  },
  {
    "id": "first-step-stable",
    "attempt": 6,
    "resolution": "Rechecked after the conversation source fixes, the step editor redesign and a rebase.",
    "revision": "a1bdc0dc24fb4d70a00b0a3134cea8693bc5eb3e",
    "digest": "bfca553d99bedece637361a64850b168b1e4644cdbed1b8fb8283b453829ec10",
    "observed": "The recorded agent and its step were stored once and stayed unchanged when a later session ran. The start step and tasks without a recorded agent skipped rules.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/orchestrator",
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/repository"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/orchestrator": "ec94872bd0c58f70dfadcd408547f2919298c2d6db87e517f4782de4ca876330",
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/repository": "9bf6cc4ef0346edcfb475b307d2205347325dd53f326a58c27552e93e3cf69c2"
    }
  },
  {
    "id": "readers-agree",
    "attempt": 6,
    "resolution": "Rechecked after the conversation source fixes, the step editor redesign and a rebase.",
    "revision": "a1bdc0dc24fb4d70a00b0a3134cea8693bc5eb3e",
    "digest": "bfca553d99bedece637361a64850b168b1e4644cdbed1b8fb8283b453829ec10",
    "observed": "Task, effective workflow profile and preview resolved the same winner. The ensure, target and handler suites passed against the shared resolver.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/orchestrator",
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/packages"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/orchestrator": "ec94872bd0c58f70dfadcd408547f2919298c2d6db87e517f4782de4ca876330",
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/packages": "071cfb89510277dc01c183e603e5df60225c9a784eb7f8680d4ceb182dad771d"
    }
  },
  {
    "id": "fail-visible",
    "attempt": 6,
    "resolution": "Rechecked after the conversation source fixes, the step editor redesign and a rebase.",
    "revision": "a1bdc0dc24fb4d70a00b0a3134cea8693bc5eb3e",
    "digest": "bfca553d99bedece637361a64850b168b1e4644cdbed1b8fb8283b453829ec10",
    "observed": "Ambiguous family resolution produced an error. The entry and switch suites exercised preflight rejection before session changes.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/orchestrator"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/orchestrator": "ec94872bd0c58f70dfadcd408547f2919298c2d6db87e517f4782de4ca876330"
    }
  },
  {
    "id": "completing-step-miss",
    "attempt": 6,
    "resolution": "Rechecked after the conversation source fixes, the step editor redesign and a rebase.",
    "revision": "a1bdc0dc24fb4d70a00b0a3134cea8693bc5eb3e",
    "digest": "bfca553d99bedece637361a64850b168b1e4644cdbed1b8fb8283b453829ec10",
    "observed": "Completion and preview returned no profile override for a miss or unknown family, and profile C for a match. Completion tests covered session retention.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/orchestrator"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/orchestrator": "ec94872bd0c58f70dfadcd408547f2919298c2d6db87e517f4782de4ca876330"
    }
  },
  {
    "id": "preview-matches-move",
    "attempt": 6,
    "resolution": "Rechecked after the conversation source fixes, the step editor redesign and a rebase.",
    "revision": "a1bdc0dc24fb4d70a00b0a3134cea8693bc5eb3e",
    "digest": "bfca553d99bedece637361a64850b168b1e4644cdbed1b8fb8283b453829ec10",
    "observed": "With two parked candidates, preflight and entry selected the predicted session or created a fresh one under both source policies.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/orchestrator"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/orchestrator": "ec94872bd0c58f70dfadcd408547f2919298c2d6db87e517f4782de4ca876330"
    }
  },
  {
    "id": "profile-eligibility",
    "attempt": 6,
    "resolution": "Rechecked after the conversation source fixes, the step editor redesign and a rebase.",
    "revision": "a1bdc0dc24fb4d70a00b0a3134cea8693bc5eb3e",
    "digest": "bfca553d99bedece637361a64850b168b1e4644cdbed1b8fb8283b453829ec10",
    "observed": "Preflight and entry rejected missing, deleted and foreign profiles without changing stored sessions. Disabled targets passed only for reuse.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/orchestrator"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/orchestrator": "ec94872bd0c58f70dfadcd408547f2919298c2d6db87e517f4782de4ca876330"
    }
  },
  {
    "id": "launch-failure",
    "attempt": 6,
    "resolution": "Rechecked after the conversation source fixes, the step editor redesign and a rebase.",
    "revision": "a1bdc0dc24fb4d70a00b0a3134cea8693bc5eb3e",
    "digest": "bfca553d99bedece637361a64850b168b1e4644cdbed1b8fb8283b453829ec10",
    "observed": "WorkflowAsyncStartFailure exercised destination error handling and recovery. Rule entry tests separately checked source park and complete states. No live provider outage was induced.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/orchestrator"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/orchestrator": "ec94872bd0c58f70dfadcd408547f2919298c2d6db87e517f4782de4ca876330"
    }
  }
]
```
