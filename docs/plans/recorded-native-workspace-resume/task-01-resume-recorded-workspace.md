---
id: "01-resume-recorded-workspace"
specification_version: 1
title: "Resume in the recorded workspace"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-HARNESS-SESSION-CONTINUITY-004
acceptance_criteria:
  - AC-AGENTS-HARNESS-SESSION-CONTINUITY-004.3
system_design:
  - ../../specs/agents/system-design/harness-session-continuity.md
---

# Task 01: Resume in the recorded workspace

## Summary

Select the native resume directory from the committed harness generation in both
cold resume and workspace-only reconstruction. Sessions that already fail with
`native_state_missing` recover on their next resume if their state is intact.

## In scope

- Add the pure resolver and its table test.
- Select the recorded directory after the resume request resolves its native conversation.
- Carry the selected path and layout through the launch request to the
  preparer, and block a path that fails the design's checks.
- Recreate a workspace-only execution that is in another directory.
- Keep the selected layout out of the shared environment row.
- Apply it in `GetWorkspaceInfoForSession`.

## Out of scope

- Re-adopted executions, which belong to Task 02.
- Promotion writes, model switch, migrations and UI.

## Acceptance

- The agent process starts in the recorded task root or first worktree, whatever
  the environment's path, stored layout or current `tasks_base_path` says.
- An unusable selected path starts no process and returns `workspace_incompatible`. An authorized branch replacement can recreate the task root or use the replacement repository directory.
- Later worktrees, adopted checkouts, missing generations, fresh start, context continuation,
  agent projects and non-Worktree executors keep their current directory.

## Scenarios

```json
{"version":1,"inputs":[".changelog/pr-6416.json","apps/backend/internal/backendapp/adapters_native_workspace_test.go","apps/backend/internal/agent/runtime/lifecycle/env_preparer.go","apps/backend/internal/agent/runtime/lifecycle/env_preparer_worktree.go","apps/backend/internal/agent/runtime/lifecycle/manager_launch.go","apps/backend/internal/agent/runtime/lifecycle/native_workspace_launch_test.go","apps/backend/internal/agent/runtime/lifecycle/types.go","apps/backend/internal/agent/runtime/lifecycle/workspace_profile_slots_promotion.go","apps/backend/internal/agent/runtime/lifecycle/workspace_source_layout.go","apps/backend/internal/backendapp/adapters.go","apps/backend/internal/backendapp/adapters_test.go","apps/backend/internal/orchestrator/executor/executor.go","apps/backend/internal/orchestrator/executor/executor_environment_reuse.go","apps/backend/internal/orchestrator/executor/executor_execute.go","apps/backend/internal/orchestrator/executor/executor_resume.go","apps/backend/internal/orchestrator/executor/executor_resume_native_workspace_test.go","apps/backend/internal/task/models/native_workspace.go","apps/backend/internal/task/models/native_workspace_test.go","apps/backend/internal/task/service/service_turns.go","apps/backend/internal/task/service/workspace_info_native_workspace_test.go"],"scenarios":[{"id":"resolver","ac":["AC-AGENTS-HARNESS-SESSION-CONTINUITY-004.3"],"owner":"01-resume-recorded-workspace","setup":"root, first-worktree, later-worktree, adopted, foreign and missing recorded directories; agent project and non-Worktree environments","action":"resolve the native workspace","expected":"only the owned root and first worktree are selected","check":"go test task/models","surfaces":[]},{"id":"cold-resume","ac":["AC-AGENTS-HARNESS-SESSION-CONTINUITY-004.3"],"owner":"01-resume-recorded-workspace","setup":"two-repository environment with a stale repository layout, with its path at the root and then at the first worktree; generations at the root and at the first worktree","action":"resume each session twice","expected":"each request carries the recorded path and matching layout, and the stored layout is unchanged","check":"go test orchestrator/executor","surfaces":[]},{"id":"process-directory","ac":["AC-AGENTS-HARNESS-SESSION-CONTINUITY-004.3"],"owner":"01-resume-recorded-workspace","setup":"real preparer with two retained worktrees, a stale layout and a tasks base path that changed after creation","action":"launch with the selected path, then with a missing and a non-containing path","expected":"the executor create request uses the selected path; both invalid paths return workspace_incompatible and create no process","check":"go test agent/runtime/lifecycle","surfaces":[]},{"id":"promotion","ac":["AC-AGENTS-HARNESS-SESSION-CONTINUITY-004.3"],"owner":"01-resume-recorded-workspace","setup":"workspace-only executions in the selected directory and in another one","action":"launch the resume","expected":"the first is promoted and the second is recreated in the selected directory","check":"go test agent/runtime/lifecycle","surfaces":[]},{"id":"bypass","ac":["AC-AGENTS-HARNESS-SESSION-CONTINUITY-004.3"],"owner":"01-resume-recorded-workspace","setup":"table of fresh start, context continuation, agent project, local and container executors, and an adopted checkout","action":"resume each session","expected":"no native path is sent and the requested layout and path match the behavior before the change","check":"go test orchestrator/executor","surfaces":[]},{"id":"siblings","ac":["AC-AGENTS-HARNESS-SESSION-CONTINUITY-004.3"],"owner":"01-resume-recorded-workspace","setup":"one environment shared by sessions recorded at the root and the first worktree and by one without a generation","action":"resume them alternately for two rounds","expected":"recorded sessions keep their own directory, the other session keeps its stored-layout directory, and the stored layout never changes","check":"go test orchestrator/executor","surfaces":[]},{"id":"workspace-reopen","ac":["AC-AGENTS-HARNESS-SESSION-CONTINUITY-004.3"],"owner":"01-resume-recorded-workspace","setup":"persisted generation whose directory differs from the environment path","action":"read workspace info for the session","expected":"the path and layout match the recorded directory and all repositories remain listed","check":"go test task/service with SQLite","surfaces":[]},{"id":"branch-replacement","ac":["AC-AGENTS-HARNESS-SESSION-CONTINUITY-004.3"],"owner":"01-resume-recorded-workspace","surfaces":[],"setup":"a deleted checkout and branch, separately recorded at the repository and task root","action":"resume with branch replacement authorized","expected":"the replacement checkout supplies the repository directory, and preparation recreates the recorded root for a task-root session","check":"TestResumeBranchReplacementNativeWorkspace and TestLaunchBranchReplacementNativeWorkspace"},{"id":"sibling-path-collision","ac":["AC-AGENTS-HARNESS-SESSION-CONTINUITY-004.3"],"owner":"01-resume-recorded-workspace","surfaces":[],"setup":"the first worktree contains a directory with the second repository's name","action":"resume in the first worktree using projected workspace info","expected":"admission validates the actual sibling checkout and starts the runtime in the first worktree","check":"TestLaunchUsesNativeWorkspacePath/retained_first_checkout"},{"id":"adopted-sibling","ac":["AC-AGENTS-HARNESS-SESSION-CONTINUITY-004.3"],"owner":"01-resume-recorded-workspace","setup":"a first-worktree recording and a sibling with a valid adoption receipt","action":"admit native launch from the first worktree","expected":"the sibling adoption is validated against the owned task root and launch admission succeeds","check":"TestNativeWorkspaceAdmissionAcceptsAdoptedSibling","surfaces":[]}]}
```

## Verification

Write `TestResumeSessionUsesRecordedNativeWorkspace` first and record its
failure. The most likely mistake is asserting only the request:
`process-directory` checks what the process receives. Use subtests in the
existing table style. Run from the repository root:

```bash
(cd apps/backend && go test -trimpath -race -tags fts5 ./internal/task/models -run '^TestResolveNativeWorkspace$' -count=1)
(cd apps/backend && go test -trimpath -race -tags fts5 ./internal/orchestrator/executor -run 'Resume|PersistTaskEnvironment|WorkspacePath' -count=1)
(cd apps/backend && go test -trimpath -race -tags fts5 ./internal/agent/runtime/lifecycle ./internal/backendapp -run 'NativeWorkspace|WorktreePreparer|Promot|LaunchRequest' -count=1)
(cd apps/backend && go test -trimpath -race -tags fts5 ./internal/task/service -run 'WorkspaceInfo|RetainedLocal|RetainedDetached' -count=1)
git diff --check
```

CI owns the full backend suites and lint.

## Files likely touched

- `apps/backend/internal/task/models/native_workspace.go` (new)
- `apps/backend/internal/task/models/native_workspace_test.go` (new)
- `apps/backend/internal/orchestrator/executor/executor.go`
- `apps/backend/internal/orchestrator/executor/executor_resume.go`
- `apps/backend/internal/backendapp/adapters.go`
- `apps/backend/internal/agent/runtime/lifecycle/types.go`
- `apps/backend/internal/agent/runtime/lifecycle/env_preparer.go`
- `apps/backend/internal/agent/runtime/lifecycle/env_preparer_worktree.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_launch.go`
- `apps/backend/internal/agent/runtime/lifecycle/workspace_profile_slots_promotion.go`
- `apps/backend/internal/agent/runtime/lifecycle/native_workspace_launch_test.go` (new)
- `apps/backend/internal/orchestrator/executor/executor_resume_native_workspace_test.go` (new)
- `apps/backend/internal/task/service/service_turns.go`
- `apps/backend/internal/task/service/workspace_info_native_workspace_test.go` (new)

## Dependencies

None.

## Risks

- Storing the selected layout would move sibling sessions that have no
  committed generation.
- Inventory must be ordered by position to match the preparer's first worktree.

## Parallelism

`sequential`

## Inputs

- Design: Recorded workspace selection.
- `TaskSession.AgentWorkspacePath` and `taskSessionAgentWorkspaceSelect`.
- `setupLiveResumeTestFixture` and `newRetainedLocalProjectionFixture`.

## Results

The focused race checks passed after the adopted sibling correction. Earlier verification remains recorded below.

```json
[
  {
    "id": "resolver",
    "attempt": 1,
    "revision": "2da00cb156c77ab5abffc22e331c8e9a2ebe61d9",
    "digest": "216dda4bee92e760ba2dcea053de39ae9ac708aa1b7c77298a5062f00394b58c",
    "observed": "Selected the owned root and first worktree. Unsupported or foreign paths returned no selection.",
    "evidence": [
      ".kandev/native-workspace/verification.jsonl"
    ],
    "sha256": {
      ".kandev/native-workspace/verification.jsonl": "3f65e585595f55972ef5d8999229e4b36843df184908b382c963fa504627fce3"
    },
    "verdict": "pass"
  },
  {
    "id": "cold-resume",
    "attempt": 1,
    "revision": "2da00cb156c77ab5abffc22e331c8e9a2ebe61d9",
    "digest": "216dda4bee92e760ba2dcea053de39ae9ac708aa1b7c77298a5062f00394b58c",
    "observed": "Cold resume forwarded the recorded directory to lifecycle and persisted the workspace without changing the shared layout.",
    "evidence": [
      ".kandev/native-workspace/verification.jsonl"
    ],
    "sha256": {
      ".kandev/native-workspace/verification.jsonl": "3f65e585595f55972ef5d8999229e4b36843df184908b382c963fa504627fce3"
    },
    "verdict": "pass"
  },
  {
    "id": "process-directory",
    "attempt": 1,
    "revision": "2da00cb156c77ab5abffc22e331c8e9a2ebe61d9",
    "digest": "216dda4bee92e760ba2dcea053de39ae9ac708aa1b7c77298a5062f00394b58c",
    "observed": "The real Worktree preparer passed the recorded directory to runtime creation even with a different tasks base. Missing and unrelated paths returned workspace_incompatible without creating a runtime.",
    "evidence": [
      ".kandev/native-workspace/verification.jsonl"
    ],
    "sha256": {
      ".kandev/native-workspace/verification.jsonl": "3f65e585595f55972ef5d8999229e4b36843df184908b382c963fa504627fce3"
    },
    "verdict": "pass"
  },
  {
    "id": "promotion",
    "attempt": 1,
    "revision": "2da00cb156c77ab5abffc22e331c8e9a2ebe61d9",
    "digest": "216dda4bee92e760ba2dcea053de39ae9ac708aa1b7c77298a5062f00394b58c",
    "observed": "Reused the workspace-only helper with the matching directory and replaced the helper in a different directory.",
    "evidence": [
      ".kandev/native-workspace/verification.jsonl"
    ],
    "sha256": {
      ".kandev/native-workspace/verification.jsonl": "3f65e585595f55972ef5d8999229e4b36843df184908b382c963fa504627fce3"
    },
    "verdict": "pass"
  },
  {
    "id": "bypass",
    "attempt": 1,
    "revision": "2da00cb156c77ab5abffc22e331c8e9a2ebe61d9",
    "digest": "216dda4bee92e760ba2dcea053de39ae9ac708aa1b7c77298a5062f00394b58c",
    "observed": "Fresh starts, context continuation, agent projects, non-Worktree executors, workspace-only launches and adopted checkouts bypassed the recorded directory.",
    "evidence": [
      ".kandev/native-workspace/verification.jsonl"
    ],
    "sha256": {
      ".kandev/native-workspace/verification.jsonl": "3f65e585595f55972ef5d8999229e4b36843df184908b382c963fa504627fce3"
    },
    "verdict": "pass"
  },
  {
    "id": "siblings",
    "attempt": 1,
    "revision": "2da00cb156c77ab5abffc22e331c8e9a2ebe61d9",
    "digest": "216dda4bee92e760ba2dcea053de39ae9ac708aa1b7c77298a5062f00394b58c",
    "observed": "Two recorded siblings and a sibling without a generation kept their launch directories across alternating resumes and persistence.",
    "evidence": [
      ".kandev/native-workspace/verification.jsonl"
    ],
    "sha256": {
      ".kandev/native-workspace/verification.jsonl": "3f65e585595f55972ef5d8999229e4b36843df184908b382c963fa504627fce3"
    },
    "verdict": "pass"
  },
  {
    "id": "workspace-reopen",
    "attempt": 1,
    "revision": "2da00cb156c77ab5abffc22e331c8e9a2ebe61d9",
    "digest": "216dda4bee92e760ba2dcea053de39ae9ac708aa1b7c77298a5062f00394b58c",
    "observed": "SQLite workspace reconstruction projected the recorded directory and layout while keeping both repositories.",
    "evidence": [
      ".kandev/native-workspace/verification.jsonl"
    ],
    "sha256": {
      ".kandev/native-workspace/verification.jsonl": "3f65e585595f55972ef5d8999229e4b36843df184908b382c963fa504627fce3"
    },
    "verdict": "pass"
  },
  {
    "id": "resolver",
    "attempt": 2,
    "revision": "2da00cb156c77ab5abffc22e331c8e9a2ebe61d9",
    "digest": "26399203ada1b9aa787231cb37bf8e966b32be6ee8903977f87bc609c2ecf851",
    "observed": "Selected the owned root and first worktree. Unsupported or foreign paths returned no selection.",
    "evidence": [
      ".kandev/native-workspace/review-final.jsonl"
    ],
    "sha256": {
      ".kandev/native-workspace/review-final.jsonl": "a21514422a34bdf6b98bbb2e22494819a300f426b6ed5277fbea9da712480a54"
    },
    "verdict": "pass",
    "resolution": "Repeated the scenario after the review corrections and recorded the passing result for the updated package."
  },
  {
    "id": "cold-resume",
    "attempt": 2,
    "revision": "2da00cb156c77ab5abffc22e331c8e9a2ebe61d9",
    "digest": "26399203ada1b9aa787231cb37bf8e966b32be6ee8903977f87bc609c2ecf851",
    "observed": "Cold resume forwarded the recorded directory to lifecycle and persisted the workspace without changing the shared layout.",
    "evidence": [
      ".kandev/native-workspace/review-executor.jsonl",
      ".kandev/native-workspace/review-final.jsonl"
    ],
    "sha256": {
      ".kandev/native-workspace/review-executor.jsonl": "afd95a4d77de17af982f4ceeaabdc27f822a126b4b2ca4e821be47c7463e7948",
      ".kandev/native-workspace/review-final.jsonl": "a21514422a34bdf6b98bbb2e22494819a300f426b6ed5277fbea9da712480a54"
    },
    "verdict": "pass",
    "resolution": "Repeated the scenario after the review corrections and recorded the passing result for the updated package."
  },
  {
    "id": "process-directory",
    "attempt": 2,
    "revision": "2da00cb156c77ab5abffc22e331c8e9a2ebe61d9",
    "digest": "26399203ada1b9aa787231cb37bf8e966b32be6ee8903977f87bc609c2ecf851",
    "observed": "The real Worktree preparer passed the recorded directory to runtime creation even with a different tasks base. Invalid paths stopped before runtime creation.",
    "evidence": [
      ".kandev/native-workspace/review-final.jsonl"
    ],
    "sha256": {
      ".kandev/native-workspace/review-final.jsonl": "a21514422a34bdf6b98bbb2e22494819a300f426b6ed5277fbea9da712480a54"
    },
    "verdict": "pass",
    "resolution": "Repeated the scenario after the review corrections and recorded the passing result for the updated package."
  },
  {
    "id": "promotion",
    "attempt": 2,
    "revision": "2da00cb156c77ab5abffc22e331c8e9a2ebe61d9",
    "digest": "26399203ada1b9aa787231cb37bf8e966b32be6ee8903977f87bc609c2ecf851",
    "observed": "Reused the workspace-only helper with the matching directory and replaced the helper in a different directory.",
    "evidence": [
      ".kandev/native-workspace/review-final.jsonl"
    ],
    "sha256": {
      ".kandev/native-workspace/review-final.jsonl": "a21514422a34bdf6b98bbb2e22494819a300f426b6ed5277fbea9da712480a54"
    },
    "verdict": "pass",
    "resolution": "Repeated the scenario after the review corrections and recorded the passing result for the updated package."
  },
  {
    "id": "bypass",
    "attempt": 2,
    "revision": "2da00cb156c77ab5abffc22e331c8e9a2ebe61d9",
    "digest": "26399203ada1b9aa787231cb37bf8e966b32be6ee8903977f87bc609c2ecf851",
    "observed": "The production request builder bypassed the recorded directory for fresh starts, context continuation, agent projects, non-Worktree executors, workspace-only launches and adopted checkouts.",
    "evidence": [
      ".kandev/native-workspace/review-executor.jsonl"
    ],
    "sha256": {
      ".kandev/native-workspace/review-executor.jsonl": "afd95a4d77de17af982f4ceeaabdc27f822a126b4b2ca4e821be47c7463e7948"
    },
    "verdict": "pass",
    "resolution": "Repeated the scenario after the review corrections and recorded the passing result for the updated package."
  },
  {
    "id": "siblings",
    "attempt": 2,
    "revision": "2da00cb156c77ab5abffc22e331c8e9a2ebe61d9",
    "digest": "26399203ada1b9aa787231cb37bf8e966b32be6ee8903977f87bc609c2ecf851",
    "observed": "Alternating synchronous ResumeSession launches persisted the intended directory for each recorded sibling and the normal directory for the sibling without a generation, without changing the shared layout.",
    "evidence": [
      ".kandev/native-workspace/review-executor.jsonl"
    ],
    "sha256": {
      ".kandev/native-workspace/review-executor.jsonl": "afd95a4d77de17af982f4ceeaabdc27f822a126b4b2ca4e821be47c7463e7948"
    },
    "verdict": "pass",
    "resolution": "Repeated the scenario after the review corrections and recorded the passing result for the updated package."
  },
  {
    "id": "workspace-reopen",
    "attempt": 2,
    "revision": "2da00cb156c77ab5abffc22e331c8e9a2ebe61d9",
    "digest": "26399203ada1b9aa787231cb37bf8e966b32be6ee8903977f87bc609c2ecf851",
    "observed": "SQLite workspace reconstruction projected the recorded directory and layout while keeping both repositories.",
    "evidence": [
      ".kandev/native-workspace/review-final.jsonl"
    ],
    "sha256": {
      ".kandev/native-workspace/review-final.jsonl": "a21514422a34bdf6b98bbb2e22494819a300f426b6ed5277fbea9da712480a54"
    },
    "verdict": "pass",
    "resolution": "Repeated the scenario after the review corrections and recorded the passing result for the updated package."
  },
  {
    "id": "branch-replacement",
    "attempt": 1,
    "revision": "2da00cb156c77ab5abffc22e331c8e9a2ebe61d9",
    "digest": "26399203ada1b9aa787231cb37bf8e966b32be6ee8903977f87bc609c2ecf851",
    "observed": "An authorized replacement with a missing checkout and branch used the new repository path or recreated the recorded task root.",
    "evidence": [
      ".kandev/native-workspace/review-executor.jsonl",
      ".kandev/native-workspace/review-final.jsonl"
    ],
    "sha256": {
      ".kandev/native-workspace/review-executor.jsonl": "afd95a4d77de17af982f4ceeaabdc27f822a126b4b2ca4e821be47c7463e7948",
      ".kandev/native-workspace/review-final.jsonl": "a21514422a34bdf6b98bbb2e22494819a300f426b6ed5277fbea9da712480a54"
    },
    "verdict": "pass"
  },
  {
    "id": "sibling-path-collision",
    "attempt": 1,
    "revision": "2da00cb156c77ab5abffc22e331c8e9a2ebe61d9",
    "digest": "26399203ada1b9aa787231cb37bf8e966b32be6ee8903977f87bc609c2ecf851",
    "observed": "Workspace admission used the real sibling checkout despite a directory of the same name inside the first worktree.",
    "evidence": [
      ".kandev/native-workspace/review-final.jsonl"
    ],
    "sha256": {
      ".kandev/native-workspace/review-final.jsonl": "a21514422a34bdf6b98bbb2e22494819a300f426b6ed5277fbea9da712480a54"
    },
    "verdict": "pass"
  },
  {
    "id": "resolver",
    "attempt": 3,
    "revision": "2da00cb156c77ab5abffc22e331c8e9a2ebe61d9",
    "digest": "a33fdf7e31268de4983f39390d09e03e60edf64e7c95d9ff5ad72b7e4e477acd",
    "observed": "Selected the owned root and first worktree. Unsupported or foreign paths returned no selection.",
    "evidence": [
      ".kandev/native-workspace/adopted-sibling-verification.jsonl"
    ],
    "sha256": {
      ".kandev/native-workspace/adopted-sibling-verification.jsonl": "dba8d7a4935c976222e88916f2f0aac7b4cfebb1611bcedb6c84d58e2ee1d58f"
    },
    "verdict": "pass",
    "resolution": "Reran the scenario after the adopted sibling correction."
  },
  {
    "id": "cold-resume",
    "attempt": 3,
    "revision": "2da00cb156c77ab5abffc22e331c8e9a2ebe61d9",
    "digest": "a33fdf7e31268de4983f39390d09e03e60edf64e7c95d9ff5ad72b7e4e477acd",
    "observed": "Cold resume forwarded the recorded directory to lifecycle and persisted the workspace without changing the shared layout.",
    "evidence": [
      ".kandev/native-workspace/adopted-sibling-verification.jsonl"
    ],
    "sha256": {
      ".kandev/native-workspace/adopted-sibling-verification.jsonl": "dba8d7a4935c976222e88916f2f0aac7b4cfebb1611bcedb6c84d58e2ee1d58f"
    },
    "verdict": "pass",
    "resolution": "Reran the scenario after the adopted sibling correction."
  },
  {
    "id": "process-directory",
    "attempt": 3,
    "revision": "2da00cb156c77ab5abffc22e331c8e9a2ebe61d9",
    "digest": "a33fdf7e31268de4983f39390d09e03e60edf64e7c95d9ff5ad72b7e4e477acd",
    "observed": "The real Worktree preparer passed the recorded directory to runtime creation even with a different tasks base. Invalid paths stopped before runtime creation.",
    "evidence": [
      ".kandev/native-workspace/adopted-sibling-verification.jsonl"
    ],
    "sha256": {
      ".kandev/native-workspace/adopted-sibling-verification.jsonl": "dba8d7a4935c976222e88916f2f0aac7b4cfebb1611bcedb6c84d58e2ee1d58f"
    },
    "verdict": "pass",
    "resolution": "Reran the scenario after the adopted sibling correction."
  },
  {
    "id": "promotion",
    "attempt": 3,
    "revision": "2da00cb156c77ab5abffc22e331c8e9a2ebe61d9",
    "digest": "a33fdf7e31268de4983f39390d09e03e60edf64e7c95d9ff5ad72b7e4e477acd",
    "observed": "Reused the workspace-only helper with the matching directory and replaced the helper in a different directory.",
    "evidence": [
      ".kandev/native-workspace/adopted-sibling-verification.jsonl"
    ],
    "sha256": {
      ".kandev/native-workspace/adopted-sibling-verification.jsonl": "dba8d7a4935c976222e88916f2f0aac7b4cfebb1611bcedb6c84d58e2ee1d58f"
    },
    "verdict": "pass",
    "resolution": "Reran the scenario after the adopted sibling correction."
  },
  {
    "id": "bypass",
    "attempt": 3,
    "revision": "2da00cb156c77ab5abffc22e331c8e9a2ebe61d9",
    "digest": "a33fdf7e31268de4983f39390d09e03e60edf64e7c95d9ff5ad72b7e4e477acd",
    "observed": "The production request builder bypassed the recorded directory for fresh starts, context continuation, agent projects, non-Worktree executors, workspace-only launches and adopted checkouts.",
    "evidence": [
      ".kandev/native-workspace/adopted-sibling-verification.jsonl"
    ],
    "sha256": {
      ".kandev/native-workspace/adopted-sibling-verification.jsonl": "dba8d7a4935c976222e88916f2f0aac7b4cfebb1611bcedb6c84d58e2ee1d58f"
    },
    "verdict": "pass",
    "resolution": "Reran the scenario after the adopted sibling correction."
  },
  {
    "id": "siblings",
    "attempt": 3,
    "revision": "2da00cb156c77ab5abffc22e331c8e9a2ebe61d9",
    "digest": "a33fdf7e31268de4983f39390d09e03e60edf64e7c95d9ff5ad72b7e4e477acd",
    "observed": "Alternating synchronous ResumeSession launches persisted the intended directory for each recorded sibling and the normal directory for the sibling without a generation, without changing the shared layout.",
    "evidence": [
      ".kandev/native-workspace/adopted-sibling-verification.jsonl"
    ],
    "sha256": {
      ".kandev/native-workspace/adopted-sibling-verification.jsonl": "dba8d7a4935c976222e88916f2f0aac7b4cfebb1611bcedb6c84d58e2ee1d58f"
    },
    "verdict": "pass",
    "resolution": "Reran the scenario after the adopted sibling correction."
  },
  {
    "id": "workspace-reopen",
    "attempt": 3,
    "revision": "2da00cb156c77ab5abffc22e331c8e9a2ebe61d9",
    "digest": "a33fdf7e31268de4983f39390d09e03e60edf64e7c95d9ff5ad72b7e4e477acd",
    "observed": "SQLite workspace reconstruction projected the recorded directory and layout while keeping both repositories.",
    "evidence": [
      ".kandev/native-workspace/adopted-sibling-verification.jsonl"
    ],
    "sha256": {
      ".kandev/native-workspace/adopted-sibling-verification.jsonl": "dba8d7a4935c976222e88916f2f0aac7b4cfebb1611bcedb6c84d58e2ee1d58f"
    },
    "verdict": "pass",
    "resolution": "Reran the scenario after the adopted sibling correction."
  },
  {
    "id": "branch-replacement",
    "attempt": 2,
    "revision": "2da00cb156c77ab5abffc22e331c8e9a2ebe61d9",
    "digest": "a33fdf7e31268de4983f39390d09e03e60edf64e7c95d9ff5ad72b7e4e477acd",
    "observed": "An authorized replacement with a missing checkout and branch used the new repository path or recreated the recorded task root.",
    "evidence": [
      ".kandev/native-workspace/adopted-sibling-verification.jsonl"
    ],
    "sha256": {
      ".kandev/native-workspace/adopted-sibling-verification.jsonl": "dba8d7a4935c976222e88916f2f0aac7b4cfebb1611bcedb6c84d58e2ee1d58f"
    },
    "verdict": "pass",
    "resolution": "Reran the scenario after the adopted sibling correction."
  },
  {
    "id": "sibling-path-collision",
    "attempt": 2,
    "revision": "2da00cb156c77ab5abffc22e331c8e9a2ebe61d9",
    "digest": "a33fdf7e31268de4983f39390d09e03e60edf64e7c95d9ff5ad72b7e4e477acd",
    "observed": "Workspace admission used the real sibling checkout despite a directory of the same name inside the first worktree.",
    "evidence": [
      ".kandev/native-workspace/adopted-sibling-verification.jsonl"
    ],
    "sha256": {
      ".kandev/native-workspace/adopted-sibling-verification.jsonl": "dba8d7a4935c976222e88916f2f0aac7b4cfebb1611bcedb6c84d58e2ee1d58f"
    },
    "verdict": "pass",
    "resolution": "Reran the scenario after the adopted sibling correction."
  },
  {
    "id": "adopted-sibling",
    "attempt": 1,
    "revision": "2da00cb156c77ab5abffc22e331c8e9a2ebe61d9",
    "digest": "a33fdf7e31268de4983f39390d09e03e60edf64e7c95d9ff5ad72b7e4e477acd",
    "observed": "A valid sibling adoption receipt was rejected before the fix. Admission now validates the adopted checkout against the owned task root and accepts the first-worktree launch.",
    "evidence": [
      ".kandev/native-workspace/adopted-sibling-verification.jsonl"
    ],
    "sha256": {
      ".kandev/native-workspace/adopted-sibling-verification.jsonl": "dba8d7a4935c976222e88916f2f0aac7b4cfebb1611bcedb6c84d58e2ee1d58f"
    },
    "verdict": "pass"
  },
  {
    "id": "resolver",
    "attempt": 4,
    "revision": "00a95579824358e593d585da2c08590c939f5931",
    "digest": "5698f7f14699f2f8ae808787c20d56577ccd5f8dca480daa12e3f7a292b363d2",
    "observed": "Selected the owned root and first worktree. Unsupported or foreign paths returned no selection.",
    "evidence": [
      ".kandev/native-workspace/verification-pr.jsonl"
    ],
    "sha256": {
      ".kandev/native-workspace/verification-pr.jsonl": "9ae65bf6fa70ebf58f473095efe01702f1f2ab92034b72aafec0d894d24743b9"
    },
    "verdict": "pass",
    "resolution": "Re-run after splitting the resolver for lint limits and rebasing onto main."
  },
  {
    "id": "cold-resume",
    "attempt": 4,
    "revision": "00a95579824358e593d585da2c08590c939f5931",
    "digest": "5698f7f14699f2f8ae808787c20d56577ccd5f8dca480daa12e3f7a292b363d2",
    "observed": "Cold resume forwarded the recorded directory to lifecycle and persisted the workspace without changing the shared layout.",
    "evidence": [
      ".kandev/native-workspace/verification-pr.jsonl"
    ],
    "sha256": {
      ".kandev/native-workspace/verification-pr.jsonl": "9ae65bf6fa70ebf58f473095efe01702f1f2ab92034b72aafec0d894d24743b9"
    },
    "verdict": "pass",
    "resolution": "Re-run after splitting the resolver for lint limits and rebasing onto main."
  },
  {
    "id": "process-directory",
    "attempt": 4,
    "revision": "00a95579824358e593d585da2c08590c939f5931",
    "digest": "5698f7f14699f2f8ae808787c20d56577ccd5f8dca480daa12e3f7a292b363d2",
    "observed": "The real Worktree preparer passed the recorded directory to runtime creation even with a different tasks base. Invalid paths stopped before runtime creation.",
    "evidence": [
      ".kandev/native-workspace/verification-pr.jsonl"
    ],
    "sha256": {
      ".kandev/native-workspace/verification-pr.jsonl": "9ae65bf6fa70ebf58f473095efe01702f1f2ab92034b72aafec0d894d24743b9"
    },
    "verdict": "pass",
    "resolution": "Re-run after splitting the resolver for lint limits and rebasing onto main."
  },
  {
    "id": "promotion",
    "attempt": 4,
    "revision": "00a95579824358e593d585da2c08590c939f5931",
    "digest": "5698f7f14699f2f8ae808787c20d56577ccd5f8dca480daa12e3f7a292b363d2",
    "observed": "Reused the workspace-only helper with the matching directory and replaced the helper in a different directory.",
    "evidence": [
      ".kandev/native-workspace/verification-pr.jsonl"
    ],
    "sha256": {
      ".kandev/native-workspace/verification-pr.jsonl": "9ae65bf6fa70ebf58f473095efe01702f1f2ab92034b72aafec0d894d24743b9"
    },
    "verdict": "pass",
    "resolution": "Re-run after splitting the resolver for lint limits and rebasing onto main."
  },
  {
    "id": "bypass",
    "attempt": 4,
    "revision": "00a95579824358e593d585da2c08590c939f5931",
    "digest": "5698f7f14699f2f8ae808787c20d56577ccd5f8dca480daa12e3f7a292b363d2",
    "observed": "The production request builder bypassed the recorded directory for fresh starts, context continuation, agent projects, non-Worktree executors, workspace-only launches and adopted checkouts.",
    "evidence": [
      ".kandev/native-workspace/verification-pr.jsonl"
    ],
    "sha256": {
      ".kandev/native-workspace/verification-pr.jsonl": "9ae65bf6fa70ebf58f473095efe01702f1f2ab92034b72aafec0d894d24743b9"
    },
    "verdict": "pass",
    "resolution": "Re-run after splitting the resolver for lint limits and rebasing onto main."
  },
  {
    "id": "siblings",
    "attempt": 4,
    "revision": "00a95579824358e593d585da2c08590c939f5931",
    "digest": "5698f7f14699f2f8ae808787c20d56577ccd5f8dca480daa12e3f7a292b363d2",
    "observed": "Alternating synchronous ResumeSession launches persisted the intended directory for each recorded sibling and the normal directory for the sibling without a generation, without changing the shared layout.",
    "evidence": [
      ".kandev/native-workspace/verification-pr.jsonl"
    ],
    "sha256": {
      ".kandev/native-workspace/verification-pr.jsonl": "9ae65bf6fa70ebf58f473095efe01702f1f2ab92034b72aafec0d894d24743b9"
    },
    "verdict": "pass",
    "resolution": "Re-run after splitting the resolver for lint limits and rebasing onto main."
  },
  {
    "id": "workspace-reopen",
    "attempt": 4,
    "revision": "00a95579824358e593d585da2c08590c939f5931",
    "digest": "5698f7f14699f2f8ae808787c20d56577ccd5f8dca480daa12e3f7a292b363d2",
    "observed": "SQLite workspace reconstruction projected the recorded directory and layout while keeping both repositories.",
    "evidence": [
      ".kandev/native-workspace/verification-pr.jsonl"
    ],
    "sha256": {
      ".kandev/native-workspace/verification-pr.jsonl": "9ae65bf6fa70ebf58f473095efe01702f1f2ab92034b72aafec0d894d24743b9"
    },
    "verdict": "pass",
    "resolution": "Re-run after splitting the resolver for lint limits and rebasing onto main."
  },
  {
    "id": "branch-replacement",
    "attempt": 3,
    "revision": "00a95579824358e593d585da2c08590c939f5931",
    "digest": "5698f7f14699f2f8ae808787c20d56577ccd5f8dca480daa12e3f7a292b363d2",
    "observed": "An authorized replacement with a missing checkout and branch used the new repository path or recreated the recorded task root.",
    "evidence": [
      ".kandev/native-workspace/verification-pr.jsonl"
    ],
    "sha256": {
      ".kandev/native-workspace/verification-pr.jsonl": "9ae65bf6fa70ebf58f473095efe01702f1f2ab92034b72aafec0d894d24743b9"
    },
    "verdict": "pass",
    "resolution": "Re-run after splitting the resolver for lint limits and rebasing onto main."
  },
  {
    "id": "sibling-path-collision",
    "attempt": 3,
    "revision": "00a95579824358e593d585da2c08590c939f5931",
    "digest": "5698f7f14699f2f8ae808787c20d56577ccd5f8dca480daa12e3f7a292b363d2",
    "observed": "Workspace admission used the real sibling checkout despite a directory of the same name inside the first worktree.",
    "evidence": [
      ".kandev/native-workspace/verification-pr.jsonl"
    ],
    "sha256": {
      ".kandev/native-workspace/verification-pr.jsonl": "9ae65bf6fa70ebf58f473095efe01702f1f2ab92034b72aafec0d894d24743b9"
    },
    "verdict": "pass",
    "resolution": "Re-run after splitting the resolver for lint limits and rebasing onto main."
  },
  {
    "id": "adopted-sibling",
    "attempt": 2,
    "revision": "00a95579824358e593d585da2c08590c939f5931",
    "digest": "5698f7f14699f2f8ae808787c20d56577ccd5f8dca480daa12e3f7a292b363d2",
    "observed": "A valid sibling adoption receipt was rejected before the fix. Admission now validates the adopted checkout against the owned task root and accepts the first-worktree launch.",
    "evidence": [
      ".kandev/native-workspace/verification-pr.jsonl"
    ],
    "sha256": {
      ".kandev/native-workspace/verification-pr.jsonl": "9ae65bf6fa70ebf58f473095efe01702f1f2ab92034b72aafec0d894d24743b9"
    },
    "verdict": "pass",
    "resolution": "Re-run after splitting the resolver for lint limits and rebasing onto main."
  },
  {
    "id": "resolver",
    "attempt": 5,
    "revision": "4f9c9bf3f1b4f447c7eaf14ee20acdc85815177e",
    "digest": "11b2aed36cd3a404511e222f5e595c037e00ec8ebe45ff85d5de1ddc91cd830c",
    "observed": "Selected the owned root and first worktree. Unsupported or foreign paths returned no selection.",
    "evidence": [
      ".kandev/native-workspace/verification-fixup.jsonl"
    ],
    "sha256": {
      ".kandev/native-workspace/verification-fixup.jsonl": "ea83174f73a5eb9e3e1ad16d670025f1592e1cf58dfda32e2b2d200384d61dfb"
    },
    "verdict": "pass",
    "resolution": "Re-run after keeping the recorded workspace through worktree recovery."
  },
  {
    "id": "cold-resume",
    "attempt": 5,
    "revision": "4f9c9bf3f1b4f447c7eaf14ee20acdc85815177e",
    "digest": "11b2aed36cd3a404511e222f5e595c037e00ec8ebe45ff85d5de1ddc91cd830c",
    "observed": "Cold resume forwarded the recorded directory to lifecycle and persisted the workspace without changing the shared layout.",
    "evidence": [
      ".kandev/native-workspace/verification-fixup.jsonl"
    ],
    "sha256": {
      ".kandev/native-workspace/verification-fixup.jsonl": "ea83174f73a5eb9e3e1ad16d670025f1592e1cf58dfda32e2b2d200384d61dfb"
    },
    "verdict": "pass",
    "resolution": "Re-run after keeping the recorded workspace through worktree recovery."
  },
  {
    "id": "process-directory",
    "attempt": 5,
    "revision": "4f9c9bf3f1b4f447c7eaf14ee20acdc85815177e",
    "digest": "11b2aed36cd3a404511e222f5e595c037e00ec8ebe45ff85d5de1ddc91cd830c",
    "observed": "The real Worktree preparer passed the recorded directory to runtime creation even with a different tasks base. Invalid paths stopped before runtime creation.",
    "evidence": [
      ".kandev/native-workspace/verification-fixup.jsonl"
    ],
    "sha256": {
      ".kandev/native-workspace/verification-fixup.jsonl": "ea83174f73a5eb9e3e1ad16d670025f1592e1cf58dfda32e2b2d200384d61dfb"
    },
    "verdict": "pass",
    "resolution": "Re-run after keeping the recorded workspace through worktree recovery."
  },
  {
    "id": "promotion",
    "attempt": 5,
    "revision": "4f9c9bf3f1b4f447c7eaf14ee20acdc85815177e",
    "digest": "11b2aed36cd3a404511e222f5e595c037e00ec8ebe45ff85d5de1ddc91cd830c",
    "observed": "Reused the workspace-only helper with the matching directory and replaced the helper in a different directory.",
    "evidence": [
      ".kandev/native-workspace/verification-fixup.jsonl"
    ],
    "sha256": {
      ".kandev/native-workspace/verification-fixup.jsonl": "ea83174f73a5eb9e3e1ad16d670025f1592e1cf58dfda32e2b2d200384d61dfb"
    },
    "verdict": "pass",
    "resolution": "Re-run after keeping the recorded workspace through worktree recovery."
  },
  {
    "id": "bypass",
    "attempt": 5,
    "revision": "4f9c9bf3f1b4f447c7eaf14ee20acdc85815177e",
    "digest": "11b2aed36cd3a404511e222f5e595c037e00ec8ebe45ff85d5de1ddc91cd830c",
    "observed": "The production request builder bypassed the recorded directory for fresh starts, context continuation, agent projects, non-Worktree executors, workspace-only launches and adopted checkouts.",
    "evidence": [
      ".kandev/native-workspace/verification-fixup.jsonl"
    ],
    "sha256": {
      ".kandev/native-workspace/verification-fixup.jsonl": "ea83174f73a5eb9e3e1ad16d670025f1592e1cf58dfda32e2b2d200384d61dfb"
    },
    "verdict": "pass",
    "resolution": "Re-run after keeping the recorded workspace through worktree recovery."
  },
  {
    "id": "siblings",
    "attempt": 5,
    "revision": "4f9c9bf3f1b4f447c7eaf14ee20acdc85815177e",
    "digest": "11b2aed36cd3a404511e222f5e595c037e00ec8ebe45ff85d5de1ddc91cd830c",
    "observed": "Alternating synchronous ResumeSession launches persisted the intended directory for each recorded sibling and the normal directory for the sibling without a generation, without changing the shared layout.",
    "evidence": [
      ".kandev/native-workspace/verification-fixup.jsonl"
    ],
    "sha256": {
      ".kandev/native-workspace/verification-fixup.jsonl": "ea83174f73a5eb9e3e1ad16d670025f1592e1cf58dfda32e2b2d200384d61dfb"
    },
    "verdict": "pass",
    "resolution": "Re-run after keeping the recorded workspace through worktree recovery."
  },
  {
    "id": "workspace-reopen",
    "attempt": 5,
    "revision": "4f9c9bf3f1b4f447c7eaf14ee20acdc85815177e",
    "digest": "11b2aed36cd3a404511e222f5e595c037e00ec8ebe45ff85d5de1ddc91cd830c",
    "observed": "SQLite workspace reconstruction projected the recorded directory and layout while keeping both repositories.",
    "evidence": [
      ".kandev/native-workspace/verification-fixup.jsonl"
    ],
    "sha256": {
      ".kandev/native-workspace/verification-fixup.jsonl": "ea83174f73a5eb9e3e1ad16d670025f1592e1cf58dfda32e2b2d200384d61dfb"
    },
    "verdict": "pass",
    "resolution": "Re-run after keeping the recorded workspace through worktree recovery."
  },
  {
    "id": "branch-replacement",
    "attempt": 4,
    "revision": "4f9c9bf3f1b4f447c7eaf14ee20acdc85815177e",
    "digest": "11b2aed36cd3a404511e222f5e595c037e00ec8ebe45ff85d5de1ddc91cd830c",
    "observed": "An authorized replacement with a missing checkout and branch used the new repository path or recreated the recorded task root.",
    "evidence": [
      ".kandev/native-workspace/verification-fixup.jsonl"
    ],
    "sha256": {
      ".kandev/native-workspace/verification-fixup.jsonl": "ea83174f73a5eb9e3e1ad16d670025f1592e1cf58dfda32e2b2d200384d61dfb"
    },
    "verdict": "pass",
    "resolution": "Re-run after keeping the recorded workspace through worktree recovery."
  },
  {
    "id": "sibling-path-collision",
    "attempt": 4,
    "revision": "4f9c9bf3f1b4f447c7eaf14ee20acdc85815177e",
    "digest": "11b2aed36cd3a404511e222f5e595c037e00ec8ebe45ff85d5de1ddc91cd830c",
    "observed": "Workspace admission used the real sibling checkout despite a directory of the same name inside the first worktree.",
    "evidence": [
      ".kandev/native-workspace/verification-fixup.jsonl"
    ],
    "sha256": {
      ".kandev/native-workspace/verification-fixup.jsonl": "ea83174f73a5eb9e3e1ad16d670025f1592e1cf58dfda32e2b2d200384d61dfb"
    },
    "verdict": "pass",
    "resolution": "Re-run after keeping the recorded workspace through worktree recovery."
  },
  {
    "id": "adopted-sibling",
    "attempt": 3,
    "revision": "4f9c9bf3f1b4f447c7eaf14ee20acdc85815177e",
    "digest": "11b2aed36cd3a404511e222f5e595c037e00ec8ebe45ff85d5de1ddc91cd830c",
    "observed": "A valid sibling adoption receipt was rejected before the fix. Admission now validates the adopted checkout against the owned task root and accepts the first-worktree launch.",
    "evidence": [
      ".kandev/native-workspace/verification-fixup.jsonl"
    ],
    "sha256": {
      ".kandev/native-workspace/verification-fixup.jsonl": "ea83174f73a5eb9e3e1ad16d670025f1592e1cf58dfda32e2b2d200384d61dfb"
    },
    "verdict": "pass",
    "resolution": "Re-run after keeping the recorded workspace through worktree recovery."
  },
  {
    "id": "resolver",
    "attempt": 6,
    "revision": "5bb6b76413e596cc31e27fed154b27d7e74e2d86",
    "digest": "1440f2af86e7b3b1cba674d231655ff5664b574998d4d4ebe808a481a25b6739",
    "observed": "Selected the owned root and first worktree. Unsupported or foreign paths returned no selection.",
    "evidence": [
      ".kandev/native-workspace/verification-fixup.jsonl"
    ],
    "sha256": {
      ".kandev/native-workspace/verification-fixup.jsonl": "ea83174f73a5eb9e3e1ad16d670025f1592e1cf58dfda32e2b2d200384d61dfb"
    },
    "verdict": "pass",
    "resolution": "Re-run after keeping the recorded workspace through worktree recovery."
  },
  {
    "id": "cold-resume",
    "attempt": 6,
    "revision": "5bb6b76413e596cc31e27fed154b27d7e74e2d86",
    "digest": "1440f2af86e7b3b1cba674d231655ff5664b574998d4d4ebe808a481a25b6739",
    "observed": "Cold resume forwarded the recorded directory to lifecycle and persisted the workspace without changing the shared layout.",
    "evidence": [
      ".kandev/native-workspace/verification-fixup.jsonl"
    ],
    "sha256": {
      ".kandev/native-workspace/verification-fixup.jsonl": "ea83174f73a5eb9e3e1ad16d670025f1592e1cf58dfda32e2b2d200384d61dfb"
    },
    "verdict": "pass",
    "resolution": "Re-run after keeping the recorded workspace through worktree recovery."
  },
  {
    "id": "process-directory",
    "attempt": 6,
    "revision": "5bb6b76413e596cc31e27fed154b27d7e74e2d86",
    "digest": "1440f2af86e7b3b1cba674d231655ff5664b574998d4d4ebe808a481a25b6739",
    "observed": "The real Worktree preparer passed the recorded directory to runtime creation even with a different tasks base. Invalid paths stopped before runtime creation.",
    "evidence": [
      ".kandev/native-workspace/verification-fixup.jsonl"
    ],
    "sha256": {
      ".kandev/native-workspace/verification-fixup.jsonl": "ea83174f73a5eb9e3e1ad16d670025f1592e1cf58dfda32e2b2d200384d61dfb"
    },
    "verdict": "pass",
    "resolution": "Re-run after keeping the recorded workspace through worktree recovery."
  },
  {
    "id": "promotion",
    "attempt": 6,
    "revision": "5bb6b76413e596cc31e27fed154b27d7e74e2d86",
    "digest": "1440f2af86e7b3b1cba674d231655ff5664b574998d4d4ebe808a481a25b6739",
    "observed": "Reused the workspace-only helper with the matching directory and replaced the helper in a different directory.",
    "evidence": [
      ".kandev/native-workspace/verification-fixup.jsonl"
    ],
    "sha256": {
      ".kandev/native-workspace/verification-fixup.jsonl": "ea83174f73a5eb9e3e1ad16d670025f1592e1cf58dfda32e2b2d200384d61dfb"
    },
    "verdict": "pass",
    "resolution": "Re-run after keeping the recorded workspace through worktree recovery."
  },
  {
    "id": "bypass",
    "attempt": 6,
    "revision": "5bb6b76413e596cc31e27fed154b27d7e74e2d86",
    "digest": "1440f2af86e7b3b1cba674d231655ff5664b574998d4d4ebe808a481a25b6739",
    "observed": "The production request builder bypassed the recorded directory for fresh starts, context continuation, agent projects, non-Worktree executors, workspace-only launches and adopted checkouts.",
    "evidence": [
      ".kandev/native-workspace/verification-fixup.jsonl"
    ],
    "sha256": {
      ".kandev/native-workspace/verification-fixup.jsonl": "ea83174f73a5eb9e3e1ad16d670025f1592e1cf58dfda32e2b2d200384d61dfb"
    },
    "verdict": "pass",
    "resolution": "Re-run after keeping the recorded workspace through worktree recovery."
  },
  {
    "id": "siblings",
    "attempt": 6,
    "revision": "5bb6b76413e596cc31e27fed154b27d7e74e2d86",
    "digest": "1440f2af86e7b3b1cba674d231655ff5664b574998d4d4ebe808a481a25b6739",
    "observed": "Alternating synchronous ResumeSession launches persisted the intended directory for each recorded sibling and the normal directory for the sibling without a generation, without changing the shared layout.",
    "evidence": [
      ".kandev/native-workspace/verification-fixup.jsonl"
    ],
    "sha256": {
      ".kandev/native-workspace/verification-fixup.jsonl": "ea83174f73a5eb9e3e1ad16d670025f1592e1cf58dfda32e2b2d200384d61dfb"
    },
    "verdict": "pass",
    "resolution": "Re-run after keeping the recorded workspace through worktree recovery."
  },
  {
    "id": "workspace-reopen",
    "attempt": 6,
    "revision": "5bb6b76413e596cc31e27fed154b27d7e74e2d86",
    "digest": "1440f2af86e7b3b1cba674d231655ff5664b574998d4d4ebe808a481a25b6739",
    "observed": "SQLite workspace reconstruction projected the recorded directory and layout while keeping both repositories.",
    "evidence": [
      ".kandev/native-workspace/verification-fixup.jsonl"
    ],
    "sha256": {
      ".kandev/native-workspace/verification-fixup.jsonl": "ea83174f73a5eb9e3e1ad16d670025f1592e1cf58dfda32e2b2d200384d61dfb"
    },
    "verdict": "pass",
    "resolution": "Re-run after keeping the recorded workspace through worktree recovery."
  },
  {
    "id": "branch-replacement",
    "attempt": 5,
    "revision": "5bb6b76413e596cc31e27fed154b27d7e74e2d86",
    "digest": "1440f2af86e7b3b1cba674d231655ff5664b574998d4d4ebe808a481a25b6739",
    "observed": "An authorized replacement with a missing checkout and branch used the new repository path or recreated the recorded task root.",
    "evidence": [
      ".kandev/native-workspace/verification-fixup.jsonl"
    ],
    "sha256": {
      ".kandev/native-workspace/verification-fixup.jsonl": "ea83174f73a5eb9e3e1ad16d670025f1592e1cf58dfda32e2b2d200384d61dfb"
    },
    "verdict": "pass",
    "resolution": "Re-run after keeping the recorded workspace through worktree recovery."
  },
  {
    "id": "sibling-path-collision",
    "attempt": 5,
    "revision": "5bb6b76413e596cc31e27fed154b27d7e74e2d86",
    "digest": "1440f2af86e7b3b1cba674d231655ff5664b574998d4d4ebe808a481a25b6739",
    "observed": "Workspace admission used the real sibling checkout despite a directory of the same name inside the first worktree.",
    "evidence": [
      ".kandev/native-workspace/verification-fixup.jsonl"
    ],
    "sha256": {
      ".kandev/native-workspace/verification-fixup.jsonl": "ea83174f73a5eb9e3e1ad16d670025f1592e1cf58dfda32e2b2d200384d61dfb"
    },
    "verdict": "pass",
    "resolution": "Re-run after keeping the recorded workspace through worktree recovery."
  },
  {
    "id": "adopted-sibling",
    "attempt": 4,
    "revision": "5bb6b76413e596cc31e27fed154b27d7e74e2d86",
    "digest": "1440f2af86e7b3b1cba674d231655ff5664b574998d4d4ebe808a481a25b6739",
    "observed": "A valid sibling adoption receipt was rejected before the fix. Admission now validates the adopted checkout against the owned task root and accepts the first-worktree launch.",
    "evidence": [
      ".kandev/native-workspace/verification-fixup.jsonl"
    ],
    "sha256": {
      ".kandev/native-workspace/verification-fixup.jsonl": "ea83174f73a5eb9e3e1ad16d670025f1592e1cf58dfda32e2b2d200384d61dfb"
    },
    "verdict": "pass",
    "resolution": "Re-run after keeping the recorded workspace through worktree recovery."
  }
]
```
