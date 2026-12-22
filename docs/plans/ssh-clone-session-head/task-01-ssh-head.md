---
id: "01-ssh-head"
specification_version: 1
title: "Record and consume the verified SSH head"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-REPOSITORY-BRANCH-003
acceptance_criteria:
  - AC-EXECUTORS-REPOSITORY-BRANCH-003.1
  - AC-EXECUTORS-REPOSITORY-BRANCH-003.2
  - AC-EXECUTORS-REPOSITORY-BRANCH-003.3
system_design:
  - ../../specs/executors/system-design/repository-branch-resolution.md
---

# Task 01. Record and consume the verified SSH head

## Summary

Start with the failing HTTP regression in the [plan](plan.md). Repair the
shared session head and verify both consumers without requiring a switch.

## In scope

1. Reuse the SSH preparation branch selection to retain immutable generation
   evidence only for a fresh generated checkout. Carry it on the execution
   without serializing a new public field. Leave explicit and resumed selections
   unverified for title ownership.
2. Share a small executor helper between initial capture and authorized
   empty-head recovery. Capture identity before Git I/O, release the client
   on every exit and respect context cancellation. Keep Git I/O outside SQL.
   Add a conditional branch-only repository method alongside the existing
   switch writers. Use the availability guard, serialize with environment
   transitions, check the exact execution and slot again and verify rows
   affected. Existing switch writers can overwrite nonempty values.
3. Wire the orchestrator callback after provideOrchestrator in backendapp.
   Invoke only on a matching empty clone slot. Re-read the same binding before
   action dispatch or title evaluation. Keep normal authorization, explicit
   branch preservation and expected-old-name checks. A failed observation
   leaves launch and base capture independent and permits later recovery.

## Out of scope

No polling protocol changes, primary guessing, shared checkout adoption,
historical backfill, plugin SDK change, UI markup or provider network calls.

## Acceptance

- A never-switched clone reaches the provider exactly once with its Git head.
- Only a proven generated head reaches the rename operation.
- Duplicate or stale observations cannot alter a newer or unrelated slot.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agent/runtime/agentctl/git.go",
    "apps/backend/internal/agent/runtime/lifecycle/env_preparer.go",
    "apps/backend/internal/agent/runtime/lifecycle/env_preparer_docker.go",
    "apps/backend/internal/agent/runtime/lifecycle/env_preparer_ssh.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_launch.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_workspace_branch.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_workspace_branch_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/types.go",
    "apps/backend/internal/backendapp/adapters.go",
    "apps/backend/internal/backendapp/branch_materializer_test.go",
    "apps/backend/internal/backendapp/main.go",
    "apps/backend/internal/backendapp/office_routine_cron_to_session_test.go",
    "apps/backend/internal/backendapp/ssh_clone_branch_test.go",
    "apps/backend/internal/common/securityutil/git.go",
    "apps/backend/internal/orchestrator/event_handlers_git.go",
    "apps/backend/internal/orchestrator/event_handlers_test.go",
    "apps/backend/internal/orchestrator/executor/executor.go",
    "apps/backend/internal/orchestrator/executor/executor_base_capture_recovery_test.go",
    "apps/backend/internal/orchestrator/executor/executor_environment_test.go",
    "apps/backend/internal/orchestrator/executor/executor_execute.go",
    "apps/backend/internal/orchestrator/executor/ssh_clone_branch.go",
    "apps/backend/internal/orchestrator/task_title_branch_runtime.go",
    "apps/backend/internal/orchestrator/task_title_branch_service_test.go",
    "apps/backend/internal/plugins/action_handlers.go",
    "apps/backend/internal/plugins/handlers_test.go",
    "apps/backend/internal/plugins/service.go",
    "apps/backend/internal/plugins/ssh_clone_action_test.go",
    "apps/backend/internal/task/repository/sqlite/executor.go",
    "apps/backend/internal/task/repository/sqlite/session.go",
    "apps/backend/internal/task/repository/sqlite/ssh_clone_branch.go",
    "apps/backend/internal/task/repository/sqlite/ssh_clone_branch_test.go",
    "apps/backend/internal/task/repository/sqlite/task_environment.go"
  ],
  "scenarios": [
    {
      "id": "guard",
      "ac": [
        "AC-EXECUTORS-REPOSITORY-BRANCH-003.3"
      ],
      "owner": "01-ssh-head",
      "setup": "One empty SSH slot. Repeat with two repositories, two branches of one repository, failed/deleted target, physical and local rows, wrong task and replaced execution",
      "action": "Race delayed observation against switch, rebind and duplicate delivery",
      "expected": "Only the exact eligible empty row changes once. Preserve path, ID, slug, newer branch and unrelated rows",
      "check": "TestSSHCloneBranchGuard SQL readback",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "capture",
      "ac": [
        "AC-EXECUTORS-REPOSITORY-BRANCH-003.1"
      ],
      "owner": "01-ssh-head",
      "setup": "Single SSH clone, no switch, successful agentctl status, both repository request shapes",
      "action": "Run launch capture, remove runtime and reopen store",
      "expected": "ListTaskSessions returns the observed branch with empty physical fields and unchanged base semantics",
      "check": "TestSSHCloneCapture in executor_base_capture_recovery_test.go",
      "surfaces": []
    },
    {
      "id": "title",
      "ac": [
        "AC-EXECUTORS-REPOSITORY-BRANCH-003.2"
      ],
      "owner": "01-ssh-head",
      "setup": "Fresh generated SSH head before and after capture, plus explicit, switched and unknown provenance controls",
      "action": "Submit owner title and race a switch before Git rename",
      "expected": "Only matching generated branch renames once. Read back new head and verify preserved controls",
      "check": "TestSSHCloneTitle runtime arguments and SQL readback",
      "surfaces": []
    },
    {
      "id": "action",
      "ac": [
        "AC-EXECUTORS-REPOSITORY-BRANCH-003.1",
        "AC-EXECUTORS-REPOSITORY-BRANCH-003.3"
      ],
      "owner": "01-ssh-head",
      "setup": "Real session inventory with capture complete and runtime gone, then existing live empty slot with capture delayed",
      "action": "POST change_requests.create through host action router. Repeat with unauthorized, detached, conflicting, cancelled and unavailable reads and retry after valid status",
      "expected": "Exactly one verified head per valid call, provider failure forwarded. No invalid dispatch or unauthorized lookup. Recovery survives reload",
      "check": "TestSSHCloneAction HTTP and recording invoker plus TestSSHCloneWiring in backendapp with production resolver",
      "surfaces": []
    }
  ]
}
```

## Verification

Run the first command before editing production code and retain the failing
404 and zero calls. Run the guard before integrating consumers. Keep test
output, observed provider arguments, rename calls and independent database
readbacks for each scenario. All checks are nonvisual. Use local SQLite,
a controlled agentctl response and recording endpoints without external
credentials. The highest risk is dispatch for the wrong checkout. Pause a
read, replace the execution or switch branch, then release the old response.
Assert no stale write or stale dispatch. Test replay, reattachment and
restart readback. No scheduler or prompt delivery changes are involved.

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/plugins -run '^TestSSHCloneAction$' -count=1)
(cd apps/backend && go test -trimpath -tags fts5 ./internal/task/repository/sqlite -run '^TestSSHCloneBranchGuard$' -count=1)
(cd apps/backend && go test -trimpath -tags fts5 ./internal/agent/runtime/lifecycle ./internal/orchestrator/executor ./internal/orchestrator ./internal/plugins ./internal/backendapp ./internal/task/repository/sqlite -run '^Test(SSHClone|EnvironmentReposForLaunch|ExecutorBaseCaptureRecovery|RenameGeneratedBranchesForTaskTitle|ActionHandlerVerifiesOptionalTaskRepository)' -count=1 -v)
(cd apps/backend && go run -trimpath ./cmd/sqlguard ./internal && go test -trimpath -race ./internal/persistence/storeconformance -count=1)
git diff --check
```

Use the configured PostgreSQL test DSN for store conformance when available.
Record engine coverage explicitly. Backend Static Checks owns routine lint.
No live provider or SSH deployment result is inferred.

## Files likely touched

The Scenarios inputs give exact backend paths. Add the guard beside session
writes, the executor helper in ssh_clone_branch.go and the three tests named
in the plan. Extend the existing base capture and title fixtures. Cover
production callback wiring in backendapp/ssh_clone_branch_test.go.

## Dependencies

None.

## Risks

An early title request can precede async capture. Exercise both orders.
Never treat a user-selected name as generated based on its spelling.

## Parallelism

Sequential.

## Inputs

Use the linked design's SSH clone head observation section and the existing
action router, base capture and title service fixtures.

## Results

The first focused HTTP command reproduced 404 with no invocations. The two
focused commands then passed. A first combined build caught a stale constructor
argument in the new lifecycle test, corrected before final verification.

On the final inputs the combined command ran twice. The first run passed
every package except orchestrator, whose linker exhausted /tmp. The retry
with private scratch passed orchestrator, lifecycle and executor. Shared Go
cache files disappeared during the retry, interrupting the other three
packages. The two logs cover all six packages at the same input digest.
Neither invocation exited successfully as a whole. No test assertion failed
on these inputs. The SQL guard, race-enabled store conformance and diff
check passed. PostgreSQL and a live SSH deployment were unavailable.
The title and action tests simulate the external execution and provider.

Earlier logs in ~/.cache/kdev-control/runs/ssh6097 include the following.

- `red.txt` with SHA-256 `a3890863aa856b9d5e3d7be5f04f31a9f26b9248de8644654c6d87f42fa6265b`
- `integrated.txt` with SHA-256 `b016b867b659d1d1a8d1d21372ddf596fae0e47daf4dd707342b0b06e9af3e1e`
- `combined.txt` with SHA-256 `83275bb5b6b61a590d0309a25da68bb9d417792a87a99bf7f18ce6fe02764348`
- `verified.txt` with SHA-256 `619faafad291e0d58f24665fe546a30282886b2ab49d76beb34e0cbef0862e14`

```json
[
  {
    "id": "guard",
    "attempt": 1,
    "revision": "954139563b74133f5317547a4ab5dbd3195f6dff + working tree",
    "digest": "daa4cfe19df199ac152751ffbfa1b5884c21efa1a84f22831f65f3a2a1ede602",
    "observed": "SQLite rejected stale, replaced, rebound, non-SSH, physical, failed, deleted and ambiguous targets. First write won and replay preserved the branch. SQL guard and race-enabled SQLite store conformance passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/ssh6097/guard-final.txt",
      "~/.cache/kdev-control/runs/ssh6097/combined.txt",
      "~/.cache/kdev-control/runs/ssh6097/sql.txt",
      "~/.cache/kdev-control/runs/ssh6097/store.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/ssh6097/guard-final.txt": "cf2d62965e65af3692bb985cc9f3f16b42aa0f7e0302f47e6bb8a3f6bf63f3cb",
      "~/.cache/kdev-control/runs/ssh6097/combined.txt": "83275bb5b6b61a590d0309a25da68bb9d417792a87a99bf7f18ce6fe02764348",
      "~/.cache/kdev-control/runs/ssh6097/sql.txt": "4b479bbeb033e490ae2d68e4b712a706bddde35eb49853b28822d8b4c92ecebc",
      "~/.cache/kdev-control/runs/ssh6097/store.txt": "0828f8a5377cb045b3e8a16c030b2d81548ab08f65ed5c9f7df8b26dd66d0071"
    },
    "verdict": "pass"
  },
  {
    "id": "capture",
    "attempt": 1,
    "revision": "954139563b74133f5317547a4ab5dbd3195f6dff + working tree",
    "digest": "daa4cfe19df199ac152751ffbfa1b5884c21efa1a84f22831f65f3a2a1ede602",
    "observed": "Both SSH request shapes retained feature/actual after runtime deletion and database reopen. Base remained base. No physical checkout fields were added.",
    "evidence": [
      "~/.cache/kdev-control/runs/ssh6097/combined.txt",
      "~/.cache/kdev-control/runs/ssh6097/verified.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/ssh6097/combined.txt": "83275bb5b6b61a590d0309a25da68bb9d417792a87a99bf7f18ce6fe02764348",
      "~/.cache/kdev-control/runs/ssh6097/verified.txt": "619faafad291e0d58f24665fe546a30282886b2ab49d76beb34e0cbef0862e14"
    },
    "verdict": "pass"
  },
  {
    "id": "title",
    "attempt": 1,
    "revision": "954139563b74133f5317547a4ab5dbd3195f6dff + working tree",
    "digest": "daa4cfe19df199ac152751ffbfa1b5884c21efa1a84f22831f65f3a2a1ede602",
    "observed": "Fresh generation carried ownership. Before and after capture, only the generated head was renamed. Explicit, unverified and switched branches survived, including a switch during rename.",
    "evidence": [
      "~/.cache/kdev-control/runs/ssh6097/verified.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/ssh6097/verified.txt": "619faafad291e0d58f24665fe546a30282886b2ab49d76beb34e0cbef0862e14"
    },
    "verdict": "pass"
  },
  {
    "id": "action",
    "attempt": 1,
    "revision": "954139563b74133f5317547a4ab5dbd3195f6dff + working tree",
    "digest": "daa4cfe19df199ac152751ffbfa1b5884c21efa1a84f22831f65f3a2a1ede602",
    "observed": "The original request returned 404 with zero provider calls. After recovery the provider received feature/observed and returned its own 429 after runtime deletion. Replacement, cancellation and invalid Git observations failed closed. A concurrent switch won.",
    "evidence": [
      "~/.cache/kdev-control/runs/ssh6097/action-final.txt",
      "~/.cache/kdev-control/runs/ssh6097/combined.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/ssh6097/action-final.txt": "567bb77aee4648b3cc5310ca314b20635e1ef362eba6a264bb2ff30e7caa1519",
      "~/.cache/kdev-control/runs/ssh6097/combined.txt": "83275bb5b6b61a590d0309a25da68bb9d417792a87a99bf7f18ce6fe02764348"
    },
    "verdict": "pass"
  }
]
```
