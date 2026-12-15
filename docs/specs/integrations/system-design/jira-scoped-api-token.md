---
status: current
system: integrations
requirements:
  - REQ-INTEGRATIONS-JIRA-SCOPED-API-TOKEN-001
---

# Jira Scoped API Token System Design

## Purpose and boundaries

Integration owns the Jira Cloud `api_token` REST transport in
`apps/backend/internal/jira/cloud_client.go`. Scoped API tokens, which are the
only tokens service accounts can create, authenticate only against the
Atlassian API gateway. This design routes those tokens through the gateway
without adding an auth method, config field, API shape, persistence change, or
UI change.

## Requirement mapping

| Requirement | Design sections |
| --- | --- |
| `REQ-INTEGRATIONS-JIRA-SCOPED-API-TOKEN-001` | [Token detection and routing](#token-detection-and-routing), [Cloud ID resolution](#cloud-id-resolution), [Failure and security](#failure-and-security), [Verification boundary](#verification-boundary) |

## Token detection and routing

`NewCloudClient` trims surrounding whitespace from the secret before storing
it. A client is `scoped` when the normalized instance is Cloud, the auth method
is `api_token`, and the trimmed secret has prefix `ATSTT`. Classic tokens
(`ATATT...`) and every other auth method keep using `siteURL` unchanged.

`CloudClient` gains a `gatewayBaseURL` defaulting to
`https://api.atlassian.com`, plus a mutex-guarded `scopedBaseURL` cache. For
scoped clients, `requestBaseURL` resolves and caches
`gatewayBaseURL + "/ex/jira/" + url.PathEscape(cloudID)`. `doOnce` builds every
REST request against that base while `authorize`, error handling, redirect
policy, body limits, and redirect suppression stay unchanged. `issueToTicket`
continues to use `siteURL` for `/browse/<key>` links.

## Cloud ID resolution

The first scoped request performs an unauthenticated
`GET <siteUrl>/_edge/tenant_info` with the client's existing HTTP client,
`Accept: application/json`, and the Kandev user agent. No `Authorization` or
cookie header is sent. A 2xx JSON body must contain a non-empty `cloudId`;
otherwise the request fails with a diagnostic naming the site URL and the
cause. The resolved gateway base is cached under `scopedMu`. Concurrent first
requests share one in-flight resolution through a done channel: the leader
performs the lookup while waiters select on that channel and their own context,
so a canceled waiter returns its context error promptly. When the leader
succeeds, waiters observe the cached gateway base without a second lookup; when
the leader fails, the next caller retries resolution.

## Failure and security

Transport, non-2xx, invalid JSON, and missing `cloudId` errors are returned to
the caller and never cached, so the next request retries resolution. When
resolution fails, no request is sent to the gateway. The gateway host comes
only from the package constant (or the unexported test seam), never from user
input or the `tenant_info` response; the cloud ID is path-escaped. Redirects
remain disabled by the shared HTTP client.

## Verification boundary

New same-package `httptest` tests in
`cloud_client_scoped_token_test.go` exercise the real client: scoped routing
and Basic auth, site URL ticket links, cloud ID caching, resolution failure and
retry, classic token routing without `tenant_info`, and whitespace trimming.
No browser, UI, persistence, or E2E gate applies.
