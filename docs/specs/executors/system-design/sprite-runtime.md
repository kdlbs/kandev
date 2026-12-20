---
status: draft
system: executors
created: 2026-12-17
requirements:
  - REQ-EXECUTORS-SPRITE-RUNTIME-001
  - REQ-EXECUTORS-SPRITE-RUNTIME-002
---

# Sprite runtime compatibility design

## Purpose and boundaries

Keep provider-specific transfer, connection and environment handling inside the Sprites executor. Continue to present the existing private agentctl control and instance clients to lifecycle code.

## Requirement mapping

| Requirement | Design section |
| --- | --- |
| REQ-EXECUTORS-SPRITE-RUNTIME-001 | Control flow |
| REQ-EXECUTORS-SPRITE-RUNTIME-002 | Data and contracts |

## Components and responsibilities

Inspect the pinned sprites-go client and current supported provider transport before adding code. Prefer a maintained implementation that covers both backends. Identify the actual named Sprite's backend from the authenticated provider response on creation and lookup. Keep selection per resource because organizations can own both generations. Preserve legacy behavior for established compatible resources. Never interpret permission errors or timeouts as a capability signal.

## Control flow

1. Verify command execution, required policy support and destination ownership before sending private files. Use the existing Sprite 1 upload and proxy where supported. On Sprite 2, avoid legacy directory listing and oversized filesystem writes. Check all helper, skill and credential read/write paths.
2. Stream large managed artifacts over a binary-safe non-TTY exec channel into a unique restricted temporary file. Verify size and SHA-256 against the local artifact before publishing under the expected owner and mode by same-filesystem rename. Reject traversal and symlink substitution. Remove partial files on cancellation. Bound retries to transient errors within the launch budget.
3. Use a provider-supported private port connection for HTTP and WebSocket traffic. If unavailable, test a binary-safe exec relay with fixed loopback destinations, concurrent streams, half-close, cancellation and bounded teardown. Keep the listener private, including on the host. Cover control lookup, idle reclaim, instance creation, terminal, Git and reconnect. Close every child and socket when its owner detaches. No public URL or persistent keepalive.
4. Verify health, protocol version and session ownership before attachment. Delegate replay to [remote continuity](../../platform/system-design/remote-executor-continuity.md).

## Data and contracts

Use existing executor profile environment values for the Kandev Go profile. Start with GOMEMLIMIT=4GiB, GOMAXPROCS=2 and GOGC=50 as trial defaults. Supply unset values before repository setup and controller launch and independently in the validated per-instance environment on each launch. Preserve explicit settings and credential filtering. Check the actual compiler environment. Go's memory target applies per process and can be exceeded. Tune only with measured build completion and controller latency.

## Failure and recovery

Distinguish unavailable transport, insufficient token scope, file integrity failure and missing resource. Preserve retained disks on failure. Never retry by silently using another credential or starting fresh. A platform change during an open task does not migrate that task.

## Persistence

Use the existing profile and saved resource identity. Keep temporary transport state out of durable task records. Recreate connections on demand and leave the delivery journal in place.

## Security

Never put token values or uploaded content in arguments, reports or logs. Keep trusted executable installation separate from user-writable checkout content. Scope cleanup to the exact resource created by the attempt. Do not copy production credentials into test VMs.

## Observability

Record provider generation, transport, transfer phase, byte count and bounded outcome categories. Redact remote output. Measure time to first healthy request and verify successful traffic after reconnect.

## Related decisions

Follow [retained journal ownership](../../../decisions/2026-12-15-remote-journal-ownership.md) and [setup timeout ownership](../../../decisions/2026-08-12-setup-timeout-owns-launch-budget.md).
