---
id: "01-omp-job-tracker"
title: "Track OMP background jobs"
specification_version: 1
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-BACKGROUND-WORK-012
acceptance_criteria:
  - AC-AGENTS-BACKGROUND-WORK-012.1
  - AC-AGENTS-BACKGROUND-WORK-012.2
  - AC-AGENTS-BACKGROUND-WORK-012.3
  - AC-AGENTS-BACKGROUND-WORK-012.4
  - AC-AGENTS-BACKGROUND-WORK-012.5
  - AC-AGENTS-BACKGROUND-WORK-012.6
  - AC-AGENTS-BACKGROUND-WORK-012.7
  - AC-AGENTS-BACKGROUND-WORK-012.8
system_design:
  - ../../specs/agents/system-design/background-work-omp.md
---

# Task 01: Track OMP background jobs

## Summary

Track OMP jobs in the ACP adapter and publish them through the existing
Background Work path. Every ending leaves each job settled, unknown, or ended.

## In scope

- One tracker file in the ACP adapter, with its calls from the update, prompt,
  reset, and close paths.
- Unknown shell workloads in the context-reset fence.
- Clarification watchdog behavior for Background Work events.
- Tests for each ending and for the client state transitions.

## Out of scope

- Browser tests, a mock agent fixture, public documentation, and a run with a
  real OMP release. Task 02 owns these.

## Acceptance

- Each unambiguous call has at most one workload, which settles at most once.
- A finished launch card and foreground state do not change with job updates.
- No workload stays running after its prompt grace period or its process ends.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agentctl/server/adapter/transport/acp/omp_jobs.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/omp_jobs_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_updates.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/opencode_plugin_claims.go",
    "apps/backend/internal/agent/runtime/lifecycle/execution_context_reset.go",
    "apps/backend/internal/agent/runtime/lifecycle/execution_context_test.go",
    "apps/backend/internal/orchestrator/event_handlers_streaming.go",
    "apps/backend/internal/orchestrator/omp_jobs_projection_test.go",
    "apps/web/lib/state/slices/session-runtime/background-work-state.test.ts"
  ],
  "scenarios": [
    {
      "id": "tracker",
      "ac": [
        "AC-AGENTS-BACKGROUND-WORK-012.1",
        "AC-AGENTS-BACKGROUND-WORK-012.2",
        "AC-AGENTS-BACKGROUND-WORK-012.3",
        "AC-AGENTS-BACKGROUND-WORK-012.4",
        "AC-AGENTS-BACKGROUND-WORK-012.5",
        "AC-AGENTS-BACKGROUND-WORK-012.7",
        "AC-AGENTS-BACKGROUND-WORK-012.8"
      ],
      "owner": "01-omp-job-tracker",
      "setup": "adapter with Background Work enabled and synthetic OMP frames",
      "action": "feed launches, progress, final states, cancels, and later prompts",
      "expected": "one workload per call with one outcome, and no change to a finished card",
      "check": "go test -race on the ACP adapter package",
      "surfaces": []
    },
    {
      "id": "endings",
      "ac": [
        "AC-AGENTS-BACKGROUND-WORK-012.3",
        "AC-AGENTS-BACKGROUND-WORK-012.4",
        "AC-AGENTS-BACKGROUND-WORK-012.5",
        "AC-AGENTS-BACKGROUND-WORK-012.6"
      ],
      "owner": "01-omp-job-tracker",
      "setup": "real task store with one running OMP job",
      "action": "stop, crash, restart, and delete the session, and send job updates during a clarification",
      "expected": "no row stays running without its process, and the watchdog stays armed",
      "check": "go test TestOMPJob and TestBackgroundJobUpdate in the orchestrator package",
      "surfaces": []
    },
    {
      "id": "reset-fence",
      "ac": [
        "AC-AGENTS-BACKGROUND-WORK-012.6"
      ],
      "owner": "01-omp-job-tracker",
      "setup": "context reset with a retired shell workload",
      "action": "commit the replacement session",
      "expected": "the unknown report is delivered",
      "check": "go test TestContextResetAcceptsRetiredWatchProjectionForCommittedSession",
      "surfaces": []
    },
    {
      "id": "client-state",
      "ac": [
        "AC-AGENTS-BACKGROUND-WORK-012.5"
      ],
      "owner": "01-omp-job-tracker",
      "setup": "client store with an unknown workload",
      "action": "apply running and completed updates",
      "expected": "the store accepts both",
      "check": "vitest background-work-state.test.ts",
      "surfaces": []
    }
  ]
}
```

## Verification

Run from the repository root.

```bash
(cd apps/backend && go test -trimpath -race -count=1 ./internal/agentctl/server/adapter/transport/acp)
(cd apps/backend && go test -trimpath -count=1 ./internal/orchestrator -run 'TestOMPJob|TestBackgroundJobUpdate')
(cd apps/backend && go test -trimpath -count=1 ./internal/agent/runtime/lifecycle -run TestContextResetAcceptsRetiredWatchProjectionForCommittedSession)
(cd apps && pnpm --filter @kandev/web exec vitest run lib/state/slices/session-runtime/background-work-state.test.ts)
```

## Dependencies

None.

## Risks

- Synthetic frames can differ from OMP 19.8.11 traffic. Task 02 records it.

## Results

All four checks passed. Before the change, the tracker tests, the reset-fence
test, and the watchdog test failed. The other ending tests and the client store
test passed without a production change.

Changed-package Go lint reported no issues. The full orchestrator suite passed
before a later test-only addition and a constant cleanup in the tracker. In the
full lifecycle suite, eight retained-workspace probe tests failed with the
same names on the unmodified base commit.

The web test ran in a scratch installation with the lockfile versions, because
one dependency could not be downloaded for a full install.

```json
[
  {
    "id": "tracker",
    "attempt": 1,
    "revision": "c4ef6b8692b7430b53244419094ab143b7957aeb",
    "digest": "ac29893e5dc961adc8d87406c3ae3550bec053fe8bff7cdc752e312d9eaeb685",
    "observed": "The complete ACP adapter package passed with the race detector.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/omp-background-work/tracker.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/omp-background-work/tracker.txt": "f7dc36cc70011cda628a9091befd01a279e474bcaaf3f1b2a6cc9848e6480cba"
    }
  },
  {
    "id": "endings",
    "attempt": 1,
    "revision": "c4ef6b8692b7430b53244419094ab143b7957aeb",
    "digest": "ac29893e5dc961adc8d87406c3ae3550bec053fe8bff7cdc752e312d9eaeb685",
    "observed": "Every ending test passed against the real task store, and job updates left the watchdog armed.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/omp-background-work/endings.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/omp-background-work/endings.txt": "98b3e9d3095dd0f7692003f9825d7877ed6251a1b82b4809576b3ff420758b7b"
    }
  },
  {
    "id": "reset-fence",
    "attempt": 1,
    "revision": "c4ef6b8692b7430b53244419094ab143b7957aeb",
    "digest": "ac29893e5dc961adc8d87406c3ae3550bec053fe8bff7cdc752e312d9eaeb685",
    "observed": "The fence delivered unknown shell, monitor, and subagent reports to the replacement session.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/omp-background-work/reset-fence.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/omp-background-work/reset-fence.txt": "e45517beaacc5b4bc789f24eac01ab07a347d382d5fe32ee5d8a4e487ebd4b5d"
    }
  },
  {
    "id": "client-state",
    "attempt": 1,
    "revision": "c4ef6b8692b7430b53244419094ab143b7957aeb",
    "digest": "ac29893e5dc961adc8d87406c3ae3550bec053fe8bff7cdc752e312d9eaeb685",
    "observed": "All 16 tests in the file passed, including unknown to running and unknown to completed.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/omp-background-work/client-state.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/omp-background-work/client-state.txt": "1fd313990ac9853e8e827862c83bf329b356b9e3d8730ef28ff139de46cf219e"
    }
  }
]
```
