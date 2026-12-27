---
created: 2026-12-22
status: implemented
requirements:
  - REQ-PLATFORM-WINDOWS-VET-001
  - REQ-PLATFORM-WINDOWS-VET-002
  - REQ-PLATFORM-WINDOWS-VET-003
system_design:
  - ../../specs/platform/system-design/windows-static-verification.md
legacy_specs: []
---

# Implementation Plan: Windows Vet runtime

## Overview

Root cause: compiling the orchestrator test package needs 17.5 GiB, more than
the 16 GiB Windows runner has. Test doubles that embed the task repository cause
most of it. Separately, the batched step drops findings because of a Go 1.26.0
defect. See [evidence](evidence.md).

Task 01 restores complete findings and lowers peak memory in the workflow.
Task 02 removes the root cause in test code. Both belong to one PR. Task 01 can
ship alone if requested.

## Scope

### In scope

- One whole-module Vet invocation with lighter compiler settings.
- Runner resource samples and per-package timings.
- One shared repository double for orchestrator tests, with a guard.

### Out of scope

- Go toolchain upgrade to 1.27.5. A separate change, because it needs
  golangci-lint 2.16.0, a new CI base image, and new version pins. It fixes the
  vet cache defect but does not reduce compiler memory.
- Splitting the orchestrator package. Not needed for this problem.
- Moving Vet to Linux. Reconsider only if hosted results miss the target.
- Test doubles in other packages, whose compile cost is small.
- Automatic test selection, runner capacity, and timeout changes.
- Publication is deferred to the assigned PR step.

## Technical approach

The [system design](../../specs/platform/system-design/windows-static-verification.md)
gives the command, the cache reasoning, and the double contract.

## Expected effect (projected, not measured on Windows)

- Peak compile memory falls below 8 GiB after both tasks. A copy without the
  embeddings measured 4.4 GiB, or 2.3 GiB with the task 01 settings. Task 01
  alone measures 9.9 GiB.
- Vet finishes within 30 minutes on every runner, and near the current fast
  group of 12 to 18 minutes. The long tail disappears.
- Up to about half of the observed Vet runner time is recovered.
- Linux race shards and local orchestrator test builds also use less memory.

## Before and after comparison

| Measure | Before | After |
| --- | --- | --- |
| Duration | [evidence](evidence.md) history | Vet step time on PR runs, then the next 20 main and PR runs |
| Memory | 17.5 GiB local | Lock wrapper log locally, sampler lines hosted |
| Disk | One recorded exhaustion | Sampler free space per drive |
| Cache | Compile cache 0.6 to 1.4 GB | Restored and saved sizes in the job log |
| Coverage | 476 packages, 71 without findings | Analyzed count equals selected count |
| Tests | Main shard results and coverage | PR shard results and coverage for orchestrator |

## Work orders

- [x] [Task 01: Complete and bounded Vet](task-01-complete-bounded-vet.md)
- [x] [Task 02: One repository double](task-02-one-repository-double.md)

## Verification results

On the pull request, Windows Vet took 331 s without a compile cache and 166 s
with one, and analyzed 476 of 476 packages. Orchestrator outcomes matched the
baseline apart from the new guard tests, and coverage did not drop. Two runs do
not yet show that runner-to-runner variance is gone.

## Risks

- With task 01 alone, a second large compile under `-p=2` can approach 16 GiB.
  Use the samples to decide whether `-p=1` is needed.
- One invocation keeps all build output until exit. The local peak was 2.6 GiB,
  but a Windows runner has not confirmed it.
- The compile cache grows because it holds two variants of module packages.
- A double that no construction site wraps would stop injecting its behavior.
  Result and coverage comparison detects it.
- Task 02 edits about 72 test files and can conflict with concurrent changes.
