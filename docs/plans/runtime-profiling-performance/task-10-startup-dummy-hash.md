---
id: "10-startup-dummy-hash"
specification_version: 1
title: "Avoid the startup password hash"
status: in_progress
wave: 2
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-RUNTIME-PROFILING-002
acceptance_criteria:
  - AC-PLATFORM-RUNTIME-PROFILING-002.8
system_design:
  - ../../specs/platform/system-design/runtime-profiling-performance.md
---

# Task 10: Avoid the startup password hash

## Summary

Backend startup spends 64 MiB hashing a fixed string used only to equalize login timing.

## In scope

Replace the startup hash with a precomputed hash using the current Argon2 parameters, with a test that fails when the parameters drift.

## Out of scope

Changing password parameters, and lazy hashing that makes the first unknown-user login slower.

## Acceptance

Unknown-user and wrong-password logins still perform one equal-cost verification; startup no longer allocates the hash memory.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/auth/service.go",
    "apps/backend/internal/auth/password.go",
    "apps/backend/internal/auth/password_test.go",
    "apps/backend/internal/auth/password_runtime_perf_test.go",
    "apps/backend/internal/auth/service_test.go"
  ],
  "scenarios": [
    {
      "id": "10-startup-dummy-hash",
      "ac": [
        "AC-PLATFORM-RUNTIME-PROFILING-002.8"
      ],
      "owner": "10-startup-dummy-hash",
      "setup": "Unknown-user and wrong-password logins still perform one equal-cost verification; startup no longer allocates the hash memory.",
      "action": "Replace the startup hash with a precomputed hash using the current Argon2 parameters, with a test that fails when the parameters drift.",
      "expected": "Outputs match the baseline; target work improves with no slower foreground result.",
      "check": "(cd apps/backend && go test -trimpath -tags fts5 ./internal/auth -count=1)",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    }
  ]
}
```

## Verification

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/auth -count=1)
```

Add benchmarks under the `runtimeperf` build tag and follow
[measurement.md](measurement.md). Record baseline and candidate results.

## Files likely touched

- `apps/backend/internal/auth/service.go`
- `apps/backend/internal/auth/password.go`
- `apps/backend/internal/auth/password_test.go`
- `apps/backend/internal/auth/password_runtime_perf_test.go`
- `apps/backend/internal/auth/service_test.go`

## Dependencies

Local work can start now; completion requires measured proof, which this change does not provide.

## Risks

A parameter mismatch reintroduces a login timing difference.

## Parallelism

`sequential`

## Inputs

[Evidence](evidence.md),
[requirements](../../specs/platform/requirements/runtime-profiling-performance.md)
and [design](../../specs/platform/system-design/runtime-profiling-performance.md).

## Resume

```json
{
  "progress": "Replaced startup dummy derivation with a valid fixed Argon2id hash and added a parameter and verification regression test.",
  "files": "apps/backend/internal/auth/service.go, password.go, password_test.go and password_runtime_perf_test.go; this work order.",
  "evidence": "Focused login and full auth-package tests passed on the current dirty tree using a private Go cache. The first focused test failed to compile because the constant did not yet exist. Three preliminary single-operation macOS samples of the removed hash measured 16.9-24.9 ms and about 64 MiB allocated; selecting the precomputed value allocated zero in the same isolated benchmark. This is not a complete startup comparison.",
  "remaining": "Complete backend startup and foreground comparison, measured proof and final implementation verification remain outstanding.",
  "next": "Run complete startup and foreground measurements with the recorded baseline; do not mark done until proof passes."
}
```

## Results

Local functional checks: `go test -trimpath -tags fts5 ./internal/auth -count=1`
passed with `GOMAXPROCS=2` on the current dirty tree. This is not a performance
receipt and does not establish no foreground regression.

