---
id: "02-browser-and-release-checks"
title: "Verify OMP jobs in the browser and with a real release"
specification_version: 1
status: done
wave: 2
depends_on:
  - "01-omp-job-tracker"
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
  - AC-AGENTS-BACKGROUND-WORK-012.7
  - AC-AGENTS-BACKGROUND-WORK-012.8
system_design:
  - ../../specs/agents/system-design/background-work-omp.md
---

# Task 02: Verify OMP jobs in the browser and with a real release

## Summary

Prove the visible result on desktop and phone, document it, and compare the
synthetic frames with OMP 19.8.11 traffic.

## In scope

- A mock agent fixture that sends OMP job frames.
- Playwright tests for a bash job on desktop and phone, and for a task batch on
  desktop only.
- OMP in the Background Work provider list of `docs/public/agents-and-profiles.md`,
  including the limits in the design.
- A recorded run with OMP 19.8.11, with secrets and host paths removed.

## Out of scope

- Changes to the tracker, unless a check finds a defect.

## Acceptance

- Both browser projects show the running and settled states of a bash job.
- The desktop project shows one row for a task batch.
- The recorded frames agree with [protocol evidence](protocol-evidence.md), or
  that page and the tracker are corrected.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".changelog/pr-6141.json",
    "apps/backend/cmd/mock-agent/SCENARIOS.md",
    "apps/backend/cmd/mock-agent/handler.go",
    "apps/backend/cmd/mock-agent/omp_background_fixture.go",
    "apps/backend/cmd/mock-agent/omp_background_fixture_test.go",
    "apps/backend/internal/agent/registry/provider.go",
    "apps/backend/internal/agent/registry/provider_test.go",
    "apps/web/e2e/tests/task/background-work-process-end.helpers.ts",
    "apps/web/e2e/tests/task/mobile-omp-background-work.spec.ts",
    "apps/web/e2e/tests/task/omp-background-work.helpers.ts",
    "apps/web/e2e/tests/task/omp-background-work.spec.ts",
    "docs/plans/omp-background-work/protocol-evidence.md",
    "docs/public/agents-and-profiles.md"
  ],
  "scenarios": [
    {
      "id": "viewer",
      "ac": [
        "AC-AGENTS-BACKGROUND-WORK-012.1",
        "AC-AGENTS-BACKGROUND-WORK-012.4",
        "AC-AGENTS-BACKGROUND-WORK-012.7",
        "AC-AGENTS-BACKGROUND-WORK-012.8"
      ],
      "owner": "02-browser-and-release-checks",
      "setup": "mock agent that sends OMP frames for a bash job",
      "action": "open Background Work while the jobs run and after they finish, and on desktop after a reload",
      "expected": "one row per call with the correct title, command, state, and output",
      "check": "managed Playwright",
      "surfaces": [
        "desktop",
        "phone"
      ]
    },
    {
      "id": "task-batch",
      "ac": [
        "AC-AGENTS-BACKGROUND-WORK-012.2",
        "AC-AGENTS-BACKGROUND-WORK-012.4"
      ],
      "owner": "02-browser-and-release-checks",
      "setup": "mock agent that sends OMP frames for a task batch",
      "action": "open Background Work while the batch runs and after it finishes",
      "expected": "one subagent row for the batch, with the correct state",
      "check": "managed Playwright",
      "surfaces": [
        "desktop"
      ]
    },
    {
      "id": "real-omp",
      "ac": [
        "AC-AGENTS-BACKGROUND-WORK-012.1",
        "AC-AGENTS-BACKGROUND-WORK-012.3",
        "AC-AGENTS-BACKGROUND-WORK-012.4",
        "AC-AGENTS-BACKGROUND-WORK-012.5"
      ],
      "owner": "02-browser-and-release-checks",
      "setup": "OMP 19.8.11 with Kandev client capabilities and a command that outlasts the foreground window",
      "action": "finish one job in its prompt, and cancel the prompt of another",
      "expected": "the first row settles, the second becomes unknown and settles in a later prompt",
      "check": "recorded ACP frames and the Background Work rows",
      "surfaces": [
        "desktop"
      ]
    }
  ]
}
```

## Verification

Run from the repository root. The fixture and identity tests come first, then one
browser run for each project.

```bash
(cd apps/backend && go test -trimpath -count=1 ./cmd/mock-agent ./internal/agent/registry)
(cd apps/web && pnpm e2e:run --host --project chromium tests/task/omp-background-work.spec.ts --retries=0)
(cd apps/web && pnpm e2e:run --host --project mobile-chrome tests/task/mobile-omp-background-work.spec.ts --retries=0)
node scripts/validate-public-docs.mjs
```

The live run uses a separate recording script that is not part of this package.

## Files likely touched

- `apps/backend/cmd/mock-agent/`
- `apps/backend/internal/agent/registry/`
- `apps/web/e2e/tests/task/`
- `docs/public/agents-and-profiles.md`

## Dependencies

- [Task 01](task-01-omp-job-tracker.md)

## Risks

- The run needs a provider key and a disposable environment.

## Results

The browser tests passed on desktop and phone after the rebase onto `472190ae32`,
with retries off. The other Background Work specs passed too: 23 on desktop and
12 on phone. No browser test covers a cancelled prompt, a crash, a disconnect, or
a failed mixed task.

After the pull request opened, the browser tests were made stricter. They now
compare the exact command text and check that the queued message reaches the agent
after the wake. The registry test now also checks the real OMP agent and its
command. Attempt 2 covers these changes, with retries off. The captures did not
change.

Attempt 3 repeats the browser tests after the tracker stopped recording calls
that cannot start a job. The captures did not change.

Attempt 4 repeats the browser tests after the reset fence changed. The captures
did not change.

Upstream main `b35c3f156b` was then merged. It shows the job count as "Background
N" and opens a list above the message box instead of a drawer. The OMP tests
failed on the old chip text, so they now read its accessible name, and the phone
test closes the list. Attempt 5 passed with these changes, and the captures of the
job panel did not change. The other Background Work specs passed on the merge: 23
on desktop and 12 on phone.

After the review rounds, the browser tests were repeated on the final version. In
attempt 6, the desktop test of eval, failed and task jobs looked for the restored tab
while the page was still loading. It now waits as long as for any page load. Attempt 7
passed on desktop and phone, and the captures did not change. The other Background
Work specs passed again: 23 on desktop and 12 on phone.

Attempt 8 repeats the browser tests after upstream main `328a38018f` was merged. The
captures did not change. The other Background Work specs passed: 25 on desktop and 13
on phone, now with those for Claude background shells.

The live run used the real OMP 19.8.11 with `anthropic/claude-sonnet-5-5`, through
a disposable Kandev built from `871fd6fdee`. Each case ran once, with exact
instructions.

| Case | Shown in Background Work |
| --- | --- |
| Bash, success | Running, then Completed with output and the full command |
| Bash, exit code 3 | Running, then Failed with exit code 3, on desktop and phone |
| Eval | Running, then Completed with output |
| Task with one inline and one background child | One Subagent row, Running, then Completed, without output |
| Bash with a cancelled prompt | Running, Unknown, Running in the next prompt, then Completed |

All five final states stayed the same after a page reload. A queued message waited
for the turn to end. None of OMP's job summaries appeared as a user message.

99 of 100 checks passed. The failed check expected the cancelled job to be Running
just after the cancel. The script looked too late, so the live run has no evidence
for that moment. Rehearsals with a scripted model on the same commit show it.
The test browser stalled twice and was reloaded. The lists were already correct in
the screenshots taken before each reload. The cause of the stalls is not proven.

The live run does not cover:

- A result that arrives during a cancellation or a context reset
- A failed task call or a launch without a name
- Idle release, session recovery, or a backend restart
- The running list of the chat chip
- Other models or OMP versions

The bash case with a cancelled prompt was then repeated on the merge commit
`1c9099d6fa`, with the same OMP release and a real model. All 28 checks passed. Times
are in seconds from OMP's first message.

| Time | Event |
| --- | --- |
| 64.9 | The job moved to the background and showed Running, on desktop and phone |
| 68.4 | The prompt was cancelled. About one second later, the row was still Running |
| 78.3 | Unknown |
| 80.6 | Running again, in the next prompt |
| 86.2 | Completed with its output and full command, on desktop and phone |

A reload changed nothing. The launch card was stored as complete before the cancel
and did not change. This run gives the evidence that the first one lacked.

The other four cases did not run live on this commit. The messages recorded from them
were replayed through the final adapter code, with the same events. The repeat also
does not cover a card that is open when its prompt is cancelled. Only the scripted
runs in [protocol evidence](protocol-evidence.md) do.

```json
[
  {
    "id": "viewer",
    "attempt": 1,
    "revision": "9c05a18fff2fd450a3c4e314a31e41215a4b2bec",
    "digest": "a9dbc122ce898cb7f10cb273969ba063117cb3a66446816a4a106b4a4f4deec3",
    "observed": "Desktop and phone showed one row for the bash job, running and then completed, with its full command and output and no controls. A message sent meanwhile stayed queued until the turn ended. On desktop, a failed bash job and an eval job kept their rows, outcomes, and output after a reload.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/omp-background-work/release/browser-omp-desktop.txt",
      "~/.cache/kdev-control/runs/omp-background-work/release/browser-omp-phone.txt",
      "~/.cache/kdev-control/runs/omp-background-work/release/shots/omp-background-work--omp-job-running.png",
      "~/.cache/kdev-control/runs/omp-background-work/release/shots/mobile-omp-background-work--omp-job-running.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/omp-background-work/release/browser-omp-desktop.txt": "ee547293971d002532f8efd31f665367c934ba8d9762dfe0343b9630f34d59f5",
      "~/.cache/kdev-control/runs/omp-background-work/release/browser-omp-phone.txt": "c3a32c982e2616b36d693d59e45526bc62b038c67ec152e2d06107489f398a9d",
      "~/.cache/kdev-control/runs/omp-background-work/release/shots/omp-background-work--omp-job-running.png": "2bd013f4d1fc6ec349825f63cac4485b2f42d641c3344c6835c2de0c00744ea8",
      "~/.cache/kdev-control/runs/omp-background-work/release/shots/mobile-omp-background-work--omp-job-running.png": "51f39c304b3a179e2f317a3dc994e36ed90755298e905ee443e26bebc4477687",
      "~/.cache/kdev-control/runs/omp-background-work/release/shots/omp-background-work--omp-job-finished.png": "b3fb193d1b0d2a00a8dda17be48ab7b78e227d544eb4a39d3d508f3c81cce3d9",
      "~/.cache/kdev-control/runs/omp-background-work/release/shots/mobile-omp-background-work--omp-job-finished.png": "b16341b99c5b44a28ba97664479a1bde03bf6ce1b006d4b19b274c780a73cbfc"
    },
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/omp-background-work/release/shots/omp-background-work--omp-job-finished.png",
        "simplicity_verdict": "pass",
        "simplicity": "The job opens in the existing detail view, with the command and result in one place",
        "visual_verdict": "pass",
        "visual": "State, command, and output are readable without clipping"
      },
      "phone": {
        "capture": "~/.cache/kdev-control/runs/omp-background-work/release/shots/mobile-omp-background-work--omp-job-finished.png",
        "simplicity_verdict": "pass",
        "simplicity": "The existing drawer shows the job with one tap from the chip or the list",
        "visual_verdict": "pass",
        "visual": "The title, command, and output fit the width without horizontal scrolling"
      }
    }
  },
  {
    "id": "task-batch",
    "attempt": 1,
    "revision": "9c05a18fff2fd450a3c4e314a31e41215a4b2bec",
    "digest": "a9dbc122ce898cb7f10cb273969ba063117cb3a66446816a4a106b4a4f4deec3",
    "observed": "A batch of two agents showed one Subagent row, running and then completed. The row and outcome stayed after a reload.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/omp-background-work/release/browser-omp-desktop.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/omp-background-work/release/browser-omp-desktop.txt": "ee547293971d002532f8efd31f665367c934ba8d9762dfe0343b9630f34d59f5",
      "~/.cache/kdev-control/runs/omp-background-work/release/shots/omp-background-work--omp-job-kinds.png": "3cf07d5aa3b68c395604467521e040b03788710f1b370ef73d1ac7462ac3c4ef"
    },
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/omp-background-work/release/shots/omp-background-work--omp-job-kinds.png",
        "simplicity_verdict": "pass",
        "simplicity": "One row represents the whole call beside the other jobs",
        "visual_verdict": "pass",
        "visual": "Titles, kinds, and states align and do not overlap"
      }
    }
  },
  {
    "id": "viewer",
    "attempt": 2,
    "revision": "9639d3f3ff9a49eb8d4784f855d4dd92e1a85f05",
    "digest": "755696c28443694dfea54061e4d67f25d9a8c68ba886d6219a7b6bfb5957a177",
    "observed": "Desktop and phone showed one row for the bash job, running and then completed, with its exact two-line command and its output and no controls. The agent received the queued message only after it sent the wake. On desktop, a failed bash job and an eval job kept their rows, outcomes, and output after a reload.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/omp-background-work/pr-6141/browser-omp-desktop.txt",
      "~/.cache/kdev-control/runs/omp-background-work/pr-6141/browser-omp-phone.txt",
      "~/.cache/kdev-control/runs/omp-background-work/pr-6141/shots/omp-background-work--omp-job-running.png",
      "~/.cache/kdev-control/runs/omp-background-work/pr-6141/shots/mobile-omp-background-work--omp-job-running.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/omp-background-work/pr-6141/browser-omp-desktop.txt": "c5935fe0ee26d4ccc4b1fdf0113977412be5297eca0aed9bd392a02192baeb63",
      "~/.cache/kdev-control/runs/omp-background-work/pr-6141/browser-omp-phone.txt": "c4d52943579d4b92bd457a9742c1c900d7a2df9414e9f4575c70af1a2005a034",
      "~/.cache/kdev-control/runs/omp-background-work/pr-6141/shots/omp-background-work--omp-job-running.png": "2bd013f4d1fc6ec349825f63cac4485b2f42d641c3344c6835c2de0c00744ea8",
      "~/.cache/kdev-control/runs/omp-background-work/pr-6141/shots/mobile-omp-background-work--omp-job-running.png": "51f39c304b3a179e2f317a3dc994e36ed90755298e905ee443e26bebc4477687",
      "~/.cache/kdev-control/runs/omp-background-work/pr-6141/shots/omp-background-work--omp-job-finished.png": "b3fb193d1b0d2a00a8dda17be48ab7b78e227d544eb4a39d3d508f3c81cce3d9",
      "~/.cache/kdev-control/runs/omp-background-work/pr-6141/shots/mobile-omp-background-work--omp-job-finished.png": "b16341b99c5b44a28ba97664479a1bde03bf6ce1b006d4b19b274c780a73cbfc"
    },
    "resolution": "Repeated after the wording of AC-AGENTS-BACKGROUND-WORK-012.4 was corrected and the OMP test assertions were made stricter. Attempt 1 had passed.",
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/omp-background-work/pr-6141/shots/omp-background-work--omp-job-finished.png",
        "simplicity_verdict": "pass",
        "simplicity": "The job opens in the existing detail view, with the command and result in one place",
        "visual_verdict": "pass",
        "visual": "State, command, and output are readable without clipping"
      },
      "phone": {
        "capture": "~/.cache/kdev-control/runs/omp-background-work/pr-6141/shots/mobile-omp-background-work--omp-job-finished.png",
        "simplicity_verdict": "pass",
        "simplicity": "The existing drawer shows the job with one tap from the chip or the list",
        "visual_verdict": "pass",
        "visual": "The title, command, and output fit the width without horizontal scrolling"
      }
    }
  },
  {
    "id": "task-batch",
    "attempt": 2,
    "revision": "9639d3f3ff9a49eb8d4784f855d4dd92e1a85f05",
    "digest": "755696c28443694dfea54061e4d67f25d9a8c68ba886d6219a7b6bfb5957a177",
    "observed": "A batch of two agents showed one Subagent row, running and then completed. The row and outcome stayed after a reload.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/omp-background-work/pr-6141/browser-omp-desktop.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/omp-background-work/pr-6141/browser-omp-desktop.txt": "c5935fe0ee26d4ccc4b1fdf0113977412be5297eca0aed9bd392a02192baeb63",
      "~/.cache/kdev-control/runs/omp-background-work/pr-6141/shots/omp-background-work--omp-job-kinds.png": "3cf07d5aa3b68c395604467521e040b03788710f1b370ef73d1ac7462ac3c4ef"
    },
    "resolution": "Repeated after the wording of AC-AGENTS-BACKGROUND-WORK-012.4 was corrected and the OMP test assertions were made stricter. Attempt 1 had passed.",
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/omp-background-work/pr-6141/shots/omp-background-work--omp-job-kinds.png",
        "simplicity_verdict": "pass",
        "simplicity": "One row represents the whole call beside the other jobs",
        "visual_verdict": "pass",
        "visual": "Titles, kinds, and states align and do not overlap"
      }
    }
  },
  {
    "id": "viewer",
    "attempt": 3,
    "revision": "7b8d4583d9451bcbeaf3e0e171b4dd3060970784",
    "digest": "bd7cbfed7f224adad21850d0b2684eb6f6db3a1cec6ea393dcbe791f7a004805",
    "observed": "Desktop and phone showed one row for the bash job, running and then completed, with its exact two-line command and its output and no controls. The agent received the queued message only after it sent the wake. On desktop, a failed bash job and an eval job kept their rows, outcomes, and output after a reload.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/omp-background-work/pr-6141-b/browser-omp-desktop.txt",
      "~/.cache/kdev-control/runs/omp-background-work/pr-6141-b/browser-omp-phone.txt",
      "~/.cache/kdev-control/runs/omp-background-work/pr-6141-b/shots/omp-background-work--omp-job-running.png",
      "~/.cache/kdev-control/runs/omp-background-work/pr-6141-b/shots/mobile-omp-background-work--omp-job-running.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/omp-background-work/pr-6141-b/browser-omp-desktop.txt": "0d95d2c6d530c0111378dd06efddc38c5fed068a014b47abe6f870051bf970b0",
      "~/.cache/kdev-control/runs/omp-background-work/pr-6141-b/browser-omp-phone.txt": "584c42bfff869cec85217d409062b60b5a8250bdfba3e2d254c1c67dbb4fcaa0",
      "~/.cache/kdev-control/runs/omp-background-work/pr-6141-b/shots/omp-background-work--omp-job-running.png": "2bd013f4d1fc6ec349825f63cac4485b2f42d641c3344c6835c2de0c00744ea8",
      "~/.cache/kdev-control/runs/omp-background-work/pr-6141-b/shots/mobile-omp-background-work--omp-job-running.png": "51f39c304b3a179e2f317a3dc994e36ed90755298e905ee443e26bebc4477687",
      "~/.cache/kdev-control/runs/omp-background-work/pr-6141-b/shots/omp-background-work--omp-job-finished.png": "b3fb193d1b0d2a00a8dda17be48ab7b78e227d544eb4a39d3d508f3c81cce3d9",
      "~/.cache/kdev-control/runs/omp-background-work/pr-6141-b/shots/mobile-omp-background-work--omp-job-finished.png": "b16341b99c5b44a28ba97664479a1bde03bf6ce1b006d4b19b274c780a73cbfc"
    },
    "resolution": "Repeated after the tracker stopped recording calls that cannot start a job. Attempt 2 had passed.",
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/omp-background-work/pr-6141-b/shots/omp-background-work--omp-job-finished.png",
        "simplicity_verdict": "pass",
        "simplicity": "The job opens in the existing detail view, with the command and result in one place",
        "visual_verdict": "pass",
        "visual": "State, command, and output are readable without clipping"
      },
      "phone": {
        "capture": "~/.cache/kdev-control/runs/omp-background-work/pr-6141-b/shots/mobile-omp-background-work--omp-job-finished.png",
        "simplicity_verdict": "pass",
        "simplicity": "The existing drawer shows the job with one tap from the chip or the list",
        "visual_verdict": "pass",
        "visual": "The title, command, and output fit the width without horizontal scrolling"
      }
    }
  },
  {
    "id": "task-batch",
    "attempt": 3,
    "revision": "7b8d4583d9451bcbeaf3e0e171b4dd3060970784",
    "digest": "bd7cbfed7f224adad21850d0b2684eb6f6db3a1cec6ea393dcbe791f7a004805",
    "observed": "A batch of two agents showed one Subagent row, running and then completed. The row and outcome stayed after a reload.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/omp-background-work/pr-6141-b/browser-omp-desktop.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/omp-background-work/pr-6141-b/browser-omp-desktop.txt": "0d95d2c6d530c0111378dd06efddc38c5fed068a014b47abe6f870051bf970b0",
      "~/.cache/kdev-control/runs/omp-background-work/pr-6141-b/shots/omp-background-work--omp-job-kinds.png": "3cf07d5aa3b68c395604467521e040b03788710f1b370ef73d1ac7462ac3c4ef"
    },
    "resolution": "Repeated after the tracker stopped recording calls that cannot start a job. Attempt 2 had passed.",
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/omp-background-work/pr-6141-b/shots/omp-background-work--omp-job-kinds.png",
        "simplicity_verdict": "pass",
        "simplicity": "One row represents the whole call beside the other jobs",
        "visual_verdict": "pass",
        "visual": "Titles, kinds, and states align and do not overlap"
      }
    }
  },
  {
    "id": "viewer",
    "attempt": 4,
    "revision": "32b9e625e52966f04f1c48f46c4004779f0c0d9d",
    "digest": "6addcc574182fe2b0391785e8b66db01a703ddd52ac8398372ba0ffaaea0db34",
    "observed": "Desktop and phone showed one row for the bash job, running and then completed, with its exact two-line command and its output and no controls. The agent received the queued message only after it sent the wake. On desktop, a failed bash job and an eval job kept their rows, outcomes, and output after a reload.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/omp-background-work/pr-6141-c/browser-omp-desktop.txt",
      "~/.cache/kdev-control/runs/omp-background-work/pr-6141-c/browser-omp-phone.txt",
      "~/.cache/kdev-control/runs/omp-background-work/pr-6141-c/shots/omp-background-work--omp-job-running.png",
      "~/.cache/kdev-control/runs/omp-background-work/pr-6141-c/shots/mobile-omp-background-work--omp-job-running.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/omp-background-work/pr-6141-c/browser-omp-desktop.txt": "bc3956541d6f20bd337c2f71377d47352443f5fe1be6a658811dc9e0b858d58e",
      "~/.cache/kdev-control/runs/omp-background-work/pr-6141-c/browser-omp-phone.txt": "1a024ee89eb25df562de90e89d8838c1bcbc9246389092e658fc7e36e684e7bc",
      "~/.cache/kdev-control/runs/omp-background-work/pr-6141-c/shots/omp-background-work--omp-job-running.png": "2bd013f4d1fc6ec349825f63cac4485b2f42d641c3344c6835c2de0c00744ea8",
      "~/.cache/kdev-control/runs/omp-background-work/pr-6141-c/shots/mobile-omp-background-work--omp-job-running.png": "51f39c304b3a179e2f317a3dc994e36ed90755298e905ee443e26bebc4477687",
      "~/.cache/kdev-control/runs/omp-background-work/pr-6141-c/shots/omp-background-work--omp-job-finished.png": "b3fb193d1b0d2a00a8dda17be48ab7b78e227d544eb4a39d3d508f3c81cce3d9",
      "~/.cache/kdev-control/runs/omp-background-work/pr-6141-c/shots/mobile-omp-background-work--omp-job-finished.png": "b16341b99c5b44a28ba97664479a1bde03bf6ce1b006d4b19b274c780a73cbfc"
    },
    "resolution": "Repeated after the reset fence was changed to keep one final state per job. Attempt 3 had passed.",
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/omp-background-work/pr-6141-c/shots/omp-background-work--omp-job-finished.png",
        "simplicity_verdict": "pass",
        "simplicity": "The job opens in the existing detail view, with the command and result in one place",
        "visual_verdict": "pass",
        "visual": "State, command, and output are readable without clipping"
      },
      "phone": {
        "capture": "~/.cache/kdev-control/runs/omp-background-work/pr-6141-c/shots/mobile-omp-background-work--omp-job-finished.png",
        "simplicity_verdict": "pass",
        "simplicity": "The existing drawer shows the job with one tap from the chip or the list",
        "visual_verdict": "pass",
        "visual": "The title, command, and output fit the width without horizontal scrolling"
      }
    }
  },
  {
    "id": "task-batch",
    "attempt": 4,
    "revision": "32b9e625e52966f04f1c48f46c4004779f0c0d9d",
    "digest": "6addcc574182fe2b0391785e8b66db01a703ddd52ac8398372ba0ffaaea0db34",
    "observed": "A batch of two agents showed one Subagent row, running and then completed. The row and outcome stayed after a reload.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/omp-background-work/pr-6141-c/browser-omp-desktop.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/omp-background-work/pr-6141-c/browser-omp-desktop.txt": "bc3956541d6f20bd337c2f71377d47352443f5fe1be6a658811dc9e0b858d58e",
      "~/.cache/kdev-control/runs/omp-background-work/pr-6141-c/shots/omp-background-work--omp-job-kinds.png": "3cf07d5aa3b68c395604467521e040b03788710f1b370ef73d1ac7462ac3c4ef"
    },
    "resolution": "Repeated after the reset fence was changed to keep one final state per job. Attempt 3 had passed.",
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/omp-background-work/pr-6141-c/shots/omp-background-work--omp-job-kinds.png",
        "simplicity_verdict": "pass",
        "simplicity": "One row represents the whole call beside the other jobs",
        "visual_verdict": "pass",
        "visual": "Titles, kinds, and states align and do not overlap"
      }
    }
  },
  {
    "id": "viewer",
    "attempt": 5,
    "revision": "92f37382d50f6069fad6ccfee8203fe680d4bf90",
    "digest": "f43efc54827a9cb04d5353ec09b8d1095740a03fa34bc7a59c3f6eb9e36fc6b5",
    "observed": "Desktop and phone showed one row for the bash job, running and then completed, with its exact two-line command and its output and no controls. The agent received the queued message only after it sent the wake. On desktop, a failed bash job and an eval job kept their rows, outcomes, and output after a reload.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/omp-background-work/merge-b35c3f1/browser-omp-desktop.txt",
      "~/.cache/kdev-control/runs/omp-background-work/merge-b35c3f1/browser-omp-phone.txt",
      "~/.cache/kdev-control/runs/omp-background-work/merge-b35c3f1/shots/omp-background-work--omp-job-running.png",
      "~/.cache/kdev-control/runs/omp-background-work/merge-b35c3f1/shots/mobile-omp-background-work--omp-job-running.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/omp-background-work/merge-b35c3f1/browser-omp-desktop.txt": "6525ea791ffe00a07f43a4d3eab8219b64f06126d8119641f8cf3ba52e1bd72c",
      "~/.cache/kdev-control/runs/omp-background-work/merge-b35c3f1/browser-omp-phone.txt": "acc26ee6b03fec6480bfe8c62a3d59368ce3041c9558880713f12e25bba1939d",
      "~/.cache/kdev-control/runs/omp-background-work/merge-b35c3f1/shots/omp-background-work--omp-job-running.png": "2bd013f4d1fc6ec349825f63cac4485b2f42d641c3344c6835c2de0c00744ea8",
      "~/.cache/kdev-control/runs/omp-background-work/merge-b35c3f1/shots/mobile-omp-background-work--omp-job-running.png": "51f39c304b3a179e2f317a3dc994e36ed90755298e905ee443e26bebc4477687",
      "~/.cache/kdev-control/runs/omp-background-work/merge-b35c3f1/shots/omp-background-work--omp-job-finished.png": "b3fb193d1b0d2a00a8dda17be48ab7b78e227d544eb4a39d3d508f3c81cce3d9",
      "~/.cache/kdev-control/runs/omp-background-work/merge-b35c3f1/shots/mobile-omp-background-work--omp-job-finished.png": "b16341b99c5b44a28ba97664479a1bde03bf6ce1b006d4b19b274c780a73cbfc"
    },
    "resolution": "Repeated after upstream main b35c3f156b was merged and the reset fence text was corrected. Attempt 4 had passed.",
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/omp-background-work/merge-b35c3f1/shots/omp-background-work--omp-job-finished.png",
        "simplicity_verdict": "pass",
        "simplicity": "The job opens in the existing detail view, with the command and result in one place",
        "visual_verdict": "pass",
        "visual": "State, command, and output are readable without clipping"
      },
      "phone": {
        "capture": "~/.cache/kdev-control/runs/omp-background-work/merge-b35c3f1/shots/mobile-omp-background-work--omp-job-finished.png",
        "simplicity_verdict": "pass",
        "simplicity": "The job opens in the existing full-height view, from the running list or the overview",
        "visual_verdict": "pass",
        "visual": "The title, command, and output fit the width without horizontal scrolling"
      }
    }
  },
  {
    "id": "task-batch",
    "attempt": 5,
    "revision": "92f37382d50f6069fad6ccfee8203fe680d4bf90",
    "digest": "f43efc54827a9cb04d5353ec09b8d1095740a03fa34bc7a59c3f6eb9e36fc6b5",
    "observed": "A batch of two agents showed one Subagent row, running and then completed. The row and outcome stayed after a reload.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/omp-background-work/merge-b35c3f1/browser-omp-desktop.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/omp-background-work/merge-b35c3f1/browser-omp-desktop.txt": "6525ea791ffe00a07f43a4d3eab8219b64f06126d8119641f8cf3ba52e1bd72c",
      "~/.cache/kdev-control/runs/omp-background-work/merge-b35c3f1/shots/omp-background-work--omp-job-kinds.png": "3cf07d5aa3b68c395604467521e040b03788710f1b370ef73d1ac7462ac3c4ef"
    },
    "resolution": "Repeated after upstream main b35c3f156b was merged and the reset fence text was corrected. Attempt 4 had passed.",
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/omp-background-work/merge-b35c3f1/shots/omp-background-work--omp-job-kinds.png",
        "simplicity_verdict": "pass",
        "simplicity": "One row represents the whole call beside the other jobs",
        "visual_verdict": "pass",
        "visual": "Titles, kinds, and states align and do not overlap"
      }
    }
  },
  {
    "id": "real-omp",
    "attempt": 1,
    "revision": "871fd6fdeeea271227bcceeb1096fb428bbb9b31",
    "digest": "f43efc54827a9cb04d5353ec09b8d1095740a03fa34bc7a59c3f6eb9e36fc6b5",
    "observed": "With a real model, the first bash job completed in its own prompt. The job of the cancelled prompt became unknown, returned to running in the next prompt, and completed there. 99 of 100 checks passed. The failed check looked for the running state just after the cancel, but the script looked too late, so this moment has no live evidence.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/omp-background-work/live-871fd6f/report.txt",
      "~/.cache/kdev-control/runs/omp-background-work/live-871fd6f/timeline.txt",
      "~/.cache/kdev-control/runs/omp-background-work/live-871fd6f/raw.jsonl",
      "~/.cache/kdev-control/runs/omp-background-work/live-871fd6f/screenshots/cancel-unknown-list.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/omp-background-work/live-871fd6f/report.txt": "566d35bcc731e735f68579397e098de66b90d88b57739806773f53a7c1b6395a",
      "~/.cache/kdev-control/runs/omp-background-work/live-871fd6f/timeline.txt": "3b8ec0f3013b5be842dd748d9d332edf0d0ca0b3289be6dd96529cce12891a57",
      "~/.cache/kdev-control/runs/omp-background-work/live-871fd6f/raw.jsonl": "572f8c2c1f4fb0c435e06fe9559a92302a9c1a3b6bebf0bdb126c60b5c831c9b",
      "~/.cache/kdev-control/runs/omp-background-work/live-871fd6f/screenshots/cancel-unknown-list.png": "d0734dbfd3232de4d0828b0abf77e700f86cd726b7351e709c6a3a6ab7edd77d",
      "~/.cache/kdev-control/runs/omp-background-work/live-871fd6f/screenshots/cancel-settled-list.png": "c719714b9a904abd60c9405b0d17aeb60c94da485dc2904637a6d815150565bd"
    },
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/omp-background-work/live-871fd6f/screenshots/cancel-settled-list.png",
        "simplicity_verdict": "pass",
        "simplicity": "Each of the five calls has one row in the existing History list",
        "visual_verdict": "pass",
        "visual": "Titles, kinds, and states align, and long commands are shortened without overlap"
      }
    }
  },
  {
    "id": "viewer",
    "attempt": 6,
    "revision": "209a2b1737cd9a657f143c40995277c12286e943",
    "digest": "9df4d52de0bc4e934ae8635bfb47a304060435f1ac514ba3eb9813f673d9519e",
    "observed": "On desktop, the test of eval, failed and task jobs did not find the History tab within 5 seconds after a reload. The page was still loading. The bash job test passed.",
    "verdict": "fail",
    "evidence": [
      "~/.cache/kdev-control/runs/omp-background-work/final-209a2b1/browser-omp-desktop-failed.txt",
      "~/.cache/kdev-control/runs/omp-background-work/final-209a2b1/browser-omp-kinds-repeat.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/omp-background-work/final-209a2b1/browser-omp-desktop-failed.txt": "3a8f4b68d9e1fe5cb0e012bb58d66578f41d964a6d379338d913008160a531ae",
      "~/.cache/kdev-control/runs/omp-background-work/final-209a2b1/browser-omp-kinds-repeat.txt": "122765102239ba89800904e609afcd2e7349268e0110aadf1d4f3a9e52baaf66"
    },
    "resolution": "Repeated on the final version after the review rounds and the merge of upstream main fce2bb6e31. Attempt 5 had passed."
  },
  {
    "id": "task-batch",
    "attempt": 6,
    "revision": "209a2b1737cd9a657f143c40995277c12286e943",
    "digest": "9df4d52de0bc4e934ae8635bfb47a304060435f1ac514ba3eb9813f673d9519e",
    "observed": "On desktop, the test of eval, failed and task jobs did not find the History tab within 5 seconds after a reload. The page was still loading. The states before the reload were correct.",
    "verdict": "fail",
    "evidence": [
      "~/.cache/kdev-control/runs/omp-background-work/final-209a2b1/browser-omp-desktop-failed.txt",
      "~/.cache/kdev-control/runs/omp-background-work/final-209a2b1/browser-omp-kinds-repeat.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/omp-background-work/final-209a2b1/browser-omp-desktop-failed.txt": "3a8f4b68d9e1fe5cb0e012bb58d66578f41d964a6d379338d913008160a531ae",
      "~/.cache/kdev-control/runs/omp-background-work/final-209a2b1/browser-omp-kinds-repeat.txt": "122765102239ba89800904e609afcd2e7349268e0110aadf1d4f3a9e52baaf66"
    },
    "resolution": "Repeated on the final version after the review rounds and the merge of upstream main fce2bb6e31. Attempt 5 had passed."
  },
  {
    "id": "viewer",
    "attempt": 7,
    "revision": "2077fca03533bacd84cb0e0e0480aedf90a4b791",
    "digest": "87dd8624fba12a0c91d092189766e17da790b0557bf4006ae8e233fe5e4e5846",
    "observed": "Desktop and phone showed one row for the bash job, running and then completed, with its exact two-line command and its output and no controls. The agent received the queued message only after it sent the wake. On desktop, a failed bash job and an eval job kept their rows, outcomes, and output after a reload.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/omp-background-work/final-209a2b1/browser-omp-desktop.txt",
      "~/.cache/kdev-control/runs/omp-background-work/final-209a2b1/browser-omp-phone.txt",
      "~/.cache/kdev-control/runs/omp-background-work/final-209a2b1/browser-omp-kinds-repeat-fixed.txt",
      "~/.cache/kdev-control/runs/omp-background-work/final-209a2b1/shots/omp-background-work--omp-job-running.png",
      "~/.cache/kdev-control/runs/omp-background-work/final-209a2b1/shots/mobile-omp-background-work--omp-job-running.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/omp-background-work/final-209a2b1/browser-omp-desktop.txt": "5a187ea5b37a7854bd75c30e6f3f58b024fb5020056815cae63fb214eb61c7ba",
      "~/.cache/kdev-control/runs/omp-background-work/final-209a2b1/browser-omp-phone.txt": "2c0ff17545358f72fba55c528453ec714238b90ef80afaaf2af3825e5456edf0",
      "~/.cache/kdev-control/runs/omp-background-work/final-209a2b1/browser-omp-kinds-repeat-fixed.txt": "ee53b30b511c0dbfa22a5622a0d0f170e75660c00afdc0b62e8123b38cd278ea",
      "~/.cache/kdev-control/runs/omp-background-work/final-209a2b1/shots/omp-background-work--omp-job-running.png": "2bd013f4d1fc6ec349825f63cac4485b2f42d641c3344c6835c2de0c00744ea8",
      "~/.cache/kdev-control/runs/omp-background-work/final-209a2b1/shots/mobile-omp-background-work--omp-job-running.png": "51f39c304b3a179e2f317a3dc994e36ed90755298e905ee443e26bebc4477687",
      "~/.cache/kdev-control/runs/omp-background-work/final-209a2b1/shots/omp-background-work--omp-job-finished.png": "b3fb193d1b0d2a00a8dda17be48ab7b78e227d544eb4a39d3d508f3c81cce3d9",
      "~/.cache/kdev-control/runs/omp-background-work/final-209a2b1/shots/mobile-omp-background-work--omp-job-finished.png": "b16341b99c5b44a28ba97664479a1bde03bf6ce1b006d4b19b274c780a73cbfc"
    },
    "resolution": "Repeated after the first check behind the reload got the usual time for a page load. The tab had appeared 3 to 4 seconds after the reload in 8 of 8 timed runs, close to the default limit of 5 seconds. The fixed test then passed 6 of 6 repeats.",
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/omp-background-work/final-209a2b1/shots/omp-background-work--omp-job-finished.png",
        "simplicity_verdict": "pass",
        "simplicity": "The job opens in the existing detail view, with the command and result in one place",
        "visual_verdict": "pass",
        "visual": "State, command, and output are readable without clipping"
      },
      "phone": {
        "capture": "~/.cache/kdev-control/runs/omp-background-work/final-209a2b1/shots/mobile-omp-background-work--omp-job-finished.png",
        "simplicity_verdict": "pass",
        "simplicity": "The job opens in the existing full-height view, from the running list or the overview",
        "visual_verdict": "pass",
        "visual": "The title, command, and output fit the width without horizontal scrolling"
      }
    }
  },
  {
    "id": "task-batch",
    "attempt": 7,
    "revision": "2077fca03533bacd84cb0e0e0480aedf90a4b791",
    "digest": "87dd8624fba12a0c91d092189766e17da790b0557bf4006ae8e233fe5e4e5846",
    "observed": "A batch of two agents showed one Subagent row, running and then completed. The row and outcome stayed after a reload.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/omp-background-work/final-209a2b1/browser-omp-desktop.txt",
      "~/.cache/kdev-control/runs/omp-background-work/final-209a2b1/browser-omp-kinds-repeat-fixed.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/omp-background-work/final-209a2b1/browser-omp-desktop.txt": "5a187ea5b37a7854bd75c30e6f3f58b024fb5020056815cae63fb214eb61c7ba",
      "~/.cache/kdev-control/runs/omp-background-work/final-209a2b1/browser-omp-kinds-repeat-fixed.txt": "ee53b30b511c0dbfa22a5622a0d0f170e75660c00afdc0b62e8123b38cd278ea",
      "~/.cache/kdev-control/runs/omp-background-work/final-209a2b1/shots/omp-background-work--omp-job-kinds.png": "3cf07d5aa3b68c395604467521e040b03788710f1b370ef73d1ac7462ac3c4ef"
    },
    "resolution": "Repeated after the first check behind the reload got the usual time for a page load. The tab had appeared 3 to 4 seconds after the reload in 8 of 8 timed runs, close to the default limit of 5 seconds. The fixed test then passed 6 of 6 repeats.",
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/omp-background-work/final-209a2b1/shots/omp-background-work--omp-job-kinds.png",
        "simplicity_verdict": "pass",
        "simplicity": "One row represents the whole call beside the other jobs",
        "visual_verdict": "pass",
        "visual": "Titles, kinds, and states align and do not overlap"
      }
    }
  },
  {
    "id": "viewer",
    "attempt": 8,
    "revision": "1c9099d6fa3c46a8a837e1cf702a02429b5f4aa6",
    "digest": "b87ea3f6ca3ee3862ea4abb63bb4b6d347162760ffb199f505bbf27c1d803c17",
    "observed": "Desktop and phone showed one row for the bash job, running and then completed, with its exact two-line command and its output and no controls. The agent received the queued message only after it sent the wake. On desktop, a failed bash job and an eval job kept their rows, outcomes, and output after a reload.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/omp-background-work/merge-328a380/browser-omp-desktop.txt",
      "~/.cache/kdev-control/runs/omp-background-work/merge-328a380/browser-omp-phone.txt",
      "~/.cache/kdev-control/runs/omp-background-work/merge-328a380/shots/omp-background-work--omp-job-running.png",
      "~/.cache/kdev-control/runs/omp-background-work/merge-328a380/shots/mobile-omp-background-work--omp-job-running.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/omp-background-work/merge-328a380/browser-omp-desktop.txt": "62c70cda11848b14911f69523638dad81485ad798c20dafa650560a884c4fe38",
      "~/.cache/kdev-control/runs/omp-background-work/merge-328a380/browser-omp-phone.txt": "96340cec1ef398eb10b9e904a95332c70e98246c3b5b27ed7b6d994b395f7255",
      "~/.cache/kdev-control/runs/omp-background-work/merge-328a380/shots/omp-background-work--omp-job-running.png": "2bd013f4d1fc6ec349825f63cac4485b2f42d641c3344c6835c2de0c00744ea8",
      "~/.cache/kdev-control/runs/omp-background-work/merge-328a380/shots/mobile-omp-background-work--omp-job-running.png": "51f39c304b3a179e2f317a3dc994e36ed90755298e905ee443e26bebc4477687",
      "~/.cache/kdev-control/runs/omp-background-work/merge-328a380/shots/omp-background-work--omp-job-finished.png": "b3fb193d1b0d2a00a8dda17be48ab7b78e227d544eb4a39d3d508f3c81cce3d9",
      "~/.cache/kdev-control/runs/omp-background-work/merge-328a380/shots/mobile-omp-background-work--omp-job-finished.png": "b16341b99c5b44a28ba97664479a1bde03bf6ce1b006d4b19b274c780a73cbfc"
    },
    "resolution": "Repeated after upstream main 328a38018f was merged and the limit for jobs that end between prompts was documented. Attempt 7 had passed.",
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/omp-background-work/merge-328a380/shots/omp-background-work--omp-job-finished.png",
        "simplicity_verdict": "pass",
        "simplicity": "The job opens in the existing detail view, with the command and result in one place",
        "visual_verdict": "pass",
        "visual": "State, command, and output are readable without clipping"
      },
      "phone": {
        "capture": "~/.cache/kdev-control/runs/omp-background-work/merge-328a380/shots/mobile-omp-background-work--omp-job-finished.png",
        "simplicity_verdict": "pass",
        "simplicity": "The job opens in the existing full-height view, from the running list or the overview",
        "visual_verdict": "pass",
        "visual": "The title, command, and output fit the width without horizontal scrolling"
      }
    }
  },
  {
    "id": "task-batch",
    "attempt": 8,
    "revision": "1c9099d6fa3c46a8a837e1cf702a02429b5f4aa6",
    "digest": "b87ea3f6ca3ee3862ea4abb63bb4b6d347162760ffb199f505bbf27c1d803c17",
    "observed": "A batch of two agents showed one Subagent row, running and then completed. The row and outcome stayed after a reload.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/omp-background-work/merge-328a380/browser-omp-desktop.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/omp-background-work/merge-328a380/browser-omp-desktop.txt": "62c70cda11848b14911f69523638dad81485ad798c20dafa650560a884c4fe38",
      "~/.cache/kdev-control/runs/omp-background-work/merge-328a380/shots/omp-background-work--omp-job-kinds.png": "3cf07d5aa3b68c395604467521e040b03788710f1b370ef73d1ac7462ac3c4ef"
    },
    "resolution": "Repeated after upstream main 328a38018f was merged and the limit for jobs that end between prompts was documented. Attempt 7 had passed.",
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/omp-background-work/merge-328a380/shots/omp-background-work--omp-job-kinds.png",
        "simplicity_verdict": "pass",
        "simplicity": "One row represents the whole call beside the other jobs",
        "visual_verdict": "pass",
        "visual": "Titles, kinds, and states align and do not overlap"
      }
    }
  },
  {
    "id": "real-omp",
    "attempt": 2,
    "revision": "1c9099d6fa3c46a8a837e1cf702a02429b5f4aa6",
    "digest": "b87ea3f6ca3ee3862ea4abb63bb4b6d347162760ffb199f505bbf27c1d803c17",
    "observed": "With a real model, the job of the cancelled prompt was still running about one second after the cancel, became unknown after 10 seconds, returned to running in the next prompt, and completed there with its output. All 28 checks passed. The job that finishes in its own prompt was not repeated live. Its recorded messages from attempt 1 gave the same events in the final adapter code.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/omp-background-work/live-1c9099d/report.txt",
      "~/.cache/kdev-control/runs/omp-background-work/live-1c9099d/timeline.txt",
      "~/.cache/kdev-control/runs/omp-background-work/live-1c9099d/raw.jsonl",
      "~/.cache/kdev-control/runs/omp-background-work/live-1c9099d/screenshots/cancel-cancelled-list.png",
      "~/.cache/kdev-control/runs/omp-background-work/live-1c9099d/screenshots/cancel-unknown-list.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/omp-background-work/live-1c9099d/report.txt": "9a52f4933fadc53ca4b553978140b65bcefc78ee6d0d37bbe117526aed40d95b",
      "~/.cache/kdev-control/runs/omp-background-work/live-1c9099d/timeline.txt": "a364b395f7673299350419767a51af12f2c3b2b7c3c18f201f289c837db80b78",
      "~/.cache/kdev-control/runs/omp-background-work/live-1c9099d/raw.jsonl": "7515e52762722644521723e4d72cb7180a20d1b487d0bb6b77de8f2dc709ab52",
      "~/.cache/kdev-control/runs/omp-background-work/live-1c9099d/screenshots/cancel-cancelled-list.png": "27e165f83fc9909fa1762f4e797182e025ae60d66a3435b47aa642dc26916612",
      "~/.cache/kdev-control/runs/omp-background-work/live-1c9099d/screenshots/cancel-unknown-list.png": "4ffd24f1d46a915c2ee78d8e40581ee7111f7302697232287e41e47250421ac1",
      "~/.cache/kdev-control/runs/omp-background-work/live-1c9099d/screenshots/cancel-settled-detail.png": "6e73bd2a02f835bacd05083de6a4bd78dadca8e66e8feadc357f9818ee638c02",
      "~/.cache/kdev-control/runs/omp-background-work/live-1c9099d/screenshots/cancel-settled-phone-detail.png": "6b253a9fccc9507360ece2b0816343a5bcf8d05218a6d681fc4150a24cf368c4"
    },
    "resolution": "Repeated on the merge commit, because the review rounds had changed the cancel and grace period code. Attempt 1 had passed on 871fd6fdee, without evidence for the moment just after the cancel.",
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/omp-background-work/live-1c9099d/screenshots/cancel-settled-detail.png",
        "simplicity_verdict": "pass",
        "simplicity": "The finished job opens in the existing detail view, with its command and output in one place",
        "visual_verdict": "pass",
        "visual": "State, command, and output are readable, and the long command is shortened without overlap"
      }
    }
  }
]
```

## Resume

```json
{
  "progress": "Done. All scenarios of both work orders have passed on the merge commit 1c9099d6fa.",
  "files": "The mock agent fixture and identity, the OMP browser specs, and docs/public/agents-and-profiles.md",
  "evidence": "Attempts viewer 8, task-batch 8, and real-omp 2 in Results",
  "remaining": "None in this work order.",
  "next": "Publish the branch and handle the review of the pull request"
}
```
