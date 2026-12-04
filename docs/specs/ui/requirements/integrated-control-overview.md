---
status: draft
system: ui
created: 2026-12-03
owners:
  - kandev
---

# Workspace Overview Requirements

## Overview

The workspace overview provides read-only triage across the workspaces visible to the current account.

## Requirements

### REQ-UI-INTEGRATED-CONTROL-OVERVIEW-001: Open a scoped overview from the workspace picker

**Intent:** Help operators find waiting work across their workspaces.

#### Acceptance criteria

- **AC-UI-INTEGRATED-CONTROL-OVERVIEW-001.1:** On desktop and mobile, the existing picker offers Workspace overview when the feature is enabled and at least two workspaces are accessible.
- **AC-UI-INTEGRATED-CONTROL-OVERVIEW-001.2:** The overview lists one row per accessible workspace and honors the signed-in account's organization when enabled. Local installations use the same entry.
- **AC-UI-INTEGRATED-CONTROL-OVERVIEW-001.3:** Rows show recorded waiting-for-input counts and up to five tasks that need attention, with their recorded waiting reason and direct task links.
- **AC-UI-INTEGRATED-CONTROL-OVERVIEW-001.4:** Failed workspace reads mark the results Partial. Totals use successful reads only.

The overview does not request provider usage or activity history.

## Follow-up: Recent activity

Keep the first version above unchanged. As a separate follow-up, the overview offers a
read-only Recent activity list for the selected accessible workspace. It shows the
last 24 hours of recorded task creations and transitions, session starts and ends,
Office activity and automation runs. It shows the newest 20 records and lets users
load older records from the same window; task/session destinations use existing URLs.
Failure is shown separately from an empty window. Workspace changes clear the prior
workspace's results. The list never starts a session or modifies a task.
