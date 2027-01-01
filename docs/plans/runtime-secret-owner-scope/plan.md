---
created: 2026-12-06
status: implemented
requirements:
  - REQ-EXECUTORS-RESUME-REMOTE-AUTH-001
system_design:
  - ../../specs/executors/system-design/resume-remote-auth.md
legacy_specs: []
---

# Implementation Plan: Runtime secret ownership

## Overview

Harden lifecycle access to runtime credentials. Profile and task metadata
share key names with lifecycle credentials, which can direct privileged
reads and writes to the wrong secret. Separate the sources, verify owners and
credential IDs, and apply the same check during refresh and cleanup.

## Scope

### In scope

- Limit privileged secret operations to verified runtime and task-environment references.
- Preserve cross-user resume for verified deterministic credentials, including rows owned by a user today.
- Preserve request scope for inventoried legacy UUID references.
- Use one safe identity for Kubernetes credential rotation and rollback.
- Use the original durable context for inventory writes.
- Cover Docker shared container credentials and their existing reuse fallback.
- Cover shared Kubernetes credential creation, recovery, and existing terminal cleanup.
- Record exact test commands and observed results in the work order.

### Out of scope

- Changes to secret-store ownership rules or user-visible secret APIs.
- Changes to session-resume authorization.
- Changes to the installation-wide standalone control-server credential.
- New terminal credential deletion for SSH and Docker.
- New persistence tables, bulk migrations, or public APIs.

## Technical approach

### Verify runtime references

Follow the [reference rules](../../specs/executors/system-design/resume-remote-auth.md#credential-reference-checks).
Strip the reserved keys from task metadata and omit them from profile secret
projection. Use a verified execution, resource instance, or environment to
derive the exact expected ID for each credential kind. Keep ordinary profile,
repository, and user secret resolution under the request identity.

### Keep refresh state consistent

Use the validated token reference for forward rotation and both restore paths
in `persistActiveKubernetesRefresh`. Keep the durable request context for the
forward inventory write and the durable rollback context for the rollback
inventory write.

### Cover shared environment credentials

Read Docker's shared token and nonce from the authorized `TaskEnvironment`
and its matching container. Write new shared credentials under a
container-derived ID, using the existing ID format. Preserve the old
execution-derived reference when its publisher is verified. Keep the existing
reuse-only session fallback when the shared control slot is empty.

Use the `KubernetesEnvironment` record for shared Kubernetes control and
bootstrap references. Derive the recovery ID from the validated control
reference. Use these references for attach, recovery, and task teardown.

### Match cleanup to runtime lifetime

Keep credentials during resumable stops. Apply the reference checks at the
existing Kubernetes session and task-environment teardown paths. Keep inventory
on cleanup failure so a retry can finish. The scope of terminal deletion is
Kubernetes. SSH and Docker retain their current teardown behavior.

## Tests

| Acceptance criterion | Evidence |
| --- | --- |
| AC-EXECUTORS-RESUME-REMOTE-AUTH-001.3, .5 | `TestApplyProfileOmitsRuntimeCredentialReferences` verifies that profile projection keeps ordinary secret bindings and skips the reserved runtime slots. |
| AC-EXECUTORS-RESUME-REMOTE-AUTH-001.5 | `TestRuntimeSecretsResolveAcrossUsers` covers a new row and an older user-owned row with the matching deterministic ID on the SSH launch and resume path. A recorded UUID is readable in its original request scope. Another user gets the normal unavailable-credential result. |
| AC-EXECUTORS-RESUME-REMOTE-AUTH-001.5 | `TestRuntimeSecretReferenceRejectsCallerMetadata` verifies that unverified references, a different runtime's ID, wrong credential kinds, and the installation control credential cannot cause a read, overwrite, or deletion of another row. |
| AC-EXECUTORS-RESUME-REMOTE-AUTH-001.5 | `TestDockerRuntimeCredentialsUseEnvironmentInventory` checks sibling attachment and workspace recreation with credentials from the matching container, including the reuse-only fallback. |
| AC-EXECUTORS-RESUME-REMOTE-AUTH-001.5 | `TestPersistActiveKubernetesRefreshRollsBackOwnedToken` checks both rollback paths with a user-owned token and observes the context used for the inventory write. `TestKubernetesEnvironmentSecretsResolveAcrossUsers` covers shared attach, recovery, and final cleanup. |
| AC-EXECUTORS-RESUME-REMOTE-AUTH-001.6 | `TestStopAgentWithReasonRuntimeSecretTeardown` covers retention on a resumable Kubernetes stop and deletion on terminal session-owned Kubernetes cleanup. Shared environment credentials survive the sibling stop. |

## E2E tests

No browser behavior changes. Existing task/session authorization remains the
admission boundary.

## Work orders

- [x] [Task 01: Bound lifecycle access to runtime secrets](task-01-runtime-secret-context.md)

## Verification results

The focused regressions and both affected Go packages passed. The document
catalog, specification lint, and diff checks passed. The
[work order](task-01-runtime-secret-context.md#results) records the commands
and results.

## Risks

- Older randomly generated IDs cannot acquire cross-user access from inventory alone. An existing Docker reference without its publisher record retains request-scoped reads.
- A cleanup failure must retain enough inventory for a later retry.
