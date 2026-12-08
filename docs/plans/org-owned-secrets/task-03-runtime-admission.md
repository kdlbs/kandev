---
id: "03-runtime-admission"
title: "Runtime delivery and admission"
status: done
wave: 3
depends_on: ["01-ownership-policy", "02-management-bindings"]
plan: "plan.md"
requirements:
  - REQ-WORKSPACES-ORG-SECRETS-002
  - REQ-WORKSPACES-ORG-SECRETS-003
  - REQ-WORKSPACES-ORG-SECRETS-006
acceptance_criteria:
  - AC-WORKSPACES-ORG-SECRETS-002.1
  - AC-WORKSPACES-ORG-SECRETS-002.2
  - AC-WORKSPACES-ORG-SECRETS-002.3
  - AC-WORKSPACES-ORG-SECRETS-002.4
  - AC-WORKSPACES-ORG-SECRETS-003.1
  - AC-WORKSPACES-ORG-SECRETS-003.2
  - AC-WORKSPACES-ORG-SECRETS-003.3
  - AC-WORKSPACES-ORG-SECRETS-003.4
  - AC-WORKSPACES-ORG-SECRETS-003.5
  - AC-WORKSPACES-ORG-SECRETS-006.1
  - AC-WORKSPACES-ORG-SECRETS-006.2
  - AC-WORKSPACES-ORG-SECRETS-006.3
  - AC-WORKSPACES-ORG-SECRETS-006.4
system_design:
  - ../../specs/workspaces/system-design/org-owned-secrets.md
---

# Task 03: Runtime delivery and admission

## Summary and scope

Wire policy-aware resolution into every supported org-reference consumer, carrying the admitted actor/tenant, actual consuming workspace, task/session/run where present, effective selections, and executor policy before any credential-dependent effect. Extend current use recording/task admission by recorded ownership. Keep existing compute/control recovery secrets separate.

Cover profile/executor env, provider keys, selected remote auth, MCP, attached repositories, utility/discovery/standalone/run-owned calls, shell/restart env, cold recovery and supported warm updates, and LLM-proxy install/reconnect/stream boundaries. Replace incomplete reconstructed proxy identity with authoritative current account/tenant resolution. Preserve transport filtering, conflicts, URL/auth-mode checks, and supported taskless execution; do not demand an artificial session. Validation-only org checks return no executable value and do not audit; preserve existing internal readability/decryptability checks.

Recheck current org policy on further prompt/exec/attachment admission; deleted org uses deny without Shared owner/grant exceptions. Preserve stop/read authorization. Keep conservative rows if later setup fails. Preserve known-unsent durable settlement, correlated initial failure, accepted-revision fencing, and explicit-request recovery.

Exclude new executor/provider transports, live revocation experiments, broader tenant runtime isolation, and new automatic retry/refresh behavior. Task 04 owns full automation choice/target integration, but this task must cover automation launch metadata at the runtime create boundary.

## Acceptance

1. A real org-backed profile+MCP repo-free launch reaches the actual executor request with the correct synthetic value and ledger attribution. Denied/revoked/foreign/missing-context or recording-failure paths produce no affected create/provider/prompt call.
2. After real delivery, selection removal/restart/supported task transfer/policy revocation/deletion cannot erase subsequent protection; current canonical task/environment workspace determines eligibility while recorded workspace retains attribution; Shared exceptions do not authorize org use. Explicit repair/retry works when current eligibility is restored; rejected initial dispatch is settled as known-unsent before the failure callback.
3. Every compatibility-matrix entry supplies sufficient current context or fails safely. In particular, run-owned no-session calls keep working, no-workspace selected policy fails, and provider/proxy paths cannot turn missing tenant data into unrestricted access.

## Likely files and dependencies

`apps/backend/internal/agent/runtime/lifecycle/{environment_resolution,profile_env,provider_gateway,utility_environment,secret_scope,executor_selected_auth,mcp_secret_resolution,manager,session}.go` and existing recovery/executor consumers; `internal/agent/remoteauth/admission.go`; settings discovery; `internal/secrets/shared_service.go`; task service access/admission and existing `service_transfer.go` integration regression; `internal/backendapp/{agents,llm_proxy_wiring,shared_secret_authority}.go`; existing proxy authorizer. Reuse existing narrow interfaces and add only operation context needed by current consumers. Tasks 01/02 establish ownership/metadata. Read [step-1 lessons](step1-lessons.md).

## Verification

Propose `TestOrgSecretRepoFreeLaunchAttribution`, `TestOrgSecretRevocationAfterRestart`, `TestOrgSecretDeletedAdmissionKeepsStop`, `TestOrgSecretTasklessResolution`, and `TestOrgSecretInitialFailureRetry` using real fixture stores and normal producer/consumer paths. Extend existing `TestSharedMCPAutomationLaunchFailurePreventsRuntimeCreation`, `TestPreparePromptMCPSkipsTasklessRun`, initial durable-delivery tests, and proxy tests for new ownership.

```bash
(cd apps/backend && go test -trimpath -race -tags fts5 ./internal/secrets ./internal/task/service ./internal/agent/mcpconfig ./internal/agent/remoteauth ./internal/agent/settings/controller ./internal/agent/llmproxy -run 'OrgSecret|SharedSecret|SharedMCP|Taskless|SecretReference|Credential' -count=1)
(cd apps/backend && go test -trimpath -race -tags fts5 ./internal/agent/runtime/lifecycle ./internal/backendapp ./internal/orchestrator ./internal/orchestrator/executor -run 'OrgSecret|SharedMCP|Taskless|InitialPrompt.*(Failure|Admission|Delivery)|Unsent|UnknownPrompt|ProviderGateway|SelectedAuth' -count=1 -timeout=10m)
git diff --check
```

First prove native binding -> production launch metadata -> real use insert -> create-request value, with both allowed and denied controls. A resolver called directly by the test does not prove production launch ordering. Then deliver through that path, mutate policy through the service, recreate services over the same DB, and use normal prompt/shell authorizers; also move the same task A -> compatible same-owner B through `TransferTask` and prove B cannot borrow historical A eligibility; never seed the ledger to establish its producer. For audit failure inject only store failure, clear it, and exercise explicit retry.

Record the lifecycle checklist in Results: pause/resume, restart/recovery, duplicate/stale attempts, owner/member changes and restoration, concurrent policy/rotation snapshot behavior, and API/UI/event entry coverage. Already admitted calls may finish; do not assert impossible recall. Check failed reconfiguration retains accepted state and doesn't auto-dispatch on restored access. Broader package timeouts/flakes must be recorded separately from focused passes; do not claim live Kubernetes/provider verification from mocks.

## Results

Implemented org delivery through existing environment, provider-key, selected-auth, MCP, taskless/utility, terminal/restart/recovery and proxy owners. Existing ownership context and encrypted store/ledger are reused. Native MCP delivery -> exposure -> reconstructed service -> policy revoke/delete -> prompt/exec denial keeps read/stop independent. Native task transfer checks current destination authority while preserving historical attribution; auth-disabled/synthetic replay cannot bypass org history. Full affected backend race checks passed outside lifecycle; the full lifecycle run has two host/baseline failures reproduced on pristine origin/main, documented in the plan. All org-focused lifecycle regressions passed.

The final source trace also exercised stale selected GitHub CLI workspace snapshots and environment-only terminals. Selected auth now uses the Manager's canonical current-task resolver; terminal attribution reads current task metadata. Both opposite-workspace controls and exact ledger attribution passed. Recovery must restore effective personal automation choices before resolving profile defaults; the causal regression and final result follow below.


Kubernetes recovery follow-up: `TestOrgSecretKubernetesRecoveryRestoresAttributedEnvironment` exercises the existing restarted-worker auth-volume path with a real SQLite org secret and the Kubernetes transport fixture. It proves the eligible value reaches `auth.env` with task/session/run/current-workspace attribution; an unavailable persisted session actor, a task moved outside eligibility, or a deleted org value defers recovery as `unknown` before credential writes/handshake. Independent verified Pod cleanup remains available. Executor-auth provider filtering skips org resolution and exposure recording. Actor restoration uses existing `TaskSession.ExecutorActorUserID` through executor admission; no configuring-owner fallback or new actor metadata is added. Actorless recovery remains deliberately deferred until an attributable supported request. This is local fixture evidence, not live Kubernetes/provider verification.

Focused check: `mise exec -- go -C apps/backend test -trimpath -tags fts5 ./internal/agent/runtime/lifecycle -run 'TestOrgSecretKubernetesRecoveryRestoresAttributedEnvironment|TestKubernetesRecoveryPersistsRotatedTokenBeforeResumeAndRestoresProviderEnv' -count=1 -timeout=3m` passed. The existing personal provider-env/token-rotation recovery control remains green.

Proxy delivery follow-up: `TestOrgSecretProxyBrokerCurrentAuthorityAndExposure` uses the real broker Install/ResolveStream paths, native task/session/execution persistence, and real org stores. Mode A2 keeps credentials out of the peer binding and resolves the current-tenant value only for backend egress; foreign refreshed tenant and policy revocation reject subsequent operations before a value reaches the consumer, with no task exposure rows. Mode A1_static delivers the exact eligible value to the peer and records task/session/current-workspace/actor plus the existing task-owned `automation_run_id`. The broker's explicit `TaskExposure` request distinguishes direct delivery from A2 egress. The new integration failed before the fix because direct delivery wrote no use row. Local binding-peer and broker evidence does not verify a live provider request or deployment.

Focused check: `mise exec -- go -C apps/backend test -trimpath -tags fts5 ./internal/backendapp ./internal/agent/llmproxy -run 'TestOrgSecretProxyBrokerCurrentAuthorityAndExposure|TestLLMProxyBroker' -count=1 -timeout=3m` passed (backendapp 2.186s; llmproxy 1.128s).

Recovery refinement: executor `env_secret_id_*` inventory stores the original profile source, while supported personal choices change the effective runtime definition. Recovery now reads personal choices through the existing run reader's association/protected-creator checks, filters repository grants before resolving any unused values, and reuses the existing personal-binding source-ID fence against the current executor field before revealing the effective replacement. No second override algorithm or persisted override state is added. Worker metadata retains the source pointer but filters automation IDs, so the operation uses the existing canonical task metadata for its automation/run identity. Ordinary personal-only recovery keeps its previous storage path. The native automation writer/adapter/launch/persistence fixture and the Kubernetes auth-file fixture cover the producer and recovery consumer boundaries separately; these are local fixture checks, not live Kubernetes/provider evidence.

Browser failure-path refinement: the first real revoked prompt was rejected before persistence but displayed an uncertain-delivery message. The server now marks only that new pre-acceptance authorization response with `FORBIDDEN` + `details.code=message_not_accepted`; the existing client typed-error path keeps the draft known-unsent. A denied replay of an already-persisted message intentionally has no marker. Native handler regression reproduces the missing marker with a new rejected request and checks the persisted replay as the opposite outcome; frontend typed-error/replay/transport controls and browser results are recorded in task 05. This avoids inferring delivery state from the broad `FORBIDDEN` code.

### Required-command evidence at the initial Ship checkpoint

- The first filtered Go aggregate above: exact aggregate receipt was not retained. Substitute evidence: full secrets, task service, MCP, remoteauth, controller and llmproxy race packages passed, with native org/Shared entry-point regressions recorded in Results.
- The second filtered Go aggregate above: exact aggregate receipt was not retained. Substitute evidence: focused lifecycle/org/orchestrator regressions and full backendapp race checks passed. Full lifecycle failed two host cases reproduced on pristine pinned main; it is not green. The plan names the failures and focused controls.
- `git diff --check`: passed. Task 06 records subsequent scoped command results rather than reconstructing historical invocations.
