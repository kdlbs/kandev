---
status: current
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
| REQ-EXECUTORS-SPRITE-RUNTIME-001 | Control flow, [Sprite destruction](#sprite-destruction) |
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

For AC-EXECUTORS-SPRITE-RUNTIME-001.5, treat a Sprite 1 filesystem upload as input owned by the guest. For the controller, copy the regular file into a fresh private staging directory under the verified root-owned destination directory using the privileged installer. Check the copy’s size, digest, mode and owner before atomic rename. Never grant executable privileges to the guest-owned inode. Use attempt-specific paths so normal and interrupted cleanup can remove both files and the empty staging directory without following links. Preserve Sprite 2 streaming and guest-owned destinations.

For AC-EXECUTORS-SPRITE-RUNTIME-001.4, preserve already classified command errors through cleanup. Normalize SDK errors once into safe HTTP, exit, cancellation, timeout, network or unknown outcomes. Classify typed transient transport failures before discarding raw errors. Tie known script codes to their issuing operation (36 size, 37 digest, 38 mode, 39 owner). Distinguish filesystem write, streaming, promotion, executable check and cleanup when evidence allows. Never infer a script phase from an unrelated exit. Log generation, attempt and safe category only alongside existing safe telemetry. Stop on failed cleanup and preserve the original category for diagnosis. Reuse the bounded retry loop with a fresh temporary path and input per attempt.

For Sprite 1, WriteFileContext uses the SDK HTTP client for the whole PUT. Give file transfer its own context-bound client policy so the 30-second API timeout cannot truncate an otherwise healthy upload. Retain the shorter caps on unrelated calls. For Sprite 2 verify RunStreaming dial, write and completion deadlines separately. The earliest parent launch or upload deadline wins across retries. A per-request network timeout while budget remains is distinct from parent expiry. Unwrap typed network failures inside filesystem and URL errors without serializing them.

Map exits 30 through 35 only within the transfer script, 80 and 81 to the input gate, and a failed executable probe to verification. Failed cleanup is terminal even when the original error is retryable. Keep both safe categories in diagnostics. Sanitize before completeStepError, preparation events and error wrapping. Use the same safe category for the step and the launch failure.

Follow CreateInstance through the manager, handleLaunchFailure, buildLastAgentError and handleLaunchFailed. Preserve bounded causes through normalization and reload independently of asynchronous process bootstrap. A current failed installation remains visible with or without a saved preparation result or start ID. Settle only its owning failed turn as error terminated with durable reply outcome none. Preserve successful empty replies and superseding turns.

Carry allowlisted installation stage and reason through bootstrap failure projection and persisted setup details. Render localized failure and appropriate existing actions on desktop and phone, including after reload. Unknown details fall back to helper installation failure. Gate empty-turn and recovery notices on actual launch and history evidence, preserving real interruptions. No raw command, stderr, path, token or payload belongs in user messages.

Distinguish unavailable transport, insufficient token scope, file integrity failure and missing resource. Preserve retained disks on failure. Never retry by silently using another credential or starting fresh. A platform change during an open task does not migrate that task.

## Sprite destruction

For `AC-EXECUTORS-SPRITE-RUNTIME-001.6` and `.7`, task reset first resolves the
launch-time secret reference persisted on the task environment. Direct teardown
uses the token metadata carried by its executor instance. The environment row
outlives individual session running rows and stores no literal token. Matching
running-row metadata may supply resource-bound token metadata for older
environments that do not have the persisted reference. Use the current profile
token only when neither resource-bound source can resolve a token. Resolve
resource-bound metadata first, then a cached token for the same non-empty
execution ID, then an explicitly marked current-profile fallback. The cache is
scoped to a non-empty execution ID, and every failed destroy evicts its entry so
a retry resolves the supplied metadata again. A typed provider 404 or the exact
provider error `sprite not found` proves the sandbox absent only when destroy
used resource-bound token metadata. The same responses from a profile fallback
are ambiguous and preserve the task environment row as a cleanup error. Generic
not-found text, authorization failures, and other errors also preserve the row.

## Persistence

When Sprite launch uses a secret-store reference for its encrypted token,
persist that reference with its task environment so cleanup can identify the
owning account after session running rows are removed. Keep it internal to the
backend API model. Do not persist literal tokens there. Keep temporary
transport state out of durable task records. Recreate connections on demand and
leave the delivery journal in place.

## Security

Never put token values or uploaded content in arguments, reports or logs. Keep trusted executable installation separate from user-writable checkout content. Scope cleanup to the exact resource created by the attempt. Do not copy production credentials into test VMs.

## Observability

Record provider generation, transport, transfer phase, byte count and bounded outcome categories. Redact remote output. Measure time to first healthy request and verify successful traffic after reconnect.

## Related decisions

Follow [retained journal ownership](../../../decisions/2026-12-15-remote-journal-ownership.md), [setup timeout ownership](../../../decisions/2026-08-12-setup-timeout-owns-launch-budget.md), and [resource-bound Sprites destroy credentials](../../../decisions/2026-12-23-sprites-destroy-token-provenance.md).

## Implementation plans

- [Remote environment setup review fixes](../../../plans/remote-environment-setup-review-fixes/plan.md)
