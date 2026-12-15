---
created: 2026-12-15
status: implemented
requirements:
  - REQ-INTEGRATIONS-JIRA-SCOPED-API-TOKEN-001
system_design:
  - ../../specs/integrations/system-design/jira-scoped-api-token.md
legacy_specs: []
---

# Implementation Plan: Jira Scoped API Token Routing

## Overview

Route Jira Cloud `api_token` requests through the Atlassian API gateway when
the saved token is a scoped token, preserving every existing auth method and
link shape. This is a focused backend compatibility fix in one production file
plus package-local HTTP tests and the delivery documentation package.

## Scope

In scope: `apps/backend/internal/jira/cloud_client.go`,
`apps/backend/internal/jira/cloud_client_scoped_token_test.go`, this plan and
its work order, the requirement and system-design pair, and the Jira section
of `docs/public/integrations.md`.

Excluded: UI changes, new auth methods, config fields, persistence changes,
HTTP API changes, OAuth policy, retries, fallback gateway hosts, and E2E or
screenshot gates.

## Root cause and evidence

Atlassian service accounts can only mint scoped API tokens (`ATSTT` prefix).
Jira rejects those tokens at the site URL with 401
`Client must be authenticated to access this resource` and header
`X-Seraph-Loginreason: AUTHENTICATED_FAILED`. The same trimmed token returns
200 on `api.atlassian.com/ex/jira/<cloudId>/rest/api/3/myself`, where
`<cloudId>` comes from `<siteUrl>/_edge/tenant_info`. A token stored with
surrounding whitespace also fails Basic auth. Kandev previously always called
the site URL and never trimmed the saved secret.

## Technical approach

`NewCloudClient` trims the secret and marks Cloud `api_token` clients whose
token starts with `ATSTT` as scoped. Scoped clients resolve the cloud ID once
from the unauthenticated tenant-info endpoint and cache
`gatewayBaseURL + "/ex/jira/" + url.PathEscape(cloudId)`. `doOnce` builds REST
requests against that base; `issueToTicket` keeps using the site URL. Errors
from resolution are returned and not cached. No other production boundary
changes.

| Configuration | Route | Required behavior |
| --- | --- | --- |
| Cloud `api_token`, `ATSTT` prefix | `api.atlassian.com/ex/jira/<cloudId>` | Same Basic auth and REST paths; cloud ID resolved once and cached; ticket links stay on site URL |
| Cloud `api_token`, classic/non-scoped | Configured site URL | No tenant-info request; existing behavior unchanged |
| PAT, session cookie, OAuth, Server/DC | Existing transport | Unchanged |

## Tests

All new cases live in
`apps/backend/internal/jira/cloud_client_scoped_token_test.go` using `httptest`
and `NewCloudClient` with synthetic tokens.

| AC suffix | Test | Evidence |
| --- | --- | --- |
| `.1`, `.3`, `.5` | `TestCloudClient_ScopedAPIToken_RoutesViaGateway` | Gateway path and Basic auth with trimmed scoped token; tenant-info called without Authorization; ticket URL uses site URL |
| `.1` | `TestCloudClient_ScopedAPIToken_CachesCloudID` | Tenant-info requested once across repeated calls |
| `.4` | `TestCloudClient_ScopedAPIToken_CloudIDResolutionFailure` | 500, invalid JSON, and empty cloudId fail with diagnostic and zero gateway calls; later retry succeeds |
| `.2` | `TestCloudClient_ClassicAPIToken_DoesNotResolveCloudID` | Classic token uses site URL and never requests tenant-info |
| `.3` | `TestCloudClient_APIToken_TrimsSecretWhitespace` | Classic token with surrounding whitespace uses trimmed Basic auth |
| `.1`, `.4` | `TestCloudClient_ScopedAPIToken_WaiterHonorsContext` | Canceled waiter returns promptly while the leader lookup is in flight; leader completion caches the base |
| `.1` | `TestCloudClient_ScopedAPIToken_WaiterSharesResolution` | Concurrent caller shares one successful lookup |

## E2E boundary and documentation impact

The new tests exercise the real HTTP client boundary through local servers.
No UI files change, so no Playwright E2E or screenshots are required. Public
Jira integration documentation updates the API-token row and adds one sentence
about scoped-token gateway routing.

## Work orders

- [x] [Task 01: Route scoped tokens via gateway](task-01-scoped-token-routing.md) (`done`, wave 1, no dependencies)

## Verification strategy

Run the owning Jira package with race detection, `go vet`, scoped Go lint, spec
and plan validators, public-doc validation, harness lint, and `git diff
--check` from the repository root. Record actual outcomes in the work order.
