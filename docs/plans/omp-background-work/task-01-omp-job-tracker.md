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
- Unknown shell workloads and final workload states in the context-reset fence.
- Background Work events while another prompt is cancelled.
- A task call's own failure on a card that its job closed.
- Clarification watchdog behavior for Background Work events.
- Tests for each ending and for the client state transitions.

## Out of scope

- Browser tests, a mock agent fixture, public documentation, and a run with a
  real OMP release. Task 02 owns these.

## Acceptance

- Each unambiguous call has at most one workload, which settles at most once.
- A finished launch card and foreground state do not change with job updates.
- A final job state from the current execution reaches the store.
- A failed call shows its error on the stored card.
- No workload stays running after its prompt grace period or its process ends.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agentctl/server/adapter/transport/acp/omp_jobs.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/omp_jobs_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/omp_jobs_identity_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/omp_jobs_prompt_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_capacity_continuation.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt_cancel.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_updates.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_copilot_native.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_tools.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/provider_replacement.go",
    "apps/backend/internal/agentctl/types/streams/tool_display_bounds.go",
    "apps/backend/internal/agent/runtime/lifecycle/execution_context_reset.go",
    "apps/backend/internal/agent/runtime/lifecycle/execution_context_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_interaction_reset_timeout_test.go",
    "apps/backend/internal/orchestrator/event_handlers_streaming.go",
    "apps/backend/internal/orchestrator/omp_jobs_projection_test.go",
    "apps/backend/internal/orchestrator/omp_jobs_delivery_test.go",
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
      "check": "go test TestOMP and TestBackgroundJobUpdate in the orchestrator package",
      "surfaces": []
    },
    {
      "id": "late-results",
      "ac": [
        "AC-AGENTS-BACKGROUND-WORK-012.2",
        "AC-AGENTS-BACKGROUND-WORK-012.3",
        "AC-AGENTS-BACKGROUND-WORK-012.4"
      ],
      "owner": "01-omp-job-tracker",
      "setup": "scripted OMP agent connected to the real adapter, orchestrator handler, and SQLite store",
      "action": "finish a job while a later prompt is cancelled, and fail a task call after its background part finished",
      "expected": "the stored row has the outcome and first turn, and the stored card has the failure and its text",
      "check": "go test TestOMPJobOutcomeIsStored and TestOMPFailedTaskCall in the orchestrator package",
      "surfaces": []
    },
    {
      "id": "reset-fence",
      "ac": [
        "AC-AGENTS-BACKGROUND-WORK-012.6"
      ],
      "owner": "01-omp-job-tracker",
      "setup": "context reset with a retired shell workload and a job that just finished",
      "action": "commit the replacement session",
      "expected": "the unknown report and the final state are delivered",
      "check": "go test TestContextReset in the lifecycle package",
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
(cd apps/backend && go test -trimpath -race -count=1 ./internal/orchestrator -run 'TestOMP|TestBackgroundJobUpdate|Cancel')
(cd apps/backend && go test -trimpath -count=1 ./internal/agent/runtime/lifecycle -run 'TestContextReset|TestFinishContextReset|ResetAgentContext')
(cd apps && pnpm --filter @kandev/web exec vitest run lib/state/slices/session-runtime/background-work-state.test.ts)
```

## Dependencies

None.

## Risks

- Synthetic frames can differ from OMP 19.8.11 with a real model. Task 02
  records that run.

## Results

All five checks passed. Before the first change, the tracker tests, the
reset-fence test, and the watchdog test failed. A review then found two defects.
Their tests failed on the stored row and the stored card before the fix, and so
did the test for a final state that arrives during a reset.

Changed-package Go lint reported no issues. The full orchestrator suite passed
before a later split of one tracker function. In the full lifecycle suite, eight
retained-workspace probe tests failed with the same names on the unmodified base
commit.

The web test ran in a scratch installation with the lockfile versions, because
one dependency could not be downloaded for a full install.

Frames recorded from OMP 19.8.11 with a scripted model were then replayed through
the adapter. Every finished card stayed closed, and every completed call gave one
workload with the recorded outcome. Two test cases were added for the recorded
shapes, and only the adapter package was run again. No production code changed
after the other checks.

The branch was then rebased onto `472190ae32`, and AC-AGENTS-BACKGROUND-WORK-012.2
was corrected. All five checks passed again as attempt 2. The full orchestrator
packages passed. In the full lifecycle packages, the same eight retained-workspace
probe tests failed with status 404 on this branch and on `472190ae32`, and no
others. Go vet, gofmt, and lint reported nothing on the changed packages.

After the pull request opened, AC-AGENTS-BACKGROUND-WORK-012.4 was reworded to say
that only shell workloads keep result text. No production code changed. All five
checks passed again as attempt 3.

After an automated review, the tracker stopped recording calls that cannot start
a job. All five checks passed again as attempt 4.

The reset fence then changed to keep only the newest final state of each job. The
new test failed on the earlier code. All five checks passed again as attempt 5.
In the full lifecycle packages, the same eight tests failed as on `472190ae32`,
and no others.

Upstream main `b35c3f156b` was then merged, without conflicts. All five checks
passed again as attempt 6, and so did the full orchestrator packages. In the full
lifecycle packages, the same eight tests failed on this branch and on
`b35c3f156b`, and no others.

A later review found five tracker defects. Their tests failed on the earlier code:

- A final state was lost if it arrived just before a reset bound the new session.
- Display output of a replaced session was added to a new command.
- A woken child of an earlier call could fail the card of another tool.
- A repeated job name kept a mixed task card open.
- An update with both a final state and inline results was sent twice.

The tracker no longer uses job names. On a reused call ID, only the call's own
result reaches its card. The 308 recorded messages of the live run gave the same
tool and job events before and after these changes.

The next review found two more defects. Their tests also failed first. A status
line could take the place of a task's inline result, and two OMP markers for
shortened output were ignored. It also showed that a repeated call ID updates the
earlier stored card. A run with the tracker off, and one with a `read` call, gave
the same result, so the design lists this as a limit of the shared message store.

A third review found one more marker for shortened output, the optional Spotlight
cut. All marker fields of OMP 19.8.11 for bash and eval were then compared with
the tracker. The design lists the two cases that have no field.

Two more reviews found gaps between a change of the prompt turn and the grace
timer. The old timer could expire while a prompt opened or closed. A prompt whose
session was replaced started the timer late or a second time. The turn and the
timer now change in one locked step. The tests failed on the earlier code.

A sixth review found that a change to the task's MCP packages could restart OMP
while a job was running or unknown, and that a job's times included the wait in
the update queue. Both have a test that failed on the earlier code.

A seventh review found that this protection missed work without a row, and that a
cancelled task on a reused call ID could block the change for good. The tracker now
keeps the state of the work apart from the rows. The tests failed on the earlier
code.

Later reviews tried to keep the state and error text of a card right after a cancel
or a failed prompt. Each version of that code brought a new fault when a cancel met
a later prompt or a resumed session, and some of them stopped the wrong prompt. OMP
therefore uses the shared cancel and error handling unchanged. The design lists the
wrong card states that remain. The jobs never depended on that code.

The reset fence had a similar history. A failed reset now drops waiting states as it
did before this work, and a completed reset opens the fence before it delivers the
last ones. A test covers the reports that arrive in between.

The last three review rounds found nothing in the same commit, `d7f8a224fe`. All
checks were then repeated as attempt 7. One storage test that this branch does not
change failed in the adapter package. It also fails on unmodified main. The package
passed as attempt 8. The 308 recorded live messages gave the same 209 events as on
`871fd6fdee`, the version of the live run.

Upstream main `328a38018f` was then merged, without conflicts and without a change to
the product code of this branch. All checks passed again as the last attempts. In the
full lifecycle packages, the same eight tests failed on this branch and on
`328a38018f`. Main had four more failures, only because its scratch copy lacked the
`k8s` scripts.

```json
[
  {
    "id": "tracker",
    "attempt": 1,
    "revision": "aa16ed07f7748396f533e82ccc5b4a291ade721b",
    "digest": "f7bb54d66ddfd44ae58679586b2a7a4f483ba7808ce877f08194c6bb3059a0e3",
    "observed": "The complete ACP adapter package passed with the race detector.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/omp-background-work/tracker.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/omp-background-work/tracker.txt": "73499715598f551eea7303a007b50d4500408ec165f9f374b37c3ff5d6682ab9"
    }
  },
  {
    "id": "endings",
    "attempt": 1,
    "revision": "dae538d538a1d74e84f3b56b2a91d3e3b931b603",
    "digest": "f7bb54d66ddfd44ae58679586b2a7a4f483ba7808ce877f08194c6bb3059a0e3",
    "observed": "Every ending test passed against the real task store, and the existing cancellation tests passed with the race detector.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/omp-background-work/endings.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/omp-background-work/endings.txt": "9e52718250caf18aefe6315afadfa9350712c1f99bf07fbcdc547ce7491e1b95"
    }
  },
  {
    "id": "late-results",
    "attempt": 1,
    "revision": "dae538d538a1d74e84f3b56b2a91d3e3b931b603",
    "digest": "f7bb54d66ddfd44ae58679586b2a7a4f483ba7808ce877f08194c6bb3059a0e3",
    "observed": "The stored row kept its outcome and first turn. The stored card showed the failure and its text in all four cases.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/omp-background-work/late-results.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/omp-background-work/late-results.txt": "9e52718250caf18aefe6315afadfa9350712c1f99bf07fbcdc547ce7491e1b95"
    }
  },
  {
    "id": "reset-fence",
    "attempt": 1,
    "revision": "dae538d538a1d74e84f3b56b2a91d3e3b931b603",
    "digest": "f7bb54d66ddfd44ae58679586b2a7a4f483ba7808ce877f08194c6bb3059a0e3",
    "observed": "The fence delivered unknown reports and final states, and dropped other events from the replaced session.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/omp-background-work/reset-fence.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/omp-background-work/reset-fence.txt": "cdd34913a6230018123febdb68649e8ee7abfd84b95cc5c35be89f4686506d6a"
    }
  },
  {
    "id": "client-state",
    "attempt": 1,
    "revision": "dae538d538a1d74e84f3b56b2a91d3e3b931b603",
    "digest": "f7bb54d66ddfd44ae58679586b2a7a4f483ba7808ce877f08194c6bb3059a0e3",
    "observed": "All 16 tests in the file passed, including unknown to running and unknown to completed.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/omp-background-work/client-state.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/omp-background-work/client-state.txt": "39a4cc97dc11bc865d4e4c1bad8211153a67beed15d4b4412b8f7b08e8532895"
    }
  },
  {
    "id": "tracker",
    "attempt": 2,
    "revision": "9c05a18fff2fd450a3c4e314a31e41215a4b2bec",
    "digest": "644a597859243ecbd3374629bbdf5dcf991d025a3c12e63767972ae37b946c31",
    "observed": "The complete ACP adapter package passed with the race detector on the combined branch.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/omp-background-work/release/tracker.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/omp-background-work/release/tracker.txt": "93f456146cd83fd3866c63c59ce5d674afcf6c37d3389b2e91fe0ddae1003186"
    },
    "resolution": "Repeated after the rebase onto 472190ae32 and the correction of AC-AGENTS-BACKGROUND-WORK-012.2. Attempt 1 had passed."
  },
  {
    "id": "endings",
    "attempt": 2,
    "revision": "9c05a18fff2fd450a3c4e314a31e41215a4b2bec",
    "digest": "644a597859243ecbd3374629bbdf5dcf991d025a3c12e63767972ae37b946c31",
    "observed": "Every ending test and the existing cancellation tests passed with the race detector on the combined branch.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/omp-background-work/release/orchestrator-focused.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/omp-background-work/release/orchestrator-focused.txt": "082a2190c703ac00c6efc9490f6ea1701afe487b821d17747cc667b2f850c082"
    },
    "resolution": "Repeated after the rebase onto 472190ae32 and the correction of AC-AGENTS-BACKGROUND-WORK-012.2. Attempt 1 had passed."
  },
  {
    "id": "late-results",
    "attempt": 2,
    "revision": "9c05a18fff2fd450a3c4e314a31e41215a4b2bec",
    "digest": "644a597859243ecbd3374629bbdf5dcf991d025a3c12e63767972ae37b946c31",
    "observed": "The stored row kept its outcome and first turn, and the stored card showed the failure and its text on the combined branch.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/omp-background-work/release/orchestrator-focused.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/omp-background-work/release/orchestrator-focused.txt": "082a2190c703ac00c6efc9490f6ea1701afe487b821d17747cc667b2f850c082"
    },
    "resolution": "Repeated after the rebase onto 472190ae32 and the correction of AC-AGENTS-BACKGROUND-WORK-012.2. Attempt 1 had passed."
  },
  {
    "id": "reset-fence",
    "attempt": 2,
    "revision": "9c05a18fff2fd450a3c4e314a31e41215a4b2bec",
    "digest": "644a597859243ecbd3374629bbdf5dcf991d025a3c12e63767972ae37b946c31",
    "observed": "The fence delivered unknown reports and final states on the combined branch.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/omp-background-work/release/reset-fence.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/omp-background-work/release/reset-fence.txt": "4c38e7e763a72911afea3e236239d75776f1948b3fcc89bbfc535f0a8537c0e1"
    },
    "resolution": "Repeated after the rebase onto 472190ae32 and the correction of AC-AGENTS-BACKGROUND-WORK-012.2. Attempt 1 had passed."
  },
  {
    "id": "client-state",
    "attempt": 2,
    "revision": "9c05a18fff2fd450a3c4e314a31e41215a4b2bec",
    "digest": "644a597859243ecbd3374629bbdf5dcf991d025a3c12e63767972ae37b946c31",
    "observed": "All 16 tests in the file passed on the combined branch.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/omp-background-work/release/client-state.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/omp-background-work/release/client-state.txt": "add13791df6925645c95eab30ecb65496609fce3dd564eadaad9eda8fef8edaf"
    },
    "resolution": "Repeated after the rebase onto 472190ae32 and the correction of AC-AGENTS-BACKGROUND-WORK-012.2. Attempt 1 had passed."
  },
  {
    "id": "tracker",
    "attempt": 3,
    "revision": "9639d3f3ff9a49eb8d4784f855d4dd92e1a85f05",
    "digest": "591033c333cd44dd5ca8e56d1cd9179ba2b4e90c7ddcd8317c953ea677bdb7a4",
    "observed": "The complete ACP adapter package passed with the race detector.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/omp-background-work/pr-6141/tracker.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/omp-background-work/pr-6141/tracker.txt": "23ec19e5096ca248aa5501adab4fc7c4f0c42529c343de2743958b30331f9c50"
    },
    "resolution": "Repeated after the wording of AC-AGENTS-BACKGROUND-WORK-012.4 was corrected and the OMP test assertions were made stricter. Attempt 2 had passed."
  },
  {
    "id": "endings",
    "attempt": 3,
    "revision": "9639d3f3ff9a49eb8d4784f855d4dd92e1a85f05",
    "digest": "591033c333cd44dd5ca8e56d1cd9179ba2b4e90c7ddcd8317c953ea677bdb7a4",
    "observed": "Every ending test and the existing cancellation tests passed with the race detector.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/omp-background-work/pr-6141/orchestrator-focused.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/omp-background-work/pr-6141/orchestrator-focused.txt": "9eb093ef3ae021e434eb7f6782d97587a1fca0ba6c33aade3f393f1c4c9c6ea1"
    },
    "resolution": "Repeated after the wording of AC-AGENTS-BACKGROUND-WORK-012.4 was corrected and the OMP test assertions were made stricter. Attempt 2 had passed."
  },
  {
    "id": "late-results",
    "attempt": 3,
    "revision": "9639d3f3ff9a49eb8d4784f855d4dd92e1a85f05",
    "digest": "591033c333cd44dd5ca8e56d1cd9179ba2b4e90c7ddcd8317c953ea677bdb7a4",
    "observed": "The stored row kept its outcome and first turn, and the stored card showed the failure and its text.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/omp-background-work/pr-6141/orchestrator-focused.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/omp-background-work/pr-6141/orchestrator-focused.txt": "9eb093ef3ae021e434eb7f6782d97587a1fca0ba6c33aade3f393f1c4c9c6ea1"
    },
    "resolution": "Repeated after the wording of AC-AGENTS-BACKGROUND-WORK-012.4 was corrected and the OMP test assertions were made stricter. Attempt 2 had passed."
  },
  {
    "id": "reset-fence",
    "attempt": 3,
    "revision": "9639d3f3ff9a49eb8d4784f855d4dd92e1a85f05",
    "digest": "591033c333cd44dd5ca8e56d1cd9179ba2b4e90c7ddcd8317c953ea677bdb7a4",
    "observed": "The fence delivered unknown reports and final states.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/omp-background-work/pr-6141/reset-fence.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/omp-background-work/pr-6141/reset-fence.txt": "0d92bda28bf3e31faac5185e70571d2334aa6d0fd3d5637082fb01b2aa931a89"
    },
    "resolution": "Repeated after the wording of AC-AGENTS-BACKGROUND-WORK-012.4 was corrected and the OMP test assertions were made stricter. Attempt 2 had passed."
  },
  {
    "id": "client-state",
    "attempt": 3,
    "revision": "9639d3f3ff9a49eb8d4784f855d4dd92e1a85f05",
    "digest": "591033c333cd44dd5ca8e56d1cd9179ba2b4e90c7ddcd8317c953ea677bdb7a4",
    "observed": "All 16 tests in the file passed.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/omp-background-work/pr-6141/client-state.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/omp-background-work/pr-6141/client-state.txt": "a9e293a24698cb10841a039eae552403465efff0006175e607c56af6f16a1082"
    },
    "resolution": "Repeated after the wording of AC-AGENTS-BACKGROUND-WORK-012.4 was corrected and the OMP test assertions were made stricter. Attempt 2 had passed."
  },
  {
    "id": "tracker",
    "attempt": 4,
    "revision": "7b8d4583d9451bcbeaf3e0e171b4dd3060970784",
    "digest": "1c807124a501c8f798a7e60454fd845835648126efaad5529a86cb9dfb80cd69",
    "observed": "The complete ACP adapter package passed with the race detector, including the new test for calls that cannot start a job.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/omp-background-work/pr-6141-b/tracker.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/omp-background-work/pr-6141-b/tracker.txt": "fe607695ae681fc727983d84a7264ffa1d052e013d92265986118d5d880f813b"
    },
    "resolution": "Repeated after the tracker stopped recording calls that cannot start a job. Attempt 3 had passed."
  },
  {
    "id": "endings",
    "attempt": 4,
    "revision": "7b8d4583d9451bcbeaf3e0e171b4dd3060970784",
    "digest": "1c807124a501c8f798a7e60454fd845835648126efaad5529a86cb9dfb80cd69",
    "observed": "Every ending test and the existing cancellation tests passed with the race detector.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/omp-background-work/pr-6141-b/orchestrator-focused.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/omp-background-work/pr-6141-b/orchestrator-focused.txt": "028aefcd028d708b3b9596d427e293ffc2f260452fa62f08ebe9a8ed13d22e24"
    },
    "resolution": "Repeated after the tracker stopped recording calls that cannot start a job. Attempt 3 had passed."
  },
  {
    "id": "late-results",
    "attempt": 4,
    "revision": "7b8d4583d9451bcbeaf3e0e171b4dd3060970784",
    "digest": "1c807124a501c8f798a7e60454fd845835648126efaad5529a86cb9dfb80cd69",
    "observed": "The stored row kept its outcome and first turn, and the stored card showed the failure and its text.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/omp-background-work/pr-6141-b/orchestrator-focused.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/omp-background-work/pr-6141-b/orchestrator-focused.txt": "028aefcd028d708b3b9596d427e293ffc2f260452fa62f08ebe9a8ed13d22e24"
    },
    "resolution": "Repeated after the tracker stopped recording calls that cannot start a job. Attempt 3 had passed."
  },
  {
    "id": "reset-fence",
    "attempt": 4,
    "revision": "7b8d4583d9451bcbeaf3e0e171b4dd3060970784",
    "digest": "1c807124a501c8f798a7e60454fd845835648126efaad5529a86cb9dfb80cd69",
    "observed": "The fence delivered unknown reports and final states.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/omp-background-work/pr-6141-b/reset-fence.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/omp-background-work/pr-6141-b/reset-fence.txt": "aca45e7e2fccfce4c41571acc76f5f862ebce0203829fc26652fd71a66cdc57f"
    },
    "resolution": "Repeated after the tracker stopped recording calls that cannot start a job. Attempt 3 had passed."
  },
  {
    "id": "client-state",
    "attempt": 4,
    "revision": "7b8d4583d9451bcbeaf3e0e171b4dd3060970784",
    "digest": "1c807124a501c8f798a7e60454fd845835648126efaad5529a86cb9dfb80cd69",
    "observed": "All 16 tests in the file passed.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/omp-background-work/pr-6141-b/client-state.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/omp-background-work/pr-6141-b/client-state.txt": "193a161049ffef18d153a6d22d31c059537dd702fb32196316de7d736b7ff295"
    },
    "resolution": "Repeated after the tracker stopped recording calls that cannot start a job. Attempt 3 had passed."
  },
  {
    "id": "tracker",
    "attempt": 5,
    "revision": "32b9e625e52966f04f1c48f46c4004779f0c0d9d",
    "digest": "f2c3c8b893fce48db548d2e93173f212eb901cfd7cc44afd0cc1e3f22f02cf83",
    "observed": "The complete ACP adapter package passed with the race detector.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/omp-background-work/pr-6141-c/tracker.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/omp-background-work/pr-6141-c/tracker.txt": "145fb3465906041f7cf81c6d05874d00170cfece7e190bebdd10672b4a537836"
    },
    "resolution": "Repeated after the reset fence was changed to keep one final state per job. Attempt 4 had passed."
  },
  {
    "id": "endings",
    "attempt": 5,
    "revision": "32b9e625e52966f04f1c48f46c4004779f0c0d9d",
    "digest": "f2c3c8b893fce48db548d2e93173f212eb901cfd7cc44afd0cc1e3f22f02cf83",
    "observed": "Every ending test and the existing cancellation tests passed with the race detector.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/omp-background-work/pr-6141-c/orchestrator-focused.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/omp-background-work/pr-6141-c/orchestrator-focused.txt": "bfbccf422553bc4de422ade4a8864c0c3b6377f54d1d22149aee90decbf1e997"
    },
    "resolution": "Repeated after the reset fence was changed to keep one final state per job. Attempt 4 had passed."
  },
  {
    "id": "late-results",
    "attempt": 5,
    "revision": "32b9e625e52966f04f1c48f46c4004779f0c0d9d",
    "digest": "f2c3c8b893fce48db548d2e93173f212eb901cfd7cc44afd0cc1e3f22f02cf83",
    "observed": "The stored row kept its outcome and first turn, and the stored card showed the failure and its text.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/omp-background-work/pr-6141-c/orchestrator-focused.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/omp-background-work/pr-6141-c/orchestrator-focused.txt": "bfbccf422553bc4de422ade4a8864c0c3b6377f54d1d22149aee90decbf1e997"
    },
    "resolution": "Repeated after the reset fence was changed to keep one final state per job. Attempt 4 had passed."
  },
  {
    "id": "reset-fence",
    "attempt": 5,
    "revision": "32b9e625e52966f04f1c48f46c4004779f0c0d9d",
    "digest": "f2c3c8b893fce48db548d2e93173f212eb901cfd7cc44afd0cc1e3f22f02cf83",
    "observed": "The fence delivered unknown reports and the newest final state of each job, with the race detector.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/omp-background-work/pr-6141-c/reset-fence.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/omp-background-work/pr-6141-c/reset-fence.txt": "c7ae04fd0fe89709c5bfd8a67244dba8f9b9581b96ca2ad187c1d7996f489c3b"
    },
    "resolution": "Repeated after the reset fence was changed to keep one final state per job. Attempt 4 had passed."
  },
  {
    "id": "client-state",
    "attempt": 5,
    "revision": "32b9e625e52966f04f1c48f46c4004779f0c0d9d",
    "digest": "f2c3c8b893fce48db548d2e93173f212eb901cfd7cc44afd0cc1e3f22f02cf83",
    "observed": "All 16 tests in the file passed.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/omp-background-work/pr-6141-c/client-state.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/omp-background-work/pr-6141-c/client-state.txt": "3e023242921da1b866d27ed38e0f4cd3e363926991fac5b559dfbfbc0c5b9b0c"
    },
    "resolution": "Repeated after the reset fence was changed to keep one final state per job. Attempt 4 had passed."
  },
  {
    "id": "tracker",
    "attempt": 6,
    "revision": "92f37382d50f6069fad6ccfee8203fe680d4bf90",
    "digest": "07985eaeba8b266c104562408deda96e3e50d8391d03dc5e11d717505f00151c",
    "observed": "The complete ACP adapter package passed with the race detector.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/omp-background-work/merge-b35c3f1/tracker.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/omp-background-work/merge-b35c3f1/tracker.txt": "08095305e75a4067f5b371a9e930af6d6aeeb2d1ad69dce51be07bc6b9610c6f"
    },
    "resolution": "Repeated after upstream main b35c3f156b was merged and the reset fence text was corrected. Attempt 5 had passed."
  },
  {
    "id": "endings",
    "attempt": 6,
    "revision": "92f37382d50f6069fad6ccfee8203fe680d4bf90",
    "digest": "07985eaeba8b266c104562408deda96e3e50d8391d03dc5e11d717505f00151c",
    "observed": "Every ending test and the existing cancellation tests passed with the race detector.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/omp-background-work/merge-b35c3f1/orchestrator-focused.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/omp-background-work/merge-b35c3f1/orchestrator-focused.txt": "caa746ed18161b78d27cac4eb094e59b6db839ced3041542672f75de02dcb544"
    },
    "resolution": "Repeated after upstream main b35c3f156b was merged and the reset fence text was corrected. Attempt 5 had passed."
  },
  {
    "id": "late-results",
    "attempt": 6,
    "revision": "92f37382d50f6069fad6ccfee8203fe680d4bf90",
    "digest": "07985eaeba8b266c104562408deda96e3e50d8391d03dc5e11d717505f00151c",
    "observed": "The stored row kept its outcome and first turn, and the stored card showed the failure and its text.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/omp-background-work/merge-b35c3f1/orchestrator-focused.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/omp-background-work/merge-b35c3f1/orchestrator-focused.txt": "caa746ed18161b78d27cac4eb094e59b6db839ced3041542672f75de02dcb544"
    },
    "resolution": "Repeated after upstream main b35c3f156b was merged and the reset fence text was corrected. Attempt 5 had passed."
  },
  {
    "id": "reset-fence",
    "attempt": 6,
    "revision": "92f37382d50f6069fad6ccfee8203fe680d4bf90",
    "digest": "07985eaeba8b266c104562408deda96e3e50d8391d03dc5e11d717505f00151c",
    "observed": "The fence delivered unknown reports and the newest final state of each job, with the race detector.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/omp-background-work/merge-b35c3f1/reset-fence.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/omp-background-work/merge-b35c3f1/reset-fence.txt": "4e0fee23d314e0fbd90f10083cc633abac07bcd8c6b1f1947235cfc5eec4cae2"
    },
    "resolution": "Repeated after upstream main b35c3f156b was merged and the reset fence text was corrected. Attempt 5 had passed."
  },
  {
    "id": "client-state",
    "attempt": 6,
    "revision": "92f37382d50f6069fad6ccfee8203fe680d4bf90",
    "digest": "07985eaeba8b266c104562408deda96e3e50d8391d03dc5e11d717505f00151c",
    "observed": "All 16 tests in the file passed.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/omp-background-work/merge-b35c3f1/client-state.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/omp-background-work/merge-b35c3f1/client-state.txt": "e39e2ecb0d91ea8fe971a451f3a39fcd11f233440cedc8b12705d5b676247cd3"
    },
    "resolution": "Repeated after upstream main b35c3f156b was merged and the reset fence text was corrected. Attempt 5 had passed."
  },
  {
    "id": "tracker",
    "attempt": 7,
    "revision": "209a2b1737cd9a657f143c40995277c12286e943",
    "digest": "48095d9693fba8362905ecb98405d79bd2a5195cbb8bee9bddf35cf486b64001",
    "observed": "One test of the package failed: TestShellSnapshotDurableStorage, a storage test that this branch does not change. All OMP tests passed.",
    "verdict": "fail",
    "evidence": [
      "~/.cache/kdev-control/runs/omp-background-work/final-209a2b1/tracker-failed.txt",
      "~/.cache/kdev-control/runs/omp-background-work/final-209a2b1/storage-repeat.txt",
      "~/.cache/kdev-control/runs/omp-background-work/final-209a2b1/storage-repeat-main.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/omp-background-work/final-209a2b1/tracker-failed.txt": "8bb9006844433db635aa1f074b21d337e79a0fa2c90ef7e24b5f35714b728d4f",
      "~/.cache/kdev-control/runs/omp-background-work/final-209a2b1/storage-repeat.txt": "65e03c2d52a07f56ae1edb8a6f26cc04fc2bf4f5c3958a7f281b18dea6e93621",
      "~/.cache/kdev-control/runs/omp-background-work/final-209a2b1/storage-repeat-main.txt": "606184d11dc3ab39d22d09b0d7bab61db74a89ff872f393119fab979baee9707"
    },
    "resolution": "Repeated on the final version after the review rounds and the merge of upstream main fce2bb6e31. Attempt 6 had passed."
  },
  {
    "id": "tracker",
    "attempt": 8,
    "revision": "209a2b1737cd9a657f143c40995277c12286e943",
    "digest": "48095d9693fba8362905ecb98405d79bd2a5195cbb8bee9bddf35cf486b64001",
    "observed": "The complete ACP adapter package passed with the race detector.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/omp-background-work/final-209a2b1/tracker.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/omp-background-work/final-209a2b1/tracker.txt": "44e3634e710e5dddddb058a5efcc22500344324f148d77ea0cb88b0bbddc8ef6"
    },
    "resolution": "Repeated without a change. Alone, the storage test failed in 6 of 8 runs here and in 4 of 6 runs on unmodified main fce2bb6e31, with the same two errors."
  },
  {
    "id": "endings",
    "attempt": 7,
    "revision": "209a2b1737cd9a657f143c40995277c12286e943",
    "digest": "48095d9693fba8362905ecb98405d79bd2a5195cbb8bee9bddf35cf486b64001",
    "observed": "Every ending test and the existing cancellation tests passed with the race detector.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/omp-background-work/final-209a2b1/orchestrator-focused.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/omp-background-work/final-209a2b1/orchestrator-focused.txt": "43ea2f2641061d77562e643d969470fc4c508ea05a8238163d40c8a16692256b"
    },
    "resolution": "Repeated on the final version after the review rounds and the merge of upstream main fce2bb6e31. Attempt 6 had passed."
  },
  {
    "id": "late-results",
    "attempt": 7,
    "revision": "209a2b1737cd9a657f143c40995277c12286e943",
    "digest": "48095d9693fba8362905ecb98405d79bd2a5195cbb8bee9bddf35cf486b64001",
    "observed": "The stored row kept its outcome and first turn, and the stored card showed the failure and its text.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/omp-background-work/final-209a2b1/orchestrator-focused.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/omp-background-work/final-209a2b1/orchestrator-focused.txt": "43ea2f2641061d77562e643d969470fc4c508ea05a8238163d40c8a16692256b"
    },
    "resolution": "Repeated on the final version after the review rounds and the merge of upstream main fce2bb6e31. Attempt 6 had passed."
  },
  {
    "id": "reset-fence",
    "attempt": 7,
    "revision": "209a2b1737cd9a657f143c40995277c12286e943",
    "digest": "48095d9693fba8362905ecb98405d79bd2a5195cbb8bee9bddf35cf486b64001",
    "observed": "A completed reset delivered unknown reports, the newest final state of each job, and reports that arrive as it completes. A failed reset kept what it had delivered before.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/omp-background-work/final-209a2b1/reset-fence.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/omp-background-work/final-209a2b1/reset-fence.txt": "d87f99ffc4e0b744a28bca4e07a93bb4bf4992aea468ebccb6ec12b10f75a67f"
    },
    "resolution": "Repeated on the final version after the review rounds and the merge of upstream main fce2bb6e31. Attempt 6 had passed."
  },
  {
    "id": "client-state",
    "attempt": 7,
    "revision": "209a2b1737cd9a657f143c40995277c12286e943",
    "digest": "48095d9693fba8362905ecb98405d79bd2a5195cbb8bee9bddf35cf486b64001",
    "observed": "All 16 tests in the file passed, including unknown to running and unknown to completed.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/omp-background-work/final-209a2b1/client-state.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/omp-background-work/final-209a2b1/client-state.txt": "0c29731f0a7286672438f16970b2429edcc3a8a190d0c2525c0de59e40e86848"
    },
    "resolution": "Repeated on the final version after the review rounds and the merge of upstream main fce2bb6e31. Attempt 6 had passed."
  },
  {
    "id": "tracker",
    "attempt": 9,
    "revision": "1c9099d6fa3c46a8a837e1cf702a02429b5f4aa6",
    "digest": "10218e47ef4133eed1b376b89ea81ef5ae02fa92f3dd1448b5707c1d207c451d",
    "observed": "The complete ACP adapter package passed with the race detector.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/omp-background-work/merge-328a380/tracker.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/omp-background-work/merge-328a380/tracker.txt": "d6bcaea598d65450c478c415aca0c7bdf03a0a93c7ee8da2518156b99d3f74f6"
    },
    "resolution": "Repeated after upstream main 328a38018f was merged and the limit for jobs that end between prompts was documented. Attempt 8 had passed."
  },
  {
    "id": "endings",
    "attempt": 8,
    "revision": "1c9099d6fa3c46a8a837e1cf702a02429b5f4aa6",
    "digest": "10218e47ef4133eed1b376b89ea81ef5ae02fa92f3dd1448b5707c1d207c451d",
    "observed": "Every ending test and the existing cancellation tests passed with the race detector.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/omp-background-work/merge-328a380/orchestrator-focused.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/omp-background-work/merge-328a380/orchestrator-focused.txt": "d9e40145d7a19f8348d6e88a2ee7b494e5bbaf25257c376901abc509c2fc7656"
    },
    "resolution": "Repeated after upstream main 328a38018f was merged and the limit for jobs that end between prompts was documented. Attempt 7 had passed."
  },
  {
    "id": "late-results",
    "attempt": 8,
    "revision": "1c9099d6fa3c46a8a837e1cf702a02429b5f4aa6",
    "digest": "10218e47ef4133eed1b376b89ea81ef5ae02fa92f3dd1448b5707c1d207c451d",
    "observed": "The stored row kept its outcome and first turn, and the stored card showed the failure and its text.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/omp-background-work/merge-328a380/orchestrator-focused.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/omp-background-work/merge-328a380/orchestrator-focused.txt": "d9e40145d7a19f8348d6e88a2ee7b494e5bbaf25257c376901abc509c2fc7656"
    },
    "resolution": "Repeated after upstream main 328a38018f was merged and the limit for jobs that end between prompts was documented. Attempt 7 had passed."
  },
  {
    "id": "reset-fence",
    "attempt": 8,
    "revision": "1c9099d6fa3c46a8a837e1cf702a02429b5f4aa6",
    "digest": "10218e47ef4133eed1b376b89ea81ef5ae02fa92f3dd1448b5707c1d207c451d",
    "observed": "A completed reset delivered unknown reports, the newest final state of each job, and reports that arrive as it completes. A failed reset kept what it had delivered before.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/omp-background-work/merge-328a380/reset-fence.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/omp-background-work/merge-328a380/reset-fence.txt": "314a49206af2aa22e6dd479e4d4e3b154a3068af7f6bf7119ecfb31b9ca010fd"
    },
    "resolution": "Repeated after upstream main 328a38018f was merged and the limit for jobs that end between prompts was documented. Attempt 7 had passed."
  },
  {
    "id": "client-state",
    "attempt": 8,
    "revision": "1c9099d6fa3c46a8a837e1cf702a02429b5f4aa6",
    "digest": "10218e47ef4133eed1b376b89ea81ef5ae02fa92f3dd1448b5707c1d207c451d",
    "observed": "All 16 tests in the file passed, including unknown to running and unknown to completed.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/omp-background-work/merge-328a380/client-state.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/omp-background-work/merge-328a380/client-state.txt": "f2159de97cfaa74f14f4b54e1d650b8192b4f5184f9f6b444cfc7d4a2464dc50"
    },
    "resolution": "Repeated after upstream main 328a38018f was merged and the limit for jobs that end between prompts was documented. Attempt 7 had passed."
  }
]
```
