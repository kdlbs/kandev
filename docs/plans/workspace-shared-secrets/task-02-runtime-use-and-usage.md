---
id: "02-runtime-use-and-usage"
title: "Role-based runtime use and usage record"
status: completed
wave: 2
depends_on:
  - "01-shared-secret-storage"
plan: "plan.md"
requirements:
  - REQ-WORKSPACES-SHARED-SECRETS-002
  - REQ-WORKSPACES-SHARED-SECRETS-004
acceptance_criteria:
  - AC-WORKSPACES-SHARED-SECRETS-002.1
  - AC-WORKSPACES-SHARED-SECRETS-002.2
  - AC-WORKSPACES-SHARED-SECRETS-002.3
  - AC-WORKSPACES-SHARED-SECRETS-002.4
  - AC-WORKSPACES-SHARED-SECRETS-002.5
  - AC-WORKSPACES-SHARED-SECRETS-002.6
  - AC-WORKSPACES-SHARED-SECRETS-004.1
  - AC-WORKSPACES-SHARED-SECRETS-004.2
system_design:
  - ../../specs/workspaces/system-design/shared-secrets.md
---

# Task 02: Role-based runtime use and usage record

## Summary

Resolve Shared secrets into task environments only for eligible launch accounts, and record each use before release.
Prompt and shell admission to a task that received a Shared secret requires current eligibility.
Managers can list the latest 50 uses.

## In scope

- `SharedSecretUsable` with the policy and role matrix, failing closed on lookup errors.
- `ResolveWorkspaceValue` (including `ValidateOnly`), called from `Manager.resolveEnvironmentDefinition`.
- The `shared_secret_uses` insert before release, and the `shared secret used` structured log.
- `authorizeSharedSecretUse` in `authorizeAutomationCredentialScope` (prompt and exec), and in `AuthorizeEnvironmentScope`.
- `GET /api/v1/secrets/:id/uses` with task title and account name enrichment.

## Out of scope

- Automation validation and projection (Task 03).
- UI (Task 04).

## Acceptance

- The policy matrix test passes for the owner, collaborator, viewer, and removed member under both policies. A launch by an ineligible account fails before provisioning with the key in the error.
- After a policy narrows or a role is lowered, prompt and exec return 403 `shared_secret_not_permitted`, while task reads still succeed.
- A usage row exists for each resolved Shared secret. An injected insert failure blocks the launch.

## Verification

```bash
(cd apps/backend && go test -trimpath ./internal/secrets ./internal/agent/runtime/lifecycle ./internal/task/service ./internal/backendapp -run 'Shared' -count=1)
(cd apps/backend && go test -trimpath ./internal/agent/runtime/lifecycle ./internal/task/service -count=1)
```

## Files likely touched

- `apps/backend/internal/secrets/shared_resolve.go` (new), `shared_resolve_test.go` (new)
- `apps/backend/internal/secrets/handlers.go`, `shared_handlers_test.go` (new)
- `apps/backend/internal/agent/runtime/lifecycle/environment_resolution.go`
- `apps/backend/internal/agent/runtime/lifecycle/shared_secret_resolution_test.go` (new)
- `apps/backend/internal/task/service/service_access.go`
- `apps/backend/internal/task/service/shared_secret_access.go` (new), `shared_secret_admission_test.go` (new)
- `apps/backend/internal/backendapp/services.go`

## Dependencies

Task 01.

## Risks

- The launch context must carry the launch account's identity on every path, including resume and recovery. Add one test per path that `resolveStrictEnvironment` serves.
- Admission adds one indexed lookup to every prompt and exec. Keep it to a single query on `task_id`.

## Parallelism

`sequential`

## Inputs

- [Use eligibility](../../specs/workspaces/system-design/shared-secrets.md#use-eligibility), [Runtime resolution](../../specs/workspaces/system-design/shared-secrets.md#runtime-resolution), [Prompt and shell admission](../../specs/workspaces/system-design/shared-secrets.md#prompt-and-shell-admission), [Usage record](../../specs/workspaces/system-design/shared-secrets.md#usage-record).
- Existing patterns: `task/service/automation_credential_access.go`, `lifecycle/automation_credential_resolution_test.go`.

## Results

Implemented `SharedSecretUsable`, `ResolveWorkspaceValue` with validate-only and usage-before-release, prompt/exec admission, and `GET /api/v1/secrets/:id/uses` with account and task enrichment. Added policy-matrix, write-failure, validate-only, deleted-secret owner admission, grant-authorized admission, single-read policy snapshot, usage-recording, and handler tests.
