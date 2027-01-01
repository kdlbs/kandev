---
id: "06-runtime-flags"
specification_version: 1
title: "Preserve configured Go limits during runtime packaging"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-CI-PERFORMANCE-012
acceptance_criteria:
  - AC-PLATFORM-CI-PERFORMANCE-012.6
system_design:
  - ../../specs/platform/system-design/verification-efficiency.md
---

# Task 06 — Preserve configured Go limits during runtime packaging

## Summary

The default packaging path respects -p=2, -trimpath and the configured -toolexec path, while explicit flags still reach the child.

## In scope

In runtime-bundle distinguish default Make verbosity from caller-provided GOFLAGS. Leave the Go environment file effective by default. Preserve command-line and environment flags including explicit empty values. Extend the existing recursive Make test with an isolated GOENV fixture and a recording Go stub. Check direct backend build and test behavior for parity.

## Out of scope

Changing shell profiles, installed wrappers, global GOENV, toolchains, artifacts or release publication.

## Acceptance

- The default packaging path respects -p=2, -trimpath and the configured -toolexec path, while explicit flags still reach the child.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "Makefile",
    "apps/backend/Makefile",
    "scripts/release/runtime-bundle.test.sh",
    "scripts/release/package-bundle.sh"
  ],
  "scenarios": [
    {
      "id": "bundle-environment",
      "ac": [
        "AC-PLATFORM-CI-PERFORMANCE-012.6"
      ],
      "owner": "06-runtime-flags",
      "setup": "In the release test use a temporary GOENV and existing fake packaging inputs.",
      "action": "Compare default, explicit environment, command-line and empty overrides at the child command.",
      "expected": "The default retains admission controls and prior verbosity. Overrides reach Go unchanged with existing version and binary targets.",
      "check": "Run runtime-bundle.test.sh and compare child observations with go env GOFLAGS. Do not execute a real release.",
      "surfaces": [],
      "cadence": "focused"
    }
  ]
}
```

## Verification

Run from the repository root with the plan prerequisites. Preserve before and after results and the exact changed identities.

```bash
set -eu
go env GOFLAGS
make -s -C apps/backend --eval='probe-go-flags: ; @go env GOFLAGS' probe-go-flags
bash scripts/release/runtime-bundle.test.sh
git diff --check
```

## Files likely touched

- `Makefile`
- `apps/backend/Makefile`
- `scripts/release/runtime-bundle.test.sh`
- `scripts/release/package-bundle.sh`

## Dependencies

None

## Risks

Exporting a fallback GOFLAGS masks the entire user configuration. A dry-run text match alone misses this.

## Parallelism

sequential

## Inputs

[Requirement 012](../../specs/platform/requirements/ci-performance.md) and [verification design](../../specs/platform/system-design/verification-efficiency.md). The scenario inputs include read-only controls.

## Results

Root runtime-bundle now forwards GOFLAGS only when caller-provided; backend Makefile uses ?= for verbosity default; recursive packaging test covers isolated GOENV and explicit overrides.

```json
[
  {
    "id": "bundle-environment",
    "attempt": 1,
    "revision": "working tree candidate at 2026-12-19 audit implementation",
    "digest": "009696b3caba85eeefcb4ca3d91f207d2bb1bb5d3d58c4d5fed0280f2a4ccde7",
    "observed": "go env GOFLAGS and direct backend probe both retain -trimpath -p=2 -toolexec=/usr/local/libexec/kandev-go-lock. runtime-bundle.test.sh passes and proves default child env has no GOFLAGS override, keeps configured GOENV flags/-v/version/fts5/binaries, and forwards environment/command-line overrides including explicit empty values.",
    "verdict": "pass",
    "evidence": [
      "docs/plans/verification-efficiency/evidence/task-06/bundle-environment.txt"
    ],
    "sha256": {
      "docs/plans/verification-efficiency/evidence/task-06/bundle-environment.txt": "c13fe594e141152d4eee8f643b0ee8c0d9d7aed3f742e0bd105e3554ed5b14d0"
    }
  }
]
```
