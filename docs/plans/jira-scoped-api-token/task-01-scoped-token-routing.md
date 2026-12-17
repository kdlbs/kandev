---
id: "01-scoped-token-routing"
title: "Route scoped tokens via gateway"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-INTEGRATIONS-JIRA-SCOPED-API-TOKEN-001
acceptance_criteria:
  - AC-INTEGRATIONS-JIRA-SCOPED-API-TOKEN-001.1
  - AC-INTEGRATIONS-JIRA-SCOPED-API-TOKEN-001.2
  - AC-INTEGRATIONS-JIRA-SCOPED-API-TOKEN-001.3
  - AC-INTEGRATIONS-JIRA-SCOPED-API-TOKEN-001.4
  - AC-INTEGRATIONS-JIRA-SCOPED-API-TOKEN-001.5
system_design:
  - ../../specs/integrations/system-design/jira-scoped-api-token.md
---

# Task 01: Route Scoped Tokens via Gateway

## Summary

Detect scoped Jira Cloud API tokens in `CloudClient`, resolve the site cloud
ID, route REST requests through the Atlassian API gateway, and trim surrounding
whitespace from saved secrets while preserving existing auth paths and ticket
links.

## In scope

- `apps/backend/internal/jira/cloud_client.go`
- `apps/backend/internal/jira/cloud_client_scoped_token_test.go`
- Delivery docs in `docs/plans/jira-scoped-api-token/`, the Jira scoped-token
  requirement and system design, and `docs/public/integrations.md` Jira
  section.

## Out of scope

No UI, new auth method, config or persistence change, OAuth policy, retry
framework, fallback gateway host, new browser test, or screenshot work.

## Acceptance

1. Scoped tokens route to `api.atlassian.com/ex/jira/<cloudId>` with the same
   Basic auth and REST paths, resolving the cloud ID from tenant info once.
2. Classic tokens and all other auth modes keep their existing endpoints and
   headers without requesting tenant info.
3. Surrounding secret whitespace is trimmed for authentication.
4. Resolution failures return diagnostics without gateway calls and retry on
   the next request.
5. Ticket URLs stay on the configured site URL.

## Dependencies and execution barrier

None. Implemented in the primary session; verification commands below run from
the repository root.

## Verification

```bash
(cd apps/backend && go test -race -trimpath -tags fts5 -count=1 -timeout 5m ./internal/jira)
(cd apps/backend && go vet ./internal/jira)
scripts/lint-go-changed \
  apps/backend/internal/jira/cloud_client.go \
  apps/backend/internal/jira/cloud_client_scoped_token_test.go
python3 scripts/lint-spec-files.py --all
python3 scripts/list-docs.py validate
python3 scripts/plan.py validate docs/plans/jira-scoped-api-token
python3 .github/scripts/lint-harness-files.py --all
node scripts/validate-public-docs.mjs
git diff --check
```

## E2E evidence

The plan maps the user-visible connection result for
`AC-INTEGRATIONS-JIRA-SCOPED-API-TOKEN-001.1`,
`AC-INTEGRATIONS-JIRA-SCOPED-API-TOKEN-001.3`, and
`AC-INTEGRATIONS-JIRA-SCOPED-API-TOKEN-001.4` to the existing
`test connection surfaces inline success and failure` case in
`apps/web/e2e/tests/integrations/jira-settings.spec.ts`, Playwright project
`chromium`. This case uses a mocked backend result. The Go tests exercise the
real HTTP client boundary through local servers. No UI files change, so no new
browser test is required.

## Results

Implemented scoped token detection, unauthenticated cloud ID resolution with
caching, error retry, and context-aware in-flight sharing, gateway routing in
`CloudClient.doOnce`, secret whitespace trimming, and new same-package HTTP
tests including waiter cancellation and shared-lookup concurrency cases.
Verification completed with Go 1.26.0 (`GOTOOLCHAIN=go1.26.0`): `go test -race
-trimpath -tags fts5 -count=1 -timeout 5m ./internal/jira` passed, `go vet
./internal/jira` passed, and `bash scripts/lint-go-changed` reported 0 issues.
Specification lint, docs catalog validation, plan validation, harness lint,
public docs validation, and `git diff --check` all passed.

Review follow-up rejects Jira site URLs with embedded credentials before the
tenant-info request and keeps credentials out of the diagnostic. The regression
test failed before the fix because the request reached the local server. The
Jira package passed with `-race`, and the changed-file Go lint reported 0
issues. The waiter-sharing test now signals when the waiter reaches the
in-flight lookup instead of using a fixed sleep.
