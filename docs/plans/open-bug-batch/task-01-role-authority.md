---
id: "01-role-authority"
specification_version: 1
title: "Refuse automation and sync changes without the required role"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AUTH-ROLES-AND-SCOPES-003
acceptance_criteria:
  - AC-AUTH-ROLES-AND-SCOPES-003.1
  - AC-AUTH-ROLES-AND-SCOPES-003.2
  - AC-AUTH-ROLES-AND-SCOPES-003.3
  - AC-AUTH-ROLES-AND-SCOPES-003.4
  - AC-AUTH-ROLES-AND-SCOPES-003.5
system_design:
  - ../../specs/auth/system-design/workspace-maintainer.md
---






# Task 01: Refuse automation and sync changes without the required role

## Summary

Viewers can currently change automations, reveal webhook secrets, and change workflow sync. Require the scope for each change ([#5828](https://github.com/kdlbs/kandev/issues/5828)).

## In scope

Follow the [authority table](../../specs/auth/system-design/workspace-maintainer.md#automation-and-workflow-sync-authority).
Add a scope authorizer to both services and wire it in `backendapp/services.go`. Replace the read check in every listed mutation.
Add an authorized entry point for the manual run. Use the authorized secret read in the reveal handler.
Map the forbidden error in both handler packages. Update the role description in the public team access page.

## Out of scope

Role definitions, hiding controls in the web UI, the Jira checks that are already fixed, and trusted scheduler or webhook paths.

## Acceptance

- A viewer is refused each automation change and the webhook secret, with no stored change or started run.
- A collaborator can still manage automations, but only owners and maintainers can change or start workflow sync.
- Reads, schedulers, background sync, and installations without authentication behave as before.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".changelog/pr-6608.json",
    "apps/backend/internal/automation/handlers.go",
    "apps/backend/internal/automation/handlers_test.go",
    "apps/backend/internal/automation/service.go",
    "apps/backend/internal/automation/service_authorization_test.go",
    "apps/backend/internal/automation/service_test.go",
    "apps/backend/internal/automation/workspace_credential_grants.go",
    "apps/backend/internal/backendapp/adapters.go",
    "apps/backend/internal/backendapp/services.go",
    "apps/backend/internal/task/service/service_access.go",
    "apps/backend/internal/workflowsync/handlers.go",
    "apps/backend/internal/workflowsync/handlers_test.go",
    "apps/backend/internal/workflowsync/service.go",
    "apps/backend/internal/workflowsync/service_authorization_test.go",
    "docs/public/team-access.md",
    "docs/specs/tasks/requirements/workflow-sync-workspace-authz.md"
  ],
  "scenarios": [
    {
      "id": "S1",
      "ac": [
        "AC-AUTH-ROLES-AND-SCOPES-003.1",
        "AC-AUTH-ROLES-AND-SCOPES-003.4"
      ],
      "owner": "automation service tests",
      "setup": "An automation in a workspace where the caller has read access without task.write",
      "action": "Call each listed mutation, the manual run, and the webhook secret read",
      "expected": "Each call returns the forbidden error; stored automation, triggers, and runs are unchanged",
      "check": "(cd apps/backend && go test -tags fts5 ./internal/automation -run 'Authoriz|Forbidden' -count=1)",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "S2",
      "ac": [
        "AC-AUTH-ROLES-AND-SCOPES-003.2",
        "AC-AUTH-ROLES-AND-SCOPES-003.4"
      ],
      "owner": "workflowsync service and handler tests",
      "setup": "A stored sync configuration and a collaborator caller",
      "action": "Save, delete, and start a manual sync",
      "expected": "HTTP 403 and no configuration change or provider call; a caller without read access still gets 404",
      "check": "(cd apps/backend && go test -tags fts5 ./internal/workflowsync -run 'Authoriz|Forbidden' -count=1)",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "S3",
      "ac": [
        "AC-AUTH-ROLES-AND-SCOPES-003.3",
        "AC-AUTH-ROLES-AND-SCOPES-003.5"
      ],
      "owner": "automation and workflowsync service tests",
      "setup": "A read-only caller, a collaborator, and a call without identity",
      "action": "Read both resources, then change an automation as the collaborator and sync without identity",
      "expected": "Reads succeed, the collaborator change succeeds, and the background sync runs",
      "check": "(cd apps/backend && go test -tags fts5 ./internal/automation -run 'Authoriz|Forbidden' -count=1)\n(cd apps/backend && go test -tags fts5 ./internal/workflowsync -run 'Authoriz|Forbidden' -count=1)",
      "surfaces": []
    }
  ]
}
```

## Verification

```bash
(cd apps/backend && go test -tags fts5 ./internal/automation -run 'Authoriz|Forbidden' -count=1)
(cd apps/backend && go test -tags fts5 ./internal/workflowsync -run 'Authoriz|Forbidden' -count=1)
```

## Files likely touched

- `apps/backend/internal/automation/service.go`
- `apps/backend/internal/automation/handlers.go`
- `apps/backend/internal/automation/workspace_credential_grants.go`
- `apps/backend/internal/automation/service_test.go`
- `apps/backend/internal/automation/service_authorization_test.go`
- `apps/backend/internal/workflowsync/service.go`
- `apps/backend/internal/workflowsync/handlers.go`
- `apps/backend/internal/workflowsync/service_authorization_test.go`
- `apps/backend/internal/workflowsync/handlers_test.go`
- `apps/backend/internal/backendapp/services.go`
- `docs/public/team-access.md`

## Dependencies

None.

## Risks

A mutation left on the read authorizer stays open to viewers. The table test must list every exported mutation. Putting the check inside `FireTrigger` would block scheduled runs.

## Parallelism

Independent of the other orders. Run Go test builds one at a time on a memory-limited host.

## Inputs

The [role scope mapping](../../specs/auth/requirements/roles-and-scopes.md) and `AuthorizeWorkspaceScope` in the task service.

## Results

```json
[
  {
    "id": "S1",
    "attempt": 1,
    "revision": "5020d752b681457e7b6cefdb4736e34c5be2fe6e plus Task 01 working tree changes",
    "digest": "1870a96c1f69e70b575a5755ca80209f01310a6a422de3afe233efa33cd0ae34",
    "observed": "Automation changes and webhook secret reveal were refused without task.write; persisted automation, triggers and runs were unchanged.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-60e5aac0-f130-43de-91a0-4444524e9458-implement/task-01-authorization.md"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-60e5aac0-f130-43de-91a0-4444524e9458-implement/task-01-authorization.md": "aa54dbbd6c701b5c603fc5e82b9e15d578ebf0e54fe6abae23ffb4aa6fd7a997"
    },
    "verdict": "pass"
  },
  {
    "id": "S1",
    "attempt": 2,
    "resolution": "Corrected the scenario metadata to mark this as nonvisual verification and reran the check.",
    "revision": "5020d752b681457e7b6cefdb4736e34c5be2fe6e plus Task 01 working tree changes",
    "digest": "319889d11df7f571bd3b05fccf2bd0fec7705b8fef0891752814427445a77d81",
    "observed": "Automation changes and webhook secret reveal were refused without task.write; persisted automation, triggers and runs were unchanged.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-60e5aac0-f130-43de-91a0-4444524e9458-implement/task-01-authorization-attempt-2.md"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-60e5aac0-f130-43de-91a0-4444524e9458-implement/task-01-authorization-attempt-2.md": "739a28a22ada3d8e57f45f8765ffc24493a23b49ad495bb8e18c24cc7b960db7"
    },
    "verdict": "pass"
  },
  {
    "id": "S2",
    "attempt": 1,
    "revision": "5020d752b681457e7b6cefdb4736e34c5be2fe6e plus Task 01 working tree changes",
    "digest": "1870a96c1f69e70b575a5755ca80209f01310a6a422de3afe233efa33cd0ae34",
    "observed": "Workflow sync mutations and manual sync returned forbidden; HTTP handlers returned 403, called no provider and preserved configuration; a caller without read access retained 404.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-60e5aac0-f130-43de-91a0-4444524e9458-implement/task-01-authorization.md"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-60e5aac0-f130-43de-91a0-4444524e9458-implement/task-01-authorization.md": "aa54dbbd6c701b5c603fc5e82b9e15d578ebf0e54fe6abae23ffb4aa6fd7a997"
    },
    "verdict": "pass"
  },
  {
    "id": "S2",
    "attempt": 2,
    "resolution": "Corrected the scenario metadata to mark this as nonvisual verification and reran the check.",
    "revision": "5020d752b681457e7b6cefdb4736e34c5be2fe6e plus Task 01 working tree changes",
    "digest": "319889d11df7f571bd3b05fccf2bd0fec7705b8fef0891752814427445a77d81",
    "observed": "Workflow sync mutations and manual sync returned forbidden; HTTP handlers returned 403, called no provider and preserved configuration; a caller without read access retained 404.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-60e5aac0-f130-43de-91a0-4444524e9458-implement/task-01-authorization-attempt-2.md"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-60e5aac0-f130-43de-91a0-4444524e9458-implement/task-01-authorization-attempt-2.md": "739a28a22ada3d8e57f45f8765ffc24493a23b49ad495bb8e18c24cc7b960db7"
    },
    "verdict": "pass"
  },
  {
    "id": "S3",
    "attempt": 1,
    "revision": "5020d752b681457e7b6cefdb4736e34c5be2fe6e plus Task 01 working tree changes",
    "digest": "1870a96c1f69e70b575a5755ca80209f01310a6a422de3afe233efa33cd0ae34",
    "observed": "Reads remained available, collaborators could manage automations, and background workflow sync ran without a request identity.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-60e5aac0-f130-43de-91a0-4444524e9458-implement/task-01-authorization.md"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-60e5aac0-f130-43de-91a0-4444524e9458-implement/task-01-authorization.md": "aa54dbbd6c701b5c603fc5e82b9e15d578ebf0e54fe6abae23ffb4aa6fd7a997"
    },
    "verdict": "pass"
  },
  {
    "id": "S3",
    "attempt": 2,
    "resolution": "Corrected the scenario metadata to mark this as nonvisual verification and reran both checks.",
    "revision": "5020d752b681457e7b6cefdb4736e34c5be2fe6e plus Task 01 working tree changes",
    "digest": "319889d11df7f571bd3b05fccf2bd0fec7705b8fef0891752814427445a77d81",
    "observed": "Reads remained available, collaborators could manage automations, and background workflow sync ran without a request identity.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-60e5aac0-f130-43de-91a0-4444524e9458-implement/task-01-authorization-attempt-2.md"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-60e5aac0-f130-43de-91a0-4444524e9458-implement/task-01-authorization-attempt-2.md": "739a28a22ada3d8e57f45f8765ffc24493a23b49ad495bb8e18c24cc7b960db7"
    },
    "verdict": "pass"
  },
  {
    "id": "S1",
    "attempt": 3,
    "resolution": "Refresh the evidence receipt to include all implementation files changed by this order.",
    "revision": "Current implementation checkout at 55625c3 with all declared order inputs present.",
    "digest": "980f245fa1f3d09f1d9f5505856cd2406f5072fb38f776949f50175a157a35ce",
    "observed": "Automation changes and webhook secret reveal were refused without task.write; persisted automation, triggers and runs were unchanged.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-60e5aac0-f130-43de-91a0-4444524e9458-implement/task-01-authorization-attempt-2.md"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-60e5aac0-f130-43de-91a0-4444524e9458-implement/task-01-authorization-attempt-2.md": "739a28a22ada3d8e57f45f8765ffc24493a23b49ad495bb8e18c24cc7b960db7"
    },
    "verdict": "pass"
  },
  {
    "id": "S2",
    "attempt": 3,
    "resolution": "Refresh the evidence receipt to include all implementation files changed by this order.",
    "revision": "Current implementation checkout at 55625c3 with all declared order inputs present.",
    "digest": "980f245fa1f3d09f1d9f5505856cd2406f5072fb38f776949f50175a157a35ce",
    "observed": "Workflow sync mutations and manual sync returned forbidden; HTTP handlers returned 403, called no provider and preserved configuration; a caller without read access retained 404.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-60e5aac0-f130-43de-91a0-4444524e9458-implement/task-01-authorization-attempt-2.md"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-60e5aac0-f130-43de-91a0-4444524e9458-implement/task-01-authorization-attempt-2.md": "739a28a22ada3d8e57f45f8765ffc24493a23b49ad495bb8e18c24cc7b960db7"
    },
    "verdict": "pass"
  },
  {
    "id": "S3",
    "attempt": 3,
    "resolution": "Refresh the evidence receipt to include all implementation files changed by this order.",
    "revision": "Current implementation checkout at 55625c3 with all declared order inputs present.",
    "digest": "980f245fa1f3d09f1d9f5505856cd2406f5072fb38f776949f50175a157a35ce",
    "observed": "Reads remained available, collaborators could manage automations, and background workflow sync ran without a request identity.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-60e5aac0-f130-43de-91a0-4444524e9458-implement/task-01-authorization-attempt-2.md"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-60e5aac0-f130-43de-91a0-4444524e9458-implement/task-01-authorization-attempt-2.md": "739a28a22ada3d8e57f45f8765ffc24493a23b49ad495bb8e18c24cc7b960db7"
    },
    "verdict": "pass"
  },
  {
    "id": "S1",
    "attempt": 4,
    "revision": "Working tree on feature/open-bug-issues-and-ac0 at HEAD 9a14dbde92ee2f53c30de99dee4329c72694eca9 with the release note and input declaration updated.",
    "digest": "fd9d918a471a7cec8e9e3d14175fe0086b89b4d8c2b163b6f9e80fd61708236a",
    "observed": "Automation authorization regressions passed: read-only callers were refused every protected mutation and secret read without changing stored automation state or starting a run.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-01-final-2027-01-02.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-01-final-2027-01-02.log": "364cb4b656e8291b444e96d51829dd5aded3fbb2a2fcfa9ffdad14bbb81a8236"
    },
    "verdict": "pass",
    "resolution": "The release highlight is now a declared Order 01 input. Corrected its wording and reran both focused authorization package checks on the current inputs."
  },
  {
    "id": "S2",
    "attempt": 4,
    "revision": "Working tree on feature/open-bug-issues-and-ac0 at HEAD 9a14dbde92ee2f53c30de99dee4329c72694eca9 with the release note and input declaration updated.",
    "digest": "fd9d918a471a7cec8e9e3d14175fe0086b89b4d8c2b163b6f9e80fd61708236a",
    "observed": "Workflow-sync authorization regressions passed: collaborators and viewers were refused sync changes and manual runs without changing configuration or calling the provider.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-01-final-2027-01-02.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-01-final-2027-01-02.log": "364cb4b656e8291b444e96d51829dd5aded3fbb2a2fcfa9ffdad14bbb81a8236"
    },
    "verdict": "pass",
    "resolution": "The release highlight is now a declared Order 01 input. Corrected its wording and reran both focused authorization package checks on the current inputs."
  },
  {
    "id": "S3",
    "attempt": 4,
    "revision": "Working tree on feature/open-bug-issues-and-ac0 at HEAD 9a14dbde92ee2f53c30de99dee4329c72694eca9 with the release note and input declaration updated.",
    "digest": "fd9d918a471a7cec8e9e3d14175fe0086b89b4d8c2b163b6f9e80fd61708236a",
    "observed": "Authorized collaborator automation operations and no-identity background sync regressions passed; both affected packages passed their focused checks.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-01-final-2027-01-02.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-01-final-2027-01-02.log": "364cb4b656e8291b444e96d51829dd5aded3fbb2a2fcfa9ffdad14bbb81a8236"
    },
    "verdict": "pass",
    "resolution": "The release highlight is now a declared Order 01 input. Corrected its wording and reran both focused authorization package checks on the current inputs."
  },
  {
    "id": "S1",
    "attempt": 5,
    "revision": "feature/open-bug-issues-and-ac0 at HEAD 20fbe908506359329ee083780d5ebc8725c1c14f.",
    "digest": "fd9d918a471a7cec8e9e3d14175fe0086b89b4d8c2b163b6f9e80fd61708236a",
    "observed": "Automation authorization regressions passed: read-only callers were refused protected mutations and secret reads without changing stored automation state or starting a run.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-01-current-head-2027-01-02.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-01-current-head-2027-01-02.log": "82e71a8f70110cdc4626f133af99a4306536d303a26e758cf98b5280c9a7c64a"
    },
    "verdict": "pass",
    "resolution": "Reran both focused authorization package checks after finalizing the release highlight input, binding this attempt to the current PR head."
  },
  {
    "id": "S2",
    "attempt": 5,
    "revision": "feature/open-bug-issues-and-ac0 at HEAD 20fbe908506359329ee083780d5ebc8725c1c14f.",
    "digest": "fd9d918a471a7cec8e9e3d14175fe0086b89b4d8c2b163b6f9e80fd61708236a",
    "observed": "Workflow-sync authorization regressions passed: unauthorized changes and manual runs were refused without changing configuration or calling the provider; callers without read access retained 404.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-01-current-head-2027-01-02.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-01-current-head-2027-01-02.log": "82e71a8f70110cdc4626f133af99a4306536d303a26e758cf98b5280c9a7c64a"
    },
    "verdict": "pass",
    "resolution": "Reran both focused authorization package checks after finalizing the release highlight input, binding this attempt to the current PR head."
  },
  {
    "id": "S3",
    "attempt": 5,
    "revision": "feature/open-bug-issues-and-ac0 at HEAD 20fbe908506359329ee083780d5ebc8725c1c14f.",
    "digest": "fd9d918a471a7cec8e9e3d14175fe0086b89b4d8c2b163b6f9e80fd61708236a",
    "observed": "Authorized collaborator automation operations and no-identity background sync regressions passed; both affected packages passed their focused checks.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-01-current-head-2027-01-02.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-01-current-head-2027-01-02.log": "82e71a8f70110cdc4626f133af99a4306536d303a26e758cf98b5280c9a7c64a"
    },
    "verdict": "pass",
    "resolution": "Reran both focused authorization package checks after finalizing the release highlight input, binding this attempt to the current PR head."
  },
  {
    "id": "S1",
    "attempt": 6,
    "resolution": "Refreshed the receipt against the updated work-order and linked design inputs; reran the focused scenario checks on the current working tree.",
    "command": "(cd apps/backend && go test -tags fts5 ./internal/automation -run 'Authoriz|Forbidden' -count=1)",
    "revision": "baacaca6ed9ccae7145abd553680ce9f2eab43e0 plus tested working tree",
    "digest": "4927449bc1e82d9261a067848ca077191b2a7e6b1fa1b6dd2da7870ef461def3",
    "observed": "Automation authorization tests passed; viewers cannot mutate automations or read webhook secrets, and stored state stays unchanged.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/final-implementation-run.md"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/final-implementation-run.md": "41a8d1887d92dc3ef07e3e7bebadb36161419fe4ec62b605a0c9350e0624f254"
    },
    "verdict": "pass"
  },
  {
    "id": "S2",
    "attempt": 6,
    "resolution": "Refreshed the receipt against the updated work-order and linked design inputs; reran the focused scenario checks on the current working tree.",
    "command": "(cd apps/backend && go test -tags fts5 ./internal/workflowsync -run 'Authoriz|Forbidden' -count=1)",
    "revision": "baacaca6ed9ccae7145abd553680ce9f2eab43e0 plus tested working tree",
    "digest": "4927449bc1e82d9261a067848ca077191b2a7e6b1fa1b6dd2da7870ef461def3",
    "observed": "Workflow sync authorization tests passed; disallowed writes/manual runs are refused without provider calls or stored changes.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/final-implementation-run.md"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/final-implementation-run.md": "41a8d1887d92dc3ef07e3e7bebadb36161419fe4ec62b605a0c9350e0624f254"
    },
    "verdict": "pass"
  },
  {
    "id": "S3",
    "attempt": 6,
    "resolution": "Refreshed the receipt against the updated work-order and linked design inputs; reran the focused scenario checks on the current working tree.",
    "command": "(cd apps/backend && go test -tags fts5 ./internal/automation -run 'Authoriz|Forbidden' -count=1)\n(cd apps/backend && go test -tags fts5 ./internal/workflowsync -run 'Authoriz|Forbidden' -count=1)",
    "revision": "baacaca6ed9ccae7145abd553680ce9f2eab43e0 plus tested working tree",
    "digest": "4927449bc1e82d9261a067848ca077191b2a7e6b1fa1b6dd2da7870ef461def3",
    "observed": "Authorized collaborator, read and background-sync paths passed.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/final-implementation-run.md"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/final-implementation-run.md": "41a8d1887d92dc3ef07e3e7bebadb36161419fe4ec62b605a0c9350e0624f254"
    },
    "verdict": "pass"
  },
  {
    "id": "S1",
    "attempt": 7,
    "resolution": "Added the previously omitted changed test/source file to the work-order inputs and reran the focused scenario checks against the refreshed digest.",
    "command": "(cd apps/backend && go test -tags fts5 ./internal/automation -run 'Authoriz|Forbidden' -count=1)",
    "revision": "baacaca6ed9ccae7145abd553680ce9f2eab43e0 plus tested working tree",
    "digest": "221dc6c44f5ff4b26565552befb827b23ff2ee7cc0bea359c8f62b1f3c1f96df",
    "observed": "Automation authorization tests passed; viewers cannot mutate automations or read webhook secrets, and stored state stays unchanged.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/final-implementation-run.md"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/final-implementation-run.md": "41a8d1887d92dc3ef07e3e7bebadb36161419fe4ec62b605a0c9350e0624f254"
    },
    "verdict": "pass"
  },
  {
    "id": "S2",
    "attempt": 7,
    "resolution": "Added the previously omitted changed test/source file to the work-order inputs and reran the focused scenario checks against the refreshed digest.",
    "command": "(cd apps/backend && go test -tags fts5 ./internal/workflowsync -run 'Authoriz|Forbidden' -count=1)",
    "revision": "baacaca6ed9ccae7145abd553680ce9f2eab43e0 plus tested working tree",
    "digest": "221dc6c44f5ff4b26565552befb827b23ff2ee7cc0bea359c8f62b1f3c1f96df",
    "observed": "Workflow sync authorization tests passed; disallowed writes/manual runs are refused without provider calls or stored changes.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/final-implementation-run.md"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/final-implementation-run.md": "41a8d1887d92dc3ef07e3e7bebadb36161419fe4ec62b605a0c9350e0624f254"
    },
    "verdict": "pass"
  },
  {
    "id": "S3",
    "attempt": 7,
    "resolution": "Added the previously omitted changed test/source file to the work-order inputs and reran the focused scenario checks against the refreshed digest.",
    "command": "(cd apps/backend && go test -tags fts5 ./internal/automation -run 'Authoriz|Forbidden' -count=1)\n(cd apps/backend && go test -tags fts5 ./internal/workflowsync -run 'Authoriz|Forbidden' -count=1)",
    "revision": "baacaca6ed9ccae7145abd553680ce9f2eab43e0 plus tested working tree",
    "digest": "221dc6c44f5ff4b26565552befb827b23ff2ee7cc0bea359c8f62b1f3c1f96df",
    "observed": "Authorized collaborator, read and background-sync paths passed.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/final-implementation-run.md"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/final-implementation-run.md": "41a8d1887d92dc3ef07e3e7bebadb36161419fe4ec62b605a0c9350e0624f254"
    },
    "verdict": "pass"
  }
]
```
