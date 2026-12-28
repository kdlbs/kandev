---
created: 2026-12-28
status: implemented
requirements:
  - REQ-EXECUTORS-MACHINE-ENROLL-001
  - REQ-EXECUTORS-MACHINE-ENROLL-002
  - REQ-EXECUTORS-MACHINE-ENROLL-005
  - REQ-EXECUTORS-MACHINE-ENROLL-007
system_design:
  - ../../specs/executors/system-design/remote-machine-enrollment.md
legacy_specs: []
---

# Implementation Plan: Remote machine link usability

## Overview

Four changes from the first test round of
[remote machine enrollment](../remote-machine-enrollment/plan.md): a secret made
of words, showing that secret again, choosing the link's ending, and feedback
while the helper downloads. Requirements:
[remote-machine-enrollment.md](../../specs/executors/requirements/remote-machine-enrollment.md).
Design: [remote-machine-enrollment.md](../../specs/executors/system-design/remote-machine-enrollment.md).
Decision: [ADR 2026-12-14](../../decisions/2026-12-14-outbound-machine-enrollment-identity.md),
updated in place because it has not merged.

## Scope

### In scope

- Four-word secrets, stored encrypted and readable while the link is active.
- An optional link ending, unique among active links and reusable afterwards.
- Download progress, timeouts, and a clear failure in the bootstrap script.
- The dashboard on desktop and phone, every locale, and the public guide.
- The existing `features.remoteMachines` flag, which also covers the new route.

### Out of scope

- Choosing the secret, or changing the ending or secret of an existing link.
- Reusing an earlier pairing when the command runs again (issue #5897).
- A schema migration. These tables have not shipped.

## Technical approach

- **Secret (Task 01):** `NewStore` receives the master key that `storage.go`
  already loads, and seals each secret with `secrets.Encrypt`. The digest column
  goes away, because four words can be searched offline from a digest.
- **Ending (Task 02):** `code_live` and a partial unique index make a code
  unique among active links. An insert with `ON CONFLICT DO NOTHING` separates a
  retry from a taken ending without failing the transaction.
- **Script (Task 03):** `curl` options supply progress and timeouts.
- **Dashboard (Task 04):** one form field and one small `link-secret.tsx`
  component that uses the shared `CopyValue`.
- **Proof (Task 05):** extend the three existing specs.

This adds one route and no service, setting, or package.

## ASCII UI preview

`UI-01: New link dialog, form step` (Settings, Executors, Remote machines, New
link; one ending typed):

```text
+------------------------- New link ---------------------------+
| Any number of machines can use one link until it expires or  |
| you close it.                                                |
| Label            [ Lab boxes                               ] |
| Workspace        [ Core                                  v ] |
| Expires after    [ 1 hour                                v ] |
| Kandev address   [ https://kandev.example                  ] |
| Link ending (optional)                                       |
|                  [ lab-boxes                               ] |
|   https://kandev.example/m/lab-boxes                         |
|   3 to 32 lowercase letters, numbers, or dashes. Leave blank |
|   for a random ending.                                       |
|                                    [Cancel]  [Create link]   |
+--------------------------------------------------------------+
```

With a blank ending the address line is absent. An error replaces the help text
under the field: "This ending is in use by an active link. Choose another, or
close that link first."

`UI-02: New link dialog, result step` (changed region only):

```text
| Shared secret (enter it when the machine asks)               |
|  maple-river-candle-fox                             [Copy]   |
|  You can show it again from the link while it is active.     |
```

`UI-03: Active link row` (before and after selecting Show secret):

```text
| Lab boxes   Workspace: Core   Expires 15:42         active   |
|  curl -fsS https://kandev.example/m/lab-boxes | sh  [Copy]   |
|  > Download the helper instead (4 platforms, SHA-256)        |
|  3 machines                   [Show secret]  [Close link]    |

|  Shared secret                                               |
|  maple-river-candle-fox                             [Copy]   |
|  3 machines                   [Hide secret]  [Close link]    |
```

`UI-04: Active link on a phone` (Pixel 5 width, secret shown):

```text
+-----------------------------------+
| Lab boxes                 active  |
| Workspace: Core  Expires 15:42    |
| curl -fsS https://kandev  [Copy]  |
|   .example/m/lab-boxes | sh       |
| > Download the helper instead     |
| Shared secret                     |
| maple-river-candle-fox    [Copy]  |
| 3 machines                        |
| [        Hide secret        ]     |
| [        Close link         ]     |
+-----------------------------------+
```

On a phone, the form keeps the same order in one column and scrolls inside the
dialog, and buttons are full width. Field order, control names, and error
placement are requirements. Spacing is illustrative. The previews map to
AC-001.2, AC-001.8, AC-001.9, AC-007.2, and AC-007.3.

## Tests

| AC | Evidence |
| --- | --- |
| 001.1, 001.8 | `TestLinkEndingPolicy`, `TestPairingEndpoints`, `presentation.test.ts` |
| 001.2, 005.3 | `TestShowSecretAccess`, `TestSecretIsSealedAtRest`, `remote-machines.test.tsx` |
| 001.5, 001.9 | `TestEndedLinkReleasesItsEnding`, `TestConcurrentCreatesWithOneEnding` and its PostgreSQL case |
| 001.7, 005.1 | `TestSecretShapeAndNormalization`, `TestClaimAcceptsTypedWordSecret` |
| 002.1, 002.6 | `TestBootstrapScript*` |
| 007.4 | `TestRemoteMachinesDisabledRoutes404` |

`TestCreateLinkReturnsSecretOnce` and the shown-once UI test are replaced,
because the behavior that they protect changes.

## E2E tests

| Flow | AC | Spec and project |
| --- | --- | --- |
| Choose an ending, show the secret after a reload, enroll, conflict, close, reuse | 001.2, 001.7 to 001.9 | `enrollment.spec.ts`, `chromium` |
| The same controls by touch | 007.2 | `mobile-enrollment.spec.ts`, `mobile-chrome` |
| The real command in a clean Linux container | 001.7, 002.6 | `containers/bootstrap.spec.ts`, `containers` |

## Work orders

- [x] [Task 01: Word secret that can be shown again](task-01-word-secret.md)
- [x] [Task 02: Chosen and reusable link endings](task-02-link-endings.md)
- [x] [Task 03: Download progress and clear failures](task-03-download-feedback.md)
- [x] [Task 04: Link ending field and Show secret](task-04-dashboard.md)
- [x] [Task 05: End-to-end proof and public docs](task-05-journeys-docs.md)

Dependency order: 01, then 02, then 04, then 05. Task 03 is independent and
must finish before 05.

## Verification results

Every scenario in the five work orders passes. Each order's Results section
names its command and evidence.

- Go: the remote machine, helper command, backend wiring, and persistence tests
  pass. The store tests ran on SQLite and PostgreSQL, most with the race detector.
- Web: unit tests, typecheck, lint, and all catalog checks pass.
- Browser: three desktop, two phone, and one container journey pass on a
  production build.
- The macOS download was not run in this round. It stays a manual check.

The full suites also report failures that this change does not cause:

- `TestUsageHistory*` and `TestCreateWorktree_RefreshLockPolicy` are known
  failures on this host.
- `TestProviderReplacementWorkloadIdentityExcludesWorkspaceProcesses` fails the
  same way on the previous commit.
- `internal/task/repository/sqlite` exceeded the ten-minute limit under load. It
  passes in 621 seconds with a longer limit.
- Three web tests and several script tests fail because of the host's Git push
  hook, a missing Rust toolchain, or a desktop bundle that was not built.

## Risks

- Someone with both the database and the master key file can read the secrets of
  active links. The ADR records this trade-off.
- A chosen ending is easier to guess. Someone who guesses it can block that
  link's new claims for up to a minute at a time. Approval still protects access.
- A test instance that ran an earlier build of this branch must be reset.
