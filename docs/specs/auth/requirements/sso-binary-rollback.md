---
status: active
system: auth
created: 2026-12-26
owners:
  - kandev
---

# Binary rollback before Team SSO preparation

An operator can try a new binary and return to v0.110.0 on the same live database while storage remains at 1/1. Legacy includes password and personal access token (PAT) use and external login through the existing plugin. Pairs give the auth and grant schema versions in that order. Preparation ends v0.110.0 compatibility on v1/v1. Previously expanded pairs are already outside that promise. Only 3/2 is prepared for staging. Activation changes who may sign in.

### REQ-AUTH-ROLLBACK-001: Ordinary operation

- **AC-AUTH-ROLLBACK-001.1:** Fresh and populated v1 SQLite and PostgreSQL installations remain v1 compatible through startup, restart and interrupted startup retry with auth off, local auth or legacy plugin login, across supported tenancy settings. Installing an inactive adapter, opening settings or sending a draft request cannot prepare storage. Setup, settings, identities, sessions and roles survive.
- **AC-AUTH-ROLLBACK-001.2:** Manual and inherited access, member lists, assignments, notifications, permitted writes and cleanup continue to work. A foreign tenant gains nothing. Retained managed references still prevent destructive deletion. An inactive source never confers access. Unknown or inconsistent authorization state fails closed.
- **AC-AUTH-ROLLBACK-001.3:** On each engine the released binary, candidate, same released binary and same candidate run in sequence against one database. The original PAT and original browser session independently reach the original user's data at every step. Writes made under each binary remain visible after subsequent switches without restore, reset, setup, token replacement or another login.

### REQ-AUTH-ROLLBACK-002: Deliberate preparation and recovery

- **AC-AUTH-ROLLBACK-002.1:** Only an authorized offline instance operator can prepare or repair storage after confirming the exact target, accepting the compatibility boundary and verifying an isolated restore of a current backup. Missing, stale, mismatched or unrestorable backups block writes. Operators receive offline recovery instructions separate from activation. Busy or unavailable storage, cancellation and precommit failure leave it unchanged and retryable. After commit a lost response and retry produce one prepared result. Preparation preserves mode, credentials, sessions, grants and data and never activates login.
- **AC-AUTH-ROLLBACK-002.2:** Valid populated legacy 2/2 and 3/2 installations retain their exact storage versions, sessions, PATs, plugin login, user data, writes and deletion protections across ordinary restarts without maintenance. Only 3/2 permits staging. Known interrupted legacy expansions have an offline forward path even when normal startup cannot complete. Production refuses active mode on every shape, including 3/2, preserving the data without fallback or activation. Operators can distinguish ready, recovery required and unsupported states with safe next steps. Unknown versions, inconsistent shapes or modes cannot silently migrate, grant access or revert to legacy login.
- **AC-AUTH-ROLLBACK-002.3:** On desktop and phone, unprepared users retain legacy sign-in and receive no Team SSO editor. Direct or stale requests cannot stage changes. After preparation only eligible local operators can stage and reload disabled drafts. Existing drafts survive restart and confer no approval, access or deletion hold.

## Exclusions

No downgrade of expanded databases, activation, provider work, deployment, or general guarantee about arbitrary releases. See [Team SSO](team-sso.md) for the separate cutover contract.

## Implementation Plans

- [Binary rollback](../../../plans/sso-binary-rollback/plan.md)
