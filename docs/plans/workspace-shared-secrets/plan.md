---
created: 2026-11-30
status: implemented
requirements:
  - REQ-WORKSPACES-SHARED-SECRETS-001
  - REQ-WORKSPACES-SHARED-SECRETS-002
  - REQ-WORKSPACES-SHARED-SECRETS-003
  - REQ-WORKSPACES-SHARED-SECRETS-004
system_design:
  - ../../specs/workspaces/system-design/shared-secrets.md
legacy_specs: []
---

# Implementation plan: workspace shared secrets

## Overview

A workspace owner creates a Shared secret once, binds it to a repository, and chooses whether collaborators can use it.
Collaborators' tasks and automations then resolve it without a per-automation grant.

The order follows the dependency chain:

1. Storage and management authority, so that a Shared secret exists and personal paths cannot reach it.
2. Runtime resolution, the usage record, and prompt and shell admission, so that use follows the policy.
3. Automation validation, projection, and grants, built on the runtime resolver.
4. Web UI and E2E coverage, after all API fields exist.
5. Public documentation.

## Scope

### In scope

- `owner_kind` and `use_policy` on secrets, Shared secret management by `secret.manage`, and listing for members.
- Role-based runtime use, recheck at every resolution and at prompt and shell admission.
- The `shared_secret_uses` record and its usage list for managers.
- Automation enablement and launch without grants, `shared_available` projection, and grants on owner-only Shared secrets.
- Settings UI, binding selector label, automation editor status, desktop and phone flows, and locales.
- Public docs in `team-access.md` and `automation-and-mcp.md`.

### Out of scope

- Organization or installation-level secrets.
- Converting, copying, or moving Shared secrets.
- Shared secrets in profile or MCP fields.
- Transcript restrictions.

## Technical approach

### Storage and authority (`internal/secrets`)

- `sqlite_store.go` `initSchema` adds `secrets.owner_kind` and `secrets.use_policy` migrations, and creates `shared_secret_uses`.
- Every personal query adds `owner_kind = 'user'`. New `*Shared` store methods filter by workspace only.
- `service.go` gains `SetSharedSecretAuthority`, which is wired in `backendapp` to `task.Service.WorkspaceDecisionByID`.
- `Copy` and `Move` reject workspace-owned sources.
- `requiredstores/catalog.go` adds `shared_secret_uses` to the `secrets` descriptor. `storeconformance` covers it.

This is the simplest sufficient model. Two columns keep one secrets table and one reference system.
A separate table would duplicate encryption, references, and delete-conflict handling.

### Runtime (`internal/secrets`, `internal/agent/runtime/lifecycle`, `internal/task/service`)

- `secrets.Service.ResolveWorkspaceValue` replaces the direct `RevealForWorkspace` call in `Manager.resolveEnvironmentDefinition`.
  For a Shared row, it checks eligibility and writes the usage row before returning the value.
- `task.Service.authorizeSharedSecretUse` runs inside `authorizeAutomationCredentialScope` for prompt and exec scopes, and in `AuthorizeEnvironmentScope`.
- `GET /api/v1/secrets/:id/uses` serves the usage list.

### Automations (`internal/automation`, `internal/backendapp`)

- `lifecycleAutomationCredentialValidator.ValidateAutomationCredentials` uses `ResolveWorkspaceValue` with `ValidateOnly`.
- `projectRepositoryWorkspaceChoices` emits `shared_available` for an eligible creator.
- `workspaceSecretOwnedBy` accepts a workspace-owned secret when the grantor holds `secret.manage`.

### Web (`apps/web`)

- `secrets-settings.tsx` and `secrets-list-item-row.tsx`: ownership and policy fields, the read-implication confirmation, read-only Shared rows, and **View usage**.
- `repository-secret-bindings.tsx`: the Shared label. `automation-credential-choice-controls.tsx`: `shared_available` status.
- `lib/api/domains/secrets-api.ts`: new fields and `listSecretUses`.

## ASCII UI preview

Structure, control order, and states are requirements. Spacing and exact copy are illustrative. All copy is localized.

`UI-01: Create Workspace secret (manager)`, at Settings > Workspace > Secrets > Add. AC-WORKSPACES-SHARED-SECRETS-001.1, 001.2

```text
+------------------------------------------------------+
| Add secret                                           |
| Name   [ ANTHROPIC_API_KEY                        ]  |
| Value  [ ******************************           ]  |
| Ownership   (o) Personal   ( ) Shared                |
|                                                      |
|                              [Cancel]  [Save secret] |
+------------------------------------------------------+
Shared selected:
| Ownership   ( ) Personal   (o) Shared                |
| Who can use it                                       |
|   (o) Workspace owner only                           |
|   ( ) Owner and collaborators                        |
```

The Ownership row is absent for non-managers and when authentication is off.

`UI-02: Read-implication confirmation`. AC-WORKSPACES-SHARED-SECRETS-001.6

```text
Desktop dialog                         Phone bottom drawer
+--------------------------------+     +----------------------------+
| Share with collaborators?      |     | ----                       |
| Anyone who can use this secret |     | Share with collaborators?  |
| can read it through an agent.  |     | Anyone who can use this    |
|                                |     | secret can read it through |
|        [Cancel] [Share secret] |     | an agent.                  |
+--------------------------------+     | [Share secret]  (full row) |
                                       | [Cancel]        (full row) |
                                       +----------------------------+
```

`UI-03: Secrets list rows`. AC-WORKSPACES-SHARED-SECRETS-001.5

```text
Manager view
+--------------------------------------------------------------+
| ANTHROPIC_API_KEY  [Shared] Owner and collaborators   [...]  |
|   ... -> Edit | Reveal | View usage | Delete                 |
| MY_TOKEN           [Workspace]                        [...]  |
|   ... -> Edit | Reveal | Copy | Move | Delete                |
+--------------------------------------------------------------+
Collaborator view
| ANTHROPIC_API_KEY  [Shared] Owner and collaborators          |   (no actions)
```

On phone, rows stack the name above the badges, and the actions menu opens as a drawer (existing row pattern).

`UI-04: Usage list`. AC-WORKSPACES-SHARED-SECRETS-004.2

```text
Desktop dialog                              Phone full-height drawer
+-----------------------------------------+ +---------------------------+
| Usage: ANTHROPIC_API_KEY            [x] | | <  Usage                  |
| Ana Costa   Fix login flake    2m ago   | | Ana Costa                 |
| Bruno Lima  Nightly triage     1h ago   | | Fix login flake  2m ago   |
| Bruno Lima  (deleted task)     3d ago   | | Bruno Lima                |
|                                         | | Nightly triage   1h ago   |
| Empty: "No uses yet"                    | |  (scrolls)                |
+-----------------------------------------+ +---------------------------+
```

`UI-05: Automation editor repository field`. AC-WORKSPACES-SHARED-SECRETS-003.4

```text
| Repository: kandev                                            |
|   ANTHROPIC_API_KEY  Shared secret, available to collaborators |   (status text, no button)
```

## Tests

| AC | Evidence |
| --- | --- |
| 001.1, 001.2, 001.3, 001.8 | `internal/secrets/shared_service_test.go`: `TestSharedSecretCreateRequiresManager`, `TestSharedSecretDefaultsToOwnerPolicy`, `TestSharedSecretMutationsRequireManager`, `TestSharedSecretRejectedWhenAuthDisabled` |
| 001.4 | `internal/backendapp/shared_secret_authority_test.go`: `TestSharedSecretManagementFollowsOwnershipTransfer` |
| 001.5 | `internal/secrets/shared_service_test.go`: `TestSharedSecretListedForWorkspaceReaders`; `secrets-list-item-row.test.tsx` |
| 001.6 | `components/settings/secrets-settings.shared.test.tsx` |
| 001.7 | `internal/secrets/shared_service_test.go`: `TestSharedSecretCopyMoveRejected` |
| personal isolation | `internal/secrets/shared_store_test.go`: `TestPersonalQueriesExcludeWorkspaceOwnedRows`; `storeconformance` |
| 002.1, 002.2, 002.3, 002.6 | `internal/secrets/shared_resolve_test.go`: `TestResolveSharedSecretPolicyMatrix`; `internal/agent/runtime/lifecycle/shared_secret_resolution_test.go`: `TestLaunchStopsForIneligibleSharedSecret` |
| 002.4, 002.5 | `internal/task/service/shared_secret_admission_test.go`: `TestPromptAndExecDeniedAfterPolicyNarrows`, `TestReadAccessKeptWhenUseDenied` |
| 003.1, 003.2 | `internal/backendapp/automation_credential_validator_shared_test.go` |
| 003.3, 003.4 | `internal/automation/shared_secret_choices_test.go`: `TestSharedAvailableProjection`, `TestGrantOnWorkspaceOwnedSecret` |
| 004.1, 004.3 | `internal/secrets/shared_resolve_test.go`: `TestUsageWriteFailureBlocksRelease`, `TestDeletedSharedSecretAdmissionIsOwnerOnly`, `TestRecordSharedSecretUseWritesRow`; `shared_store_test.go`: `TestDeleteSharedKeepsUsageRows`, `TestDeleteWorkspaceRemovesSharedSecretUsageRows` |
| 004.2 | `internal/secrets/shared_handlers_test.go`: `TestListSharedSecretUses`; `secrets-usage-dialog.test.tsx` |

## E2E tests

| Flow | AC | File and project |
| --- | --- | --- |
| Owner creates a Shared secret, confirms collaborator sharing, and binds it. A collaborator starts a task that resolves it. The owner opens View usage. | 001.1, 001.2, 001.5, 001.6, 002.1, 004.2 | `apps/web/e2e/tests/auth/shared-secrets.spec.ts`, project `auth` |
| The owner narrows the policy. The collaborator's next start fails with the key error. A viewer sees a read-only row. | 002.2, 002.3, 002.6 | same file |
| A collaborator creates an enabled automation on the bound repository without approval. | 003.1, 003.4 | same file |
| Phone: create form, confirmation drawer, read-only row, usage drawer. | 001.6, 004.2 | `apps/web/e2e/tests/auth/mobile-shared-secrets.spec.ts`, project `mobile-chrome` |

## Work orders

- [x] [Task 01: Shared secret storage and management](task-01-shared-secret-storage.md)
- [x] [Task 02: Role-based runtime use and usage record](task-02-runtime-use-and-usage.md)
- [x] [Task 03: Automations with Shared secrets](task-03-automation-shared-secrets.md)
- [x] [Task 04: Shared secrets web UI](task-04-shared-secrets-web-ui.md)
- [x] [Task 05: Public documentation](task-05-public-docs.md)

## Verification results

- Backend: affected packages pass (`secrets`, `automation`, `agent/runtime/lifecycle`, `task/service`, `backendapp`, `persistence/storeconformance`).
- Persistence: `cmd/sqlguard` passes, and the required-store catalog and v0.93.0 upgrade fixture include `shared_secret_uses`.
- Web: typecheck, lint, i18n checks, and the settings, automations, and secrets API Vitest suites pass.
- Docs: public-doc validators pass.
- E2E: `shared-secrets.spec.ts` and `mobile-shared-secrets.spec.ts` pass (4 tests each), including collaborator task resolution and usage recording.
- All 23 Chromium pseudo-locale checks pass with retries disabled. The scan identifies saved names within their own rows and detects untranslated action labels.
- Desktop and phone QA checks cover focus return after share confirmation, reveal and hide from the row menu, and navigation from usage to a task. The phone test also checks that a tap in a short viewport opens the menu without selecting an action.
- Review remediation: grant-authorized admission, current-policy override for stale/revoked saved grants, single-read Shared reveal snapshots, usage request hook, coarse-pointer targets, and documentation verification gates are covered.

## Risks

- Missing `owner_kind = 'user'` on one personal query would expose Shared rows through personal paths. Task 01 adds a test that covers every store method.
- Admission adds a lookup to prompt and exec on every task. The `task_id` index keeps it to one indexed query.
- A collaborator who can use a Shared secret can obtain its value. This is accepted by the ADR and stated in the UI.
- Usage rows grow with launches. Deleting one Shared secret keeps its usage rows so admission stays restricted; deleting the workspace removes them. Add a cap later if volume requires it.
