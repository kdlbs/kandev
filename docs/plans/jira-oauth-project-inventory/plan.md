---
created: 2026-12-10
status: implemented
requirements:
  - REQ-INTEGRATIONS-JIRA-PROJECT-SELECTION-002
system_design:
  - ../../specs/integrations/system-design/jira-project-selection.md
legacy_specs: []
---

# Implementation Plan: Jira OAuth Project Inventory and Search Page Size

## Overview

Jira connections authorized through OAuth use `MCPClient`. Its project listing
read only the first page of `getVisibleJiraProjects` (50 projects), so projects
later in the alphabet could not be selected. Its ticket search forwarded an
omitted `max_results` as `maxResults: 0`, which Jira rejects with 400, so My
Jira searches failed with HTTP 500. Reported in
[kdlbs/kandev#5813](https://github.com/kdlbs/kandev/issues/5813).

## Scope

In scope: `MCPClient.ListProjects` pagination, `MCPClient.SearchTickets`
page-size normalization, a new test file, and this documentation update.

Excluded: `CloudClient` (REST) behavior, frontend code, handler query parsing,
watch polling, OAuth policy, and UI changes.

## Technical approach

- Page `getVisibleJiraProjects` with `startAt` and `maxResults: 50`; stop on
  `isLast`, an empty page, a page adding no new project, or 40 pages; a short
  page stops only when `isLast` is omitted.
  De-duplicate by ID and key; return any page error unchanged.
- Normalize search `maxResults` to the `CloudClient` bounds (default 25,
  maximum 100) before calling `searchJiraIssuesUsingJql`.

## Tests

New cases live in `apps/backend/internal/jira/mcp_client_projects_search_test.go`
and drive the real `MCPClient` through a fake MCP HTTP transport.

| AC suffix | Test | Evidence |
| --- | --- | --- |
| `.1` | `TestMCPClientListProjectsFollowsPagination` | 120 projects over three pages, `startAt` sequence 0/50/100, order preserved |
| `.2` | `TestMCPClientListProjectsSinglePageAndEmpty`, `TestMCPClientListProjectsStopsWhenProviderIgnoresStartAt` | One request for short/empty pages; repeated page stops after two requests without duplicates |
| `.3` | `TestMCPClientListProjectsReturnsPageError` | Second-page tool error returns the upstream diagnostic, not a partial list |
| `.4` | `TestMCPClientSearchTicketsNormalizesMaxResults` | 0 and negative become 25, 10 and 100 preserved, 5000 capped to 100 |

## Documentation impact

Internal requirement and system design updated. No public docs, configuration,
labels, or screenshots change.

## Work orders

- [x] [Task 01: Page OAuth projects and normalize search size](task-01-oauth-projects-search-size.md) (`done`, wave 1, no dependencies)

## Verification results

- `go test -trimpath ./internal/jira/ -count=1`: pass.
- New tests do not compile against the previous `mcp_client.go`.
- `bash scripts/lint-go-changed` on the two changed Go files: 0 issues.
- Manual: against a Jira Cloud OAuth site with more than 50 projects, the
  project list endpoint previously returned exactly 50 projects and
  `GET /api/v1/jira/tickets` without `max_results` returned 500; with
  `max_results` set it returned 200.

## Risks

- Inventory is bounded at 40 pages (2000 projects).
- `CloudClient.ListProjects` (REST) still requests a single page; out of scope.
