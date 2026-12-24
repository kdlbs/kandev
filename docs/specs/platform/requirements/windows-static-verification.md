---
status: active
system: platform
created: 2026-12-22
owners:
  - kandev
---

# Windows static verification requirements

## Overview

Maintainers rely on the Windows compile job to find defects in code that only
Windows selects. The job must report every finding, finish well inside its time
limit, and leave enough evidence to diagnose a slow run. Platform owns shared
CI execution guarantees. [CI performance](ci-performance.md) owns workflow-wide
timing.

## Terminology

- **Vet:** Static analysis with the default `go vet` checks, targeting
  `windows/amd64`.
- **Selected package:** A backend module package that the Go toolchain includes
  for that target.

## Requirements

### REQ-PLATFORM-WINDOWS-VET-001: Complete findings

**Intent:** A passing check must mean every selected package was analyzed.

#### Acceptance criteria

- **AC-PLATFORM-WINDOWS-VET-001.1:** When Vet runs, the system shall report
  findings for every selected package. Any finding shall fail the compile job
  and `Run Backend Tests`.
- **AC-PLATFORM-WINDOWS-VET-001.2:** The findings shall not depend on package
  order, invocation grouping, or results cached by an earlier run.
- **AC-PLATFORM-WINDOWS-VET-001.3:** Draft pull requests, ready pull requests,
  merge groups, and pushes shall keep the same coverage, job names, and
  required check names.

### REQ-PLATFORM-WINDOWS-VET-002: Bounded resource use

**Intent:** Vet must not depend on spare disk or paging capacity of a hosted
runner.

#### Acceptance criteria

- **AC-PLATFORM-WINDOWS-VET-002.1:** Compiling any single package for Vet on
  four processors shall use less than 8 GiB of peak memory.
- **AC-PLATFORM-WINDOWS-VET-002.2:** On the standard hosted Windows runner,
  Vet shall finish within 30 minutes and without exhausting disk space. The
  job time limit and runner class shall not increase.
- **AC-PLATFORM-WINDOWS-VET-002.3:** A test change that gives an orchestrator
  test double its own copy of the full task repository method set shall fail a
  backend test with the name of the type.

### REQ-PLATFORM-WINDOWS-VET-003: Diagnosable runs

**Intent:** A slow or cancelled run must show where time and resources went.

#### Acceptance criteria

- **AC-PLATFORM-WINDOWS-VET-003.1:** While Vet runs, the job log shall record
  processor count, installed memory, page file size, free disk, and periodic
  samples that name the largest compiling package. A cancelled run shall keep
  the samples taken before cancellation.
- **AC-PLATFORM-WINDOWS-VET-003.2:** When Vet completes or fails, the job log
  shall list the slowest packages. When Vet succeeds, it shall also report the
  number of packages analyzed. When Vet fails, it shall state that the number is
  unavailable.
- **AC-PLATFORM-WINDOWS-VET-003.3:** A diagnostic failure shall not change the
  Vet result.

## Out of scope

- Larger, paid, or external runners, and longer job limits.
- Automatic test selection and permanent profiling jobs.
- Running Vet with build tags that the current step does not use.
