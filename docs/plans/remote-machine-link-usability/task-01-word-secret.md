---
id: "01-word-secret"
specification_version: 1
title: "Word secret that can be shown again"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-MACHINE-ENROLL-001
  - REQ-EXECUTORS-MACHINE-ENROLL-005
  - REQ-EXECUTORS-MACHINE-ENROLL-007
acceptance_criteria:
  - AC-EXECUTORS-MACHINE-ENROLL-001.2
  - AC-EXECUTORS-MACHINE-ENROLL-001.7
  - AC-EXECUTORS-MACHINE-ENROLL-005.1
  - AC-EXECUTORS-MACHINE-ENROLL-005.3
  - AC-EXECUTORS-MACHINE-ENROLL-007.4
system_design:
  - ../../specs/executors/system-design/remote-machine-enrollment.md
---

# Task 01: Word secret that can be shown again

## Summary

Replace the random secret with four common words, store it encrypted instead of
as a digest, and let an administrator read it while the link is active.

## In scope

- The embedded word list with its attribution, `newSecret`, and `normalizeSecret`.
- `NewStore(db, masterKey)`, the `secret_sealed` column, and sealing and opening
  with `internal/secrets`. Remove `secret_sha256`.
- Claims that compare against the opened secret, with the same generic rejection.
- `GET /api/v1/remote-machines/links/{id}/secret`, and the secret in a retried
  creation response while the link is active.
- Clearing the sealed secret when a link closes.
- The secret route in the flag-off test, and the storage conformance adapter.

## Out of scope

- Chosen endings (Task 02) and all web changes (Task 04).

## Acceptance

- The stored row contains neither the secret nor any unkeyed digest of it.
- The secret endpoint answers `200` only for an active link of the caller's
  organization with `org.config.manage`; otherwise `403`, `404`, or `409`.
- With the flag off, the secret endpoint returns `404`.

## Scenarios

```json
{
 "version": 1,
 "inputs": [
  "apps/backend/internal/remotemachines/codes.go",
  "apps/backend/internal/remotemachines/codes_test.go",
  "apps/backend/internal/remotemachines/words.txt",
  "apps/backend/internal/remotemachines/store.go",
  "apps/backend/internal/remotemachines/service.go",
  "apps/backend/internal/remotemachines/claim.go",
  "apps/backend/internal/remotemachines/handlers.go",
  "apps/backend/internal/remotemachines/models.go",
  "apps/backend/internal/remotemachines/service_test.go",
  "apps/backend/internal/remotemachines/claim_test.go",
  "apps/backend/internal/remotemachines/secret_test.go",
  "apps/backend/cmd/agentctl/connect_test.go",
  "apps/backend/internal/remotemachines/handlers_test.go",
  "apps/backend/internal/remotemachines/race_test.go",
  "apps/backend/internal/backendapp/storage.go",
  "apps/backend/internal/backendapp/remote_machines_test.go",
  "apps/backend/internal/persistence/storeconformance/remote_machines.go",
  "docs/decisions/2026-12-14-outbound-machine-enrollment-identity.md"
 ],
 "scenarios": [
  {
   "id": "word-secret-claims",
   "ac": [
    "AC-EXECUTORS-MACHINE-ENROLL-001.7",
    "AC-EXECUTORS-MACHINE-ENROLL-005.1"
   ],
   "owner": "01-word-secret",
   "setup": "an active link with a word secret",
   "action": "claim with the words in mixed case, with spaces, with no separators, and with one wrong word",
   "expected": "the first three create pending machines; the wrong one gets the generic rejection and creates nothing",
   "check": "TestSecretShapeAndNormalization, TestClaimAcceptsTypedWordSecret, TestRejectedClaimsAreIndistinguishableAndSilent",
   "surfaces": [],
   "risk": "high",
   "cadence": "early"
  },
  {
   "id": "secret-at-rest",
   "ac": [
    "AC-EXECUTORS-MACHINE-ENROLL-005.3"
   ],
   "owner": "01-word-secret",
   "setup": "a created link",
   "action": "read every column of its row, then reopen the store with another master key",
   "expected": "no column holds the secret or its digest; with another key the secret endpoint reports it unavailable and a claim fails without a machine",
   "check": "TestSecretIsSealedAtRest, TestSecretNeverLogged",
   "surfaces": [],
   "risk": "high",
   "cadence": "early"
  },
  {
   "id": "secret-read-access",
   "ac": [
    "AC-EXECUTORS-MACHINE-ENROLL-001.2",
    "AC-EXECUTORS-MACHINE-ENROLL-005.3"
   ],
   "owner": "01-word-secret",
   "setup": "links in two organizations: active, closed, and expired",
   "action": "read each secret as an administrator, as a member, and from the other organization",
   "expected": "only the active link's own administrator receives it, with no-store; the list never contains it",
   "check": "TestShowSecretAccess",
   "surfaces": []
  },
  {
   "id": "secret-route-flag-off",
   "ac": [
    "AC-EXECUTORS-MACHINE-ENROLL-007.4"
   ],
   "owner": "01-word-secret",
   "setup": "remoteMachines off",
   "action": "request the secret endpoint",
   "expected": "404",
   "check": "TestRemoteMachinesDisabledRoutes404",
   "surfaces": []
  }
 ]
}
```

## Verification

```bash
(cd apps/backend && go test -race ./internal/remotemachines/... ./internal/backendapp -run 'Secret|Claim|Link|AdminRoutes|RemoteMachines|Postgres' -count=1)
(cd apps/backend && go test ./internal/persistence/... -count=1)
bash scripts/lint-go-changed $(git diff --name-only --diff-filter=d origin/main -- '*.go')
```

## Files likely touched

- `apps/backend/internal/remotemachines/codes.go`
- `apps/backend/internal/remotemachines/codes_test.go`
- `apps/backend/internal/remotemachines/words.txt`
- `apps/backend/internal/remotemachines/store.go`
- `apps/backend/internal/remotemachines/service.go`
- `apps/backend/internal/remotemachines/claim.go`
- `apps/backend/internal/remotemachines/handlers.go`
- `apps/backend/internal/remotemachines/models.go`
- `apps/backend/internal/remotemachines/service_test.go`
- `apps/backend/internal/remotemachines/claim_test.go`
- `apps/backend/internal/remotemachines/secret_test.go`
- `apps/backend/cmd/agentctl/connect_test.go`
- `apps/backend/internal/remotemachines/handlers_test.go`
- `apps/backend/internal/remotemachines/race_test.go`
- `apps/backend/internal/backendapp/storage.go`
- `apps/backend/internal/backendapp/remote_machines_test.go`
- `apps/backend/internal/persistence/storeconformance/remote_machines.go`
- `docs/decisions/2026-12-14-outbound-machine-enrollment-identity.md`

## Dependencies

None.

## Risks

- The word list must be the published EFF short list with its attribution. Confirm
  its license text before adding the file, and check that no entry has a dash.
- A test instance that ran an earlier build of this branch has the old table and
  must be reset.

## Parallelism

`sequential`: Task 02 changes the same files.

## Inputs

- Design: Codes and secrets, Admin API, Claim, Persistence, and Security.
- [ADR 2026-12-14](../../decisions/2026-12-14-outbound-machine-enrollment-identity.md).
- Pattern: `apps/backend/internal/secrets/ssh_identity.go`.

## Results

```json
[
  {
    "id": "word-secret-claims",
    "attempt": 1,
    "revision": "d2691d88257275cb88a8463f6b7eab6f85b7e28d+dirty",
    "digest": "020543718c85e7f2fbdf4d5554508a8e03587269ea6b4937a99a1096a09b2761",
    "command": "cd apps/backend && go test -trimpath -race ./internal/remotemachines/... ./cmd/agentctl -count=1 -v",
    "observed": "RED: the word list was empty and the old secret format was returned. GREEN: mixed case, spaces, and no separators create three pending machines; one wrong word gets the generic rejection and creates nothing.",
    "evidence": [
      "~/.cache/kdev-control/runs/remote-machine-link-usability/go-remotemachines.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/remote-machine-link-usability/go-remotemachines.log": "eb2487bb357105288216b704be00d2e2059bea122cae4bd418007bb6623fe87d"
    },
    "verdict": "pass"
  },
  {
    "id": "secret-at-rest",
    "attempt": 1,
    "revision": "d2691d88257275cb88a8463f6b7eab6f85b7e28d+dirty",
    "digest": "020543718c85e7f2fbdf4d5554508a8e03587269ea6b4937a99a1096a09b2761",
    "command": "cd apps/backend && go test -trimpath -race ./internal/remotemachines/... ./cmd/agentctl -count=1 -v",
    "observed": "RED: the row held secret_sha256. GREEN: no column holds the secret or a digest, another master key gives remote_machines_secret_unavailable and a failed claim without a machine, and closing clears the sealed value.",
    "evidence": [
      "~/.cache/kdev-control/runs/remote-machine-link-usability/go-remotemachines.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/remote-machine-link-usability/go-remotemachines.log": "eb2487bb357105288216b704be00d2e2059bea122cae4bd418007bb6623fe87d"
    },
    "verdict": "pass"
  },
  {
    "id": "secret-read-access",
    "attempt": 1,
    "revision": "d2691d88257275cb88a8463f6b7eab6f85b7e28d+dirty",
    "digest": "020543718c85e7f2fbdf4d5554508a8e03587269ea6b4937a99a1096a09b2761",
    "command": "cd apps/backend && go test -trimpath -race ./internal/remotemachines/... ./cmd/agentctl -count=1 -v",
    "observed": "RED: the route returned 404. GREEN: 200 with no-store only for an active link of the caller's organization; 403 for a member, 404 for another organization, 409 with the state for closed and expired links.",
    "evidence": [
      "~/.cache/kdev-control/runs/remote-machine-link-usability/go-remotemachines.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/remote-machine-link-usability/go-remotemachines.log": "eb2487bb357105288216b704be00d2e2059bea122cae4bd418007bb6623fe87d"
    },
    "verdict": "pass"
  },
  {
    "id": "secret-route-flag-off",
    "attempt": 1,
    "revision": "d2691d88257275cb88a8463f6b7eab6f85b7e28d+dirty",
    "digest": "020543718c85e7f2fbdf4d5554508a8e03587269ea6b4937a99a1096a09b2761",
    "command": "cd apps/backend && go test -trimpath -race ./internal/backendapp -run 'Secret|Claim|Link|AdminRoutes|RemoteMachines|Postgres' -count=1 -v",
    "observed": "With the flag off, the secret route returns 404 with every other route.",
    "evidence": [
      "~/.cache/kdev-control/runs/remote-machine-link-usability/go-backendapp.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/remote-machine-link-usability/go-backendapp.log": "b031f18db3470b4acc85f1ed77ae0a2f221212ae8269ed188f23c04b829484b5"
    },
    "verdict": "pass"
  }
]
```
