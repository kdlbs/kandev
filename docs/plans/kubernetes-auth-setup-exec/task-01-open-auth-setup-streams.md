---
id: "01-open-auth-setup-streams"
title: "Open output streams for the auth setup exec"
status: completed
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002
acceptance_criteria:
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002.7
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-002.1
system_design:
  - ../../specs/executors/system-design/remote-agent-credentials.md
---

# Task 01 — Open output streams for the auth setup exec

## Summary

Open stdout and stderr on the managed agent auth setup exec. Kubernetes can
then start the script in the session's main container.

## Scope

1. Add `TestKubernetesManagedAuthSetupExecStreams` to the remote-files test
   suite. Call `prepareSharedKubernetesCredentials` with `newCredentialAgent`,
   a task-owned session, and a synthetic value for `CREDENTIAL_AGENT_TOKEN`.
2. Record exec requests with `recordingKubernetesExec`. Use the recorded
   request before the fake substitutes its stdin reader in `execFunc`.
3. Set `Stdout: io.Discard` and `Stderr: io.Discard` on the setup request in
   `materializeKubernetesCredentials`. Use the existing `io` import.

## Acceptance

- In `managed` mode, the session auth file upload precedes one setup exec.
  The exec sources that file and uses the session home, Pod UID, and main
  container. Both output writers are present, stdin is nil, and TTY is false.
- In `executor` mode, the same method and environment produce zero setup execs.
- The setup request drains both output streams to `io.Discard`. Exec errors
  continue through the existing sanitized warning.

## Verification

Run the first command before the production edit. It must fail on the missing
output writers. After the edit, run the full block from the repository root.

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/agent/runtime/lifecycle -run '^TestKubernetesManagedAuthSetupExecStreams$' -count=1)
(cd apps/backend && go test -trimpath -tags fts5 ./internal/agent/runtime/lifecycle -run '^(TestKubernetesManagedAuthSetupExecStreams|TestKubernetesFreshProvisionCopiesPortableConfigAndReconnectPreservesRemoteEdits|TestKubernetesCreateInstanceMaterializesSkillsCredentialsAndPortableConfig|TestExecutorModeRemoteProvisioning)$' -count=1)
bash scripts/lint-go-changed apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes_files.go apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes_remote_files_test.go
git diff --check
```

## Files likely touched

- `apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes_files.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes_remote_files_test.go`

## Dependencies

None.

## Risks

- The provisioning function returns success after an exec error. Assert the
  setup request itself so its return value cannot mask the missing streams.

## Parallelism

`sequential`

## Inputs

- [Remote agent credentials requirements](../../specs/executors/requirements/remote-agent-credentials.md)
- [Kubernetes auth setup design](../../specs/executors/system-design/remote-agent-credentials.md#kubernetes-auth-setup)
- `executor_kubernetes_session_env.go` and the recording fake in
  `executor_kubernetes_fakes_test.go`.

## Results

Implemented the setup exec stream change.

- Added `TestKubernetesManagedAuthSetupExecStreams`. It stages the session
  auth file and a file credential through `prepareSharedKubernetesCredentials`,
  then checks the setup exec against the recorded request. The setup exec
  targets the Pod UID and main container, uses the session home, sources the
  session auth file, sets stdin to nil and TTY to false, and drains stdout and
  stderr to `io.Discard`. Executor mode records zero setup execs.
- Red: the new test failed on the nil stdout writer before the production
  change. Green: the new test and the three existing credential provisioning
  tests passed.
- The full `internal/agent/runtime/lifecycle` package passed.
- `golangci-lint` on the changed package and `git diff --check` passed.
