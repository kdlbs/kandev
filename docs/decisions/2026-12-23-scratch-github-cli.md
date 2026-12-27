# ADR-2026-12-23-scratch-github-cli: Explicit workspace CLI access for scratch tasks

**Status:** accepted
**Date:** 2026-12-23
**Area:** backend

## Context

The [task policy](2026-07-27-task-git-credential-policy.md) selects a
workspace identity but [Git leases](2026-07-31-provider-neutral-git-credential-broker.md)
require an attached repository. Skipping routing on empty inventory selects
the executor's unrelated account.

Connection rows are deleted on disconnect, so a generation stored only on the
active row could be reused by its replacement. PAT bytes are stored separately
from connection metadata; concurrent resolution during rotation could otherwise
expose a replacement token under the prior generation.

## Decision

Use a distinct GitHub CLI purpose for authorized managed scratch sessions.
Allow named CLI and PAT accounts on their configured host with their actual
provider permissions. This includes writes outside attached repositories:
only trusted executors and actors authorized for that workspace credential
may receive it. Never relax Git lease validation or grant App installations
workspace-wide access. Recheck authority and empty inventory at redemption.
Keep workspace credential generations monotonic across connection
disconnection by retaining a high-water mark independently of the active row.
Serialize PAT secret replacement and connection metadata changes against
credential resolution. Scratch issuance and reissue must match the current
persisted generation; never rebind an old capability to a replacement account.

## Consequences

The ordinary CLI runs as the selected account, not a sandboxed subset.
Revocation stops subsequent redemption, not a bearer already delivered.
Disconnected generations remain retired, and a PAT update cannot expose a
replacement token while the old connection metadata is still authoritative.
Publish this distinction for workspace maintainers before rollout.

## Alternatives considered

An identity-only API cannot support ordinary CLI actions. An empty or wildcard
repository in the generic Git helper would weaken unrelated providers. Global
account switching races concurrent workspaces.
Resetting the generation when deleting a connection would let old bearer
capabilities match a replacement. Restoring a previous PAT after a failed
metadata write cannot recall a token already returned to a concurrent
resolver, so secret and metadata changes must share a synchronization boundary.
