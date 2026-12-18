---
created: 2026-12-17
status: draft
requirements:
  - REQ-PLATFORM-PREVIEW-SPRITES-001
system_design:
  - ../../specs/platform/system-design/preview-sprite-deployment.md
legacy_specs: []
---

# Preview deployment on both Sprite generations

## Overview

[PR 5970](https://github.com/kdlbs/kandev/actions/runs/50061967138/job/154334794244)
failed three times creating the archive. On the v2 Sprite the API created
a root-owned 0755 directory and 0600 parts. Commands ran as UID 1001.
The root directory also denied writes to that user. Both sampled generations
supported noninteractive sudo. Platform owns [preview startup](../../specs/platform/requirements/preview-sprite-deployment.md)
while CI governs authorization.

## Scope and technical approach

One sequential change in `apps/backend/cmd/preview/sprite_ops.go` prepares
private staging in `uploadSpriteBundleAttempt`, handles inaccessible parts in
`spriteBundleAssembleScript` and prepares protected paths in `buildExtractScript`.
Use effective permissions for existing and new instances. Keep the SDK,
package format, workflow, provider settings and service privileges unchanged.

| Backend and transport | Permission case | Expected behavior | Evidence |
| --- | --- | --- | --- |
| Sprites 1 filesystem and exec | Readable parts and writable targets | Direct assembly and install | Local writable-path fixture with two revisions; hosted validation remains pending |
| Sprites 2 filesystem and exec | Root-owned private parts and protected targets | Narrow setup, ordinary startup | Local protected-path fixture with two revisions; hosted validation remains pending |
| Either with denied setup | Missing required access | Stop before publication | Local recovery test |

## Tests

In `sprite_ops_test.go`, cover criterion .1 with `TestPreviewSpriteDeployment`
and `TestBuildExtractScript`. Extend `TestPreviewUploadStagesPrivateArchiveOnlyAfterAllPartsArrive`
for .2. In `sprite_ops_startup_test.go`, exercise two distinct revisions under both
permission models, ordinary-UID startup, data writes, log redirection, and the real
readiness checker against a local TLS endpoint. Cover writable foreign-owned logs.
No UI or layout changes.

## Work orders

- [x] [Task 01: Deploy previews across Sprite generations](task-01-deploy.md)

## Verification results

The extraction transport regression covers a script the size of the
production installer, a path containing spaces, and rejection of truncated or altered files.
The deployment workflow provides the hosted check for this transport.

Implementation checks pass as root and UID 65534. Both local permission models start two fixture revisions, write data and logs, and pass the production readiness checker against a local TLS endpoint. The AC-PLATFORM-PREVIEW-SPRITES-001.2 publication-window regression also pauses and denies final archive promotion while the real handler serves live assets; it returns the prior module with status 200 and the candidate module with status 404, then verifies rollback preserves the prior app and archive. A separate final-app-promotion regression verifies that a denied app switch restores the previous app, startup script and exact archive bytes. This is local implementation evidence only. Hosted Sprite API deployment, service UID, and public-provider readiness remain required for product acceptance and are assigned to the next validation phase; no hosted result is claimed.

The 2026-12-17 recheck reran the focused regressions, full package suite,
race-enabled suite, and full suite as UID 65534. The initial ordinary-UID rerun
used root-owned temporary directories and failed; after assigning those
directories to UID 65534, the full suite passed. Lint, spec validation,
formatting, and diff checks also passed. Logs are retained under
`~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/attempt-7/`.

The review fixup added atomic executable-link replacement, pre-reset archive
staging, ready-deployment cleanup warnings and root-owned upload-part coverage.
Focused, staging, root, UID 65534, race, lint, specification and whitespace
checks pass; logs are retained under
`~/.cache/kdev-control/runs/preview-sprite-deployment-20261217/fixup-5982/`.
Hosted Sprite checks remain required.

## Decisions

### 2026-12-17: Implementation and hosted validation ownership

- **Source and authority:** The user directed the manager session in Kandev session `bf009ca3-af01-492d-b0b5-89e366f9731a` on 2026-12-17 at 20:15:30 UTC to advance the workflow when implementation is complete. The manager then assigned hosted Sprite runs to the next validation phase and directed this implementation session to advance after local checks.
- **Affected criteria and scenarios:** `AC-PLATFORM-PREVIEW-SPRITES-001.1` and `.2`; work-order scenarios `v1`, `v2`, and `recovery`.
- **Previous expectation:** Hosted provider runs for v1 and v2 were prerequisites to closing implementation.
- **Current expectation:** Implementation closes when the local shell, ordinary-service-UID, startup/readiness-checker, and recovery boundaries pass. Hosted v1/v2 checks remain required before product acceptance and move to the next validation phase. The requirement and acceptance criteria are unchanged.
- **Reason:** The user asked the manager to advance the workflow after implementation; hosted targets and a credentialed runner are not authorized in this phase.
- **Checks to repeat:** Review the fresh local implementation evidence in Task 01. In the validation phase, use two authorized isolated targets whose API backend values are verified as `sprites_1` and `sprites_2`, deploy two distinct revisions to each, and capture service UID, entry-module identity, and public readiness after each deployment. Do not mark hosted acceptance passed until these checks succeed.

## Risks

A successful upload can conceal a denied link or log write at startup.
Live verification needs isolated targets of both generations. Preserve
existing PR environments and the account default.
