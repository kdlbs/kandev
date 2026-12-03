---
created: 2026-11-24
status: in_progress
requirements:
  - REQ-EXECUTORS-HOST-001
system_design:
  - ../../specs/executors/system-design/control-plane-execution.md
legacy_specs: []
---

# Disable control-plane host execution

## Delivery order

Implement these work orders in sequence. The runtime guards land first. The second order delivers safe live updates, authorization, persistence and first-boot deployment locks. The last order delivers the admin UI, client feedback and operator documentation. A partially enforced restriction must never appear active.

1. [Enforce placement and host process admission](task-01-runtime-admission.md)
2. [Apply instance policy on save and startup](task-02-startup-activation.md)
3. [Build executor policy settings and explain restricted actions](task-03-capability-feedback.md)

## Risks and verification

An early probe can start before task admission exists. A surviving process can outlive its database session. Use process-launch spies for admission tests and real owned child processes for restart tests. Verify Kubernetes admission with host discovery unavailable. Test the disabled setting as a compatibility control. Each order records its results before the next begins.

## ASCII UI preview

UI-02. Settings > Executors > Executor policy. In this example, deployment disables SSH and the administrator has selected Local for disabling. The impact summary appears before Save. Use existing settings rows on desktop and stacked, labeled controls on phone. Reasons stay visible without hover.

```text
Executor policy
Local        [Disabled]
Worktree      Disabled because Local is disabled
SSH           Disabled by deployment
Kubernetes   [Enabled]

Saving stops Local and Worktree tasks and host shells.
[Save changes]
```

Show Applying while cleanup runs. On failure keep the affected types disabled and display the cleanup status. For a stale edit, reload current selections and ask the operator to review them. Verify AC-EXECUTORS-HOST-001.7 and .8 with keyboard and touch.

On a phone, open Executors from the settings index, then select Executor policy. Use the same form for the single-user administrator when authentication is off. On both layouts, executor rows fill the settings content width. Each installed plugin provider has its own named row beneath the plugin-wide switch. Verify a saved change after reload and check that deployment locks persist.

UI-01. New task executor selector with the restriction active. Desktop and phone use their existing selector or sheet. Place the reason in the scrolling option list so keyboard and touch users can read it. Example names and spacing are illustrative.

```text
Executor
  Local        Unavailable
  Worktree     Unavailable
  Local execution is disabled on this instance.
  Kubernetes   Select
```

Apply the same inline explanation at host terminal and login entry points. If no worker is eligible, show “A worker executor is required.” Verify AC-EXECUTORS-HOST-001.6 at both viewport sizes.

[Requirements](../../specs/executors/requirements/control-plane-execution.md) · [System design](../../specs/executors/system-design/control-plane-execution.md)

Live worker launch and resume require a configured remote worker and credentials. Verify AC-EXECUTORS-HOST-001.4 there before closing the live-worker validation work. Phone checks used Chrome emulation.
