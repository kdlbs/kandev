---
status: draft
system: platform
created: 2026-12-29
owners:
  - kandev
---

# Runtime profiling and performance requirements

## Overview

Platform owns operator diagnostics and cross-cutting runtime efficiency. Domain
systems retain session state, monitoring decisions and plugin installation semantics.
This package prioritizes runtime speed over memory savings. It adds a usable
agentctl profiling path and removes demonstrated redundant background work.

## Requirements

### REQ-PLATFORM-RUNTIME-PROFILING-001: Authenticated agentctl profiles

An authorized administrator can diagnose the agentctl process serving a selected
live session through Kandev, without extracting or disclosing helper credentials.

- **AC-PLATFORM-RUNTIME-PROFILING-001.1:** With profiling enabled and an available
  session runtime, an administrator shall download a valid process-wide heap or
  allocation profile and read memory statistics through Kandev. The result shall
  identify its process-wide scope, not imply session-isolated memory ownership.
- **AC-PLATFORM-RUNTIME-PROFILING-001.2:** With profiling disabled, an unauthorized
  caller, or an invalid target, Kandev shall reject the request without contacting
  an arbitrary destination or exposing credentials. Shared process diagnostics
  shall not be available solely through ordinary session membership.
- **AC-PLATFORM-RUNTIME-PROFILING-001.3:** Missing, replaced, unreachable or
  profiling-disabled helpers shall produce an explicit unavailable result;
  disconnecting a download shall release its resources. A slow downstream
  reader shall not hold up session stop, client replacement or other helper calls;
  concurrent diagnostics shall be bounded. Collection shall not
  start, restart, rotate credentials for, or otherwise replace a helper.

### REQ-PLATFORM-RUNTIME-PROFILING-002: Speed-first runtime efficiency

Changes reduce unnecessary runtime work while retaining existing behavior except for the explicitly described sleep-check handling of unrelated corrupt snapshots.

- **AC-PLATFORM-RUNTIME-PROFILING-002.1:** Sleep-prevention checks shall preserve
  working-state and lease-release behavior and preserve the current lease on an
  actual query failure while reducing allocations and execution time. Corruption
  in an unrelated session snapshot shall not prevent a state-only check.
- **AC-PLATFORM-RUNTIME-PROFILING-002.2:** Background PR monitoring and stalled
  session checks shall preserve their results, freshness and recovery safeguards
  while reducing redundant session loading and decoding for populated inventories.
- **AC-PLATFORM-RUNTIME-PROFILING-002.3:** Compression and plugin installation
  candidates shall be retained only with measured performance benefit and no
  regression in throughput or tail latency under the comparison workload.
  A memory-only improvement shall not justify a runtime slowdown.

- **AC-PLATFORM-RUNTIME-PROFILING-002.4:** Performance assessment shall report
  target-work and foreground results separately, show baseline variability and
  preserve inconclusive outcomes. It shall not claim non-inferiority or a passing
  candidate verdict without a user-selected margin and sufficient evidence. The
  shorter comparison and its limits are defined in the implementation plan.
- **AC-PLATFORM-RUNTIME-PROFILING-002.5:** Turn checkpoint capture shall use less
  time and memory while producing the same checkpoints and path rejections.
- **AC-PLATFORM-RUNTIME-PROFILING-002.6:** Workspace file inventories shall retain
  less memory without slower refresh or search, or different results.
- **AC-PLATFORM-RUNTIME-PROFILING-002.7:** Turn and stream event handling shall
  decode less unused session data while preserving turn and session outcomes.
- **AC-PLATFORM-RUNTIME-PROFILING-002.8:** Backend startup shall use less memory
  without changing password verification cost or login timing equalization.
- **AC-PLATFORM-RUNTIME-PROFILING-002.9:** Repeated database queries shall reuse
  prepared statements within a bounded size, with unchanged results.
- **AC-PLATFORM-RUNTIME-PROFILING-002.10:** Agent event queues shall use less
  memory without slower hand-off or changed limits, ordering or overflow behavior.

## Exclusions

Queue capacity changes; GC tuning; polling interval increases;
new caches; automatic continuous profiling; full process/core dumps; UI changes;
new remote executor transports; arbitrary upstream URL access. Existing sleep
semantics remain owned by [task sleep inhibition](task-sleep-inhibition.md).

## Implementation plans

[Runtime profiling and performance](../../../plans/runtime-profiling-performance/plan.md).
