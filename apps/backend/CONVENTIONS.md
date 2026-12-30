## Conventions

- Provider pattern for DI; stderr for logs, stdout for ACP only.
- Pass context through chains; event bus for cross-component comm.
- **Dependency direction:** Shared admission limits used by task models and orchestrator/messagequeue belong in a neutral internal package; task/models must not import the higher-level orchestrator/messagequeue package.
- Production Git commands must use `subproc.NewGitCommand` with a classified `subproc.RunGit*` helper, or hold a classified admission slot across streaming `Start`/`Wait`. Do not construct raw Git commands outside `internal/common/subproc`; choose `interactive`, `lifecycle`, or `background`.
- Managed Git final preparation runs immediately before `Start` and owns the full `Start`-to-`Wait` lifecycle. Network callers choose finite post-admission budgets; use `AfterAcquire` builders so queue wait is outside the execution budget. Shared lifecycle code belongs in `internal/common`, and agentctl keeps only compatibility wrappers.
- **Shared code:** Put logic used by both agentctl and the backend in `internal/common/*`. Do not import across that binary boundary or maintain duplicate implementations.
- **Startup configuration ownership:** `internal/common/config/catalog.go` and `source.go` own the stable operator catalog, discovery, precedence, provenance, and typed values; managed agentctl children receive a private subset contract. Do not reparse stable env in executors or copy YAML into public child environments.
- **Windows code:** Keep pure string and path helpers untagged so non-Windows tests cover them. Guard platform API calls with `//go:build windows`. Add packages needing native coverage to the `test-windows` job in `.github/workflows/backend-tests.yml`.
- **Event-bus wildcard parity:** New NATS wildcard subscriptions must verify equivalent `MemoryEventBus` semantics in `go test ./internal/events/bus`. `EventBus.Publish` completion means transport/enqueue, not remote NATS subscriber processing; never use publication as a local ordering acknowledgement. If a waiter must not release until local state is armed, use a construction-supplied synchronous local notifier or durable state transition before publishing fan-out, and test with an async/NATS-like bus fake as well as `MemoryEventBus`.
- **Execution access:** Workspace-oriented handlers (files, shell, inference, ports, vscode, LSP) MUST use `GetOrEnsureExecution(ctx, sessionID)` — it recovers from backend restarts by creating executions on-demand. Only use `GetExecutionBySessionID` for operations that require a running agent process (prompt, cancel, mode).
- **Testing:** For backend test changes, load [backend-tests.md](../../.agents/skills/tdd/references/backend-tests.md).
  It covers time, cleanup, filesystem fixtures, environment isolation, and subprocess helpers.

### Topic rules

Also read each topic your change touches.

- [Task and workflow writes](conventions/tasks-and-workflows.md): workflow,
  step, task, plan, title or executor profile writes and their events.
- [Repository providers](conventions/repository-providers.md): provider
  identity, branches, remote URLs and PR status sync.
- [Database writes](conventions/persistence.md): SQLite transactions and
  workspace deletion side tables.

### Goroutine ownership and leak testing

Every long-running goroutine must have a single owner with explicit start and stop semantics:

- **Lifecycle:** the type that spawns the goroutine also exposes `Start(ctx)` / `Stop()` (or equivalent). `Start` registers on a `sync.WaitGroup`; `Stop` cancels the goroutine's context (or closes a `stopCh`) and `wg.Wait()`s for drain. Idempotent on both ends. Restartable services must reset stopped state and create a fresh cancellable context/cancel under the same mutex used by `Stop`; cover `Stop` → `Start`. `internal/integrations/healthpoll`, `internal/jira`, `internal/linear`, and `internal/github` pollers are the canonical shape.
- **E2E reset invariant:** `seedData`/backend are worker-scoped, so any workspace-scoped state a global poller reads (for example `github_review_watches`) must be deleted in `cmd/kandev/e2e_reset.go` before task deletion — otherwise the poller recreates rows mid-reset and later tests see duplicates. Add a `Delete...ByWorkspace` cascade when introducing a new poller-backed entity.
- **Cancellation:** the goroutine selects on `ctx.Done()` (or `stopCh`) in every long wait. Never use `time.Sleep` in a retry/backoff loop — use `time.NewTimer` inside a `select` that also watches the shutdown signal (see `lifecycle.StreamManager.sleepOrStop`).
- **Detached helpers:** event handlers and short-lived `go func()` calls in `internal/orchestrator/` and `internal/agent/runtime/lifecycle/` must accept a cancellable context (or check the owning type's shutdown signal) and return promptly when it fires.
- **Leak testing:** Packages that spawn goroutines add `goleak.VerifyTestMain(m)` in `TestMain`. Bound polling goroutines and stop them with `t.Cleanup`. Explain any unavoidable `goleak.IgnoreTopFunction(...)` suppression.
