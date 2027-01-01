---
id: "12-close-pr-6550-review-regressions"
specification_version: 1
title: "Close PR 6550 review regressions"
status: in_progress
wave: 8
depends_on: []
finishes_after:
  - "01-required-steps"
  - "02-docker-and-setup-stage"
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-ENVIRONMENT-RECOVERY-001
  - REQ-EXECUTORS-ENVIRONMENT-RECOVERY-002
  - REQ-EXECUTORS-ENVIRONMENT-RECOVERY-003
  - REQ-EXECUTORS-PROFILE-LAYOUT-001
acceptance_criteria:
  - AC-EXECUTORS-ENVIRONMENT-RECOVERY-001.1
  - AC-EXECUTORS-ENVIRONMENT-RECOVERY-001.3
  - AC-EXECUTORS-ENVIRONMENT-RECOVERY-001.6
  - AC-EXECUTORS-ENVIRONMENT-RECOVERY-001.8
  - AC-EXECUTORS-ENVIRONMENT-RECOVERY-002.1
  - AC-EXECUTORS-ENVIRONMENT-RECOVERY-002.2
  - AC-EXECUTORS-ENVIRONMENT-RECOVERY-003.2
  - AC-EXECUTORS-PROFILE-LAYOUT-001.1
system_design:
  - ../../specs/executors/system-design/environment-failure-recovery.md
  - ../../specs/executors/system-design/profile-layout.md
---

# Task 12: Close PR 6550 review regressions

## Summary

Close the eight unresolved review findings on PR 6550 and add the MCP tools to
the public documentation coverage inventory.

## In scope

- Docker required setup with nonstandard checkout options and a checkout that
  the prepare script already cloned.
- Executor-specific shell behavior for Sprites, Kubernetes, Docker and SSH,
  plus strict shared/repository setup-stage scripts and Windows SSH required
  steps.
- Setup stage execution with only a short positive budget remaining.
- Stable profile save state without sending unchanged prepare-script text.
- Repair prompts scoped to the failed setup script.
- PowerShell default script selection in the SSH profile editor.
- Public docs coverage for environment setup MCP tools.
- Cross-platform CI regressions in container result-write fallback, controller
  process cleanup, and the Windows SSH script runner.

## Out of scope

- Changing the approved profile-page visual design.
- Resolving or replying to GitHub review threads.
- Full suites and E2E runs; CI owns those checks.

## Acceptance

- Every corrected executor path preserves required-step behavior, idempotent checkout setup and shell-specific syntax.
- Saving the prepare script settles the local form state, while unchanged script text remains absent from the API patch; repair instructions target the failed script.
- The SSH profile editor shows the configured shell's default, and public docs coverage accounts for both environment-setup MCP tools.
- A failed container result write still warns and starts the controller when tests run with elevated filesystem permissions.
- Controller cleanup assertions distinguish a live process from a reaped or zombie PID on Unix.
- The Windows SSH runner test writes its generated run and confirmation commands to temporary UTF-8 PowerShell files, avoiding the Windows process command-line limit; both cases report enough output to diagnose a missing confirmation state and satisfy the stop and continuation contract.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agent/runtime/lifecycle/default_scripts.go",
    "apps/backend/internal/agent/runtime/lifecycle/container.go",
    "apps/backend/internal/agent/runtime/lifecycle/container_entrypoint_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/script_runner_windows_impl.go",
    "apps/backend/internal/agent/runtime/lifecycle/script_runner_windows_impl_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/docker_launch.go",
    "apps/backend/internal/agent/runtime/lifecycle/environment_setup_stage.go",
    "apps/backend/internal/agent/runtime/lifecycle/environment_setup_stage_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes_bootstrap.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_operations.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_ssh_scripts.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_ssh_windows_scripts.go",
    "apps/backend/internal/agent/runtime/lifecycle/repository_checkout_options.go",
    "apps/backend/internal/agent/runtime/lifecycle/repository_checkout_options_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/required_steps.go",
    "apps/backend/internal/agent/runtime/lifecycle/required_steps_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/script_runner.go",
    "apps/backend/internal/scriptengine/providers.go",
    "apps/backend/internal/scriptengine/providers_test.go",
    "apps/backend/internal/scriptengine/providers_test_process_unix_test.go",
    "apps/backend/internal/scriptengine/providers_test_process_windows_test.go",
    "apps/backend/internal/task/handlers/executor_profile_handlers.go",
    "apps/backend/internal/task/handlers/executor_profile_handlers_test.go",
    "apps/web/app/settings/executors/[profileId]/page.tsx",
    "apps/web/lib/api/domains/executor-api.ts",
    "apps/web/components/settings/profile-edit/profile-edit-form-helpers.ts",
    "apps/web/components/settings/profile-edit/profile-edit-form-helpers.test.ts",
    "apps/web/components/settings/profile-edit/profile-scripts-group.tsx",
    "apps/web/components/settings/profile-edit/profile-scripts-group.test.tsx",
    "apps/web/components/task/chat/prepare-failure-notice.test.tsx",
    "scripts/validate-public-docs.mjs",
    "apps/web/src/locales/en/task.json",
    "apps/web/src/locales/fr/task.json",
    "apps/web/src/locales/ja/task.json",
    "apps/web/src/locales/ko/task.json",
    "apps/web/src/locales/pt-pt/task.json",
    "apps/web/src/locales/pseudo/task.json",
    "apps/web/src/locales/zh-cn/task.json",
    "apps/web/src/locales/zh-hk/task.json",
    "apps/web/src/locales/zh-tw/task.json",
    "docs/public/coverage.json"
  ],
  "scenarios": [
    {
      "id": "docker-checkout-options-and-reuse",
      "ac": [
        "AC-EXECUTORS-ENVIRONMENT-RECOVERY-001.1",
        "AC-EXECUTORS-ENVIRONMENT-RECOVERY-001.3"
      ],
      "owner": "12-close-pr-6550-review-regressions",
      "setup": "use a Docker profile with nonstandard repository checkout options and a prepare script that fails after cloning",
      "action": "run generated required steps against the same workspace",
      "expected": "checkout options are accepted and required setup reuses the existing repository without a second clone",
      "check": "TestDockerRequiredPrepareScriptSupportsNonstandardCheckoutOptions and TestDockerRequiredStepsReuseCheckoutAfterRepositorySetupFailure in the lifecycle package",
      "surfaces": []
    },
    {
      "id": "executor-script-exit-semantics",
      "ac": [
        "AC-EXECUTORS-ENVIRONMENT-RECOVERY-001.1",
        "AC-EXECUTORS-ENVIRONMENT-RECOVERY-001.6",
        "AC-EXECUTORS-ENVIRONMENT-RECOVERY-001.8"
      ],
      "owner": "12-close-pr-6550-review-regressions",
      "setup": "run a prepare script with a non-final failed command through generic, Docker and POSIX SSH runners, run shared/repository setup scripts in strict and ordinary modes, and resolve Windows SSH required steps for PowerShell",
      "action": "run each script path and resolve required setup",
      "expected": "Sprites, Kubernetes and Docker keep their existing child-shell behavior; POSIX SSH stops at the failed command; shared/repository setup scripts fail the step in both modes; Windows SSH receives PowerShell syntax",
      "check": "TestScriptRunnerPreservesShellSemanticsForPrepareScripts, TestSSHScriptRunnerUsesInheritedErrexitForPrepareScripts, TestEnvironmentSetupStageScriptsHonorErrexit, TestContainerEntrypointRecoversPrepareFailureAndRecordsResult, TestContainerEntrypointRequiredStepFailureBlocksAgentctl, TestContainerEntrypointRunsDurableStateAfterPrepareFailure, and TestSSHRequiredWindowsPrepareUsesPowerShellTemplate in the lifecycle package",
      "surfaces": []
    },
    {
      "id": "short-remaining-setup-budget",
      "ac": [
        "AC-EXECUTORS-ENVIRONMENT-RECOVERY-001.6"
      ],
      "owner": "12-close-pr-6550-review-regressions",
      "setup": "run the setup stage with a positive budget under the confirmation reserve and with a short positive budget after earlier work",
      "action": "execute a successful prepare script",
      "expected": "the script runs while the overall deadline has time remaining",
      "check": "TestEnvironmentSetupStageRunsQuickScriptWithShortRemainingBudget in the lifecycle package",
      "surfaces": []
    },
    {
      "id": "prepare-script-save-revision",
      "ac": [
        "AC-EXECUTORS-PROFILE-LAYOUT-001.1"
      ],
      "owner": "12-close-pr-6550-review-regressions",
      "setup": "save an edited prepare script and then compare it with the updated profile baseline",
      "action": "build the contributor revision and API request fields",
      "expected": "the local revision retains the saved script while the API omits unchanged text; Local Docker and Kubernetes credentials and settings remain represented by their existing controls",
      "check": "prepareScriptSaveFields unit test and the settings save-contributor tests",
      "surfaces": []
    },
    {
      "id": "repair-prompt-targets-failed-script",
      "ac": [
        "AC-EXECUTORS-ENVIRONMENT-RECOVERY-002.2"
      ],
      "owner": "12-close-pr-6550-review-regressions",
      "setup": "fail a repository setup script while the profile prepare script succeeds",
      "action": "ask the agent to repair the failure",
      "expected": "the visible message asks to repair only the script for that exact failed step",
      "check": "prepare-failure-notice.test.tsx",
      "surfaces": []
    },
    {
      "id": "windows-ssh-editor-default",
      "ac": [
        "AC-EXECUTORS-PROFILE-LAYOUT-001.1"
      ],
      "owner": "12-close-pr-6550-review-regressions",
      "setup": "open the SSH profile Scripts group with the configured shell set to PowerShell",
      "action": "load the default prepare script",
      "expected": "the editor requests and receives the PowerShell default instead of showing the POSIX template",
      "check": "TestHTTPGetDefaultScriptReturnsPowerShellForWindowsSSH and profile-scripts-group.test.tsx",
      "surfaces": []
    },
    {
      "id": "public-environment-setup-tool-coverage",
      "ac": [
        "AC-EXECUTORS-ENVIRONMENT-RECOVERY-003.2"
      ],
      "owner": "12-close-pr-6550-review-regressions",
      "setup": "validate the public documentation coverage inventory against registered MCP tools",
      "action": "run the public docs validator",
      "expected": "get_environment_setup_kandev and propose_environment_setup_kandev are covered exactly once",
      "check": "node scripts/validate-public-docs.mjs",
      "surfaces": []
    },
    {
      "id": "container-result-write-failure",
      "ac": [
        "AC-EXECUTORS-ENVIRONMENT-RECOVERY-001.1",
        "AC-EXECUTORS-ENVIRONMENT-RECOVERY-002.1"
      ],
      "owner": "12-close-pr-6550-review-regressions",
      "setup": "configure the container entrypoint's prepare-result path as an existing directory so the write fails regardless of runner permissions",
      "action": "run a successful prepare script and required agentctl startup",
      "expected": "the entrypoint logs the unavailable-result warning and starts the controller",
      "check": "TestContainerEntrypointResultWriteFailureDoesNotFailLaunch in the lifecycle package",
      "surfaces": []
    },
    {
      "id": "controller-test-process-cleanup",
      "ac": [
        "AC-EXECUTORS-ENVIRONMENT-RECOVERY-001.1"
      ],
      "owner": "12-close-pr-6550-review-regressions",
      "setup": "run the generated agentctl start command against fake controllers that remain alive through health checks",
      "action": "stop each exact test controller PID and inspect its process state",
      "expected": "cleanup does not report a terminated controller as live, even when the kernel has not reaped its zombie PID",
      "check": "TestAgentctlProviderWaitsForHealth, TestAgentctlProviderAllowsSlowHealthWhenControllerKeepsRunning, and TestAgentctlProviderAllowsRunningControllerWithoutCurl in the scriptengine package",
      "surfaces": []
    },
    {
      "id": "windows-script-runner-job-object-confirmation",
      "ac": [
        "AC-EXECUTORS-ENVIRONMENT-RECOVERY-001.8"
      ],
      "owner": "12-close-pr-6550-review-regressions",
      "setup": "run Windows SSH scripts that time out with a child and that succeed with a short-lived background child",
      "action": "confirm the runner state after each command",
      "expected": "the harness launches generated commands from temporary PowerShell files; timeout stops all child processes and is confirmed; success preserves the background child and removes runner state",
      "check": "TestSSHWindowsScriptRunnerJobObject on a Windows runner, with runner and confirmation output included on failure",
      "surfaces": []
    }
  ]
}
```

## Verification

```bash
GOMAXPROCS=2 go test -trimpath -tags fts5 -p=1 ./internal/agent/runtime/lifecycle ./internal/task/handlers ./internal/scriptengine -run '^(TestDockerRequiredPrepareScriptSupportsNonstandardCheckoutOptions|TestDockerRequiredStepsRejectPartialCheckout|TestDockerRequiredStepsReuseCheckoutAfterRepositorySetupFailure|TestDockerCheckoutOptionsAcceptSavedDefaultTemplate|TestRepositoryCheckoutOptionsDockerPrimary|TestSSHRequiredWindowsPrepareUsesPowerShellTemplate|TestScriptRunnerPreservesShellSemanticsForPrepareScripts|TestSSHScriptRunnerUsesInheritedErrexitForPrepareScripts|TestEnvironmentSetupStage.*|TestContainerEntrypoint.*|TestHTTPGetDefaultScriptReturnsPowerShellForWindowsSSH|TestSSHWindowsScriptRunnerJobObject|TestAgentctlProviderWaitsForHealth|TestAgentctlProviderAllowsSlowHealthWhenControllerKeepsRunning|TestAgentctlProviderAllowsRunningControllerWithoutCurl)$' -count=1 -timeout=90s
pnpm exec vitest run components/settings/profile-edit/profile-edit-form-helpers.test.ts components/settings/profile-edit/profile-scripts-group.test.tsx components/task/chat/prepare-failure-notice.test.tsx
node scripts/validate-public-docs.mjs
```

## Files likely touched

- `apps/backend/internal/agent/runtime/lifecycle/default_scripts.go`
- `apps/backend/internal/agent/runtime/lifecycle/container.go`
- `apps/backend/internal/agent/runtime/lifecycle/container_entrypoint_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/script_runner_windows_impl.go`
- `apps/backend/internal/agent/runtime/lifecycle/script_runner_windows_impl_test.go`
- `apps/backend/internal/scriptengine/providers_test_process_unix_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/docker_launch.go`
- `apps/backend/internal/agent/runtime/lifecycle/environment_setup_stage.go`
- `apps/backend/internal/agent/runtime/lifecycle/environment_setup_stage_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes_bootstrap.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites_operations.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_ssh_scripts.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_ssh_windows_scripts.go`
- `apps/backend/internal/agent/runtime/lifecycle/repository_checkout_options.go`
- `apps/backend/internal/agent/runtime/lifecycle/repository_checkout_options_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/required_steps.go`
- `apps/backend/internal/agent/runtime/lifecycle/required_steps_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/script_runner.go`
- `apps/backend/internal/agent/runtime/lifecycle/script_runner.go`
- `apps/backend/internal/task/handlers/executor_profile_handlers.go`
- `apps/web/app/settings/executors/[profileId]/page.tsx`
- `apps/web/components/settings/profile-edit/profile-edit-form-helpers.ts`
- `apps/web/components/settings/profile-edit/profile-scripts-group.tsx`
- `apps/web/components/task/chat/prepare-failure-notice.tsx`
- `apps/web/src/locales/*/task.json`
- `docs/public/coverage.json`

## Dependencies

Tasks 01 and 02.

## Risks

Windows PowerShell execution is not exercised on this host. CI must verify the
runtime path; the local tests verify the resolved script and the shell selection.

## Parallelism

`sequential`

## Results

```json
[
  {
    "id": "docker-checkout-options-and-reuse",
    "attempt": 1,
    "revision": "594a12e2b2 (dirty working tree)",
    "digest": "499946827e1f234034305dde5c1a3ba19fa0c6112d8181a3addda45f09c066ca",
    "observed": "The nonstandard checkout options resolved and the required steps reused the repository cloned before repository setup failed.",
    "evidence": [
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-6550-focused-go.log"
    ],
    "sha256": {
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-6550-focused-go.log": "4f7e3a4a47fb664b39f9c2d01339c17330cfbddaadd12af67862f23084fc448b"
    },
    "verdict": "pass",
    "command": "set -o pipefail; TMPDIR=/private/tmp/kdv-507d/worker GOMAXPROCS=2 go test -trimpath ./internal/task/handlers ./internal/agent/runtime/lifecycle -run 'Test(KubernetesTaskPod(RetryAfterConfirmedFirstLaunchRollback|FailedRollbackKeepsProvisionalInventory|ResetDeletesRecordedResourcesWithoutControlSecrets|InventoryReleaseSkipsRetainedWorkspace)|DockerRequiredPrepareScriptSupportsNonstandardCheckoutOptions|DockerRequiredStepsReuseCheckoutAfterRepositorySetupFailure|SSHRequiredWindowsPrepareUsesPowerShellTemplate|ScriptRunnerPreservesShellErrexitForPrepareScripts|EnvironmentSetupStageRunsQuickScriptWithShortRemainingBudget|HTTPGetDefaultScriptReturnsPowerShellForWindowsSSH)$' -count=1 -timeout=90s -v 2>&1 | tee /Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-6550-focused-go.log"
  },
  {
    "id": "executor-script-exit-semantics",
    "attempt": 1,
    "revision": "594a12e2b2 (dirty working tree)",
    "digest": "499946827e1f234034305dde5c1a3ba19fa0c6112d8181a3addda45f09c066ca",
    "observed": "The shared POSIX runner stops after a nonzero command; Windows SSH required steps resolve to PowerShell syntax. These paths also cover the shared Sprites, Kubernetes and POSIX SSH runner callers by code inspection.",
    "evidence": [
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-6550-focused-go.log"
    ],
    "sha256": {
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-6550-focused-go.log": "4f7e3a4a47fb664b39f9c2d01339c17330cfbddaadd12af67862f23084fc448b"
    },
    "verdict": "pass",
    "command": "set -o pipefail; TMPDIR=/private/tmp/kdv-507d/worker GOMAXPROCS=2 go test -trimpath ./internal/task/handlers ./internal/agent/runtime/lifecycle -run 'Test(KubernetesTaskPod(RetryAfterConfirmedFirstLaunchRollback|FailedRollbackKeepsProvisionalInventory|ResetDeletesRecordedResourcesWithoutControlSecrets|InventoryReleaseSkipsRetainedWorkspace)|DockerRequiredPrepareScriptSupportsNonstandardCheckoutOptions|DockerRequiredStepsReuseCheckoutAfterRepositorySetupFailure|SSHRequiredWindowsPrepareUsesPowerShellTemplate|ScriptRunnerPreservesShellErrexitForPrepareScripts|EnvironmentSetupStageRunsQuickScriptWithShortRemainingBudget|HTTPGetDefaultScriptReturnsPowerShellForWindowsSSH)$' -count=1 -timeout=90s -v 2>&1 | tee /Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-6550-focused-go.log"
  },
  {
    "id": "short-remaining-setup-budget",
    "attempt": 1,
    "revision": "594a12e2b2 (dirty working tree)",
    "digest": "499946827e1f234034305dde5c1a3ba19fa0c6112d8181a3addda45f09c066ca",
    "observed": "Both a 15-second configured limit and 10 seconds remaining after prior work ran the prepare script successfully.",
    "evidence": [
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-6550-focused-go.log"
    ],
    "sha256": {
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-6550-focused-go.log": "4f7e3a4a47fb664b39f9c2d01339c17330cfbddaadd12af67862f23084fc448b"
    },
    "verdict": "pass",
    "command": "set -o pipefail; TMPDIR=/private/tmp/kdv-507d/worker GOMAXPROCS=2 go test -trimpath ./internal/task/handlers ./internal/agent/runtime/lifecycle -run 'Test(KubernetesTaskPod(RetryAfterConfirmedFirstLaunchRollback|FailedRollbackKeepsProvisionalInventory|ResetDeletesRecordedResourcesWithoutControlSecrets|InventoryReleaseSkipsRetainedWorkspace)|DockerRequiredPrepareScriptSupportsNonstandardCheckoutOptions|DockerRequiredStepsReuseCheckoutAfterRepositorySetupFailure|SSHRequiredWindowsPrepareUsesPowerShellTemplate|ScriptRunnerPreservesShellErrexitForPrepareScripts|EnvironmentSetupStageRunsQuickScriptWithShortRemainingBudget|HTTPGetDefaultScriptReturnsPowerShellForWindowsSSH)$' -count=1 -timeout=90s -v 2>&1 | tee /Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-6550-focused-go.log"
  },
  {
    "id": "prepare-script-save-revision",
    "attempt": 1,
    "revision": "594a12e2b2 (dirty working tree)",
    "digest": "499946827e1f234034305dde5c1a3ba19fa0c6112d8181a3addda45f09c066ca",
    "observed": "The profile payload keeps the saved script in its contribution revision and emits an API script field only while its value differs from the profile baseline. The generic and Kubernetes contributor suites passed.",
    "evidence": [
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-6550-focused-web-final.log"
    ],
    "sha256": {
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-6550-focused-web-final.log": "2f240a7c2c44f6a5b96f220cf38cb1a21f2fe3111d35dc6c31ea700ee47a8462"
    },
    "verdict": "pass",
    "command": "set -o pipefail; pnpm exec vitest run --reporter=verbose components/settings/profile-edit/profile-edit-form-helpers.test.ts components/settings/profile-edit/profile-scripts-group.test.tsx components/settings/profile-edit/use-executor-profile-save-contributor.test.tsx components/settings/profile-edit/use-kubernetes-profile-page-save-contributor.test.tsx components/task/chat/prepare-failure-notice.test.tsx lib/task/executor-environment-reset.test.ts 2>&1 | tee /Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-6550-focused-web-final.log"
  },
  {
    "id": "repair-prompt-targets-failed-script",
    "attempt": 1,
    "revision": "594a12e2b2 (dirty working tree)",
    "digest": "499946827e1f234034305dde5c1a3ba19fa0c6112d8181a3addda45f09c066ca",
    "observed": "A repository-script failure now sends a normal user message that asks for that exact script's repair; it no longer assumes the profile prepare script failed.",
    "evidence": [
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-6550-focused-web-final.log"
    ],
    "sha256": {
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-6550-focused-web-final.log": "2f240a7c2c44f6a5b96f220cf38cb1a21f2fe3111d35dc6c31ea700ee47a8462"
    },
    "verdict": "pass",
    "command": "set -o pipefail; pnpm exec vitest run --reporter=verbose components/settings/profile-edit/profile-edit-form-helpers.test.ts components/settings/profile-edit/profile-scripts-group.test.tsx components/settings/profile-edit/use-executor-profile-save-contributor.test.tsx components/settings/profile-edit/use-kubernetes-profile-page-save-contributor.test.tsx components/task/chat/prepare-failure-notice.test.tsx lib/task/executor-environment-reset.test.ts 2>&1 | tee /Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-6550-focused-web-final.log"
  },
  {
    "id": "windows-ssh-editor-default",
    "attempt": 1,
    "revision": "594a12e2b2 (dirty working tree)",
    "digest": "499946827e1f234034305dde5c1a3ba19fa0c6112d8181a3addda45f09c066ca",
    "observed": "The profile editor includes the configured PowerShell shell in default-script lookup, and the endpoint returns the PowerShell template. This proves script selection and display data, not execution on Windows.",
    "evidence": [
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-6550-focused-go.log",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-6550-focused-web-final.log"
    ],
    "sha256": {
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-6550-focused-go.log": "4f7e3a4a47fb664b39f9c2d01339c17330cfbddaadd12af67862f23084fc448b",
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-6550-focused-web-final.log": "2f240a7c2c44f6a5b96f220cf38cb1a21f2fe3111d35dc6c31ea700ee47a8462"
    },
    "verdict": "pass",
    "command": "Go: set -o pipefail; TMPDIR=/private/tmp/kdv-507d/worker GOMAXPROCS=2 go test -trimpath ./internal/task/handlers ./internal/agent/runtime/lifecycle -run 'Test(KubernetesTaskPod(RetryAfterConfirmedFirstLaunchRollback|FailedRollbackKeepsProvisionalInventory|ResetDeletesRecordedResourcesWithoutControlSecrets|InventoryReleaseSkipsRetainedWorkspace)|DockerRequiredPrepareScriptSupportsNonstandardCheckoutOptions|DockerRequiredStepsReuseCheckoutAfterRepositorySetupFailure|SSHRequiredWindowsPrepareUsesPowerShellTemplate|ScriptRunnerPreservesShellErrexitForPrepareScripts|EnvironmentSetupStageRunsQuickScriptWithShortRemainingBudget|HTTPGetDefaultScriptReturnsPowerShellForWindowsSSH)$' -count=1 -timeout=90s -v; Web: set -o pipefail; pnpm exec vitest run --reporter=verbose components/settings/profile-edit/profile-edit-form-helpers.test.ts components/settings/profile-edit/profile-scripts-group.test.tsx components/settings/profile-edit/use-executor-profile-save-contributor.test.tsx components/settings/profile-edit/use-kubernetes-profile-page-save-contributor.test.tsx components/task/chat/prepare-failure-notice.test.tsx lib/task/executor-environment-reset.test.ts"
  },
  {
    "id": "public-environment-setup-tool-coverage",
    "attempt": 1,
    "revision": "594a12e2b2 (dirty working tree)",
    "digest": "499946827e1f234034305dde5c1a3ba19fa0c6112d8181a3addda45f09c066ca",
    "observed": "The public docs validator accounted for all 63 published docs pages and the registered environment setup tools, including get and propose.",
    "evidence": [
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-6550-public-docs.log"
    ],
    "sha256": {
      "/Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-6550-public-docs.log": "ce3cfb9ca47fe9cde28ce74a407082cd156e5b51b2dae5ffb4ad76f2342dc5b0"
    },
    "verdict": "pass",
    "command": "set -o pipefail; node scripts/validate-public-docs.mjs 2>&1 | tee /Users/cfl12/.kandev/tasks/http-localhost-38429_k8bdcb5z/.kandev-artifacts/runs/2026-12-31-resilient-executor-final/batch-6550-public-docs.log"
  }
]
```

### PR fixup status

- On `17ec54fa1ced4dbc3299348ebdabae9a3b169a07`, the Windows runner test failed before the runner started because the generated `-EncodedCommand` exceeded the Windows process command-line limit.
- On `6c8c38be6a74dd481367dfc8cf96573869d01dba`, the temporary-file invocation removed that launch failure and the background-child success case passed. The timeout case still failed because `result.timedOut` was false.
- The next fixup includes runner and confirmation output on every failing assertion. Native Windows CI must verify the remaining timeout behavior.
- Main at `50830fa64264e64b31428ba7b63132d6c9665a63` still fails Backend Tests run `53077052934`; the corresponding backend shard tests pass on PR head `8cefe1706d10b104fec754a62f19ae5ecbc119e4`, while its native Windows timeout case and nine E2E leaf cases failed in Full CI run `53094833658`.
- Focused E2E reruns on the current working tree pass for the mobile canvas scroll editor, profile-slot edit journey, auto-scroll state transitions, lost mobile delete reconciliation, and mobile automatic restart warning. The repair prompt, environment failure, and remote estimate cases also pass in their focused runs.
- The Windows runner now writes `timeout_pending` before termination and treats that state as timeout evidence during confirmation. Its generated-command static test passes locally; the native Windows runner test remains pending CI verification.
