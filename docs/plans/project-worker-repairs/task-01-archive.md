---
id: "01-archive"
specification_version: 1
title: "Protect hidden local edits"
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
  - AC-PROJECTS-WORKERS-001.5
---

# Task 01: Protect hidden local edits

## Summary

Edit the file, accept and retry cleanup. Block before archive, preserve bytes and show the reason.

## In scope

- AC-PROJECTS-WORKERS-001.5 `hidden-edit` — Published worker checkout with a tracked file marked assume-unchanged or skip-worktree. Edit the file, accept and retry cleanup. Block before archive, preserve bytes and show the reason.
- AC-PROJECTS-WORKERS-001.5 `clean-control` — Published owned checkout without concealed work. Accept a successful opted-in revision. Archive once and retain the handoff.

## Out of scope

General task archive policy, provider qualification and workflow changes.

## Acceptance

AC-PROJECTS-WORKERS-001.5 requires both cases below to pass.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/projects/archive.go",
    "apps/backend/internal/projects/archive_test.go"
  ],
  "scenarios": [
    {
      "id": "hidden-edit",
      "ac": [
        "AC-PROJECTS-WORKERS-001.5"
      ],
      "owner": "01-archive",
      "setup": "Published worker checkout with a tracked file marked assume-unchanged or skip-worktree",
      "action": "Edit the file, accept and retry cleanup",
      "expected": "Block before archive, preserve bytes and show the reason",
      "check": "(cd apps/backend && go test -trimpath -tags fts5 -count=1 ./internal/projects)",
      "surfaces": []
    },
    {
      "id": "clean-control",
      "ac": [
        "AC-PROJECTS-WORKERS-001.5"
      ],
      "owner": "01-archive",
      "setup": "Published owned checkout without concealed work",
      "action": "Accept a successful opted-in revision",
      "expected": "Archive once and retain the handoff",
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

- `apps/backend/internal/projects/archive.go`
- `apps/backend/internal/projects/archive_test.go`

## Dependencies

None.

## Risks

A clean status can conceal the only copy of a tracked edit.

## Parallelism

`parallel-safe`

## Inputs

[Requirements](../../specs/projects/requirements/worker-lifecycle.md) and [design](../../specs/projects/system-design/worker-lifecycle.md). Reproduce against fec35c1 before checking the correction.

## Results

Both concealed edits passed preflight at fec35c1. The original probes now block both flags and record zero archive callbacks. The full Projects Go suite and changed-file lint passed. The conservative guard also retains clean checkouts with these flags. No UI change in this order.

```json
[
  {
    "id": "hidden-edit",
    "attempt": 1,
    "revision": "fec35c1fa716e815ad70479c2eac17f3396fde21",
    "digest": "0f39c08aaec4acfd8fee7555caac19b6809a9ad30df71da7eeab4c069a92dc04",
    "observed": "Both index flags hid local edits from status. Acceptance reached archived with one archive callback.",
    "evidence": [
      "~/.cache/kdev-control/runs/projects-repair-5953/baseline-probes"
    ],
    "verdict": "fail",
    "sha256": {
      "~/.cache/kdev-control/runs/projects-repair-5953/baseline-probes": "c1de8ac84ab56dd0a3c93c50b27cbc4806c4d85943c29f543b896feb9ffa148b"
    }
  },
  {
    "id": "hidden-edit",
    "attempt": 2,
    "revision": "fec35c1fa716e815ad70479c2eac17f3396fde21",
    "digest": "711719a2cbc28e12241f7906f2b0da0972d0d726436c6c77036838c46b88e25a",
    "observed": "Both hidden edits blocked acceptance cleanup with zero archive calls. The original reviewer probe also reached archive_blocked.",
    "evidence": [
      "~/.cache/kdev-control/runs/projects-repair-5953/green",
      "~/.cache/kdev-control/runs/projects-repair-5953/projects"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/projects-repair-5953/green": "634a1aac299160778a848ad964dd82cced1c6951d945e660ab39c78c512e8b0f",
      "~/.cache/kdev-control/runs/projects-repair-5953/projects": "32ccdcd3481a60827d37e304621b415d29015497faea0943c3db19f13f065958"
    },
    "resolution": "Check the NUL-delimited Git index tags under the archive fence before trusting status."
  },
  {
    "id": "clean-control",
    "attempt": 1,
    "revision": "fec35c1fa716e815ad70479c2eac17f3396fde21",
    "digest": "711719a2cbc28e12241f7906f2b0da0972d0d726436c6c77036838c46b88e25a",
    "observed": "A published clean worker archived exactly once. Retry after removing ordinary untracked work also succeeded.",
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
