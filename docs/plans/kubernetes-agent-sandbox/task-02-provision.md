---
id: "02-provision"
title: "Provision and attach task-owned Sandboxes"
status: done
wave: 2
depends_on: ["01-profile-admission"]
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-K8S-SANDBOX-001
acceptance_criteria:
  - AC-EXECUTORS-K8S-SANDBOX-001.3
system_design:
  - ../../specs/executors/system-design/kubernetes-agent-sandbox.md
---

# Provision and attach task-owned Sandboxes

## Scope

Extend internal/task/models/kubernetes_environment.go and lifecycle/executor_kubernetes_provision.go. Test concurrent launches, process restart after create, claim binding, policy drift and replacement UID rejection before any credential injection.

## Acceptance

A task gets one admitted Sandbox. Each session has independent agentctl credentials and access to its workspace, prepare script, Git, terminals, and VS Code. A failed launch reports the cause without switching runtimes.

## Boundaries

Use the existing executor and task ownership checks. Cluster installation in production and automatic expiration are outside this order.

## Targeted verification

```sh
cd apps/backend && go test ./internal/agent/runtime/lifecycle ./internal/backendapp -run Kubernetes
```

## Implementation results

The task environment checkpoints the admitted Sandbox or SandboxClaim, creation nonce, and verified resource UIDs. Concurrent sessions use one root and the task's persistent workspace. Launch verifies the task root, claim binding, Pod, and PVCs before bootstrap. A warm claim also verifies the admitted source policy and the template label used by the controller's NetworkPolicy selector.

Tests cover concurrent session launches, an interrupted create or bootstrap, stale claim bindings, Pod and PVC replacement, admitted spec drift, and partial writes to the encrypted credential store. Each session has a separate agentctl instance, bearer, environment, and home directory. Agentctl derives each instance bearer from the current task control bearer and instance ID. Control operations continue to use the encrypted task credential. Rotation invalidates streams authenticated under the previous generation. The shared container remains one credential trust boundary.

The focused lifecycle suite passed. A Kind replay verified first-launch root admission against the v1beta1 CRD defaults and reached agentctl bootstrap. Full live controller and transport parity are covered by work order 05.
