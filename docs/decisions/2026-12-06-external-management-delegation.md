# ADR-2026-12-06-external-management-delegation: Delegate external Kandev management

**Status:** proposed
**Date:** 2026-12-06
**Area:** protocol

## Context

The external agent API gives HTTPS clients discovery and submission access
to one workspace. A user who delegates management needs a single connection
across their workspace set and the ability to manage tasks, sessions,
workflows, and agent profiles. Workspace visibility and organization
configuration authority are independent in Kandev.

## Decision

Keep the external API and its bearer credential. Make workspace reach and
action grants independent on newly issued tokens. A token can cover
explicit workspace IDs or the issuing account's current readable
workspaces. Every operation applies the token's grant and the account's
current authorization to the resources it affects. Organization-level
operations use the account's organization scopes.

Give changes to execution configuration and permanent deletion separate
grants. Each also requires the applicable management grant and live
authorization. The Manage Kandev preset starts with both opt-ins off.

Declare management operations in the existing OpenAPI contract. Call the
same application services used by the UI and other clients. Make the
operation's scope, authorization, error contract, and retry behavior
reviewable before exposing it. Use the existing versioned route prefix,
release assets, and generated CLI client.

The caller supplies the origin and token. Token names are account labels.
Client brands, user-agent strings, and hosting providers do not participate
in operation selection or authorization.

## Consequences

One token can reach workspaces the account gains access to later when the
user selects all workspaces. A permission change affects subsequent
requests without requiring a replacement credential.

Configure agent execution can change how Kandev runs profiles and
workflow automation. When a local executor runs that configuration, an
agent can run commands on the Kandev host. The token form describes
that authority before issuance. Permanent deletion applies to eligible
resources within the granted workspace or organization boundary and uses
the owning service's confirmations and cleanup.

The public management contract grows with explicit operations. Each
operation keeps the authorization, validation, and side-effect rules of its
owning service. Existing single-workspace grants retain their behavior.

Keep external token bindings in a companion table. Older releases can use
personal access tokens against the upgraded database.

## Alternatives considered

- **Issue one token per workspace.** This handles a fixed set of workspaces.
  The client would need more credentials when the user gains access, and
  workspace grants do not express organization configuration authority.
- **Relay general HTTP with a personal access token.** This uses existing
  routes directly. It also exposes a larger credential surface and ties
  callers to response shapes used by the browser.
- **Create a second management API and CLI.** Separate endpoints would
  repeat transport setup, proxy configuration, and client discovery for
  an account that uses both submission and management.

[External management design](../specs/integrations/system-design/external-management.md)
· [External agent HTTP access](2026-12-04-external-agent-http-access.md)
