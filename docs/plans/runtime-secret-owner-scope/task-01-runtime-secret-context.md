---
id: "01-runtime-secret-context"
title: "Bound lifecycle access to runtime secrets"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-RESUME-REMOTE-AUTH-001
acceptance_criteria:
  - AC-EXECUTORS-RESUME-REMOTE-AUTH-001.3
  - AC-EXECUTORS-RESUME-REMOTE-AUTH-001.5
  - AC-EXECUTORS-RESUME-REMOTE-AUTH-001.6
system_design:
  - ../../specs/executors/system-design/resume-remote-auth.md
---

# Task 01: Bound lifecycle access to runtime secrets

## Summary

Allow the lifecycle manager to access valid runtime credentials across users.
Reject arbitrary user-secret references before using an internal identity. Keep
Kubernetes credentials consistent during refresh, recovery, and final cleanup.

## Scope

- Separate ordinary environment secret references from reserved runtime slots at launch.
- Use the design's owner and kind checks for session, Docker, and Kubernetes credentials.
- Cover runtime secret reads, writes, rotation, rollback, and existing Kubernetes deletion.
- Keep verified deterministic credentials usable across users. Keep older UUIDs in request scope.
- Record the test command and its actual result.

## Exclusions

- Secret-store or user-visible API changes.
- Session authorization changes.
- Installation-wide standalone control-server credentials.
- New credential deletion on SSH or Docker teardown.
- Web UI changes.

## Acceptance

1. Launch omits the three reserved runtime slots from profile and task metadata. Verify the exact ID against the admitted owner and credential kind before privileged reads, creates, overwrites, or deletions. Exercise SSH resume with both a new row and an existing user-owned deterministic row. Keep legacy UUID reads in request scope. For Docker, verify the recorded container on launch and workspace recreation and exercise the reuse-only session-token fallback.
2. Both Kubernetes refresh restore paths use the validated token reference and an internal credential context. The forward inventory write in `persistActiveKubernetesRefresh` uses `persistCtx`. The rollback inventory write uses `durableRollbackCtx`. Check the token and inventory after a failed forward inventory write and after a pre-publication commit failure.
3. Exercise resumable and terminal stops through `StopAgentWithReason` for session-owned Kubernetes. Exercise shared Kubernetes attachment, token recovery, and environment cleanup with existing user-owned rows. A sibling stop retains the shared rows. Final cleanup removes the verified rows only after the owning resources are gone.
4. For AC-EXECUTORS-RESUME-REMOTE-AUTH-001.5, suspend a task-owned Sandbox and reopen it on a replacement Pod. Check that authentication rotates the token in the same environment-owned row. Check that the environment records the new Pod UID after reconnect. Resume a sibling session that still records the previous Pod UID. Check that it attaches to the replacement Pod with the current token.

## Verification

Run focused lifecycle and orchestrator regressions first. Then run the affected
packages. Record the command, working directory, and observed result each time.

```bash
(cd apps/backend && GOMAXPROCS=4 go test -trimpath ./internal/agent/runtime/lifecycle -run 'TestRuntimeSecretsResolveAcrossUsers|TestRuntimeSecretReferenceRejectsCallerMetadata|TestDockerRuntimeCredentialsUseEnvironmentInventory|TestPersistActiveKubernetesRefreshRollsBackOwnedToken|TestKubernetesEnvironmentSecretsResolveAcrossUsers|TestStopAgentWithReasonRuntimeSecretTeardown|TestKubernetesRecoveryRefreshesAuthAndRechecksSameInstance|TestKubernetesRecoveryPersistsRotatedTokenBeforeResumeAndRestoresProviderEnv|TestStartAgentProcessBoundsContributionPreflight' -count=1 -timeout=60s)
(cd apps/backend && GOMAXPROCS=4 go test -trimpath ./internal/orchestrator/executor -run '^TestApplyProfileOmitsRuntimeCredentialReferences$' -count=1)
(cd apps/backend && GOMAXPROCS=4 go test -trimpath -v ./internal/agent/runtime/lifecycle ./internal/orchestrator/executor -timeout=5m)
(cd apps/backend && GOMAXPROCS=2 go test -trimpath ./internal/agent/runtime/lifecycle -run 'Test(KubernetesEnvironmentSecretsResolveAcrossUsers|StopAgentWithReasonRuntimeSecretTeardown|DeleteKubernetesRuntimeSecretsDerivesCanonicalRefsForProvisionalInventory|StopKubernetesExecutionDeletesRuntimeSecretsAfterRequestCancellation)' -count=1 -timeout=60s)
(cd apps/backend && GOMAXPROCS=4 go test -trimpath -race -count=1 -timeout=3m -run '^(TestKubernetesSandbox|TestKubernetesTaskPod|TestKubernetesFinalStop|TestPluginRemoteRecoveryRefusalReportsLatestFailure|TestRuntimeSecretsResolveAcrossUsers|TestApplyProfileOmitsRuntimeCredentialReferences)' ./internal/agent/runtime/lifecycle ./internal/orchestrator/executor)
(cd apps/backend && GOMAXPROCS=4 go test -trimpath -race -count=1 -timeout=3m -run '^(TestKubernetesSandbox|TestKubernetesTaskPod|TestKubernetesFinalStop|TestPluginRemoteRecoveryRefusalReportsLatestFailure|TestRuntimeSecretsResolveAcrossUsers|TestRuntimeSecretReferenceRejectsCallerMetadata|TestKubernetesEnvironmentSecretsResolveAcrossUsers|TestApplyProfileOmitsRuntimeCredentialReferences)' ./internal/agent/runtime/lifecycle ./internal/orchestrator/executor)
KANDEV_E2E_CONTAINERS=1 pnpm --dir apps/web e2e:run --host --project containers tests/kubernetes/kubernetes-agent-sandbox.spec.ts --grep 'Sandbox profiles restore the workspace after suspension' --retries=0
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check -- docs/specs/executors/requirements/resume-remote-auth.md docs/specs/executors/system-design/resume-remote-auth.md docs/plans/runtime-secret-owner-scope
```

## Files likely touched

- `apps/backend/internal/agent/runtime/lifecycle/secret_scope.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_execution.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_launch.go`
- `apps/backend/internal/agent/runtime/lifecycle/execution_create_workspace.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_kubernetes_refresh.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_kubernetes_restart_cleanup.go`
- `apps/backend/internal/agent/runtime/lifecycle/remote_recovery_stop.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes_environment.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes_shared_control.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes_control_recovery.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes_shared_cleanup.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_kubernetes_environment_cleanup.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_interaction.go`
- `apps/backend/internal/orchestrator/executor/executor_state.go`
- `apps/backend/internal/orchestrator/executor/executor_environment_reuse.go`
- `apps/backend/internal/orchestrator/executor/executor_execute.go`
- `apps/backend/internal/agent/runtime/lifecycle/runtime_secret_owner_test.go`
- Related lifecycle tests in `apps/backend/internal/agent/runtime/lifecycle/`
- `docs/specs/executors/requirements/resume-remote-auth.md`
- `docs/specs/executors/system-design/resume-remote-auth.md`
- `docs/plans/runtime-secret-owner-scope/plan.md`
- `docs/plans/runtime-secret-owner-scope/task-01-runtime-secret-context.md`

Check credential source and context in `startup_preparation.go`,
`remote_recovery.go`, `manager_remote_status.go`, and
`executor_kubernetes_reconnect.go`. In `executor_kubernetes_recovery.go`,
verify the source for control recovery and preserve request scope in
`restoreKubernetesRecoveryEnvironment`. Check that workspace projection in
`internal/task/service/service_turns.go` supplies the admitted environment.

## Dependencies

None.

## Risks

- Users other than the original owner may still need a fresh runtime if the only available reference predates deterministic IDs or the Docker publisher record is absent.
- Preserve cleanup inventory when runtime or secret deletion fails, so a later retry can finish cleanup.

## Parallelism

`sequential`

## Inputs

- [Remote credential resume requirements](../../specs/executors/requirements/resume-remote-auth.md)
- [Remote credential resume design](../../specs/executors/system-design/resume-remote-auth.md)
- Existing execution, Docker task environment, and Kubernetes environment inventory.
- Existing runtime secret, Docker workspace reuse, and Kubernetes lifecycle tests.

## Results

- Focused lifecycle regressions passed in 1.006 seconds. They exercised SSH
  resume, invalid references, Docker sibling reuse and recovery, and Kubernetes
  credential restoration and cleanup.
- The executor profile projection regression passed in 0.026 seconds.
- The full lifecycle and orchestrator executor packages passed in 295.663
  and 22.267 seconds, respectively.
- The final cleanup regressions passed in 0.271 seconds. They covered
  resumable and final stops, cancellation, provisional rows, and retained
  environment credentials.
- `python3 scripts/list-docs.py validate` and
  `python3 scripts/lint-spec-files.py --all` passed. The scoped diff check
  passed.
- The Sandbox replacement regression reproduced the credential-owner error.
  After the fix, the focused race tests passed in 11.697 seconds for lifecycle
  and 1.085 seconds for the orchestrator executor. They covered Sandbox token
  rotation, shared Pod attachment, and plugin recovery diagnostics.
- The sibling regression reproduced the launch error after a Pod replacement.
  The focused race tests passed in 18.018 seconds for lifecycle and 1.098
  seconds for the orchestrator executor. They checked attachment on the new Pod
  and rejection of the old Pod record for a live credential read.
- The Sandbox browser test passed in 4.3 minutes with retries disabled. It
  reopened the terminal, resumed the agent, and checked resource cleanup.
