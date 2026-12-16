---
id: "04-ssh-kubernetes"
specification_version: 1
title: "Verify SSH and Kubernetes storage identity"
status: done
wave: 2
depends_on: ["01-replay"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-REMOTE-CONTINUITY-003
acceptance_criteria:
  - AC-PLATFORM-REMOTE-CONTINUITY-003.1
  - AC-PLATFORM-REMOTE-CONTINUITY-003.2
system_design:
  - ../../specs/platform/system-design/remote-executor-continuity.md
---
# Task 04: Verify SSH and Kubernetes storage identity

## Summary

Enforce existing remote directory and claim bindings. Exercise managed, existing, split and ephemeral layouts without changing provisioning defaults.

## In scope

SSH task directory and Kubernetes fixtures for both retained claim types and ephemeral storage. Use TestRemoteContinuityStorageSSH in executor_ssh_control_test.go and TestRemoteContinuityStorageKubernetes in executor_kubernetes_restart_test.go. Simulate replacement here and run live infrastructure in task 08. Capture the failure before changing behavior.

## Out of scope

Converting ephemeral pods to persistent claims or changing SSH cleanup policy.

## Acceptance

- Retained layouts reopen the same history and preserve file hashes. Ephemeral storage advertises limited recovery.
- No foreign adoption or deletion. Only the original verified binding resumes.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/agent/runtime/lifecycle/executor_ssh_operations.go","apps/backend/internal/agent/runtime/lifecycle/executor_ssh_control_test.go","apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes.go","apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes_restart_test.go","apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes_shared_control.go","apps/backend/internal/agent/runtime/lifecycle/executor_ssh_journal.go","apps/backend/internal/agent/runtime/lifecycle/executor_ssh_recovery.go","apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes_journal.go","apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes_reconnect.go","apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes_recovery.go","apps/backend/internal/agent/runtime/lifecycle/remote_continuity_storage_test.go","apps/backend/internal/agentctl/journal/journal.go","apps/backend/internal/agentctl/journal/journal_existing_path_test.go"],"scenarios":[{"id":"ssh-recovery","ac":["AC-PLATFORM-REMOTE-CONTINUITY-003.1"],"owner":"04-ssh-kubernetes","setup":"SSH task directory","action":"Restart the helper and simulate host reboot","expected":"Same stream and matching dirty file hashes","check":"executor_ssh_control_test.go / TestRemoteContinuityStorageSSH","surfaces":[]},{"id":"ssh-failure","ac":["AC-PLATFORM-REMOTE-CONTINUITY-003.1"],"owner":"04-ssh-kubernetes","setup":"SSH task directory","action":"Replace the directory owner after a transient dial failure","expected":"Reject foreign adoption and cleanup. Retain the original binding","check":"executor_ssh_control_test.go / TestRemoteContinuityStorageSSH","surfaces":[]},{"id":"kubernetes-recovery","ac":["AC-PLATFORM-REMOTE-CONTINUITY-003.1"],"owner":"04-ssh-kubernetes","setup":"Managed PVC and existing claim in split and legacy layouts","action":"Replace a pod on its original claim","expected":"Same stream and matching dirty file hashes","check":"executor_kubernetes_restart_test.go / TestRemoteContinuityStorageKubernetes","surfaces":[]},{"id":"kubernetes-failure","ac":["AC-PLATFORM-REMOTE-CONTINUITY-003.1"],"owner":"04-ssh-kubernetes","setup":"Managed PVC and existing claim in split and legacy layouts","action":"Substitute another claim UID under the same name after a transient dial failure","expected":"Reject foreign adoption and cleanup. Retain the original binding","check":"executor_kubernetes_restart_test.go / TestRemoteContinuityStorageKubernetes","surfaces":[]},{"id":"kubernetes-ephemeral","ac":["AC-PLATFORM-REMOTE-CONTINUITY-003.2"],"owner":"04-ssh-kubernetes","setup":"Ephemeral workspace","action":"Replace the pod","expected":"Limited recovery with no journal promise","check":"executor_kubernetes_restart_test.go / TestRemoteContinuityStorageKubernetes","surfaces":[]}]}
```

## Verification

Run from the repository root. Use all scenario IDs as subcases. Confirm the named test actually ran and report any provider simulation separately from live evidence.

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/agent/runtime/lifecycle -count=1 -v -run 'TestRemoteContinuityStorage|Kubernetes.*Restart|SSHControl')
git diff --check
```

## Files likely touched

- `apps/backend/internal/agent/runtime/lifecycle/executor_ssh_operations.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_ssh_control_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes_restart_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes_shared_control.go`

## Dependencies

01-replay.

## Risks

Name reuse can hide replacement. Retain owner and claim identifiers, hashes and before and after inventories.

## Parallelism

`sequential`

## Inputs

[Requirements](../../specs/platform/requirements/remote-executor-continuity.md) · [Design](../../specs/platform/system-design/remote-executor-continuity.md) · [Provider matrix](plan.md#technical-approach). Include new source and test paths in scenario inputs before recording results.

## Results

- The initial checkpoint test showed a new PVC being opened as an existing journal. SSH replacement also treated a missing promise as fresh storage. The new tests distinguish fresh and retained PVC owners, block missing promised SSH storage and keep legacy SSH history limited. The provider tests used fixtures.


- Implemented SSH task-directory journal ownership and verification in `executor_ssh_journal.go`, `executor_ssh.go`, `executor_ssh_operations.go`, and `executor_ssh_recovery.go`. Implemented Kubernetes split/legacy root selection, claim identity validation, rejected foreign claims and explicit ephemeral limited classification in `executor_kubernetes_journal.go`, `executor_kubernetes.go`, `executor_kubernetes_reconnect.go`, and `executor_kubernetes_recovery.go`.
- Scenario verification: `TestRemoteContinuityStorageSSH` passed `ssh-recovery` and `ssh-failure`. `TestRemoteContinuityStorageKubernetes` passed `kubernetes-recovery`, `kubernetes-failure`, and `kubernetes-ephemeral` across managed PVC, existing claim and split/legacy layouts with matching dirty-file hashes.
- Regression verification: focused lifecycle SSH and Kubernetes restart/recovery tests passed. SSH reconnect rejects truncated retained journals and journals or owner directories removed after preflight without reinitializing; regressions `truncated-retained-journal`, `retained-journal-removed-after-preflight`, and `retained-journal-directory-removed-after-preflight` passed. Fresh Kubernetes, remote Docker, and plugin owner preparation is authorized explicitly before journal creation while reconnect requires the recorded existing journal even if a stale initialization marker exists.
- Evidence boundary: SSH and Kubernetes are deterministic fixture simulations. Live disposable host, cluster and namespace checks are blocked in Task 08 and are not treated as passed.

```json
[{"id":"ssh-recovery","attempt":1,"revision":"pluginsdk/v0.9.0-25-gbe4b7e352d4f-dirty","digest":"b3a2d83e4b76de1e67fdb661fceb3bea34cef2081984cf97fa63a95eaecd2afd","observed":"SSH fixture passed ssh-recovery: helper restart and host reboot simulation preserved stream and dirty file hashes.","evidence":["apps/backend/internal/agent/runtime/lifecycle/executor_ssh_control_test.go","apps/backend/internal/agent/runtime/lifecycle/remote_continuity_storage_test.go"],"sha256":{"apps/backend/internal/agent/runtime/lifecycle/executor_ssh_control_test.go":"25dbd89d79c41661c3f7977b5834b1038fb9559e07a1ac39fc3e0d62f70c3e90","apps/backend/internal/agent/runtime/lifecycle/remote_continuity_storage_test.go":"c359eb18127c1a3fb8b016c7e19da034ebd60b2a54797e57f4d2f4e4dc0a8a69"},"verdict":"pass"},{"id":"ssh-failure","attempt":1,"revision":"pluginsdk/v0.9.0-25-gbe4b7e352d4f-dirty","digest":"b3a2d83e4b76de1e67fdb661fceb3bea34cef2081984cf97fa63a95eaecd2afd","observed":"SSH fixture passed ssh-failure: foreign directory owner, missing state, unsafe owner path and removed retained journal/directory after preflight rejected; original binding retained.","evidence":["apps/backend/internal/agent/runtime/lifecycle/executor_ssh_control_test.go","apps/backend/internal/agent/runtime/lifecycle/executor_ssh_journal.go","apps/backend/internal/agent/runtime/lifecycle/remote_continuity_storage_test.go"],"sha256":{"apps/backend/internal/agent/runtime/lifecycle/executor_ssh_control_test.go":"25dbd89d79c41661c3f7977b5834b1038fb9559e07a1ac39fc3e0d62f70c3e90","apps/backend/internal/agent/runtime/lifecycle/executor_ssh_journal.go":"d55ff40d8ddf3df7c2c4f831f8b1244011fbe7a68d33afb248667e0f14febe16","apps/backend/internal/agent/runtime/lifecycle/remote_continuity_storage_test.go":"c359eb18127c1a3fb8b016c7e19da034ebd60b2a54797e57f4d2f4e4dc0a8a69"},"verdict":"pass"},{"id":"kubernetes-recovery","attempt":1,"revision":"pluginsdk/v0.9.0-25-gbe4b7e352d4f-dirty","digest":"b3a2d83e4b76de1e67fdb661fceb3bea34cef2081984cf97fa63a95eaecd2afd","observed":"Kubernetes fixture passed kubernetes-recovery across managed PVC and existing claim in split/legacy layouts: pod replacement retained stream and file hashes.","evidence":["apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes_restart_test.go","apps/backend/internal/agent/runtime/lifecycle/remote_continuity_storage_test.go"],"sha256":{"apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes_restart_test.go":"53715f9ba6d9d4d0e375096ff8c5e4d1c193a249727236de4ad68aeb5c0bf6a3","apps/backend/internal/agent/runtime/lifecycle/remote_continuity_storage_test.go":"c359eb18127c1a3fb8b016c7e19da034ebd60b2a54797e57f4d2f4e4dc0a8a69"},"verdict":"pass"},{"id":"kubernetes-failure","attempt":1,"revision":"pluginsdk/v0.9.0-25-gbe4b7e352d4f-dirty","digest":"b3a2d83e4b76de1e67fdb661fceb3bea34cef2081984cf97fa63a95eaecd2afd","observed":"Kubernetes fixture passed kubernetes-failure: substituted claim UID rejected; original binding retained.","evidence":["apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes_restart_test.go","apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes_journal.go"],"sha256":{"apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes_restart_test.go":"53715f9ba6d9d4d0e375096ff8c5e4d1c193a249727236de4ad68aeb5c0bf6a3","apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes_journal.go":"331520b9a715ab4985ba2069db0d49c052a0bd3572bdfce6192dded05d3a26cb"},"verdict":"pass"},{"id":"kubernetes-ephemeral","attempt":1,"revision":"pluginsdk/v0.9.0-25-gbe4b7e352d4f-dirty","digest":"b3a2d83e4b76de1e67fdb661fceb3bea34cef2081984cf97fa63a95eaecd2afd","observed":"Ephemeral fixture passed kubernetes-ephemeral: pod replacement reported limited recovery with no journal promise.","evidence":["apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes_restart_test.go","apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes.go"],"sha256":{"apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes_restart_test.go":"53715f9ba6d9d4d0e375096ff8c5e4d1c193a249727236de4ad68aeb5c0bf6a3","apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes.go":"0d057ca87d66117267ad8110f249e8f8fd5032cc9e63c9f2619279ae2b348c00"},"verdict":"pass"},{"id":"ssh-recovery","attempt":2,"revision":"4f85385aceea-dirty","digest":"53f381c2a93fb6dfabc1ccb05242bc2da35c0ad25899f850c4a10551427ca6b3","observed":"SSH fixture passed ssh-recovery: helper restart and host reboot simulation preserved stream and dirty file hashes.","evidence":["apps/backend/internal/agent/runtime/lifecycle/executor_ssh_control_test.go","apps/backend/internal/agent/runtime/lifecycle/remote_continuity_storage_test.go"],"sha256":{"apps/backend/internal/agent/runtime/lifecycle/executor_ssh_control_test.go":"25dbd89d79c41661c3f7977b5834b1038fb9559e07a1ac39fc3e0d62f70c3e90","apps/backend/internal/agent/runtime/lifecycle/remote_continuity_storage_test.go":"73648b1b04e7145fc577378e559321108dbfb391574db0c24849ced12861e4d8"},"verdict":"pass","resolution":"Repeated the affected checks after the journal ownership and adapter corrections."},{"id":"ssh-failure","attempt":2,"revision":"4f85385aceea-dirty","digest":"53f381c2a93fb6dfabc1ccb05242bc2da35c0ad25899f850c4a10551427ca6b3","observed":"SSH fixture passed ssh-failure: foreign directory owner, missing state, unsafe owner path and removed retained journal/directory after preflight rejected; original binding retained.","evidence":["apps/backend/internal/agent/runtime/lifecycle/executor_ssh_control_test.go","apps/backend/internal/agent/runtime/lifecycle/executor_ssh_journal.go","apps/backend/internal/agent/runtime/lifecycle/remote_continuity_storage_test.go"],"sha256":{"apps/backend/internal/agent/runtime/lifecycle/executor_ssh_control_test.go":"25dbd89d79c41661c3f7977b5834b1038fb9559e07a1ac39fc3e0d62f70c3e90","apps/backend/internal/agent/runtime/lifecycle/executor_ssh_journal.go":"5f4e307ea85ea1a0db1006680a2e989bea697628a9b16ba5c5d720ab63f1fe4c","apps/backend/internal/agent/runtime/lifecycle/remote_continuity_storage_test.go":"73648b1b04e7145fc577378e559321108dbfb391574db0c24849ced12861e4d8"},"verdict":"pass","resolution":"Repeated the affected checks after the journal ownership and adapter corrections."},{"id":"kubernetes-recovery","attempt":2,"revision":"4f85385aceea-dirty","digest":"53f381c2a93fb6dfabc1ccb05242bc2da35c0ad25899f850c4a10551427ca6b3","observed":"Kubernetes fixture passed kubernetes-recovery across managed PVC and existing claim in split/legacy layouts: pod replacement retained stream and file hashes.","evidence":["apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes_restart_test.go","apps/backend/internal/agent/runtime/lifecycle/remote_continuity_storage_test.go"],"sha256":{"apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes_restart_test.go":"53715f9ba6d9d4d0e375096ff8c5e4d1c193a249727236de4ad68aeb5c0bf6a3","apps/backend/internal/agent/runtime/lifecycle/remote_continuity_storage_test.go":"73648b1b04e7145fc577378e559321108dbfb391574db0c24849ced12861e4d8"},"verdict":"pass","resolution":"Repeated the affected checks after the journal ownership and adapter corrections."},{"id":"kubernetes-failure","attempt":2,"revision":"4f85385aceea-dirty","digest":"53f381c2a93fb6dfabc1ccb05242bc2da35c0ad25899f850c4a10551427ca6b3","observed":"Kubernetes fixture passed kubernetes-failure: substituted claim UID rejected; original binding retained.","evidence":["apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes_restart_test.go","apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes_journal.go"],"sha256":{"apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes_restart_test.go":"53715f9ba6d9d4d0e375096ff8c5e4d1c193a249727236de4ad68aeb5c0bf6a3","apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes_journal.go":"331520b9a715ab4985ba2069db0d49c052a0bd3572bdfce6192dded05d3a26cb"},"verdict":"pass","resolution":"Repeated the affected checks after the journal ownership and adapter corrections."},{"id":"kubernetes-ephemeral","attempt":2,"revision":"4f85385aceea-dirty","digest":"53f381c2a93fb6dfabc1ccb05242bc2da35c0ad25899f850c4a10551427ca6b3","observed":"Ephemeral fixture passed kubernetes-ephemeral: pod replacement reported limited recovery with no journal promise.","evidence":["apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes_restart_test.go","apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes.go"],"sha256":{"apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes_restart_test.go":"53715f9ba6d9d4d0e375096ff8c5e4d1c193a249727236de4ad68aeb5c0bf6a3","apps/backend/internal/agent/runtime/lifecycle/executor_kubernetes.go":"7582e4fe2cd7350abf14ab4b6a5d76e76c029f5d8305f06eda3ce989323ec5f9"},"verdict":"pass","resolution":"Repeated the affected checks after the journal ownership and adapter corrections."}]
```
