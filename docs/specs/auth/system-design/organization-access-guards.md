---
status: current
system: auth
requirements:
  - REQ-AUTH-ORG-GUARDS-001
---

# Organization access safeguards design

## Purpose and boundaries

Authentication owns valid sign-in states and operator identity. Runtime flags
resolve configuration and the organization service owns lifecycle writes.

## Requirement mapping

| Requirement | Design section |
| --- | --- |
| REQ-AUTH-ORG-GUARDS-001 | [Flag transitions](#flag-transitions) and [Operator actions](#operator-actions) |

## Flag transitions

Use one pure check for the pair of booleans. Run it in backendapp immediately
after applying startup overrides, before tenancy setup and serving. Move the
earlier check so a persisted authentication setting can satisfy an explicit
Organizations setting. Keep environment, database, profile precedence.

For AC-AUTH-ORG-GUARDS-001.1, serialize the two related override operations
through the runtime flag store. Read both overrides and validate the proposed
set or reset using the existing resolution logic within the write transaction.
PostgreSQL uses an explicit read-committed transaction so a waiting writer sees
the winner's committed overrides even when the database default is repeatable
read. Preserve existing permission and environment lock checks. Return HTTP 409
with a stable dependency error for invalid pairs. No schema change is needed.

Feature Toggles checks the draft values, shows a localized inline explanation
near the dependent switch and blocks invalid saves. For two changes, save
authentication first when enabling and organizations first when disabling.
Stop on failure and reload saved state so partial success stays visible.
Keep restart guidance and wrap text at phone widths.

For AC-AUTH-ORG-GUARDS-001.2, log both feature names on invalid startup and
exit before accepting traffic. Explain how to temporarily force Organizations
off, enable authentication, restart, and remove the temporary override.
Never silently disable authentication or rewrite stored preferences.

## Operator actions

For AC-AUTH-ORG-GUARDS-001.3, after operator authorization compare the target
with the authenticated identity's organization ID before any rename, suspend
or delete write. Reject self-suspension and self-deletion with HTTP 409,
including a combined rename and suspend. Preserve standalone rename and
existing denial for non-operators. Never infer identity from the default badge.

Organizations uses current organization data to disable those actions and
shows a localized reason next to the controls in both layouts. Keep controls
unavailable while identity loads. A stale page receives the same explanation
on conflict and refreshes the list. Record rejected action type without
credentials or account details.

## User administration

For AC-AUTH-ORG-GUARDS-001.4, use the authenticated caller’s organization
for ListUsersByOrg, invite listing and revocation, and for role and status
updates whenever tenancy is active. Reject missing scope before lookup. Treat
foreign accounts and invites as absent and leave sessions, tokens and invites
untouched. Resolve omitted role/status fields from the row read under the same
transaction lock as the update, so concurrent partial updates cannot overwrite
each other, then guard the last active admin and revoke credentials from the
committed result. Serialize concurrent demotions within that organization. Use
the existing unscoped path only when the feature is off, including after a
prior enabled boot.

The Users page derives rows and self-action availability from that scoped
response. Refresh stale rows after a missing target. Keep the existing empty
and error states on both layouts. Do not log account lists or email addresses.

## Related decisions

- [Opt-in authentication](../../../decisions/2026-07-24-opt-in-authentication.md)
