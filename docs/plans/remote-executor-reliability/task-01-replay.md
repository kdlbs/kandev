---
id: "01-replay"
specification_version: 1
title: "Fence remote replay and expose gaps"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-REMOTE-CONTINUITY-001
acceptance_criteria:
  - AC-PLATFORM-REMOTE-CONTINUITY-001.1
  - AC-PLATFORM-REMOTE-CONTINUITY-001.2
system_design:
  - ../../specs/platform/system-design/remote-executor-continuity.md
---
# Task 01: Fence remote replay and expose gaps

## Summary

Audit durable fallback and enforce committed cursors across reattachment. Preserve legacy access with unverified coverage.

## In scope

Two sessions sharing a host, one with 1,000 numbered messages. Extend remote_recovery_replay_test.go with TestRemoteContinuityReplay and the scenarios below. Capture the failure before changing behavior.

## Out of scope

Provider storage provisioning and new delivery protocols.

## Acceptance

- Exactly 1,000 ordered unique messages after reload, one dispatch and one terminal. The other session is unchanged.
- Distinct gap, wrong-owner and unavailable results. No cursor leap, replacement, cleanup or silent downgrade.

## Scenarios

```json
{"version": 1, "inputs": ["apps/backend/internal/agent/runtime/lifecycle/remote_recovery_evidence.go", "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_replay_test.go", "apps/backend/internal/agent/runtime/lifecycle/delivery_reconciliation.go", "apps/backend/internal/agent/runtime/lifecycle/delivery_reconciliation_test.go", "apps/backend/internal/agent/runtime/lifecycle/remote_recovery.go", "apps/backend/internal/agent/runtime/lifecycle/task08_remote_recovery_test.go", "apps/backend/internal/agent/runtime/lifecycle/delivery_retention_metadata.go", "apps/backend/internal/agent/runtime/lifecycle/durable_delivery_stream.go", "apps/backend/internal/agent/runtime/lifecycle/durable_adoption.go", "apps/backend/internal/agent/runtime/lifecycle/durable_journal.go", "apps/backend/internal/agent/runtime/lifecycle/persistence.go", "apps/backend/internal/agent/runtime/lifecycle/executor_backend.go", "apps/backend/internal/agent/runtime/lifecycle/remote_continuity_replay_test.go", "apps/backend/internal/agent/runtime/lifecycle/remote_continuity_replay_fixture_test.go", "apps/backend/internal/agentctl/journal/location.go", "apps/backend/internal/agent/runtime/runtime.go", "apps/backend/internal/agent/runtime/lifecycle/executor_standalone_journal_reconnect_test.go", "apps/backend/internal/agent/runtime/lifecycle/standalone_retained_builtin_mcp_test.go", "apps/backend/internal/agent/runtime/lifecycle/standalone_retained_journal_restart_test.go", "apps/backend/internal/agent/runtime/lifecycle/executor_docker_journal_reconnect_test.go", "apps/backend/internal/agentctl/journal/journal_existing_path_test.go"], "scenarios": [{"id": "replay-recovery", "ac": ["AC-PLATFORM-REMOTE-CONTINUITY-001.1"], "owner": "01-replay", "setup": "Two sessions sharing a host, one with 1,000 numbered messages", "action": "Disconnect after dispatch, drop again after 50 catch-up frames and restart between commit and ack", "expected": "Exactly 1,000 ordered unique messages after reload, one dispatch and one terminal. The other session is unchanged", "check": "remote_recovery_replay_test.go / TestRemoteContinuityReplay", "surfaces": []}, {"id": "replay-failure", "ac": ["AC-PLATFORM-REMOTE-CONTINUITY-001.2"], "owner": "01-replay", "setup": "Two sessions sharing a host, one with 1,000 numbered messages", "action": "Prune a range, return a foreign owner and then simulate unavailable storage on a previously durable stream", "expected": "Distinct gap, wrong-owner and unavailable results. No cursor leap, replacement, cleanup or silent downgrade", "check": "remote_recovery_replay_test.go / TestRemoteContinuityReplay", "surfaces": []}]}
```

## Verification

Run from the repository root. Use all scenario IDs as subcases. Confirm the named test actually ran and report any provider simulation separately from live evidence.

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/agent/runtime/lifecycle -count=1 -v -run 'TestRemoteContinuityReplay|RemoteRecovery|DetachRemote|DockerReconnect|StandaloneReconnect|StandaloneRetained')
git diff --check
```

## Files likely touched

- `apps/backend/internal/agentctl/journal/journal_existing_path_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/remote_recovery_evidence.go`
- `apps/backend/internal/agent/runtime/lifecycle/remote_recovery_replay_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/delivery_reconciliation.go`
- `apps/backend/internal/agent/runtime/lifecycle/delivery_reconciliation_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/remote_recovery.go`
- `apps/backend/internal/agent/runtime/lifecycle/task08_remote_recovery_test.go`

## Dependencies

None.

## Risks

A success terminal can mask missing messages. Save sequence ranges, receipt and ack positions and the SQL projection.

## Parallelism

`sequential`

## Inputs

[Requirements](../../specs/platform/requirements/remote-executor-continuity.md) · [Design](../../specs/platform/system-design/remote-executor-continuity.md) · [Provider matrix](plan.md#technical-approach). Include new source and test paths in scenario inputs before recording results.

## Results

- The partial replay regression reproduced the shared 15-second deadline. Verified a separate bounded catch-up window, retry after partial projection, caller cancellation and shutdown with lifecycle tests. Both previously stalled real sessions caught up from their saved cursors.

- Rechecked the focused recovery tests after merging the updated journal and plugin schema from main. The plugin SDK race tests and vet passed with regenerated bindings. Provider fixtures do not establish unattended reliability.

- The unowned-path regression failed before the change because opening a database wrote outside its directory. The journal package and replay checks passed after restricting parent markers to owned journals and sharing marker validation.

- The first CI run failed when separate files in one directory shared an initialization marker and standalone fixtures opened unprepared journals. Keying the marker by journal path and preparing the fresh fixtures restored distinct-session and retained-owner recovery. The journal suite also rejected a mismatched initialization marker and a missing database for an already initialized owner.


- Implemented delivery retention metadata keys and replay fencing in `delivery_retention_metadata.go`, `remote_recovery_evidence.go`, `durable_delivery_stream.go`, `durable_adoption.go`, `durable_journal.go`, `persistence.go`, and `executor_backend.go`. Legacy owners keep limited coverage; journaled owners cannot fall through to legacy acceptance.
- Scenario verification: `TestRemoteContinuityReplay` passed both subcases (`replay-recovery`, `replay-failure`) using the controlled SQL receipt, journal and agentctl transport fixture. The replay covers one dispatch, ordered unique 1,000-message projection, cursor fencing, pruned gaps, foreign owners and unavailable storage.
- Regression verification: the focused lifecycle remote-recovery regression set passed, including `TestRemoteRecoveryRetriesAfterPartialReplayTimeout` with persisted owner metadata preserved while allowing the newly recorded delivery identity keys.
- Evidence boundary: this is transport/provider simulation evidence only. Real host shutdown and live provider checks belong to Task 08 and are recorded there as blocked.

```json
[{"id":"replay-recovery","attempt":1,"revision":"pluginsdk/v0.9.0-25-gbe4b7e352d4f-dirty","digest":"7ae6c354e0465ee8a80e86fdf995cc1e54648ec907eee464228bd0c4ba635d92","observed":"Controlled SQL receipt, durable journal and agentctl transport fixture passed replay-recovery: one dispatch, ordered unique 1,000-message projection, second session unchanged.","evidence":["apps/backend/internal/agent/runtime/lifecycle/remote_recovery_replay_test.go","apps/backend/internal/agent/runtime/lifecycle/delivery_retention_metadata.go"],"sha256":{"apps/backend/internal/agent/runtime/lifecycle/remote_recovery_replay_test.go":"8e98748552f60b2d608858938884944014d97184a1ebf74f1ac7f5e512475efb","apps/backend/internal/agent/runtime/lifecycle/delivery_retention_metadata.go":"ba5a55439443415fcd3b37729cbfa0b93d3b91117fde5bfa3470516cbf5d4661"},"verdict":"pass"},{"id":"replay-failure","attempt":1,"revision":"pluginsdk/v0.9.0-25-gbe4b7e352d4f-dirty","digest":"7ae6c354e0465ee8a80e86fdf995cc1e54648ec907eee464228bd0c4ba635d92","observed":"Controlled fixture passed replay-failure: distinct gap, wrong-owner and unavailable results, no cursor leap, replacement, cleanup or downgrade.","evidence":["apps/backend/internal/agent/runtime/lifecycle/remote_recovery_replay_test.go","apps/backend/internal/agent/runtime/lifecycle/remote_recovery_evidence.go"],"sha256":{"apps/backend/internal/agent/runtime/lifecycle/remote_recovery_replay_test.go":"8e98748552f60b2d608858938884944014d97184a1ebf74f1ac7f5e512475efb","apps/backend/internal/agent/runtime/lifecycle/remote_recovery_evidence.go":"30c7ede3262bf1b929d05c8c20b0aafafcc3a2b31b27dc1e009202bcbadf2156"},"verdict":"pass"},{"id":"replay-recovery","attempt":2,"revision":"4f85385aceea-dirty","digest":"2131e57bdedef62f4f3b8ab831bbb2b3953691dfe6cd2d881c56d2a84b1bf4a2","observed":"Controlled SQL receipt, durable journal and agentctl transport fixture passed replay-recovery: one dispatch, ordered unique 1,000-message projection, second session unchanged.","evidence":["apps/backend/internal/agent/runtime/lifecycle/remote_recovery_replay_test.go","apps/backend/internal/agent/runtime/lifecycle/delivery_retention_metadata.go"],"sha256":{"apps/backend/internal/agent/runtime/lifecycle/remote_recovery_replay_test.go":"8e98748552f60b2d608858938884944014d97184a1ebf74f1ac7f5e512475efb","apps/backend/internal/agent/runtime/lifecycle/delivery_retention_metadata.go":"ba5a55439443415fcd3b37729cbfa0b93d3b91117fde5bfa3470516cbf5d4661"},"verdict":"pass","resolution":"Repeated the affected checks after the journal ownership and adapter corrections."},{"id":"replay-failure","attempt":2,"revision":"4f85385aceea-dirty","digest":"2131e57bdedef62f4f3b8ab831bbb2b3953691dfe6cd2d881c56d2a84b1bf4a2","observed":"Controlled fixture passed replay-failure: distinct gap, wrong-owner and unavailable results, no cursor leap, replacement, cleanup or downgrade.","evidence":["apps/backend/internal/agent/runtime/lifecycle/remote_recovery_replay_test.go","apps/backend/internal/agent/runtime/lifecycle/remote_recovery_evidence.go"],"sha256":{"apps/backend/internal/agent/runtime/lifecycle/remote_recovery_replay_test.go":"8e98748552f60b2d608858938884944014d97184a1ebf74f1ac7f5e512475efb","apps/backend/internal/agent/runtime/lifecycle/remote_recovery_evidence.go":"30c7ede3262bf1b929d05c8c20b0aafafcc3a2b31b27dc1e009202bcbadf2156"},"verdict":"pass","resolution":"Repeated the affected checks after the journal ownership and adapter corrections."},{"id":"replay-recovery","attempt":3,"revision":"4a926a262d8b-dirty","digest":"050029f7d0b7ad76d7df361e924ec86c78abac5be7dbfca57a3732cdd859ca62","observed":"Controlled SQL receipt, durable journal and agentctl transport fixture passed replay-recovery: one dispatch, ordered unique 1,000-message projection, second session unchanged.","evidence":["apps/backend/internal/agent/runtime/lifecycle/remote_recovery_replay_test.go","apps/backend/internal/agent/runtime/lifecycle/delivery_retention_metadata.go"],"sha256":{"apps/backend/internal/agent/runtime/lifecycle/remote_recovery_replay_test.go":"8e98748552f60b2d608858938884944014d97184a1ebf74f1ac7f5e512475efb","apps/backend/internal/agent/runtime/lifecycle/delivery_retention_metadata.go":"ba5a55439443415fcd3b37729cbfa0b93d3b91117fde5bfa3470516cbf5d4661"},"verdict":"pass","resolution":"Repeated the affected checks after the journal ownership and adapter corrections."},{"id":"replay-failure","attempt":3,"revision":"4a926a262d8b-dirty","digest":"050029f7d0b7ad76d7df361e924ec86c78abac5be7dbfca57a3732cdd859ca62","observed":"Controlled fixture passed replay-failure: distinct gap, wrong-owner and unavailable results, no cursor leap, replacement, cleanup or downgrade.","evidence":["apps/backend/internal/agent/runtime/lifecycle/remote_recovery_replay_test.go","apps/backend/internal/agent/runtime/lifecycle/remote_recovery_evidence.go"],"sha256":{"apps/backend/internal/agent/runtime/lifecycle/remote_recovery_replay_test.go":"8e98748552f60b2d608858938884944014d97184a1ebf74f1ac7f5e512475efb","apps/backend/internal/agent/runtime/lifecycle/remote_recovery_evidence.go":"30c7ede3262bf1b929d05c8c20b0aafafcc3a2b31b27dc1e009202bcbadf2156"},"verdict":"pass","resolution":"Repeated the affected checks after the journal ownership and adapter corrections."},{"id":"replay-recovery","attempt":4,"revision":"bdcff2793096-dirty","digest":"5a3735719c2ed721278765116e6f2718b4ce4192eb29e185681ec10aeadb1f31","observed":"Controlled SQL receipt, durable journal and agentctl transport fixture passed replay-recovery: one dispatch, ordered unique 1,000-message projection, second session unchanged.","evidence":["apps/backend/internal/agent/runtime/lifecycle/remote_recovery_replay_test.go","apps/backend/internal/agent/runtime/lifecycle/delivery_retention_metadata.go"],"sha256":{"apps/backend/internal/agent/runtime/lifecycle/remote_recovery_replay_test.go":"8e98748552f60b2d608858938884944014d97184a1ebf74f1ac7f5e512475efb","apps/backend/internal/agent/runtime/lifecycle/delivery_retention_metadata.go":"ba5a55439443415fcd3b37729cbfa0b93d3b91117fde5bfa3470516cbf5d4661"},"verdict":"pass","resolution":"Repeated the focused recovery checks with the merged journal and regenerated plugin bindings."},{"id":"replay-failure","attempt":4,"revision":"bdcff2793096-dirty","digest":"5a3735719c2ed721278765116e6f2718b4ce4192eb29e185681ec10aeadb1f31","observed":"Controlled fixture passed replay-failure: distinct gap, wrong-owner and unavailable results, no cursor leap, replacement, cleanup or downgrade.","evidence":["apps/backend/internal/agent/runtime/lifecycle/remote_recovery_replay_test.go","apps/backend/internal/agent/runtime/lifecycle/remote_recovery_evidence.go"],"sha256":{"apps/backend/internal/agent/runtime/lifecycle/remote_recovery_replay_test.go":"8e98748552f60b2d608858938884944014d97184a1ebf74f1ac7f5e512475efb","apps/backend/internal/agent/runtime/lifecycle/remote_recovery_evidence.go":"30c7ede3262bf1b929d05c8c20b0aafafcc3a2b31b27dc1e009202bcbadf2156"},"verdict":"pass","resolution":"Repeated the focused recovery checks with the merged journal and regenerated plugin bindings."},{"id":"replay-recovery","attempt":5,"revision":"1ae6de9da03b-dirty","digest":"d08ca4c7f70ac90e14a28b02e6c6d275ba26e0a139eae8444815cc16806c3c14","observed":"Controlled SQL receipt, durable journal and agentctl transport fixture passed replay-recovery: one dispatch, ordered unique 1,000-message projection, second session unchanged.","evidence":["apps/backend/internal/agent/runtime/lifecycle/remote_recovery_replay_test.go","apps/backend/internal/agent/runtime/lifecycle/delivery_retention_metadata.go"],"sha256":{"apps/backend/internal/agent/runtime/lifecycle/remote_recovery_replay_test.go":"683547d17775f2f98bffee9f7998b3a706b2c17c40e0ac1d9eaf9626d13f17ed","apps/backend/internal/agent/runtime/lifecycle/delivery_retention_metadata.go":"ba5a55439443415fcd3b37729cbfa0b93d3b91117fde5bfa3470516cbf5d4661"},"verdict":"pass","resolution":"Repeated the focused lifecycle, journal, process and plugin checks after the scope and recovery changes."},{"id":"replay-failure","attempt":5,"revision":"1ae6de9da03b-dirty","digest":"d08ca4c7f70ac90e14a28b02e6c6d275ba26e0a139eae8444815cc16806c3c14","observed":"Controlled fixture passed replay-failure: distinct gap, wrong-owner and unavailable results, no cursor leap, replacement, cleanup or downgrade.","evidence":["apps/backend/internal/agent/runtime/lifecycle/remote_recovery_replay_test.go","apps/backend/internal/agent/runtime/lifecycle/remote_recovery_evidence.go"],"sha256":{"apps/backend/internal/agent/runtime/lifecycle/remote_recovery_replay_test.go":"683547d17775f2f98bffee9f7998b3a706b2c17c40e0ac1d9eaf9626d13f17ed","apps/backend/internal/agent/runtime/lifecycle/remote_recovery_evidence.go":"30c7ede3262bf1b929d05c8c20b0aafafcc3a2b31b27dc1e009202bcbadf2156"},"verdict":"pass","resolution":"Repeated the focused lifecycle, journal, process and plugin checks after the scope and recovery changes."}]
```
