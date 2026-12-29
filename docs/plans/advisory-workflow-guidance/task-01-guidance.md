---
id: "01-guidance"
specification_version: 1
title: Scope workflow guidance to progression
status: done
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-TASKS-WORKFLOW-EXPLICIT-COMPLETION-SIGNAL-001
acceptance_criteria:
  - AC-TASKS-WORKFLOW-EXPLICIT-COMPLETION-SIGNAL-001.10
system_design:
  - ../../specs/tasks/system-design/workflow-explicit-completion-signal.md
---

# Task 01. Scope workflow guidance to progression

## Summary

Separate the work requested by the user from the conditions for advancing
a task. Cover both the manual refusal and all shared prompt branches.

## In scope

Extend TestCompletionPolicyContext first. Capture the failure, then update
the shared opening and manual branch in CompletionContext.

## Out of scope

Workflow settings, transitions, tool enforcement, dispatch and provider behavior.

## Acceptance

- The common text directs agents to follow requests regardless of step and replaces only earlier generated progression guidance.
- Manual Analysis assigns movement to the user, forbids signaling and omits the instruction to wait.
- Only eligible signal owners receive the completion directive and discovery instructions.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/sysprompt/completion_policy.go","apps/backend/internal/sysprompt/completion_policy_test.go","apps/backend/internal/sysprompt/sysprompt.go",".changelog/pr-6413.json","docs/public/workflow-tips.md"],"scenarios":[{"id":"progression","ac":["AC-TASKS-WORKFLOW-EXPLICIT-COMPLETION-SIGNAL-001.10"],"owner":"01-guidance","setup":"Use manual Analysis and the existing policy matrix with and without ownership restrictions.","action":"Render guidance for a follow-up asking to implement the plan and stop, then compare every mode including unavailable.","expected":"Every block separates requested work from progression. Manual Analysis leaves movement to the user without a wait directive. Only eligible owners get signal instructions.","check":"TestCompletionPolicyContext, TestCompletionPolicyContextManualAnalysis and TestCompletionPolicyContextDiscovery via the verification command. Verify the public guidance and validate the release highlight.","surfaces":[]}]}
```

## Verification

Record the failing and passing output for progression. Inspect the manual
block alongside “Implement everything in the plan and then stop” for any
remaining requirement to change steps first.

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/sysprompt -run '^TestCompletionPolicyContext(ManualAnalysis|Discovery)?$' -count=1)
```

## Files likely touched

- `apps/backend/internal/sysprompt/completion_policy.go`
- `apps/backend/internal/sysprompt/completion_policy_test.go`

## Dependencies

None.

## Risks

A rule appended after the owner return would miss eligible signal sessions.
Check the shared scope inside the existing loop.

## Parallelism

Sequential.

## Inputs

Use the linked design's progression section and the existing policy matrix.

## Results

The regression failed on the original renderer and passed after the wording change. The full sysprompt package also passed.

```json
[{"id": "progression", "attempt": 1, "revision": "774ada2d9302dbb1514a8666312a9f4d5b05c987 (working tree)", "digest": "b355d40de5dcc5b1d85ecf21e379313c2734bbe7cd163a89360a936e9cfbcb98", "observed": "The extended matrix passed for every mode. Manual Analysis leaves movement to the user and withholds the signal.", "evidence": ["/root/.cache/kdev-control/runs/advisory-workflow-guidance-0e1/green.log"], "sha256": {"/root/.cache/kdev-control/runs/advisory-workflow-guidance-0e1/green.log": "217e97b1dc281a2bad81d8fd8cabe835bc2b607348938622a921291352c89f8b"}, "verdict": "pass"}, {"id": "progression", "attempt": 2, "resolution": "Reran the policy regression after clarifying the workflow guide and requirement.", "revision": "4b3c66de3052a4945e1ab27266a047bbf93b4db1", "digest": "3957b87920a672d6984588a1596256340460ac9f5f8f70aae4ebe308698beb6e", "observed": "The prompt tests passed after the specification and workflow guide corrections.", "evidence": ["/root/.cache/kdev-control/runs/advisory-workflow-guidance-0e1/review-fixup.log"], "sha256": {"/root/.cache/kdev-control/runs/advisory-workflow-guidance-0e1/review-fixup.log": "4d16c811e16a8bdf889c0d5ff6189c8b4479836d1cfcd19580e622cfd7a64f6e"}, "verdict": "pass"}]
```
