---
status: active
system: integrations
created: 2026-12-28
owners:
  - Kandev
---
# GitHub connection health requirements

## Overview

GitHub is optional. Integration health describes configured connections that need
attention, while GitHub actions retain their own setup and access checks.
Integrations owns this contract because persisted provider connection state is
its source of truth; system Health and Improve Kandev consume that state.
This extends [workspace authentication](github-authentication.md) without changing
credential routing or granting access across workspaces.

## Requirements

### REQ-INTEGRATIONS-GITHUB-CONNECTION-HEALTH-001: Optional GitHub connection health

- **AC-INTEGRATIONS-GITHUB-CONNECTION-HEALTH-001.1:** When no workspace has a configured GitHub connection and status
  is read successfully, GitHub authentication shall contribute no issue to the
  Health card or global issue indicator on desktop or phone. Other issues remain visible.
- **AC-INTEGRATIONS-GITHUB-CONNECTION-HEALTH-001.2:** When any configured connection is invalid, suspended or revoked,
  Health shall report it, including when another connection remains active.
  Workspaces without connections shall not inflate the degraded count.
- **AC-INTEGRATIONS-GITHUB-CONNECTION-HEALTH-001.3:** With no active GitHub connection, invoking Improve Kandev shall
  offer GitHub setup and prevent contribution submission, including when the user
  saved a preference to skip its introduction. An empty Health issue list shall
  not prove GitHub readiness. Active connections do not grant access outside
  their workspace; existing operation-specific authorization remains authoritative.
- **AC-INTEGRATIONS-GITHUB-CONNECTION-HEALTH-001.4:** An unavailable provider or failed status read shall not be treated
  as confirmed empty configuration. Existing diagnostics shall remain visible.
  After configuration or repair, refreshed health and a reopened action shall
  reflect the new state without a backend restart.

## Out of scope

Credential selection, connection copying, new providers, rate-limit policy,
workspace permissions and a redesign of Health or Improve Kandev.

## Related documents

- [Design](../system-design/github-connection-health.md)
- [Implementation plan](../../../plans/github-optional-health/plan.md)
