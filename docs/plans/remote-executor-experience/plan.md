---
created: 2026-12-17
status: implemented
requirements:
  - REQ-PLATFORM-REMOTE-CONTINUITY-005
  - REQ-PLATFORM-REMOTE-METRICS-001
system_design:
  - ../../specs/platform/system-design/remote-executor-continuity.md
  - ../../specs/platform/system-design/remote-session-metrics.md
legacy_specs: []
---

# Implementation Plan: Remote executor experience

## Overview

Use option A for estimates. Keep recovery notices actionable while consolidating healthy status in the task cloud.

## Scope

### In scope

Create task, remote chat progress, status metrics, and Appearance help on desktop and phone.

### Out of scope

New collectors, provider APIs, billing, new status items and changes to recovery actions.

## Technical approach

Remove both inline estimate mounts in task-create-dialog-form-body.tsx. Place a separate accessible info button beside the selected remote executor. Hover, focus or click opens both estimates. Tap opens a sheet. Escape or dismissal restores focus without changing selection. Keep the action row clear.

Update projectRecoveryConnection and the client parser together. Keep explicit recovery ahead of the fresh launch case. Defer to existing progress through fresh agent startup, including workflow transitions on a ready environment. Reconcile stale stopped summaries before rendering advice or Resume.

Add effective collection state to Snapshot and its web type. Clarify both Appearance labels so users understand display covers host and session while collection remains global. Keep the existing subscription in StatusSurfaceMetrics and select the source by active task and session. Update source badges and tooltips in both styles. In ExecutorEnvironmentDisclosure show connectivity and recovery first, CPU, memory and disk usage second, and machine specifications last. Keep machine identity scoped to the authorized task environment response.

| Runtime                                        | Transport and identity                                             | Outcome and evidence                                                 |
| ---------------------------------------------- | ------------------------------------------------------------------ | -------------------------------------------------------------------- |
| Sprites                                        | agentctl via existing metrics stream, exact task/session/execution | Distinct host and remote fixture in readings                         |
| SSH, remote Docker, Kubernetes, remote plugins | Same stream only with proven remote identity and available samples | Apply same selector, cover missing or ambiguous sources in isolation |
| Local and worktree                             | No eligible remote session                                         | Show host readings in isolation                                      |

Reuse existing settings with optional measurement bytes and task-scoped machine metadata. Keep all session controls usable independently of sampling. Use the existing phone Status drawer and its subscription lifetime. No hover dependency.

## ASCII UI preview

### UI-01: Present recovery estimates before launch

AC-PLATFORM-REMOTE-CONTINUITY-005.3 via remote-01-estimates.spec.ts and mobile-remote-01-estimates.spec.ts.

```text
Before: [Sprites] / retention / recovery / [Workflow]
Desktop: [Sprites] [i] > File lifetime / Missed messages
Phone:   [Sprites] [i] > Bottom sheet with both facts
   [Cancel] [Start task]
```

The form scrolls above fixed actions. The phone sheet wraps both estimates and returns focus on dismissal. Order and grouping are required. Values and spacing are illustrative.

### UI-02: Distinguish preparation from interruption

AC-PLATFORM-REMOTE-CONTINUITY-005.4 and AC-PLATFORM-REMOTE-CONTINUITY-005.5 via remote-02-preparation.spec.ts and mobile-remote-02-preparation.spec.ts.

```text
Desktop and phone chat
Before: Preparing environment... / Lost connection [Details]
After:  Preparing environment... [Hide details]
          Uploading agent controller
        [Preparing workspace...]
Failure: Setup failed
Next step with fresh session on prepared environment:
  Environment prepared          [Show details]
  Starting agent Codex...
  [Queue instructions to the agent...]
Healthy: [Task cloud] > Sandbox ready / Connected / Last saved
Phone:   Tap cloud > Environment and session sheet
Without task cloud: [Connected] above input > Session details
Later interruption: Connection lost [Details]
```

Progress scrolls with chat above the fixed composer. Preserve genuine warnings on both layouts. Order and grouping are required. Values and spacing are illustrative.

### UI-03: Follow the selected task in status metrics

AC-PLATFORM-REMOTE-METRICS-001.1, AC-PLATFORM-REMOTE-METRICS-001.2, AC-PLATFORM-REMOTE-METRICS-001.3 via remote-03-metrics.spec.ts and mobile-remote-03-metrics.spec.ts.

```text
Before: Host CPU / memory only
Desktop bar / phone Status drawer
Host or no task:  CPU 38%   Memory 62%
Remote task:  [cloud] CPU 1%   Memory 58%
Task cloud popover / phone sheet:
  Sprites sandbox                 Ready
  Connection                  Connected
  Last saved                     10:38
  Files and missed messages

  CPU                  8 vCPUs          1%
  Memory               9.1 / 15.6 GiB  58%
  Disk (/)             4.7 / 98.3 GiB   5%

  Processor           AMD EPYC / Family 25
  Architecture                     x86_64
  Operating system       Ubuntu 26.04.1 LTS
  [Reset environment]
Waiting:      [cloud] CPU --    Memory --
Display off:  hidden
```

Keep the existing status item and phone grid. Share the selected remote values with the environment panel, including disk even when the compact bar fits only two metrics. Values are illustrative.

## Tests

- AC-PLATFORM-REMOTE-CONTINUITY-005.3 in components/task-create-dialog-form-body.test.tsx, components/executor-recovery-estimate.test.tsx covering “updates estimates on profile change”.
- AC-PLATFORM-REMOTE-CONTINUITY-005.4 and AC-PLATFORM-REMOTE-CONTINUITY-005.5 in components/task/executor-settings-button.test.tsx (shows active session facts) and lib/session-recovery-summary.test.ts covering “accepts preparing without discarding revisions” and runtime_storage_test.go TestRemoteContinuityProjection.
- AC-PLATFORM-REMOTE-METRICS-001.1, AC-PLATFORM-REMOTE-METRICS-001.2 in lib/remote-session-metrics.test.ts covering “rejects mismatched and expired sources” and service_test.go TestExecutionCollectionFlag.

- AC-PLATFORM-REMOTE-METRICS-001.3 in machine_linux_test.go TestRemoteMachineFacts and executor-settings-button.test.tsx covering partial machine data.

## E2E tests

- AC-PLATFORM-REMOTE-CONTINUITY-005.3 in chromium tests/task/remote-01-estimates.spec.ts and mobile-chrome tests/task/mobile-remote-01-estimates.spec.ts
- AC-PLATFORM-REMOTE-CONTINUITY-005.4 and AC-PLATFORM-REMOTE-CONTINUITY-005.5 in chromium tests/task/remote-02-preparation.spec.ts and mobile-chrome tests/task/mobile-remote-02-preparation.spec.ts
- AC-PLATFORM-REMOTE-METRICS-001.1, AC-PLATFORM-REMOTE-METRICS-001.2, AC-PLATFORM-REMOTE-METRICS-001.3 in chromium tests/task/remote-03-metrics.spec.ts and mobile-chrome tests/task/mobile-remote-03-metrics.spec.ts

## Work orders

- [x] [Task 01: Present recovery estimates before launch](task-01-estimates.md)
- [x] [Task 02: Distinguish preparation from interruption](task-02-preparation.md)
- [x] [Task 03: Follow the selected task in status metrics](task-03-metrics.md)

## Verification results

Task 01 remains complete after locale revalidation. Task 02 is complete with current desktop and Pixel 5 evidence for all six scenarios: delayed first start through controlled production Sprite upload success/failure, manual A-to-B workflow startup and failure, real transport interruption/resume through reload, remote Details after restart, shared task-cloud status and Connected fallback, and scoped continuity projection. Failed startup shows the actual PUT error after reload with valid recovery and no stale Resume; pending Resume remains disabled through reload with matching session/attempt and unknown prompt outcome. The controlled upload fixture exercises the production PUT implementation over loopback and is not cloud provisioning. The scoped projection pass used exactly four test inputs, excluded 670 unrelated test files and overlaid no production source. The full orchestrator/send-now fixture suite was not run on this Sprite per instruction; attempt 01 records pre-change undefined symbols and attempt 02 exited 143, which does not establish OOM. Task 03 is complete with desktop and Pixel 5 evidence for selected-task readings, isolation and machine facts. The full orchestrator/send-now fixture compilation was not run on this 8 GiB Sprite as instructed; the scoped projection pass is not a full package pass. Controlled Sprite transport is not real cloud provisioning. Session Cost remains deferred; see [Task 02 results](task-02-preparation.md#results) and [Task 03 results](task-03-metrics.md#results).

## Risks

A resume can resemble initial launch. Compare both under delayed attachment. Linux CPU may include other workloads. Disclose scope and verify first-sample behavior before showing any value.

## Decisions

2026-12-17. The user rejected the two-line footer beside Start. AC-PLATFORM-REMOTE-CONTINUITY-005.3 and profiles now compare A through D pending selection. Repeat profile switching, zoom and phone checks for the selected version.

2026-12-17. The user replaced the proposed session Details metrics with selection-driven status metrics. AC-PLATFORM-REMOTE-METRICS-001.1 and .2 change the earlier host-only presentation in AC-UI-APP-STATUS-BAR-001.6 and .7. Repeat readings and isolation across both styles and phone Status. No executor name or Details link in the metrics item.

2026-12-17. The user selected A for profiles (005.3) and confirmed task-dependent metrics. Repeat profile switching with focus, pointer and touch. For 005.5, the user suggested combining the Connected chip with the task cloud. The proposed shared panel replaces the healthy row where available. Verify shared-status and interruption with contrasting sandbox and session states.

2026-12-17. The user selected the shared cloud panel for shared-status (005.5) and requested resource usage inside it. Repeat readings and isolation (AC-PLATFORM-REMOTE-METRICS-001.1 and .2) with the panel open during selection changes. Task 03 builds on the disclosure in Task 02.

2026-12-17. The user requested machine specifications in the selected cloud panel. Extend UI-03 with the machine-specs scenario (001.3) and repeat readings and isolation across desktop and phone. Defer Session Cost.

2026-12-17. The user moved connectivity and recovery above usage, followed by machine specs in UI-03 (AC-PLATFORM-REMOTE-METRICS-001.3). Repeat machine-specs on desktop and phone to check visual and reading order.

2026-12-17. User observed an unchecked-history warning and Resume while a new workflow agent was starting after preparation. Extend AC-PLATFORM-REMOTE-CONTINUITY-005.4 beyond first environment creation. Repeat first-start, workflow-agent-start and interruption on desktop and phone. Capture transient notices before and after reload.

2026-12-18. The user clarified the AC-PLATFORM-REMOTE-CONTINUITY-005.4 recovery-state evidence: STARTING plus uncertain/reconnecting metadata alone does not prove a user Resume. Require current task/session/attempt identity and the matching persisted delivery-recovery block. Keep the real warning and blocked progress visible while reconciliation runs, and assert uncertain delivery when the open block proves an unknown prompt outcome. This replaces the earlier interpretation that generic STARTING/recovery metadata could stand in for a pending Resume; the requirement itself is unchanged.

2026-12-18. The user authorized isolated Sprite upload verification through the existing filesystem PUT and executable-check boundary, with upload-boundary and UI evidence recorded separately when they are not one end-to-end flow. For AC-PLATFORM-REMOTE-CONTINUITY-005.4, the browser failure proof remains a real UI initialization failure, not an actual upload-to-UI failure. For AC-PLATFORM-REMOTE-CONTINUITY-005.5 Details, use genuine Sprites executor metadata with controlled local transport and no cloud calls; `mock_remote` alone is local. This clarifies fixture and evidence scope without replacing either acceptance criterion.

2026-12-18. The user clarified projection authority through the authorized continuation: when an executor-running row exists, its runtime is authoritative for remote recovery context; use the selected profile executor type only when no running row exists. This supersedes treating a selected Sprites profile as proof of a remote runtime when the observed row is local. AC-PLATFORM-REMOTE-CONTINUITY-005.4 is unchanged. Remote Details verification uses genuine Sprites metadata with controlled local transport and no cloud calls; a live session may correctly show Reconnecting during reconciliation.
