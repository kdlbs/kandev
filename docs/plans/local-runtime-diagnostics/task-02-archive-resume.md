---
id: "02-archive-resume"
specification_version: 1
title: "Prevent stale resume errors during archive"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-TASKS-LOCAL-RUNTIME-001
acceptance_criteria:
  - AC-TASKS-LOCAL-RUNTIME-001.2
system_design:
  - ../../specs/tasks/system-design/local-runtime-diagnostics.md
---

# Task 02: Prevent stale resume errors during archive

## Summary

Cleanup wins without a new execution or failure toast on either task. The genuine failure still appears once on its own task. Unarchive permits a fresh resume.

## In scope

Check archive state before auto-resume and retain the registration fence. Carry a typed cleanup conflict through the existing archived conflict path. Scope suppression to the affected request and generation. Never infer cancellation from an error string or suppress an unrelated CANCELLED state.

## Out of scope

Live instance mutations, global timeout increases and unrelated refactors.

## Acceptance

- AC-TASKS-LOCAL-RUNTIME-001.2 must hold under the scenario below.
- Preserve the negative control and record the before and after results.

## ASCII UI preview

UI-01 covers desktop and phone using the existing task layout.

    Desktop  [Board] [Active task B | conversation]   [no toast for archived A]
    Phone    [Task B]
             [Conversation]                           [no toast for archived A]
    Either   [Task B launch fails]                    [Task failed to start]

Keep focus and the selected task unchanged. Check both states after reload. Only the genuine failure invokes the existing alert.
## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/orchestrator/task_launch_failure_test.go",
    "apps/backend/internal/orchestrator/executor/launch_failure.go",
    "apps/backend/internal/orchestrator/executor/executor_test.go",
    "apps/backend/internal/orchestrator/executor/executor_execute.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_launch.go",
    "apps/backend/internal/agent/runtime/lifecycle/archive_resume_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_launch_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_workspace_restore_admission_test.go",
    "apps/backend/internal/orchestrator/executor/executor.go",
    "apps/backend/internal/orchestrator/executor/executor_resume.go",
    "apps/backend/internal/orchestrator/executor/resume_cleanup_conflict_test.go",
    "apps/backend/internal/orchestrator/event_handlers_agent.go",
    "apps/backend/internal/orchestrator/event_handlers_streaming.go",
    "apps/backend/internal/orchestrator/resume_cleanup_conflict_test.go",
    "apps/backend/internal/orchestrator/event_handlers_test.go",
    "apps/backend/internal/orchestrator/session_launch.go",
    "apps/backend/internal/orchestrator/service.go",
    "apps/backend/internal/orchestrator/task_operations.go",
    "apps/backend/internal/orchestrator/task_operations_test.go",
    "apps/backend/internal/orchestrator/task_session_archive_status_test.go",
    "apps/backend/internal/orchestrator/handlers/session_archive_conflict_test.go",
    "apps/web/e2e/helpers/agent-startup-process-diagnostics.ts",
    "apps/web/e2e/helpers/archive-resume-scenario.ts",
    "apps/web/e2e/helpers/archived-session-recovery.ts",
    "apps/web/e2e/tests/task/task-navigation-helpers.ts",
    "apps/web/e2e/tests/task/archive-resume.spec.ts",
    "apps/web/e2e/tests/task/mobile-archive-resume.spec.ts"
  ],
  "scenarios": [
    {
      "id": "archive-resume",
      "ac": [
        "AC-TASKS-LOCAL-RUNTIME-001.2"
      ],
      "owner": "02-archive-resume",
      "setup": "Hold an automatic resume before registration, with a second active task open",
      "action": "Archive the first task, release the resume, replay it after reload and then cause a genuine launch failure on the second task",
      "expected": "Cleanup wins without a new execution or failure toast on either task. The genuine failure still appears once on its own task. Unarchive permits a fresh resume.",
      "check": "(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run 'TestArchiveResumeConflict|TestLaunch_RollsBackWhenTaskCleanupBeginsDuringRegistration|TestWorkspaceRestoreAdmissionRejectsInvalidOwners|TestRunAgentProcessAsync_ResumeDoesNotEscalateTaskState|TestRunAgentProcessAsync_FreshStartEscalatesTaskState|TestHandleAgentStartFailed|TestResumeTaskSession_CleanupAdmissionReturnsArchivedConflict|TestLaunchRestoreWorkspace_CleanupAdmissionReturnsArchivedConflict|TestEnsureWorkspaceExecutionForRestore_PreservesProjectionErrorAfterArchive|TestResumeCleanupAdmissionRollbackFailureRemainsVisible' ./internal/agent/runtime/lifecycle ./internal/orchestrator ./internal/orchestrator/handlers ./internal/orchestrator/executor)\npnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/task/archive-resume.spec.ts\npnpm --dir apps/web e2e:run --host --shards 1 --project mobile-chrome tests/task/mobile-archive-resume.spec.ts",
      "surfaces": [
        "desktop",
        "phone"
      ]
    }
  ]
}
```

## Verification

The asynchronous startup transition carries suppression for its own failure stamp. The resume request can return before the transition publishes. Fresh startup failures and unrelated stamps remain eligible for a toast.

Hold an automatic resume before registration, with a second active task open. Archive the first task, release the resume, replay it after reload and then cause a genuine launch failure on the second task. Cleanup wins without a new execution or failure toast on either task. The genuine failure still appears once on its own task. Unarchive permits a fresh resume.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run 'TestArchiveResumeConflict|TestLaunch_RollsBackWhenTaskCleanupBeginsDuringRegistration|TestWorkspaceRestoreAdmissionRejectsInvalidOwners|TestRunAgentProcessAsync_ResumeDoesNotEscalateTaskState|TestRunAgentProcessAsync_FreshStartEscalatesTaskState|TestHandleAgentStartFailed|TestResumeTaskSession_CleanupAdmissionReturnsArchivedConflict|TestLaunchRestoreWorkspace_CleanupAdmissionReturnsArchivedConflict|TestEnsureWorkspaceExecutionForRestore_PreservesProjectionErrorAfterArchive|TestResumeCleanupAdmissionRollbackFailureRemainsVisible' ./internal/agent/runtime/lifecycle ./internal/orchestrator ./internal/orchestrator/handlers ./internal/orchestrator/executor)
pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/task/archive-resume.spec.ts
pnpm --dir apps/web e2e:run --host --shards 1 --project mobile-chrome tests/task/mobile-archive-resume.spec.ts
```

Save the failing baseline and passing assertions. Capture both UI-01 states on desktop and phone and inspect focus and alert count. Confirm the named tests execute. Record any new inputs before collecting final evidence.

## Files likely touched

- `apps/backend/internal/orchestrator/executor/resume_cleanup_conflict_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_launch.go`
- `apps/backend/internal/agent/runtime/lifecycle/archive_resume_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_launch_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_workspace_restore_admission_test.go`
- `apps/backend/internal/orchestrator/executor/executor.go`
- `apps/backend/internal/orchestrator/executor/executor_resume.go`
- `apps/backend/internal/orchestrator/event_handlers_agent.go`
- `apps/backend/internal/orchestrator/event_handlers_streaming.go`
- `apps/backend/internal/orchestrator/resume_cleanup_conflict_test.go`
- `apps/backend/internal/orchestrator/event_handlers_test.go`
- `apps/backend/internal/orchestrator/session_launch.go`
- `apps/backend/internal/orchestrator/task_operations_test.go`
- `apps/backend/internal/orchestrator/task_session_archive_status_test.go`
- `apps/backend/internal/orchestrator/service.go`
- `apps/backend/internal/orchestrator/task_operations.go`
- `apps/backend/internal/orchestrator/handlers/session_archive_conflict_test.go`
- `apps/web/e2e/helpers/archive-resume-scenario.ts`
- `apps/web/e2e/helpers/archived-session-recovery.ts`
- `apps/web/e2e/helpers/agent-startup-process-diagnostics.ts`
- `apps/web/e2e/tests/task/task-navigation-helpers.ts`
- `apps/web/e2e/tests/task/archive-resume.spec.ts`
- `apps/web/e2e/tests/task/mobile-archive-resume.spec.ts`

## Dependencies

None.

## Risks

Hiding a genuine launch failure after navigation. Exercise the paired failure case before accepting the change.

## Parallelism

Independent. Run managed browser projects sequentially.

## Inputs

[REQ-TASKS-LOCAL-RUNTIME-001](../../specs/tasks/requirements/local-runtime-diagnostics.md) and [control flow](../../specs/tasks/system-design/local-runtime-diagnostics.md).

## Results

```json
[
  {
    "id": "archive-resume",
    "attempt": 1,
    "revision": "3044a5a369ead91bd3e58923c4125f862b760a8e (HEAD; dirty worktree during host browser run)",
    "digest": "df08300a228c7bfa02cd5c908307ebdef570cc5419dc2fc3a7367106422152d1",
    "observed": "The desktop host project did not reach the Playwright scenario. Chromium aborted during macOS sandbox bootstrap with Permission denied (1100), before the test started.",
    "evidence": [
      ".local-proof/02/e2e-chromium-final.log"
    ],
    "sha256": {
      ".local-proof/02/e2e-chromium-final.log": "e1b4f6a1542de2f92f874f983339336adbd2f3817e3ed79fcb41e30093d2a946"
    },
    "verdict": "blocked"
  },
  {
    "id": "archive-resume",
    "attempt": 2,
    "revision": "3044a5a369ead91bd3e58923c4125f862b760a8e (HEAD; dirty worktree during Docker fixture build)",
    "digest": "df08300a228c7bfa02cd5c908307ebdef570cc5419dc2fc3a7367106422152d1",
    "observed": "The managed Docker retry reached the Linux send-now fixture build, but the unbounded compiler process was killed before Playwright started. No scenario assertion ran.",
    "evidence": [
      ".local-proof/02/e2e-chromium-docker-retry1.log"
    ],
    "sha256": {
      ".local-proof/02/e2e-chromium-docker-retry1.log": "336b81e542064b17b0ca8e2947939083c6f6af7302fd8d4a1b93d093e8624c4f"
    },
    "verdict": "blocked",
    "resolution": "The Linux build image was pulled and the backend plus E2E fixtures were prewarmed in the same container with GOMAXPROCS=2, GOMEMLIMIT=4GiB, and GOFLAGS=-p=1. The bounded build completed and those artifacts were used for the final managed runs."
  },
  {
    "id": "archive-resume",
    "attempt": 3,
    "revision": "3044a5a369ead91bd3e58923c4125f862b760a8e (HEAD; dirty worktree before toast assertion timing adjustment)",
    "digest": "df08300a228c7bfa02cd5c908307ebdef570cc5419dc2fc3a7367106422152d1",
    "observed": "The first managed desktop scenario verified the archived resume conflict and no-toast state, but failed at the later unarchive-toast assertion because it checked after waiting for the resumed session to finish.",
    "evidence": [
      ".local-proof/02/e2e-chromium-docker-toast-red.log"
    ],
    "sha256": {
      ".local-proof/02/e2e-chromium-docker-toast-red.log": "80ce0d7e3f5cfcbf3809538483d557aa16f7b0826d605a555f2164329db15108"
    },
    "verdict": "fail",
    "resolution": "The test now checks and dismisses the transient unarchive toast immediately after the unarchive refresh, before waiting for session completion. The managed desktop and phone reruns pass."
  },
  {
    "id": "archive-resume",
    "attempt": 4,
    "revision": "3044a5a369ead91bd3e58923c4125f862b760a8e (HEAD; dirty worktree includes the declared 02 inputs)",
    "digest": "f123926dc46b94ea9fb954f20676f19b4c3a50bcab4a59f4b3b27998c4c06467",
    "observed": "The focused backend checks pass, including rollback-error and workspace-projection error preservation after cleanup admission conflicts. Managed Chromium and mobile-Chromium each pass the archive-resume journey. The late response for archived task A leaves task B selected and focused with no failure toast; reload keeps A read-only; unarchive resumes the same session; the genuine task B launch failure produces one visible toast. The Linux plugin archive verifies as kandev-plugin-e2e@1.0.0 and contains server/plugin-linux-amd64. Changed-Go lint reports zero issues.",
    "evidence": [
      ".local-proof/02/backend-exact-final.log",
      ".local-proof/02/error-preservation-executor-red.log",
      ".local-proof/02/error-preservation-projection-red.log",
      ".local-proof/02/lint-go-changed-final.log",
      ".local-proof/02/linux-build-prewarm.log",
      ".local-proof/02/linux-plugin-package.log",
      ".local-proof/02/e2e-chromium-docker-final.log",
      ".local-proof/02/e2e-mobile-chrome-docker-final.log",
      ".local-proof/02/captures/desktop/archive-resume--archived-resume-no-toast.png",
      ".local-proof/02/captures/desktop/archive-resume--archived-session-replay.png",
      ".local-proof/02/captures/desktop/archive-resume--genuine-launch-failure.png",
      ".local-proof/02/captures/phone/mobile-archive-resume--archived-resume-no-toast.png",
      ".local-proof/02/captures/phone/mobile-archive-resume--archived-session-replay.png",
      ".local-proof/02/captures/phone/mobile-archive-resume--genuine-launch-failure.png"
    ],
    "sha256": {
      ".local-proof/02/backend-exact-final.log": "fc258da52c20057b971205e499616e353d7958ef46b8cdf280fb34eceb2a9d0c",
      ".local-proof/02/error-preservation-executor-red.log": "7fbd6ca78ec37eeeb6614e281cecbbe62bc07e12da9666b85401d61be2909b26",
      ".local-proof/02/error-preservation-projection-red.log": "789f9ea07fe4791b8062341605701b02cec9bfe5ddf215a8f885f9d6c33e965c",
      ".local-proof/02/lint-go-changed-final.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      ".local-proof/02/linux-build-prewarm.log": "01abab6f485d35708249919009f11f716009a054536207b9cd36ad1c0f680ae0",
      ".local-proof/02/linux-plugin-package.log": "5f24f39a4bd9bb852314671163fe7129adf1b691fec5966b5a7ba3076cd64864",
      ".local-proof/02/e2e-chromium-docker-final.log": "88963688bc6520de17cd1aaa61ecaa3f76b02dcef403f7514874c8c0f258987b",
      ".local-proof/02/e2e-mobile-chrome-docker-final.log": "45a058c322323c631a4bedd3545322d7071c7fc47f6986ad205bb3462055e8e6",
      ".local-proof/02/captures/desktop/archive-resume--archived-resume-no-toast.png": "b8d1c11e0d32f1c18f8098f35d48f584162a257738651b2ec131331b3f9593d4",
      ".local-proof/02/captures/desktop/archive-resume--archived-session-replay.png": "0881e8767cad3d15ef90226149bf06f7a6ce226af5fa2a82c175f1c6de035528",
      ".local-proof/02/captures/desktop/archive-resume--genuine-launch-failure.png": "52265cb9092d8ac183304674af77c6f73f8cec378c722fec2800521e4c92906e",
      ".local-proof/02/captures/phone/mobile-archive-resume--archived-resume-no-toast.png": "76d7c64ee57838b5816209c923cc18043a58d32cffb907d7d279eddb490bed26",
      ".local-proof/02/captures/phone/mobile-archive-resume--archived-session-replay.png": "b0aeed5af58570daad42c2112f2d3e8aa3036ac37d7644d7b4afff9f3fdf11f2",
      ".local-proof/02/captures/phone/mobile-archive-resume--genuine-launch-failure.png": "d95123b2f8cd10e2a86953e5f53cdbf0c694c1897b3c8381dbc572695ad5b836"
    },
    "verdict": "pass",
    "resolution": "The archive-conflict toast is suppressed only for the matching session, request, and execution. Projection and rollback failures remain visible. Captures for the desktop and phone surfaces confirm selection/focus, read-only replay, and the negative-control launch alert.",
    "review": {
      "desktop": {
        "capture": ".local-proof/02/captures/desktop/archive-resume--archived-resume-no-toast.png",
        "simplicity_verdict": "pass",
        "simplicity": "Task B stayed selected and focused after the stale response for archived task A; the conflict added no toast. The paired captures show the replay remains read-only and a genuine failure remains visible.",
        "visual_verdict": "pass",
        "visual": "The desktop captures preserve the active task row, archived read-only state, and single failure alert without horizontal overflow."
      },
      "phone": {
        "capture": ".local-proof/02/captures/phone/mobile-archive-resume--archived-resume-no-toast.png",
        "simplicity_verdict": "pass",
        "simplicity": "The task picker stayed on task B after the stale response; no conflict toast appeared. The paired captures show read-only replay and the genuine failure alert.",
        "visual_verdict": "pass",
        "visual": "The phone captures keep the task title and controls legible, with no horizontal overflow and one visible alert for the real failure."
      }
    }
  },
  {
    "id": "archive-resume",
    "attempt": 5,
    "revision": "6b7d24416e517aa8f067a2af304a576becd210ef",
    "digest": "dff0452839925fb79509ad9323e234059b60364c23382ccf354b7917b3e3d1d0",
    "observed": "Registration and resume conflicts did not hide rollback or projection errors. Desktop and phone checks kept the other task selected and showed only its genuine failure.",
    "evidence": [
      ".local-proof/final/02.log",
      ".local-proof/final/chromium.log",
      ".local-proof/final/chromium/archive-resume--archived-resume-no-toast.png",
      ".local-proof/final/chromium/archive-resume--archived-session-replay.png",
      ".local-proof/final/chromium/archive-resume--genuine-launch-failure.png",
      ".local-proof/final/mobile-chrome.log",
      ".local-proof/final/mobile-chrome/mobile-archive-resume--archived-resume-no-toast.png",
      ".local-proof/final/mobile-chrome/mobile-archive-resume--archived-session-replay.png",
      ".local-proof/final/mobile-chrome/mobile-archive-resume--genuine-launch-failure.png"
    ],
    "sha256": {
      ".local-proof/final/02.log": "889a96ab565bc7e1757173ad5f13e31e50b8df8c947c1d5d65bbef5bf2b73ac7",
      ".local-proof/final/chromium.log": "081f235fcb63cc1163376db449447f723c9a01d6c106493a52a740ad40aadc49",
      ".local-proof/final/chromium/archive-resume--archived-resume-no-toast.png": "5e97bf57e596a9d5fd5c5a6b08c42c8ff3b56e33748eb1d55c2c423eca152ccb",
      ".local-proof/final/chromium/archive-resume--archived-session-replay.png": "b0dd09f1b6c0ffe58c4f6ed459e344d0e49bc00e2194b2d1442c71bd74b18b05",
      ".local-proof/final/chromium/archive-resume--genuine-launch-failure.png": "2988e705c102ebdd22c2e4cf2bdfb7ee6e936afd275210ed06783d75bf62da0b",
      ".local-proof/final/mobile-chrome.log": "7470a77682e42f230e0bcf11bb497e94b8d636b7e89652ea505e707856512e21",
      ".local-proof/final/mobile-chrome/mobile-archive-resume--archived-resume-no-toast.png": "54f6cbaf524051afdc7de6f80438ec633bfd177ca6867800e3f924eef240b5d3",
      ".local-proof/final/mobile-chrome/mobile-archive-resume--archived-session-replay.png": "b92b074235889c8753b5eb346d779c253eb4c078f9eff60d8c221f1e8196b572",
      ".local-proof/final/mobile-chrome/mobile-archive-resume--genuine-launch-failure.png": "59a13ebf73aaf96ae95fcd32f7f3aac6fec836e51fd7c7417285b3090eeeff60"
    },
    "verdict": "pass",
    "resolution": "Rechecked after integrating main and addressing PR review findings.",
    "review": {
      "desktop": {
        "capture": ".local-proof/final/chromium/archive-resume--archived-resume-no-toast.png",
        "simplicity_verdict": "pass",
        "simplicity": "Task B stayed selected and focused after the stale response for archived task A; the conflict added no toast. The paired captures show the replay remains read-only and a genuine failure remains visible.",
        "visual_verdict": "pass",
        "visual": "The desktop captures preserve the active task row, archived read-only state, and single failure alert without horizontal overflow."
      },
      "phone": {
        "capture": ".local-proof/final/mobile-chrome/mobile-archive-resume--archived-resume-no-toast.png",
        "simplicity_verdict": "pass",
        "simplicity": "The task picker stayed on task B after the stale response; no conflict toast appeared. The paired captures show read-only replay and the genuine failure alert.",
        "visual_verdict": "pass",
        "visual": "The phone captures keep the task title and controls legible, with no horizontal overflow and one visible alert for the real failure."
      }
    }
  },
  {
    "id": "archive-resume",
    "attempt": 6,
    "revision": "a276b623edfac14e6ed09f595a68430cb044b127",
    "digest": "1315364f04a46add4a3a4dccb55d267913c466c5357bb98c70c3f7a758c0fd39",
    "observed": "A resume bootstrap failure carries suppression for its own failure stamp from the asynchronous executor commit into state publication. The fresh-start and unrelated stamp controls pass. Desktop and phone still show the genuine launch failure and keep archive replay read-only.",
    "evidence": [
      ".local-proof/fixup/02.log",
      ".local-proof/fixup/chromium.log",
      ".local-proof/fixup/chromium/archive-resume--archived-resume-no-toast.png",
      ".local-proof/fixup/chromium/archive-resume--archived-session-replay.png",
      ".local-proof/fixup/chromium/archive-resume--genuine-launch-failure.png",
      ".local-proof/fixup/mobile-chrome.log",
      ".local-proof/fixup/mobile-chrome/mobile-archive-resume--archived-resume-no-toast.png",
      ".local-proof/fixup/mobile-chrome/mobile-archive-resume--archived-session-replay.png",
      ".local-proof/fixup/mobile-chrome/mobile-archive-resume--genuine-launch-failure.png"
    ],
    "sha256": {
      ".local-proof/fixup/02.log": "8d6e60df6726d4dd0694c84336c86e9355a4a7cd5170df45d7a4f2ceb545ba43",
      ".local-proof/fixup/chromium.log": "eed816a9a366aec69dec105c4b7df81e90b63113aace8404051afd6d64f18ea1",
      ".local-proof/fixup/chromium/archive-resume--archived-resume-no-toast.png": "bbdb798cc00b337ab4ea418b114cfde48d89e0e263fd12c8448a8d46b1b7198e",
      ".local-proof/fixup/chromium/archive-resume--archived-session-replay.png": "1334e5c95b95278ddfb98cd6662fda970bfe7e0f8ede8411e4940f2d03c9cc75",
      ".local-proof/fixup/chromium/archive-resume--genuine-launch-failure.png": "f4ec06e218d289285ecc36be4c9f6ca29016961e957cb85a623c6cc884340340",
      ".local-proof/fixup/mobile-chrome.log": "5253358f3257c490a7d98a86702ba6f1550bf52cb1bfafd1935a92cb590b46a4",
      ".local-proof/fixup/mobile-chrome/mobile-archive-resume--archived-resume-no-toast.png": "d8e26877280926ecf549114f4a73c511d51a8fd7ee63108b6e9a9611b75cd865",
      ".local-proof/fixup/mobile-chrome/mobile-archive-resume--archived-session-replay.png": "19971e7722fd724dc6de84f563b76b2463a08fe4490e251435fbb487a879f3b4",
      ".local-proof/fixup/mobile-chrome/mobile-archive-resume--genuine-launch-failure.png": "6e9d41af0a0de64e8132586ea0a5af147f83269dd437731e48845111149a1117"
    },
    "verdict": "pass",
    "resolution": "Verified the CI and review fixes.",
    "review": {
      "desktop": {
        "capture": ".local-proof/fixup/chromium/archive-resume--archived-resume-no-toast.png",
        "simplicity_verdict": "pass",
        "simplicity": "Task B stayed selected and focused after the stale response for archived task A; the conflict added no toast. The paired captures show the replay remains read-only and a genuine failure remains visible.",
        "visual_verdict": "pass",
        "visual": "The desktop captures preserve the active task row, archived read-only state, and single failure alert without horizontal overflow."
      },
      "phone": {
        "capture": ".local-proof/fixup/mobile-chrome/mobile-archive-resume--archived-resume-no-toast.png",
        "simplicity_verdict": "pass",
        "simplicity": "The task picker stayed on task B after the stale response; no conflict toast appeared. The paired captures show read-only replay and the genuine failure alert.",
        "visual_verdict": "pass",
        "visual": "The phone captures keep the task title and controls legible, with no horizontal overflow and one visible alert for the real failure."
      }
    }
  }
]
```
