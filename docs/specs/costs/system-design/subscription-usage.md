---
status: draft
system: costs
requirements:
  - REQ-COSTS-SUBSCRIPTION-USAGE-001
---

# Subscription usage cache system design

## Purpose and boundaries

The costs system owns how subscription utilization readings are fetched, cached,
paced, and degraded. This design covers the `internal/agent/usage` provider
clients and the shared `UsageCache` in front of them.

Adjacent contracts this design uses but does not own:

- Agent profile identity and credential paths belong to the
  [agent system](../../agents/README.md).
- Office utilization display consumes a reading but owns its own presentation.
  The reading's freshness contract is defined here.

## Requirement mapping

| Requirement | Design sections |
| --- | --- |
| `REQ-COSTS-SUBSCRIPTION-USAGE-001` | Data and contracts, control flow, failure and recovery |

## Components and responsibilities

- `ClaudeUsageClient` and `CodexUsageClient` fetch one provider reading. On a
  non-OK response they return a typed status failure carrying the HTTP status
  and the provider's `Retry-After` hint rather than an opaque message string.
- `hostusage.Adapter` owns the host CLIs' subscription login files
  (`~/.claude/.credentials.json` and `~/.codex/auth.json`). It reads the
  backend host account, performs Claude's expiry-margin refresh and Codex's
  single rejected-token rotation, and writes rotated grants back atomically
  while preserving unknown fields. Quota clients receive access-only
  resolvers: the access value, plan, and account metadata cross that boundary,
  while credential-file reads, refresh grants, and writeback stay inside the
  adapter.
- `UsageCache` coalesces concurrent fetches per key, keeps the last success and
  the last failure independently, and applies the backoff and stale policy.

## Data and contracts

- `ProviderUsage.Stale` marks a preserved success served while a provider
  refuses a refresh; `FetchedAt` still records when the reading was taken.
- A provider status failure exposes `StatusCode()` and `RetryAfter()`, so the
  cache follows the provider's own pacing without parsing message strings.
- A `Retry-After` hint is accepted as delta-seconds or an HTTP-date and clamped
  to 15 minutes. Positive decimal seconds above the integer parser's range also
  reach this cap; malformed and negative values remain unreadable hints.
- A nil reading from a fetch function is stored as a negative-cache entry and
  reused while it is within the caller's age bound, but it is never cloned as a
  stale success.
- While a key is in backoff, a real (non-nil) preserved success younger than 30
  minutes is served as `Stale` even beyond the caller's age bound; otherwise
  `GetOrFetchWithin` serves a cached value only within the caller's age bound.
  The backoff failure policy is checked before ordinary freshness, so a longer
  caller age bound cannot bypass the stale limit or hide a cached failure.

## Control flow

1. A caller asks the cache for a key within a caller-chosen age bound.
2. A fresh success or an in-window negative entry is returned immediately.
3. Otherwise a per-key lock serializes one fetch; concurrent misses coalesce.
4. On a non-OK response the client returns the typed status failure.
5. The cache records the failure beside any preserved success and holds the key
   in backoff: a provider hint wins, otherwise an exponential 429 window
   (15-second base, 15-minute cap), otherwise the 15-second base window.

## Failure and recovery

- A decoded TeamClaude pool with no usable accounts carries a shared error
  identity. During its negative window the cache returns that capacity error
  before considering stale fallback, preserving the control plane's explicit
  no-capacity evidence. Ordinary transport or HTTP failures remain degradable.
- Otherwise, a preserved success younger than 30 minutes is served as `Stale`, so a caller
  keeps a real reading instead of an unactionable error.
- A preserved success at least 30 minutes old, or no usable (non-nil) preserved
  success, reports the provider error.
- A failed refresh returns the provider error and never a nil success, except
  when a real preserved success younger than 30 minutes is available: then that
  reading is served as `Stale`, including when the entry's only other success was
  an expired nil negative-cache entry.
- A caller cancellation does not poison the cache; that failure is not recorded.

## Persistence

The cache is in-memory only; a backend restart causes one fresh fetch per key.
No usage reading is persisted to SQLite.

## Security

Usage requests carry the access value returned by the backend host-usage
credential adapter. Provider clients and their callers receive no credential
path and no refresh grant, and they never read a sandbox or workspace
credential fixture. The adapter owns refresh and writeback; a rotation is
written only while the host file still matches the observed snapshot, so a
newer host CLI login wins. The cache stores only the reading, never the
credential or token, and provider error bodies are not included in returned
errors.

## Observability

Backoff, stale-service, and reported-error outcomes are visible from the cache
entry state. No new metric or log label carries a credential, task, or session
identifier.

## Related decisions

None.

## Current consumer scope

`backendapp.usageProviderAdapter` selects the quota source from the authorized
registered agent profile and the backend host account. It constructs one
`hostusage.Adapter` for the backend process home and injects its access-only
resolver into the Claude and Codex clients. Direct provider cache keys include
the provider and credential-source path, so profiles using the same host login
share a cache entry and backoff. Re-registering a client does not invalidate
that entry, and credential contents are not part of the key. `Invalidate`
explicitly clears a key; it has no current production caller. The explicit
loopback TeamClaude resolver remains credential-free and never invokes the
host-usage adapter.

The Office agent utilization handler serializes `ProviderUsage` directly, so
`stale` and the original `fetched_at` are present in its JSON response. The web
`ProviderUsage` type and utilization bars do not currently interpret `stale`;
this backend change does not claim a visible stale badge.
`UsageService.IsPotentiallyRateLimited` evaluates the preserved real windows,
but has no current production caller, so scheduler deferral is not implemented
by this change.

The web `getAgentUtilization` helper currently has no production caller. The
Office page renders utilization bars only when `agent.utilization` is already
populated, and the ordinary agent DTO mapping does not populate this field.
The explicit utilization HTTP endpoint is the concrete transport for this cache
contract; this change does not claim overview polling or a scheduler rollout.
