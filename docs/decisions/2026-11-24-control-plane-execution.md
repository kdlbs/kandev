# ADR-2026-11-24-control-plane-execution (Instance policy controls executor admission)

**Status:** proposed

**Date:** 2026-11-24

## Context

Workspace defaults and executor profiles are mutable. Host discovery and shell services also run independently of task profiles.

## Decision

Combine a read-only deployment minimum with durable administrator selections. The effective policy is their union plus the Local dependency of Worktree and host-only tools. Apply it to the actual execution target and to host process services. Reconcile surviving local processes before reporting readiness. Keep executor definitions and user data intact.

## Alternatives considered

Deleting local profiles misses host services and changes stored settings. Redirecting every helper to a worker requires a separate contract for workspace selection and credentials.

## Consequences

The settings editor follows the instance authentication mode. With authentication off, anyone with access to the instance can edit its saved choices. Use deployment locks for restrictions that must survive edits through the UI or API. Changing the deployment lock requires a restart. A deployment-only switch would protect first boot but force redeployment for routine changes. A UI-only setting would leave first boot and configuration reset outside operator control. A deployment can operate with host-only features unavailable. An unresolved local process can delay readiness and requires an operator-visible diagnostic.
