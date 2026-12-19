---
status: draft
system: platform
requirements:
  - REQ-PLATFORM-GO-SCRATCH-001
---

# Repository scratch isolation

## REQ-PLATFORM-GO-SCRATCH-001

Platform owns this opt-in repository command for Linux hosts with a user
systemd manager and unified cgroups. Preserve the [service registry boundary](../../../decisions/2026-08-08-owned-temp-artifact-cleanup.md).
No launch environment changes for ordinary tasks. No scan of shared temporary
directories. Do not register third-party files with Kandev maintenance.

Run the requested repository Go command in a unique transient user scope
using systemd-run --user --scope. Inside that scope create a private 0700
scratch directory under a user-owned private parent on the temporary volume.
Record the random run ID, boot ID, scope and cgroup identity, creation time,
root and work directory device/inode identities in a separate owner-only state
directory before starting Go. Keep a matching marker outside the child work
subdirectory. Only set GOTMPDIR
for that command. Preserve GOCACHE, stdin, output and exit status. Respect a
preselected GOTMPDIR by passing through without management. Missing prerequisites
must fail clearly before creating managed scratch.

The outer command waits briefly for its scope to terminate after the child
exits. If a descendant keeps it alive, retain the registered scratch and child
status for later recovery. On subsequent opt-in runs check up to 100 prior
records oldest first. Require 24 hours for abandoned records and positive
evidence of scope termination and an empty cgroup or a different boot on the
same host. Never treat a vanished PID alone as proof. Scope IDs are single use.
Serialize janitors with a per-user lock, skip active or ambiguous records and
prevent old protected records starving later checks with a rotating cursor.
Skip non-canonical duplicate record names before selecting the bounded window.
On cancellation retain the record for later recovery.

Use handle-relative traversal with no symlink or mount crossing. Revalidate
parent, owner, marker, root identity and recorded work-directory identity
before removal. Fail closed on unavailable identity or unexpected files outside
the work subtree. Preserve the child exit status if post-exit cleanup fails.
A retry may finish an interrupted removal when only the verified marker remains.
Remove the record last. A crash before registration can leave an orphan that
requires manual inspection. No prefix-based fallback or service permission
expansion.
