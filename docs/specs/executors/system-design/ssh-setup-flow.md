---
status: draft
system: executors
requirements:
  - REQ-EXECUTORS-SSH-SETUP-001
  - REQ-EXECUTORS-SSH-SETUP-002
  - REQ-EXECUTORS-SSH-SETUP-003
---

# SSH setup flow system design

## Purpose and boundaries

This design refines executor selection, sign-in results, and page composition.
The [connection service](ssh-connection-manager.md) keeps route, trust, and
binding rules. The [interaction design](ssh-connection-management-ui.md) keeps
navigation, enrollment, and continuation rules. Where composition differs, this
design takes precedence.

## Requirement mapping

| Requirement | Design section |
| --- | --- |
| `REQ-EXECUTORS-SSH-SETUP-001` | [Connection choice](#connection-choice), [Executor test](#executor-test) |
| `REQ-EXECUTORS-SSH-SETUP-002` | [Sign-in result](#sign-in-result) |
| `REQ-EXECUTORS-SSH-SETUP-003` | [Page composition](#page-composition) |

## Connection choice

`BindingPicker` stops filtering `manager.routes` by `verified_route`. It maps
every route to an option with name, `connectionEndpoint`, and `connectionState`
label. Ready routes sort first; each group keeps the server order.

`ConnectionPicker` options gain optional `description`, `disabled`, and `reason`
fields. Desktop uses the shared `@kandev/ui/select`; touch keeps the existing
drawer. The identity and bastion fields reuse the same component.

One pure projection in `connection-presentation.ts` returns the next step for a
route: `details`, `identity`, `trust`, `bastion`, `test`, or `ready`. It reuses
`connectionState` and the bastion readiness rule now local to
`connection-access.tsx`. The executor editor and connection page both use it.
Imported routes keep their existing first-use path.

For steps before `test`, the editor shows the reason and one action through the
existing `useManageConnections` continuation. New connection uses the same
continuation with the manager's `new=1` route. Use connection remains explicit
and limited to ready routes.

## Executor test

`Test executor` runs in the browser as two existing commands:

1. If the next step is `test`, call `manager.test(route)`. It authenticates,
   records the result, and reloads routes. A sign-in test does not change the
   route stamp, because the stamp covers IDs and transport revisions only.
2. Call `testSSHConnection` with the connection ID and the same stamp.

A failure in step 1 stops the sequence and uses the connection error copy.
A ready or eligible imported route starts at step 2. A changed stamp discards
the result. No server admission rule changes: `OpenConnectionForManagement`
and `BindExecutorIn` still reject routes that are not verified.

## Sign-in result

Add an optional `last_test` object to the connection record:

| Field | Meaning |
| --- | --- |
| `stamp` | Route revision that was tested |
| `at` | UTC completion time |
| `code` | Stable `ProbeFailure` code; empty on success |
| `hop` | `bastion` or `destination` on failure |

`recordProbe` writes it in the transaction that already updates
`verified_route`. `saveConnectionIn` always copies the stored value over client
input. The UI uses it only when its stamp equals the current route stamp, so
later edits need no separate cleanup.

Tests of one connection run one at a time. `TestConnection` holds an in-process
lock for that connection ID from its route read through `recordProbe`. The order of
recorded results is therefore the order of completed sign-ins, and a delayed write
cannot replace a newer result. `at` is set when sign-in ends and is only displayed;
it does not decide the order, because clocks can move back. A waiting request
honors cancellation, then ends without a sign-in or a record. After waiting, it
reads the route again and returns the existing conflict if the stamp changed. One
backend owns a database, so no database lock is needed.

Connections are stored as JSON, so no schema migration is required. Records
without the field remain valid. A rollback to an older binary ignores it.

`connectionState` derives `attention` from a current failed result. This
replaces the page-local `failedTests` map. A verified route without `last_test`
shows its status without a time.

## Page composition

**Connection page.** Use one `SettingsGroup` titled Access with three
`SettingsRow` entries: Sign-in, Server key, and Local checks. Results render
inside their row. The next-step projection selects the one primary button.
Trust review, enrollment, and check behavior are unchanged.

**Connection form.** Use a container-based two-column grid when space allows:
name and identity, then host with port and user. The bastion disclosure spans
both columns. Phone order is name, host, port, user, identity, bastion. Keep the
floating Save surface as the only save owner. A short line below the form
explains the steps after saving.

**Identity form.** The page header owns the title. Guidance follows the selected
source: custody for generated and imported keys, external-reference text for
files and agents. The agent field is labelled as a socket path. Extract the
discovery state and options from `SSHIdentityFileField` into a shared hook.
Submit the discovered absolute `path`, not `display_path`, because
`CreateIdentity` rejects relative and `~` paths.

**Identity page.** New connection opens the create route with the existing
`select_identity` parameter. `useReturnedIdentity` already treats that value as
an unsaved selection and reports a missing identity.

**Phone.** The settings shell remains the only page scroller. Actions span the
row width and keep 44px targets. The connection choice uses the existing drawer.

## Failure and recovery

- A failed list read shows Retry and keeps the executor draft.
- If the connection is deleted while selected, show it as unavailable and
  disable testing and saving.
- If a result cannot be recorded, the test request fails as it does today.
- If sign-in passes and the platform check fails, the connection stays ready and
  the executor stays unsaved. Retry starts at the platform check.

## Security

No endpoint or permission is added. `last_test` contains only existing public
diagnostic codes. Trust remains explicit, and opening or selecting a connection
sends no remote request.

## Observability

The existing `connection.test` audit entry remains the operational record. No
new metric is needed.

## Related decisions

- [Managed SSH credential custody](../../../decisions/2026-09-19-managed-ssh-credential-custody.md)
