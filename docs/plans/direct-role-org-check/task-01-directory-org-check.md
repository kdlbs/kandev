---
id: "01-directory-org-check"
title: "Check the target organization from the directory"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-WORKSPACES-ORG-UNITS-004
acceptance_criteria:
  - AC-WORKSPACES-ORG-UNITS-004.6
  - AC-WORKSPACES-ORG-UNITS-004.7
system_design:
  - ../../specs/workspaces/system-design/org-units.md
---

# Task 01. Check the target organization from the directory

## Acceptance

`AC-WORKSPACES-ORG-UNITS-004.6` and `.7` hold through the membership routes with
the production service wiring.

## Verification

```bash
(cd apps/backend && go test -p 2 ./internal/task/service ./internal/task/handlers)
(cd apps/backend && go test -p 2 ./internal/backendapp -run 'DirectRole')
```

## Files likely touched

- `apps/backend/internal/task/service/service_members.go`
- `apps/backend/internal/task/handlers/member_handlers.go`
- `apps/backend/internal/backendapp/direct_role_membership_test.go`
- `apps/backend/internal/backendapp/plugins_version_test.go`
- `apps/backend/internal/task/service/service_members_tenancy_review_test.go`

## Results

`TestDirectRoleMembershipWithMultiTenancyOff` failed before the change (member
adds and ownership transfer answered 404 `not found`) and passes after it.
