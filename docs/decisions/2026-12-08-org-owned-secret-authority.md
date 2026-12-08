# ADR-2026-12-08-org-owned-secret-authority: Org-secret authority and direct defaults

**Status:** proposed
**Date:** 2026-12-08
**Area:** backend

## Context

[Issue #5728](https://github.com/kdlbs/kandev/issues/5728#issuecomment-7418025064) separates central secret access from workspace binding. Step 1 (#5773) delivers workspace Shared secrets to MCPs. Step 2 adds org ownership and direct profile defaults; step 3 adds workspace-provided profile slots.

The maintainer defined three access-policy names without a complete role or workspace-less matrix. The requesting contributor accepted the defaults in the linked requirements on December 8, 2026. They remain proposed upstream product decisions; this record does not claim maintainer approval or an upstream release. Local implementation and verification are recorded in the linked plan.

Current main implements experimental Organizations, but secret rows lack a tenant column. Existing Shared admission exceptions depend on workspace ownership. Existing personal automation choices record their source secret ID and reject a changed profile reference.

## Decision

Keep central value/policy management under `org.config.manage`, separate from workspace `secret.manage` binding. Eligibility does not grant workspace reach. Add `owner_kind = org`, an explicit tenant discriminator, and a separate access policy while preserving personal Global and workspace Shared meanings.

Default to `admins_only`. Broad `org` sharing includes members/admins and excludes guests. `selected_workspaces` accepts owners/collaborators, including explicit guest collaborators, in allowed workspaces. Without a workspace, only identity-evaluable org/admin policy can authorize direct defaults. There is no administrator bypass of selected-workspace context.

New org IDs use a purpose namespace so a deleted org reference can still fail closed while legacy missing-personal behavior remains compatible. This needs no tombstone table and never grants access from the ID alone.

Use the existing policy service and exposure ledger. Check current org policy after exposure, including prompt/shell admission. Deletion denies all accounts under that admission rule, without copying the workspace Shared owner/grant exceptions. Stop/read permissions remain independent, and delivered values cannot be recalled.

Direct defaults remain overridable through existing supported automation personal env choices. A source-ID change invalidates a saved choice until explicit creator repair. This does not establish admin-enforced workspace slots or new override surfaces.

Respect implemented tenant identities now. Default-org initialization assigns only unassigned org-owned rows; existing ownership and assigned tenants survive replay/feature toggles. Broader tenant isolation, profile scoping, and encryption redesign are independent work.

## Consequences

One central rotation serves multiple workspaces without duplicate values, assignments, or per-automation grants. Cross-consumer resolution must carry authoritative actor/workspace/tenant context; widening storage visibility alone is insufficient. Historical rows need ownership information so deletion cannot silently select the wrong admission exception.

Revoking org access can make an exposed task unpromptable and non-executable, including for its owner, until current eligibility is restored. Deleting the org secret leaves that task restricted; operators can still use existing stop controls. A replacement binding alone does not erase historical exposure. Document this tradeoff visibly.

## Alternatives considered

- Make personal Global secrets shared: changes existing access and ownership without consent.
- Reuse workspace Shared owner/grant exceptions: lets workspace authority bypass central revocation.
- Add a second assignment/grant system: duplicates the accepted eligibility and native binding owners.
- Treat every org default as admin-enforced: breaks deliberate existing automation overrides and conflates step 2 with workspace-provided slots.
- Ignore tenant ownership until a future release: exposes a new cross-account sharing path to an already implemented tenant boundary.
- Replace the existing exposure table or implement the full tenancy draft: adds migration/runtime scope unnecessary for this feature.

## References

- [Org-secret requirements](../specs/workspaces/requirements/org-owned-secrets.md)
- [Org-secret design](../specs/workspaces/system-design/org-owned-secrets.md)
- [Workspace Shared decision](2026-11-30-workspace-shared-secrets.md)
- [Automation authority](2026-11-26-automation-credential-authority.md)
