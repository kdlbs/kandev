---
id: "02-link-endings"
specification_version: 1
title: "Chosen and reusable link endings"
status: done
wave: 2
depends_on: ["01-word-secret"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-MACHINE-ENROLL-001
acceptance_criteria:
  - AC-EXECUTORS-MACHINE-ENROLL-001.1
  - AC-EXECUTORS-MACHINE-ENROLL-001.5
  - AC-EXECUTORS-MACHINE-ENROLL-001.8
  - AC-EXECUTORS-MACHINE-ENROLL-001.9
system_design:
  - ../../specs/executors/system-design/remote-machine-enrollment.md
---

# Task 02: Chosen and reusable link endings

## Summary

Accept an optional ending when a link is created, keep endings unique among
active links, and make an ending available again when its link ends.

## In scope

- The optional `code` field, `validCode`, and the `remote_machines_invalid_code`
  and `remote_machines_code_in_use` errors.
- The `code_live` column, the partial unique index, and release on close and on
  reuse after expiry.
- Bootstrap and claim lookups that accept 3 to 32 characters and find live codes
  only.
- Retry of a generated code that collides.

## Out of scope

- Changing the ending of an existing link, and the form field (Task 04).

## Acceptance

- Two concurrent creations with one ending produce one link and one `409`, on
  SQLite and PostgreSQL.
- After reuse, the old link's secret is rejected and its machines are unchanged.

## Scenarios

```json
{
 "version": 1,
 "inputs": [
  "apps/backend/internal/remotemachines/codes.go",
  "apps/backend/internal/remotemachines/codes_test.go",
  "apps/backend/internal/remotemachines/store.go",
  "apps/backend/internal/remotemachines/service.go",
  "apps/backend/internal/remotemachines/claim.go",
  "apps/backend/internal/remotemachines/pairing_handlers.go",
  "apps/backend/internal/remotemachines/handlers.go",
  "apps/backend/internal/remotemachines/models.go",
  "apps/backend/internal/remotemachines/service_test.go",
  "apps/backend/internal/remotemachines/claim_test.go",
  "apps/backend/internal/remotemachines/race_test.go",
  "apps/backend/internal/remotemachines/endings_test.go",
  "apps/backend/internal/remotemachines/pairing_handlers_test.go",
  "apps/backend/internal/remotemachines/wire/claim.go"
 ],
 "scenarios": [
  {
   "id": "ending-shape",
   "ac": [
    "AC-EXECUTORS-MACHINE-ENROLL-001.1",
    "AC-EXECUTORS-MACHINE-ENROLL-001.8"
   ],
   "owner": "02-link-endings",
   "setup": "none",
   "action": "create links with blank, valid, uppercase, too short, too long, and badly dashed endings",
   "expected": "blank gives six characters; uppercase is lowered; bad shapes return 400 and create nothing",
   "check": "TestLinkEndingPolicy",
   "surfaces": []
  },
  {
   "id": "ending-serves-and-claims",
   "ac": [
    "AC-EXECUTORS-MACHINE-ENROLL-001.8"
   ],
   "owner": "02-link-endings",
   "setup": "a link with the ending lab-boxes",
   "action": "GET /m/lab-boxes and claim with that code",
   "expected": "the script names that link and the claim creates a pending machine",
   "check": "TestPairingEndpoints",
   "surfaces": []
  },
  {
   "id": "ending-conflict-race",
   "ac": [
    "AC-EXECUTORS-MACHINE-ENROLL-001.9"
   ],
   "owner": "02-link-endings",
   "setup": "no link with the ending",
   "action": "create two links with one ending at the same time",
   "expected": "one link and one code-in-use conflict on both databases",
   "check": "TestConcurrentCreatesWithOneEnding, TestPostgresConcurrentCreatesWithOneEnding",
   "surfaces": [],
   "risk": "high",
   "cadence": "early"
  },
  {
   "id": "ending-reuse",
   "ac": [
    "AC-EXECUTORS-MACHINE-ENROLL-001.5",
    "AC-EXECUTORS-MACHINE-ENROLL-001.9"
   ],
   "owner": "02-link-endings",
   "setup": "a closed link and an expired link, each with an approved machine",
   "action": "create a new link with each ending and claim with the old secret",
   "expected": "the new link is created, the old secret is rejected, and the old machines keep their link and state",
   "check": "TestEndedLinkReleasesItsEnding",
   "surfaces": []
  }
 ]
}
```

## Verification

```bash
(cd apps/backend && go test -race ./internal/remotemachines/... ./internal/backendapp -run 'Ending|Pairing|Claim|Concurrent|Postgres' -count=1)
(cd apps/backend && go test ./internal/persistence/... -count=1)
bash scripts/lint-go-changed $(git diff --name-only --diff-filter=d origin/main -- '*.go')
```

## Files likely touched

- `apps/backend/internal/remotemachines/codes.go`
- `apps/backend/internal/remotemachines/codes_test.go`
- `apps/backend/internal/remotemachines/store.go`
- `apps/backend/internal/remotemachines/service.go`
- `apps/backend/internal/remotemachines/claim.go`
- `apps/backend/internal/remotemachines/pairing_handlers.go`
- `apps/backend/internal/remotemachines/handlers.go`
- `apps/backend/internal/remotemachines/models.go`
- `apps/backend/internal/remotemachines/service_test.go`
- `apps/backend/internal/remotemachines/claim_test.go`
- `apps/backend/internal/remotemachines/race_test.go`
- `apps/backend/internal/remotemachines/endings_test.go`
- `apps/backend/internal/remotemachines/pairing_handlers_test.go`
- `apps/backend/internal/remotemachines/wire/claim.go`

## Dependencies

Task 01.

## Risks

- The PostgreSQL cases need a test database. Without one they skip, and the
  scenario is not proven.
- Every lookup by code must filter on live codes. A missed one can match an ended
  link.

## Parallelism

`sequential`

## Inputs

- Design: Codes and secrets, Creating a link, Claim, and Persistence.
- Test pattern: `race_test.go`.

## Results

```json
[
  {
    "id": "ending-shape",
    "attempt": 1,
    "revision": "d2691d88257275cb88a8463f6b7eab6f85b7e28d+dirty",
    "digest": "75b7a2aed8b4f2cae40e0e98a73a180ab334148199bafeac9fb164e1187be2d6",
    "command": "cd apps/backend && go test -trimpath -race ./internal/remotemachines/... ./cmd/agentctl -count=1 -v",
    "observed": "RED: every chosen ending was ignored. GREEN: blank gives six characters, uppercase is lowered, and nine bad shapes return 400 and create nothing.",
    "evidence": [
      "~/.cache/kdev-control/runs/remote-machine-link-usability/go-remotemachines.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/remote-machine-link-usability/go-remotemachines.log": "eb2487bb357105288216b704be00d2e2059bea122cae4bd418007bb6623fe87d"
    },
    "verdict": "pass"
  },
  {
    "id": "ending-serves-and-claims",
    "attempt": 1,
    "revision": "d2691d88257275cb88a8463f6b7eab6f85b7e28d+dirty",
    "digest": "75b7a2aed8b4f2cae40e0e98a73a180ab334148199bafeac9fb164e1187be2d6",
    "command": "cd apps/backend && go test -trimpath -race ./internal/remotemachines/... ./cmd/agentctl -count=1 -v",
    "observed": "GET /m/LAB-BOXES returns the script for lab-boxes, and a claim with that code creates a pending machine.",
    "evidence": [
      "~/.cache/kdev-control/runs/remote-machine-link-usability/go-remotemachines.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/remote-machine-link-usability/go-remotemachines.log": "eb2487bb357105288216b704be00d2e2059bea122cae4bd418007bb6623fe87d"
    },
    "verdict": "pass"
  },
  {
    "id": "ending-conflict-race",
    "attempt": 1,
    "revision": "d2691d88257275cb88a8463f6b7eab6f85b7e28d+dirty",
    "digest": "75b7a2aed8b4f2cae40e0e98a73a180ab334148199bafeac9fb164e1187be2d6",
    "command": "cd apps/backend && go test -trimpath -race ./internal/remotemachines/... ./cmd/agentctl -count=1 -v",
    "observed": "RED: eight concurrent creations made eight links. GREEN: one link and seven code-in-use conflicts in each of 20 rounds, on SQLite and PostgreSQL.",
    "evidence": [
      "~/.cache/kdev-control/runs/remote-machine-link-usability/go-remotemachines.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/remote-machine-link-usability/go-remotemachines.log": "eb2487bb357105288216b704be00d2e2059bea122cae4bd418007bb6623fe87d"
    },
    "verdict": "pass"
  },
  {
    "id": "ending-reuse",
    "attempt": 1,
    "revision": "d2691d88257275cb88a8463f6b7eab6f85b7e28d+dirty",
    "digest": "75b7a2aed8b4f2cae40e0e98a73a180ab334148199bafeac9fb164e1187be2d6",
    "command": "cd apps/backend && go test -trimpath -race ./internal/remotemachines/... ./cmd/agentctl -count=1 -v",
    "observed": "RED: the new link did not hold the ending. GREEN: after closure and after expiry the ending gives a new link, the old secret is rejected, and the old machine keeps its link and state.",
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
