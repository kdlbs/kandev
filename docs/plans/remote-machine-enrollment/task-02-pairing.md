---
id: "02-pairing"
title: "Pairing endpoints"
status: done
wave: 2
depends_on: ["01-registry"]
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-MACHINE-ENROLL-001
  - REQ-EXECUTORS-MACHINE-ENROLL-002
  - REQ-EXECUTORS-MACHINE-ENROLL-003
  - REQ-EXECUTORS-MACHINE-ENROLL-005
acceptance_criteria:
  - AC-EXECUTORS-MACHINE-ENROLL-001.3
  - AC-EXECUTORS-MACHINE-ENROLL-001.5
  - AC-EXECUTORS-MACHINE-ENROLL-002.1
  - AC-EXECUTORS-MACHINE-ENROLL-002.2
  - AC-EXECUTORS-MACHINE-ENROLL-002.3
  - AC-EXECUTORS-MACHINE-ENROLL-002.5
  - AC-EXECUTORS-MACHINE-ENROLL-003.1
  - AC-EXECUTORS-MACHINE-ENROLL-003.2
  - AC-EXECUTORS-MACHINE-ENROLL-003.4
  - AC-EXECUTORS-MACHINE-ENROLL-005.1
  - AC-EXECUTORS-MACHINE-ENROLL-005.2
  - AC-EXECUTORS-MACHINE-ENROLL-005.3
system_design:
  - ../../specs/executors/system-design/remote-machine-enrollment.md
---

# Task 02: Pairing endpoints

## Summary

Serve the bootstrap script at `/m/{code}`, the verified helper binaries, and
the claim endpoint. A valid claim creates exactly one pending machine for each
claim ID. Every invalid claim looks the same, writes nothing, and counts toward
the rate limit.

## In scope

- `bootstrap.sh.tmpl` and its renderer, with per-platform digests from
  `AgentctlResolver` (manifest or a cached local digest).
- `GET /api/v1/remote-machines/helpers/{os}-{arch}` for the four supported
  platforms.
- `POST /api/v1/remote-machines/claims` with the transaction order from the
  design, idempotency by `claim_id`, and the `remote_machines.changed` publish.
- `ratelimit.go` (10 per address and 30 per code per minute, counting rejected
  claims only).
- `isPublicPath` entries and a middleware test.
- The `helpers[]` field in the link creation response.

## Out of scope

- The WebSocket control connection (Task 03) and the helper client (Task 04).

## Acceptance

- `TestConcurrentClaimsSameHostname` submits 20 parallel valid claims with one
  host name and source address, and gets 20 machines with distinct fingerprints.
- The rendered script, run under `sh` with stubbed `uname` and `curl`, exits 1
  on a digest mismatch or an unsupported platform, and removes its temporary
  directory in every case.
- An observed logger captures no secret value across every claim outcome.

## Verification

```bash
(cd apps/backend && go test -trimpath -race ./internal/remotemachines/... ./internal/auth/httpmw/... -count=1)
```

## Files likely touched

- `apps/backend/internal/remotemachines/{bootstrap,bootstrap.sh.tmpl,helpers,claim,ratelimit}.go` and tests
- `apps/backend/internal/auth/httpmw/middleware.go`, `middleware_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/agentctl_resolver.go` (only if a digest accessor must be exported)

## Dependencies

Task 01.

## Risks

- `GET /m/{code}` must be registered before the SPA `NoRoute` handler.
- A busy NAT can share one source address, but only rejected claims count, so
  valid concurrent claims are unaffected.

## Parallelism

`sequential`

## Inputs

- Design sections: Pairing API, Bootstrap script, Claim, Security.

## Results

Done on 2026-12-14.

- `go test -trimpath -race ./internal/remotemachines/... ./internal/auth/httpmw/... -count=1`: ok.
- The bootstrap tests run the rendered script under `sh` with stub `uname` and `curl`, and do not skip.
- Deviations: the address policy lives in the shared `internal/remotemachines/wire` package instead of `internal/common/config`. A malformed claim returns the same generic `401` as a wrong secret. `lifecycle.ExpectedRemoteHelperSHA256` is exported for the helper catalog.
