---
status: active
system: integrations
created: 2026-12-15
owners:
  - kandev
---

# Jira Scoped API Token Requirements

## Overview

Atlassian service accounts can only mint scoped API tokens, and scoped tokens
authenticate only against the Atlassian API gateway rather than the site URL.
Integration owns the Jira Cloud `api_token` transport so users can connect a
service account without changing the configured site URL or choosing a new
authentication method.

## Requirements

### REQ-INTEGRATIONS-JIRA-SCOPED-API-TOKEN-001: Scoped API token gateway routing

**Intent:** Make Jira Cloud `api_token` connections work with scoped API tokens
(including service-account tokens) while preserving existing credential
behavior.

**User story:** As a Jira administrator connecting a service account, I want
Kandev to accept the scoped API token and site URL so the integration can read
and update Jira work.

#### Acceptance criteria

- **AC-INTEGRATIONS-JIRA-SCOPED-API-TOKEN-001.1:** When a Jira Cloud `api_token`
  connection uses a token with the `ATSTT` prefix, Kandev shall send REST
  requests to `https://api.atlassian.com/ex/jira/<cloudId>` with the same Basic
  authentication and REST path the integration already uses, resolving
  `cloudId` from `<siteUrl>/_edge/tenant_info`.
- **AC-INTEGRATIONS-JIRA-SCOPED-API-TOKEN-001.2:** Classic and other
  non-scoped `api_token` tokens, OAuth, session-cookie, PAT, and Server/Data
  Center connections shall retain their existing endpoints and headers, and no
  `tenant_info` request shall be made for classic tokens.
- **AC-INTEGRATIONS-JIRA-SCOPED-API-TOKEN-001.3:** Surrounding whitespace on a
  saved Jira secret shall be ignored for authentication on test-connection and
  runtime requests.
- **AC-INTEGRATIONS-JIRA-SCOPED-API-TOKEN-001.4:** A failed cloud ID resolution
  shall return a diagnostic error and make no gateway request; a later request
  shall retry resolution instead of reusing the failure.
- **AC-INTEGRATIONS-JIRA-SCOPED-API-TOKEN-001.5:** Ticket URLs returned to
  users shall remain on the configured site URL
  (`<siteUrl>/browse/<key>`) when gateway routing is active.

## Out of scope

No new authentication methods, UI changes, cloud ID persistence, retries,
fallback hosts, or OAuth policy changes.
