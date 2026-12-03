---
id: "01-profile-admission"
title: "Validate Sandbox profiles and cluster access"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-K8S-SANDBOX-001
acceptance_criteria:
  - AC-EXECUTORS-K8S-SANDBOX-001.1
  - AC-EXECUTORS-K8S-SANDBOX-001.2
system_design:
  - ../../specs/executors/system-design/kubernetes-agent-sandbox.md
---

# Validate Sandbox profiles and cluster access

## Scope

Extend profile parsing, persistence, validation and connection testing in internal/agent/kubernetes and internal/kubernetes/handlers.go. Cover all four source forms, Pod defaults, forbidden discovery, insufficient RBAC and an installed CRD with no responding controller.

## Acceptance

A Kubernetes profile defaults to Pod when the workload type is absent. Pod operations work on a cluster with no Sandbox APIs.

A profile administrator can save an inline Sandbox or SandboxTemplate, a namespaced template reference, or a warm pool reference. The connection test identifies unsupported APIs, denied operations, and controller readiness problems.

## Boundaries

Use the existing executor and task ownership checks. Cluster installation in production and automatic expiration are outside this order.

## Targeted verification

```sh
cd apps/backend && go test ./internal/agent/kubernetes ./internal/kubernetes
```


## Result

Profiles save all four source forms through the existing administrator-only
configuration path. Named sources resolve in the executor namespace. Inline
sources use strict v1beta1 manifests. Omitted workload types continue to use
Pods without Sandbox discovery.

The Sandbox connection test reports missing and forbidden APIs separately,
reviews namespace permissions for the selected root and Pod transport, and checks
the live controller against an owned, disposable probe. It verifies the
controller-to-Pod owner chain before checking exec and port-forward. Probes use
UID-preconditioned foreground cleanup. A warm pool with claim-level storage
reports cold provisioning.

The targeted backend package tests passed with `-trimpath`.
