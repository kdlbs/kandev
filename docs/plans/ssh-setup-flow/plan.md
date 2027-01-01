---
created: 2026-12-27
status: draft
requirements:
  - REQ-EXECUTORS-SSH-SETUP-001
  - REQ-EXECUTORS-SSH-SETUP-002
  - REQ-EXECUTORS-SSH-SETUP-003
system_design:
  - ../../specs/executors/system-design/ssh-setup-flow.md
legacy_specs: []
---

# Implementation Plan: SSH setup flow

## Overview

Make a saved connection visible and testable from executor setup, keep its test
result, then improve the pages around that flow. The missing-connection defect
comes first because it blocks the user. Layout work follows once the states it
displays are stable.

## Evidence

Confirmed by the user: the new connection was missing from the executor choice,
they could not confirm that it worked, and the pages look poor.

Verified in source:

- `BindingPicker` in `managed-binding.tsx` drops routes whose `verified_route`
  differs from the stamp, without a message. `ssh/trust-gate.spec.ts` asserts
  that behavior. The screenshot shows this connection as Not checked, so it was
  filtered out.
- `BastionField` in `connection-fields.tsx` applies the same silent filter.
- `useSSHAuthentication` keeps failures in component state. After a reload a
  failed connection reads Not checked again.
- Identity creation repeats its title and shows managed-key custody text for
  key files. Create identity is disabled without a reason until a name is set.

Not established: what happened when the user selected Test SSH access. Their
screenshot shows the action available and no result. This symptom stays open.
Task 04 runs that action on the connection page against a real Linux SSH server.
A pass shows that the action reports and keeps results there. It does not show
that the user's connection works, and Windows servers stay unproven.

## Scope

### In scope

- Complete connection and bastion choices with status and a next step.
- One executor test that also covers first sign-in.
- Durable latest sign-in result.
- Connection page, connection form, and identity page composition.
- Desktop, phone, all supported locales, and public setup documentation.

### Out of scope

- Changes to trust, custody, enrollment, migration, or binding admission.
- Other executor types and the rest of the SSH executor page.
- Publication is deferred to the assigned PR step.

## Technical approach

- **Choice and test:** `picker.tsx`, `managed-binding.tsx`,
  `connection-presentation.ts`, `connection-access.tsx`, `connection-fields.tsx`.
  Compose `manager.test` and `testSSHConnection`; add no endpoint.
- **Result:** `Connection` in `models.go`, `recordProbe`, `saveConnectionIn`, and
  the matching TypeScript type. Existing JSON storage needs no migration.
- **Layout:** `connection-trust.tsx`, `connection-access-layout.tsx`,
  `prerequisite-panel.tsx`, `connection-details.tsx`, `connection-fields.tsx`,
  `identity-form.tsx`, `identity-details.tsx`.

This reuses the current commands, continuation, and settings primitives. A setup
wizard was rejected because it would duplicate saved state and navigation.

`managed-binding.tsx` is 542 lines against a 600-line limit. Extract its choice
and status components before adding behavior.

## ASCII UI preview

Order, grouping, and the single primary action are required. Spacing and exact
copy are illustrative.

### UI-01: Executor connection choice

Entry: Executors, new SSH executor. State: an untested connection is selected.
Covers AC-001.1 to 001.5.

```text
Name        [ windows-worker                                     ]
Connection  [ windows worker vm   worker@192.168.2.249:22    v ]  [+ New connection]
            +--------------------------------------------------+
            | build box          ci@10.0.0.4:22    SSH verified |
            | windows worker vm  worker@192.16...  Not tested   |
            | staging            app@10.0.0.9:22   Not trusted  |
            +--------------------------------------------------+

Not tested yet. Test executor checks sign-in and the remote platform.

[Test executor]  [Save (disabled)]                    Manage connections
```

Selected connection is not testable:

```text
Server key not trusted. Verify the server before testing.
[Finish setup]   [Test executor (disabled)]   [Save (disabled)]
```

Phone: Connection opens the existing bottom drawer with two-line rows.

```text
Connection
[ windows worker vm          v ]
  worker@192.168.2.249:22
  Not tested
[ + New connection             ]
[ Test executor                ]
[ Save (disabled)              ]
```

### UI-02: Connection page

Entry: saved connection. State: the last test failed. Covers AC-002.1, 002.2,
and 003.1.

```text
< Back to connections
windows worker vm                                        [Edit] [Delete]
[Needs attention]  worker@192.168.2.249:22   key: kandev mini pc

Access
+----------------------------------------------------------------------+
| Sign-in       ! Failed 2 minutes ago                [Test SSH access] |
|               The server rejected this identity.      (primary)       |
|               [Install public key]  [Review setup checks]             |
|----------------------------------------------------------------------|
| Server key    Trusted   SHA256:mk6hHOKha6Gg9ZW...  [Inspect host key] |
|----------------------------------------------------------------------|
| Local checks  Address, trust, and key on Kandev's side  [Check setup] |
+----------------------------------------------------------------------+
```

Phone: the same rows stack, with each full-width action below its status.

### UI-03: New connection

Entry: New connection. Covers AC-003.2, 003.3, and 003.5.

```text
New connection
+----------------------------------------------------------------------+
| Name [                      ]     Identity [ Select an identity   v ] |
|                                   Create identity (enter a name first)|
| Host [               ] Port [22]  SSH user [                        ] |
| > Use a bastion                                                       |
+----------------------------------------------------------------------+
Next: save, verify the server key, then test sign-in.
```

Phone: one column in the order name, host, port, user, identity, bastion.

### UI-04: New identity with a key file

Entry: New identity. Covers AC-003.4. Phone uses the same single column.

```text
New identity
+----------------------------------------------------------------------+
| Name     [                    ]   Source [ Key file on this backend v]|
| Key file [ ~/.ssh/id_ed25519   ed25519                             v ]|
|            ~/.ssh/work_rsa     encrypted, use an SSH agent            |
|            Enter another path                                         |
| Kandev reads this file from the backend. It does not copy the key.    |
| [Create identity]  [Cancel]                                           |
+----------------------------------------------------------------------+
```

## Tests

| Criteria | Evidence |
| --- | --- |
| 001.1 to 001.4 | `managed-binding.test.tsx`, `connection-presentation.test.ts` |
| 001.5, 001.6 | `managed-binding.test.tsx`, `connection-details.test.tsx` |
| 002.1 to 002.4 | New `last_test_test.go`; `connection-presentation.test.ts` |
| 003.4, 003.5 | `identity-form.test.tsx`, `connection-details.test.tsx` |

## E2E tests

| Flow | Criteria | File and project |
| --- | --- | --- |
| Untested choice, blocked choice, draft return | 001.1 to 001.6 | `settings/ssh-connections.spec.ts` (chromium), `settings/mobile-ssh-connections.spec.ts` (mobile-chrome) |
| Page and form composition | 003.1 to 003.6 | `settings/ssh-management-layout.spec.ts` (chromium), `settings/mobile-ssh-management-layout.spec.ts` (mobile-chrome) |
| Connection page test, reload, and retry; executor test and save | 001.2, 001.4, 002.1, 002.2 | `ssh/trust-gate.spec.ts` (containers) |

## Work orders

- [x] [Task 01: Complete connection choice](task-01-connection-choice.md)
- [x] [Task 02: Durable sign-in result](task-02-sign-in-result.md)
- [x] [Task 03: Setup page composition](task-03-page-composition.md)
- [x] [Task 04: Integrated setup journey](task-04-setup-journey.md)

Run them in order. Tasks 01 to 03 change shared presentation files.

## Verification results

Pending.

## Risks

- Existing tests assert that untested connections are hidden. Update that
  expectation while keeping the server-side binding refusal covered.
- Replacing the native desktop select breaks `selectOption` callers in SSH tests
  and in `executor-agent-config.spec.ts`.
- Moving trust and enrollment rows must not remount password fields or lose
  focus restoration.
- The user's Windows sign-in can still fail for a separate reason. Ask for the
  recorded cause after this package ships.
- The container journey needs Docker. If it is unavailable, Task 04 stays open.
