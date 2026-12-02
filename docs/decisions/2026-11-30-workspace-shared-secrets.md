# ADR-2026-11-30-workspace-shared-secrets: Workspace-owned shared secrets

**Status:** accepted
**Date:** 2026-11-30
**Area:** backend

## Context

Every stored secret belongs to one account. A Workspace secret is that account's secret restricted to one workspace.
Launch resolves each secret with the launch account's authority.
A team that wants one credential for every member therefore has two options today:
each member supplies a personal secret, or the owner approves each automation through a Workspace grant.
A user asked for credentials that the owner configures once and that colleagues use by workspace role, with management and use kept separate.

A secret that enters an agent environment is readable by anyone who can direct that agent or open its shell.
Permission to use a secret is therefore permission to read it.

The [automation credential authority decision](2026-11-26-automation-credential-authority.md) rejected
"resolve repository-bound Workspace secrets for every workspace member with `session.prompt`",
because that would grant use for existing bindings without an owner's decision.

## Decision

Add a second secret ownership kind: a Shared secret belongs to one workspace, not to an account.
Only an account holding `secret.manage` on that workspace can create, change, reveal, or delete it.
Management follows the workspace's current owner, including after ownership transfer.

Each Shared secret has a use policy, separate from management:

- `owner` (default): only the current workspace owner can use it at runtime. Workspace grants still apply.
- `collaborators`: any account whose current workspace role is owner or collaborator can use it. Viewers never can.

The owner chooses `collaborators` explicitly for each secret, and the UI states that use implies read access.
This narrows the rejected alternative: no existing secret or binding changes, and use opens only by a per-secret owner action.

Kandev checks the launch account's current role at each environment resolution, and the current caller's role at each prompt or shell admission to a task that received a Shared secret.
Kandev records each release of a Shared secret value into a task environment.

Personal Workspace secrets, Global secrets, personal bindings, and Workspace grants keep their contracts.
The ownership kind is a stored value so that a later organization-owned kind needs no change to existing rows.

## Consequences

A team configures a credential once, and role changes revoke use for future launches and admissions.
A collaborator who can use a Shared secret can obtain its value through an agent. This trade-off is explicit and opt-in.
A process that already received the value retains it until it stops.
Prompt and shell admission gain one lookup for tasks that received a Shared secret.
Converting an existing personal secret into a Shared secret is out of scope. The owner creates a Shared secret and rebinds.

## Alternatives considered

- Make every owner-created Workspace secret workspace-owned through migration. This changes who manages existing secrets after an ownership transfer without an explicit action.
- Store a Shared secret with an empty owner. Rows with an empty owner are visible to every caller as legacy pre-auth data.
- Grant use by `session.prompt` alone. That scope does not express an owner's decision to share a credential.
- Keep per-automation grants only. Each new automation and ordinary task still needs a separate owner action.
- Protect every transcript of a task that received a Shared secret. Workspace transcript access already exposes agent output, and the use policy governs who can obtain the value.

## References

- [Shared secrets requirements](../specs/workspaces/requirements/shared-secrets.md)
- [Shared secrets design](../specs/workspaces/system-design/shared-secrets.md)
- [Automation credential authority](2026-11-26-automation-credential-authority.md)
- [Repository secret scopes](2026-08-03-scope-and-merge-repository-secrets.md)
