---
status: draft
system: platform
created: 2026-12-17
requirements:
  - REQ-PLATFORM-PREVIEW-SPRITES-001
---

# Sprite preview deployment design

## Scope and mapping

The upload and installation stages below implement REQ-PLATFORM-PREVIEW-SPRITES-001
in `apps/backend/cmd/preview/sprite_ops.go`. Both authorized deployment paths
share them. Preserve [fork isolation](../../../decisions/2026-09-07-isolate-fork-preview-builds.md)
and [preview origin authority](../../../decisions/2026-12-05-sprite-preview-origin-authority.md).

## Upload and recovery

In `uploadSpriteBundleAttempt`, create a unique mode 0700 directory through
the command session before the Filesystem API writes bounded 0600 parts.
Fail on collision and register cleanup only for the directory created.
The command user can unlink even root-owned parts inside its own directory.

In `spriteBundleAssembleScript`, use ordinary reads for readable parts.
For inaccessible root-owned parts, use noninteractive sudo only to restore
ownership of the exact part files to the command UID and GID. Reject links
and unexpected file types and use no-dereference ownership changes.
Keep assembly, length validation and same-filesystem replacement under the
command user. Preserve bounded retries, cancellation and independent cleanup
in `uploadBundle` and its attempt helper. Report the stage on failure without
logging content. A failed transfer cannot reach extraction. After readiness,
a cleanup failure is reported as a warning without hiding the preview URL;
when deployment fails, the primary deployment error is retained and the
cleanup failure is attached as context.

## Installation and startup

In `buildExtractScript`, check effective access rather than the account
default. Prepare fixed application and fresh data directories for the
command user. Use noninteractive sudo only where required for protected
directory setup, the existing preview data reset, fixed executable links
and writable log setup. Avoid recursive ownership changes or following
pre-existing links into other paths. Keep existing writable paths working
without elevation.

Stage the complete archive copy before resetting preview data or preparing
executable links and logs. Replace a fixed executable link by creating the
replacement next to the destination and renaming it over the old link only
after creation succeeds; skip a link that already points at its target. A
denied or failed link setup leaves the previous link and revision intact.

Extract each candidate into a private staging directory under `/app`, and
keep the uploaded archive at a unique pending path. Complete permission-
sensitive setup before changing `/app/apps` or `/tmp/kandev-preview.tar.gz`.
Executable links target the stable `/app/apps` path, never the staging tree.
Promote the startup script and archive before promoting `/app/apps`. If either
promotion fails, restore the previous files while the running service continues
to read the previous app tree. Promote the staged app last; if that promotion
fails, restore the previous app tree and roll back the startup script and
archive. This prevents a failed startup or archive promotion from exposing
candidate web assets through the running service's per-request
`os.DirFS("/app/apps")` reads. The existing preview data reset is intentional
and is not restored on rollback; it runs after archive staging and setup. A
brief 404 window can occur between moving the previous application tree aside
and promoting the new tree; interrupted or overlapping deployments are not
serialized beyond attempt-local backup names.

The package includes a legacy link under `usr/local/bin`. Extract only the
`app/` subtree as the command user and create the known links explicitly.
Preserve the startup script, log destination, service identity and public
origin. Never run archive extraction or bundled code with sudo. A denied
setup step stops deployment before service registration or publication.
Retain `deployService`, `waitForKandev` and `checkPublicPreview` as the
startup and [readiness](pr-preview-browser-readiness.md) gates.
