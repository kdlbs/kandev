---
id: "02-sprites"
specification_version: 1
title: "Enable retained Sprites journals"
status: done
wave: 2
depends_on: ["01-replay"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-REMOTE-CONTINUITY-002
acceptance_criteria:
  - AC-PLATFORM-REMOTE-CONTINUITY-002.1
  - AC-PLATFORM-REMOTE-CONTINUITY-002.2
system_design:
  - ../../specs/platform/system-design/remote-executor-continuity.md
---
# Task 02: Enable retained Sprites journals

## Summary

Configure a private per-owner journal at Sprite creation. Verify storage before admission and require explicit recovery from confirmed absence.

## In scope

Fresh and legacy Sprite fixtures with dirty tracked and untracked files. Extend executor_sprites_operations_test.go with TestRemoteContinuitySprites and the scenarios below. Capture the failure before changing behavior.

Simulate controller restart in executor_sprites_recovery_test.go independently of helper replacement. Task 08 owns live shutdown evidence.

## Out of scope

Plugin configuration and migration of a live legacy stream.

## Acceptance

- Reopen the original stream, match file hashes and replay once. The legacy fixture stays limited.
- Block unsafe dispatch, preserve the original binding and require a deliberate fresh start after absence.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/agent/runtime/lifecycle/executor_sprites.go","apps/backend/internal/agent/runtime/lifecycle/executor_sprites_operations.go","apps/backend/internal/agent/runtime/lifecycle/executor_sprites_operations_test.go","apps/backend/internal/agent/runtime/lifecycle/executor_sprites_recovery.go","apps/backend/internal/agent/runtime/lifecycle/executor_sprites_recovery_test.go","apps/backend/internal/agent/runtime/lifecycle/executor_sprites_fallback_test.go","apps/backend/internal/agent/runtime/lifecycle/executor_sprites_journal.go","apps/backend/internal/agent/runtime/lifecycle/executor_sprites_e2e_test.go","apps/backend/internal/agentctl/journal/journal.go","apps/backend/internal/agentctl/journal/journal_existing_path_test.go"],"scenarios":[{"id":"sprites-recovery","ac":["AC-PLATFORM-REMOTE-CONTINUITY-002.1"],"owner":"02-sprites","setup":"Fresh and legacy Sprite fixtures with dirty tracked and untracked files","action":"Replace the helper and reattach with the same resource and retained path","expected":"Reopen the original stream, match file hashes and replay once. The legacy fixture stays limited","check":"executor_sprites_operations_test.go / TestRemoteContinuitySprites","surfaces":[]},{"id":"sprites-failure","ac":["AC-PLATFORM-REMOTE-CONTINUITY-002.2"],"owner":"02-sprites","setup":"Fresh and legacy Sprite fixtures with dirty tracked and untracked files","action":"Make the path unwritable, full, missing or a symlink, then distinguish provider timeout from confirmed destruction","expected":"Block unsafe dispatch, preserve the original binding and require a deliberate fresh start after absence","check":"executor_sprites_operations_test.go / TestRemoteContinuitySprites","surfaces":[]},{"id":"sprites-controller","ac":["AC-PLATFORM-REMOTE-CONTINUITY-002.1"],"owner":"02-sprites","setup":"Retained Sprite fixture and persisted receipt","action":"Reconstruct the controller manager with the same database while the helper remains live","expected":"Reattach to the exact execution, recover output once and preserve both file hashes. Task 08 proves live restart","check":"executor_sprites_recovery_test.go / TestRemoteContinuitySpritesController","surfaces":[]}]}
```

## Verification

Run from the repository root. Use all scenario IDs as subcases. Confirm the named test actually ran and report any provider simulation separately from live evidence.

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/agent/runtime/lifecycle -count=1 -v -run 'TestRemoteContinuitySprites|Sprites')
git diff --check
```

## Files likely touched

- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites_operations.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites_operations_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites_recovery.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites_recovery_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites_fallback_test.go`

## Dependencies

01-replay.

## Risks

Changing the shared request builder can affect plugins. Record sanitized create requests and provider create and destroy counts.

## Parallelism

`sequential`

## Inputs

[Requirements](../../specs/platform/requirements/remote-executor-continuity.md) · [Design](../../specs/platform/system-design/remote-executor-continuity.md) · [Provider matrix](plan.md#technical-approach). Include new source and test paths in scenario inputs before recording results.

## Results

- Rechecked the Sprites fixtures after the journal ownership changes. On a disposable Sprite, the rebuilt helper replayed the same 3,017 events after replacement, including 1,000 ordered mock messages and one completion. The untracked file survived and the Sprite was deleted. This exercise covered the helper only.


- Implemented retained per-owner Sprite journal selection, storage verification, missing-state gating and explicit fresh-start handling in `executor_sprites_journal.go`, `executor_sprites.go`, `executor_sprites_operations.go`, and `executor_sprites_recovery.go`.
- Scenario verification: `TestRemoteContinuitySprites` passed `sprites-recovery` and `sprites-failure` (including unwritable, full, missing, symlink, foreign-owner, initialization-over-existing and confirmed-destruction cases). `TestRemoteContinuitySpritesController` passed `sprites-controller`, reconstructing the controller manager against the same database while the helper remained live.
- Regression verification: focused lifecycle Sprites recovery/operations tests passed, including `TestSpritesRetainedMissingSpriteRequiresExplicitFreshStart`, retained-owner initialization protection, and truncated/corrupt retained journal rejection.
- Journal reconnect hardening: `journal.Open` fails closed on pre-existing empty/corrupt paths and never initializes over retained state; fresh owner preparation writes a one-use initialization marker bound to the owner marker, and `journal.Open` consumes it, refuses mismatched/unowned markers, and rejects a missing standard owner path or removed retained journal/directory after reconnect preflight. Existing journals require a matching owner marker and no lost tombstone, while explicit reconnect requests refuse stale initialization markers. Sprites reconnect validates non-empty bbolt magic before accepting state. Regressions passed in `journal`, `TestRemoteContinuitySprites`, the agentctl instance API matrix, and the independent file-loss, directory-loss, and helper-restart probes.
- Evidence boundary: the provider is simulated by the existing HTTP/WebSocket fixtures. Live Sprites shutdown evidence is blocked in Task 08 because `SPRITES_API_TOKEN` and disposable infrastructure are unavailable.

```json
[{"id":"sprites-recovery","attempt":1,"revision":"pluginsdk/v0.9.0-25-gbe4b7e352d4f-dirty","digest":"ef4e8db28667ed4e0bc90d14f31f12156e48fd6cfc5cd5028c36f1a318d3e82b","observed":"Fixture passed sprites-recovery: reattached original stream, matched dirty tracked/untracked hashes, replayed once; legacy remains limited.","evidence":["apps/backend/internal/agent/runtime/lifecycle/executor_sprites_operations_test.go","apps/backend/internal/agent/runtime/lifecycle/executor_sprites_journal.go"],"sha256":{"apps/backend/internal/agent/runtime/lifecycle/executor_sprites_operations_test.go":"7be4a2a29ce9aefb86684a6a7c2db8ac72b6135a1ba56f06319a4b85726dc6b6","apps/backend/internal/agent/runtime/lifecycle/executor_sprites_journal.go":"48f4e7ca5dcdac6e72693c3d302d2130f3273eacc80e28cd4c0b02228726714d"},"verdict":"pass"},{"id":"sprites-failure","attempt":1,"revision":"pluginsdk/v0.9.0-25-gbe4b7e352d4f-dirty","digest":"ef4e8db28667ed4e0bc90d14f31f12156e48fd6cfc5cd5028c36f1a318d3e82b","observed":"Fixture passed sprites-failure: unsafe storage paths blocked, mismatched/unowned markers and missing standard owner paths rejected, existing owner/lost changes refused, reconnect stale markers refused, confirmed absence requires explicit fresh start.","evidence":["apps/backend/internal/agent/runtime/lifecycle/executor_sprites_operations_test.go","apps/backend/internal/agent/runtime/lifecycle/executor_sprites_operations.go","apps/backend/internal/agentctl/journal/journal_existing_path_test.go"],"sha256":{"apps/backend/internal/agent/runtime/lifecycle/executor_sprites_operations_test.go":"7be4a2a29ce9aefb86684a6a7c2db8ac72b6135a1ba56f06319a4b85726dc6b6","apps/backend/internal/agent/runtime/lifecycle/executor_sprites_operations.go":"f8e9d8f3aa8e4536cb5b21d847fffd474bfc030d879cb8f692c4b2138b6014fd","apps/backend/internal/agentctl/journal/journal_existing_path_test.go":"e42854b2b983596eed6914937d4f36e1fdfec2f73d553b8558523d47b8e00b03"},"verdict":"pass"},{"id":"sprites-controller","attempt":1,"revision":"pluginsdk/v0.9.0-25-gbe4b7e352d4f-dirty","digest":"ef4e8db28667ed4e0bc90d14f31f12156e48fd6cfc5cd5028c36f1a318d3e82b","observed":"Controller fixture passed sprites-controller: reconstructed manager with same database, exact execution reattached, hashes preserved.","evidence":["apps/backend/internal/agent/runtime/lifecycle/executor_sprites_recovery_test.go","apps/backend/internal/agent/runtime/lifecycle/executor_sprites_recovery.go"],"sha256":{"apps/backend/internal/agent/runtime/lifecycle/executor_sprites_recovery_test.go":"0f1bc2e99bf71e57f84e6846077ef49bcb99766d83d93c87188fabf0a670ab33","apps/backend/internal/agent/runtime/lifecycle/executor_sprites_recovery.go":"206fdb7f44a20d7b4c7771ddafa1f10c439f63fdf9c2ecdf54a5cbe6a044e29d"},"verdict":"pass"},{"id":"sprites-recovery","attempt":2,"revision":"4f85385aceea-dirty","digest":"66bdba53694ad561b1018247aa0aec37ff7444aab38a47a6099c63db446be77f","observed":"Fixture passed sprites-recovery: reattached original stream, matched dirty tracked/untracked hashes, replayed once; legacy remains limited.","evidence":["apps/backend/internal/agent/runtime/lifecycle/executor_sprites_operations_test.go","apps/backend/internal/agent/runtime/lifecycle/executor_sprites_journal.go"],"sha256":{"apps/backend/internal/agent/runtime/lifecycle/executor_sprites_operations_test.go":"7be4a2a29ce9aefb86684a6a7c2db8ac72b6135a1ba56f06319a4b85726dc6b6","apps/backend/internal/agent/runtime/lifecycle/executor_sprites_journal.go":"48f4e7ca5dcdac6e72693c3d302d2130f3273eacc80e28cd4c0b02228726714d"},"verdict":"pass","resolution":"Repeated the affected checks after the journal ownership and adapter corrections."},{"id":"sprites-failure","attempt":2,"revision":"4f85385aceea-dirty","digest":"66bdba53694ad561b1018247aa0aec37ff7444aab38a47a6099c63db446be77f","observed":"Fixture passed sprites-failure: unsafe storage paths blocked, mismatched/unowned markers and missing standard owner paths rejected, existing owner/lost changes refused, reconnect stale markers refused, confirmed absence requires explicit fresh start.","evidence":["apps/backend/internal/agent/runtime/lifecycle/executor_sprites_operations_test.go","apps/backend/internal/agent/runtime/lifecycle/executor_sprites_operations.go","apps/backend/internal/agentctl/journal/journal_existing_path_test.go"],"sha256":{"apps/backend/internal/agent/runtime/lifecycle/executor_sprites_operations_test.go":"7be4a2a29ce9aefb86684a6a7c2db8ac72b6135a1ba56f06319a4b85726dc6b6","apps/backend/internal/agent/runtime/lifecycle/executor_sprites_operations.go":"f8e9d8f3aa8e4536cb5b21d847fffd474bfc030d879cb8f692c4b2138b6014fd","apps/backend/internal/agentctl/journal/journal_existing_path_test.go":"761a7c1062d2401f014fe72e46feba4105d7fc2ae54669bdc9f42c470784fa78"},"verdict":"pass","resolution":"Repeated the affected checks after the journal ownership and adapter corrections."},{"id":"sprites-controller","attempt":2,"revision":"4f85385aceea-dirty","digest":"66bdba53694ad561b1018247aa0aec37ff7444aab38a47a6099c63db446be77f","observed":"Controller fixture passed sprites-controller: reconstructed manager with same database, exact execution reattached, hashes preserved.","evidence":["apps/backend/internal/agent/runtime/lifecycle/executor_sprites_recovery_test.go","apps/backend/internal/agent/runtime/lifecycle/executor_sprites_recovery.go"],"sha256":{"apps/backend/internal/agent/runtime/lifecycle/executor_sprites_recovery_test.go":"0f1bc2e99bf71e57f84e6846077ef49bcb99766d83d93c87188fabf0a670ab33","apps/backend/internal/agent/runtime/lifecycle/executor_sprites_recovery.go":"206fdb7f44a20d7b4c7771ddafa1f10c439f63fdf9c2ecdf54a5cbe6a044e29d"},"verdict":"pass","resolution":"Repeated the affected checks after the journal ownership and adapter corrections."}]
```
