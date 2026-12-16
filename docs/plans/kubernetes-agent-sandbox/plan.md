---
created: 2026-11-23
status: implemented
requirements:
  - REQ-EXECUTORS-K8S-SANDBOX-001
system_design:
  - ../../specs/executors/system-design/kubernetes-agent-sandbox.md
legacy_specs: []
---

# Kubernetes Agent Sandbox implementation plan

## Scope

Add a workload option to the Kubernetes executor. Deliver direct Sandbox lifecycle first, exercise extension sources before exposing them in settings, and verify session parity on a real controller. Keep Pod as the default. [Requirements](../../specs/executors/requirements/kubernetes-agent-sandbox.md) · [System design](../../specs/executors/system-design/kubernetes-agent-sandbox.md)

## Work orders

1. [Validate Sandbox profiles and cluster access](task-01-profile-admission.md)
2. [Provision and attach task-owned Sandboxes](task-02-provision.md)
3. [Suspend, resume and clean up compute](task-03-lifecycle.md)
4. [Configure workloads and display compute state](task-04-presentation.md)
5. [Verify controller behavior and document setup](task-05-cluster-parity.md)
6. [Keep stopped Sandboxes paused and label task links](task-06-stop-and-task-titles.md)

## Profile and task status preview

```text
Desktop profile
  Workload type  [Sandbox v]     Source  [Warm pool v]
  Warm pool      [team-workers                       ]
                 [Test connection]

Phone profile
  Workload type
  [Sandbox                 v]
  Source
  [Warm pool               v]
  Warm pool
  [team-workers             ]
  [Test connection]

Task card / list / Active sessions
  Session: Stopped    Sandbox: Paused
```

Use existing form controls and text status treatments. The workload selector precedes the source selector. Only show fields required by the selected source. Stack fields on phones. Spacing is illustrative.

## Verification and release risks

Test the direct Sandbox, referenced template and pool claim against the pinned controller. Verify workspace persistence with an uncommitted sentinel, a stable PVC UID and a changed Pod UID. Exercise session attach, terminal, Git credentials, prepare and VS Code before and after resume. Repeat archive and verify external resources survive. Exercise Pod launch with no CRDs installed. A pool with claim-level storage can cold-start. Record the observed allocation path separately from functional success.

The work orders contain the exact commands. Initial implementation and targeted verification are complete. Work order 06 records the repairs and regression checks from manual testing. Work order 05 records the live controller results and the successful managed run under the 10 GiB limit.

## ASCII UI preview

UI-06 shows the existing Active sessions area after final Stop. [Work order 06](task-06-stop-and-task-titles.md) records the matching rendered checks.

```text
Desktop table
  Task                   Session    Status
  Review Inline Sandbox  ea9fb21e   Sandbox: Paused

Phone card
  Review Inline Sandbox
  Session: ea9fb21e
  Sandbox: Paused
```

The title links to the task on desktop. On phones, the existing card remains the touch target. Long titles wrap without hiding either status. Other columns and actions stay in their existing positions.
