---
created: 2026-12-01
status: in_progress
requirements:
  - REQ-AGENTS-DURABLE-STATE-001
  - REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-001
system_design:
  - ../../specs/agents/system-design/agent-durable-state-contract.md
  - ../../specs/executors/system-design/remote-agent-credentials.md
legacy_specs: []
---

# Phase 1B implementation plan for multi-agent durable state

## Overview

This package is Wave 2, Phase 1B (Task 02) of Long-Term Remote Agent Auth
& Durable State. It starts from main at `3ca28cd416b3`, which includes PR
#5610 (`aed7d1e115c2`). Read this plan and execute the four work orders below.
Each work order owns its red and green tests and implementation results.

Pin the native state layout first. Then qualify the additional agents on
Kubernetes `split-v1` and reuse that resolver in the other remote executors.
Add reconciliation after each executor can identify its private state root.

## Scope

### In scope

- Qualify `claude-acp`, `codex-app-server`, `copilot-acp`, `cursor-acp`,
  and `omp-acp` for direct environment credential delivery. Keep
  `codex-acp` API-key and ACP gateway behavior as the Phase 1A baseline.
- Store `state_layout` per session. Preserve historical native paths and
  use the private state plane for new qualified sessions.
- Reconcile orphaned state on compute start and recovery. Remove state
  on explicit deletion, preserve idle-parked state, and account for Docker
  state storage.

### Out of scope

- Executor profile `auth_mode` and credential migration.
- Settings UI, `llm_proxy.v1`, OpenCode proxy wiring, and enterprise token minting.
- Additional agent declarations, local/worktree storage changes, and remote
  executor plugins.

## Source contracts

- [Agent durable state requirements](../../specs/agents/requirements/agent-durable-state-contract.md)
  and [system design](../../specs/agents/system-design/agent-durable-state-contract.md).
- [Remote agent credentials requirements](../../specs/executors/requirements/remote-agent-credentials.md)
  and [system design](../../specs/executors/system-design/remote-agent-credentials.md).
- [Split managed PVC storage](../../decisions/2026-11-30-kubernetes-split-pvc-storage.md)
  and [cross-executor storage and authentication](../../decisions/2026-11-30-agent-remote-credential-architecture.md).
- [Pi credentials](../../specs/agents/system-design/pi-remote-auth.md),
  [idle runtime parking](../../specs/executors/system-design/idle-runtime-parking.md),
  [Docker storage bounds](../../specs/executors/system-design/docker-storage-bounds.md),
  and [Kubernetes retained compute](../../specs/executors/system-design/kubernetes-retained-compute.md).

## Technical approach

- `task_sessions` owns the pin. The Phase 1A Kubernetes agent-state policy
  and home keys already carry per-session evidence in `executors_running`.
  The shared Kubernetes inventory deliberately omits those keys. Read only
  the exact session's evidence when adopting a historical layout.
- Resolve `AgentStateSpec` after the orchestrator selects the concrete agent.
  Qualify the effective command, auth method, and state-home override together.
  A `MinRuntimeVersion` is an inclusive SemVer floor (`>=`).
- Let the executor attest to its private storage and supply the root. Reuse
  `hex(sha256(SessionID)[:16])` on all supported executors. The agent directory
  is a child of that hash. Process replacement leaves both paths stable.
- Use a private, environment-owned named volume on each Docker daemon for
  `/var/lib/kandev/sessions`. Use the Docker volume usage report to include
  its bytes. The existing journal path stays outside that mount.
- Reconcile via authenticated agentctl control. Build the keep set from
  session rows in the physical storage scope. The set includes stopped,
  parked, and resumable terminal sessions. Cleanup targets the exact hash
  after deletion commits or waits for the next authoritative reconcile.

| Executor and storage scope | New qualified session | Compatibility and evidence |
| --- | --- | --- |
| Kubernetes `split-v1`, exact task PVC | `/var/lib/kandev/sessions/<hash>/<agent>` | Adopt the Phase 1A pin. Preserve the tmpfs home for existing ephemeral sessions. Exercise same-session replacement and a new sibling. |
| Kubernetes legacy managed PVC, `existing_claim`, `empty_dir` | `ephemeral_home_only` | Exercise launch and resume on the original tmpfs home. |
| Local Docker, exact task environment and daemon | Named volume under `/var/lib/kandev/sessions` | Keep historical `~/.kandev/agent-sessions/<instance_id>` bind mounts. Exercise fresh creation, retained attach, and owned replacement. |
| Remote Docker, exact task environment and remote daemon | Same mount via the remote Engine API | Keep container session paths and older remote host bind mounts. Exercise archive delivery, volume reattach, and reconnect without SFTP. |
| Sprites, exact retained Sprite | `/var/lib/kandev/sessions/<hash>/<agent>` | Keep the historical remote home. Exercise reuse and verify the same directory after agentctl replacement. |
| Managed POSIX SSH, remote home and owning task | `~/.kandev/state/<task>/<hash>/<agent>` | Require an explicitly resolved Kandev credential and a writable private root. Preserve historical remote homes and forward the state override only to the selected process. |
| SSH with ambient login or without a qualified private root | Existing remote home | Keep the existing Windows SSH contract. Exercise layout pinning and fallback without a POSIX root on Windows. |

For retained compute without a private state plane, a new session uses the
ephemeral policy. Verify that a pinned durable session reports a recoverable
launch error if its original location becomes unavailable or unsafe.

## Tests

| Acceptance criteria | Evidence |
| --- | --- |
| `AC-AGENTS-DURABLE-STATE-001.1`, `.2`, `.4`, `.5`, `.6` | Extend `state_spec_test.go`, `executor_kubernetes_agent_state_test.go`, and the orchestrator dynamic-routing tests. Run `TestAgentStateQualification` with the real five runtime paths. |
| `AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-001.1`, `.2`, `.5` | `TestSessionStateLayout*` covers the session store and launch entry points. `TestSessionStateLayout*` covers fresh, retained, and historical layouts and credential containment. |
| `AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-001.3` | `TestDurableStateReconcile*` and `TestDeleteSessionDurableState*` exercise control authorization, storage ownership, and deletion. `TestDockerDurableState*` covers volume accounting and release. |
| `AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-001.4` | Existing idle-parking suites exercise focus and prompt wakeup with a retained native conversation. |

The work orders give exact Go commands. The backend integration scenarios
exercise the storage lifecycle through launch, resume, and deletion entry
points. They use isolated compute or protocol fixtures with attributable state.

## Work orders

- [x] [Task 01. Pin native session state layouts](task-01-pin-session-state-layout.md)
- [ ] [Task 02. Qualify additional agent state declarations](task-02-qualify-agent-state.md)
- [ ] [Task 03. Adopt private state on Docker, Sprites, and SSH](task-03-adopt-remote-state-planes.md)
- [ ] [Task 04. Reconcile durable state and prove idle wakeup](task-04-reconcile-durable-state.md)

## Risks

- CLI documentation and fake processes cannot establish that an upstream
  build keeps credentials off disk. The work order requires recorded
  qualification before each new declaration becomes eligible.
- A stopped execution, changed executor profile, or shared environment can
  make runtime inventory incomplete. The session row and verified storage
  identity control resume and collection.
- An unavailable root, missing credential route, or unverified runtime
  version leaves a fresh session on its compatible fallback. A durable pin
  requires the recorded storage identity on resume.

## Verification results

Task 01 is implemented. Tasks 02-03 have their code and focused suites, but their
live qualification/canary gates are still open, so they remain in progress. Task 04 ships the
credential-and-owner-bound agentctl reconciliation boundary, inventory-first
sweeps for Docker/Kubernetes/SSH/Sprites, retained session-only compute, and a
post-commit removal fence (local Docker today; other runtimes retry on their
next sweep). The work order stays unchecked only for the remaining remote
post-commit wait and the dedicated concurrent-wakeup assertion.

Green evidence recorded in the work orders:

- `go test ./internal/task/repository/sqlite -run 'Test(TaskSession|Session|SessionStateLayout)' -count=1`
- `go test ./internal/agent/agents -count=1`
- `go test ./internal/agent/runtime/lifecycle -count=1`
- `go test ./internal/agentctl/server/api ./internal/agentctl/server/config ./internal/agent/runtime/agentctl -count=1`
- `go test ./internal/agent/docker ./internal/system/storage/dockerstore -count=1`
- `go build ./internal/...`
- `golangci-lint run` on the changed backend packages reported 0 issues.
- Review remediation covered production adapter forwarding, write-once pinning
  with the PostgreSQL predicate, authenticated/owned/inventory-fenced
  reconciliation, post-commit session removal, retained-compute session
  deletion, K8s/Sprites controller roots and sweeps, qualification gating,
  mixed-credential rejection, Docker credential isolation, reconnect volume
  inspection, platform-gated SSH pinning, and Docker volume usage selection.
- `python3 scripts/list-docs.py validate`, `python3 scripts/lint-spec-files.py --all`,
  `node scripts/validate-public-docs.mjs`, and `git diff --check` passed.

Live provider qualification, disposable Docker/Sprite/SSH canaries, and the
PostgreSQL conformance run were not available in this workspace. Their exact
commands remain in the work orders.

The linked specifications also cover work outside this package. Record
Phase 1B delivery status in this plan and its work orders.
