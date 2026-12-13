---
id: "01-managed-proxy-lifecycle"
title: "Preserve managed proxy launch and recovery"
status: completed
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-001
  - REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002
  - REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003
  - REQ-AGENTS-DURABLE-STATE-001
acceptance_criteria:
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-001.2
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-001.5
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002.1
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002.3
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002.4
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002.7
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003.1
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003.2
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003.3
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003.4
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003.6
  - AC-AGENTS-DURABLE-STATE-001.2
system_design:
  - ../../specs/executors/system-design/remote-agent-credentials.md
  - ../../specs/agents/system-design/agent-durable-state-contract.md
---

# Task 01. Preserve managed proxy launch and recovery

## Summary

Make the existing trusted Mechanism A intent usable through the complete
remote launch lifecycle. Prove that intent suppresses direct delivery while
managed home placement and per-session state pins still apply.

## In scope

- Fix `ensureLLMProxyExecution` in `llm_proxy_broker.go` so configure and
  restart retain `managed`. Retain the actual explicit-profile evidence.
  Keep `executorOwnsAgentAuth` tied to `auth_mode=executor`. Apply
  `suppressDirectProviderCredentials` before controller secret resolution
  and materialization, during worker env recomposition, and before child
  spawn. Strip inherited, profile, repository or automation-derived provider
  values in proxy mode before they can be resolved or sent. Keep the existing
  Git and non-provider env handling. Check `configuredAgentAuthBase` behavior
  through the production `ConfigureRuntimeWithAuthPolicy` entry point.
- In `executor_agent_auth_mode.go`, make `agentProviderEnvKeysForChild`
  populate the strip list whenever `req.LLMProxy != nil`. Merge the
  request keys, `remoteauth.ProviderEnvKeys(req.AgentConfig)`, and the
  proxy adapter's credential and endpoint keys. Use the same derivation for
  create, configure, reconnect, and refresh. Rebuild a missing or partial
  key list from the concrete agent before the worker handles ambient env.
  If recovery has only the agent ID, use the persisted execution's ID
  to look up that agent. Task 02 introduces the adapter declarations
  and Task 06 adds the OMP keys.
- Thread the selected intent through normal start, workspace-only ensure and
  promotion, retained/adopted peer, stop or park and cold resume, and
  Kubernetes controller refresh. Pass the original owner tuple through the
  exact create and recovery request. A workspace-only peer with legacy auth
  can be replaced under the existing execution lock for a required proxy
  launch before a child starts. Preserve compute, siblings, and state pins.
  Provision the first binding after registration and before start. Reconcile
  a committed binding on the staged replacement client before configure/start
  or publication. A transport-only reattach keeps the running process and
  local nonce.
- Distinguish absent historical intent from a malformed or mismatched
  recorded intent. On retained adoption, consult the accepted execution.
  On cold resume after runtime-row loss, use the task-session broker record
  to retain the selected mechanism and references.
  Use the existing resume lock and `STARTING` state before issuing the
  successor binding. Keep a revoked prior owner fenced by the committed
  generation and distinguish handle revocation from normal stop. Preserve the
  native ID on refusal.
- Centralize the proxy delivery classification shared by
  `durableStateSpecEligible` and `kubernetesAgentCredentialDelivery`.
  Honor existing per-agent qualification, auth-copy exclusions, profile
  overrides, storage availability, and pinning. Require both the trusted
  intent and independent CLI qualification before using a durable path.

## Out of scope

- Public profile opt-in, per-agent renderers, and changes to qualification
  flags. Task 02 introduces the typed adapter carrier and its capability.
- New handle storage or workspace-role rules.

## Acceptance

1. A trusted proxy launch keeps managed `HOME` and an eligible
   `durable_state_v1` layout. It performs zero direct credential reveals,
   uploads, and auth setup when a provider value is assigned to the proxy.
2. Retained legacy peers, implicit profile behavior, explicit executor
   mode, and subscription OAuth follow their existing startup and recovery
   paths. A required proxy fails before spawn when capability, authenticated
   control, or A2 readiness is missing.
3. Adoption, Kubernetes exec or port-forward refresh, and replacement
   resume preserve the correct session owner, generation, and native
   conversation. A stale completion cannot publish or revoke a successor.

## TDD evidence

- Extend `TestLLMProxyLaunchSuppressesRawCredentialsWithoutChangingAuthMode`
  and `TestLLMProxyLaunchEnvironmentExclusion` through prepare/configure/start.
  Use distinct env and file canaries, including an ambient provider value
  and a real eligible legacy credential. Assert effective child env, prepared
  environment, and upload/setup behavior with positive legacy controls.
- Exercise managed proxy create and refresh with empty and partial
  `AgentProviderEnvKeys`. Seed an ambient key and base URL, then assert
  both are absent before the adapter injects its settings. Keep the
  managed home and verify unrelated env reaches the child.
- Add `TestLLMProxyManagedLifecycle` cases for missing capability, auth
  probe failure, staged A2 tunnel failure, unstarted peer promotion, and
  retained pre-proxy adoption. Assert the existing native ID and state pin.
  Before binding admission, assert zero installs and starts. If A2 tunnel
  setup fails after an install, assert no start and revoke only that
  binding. Exercise Kubernetes `split-v1` and existing claims, Docker and
  Remote Docker, Sprites, and managed SSH with their own create requests
  and retained metadata.
- Add `TestLLMProxyKubernetesRefresh` and `TestLLMProxyColdResume` cases for
  same-client reattach, container restart, runtime-row loss, and stale
  generation races. Reuse the Kubernetes auth-recovery and exec-transport
  fixtures. Drive the race at the publication boundary and verify both
  process ownership and the committed broker record.

## Verification

```bash
(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 ./internal/agent/runtime/lifecycle ./internal/agent/runtime/agentctl ./internal/agentctl/server/process ./internal/agentctl/server/api -run 'Test(LLMProxy|RemoteAuthLaunchEnvironment|ExecutorModeNativeResumeCompatibility|ResolveAgentAuthMode|SessionStateLayout|Kubernetes.*(SessionState|AuthVolume|AuthRecovery|PodReplacement)|DurableAdoption)')
(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 ./internal/agent/llmproxy ./internal/agentctl/llmproxy -run 'TestLLMProxy(ResumeAdmission|OfflineRestart|HairpinRestart|CredentialFence|BrokerRevoke)')
```

## Files likely touched

- `apps/backend/internal/agent/runtime/lifecycle/{llm_proxy_admission,llm_proxy_broker,executor_agent_auth_mode,agent_auth_mode,manager_launch,manager_execution,manager_startup,environment_resolution,live_adoption,remote_recovery,manager_kubernetes_refresh}.go`.
- `apps/backend/internal/agent/runtime/lifecycle/{executor_docker,executor_kubernetes_shared_control,executor_kubernetes_reconnect,executor_kubernetes_refresh,executor_kubernetes_session_env,state_layout,executor_kubernetes_agent_state}.go`. Audit Docker, SSH and Sprites credential materializers on their existing create paths.
- `apps/backend/internal/agentctl/server/process/{manager_agent_auth_policy,manager,llm_proxy_env_test}.go`.
- `apps/backend/internal/agent/runtime/lifecycle/{llm_proxy_admission_test,llm_proxy_kubernetes_exec_test,executor_kubernetes_auth_recovery_test,llm_proxy_lifecycle_test}.go`. The last file is proposed for focused lifecycle regressions.

## Dependencies

None.

## Risks

The Core recovery path can mutate auth mode after state has already been
materialized. Kubernetes controller refresh also has its own configure/start
path. Test both with a qualified state fixture and inspect the real worker
configuration.

## Parallelism

`sequential`

## Inputs

- [Activation and fallback matrix](plan.md#select-credential-delivery-before-resolving-values).
- [Remote credential design and transport](../../specs/executors/system-design/remote-agent-credentials.md#offline-capable-loopback-proxy-llm_proxyv1).
- Existing `provisionLLMProxy`, `reconcileLLMProxyBinding`, and
  `buildReconnectCreateInstanceRequest`.

## Results

Managed proxy recovery now keeps `auth_mode=managed`, derives the strip list for every proxy request, filters provider env during configure and refresh, reapplies the binding on Kubernetes restart, and classifies the trusted proxy delivery for durable state. Existing adopted/legacy paths are unchanged; proxy capability and adapter capability are checked before start.

### Review remediation (2026-12-06)

The cold-launch flow now derives the selected required intent before replacement checks, environment resolution, or setup materialization, and binds the full owner tuple before any agentctl create call. Docker create requests carry the intent and managed auth policy. Workspace-only promotion installs a missing binding through the proxy server, preserves prepared intents instead of overwriting them with nil, and restores an accepted execution or task-session broker record after profile removal. Kubernetes controller recovery requests restore the intent and provider policy. Reconcile now checks credential references against the committed actor instead of the incoming transport actor. The merged agent, adapter, base-URL, and request strip set is applied to strict environment resolution, end-of-overlay automation bindings, prepared restarts, and command-runner ambient environment; tracker publication uses the synchronized setter.

Verification: `go build -trimpath ./internal/...`; full `go test ./internal/agent/runtime/lifecycle`; targeted Docker, promotion, Kubernetes recovery, broker reconcile, and process environment tests. Real vendor CLI qualification remains unavailable, so the new adapter activations stay gated.
