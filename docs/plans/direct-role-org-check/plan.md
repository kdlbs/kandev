---
created: 2026-12-28
status: implemented
requirements:
  - REQ-WORKSPACES-ORG-UNITS-004
system_design:
  - ../../specs/workspaces/system-design/org-units.md
legacy_specs: []
---

# Direct workspace roles with multi-tenancy off

## Overview

With authentication on and multi-tenancy off, adding a workspace member fails
for every account when the workspace carries an organization id. The
organization resolver is only wired when multi-tenancy is on.

## Scope

In scope: the target organization check for direct roles and the order of the
membership error mapping. Out of scope: role resolution, stored data, routes,
and workspace creation permissions.

## Work orders

- [x] [Task 01. Check the target organization from the directory](task-01-directory-org-check.md)
