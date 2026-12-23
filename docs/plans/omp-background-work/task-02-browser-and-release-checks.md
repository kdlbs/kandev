---
id: "02-browser-and-release-checks"
title: "Verify OMP jobs in the browser and with a real release"
specification_version: 1
status: pending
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
- Playwright tests for desktop and phone.
- OMP in the Background Work table of `docs/public/agents-and-profiles.md`,
  including the limits in the design.
- A recorded run with OMP 19.8.11, with secrets and host paths removed.

## Out of scope

- Changes to the tracker, unless a check finds a defect.

## Acceptance

- Both browser projects show the running and settled states of a bash job and a
  task job.
- The recorded frames agree with [protocol evidence](protocol-evidence.md), or
  that page and the tracker are corrected.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/cmd/mock-agent/main.go",
    "docs/public/agents-and-profiles.md"
  ],
  "scenarios": [
    {
      "id": "viewer",
      "ac": [
        "AC-AGENTS-BACKGROUND-WORK-012.1",
        "AC-AGENTS-BACKGROUND-WORK-012.2",
        "AC-AGENTS-BACKGROUND-WORK-012.4",
        "AC-AGENTS-BACKGROUND-WORK-012.7",
        "AC-AGENTS-BACKGROUND-WORK-012.8"
      ],
      "owner": "02-browser-and-release-checks",
      "setup": "mock agent that sends OMP frames for a bash job and a task job",
      "action": "open Background Work while the jobs run, after they finish, and after a reload",
      "expected": "one row per call with the correct title, command, state, and output",
      "check": "managed Playwright",
      "surfaces": [
        "desktop",
        "phone"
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

List the exact Playwright and recording commands when the fixture exists.

## Files likely touched

- `apps/backend/cmd/mock-agent/`
- `apps/web/e2e/tests/task/`
- `docs/public/agents-and-profiles.md`

## Dependencies

- [Task 01](task-01-omp-job-tracker.md)

## Risks

- The run needs a provider key and a disposable environment.
