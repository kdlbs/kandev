# Agent runtime

`internal/agent/runtime/` owns launch, resume, stop, and observation through `runtime.Runtime`. Its facade delegates to the lifecycle manager. Run-owned executions use `runtime.LaunchSpec.Owner` (`kind=run`) with durable run-session identity. Admission fails closed before allocation and lifecycle registration. `runtime.Start` rolls back failed startup. Task launches retain task and session checks.

**Run scheduling ownership:** `internal/runs/` is generic; `internal/runs/models` owns the shared run-row and run-event data contracts. Only `internal/backendapp/` constructs and owns the single `internal/runs/scheduler` and its lifecycle. Office adapters may depend on runs, but generic runs must not import `internal/office` or its subpackages. Office retains launch, causation, routing, and backpressure policy. See ADR `2026-09-26-run-contract-ownership`.

**Runtime environment invariant:** `Agent.Runtime().Env` applies to every ACP subprocess entry point. Route new overrides through host-utility probes and sessionless prompts into agentctl child processes before sanitization; cover probe DTO, prompt DTO, and child-process boundaries. Host utility probes must use the same profile-resolved `HOME`, `GH_CONFIG_DIR`, and credential-selection inputs that the eventual launch receives; compose structured env blocks once and propagate them across create/configure/start/reconfigure, test both profile/host mismatch directions, and never emit secret or token values.
**System storage cleanup:** Install-wide cleanup providers live under `internal/system/storage/` and share the storage mutation gate for conflicting cache operations. Go-cache cleanup deletes eligible build data in place, preserving its root, ownership marker, and root `fuzz` corpus. It validates mount identity at traversal and removal boundaries; a missing mount identity must fail closed. Threshold discovery and deletion are bounded and resume across calls in the same process. The persisted `go_cache.allow_cleanup_while_busy` option bypasses activity and idle admission only for Go-cache cleanup; other providers retain their existing gates.
**Convention:** only `internal/agent/runtime/` (and code that pre-dates Phase 1 migration) may import `runtime/lifecycle` or `runtime/agentctl` directly. New consumers — workflow engine actions, cron-driven trigger handlers, future task-tier callers — should depend on `runtime.Runtime` or narrow local interfaces for the lifecycle-owned capability they consume. Existing call sites are migrated through later phases of task-model-unification.

**Lifecycle Manager** (`internal/agent/runtime/lifecycle/`) manages agent instances under the runtime:
- `Manager` (`manager.go`, `manager_*.go`) - central coordinator for agent lifecycle
- `ExecutorBackend` interface (`executor_backend.go`) - abstracts execution environment (Docker, Standalone, Sprites, SSH, Kubernetes, Remote Docker)
- `ExecutionStore` (`execution_store.go`) - thread-safe in-memory execution tracking
- `session.go` - ACP session initialization and resume
- `streams.go` - WebSocket stream connections to agentctl
- `process_runner.go` - agent process launch and management
- `profile_resolver.go` - resolves agent profiles/settings
**Lifecycle callback identity:** Process callbacks must retain the launched PID and generation captured when scheduled, revalidate both before state/I/O, and ignore delayed callbacks from replaced processes and duplicates; test replacement before start and after waits. Prompt callbacks and asynchronous prompt errors must likewise carry immutable execution, session, prompt-generation, and turn evidence captured at the result boundary; never reread mutable execution snapshots later, because a successor prompt may already own them. Settle through the correlated terminal path and test both replacement-execution and same-execution successor-prompt races. Event handlers must not synchronously call lifecycle-manager methods that can reacquire a lock held by the event publisher; terminal event payloads must carry immutable identity/admission evidence for that boundary. Add a regression that blocks any manager generation read while publishing the terminal event. Retained agentctl adoption restores its authenticated descriptor, SQL generation, stream owner, projected cursor, and active submission before intake or prompt admission; replay uses bounded pages through the normal inbox, canonical projection, lifecycle, and ACK path. Do not call ACP initialize, load, resume, or new during adoption. Identity, journal, cursor, or projection errors fail closed and keep Stop available. `features.agentSurvival` controls process lifetime only.

**agentctl client** (`internal/agent/runtime/agentctl/`) is the HTTP/WS client used by the lifecycle manager to talk to a running agentctl instance. It is a runtime-tier package and should not be imported outside `internal/agent/runtime/`.
`RuntimeOwner` and `RecoveryCoordinator` in this package own local agentctl availability, runtime leases, and bounded in-process replacement. The system admin retry route fences requests by backend boot, runtime epoch, and snapshot revision. The child-kill route under `/api/v1/e2e/` is mounted only when `KANDEV_E2E_MOCK=true`.

**Agent discovery vs. ACP probing:** discovery answers only whether an agent executable is available; authentication, protocol compatibility, and supported models or modes belong to the ACP probe path, not installation gates. MiniMax uses native `mcode acp`, dynamic encoded model IDs and executor-owned `~/.minimax`; do not relocate its auth files because their identity includes the absolute auth-home path.

**agentctl** is an HTTP server that:
- Runs inside Docker containers or as standalone process
- Manages agent subprocess via stdin/stdout (ACP protocol)
- Exposes workspace operations (shell, git, files)
- Supports multiple concurrent instances on different ports

Standalone agentctl is launched in its own process group so terminal Ctrl+C is handled by the backend lifecycle manager first; do not share the backend's foreground group, which bypasses supervised shutdown and can leak ACP subprocesses.
