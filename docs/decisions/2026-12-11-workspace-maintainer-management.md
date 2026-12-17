# ADR-2026-12-11-workspace-maintainer-management: Fixed workspace resource management authority

**Status:** accepted
**Date:** 2026-12-11
**Area:** backend

## Context

Workspace maintainers need to create and jointly manage team integrations without changing centrally provisioned credentials or their recipients. Existing workspace scopes bundle these operations with owner-only administration. Credential eligibility grants use, so it cannot identify management authority. MCP source identifies provenance, and individual creator identity would recreate the dependency on one teammate.

## Decision

Add the fixed maintainer role and separate authoring scopes. Persist immutable `team_managed` on Shared secrets, MCP definitions, and integration connections. Default legacy and owner-created configuration to protected; maintainer-created configuration belongs to the team. Owners may opt in at creation. Keep profile and repository credential assignments owner-managed. Preserve native runtime eligibility and transcript protections.

## Consequences

The owner can provision a working workspace while multiple maintainers author independently. Every mutation path must enforce the persisted resource authority before effects, including replacement, copy, OAuth completion, and cleanup. Management authority cannot be switched in place in this change; a future switch requires an explicit contract and concurrency design. These controls do not prevent extraction of values already delivered into an agent or shell.

## Alternatives Considered

- Grant existing management scopes: exposes deletion, relocation, and protected credential configuration.
- Creator-only management: prevents equal team authoring when a creator leaves or is unavailable.
- General custom roles or field-level policy: adds a permission editor and lifecycle beyond the current requirement.
- Mutable protection: adds concurrent policy-transition machinery without a requirement to change authority in place.
