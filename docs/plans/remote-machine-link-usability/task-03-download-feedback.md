---
id: "03-download-feedback"
specification_version: 1
title: "Download progress and clear failures"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-MACHINE-ENROLL-002
acceptance_criteria:
  - AC-EXECUTORS-MACHINE-ENROLL-002.1
  - AC-EXECUTORS-MACHINE-ENROLL-002.6
system_design:
  - ../../specs/executors/system-design/remote-machine-enrollment.md
---

# Task 03: Download progress and clear failures

## Summary

Make the bootstrap script say what it downloads, show progress in a terminal,
and stop with a useful message when Kandev cannot be reached.

## In scope

- The message, progress bar, timeouts, and failure text in `bootstrap.sh.tmpl`.

## Out of scope

- The command itself. If the first `curl` cannot reach Kandev, the script never
  arrives and cannot print anything.

## Acceptance

- The script stays POSIX `sh` and keeps its digest check and cleanup.

## Scenarios

```json
{
 "version": 1,
 "inputs": [
  "apps/backend/internal/remotemachines/bootstrap.sh.tmpl",
  "apps/backend/internal/remotemachines/bootstrap.go",
  "apps/backend/internal/remotemachines/bootstrap_test.go"
 ],
 "scenarios": [
  {
   "id": "download-feedback",
   "ac": [
    "AC-EXECUTORS-MACHINE-ENROLL-002.1",
    "AC-EXECUTORS-MACHINE-ENROLL-002.6"
   ],
   "owner": "03-download-feedback",
   "setup": "the rendered script with a stub curl",
   "action": "run it with stderr as a terminal and as a pipe",
   "expected": "both name the platform before the download; only the terminal run asks curl for a progress bar; the helper still runs after its digest check",
   "check": "TestBootstrapScriptVerifiesAndRunsHelper",
   "surfaces": []
  },
  {
   "id": "download-failure",
   "ac": [
    "AC-EXECUTORS-MACHINE-ENROLL-002.6"
   ],
   "owner": "03-download-feedback",
   "setup": "a stub curl that fails, and a check of its timeout arguments",
   "action": "run the script",
   "expected": "exit 1 with the Kandev address and what to do, no helper run, and no leftover directory",
   "check": "TestBootstrapScriptReportsFailedDownload",
   "surfaces": []
  }
 ]
}
```

## Verification

```bash
(cd apps/backend && go test ./internal/remotemachines -run Bootstrap -count=1)
```

## Files likely touched

- `apps/backend/internal/remotemachines/bootstrap.sh.tmpl`
- `apps/backend/internal/remotemachines/bootstrap.go`
- `apps/backend/internal/remotemachines/bootstrap_test.go`

## Dependencies

None.

## Risks

- macOS and older Linux curl versions must accept every option used.

## Parallelism

`parallel-safe`: no file is shared with Tasks 01, 02, or 04.

## Inputs

- Design: Bootstrap script.

## Results

```json
[
  {
    "id": "download-feedback",
    "attempt": 1,
    "revision": "d2691d88257275cb88a8463f6b7eab6f85b7e28d+dirty",
    "digest": "7f0f0909240ca8e82a9e44f046dbf3ef754f93013a7cae6b83e1a421d4e877e8",
    "command": "cd apps/backend && go test -trimpath -race ./internal/remotemachines/... ./cmd/agentctl -count=1 -v",
    "observed": "RED: no download message. GREEN: both runs name the platform and address first, and only the run with a terminal passes --progress-bar.",
    "evidence": [
      "~/.cache/kdev-control/runs/remote-machine-link-usability/go-remotemachines.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/remote-machine-link-usability/go-remotemachines.log": "eb2487bb357105288216b704be00d2e2059bea122cae4bd418007bb6623fe87d"
    },
    "verdict": "pass"
  },
  {
    "id": "download-failure",
    "attempt": 1,
    "revision": "d2691d88257275cb88a8463f6b7eab6f85b7e28d+dirty",
    "digest": "7f0f0909240ca8e82a9e44f046dbf3ef754f93013a7cae6b83e1a421d4e877e8",
    "command": "cd apps/backend && go test -trimpath -race ./internal/remotemachines/... ./cmd/agentctl -count=1 -v",
    "observed": "RED: only \"helper download failed\". GREEN: exit 1 with the Kandev address and what to do, no helper run, no leftover directory, and the timeout options are present.",
    "evidence": [
      "~/.cache/kdev-control/runs/remote-machine-link-usability/go-remotemachines.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/remote-machine-link-usability/go-remotemachines.log": "eb2487bb357105288216b704be00d2e2059bea122cae4bd418007bb6623fe87d"
    },
    "verdict": "pass"
  }
]
```
