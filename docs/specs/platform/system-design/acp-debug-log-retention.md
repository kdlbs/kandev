---
status: draft
system: platform
requirements:
  - REQ-PLATFORM-ACP-DEBUG-LOG-RETENTION-001
  - REQ-PLATFORM-ACP-DEBUG-LOG-RETENTION-002
  - REQ-PLATFORM-ACP-DEBUG-LOG-RETENTION-003
---

# ACP Debug Log Retention System Design

## Purpose and boundaries

`agentctl/server/adapter/transport/shared/acplog.go` owns log writers and
retention. `agentctl/server/config` and `agentctl/server/utility` own the child
process environment. The diagnostic bundle reader in `internal/debug` is a consumer.

## Requirement mapping

| Requirement | Design section |
| --- | --- |
| `REQ-PLATFORM-ACP-DEBUG-LOG-RETENTION-001` | [Retention](#retention) |
| `REQ-PLATFORM-ACP-DEBUG-LOG-RETENTION-002` | [Environment isolation](#environment-isolation) |
| `REQ-PLATFORM-ACP-DEBUG-LOG-RETENTION-003` | [ACP v2 diagnostics](#acp-v2-diagnostics) |

## Retention

`acpLogManager.prune` applies the age cap and then the count cap, oldest first by
mtime. Both caps call `removeFileIfNoOpenWriter`, which checks the process-local
writer registry and removes the file while holding the same mutex used by
`getWriter`. This makes the check and removal atomic with new writer
registration, so a concurrent frame cannot reopen an unmanaged file after the
janitor checks it.

An active segment held by an entry in `acpLogManager.writers` is not a deletion
candidate, and it still counts toward the count limit. The directory can exceed
the limit only by the number of active writers when no other candidates remain.
The age cap uses the same open-writer check; after an idle writer closes, normal
mtime-based retention can remove its file.

The registry protects only active segments held by this agentctl process.
Rotated segments are not associated with their live writer and may be removed by
retention. A second agentctl sharing the directory is not protected. Cross-process
coordination and rotated-segment grouping are outside this design.

## Environment isolation

Agent subprocesses inherit agentctl's environment, so a nested `go test` could
write through the same flag to the same directory. `KANDEV_DEBUG_AGENT_MESSAGES`,
`KANDEV_DEBUG_LOG_DIR`, and the `KANDEV_DEBUG_ACP_*` settings are removed in one
shared predicate used by `CollectAgentEnvWithoutAdditional`,
`collectAgentEnvWithError`, `sanitizeEnvForAgent`, and ACP terminal creation.
The terminal path applies the predicate to both the inherited environment and
explicit overrides. agentctl reads its own process environment, so its logging
is unaffected.

The `acp` test package gains a `TestMain` that points `KANDEV_DEBUG_LOG_DIR` at a
temporary directory, for developers who run tests from a debug shell. If that
directory cannot be created, the test process exits before running tests.

## ACP v2 diagnostics

At entry to `acpv2.Adapter.handleUpdate`, guard serialization with
`shared.ACPDebugEnabled()`. Marshal the decoded notification once before
staging or projection. Pass it to `shared.LogRawEvent` with `shared.ProtocolACP`,
`a.cfg.AgentID`, the notification session ID and `session_notification`.
This includes replay arrivals and preserves SDK-supported metadata and
`state_update.background` even if projection ignores the update. Draining
staged updates must never log a second arrival. The SDK can discard unknown
fields. Full JSON-RPC inspection remains an explicit debugger operation.

Use the ordered event path in `Adapter.project` after releasing `a.mu` and
before handing shared payloads to consumers. Call `shared.LogNormalizedEvent`
for each session event using its own nonempty `SessionID`. Preserve the
existing parent attribution of child events. Exclude sessionless setup,
authentication and MCP control traffic. Keep logging outside state locks,
use the existing writer and ring, and leave all projection decisions intact.

Isolate the v2 test process with `shared.SetDebugLogDirForTest` before any
fixture runs. Use fresh processes to test both values of the startup flag.

## Failure and recovery

Logging stays best effort. A failed removal is ignored as it is today, and the
next janitor tick retries. Skip an unencodable diagnostic record and continue
projection. Use the existing writer's retry behavior for unavailable storage.
Never copy payloads into ordinary service logs.

## Persistence

Logs remain plain files with the existing naming contract. No migration applies.

## Security

Frames can contain secrets. These changes do not widen who can read them or where
they are written.

## Observability

No new metric. Retention behavior is verified by tests.
