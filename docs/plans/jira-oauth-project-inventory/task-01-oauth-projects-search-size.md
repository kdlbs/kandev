---
id: "01-oauth-projects-search-size"
title: "Page OAuth projects and normalize search size"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-INTEGRATIONS-JIRA-PROJECT-SELECTION-002
acceptance_criteria:
  - AC-INTEGRATIONS-JIRA-PROJECT-SELECTION-002.1
  - AC-INTEGRATIONS-JIRA-PROJECT-SELECTION-002.2
  - AC-INTEGRATIONS-JIRA-PROJECT-SELECTION-002.3
  - AC-INTEGRATIONS-JIRA-PROJECT-SELECTION-002.4
system_design:
  - ../../specs/integrations/system-design/jira-project-selection.md
---

# Task 01: Page OAuth Projects and Normalize Search Size

## Summary

Make `MCPClient.ListProjects` follow `getVisibleJiraProjects` pagination and
make `MCPClient.SearchTickets` default and cap `maxResults` like `CloudClient`.

## In scope

- `apps/backend/internal/jira/mcp_client.go`: `ListProjects`, a page helper,
  `SearchTickets` normalization, and the bounding constants.
- New `apps/backend/internal/jira/mcp_client_projects_search_test.go`.

## Out of scope

`CloudClient`, handlers, frontend, watch polling, and OAuth policy.

## Acceptance

1. Multi-page inventories are complete and ordered; short, empty, and
   repeated pages terminate with one or two requests.
2. A page error is returned with its upstream diagnostic.
3. Search `maxResults` of 0 or less becomes 25, above 100 becomes 100.

## Verification

From the repository root:

```bash
(cd apps/backend && go test -trimpath ./internal/jira/ -count=1)
bash scripts/lint-go-changed apps/backend/internal/jira/mcp_client.go apps/backend/internal/jira/mcp_client_projects_search_test.go
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```
