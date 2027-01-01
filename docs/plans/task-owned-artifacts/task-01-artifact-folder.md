---
id: 01-artifact-folder
specification_version: 1
title: Publish and use the task artifact folder
status: done
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements: [REQ-TASKS-ARTIFACTS-001]
acceptance_criteria: ["AC-TASKS-ARTIFACTS-001.1", "AC-TASKS-ARTIFACTS-001.2", "AC-TASKS-ARTIFACTS-001.3", "AC-TASKS-ARTIFACTS-001.8", "AC-TASKS-ARTIFACTS-001.9", "AC-TASKS-ARTIFACTS-001.10"]
system_design: [../../specs/tasks/system-design/task-artifacts.md]
---

# Task 01: Publish and use the task artifact folder

## Summary

Worktree agents receive the folder, repository tools and guidance use it, and
interrupted isolated instances are reclaimed.

## In scope

Launch environment, path resolvers, evidence writers and validators, stale
instance reclaim, skills, documentation and CI wiring.

## Out of scope

Deletion cleanup, temp variables and other executors.

## Acceptance

- Only worktree launches carry the variable.
- Tools follow the set, unset and invalid cases.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/agent/runtime/lifecycle/task_artifacts_env.go","apps/backend/internal/agent/runtime/lifecycle/task_artifacts_env_test.go","apps/backend/internal/agent/runtime/lifecycle/manager_startup.go","apps/backend/internal/agent/runtime/lifecycle/environment_resolution.go","apps/backend/internal/agent/runtime/lifecycle/manager_passthrough.go","apps/backend/internal/system/storage/workspaces/marker.go","scripts/task-artifacts.mjs","scripts/task_artifacts.py","scripts/task-artifacts.test.mjs","scripts/task_artifacts.test.py","scripts/handoff_fixture.py","TOOLING-GUIDANCE.md","docs/decisions/2026-12-29-task-artifact-ownership.md","docs/public/operations.md",".agents/skills/control-kandev/SKILL.md",".agents/skills/planner-orchestration/SKILL.md",".agents/skills/feature-workflow/references/review-report.md","docs/specs/guide/plans-and-work-orders.md","scripts/kdev-control.mjs","scripts/kdev-control.test.mjs","scripts/dev-isolated","scripts/review-capture.mjs","scripts/review-handoff.py","scripts/review-handoff.test.py","scripts/plan.py","scripts/plan.test.py","scripts/runtime-efficiency.py","scripts/verification-tools.test.py",".github/workflows/lint-harness-files.yml","apps/backend/internal/agent/runtime/lifecycle/manager_launch.go"],"scenarios":[{"id":"launch-env","ac":["AC-TASKS-ARTIFACTS-001.1","AC-TASKS-ARTIFACTS-001.9"],"owner":"01-artifact-folder","setup":"marked task root with a checkout","action":"build launch environments","expected":"only worktree launches carry the sibling folder","check":"go test ./internal/agent/runtime/lifecycle -run TaskArtifacts","surfaces":[]},{"id":"tool-paths","ac":["AC-TASKS-ARTIFACTS-001.2","AC-TASKS-ARTIFACTS-001.3","AC-TASKS-ARTIFACTS-001.8","AC-TASKS-ARTIFACTS-001.10"],"owner":"01-artifact-folder","setup":"valid, unset and invalid folders and a dead instance","action":"run resolvers, writers and validators","expected":"writes follow the rule and only a dead instance is reclaimed","check":"node --test scripts/task-artifacts.test.mjs scripts/kdev-control.test.mjs; python3 scripts/task_artifacts.test.py; python3 scripts/plan.test.py; python3 scripts/review-handoff.test.py","surfaces":[]}]}
```

## Verification

```bash
(cd apps/backend && go test -trimpath ./internal/agent/runtime/lifecycle -run TaskArtifacts)
node --test scripts/task-artifacts.test.mjs scripts/kdev-control.test.mjs
python3 scripts/task_artifacts.test.py
python3 scripts/plan.test.py
python3 scripts/review-handoff.test.py
```

## Files likely touched

The scenario inputs, skill files and public documentation.

## Dependencies

None.

## Risks

A bad path must not fall back to a global write.

## Parallelism

`sequential`

## Inputs

Requirements, system design and existing script tests.

## Results

```json
[{"id": "launch-env", "attempt": 1, "revision": "1373a115a3+dirty", "digest": "d58582e0a078da4b80955d215da3c4058c2a7e4f111c0bd8dd9816efc3147853", "observed": "Only marked worktree launches carry the folder; no new lifecycle failures", "evidence": ["/Users/cfl12/.cache/kdev-control/runs/task-artifacts-impl/launch-env.txt"], "sha256": {"/Users/cfl12/.cache/kdev-control/runs/task-artifacts-impl/launch-env.txt": "c942d45313da9e55add93d4348c81bac59bd5d772e53cc20adbe4841e23e2dd5"}, "verdict": "pass"}, {"id": "tool-paths", "attempt": 1, "revision": "1373a115a3+dirty", "digest": "d58582e0a078da4b80955d215da3c4058c2a7e4f111c0bd8dd9816efc3147853", "observed": "Path rule and reclaim tests pass; two maintenance tests fail on main too", "evidence": ["/Users/cfl12/.cache/kdev-control/runs/task-artifacts-impl/tool-paths.txt"], "sha256": {"/Users/cfl12/.cache/kdev-control/runs/task-artifacts-impl/tool-paths.txt": "5bbeda27a5cec7f84965bd897009db372728c6468ba8ce5ce7e2c79fb1075247"}, "verdict": "pass"}, {"id": "launch-env", "attempt": 2, "revision": "1373a115a3+dirty", "digest": "ef7590cf515df43874a901c3bbff11f2d016cab302034dd98bbaeeee5ca57dc7", "observed": "Scenario tests pass; remaining failures also occur without this change", "evidence": ["/Users/cfl12/.cache/kdev-control/runs/task-artifacts-impl/launch-env-2.txt"], "sha256": {"/Users/cfl12/.cache/kdev-control/runs/task-artifacts-impl/launch-env-2.txt": "4573b027586e08629cebacfa19084cb85ba4741c16454f89a5caaebb5fdf8f9c"}, "verdict": "pass", "resolution": "Verification commands were added to the order, so the checks were rerun"}, {"id": "tool-paths", "attempt": 2, "revision": "1373a115a3+dirty", "digest": "ef7590cf515df43874a901c3bbff11f2d016cab302034dd98bbaeeee5ca57dc7", "observed": "Scenario tests pass; remaining failures also occur without this change", "evidence": ["/Users/cfl12/.cache/kdev-control/runs/task-artifacts-impl/tool-paths-2.txt"], "sha256": {"/Users/cfl12/.cache/kdev-control/runs/task-artifacts-impl/tool-paths-2.txt": "74dcb3ff793ff0c59a6c1cdb431ac14e5494976f050aae88e557788ac2fe018a"}, "verdict": "pass", "resolution": "Verification commands were added to the order, so the checks were rerun"}, {"id": "launch-env", "attempt": 3, "revision": "17b2a2e9e0+dirty", "digest": "51f5862acd678b5fc4c1189500cc5a5dbe3f723b7c97272fced2dd35a6a25b34", "observed": "Focused lifecycle and script checks pass; two maintenance tests fail on main too", "evidence": ["/Users/cfl12/.cache/kdev-control/runs/task-artifacts-impl/launch-env-3.txt"], "sha256": {"/Users/cfl12/.cache/kdev-control/runs/task-artifacts-impl/launch-env-3.txt": "edbe53f5aec22bb905c2e33a9c526b6a30069c8af0c5e8b0c96d07499392c448"}, "verdict": "pass", "resolution": "Rechecked after the abandoned-instance guard changed to fail safe on unreadable process tables"}, {"id": "tool-paths", "attempt": 3, "revision": "17b2a2e9e0+dirty", "digest": "51f5862acd678b5fc4c1189500cc5a5dbe3f723b7c97272fced2dd35a6a25b34", "observed": "Focused lifecycle and script checks pass; two maintenance tests fail on main too", "evidence": ["/Users/cfl12/.cache/kdev-control/runs/task-artifacts-impl/tool-paths-3.txt"], "sha256": {"/Users/cfl12/.cache/kdev-control/runs/task-artifacts-impl/tool-paths-3.txt": "47b526713da38638b12839c139a35565762cddba225958f30881b4e2529ff576"}, "verdict": "pass", "resolution": "Rechecked after the abandoned-instance guard changed to fail safe on unreadable process tables"}, {"id": "launch-env", "attempt": 4, "revision": "edbf14f79e+dirty", "digest": "71d132d3bce3a1724b14a39a16ced382aa4e6f81ad999c7470ee80796be2d0e6", "observed": "Lifecycle TaskArtifacts tests pass; output and instance folders refuse links; two maintenance tests fail on main too (inventory drift)", "evidence": ["/Users/cfl12/.cache/kdev-control/runs/task-artifacts-impl/launch-env-4.txt"], "sha256": {"/Users/cfl12/.cache/kdev-control/runs/task-artifacts-impl/launch-env-4.txt": "671d0c798cf98d0c38a0c1779358b64440ebfb0faacee5a875e2fbff12b9f41c"}, "verdict": "pass", "resolution": "Rechecked after the instance folder moved into the task folder, the symlink refusal, and the Linux process-owner guard changed"}, {"id": "tool-paths", "attempt": 4, "revision": "edbf14f79e+dirty", "digest": "71d132d3bce3a1724b14a39a16ced382aa4e6f81ad999c7470ee80796be2d0e6", "observed": "Path, symlink, instance guard and reclaim tests pass; the same two inventory-drift maintenance tests fail on main too", "evidence": ["/Users/cfl12/.cache/kdev-control/runs/task-artifacts-impl/tool-paths-4.txt"], "sha256": {"/Users/cfl12/.cache/kdev-control/runs/task-artifacts-impl/tool-paths-4.txt": "a5af78350daa7ba3a12d2f39332c2da770bdea60cf6358c5706c4c67fe8af048"}, "verdict": "pass", "resolution": "Rechecked after the instance folder moved into the task folder, the symlink refusal, and the Linux process-owner guard changed"}, {"id": "launch-env", "attempt": 5, "revision": "238d61a8f5+dirty", "digest": "8ee45af6e0e38f56a095464d8df2185e7958207a293a88cadb0911f945b1dd30", "observed": "Lifecycle TaskArtifacts tests pass", "evidence": ["/Users/cfl12/.cache/kdev-control/runs/task-artifacts-impl/launch-env-5.txt"], "sha256": {"/Users/cfl12/.cache/kdev-control/runs/task-artifacts-impl/launch-env-5.txt": "3ed0de98ba1d1cad42229be3a4722b4a164e53b522d103a246e9958f0376b884"}, "verdict": "pass", "resolution": "Rechecked after the Linux process-table test was made independent of host processes"}, {"id": "tool-paths", "attempt": 5, "revision": "238d61a8f5+dirty", "digest": "8ee45af6e0e38f56a095464d8df2185e7958207a293a88cadb0911f945b1dd30", "observed": "Path, symlink, instance guard and reclaim tests pass; Linux process-table check no longer depends on host processes; the two inventory-drift maintenance tests fail on main too", "evidence": ["/Users/cfl12/.cache/kdev-control/runs/task-artifacts-impl/tool-paths-5.txt"], "sha256": {"/Users/cfl12/.cache/kdev-control/runs/task-artifacts-impl/tool-paths-5.txt": "a67da5113a2dd608e49c0845847397835db5222d6d9dbf7337899cd683def6e3"}, "verdict": "pass", "resolution": "Rechecked after the Linux process-table test was made independent of host processes"}, {"id": "launch-env", "attempt": 6, "revision": "238d61a8f5+dirty", "digest": "a4e59f7d20d04369d31c2974fd5f407a9b46cc3febaa550877511cbf1777ea39", "observed": "Lifecycle TaskArtifacts tests pass, including the prepared-workspace path", "evidence": ["/Users/cfl12/.cache/kdev-control/runs/task-artifacts-impl/launch-env-6.txt"], "sha256": {"/Users/cfl12/.cache/kdev-control/runs/task-artifacts-impl/launch-env-6.txt": "4bf49e144d2d7bb13fd6270291e87dc0fe807f31938a33a62e56f4ddc8f8a340"}, "verdict": "pass", "resolution": "Rechecked after the Linux process-table test was made independent of host processes and the lifecycle wiring changed"}, {"id": "tool-paths", "attempt": 6, "revision": "238d61a8f5+dirty", "digest": "a4e59f7d20d04369d31c2974fd5f407a9b46cc3febaa550877511cbf1777ea39", "observed": "Path, symlink, instance guard, reclaim and cross-task proof tests pass; the two inventory-drift maintenance tests fail on main too", "evidence": ["/Users/cfl12/.cache/kdev-control/runs/task-artifacts-impl/tool-paths-6.txt"], "sha256": {"/Users/cfl12/.cache/kdev-control/runs/task-artifacts-impl/tool-paths-6.txt": "6818b90fdca91aba76a641fccff8a6a8131249ed3c56883ed86fc0a51ede1022"}, "verdict": "pass", "resolution": "Rechecked after the Linux process-table test was made independent of host processes and the lifecycle wiring changed"}]
```
