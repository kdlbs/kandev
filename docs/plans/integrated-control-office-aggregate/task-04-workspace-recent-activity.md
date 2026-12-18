---
id: "04-workspace-recent-activity"
title: "Show recent activity for the selected workspace"
status: done
wave: 2
depends_on:
  - "01-office-workspace-aggregate-api"
plan: "plan.md"
requirements:
  - REQ-OFFICE-WORKSPACE-OVERVIEW-002
acceptance_criteria:
  - AC-OFFICE-WORKSPACE-OVERVIEW-002.1
  - AC-OFFICE-WORKSPACE-OVERVIEW-002.2
system_design:
  - ../../specs/office/system-design/workspace-overview.md
---

# Workspace recent activity follow-up

1. Add the opt-in projection under the existing workspace activity read. Reuse persisted
   event sources, scope every source and link, and verify ordering, paging, and exclusion.
2. Add one desktop/mobile overview list with a workspace selector, links, and separate
   loading, empty, and failed states. Verify the fixture-driven interaction and the
   real picker-to-backend path on a non-operational instance.
3. Compare AIWS consumption against the current operating history before deleting any
   compatibility code. It is a separate consumer and is not shipped by this change.

The first-version workspace overview remains separate. Post the follow-up for
maintainer discussion before opening an upstream pull request for the API change.

## Results

The optional recent-activity list ships below the Kanban overview. The desktop and phone overview browser suites cover selecting a board and reading its history. The activity component tests cover paging, failures, and clearing the previous board during a switch.

The recent-activity checks also cover the request-time cutoff, protected automation links, recorded move labels, and strict timestamp parsing.
