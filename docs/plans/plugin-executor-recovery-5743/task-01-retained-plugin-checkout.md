---
id: "01-retained-plugin-checkout"
title: "Reuse the retained plugin checkout"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-PLUGIN-002
  - REQ-EXECUTORS-PLUGIN-004
  - REQ-PLATFORM-DURABLE-RESTART-RECONCILIATION-001
acceptance_criteria:
  - AC-EXECUTORS-PLUGIN-002.3
  - AC-EXECUTORS-PLUGIN-004.1
  - AC-PLATFORM-DURABLE-RESTART-RECONCILIATION-001.6
system_design:
  - ../../specs/executors/system-design/remote-executor-plugins.md
  - ../../specs/platform/system-design/durable-restart-reconciliation.md
---

# Task 01. Reuse the retained plugin checkout

## Summary

Required workspace reuse skips repository projection after the plugin backend
attaches to the recorded environment. An established workspace can resume
with a launch request that carries no clone URL.

## In scope

- Add `TestPluginRemoteLaunchReconcilesWorkspace` using the existing retained
  workspace HTTP fixture. Required reuse with one repository and no clone URL
  reproduces the failure. Cover both fresh launch URL cases and retained
  multi-repository input with populated URLs in the same table.
- Add the `plugin_remote` and `WorkspaceReuseRequired` guard before
  `remoteWorkspaceProjectionFromLaunch`. This is after executor creation and
  identity validation in `launchInternal`.
- Run the existing stopped-plugin reopen test as a control for same-resource
  reattachment.

## Out of scope

- Retained checkout inspection and changes to clone URL resolution.
- Recovery proof, rollback policy, and provider provisioning changes.

## Acceptance

- A ready, repo-backed retained plugin workspace with no launch clone URL
  reaches the continuation stage after authenticating the recorded attach.
  The fixture observes zero repository materialization calls.
- A fresh plugin launch requires a clone URL and materializes its primary
  repository with that URL. Remote Docker retains its verification path.
- The existing retained attach checks still gate reopening the recorded
  plugin environment.

## Verification

```bash
(cd apps/backend && go test -trimpath -tags fts5 -p 2 ./internal/agent/runtime/lifecycle ./internal/orchestrator/executor -run '^(TestPluginRemoteLaunchReconcilesWorkspace|TestManagerReopensStoppedPluginExecutorByAttachingRetainedEnvironment|TestLaunchRepositoryReconciliation.*|TestWorkspaceReuseAllowed.*|TestApplyRepositoryConfig_ReuseRequiredDoesNotRequireCloneURL)$' -count=1)
```

| Lifecycle case | Assertion | Evidence |
| --- | --- | --- |
| Restart and resume | Saved environment identity reaches authenticated attach and projection skips cloning | New `TestPluginRemoteLaunchReconcilesWorkspace` and the existing stopped-plugin reopen test |
| Fresh launch | Valid URL materializes the primary. Missing URL fails | Fresh cases in the new projection test |
| Entry path | `WorkspaceReuseRequired` remains the orchestrator's input to authenticated attachment | Existing workspace reuse and preparation tests |

## Files likely touched

- `apps/backend/internal/agent/runtime/lifecycle/retained_launch_workspace.go`
- `apps/backend/internal/agent/runtime/lifecycle/retained_repository_verification_test.go`

## Dependencies

None.

## Risks

`WorkspaceReuseRequired` selects the attach-only branch in
`PluginRemoteExecutor.CreateInstance`. The workspace reconciliation runs
after successful creation and identity validation, so that flag identifies
a completed attach at this point. Remote Docker sets `instance.ReusedWorkspace`
for its separate checkout verifier.

## Parallelism

`sequential`

## Inputs

- [Plugin launch and inventory design](../../specs/executors/system-design/remote-executor-plugins.md#inventory-and-launch-flow)
- [Stopped retained agent design](../../specs/platform/system-design/durable-restart-reconciliation.md#stopped-agent-in-a-retained-remote-environment)

## Results

Implemented. `reconcileLaunchWorkspace` skips repository projection for a
required-reuse plugin launch. `TestPluginRemoteLaunchReconcilesWorkspace`
covers retained reattach without a clone URL, retained multi-repository input,
fresh materialization, and a fresh launch without a URL. The stopped-plugin
reopen and retained repository verification tests pass as controls.
