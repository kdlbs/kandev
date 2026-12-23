---
id: "02-browser-and-release-checks"
title: "Verify OMP jobs in the browser and with a real release"
specification_version: 1
status: in_progress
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
      "action": "open Background Work while the jobs run, after they finish, and after a reload",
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
