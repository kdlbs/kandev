# ADR-2026-12-29-github-account-access-for-repository-tasks: Account access for repository tasks

**Status:** accepted
**Date:** 2026-12-29
**Area:** backend, security

## Context

Repository-bound tasks could only use `gh` and HTTPS Git on attached
repositories. Agents could not read a linked pull request in a related
repository. With a PAT or named CLI account the restriction was weak: the token
given to the `gh` process already has the account's full access, and the shim
only inspects command arguments. Scratch tasks already get
[workspace CLI access](2026-12-23-scratch-github-cli.md).

## Decision

Managed tasks with attached GitHub repositories also receive a distinct
account-scoped lease when the workspace uses a PAT or named CLI account. It
serves `gh` and HTTPS Git for unattached repositories on the connection host.
It is always on. Attached repositories keep their repository leases, and those
never fall back to the account lease. App installations keep repository-scoped
access. This amends the repository boundary in the scratch CLI decision and the
[task Git credential policy](2026-07-27-task-git-credential-policy.md).

## Consequences

Agents in repository tasks can read, write, and push anywhere the selected
account can. Content that steers an agent, such as a hostile issue or comment,
can reach those repositories too. Operators who need a narrower boundary use a
GitHub App, executor inheritance, or a fine-grained PAT. Revocation stops later
redemption, not a bearer already delivered.

## Alternatives considered

- `gh` only: simpler, but agents could inspect another repository and not clone
  or push it. The user chose both.
- A workspace setting: adds storage and UI. The user chose always on.
- Read-only access outside attached repositories: the shim cannot reliably
  classify GraphQL, extensions, and aliases as reads.
- Extending the scratch scope: its empty-inventory and no-Git checks are
  invariants worth keeping separate.
