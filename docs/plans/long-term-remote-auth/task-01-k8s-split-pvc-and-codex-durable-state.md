---
id: "01-k8s-split-pvc-and-codex-durable-state"
title: "Kubernetes split-v1 PVC layout and Codex durable state (Phase 1A)"
status: in_progress
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-KUBERNETES-TASK-POD-001
  - REQ-AGENTS-DURABLE-STATE-001
acceptance_criteria:
  - AC-EXECUTORS-KUBERNETES-TASK-POD-001.12
  - AC-EXECUTORS-KUBERNETES-TASK-POD-001.13
  - AC-AGENTS-DURABLE-STATE-001.1
  - AC-AGENTS-DURABLE-STATE-001.2
  - AC-AGENTS-DURABLE-STATE-001.3
system_design:
  - ../../specs/executors/system-design/kubernetes-task-pod.md
  - ../../specs/agents/system-design/agent-durable-state-contract.md
---

# Task 01: Kubernetes `split-v1` PVC layout and Codex durable state (Phase 1A)

## Summary

Resolve [issue #5590](https://github.com/kdlbs/kandev/issues/5590) on the
permanent architecture (no stopgap): add `kubernetes_storage_layout = "split-v1"`
to newly created `managed_pvc` task environments (`subPath: workspace` ->
`/workspace` + companion grants, `subPath: state` -> `/var/lib/kandev`), move
`agentctl` `delivery.bbolt` journals onto `/var/lib/kandev` for `split-v1`, and
introduce the minimal declarative `AgentStateSpec` interface with `codex-acp` as
its first qualified implementer.

## Context to read first (child-task entry)

- [ADR-2026-11-30-kubernetes-split-pvc-storage](../../decisions/2026-11-30-kubernetes-split-pvc-storage.md)
- [kubernetes-task-pod system design](../../specs/executors/system-design/kubernetes-task-pod.md)
- [agent-durable-state-contract system design](../../specs/agents/system-design/agent-durable-state-contract.md)

## In scope

1. **Codex CLI qualification gate (must complete before merging):**
   - Establish a minimum `@agentclientprotocol/codex-acp` floor and run an
     automated or recorded qualification check at or above it proving:
     - `cli_auth_credentials_store = "ephemeral"` prevents `auth.json` creation
       under `CODEX_HOME`.
     - ACP `authenticate(gateway)` header/key material is never written into
       `config.toml` or `auth.json` under `CODEX_HOME`.
2. **Kubernetes `split-v1` storage layout:**
   - Persist `kubernetes_storage_layout = "split-v1"` on new `managed_pvc`
     `task_environment_kubernetes` records (schema migration + repository
     support). Pre-existing rows, `existing_claim`, and `empty_dir` keep empty
     layout (legacy root `/workspace` mount).
   - Update `ComposePod` (`compose.go`), `workspace_grant.go`, `template.go`
     (`isReservedMountPath` for `/var/lib/kandev`), and `ValidateAdmittedPod`
     (`admission.go`) to mount `subPath: workspace` at `/workspace` (main +
     companions) and `subPath: state` at `/var/lib/kandev` (main only) for
     `split-v1`, while enforcing exact legacy mount rules for non-`split-v1`.
   - **Fresh-PVC bare `subPath` check:** In
     [issue #5590](https://github.com/kdlbs/kandev/issues/5590#issuecomment-7304899061),
     AKS Kata (`kata-vm-isolation`, `virtiofs`, UID/GID 1000, `fsGroup: 1000`)
     passed a fresh-PVC test without an init container. Kubernetes auto-created
     `workspace` and `state` as `uid=0 gid=1000 mode=2775`, UID 1000 wrote to
     both, companion isolation held, and both markers survived Pod replacement.
     Phase 1A therefore uses bare `subPath` mounts and no storage-init
     container.
   - Relocate `agentctl` `delivery.bbolt` for `split-v1` tasks to
     `/var/lib/kandev/agentctl-journals/<ownerID>/delivery.bbolt` in
     `durable_journal.go` / `executor_kubernetes_bootstrap.go`.
3. **Minimal declarative `AgentStateSpec` + `CodexACP`:**
   - Add `StateSpecAgent` / `AgentStateSpec` in `internal/agent/agents/`.
     Undeclared agents default to `ephemeral_home_only`.
   - Implement `AgentStateSpec` on `codex-acp`: when running on `split-v1` with
     API-key or OpenAI-compatible gateway auth (no `.codex/auth.json` file
     method, no operator `CODEX_HOME` env override), set
     `CODEX_HOME=/var/lib/kandev/sessions/<hash>/codex` (`<hash> =
     hex(sha256(SessionID)[:16])`) and safely merge
     `cli_auth_credentials_store = "ephemeral"` with any `codex.config`
     portable bundle (failing cleanly on malformed TOML).
   - Keep OAuth `.codex/auth.json` copy sessions on `ephemeral_home_only`.
   - Preserve `recreateMissingKubernetesPod` behavior so replacement Pods mount
     the same `split-v1` PVC and resume Codex natively.
4. **Public documentation (`/docs-maintainer`):**
   - Update `docs/public/k8s.md` to document `split-v1` durable state,
     `/var/lib/kandev`, Codex API-key/gateway Pod-replacement survival, and
     legacy/`existing_claim`/OAuth-copy limits.

## Out of scope

- Qualifying or onboarding `codex-app-server`, `claude-acp`, `copilot-acp`,
  `cursor-acp`, `opencode-acp`, `omp-acp`, or `antigravity-acp` (`task-02`).
- Docker/Sprites/SSH state-layout pinning or `agentctl` orphan GC (`task-02`).
- `auth_mode` (`managed` | `executor`) or Settings UI changes (`task-03`, `task-04`).
- `llm_proxy.v1` loopback proxy (`task-05`).

## Acceptance

1. Unit and race tests (written TDD red-first) verify `ComposePod`,
   `ValidateAdmittedPod`, companion DinD `subPath: workspace` grant, journal
   path relocation, `AgentStateSpec` resolution, `codex.config` TOML merge,
   legacy-PVC/`existing_claim` preservation, and missing-Pod recreation.
2. Codex qualification gate passes at or above the minimum
   `@agentclientprotocol/codex-acp` floor, confirming zero `auth.json` or
   gateway-key writes under `CODEX_HOME`.
3. Live Kind acceptance (with DinD companion) and the verified bare-`subPath`
   Kata / non-root `fsGroup` check confirm Pod deletion + replacement preserves
   native Codex resume with `/workspace` clean and no credentials on PVC, and
   public docs validators pass.

## Verification

```bash
(cd apps/backend && go test -trimpath ./internal/agent/kubernetes ./internal/agent/agents ./internal/agent/runtime/lifecycle -count=1)
(cd apps/backend && go test -trimpath -race ./internal/agent/kubernetes ./internal/agent/runtime/lifecycle -run 'Kubernetes|Codex|StateSpec|Journal' -count=1)
(cd apps/backend && go test -trimpath ./internal/task/repository/sqlite -run 'TestKubernetesEnvironment|TestPostgresKubernetesEnvironment|TestCutover_FreshSchemaHasFinalShape' -count=1)
(cd apps/backend && go run ./cmd/sqlguard ./internal)
(cd apps/backend && go test -trimpath -race ./internal/persistence/storeconformance -count=1)
bash scripts/lint-go-changed <changed Go files>
node --test scripts/validate-public-docs.test.mjs && node scripts/validate-public-docs.mjs
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

Record the minimum `@agentclientprotocol/codex-acp` floor, qualification
output, and Kind/Kata acceptance evidence under `## Results` below.

## Files likely touched

- `apps/backend/internal/agent/kubernetes/{compose.go,template.go,admission.go,workspace_grant.go,config.go}` + tests
- `apps/backend/internal/agent/agents/{state_spec.go,codex_acp.go}` + tests
- `apps/backend/internal/agent/runtime/lifecycle/{executor_backend.go,executor_kubernetes.go,executor_kubernetes_agent_state.go,executor_kubernetes_bootstrap.go,executor_kubernetes_environment.go,executor_kubernetes_files.go,executor_kubernetes_provision.go,executor_kubernetes_reconnect.go,executor_kubernetes_session_env.go,executor_kubernetes_shared_control.go}` + tests
- `apps/backend/internal/task/{models,repository/sqlite}` Kubernetes inventory and storage-layout columns
- `apps/backend/internal/kubernetes/{handlers.go,admission_test.go}`
- `docs/public/k8s.md`, the linked specs/decisions/plans, and `scripts/qualify-codex-acp-auth.mjs`

## Results

### Codex qualification (minimum floor `@agentclientprotocol/codex-acp@2.12.1`)

`node scripts/qualify-codex-acp-auth.mjs` passed at the verified minimum floor
recorded in `managed_npm_runtime_versions.json`:

```text
@agentclientprotocol/codex-acp@2.12.1
bundled CLI: codex-cli 0.172.0
PASS gateway: no auth.json, no gateway key in CODEX_HOME
PASS api-key + ephemeral: no auth.json
PASS api-key control: auth.json created as expected
```

The control run proves the check detects regression: the same API-key flow
writes `auth.json` when `cli_auth_credentials_store = "ephemeral"` is absent.
The qualification installs the floor adapter into an isolated prefix and runs it
with a minimal environment, so caller `CODEX_PATH`, provider credentials, and
adapter configuration cannot influence the result. Runtime qualification accepts
any managed version at or above the `2.12.1` floor.

### Implementation

- New managed PVC task environments persist `kubernetes_storage_layout =
  "split-v1"` in `task_environment_kubernetes`; legacy records, adopted legacy
  inventories, `existing_claim`, and `empty_dir` resolve to the legacy layout.
- `ComposePod` mounts `subPath: workspace` at `/workspace` (main and companion
  grants) and `subPath: state` at `/var/lib/kandev` (main only) with no storage
  init container. AKS Kata verified that Kubernetes auto-creates both
  subdirectories on a fresh claim with the expected `fsGroup` ownership.
  `ValidatePodTemplate`/`ValidateAdmittedPod` reserve the state path and reject
  layout mutations.
- `agentctl` delivery journals use
  `/var/lib/kandev/agentctl-journals/<ownerID>/delivery.bbolt` for `split-v1`;
  legacy and `existing_claim` tasks keep `/workspace/.kandev/...`.
- `codex-acp` declares an `AgentStateSpec` for API-key and ACP gateway delivery.
  Qualified sessions receive `CODEX_HOME=/var/lib/kandev/sessions/<hash>/codex`
  and a merged `cli_auth_credentials_store = "ephemeral"` config. OAuth file
  copies, operator `CODEX_HOME` overrides, and unqualified agents remain
  `ephemeral_home_only`.
- A missing-Pod replacement test asserts the replacement Pod reuses the
  recorded `split-v1` workspace/state mounts without an init container.

### Review remediation

- Retained-Pod attachments install the portable bundle and ephemeral-store
  overlay before a new agentctl instance spawns, but leave an existing
  instance's remote edits untouched. Tests cover a second Codex session on an
  existing Pod, a missing portable bundle, and malformed portable TOML that
  aborts attachment.
- Durable state is gated on the effective ACP command: a managed
  `@agentclientprotocol/codex-acp` version at or above the `2.12.1` floor, no
  `CODEX_PATH` binary override, and an ACP launch. Template and generated
  `CODEX_HOME` values are distinguished, and template overrides are honored on
  fresh and replacement Pods.
- The verified bare-`subPath` AKS/Kata test is recorded: Kubernetes created
  `workspace` and `state` as `uid=0 gid=1000 mode=2775` on a fresh PVC with
  `fsGroup: 1000`; UID 1000 wrote to both, companion isolation held, and both
  markers survived replacement. Managed-PVC connection tests use the same
  mounts.
- Session state location is pinned on first launch: credential, runtime,
  wrapper, or template changes that would move a session between ephemeral and
  durable homes fail explicitly instead of stranding native state. A wrapper
  that sets `CODEX_HOME` is treated as an explicit override and stays ephemeral.
- The weekly managed-runtime pin updater runs
  `scripts/qualify-codex-acp-auth.mjs` before it opens its grouped PR, so a new
  default above the `2.12.1` floor is qualified against the ephemeral-store
  behavior before release.
- Profile `command_prefix` wrappers are checked for a `CODEX_PATH` override;
  wrapped launches with an unqualified binary or opaque shell construct stay
  ephemeral.
- The agent and executor designs state the Tier 0/Tier 2 boundary explicitly:
  master credentials and OAuth refresh tokens never enter durable state, MCP
  OAuth stores must be excluded or kept ephemeral before qualification, and
  operator `PortableConfig` files are non-auth configuration that must not
  contain raw secrets.
- File-credential classification uses the launching agent's effective selected
  methods, so sibling selections and empty lists do not disable durability.
- Remote journal paths use POSIX `path.Join`.

### Verification run

```text
cd apps/backend && go test -trimpath ./internal/agent/kubernetes ./internal/agent/agents ./internal/agent/runtime/lifecycle -count=1
ok

cd apps/backend && go test -trimpath -race ./internal/agent/kubernetes ./internal/agent/runtime/lifecycle -run 'Kubernetes|Codex|StateSpec|Journal' -count=1
ok

cd apps/backend && go build -trimpath ./...
ok

bash scripts/lint-go-changed <changed Go files>
0 issues.

node --test scripts/validate-public-docs.test.mjs
63 tests passed

node scripts/validate-public-docs.mjs
Validated 56 published docs pages.

python3 scripts/list-docs.py validate
Validated 472 decisions and 2158 specifications.

python3 scripts/lint-spec-files.py --all
All specification files passed.
```

Persistence checks also pass locally:

```text
cd apps/backend && go test -trimpath ./internal/task/repository/sqlite -run 'TestKubernetesEnvironment|TestPostgresKubernetesEnvironment|TestCutover_FreshSchemaHasFinalShape' -count=1
ok

cd apps/backend && go run ./cmd/sqlguard ./internal
ok

cd apps/backend && go test -trimpath -race ./internal/persistence/storeconformance -count=1
ok
```

The SQLite storage-layout tests (`TestKubernetesEnvironmentStorageLayoutPersists`,
`TestKubernetesEnvironmentLegacyRowDefaultsToEmptyLayout`) pass. The PostgreSQL
variants remain pending until `KANDEV_TEST_POSTGRES_DSN` is available; they were
not exercised in this workspace.

### Live cluster acceptance

Kind could not run in this workspace because it has no Kubernetes cluster or
Kind-capable cgroup environment (`kind create cluster` fails waiting for a
healthy kubelet). The bare-`subPath` AKS Kata test linked above was run by
[@SanderKnape](https://github.com/SanderKnape) on a fresh PVC and is recorded as
the external acceptance evidence: auto-created `workspace`/`state`, UID 1000
writes, companion isolation, and replacement persistence all passed without an
init container. The composed Pod geometry, admission, journal selection, and
replacement path remain covered by unit and race tests; a local Kind/DinD rerun
is still desirable on a cluster-capable runner.
