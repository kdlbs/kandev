---
id: "06-resume-baseline"
specification_version: 1
title: "Record the values a resumed agent receives"
status: done
wave: 6
depends_on: ["05-keep-old-values"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-WORKSPACES-TASK-ENV-MANAGER-010
acceptance_criteria:
  - AC-WORKSPACES-TASK-ENV-MANAGER-010.1
system_design:
  - ../../specs/workspaces/system-design/task-environment-focus.md
  - ../../specs/executors/system-design/session-environment-reload.md
---

# Task 06: Record the values a resumed agent receives

## Summary

A resume or **Restart agent** on Local and Worktree starts a new agent process with the current
values, but no launch record was captured for it. The panel then reported the environment as
unknown, and a later change raised no warning until the next fresh launch. Capture a record for
such resumes, keep carrying the previous record when the resume reattaches the retained process,
and leave other runtimes unverified. See [Decisions](plan.md#decisions).

## In scope

- `shouldCaptureLaunchEnvironmentRecord` captures Local and Worktree resumes.
- `persistStartedLaunchEnvironmentRecord` carries the previous record for a reattached process and
  stores the new capture otherwise.
- The warm-resume freshness journey on desktop and phone.
- The workspace requirement and design, the executors design, and public docs.

## Out of scope

- Recording resumes on Docker, remote, and plugin runtimes.
- Recovery and candidate launches.

## Acceptance

- After a Local or Worktree resume that starts a new process, the warning clears, the agent reports
  the current value, and a later change raises the warning again.
- A resume that reattaches the retained process keeps the previous record and its pending change.
- A resume on another runtime captures nothing and stays unverified.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agent/runtime/lifecycle/launch_environment_record.go",
    "apps/backend/internal/agent/runtime/lifecycle/launch_environment_record_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/launch_environment_resume_record_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_launch.go",
    "apps/backend/internal/agent/runtime/lifecycle/workspace_slot_freshness_regressions_test.go",
    "apps/web/e2e/tests/task/mobile-task-environment-panel.spec.ts",
    "apps/web/e2e/tests/task/task-environment-freshness-flows.ts",
    "apps/web/e2e/tests/task/task-environment-freshness-journeys.ts",
    "apps/web/e2e/tests/task/task-environment-panel.spec.ts"
  ],
  "scenarios": [
    {
      "id": "resume-baseline-backend",
      "ac": ["AC-WORKSPACES-TASK-ENV-MANAGER-010.1"],
      "owner": "06-resume-baseline",
      "setup": "A session with a launch record; a binding change; resumes on worktree, local, and local_docker; a retained and a replacement process",
      "action": "Resolve the resume environment, persist through persistStartedLaunchEnvironmentRecord, and read task.environment.pending",
      "expected": "Local and Worktree resumes capture a record for the new execution; a replacement stores it and a later change is detected; a retained process carries the previous record; local_docker and recovery resumes capture nothing and stay unverified",
      "check": "go test -tags fts5 ./internal/agent/runtime/lifecycle -run 'TaskEnvironmentPending|WarmResume|ResumeOnFreshProcess|StartedLaunchRecord|LaunchEnvironment|Resumed|SlotTrust'",
      "surfaces": []
    },
    {
      "id": "resume-baseline-journey",
      "ac": ["AC-WORKSPACES-TASK-ENV-MANAGER-010.1"],
      "owner": "06-resume-baseline",
      "setup": "A worktree session whose bound secret rotated after launch; desktop and phone",
      "action": "Stop and resume the session, probe the agent, then rotate the secret again",
      "expected": "The warning clears after the resume; the agent reports the rotated value's digest; the second rotation shows the warning and the key in Environment; no secret value is sent",
      "check": "pnpm e2e:run tests/task/task-environment-panel.spec.ts and --project=mobile-chrome tests/task/mobile-task-environment-panel.spec.ts",
      "surfaces": []
    }
  ]
}
```

## Verification

```bash
set -e
(cd apps/backend && go test -trimpath -tags fts5 ./internal/agent/runtime/lifecycle -run 'TaskEnvironmentPending|WarmResume|ResumeOnFreshProcess|StartedLaunchRecord|LaunchEnvironment|Resumed|SlotTrust' -count=1)
(cd apps/web && pnpm e2e:run tests/task/task-environment-panel.spec.ts)
(cd apps/web && pnpm e2e:run --project=mobile-chrome tests/task/mobile-task-environment-panel.spec.ts)
git diff --check
```

## Files likely touched

- `apps/backend/internal/agent/runtime/lifecycle/launch_environment_record.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_launch.go`
- `apps/web/e2e/tests/task/task-environment-freshness-flows.ts`
- `docs/specs/workspaces/requirements/task-environment-focus.md`
- `docs/specs/workspaces/system-design/task-environment-focus.md`
- `docs/specs/executors/system-design/session-environment-reload.md`
- `docs/public/executors.md`

## Dependencies

Task 05.

## Risks

- The rule trusts that a new Local or Worktree process receives the resolved values; the E2E probe
  checks the agent's value after a resume.
- A resume misreported as created when it reattached would record values the process lacks.

## Parallelism

`sequential`

## Inputs

- [Workspace design: task environment focus](../../specs/workspaces/system-design/task-environment-focus.md)
- [Decisions](plan.md#decisions)

## Results

```json
[
  {
    "id": "resume-baseline-backend",
    "attempt": 1,
    "revision": "ddaf16b7c9+worktree",
    "observed": "go test -tags fts5 passed 40 lifecycle tests. Local and Worktree resumes capture a record for the new execution; persistStartedLaunchEnvironmentRecord stores it for a replacement process, and a later binding change is detected against it; a retained process carries the previous record and keeps its pending change; local_docker and recovery resumes capture nothing and stay unverified.",
    "digest": "e0b89091bbeb615ded5d81ed0de6b21d300028b869ef3fd275b57eb5271b0f46",
    "verdict": "pass",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/session-environment-reload/task-06/go-test.log"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/session-environment-reload/task-06/go-test.log": "9c09cb57040043e7e93f3b2de85604c8e9d077e953997ab2299b5eee72b2ccdc"
    }
  },
  {
    "id": "resume-baseline-journey",
    "attempt": 1,
    "revision": "ddaf16b7c9+worktree",
    "observed": "chromium and mobile-chrome passed all 13 tests of each Environment panel spec. In the resume journey the warning cleared after stop and resume, the env probe reported the rotated value's digest, and rotating the secret again showed the warning and E2E_FRESH_ROTATED in Environment with Reload offered; no secret value crossed the WebSocket. Before the fix, a frame capture showed task.environment.pending answering recorded:false for the resumed execution, so no later change could raise the warning. The phone details capture shows the second rotation detected after the resume.",
    "digest": "e0b89091bbeb615ded5d81ed0de6b21d300028b869ef3fd275b57eb5271b0f46",
    "verdict": "pass",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/session-environment-reload/task-06/e2e-chromium.log",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/task-06/e2e-mobile.log",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/task-06/phone-details.png"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/session-environment-reload/task-06/e2e-chromium.log": "17600b4f6a63ad3025a3510b93c842fc7a74ee2fd5335f32545c0ea4aac9bd8d",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/task-06/e2e-mobile.log": "dc402990f2c3bdd7fb84a24c6b1c77b843636595931983d93e4f2e95b3183646",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/task-06/phone-details.png": "5d0d0a226a00f267a84054b71c3ead4040a5f16bd50096e8dbbe4db9fe12e62b"
    }
  },
  {
    "id": "resume-baseline-backend",
    "attempt": 2,
    "resolution": "The branch was rebased onto main at cfe6b9455b, which changed the shared restart path and other inputs; the checks were rerun on the rebased tree.",
    "revision": "f0023e049c",
    "observed": "The lifecycle run passed: Local and Worktree resumes record the delivered values, and a retained process keeps the previous record.",
    "digest": "162819e7ca59acc32250ae3572976686e9396fa7e39c7e7f58f7254090f83593",
    "verdict": "pass",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-f0023e049c/go-lifecycle.log"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-f0023e049c/go-lifecycle.log": "2334081ca357f3a4868a23e4eb395f0c136da0227dfae6d8d60988c83e90da76"
    }
  },
  {
    "id": "resume-baseline-journey",
    "attempt": 2,
    "resolution": "The branch was rebased onto main at cfe6b9455b, which changed the shared restart path and other inputs; the checks were rerun on the rebased tree.",
    "revision": "f0023e049c",
    "observed": "chromium and mobile-chrome each passed all 13 Environment panel tests, including the resume journey.",
    "digest": "162819e7ca59acc32250ae3572976686e9396fa7e39c7e7f58f7254090f83593",
    "verdict": "pass",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-f0023e049c/e2e-panel-chromium.log",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-f0023e049c/e2e-panel-mobile.log"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-f0023e049c/e2e-panel-chromium.log": "ba5dc6eda429c6072eda2a9bf4af578db863bc144bea3740aaf81b808d4d98f4",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-f0023e049c/e2e-panel-mobile.log": "9dadc2bf05756ca1cf3dd8ca52f2458796659bc868dbe1f4b3116ab4cb68a675"
    }
  },
  {
    "id": "resume-baseline-backend",
    "attempt": 3,
    "resolution": "PR review fixes changed the reset scope, the pre-reset push, and the shared inputs; the checks were rerun at the fix commit.",
    "revision": "2fce0e0015",
    "observed": "The lifecycle run passed: Local and Worktree resumes record the delivered values, and a retained process keeps the previous record.",
    "digest": "8c252ca78594efc50c21947da82daa5dddd895f923679497bb474aa1a08f01d8",
    "verdict": "pass",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-1/go-lifecycle.log"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-1/go-lifecycle.log": "e6311439b57e39360aad8255812dd1e4ad99280a84752e07644ff1bf50a3a816"
    }
  },
  {
    "id": "resume-baseline-journey",
    "attempt": 3,
    "resolution": "PR review fixes changed the reset scope, the pre-reset push, and the shared inputs; the checks were rerun at the fix commit.",
    "revision": "2fce0e0015",
    "observed": "chromium and mobile-chrome each passed all 13 Environment panel tests, including the resume journey.",
    "digest": "8c252ca78594efc50c21947da82daa5dddd895f923679497bb474aa1a08f01d8",
    "verdict": "pass",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-1/e2e-panel-chromium.log",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-1/e2e-panel-mobile.log"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-1/e2e-panel-chromium.log": "b6462c81aa736afe8c19ecbb586278d1bd453d34b7679f428240acf978b97fb8",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-1/e2e-panel-mobile.log": "9dadc2bf05756ca1cf3dd8ca52f2458796659bc868dbe1f4b3116ab4cb68a675"
    }
  },
  {
    "id": "resume-baseline-backend",
    "attempt": 4,
    "resolution": "A review follow-up scoped the reset's running check to the environment. Go and E2E checks were rerun; checks whose code did not change keep their 2fce0e0015 evidence.",
    "revision": "da5692f492",
    "observed": "The lifecycle run passed: Local and Worktree resumes record the delivered values, and a retained process keeps the previous record.",
    "digest": "b9692a1f6f2300689c482646b972f928423bd56b34c4781c7f028b304e8a37c9",
    "verdict": "pass",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-2/go-lifecycle.log"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-2/go-lifecycle.log": "8806cc8a81ad2a038ac36a5e88ad6028a60622cbadec101d60c4dcffba01f6eb"
    }
  },
  {
    "id": "resume-baseline-journey",
    "attempt": 4,
    "resolution": "A review follow-up scoped the reset's running check to the environment. Go and E2E checks were rerun; checks whose code did not change keep their 2fce0e0015 evidence.",
    "revision": "da5692f492",
    "observed": "chromium and mobile-chrome each passed all 13 Environment panel tests, including the resume journey.",
    "digest": "b9692a1f6f2300689c482646b972f928423bd56b34c4781c7f028b304e8a37c9",
    "verdict": "pass",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-2/e2e-panel-chromium.log",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-2/e2e-panel-mobile.log"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-2/e2e-panel-chromium.log": "b99051db7805d2fc5ab8d42be644588711a306eac39f8f17a784eabe2a30fc48",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-2/e2e-panel-mobile.log": "9dadc2bf05756ca1cf3dd8ca52f2458796659bc868dbe1f4b3116ab4cb68a675"
    }
  }
]
```
