---
id: "02-choice"
specification_version: 1
title: "Preserve the worker archive choice"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PROJECTS-WORKERS-001
system_design:
  - ../../specs/projects/system-design/worker-lifecycle.md
acceptance_criteria:
  - AC-PROJECTS-WORKERS-001.4
---

# Task 02: Preserve the worker archive choice

## Summary

Read the project between task and review persistence. Creation response and reopened review both keep the selection.

## In scope

- AC-PROJECTS-WORKERS-001.4 `interleaved-read` — Worker creation with automatic archive selected. Read the project between task and review persistence. Creation response and reopened review both keep the selection.
- AC-PROJECTS-WORKERS-001.4 `default-off` — Worker creation without opt-in. Read the project twice. The worker stays opted out and reads do not initialize review state.

## Out of scope

General task archive policy, provider qualification and workflow changes.

## Acceptance

AC-PROJECTS-WORKERS-001.4 requires both cases below to pass.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/projects/workers.go",
    "apps/backend/internal/projects/review.go",
    "apps/backend/internal/projects/worker_store.go",
    "apps/backend/internal/projects/review_test.go"
  ],
  "scenarios": [
    {
      "id": "interleaved-read",
      "ac": [
        "AC-PROJECTS-WORKERS-001.4"
      ],
      "owner": "02-choice",
      "setup": "Worker creation with automatic archive selected",
      "action": "Read the project between task and review persistence",
      "expected": "Creation response and reopened review both keep the selection",
      "check": "(cd apps/backend && go test -trimpath -tags fts5 -count=1 ./internal/projects)",
      "surfaces": []
    },
    {
      "id": "default-off",
      "ac": [
        "AC-PROJECTS-WORKERS-001.4"
      ],
      "owner": "02-choice",
      "setup": "Worker creation without opt-in",
      "action": "Read the project twice",
      "expected": "The worker stays opted out and reads do not initialize review state",
      "check": "(cd apps/backend && go test -trimpath -tags fts5 -count=1 ./internal/projects)",
      "surfaces": []
    }
  ]
}
```

## Verification

Record the Go assertions and resulting state. This service boundary has no rendered surface.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -count=1 ./internal/projects)
```

## Files likely touched

- `apps/backend/internal/projects/workers.go`
- `apps/backend/internal/projects/review.go`
- `apps/backend/internal/projects/worker_store.go`
- `apps/backend/internal/projects/review_test.go`

## Dependencies

None.

## Risks

A lazy default row can win a race against explicit consent.

## Parallelism

`parallel-safe`

## Inputs

[Requirements](../../specs/projects/requirements/worker-lifecycle.md) and [design](../../specs/projects/system-design/worker-lifecycle.md). Reproduce against fec35c1 before checking the correction.

## Results

The original interleaving changed true to false. The repeated probe returned and stored true. The full Projects Go suite and changed-file lint passed. An optional race-detector build was cancelled while waiting on the shared compiler lock. No UI change in this order.

```json
[
  {
    "id": "interleaved-read",
    "attempt": 1,
    "revision": "fec35c1fa716e815ad70479c2eac17f3396fde21",
    "digest": "3f1f47f630eca4de86a33a21cdae2458bd9f410f561d5f1f9d9fd166843cbab8",
    "observed": "A project read between inserts persisted false for an opted-in worker.",
    "evidence": [
      "~/.cache/kdev-control/runs/projects-repair-5953/baseline-probes"
    ],
    "verdict": "fail",
    "sha256": {
      "~/.cache/kdev-control/runs/projects-repair-5953/baseline-probes": "c1de8ac84ab56dd0a3c93c50b27cbc4806c4d85943c29f543b896feb9ffa148b"
    }
  },
  {
    "id": "interleaved-read",
    "attempt": 2,
    "revision": "fec35c1fa716e815ad70479c2eac17f3396fde21",
    "digest": "789ed08e154fa9288c2ba209c3d1216b16f45dc855af7f1efa7e02cf822d8d94",
    "observed": "The GET wrote no row. Both worker creation and persisted review returned true.",
    "evidence": [
      "~/.cache/kdev-control/runs/projects-repair-5953/green",
      "~/.cache/kdev-control/runs/projects-repair-5953/projects"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/projects-repair-5953/green": "634a1aac299160778a848ad964dd82cced1c6951d945e660ab39c78c512e8b0f",
      "~/.cache/kdev-control/runs/projects-repair-5953/projects": "32ccdcd3481a60827d37e304621b415d29015497faea0943c3db19f13f065958"
    },
    "resolution": "Project reads use transient defaults until the creation path writes the review."
  },
  {
    "id": "default-off",
    "attempt": 1,
    "revision": "fec35c1fa716e815ad70479c2eac17f3396fde21",
    "digest": "789ed08e154fa9288c2ba209c3d1216b16f45dc855af7f1efa7e02cf822d8d94",
    "observed": "A worker created without opt-in stayed opted out on detail reload. The interleaving test independently checked that project reads do not write rows.",
    "evidence": [
      "~/.cache/kdev-control/runs/projects-repair-5953/projects"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/projects-repair-5953/projects": "32ccdcd3481a60827d37e304621b415d29015497faea0943c3db19f13f065958"
    }
  }
]
```
