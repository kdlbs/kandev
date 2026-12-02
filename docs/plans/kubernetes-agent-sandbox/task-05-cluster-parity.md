---
id: "05-cluster-parity"
title: "Verify controller behavior and document setup"
status: done
wave: 5
depends_on: ["04-presentation"]
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-K8S-SANDBOX-001
acceptance_criteria:
  - AC-EXECUTORS-K8S-SANDBOX-001.1
  - AC-EXECUTORS-K8S-SANDBOX-001.2
  - AC-EXECUTORS-K8S-SANDBOX-001.3
  - AC-EXECUTORS-K8S-SANDBOX-001.4
  - AC-EXECUTORS-K8S-SANDBOX-001.5
  - AC-EXECUTORS-K8S-SANDBOX-001.6
system_design:
  - ../../specs/executors/system-design/kubernetes-agent-sandbox.md
---

# Verify controller behavior and document setup

## Scope

Extend the existing Kind fixture with a pinned v1.0.12 installation and a separate Pod-only control. Add kubernetes-agent-sandbox.spec.ts in the containers project. Document supported sources, namespace RBAC, storage and diagnostics in docs/public/executors.md.

## Acceptance

Run both control and Sandbox profiles. Record workspace and ownership evidence for direct, template and pool sources. Verify terminal, Git and VS Code status after resume for all three sources. Open the VS Code workbench after resuming an inline Sandbox. Verify cleanup on archive and deletion.

## Boundaries

Use the existing executor and task ownership checks. Cluster installation in production and automatic expiration are outside this order.

## Targeted verification

```sh
cd apps/web && KANDEV_E2E_CONTAINERS=1 pnpm e2e:run --project=containers kubernetes-agent-sandbox
```

## Verification results

The rootless Kind run launched the Pod control before installing Agent Sandbox v1.0.12. After installation, it created a direct Sandbox, bound its workspace PVC and started its Pod. The live run exposed two launch issues. Kubernetes added default Retain policies, and the executor suppressed a provisioning error. After both fixes, a preserved-cluster replay verified direct launch, the prepare script, scoped authentication, terminal creation and the VS Code status request.

The same replay stopped a sibling session, suspended the final session, reset the environment and resumed on a replacement Pod. The PVC UID and uncommitted Git file survived. Archive exposed a stale sibling record pointing to the retired Pod. A regression test now verifies cleanup accepts the retired Pod UID only for the same Sandbox identity. A rebuilt replay passed direct Sandbox archive cleanup. The replay checked VS Code status and observed code-server running in the restored Pod. The browser test now checks the Paused and Running states on the task page, then opens the editor and checks that its workbench loads after resume.

The final preserved-cluster replay passed direct Sandbox, named template and warm-pool claim cases in one Playwright test with no retries. Each case suspended compute, resumed with a new Pod UID and the same PVC UID, and retained an uncommitted Git file. Archive and delete removed the task-owned resources. The operator pool survived. That run did not distinguish a warm allocation from a cold start.

The managed runner passed on a fresh Kind cluster under a 10 GiB systemd limit. It ran the Pod control before installing the controller, then exercised all three Sandbox sources. The initial run revealed that the test-owned warm pool recreated Pods during fixture teardown. The test now deletes its pool after checking that it survived task cleanup. The passing run reused the managed build artifacts and completed in 7.9 minutes with no retries.

A fresh Kind run verified that the pool claim reused a waiting worker by matching its Sandbox, Pod and PVC UIDs. Each of the three sources fetched a known private commit through the session terminal before and after resume. The Git fixture rejected anonymous access. The warm-pool fixture allowed DNS and access to the Git fixture. The test passed on its first attempt in 4.1 minutes and removed its cluster. This run used prebuilt artifacts and skipped the global artifact freshness check.

A subsequent fresh Kind run passed with the artifact freshness check enabled and the 10 GiB systemd limit. Opening the stopped inline task left compute paused. Explicit terminal activation and session Resume retained the workspace, and the VS Code workbench loaded after Resume. The same run verified template and warm-pool resume and resource cleanup.
