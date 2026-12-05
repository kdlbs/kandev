---
id: "03-automation-shared-secrets"
title: "Automations with Shared secrets"
status: completed
wave: 3
depends_on:
  - "02-runtime-use-and-usage"
plan: "plan.md"
requirements:
  - REQ-WORKSPACES-SHARED-SECRETS-003
acceptance_criteria:
  - AC-WORKSPACES-SHARED-SECRETS-003.1
  - AC-WORKSPACES-SHARED-SECRETS-003.2
  - AC-WORKSPACES-SHARED-SECRETS-003.3
  - AC-WORKSPACES-SHARED-SECRETS-003.4
system_design:
  - ../../specs/workspaces/system-design/shared-secrets.md
---

# Task 03: Automations with Shared secrets

## Summary

An eligible automation creator can enable and run an automation whose repository binds a Shared secret, without a grant.
The editor projection reports `shared_available`. A manager can grant an owner-only Shared secret to one automation.

## In scope

- `lifecycleAutomationCredentialValidator.ValidateAutomationCredentials` through `ResolveWorkspaceValue` with `ValidateOnly`.
- The `CredentialChoiceSharedAvailable` state in `projectRepositoryWorkspaceChoices`.
- `workspaceSecretOwnedBy` acceptance of a workspace-owned secret for a grantor with `secret.manage`.

## Out of scope

- Changes to protected-run rules.
- Editor rendering (Task 04).

## Acceptance

- A collaborator creator enables and launches an automation under the `collaborators` policy without a grant. Under `owner`, the same save reports the key as unavailable.
- A manager grants and revokes an owner-only Shared secret. The run resolves it while the grant is active.

## Verification

```bash
(cd apps/backend && go test -trimpath ./internal/automation ./internal/backendapp -run 'Shared|Credential' -count=1)
```

## Files likely touched

- `apps/backend/internal/automation/models.go`
- `apps/backend/internal/automation/credential_choices.go`
- `apps/backend/internal/automation/workspace_credential_grants.go`
- `apps/backend/internal/automation/shared_secret_choices_test.go` (new)
- `apps/backend/internal/backendapp/automation_credential_validator.go`
- `apps/backend/internal/backendapp/automation_credential_validator_shared_test.go` (new)

## Dependencies

Task 02.

## Risks

- Grant revision checks compare `OwnerUserID` today. A workspace-owned row needs the workspace owner revision instead, or grants will appear stale after every check.

## Parallelism

`sequential`

## Inputs

- [Automations](../../specs/workspaces/system-design/shared-secrets.md#automations).
- [Automation credentials design](../../specs/workspaces/system-design/automation-credentials.md).

## Results

Implemented the `shared_available` projection, policy-based validation without a grant, and grants on workspace-owned secrets. A granted Shared secret records its use before release, including the task, run, creator, and environment key. Added projection, stale-grant policy override, normal-task manual-run, grant/revoke resolution, usage-recording, and validator tests.
