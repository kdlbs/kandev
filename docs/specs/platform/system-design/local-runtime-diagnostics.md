---
status: draft
system: platform
requirements:
  - REQ-PLATFORM-LOCAL-RUNTIME-001
---

# Local runtime reliability for platform

## Purpose and boundaries

Platform owns shared runtime startup, background work and failure reporting. Task state and credentials stay with their existing owners.

## Requirement mapping

[REQ-PLATFORM-LOCAL-RUNTIME-001](../requirements/local-runtime-diagnostics.md) maps to the following control flows in acceptance order.

## Components and control flow

### Start host utilities through the macOS temporary root

Resolve the OS default root once before allocation and registration in NewRegistry and hostutility. Use the same physical path for lease validation and teardown. Keep configured roots strict and retain Lstat checks on descendants. Reject resolution failures before allocation.

### Bound SQLite retention scans

Capture EXPLAIN QUERY PLAN and rows visited for both queries. Restrict work to ordered indexed windows before expensive checks where equivalent. Preserve eligibility predicates, batch limits, cursor order and transactional progress. Roll back interrupted writes. Compare ten matched runs and foreground writer latency.

### Avoid duplicate native tool discovery

Trace preparation IDs before coalescing. Share only concurrent reads with the same preparation, server, effective config and authorization. Keep waiter cancellation independent. Clear on completion and bypass sharing for approval or explicit recovery. Preserve other adapters and never cache failures across sessions.

### Make late stream disconnects idempotent

Fence handleStreamDisconnect by execution and startup generation. Classify only confirmed removal as benign. Retain recovery and failure publication for live owners and surface unknown persistence failures.

### Separate expected inactivity from operational failures

Branch on established repository identity, caller cancellation and the provider sentinel at the emitting sites. Preserve transport status, notification retry behavior and child log forwarding. Never filter arbitrary log text.

## Data, persistence and recovery

Reuse the existing execution identities, queue records and error types. No schema or public API change is planned. Recheck durable ownership after restart before acting. Uncertain outcomes retain their evidence and follow the owning service's recovery policy.

## Security and observability

Keep raw command output, credentials and filesystem paths out of new diagnostics. Use bounded reason codes and durations. Retain unexpected errors and separate them from confirmed lifecycle transitions.

## Related decisions

- [Runtime ownership](../../../decisions/0025-runtime-cleanup-uses-executors-running.md)
- [Storage ownership](../../../decisions/0045-install-wide-storage-maintenance.md)
