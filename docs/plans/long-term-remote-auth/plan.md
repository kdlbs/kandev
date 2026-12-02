---
created: 2026-11-30
status: in_progress
requirements:
  - REQ-EXECUTORS-KUBERNETES-TASK-POD-001
  - REQ-AGENTS-DURABLE-STATE-001
system_design:
  - ../../specs/executors/system-design/kubernetes-task-pod.md
  - ../../specs/agents/system-design/agent-durable-state-contract.md
legacy_specs: []
---

# Phase 1A implementation plan

## Scope

Implement only the scope and acceptance criteria in Task 01. Phase 1A
addresses [issue #5590](https://github.com/kdlbs/kandev/issues/5590) by
preserving native Codex ACP sessions across Kubernetes worker Pod replacement.

The linked requirements, system designs, and ADRs provide context for future
phases.

## Requirements and designs

- Kubernetes task Pods ([requirements](../../specs/executors/requirements/kubernetes-task-pod.md),
  [design](../../specs/executors/system-design/kubernetes-task-pod.md),
  [storage ADR](../../decisions/2026-11-30-kubernetes-split-pvc-storage.md)).
- Agent durable state ([requirements](../../specs/agents/requirements/agent-durable-state-contract.md),
  [design](../../specs/agents/system-design/agent-durable-state-contract.md),
  [credential architecture ADR](../../decisions/2026-11-30-agent-remote-credential-architecture.md)).

## Implementation order

1. Qualify API-key and gateway authentication against the
   `@agentclientprotocol/codex-acp` minimum runtime floor. The verified floor is
   `2.12.1`; any managed version at or above it qualifies. See
   [the runtime manifest](../../../apps/backend/internal/agent/agents/managed_npm_runtime_versions.json).
2. Use TDD to persist the `split-v1` layout for new managed PVCs. Cover main and
   companion mounts, admission, journal placement, and missing-Pod replacement.
3. Use TDD to add the Codex ACP `AgentStateSpec`, including the TOML overlay
   and ephemeral handling for OAuth file copies.
4. Update the Kubernetes public docs and run the work order's verification.

## Work order

- [ ] [Task 01: Kubernetes split-v1 PVC layout and Codex durable state](task-01-k8s-split-pvc-and-codex-durable-state.md)

## Verification

Run the exact commands in Task 01. Record the minimum CLI qualification, live
Kind and Kata storage evidence, and check results in its `Results` section.

The [follow-up Kata test](https://github.com/kdlbs/kandev/issues/5590#issuecomment-7304899061)
verified a fresh PVC without an init container: Kubernetes auto-created
`workspace` and `state` with UID/GID 1000 and `fsGroup: 1000`, worker writes
succeeded, companion isolation held, and Pod replacement preserved both markers.

## Verification results

The documentation catalog, specification lint, backend unit/race tests, and the
minimum-floor `@agentclientprotocol/codex-acp@2.12.1` qualification passed. Live
Kind could not run in this workspace because it has no cluster and its Docker
environment cannot start a healthy Kind kubelet; the external AKS Kata
bare-`subPath` test is recorded in Task 01 `Results`. A local Kind/DinD rerun
remains desirable on a cluster-capable runner.
