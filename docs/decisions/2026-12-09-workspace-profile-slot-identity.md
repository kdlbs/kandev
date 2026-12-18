# ADR-2026-12-09-workspace-profile-slot-identity: Workspace credential input identity

**Status:** proposed
**Date:** 2026-12-09
**Area:** backend

## Context

Step 3 of [#5728](https://github.com/kdlbs/kandev/issues/5728#issuecomment-7418025064) needs per-workspace credentials on one shared profile. #5781 already owns secret eligibility and runtime exposure; duplicating these would create conflicting authorities. Review fixes in [6511c9b6](https://github.com/kdlbs/kandev/commit/6511c9b6ce753d9f8128b75c10e3d6c9a214ecdc) show that stale preservation can resurrect removed bindings or bypass changed destinations.

## Proposed decision

Store a server-generated opaque slot ID on each supported native profile input. Bind by `(workspace_id, slot_id)`. The native declaration owns profile kind, concrete profile ID, and input location; clients cannot invent IDs or reuse IDs across inputs. Profile managers request the workspace source; the server returns its identity.

Preserve the ID only while the same input stays workspace-provided. Env identity is concrete profile + env key + AgentID/ExecutorID. Provider-key identity additionally includes provider kind and credential destination URL, using the same normalization semantics as the runtime validator so harmless textual normalization does not force rebinding. Slot removal, recipient/key/destination change, and profile copy mint a fresh identity. Labels, model changes, unrelated fields, and secret rotation do not.

This defines the credential's declared recipient, not a sandbox against its existing profile manager. Arbitrary flags, scripts, runtime upgrades, and shell behavior retain their existing trust boundary. Do not build a general executable fingerprint or infer network destinations from arbitrary env values.

Store immutable owner profile kind/ID on bindings solely for enumeration/cleanup, derived server-side from the declaration; do not duplicate mutable input or destination identity. Inert bindings are not active secret references. Use native profile owners for declarations, the task/workspace repository for binding metadata, and `secrets.Service` for eligibility, value release, and exposure. Bindings authorize no use independently. Patches carry expected binding revision and slot identity; no whole-profile timestamp fence or cross-store cleanup transaction is required for slot replacement safety.

## Alternatives

- `(profile kind, profile ID, field key)` alone permits remove/recreate to silently reactivate old workspace choices.
- A semantic hash has the same remove/recreate problem when configuration returns to its previous value.
- Atomically deleting every binding on each profile edit couples the separate settings and task stores, profile copy, import, and concurrency paths.
- Duplicating profiles per workspace meets the credential difference but loses the requested shared profile and duplicates future maintenance.
- A generic credential input registry or new grant service adds formats and authority owners unnecessary for these three native input types.

The opaque ID adds one native metadata field per source and one binding relation. It prevents stale resurrection without the maintenance cost of the alternatives. Old orphan binding rows are inert; normal profile/workspace deletion removes them through existing owners, without a new cleanup daemon.

## Consequences and links

Existing binaries may ignore new source fields and therefore cannot safely execute these configurations. Document rollback via restoring the pre-feature backup or explicitly removing/reconfiguring slots on the new binary before downgrade; no compatibility with an old reader is promised.

- [Requirements](../specs/workspaces/requirements/workspace-profile-slots.md)
- [System design](../specs/workspaces/system-design/workspace-profile-slots.md)
- [Org-secret authority](2026-12-08-org-owned-secret-authority.md)
