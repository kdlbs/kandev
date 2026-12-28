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

## Technical approach

- `service_members.go` reads the target organization from the account
  directory, so the check no longer depends on the multi-tenancy wiring. It
  serves direct roles, ownership transfer and executor owners.
- `member_handlers.go` maps membership validation errors before not-found.

## Work orders

- [x] [Task 01. Check the target organization from the directory](task-01-directory-org-check.md)

## Verification results

| Criteria | Test | Result |
| --- | --- | --- |
| AC-004.6, AC-004.7 | `TestDirectRoleMembershipWithMultiTenancyOff` in `apps/backend/internal/backendapp/direct_role_membership_test.go` | Passed |
| AC-004.7 | Member, tenancy, ownership, assignment and executor tests in `internal/task/service` and `internal/task/handlers` | Passed |

The route test failed before the change: member adds and ownership transfer
answered 404 `not found`. Commands and receipts are in the work order.

## Risks

- An account with no organization id is refused for a workspace that has one.
  This is deliberate: the organization cannot be determined.
