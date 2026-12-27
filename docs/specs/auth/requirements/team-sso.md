---
status: draft
system: auth
created: 2026-12-15
owners:
  - kandev
---

# Shared sign-in and team access

An operator connects a shared deployment to a trusted identity provider. A managed grant comes from one configured group rule. Manual grants remain under local control. A complete group set is an authoritative snapshot for the configured rules, including a known empty set.

Coverage approval records the operator's confirmation that the selected claim
source can report membership for each exact group used by the policy. A
complete snapshot for one person can contain any subset of those groups.

## Requirements

### REQ-AUTH-SSO-001: Verified identity

- **AC-AUTH-SSO-001.1:** After activation, only an explicitly trusted active adapter can start sign-in or supply a verified identity for its assigned issuer. Legacy assertions, invalid responses, missing or incomplete groups and unavailable providers give no new access and leave existing credentials and grants intact.

### REQ-AUTH-SSO-002: Admission and recovery

- **AC-AUTH-SSO-002.1:** After local setup, a verified, admitted subject can join the configured active organization as a member or mapped administrator. Only an authenticated user who proves control of both accounts can connect an existing eligible account. Matching email alone, foreign or disabled accounts, stale callbacks and replay cannot change identity, session or access.
- **AC-AUTH-SSO-002.2:** Operators retain a tested local password path through outages and policy mistakes. Concurrent administration cannot remove the last usable recovery authority. SSO cannot grant instance operator rights, control recovery accounts or reopen setup.
- **AC-AUTH-SSO-002.3:** With Organizations off, only an active independent password administrator authenticated locally can administer SSO. With Organizations on, independent local instance authority is required. A mapped administrator cannot manage provider trust, policy, boundary settings or recovery, even by direct request or through another credential.

### REQ-AUTH-SSO-003: Independent unit access

- **AC-AUTH-SSO-003.1:** A mapped maintainer can author team workflows in current and future descendant workspaces. Moving a workspace out removes that inherited path. Neither administrative status alone nor the mapping confers ownership, protected configuration control or new access to personal, unrelated or foreign workspaces.
- **AC-AUTH-SSO-003.2:** The strongest valid direct, manual or inherited grant wins. Removing or lowering one source preserves every other source and exposes the remaining maximum. Existing manual memberships survive upgrade unchanged. An expired, revoked or out-of-scope managed grant contributes no authority. The resulting access agrees across workspace lists, direct access, unit membership, assignment eligibility and workspace event audiences. A retained managed grant or a current rule target, including a rule with no matching members, blocks deletion of the unit and its tenant before any workspace, membership, account or secret is removed. The refusal explains how an authorized local operator can clear the selected reference and retry. Clearing it preserves unrelated sources and manual grants. Once tenant deletion starts, sign-in or a policy edit cannot create new references to that tenant, including during an interrupted deletion and retry.

### REQ-AUTH-SSO-004: Refresh and offboarding

- **AC-AUTH-SSO-004.1:** A successful SSO sign-in applies the complete verified group set to the current policy and replaces only this subject's managed roles and grants for this binding. Repeat login is idempotent for access. An admitted sign-in with a complete empty set removes all managed access for that subject and binding. Missing, incomplete or invalid groups, denied admission, interruption before commit or write failure leave prior access and credentials intact and issue no new session. An earlier attempt cannot overwrite a more recent successful result, including across browsers.
- **AC-AUTH-SSO-004.2:** Operators can distinguish successful refresh, denial and failure without inspecting private claims. A success is recorded with the access changes and new session. Previously issued credentials and open subscriptions cannot retain removed privileges. Before another login, a local operator can revoke a selected link's managed access or disable a departed user and stop all of that user's session and token access. An in-flight sign-in begun before revocation cannot restore the removed access.
- **AC-AUTH-SSO-004.3:** Managed administration and unit access expire across password sessions, SSO sessions, tokens and open subscriptions eight hours after verified sign-in at the latest. Denial, outage, inactivity and local use cannot extend access. Policy changes including mapping deletion revoke the binding's existing managed authority immediately. The host requires live configuration to match approval and suspends the binding before changing an approved setting or secret, including a replacement in the same slot. A failed write after suspension leaves fresh approval required. Disabling and re-enabling a user or provider cannot resurrect grants. Independent manual and direct rights remain subject to normal account eligibility.

### REQ-AUTH-SSO-005: Operator and member experience

- **AC-AUTH-SSO-005.1:** On desktop and phone, unprepared storage hides the editor and denies direct requests. Only an independent local
  operator on prepared 3/2 storage can view and edit binding policy, inspect the canonical callback,
  and check local recovery readiness. Admission requires at least one group
  or exact email domain, with both classes required when configured. An
  organization administrator rule applies only to admitted members. A unit
  rule assigns viewer, collaborator or maintainer to a standard unit in the
  binding's scope. Invalid, stale or failed saves retain nonsecret edits with
  an actionable error. A saved draft survives reload and leaves sign-in,
  access and sessions as they were.
- **AC-AUTH-SSO-005.2:** Both layouts offer approved sign-in and explicit
  connection from the eligible member's own Security settings. Connection
  requires fresh local password proof and provider confirmation. A successful
  connection preserves the account and session and explains that a fresh SSO
  sign-in is required for managed access. Cancellation, expired or stale
  attempts, denial and provider outage give a localized recovery path without
  revealing other accounts or credentials. Password sign-in remains reachable
  and follows the existing local recovery rules.
- **AC-AUTH-SSO-005.3:** Before approving a binding, the operator reviews the
  exact combined set of admission, administrator and unit-rule group IDs and
  confirms the configured source covers it. Saving a changed set on a live
  binding immediately suspends its sign-in and managed authority. The operator
  sees added and removed IDs before saving and must explicitly reapprove the
  current set with fresh local proof. An edit that leaves the group set intact keeps valid
  coverage approval and still revokes prior managed authority when policy
  changed. A stale approval or earlier callback cannot restore access, and
  reapproval requires members to sign in again to receive managed access.
- **AC-AUTH-SSO-005.4:** Unit managers can see editable manual and read-only
  managed memberships independently, including when both apply to the same
  person. They can see the effective role, last successful refresh, deadline,
  and expired or revoked status after reload. An operator sees the scope and
  immediate effect before applying a live policy change, disabling the binding,
  or revoking a selected link's managed access. These actions preserve
  independent manual rights. At the deadline the displayed effective role
  reflects the remaining eligible sources. The UI explains the eight-hour
  limit and that a provider change may take until the next successful sign-in,
  expiry or local revocation to take effect.
- **AC-AUTH-SSO-005.5:** In every supported locale, users can complete the
  permitted flows on desktop and phone. Labels and status use text, announced
  results and field errors identify the next action, and keyboard and touch
  users can reach and dismiss editors and confirmations with predictable focus.
  Long text or identifiers wrap without hiding controls or requiring
  horizontal page scrolling.

### REQ-AUTH-SSO-006: Supported rollout

- **AC-AUTH-SSO-006.1:** On desktop and phone, an operator can save and reload
  the official OIDC adapter's issuer, client ID, optional scopes, explicit
  group source and coverage confirmation. The secret stays write-only.
  Invalid settings identify a correction or retry without enabling sign-in.
  Installation and draft saves preserve existing access. Only a compatible
  host and explicitly approved binding can use verified issuer-bound results.
  Require a complete group set from the selected source, including a known
  empty set. Missing confirmation, uncertain coverage, invalid tokens and
  incompatible hosts stop sign-in without fallback. A source confirmation
  alone never approves policy. Changing approved settings, replacing the
  bound secret or changing the exact policy group set suspends sign-in and
  invalidates pending attempts until fresh explicit approval. With the
  correct credential, admitted members immediately receive mapped access
  to descendant workspaces. A missing, unrelated or replaced credential
  removes managed reach while preserving independent manual rights.
  Reapproval alone restores no managed access. A fresh successful sign-in
  is required.
- **AC-AUTH-SSO-006.2:** An operator can follow a rehearsed installation, upgrade, restore and offboarding procedure on SQLite and PostgreSQL. Okta members receive shared maintainer access and a smaller group also manages the organization. Provider support claims require recorded provider evidence.
- **AC-AUTH-SSO-006.3:** Intermediate upgrades and unactivated installations retain current login behavior and sessions. Offline storage preparation keeps legacy mode, credentials and browser sessions unchanged. Only an explicit operator cutover after a successful rehearsal can replace legacy sign-in and require browser reauthentication once. Failed preparation changes no login mode. A retry after lost confirmation cannot repeat invalidation or reopen legacy entry points.
- **AC-AUTH-SSO-006.4:** Activation is blocked until every active legacy user has a proven independent sign-in path. Remediation preserves account IDs, manual grants and ownership. Eligible members connect explicitly after migration. Privileged and ineligible accounts keep local access without automatic linking or role changes.
- **AC-AUTH-SSO-006.5:** Every intermediate and final upgrade, restart and interrupted upgrade retry preserves startup, setup state, settings, credentials, sessions, legacy plugin login, user identities and links, roles, manual grants, workspace access and existing data by default. Ordinary startup may initialize only missing SSO structures at version 1. It preserves legacy 1/1, 2/2 and 3/2 unchanged. Only 1/1 supports a return to v0.110.0 on the same live database with the original session, PAT and intervening writes. This applies to populated SQLite and PostgreSQL installations with authentication off, local authentication or legacy SSO, including supported tenancy modes. Only the explicit offline preparation in AC-AUTH-SSO-006.6 can expand a supported legacy storage profile to 3/2. It keeps legacy login and existing credentials and sessions. No operator must configure SSO, repeat setup or sign in again because of an upgrade, aside from the one-time browser reauthentication required by the explicit cutover in AC-AUTH-SSO-006.3.
- **AC-AUTH-SSO-006.6:** An unsupported or failed opt-in explains the blocker and recovery steps. Existing users keep their prior login and access if the switch did not commit. Before explicit offline storage preparation, verify a private backup by restoring it in isolation and comparing the target schema and rows. Require stopped writers, exact target confirmation and acknowledgement that official v0.110.0 cannot start a 3/2 database, even before activation. Preparation is atomic and leaves legacy mode and credential validity unchanged. A failed pre-commit preparation leaves the original database unchanged. If post-commit verification or later startup fails, keep writers stopped and inspect the receipt and database. Repair forward or restore the verified matching backup only after confirming that no later writes need to be preserved. An isolated restore can recover the verified pre-switch installation without data or access changes when a committed switch cannot be brought into service.

## Exclusions

No first-admin SSO, automatic email linking, invitation redemption, password shutdown, multi-organization provisioning, SAML, continuous sync, SCIM, IdP logout, instant remote revocation or general release system redesign.

## Implementation Plans

- [Team SSO](../../../plans/team-sso/plan.md)
