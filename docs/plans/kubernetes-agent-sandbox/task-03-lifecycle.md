---
id: "03-lifecycle"
title: "Suspend, resume and clean up compute"
status: done
wave: 3
depends_on: ["02-provision"]
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-K8S-SANDBOX-001
acceptance_criteria:
  - AC-EXECUTORS-K8S-SANDBOX-001.4
  - AC-EXECUTORS-K8S-SANDBOX-001.5
system_design:
  - ../../specs/executors/system-design/kubernetes-agent-sandbox.md
---

# Suspend, resume and clean up compute

## Scope

Extend lifecycle/executor_kubernetes_cleanup.go, executor_kubernetes_reconnect.go and orchestrator recovery. Exercise two sessions, final stop racing start, reset with dirty files, archive during creation, foreign UIDs, and cleanup retries after controller delay.

## Acceptance

Stopping the last active session releases compute. Resume restores the same persistent workspace. Stopping one session preserves running siblings. Reset rebuilds runtime state while preserving workspace data.

Archive and delete remove only verified task-owned resources. Ambiguous identity blocks mutation. An external volume, shared template, or warm pool survives cleanup.

## Boundaries

Use the existing executor and task ownership checks. Cluster installation in production and automatic expiration are outside this order.

## Targeted verification

```sh
cd apps/backend && go test ./internal/agent/runtime/lifecycle ./internal/orchestrator/... -run Kubernetes
```

## Verification results

The fake-controller lifecycle test launched two sessions against one Sandbox. Stopping the first kept the Sandbox running. Stopping the last requested suspension, and a second stop succeeded. The reset service test retained the recorded task environment. The cluster work order tracks verification of Pod replacement and workspace contents after resume. The Kubernetes tests across the orchestrator packages also passed under the 10 GiB limit.
