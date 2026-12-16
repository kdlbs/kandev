# ADR-2026-12-15-host-owned-team-sso: Host-owned sign-in and attributable team grants

**Status:** proposed
**Date:** 2026-12-15
**Area:** protocol

## Context

[ADR 0050](0050-plugin-external-auth-capability.md) lets a plugin assert an identity through a webhook and permits email linking for members. A plugin that now influences administration and shared descendants would inherit the ability to select an existing account and overwrite independent permissions. A single unit role cannot explain which grants should survive removal.

## Decision

For v2 replace the public webhook login directive, automatic linking and member-only provisioning rule of 0050. Retain its capability check and host-only session issuance. An instance operator binds approved adapter code to one issuer and tenant. A private typed exchange supplies verified facts for a host-owned browser attempt. Only the host admits, links, assigns roles and records source-specific grants at successful sign-in. Reserve trust and recovery for independent local authority, even with tenancy off. A mapped administrator can never qualify by role projection.

Upgrading alone must preserve existing startup, data, settings, identities and access across all supported authentication modes. Require additive, retry-safe expansion. An unsupported SSO transition blocks only opt-in. Escalate any unavoidable incompatibility for explicit maintainer review before proceeding.

Propose a separate operator cutover after additive upgrades, per-account readiness checks and rehearsal. Until then keep v1 behavior and sessions intact. Switch the login gate and browser generation atomically. Do not serve both protocols together. Preserve account IDs through local credential enrollment and explicit member connection.

Give managed administration and unit grants the same proposed eight-hour deadline from verified sign-in across all credentials. Check validity at use. Invalidate the affected binding on policy change and invalidate user grants on disable. Stored provenance can outlive authorization.

## Consequences

Only the activated mode rejects legacy assertions. Passwordless legacy accounts require attended remediation before the switch. Privileged users remain local. Policy edits require fresh SSO for affected users, including members whose rules did not change. Operators must retain local access, plan migration and handle offboarding between logins. Native adapters remain trusted code. Separate records enable downgrade without guessing provenance and preserve the [maintainer boundary](2026-12-11-workspace-maintainer-management.md).

## Alternatives Considered

- Extending the unbound webhook header preserves old clients but leaves a policy bypass and exposes authorization data to HTTP intermediaries.
- Writing the strongest role into manual membership loses lower independent grants and makes removal destructive.
- Switching during schema expansion strands legacy users before v2 is usable. A coordinated activation costs a maintenance window but allows preflight and restoration.
- Limiting only SSO sessions leaves local sessions and PATs with potentially permanent managed administration after denial.
- Checking the IdP on every request couples availability to a provider and needs long-lived credentials. Login snapshots trade prompt revocation for explicit local controls.
