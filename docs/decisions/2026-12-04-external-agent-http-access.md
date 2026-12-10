# ADR-2026-12-04-external-agent-http-access: Scoped HTTP access for external agents

**Status:** proposed
**Date:** 2026-12-04
**Area:** protocol

## Context

Hosted agents can use ordinary HTTPS when their environment permits it. The
existing REST API accepts personal access tokens (PATs) with the account's
permissions. External MCP requires an MCP transport. The Office command client
uses the local agent helper and Office run credentials.

## Decision

Publish a small versioned HTTP route group for external agents. Issue tokens
that work only in this group. The original access levels bind one workspace
per token. The account's current permissions also apply on each request.
[External management delegation](2026-12-06-external-management-delegation.md)
defines broader workspace selection and additional grants on the same route
group.

Submitting a task admits it to the destination's configured workflow.
Automation follows that workflow's policies. The higher token grant
authorizes an explicit launch request at creation.

Reuse Kandev task services and launch admission. Distribute a portable Agent
Skill that describes the HTTP calls and accepts its credentials at runtime.
HTTPS proxies can publish the route group as a single prefix.

Use the release OpenAPI document as the source for route registration, wire
types, and the HTTP client. Generate the Go code for those interfaces. The
native `kandev remote` command uses that client and the same bearer token.

## Consequences

An agent with a shell or HTTP tool can connect without preparing a runtime
binary. The public route group owns its small JSON contract. Task creation,
idempotency, and launch decisions retain their existing owners.

Users can revoke each delegated token independently. Work that Kandev admits
before revocation follows the normal task lifecycle.

The submission grant can cause execution indirectly. The token form and setup
guide explain that effect to the user who delegates the grant.

Changes to operation paths or wire types update the contract used by both Go
implementations. Contract tests cover behavior such as authorization and
idempotency. The generator runs during development and CI.

## Alternatives considered

- **Document existing REST endpoints with ordinary PATs.** The disposable proof
  used this approach. Those PATs grant all regular API operations authorized
  for the account. Publishing the external API requires a scoped credential.
- **Use the Office CLI or invoke External MCP from a wrapper.** The Office CLI
  carries run authority and Office-specific commands. An MCP wrapper adds a
  protocol dependency and retains the broader external tool catalog.
- **Publish new REST handlers and accept ordinary PATs.** That gives the proxy
  a stable route prefix, but the same credential remains usable on other
  reachable Kandev surfaces.
- **Generate the description from handler annotations.** This adds metadata
  beside the routes and a separate client generation step. The small public
  contract can drive both sides directly.

[External agent access design](../specs/integrations/system-design/external-agent-access.md)
