---
id: "01-runtime-secret-context"
title: "Use an internal context for runtime secrets"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-RESUME-REMOTE-AUTH-001
acceptance_criteria:
  - AC-EXECUTORS-RESUME-REMOTE-AUTH-001.5
system_design:
  - ../../specs/executors/system-design/resume-remote-auth.md
---

# Use an internal context for runtime secrets

## Summary

Make the lifecycle manager's runtime secrets independent of the user who
launched the session.

## Scope

Add `runtimeSecretContext` to the lifecycle package and use it where the
manager persists, reveals, updates, and deletes runtime secrets, including the
Kubernetes token refresh.

## Exclusions

- The generic secret store and user secret visibility.
- Session resume authorization in the API layer.

## Acceptance

1. A runtime secret persisted under one user resolves for a different user
   resuming a non-Docker session.
2. A different user's cleanup deletes the runtime secret.
3. User secrets keep their per-user scoping.

## Regression evidence

| Scenario | Criterion | Check |
| --- | --- | --- |
| Persist as user A, resolve and delete as user B on the real secret store | 001.5 | `TestRuntimeSecretsResolveAcrossUsers` |
