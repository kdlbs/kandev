---
created: 2026-12-31
status: complete
requirements:
  - REQ-AGENTS-MCP-APPLY-001
system_design:
  - ../../specs/agents/system-design/task-mcp-application.md
  - ../../specs/agents/system-design/omp-idle-helpers.md
legacy_specs: []
---

# Implementation Plan: Apply MCP changes to idle OMP sessions

## Overview

Fixes [issue 6543](https://github.com/kdlbs/kandev/issues/6543). A saved MCP package change reaches an idle
Oh My Pi (OMP) session within seconds. Two separate defects prevent this today:

1. **The change fails after the restart.** Kandev offers ACP v2 at launch. OMP selects v1, and
   `Manager.InitializeAdapter` falls back. Replacement builds its successor from `PreferACPV2` again, but
   `verifyProviderActivation` calls `provider.Initialize` directly. It receives `LegacyPeerError`
   ("peer selected ACP v1") and records `provider_resume_or_catalog_failed`. The code path is not specific to
   OMP: it affects each ACP v1 peer that launched with v2 preferred.
2. **The change stays pending.** `ProbeProviderBackgroundWorkloads` counts helpers that OMP keeps between turns:
   the Python runner, the shared daemon and the JavaScript eval process. The issue does not list the last one.

Work order 01 comes first. With only the second correction, a pending session with a working agent becomes a
failed session whose agent has been stopped.

## Scope

### In scope

- The ACP version of a replacement provider, for all ACP agents.
- Recognition of the three OMP helpers on Linux and macOS.
- A native OMP conformance test and one public documentation sentence.

### Out of scope

- Preservation of interpreter variables across the restart.
- Windows helper recognition. Those sessions stay pending, as today.
- `ProbeBackgroundWorkloads` and the Background Work UI (issue 6350).
- UI, copy, database and protocol changes.
- Publication is deferred to the assigned PR step.

## Technical approach

Paths are relative to `apps/backend/internal/agentctl/server`.

**Version.** `configureProviderForReplacement` in `process/provider_environment.go` passes `m.cfg.PreferACPV2` to
`configureLocked`. Pass it only if the retired provider used v2 (`m.adapterCfg.ACPProtocolVersion == 2`).
`m.adapterCfg` stays set after the provider stops, and `m.startMu` is already held. Do not call
`InitializeAdapter` during activation: its fallback starts another process, so the generation no longer matches
`TargetScope.ProcessGeneration`.

**Helpers.** Add `ProbeOMPWorkloads` in `process/probe/omp.go`. Reuse `probeWorkloadSnapshot` with a matcher that
skips recognized PIDs, as `probeCursorProcess` does. Read arguments with the existing `ReadCommandLine` of the
Linux and macOS readers. Call it from `ProviderBackgroundWorkloads` in `provider_workloads.go` and
`provider_workloads_linux.go` when `AgentType` is `omp-acp`.

The [helper design](../../specs/agents/system-design/omp-idle-helpers.md) defines the exact shapes and the process
group check.

This is the smallest sufficient change. A generic helper registry has no second user: Cursor needs different
root evidence.

### Compatibility

| Provider | Negotiation | Result |
| --- | --- | --- |
| OMP and other v1 peers, v2 preferred | v2 offered, v1 selected | Successor starts with v1. Fixed by 01 |
| v2 peers | v2 selected | Successor starts with v2, unchanged |
| Preference absent, Codex app-server | No v2 offer | Unchanged |

## Tests

| AC-AGENTS-MCP-APPLY | Test |
| --- | --- |
| 001.7 | `process/acp_preview_test.go` · `TestProviderReplacementKeepsNegotiatedACPVersion` |
| 001.6, 001.9 | `process/probe/omp_test.go` · `TestOMPWorkloads` |
| 001.2, 001.3, 001.7, 001.9 | `api/provider_omp_conformance_test.go` · `TestProviderReplacementOMP` with a real OMP binary |

## E2E tests

No rendered behavior changes. Existing `task-mcp-application.spec.ts` covers the visible states with controlled
receipts. The native test proves the provider path that those fixtures replace.

## Work orders

- [x] [Task 01: Keep the negotiated ACP version](task-01-negotiated-version.md)
- [x] [Task 02: Ignore idle OMP helpers](task-02-idle-helpers.md)

## Verification results

Implementation is complete. Focused process and probe tests, the native OMP 19.8.14 conformance test, changed-file
Go lint, Darwin and Windows probe vet, and a Darwin process-package test build passed. Native OMP execution used
Linux amd64 and Python 3.13. Broad backend suites remain with CI.

Review found that a command which a Python cell sent to the background, and which left the process tree, did not
defer the change. The probe now checks the process group of the Python runner as it does for the JavaScript eval
process. `TestOMPWorkloads` and the native test cover it, and the change applies after that command ends.

The PR also includes a test-only CI fix unrelated to OMP: it aligns the mock review baseline in
`apps/backend/internal/orchestrator/agent_subscriptions_eval_change_request_test.go` with the evaluator snapshot
and verifies that an unchanged observation does not create a wake. This intermittent `main` test failure was
reproduced before the fixture correction; the focused race test now passes 100 repetitions. It changes no product
behavior.

The table below records the temporary prototype
measurements that guided implementation.

Through agentctl with the real binary:

| Turn | Helpers left | Before | With the exclusion |
| --- | --- | --- | --- |
| No tool | none | replaced | replaced |
| Python `print(1+1)` | runner, daemon | blocked | replaced, same conversation |
| JavaScript `console.log(1+1)` | eval process, daemon | blocked | replaced, same conversation |
| `echo hi` | daemon | not measured | replaced, same conversation |
| Python `subprocess.Popen(["sleep", "90"])` | command | blocked | blocked |
| Python `os.system("sleep 91 &")` | command, reparented | not measured | blocked |
| Named `bash` service | service below the daemon | not measured | blocked |

Through an isolated backend and its HTTP API, a saved Configuration change ended as follows:

| Turn | Exclusion only | Both corrections |
| --- | --- | --- |
| No tool | failed, `peer selected ACP v1` in agentctl | applied in 1.2 s |
| Python cell | failed, same error | applied in 0.9 s |
| `echo hi`, OMP approvals off | not measured | applied in 3.7 s and 4.4 s, two sessions |

## Risks

- A restart discards the variables of earlier `eval` cells, and the agent is not told. The requirement now says
  so. The alternative is a change that never applies while an interpreter is alive.
- Python threads that a finished cell left running end with the interpreter. No process shows them.
- A command that a Python cell puts in its own session and detaches from the tree is not visible to the probe.
  Today the interpreter itself blocks replacement, which hides this gap.
- An OMP release can rename a helper. The change then stays pending, as today. The native test detects it.
- macOS uses the same matcher and an existing argument reader, but no native macOS run was made.
