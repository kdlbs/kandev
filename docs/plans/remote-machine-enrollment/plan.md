---
created: 2026-12-14
status: implemented
requirements:
  - REQ-EXECUTORS-MACHINE-ENROLL-001
  - REQ-EXECUTORS-MACHINE-ENROLL-002
  - REQ-EXECUTORS-MACHINE-ENROLL-003
  - REQ-EXECUTORS-MACHINE-ENROLL-004
  - REQ-EXECUTORS-MACHINE-ENROLL-005
  - REQ-EXECUTORS-MACHINE-ENROLL-006
  - REQ-EXECUTORS-MACHINE-ENROLL-007
system_design:
  - ../../specs/executors/system-design/remote-machine-enrollment.md
legacy_specs: []
---

# Implementation Plan: Remote machine enrollment (batch 1 of #5892)

## Overview

Deliver [issue #5894](https://github.com/kdlbs/kandev/issues/5894): one
expiring link enrolls any number of machines. Each machine holds its own key
and connects outbound, and an administrator approves, denies, or revokes each
machine separately. Work proceeds in this order: the persisted registry, the
public pairing endpoints, the control connection, the helper, the dashboard, and
the end-to-end proof. Each layer builds on one that already works and is
tested. Requirements:
[remote-machine-enrollment.md](../../specs/executors/requirements/remote-machine-enrollment.md).
Design: [remote-machine-enrollment.md](../../specs/executors/system-design/remote-machine-enrollment.md).
Decision: [ADR 2026-12-14](../../decisions/2026-12-14-outbound-machine-enrollment-identity.md).

## Scope

### In scope

- The `features.remoteMachines` runtime flag (prod off, dev and e2e on).
- Links, claims, machine identities, decisions, revocation, presence, and dismissal.
- The bootstrap script, helper downloads, the claim endpoint, and the rate limiter.
- The `agentctl connect` helper for Linux and macOS on amd64 and arm64.
- The localized desktop and phone settings UI, and the public documentation page.

### Out of scope

- Task launch and placement on machines, terminal handoff, persistent
  registration, and managed connectivity (batches 2 to 5).
- Windows helpers, and recovery of a lost shared secret.

## Technical approach

- **Registry (Task 01):** create the package `apps/backend/internal/remotemachines`
  with `store.go` (schema and the queries that lock the link row), `service.go`
  (authorization through `authz.ScopeOrgConfigManage`, link creation with
  `crypto/rand` codes and secrets, and decisions), and `handlers.go` (Gin admin
  routes). Wire it in `internal/backendapp/remote_machines.go`, which is built
  only when the flag is on. Add the flag to `profiles.yaml`,
  `internal/common/config/config.go` (`FeaturesConfig.RemoteMachines`),
  `internal/runtimeflags/registry.go` and `config.go`, and
  `apps/web/lib/state/slices/features/types.ts`. Add the persistence
  descriptor and adapter in `internal/persistence/requiredstores` and
  `storeconformance`. Address validation reuses `validatePublicBaseURL`,
  extended with the private-literal allowlist.
- **Pairing (Task 02):** add `bootstrap.go` with an embedded
  `bootstrap.sh.tmpl`, `helpers.go`, which serves the binaries resolved by
  `lifecycle.AgentctlResolver`, `claim.go`, and `ratelimit.go`. Add the
  `isPublicPath` entries in `internal/auth/httpmw/middleware.go`.
- **Control connection (Task 03):** add `hub.go` and `connect.go`, which use
  `gorilla/websocket` with Ed25519 challenge and response. The hub subscribes to
  `remote_machines.machine_state` on the event bus. Add the `isDeferredPath`
  entry. Gateway code broadcasts `remote_machines.changed` with `Hub.Broadcast`.
- **Helper (Task 04):** add `cmd/agentctl/connect.go`, dispatched from
  `runMain`, and move `golang.org/x/term` from an indirect to a direct dependency.
- **UI (Task 05):** add `app/settings/executors/remote-machines/page.tsx`, the
  components under `components/settings/remote-machines/`, the
  `lib/api/domains/remote-machines-api.ts` client, a `remoteMachines` store
  slice, the WebSocket handler for `remote_machines.changed`, and an entry on
  the executors hub page.
- **Proof (Task 06):** add Playwright specs under `e2e/tests/remote-machines/`
  and the page `docs/public/remote-machines.md`.

This is the simplest design that meets the requirements. It uses one package
and one existing binary, and needs no new service or dependency. The derived
`expired` and presence states avoid background sweepers.

## ASCII UI preview

`UI-01: Executors hub entry` (Settings, then Executors, with the flag on, as an
admin, and two machines pending):

```text
+---------------------------------------------------------------+
| [key]  SSH connections                                     >  |
| [plug] Remote machines                       (2 pending)   >  |
|        Connect machines with one link. No SSH needed.         |
+---------------------------------------------------------------+
```

`UI-02: Remote machines page` (desktop, with one active link and mixed states):

```text
Remote machines                                   [ + New link ]
Connect machines outbound with an expiring link.
----------------------------------------------------------------
Links
| Lab boxes  · Workspace: Core · Expires in 52 min · active   |
|  curl -fsS https://kandev.example/m/k7dm2x | sh   [Copy]    |
|  3 machines                                       [Close]   |
| Old batch  · Workspace: Core · closed                       |
----------------------------------------------------------------
Machines
| SHA256:Qm4f…9a  build-01  linux/arm64  alice  ~/src/app     |
|   Lab boxes · pending                    [Deny] [Approve]   |
| SHA256:x8Lk…2c  build-01  linux/arm64  alice  ~/src/app     |
|   Lab boxes · online                              [Revoke]  |
| SHA256:Pz0a…7e  mbp       darwin/arm64 bob    ~/work        |
|   Lab boxes · disconnected                        [Revoke]  |
| SHA256:Ab12…00  ci-tmp    linux/amd64  ci     /tmp/x        |
|   Old batch · expired                            [Dismiss]  |
```

The Links group appears above the Machines group. Each machine row shows the
fingerprint first, and its actions depend on the state. The rows are
illustrative.

`UI-03: New link dialog, result step` (desktop; on a phone, a full-height sheet):

```text
+--------------------- Link created ---------------------------+
| Run this on each machine, from the project directory:        |
|  curl -fsS https://kandev.example/m/k7dm2x | sh     [Copy]   |
|                                                              |
| Shared secret (shown once, enter it when asked)              |
|  7QKD-M2XA-9TPE-HV4C                                [Copy]   |
|                                                              |
| ! The helper runs with that account's privileges. Approve    |
|   only fingerprints that match the one the machine shows.    |
| > Download the helper instead (4 platforms, SHA-256)         |
|                                                     [Done]   |
+--------------------------------------------------------------+
```

The form step contains the workspace select, label, expiry (15 min, 1 h, 8 h,
24 h, or 7 days), and address, which defaults to the current origin.

`UI-04: Phone machine card` (Pixel 5 width):

```text
+-----------------------------------+
| SHA256:Qm4f…9a          pending   |
| build-01 · linux/arm64            |
| alice · ~/src/app                 |
| Lab boxes · Core                  |
| [        Deny        ]            |
| [       Approve      ]            |
+-----------------------------------+
```

On a phone, actions are full width and touch sized, and the page never scrolls
horizontally. Previews map to AC-001.1, AC-001.6, AC-002.5, AC-004.1 to
AC-004.6, AC-006.2, and AC-007.1 to AC-007.3.

## Tests

| AC | Evidence |
| --- | --- |
| 001.1, 001.2, 001.6 | `internal/remotemachines/service_test.go` `TestCreateLinkReturnsSecretOnce`, `TestListLinksProjection`; `components/settings/remote-machines/remote-machines.test.tsx` |
| 001.3, 003.1, 003.4 | `claim_test.go` `TestConcurrentClaimsSameHostname` (20 parallel claims) |
| 001.4 | `wire/address_test.go` `TestLinkAddressPolicy` (table); `lib/remote-machines/presentation.test.ts` |
| 001.5, 005.1 | `claim_test.go` `TestRejectedClaimsAreIndistinguishableAndSilent` |
| 002.1, 002.2 | `bootstrap_test.go` `TestBootstrapScript*` (runs the rendered script under `sh` with stub `uname` and `curl`) |
| 002.4 | `cmd/agentctl/connect_test.go` `TestConnectDeclineMakesNoRequest` |
| 003.2 | `claim_test.go` `TestClaimRetryIsIdempotent`, `TestClaimIDReuseWithOtherKeyConflicts` |
| 003.3, 006.1 | `internal/remotemachines/connect_test.go` `TestConnectRequiresMachineKeySignature` |
| 004.1 | `handlers_test.go` `TestAdminRoutesRequireOrgConfigManage`; `service_test.go` `TestOrgIsolation` |
| 004.3 | `race_test.go` `TestApproveRacesLinkClose`, `TestPostgresApproveRacesLinkClose` |
| 004.4, 004.5 | `connect_test.go` `TestCloseLinkExpiresPendingConnections`, `TestPendingConnectionExpiresWithLink`, `TestRevokeClosesLiveConnection` |
| 005.2 | `ratelimit_test.go` `TestRejectedClaimLimits` |
| 005.3 | `claim_test.go` `TestSecretNeverLogged` (observed zap core) |
| 006.3, 006.4 | `cmd/agentctl/connect_test.go` `TestConnectEnrollsReconnectsAndEnds`; `internal/remotemachines/connect_test.go` `TestReconnectKeepsIdentity`, `TestGoodbyeEndsMachine` |
| 007.4 | `internal/backendapp/remote_machines_test.go` `TestRemoteMachinesDisabledRoutes404`; `remote-machines.test.tsx` hidden-entry cases |

## E2E tests

| Flow | AC | Spec and project |
| --- | --- | --- |
| Create a link, run three host helpers (two at once), approve out of order, revoke one, and close the link while a claim is pending | 001.*, 003.*, 004.*, 006.2, 006.4 | `e2e/tests/remote-machines/enrollment.spec.ts`, `chromium` |
| The same management actions at phone width | 007.2 | `e2e/tests/remote-machines/mobile-enrollment.spec.ts`, `mobile-chrome` |
| `curl \| sh` bootstrap in a clean Linux container, through a TTY | 002.1, 002.3, 002.4 | `e2e/tests/remote-machines/containers/bootstrap.spec.ts`, `containers` |

## Work orders

- [x] [Task 01: Link and machine registry](task-01-registry.md)
- [x] [Task 02: Pairing endpoints](task-02-pairing.md)
- [x] [Task 03: Control connection and presence](task-03-control-connection.md)
- [x] [Task 04: agentctl connect helper](task-04-helper.md)
- [x] [Task 05: Remote machines settings UI](task-05-settings-ui.md)
- [x] [Task 06: End-to-end proof and public docs](task-06-e2e-docs.md)

Dependency order: 01, then 02, then 03, then 04, then 06. Task 05 depends only
on 01. It is parallel-safe with 02 to 04 because it touches only `apps/web`.

## Verification results

Run on 2026-12-14 and 2026-12-15. Each work order's Results section lists its
targeted commands, which all pass.

- `make fmt`: no further changes.
- `make lint`: `lint-web`, `lint-harness`, `lint-specs`, and `lint-architecture`
  pass. `lint-backend` could not start because another session held the
  golangci-lint lock. `bash scripts/lint-go-changed` on every changed Go file
  reports 0 issues.
- `make typecheck`: one error, in the unchanged
  `components/settings/ssh-connections/diagnostic-issues.tsx`.
  `pnpm run typecheck` in `apps/web` exits 0.
- `make test`: every remote machine package passes. Failures outside this
  change: `internal/worktree` `TestCreateWorktree_RefreshLockPolicy` (also fails
  on a clean `HEAD` checkout), and the host git push hook that blocks test
  pushes in `e2e/helpers/seed-repository-origin.test.ts` and two
  `test-scripts` cases.

## Risks

- The containers CI shard manifests need the new container spec. If they are
  not updated, the bootstrap proof never runs in CI.
- Development bundles have no helper manifest, so digests are computed locally.
  Release bundles must keep `remote-helpers.json` for all four platforms.
- `/m/{code}` is a new root path. Confirm that no SPA route uses `/m/`.
- The in-memory rate limiter is per process. Multi-process deployments get a
  higher effective limit. This is acceptable for 80-bit secrets.
