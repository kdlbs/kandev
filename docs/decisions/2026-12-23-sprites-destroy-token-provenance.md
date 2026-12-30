# ADR-2026-12-23-sprites-destroy-token-provenance: Use resource-bound credentials for Sprites destruction

**Status:** accepted
**Date:** 2026-12-23
**Area:** backend

## Context

The executor profile can change after a Sprites sandbox is created. The
session's `executors_running` row may be removed when the session is no longer
resumable, while the task environment and sandbox remain. A literal profile
token has no secret reference to retain on that row. Using the current profile
token after the running row disappears can address a different Sprites account;
its 404 does not prove that the sandbox is absent. Cached tokens can also
survive a failed destroy and be reused when the execution identity is empty.

## Decision

When the sandbox was created with a secret-store reference for its encrypted
token, persist that reference on its task environment. Do not persist a literal
token there or expose the reference through the task environment API.
At destroy, resolve resource-bound metadata first, including matching
running-row metadata for older environments. If a recorded secret is no longer
available, use the cache only for the same non-empty execution ID, then use an
explicitly marked current-profile fallback. A typed provider 404 or exact
provider error `sprite not found` proves absence only when destroy used
resource-bound metadata. The same response from the current-profile fallback
is ambiguous and keeps the environment record with a cleanup error. Do not
cache tokens under an empty execution ID, and evict a cached token on every
failed destroy so the next attempt resolves supplied metadata again.

## Consequences

- A profile switch cannot silently redirect destructive cleanup to another
  Sprites account.
- A task environment retains the resource's secret reference after a
  non-resumable session's running row is deleted.
- A profile-fallback 404 stays visible and retryable when no resource-bound
  credential reference is available.
- A corrected referenced secret is re-resolved for a retry.
- If a referenced secret was deleted, a same-execution cached token or the
  current profile fallback can still release the sandbox. A 404 from the
  profile fallback keeps the environment record for retry.
- Provider error classification remains narrow; ambiguous and authorization
  errors keep the environment record for recovery.
- Tests use fake Sprites servers and do not prove behavior against a live
  provider account.

## Alternatives Considered

- **Use the profile's latest token first:** rejected because the profile may now
  identify a different account from the sandbox's owner.
- **Keep the reference only in `executors_running`:** rejected because session
  cleanup removes that row while the task-owned sandbox can remain.
- **Treat profile-fallback 404 as proof of absence:** rejected because an
  account-scoped 404 can refer to the wrong Sprites account.
- **Persist literal token values on the task environment:** rejected because
  the environment needs only an encrypted secret reference for later cleanup.
- **Treat any `not found` text as success:** rejected because permission and
  unrelated provider errors can contain those words without proving absence.
