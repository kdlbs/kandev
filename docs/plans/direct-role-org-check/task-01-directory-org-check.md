---
id: "01-directory-org-check"
specification_version: 1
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

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/backendapp/direct_role_membership_test.go","apps/backend/internal/backendapp/plugins_version_test.go","apps/backend/internal/task/handlers/member_handlers.go","apps/backend/internal/task/service/service_members.go","apps/backend/internal/task/service/service_members_tenancy_review_test.go","apps/backend/internal/backendapp/adapters_user_directory.go","apps/backend/internal/backendapp/adapters_user_directory_test.go","apps/backend/internal/task/handlers/task_assignees_test.go"],"scenarios":[{"id":"membership-routes","ac":["AC-WORKSPACES-ORG-UNITS-004.6","AC-WORKSPACES-ORG-UNITS-004.7"],"owner":"01-directory-org-check","setup":"production service wiring with authentication on and multi-tenancy off, and a workspace with an organization id","action":"add, refuse, transfer and name an executor owner","expected":"same-organization accounts are accepted and other targets get the specified refusal","check":"TestDirectRoleMembershipWithMultiTenancyOff","surfaces":[]},{"id":"member-rules","ac":["AC-WORKSPACES-ORG-UNITS-004.7"],"owner":"01-directory-org-check","setup":"existing service and handler member tests","action":"run the member, tenancy, ownership, assignment and executor tests","expected":"all selected tests pass","check":"focused go test","surfaces":[]}]}
```

## Verification

- `membership-routes` (AC-004.6, AC-004.7): the route regression test.
- `member-rules` (AC-004.7): existing member rules stay intact.

```bash
(cd apps/backend && go test -trimpath -p 2 ./internal/backendapp -run 'DirectRole|LookupAccount')
(cd apps/backend && go test -trimpath -p 2 ./internal/task/service ./internal/task/handlers -run 'Member|Tenancy|Ownership|Assign|Executor')
```

## Files likely touched

- `apps/backend/internal/task/service/service_members.go`
- `apps/backend/internal/task/handlers/member_handlers.go`
- `apps/backend/internal/backendapp/direct_role_membership_test.go`
- `apps/backend/internal/backendapp/plugins_version_test.go`
- `apps/backend/internal/backendapp/adapters_user_directory.go`
- `apps/backend/internal/backendapp/adapters_user_directory_test.go`
- `apps/backend/internal/task/handlers/task_assignees_test.go`
- `apps/backend/internal/task/service/service_members_tenancy_review_test.go`

## Results

Both scenarios passed with the commands under Verification. The route test
failed before the change (member adds and ownership transfer answered 404
`not found`).

```json
[
 {
  "id": "membership-routes",
  "attempt": 1,
  "revision": "07d77ff0adc",
  "digest": "5c65319f4b39274cd6d173b700053a669878619982ab04ce030b0177f937babf",
  "observed": "TestDirectRoleMembershipWithMultiTenancyOff and its 11 subtests passed",
  "evidence": [
   "~/.cache/kdev-control/runs/direct-role-org-check/direct-role.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/direct-role-org-check/direct-role.log": "a85cbee45269a44e7f5d37c1de108baec0fdff8ce73185c5bf748b8fbef8b071"
  },
  "verdict": "pass"
 },
 {
  "id": "member-rules",
  "attempt": 1,
  "revision": "07d77ff0adc",
  "digest": "5c65319f4b39274cd6d173b700053a669878619982ab04ce030b0177f937babf",
  "observed": "The selected tests in the service and handlers packages passed",
  "evidence": [
   "~/.cache/kdev-control/runs/direct-role-org-check/member-packages.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/direct-role-org-check/member-packages.log": "d0ed01346ab49b265381b31ed54b605809da898f2860dad7fbfb149e37126805"
  },
  "verdict": "pass"
 },
 {
  "id": "membership-routes",
  "attempt": 2,
  "revision": "7f546e8f1c+local-changes",
  "digest": "475258e176ee40b7484655a28842d9182c7a86e6f8e9878efd457cafc7362127",
  "observed": "TestDirectRoleMembershipWithMultiTenancyOff and its subtests, and TestLookupAccountSeparatesMissingFromReadFailure, passed",
  "evidence": [
   "~/.cache/kdev-control/runs/direct-role-org-check/direct-role.log",
   "~/.cache/kdev-control/runs/direct-role-org-check/member-packages.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/direct-role-org-check/direct-role.log": "7bcb18f393d4ea6c6b0bab18e2ba5f4525caf8f1cb870091e6e23a75dff82f96",
   "~/.cache/kdev-control/runs/direct-role-org-check/member-packages.log": "f8248d3422e1fb9a8c88303cbef7de05b44c39b570f95f963b91bf864ef4d2b5"
  },
  "verdict": "pass",
  "resolution": "Re-recorded after the target directory check moved to a single-account read, the adapter test was added, and the handler test fake was updated."
 },
 {
  "id": "member-rules",
  "attempt": 2,
  "revision": "7f546e8f1c+local-changes",
  "digest": "475258e176ee40b7484655a28842d9182c7a86e6f8e9878efd457cafc7362127",
  "observed": "The selected member, tenancy, ownership, assignment and executor tests in the service and handlers packages passed",
  "evidence": [
   "~/.cache/kdev-control/runs/direct-role-org-check/direct-role.log",
   "~/.cache/kdev-control/runs/direct-role-org-check/member-packages.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/direct-role-org-check/direct-role.log": "7bcb18f393d4ea6c6b0bab18e2ba5f4525caf8f1cb870091e6e23a75dff82f96",
   "~/.cache/kdev-control/runs/direct-role-org-check/member-packages.log": "f8248d3422e1fb9a8c88303cbef7de05b44c39b570f95f963b91bf864ef4d2b5"
  },
  "verdict": "pass",
  "resolution": "Re-recorded after the target directory check moved to a single-account read, the adapter test was added, and the handler test fake was updated."
 }
]
```
