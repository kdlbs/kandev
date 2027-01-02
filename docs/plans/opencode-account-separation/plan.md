---
created: 2027-01-01
status: implemented
requirements:
  - REQ-AGENTS-DYNAMIC-CIRCUIT-HEALTH-001
  - REQ-AGENTS-PROFILE-DISCOVERY-005
system_design:
  - ../../specs/agents/system-design/dynamic-circuit-health.md
  - ../../specs/agents/system-design/profile-capability-discovery.md
legacy_specs: []
---

# Implementation Plan: OpenCode account separation

## Overview

Two OpenCode profiles can use different accounts, but Kandev can treat them as
one resource, and it does not show when a saved login defeats a profile key.
Task 01 corrects resource identity. Task 02 adds the warning and the user
documentation. The tasks share no files.

## Root cause

**Shared circuits.** This violates AC-AGENTS-DYNAMIC-CIRCUIT-HEALTH-001.2.

- `credentialOverrideEnvKeys` in
  `apps/backend/internal/agent/runtime/credential_binding_descriptor.go` omits
  `XDG_DATA_HOME` and `OPENCODE_DB`.
- `OpenCodeACP` does not implement `ProviderQualifiedModelAgent`, so the
  provider in `opencode-go/...` or `routerplus/...` is ignored.

A temporary test against the current resolver gave these results:

| Compared profiles | Shared key today | Expected |
| --- | --- | --- |
| No override and another `XDG_DATA_HOME` | yes | no |
| `opencode-go/x` and `routerplus/x` | yes | no |
| Same secret, one with another `XDG_DATA_HOME` | yes | no |
| `OPENCODE_API_KEY` secret and no secret | no | no |

**Silent precedence.** OpenCode v2 resolves a saved credential before
`OPENCODE_API_KEY`. No requirement covered this, so
REQ-AGENTS-PROFILE-DISCOVERY-005 adds it.

## Scope

### In scope

- OpenCode resource identity for dynamic and fixed profiles.
- A nonblocking saved-login warning in the profile editor.
- A short public guide for two OpenCode accounts.

### Out of scope

- OpenCode Go usage in pace mode, and an "Add another account" action.
- The precedence check for OpenCode v1, command prefixes, remote executors, and
  other agents.
- Migration of open circuits. They expire on their existing timers.

## Technical approach

1. Add the two keys to the override set. Move OMP's provider parsing into one
   shared helper in `internal/agent/agents`, and use it from both adapters. The
   `backendapp` wiring already reads the capability.
2. Add the check beside the Copilot Fusion side probe in
   `hostutility/profile_probe.go`, and reuse `copilotplugins.ExecRunner`, which
   already bounds output and cleans up the process tree. Run it only when the
   launched command proves a stable OpenCode v2 runtime at version 2.1.2 or
   later. Match managed runtimes against the v2 launcher spec; detect native
   versions from the launched binary rather than rereading runtime selection.
   Bound native detection and export under one 10-second deadline. Return one
   optional response field. This needs no new endpoint, cache, or table.

## UI mocks

The user approved these mocks. Their source stays outside the repository, so the
required structure below is the durable record.

- `UI-01: Saved login warning, desktop` covers AC-AGENTS-PROFILE-DISCOVERY-005.1
  and 005.5.
- `UI-02: Saved login warning, phone` covers AC-AGENTS-PROFILE-DISCOVERY-005.5.

Required structure: the warning is inline, directly below the model and mode
controls. It has an icon, a title, and one sentence. It has no action and does
not change Save. The page remains the only scroll owner.

## Tests

| Criterion | Evidence |
| --- | --- |
| AC-AGENTS-DYNAMIC-CIRCUIT-HEALTH-001.2 | `fixed_profile_provider_scope_test.go`: `TestOpenCodeAccountScopedCircuit` |
| AC-AGENTS-PROFILE-DISCOVERY-005.1 to 005.4 | `hostutility/opencode_saved_login_test.go`: `TestOpenCodeSavedLoginOverride` |
| AC-AGENTS-PROFILE-DISCOVERY-005.1 | `controller/profile_discovery_test.go`: response field mapping |
| AC-AGENTS-PROFILE-DISCOVERY-005.4 | `use-profile-model-capabilities-saved-login.test.tsx`: hidden when stale |

## E2E tests

`apps/web/e2e/tests/settings/opencode-saved-login-warning.spec.ts` (`chromium`)
and `mobile-opencode-saved-login-warning.spec.ts` (`mobile-chrome`) cover
AC-AGENTS-PROFILE-DISCOVERY-005.1, 005.4, and 005.5. They set the response field
at the network boundary. The Go test covers the real command and parsing.

## Work orders

- [x] [Task 01: Separate OpenCode account health](task-01-separate-account-health.md)
- [x] [Task 02: Warn about a saved login](task-02-saved-login-warning.md)

## Verification results

Implementation checks passed on the current `main` base. Account scoping and
saved-login handling passed focused Go tests; the profile hook, typecheck,
locales, docs, and desktop and phone E2E journeys passed. Review ran native
OpenCode 2.6.7 on Linux through the real probe endpoint with a synthetic login:
the warning appeared only with both a key and that login, and no credential data
reached a response or instance file. Managed runtime and other operating systems
remain covered by tests rather than a local CLI smoke test.

## Risks

- **Mechanism evidence.** On native OpenCode 2.6.7 on Linux,
  `opencode auth export --standalone` returned the active `opencode` login for
  the default store, and an empty list with a new `XDG_DATA_HOME`, in about 0.3
  seconds. Without `--standalone`, the new folder wrongly reported the default
  login. A managed `npx` runtime, macOS, and Windows were not tested.
- **Secrets.** The export contains secrets. Task 02 must prove that they do not
  reach responses or logs.
- **Key change.** OpenCode profiles get new circuit keys after the upgrade, so an
  open suspension under an old key stops applying once.
