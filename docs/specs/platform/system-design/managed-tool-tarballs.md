---
status: current
system: platform
requirements:
  - REQ-PLATFORM-TOOL-TARBALL-001
---

# Managed tool tarball installation design

## Boundary

The shared installer in `apps/backend/internal/tools/installer` owns archive
materialization and cache eligibility. Agentctl's `codeServerInstallStrategy`
chooses the release and target. `ResolveBinary` retains PATH precedence and
passes installation failures back to the existing VS Code startup flow.

## Archive entries

For AC-PLATFORM-TOOL-TARBALL-001.1 and AC-PLATFORM-TOOL-TARBALL-001.2,
`extractTarGz` keeps a per-stream set of cleaned names successfully written
as regular files. Invalidate a name on replacement. In `extractTarEntry`,
interpret `tar.TypeLink` targets relative to the archive root. Apply
`sanitizeTarPath` to both names, reject absolute or nonlocal paths, self
references and sources absent from the set. This excludes stale files from
an earlier install. Require real parents on both sides using
`rejectSymlinkedParents` and a regular source via `Root.Lstat`.

Use the existing `os.Root` for all operations. Create destination parents,
replace an existing file or link without following it, and call
`Root.Link`. Never remove a directory to place a link. Propagate failures
with both names and the underlying error. Preserve relative symlink handling
and existing regular-file limits. A repeated extraction must recreate the
same links even when the previous destination already shares the source inode.

If a failed extraction left a symlink where a later archive expects a
directory, replace the symlink with a real directory so a valid retry can
continue without following that stale path.

## Completion and recovery

For AC-PLATFORM-TOOL-TARBALL-001.3, `GithubTarballStrategy.Install` uses
`.install-complete-v2` beside the resolved binary for both reads and writes.
An empty legacy marker contains no archive inventory. Ignore it for reuse
and clear it before modifying a legacy tree. Preserve inspection errors,
clear stale completion state before downloading and write the current marker
only after successful extraction and binary verification. A failure leaves
partial files eligible for repair on the next request. Keep the existing
incomplete-install warning and download logging.

The format change costs one download per old managed tarball installation,
including healthy ones. It avoids embedding release-specific module names
in the shared installer. There is no change to the editor command, remote
CLI, release pin or user settings.
